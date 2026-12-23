package runrecover

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

const (
	recoveryConversation = "chat-dm-recovery"
	recoveryTurn         = 41
	// lapse is how long a wait naming no work item holds before the stop is put
	// to her again, as the conversation's triage budgets give it.
	lapse = 2 * time.Hour
)

// triageRecording is the development manager's way of recording a decision as
// the conversation wires it for the triage action (internal/cli's
// conversationTriageBudgets): the run store's recording beside the item's
// triage record, with a wait naming no work item given the time it lapses at.
type triageRecording struct {
	runs *runstate.Store
}

func (d triageRecording) CheckStopDecision(request runstate.StopDecisionRequest) (runstate.State, error) {
	return d.runs.CheckStopDecision(request)
}

func (d triageRecording) RecordDecision(ctx context.Context, workItemID string, decision runstate.TriageDecision) (runstate.TriageCounters, error) {
	if decision.Answer != nil && decision.Decision == runstate.TriageDecisionWait && decision.WaitsOn == "" {
		answer := *decision.Answer
		answer.RevisitAfter = now.Add(lapse)
		decision.Answer = &answer
	}
	return d.runs.RecordTriageDecision(ctx, workItemID, decision, now)
}

// recoveryCaps are the item's limits the test recordings spend against.
var recoveryCaps = runstate.TriageCaps{ReviewRounds: 8, RepairGrants: 2, Reruns: 1, MergeRearms: 1}

func (d triageRecording) GrantRepair(ctx context.Context, workItemID string, decision runstate.TriageDecision, attempts int) (runstate.RepairGrant, error) {
	if attempts < 1 {
		attempts = 2
	}
	return d.runs.Triage().GrantRepairExactly(ctx, workItemID, decision, attempts, now, recoveryCaps)
}

func (d triageRecording) RecordRerun(ctx context.Context, workItemID string, decision runstate.TriageDecision) (runstate.TriageCounters, error) {
	return d.runs.Triage().RecordRerun(ctx, workItemID, decision, now, recoveryCaps)
}

// stoppedRun is a run that ended at its checks with its change kept, which is
// a stop on the development manager's list. The same run is made in each
// store it is given, so two ways of deciding on it can be compared.
func stoppedRun(t *testing.T, stores ...*runstate.Store) runstate.State {
	t.Helper()
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatalf("NewRunID() error = %v", err)
	}
	started := now.Add(-3 * time.Hour)
	running := runstate.State{
		SchemaVersion: runstate.StateSchemaVersion, RunID: runID, ProductID: product, RepositoryID: "yoyodyne",
		WorkItemID: "yoyodyne-06m", Backend: domain.BackendClaudeCode, Status: runstate.StatusRunning, Phase: runstate.PhaseChecking,
		StartedAt: started, UpdatedAt: started,
		WorktreePath: "/state/worktrees/yoyodyne-06m", Branch: "yoyodyne/yoyodyne-06m/1a2b3c4d", BaseCommit: strings.Repeat("a", 40), TargetBranch: "main",
		ProviderSessionID: "7a04a848-4264-45f1-a310-0792bdcac02d",
	}
	stoppedAt := now.Add(-time.Hour)
	stopped := running
	stopped.Status, stopped.StopClass, stopped.UpdatedAt, stopped.CompletedAt = runstate.StatusFailed, runstate.StopChecks, stoppedAt, &stoppedAt
	stopped.CheckFailure = &runstate.CheckFailure{Command: "make test", ExitCode: 2, Output: "FAIL"}
	stopped.Blocker = "Yoyodyne stopped this item: checks"
	var read runstate.State
	for _, store := range stores {
		if err := store.Create(running); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		if err := store.Save(stopped); err != nil {
			t.Fatalf("Save() of the stop error = %v", err)
		}
		read, err = store.Load(runID)
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if len(read.Stops) != 1 {
			t.Fatalf("the stopped run keeps %d stops, want one", len(read.Stops))
		}
	}
	return read
}

// answeringHold is a hold naming the run's latest stop, as the list shows it.
func answeringHold(id string, state runstate.State, observation string) Request {
	request := holdRequest(id, state, observation)
	stop, _ := state.LatestStop()
	request.Stop = &Stop{Attempt: stop.Attempt, At: stop.StoppedAt}
	return request
}

