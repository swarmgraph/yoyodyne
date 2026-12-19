package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func emptySlotNote(session string, at time.Time, account runstate.EmptySlots) runstate.WatchTransition {
	account.At = at
	if account.Since.IsZero() && !account.Cleared {
		account.Since = at
	}
	return runstate.WatchTransition{SessionID: session, State: runstate.WatchWatching, At: at, EmptySlots: &account}
}

// The latest account stands until it is cleared or its session stops, and an
// account the reading contradicts — no slot free now, or no startable work
// where the scheduler could not read the queue — is not said.
func TestAnEmptySlotAccountStandsOnlyWhileItDescribesTheMachine(t *testing.T) {
	t.Parallel()

	rule := runstate.EmptySlots{Cause: ownership.EmptySlotRule, Reason: "a rule keeps yoyodyne-a out", Slots: []int{3}, Ready: 1,
		Passed: []runstate.EmptySlotItem{{WorkItemID: "yoyodyne-a", Why: "sequenced behind work in flight: it overlaps run-1"}}}
	sessions := []runstate.WatchTransition{emptySlotNote("watch-1", moment.Add(-time.Hour), rule)}
	read := func(transitions []runstate.WatchTransition, reading emptySlotsReading) *EmptySlots {
		empty, problem := readEmptySlots(Sources{Sessions: fakeSessions{transitions: transitions}}, reading, nil, moment)
		if problem != "" {
			t.Fatalf("readEmptySlots() problem = %q", problem)
		}
		return empty
	}
	empty := read(sessions, emptySlotsReading{free: 1, startable: 1})
	if empty == nil || empty.Owner.Owner != ownership.MoverHarness || empty.SessionID != "watch-1" {
		t.Fatalf("empty = %+v, want the rule standing as the harness's", empty)
	}
	if empty := read(sessions, emptySlotsReading{free: 0, startable: 1}); empty != nil {
		t.Fatalf("empty = %+v, want nothing said once every slot is taken", empty)
	}
	cleared := append(append([]runstate.WatchTransition(nil), sessions...), emptySlotNote("watch-1", moment, runstate.EmptySlots{Cleared: true}))
	if empty := read(cleared, emptySlotsReading{free: 1, startable: 1}); empty != nil {
		t.Fatalf("empty = %+v, want a cleared account to stand for nothing", empty)
	}
	stopped := append(append([]runstate.WatchTransition(nil), sessions...), runstate.WatchTransition{SessionID: "watch-1", State: runstate.WatchStopped, At: moment})
	if empty := read(stopped, emptySlotsReading{free: 1, startable: 1}); empty != nil {
		t.Fatalf("empty = %+v, want a stopped session's account to stand for nothing", empty)
	}
	unread := runstate.EmptySlots{Cause: ownership.EmptySlotHold, Reason: "new work is held", ReadyUnread: true, Slots: []int{2}}
	if empty := read([]runstate.WatchTransition{emptySlotNote("watch-1", moment, unread)}, emptySlotsReading{free: 1, startable: 0}); empty != nil {
		t.Fatalf("empty = %+v, want a hold over no startable work said as nothing here", empty)
	}
}

// A hold is whoever placed it: the operator's own is his under his own-hold
// reason, and the brake's is the development manager's.
func TestAnEmptySlotUnderAHoldIsWhoeverPlacedTheHold(t *testing.T) {
	t.Parallel()

	held := runstate.EmptySlots{Cause: ownership.EmptySlotHold, Reason: "new work is held", ReadyUnread: true, Slots: []int{2}}
	transitions := []runstate.WatchTransition{emptySlotNote("watch-1", moment.Add(-time.Hour), held)}
	operator := runstate.IntakeHold{HeldBy: runstate.IntakeHolderOperator}
	empty, _ := readEmptySlots(Sources{Sessions: fakeSessions{transitions: transitions}}, emptySlotsReading{free: 1, startable: 2, intake: operator, held: true}, nil, moment)
	if empty == nil || !empty.Owner.Owner.IsOperator() || empty.Owner.Reason != ownership.OperatorOwnHold {
		t.Fatalf("empty = %+v, want the operator's own hold his, under his own-hold reason", empty)
	}
	brake := runstate.IntakeHold{HeldBy: runstate.IntakeHolderBrake}
	empty, _ = readEmptySlots(Sources{Sessions: fakeSessions{transitions: transitions}}, emptySlotsReading{free: 1, startable: 2, intake: brake, held: true}, nil, moment)
	if empty == nil || empty.Owner.Owner != ownership.MoverDevelopmentManager {
		t.Fatalf("empty = %+v, want the brake's hold the development manager's", empty)
	}
}

