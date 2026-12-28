package readmodel

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func impactOf(t *testing.T, reading DesignDocuments, id, address string, waiting WaitingOverlaps, failure error) PassageImpact {
	t.Helper()
	impact, err := ReadPassageImpact(context.Background(), reading, id, address,
		func(context.Context, string, string) ([]byte, error) { return nil, errors.New("not there") },
		func(_ context.Context, document string) (WaitingOverlaps, error) {
			if document != id {
				t.Errorf("overlaps were asked of %s, want %s", document, id)
			}
			return waiting, failure
		})
	if err != nil {
		t.Fatalf("ReadPassageImpact(%s, %s): %v", id, address, err)
	}
	for _, said := range append([]string{impact.Says, impact.LeftOut}, impact.Notes...) {
		if strings.Contains(said, "/") || strings.Contains(said, "#") {
			t.Errorf("%q names something by its address", said)
		}
	}
	for _, line := range impact.Affects {
		if strings.Contains(line.Name+line.Why, "/") || line.Name == "" || line.Why == "" {
			t.Errorf("%#v is not said in words", line)
		}
	}
	return impact
}

func affected(impact PassageImpact) []string {
	found := []string{}
	for _, line := range impact.Affects {
		found = append(found, line.Name+" | "+line.Why)
	}
	return found
}

const checksNotKnown = "It is not known whether the running product already does what the new wording says, because no check is recorded against this passage."

// The agreed passages that name a passage as what they support, link to it, or
// sit under it are what a change to it affects, and nothing not agreed is.
func TestAChangeAffectsTheAgreedPassagesThatDependOnThePassage(t *testing.T) {
	t.Parallel()

	reading := linksFixture()
	reading.texts["brief"] = "# Product brief\n\n## Goals\n\n- **Neighbours share what they own.** Tools are lent.\n- They read [the rules](rules.md).\n"
	reading.texts["rules"] = "# Operating rules\n\nSee [the first goal](brief.md#goals).\n\n## Rules\n\n- Nobody pays twice.\n- It serves [the first goal](brief.md#goals).\n"
	const (
		names = "Agreed passage: Goals (goals), under “Goals”: “[lend] A neighbour can borrow a tool. Supports:…” | It names this passage as what it supports."
		links = "Agreed passage: Operating rules (rules), under “Rules”: “It serves the first goal.” | It links to this passage."
	)
	first := impactOf(t, reading, "brief", "goals/1", WaitingOverlaps{}, nil)
	if found := affected(first); !slices.Equal(found, []string{names, links}) {
		t.Errorf("affected:\n%s", strings.Join(found, "\n"))
	}
	if first.Affects[1].Address != "/documents/rules#rules/2" || first.Commit != "abc" || first.LeftOut != "" ||
		first.Says != "A change to this passage would affect 2 agreed passages." {
		t.Errorf("%#v", first)
	}
	// The goals' header names the whole brief, which is counted and not listed.
	if want := []string{
		"No change to this document is waiting to be published, so there is none to compare with admitted work yet.",
		"1 other document names this document as a whole rather than this passage, and so is not listed. What it connects to, for the whole document, shows it.",
		"The text of 1 document could not be read, so agreed passages there may be missing.",
		checksNotKnown,
	}; !slices.Equal(first.Notes, want) {
		t.Errorf("notes:\n%s", strings.Join(first.Notes, "\n"))
	}

	under := impactOf(t, reading, "brief", "goals/2", WaitingOverlaps{}, nil)
	if found := affected(under); len(found) != 2 || !strings.HasSuffix(found[0], "“Nobody pays twice.” | It sits under this passage, which leads to its document in the tree.") {
		t.Errorf("sitting under it:\n%s", strings.Join(found, "\n"))
	}
	none := impactOf(t, reading, "queue", "queue/3", WaitingOverlaps{}, nil)
	if len(none.Affects) != 0 || none.Says != "No agreed passage is recorded as depending on this one." {
		t.Errorf("a passage nothing depends on: %#v", none)
	}
	for _, at := range [][2]string{{"nobody", "goals/1"}, {"brief", "goals/9"}} {
		if _, err := ReadPassageImpact(context.Background(), reading, at[0], at[1],
			func(context.Context, string, string) ([]byte, error) { return nil, errors.New("not there") }, nil); !errors.Is(err, ErrNoSuchLinkNode) {
			t.Errorf("%v: %v, want ErrNoSuchLinkNode", at, err)
		}
	}
}

