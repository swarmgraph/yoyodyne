package readmodel

import (
	"math"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A merge queue candidate of three entries is reviewed once, and that one line
// of the cost log lists each entry's run with a third. Each item whose change
// it landed is charged a third of the review, and an older line with no shares
// is charged wholly to the item it names.
func TestACompletedItemIsChargedItsShareOfACandidatesReview(t *testing.T) {
	at := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	runs := []string{"run-0123456789abcdef0123456789abcdef", "run-1123456789abcdef0123456789abcdef", "run-2123456789abcdef0123456789abcdef"}
	items := []string{"yoyodyne-aaa", "yoyodyne-bbb", "yoyodyne-ccc"}
	var states []runstate.State
	var entries []runstate.MergeQueueCandidateEntry
	for index := range runs {
		ended := at
		states = append(states, runstate.State{RunID: runs[index], WorkItemID: items[index], StartedAt: at.Add(-time.Hour), CompletedAt: &ended, Integration: &runstate.Integration{}})
		entries = append(entries, runstate.MergeQueueCandidateEntry{RunID: runs[index], WorkItemID: items[index]})
	}
	review := runstate.Spend{At: at, Role: "reviewer", Phase: runstate.SpendPhaseReview, Classification: runstate.SpendKnown, AmountUSD: 0.90,
		RunID: runs[0], WorkItemID: items[0], Shares: runstate.EqualSpendShares(entries)}
	// Written before shares were kept: the first item's own development.
	development := runstate.Spend{At: at.Add(-30 * time.Minute), Role: "developer", Phase: runstate.SpendPhaseDevelopment, Classification: runstate.SpendKnown, AmountUSD: 2,
		RunID: runs[0], WorkItemID: items[0]}

	completed := completedItems([]runstate.Spend{development, review}, states, nil, at.Add(-24*time.Hour), at.Add(time.Hour))
	if len(completed) != 3 {
		t.Fatalf("completed items are %+v, want three", completed)
	}
	total := 0.0
	for _, item := range completed {
		if math.Abs(item.ReviewUSD-0.30) > 1e-9 {
			t.Fatalf("item %s is charged %v for the review, want a third of 0.90", item.WorkItemID, item.ReviewUSD)
		}
		want := 0.0
		if item.WorkItemID == items[0] {
			want = 2
		}
		if item.DevelopmentUSD != want {
			t.Fatalf("item %s is charged %v for development, want %v", item.WorkItemID, item.DevelopmentUSD, want)
		}
		total += item.ReviewUSD
	}
	if math.Abs(total-0.90) > 1e-9 {
		t.Fatalf("the items' shares of the review add up to %v, want the whole 0.90", total)
	}
}
