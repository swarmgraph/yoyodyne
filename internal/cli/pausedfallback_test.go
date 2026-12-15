package cli

// A side thread's turn and the answer to another role's question each reach
// the provider through the failover, so each attempt — the first and the
// fallback — asks the budget with the operator's pause read as it starts
// (chat.PauseChecked). These place the pause while the first attempt runs and
// the provider then refuses it for capacity.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// pausingDuringFirst places the operator's pause through its own store, as
// another process would, while the first attempt is running.
type pausingDuringFirst struct {
	inner  *sequencingBackend
	pauser *runstate.OperatorHoldStore
	t      *testing.T
}

func (p pausingDuringFirst) Run(ctx context.Context, request backend.RunRequest) (backend.RunResult, error) {
	if p.inner.calls == 0 {
		if _, err := p.pauser.Hold(exchangeFixedNow()); err != nil {
			p.t.Errorf("Hold() error = %v", err)
		}
	}
	return p.inner.Run(ctx, request)
}

// pauseStores is one state folder's pause, opened twice: one to place it and
// one for the voice to read, as two processes would.
func pauseStores(t *testing.T) (*runstate.OperatorHoldStore, *runstate.OperatorHoldStore) {
	t.Helper()
	root := t.TempDir()
	pauser, err := runstate.NewOperatorHoldStore(root)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := runstate.NewOperatorHoldStore(root)
	if err != nil {
		t.Fatal(err)
	}
	return pauser, reader
}

func refusedThenServed() *sequencingBackend {
	return &sequencingBackend{results: []backend.RunResult{
		{IsError: true, StopReason: "usage_limit", UsageLimit: &backend.UsageLimit{Kind: "five_hour", ResetsAt: time.Date(2026, 9, 7, 11, 0, 0, 0, time.UTC)}},
		{SessionID: "session-1", FinalText: "the fallback answered"},
	}}
}

func TestAPausePlacedBeforeAnAnsweringRoundsFallbackStopsTheFallback(t *testing.T) {
	t.Parallel()

	pauser, reader := pauseStores(t)
	inner := refusedThenServed()
	limits := newTestExchangeUsageLimits(t)
	voice := exchangeVoice{
		config:      failingOverAnsweringConfig(),
		holds:       reader,
		provider:    pausingDuringFirst{inner: inner, pauser: pauser, t: t},
		repository:  t.TempDir(),
		stateRoot:   t.TempDir(),
		usageLimits: limits,
		productID:   "yoyodyne",
		clock:       exchangeFixedNow,
	}

	_, err := voice.Answer(context.Background(), answeringQuestion())
	var held *chat.OperatorHoldError
	if !errors.As(err, &held) {
		t.Fatalf("Answer() error = %v, want the fallback stopped by the pause", err)
	}
	if inner.calls != 1 {
		t.Fatalf("invocations = %d, want only the attempt already running when the pause was placed", inner.calls)
	}
	recorded, listErr := limits.List()
	if listErr != nil {
		t.Fatal(listErr)
	}
	for _, entry := range recorded {
		if entry.ServedBy != "" {
			t.Fatalf("recorded = %#v, want no substitution for a fallback that never started", recorded)
		}
	}

	// A round asked while the pause stands starts nothing at all.
	if _, err := voice.Answer(context.Background(), answeringQuestion()); !errors.As(err, &held) {
		t.Fatalf("Answer() under the pause error = %v, want it refused", err)
	}
	if inner.calls != 1 {
		t.Fatalf("invocations = %d, want none added under the pause", inner.calls)
	}
}

func TestAPausePlacedBeforeASideTurnsFallbackStopsTheFallback(t *testing.T) {
	t.Parallel()

	pauser, reader := pauseStores(t)
	inner := refusedThenServed()
	limits := newTestExchangeUsageLimits(t)
	voice := sideVoice{
		config:      failingOverAnsweringConfig(),
		holds:       reader,
		provider:    pausingDuringFirst{inner: inner, pauser: pauser, t: t},
		repository:  t.TempDir(),
		productID:   "yoyodyne",
		usageLimits: limits,
		clock:       exchangeFixedNow,
	}

	_, err := voice.Answer(context.Background(), testSideQuestion())
	var held *chat.OperatorHoldError
	if !errors.As(err, &held) {
		t.Fatalf("Answer() error = %v, want the fallback stopped by the pause", err)
	}
	if inner.calls != 1 {
		t.Fatalf("invocations = %d, want only the attempt already running when the pause was placed", inner.calls)
	}
	recorded, listErr := limits.List()
	if listErr != nil {
		t.Fatal(listErr)
	}
	for _, entry := range recorded {
		if entry.ServedBy != "" {
			t.Fatalf("recorded = %#v, want no substitution for a fallback that never started", recorded)
		}
	}
}

// A voice wired with no pause to read is never paused, which is what every
// voice was before it read one.
func TestAnAnsweringRoundWithNoPauseToReadStillFailsOver(t *testing.T) {
	t.Parallel()

	inner := refusedThenServed()
	voice := exchangeVoice{
		config:      failingOverAnsweringConfig(),
		provider:    inner,
		repository:  t.TempDir(),
		stateRoot:   t.TempDir(),
		usageLimits: newTestExchangeUsageLimits(t),
		productID:   "yoyodyne",
		clock:       exchangeFixedNow,
	}
	if _, err := voice.Answer(context.Background(), answeringQuestion()); err != nil {
		t.Fatalf("Answer() error = %v, want the fallback to serve", err)
	}
	if inner.calls != 2 {
		t.Fatalf("invocations = %d, want the refused one and the fallback", inner.calls)
	}
}
