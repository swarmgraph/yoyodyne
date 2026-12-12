package chat

import (
	"errors"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// noteTurnTooLarge records on the conversation a turn that was not sent because
// it was too large to send with everything that may be shortened shortened, so
// that status can say this conversation is stopped, whose it is and how large
// the turn was (runstate.TurnTooLarge). Every later turn meets the same refusal
// until what makes it too large changes, and a refusal only the person at the
// terminal saw is a conversation nobody else knows has stopped.
//
// A recurring pass is left out: its refusals are already counted from the
// sweep log as a task failing before its first turn. The first turn the
// provider serves clears what this records.
func (s *Session) noteTurnTooLarge(err error) error {
	if err == nil || s.pass != "" {
		return nil
	}
	requestBytes, limitBytes, ok := turnTooLargeSizes(err)
	if !ok {
		return nil
	}
	now := s.options.clock().Now().UTC()
	refused := runstate.TurnTooLarge{FirstAt: now}
	if s.state.TurnTooLarge != nil {
		refused = *s.state.TurnTooLarge
	}
	refused.At, refused.Refusals = now, refused.Refusals+1
	refused.RequestBytes, refused.LimitBytes = requestBytes, limitBytes
	refused.Problem = singleLine(err.Error(), maxTrackerFailureBytes)
	s.state.TurnTooLarge = &refused
	return s.record()
}

// turnTooLargeSizes is the size a refused turn was and the limit it was held
// to, where err is a refusal for size made before the provider was asked: the
// turn alone past MaxTurnInputBytes, a rebuild that could not be shortened to
// fit beside it, or a request past what the serving endpoint accepts.
func turnTooLargeSizes(err error) (requestBytes, limitBytes int, ok bool) {
	var input *turnInputTooLarge
	var rebuild *RebuildTooLarge
	var request *TurnTooLarge
	switch {
	case errors.As(err, &rebuild):
		return rebuild.TotalBytes, rebuild.LimitBytes, true
	case errors.As(err, &request):
		return request.RequestBytes, request.LimitBytes, true
	case errors.As(err, &input):
		return input.bytes, input.limit, true
	}
	return 0, 0, false
}
