package readmodel

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A command that runs once takes the ended runs from the saved copy a previous
// one left (runstate/savedrunrecords.go): it decodes only the run still in
// progress and the records whose files changed since, and every build says
// what a build that kept nothing says. A command that decoded nothing new
// writes nothing.
func TestACommandThatRunsOnceDecodesOnlyWhatChangedSinceTheSavedCopy(t *testing.T) {
	t.Parallel()
	b := newKeptBench(t, 6)
	first := &KeptReadings{}
	if taken, err := first.TakeUpSavedRuns(b.store); taken != 0 || err == nil {
		t.Fatalf("TakeUpSavedRuns() with no copy = %d, %v; want nothing taken and the reason", taken, err)
	}
	if records, _ := b.read(first); records < len(b.runs) {
		t.Fatalf("the first command decoded %d run records, want all %d", records, len(b.runs))
	}
	if wrote, err := first.SaveRuns(b.store); !wrote || err != nil {
		t.Fatalf("SaveRuns() = %v, %v; want the copy written", wrote, err)
	}

	next := &KeptReadings{}
	if taken, err := next.TakeUpSavedRuns(b.store); taken != len(b.runs)-1 || err != nil {
		t.Fatalf("TakeUpSavedRuns() = %d, %v; want the %d ended runs", taken, err, len(b.runs)-1)
	}
	if records, _ := b.read(next); records != 1 {
		t.Fatalf("a command after the copy was saved decoded %d run records, want the one in progress alone", records)
	}
	if wrote, err := next.SaveRuns(b.store); wrote || err != nil {
		t.Fatalf("SaveRuns() after decoding no ended run = %v, %v; want nothing written", wrote, err)
	}

	changed := b.runs[2]
	changed.UpdatedAt = changed.UpdatedAt.Add(time.Minute)
	changed.Blocker = "the record changed after the copy was saved"
	if err := b.store.Save(changed); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	after := &KeptReadings{}
	if _, err := after.TakeUpSavedRuns(b.store); err != nil {
		t.Fatalf("TakeUpSavedRuns() error = %v", err)
	}
	if records, _ := b.read(after); records != 2 {
		t.Fatalf("a command after one ended record changed decoded %d run records, want it and the one in progress", records)
	}
	if wrote, err := after.SaveRuns(b.store); !wrote || err != nil {
		t.Fatalf("SaveRuns() after an ended record changed = %v, %v; want the copy brought up to date", wrote, err)
	}
	last := &KeptReadings{}
	_, _ = last.TakeUpSavedRuns(b.store)
	if records, _ := b.read(last); records != 1 {
		t.Fatalf("a command after the copy was brought up to date decoded %d run records, want the one in progress alone", records)
	}
}

// A saved copy that is cut short, in another format, written by another build
// or for another product is never trusted: nothing is taken from it, the
// answer is what a build that kept nothing says, and the next save replaces it.
func TestASavedCopyThisBuildCannotUseIsReplacedAndChangesNoAnswer(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(string) string{
		"cut short":       func(copy string) string { return copy[:len(copy)/2] },
		"another format":  func(copy string) string { return strings.Replace(copy, `"version":1`, `"version":2`, 1) },
		"another build":   func(copy string) string { return strings.Replace(copy, `"build":"`, `"build":"another-`, 1) },
		"another product": func(copy string) string { return strings.Replace(copy, `"product":"yoyodyne"`, `"product":"other"`, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			b := newKeptBench(t, 4)
			first := &KeptReadings{}
			b.read(first)
			if _, err := first.SaveRuns(b.store); err != nil {
				t.Fatalf("SaveRuns() error = %v", err)
			}
			path := b.store.SavedRunRecordsPath()
			saved, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			spoiled := spoil(string(saved))
			if spoiled == string(saved) {
				t.Fatal("the copy was not spoiled")
			}
			if err := os.WriteFile(path, []byte(spoiled), 0o600); err != nil {
				t.Fatal(err)
			}
			next := &KeptReadings{}
			if taken, err := next.TakeUpSavedRuns(b.store); taken != 0 || err == nil {
				t.Fatalf("TakeUpSavedRuns() of a copy %s = %d, %v; want nothing taken and the reason", name, taken, err)
			}
			if records, _ := b.read(next); records < len(b.runs) {
				t.Fatalf("a command over a copy %s decoded %d run records, want every one", name, records)
			}
			if wrote, err := next.SaveRuns(b.store); !wrote || err != nil {
				t.Fatalf("SaveRuns() over a copy %s = %v, %v; want it replaced", name, wrote, err)
			}
			again := &KeptReadings{}
			if taken, err := again.TakeUpSavedRuns(b.store); taken != len(b.runs)-1 || err != nil {
				t.Fatalf("TakeUpSavedRuns() of the replaced copy = %d, %v; want the %d ended runs", taken, err, len(b.runs)-1)
			}
		})
	}
}

// A named epic's cost read by a command that takes up the saved copy prices
// none of its ended runs again while none of the files each price was read
// from has changed, and says the cost read afresh.
func TestAnEpicsCostTakenFromTheSavedCopyIsTheCostReadAfresh(t *testing.T) {
	t.Parallel()
	b := costed(t, 1.25, 2.5)
	store, err := runstate.NewStore(b.root, "yoyodyne")
	b.must(err)
	build := func(kept *KeptReadings) int {
		t.Helper()
		want := b.readCosted()
		runs := kept.RunsPriced()
		epics := ReadStanding(context.Background(), kept.Over(b.sources)).Epics
		if epics == nil || len(epics.Open) != 1 {
			t.Fatalf("open epics: %+v", epics)
		}
		got, _ := json.Marshal(epics.Open[0].EpicStanding)
		fresh, _ := json.Marshal(want)
		if string(got) != string(fresh) {
			t.Fatalf("the epic read through the saved copy is\n%s\nwant\n%s", got, fresh)
		}
		return kept.RunsPriced() - runs
	}
	first := &KeptReadings{}
	if priced := build(first); priced != 2 {
		t.Fatalf("the first command priced %d runs, want both", priced)
	}
	if _, err := first.SaveRuns(store); err != nil {
		t.Fatalf("SaveRuns() error = %v", err)
	}
	next := &KeptReadings{}
	if _, err := next.TakeUpSavedRuns(store); err != nil {
		t.Fatalf("TakeUpSavedRuns() error = %v", err)
	}
	if priced := build(next); priced != 0 {
		t.Fatalf("a command after the copy was saved priced %d runs, want none", priced)
	}
}
