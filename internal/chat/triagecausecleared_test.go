package chat

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// A start failure whose cause has cleared is settled by "cause-cleared"
// (docs/designs/stopped-runs-design.md, section 5): on a run that died before it
// took its item, or on an attempt that never became a run. It closes the entry
// for good, writes a note on the item, and uses up nothing: the item's triage
// record is the same after it as before.
func TestCauseClearedSettlesAStartFailureAndSpendsNothing(t *testing.T) {
	t.Parallel()

	for _, named := range []struct {
		name  string
		run   string
		class triage.Class
	}{
		{name: "run that died before taking its item", run: stoppedRun, class: triage.ClassUnstartedRun},
		{name: "attempt that never became a run", class: triage.ClassUnstartedAttempt},
	} {
		t.Run(named.name, func(t *testing.T) {
			t.Parallel()

			runField := ""
			if named.run != "" {
				runField = `,"run":"` + named.run + `"`
			}
			answer := trackerReply("Decided.",
				`{"action":"triage","id":"yoyodyne-ifd.90"`+runField+`,"decision":"cause-cleared","reason":"the tracker answers again; the failure was its outage"}`)
			tracker := &fakeTracker{items: map[string]beads.WorkItem{
				"yoyodyne-ifd.90": {ID: "yoyodyne-ifd.90", Title: "the item that never started", Status: "open"},
			}}
			budgets := newTriageBudgetGate(t, runstate.TriageCaps{RepairGrants: 2, Reruns: 1, ReviewRounds: 4}, 2)
			docket := &fakeDocket{closes: 1}
			options := triageOptions(t, tracker, budgets, answer)
			options.Reports = &fakeReports{}
			options.Docket = docket
			options.Stoppages = fakeStoppedRuns{items: map[string]string{stoppedRun: "yoyodyne-ifd.90"}}
			reply := triageSend(t, options)

			if len(reply.Actions) != 1 || !reply.Actions[0].Applied {
				t.Fatalf("actions = %#v, want the decision recorded", reply.Actions)
			}
			if len(tracker.updates) != 1 || tracker.updates[0].id != "yoyodyne-ifd.90" {
				t.Fatalf("updates = %#v, want one note on the item", tracker.updates)
			}
			note := tracker.updates[0].change.AppendNotes
			if !strings.Contains(note, "its start failure's cause has cleared; the item waits for its ordinary turn") || !strings.Contains(note, "its outage") {
				t.Fatalf("note = %q, want the decision in plain words and the reason", note)
			}
			if len(docket.closed) != 1 {
				t.Fatalf("closed = %#v, want one closure", docket.closed)
			}
			closure := docket.closed[0]
			if closure.RunID != named.run || closure.Decision != "cause-cleared" || closure.Revisit || closure.WaitsOn != "" {
				t.Fatalf("closure = %#v, want the entry settled for good", closure)
			}
			if fmt.Sprint(closure.Classes) != fmt.Sprint([]triage.Class{named.class}) {
				t.Fatalf("classes = %#v, want only %s", closure.Classes, named.class)
			}
			counters := budgets.counters(t, "yoyodyne-ifd.90")
			if counters.RepairGrants != 0 || counters.Reruns != 0 || counters.MergeRearms != 0 || len(counters.Decisions) != 0 {
				t.Fatalf("triage record = %#v, want nothing written to it", counters)
			}
			if len(tracker.blocked) != 0 {
				t.Fatalf("blocked = %#v, want nothing blocked", tracker.blocked)
			}
		})
	}
}

// It is refused, writing nothing, where the run's record says it is another
// kind of entry or holds something, and where an item has no open attempt to
// settle, such as an item the target branch is not ready for.
func TestCauseClearedIsRefusedWhereItAnswersNothing(t *testing.T) {
	t.Parallel()

	for _, refused := range []struct {
		name    string
		run     string
		refusal string
		closes  int
		says    string
	}{
		{name: "stopped run", run: stoppedRun, refusal: "run " + stoppedRun + " took its item and stopped on it, and \"cause-cleared\" answers only " + runstate.CauseClearedAnswers, closes: 1, says: "took its item"},
		{name: "kept change", run: stoppedRun, refusal: "run " + stoppedRun + " died before it took its item, but its record says it holds its worktree /w", closes: 1, says: "its worktree /w"},
		{name: "no open entry of that run", run: stoppedRun, closes: 0, says: runstate.CauseClearedAnswers},
		{name: "item the target branch is not ready for", closes: 0, says: runstate.CauseClearedAnswers},
	} {
		t.Run(refused.name, func(t *testing.T) {
			t.Parallel()

			runField := ""
			if refused.run != "" {
				runField = `,"run":"` + refused.run + `"`
			}
			answer := trackerReply("Decided.",
				`{"action":"triage","id":"yoyodyne-ifd.90"`+runField+`,"decision":"cause-cleared","reason":"the cause has gone"}`)
			tracker := &fakeTracker{items: map[string]beads.WorkItem{
				"yoyodyne-ifd.90": {ID: "yoyodyne-ifd.90", Title: "the item", Status: "open"},
			}}
			docket := &fakeDocket{closes: refused.closes}
			options := triageOptions(t, tracker, nil, answer)
			options.Reports = &fakeReports{}
			options.Docket = docket
			options.Stoppages = fakeStoppedRuns{
				items:    map[string]string{stoppedRun: "yoyodyne-ifd.90"},
				refusals: map[string]string{stoppedRun: refused.refusal},
			}
			reply := triageSend(t, options)

			if len(reply.Actions) != 1 || reply.Actions[0].Applied {
				t.Fatalf("actions = %#v, want the decision refused", reply.Actions)
			}
			if rendered := renderTrackerOutcomes(domain.RoleDevelopmentManager, reply.Actions); !strings.Contains(rendered, refused.says) {
				t.Fatalf("the refusal does not say %q:\n%s", refused.says, rendered)
			}
			if len(tracker.updates) != 0 || len(tracker.blocked) != 0 {
				t.Fatalf("updates = %#v, blocked = %#v, want nothing written on the item", tracker.updates, tracker.blocked)
			}
			if refused.refusal != "" && len(docket.closed) != 0 {
				t.Fatalf("closed = %#v, want nothing closed once the record refused it", docket.closed)
			}
		})
	}
}
