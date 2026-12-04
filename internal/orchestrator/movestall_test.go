package orchestrator

import (
	"context"
	"testing"
	"time"
)

// The stall reading a watching session takes of itself at the top of its loop
// comes after the look that finds a build installed over it, so the wind-down
// that look begins is on the watch log when the reading is taken. The timer
// that finds a move due is what wakes a quiet loop, and a reading taken before
// the look read the wait the move was about to explain as ready work left
// waiting, which opened the stall of 20:43 PST on December 3, 2026.
func TestTheStallReadingAtAMoveSeesTheWindDown(t *testing.T) {
	t.Parallel()

	harness := newScheduleHarness()
	harness.drainLimit = 15 * time.Minute
	deployment := &deployedOver{}
	// The build is installed after the first pull, as one lands under a
	// scheduler that has been watching a while.
	harness.onPull = func(_ *scheduleHarness, pulls int) {
		if pulls == 1 {
			deployment.deploy()
		}
	}
	harness.onSleep = func(_ *scheduleHarness, sleeps int) bool { return sleeps < 5 }
	sessions := &recordedSessions{}
	atMove := 0
	scheduler := Scheduler{
		Open: harness.open, Watching: true, Sleep: harness.sleep, Now: harness.clock,
		Sessions: sessions, SessionID: "watch-moving", Deployment: deployment,
		Watchdog: func(context.Context, time.Time) {
			if replaced, _ := deployment.Replaced(); !replaced {
				return
			}
			atMove++
			for _, transition := range sessions.recorded() {
				if transition.draining != nil {
					return
				}
			}
			t.Errorf("a stall reading was taken with no wind-down on the watch log, though a build was installed over the session")
		},
	}
	schedule, err := scheduleWithin(scheduler, time.Minute)
	if err != nil {
		t.Fatalf("Schedule() error = %v", err)
	}
	if atMove == 0 {
		t.Fatal("the session took no stall reading once the build was installed")
	}
	if schedule.Stopped != ScheduleRedeployed || !sessions.restarted() {
		t.Fatalf("stopped = %q, want the session restarted onto the installed build: %s", schedule.Stopped, schedule.Render())
	}
}
