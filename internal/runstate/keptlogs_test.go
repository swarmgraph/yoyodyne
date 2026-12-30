package runstate

import (
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/pricing"
)

// appendRaw writes bytes onto the end of a log, as a write cut short leaves
// them.
func appendRaw(t *testing.T, path, text string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("OpenFile() error = %v", err)
	}
	defer file.Close()
	if _, err := file.WriteString(text); err != nil {
		t.Fatalf("append: %v", err)
	}
}

// sweepsAgree fails where a kept listing of the sweep log says anything List
// would not, and returns how many bytes the kept listing decoded.
func sweepsAgree(t *testing.T, store *SweepStore, kept *KeptSweepLog) int64 {
	t.Helper()
	before := kept.DecodedBytes()
	recorded, unreadable, err := store.ListKept(kept)
	fresh, freshUnreadable, freshErr := store.List()
	if (err == nil) != (freshErr == nil) {
		t.Fatalf("ListKept() error = %v, List() error = %v", err, freshErr)
	}
	if !reflect.DeepEqual(recorded, fresh) || !reflect.DeepEqual(unreadable, freshUnreadable) {
		t.Fatalf("ListKept() = %#v, %#v\nwant what List says, %#v, %#v", recorded, unreadable, fresh, freshUnreadable)
	}
	return kept.DecodedBytes() - before
}

// A kept listing of the sweep log lists what List does whatever happened in
// between — nothing, records appended, a record cut short and closed off, the
// log replaced — and decodes only what was appended.
func TestAKeptListingOfTheSweepLogDecodesOnlyWhatWasAppended(t *testing.T) {
	root := t.TempDir()
	store, err := NewSweepStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewSweepStore() error = %v", err)
	}
	kept := &KeptSweepLog{}
	if decoded := sweepsAgree(t, store, kept); decoded != 0 {
		t.Fatalf("a listing of no log decoded %d bytes", decoded)
	}
	at := time.Date(2026, 12, 13, 15, 0, 0, 0, time.UTC)
	record := func(task string) {
		t.Helper()
		if err := store.Append(Sweep{Task: task, Role: "development-manager", StartedAt: at, EndedAt: at.Add(time.Minute), Problem: "the role could not be reached"}); err != nil {
			t.Fatalf("Append() error = %v", err)
		}
	}
	record("first")
	record("second")
	if decoded := sweepsAgree(t, store, kept); decoded == 0 {
		t.Fatal("the first listing decoded nothing")
	}
	if decoded := sweepsAgree(t, store, kept); decoded != 0 {
		t.Fatalf("a listing over nothing appended decoded %d bytes, want none", decoded)
	}
	info, _ := os.Stat(store.Path())
	record("third")
	grown, _ := os.Stat(store.Path())
	if decoded := sweepsAgree(t, store, kept); decoded != grown.Size()-info.Size() {
		t.Fatalf("a listing after one record was appended decoded %d bytes, want the %d appended", decoded, grown.Size()-info.Size())
	}

	// A record cut short is a line nobody can read until it is closed off, and
	// it is read again on every listing until then.
	appendRaw(t, store.Path(), `{"task":"cut`)
	for range 2 {
		if decoded := sweepsAgree(t, store, kept); decoded == 0 {
			t.Fatal("a listing with a line not yet ended did not read it")
		}
	}
	record("fourth")
	sweepsAgree(t, store, kept)
	if decoded := sweepsAgree(t, store, kept); decoded != 0 {
		t.Fatalf("a listing over nothing appended decoded %d bytes, want none", decoded)
	}

	// A log replaced by a rename is read again from its start.
	replacement := store.Path() + ".new"
	if err := os.WriteFile(replacement, nil, 0o600); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	if err := os.Rename(replacement, store.Path()); err != nil {
		t.Fatalf("Rename() error = %v", err)
	}
	record("replaced")
	sweepsAgree(t, store, kept)
	if err := os.Remove(store.Path()); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	sweepsAgree(t, store, kept)
}

// branchReviewLines is what Read answers of the lines charged to a branch
// review call, which is what a kept reading of the cost log answers.
func branchReviewLines(log SpendLog) SpendLog {
	var lines []Spend
	for _, line := range log.Lines {
		if line.BranchReviewID != "" {
			lines = append(lines, line)
		}
	}
	return SpendLog{Lines: lines, Unreadable: log.Unreadable}
}

