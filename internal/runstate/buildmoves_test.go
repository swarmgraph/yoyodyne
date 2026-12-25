package runstate

import (
	"strings"
	"testing"
	"time"
)

// Each move onto a new build is reckoned from the moment its session first
// held work back to the first line of the session that replaced it; a drain
// recorded before sessions marked that moment is reckoned from the end of its
// bound, and a move whose next session has not written yet runs to now.
func TestBuildMovesReckonEachMoveFromWhenWorkWasFirstHeldBack(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 11, 17, 20, 0, 0, 0, time.UTC)
	transitions := []WatchTransition{
		{SessionID: "watch-one", State: WatchWatching, At: at, Build: "aaa"},
		{SessionID: "watch-one", State: WatchStopped, At: at.Add(20 * time.Minute), Build: "aaa", Restarting: true,
			Draining: &WatchDrain{Since: at.Add(5 * time.Minute), BoundSeconds: 900, Until: at.Add(20 * time.Minute), PausedSince: at.Add(19 * time.Minute)}},
		{SessionID: "watch-two", State: WatchWatching, At: at.Add(21 * time.Minute), Build: "bbb"},
		// A drain from before the moment was recorded, whose bound ran out.
		{SessionID: "watch-two", State: WatchStopped, At: at.Add(60 * time.Minute), Build: "bbb", Restarting: true,
			Draining: &WatchDrain{Since: at.Add(40 * time.Minute), BoundSeconds: 900, Until: at.Add(55 * time.Minute), BoundReached: true}},
		{SessionID: "watch-three", State: WatchWatching, At: at.Add(61 * time.Minute), Build: "ccc"},
		// An ordinary stop is not a move.
		{SessionID: "watch-three", State: WatchStopped, At: at.Add(70 * time.Minute), Build: "ccc"},
		{SessionID: "watch-four", State: WatchWatching, At: at.Add(80 * time.Minute), Build: "ccc"},
		// A move whose next session has not written yet.
		{SessionID: "watch-four", State: WatchStopped, At: at.Add(90 * time.Minute), Build: "ccc", Restarting: true},
	}
	moves := BuildMoves(transitions, nil)
	if len(moves) != 3 {
		t.Fatalf("BuildMoves() = %#v, want three moves", moves)
	}
	now := at.Add(93 * time.Minute)
	want := []struct {
		cost      time.Duration
		nextBuild string
	}{
		{2 * time.Minute, "bbb"},
		{6 * time.Minute, "ccc"},
		{3 * time.Minute, ""},
	}
	for index, move := range moves {
		if got := move.Cost(now); got != want[index].cost || move.NextBuild != want[index].nextBuild {
			t.Fatalf("move %d = %#v costing %s, want %s onto %q", index, move, got, want[index].cost, want[index].nextBuild)
		}
	}
	if !moves[0].Found.Equal(at.Add(5 * time.Minute)) {
		t.Fatalf("first move found the build at %s, want when its drain began", moves[0].Found)
	}
}

// A move whose restart set a merge queue's work aside is not over when the
// session on the new build writes its first line: it ends when that queue is
// working again. Here, as on November 17, the session restarts at 16:52, the
// new session writes at 16:53, and the queue only waits until 17:24, when a
// pass starts the candidate's checks; the move costs all of it. A queue that
// was only waiting on the forge across the move, with no pass ended for the
// restart, is not counted.
func TestABuildMoveRunsUntilTheQueueItSetAsideIsWorkingAgain(t *testing.T) {
	t.Parallel()

	pst := time.FixedZone("PST", -8*60*60)
	at := func(hour, minute int) time.Time { return time.Date(2026, 11, 17, hour, minute, 0, 0, pst) }
	transitions := []WatchTransition{
		{SessionID: "watch-old", State: WatchWatching, At: at(16, 0)},
		{SessionID: "watch-old", State: WatchStopped, At: at(16, 52), Restarting: true,
			Draining: &WatchDrain{Since: at(16, 26), BoundSeconds: 900, Until: at(16, 41), BoundReached: true, PausedSince: at(16, 50)}},
		{SessionID: "watch-new", State: WatchWatching, At: at(16, 53)},
	}
	checksBegan := at(17, 24)
	queues := map[string][]MergeQueuePass{
		"main": {
			{At: at(16, 52), Outcome: MergeQueuePassWaiting, ForRestart: true},
			{At: at(16, 54), Outcome: MergeQueuePassWaiting, Says: "waiting"},
			{At: at(17, 10), Outcome: MergeQueuePassWaiting, Says: "waiting"},
			{At: at(17, 40), Outcome: MergeQueuePassWaiting, Moved: &checksBegan},
		},
		"release": {
			{At: at(16, 30), Outcome: MergeQueuePassWaiting, Says: "the forge holds its merge"},
		},
	}
	moves := BuildMoves(transitions, queues)
	if len(moves) != 1 {
		t.Fatalf("BuildMoves() = %#v, want one move", moves)
	}
	move := moves[0]
	if len(move.QueuesHeld) != 1 || move.QueuesHeld[0] != "main" || !move.QueuesMoving.Equal(checksBegan) {
		t.Fatalf("move = %#v, want only the main queue held, working again at %s", move, checksBegan)
	}
	if got, want := move.Cost(at(18, 0)), 34*time.Minute; got != want {
		t.Fatalf("Cost() = %s, want %s: from 16:50 PST until the queue was working again at 17:24 PST", got, want)
	}

	// Before the queue has moved again, the move is still costing.
	queues["main"] = queues["main"][:3]
	still := BuildMoves(transitions, queues)[0]
	if !still.End().IsZero() || still.Cost(at(17, 20)) != 30*time.Minute {
		t.Fatalf("move = %#v costing %s, want it still costing while the queue has not moved", still, still.Cost(at(17, 20)))
	}
}

