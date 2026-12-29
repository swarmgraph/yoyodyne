package readmodel

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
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
		}, noTitles, noLandings, VerificationRecords{})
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

func noLandings(context.Context, string, string, int) ([]doccoverage.Commit, error) {
	return nil, nil
}

func affected(impact PassageImpact) []string {
	found := []string{}
	for _, line := range impact.Affects {
		found = append(found, line.Name+" | "+line.Why)
	}
	return found
}

const checksNotKnown = "It is not known whether the running product already does what the new wording says, because no evidence is named for this passage."

// The agreed passages that name a passage as what they support, link to it, or
// sit under it are what a change to it affects, and nothing not agreed is.
func TestAChangeAffectsTheAgreedPassagesThatDependOnThePassage(t *testing.T) {
	t.Parallel()

	reading := linksFixture()
	reading.texts["brief"] = "# Product brief\n\n## Goals\n\n- **Neighbours share what they own.** Tools are lent.\n- They read [the rules](rules.md).\n"
	reading.texts["rules"] = "# Operating rules\n\nSee [the first goal](brief.md#goals).\n\n## Rules\n\n- Nobody pays twice.\n- It serves [the first goal](brief.md#goals).\n"
	const (
		names = "Agreed passage: Goals (goals), under “Goals”: “[lend] A neighbour can borrow a tool. Supports:…” | It names this passage as what it supports."
		links = "Agreed passage: Operating rules (rules), under “Rules”: “It serves the first goal.” | It links to the section this passage is in."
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
		strings.Replace(checksNotKnown, "no evidence is named for this passage", "the document's header, which names the evidence for its passages, could not be read", 1),
	}; !slices.Equal(first.Notes, want) {
		t.Errorf("notes:\n%s", strings.Join(first.Notes, "\n"))
	}
	// Only what could not be read or is not known bears on a question.
	if want := []BearingNote{{2, "Not read: the text of 1 document"}, {3, "Not known: if it is already built"}}; !slices.Equal(first.Bearing, want) {
		t.Errorf("bearing: %+v", first.Bearing)
	}

	under := impactOf(t, reading, "brief", "goals/2", WaitingOverlaps{}, nil)
	if found := affected(under); len(found) != 2 || found[0] != links || !strings.HasSuffix(found[1], "“Nobody pays twice.” | It sits under this passage, which leads to its document in the tree.") {
		t.Errorf("sitting under it:\n%s", strings.Join(found, "\n"))
	}
	none := impactOf(t, reading, "queue", "queue/3", WaitingOverlaps{}, nil)
	if len(none.Affects) != 0 || none.Says != "No agreed passage is recorded as depending on this one." {
		t.Errorf("a passage nothing depends on: %#v", none)
	}
	for _, at := range [][2]string{{"nobody", "goals/1"}, {"brief", "goals/9"}} {
		if _, err := ReadPassageImpact(context.Background(), reading, at[0], at[1],
			func(context.Context, string, string) ([]byte, error) { return nil, errors.New("not there") }, nil, nil, noLandings, VerificationRecords{}); !errors.Is(err, ErrNoSuchLinkNode) {
			t.Errorf("%v: %v, want ErrNoSuchLinkNode", at, err)
		}
	}
}

