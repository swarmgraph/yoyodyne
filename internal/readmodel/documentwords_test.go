package readmodel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// wordsWorld is a partly built document's versions, newest first, and
// everything its passages' words are read from. A commit is a place in that
// list, so a lower one is later on main, and each was landed a day before the
// one after it.
type wordsWorld struct {
	checksWorld
	mark    doccoverage.Mark
	problem string
	results []doccheck.EvidenceResult
}

func (w *wordsWorld) read() (DocumentWords, error) {
	reading := lendingReading
	line := reading.Tree[0]
	line.Mark = &w.mark
	line.Labels = doccoverage.Labels("design", "partly built", false, false, "")
	reading.Tree, reading.MarksProblem = []TreeDocument{line}, w.problem
	records := w.records()
	records.Verification = w.verification()
	records.Verification.AtOrAfter = func(_ context.Context, given, commit string) (bool, error) {
		return commit == "head" || given != "head" && commit <= given, w.gitErr
	}
	records.Verification.Results = func() ([]doccheck.EvidenceResult, error) { return w.results, nil }
	return ReadDocumentWords(context.Background(), reading, "lending", w.landings, w.checksWorld.read, records)
}

// expect fails unless the document's one agreed passage has the word, resting
// on what says names.
func (w *wordsWorld) expect(t *testing.T, word, says string) {
	t.Helper()
	words, err := w.read()
	if err != nil {
		t.Fatal(err)
	}
	if len(words.Passages) != 1 || words.Passages[0].Word != word || !strings.Contains(words.Passages[0].Says, says) || words.Counts != "1 "+strings.ToLower(word) || words.Problem != "" {
		t.Fatalf("words = %+v, want %s resting on %q", words, word, says)
	}
}

func dayOf(commit int) time.Time { return changesDay.AddDate(0, 0, -commit) }

func (w *wordsWorld) lands(commit string, days int) {
	w.merges = append([]doccoverage.Merge{{Commit: doccoverage.Commit{ID: commit, At: dayOf(days)}, Subject: "ex: ex-1 Lend a ladder"}}, w.merges...)
}

func (w *wordsWorld) reads(commit string, days int, word string) {
	w.mark.Read = &doccoverage.MarkReading{Commit: commit, At: dayOf(days), Built: "partly built", Passages: map[string]string{"p1.1": word}}
}

// written is a document whose passage was written at the oldest of six versions
// and never changed, with ex-1 serving it.
func written(evidence string) *wordsWorld {
	w := &wordsWorld{}
	for revision := 6; revision > 0; revision-- {
		w.versions = append(w.versions, agreedAt(revision, 1, "one week", "", evidence))
	}
	w.items = []beads.WorkItem{workItem("ex-1", "Lend a ladder", "closed", serving("p1.1", 1))}
	return w
}

func TestAPassageWhoseWorkLandedStopsReadingBuiltOnceItsDocumentIsFoundUntrue(t *testing.T) {
	t.Parallel()
	w := written("")
	w.lands("4", 4)
	w.expect(t, "Built", "work that landed: “Lend a ladder”")
	w.mark.LastUntrue = &doccoverage.FoundAt{Commit: "3", At: dayOf(3)}
	w.expect(t, "Not known yet", "A check found this document untrue")
	w.reads("2", 2, "proposed")
	w.expect(t, "Planned", "the code as it was read on")
}

func TestAJudgedPassageReadsPlannedOnceAReadingFindsItsWorkGone(t *testing.T) {
	t.Parallel()
	w := written(evidenceLines("judgment:the shelf is easy to find"))
	w.results = []doccheck.EvidenceResult{{DocumentID: "lending", Passage: "p1.1", Entry: "evidence 1", Revision: 3, Commit: "3", At: dayOf(3), Held: true,
		Of: artifact.EvidenceEntry{Kind: artifact.EvidenceJudgment, Names: "the shelf is easy to find"}}}
	w.expect(t, "Built", "a judgment that it holds, “evidence 1”")
	w.reads("2", 2, "proposed")
	w.expect(t, "Planned", "the code as it was read on")
	if verified, err := ReadPassageVerification(context.Background(), lendingReading, "lending", "p1.1", w.landings, w.checksWorld.read, func() VerificationRecords {
		records := w.verification()
		records.Results = func() ([]doccheck.EvidenceResult, error) { return w.results, nil }
		return records
	}()); err != nil || verified.Standing.State != PassageVerified {
		t.Fatalf("whether it is verified changed: %+v, %v", verified.Standing, err)
	}
	// A judgment given after the reading, but of a commit before the one read,
	// is of what was there before.
	w.results[0].At = dayOf(1)
	w.expect(t, "Planned", "the code as it was read on")
}