// The running line says the empty slot as a problem, in its head and under it,
// with since when, who moves it, and each ready item passed over and why.
func TestTheRunningLineSaysAnEmptySlotAsAProblem(t *testing.T) {
	t.Parallel()

	since := moment.Add(-98 * time.Minute)
	standing := Standing{ObservedAt: moment, EmptySlots: &EmptySlots{
		EmptySlots: runstate.EmptySlots{Cause: ownership.EmptySlotNothingEligible, Reason: "no ready item could be started", Slots: []int{3}, Ready: 2,
			Passed: []runstate.EmptySlotItem{{WorkItemID: "yoyodyne-h0ou", Why: "the tree does not meet what it asks for"}}, Since: since, At: since},
		Owner: ownership.Resolve(ownership.KindEmptySlot, ownership.Record{EmptySlot: ownership.EmptySlotNothingEligible}),
	}}
	rendered := standing.renderRunning()
	for _, want := range []string{
		"Running: no run yet, and developer slot 3 empty while ready work waits:\n",
		"  problem: developer slot 3 left empty with 2 ready items waiting, because of no eligible item: no ready item could be started. This has stood since " + localMoment(since),
		"and it is the development manager's to move: ",
		"    passed over yoyodyne-h0ou: the tree does not meet what it asks for",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("renderRunning() = %q, want it to contain %q", rendered, want)
		}
	}
}

// A slot still counted as taken says, under the problem, which item it is
// counted for, named as every list the harness builds names an item.
func TestTheRunningLineNamesTheItemASlotIsStillCountedFor(t *testing.T) {
	t.Parallel()

	since := moment.Add(-30 * time.Minute)
	standing := Standing{ObservedAt: moment, EmptySlots: &EmptySlots{
		EmptySlots: runstate.EmptySlots{Cause: ownership.EmptySlotStillCounted, Reason: "the slot is still counted as taken for yoyodyne-done",
			Slots: []int{2}, ReadyUnread: true, CountedFor: []string{"yoyodyne-done"}, Since: since, At: since},
		Owner: ownership.Resolve(ownership.KindEmptySlot, ownership.Record{EmptySlot: ownership.EmptySlotStillCounted}),
	}}
	if rendered := standing.renderRunning(); !strings.Contains(rendered, "    the slot is still counted for yoyodyne-done\n") {
		t.Fatalf("renderRunning() = %q, want the item the slot is counted for named under the problem", rendered)
	}
	if named := standing.EmptySlotsCountedFor(); len(named) != 1 || named[0] != "yoyodyne-done" {
		t.Fatalf("EmptySlotsCountedFor() = %v, want the one item named", named)
	}
}

