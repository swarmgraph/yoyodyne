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

import (
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/epicscope"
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
		return slots + " because nothing in the epics you named is ready to start, and while epic mode is on nothing outside them starts. This is a problem: " +
			stepsNotTakenSays(e.NotTaken) + "; the members wait on:"
	}
	return slots + " because nothing in the epics you named is ready to start, and while epic mode is on nothing outside them starts. This is not a problem; the members wait on:"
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
	if epics == nil || epics.Mode != epicscope.ModeEpic || epics.ItemsProblem != "" || free < 1 {
		return
	}
	ready := 0
	for _, open := range epics.Open {
		ready += open.Ready
	}
	if ready > 0 {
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
