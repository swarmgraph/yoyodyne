package orchestrator

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// replacingDecisions is the item's triage record with a decision recorded about
// the stopped run just before the re-run takes the item's triage lock: after the
// re-run has read its decision and before it claims, which is the moment a
// replacement used to slip through.
type replacingDecisions struct {
	RerunDecisions
	replace func()
	locks   int
}

func (d *replacingDecisions) LockCounters(ctx context.Context, workItemID string) (runstate.TriageCounters, func(), error) {
	d.locks++
	if d.replace != nil {
		d.replace()
		d.replace = nil
	}
	return d.RerunDecisions.LockCounters(ctx, workItemID)
}

// replaceWithWait records a wait on other work about the stopped run, which
// replaces the re-run decided about it.
func replaceWithWait(t *testing.T, runs *runstate.Store, at time.Time) {
	t.Helper()
	waited := triageDecided(runstate.TriageDecisionWait, docketedRunID)
	waited.WaitsOn = "yoyodyne-ifd.428.99.31"
	if _, err := runs.RecordTriageDecision(context.Background(), docketedItem, waited, at); err != nil {
		t.Fatalf("RecordTriageDecision() error = %v", err)
	}
}

// A re-run decision replaced at the moment its re-run starts starts nothing: the
// re-run confirms under the item's triage lock that its decision still stands,
// finds the replacement, and claims nothing. The replacement gave the re-run's
// allowance back once, and nothing gives it back again.
func TestAReRunDecisionReplacedAsItsRunStartsStartsNothing(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, stoppedState())
	decisions := &replacingDecisions{
		RerunDecisions: harness.runs.Triage(),
		replace:        func() { replaceWithWait(t, harness.runs, docketedNow.Add(time.Hour)) },
	}
	rerunner := harness.rerunner()
	rerunner.Decisions = decisions

	result, err := rerunner.Rerun(context.Background(), rerunRequest())
	if err == nil {
		t.Fatal("Rerun() error = nil, want the replaced decision refused")
	}
	if cause := carryOutCause(err); cause != triage.CarryOutDecisionSuperseded {
		t.Fatalf("cause = %q (%v), want the decision recorded as superseded", cause, err)
	}
	if decisions.locks != 1 {
		t.Fatalf("triage lock taken %d time(s), want once before the claim", decisions.locks)
	}
	if result.Started || len(harness.started) != 0 {
		t.Fatalf("started = %t / %#v, want no run started on a replaced decision", result.Started, harness.started)
	}
	if _, claimed, err := harness.reruns.Find(triage.Key(triage.ClassStoppedRun, docketedRunID)); err != nil || claimed {
		t.Fatalf("claimed = %t, error = %v, want no re-run claimed and none given back", claimed, err)
	}

	counters, err := harness.runs.Triage().Counters(docketedItem)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if counters.Reruns != 0 {
		t.Fatalf("re-runs = %d, want the replaced re-run's one allowance given back exactly once", counters.Reruns)
	}
	standing, _ := counters.DecisionOf(docketedRunID)
	if standing.Decision != runstate.TriageDecisionWait || standing.Replaces == nil ||
		standing.Replaces.Allowance != runstate.RerunAllowanceGivenBack {
		t.Fatalf("standing = %#v, want the wait naming the re-run it replaced and its allowance given back", standing)
	}

	// With the allowance back, the re-run decided again spends one and is not
	// refused by the cap of one: it was given back once, not twice and not never.
	again, err := harness.runs.Triage().RecordRerun(context.Background(), docketedItem,
		triageDecided(runstate.TriageDecisionRerun, docketedRunID), docketedNow.Add(2*time.Hour), rerunCaps)
	if err != nil || again.Reruns != 1 {
		t.Fatalf("RecordRerun() = %d re-run(s), %v; want the re-run decided again within the cap", again.Reruns, err)
	}
}

