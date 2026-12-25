package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A live session that has found nothing more to start while it clears old
// reasons for not starting items is said as that, with how many are left, and
// not as an idle session; the stall line says nothing about a stall. Once its
// count reaches zero, or the session stops, the reading is the ordinary one.
func TestASessionClearingOldReasonsIsSaidAsThatAndNotAsAStall(t *testing.T) {
	t.Parallel()
	idle := runstate.WatchTransition{SessionID: "watch-1", State: runstate.WatchIdle, At: moment.Add(-10 * time.Minute)}
	clearing := func(left int, at time.Time) runstate.WatchTransition {
		return runstate.WatchTransition{SessionID: "watch-1", State: runstate.WatchWatching, At: at,
			ClearingReasons: &runstate.ClearingReasons{Left: left, At: at, Since: moment.Add(-20 * time.Minute)}}
	}

	stall := WhyNothingStarts(Conditions{Now: moment, Running: 1, Capacity: 3,
		Sessions: held(idle, clearing(348, moment.Add(-9*time.Minute)), clearing(332, moment.Add(-8*time.Minute)))})
	if stall.Reason != ReasonClearing {
		t.Fatalf("reason = %q; want the clearing named", stall.Reason)
	}
	if !strings.Contains(stall.Says, "is clearing old reasons") || !strings.Contains(stall.Says, "332 items still carry one") {
		t.Fatalf("says %q; want the clearing in plain words with how many are left", stall.Says)
	}
	if strings.Contains(stall.Says+stall.Whose(), "stall") {
		t.Fatalf("the clearing is called a stall: %q / %q", stall.Says, stall.Whose())
	}
	if _, waiting := stall.Waiting(); waiting {
		t.Fatal("the clearing is put on the attention line as something waiting on somebody")
	}
	if !stall.Since.Equal(moment.Add(-20 * time.Minute)) {
		t.Fatalf("since = %s; want when the clearing began", stall.Since)
	}

	finished := WhyNothingStarts(Conditions{Now: moment, Running: 1, Capacity: 3,
		Sessions: held(idle, clearing(16, moment.Add(-9*time.Minute)), clearing(0, moment.Add(-8*time.Minute)))})
	if finished.Reason != ReasonSessionIdle {
		t.Fatalf("reason = %q once the clearing finished; want the idle session as before", finished.Reason)
	}

	stopped := runstate.WatchTransition{SessionID: "watch-1", State: runstate.WatchStopped, At: moment.Add(-time.Minute)}
	next := runstate.WatchTransition{SessionID: "watch-2", State: runstate.WatchIdle, At: moment.Add(-30 * time.Second)}
	if reading := WhyNothingStarts(Conditions{Now: moment, Running: 1, Capacity: 3,
		Sessions: held(idle, clearing(332, moment.Add(-8*time.Minute)), stopped, next)}); reading.Reason != ReasonSessionIdle {
		t.Fatalf("reason = %q; want an earlier session's clearing not to speak for the session now running", reading.Reason)
	}
}
