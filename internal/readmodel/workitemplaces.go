package readmodel

// Which one state each work item is in, since when, who moves it next, and the
// step it has reached (docs/designs/every-work-item-and-its-state.md, under
// "The states"). The words are in workitemstates.go.
//
// It is worked out at the end of a standing, from what that standing has
// already read and the run index, so it costs no tracker, Git or forge call of
// its own. The
// tests are asked in the design's order and the first that holds decides:
// closed; carried by a run in flight or an approved change in a merge queue;
// held after a run that stopped; marked in progress with no run ever recorded;
// held for any other reason; otherwise ready. An
// item no test can place because a record could not be read is shown as one that
// cannot be read, never left out.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/directive"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/humangate"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxRowSaysBytes bounds the reason on one row, so that a first answer over
// hundreds of rows stays small. The item's card has the whole record.
const maxRowSaysBytes = 240

// noReasonOnRecord is what a ready item says where nothing recorded a reason.
const noReasonOnRecord = "ready, with no reason on record for not having started"

// holdsUnread is what the harness holds after stopped runs failing to read,
// told apart from the tracker failing so that the items are then shown as ones
// that cannot be read rather than the whole list as out of date.
type holdsUnread struct{ error }

func (h holdsUnread) Unwrap() error { return h.error }

// queuePlaces is what reading the queue found that placing its items needs and
// the standing's own lines do not carry.
type queuePlaces struct {
	entries  map[string]backlog.Entry
	coverage backlog.Coverage
	holds    backlog.Holds
	pausing  []directive.Directive
	// reasons is why each ready item has not started.
	reasons StartReasons
	err     error
}

func queuePlacesOf(queue backlog.Queue, coverage backlog.Coverage, holds backlog.Holds, held switches, reasons StartReasons) *queuePlaces {
	places := &queuePlaces{entries: make(map[string]backlog.Entry, len(queue.Entries)), coverage: coverage, holds: holds, pausing: held.pausing, reasons: reasons}
	for _, entry := range queue.Entries {
		places.entries[entry.ID] = entry
	}
	return places
}

// workLanding is one recorded landing of an item's work, with when it landed where
// the record says.
type workLanding struct{ at time.Time }

// runOutlines is what placing the items asks of the runs: the outline of every
// run from the run index, and the whole record of one, which is read only for
// an unfinished item. So a reading's cost follows the unfinished work and not
// the history. It is satisfied by *runstate.Store.
type runOutlines interface {
	RunOutlines() ([]runstate.RunOutline, error)
	Read(runID string) (runstate.State, error)
}

// runRead is one run's record, or what refused it.
type runRead struct {
	run runstate.State
	err error
}

// workItemPlacer is everything one reading knows that places an item.
type workItemPlacer struct {
	now      time.Time
	items    map[string]beads.WorkItem
	pieces   map[string][]string
	standing *Standing
	queue    *queuePlaces
	scope    EpicScope
	triage   standing

	records  runOutlines
	read     map[string]runRead             // each run's record read so far, by run
	outlines map[string]runstate.RunOutline // every run, by run
	latest   map[string]runstate.RunOutline // each item's most recent run
	carrying map[string]RunningRun          // the run in flight carrying each item
	starting map[string]DispatchWait        // the start under way for each item
	queued   map[string]QueueEntryStanding  // each merge queue entry, by run
	unowned  map[string]ClaimedNoRun
	refused  map[string]Refused
	landed   map[string]workLanding
	gates    Gates
}

// readWorkItemList places every item in listed, the listing the standing
// was answered from.
func readWorkItemList(ctx context.Context, sources Sources, standing *Standing, places *queuePlaces, scope EpicScope, listed []beads.WorkItem, listedErr error) *WorkItemList {
	list := &WorkItemList{ObservedAt: standing.ObservedAt, States: WorkItemStates(), Steps: WorkItemSteps(), StepsSay: WorkItemStepsSay, Moves: WorkItemMoves(),
		Items: []WorkItemRow{}, Priorities: []WorkItemPriorityCount{}, WithFinished: true, Decisions: map[string]WorkItemDecision{}, Publishing: []DocumentPublishing{}}
	switch {
	case sources.Tracker == nil:
		list.Problem = "nothing was wired to read the work items"
	case listedErr != nil:
		list.Problem = fmt.Sprintf("the work items could not be read: %v", listedErr)
	case places == nil:
		list.Problem = "the admitted work was not read"
	case places.err != nil && !errors.As(places.err, new(holdsUnread)):
		list.Problem = fmt.Sprintf("the admitted work could not be read: %v", places.err)
	}
	records, wired := sources.Runs.(runOutlines)
	if list.Problem == "" && !wired {
		list.Problem = "nothing was wired to read the runs"
	}
	if list.Problem != "" {
		return list
	}
	outlines, err := records.RunOutlines()
	if err != nil {
		list.Problem = fmt.Sprintf("the run records could not be read: %v", err)
		return list
	}
	placer := newWorkItemPlacer(ctx, sources, standing, places, scope, listed, records, outlines)
	items := slices.Clone(listed)
	backlog.Sort(items)
	counts := map[WorkItemDetailKey]int{}
	priorities := map[int]int{}
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if item.ID == "" || seen[item.ID] {
			continue
		}
		seen[item.ID] = true
		row, decision := placer.place(item)
		if decision != nil {
			list.Decisions[row.ID] = *decision
		}
		row.Order = len(list.Items)
		list.Items = append(list.Items, row)
		counts[row.Detail]++
		priorities[row.Priority]++
	}
	list.Publishing, list.PublishingProblem = placer.readPublishing()
	list.Total = len(list.Items)
	for at := range list.States {
		state := &list.States[at]
		for within := range state.Details {
			state.Details[within].Count = counts[state.Details[within].Key]
			state.Count += state.Details[within].Count
		}
	}
	for priority, count := range priorities {
		list.Priorities = append(list.Priorities, WorkItemPriorityCount{Priority: priority, Count: count})
	}
	slices.SortFunc(list.Priorities, func(a, b WorkItemPriorityCount) int { return a.Priority - b.Priority })
	return list
}

