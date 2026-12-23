package readmodel

// Developer slots standing empty in epic mode because no member of the epics
// the operator named can start.
//
// While epic mode is on, ready work outside the named epics is not work a slot
// could take: the one decision on what may start (internal/maystart) refuses
// it. A slot left empty over only that work is the factory doing what the
// operator asked, so it is not said as a problem; it is said as what it is,
// with what the members wait on, which is what would fill the slot. A member
// that is ready while a slot stands empty is still the problem it always was,
// counted over the ready members alone. And a member waiting on a step whose
// role's passes ran out on it waits on nobody who will move it, so where any
// does, the line says the slots stand free over a problem, and names it
// (epicstepnottaken.go).
//
// Both accounts of an empty slot are settled here, after the epics are read:
// the scheduler's own, and the one the read model makes where the scheduler
// has reported no slot empty (ownSlotsAccount), which counts every startable
// item because it is made before the epics are read.
//
// The same judgment settles every other list that can call the quiet a stall
// (settleStallForEpics): a watch session idle over ready work is choosing
// nothing because nothing it may start is ready, so the not-startable items,
// their groups, and the attention line say that rather than a stall. A member
// that is ready and refused by a limit the operator set, its epic's budget or
// his pause on all harness activity, is not one a slot could take either, and
// is said with that limit. Which members a free slot could take is asked of
// one place (Epics.starts), so the running section and those lists cannot
// disagree about it.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// EmptySlotsForEpics is free developer slots no member of the named epics can
// be started into, with what each open epic waits on.
type EmptySlotsForEpics struct {
	// FreeSlots is how many developer slots this reading found free.
	FreeSlots int `json:"free_slots"`
	// Said is Says, carried for a surface that does not render it itself.
	Said string `json:"says"`
	// Waits is what the open epics wait on, one entry for each thing waited
	// for, in the epics' order. It is empty where every epic has ended.
	Waits []EpicSlotWait `json:"waits,omitempty"`
	// NotTaken is how many of the waits are steps no pass will be started for
	// again, which makes the free slots a problem rather than expected.
	NotTaken int `json:"not_taken,omitempty"`
	// Held is how many members are ready and refused by a limit the operator
	// set, each named among the waits with the limit.
	Held int `json:"held,omitempty"`
	// ParkedStall is the factory stalled because the epics' work is held only
	// by parked items, and PersonsStep why parked work that also waits on a
	// step only a person can take is not that stall (epicparked.go).
	ParkedStall *EpicParkedStall `json:"parked_stall,omitempty"`
	PersonsStep string           `json:"persons_step,omitempty"`
}

// EpicSlotWait is one thing an open epic waits on.
type EpicSlotWait struct {
	Epic string `json:"epic"`
	EpicWait
}

// Says is the line in plain words. A stall on parked work is said in place of
// saying the free slots are no problem, and parked work also held by a step
// only a person can take is said as that person's step.
func (e EmptySlotsForEpics) Says() string {
	slots := slotsFree(e.FreeSlots) + " is free"
	if e.FreeSlots > 1 {
		slots = slotsFree(e.FreeSlots) + " are free"
	}
	if len(e.Waits) == 0 {
		return slots + " because every epic you named has ended, and while epic mode is on nothing outside them starts"
	}
	because, rest := nothingInEpicsReady, "This is not a problem"
	if e.Held > 0 {
		because, rest = heldInEpics, "This is not a stall"
	}
	if e.PersonsStep != "" {
		rest += ": of the parked work, " + e.PersonsStep
	}
	switch {
	case e.ParkedStall != nil:
		return slots + " because " + because + ". " + e.ParkedStall.Says() + "; the members wait on:"
	case e.NotTaken > 0:
		return slots + " because " + because + ". This is a problem: " +
			stepsNotTakenSays(e.NotTaken) + "; the members wait on:"
	}
	return slots + " because " + because + ". " + rest + "; the members wait on:"
}

