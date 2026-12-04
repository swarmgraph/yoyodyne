package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func newReadingGuardStore(t *testing.T) *runstate.LaunchSettingsHoldStore {
	t.Helper()
	store, err := runstate.NewReadingGuardHoldStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewReadingGuardHoldStore() error = %v", err)
	}
	return store
}

// guardOffRefusal is what the Claude Code adapter returns for a reviewer it
// did not start because the installed CLI would not run the guard.
func guardOffRefusal() error {
	return claudecode.ReadingGuardNotInForceError{
		Role:       domain.RoleReviewer,
		Version:    "2.1.400 (Claude Code)",
		NotInForce: []string{"the guard that keeps its shell to Git and its reads inside its checkout is listed among its hooks but marked turned off"},
	}
}

// A developer run whose reviewer the installed CLI would not start with its
// guard stops to wait on the reading guard hold with its developer slot given
// back, spending no repair attempt, relaunch, review round, or time in its own
// process. Taken up while the hold stands and refused again, it waits afresh
// on the same hold and one report. Taken up once a reviewer starts, it lands
// as if the refusals had never happened, and the review starting lifts the
// hold and ends the wait.
func TestADeveloperRunWhoseReviewMeetsTheGuardHoldGivesItsSlotBackAndGoesOn(t *testing.T) {
	t.Parallel()

	repository := pipelineRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	provider := refusingBackend(0, nil, approveVerdict)
	served := provider.Respond
	refused := 0
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleReviewer && refused < 2 {
			refused++
			return backend.RunResult{}, guardOffRefusal()
		}
		return served(request)
	}
	pipeline, store := newPipeline(t, repository, tracker, provider, []string{"exit 0"})
	clock := &pausingClock{now: baseTime}
	pipeline = waiting(automatic(pipeline, provider), clock, 10*time.Minute, 10*time.Minute)
	pipeline.Config.Execution.MaxConcurrentDevelopers = 1
	pipeline.Config.Execution.TransientRelaunchesBeforeBlocking = 0
	pipeline.Config.Execution.UsageLimitUnknownResetPause = config.Duration(30 * time.Minute)
	holds := newReadingGuardStore(t)
	pipeline.ReadingGuard = holds
	reports := &fakeReports{}
	pipeline.Reports = reports

	waitsOnGuard := func(outcome Outcome, err error, refusals int) runstate.State {
		t.Helper()
		if err != nil || !outcome.Paused || outcome.PausedOnReadingGuard == nil || outcome.PausedOnReadingGuard.Provider != domain.BackendClaudeCode {
			t.Fatalf("Run() = %#v, %v; want the run paused on the reading guard hold on claude-code", outcome, err)
		}
		state, err := store.Load(outcome.RunID)
		if err != nil || !pausedForReadingGuard(state) || state.HoldsDeveloperSlot() || state.Phase != runstate.PhaseReviewing || !resumable(state) {
			t.Fatalf("run = %s at %s, wait %+v, holds a slot %t, %v; want it waiting at its review with its slot given back", state.Status, state.Phase, state.ReadingGuardWait, state.HoldsDeveloperSlot(), err)
		}
		if !strings.Contains(runstate.DeadRunRemedy(state, time.Hour), "waits on the hold on reviews on claude-code") {
			t.Fatalf("remedy = %q, want it to say the review waits on the hold", runstate.DeadRunRemedy(state, time.Hour))
		}
		if state.RepairAttempts != 0 || state.TransientRelaunches != 0 || state.StopClass != "" || clock.waited() != 0 {
			t.Fatalf("run = %+v, waited %s; want nothing charged and no wait in its own process", state, clock.waited())
		}
		hold, found, err := holds.Standing()
		if err != nil || !found || hold.Refusals != refusals || hold.Provider != domain.BackendClaudeCode {
			t.Fatalf("Standing() = %+v, %t, %v; want one hold on claude-code met %d time(s)", hold, found, err, refusals)
		}
		return state
	}

	paused, err := pipeline.Run(context.Background(), tracker.Item.ID)
	first := waitsOnGuard(paused, err, 1)
	// The slot it gave back is free for other work while it waits.
	other := runstate.State{SchemaVersion: runstate.StateSchemaVersion, RunID: "run-fedcba9876543210fedcba9876543210", ProductID: first.ProductID, RepositoryID: first.RepositoryID,
		WorkItemID: "yoyodyne-other", Backend: first.Backend, Status: runstate.StatusPending, StartedAt: baseTime, UpdatedAt: baseTime}
	lease, err := store.Reserve(context.Background(), other, 1)
	if err != nil {
		t.Fatalf("Reserve() beside the waiting run = %v, want the slot it gave back free", err)
	}
	other.Status, other.CompletedAt = runstate.StatusSucceeded, &other.StartedAt
	if err := errors.Join(store.Save(other), lease.Release()); err != nil {
		t.Fatal(err)
	}

	paused, err = pipeline.Run(context.Background(), tracker.Item.ID)
	again := waitsOnGuard(paused, err, 2)
	if again.RunID != first.RunID {
		t.Fatalf("taken up again as run %s, want run %s", again.RunID, first.RunID)
	}

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil || outcome.RunID != first.RunID || outcome.Integration == nil || !tracker.Closed || tracker.Blocked {
		t.Fatalf("Run() once a reviewer starts = %#v, %v (blocked=%t); want the same run landed", outcome, err, tracker.Blocked)
	}
	if outcome.RepairAttempts != 0 || outcome.TransientRelaunches != 0 || outcome.StopClass != "" {
		t.Fatalf("outcome = %#v, want no repair attempt, relaunch, or stop charged for the hold", outcome)
	}
	if reviews := len(provider.RequestsForRole(domain.RoleReviewer)); reviews != 3 {
		t.Fatalf("review invocations = %d, want the two refused and the one that judged the change", reviews)
	}
	if developers := len(provider.RequestsForRole(domain.RoleDeveloper)); developers != 1 {
		t.Fatalf("developer invocations = %d, want the change written once and only its review asked again", developers)
	}
	if len(reports.appended) != 1 || reports.appended[0].Severity != report.SeverityCritical ||
		!strings.Contains(reports.appended[0].Message, "No reviewer or reading architect is started on claude-code") {
		t.Fatalf("reports = %+v, want one critical report for the hold, not one per refused review", reports.appended)
	}
	if _, found, err := holds.Standing(); err != nil || found {
		t.Fatalf("Standing() after the review was started = %t, %v, want the hold lifted by itself", found, err)
	}
	if landed, err := store.Load(first.RunID); err != nil || landed.ReadingGuardWait != nil {
		t.Fatalf("landed run wait = %+v, %v; want the wait ended by the review starting", landed.ReadingGuardWait, err)
	}
}

