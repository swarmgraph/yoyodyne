package chat

// Every provider attempt a conversation makes asks the message budget, with
// the operator's pause read at that moment, immediately before it starts
// (attemptPermitted). These place the pause between two attempts of one turn,
// and while an attempt is running, and count what reached the provider.

import (
	"context"
	"errors"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// pausingBackend runs a hook as each attempt reaches the provider, before the
// provider answers it, so a test can place the pause while that attempt runs.
type pausingBackend struct {
	Backend
	calls  int
	onCall func(call int)
}

func (p *pausingBackend) Run(ctx context.Context, request backendapi.RunRequest) (backendapi.RunResult, error) {
	p.calls++
	if p.onCall != nil {
		p.onCall(p.calls)
	}
	return p.Backend.Run(ctx, request)
}

func heldHolds() *fakeHolds {
	return &fakeHolds{hold: runstate.OperatorHold{SchemaVersion: runstate.OperatorHoldSchemaVersion, HeldAt: testHeldAt}}
}

// The reproduction from the December 15 review: the first attempt is running
// when the operator pauses everything, and the provider then refuses it for
// capacity. The fallback is a new attempt, so it is not started; the refusal
// is still recorded, and no substitution is, because none happened.
func TestAPausePlacedBeforeTheFallbackStopsTheFallback(t *testing.T) {
	t.Parallel()

	holds := heldHolds()
	inner := &fakeBackend{results: []backendapi.RunResult{
		{IsError: true, StopReason: "usage_limit", UsageLimit: &backendapi.UsageLimit{Kind: "five_hour", ResetsAt: time.Date(2026, 9, 7, 11, 0, 0, 0, time.UTC)}},
		{SessionID: "session-1", FinalText: "the fallback answered"},
	}}
	provider := &pausingBackend{Backend: inner, onCall: func(call int) {
		if call == 1 {
			holds.held = true
		}
	}}
	limits := newTestUsageLimits(t)
	options := testOptions(t, provider)
	options.Model = "fable"
	options.FailoverModel = "opus"
	options.UsageLimits = limits
	options.Holds = holds
	session := openTestSession(t, options)

	_, err := session.Send(context.Background(), "what is next?")
	var refused *OperatorHoldError
	if !errors.As(err, &refused) {
		t.Fatalf("Send() error = %v, want the fallback refused by the pause", err)
	}
	if !errors.Is(err, ErrProviderCapacity) {
		t.Fatalf("Send() error = %v, want it to say the role was never answered", err)
	}
	if len(inner.requests) != 1 || inner.requests[0].Model != "fable" {
		t.Fatalf("requests = %#v, want only the first attempt on the configured model", inner.requests)
	}
	recorded, listErr := limits.List()
	if listErr != nil {
		t.Fatalf("List() error = %v", listErr)
	}
	if len(recorded) != 1 || recorded[0].ServedBy != "" || recorded[0].Model != "fable" {
		t.Fatalf("recorded = %#v, want the refusal recorded and no substitution", recorded)
	}
}

// The same pause, met by a fallback onto another provider.
func TestAPausePlacedBeforeACrossingStopsTheCrossing(t *testing.T) {
	t.Parallel()

	holds := heldHolds()
	held := &speakingBackend{results: []backendapi.RunResult{
		{SessionID: "claude-session-1", FinalText: "Two goals, then."},
		{IsError: true, StopReason: "usage_limit", UsageLimit: &backendapi.UsageLimit{Kind: "five_hour", ResetsAt: time.Date(2026, 9, 7, 11, 0, 0, 0, time.UTC)}},
	}}
	pausing := &pausingBackend{Backend: held, onCall: func(call int) {
		if call == 2 {
			holds.held = true
		}
	}}
	crossed := &speakingBackend{results: []backendapi.RunResult{{SessionID: "second-session-1", FinalText: "never sent"}}}
	options := crossingOptions(t, held, crossed)
	options.Backend = pausing
	options.UsageLimits = newTestUsageLimits(t)
	options.Holds = holds
	session := openTestSession(t, options)

	if _, err := session.Send(context.Background(), "what should we do?"); err != nil {
		t.Fatalf("Send() error = %v on the first turn", err)
	}
	_, err := session.Send(context.Background(), "and after that?")
	var refused *OperatorHoldError
	if !errors.As(err, &refused) {
		t.Fatalf("Send() error = %v, want the crossing refused by the pause", err)
	}
	if len(crossed.requests) != 0 {
		t.Fatalf("the other provider was asked %d times through the pause", len(crossed.requests))
	}
}

// A retry of a request the provider refused for its size is a new attempt too.
func TestASizeRetryDoesNotStartThroughAPausePlacedDuringTheRefusedAttempt(t *testing.T) {
	t.Parallel()

	provider := &sizedConversationBackend{speakingBackend: &speakingBackend{}}
	options := testOptions(t, provider)
	holds := heldHolds()
	options.Holds = holds
	session := sizeTestHistory(t, options, provider.speakingBackend)
	before := len(provider.requests)
	provider.beforeRun = func(backendapi.RunRequest) { holds.held = true }
	provider.results = append(provider.results, backendapi.RunResult{IsError: true, FinalText: recordedCodexSizeRefusal})

	_, err := session.Send(context.Background(), "Decide the current docket.")
	var refused *OperatorHoldError
	if !errors.As(err, &refused) {
		t.Fatalf("Send() error = %v, want the size retry refused by the pause", err)
	}
	if len(provider.requests) != before+1 {
		t.Fatalf("requests = %d, want only the refused attempt after %d", len(provider.requests), before)
	}
}

// A pause stops new attempts and never ends one already running: the attempt
// that was in flight when it was placed finishes and its answer is kept. The
// next turn is the new work the pause stops.
func TestAnAttemptRunningWhenThePauseArrivesFinishes(t *testing.T) {
	t.Parallel()

	holds := heldHolds()
	inner := &fakeBackend{results: []backendapi.RunResult{{SessionID: "session-1", FinalText: "answered"}}}
	provider := &pausingBackend{Backend: inner, onCall: func(int) { holds.held = true }}
	options := testOptions(t, provider)
	options.Holds = holds
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "what is next?")
	if err != nil {
		t.Fatalf("Send() error = %v, want the running attempt to finish", err)
	}
	if reply.Text != "answered" {
		t.Fatalf("reply = %q, want the answer the running attempt gave", reply.Text)
	}
	_, err = session.Send(context.Background(), "and then?")
	var refused *OperatorHoldError
	if !errors.As(err, &refused) {
		t.Fatalf("Send() error = %v, want the next turn refused by the pause", err)
	}
	if len(inner.requests) != 1 {
		t.Fatalf("requests = %d, want only the attempt that was already running", len(inner.requests))
	}
}

