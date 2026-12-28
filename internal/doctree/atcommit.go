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
	"fmt"
	"path"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
)

// CommitFiles is how a commit's files are read. It is satisfied by
// doccoverage.Git.
type CommitFiles interface {
	// Head is the commit the checkout's HEAD names, which is the target
	// branch's in the primary checkout.
	Head(ctx context.Context) (string, error)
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

// Head is the commit the checkout's HEAD names.
func (a AtCommit) Head(ctx context.Context) (string, error) {
	return a.Git.Head(ctx)
}

// Tree is the tree commit holds: every document in force in the folders and
// files named, outside the history folder. A Markdown file whose header does
// not read as a document, such as a directory index, is not one. A commit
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
	for _, file := range wanted {
		content, found := contents[file]
		if !found {
			continue
		}
		recorded, err := artifact.ParseDocument(content)
		if err != nil || !recorded.InForce() {
			continue
		}
		body, err := artifact.DocumentBody(content)
		if err != nil {
			continue
		}
		sources = append(sources, Source{
			ID: recorded.ID, Kind: string(recorded.Kind), Path: file,
			Parent: recorded.Parent, Built: string(recorded.Built), Covers: recorded.Covers, Body: body,
		})
	}
	return FromSources(a.Root, sources), nil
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
				missing = append(missing, MissingLink{Parent: parent.ID, ParentKind: parent.Kind, ParentPath: parent.Path, Child: child.ID, ChildPath: child.Path})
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
