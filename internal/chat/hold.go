package chat

// The operator's hold on harness activity, as a conversation meets it.
//
// A turn is a provider invocation like any other, so it spends like one, and a
// pause that covered runs but not conversations would be a pause the operator
// could watch themselves spend through. What differs from a run is what can be
// done about it. A run parks: it has durable state, a claimed item, and a
// worktree waiting for it, so it waits and carries on unaided. A conversation
// has a person sitting in front of it, and holding their prompt for an hour
// would be worse than telling them — so a held turn is refused with the reason
// stated, and the conversation itself stays open. Nothing about it is lost:
// saying the same thing again once the hold is lifted takes the turn that was
// refused.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/modelfailover"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// OperatorHolds is the operator's switch over provider spending, as a
// conversation reads it. It is satisfied by runstate.OperatorHoldStore.
type OperatorHolds interface {
	Held() (runstate.OperatorHold, bool, error)
}

// OperatorHoldError reports a turn refused because the operator paused all
// harness activity. It is its own type so the conversation can tell it from the
// failures that end a conversation: nothing is wrong, and the operator is one
// command away from carrying on.
type OperatorHoldError struct {
	Hold runstate.OperatorHold
}

func (e *OperatorHoldError) Error() string {
	return fmt.Sprintf("all harness activity is paused, since %s, so this turn was not sent to the provider; `yoyo resume` lifts it and saying this again takes the turn",
		e.Hold.HeldAt.Format(time.RFC3339))
}

// Is lets the failover tell an attempt the pause refused from one a provider
// answered: nothing was asked, so no substitution happened and none is recorded.
func (e *OperatorHoldError) Unwrap() error {
	return budget.PausedError{Pause: budget.Pause{Held: true, Since: e.Hold.HeldAt.Local()}}
}

func (e *OperatorHoldError) Is(target error) bool { return target == modelfailover.ErrNotStarted }

// attemptPermitted asks the message budget, immediately before a provider
// process is started, whether this attempt may start: the turn's first, a move
// to the fallback, a retry after a refusal, a retry for size, or the reading
// helper's call. The pause is read at that moment and the decision is
// budget.Decide's, through the turn's own permission. An attempt already
// running is never asked again, so a pause placed while it runs lets it finish.
func (s *Session) attemptPermitted(permit budget.Permission) error {
	return permitAttempt(s.heldByOperator, permit)
}

// permitAttempt reads the pause and asks the permission whether one attempt may
// start now. A pause that cannot be read refuses the attempt rather than being
// spent through.
func permitAttempt(read func() (runstate.OperatorHold, bool, error), permit budget.Permission) error {
	hold, held, err := read()
	if err != nil {
		return pausedAttempt(budget.PausedError{Pause: budget.Pause{Held: true, Unread: err}})
	}
	decision := permit.Attempt(budget.Pause{Held: held, Since: hold.HeldAt})
	if decision.Stop == "" {
		return nil
	}
	if held {
		return &OperatorHoldError{Hold: hold}
	}
	return errors.New(decision.Stop)
}

// pausedAttempt is a refusal for the pause as a conversation reports one: the
// operator's pause where it stands, and otherwise that it could not be read.
// Every other error is returned as it is.
func pausedAttempt(err error) error {
	paused := budget.PausedBy(err)
	switch {
	case paused == nil:
		return err
	case paused.Pause.Unread != nil:
		return fmt.Errorf("%w: %w", modelfailover.ErrNotStarted, *paused)
	}
	return &OperatorHoldError{Hold: runstate.OperatorHold{SchemaVersion: runstate.OperatorHoldSchemaVersion, HeldAt: paused.Pause.Since.UTC()}}
}

// PauseChecked is a provider that asks the budget, with the operator's pause
// read at that moment, immediately before each attempt it is handed starts. It
// is for the turns a role takes outside a conversation's own message — a side
// thread's turn, and the answer to a question another role asked — which reach
// the provider through modelfailover.Serve, so the first attempt, the fallback,
// and a crossing onto another provider are each asked as they start. Each such
// turn is permitted by its own caller's caps, so the decision here is the
// pause's alone. A refusal matches modelfailover.ErrNotStarted, so the failover
// records no switch for an attempt that never started. Holds may be nil, for a
// harness wired with no pause to read; an attempt already running is never
// asked again.
type PauseChecked struct {
	Provider modelfailover.Invoker
	Holds    OperatorHolds
}

func (p PauseChecked) Run(ctx context.Context, request backend.RunRequest) (backend.RunResult, error) {
	read := func() (runstate.OperatorHold, bool, error) {
		if p.Holds == nil {
			return runstate.OperatorHold{}, false, nil
		}
		hold, held, err := p.Holds.Held()
		if err != nil {
			return runstate.OperatorHold{}, false, fmt.Errorf("read whether the operator has paused harness activity: %w", err)
		}
		return hold, held, nil
	}
	if err := permitAttempt(read, budget.Decide(budget.Spent{}, budget.Limits{}).Permission); err != nil {
		return backend.RunResult{LastEvent: request.LastSequence}, err
	}
	result, err := p.Provider.Run(ctx, request)
	return result, pausedAttempt(err)
}

// heldByOperator reports the hold a turn must not be taken through. A
// conversation wired without a hold to read is one nothing can pause, which is
// what every conversation was before the switch existed; a hold that cannot be
// read is not that, and refuses the turn rather than being spent through.
func (s *Session) heldByOperator() (runstate.OperatorHold, bool, error) {
	if s.options.Holds == nil {
		return runstate.OperatorHold{}, false, nil
	}
	hold, held, err := s.options.Holds.Held()
	if err != nil {
		return runstate.OperatorHold{}, false, fmt.Errorf("read whether the operator has paused harness activity: %w", err)
	}
	return hold, held, nil
}

// operatorHoldBanner is what a status report leads with while the harness is
// paused. It is deliberately the loudest thing on the page: a system somebody
// paused and forgot looks exactly like a system that died, and the difference
// between those two is one command.
//
// A hold that cannot be read is reported rather than passed over. "I could not
// find out whether we are paused" is a different fact from "we are not", and
// only one of them means the quiet is expected.
func (s *Session) operatorHoldBanner() string {
	hold, held, err := s.heldByOperator()
	if err != nil {
		return "COULD NOT READ THE PAUSE: " + err.Error() + "\n\n"
	}
	if !held {
		return ""
	}
	return strings.Join([]string{
		"PAUSED: all harness activity is paused, since " + hold.HeldAt.Format(time.RFC3339) + ".",
		"Nothing reaches the provider until `yoyo resume` lifts it: turns here are refused, and runs park at their next provider call keeping everything they have.",
		"", "",
	}, "\n")
}