func newWorkItemPlacer(ctx context.Context, sources Sources, standing *Standing, places *queuePlaces, scope EpicScope, listed []beads.WorkItem, records runOutlines, outlines []runstate.RunOutline) *workItemPlacer {
	p := &workItemPlacer{now: standing.ObservedAt, standing: standing, queue: places, scope: scope, triage: standingDecisions(sources.Decisions),
		items: make(map[string]beads.WorkItem, len(listed)), pieces: map[string][]string{},
		records: records, read: map[string]runRead{},
		outlines: make(map[string]runstate.RunOutline, len(outlines)), latest: map[string]runstate.RunOutline{},
		carrying: map[string]RunningRun{}, starting: map[string]DispatchWait{}, queued: map[string]QueueEntryStanding{},
		unowned: map[string]ClaimedNoRun{}, refused: map[string]Refused{}, landed: map[string]workLanding{}, gates: sources.Gates}
	p.know(listed)
	for _, run := range outlines {
		p.outlines[run.RunID] = run
		if _, newer := p.latest[run.WorkItemID]; !newer && run.WorkItemID != "" {
			p.latest[run.WorkItemID] = run
		}
	}
	for _, runs := range [][]RunningRun{standing.PausedRuns, standing.Running} {
		for _, run := range runs {
			p.carrying[run.WorkItemID] = run
		}
	}
	for _, dispatch := range standing.Dispatching {
		p.starting[dispatch.WorkItemID] = dispatch
	}
	for _, item := range standing.ClaimedNoRun {
		p.unowned[item.WorkItemID] = item
	}
	for _, item := range standing.NotStartable {
		p.refused[item.WorkItemID] = item
	}
	queueLandings := map[string]time.Time{}
	for _, queue := range standing.MergeQueues {
		for _, entry := range queue.Entries {
			p.queued[entry.RunID] = entry
		}
		for run, at := range queue.landedRuns {
			queueLandings[run] = at
		}
	}
	p.readLandings(ctx, sources, outlines, queueLandings)
	return p
}

// run is one run's record, and false where none is held or it does not read.
func (p *workItemPlacer) run(runID string) (runstate.State, bool) {
	run, err := p.recordOf(runID)
	return run, err == nil
}

func (p *workItemPlacer) recordOf(runID string) (runstate.State, error) {
	outline, known := p.outlines[runID]
	switch {
	case !known:
		return runstate.State{}, errors.New("no run is recorded under that identifier")
	case outline.Unreadable != "":
		return runstate.State{}, errors.New(outline.Unreadable)
	}
	held, already := p.read[runID]
	if !already {
		held.run, held.err = p.records.Read(runID)
		p.read[runID] = held
	}
	return held.run, held.err
}

// readLandings is every item whose work a record says landed: by the merge
// queue on any of its runs, by a run whose pull request or whose merge by a
// person is recorded as merged, by a landed document that answers it, or by the
// record that another item's landed change did its work. A close reason is
// never read, and Git is never asked whether a commit is still on its branch.
func (p *workItemPlacer) readLandings(ctx context.Context, sources Sources, outlines []runstate.RunOutline, queueLandings map[string]time.Time) {
	note := func(id string, at time.Time) {
		if id = strings.TrimSpace(id); id == "" {
			return
		}
		if known, already := p.landed[id]; !already || known.at.IsZero() || (!at.IsZero() && at.After(known.at)) {
			p.landed[id] = workLanding{at: at}
		}
	}
	for _, run := range outlines {
		at, byQueue := queueLandings[run.RunID]
		if !byQueue {
			if !run.Landed {
				continue
			}
			at = run.LandedAt
		}
		note(run.WorkItemID, at)
		for _, answered := range run.Answers {
			note(answered, at)
		}
	}
	documents := &epicStandings{ctx: ctx, conversations: epicConversationsOf(sources)}
	for _, document := range documents.documentLandings() {
		for _, answered := range document.answers {
			note(answered, document.at)
		}
	}
	for id, item := range p.items {
		if strings.TrimSpace(item.Landing) != "" {
			note(id, time.Time{})
		}
	}
	if epics := p.standing.Epics; epics != nil && epics.read {
		for id, item := range p.items {
			if _, already := p.landed[id]; already || item.Status != trackerClosed {
				continue
			}
			if tie, tied := epics.view.Tie(id); tied {
				note(id, p.landed[tie.DeliveredBy].at)
			}
		}
	}
}

