package runrecover

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runinspect"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var unavailableSince = now.Add(-2 * time.Hour)

var harnessActing = Requester{Harness: &runstate.HarnessActing{Since: unavailableSince}}

// stoppedOutside is a run that ended at its checks on a provider's usage
// limit, outside the work, with its change kept.
func stoppedOutside(t *testing.T, h *harness) runstate.State {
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
	if err := h.store.Create(running); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	stoppedAt := now.Add(-time.Hour)
	stopped := running
	stopped.Status, stopped.StopClass, stopped.UpdatedAt, stopped.CompletedAt = runstate.StatusFailed, runstate.StopUsagePause, stoppedAt, &stoppedAt
	stopped.Blocker = "Yoyodyne stopped this item: the provider's usage limit"
	if err := h.store.Save(stopped); err != nil {
		t.Fatalf("Save() of the stop error = %v", err)
	}
	read := h.read(runID)
	if stop, found := read.LatestStop(); !found || stop.Cause != runstate.StopCauseOutside || !stop.Kept {
		t.Fatalf("the stop is %+v, want one outside the work with its change kept", stop)
	}
	return read
}

func answering(id string, state runstate.State, observation string, action runstate.RecoveryAction) Request {
	stop, _ := state.LatestStop()
	return Request{ID: id, Run: state.RunID, Observation: observation, ExpectStatus: state.Status, ExpectPhase: state.Phase,
		Stop: &Stop{Attempt: stop.Attempt, At: stop.StoppedAt}, Action: action, Reason: "the usage limit's reset has passed"}
}

// The harness continues an ended run whose stop is outside the work: the
// continue is recorded with the harness named and the time the development
// manager became unavailable, records no decision on the stop, and her own
// continue of the same ended run stays refused.
func TestTheHarnessContinuesAnEndedRunStoppedOutsideTheWork(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedOutside(t, h)
	observation := h.observe(time.Minute)
	recoverer := h.deciding()

	if result := recoverer.RecoverFor(context.Background(), requester, answering("dm-continue", state, observation, runstate.RecoverContinue)); result.Outcome != Refused {
		t.Fatalf("her continue of an ended run = %+v, want refused", result)
	}
	result := recoverer.RecoverFor(context.Background(), harnessActing, answering("harness-continue", state, observation, runstate.RecoverContinue))
	if result.Outcome != Applied || result.Verify != runinspect.ExpectContinuationStarted {
		t.Fatalf("the harness's continue = %+v, want applied", result)
	}
	recorded := h.read(state.RunID)
	entry, found := recorded.RecoveryRequest("harness-continue")
	if !found || entry.Harness == nil || !entry.Harness.Since.Equal(unavailableSince) || entry.By != domain.RoleDevelopmentManager {
		t.Fatalf("recorded entry = %+v, want the harness named with the time she became unavailable", entry)
	}
	if !recorded.RecoveryContinuationOutstanding(runstate.RecoverContinue) {
		t.Fatalf("continuation = %+v, want one outstanding", recorded.RecoveryContinuation)
	}
	stop, _ := recorded.LatestStop()
	if decision, decided := recorded.StopDecisionOf(stop); decided {
		t.Fatalf("the harness's continue recorded a decision on the stop: %+v", decision)
	}
}

// A stop about the work is not continued by the harness, and a hold owned by
// the development manager keeps it on her list, recording no decision.
func TestTheHarnessKeepsAStopAboutTheWorkOnHerList(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	observation := h.observe(time.Minute)
	recoverer := h.deciding()
	if result := recoverer.RecoverFor(context.Background(), harnessActing, answering("harness-continue", state, observation, runstate.RecoverContinue)); result.Outcome != Refused || !strings.Contains(result.Says, "not a stop outside the work") {
		t.Fatalf("the harness continuing a stop about the work = %+v, want refused", result)
	}
	hold := answeringHold("harness-hold", state, observation)
	result := recoverer.RecoverFor(context.Background(), harnessActing, hold)
	if result.Outcome != Applied {
		t.Fatalf("the harness's hold = %+v, want applied", result)
	}
	recorded := h.read(state.RunID)
	stop, _ := recorded.LatestStop()
	if decision, decided := recorded.StopDecisionOf(stop); decided {
		t.Fatalf("the harness's hold recorded a decision on the stop: %+v", decision)
	}
	if listed, open := h.openOnHerList(state.RunID, stop.StoppedAt); !listed || !open {
		t.Fatalf("after the harness's hold the stop is listed %v and open %v, want both", listed, open)
	}
}

