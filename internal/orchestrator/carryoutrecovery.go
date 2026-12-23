package orchestrator

// Carrying a repair or a re-run out through run.recover.
//
// Step 4 of docs/designs/stopped-runs-design.md has one carrier for every
// decision on the development manager's list, so the carry-out does not fire a
// repair or a re-run on a path of its own: it hands each to the recovery tool
// (runrecover.Recoverer.CarryOut), which records it on the run under the run's
// lease before the act and its result after, answers a repeat from that record,
// leaves alone a run whose worker is live or may be, and checks an act that was
// taken with run.verify. The act it is handed is the carry-out's own repair or
// re-run, with every check those actions already make.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runinspect"
	"github.com/mason-bryant/yoyodyne/internal/runrecover"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// CarryOutRecovery is run.recover's carrying of one decision. It is satisfied by
// runrecover.Recoverer.
type CarryOutRecovery interface {
	CarryOut(ctx context.Context, carry runrecover.Carry, act runrecover.Act) runrecover.CarryResult
}

// recovery is the recovery tool the carry-out carries decisions through: the
// one wired, or one over the carry-out's own run store.
func (c CarryOut) recovery() (CarryOutRecovery, error) {
	if c.Recovery != nil {
		return c.Recovery, nil
	}
	store, ok := c.Runs.(*runstate.Store)
	if !ok {
		return nil, errors.New("nothing is wired to this harness to carry a decision out through run.recover")
	}
	return RecoveryCarrier(store, c.Reruns, c.now), nil
}

// RecoveryCarrier is the recovery tool over a run store, as the work session
// carries decisions through it: its checks are run.verify's, and a re-run whose
// result was not recorded is settled from the re-run claims.
func RecoveryCarrier(store *runstate.Store, claims CarryOutReruns, now func() time.Time) runrecover.Recoverer {
	inspector := runinspect.Inspector{Runs: store, Now: now}
	recoverer := runrecover.Recoverer{Runs: store, Verify: inspector.VerifyCarried, Now: now}
	// A follow-up store that cannot be opened keeps no wait for an unknown
	// result; the carry-out then says so beside the unknown result.
	if waits, err := store.FollowUps(); err == nil {
		recoverer.Waits = waits
	}
	if claims != nil {
		recoverer.RerunClaims = claims
	}
	return recoverer
}

// throughRecovery carries one repair or re-run out through run.recover, with act
// as the act. What the act itself came to is reported as it always was; what
// run.recover recorded and checked is added beside it.
func (c CarryOut) throughRecovery(ctx context.Context, task CarryOutTask, carried CarriedOut, standing runstate.StandingStopDecision, action runstate.RecoveryAction,
	act func(context.Context, CarryOutTask, CarriedOut) (CarriedOut, Outcome, error)) (CarriedOut, Outcome, error) {
	recovery, err := c.recovery()
	if err != nil {
		return c.stopped(ctx, task, carried, runstate.TriageGateHarness, false, err.Error(), "a harness wired to carry decisions out through run.recover"), Outcome{}, nil
	}
	decidedAt := task.DecidedAt
	if decidedAt.IsZero() {
		decidedAt = standing.Decision.DecidedAt
	}
	var (
		account CarriedOut
		outcome Outcome
		actErr  error
	)
	result := recovery.CarryOut(ctx, runrecover.Carry{Run: task.RunID, Action: action, DecidedAt: decidedAt, Attempts: standing.Decision.Attempts, Reason: standing.Decision.Reason},
		func(ctx context.Context) runrecover.Acted {
			account, outcome, actErr = act(ctx, task, carried)
			acted := runrecover.Acted{Taken: account.Carried, Granted: account.Granted, Says: actedSays(task, account, actErr)}
			if action == runstate.RecoverRerun {
				acted.FreshRun = outcome.RunID
			}
			return acted
		})
	if result.Acted {
		account.Recovery = result.Says
		return account, outcome, actErr
	}
	carried.Recovery = result.Says
	if result.Repeat {
		// Already carried out and recorded so: nothing is done again, and nothing
		// is written onto the item's record, because nothing was refused.
		carried.Problem = result.Says
		return carried, Outcome{}, nil
	}
	// Refused before the act. A worker that may be live, or a run record that
	// could not be written, clears without anybody deciding anything.
	waiting := result.Refusal == runrecover.RefusedWorkerPresent || result.Outcome == runrecover.Unknown ||
		result.Refusal == runrecover.RefusedUnreadable || result.Refusal == runrecover.RefusedNotWritten
	clears := strings.TrimSpace(result.Next)
	if clears == "" {
		clears = "the development manager recording another decision"
	}
	refusal := "run.recover did not carry it out: " + result.Says
	// A worker that is live is waited on for a few tries, because one holding
	// the run's lease for a moment is usual; one still there try after try is
	// a run nothing is going to end by itself, and the decision is refused on
	// the entry, handed back to the development manager.
	if result.Refusal == runrecover.RefusedWorkerPresent {
		if tries := c.workerPresentTries(task); tries >= MaxWorkerPresentTries {
			waiting = false
			refusal = fmt.Sprintf("a worker of run %s was live or might have been on %d tries in a row, so the %s was not carried out beside it and is handed back as refused. %s", task.RunID, tries, task.Decision, refusal)
			clears = workerPresentRefusedClears
		}
	}
	return c.stopped(ctx, task, carried, runstate.TriageGateHarness, waiting, refusal, clears), Outcome{}, nil
}

// MaxWorkerPresentTries bounds the tries in a row a decision is carried again
// while a worker of its run is live or might be. Step 4 of the stopped runs
// design lists a live or uncertain worker among the reasons a decision is
// refused; the first tries wait instead, because a lease held for a moment by
// another process clears by itself.
const MaxWorkerPresentTries = 3

// workerPresentRefusedClears is what clears a decision refused because a worker
// of its run stayed live.
const workerPresentRefusedClears = "the run's worker ending, or the development manager recording another decision; the harness tries this one again at its paced interval"

// workerPresentTries is how many tries in a row this one makes that found a
// worker of the run live, counted from the waiting finding standing about the
// same decision. A record that cannot be read counts this as the first try.
func (c CarryOut) workerPresentTries(task CarryOutTask) int {
	counters, err := c.Decisions.Counters(task.WorkItemID)
	if err != nil {
		return 1
	}
	prior, found := counters.CarryOutOf(task.RunID)
	if !found || !prior.Waiting || prior.Cause != "" || prior.SlowTracker > 0 || !prior.AboutDecision(task.Decision, task.DecidedAt) ||
		!strings.Contains(prior.Refusal, "run.recover did not carry it out") {
		return 1
	}
	return prior.Attempts + 1
}

// actedSays is what the act came to, for the run's record of the carry-out.
func actedSays(task CarryOutTask, account CarriedOut, err error) string {
	switch {
	case account.Carried && account.Granted > 0:
		return fmt.Sprintf("the %s of run %s was carried out, adding %d repair attempt(s)", task.Decision, task.RunID, account.Granted)
	case account.Carried:
		return fmt.Sprintf("the %s of run %s was carried out", task.Decision, task.RunID)
	case account.Problem != "":
		return account.Problem
	case err != nil:
		return err.Error()
	}
	return fmt.Sprintf("the %s of run %s started nothing", task.Decision, task.RunID)
}