// nothingInEpicsReady is why nothing starts while epic mode is on and no member
// of the named epics is ready, in the words every list that says it uses.
const nothingInEpicsReady = "nothing in the epics you named is ready to start, and while epic mode is on nothing outside them starts"

// parkedInEpics is why nothing starts while epic mode is on and the named epics'
// work is held only by parked items.
const parkedInEpics = "the work in the epics you named is held only by parked items, and while epic mode is on nothing outside them starts"

// heldInEpics is why nothing starts while epic mode is on and every member of
// the named epics that is ready is refused by a limit the operator set.
const heldInEpics = "every member of the epics you named that is ready is held by a limit you set, and while epic mode is on nothing outside them starts"

// epicStarts is what, in epic mode, the named epics let a free slot take.
type epicStarts struct {
	// startable is how many members are ready and refused by nothing the
	// operator set.
	startable int
	// held is each ready member a limit the operator set refuses, as the wait
	// the running section names it with, in the epics' order.
	held []EpicSlotWait
	// budget is each member of held its epic's budget refuses, with the epic.
	budget map[string]budgetHeld
	// heldCount is how many members held holds, one of its waits counting
	// several where they are counted and not named.
	heldCount int
}

// budgetHeld is a ready member its epic's budget refuses.
type budgetHeld struct {
	epic string
	why  string
}

// starts is the one judgment of which ready members of the named epics a free
// slot could take. A member its epic's budget refuses is held by that budget,
// and, while the operator's pause on all harness activity stands, every other
// ready member is held by the pause; both are limits he set, so a slot left
// free over them is not a stall. Every open epic having ended, or none having
// a member ready, is nothing startable too. It answers nothing (false) where
// epic mode is off or the epics or their members could not be read, so a list
// that asks it keeps what it would have said without the epics.
func (e *Epics) starts(paused bool) (epicStarts, bool) {
	if !e.readWhole() {
		return epicStarts{}, false
	}
	starts := epicStarts{budget: map[string]budgetHeld{}}
	for _, open := range e.Open {
		byBudget := map[string]bool{}
		if hold := open.HeldByBudget; hold != nil {
			for _, id := range hold.Members {
				byBudget[id] = true
			}
		}
		held := 0
		for _, id := range open.readyMembers {
			switch {
			case byBudget[id]:
				starts.budget[id] = budgetHeld{epic: open.WorkItemID, why: open.HeldByBudget.Why}
				starts.held = append(starts.held, EpicSlotWait{Epic: open.WorkItemID, EpicWait: EpicWait{WorkItemID: id, Owner: MoverNobody,
					Says: budgetHeldSays(open.WorkItemID, open.HeldByBudget.Why)}})
			case paused:
				starts.held = append(starts.held, EpicSlotWait{Epic: open.WorkItemID, EpicWait: EpicWait{WorkItemID: id, Owner: MoverNobody,
					Says: pauseHeldSays}})
			default:
				continue
			}
			held++
		}
		// A count with no members named, as a test or an older reading gives
		// it, is counted as startable unless the pause holds every start.
		if unnamed := open.Ready - len(open.readyMembers); unnamed > 0 && paused {
			starts.held = append(starts.held, EpicSlotWait{Epic: open.WorkItemID, EpicWait: EpicWait{Owner: MoverNobody,
				Says: membersReady(unnamed) + ", and " + pauseHeld}})
			held += unnamed
		}
		starts.heldCount += held
		starts.startable += max(open.Ready-held, 0)
	}
	return starts, true
}

// pauseHeld is the operator's pause on all harness activity, holding a ready
// member, and pauseHeldSays one member it holds.
const (
	pauseHeld     = "all harness activity is held by you; `yoyo resume` lifts it"
	pauseHeldSays = "is ready, and " + pauseHeld
)

// membersReady is how many members are ready, as the start of a sentence.
func membersReady(ready int) string {
	if ready == 1 {
		return "1 member is ready"
	}
	return fmt.Sprintf("%d members are ready", ready)
}

// budgetHeldSays is a ready member its epic's budget refuses.
func budgetHeldSays(epic, why string) string {
	return "is ready, and the budget you set on its epic refuses its start" + budgetRefusal(epic, why)
}

