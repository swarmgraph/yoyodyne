package orchestrator

// The list of changes the merge queue handed back for a conflict, and the files
// each holds: decision 2 of docs/designs/approved-changes-that-no-longer-merge.md,
// and the last of the further rules of the order in
// docs/designs/integration-through-a-merge-queue.md.
//
// A returned change is a code change the queue handed back for a conflict that
// has not landed since: its run's newest entry is that hand-back, or an entry
// admitted after it that still waits (the change has rejoined). It stops being
// one when that entry lands or is handed back for anything but a conflict, and
// when its run is neither waiting on the queue nor live — put to the development
// manager, or ended. Another hand-back for a conflict makes it one again, with
// two new hours.
//
// Every returned change stands in one list, worked out from the queue's and the
// runs' records at every choice and never kept apart from them: each time, the
// earliest handed back, by its latest hand-back for a conflict, of those whose
// dependencies among the returned changes are already in the list; where every
// one left depends on another left, the earliest of them all. A change with
// holding time left holds every file it changed at its hand-back — what its
// handed-back head changes against the target it conflicted with, so a file
// only its resolution changes is never held — unless a change ahead of it in the
// list that has time left shares any of them, holding or waiting itself; then it
// waits for that one. So one change at a time holds a file, and no ring of
// changes can wait for each other.
//
// A spell of holding is written on the run's record as it begins and as it
// ends (runstate.ConflictHoldRecorded), before the choice it decides, so the two
// hours are counted only while the change holds and go on being counted through
// a restart. So is the change ahead a change waits for, which status shows. The
// record can be written only while the run waits on the queue, because a live
// run's record is saved whole by the process running it. A change whose run is
// live still holds wherever the list says it does, and is charged for it without
// a record: a spell already open goes on being counted, and one that cannot be
// written as begun is counted from the start of its attempt, or from the end of
// its last spell where that came later (impliedFrom). Once the run waits on the
// queue again, a spell begun that way is written as begun then. A spell that
// ends while the run is live is left open on the record, so the change goes on
// being charged until the record can be written. Both err on the side of a
// shorter hold, never a longer one, so no hold lasts longer than its two hours.
//
// A returned change whose hold record, or whose files, cannot be read is left out
// of the list: it holds nothing and keeps no other change waiting.

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// returnedChange is one change in the list.
type returnedChange struct {
	run runstate.State
	// handedBack is the entry handed back for the conflict, base the target it
	// conflicted with, and at when.
	handedBack runstate.MergeQueueEntry
	base       string
	at         time.Time
	// rejoined is the entry the change rejoined the queue as, where it has.
	rejoined *runstate.MergeQueueEntry
	files    []string
	wait     runstate.ConflictWait
	// impliedFrom is when a spell the record cannot show began, for a change
	// whose run went live with no spell open, and zero otherwise.
	impliedFrom time.Time
	left        time.Duration
	holding     bool
	// waitsFor is the change ahead in the list that keeps this one from holding,
	// and shared the files they share.
	waitsFor *returnedChange
	shared   []string
}

func (c *returnedChange) item() string { return c.handedBack.WorkItemID }

// until is the latest the change's hold ends, read at now.
func (c *returnedChange) until(now time.Time) time.Time {
	if c.wait.HoldingSince != nil {
		return c.wait.Until
	}
	return now.Add(c.left)
}

// queueHolds is the list of returned changes a choice worked out, and the
// waiting entries their holds kept from it.
type queueHolds struct {
	list []*returnedChange
	held map[string]queueHeld
	// unreadable are the waiting entries whose files could not be read, which
	// are never held.
	unreadable []string
	// dependsOn says one item depends on another, directly or through the items
	// of other entries in the queue.
	dependsOn func(item, on string) bool
}

// queueHeld is one held entry: the change it is held for and the files they
// share.
type queueHeld struct {
	by    *returnedChange
	files []string
}

