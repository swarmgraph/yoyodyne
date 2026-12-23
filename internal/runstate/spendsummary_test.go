package runstate

import (
	"os"
	"reflect"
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