// A session that was winding down for a move and ended without writing its
// restart — stopped by the supervisor past its limit, as on November 20 at
// 06:08 PST — still made a move, and it is counted from when its hold began
// once a session on the new build has written. One still winding down, with
// nothing after it, is not counted yet, and one replaced by a session on the
// same build did not move at all.
func TestBuildMovesCountAMoveWhoseSessionEndedWithoutRecordingItsRestart(t *testing.T) {
	t.Parallel()

	pst := time.FixedZone("PST", -8*60*60)
	at := func(hour, minute int) time.Time { return time.Date(2026, 11, 20, hour, minute, 0, 0, pst) }
	hung := &WatchDrain{Since: at(5, 47), BoundSeconds: 900, Until: at(6, 2), BoundReached: true, PausedSince: at(5, 47)}
	transitions := []WatchTransition{
		{SessionID: "watch-hung", State: WatchWatching, At: at(5, 0), Build: "aaa"},
		{SessionID: "watch-hung", State: WatchIdle, At: at(6, 2), Build: "aaa", Draining: hung},
		{SessionID: "watch-new", State: WatchWatching, At: at(6, 8), Build: "dce"},
	}
	moves := BuildMoves(transitions, nil)
	if len(moves) != 1 || !moves[0].Ended {
		t.Fatalf("BuildMoves() = %#v, want the hung move counted as ended without its restart", moves)
	}
	if got := moves[0].Cost(at(7, 0)); got != 21*time.Minute {
		t.Fatalf("Cost() = %s, want 21m from 05:47 to 06:08 PST", got)
	}

	if moves := BuildMoves(transitions[:2], nil); len(moves) != 0 {
		t.Fatalf("BuildMoves() = %#v, want nothing while the session may still be winding down", moves)
	}
	same := append(append([]WatchTransition{}, transitions[:2]...), WatchTransition{SessionID: "watch-new", State: WatchWatching, At: at(6, 8), Build: "aaa"})
	if moves := BuildMoves(same, nil); len(moves) != 0 {
		t.Fatalf("BuildMoves() = %#v, want nothing for a session that came back on the same build", moves)
	}
}

// The day's moves are those that restarted since midnight in the reading's
// zone, each counted only from midnight, and their total is the sum of what
// each held.
func TestMovesTodayCountsOnlyTodaysPartOfEachMove(t *testing.T) {
	t.Parallel()

	pst := time.FixedZone("PST", -8*60*60)
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 11, day, hour, minute, 0, 0, pst) }
	transitions := []WatchTransition{
		{SessionID: "watch-a", State: WatchStopped, At: at(19, 23, 50), Restarting: true, Draining: &WatchDrain{Since: at(19, 23, 30), BoundSeconds: 900, Until: at(19, 23, 45), PausedSince: at(19, 23, 48)}},
		{SessionID: "watch-b", State: WatchWatching, At: at(19, 23, 51)},
		{SessionID: "watch-b", State: WatchStopped, At: at(20, 0, 5), Restarting: true, Draining: &WatchDrain{Since: at(19, 23, 55), BoundSeconds: 900, Until: at(20, 0, 10), PausedSince: at(19, 23, 58)}},
		{SessionID: "watch-c", State: WatchWatching, At: at(20, 0, 7)},
		{SessionID: "watch-c", State: WatchStopped, At: at(20, 9, 31), Restarting: true, Draining: &WatchDrain{Since: at(20, 9, 0), BoundSeconds: 900, Until: at(20, 9, 15), PausedSince: at(20, 9, 30)}},
		{SessionID: "watch-d", State: WatchWatching, At: at(20, 9, 36)},
	}
	today := MovesToday(transitions, nil, at(20, 12, 0))
	if len(today.Moves) != 2 {
		t.Fatalf("MovesToday() = %#v, want the two moves that restarted today", today)
	}
	if !today.Moves[0].HeldBack.Equal(at(20, 0, 0)) {
		t.Fatalf("first move held from %s, want midnight", today.Moves[0].HeldBack)
	}
	if today.Total != 13*time.Minute {
		t.Fatalf("Total = %s, want 7m after midnight and 6m at 09:30 PST", today.Total)
	}
}