// find is the change handed back as entryID, where it stands in the list.
func (h *queueHolds) find(entryID string) (*returnedChange, bool) {
	if h == nil {
		return nil, false
	}
	for _, c := range h.list {
		if c.handedBack.EntryID == entryID {
			return c, true
		}
	}
	return nil, false
}

// heldFor is queueOrder.heldFor answered from these holds, so that an entry a
// hold keeps back never shares another entry's candidate
// (mergequeueshare.go). An answer given already is kept where it names a
// change.
func (h *queueHolds) heldFor(given func(runstate.MergeQueueEntry) string) func(runstate.MergeQueueEntry) string {
	return func(entry runstate.MergeQueueEntry) string {
		if given != nil {
			if by := given(entry); by != "" {
				return by
			}
		}
		if h == nil {
			return ""
		}
		hold, found := h.held[entry.EntryID]
		if !found || hold.by == nil {
			return ""
		}
		return fmt.Sprintf("%s (%s, run %s)", hold.by.handedBack.WorkItemTitle, hold.by.item(), hold.by.run.RunID)
	}
}

// returnedChanges is every returned change on key's queue, unordered.
func (o queueOrder) returnedChanges(ctx context.Context, key runstate.MergeQueueKey) []*returnedChange {
	if o.records == nil || o.pipeline.Store == nil || o.paths == nil {
		return nil
	}
	entries, err := o.records.Entries(key)
	if err != nil {
		return nil
	}
	entries = slices.Clone(entries)
	sort.SliceStable(entries, func(i, j int) bool { return entries[i].Order < entries[j].Order })
	byRun := map[string]*returnedChange{}
	var runs []string
	for _, entry := range entries {
		if _, seen := byRun[entry.RunID]; !seen {
			runs = append(runs, entry.RunID)
		}
		current := byRun[entry.RunID]
		landing, found, err := o.records.Landing(key, entry.EntryID)
		switch {
		case err != nil:
			// Nothing is known of it, so no hold rests on it.
			current = nil
		case !found || landing.Waiting():
			if current != nil && !entry.AdmittedAt.Before(current.at) {
				rejoined := entry
				current.rejoined = &rejoined
			}
		case landing.Handback != nil && landing.Handback.Conflict != nil:
			current = &returnedChange{handedBack: entry, base: landing.Handback.Conflict.TargetBase, at: landing.Handback.At.UTC()}
		default:
			current = nil
		}
		byRun[entry.RunID] = current
	}
	var changes []*returnedChange
	for _, runID := range runs {
		c := byRun[runID]
		if c == nil {
			continue
		}
		run, err := o.pipeline.Store.Load(runID)
		if err != nil || !(run.Status == runstate.StatusRunning || run.AwaitingMergeQueue()) {
			continue
		}
		wait, recorded := run.ConflictWaitFor(c.handedBack.EntryID)
		if recorded && wait.Unreadable != "" {
			continue
		}
		if !recorded {
			wait = runstate.ConflictWait{EntryID: c.handedBack.EntryID, Since: c.at, Until: c.at.Add(runstate.MaxConflictWait)}
		}
		files, err := o.paths(ctx, c.base, c.handedBack.Head())
		if files = nonBlankPaths(files); err != nil || len(files) == 0 {
			continue
		}
		c.run, c.wait, c.files = run, wait, files
		c.impliedFrom = impliedSpell(run, wait, c.handedBack.EntryID)
		c.left = c.holdLeft(o.now)
		changes = append(changes, c)
	}
	return changes
}

// impliedSpell is when a spell of holding the record does not show began, and
// zero where the record shows every spell. With no spell open, that is a run
// that is live now, or one whose record names an attempt for this hand-back
// that started after its last spell ended: it may have held while live, so it
// is charged from the latest of the hand-back, the end of its last spell and the
// start of that attempt.
func impliedSpell(run runstate.State, wait runstate.ConflictWait, entryID string) time.Time {
	if wait.HoldingSince != nil {
		return time.Time{}
	}
	from := wait.Since
	if wait.HoldEndedAt != nil && wait.HoldEndedAt.After(from) {
		from = *wait.HoldEndedAt
	}
	attempt := run.Reconciliation
	wentLive := attempt != nil && attempt.Handback == entryID && !attempt.UsedAt.Before(from)
	switch {
	case wentLive:
		return attempt.UsedAt.UTC()
	case !run.AwaitingMergeQueue():
		return from.UTC()
	}
	return time.Time{}
}

