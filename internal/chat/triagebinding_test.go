package chat

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// recordingStopDecisions is the check a conversation asks before it records a
// decision on a stop, answering with a fixed refusal and keeping what it was
// asked.
type recordingStopDecisions struct {
	refusal error
	asked   []runstate.StopDecisionRequest
}

func (r *recordingStopDecisions) CheckStopDecision(request runstate.StopDecisionRequest) (runstate.State, error) {
	r.asked = append(r.asked, request)
	return runstate.State{}, r.refusal
}

// A decision on a stop is checked before anything is recorded or spent, with
// the stop it names and the conversation's own role as who decides; a refusal
// leaves the item's budget and notes untouched and is said to her in the
// check's own words.
func TestADecisionOnAStopIsCheckedBeforeItIsRecorded(t *testing.T) {
	t.Parallel()

	budgets := newTriageBudgetGate(t, runstate.TriageCaps{ReviewRounds: 4, RepairGrants: 1, Reruns: 1, MergeRearms: 1}, 2)
	tracker := &fakeTracker{items: map[string]beads.WorkItem{
		"yoyodyne-ifd.90": {ID: "yoyodyne-ifd.90", Title: "the item that stopped", Status: "open"},
	}}
	check := &recordingStopDecisions{refusal: runstate.StateMovedError{RunID: stoppedRun, Differs: []string{"it stopped again since"}}}
	options := triageOptions(t, tracker, budgets, trackerReply("Repair it.",
		`{"action":"triage","id":"yoyodyne-ifd.90","run":"`+stoppedRun+`","decision":"repair","attempts":2,"stop":{"attempt":1,"stopped_at":"2026-12-21T10:00:00Z","status":"failed","step":"developing"},"reason":"the change is kept and nothing judged it"}`))
	options.Reports = &fakeReports{}
	options.StopDecisions = check
	reply := triageSend(t, options)

	if len(reply.Actions) != 1 || reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Failure, "the state moved") {
		t.Fatalf("actions = %#v, want the decision refused saying the state moved", reply.Actions)
	}
	if len(check.asked) != 1 {
		t.Fatalf("the check was asked %d times, want once", len(check.asked))
	}
	asked := check.asked[0]
	wantStop := runstate.StopBinding{Attempt: 1, StoppedAt: time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC), Status: runstate.StatusFailed, Step: runstate.PhaseDeveloping}
	if asked.Binding == nil || *asked.Binding != wantStop || asked.Decider.Role != domain.RoleDevelopmentManager || asked.RunID != stoppedRun || asked.Decision != "repair" {
		t.Fatalf("the check was asked %+v, want the stop named and the development manager deciding", asked)
	}
	counters := budgets.counters(t, "yoyodyne-ifd.90")
	if counters.RepairGrants != 0 || len(counters.Decisions) != 0 || len(tracker.updates) != 0 {
		t.Fatalf("a refused decision spent or wrote something: counters %+v, updates %#v", counters, tracker.updates)
	}
}

// A stop of a run that stopped before it reached any step, which the entry
// shows as runstate.StepBeforeFirst, is read and reaches the check like any
// other, rather than the whole block being refused as unreadable, which left
// every decision in it, and each pass that carried one, unrecorded.
func TestADecisionOnAStopBeforeTheFirstStepReachesTheCheck(t *testing.T) {
	t.Parallel()

	budgets := newTriageBudgetGate(t, runstate.TriageCaps{ReviewRounds: 4, RepairGrants: 1, Reruns: 1, MergeRearms: 1}, 2)
	tracker := &fakeTracker{items: map[string]beads.WorkItem{
		"yoyodyne-ifd.90": {ID: "yoyodyne-ifd.90", Title: "the item that stopped", Status: "open"},
	}}
	check := &recordingStopDecisions{refusal: errors.New("the check's own answer")}
	options := triageOptions(t, tracker, budgets, trackerReply("Run it again.",
		`{"action":"triage","id":"yoyodyne-ifd.90","run":"`+stoppedRun+`","decision":"rerun","stop":{"attempt":1,"stopped_at":"2026-12-25T07:07:10.30026Z","status":"failed","step":"before-first-step"},"reason":"the run died making its worktree, before any step"}`))
	options.Reports = &fakeReports{}
	options.StopDecisions = check
	reply := triageSend(t, options)

	if len(check.asked) != 1 {
		t.Fatalf("the check was asked %d times, want once; actions = %#v", len(check.asked), reply.Actions)
	}
	if asked := check.asked[0]; asked.Binding == nil || asked.Binding.Step != runstate.StepBeforeFirst || asked.Binding.Status != runstate.StatusFailed {
		t.Fatalf("the check was asked %+v, want the stop before its first step", asked)
	}
	if len(reply.Actions) != 1 || !strings.Contains(reply.Actions[0].Failure, "the check's own answer") {
		t.Fatalf("actions = %#v, want the decision answered by the check", reply.Actions)
	}
}

