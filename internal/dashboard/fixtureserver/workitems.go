package main

import (
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// noWorkItems is the list of a tracker that holds none.
func noWorkItems(observed time.Time) *readmodel.WorkItemList {
	return &readmodel.WorkItemList{ObservedAt: observed, States: readmodel.WorkItemStates(), Steps: readmodel.WorkItemSteps(), StepsSay: readmodel.WorkItemStepsSay, Moves: readmodel.WorkItemMoves(),
		Items: []readmodel.WorkItemRow{}, Priorities: []readmodel.WorkItemPriorityCount{}, Publishing: []readmodel.DocumentPublishing{}}
}

// longWorkItems is everyWorkItem for the long sample: some rows with a title or a reason of
// the longest length or with no space in it, and as long a list of documents.
func longWorkItems(observed time.Time) *readmodel.WorkItemList {
	list := everyWorkItem(observed)
	for at := range list.Items {
		row := &list.Items[at]
		switch at % 4 {
		case 1:
			row.Title, row.Says = lengthenTitle(row.Title), lengthenTitle("It waits")
		case 3:
			row.Title += " " + unbroken(at)
		}
	}
	for at := len(list.Publishing); at < longEntries; at++ {
		each := list.Publishing[at%3]
		each.RunID, each.Title = fmt.Sprintf("run-example-%d", at+1), each.Title+" "+unbroken(at)
		list.Publishing = append(list.Publishing, each)
	}
	return list
}

// everyWorkItem is an invented list of work items for the main page: one
// in every detail of every state, and enough more that the ready ones run past
// the hundred rows the page draws at once. The states and their words are the
// read model's own; only the items are invented.
func everyWorkItem(observed time.Time) *readmodel.WorkItemList {
	steps := map[readmodel.WorkItemStateKey]int{readmodel.WorkItemHeldBack: 1, readmodel.WorkItemReady: 2, readmodel.WorkItemWorkedOn: 3,
		readmodel.WorkItemStopped: 3, readmodel.WorkItemApproved: 4, readmodel.WorkItemMerged: 5}
	list := &readmodel.WorkItemList{ObservedAt: observed, States: readmodel.WorkItemStates(), Steps: readmodel.WorkItemSteps(), StepsSay: readmodel.WorkItemStepsSay, Moves: readmodel.WorkItemMoves(),
		Decisions: map[string]readmodel.WorkItemDecision{}}
	filed := observed.Add(-72 * time.Hour)
	priorities := map[int]int{}
	for at := range list.States {
		state := &list.States[at]
		for within := range state.Details {
			detail := &state.Details[within]
			count := 1
			switch detail.Key {
			case readmodel.DetailNoSlot:
				count = 120
			case readmodel.DetailMerged:
				count = 40
			}
			for copied := range count {
				number := len(list.Items) + 1
				since := observed.Add(-time.Duration(number) * time.Hour)
				row := readmodel.WorkItemRow{ID: fmt.Sprintf("example-%d", number), Title: fmt.Sprintf("Example item %d, %s", number, detail.Name),
					Priority: number % 4, State: state.Key, Detail: detail.Key, Filed: &filed, Since: &since, Mover: "The harness",
					Step: steps[state.Key], StepSays: fmt.Sprintf("Step %d of 5", steps[state.Key])}
				switch {
				case detail.Key == readmodel.DetailUnreadable:
					row.Step, row.StepSays, row.Since, row.Says = 0, "Step not known", nil, "the record of its latest run is not JSON"
				case detail.Key == readmodel.DetailCovered:
					row.Step, row.StepSays = 3, "Held at step 3 of 5"
				case detail.Key == readmodel.DetailComesAfter:
					row.After = &readmodel.WorkItemAfter{Says: "Comes after", ID: "example-1", Title: "Example item 1, Parked"}
				case detail.Key == readmodel.DetailDecided:
					row.Step, row.StepSays = 4, "Stopped at step 4 of 5"
				case detail.Key == readmodel.DetailNeedsDecision:
					row.StepSays = "Stopped at step 3 of 5"
					decision := readmodel.WorkItemDecision{Decider: "The development manager decides",
						Asks:     "The reviewer did not approve the change. Should the developer answer the findings, or should the item start over?",
						Happened: "The reviewer did not approve the change. The record says: the list loses its order when it is read again.",
						Choices: []readmodel.WorkItemChoice{{Name: "Carry on with the same run", Follows: "The developer goes on from the change the run kept."},
							{Name: "Run the item again", Follows: "A new run starts the item."}}, Since: &since}
					row.Mover, row.Says = decision.Decider, decision.Asks
					list.Decisions[row.ID] = decision
				case detail.Key == readmodel.DetailByHand:
					row.Step, row.StepSays, row.Mover = 0, "Step not known", "Nobody"
					row.Says = "marked in progress under the name Ada, since when is not recorded; the harness has no run of it; the mark clears when the item is closed or put back to open, or when a run takes it"
				case state.Key == readmodel.WorkItemStopped:
					row.StepSays = "Stopped at step 3 of 5"
				case detail.Key == readmodel.DetailNoSlot && copied == 0:
					row.Title = "Let a reader save a search with <b>filters</b>"
				case state.Key == readmodel.WorkItemNotMerged:
					row.Step, row.StepSays, row.Mover = 0, "", "Nobody"
				}
				list.Items = append(list.Items, row)
				detail.Count++
				state.Count++
				priorities[row.Priority]++
			}
		}
	}
	list.Total, list.WithFinished = len(list.Items), true
	// The backlog's order: by priority, then as they were filed.
	for priority := range 4 {
		list.Priorities = append(list.Priorities, readmodel.WorkItemPriorityCount{Priority: priority, Count: priorities[priority]})
	}
	ordered := make([]readmodel.WorkItemRow, 0, len(list.Items))
	for priority := range 4 {
		for _, row := range list.Items {
			if row.Priority == priority {
				row.Order = len(ordered)
				ordered = append(ordered, row)
			}
		}
	}
	list.Items = ordered
	reviewing, queued := observed.Add(-25*time.Minute), observed.Add(-5*time.Minute)
	list.Publishing = []readmodel.DocumentPublishing{
		{RunID: "run-example-1", ID: "example-design", Title: "Example <b>design</b>", Address: readmodel.DocumentAddress("example-design"), Step: "In review", Since: &reviewing,
			Run: &readmodel.RunningRun{RunID: "run-example-1", Backend: "claude-code", Model: "claude-opus-5", Account: "default", StartedAt: reviewing, Elapsed: 25 * time.Minute, CostUSD: 1.25}},
		{RunID: "run-example-2", ID: "example-new-guide", Title: "Example new guide", NoPage: "not on the main branch yet", Step: "In the merge queue: waiting for its turn", Since: &queued},
		{RunID: "run-example-3", ID: "example-decision", Title: "Example decision", Address: readmodel.DocumentAddress("example-decision"), Step: "Being prepared",
			Run: &readmodel.RunningRun{RunID: "run-example-3", StartedAt: queued, Elapsed: 5 * time.Minute, UnknownCost: "no priced invocation is recorded for it yet"}},
	}
	return list
}
