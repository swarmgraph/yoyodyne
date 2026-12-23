package runrecover

// The harness as the one acting through run.recover, on its own, while the
// development manager is unavailable (docs/designs/forward-progress.md, point
// 4). Which act it takes on a stop, and the bounds on it, are decided by
// runstate.ChooseHarnessAct; this is the recovery tool holding the act to the
// same checks her own request passes, plus these:
//
//   - only a continue, a finish of the merge, or a hold owned by her that keeps
//     the stop on her list is accepted;
//   - a continue of a run that has ended is accepted only from the harness, and
//     only where its stop is outside the work and the record still keeps its
//     change and the step it stopped at (runstate.HarnessContinuable); her own
//     continue of a run that has ended stays refused;
//   - nothing is recorded as a decision on the stop.
//
// Every act is recorded on the run with the harness named and the time she
// became unavailable (runstate.HarnessActing), bound to the observation the
// request names, which is refused past health.MaxAge as hers is, and checked
// afterwards with run.verify (VerifyHarnessAct), whose answer is written
// through the run store's narrow update (runstate.RecordHarnessVerified).

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runinspect"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// harnessRefusal says why the harness may not send this request on its own, or
// nothing where it may.
func harnessRefusal(requester Requester, request Request) string {
	switch {
	case requester.Harness.Since.IsZero():
		return "the harness acts on its own only while the development manager is unavailable, and this request names no time she became so"
	case !slices.Contains(runstate.HarnessActions, request.Action):
		return fmt.Sprintf("the harness never takes a %s on its own: it is a judgment, and waits for the development manager", request.Action)
	case request.Action == runstate.RecoverHold && ownership.MoverOf(request.Hold.Owner) != ownership.MoverDevelopmentManager:
		return fmt.Sprintf("a hold the harness records on its own is owned by the development manager, so the stop stays on her list; this one names %s", request.Hold.Owner)
	}
	return ""
}

// harnessContinue is the harness's continue of a run that has ended: the run
// is recorded to be taken up again at the step on record, with its change,
// spending and granting no repair attempt, as the harness's continue of a run
// whose AI session went silent is.
func (r Recoverer) harnessContinue(ctx context.Context, state runstate.State, request Request, listed bool) (runstate.State, effect) {
	notAllowed := func(says, next string) (runstate.State, effect) {
		return state, effect{refusal: RefusedNotAllowed, says: says, owner: ownership.MoverDevelopmentManager, next: next}
	}
	if !listed {
		return notAllowed(fmt.Sprintf("the harness continues an ended run only on the stop on the development manager's list, and this request names no stop of run %s", state.RunID), "")
	}
	if why := runstate.HarnessContinuable(state); why != "" {
		return notAllowed(why+"; nothing was changed", "record a hold owned by the development manager that keeps the stop on her list")
	}
	if r.SameAct != nil {
		if err := r.SameAct(state, runstate.RecoverContinue); err != nil {
			return state, effect{refusal: RefusedSameActTwice, says: err.Error() + "; nothing was changed", owner: ownership.MoverDevelopmentManager,
				next: "record a hold owned by the development manager that keeps the stop on her list"}
		}
	}
	blockers, refusal := r.blockers(ctx, state)
	if refusal != nil {
		return state, *refusal
	}
	if len(blockers) > 0 {
		return notAllowed(fmt.Sprintf("%s still waits on unfinished work (%s), so a continued run would only stop again before it did anything", state.WorkItemID, strings.Join(blockers, ", ")),
			"record a hold owned by the development manager that keeps the stop on her list")
	}
	next := state
	stop, _ := state.LatestStop()
	next.RecoveryContinuation = &runstate.RecoveryContinuation{RequestID: request.ID, Action: runstate.RecoverContinue, Reason: request.Reason, RequestedAt: r.now()}
	next.RecoveryHold = nil
	return next, effect{applied: fmt.Sprintf("run %s is recorded to be continued by the harness at its %s step, with its change, spending and granting no repair attempt; the harness takes it up as it takes up a run whose AI session went silent", state.RunID, nonEmpty(string(stop.Step)))}
}

// HarnessVerify is the expected state run.verify checks an act of the
// harness's own against.
func HarnessVerify(action runstate.RecoveryAction) runinspect.Expected {
	_, _, expect := followUp(runstate.State{}, action)
	return expect
}

// VerifyHarnessAct checks an act the harness took on its own with run.verify
// and writes the answer onto the act's entry, so the
// development manager's next completed pass lists it with its check result.
// It answers the verification it wrote, or unknown where it could not check or
// write.
func (r Recoverer) VerifyHarnessAct(ctx context.Context, runID, requestID string) runinspect.Verification {
	unknown := runinspect.Verification{Verdict: runinspect.Unknown, ObservedAt: r.now()}
	if r.Verify == nil {
		unknown.Evidence = []string{"nothing is wired to check the act with run.verify"}
		return unknown
	}
	state, err := r.Runs.Read(runID)
	if err != nil {
		unknown.Evidence = []string{fmt.Sprintf("run %s could not be read: %v", runID, err)}
		return unknown
	}
	entry, found := state.RecoveryRequest(requestID)
	if !found || entry.Harness == nil {
		unknown.Evidence = []string{fmt.Sprintf("run %s records no act of the harness's own under request %s", runID, requestID)}
		return unknown
	}
	verification := r.Verify(ctx, runID, HarnessVerify(entry.Action), runinspect.CarriedAct{})
	writer, ok := r.Runs.(entryWriter)
	if !ok {
		verification.Evidence = append(verification.Evidence, "the run store wired here cannot record the answer")
		return verification
	}
	verified := oneline.Bound(fmt.Sprintf("%s: %s", verification.Expect, verification.Verdict), MaxTextBytes)
	if _, err := writer.Update(ctx, runID, runstate.RecordHarnessVerified{RequestID: requestID, Verified: verified}); err != nil {
		verification.Evidence = append(verification.Evidence, fmt.Sprintf("the answer could not be written onto run %s: %v", runID, err))
	}
	return verification
}

// harnessRole is the role a request of the harness's own is recorded under: the
// development manager, whose list the stop is on.
const harnessRole = domain.RoleDevelopmentManager
