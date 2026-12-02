package readmodel

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type shadowQueues struct {
	entries     []runstate.MergeQueueEntry
	generations map[string][]runstate.MergeQueueGeneration
}

var shadowKey = runstate.MergeQueueKey{TargetBranch: "main"}

func (q shadowQueues) Keys() ([]runstate.MergeQueueKey, error) {
	return []runstate.MergeQueueKey{shadowKey}, nil
}

func (q shadowQueues) Entries(runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error) {
	return q.entries, nil
}

func (q shadowQueues) Generations(_ runstate.MergeQueueKey, entryID string) ([]runstate.MergeQueueGeneration, error) {
	return q.generations[entryID], nil
}

type shadowSpend struct {
	lines []runstate.Spend
	err   error
}

func (s shadowSpend) Read() (runstate.SpendLog, error) {
	return runstate.SpendLog{Lines: s.lines}, s.err
}

func shadowedGeneration(number uint64, at time.Time, counting, shadow, shadowProblem string) runstate.MergeQueueGeneration {
	finished := at
	session := "counting-" + string(rune('0'+number))
	generation := runstate.MergeQueueGeneration{Number: number, TargetBranch: "main", Candidate: "c" + string(rune('0'+number)),
		ShadowReview: &runstate.MergeQueueShadowReview{StartedAt: at, FinishedAt: &finished, Model: "sonnet", Decision: shadow, Problem: shadowProblem,
			Sessions: []string{"shadow-" + string(rune('0'+number))}}}
	if counting != "" {
		generation.Review = &runstate.MergeQueueReviewEvidence{StartedAt: at, FinishedAt: &finished, Model: "opus", Decision: counting, SessionID: session}
	}
	return generation
}

func priced(session string, comparison bool, amount float64) runstate.Spend {
	return runstate.Spend{SessionID: session, Comparison: comparison, AmountUSD: amount, Classification: runstate.SpendKnown}
}

// Each candidate's two verdicts are compared on approve, repair or escalate,
// and each review is charged what the cost log's lines for its own sessions
// say, the shadow's only on lines marked as a comparison.
func TestTheShadowReviewListingComparesVerdictsAndChargesEachReviewItsOwnLines(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 11, 29, 9, 0, 0, 0, time.UTC)
	queues := shadowQueues{
		entries: []runstate.MergeQueueEntry{{EntryID: "e1", Order: 1, WorkItemID: "item-1", WorkItemTitle: "First", RunID: "run-1"}, {EntryID: "e2", Order: 2, WorkItemID: "item-2", RunID: "run-2"}},
		generations: map[string][]runstate.MergeQueueGeneration{
			"e1": {
				shadowedGeneration(1, at, "approve", "approve", ""),
				shadowedGeneration(2, at.Add(time.Minute), "approve", "repair", ""),
				{Number: 3, TargetBranch: "main"}, // never shadowed
			},
			"e2": {
				shadowedGeneration(4, at.Add(2*time.Minute), "repair", "approve", ""),
				shadowedGeneration(5, at.Add(3*time.Minute), "escalate", "repair", ""),
				shadowedGeneration(6, at.Add(4*time.Minute), "approve", "", "the shadow review failed: provider gone"),
				shadowedGeneration(7, at.Add(5*time.Minute), "", "approve", ""),
			},
		},
	}
	spend := shadowSpend{lines: []runstate.Spend{
		priced("counting-2", false, 1.0), priced("counting-2", false, 0.2),
		priced("shadow-2", true, 0.5),
		// A shadow session's line not marked a comparison is not the shadow's.
		priced("shadow-2", false, 9),
		// A counting session's line marked a comparison is not the counting review's.
		priced("counting-2", true, 9),
		{SessionID: "shadow-4", Comparison: true},
	}}
	listing := ReadShadowReviews(ShadowReviewSources{Queues: queues, Spend: spend, Kind: "cheaper"})
	if listing.Problem != "" || len(listing.Entries) != 6 {
		t.Fatalf("listing = %+v, want the six shadowed candidates", listing)
	}
	if listing.Compared != 4 || listing.Agreements != 1 || listing.ShadowSentBackApproved != 1 || listing.ShadowApprovedRefused != 1 || listing.NotCompared != 2 {
		t.Fatalf("counts = compared %d, agree %d, sent back approved %d, approved refused %d, not compared %d",
			listing.Compared, listing.Agreements, listing.ShadowSentBackApproved, listing.ShadowApprovedRefused, listing.NotCompared)
	}
	second := listing.Entries[1]
	if second.Generation != 2 || math.Abs(second.CountingCostUSD-1.2) > 1e-9 || second.ShadowCostUSD != 0.5 || second.Agree || !second.Compared || second.WorkItemName != "First" {
		t.Fatalf("second entry = %+v, want counting $1.20 and shadow $0.50, disagreeing", second)
	}
	if math.Abs(listing.CountingCostUSD-1.2) > 1e-9 || listing.ShadowCostUSD != 0.5 || listing.Unpriced != 1 {
		t.Fatalf("totals = %v, %v, %d unpriced", listing.CountingCostUSD, listing.ShadowCostUSD, listing.Unpriced)
	}
	if failed := listing.Entries[4]; failed.Compared || !strings.Contains(failed.Problem, "provider gone") {
		t.Fatalf("failed shadow entry = %+v, want it not compared, saying why", failed)
	}
	if unsettled := listing.Entries[5]; unsettled.Compared || !strings.Contains(unsettled.Problem, "counting review has not reached a verdict") {
		t.Fatalf("unsettled entry = %+v, want it not compared, saying why", unsettled)
	}

	rendered := listing.Render()
	for _, want := range []string{
		"on, on the cheaper model",
		"4 candidates compared: 1 agree, 3 disagree",
		"sent back 1 candidate the counting review approved, and approved 1 candidate the counting review sent back",
		"cost at least $1.20 and the second reviews at least $0.50",
		"Only the counting review's verdict decides anything",
		"First (item-1, run run-1), candidate 2 of entry 1 on main: counting opus approve ($1.20), second sonnet repair ($0.50): disagree",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("rendered listing lacks %q:\n%s", want, rendered)
		}
	}
}

func TestTheShadowReviewListingSaysWhenItIsOffOrTheCostLogIsUnreadable(t *testing.T) {
	t.Parallel()

	off := ReadShadowReviews(ShadowReviewSources{Queues: shadowQueues{}, Spend: shadowSpend{}})
	if off.Problem != "" || off.Kind != "" || !strings.Contains(off.Render(), "beside the review that counts: off.") {
		t.Fatalf("off = %+v\n%s", off, off.Render())
	}
	unread := ReadShadowReviews(ShadowReviewSources{Queues: shadowQueues{}, Spend: shadowSpend{err: errors.New("disk gone")}, Kind: "cheaper"})
	if !strings.Contains(unread.Problem, "the cost log could not be read, so no cost is shown: disk gone") {
		t.Fatalf("problem = %q", unread.Problem)
	}
	unwired := ReadShadowReviews(ShadowReviewSources{})
	if unwired.Problem == "" {
		t.Fatal("a listing with no merge queues wired said nothing")
	}
}
