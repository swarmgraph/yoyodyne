package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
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
	if standing.EmptySlotsForEpics == nil || standing.EmptySlotsForEpics.FreeSlots != 2 || len(standing.EmptySlotsForEpics.Waits) != 3 {
		t.Fatalf("EmptySlotsForEpics = %+v, want both free slots, both waits and the running member", standing.EmptySlotsForEpics)
	}
	rendered := standing.renderRunning()
	if strings.Contains(rendered, "problem:") || strings.Contains(rendered, "while ready work waits") {
		t.Fatalf("renderRunning() = %q, want no problem said over work outside the named epics", rendered)
	}
	for _, want := range []string{
		"  2 developer slots are free because nothing in the epics you named is ready to start",
		"This is not a problem; the members wait on:\n",
		"    in yoyodyne-ifd.429, waiting on the forge: yoyodyne-ifd.429.3: its pull request waits for GitHub's checks\n",
		"    in yoyodyne-ifd.429, the rest wait on yoyodyne-ifd.429.3\n",
		"    in yoyodyne-ifd.429, 1 member is running, and no other member is ready to start beside it\n",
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
	if standing.EmptySlots == nil || standing.EmptySlotsForEpics != nil {
		t.Fatalf("standing = %+v, %+v; want the account kept where a member is ready", standing.EmptySlots, standing.EmptySlotsForEpics)
	}
	// It counts the one ready member, not the work outside the epics.
	if standing.EmptySlots.Ready != 1 || standing.EmptySlots.Cause != account.Cause || account.Ready != 337 {
		t.Fatalf("EmptySlots = %+v, want the scheduler's account counting the 1 ready member, the original untouched", standing.EmptySlots)
	}
	if rendered := standing.renderRunning(); !strings.Contains(rendered, "  problem: developer slots 2 and 4 left empty with 1 ready item waiting") {
		t.Fatalf("renderRunning() = %q, want the problem said over the ready member", rendered)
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
	if said := standing.EmptySlotsForEpics.Says(); !strings.HasPrefix(said, "1 developer slot is free because every epic you named has ended") {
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

// An open epic with nothing ready, running, or named as waited on still has
// nothing a slot could take: the slots are said as free for that reason, and
// no account of them is said as a problem.
func TestAnEpicWithNothingReadyAndNoWaitNamedStillAccountsForTheEmptySlots(t *testing.T) {
	t.Parallel()

	standing := Standing{ObservedAt: moment, EmptySlots: outsideEpicsAccount(), Epics: epicModeWith(OpenEpic{WorkItemID: "yoyodyne-ifd.429", Waiting: 2, Done: 1})}
	standing.settleEmptySlotsForEpics(2)
	if standing.EmptySlots != nil || standing.EmptySlotsForEpics == nil {
		t.Fatalf("standing = %+v, %+v; want the account dropped and the reason said", standing.EmptySlots, standing.EmptySlotsForEpics)
	}
	if standing.EmptySlotsForEpics.Said != standing.EmptySlotsForEpics.Says() {
		t.Fatalf("Said = %q, want what Says() says", standing.EmptySlotsForEpics.Said)
	}
	rendered := standing.renderRunning()
	if strings.Contains(rendered, "problem:") {
		t.Fatalf("renderRunning() = %q, want no problem", rendered)
	}
	if !strings.Contains(rendered, "    in yoyodyne-ifd.429, none of its 2 members still to do is ready to start\n") {
		t.Fatalf("renderRunning() = %q", rendered)
	}
}

// The account the read model makes itself while runs wait on GitHub's checks
// counts every startable item, because it is made before the epics are read.
// In epic mode it is settled like the scheduler's: dropped where no member is
// ready, counted over the ready members where one is, and left alone with epic
// mode off.
func TestTheAccountMadeWhileRunsWaitOnGitHubCountsOnlyWhatTheEpicsLetStart(t *testing.T) {
	t.Parallel()

	moment := time.Date(2026, 12, 3, 15, 38, 0, 0, time.UTC)
	sources := Sources{Sessions: fakeSessions{transitions: []runstate.WatchTransition{
		emptySlotNote("watch-1", moment.Add(-10*time.Minute), runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsFilled}),
	}}}
	waiting := []RunningRun{{WorkItemID: "yoyodyne-ifd.429.3", Title: "A member", WaitingForCI: true}}
	read := func(epics *Epics) Standing {
		account, problem := readEmptySlots(sources, emptySlotsReading{free: 2, startable: 359}, waiting, moment)
		if account == nil || problem != "" || account.Cause != ownership.EmptySlotWaitingOnForge || account.Ready != 359 {
			t.Fatalf("readEmptySlots() = %+v, %q; want the account over every startable item", account, problem)
		}
		standing := Standing{ObservedAt: moment, EmptySlots: account, Epics: epics}
		standing.settleEmptySlotsForEpics(2)
		return standing
	}
	forge := EpicWait{WorkItemID: "yoyodyne-ifd.429.3", Owner: MoverForge, Says: "A member (yoyodyne-ifd.429.3) has a change waiting on GitHub's checks"}

	none := read(epicModeWith(
		OpenEpic{WorkItemID: "yoyodyne-ifd.429", Waiting: 2, EpicStanding: EpicStanding{Waits: []EpicWait{forge}}},
		OpenEpic{WorkItemID: "yoyodyne-ifd.430", Waiting: 1},
	))
	if none.EmptySlots != nil || none.EmptySlotsForEpics == nil || len(none.EmptySlotsForEpics.Waits) != 2 {
		t.Fatalf("no member ready: standing = %+v, %+v; want the slots said as free for the epics", none.EmptySlots, none.EmptySlotsForEpics)
	}
	rendered := none.renderRunning()
	for _, unwanted := range []string{"problem:", "while ready work waits", "359", "to move"} {
		if strings.Contains(rendered, unwanted) {
			t.Fatalf("no member ready: renderRunning() = %q, want nothing said as %q", rendered, unwanted)
		}
	}
	if !strings.Contains(rendered, "2 developer slots are free because nothing in the epics you named is ready to start") {
		t.Fatalf("no member ready: renderRunning() = %q", rendered)
	}

	ready := read(epicModeWith(
		OpenEpic{WorkItemID: "yoyodyne-ifd.429", Ready: 1, Waiting: 1, EpicStanding: EpicStanding{Waits: []EpicWait{forge}}},
	))
	if ready.EmptySlots == nil || ready.EmptySlots.Ready != 1 || ready.EmptySlotsForEpics != nil {
		t.Fatalf("a member ready: standing = %+v, %+v; want the problem kept, counting the 1 ready member", ready.EmptySlots, ready.EmptySlotsForEpics)
	}
	if rendered := ready.renderRunning(); !strings.Contains(rendered, "problem: 2 developer slots left empty with 1 ready item waiting, because of") {
		t.Fatalf("a member ready: renderRunning() = %q", rendered)
	}

	off := read(&Epics{Mode: epicscope.ModeGoal, Open: []OpenEpic{{WorkItemID: "yoyodyne-ifd.429", Waiting: 2}}})
	if off.EmptySlots == nil || off.EmptySlots.Ready != 359 || off.EmptySlotsForEpics != nil {
		t.Fatalf("epic mode off: standing = %+v, %+v; want the account as it was made", off.EmptySlots, off.EmptySlotsForEpics)
	}
}

// The whole reading, as the operator met it: epic mode on, the one member
// that is not done waits on GitHub's checks, the other waits on it, and ready
// work outside the epic is all the tracker offers. Status says the slots are
// free because nothing in the epic is ready, names the member waiting on
// GitHub, and says no problem.
func TestStatusInEpicModeWithAMemberWaitingOnGitHubSaysNoProblem(t *testing.T) {
	t.Parallel()

	b := newStateBench(t)
	b.status(stateOne, "in_progress")
	b.inFlight = []runstate.State{{RunID: "run-ci", WorkItemID: stateOne, Status: runstate.StatusRunning, StartedAt: hours(1), UpdatedAt: hours(2),
		CIWait: &runstate.CIWait{Commit: "afee2181", Branch: "yoyodyne/ep-1", PushedAt: hours(2), Required: []string{"test"}}}}
	b.set(stateTwo, func(item *beads.WorkItem) {
		item.Dependencies = []beads.Dependency{{ID: stateOne, Type: beads.BlocksDependency}}
	})
	b.ready = []string{stateOther}
	b.sources.Sessions = fakeSessions{transitions: []runstate.WatchTransition{
		{SessionID: "watch-1", State: runstate.WatchWatching, At: moment.Add(-time.Hour)},
		emptySlotNote("watch-1", moment.Add(-30*time.Minute), runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsFilled}),
	}}

	standing := b.standing()
	if standing.Epics == nil || standing.Epics.Mode != epicscope.ModeEpic || len(standing.Epics.Open) != 1 || standing.Epics.Open[0].Ready != 0 {
		t.Fatalf("Epics = %+v, want one open epic with nothing ready", standing.Epics)
	}
	if standing.EmptySlots != nil {
		t.Fatalf("EmptySlots = %+v, want no account of empty slots over work outside the epic", standing.EmptySlots)
	}
	if standing.EmptySlotsForEpics == nil || standing.EmptySlotsForEpics.FreeSlots != 2 {
		t.Fatalf("EmptySlotsForEpics = %+v, want both free slots said as free for the epic", standing.EmptySlotsForEpics)
	}
	rendered := standing.Render()
	for _, unwanted := range []string{"problem: ", "empty while ready work waits", "decide what to change"} {
		if strings.Contains(rendered, unwanted) {
			t.Fatalf("Render() says %q:\n%s", unwanted, rendered)
		}
	}
	for _, want := range []string{
		"2 developer slots are free because nothing in the epics you named is ready to start",
		"waiting on the forge: ",
		"has its change waiting on the forge's checks (test) on commit afee2181",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("Render() does not say %q:\n%s", want, rendered)
		}
	}
}
