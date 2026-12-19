package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The sweep says each claimed item it left with no run working on it, and why:
// one whose last run ended cancelled, as a run whose carrying process was
// ended from outside did on November 24, is named with that run and its
// ending. A claimed item a run in flight carries is not named.
func TestReconcileSaysWhichClaimsItLeftAndWhy(t *testing.T) {
	t.Parallel()

	store, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	cancelled := recordedRun(t, store, runstate.StatusCancelled, "yoyodyne-9k1y.6.1", time.Now().Add(-time.Hour).UTC())
	going := recordedRun(t, store, runstate.StatusRunning, "yoyodyne-going", time.Now().UTC())
	claimed := []beads.WorkItem{
		{ID: cancelled.WorkItemID, Title: "Stopped from outside"},
		{ID: going.WorkItemID, Title: "Still going"},
	}

	left, problem := readmodel.ClaimsWithNoRun(claimed, map[string]bool{going.WorkItemID: true}, store)
	if problem != "" || len(left) != 1 || left[0].RunID != cancelled.RunID {
		t.Fatalf("left = %+v (problem %q), want only the cancelled run's item", left, problem)
	}
	var stdout, stderr bytes.Buffer
	printClaimsLeftAlone(&stdout, &stderr, left, problem)
	said := stdout.String()
	for _, want := range []string{"left as it is: yoyodyne-9k1y.6.1 (Stopped from outside)", cancelled.RunID, "ended cancelled", "no run of this item owes one", "the development manager's to decide"} {
		if !strings.Contains(said, want) {
			t.Errorf("the sweep said %q, want it to contain %q", said, want)
		}
	}
	if strings.Contains(said, "yoyodyne-going") || stderr.Len() != 0 {
		t.Errorf("the sweep named a carried item or a problem: %q / %q", said, stderr.String())
	}
}