// Each move says what began its hold and when: the hold the session recorded,
// the end of its bound for a drain recorded before holds were marked, or only
// the restart where nothing was held back before it.
func TestEachBuildMoveSaysWhatBeganItsHold(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 19, 11, 0, 0, 0, time.UTC)
	transitions := []WatchTransition{
		{SessionID: "watch-a", State: WatchStopped, At: at.Add(10 * time.Minute), Restarting: true,
			Draining: &WatchDrain{Since: at, BoundSeconds: 900, Until: at.Add(15 * time.Minute), PausedSince: at.Add(5 * time.Minute), PausedBy: DrainHoldDeclinedStart}},
		{SessionID: "watch-b", State: WatchStopped, At: at.Add(40 * time.Minute), Restarting: true,
			Draining: &WatchDrain{Since: at.Add(20 * time.Minute), BoundSeconds: 900, Until: at.Add(35 * time.Minute), BoundReached: true}},
		{SessionID: "watch-c", State: WatchStopped, At: at.Add(50 * time.Minute), Restarting: true,
			Draining: &WatchDrain{Since: at.Add(45 * time.Minute), BoundSeconds: 900, Until: at.Add(60 * time.Minute)}},
		{SessionID: "watch-d", State: WatchWatching, At: at.Add(51 * time.Minute)},
	}
	moves := BuildMoves(transitions, nil)
	if len(moves) != 3 {
		t.Fatalf("BuildMoves() = %#v, want three moves", moves)
	}
	declined, bound, restart := moves[0], moves[1], moves[2]
	if declined.HeldFrom != MoveHeldFromHold || declined.HeldBy != DrainHoldDeclinedStart || !declined.HeldBack.Equal(at.Add(5*time.Minute)) {
		t.Fatalf("declined start move = %+v", declined)
	}
	if says := declined.HoldBeganSays(); !strings.Contains(says, at.Add(5*time.Minute).Local().Format("15:04 MST")) || !strings.Contains(says, "a start into a free seat was declined") {
		t.Fatalf("declined start says %q", says)
	}
	if bound.HeldFrom != MoveHeldFromBound || bound.HeldBy != "" || !strings.Contains(bound.HoldBeganSays(), "limit for winding down ran out") {
		t.Fatalf("bound move = %+v, says %q", bound, bound.HoldBeganSays())
	}
	if restart.HeldFrom != MoveHeldFromRestart || !restart.HeldBack.Equal(restart.Restarted) || !strings.Contains(restart.HoldBeganSays(), "only the restart is counted") {
		t.Fatalf("restart-only move = %+v, says %q", restart, restart.HoldBeganSays())
	}
	for hold, want := range map[DrainHold]string{
		DrainHoldPassNotStarted: "was not started",
		DrainHoldRunStopped:     "a run was stopped",
		"":                      "does not say",
		"later-kind":            "does not know",
	} {
		if says := hold.Says(); !strings.Contains(says, want) {
			t.Fatalf("%q says %q, want %q", hold, says, want)
		}
	}
}

// A landing may be built at once where no run is counted and the day has five
// minutes left, or where runs are counted and it has twenty; otherwise it waits
// for a moment with no run counted, or, with less than five left, for the next
// day.
func TestBuildMoveDayAllowsAMoveOnlyWhereTheDayHasRoomForIt(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		counted int
		held    time.Duration
		want    BuildWait
	}{
		{0, 0, BuildNow},
		{0, 25 * time.Minute, BuildNow},
		{0, 26 * time.Minute, BuildWaitsForTheNextDay},
		{1, 0, BuildNow},
		{1, 10 * time.Minute, BuildNow},
		{1, 12 * time.Minute, BuildWaitsForNoRun},
		{3, 25 * time.Minute, BuildWaitsForNoRun},
		{2, 40 * time.Minute, BuildWaitsForTheNextDay},
	} {
		day := BuildMoveDay{Counted: test.counted, Held: test.held}
		if got := day.Wait(); got != test.want {
			t.Errorf("%d runs counted, %s held: Wait() = %q, want %q", test.counted, test.held, got, test.want)
		}
		if day.Says() == "" {
			t.Errorf("%d runs counted, %s held: Says() is empty", test.counted, test.held)
		}
	}
}

// A product with no run in flight and no watch log has counted nothing and
// held nothing, and its day begins at midnight in the zone it was read in.
func TestBuildMoveSourcesReadAQuietProduct(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	runs, err := NewStore(root, "product")
	if err != nil {
		t.Fatal(err)
	}
	watch, err := NewWatchStore(root, "product")
	if err != nil {
		t.Fatal(err)
	}
	pst := time.FixedZone("PST", -8*60*60)
	now := time.Date(2026, 12, 25, 23, 50, 0, 0, pst)
	day, err := BuildMoveSources{Runs: runs, Watch: watch}.Read(now)
	if err != nil {
		t.Fatal(err)
	}
	if day.Counted != 0 || day.Held != 0 || !day.Midnight.Equal(time.Date(2026, 12, 25, 0, 0, 0, 0, pst)) {
		t.Fatalf("Read() = %#v, want nothing counted or held since midnight PST", day)
	}
	if day.Wait() != BuildNow {
		t.Fatalf("a quiet product's landing waits: %s", day.Says())
	}
}
