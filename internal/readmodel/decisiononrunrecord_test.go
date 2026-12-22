package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// The holds on items and the escalations the read model lists read the decision
// standing about a stopped run through the one reading of decisions
// (runstate.StandingAboutRunIn and StandingAboutItemIn): the run's own record
// first, and the item's triage record where the run's record has no decision
// for the stop. Each is driven here by a decision on the run's record and by
// one held only in the item's record.

// withDecisionOnRecord is run with one stop on its record and, where decision
// is given, that decision kept on the run's own record about it.
func withDecisionOnRecord(run runstate.State, decision string, decidedAt time.Time) runstate.State {
	stop := runstate.RunStop{Attempt: 1, StoppedAt: run.UpdatedAt}
	run.Stops = []runstate.RunStop{stop}
	if decision != "" {
		run.StopDecisions = []runstate.RecordedStopDecision{{
			ID:           "decision-" + strings.Repeat("b", 32),
			Stop:         runstate.StopBinding{Attempt: stop.Attempt, StoppedAt: stop.StoppedAt},
			Decision:     decision,
			Reason:       "recorded on the run's own record",
			DecidedBy:    "development-manager",
			Conversation: "chat-on-the-run",
			DecidedAt:    decidedAt,
		}}
	}
	return run
}

// A stopped run with a re-run decided about it is held as the harness's to
// carry out, whether the re-run is on the run's own record or only on the
// item's; a later decision on the run's own record that spends nothing puts
// the stop back in front of the development manager, whatever the item's
// record still says.
func TestAHoldReadsTheDecisionFromEitherRecord(t *testing.T) {
	t.Parallel()
	stopped := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	const item, runID = "yoyodyne-ifd.428.99.4.1.3", "run-aaaa1111"
	onItem := runstate.TriageCounters{Decisions: []runstate.TriageDecision{{
		Decision: runstate.TriageDecisionRerun, RunID: runID, DecidedAt: stopped.Add(time.Minute),
	}}}
	for _, test := range []struct {
		name     string
		onRun    string
		counters runstate.TriageCounters
		decided  bool
		want     string
	}{
		{name: "only on the item's record", counters: onItem, decided: true, want: "carrying that decision out"},
		{name: "on the run's record", onRun: runstate.TriageDecisionRerun, decided: true, want: "carrying that decision out"},
		{name: "replaced on the run's record", onRun: runstate.TriageDecisionEscalate, counters: onItem, decided: false, want: "the development manager decides what happens to it"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := withDecisionOnRecord(preservedRun(runID, item, stopped), test.onRun, stopped.Add(time.Hour))
			held := heldForAPerson([]runstate.State{run}, nil, decisions(map[string]runstate.TriageCounters{item: test.counters}), asRecorded)
			if reason := heldReason(t, held, item); !strings.Contains(reason, test.want) {
				t.Fatalf("the hold says %q, want %q", reason, test.want)
			}
			if held.Decided(item) != test.decided {
				t.Fatalf("Decided(%s) = %t, want %t", item, held.Decided(item), test.decided)
			}
		})
	}
}

// An escalation the read model reads about a stopped run is read from the run's
// own record as from the item's; a later decision on the run's own record that
// is not an escalation leaves nothing to list, whatever the item's record still
// says.
func TestTheReadModelReadsAnEscalationFromEitherRecord(t *testing.T) {
	t.Parallel()
	stopped := moment.Add(-24 * time.Hour)
	const item, runID = "yoyodyne-ifd.154", "run-154a"
	onItem := recordedDecisions{item: {Decisions: []runstate.TriageDecision{{
		Decision: runstate.TriageDecisionEscalate, RunID: runID, Reason: "only the operator can renew the forge token",
		DecidedBy: "development-manager", Conversation: "chat-dm", Turn: 3, DecidedAt: stopped.Add(time.Hour),
	}}}}
	for _, test := range []struct {
		name   string
		onRun  string
		record recordedDecisions
		listed bool
	}{
		{name: "only on the item's record", record: onItem, listed: true},
		{name: "on the run's record", onRun: runstate.TriageDecisionEscalate, record: recordedDecisions{}, listed: true},
		{name: "replaced on the run's record", onRun: runstate.TriageDecisionRetireKeptChange, record: onItem, listed: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := withDecisionOnRecord(heldRun(runID, item, stopped), test.onRun, stopped.Add(2*time.Hour))
			standing, ended, problem := Escalations([]runstate.State{run}, test.record, nil, nil, StepRecheck{})
			if problem != "" {
				t.Fatalf("Escalations() problem = %q", problem)
			}
			listed := len(standing)+len(ended) == 1 && (len(standing) == 0 || standing[0].RunID == runID) && (len(ended) == 0 || ended[0].RunID == runID)
			if test.listed != listed || len(standing)+len(ended) > 1 {
				t.Fatalf("Escalations() = %#v, %#v, want run %s read as escalated %t", standing, ended, runID, test.listed)
			}
		})
	}
}

// A refusal of a re-run, recorded on the item's triage record, shows on the
// hold while that re-run stands; once a later decision on the run's own record
// replaces the re-run, the refusal is about a decision that no longer stands,
// and the hold no longer shows it.
func TestAHoldShowsARefusalOnlyWhileItsDecisionStands(t *testing.T) {
	t.Parallel()
	stopped := time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)
	const item, runID = "yoyodyne-ifd.428.99.4.1.3", "run-aaaa1111"
	const refusal = "the stopped run's preserved checkout was retired before the re-run could start from it"
	decidedAt := stopped.Add(time.Minute)
	refused := runstate.TriageCounters{
		Decisions: []runstate.TriageDecision{{Decision: runstate.TriageDecisionRerun, RunID: runID, DecidedAt: decidedAt}},
		CarryOuts: []runstate.TriageCarryOut{{
			RunID: runID, Cause: triage.CarryOutWorktreeGone, Decision: runstate.TriageDecisionRerun, DecidedAt: decidedAt,
			Gate: "the stopped run's checkout", Refusal: refusal, Clears: "a re-run decided again", Attempts: 1, RefusedAt: decidedAt.Add(time.Minute),
		}},
	}
	for _, test := range []struct {
		name  string
		onRun string
		shown bool
	}{
		{name: "the re-run stands", shown: true},
		{name: "replaced on the run's record", onRun: runstate.TriageDecisionEscalate, shown: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			run := withDecisionOnRecord(preservedRun(runID, item, stopped), test.onRun, stopped.Add(time.Hour))
			held := heldForAPerson([]runstate.State{run}, nil, decisions(map[string]runstate.TriageCounters{item: refused}), asRecorded)
			reason := heldReason(t, held, item)
			if strings.Contains(reason, refusal) != test.shown {
				t.Fatalf("the hold says %q, want the refusal shown %t", reason, test.shown)
			}
			if refusedCount, _ := runstate.CarryOutFindingsIn([]runstate.State{run}, refused, time.Now()); (refusedCount == 1) != test.shown {
				t.Fatalf("CarryOutFindingsIn() counts %d refused, want the refusal counted %t", refusedCount, test.shown)
			}
		})
	}
}
