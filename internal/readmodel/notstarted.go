package readmodel

// Why a ready item has not started, answered in one place.
//
// StartReasons.Of answers with the first reason on record, in the order
// docs/designs/every-work-item-and-its-state.md gives: what stops all new work;
// the reason the scheduler kept on the item; epic mode, where it refuses the
// item; the scheduler's account of the slots its latest look left empty; a look
// still being finished; and every developer slot being taken. An item none of
// them explains has no reason, and only such an item can be part of a stall.
// Status, its lists, the dashboard, the work items view, the stall alarm and
// the channel's hourly message all ask here.
//
// What the scheduler wrote counts only while it is still looking. A scheduler
// whose latest look began longer ago than the stall alarm's limit has hung, and
// what it said before that is not why nothing starts now. Where no stamp of its
// latest look can be read, what it said is taken as it stands. A reason of a kind
// this build does not know is passed on in the scheduler's own words, with
// nobody named as its mover.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// NotStarted is one recorded reason a ready item has not started.
type NotStarted struct {
	// Kind is the pile the lists put the item in.
	Kind backlog.HoldKind
	// Says is the reason in the words it was recorded in, and Since when it
	// began, zero where nothing says.
	Says  string
	Since time.Time
	// Class is the scheduler's own kind for a reason it kept on the item.
	Class runstate.PassedOverClass
	// Owner is who moves it, and Next what they do. Owner is empty for a kind
	// this build does not know.
	Owner ownership.Answer
	Next  string
	// full marks every developer slot being taken.
	full bool
}

// StartReasons is what one reading holds that says why ready items have not
// started. The zero value explains nothing.
type StartReasons struct {
	// stop is what stops all new work, and busy a look the scheduler has not
	// finished; stopOwner is who ends whichever of them stands.
	stop, busy Stall
	stopOwner  ownership.Answer
	full       Stall
	epics      *Epics
	budget     map[string]budgetHeld
	// account is the scheduler's standing account of the slots it left empty.
	account *runstate.EmptySlots
	// looked says nothing shows the running scheduler's latest look to have begun
	// before the stall alarm's limit; pulled is when it began, zero where no
	// stamp of it could be read.
	looked bool
	pulled time.Time
	// waiting is the earliest ready work can have been waiting (ReadyWaitingSince).
	waiting time.Time
	session string
}

// ReadStartReasons is the scheduler's own reasons as the watch log holds them.
// pulled is when the running session began its latest look, and zero where that
// cannot be shown.
func ReadStartReasons(sessions []runstate.WatchTransition, pulled, now time.Time) StartReasons {
	reasons := StartReasons{session: newestSession(sessions), pulled: pulled, waiting: ReadyWaitingSince(sessions, pulled)}
	if reasons.session == "" {
		return reasons
	}
	reasons.looked = pulled.IsZero() || now.Sub(pulled) <= DefaultStallThreshold
	if account, session, standing := LatestEmptySlots(sessions); standing && session == reasons.session {
		reasons.account = &account
	}
	return reasons
}

// LatestLook is when the newest running session on the log began its latest
// look for work, as it stamped beside the watch lock, and zero where no stamp
// of that session can be read.
func LatestLook(sessions []runstate.WatchTransition, pulls WatchPulls) time.Time {
	pull := readLatestPull(Sources{WatchPulls: pulls})
	if pull.session == "" || pull.session != newestSession(sessions) {
		return time.Time{}
	}
	return pull.at
}

// startReasonsOf is ReadStartReasons with what stopped the choosing of work.
func startReasonsOf(sources Sources, stopped Stall, held switches, now time.Time) StartReasons {
	var reasons StartReasons
	if sources.Sessions != nil {
		if sessions, err := sources.Sessions.List(); err == nil {
			reasons = ReadStartReasons(sessions, LatestLook(sessions, sources.WatchPulls), now)
		}
	}
	switch stopped.Reason {
	case "", ReasonSessionIdle:
		return reasons
	case ReasonNoCapacity:
		reasons.full = stopped
	case ReasonClearing, ReasonTrackerWait:
		reasons.busy = stopped
	default:
		reasons.stop = stopped
	}
	reasons.stopOwner = ownership.Resolve(ownership.KindStall, stallRecord(stopped, held))
	return reasons
}

