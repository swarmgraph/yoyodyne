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
//
// A developer run does not wait holding its developer slot: it records the
// wait on itself (runstate.ReadingGuardWait), gives the slot back and stops,
// and a watching session's pull continues it once the hold has lifted or its
// next check is due (readingGuardDue). A run that holds no developer slot, a
// document's landing, waits in its own process.

import (
	"context"
	"errors"
	"fmt"
	"time"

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
// reached instead of everything that charges a failed review. It is the wait
// of a run that holds no developer slot (a document's or an outside file's
// landing, runstate.State.HarnessAuthored), which gives nothing back by
// stopping, and it records no pause on the run: a process that dies in it
// leaves the run where it stood before this review was asked for. A developer
// run stops to wait instead (holdOnReadingGuard).
func (a *activeRun) waitOnReadingGuard(ctx context.Context, provider domain.Backend, found backend.LaunchSettingsCheck) error {
	a.noticeReadingGuardFor(provider, found)
	return a.pipeline.sleep(ctx, a.outageProbe())
}

// noticeReadingGuardFor records the hold this run's review met.
func (a *activeRun) noticeReadingGuardFor(provider domain.Backend, found backend.LaunchSettingsCheck) {
	waiting := fmt.Sprintf("the review of run %s of %s", a.state.RunID, a.state.WorkItemID)
	if err := a.pipeline.noticeReadingGuardOff(provider, found, waiting); err != nil {
		// Losing the record loses the one report, not the wait; it is said on
		// the outcome as an outage that could not be recorded is.
		a.outcome.ProviderOutageProblem = err.Error()
	}
}

// readingGuardPause is a developer run that stopped before its review to wait
// on the reading guard hold. Like the epic wait it is an error only so that it
// travels the path a stopped step travels.
type readingGuardPause struct{ wait runstate.ReadingGuardWait }

func (e readingGuardPause) Error() string {
	return "the review was not started and the run waits on " + e.wait.Summary()
}

// holdOnReadingGuard records the hold this review met, and stops the run to
// wait on it with its developer slot given back (runstate.ReadingGuardWait),
// as a run paused on its item's dependencies does. Whatever holds the run
// otherwise — a watching session's pull — continues it once the hold has
// lifted or its next check is due (readingGuardDue), and the review that run
// asks for again is that check. Nothing is charged: no repair attempt, no
// relaunch, no review round, and no stop.
func (a *activeRun) holdOnReadingGuard(ctx context.Context, provider domain.Backend, found backend.LaunchSettingsCheck) error {
	a.noticeReadingGuardFor(provider, found)
	p := a.pipeline
	waiting, err := p.Store.Update(ctx, a.state.RunID, runstate.ReadingGuardWaitStarted{
		Provider: provider, SessionID: a.state.ProviderSessionID, HarnessCommit: a.state.HarnessCommit,
		LastSequence: a.state.LastSequence, At: p.clock().Now(),
	})
	if err != nil {
		return fmt.Errorf("record that run %s waits on the reading guard hold: %w", a.state.RunID, err)
	}
	a.state = waiting
	if !waiting.ReadingGuardWait.Waiting() {
		// The store wrote nothing: the run has no checkout to wait with, which
		// no run reaching its review lacks. It is said rather than waited on
		// while holding the slot.
		return fmt.Errorf("run %s could not be recorded waiting on the reading guard hold, because it has no checkout to wait with", a.state.RunID)
	}
	return readingGuardPause{wait: *waiting.ReadingGuardWait}
}

// pausedForReadingGuard reports a run whose review waits on the reading guard
// hold and can be taken up again.
func pausedForReadingGuard(state runstate.State) bool {
	if state.Status != runstate.StatusRunning || !state.ReadingGuardWait.Waiting() {
		return false
	}
	return state.WorktreePath != "" && state.Branch != "" && state.BaseCommit != ""
}

// pauseForReadingGuard reports the run as waiting, on the terms every pause
// keeps. Nothing is written on the work item: the hold is reported once for
// the product (runstate.ReadingGuardHoldReport), and a note on each waiting
// item every time its review is asked again would say the same thing each
// time. The run's record says what it waits on, which status reads.
func (a *activeRun) pauseForReadingGuard(paused readingGuardPause) (Outcome, error) {
	a.outcome.Status = runstate.StatusRunning
	a.outcome.Phase = a.state.Phase
	a.outcome.Paused = true
	wait := paused.wait
	a.outcome.PausedOnReadingGuard = &wait
	a.outcome.Branch = a.state.Branch
	a.outcome.WorktreePath = a.state.WorktreePath
	a.outcome.BaseCommit = a.state.BaseCommit
	a.outcome.ProviderSessionID = a.state.ProviderSessionID
	return a.outcome, nil
}

// ScheduleReadingGuard is the product's reading guard hold as a watching
// session's pull reads it, to decide when a run waiting on it is continued.
type ScheduleReadingGuard interface {
	Standing() (runstate.LaunchSettingsHold, bool, error)
}

// readingGuardChecksUnderway is the providers on which a run continued to ask
// its review again while the hold stood has not reached that review yet. It
// is counted for one probe interval from when it was taken up, so a run that
// never gets there holds the next check back by that much and no more.
func readingGuardChecksUnderway(runs []runstate.State, probe time.Duration, now time.Time) map[string]bool {
	underway := map[string]bool{}
	for _, state := range runs {
		if state.Status.InFlight() && state.ReadingGuardWait.CheckUnderway(now, probe) {
			underway[string(state.ReadingGuardWait.Provider)] = true
		}
	}
	return underway
}

// readingGuardDue says whether a run waiting on the reading guard hold may be
// continued now, and why, or why not. It may once no hold stands on its
// provider, and once the probe interval has passed since the hold was last
// confirmed: the review that run asks for is the check that lifts the hold or
// confirms it again, and a confirmation moves the next check on by another
// interval, so the runs waiting take turns at it rather than all asking at
// once. probing says another run waiting on the same provider is already being
// continued as the hold's check, at this pull or at one before whose run has
// not reached its review yet (readingGuardChecksUnderway). A hold that cannot be read is treated as
// due, because the review is the check either way.
func readingGuardDue(holds ScheduleReadingGuard, state runstate.State, probe time.Duration, now time.Time, probing bool) (bool, string) {
	wait := state.ReadingGuardWait
	if holds == nil {
		next := wait.Since.Add(probe)
		if now.Before(next) {
			return false, fmt.Sprintf("run %s's review waits on %s; it is asked again from %s", state.RunID, wait.Summary(), next.Local().Format("2006-01-02 15:04 MST"))
		}
		return true, fmt.Sprintf("run %s's review waited on %s since %s, and is asked again now as the hold's next check", state.RunID, wait.Summary(), wait.Since.Local().Format("2006-01-02 15:04 MST"))
	}
	hold, standing, err := holds.Standing()
	if err != nil {
		return !probing, fmt.Sprintf("run %s's review waited on %s since %s, and the hold could not be read (%v), so the review is asked again as its check", state.RunID, wait.Summary(), wait.Since.Local().Format("2006-01-02 15:04 MST"), err)
	}
	if !standing || hold.Provider != wait.Provider {
		return true, fmt.Sprintf("run %s's review waited on %s since %s, and the hold has lifted, so the harness is continuing it in its own worktree and developer session", state.RunID, wait.Summary(), wait.Since.Local().Format("2006-01-02 15:04 MST"))
	}
	next := hold.LastSeen.Add(probe)
	if now.Before(next) {
		return false, fmt.Sprintf("run %s's review waits on %s, last confirmed at %s; it is asked again from %s, as the hold's next check", state.RunID, wait.Summary(), hold.LastSeen.Local().Format("2006-01-02 15:04 MST"), next.Local().Format("2006-01-02 15:04 MST"))
	}
	if probing {
		return false, fmt.Sprintf("run %s's review waits on %s; another run waiting on it has been continued as the hold's check, and this one follows once the hold lifts or its next check is due", state.RunID, wait.Summary())
	}
	return true, fmt.Sprintf("run %s's review waited on %s since %s, and the hold's next check is due, so the harness is continuing it in its own worktree and developer session and its review is that check", state.RunID, wait.Summary(), wait.Since.Local().Format("2006-01-02 15:04 MST"))
}
