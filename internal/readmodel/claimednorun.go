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
	// development manager, who decides what becomes of a claim whose run ended,
	// and nobody for an item that never had one, since nothing stopped.
	Owner ownership.Answer `json:"owner"`
	// State is the state the item was placed in, in the words of its row, for an
	// item that needs no decision, and Asks who decides and the question for one
	// that does. Both are empty where the items were not placed.
	State string `json:"state,omitempty"`
	Asks  string `json:"asks,omitempty"`
}

// Moves is who moves the claim next and what they do, as the clause a line
// ends on. For a claim that never had a run it is empty: what clears the mark
// is in Says.
func (c ClaimedNoRun) Moves() string {
	if c.RunID == "" {
		return ""
	}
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
			entry.Owner = ownership.Resolve(ownership.KindStoppage, ownership.Record{NeverRan: true})
			entry.Says = markedByHandSays(item.Assignee, item.StartedAt)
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

// renderClaimedNoRun is the lines for claimed items no run is working on, and
// nothing where there are none. An item whose run ended is listed apart from one
// that never had a run: a decision may be owed on the first and none is on the
// second.
func (s Standing) renderClaimedNoRun() string {
	var ran, never []ClaimedNoRun
	for _, item := range s.ClaimedNoRun {
		if item.RunID != "" {
			ran = append(ran, item)
		} else {
			never = append(never, item)
		}
	}
	var rendered strings.Builder
	list := func(head string, items []ClaimedNoRun, line func(ClaimedNoRun) string) {
		if len(items) == 0 {
			return
		}
		fmt.Fprintf(&rendered, "%s (%s):\n", head, count(len(items), "item"))
		listed, further := bound(len(items))
		for _, item := range items[:listed] {
			fmt.Fprintf(&rendered, "  %s — %s\n", s.named(item.WorkItemID, item.Title), line(item))
		}
		if further > 0 {
			fmt.Fprintf(&rendered, "  and %d more\n", further)
		}
	}
	list("Claimed, with no run working on it", ran, func(item ClaimedNoRun) string {
		switch {
		case item.Asks != "":
			return item.Says + ". " + item.Asks
		case item.State != "":
			return item.State
		}
		return item.Says + "; " + item.Moves()
	})
	list("Marked in progress, with no run on record", never, func(item ClaimedNoRun) string {
		if item.State != "" {
			return item.State
		}
		return item.Says
	})
	if s.ClaimedNoRunProblem != "" {
		fmt.Fprintf(&rendered, "%s%s\n", partialRead, s.ClaimedNoRunProblem)
	}
	return rendered.String()
}

// sayWorkItemPlaces puts the words each item's row was given onto the lists
// that name the same item, so that a list says what the row says.
func (s *Standing) sayWorkItemPlaces() {
	if s.WorkItems == nil || s.WorkItems.Problem != "" {
		return
	}
	asks := func(id string) string {
		if decision, needed := s.WorkItems.Decisions[id]; needed {
			return decision.Says()
		}
		return ""
	}
	for _, refused := range [][]Refused{s.NotStartable, s.AlsoHeld} {
		for at := range refused {
			if refused[at].Kind == backlog.HeldForAPerson {
				refused[at].Asks = asks(refused[at].WorkItemID)
			}
		}
	}
	if len(s.ClaimedNoRun) == 0 {
		return
	}
	rows := make(map[string]WorkItemRow, len(s.ClaimedNoRun))
	for _, row := range s.WorkItems.Items {
		rows[row.ID] = row
	}
	for at := range s.ClaimedNoRun {
		item := &s.ClaimedNoRun[at]
		if item.Asks = asks(item.WorkItemID); item.Asks != "" {
			continue
		}
		if row, placed := rows[item.WorkItemID]; placed {
			item.State = s.WorkItems.stateSays(row)
		}
	}
}

// stateSays is a row in one line: its state, its detail, and what it says.
func (l WorkItemList) stateSays(row WorkItemRow) string {
	place := l.place(row)
	says := place.StateName + ". " + place.DetailName
	if row.Says != "" {
		says += ": " + row.Says
	}
	if row.After != nil {
		says += ". " + row.After.Says + ": " + row.After.Title + " (" + row.After.ID + ")"
	} else if row.Detail != DetailByHand {
		says += ". What moves it next: " + row.Mover
	}
	return says
}
