package readmodel

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

var changesDay = time.Date(2026, 8, 17, 12, 0, 0, 0, time.UTC)

// lendingAt is a goals document at a revision, written that many days on, with
// the header's passages lines and its text below the title.
func lendingAt(revision int, passages, text string) string {
	if passages != "" {
		passages = "passages:\n" + passages
	}
	return fmt.Sprintf("---\nid: lending\nkind: goals\ntitle: Lending goals\nsupports:\n    - brief\n%sstatus: active\nrevision: %d\nchanged:\n    action: amended\n    by: product-manager\n    at: %s\n    reason: why %d\n---\n# Lending goals\n\n%s",
		passages, revision, changesDay.AddDate(0, 0, revision).Format(time.RFC3339), revision, text)
}

// changesOf reads what changed in a document whose versions are given newest
// first; an empty one cannot be read.
func changesOf(t *testing.T, versions ...string) DocumentChanges {
	t.Helper()
	reading := DesignDocuments{Commit: "head", Tree: []TreeDocument{{ID: "lending", Kind: "goals", Title: "Lending goals", Path: "docs/lending.md"}}}
	changes, err := ReadDocumentChanges(context.Background(), reading, "lending",
		func(_ context.Context, commit, path string, limit int) ([]doccoverage.Commit, error) {
			if commit != "head" || path != "docs/lending.md" {
				t.Errorf("the history of %s up to %s was asked for", path, commit)
			}
			commits := []doccoverage.Commit{}
			for i := range versions[:min(limit, len(versions))] {
				commits = append(commits, doccoverage.Commit{ID: fmt.Sprint(i), At: changesDay.AddDate(0, 0, -i)})
			}
			return commits, nil
		},
		func(_ context.Context, commit, _ string) ([]byte, error) {
			var i int
			_, _ = fmt.Sscan(commit, &i)
			if versions[i] == "" {
				return nil, errors.New("not held")
			}
			return []byte(versions[i]), nil
		})
	if err != nil {
		t.Fatal(err)
	}
	return changes
}

// Each landed change lists the passages it reworded, added and removed, and
// names each by where it stands in the newest text, however it has moved and
// been reworded since. One that changed the header alone is left out.
func TestEachLandedChangeNamesThePassagesItChangedWhereTheyStandNow(t *testing.T) {
	t.Parallel()

	const tools = "    - id: p1.1\n      at: goals/%d\n      words: A tool\n      changed: %d\n"
	first := lendingAt(1, "", "Intro.\n\n## Goals\n\n- A tool is lent for one week.\n- A fee is paid each year by everyone.\n")
	checked := lendingAt(1, "", "Intro.\n\n## Goals\n\n- A tool is lent for one week.\n- A fee is paid each year by everyone.\n\n")
	reworded := lendingAt(2, fmt.Sprintf(tools, 1, 2), "Intro.\n\n## Goals\n\n- A tool is lent for two weeks.\n- A fee is paid each year by everyone.\n")
	moved := lendingAt(3, fmt.Sprintf(tools, 2, 2), "Intro.\n\n## Goals\n\n- Nobody waits long.\n- A tool is lent for two weeks.\n")

	changes := changesOf(t, moved, reworded, checked, first)
	want := []DocumentLanding{
		{Commit: "0", At: changesDay, Revision: 3, By: "Lead Product Manager", Why: "why 3", Passages: []PassageChange{
			{What: PassageAdded, Heading: "Goals", After: "Nobody waits long.", Passage: "goals/1"},
			{What: PassageRemoved, Heading: "Goals", Before: "A fee is paid each year by everyone."},
		}},
		{Commit: "1", At: changesDay.AddDate(0, 0, -1), Revision: 2, By: "Lead Product Manager", Why: "why 2", Passages: []PassageChange{
			{What: PassageReworded, Heading: "Goals", Before: "A tool is lent for one week.", After: "A tool is lent for two weeks.", Passage: "p1.1"},
		}},
		{Commit: "3", At: changesDay.AddDate(0, 0, -3), Revision: 1, By: "Lead Product Manager", Why: "why 1", First: true, Passages: []PassageChange{}},
	}
	if changes.Commit != "head" || changes.Earlier || !reflect.DeepEqual(changes.Landings, want) {
		t.Fatalf("changes = %+v\nwant %+v", changes, want)
	}
}