// A link to a heading depends on every passage in that heading's section, the
// first, the last and one under a lower heading, and on none of the next
// section; a passage's link to a section it is in depends on nothing; and the
// graph draws the link once, to the first passage directly under the heading.
func TestALinkToAHeadingDependsOnTheWholeSection(t *testing.T) {
	t.Parallel()

	fixture := func() DesignDocuments {
		reading := linksFixture()
		reading.texts["lending"] = "# Lending\n\n## Rules that must hold\n\n1. A tool is lent once.\n2. A tool comes back, as [these rules](#rules-that-must-hold) say.\n\n### Late tools\n\n- A late tool costs a cake.\n\n## What is next\n\nNothing yet.\n"
		reading.texts["rules"] = "# Rules\n\n## Rules\n\n- It follows [lending](../parts/lending.md#rules-that-must-hold).\n"
		return reading
	}
	const follows = "Agreed passage: Operating rules (rules), under “Rules”: “It follows lending.” | It links to the section this passage is in."
	for address, want := range map[string][]string{
		"rules-that-must-hold/1": {follows}, "rules-that-must-hold/2": {follows}, "late-tools/1": {follows}, "what-is-next/1": {},
	} {
		if found := affected(impactOf(t, fixture(), "lending", address, WaitingOverlaps{}, nil)); !slices.Equal(found, want) {
			t.Errorf("%s affects\n%s\nwant\n%s", address, strings.Join(found, "\n"), strings.Join(want, "\n"))
		}
	}
	drawn := []string{}
	for _, said := range linksSaid(t, fixture(), "passage:rules#rules-1/1") {
		if strings.Contains(said, "Lending (part)") {
			drawn = append(drawn, said)
		}
	}
	if len(drawn) != 1 || !strings.Contains(drawn[0], "“A tool is lent once.”") {
		t.Errorf("the graph draws\n%s", strings.Join(drawn, "\n"))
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

// A waiting change's account is shown on the passages it names, found by
// address where the document records no identities, and on no other.
func TestAWaitingAccountIsShownOnThePassagesItNames(t *testing.T) {
	t.Parallel()

	reading := linksFixture()
	read := func(_ context.Context, _, path string) ([]byte, error) {
		for _, line := range reading.Tree {
			if text, held := reading.texts[line.ID]; held && line.Path == path {
				return []byte(text), nil
			}
		}
		return nil, errors.New("not there")
	}
	overlaps := func(context.Context, string) (WaitingOverlaps, error) {
		return WaitingOverlaps{Changes: []WaitingChange{{WriteID: "document-3.1", By: "Lead Product Manager", Impact: &artifact.Impact{
			Passages: []artifact.PassageImpact{{Passage: "goals/1", Answers: []artifact.ImpactAnswer{{Document: "rules", Passage: "rules-1/1", Why: "It holds."}}}},
			Question: &artifact.ImpactQuestion{Asks: "May it?", Reason: artifact.ImpactLeavesContradiction, Unblocks: "the rules"}}}}}, nil
	}
	named, err := ReadPassageImpact(context.Background(), reading, "brief", "goals/1", read, overlaps, noTitles, noLandings, VerificationRecords{})
	if err != nil || len(named.Waiting) != 1 || named.Waiting[0].Answers[0].Name != "Operating rules (rules), under “Rules”: “Nobody pays twice.”" ||
		named.Waiting[0].Question.Because != "it leaves two agreed passages contradicting each other" {
		t.Fatalf("waiting = %+v, %v", named.Waiting, err)
	}
	if other, err := ReadPassageImpact(context.Background(), reading, "goals", "goals-1/1", read, overlaps, noTitles, noLandings, VerificationRecords{}); err != nil || len(other.Waiting) != 0 {
		t.Fatalf("on a passage it does not name: %+v, %v", other.Waiting, err)
	}
}

// Once a passage has an identity, a waiting revision's entry by address is of a
// passage it adds there, and not of the one standing there now; a proposed
// change may name either.
func TestAWaitingRevisionsAddedPassageIsNotTheOneStandingAtItsAddress(t *testing.T) {
	t.Parallel()

	reading := linksFixture()
	line, _ := reading.FindTreeDocument("lending")
	names := &impactNames{reading: reading, held: map[string]*documentVersion{line.ID: {passages: []artifact.PassageReading{
		{Passage: artifact.Passage{Address: "rules-that-must-hold/2", ID: "p0.2"}}}}}}
	account := func(passage string) *artifact.Impact {
		return &artifact.Impact{Passages: []artifact.PassageImpact{{Passage: passage}}}
	}
	for name, test := range map[string]struct {
		change WaitingChange
		shown  int
	}{
		"a revision adding one there":      {WaitingChange{WriteID: "document-1.1", Impact: account("rules-that-must-hold/2")}, 0},
		"a revision naming the identity":   {WaitingChange{WriteID: "document-1.1", Impact: account("p0.2")}, 1},
		"a proposal naming it by address":  {WaitingChange{Impact: account("rules-that-must-hold/2")}, 1},
		"a proposal naming it by identity": {WaitingChange{Impact: account("p0.2")}, 1},
	} {
		if shown := names.waitingAccounts(context.Background(), line.ID, "rules-that-must-hold/2", []WaitingChange{test.change}); len(shown) != test.shown {
			t.Errorf("%s: shown %+v", name, shown)
		}
	}
}

// noTitles is a tracker that could not be listed.
func noTitles(context.Context) (*WorkItemTitles, error) {
	return nil, errors.New("the tracker is locked")
}

// Work an account names is named by its title: from the overlapped work already
// read, else from one listing of the tracker, and in words where there is none.
func TestWorkAnAccountNamesIsNamedByItsTitle(t *testing.T) {
	t.Parallel()

	listings := 0
	names := &impactNames{work: []OverlappedWork{{ID: "ex-1", Title: "Lend a ladder"}}, titles: func(context.Context) (*WorkItemTitles, error) {
		listings++
		return NewWorkItemTitles([]beads.WorkItem{{ID: "ex-1", Title: "Not asked for"}, {ID: "ex-2", Title: "Return a ladder", Status: "closed"}, {ID: "ex-3"}}), nil
	}}
	if name := names.item(context.Background(), "ex-1"); name != "Lend a ladder" || listings != 0 {
		t.Fatalf("overlapped work is named %q after %d listings", name, listings)
	}
	for id, want := range map[string]string{"ex-2": "Return a ladder", "ex-3": "A work item with no title recorded", "ex-4": "A work item the tracker does not hold"} {
		if name := names.item(context.Background(), id); name != want {
			t.Errorf("%s is named %q, want %q", id, name, want)
		}
	}
	if listings != 1 {
		t.Errorf("the tracker was listed %d times", listings)
	}
	unread := &impactNames{titles: noTitles}
	if name := unread.item(context.Background(), "ex-2"); name != "A work item whose title could not be read" {
		t.Errorf("unread work is named %q", name)
	}
}

// A reading that may lack a waiting change says so, and one that lacks only the
// overlapped work does not.
func TestWaitingChangesThatCouldNotBeReadAreSaid(t *testing.T) {
	t.Parallel()

	failure := errors.New("the tracker is locked")
	for _, each := range []struct {
		waiting WaitingOverlaps
		failure error
		want    bool
	}{{WaitingOverlaps{}, nil, false}, {WaitingOverlaps{}, failure, true}, {WaitingOverlaps{Waiting: 1}, failure, false}, {WaitingOverlaps{Waiting: 1, ChangesProblem: "a torn record"}, nil, true}} {
		if impact := impactOf(t, linksFixture(), "brief", "goals/1", each.waiting, each.failure); impact.WaitingUnread != each.want {
			t.Errorf("%+v, %v: WaitingUnread = %t", each.waiting, each.failure, impact.WaitingUnread)
		}
	}
	// Each names itself beside a question, by the note that says it whole.
	both := impactOf(t, linksFixture(), "brief", "goals/1", WaitingOverlaps{Waiting: 1, ChangesProblem: "a torn record"}, failure)
	for at, says := range []string{"Not read: admitted work it overlaps", "Not read: other proposed changes"} {
		if bears := both.Bearing[at]; bears.Says != says || bears.Note != at || !strings.Contains(both.Notes[at], "could not be read") {
			t.Errorf("%+v names %q", bears, both.Notes[bears.Note])
		}
	}
}
