package orchestrator

// Why a ready item has not started, kept on the item.
//
// A pass that leaves a ready item unstarted, and a carry-out that leaves a
// decided repair or re-run unstarted, already work out why; this keeps that
// reason as one value per item in the tracker's metadata (beads.SchedulingWait),
// beside the notes and never in them, so `yoyo status` and the dashboard can say
// it (readmodel/schedulingwait.go). A changed reason replaces the value, and the
// run that starts the item clears it. Nothing the scheduler decides reads it.
//
// An item the tracker leaves out of its ready set keeps one too, where all that
// holds it is other work: see keepUnreadyWaits.

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// keepUnreadyWaits keeps a reason on every entry the queue reads as unready only
// because it waits on other work — its own dependency, its parent's change, or a
// parent the tracker holds it back with — and clears a reason of that class from
// an entry no longer waiting so, ready or held some other way. A slot never asks
// about an unready entry, so this is read over the whole queue at every pull that
// reads it. The other unready classes — work a conversation carries, work
// somebody parked or is holding, a step only a person can take — are already
// named on the entry itself, and nothing a pass decides would add to them.
func keepUnreadyWaits(entries []backlog.Entry, items map[string]beads.WorkItem, keep func(string, runstate.PassedOverClass, string)) {
	for _, entry := range entries {
		switch {
		case !entry.Ready && unreadyClass(entry) == runstate.PassedOverWaitingOnOtherWork:
			keep(entry.ID, runstate.PassedOverWaitingOnOtherWork, unreadyWaitReason(entry, items))
		case entry.SchedulingWait != nil && entry.SchedulingWait.Class == string(runstate.PassedOverWaitingOnOtherWork):
			keep(entry.ID, runstate.PassedOverWaitingOnOtherWork, "")
		}
	}
}

// unreadyWaitReason is what holds an unready entry that waits on other work, in
// the queue's own words (backlog.Entry.Hold) with each item named by title.
//
// One case the queue cannot say: an open item the tracker holds back with a
// parent that has left the backlog because somebody is working it. The queue
// reads ancestors from the backlog alone, so it says only that the tracker does
// not offer the item. The pull has read the claimed work as well, so the parent
// chain is walked again over everything it read, and the parent that waits is
// named with what it waits on.
func unreadyWaitReason(entry backlog.Entry, items map[string]beads.WorkItem) string {
	kind := entry.HoldKind()
	if entry.Status == "open" && (kind == backlog.HeldInherited || kind == backlog.HeldUnread) {
		unfinished := make(map[string]struct{}, len(items))
		for id := range items {
			unfinished[id] = struct{}{}
		}
		lookup := func(id string) (beads.WorkItem, bool, error) {
			item, found := items[id]
			return item, found, nil
		}
		blocks, _ := beads.InheritedBlocks(items[entry.ID], lookup, func(item beads.WorkItem) []string { return item.WaitingOn(unfinished) })
		if described := beads.DescribeInheritedBlocks(blocks); described != "" {
			return described
		}
		// The same blindness on the item's own links: a link the listing carries
		// with no status, to work somebody has claimed, reads to the queue as no
		// wait at all. Each such item is named with its state.
		if kind == backlog.HeldUnread {
			if on := items[entry.ID].WaitingOn(unfinished); len(on) > 0 {
				named := make([]string, 0, len(on))
				for _, id := range on {
					named = append(named, schedulingWaitReason(id, items)+", which is "+beads.StatusWords(items[id].Status))
				}
				return "waiting on " + strings.Join(named, ", and on ") + "; the tracker offers it once that work is finished"
			}
		}
	}
	if kind == backlog.HeldInherited {
		// Already names each item by title, in quotes schedulingWaitReason does
		// not recognise.
		return entry.Hold()
	}
	return schedulingWaitReason(entry.Hold(), items)
}

type schedulingWaitRecorder interface {
	RecordSchedulingWait(ctx context.Context, id, class, reason string, at time.Time) (beads.WorkItem, error)
}

// schedulingReasonIDs matches a word that may be an item identifier: dots only
// between characters, so a sentence's closing period is not part of it.
var schedulingReasonIDs = regexp.MustCompile(`[A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]+)*`)

// schedulingWaitReason names each item the reason names by what it is, its title
// with its identifier after it, once: an identifier already written that way is
// left alone. A run identifier is no item's and is left as it is.
func schedulingWaitReason(reason string, items map[string]beads.WorkItem) string {
	var result strings.Builder
	end := 0
	for _, span := range schedulingReasonIDs.FindAllStringIndex(reason, -1) {
		id := reason[span[0]:span[1]]
		result.WriteString(reason[end:span[0]])
		title := strings.TrimSpace(items[id].Title)
		if title != "" && !strings.HasSuffix(reason[:span[0]], title+" (") {
			result.WriteString(title + " (" + id + ")")
		} else {
			result.WriteString(id)
		}
		end = span[1]
	}
	result.WriteString(reason[end:])
	return result.String()
}

