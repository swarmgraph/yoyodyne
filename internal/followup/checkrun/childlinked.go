package checkrun

import (
	"context"
	"fmt"
	"sync"

	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/followup"
)

// DocumentTree is how the child-linked check reads the document tree on the
// target branch. It is satisfied by doctree.AtCommit.
type DocumentTree interface {
	Head(ctx context.Context) (string, error)
	Tree(ctx context.Context, commit string) (doctree.Tree, error)
}

// ChildLinked runs the child-linked check: whether a parent document links
// down to a child, on the target branch at its current commit
// (docs/designs/missing-child-links-reach-their-owner.md, decision 2). It
// passes where the parent's text links to the child's file, and also where
// nothing is owed any more: the child names another parent, or is no longer in
// the tree because it was retired or removed. A parent the tree no longer holds
// while the child still names it has not passed, because the child still has
// to be placed under a parent that is there. Where the parent or the child is
// not in the tree and may be a file whose header this build cannot read, the
// check could not be run.
//
// The tree is read once for each commit the target branch is at and kept for
// the next follow-up asking about the same commit, so a round over many open
// link follow-ups reads Git once, and a round after the branch has not moved
// reads it not at all. It calls no model.
type ChildLinked struct {
	Tree DocumentTree

	mu     sync.Mutex
	commit string
	read   doctree.Tree
}

// Evaluate runs one child-linked check.
func (c *ChildLinked) Evaluate(ctx context.Context, check followup.Check) Finding {
	parentID, childID := check.Arguments[followup.ArgParent], check.Arguments[followup.ArgChild]
	commit, tree, err := c.current(ctx)
	if err != nil {
		return Finding{CouldNotRun: fmt.Sprintf("the document tree on the target branch could not be read: %v", err)}
	}
	at := shortCommit(commit)
	child, found := tree.Find(childID)
	if !found {
		if unread, may := tree.MayBe(childID); may {
			return couldNotTell(childID, at, unread)
		}
		return Finding{Passed: true, Detail: fmt.Sprintf("%s is no longer in the document tree at %s, so %s owes it no link", childID, at, parentID)}
	}
	if child.Parent != parentID {
		return Finding{Passed: true, Detail: fmt.Sprintf("%s names %s as its parent at %s, not %s, so %s owes it no link", childID, parentSays(child.Parent), at, parentID, parentID)}
	}
	parent, found := tree.Find(parentID)
	if !found {
		if unread, may := tree.MayBe(parentID); may {
			return couldNotTell(parentID, at, unread)
		}
		return Finding{Detail: fmt.Sprintf("%s still names %s as its parent at %s, and %s is not in the document tree there", childID, parentID, at, parentID)}
	}
	if parent.LinksTo(child.Path) {
		return Finding{Passed: true, Detail: fmt.Sprintf("%s links to %s at %s at %s", parentID, childID, child.Path, at)}
	}
	return Finding{Detail: fmt.Sprintf("%s does not link to its child %s at %s at %s", parentID, childID, child.Path, at)}
}

// couldNotTell is the finding where a document the tree does not hold may be a
// file on the target branch that could not be read.
func couldNotTell(id, at string, unread doctree.UnreadFile) Finding {
	return Finding{CouldNotRun: fmt.Sprintf("whether %s is still a document at %s could not be told, because the header of %s could not be read: %s", id, at, unread.Path, unread.Problem)}
}

// current is the target branch's commit and the tree it holds, read again only
// when the commit has moved.
func (c *ChildLinked) current(ctx context.Context) (string, doctree.Tree, error) {
	if c.Tree == nil {
		return "", doctree.Tree{}, fmt.Errorf("this session was given no way to read the document tree")
	}
	commit, err := c.Tree.Head(ctx)
	if err != nil {
		return "", doctree.Tree{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.commit == commit {
		return commit, c.read, nil
	}
	tree, err := c.Tree.Tree(ctx, commit)
	if err != nil {
		return "", doctree.Tree{}, err
	}
	c.commit, c.read = commit, tree
	return commit, tree, nil
}

func parentSays(parent string) string {
	if parent == "" {
		return "no document"
	}
	return parent
}

func shortCommit(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}