// spendsAgree fails where a kept reading of the cost log says anything other
// than what Read says of the lines charged to a branch review call, and
// returns how many bytes the kept reading decoded.
func spendsAgree(t *testing.T, store *SpendStore, kept *KeptSpendLog) int64 {
	t.Helper()
	before := kept.DecodedBytes()
	read, err := store.ReadBranchReviewsKept(kept)
	if err != nil {
		t.Fatalf("ReadBranchReviewsKept() error = %v", err)
	}
	fresh, err := store.Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if want := branchReviewLines(fresh); !reflect.DeepEqual(read, want) {
		t.Fatalf("ReadBranchReviewsKept() = %#v\nwant what Read says of the branch review lines, %#v", read, want)
	}
	return kept.DecodedBytes() - before
}

// branchReviewSpend is one call of a branch review: a judgment of what joins
// a named epic, charged to the reservation id.
func branchReviewSpend(id string, amount float64) Spend {
	line := testSpend(SpendPhaseReview, amount)
	line.RunID, line.WorkItemID, line.BranchReviewID = "", "", id
	line.SessionID = "session-" + id
	return line
}

// A kept reading of the cost log reads what Read does of the lines charged to
// a branch review call — a resumed session's running totals corrected, a later
// estimate folded onto its call, a line not yet ended read without being kept —
// decodes only what was appended, and keeps only those lines however many
// others the log holds. Totals over what it answers are the totals over the
// whole log read afresh.
func TestAKeptReadingOfTheCostLogDecodesOnlyWhatWasAppended(t *testing.T) {
	store := newTestSpendStore(t, t.TempDir())
	kept := &KeptSpendLog{}
	spendsAgree(t, store, kept)
	appendLine := func(line Spend) {
		t.Helper()
		if err := store.Append(line); err != nil {
			t.Fatalf("Append() error = %v", err)
		}
	}
	// Two calls of one session whose provider reported running totals, the
	// second of which Read prices at what the total rose by, among calls of a
	// run, which the reading does not keep.
	appendLine(testSpend(SpendPhaseDevelopment, 4))
	appendLine(branchReviewSpend("judgment-1", 2))
	if decoded := spendsAgree(t, store, kept); decoded == 0 {
		t.Fatal("the first reading decoded nothing")
	}
	if decoded := spendsAgree(t, store, kept); decoded != 0 {
		t.Fatalf("a reading over nothing appended decoded %d bytes, want none", decoded)
	}
	appendLine(testSpend(SpendPhaseRepair, 7))
	appendLine(branchReviewSpend("judgment-1", 5))
	spendsAgree(t, store, kept)

	// A later estimate of a branch review call is folded onto it, and one of a
	// run's call is folded onto that call and kept nowhere.
	estimate := func(line Spend, invocation string, usd float64) (Spend, Spend) {
		line.Classification, line.Unknown = SpendUnknown, "the provider did not say"
		line.InvocationID = invocation
		line.Cost = &pricing.Figure{Kind: pricing.KindEstimated, USD: usd, Entry: "opus", Schedule: "2026-11-01"}
		revision := line
		revision.InvocationID = invocation[:len(invocation)-1] + "9"
		revision.Revises = line.InvocationID
		revision.Replaces = "opus at rate data 2026-11-01"
		revision.Cost = &pricing.Figure{Kind: pricing.KindEstimated, USD: 2 * usd, Entry: "opus", Schedule: "2026-11-28"}
		return line, revision
	}
	judged, judgedAgain := estimate(branchReviewSpend("judgment-2", 0), "call-000000000000000000000001", 3)
	ran, ranAgain := estimate(testSpend(SpendPhaseReview, 0), "call-000000000000000000000002", 4)
	appendLine(judged)
	appendLine(ran)
	spendsAgree(t, store, kept)
	appendLine(judgedAgain)
	appendLine(ranAgain)
	spendsAgree(t, store, kept)

	// A third call of the branch review's session, cut short and then written
	// whole: the reading that finds it cut short corrects nothing it keeps.
	appendRaw(t, store.Path(), `{"schema_version":`)
	for range 2 {
		spendsAgree(t, store, kept)
	}
	appendRaw(t, store.Path(), "\n")
	appendLine(branchReviewSpend("judgment-1", 9))
	for range 10 {
		appendLine(testSpend(SpendPhaseRepair, 1))
	}
	spendsAgree(t, store, kept)
	if decoded := spendsAgree(t, store, kept); decoded != 0 {
		t.Fatalf("a reading over nothing appended decoded %d bytes, want none", decoded)
	}
	if held := kept.Held(); held != 4 {
		t.Fatalf("the kept reading holds %d lines, want only the 4 charged to a branch review call", held)
	}

	// The totals a named epic's cost reads are the totals over the whole log.
	read, err := store.ReadBranchReviewsKept(kept)
	if err != nil {
		t.Fatalf("ReadBranchReviewsKept() error = %v", err)
	}
	fresh, err := store.Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	for _, id := range []string{"judgment-1", "judgment-2"} {
		charged := func(line Spend) bool { return line.BranchReviewID == id }
		if got, want := KindsOf(read.Lines, charged), KindsOf(fresh.Lines, charged); !reflect.DeepEqual(got, want) || got.Calls == 0 {
			t.Fatalf("the totals of %s read through what was kept are %+v, want %+v", id, got, want)
		}
	}
}

