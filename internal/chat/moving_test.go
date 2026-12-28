package chat

import (
	"context"
	"errors"
	"io"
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

// While the state is being moved, a command that starts work or records
// something is refused with one line and does nothing, at the console and in a
// single message alike; a command that only reads still answers, and once the
// move has ended the refused command is carried out.
func TestACommandThatWritesIsRefusedWhileTheStateIsBeingMoved(t *testing.T) {
	t.Parallel()

	work := &fakeWork{survey: Survey{Available: []WorkItemSummary{{ID: "yoyodyne-9", Title: "Ready work"}}}}
	intake := &fakeIntake{}
	options := testOptions(t, &fakeBackend{})
	options.Work, options.Intake = work, intake
	options.Moving = consoleMoving{underway: true}
	session := openTestSession(t, options)

	var out strings.Builder
	if err := session.Converse(context.Background(), testConsole(strings.NewReader("/work yoyodyne-1\n/hold a reason\n/status\n/nonsense\n/exit\n"), &out)); err != nil {
		t.Fatalf("Converse() error = %v", err)
	}
	transcript := out.String()
	for _, required := range []string{
		"/work was not carried out: the harness's state is being moved to the new home",
		"/hold was not carried out: the harness's state is being moved to the new home",
		"try again after the move",
		"yoyodyne-9",
		"/nonsense is not a command",
	} {
		if !strings.Contains(transcript, required) {
			t.Fatalf("transcript = %q; want %q in it", transcript, required)
		}
	}

	out.Reset()
	if err := session.Command(context.Background(), "/hold a reason", &out); err == nil || !strings.Contains(err.Error(), "being moved to the new home") || out.Len() != 0 {
		t.Fatalf("/hold in a single message = %v, printed %q; want it refused for the move", err, out.String())
	}
	if err := session.Command(context.Background(), "/work yoyodyne-1", io.Discard); err == nil {
		t.Fatal("/work in a single message was carried out during the move")
	}
	if err := session.Command(context.Background(), "/status", &out); err != nil || !strings.Contains(out.String(), "yoyodyne-9") {
		t.Fatalf("/status in a single message = %v, printed %q; want it answered", err, out.String())
	}
	if _, held, _ := intake.Held(); held || len(work.started) != 0 {
		t.Fatalf("during the move intake held = %v and runs started = %v, want neither", held, work.started)
	}

	session.options.Moving = unreadableMoving{}
	if err := session.Command(context.Background(), "/hold", io.Discard); err == nil || !strings.Contains(err.Error(), "could not be read") {
		t.Fatalf("/hold with an unreadable record = %v, want it refused saying so", err)
	}

	session.options.Moving = consoleMoving{}
	if err := session.Command(context.Background(), "/hold a reason", io.Discard); err != nil {
		t.Fatalf("/hold after the move error = %v", err)
	}
	if _, held, _ := intake.Held(); !held {
		t.Fatal("/hold after the move did not hold intake")
	}
}

// Every command the conversation has either answers during the move or is
// refused for it, and the ones that answer are exactly those that record
// nothing in the state.
func TestOnlyCommandsThatRecordNothingAreCarriedOutWhileTheStateIsBeingMoved(t *testing.T) {
	t.Parallel()

	options := testOptions(t, &fakeBackend{})
	options.Moving = consoleMoving{underway: true}
	session := openTestSession(t, options)
	for name := range carriedOutWhileMoving {
		if _, known := singleMessage[name]; !known {
			t.Errorf("%s is named as carried out during the move and is no command", name)
		}
		if err := session.commandMovingRefusal(name); err != nil {
			t.Errorf("%s was refused during the move: %v", name, err)
		}
	}
	for _, name := range []string{"/work", "/stop", "/stop-everything", "/hold", "/release", "/redirect", "/directive", "/resolve", "/withdraw", "/landed", "/drop", "/refresh"} {
		if err := session.commandMovingRefusal(name); err == nil {
			t.Errorf("%s is carried out during the move", name)
		}
	}
}

// A conversation opened during the move puts no waiting decision to the
// person and records none; a console still open when the move ends puts it then.
func TestWaitingDecisionsAreLeftWaitingWhileTheStateIsBeingMoved(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	tracker := &fakeTracker{}
	proposed := openTestSession(t, perItemApprovalOptions(t, root, tracker, oneProposalTurn))
	if _, err := proposed.Send(context.Background(), "what should we do about usage limits?"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}

	options := perItemApprovalOptions(t, root, tracker, "nothing to say")
	options.Moving = consoleMoving{underway: true}
	session := openTestSession(t, options)
	var out strings.Builder
	if err := session.Converse(context.Background(), testConsole(strings.NewReader("y\n"), &out)); err != nil {
		t.Fatalf("Converse() during the move error = %v", err)
	}
	if strings.Count(out.String(), "stays waiting") != 1 || strings.Contains(out.String(), "Pause on a usage limit") {
		t.Fatalf("transcript = %q; want one line saying what waits stays waiting, and no question", out.String())
	}
	if len(tracker.created) != 0 || len(session.Proposals()) != 1 {
		t.Fatalf("created %v with %d proposal(s) waiting; want nothing created and the proposal still waiting", tracker.created, len(session.Proposals()))
	}

	session.options.Moving = consoleMoving{}
	out.Reset()
	if err := session.Converse(context.Background(), testConsole(strings.NewReader("y\n"), &out)); err != nil {
		t.Fatalf("Converse() after the move error = %v", err)
	}
	if len(tracker.created) != 1 {
		t.Fatalf("created %v after the move, want the approved item", tracker.created)
	}
}

// A move that begins while a prompt waits for its answer leaves the proposal
// waiting, and the same console puts it again once the move has ended.
func TestAnAnswerGivenAfterTheMoveBeganDecidesNothing(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	tracker := &fakeTracker{}
	proposed := openTestSession(t, perItemApprovalOptions(t, root, tracker, oneProposalTurn))
	if _, err := proposed.Send(context.Background(), "what should we do about usage limits?"); err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	options := perItemApprovalOptions(t, root, tracker, "nothing to say")
	moving := &switchedMoving{}
	options.Moving = moving
	session := openTestSession(t, options)
	// The move begins as the first answer is typed and ends as the next line is.
	in := &steppedInput{lines: []string{"y\n", "/status\n", "y\n"}, before: []func(){
		func() { moving.underway = true },
		func() { moving.underway = false },
		func() {
			if len(tracker.created) != 0 {
				t.Errorf("created %v from an answer given during the move", tracker.created)
			}
		},
	}}
	var out strings.Builder
	if err := session.Converse(context.Background(), testConsole(in, &out)); err != nil {
		t.Fatalf("Converse() error = %v", err)
	}
	if len(tracker.created) != 1 || strings.Count(out.String(), "stays waiting") != 1 {
		t.Fatalf("created %v, transcript %q; want the proposal left once and approved after the move", tracker.created, out.String())
	}
}

// unreadableMoving is a record of the move nobody can read.
type unreadableMoving struct{}

func (unreadableMoving) Underway() (runstate.Moving, bool, error) {
	return runstate.Moving{}, false, errors.New("permission denied")
}

// switchedMoving is a record of the move a test begins and ends.
type switchedMoving struct{ underway bool }

func (m *switchedMoving) Underway() (runstate.Moving, bool, error) {
	return consoleMoving{underway: m.underway}.Underway()
}

// steppedInput gives one line to each read, doing what the test asks first.
type steppedInput struct {
	lines  []string
	before []func()
}

func (r *steppedInput) Read(p []byte) (int, error) {
	if len(r.lines) == 0 {
		return 0, io.EOF
	}
	r.before[0]()
	n := copy(p, r.lines[0])
	r.lines, r.before = r.lines[1:], r.before[1:]
	return n, nil
}
