package readmodel

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (w *checksWorld) standings(t *testing.T, reading DesignDocuments) DocumentStandings {
	t.Helper()
	standings, err := ReadDocumentStandings(context.Background(), reading, "lending", w.landings, w.read, w.verification())
	if err != nil {
		t.Fatal(err)
	}
	return standings
}

// A passage with evidence that failed is listed as broken, whether its state
// is not met or partly met, one nothing has checked is listed apart with its
// reasons, and a verified one is only counted. Each entry says what is not
// known and who moves it next.
func TestADocumentsBrokenAndUncheckedPassagesAreListedApart(t *testing.T) {
	t.Parallel()

	run := checkRun("", "0", 1, endedCheck("make a", checkPassed), endedCheck("make bad", checkFailed))
	for name, each := range map[string]struct {
		entries               []string
		broken, notChecked    int
		says, unknown, moving string
	}{
		"broken":             {[]string{"check:make bad"}, 1, 0, "Of 1 agreed passage here: 1 has evidence that failed, 0 verified, 0 not checked.", "Which change broke “evidence 1”", "The Lead Product Manager, who admits the work that corrects it."},
		"broken in part":     {[]string{"check:make a", "check:make bad", "judgment:It reads well"}, 1, 0, "1 has evidence that failed", "What “evidence 3” would show: it is not checked, because of this: no result yet.", "The Lead Product Manager"},
		"verified":           {[]string{"check:make a"}, 0, 0, "0 have evidence that failed, 1 verified, 0 not checked", "", ""},
		"partly met":         {[]string{"check:make a", "judgment:It reads well"}, 0, 0, "1 partly met, with nothing failed and a piece not checked", "", ""},
		"nothing named":      {nil, 0, 1, "1 not checked", "no test, check or review is named against it", "The Lead Product Manager, who owns this document and names the evidence for its passages."},
		"a check not run":    {[]string{"check:make c"}, 0, 1, "1 not checked", "What “evidence 1” would show: no result yet.", "The harness, at the next run of the check “evidence 1” names on the main branch."},
		"a check none knows": {[]string{"check:make none"}, 0, 1, "1 not checked", "no result yet", "the project declares no check by the name “evidence 1” gives"},
		"a judgment":         {[]string{"judgment:It reads well"}, 0, 1, "1 not checked", "no result yet", "The reviewer, whose approval"},
		"outside":            {[]string{"outside:The forge"}, 0, 1, "1 not checked", "no result yet", "The development manager, who can read “evidence 1”."},
	} {
		world := checkedBy(each.entries...)
		world.main = RecordedMainChecks{Here: []string{"make a", "make c"}, Runs: []runstate.MainCheckRun{run}}
		found := world.standings(t, lendingReading)
		if len(found.Broken) != each.broken || len(found.NotChecked) != each.notChecked || !strings.Contains(found.Says, each.says) {
			t.Errorf("%s: %d broken, %d not checked: %s", name, len(found.Broken), len(found.NotChecked), found.Says)
			continue
		}
		for _, listed := range slices.Concat(found.Broken, found.NotChecked) {
			verified := world.verify(t)
			if listed.Passage != "p1.1" || listed.Heading != "Goals" || listed.Opens != "A tool is lent for three weeks." || listed.State != verified.Standing.State || len(listed.Evidence) != len(each.entries) {
				t.Errorf("%s: %+v", name, listed)
			}
			if !strings.Contains(strings.Join(listed.Unknown, "\n"), each.unknown) || !strings.Contains(listed.Next, each.moving) {
				t.Errorf("%s: unknown %q, next %q", name, listed.Unknown, listed.Next)
			}
		}
	}
}

func TestStandingsSayWhereTheHeaderCouldNotBeRead(t *testing.T) {
	t.Parallel()

	world := checkedBy("check:make a")
	world.versions[0] = "---\nid: [\n---\n# Lending\n\n## Goals\n\n- A tool is lent.\n"
	if found := world.standings(t, lendingReading); !found.HeaderUnread || len(found.Broken)+len(found.NotChecked) != 0 || !strings.Contains(found.Says, "is not known") {
		t.Errorf("%+v", found)
	}
	if _, err := ReadDocumentStandings(context.Background(), lendingReading, "none", world.landings, world.read, world.verification()); !errors.Is(err, ErrNoSuchDocument) {
		t.Errorf("a document not there: %v", err)
	}
}

// Each side of a contradiction that has evidence gives its state, this
// document's by its identity and the other's by the address the page links to.
func TestAContradictionGivesTheStateOfEachSideWithEvidence(t *testing.T) {
	t.Parallel()

	world := checkedBy("check:make bad")
	world.main.Runs = []runstate.MainCheckRun{checkRun("", "0", 1, endedCheck("make bad", checkFailed))}
	reading := lendingReading
	reading.Tree = append([]TreeDocument{{ID: "rules", Kind: "goals", Title: "Rules", Path: "docs/rules.md", Address: "/documents/rules"}}, reading.Tree...)
	reading.Unmarked = []doccoverage.Contradiction{{Lower: "lending", Upper: "rules", LowerPassage: "A tool is lent for three weeks.", UpperPassage: "A tool is lent for three weeks.", At: changesDay, Unmarked: true}}
	found := world.standings(t, reading)
	for _, key := range []string{"p1.1", "/documents/rules?panel=verification#p1.1"} {
		if found.Contradicted[key].State != PassageNotMet {
			t.Errorf("%s: %+v", key, found.Contradicted)
		}
	}
	page, err := ReadDocumentPage(context.Background(), reading, "lending", world.read)
	if err != nil {
		t.Fatal(err)
	}
	for _, side := range page.Conflicts[0].Evidence {
		if _, given := found.Contradicted[side.Passage+side.Address]; !given {
			t.Errorf("the page's side %+v has no state", side)
		}
	}
}

// The passages a failing check is evidence for are read from the documents at
// the failing commit, and one whose header cannot be read is said.
func TestThePassagesOfAFailingCheckAreNamedInWords(t *testing.T) {
	t.Parallel()

	tree := []TreeDocument{
		{ID: "lending", Kind: "goals", Title: "Lending goals", Path: "docs/lending.md"},
		{ID: "bad", Kind: "goals", Title: "Bad", Path: "docs/bad.md"},
		{ID: "later", Kind: "goals", Title: "Later", Path: "docs/later.md"},
	}
	held := map[string][]byte{
		"docs/lending.md": []byte(agreedAt(3, 3, "three weeks", "", evidenceLines("check:make bad", "check:make a", "judgment:make bad", "check:make bad"))),
	}
	files := func(context.Context, string, []string) (map[string][]byte, error) { return held, nil }
	found, err := PassagesOfChecks(context.Background(), tree, "abc", []string{"make bad", "make worse"}, files)
	if want := (CheckedPassage{Check: "make bad", Says: "Lending goals (goals), under “Goals”: “A tool is lent for three weeks.”"}); err != nil || len(found) != 1 || found[0] != want {
		t.Errorf("%+v, %v", found, err)
	}
	held["docs/bad.md"] = []byte("---\nid: [\nevidence:\n---\n")
	found, err = PassagesOfChecks(context.Background(), tree, "abc", []string{"make bad"}, files)
	if err == nil || !strings.Contains(err.Error(), "docs/bad.md") || len(found) != 1 {
		t.Errorf("one header unread: %+v, %v", found, err)
	}
}
