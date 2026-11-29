package runstate

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/pricing"
)

// threeEntryCandidate is a candidate of three entries, each its own run and
// work item, in the order the candidate applies them.
func threeEntryCandidate() []MergeQueueCandidateEntry {
	return []MergeQueueCandidateEntry{
		{EntryID: "mqe-00000000000000000000000000000001", EntryOrder: 1, RunID: "run-0123456789abcdef0123456789abcdef", WorkItemID: "yoyodyne-ifd.182", Head: "a"},
		{EntryID: "mqe-00000000000000000000000000000002", EntryOrder: 2, RunID: "run-1123456789abcdef0123456789abcdef", WorkItemID: "yoyodyne-ifd.183", Head: "b"},
		{EntryID: "mqe-00000000000000000000000000000003", EntryOrder: 3, RunID: "run-2123456789abcdef0123456789abcdef", WorkItemID: "yoyodyne-ifd.184", Head: "c"},
	}
}

// sharedReview is the review of the three-entry candidate, recorded under the
// first entry's run with a share of one third for each entry's run.
func sharedReview(amount float64) Spend {
	line := testSpend(SpendPhaseReview, amount)
	line.Role, line.Agent = "reviewer", "reviewer"
	line.Shares = EqualSpendShares(threeEntryCandidate())
	return line
}

func nearShare(got, want float64) bool { return math.Abs(got-want) < 1e-9 }

func TestACandidateOfThreeEntriesKeepsItsReviewAsOneLineWithAThirdForEachRun(t *testing.T) {
	t.Parallel()

	store := newTestSpendStore(t, t.TempDir())
	if err := store.Append(sharedReview(0.90)); err != nil {
		t.Fatalf("Append() error = %v", err)
	}
	lines, err := store.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if len(lines) != 1 {
		t.Fatalf("the review is %d lines of the cost log, want one", len(lines))
	}
	line := lines[0]
	if len(line.Shares) != 3 {
		t.Fatalf("the line lists %d shares, want 3: %#v", len(line.Shares), line.Shares)
	}
	for _, entry := range threeEntryCandidate() {
		if got := line.ShareFor(entry.RunID); !nearShare(got, 1.0/3) {
			t.Fatalf("run %s's share = %v, want one third", entry.RunID, got)
		}
		// Each run's price counts a third of the line's amount.
		var kinds CostKinds
		kinds.AddPart(line, line.ItemShareFor(entry.WorkItemID))
		if !nearShare(kinds.ReportedUSD, 0.30) || kinds.Calls != 1 {
			t.Fatalf("item %s is charged %v over %d calls, want 0.30 over one", entry.WorkItemID, kinds.ReportedUSD, kinds.Calls)
		}
		// Asking for one run's spend finds the line, whichever run is asked for.
		if !(SpendQuery{Match: entry.RunID}).Covers(line) || !(SpendQuery{Match: entry.WorkItemID}).Covers(line) {
			t.Fatalf("asking for %s's spend does not find the line it has a share of", entry.RunID)
		}
	}
	// A total over every line counts the call once and in full.
	total := KindsOf(lines, nil)
	if !nearShare(total.ReportedUSD, 0.90) || total.Calls != 1 {
		t.Fatalf("the total is %v over %d calls, want 0.90 over one", total.ReportedUSD, total.Calls)
	}
	// The three shares add up to the whole, unrounded.
	sum := 0.0
	for _, charge := range line.ChargedItems() {
		sum += charge.Fraction * line.AmountUSD
	}
	if !nearShare(sum, 0.90) {
		t.Fatalf("the shares add up to %v, want the whole 0.90", sum)
	}
}

func TestALineWithNoSharesCountsWhollyToTheRunItIsRecordedUnder(t *testing.T) {
	t.Parallel()

	// Every line written before shares were kept, and every line of a candidate
	// of one entry, lists none.
	line := testSpend(SpendPhaseReview, 0.90)
	if line.Shared() {
		t.Fatal("a line of one run lists shares")
	}
	if got := line.ShareFor(line.RunID); got != 1 {
		t.Fatalf("the run it is recorded under counts %v of it, want all", got)
	}
	if got := line.ShareFor("run-1123456789abcdef0123456789abcdef"); got != 0 {
		t.Fatalf("another run counts %v of it, want none", got)
	}
	if got := line.ItemShareFor(line.WorkItemID); got != 1 {
		t.Fatalf("its item counts %v of it, want all", got)
	}
	// A line written before the field existed reads back with none.
	store := newTestSpendStore(t, t.TempDir())
	if err := store.Append(line); err != nil {
		t.Fatalf("Append() error = %v", err)
	}
	lines, err := store.List()
	if err != nil || len(lines) != 1 || lines[0].Shared() {
		t.Fatalf("List() = %#v, %v; want one line with no shares", lines, err)
	}
	if encoded, err := encodeSpendForTest(line); err != nil || strings.Contains(encoded, "shares") {
		t.Fatalf("a line with no shares is written as %s (%v); want no shares key", encoded, err)
	}
	// A candidate of one entry gives no shares.
	if shares := EqualSpendShares(threeEntryCandidate()[:1]); shares != nil {
		t.Fatalf("a candidate of one entry gives shares %#v, want none", shares)
	}
}

