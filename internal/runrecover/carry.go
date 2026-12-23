package runrecover

// Carrying out a decision on the development manager's list through run.recover.
//
// Step 4 of docs/designs/stopped-runs-design.md has one carrier: a decision on
// the list is carried out through run.recover and nothing else. A repair and a
// re-run are each a run of the pipeline, so the work session carries them out
// rather than the conversation that decided them; this is the part of
// run.recover the work session calls to do it (internal/orchestrator's
// carryout.go). It holds every carry-out to the design's rules for a request:
//
//   - The carry-out is recorded on the run under the run's lease before the act,
//     and its result after, as an entry of the run's recovery requests
//     (runstate.RecoveryCarrying, then applied or refused).
//   - Its identifier is made from the decision, so the same decision carried
//     again is the same request: one whose act was taken is answered from the
//     record and acts no second time. A refused one changed nothing and may be
//     carried again.
//   - A run another process holds is never acted on, and neither is a run still
//     recorded in flight, whose worker may be live: a repair and a re-run answer
//     a run that has ended.
//   - An act that was taken is checked with run.verify's expected state: a repair
//     started, or a re-run holding the item.
//   - A repair adds no more attempts than the decision granted.
//   - A carry-out whose record could not be read back is unknown, and leaves on
//     the run the wait unknownwait.go describes; nothing acts on the run while
//     that wait is open.
//
// The act itself is handed in by the caller, because it is the orchestrator's:
// the repair loop's re-entry and the fresh run's start, with every check those
// actions already make.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runinspect"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Carry is one decision from the development manager's list that the harness
// carries out.
type Carry struct {
	Run    string
	Action runstate.RecoveryAction
	// DecidedAt is when she recorded the decision, which with the run and the
	// action names it: a later decision of the same kind is another request.
	DecidedAt time.Time
	// Attempts is what a repair decision granted; zero where the record kept
	// none, as for a repair recorded before grants were kept.
	Attempts int
	Reason   string
}

// RequestID is the identifier the carry-out is recorded under, made from the
// decision so that carrying the same decision again is a repeat.
func (c Carry) RequestID() string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%s", c.Run, c.Action, c.DecidedAt.UTC().Format(time.RFC3339Nano))))
	return "carry-" + string(c.Action) + "-" + hex.EncodeToString(sum[:8])
}

func (c Carry) digest() string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%s\x00%d", c.Run, c.Action, c.DecidedAt.UTC().Format(time.RFC3339Nano), c.Attempts)))
	return hex.EncodeToString(sum[:])
}

// Acted is what the caller's act came to.
type Acted struct {
	// Taken says the act took effect: the repair loop was re-entered, or the
	// fresh run started and held the item. False means nothing changed.
	Taken bool
	Says  string
	// Granted is the repair attempts the act added; FreshRun the run a re-run
	// started.
	Granted  int
	FreshRun string
}

// Act carries the decision out. It is called at most once per Carry call, and
// only after the carry-out is recorded on the run.
type Act func(ctx context.Context) Acted

// CarryResult is the request's answer, whether the act was called, and the
// check of an act that was taken.
type CarryResult struct {
	Result
	Acted        bool                     `json:"acted"`
	Verification *runinspect.Verification `json:"verification,omitempty"`
}

// expectedOf is the run.verify expected state that checks each carried action.
var expectedOf = map[runstate.RecoveryAction]runinspect.Expected{
	runstate.RecoverRepair: runinspect.ExpectRepairStarted,
	runstate.RecoverRerun:  runinspect.ExpectRerunHoldsItem,
}

