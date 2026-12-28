package readmodel

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
)

// The tree page's reading: every document in the tree with its level, its
// limit and its size below the header as the target branch holds it at the
// reading's commit, never as the checkout holds it; which documents due can
// be worked now by the open epics; and the page for one document read at that
// same commit.
func TestReadDesignDocumentsDrawsTheTreeAtTheReadingsCommit(t *testing.T) {
	t.Parallel()

	repository := t.TempDir()
	state, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	write := func(name, content string) {
		full := filepath.Join(repository, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	designDocumentsGit(t, repository, day, "init", "-q", "-b", "main")
	write("internal/queue/order.go", "one\n")
	write("internal/lease/lease.go", "one\n")
	write("docs/overview.md", "---\nid: overview\n---\n# Yoyodyne\n\nThe overview.\n")
	write("docs/parts/queue.md", "---\nid: queue\nparent: overview\n---\n# The queue\n\nPart of: overview\n")
	write("docs/designs/order.md", "---\nid: order\nparent: queue\n---\n"+strings.Repeat("x", 100)+"\n")
	write("docs/designs/lease.md", "---\nid: lease\n---\nthe lease\n")
	designDocumentsGit(t, repository, day, "add", "-A")
	designDocumentsGit(t, repository, day, "commit", "-q", "-m", "start")
	checked := designDocumentsGit(t, repository, day, "rev-parse", "HEAD")
	write("internal/queue/order.go", "two\n")
	write("internal/lease/lease.go", "two\n")
	designDocumentsGit(t, repository, day.Add(time.Hour), "commit", "-q", "-am", "change the code")
	head := designDocumentsGit(t, repository, day, "rev-parse", "HEAD")
	// The checkout holds a longer design than the target branch does; the tree
	// reads the branch.
	write("docs/designs/order.md", "---\nid: order\nparent: queue\n---\n"+strings.Repeat("y", 900)+"\n")

	documents := []doccoverage.Document{
		{ID: "overview", Title: "Yoyodyne", Kind: "overview", Path: "docs/overview.md"},
		{ID: "queue", Title: "The queue", Kind: "part", Path: "docs/parts/queue.md", Parent: "overview", Covers: []string{"internal/queue"}, CheckedAt: checked},
		{ID: "order", Title: "The order", Kind: "design", Path: "docs/designs/order.md", Parent: "queue", Built: "built", Covers: []string{"internal/queue"}, CheckedAt: checked},
		{ID: "lease", Title: "The lease", Kind: "design", Path: "docs/designs/lease.md", Built: "built", Covers: []string{"internal/lease"}, CheckedAt: checked},
		{ID: "missing", Title: "Not on the branch", Kind: "design", Path: "docs/designs/missing.md", Built: "proposed"},
		{ID: "an-invariant", Title: "An invariant", Kind: doccoverage.KindInvariant, Path: "docs/decisions/invariants/an-invariant.md"},
	}
	// Epic mode is on, and an open member touches the queue's code alone.
	scope := maystart.Scope{On: true, Epics: []maystart.ScopeEpic{{ID: "epic", Members: []maystart.ScopeMember{{ID: "epic.1", Touches: []string{"internal/queue/order.go"}}}}}}
	for _, copied := range []string{state, ""} {
		reading, err := ReadDesignDocuments(context.Background(), DesignDocumentSources{
			Documents: func() ([]doccoverage.Document, error) { return documents, nil },
			Git:       doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository},
			StateRoot: copied,
			Tree:      true,
			Scope:     func(context.Context) (maystart.Scope, error) { return scope, nil },
			Now:       func() time.Time { return day.Add(48 * time.Hour) },
		})
		if err != nil {
			t.Fatalf("ReadDesignDocuments(state %q) error = %v", copied, err)
		}
		if copied != "" && reading.LinkProblem != "" {
			t.Fatalf("a document the branch does not hold cost the Open links: %s", reading.LinkProblem)
		}
		if reading.Overview != "overview" || len(reading.Tree) != 5 {
			t.Fatalf("tree = %#v, overview %q; want every document but the invariant", reading.Tree, reading.Overview)
		}
		byID := map[string]TreeDocument{}
		for _, line := range reading.Tree {
			byID[line.ID] = line
		}
		for id, want := range map[string]struct{ level, limit, bytes int }{
			"overview": {0, 12 << 10, len("# Yoyodyne\n\nThe overview.")},
			"queue":    {1, 16 << 10, len("# The queue\n\nPart of: overview")},
			"order":    {2, 60 << 10, 100},
			"lease":    {2, 60 << 10, len("the lease")},
		} {
			line := byID[id]
			if line.Level != want.level || line.Limit != want.limit || line.Bytes != want.bytes || line.Address != "/documents/"+id || line.SizeProblem != "" {
				t.Fatalf("state %q: %s = %#v, want level %d, limit %d, %d bytes", copied, id, line, want.level, want.limit, want.bytes)
			}
		}
		if missing := byID["missing"]; missing.Bytes != -1 || missing.SizeProblem == "" {
			t.Fatalf("a document Git does not hold at the commit: %#v", missing)
		}
		// Three documents are due; the two covering the queue's code are inside
		// the open epic, and the lease waits until epic mode ends.
		if !reading.EpicMode || reading.WorkableNow != 2 || reading.WaitingForEpics != 1 || reading.ScopeProblem != "" {
			t.Fatalf("state %q: epic mode %v, workable %d, waiting %d, problem %q", copied, reading.EpicMode, reading.WorkableNow, reading.WaitingForEpics, reading.ScopeProblem)
		}
		for _, document := range reading.Documents {
			if want := document.ID != "lease"; document.WorkableNow != want {
				t.Fatalf("state %q: %s can be worked now: %v, want %v", copied, document.ID, document.WorkableNow, want)
			}
			// The held one carries its label and how it is released (decision 16).
			if held := document.ID == "lease"; (document.HeldSays != "") != held ||
				held && (!strings.Contains(document.HeldSays, "held until epic mode ends") || !strings.Contains(document.HeldSays, "`yoyo document update lease`")) {
				t.Fatalf("state %q: %s says %q", copied, document.ID, document.HeldSays)
			}
		}
		// The held documents are counted apart with their sizes.
		if want := len("# The queue\n\nPart of: overview") + 100; reading.WorkableBytes != want || reading.HeldBytes != len("the lease") {
			t.Fatalf("state %q: sizes workable %d, held %d; want %d and %d", copied, reading.WorkableBytes, reading.HeldBytes, want, len("the lease"))
		}
		// Each branch's held count is worked out here: the lease names no
		// parent, so it is held in the branch of documents not placed yet.
		if reading.UnplacedHeld != 1 || byID["lease"].HeldBelow != 1 || byID["overview"].HeldBelow != 0 || byID["queue"].HeldBelow != 0 {
			t.Fatalf("state %q: held counts: not placed %d, lease %d, overview %d, queue %d", copied, reading.UnplacedHeld, byID["lease"].HeldBelow, byID["overview"].HeldBelow, byID["queue"].HeldBelow)
		}
		// So is how many documents sit directly under each one.
		if byID["overview"].DirectlyUnderSays != "1 document directly under it" || byID["queue"].DirectlyUnder != 1 || byID["order"].DirectlyUnderSays != "" || reading.UnplacedUnderSays != "2 documents directly under it" {
			t.Fatalf("state %q: documents directly under each: %#v, not placed %q", copied, byID, reading.UnplacedUnderSays)
		}
		if line := reading.Line(); !strings.Contains(line, "2 can be worked now and 1 is held until epic mode ends, because no open epic covers it") ||
			!strings.Contains(line, "`yoyo document update <name>`") ||
			!strings.Contains(line, "`yoyo document due` names it with why, and the Design Documents page marks it") {
			t.Fatalf("state %q: the status line does not count the held document apart: %s", copied, line)
		}

		// The page for one document reads the same commit, from Git.
		git := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository}
		page, err := ReadDocumentPage(context.Background(), reading, "order", git.Show)
		if err != nil || page.Commit != head || page.Header != "id: order\nparent: queue" || page.Text != strings.Repeat("x", 100)+"\n" {
			t.Fatalf("the page for one document = %#v, %v", page, err)
		}
		// It carries the text's passages, by the one rule for passages.
		if want := artifact.Passages(artifact.Kind(page.Kind), page.Text); len(page.Passages) != 1 || !reflect.DeepEqual(page.Passages, want) || page.Passages[0].Address != "top/1" {
			t.Fatalf("the page's passages = %#v, want %#v", page.Passages, want)
		}
		// It carries every document in the tree by its path, the list the
		// page resolves the text's links against, and nothing outside the tree.
		paths := map[string]DocumentPath{}
		for _, document := range page.Documents {
			paths[document.Path] = document
		}
		if len(page.Documents) != len(reading.Tree) {
			t.Fatalf("the page names %d documents; the tree holds %d", len(page.Documents), len(reading.Tree))
		}
		for _, line := range reading.Tree {
			if got := paths[line.Path]; got.ID != line.ID || got.Address != "/documents/"+line.ID {
				t.Fatalf("the page names %s as %#v", line.Path, got)
			}
		}
		if _, err := ReadDocumentPage(context.Background(), reading, "an-invariant", git.Show); !errors.Is(err, ErrNoSuchDocument) {
			t.Fatalf("a document outside the tree: %v, want ErrNoSuchDocument", err)
		}
	}

	// The open epics that cannot be read cost only the split, and say why.
	reading, err := ReadDesignDocuments(context.Background(), DesignDocumentSources{
		Documents: func() ([]doccoverage.Document, error) { return documents, nil },
		Git:       doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository},
		Scope: func(context.Context) (maystart.Scope, error) {
			return maystart.Scope{}, errors.New("the tracker did not answer")
		},
	})
	if err != nil || reading.EpicMode || reading.WorkableNow != 3 || !strings.Contains(reading.ScopeProblem, "the tracker did not answer") || reading.Tree != nil {
		t.Fatalf("with the open epics unreadable and no tree asked for: %#v, %v", reading, err)
	}
}