// A free slot beside ready work, with runs waiting on GitHub's checks the
// scheduler never counted, is said by the reading itself once the scheduler's
// last word — that no slot stands empty — has stood for several polls. It says
// what the scheduler last said and when it last pulled, and names no run that
// only waits on GitHub's checks: such a run holds no slot, so it is not why one
// stands idle.
func TestAFreeSlotBesideRunsWaitingOnGitHubIsNotBlamedOnThem(t *testing.T) {
	moment := time.Date(2026, 11, 18, 15, 0, 0, 0, time.UTC)
	cleared := []runstate.WatchTransition{emptySlotNote("watch-1", moment.Add(-10*time.Minute), runstate.EmptySlots{Cleared: true,
		Ended: runstate.EmptySlotsEveryTaken, Taken: 1, TakenBy: []runstate.EmptySlotHolder{{WorkItemID: "yoyodyne-ifd.309"}}})}
	waiting := []RunningRun{
		{WorkItemID: "yoyodyne-ifd.429.193", Title: "Review threads", WaitingForCI: true, CIWaited: 20 * time.Minute},
		{WorkItemID: "yoyodyne-ifd.78.2", WaitingForCI: true, CIWaited: 25 * time.Minute},
		{WorkItemID: "yoyodyne-x", WaitingOn: "yoyodyne-y"},
	}
	pulled := moment.Add(-40 * time.Second)
	sources := Sources{Sessions: fakeSessions{transitions: cleared}, WatchPulls: fakePulls{session: "watch-1", at: &pulled}}
	reading := emptySlotsReading{free: 2, startable: 3}

	empty, problem := readEmptySlots(sources, reading, waiting, moment)
	if problem != "" || empty == nil {
		t.Fatalf("readEmptySlots() = %v, %q; want an account of the free slots", empty, problem)
	}
	if empty.Cause != ownership.EmptySlotUnreported || empty.Owner.Owner != ownership.MoverDevelopmentManager {
		t.Fatalf("cause = %q, owner %+v; want a free slot the scheduler has not reported, the development manager's", empty.Cause, empty.Owner)
	}
	for _, want := range []string{"2 developer slots", "every developer slot is counted taken, by yoyodyne-ifd.309 (started by this session, with no run on record yet)",
		"its latest pull began at " + localMoment(pulled)} {
		if !strings.Contains(empty.Reason, want) {
			t.Errorf("reason %q does not say %q", empty.Reason, want)
		}
	}
	for _, blamed := range []string{"GitHub", "yoyodyne-ifd.429.193", "yoyodyne-ifd.78.2", "yoyodyne-x"} {
		if strings.Contains(empty.Says(), blamed) {
			t.Errorf("the account %q names %q, which the scheduler never counted", empty.Says(), blamed)
		}
	}

	// Within the polls the scheduler is given, nothing is said.
	if early, _ := readEmptySlots(sources, reading, waiting, moment.Add(-8*time.Minute)); early != nil {
		t.Errorf("a slot the next poll fills was reported: %v", early.Says())
	}
	// No ready work, no free slot, or no run waiting on GitHub and no pull
	// running: nothing is said.
	for name, none := range map[string]*EmptySlots{
		"no ready work": first(readEmptySlots(sources, emptySlotsReading{free: 2, startable: 0}, waiting, moment)),
		"no free slot":  first(readEmptySlots(sources, emptySlotsReading{free: 0, startable: 3}, waiting, moment)),
		"no waiting":    first(readEmptySlots(sources, reading, waiting[2:], moment)),
	} {
		if none != nil {
			t.Errorf("%s: reported %v", name, none.Says())
		}
	}
}

