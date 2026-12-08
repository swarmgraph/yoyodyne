package orchestrator

// The order the merge queue takes its next entry in
// (docs/designs/integration-through-a-merge-queue.md, "The order the queue
// takes entries in"). The queue chooses each time it builds a candidate, never
// at admission, so a priority changed while an entry waits counts.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// errNoQueueTracker is the tracker read of a queue given no tracker, which
// chooses in admission order as an unreadable tracker does.
var errNoQueueTracker = errors.New("no tracker is configured for the merge queue")

// Rules that can choose an entry, in the words a record of the choice carries.
const (
	MergeQueueRuleInProgress = "already being checked or reviewed"
	MergeQueueRuleReturned   = "brought up to date after a conflict"
	// MergeQueueRuleAged is the age rule, rule 1, which sent any entry waiting
	// four hours or more first whatever its priority. It is removed and chooses
	// nothing now; its name is kept so the records of choices it made read as
	// they did.
	MergeQueueRuleAged   = "waited four hours or more"
	MergeQueueRuleUrgent = "priority 0 code"
	// MergeQueueRuleSplit is a part of a failed code candidate that was split
	// (mergequeuesplit.go).
	MergeQueueRuleSplit       = "a part of a split candidate"
	MergeQueueRuleDocument    = "document"
	MergeQueueRulePriority    = "code, by priority"
	MergeQueueRuleUnreadable  = "code whose priority could not be read"
	MergeQueueRuleOnlyWaiting = "the only entry waiting"
	// MergeQueueRuleAllHeld is a choice that chose nothing, because every
	// waiting entry is held for a change handed back for a conflict.
	MergeQueueRuleAllHeld = "every waiting entry is held"
)

// MergeQueueChoice is which entry the queue chose, by which rule, and which
// waiting entries it passed over to do so.
type MergeQueueChoice struct {
	Entry  runstate.MergeQueueEntry
	Rule   string
	Passed []string
	// TrackerUnread says why priorities were not used, and is empty where the
	// tracker was read.
	TrackerUnread string
	// PlacedFirst says the Lead Product Manager's placement of the chosen
	// entry's work item first among its priority decided the choice: without
	// it, an entry admitted earlier under the same rule would have been chosen.
	PlacedFirst bool
	// Priority is the chosen entry's priority where it was known, and
	// PriorityLastRead says it is the one last read from the tracker rather than
	// read now.
	Priority         int
	PriorityKnown    bool
	PriorityLastRead bool
	// Document says the chosen entry is a document entry. It is what a later
	// choice reads, from the record of this one, to learn whether the last
	// candidate the queue landed was a document candidate.
	Document bool
	// HandedBackAt is when the chosen entry's change was last handed back for a
	// conflict at landing, where it was chosen as a change brought up to date
	// after one (MergeQueueRuleReturned).
	HandedBackAt time.Time
	// DocumentPassedOver says documents were waiting and the document rule was
	// passed over for this one choice, because the last candidate the queue
	// landed was a document candidate and ordinary code was waiting.
	DocumentPassedOver bool
	// Order is every waiting entry's id in the order the rules would take them,
	// the chosen entry first, supposing each lands in turn. It is what yoyo status
	// and the dashboard show the waiting entries in.
	Order []string
	// Places are the same entries in the same order, each with the rule that
	// puts it at its place, its priority and whether a placement put it ahead,
	// which yoyo status and the dashboard show beside each waiting entry.
	Places []runstate.MergeQueueOrderPlace
	// SharedWith are the further code entries that could share the chosen
	// entry's candidate, in the order they were chosen, and NotShared each
	// waiting entry passed over for it with the reason (mergequeueshare.go).
	// Both are empty where no other entry was considered. The worker builds
	// one candidate of the chosen entry and the entries in SharedWith, in that
	// order (MergeQueueWorker.build), and checks, reviews and lands them
	// together.
	//
	// Where the chosen entry is a document, SharedWith are instead the further
	// document entries its candidate carries (mergequeuedocumentbatch.go), and
	// TriedAlone is the mark of a failed document candidate that has the chosen
	// entry tried alone, where one does.
	SharedWith []runstate.MergeQueueEntry
	NotShared  []runstate.MergeQueueNotSharedWith
	TriedAlone *runstate.MergeQueueTryAlone
	// SplitPart is the part of a split the chosen entry heads, where the split
	// rule chose it; SharedWith are then the rest of that part
	// (mergequeuesplit.go). SplitUnread says, for each waiting entry marked as
	// in a part whose split could not be read, that it waits in the order.
	SplitPart   *splitPart
	SplitUnread []string
	// Held are the waiting entries not chosen because a change handed back for
	// a conflict holds files they change, and FilesUnread the waiting entries
	// whose files could not be read, which are never held.
	Held        []runstate.MergeQueueHeldEntry
	FilesUnread []string
	// holds is the list of returned changes the choice worked out, which the
	// attempt to bring one up to date reads (MergeQueueReturns.Hold).
	holds *queueHolds
}

