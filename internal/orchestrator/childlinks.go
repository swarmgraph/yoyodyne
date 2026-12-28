package orchestrator

// A follow-up owned by the parent's owner for each child its parent does not
// link to (docs/designs/missing-child-links-reach-their-owner.md, decisions 2
// and 5).
//
// A parent that does not link down to a child is reported by the tree check
// and never failed, because a child and its parent's line land separately. What
// makes the gap somebody's work is a follow-up: owned by the role that owns the
// parent's kind of document, waited on by the harness, with the child-linked
// check, which the check runner ends once the line is on the target branch or
// nothing is owed any more (internal/followup/checkrun, childlinked.go). It
// blocks no item and holds no intake, so its deadlines are those for priority 2
// and lower.
//
// They are written at two moments. Whenever a document run lands, the tree is
// read at the commit that landed, and one is written for each missing link that
// has no open one; reading the whole tree, not only the landed document, also
// catches a link a parent's revision dropped and a gap a change landed by hand
// left. And when a watch session starts, the tree is read at the target
// branch's commit and one is written, dated at that start, for each missing
// link that never had one: at the first start of a build holding this, that is
// every link missing then; after it, only a gap no landing saw. A link whose
// follow-up its owner closed with a reason is not written again at a start, and
// is again at the next landing that finds it still missing.
//
// Each names the branch and commit the link was found missing at, because the
// check reads that branch in the main checkout, which can be behind the landing
// or on another branch.
//
// Nothing here fails a landing or stops a run: what could not be written is
// noted on the landed document's work item, or said on the session's log, and
// caught by the next landing's reading of the whole tree, or the next start's.

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Deadlines of a missing link's follow-up: those for priority 2 and lower
// (docs/designs/follow-ups.md, "Deadlines"), back to its owner after a day and
// to the owner's manager after three.
const (
	childLinkBackToOwnerAfter = 24 * time.Hour
	childLinkToManagerAfter   = 72 * time.Hour
)

// ChildLinkStore is where the follow-ups are kept. It is satisfied by
// *runstate.FollowUpStore.
type ChildLinkStore interface {
	// AddUnanswered records each follow-up offered that no kept one answers,
	// reading what is kept and writing as one step no other process can come
	// between, so a landing and a session start at once write one for a link.
	AddUnanswered(offered []followup.FollowUp, answers func(kept, offered followup.FollowUp) bool) ([]followup.FollowUp, error)
}

// ChildLinkTree reads the links parents are missing on the target branch. It
// is satisfied by doctree.AtCommit.
type ChildLinkTree interface {
	CurrentBranch(ctx context.Context) (string, error)
	BranchCommit(ctx context.Context, branch string) (string, error)
	MissingLinks(ctx context.Context, commit string) ([]doctree.MissingLink, error)
}

