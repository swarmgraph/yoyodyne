package readmodel

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var returnedAt = time.Date(2026, 12, 9, 18, 30, 0, 0, time.UTC)

// heldWith is a writer's conversation holding one revision for the development
// manager, carrying the given returned runs and last findings.
func heldWith(findings string, runs ...runstate.ReturnedRun) []runstate.Conversation {
	return []runstate.Conversation{{ConversationID: "chat-writer", Role: domain.RoleArchitect, PendingWrites: []runstate.PendingWrite{{
		ID: "document-4.1", Artifact: "held-design", Body: "# Held design", Reason: "answers the reviewer",
		ReturnedFindings: findings, ReturnedRuns: runs,
		ReturnsHold: &runstate.DocumentReturnsHold{Why: "it was written against the same copy", HeldAt: returnedAt},
	}}}}
}

// A held revision carrying every run the stop counted lists each by name with
// what it found, oldest first, and says nothing is missing.
func TestAHeldDocumentReturnedThreeTimesListsEveryRunInOrder(t *testing.T) {
	t.Parallel()

	runs := []runstate.ReturnedRun{
		{Run: "run-first", Findings: "names no owner", At: returnedAt.Add(-3 * time.Hour)},
		{Run: "run-second", Findings: "a coined word", At: returnedAt.Add(-2 * time.Hour)},
		{Run: "run-third", Findings: "never says who decides", At: returnedAt.Add(-time.Hour)},
	}
	rendered := RenderHeldDocuments(HeldDocuments(heldWith("never says who decides", runs...), nil))
	last := -1
	for _, run := range runs {
		at := strings.Index(rendered, "run "+run.Run+", returned")
		if at < 0 || !strings.Contains(rendered[at:], run.Findings) {
			t.Fatalf("her list does not name %s with %q:\n%s", run.Run, run.Findings, rendered)
		}
		if at < last {
			t.Fatalf("%s is listed before the run returned ahead of it:\n%s", run.Run, rendered)
		}
		last = at
	}
	if strings.Contains(rendered, "not shown") || strings.Contains(rendered, "were not kept") {
		t.Errorf("her list says findings are missing when every run is kept:\n%s", rendered)
	}
}

// A held revision carrying one returned run, as a conversation recorded before
// each run was kept carries after its next return, lists that run and says the
// two before it are not shown, rather than reading as stopped by one run.
func TestAHeldDocumentWithOneReturnedRunKeptSaysTheEarlierOnesAreNotShown(t *testing.T) {
	t.Parallel()

	rendered := RenderHeldDocuments(HeldDocuments(heldWith("", runstate.ReturnedRun{Run: "run-released", Findings: "still no owner", At: returnedAt}), nil))
	for _, want := range []string{"run run-released, returned", "still no owner", "The 2 returned run(s) before these were recorded before each run's findings were kept"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("her list does not say %q:\n%s", want, rendered)
		}
	}
}

// A conversation saved by a build that kept only the last returned run's
// findings still reads: the held revision is listed with those findings, said
// to be the last run's, and the earlier runs said not to have been kept.
func TestAHeldDocumentSavedByAnOlderBuildListsTheLastFindings(t *testing.T) {
	t.Parallel()

	saved := `{"conversation_id":"chat-writer","role":"architect","document_returns":{"held-design":3},"document_last_return":{"held-design":"run-returned"},
		"pending_writes":[{"id":"document-4.1","conversation_id":"chat-writer","turn":4,"action":"revise","artifact":"held-design","body":"# Held design","reason":"answers the reviewer",
		"returned_findings":"the design never says who decides a stop",
		"returns_hold":{"held_at":"2026-12-09T18:30:00Z","why":"it was written against the same copy","last_run":"run-returned"}}]}`
	var conversation runstate.Conversation
	if err := json.Unmarshal([]byte(saved), &conversation); err != nil {
		t.Fatal(err)
	}
	held := HeldDocuments([]runstate.Conversation{conversation}, nil)
	if len(held) != 1 || len(held[0].Runs) != 0 || held[0].Findings != "the design never says who decides a stop" || held[0].LastRun != "run-returned" {
		t.Fatalf("held = %+v, want the one revision with its last findings and no runs", held)
	}
	rendered := RenderHeldDocuments(held)
	for _, want := range []string{"chat-writer/document-4.1", "the last returned run is run-returned", "What came back last time (the earlier returned runs were not kept)", "the design never says who decides a stop", "# Held design"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("her list does not say %q:\n%s", want, rendered)
		}
	}
}