// The reading helper's call asks the same way, with the pause read when the
// helper is about to be started rather than when the turn that wanted it began.
func TestTheReadingHelperDoesNotStartThroughThePause(t *testing.T) {
	t.Parallel()

	holds := heldHolds()
	options := testOptions(t, &fakeBackend{})
	options.Holds = holds
	session := openTestSession(t, options)
	permit := budget.Decide(budget.Spent{}, budget.Limits{}).Permission
	inner := &fakeBackend{results: []backendapi.RunResult{{FinalText: "read"}}}
	helper := usageLimitNoting{session: session, provider: inner, permit: permit}

	holds.held = true
	_, err := helper.Run(context.Background(), backendapi.RunRequest{Model: "opus"})
	var refused *OperatorHoldError
	if !errors.As(err, &refused) {
		t.Fatalf("Run() error = %v, want the helper refused by the pause", err)
	}
	if len(inner.requests) != 0 {
		t.Fatalf("the helper was started through the pause: %#v", inner.requests)
	}

	holds.held = false
	if _, err := helper.Run(context.Background(), backendapi.RunRequest{Model: "opus"}); err != nil {
		t.Fatalf("Run() after the pause lifted error = %v", err)
	}
	if len(inner.requests) != 1 {
		t.Fatalf("requests = %d, want the helper asked once the pause lifted", len(inner.requests))
	}
}
