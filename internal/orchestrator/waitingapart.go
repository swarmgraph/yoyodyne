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
	"slices"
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
func keepWaitsOnChildren(delivered []runstate.DeliveredWork, account *sweep.Result, pass string, openChildren map[string][]string, told map[string]bool) []runstate.DeliveredWork {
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
			item.WaitsOnDropped, item.WaitsOnDroppedTold = true, told[item.ID]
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
		if item.WaitsOnDropped && !item.WaitsOnDroppedTold {
			items = append(items, item.ID)
		}
	}
	if len(items) == 0 {
		return ""
	}
	return droppedSays("Your pass at "+pass.StartedAt.Local().Format("15:04 MST on January 2, 2006"), items)
}

// droppedInPass is what a further turn of a pass is told of the items its
// account so far said wait on their own child items where none was open, each
// once, and empty where there is nothing new to tell. told records the items
// told, so the pass's record does not have the next pass told again.
func droppedInPass(account *sweep.Result, openChildren map[string][]string, delivered []runstate.DeliveredWork, told map[string]bool) string {
	if account == nil {
		return ""
	}
	apart := map[string]bool{}
	for _, item := range delivered {
		apart[item.ID] = item.Apart
	}
	var items []string
	for _, left := range account.Left {
		id := strings.TrimSpace(left.Item)
		if told[id] || apart[id] || !account.LeftWaitingOnChildren(id) || len(openChildren[id]) > 0 {
			continue
		}
		told[id] = true
		items = append(items, id)
	}
	if len(items) == 0 {
		return ""
	}
	return droppedSays("Your last turn", items)
}

func droppedSays(who string, items []string) string {
	return fmt.Sprintf(`%s said in its "left" entry that %s waits on its own child items, but no child item of it was open, so the harness kept the entry as an ordinary left entry and does not list it apart. Say "waits_on":"children" only of an item with at least one open child item.`,
		who, strings.Join(items, ", "))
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

// PublicationConversations is the conversations' records, read for a document
// their role holds from being sent until a named item closes, or that the
// harness keeps until a waiting place frees (runstate.PendingWrite.Held). It
// is satisfied by *runstate.ConversationStore.
type PublicationConversations interface {
	Recorded() ([]runstate.Conversation, error)
}

// PublicationHeld is what the harness's own sending holds the document of a
// publication item on, in words, and empty where nothing holds it: its run was
// handed back or ended, or none is recorded. A record that cannot be read is
// the error, and the item is then listed as work to take. conversations may be
// nil, and then the holds kept on a conversation's record are not asked.
func PublicationHeld(runs PublicationRuns, conversations PublicationConversations, item string, filed DocumentFiled) (string, error) {
	write := filed.Write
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
	// The document is known by its id too, so a revision written after a run
	// handed it back is found on the conversation's record under its own write.
	artifactID := ""
	for _, state := range states {
		if state.Document != nil && state.Document.WriteID == write {
			artifactID = strings.TrimSpace(state.Document.Candidate.Artifact.ID)
			break
		}
	}
	if conversations != nil {
		recorded, err := conversations.Recorded()
		if err != nil {
			return "", fmt.Errorf("the documents the conversations keep held could not be read: %w", err)
		}
		if said := conversationHeld(recorded, item, filed, artifactID); said != "" {
			return said, nil
		}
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

// conversationHeld is what holds the item's document on a conversation's
// record: held by its role until a named item closes, or kept until a waiting
// place frees. The document is the filed write in the conversation that wrote
// it, a revision of the same document, or a write answering the item.
func conversationHeld(conversations []runstate.Conversation, item string, filed DocumentFiled, artifactID string) string {
	for _, conversation := range conversations {
		for _, write := range conversation.PendingWrites {
			if !write.Held() {
				continue
			}
			same := write.ID == filed.Write && (filed.Conversation == "" || write.WrittenInConversation(conversation.ConversationID) == filed.Conversation)
			if !same && !(artifactID != "" && strings.TrimSpace(write.Artifact) == artifactID) && !slices.Contains(write.Answers, item) {
				continue
			}
			if write.Hold != nil && strings.TrimSpace(write.Hold.UntilClosed) != "" {
				return fmt.Sprintf("its document %s is held from sending by its role until %s closes", write.ID, strings.TrimSpace(write.Hold.UntilClosed))
			}
			if write.WaitsForRoom {
				return fmt.Sprintf("its document %s is kept by the harness until a waiting place frees in conversation %s", write.ID, conversation.ConversationID)
			}
			return fmt.Sprintf("its document %s is held from sending by its role", write.ID)
		}
	}
	return ""
}
