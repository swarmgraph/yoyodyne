package orchestrator

// What comes before the attempt to bring a change up to date after the merge
// queue handed it back for a conflict: decision 2 of
// docs/designs/approved-changes-that-no-longer-merge.md.
//
// The attempt starts once the change holds the files it changes
// (mergequeuehold.go), so that no other entry on them can be chosen while it is
// brought up to date. While it holds them it waits for two things only: a
// candidate on them already being built, checked or reviewed, and a waiting
// entry on them its item depends on. While a change ahead of it in the list of
// returned changes keeps it from holding, it waits for that one. Its two hours
// of holding being used, a record of its hold that cannot be read, and a queue
// that cannot be read each end the wait, because starting costs one attempt and
// loses no work.
//
// The wait is asked about each time the hand-back is tried again, which is every
// pass of the queue and, while a candidate is verified, every targetWatchEvery
// (handBackConflictsUnder). The run has ended and holds no developer slot
// meanwhile. Its record is written before what it decides
// (runstate.ConflictWait).
//
// Once nothing is waited for, the approved head is merged onto the target as it
// then stands. Where it merges, the change is admitted to the queue again at
// that head, its hold goes on, and no developer session starts and no attempt is
// used. Where it does not, the attempt is made, and a change that finds every
// developer slot taken asks for the next free one on its record, which a pull
// leaves for it ahead of fresh work (slotsOwedToReturned).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/queuemode"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// slotAskAgain is how old a recorded request for a slot grows before it is made
// again. It is well under runstate.ConflictSlotAskHeld, so a request made at
// every look never lapses.
const slotAskAgain = 2 * time.Minute

// MergeQueueReturnRecords is the queue a returned change is placed in and
// rejoins. It is satisfied by *runstate.MergeQueueStore.
type MergeQueueReturnRecords interface {
	runstate.MergeQueueAdmitter
	queueLandingRecords
}

// MergeQueueReturns is the queue as a returned change asks about it: which
// entries it waits for, whether it merges again, and how it rejoins.
type MergeQueueReturns struct {
	Pipeline *Pipeline
	Queue    MergeQueueReturnRecords
	Git      MergeQueueLander
	Forge    publish.QueueCapabilityReader
	Harness  queuemode.Harness
}

// conflictHold is where a returned change stands when its attempt to be brought
// up to date is asked about (mergequeuehold.go).
type conflictHold struct {
	// listed says the change stands in the list of returned changes; one that
	// does not holds nothing, because its record of holding or the files it
	// changes could not be read.
	listed  bool
	holding bool
	left    time.Duration
	// wait is the change's hold as its run's record has it once the choice that
	// worked this out wrote what it had to.
	wait runstate.ConflictWait
	// waitsToHold is the change ahead of it in the list it waits for, and ahead
	// the entries the attempt waits for while it holds: a candidate on its files
	// already under way, and a waiting entry on them its item depends on.
	waitsToHold *runstate.ConflictWaitEntry
	ahead       []runstate.ConflictWaitEntry
}

