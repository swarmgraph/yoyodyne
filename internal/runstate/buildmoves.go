package runstate

import (
	"fmt"
	"sort"
	"time"
)

// BuildMove is one move of a watch session onto a build deployed over it, as
// the watch log records it: the session that found the deploy, when its
// restart began holding work back, when it restarted, and when the session
// that replaced it wrote its first line.
//
// What the move held is from the moment the hold that leads to the restart
// began — the session declined a start into a free seat, did not start a
// recurring pass or merge queue pass that was due, or stopped a run, and no
// later pull filled a free seat or found every seat taken before a run was
// stopped — until the session on the new build was working; and, where the restart set a merge
// queue's work aside, until that queue was working again too: until a pass on
// the new build started a candidate's checks or review, landed or handed back
// an entry, or found nothing to move. The wait before the restart, while the
// session still pulled into its free seats, is not counted, so a move that
// waited for a merge queue check holds only the restart. A session that held
// nothing back before it restarted held only the restart itself.
type BuildMove struct {
	SessionID string
	// Build is the build the session was running, and NextBuild the one the
	// session that replaced it runs, where either was recorded.
	Build     string
	NextBuild string
	// Found is when the session found the deploy, where it recorded it.
	Found time.Time
	// HeldBack is when the restart began holding work back for the move, and
	// HeldBy what began that hold, as the session recorded it. HeldFrom says
	// where HeldBack was read from.
	HeldBack time.Time
	HeldBy   DrainHold
	HeldFrom MoveHeldFrom
	// Restarted is the session's last line, and Resumed the first line of the
	// session that replaced it; zero where none has been written yet.
	Restarted time.Time
	Resumed   time.Time
	// Ended marks a session that was winding down for the move and ended
	// without recording its restart — stopped by the supervisor past its limit
	// for winding down, killed, or stopped some other way — and was replaced by
	// another session. Its move is counted all the same, from when its last
	// line says its hold began, or from that last line where it says none.
	Ended bool
	// QueuesHeld is the target branches of the merge queues whose work the
	// restart set aside, and QueuesMoving when the last of them was working
	// again on the new build; zero where one has not been yet.
	QueuesHeld   []string
	QueuesMoving time.Time
}

// MoveHeldFrom is where a move's HeldBack was read from.
type MoveHeldFrom string

const (
	// MoveHeldFromHold is the hold the session recorded on its drain.
	MoveHeldFromHold MoveHeldFrom = "hold"
	// MoveHeldFromBound is the end of the drain bound, for a drain recorded
	// before sessions marked when they held work back.
	MoveHeldFromBound MoveHeldFrom = "bound"
	// MoveHeldFromRestart is the restart itself: the session held nothing back
	// before it restarted.
	MoveHeldFromRestart MoveHeldFrom = "restart"
)

// HoldBeganSays is what began the move's hold and at what time, in this
// machine's zone, as the move's line on the factory health check says it.
func (m BuildMove) HoldBeganSays() string {
	at := m.HeldBack.Local().Format("15:04 MST")
	switch m.HeldFrom {
	case MoveHeldFromHold:
		return fmt.Sprintf("its hold began at %s, when %s", at, m.HeldBy.Says())
	case MoveHeldFromBound:
		return fmt.Sprintf("its hold is counted from %s, when its limit for winding down ran out; the session's record does not say what began it", at)
	}
	return fmt.Sprintf("nothing was held back before its restart at %s, so only the restart is counted", at)
}

// End is when the move stopped costing anything: when the session on the new
// build was working, and every merge queue the restart set aside was working
// again. Zero is a move still costing something.
func (m BuildMove) End() time.Time {
	if m.Resumed.IsZero() {
		return time.Time{}
	}
	if len(m.QueuesHeld) == 0 {
		return m.Resumed
	}
	if m.QueuesMoving.IsZero() {
		return time.Time{}
	}
	if m.QueuesMoving.After(m.Resumed) {
		return m.QueuesMoving
	}
	return m.Resumed
}

// Cost is the time the move held work back: from HeldBack to End, or to now
// for a move that has not ended.
func (m BuildMove) Cost(now time.Time) time.Duration {
	end := m.End()
	if end.IsZero() {
		end = now
	}
	if end.Before(m.HeldBack) {
		return 0
	}
	return end.Sub(m.HeldBack)
}

