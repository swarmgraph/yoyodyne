package review

import (
	"context"
	"errors"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/execution"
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
// named no session to resume — or the resumed session fails or answers from
// another session, the first answer is the one judged, and the call is
// reported as not resent. Either way the tool-use report on each call is filed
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
	if err != nil && backend.IsInvocationNotRecorded(err) {
		return result, errors.Join(err, settle(handedBack(calls, "")))
	}
	if err != nil || resent.IsError || (resent.SessionID != "" && resent.SessionID != result.SessionID) {
		// The first answer is judged: the resumed one is either missing or was
		// given somewhere that never saw the evidence.
		return result, settle(handedBack(calls, ""))
	}
	return resent, settle(handedBack(calls, resent.FinalText))
}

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