// budgetRefusal is why an epic's budget refuses a start, where that is known,
// and the command that raises it.
func budgetRefusal(epic, why string) string {
	said := ""
	if why != "" {
		said = ": " + why
	}
	return said + fmt.Sprintf("; `yoyo epic budget %s <dollars>` raises it", epic)
}

// readWhole is epic mode on with the epics and their members read whole.
func (e *Epics) readWhole() bool {
	return e != nil && e.Mode == epicscope.ModeEpic && e.ItemsProblem == ""
}

// settleEmptySlotsForEpics decides, in epic mode, what the slots free in this
// reading are said as. Where no member of the open epics is ready, or every one
// that is ready is held by a limit the operator set (Epics.starts), they are
// free only because nothing the epics let start may start: either account of an
// empty slot is dropped, because the ready work it counted is work the named
// epics or his limit keep out, and the reason is said instead, naming each held
// member with its limit, as no problem unless a member waits on a step no pass
// will be started for again. Where some member may start, the account stands as
// the problem it is, but counts no more ready items than may start. It decides
// nothing where the epics or their members could not be read, or where no slot
// is free. paused is the operator's pause on all harness activity standing.
func (s *Standing) settleEmptySlotsForEpics(free int, paused bool) {
	epics := s.Epics
	starts, read := epics.starts(paused)
	if !read || free < 1 {
		return
	}
	if starts.startable > 0 {
		s.EmptySlots = s.EmptySlots.countingOnly(starts.startable)
		return
	}
	settled := &EmptySlotsForEpics{FreeSlots: free, Held: starts.heldCount}
	for _, open := range epics.Open {
		// Every member still to do is named: what each waits on, and the members
		// running beside them. An epic whose state names neither is still one with
		// nothing ready, which the counts say whatever else could be worked out
		// about it.
		for _, wait := range open.Waits {
			settled.Waits = append(settled.Waits, EpicSlotWait{Epic: open.WorkItemID, EpicWait: wait})
			if wait.NotTaken != nil {
				settled.NotTaken++
			}
		}
		held := 0
		for _, wait := range starts.held {
			if wait.Epic != open.WorkItemID {
				continue
			}
			held++
			// A member the epic's own line already names, as it names one the
			// operator's pause stops, is said once.
			if wait.WorkItemID == "" || !slices.ContainsFunc(open.Waits, func(named EpicWait) bool { return named.WorkItemID == wait.WorkItemID }) {
				settled.Waits = append(settled.Waits, wait)
			}
		}
		switch {
		case open.Running > 0:
			settled.Waits = append(settled.Waits, EpicSlotWait{Epic: open.WorkItemID, EpicWait: EpicWait{Owner: MoverNobody, Says: runningMembers(open.Running)}})
		case len(open.Waits) == 0 && held == 0:
			settled.Waits = append(settled.Waits, EpicSlotWait{Epic: open.WorkItemID, EpicWait: EpicWait{Owner: MoverNobody, Says: noMemberReady(open.Waiting)}})
		}
	}
	settled.Said = settled.Says()
	s.EmptySlots = nil
	s.EmptySlotsForEpics = settled
}

// countingOnly is the account counting at most ready items waiting, which is
// what the open epics hold ready in epic mode: the account the read model makes
// while runs wait on GitHub's checks counts every startable item, and an older
// scheduler's account counts work outside the epics too. An account that
// could not read the queue, or already counts no more, is returned as it is.
func (e *EmptySlots) countingOnly(ready int) *EmptySlots {
	if e == nil || e.ReadyUnread || e.Ready <= ready {
		return e
	}
	counted := *e
	counted.Ready = ready
	return &counted
}

// noMemberReady is an open epic with nothing ready, running, or waited on that
// this reading could name.
func noMemberReady(waiting int) string {
	switch waiting {
	case 0:
		return "no member is ready to start"
	case 1:
		return "its 1 member still to do is not ready to start"
	}
	return fmt.Sprintf("none of its %d members still to do is ready to start", waiting)
}

