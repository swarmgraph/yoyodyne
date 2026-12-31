package readmodel

// The states a work item can be in, the details within each, and the five
// steps its bars count, in words
// (docs/designs/every-work-item-and-its-state.md). This list is the one place
// they are written: the work items page's filter, its rows and its "What the
// states mean" are all drawn from it. Which of them one item is in is worked
// out in workitemplaces.go.

import (
	"fmt"
	"time"
)

// WorkItemStateKey names one main state, and WorkItemDetailKey one detail
// within it. A detail's key is its own across every state.
type (
	WorkItemStateKey  string
	WorkItemDetailKey string
)

const (
	WorkItemHeldBack  WorkItemStateKey = "held-back"
	WorkItemReady     WorkItemStateKey = "ready"
	WorkItemWorkedOn  WorkItemStateKey = "worked-on"
	WorkItemStopped   WorkItemStateKey = "stopped"
	WorkItemApproved  WorkItemStateKey = "approved"
	WorkItemMerged    WorkItemStateKey = "merged"
	WorkItemNotMerged WorkItemStateKey = "closed-not-merged"
)

const (
	DetailParked       WorkItemDetailKey = "parked"
	DetailNeedsDesign  WorkItemDetailKey = "needs-design"
	DetailComesAfter   WorkItemDetailKey = "comes-after"
	DetailCovered      WorkItemDetailKey = "covered"
	DetailConversation WorkItemDetailKey = "conversation"
	DetailPersonStep   WorkItemDetailKey = "person-step"
	DetailInstruction  WorkItemDetailKey = "instruction"
	DetailOutsideEpics WorkItemDetailKey = "outside-epics"
	DetailElsewhere    WorkItemDetailKey = "elsewhere"
	DetailUnreadable   WorkItemDetailKey = "unreadable"

	DetailNoSlot       WorkItemDetailKey = "no-slot"
	DetailSameFiles    WorkItemDetailKey = "same-files"
	DetailTriedAgain   WorkItemDetailKey = "tried-again"
	DetailStartsHeld   WorkItemDetailKey = "starts-held"
	DetailNotStarting  WorkItemDetailKey = "not-starting"
	DetailStarting     WorkItemDetailKey = "starting"
	DetailDeveloping   WorkItemDetailKey = "developing"
	DetailChecksHere   WorkItemDetailKey = "checks-here"
	DetailChecksGitHub WorkItemDetailKey = "checks-github"
	DetailAnswered     WorkItemDetailKey = "checks-answered"
	DetailInReview     WorkItemDetailKey = "in-review"
	DetailRepair       WorkItemDetailKey = "repair"
	DetailPaused       WorkItemDetailKey = "paused"
	DetailByHand       WorkItemDetailKey = "by-hand"

	DetailDesignFirst   WorkItemDetailKey = "design-first"
	DetailCannotBeMet   WorkItemDetailKey = "cannot-be-met"
	DetailNeedsDecision WorkItemDetailKey = "needs-decision"
	DetailWaitsDecided  WorkItemDetailKey = "waits-by-decision"
	DetailDecided       WorkItemDetailKey = "decided"

	DetailInQueue    WorkItemDetailKey = "in-queue"
	DetailLanding    WorkItemDetailKey = "landing"
	DetailHandedBack WorkItemDetailKey = "handed-back"

	DetailMerged    WorkItemDetailKey = "merged"
	DetailNotMerged WorkItemDetailKey = "no-merge-recorded"
)

// WorkItemState is one main state with its details. Number is the number the
// filter and the diagram give it, and zero for the one that has none; no row
// shows it.
type WorkItemState struct {
	Key    WorkItemStateKey `json:"key"`
	Number int              `json:"number,omitempty"`
	Name   string           `json:"name"`
	// Short is the name as it is said inside a sentence: "held back".
	Short   string           `json:"short"`
	Says    string           `json:"says"`
	Count   int              `json:"count"`
	Details []WorkItemDetail `json:"details"`
	// Finished marks a state of closed items, which are sent only when asked for.
	Finished bool `json:"finished,omitempty"`
}

