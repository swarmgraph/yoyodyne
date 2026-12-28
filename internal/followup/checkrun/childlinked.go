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
	BranchCommit(ctx context.Context, branch string) (string, error)
	Holds(ctx context.Context, commit, landed string) (bool, error)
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
// The branch is the one the follow-up names, whatever branch the main checkout
// is on. Where that branch does not hold the commit the link was found missing
// at, the check could not be run: the main checkout is not yet caught up with
// what landed, so what its tree lacks says nothing about the child.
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
	// held is the landed commits the commit is known to hold.
	held map[string]bool
}

// Evaluate runs one child-linked check.
func (c *ChildLinked) Evaluate(ctx context.Context, standing followup.FollowUp) Finding {
	parentID, childID := standing.Check.Arguments[followup.ArgParent], standing.Check.Arguments[followup.ArgChild]
	if standing.ReadFrom == nil {
		return Finding{CouldNotRun: "the follow-up does not say which branch the link was found missing on"}
	}
	from := *standing.ReadFrom
	commit, tree, holds, err := c.current(ctx, from)
	if err != nil {
		return Finding{CouldNotRun: fmt.Sprintf("the document tree on %s could not be read: %v", from.Branch, err)}
	}
	at := shortCommit(commit)
	if !holds {
		return Finding{CouldNotRun: fmt.Sprintf("%s in the main checkout is at %s, which does not hold %s, where the link was found missing; it has to catch up first", from.Branch, at, shortCommit(from.Commit))}
	}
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

// current is the commit the branch the link was read from is at, the tree it
// holds, and whether it holds the commit the link was found missing at. The
// tree is read again only when the commit differs from the last one read.
func (c *ChildLinked) current(ctx context.Context, from followup.BranchReading) (string, doctree.Tree, bool, error) {
	if c.Tree == nil {
		return "", doctree.Tree{}, false, fmt.Errorf("this session was given no way to read the document tree")
	}
	commit, err := c.Tree.BranchCommit(ctx, from.Branch)
	if err != nil {
		return "", doctree.Tree{}, false, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.commit != commit || !c.held[from.Commit] {
		holds, err := c.Tree.Holds(ctx, commit, from.Commit)
		if err != nil || !holds {
			return commit, doctree.Tree{}, false, err
		}
	}
	if c.commit != commit {
		tree, err := c.Tree.Tree(ctx, commit)
		if err != nil {
			return "", doctree.Tree{}, false, err
		}
		c.commit, c.read, c.held = commit, tree, map[string]bool{}
	}
	c.held[from.Commit] = true
	return commit, c.read, true, nil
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
