package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

func questionOn(item string) string {
	return concernReply("This one is yours.",
		`{"kind":"unplaceable","subject":"A page for hosted billing","detail":"No goal names billing.","question":"Which goal does it serve?","options":["Add one","Leave it out"],"work_item":"`+item+`"}`)
}

// A question may name the one work item it is about. The harness checks the
// tracker holds it before the operator is asked, and hands a question naming
// one it does not hold back to the role in the same message.
func TestAQuestionNamesOnlyAWorkItemTheTrackerHolds(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: questionOn("yoyodyne-gone")},
		{SessionID: "session-1", FinalText: questionOn("yoyodyne-here")},
	}}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, t.TempDir())
	options.Tracker = &fakeTracker{items: map[string]beads.WorkItem{"yoyodyne-here": {ID: "yoyodyne-here", Title: "Hosted billing"}}}
	session := openTestSession(t, options)
	reply, err := session.Send(context.Background(), "what about billing?")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.ConcernRefusals) != 1 || !strings.Contains(reply.ConcernRefusals[0], "names the work item yoyodyne-gone, which could not be confirmed") {
		t.Fatalf("refusals = %#v, want one naming the item the tracker does not hold", reply.ConcernRefusals)
	}
	if len(provider.requests) != 2 || !strings.Contains(provider.requests[1].Prompt, "# Concerns refused") {
		t.Fatalf("the refusal was not handed back to the role: %d requests", len(provider.requests))
	}
	open := session.Concerns()
	if len(open) != 1 || open[0].Concern.WorkItem != "yoyodyne-here" || open[0].RaisedAt.IsZero() {
		t.Fatalf("waiting questions = %#v, want the one naming an item that exists, with when it was asked", open)
	}
	// A later process reads the same tie and the same time from the record.
	restored := openTestSession(t, options).Concerns()
	if len(restored) != 1 || restored[0].Concern.WorkItem != "yoyodyne-here" || !restored[0].RaisedAt.Equal(open[0].RaisedAt) {
		t.Fatalf("restored = %#v, want %#v", restored, open)
	}
	if err := (Concern{Kind: ConcernUnplaceable, Subject: "s", Detail: "d", Question: "q?", WorkItem: "the billing item"}).Validate(); err == nil || !strings.Contains(err.Error(), "not a work item's identifier") {
		t.Fatalf("Validate() = %v, want the words refused as an identifier", err)
	}
}

// An answer from a surface that showed the question answers that question as it
// was shown, or nothing.
func TestAShownQuestionIsAnsweredOnlyAsItWasShown(t *testing.T) {
	t.Parallel()

	options := testOptions(t, &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: concernReply("Yours.",
		`{"kind":"unplaceable","subject":"A page for hosted billing","detail":"No goal names billing.","question":"Which goal does it serve?","options":["Add one","Leave it out"]}`)}}})
	root := t.TempDir()
	options.Store = newTestStore(t, root)
	session := openTestSession(t, options)
	if _, err := session.Send(context.Background(), "what about billing?"); err != nil {
		t.Fatal(err)
	}
	waiting := session.Concerns()[0]
	shown := ShownConcern{ConversationID: waiting.ConversationID, ConcernID: waiting.ID, Digest: waiting.recorded().ShownDigest()}
	reworded, elsewhere := shown, shown
	reworded.Digest = "sha256:other"
	elsewhere.ConversationID = "chat-other"
	for want, each := range map[error]ShownConcern{ErrShownConcernChanged: reworded, ErrShownConcernNotWaiting: elsewhere} {
		if _, err := session.AnswerShownConcern(each, "2", "the dashboard"); !errors.Is(err, want) || !strings.Contains(err.Error(), "Nothing was answered") {
			t.Fatalf("AnswerShownConcern(%+v) = %v, want %v", each, err, want)
		}
	}
	if len(session.Concerns()) != 1 {
		t.Fatal("a refused answer settled the question")
	}
	outcome, err := session.AnswerShownConcern(shown, "2", "the dashboard")
	if err != nil || outcome.Answer != "Leave it out" {
		t.Fatalf("AnswerShownConcern() = %+v, %v, want the second answer in its own words", outcome, err)
	}
	if payload := onlyEventPayload(t, root, session, execution.EventConcernAnswered); !strings.Contains(payload, `"given_on":"the dashboard"`) {
		t.Fatalf("the record does not say where the answer was given: %s", payload)
	}
	if _, err := session.AnswerShownConcern(shown, "1", "the dashboard"); !errors.Is(err, ErrShownConcernNotWaiting) {
		t.Fatalf("a second answer = %v, want it refused as no longer waiting", err)
	}
}
