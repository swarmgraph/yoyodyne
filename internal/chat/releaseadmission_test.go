package chat

import (
	"context"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// A release the harness would never cut is refused where it is admitted, with
// the title and origin it needs, and the role's corrected creation is admitted;
// work that only reads like a release, by its label, is admitted with the role
// told. The v0.8.0 item was admitted as "Release v0.8.0: …" and closed on
// landing with no tag cut.
func TestAReleaseTheHarnessWouldNotCutIsRefusedOrFlaggedAtAdmission(t *testing.T) {
	t.Parallel()

	const rest = `"description":"Notes for everything since v0.7.0.","goal":"` + recordedGoal + `","labels":["release"],"reason":"the operator decided the release"`
	tracker := &fakeTracker{}
	options := testOptions(t, &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Admitting the release.", `{"action":"create","kind":"feature","title":"Release v0.8.0: notes since v0.7.0",`+rest+`}`)},
		{SessionID: "session-1", FinalText: trackerReply("Retitled.", `{"action":"create","kind":"feature","title":"Cut v0.8.0: notes since v0.7.0",`+rest+`}`)},
		{SessionID: "session-1", FinalText: trackerReply("And the bug.", `{"action":"create","kind":"bug","title":"The release step names the wrong commit","description":"Fix it.","goal":"`+recordedGoal+`","labels":["bug","release"],"reason":"a factory bug"}`)},
		{SessionID: "session-1", FinalText: "Both are in the queue."},
	}})
	options.Tracker = tracker
	options.Goals = recordedGoals(recordedGoal)
	options.Admission = Admission{WorkItems: domain.ApprovalAutomatic}
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "admit the v0.8.0 release")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.Actions) != 3 || reply.Actions[0].Applied || !reply.Actions[1].Applied || !reply.Actions[2].Applied {
		t.Fatalf("actions = %#v, want the misnamed release refused, its correction and the bug admitted", reply.Actions)
	}
	for _, want := range []string{"nothing was written", "its title names v0.8.0 to release", `"Cut v0.8.0: …"`, "the Lead Product Manager admitted"} {
		if !strings.Contains(reply.Actions[0].Failure, want) {
			t.Errorf("refusal %q never says %q", reply.Actions[0].Failure, want)
		}
	}
	if strings.Contains(reply.Actions[1].Summary, "note that") {
		t.Errorf("the recognised release was flagged: %q", reply.Actions[1].Summary)
	}
	if !strings.Contains(reply.Actions[2].Summary, "note that it is labelled release") || !strings.Contains(reply.Actions[2].Summary, "no tag would be cut") {
		t.Errorf("summary = %q, want the bug labelled release flagged", reply.Actions[2].Summary)
	}
	if len(tracker.created) != 2 || tracker.created[0].Origin.AdmittedBy != domain.RoleProductManager {
		t.Fatalf("created = %#v, want two items admitted by the Lead Product Manager", tracker.created)
	}
}
