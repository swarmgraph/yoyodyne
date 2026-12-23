package runstate

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/pricing"
)

// readFrom is what Read answers of the lines recorded from since on, which is
// what ReadSince answers.
func readFrom(t *testing.T, store *SpendStore, since time.Time) SpendLog {
	t.Helper()
	whole, err := store.Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	narrowed := SpendLog{Unreadable: whole.Unreadable}
	for _, line := range whole.Lines {
		if line.At.Before(since) {
			narrowed.Earlier = true
			continue
		}
		narrowed.Lines = append(narrowed.Lines, line)
	}
	return narrowed
}

// sinceAgrees fails where ReadSince says anything Read does not of the lines
// from since on.
func sinceAgrees(t *testing.T, store *SpendStore, since time.Time) SpendLog {
	t.Helper()
	got, err := store.ReadSince(since)
	if err != nil {
		t.Fatalf("ReadSince() error = %v", err)
	}
	if want := readFrom(t, store, since); !reflect.DeepEqual(got, want) {
		t.Fatalf("ReadSince() = %#v\nwant what Read says from %s on, %#v", got, since, want)
	}
	return got
}

// forgetSummary drops what this process holds of the store's summary, so the
// next reading starts from the copy on disk, as another process would.
func forgetSummary(store *SpendStore) {
	keptSummaries.mu.Lock()
	defer keptSummaries.mu.Unlock()
	delete(keptSummaries.logs, store.Path())
}

// The recent lines of the cost log read from the summary are what Read says of
// them: a session's running total corrected by its calls before the horizon, a
// later estimate folded onto a recent call and onto nothing for an old one, an
// estimate of a call the log never recorded kept as a line of its own, an
// unreadable line counted, a line not yet ended read without being kept, and
// every line charged to a branch review call held however old, which a kept
// reading for a named epic's cost starts from.
func TestReadingTheCostLogFromTheSummaryAnswersAsReadDoes(t *testing.T) {
	store := newTestSpendStore(t, t.TempDir())
	now := time.Now()
	old, recent, since := now.AddDate(0, 0, -60), now.AddDate(0, 0, -2), now.AddDate(0, 0, -7)
	appendLine := func(line Spend, at time.Time) Spend {
		t.Helper()
		line.At = at
		if err := store.Append(line); err != nil {
			t.Fatalf("Append() error = %v", err)
		}
		return line
	}
	estimated := func(line Spend, invocation string, usd float64) Spend {
		line.Classification, line.Unknown = SpendUnknown, "the provider did not say"
		line.InvocationID = invocation
		line.Cost = &pricing.Figure{Kind: pricing.KindEstimated, USD: usd, Entry: "opus", Schedule: "2026-11-01"}
		return line
	}
	revised := func(line Spend, revises string, usd float64) Spend {
		line.InvocationID = revises[:len(revises)-1] + "9"
		line.Revises = revises
		line.Replaces = "opus at rate data 2026-11-01"
		line.Cost = &pricing.Figure{Kind: pricing.KindEstimated, USD: usd, Entry: "opus", Schedule: "2026-11-28"}
		return line
	}

	sinceAgrees(t, store, since)
	// One session's running total, $4.00 long ago and $7.00 now: the recent
	// call cost $3.00, by the call before the horizon.
	appendLine(testSpend(SpendPhaseDevelopment, 4), old)
	appendLine(branchReviewSpend("judgment-1", 2), old)
	oldCall := appendLine(estimated(testSpend(SpendPhaseReview, 0), "call-000000000000000000000001", 4), old)
	recentCall := appendLine(estimated(testSpend(SpendPhaseReview, 0), "call-000000000000000000000002", 5), recent)
	appendLine(testSpend(SpendPhaseDevelopment, 7), recent)
	if got := sinceAgrees(t, store, since); !got.Earlier || len(got.Lines) != 2 {
		t.Fatalf("ReadSince() = %+v, want the two recent lines and lines left out before them", got)
	}
	appendLine(revised(oldCall, oldCall.InvocationID, 8), recent)
	appendLine(revised(recentCall, recentCall.InvocationID, 10), recent)
	appendLine(revised(recentCall, "call-000000000000000000000003", 11), recent)
	appendRaw(t, store.Path(), "not a spend\n")
	appendLine(branchReviewSpend("judgment-1", 9), recent)
	sinceAgrees(t, store, since)

	// A line cut short is read for the answer and kept out of the summary.
	appendRaw(t, store.Path(), `{"schema_version":`)
	sinceAgrees(t, store, since)
	forgetSummary(store)
	sinceAgrees(t, store, since)
	appendRaw(t, store.Path(), "\n")
	appendLine(testSpend(SpendPhaseRepair, 1), recent)

	// Another process starting from the copy on disk reads on from it, and
	// what it holds is what it answers from.
	forgetSummary(store)
	sinceAgrees(t, store, since)
	var stored spendSummary
	if err := readBoundedSummary(store.summaryPath(), &stored); err != nil {
		t.Fatalf("read the summary: %v", err)
	}
	// The copy on disk is written again only once much more has been read, so
	// it may stop short of the end; whoever starts from it reads on.
	if stored.Bytes == 0 || stored.Bytes > logSize(t, store.Path()) || len(stored.Held) == 0 {
		t.Fatalf("the summary reached byte %d holding %d line(s), want part of the %d-byte log", stored.Bytes, len(stored.Held), logSize(t, store.Path()))
	}
	marked := stored
	marked.Held = append([]heldSpend(nil), stored.Held...)
	last := len(marked.Held) - 1
	marked.Held[last].Line.AmountUSD = 100
	if err := replaceIndexFile(t.TempDir(), store.summaryPath(), "summary", marked, maxEncodedSpendSummaryBytes, false); err != nil {
		t.Fatalf("write the summary: %v", err)
	}
	forgetSummary(store)
	got, err := store.ReadSince(since)
	marks := 0
	for _, line := range got.Lines {
		if line.AmountUSD == 100 {
			marks++
		}
	}
	if err != nil || marks != 1 {
		t.Fatalf("ReadSince() = %+v, %v, want the marked line read from the summary", got, err)
	}
	if err := replaceIndexFile(t.TempDir(), store.summaryPath(), "summary", stored, maxEncodedSpendSummaryBytes, false); err != nil {
		t.Fatalf("write the summary: %v", err)
	}
	forgetSummary(store)

	// A kept reading for a named epic's cost starts from the summary, which
	// holds the old branch review call, and decodes only what is after it.
	kept := &KeptSpendLog{}
	if decoded, size := spendsAgree(t, store, kept), logSize(t, store.Path()); decoded != size-stored.Bytes {
		t.Fatalf("a kept reading started from the summary decoded %d bytes, want the %d after it", decoded, size-stored.Bytes)
	}
	appendLine(branchReviewSpend("judgment-1", 12), now)
	spendsAgree(t, store, kept)

	// Asking for lines from before the horizon is answered whole.
	sinceAgrees(t, store, now.AddDate(0, 0, -90))
	sinceAgrees(t, store, since)
}

