package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// fakeStartDecisions records every start decision it is handed, or refuses
// them all with one reason.
type fakeStartDecisions struct {
	recorded []runstate.TriageDecision
	refusal  error
}

func (f *fakeStartDecisions) RecordStart(_ context.Context, workItemID string, decision runstate.TriageDecision) error {
	if f.refusal != nil {
		return f.refusal
	}
	f.recorded = append(f.recorded, decision)
	return nil
}

const startItem = "yoyodyne-ifd.430.81"

func startOptions(t *testing.T, tracker Tracker, starts StartDecisions, action string) Options {
	t.Helper()
	budgets := newTriageBudgetGate(t, runstate.TriageCaps{ReviewRounds: 4, RepairGrants: 1, Reruns: 1, MergeRearms: 1}, 2)
	options := triageOptions(t, tracker, budgets, trackerReply("Starting it directly.", action))
	options.Starts = starts
	return options
}

func readyItemTracker() *fakeTracker {
	return &fakeTracker{items: map[string]beads.WorkItem{
		startItem: {ID: startItem, Title: "the fix for the failing pull", Status: "open"},
	}}
}

const startAction = `{"action":"triage","id":"` + startItem + `","decision":"start","reason":"the pull of ready work is failing and this item is its fix"}`

// She records a decision to start an item that has never had a run: it is
// handed to the harness keyed by the item and naming her, and the item's notes
// say she decided it, in which conversation, and why.
func TestTheDevelopmentManagerRecordsADecisionToStartAnItemDirectly(t *testing.T) {
	t.Parallel()

	starts := &fakeStartDecisions{}
	tracker := readyItemTracker()
	reply := triageSend(t, startOptions(t, tracker, starts, startAction))

	if len(reply.Actions) != 1 || !reply.Actions[0].Applied {
		t.Fatalf("actions = %#v, want the start recorded", reply.Actions)
	}
	if len(starts.recorded) != 1 {
		t.Fatalf("recorded = %#v, want one start decision", starts.recorded)
	}
	decided := starts.recorded[0]
	if decided.Decision != runstate.TriageDecisionStart || decided.RunID != runstate.StartDecisionKey(startItem) ||
		!strings.Contains(decided.Reason, "pull of ready work is failing") || !strings.Contains(strings.ToLower(decided.DecidedBy), "development manager") {
		t.Fatalf("decision = %#v, want start keyed by the item, with her reason and her name", decided)
	}
	if len(tracker.updates) != 1 {
		t.Fatalf("updates = %#v, want the decision noted on the item", tracker.updates)
	}
	notes := tracker.updates[0].change.AppendNotes
	for _, want := range []string{"to be started directly", "by the development manager in conversation", "pull of ready work is failing"} {
		if !strings.Contains(notes, want) {
			t.Fatalf("the item's note is missing %q:\n%s", want, notes)
		}
	}
}

// A refusal the harness gives is said back to her in its own words, and
// nothing is noted on the item.
func TestADecisionToStartAnItemIsRefusedWithTheHarnessReason(t *testing.T) {
	t.Parallel()

	starts := &fakeStartDecisions{refusal: errors.New(startItem + " is parked, so nothing starts it until it is unparked: deferred")}
	tracker := readyItemTracker()
	reply := triageSend(t, startOptions(t, tracker, starts, startAction))

	if len(reply.Actions) != 1 || reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Failure, "is parked") {
		t.Fatalf("actions = %#v, want the start refused saying the item is parked", reply.Actions)
	}
	if len(tracker.updates) != 0 {
		t.Fatalf("updates = %#v, want nothing noted for a refused decision", tracker.updates)
	}
}

// A start names the item and no run: one naming a run is refused, since a
// stopped run is decided with a rerun.
func TestADecisionToStartAnItemNamingARunIsRefused(t *testing.T) {
	t.Parallel()

	starts := &fakeStartDecisions{}
	action := `{"action":"triage","id":"` + startItem + `","run":"` + stoppedRun + `","decision":"start","reason":"start it"}`
	reply, err := openTestSession(t, startOptions(t, readyItemTracker(), starts, action)).Send(context.Background(), "Work the docket.")
	if refusal := refusalOf(reply, err); !strings.Contains(refusal, "decided with a rerun") {
		t.Fatalf("Send() refusal = %q, want the start naming a run refused", refusal)
	}
	if len(starts.recorded) != 0 {
		t.Fatalf("recorded = %#v, want nothing recorded", starts.recorded)
	}
}
