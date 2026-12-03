package cli

import (
	"context"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
)

// conversationReadCheckouts is the clean checkout of the target branch the
// architect's conversation reads, kept by the product's worktree manager
// (docs/decisions/architect-reads-a-clean-checkout.md). It is wired for the
// architect alone, so no other role's conversation keeps or records one.
func conversationReadCheckouts(parts components, role domain.AgentRole) chat.ReadCheckouts {
	if role != domain.RoleArchitect || parts.worktrees == nil {
		return nil
	}
	return worktreeReadCheckouts{worktrees: parts.worktrees}
}

type worktreeReadCheckouts struct {
	worktrees *gitworktree.Manager
}

// Prepare readies the checkout for one message and holds it until released.
func (w worktreeReadCheckouts) Prepare(ctx context.Context) (chat.ReadCheckout, func(), error) {
	checkout, err := w.worktrees.PrepareReadCheckout(ctx)
	if err != nil {
		return chat.ReadCheckout{}, nil, err
	}
	return chat.ReadCheckout{
		Path:     checkout.Path,
		Branch:   checkout.Branch,
		Commit:   checkout.Commit,
		Previous: checkout.Previous,
		Repaired: checkout.Repaired,
		Shared:   checkout.Shared,
	}, func() { _ = checkout.Release() }, nil
}