// The reply that failed the development manager's passes from 23:08 PST on
// December 24 carried, in one tracker block, a decision on a run that stopped
// before any step, an escalation of another item to the architect, and the
// report for the architect that escalation needs. The empty step got the whole
// block refused, the re-sent block left the already-filed report behind, and
// the escalation was then refused for want of it, failing the pass. With the
// step the entry now shows, the same reply is carried out whole: the turn does
// not fail, the escalation blocks its item, and the other decision reaches the
// check.
func TestAPassDecidingAStopBeforeTheFirstStepBesideAnEscalationCompletes(t *testing.T) {
	t.Parallel()

	budgets := newTriageBudgetGate(t, runstate.TriageCaps{ReviewRounds: 4, RepairGrants: 1, Reruns: 1, MergeRearms: 1}, 2)
	tracker := &fakeTracker{items: map[string]beads.WorkItem{
		"yoyodyne-ifd.90": {ID: "yoyodyne-ifd.90", Title: "the item whose run died before any step", Status: "open"},
		"yoyodyne-ifd.91": {ID: "yoyodyne-ifd.91", Title: "the item that needs a design ruling", Status: "open"},
	}}
	check := &recordingStopDecisions{}
	answer := reportReply(trackerReply("Run one again and send the other to the architect.",
		`{"action":"triage","id":"yoyodyne-ifd.90","run":"`+stoppedRun+`","decision":"rerun","stop":{"attempt":1,"stopped_at":"2026-12-25T07:07:10.30026Z","status":"failed","step":"before-first-step"},"reason":"the run died making its worktree, before any step"}`,
		`{"action":"triage","id":"yoyodyne-ifd.91","run":"`+stoppedRun+`","decision":"escalate","to":"architect","stop":{"attempt":4,"stopped_at":"2026-12-25T07:12:32.649658Z","status":"failed","step":"cleaning_up"},"reason":"the design does not say where the home goes"}`),
		`{"severity":"warning","for":"architect","message":"yoyodyne-ifd.91 waits on you to name where the home goes."}`)
	options := triageOptions(t, tracker, budgets, answer)
	options.Reports = &fakeReports{}
	options.StopDecisions = check
	reply := triageSend(t, options)

	if len(check.asked) != 2 || check.asked[0].Binding == nil || check.asked[0].Binding.Step != runstate.StepBeforeFirst {
		t.Fatalf("the check was asked %+v, want both decisions, the first on the stop before its first step", check.asked)
	}
	if len(tracker.blocked) != 1 || tracker.blocked[0][0] != "yoyodyne-ifd.91" {
		t.Fatalf("blocked = %#v, want the escalated item blocked; actions = %#v", tracker.blocked, reply.Actions)
	}
	for _, action := range reply.Actions {
		if strings.Contains(action.Failure, "cannot read") || strings.Contains(action.Failure, "without a report") {
			t.Fatalf("action %#v was refused as the failing passes' replies were", action)
		}
	}
}

// "attempts" is a repair's alone, and "stop" belongs to a decision that answers
// a stop of a named run.
func TestAttemptsAndStopAreTakenOnlyWhereTheyMeanSomething(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		action TrackerAction
		want   string
	}{
		{TrackerAction{Action: actionTriage, ID: "yoyodyne-ifd.90", Run: stoppedRun, Decision: decisionWait, Attempts: 2, Reason: "r"}, `only "repair" names "attempts"`},
		{TrackerAction{Action: actionTriage, ID: "yoyodyne-ifd.90", Run: stoppedRun, Decision: decisionRepair, Attempts: 99, Reason: "r"}, "from 1 to 16 attempts"},
		{TrackerAction{Action: actionTriage, ID: "yoyodyne-ifd.90", Run: stoppedRun, Decision: decisionStop, Stop: &runstate.StopBinding{Attempt: 1, StoppedAt: time.Now(), Status: runstate.StatusFailed, Step: runstate.PhaseDeveloping}, Reason: "r"}, "answers none"},
		{TrackerAction{Action: actionTriage, ID: "yoyodyne-ifd.90", Run: stoppedRun, Decision: decisionRepair, Stop: &runstate.StopBinding{Attempt: 1}, Reason: "r"}, "stopped_at"},
	} {
		err := testCase.action.Validate()
		if err == nil || !strings.Contains(err.Error(), testCase.want) {
			t.Fatalf("Validate(%+v) = %v, want a refusal containing %q", testCase.action, err, testCase.want)
		}
	}
}

// Clearing a kept change is checked with whether its item is still open, as the
// tracker reads it, since the harness clears a kept change only for a closed
// item, and so it reaches the check on a closed item rather than being refused
// for the item being closed; every other decision is checked without reading
// the item for it.
func TestClearingAKeptChangeIsCheckedWithWhetherItsItemIsOpen(t *testing.T) {
	t.Parallel()
	for _, testCase := range []struct {
		decision string
		status   string
		want     *bool
	}{
		{"retire-kept-change", "open", func() *bool { open := true; return &open }()},
		{"retire-kept-change", "closed", func() *bool { open := false; return &open }()},
		{"wait", "open", nil},
	} {
		budgets := newTriageBudgetGate(t, runstate.TriageCaps{ReviewRounds: 4, RepairGrants: 1, Reruns: 1, MergeRearms: 1}, 2)
		tracker := &fakeTracker{items: map[string]beads.WorkItem{
			"yoyodyne-ifd.90": {ID: "yoyodyne-ifd.90", Title: "the item that stopped", Status: testCase.status},
		}}
		check := &recordingStopDecisions{refusal: errors.New("refused for the test")}
		options := triageOptions(t, tracker, budgets, trackerReply("Decide it.",
			`{"action":"triage","id":"yoyodyne-ifd.90","run":"`+stoppedRun+`","decision":"`+testCase.decision+`","stop":{"attempt":1,"stopped_at":"2026-12-21T10:00:00Z","status":"failed","step":"developing"},"reason":"r"}`))
		options.Reports = &fakeReports{}
		options.StopDecisions = check
		triageSend(t, options)
		if len(check.asked) != 1 {
			t.Fatalf("%s on a %s item: the check was asked %d times, want once", testCase.decision, testCase.status, len(check.asked))
		}
		got := check.asked[0].ItemOpen
		if (got == nil) != (testCase.want == nil) || (got != nil && *got != *testCase.want) {
			t.Fatalf("%s on a %s item: the check was asked with ItemOpen %v, want %v", testCase.decision, testCase.status, got, testCase.want)
		}
	}
}
