package checkrun

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// branch is the target branch as the child-linked check reads it: a commit,
// the documents it holds, and how often its tree was read.
type branch struct {
	mu      sync.Mutex
	root    string
	head    string
	headErr error
	trees   map[string][]doctree.Source
	unread  []doctree.UnreadFile
	behind  map[string]bool
	reads   int
}

func (b *branch) BranchCommit(_ context.Context, name string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if name != "main" {
		return "", errors.New("no such branch")
	}
	return b.head, b.headErr
}

// Holds says every commit holds the landing but the ones behind it.
func (b *branch) Holds(_ context.Context, commit, _ string) (bool, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.behind[commit], nil
}

func (b *branch) Tree(_ context.Context, commit string) (doctree.Tree, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.reads++
	sources, found := b.trees[commit]
	if !found {
		return doctree.Tree{}, errors.New("no such commit")
	}
	tree := doctree.FromSources(b.root, sources)
	tree.Unread = b.unread
	return tree, nil
}

func (b *branch) moveTo(commit string) {
	b.mu.Lock()
	b.head = commit
	b.mu.Unlock()
}

// documents is an overview, a design under it, and a child design under that,
// the design's text being designBody.
func documents(designBody string, child doctree.Source) []doctree.Source {
	sources := []doctree.Source{
		{ID: "overview", Kind: "overview", Path: "docs/overview.md", Body: "# Overview\n\n[The design](designs/tree.md) says how.\n"},
		{ID: "tree", Kind: "design", Path: "docs/designs/tree.md", Parent: "overview", Body: designBody},
	}
	if child.ID != "" {
		sources = append(sources, child)
	}
	return sources
}

var linksChild = doctree.Source{ID: "links", Kind: "design", Path: "docs/designs/links.md", Parent: "tree", Body: "# Links\n\nWhat was decided.\n"}

func childLinkedCheck() followup.Check {
	return followup.Check{Name: followup.CheckChildLinked, Arguments: map[string]string{followup.ArgParent: "tree", followup.ArgChild: "links"}}
}

func TestTheChildLinkedCheckPassesOnlyWhenNothingIsOwed(t *testing.T) {
	t.Parallel()
	unlinked := "# Tree\n\nNo line for its child.\n"
	linked := "# Tree\n\n[The links design](links.md) says what is owed.\n"
	cases := map[string]struct {
		sources []doctree.Source
		passed  bool
		says    string
	}{
		"the parent does not link to the child": {documents(unlinked, linksChild), false, "does not link to its child links"},
		"the parent links to the child":         {documents(linked, linksChild), true, "tree links to links"},
		"the child was retired":                 {documents(unlinked, doctree.Source{}), true, "no longer in the document tree"},
		"the child moved to another parent": {documents(unlinked, doctree.Source{ID: "links", Kind: "design", Path: "docs/designs/links.md", Parent: "overview", Body: "# Links\n"}),
			true, "names overview as its parent"},
		"the parent left the tree": {[]doctree.Source{{ID: "overview", Kind: "overview", Path: "docs/overview.md", Body: "# Overview\n"}, linksChild},
			false, "tree is not in the document tree"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			target := &branch{root: t.TempDir(), head: "c1", trees: map[string][]doctree.Source{"c1": c.sources}}
			found := (&ChildLinked{Tree: target}).Evaluate(context.Background(), openLinkFollowUp())
			if found.Passed != c.passed || found.CouldNotRun != "" || !strings.Contains(found.Detail, c.says) {
				t.Fatalf("Evaluate() = %+v, want passed %v saying %q", found, c.passed, c.says)
			}
		})
	}
}

// A target branch that cannot be read has not passed the check, and the tree
// is read once for each commit the branch is at, however many follow-ups ask.
func TestTheChildLinkedCheckReadsTheTreeOnceForEachCommit(t *testing.T) {
	t.Parallel()
	target := &branch{root: t.TempDir(), head: "c1", trees: map[string][]doctree.Source{"c1": documents("# Tree\n", linksChild)}}
	check := &ChildLinked{Tree: target}
	for range 3 {
		check.Evaluate(context.Background(), openLinkFollowUp())
	}
	if target.reads != 1 {
		t.Fatalf("the tree was read %d times for one commit, want once", target.reads)
	}
	target.headErr = errors.New("git rev-parse failed")
	found := check.Evaluate(context.Background(), openLinkFollowUp())
	if found.Passed || !strings.Contains(found.CouldNotRun, "git rev-parse failed") {
		t.Fatalf("Evaluate() with an unreadable branch = %+v, want a check that could not be run", found)
	}
}

