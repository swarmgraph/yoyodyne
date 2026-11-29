package orchestrator

// The one report a day's wait in the merge queue earns
// (docs/designs/integration-through-a-merge-queue.md, "The order the queue
// takes entries in").
//
// The queue takes entries in the backlog's order: priority, then placement,
// then approval. With the age rule removed, an entry of low priority waits for
// as long as higher priority code keeps arriving, and the queue does not move
// it forward itself, because the order work is pulled in is the Lead Product
// Manager's. So once an entry has waited 24 hours since admission the harness
// files one report for her naming the entry, its work item, its priority and
// its wait; she raises its priority, places it first, or leaves it. The report
// is filed once for each entry and not again while it waits.

import (
	"context"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// mergeQueueLongWait is how long an entry waits, since admission, before the
// Lead Product Manager is told.
const mergeQueueLongWait = 24 * time.Hour

// MergeQueueLongWaitRecords is where the queue keeps which entries' long
// waits were reported. It is satisfied by *runstate.MergeQueueStore; queue
// records that do not satisfy it report no long wait.
type MergeQueueLongWaitRecords interface {
	LongWaits(key runstate.MergeQueueKey) (runstate.MergeQueueLongWaits, error)
	RecordLongWaits(ctx context.Context, key runstate.MergeQueueKey, waits runstate.MergeQueueLongWaits) error
}

// reportLongWaits files the one report each waiting entry earns once it has
// waited a day, and forgets entries that no longer wait. The choice gives each
// entry's place and priority, and unlanded names every entry still in the
// queue, including any passed over for this choice. Nothing here changes the choice, and a record
// that cannot be read or written reports nothing this time: the next pass
// tries again.
func (w MergeQueueWorker) reportLongWaits(ctx context.Context, key runstate.MergeQueueKey, waiting []runstate.MergeQueueEntry, unlanded map[string]bool, choice MergeQueueChoice) {
	records, ok := w.Queue.(MergeQueueLongWaitRecords)
	if !ok || w.Pipeline == nil || w.Pipeline.Reports == nil {
		return
	}
	now := w.now()
	var due []runstate.MergeQueueEntry
	for _, entry := range waiting {
		if now.Sub(entry.AdmittedAt) >= mergeQueueLongWait {
			due = append(due, entry)
		}
	}
	known, err := records.LongWaits(key)
	if err != nil {
		return
	}
	kept := runstate.MergeQueueLongWaits{Reported: map[string]time.Time{}}
	for entryID, at := range known.Reported {
		if unlanded[entryID] {
			kept.Reported[entryID] = at
		}
	}
	var fresh []runstate.MergeQueueEntry
	for _, entry := range due {
		if _, reported := kept.Reported[entry.EntryID]; !reported {
			fresh = append(fresh, entry)
			kept.Reported[entry.EntryID] = now
		}
	}
	if len(fresh) == 0 && len(kept.Reported) == len(known.Reported) {
		return
	}
	// The mark is written before the report is filed, so a process that stops
	// between the two never files it twice; a report that is not kept takes its
	// mark back.
	if err := records.RecordLongWaits(ctx, key, kept); err != nil {
		return
	}
	places := map[string]runstate.MergeQueueOrderPlace{}
	position := map[string]int{}
	for index, place := range choice.Places {
		places[place.EntryID], position[place.EntryID] = place, index+1
	}
	unkept := false
	for _, entry := range fresh {
		if !w.fileLongWait(key, entry, places[entry.EntryID], position[entry.EntryID], len(choice.Places), now) {
			delete(kept.Reported, entry.EntryID)
			unkept = true
		}
	}
	if unkept {
		_ = records.RecordLongWaits(ctx, key, kept)
	}
}

// longWaitMessage is the report's message: the entry, its work item, its
// priority, its place and how long it has waited, and what the Lead Product
// Manager can do about it.
func longWaitMessage(key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, place runstate.MergeQueueOrderPlace, position, of int, now time.Time) string {
	priority := "a priority that could not be read"
	if place.Priority != nil {
		priority = fmt.Sprintf("priority %d", *place.Priority)
	}
	where := ""
	if position > 0 {
		where = fmt.Sprintf(", and stands at place %d of %d in the queue's order (%s)", position, of, place.Rule)
	}
	item := entry.WorkItemID
	if entry.WorkItemTitle != "" {
		item = fmt.Sprintf("%s (%s)", entry.WorkItemTitle, entry.WorkItemID)
	}
	return fmt.Sprintf("Merge queue entry %s for %s on %s has waited %s since its change was approved at %s, at %s%s. The queue lands changes by priority, then placement, then approval, and does not move a long wait forward itself: raise its priority, place it first, or leave it to wait.",
		entry.EntryID, item, key.TargetBranch, waitedHours(now.Sub(entry.AdmittedAt)), entry.AdmittedAt.Local().Format("2006-01-02 15:04 MST"), priority, where)
}

// waitedHours is a wait of a day or more in whole hours.
func waitedHours(waited time.Duration) string {
	return fmt.Sprintf("%d hours", int(waited/time.Hour))
}

// fileLongWait files the report for one entry, for the Lead Product Manager,
// and reports whether it was kept.
func (w MergeQueueWorker) fileLongWait(key runstate.MergeQueueKey, entry runstate.MergeQueueEntry, place runstate.MergeQueueOrderPlace, position, of int, now time.Time) bool {
	p := w.Pipeline
	collected, err := report.Collect([]report.Entry{{
		Severity: report.SeverityWarning, For: domain.RoleProductManager,
		Message: oneline.Fold(longWaitMessage(key, entry, place, position, of, now), report.MaxMessageBytes),
	}}, report.Attribution{
		Role: report.HarnessReporter, RunID: entry.RunID, WorkItemID: entry.WorkItemID, Build: p.Build,
		ProductID: p.Config.Product.ID, RepositoryID: string(p.Config.Product.RepositoryID),
	}, now)
	if err != nil {
		return false
	}
	kept := false
	for _, reported := range collected {
		if p.Reports.Append(reported) == nil {
			kept = true
		}
	}
	return kept
}
