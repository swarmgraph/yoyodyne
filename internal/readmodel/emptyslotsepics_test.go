package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// outsideEpicsAccount is the scheduler's account of two empty slots over ready
// work the named epics keep out, as a build from before the account left that
// work out still writes it.
func outsideEpicsAccount() *EmptySlots {
	since := moment.Add(-40 * time.Minute)
	return &EmptySlots{
		EmptySlots: runstate.EmptySlots{Cause: ownership.EmptySlotRule, Reason: "a rule keeps yoyodyne-other out: outside the epics the operator named",
			Slots: []int{2, 4}, Ready: 337, Since: since, At: since},
		Owner: ownership.Resolve(ownership.KindEmptySlot, ownership.Record{EmptySlot: ownership.EmptySlotRule}),
	}
}

func epicModeWith(open ...OpenEpic) *Epics {
	return &Epics{Mode: epicscope.ModeEpic, Open: open}
}

// Where no member of the named epics is ready, the slots stand empty because
// the members wait on something, which is no problem: the line says so, names
// what they wait on, and the problem line is not said.
func TestEmptySlotsInEpicModeWithNoMemberReadyAreSaidAsWhatTheMembersWaitOn(t *testing.T) {
	t.Parallel()

	standing := Standing{ObservedAt: moment, EmptySlots: outsideEpicsAccount(), Epics: epicModeWith(OpenEpic{
		WorkItemID: "yoyodyne-ifd.429", Running: 1, Waiting: 2,
		EpicStanding: EpicStanding{Waits: []EpicWait{
			{WorkItemID: "yoyodyne-ifd.429.3", Owner: MoverForge, Says: "its pull request waits for GitHub's checks"},
			{Owner: MoverNobody, Says: "the rest wait on yoyodyne-ifd.429.3"},
		}},
	})}
	standing.settleEmptySlotsForEpics(2)
	if standing.EmptySlots != nil {
		t.Fatalf("EmptySlots = %+v, want the account over work outside the epics dropped", standing.EmptySlots)
	}
	if standing.EmptySlotsForEpics == nil || standing.EmptySlotsForEpics.FreeSlots != 2 || len(standing.EmptySlotsForEpics.Waits) != 2 {
		t.Fatalf("EmptySlotsForEpics = %+v, want both free slots and both waits", standing.EmptySlotsForEpics)
	}
	rendered := standing.renderRunning()
	if strings.Contains(rendered, "problem:") || strings.Contains(rendered, "while ready work waits") {
		t.Fatalf("renderRunning() = %q, want no problem said over work outside the named epics", rendered)
	}
	for _, want := range []string{
		"  2 developer slots stand empty because no member of the epics you named can start yet",
		"This is not a stall; the members wait on:\n",
		"    in yoyodyne-ifd.429, waiting on the forge: yoyodyne-ifd.429.3: its pull request waits for GitHub's checks\n",
		"    in yoyodyne-ifd.429, the rest wait on yoyodyne-ifd.429.3\n",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("renderRunning() = %q, want it to contain %q", rendered, want)
		}
	}
}

// A member ready beside an empty slot is a real stall, and the scheduler's
// account of it stands as the problem it is.
func TestAnEmptySlotBesideAReadyMemberIsStillAProblemInEpicMode(t *testing.T) {
	t.Parallel()

	account := outsideEpicsAccount()
	standing := Standing{ObservedAt: moment, EmptySlots: account, Epics: epicModeWith(
		OpenEpic{WorkItemID: "yoyodyne-ifd.428", Waiting: 1, EpicStanding: EpicStanding{Waits: []EpicWait{{Owner: MoverNobody, Says: "waits on another member"}}}},
		OpenEpic{WorkItemID: "yoyodyne-ifd.429", Ready: 1},
	)}
	standing.settleEmptySlotsForEpics(2)
	if standing.EmptySlots != account || standing.EmptySlotsForEpics != nil {
		t.Fatalf("standing = %+v, %+v; want the account kept where a member is ready", standing.EmptySlots, standing.EmptySlotsForEpics)
	}
	if rendered := standing.renderRunning(); !strings.Contains(rendered, "  problem: developer slots 2 and 4 left empty") {
		t.Fatalf("renderRunning() = %q, want the problem said", rendered)
	}
}

// Nothing is decided over what could not be read, with no slot free, or with
// epic mode off: the scheduler's account stands as it was.
func TestTheEpicsDecideNothingAboutEmptySlotsTheyCannotAccountFor(t *testing.T) {
	t.Parallel()

	waiting := OpenEpic{WorkItemID: "yoyodyne-ifd.429", Waiting: 1, EpicStanding: EpicStanding{Waits: []EpicWait{{Owner: MoverNobody, Says: "waits"}}}}
	for name, standing := range map[string]struct {
		epics *Epics
		free  int
	}{
		"no epics":          {nil, 2},
		"epic mode off":     {&Epics{Mode: epicscope.ModeGoal, Open: []OpenEpic{waiting}}, 2},
		"items unread":      {&Epics{Mode: epicscope.ModeEpic, Open: []OpenEpic{waiting}, ItemsProblem: "the tracker could not be listed"}, 2},
		"no slot free":      {epicModeWith(waiting), 0},
		"free slots unread": {epicModeWith(waiting), -1},
		"nothing waited on": {epicModeWith(OpenEpic{WorkItemID: "yoyodyne-ifd.429"}), 2},
	} {
		account := outsideEpicsAccount()
		reading := Standing{ObservedAt: moment, EmptySlots: account, Epics: standing.epics}
		reading.settleEmptySlotsForEpics(standing.free)
		if reading.EmptySlots != account || reading.EmptySlotsForEpics != nil {
			t.Errorf("%s: standing = %+v, %+v; want the scheduler's account kept", name, reading.EmptySlots, reading.EmptySlotsForEpics)
		}
	}
}

// Every epic having ended leaves nothing that may start, which is said as that.
func TestEmptySlotsWithEveryNamedEpicEndedSayThat(t *testing.T) {
	t.Parallel()

	standing := Standing{ObservedAt: moment, EmptySlots: outsideEpicsAccount(), Epics: epicModeWith()}
	standing.settleEmptySlotsForEpics(1)
	if standing.EmptySlots != nil || standing.EmptySlotsForEpics == nil {
		t.Fatalf("standing = %+v, %+v; want the reason said in place of the account", standing.EmptySlots, standing.EmptySlotsForEpics)
	}
	if said := standing.EmptySlotsForEpics.Says(); !strings.HasPrefix(said, "1 developer slot stands empty because every epic you named has ended") {
		t.Fatalf("Says() = %q", said)
	}
}

// An epic whose members still to do are all running waits on nothing else, and
// is said as that.
func TestAnEpicWhoseMembersAreAllRunningAccountsForTheEmptySlots(t *testing.T) {
	t.Parallel()

	standing := Standing{ObservedAt: moment, EmptySlots: outsideEpicsAccount(), Epics: epicModeWith(OpenEpic{WorkItemID: "yoyodyne-ifd.429", Running: 2, Done: 3})}
	standing.settleEmptySlotsForEpics(2)
	if standing.EmptySlots != nil || standing.EmptySlotsForEpics == nil {
		t.Fatalf("standing = %+v, %+v; want the running members said in place of the account", standing.EmptySlots, standing.EmptySlotsForEpics)
	}
	if rendered := standing.renderRunning(); !strings.Contains(rendered, "    in yoyodyne-ifd.429, 2 members are running, and no other member is ready to start beside them\n") {
		t.Fatalf("renderRunning() = %q", rendered)
	}
}
