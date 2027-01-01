package cli

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
)

// showTracker answers Show with one item or one error, and nothing else.
type showTracker struct {
	chat.Tracker
	item beads.WorkItem
	err  error
}

func (s showTracker) Show(context.Context, string) (beads.WorkItem, error) { return s.item, s.err }

// A correcting piece has ended where the tracker holds it closed or holds nothing
// under it; an open one has not, and a tracker that cannot answer says so rather
// than letting another piece be written.
func TestACorrectingPieceHasEndedOnlyWhereTheTrackerSaysSo(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		tracker showTracker
		ended   bool
		fails   bool
	}{
		"closed":     {showTracker{item: beads.WorkItem{ID: "yoyodyne-1", Status: "closed"}}, true, false},
		"open":       {showTracker{item: beads.WorkItem{ID: "yoyodyne-1", Status: "open"}}, false, false},
		"not held":   {showTracker{err: fmt.Errorf("%w: yoyodyne-1", beads.ErrNoSuchWorkItem)}, true, false},
		"unanswered": {showTracker{err: errors.New("the tracker did not answer")}, false, true},
	} {
		ended, err := trackerEnded(t.Context(), test.tracker, "yoyodyne-1")
		if ended != test.ended || (err != nil) != test.fails {
			t.Errorf("%s: ended %t, err %v; want %t, failing %t", name, ended, err, test.ended, test.fails)
		}
	}
}
