package runinspect

import (
	"context"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Verdict is whether an expected state holds. Unknown is what any check whose
// evidence could not be read says, and it is never met.
type Verdict string

const (
	Met     Verdict = "met"
	NotMet  Verdict = "not met"
	Unknown Verdict = "unknown"
)

// Verification is one expected state checked against one run.
type Verification struct {
	Expect     Expected  `json:"expect"`
	Verdict    Verdict   `json:"verdict"`
	ObservedAt time.Time `json:"observed_at"`
	// Evidence is what was read to decide, one sentence each.
	Evidence []string `json:"evidence"`
}

// Verify checks one run for one expected state. An expected state off the
// closed list answers unknown here as well, though a request naming one is
// refused before it reaches this.
func (i Inspector) Verify(_ context.Context, runID string, expect Expected) Verification {
	now := i.now()
	verification := Verification{Expect: expect, Verdict: Unknown, ObservedAt: now}
	answer := func(verdict Verdict, evidence ...string) Verification {
		verification.Verdict = verdict
		verification.Evidence = append(verification.Evidence, evidence...)
		redactor := execution.NewRedactor(i.RedactValues...)
		for n, line := range verification.Evidence {
			verification.Evidence[n] = redactor.Redact(line)
		}
		return verification
	}
	if !expect.Known() {
		return answer(Unknown, fmt.Sprintf("%q is not an expected state this tool checks", expect))
	}
	state, err := i.Runs.Read(runID)
	if err != nil {
		return answer(Unknown, fmt.Sprintf("the run record could not be read: %v", err))
	}
	status := fmt.Sprintf("the record says the run is %s", state.Status)
	if state.Phase != "" {
		status += fmt.Sprintf(", at %s", state.Phase)
	}
	verification.Evidence = append(verification.Evidence, status)

	switch expect {
	case ExpectWorkerLive:
		reading := i.Runs.Worker(state, now)
		switch reading.Liveness {
		case runstate.WorkerLive:
			return answer(Met, reading.Says)
		case runstate.WorkerAbsent:
			return answer(NotMet, reading.Says)
		}
		return answer(Unknown, reading.Says)
	case ExpectWaitRecorded:
		if wait := WaitOf(state); wait != nil {
			return answer(Met, fmt.Sprintf("it waits on %s, released by %s", wait.Kind, wait.Release))
		}
		return answer(NotMet, "the record names no wait")
	case ExpectReservationReleased:
		reservation := reservationOf(state)
		if reservation.Held {
			return answer(NotMet, reservation.Says)
		}
		return answer(Met, reservation.Says)
	case ExpectContinuationStarted:
		last := lastContinuation(state)
		if last == nil {
			return answer(NotMet, "the record names no continuation")
		}
		if stoppedAt, stopped := latestStopAt(state); stopped && !last.At.After(stoppedAt) {
			return answer(NotMet, fmt.Sprintf("the run last stopped at %s and no continuation has started since; the latest it names, %s, came before that stop",
				stoppedAt.UTC().Format(time.RFC3339), describeContinuation(*last)))
		}
		if last.Pending {
			return answer(Unknown, describeContinuation(*last))
		}
		return answer(Met, describeContinuation(*last))
	case ExpectRepairStarted:
		if len(state.RepairContinuations) == 0 {
			return answer(NotMet, "the record names no repair")
		}
		repair := state.RepairContinuations[len(state.RepairContinuations)-1]
		if stoppedAt, stopped := latestStopAt(state); stopped && !repair.ContinuedAt.After(stoppedAt) {
			return answer(NotMet, fmt.Sprintf("the run last stopped at %s and no repair has started since; the latest repair it names was taken up at %s, before that stop",
				stoppedAt.UTC().Format(time.RFC3339), repair.ContinuedAt.UTC().Format(time.RFC3339)))
		}
		if repair.DispatchPending {
			return answer(Unknown, fmt.Sprintf("a repair of %d attempt(s) was recorded at %s and the pipeline has not yet confirmed taking it up",
				repair.GrantedAttempts, repair.ContinuedAt.UTC().Format(time.RFC3339)))
		}
		return answer(Met, fmt.Sprintf("a repair of %d attempt(s) was taken up at %s", repair.GrantedAttempts, repair.ContinuedAt.UTC().Format(time.RFC3339)))
	case ExpectRerunHoldsItem:
		active, err := i.Runs.Incomplete()
		if err != nil {
			return answer(Unknown, fmt.Sprintf("the runs in flight could not be listed: %v", err))
		}
		stoppedAt, stopped := latestStopAt(state)
		for _, other := range active {
			if other.WorkItemID != state.WorkItemID || other.RunID == state.RunID || other.StartedAt.Before(state.StartedAt) {
				continue
			}
			if stopped && !other.StartedAt.After(stoppedAt) {
				continue
			}
			return answer(Met, fmt.Sprintf("run %s, started at %s, is in flight on %s", other.RunID, other.StartedAt.UTC().Format(time.RFC3339), state.WorkItemID))
		}
		if stopped {
			return answer(NotMet, fmt.Sprintf("the run last stopped at %s and no run started on %s since then is in flight", stoppedAt.UTC().Format(time.RFC3339), state.WorkItemID))
		}
		return answer(NotMet, fmt.Sprintf("no later run is in flight on %s", state.WorkItemID))
	case ExpectUnresolvedHoldRecorded:
		if hold := state.RecoveryHold; hold != nil {
			return answer(Met, fmt.Sprintf("an unresolved hold recorded at %s by request %s: %s, the %s's move, looked at again %s",
				hold.At.UTC().Format(time.RFC3339), hold.RequestID, hold.NextAction, hold.Owner, hold.FollowUp))
		}
		return answer(NotMet, "the record names no unresolved hold")
	case ExpectIntegrationCompleted:
		if state.Integration != nil && state.Integration.TargetCommit != "" {
			return answer(Met, fmt.Sprintf("its change is on %s at %s", state.Integration.TargetBranch, state.Integration.TargetCommit))
		}
		return answer(NotMet, "the record names no completed integration")
	}
	// What remains is recorded by recovery actions this build does not carry
	// out, so it has nothing to read them from.
	return answer(Unknown, fmt.Sprintf("this build records nothing that shows %q; the recovery that records it is built by stopped-run recovery (yoyodyne-ifd.428.99)", expect))
}

// latestStopAt is when the run last stopped, where it has stopped. A repair,
// continuation or re-run is decided on a stop, so the checks that it started
// count only what was taken up after this time: work taken up before it belongs
// to an earlier stop, and the run stopping again since says that work is over.
// It reads the stops the record keeps, and also a stop the record is on now
// that the list does not carry, as a record written before the list was kept.
func latestStopAt(state runstate.State) (time.Time, bool) {
	var at time.Time
	stop, stopped := state.LatestStop()
	if stopped {
		at = stop.StoppedAt
	}
	if state.Status.Terminal() && state.RecordedStopClass() != "" && state.CompletedAt != nil && state.CompletedAt.After(at) {
		at, stopped = *state.CompletedAt, true
	}
	return at, stopped
}

func describeContinuation(c Continuation) string {
	text := fmt.Sprintf("%s at %s", c.Kind, c.At.UTC().Format(time.RFC3339))
	if c.Pending {
		text += ", recorded and not yet taken up by the pipeline"
	}
	return text
}

// CarriedAct is what a carried repair or re-run is checked against: how many
// repairs the run named before the act, and the fresh run a re-run reports it
// started. The harness carries both out while it waits, so by the time the check
// is made the repaired run or the fresh run may already have ended; what is
// checked is that the act took effect on the record, not that a run is still
// going.
type CarriedAct struct {
	RepairsBefore int
	// PendingBefore says the run's latest repair was recorded and not yet taken
	// up before the act, so the act was taking that one up.
	PendingBefore bool
	FreshRun      string
}

// VerifyCarried checks a repair or a re-run the harness has just carried out:
// repair started is a repair the run names beyond those it named before, taken
// up by the pipeline; rerun holds the item is the fresh run's own record naming
// the item, in flight or ended since. Every other expected state is Verify's.
func (i Inspector) VerifyCarried(ctx context.Context, runID string, expect Expected, act CarriedAct) Verification {
	if expect != ExpectRepairStarted && expect != ExpectRerunHoldsItem {
		return i.Verify(ctx, runID, expect)
	}
	verification := Verification{Expect: expect, Verdict: Unknown, ObservedAt: i.now()}
	answer := func(verdict Verdict, evidence ...string) Verification {
		verification.Verdict = verdict
		redactor := execution.NewRedactor(i.RedactValues...)
		for _, line := range evidence {
			verification.Evidence = append(verification.Evidence, redactor.Redact(line))
		}
		return verification
	}
	state, err := i.Runs.Read(runID)
	if err != nil {
		return answer(Unknown, fmt.Sprintf("the run record could not be read: %v", err))
	}
	if expect == ExpectRepairStarted {
		if len(state.RepairContinuations) <= act.RepairsBefore && !act.PendingBefore || len(state.RepairContinuations) == 0 {
			return answer(NotMet, fmt.Sprintf("the record names %d repair(s), as many as before the act", len(state.RepairContinuations)))
		}
		repair := state.RepairContinuations[len(state.RepairContinuations)-1]
		if repair.DispatchPending && !state.Status.Terminal() {
			return answer(Unknown, fmt.Sprintf("a repair of %d attempt(s) was recorded at %s and the pipeline has not yet confirmed taking it up",
				repair.GrantedAttempts, repair.ContinuedAt.UTC().Format(time.RFC3339)))
		}
		return answer(Met, fmt.Sprintf("a repair of %d attempt(s) was taken up at %s; the run is now %s", repair.GrantedAttempts, repair.ContinuedAt.UTC().Format(time.RFC3339), state.Status))
	}
	if act.FreshRun == "" || act.FreshRun == runID {
		return answer(NotMet, "the re-run named no fresh run")
	}
	fresh, err := i.Runs.Read(act.FreshRun)
	if err != nil {
		return answer(Unknown, fmt.Sprintf("the fresh run %s could not be read: %v", act.FreshRun, err))
	}
	if fresh.WorkItemID != state.WorkItemID {
		return answer(NotMet, fmt.Sprintf("the fresh run %s is on %s, not %s", fresh.RunID, fresh.WorkItemID, state.WorkItemID))
	}
	if fresh.Status.InFlight() {
		return answer(Met, fmt.Sprintf("run %s, started at %s, is in flight on %s", fresh.RunID, fresh.StartedAt.UTC().Format(time.RFC3339), fresh.WorkItemID))
	}
	return answer(Met, fmt.Sprintf("run %s, started at %s, held %s and has since ended %s", fresh.RunID, fresh.StartedAt.UTC().Format(time.RFC3339), fresh.WorkItemID, fresh.Status))
}