// BuildMoves is every move onto a new build the watch log records, in the
// order the log has them. A move is the line a session wrote as it stopped to
// restart into a deployed build, or the last line of a session that was
// winding down for a move and ended without writing that stop, once another
// session has written after it. When the restart began holding work back is
// read from the drain that line carries, and when the session on the new
// build was working from the first line of any later session. queues is each
// merge queue's recent passes by target branch, oldest first: a queue with a
// pass that ended for the restart while the session drained had its work set
// aside, and was working again at the first pass after the restart that got
// it moving.
//
// A drain recorded before sessions marked when they first held work back
// carries no such moment. For one of those the move is reckoned from the end
// of its drain bound where the bound ran out, because from then the session
// pulled nothing into a free seat, and otherwise from the restart.
func BuildMoves(transitions []WatchTransition, queues map[string][]MergeQueuePass) []BuildMove {
	last := map[string]int{}
	for index, transition := range transitions {
		last[transition.SessionID] = index
	}
	var moves []BuildMove
	for index, transition := range transitions {
		restarting := transition.State == WatchStopped && transition.Restarting
		// A session whose last line still has it winding down for a move ended
		// without recording its restart; the move it was making is counted
		// once a later session shows the product came back.
		ended := !restarting && transition.Draining != nil && last[transition.SessionID] == index
		if !restarting && !ended {
			continue
		}
		move := BuildMove{
			SessionID: transition.SessionID,
			Build:     transition.Build,
			HeldBack:  transition.At,
			HeldFrom:  MoveHeldFromRestart,
			Restarted: transition.At,
			Ended:     ended,
		}
		if drain := transition.Draining; drain != nil {
			move.Found = drain.Since
			switch {
			case !drain.PausedSince.IsZero():
				move.HeldBack, move.HeldBy, move.HeldFrom = drain.PausedSince, drain.PausedBy, MoveHeldFromHold
			case drain.BoundReached && !drain.Until.IsZero() && drain.Until.Before(transition.At):
				move.HeldBack, move.HeldFrom = drain.Until, MoveHeldFromBound
			}
		}
		for _, later := range transitions[index+1:] {
			if later.SessionID != transition.SessionID && !later.At.Before(transition.At) {
				move.Resumed, move.NextBuild = later.At, later.Build
				break
			}
		}
		if ended && (move.Resumed.IsZero() || (move.Build != "" && move.Build == move.NextBuild)) {
			// Nothing has come back after it yet, so the session may still be
			// winding down; or what came back runs the same build, so whatever
			// ended it, it did not move onto a new one.
			continue
		}
		move.QueuesHeld, move.QueuesMoving = queuesAcross(move, queues)
		moves = append(moves, move)
	}
	return moves
}

// BuildMoveBudget is how much time moves onto new builds may hold work back
// in one day before a surface says the day is over it: thirty minutes, the
// most a day of ten landings, each of which deploys a build, may spend on them.
const BuildMoveBudget = 30 * time.Minute

// What the product allows for a move it would start itself by building a
// landing, against BuildMoveBudget, as the decision on how often the factory
// moves onto a new build sets them
// (docs/decisions/how-often-the-factory-moves-onto-a-new-build.md). They are
// limits on throughput, held in code rather than settings.
const (
	// BuildMoveStoppingNoRun is what a move that stops no developer run is
	// allowed for: such moves held a few minutes each.
	BuildMoveStoppingNoRun = 5 * time.Minute
	// BuildMoveStoppingARun is what a move that stops a developer run is
	// allowed for: the fifteen minutes a session may wind down, and the
	// restart. Against the day's thirty it allows about one such move a day.
	BuildMoveStoppingARun = 20 * time.Minute
)

// BuildWait is why a landing waiting to be built is not built yet, and empty
// where it may be built now.
type BuildWait string