// The page for one document names its parent: a link to the parent's page,
// by its title, for every kind in the tree, guides and part descriptions
// among them; plain words for the overview, which has none; and plain words,
// with no address, for a document that records no parent or one the tree
// does not hold.
func TestTheDocumentPageNamesItsParent(t *testing.T) {
	t.Parallel()

	reading := DesignDocuments{Commit: "abc", Overview: "overview", Tree: []TreeDocument{
		{ID: "overview", Title: "Yoyodyne", Kind: "overview", Path: "docs/overview.md", Address: DocumentAddress("overview")},
		{ID: "dashboard", Title: "Dashboard", Kind: "part", Path: "docs/parts/dashboard.md", Parent: "overview", Address: DocumentAddress("dashboard")},
		{ID: "running", Title: "Running the dashboard", Kind: "guide", Path: "docs/guides/running.md", Parent: "dashboard", Address: DocumentAddress("running")},
		{ID: "pass", Title: "", Kind: "design", Path: "docs/designs/pass.md", Parent: "running", Address: DocumentAddress("pass")},
		{ID: "stray", Title: "A stray", Kind: "design", Path: "docs/designs/stray.md", Parent: "gone", Address: DocumentAddress("stray")},
		{ID: "child", Title: "Child", Kind: "design", Path: "docs/designs/child.md", Parent: "pass", Address: DocumentAddress("child")},
		{ID: "loose", Title: "Loose", Kind: "design", Path: "docs/designs/loose.md", Address: DocumentAddress("loose")},
	}}
	read := func(context.Context, string, string) ([]byte, error) { return []byte("---\nid: x\n---\n# X\n"), nil }
	parent := func(id string) DocumentParent {
		t.Helper()
		page, err := ReadDocumentPage(context.Background(), reading, id, read)
		if err != nil {
			t.Fatalf("ReadDocumentPage(%s) error = %v", id, err)
		}
		return page.Parent
	}

	for id, want := range map[string]DocumentParent{
		"dashboard": {ID: "overview", Title: "Yoyodyne", Address: "/documents/overview"},
		"running":   {ID: "dashboard", Title: "Dashboard", Address: "/documents/dashboard"},
		"pass":      {ID: "running", Title: "Running the dashboard", Address: "/documents/running"},
		// A parent with no title is linked by its id.
		"child": {ID: "pass", Title: "pass", Address: "/documents/pass"},
	} {
		if got := parent(id); got != want {
			t.Fatalf("%s's parent = %#v, want %#v", id, got, want)
		}
	}
	if got := parent("stray"); got.Address != "" || got.ID != "gone" ||
		got.Says != "This document records gone as its parent, but no document in the tree is recorded under that id at this commit, so there is no page to link to." {
		t.Fatalf("a parent the tree does not hold = %#v", got)
	}
	if got := parent("overview"); got.Address != "" || got.Says != "This is the overview, the top of the document tree, so it has no parent." {
		t.Fatalf("the overview's parent = %#v", got)
	}
	if got := parent("loose"); got.Address != "" || got.Says != "This document records no parent, so it is not placed in the document tree yet." {
		t.Fatalf("a document that records no parent = %#v", got)
	}
}

func TestValidDocumentIDRefusesWhatNoDocumentIsNamed(t *testing.T) {
	t.Parallel()
	for id, want := range map[string]bool{
		"documents-pass": true, "v1-goals": true, "yoyodyne-ifd.122": true,
		"": false, "..": false, "a/b": false, "../secret": false, "a..b": false, "-x": false, "a b": false,
	} {
		if got := ValidDocumentID(id); got != want {
			t.Fatalf("ValidDocumentID(%q) = %v, want %v", id, got, want)
		}
	}
}