// A passage its document's header marks agreed depends as one under a heading
// that says so does.
func TestAPassageMarkedAgreedInAHeaderIsADependent(t *testing.T) {
	t.Parallel()

	content := "---\nid: queue\nkind: design\ntitle: Queue\npassages:\n    - id: p1.1\n      at: queue/2\n      words: It keeps a rule\n      changed: 1\n      marked: true\n" +
		"status: active\nrevision: 1\nchanged:\n    action: amended\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: r\n---\n" + linksFixture().texts["queue"]
	if marked := markedPassages([]byte(content)); !slices.Equal(marked, []string{"queue/2"}) {
		t.Fatalf("markedPassages() = %v", marked)
	}
	reading := linksFixture()
	if found := impactOf(t, reading, "lending", "rules-that-must-hold/1", WaitingOverlaps{}, nil); len(found.Affects) != 0 {
		t.Fatalf("a passage nobody agreed is listed: %v", affected(found))
	}
	reading = linksFixture()
	reading.Tree[4].marked = markedPassages([]byte(content))
	if found := affected(impactOf(t, reading, "lending", "rules-that-must-hold/1", WaitingOverlaps{}, nil)); len(found) != 1 || !strings.Contains(found[0], "“It keeps a rule and no document.”") {
		t.Fatalf("the marked passage is not listed: %v", found)
	}
}

// Work the waiting change overlaps is listed after the passages, by its title
// and id, once each; the list stops at its bound and says what it left out; and
// work that could not be read is said.
func TestAChangeAffectsTheWorkItsWaitingRevisionOverlapsUpToTheBound(t *testing.T) {
	t.Parallel()

	overlap := func(at int) OverlappedWork {
		return OverlappedWork{ID: fmt.Sprintf("yoyodyne-%d", at), Title: "Lend a ladder", Why: "the document names this item"}
	}
	one := impactOf(t, linksFixture(), "brief", "goals/1", WaitingOverlaps{Waiting: 2, Work: []OverlappedWork{overlap(1), overlap(1)}}, nil)
	if found := affected(one); len(found) != 2 || found[1] != "Work already admitted: Lend a ladder (yoyodyne-1) | The change to this document waiting to be published overlaps it: the document names this item." ||
		one.Says != "A change to this passage would affect 1 agreed passage and 1 admitted work item." || one.Affects[1].Address != "" {
		t.Errorf("%s\n%s", one.Says, strings.Join(found, "\n"))
	}
	many := WaitingOverlaps{Waiting: 1}
	for at := range MaxImpactLines + 6 {
		many.Work = append(many.Work, overlap(at))
	}
	cut := impactOf(t, linksFixture(), "brief", "goals/1", many, nil)
	if len(cut.Affects) != MaxImpactLines || cut.LeftOut != "The first 50 are listed; 7 admitted work items left out." ||
		cut.Says != "A change to this passage would affect 1 agreed passage and 56 admitted work items." {
		t.Errorf("%d listed: %s %s", len(cut.Affects), cut.Says, cut.LeftOut)
	}
	many.Work = many.Work[:MaxImpactLines-1]
	if full := impactOf(t, linksFixture(), "brief", "goals/1", many, nil); len(full.Affects) != MaxImpactLines || full.LeftOut != "" {
		t.Errorf("a list at its bound: %d listed, %q", len(full.Affects), full.LeftOut)
	}
	if clear := impactOf(t, linksFixture(), "brief", "goals/1", WaitingOverlaps{Waiting: 1}, nil); clear.Notes[0] != "The change to this document waiting to be published overlaps no admitted work." {
		t.Errorf("%v", clear.Notes)
	}
	failed := impactOf(t, linksFixture(), "brief", "goals/1", WaitingOverlaps{Waiting: 1}, errors.New("the tracker is locked"))
	if len(failed.Affects) != 1 || failed.Notes[0] != "The admitted work that a waiting change to this document overlaps could not be read: the tracker is locked." {
		t.Errorf("%v", failed.Notes)
	}
}