// A watching session gives the slot a run waiting on the reading guard hold
// gave back to other ready work, continues one waiting run as the hold's
// check once the probe interval has passed since the hold was last confirmed,
// and continues every waiting run once the hold has lifted.
func TestAWatchingSessionContinuesRunsWaitingOnTheGuardHoldOneCheckAtATime(t *testing.T) {
	t.Parallel()

	harness := newRealScheduleHarness(t, 1, "yoyodyne-task", "yoyodyne-other")
	holds := newReadingGuardStore(t)
	reports := &lockedReports{}
	var guardOff atomic.Bool
	guardOff.Store(true)
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, approveVerdict)
	served := provider.Respond
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleReviewer && guardOff.Load() {
			return backend.RunResult{}, guardOffRefusal()
		}
		return served(request)
	}
	// The session's clock and the runs' clock are moved on together, so a hold
	// a run confirms is read as confirmed when the pull reads it.
	var shift atomic.Int64
	now := func() time.Time { return time.Now().UTC().Add(time.Duration(shift.Load())) }
	start := func(ctx context.Context, id string, selection runstate.Selection) (Outcome, error) {
		pipeline := automatic(newSharedPipeline(t, harness.repository, harness.worktreeRoot, harness.store, harness, provider, []string{"exit 0"}), provider)
		pipeline.Clock = shiftedClock(now)
		pipeline.Config.Execution.MaxConcurrentDevelopers = 1
		pipeline.Config.Execution.TransientRelaunchesBeforeBlocking = 0
		pipeline.Selection, pipeline.NewRunID = selection, runstate.NewRunID
		pipeline.ReadingGuard, pipeline.Reports = holds, reports
		return pipeline.Run(ctx, id)
	}
	schedule := func() Schedule {
		t.Helper()
		made, err := Scheduler{
			Now: now,
			Open: func(ctx context.Context) (Pull, error) {
				pull, err := harness.open(ctx)
				pull.Continuations, pull.Start = harnessContinuations{harness: harness}, start
				pull.ReadingGuard, pull.OutageProbe = holds, time.Hour
				return pull, err
			},
		}.Schedule(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return made
	}
	waitingRuns := func() map[string]runstate.State {
		t.Helper()
		incomplete, err := harness.store.Incomplete()
		if err != nil {
			t.Fatal(err)
		}
		waiting := map[string]runstate.State{}
		for _, state := range incomplete {
			if pausedForReadingGuard(state) && !state.HoldsDeveloperSlot() {
				waiting[state.WorkItemID] = state
			}
		}
		return waiting
	}
	reviews := func() int { return len(provider.RequestsForRole(domain.RoleReviewer)) }

	// With one developer slot, both items are started while the hold stands:
	// the first gave its slot back to wait, and the second took it.
	for range 3 {
		if len(waitingRuns()) == 2 {
			break
		}
		schedule()
	}
	if waiting := waitingRuns(); len(waiting) != 2 || reviews() != 2 {
		t.Fatalf("waiting runs = %d after %d reviews, want both items started on the one slot and both waiting", len(waiting), reviews())
	}

	// While the hold stands and was confirmed within the probe interval,
	// nothing is continued, and each run says why.
	held := schedule()
	if len(held.Started) != 0 || !deferredSaying(held, "yoyodyne-task", "as the hold's next check") || reviews() != 2 {
		t.Fatalf("pass while the hold stands = %s, want nothing continued and the wait said", held.Render())
	}

	// Past the probe interval one run is continued as the hold's check, and the
	// other waits for it.
	shift.Store(int64(2 * time.Hour))
	checked := schedule()
	if len(checked.Started) != 1 || reviews() != 3 || len(waitingRuns()) != 2 {
		t.Fatalf("pass past the probe = %s after %d reviews, want one run asked again and both waiting after its refusal", checked.Render(), reviews())
	}
	if hold, found, err := holds.Standing(); err != nil || !found || hold.Refusals != 3 {
		t.Fatalf("Standing() = %+v, %t, %v; want the hold confirmed by the check", hold, found, err)
	}

	// Once the hold lifts, every waiting run is continued and lands, one slot
	// at a time.
	shift.Store(0)
	guardOff.Store(false)
	if _, _, err := holds.Clear(); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if len(waitingRuns()) == 0 {
			break
		}
		schedule()
	}
	for _, id := range []string{"yoyodyne-task", "yoyodyne-other"} {
		item, err := harness.Show(context.Background(), id)
		if err != nil || item.Status != "closed" {
			t.Fatalf("item %s = %+v, %v; want it landed once the hold lifted", id, item, err)
		}
	}
	if developers := len(provider.RequestsForRole(domain.RoleDeveloper)); developers != 2 {
		t.Fatalf("developer invocations = %d, want each change written once", developers)
	}
	if reports.count() != 1 {
		t.Fatalf("reports = %d, want one for the hold", reports.count())
	}
}