// placed is one item's state before it is written as a row.
type placed struct {
	state     WorkItemStateKey
	detail    WorkItemDetailKey
	says      string
	since     time.Time
	mover     string
	after     *WorkItemAfter
	step      int
	afterStop bool
	// decision is what the item asks, where it needs a decision. Its question
	// and who decides are what the row says and names as the mover.
	decision *WorkItemDecision
}

func (p *workItemPlacer) place(item beads.WorkItem) (WorkItemRow, *WorkItemDecision) {
	return p.row(item, p.placeOf(item))
}

// row is an item's row for the place it was given.
func (p *workItemPlacer) row(item beads.WorkItem, at placed) (WorkItemRow, *WorkItemDecision) {
	if at.decision != nil {
		at.mover, at.says = at.decision.Decider, at.decision.Asks
	}
	row := WorkItemRow{ID: item.ID, Title: item.Title, Priority: item.Priority, State: at.state, Detail: at.detail,
		Says: singleLine(at.says, maxRowSaysBytes), Mover: at.mover, After: at.after,
		Step: at.step, StepSays: stepSays(at.state, at.detail, at.step, at.afterStop)}
	if !at.since.IsZero() {
		since := at.since.UTC()
		row.Since = &since
	}
	if !item.CreatedAt.IsZero() {
		filed := item.CreatedAt.UTC()
		row.Filed = &filed
	}
	if item.PlacedFirst() != nil && item.Status != trackerClosed {
		row.PlacedFirst = "placed first among P" + fmt.Sprint(item.Priority)
	}
	return row, at.decision
}

func (p *workItemPlacer) placeOf(item beads.WorkItem) placed {
	// 1. Closed.
	if item.Status == trackerClosed {
		if landing, landed := p.landed[item.ID]; landed {
			return placed{state: WorkItemMerged, detail: DetailMerged, since: landing.at, mover: moverName(ownership.MoverNobody), step: stepMerged}
		}
		return placed{state: WorkItemNotMerged, detail: DetailNotMerged, since: item.ClosedAt, mover: moverName(ownership.MoverNobody)}
	}
	// 2. Carried by a run in flight, or an approved change in a merge queue.
	if run, carried := p.carrying[item.ID]; carried {
		return p.placeRun(run)
	}
	if start, starting := p.starting[item.ID]; starting {
		return placed{state: WorkItemWorkedOn, detail: DetailStarting, says: start.Says(), mover: moverName(ownership.MoverHarness), step: stepWorkedOn}
	}
	hold, held := p.queue.holds.Holding(item.ID)
	var latest runstate.State
	outline, ran := p.latest[item.ID]
	if ran {
		var err error
		if latest, err = p.recordOf(outline.RunID); err != nil {
			return p.unreadable("its latest run " + outline.RunID + " could not be read: " + err.Error())
		}
	}
	if ran && latest.AwaitingMergeQueue() || held && (hold.MergeQueued || hold.MergeQueueHandedBack) {
		return p.placeQueued(item, latest, hold)
	}
	entry, admitted := p.queue.entries[item.ID]
	if p.queue.err != nil {
		return p.unreadable(p.queue.err.Error())
	}
	// 3. Held after a run that stopped.
	if runID, raised := runstate.RaisedBy(item.Parking.Reason()); raised {
		run, known := p.run(runID)
		at := placed{state: WorkItemStopped, detail: DetailCannotBeMet, step: p.stepOf(runID)}
		recorded := item.Parking.Reason()
		if known {
			recorded, at.since = run.EscalationReason(), stoppedAt(run)
		}
		at.decision = decisionOf(runstate.StopEscalated, ownership.Resolve(ownership.KindStoppage, ownership.Record{}).Owner, recorded, at.since)
		return at
	}
	if item.Parking.Parked() {
		return p.parked(item, hold, held)
	}
	if admitted && entry.NeedsDesign && ran && latest.RaisedForDesign() {
		return placed{state: WorkItemStopped, detail: DetailDesignFirst, says: latest.LandingReason, since: stoppedAt(latest),
			mover: moverName(ownership.MoverArchitect), step: p.stepOf(latest.RunID)}
	}
	if held {
		return p.placeHeld(item, hold)
	}
	if !admitted {
		return p.placeClaimed(item, latest, ran)
	}
	// 4. Held for any other reason.
	if at, heldBack := p.placeHeldBack(item, entry); heldBack {
		return at
	}
	// 5. Ready.
	return p.placeReady(item, entry)
}

