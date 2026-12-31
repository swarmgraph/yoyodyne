package chat

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/contextbundle"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/modelfailover"
)

// requestBounded sits immediately outside an endpoint's meter, after failover
// has selected it and rebuilt any context. Each actual attempt is still metered
// separately. No size check is made against a different endpoint's bound.
//
// It is also where every attempt asks the message budget whether it may start
// (attemptPermitted), immediately before the provider is invoked: the first
// attempt, a fallback the failover moves the turn to, a reissue after a wait,
// and the retry below for size all pass through here, on whichever endpoint.
type requestBounded struct {
	session      *Session
	adapter      Backend
	provider     modelfailover.Invoker
	savingMemory bool
}

func (b requestBounded) Run(ctx context.Context, request backend.RunRequest) (result backend.RunResult, err error) {
	s := b.session
	// Replacing or shortening a session can append events after the provider's
	// last event. Even when rebuilding fails, the caller must keep that position.
	defer func() { result.LastEvent = max(result.LastEvent, s.state.LastSequence) }()
	prepared, err := s.fitRequest(b.adapter, s.passInstructionsFor(b.adapter, request))
	if err != nil {
		return backend.RunResult{LastEvent: s.state.LastSequence}, err
	}
	request = s.withPassMessageCache(prepared)
	if err := s.attemptPermitted(s.attemptPermit); err != nil {
		return backend.RunResult{LastEvent: s.state.LastSequence}, err
	}
	s.sentRequest = &request
	result, err = b.provider.Run(ctx, request)
	err = pausedAttempt(err)
	if !requestRejectedForSize(result, err) || s.requestSizeRetried {
		return result, err
	}
	// A provider can change its limit or count more than the adapter can see.
	// Retry once, dropping old conversation content rather than any of this
	// turn's instructions or evidence. A second rejection goes back unchanged.
	s.state.LastSequence = max(s.state.LastSequence, request.LastSequence, result.LastEvent)
	request.LastSequence = s.state.LastSequence
	before := request.Prompt
	if request.SessionID != "" {
		var rebuildErr error
		request, rebuildErr = s.replaceSession(request, backend.Endpoint{Provider: result.Backend,
			AccountAlias: request.AccountAlias, Model: request.Model}, request.SessionID, sizeRefusalDetail(result, err))
		if rebuildErr != nil {
			return result, rebuildErr
		}
		s.compacting = true
	}
	smaller, ok, shortenErr := s.shortenRequest(request)
	if shortenErr != nil {
		return backend.RunResult{LastEvent: s.state.LastSequence}, shortenErr
	}
	if !ok && request.Prompt == before {
		return result, err
	}
	if ok {
		request = smaller
	}
	if recordErr := s.emit(execution.EventSessionCompacted, map[string]any{
		"reason": "request_size_retry", "request_bytes": len(before), "saving_memory": b.savingMemory,
		"rebuilt_bytes": len(request.Prompt), "provider_detail": singleLine(sizeRefusalDetail(result, err), maxTrackerFailureBytes),
	}); recordErr != nil {
		return backend.RunResult{LastEvent: s.state.LastSequence}, recordErr
	}
	request.LastSequence = s.state.LastSequence
	request, fitErr := s.fitRequest(b.adapter, s.passInstructionsFor(b.adapter, request))
	if fitErr != nil {
		return backend.RunResult{LastEvent: s.state.LastSequence}, fitErr
	}
	request = s.withPassMessageCache(request)
	if err := s.attemptPermitted(s.attemptPermit); err != nil {
		return backend.RunResult{LastEvent: s.state.LastSequence}, err
	}
	s.stream.interrupted()
	s.requestSizeRetried = true
	s.sentRequest = &request
	result, err = b.provider.Run(ctx, request)
	return result, pausedAttempt(err)
}