// A store remembering what it decoded reads every record as Read does and
// decodes only the records whose files changed since, and forgets a record
// whose file has gone.
func TestARememberingRunStoreDecodesOnlyTheRecordsThatChanged(t *testing.T) {
	store := newTestStore(t)
	var recorded []State
	for range 3 {
		state := testState(t, StatusSucceeded)
		if err := store.Create(state); err != nil {
			t.Fatalf("Create() error = %v", err)
		}
		recorded = append(recorded, state)
	}
	memo := &RecordMemo{}
	remembering := store.Remembering(memo)
	agree := func() int {
		t.Helper()
		before := memo.Decoded()
		states, err := remembering.Recorded()
		if err != nil {
			t.Fatalf("Recorded() error = %v", err)
		}
		fresh, err := store.Recorded()
		if err != nil {
			t.Fatalf("Recorded() error = %v", err)
		}
		if !reflect.DeepEqual(states, fresh) {
			t.Fatalf("a remembering store lists %#v\nwant %#v", states, fresh)
		}
		return memo.Decoded() - before
	}
	if decoded := agree(); decoded != 3 {
		t.Fatalf("the first listing decoded %d records, want 3", decoded)
	}
	if decoded := agree(); decoded != 0 {
		t.Fatalf("a listing over nothing changed decoded %d records, want none", decoded)
	}
	changed := recorded[0]
	changed.UpdatedAt = changed.UpdatedAt.Add(time.Minute)
	changed.Blocker = "the checks failed"
	if err := store.Save(changed); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	if decoded := agree(); decoded != 1 {
		t.Fatalf("a listing after one record changed decoded %d records, want it alone", decoded)
	}
	if read, err := remembering.Read(changed.RunID); err != nil || read.Blocker != changed.Blocker {
		t.Fatalf("Read() = %q, %v; want the record as it now stands", read.Blocker, err)
	}
	gone, err := store.statePath(recorded[1].RunID)
	if err != nil {
		t.Fatalf("statePath() error = %v", err)
	}
	if err := os.Remove(gone); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	agree()
	memo.mu.Lock()
	_, held := memo.kept[recorded[1].RunID]
	memo.mu.Unlock()
	if held {
		t.Fatal("the memo still holds a record whose file has gone")
	}
}

// A cost log replaced by another file, cut back, or cut back and grown past
// where the last reading stopped is read again from its start, and one with a
// line nothing can read says so each time: every reading answers as Read does.
func TestAKeptReadingOfTheCostLogStartsAgainWhereTheLogIsNotTheOneItRead(t *testing.T) {
	t.Parallel()
	store := newTestSpendStore(t, t.TempDir())
	kept := &KeptSpendLog{}
	fill := func(amounts ...float64) {
		t.Helper()
		for _, amount := range amounts {
			if err := store.Append(branchReviewSpend("judgment-1", amount)); err != nil {
				t.Fatal(err)
			}
		}
	}
	size := func() int64 {
		t.Helper()
		info, err := os.Stat(store.Path())
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	fill(1, 2, 3)
	appendRaw(t, store.Path(), "{not a spend}\n")
	fill(4)
	spendsAgree(t, store, kept)
	if decoded := spendsAgree(t, store, kept); decoded != 0 {
		t.Fatalf("a reading over nothing appended, with an unreadable line kept, decoded %d bytes, want none", decoded)
	}

	// Cut back in place, and then grown past where the last reading stopped.
	stopped := size()
	if err := os.Truncate(store.Path(), 0); err != nil {
		t.Fatal(err)
	}
	fill(10)
	spendsAgree(t, store, kept)
	stopped = max(stopped, size())
	if err := os.Truncate(store.Path(), 0); err != nil {
		t.Fatal(err)
	}
	for size() <= stopped {
		fill(20)
	}
	spendsAgree(t, store, kept)

	// Replaced by another, longer file.
	longer, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	replacement := store.Path() + ".new"
	if err := os.WriteFile(replacement, append(longer[:len(longer):len(longer)], longer...), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(replacement, store.Path()); err != nil {
		t.Fatal(err)
	}
	spendsAgree(t, store, kept)
	fill(30)
	if decoded, whole := spendsAgree(t, store, kept), size(); decoded == 0 || decoded >= whole/2 {
		t.Fatalf("one line appended to the replaced log decoded %d of its %d bytes, want that line alone", decoded, whole)
	}
}