// When a run waiting on the reading guard hold may be continued.
func TestReadingGuardDue(t *testing.T) {
	t.Parallel()

	now := baseTime.Add(2 * time.Hour)
	state := runstate.State{RunID: "run-1", ReadingGuardWait: &runstate.ReadingGuardWait{Provider: domain.BackendClaudeCode, Since: baseTime}}
	hold := func(provider domain.Backend, lastSeen time.Time) fixedReadingGuard {
		return fixedReadingGuard{hold: runstate.LaunchSettingsHold{Provider: provider, LastSeen: lastSeen}, standing: true}
	}
	for _, tc := range []struct {
		name    string
		holds   ScheduleReadingGuard
		probing bool
		due     bool
		says    string
	}{
		{"the hold lifted", fixedReadingGuard{}, false, true, "the hold has lifted"},
		{"a hold on another provider", hold(domain.BackendCodex, now), false, true, "the hold has lifted"},
		{"confirmed within the interval", hold(domain.BackendClaudeCode, now.Add(-10*time.Minute)), false, false, "asked again from"},
		{"its next check due", hold(domain.BackendClaudeCode, now.Add(-time.Hour)), false, true, "its review is that check"},
		{"another run already the check", hold(domain.BackendClaudeCode, now.Add(-time.Hour)), true, false, "another run waiting on it has been continued"},
		{"lifted while another run checked", fixedReadingGuard{}, true, true, "the hold has lifted"},
		{"no record within the interval", nil, false, false, "asked again from"},
	} {
		holds := tc.holds
		if tc.name == "no record within the interval" {
			state := state
			state.ReadingGuardWait = &runstate.ReadingGuardWait{Provider: domain.BackendClaudeCode, Since: now.Add(-time.Minute)}
			due, says := readingGuardDue(nil, state, 30*time.Minute, now, tc.probing)
			if due != tc.due || !strings.Contains(says, tc.says) {
				t.Errorf("%s: readingGuardDue() = %t, %q; want %t saying %q", tc.name, due, says, tc.due, tc.says)
			}
			continue
		}
		due, says := readingGuardDue(holds, state, 30*time.Minute, now, tc.probing)
		if due != tc.due || !strings.Contains(says, tc.says) {
			t.Errorf("%s: readingGuardDue() = %t, %q; want %t saying %q", tc.name, due, says, tc.due, tc.says)
		}
	}

	// A run taken up as the check is counted for one probe interval from when
	// it was taken up, and gives no developer slot back while it is.
	taken := baseTime.Add(time.Hour)
	checking := runstate.State{Status: runstate.StatusRunning, ReadingGuardWait: &runstate.ReadingGuardWait{Provider: domain.BackendClaudeCode, Since: baseTime, TakenUp: &taken}}
	if underway := readingGuardChecksUnderway([]runstate.State{checking}, 30*time.Minute, taken.Add(10*time.Minute)); !underway[string(domain.BackendClaudeCode)] {
		t.Fatal("a run taken up ten minutes ago was not counted as the hold's check")
	}
	if underway := readingGuardChecksUnderway([]runstate.State{checking}, 30*time.Minute, taken.Add(time.Hour)); len(underway) != 0 {
		t.Fatal("a run taken up an hour ago was still counted as the hold's check")
	}
	if checking.AwaitsContinuation() || pausedForReadingGuard(checking) {
		t.Fatal("a run taken up again reads as still waiting")
	}
}