// Hold is where the returned change stands in the list, and what its attempt
// waits for.
func (r MergeQueueReturns) Hold(ctx context.Context, returned runstate.MergeQueueEntry, now time.Time) (conflictHold, error) {
	key := returned.Key()
	entries, err := r.Queue.Entries(key)
	if err != nil {
		return conflictHold{}, err
	}
	var candidates []runstate.MergeQueueEntry
	generations := map[string][]runstate.MergeQueueGeneration{}
	underWay, unlanded := map[string]bool{}, map[string]bool{}
	for _, entry := range runstate.MergeQueueWorkOrder(entries) {
		landing, _, err := r.Queue.Landing(key, entry.EntryID)
		if err != nil || !landing.Waiting() {
			continue
		}
		attempt, attempted := landing.Current()
		if attempted && attempt.Landed != nil {
			continue
		}
		built, err := r.Queue.Generations(key, entry.EntryID)
		underWay[entry.EntryID] = attempted && attempt.SetAside == nil
		if err == nil && !underWay[entry.EntryID] && len(built) > 0 && built[len(built)-1].WaitsOnTarget() {
			// The queue passes it over until the target passes a check, so it is
			// not what the queue takes next.
			continue
		}
		unlanded[entry.EntryID] = true
		generations[entry.EntryID] = built
		candidates = append(candidates, entry)
	}
	started := map[string]bool{}
	onTarget := targetOnce(ctx, r.Git.TargetCommit, key.TargetBranch)
	for _, entry := range candidates {
		started[entry.EntryID] = underWay[entry.EntryID] || entryInProgress(generations[entry.EntryID], unlanded, onTarget)
	}
	order := queueOrder{pipeline: r.Pipeline, paths: r.Git.CandidatePaths, now: now.UTC(), lastLandedDocument: lastLandingWasDocument(r.Queue, key, ""), records: r.Queue}
	choice, _ := order.pickOn(ctx, key, candidates, started)
	if ctx.Err() != nil {
		return conflictHold{}, ctx.Err()
	}
	c, found := choice.holds.find(returned.EntryID)
	if !found {
		return conflictHold{}, nil
	}
	hold := conflictHold{listed: true, holding: c.holding, left: c.left, wait: c.wait}
	if c.waitsFor != nil {
		hold.waitsToHold = c.waitsToHold()
		return hold, nil
	}
	if !c.holding {
		return hold, nil
	}
	byID := map[string]runstate.MergeQueueEntry{}
	for _, entry := range candidates {
		byID[entry.EntryID] = entry
	}
	for _, id := range choice.Order {
		entry, waiting := byID[id]
		depends := entry.WorkItemID != returned.WorkItemID && choice.holds.dependsOn(returned.WorkItemID, entry.WorkItemID)
		if !waiting || (!started[id] && !depends) {
			continue
		}
		if shared := sharedPaths(r.changes(ctx, order, entry), c.files); len(shared) > 0 {
			kept, _ := runstate.BoundConflictPaths(shared)
			hold.ahead = append(hold.ahead, runstate.ConflictWaitEntry{
				EntryID: entry.EntryID, Order: entry.Order, WorkItemID: entry.WorkItemID,
				Title: oneline.Fold(entry.WorkItemTitle, runstate.MaxConflictWaitTextBytes-8), Paths: kept,
			})
		}
	}
	return hold, nil
}

// changes is what an entry's change changes, and nothing where that cannot be
// read.
func (r MergeQueueReturns) changes(ctx context.Context, order queueOrder, entry runstate.MergeQueueEntry) []string {
	run, err := r.Pipeline.Store.Load(entry.RunID)
	if err != nil {
		return nil
	}
	changed, _ := order.entryPaths(ctx, entry, run)
	return changed
}

// Merges reports whether the returned head merges onto the target as it stands.
func (r MergeQueueReturns) Merges(ctx context.Context, returned runstate.MergeQueueEntry) (bool, error) {
	target, err := r.Git.TargetCommit(ctx, returned.TargetBranch)
	if err != nil {
		return false, err
	}
	_, err = r.Git.MergeTree(ctx, target, returned.Head())
	var conflict *gitworktree.QueueCandidateConflict
	if errors.As(err, &conflict) {
		return false, nil
	}
	return err == nil, err
}

// Rejoined is the entry that took the returned one's place, where the run has
// been admitted again since.
func (r MergeQueueReturns) Rejoined(returned runstate.MergeQueueEntry) (runstate.MergeQueueEntry, bool, error) {
	entries, err := r.Queue.Entries(returned.Key())
	if err != nil {
		return runstate.MergeQueueEntry{}, false, err
	}
	for _, entry := range entries {
		if entry.Supersedes == returned.EntryID {
			return entry, true, nil
		}
	}
	return runstate.MergeQueueEntry{}, false, nil
}

// Rejoin admits the returned change again at the same approved head. What it
// answers says the entry, or why the queue will not take the change now.
func (r MergeQueueReturns) Rejoin(ctx context.Context, returned runstate.MergeQueueEntry, run runstate.State, now time.Time) (queuemode.Admitted, error) {
	admitter := queuemode.Admitter{Queue: r.Queue, Forge: r.Forge, Harness: r.Harness, Now: func() time.Time { return now }}
	// A resolution admitted on the approval of the head it resolves has the
	// harness's queue review its candidate, so it goes back to that queue only.
	if (run.ChecksPassed != nil && run.ChecksPassed.WholeLeftToQueue) || returned.ResolvedHead != "" {
		admitter.Only = runstate.MergeQueueHarness
	}
	return admitter.Admit(ctx, runstate.MergeQueueAdmission{
		Key: returned.Key(), WorkItemID: returned.WorkItemID, WorkItemTitle: returned.WorkItemTitle, RunID: returned.RunID,
		Publication: returned.Publication, ApprovedHead: returned.ApprovedHead, ResolvedHead: returned.ResolvedHead, Resolution: returned.Resolution,
		IntegrationPolicy: returned.IntegrationPolicy, At: now,
	})
}

