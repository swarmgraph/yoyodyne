package readmodel

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

func (w *deliveryWorld) changes(t *testing.T) ChangeOutcomes {
	t.Helper()
	outcomes, err := ReadChangeOutcomes(context.Background(), lendingReading, "lending", w.landings, w.read, w.records())
	if err != nil {
		t.Fatal(err)
	}
	return outcomes
}

// became is each changed passage of a reading, by the change that landed it.
func became(outcomes ChangeOutcomes) string {
	var said []string
	for landing, passages := range outcomes.Landings {
		for _, passage := range passages {
			line := landing + " |"
			switch {
			case passage.Unread != "":
				line += " unread: " + passage.Unread
			case !passage.Agreed:
				line += " not agreed"
			default:
				line += fmt.Sprintf(" %d %s %s %s", passage.Edit.Revision, passage.Edit.State, passage.Edit.Outcome, passage.Edit.Names)
			}
			if item := passage.Item; item != nil {
				line += fmt.Sprintf(" | %s, %s, landed %d", item.Title, item.State, len(item.Landed))
			}
			said = append(said, line)
		}
	}
	slices.Sort(said)
	return strings.Join(said, "\n")
}

// goalsAt is the lending document with the passages entries, the edit outcomes
// of its latest revision, and its goals.
func goalsAt(revision int, passages, outcomes, fields, text string) string {
	written := lendingAt(revision, passages, text)
	written = strings.Replace(written, fmt.Sprintf("    reason: why %d\n", revision), fmt.Sprintf("    reason: why %d\n%s", revision, outcomes), 1)
	return strings.Replace(written, "---\n# Lending", fields+"---\n# Lending", 1)
}

// Every outcome is said beside the change that made the edit, as the outcome
// panel says it, and one that names work carries the item and what landed.
func TestEachChangeSaysWhatBecameOfItsEdits(t *testing.T) {
	t.Parallel()

	const settled = "settled:\n    - revision: 6\n      passage: p1.1\n      outcome: new-work\n      names: ex-new\n"
	world := &deliveryWorld{
		versions: []string{
			agreedAt(9, 9, "nine weeks", outcomeLine("open", ""), settled+"open_edits:\n    - revision: 9\n      passage: p1.1\n      next: architect\n      opened: 2026-08-26T12:00:00Z\n"),
			agreedAt(8, 8, "eight weeks", outcomeLine("declined", "too long"), settled),
			agreedAt(7, 7, "seven weeks", outcomeLine("wording-only", ""), settled),
			agreedAt(6, 6, "six weeks", outcomeLine("open", ""), "open_edits:\n    - revision: 6\n      passage: p1.1\n      next: developer\n      opened: 2026-08-23T12:00:00Z\n"),
			agreedAt(5, 5, "five weeks", outcomeLine("existing-work", "ex-gone"), ""),
			agreedAt(4, 4, "four weeks", "", ""),
			agreedAt(3, 3, "three weeks", outcomeLine("already-true", "make test passes"), ""),
			agreedAt(2, 2, "two weeks", outcomeLine("replaced", "3"), ""),
			agreedAt(1, 1, "one week", "", ""),
			agreedAt(0, 0, "a day", "", ""),
		},
		items:  []beads.WorkItem{workItem("ex-new", "Lend a ladder", "closed", "")},
		merges: []doccoverage.Merge{{Commit: doccoverage.Commit{ID: "bbbb"}, Subject: "ex: ex-new Lend a ladder"}},
		older:  4,
	}
	outcomes := world.changes(t)
	want := "0 | 9 recorded open \n" +
		"1 | 8 recorded declined too long\n" +
		"2 | 7 recorded wording-only \n" +
		"3 | 6 recorded new-work ex-new | Lend a ladder, Closed, landed 1\n" +
		"4 | 5 recorded existing-work ex-gone | A work item the tracker does not hold, State not known, landed 0\n" +
		"5 | 4 not-recorded  \n" +
		"6 | 3 recorded already-true make test passes\n" +
		"7 | 2 recorded replaced 3\n" +
		"8 | 1 before-outcomes  "
	if got := became(outcomes); got != want {
		t.Fatalf("outcomes:\n%s\nwant:\n%s", got, want)
	}
	if open := outcomes.Landings["0"][0].Edit; open.Moves != "architect" || open.After != "" {
		t.Errorf("the open edit = %+v", open)
	}
	if outcomes.MergesNotRead != 4 || outcomes.ItemsUnread != "" || outcomes.LandingsUnread != "" {
		t.Errorf("outcomes = %+v", outcomes)
	}
}

