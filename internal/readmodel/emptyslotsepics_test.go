package readmodel

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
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
	standing.settleEmptySlotsForEpics(2, false)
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
	standing.settleEmptySlotsForEpics(2, false)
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
		reading.settleEmptySlotsForEpics(standing.free, false)
		if reading.EmptySlots != account || reading.EmptySlotsForEpics != nil {
			t.Errorf("%s: standing = %+v, %+v; want the scheduler's account kept", name, reading.EmptySlots, reading.EmptySlotsForEpics)
		}
	}
}

// Every epic having ended leaves nothing that may start, which is said as that.
func TestEmptySlotsWithEveryNamedEpicEndedSayThat(t *testing.T) {
	t.Parallel()

	standing := Standing{ObservedAt: moment, EmptySlots: outsideEpicsAccount(), Epics: epicModeWith()}
	standing.settleEmptySlotsForEpics(1, false)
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
	standing.settleEmptySlotsForEpics(2, false)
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
	standing.settleEmptySlotsForEpics(2, false)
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

// The account the read model makes itself beside runs waiting on GitHub's checks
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
	waiting := []RunningRun{{WorkItemID: "yoyodyne-ifd.429.3", Title: "A member", WaitingForCI: true, CIWaited: 20 * time.Minute}}
	read := func(epics *Epics) Standing {
		account, problem := readEmptySlots(sources, emptySlotsReading{free: 2, startable: 359}, waiting, moment)
		if account == nil || problem != "" || account.Cause != ownership.EmptySlotUnreported || account.Ready != 359 {
			t.Fatalf("readEmptySlots() = %+v, %q; want the account over every startable item", account, problem)
		}
		standing := Standing{ObservedAt: moment, EmptySlots: account, Epics: epics}
		standing.settleEmptySlotsForEpics(2, false)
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

// idleOverOutsideWork is the reading the operator met: epic mode on, the
// watch session idle, the one member that is not done waiting on GitHub's
// checks and the other waiting on it, and ready work outside the epic. Where
// ready is given, that member is ready too, which is a real stall.
func idleOverOutsideWork(t *testing.T, ready ...string) Standing {
	t.Helper()
	b := newStateBench(t)
	b.status(stateOne, "in_progress")
	b.inFlight = []runstate.State{{RunID: "run-ci", WorkItemID: stateOne, Status: runstate.StatusRunning, StartedAt: hours(1), UpdatedAt: hours(2),
		CIWait: &runstate.CIWait{Commit: "afee2181", Branch: "yoyodyne/ep-1", PushedAt: hours(2), Required: []string{"test"}}}}
	if len(ready) == 0 {
		b.set(stateTwo, func(item *beads.WorkItem) {
			item.Dependencies = []beads.Dependency{{ID: stateOne, Type: beads.BlocksDependency}}
		})
	}
	b.ready = append([]string{stateOther}, ready...)
	b.sources.Sessions = fakeSessions{transitions: []runstate.WatchTransition{
		{SessionID: "watch-1", State: runstate.WatchWatching, At: moment.Add(-time.Hour)},
		{SessionID: "watch-1", State: runstate.WatchIdle, At: moment.Add(-30 * time.Minute)},
	}}
	return b.standing()
}

// stallSaid is every list of the standing that can name a stall, each as the
// words it would show: the not-startable items, their groups, the
// needs-a-human line, the problems and the Blocked list drawn from it, the
// owner summary, and the whole of what status prints.
func stallSaid(standing Standing) map[string]string {
	said := map[string]string{}
	var line strings.Builder
	for _, refused := range standing.NotStartable {
		fmt.Fprintf(&line, "%s [%s]: %s\n", refused.WorkItemID, refused.Kind, refused.Reason)
	}
	said["not startable"] = line.String()
	line.Reset()
	for _, group := range standing.NotStartableGroups {
		fmt.Fprintf(&line, "[%s] %s\n", group.Kind, group.Says())
	}
	said["not startable groups"] = line.String()
	line.Reset()
	for _, waiting := range standing.NeedsHuman {
		fmt.Fprintf(&line, "[%s] %s\n", waiting.Kind, waiting.What())
	}
	said["needs a human"] = line.String()
	line.Reset()
	for _, problem := range standing.Problems {
		fmt.Fprintf(&line, "[%s %s] %s\n", problem.Kind, problem.Entry.Kind, problem.Entry.What())
	}
	said["problems"] = line.String()
	line.Reset()
	for _, group := range standing.BlockedGroups {
		for _, entry := range group.Entries {
			fmt.Fprintf(&line, "[%s] %s\n", group.Key, entry.Identity)
		}
	}
	said["blocked list"] = line.String()
	summary, _ := json.Marshal(Summarize(SummaryInputs{Standing: &standing, Now: moment}))
	said["summary"] = string(summary)
	said["status"] = standing.Render()
	return said
}

// In epic mode with nothing in the named epics ready, an idle watch session is
// choosing nothing because there is nothing it may start. No list calls that a
// stall: the ready work outside the epic is said as held by epic mode, in the
// words the running section uses, and the stall's entry is on no list.
func TestNoListCallsAnIdleSessionAStallWhileNothingInTheNamedEpicsIsReady(t *testing.T) {
	t.Parallel()

	standing := idleOverOutsideWork(t)
	if standing.Epics == nil || len(standing.Epics.Open) != 1 || standing.Epics.Open[0].Ready != 0 {
		t.Fatalf("Epics = %+v, want one open epic with nothing ready", standing.Epics)
	}
	if standing.EmptySlotsForEpics == nil {
		t.Fatalf("EmptySlotsForEpics is nil, want the running section to say nothing in the epics is ready")
	}
	for list, said := range stallSaid(standing) {
		for _, unwanted := range []string{"nothing is choosing work", "is a stall rather than a rest", "has found nothing it can start", "[stalled]", "[stall]", "work not starting"} {
			if strings.Contains(said, unwanted) {
				t.Errorf("%s says %q, want no stall named:\n%s", list, unwanted, said)
			}
		}
	}
	held := 0
	for _, refused := range standing.NotStartable {
		if refused.Kind != backlog.HeldOutsideEpics {
			continue
		}
		held++
		if refused.WorkItemID != stateOther || !strings.Contains(refused.Reason, nothingInEpicsReady) {
			t.Errorf("NotStartable has %+v, want only the item outside the epic, held by epic mode", refused)
		}
	}
	if held != 1 {
		t.Fatalf("NotStartable = %+v, want the item outside the epic held by epic mode", standing.NotStartable)
	}
	var outside *WaitGroup
	for i, group := range standing.NotStartableGroups {
		if group.Kind == backlog.HeldOutsideEpics {
			outside = &standing.NotStartableGroups[i]
		}
	}
	if outside == nil || outside.Count != 1 || outside.Mover != MoverNobody || outside.Ownership.Owner != MoverNobody {
		t.Fatalf("NotStartableGroups = %+v, want one group of the item outside the epic, nobody's", standing.NotStartableGroups)
	}
	if want := "1 is ready and held by epic mode: " + nothingInEpicsReady; !strings.HasPrefix(outside.Says(), want) {
		t.Fatalf("Says() = %q, want it to open %q", outside.Says(), want)
	}
	for _, want := range []string{
		"2 developer slots are free because " + nothingInEpicsReady + ". This is not a problem",
		"1 is ready and held by epic mode: " + nothingInEpicsReady,
	} {
		if !strings.Contains(standing.Render(), want) {
			t.Fatalf("Render() does not say %q:\n%s", want, standing.Render())
		}
	}
}

// A member ready beside the idle session is a real stall, and every list that
// can name one still names it, counting the ready member alone: the ready work
// outside the epic is said as held by epic mode, whatever stops the choosing.
func TestAnIdleSessionBesideAReadyMemberIsStillAStallOnEveryList(t *testing.T) {
	t.Parallel()

	standing := idleOverOutsideWork(t, stateTwo)
	if standing.Epics == nil || len(standing.Epics.Open) != 1 || standing.Epics.Open[0].Ready != 1 {
		t.Fatalf("Epics = %+v, want one open epic with a member ready", standing.Epics)
	}
	said := stallSaid(standing)
	for list, want := range map[string]string{
		"not startable":        "[stalled]: the watch session watch-1 has found nothing it can start",
		"not startable groups": "[stalled] 1 is ready and nothing is choosing work: the watch session watch-1 has found nothing it can start",
		"needs a human":        "[stall] ",
		"problems":             "[stalled stall] ",
		"status":               "is a stall rather than a rest",
	} {
		if !strings.Contains(said[list], want) {
			t.Errorf("%s does not say %q:\n%s", list, want, said[list])
		}
	}
	for _, refused := range standing.NotStartable {
		switch refused.WorkItemID {
		case stateOther:
			if refused.Kind != backlog.HeldOutsideEpics || !strings.Contains(refused.Reason, outsideNamedEpics) {
				t.Errorf("%s is %+v, want it held by epic mode beside the ready member", stateOther, refused)
			}
		case stateTwo:
			if refused.Kind != backlog.HeldByStall {
				t.Errorf("%s is %+v, want the ready member on the stall's line", stateTwo, refused)
			}
		}
	}
}
