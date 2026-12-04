package readmodel

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A scheduler winding down for a move onto a new build leaves its slots empty
// on purpose and says so, so the empty-slot line says nothing while the move
// is within its limit, however long ready work has waited beside the slots,
// and says the slots again once the move has overrun.
func TestNoEmptySlotProblemIsSaidWhileTheSchedulerMovesOntoANewBuild(t *testing.T) {
	t.Parallel()

	found := moment.Add(-14 * time.Minute)
	drain := runstate.WatchDrain{Since: found, BoundSeconds: 900, Until: found.Add(15 * time.Minute)}
	rule := runstate.EmptySlots{Cause: ownership.EmptySlotRule, ReadyUnread: true, Slots: []int{2, 1}, FreeSlots: 2,
		Reason: "the session is restarting onto a newly deployed build, so it starts nothing new into a free slot and the session that comes back fills it"}
	sessions := []runstate.WatchTransition{
		{SessionID: "watch-1", State: runstate.WatchWatching, At: found.Add(-time.Hour)},
		{SessionID: "watch-1", State: runstate.WatchIdle, At: found, Draining: &drain},
		emptySlotNote("watch-1", found, rule),
	}
	read := func(now time.Time) *EmptySlots {
		empty, problem := readEmptySlots(Sources{Sessions: fakeSessions{transitions: sessions}}, emptySlotsReading{free: 2, startable: 1}, nil, now)
		if problem != "" {
			t.Fatalf("readEmptySlots() problem = %q", problem)
		}
		return empty
	}
	if empty := read(moment); empty != nil {
		t.Fatalf("empty = %+v, want nothing said while the scheduler winds down within its limit", empty)
	}
	move, moving := ReadBuildMove(sessions)
	if !moving || !move.By.Equal(drain.Until.Add(BuildMoveRestartGrace)) {
		t.Fatalf("ReadBuildMove() = %+v, %v, want the move read with the bound and the restart's grace as its limit", move, moving)
	}
	if empty := read(move.By); empty == nil || empty.Cause != ownership.EmptySlotRule {
		t.Fatalf("empty = %+v, want the slots said once the move has overrun its limit", empty)
	}
}

// A check the wind-down waits out past its bound lengthens the move's limit,
// and a session back on the new build ends the move.
func TestABuildMoveIsReadFromTheWatchLog(t *testing.T) {
	t.Parallel()

	found := moment
	checks := found.Add(40 * time.Minute)
	drain := runstate.WatchDrain{Since: found, BoundSeconds: 900, Until: found.Add(15 * time.Minute), BoundReached: true,
		Checking: 1, ChecksUntil: checks}
	stopped := checks.Add(time.Minute)
	log := []runstate.WatchTransition{
		{SessionID: "watch-1", State: runstate.WatchWatching, At: found.Add(-time.Hour)},
		{SessionID: "watch-1", State: runstate.WatchIdle, At: found, Draining: &drain},
	}
	if move, moving := ReadBuildMove(log); !moving || !move.By.Equal(checks.Add(BuildMoveRestartGrace)) || !move.Restarted.IsZero() {
		t.Fatalf("ReadBuildMove() = %+v, %v, want the wind-down limited by the check it waits out", move, moving)
	}
	log = append(log, runstate.WatchTransition{SessionID: "watch-1", State: runstate.WatchStopped, At: stopped, Restarting: true, Draining: &drain})
	move, moving := ReadBuildMove(log)
	if !moving || !move.Restarted.Equal(stopped) || !move.Since.Equal(found) || !move.By.Equal(stopped.Add(BuildMoveRestartGrace)) {
		t.Fatalf("ReadBuildMove() = %+v, %v, want the restart read with its grace as its limit", move, moving)
	}
	log = append(log, runstate.WatchTransition{SessionID: "watch-2", State: runstate.WatchWatching, At: stopped.Add(40 * time.Second)})
	if move, moving := ReadBuildMove(log); moving {
		t.Fatalf("ReadBuildMove() = %+v, want no move once the session on the new build has written", move)
	}
	// A stop that is not a restart is no move.
	ended := []runstate.WatchTransition{{SessionID: "watch-1", State: runstate.WatchStopped, At: found}}
	if move, moving := ReadBuildMove(ended); moving {
		t.Fatalf("ReadBuildMove() = %+v, want no move for a session that stopped", move)
	}
}
