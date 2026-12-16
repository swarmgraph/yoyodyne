package readmodel

// A closed member whose work landed under another item is done by a tie: the
// role closing it gave the close action's delivered_by, and the harness checked
// the named item's own landed change and recorded the tie in the epics'
// progress (epicprogress, tie.go). The tie counts only where that change is
// still on its target branch at this reading, by the same test as a member's own
// change (ownLandedChange); otherwise the member is named as closed without a
// landed change with the tie beside it
// (docs/designs/epic-mode-design.md, section 4, "When a member is
// done"). Nothing is read from a close reason or a document's text.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// countTie reports a closed member done by its tie, keeping the tied item's
// change in onBranch for status to name. It is asked only after the member's
// own runs, documents and children have not counted it.
func (s *epicStandings) countTie(id string) (bool, error) {
	found, counts, err := s.tied(id)
	if err != nil || !counts {
		return false, err
	}
	s.onBranch[id] = found
	return true, nil
}

// tiedAt is countTie for a member of an epic ended at a moment: a tie written
// after the end counts for nothing there.
func (s *epicStandings) tiedAt(id string, at time.Time) (done, handed bool, err error) {
	if tie, tied := s.view.Tie(id); !tied || tie.At.After(at) {
		return false, false, nil
	}
	found, counts, err := s.tied(id)
	if err != nil || !counts {
		return false, false, err
	}
	s.onBranchAt[id] = found
	return true, false, nil
}

// tied is the member's tie read as status names it, and whether it counts: the
// item it names has its own landed change on its target branch now.
func (s *epicStandings) tied(id string) (EpicLandedCommit, bool, error) {
	tie, tied := s.view.Tie(id)
	if !tied {
		return EpicLandedCommit{}, false, nil
	}
	change, landed, err := s.ownLandedChange(tie.DeliveredBy)
	if err != nil || !landed {
		return EpicLandedCommit{}, false, err
	}
	change.WorkItemID, change.DeliveredBy = id, tie.DeliveredBy
	return change, true, nil
}

// deliveredLine is the status line for a member done by its tie.
func (l EpicLandedCommit) deliveredLine(name string) string {
	where := "landed"
	if l.Branch != "" {
		where += " on " + l.Branch
	}
	if l.Document != "" {
		where = fmt.Sprintf("its document %s %s", l.Document, where)
	}
	return fmt.Sprintf("%s is done, delivered by %s, %s as commit %s", name, l.DeliveredBy, where, shortCommit(l.Commit))
}

// ItemLandings reads an item's own landed change as epic status reads it, for
// the close action's check of a tie before it is written. Sources is called at
// each reading, so the check reads the records as they stand then.
type ItemLandings struct {
	Sources func() Sources
}

// LandedChange is the item's own landed change on its target branch, and
// whether it has one: a commit recorded for one of its runs, or a landed write
// answering it. An item done only by a tie, by its children, or by an approved
// run with no change has none.
func (l ItemLandings) LandedChange(ctx context.Context, item beads.WorkItem) (EpicLandedCommit, bool, error) {
	if l.Sources == nil {
		return EpicLandedCommit{}, false, errors.New("nothing was wired to read an item's landed change")
	}
	return landedChangeOf(ctx, l.Sources(), item)
}

func landedChangeOf(ctx context.Context, sources Sources, item beads.WorkItem) (EpicLandedCommit, bool, error) {
	s := &epicStandings{epicFacts: epicFacts{items: map[string]beads.WorkItem{item.ID: item}}, ctx: ctx, conversations: sources.Conversations,
		recorded: map[string][]runstate.State{}, carried: map[[2]string]bool{}}
	s.contents, _ = sources.Remains.(TargetContents)
	s.firsts, _ = sources.Remains.(DocumentFirstLandings)
	s.runs, _ = sources.Runs.(itemRuns)
	if s.contents == nil {
		return EpicLandedCommit{}, false, errors.New("nothing was wired to ask the repository whether a commit is on its target branch")
	}
	return s.ownLandedChange(item.ID)
}