// holdLeft is the holding time left at now, counting a spell the record cannot
// show.
func (c *returnedChange) holdLeft(now time.Time) time.Duration {
	if c.impliedFrom.IsZero() {
		return c.wait.HoldLeft(now)
	}
	implied := c.wait
	implied.HoldingSince = &c.impliedFrom
	return implied.HoldLeft(now)
}

// returnedList puts the returned changes in the one list: each time the
// earliest handed back of those depending on no change still left, or the
// earliest of them all where every one left depends on another left.
func returnedList(changes []*returnedChange, dependsOn func(item, on string) bool) []*returnedChange {
	remaining := slices.Clone(changes)
	sort.SliceStable(remaining, func(i, j int) bool {
		if !remaining[i].at.Equal(remaining[j].at) {
			return remaining[i].at.Before(remaining[j].at)
		}
		return remaining[i].handedBack.Order < remaining[j].handedBack.Order
	})
	list := make([]*returnedChange, 0, len(remaining))
	for len(remaining) > 0 {
		next := 0
		for i, c := range remaining {
			waits := slices.ContainsFunc(remaining, func(other *returnedChange) bool {
				return other != c && other.item() != c.item() && dependsOn(c.item(), other.item())
			})
			if !waits {
				next = i
				break
			}
		}
		list = append(list, remaining[next])
		remaining = slices.Delete(remaining, next, next+1)
	}
	return list
}

// decideHolders says which changes in the list hold their files, and which
// wait for a change ahead of them.
func decideHolders(list []*returnedChange) {
	for i, c := range list {
		c.holding, c.waitsFor, c.shared = false, nil, nil
		if c.left <= 0 {
			continue
		}
		for _, ahead := range list[:i] {
			if ahead.left <= 0 {
				continue
			}
			if shared := sharedPaths(c.files, ahead.files); len(shared) > 0 {
				c.waitsFor, c.shared = ahead, shared
				break
			}
		}
		c.holding = c.waitsFor == nil
	}
}

// recordHolds writes on each run's record a spell of holding that begins or
// ends, and the change ahead a change waits for, before the choice it decides.
// A change whose run waits on the queue and whose spell could not be written as
// begun does not hold. A live run's record is not written; see the file comment.
func (o queueOrder) recordHolds(ctx context.Context, list []*returnedChange) {
	for _, c := range list {
		open := c.wait.HoldingSince != nil
		waitsToHold := c.waitsToHold()
		if c.holding == open && sameHeldFor(waitsToHold, c.wait.WaitsToHold) {
			continue
		}
		if !c.run.AwaitingMergeQueue() {
			// Held, or charged, without a record until the run can be written.
			continue
		}
		at := o.now
		if c.holding && !c.impliedFrom.IsZero() {
			at = c.impliedFrom
		}
		state, err := o.pipeline.Store.Update(ctx, c.run.RunID, runstate.ConflictHoldRecorded{
			EntryID: c.handedBack.EntryID, Since: c.at, Holding: c.holding, WaitsToHold: waitsToHold, At: at,
		})
		if err != nil {
			c.holding = c.holding && open
			continue
		}
		if wait, recorded := state.ConflictWaitFor(c.handedBack.EntryID); recorded && wait.Unreadable == "" {
			c.run, c.wait = state, wait
			c.impliedFrom = impliedSpell(state, wait, c.handedBack.EntryID)
			c.left = c.holdLeft(o.now)
		}
		c.holding = c.holding && c.wait.HoldingSince != nil
	}
}

