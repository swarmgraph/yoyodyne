package orchestrator

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var childLinksAt = time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)

// linkTree is the target branch's missing links, by commit.
type linkTree struct {
	mu      sync.Mutex
	head    string
	missing map[string][]doctree.MissingLink
}

func (l *linkTree) Head(context.Context) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.head, nil
}

func (l *linkTree) MissingLinks(_ context.Context, commit string) ([]doctree.MissingLink, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.missing[commit], nil
}

var (
	designMissesChild = doctree.MissingLink{Parent: "document-tree-for-every-project", ParentKind: "design", ParentPath: "docs/designs/document-tree-for-every-project.md",
		Child: "missing-child-links-reach-their-owner", ChildPath: "docs/designs/missing-child-links-reach-their-owner.md"}
	briefMissesChild = doctree.MissingLink{Parent: "brief", ParentKind: "brief", ParentPath: "docs/product/brief.md",
		Child: "writing-goals", ChildPath: "docs/product/goals/writing-goals.md"}
)

func newChildLinks(t *testing.T, tree *linkTree) (*ChildLinkFollowUps, *runstate.FollowUpStore) {
	t.Helper()
	store, err := runstate.NewFollowUpStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	return &ChildLinkFollowUps{FollowUps: store, Tree: tree, Now: func() time.Time { return childLinksAt }}, store
}

func landedDocument(commit string) runstate.State {
	return runstate.State{RunID: "run-document", Status: runstate.StatusSucceeded, Document: &runstate.DocumentPublication{},
		Integration: &runstate.Integration{TargetBranch: "main", SourceCommit: commit, TargetCommit: commit}}
}