// A run the scheduler itself counted against every slot, and that has since
// gone to wait on GitHub's checks, is named, because the scheduler's records
// show the slot counted for it.
func TestARunTheSchedulerCountedIsNamedOnceItWaitsOnGitHub(t *testing.T) {
	t.Parallel()

	said := time.Date(2026, 12, 18, 23, 30, 20, 0, time.UTC)
	parked := time.Date(2026, 12, 18, 23, 53, 9, 0, time.UTC)
	counted := []runstate.WatchTransition{emptySlotNote("watch-1", said, runstate.EmptySlots{Cleared: true,
		Ended: runstate.EmptySlotsEveryTaken, Taken: 2, TakenBy: []runstate.EmptySlotHolder{
			{WorkItemID: "yoyodyne-8vdp", RunID: "run-11f55a0d"}, {WorkItemID: "yoyodyne-other", RunID: "run-f655bd50"}}})}
	late := parked.Add(forgeWaitStands + time.Second)
	waiting := []RunningRun{{WorkItemID: "yoyodyne-8vdp", WaitingForCI: true, CIWaited: late.Sub(parked)}}
	empty, problem := readEmptySlots(Sources{Sessions: fakeSessions{transitions: counted}}, emptySlotsReading{free: 1, startable: 4}, waiting, late)
	if problem != "" || empty == nil || empty.Cause != ownership.EmptySlotStillCounted {
		t.Fatalf("readEmptySlots() = %+v, %q; want the slot said as still counted for the run", empty, problem)
	}
	if len(empty.CountedFor) != 1 || empty.CountedFor[0] != "yoyodyne-8vdp" {
		t.Fatalf("counted for = %v, want only the counted run now waiting on GitHub", empty.CountedFor)
	}
	for _, want := range []string{"the scheduler last counted every developer slot taken, at " + localMoment(said), "yoyodyne-8vdp has gone to wait on GitHub's checks"} {
		if !strings.Contains(empty.Reason, want) {
			t.Errorf("reason %q does not say %q", empty.Reason, want)
		}
	}
	if strings.Contains(empty.Says(), "left empty") {
		t.Errorf("Says() = %q, want a slot still counted said as held", empty.Says())
	}
}

// An idle slot during a long pull is said as the pull: when it began and how
// long it has run, from the stamp the scheduler writes beside its watch lock as
// each pull begins. A pull no older than the bound, a scheduler that only polls
// rarely, and a stamp from a session that is not the one watching are not said.
func TestAnIdleSlotDuringALongPullNamesThePull(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 20, 7, 10, 0, 0, time.UTC)
	sessions := []runstate.WatchTransition{
		{SessionID: "watch-1", State: runstate.WatchWatching, At: now.Add(-3 * time.Hour)},
		emptySlotNote("watch-1", now.Add(-40*time.Minute), runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsFilled}),
	}
	pulled := now.Add(-8 * time.Minute)
	read := func(pulls WatchPulls, poll time.Duration, reading emptySlotsReading) *EmptySlots {
		empty, problem := readEmptySlots(Sources{Sessions: fakeSessions{transitions: sessions}, WatchPulls: pulls, WorkPoll: poll}, reading, nil, now)
		if problem != "" {
			t.Fatalf("readEmptySlots() problem = %q", problem)
		}
		return empty
	}
	reading := emptySlotsReading{free: 1, startable: 12}
	empty := read(fakePulls{session: "watch-1", at: &pulled}, 0, reading)
	if empty == nil || empty.Cause != ownership.EmptySlotPullRunning || !empty.Since.Equal(pulled) {
		t.Fatalf("empty = %+v, want the long pull named, since it began", empty)
	}
	if want := "the scheduler's pull that began at " + localMoment(pulled) + " has been running for 8 minutes"; !strings.Contains(empty.Reason, want) {
		t.Fatalf("reason %q does not say %q", empty.Reason, want)
	}
	if empty.Owner.Owner != ownership.MoverDevelopmentManager {
		t.Fatalf("owner = %+v, want the development manager's", empty.Owner)
	}

	recent := now.Add(-2 * time.Minute)
	if empty := read(fakePulls{session: "watch-1", at: &recent}, 0, reading); empty != nil {
		t.Fatalf("empty = %+v, want nothing said two minutes into a pull", empty)
	}
	if empty := read(fakePulls{session: "watch-1", at: &pulled}, 10*time.Minute, reading); empty != nil {
		t.Fatalf("empty = %+v, want nothing said for a session waiting out a ten-minute poll", empty)
	}
	if empty := read(fakePulls{session: "watch-gone", at: &pulled}, 0, reading); empty != nil {
		t.Fatalf("empty = %+v, want nothing said for a stamp of a session not watching", empty)
	}
	if empty := read(nil, 0, reading); empty != nil {
		t.Fatalf("empty = %+v, want nothing said with no stamp to read", empty)
	}
}