// waitForAhead holds the attempt to bring the change up to date until it holds
// its files and nothing it waits for is left. It returns the wait as recorded,
// or MergeQueueCatchUpWaiting while it lasts.
func (h MergeQueueRunHandback) waitForAhead(ctx context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback, state runstate.State) (runstate.ConflictWait, error) {
	now := h.now().UTC()
	wait, recorded := state.ConflictWaitFor(entry.EntryID)
	fresh := runstate.ConflictWait{EntryID: entry.EntryID, Since: handback.At.UTC(), Until: handback.At.UTC().Add(runstate.MaxConflictWait)}
	var why string
	switch {
	case recorded && wait.Unreadable != "":
		why = "the record of what it waited for could not be read: " + wait.Unreadable
		wait = fresh
	case recorded && wait.EndedAt != nil:
		return wait, nil
	case !recorded:
		wait = fresh
	}
	if why == "" {
		hold, err := h.Returns.Hold(ctx, entry, now)
		if hold.listed {
			wait.HoldUsed, wait.HoldingSince, wait.Until = hold.wait.HoldUsed, hold.wait.HoldingSince, hold.wait.Until
		}
		switch {
		case ctx.Err() != nil:
			return wait, ctx.Err()
		case err != nil:
			why = "what it waits for could not be read: " + err.Error()
		case !hold.listed:
			why = "it holds no files, because its record of holding them or the files it changes could not be read"
		case hold.left <= 0:
			why = "the two hours it holds its files for had been used"
		case hold.waitsToHold == nil && !hold.holding:
			why = "its hold on the files it changes could not be recorded"
		case hold.waitsToHold == nil && len(hold.ahead) == 0:
			why = "it holds the files it changes, and no candidate on them is under way and no entry its item depends on changes them"
		default:
			ahead := hold.ahead
			omitted := max(len(ahead)-runstate.MaxConflictWaitAhead, 0)
			ahead = ahead[:len(ahead)-omitted]
			if !recorded || omitted != wait.Omitted || !slices.EqualFunc(ahead, wait.Ahead, sameWaitedEntry) || !sameHeldFor(hold.waitsToHold, wait.WaitsToHold) {
				wait.Ahead, wait.Omitted, wait.WaitsToHold = ahead, omitted, hold.waitsToHold
				if err := h.recordWait(ctx, entry, wait); err != nil {
					return wait, err
				}
			}
			return wait, MergeQueueCatchUpWaiting{RunID: entry.RunID, TargetBranch: entry.TargetBranch, Why: wait.Says()}
		}
	}
	wait.EndedAt, wait.Ended = &now, oneline.Fold(why, runstate.MaxConflictWaitTextBytes-8)
	return wait, h.recordWait(ctx, entry, wait)
}

func sameHeldFor(a, b *runstate.ConflictWaitEntry) bool {
	if a == nil || b == nil {
		return a == b
	}
	return sameWaitedEntry(*a, *b)
}

func sameWaitedEntry(a, b runstate.ConflictWaitEntry) bool {
	return a.EntryID == b.EntryID && slices.Equal(a.Paths, b.Paths)
}

func (h MergeQueueRunHandback) recordWait(ctx context.Context, entry runstate.MergeQueueEntry, wait runstate.ConflictWait) error {
	if _, err := h.CatchUp.Update(ctx, entry.RunID, runstate.ConflictWaitRecorded{Wait: wait, At: h.now()}); err != nil {
		return fmt.Errorf("record on run %s what its returned change waits for: %w", entry.RunID, err)
	}
	return nil
}