// A passage taken out keeps what became of its edits, an outcome recorded for
// its removal included, and one that is not agreed says so.
func TestAChangeToAPassageNoLongerThereOrNotAgreedIsToldApart(t *testing.T) {
	t.Parallel()

	const tool = "    - id: p1.1\n      at: goals/1\n      words: A tool\n      changed: %d\n"
	const fee = "    - id: p1.2\n      at: goals/2\n      words: A fee\n      changed: %d\n"
	forFee := func(outcome, names string) string {
		return strings.Replace(outcomeLine(outcome, names), "p1.1", "p1.2", 1)
	}
	world := &deliveryWorld{
		versions: []string{
			goalsAt(3, fmt.Sprintf(tool, 1), forFee("replaced", "p1.1"), "", "Another opening.\n\n## Goals\n\n- A tool is lent.\n"),
			goalsAt(2, fmt.Sprintf(tool, 1)+fmt.Sprintf(fee, 2), forFee("existing-work", "ex-1"), "", "Intro.\n\n## Goals\n\n- A tool is lent.\n- A fee is paid each month by everyone.\n"),
			goalsAt(1, fmt.Sprintf(tool, 1)+fmt.Sprintf(fee, 1), "", "", "Intro.\n\n## Goals\n\n- A tool is lent.\n- A fee is paid each year by everyone.\n"),
		},
		items: []beads.WorkItem{workItem("ex-1", "Collect the fee", "open", "")},
	}
	want := "0 | 3 recorded replaced p1.1\n0 | not agreed\n0 | not agreed\n1 | 2 recorded existing-work ex-1 | Collect the fee, Not finished, landed 0"
	if got := became(world.changes(t)); got != want {
		t.Fatalf("outcomes:\n%s\nwant:\n%s", got, want)
	}
}

// What could not be read is said of what it bears on, and the rest still
// answers.
func TestChangeOutcomesNameTheRecordThatCouldNotBeRead(t *testing.T) {
	t.Parallel()

	versions := []string{agreedAt(3, 3, "three weeks", outcomeLine("new-work", "ex-1"), ""), agreedAt(2, 2, "two weeks", "", ""), agreedAt(1, 1, "one week", "", "")}
	world := &deliveryWorld{versions: versions, itemsErr: errors.New("the tracker did not answer"), mergeErr: errors.New("git did not answer")}
	outcomes := world.changes(t)
	want := "0 | 3 recorded new-work ex-1 | A work item whose title could not be read, State could not be read, landed 0\n1 | 2 before-outcomes  "
	if got := became(outcomes); got != want {
		t.Fatalf("outcomes:\n%s\nwant:\n%s", got, want)
	}
	if outcomes.ItemsUnread != "the work items: the tracker did not answer" || outcomes.LandingsUnread != "the merge commits on the main branch: git did not answer" {
		t.Errorf("unread = %q and %q", outcomes.ItemsUnread, outcomes.LandingsUnread)
	}

	// With one version unread, an edit with nothing recorded may have an outcome
	// there, so nothing is claimed of it.
	world = &deliveryWorld{versions: append(slices.Clone(versions), "")}
	if got := became(world.changes(t)); !strings.Contains(got, "0 | 3 recorded new-work ex-1") || !strings.Contains(got, "1 | unread: the document as the change at 3 left it: not held") {
		t.Errorf("outcomes:\n%s", got)
	}
	if _, err := ReadChangeOutcomes(context.Background(), lendingReading, "nobody", world.landings, world.read, world.records()); !errors.Is(err, ErrNoSuchDocument) {
		t.Errorf("err = %v", err)
	}
}

// The work items and what landed are not read where no outcome names work.
func TestChangeOutcomesReadNoWorkWhereNoneIsNamed(t *testing.T) {
	t.Parallel()

	world := &deliveryWorld{versions: []string{agreedAt(2, 2, "two weeks", outcomeLine("wording-only", ""), ""), agreedAt(1, 1, "one week", "", "")}, itemsErr: errors.New("asked")}
	if outcomes := world.changes(t); outcomes.ItemsUnread != "" || world.asked != 0 || became(outcomes) != "0 | 2 recorded wording-only " {
		t.Fatalf("outcomes = %+v", outcomes)
	}
}
