package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// storeStoppages reads the run records of a real run store, as the command
// line's conversationStoppedRuns does, so a run nothing recorded is answered
// the way the store answers it.
type storeStoppages struct {
	fakeStoppedRuns
	runs *runstate.Store
}

func (s storeStoppages) WorkItemOf(_ context.Context, runID string) (string, error) {
	state, err := s.runs.Read(runID)
	if err != nil {
		return "", err
	}
	return state.WorkItemID, nil
}

func (s storeStoppages) Raised(_ context.Context, runID string) (bool, error) {
	state, err := s.runs.Read(runID)
	if err != nil {
		return false, err
	}
	return state.Escalated(), nil
}

// storeTriage records a decision that spends nothing through the run store, as
// the command line's conversationTriageBudgets does, so one answering a stop
// is kept on the run's own record.
type storeTriage struct {
	*triageBudgetGate
	runs *runstate.Store
	now  time.Time
}

func (s storeTriage) RecordDecision(ctx context.Context, workItemID string, decision runstate.TriageDecision) (runstate.TriageCounters, error) {
	if decision.Answer != nil && decision.Decision == decisionWait && decision.WaitsOn == "" {
		answer := *decision.Answer
		answer.RevisitAfter = s.now.Add(24 * time.Hour)
		decision.Answer = &answer
	}
	return s.runs.RecordTriageDecision(ctx, workItemID, decision, s.now)
}

// ownItemRun is a stopped weekly header landing on a real run store, recorded
// under its own run identifier as the harness records it.
type ownItemRun struct {
	runs  *runstate.Store
	state runstate.State
	stop  string
}

func newOwnItemRun(t *testing.T) ownItemRun {
	t.Helper()
	runs, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	commit := strings.Repeat("1", 40)
	landing := runstate.HeaderLanding{Week: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), TargetCommit: commit,
		Moves: []runstate.HeaderMove{{DocumentID: "queue", Path: "docs/designs/queue.md", From: commit, To: strings.Repeat("2", 40)}}}
	started := time.Date(2026, 12, 24, 20, 0, 0, 0, time.UTC)
	state := runstate.State{
		SchemaVersion: runstate.StateSchemaVersion, RunID: landing.RunID(), ProductID: "yoyodyne", RepositoryID: "yoyodyne",
		WorkItemID: landing.WorkItemID(), WorkItemTitle: "Bringing 1 document header(s) up to date for the week of December 21, 2026",
		Backend: domain.BackendClaudeCode, Status: runstate.StatusRunning, Phase: runstate.PhaseChecking, Headers: &landing,
		TargetBranch: "main", Branch: "yoyodyne/headers/2026-12-21", WorktreePath: "/state/worktrees/headers",
		BaseCommit: commit, HarnessCommit: strings.Repeat("c", 40), ReviewSessionID: "review-1", ReviewModel: "opus",
		StartedAt: started, UpdatedAt: started,
	}
	if err := runs.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	stopped := started.Add(time.Hour)
	state.Status, state.StopClass, state.UpdatedAt, state.CompletedAt = runstate.StatusFailed, runstate.StopChecks, stopped, &stopped
	state.Blocker = "Yoyodyne stopped this item: checks"
	state.CheckFailure = &runstate.CheckFailure{Command: "make test", ExitCode: 2, Output: "FAIL"}
	if err := runs.Save(state); err != nil {
		t.Fatalf("Save() of the stop error = %v", err)
	}
	state, err = runs.Load(state.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	binding, found := runstate.BindingOf(state)
	if !found {
		t.Fatalf("the stopped header landing keeps no stop")
	}
	return ownItemRun{runs: runs, state: state, stop: binding.JSON()}
}

// options is a development manager's conversation wired to the run store, as
// the command line wires hers, with the tracker holding no item at all.
func (r ownItemRun) options(t *testing.T, tracker *fakeTracker, answer string) Options {
	t.Helper()
	budgets := storeTriage{
		triageBudgetGate: newTriageBudgetGate(t, runstate.TriageCaps{ReviewRounds: 4, RepairGrants: 1, Reruns: 1, MergeRearms: 1}, 2),
		runs:             r.runs,
		now:              r.state.UpdatedAt.Add(time.Hour),
	}
	options := triageOptions(t, tracker, budgets, answer)
	options.Reports = &fakeReports{}
	options.Stoppages = storeStoppages{runs: r.runs}
	options.StopDecisions = r.runs
	return options
}

func (r ownItemRun) action(decision, extra string) string {
	return `{"action":"triage","id":"` + r.state.RunID + `","run":"` + r.state.RunID + `","decision":"` + decision + `"` + extra +
		`,"stop":` + r.stop + `,"reason":"the header moves are worked out afresh next week"}`
}

