package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const questionReply = "This one is yours.\n\n```yoyodyne-concern\n" +
	`{"concerns":[{"kind":"unplaceable","subject":"A page for hosted billing","detail":"No goal names billing.","question":"Which goal does it serve?","options":["Add one","Leave it out"]}]}` +
	"\n```\n"

// An answer from the page leaves the record the command's answer leaves: the
// same events in the conversation's log and the same saved record, except that
// the page's says where it was given.
func TestAnAnswerFromThePageLeavesTheRecordTheCommandsAnswerLeaves(t *testing.T) {
	t.Parallel()

	for name, answer := range map[string]string{"an offered answer by its number": "2", "the operator's own words": "It serves [legibility]; keep it small."} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			asked := func() (string, readmodel.OperatorDecision) {
				root := t.TempDir()
				var stdout, stderr bytes.Buffer
				asking := openShownTestSession(t, root, t.TempDir(), &recordingChatBackend{result: backendapi.RunResult{SessionID: "session-1", FinalText: questionReply}}, &recordingChatTracker{}, nil, false)
				if code := runChatMessage(context.Background(), asking, domain.RoleProductManager, "what about billing?", false, &stdout, &stderr); code != 0 {
					t.Fatalf("runChatMessage() code = %d, stderr = %q", code, stderr.String())
				}
				waiting, _ := readmodel.ReadOperatorDecisions(readmodel.Sources{Conversations: conversationStore(t, root)})
				if len(waiting) != 1 {
					t.Fatalf("waiting = %+v, want the one question", waiting)
				}
				return root, waiting[0]
			}

			// Neither answer reaches the provider: this one fails any turn.
			silent := &recordingChatBackend{}
			typedIn, _ := asked()
			var stdout, stderr bytes.Buffer
			typing := openShownTestSession(t, typedIn, t.TempDir(), silent, &recordingChatTracker{}, nil, false)
			if code := runChatMessage(context.Background(), typing, domain.RoleProductManager, "answer c1.1 "+answer, false, &stdout, &stderr); code != 0 {
				t.Fatalf("the command's answer: code = %d, stderr = %q", code, stderr.String())
			}
			pressedIn, question := asked()
			pressing := openShownTestSession(t, pressedIn, t.TempDir(), silent, &recordingChatTracker{}, nil, false)
			said, err := answerInSession(pressing, question, answer, "the dashboard")
			if err != nil {
				t.Fatalf("answerInSession() error = %v", err)
			}
			if !strings.Contains(said, "A page for hosted billing (c1.1)") || !strings.Contains(said, "at its next turn. An answer starts no turn") {
				t.Fatalf("the page is told %q, want what was answered and what happens next", said)
			}
			if silent.turns != 0 {
				t.Fatalf("an answer started %d turn(s)", silent.turns)
			}

			typed, pressed := whatIsKept(t, typedIn), whatIsKept(t, pressedIn)
			if strings.Count(pressed, `"given_on":"the dashboard"`) != 1 || strings.Contains(typed, "given_on") {
				t.Fatalf("where each was given is not kept apart:\n%s\n%s", typed, pressed)
			}
			if got := strings.Replace(pressed, `,"given_on":"the dashboard"`, "", 1); got != typed {
				t.Fatalf("the page's answer left\n%s\nand the command's\n%s", got, typed)
			}
			if again, _ := readmodel.ReadOperatorDecisions(readmodel.Sources{Conversations: conversationStore(t, pressedIn)}); len(again) != 0 {
				t.Fatalf("the answered question still waits: %+v", again)
			}
			if _, err := answerInSession(openShownTestSession(t, pressedIn, t.TempDir(), silent, &recordingChatTracker{}, nil, false), question, answer, "the dashboard"); err == nil || !strings.Contains(err.Error(), "not waiting") {
				t.Fatalf("a second answer = %v, want it refused", err)
			}
		})
	}
}

var whatDiffersByRun = regexp.MustCompile(`chat-[0-9a-f]+|[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+(Z|[+-][0-9:]+)|\[?[0-9]+(\.[0-9]+)?(ms|µs|s)\b`)

// whatIsKept is the conversation's saved record and its log, less the
// identifier and the times one run gives them.
func whatIsKept(t *testing.T, root string) string {
	t.Helper()
	store := conversationStore(t, root)
	record, err := store.Load(runstate.ConversationIdentity{Agent: "product-manager", Role: domain.RoleProductManager})
	if err != nil {
		t.Fatal(err)
	}
	events, err := store.LoadEvents(record.ConversationID)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := json.Marshal(struct{ Record, Events any }{record, events})
	if err != nil {
		t.Fatal(err)
	}
	return whatDiffersByRun.ReplaceAllString(string(kept), "-")
}