// The harness never repairs, reruns, gives an item back, waits, releases or
// asks on its own, never holds a stop for anybody but her, never acts without
// the time she became unavailable, and never acts on an observation older
// than fifteen minutes.
func TestTheHarnessIsRefusedEveryActButItsThree(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedOutside(t, h)
	observation := h.observe(time.Minute)
	recoverer := h.deciding()
	for _, action := range []runstate.RecoveryAction{runstate.RecoverRepair, runstate.RecoverRerun, runstate.RecoverGiveBack, runstate.RecoverRelease, runstate.RecoverAsk} {
		request := answering("harness-"+strings.ReplaceAll(string(action), " ", "-"), state, observation, action)
		if result := recoverer.RecoverFor(context.Background(), harnessActing, request); result.Outcome != Refused || result.Refusal != RefusedNoGrant {
			t.Errorf("the harness's %s = %+v, want refused for no grant", action, result)
		}
	}
	other := answeringHold("harness-hold-architect", state, observation)
	other.Hold.Owner = domain.RoleArchitect
	if result := recoverer.RecoverFor(context.Background(), harnessActing, other); result.Outcome != Refused || result.Refusal != RefusedNoGrant {
		t.Errorf("the harness holding for the architect = %+v, want refused", result)
	}
	noTime := Requester{Harness: &runstate.HarnessActing{}}
	if result := recoverer.RecoverFor(context.Background(), noTime, answeringHold("harness-hold-untimed", state, observation)); result.Outcome != Refused {
		t.Errorf("the harness acting with no time she became unavailable = %+v, want refused", result)
	}
	old := answering("harness-continue-old", state, h.observe(16*time.Minute), runstate.RecoverContinue)
	if result := recoverer.RecoverFor(context.Background(), harnessActing, old); result.Outcome != Refused || result.Refusal != RefusedObservationOld {
		t.Errorf("the harness acting on a sixteen-minute-old observation = %+v, want refused", result)
	}
	if recorded := h.read(state.RunID); len(recorded.RecoveryRequests) != 0 {
		t.Fatalf("refused requests wrote %+v", recorded.RecoveryRequests)
	}
}

// An act of the harness's own is checked with run.verify, and the answer is
// written onto its entry for her next pass to list.
func TestAnActOfTheHarnessIsCheckedAndItsAnswerKept(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	state := stoppedRun(t, h.store)
	observation := h.observe(time.Minute)
	recoverer := h.deciding()
	inspector := runinspect.Inspector{Runs: h.store, Now: func() time.Time { return now }}
	recoverer.Verify = func(ctx context.Context, runID string, expect runinspect.Expected, act runinspect.CarriedAct) runinspect.Verification {
		return inspector.VerifyCarried(ctx, runID, expect, act)
	}
	if result := recoverer.RecoverFor(context.Background(), harnessActing, answeringHold("harness-hold", state, observation)); result.Outcome != Applied {
		t.Fatalf("the harness's hold = %+v", result)
	}
	verification := recoverer.VerifyHarnessAct(context.Background(), state.RunID, "harness-hold")
	if verification.Verdict != runinspect.Met {
		t.Fatalf("VerifyHarnessAct() = %+v, want met", verification)
	}
	entry, _ := h.read(state.RunID).RecoveryRequest("harness-hold")
	if entry.Harness == nil || !strings.Contains(entry.Harness.Verified, string(runinspect.Met)) {
		t.Fatalf("entry after the check = %+v, want the answer kept", entry.Harness)
	}
}