func (h *harness) deciding() Recoverer {
	recoverer := h.recoverer(h.store)
	recoverer.StopDecisions = triageRecording{runs: h.store}
	return recoverer
}

var requester = Requester{Role: domain.RoleDevelopmentManager, Conversation: recoveryConversation, Turn: recoveryTurn}

// A hold through run.recover that answers a stop on the list is the
// development manager's wait on that stop, and writes the same record on the
// run, and the same item record, as the same wait made through the triage
// action; the hold itself is written beside it as before.
func TestAHoldAnsweringAStopWritesTheSameDecisionAsTheTriageAction(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	recovered, triaged := newHarness(t), newHarness(t)
	state := stoppedRun(t, recovered.store, triaged.store)
	request := answeringHold("dm-1", state, recovered.observe(time.Minute))

	result := recovered.deciding().RecoverFor(ctx, requester, request)
	if result.Outcome != Applied || !strings.Contains(result.Says, `"wait" decision`) {
		t.Fatalf("RecoverFor() = %+v, want applied and saying the wait is recorded", result)
	}

	// The same decision through the triage action, as internal/chat's
	// carryOutTriage builds it from the action the development manager wrote.
	binding, _ := runstate.BindingOf(state)
	if _, err := (triageRecording{runs: triaged.store}).RecordDecision(ctx, state.WorkItemID, runstate.TriageDecision{
		Decision: runstate.TriageDecisionWait, RunID: state.RunID, Reason: request.Reason,
		DecidedBy: domain.RoleDevelopmentManager.Title(), Conversation: recoveryConversation, Turn: recoveryTurn,
		Answer: &runstate.StopAnswer{Binding: binding, Decider: runstate.StopDecider{Role: domain.RoleDevelopmentManager}},
	}); err != nil {
		t.Fatalf("the triage action's RecordDecision() error = %v", err)
	}

	byRecovery, byTriage := recovered.read(state.RunID), triaged.read(state.RunID)
	if len(byRecovery.StopDecisions) != 1 || len(byTriage.StopDecisions) != 1 {
		t.Fatalf("decisions kept: %d through run.recover, %d through the triage action; want one each", len(byRecovery.StopDecisions), len(byTriage.StopDecisions))
	}
	fromRecovery, fromTriage := byRecovery.StopDecisions[0], byTriage.StopDecisions[0]
	if fromRecovery.ID == "" || fromRecovery.ID == fromTriage.ID {
		t.Fatalf("decision identifiers %q and %q, want each its own", fromRecovery.ID, fromTriage.ID)
	}
	fromRecovery.ID, fromTriage.ID = "", ""
	if !sameDecision(fromRecovery, fromTriage) {
		t.Fatalf("run.recover recorded %+v, the triage action %+v; want the same record", fromRecovery, fromTriage)
	}
	if fromRecovery.Decision != runstate.TriageDecisionWait || !fromRecovery.RevisitAfter.Equal(now.Add(lapse)) || fromRecovery.Conversation != recoveryConversation {
		t.Fatalf("recorded %+v, want a wait from the conversation that lapses after %s", fromRecovery, lapse)
	}
	itemByRecovery, err := recovered.store.Triage().Counters(state.WorkItemID)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	itemByTriage, err := triaged.store.Triage().Counters(state.WorkItemID)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if len(itemByRecovery.Decisions) != 0 || len(itemByTriage.Decisions) != 0 || itemByRecovery.CommittedRounds != itemByTriage.CommittedRounds {
		t.Fatalf("item records differ or keep the decision: %+v and %+v", itemByRecovery, itemByTriage)
	}
	if byRecovery.RecoveryHold == nil || byRecovery.RecoveryHold.RequestID != "dm-1" {
		t.Fatalf("the hold = %+v, want the request's hold kept beside the decision", byRecovery.RecoveryHold)
	}
	if entry, found := byRecovery.RecoveryRequest("dm-1"); !found || entry.Outcome != runstate.RecoveryApplied {
		t.Fatalf("recorded request = %+v, found %t; want it applied", entry, found)
	}

	// A second hold on the same stop leaves her standing wait as it is and is
	// written itself.
	if again := recovered.deciding().RecoverFor(ctx, requester, answeringHold("dm-2", state, recovered.observe(time.Minute))); again.Outcome != Applied {
		t.Fatalf("a second hold on the decided stop = %+v, want applied", again)
	}
	if after := recovered.read(state.RunID); len(after.StopDecisions) != 1 || after.RecoveryHold == nil || after.RecoveryHold.RequestID != "dm-2" {
		t.Fatalf("after a second hold: %d decisions and hold %+v, want the one wait and the second hold", len(after.StopDecisions), after.RecoveryHold)
	}
}

