package director

import (
	"encoding/json"
	"fmt"
	"strings"
)

// workAnswer is the part of a factory's `yoyo status --json` answer that says
// what it is working on: the runs in flight, those paused, and the approved
// changes waiting to land. Like statusAnswer it is read leniently, by field
// name, because the factory may run another build.
type workAnswer struct {
	Standing *struct {
		Running        []workRun `json:"running"`
		RunningProblem string    `json:"running_problem"`
		PausedRuns     []workRun `json:"paused_runs"`
		// An item whose run's approved change waits in a merge queue is held
		// with merge_queued set, on the not-startable line or among the other
		// held items, whichever the factory's queue lists it under.
		NotStartable        []workHeld `json:"not_startable"`
		AlsoHeld            []workHeld `json:"also_held"`
		WaitingPullRequests *struct {
			Waiting []struct {
				Number     int    `json:"number"`
				WorkItemID string `json:"work_item_id"`
				Title      string `json:"title"`
			} `json:"waiting"`
		} `json:"waiting_pull_requests"`
	} `json:"standing"`
}

type workRun struct {
	RunID      string `json:"run_id"`
	WorkItemID string `json:"work_item_id"`
	Title      string `json:"title"`
	Phase      string `json:"phase"`
	// DocumentPublication marks a document publication rather than a
	// developer run.
	DocumentPublication bool `json:"document_publication"`
}

type workHeld struct {
	WorkItemID  string `json:"work_item_id"`
	Title       string `json:"title"`
	MergeQueued bool   `json:"merge_queued"`
}

// WorkOf says what a factory is working on, read from the status answer it
// already gave: each run in flight, each run paused, and each approved change
// waiting to land, by title with its item's id. Nothing else is read. An
// answer that says nothing about where the factory stands says so rather than
// that nothing is running.
func WorkOf(status json.RawMessage) string {
	var answer workAnswer
	if len(status) == 0 || json.Unmarshal(status, &answer) != nil || answer.Standing == nil {
		return "What it is working on could not be read from its status answer.\n"
	}
	s := answer.Standing
	var text strings.Builder
	switch {
	case s.RunningProblem != "":
		fmt.Fprintf(&text, "Runs in progress could not be read: %s\n", s.RunningProblem)
	case len(s.Running) == 0:
		text.WriteString("Runs in progress: none\n")
	default:
		text.WriteString("Runs in progress:\n")
		for _, run := range s.Running {
			line := "- " + named(run.Title, run.WorkItemID)
			if run.DocumentPublication {
				line += ", a document publication"
			}
			if run.Phase != "" {
				line += ", " + strings.ReplaceAll(run.Phase, "_", " ")
			}
			text.WriteString(line + " (run " + run.RunID + ")\n")
		}
	}
	if len(s.PausedRuns) > 0 {
		text.WriteString("Runs paused, holding no developer slot:\n")
		for _, run := range s.PausedRuns {
			text.WriteString("- " + named(run.Title, run.WorkItemID) + " (run " + run.RunID + ")\n")
		}
	}
	var landing []string
	seen := map[string]bool{}
	for _, held := range append(append([]workHeld{}, s.NotStartable...), s.AlsoHeld...) {
		if held.MergeQueued && !seen[held.WorkItemID] {
			seen[held.WorkItemID] = true
			landing = append(landing, "- "+named(held.Title, held.WorkItemID)+", waiting in the merge queue")
		}
	}
	if s.WaitingPullRequests != nil {
		for _, waiting := range s.WaitingPullRequests.Waiting {
			if !seen[waiting.WorkItemID] {
				seen[waiting.WorkItemID] = true
				landing = append(landing, fmt.Sprintf("- %s, pull request #%d waiting for a person to merge it", named(waiting.Title, waiting.WorkItemID), waiting.Number))
			}
		}
	}
	if len(landing) == 0 {
		text.WriteString("Approved changes waiting to land: none\n")
	} else {
		text.WriteString("Approved changes waiting to land:\n" + strings.Join(landing, "\n") + "\n")
	}
	return text.String()
}

// named is an item by its title with its id after it, or its id alone where
// the factory gave no title.
func named(title, id string) string {
	if title = strings.TrimSpace(title); title != "" {
		return title + " (" + id + ")"
	}
	return id + " (no title given)"
}
