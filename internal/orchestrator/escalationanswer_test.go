package orchestrator

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// escalatedToRole is a docket with one stopped run whose entry the development
// manager settled by escalating it to a role, and the item's triage record
// keeping that escalation.
func escalatedToRole(t *testing.T, workItemID string, to domain.AgentRole, at time.Time) (*runstate.DocketStore, *runstate.Store, decidedItems, runstate.State) {
	t.Helper()
	stopped := at.Add(-time.Hour)
	store, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("runstate.NewStore() error = %v", err)
	}
	run := runstate.State{
		SchemaVersion: runstate.StateSchemaVersion,
		RunID:         "run-429256a1b2c3d4e5f60718293a4b5c6d",
		ProductID:     "yoyodyne",
		RepositoryID:  "yoyodyne",
		WorkItemID:    workItemID,
		WorkItemTitle: "The macOS-only race check",
		Backend:       domain.BackendClaudeCode,
		Status:        runstate.StatusFailed,
		StartedAt:     stopped.Add(-time.Hour),
		UpdatedAt:     stopped,
		CompletedAt:   &stopped,
		Blocker:       "Yoyodyne stopped this item: a configured check still failed after every permitted attempt.",
	}
	if err := store.Create(run); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	docket, err := runstate.NewDocketStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewDocketStore() error = %v", err)
	}
	entry := stoppedEntry(run)
	if _, err := docket.RecordOnce(entry); err != nil {
		t.Fatalf("RecordOnce() error = %v", err)
	}
	reason := "whether the race check runs only on macOS is a question of intent"
	if _, err := docket.Close(triage.Closure{
		SchemaVersion: triage.ClosureSchemaVersion, Key: entry.Key, ProductID: entry.ProductID,
		RunID: run.RunID, WorkItemID: run.WorkItemID, Decision: runstate.TriageDecisionEscalate,
		Reason: reason, DecidedBy: "the development manager in conversation chat-dm", ClosedAt: at,
	}); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	decisions := decidedItems{workItemID: {WorkItemID: workItemID, Decisions: []runstate.TriageDecision{{
		Decision: runstate.TriageDecisionEscalate, RunID: run.RunID, Reason: reason,
		DecidedBy: "development-manager", Conversation: "chat-dm", Turn: 4, DecidedAt: at, EscalatedTo: to,
	}}}}
	return docket, store, decisions, run
}

// onlyEntry is the docket's one entry.
func onlyEntry(t *testing.T, docket *runstate.DocketStore) triage.Entry {
	t.Helper()
	entries, err := docket.List()
	if err != nil || len(entries) != 1 {
		t.Fatalf("docket.List() = %#v, %v, want the one entry", entries, err)
	}
	return entries[0]
}