// recordSchedulingWait keeps one item's current reason on a tracker that can
// hold it, and does nothing on one that cannot. It does nothing for a
// bookkeeping item of the harness's own, a document run's run identifier among
// them: the tracker holds no such item, so asking it would only fail, and the
// item the run is for is not this one.
func recordSchedulingWait(ctx context.Context, tracker any, id string, class runstate.PassedOverClass, reason string, now time.Time) error {
	if _, ours := runOfItem(id); ours {
		return nil
	}
	if recorder, ok := tracker.(schedulingWaitRecorder); ok {
		_, err := recorder.RecordSchedulingWait(ctx, id, string(class), reason, now)
		return err
	}
	return nil
}

// Clear only after the pipeline has accepted a fresh or continued run.
func acceptSchedulingWait(ctx context.Context, tracker any, id string, now time.Time) error {
	return recordSchedulingWait(ctx, tracker, id, "", "", now)
}

// carryOutWaitReason is a held decision's reason with each item it names given
// its title (schedulingWaitReason). Every word with a hyphen may be an item, and
// most are not: a reason such as "counts 1 re-run(s) … this re-run" names none.
// So each word is asked about once, and all of them in one listing where the
// tracker can read several items at once (listedItems), which answers a word it
// holds no item under by leaving it out. Read with a show of each word, every
// held decision cost the store one call per hyphenated word, repeats included,
// on every pull
// (docs/history/diagnoses/yoyodyne-ifd-428-126-4-44-slow-listings-whole-hour.md).
func carryOutWaitReason(ctx context.Context, tracker interface {
	Show(context.Context, string) (beads.WorkItem, error)
}, reason string) string {
	if tracker == nil {
		return reason
	}
	var ids []string
	seen := make(map[string]bool)
	for _, id := range schedulingReasonIDs.FindAllString(reason, -1) {
		if seen[id] || !strings.Contains(id, "-") || strings.HasPrefix(id, "run-") || !beads.ValidIssueID(id) {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return reason
	}
	items := make(map[string]beads.WorkItem, len(ids))
	if many, batched := tracker.(listedItems); batched {
		if read, err := many.ItemsAsListed(ctx, ids); err == nil {
			for _, id := range ids {
				if item, found := read[id]; found && item.ID == id {
					items[id] = item
				}
			}
		}
		return schedulingWaitReason(reason, items)
	}
	for _, id := range ids {
		if item, err := tracker.Show(ctx, id); err == nil && item.ID == id {
			items[id] = item
		}
	}
	return schedulingWaitReason(reason, items)
}

// listedItems reads several work items in one call, leaving out an id it holds
// no item under. The tracker client satisfies it (beads.Client.ItemsAsListed).
type listedItems interface {
	ItemsAsListed(ctx context.Context, ids []string) (map[string]beads.WorkItem, error)
}

// A failed reporting write never stops accepted execution. The run keeps the
// obligation so reconciliation can retry it after the process releases its lease.
func (a *activeRun) clearAcceptedSchedulingWait(ctx context.Context) {
	previous := a.state.SchedulingWaitClearFailure
	now := a.pipeline.clock().Now()
	err := acceptSchedulingWait(ctx, a.pipeline.Tracker, a.state.WorkItemID, now)
	a.state.SchedulingWaitClearFailure = ""
	a.state.SchedulingWaitClearAt = nil
	if err != nil {
		a.state.SchedulingWaitClearAt = &now
		a.state.SchedulingWaitClearFailure = fmt.Sprintf("accepted work is executing, but its old scheduling reason could not be cleared: %v; reconciliation retries the reporting write", err)
	}
	a.outcome.SchedulingWaitClearFailure = a.state.SchedulingWaitClearFailure
	if previous == "" && err == nil {
		return
	}
	if err := a.pipeline.Store.Save(a.state); err != nil {
		a.outcome.SchedulingWaitClearFailure = joinProblem(a.outcome.SchedulingWaitClearFailure, fmt.Sprintf("record that clearing the old scheduling reason is still owed: %v", err))
	}
}

func (r Reconciler) retrySchedulingWaitClear(ctx context.Context, state *runstate.State) error {
	if state.SchedulingWaitClearFailure == "" {
		return nil
	}
	// A later scheduling pass may have recorded a new wait after this run ended.
	// Never clear that later decision while retrying an older reporting write.
	item, err := r.Tracker.Show(ctx, state.WorkItemID)
	if err != nil {
		return err
	}
	newer := state.SchedulingWaitClearAt != nil && item.SchedulingWait != nil && item.SchedulingWait.ReasonSince.After(*state.SchedulingWaitClearAt)
	if !newer {
		if err := acceptSchedulingWait(ctx, r.Tracker, state.WorkItemID, r.clock().Now()); err != nil {
			return fmt.Errorf("retry clearing the accepted item's scheduling reason: %w", err)
		}
	}
	previous := state.SchedulingWaitClearFailure
	previousAt := state.SchedulingWaitClearAt
	state.SchedulingWaitClearAt = nil
	state.SchedulingWaitClearFailure = ""
	if err := r.Store.Save(*state); err != nil {
		state.SchedulingWaitClearFailure = previous
		state.SchedulingWaitClearAt = previousAt
		return err
	}
	return nil
}

// triedReason is the reason kept on an item this session already tried, said
// with what keeps it out: the session's own memory of the attempt, which a
// reader cannot go and look at anywhere else. A usage limit's reason already
// says when it lifts, and so does a start a check outside the work refused
// (refusedOutsideTheWork), which is tried again after a poll interval.
func triedReason(class runstate.PassedOverClass, recorded attempt) string {
	reason := recorded.reason
	if class != runstate.PassedOverAlreadyTried || recorded.retryAtPoll {
		return reason
	}
	if reason == "" {
		reason = "no reason was recorded for the attempt"
	}
	return "already tried by this session, which does not start it again until the item changes or the session restarts: " + reason
}

// keepPassedForLower keeps, on each entry the epics the operator named refused
// and that the pull walked past on its way to work lower in the order, the
// refusal that held it. The entries it keeps are those ahead of the last entry
// the pull started; an entry behind it was not passed over for anything lower.
func keepPassedForLower(entries []backlog.Entry, started map[string]bool, outsideEpics map[string]string, keep func(string, runstate.PassedOverClass, string)) {
	last := -1
	for index, entry := range entries {
		if started[entry.ID] {
			last = index
		}
	}
	for _, entry := range entries[:last+1] {
		if reason, refused := outsideEpics[entry.ID]; refused && !started[entry.ID] {
			keep(entry.ID, runstate.PassedOverOutsideNamedEpics, reason)
		}
	}
}

// lapsedWait is one kept reason whose cause has gone: the item carrying it and
// the reason's class.
type lapsedWait struct {
	id    string
	class runstate.PassedOverClass
}

// lapsedWaits is every kept reason whose cause has gone without anything
// starting the item: an attempt this session no longer holds against it, which
// is every attempt of an earlier session, and an epic refusal the named epics no
// longer make. Each pass that still finds the cause keeps it again, so what
// status says is never older than the session it came from. Finding them reads
// only the queue already in hand; clearing each is a tracker read and a write,
// which clearLapsedWaits does.
func lapsedWaits(entries []backlog.Entry, stillTried func(string) bool, stillOutside func(string) bool) []lapsedWait {
	var lapsed []lapsedWait
	for _, entry := range entries {
		wait := entry.SchedulingWait
		if wait == nil {
			continue
		}
		switch class := runstate.PassedOverClass(wait.Class); class {
		case runstate.PassedOverAlreadyTried:
			if !stillTried(entry.ID) {
				lapsed = append(lapsed, lapsedWait{id: entry.ID, class: class})
			}
		case runstate.PassedOverOutsideNamedEpics:
			if !stillOutside(entry.ID) {
				lapsed = append(lapsed, lapsedWait{id: entry.ID, class: class})
			}
		}
	}
	return lapsed
}

// lapsedClearsPerPull is how many lapsed reasons one pull clears. When the
// named epics stop limiting work, every item that carried "outside the named
// epics" lapses at once — hundreds of them — and each clear is a tracker read
// and a write of a second or two. Cleared all in one pull, they held free
// developer slots empty for nearly half an hour while ready work waited, so a
// pull clears a few, after it has filled its slots, and the next pull carries
// on. A reason still waiting to be cleared only makes status say an older
// reason for a little longer; nothing the scheduler decides reads it.
const lapsedClearsPerPull = 16

// clearLapsedWaits clears up to limit of the lapsed reasons, in queue order,
// and reports how many are left. An item this pull already kept a reason for
// (kept) is passed over and not counted: clearing it would wipe the reason the
// pull has just written, and that reason replaced the lapsed one anyway.
func clearLapsedWaits(lapsed []lapsedWait, kept map[string]bool, limit int, keep func(string, runstate.PassedOverClass, string)) int {
	left := 0
	for _, wait := range lapsed {
		if kept[wait.id] {
			continue
		}
		if limit > 0 {
			keep(wait.id, wait.class, "")
			limit--
			continue
		}
		left++
	}
	return left
}

// clearingReasons writes how many lapsed reasons the session still has to
// clear, where the count has changed: a note the read model reads so that
// status says the session is clearing them, with how many are left, rather
// than calling an idle session a stall (readmodel.ClearingReasonsOf). A count
// of zero after a clearing is written once, as the clearing finished, and a
// session that never had any to clear writes nothing.
func (w *watchSession) clearingReasons(left int) {
	if w.to == nil {
		return
	}
	if w.clearing == nil && left == 0 {
		return
	}
	if w.clearing != nil && w.clearing.Left == left {
		return
	}
	now := w.now()
	next := runstate.ClearingReasons{Left: left, At: now, Since: now}
	if w.clearing != nil {
		next.Since = w.clearing.Since
	}
	w.clearing = &next
	if left == 0 {
		w.clearing = nil
	}
	recorded := next
	w.record(SessionState{State: runstate.WatchWatching, Reason: "the watch session " + next.Says(), ClearingReasons: &recorded})
}
