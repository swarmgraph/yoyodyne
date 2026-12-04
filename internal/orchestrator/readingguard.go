package orchestrator

// A review refused because the reviewer's provider would not run the guard in
// front of its tools, and what a run and the merge queue do about it: hold
// reviews on that provider once for the product, file one report, and wait.
//
// The adapter does not start a reading session whose guard the installed CLI
// would not run (backend.ReadingGuardRefusal). The cause is the installation,
// not the change, so it is answered the way a developer's launch settings
// refusal is (launchsettings.go) and not as a failed review: the refusal is
// recorded once on the product (runstate.ReadingGuardHoldStore), the opening
// files the one critical report (runstate.ReadingGuardHoldReport), and the
// review is asked again after the probe interval. Nothing is charged: no repair
// attempt, no relaunch, no review round, and no stop. The asking again is the
// check, so the first reading session on that provider that starts lifts the
// hold, and a refusal on another harness build opens a fresh hold in its place.

import (
	"context"
	"errors"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// readingGuardRefused reports a review the adapter did not start because the
// guard was not in force, what the check found, and on which provider. The
// provider is the one the review was invoked on, and the configured
// reviewer's where the attempt did not say.
func (p Pipeline) readingGuardRefused(err error, invoked domain.Backend) (backend.LaunchSettingsCheck, domain.Backend, bool) {
	found, refused := backend.ReadingGuardRefused(err)
	if !refused {
		return backend.LaunchSettingsCheck{}, "", false
	}
	if invoked == "" {
		invoked = p.reviewer().Backend
	}
	return found, invoked, true
}

// noticeReadingGuardOff records reading sessions on provider as held, and files
// the one report where this refusal opened the hold. Only what went wrong
// recording or reporting is returned: the caller waits whether or not the
// record could be written.
func (p Pipeline) noticeReadingGuardOff(provider domain.Backend, found backend.LaunchSettingsCheck, waiting string) error {
	now := p.clock().Now()
	hold := runstate.LaunchSettingsHold{
		SchemaVersion: runstate.LaunchSettingsHoldSchemaVersion, ProductID: p.Config.Product.ID,
		Provider: provider, Version: found.Version, Build: p.Build, NotInForce: found.NotInForce,
		Since: now, LastSeen: now, Refusals: 1, Waiting: waiting,
	}
	opened := true
	var problem error
	if p.ReadingGuard != nil {
		recorded, fresh, err := p.ReadingGuard.Notice(runstate.LaunchSettingsObservation{
			Provider: provider, Version: found.Version, Build: p.Build,
			NotInForce: found.NotInForce, Waiting: waiting, At: now,
		})
		if err != nil {
			problem = fmt.Errorf("record that reading sessions on %s are held: %w", provider, err)
		} else {
			hold, opened = recorded, fresh
		}
	}
	if opened && p.Reports != nil {
		reported, err := runstate.ReadingGuardHoldReport(hold, p.Build, string(p.Config.Product.RepositoryID), now)
		if err == nil {
			err = p.Reports.Append(reported)
		}
		if err != nil {
			problem = errors.Join(problem, fmt.Errorf("report that reading sessions on %s are held: %w", provider, err))
		}
	}
	return problem
}

// noticeReadingGuardServed lifts a reading guard hold on provider, because a
// reading session on it started: the check found the guard in force. A hold
// on another provider is left, since this check says nothing about it.
func (p Pipeline) noticeReadingGuardServed(provider domain.Backend) error {
	if p.ReadingGuard == nil {
		return nil
	}
	if provider == "" {
		provider = p.reviewer().Backend
	}
	standing, found, err := p.ReadingGuard.Standing()
	if err != nil {
		return fmt.Errorf("read whether reading sessions are held: %w", err)
	}
	if !found || (provider != "" && standing.Provider != provider) {
		return nil
	}
	if _, _, err := p.ReadingGuard.Clear(); err != nil {
		return fmt.Errorf("record that reading sessions on %s run again: %w", provider, err)
	}
	return nil
}

// waitOnReadingGuard records the hold this review met and waits the probe
// interval before the review is asked again. It touches no counter: it is
// reached instead of everything that charges a failed review. The wait is the
// probe interval a provider outage waits, and it records no pause on the run:
// a process that dies in it leaves the run where it stood before this review
// was asked for.
func (a *activeRun) waitOnReadingGuard(ctx context.Context, provider domain.Backend, found backend.LaunchSettingsCheck) error {
	p := a.pipeline
	waiting := fmt.Sprintf("the review of run %s of %s", a.state.RunID, a.state.WorkItemID)
	if err := p.noticeReadingGuardOff(provider, found, waiting); err != nil {
		// Losing the record loses the one report, not the wait; it is said on
		// the outcome as an outage that could not be recorded is.
		a.outcome.ProviderOutageProblem = err.Error()
	}
	return p.sleep(ctx, a.outageProbe())
}