// A hold on new work, standing while a slot is idle beside ready work, is the
// cause named, whoever placed it, even while runs wait on GitHub's checks.
func TestAnIdleSlotUnderAHoldNamesTheHold(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 23, 0, 50, 0, 0, time.UTC)
	sessions := []runstate.WatchTransition{emptySlotNote("watch-1", now.Add(-30*time.Minute), runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsFilled})}
	waiting := []RunningRun{{WorkItemID: "yoyodyne-gh", WaitingForCI: true, CIWaited: 20 * time.Minute}}
	operator := runstate.IntakeHold{HeldBy: runstate.IntakeHolderOperator}
	empty, problem := readEmptySlots(Sources{Sessions: fakeSessions{transitions: sessions}}, emptySlotsReading{free: 1, startable: 3, intake: operator, held: true}, waiting, now)
	if problem != "" || empty == nil || empty.Cause != ownership.EmptySlotHold {
		t.Fatalf("readEmptySlots() = %+v, %q; want the hold named", empty, problem)
	}
	if !empty.Owner.Owner.IsOperator() || empty.Owner.Reason != ownership.OperatorOwnHold {
		t.Fatalf("owner = %+v, want the operator's own hold his", empty.Owner)
	}
	if !strings.HasPrefix(empty.Reason, "new work is held") || strings.Contains(empty.Says(), "yoyodyne-gh") {
		t.Fatalf("reason %q, want the hold and not the run waiting on GitHub", empty.Reason)
	}
}

// The scheduler's word that every developer slot was taken stands unchanged
// while the runs it counted go on developing, so a free slot beside runs that
// went to wait on GitHub's checks after that word is dated from when the first
// of them began waiting, not from the word. On December 18 the scheduler said
// at 15:30 PST that both slots were taken, by two runs then developing; both
// began waiting on GitHub's checks at about 15:53 PST, and the scheduler filled
// both slots at 15:56 PST. The reading at 15:54 PST said both slots had stood
// empty since 15:30 PST. It says nothing until the slots have stood free for the
// bound, and then dates them from 15:53 PST.
func TestASlotLeftForGitHubsChecksIsDatedFromWhenItsRunBeganWaiting(t *testing.T) {
	t.Parallel()

	said := time.Date(2026, 12, 18, 23, 30, 20, 0, time.UTC)
	parked := time.Date(2026, 12, 18, 23, 53, 9, 0, time.UTC)
	counted := []runstate.WatchTransition{emptySlotNote("watch-1", said, runstate.EmptySlots{Cleared: true,
		Ended: runstate.EmptySlotsEveryTaken, Taken: 2, TakenBy: []runstate.EmptySlotHolder{
			{WorkItemID: "yoyodyne-8vdp", RunID: "run-11f55a0d"}, {WorkItemID: "yoyodyne-ifd.430.79", RunID: "run-f655bd50"}}})}
	sources := Sources{Sessions: fakeSessions{transitions: counted}}
	reading := emptySlotsReading{free: 2, startable: 386}
	waitingAt := func(now time.Time) []RunningRun {
		return []RunningRun{
			{WorkItemID: "yoyodyne-8vdp", WaitingForCI: true, CIWaited: now.Sub(parked)},
			{WorkItemID: "yoyodyne-ifd.430.79", WaitingForCI: true, CIWaited: now.Sub(parked.Add(20 * time.Second))},
		}
	}

	// A minute after both began waiting, twenty-four after the scheduler's word.
	early := time.Date(2026, 12, 18, 23, 54, 27, 0, time.UTC)
	if empty, problem := readEmptySlots(sources, reading, waitingAt(early), early); problem != "" || empty != nil {
		t.Fatalf("readEmptySlots() = %v, %q; want nothing said a minute after the slots were left", empty, problem)
	}

	// Past the bound from when the first began waiting, it is said, from then.
	late := parked.Add(forgeWaitStands + time.Second)
	empty, problem := readEmptySlots(sources, reading, waitingAt(late), late)
	if problem != "" || empty == nil {
		t.Fatalf("readEmptySlots() = %v, %q; want the free slots said once they have stood past the bound", empty, problem)
	}
	if !empty.Since.Equal(parked) {
		t.Fatalf("since = %v, want %v, when the first run began waiting on GitHub's checks", empty.Since, parked)
	}
	if empty.Cause != ownership.EmptySlotStillCounted || len(empty.CountedFor) != 2 {
		t.Fatalf("empty = %+v, want both runs the scheduler counted named", empty)
	}
	for _, want := range []string{"the scheduler last counted every developer slot taken, at " + localMoment(said),
		"yoyodyne-8vdp and yoyodyne-ifd.430.79 have gone to wait on GitHub's checks"} {
		if !strings.Contains(empty.Reason, want) {
			t.Errorf("reason %q does not say %q", empty.Reason, want)
		}
	}

	// A run that was already waiting when the scheduler counted every slot
	// taken left a slot that was filled again by then, and dates nothing.
	before := append(waitingAt(late), RunningRun{WorkItemID: "yoyodyne-old", WaitingForCI: true, CIWaited: late.Sub(said.Add(-time.Hour))})
	if empty := first(readEmptySlots(sources, reading, before, late)); empty == nil || !empty.Since.Equal(parked) {
		t.Fatalf("empty = %+v, want the slots still dated from %v", empty, parked)
	}
}