func kept(t *testing.T, store *runstate.FollowUpStore) []followup.FollowUp {
	t.Helper()
	all, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// A child landing under a parent that does not link to it writes exactly one
// follow-up, owned by the parent's owner, waited on by the harness, with the
// child-linked check and the deadlines for priority 2 and lower. Landing again
// writes no second one.
func TestAChildLandingUnderAParentThatDoesNotLinkToItWritesOneFollowUp(t *testing.T) {
	t.Parallel()
	tree := &linkTree{missing: map[string][]doctree.MissingLink{"c1": {designMissesChild}, "c2": {designMissesChild}}}
	links, store := newChildLinks(t, tree)
	written, err := links.DocumentLanded(context.Background(), landedDocument("c1"))
	if err != nil || len(written.Written) != 1 {
		t.Fatalf("DocumentLanded() = %+v, %v, want one follow-up written", written, err)
	}
	all := kept(t, store)
	if len(all) != 1 {
		t.Fatalf("kept %d follow-ups, want 1", len(all))
	}
	got := all[0]
	if got.Owner != ownership.MoverArchitect || got.Waits != ownership.MoverHarness || got.Origin.Kind != followup.OriginHarness || got.State != followup.StateOpen {
		t.Fatalf("follow-up = %+v, want it owned by the architect, waited on by the harness, written by the harness, open", got)
	}
	if got.Check.Name != followup.CheckChildLinked || got.Check.Arguments[followup.ArgParent] != designMissesChild.Parent || got.Check.Arguments[followup.ArgChild] != designMissesChild.Child {
		t.Fatalf("check = %+v, want child-linked naming the parent and the child", got.Check)
	}
	if !got.BackToOwnerAt.Equal(childLinksAt.Add(24*time.Hour)) || !got.ToManagerAt.Equal(childLinksAt.Add(72*time.Hour)) {
		t.Fatalf("deadlines = %s and %s, want a day and three days after %s", got.BackToOwnerAt, got.ToManagerAt, childLinksAt)
	}
	if len(got.Blocks.Items) != 0 || got.Blocks.HoldsIntake || got.Blocks.EmptiesEveryDeveloperSlot {
		t.Fatalf("blocks = %+v, want nothing held back", got.Blocks)
	}

	again, err := links.DocumentLanded(context.Background(), landedDocument("c2"))
	if err != nil || len(again.Written) != 0 || len(kept(t, store)) != 1 {
		t.Fatalf("landing again = %+v, %v with %d kept, want no second follow-up", again, err, len(kept(t, store)))
	}
}

// A parent that already links to the child gets none, and a run that landed
// no document, or one in a companion intent repository, reads nothing.
func TestALandingWithNothingMissingWritesNoFollowUp(t *testing.T) {
	t.Parallel()
	tree := &linkTree{missing: map[string][]doctree.MissingLink{"c1": nil, "c2": {designMissesChild}}}
	links, store := newChildLinks(t, tree)
	if written, err := links.DocumentLanded(context.Background(), landedDocument("c1")); err != nil || len(written.Written) != 0 {
		t.Fatalf("DocumentLanded() at a commit missing nothing = %+v, %v", written, err)
	}
	code := landedDocument("c2")
	code.Document = nil
	intent := landedDocument("c2")
	intent.Repository = runstate.RepositoryIntent
	stopped := landedDocument("c2")
	stopped.Status = runstate.StatusFailed
	for _, state := range []runstate.State{code, intent, stopped} {
		if written, err := links.DocumentLanded(context.Background(), state); err != nil || len(written.Written) != 0 {
			t.Fatalf("DocumentLanded(%+v) = %+v, %v, want nothing written", state, written, err)
		}
	}
	if len(kept(t, store)) != 0 {
		t.Fatalf("kept %d follow-ups, want none", len(kept(t, store)))
	}
	var nobody *ChildLinkFollowUps
	if written, err := nobody.DocumentLanded(context.Background(), landedDocument("c2")); err != nil || len(written.Written) != 0 {
		t.Fatalf("a harness with no writer = %+v, %v", written, err)
	}
}

// The owner is the role that owns the parent's kind of document: the brief's
// is the Lead Product Manager.
func TestALinkTheBriefMissesIsTheLeadProductManagers(t *testing.T) {
	t.Parallel()
	tree := &linkTree{missing: map[string][]doctree.MissingLink{"c1": {briefMissesChild}}}
	links, store := newChildLinks(t, tree)
	if _, err := links.Landed(context.Background(), "c1"); err != nil {
		t.Fatal(err)
	}
	all := kept(t, store)
	if len(all) != 1 || all[0].Owner != ownership.MoverProductManager {
		t.Fatalf("kept = %+v, want one follow-up owned by the Lead Product Manager", all)
	}
}

// The pass as a session starts writes one follow-up for each link missing at
// the target branch's commit, dated at that start. A later start writes none
// for a link that already had one, even one its owner closed; a later landing
// still finding it missing writes it again.
func TestTheStartPassWritesOneFollowUpForEachLinkMissing(t *testing.T) {
	t.Parallel()
	tree := &linkTree{head: "c1", missing: map[string][]doctree.MissingLink{"c1": {designMissesChild, briefMissesChild}}}
	links, store := newChildLinks(t, tree)
	written, err := links.AtStart(context.Background())
	if err != nil || len(written.Written) != 2 {
		t.Fatalf("AtStart() = %+v, %v, want two follow-ups", written, err)
	}
	for _, standing := range kept(t, store) {
		if !standing.CreatedAt.Equal(childLinksAt) || !standing.BackToOwnerAt.Equal(childLinksAt.Add(24*time.Hour)) {
			t.Fatalf("follow-up %s written at %s, first deadline %s, want dated at the start %s", standing.ID, standing.CreatedAt, standing.BackToOwnerAt, childLinksAt)
		}
	}
	if !strings.Contains(written.Says(), "wrote 2 follow-ups") {
		t.Fatalf("Says() = %q", written.Says())
	}
	closed := kept(t, store)[0]
	if _, err := store.Close(closed.ID, followup.ClosedByOwner, "the child is being retired", childLinksAt); err != nil {
		t.Fatal(err)
	}
	if again, err := links.AtStart(context.Background()); err != nil || len(again.Written) != 0 {
		t.Fatalf("a second start = %+v, %v, want nothing written", again, err)
	}
	landed, err := links.Landed(context.Background(), "c1")
	if err != nil || len(landed.Written) != 1 || landed.Written[0].Check.Arguments[followup.ArgChild] != closed.Check.Arguments[followup.ArgChild] {
		t.Fatalf("a landing still finding the closed link missing = %+v, %v, want it written again", landed, err)
	}
}

// A document entry the merge queue lands writes its follow-ups as its landing
// is recorded on the run.
func TestADocumentLandingThroughTheMergeQueueWritesItsFollowUps(t *testing.T) {
	t.Parallel()
	landedAt := strings.Repeat("c", 40)
	tree := &linkTree{missing: map[string][]doctree.MissingLink{landedAt: {designMissesChild}}}
	links, store := newChildLinks(t, tree)
	runID, _ := runstate.NewRunID()
	run := &recordingRun{admittedRun: &admittedRun{state: runstate.State{RunID: runID, WorkItemID: "yoyodyne-document", Status: runstate.StatusSucceeded, Document: &runstate.DocumentPublication{}}}}
	entry := runstate.MergeQueueEntry{RunID: runID, WorkItemID: "yoyodyne-document", TargetBranch: "main", ApprovedHead: strings.Repeat("a", 40)}
	landed := runstate.MergeQueueCompletion{Path: runstate.MergeQueueLandLocally, TargetBase: strings.Repeat("b", 40), Landed: landedAt}
	if err := (MergeQueueRunCompletion{Store: run, ChildLinks: links}).RecordRun(context.Background(), entry, landed, nil); err != nil {
		t.Fatal(err)
	}
	if all := kept(t, store); len(all) != 1 || all[0].Check.Arguments[followup.ArgChild] != designMissesChild.Child {
		t.Fatalf("kept = %+v, want the one follow-up for the missing link", all)
	}
}
