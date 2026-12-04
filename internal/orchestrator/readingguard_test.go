package orchestrator

import (
	"context"
	"fmt"
	"strings"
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

// A reviewer refused twice because the installed CLI would not run its guard
// holds reviews on that provider once, files one critical report, and waits
// the probe interval each time without spending a repair attempt, a relaunch,
// or a review round. The review that is then started lifts the hold, and the
// change lands as if the refusals had never happened.
func TestAReviewRefusedForItsGuardWaitsOnOneHoldWithoutSpendingARepair(t *testing.T) {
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
	pipeline, _ := newPipeline(t, repository, tracker, provider, []string{"exit 0"})
	clock := &pausingClock{now: baseTime}
	pipeline = waiting(automatic(pipeline, provider), clock, 10*time.Minute, 10*time.Minute)
	pipeline.Config.Execution.TransientRelaunchesBeforeBlocking = 0
	pipeline.Config.Execution.UsageLimitUnknownResetPause = config.Duration(30 * time.Minute)
	holds := newReadingGuardStore(t)
	pipeline.ReadingGuard = holds
	reports := &fakeReports{}
	pipeline.Reports = reports

	var standing []runstate.LaunchSettingsHold
	clock.onSleep = func() {
		hold, found, err := holds.Standing()
		if err != nil || !found {
			t.Errorf("Standing() during the wait = %t, %v, want the hold recorded", found, err)
			return
		}
		standing = append(standing, hold)
	}
	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if clock.waited() != 2*30*time.Minute || len(standing) != 2 {
		t.Fatalf("waited %s over %d waits, want one probe interval for each refused review", clock.waited(), len(standing))
	}
	if last := standing[len(standing)-1]; last.Provider != domain.BackendClaudeCode || last.Refusals != 2 || last.Version != "2.1.400 (Claude Code)" {
		t.Fatalf("hold = %+v, want one hold on claude-code naming its version and counting both refusals", last)
	}
	if outcome.Integration == nil || !tracker.Closed || tracker.Blocked {
		t.Fatalf("outcome = %#v (blocked=%t), want the held review resumed to a landed change", outcome, tracker.Blocked)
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