// An empty slot is a problem only once ready work has waited beside it past
// the stall alarm's bound, counted from the first account of the stretch: a
// slot the next polls fill is not said, and neither is the account an earlier
// session left before a restart, while the session now choosing has not made
// its first pull.
func TestAnEmptySlotIsSaidOnlyOnceReadyWorkHasWaitedPastTheBound(t *testing.T) {
	t.Parallel()

	notKnown := runstate.EmptySlots{Cause: ownership.EmptySlotNotKnown, Reason: "the queue holds ready work and the scheduler passed none of it over, yet started nothing into the slot",
		Slots: []int{2}, Ready: 1}
	read := func(transitions []runstate.WatchTransition) *EmptySlots {
		empty, problem := readEmptySlots(Sources{Sessions: fakeSessions{transitions: transitions}}, emptySlotsReading{free: 1, startable: 1}, nil, moment)
		if problem != "" {
			t.Fatalf("readEmptySlots() problem = %q", problem)
		}
		return empty
	}

	// Work newly ready after an idle spell: the slot has stood empty for three
	// minutes after the session last said none was.
	fresh := []runstate.WatchTransition{
		emptySlotNote("watch-1", moment.Add(-2*time.Hour), runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsNoReadyWork}),
		emptySlotNote("watch-1", moment.Add(-3*time.Minute), notKnown),
	}
	if empty := read(fresh); empty != nil {
		t.Fatalf("empty = %+v, want nothing said for a slot empty three minutes", empty)
	}

	// A restart: the old session stopped, or simply went quiet, and the new one
	// has written nothing yet.
	before := []runstate.WatchTransition{
		{SessionID: "watch-old", State: runstate.WatchWatching, At: moment.Add(-3 * time.Hour)},
		emptySlotNote("watch-old", moment.Add(-time.Hour), notKnown),
		{SessionID: "watch-new", State: runstate.WatchWatching, At: moment.Add(-4 * time.Minute)},
	}
	if empty := read(before); empty != nil {
		t.Fatalf("empty = %+v, want nothing said before the restarted session's first pull", empty)
	}
	// Its first pull starts a stretch of its own, not yet past the bound.
	restarted := append(append([]runstate.WatchTransition(nil), before...), emptySlotNote("watch-new", moment.Add(-3*time.Minute), notKnown))
	if empty := read(restarted); empty != nil {
		t.Fatalf("empty = %+v, want nothing said three minutes into the restarted session's stretch", empty)
	}

	// Ready work that has really waited: the stretch began past the bound, and
	// a change of reason within it does not restart it.
	rule := runstate.EmptySlots{Cause: ownership.EmptySlotRule, Reason: "a rule keeps yoyodyne-a out", Slots: []int{2}, Ready: 1}
	waited := []runstate.WatchTransition{
		emptySlotNote("watch-1", moment.Add(-2*time.Hour), runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsNoReadyWork}),
		emptySlotNote("watch-1", moment.Add(-EmptySlotsProblemAfter-time.Minute), notKnown),
		emptySlotNote("watch-1", moment.Add(-2*time.Minute), rule),
	}
	empty := read(waited)
	if empty == nil || empty.Cause != ownership.EmptySlotRule {
		t.Fatalf("empty = %+v, want the slot said once ready work has waited past the bound", empty)
	}
	if rendered := (Standing{ObservedAt: moment, EmptySlots: empty}).renderRunning(); !strings.Contains(rendered, "  problem: developer slot 2 left empty with 1 ready item waiting") {
		t.Fatalf("renderRunning() = %q, want the wait said as a problem", rendered)
	}
}

