package chat

import (
	"context"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// maxCheckoutReasonBytes bounds the reason a checkout could not be readied as
// the log records it; Git's own message can run long.
const maxCheckoutReasonBytes = 2048

// The architect reads the code in one clean checkout of the target branch,
// kept by the harness and moved forward only between her messages
// (docs/decisions/architect-reads-a-clean-checkout.md). A message holds the
// checkout from before its first round until it ends, so every round of it
// reads one commit, and that commit is recorded in the conversation's log as
// the message begins. How the checkout is made, moved and repaired is the
// worktree manager's (internal/gitworktree/readcheckout.go).

// ReadCheckout is the checkout one message reads, as the reply and the log
// record it.
type ReadCheckout struct {
	Path   string `json:"path"`
	Branch string `json:"branch,omitempty"`
	// Commit is where the checkout stood for the whole message.
	Commit string `json:"commit"`
	// Previous is the commit it was moved from before the message, and empty
	// where it was not moved.
	Previous string `json:"previous,omitempty"`
	// Repaired says why it was rebuilt before the message, and is empty where it
	// was found clean.
	Repaired string `json:"repaired,omitempty"`
	// Shared is true where another message was reading it already, so it was
	// read where it stood rather than moved.
	Shared bool `json:"shared,omitempty"`
}

// ReadCheckouts readies the checkout for one message and holds it until the
// returned release is called.
type ReadCheckouts interface {
	Prepare(ctx context.Context) (ReadCheckout, func(), error)
}

// holdReadCheckout readies and holds the conversation's checkout for one
// message and records which commit it stands at. A checkout that could not be
// readied is recorded as such and the message goes on without one: nothing a
// message does yet depends on it, and a turn refused for it would cost the
// operator an answer over a file-system fault. What fails the message is a log
// that would not take the record.
func (s *Session) holdReadCheckout(ctx context.Context) (*ReadCheckout, func(), error) {
	if s.options.ReadCheckouts == nil {
		return nil, func() {}, nil
	}
	checkout, release, err := s.options.ReadCheckouts.Prepare(ctx)
	if err != nil {
		if recordErr := s.emit(execution.EventCheckoutUnavailable, map[string]any{"reason": oneline.Fold(err.Error(), maxCheckoutReasonBytes)}); recordErr != nil {
			return nil, func() {}, recordErr
		}
		return nil, func() {}, nil
	}
	if release == nil {
		release = func() {}
	}
	if err := s.emit(execution.EventCheckoutHeld, checkout); err != nil {
		release()
		return nil, func() {}, err
	}
	return &checkout, release, nil
}