const (
	// BuildNow is a landing that may be built at once.
	BuildNow BuildWait = ""
	// BuildWaitsForNoRun is a landing kept until a check at which no developer
	// run is counted against a developer slot, because a move now would stop
	// one and the day has no room left for that.
	BuildWaitsForNoRun BuildWait = "no-run"
	// BuildWaitsForTheNextDay is a landing kept until midnight, because the day
	// has no room left even for a move that stops no run.
	BuildWaitsForTheNextDay BuildWait = "next-day"
	// BuildWaitsForTheDayToBeRead is a landing kept because the runs a move
	// would stop, or the day's held time, could not be read, so whether the day
	// has room is not known. It is never what Wait answers: the rebuilder
	// records it where reading the day failed.
	BuildWaitsForTheDayToBeRead BuildWait = "day-unread"
)

// KeptLanding is the newest landing the product's rebuilder is keeping
// unbuilt because the day has no room for the move a build would cause, or
// could not be read: the branch and the landing, since when the rebuilder has
// kept a landing unbuilt without building between, and why, in words that
// follow "the landing is kept unbuilt:". The supervisor carries it on its
// record, which is how `yoyo status` and the factory health check read it.
type KeptLanding struct {
	Branch  string    `json:"branch"`
	Landing string    `json:"landing"`
	Since   time.Time `json:"since"`
	Wait    BuildWait `json:"wait"`
	Why     string    `json:"why"`
}

// Says is the kept landing in one line: which landing, since when in the
// operator's local time and how long that is at now, and why. A zero now
// leaves out how long.
func (k KeptLanding) Says(now time.Time) string {
	landing := k.Landing
	if len(landing) > 12 {
		landing = landing[:12]
	}
	since := LocalStamp(k.Since)
	// A zero now is the rebuilder's own standing, said without how long ago
	// so the line is the same from one look to the next.
	switch held := now.Sub(k.Since); {
	case now.IsZero():
	case held >= time.Minute:
		since += fmt.Sprintf(", %d minutes ago", int(held/time.Minute))
	case held >= 0:
		since += ", under a minute ago"
	}
	return fmt.Sprintf("the newest landing on %s, %s, is kept unbuilt since %s: %s", k.Branch, landing, since, k.Why)
}

// BuildMoveDay is what decides whether the product may build a landing now:
// how many developer runs a move now would stop, and how long the day's moves
// have held work back so far.
type BuildMoveDay struct {
	// Counted is the runs counted against the developer slots now, by the rule
	// every reservation counts by (Store.HoldsDeveloperSlotNow). A run waiting
	// for the forge's checks, or whose change waits in a merge queue, is not.
	Counted int
	// Held is the time the day's moves have held work back, and Midnight when
	// the day began, in the zone the day was read in (MovesToday).
	Held     time.Duration
	Midnight time.Time
}

// Wait is whether a landing may be built now: at once where no run is counted
// and the day has room for a move that stops none; where runs are counted,
// only while the day has room for a move that stops one; and otherwise kept,
// for a moment with no run counted or for the next day.
func (d BuildMoveDay) Wait() BuildWait {
	quietRoom := d.Held+BuildMoveStoppingNoRun <= BuildMoveBudget
	if d.Counted == 0 && quietRoom {
		return BuildNow
	}
	if d.Counted > 0 && d.Held+BuildMoveStoppingARun <= BuildMoveBudget {
		return BuildNow
	}
	if quietRoom {
		return BuildWaitsForNoRun
	}
	return BuildWaitsForTheNextDay
}

// Says is the day in a sentence: what Wait came to, and why.
func (d BuildMoveDay) Says() string {
	held := fmt.Sprintf("today's moves onto a new build have held work back for %d of %d minutes", int(d.Held/time.Minute), int(BuildMoveBudget/time.Minute))
	runs := "no developer run is going"
	if d.Counted == 1 {
		runs = "1 developer run is going"
	} else if d.Counted > 1 {
		runs = fmt.Sprintf("%d developer runs are going", d.Counted)
	}
	switch d.Wait() {
	case BuildWaitsForNoRun:
		return fmt.Sprintf("it waits for a moment when no developer run is going, because %s and a move that stops one is allowed %d minutes; %s", runs, int(BuildMoveStoppingARun/time.Minute), held)
	case BuildWaitsForTheNextDay:
		return fmt.Sprintf("it waits until midnight, because %s and a move is allowed %d minutes even when it stops no run; %s", held, int(BuildMoveStoppingNoRun/time.Minute), runs)
	}
	return fmt.Sprintf("it may be built now: %s, and %s", runs, held)
}