// Of is why the ready item has not started, and false where nothing on record
// says. wait is the reason the scheduler kept on it, where it keeps one.
func (r StartReasons) Of(id string, wait *beads.SchedulingWait) (NotStarted, bool) {
	if r.stop.Stopped() {
		return r.stalled(r.stop), true
	}
	if r.looked && wait != nil && wait.Valid() && !waitsOnOtherWork(wait) {
		return keptReason(*wait), true
	}
	if held, refused := r.budget[id]; refused {
		return NotStarted{Kind: backlog.HeldByEpicBudget,
			Says:  "held by the budget you set on " + held.epic + ", which refuses its start" + budgetRefusal(held.epic, held.why),
			Owner: ownership.Resolve(ownership.KindHeldWork, ownership.Record{HeldByEpicBudget: true})}, true
	}
	if r.epics.keepsOut(id) {
		return outsideEpics(), true
	}
	if reason, named := r.accountOf(id); named {
		return reason, true
	}
	if r.busy.Stopped() {
		return r.stalled(r.busy), true
	}
	if r.full.Stopped() {
		full := r.stalled(r.full)
		full.full = true
		return full, true
	}
	return NotStarted{}, false
}

// outsideEpics is epic mode refusing an item outside every open epic.
func outsideEpics() NotStarted {
	return NotStarted{Kind: backlog.HeldOutsideEpics, Says: outsideNamedEpics,
		Owner: ownership.Resolve(ownership.KindHeldWork, ownership.Record{OutsideNamedEpics: true})}
}

func (r StartReasons) stalled(stall Stall) NotStarted {
	return NotStarted{Kind: backlog.HeldByStall, Says: stall.Says, Since: stall.Since, Owner: r.stopOwner, Next: stallNext(stall)}
}

// keptReason is the reason the scheduler kept on an item.
func keptReason(wait beads.SchedulingWait) NotStarted {
	class := runstate.PassedOverClass(wait.Class)
	reason := NotStarted{Kind: backlog.HeldByScheduler, Says: wait.Reason, Since: wait.ReasonSince, Class: class}
	if _, known := passedOverClauses[class]; !known {
		reason.Next = "nothing this build can name: the scheduler looks again at its next pull"
		return reason
	}
	if owned, named := passedOverOwned[class]; named {
		reason.Owner, reason.Next = ownership.Resolve(owned.kind, owned.record), owned.settles
		return reason
	}
	record := ownership.Record{WaitsOnWork: true}
	switch class {
	case runstate.PassedOverOutsideNamedEpics:
		reason.Kind, record = backlog.HeldOutsideEpics, ownership.Record{OutsideNamedEpics: true}
	case runstate.PassedOverPrerequisiteUnmet, runstate.PassedOverHeldForAPerson:
		record = ownership.Record{}
	}
	reason.Owner = ownership.Resolve(ownership.KindHeldWork, record)
	_, reason.Next, _ = strings.Cut(SchedulingWaitWhose(wait), " — ")
	return reason
}

// accountOf is the scheduler's account of its empty slots as the item's reason:
// what it says of the item where it names it, and otherwise the account's one
// cause. A cause that is not known is no reason, and neither is an account that
// names every item it passed over and not this one.
func (r StartReasons) accountOf(id string) (NotStarted, bool) {
	account := r.account
	if !r.looked || account == nil || account.Cause == ownership.EmptySlotNotKnown || !account.Cause.Valid() {
		return NotStarted{}, false
	}
	owner := ownership.Resolve(ownership.KindEmptySlot, ownership.Record{EmptySlot: account.Cause, Hold: account.Hold})
	reason := NotStarted{Kind: backlog.HeldByScheduler, Says: account.Reason, Since: account.Since, Owner: owner, Next: owner.Remedy}
	for _, passed := range account.Passed {
		if passed.WorkItemID == id {
			reason.Says = passed.Why
			return reason, true
		}
	}
	return reason, len(account.Passed) == 0 || account.Ready > len(account.Passed)
}

// Unexplained is how many of the ready items have no reason on record, which is
// what the stall alarm counts.
func (r StartReasons) Unexplained(items []beads.WorkItem) int {
	unexplained := 0
	for _, item := range items {
		if _, explained := r.Of(item.ID, item.SchedulingWait); !explained {
			unexplained++
		}
	}
	return unexplained
}

// underEpics is the reasons with what epic mode refuses among them.
func (r StartReasons) underEpics(epics *Epics) StartReasons {
	r.epics = epics
	if starts, read := epics.starts(false); read {
		r.budget = starts.budget
	}
	return r
}

// stood reports ready work and a free slot having stood side by side for the
// stall alarm's limit. The scheduler's standing account dates both; without one
// the slot has stood where no run held it within the limit, which the run index
// answers from the runs that started or ended since and those not ended.
func (r StartReasons) stood(sources Sources, now time.Time) bool {
	since := r.waiting
	if recent, ok := sources.Runs.(ThroughputRuns); ok && r.account == nil {
		from := now.Add(-DefaultStallThreshold)
		if runs, _, err := recent.RunsEndedOrStartedSince(from); err == nil {
			// The latest hold before the window is not read, only that it is over.
			since = laterOf(since, from)
			if held := LastHeld(runs, nil); !held.After(now) {
				since = laterOf(since, held)
			}
			for _, run := range runs {
				if run.CIWait.Waiting() && run.CIWait.PushedAt.Before(now) {
					since = laterOf(since, run.CIWait.PushedAt)
				}
			}
		}
	}
	return !since.IsZero() && now.Sub(since) >= DefaultStallThreshold
}