// renderEmptySlotsForEpics is the line under the running line, and each wait
// under it.
func (s Standing) renderEmptySlotsForEpics() string {
	if s.EmptySlotsForEpics == nil {
		return ""
	}
	var rendered strings.Builder
	fmt.Fprintf(&rendered, "  %s\n", s.EmptySlotsForEpics.Says())
	for _, wait := range s.EmptySlotsForEpics.Waits {
		said := notTakenLine(wait.Says, wait.NotTaken)
		if wait.WorkItemID != "" {
			said = s.named(wait.WorkItemID, "") + ": " + said
		}
		if wait.Owner != MoverNobody {
			head := wait.Owner.WaitingOn()
			said = strings.ToLower(head[:1]) + head[1:] + ": " + said
		}
		fmt.Fprintf(&rendered, "    in %s, %s\n", s.named(wait.Epic, ""), said)
	}
	return rendered.String()
}

// runningMembers is an epic whose members still to do are all running.
func runningMembers(running int) string {
	if running == 1 {
		return "1 member is running, and no other member is ready to start beside it"
	}
	return fmt.Sprintf("%d members are running, and no other member is ready to start beside them", running)
}

// settleStallForEpics decides, in epic mode, what the lists of stuck and
// unstartable work say of ready work the choosing of work has stopped over.
//
// The not-startable items are read before the epics are, so the stall is
// first said against every pullable item, the work epic mode keeps out
// included. Ready work outside every open epic never starts while epic mode is
// on, whatever stopped the choosing, so it is never counted on the stall's
// line: it is said as held by epic mode, as one group of nobody's. That needs
// only the record of named epics and who it holds (Epics.keepsOut), not the
// counts of the members, so a part of the reading that could not be read, such
// as one run's record, does not put it back on the stall's line.
//
// What is left on that line is the members ready beside it. Where the session
// is idle and nothing the named epics let start may start (Epics.starts, the
// judgment the running section's line is made by), the session is idle because
// there is nothing it may start, which is epic mode or a limit the operator set
// doing what he asked rather than a stall: each member is said as held by its
// epic's budget where that refuses it, and otherwise as held by epic mode, and
// the stall's entry leaves the attention line, and so the Blocked list and the
// problems drawn from it. An idle session with no member left on its line has
// stopped nothing either, and its entry leaves the line the same way. A member
// that may start beside the idle session is still the stall it always was, and
// every other reason the choosing stopped keeps its own entry: each names its
// own cause, the operator's pause among them.
// It returns the attention line with the stall's entry taken off where it is.
func (s *Standing) settleStallForEpics(stall Stall, needs []Attention) []Attention {
	if !stall.Stopped() || !s.Epics.on() {
		return needs
	}
	starts, read := s.Epics.starts(false)
	// Nothing the named epics let start may start, beside an idle session.
	resting := stall.Reason == ReasonSessionIdle && read && starts.startable == 0
	because := outsideNamedEpics
	stalled := false
	if resting {
		because = nothingInEpicsReady
		if len(starts.held) > 0 {
			because = heldInEpics
		}
		if stalled = s.Epics.ParkedStall != nil; stalled {
			because = parkedInEpics
		}
	}
	var outside, budget, members []WorkItemRef
	for i := range s.NotStartable {
		refused := &s.NotStartable[i]
		if refused.Kind != backlog.HeldByStall {
			continue
		}
		ref := WorkItemRef{WorkItemID: refused.WorkItemID, Title: refused.Title}
		if !s.Epics.keepsOut(refused.WorkItemID) {
			if !resting {
				members = append(members, ref)
				continue
			}
			if held, byBudget := starts.budget[refused.WorkItemID]; byBudget {
				refused.Kind = backlog.HeldByEpicBudget
				refused.Reason = "held by the budget you set on " + held.epic + ", which refuses its start" + budgetRefusal(held.epic, held.why)
				budget = append(budget, ref)
				continue
			}
		}
		refused.Kind = backlog.HeldOutsideEpics
		refused.Reason = "held by epic mode: " + because + "; it starts once it is added to an open epic, or epic mode is turned off"
		outside = append(outside, ref)
	}
	if len(outside) == 0 && len(budget) == 0 {
		return needs
	}
	if s.NotStartableGroups != nil {
		var groups []WaitGroup
		for _, group := range s.NotStartableGroups {
			if group.Kind != backlog.HeldByStall {
				groups = append(groups, group)
				continue
			}
			if len(members) > 0 {
				groups = append(groups, group.recounted(members))
			}
		}
		if len(budget) > 0 {
			groups = append(groups, epicBudgetGroup(budget))
		}
		if len(outside) > 0 {
			groups = append(groups, outsideEpicsGroup(outside, because, stalled))
		}
		s.NotStartableGroups = groups
		s.NotStartableForOperator = ForOperator(groups)
	}
	if len(members) > 0 {
		return needs
	}
	return slices.DeleteFunc(needs, func(entry Attention) bool {
		return entry.Kind == AttentionStall && entry.Stall != nil && entry.Stall.Reason == ReasonSessionIdle
	})
}

