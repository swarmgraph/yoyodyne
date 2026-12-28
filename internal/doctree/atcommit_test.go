package doctree

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// commitFixture commits the fixture's files to a repository at its root and
// returns the commit.
func commitFixture(t *testing.T, f *fixture, run func(args ...string)) string {
	t.Helper()
	for relative, content := range f.files {
		writeFile(t, f.root, relative, content)
	}
	run("add", "-A")
	run("commit", "-q", "-m", "documents")
	return revision(t, f.root, "HEAD")
}

func treeAt(f *fixture) AtCommit {
	return AtCommit{
		Git:     doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: f.root},
		Root:    f.root,
		Folders: []string{"docs/designs", "docs/decisions", "docs/parts", "docs/guides"},
		Files:   []string{"docs/overview.md"},
	}
}

// The missing links are read from the commit named, not from the checkout: a
// child committed under a parent that does not link to it is one, the commit
// before it has none, and a file only in the checkout counts for nothing. A
// directory index and a file in the history folder are not documents.
func TestMissingLinksAreReadAtTheCommitNamed(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	run := gitRepository(t, f.root)
	f.files["docs/designs/README.md"] = "# Designs\n\nThe designs are filed here.\n"
	linked := commitFixture(t, f, run)

	f.put("docs/designs/second.md", "second", "design", "merge-queue", nil, "Another decision.\n")
	unlinked := commitFixture(t, f, run)
	// Only in the checkout: a third child, which no commit holds.
	f.put("docs/designs/third.md", "third", "design", "merge-queue", nil, "Not committed.\n")
	writeFile(t, f.root, "docs/designs/third.md", f.files["docs/designs/third.md"])

	at := treeAt(f)
	ctx := context.Background()
	none, err := at.MissingLinks(ctx, linked)
	if err != nil {
		t.Fatalf("MissingLinks(%s) error = %v", linked, err)
	}
	if len(none) != 0 {
		t.Fatalf("MissingLinks(%s) = %+v, want none: every parent links to its child there", linked, none)
	}
	missing, err := at.MissingLinks(ctx, unlinked)
	if err != nil {
		t.Fatalf("MissingLinks(%s) error = %v", unlinked, err)
	}
	want := []MissingLink{{Parent: "merge-queue", ParentKind: "part", ParentPath: "docs/parts/merge-queue.md", Child: "second", ChildTitle: "second", ChildPath: "docs/designs/second.md"}}
	if !reflect.DeepEqual(missing, want) {
		t.Fatalf("MissingLinks(%s) = %+v, want %+v", unlinked, missing, want)
	}
	run("checkout", "-q", "-b", "elsewhere", linked)
	if commit, err := at.BranchCommit(ctx, "main"); err != nil || commit != unlinked {
		t.Fatalf("BranchCommit(main) from another branch = %q, %v, want %q", commit, err, unlinked)
	}
	if branch, err := at.CurrentBranch(ctx); err != nil || branch != "elsewhere" {
		t.Fatalf("CurrentBranch() = %q, %v, want elsewhere", branch, err)
	}
	if _, err := at.BranchCommit(ctx, "gone"); err == nil {
		t.Fatal("BranchCommit() of a branch the repository does not have returned no error")
	}
	run("checkout", "-q", "--detach")
	if branch, err := at.CurrentBranch(ctx); err == nil {
		t.Fatalf("CurrentBranch() on no branch = %q, want an error", branch)
	}
	for landed, want := range map[string]bool{linked: true, "0123456789abcdef0123456789abcdef01234567": false} {
		if holds, err := at.Holds(ctx, unlinked, landed); err != nil || holds != want {
			t.Fatalf("Holds(%s, %s) = %v, %v, want %v", unlinked, landed, holds, err, want)
		}
	}
	if holds, err := at.Holds(ctx, linked, unlinked); err != nil || holds {
		t.Fatalf("Holds() of a later landing = %v, %v, want false", holds, err)
	}
}