func sameDecision(a, b runstate.RecordedStopDecision) bool {
	return a.Stop == b.Stop && a.Decision == b.Decision && a.Reason == b.Reason && a.DecidedBy == b.DecidedBy &&
		a.Conversation == b.Conversation && a.Turn == b.Turn && a.DecidedAt.Equal(b.DecidedAt) && a.Attempts == b.Attempts &&
		a.WaitsOn == b.WaitsOn && a.RevisitAfter.Equal(b.RevisitAfter) && a.EscalatedTo == b.EscalatedTo &&
		a.OperatorReason == b.OperatorReason && a.Credential == nil && b.Credential == nil && a.Hand == b.Hand &&
		a.Replaces == nil && b.Replaces == nil && a.Harness == b.Harness && a.SupersededBy == b.SupersededBy && a.Landed == b.Landed
}

// A request answering a stop that the one check refuses records nothing, on
// the run or on the item, and answers refused saying why: a stop the run's
// record does not keep, a step the run has left, a request made outside any
// conversation, a conversation with no way to record the decision wired, and a
// continue or a finish the stop does not accept.
func TestARefusedCheckOfAStopThroughRunRecoverWritesNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	before := h.read(state.RunID)

	notRecorded := answeringHold("dm-1", state, h.observe(time.Minute))
	notRecorded.Stop.At = notRecorded.Stop.At.Add(500 * time.Millisecond)
	movedStep := answeringHold("dm-2", state, h.observe(time.Minute))
	movedStep.ExpectPhase = runstate.PhaseReviewing
	unwired := h.recoverer(h.store)
	continuing := answeringHold("dm-5", state, h.observe(time.Minute))
	continuing.Action, continuing.Hold = runstate.RecoverContinue, nil
	finishing := answeringHold("dm-6", state, h.observe(time.Minute))
	finishing.Action, finishing.Hold = runstate.RecoverFinishMerge, nil

	for _, refused := range []struct {
		name    string
		answer  Result
		refusal Refusal
		says    string
	}{
		{"a stop the record does not keep", h.deciding().RecoverFor(ctx, requester, notRecorded), RefusedStateMoved, "has no stop of attempt"},
		{"a step the run has left", h.deciding().RecoverFor(ctx, requester, movedStep), RefusedStateMoved, "the state moved"},
		{"outside any conversation", h.deciding().Recover(ctx, domain.RoleDevelopmentManager, answeringHold("dm-3", state, h.observe(time.Minute))), RefusedNotAllowed, "conversation"},
		{"nothing wired to record it", unwired.RecoverFor(ctx, requester, answeringHold("dm-4", state, h.observe(time.Minute))), RefusedUnreadable, "nothing is wired"},
		{"a continue of a run that has ended", h.deciding().RecoverFor(ctx, requester, continuing), RefusedNotAllowed, "only a run still in flight is continued"},
		{"a finish of a change that was not approved", h.deciding().RecoverFor(ctx, requester, finishing), RefusedNotAllowed, "no merge to finish"},
	} {
		if refused.answer.Outcome != Refused || refused.answer.Refusal != refused.refusal || !strings.Contains(refused.answer.Says, refused.says) {
			t.Errorf("%s: %+v, want refused as %q saying %q", refused.name, refused.answer, refused.refusal, refused.says)
		}
	}
	after := h.read(state.RunID)
	if len(after.StopDecisions) != 0 || len(after.RecoveryRequests) != 0 || after.RecoveryHold != nil || after.Revision != before.Revision {
		t.Fatalf("refused requests wrote to the run: %d decisions, %d requests, hold %+v, revision %d then %d",
			len(after.StopDecisions), len(after.RecoveryRequests), after.RecoveryHold, before.Revision, after.Revision)
	}
	item, err := h.store.Triage().Counters(state.WorkItemID)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if len(item.Decisions) != 0 || item.StandingOnRun != nil {
		t.Fatalf("refused requests wrote to the item's triage record: %+v", item)
	}
}

