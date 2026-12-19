package orchestrator

// Items a pass lists apart from the work to take
// (docs/designs/waiting-apart-in-a-pass.md).
//
// A role says, in a "left" entry, that an item waits only on its own open child
// items ("waits_on":"children"). The word is kept on the pass record's entry for
// the item, with the pass that said it and the children open then, only where
// the item has an open child when the account is read; otherwise it is dropped,
// the entry stands as an ordinary left entry, and the next pass is told. The
// next pass's reading is handed the word from the task's latest answered pass
// and lists the item apart while any child is still open, carrying the word
// forward; once the last child closes the item is back in the work to take,
// with a line naming the children that closed. An item listed apart is held
// from outside the role, so it is never counted as left and never brings the
// instruction to decide it again (repeatleave.go).

import (
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// CarriedWaits is, by item, the entry the task's latest answered pass recorded
// for each item its role said waits on its own open child items.
type CarriedWaits map[string]runstate.DeliveredWork

// carriedWaits reads the word from the task's latest pass that took a turn and
// gave its account. A pass that failed before its account is stepped over, so
// the word stands as the last account left it.
func carriedWaits(earlier []runstate.Sweep) CarriedWaits {
	pass, found := latestAnsweredPass(earlier)
	if !found {
		return nil
	}
	var carried CarriedWaits
	for _, item := range pass.Delivered {
		if item.WaitsOnChildren == "" {
			continue
		}
		if carried == nil {
			carried = CarriedWaits{}
		}
		carried[item.ID] = item
	}
	return carried
}

func latestAnsweredPass(earlier []runstate.Sweep) (runstate.Sweep, bool) {
	for i := len(earlier) - 1; i >= 0; i-- {
		if earlier[i].Turns > 0 && earlier[i].Result != nil {
			return earlier[i], true
		}
	}
	return runstate.Sweep{}, false
}

// keepWaitsOnChildren writes the role's word that an item it left waits on its
// own open child items onto that item's entry, naming this pass and the
// children open now, or marks it dropped where the item has none open. An item
// listed apart keeps what the reading carried forward.
func keepWaitsOnChildren(delivered []runstate.DeliveredWork, account *sweep.Result, pass string, openChildren map[string][]string) []runstate.DeliveredWork {
	if account == nil {
		return delivered
	}
	for i := range delivered {
		item := &delivered[i]
		if item.Apart || item.Taken || !account.LeftWaitingOnChildren(item.ID) {
			continue
		}
		children := openChildren[item.ID]
		if len(children) == 0 {
			item.WaitsOnDropped = true
			continue
		}
		item.WaitsOnChildren = pass
		item.OpenChildren, item.MoreOpenChildren = runstate.BoundedChildren(children)
	}
	return delivered
}

// droppedWaitsSaid is what a pass is told where the task's latest answered
// pass said an item waits on its own child items and the item had none open,
// and empty where it said nothing of the kind.
func droppedWaitsSaid(earlier []runstate.Sweep) string {
	pass, found := latestAnsweredPass(earlier)
	if !found {
		return ""
	}
	var items []string
	for _, item := range pass.Delivered {
		if item.WaitsOnDropped {
			items = append(items, item.ID)
		}
	}
	if len(items) == 0 {
		return ""
	}
	return fmt.Sprintf(`Your pass at %s said in its "left" entry that %s waits on its own child items, but no child item of it was open, so the harness kept the entry as an ordinary left entry and does not list it apart. Say "waits_on":"children" only of an item with at least one open child item.`,
		pass.StartedAt.Local().Format("15:04 MST on January 2, 2006"), strings.Join(items, ", "))
}

// WaitsOnChildrenSays is what an item listed apart for its open child items is
// said to wait on, from the children open now and how many more there are.
func WaitsOnChildrenSays(children []string, more int) string {
	said := "waits on its open child items " + joinedItems(children)
	if more > 0 {
		said += fmt.Sprintf(" and %d more", more)
	}
	return said
}

// ChildrenClosedSays is the line under an item back in the work to take once
// the children it waited on have closed: which, and the pass that recorded the
// word.
func ChildrenClosedSays(carried runstate.DeliveredWork) string {
	said := "Back in your work to take: every child item it waited on has closed"
	if children := carried.Children(); len(children) > 0 {
		said += ", the last of them " + joinedItems(children)
		if carried.MoreOpenChildren > 0 {
			said += fmt.Sprintf(" and %d more", carried.MoreOpenChildren)
		}
	}
	return said + ", since your pass " + carried.WaitsOnChildren + " said it waits on them."
}

func joinedItems(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// PublicationRuns is what says whether the harness holds a document from being
// sent: the runs recorded against its publication item, newest first, and the
// documents waiting for their publishing run to start. It is satisfied by
// *runstate.Store.
type PublicationRuns interface {
	Runs(workItemID string) ([]runstate.State, error)
	DocumentWaits() ([]runstate.DocumentWait, error)
}

// PublicationHeld is what the harness's own sending holds the document of a
// publication item on, in words, and empty where nothing holds it: its run was
// handed back or ended, or none is recorded. A record that cannot be read is
// the error, and the item is then listed as work to take.
func PublicationHeld(runs PublicationRuns, item, write string) (string, error) {
	waits, err := runs.DocumentWaits()
	if err != nil {
		return "", fmt.Errorf("the documents waiting for their publishing run could not be read: %w", err)
	}
	for _, wait := range waits {
		if wait.Document.WriteID == write {
			return fmt.Sprintf("its document %s is confirmed and has waited since %s for the harness to start its publishing run, attempt %d of at most %d",
				write, wait.Since.Local().Format("15:04 MST on January 2, 2006"), wait.Attempt+1, runstate.MaxDocumentAttempts), nil
		}
	}
	states, err := runs.Runs(item)
	if err != nil {
		return "", fmt.Errorf("the runs publishing its document could not be read: %w", err)
	}
	for _, state := range states {
		if state.Document == nil || state.Document.WriteID != write {
			continue
		}
		switch {
		case state.AwaitingMergeQueue():
			said := fmt.Sprintf("its document %s waits in the merge queue", write)
			if state.MergeQueue.TargetBranch != "" {
				said += " for " + state.MergeQueue.TargetBranch
			}
			if state.MergeQueue.EntryID != "" {
				said += " as entry " + state.MergeQueue.EntryID
			}
			if state.PullRequest != nil && state.PullRequest.Number > 0 {
				said += fmt.Sprintf(" on pull request #%d", state.PullRequest.Number)
			}
			return said + ", run " + state.RunID, nil
		case state.Status.InFlight():
			return fmt.Sprintf("run %s is publishing its document %s, started %s", state.RunID, write, state.StartedAt.Local().Format("15:04 MST on January 2, 2006")), nil
		}
		return "", nil
	}
	return "", nil
}