// WorkItemDetail is one detail within a state. Hidden says the filter hides it
// until the reader asks for it.
type WorkItemDetail struct {
	Key    WorkItemDetailKey `json:"key"`
	Name   string            `json:"name"`
	Says   string            `json:"says"`
	Count  int               `json:"count"`
	Hidden bool              `json:"hidden,omitempty"`
}

// WorkItemStep is one of the five steps from filed to merged.
type WorkItemStep struct {
	Number int    `json:"number"`
	Name   string `json:"name"`
	Says   string `json:"says"`
}

// The steps, by the number of bars filled. stepUnknown fills none.
const (
	stepUnknown = iota
	stepHeldBack
	stepReady
	stepWorkedOn
	stepApproved
	stepMerged
)

// WorkItemStepsSay is what the five steps are not.
const WorkItemStepsSay = "The five bars show the step an item has reached. A step is not a share of the work done."

// WorkItemSteps is the five steps in order.
func WorkItemSteps() []WorkItemStep {
	return []WorkItemStep{
		{stepHeldBack, "Held back", "Something has to change before the item can start."},
		{stepReady, "Ready", "Nothing holds the item, and it has not started."},
		{stepWorkedOn, "Being worked on", "A run is writing the change, checking it, or having it reviewed."},
		{stepApproved, "Approved", "A reviewer approved the change, and it has not merged yet."},
		{stepMerged, "Merged", "The change is on the main branch, and the landing is on record."},
	}
}

// WorkItemStates is every state and detail in the order the filter lists them,
// with no counts.
func WorkItemStates() []WorkItemState {
	hidden := func(details ...WorkItemDetail) []WorkItemDetail {
		for at := range details {
			details[at].Hidden = true
		}
		return details
	}
	detail := func(key WorkItemDetailKey, name, says string) WorkItemDetail {
		return WorkItemDetail{Key: key, Name: name, Says: says}
	}
	return []WorkItemState{
		{Key: WorkItemHeldBack, Number: 1, Name: "Not started, held back", Short: "held back", Says: "The item cannot start until something else changes.",
			Details: append(hidden(
				detail(DetailParked, "Parked", "The Lead Product Manager set it aside, and releases it."),
				detail(DetailNeedsDesign, "Needs a design", "It waits for the architect to write its design."),
				detail(DetailComesAfter, "Comes after another item", "It starts once the item it comes after is finished."),
				detail(DetailCovered, "Covered by its own smaller pieces", "Its smaller pieces do the work, so it never starts itself."),
				detail(DetailConversation, "Done in a role's conversation", "A role does the work in its conversation, so no run starts."),
				detail(DetailPersonStep, "Needs a step only the operator can take", "It names a step a person has to take and record."),
				detail(DetailInstruction, "Paused by an instruction", "An instruction from the operator is not settled yet."),
				detail(DetailOutsideEpics, "Outside the open epics, or epic budget spent", "Only work in an open epic with budget left starts now."),
				detail(DetailElsewhere, "Waits on another factory, or on a missing part", "It needs something this repository does not have yet."),
			), detail(DetailUnreadable, "Cannot be read", "A record could not be read, so its state is not known. The row says which."))},
		{Key: WorkItemReady, Number: 2, Name: "Ready, not started", Short: "ready", Says: "Nothing holds the item itself.",
			Details: hidden(
				detail(DetailNoSlot, "No free slot", "Every developer slot is taken. The next free one takes the next item."),
				detail(DetailSameFiles, "Comes after work that changes the same files", "It starts once that work has ended, so the two do not conflict."),
				detail(DetailTriedAgain, "Left for another slot, or waiting to be tried again", "The scheduler passed it over for now and takes it up by itself."),
				detail(DetailStartsHeld, "New work is stopped for everything", "A hold, a limit or an outage stops every new start."),
				detail(DetailNotStarting, "Nothing is starting", "The row gives the reason on record, or says none is on record."),
			)},
		{Key: WorkItemWorkedOn, Number: 3, Name: "Being worked on", Short: "being worked on", Says: "A run is carrying the item, or somebody marked it as taken by hand.",
			Details: []WorkItemDetail{
				detail(DetailStarting, "Starting", "A run has taken it and has not begun the work."),
				detail(DetailDeveloping, "Being developed", "A developer is writing the change."),
				detail(DetailChecksHere, "In checks here", "The project's checks are running on this machine."),
				detail(DetailChecksGitHub, "In GitHub's checks", "GitHub is checking the change and has not answered."),
				detail(DetailAnswered, "GitHub's checks have answered, not taken up yet", "GitHub has finished, and the harness has to carry the change on."),
				detail(DetailInReview, "In review", "A reviewer is reading the change."),
				detail(DetailRepair, "Back with the developer for repair", "A check or the reviewer sent the change back."),
				detail(DetailPaused, "Paused for something outside it", "The run waits on something else, then carries on."),
				detail(DetailByHand, "Marked as taken by hand", "The tracker marks it in progress, and the harness has no run of it."),
			}},
		{Key: WorkItemStopped, Number: 4, Name: "Stopped", Short: "stopped", Says: "A run stopped before its change merged, and the item is held.",
			Details: []WorkItemDetail{
				detail(DetailDesignFirst, "Needs a design first", "The developer stopped because a design question has to be answered."),
				detail(DetailCannotBeMet, "Cannot be met as written", "A role said the item cannot be done as it stands."),
				detail(DetailNeedsDecision, "Needs a decision", "A run stopped, and somebody has to decide what happens. The row says who and what."),
				detail(DetailWaitsDecided, "Waiting, by decision", "The development manager decided to wait for another item, or until a set time."),
				detail(DetailDecided, "Decided, waiting for the harness to act", "The decision is recorded, and the harness has to carry it out."),
			}},
		{Key: WorkItemApproved, Number: 5, Name: "Approved", Short: "approved", Says: "A reviewer approved the change, and it is on its way to merging.",
			Details: []WorkItemDetail{
				detail(DetailInQueue, "In the merge queue", "The change waits for its turn to merge."),
				detail(DetailLanding, "Checked and reviewed again on latest main, or landing", "The change is being made ready on the latest main branch, or is merging."),
				detail(DetailHandedBack, "Handed back", "The merge queue could not merge it and gave it back for a decision."),
			}},
		{Key: WorkItemMerged, Number: 6, Name: "Merged", Short: "merged", Says: "The item is closed, and a landing is on record.", Finished: true,
			Details: hidden(detail(DetailMerged, "Merged, with the landing on record", "The records say its change, or work that did its job, landed."))},
		{Key: WorkItemNotMerged, Name: "Closed, no merge recorded", Short: "closed", Says: "The item is closed, and no record says a change of its landed.", Finished: true,
			Details: hidden(detail(DetailNotMerged, "Retired, or done with no merge on record", "It was retired, or finished without a landing anybody recorded."))},
	}
}