// approvedStoppedRun is a run whose approved change the environment stopped
// short of its promotion, which is a stop on the development manager's list
// that finishing the merge answers. The same run is made in each store given.
func approvedStoppedRun(t *testing.T, stores ...*runstate.Store) runstate.State {
	t.Helper()
	runID, err := runstate.NewRunID()
	if err != nil {
		t.Fatalf("NewRunID() error = %v", err)
	}
	started := now.Add(-3 * time.Hour)
	running := runstate.State{
		SchemaVersion: runstate.StateSchemaVersion, RunID: runID, ProductID: product, RepositoryID: "yoyodyne",
		WorkItemID: "yoyodyne-06m", Backend: domain.BackendClaudeCode, Status: runstate.StatusRunning, Phase: runstate.PhaseIntegrating,
		StartedAt: started, UpdatedAt: started,
		WorktreePath: "/state/worktrees/yoyodyne-06m", Branch: "yoyodyne/yoyodyne-06m/1a2b3c4d", BaseCommit: strings.Repeat("a", 40), TargetBranch: "main",
		ProviderSessionID: "7a04a848-4264-45f1-a310-0792bdcac02d",
		ReviewDecision:    runstate.ReviewApprove, ReviewSessionID: "0b6f2c1e-5d4a-4e8b-9c3f-2a1d7e6b5c4f",
	}
	stoppedAt := now.Add(-time.Hour)
	stopped := running
	stopped.Status, stopped.StopClass, stopped.UpdatedAt, stopped.CompletedAt = runstate.StatusFailed, runstate.StopIntegration, stoppedAt, &stoppedAt
	stopped.Failure = "integrate approved change: primary checkout is not ready for integration"
	stopped.Blocker = "Yoyodyne stopped this item: integration"
	stopped.IntegrationStop = &runstate.IntegrationStop{Cause: runstate.CauseDirtyPrimary, Detail: stopped.Failure, Phase: runstate.PhaseIntegrating, RecordedAt: stoppedAt}
	var read runstate.State
	for _, store := range stores {
		if err := store.Create(running); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		if err := store.Save(stopped); err != nil {
			t.Fatalf("Save() of the stop error = %v", err)
		}
		read, err = store.Load(runID)
		if err != nil {
			t.Fatalf("Load() error = %v", err)
		}
		if len(read.Stops) != 1 {
			t.Fatalf("the stopped run keeps %d stops, want one", len(read.Stops))
		}
	}
	return read
}

// openOnHerList reports whether the docket shows the run's stop at stoppedAt as
// still waiting for a decision.
func (h *harness) openOnHerList(runID string, stoppedAt time.Time) (listed, open bool) {
	h.t.Helper()
	docket, err := runstate.NewDocketStore(h.root, product)
	if err != nil {
		h.t.Fatalf("NewDocketStore() error = %v", err)
	}
	entries, err := docket.WithClock(func() time.Time { return now }).List()
	if err != nil {
		h.t.Fatalf("List() error = %v", err)
	}
	for _, entry := range entries {
		if entry.RunID != runID || entry.Stop == nil || !entry.Stop.StoppedAt.Equal(stoppedAt) {
			continue
		}
		return true, entry.Closed == nil || !entry.Closed.Holds(now)
	}
	return false, false
}