// A parent's line naming the child ends the missing link; the tree read at
// that commit finds the parent linking to the child's file.
func TestAParentsLineEndsItsMissingLink(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	run := gitRepository(t, f.root)
	f.put("docs/designs/second.md", "second", "design", "merge-queue", nil, "Another decision.\n")
	commitFixture(t, f, run)
	f.put("docs/parts/merge-queue.md", "merge-queue", "part", "overview", []string{"internal/queue"},
		partBody("[The queue design](../designs/queue.md) says why.\n[The second design](../designs/second.md) says more.\n"))
	fixed := commitFixture(t, f, run)

	tree, err := treeAt(f).Tree(context.Background(), fixed)
	if err != nil {
		t.Fatalf("Tree() error = %v", err)
	}
	if missing := tree.MissingLinks(); len(missing) != 0 {
		t.Fatalf("MissingLinks() = %+v, want none once the parent links to the child", missing)
	}
	parent, found := tree.Find("merge-queue")
	if !found || !parent.LinksTo("docs/designs/second.md") {
		t.Fatalf("Find(merge-queue) = %+v, %v, want a parent linking to docs/designs/second.md", parent, found)
	}
}

// A commit that cannot be read is an error, never an empty tree, which would
// read as every owed link having been added.
func TestACommitThatCannotBeReadIsAnError(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	gitRepository(t, f.root)
	if _, err := treeAt(f).MissingLinks(context.Background(), "0123456789abcdef0123456789abcdef01234567"); err == nil {
		t.Fatal("MissingLinks() of a commit the repository does not hold returned no error")
	}
}

// A child saved with Windows line endings is read as any other: its parent is
// said to miss it, and every other document is still read.
func TestADocumentWithWindowsLineEndingsIsInTheTree(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	run := gitRepository(t, f.root)
	f.files["docs/designs/README.md"] = "# Designs\r\n\r\nThe designs are filed here.\r\n"
	f.put("docs/designs/second.md", "second", "design", "merge-queue", nil, "Another decision.\n")
	f.files["docs/designs/second.md"] = strings.ReplaceAll(f.files["docs/designs/second.md"], "\n", "\r\n")
	missing, err := treeAt(f).MissingLinks(context.Background(), commitFixture(t, f, run))
	if err != nil || len(missing) != 1 || missing[0].Parent != "merge-queue" || missing[0].Child != "second" {
		t.Fatalf("MissingLinks() = %+v, %v, want the parent's link to second", missing, err)
	}
}

// A file whose header this build cannot read is named, not taken for a document
// that is gone, and what is missing elsewhere is still found. A file with no
// header is no document.
func TestAFileWhoseHeaderCannotBeReadIsNamed(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	run := gitRepository(t, f.root)
	f.files["docs/designs/README.md"] = "# Designs\n"
	f.put("docs/designs/second.md", "second", "design", "merge-queue", nil, "Another decision.\n")
	f.put("docs/designs/newer.md", "newer-id", "design", "merge-queue", nil, "A decision.\n")
	f.files["docs/designs/newer.md"] = strings.Replace(f.files["docs/designs/newer.md"], "---\n", "---\nadded_by_a_newer_build: yes\n", 1)
	f.files["docs/designs/unnamed.md"] = "---\nlayout: page\n---\nWords.\n"
	tree, err := treeAt(f).Tree(context.Background(), commitFixture(t, f, run))
	if err != nil {
		t.Fatal(err)
	}
	if missing := tree.MissingLinks(); len(missing) != 1 || missing[0].Child != "second" {
		t.Fatalf("MissingLinks() = %+v, want only the one to second", missing)
	}
	if len(tree.Unread) != 2 {
		t.Fatalf("Unread = %+v, want the two files whose headers could not be read", tree.Unread)
	}
	for id, file := range map[string]string{"newer-id": "docs/designs/newer.md", "unnamed": "docs/designs/unnamed.md"} {
		if unread, may := tree.MayBe(id); !may || unread.Path != file || unread.Problem == "" {
			t.Fatalf("MayBe(%s) = %+v, %v, want %s", id, unread, may, file)
		}
	}
	if unread, may := tree.MayBe("retired-long-ago"); may {
		t.Fatalf("MayBe(retired-long-ago) = %+v, want none: both files are known to be other documents", unread)
	}

	f.files["docs/designs/broken.md"] = "---\nid: [\n---\nWords.\n"
	tree, err = treeAt(f).Tree(context.Background(), commitFixture(t, f, run))
	if err != nil {
		t.Fatal(err)
	}
	if unread, may := tree.MayBe("retired-long-ago"); !may || unread.Path != "docs/designs/broken.md" {
		t.Fatalf("MayBe() = %+v, %v, want the file that may be any document", unread, may)
	}
}
