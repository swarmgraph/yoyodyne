package doctree

// The tree as one commit holds it, and the links its parents are missing.
//
// A parent that does not link down to a child is reported and never failed
// (docs/designs/document-tree-for-every-project.md, decision 4). What makes it
// somebody's work is a follow-up owned by the parent's owner
// (docs/designs/missing-child-links-reach-their-owner.md, decision 2), and
// both the landing that writes one and the check that ends one read the tree
// on the target branch at one commit, not the files in a checkout. So the
// documents are read here from Git: every file the commit holds in the folders
// documents are filed in, each header read as the store reads it
// (artifact.ParseDocument), and the tree built from those texts as the
// dashboard's is (FromSources).

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
)

// CommitFiles is how a commit's files are read. It is satisfied by
// doccoverage.Git.
type CommitFiles interface {
	// CurrentBranch is the branch the primary checkout is on, BranchCommit the
	// commit a branch is at wherever the checkout is, and OnBranch whether head
	// holds commit.
	CurrentBranch(ctx context.Context) (string, error)
	BranchCommit(ctx context.Context, branch string) (string, error)
	OnBranch(ctx context.Context, commit, head string) (bool, error)
	TrackedFiles(ctx context.Context, commit string) ([]string, error)
	ShowAll(ctx context.Context, commit string, paths []string) (map[string][]byte, error)
}

// AtCommit reads the tree as a commit holds it.
type AtCommit struct {
	Git CommitFiles
	// Root is the repository the documents' links are resolved in.
	Root string
	// Folders are the repository folders documents are filed in, and Files the
	// documents filed outside every folder, such as the overview.
	Folders []string
	Files   []string
}

// CurrentBranch is the target branch of what the harness starts now, by name:
// the branch the primary checkout is on.
func (a AtCommit) CurrentBranch(ctx context.Context) (string, error) {
	return a.Git.CurrentBranch(ctx)
}

// BranchCommit is the commit the named branch is at.
func (a AtCommit) BranchCommit(ctx context.Context, branch string) (string, error) {
	return a.Git.BranchCommit(ctx, branch)
}

// Holds reports whether commit's history holds landed. A landed commit this
// repository does not have yet is not held.
func (a AtCommit) Holds(ctx context.Context, commit, landed string) (bool, error) {
	return a.Git.OnBranch(ctx, landed, commit)
}

// Tree is the tree commit holds: every document in force in the folders and
// files named, outside the history folder. A Markdown file with no header, such
// as a directory index, is not one. A file whose header this build cannot read
// is named in the tree's Unread, so one such file stops nothing said of the
// others and is never taken for a document that is gone. A commit
// that cannot be read is an error, never an empty tree, because an empty tree
// would read as every link owed having been added.
func (a AtCommit) Tree(ctx context.Context, commit string) (Tree, error) {
	if strings.TrimSpace(commit) == "" {
		return Tree{}, fmt.Errorf("no commit was named to read the document tree at")
	}
	tracked, err := a.Git.TrackedFiles(ctx, commit)
	if err != nil {
		return Tree{}, fmt.Errorf("list the files at %s: %w", commit, err)
	}
	var wanted []string
	for _, file := range tracked {
		if a.holds(file) {
			wanted = append(wanted, file)
		}
	}
	contents, err := a.Git.ShowAll(ctx, commit, wanted)
	if err != nil {
		return Tree{}, fmt.Errorf("read the documents at %s: %w", commit, err)
	}
	var sources []Source
	var unread []UnreadFile
	for _, file := range wanted {
		content, found := contents[file]
		if !found {
			unread = append(unread, UnreadFile{Path: file, Problem: "Git lists it and did not return it"})
			continue
		}
		recorded, err := artifact.ParseDocument(content)
		if errors.Is(err, artifact.ErrNoHeader) {
			continue
		}
		if err != nil {
			unread = append(unread, unreadFile(file, content, err))
			continue
		}
		if !recorded.InForce() {
			continue
		}
		body, err := artifact.DocumentBody(content)
		if err != nil {
			unread = append(unread, unreadFile(file, content, err))
			continue
		}
		sources = append(sources, Source{
			ID: recorded.ID, Title: recorded.Title, Kind: string(recorded.Kind), Path: file,
			Parent: recorded.Parent, Built: string(recorded.Built), Covers: recorded.Covers, Body: body,
		})
	}
	tree := FromSources(a.Root, sources)
	tree.Unread = unread
	return tree, nil
}