// askForSlot records that the returned change found every developer slot
// taken, so the next one to free is left for it. The record is an aid: where it
// cannot be written, the change still tries again at the next look.
func (h MergeQueueRunHandback) askForSlot(ctx context.Context, entry runstate.MergeQueueEntry, wait runstate.ConflictWait) {
	now := h.now().UTC()
	if wait.EndedAt == nil || (wait.SlotAskedAt != nil && now.Sub(*wait.SlotAskedAt) < slotAskAgain) {
		return
	}
	wait.SlotAskedAt = &now
	_ = h.recordWait(ctx, entry, wait)
}

// rejoin puts a returned change that merges again back in the queue, and
// reports whether it did. Its caller holds the run.
func (h MergeQueueRunHandback) rejoin(ctx context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback, run runstate.State, wait runstate.ConflictWait, marker string) (bool, error) {
	merges, err := h.Returns.Merges(ctx, entry)
	if err != nil {
		return false, fmt.Errorf("try whether the approved head of run %s merges onto %s again: %w", entry.RunID, entry.TargetBranch, err)
	}
	if !merges || handback.Head() != run.HarnessCommit || entry.Head() != run.HarnessCommit {
		return false, nil
	}
	admitted, err := h.Returns.Rejoin(ctx, entry, run, h.now().UTC())
	switch {
	case err != nil:
		return false, fmt.Errorf("admit the approved change of run %s to the merge queue again: %w", entry.RunID, err)
	case admitted.Hold != nil:
		return false, MergeQueueCatchUpWaiting{RunID: entry.RunID, TargetBranch: entry.TargetBranch,
			Why: "the change merges again, and the queue cannot take it now: " + strings.TrimSpace(admitted.Hold.Requirement)}
	case admitted.Elsewhere != "":
		return false, nil
	}
	return true, h.recordRejoined(ctx, entry, handback, admitted.Entry, wait, marker)
}

// recordRejoined writes the new entry on the run and tells the item, each once.
func (h MergeQueueRunHandback) recordRejoined(ctx context.Context, entry runstate.MergeQueueEntry, handback runstate.MergeQueueHandback, rejoined runstate.MergeQueueEntry, wait runstate.ConflictWait, marker string) error {
	now := h.now().UTC()
	if wait.EntryID != entry.EntryID || wait.EndedAt == nil {
		wait = runstate.ConflictWait{EntryID: entry.EntryID, Since: handback.At.UTC(), Until: handback.At.UTC().Add(runstate.MaxConflictWait),
			EndedAt: &now, Ended: "the change is back in the queue"}
	}
	wait.Rejoined, wait.SlotAskedAt = rejoined.EntryID, nil
	state, err := h.CatchUp.Update(ctx, entry.RunID, runstate.RejoinedMergeQueue{
		From: entry.EntryID, Record: rejoined.AdmissionRecord(), Handback: queueConflictHandback(entry, *handback.Conflict, handback.At), Wait: wait, At: now,
	})
	if err != nil {
		return fmt.Errorf("record on run %s that its change is back in the merge queue: %w", entry.RunID, err)
	}
	if state.ConflictWait == nil || state.ConflictWait.Rejoined != rejoined.EntryID {
		// The run was admitted again through an attempt, or has moved on since;
		// nothing here is owed to its item.
		return nil
	}
	return h.noteCatchUp(ctx, entry, strings.Join([]string{
		fmt.Sprintf("The merge queue handed this change back because it conflicted with %s as entry %d (conflicting: %s). It merges onto %s again without a conflict, so it is back in the queue as entry %d with the same approved head. No developer session was started, and none of its attempts to bring it up to date was used.",
			entry.TargetBranch, entry.Order, nonEmpty(conflictPathsSay(handback.Conflict.Paths, handback.Conflict.Omitted), "no paths named"), entry.TargetBranch, rejoined.Order),
		marker,
	}, "\n"))
}

// slotsOwedToReturned is how many free developer slots a pull leaves for
// changes the merge queue handed back whose attempt is next to start. Runs that
// cannot answer, and an answer that cannot be read, leave none.
func slotsOwedToReturned(runs ScheduleRuns, now time.Time) int {
	asked, ok := runs.(interface {
		ConflictSlotsAsked(now time.Time) ([]runstate.State, error)
	})
	if !ok {
		return 0
	}
	owed, err := asked.ConflictSlotsAsked(now)
	if err != nil {
		return 0
	}
	return len(owed)
}
