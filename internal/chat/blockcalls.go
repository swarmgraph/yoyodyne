package chat

import (
	"errors"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/spend"
)

// A role whose session calls a tool named after one of the harness's own
// blocks (backend.BlockName) has sent part of its reply down the wrong
// channel. The harness applies nothing from such a call: a write reaches it
// only as a block in the reply. Instead the call's content is handed back to
// the role in a further round of the same message, and the role's next reply
// either carries the block or does not. Both the hand-back and what came of it
// are recorded on the conversation's log (block_call.handed_back and
// block_call.settled), and the tool-use report on the call is filed once that
// is known, saying which (tooluse.Watch.ObserveBlockCalls).

// blockCallInvocation is one invocation that called a tool named after a
// block, as the tool-use watch was given it, so the report on the call is
// filed under the identity it would have had there.
type blockCallInvocation struct {
	attribution spend.Attribution
	request     backend.RunRequest
	result      backend.RunResult
	calls       []backend.ToolCall
	// turn is the turn of the conversation the calls were made in.
	turn int
}

// blockCallCapture is the tool-use observer a conversation turn is metered
// with: it hands every invocation to the configured observer and keeps the
// ones whose block-named calls this message hands back.
type blockCallCapture struct {
	inner   spend.ToolUseObserver
	session *Session
}

func (c blockCallCapture) ObserveToolUse(attribution spend.Attribution, request backend.RunRequest, result backend.RunResult) {
	if c.inner != nil {
		c.inner.ObserveToolUse(attribution, request, result)
	}
	if !request.HandsBackBlockCalls {
		return
	}
	if calls := backend.BlockCalls(result.ToolCalls); len(calls) > 0 {
		c.session.blockCallsMade = append(c.session.blockCallsMade, blockCallInvocation{attribution: attribution, request: request, result: result, calls: calls, turn: c.session.state.Turns + 1})
	}
}

// toolUseObserver is what a turn's invocations are metered with.
func (s *Session) toolUseObserver() spend.ToolUseObserver {
	if s.options.ToolUse == nil {
		return nil
	}
	return blockCallCapture{inner: s.options.ToolUse, session: s}
}

// handsBackBlockCalls says this conversation's turns hand back block-named
// calls: only where the configured observer can file the report on one
// afterwards, so such a call is never left unreported.
func (s *Session) handsBackBlockCalls() bool {
	_, ok := spend.ReportsBlockCalls(s.options.ToolUse)
	return ok
}

// handBackBlockCallsWhat is the conversation's half of the hand-back prompt.
const handBackBlockCallsWhat = `Send each one now as a block in your reply, then carry on with what you were doing. Anything else your last reply asked for is carried out as usual, and its results follow.`

// blockCallHandBack is the prompt that hands back every block-named call made
// this round, ahead of whatever else the round carries back. It is empty
// where none was made.
func (s *Session) blockCallHandBack() string {
	var calls []backend.ToolCall
	for _, made := range s.blockCallsMade {
		calls = append(calls, made.calls...)
	}
	if len(calls) == 0 {
		return ""
	}
	return execution.NewRedactor(s.options.RedactValues...).Redact(backend.HandBackPrompt(calls, handBackBlockCallsWhat)) + "\n"
}

// handBlockCallsBack records that this round's block-named calls are handed
// back in the turn about to be taken.
func (s *Session) handBlockCallsBack() error {
	if len(s.blockCallsMade) == 0 {
		return nil
	}
	var calls []backend.ToolCall
	for _, made := range s.blockCallsMade {
		calls = append(calls, made.calls...)
	}
	s.blockCallsHandedBack, s.blockCallsMade = s.blockCallsMade, nil
	return s.emit(execution.EventBlockCallHandedBack, map[string]any{"calls": backend.BlockCallsRecord(calls)})
}