// WorkItemRow is one item as the page lists it. State, Detail and every
// sentence are worked out here; the page's script works out none of them.
type WorkItemRow struct {
	ID       string            `json:"id"`
	Title    string            `json:"title"`
	Priority int               `json:"priority"`
	State    WorkItemStateKey  `json:"state"`
	Detail   WorkItemDetailKey `json:"detail"`
	// Order is the item's place in the backlog's own order, over every item.
	Order int `json:"order"`
	// Says is the reason in words, where the records give one beyond the detail.
	Says string `json:"says,omitempty"`
	// Since is when the item entered the state, absent where nothing recorded
	// it; Filed is when the item was filed, which is never given as Since.
	Since *time.Time `json:"since,omitempty"`
	Filed *time.Time `json:"filed,omitempty"`
	// Mover is who or what moves the item next, in words, and After the item it
	// comes after, where another item is what moves it.
	Mover string         `json:"mover,omitempty"`
	After *WorkItemAfter `json:"after,omitempty"`
	// Step is how many of the five bars are filled, zero for a row with none,
	// and StepSays the same in words, empty only for a closed item with no merge.
	Step     int    `json:"step,omitempty"`
	StepSays string `json:"step_says,omitempty"`
	// PlacedFirst says the item is placed first among work of its priority.
	PlacedFirst string `json:"placed_first,omitempty"`
}