// placeRun is an item a run in flight carries.
func (p *workItemPlacer) placeRun(run RunningRun) placed {
	state, known := p.run(run.RunID)
	if !known {
		return p.unreadable("the record of run " + run.RunID + ", which is carrying it, could not be read")
	}
	// A row says when the run entered its phase, unless what it waits on or the
	// check it is at has a time of its own; a run whose record does not hold
	// that says none.
	at := placed{state: WorkItemWorkedOn, since: phaseSince(state), mover: moverName(ownership.MoverHarness), step: stepWorkedOn}
	landing := state.ApprovedAwaitingIntegration()
	switch state.Phase {
	case runstate.PhaseIntegrating, runstate.PhaseCompleting, runstate.PhaseCleaningUp, runstate.PhaseComplete:
		landing = true
	}
	if landing {
		if state.Phase == runstate.PhaseReviewing {
			// The phase is still the review the approval ended.
			at.since = time.Time{}
		}
		at.state, at.detail, at.step = WorkItemApproved, DetailLanding, stepApproved
		if run.wait != nil {
			at.says, at.since, at.mover = run.Waiting, run.WaitingSince, p.runWaitMover(state, run)
		}
		return at
	}
	if wait := state.CIWait; wait.Waiting() {
		if wait.Decided == nil {
			at.detail, at.since, at.mover = DetailChecksGitHub, wait.PushedAt, moverName(ownership.MoverForge)
			return at
		}
		at.detail, at.since, at.says = DetailAnswered, wait.Decided.At, wait.Decided.Says
		if run.NotContinued != "" {
			at.says += "; " + run.NotContinued
		}
		return at
	}
	if run.wait != nil {
		at.detail, at.says, at.since, at.mover = DetailPaused, run.Waiting, run.WaitingSince, p.runWaitMover(state, run)
		if state.DependencyPause != nil && len(state.DependencyPause.Blockers) > 0 {
			at.after = p.afterItem("Waits on", state.DependencyPause.Blockers[0])
		}
		return at
	}
	switch state.Phase {
	case runstate.PhaseDeveloping:
		at.detail = DetailDeveloping
		if state.RepairAttempts > 0 {
			at.detail, at.says = DetailRepair, fmt.Sprintf("repair round %d", state.RepairAttempts)
		}
	case runstate.PhaseChecking:
		at.detail, at.says = DetailChecksHere, run.Checks
		if state.CheckStage != nil {
			at.since = state.CheckStage.StartedAt
		}
	case runstate.PhaseReviewing:
		at.detail = DetailInReview
	default:
		at.detail = DetailStarting
	}
	return at
}

// phaseSince is when the run entered its phase, and no time where its record
// does not say.
func phaseSince(state runstate.State) time.Time {
	if state.PhaseSince == nil {
		return time.Time{}
	}
	return *state.PhaseSince
}

// runWaitMover is who ends the wait a run in flight is in.
func (p *workItemPlacer) runWaitMover(state runstate.State, run RunningRun) string {
	switch {
	case run.NoProcess == "" && state.ForgeWait != nil:
		return moverName(ownership.MoverForge)
	case run.NoProcess == "" && state.EpicWait != nil:
		return moverName(ownership.Resolve(ownership.KindHeldWork, ownership.Record{OutsideNamedEpics: true}).Owner)
	}
	return moverName(ownership.MoverHarness)
}

// placeQueued is an item whose approved change is in a merge queue, or was
// handed back by one.
func (p *workItemPlacer) placeQueued(item beads.WorkItem, run runstate.State, hold backlog.Hold) placed {
	at := placed{state: WorkItemApproved, detail: DetailInQueue, mover: moverName(ownership.MoverHarness), step: stepApproved}
	if hold.MergeQueueHandedBack {
		at.detail, at.since = DetailHandedBack, hold.Since
		return p.placeHandedBack(item, hold, at)
	}
	if run.MergeQueue != nil {
		at.since = run.MergeQueue.AdmittedAt
	}
	entry, known := p.queued[run.RunID]
	if !known || entry.State == QueueEntryWaiting {
		return at
	}
	at.detail, at.says, at.since = DetailLanding, entry.Step, time.Time{}
	if entry.State == QueueEntryHandedBack {
		at.detail = DetailHandedBack
	}
	if entry.StepSince != nil {
		at.since = *entry.StepSince
	}
	return at
}

