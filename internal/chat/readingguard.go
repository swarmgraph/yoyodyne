package chat

// An architect's turn the adapter did not start because the installed CLI
// would not run the guard in front of the turn's reads of its checkout.
//
// The cause is the provider's installation, not the conversation, and it
// refuses every reading session alike, reviews included. So it is recorded
// once for the product where the runs record it (runstate.ReadingGuardHoldStore),
// the turn that opens the hold files the one critical report
// (runstate.ReadingGuardHoldReport), and the turn fails carrying
// ErrReadingGuardOff, so a recurring pass reads it as the role never having
// been asked rather than as a failed firing, and asks again at its next
// cadence. A turn that read its checkout and was served is the check finding
// the guard in force again, and lifts the hold.

import (
	"errors"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// ReadingGuardHolds is where reading sessions held on their provider's guard
// are recorded. It is satisfied by the store runstate.NewReadingGuardHoldStore
// returns.
type ReadingGuardHolds interface {
	Notice(observed runstate.LaunchSettingsObservation) (runstate.LaunchSettingsHold, bool, error)
	Standing() (runstate.LaunchSettingsHold, bool, error)
	Clear() (runstate.LaunchSettingsHold, bool, error)
}

// ErrReadingGuardOff marks the failure of a turn the adapter did not start
// because the guard in front of its reads was not in force. It is joined into
// the error the turn fails with, as ErrProviderAway is: what a person reads is
// unchanged, and a caller that is not a person can tell the role was never
// asked and nothing about the conversation failed.
var ErrReadingGuardOff = errors.New("the provider would not run the guard in front of the role's reads, so the role was never asked")

// noteReadingGuardOff records the hold this turn met, files the report where
// the turn opened it, and returns the error the turn fails with for it. A turn
// that was not refused this way returns nil.
func (s *Session) noteReadingGuardOff(err error, provider domain.Backend) error {
	found, refused := backend.ReadingGuardRefused(err)
	if !refused {
		return nil
	}
	if provider == "" {
		provider = s.options.Provider
	}
	now := s.options.clock().Now()
	waiting := fmt.Sprintf("the %s conversation %s", RoleTitle(s.state.Role), s.state.ConversationID)
	hold := runstate.LaunchSettingsHold{
		SchemaVersion: runstate.LaunchSettingsHoldSchemaVersion, ProductID: s.state.ProductID,
		Provider: provider, Version: found.Version, Build: s.options.Build, NotInForce: found.NotInForce,
		Since: now, LastSeen: now, Refusals: 1, Waiting: waiting,
	}
	failed := fmt.Errorf("%w: %s", ErrReadingGuardOff, hold.SaysReading())
	opened := true
	if s.options.ReadingGuard != nil {
		recorded, fresh, recordErr := s.options.ReadingGuard.Notice(runstate.LaunchSettingsObservation{
			Provider: provider, Version: found.Version, Build: s.options.Build,
			NotInForce: found.NotInForce, Waiting: waiting, At: now,
		})
		if recordErr != nil {
			return errors.Join(failed, fmt.Errorf("record that reading sessions on %s are held: %w", provider, recordErr))
		}
		hold, opened = recorded, fresh
	}
	if opened && s.options.Reports != nil {
		reported, reportErr := runstate.ReadingGuardHoldReport(hold, s.options.Build, s.options.RepositoryID, now)
		if reportErr == nil {
			reportErr = s.options.Reports.Append(reported)
		}
		if reportErr != nil {
			return errors.Join(failed, fmt.Errorf("report that reading sessions on %s are held: %w", provider, reportErr))
		}
	}
	return failed
}

// noteReadingGuardServed lifts a hold on provider, because a turn reading its
// checkout on it was started and served. A hold on another provider is left.
// What went wrong lifting it is carried on the session's own problems rather
// than failing a turn the provider served.
func (s *Session) noteReadingGuardServed(provider domain.Backend) {
	if s.options.ReadingGuard == nil {
		return
	}
	if provider == "" {
		provider = s.options.Provider
	}
	standing, found, err := s.options.ReadingGuard.Standing()
	if err == nil && (!found || standing.Provider != provider) {
		return
	}
	if err == nil {
		_, _, err = s.options.ReadingGuard.Clear()
	}
	if err != nil {
		s.failoverProblem = appendProblem(s.failoverProblem, singleLine(
			fmt.Sprintf("record that reading sessions on %s run again: %v", provider, err), maxTrackerFailureBytes))
	}
}
