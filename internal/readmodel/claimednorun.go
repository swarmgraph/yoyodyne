package readmodel

// Items the tracker holds as claimed that no run is working on.
//
// A run claims its item when it starts, and a run that ends without giving the
// claim back — cancelled when its process was stopped, above all — leaves the
// item claimed with nothing behind it. The claim keeps the item out of every
// pull, so the item reads as being worked on from the tracker and as nothing
// from the runs in flight, and no line said so. This is that line: every
// claimed item no run in flight carries, with what the record says of its last
// run. It reads and decides nothing; the claim audit beside it (claims.go) is
// what gives a dead claim back, after its threshold, where the run kept
// nothing.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ClaimedNoRun is one item the tracker holds as claimed that no run in flight
// is carrying.
type ClaimedNoRun struct {
	WorkItemID string `json:"work_item_id"`
	Title      string `json:"title,omitempty"`
	// RunID is the item's most recent run, and empty where this harness never
	// ran the item.
	RunID string `json:"run_id,omitempty"`
	// Says is what the record says about it, as the clause a line is written
	// around.
	Says string `json:"says"`
	// Owner is who moves it next and the act that ends it, as the ownership
	// registry answers for a stopped run (ownership.KindStoppage): the
	// development manager, who decides what becomes of a claim with no run
	// working on it.
	Owner ownership.Answer `json:"owner"`
}

// Moves is who moves the claim next and what they do, as the clause a line
// ends on.
func (c ClaimedNoRun) Moves() string {
	return c.Owner.Owner.Possessive() + " to " + c.Owner.Remedy
}

// readClaimedNoRun lists the claimed items no run in flight carries. carried
// is every item a run in flight or a dispatch under way holds. An item whose
// last run still owes the forge or a person a merge is left out: its claim is
// the run's on purpose, and the lines for those waits already say so.
//
// Each item's last run is read through the run index, one item at a time
// (LatestRun), and only for the claimed items no run in flight carries, which
// are few; a store that cannot answer that question names none.
func readClaimedNoRun(ctx context.Context, sources Sources, carried map[string]bool) ([]ClaimedNoRun, string) {
	runs, ok := sources.Runs.(LatestRun)
	if !ok || sources.Tracker == nil {
		return nil, ""
	}
	claimed, err := sources.list(ctx, backlog.StatusClaimed)
	if err != nil {
		return nil, fmt.Sprintf("the claimed items could not be read to say which have no run working on them: %v", err)
	}
	return ClaimsWithNoRun(claimed, carried, runs)
}

// ClaimsWithNoRun is the reading under readClaimedNoRun, over claimed items
// already listed, for the caller that has its own listing: `yoyo reconcile`,
// which says which of them it left as they are. claimed is the tracker's
// claimed slice and carried every item a run in flight holds.
func ClaimsWithNoRun(claimed []beads.WorkItem, carried map[string]bool, runs LatestRun) ([]ClaimedNoRun, string) {
	var found []ClaimedNoRun
	var unread []string
	for _, item := range claimed {
		if carried[item.ID] {
			continue
		}
		entry := ClaimedNoRun{WorkItemID: item.ID, Title: item.Title, Owner: ownership.Resolve(ownership.KindStoppage, ownership.Record{})}
		run, err := runs.Latest(item.ID)
		ran := err == nil
		if err != nil && !errors.Is(err, runstate.ErrNoRecordedRun) {
			unread = append(unread, fmt.Sprintf("%s: %v", item.ID, err))
			continue
		}
		switch {
		case !ran:
			holder := "nobody named"
			if assignee := strings.TrimSpace(item.Assignee); assignee != "" {
				holder = assignee
			}
			entry.Says = fmt.Sprintf("claimed in the tracker by %s, and this harness has no run of it, so a person or an agent working by hand holds it", holder)
		case !run.Status.Terminal():
			// A run in flight that no listing above carries, such as one whose
			// record the reading could not place: named rather than dropped.
			entry.RunID = run.RunID
			entry.Says = fmt.Sprintf("claimed in the tracker; its run %s is recorded as %s but is not among the runs in flight", run.RunID, run.Status)
		case run.Integration != nil || run.AwaitingForge() || run.AwaitingMergeQueue() || run.WaitingForPersonMerge() || run.WaitingForTeamMerge():
			continue
		default:
			entry.RunID = run.RunID
			ended := run.UpdatedAt
			if run.CompletedAt != nil {
				ended = *run.CompletedAt
			}
			entry.Says = fmt.Sprintf("claimed in the tracker, but no run is working on it: its last run, %s, ended %s at %s",
				run.RunID, run.Outcome(), runstate.LocalStamp(ended))
			if failure := strings.TrimSpace(run.Failure); failure != "" {
				entry.Says += " (" + oneline.Fold(failure, 240) + ")"
			}
		}
		found = append(found, entry)
	}
	if len(unread) > 0 {
		return found, "the last run of some claimed items could not be read: " + oneline.Fold(strings.Join(unread, "; "), 480)
	}
	return found, ""
}

// LatestRun reads the most recent run recorded for one work item, through the
// run index (runstate.Store.Latest), and runstate.ErrNoRecordedRun where there
// is none. It is an optional capability of Runs; a reading over runs that
// cannot answer it lists no claimed item as having no run.
type LatestRun interface {
	Latest(workItemID string) (runstate.State, error)
}

// renderClaimedNoRun is the line for claimed items no run is working on, and
// nothing where there are none.
func (s Standing) renderClaimedNoRun() string {
	if len(s.ClaimedNoRun) == 0 && s.ClaimedNoRunProblem == "" {
		return ""
	}
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "Claimed, with no run working on it (%s):\n", count(len(s.ClaimedNoRun), "item"))
	listed, further := bound(len(s.ClaimedNoRun))
	for _, item := range s.ClaimedNoRun[:listed] {
		fmt.Fprintf(&rendered, "  %s — %s; %s\n", s.named(item.WorkItemID, item.Title), item.Says, item.Moves())
	}
	if further > 0 {
		fmt.Fprintf(&rendered, "  and %d more\n", further)
	}
	if s.ClaimedNoRunProblem != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, s.ClaimedNoRunProblem)
	}
	return rendered.String()
}
