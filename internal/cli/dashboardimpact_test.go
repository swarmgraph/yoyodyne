package cli

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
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

// The accounts shown are the waiting writes' own and those of proposed changes
// that no waiting write already carries.
func TestWaitingAccountsComeFromWritesAndProposals(t *testing.T) {
	t.Parallel()

	account := &artifact.Impact{Passages: []artifact.PassageImpact{{Passage: "p1.1"}}}
	write := runstate.PendingWrite{ID: "document-1.1", Artifact: "lending", Action: "revise", DocumentKind: "design", Impact: account, Carries: []string{"amendment-1"}}
	found, err := waitingOverlaps(context.Background(), "lending", []runstate.PendingWrite{write}, &listedWork{err: errors.New("locked")})
	if err == nil || len(found.Changes) != 1 || found.Changes[0].WriteID != "document-1.1" || found.Changes[0].By != "architect" {
		t.Fatalf("waitingOverlaps() = %+v, %v", found, err)
	}
	var records []amendment.Record
	for _, proposal := range []amendment.Proposal{
		{ID: "amendment-1", Artifact: "lending", Impact: account}, {ID: "amendment-2", Artifact: "lending", Role: domain.RoleDeveloper, Impact: account},
		{ID: "amendment-3", Artifact: "queue", Impact: account}, {ID: "amendment-4", Artifact: "lending"},
	} {
		records = append(records, amendment.Record{Proposal: &proposal})
	}
	if changes := proposedChanges("lending", records, []runstate.PendingWrite{write}); len(changes) != 1 || changes[0].By != "developer" || changes[0].WriteID != "" {
		t.Fatalf("proposedChanges() = %+v", changes)
	}
}