// WorkItemPlace is the state one item is in, with the names the page shows.
type WorkItemPlace struct {
	State      WorkItemStateKey  `json:"state"`
	Detail     WorkItemDetailKey `json:"detail"`
	StateName  string            `json:"state_name"`
	DetailName string            `json:"detail_name"`
	// Says is the row's reason, where the item needs no decision; a decision says
	// its own.
	Says string `json:"says,omitempty"`
}

// place is a row's state and detail with their names, and its reason.
func (l WorkItemList) place(row WorkItemRow) WorkItemPlace {
	place := WorkItemPlace{State: row.State, Detail: row.Detail}
	if _, asked := l.Decisions[row.ID]; !asked {
		place.Says = row.Says
	}
	for _, state := range l.States {
		for _, detail := range state.Details {
			if state.Key == row.State && detail.Key == row.Detail {
				place.StateName, place.DetailName = state.Name, detail.Name
			}
		}
	}
	return place
}

// OnCard adds to an item's card what this list knows of it: the state it is in,
// and what it asks where it needs a decision.
func (l WorkItemList) OnCard(item *WorkItem) {
	for _, row := range l.Items {
		if row.ID == item.ID {
			place := l.place(row)
			item.Placed = &place
			break
		}
	}
	if decision, needed := l.Decisions[item.ID]; needed {
		item.Decision = &decision
	}
}

// WorkItemAfter names the other item that moves this one, and Says how the two
// are tied: "Comes after", "Changes the same files as".
type WorkItemAfter struct {
	Says  string `json:"says"`
	ID    string `json:"id"`
	Title string `json:"title,omitempty"`
}

// WorkItemPriorityCount is how many items have one priority.
type WorkItemPriorityCount struct {
	Priority int `json:"priority"`
	Count    int `json:"count"`
}

// WorkItemList is every item the tracker holds, each in exactly one state, as
// one reading placed them. The states carry the counts, over every item
// whichever rows are sent.
type WorkItemList struct {
	ObservedAt time.Time               `json:"observed_at"`
	Total      int                     `json:"total"`
	States     []WorkItemState         `json:"states"`
	Priorities []WorkItemPriorityCount `json:"priorities"`
	Steps      []WorkItemStep          `json:"steps"`
	StepsSay   string                  `json:"steps_say"`
	// Moves is every way an item may go from one state or detail to another.
	Moves []WorkItemMove `json:"moves"`
	// Items is the rows sent; WithFinished says the closed ones are among them.
	Items        []WorkItemRow `json:"items"`
	WithFinished bool          `json:"with_finished"`
	// Decisions is what each item that needs a decision asks, whole, by item. A
	// row carries only who decides and the question; its card is given the rest.
	Decisions map[string]WorkItemDecision `json:"-"`
	// Publishing is the documents being published, which are not items and are
	// counted nowhere above, and PublishingProblem why it may be missing some.
	Publishing        []DocumentPublishing `json:"publishing"`
	PublishingProblem string               `json:"publishing_problem,omitempty"`
	// Problem says why the items could not be placed at all, and is empty for a
	// reading that placed them.
	Problem string `json:"problem,omitempty"`
}

// Unfinished is the list without its closed rows, which is what the page is
// first sent. The counts still cover every item.
func (l WorkItemList) Unfinished() WorkItemList {
	finished := map[WorkItemStateKey]bool{}
	for _, state := range l.States {
		finished[state.Key] = state.Finished
	}
	rows := make([]WorkItemRow, 0, len(l.Items))
	for _, row := range l.Items {
		if !finished[row.State] {
			rows = append(rows, row)
		}
	}
	l.Items, l.WithFinished = rows, false
	return l
}

// stepSays is the words beside the bars. afterStop is an item held back after a
// run that stopped, whose step is that run's.
func stepSays(state WorkItemStateKey, detail WorkItemDetailKey, step int, afterStop bool) string {
	switch {
	case state == WorkItemNotMerged:
		return ""
	case detail == DetailUnreadable, detail == DetailByHand:
		return "Step not known"
	case state == WorkItemStopped && step == stepUnknown:
		return "Stopped, step not known"
	case state == WorkItemStopped:
		return fmt.Sprintf("Stopped at step %d of 5", step)
	case afterStop:
		return fmt.Sprintf("Held at step %d of 5", step)
	}
	return fmt.Sprintf("Step %d of 5", step)
}