// fitRequest measures what this adapter will send, with five percent reserved
// for endpoint framing or a slightly different character count. Old
// conversation messages are removed first, oldest first. Where none are left
// to remove, the briefing's sections give way in contextbundle.GiveWayOrder,
// and the role is told in the briefing which ones and how to read them. The
// role contract, memory, pending results, the current turn, and the briefing's
// fixed sections and standing goals stay intact. A turn those alone cannot fit
// is refused here, once, without starting the provider.
func (s *Session) fitRequest(adapter Backend, request backend.RunRequest) (backend.RunRequest, error) {
	sizer, ok := adapter.(backend.RequestSizer)
	if !ok {
		return request, nil
	}
	size, limit := sizer.RequestSize(request)
	if limit <= 0 {
		return request, nil
	}
	budget := limit - limit/20
	before := size
	var fitted *briefingFit
	for size > budget {
		smaller, changed, err := s.shortenRequest(request)
		if err != nil {
			return request, err
		}
		if changed {
			request = smaller
			size, _ = sizer.RequestSize(request)
			continue
		}
		shorter, fit, ok := s.fitBriefing(sizer, request, size, budget)
		if !ok {
			return request, errors.Join(ErrTurnUnassembled, &TurnTooLarge{
				RequestBytes: size, LimitBytes: limit, BudgetBytes: budget,
				InstructionsBytes: len(request.SystemPrompt), BriefingBytes: len(fit.text),
				TurnBytes: len(request.Prompt) - len(fit.full),
			})
		}
		request, fitted = shorter, &fit
		if fit.rebuilt && s.rebuiltFrom != nil {
			// The rebuild now carries this shorter picture, which is what the
			// turn leaves its session holding (deliveredPicture).
			s.rebuiltFrom.fitted = fitted
		}
		size, _ = sizer.RequestSize(request)
	}
	if size != before {
		s.state.LastSequence = max(s.state.LastSequence, request.LastSequence)
		payload := map[string]any{
			"reason": "request_size", "request_bytes": before, "limit_bytes": limit,
			"budget_bytes": budget, "rebuilt_bytes": size,
		}
		if fitted != nil {
			payload["briefing_bytes"] = len(fitted.full)
			payload["briefing_fitted_bytes"] = len(fitted.text)
			payload["briefing_sections"] = fitted.sections
		}
		if err := s.emit(execution.EventSessionCompacted, payload); err != nil {
			return request, err
		}
		request.LastSequence = s.state.LastSequence
	}
	return request, nil
}

// TurnTooLarge is a turn refused before sending because the parts of it that
// never give way are past what the endpoint accepts. It names each part's size,
// because what has to change is one of them and not the turn's luck.
type TurnTooLarge struct {
	RequestBytes      int
	LimitBytes        int
	BudgetBytes       int
	InstructionsBytes int
	BriefingBytes     int
	TurnBytes         int
}

func (e *TurnTooLarge) Error() string {
	return fmt.Sprintf("this turn was not sent: it is %d bytes as the provider would receive it, and the provider accepts at most %d, or %d once the harness keeps five percent spare. "+
		"Nothing left in it may be shortened: the role's own instructions are %d bytes, the briefing is %d bytes with every section that may give way already left out, "+
		"and this turn's evidence and message are %d bytes. None of those is cut to make a turn fit, so the turn is not tried again",
		e.RequestBytes, e.LimitBytes, e.BudgetBytes, e.InstructionsBytes, e.BriefingBytes, e.TurnBytes)
}

// Unwrap lets a caller matching the adapter's own refusal match this one.
func (e *TurnTooLarge) Unwrap() error {
	return &backend.RequestTooLarge{Bytes: e.RequestBytes, LimitBytes: e.BudgetBytes}
}

// briefingFit is the briefing a request carried and what it was fitted to.
type briefingFit struct {
	full     string
	text     string
	sections []contextbundle.FittedSection
	// rebuilt says text is what a rebuilt conversation carries, which starts
	// from contextbundle.RebuildContext rather than from the whole picture, and
	// is shortened again from there.
	rebuilt bool
}

// carried is the picture text a request carries, and empty for none.
func (f *briefingFit) carried() string {
	if f == nil {
		return ""
	}
	return f.text
}

// maxBriefingFitAttempts bounds how often a fitted briefing is measured again.
// An adapter can count escaped text as more than its bytes, so a first fit to
// the excess in bytes may still be over; each attempt takes off what is left.
const maxBriefingFitAttempts = 4