// A version that cannot be read is said on both changes it is a side of, and
// passages are still followed across it.
func TestAVersionThatCannotBeReadCostsOnlyItsOwnChanges(t *testing.T) {
	t.Parallel()

	now := lendingAt(4, "", "## Rules\n\nA new line.\n\nA tool is lent for two weeks.\n")
	changes := changesOf(t, now, "", lendingAt(2, "", "## Rules\n\nA tool is lent for two weeks.\n"), lendingAt(1, "", "## Rules\n\nA tool is lent for one week.\n"))
	if len(changes.Landings) != 4 || !strings.Contains(changes.Landings[0].Problem, "before this change: not held") || !strings.Contains(changes.Landings[1].Problem, "left it: not held") {
		t.Fatalf("landings = %+v", changes.Landings)
	}
	if passages := changes.Landings[2].Passages; len(passages) != 1 || passages[0].What != PassageReworded || passages[0].Passage != "rules/2" {
		t.Fatalf("the change before the gap = %+v", passages)
	}
}

// At most MaxDocumentLandings are read, the oldest compared with the one
// before it, and the reading says there are older ones.
func TestTheHistoryReadIsBounded(t *testing.T) {
	t.Parallel()

	versions := []string{}
	for revision := MaxDocumentLandings + 5; revision > 0; revision-- {
		versions = append(versions, lendingAt(revision, "", fmt.Sprintf("A tool is lent for %d weeks.\n", revision)))
	}
	changes := changesOf(t, versions...)
	if len(changes.Landings) != MaxDocumentLandings || !changes.Earlier {
		t.Fatalf("%d landings, earlier %v", len(changes.Landings), changes.Earlier)
	}
	if last := changes.Landings[MaxDocumentLandings-1]; last.First || len(last.Passages) != 1 || last.Passages[0].Before != "A tool is lent for 5 weeks." {
		t.Fatalf("the oldest landing read = %+v", last)
	}
}

func TestWhatChangedInADocumentTheTreeDoesNotHoldIsNoSuchDocument(t *testing.T) {
	t.Parallel()
	if _, err := ReadDocumentChanges(context.Background(), DesignDocuments{}, "nobody", nil, nil); !errors.Is(err, ErrNoSuchDocument) {
		t.Fatalf("err = %v", err)
	}
}

// A recorded contradiction is on both documents' pages, each from its own side,
// with where each passage stands, what is not known, and the owner of the
// marked document as who moves it next. Words a text no longer holds open
// nothing, and the entry says so.
func TestTheDocumentPageCarriesItsConflicts(t *testing.T) {
	t.Parallel()

	reading := linksFixture()
	conflictsOf := func(id string) []DocumentConflict {
		page, err := ReadDocumentPage(context.Background(), reading, id, func(_ context.Context, _, path string) ([]byte, error) {
			for _, line := range reading.Tree {
				if line.Path == path {
					return []byte("---\nid: " + line.ID + "\n---\n" + reading.texts[line.ID]), nil
				}
			}
			return nil, errors.New("not there")
		})
		if err != nil {
			t.Fatal(err)
		}
		return page.Conflicts
	}
	lower, upper := conflictsOf("queue"), conflictsOf("lending")
	if len(lower) != 1 || len(upper) != 1 || len(conflictsOf("fees")) != 0 {
		t.Fatalf("queue %+v, lending %+v", lower, upper)
	}
	if lower[0].Passage != "queue/1" || lower[0].Other != "Lending (part)" || lower[0].OtherAddress != "/documents/lending" || lower[0].Here != upper[0].There || lower[0].There != upper[0].Here {
		t.Errorf("from the marked document: %+v", lower[0])
	}
	if upper[0].Passage != "" || upper[0].OtherAddress != "/documents/queue#queue/1" {
		t.Errorf("from the other document: %+v", upper[0])
	}
	for _, conflict := range []DocumentConflict{lower[0], upper[0]} {
		if len(conflict.Unknown) != 3 || !strings.Contains(conflict.Unknown[0], "the words quoted from Lending (part) are no longer in its text") ||
			!strings.Contains(conflict.Unknown[1], "the check marks Queue (design)") || conflict.Next != "The architect, who owns Queue (design), which is marked as needing an update." {
			t.Errorf("what is said of it: %+v", conflict)
		}
		// One recorded before the relation was is read as a pair in the tree.
		if conflict.Related != "Queue (design) and Lending (part) sit one above the other in the tree" || !strings.Contains(conflict.Unknown[1], "by where it sits in the tree") {
			t.Errorf("how the two are joined: %+v", conflict)
		}
	}

	// The relation is said with both named, the same from either side.
	for _, listed := range reading.Documents {
		for at := range listed.Contradictions {
			listed.Contradictions[at].Related = doccoverage.RelationSupports
		}
	}
	for _, id := range []string{"queue", "lending"} {
		conflict := conflictsOf(id)[0]
		if conflict.Related != "Queue (design) names Lending (part) as supporting it" || !strings.Contains(conflict.Unknown[1], "because it names the other as supporting it") {
			t.Errorf("from %s: %+v", id, conflict)
		}
	}
}