// The yoyodyne-ifd.429.256 shape, November 23: the development manager escalated
// a stopped run to the Lead Product Manager and her answer sat unseen. Her note
// on the item now puts the stop back on the development manager's list as a
// question, naming what she did and when, ahead of the walk through the list;
// it does so once, and a second act while the stop is already back adds nothing.
func TestTheLeadProductManagersAnswerPutsTheEscalatedStopBackOnTheList(t *testing.T) {
	t.Parallel()

	escalated := time.Date(2026, 11, 23, 8, 5, 0, 0, time.UTC)
	docket, store, decisions, run := escalatedToRole(t, "yoyodyne-ifd.429.256", domain.RoleProductManager, escalated)
	answers := EscalationAnswers{Docket: docket, Runs: store, Decisions: decisions}
	if entry := onlyEntry(t, docket); entry.Undecided(escalated.Add(time.Minute)) {
		t.Fatalf("entry = %#v, want it settled by the escalation before she answers", entry.Closed)
	}

	answeredAt := escalated.Add(20 * time.Minute)
	for _, act := range []struct{ act, words string }{
		{"added a note to the item", "added a note to the item"},
		{"released the item from parking", "released the item from parking"},
		{"granted a further raise of the item's limits", "granted a further raise of the item's limits"},
	} {
		t.Run(act.act, func(t *testing.T) {
			t.Parallel()
			docket, store, decisions, run := escalatedToRole(t, "yoyodyne-ifd.429.256", domain.RoleProductManager, escalated)
			returned, err := EscalationAnswers{Docket: docket, Runs: store, Decisions: decisions}.Return(LeadAnswer{
				WorkItemID: run.WorkItemID, Act: act.act, Where: "in conversation chat-lpm, after turn 12", At: answeredAt,
			})
			if err != nil || returned != 1 {
				t.Fatalf("Return() = %d, %v, want the one entry handed back", returned, err)
			}
			entry := onlyEntry(t, docket)
			if !entry.Undecided(answeredAt) || entry.Closed == nil || !entry.Closed.ReturnsEscalation() || !entry.Critical() {
				t.Fatalf("entry = %#v, want it a question again under the closure that hands it back, ahead of the walk", entry.Closed)
			}
			for _, want := range []string{
				"escalated this to the Lead Product Manager at " + runstate.LocalStamp(escalated),
				"whether the race check runs only on macOS is a question of intent",
				"because the Lead Product Manager " + act.words + " at " + runstate.LocalStamp(answeredAt) + " in conversation chat-lpm, after turn 12",
			} {
				if !strings.Contains(entry.Closed.Reason, want) {
					t.Fatalf("reason = %q, want it to say %q", entry.Closed.Reason, want)
				}
			}
		})
	}

	returned, err := answers.Return(LeadAnswer{WorkItemID: run.WorkItemID, Act: "added a note to the item", At: answeredAt})
	if err != nil || returned != 1 {
		t.Fatalf("Return() = %d, %v, want the one entry handed back", returned, err)
	}
	// Once for the act: the same act, and a later one while the stop is back on
	// her list, hand nothing more back.
	for _, at := range []time.Time{answeredAt, answeredAt.Add(time.Hour)} {
		if returned, err := answers.Return(LeadAnswer{WorkItemID: run.WorkItemID, Act: "updated the item", At: at}); err != nil || returned != 0 {
			t.Fatalf("Return() at %s = %d, %v, want nothing handed back twice", at, returned, err)
		}
	}
	closures, err := docket.Closures()
	if err != nil || len(closures[triage.Key(triage.ClassStoppedRun, run.RunID)]) != 2 {
		t.Fatalf("closures = %#v, %v, want the escalation and the one closure handing it back", closures, err)
	}
}

// An act recorded at or before the escalation is no answer to it, and an
// escalation to another role is not hers to answer: neither hands anything back.
func TestOnlyAnActAfterAnEscalationToTheLeadProductManagerHandsItBack(t *testing.T) {
	t.Parallel()

	escalated := time.Date(2026, 11, 25, 8, 57, 0, 0, time.UTC)
	docket, store, decisions, run := escalatedToRole(t, "yoyodyne-ifd.428.126.4.39", domain.RoleProductManager, escalated)
	answers := EscalationAnswers{Docket: docket, Runs: store, Decisions: decisions}
	for _, at := range []time.Time{escalated.Add(-time.Hour), escalated} {
		if returned, err := answers.Return(LeadAnswer{WorkItemID: run.WorkItemID, Act: "added a note to the item", At: at}); err != nil || returned != 0 {
			t.Fatalf("Return() at %s = %d, %v, want an act from before the escalation to hand nothing back", at, returned, err)
		}
	}
	if entry := onlyEntry(t, docket); entry.Undecided(escalated.Add(time.Minute)) {
		t.Fatalf("entry = %#v, want it still settled by the escalation", entry.Closed)
	}

	docket, store, decisions, run = escalatedToRole(t, "yoyodyne-ifd.500", domain.RoleArchitect, escalated)
	if returned, err := (EscalationAnswers{Docket: docket, Runs: store, Decisions: decisions}).Return(LeadAnswer{
		WorkItemID: run.WorkItemID, Act: "added a note to the item", At: escalated.Add(time.Hour),
	}); err != nil || returned != 0 {
		t.Fatalf("Return() = %d, %v, want an escalation to the architect left with the architect", returned, err)
	}
}
