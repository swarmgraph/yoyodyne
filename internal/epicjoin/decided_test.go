package epicjoin

import (
	"context"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

func (b *bench) decides(role domain.AgentRole, in bool, item string) {
	b.t.Helper()
	store, err := b.store()
	b.must(err)
	_, err = store.DecidePiece(epicprogress.Decision{Item: b.read(item), Role: role, In: in, Why: "a role's reason", Session: "conversation chat-1, turn 2",
		SplitFrom: b.joiner().SplitFrom, Items: func() ([]beads.WorkItem, error) { return b.items, nil }, Landed: func() (string, error) { return "", nil }})
	b.must(err)
}

// A piece a role stopped is judged no more and asks nobody anything, whatever its
// text becomes, and nothing starts on it.
func TestAPieceARoleStoppedIsJudgedNoMore(t *testing.T) {
	t.Parallel()
	b := joinedInside(t)
	b.decides(domain.RoleProductManager, false, piece)
	b.edit(piece, func(item *beads.WorkItem) { item.Description += " and more" })
	if b.owed() {
		t.Error("something is owed of it")
	}
	b.round()
	if len(b.requests) != 1 || len(b.questions()) != 0 || b.starts(piece) {
		t.Errorf("%d judgments, %d questions, starts %t; want the one from before and nothing since", len(b.requests), len(b.questions()), b.starts(piece))
	}
	// Let back in, it starts on the text it has, with no judgment made.
	b.decides(domain.RoleProductManager, true, piece)
	b.round()
	if len(b.requests) != 1 || !b.starts(piece) || b.waits(piece) != "" {
		t.Errorf("%d judgments, starts %t, waits %q", len(b.requests), b.starts(piece), b.waits(piece))
	}
}

// A decision made while a reviewer session judges the same piece stands, whatever
// that session answers.
func TestADecisionMadeDuringAJudgmentStands(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.split(piece, member)
	joiner := b.joiner()
	judge := joiner.Judge
	joiner.Judge = func(ctx context.Context, request Request) (backend.RunResult, error) {
		b.decides(domain.RoleDevelopmentManager, false, piece)
		return judge(ctx, request)
	}
	b.must(joiner.judgeRound(context.Background()))
	b.wants(piece, epicprogress.AnswerOutside, false)
	if asked, _ := b.entry().Asked(piece); asked.Outcome.Role != domain.RoleDevelopmentManager || len(b.questions()) != 0 {
		t.Errorf("outcome %+v, %d questions", asked.Outcome, len(b.questions()))
	}
}