// CarryOut records the decision on the run, carries it out through act, records
// what it came to, and checks it. It never fails: what went wrong is in the
// result.
func (r Recoverer) CarryOut(ctx context.Context, carry Carry, act Act) CarryResult {
	id := carry.RequestID()
	result := CarryResult{Result: Result{Request: id, Run: carry.Run, Action: carry.Action, At: r.now(), NextOwner: ownership.MoverDevelopmentManager}}
	refuse := func(why Refusal, says, next string) CarryResult {
		result.Outcome, result.Refusal, result.Says, result.Next = Refused, why, says, next
		return result
	}
	expect, carried := expectedOf[carry.Action]
	if !carried {
		return refuse(RefusedNotAllowed, fmt.Sprintf("the harness carries out a repair or a re-run through run.recover, not %q", carry.Action), "")
	}
	if !plainIdentifier(carry.Run) || carry.DecidedAt.IsZero() {
		return refuse(RefusedNotAllowed, "a carry-out names the run and when the decision was recorded", "")
	}
	digest := carry.digest()
	// An earlier carry-out on this run whose result was unknown left a wait,
	// and nothing acts on the run until its record has been read again.
	if says, open := r.openUnknownWait(carry.Run); open {
		result.Outcome, result.Says = Unknown, says+"; the "+string(carry.Action)+" was not carried out"
		result.Next = "the decision stands, and is carried out once the run's record has been read again and the wait has ended"
		return result
	}

	state, lease, err := r.Runs.AdoptRun(ctx, carry.Run)
	if errors.Is(err, fs.ErrNotExist) {
		// A run with no record has nothing to record a carry-out on, and nothing
		// for the act to change: the act is asked only for its own refusal of it,
		// which names what applies instead.
		result.Acted = true
		acted := act(ctx)
		if acted.Taken {
			result.Outcome, result.Says = Unknown, fmt.Sprintf("run %s has no record, and the %s reported carrying it out anyway: %s", carry.Run, carry.Action, acted.Says)
			return result
		}
		return refuse(RefusedNotAllowed, nonEmptySays(acted.Says, fmt.Sprintf("run %s has no record", carry.Run)), "")
	}
	if err != nil {
		if errors.Is(err, runstate.ErrRunHeld) {
			result.NextOwner = ownership.MoverHarness
			return refuse(RefusedWorkerPresent, fmt.Sprintf("another process holds run %s's lease, so its worker is live or is being taken up; the %s was not carried out beside it", carry.Run, carry.Action),
				"the decision stands, and is carried out once nothing holds the run")
		}
		return refuse(RefusedUnreadable, fmt.Sprintf("run %s could not be taken up to record the %s on: %v", carry.Run, carry.Action, err), "the decision stands, and is tried again")
	}
	if prior, found := state.RecoveryRequest(id); found {
		if prior.Digest != digest {
			lease.Release()
			return refuse(RefusedIdentifierReused, fmt.Sprintf("the %s decided on run %s at %s was already recorded with other content", carry.Action, carry.Run, carry.DecidedAt.UTC().Format(time.RFC3339)), "")
		}
		switch prior.Outcome {
		case runstate.RecoveryApplied, runstate.RecoveryPending:
			lease.Release()
			return r.carriedRepeat(ctx, result, state, prior, expect)
		case runstate.RecoveryCarrying:
			// A process recorded this before its act and never recorded the
			// result. What the act would have changed is on the run's records, so
			// they settle it: an act found there is applied and not taken again.
			if verification := r.verifyCarried(ctx, carry.Run, expect, runinspect.CarriedAct{RepairsBefore: repairsBefore(state, prior), FreshRun: r.freshRunSince(state, prior)}); verification.Verdict == runinspect.Met {
				settled := settled(prior, runstate.RecoveryApplied, "found carried out on the run's records after the process carrying it stopped before recording its result", r.now())
				repeat := r.carriedRepeat(ctx, result, state, settled, expect)
				// A mark that cannot be written leaves the entry carrying for the next
				// carry-out to settle the same way, which acts no more than this did.
				if _, err := r.writeEntry(ctx, carry.Run, settled); err != nil {
					repeat.Says += fmt.Sprintf("; marking it applied on the run could not be written (%v), so the next carry-out settles it the same way", err)
				}
				lease.Release()
				return repeat
			}
		}
	}
	// A repair and a re-run answer a run that has ended. One still recorded in
	// flight is one whose worker may be live, even with no process holding it
	// now: the sweep settles such a run first.
	if !state.Status.Terminal() && !interruptedRepair(state, carry.Action) {
		lease.Release()
		result.NextOwner = ownership.MoverHarness
		return refuse(RefusedWorkerPresent, fmt.Sprintf("run %s is recorded %s, so its worker may still be live; a %s is carried out only on a run that has ended", carry.Run, state.Status, carry.Action),
			"the decision stands, and is carried out once the run is settled as ended")
	}

	// Before the act: the entry, read back under the lease.
	before := r.now()
	entry := runstate.RecoveryRequest{ID: id, Digest: digest, Action: carry.Action, By: domain.RoleDevelopmentManager, Reason: carry.Reason,
		RequestedAt: before, Outcome: runstate.RecoveryCarrying, Carried: true}
	_, saveErr := r.writeEntry(ctx, carry.Run, entry)
	readback, readErr := r.Runs.Load(carry.Run)
	if recorded, found := readback.RecoveryRequest(id); readErr != nil || !found || recorded.Outcome != runstate.RecoveryCarrying {
		lease.Release()
		if readErr != nil {
			result.Outcome, result.Says = Unknown, fmt.Sprintf("the %s could not be recorded on run %s before it was carried out (%s), so it was not carried out; %s", carry.Action, carry.Run, describeWrite(saveErr, readErr), r.leaveUnknownWait(state))
			result.Next = "the decision stands, and is tried again once the run's record has been read again and the wait has ended"
			return result
		}
		return refuse(RefusedNotWritten, fmt.Sprintf("the %s could not be recorded on run %s before it was carried out (%v), so it was not carried out", carry.Action, carry.Run, saveErr), "the decision stands, and is tried again")
	}
	repairs, pending := len(readback.RepairContinuations), interruptedRepair(readback, carry.Action)
	// The act takes the run itself, under its own lease.
	lease.Release()

	acted := act(ctx)
	result.Acted = true
	if acted.Taken && carry.Action == runstate.RecoverRepair && carry.Attempts > 0 && acted.Granted > carry.Attempts {
		acted.Says += fmt.Sprintf("; the repair added %d attempts where the decision granted %d, which is a defect to report", acted.Granted, carry.Attempts)
	}

	// After the act: its result, under the lease again.
	outcome := runstate.RecoveryRefused
	if acted.Taken {
		outcome = runstate.RecoveryApplied
	}
	written := r.recordResult(ctx, carry.Run, entry, outcome, acted.Says)
	if !acted.Taken {
		result.Outcome, result.Refusal, result.Says = Refused, RefusedNotAllowed, nonEmptySays(acted.Says, "the act changed nothing")
		result.Next = "the decision stands; the carry-out says what it waits on"
		if written != "" {
			result.Says += "; " + written
		}
		return result
	}
	result.Outcome, result.Says = Applied, nonEmptySays(acted.Says, fmt.Sprintf("the %s was carried out", carry.Action))
	if written != "" {
		result.Says += "; " + written
	}
	verification := r.verifyCarried(ctx, carry.Run, expect, runinspect.CarriedAct{RepairsBefore: repairs, PendingBefore: pending, FreshRun: acted.FreshRun})
	result.Verification = &verification
	result.Verify = expect
	result.NextOwner, result.Next = ownership.MoverHarness, fmt.Sprintf("checked with run.verify %q: %s", expect, verification.Verdict)
	if verification.Verdict != runinspect.Met {
		result.NextOwner = ownership.MoverDevelopmentManager
		result.Says += fmt.Sprintf("; run.verify %q answered %s", expect, verification.Verdict)
	}
	return result
}

