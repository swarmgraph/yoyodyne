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
// the scheduler's own, and the one the read model makes while runs wait on
// GitHub's checks (forgeWaitSlots), which counts every startable item because
// it is made before the epics are read.
//
// The same judgment settles every other list that can call the quiet a stall
// (settleStallForEpics): a watch session idle over ready work is choosing
// nothing because nothing it may start is ready, so the not-startable items,
// their groups, and the attention line say that rather than a stall. Whether
// any member is ready is asked of one place (Epics.nothingReady), so the
// running section and those lists cannot disagree about it.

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
}

// EpicSlotWait is one thing an open epic waits on.
type EpicSlotWait struct {
	Epic string `json:"epic"`
	EpicWait
}

// Says is the line in plain words.
func (e EmptySlotsForEpics) Says() string {
	slots := slotsFree(e.FreeSlots) + " is free"
	if e.FreeSlots > 1 {
		slots = slotsFree(e.FreeSlots) + " are free"
	}
	if len(e.Waits) == 0 {
		return slots + " because every epic you named has ended, and while epic mode is on nothing outside them starts"
	}
	if e.NotTaken > 0 {
		return slots + " because " + nothingInEpicsReady + ". This is a problem: " +
			stepsNotTakenSays(e.NotTaken) + "; the members wait on:"
	}
	return slots + " because " + nothingInEpicsReady + ". This is not a problem; the members wait on:"
}

// nothingInEpicsReady is why nothing starts while epic mode is on and no member
// of the named epics is ready, in the words every list that says it uses.
const nothingInEpicsReady = "nothing in the epics you named is ready to start, and while epic mode is on nothing outside them starts"

// nothingReady is the one judgment of whether, in epic mode, nothing the named
// epics let start is ready: epic mode is on, the epics and their members were
// read whole, and no open epic has a member ready. Every open epic having ended
// is nothing ready too. It is false wherever any of that could not be read, so
// a list that asks it keeps what it would have said without the epics.
func (e *Epics) nothingReady() bool {
	if !e.readWhole() {
		return false
	}
	for _, open := range e.Open {
		if open.Ready > 0 {
			return false
		}
	}
	return true
}

// readWhole is epic mode on with the epics and their members read whole.
func (e *Epics) readWhole() bool {
	return e != nil && e.Mode == epicscope.ModeEpic && e.ItemsProblem == ""
}

// settleEmptySlotsForEpics decides, in epic mode, what the slots free in this
// reading are said as. Where no member of the open epics is ready, they are free
// only because nothing the epics let start is ready: either account of an empty
// slot is dropped, because the ready work it counted is work the named epics
// keep out, and the reason is said instead, as no problem unless a member waits
// on a step no pass will be started for again. Where some member is ready, the account stands as the problem it is, but
// counts no more ready items than the open epics hold ready. It decides nothing
// where the epics or their members could not be read, or where no slot is free.
func (s *Standing) settleEmptySlotsForEpics(free int) {
	epics := s.Epics
	if !epics.readWhole() || free < 1 {
		return
	}
	if !epics.nothingReady() {
		ready := 0
		for _, open := range epics.Open {
			ready += open.Ready
		}
		s.EmptySlots = s.EmptySlots.countingOnly(ready)
		return
	}
	settled := &EmptySlotsForEpics{FreeSlots: free}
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
		switch {
		case open.Running > 0:
			settled.Waits = append(settled.Waits, EpicSlotWait{Epic: open.WorkItemID, EpicWait: EpicWait{Owner: MoverNobody, Says: runningMembers(open.Running)}})
		case len(open.Waits) == 0:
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
// unstartable work say of a watch session idle over ready work. Where nothing
// the named epics let start is ready (Epics.nothingReady, the judgment the
// running section's line is made by), the session is idle because there is
// nothing it may start, which is epic mode doing what the operator asked rather
// than a stall: each item the stall refused is said as held by epic mode, its
// group is said as nobody's, and the stall's entry leaves the attention line,
// and so the Blocked list and the problems drawn from it. A member ready beside
// the idle session is still the stall it always was, and every other reason
// the choosing stopped is left as it is, because each would stop a member too.
// It returns the attention line with the stall's entry taken off where it is.
func (s *Standing) settleStallForEpics(stall Stall, needs []Attention) []Attention {
	if stall.Reason != ReasonSessionIdle || !s.Epics.nothingReady() {
		return needs
	}
	var items []WorkItemRef
	for i := range s.NotStartable {
		refused := &s.NotStartable[i]
		if refused.Kind != backlog.HeldByStall {
			continue
		}
		refused.Kind = backlog.HeldOutsideEpics
		refused.Reason = "held by epic mode: " + nothingInEpicsReady + "; it starts once it is added to an open epic, or epic mode is turned off"
		items = append(items, WorkItemRef{WorkItemID: refused.WorkItemID, Title: refused.Title})
	}
	if s.NotStartableGroups != nil {
		groups := slices.DeleteFunc(slices.Clone(s.NotStartableGroups), func(group WaitGroup) bool {
			return group.Kind == backlog.HeldByStall
		})
		if len(items) > 0 {
			groups = append(groups, outsideEpicsGroup(items))
		}
		s.NotStartableGroups = groups
		s.NotStartableForOperator = ForOperator(groups)
	}
	return slices.DeleteFunc(needs, func(entry Attention) bool {
		return entry.Kind == AttentionStall && entry.Stall != nil && entry.Stall.Reason == ReasonSessionIdle
	})
}

// outsideEpicsGroup is the ready items epic mode keeps out while nothing in the
// named epics is ready, as one group of the not-startable line. It is listed
// last, after every group somebody moves.
func outsideEpicsGroup(items []WorkItemRef) WaitGroup {
	group := ownedGroup(WaitGroup{Kind: backlog.HeldOutsideEpics,
		WaitsOn: agree(len(items), "are ready and held by epic mode: "+nothingInEpicsReady),
		Next:    "nothing: this is not a stall, and each starts once it is added to an open epic, or epic mode is turned off"},
		ownership.KindHeldWork, ownership.Record{OutsideNamedEpics: true})
	group.Count = len(items)
	group.Items = items
	return group
}