// shiftedClock is a run's clock read from a function.
type shiftedClock func() time.Time

func (c shiftedClock) Now() time.Time { return c() }

// fixedReadingGuard is a hold record that answers one way.
type fixedReadingGuard struct {
	hold     runstate.LaunchSettingsHold
	standing bool
}

func (f fixedReadingGuard) Standing() (runstate.LaunchSettingsHold, bool, error) {
	return f.hold, f.standing, nil
}

// lockedReports is fakeReports for runs a watching session starts.
type lockedReports struct {
	mu       sync.Mutex
	appended []report.Report
}

func (l *lockedReports) Append(reported report.Report) error {
	if err := reported.Validate(); err != nil {
		return err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.appended = append(l.appended, reported)
	return nil
}

func (l *lockedReports) count() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.appended)
}

// A check that could not be made says nothing about the guard, so it holds
// nothing and is left to fail as any other failure to start does.
func TestAGuardCheckThatCouldNotBeMadeHoldsNothing(t *testing.T) {
	t.Parallel()

	pipeline := Pipeline{}
	unmade := claudecode.ReadingGuardNotInForceError{Role: domain.RoleReviewer, Err: context.DeadlineExceeded}
	if _, _, refused := pipeline.readingGuardRefused(unmade, domain.BackendClaudeCode); refused {
		t.Fatal("a guard check that could not be made was read as the guard found not in force")
	}
	if _, provider, refused := pipeline.readingGuardRefused(guardOffRefusal(), domain.BackendClaudeCode); !refused || provider != domain.BackendClaudeCode {
		t.Fatalf("readingGuardRefused() = %q, %t, want the refusal read on claude-code", provider, refused)
	}
}

// A merge queue review the adapter did not start because its guard was not in
// force is a review the provider never made: the candidate is asked again on a
// later pass, the hold is recorded once with one report however many passes
// meet it, and a review that is started lifts it.
func TestAMergeQueueReviewRefusedForItsGuardIsAskedAgainOnOneHold(t *testing.T) {
	t.Parallel()

	holds := newReadingGuardStore(t)
	reports := &fakeReports{}
	pipeline := Pipeline{Reports: reports, ReadingGuard: holds}
	pipeline.Config.Product.ID, pipeline.Config.Product.RepositoryID = "yoyodyne", "yoyodyne"
	worker := MergeQueueWorker{Pipeline: &pipeline}
	entry := runstate.MergeQueueEntry{WorkItemID: "yoyodyne-task", RunID: "run-1"}

	for range 2 {
		refusal := worker.refusedReview(entry, review.Result{}, fmt.Errorf("reviewer backend failed: %w", guardOffRefusal()), domain.BackendClaudeCode, "", "")
		if !strings.Contains(refusal, "would not run the guard") {
			t.Fatalf("refusedReview() = %q, want the review named as never made for want of its guard", refusal)
		}
	}
	hold, found, err := holds.Standing()
	if err != nil || !found || hold.Refusals != 2 || hold.Provider != domain.BackendClaudeCode {
		t.Fatalf("Standing() = %+v, %t, %v, want one hold on claude-code met twice", hold, found, err)
	}
	if len(reports.appended) != 1 || reports.appended[0].Severity != report.SeverityCritical {
		t.Fatalf("reports = %+v, want one critical report", reports.appended)
	}
	if err := pipeline.noticeReadingGuardServed(domain.BackendCodex); err != nil {
		t.Fatalf("noticeReadingGuardServed(codex) error = %v", err)
	}
	if _, found, _ := holds.Standing(); !found {
		t.Fatal("a review started on another provider lifted the hold on claude-code")
	}
	if err := pipeline.noticeReadingGuardServed(domain.BackendClaudeCode); err != nil {
		t.Fatalf("noticeReadingGuardServed(claude-code) error = %v", err)
	}
	if _, found, _ := holds.Standing(); found {
		t.Fatal("a review started on claude-code left the hold standing")
	}
}