// placeHandedBack is who moves a change the merge queue gave the development
// manager, and why. The question is asked only while no decision about the run
// stands: one already made says what it waits for instead.
func (p *workItemPlacer) placeHandedBack(item beads.WorkItem, hold backlog.Hold, at placed) placed {
	decision, decided := p.decisionAbout(item.ID, hold.RunID)
	if open := p.replacedBy(item.ID, decision, decided); len(open) > 0 {
		return p.covered(open, decision.DecidedAt, at.step)
	}
	if waits := strings.TrimSpace(hold.WaitsOn); waits != "" && p.unfinished(waits) {
		at.says, at.mover, at.after = "the development manager decided to wait for another item", "", p.afterItem("Waits on", waits)
		return at
	}
	if p.waitsUntil(hold, &at) {
		return at
	}
	if !hold.Decided {
		at.decision = p.decisionAboutHold(item.ID, hold, decision, decided)
		return at
	}
	// The hold's reason opens with the queue's account, which can fill the row
	// before it reaches the decision, so the row says the decision alone.
	at.says = awaitingCarryOutClause
	record := ownership.Record{AwaitingCarryOut: true}
	switch {
	case hold.WaitsOnParking && item.Parking.Parked():
		at.says, record = awaitingUnparkingClause, ownership.Record{Parked: true}
	case hold.WaitsOnNamedEpics:
		at.says = awaitingNamedEpicsClause
	}
	at.mover = moverName(ownership.Resolve(ownership.KindHeldWork, record).Owner)
	return at
}

// waitsUntil says a decision to wait until a set time and who ends the wait, and
// is false where no such wait stands. The hold alone says whether it does, so
// that the row and the not-startable line never disagree about the time.
func (p *workItemPlacer) waitsUntil(hold backlog.Hold, at *placed) bool {
	if hold.WaitsUntil.IsZero() {
		return false
	}
	at.says = waitsUntilSays(hold.WaitDecidedAt, hold.WaitsUntil)
	at.mover = moverName(ownership.Resolve(ownership.KindHeldWork, ownership.Record{AwaitingTime: true}).Owner)
	return true
}

// replacedBy is the open pieces an item was split into by the decision about
// its run, and none where that is not what was decided.
func (p *workItemPlacer) replacedBy(item string, decision runstate.TriageDecision, decided bool) []string {
	if !decided || decision.Decision != runstate.TriageDecisionRescope {
		return nil
	}
	return p.openPieces(item)
}

// placeHeld is an item held after a run that stopped.
func (p *workItemPlacer) placeHeld(item beads.WorkItem, hold backlog.Hold) placed {
	at := placed{state: WorkItemStopped, detail: DetailNeedsDecision, says: hold.Reason, since: hold.Since,
		mover: moverName(ownership.Resolve(ownership.KindHeldWork, ownership.Record{}).Owner), step: p.stepOf(hold.RunID)}
	decision, decided := p.decisionAbout(item.ID, hold.RunID)
	if open := p.replacedBy(item.ID, decision, decided); len(open) > 0 {
		return p.covered(open, decision.DecidedAt, at.step)
	}
	if waits := strings.TrimSpace(hold.WaitsOn); waits != "" && p.unfinished(waits) {
		at.detail, at.mover, at.after = DetailWaitsDecided, "", p.afterItem("Waits on", waits)
	} else if p.waitsUntil(hold, &at) {
		at.detail, at.since = DetailWaitsDecided, hold.WaitDecidedAt
		return at
	} else if hold.Decided {
		at.detail = DetailDecided
		at.mover = moverName(ownership.Resolve(ownership.KindHeldWork, ownership.Record{AwaitingCarryOut: true}).Owner)
	} else {
		at.decision = p.decisionAboutHold(item.ID, hold, decision, decided)
		return at
	}
	if decided {
		at.since = decision.DecidedAt
	}
	return at
}

// decisionAbout is the decision standing about the run a hold names, and false
// where none does: a repair carried out since, or a wait that ran out, decides
// nothing about what holds the item now.
func (p *workItemPlacer) decisionAbout(workItemID, runID string) (runstate.TriageDecision, bool) {
	run, known := p.run(runID)
	if !known {
		return runstate.TriageDecision{}, false
	}
	counters, problem := p.triage(workItemID)
	if problem != "" {
		return runstate.TriageDecision{}, false
	}
	standing, found := runstate.StandingAboutRunIn(run, counters, p.now)
	return standing.TriageDecision(), found && standing.Rule.Decided
}

