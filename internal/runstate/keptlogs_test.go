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

// spendsAgree fails where a kept reading of the cost log says anything Read
// would not, and returns how many bytes the kept reading decoded.
func spendsAgree(t *testing.T, store *SpendStore, kept *KeptSpendLog) int64 {
	t.Helper()
	before := kept.DecodedBytes()
	read, err := store.ReadKept(kept)
	if err != nil {
		t.Fatalf("ReadKept() error = %v", err)
	}
	fresh, err := store.Read()
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	if !reflect.DeepEqual(read, fresh) {
		t.Fatalf("ReadKept() = %#v\nwant what Read says, %#v", read, fresh)
	}
	return kept.DecodedBytes() - before
}

// A kept reading of the cost log reads what Read does — a resumed session's
// running totals corrected, a later estimate folded onto its call, a line not
// yet ended read without being kept — and decodes only what was appended.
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
	// second of which Read prices at what the total rose by.
	first := testSpend(SpendPhaseDevelopment, 4)
	appendLine(first)
	if decoded := spendsAgree(t, store, kept); decoded == 0 {
		t.Fatal("the first reading decoded nothing")
	}
	if decoded := spendsAgree(t, store, kept); decoded != 0 {
		t.Fatalf("a reading over nothing appended decoded %d bytes, want none", decoded)
	}
	second := testSpend(SpendPhaseRepair, 7)
	appendLine(second)
	spendsAgree(t, store, kept)

	estimated := testSpend(SpendPhaseReview, 0)
	estimated.Classification, estimated.Unknown = SpendUnknown, "the provider did not say"
	estimated.SessionID = "session-2"
	estimated.InvocationID = "call-000000000000000000000001"
	estimated.Cost = &pricing.Figure{Kind: pricing.KindEstimated, USD: 3, Entry: "opus", Schedule: "2026-11-01"}
	appendLine(estimated)
	revision := estimated
	revision.InvocationID = "call-000000000000000000000002"
	revision.Revises = estimated.InvocationID
	revision.Replaces = "opus at rate data 2026-11-01"
	revision.Cost = &pricing.Figure{Kind: pricing.KindEstimated, USD: 6, Entry: "opus", Schedule: "2026-11-28"}
	appendLine(revision)
	spendsAgree(t, store, kept)

	// A third call of the first session, cut short and then written whole: the
	// reading that finds it cut short corrects nothing it keeps.
	appendRaw(t, store.Path(), `{"schema_version":`)
	for range 2 {
		spendsAgree(t, store, kept)
	}
	appendRaw(t, store.Path(), "\n")
	appendLine(testSpend(SpendPhaseRepair, 9))
	spendsAgree(t, store, kept)
	if decoded := spendsAgree(t, store, kept); decoded != 0 {
		t.Fatalf("a reading over nothing appended decoded %d bytes, want none", decoded)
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