func first(empty *EmptySlots, _ string) *EmptySlots { return empty }

// fakePulls is the stamp a watch session writes beside its lock as each pull
// begins.
type fakePulls struct {
	session string
	at      *time.Time
}

func (f fakePulls) Holder() (runstate.WatchHolder, bool, error) {
	return runstate.WatchHolder{SessionID: f.session, PID: 1, PulledAt: f.at}, true, nil
}

// The wait for ready work is dated from the scheduler's own records: the
// stretch of empty slots the newest running session has standing, that
// session's start where it has none, and nothing where no session runs.
func TestReadyWaitingSinceIsWorkedOutFromTheWatchLog(t *testing.T) {
	t.Parallel()

	notKnown := runstate.EmptySlots{Cause: ownership.EmptySlotNotKnown, Reason: "not known", Slots: []int{2}, Ready: 1}
	start := runstate.WatchTransition{SessionID: "watch-1", State: runstate.WatchWatching, At: moment.Add(-3 * time.Hour)}
	if since := ReadyWaitingSince([]runstate.WatchTransition{start}, time.Time{}); !since.Equal(start.At) {
		t.Fatalf("ReadyWaitingSince() = %s, want the session's start %s where it has no account standing", since, start.At)
	}
	waiting := []runstate.WatchTransition{start,
		emptySlotNote("watch-1", moment.Add(-time.Hour), runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsNoReadyWork}),
		emptySlotNote("watch-1", moment.Add(-20*time.Minute), notKnown),
		emptySlotNote("watch-1", moment.Add(-5*time.Minute), runstate.EmptySlots{Cause: ownership.EmptySlotRule, Reason: "a rule", Slots: []int{2}, Ready: 1}),
	}
	if since := ReadyWaitingSince(waiting, time.Time{}); !since.Equal(moment.Add(-20 * time.Minute)) {
		t.Fatalf("ReadyWaitingSince() = %s, want the stretch's start", since)
	}
	// The session's own reading, taken before a pull, dates the wait no earlier
	// than its previous pull where no stretch stands, and the stretch where one
	// does.
	pulled := moment.Add(-30 * time.Second)
	if since := ReadyWaitingSince([]runstate.WatchTransition{start}, pulled); !since.Equal(pulled) {
		t.Fatalf("ReadyWaitingSince() = %s, want the previous pull %s", since, pulled)
	}
	if since := ReadyWaitingSince(waiting, pulled); !since.Equal(moment.Add(-20 * time.Minute)) {
		t.Fatalf("ReadyWaitingSince() = %s, want the standing stretch's start over the previous pull", since)
	}
	stopped := append(append([]runstate.WatchTransition(nil), waiting...), runstate.WatchTransition{SessionID: "watch-1", State: runstate.WatchStopped, At: moment})
	if since := ReadyWaitingSince(stopped, time.Time{}); !since.IsZero() {
		t.Fatalf("ReadyWaitingSince() = %s, want nothing where no session runs", since)
	}
}