func TestALaterEstimateOfASharedCallMovesEveryShareTogether(t *testing.T) {
	t.Parallel()

	store := newTestSpendStore(t, t.TempDir())
	original := sharedReview(0)
	original.Classification, original.Unknown = SpendUnknown, "the provider did not say"
	original.InvocationID = "call-000000000000000000000001"
	original.Cost = &pricing.Figure{Kind: pricing.KindEstimated, USD: 3, Entry: "opus", Schedule: "2026-11-01"}
	if err := store.Append(original); err != nil {
		t.Fatalf("Append() error = %v", err)
	}
	revision := original
	revision.InvocationID = "call-000000000000000000000002"
	revision.Revises = original.InvocationID
	revision.Replaces = "opus at rate data 2026-11-01"
	revision.Cost = &pricing.Figure{Kind: pricing.KindEstimated, USD: 6, Entry: "opus", Schedule: "2026-11-28"}
	if err := store.Append(revision); err != nil {
		t.Fatalf("Append() error = %v", err)
	}
	lines, err := store.List()
	if err != nil || len(lines) != 1 {
		t.Fatalf("List() = %d lines, %v; want the estimate folded onto the one call", len(lines), err)
	}
	for _, entry := range threeEntryCandidate() {
		var kinds CostKinds
		kinds.AddPart(lines[0], lines[0].ItemShareFor(entry.WorkItemID))
		if !nearShare(kinds.EstimatedUSD, 2) {
			t.Fatalf("item %s is estimated at %v after the new estimate, want 2", entry.WorkItemID, kinds.EstimatedUSD)
		}
	}
	if total := KindsOf(lines, nil); !nearShare(total.EstimatedUSD, 6) || total.Calls != 1 {
		t.Fatalf("the total is %v over %d calls, want 6 over one", total.EstimatedUSD, total.Calls)
	}
}

func TestSharesThatDoNotHoldTogetherAreRefused(t *testing.T) {
	t.Parallel()

	for name, breaks := range map[string]func(*Spend){
		"one share":          func(line *Spend) { line.Shares = line.Shares[:1] },
		"not the whole":      func(line *Spend) { line.Shares = line.Shares[:2] },
		"a run twice":        func(line *Spend) { line.Shares[2].RunID = line.Shares[1].RunID },
		"no work item":       func(line *Spend) { line.Shares[1].WorkItemID = "" },
		"recorded elsewhere": func(line *Spend) { line.RunID = "run-3123456789abcdef0123456789abcdef" },
		"another item":       func(line *Spend) { line.WorkItemID = "yoyodyne-ifd.999" },
		"uneven parts": func(line *Spend) {
			line.Shares[0].Numerator, line.Shares[1].Numerator, line.Shares[2].Numerator = 2, 1, 0
		},
		"not a run": func(line *Spend) {
			line.RunID, line.WorkItemID = "", ""
			line.ConversationID = "conversation-0123456789abcdef0123456789abcdef"
		},
	} {
		line := sharedReview(0.90)
		breaks(&line)
		if err := line.Validate(); err == nil {
			t.Fatalf("%s: Validate() accepted shares %#v", name, line.Shares)
		}
	}
	if err := sharedReview(0.90).Validate(); err != nil {
		t.Fatalf("Validate() refused a candidate's three equal shares: %v", err)
	}
}

func TestAGenerationOfThreeEntriesSharesItsCallsAndRecordsWhichRunHoldsThem(t *testing.T) {
	t.Parallel()

	entries := threeEntryCandidate()
	generation := MergeQueueGeneration{
		Number: 1, EntryID: entries[0].EntryID, EntryOrder: entries[0].EntryOrder,
		Heads: []string{"a", "b", "c"}, Entries: entries, CallsRecordedUnder: entries[0].RunID,
	}
	shares, err := generation.CallShares()
	if err != nil {
		t.Fatalf("CallShares() error = %v", err)
	}
	if len(shares) != 3 {
		t.Fatalf("CallShares() = %#v, want three", shares)
	}
	for index, share := range shares {
		if share.RunID != entries[index].RunID || share.WorkItemID != entries[index].WorkItemID || share.Numerator != 1 || share.Denominator != 3 {
			t.Fatalf("share %d = %#v, want one third for %s", index+1, share, entries[index].RunID)
		}
	}
	generation.CallsRecordedUnder = entries[1].RunID
	if err := generation.validateEntries(); err == nil {
		t.Fatal("a generation whose calls are recorded under a run other than its first entry's was accepted")
	}

	// A generation recorded before the list was kept is a list of one, charged
	// whole.
	old := MergeQueueGeneration{Number: 1, EntryID: entries[0].EntryID, EntryOrder: 1, Heads: []string{"a"}}
	if shares, err := old.CallShares(); err != nil || shares != nil {
		t.Fatalf("an old generation's CallShares() = %#v, %v; want none", shares, err)
	}
}

func encodeSpendForTest(line Spend) (string, error) {
	encoded, err := json.Marshal(line)
	return string(encoded), err
}

func TestASpendQueryForOneRunOrItemCountsItsShareAndATotalCountsTheWhole(t *testing.T) {
	t.Parallel()

	old := testSpend(SpendPhaseDevelopment, 2)
	lines := []Spend{sharedReview(0.90), old}
	for _, entry := range threeEntryCandidate() {
		for _, match := range []string{entry.RunID, entry.WorkItemID} {
			kinds := KindsFor(lines, SpendQuery{Match: match})
			want := 0.30
			if entry.RunID == old.RunID {
				// The first entry's run also holds a line with no shares, counted whole.
				want += 2
			}
			if !nearShare(kinds.ReportedUSD, want) {
				t.Fatalf("asking about %s gives %v, want %v", match, kinds.ReportedUSD, want)
			}
		}
	}
	if total := KindsFor(lines, SpendQuery{}); !nearShare(total.ReportedUSD, 2.90) || total.Calls != 2 {
		t.Fatalf("the total is %v over %d calls, want 2.90 over two", total.ReportedUSD, total.Calls)
	}
	if part := (SpendQuery{Match: "run-9123456789abcdef0123456789abcdef"}).Part(lines[0]); part != 0 {
		t.Fatalf("a run with no share counts %v of the line, want none", part)
	}
}
