package readmodel

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// holdingSessions is a watch log that also says which session holds the
// product's watch, as *runstate.WatchStore does.
type holdingSessions struct {
	fakeSessions
	holder string
	held   bool
	fail   error
}

func (h holdingSessions) Holding() (string, bool, error) { return h.holder, h.held, h.fail }

// A session that died winding down for a move onto a new build, and so never
// wrote its stop, as the November 20 session did: its last line is a wind-down
// whose limit ran out three weeks before the reading.
func diedWindingDown() runstate.WatchTransition {
	since := moment.Add(-21 * 24 * time.Hour)
	return runstate.WatchTransition{SessionID: "watch-e691", State: runstate.WatchWatching, At: since,
		Draining: &runstate.WatchDrain{Since: since, BoundSeconds: 900, Until: since.Add(15 * time.Minute), Hosting: 3}}
}

func drainOverrunCounted(standing Standing) (problems, needs int) {
	for _, problem := range standing.FactoryProblems {
		if problem.Stall != nil && problem.Stall.Reason == ReasonDrainOverrun {
			problems++
		}
	}
	for _, need := range standing.NeedsHuman {
		if need.Stall != nil && need.Stall.Reason == ReasonDrainOverrun {
			needs++
		}
	}
	return problems, needs
}

// A session that never recorded stopping, beside another session that holds the
// watch, is not what stops the work: the live session is. The live session's
// last line is older than the dead one's here, because a session watching with
// nothing new to say writes nothing, so the log's order alone picks the dead one.
func TestAStaleSessionBesideALiveOneIsNotReportedAsStoppingWork(t *testing.T) {
	t.Parallel()
	live := runstate.WatchTransition{SessionID: "watch-8696", State: runstate.WatchWatching, At: moment.Add(-22 * 24 * time.Hour)}
	dead := diedWindingDown()
	log := []runstate.WatchTransition{live, dead}

	// The log alone reads the dead session as stuck past its limit.
	if stall := WhyNothingStarts(Conditions{Sessions: held(log...), Now: moment}); stall.Reason != ReasonDrainOverrun {
		t.Fatalf("without the lock, stall = %+v, want the log alone to read the dead session as stuck", stall)
	}

	standingNow := SessionsAsTheyStand(log, holdingSessions{holder: "watch-8696", held: true})
	if stall := WhyNothingStarts(Conditions{Sessions: held(standingNow...), Now: moment}); stall.Stopped() {
		t.Fatalf("stall = %+v, want the live session read as choosing work", stall)
	}
	if _, over := DrainOverrunOf(standingNow, moment); over {
		t.Fatal("the dead session is still read as stuck past its limit")
	}
	if live := Live(standingNow); len(live) != 1 || live[0].SessionID != "watch-8696" {
		t.Fatalf("live = %+v, want only the session holding the watch", live)
	}
	var stop runstate.WatchTransition
	for _, line := range standingNow {
		if line.SessionID == "watch-e691" && line.State == runstate.WatchStopped {
			stop = line
		}
	}
	if !stop.ProcessGone || !stop.At.Equal(dead.At) || !strings.Contains(stop.Reason, "held by watch-8696, which replaced it") {
		t.Fatalf("stop = %+v, want a stop no session wrote, dated from the dead session's last line, naming the session that replaced it", stop)
	}

	// The standing reading takes the lock's answer for every line it builds.
	sources := quietSources()
	lock := holdingSessions{fakeSessions: fakeSessions{transitions: log}, holder: "watch-8696", held: true}
	sources.Sessions, sources.WatchHolding = lock, lock
	if problems, needs := drainOverrunCounted(ReadStanding(context.Background(), sources)); problems != 0 || needs != 0 {
		t.Fatalf("factory problems %d, attention entries %d, want the dead session in neither", problems, needs)
	}
	// A reading given no way to ask the lock reads the log alone, which is what
	// status did before it was given one.
	sources.WatchHolding = nil
	if problems, _ := drainOverrunCounted(ReadStanding(context.Background(), sources)); problems != 1 {
		t.Fatalf("factory problems %d without the lock, want the log alone read as before", problems)
	}
}