// placeClaimed is an item the tracker marks in progress that no run in flight
// carries.
func (p *workItemPlacer) placeClaimed(item beads.WorkItem, latest runstate.State, ran bool) placed {
	if !ran && item.Status == backlog.StatusClaimed {
		return p.placeNeverRun(item)
	}
	if ran && latest.Status == runstate.StatusSucceeded {
		if at, held := p.heldWhileMarked(item); held {
			return at
		}
	}
	if claim, unowned := p.unowned[item.ID]; unowned {
		kind, since, recorded := runstate.StopUnknown, time.Time{}, claim.Says
		if run, known := p.run(claim.RunID); known {
			kind, since = stopKind(run), stoppedAt(run)
			if words := stopRecorded(run); words != "" {
				recorded = words
			}
		}
		return placed{state: WorkItemStopped, detail: DetailNeedsDecision, since: since, step: p.stepOf(claim.RunID),
			decision: decisionOf(kind, claim.Owner.Owner, recorded, since)}
	}
	if ran && latest.Status.Terminal() {
		at := placed{state: WorkItemApproved, detail: DetailLanding, step: stepApproved, mover: moverName(ownership.MoverHarness)}
		switch {
		case latest.WaitingForPersonMerge():
			at.says, at.since = "its pull request waits for a person to merge it", latest.PersonMerge.Since
			at.mover = moverName(ownership.Resolve(ownership.KindPublication, ownership.Record{PullRequest: true, WaitingForPerson: true, UpdateRefused: latest.PersonMerge.UpdateRefused != ""}).Owner)
			return at
		case latest.WaitingForTeamMerge():
			at.says, at.mover = "its change waits for the team to merge it", "The team"
			return at
		case latest.AwaitingForge():
			at.says = "its pull request has not merged yet"
			if latest.PullRequest != nil && latest.PullRequest.MergeQueued {
				at.mover = moverName(ownership.MoverForge)
			}
			return at
		case latest.Integration != nil:
			at.says = "its change landed, and closing the item is not finished"
			return at
		}
	}
	why := p.standing.ClaimedNoRunProblem
	if why == "" {
		why = p.standing.RunningProblem
	}
	if why == "" {
		why = "the tracker marks it " + item.Status + ", and no record says what is carrying it"
	}
	return p.unreadable(why)
}

// know takes in the items listed, and which is a piece of which.
func (p *workItemPlacer) know(listed []beads.WorkItem) {
	for _, item := range listed {
		p.items[item.ID] = item
		if parent := item.DecomposedFrom(); parent != "" {
			p.pieces[parent] = append(p.pieces[parent], item.ID)
		}
	}
}

// placeNeverRun is an item marked in progress that never had a run. Nothing
// stopped, so nobody owes a decision on it: what holds it is said, then its open
// pieces, and otherwise the mark itself.
func (p *workItemPlacer) placeNeverRun(item beads.WorkItem) placed {
	if at, held := p.heldWhileMarked(item); held {
		return at
	}
	if open := p.openPieces(item.ID); len(open) > 0 {
		return p.covered(open, time.Time{}, stepUnknown)
	}
	return placed{state: WorkItemWorkedOn, detail: DetailByHand, says: markedByHandSays(item.Assignee, item.StartedAt), since: item.StartedAt,
		mover: moverName(ownership.Resolve(ownership.KindStoppage, ownership.Record{NeverRan: true}).Owner)}
}

// heldWhileMarked is an item marked in progress that something else holds: a
// role's conversation does it, it is parked, it needs a design, or it needs a
// step only a person can take. The backlog leaves an item so marked out of its
// order, so the holds are read from the item itself. The list has already placed
// a parked one (placeOf); the holder line asks here first.
func (p *workItemPlacer) heldWhileMarked(item beads.WorkItem) (placed, bool) {
	if item.Parking.Parked() {
		return p.parked(item, backlog.Hold{}, false), true
	}
	entry := backlog.Entry{ID: item.ID, Executor: item.Executor, NeedsDesign: domain.NeedsDesign(item.Labels)}
	if declared := humangate.Of(item); declared.Pending(nil).Holds() {
		var discharged map[string][]string
		if p.gates != nil {
			// Gates that cannot be read hold, as they do for the queue.
			discharged, _ = p.gates.DischargedGates()
		}
		entry.HumanGates = declared.Pending(discharged[item.ID])
	}
	if entry.Executor.DeveloperRun() && !entry.NeedsDesign && !entry.HumanGates.Holds() {
		return placed{}, false
	}
	return p.placeHeldBack(item, entry)
}

// markedByHandSays is what is known of a mark no run of the harness is behind.
// The harness writes its own claims under a person's name too, so the mark is
// said to be under the name and never that the person is working on it.
func markedByHandSays(assignee string, since time.Time) string {
	under := "under no name"
	if name := strings.TrimSpace(assignee); name != "" {
		under = "under the name " + name
	}
	when := "since when is not recorded"
	if !since.IsZero() {
		when = "since " + localMoment(since)
	}
	return "marked in progress " + under + ", " + when + "; the harness has no run of it; " +
		"the mark clears when the item is closed or put back to open, or when a run takes it"
}

// unreadable is an item a record that could not be read leaves unplaced.
func (p *workItemPlacer) unreadable(why string) placed {
	return placed{state: WorkItemHeldBack, detail: DetailUnreadable, mover: moverName(ownership.MoverHarness),
		says: why + " (read at " + localMoment(p.now) + ")"}
}