func laterOf(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// unstarted is the pass-level answer where a free slot has stood beside a ready
// item no reason explains although the session reads as choosing work, or where
// the session's latest look began too long ago to answer for anything. Any
// other answer is returned as it is.
func (r StartReasons) unstarted(stopped Stall, sources Sources, running int, now time.Time, ready []backlog.Entry) Stall {
	if stopped.Problem != "" || (stopped.Reason != "" && stopped.Reason != ReasonSessionIdle) || r.pulled.IsZero() || sources.Capacity <= running || !r.stood(sources, now) {
		return stopped
	}
	if stopped.Reason == ReasonSessionIdle && r.looked {
		return stopped
	}
	if !slices.ContainsFunc(ready, func(entry backlog.Entry) bool {
		_, explained := r.Of(entry.ID, keptWait(entry))
		return !explained
	}) {
		return stopped
	}
	says := fmt.Sprintf("the watch session %s began its latest look for work at %s and has started nothing, with no reason on record", r.session, localMoment(r.pulled))
	if !r.looked {
		says = fmt.Sprintf("the watch session %s began its latest look for work at %s and has not begun another", r.session, localMoment(r.pulled))
	}
	return Stall{Reason: ReasonSessionIdle, Says: says, Since: r.pulled}
}

// FreeSlots is developer slots standing free while every ready item has a
// reason on record for not starting. The slots are then no problem of their
// own; a reason that is one, such as no scheduler running, is said where it is.
type FreeSlots struct {
	Free int `json:"free"`
	// Says is the line in words, and Items each ready item with its reason as
	// its wait reason, empty where one reason holds them all and Says gives it.
	Says  string        `json:"says"`
	Items []WorkItemRef `json:"items,omitempty"`
}

func freeSlotsOver(free int, items []WorkItemRef) *FreeSlots {
	if free < 1 || len(items) == 0 {
		return nil
	}
	said := &FreeSlots{Free: free, Says: slotsFree(free) + " " + isAre(free) + " free; "}
	if !slices.ContainsFunc(items, func(item WorkItemRef) bool { return item.WaitReason != items[0].WaitReason }) {
		said.Says += count(len(items), "ready item") + " " + plural(len(items), "waits", "wait") + ": " + strings.TrimSuffix(items[0].WaitReason, ".")
		return said
	}
	said.Says += "each ready item says what it waits for"
	said.Items = items
	return said
}

func (s Standing) renderFreeSlots() string {
	if s.FreeSlots == nil {
		return ""
	}
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "  %s\n", s.FreeSlots.Says)
	listed, further := bound(len(s.FreeSlots.Items))
	for _, item := range s.FreeSlots.Items[:listed] {
		fmt.Fprintf(&rendered, "    %s: %s\n", s.named(item.WorkItemID, item.Title), item.WaitReason)
	}
	rendered.WriteString(remainder(further, "ready item"))
	return rendered.String()
}