// A re-run decided again in place of the one being carried out is a different
// decision, and the carry-out that read the first starts nothing; the next one
// carries out the decision that stands.
func TestAReRunDecidedAgainAsItsRunStartsLeavesTheNewDecisionToCarryOut(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, stoppedState())
	rerunner := harness.rerunner()
	rerunner.Decisions = &replacingDecisions{
		RerunDecisions: harness.runs.Triage(),
		replace: func() {
			if _, err := harness.runs.Triage().RecordRerun(context.Background(), docketedItem,
				triageDecided(runstate.TriageDecisionRerun, docketedRunID), docketedNow.Add(time.Hour), rerunCaps); err != nil {
				t.Fatalf("RecordRerun() error = %v", err)
			}
		},
	}

	if _, err := rerunner.Rerun(context.Background(), rerunRequest()); carryOutCause(err) != triage.CarryOutDecisionSuperseded {
		t.Fatalf("Rerun() error = %v, want the earlier decision refused as superseded", err)
	}
	if len(harness.started) != 0 {
		t.Fatalf("started = %#v, want nothing started on the decision that was replaced", harness.started)
	}

	result, err := rerunner.Rerun(context.Background(), rerunRequest())
	if err != nil || !result.Started || len(harness.started) != 1 {
		t.Fatalf("Rerun() = started %t, %v; want the decision that stands carried out", result.Started, err)
	}
	counters, err := harness.runs.Triage().Counters(docketedItem)
	if err != nil || counters.Reruns != 1 {
		t.Fatalf("re-runs = %d, %v; want one re-run spent for the one run started", counters.Reruns, err)
	}
}

// A decision recorded once the re-run has claimed finds the claim and leaves the
// allowance spent, because the re-run it replaces did start.
func TestADecisionRecordedAfterTheReRunClaimedKeepsTheAllowanceSpent(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, stoppedState())
	rerunner := harness.rerunner()
	start := rerunner.Start
	rerunner.Start = func(ctx context.Context, workItemID string, selection runstate.Selection) (Outcome, error) {
		replaceWithWait(t, harness.runs, docketedNow.Add(time.Hour))
		return start(ctx, workItemID, selection)
	}

	result, err := rerunner.Rerun(context.Background(), rerunRequest())
	if err != nil || !result.Started || len(harness.started) != 1 {
		t.Fatalf("Rerun() = started %t, %v; want the re-run started", result.Started, err)
	}
	counters, err := harness.runs.Triage().Counters(docketedItem)
	if err != nil {
		t.Fatalf("Counters() error = %v", err)
	}
	if standing, _ := counters.DecisionOf(docketedRunID); counters.Reruns != 1 || standing.Replaces != nil {
		t.Fatalf("re-runs = %d, replaces = %#v; want the started re-run's allowance kept", counters.Reruns, standing.Replaces)
	}
}

// signallingDecisions is the item's triage record that says, once, when the
// re-run is about to take the item's triage lock, without holding the re-run
// back: whatever waits on the signal then contends for the lock with it.
type signallingDecisions struct {
	RerunDecisions
	once     sync.Once
	locking  chan struct{}
	lockings atomic.Int32
}

func (d *signallingDecisions) LockCounters(ctx context.Context, workItemID string) (runstate.TriageCounters, func(), error) {
	d.lockings.Add(1)
	d.once.Do(func() { close(d.locking) })
	return d.RerunDecisions.LockCounters(ctx, workItemID)
}