// heldBack is an item held for a reason of its own. One a stopped run also
// holds keeps that run's step.
func (p *workItemPlacer) heldBack(detail WorkItemDetailKey, says string, since time.Time, owner ownership.Record, hold backlog.Hold, afterStop bool) placed {
	at := placed{state: WorkItemHeldBack, detail: detail, says: says, since: since, step: stepHeldBack,
		mover: moverName(ownership.Resolve(ownership.KindHeldWork, owner).Owner)}
	if run, known := p.run(hold.RunID); afterStop && known && !run.RecordedAsMerged() {
		at.step, at.afterStop = p.stepOf(hold.RunID), true
	}
	return at
}

func (p *workItemPlacer) parked(item beads.WorkItem, hold backlog.Hold, afterStop bool) placed {
	return p.heldBack(DetailParked, item.Parking.Reason(), item.ParkedAt, ownership.Record{Parked: true}, hold, afterStop)
}

func (p *workItemPlacer) covered(open []string, since time.Time, stoppedStep int) placed {
	at := placed{state: WorkItemHeldBack, detail: DetailCovered, says: count(len(open), "smaller piece") + " still open", since: since, step: stepHeldBack,
		mover: "Its open pieces", after: p.afterItem("Its first open piece", open[0])}
	if stoppedStep != stepUnknown {
		at.step, at.afterStop = stoppedStep, true
	}
	return at
}

// placeHeldBack is an admitted item held for a reason other than a stopped run,
// and false for one nothing holds.
func (p *workItemPlacer) placeHeldBack(item beads.WorkItem, entry backlog.Entry) (placed, bool) {
	held := func(detail WorkItemDetailKey, says string, since time.Time, owner ownership.Record) (placed, bool) {
		return p.heldBack(detail, says, since, owner, backlog.Hold{}, false), true
	}
	kept := time.Time{}
	if entry.SchedulingWait != nil {
		kept = entry.SchedulingWait.ReasonSince
	}
	if !entry.Ready {
		switch kind := entry.HoldKind(); kind {
		case backlog.HeldByConversation:
			at, _ := held(DetailConversation, "", time.Time{}, ownership.Record{})
			at.mover = moverName(ownership.Resolve(ownership.KindCarriedItem, ownership.Record{Role: entry.Executor.Role()}).Owner)
			return at, true
		case backlog.HeldForDesign:
			return held(DetailNeedsDesign, "", entry.NeedsDesignSince, ownership.Record{NeedsDesign: true})
		case backlog.HeldForAGate:
			at, _ := held(DetailPersonStep, entry.Hold(), time.Time{}, ownership.Record{})
			at.mover = moverName(ownership.Resolve(ownership.KindHumanGate, ownership.Record{}).Owner)
			return at, true
		case backlog.HeldWaitingOn, backlog.HeldInherited:
			if !waitsOnOtherWork(entry.SchedulingWait) {
				kept = time.Time{}
			}
			at, _ := held(DetailComesAfter, "", kept, ownership.Record{WaitsOnWork: true})
			waits := entry.WaitingOn
			switch {
			case kind == backlog.HeldInherited:
				at.says = entry.Hold()
				if len(entry.InheritedBlocks) > 0 && len(entry.InheritedBlocks[0].WaitsOn) > 0 {
					waits = []string{entry.InheritedBlocks[0].WaitsOn[0].ID}
				}
			case entry.AwaitingLanding:
				at.says, waits = entry.Awaiting, []string{item.DecomposedFrom()}
			case len(waits) > 1:
				at.says = "and " + count(len(waits)-1, "more item")
			}
			if len(waits) > 0 && waits[0] != "" {
				at.after, at.mover = p.afterItem("Comes after", waits[0]), ""
			}
			return at, true
		default:
			return p.unreadable(entry.Hold()), true
		}
	}
	if covering := p.queue.coverage.Covering(item.ID); len(covering) > 0 {
		return p.covered(covering, time.Time{}, stepUnknown), true
	}
	if paused := pausedBy(p.queue.pausing, item.ID); paused != nil {
		at, _ := held(DetailInstruction, paused.Unresolved, paused.ReceivedAt, ownership.Record{})
		at.mover = moverName(ownership.Resolve(ownership.KindDirective, ownership.Record{}).Owner)
		return at, true
	}
	wait, class := keptWait(entry), runstate.PassedOverClass("")
	says := ""
	if wait != nil {
		class, says = runstate.PassedOverClass(wait.Class), wait.Reason
	}
	refusal := p.refused[item.ID]
	switch {
	case refusal.Kind == backlog.HeldByEpicBudget:
		return held(DetailOutsideEpics, refusal.Reason, kept, ownership.Record{HeldByEpicBudget: true})
	case class == runstate.PassedOverOutsideNamedEpics, refusal.Kind == backlog.HeldOutsideEpics,
		p.scope.On && p.scope.Outside != nil && p.scope.Outside(item.ID):
		if class != runstate.PassedOverOutsideNamedEpics {
			says, kept = "it is in none of the open epics", time.Time{}
		}
		return held(DetailOutsideEpics, says, kept, ownership.Record{OutsideNamedEpics: true})
	case class == runstate.PassedOverPrerequisiteUnmet:
		at, _ := held(DetailElsewhere, says, kept, ownership.Record{})
		return at, true
	case class == runstate.PassedOverWaitingOnAnotherFactory:
		at, _ := held(DetailElsewhere, says, kept, ownership.Record{})
		at.mover = "The other factory"
		return at, true
	}
	return placed{}, false
}

