package readmodel

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// outcomesOf reads what became of the edits to p1.1 in a document whose
// versions are given newest first; an empty one cannot be read.
func outcomesOf(t *testing.T, passage string, versions ...string) (PassageOutcomes, error) {
	t.Helper()
	reading := DesignDocuments{Commit: "head", Tree: []TreeDocument{{ID: "lending", Kind: "goals", Title: "Lending goals", Path: "docs/lending.md"}}}
	return ReadPassageOutcomes(context.Background(), reading, "lending", passage,
		func(_ context.Context, _, _ string, limit int) ([]doccoverage.Commit, error) {
			commits := []doccoverage.Commit{}
			for i := range versions[:min(limit, len(versions))] {
				commits = append(commits, doccoverage.Commit{ID: fmt.Sprint(i), At: changesDay.AddDate(0, 0, -i)})
			}
			return commits, nil
		},
		func(_ context.Context, commit, _ string) ([]byte, error) {
			var i int
			if commit != "head" {
				_, _ = fmt.Sscan(commit, &i)
			}
			if versions[i] == "" {
				return nil, errors.New("not held")
			}
			return []byte(versions[i]), nil
		},
		func(context.Context) (*WorkItemTitles, error) {
			return NewWorkItemTitles([]beads.WorkItem{{ID: "yoyodyne-lend1", Title: "Lend a ladder"}}), nil
		})
}

// agreedAt is the lending document at a revision with one agreed goal, last
// changed in the revision given, the changed line's outcomes, and header
// fields of its own.
func agreedAt(revision, changed int, words, outcomes, fields string) string {
	passages := fmt.Sprintf("    - id: p1.1\n      at: goals/1\n      words: A tool\n      changed: %d\n", changed)
	text := lendingAt(revision, passages, "Intro.\n\n## Goals\n\n- A tool is lent for "+words+".\n")
	text = strings.Replace(text, fmt.Sprintf("    reason: why %d\n", revision), fmt.Sprintf("    reason: why %d\n%s", revision, outcomes), 1)
	return strings.Replace(text, "---\n# Lending", fields+"---\n# Lending", 1)
}

func outcomeLine(outcome, names string) string {
	line := "    outcomes:\n        - passage: p1.1\n          outcome: " + outcome + "\n"
	if names != "" {
		line += "          names: " + names + "\n"
	}
	return line
}

// Each edit to the passage is listed with what the document's history records
// of it: one still open with the role that moves it, one settled later with
// the revision that settled it, evidence as the role wrote it, one with
// nothing recorded, and one made before outcomes were kept, which is not open.
func TestAPassagesOutcomesAreReadFromItsDocumentsHistory(t *testing.T) {
	t.Parallel()

	const open = "open_edits:\n    - revision: 6\n      passage: p1.1\n      next: architect\n      opened: 2026-08-23T12:00:00Z\n"
	const settled = "settled:\n    - revision: 4\n      passage: p1.1\n      outcome: new-work\n      names: yoyodyne-lend1\n"
	const openFour = "open_edits:\n    - revision: 4\n      passage: p1.1\n      next: developer\n      opened: 2026-08-21T12:00:00Z\n"
	outcomes, err := outcomesOf(t, "p1.1",
		agreedAt(6, 6, "six weeks", outcomeLine("open", ""), settled+open),
		agreedAt(5, 5, "five weeks", "", settled),
		agreedAt(4, 4, "four weeks", outcomeLine("open", ""), openFour),
		agreedAt(3, 3, "three weeks", outcomeLine("already-true", "make test passes"), ""),
		agreedAt(2, 2, "two weeks", "", ""),
		agreedAt(1, 1, "one week", "", ""))
	if err != nil {
		t.Fatal(err)
	}
	said := []string{}
	for _, edit := range outcomes.Edits {
		line := fmt.Sprintf("%d %s %s %s", edit.Revision, edit.State, edit.Outcome, edit.Names)
		if edit.SettledIn != nil {
			line += fmt.Sprintf(" settled in %d", *edit.SettledIn)
		}
		if edit.Moves != "" {
			line += " " + edit.Moves + " since " + edit.Opened.Format(time.RFC3339)
		}
		said = append(said, line)
	}
	want := []string{
		"6 recorded open  architect since 2026-08-23T12:00:00Z",
		"5 not-recorded  ",
		"4 recorded new-work yoyodyne-lend1 settled in 5",
		"3 recorded already-true make test passes",
		"2 before-outcomes  ",
	}
	if strings.Join(said, "\n") != strings.Join(want, "\n") {
		t.Fatalf("edits:\n%s\nwant:\n%s", strings.Join(said, "\n"), strings.Join(want, "\n"))
	}
	if first := outcomes.Edits[3]; first.Before != "A tool is lent for two weeks." || first.After != "A tool is lent for three weeks." || first.Why != "why 3" || first.By != "Lead Product Manager" {
		t.Errorf("the edit in revision 3 = %+v", first)
	}
	if outcomes.NotRead != 0 || len(outcomes.Unread) != 0 || !outcomes.Agreed {
		t.Errorf("outcomes = %+v", outcomes)
	}
}