// Each decision the list offers on a stopped run recorded under itself is
// recorded on the run's own record and said in her reply, and nothing is read
// from or written to the tracker, which holds no such item.
func TestEachDecisionOnAStoppedRunNamingItselfIsKeptOnItsOwnRecord(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		decision string
		answer   func(run ownItemRun) string
		says     string
	}{
		{
			decision: decisionWait,
			answer: func(run ownItemRun) string {
				return trackerReply("Nothing to do this week.", run.action(decisionWait, ""))
			},
			says: `triaged run %s as "wait"`,
		},
		{
			decision: decisionEscalate,
			answer: func(run ownItemRun) string {
				return reportReply(trackerReply("The Lead Product Manager decides this.", run.action(decisionEscalate, `,"to":"product-manager"`)),
					`{"severity":"warning","for":"product-manager","message":"The weekly header landing stopped and will not be made again this week."}`)
			},
			says: "escalated the stop of run %s to the Lead Product Manager",
		},
	} {
		t.Run(testCase.decision, func(t *testing.T) {
			t.Parallel()
			run := newOwnItemRun(t)
			tracker := &fakeTracker{items: map[string]beads.WorkItem{}}
			reply := triageSend(t, run.options(t, tracker, testCase.answer(run)))
			if len(reply.Actions) != 1 || !reply.Actions[0].Applied {
				t.Fatalf("actions = %#v, want the %s applied", reply.Actions, testCase.decision)
			}
			said := reply.Actions[0].Summary
			for _, want := range []string{
				strings.ReplaceAll(testCase.says, "%s", run.state.RunID),
				"recorded under its own run identifier rather than a work item, so no item was noted or blocked",
				"kept on run " + run.state.RunID + "'s own record",
			} {
				if !strings.Contains(said, want) {
					t.Fatalf("the reply says %q, want it to say %q", said, want)
				}
			}
			if len(tracker.updates) != 0 || len(tracker.blocked) != 0 {
				t.Fatalf("a decision on a run naming itself wrote to the tracker: updates %#v, blocked %#v", tracker.updates, tracker.blocked)
			}
			state, err := run.runs.Load(run.state.RunID)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			stop, _ := state.LatestStop()
			recorded, found := state.StopDecisionOf(stop)
			if !found || recorded.Decision != testCase.decision || recorded.DecidedBy != string(domain.RoleDevelopmentManager) {
				t.Fatalf("run record keeps %+v (%v), want her %s", recorded, found, testCase.decision)
			}
		})
	}
}

