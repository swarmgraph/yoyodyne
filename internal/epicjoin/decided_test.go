package epicjoin

import (
	"testing"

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

// A piece a role stopped asks nobody anything, whatever its text becomes, and
// nothing starts on it.
func TestAPieceARoleStoppedAsksNobodyAnything(t *testing.T) {
	t.Parallel()
	b := joinedInside(t)
	b.decides(domain.RoleProductManager, false, piece)
	b.edit(piece, func(item *beads.WorkItem) { item.Description += " and more" })
	b.rounds()
	if filed, err := b.reports().List(); err != nil || len(filed) != 0 || b.leadDecides(piece) || b.starts(piece) {
		t.Errorf("filed %+v, %v; she decides it: %t, and it starts: %t", filed, err, b.leadDecides(piece), b.starts(piece))
	}
	// Let back in, it starts on the text it has.
	b.decides(domain.RoleProductManager, true, piece)
	b.rounds()
	if !b.starts(piece) || b.waits(piece) != "" {
		t.Errorf("starts %t, waits %q", b.starts(piece), b.waits(piece))
	}
}