// QueueReadings remembers, for each work item the queue holds, what the
// tracker last said that the order uses — its priority, whether the Lead
// Product Manager placed it first, and which other items hold it back — and
// when it said it. A pick made while the tracker cannot be read orders entries
// by these, under the same rules as if they had just been read. One value is
// shared by every pass of a watch session, so a pass that cannot read the
// tracker still has what the passes before it read; a process that has read
// nothing yet remembers nothing, and its entries then go last, in admission
// order, as code whose priority could not be read.
type QueueReadings struct {
	mu   sync.Mutex
	seen map[string]queueReading
}

// queueReading is one work item as the tracker last said it.
type queueReading struct {
	priority int
	placed   *time.Time
	// blockers are the items the tracker named as holding this one back, in the
	// listing's own terms; which of them are queue entries is decided at use.
	blockers []string
	readAt   time.Time
}

func (q *QueueReadings) remember(id string, reading queueReading) {
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.seen == nil {
		q.seen = map[string]queueReading{}
	}
	q.seen[id] = reading
}

func (q *QueueReadings) recall(id string) (queueReading, bool) {
	if q == nil {
		return queueReading{}, false
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	reading, ok := q.seen[id]
	return reading, ok
}

// Why says in ordinary words why the rule chose this entry: what the rule is,
// which waiting entries it went ahead of, and what could not be read.
func (c MergeQueueChoice) Why() string {
	var why string
	switch c.Rule {
	case MergeQueueRuleOnlyWaiting:
		why = "it was the only entry waiting"
	case MergeQueueRuleAllHeld:
		why = "nothing was chosen, because every waiting entry changes files a change handed back for a conflict holds while it is brought up to date"
	case MergeQueueRuleInProgress:
		why = "its checks or review had already begun, and they are not thrown away for another entry"
	case MergeQueueRuleReturned:
		why = "it is code that was handed back because it conflicted with the target at landing and has been brought up to date, and such a change takes the next candidate alone, ahead of every other waiting entry, so that the target does not move under it again"
		if !c.HandedBackAt.IsZero() {
			why += fmt.Sprintf("; it was last handed back for a conflict at %s", c.HandedBackAt.Local().Format("Jan 2 15:04 MST"))
		}
	case MergeQueueRuleAged:
		why = "it had waited four hours or more, and under the age rule, since removed, an entry that had waited that long went ahead of everything else whatever its priority"
	case MergeQueueRuleUrgent:
		why = "it is priority 0 code, which goes ahead of documents and other code"
	case MergeQueueRuleSplit:
		why = "it is in a part of a code candidate that failed and was split"
	case MergeQueueRuleDocument:
		why = "it is a document, and a document goes ahead of code that is not priority 0 only where that code was admitted after it, so it never starts ahead of code already waiting"
	case MergeQueueRulePriority:
		why = "it is code, and the most urgent priority waiting is taken first"
	case MergeQueueRuleUnreadable:
		why = "it is code whose priority could not be read, so the oldest is taken"
	default:
		why = c.Rule
	}
	if c.PriorityKnown {
		source := "read now"
		if c.PriorityLastRead {
			source = "as last read, because the tracker could not be read this time"
		}
		why += fmt.Sprintf("; its priority is %d (%s)", c.Priority, source)
	}
	if c.DocumentPassedOver {
		why += "; the last change the queue landed was a document, so the documents waiting were passed over this once and code was taken, so that documents never land twice in a row while code waits"
	}
	if c.PlacedFirst {
		why += "; the Lead Product Manager placed its work item first among its priority, which put it ahead of entries admitted earlier"
	}
	if n := len(c.Passed); n > 0 {
		noun := "entries"
		if n == 1 {
			noun = "entry"
		}
		why += fmt.Sprintf("; it went ahead of %d %s admitted earlier (%s)", n, noun, strings.Join(c.Passed, ", "))
	}
	switch {
	case c.Document:
		why += c.documentSharing()
	case c.SplitPart != nil:
		why += c.splitSays()
	default:
		why += c.sharing()
	}
	for _, unread := range c.SplitUnread {
		why += "; " + unread
	}
	if c.TrackerUnread != "" {
		why += "; " + c.TrackerUnread
	}
	for _, held := range c.Held {
		why += fmt.Sprintf("; entry %s was %s", held.EntryID, held.Says())
	}
	if len(c.FilesUnread) > 0 {
		why += "; the files of entries " + strings.Join(c.FilesUnread, ", ") + " could not be read, so no hold was applied to them"
	}
	return why
}

// Selection is the choice as a generation records it.
func (c MergeQueueChoice) Selection() *runstate.MergeQueueSelection {
	why := oneline.Bound(c.Why(), runstate.MaxMergeQueueTextBytes)
	selection := &runstate.MergeQueueSelection{Rule: c.Rule, Why: why, Document: c.Document, PlacedFirst: c.PlacedFirst, DocumentPassedOver: c.DocumentPassedOver}
	for _, entry := range c.SharedWith {
		selection.SharedWith = append(selection.SharedWith, entry.EntryID)
	}
	for _, passed := range c.NotShared {
		selection.NotShared = append(selection.NotShared, runstate.MergeQueueNotSharedWith{EntryID: passed.EntryID, Reason: oneline.Bound(passed.Reason, runstate.MaxMergeQueueTextBytes)})
	}
	return selection
}

// Recorded is the order the choice took the waiting entries in, as a pass
// records it for yoyo status and the dashboard.
func (c MergeQueueChoice) Recorded() *runstate.MergeQueueOrder {
	if len(c.Order) == 0 {
		return nil
	}
	selection := c.Selection()
	return &runstate.MergeQueueOrder{Entries: slices.Clone(c.Order), Rule: selection.Rule, Why: selection.Why, Places: slices.Clone(c.Places), Held: slices.Clone(c.Held)}
}

// rankedEntry is a waiting entry with what the order decides by.
type rankedEntry struct {
	entry      runstate.MergeQueueEntry
	inProgress bool
	document   bool
	priority   int
	readable   bool
	// lastRead says the priority is the one remembered from an earlier read,
	// because the tracker could not be read for this entry now.
	lastRead bool
	readAt   time.Time
	// placed is when the Lead Product Manager placed the entry's work item
	// first among its priority (docs/designs/placing-an-item-first.md), and nil
	// where no placement orders it.
	placed *time.Time
	// returnedAt is when the entry's change was last handed back for a
	// conflict at landing, where the entry holds the next turn that hand-back
	// gives (conflictTurn), and zero otherwise.
	returnedAt time.Time
	// base is the commit the entry's run recorded its change against, and
	// paths what the change makes against it; pathsRead says they were read.
	base      string
	paths     []string
	pathsRead bool
	// alone is the mark that the entry was in a document candidate of several
	// that failed, and is to be tried as a candidate of its own, where that is
	// still to be done (mergequeuedocumentbatch.go); nil otherwise.
	alone *runstate.MergeQueueTryAlone
	// split is the part of a split the entry is in, where it is in one
	// (mergequeuesplit.go); nil otherwise.
	split *splitPart
}

// queueOrder is what the order is chosen with. The worker that verifies the
// next entry and the promoter that lands it both choose through it, so the two
// never disagree about which entry is next: a promoter that took the earliest
// admitted entry while the worker verified a later one would refuse the one
// and never land the other.
type queueOrder struct {
	pipeline *Pipeline
	// paths lists what a change makes against its base.
	paths changedPathReader
	now   time.Time
	// lastLandedDocument says the last candidate the queue landed was a
	// document candidate, as the recorded choices say (lastLandingWasDocument).
	lastLandedDocument bool
	// records are the queue's own records, read to learn whether a change
	// brought up to date after a conflict has already had the turn that gives
	// it (conflictTurn). Without them no entry is given that turn.
	records queueLandingRecords
	// sizes renders a change the way its reviewer is shown it, to keep a
	// candidate of several code entries within the reviewer's limit on a
	// change. Nil chooses one entry alone, as a choice that only needs to know
	// which entry is next does (mergequeueshare.go).
	sizes candidateSizer
	// heldFor names the returned change a waiting entry is held for, and is
	// empty for an entry nothing holds; nil holds nothing.
	heldFor func(runstate.MergeQueueEntry) string
}

func (o queueOrder) choose(ctx context.Context, waiting []runstate.MergeQueueEntry, started map[string]bool) (MergeQueueChoice, bool) {
	return o.pick(ctx, waiting, started)
}

// documentKind says from the paths the entry's change makes against its
// recorded base, never from its recorded kind, whether the entry is a
// document, whoever wrote it. It asks the same question of the paths as the
// document landing route (changeIsDocument). A change whose paths cannot be
// read is a code entry, which is checked as code is.
func (o queueOrder) documentKind(ctx context.Context, entry runstate.MergeQueueEntry) bool {
	if o.pipeline.Store == nil {
		return false
	}
	run, err := o.pipeline.Store.Load(entry.RunID)
	return err == nil && o.documentRun(ctx, entry, run)
}

// documentRun is documentKind for an entry whose run has been read.
func (o queueOrder) documentRun(ctx context.Context, entry runstate.MergeQueueEntry, run runstate.State) bool {
	changed, err := o.entryPaths(ctx, entry, run)
	return err == nil && changeIsDocument(o.pipeline.Config, changed)
}

// entryPaths is the paths an entry's change modifies, adds, deletes or renames
// against its run's base, worked out from Git: what decides whether it is a
// document, and the files a hold is judged by.
func (o queueOrder) entryPaths(ctx context.Context, entry runstate.MergeQueueEntry, run runstate.State) ([]string, error) {
	if o.paths == nil || run.BaseCommit == "" || entry.Head() == "" {
		return nil, errors.New("the entry's base or head is not recorded")
	}
	changed, err := o.paths(ctx, run.BaseCommit, entry.Head())
	if err != nil {
		return nil, err
	}
	return nonBlankPaths(changed), nil
}

// entryInProgress is an entry whose newest generation has begun its checks or
// review and still stands: one still earning them, and one that has earned
// both and waits only for the landing step. Either is never stopped for an
// entry that ranks higher, so the checks and review it has are not thrown
// away because the order's answer changed while it was checked, as when
// another entry of higher priority is admitted in the meantime.
//
// A candidate checked ahead (mergequeueahead.go) stands on the candidate of the
// entry it was built on, so it counts only once that entry no longer waits
// (unlanded says which do), landed as exactly that candidate, so the target
// (target says where it stands) is now the candidate checked ahead's base, and
// only once its own checks and review have finished. Until then it is not the
// next thing to land: one whose base failed, was withdrawn or landed as
// another commit can never land, and one whose checking stopped part-way has
// stages still to earn, so neither goes ahead of an entry the order puts
// first. The order chooses among them as it chooses among any other waiting
// entries.
func entryInProgress(generations []runstate.MergeQueueGeneration, unlanded map[string]bool, target func() string) bool {
	count := len(generations)
	if count == 0 {
		return false
	}
	latest := generations[count-1]
	if latest.Invalidated != nil || latest.WaitsOnTarget() || (latest.CheckRun == nil && latest.Review == nil) {
		return false
	}
	if latest.BuiltAhead == nil {
		return true
	}
	if unlanded[latest.BuiltAhead.EntryID] || stagesLeft(latest) || target == nil {
		return false
	}
	return latest.TargetBase != "" && latest.TargetBase == target()
}

// targetOnce is where branch stands, read the first time it is asked and
// answered the same after that, so a choice reads the target at most once. A
// target that cannot be read is empty, which no candidate stands on.
func targetOnce(ctx context.Context, read func(context.Context, string) (string, error), branch string) func() string {
	var commit string
	asked := false
	return func() string {
		if !asked {
			asked = true
			if got, err := read(ctx, branch); err == nil {
				commit = got
			}
		}
		return commit
	}
}

// pick is the entry to work next among the waiting ones given in admission
// order, and the record of why. It reports false where nothing waits, or where
// every waiting entry is held for a change handed back for a conflict
// (mergequeuehold.go); the choice then names them.
func (o queueOrder) pick(ctx context.Context, waiting []runstate.MergeQueueEntry, started map[string]bool) (MergeQueueChoice, bool) {
	if len(waiting) == 0 {
		return MergeQueueChoice{}, false
	}
	return o.pickOn(ctx, waiting[0].Key(), waiting, started)
}

// pickOn is pick on key's queue, which works out the holds there even where
// nothing waits.
func (o queueOrder) pickOn(ctx context.Context, key runstate.MergeQueueKey, waiting []runstate.MergeQueueEntry, started map[string]bool) (MergeQueueChoice, bool) {
	returned := o.returnedChanges(ctx, key)
	if len(waiting) == 1 && len(returned) == 0 {
		// Whether it is a document is recorded even here, because the choice
		// made after it lands reads that from this record.
		only := runstate.MergeQueueOrderPlace{EntryID: waiting[0].EntryID, Rule: MergeQueueRuleOnlyWaiting}
		return MergeQueueChoice{Entry: waiting[0], Rule: MergeQueueRuleOnlyWaiting, Document: o.documentKind(ctx, waiting[0]), Order: []string{waiting[0].EntryID}, Places: []runstate.MergeQueueOrderPlace{only}}, true
	}
	admitted, queued := map[string]struct{}{}, map[string]struct{}{}
	for _, entry := range waiting {
		admitted[entry.WorkItemID], queued[entry.WorkItemID] = struct{}{}, struct{}{}
	}
	// A returned change's item is followed for what depends on it, though only
	// an entry waiting in the queue holds another entry back.
	for _, c := range returned {
		admitted[c.item()] = struct{}{}
	}
	ranked := make([]rankedEntry, 0, len(waiting))
	blocked := map[string]bool{}
	blockers := map[string][]string{}
	files := map[string][]string{}
	var firstReadError error
	var remembered, forgotten, splitUnread []string
	read := o.readEntryItems(ctx, waiting, returned)
	turns := conflictTurns{records: o.records}
	for _, entry := range waiting {
		r := rankedEntry{entry: entry, inProgress: started[entry.EntryID]}
		if o.pipeline.Store != nil {
			if run, err := o.pipeline.Store.Load(entry.RunID); err == nil {
				r.base = run.BaseCommit
				if changed, err := o.entryPaths(ctx, entry, run); err == nil {
					files[entry.EntryID] = changed
					r.paths, r.pathsRead = changed, true
					r.document = changeIsDocument(o.pipeline.Config, changed)
				}
				if !r.document {
					r.returnedAt = turns.of(entry, run)
					var unread string
					if r.split, unread = o.splitPart(entry); unread != "" {
						splitUnread = append(splitUnread, unread)
					}
				} else {
					r.alone = o.tryAlone(entry)
				}
			}
		}
		var reading queueReading
		item, err := read.item(ctx, o.pipeline.Tracker, entry.WorkItemID)
		if err == nil {
			reading = queueReading{priority: item.Priority, placed: nil, blockers: item.WaitingOn(admitted), readAt: o.now}
			if placement := item.PlacedFirst(); placement != nil {
				at := placement.At
				reading.placed = &at
			}
			o.pipeline.QueueReadings.remember(entry.WorkItemID, reading)
			r.readable = true
		} else {
			if firstReadError == nil {
				firstReadError = err
			}
			var known bool
			if reading, known = o.pipeline.QueueReadings.recall(entry.WorkItemID); known {
				r.readable, r.lastRead, r.readAt = true, true, reading.readAt
				remembered = append(remembered, fmt.Sprintf("%s (priority %d, read at %s)", entry.EntryID, reading.priority, reading.readAt.Local().Format("15:04 MST")))
			} else {
				forgotten = append(forgotten, entry.EntryID)
			}
		}
		if r.readable {
			r.priority, r.placed = reading.priority, reading.placed
			blockers[entry.WorkItemID] = reading.blockers
			// WaitingOn also names open items that are not in the queue; only
			// another admitted entry's item holds this one back.
			for _, id := range reading.blockers {
				if _, inQueue := queued[id]; inQueue && id != entry.WorkItemID {
					blocked[entry.EntryID] = true
				}
			}
		}
		ranked = append(ranked, r)
	}
	for _, c := range returned {
		if _, known := blockers[c.item()]; !known {
			if reading, known := o.readItemOf(ctx, read, c.item(), admitted); known {
				blockers[c.item()] = reading.blockers
			}
		}
	}
	dependsOn := itemDependencies(blockers)
	list := returnedList(returned, dependsOn)
	decideHolders(list)
	o.recordHolds(ctx, list)
	holds := o.heldEntries(list, ranked, files, dependsOn)
	unread := ""
	if firstReadError != nil {
		unread = fmt.Sprintf("the tracker could not be read: %v", firstReadError)
		if len(remembered) > 0 {
			unread += "; ordered by what was last read for entries " + strings.Join(remembered, ", ")
		}
		if len(forgotten) > 0 {
			unread += "; nothing had been read for entries " + strings.Join(forgotten, ", ") + ", which go last among code, oldest first"
		}
	}
	// An entry held for a returned change is not chosen. An entry waiting on
	// another waiting entry's item waits for it, unless every entry not held
	// does, which would be a cycle that nothing could break.
	var candidates, behind, held []rankedEntry
	for _, r := range ranked {
		switch {
		case holds.held[r.entry.EntryID].by != nil:
			held = append(held, r)
		case blocked[r.entry.EntryID]:
			behind = append(behind, r)
		default:
			candidates = append(candidates, r)
		}
	}
	if len(candidates) == 0 {
		candidates, behind = behind, nil
	}
	// The entries held back by another entry's item follow the rest: they can
	// go only once what holds them has landed. The entries a hold keeps back
	// follow them.
	places := append(rankAll(candidates, o.lastLandedDocument, false), rankAll(behind, false, true)...)
	places = append(places, rankAll(held, false, false)...)
	order := make([]string, 0, len(places))
	for _, place := range places {
		order = append(order, place.EntryID)
	}
	choice := MergeQueueChoice{Order: order, Places: places, TrackerUnread: unread, Held: holds.record(waiting, o.now), FilesUnread: holds.unreadable, holds: holds, SplitUnread: splitUnread}
	if len(candidates) == 0 {
		choice.Rule = MergeQueueRuleAllHeld
		return choice, false
	}
	chosen, rule, placed, passedOver := rank(candidates, o.lastLandedDocument)
	choice.Entry, choice.Rule, choice.Passed, choice.PlacedFirst = chosen.entry, rule, queuePassedOver(waiting, chosen.entry), placed
	choice.Priority, choice.PriorityKnown, choice.PriorityLastRead = chosen.priority, chosen.readable, chosen.lastRead
	choice.Document, choice.DocumentPassedOver, choice.HandedBackAt = chosen.document, passedOver, handedBackAt(chosen, rule)
	// No entry a hold keeps back shares the chosen entry's candidate.
	o.heldFor = holds.heldFor(o.heldFor)
	switch {
	case chosen.document:
		choice.SharedWith, choice.NotShared = o.documentBatch(ctx, chosen, rule, ranked, blocked)
		choice.TriedAlone = chosen.alone
	case rule == MergeQueueRuleSplit:
		// A part carries only the entries already in it.
		choice.SharedWith, choice.SplitPart = splitPartOthers(chosen, candidates), chosen.split
	default:
		choice.SharedWith, choice.NotShared = o.share(ctx, chosen, rule, ranked, order, blocked)
	}
	return choice, true
}

// readItemOf is what the tracker says, now or as last read, of a returned
// change's item that no waiting entry carries.
func (o queueOrder) readItemOf(ctx context.Context, read entryItems, id string, admitted map[string]struct{}) (queueReading, bool) {
	item, err := read.item(ctx, o.pipeline.Tracker, id)
	if err != nil {
		return o.pipeline.QueueReadings.recall(id)
	}
	reading := queueReading{priority: item.Priority, blockers: item.WaitingOn(admitted), readAt: o.now}
	if placement := item.PlacedFirst(); placement != nil {
		at := placement.At
		reading.placed = &at
	}
	o.pipeline.QueueReadings.remember(id, reading)
	return reading, true
}

func handedBackAt(chosen rankedEntry, rule string) time.Time {
	if rule != MergeQueueRuleReturned {
		return time.Time{}
	}
	return chosen.returnedAt
}

// conflictTurns decides which waiting entries hold the next turn a hand-back
// for a conflict gives: decision 1 of
// docs/designs/approved-changes-that-no-longer-merge.md, and the last of the
// further rules in docs/designs/integration-through-a-merge-queue.md.
//
// A code entry holds it when its run was handed back for a conflict at landing
// — by the queue or by the run's own landing — and the entry was admitted at or
// after the latest such hand-back, and no earlier entry of the same run
// admitted since that hand-back has had a candidate built. The turn is kept
// through any repair before the change rejoins, because a repair builds no
// candidate. It is spent when the change's candidate is built: if that
// candidate conflicts, the new hand-back gives a new turn; if it fails a check
// or its review, the entry admitted after it finds the turn spent and goes
// under the ordinary order. The entry whose candidate was built keeps the turn
// while it still waits, so a candidate rebuilt only because the target moved
// does not lose it.
//
// Everything the turn depends on is already durable before the choice it
// decides: the hand-back is written on the run's record when it is made, the
// entry's admission on the queue's, and a candidate's generation on the queue's
// before it is checked. So the turn is worked out afresh at every choice, and a
// restart reads the same records and goes on. A queue whose records cannot be
// read gives no turn, so the ordinary order decides.
type conflictTurns struct {
	records queueLandingRecords
	entries map[runstate.MergeQueueKey][]runstate.MergeQueueEntry
	failed  map[runstate.MergeQueueKey]bool
}

// of is when entry's change was last handed back for a conflict, where the
// entry holds the turn that hand-back gives, and zero where it does not.
func (t *conflictTurns) of(entry runstate.MergeQueueEntry, run runstate.State) time.Time {
	if t.records == nil {
		return time.Time{}
	}
	key := entry.Key()
	handedBack := run.LastConflictHandback()
	all, ok := t.read(key)
	if !ok {
		return time.Time{}
	}
	if entry.Supersedes != "" {
		// The queue's own hand-back of the entry this one followed is written
		// before the run's record is, so a change rejoined between the two is
		// not passed over for want of the second.
		if landing, found, err := t.records.Landing(key, entry.Supersedes); err == nil && found {
			if back := landing.Handback; back != nil && back.Conflict != nil && back.At.After(handedBack) {
				handedBack = back.At.UTC()
			}
		}
	}
	if handedBack.IsZero() || entry.AdmittedAt.Before(handedBack) {
		return time.Time{}
	}
	for _, earlier := range all {
		if earlier.RunID != entry.RunID || earlier.Order >= entry.Order || earlier.AdmittedAt.Before(handedBack) {
			continue
		}
		generations, err := t.records.Generations(key, earlier.EntryID)
		if err != nil || len(generations) > 0 {
			// Its candidate was built, so the turn is spent; a record that will
			// not read is taken the same way, so it gives no turn it may not owe.
			return time.Time{}
		}
	}
	return handedBack
}

func (t *conflictTurns) read(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, bool) {
	if t.failed[key] {
		return nil, false
	}
	if all, read := t.entries[key]; read {
		return all, true
	}
	all, err := t.records.Entries(key)
	if t.entries == nil {
		t.entries, t.failed = map[runstate.MergeQueueKey][]runstate.MergeQueueEntry{}, map[runstate.MergeQueueKey]bool{}
	}
	if err != nil {
		t.failed[key] = true
		return nil, false
	}
	t.entries[key] = all
	return all, true
}

// rankAll is every candidate in the order the rules take them, supposing each
// lands in turn, with the rule that puts each at its place: after a document,
// the next is chosen as the document rule says it is after a document landing.
// waitsOnItem marks candidates held back by another waiting entry's item.
func rankAll(candidates []rankedEntry, lastDocument, waitsOnItem bool) []runstate.MergeQueueOrderPlace {
	remaining := slices.Clone(candidates)
	order := make([]runstate.MergeQueueOrderPlace, 0, len(remaining))
	for len(remaining) > 0 {
		chosen, rule, placed, _ := rank(remaining, lastDocument)
		place := runstate.MergeQueueOrderPlace{EntryID: chosen.entry.EntryID, Rule: rule, PlacedFirst: placed, WaitsOnItem: waitsOnItem}
		if chosen.readable && !chosen.document {
			priority := chosen.priority
			place.Priority, place.PriorityLastRead = &priority, chosen.lastRead
		}
		order = append(order, place)
		lastDocument = chosen.document
		remaining = slices.DeleteFunc(remaining, func(r rankedEntry) bool { return r.entry.EntryID == chosen.entry.EntryID })
	}
	return order
}

// entryItems is what pick read of the waiting entries' work items together.
//
// The order is chosen every time the worker or the promoter looks for the next
// entry, in every pass of a queue, and a waiting queue goes round once a
// minute (mergeQueueAgainEvery). Reading each entry's item with a `bd show` of
// its own made a queue of ten entries twenty reads a pass, one after another,
// and on bd's one-command-at-a-time store every listing waited behind them
// (docs/history/diagnoses/yoyodyne-ifd-428-126-4-24-slow-listings.md). Read together,
// a choice asks once.
//
// failed is the error of a batch that went unanswered: every entry is then
// unread with it, rather than read again one at a time from a store that has
// just not answered, and the choice falls to admission order as it does when
// no entry could be read. An entry the batch left out is read on its own,
// which says why.
type entryItems struct {
	items  map[string]beads.WorkItem
	failed error
}

// readEntryItems reads the waiting entries' items in one call where the
// queue's tracker can, and reads nothing ahead where it cannot.
func (o queueOrder) readEntryItems(ctx context.Context, waiting []runstate.MergeQueueEntry, returned []*returnedChange) entryItems {
	batch, ok := o.pipeline.Tracker.(itemBatchReader)
	if !ok {
		return entryItems{}
	}
	ids := make([]string, 0, len(waiting)+len(returned))
	for _, entry := range waiting {
		// An id the tracker would refuse to be asked about would refuse the
		// whole batch; it is read on its own, which says so for that entry.
		if beads.ValidIssueID(entry.WorkItemID) {
			ids = append(ids, entry.WorkItemID)
		}
	}
	// A returned change's item is read with them, for what it depends on.
	for _, c := range returned {
		if beads.ValidIssueID(c.item()) && !slices.Contains(ids, c.item()) {
			ids = append(ids, c.item())
		}
	}
	if len(ids) == 0 {
		return entryItems{}
	}
	items, err := batch.ShowMany(ctx, ids)
	if err != nil {
		return entryItems{failed: err}
	}
	return entryItems{items: items}
}

// item is one entry's work item: as the batch read it, the batch's failure,
// or read on its own where the batch did not answer for it.
func (e entryItems) item(ctx context.Context, tracker WorkTracker, id string) (beads.WorkItem, error) {
	if item, read := e.items[id]; read {
		return item, nil
	}
	if e.failed != nil {
		return beads.WorkItem{}, e.failed
	}
	if tracker == nil {
		return beads.WorkItem{}, errNoQueueTracker
	}
	return tracker.Show(ctx, id)
}

func queuePassedOver(waiting []runstate.MergeQueueEntry, chosen runstate.MergeQueueEntry) []string {
	var passed []string
	for _, entry := range waiting {
		if entry.EntryID == chosen.EntryID {
			break
		}
		passed = append(passed, entry.EntryID)
	}
	return passed
}

// rank applies the rules to candidates given in admission order and returns
// the first entry the first applicable rule picks, whether a placement decided
// it, and whether the document rule was passed over. candidates is not empty.
//
// After an entry already in progress, a code entry brought up to date after a
// conflict at landing goes first, ahead of every numbered rule, the one handed
// back earliest first (conflictTurns). Its candidate is code, so it is built
// alone.
//
// Rule 1, the age rule, is removed: how long an entry has waited never puts it
// ahead of another. The other rules keep their numbers.
//
// Within rule 2, and within each priority under rule 4, an entry whose work
// item was placed first goes ahead, earliest placement first, and the rest
// follow in admission order. A placement never lifts an entry past an entry
// already in progress, nor into a higher rule, because each rule's members are
// chosen before placement is looked at.
//
// Under rule 3 a document is taken only where no code entry admitted before
// it is waiting (notBehindCode), so a document never starts ahead of code
// already waiting: documents do not take code's turns
// (docs/designs/design-document-upkeep.md, section 5). Code admitted after a
// document does not hold it back, so a document waits at most for the code
// that was already there.
//
// Among those, the documents go in the order documentsInOrder gives: an entry
// still to be tried alone after a failed document candidate first, then those
// whose items were placed first, then the rest in admission order. The first
// of them heads the document candidate, which further documents may share
// (mergequeuedocumentbatch.go).
//
// lastDocument says the last candidate the queue landed was a document
// candidate. Then, where any code entry waits under rule 4 or rule 5, the
// document rule is passed over for this one choice, so a document candidate
// never lands twice in a row while ordinary code waits.
func rank(candidates []rankedEntry, lastDocument bool) (rankedEntry, string, bool, bool) {
	for _, r := range candidates {
		if r.inProgress {
			return r, MergeQueueRuleInProgress, false, false
		}
	}
	var returned []rankedEntry
	for _, r := range candidates {
		if !r.document && !r.returnedAt.IsZero() {
			returned = append(returned, r)
		}
	}
	if len(returned) > 0 {
		sort.SliceStable(returned, func(i, j int) bool {
			if !returned[i].returnedAt.Equal(returned[j].returnedAt) {
				return returned[i].returnedAt.Before(returned[j].returnedAt)
			}
			return returned[i].entry.Order < returned[j].entry.Order
		})
		return returned[0], MergeQueueRuleReturned, false, false
	}
	var urgent []rankedEntry
	for _, r := range candidates {
		if !r.document && r.readable && r.priority == 0 && r.split == nil {
			urgent = append(urgent, r)
		}
	}
	if len(urgent) > 0 {
		chosen, placed := placedFirst(urgent)
		return chosen, MergeQueueRuleUrgent, placed, false
	}
	// The parts of a split go next, ahead of every numbered rule left
	// (mergequeuesplit.go).
	var part *rankedEntry
	for index := range candidates {
		if r := &candidates[index]; r.split != nil && (part == nil || r.split.before(*part.split)) {
			part = r
		}
	}
	if part != nil {
		return *part, MergeQueueRuleSplit, false, false
	}
	// No priority 0 code is waiting here, so any code entry is ordinary code
	// under rule 4 or rule 5.
	codeWaits := slices.ContainsFunc(candidates, func(r rankedEntry) bool { return !r.document })
	passedOver := false
	if documents := notBehindCode(documentsInOrder(candidates), candidates); len(documents) > 0 {
		if lastDocument && codeWaits {
			passedOver = true
		} else {
			return documents[0], MergeQueueRuleDocument, documentPlacementDecided(documents), false
		}
	}
	var code []rankedEntry
	for _, r := range candidates {
		if !r.document && r.readable {
			code = append(code, r)
		}
	}
	if len(code) > 0 {
		sort.SliceStable(code, func(i, j int) bool { return code[i].priority < code[j].priority })
		var same []rankedEntry
		for _, r := range code {
			if r.priority == code[0].priority {
				same = append(same, r)
			}
		}
		chosen, placed := placedFirst(same)
		return chosen, MergeQueueRulePriority, placed, passedOver
	}
	for _, r := range candidates {
		if !r.document {
			return r, MergeQueueRuleUnreadable, false, passedOver
		}
	}
	return candidates[0], MergeQueueRuleUnreadable, false, false
}

// placedFirst is the first of one rule's or one priority's entries, given in
// admission order: the one placed earliest where any is placed, and otherwise
// the one admitted first. It also says whether the placement decided it, which
// is so only where an entry admitted earlier was passed over for it.
func placedFirst(group []rankedEntry) (rankedEntry, bool) {
	chosen := -1
	for i, r := range group {
		if r.placed == nil {
			continue
		}
		if chosen < 0 || r.placed.Before(*group[chosen].placed) {
			chosen = i
		}
	}
	if chosen < 0 {
		return group[0], false
	}
	return group[chosen], chosen > 0
}

// queueLandingRecords is what the order reads the queue's landings and the
// choices recorded on their candidates from. The worker's and the promoter's
// records both satisfy it.
type queueLandingRecords interface {
	Entries(key runstate.MergeQueueKey) ([]runstate.MergeQueueEntry, error)
	Generations(key runstate.MergeQueueKey, entryID string) ([]runstate.MergeQueueGeneration, error)
	Landing(key runstate.MergeQueueKey, entryID string) (runstate.MergeQueueLanding, bool, error)
}

// lastLandingWasDocument says whether the last candidate the queue landed on
// key's target was a document candidate. It is read from the records alone —
// the landings the queue confirmed, and the choice recorded on the candidate
// that landed — so a process that has just started chooses as the one before
// it would have. Where after names an entry, the answer is for the choice made
// as if that entry had just landed (checking ahead, mergequeueahead.go).
//
// A record that cannot be read, and a queue that has landed nothing, answer
// false: the document rule is then applied as written rather than passed over.
func lastLandingWasDocument(records queueLandingRecords, key runstate.MergeQueueKey, after string) bool {
	if records == nil {
		return false
	}
	if after != "" {
		generations, err := records.Generations(key, after)
		if err != nil || len(generations) == 0 {
			return false
		}
		return selectedDocument(generations[len(generations)-1].Selection)
	}
	entries, err := records.Entries(key)
	if err != nil {
		return false
	}
	var latestEntry string
	var latestAt time.Time
	var latestGeneration uint64
	for _, entry := range entries {
		landing, found, err := records.Landing(key, entry.EntryID)
		if err != nil || !found || landing.Completion == nil {
			continue
		}
		completion := landing.Completion
		at := completion.QueueAt
		for _, attempt := range landing.Attempts {
			if attempt.Number == completion.Attempt && attempt.Landed != nil {
				at = attempt.Landed.LandedAt()
			}
		}
		if latestEntry == "" || at.After(latestAt) {
			latestEntry, latestAt, latestGeneration = entry.EntryID, at, completion.Generation
		}
	}
	if latestEntry == "" {
		return false
	}
	generations, err := records.Generations(key, latestEntry)
	if err != nil || len(generations) == 0 {
		return false
	}
	landed := generations[len(generations)-1]
	for _, generation := range generations {
		if generation.Number == latestGeneration {
			landed = generation
		}
	}
	return selectedDocument(landed.Selection)
}

// selectedDocument says a recorded choice chose a document entry. A choice
// recorded before the record said so is read by its rule.
func selectedDocument(selection *runstate.MergeQueueSelection) bool {
	return selection != nil && (selection.Document || selection.Rule == MergeQueueRuleDocument)
}