// Only the newest MaxOutcomeCommits are read, the ones not read are counted,
// and the oldest one read is not taken for an edit.
func TestOutcomesSayHowManyCommitsWereNotRead(t *testing.T) {
	t.Parallel()

	versions := []string{agreedAt(200, 200, "good", outcomeLine("wording-only", ""), "")}
	for len(versions) < MaxOutcomeCommits+7 {
		versions = append(versions, agreedAt(199, 199, "a while", "", ""))
	}
	versions[3] = ""
	outcomes, err := outcomesOf(t, "goals/1", versions...)
	if err != nil {
		t.Fatal(err)
	}
	if outcomes.NotRead != 7 || len(outcomes.Edits) != 1 || outcomes.Edits[0].Outcome != "wording-only" {
		t.Fatalf("outcomes = %+v", outcomes)
	}
	if len(outcomes.Unread) != 1 || !strings.Contains(outcomes.Unread[0], "not held") {
		t.Fatalf("unread = %q", outcomes.Unread)
	}
}

func TestOutcomesAreReadOnlyForAnAgreedPassageTheDocumentHolds(t *testing.T) {
	t.Parallel()

	plain := lendingAt(1, "", "Intro.\n\n## Goals\n\n- A tool is lent.\n")
	if outcomes, err := outcomesOf(t, "lending-goals/1", plain); err != nil || outcomes.Agreed || len(outcomes.Edits) != 0 {
		t.Fatalf("outcomes = %+v, %v", outcomes, err)
	}
	if _, err := outcomesOf(t, "p9.9", plain); !errors.Is(err, ErrNoSuchPassage) {
		t.Fatalf("err = %v", err)
	}
	if _, err := ReadPassageOutcomes(context.Background(), DesignDocuments{}, "nobody", "p1.1", nil, nil, nil); !errors.Is(err, ErrNoSuchDocument) {
		t.Fatalf("err = %v", err)
	}
}

// Every edit a header records as open is on the document's line in the tree,
// with the role that moves it next in words.
func TestTheTreeReadsADocumentsOpenEditsFromItsHeader(t *testing.T) {
	t.Parallel()

	const open = "open_edits:\n    - revision: 6\n      passage: p1.1\n      next: product-manager\n      opened: 2026-08-23T12:00:00Z\n"
	edits := openEditsIn([]byte(agreedAt(6, 6, "six weeks", outcomeLine("open", ""), open)))
	if len(edits) != 1 || edits[0].Moves != "Lead Product Manager" || edits[0].Revision != 6 {
		t.Fatalf("open edits = %+v", edits)
	}
	reading := DesignDocuments{Tree: []TreeDocument{{ID: "lending", OpenEdits: edits}}}
	if _, found := reading.OpenEditOf("lending", "p1.1", 6); !found {
		t.Error("the open edit was not found")
	}
	if _, found := reading.OpenEditOf("lending", "p1.1", 5); found {
		t.Error("an edit no longer open was found")
	}
}

// Each edit says what its role said it affects, in words. One made before the
// field existed says so, and is neither a question nor open; one in wording
// alone needed no account.
func TestEarlierAccountsAreReadFromTheDocumentsHistory(t *testing.T) {
	t.Parallel()

	const account = "    impact:\n        passages:\n            - passage: p1.1\n              answers:\n                - document: lending\n                  passage: goals/1\n                  reason: goals-admit\n                  why: It is longer.\n                - item: yoyodyne-lend1\n                  why: It holds.\n                - document: gone\n                  passage: p1.1\n                  why: It held.\n" +
		"        follows:\n            - Fewer reminders.\n        question:\n            asks: May it be four weeks?\n            reason: goals-admit\n            unblocks: the reminders\n"
	outcomes, err := outcomesOf(t, "p1.1",
		agreedAt(4, 4, "four weeks", outcomeLine("already-true", "it is")+account, ""),
		agreedAt(3, 3, "three weeks", outcomeLine("wording-only", ""), ""),
		agreedAt(2, 2, "two weeks", outcomeLine("already-true", "it is"), ""),
		agreedAt(1, 1, "one week", "", ""))
	if err != nil {
		t.Fatal(err)
	}
	states := []string{}
	for _, edit := range outcomes.Edits {
		states = append(states, edit.ImpactState)
	}
	if fmt.Sprint(states) != "[given wording-only before-impact]" || outcomes.Edits[2].Impact != nil {
		t.Fatalf("states = %v, %+v", states, outcomes.Edits)
	}
	given := outcomes.Edits[0].Impact
	want := []ImpactAnswerLine{
		{Name: "Lending goals (goals), under “Goals”: “A tool is lent for four weeks.”", Address: "#goals/1", Because: "it would change what a goal admits or refuses", Why: "It is longer."},
		{Name: "Lend a ladder", Item: "yoyodyne-lend1", Why: "It holds."},
		{Name: "A passage of a document that is no longer in the tree", Why: "It held."},
	}
	if given == nil || !slices.Equal(given.Answers, want) || given.Question == nil || given.Question.Because != "it would change what a goal admits or refuses" || given.Follows[0] != "Fewer reminders." {
		t.Fatalf("the account reads %+v", given)
	}
}
