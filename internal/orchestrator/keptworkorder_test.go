package orchestrator

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// keptWorkPull is one pull of a scheduling harness with one developer slot
// free, offered two kinds of work on changes runs already wrote: a run paused
// on GitHub's checks, which GitHub has passed, and a decided re-run of a
// stopped run whose branch is still there. Each records its item's priority on
// its own run, as a claimed run does. unread makes every tracker listing fail,
// so the pull has no reading of the queue to take a priority from.
type keptWorkPull struct {
	pausedPriority, rerunPriority int
	// pausedReady is when the paused run's checks were recorded as passed, and
	// rerunDecided when the re-run was decided; the earlier has waited longer.
	pausedReady, rerunDecided time.Duration
	unread                    bool
}

const (
	keptPausedItem = "yoyodyne-ifd.428.126.4.29"
	keptRerunItem  = "yoyodyne-ifd.428.147"
	keptFreshItem  = "yoyodyne-ifd.500"
	keptPausedRun  = "run-ac4000314291f41ef6ee3ddc4700b825"
)

func (k keptWorkPull) schedule(t *testing.T) (Schedule, *scheduleHarness) {
	t.Helper()
	harness := newScheduleHarness(
		beads.WorkItem{ID: keptFreshItem, Title: "Fresh priority 0 work", Status: "open", Priority: 0},
		beads.WorkItem{ID: keptPausedItem, Title: "Setup installs dolt", Status: "in_progress", Priority: k.pausedPriority},
		beads.WorkItem{ID: keptRerunItem, Title: "Workflow records read abandoned", Status: "blocked", Priority: k.rerunPriority},
	)
	harness.capacity = 1
	harness.ReadyItems[keptRerunItem] = false
	now := harness.now

	paused := waitingOnGitHub(keptPausedItem, keptPausedRun, now.Add(-2*time.Hour))
	paused.CIWait.Decided = &runstate.CIWaitDecision{At: now.Add(-k.pausedReady), Passed: true, Says: ciAllPassed}
	paused.UpdatedAt = now.Add(-2 * time.Hour)
	paused.WorkItemPriority = &k.pausedPriority
	paused.WorkItemTitle = "Setup installs dolt"
	harness.inFlight[keptPausedItem] = paused

	stopped := preservedStoppage(keptRerunItem)
	stopped.runs[0].WorkItemPriority = &k.rerunPriority
	harness.stoppages = stopped
	task := decidedTask(keptRerunItem)
	task.DecidedAt = now.Add(-k.rerunDecided)
	fired := map[string]bool{}
	harness.outstanding = outstandingUntilFired(fired, task)
	harness.carry = carriedWhenASlotIsFree(fired)
	if k.unread {
		harness.failList = func(*scheduleHarness, int) error {
			return errors.New("the tracker did not answer within its limit")
		}
	}

	runs := recordingRuns{scheduleHarness: harness, gone: map[string]bool{}}
	open := func(ctx context.Context) (Pull, error) {
		pull, err := harness.open(ctx)
		pull.Runs = runs
		pull.CIWaits = passedGitHub{}
		pull.Continuations = waitingContinuations{}
		return pull, err
	}
	schedule, err := (Scheduler{Open: open, Limit: 1, Now: harness.clock}).Schedule(context.Background())
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	return schedule, harness
}

// One freed slot, offered a priority 1 decided re-run of a kept change and a
// priority 0 run paused on GitHub's checks, which GitHub has passed. The
// re-run was decided a few seconds before the paused run's checks were
// recorded as passed, so it has waited longer, but priority comes first: the
// priority 0 run takes the slot, and the re-run says it waits behind it. That
// holds whether or not the pull could read the tracker: where it could not,
// each one's priority is the one its own run recorded, and before that the
// order fell to the longest wait and the re-run took the slot.
func TestAFreedSlotGoesToThePriorityZeroPausedRunAheadOfAnOlderPriorityOneReRun(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name   string
		unread bool
	}{
		{name: "tracker-read"},
		{name: "tracker-unread", unread: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			schedule, harness := keptWorkPull{
				pausedPriority: 0, rerunPriority: 1,
				pausedReady: 49*time.Minute + 50*time.Second, rerunDecided: 50 * time.Minute,
				unread: test.unread,
			}.schedule(t)

			if got := runsStarted(schedule); !slices.Equal(got, []string{keptPausedItem}) {
				t.Fatalf("started = %v, want only the priority 0 paused run %s", got, keptPausedItem)
			}
			if pulled := harness.pullOrder(); slices.Contains(pulled, keptFreshItem) {
				t.Fatalf("fresh runs = %v, want none while work on kept changes waits", pulled)
			}
			var waits string
			for _, wait := range schedule.CarryOutWaiting {
				if wait.WorkItemID == keptRerunItem {
					waits = wait.Waits
				}
			}
			for _, says := range []string{"by priority and then by longest wait", keptPausedItem} {
				if !strings.Contains(waits, says) {
					t.Fatalf("re-run waits = %q, want it to say %q", waits, says)
				}
			}
		})
	}
}