// A re-run starting and a wait replacing its decision, run at the same moment,
// end in exactly one of two ways however they interleave: the run starts and its
// re-run stays spent, or nothing starts and the re-run is given back once. A run
// that starts with its re-run given back would let the item run once more than
// its cap allows.
//
// Half the rounds start both together, so the wait can land before the re-run
// reads its decision, while it reads, or after it claims. The other half release
// the wait just as the re-run goes for the item's triage lock, so the two contend
// for that lock directly, which is the moment the claim and the give-back used to
// be able to cross. The rounds are many so that make race sees each order.
func TestAReRunStartingWhileItsDecisionIsReplacedEitherRunsOrGivesItsReRunBack(t *testing.T) {
	t.Parallel()

	const rounds = 32
	var started, refused int
	for round := 0; round < rounds; round++ {
		atLock := round%2 == 1
		harness := newRerunHarness(t, stoppedState())
		decisions := &signallingDecisions{RerunDecisions: harness.runs.Triage(), locking: make(chan struct{})}
		rerunner := harness.rerunner()
		rerunner.Decisions = decisions

		begin := make(chan struct{})
		var wg sync.WaitGroup
		var rerunErr, waitErr error
		var result RerunResult
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-begin
			result, rerunErr = rerunner.Rerun(context.Background(), rerunRequest())
		}()
		go func() {
			defer wg.Done()
			<-begin
			if atLock {
				<-decisions.locking
			}
			waited := triageDecided(runstate.TriageDecisionWait, docketedRunID)
			waited.WaitsOn = "yoyodyne-ifd.428.99.31"
			_, waitErr = harness.runs.RecordTriageDecision(context.Background(), docketedItem, waited, docketedNow.Add(time.Hour))
		}()
		close(begin)
		wg.Wait()

		if waitErr != nil {
			t.Fatalf("round %d: RecordTriageDecision() error = %v", round, waitErr)
		}
		if atLock && decisions.lockings.Load() == 0 {
			t.Fatalf("round %d: the re-run never went for the triage lock, so the wait was never released", round)
		}
		counters, err := harness.runs.Triage().Counters(docketedItem)
		if err != nil {
			t.Fatalf("round %d: Counters() error = %v", round, err)
		}
		standing, _ := counters.DecisionOf(docketedRunID)
		if standing.Decision != runstate.TriageDecisionWait {
			t.Fatalf("round %d: standing = %q, want the wait recorded whichever came first", round, standing.Decision)
		}
		rerun, claimed, err := harness.reruns.Find(triage.Key(triage.ClassStoppedRun, docketedRunID))
		if err != nil {
			t.Fatalf("round %d: Find() error = %v", round, err)
		}
		ran := result.Started || len(harness.started) != 0

		if ran {
			started++
			if rerunErr != nil || len(harness.started) != 1 {
				t.Fatalf("round %d: started %d run(s), error = %v; want one run and no error", round, len(harness.started), rerunErr)
			}
			if !claimed || rerun.GivenBack != nil {
				t.Fatalf("round %d: a run started with claimed = %t, given back = %#v; want its re-run claimed and kept", round, claimed, rerun.GivenBack)
			}
			if counters.Reruns != 1 || standing.Replaces != nil {
				t.Fatalf("round %d: a run started with re-runs = %d, replaces = %#v; want its re-run spent and nothing given back", round, counters.Reruns, standing.Replaces)
			}
			continue
		}
		refused++
		if cause := carryOutCause(rerunErr); cause != triage.CarryOutDecisionSuperseded {
			t.Fatalf("round %d: nothing started, cause = %q (%v); want the re-run refused as superseded", round, cause, rerunErr)
		}
		if claimed {
			t.Fatalf("round %d: nothing started but the stoppage's re-run was claimed: %#v", round, rerun)
		}
		if counters.Reruns != 0 || standing.Replaces == nil || standing.Replaces.Allowance != runstate.RerunAllowanceGivenBack {
			t.Fatalf("round %d: nothing started with re-runs = %d, replaces = %#v; want the re-run given back exactly once", round, counters.Reruns, standing.Replaces)
		}
	}
	t.Logf("%d of %d rounds started the run and kept the re-run spent; %d started nothing and gave it back", started, rounds, refused)
}

// A decision nothing replaced is carried out as before: the lock is taken once,
// the claim is taken under it, and the run starts.
func TestAReRunDecisionUnchangedAsItsRunStartsStartsTheRun(t *testing.T) {
	t.Parallel()

	harness := newRerunHarness(t, stoppedState())
	decisions := &replacingDecisions{RerunDecisions: harness.runs.Triage()}
	rerunner := harness.rerunner()
	rerunner.Decisions = decisions

	result, err := rerunner.Rerun(context.Background(), rerunRequest())
	if err != nil {
		t.Fatalf("Rerun() error = %v", err)
	}
	if decisions.locks != 1 || !result.Started || len(harness.started) != 1 || harness.started[0].workItemID != docketedItem {
		t.Fatalf("locks = %d, started = %t / %#v; want the decision confirmed once and the item run", decisions.locks, result.Started, harness.started)
	}
	if _, claimed, err := harness.reruns.Find(triage.Key(triage.ClassStoppedRun, docketedRunID)); err != nil || !claimed {
		t.Fatalf("claimed = %t, error = %v, want the stoppage's re-run claimed", claimed, err)
	}
	counters, err := harness.runs.Triage().Counters(docketedItem)
	if err != nil || counters.Reruns != 1 {
		t.Fatalf("re-runs = %d, %v; want the one re-run spent", counters.Reruns, err)
	}
}