// Finishing a merge that names a stop on the list is the development manager's
// decision on that stop, recorded under the name finish-merge by the one
// recording function, exactly as that function records it for any other way of
// deciding, and it takes the stop off her list as soon as it is recorded. A
// finish naming a stop the record does not keep exactly is refused and writes
// nothing. When the harness then resumes the merge, its closure is recorded
// after her decision, and a merge that fails again is a new stop her decision
// does not settle.
func TestAFinishNamingAStopIsHerDecisionAndTakesItOffHerList(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	recovered, direct := newHarness(t), newHarness(t)
	state := approvedStoppedRun(t, recovered.store, direct.store)
	stop, _ := state.LatestStop()
	if listed, open := recovered.openOnHerList(state.RunID, stop.StoppedAt); !listed || !open {
		t.Fatalf("before any decision the stop is listed %t, open %t; want an open entry", listed, open)
	}
	before := recovered.read(state.RunID)

	finish := Request{ID: "dm-finish", Run: state.RunID, Observation: recovered.observe(time.Minute), ExpectStatus: state.Status, ExpectPhase: state.Phase,
		Stop: &Stop{Attempt: stop.Attempt, At: stop.StoppedAt.Add(500 * time.Millisecond)}, Action: runstate.RecoverFinishMerge, Reason: "the checkout is clean again"}
	if result := recovered.deciding().RecoverFor(ctx, requester, finish); result.Outcome != Refused || result.Refusal != RefusedStateMoved {
		t.Fatalf("a finish naming a stop the record does not keep = %+v, want refused as state moved", result)
	}
	if after := recovered.read(state.RunID); after.Revision != before.Revision || len(after.StopDecisions) != 0 || after.RecoveryContinuation != nil {
		t.Fatalf("the refused finish wrote to the run: revision %d then %d, %d decisions, continuation %+v",
			before.Revision, after.Revision, len(after.StopDecisions), after.RecoveryContinuation)
	}

	finish.ID, finish.Stop.At = "dm-finish-2", stop.StoppedAt
	result := recovered.deciding().RecoverFor(ctx, requester, finish)
	if result.Outcome != Applied || !strings.Contains(result.Says, `"finish-merge" decision`) {
		t.Fatalf("a finish naming the run's stop = %+v, want applied and saying her decision is recorded", result)
	}
	decided := recovered.read(state.RunID)
	if len(decided.StopDecisions) != 1 || !decided.RecoveryContinuationOutstanding(runstate.RecoverFinishMerge) {
		t.Fatalf("after the finish: %d decisions and continuation %+v, want her decision and the outstanding finish", len(decided.StopDecisions), decided.RecoveryContinuation)
	}
	hers := decided.StopDecisions[0]
	if hers.Decision != runstate.StopDecisionFinishMerge || hers.Harness || hers.DecidedBy != string(domain.RoleDevelopmentManager) ||
		hers.Conversation != recoveryConversation || hers.Turn != recoveryTurn {
		t.Fatalf("recorded %+v, want the development manager's finish-merge from her conversation", hers)
	}
	if listed, open := recovered.openOnHerList(state.RunID, stop.StoppedAt); !listed || open {
		t.Fatalf("after her finish the stop is listed %t, open %t; want it listed as decided", listed, open)
	}

	// The same decision, made through the one recording function the triage
	// action uses, writes the same record.
	binding, _ := runstate.BindingOf(state)
	if _, err := (triageRecording{runs: direct.store}).RecordDecision(ctx, state.WorkItemID, runstate.TriageDecision{
		Decision: runstate.StopDecisionFinishMerge, RunID: state.RunID, Reason: finish.Reason,
		DecidedBy: domain.RoleDevelopmentManager.Title(), Conversation: recoveryConversation, Turn: recoveryTurn,
		Answer: &runstate.StopAnswer{Binding: binding, Decider: runstate.StopDecider{Role: domain.RoleDevelopmentManager}},
	}); err != nil {
		t.Fatalf("RecordDecision() of the same finish error = %v", err)
	}
	other := direct.read(state.RunID).StopDecisions
	if len(other) != 1 {
		t.Fatalf("the same finish recorded directly keeps %d decisions, want one", len(other))
	}
	fromRecovery, fromDirect := hers, other[0]
	fromRecovery.ID, fromDirect.ID = "", ""
	if !sameDecision(fromRecovery, fromDirect) {
		t.Fatalf("run.recover recorded %+v, the recording function directly %+v; want the same record", fromRecovery, fromDirect)
	}

	// The harness resuming the merge records its own closure after hers.
	if _, took, err := recovered.store.RecordHarnessClosure(ctx, runstate.HarnessStopClosure{
		RunID: state.RunID, Attempt: stop.Attempt, StoppedAt: stop.StoppedAt, Decision: triage.ResumedDecision,
		Reason: "the harness resumed the integration she asked to be finished", DecidedBy: "the harness", At: now.Add(time.Minute),
	}); err != nil || !took {
		t.Fatalf("RecordHarnessClosure() took %t, error %v; want the closure recorded after her decision", took, err)
	}
	closed := recovered.read(state.RunID)
	if len(closed.StopDecisions) != 2 || closed.StopDecisions[0].Decision != runstate.StopDecisionFinishMerge || !closed.StopDecisions[1].Harness {
		t.Fatalf("decisions after the harness's closure = %+v, want hers then the harness's", closed.StopDecisions)
	}

	// The merge fails again: a new stop, which neither decision settles.
	again := closed
	again.Status, again.CompletedAt, again.UpdatedAt = runstate.StatusRunning, nil, now.Add(2*time.Minute)
	if err := recovered.store.ReserveLive(ctx, again, 4); err != nil {
		t.Fatalf("ReserveLive() of the resumed run error = %v", err)
	}
	again = recovered.read(state.RunID)
	failedAt := now.Add(3 * time.Minute)
	again.Status, again.CompletedAt, again.UpdatedAt = runstate.StatusFailed, &failedAt, failedAt
	if err := recovered.store.Save(again); err != nil {
		t.Fatalf("Save() of the second stop error = %v", err)
	}
	restopped := recovered.read(state.RunID)
	latest, _ := restopped.LatestStop()
	if len(restopped.Stops) != 2 || !latest.StoppedAt.Equal(failedAt) {
		t.Fatalf("stops after the merge failed again = %+v, want a second stop at %s", restopped.Stops, failedAt)
	}
	if _, decided := restopped.StopDecisionOf(latest); decided {
		t.Fatalf("the new stop reads as decided; her finish answered the earlier stop only")
	}
	if listed, open := recovered.openOnHerList(state.RunID, failedAt); !listed || !open {
		t.Fatalf("the new stop is listed %t, open %t; want an open entry of its own", listed, open)
	}
}

