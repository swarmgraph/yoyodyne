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
// Nothing here fails a landing or stops a run: a follow-up that could not be
// written is caught by the next landing's reading of the whole tree, or the
// next start's.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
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
	Add(followup.FollowUp) (followup.FollowUp, error)
	List() ([]followup.FollowUp, error)
}

// ChildLinkTree reads the links parents are missing on the target branch. It
// is satisfied by doctree.AtCommit.
type ChildLinkTree interface {
	Head(ctx context.Context) (string, error)
	MissingLinks(ctx context.Context, commit string) ([]doctree.MissingLink, error)
}

// ChildLinkFollowUps writes the follow-ups for missing child links.
type ChildLinkFollowUps struct {
	FollowUps ChildLinkStore
	Tree      ChildLinkTree
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// childLinkWrites keeps two writers in one process from both finding a link
// with no follow-up and writing one each.
var childLinkWrites sync.Mutex

// ChildLinksWritten is what one reading wrote: the follow-ups, and each
// missing link it wrote none for because nobody owns its parent's kind.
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
	return c.Landed(ctx, state.Integration.TargetCommit)
}

// Landed writes the follow-ups for the links missing at commit, which a
// document landed at, for each that has no open one.
func (c *ChildLinkFollowUps) Landed(ctx context.Context, commit string) (ChildLinksWritten, error) {
	return c.write(ctx, commit, func(standing followup.FollowUp) bool { return standing.State == followup.StateOpen })
}

// AtStart writes the follow-ups for the links missing at the target branch's
// commit as a watch session starts, for each that never had one.
func (c *ChildLinkFollowUps) AtStart(ctx context.Context) (ChildLinksWritten, error) {
	if c == nil {
		return ChildLinksWritten{}, nil
	}
	commit, err := c.Tree.Head(ctx)
	if err != nil {
		return ChildLinksWritten{}, fmt.Errorf("read the target branch's commit: %w", err)
	}
	return c.write(ctx, commit, func(followup.FollowUp) bool { return true })
}

// write reads the links missing at commit and writes a follow-up for each that
// no follow-up kept answers, where counts says which kept ones answer a link.
func (c *ChildLinkFollowUps) write(ctx context.Context, commit string, counts func(followup.FollowUp) bool) (ChildLinksWritten, error) {
	var written ChildLinksWritten
	if c == nil {
		return written, nil
	}
	if c.FollowUps == nil || c.Tree == nil {
		return written, errors.New("this harness was given no way to keep follow-ups or read the document tree")
	}
	missing, err := c.Tree.MissingLinks(ctx, commit)
	if err != nil {
		return written, fmt.Errorf("read the document tree at %s: %w", commit, err)
	}
	if len(missing) == 0 {
		return written, nil
	}
	childLinkWrites.Lock()
	defer childLinkWrites.Unlock()
	kept, err := c.FollowUps.List()
	if err != nil {
		// A follow-up that cannot be read might be the one for a link, and
		// writing past it could write a second; nothing is written.
		return written, fmt.Errorf("read the follow-ups: %w", err)
	}
	answered := map[[2]string]bool{}
	for _, standing := range kept {
		if standing.Check.Name == followup.CheckChildLinked && counts(standing) {
			answered[[2]string{standing.Check.Arguments[followup.ArgParent], standing.Check.Arguments[followup.ArgChild]}] = true
		}
	}
	now := time.Now()
	if c.Now != nil {
		now = c.Now()
	}
	for _, link := range missing {
		pair := [2]string{link.Parent, link.Child}
		if answered[pair] {
			continue
		}
		owner, owned := artifact.Owner(artifact.Kind(link.ParentKind))
		if !owned {
			written.Unowned = append(written.Unowned, link)
			continue
		}
		added, err := c.FollowUps.Add(ChildLinkFollowUp(link, ownership.Mover(owner), now))
		if err != nil {
			written.Problems = append(written.Problems, fmt.Sprintf("the follow-up for %s's missing link to %s could not be written: %v", link.Parent, link.Child, err))
			continue
		}
		answered[pair] = true
		written.Written = append(written.Written, added)
	}
	return written, nil
}

// ChildLinkFollowUp is the follow-up for one missing link, owned by owner,
// written at now.
func ChildLinkFollowUp(link doctree.MissingLink, owner ownership.Mover, now time.Time) followup.FollowUp {
	return followup.FollowUp{
		SchemaVersion: followup.SchemaVersion,
		Waits:         ownership.MoverHarness,
		Owner:         owner,
		About:         []followup.Subject{{Kind: followup.SubjectDocument, ID: link.Parent}, {Kind: followup.SubjectDocument, ID: link.Child}},
		Check: followup.Check{Name: followup.CheckChildLinked, Arguments: map[string]string{
			followup.ArgParent: link.Parent, followup.ArgChild: link.Child,
		}},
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
