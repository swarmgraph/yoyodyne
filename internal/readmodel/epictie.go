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

// PastStopping is why an item's change can no longer be stopped, as words that
// follow "its change", and empty where it can: it has landed, it is being landed,
// it is in the merge queue, or GitHub still has to merge it. A promotion through
// a pull request moves no branch until GitHub merges the request, so one GitHub
// will not merge, because it was handed back for a fresh run, its merge was
// dropped or nothing asked for it, says nothing of the item: its other runs and
// the target branch answer instead. A run keeps its queue record after the queue
// hands its change back, so whether it is in the queue is the queue's to say.
func (l ItemLandings) PastStopping(ctx context.Context, item beads.WorkItem) (string, error) {
	if l.Sources == nil {
		return "", errors.New("nothing was wired to read an item's runs")
	}
	sources := l.Sources()
	reader, _ := sources.Runs.(itemRuns)
	if reader == nil {
		return "", errors.New("nothing was wired to read one item's runs")
	}
	runs, err := reader.Runs(item.ID)
	if err != nil {
		return "", fmt.Errorf("the runs of %s could not be read: %w", item.ID, err)
	}
	for _, run := range runs {
		if run.Retirement != nil || closedUnmerged(run) != nil {
			continue
		}
		queued, err := inMergeQueue(reader, run)
		if err != nil {
			return "", err
		}
		switch {
		case queued:
			return "is in the merge queue, from run " + run.RunID, nil
		case run.Integration == nil:
		case run.PullRequest != nil && run.PullRequest.MergeQueued, run.PublicationUnrecorded():
			return "is waiting for GitHub to merge it, from run " + run.RunID, nil
		case run.Integration.ThroughPullRequest && !run.Status.Terminal():
			return "is being landed, by run " + run.RunID, nil
		case !run.Integration.ThroughPullRequest || run.PullRequest != nil && run.PullRequest.Merged:
			return "has landed, in run " + run.RunID, nil
		}
	}
	change, landed, err := landedChangeOf(ctx, sources, item)
	if err != nil || !landed {
		return "", err
	}
	return fmt.Sprintf("has landed on %s as commit %s", change.Branch, shortCommit(change.Commit)), nil
}

// queueHolds asks the merge queue whether it still holds an entry of a run. It is
// satisfied by *runstate.Store.
type queueHolds interface {
	MergeQueueHolds(admitted runstate.MergeQueueAdmissionRecord, runID string) (bool, error)
}

// inMergeQueue is whether a run's change is in the merge queue now: the run was
// admitted, is waiting or in flight with nothing landed, and the queue holds it.
func inMergeQueue(reader itemRuns, run runstate.State) (bool, error) {
	if run.MergeQueue == nil || run.Integration != nil || run.Status.Terminal() && !run.AwaitingMergeQueue() {
		return false, nil
	}
	queues, _ := reader.(queueHolds)
	if queues == nil {
		return false, errors.New("nothing was wired to ask the merge queue whether it holds a change")
	}
	held, err := queues.MergeQueueHolds(*run.MergeQueue, run.RunID)
	if err != nil {
		return false, fmt.Errorf("whether the merge queue holds run %s could not be read: %w", run.RunID, err)
	}
	return held, nil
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
