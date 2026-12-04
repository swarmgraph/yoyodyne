package review

import (
	"context"
	"errors"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/spend"
)

// handBackPromptWhat is the reviewer's half of the hand-back prompt: its
// answer is the verdict, so it is asked for the whole answer again with the
// block written as text.
const handBackPromptWhat = `Nothing about the change has moved, so give your whole answer again: the verdict as the contract describes it, written bare as before, followed by the block written as text.`

// handBackBlockCalls hands every call the reviewer made to a tool named after
// one of the harness's blocks back to it in its own session, once, and returns
// the answer it gave then. The harness applies nothing from such a call: what
// it carried reaches the harness only as a block in the reply.
//
// Where the call cannot be handed back — the reviewer's session failed or
// named no session to resume, or the review is one whose reviewer may be
// started only once (Request.LaunchGate set),
// which allows one start — or the resumed turn fails or answers from another
// session, the first answer is the one judged, and the call is recorded and
// reported as not handed back, with why. Either way the tool-use report on each call is filed
// here, saying what became of it (spend.BlockCallObserver). The resumed
// invocation does not hand back again: a block-named call in it is reported
// as any other unexpected call is.
func (r Reviewer) handBackBlockCalls(ctx context.Context, provider spend.Metered, first backend.RunRequest, result backend.RunResult, request Request, sequence *execution.Sequence, lastSequence *uint64) (backend.RunResult, error) {
	calls := backend.BlockCalls(result.ToolCalls)
	if len(calls) == 0 || !first.HandsBackBlockCalls {
		return result, nil
	}
	reporter, _ := spend.ReportsBlockCalls(r.ToolUse)
	attribution := provider.Attribution
	if attribution.Backend == "" {
		attribution.Backend = result.Backend
	}
	settle := func(outcomes []backend.BlockCallOutcome) error {
		settled := request.subject()
		settled["calls"] = backend.BlockCallOutcomesRecord(outcomes)
		err := r.emit(request, sequence, execution.EventBlockCallSettled, settled)
		*lastSequence = sequence.Last()
		if reporter != nil {
			reporter.ObserveBlockCalls(attribution, first, result, outcomes)
		}
		return err
	}
	notHandedBack := func(why string) []backend.BlockCallOutcome {
		outcomes := make([]backend.BlockCallOutcome, len(calls))
		for index, call := range calls {
			outcomes[index] = backend.BlockCallOutcome{Call: call, Why: why}
		}
		return outcomes
	}
	// A call whose block the same reply also carries as text sent what it
	// meant to, so it is not handed back: that would invite a second copy.
	var sentAlready []backend.BlockCallOutcome
	var pending []backend.ToolCall
	for _, call := range calls {
		block, _ := backend.BlockName(call.Tool)
		if !result.IsError && backend.CarriesBlock(result.FinalText, block) {
			sentAlready = append(sentAlready, backend.BlockCallOutcome{Call: call, Resent: true})
		} else {
			pending = append(pending, call)
		}
	}
	calls = pending
	if len(sentAlready) > 0 {
		if err := settle(sentAlready); err != nil {
			return result, err
		}
	}
	switch {
	case len(calls) == 0:
		return result, nil
	case result.IsError:
		return result, settle(notHandedBack("the reviewer's session failed in the same reply"))
	case result.SessionID == "":
		return result, settle(notHandedBack("the provider named no session to resume"))
	case first.LaunchGate != nil:
		// A review whose launch is registered ahead of time (Request.LaunchGate)
		// may start the provider only once, so a resumed turn could not start,
		// and the call is settled now rather than said to be handed back.
		return result, settle(notHandedBack("the review was started in a way that allows the reviewer to be started only once, so it could not be asked again"))
	}

	handed := request.subject()
	handed["session"] = result.SessionID
	handed["calls"] = backend.BlockCallsRecord(calls)
	if err := r.emit(request, sequence, execution.EventBlockCallHandedBack, handed); err != nil {
		return result, err
	}
	*lastSequence = sequence.Last()
	second := first
	second.Prompt = execution.NewRedactor(request.RedactValues...).Redact(backend.HandBackPrompt(calls, handBackPromptWhat))
	second.SessionID = result.SessionID
	second.LastSequence = sequence.Last()
	second.HandsBackBlockCalls = false
	resent, err := provider.Run(ctx, second)
	*sequence = *execution.NewSequence(*lastSequence)
	// A resumed turn that did not answer in the reviewer's own session never
	// put the hand-back in front of the reviewer that made the call, so the
	// call is settled as not handed back, with why, and the first answer is
	// the one judged.
	switch {
	case err != nil && backend.IsInvocationNotRecorded(err):
		return result, errors.Join(err, settle(notHandedBack(resumeFailed(err.Error()))))
	case err != nil:
		return result, settle(notHandedBack(resumeFailed(err.Error())))
	case resent.IsError:
		return result, settle(notHandedBack(resumeFailed(resent.DescribeFailure())))
	case resent.SessionID != "" && resent.SessionID != result.SessionID:
		return result, settle(notHandedBack("the resumed turn was answered from session " + resent.SessionID + " instead of the reviewer's own"))
	}
	return resent, settle(handedBack(calls, resent.FinalText))
}

// resumeFailed is why a call could not be handed back when the turn it was
// handed back in failed, with the failure redacted by the caller's report and
// kept to one bounded line.
func resumeFailed(failure string) string {
	return "the turn it was handed back in failed: " + oneline.Bound(failure, maxResumeFailureBytes)
}

// maxResumeFailureBytes bounds the failure quoted in why a call was not
// handed back, so a report stays two sentences.
const maxResumeFailureBytes = 300

// handedBack is each call's outcome once it was handed back, resent where
// reply carries its block.
func handedBack(calls []backend.ToolCall, reply string) []backend.BlockCallOutcome {
	outcomes := make([]backend.BlockCallOutcome, len(calls))
	for index, call := range calls {
		block, _ := backend.BlockName(call.Tool)
		outcomes[index] = backend.BlockCallOutcome{Call: call, HandedBack: true, Resent: reply != "" && backend.CarriesBlock(reply, block)}
	}
	return outcomes
}