// Document is one file as commit holds it.
func (a AtCommit) Document(ctx context.Context, commit, file string) ([]byte, error) {
	contents, err := a.Git.ShowAll(ctx, commit, []string{file})
	if err != nil {
		return nil, fmt.Errorf("read %s at %s: %w", file, commit, err)
	}
	content, found := contents[file]
	if !found {
		return nil, fmt.Errorf("%s does not hold %s", commit, file)
	}
	return content, nil
}

// UnreadFile is a file that could not be read as a document and may be one.
type UnreadFile struct {
	Path string
	// ID is the document it may be: the id its header names, or the file's name
	// where the header names none. Empty where neither could be told, and it may
	// then be any document.
	ID      string
	Problem string
}

func unreadFile(file string, content []byte, problem error) UnreadFile {
	unread := UnreadFile{Path: file, Problem: problem.Error()}
	if id, err := artifact.HeaderID(content); err == nil {
		if unread.ID = id; id == "" {
			unread.ID = strings.TrimSuffix(path.Base(file), ".md")
		}
	}
	return unread
}

// MayBe is the unread file that may be the document id, where there is one: a
// document the tree does not hold is known to be gone only where there is none.
func (t Tree) MayBe(id string) (UnreadFile, bool) {
	for _, unread := range t.Unread {
		if unread.ID == "" || unread.ID == id {
			return unread, true
		}
	}
	return UnreadFile{}, false
}

// MissingLinks is every link a parent is missing at commit.
func (a AtCommit) MissingLinks(ctx context.Context, commit string) ([]MissingLink, error) {
	tree, err := a.Tree(ctx, commit)
	if err != nil {
		return nil, err
	}
	return tree.MissingLinks(), nil
}

// holds reports a Markdown file in one of the folders or files named, outside
// the history folder.
func (a AtCommit) holds(file string) bool {
	if path.Ext(file) != ".md" || doclink.InHistory(file) {
		return false
	}
	for _, named := range a.Files {
		if file == named {
			return true
		}
	}
	for _, folder := range a.Folders {
		if folder = strings.Trim(folder, "/"); folder != "" && strings.HasPrefix(file, folder+"/") {
			return true
		}
	}
	return false
}

// MissingLink is one parent that does not link down to one of its children.
type MissingLink struct {
	Parent     string `json:"parent"`
	ParentKind string `json:"parent_kind"`
	ParentPath string `json:"parent_path"`
	Child      string `json:"child"`
	ChildTitle string `json:"child_title,omitempty"`
	ChildPath  string `json:"child_path"`
}

// MissingLinks is every child whose parent is in the tree and does not link to
// it, by the parent's path and then the child's: the findings of the rule that
// a parent links to each child (RuleChildLink), with both documents named.
func (t Tree) MissingLinks() []MissingLink {
	var missing []MissingLink
	for _, parent := range t.Nodes {
		for _, child := range t.Children(parent.ID) {
			if missesLink(parent, child) {
				missing = append(missing, MissingLink{Parent: parent.ID, ParentKind: parent.Kind, ParentPath: parent.Path, Child: child.ID, ChildTitle: child.Title, ChildPath: child.Path})
			}
		}
	}
	return missing
}

// LinksTo reports whether the document's text links to the file at path. A
// document whose text could not be read links to nothing.
func (n Node) LinksTo(path string) bool {
	return n.links[path]
}

// missesLink reports a parent that does not link to its child. A parent whose
// text could not be read (Source.Unread) has no links to judge, so it is not
// said to miss one.
func missesLink(parent, child Node) bool {
	return parent.links != nil && !parent.links[child.Path]
}