// A child still on the target branch under a header this build cannot read is
// not gone: the check could not be run, and the follow-up stays open. So is a
// parent's. A child is still said to be gone where the unread file is known to
// be another document.
func TestADocumentWhoseHeaderCannotBeReadIsNotTakenForGone(t *testing.T) {
	t.Parallel()
	unlinked := "# Tree\n\nNo line for its child.\n"
	orphan := []doctree.Source{{ID: "overview", Kind: "overview", Path: "docs/overview.md", Body: "# Overview\n"}, linksChild}
	cases := map[string]struct {
		sources  []doctree.Source
		unreadID string
		open     bool
	}{
		"the child's header":  {documents(unlinked, doctree.Source{}), "links", true},
		"the parent's header": {orphan, "tree", true},
		"no id to be read":    {documents(unlinked, doctree.Source{}), "", true},
		"another document's":  {documents(unlinked, doctree.Source{}), "other", false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store := newStore(t)
			target := &branch{root: t.TempDir(), head: "c1", trees: map[string][]doctree.Source{"c1": c.sources},
				unread: []doctree.UnreadFile{{Path: "docs/designs/unread.md", ID: c.unreadID, Problem: "field added_later not found"}}}
			written, err := store.Add(openLinkFollowUp())
			if err != nil {
				t.Fatal(err)
			}
			runner := &Runner{Store: store, Checks: map[followup.CheckName]Evaluator{followup.CheckChildLinked: &ChildLinked{Tree: target}},
				Tell: &Teller{Reports: &filedReports{}, ProductID: "yoyodyne"}}
			runner.Round(context.Background(), start)
			stored, err := store.Load(written.ID)
			if err != nil || (stored.State == followup.StateOpen) != c.open {
				t.Fatalf("Load() = %+v, %v, want open %v", stored, err, c.open)
			}
			found := (&ChildLinked{Tree: target}).Evaluate(context.Background(), openLinkFollowUp())
			if c.open && (found.Passed || !strings.Contains(found.CouldNotRun, "docs/designs/unread.md")) {
				t.Fatalf("Evaluate() = %+v, want a check that could not be run, naming the file", found)
			}
		})
	}
}

// openLinkFollowUp is the follow-up the harness writes for the link from tree
// to links.
func openLinkFollowUp() followup.FollowUp {
	return followup.FollowUp{
		SchemaVersion: followup.SchemaVersion, Waits: ownership.MoverHarness, Owner: ownership.MoverArchitect,
		About: []followup.Subject{{Kind: followup.SubjectDocument, ID: "tree"}, {Kind: followup.SubjectDocument, ID: "links"}},
		Check: childLinkedCheck(), ReadFrom: &followup.BranchReading{Branch: "main", Commit: "c1"}, BackToOwnerAt: start.Add(24 * time.Hour), ToManagerAt: start.Add(72 * time.Hour),
		Origin: followup.Origin{Kind: followup.OriginHarness}, CreatedAt: start, State: followup.StateOpen,
	}
}

// The parent's line landing on the target branch passes the check at the
// runner's next round, which closes the follow-up and tells nobody, because the
// harness is who waits.
func TestTheParentsLineLandingClosesTheFollowUp(t *testing.T) {
	t.Parallel()
	store := newStore(t)
	target := &branch{root: t.TempDir(), head: "c1", trees: map[string][]doctree.Source{
		"c1": documents("# Tree\n\nNo line yet.\n", linksChild),
		"c2": documents("# Tree\n\n[The links design](links.md) says what is owed.\n", linksChild),
	}}
	reports := &filedReports{}
	runner := &Runner{Store: store, Checks: map[followup.CheckName]Evaluator{followup.CheckChildLinked: &ChildLinked{Tree: target}},
		Tell: &Teller{Reports: reports, ProductID: "yoyodyne"}}
	written, err := store.Add(openLinkFollowUp())
	if err != nil {
		t.Fatalf("Add() error = %v", err)
	}
	if round := runner.Round(context.Background(), start); len(round.Passed) != 0 || len(round.Problems) != 0 {
		t.Fatalf("first round = %+v, want the check not passed", round)
	}
	target.moveTo("c2")
	round := runner.Round(context.Background(), start.Add(DefaultInterval))
	if len(round.Passed) != 1 || round.Passed[0].ID != written.ID || round.Told != 0 || len(round.Problems) != 0 {
		t.Fatalf("round after the line landed = %+v, want the follow-up passed and nobody told", round)
	}
	stored, err := store.Load(written.ID)
	if err != nil || stored.State != followup.StatePassed {
		t.Fatalf("Load() = %+v, %v, want it passed", stored, err)
	}
	if len(reports.filed) != 0 {
		t.Fatalf("reports = %+v, want none: the harness waits on it", reports.filed)
	}
}

// Nothing is judged from a target branch that does not hold the landing the
// link was found missing at, whether its tree lacks the child, places it under
// another parent, or links to it.
func TestTheChildLinkedCheckJudgesNothingFromABranchBehindTheLanding(t *testing.T) {
	t.Parallel()
	moved := linksChild
	moved.Parent = "overview"
	for name, sources := range map[string][]doctree.Source{
		"no child yet":              documents("# Tree\n", doctree.Source{}),
		"the child's former parent": documents("# Tree\n", moved),
		"a link since dropped":      documents("# Tree\n\n[The links design](links.md) says.\n", linksChild),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			target := &branch{root: t.TempDir(), head: "c0", trees: map[string][]doctree.Source{"c0": sources, "c1": documents("# Tree\n", linksChild)}, behind: map[string]bool{"c0": true}}
			check := &ChildLinked{Tree: target}
			if found := check.Evaluate(context.Background(), openLinkFollowUp()); found.Passed || !strings.Contains(found.CouldNotRun, "main in the main checkout is at c0, which does not hold c1") {
				t.Fatalf("Evaluate() = %+v, want a check that could not be run", found)
			}
			target.moveTo("c1")
			if found := check.Evaluate(context.Background(), openLinkFollowUp()); found.Passed || found.CouldNotRun != "" {
				t.Fatalf("Evaluate() once caught up = %+v, want the link still missing", found)
			}
		})
	}
}
