package readmodel

import (
	"context"
	"fmt"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// One status reading reads the record of named epics, their progress, the
// record of refused starts and the record of epic passes once each, and what
// each epic has cost once an epic, however many epics, members and outside
// items it asks about.
func TestOneReadingReadsEachEpicRecordOnceWhateverTheNumberOfMembers(t *testing.T) {
	t.Parallel()
	for _, size := range []int{2, 12} {
		root := t.TempDir()
		tracker := statusTracker{fakeTracker{byStatus: map[string][]beads.WorkItem{}}}
		add := func(id, status string) {
			item := beads.WorkItem{ID: id, Title: "Title " + id, Description: "Text of " + id, Status: status}
			tracker.byStatus[status] = append(tracker.byStatus[status], item)
			if status == "open" {
				tracker.ready = append(tracker.ready, item)
			}
		}
		var runs []runstate.State
		epics := 4
		for epic := range epics {
			id := fmt.Sprintf("yoyodyne-e%d", epic)
			add(id, "open")
			var members []string
			for member := range size {
				memberID := fmt.Sprintf("%s.%d", id, member+1)
				members = append(members, memberID)
				status := "open"
				if member%3 == 0 {
					status = "closed"
					// A run that was approved and then cancelled is done only by its
					// approved head being on the target branch.
					runs = append(runs, runstate.State{RunID: "run-" + memberID, WorkItemID: memberID, Status: runstate.StatusCancelled,
						StartedAt: hours(1), ReviewDecision: runstate.ReviewApprove, ReviewHeadCommit: fmt.Sprintf("%040x", epic*100+member+1), TargetBranch: "main"})
				}
				add(memberID, status)
			}
			if _, err := operatorOf(t, root).Start(epicscope.Naming{Epic: id, From: "terminal", Members: members}, afterKept); err != nil {
				t.Fatal(err)
			}
			if _, err := operatorOf(t, root).SetBudget(id, 40, afterKept); err != nil {
				t.Fatal(err)
			}
		}
		for outside := range 3 * size {
			add(fmt.Sprintf("yoyodyne-out%d", outside), "open")
		}
		sources := quietSources()
		sources.Tracker = tracker
		sources.Runs = runsOfItems{fakeRuns{recorded: runs}, map[string][]runstate.State{}}
		for _, run := range runs {
			sources.Runs.(runsOfItems).byItem[run.WorkItemID] = []runstate.State{run}
		}
		repository := &historyCounter{history: map[string]bool{}}
		for _, run := range runs {
			repository.history[run.ReviewHeadCommit] = true
		}
		sources.Remains = repository
		records := NewEpicRecords(root, "yoyodyne").(epicRecords).oneReading()
		sources.Epics = records
		standing := ReadStanding(context.Background(), sources)
		if standing.Epics == nil || len(standing.Epics.Open) != epics {
			t.Fatalf("with %d members an epic, the reading shows %+v", size, standing.Epics)
		}
		// The Blocked list asks the start rule about each entry's item, as the
		// rest of the reading asks about every member.
		for epic := range epics {
			for member := range size {
				item := fmt.Sprintf("yoyodyne-e%d.%d", epic, member+1)
				if decision := records.MayStart(maystart.Run(maystart.ContinueRun, item)); decision.Outside || !decision.MayStart() {
					t.Fatalf("member %s: %+v", item, decision)
				}
				if decision := records.MayStart(maystart.Run(maystart.ReadyWork, item)); !decision.MayStart() {
					t.Fatalf("member %s as ready work: %+v", item, decision)
				}
			}
		}
		for outside := range 3 * size {
			if decision := records.MayStart(maystart.Run(maystart.ContinueRun, fmt.Sprintf("yoyodyne-out%d", outside))); !decision.Outside {
				t.Fatalf("outside item %d: %+v", outside, decision)
			}
		}
		reads := records.reading.reads
		if reads.asks < 2*epics*size+3*size {
			t.Fatalf("with %d members an epic the records were asked of %d times", size, reads.asks)
		}
		if reads.named != 1 || reads.progress != 1 || reads.refusals != 1 || reads.wakes != 1 || reads.costs > epics {
			t.Fatalf("with %d members an epic the records were read %+v, want each once and one cost an epic", size, reads)
		}
		if repository.listed != 1 || repository.contains != 0 {
			t.Fatalf("with %d members an epic the target branch was listed %d times and %d commits were asked about on their own, want one listing", size, repository.listed, repository.contains)
		}
	}
}
