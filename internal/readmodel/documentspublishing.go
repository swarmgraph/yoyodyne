package readmodel

// The documents being published, listed below the work items view because no
// work item stands for one (docs/designs/every-work-item-and-its-state.md).
// A document's publishing run says so in its own record, in flight or with its
// approved change in a merge queue, and is placed the way a work item's run is.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// DocumentPublishing is one document on its way to the main branch.
type DocumentPublishing struct {
	RunID string `json:"run_id"`
	ID    string `json:"id,omitempty"`
	Title string `json:"title"`
	// Address is the document's own page, and NoPage why it has none. One of
	// the two is set.
	Address string `json:"address,omitempty"`
	NoPage  string `json:"no_page,omitempty"`
	// Step is where the publishing stands, in words, and Since when that step
	// began, absent where nothing recorded it.
	Step  string     `json:"step"`
	Since *time.Time `json:"since,omitempty"`
	// Run is the run in flight that publishes it, with its cost and time, and
	// absent where none is.
	Run *RunningRun `json:"run,omitempty"`
}

// readPublishing is every document being published, the one longest in its step
// first and those with no recorded time last, and why the list may be short,
// empty where it is whole.
func (p *workItemPlacer) readPublishing() ([]DocumentPublishing, string) {
	documents, problems := []DocumentPublishing{}, []string{}
	note := func(problem string) {
		if problem != "" && !slices.Contains(problems, problem) {
			problems = append(problems, problem)
		}
	}
	note(p.standing.RunningProblem)
	note(p.standing.MergeQueuesProblem)
	seen := map[string]bool{}
	for _, run := range p.standing.Running {
		if !run.DocumentPublication || seen[run.RunID] {
			continue
		}
		seen[run.RunID] = true
		state, err := p.recordOf(run.RunID)
		if err != nil {
			note(fmt.Sprintf("the record of run %s, which is publishing %s, could not be read: %v", run.RunID, run.Publishes, err))
			continue
		}
		at := p.placeRun(run)
		line := publishing(state, publishingStep(at), at.since)
		line.Run = &run
		documents = append(documents, line)
	}
	for _, queue := range p.standing.MergeQueues {
		for _, entry := range queue.Entries {
			if entry.Finished() || seen[entry.RunID] {
				continue
			}
			seen[entry.RunID] = true
			if _, item := p.items[entry.WorkItemID]; item {
				continue
			}
			state, err := p.recordOf(entry.RunID)
			if err != nil {
				note(fmt.Sprintf("the record of run %s, whose change is in the merge queue, could not be read: %v", entry.RunID, err))
				continue
			}
			if state.Document == nil && state.Headers == nil {
				continue
			}
			at := p.placeQueued(beads.WorkItem{}, state, backlog.Hold{})
			step := "In the merge queue"
			if at.says != "" {
				step += ": " + at.says
			}
			documents = append(documents, publishing(state, step, at.since))
		}
	}
	// A confirmed document whose run has not started, and one held after
	// returned runs, are on their way too: no run in flight carries either.
	note(p.standing.DocumentsWaitingProblem)
	for _, wait := range p.standing.DocumentsWaitingForSlot {
		why := cmp.Or(wait.Outside, wait.Behind, "a document landing to free")
		documents = append(documents, notStarted(wait.RunID, wait.DocumentID, wait.Title, "Waiting to start: "+why, wait.Since))
	}
	note(p.standing.DocumentsHeldProblem)
	for _, held := range p.standing.DocumentsHeld {
		documents = append(documents, notStarted(held.LastRun, held.Document, held.Title, "Held for the development manager: "+held.Why, held.Since))
	}
	slices.SortFunc(documents, func(a, b DocumentPublishing) int {
		switch {
		case a.Since == nil && b.Since != nil:
			return 1
		case a.Since != nil && b.Since == nil:
			return -1
		case a.Since != nil && !a.Since.Equal(*b.Since):
			return a.Since.Compare(*b.Since)
		}
		return cmp.Compare(a.RunID, b.RunID)
	})
	return documents, strings.Join(problems, "; ")
}

// publishingStep is where an in-flight publishing run stands, in the names the
// work items' states have, but for the steps those word for a developer.
func publishingStep(at placed) string {
	step := ""
	switch at.detail {
	case DetailDeveloping, DetailRepair:
		return "Being prepared"
	case DetailLanding:
		step = "Approved, and landing"
	default:
		for _, state := range WorkItemStates() {
			for _, detail := range state.Details {
				if detail.Key == at.detail {
					step = detail.Name
				}
			}
		}
	}
	if at.says != "" {
		step += ": " + at.says
	}
	return step
}

// notStarted is the line of a document no run is publishing now.
func notStarted(runID, id, title, step string, since time.Time) DocumentPublishing {
	line := DocumentPublishing{RunID: runID, ID: id, Title: cmp.Or(strings.TrimSpace(title), id, "A document its record does not name"),
		NoPage: "no run is publishing it now", Step: singleLine(step, maxRowSaysBytes)}
	if !since.IsZero() {
		at := since.UTC()
		line.Since = &at
	}
	return line
}

// publishing is one document's line. A document has a page once a copy of it
// is on the main branch: the file its candidate replaces, or the candidate
// itself once it has landed.
func publishing(run runstate.State, step string, since time.Time) DocumentPublishing {
	line := DocumentPublishing{RunID: run.RunID, Step: singleLine(step, maxRowSaysBytes)}
	if !since.IsZero() {
		at := since.UTC()
		line.Since = &at
	}
	if run.Document == nil {
		line.Title, line.NoPage = "The week's moves of document headers", "a change to many documents, so it has no page"
		return line
	}
	candidate := run.Document.Candidate
	line.ID = candidate.Artifact.ID
	line.Title = cmp.Or(strings.TrimSpace(candidate.Artifact.Title), line.ID, "A document its record does not name")
	switch {
	case !ValidDocumentID(line.ID):
		line.NoPage = "its record does not name its page"
	case candidate.Artifact.Kind == artifact.KindInvariant:
		line.NoPage = "an architectural invariant has no page here"
	case candidate.Before == "" && run.Integration == nil:
		line.NoPage = "not on the main branch yet"
	default:
		line.Address = DocumentAddress(line.ID)
	}
	return line
}