// settleNotStarted puts each ready item the lists hold as stalled under its own
// reason, and calls a stall only over the items that have none.
//
// The lists are first read with one pass-level answer said against every ready
// item, before the epics are read. Here each item is asked about on its own.
// One with no reason stays in the stall once it and a free slot have stood the
// alarm's limit, and before that is ready with nothing said against it. Where no
// item is left in an idle session's stall, its entry leaves the attention line,
// which is returned, and so the Blocked list and the problems drawn from it.
//
// The empty-slot line is a problem only where a ready item has no reason, or
// where a slot is still counted for a run that is gone; otherwise it says what
// the ready items wait for. free is the slots free, and -1 where not known.
func (s *Standing) settleNotStarted(reasons StartReasons, stall Stall, sources Sources, free int, needs []Attention) []Attention {
	waits := make(map[string]WorkItemRef, len(s.AdmittedItems))
	for _, item := range s.AdmittedItems {
		waits[item.WorkItemID] = item
	}
	stood := free != 0 && reasons.stood(sources, s.ObservedAt)
	because, parked := s.Epics.restsBecause(stall)
	groups := map[string]*WaitGroup{}
	var order []string
	var kept []Refused
	var stalled, fresh, explained []WorkItemRef
	unexplained := 0
	place := func(ref WorkItemRef) (NotStarted, bool) {
		reason, found := reasons.Of(ref.WorkItemID, ref.SchedulingWait)
		// Lifting a stop of all new work would not start what epic mode keeps
		// out, so that is said under epic mode and not counted on the stop.
		if reason.Kind == backlog.HeldByStall && s.Epics.keepsOut(ref.WorkItemID) {
			reason = outsideEpics()
		}
		if !found {
			unexplained++
			return reason, false
		}
		explained = append(explained, WorkItemRef{WorkItemID: ref.WorkItemID, Title: ref.Title, WaitReason: reason.Says})
		return reason, true
	}
	for _, refused := range s.NotStartable {
		if refused.Kind != backlog.HeldByStall {
			kept = append(kept, refused)
			continue
		}
		admitted := waits[refused.WorkItemID]
		ref := WorkItemRef{WorkItemID: refused.WorkItemID, Title: refused.Title}
		reason, found := place(WorkItemRef{WorkItemID: refused.WorkItemID, Title: refused.Title, SchedulingWait: admitted.SchedulingWait})
		if !found && !stood {
			fresh = append(fresh, admitted)
			continue
		}
		if !found || reason.Kind == backlog.HeldByStall {
			stalled = append(stalled, ref)
			kept = append(kept, refused)
			continue
		}
		refused.Kind, refused.Reason = reason.Kind, reason.Says
		var group WaitGroup
		switch {
		case reason.Kind == backlog.HeldOutsideEpics:
			refused.Reason = "held by epic mode: " + because + "; it starts once it is added to an open epic, or epic mode is turned off"
			group = outsideEpicsGroup(nil, because, parked)
		case reason.Kind == backlog.HeldByEpicBudget:
			group = epicBudgetGroup(nil)
		default:
			if reason.Class != "" {
				refused.Reason = admitted.WaitReason
			}
			group = reason.group()
		}
		kept = append(kept, refused)
		key := string(group.Kind) + "\x00" + group.WaitsOn
		if groups[key] == nil {
			groups[key] = &group
			order = append(order, key)
		}
		groups[key].Items = append(groups[key].Items, ref)
	}
	for _, item := range s.StartableItems {
		place(item)
	}
	s.settleFreeSlots(free, unexplained, explained)
	if len(groups) == 0 && len(fresh) == 0 {
		return needs
	}
	s.NotStartable = append([]Refused{}, kept...)
	if len(fresh) > 0 {
		s.StartableItems = append(slices.Clone(s.StartableItems), fresh...)
		s.Startable = len(s.StartableItems)
	}
	if s.NotStartableGroups != nil {
		listed := []WaitGroup{}
		for _, group := range s.NotStartableGroups {
			if group.Kind != backlog.HeldByStall {
				listed = append(listed, group)
			} else if len(stalled) > 0 {
				listed = append(listed, group.recounted(stalled))
			}
		}
		for _, key := range order {
			listed = append(listed, groups[key].recounted(groups[key].Items))
		}
		slices.SortStableFunc(listed, func(a, b WaitGroup) int { return waitGroupRank[a.Kind] - waitGroupRank[b.Kind] })
		s.NotStartableGroups = listed
		s.NotStartableForOperator = ForOperator(listed)
	}
	if len(stalled) > 0 {
		return needs
	}
	return slices.DeleteFunc(needs, func(entry Attention) bool {
		return entry.Kind == AttentionStall && entry.Stall != nil && entry.Stall.Reason == ReasonSessionIdle
	})
}

// settleFreeSlots keeps the empty-slot problem only where it is one, and says
// the free slots with what the ready items wait for where it is not. What epic
// mode says of them (settleEmptySlotsForEpics) stands in place of either.
func (s *Standing) settleFreeSlots(free, unexplained int, explained []WorkItemRef) {
	if unexplained > 0 || len(explained) == 0 {
		return
	}
	if s.EmptySlots != nil {
		if s.EmptySlots.Cause == ownership.EmptySlotStillCounted {
			return
		}
		s.EmptySlots = nil
	}
	if s.EmptySlotsForEpics == nil {
		s.FreeSlots = freeSlotsOver(free, explained)
	}
}

// group is the items that share the reason, as one group of the not-startable
// line, said by its kind where the kind is known and in the scheduler's own
// words where it is not.
func (n NotStarted) group() WaitGroup {
	group := WaitGroup{Kind: n.Kind, Next: n.Next, Ownership: n.Owner, Mover: n.Owner.Owner}
	clause, known := passedOverClauses[n.Class]
	switch {
	case known:
		group.WaitsOn = "are ready and " + clause
	default:
		group.WaitsOn = "are ready, and the scheduler says why they have not started: " + n.Says
	}
	return group
}