// interruptedRepair reports a run recorded in flight only because a repair's
// take-up was written and never confirmed: the repair made it live, and no
// process holds it, as the lease taken here shows. Carrying the repair out is
// taking that same take-up up again, which the repair itself does without
// writing it twice.
func interruptedRepair(state runstate.State, action runstate.RecoveryAction) bool {
	if action != runstate.RecoverRepair || len(state.RepairContinuations) == 0 {
		return false
	}
	return state.RepairContinuations[len(state.RepairContinuations)-1].DispatchPending
}

// carriedRepeat answers a carry-out already applied from the record, without
// acting again, and checks it again.
func (r Recoverer) carriedRepeat(ctx context.Context, result CarryResult, state runstate.State, prior runstate.RecoveryRequest, expect runinspect.Expected) CarryResult {
	result.Outcome, result.Repeat = Applied, true
	at := prior.RequestedAt
	if prior.SettledAt != nil {
		at = *prior.SettledAt
	}
	result.Says = fmt.Sprintf("the %s was already carried out on run %s at %s; nothing was done again", prior.Action, state.RunID, at.UTC().Format(time.RFC3339))
	if prior.Result != "" {
		result.Says += ": " + prior.Result
	}
	result.Verify = expect
	result.NextOwner = ownership.MoverHarness
	return result
}