// waitsToHold is the change ahead this one waits for, as its record names it,
// and nil where it waits for none.
func (c *returnedChange) waitsToHold() *runstate.ConflictWaitEntry {
	ahead := c.waitsFor
	if ahead == nil || c.holding {
		return nil
	}
	kept, _ := runstate.BoundConflictPaths(c.shared)
	return &runstate.ConflictWaitEntry{
		EntryID: ahead.handedBack.EntryID, Order: ahead.handedBack.Order, WorkItemID: ahead.item(),
		Title: oneline.Fold(ahead.handedBack.WorkItemTitle, runstate.MaxConflictWaitTextBytes-8), Paths: kept,
	}
}

// heldEntries is which of the waiting entries the holds keep from being
// chosen. Four kinds are never held: a returned change that has rejoined, an
// entry the holding change's item depends on, priority 0 code, and an entry
// whose files cannot be read. Neither is an entry already being built, checked
// or reviewed, which a hold never stops.
func (o queueOrder) heldEntries(list []*returnedChange, ranked []rankedEntry, files map[string][]string, dependsOn func(item, on string) bool) *queueHolds {
	holds := &queueHolds{list: list, held: map[string]queueHeld{}, dependsOn: dependsOn}
	var holders []*returnedChange
	rejoined := map[string]bool{}
	for _, c := range list {
		if c.holding {
			holders = append(holders, c)
		}
		if c.rejoined != nil {
			rejoined[c.rejoined.EntryID] = true
		}
	}
	if len(holders) == 0 {
		return holds
	}
	for _, r := range ranked {
		id := r.entry.EntryID
		if r.inProgress || rejoined[id] || (!r.document && r.readable && r.priority == 0) {
			continue
		}
		changed, read := files[id]
		if !read {
			holds.unreadable = append(holds.unreadable, id)
			continue
		}
		for _, c := range holders {
			if r.entry.WorkItemID != c.item() && dependsOn(c.item(), r.entry.WorkItemID) {
				continue
			}
			if shared := sharedPaths(changed, c.files); len(shared) > 0 {
				holds.held[id] = queueHeld{by: c, files: shared}
				break
			}
		}
	}
	return holds
}

// record is each held entry as the record of the choice names it.
func (h *queueHolds) record(waiting []runstate.MergeQueueEntry, now time.Time) []runstate.MergeQueueHeldEntry {
	if h == nil {
		return nil
	}
	var held []runstate.MergeQueueHeldEntry
	for _, entry := range waiting {
		hold, found := h.held[entry.EntryID]
		if !found {
			continue
		}
		held = append(held, runstate.MergeQueueHeldEntry{
			EntryID: entry.EntryID, ForRunID: hold.by.run.RunID, ForWorkItemID: hold.by.item(), ForTitle: hold.by.handedBack.WorkItemTitle,
			Files: slices.Clone(hold.files), Until: hold.by.until(now).UTC(),
		})
	}
	return held
}

// itemDependencies is dependsOn over the items the tracker last named as
// holding each item back, followed through items in the queue.
func itemDependencies(blockers map[string][]string) func(item, on string) bool {
	return func(item, on string) bool {
		if item == on {
			return false
		}
		seen := map[string]bool{item: true}
		next := []string{item}
		for len(next) > 0 {
			current := next[0]
			next = next[1:]
			for _, blocker := range blockers[current] {
				if blocker == on {
					return true
				}
				if !seen[blocker] {
					seen[blocker] = true
					next = append(next, blocker)
				}
			}
		}
		return false
	}
}

// sharedPaths is the paths in both lists, in the order of the first.
func sharedPaths(a, b []string) []string {
	var both []string
	for _, path := range a {
		if slices.Contains(b, path) && !slices.Contains(both, path) {
			both = append(both, path)
		}
	}
	return both
}

// nonBlankPaths is a listing of paths without blank lines, which are no path.
func nonBlankPaths(paths []string) []string {
	return slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return strings.TrimSpace(path) == "" })
}
