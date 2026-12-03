package chat

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// fakeReadCheckouts hands out one checkout per message and counts how many are
// held at once.
type fakeReadCheckouts struct {
	checkouts []ReadCheckout
	err       error
	prepared  int
	held      int
}

func (f *fakeReadCheckouts) Prepare(context.Context) (ReadCheckout, func(), error) {
	if f.err != nil {
		return ReadCheckout{}, nil, f.err
	}
	checkout := f.checkouts[f.prepared]
	f.prepared++
	f.held++
	return checkout, func() { f.held-- }, nil
}

// heldDuringTurns is a provider that notes, at every round, whether the
// checkout was held.
type heldDuringTurns struct {
	*fakeBackend
	checkouts *fakeReadCheckouts
	held      []int
}

func (h *heldDuringTurns) Run(ctx context.Context, request backendapi.RunRequest) (backendapi.RunResult, error) {
	h.held = append(h.held, h.checkouts.held)
	return h.fakeBackend.Run(ctx, request)
}

func architectOptions(t *testing.T, root string, provider Backend) Options {
	t.Helper()
	options := testOptions(t, provider)
	options.Role = domain.RoleArchitect
	options.Agent = string(domain.RoleArchitect)
	options.Store = newTestStore(t, root)
	return options
}

// Each message of the architect's conversation holds the checkout for all its
// rounds, records the commit it stood at, and lets go when it ends, so the
// next message is the one that may move it.
func TestEachArchitectMessageRecordsTheCommitItsCheckoutHeld(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	checkouts := &fakeReadCheckouts{checkouts: []ReadCheckout{
		{Path: "/state/worktrees/architect-main", Branch: "main", Commit: "aaaa", Repaired: "it was missing"},
		{Path: "/state/worktrees/architect-main", Branch: "main", Commit: "bbbb", Previous: "aaaa"},
	}}
	provider := &heldDuringTurns{fakeBackend: &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: "Read."},
		{SessionID: "session-1", FinalText: "Read again."},
	}}, checkouts: checkouts}
	options := architectOptions(t, root, provider)
	options.ReadCheckouts = checkouts
	session := openTestSession(t, options)

	for index, want := range checkouts.checkouts {
		reply, err := session.Send(context.Background(), "Check the design against the code.")
		if err != nil {
			t.Fatalf("Send() error = %v", err)
		}
		if reply.Checkout == nil || !reflect.DeepEqual(*reply.Checkout, want) {
			t.Fatalf("message %d reply.Checkout = %#v, want %#v", index+1, reply.Checkout, want)
		}
		if checkouts.held != 0 {
			t.Fatalf("message %d left the checkout held after it ended", index+1)
		}
	}
	for index, held := range provider.held {
		if held != 1 {
			t.Fatalf("round %d ran with %d checkouts held, want the message's one", index+1, held)
		}
	}
	events := eventsOfType(t, root, session, execution.EventCheckoutHeld)
	if len(events) != len(checkouts.checkouts) {
		t.Fatalf("checkout records = %d, want one per message", len(events))
	}
	for index, event := range events {
		var recorded ReadCheckout
		if err := json.Unmarshal(event.Payload, &recorded); err != nil {
			t.Fatalf("decode checkout record: %v", err)
		}
		if !reflect.DeepEqual(recorded, checkouts.checkouts[index]) {
			t.Fatalf("record %d = %#v, want %#v", index+1, recorded, checkouts.checkouts[index])
		}
	}
}

// A checkout that could not be readied is recorded with why, and the message
// is still answered.
func TestAnArchitectMessageWithoutACheckoutRecordsWhyAndIsAnswered(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Answered."}}}
	options := architectOptions(t, root, provider)
	options.ReadCheckouts = &fakeReadCheckouts{err: errors.New("git worktree add failed")}
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Check the design against the code.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if reply.Checkout != nil || len(provider.requests) != 1 {
		t.Fatalf("reply.Checkout = %#v after %d rounds, want no checkout and the message answered", reply.Checkout, len(provider.requests))
	}
	events := eventsOfType(t, root, session, execution.EventCheckoutUnavailable)
	if len(events) != 1 {
		t.Fatalf("unavailable records = %d, want one", len(events))
	}
	var recorded struct{ Reason string }
	if err := json.Unmarshal(events[0].Payload, &recorded); err != nil || recorded.Reason != "git worktree add failed" {
		t.Fatalf("record = %s (%v), want the reason it could not be readied", events[0].Payload, err)
	}
}

// A conversation given no checkout records none.
func TestAConversationWithoutACheckoutRecordsNone(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	provider := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "Answered."}}}
	session := openTestSession(t, architectOptions(t, root, provider))
	reply, err := session.Send(context.Background(), "Check the design against the code.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if reply.Checkout != nil {
		t.Fatalf("reply.Checkout = %#v, want none", reply.Checkout)
	}
	if held := eventsOfType(t, root, session, execution.EventCheckoutHeld); len(held) != 0 {
		t.Fatalf("checkout records = %d, want none", len(held))
	}
}