// A repair through run.recover that answers a stop on the list is her repair on
// that stop, spent against the item's budget as the triage action spends it, and
// written before the request's own entry; a re-run once the item's re-runs are
// spent is refused by that budget and writes nothing.
func TestARepairAnsweringAStopIsHerRepairDecision(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	stop, _ := state.LatestStop()
	request := Request{ID: "dm-repair-1", Run: state.RunID, Observation: h.observe(time.Minute), ExpectStatus: state.Status, ExpectPhase: state.Phase,
		Stop: &Stop{Attempt: stop.Attempt, At: stop.StoppedAt}, Action: runstate.RecoverRepair, Attempts: 2, Reason: "the failing check is the change's own"}

	result := h.deciding().RecoverFor(ctx, requester, request)
	if result.Outcome != Applied || !strings.Contains(result.Says, `"repair" decision`) {
		t.Fatalf("RecoverFor() = %+v, want applied and saying her repair is recorded", result)
	}
	read := h.read(state.RunID)
	if len(read.StopDecisions) != 1 || read.StopDecisions[0].Decision != runstate.TriageDecisionRepair {
		t.Fatalf("decisions kept = %+v, want her one repair", read.StopDecisions)
	}
	if _, found := read.RecoveryRequest(request.ID); !found {
		t.Fatal("the request's own entry is not on the run")
	}
	counters, err := h.store.Triage().Counters(state.WorkItemID)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if counters.RepairGrants != 1 {
		t.Fatalf("repair grants spent = %d, want the one this repair spent", counters.RepairGrants)
	}

	// A request naming no stop is refused before anything is read.
	request.ID, request.Stop = "dm-repair-2", nil
	if refused := h.deciding().RecoverFor(ctx, requester, request); refused.Outcome != Refused {
		t.Fatalf("RecoverFor() naming no stop = %+v, want refused", refused)
	}
}