// A session that never recorded stopping, with nothing holding the watch, is
// no session at all: status says plainly that none is running, and names the
// last one and that it never recorded stopping.
func TestAStaleSessionAloneIsReadAsNoSessionRunning(t *testing.T) {
	t.Parallel()
	dead := diedWindingDown()
	standingNow := SessionsAsTheyStand([]runstate.WatchTransition{dead}, holdingSessions{})
	stall := WhyNothingStarts(Conditions{Sessions: held(standingNow...), Now: moment})
	if stall.Reason != ReasonNoWatchSession || !stall.Since.Equal(dead.At) {
		t.Fatalf("stall = %+v, want no watch session running, since the dead session's last line", stall)
	}
	for _, want := range []string{"no watch session is running, so nothing pulls the queue", "the last one, watch-e691, last wrote at " + localMoment(dead.At), "never recorded stopping", "no process holds the product's watch now"} {
		if !strings.Contains(stall.Says, want) {
			t.Fatalf("says = %q, want %q in it", stall.Says, want)
		}
	}
	if word := LastWord(standingNow); !strings.Contains(word, "no watch session is running; the last one, watch-e691") {
		t.Fatalf("last word = %q, want no session running and the last one named", word)
	}

	sources := quietSources()
	lock := holdingSessions{fakeSessions: fakeSessions{transitions: []runstate.WatchTransition{dead}}}
	sources.Sessions, sources.WatchHolding = lock, lock
	if problems, needs := drainOverrunCounted(ReadStanding(context.Background(), sources)); problems != 0 || needs != 0 {
		t.Fatalf("factory problems %d, attention entries %d, want the dead session in neither", problems, needs)
	}
}

// A session that really is past its limit for winding down, and still holds
// the watch, is still reported, naming it.
func TestASessionReallyPastItsLimitIsStillReported(t *testing.T) {
	t.Parallel()
	stuck := diedWindingDown()
	older := runstate.WatchTransition{SessionID: "watch-0a1b", State: runstate.WatchWatching, At: stuck.At.Add(-time.Hour)}
	log := []runstate.WatchTransition{older, stuck}
	standingNow := SessionsAsTheyStand(log, holdingSessions{holder: "watch-e691", held: true})
	stall := WhyNothingStarts(Conditions{Sessions: held(standingNow...), Now: moment})
	if stall.Reason != ReasonDrainOverrun || !strings.Contains(stall.Says, "the watch session watch-e691 has been past its limit for winding down") {
		t.Fatalf("stall = %+v, want the session holding the watch named as stuck past its limit", stall)
	}
	if live := Live(standingNow); len(live) != 1 || live[0].SessionID != "watch-e691" {
		t.Fatalf("live = %+v, want the older session that never stopped read as gone", live)
	}

	sources := quietSources()
	lock := holdingSessions{fakeSessions: fakeSessions{transitions: log}, holder: "watch-e691", held: true}
	sources.Sessions, sources.WatchHolding = lock, lock
	if problems, needs := drainOverrunCounted(ReadStanding(context.Background(), sources)); problems != 1 || needs != 1 {
		t.Fatalf("factory problems %d, attention entries %d, want the stuck session in each once", problems, needs)
	}
}

// Where the lock cannot be asked, or its holder has not written its first line
// yet, the log is read as it stands rather than guessed at.
func TestTheLogStandsWhereTheLockCannotSettleIt(t *testing.T) {
	t.Parallel()
	log := []runstate.WatchTransition{diedWindingDown()}
	for name, holding := range map[string]WatchHolding{
		"lock unreadable":       holdingSessions{fail: errors.New("lock refused")},
		"holder names nobody":   holdingSessions{held: true},
		"holder has not spoken": holdingSessions{holder: "watch-new1", held: true},
		"no lock to ask at all": nil,
	} {
		if got := SessionsAsTheyStand(log, holding); len(got) != len(log) {
			t.Fatalf("%s: log = %+v, want it unchanged", name, got)
		}
	}
}

// An idle session is named, so a reader knows which one is watching.
func TestAnIdleSessionIsNamed(t *testing.T) {
	t.Parallel()
	idle := runstate.WatchTransition{SessionID: "watch-8696", State: runstate.WatchIdle, At: moment.Add(-time.Minute)}
	stall := WhyNothingStarts(Conditions{Sessions: held(idle), Now: moment})
	if stall.Reason != ReasonSessionIdle || !strings.Contains(stall.Says, "the watch session watch-8696 has found nothing it can start") {
		t.Fatalf("stall = %+v, want the idle session named", stall)
	}
}