// ChildLinkFollowUps writes the follow-ups for missing child links.
type ChildLinkFollowUps struct {
	FollowUps ChildLinkStore
	Tree      ChildLinkTree
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// ChildLinksWritten is what one reading wrote: the follow-ups, each missing
// link it wrote none for because nobody owns its parent's kind, and what the
// store could not write.
type ChildLinksWritten struct {
	Written  []followup.FollowUp
	Unowned  []doctree.MissingLink
	Problems []string
}

// DocumentLanded writes the follow-ups for the links missing at the commit a
// document run landed, for each that has no open one. A run that landed no
// document, or landed one in a companion intent repository, whose tree this
// does not read, writes nothing.
func (c *ChildLinkFollowUps) DocumentLanded(ctx context.Context, state runstate.State) (ChildLinksWritten, error) {
	if c == nil || state.Document == nil || state.Integration == nil || state.Status != runstate.StatusSucceeded || state.Repository == runstate.RepositoryIntent {
		return ChildLinksWritten{}, nil
	}
	return c.Landed(ctx, followup.BranchReading{Branch: state.Integration.TargetBranch, Commit: landedTreeCommit(state)})
}

// landedTreeCommit is the commit whose tree is the target branch's as a run
// landed. A landing GitHub made through the pull request is the merge commit
// confirmed on the target branch, which holds what landed beside it too; the
// integration of such a run names the run's own commit.
func landedTreeCommit(state runstate.State) string {
	if state.Integration.ThroughPullRequest && state.PullRequest != nil && state.PullRequest.MergeCommit != "" {
		return state.PullRequest.MergeCommit
	}
	return state.Integration.TargetCommit
}

// documentLandedNoting is DocumentLanded for a caller recording a landing. The
// landing stands whatever happens here, so what could not be read or written is
// said in a note on the work item the document's run is recorded against.
func (c *ChildLinkFollowUps) documentLandedNoting(ctx context.Context, tracker WorkTracker, state runstate.State) {
	written, err := c.DocumentLanded(ctx, state)
	problem := written.problemsSaid()
	if err != nil {
		problem = "could not read which parents are missing a link to a child: " + err.Error()
	}
	if problem == "" {
		return
	}
	recordedDocumentItem(tracker, state).note(ctx, fmt.Sprintf("After run %s landed document %s, Yoyodyne %s. The document stays landed, and the next document landing reads the whole tree again.", state.RunID, state.Document.WriteID, problem))
}

// Landed writes the follow-ups for the links missing at the commit a document
// landed at on its target branch, for each that has no open one.
func (c *ChildLinkFollowUps) Landed(ctx context.Context, from followup.BranchReading) (ChildLinksWritten, error) {
	return c.write(ctx, from, func(standing followup.FollowUp) bool { return standing.State == followup.StateOpen })
}

// AtStart writes the follow-ups for the links missing at the target branch's
// commit as a watch session starts, for each that never had one.
func (c *ChildLinkFollowUps) AtStart(ctx context.Context) (ChildLinksWritten, error) {
	if c == nil {
		return ChildLinksWritten{}, nil
	}
	branch, err := c.Tree.CurrentBranch(ctx)
	if err != nil {
		return ChildLinksWritten{}, fmt.Errorf("read which branch is the target: %w", err)
	}
	commit, err := c.Tree.BranchCommit(ctx, branch)
	if err != nil {
		return ChildLinksWritten{}, fmt.Errorf("read the target branch's commit: %w", err)
	}
	return c.write(ctx, followup.BranchReading{Branch: branch, Commit: commit}, func(followup.FollowUp) bool { return true })
}

// write reads the links missing where from says and writes a follow-up for each that
// no follow-up kept answers, where counts says which kept ones answer a link.
func (c *ChildLinkFollowUps) write(ctx context.Context, from followup.BranchReading, counts func(followup.FollowUp) bool) (ChildLinksWritten, error) {
	var written ChildLinksWritten
	if c == nil {
		return written, nil
	}
	if c.FollowUps == nil || c.Tree == nil {
		return written, errors.New("this harness was given no way to keep follow-ups or read the document tree")
	}
	missing, err := c.Tree.MissingLinks(ctx, from.Commit)
	if err != nil {
		return written, fmt.Errorf("read the document tree at %s: %w", from.Commit, err)
	}
	if len(missing) == 0 {
		return written, nil
	}
	now := time.Now()
	if c.Now != nil {
		now = c.Now()
	}
	var offered []followup.FollowUp
	for _, link := range missing {
		owner, owned := artifact.Owner(artifact.Kind(link.ParentKind))
		if !owned {
			written.Unowned = append(written.Unowned, link)
			continue
		}
		offered = append(offered, ChildLinkFollowUp(link, from, ownership.Mover(owner), now))
	}
	written.Written, err = c.FollowUps.AddUnanswered(offered, func(kept, offered followup.FollowUp) bool {
		return kept.Check.Name == offered.Check.Name && maps.Equal(kept.Check.Arguments, offered.Check.Arguments) && counts(kept)
	})
	if err != nil {
		written.Problems = append(written.Problems, fmt.Sprintf("could not write every follow-up for a parent missing a link to a child: %v", err))
	}
	return written, nil
}

// ChildLinkFollowUp is the follow-up for one link missing where from says,
// owned by owner, written at now.
func ChildLinkFollowUp(link doctree.MissingLink, from followup.BranchReading, owner ownership.Mover, now time.Time) followup.FollowUp {
	return followup.FollowUp{
		SchemaVersion: followup.SchemaVersion,
		Waits:         ownership.MoverHarness,
		Owner:         owner,
		About:         []followup.Subject{{Kind: followup.SubjectDocument, ID: link.Parent}, {Kind: followup.SubjectDocument, ID: link.Child}},
		Check: followup.Check{Name: followup.CheckChildLinked, Arguments: map[string]string{
			followup.ArgParent: link.Parent, followup.ArgChild: link.Child,
		}},
		ReadFrom:      &from,
		BackToOwnerAt: now.Add(childLinkBackToOwnerAfter),
		ToManagerAt:   now.Add(childLinkToManagerAfter),
		Origin:        followup.Origin{Kind: followup.OriginHarness},
		CreatedAt:     now,
		State:         followup.StateOpen,
	}
}

// Says is what one reading wrote and what it could not, in a sentence, empty
// where it wrote nothing and found nothing wrong.
func (w ChildLinksWritten) Says() string {
	var said []string
	switch len(w.Written) {
	case 0:
	case 1:
		said = append(said, "wrote 1 follow-up for a parent missing a link to a child")
	default:
		said = append(said, fmt.Sprintf("wrote %d follow-ups for parents missing a link to a child", len(w.Written)))
	}
	if problems := w.problemsSaid(); problems != "" {
		said = append(said, problems)
	}
	return strings.Join(said, "; ")
}

// problemsSaid is what one reading could not write, in a sentence, empty where
// it wrote everything it found.
func (w ChildLinksWritten) problemsSaid() string {
	var said []string
	for _, link := range w.Unowned {
		said = append(said, fmt.Sprintf("wrote no follow-up for %s's missing link to %s, because no one role owns a document of kind %s", link.Parent, link.Child, link.ParentKind))
	}
	said = append(said, w.Problems...)
	return strings.Join(said, "; ")
}