// A summary is read on only while the log still begins with what it was made
// from: a log replaced by another is read from its start.
func TestASummaryOfAReplacedCostLogIsMadeAgain(t *testing.T) {
	store := newTestSpendStore(t, t.TempDir())
	recent, since := time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, 0, -7)
	for _, amount := range []float64{3, 5} {
		line := testSpend(SpendPhaseDevelopment, amount)
		line.At = recent
		if err := store.Append(line); err != nil {
			t.Fatalf("Append() error = %v", err)
		}
	}
	sinceAgrees(t, store, since)
	if err := os.Remove(store.Path()); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	for _, amount := range []float64{6, 9, 10} {
		line := testSpend(SpendPhaseRepair, amount)
		line.At = recent
		line.SessionID = "session-2"
		if err := store.Append(line); err != nil {
			t.Fatalf("Append() error = %v", err)
		}
	}
	sinceAgrees(t, store, since)
	forgetSummary(store)
	sinceAgrees(t, store, since)
}

// Readings of the summary in one process at once, as the dashboard makes them
// from separate goroutines, share nothing a reading changes while another uses
// it: narrowed readings and kept branch review readings run beside lines being
// appended, later estimates among them, and every answer read afterwards is
// what Read says. Run under the race check, a shared map or line shows here.
func TestReadingsOfTheSummaryAtOnceShareNothingTheyChange(t *testing.T) {
	store := newTestSpendStore(t, t.TempDir())
	now := time.Now()
	since := now.AddDate(0, 0, -7)
	appendLine := func(line Spend) {
		t.Helper()
		if err := store.Append(line); err != nil {
			t.Errorf("Append() error = %v", err)
		}
	}
	line := testSpend(SpendPhaseDevelopment, 1)
	line.At = now.AddDate(0, 0, -1)
	appendLine(line)
	review := branchReviewSpend("judgment-1", 2)
	review.At = now.AddDate(0, 0, -60)
	appendLine(review)

	done := make(chan struct{})
	var readers sync.WaitGroup
	for reader := range 4 {
		readers.Add(1)
		go func() {
			defer readers.Done()
			kept := &KeptSpendLog{}
			for {
				select {
				case <-done:
					return
				default:
				}
				if reader%2 == 0 {
					if _, err := store.ReadSince(since); err != nil {
						t.Errorf("ReadSince() error = %v", err)
					}
				} else if _, err := store.ReadBranchReviewsKept(kept); err != nil {
					t.Errorf("ReadBranchReviewsKept() error = %v", err)
				}
			}
		}()
	}
	for index := range 40 {
		call := testSpend(SpendPhaseReview, 0)
		if index%3 == 0 {
			call = branchReviewSpend("judgment-1", 0)
		}
		call.At = now.Add(-time.Duration(index) * time.Minute)
		call.Classification, call.Unknown = SpendUnknown, "the provider did not say"
		call.InvocationID = fmt.Sprintf("call-%024d", index)
		call.Cost = &pricing.Figure{Kind: pricing.KindEstimated, USD: float64(index), Entry: "opus", Schedule: "2026-11-01"}
		appendLine(call)
		later := call
		later.InvocationID = fmt.Sprintf("call-%024d", index+1000)
		later.Revises = call.InvocationID
		later.Replaces = "opus at rate data 2026-11-01"
		later.Cost = &pricing.Figure{Kind: pricing.KindEstimated, USD: float64(2 * index), Entry: "opus", Schedule: "2026-11-28"}
		appendLine(later)
	}
	close(done)
	readers.Wait()

	sinceAgrees(t, store, since)
	spendsAgree(t, store, &KeptSpendLog{})
}