// A decision that acts on a work item is refused on such a run by the one
// check on a decision about a stop, in its own words, and nothing is recorded.
func TestADecisionNeedingAWorkItemIsRefusedOnARunNamingItself(t *testing.T) {
	t.Parallel()
	run := newOwnItemRun(t)
	tracker := &fakeTracker{items: map[string]beads.WorkItem{}}
	reply := triageSend(t, run.options(t, tracker, trackerReply("Run it again.", run.action(decisionRerun, ""))))
	if len(reply.Actions) != 1 || reply.Actions[0].Applied {
		t.Fatalf("actions = %#v, want the re-run refused", reply.Actions)
	}
	if refusal := reply.Actions[0].Failure; !strings.Contains(refusal, "rather than a work item") || !strings.Contains(refusal, "wait, escalate, retire") {
		t.Fatalf("the refusal reads %q, want it to say the run has no item and name what it accepts", refusal)
	}
	state, err := run.runs.Load(run.state.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(state.StopDecisions) != 0 || len(tracker.updates) != 0 || len(tracker.blocked) != 0 || len(tracker.shown) != 0 {
		t.Fatalf("a refused decision recorded something or read the tracker: decisions %+v, updates %#v, blocked %#v, shown %v", state.StopDecisions, tracker.updates, tracker.blocked, tracker.shown)
	}
	if counters, err := run.runs.Triage().Counters(run.state.WorkItemID); err != nil || counters.Reruns != 0 || len(counters.Decisions) != 0 {
		t.Fatalf("the refused re-run spent %+v (%v), want nothing", counters, err)
	}
}

// A decision to keep such a run stopped for another item reads that item from
// the tracker and nothing else: the run's own identifier is never looked up,
// since the tracker holds no item by that name.
func TestAWaitOnAnotherItemForARunNamingItselfLooksOnlyThatItemUp(t *testing.T) {
	t.Parallel()
	run := newOwnItemRun(t)
	fix := beads.WorkItem{ID: "yoyodyne-fix1", Title: "Fix the document checks", Status: "open"}
	tracker := &fakeTracker{items: map[string]beads.WorkItem{fix.ID: fix}}
	reply := triageSend(t, run.options(t, tracker, trackerReply("It waits for the fix.", run.action(decisionWait, `,"waits_on":"`+fix.ID+`"`))))
	if len(reply.Actions) != 1 || !reply.Actions[0].Applied {
		t.Fatalf("actions = %#v, want the wait applied", reply.Actions)
	}
	for _, shown := range tracker.shown {
		if shown != fix.ID {
			t.Fatalf("the tracker was asked for %v, want only %s", tracker.shown, fix.ID)
		}
	}
	if len(tracker.updates) != 0 || len(tracker.blocked) != 0 {
		t.Fatalf("a wait on a run naming itself wrote to the tracker: updates %#v, blocked %#v", tracker.updates, tracker.blocked)
	}
	state, err := run.runs.Load(run.state.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	stop, _ := state.LatestStop()
	if recorded, found := state.StopDecisionOf(stop); !found || recorded.Decision != decisionWait || recorded.WaitsOn != fix.ID {
		t.Fatalf("run record keeps %+v (%v), want her wait on %s", recorded, found, fix.ID)
	}
}

// A decision on such a run in a conversation that cannot check it against the
// run's own record is refused, rather than kept under the run's name, and
// nothing is recorded or spent.
func TestADecisionOnARunNamingItselfThatCannotReachItsRecordIsRefused(t *testing.T) {
	t.Parallel()
	run := newOwnItemRun(t)
	tracker := &fakeTracker{items: map[string]beads.WorkItem{}}
	options := run.options(t, tracker, trackerReply("Nothing to do this week.", run.action(decisionWait, "")))
	options.StopDecisions = nil
	reply := triageSend(t, options)
	if len(reply.Actions) != 1 || reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Failure, "nothing was recorded and nothing was spent") {
		t.Fatalf("actions = %#v, want the wait refused with nothing recorded", reply.Actions)
	}
	if counters, err := run.runs.Triage().Counters(run.state.WorkItemID); err != nil || len(counters.Decisions) != 0 {
		t.Fatalf("the refused decision was kept under the run's name: %+v (%v)", counters, err)
	}
}

// The development manager retires a stopped weekly header landing through the
// same path as a document publication's retirement, and is told so.
func TestTheDevelopmentManagerRetiresAStoppedHeaderLanding(t *testing.T) {
	t.Parallel()
	run := newOwnItemRun(t)
	tracker := &fakeTracker{items: map[string]beads.WorkItem{}}
	// A retirement names the run alone, as a document publication's does: it
	// answers the run rather than one stop.
	retire := `{"action":"triage","id":"` + run.state.RunID + `","run":"` + run.state.RunID + `","decision":"retire","reason":"a header landing is never run again within its week"}`
	options := run.options(t, tracker, trackerReply("Retire it.", retire))
	publications := &fakePublications{documents: map[string]bool{}}
	options.Publications = publications
	reply := triageSend(t, options)
	if len(reply.Actions) != 1 || !reply.Actions[0].Applied {
		t.Fatalf("actions = %#v, refused %v, text %q; want the retirement applied", reply.Actions, reply.HandedBack, reply.Text)
	}
	if said := reply.Actions[0].Summary; !strings.Contains(said, "triaged the weekly header landing of run "+run.state.RunID+` as "retire"`) {
		t.Fatalf("she was told %q", said)
	}
	if len(publications.runs) != 1 || publications.runs[0] != run.state.RunID || len(publications.retired) != 1 {
		t.Fatalf("retired = %v, want %s", publications.runs, run.state.RunID)
	}
	if len(tracker.shown) != 0 || len(tracker.updates) != 0 || len(tracker.blocked) != 0 {
		t.Fatalf("a retirement reached the tracker: shown %v, updates %#v, blocked %#v", tracker.shown, tracker.updates, tracker.blocked)
	}
}

// A decision naming a run the harness has no record of is refused saying the
// run does not exist, before anything is recorded or spent.
func TestADecisionNamingARunThatDoesNotExistIsRefused(t *testing.T) {
	t.Parallel()
	run := newOwnItemRun(t)
	missing := "run-00000000000000000000000000000000"
	tracker := &fakeTracker{items: map[string]beads.WorkItem{}}
	reply := triageSend(t, run.options(t, tracker, trackerReply("Wait on it.",
		`{"action":"triage","id":"`+missing+`","run":"`+missing+`","decision":"wait","reason":"nothing to do yet"}`)))
	if len(reply.Actions) != 1 || reply.Actions[0].Applied {
		t.Fatalf("actions = %#v, want the decision refused", reply.Actions)
	}
	if refusal := reply.Actions[0].Failure; !strings.Contains(refusal, "no run "+missing+" is recorded, so the decision names a run that does not exist; nothing was recorded") {
		t.Fatalf("the refusal reads %q, want it to say the run does not exist", refusal)
	}
	if len(tracker.updates) != 0 || len(tracker.blocked) != 0 {
		t.Fatalf("a refused decision wrote to the tracker: updates %#v, blocked %#v", tracker.updates, tracker.blocked)
	}
}

// actionNamingRunAlone is a decision on the run that names the run and no item,
// as the development manager wrote her wait on the weekly header landing.
func (r ownItemRun) actionNamingRunAlone(decision string) string {
	return `{"action":"triage","run":"` + r.state.RunID + `","decision":"` + decision + `","stop":` + r.stop +
		`,"reason":"the header moves are worked out afresh next week"}`
}

// The development manager's pass at 10:12 PST on December 25 failed on a reply
// whose tracker block held a note on an item and a wait on the stopped weekly
// header landing that named the run and no item. That one decision got the
// whole block refused, so the note went undone with it, and the pass failed.
// The same block is now carried out whole: the note lands, and the wait is kept
// on the run's own record as a wait naming the run as its item is.
func TestAWaitNamingARunRecordedUnderItselfAndNoItemIsCarriedOutBesideTheRestOfItsBlock(t *testing.T) {
	t.Parallel()
	run := newOwnItemRun(t)
	tracker := &fakeTracker{items: map[string]beads.WorkItem{
		"yoyodyne-cw6": {ID: "yoyodyne-cw6", Title: "the split that now only coordinates", Status: "open"},
	}}
	reply := triageSend(t, run.options(t, tracker, trackerReply("Cut the split, and the header run waits again.",
		`{"action":"update","id":"yoyodyne-cw6","note":"split into five chained pieces","reason":"cut as the Lead Product Manager asked"}`,
		run.actionNamingRunAlone(decisionWait))))

	if len(reply.Actions) != 2 {
		t.Fatalf("actions = %#v, want both of the block's actions carried out rather than the block refused", reply.Actions)
	}
	for _, action := range reply.Actions {
		if !action.Applied {
			t.Fatalf("action %#v was not applied", action)
		}
	}
	if said := reply.Actions[1].Summary; !strings.Contains(said, `triaged run `+run.state.RunID+` as "wait"`) ||
		!strings.Contains(said, "recorded under its own run identifier rather than a work item") {
		t.Fatalf("the wait's summary reads %q, want it recorded on the run as its own item", said)
	}
	if len(tracker.updates) != 1 || tracker.blocked != nil {
		t.Fatalf("updates = %#v, blocked = %#v, want only the note on yoyodyne-cw6", tracker.updates, tracker.blocked)
	}
	state, err := run.runs.Load(run.state.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	stop, _ := state.LatestStop()
	if recorded, found := state.StopDecisionOf(stop); !found || recorded.Decision != decisionWait {
		t.Fatalf("run record keeps %+v (%v), want her wait", recorded, found)
	}
}

// A decision naming alone a run that was made for a work item is refused by
// itself, naming the item to put in "id", and the rest of its block is still
// carried out.
func TestADecisionNamingAnItemsRunAndNoItemIsRefusedAloneNamingTheItem(t *testing.T) {
	t.Parallel()
	tracker := &fakeTracker{items: map[string]beads.WorkItem{
		"yoyodyne-ifd.90": {ID: "yoyodyne-ifd.90", Title: "the item whose run stopped", Status: "open"},
		"yoyodyne-cw6":    {ID: "yoyodyne-cw6", Title: "another item", Status: "open"},
	}}
	options := triageOptions(t, tracker, newTriageBudgetGate(t, runstate.TriageCaps{ReviewRounds: 4, RepairGrants: 1, Reruns: 1, MergeRearms: 1}, 2),
		trackerReply("Wait on it, and note the other.",
			`{"action":"triage","run":"`+stoppedRun+`","decision":"wait","reason":"its fix is in the merge queue"}`,
			`{"action":"update","id":"yoyodyne-cw6","note":"split into pieces","reason":"cut as asked"}`))
	options.Reports = &fakeReports{}
	options.Stoppages = fakeStoppedRuns{items: map[string]string{stoppedRun: "yoyodyne-ifd.90"}}
	reply := triageSend(t, options)

	if len(reply.Actions) != 2 {
		t.Fatalf("actions = %#v, want each action settled on its own rather than the block refused", reply.Actions)
	}
	if refusal := reply.Actions[0].Failure; reply.Actions[0].Applied || !strings.Contains(refusal, "the run was made for yoyodyne-ifd.90") ||
		!strings.Contains(refusal, `Name yoyodyne-ifd.90 in "id"`) {
		t.Fatalf("the decision = %#v, want it refused naming the item its run was made for", reply.Actions[0])
	}
	if !reply.Actions[1].Applied || len(tracker.updates) != 1 {
		t.Fatalf("the note = %#v, updates = %#v, want it carried out", reply.Actions[1], tracker.updates)
	}
}