// recordResult writes the carried act's result onto its entry under the run's
// lease, and says what could not be written, or nothing.
func (r Recoverer) recordResult(ctx context.Context, runID string, entry runstate.RecoveryRequest, outcome runstate.RecoveryOutcome, says string) string {
	_, lease, err := r.Runs.AdoptRun(ctx, runID)
	if err != nil {
		return fmt.Sprintf("its result could not be recorded on run %s (%v); the next carry-out of the decision settles it from the run's records", runID, err)
	}
	defer lease.Release()
	if _, err := r.writeEntry(ctx, runID, settled(entry, outcome, says, r.now())); err != nil {
		return fmt.Sprintf("its result could not be recorded on run %s (%v); the next carry-out of the decision settles it from the run's records", runID, err)
	}
	return ""
}

func (r Recoverer) verifyCarried(ctx context.Context, runID string, expect runinspect.Expected, act runinspect.CarriedAct) runinspect.Verification {
	if r.Verify == nil {
		return runinspect.Verification{Expect: expect, Verdict: runinspect.Unknown, ObservedAt: r.now(), Evidence: []string{"nothing is wired to check the act with run.verify"}}
	}
	return r.Verify(ctx, runID, expect, act)
}

// settled is the entry with its outcome and result written.
func settled(entry runstate.RecoveryRequest, outcome runstate.RecoveryOutcome, says string, at time.Time) runstate.RecoveryRequest {
	entry.Outcome, entry.Result, entry.SettledAt = outcome, oneline.Bound(says, MaxTextBytes), &at
	return entry
}

// entryWriter is the run store's narrow update of a run's recorded requests
// (runstate.RecordCarriedRecovery), which changes no other field of the run.
// *runstate.Store is one.
type entryWriter interface {
	Update(ctx context.Context, runID string, update runstate.RunUpdate) (runstate.State, error)
}

// writeEntry writes a carried decision's entry onto the run, under the lease
// the caller holds, through the run store's narrow update.
func (r Recoverer) writeEntry(ctx context.Context, runID string, entry runstate.RecoveryRequest) (runstate.State, error) {
	writer, ok := r.Runs.(entryWriter)
	if !ok {
		return runstate.State{}, errors.New("the run store wired here cannot record a carried decision")
	}
	return writer.Update(ctx, runID, runstate.RecordCarriedRecovery{Entry: entry})
}

// repairsBefore is how many repairs the run named before a carry-out recorded
// at prior.RequestedAt: those taken up before it.
func repairsBefore(state runstate.State, prior runstate.RecoveryRequest) int {
	count := 0
	for _, repair := range state.RepairContinuations {
		if repair.ContinuedAt.Before(prior.RequestedAt) {
			count++
		}
	}
	return count
}

// freshRunSince is the fresh run a re-run claimed after prior was recorded
// started, as the claim on the stopped run's stop names it, or nothing.
func (r Recoverer) freshRunSince(state runstate.State, prior runstate.RecoveryRequest) string {
	if prior.Action != runstate.RecoverRerun || r.RerunClaims == nil {
		return ""
	}
	claims, err := r.RerunClaims.Claimed(state.WorkItemID)
	if err != nil {
		return ""
	}
	for _, claim := range claims {
		if claim.PriorRunID == state.RunID && claim.RunID != "" && !claim.ClaimedAt.Before(prior.RequestedAt) {
			return claim.RunID
		}
	}
	return ""
}

func nonEmptySays(says, otherwise string) string {
	if says == "" {
		return otherwise
	}
	return says
}