// outsideNamedEpics is why ready work outside the named epics does not start
// while epic mode is on, said where something else also stops the choosing or
// a member is ready beside it.
const outsideNamedEpics = "nothing outside the epics you named starts while epic mode is on"

// on is epic mode on with the record of named epics read, which is all that
// saying whether an item is outside them needs.
func (e *Epics) on() bool {
	return e != nil && e.Mode == epicscope.ModeEpic && e.read
}

// keepsOut is an item outside every open epic the operator named, as the record
// and what is kept of the epics' progress hold them (epicprogress.View.Holders),
// which the one decision on what may start refuses while epic mode is on. An
// open epic's own item is not work of its own, and is kept out with the rest.
// It answers false where epic mode is off or its record was not read.
func (e *Epics) keepsOut(id string) bool {
	return e.on() && len(e.view.Holders(id)) == 0
}

// recounted is the group holding only the items given, its count and the verb
// of what it waits on agreeing with them.
func (g WaitGroup) recounted(items []WorkItemRef) WaitGroup {
	g.Count, g.Items = len(items), items
	g.WaitsOn = agree(g.Count, g.WaitsOn)
	return g
}

// epicBudgetGroup is the ready members their epics' budgets refuse while
// nothing else in the named epics may start, as one group of the not-startable
// line, listed before the work epic mode keeps out.
func epicBudgetGroup(items []WorkItemRef) WaitGroup {
	group := ownedGroup(WaitGroup{Kind: backlog.HeldByEpicBudget,
		WaitsOn: agree(len(items), "are ready in an epic you named and held by the budget you set on it"),
		Next:    "nothing: this is not a stall; each starts once its epic's budget allows it, and `yoyo epic budget <epic> <dollars>` raises the limit"},
		ownership.KindHeldWork, ownership.Record{HeldByEpicBudget: true})
	group.Count = len(items)
	group.Items = items
	return group
}

// outsideEpicsGroup is the ready items epic mode keeps out while nothing in the
// named epics may start, as one group of the not-startable line, said with
// because, why nothing in them may. It is listed last, after every group
// somebody moves. Where the epics' own work is held only by parked items past
// the idle limit, the stall is said on its own line, and these items are still
// nobody's to move.
func outsideEpicsGroup(items []WorkItemRef, because string, parkedStall bool) WaitGroup {
	next := "nothing: this is not a stall, and each starts once it is added to an open epic, or epic mode is turned off"
	if parkedStall {
		next = "nothing for these items: each starts once it is added to an open epic, or epic mode is turned off; the factory has stalled on the parked items that hold the epics' work, which its own line names"
	}
	group := ownedGroup(WaitGroup{Kind: backlog.HeldOutsideEpics,
		WaitsOn: agree(len(items), "are ready and held by epic mode: "+because),
		Next:    next},
		ownership.KindHeldWork, ownership.Record{OutsideNamedEpics: true})
	group.Count = len(items)
	group.Items = items
	return group
}
