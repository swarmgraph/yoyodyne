package checkrun

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/followup"
)

type shownItem struct {
	item beads.WorkItem
	err  error
}

func (s shownItem) Show(context.Context, string) (beads.WorkItem, error) { return s.item, s.err }

// Only an item the tracker shows as closed passes; one that cannot be read is
// a check not run rather than one that found the item open.
func TestTheItemClosedCheckPassesOnlyOnAClosedItem(t *testing.T) {
	t.Parallel()
	standing := followup.FollowUp{Check: followup.Check{Name: followup.CheckItemClosed, Arguments: map[string]string{followup.ArgItem: "ex-1"}}}
	if found := (ItemClosed{Items: shownItem{item: beads.WorkItem{ID: "ex-1", Status: "closed"}}}).Evaluate(t.Context(), standing); !found.Passed || found.CouldNotRun != "" {
		t.Errorf("closed item = %+v, want it passed", found)
	}
	if found := (ItemClosed{Items: shownItem{item: beads.WorkItem{ID: "ex-1", Status: "open"}}}).Evaluate(t.Context(), standing); found.Passed || found.CouldNotRun != "" || !strings.Contains(found.Detail, "ex-1 is open") {
		t.Errorf("open item = %+v, want it run and not passed", found)
	}
	if found := (ItemClosed{Items: shownItem{err: errors.New("database\nlocked")}}).Evaluate(t.Context(), standing); found.Passed || !strings.Contains(found.CouldNotRun, "database locked") {
		t.Errorf("unreadable tracker = %+v, want it not run", found)
	}
	if found := (ItemClosed{}).Evaluate(t.Context(), standing); found.Passed || found.CouldNotRun == "" {
		t.Errorf("no tracker = %+v, want it not run", found)
	}
}