// The summary is built from the whole log by one process at a time. A reading
// that finds none waits while another holds the build, then reads on from the
// summary that one wrote rather than building it again from the whole log.
func TestAReadingQueuedBehindABuildOfTheSummaryUsesWhatItWrote(t *testing.T) {
	store := newTestSpendStore(t, t.TempDir())
	recent, since := time.Now().AddDate(0, 0, -1), time.Now().AddDate(0, 0, -7)
	for _, amount := range []float64{3, 5} {
		line := testSpend(SpendPhaseDevelopment, amount)
		line.At = recent
		if err := store.Append(line); err != nil {
			t.Fatalf("Append() error = %v", err)
		}
	}
	sinceAgrees(t, store, since)
	built, err := os.ReadFile(store.summaryPath())
	if err != nil {
		t.Fatalf("the first reading wrote no summary: %v", err)
	}

	// Another process is building the summary: it holds the lock, and none is
	// written yet.
	unlock, err := store.lockSummaryBuild()
	if err != nil {
		t.Fatalf("lockSummaryBuild() error = %v", err)
	}
	if err := os.Remove(store.summaryPath()); err != nil {
		t.Fatal(err)
	}
	forgetSummary(store)
	answered := make(chan SpendLog, 1)
	go func() {
		got, err := store.ReadSince(since)
		if err != nil {
			t.Errorf("ReadSince() error = %v", err)
		}
		answered <- got
	}()
	select {
	case <-answered:
		t.Fatal("a reading that found no summary went ahead while another build held it")
	case <-time.After(200 * time.Millisecond):
	}
	// That process writes the summary and lets go.
	if err := os.WriteFile(store.summaryPath(), built, 0o600); err != nil {
		t.Fatal(err)
	}
	written, err := os.Stat(store.summaryPath())
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	got := <-answered
	if want := readFrom(t, store, since); !reflect.DeepEqual(got, want) {
		t.Fatalf("ReadSince() = %#v, want %#v", got, want)
	}
	after, err := os.Stat(store.summaryPath())
	if err != nil || !os.SameFile(written, after) {
		t.Fatalf("the queued reading built and wrote the summary again (%v)", err)
	}
}

// A reader waits for another process's build of a summary only so long, so a
// holder that hung without dying cannot hold every reader behind it.
func TestABuildLockHeldTooLongIsNotWaitedFor(t *testing.T) {
	path := filepath.Join(t.TempDir(), "summary.json")
	unlock, err := lockBuilding(path, "a summary")
	if err != nil {
		t.Fatalf("lockBuilding() error = %v", err)
	}
	defer unlock()
	saved := buildLockWait
	buildLockWait = 50 * time.Millisecond
	defer func() { buildLockWait = saved }()
	started := time.Now()
	if _, err := lockBuilding(path, "a summary"); err == nil {
		t.Fatal("a second lockBuilding() took the lock another holder still holds")
	}
	if waited := time.Since(started); waited > 5*time.Second {
		t.Fatalf("the second reader waited %s for a lock held too long", waited)
	}
}
