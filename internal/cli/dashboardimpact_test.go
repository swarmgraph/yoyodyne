package cli

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type listedWork struct {
	items  []beads.WorkItem
	err    error
	listed int
}

func (l *listedWork) List(context.Context, string) ([]beads.WorkItem, error) {
	l.listed++
	return l.items, l.err
}

// Only the named document's waiting changes are compared with the open work,
// and the tracker is listed only where one waits.
func TestWaitingOverlapsAreTheNamedDocumentsAlone(t *testing.T) {
	t.Parallel()

	writes := func() []runstate.PendingWrite {
		return []runstate.PendingWrite{
			{ID: "document-1.1", Artifact: "lending", Action: "revise", Answers: []string{"example-1"}},
			{ID: "document-2.1", Artifact: "queue", Action: "revise", Answers: []string{"example-2"}},
		}
	}
	tracker := &listedWork{items: []beads.WorkItem{
		{ID: "example-1", Title: "Lend a ladder", Status: "open"}, {ID: "example-2", Title: "Keep a queue", Status: "open"}}}
	found, err := waitingOverlaps(context.Background(), "lending", writes(), tracker)
	want := readmodel.WaitingOverlaps{Waiting: 1, Work: []readmodel.OverlappedWork{{ID: "example-1", Title: "Lend a ladder", Why: "the document names this item"}}}
	if err != nil || !reflect.DeepEqual(found, want) {
		t.Fatalf("waitingOverlaps() = %#v, %v", found, err)
	}
	if none, err := waitingOverlaps(context.Background(), "fees", writes(), tracker); err != nil || none.Waiting != 0 || tracker.listed != 1 {
		t.Fatalf("nothing waits: %#v, %v, the tracker listed %d times", none, err, tracker.listed)
	}
	if locked, err := waitingOverlaps(context.Background(), "queue", writes(), &listedWork{err: errors.New("locked")}); err == nil || locked.Waiting != 1 {
		t.Fatalf("an unreadable tracker: %#v, %v", locked, err)
	}
}