func TestACheckThatPassesAfterTheReadingBringsBuiltBack(t *testing.T) {
	t.Parallel()
	w := written(evidenceLines("check:race"))
	w.main.Runs = []runstate.MainCheckRun{checkRun("", "4", 4, endedCheck("race", checkPassed))}
	w.reads("3", 3, "proposed")
	w.expect(t, "Planned", "the code as it was read on")
	w.main.Runs = append(w.main.Runs, checkRun("", "2", 2, endedCheck("race", checkPassed)))
	w.expect(t, "Built", "a check that passed, “evidence 1”")
	w.main.Runs = append(w.main.Runs, checkRun("", "1", 1, endedCheck("race", checkFailed)))
	w.expect(t, "Planned", "the code as it was read on")
}

func TestAPassageChangedInMoreThanWordingStopsReadingBuilt(t *testing.T) {
	t.Parallel()
	changed := func(outcome string) *wordsWorld {
		w := written("")
		w.lands("2", 2)
		w.versions[1] = agreedAt(5, 5, "two weeks", outcome, "")
		w.versions[0] = agreedAt(6, 5, "two weeks", "", "")
		return w
	}
	changed(outcomeLine("wording-only", "")).expect(t, "Built", "work that landed")
	w := changed(outcomeLine("new-work", "ex-2"))
	w.expect(t, "Not known yet", "Nothing recorded since this passage last changed")
	w.items = append(w.items, workItem("ex-2", "Lend for longer", "open", ""))
	w.lands("0", 0)
	w.expect(t, "Partly built", "Not finished yet: “Lend for longer”.")
	w.items[1].Notes = "No longer serves passage: lending p1.1"
	w.expect(t, "Built", "work that landed: “Lend a ladder”")
}

func TestTheOwnersStatementCountsUntilSomethingNewerIsRecorded(t *testing.T) {
	t.Parallel()
	w := written("")
	w.expect(t, "Not known yet", "Nothing recorded")
	w.mark.Stated = &doccoverage.Statement{Built: "built", Commit: "4", At: dayOf(4)}
	w.expect(t, "Built", "what the document's owner said of the whole document")
	w.mark.Stated.Built = "partly built"
	w.expect(t, "Not known yet", "Nothing recorded")
	w.mark.Stated.Built = "proposed"
	w.expect(t, "Planned", "what the document's owner said")
	w.mark.Stated.LandedSince = true
	w.expect(t, "Not known yet", "Nothing recorded")
	w.mark.Stated = &doccoverage.Statement{Built: "built", Commit: "4", At: dayOf(4)}
	w.mark.LastUntrue = &doccoverage.FoundAt{Commit: "4", At: dayOf(3)}
	w.expect(t, "Not known yet", "A check found this document untrue")
	w.mark.Read = &doccoverage.MarkReading{Commit: "3", At: dayOf(3), Reason: "could not tell"}
	w.expect(t, "Not known yet", "did not say how much")
}

// A document whose header records no identities is read by its passages' places,
// which a later change to another passage moves.
func TestAReadingNamesAPassageWithNoIdentityByWhereItStoodThen(t *testing.T) {
	t.Parallel()
	w := &wordsWorld{}
	w.versions = []string{
		lendingAt(2, "", "## Goals\n\n- A saw is lent.\n- A tool is lent.\n"),
		lendingAt(1, "", "## Goals\n\n- A tool is lent.\n"),
	}
	w.mark.Read = &doccoverage.MarkReading{Commit: "1", At: dayOf(1), Passages: map[string]string{"goals/1": "built"}}
	words, err := w.read()
	if err != nil || words.Counts != "1 built, 1 not known yet" || words.Passages[0].Word != "Not known yet" || words.Passages[1].Word != "Built" {
		t.Fatalf("words = %+v, %v", words, err)
	}
}

func TestWordsSayWhatCouldNotBeReadAndAreOnlyForADocumentPartlyBuilt(t *testing.T) {
	t.Parallel()
	w := written("")
	w.itemsErr = errors.New("the tracker is locked")
	w.reads("2", 2, "built")
	if words, err := w.read(); err != nil || words.Counts != "1 built" || !strings.Contains(words.Problem, "the tracker is locked") {
		t.Fatalf("words = %+v, %v", words, err)
	}
	w.itemsErr, w.problem = nil, "what landed could not be read"
	if words, err := w.read(); err != nil || !strings.Contains(words.Problem, "what landed could not be read") {
		t.Fatalf("words = %+v, %v", words, err)
	}
	w.gitErr = errors.New("git refused")
	if _, err := w.read(); err == nil {
		t.Fatal("words were given with the history of main unread")
	}
	if words, err := ReadDocumentWords(context.Background(), lendingReading, "lending", w.landings, w.checksWorld.read, w.records()); err != nil || len(words.Passages) != 0 || words.Counts != "" {
		t.Fatalf("a document not partly built has words: %+v, %v", words, err)
	}
	if _, err := ReadDocumentWords(context.Background(), lendingReading, "nobody", w.landings, w.checksWorld.read, w.records()); !errors.Is(err, ErrNoSuchDocument) {
		t.Fatalf("err = %v", err)
	}
}