// Within one priority the longer wait goes first, whichever kind of kept work
// it is: a paused run whose checks passed two hours ago goes ahead of a re-run
// decided half an hour ago, and a re-run decided two hours ago goes ahead of a
// paused run whose checks passed half an hour ago. The same holds where the
// pull could not read the tracker and each priority is the one its run
// recorded.
func TestWithinOnePriorityTheKeptWorkThatWaitedLongerTakesTheSlot(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name                      string
		pausedReady, rerunDecided time.Duration
		unread                    bool
		want                      string
	}{
		{name: "paused-run-waited-longer", pausedReady: 2 * time.Hour, rerunDecided: 30 * time.Minute, want: keptPausedItem},
		{name: "re-run-waited-longer", pausedReady: 30 * time.Minute, rerunDecided: 2 * time.Hour, want: keptRerunItem},
		{name: "paused-run-waited-longer-unread", pausedReady: 2 * time.Hour, rerunDecided: 30 * time.Minute, unread: true, want: keptPausedItem},
		{name: "re-run-waited-longer-unread", pausedReady: 30 * time.Minute, rerunDecided: 2 * time.Hour, unread: true, want: keptRerunItem},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			schedule, _ := keptWorkPull{
				pausedPriority: 1, rerunPriority: 1,
				pausedReady: test.pausedReady, rerunDecided: test.rerunDecided,
				unread: test.unread,
			}.schedule(t)
			if got := runsStarted(schedule); !slices.Equal(got, []string{test.want}) {
				t.Fatalf("started = %v, want only %s, the one that waited longer", got, test.want)
			}
		})
	}
}

// A continuation that went on and came back waiting for GitHub's checks on a
// push it made after it was taken up is not paced as a refusal: it is taken up
// at the first pull after GitHub decides. One that came back on the very wait
// it was continued from went nowhere, and is still paced.
func TestAContinuationThatPushedAgainIsNotPacedAsARefusal(t *testing.T) {
	t.Parallel()

	pushed := time.Date(2026, 11, 23, 16, 30, 45, 0, time.UTC)
	from := runstate.State{RunID: keptPausedRun, CIWait: &runstate.CIWait{Commit: "adb3763b", PushedAt: pushed}}
	paused := func(commit string, at time.Time) completed {
		return completed{outcome: Outcome{Paused: true, PausedByCIWait: &runstate.CIWait{Commit: commit, PushedAt: at}}}
	}
	for _, test := range []struct {
		name string
		done completed
		from runstate.State
		want bool
	}{
		{name: "new-commit", done: paused("cfc187bb", pushed.Add(time.Hour)), from: from, want: true},
		{name: "same-commit-pushed-again", done: paused("adb3763b", pushed.Add(40*time.Minute)), from: from, want: true},
		{name: "was-not-waiting-on-github", done: paused("adb3763b", pushed), from: runstate.State{RunID: keptPausedRun}, want: true},
		{name: "the-same-wait", done: paused("adb3763b", pushed), from: from, want: false},
		{name: "paused-on-something-else", done: completed{outcome: Outcome{Paused: true}}, from: from, want: false},
		{name: "failed", done: completed{err: errors.New("lease held"), outcome: paused("cfc187bb", pushed.Add(time.Hour)).outcome}, from: from, want: false},
	} {
		if got := pausedOnANewPush(test.done, test.from); got != test.want {
			t.Errorf("%s: pausedOnANewPush = %v, want %v", test.name, got, test.want)
		}
	}
}
