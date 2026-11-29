package readmodel

// Developer slots standing empty in epic mode because no member of the epics
// the operator named can start.
//
// While epic mode is on, ready work outside the named epics is not work a slot
// could take: the one decision on what may start (internal/maystart) refuses
// it. A slot left empty over only that work is the factory doing what the
// operator asked, so it is not said as a problem; it is said as what it is,
// with what the members wait on, which is what would fill the slot. A member
// that is ready while a slot stands empty is still the problem it always was.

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
	// Waits is what the open epics wait on, one entry for each thing waited
	// for, in the epics' order. It is empty where every epic has ended.
	Waits []EpicSlotWait `json:"waits,omitempty"`
}

// EpicSlotWait is one thing an open epic waits on.
type EpicSlotWait struct {
	Epic string `json:"epic"`
	EpicWait
}

// Says is the line in plain words.
func (e EmptySlotsForEpics) Says() string {
	slots := slotsFree(e.FreeSlots) + " stands empty"
	if e.FreeSlots > 1 {
		slots = slotsFree(e.FreeSlots) + " stand empty"
	}
	if len(e.Waits) == 0 {
		return slots + " because every epic you named has ended, and while epic mode is on nothing outside them starts"
	}
	return slots + " because no member of the epics you named can start yet, and while epic mode is on nothing outside them starts. This is not a stall; the members wait on:"
}

// settleEmptySlotsForEpics decides, in epic mode, whether the slots free in this
// reading stand empty only because no member of the named epics can start. Where
// they do, the scheduler's account of them is dropped, because the ready work it
// counted is work the named epics keep out, and the reason is said instead. It
// decides nothing where the epics or their members could not be read, where no
// slot is free, or where some member is ready: a member ready beside an empty
// slot is the problem the scheduler's account describes.
func (s *Standing) settleEmptySlotsForEpics(free int) {
	epics := s.Epics
	if epics == nil || epics.Mode != epicscope.ModeEpic || epics.ItemsProblem != "" || free < 1 {
		return
	}
	settled := &EmptySlotsForEpics{FreeSlots: free}
	for _, open := range epics.Open {
		if open.Ready > 0 {
			return
		}
		for _, wait := range open.Waits {
			settled.Waits = append(settled.Waits, EpicSlotWait{Epic: open.WorkItemID, EpicWait: wait})
		}
		if len(open.Waits) > 0 {
			continue
		}
		if open.Running == 0 {
			// An open epic with nothing ready, running or waited on is one this
			// reading cannot explain, so the scheduler's account stands.
			return
		}
		settled.Waits = append(settled.Waits, EpicSlotWait{Epic: open.WorkItemID, EpicWait: EpicWait{Owner: MoverNobody,
			Says: runningMembers(open.Running)}})
	}
	s.EmptySlots = nil
	s.EmptySlotsForEpics = settled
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
		said := wait.Says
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
