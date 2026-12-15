package chat_test

// The December 15 reproduction of a fallback started after the operator's
// pause, as it joins the order-of-events suite (internal/runstate's
// orderofevents_test.go, migration item 14 of
// docs/designs/one-owner-for-each-guarantee.md). The conversations package
// cannot be imported from there, so it follows that suite's pattern here: two
// stores opened over one state folder stand for two processes — one places the
// pause, the other holds the conversation — every provider invocation is
// counted as the outside act, and the same acts are played again from fresh
// stores over that folder, as processes started after a restart would.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var orderNow = time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)

type orderClock struct{}

func (orderClock) Now() time.Time { return orderNow }

// countedProvider answers from a script and counts every invocation; onCall
// runs while an invocation is in flight, before it answers.
type countedProvider struct {
	calls   int
	models  []string
	answers []backend.RunResult
	onCall  func(call int)
}

func (p *countedProvider) Run(_ context.Context, request backend.RunRequest) (backend.RunResult, error) {
	p.calls++
	p.models = append(p.models, request.Model)
	if p.onCall != nil {
		p.onCall(p.calls)
	}
	if p.calls > len(p.answers) {
		return backend.RunResult{LastEvent: request.LastSequence}, errors.New("unexpected provider invocation")
	}
	answer := p.answers[p.calls-1]
	answer.Backend = domain.BackendClaudeCode
	answer.LastEvent = request.LastSequence
	return answer, nil
}

// orderConversation opens the conversation over root as one process would:
// its own conversation store, usage-limit log and pause store.
func orderConversation(t *testing.T, root string, provider chat.Backend) *chat.Session {
	t.Helper()
	conversations, err := runstate.NewConversationStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	limits, err := runstate.NewUsageLimitStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	holds, err := runstate.NewOperatorHoldStore(root)
	if err != nil {
		t.Fatal(err)
	}
	session, err := chat.Open(chat.Options{
		Role:          domain.RoleProductManager,
		Agent:         string(domain.RoleProductManager),
		Backend:       provider,
		Store:         conversations,
		UsageLimits:   limits,
		Holds:         holds,
		Model:         "fable",
		FailoverModel: "opus",
		Provider:      domain.BackendClaudeCode,
		AccountAlias:  config.DefaultAccountAlias,
		Repository:    t.TempDir(),
		ProductID:     "yoyodyne",
		RepositoryID:  "yoyodyne",
		Briefing:      chat.Briefing{Text: "# Product\n\nNothing else.", GatheredAt: orderNow},
		Clock:         orderClock{},
		Sleep:         func(context.Context, time.Duration) error { return nil },
		Admission:     chat.Admission{WorkItems: domain.ApprovalAutomatic},
	})
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	return session
}

func orderPauser(t *testing.T, root string) *runstate.OperatorHoldStore {
	t.Helper()
	holds, err := runstate.NewOperatorHoldStore(root)
	if err != nil {
		t.Fatal(err)
	}
	return holds
}

// The pause is placed by another process while the first attempt runs, and
// that attempt is then refused for capacity. The fallback is not started,
// before the restart or after it, and the turn is answered once the pause is
// lifted.
func TestOrderAPauseBetweenARefusedAttemptAndItsFallbackStopsTheFallback(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	pauser := orderPauser(t, root)
	provider := &countedProvider{answers: []backend.RunResult{
		{IsError: true, StopReason: "usage_limit", UsageLimit: &backend.UsageLimit{Kind: "five_hour", ResetsAt: orderNow.Add(3 * time.Hour)}},
		{SessionID: "session-1", FinalText: "the alternate answered"},
	}}
	provider.onCall = func(call int) {
		if call == 1 {
			if _, err := pauser.Hold(orderNow); err != nil {
				t.Errorf("Hold() error = %v", err)
			}
		}
	}

	_, err := orderConversation(t, root, provider).Send(context.Background(), "what is next?")
	var held *chat.OperatorHoldError
	if !errors.As(err, &held) {
		t.Fatalf("Send() error = %v, want the fallback stopped by the pause", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider invocations = %d (%v), want only the attempt already running when the pause was placed", provider.calls, provider.models)
	}

	// After a restart: fresh stores over the same folder, the pause still
	// placed. Nothing reaches the provider.
	_, err = orderConversation(t, root, provider).Send(context.Background(), "what is next?")
	if !errors.As(err, &held) {
		t.Fatalf("Send() after the restart error = %v, want the turn stopped by the pause", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider invocations after the restart = %d, want none added", provider.calls)
	}

	// Lifting the pause lets the turn be taken, on the alternate the refusal
	// left standing, exactly once.
	if _, _, err := orderPauser(t, root).Release(); err != nil {
		t.Fatalf("Release() error = %v", err)
	}
	reply, err := orderConversation(t, root, provider).Send(context.Background(), "what is next?")
	if err != nil {
		t.Fatalf("Send() after the pause lifted error = %v", err)
	}
	if reply.Text != "the alternate answered" || provider.calls != 2 || provider.models[1] != "opus" {
		t.Fatalf("reply = %q over %d invocation(s) %v, want one more, served by the alternate", reply.Text, provider.calls, provider.models)
	}
}

// An attempt already running when another process places the pause finishes,
// and its answer is kept. What the pause stops is the next one, before the
// restart and after it.
func TestOrderAnAttemptRunningWhenThePauseArrivesFinishes(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	pauser := orderPauser(t, root)
	provider := &countedProvider{answers: []backend.RunResult{{SessionID: "session-1", FinalText: "answered"}}}
	provider.onCall = func(int) {
		if _, err := pauser.Hold(orderNow); err != nil {
			t.Errorf("Hold() error = %v", err)
		}
	}

	session := orderConversation(t, root, provider)
	reply, err := session.Send(context.Background(), "what is next?")
	if err != nil || reply.Text != "answered" {
		t.Fatalf("Send() = %q, %v, want the running attempt's answer", reply.Text, err)
	}
	var held *chat.OperatorHoldError
	if _, err := session.Send(context.Background(), "and then?"); !errors.As(err, &held) {
		t.Fatalf("Send() error = %v, want the next turn stopped by the pause", err)
	}
	if _, err := orderConversation(t, root, provider).Send(context.Background(), "and then?"); !errors.As(err, &held) {
		t.Fatalf("Send() after the restart error = %v, want the turn stopped by the pause", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider invocations = %d, want only the attempt that was already running", provider.calls)
	}
}