// fitBriefing shortens the briefing a request carries until the adapter
// measures the request within budget. It is false where the request carries no
// briefing or where the briefing's fixed sections alone do not fit; the fit is
// then the shortest briefing there is, for naming sizes.
func (s *Session) fitBriefing(sizer backend.RequestSizer, request backend.RunRequest, size, budget int) (backend.RunRequest, briefingFit, bool) {
	found, full, rebuilt := s.briefingIn(request.Prompt)
	if found == "" {
		return request, briefingFit{}, false
	}
	at := strings.Index(request.Prompt, found)
	target := len(found) - (size - budget)
	for attempt := 0; attempt < maxBriefingFitAttempts && target > 0; attempt++ {
		fit := fitPicture(full, target, rebuilt)
		if !fit.Fits {
			break
		}
		candidate := request
		candidate.Prompt = request.Prompt[:at] + fit.Text + request.Prompt[at+len(found):]
		measured, _ := sizer.RequestSize(candidate)
		if measured <= budget {
			return candidate, briefingFit{full: full, text: fit.Text, sections: fit.Sections, rebuilt: rebuilt}, true
		}
		target -= measured - budget
	}
	return request, briefingFit{full: full, text: shortestPicture(full, rebuilt).Text, rebuilt: rebuilt}, false
}

// briefingIn is the picture a request's prompt carries, as it appears there,
// and the whole picture it came from: the one this turn carries itself, or the
// one a rebuild put in front of it, which is trimmed; either may already have
// been shortened to fit within MaxTurnInputBytes (fitTurnBriefing, fitRebuild). The longest that appears is
// the one fitted, so a picture is never mistaken for part of a longer one, and
// a shortened one is fitted again from the whole picture rather than from
// itself, so its list of what gave way is written once.
func (s *Session) briefingIn(prompt string) (found, full string, rebuilt bool) {
	candidates := []string{s.options.Briefing.Text}
	if s.carried != nil {
		candidates = append(candidates, s.carried.Text)
	}
	if s.refresh != nil {
		candidates = append(candidates, s.refresh.briefing.Text)
	}
	for _, candidate := range candidates {
		for _, text := range []string{candidate, strings.TrimSpace(candidate)} {
			if len(text) > len(found) && strings.Contains(prompt, text) {
				found, full = text, text
			}
		}
	}
	if from := s.rebuiltFrom; found == "" && from != nil && from.fitted != nil && strings.Contains(prompt, from.fitted.text) {
		found, full, rebuilt = from.fitted.text, from.fitted.full, from.fitted.rebuilt
	}
	if fitted := s.turnFitted; found == "" && fitted != nil && strings.Contains(prompt, fitted.text) {
		found, full, rebuilt = fitted.text, fitted.full, fitted.rebuilt
	}
	return found, full, rebuilt
}

// shortenRequest uses the existing reconstruction, oldest messages first. Keep
// lowering its message budget until it changes, since a sparse history may fit
// into several successively smaller budgets. A negative override means no old
// messages; zero retains the existing default for turns not shortened here.
func (s *Session) shortenRequest(request backend.RunRequest) (backend.RunRequest, bool, error) {
	from := s.rebuiltFrom
	if from == nil || !strings.HasPrefix(request.Prompt, rebuiltContextHeader) || !strings.HasSuffix(request.Prompt, from.sent) {
		return request, false, nil
	}
	for s.rebuildMessageBudget() > 0 {
		s.rebuiltMessageBytes = s.rebuildMessageBudget() / 2
		if s.rebuiltMessageBytes == 0 {
			s.rebuiltMessageBytes = -1
		}
		prompt, err := s.rebuiltPrompt(from.systemPrompt, from.prompt, from.why)
		if err != nil {
			return request, false, err
		}
		if prompt != request.Prompt {
			request.Prompt = prompt
			return request, true, nil
		}
	}
	return request, false, nil
}

var requestSizeRefusal = regexp.MustCompile(`(?i)input_too_large|input exceeds the maximum length|request_too_large|request exceeds the maximum size`)

func requestRejectedForSize(result backend.RunResult, err error) bool {
	var tooLarge *backend.RequestTooLarge
	if errors.As(err, &tooLarge) {
		return true
	}
	if err != nil && requestSizeRefusal.MatchString(err.Error()) {
		return true
	}
	return (err != nil || result.IsError) && requestSizeRefusal.MatchString(result.DescribeFailure())
}

func sizeRefusalDetail(result backend.RunResult, err error) string {
	if err != nil {
		return err.Error()
	}
	return result.DescribeFailure()
}