// settleHandedBackBlockCalls records, for every call handed back in the turn
// just taken, whether its reply carried the block, and files the report on
// each. A turn that failed never put the hand-back in front of the role, so
// its calls are recorded as not handed back, with the failure as the reason.
func (s *Session) settleHandedBackBlockCalls(reply string, failure error) error {
	handed := s.blockCallsHandedBack
	s.blockCallsHandedBack = nil
	if failure != nil {
		why := "the turn it was handed back in failed: " + oneline.Bound(execution.NewRedactor(s.options.RedactValues...).Redact(failure.Error()), maxHandBackFailureBytes)
		return s.settleBlockCalls(handed, func(call backend.ToolCall) backend.BlockCallOutcome {
			return backend.BlockCallOutcome{Call: call, Why: why}
		})
	}
	return s.settleBlockCalls(handed, func(call backend.ToolCall) backend.BlockCallOutcome {
		block, _ := backend.BlockName(call.Tool)
		return backend.BlockCallOutcome{Call: call, HandedBack: true, Resent: backend.CarriesBlock(reply, block)}
	})
}

// maxHandBackFailureBytes bounds the failure quoted in why a call was not
// handed back, so its report stays two sentences.
const maxHandBackFailureBytes = 300

// settleUnhandedBlockCalls records that this round's block-named calls could
// not be handed back, and why, and files the report on each.
func (s *Session) settleUnhandedBlockCalls(why string) error {
	made := s.blockCallsMade
	s.blockCallsMade = nil
	return s.settleBlockCalls(made, func(call backend.ToolCall) backend.BlockCallOutcome {
		return backend.BlockCallOutcome{Call: call, Why: why}
	})
}

// settleBlockCallsSentAlready settles, without handing it back, every call
// this round made whose block the same reply also carries as text: the role
// sent what it meant to, and handing it back would invite a second copy.
func (s *Session) settleBlockCallsSentAlready(reply string) error {
	var sent, rest []blockCallInvocation
	for _, made := range s.blockCallsMade {
		var already, pending []backend.ToolCall
		for _, call := range made.calls {
			block, _ := backend.BlockName(call.Tool)
			if backend.CarriesBlock(reply, block) {
				already = append(already, call)
			} else {
				pending = append(pending, call)
			}
		}
		if len(already) > 0 {
			sentMade := made
			sentMade.calls = already
			sent = append(sent, sentMade)
		}
		if len(pending) > 0 {
			made.calls = pending
			rest = append(rest, made)
		}
	}
	s.blockCallsMade = rest
	return s.settleBlockCalls(sent, func(call backend.ToolCall) backend.BlockCallOutcome {
		return backend.BlockCallOutcome{Call: call, Resent: true}
	})
}

// settleBlockCallsAtEnd settles whatever a message leaves unsettled when it
// ends, however it ends.
func (s *Session) settleBlockCallsAtEnd() error {
	return errors.Join(
		s.settleHandedBackBlockCalls("", errors.New("the message ended before the turn answered")),
		s.settleUnhandedBlockCalls("the message ended before another turn could be taken"),
	)
}

func (s *Session) settleBlockCalls(invocations []blockCallInvocation, outcome func(backend.ToolCall) backend.BlockCallOutcome) error {
	if len(invocations) == 0 {
		return nil
	}
	reporter, _ := spend.ReportsBlockCalls(s.options.ToolUse)
	var all []backend.BlockCallOutcome
	var problems []error
	for _, made := range invocations {
		outcomes := make([]backend.BlockCallOutcome, 0, len(made.calls))
		for _, call := range made.calls {
			settled := outcome(call)
			// A call the role did not send as text is kept for its later turns
			// rather than lost; one that cannot be kept is lost, and its report
			// says so at the severity a lost write takes.
			if !settled.Resent {
				kept, err := s.keepUnsentCall(call, made.turn)
				if kept == "" && err != nil {
					settled.Why = strings.TrimSpace(strings.TrimSuffix(settled.Why, ".") + "; the harness could not keep it on the conversation's record: " + oneline.Bound(err.Error(), maxHandBackFailureBytes))
					settled.Why = strings.TrimPrefix(settled.Why, "; ")
				}
				settled.Kept = kept
				problems = append(problems, err)
			}
			outcomes = append(outcomes, settled)
		}
		all = append(all, outcomes...)
		if reporter != nil {
			reporter.ObserveBlockCalls(made.attribution, made.request, made.result, outcomes)
		}
	}
	problems = append(problems, s.emit(execution.EventBlockCallSettled, map[string]any{"calls": backend.BlockCallOutcomesRecord(all)}))
	return errors.Join(problems...)
}
