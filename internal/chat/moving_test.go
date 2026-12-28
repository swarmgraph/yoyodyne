package chat

import (
	"context"
	"strings"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// consoleMoving is a record of the move that is under way or not.
type consoleMoving struct{ underway bool }

func (m consoleMoving) Underway() (runstate.Moving, bool, error) {
	if !m.underway {
		return runstate.Moving{}, false, nil
	}
	return runstate.Moving{Phase: runstate.MovingDraining, CreatedBy: runstate.MovingSupervisor{ProductID: "yoyodyne", Process: 7}, CreatedAt: time.Now(), DrainLimit: time.Hour}, true, nil
}

// While the state is being moved to the new home, a message typed at the
// console is refused with one line saying so and to send it again after, and
// no turn is taken; once the move has ended the same message is answered.
func TestAMessageTypedAtTheTerminalIsRefusedWhileTheStateIsBeingMoved(t *testing.T) {
	t.Parallel()

	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", ResolvedModel: "claude-opus-5-20260514", FinalText: "Noted."},
	}}
	options := testOptions(t, provider)
	options.Moving = consoleMoving{underway: true}
	session := openTestSession(t, options)
	var out strings.Builder
	if err := session.Converse(context.Background(), testConsole(strings.NewReader("what next?\n"), &out)); err != nil {
		t.Fatalf("Converse() error = %v", err)
	}
	if len(provider.requests) != 0 {
		t.Fatalf("the provider was asked %d time(s) during the move, want none", len(provider.requests))
	}
	refused := MovingRefusal(options.Moving)
	if !strings.Contains(out.String(), refused) || strings.Count(refused, "\n") != 0 || !strings.Contains(refused, "send your message again after the move") {
		t.Fatalf("transcript = %q; want the one-line refusal %q", out.String(), refused)
	}

	options.Moving = consoleMoving{}
	after := openTestSession(t, options)
	out.Reset()
	if err := after.Converse(context.Background(), testConsole(strings.NewReader("what next?\n"), &out)); err != nil {
		t.Fatalf("Converse() after the move error = %v", err)
	}
	if len(provider.requests) != 1 {
		t.Fatalf("the provider was asked %d time(s) after the move, want the message answered once", len(provider.requests))
	}
}
