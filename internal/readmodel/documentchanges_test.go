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

// An active invariant is not in the tree, so a conflict with one names it by its
// title and says what it is, whichever of the two is marked, rather than saying
// it is gone.
func TestAConflictWithAnInvariantNamesItAndSaysItHasNoPage(t *testing.T) {
	t.Parallel()

	reading := linksFixture()
	reading.invariants = activeInvariants([]doccoverage.Document{
		{ID: "queue", Kind: "design", Title: "Queue"},
		{ID: "lent-once", Kind: doccoverage.KindInvariant, Title: "A tool is lent once", Path: "docs/decisions/invariants/lent-once.md"},
	})
	const title = "A tool is lent once (invariant)"
	reading.Documents = []DesignDocument{
		{ID: "queue", Contradictions: []doccoverage.Contradiction{{Lower: "queue", Upper: "lent-once", LowerPassage: "The queue is first come, first served.", UpperPassage: "No tool is lent twice.", Related: doccoverage.RelationLinks}}},
		{ID: "lent-once", Contradictions: []doccoverage.Contradiction{{Lower: "lent-once", Upper: "rules", LowerPassage: "Words it no longer holds.", UpperPassage: "Nobody pays twice.", Related: doccoverage.RelationLinks}}},
		{ID: "fees", Contradictions: []doccoverage.Contradiction{{Lower: "fees", Upper: "retired", LowerPassage: "Fees follow the rules", UpperPassage: "x", Related: doccoverage.RelationLinks}}},
	}
	conflictOf := func(id string) DocumentConflict {
		t.Helper()
		page, err := ReadDocumentPage(context.Background(), reading, id, func(_ context.Context, _, path string) ([]byte, error) {
			if path == "docs/decisions/invariants/lent-once.md" {
				return []byte("---\nid: lent-once\n---\n# Lent once\n\n## Must hold\n\nNo tool is lent twice.\n"), nil
			}
			for _, line := range reading.Tree {
				if line.Path == path {
					return []byte("---\nid: " + line.ID + "\n---\n" + reading.texts[line.ID]), nil
				}
			}
			return nil, errors.New("not there")
		})
		if err != nil || len(page.Conflicts) != 1 {
			t.Fatalf("%s: %+v, %v", id, page.Conflicts, err)
		}
		return page.Conflicts[0]
	}

	const says = title + " is an active architectural invariant, which has no page of its own here. It is filed at docs/decisions/invariants/lent-once.md."
	unmarked, marked := conflictOf("queue"), conflictOf("rules")
	for name, conflict := range map[string]DocumentConflict{"unmarked": unmarked, "marked": marked} {
		if conflict.Other != title || conflict.OtherAddress != "" || conflict.OtherSays != says || strings.Contains(strings.Join(conflict.Unknown, " "), "no longer in the document tree") {
			t.Errorf("the %s invariant: %+v", name, conflict)
		}
	}
	if unmarked.Related != "Queue (design) links to "+title || unmarked.Next != "The architect, who owns Queue (design), which is marked as needing an update." || len(unmarked.Unknown) != 2 {
		t.Errorf("against the unmarked invariant: %+v", unmarked)
	}
	if marked.Related != title+" links to Operating rules (rules)" || marked.Next != "The architect, who owns "+title+", which is marked as needing an update." ||
		!strings.Contains(marked.Unknown[0], "the words quoted from "+title+" are no longer in its text") {
		t.Errorf("against the marked invariant: %+v", marked)
	}

	// A document that really is gone is still said to be.
	if gone := conflictOf("fees"); gone.Other != "retired" || gone.OtherSays != "" || !strings.Contains(gone.Unknown[0], "retired is no longer in the document tree") {
		t.Errorf("against a document that is gone: %+v", gone)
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
		if conflict.Related != "Queue (design) says in its header that it supports Lending (part)" || !strings.Contains(conflict.Unknown[1], "because it says in its header that it supports the other") {
			t.Errorf("from %s: %+v", id, conflict)
		}
	}
}

// Why the marked document is the one marked never says the goals support the
// design, whichever of the six relations joins the two.
func TestWhyADocumentIsTheOneMarked(t *testing.T) {
	t.Parallel()

	const tree, link = "by where it sits in the tree", "by what kind of document each is and which links to the other"
	for relation, want := range map[doccoverage.Relation]string{
		doccoverage.RelationAbove: tree, doccoverage.RelationBelow: tree, doccoverage.RelationLinks: link, doccoverage.RelationLinkedBy: link,
		doccoverage.RelationSupports:    "because it says in its header that it supports the other",
		doccoverage.RelationSupportedBy: "because the other is a product document, which is never marked",
	} {
		if got := markedBecause(doccoverage.Contradiction{Related: relation}); got != want {
			t.Errorf("%q: %q, want %q", relation, got, want)
		}
	}
}