// placeReady is a ready item, with why it has not started (StartReasons.Of).
func (p *workItemPlacer) placeReady(item beads.WorkItem, entry backlog.Entry) placed {
	at := placed{state: WorkItemReady, detail: DetailNotStarting, says: noReasonOnRecord, mover: moverName(ownership.MoverHarness), step: stepReady}
	wait := keptWait(entry)
	reason, found := p.queue.reasons.Of(item.ID, wait)
	if !found {
		if refused := p.refused[item.ID]; refused.Kind == backlog.HeldByStall {
			at.says = refused.Reason
		}
		return at
	}
	at.says, at.since, at.mover = reason.Says, reason.Since, ""
	if reason.Owner.Owner != "" {
		at.mover = moverName(reason.Owner.Owner)
	}
	switch {
	case reason.full:
		at.detail, at.mover = DetailNoSlot, moverName(ownership.MoverHarness)
	case reason.Kind == backlog.HeldByStall:
		if stop := p.queue.reasons.stop.Reason; stop == ReasonNoWatchSession || stop == ReasonUnwatched {
			break
		}
		at.detail = DetailStartsHeld
		if wait != nil {
			at.says += "; the scheduler's own reason before that: " + wait.Reason
		}
	case reason.Class == runstate.PassedOverSequencedBehindWork:
		at.detail = DetailSameFiles
		if other := p.namedIn(reason.Says, item.ID); other != "" {
			at.after, at.mover = p.afterItem("Changes the same files as", other), ""
		}
	case reason.Class == runstate.PassedOverLeftForAnotherSlot, reason.Class == runstate.PassedOverAlreadyTried:
		at.detail = DetailTriedAgain
	case reason.Class == runstate.PassedOverWaitingOnUsageWindow:
		at.detail, at.mover = DetailTriedAgain, moverName(ownership.MoverProvider)
	case reason.Class == "" && reason.Owner.Owner != "":
		at.detail = DetailStartsHeld
	}
	return at
}

// stepOf is the step a stopped run had reached: approved where its change stood
// approved when it stopped, being worked on otherwise, and unknown where no
// record of the run is held.
func (p *workItemPlacer) stepOf(runID string) int {
	run, known := p.run(runID)
	switch {
	case !known:
		return stepUnknown
	case run.ApprovedAwaitingIntegration(), run.ReviewDecision == runstate.ReviewApprove && (run.Integration != nil || run.MergeQueue != nil):
		return stepApproved
	}
	return stepWorkedOn
}

// openPieces is every unfinished item broken out of one, at any depth.
func (p *workItemPlacer) openPieces(id string) []string {
	var open []string
	seen := map[string]bool{id: true}
	for next := []string{id}; len(next) > 0; next = next[1:] {
		for _, piece := range p.pieces[next[0]] {
			if seen[piece] {
				continue
			}
			seen[piece] = true
			next = append(next, piece)
			if p.unfinished(piece) {
				open = append(open, piece)
			}
		}
	}
	return open
}

func (p *workItemPlacer) unfinished(id string) bool {
	item, listed := p.items[id]
	return listed && item.Status != trackerClosed
}

func (p *workItemPlacer) afterItem(says, id string) *WorkItemAfter {
	return &WorkItemAfter{Says: says, ID: id, Title: p.items[id].Title}
}

// namedIn is the first other work item a reason names.
func (p *workItemPlacer) namedIn(reason, own string) string {
	for _, word := range strings.FieldsFunc(reason, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '.'
	}) {
		word = strings.Trim(word, ".-")
		if _, listed := p.items[word]; listed && word != own {
			return word
		}
	}
	return ""
}

// moverName is a mover as a row names it.
func moverName(mover ownership.Mover) string {
	switch mover {
	case ownership.MoverForge:
		return "GitHub"
	case ownership.MoverNobody:
		return "Nobody"
	}
	name := strings.TrimPrefix(mover.WaitingOn(), "Waiting on ")
	first, size := utf8.DecodeRuneInString(name)
	return string(unicode.ToUpper(first)) + name[size:]
}