// BuildMoveSources is where BuildMoveDay is read from: the runs in flight, the
// watch log, and the merge queues' passes. Queues may be nil.
type BuildMoveSources struct {
	Runs   *Store
	Watch  *WatchStore
	Queues *MergeQueueStore
}

// Read is the day as it stands at now, the day beginning at midnight in now's
// zone. The day's held time is MovesToday's, so it is the same total the
// factory health check says. A merge queue whose passes cannot be read only
// leaves a move short, as it does there.
func (s BuildMoveSources) Read(now time.Time) (BuildMoveDay, error) {
	if s.Runs == nil || s.Watch == nil {
		return BuildMoveDay{}, fmt.Errorf("the run records or the watch log were not given")
	}
	states, err := s.Runs.Incomplete()
	if err != nil {
		return BuildMoveDay{}, fmt.Errorf("the runs in flight could not be read: %w", err)
	}
	counted := 0
	for _, holder := range s.Runs.SlotHolders(states, now) {
		if holder.Counted {
			counted++
		}
	}
	transitions, err := s.Watch.List()
	if err != nil {
		return BuildMoveDay{}, fmt.Errorf("the watch log could not be read: %w", err)
	}
	var queues map[string][]MergeQueuePass
	if s.Queues != nil {
		if keys, err := s.Queues.Keys(); err == nil {
			queues = map[string][]MergeQueuePass{}
			for _, key := range keys {
				if history, err := s.Queues.PassHistory(key); err == nil {
					queues[key.TargetBranch] = history
				}
			}
		}
	}
	today := MovesToday(transitions, queues, now)
	return BuildMoveDay{Counted: counted, Held: today.Total, Midnight: today.Midnight}, nil
}

// BuildMovesToday is the moves onto a new build since midnight in now's zone,
// each with the part of its held time before midnight left out, and the time
// they held work back together. A move counts towards the day it restarted in.
type BuildMovesToday struct {
	Midnight time.Time
	Moves    []BuildMove
	Total    time.Duration
}

// MovesToday reads the day's moves from the watch log's transitions and the
// merge queues' passes, as BuildMoves reads every move. Every surface that
// says what moves cost a day reads it from here, so the factory health check
// and the factory-flow program manager's reading give the same total.
func MovesToday(transitions []WatchTransition, queues map[string][]MergeQueuePass, now time.Time) BuildMovesToday {
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	today := BuildMovesToday{Midnight: midnight}
	for _, move := range BuildMoves(transitions, queues) {
		if move.Restarted.Before(midnight) {
			continue
		}
		if move.HeldBack.Before(midnight) {
			move.HeldBack = midnight
		}
		today.Moves = append(today.Moves, move)
		today.Total += move.Cost(now)
	}
	return today
}

// queuesAcross is the merge queues whose work a move set aside, sorted, and
// when the last of them was working again; zero where one has not been yet.
// A pass ended for the restart from when the session found the deploy until a
// minute after it restarted — the restart gives the passes still in flight
// half a minute to end — is the restart setting the queue's work aside.
func queuesAcross(move BuildMove, queues map[string][]MergeQueuePass) ([]string, time.Time) {
	from := move.HeldBack
	if !move.Found.IsZero() && move.Found.Before(from) {
		from = move.Found
	}
	until := move.Restarted.Add(time.Minute)
	var held []string
	var moving time.Time
	stillHeld := false
	for queue, passes := range queues {
		setAside := false
		for _, pass := range passes {
			if pass.ForRestart && !pass.At.Before(from) && !pass.At.After(until) {
				setAside = true
				break
			}
		}
		if !setAside {
			continue
		}
		held = append(held, queue)
		var again time.Time
		for _, pass := range passes {
			if pass.Moved != nil && !pass.Moved.Before(move.Restarted) {
				again = *pass.Moved
				break
			}
		}
		if again.IsZero() {
			stillHeld = true
		} else if again.After(moving) {
			moving = again
		}
	}
	sort.Strings(held)
	if stillHeld {
		return held, time.Time{}
	}
	return held, moving
}
