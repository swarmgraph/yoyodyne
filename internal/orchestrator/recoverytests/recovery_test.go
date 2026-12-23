package recoverytests

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/recovery"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The failure this is about: on 2026-09-03 four runs died at their final publish
// or integrate step, each on one connection reset the next attempt would have
// survived, each with the work completed and some of it already reviewed. A
// single reset must no longer be able to record that as a failure.
func TestOneConnectionResetAtTheForgeNoLongerLosesCompletedWork(t *testing.T) {
	t.Parallel()

	for _, boundary := range []struct {
		name      string
		forge     func(remote string) *orchestratortest.Forge
		retriedAt string
	}{
		{
			name: "opening the pull request",
			forge: func(remote string) *orchestratortest.Forge {
				return &orchestratortest.Forge{Remote: remote, EnsureResets: 1}
			},
			retriedAt: runstate.RetryOpenPullRequest,
		},
		{
			name: "merging the pull request",
			forge: func(remote string) *orchestratortest.Forge {
				return &orchestratortest.Forge{Remote: remote, MergeResets: 1}
			},
			retriedAt: runstate.RetryMerge,
		},
	} {
		t.Run(boundary.name, func(t *testing.T) {
			t.Parallel()

			repository, remote := testharness.PublishedRepository(t)
			tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
			forge := boundary.forge(remote)
			provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
				return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
			}, testharness.ApproveVerdict)
			pipeline, store := testharness.NewPublishingPipeline(t, repository, tracker, provider, forge, []string{"exit 0"})
			pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

			outcome, err := pipeline.Run(context.Background(), "yoyodyne-task")
			if err != nil {
				t.Fatalf("Run() error = %v, want the reset waited out", err)
			}
			if outcome.PublishFailure != "" {
				t.Fatalf("publish failure = %q, want the reset to have cost nothing", outcome.PublishFailure)
			}
			if outcome.PullRequest == nil || !outcome.PullRequest.Merged {
				t.Fatalf("pull request = %#v, want the approved request merged", outcome.PullRequest)
			}
			// The retry is visible in the run's own record, with the interval it
			// waited: a wait nobody can see is a run that merely looks slow.
			state, err := store.Load(outcome.RunID)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if attempts := state.RetryAttempts(boundary.retriedAt); attempts != 1 {
				t.Fatalf("retries recorded at %q = %d, want exactly the one reset that was waited out: %#v",
					boundary.retriedAt, attempts, state.Retries)
			}
			retry := state.Retries[0]
			if retry.Attempt != 1 || retry.Delay() != recovery.Interval(1) {
				t.Errorf("retry = %#v, want the first interval of the backoff, %s", retry, recovery.Interval(1))
			}
			if !strings.Contains(retry.Failure, "Connection reset by peer") {
				t.Errorf("recorded failure = %q, want the transport's own words", retry.Failure)
			}
			if !strings.Contains(tracker.Notes, "Waited out a recoverable failure while "+boundary.retriedAt) {
				t.Errorf("the work item does not say the network was waited out:\n%s", tracker.Notes)
			}
		})
	}
}

// resettingPushWorktrees drops the connection under the first branch push, after
// the push itself has been made. That is the shape the real failure takes: the
// harness commits, the push goes out, and the reply never arrives — so the
// worktree is left clean and the retry is made against a worktree that has
// nothing more to commit.
type resettingPushWorktrees struct {
	orchestrator.WorktreeManager
	// reported is what each PublishBranch call answered with, so a test can hold
	// the retry's answer against the one the dropped attempt gave.
	reported []gitworktree.Publication
}

func (w *resettingPushWorktrees) PublishBranch(ctx context.Context, worktree gitworktree.Worktree, message string) (gitworktree.Publication, error) {
	publication, err := w.WorktreeManager.PublishBranch(ctx, worktree, message)
	w.reported = append(w.reported, publication)
	if err == nil && len(w.reported) == 1 {
		return publication, orchestratortest.ConnectionReset("push " + worktree.Branch)
	}
	return publication, err
}

// The push is the boundary whose retry rests on an assumption rather than on a
// documented contract: publishing again after a dropped push commits nothing,
// because the commit the dropped attempt made is already in the worktree, and
// answers with that same commit rather than reporting that the attempt changed
// nothing. An empty change is what publishAttempt treats as nothing to publish,
// so if that assumption were wrong the retry would silently skip opening the
// pull request and the run would publish nothing at all — a recoverable failure
// converted into an unrecoverable one, with no failure anywhere to say so.
func TestAResetPushIsRetriedAndDoesNotReadAsAnEmptyChange(t *testing.T) {
	t.Parallel()

	repository, remote := testharness.PublishedRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	forge := &orchestratortest.Forge{Remote: remote}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, testharness.ApproveVerdict)
	pipeline, store := testharness.NewPublishingPipeline(t, repository, tracker, provider, forge, []string{"exit 0"})
	pushes := &resettingPushWorktrees{WorktreeManager: pipeline.Worktrees}
	pipeline.Worktrees = pushes
	pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

	outcome, err := pipeline.Run(context.Background(), "yoyodyne-task")
	if err != nil {
		t.Fatalf("Run() error = %v, want the reset push waited out", err)
	}
	if len(pushes.reported) != 2 {
		t.Fatalf("branch pushes = %d, want the dropped one and the retry", len(pushes.reported))
	}
	// The assumption, asserted: the retry answered with the commit the dropped
	// attempt had already made, rather than reporting an empty change.
	dropped, retried := pushes.reported[0], pushes.reported[1]
	if retried.Commit == "" || retried.Commit != dropped.Commit {
		t.Fatalf("retried push reported %#v, want the commit %q the dropped push made", retried, dropped.Commit)
	}
	// And the publication actually happened, which is what an empty change would
	// have skipped without failing anything.
	if len(forge.Opened) != 1 {
		t.Fatalf("pull requests opened = %d, want the retry to have opened exactly one", len(forge.Opened))
	}
	if outcome.PullRequest == nil || !outcome.PullRequest.Merged || outcome.PublishFailure != "" {
		t.Fatalf("outcome = %#v, want a clean publication of the pushed commit", outcome.PullRequest)
	}
	if outcome.PullRequest.HeadCommit != dropped.Commit {
		t.Errorf("published head = %q, want the commit the dropped push made, %q", outcome.PullRequest.HeadCommit, dropped.Commit)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if attempts := state.RetryAttempts(runstate.RetryPublishBranch); attempts != 1 {
		t.Fatalf("retries recorded at the push = %d, want the one reset that was waited out: %#v", attempts, state.Retries)
	}
}

// Waiting is a gap in time, and evidence has to survive it. A merge reissued
// after a wait that can reach half an hour is a merge performed now, so the
// remote target has to be read now: an integration authorized by a check made
// before the wait is authorized by evidence a later change to the target branch
// may have invalidated, which is the case
// integration-requires-revision-bound-evidence names. The head commit pins the
// candidate and says nothing about the base, so nothing else here would catch a
// target that moved while the run waited.
func TestARetriedMergeVerifiesTheRemoteTargetAgainBeforeItIsAsked(t *testing.T) {
	t.Parallel()

	repository, remote := testharness.PublishedRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	// The first merge is dropped, and the target moves during the wait that
	// follows — the window a check made in front of the retry would leave open.
	forge := &orchestratortest.Forge{Remote: remote, MergeResets: 1}
	forge.AfterMergeReset = func() { testharness.DriftRemoteTarget(t, remote, "main") }
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, testharness.ApproveVerdict)
	pipeline, store := testharness.NewPublishingPipeline(t, repository, tracker, provider, forge, []string{"exit 0"})
	pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

	outcome, err := pipeline.Run(context.Background(), "yoyodyne-task")
	if err == nil {
		t.Fatal("Run() error = nil, want the target that moved during the wait to stop the run")
	}
	// The retry re-read the target and refused, so the forge was never asked to
	// merge into a branch it would have reconciled itself.
	if len(forge.Merges) != 0 {
		t.Fatalf("the harness merged into a target that moved while it waited: %#v", forge.Merges)
	}
	if !strings.Contains(outcome.PublishFailure, "check the remote target branch before merging") {
		t.Fatalf("publish failure = %q, want the re-read that refused the retried merge", outcome.PublishFailure)
	}
	if !outcome.Blocked || !tracker.Blocked {
		t.Fatalf("blocked = %t (tracker %t), want the divergence handed to a person", outcome.Blocked, tracker.Blocked)
	}
	// And the wait itself is on the record, so what happened reads as a reset
	// waited out and a target that moved underneath it rather than as a bare
	// divergence.
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if attempts := state.RetryAttempts(runstate.RetryMerge); attempts != 1 {
		t.Fatalf("retries recorded at the merge = %d, want the one reset that was waited out: %#v", attempts, state.Retries)
	}
}

// dyingReviewerBackend serves the developer once and then kills the first deaths
// reviewer invocations the way a dropped connection does, approving afterwards.
func dyingReviewerBackend(deaths int) *orchestratortest.Backend {
	provider := &orchestratortest.Backend{DeveloperSession: "developer-session", ReviewerSession: "reviewer-session"}
	killed := 0
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role != domain.RoleReviewer {
			if err := os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600); err != nil {
				return backend.RunResult{}, err
			}
			return backend.RunResult{
				Backend: domain.BackendClaudeCode, SessionID: provider.DeveloperSession,
				ResolvedModel: testharness.DeveloperResolved, FinalText: "implemented the work item",
				Process: execution.ProcessResult{Status: execution.ProcessSucceeded}, LastEvent: request.LastSequence,
			}, nil
		}
		if killed < deaths {
			killed++
			return backend.RunResult{
				Backend: domain.BackendClaudeCode, SessionID: provider.ReviewerSession,
				IsError: true, StopReason: "api_error", FinalText: testharness.ConnectionClosedMessage,
				TransientFailure: &backend.TransientFailure{Detail: "api_error: " + testharness.ConnectionClosedMessage},
				Process:          execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1},
				LastEvent:        request.LastSequence,
			}, nil
		}
		return backend.RunResult{
			Backend: domain.BackendClaudeCode, SessionID: provider.ReviewerSession,
			ResolvedModel: testharness.ReviewerResolved, FinalText: testharness.ApproveVerdict,
			Process: execution.ProcessResult{Status: execution.ProcessSucceeded}, LastEvent: request.LastSequence,
		}, nil
	}
	return provider
}

// The reviewer half of the provider recovery, which is the costliest case the
// rule covers: the change is built, checked, and waiting on the one invocation
// that has to happen before it can be promoted, so a dropped connection there
// stops a run with nothing at all wrong with its work. It shares the developer's
// relaunch budget and the developer's recovery window, and neither is charged to
// the change.
func TestARecoverableReviewerDeathCarriesOnPastTheRelaunchBudget(t *testing.T) {
	t.Parallel()

	repository := testharness.PipelineRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	// Four reviewer deaths against a budget of two: two relaunches, then two
	// waits, then the verdict.
	provider := dyingReviewerBackend(4)
	pipeline, store := testharness.NewAutomaticPipeline(t, repository, tracker, provider, []string{"exit 0"})
	pipeline.Config.Execution.TransientRelaunchesBeforeBlocking = 2
	pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v, want the dropped connections waited out", err)
	}
	if tracker.Blocked || outcome.Blocked {
		t.Fatalf("the run blocked the item: tracker=%t outcome=%t", tracker.Blocked, outcome.Blocked)
	}
	if outcome.Integration == nil || !outcome.WorkItemClosed {
		t.Fatalf("outcome = %#v, want the approved change promoted and the item closed", outcome)
	}
	if reviews := len(provider.RequestsForRole(domain.RoleReviewer)); reviews != 5 {
		t.Fatalf("reviewer invocations = %d, want the four deaths and the one that answered", reviews)
	}
	// The change was never handed back: nothing here is a fault in the work, so
	// neither the repair budget nor the developer is charged for it.
	if outcome.RepairAttempts != 0 {
		t.Errorf("repair attempts = %d, want the provider's weather charged to nobody", outcome.RepairAttempts)
	}
	if developers := len(provider.RequestsForRole(domain.RoleDeveloper)); developers != 1 {
		t.Errorf("developer invocations = %d, want the change developed once", developers)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	// The budget and the window are the same two the developer's deaths spend,
	// which is what stops a run alternating between the roles absorbing twice
	// what either is worth.
	if state.TransientRelaunches != 2 {
		t.Errorf("relaunches = %d, want the configured budget spent", state.TransientRelaunches)
	}
	if attempts := state.RetryAttempts(runstate.RetryProviderInvocation); attempts != 2 {
		t.Fatalf("provider retries = %d, want the two deaths past the budget: %#v", attempts, state.Retries)
	}
}

// trackerBusy is what the tracker's own client reports when `bd` produced no
// verdict at all — killed, or never completed. It is the store being contended
// rather than the store answering, and it is the specimen the product manager
// named when the tracker's write boundaries were joined to this item's set.
var trackerBusy = errors.New("bd close failed with status cancelled and exit code -1: signal: killed")

// The last boundary a run touches is the tracker, and it is the one where a
// transient failure costs the most: the change is promoted, the item is about to
// close, and a `bd` the store was too busy to run recorded all of that as a
// failed run. The writes a finishing run makes share one boundary and one window
// for the reason the remote target's three call sites do.
func TestATrackerWriteThatProducedNoVerdictIsWaitedOutRatherThanFailingTheRun(t *testing.T) {
	t.Parallel()

	repository := testharness.PipelineRepository(t)
	tracker := &orchestratortest.Tracker{
		Item:                 beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"},
		CompleteFailures:     1,
		TransientCompleteErr: trackerBusy,
	}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, testharness.ApproveVerdict)
	pipeline, store := testharness.NewAutomaticPipeline(t, repository, tracker, provider, []string{"exit 0"})
	pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v, want the busy store waited out", err)
	}
	// The whole point: work that was promoted closes as integrated rather than
	// being recorded as a failed run over a `bd` that never ran.
	if !outcome.WorkItemClosed || !tracker.Closed {
		t.Fatalf("work item closed = %t (tracker %t), want the integrated item closed", outcome.WorkItemClosed, tracker.Closed)
	}
	if outcome.Status != runstate.StatusSucceeded {
		t.Fatalf("status = %q, want the run to have succeeded", outcome.Status)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if attempts := state.RetryAttempts(runstate.RetryTrackerWrite); attempts != 1 {
		t.Fatalf("retries recorded at the tracker = %d, want the one refused write: %#v", attempts, state.Retries)
	}
	if !strings.Contains(state.Retries[0].Failure, "exit code -1") {
		t.Errorf("recorded failure = %q, want the tracker client's own words", state.Retries[0].Failure)
	}
}

// stalledTrackerRun runs one item to completion through a tracker that stalls
// the claim and the outcome note once each, and the closure twice.
func stalledTrackerRun(t *testing.T, landed bool) (*orchestratortest.Tracker, orchestrator.Outcome, runstate.State) {
	t.Helper()
	repository := testharness.PipelineRepository(t)
	tracker := &orchestratortest.Tracker{
		Item:                 beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"},
		ClaimFailures:        1,
		TransientClaimErr:    testharness.TrackerStalled,
		RecordFailures:       1,
		TransientRecordErr:   testharness.TrackerStalled,
		CompleteFailures:     2,
		TransientCompleteErr: testharness.TrackerStalled,
		LandsBeforeFailing:   landed,
	}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, testharness.ApproveVerdict)
	pipeline, store := testharness.NewAutomaticPipeline(t, repository, tracker, provider, []string{"exit 0"})
	pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v, want the stalled tracker waited out", err)
	}
	if outcome.Status != runstate.StatusSucceeded || !outcome.WorkItemClosed || !tracker.Closed {
		t.Fatalf("status = %q, closed = %t (tracker %t), want the run to finish and close its item", outcome.Status, outcome.WorkItemClosed, tracker.Closed)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	return tracker, outcome, state
}

// A claim, an outcome note, and a closure that each stalled before the tracker
// took them are read back, found missing, and made again: the run is not stopped
// by any of them, and each wait is on the run's record.
func TestATrackerWriteThatStallsBeforeLandingIsReadBackAndMadeAgain(t *testing.T) {
	t.Parallel()
	tracker, _, state := stalledTrackerRun(t, false)

	if claims := testharness.Calls(tracker, "claim"); claims != 1 {
		t.Errorf("claims landed = %d, want one", claims)
	}
	if records := testharness.Calls(tracker, "record"); records != 1 {
		t.Errorf("outcome notes appended = %d, want the one made again after the read-back: %q", records, tracker.NoteRecords)
	}
	if closes := testharness.Calls(tracker, "complete"); closes != 3 {
		t.Errorf("closures asked for = %d, want the two that stalled and the one that landed: %v", closes, tracker.Calls)
	}
	// Four refusals: the claim, the note, and the closure twice.
	if attempts := state.RetryAttempts(runstate.RetryTrackerWrite); attempts != 4 {
		t.Fatalf("retries recorded at the tracker = %d, want the four stalled writes: %#v", attempts, state.Retries)
	}
	if !strings.Contains(state.Retries[0].Failure, "whether the last write landed is not known") {
		t.Errorf("recorded failure = %q, want the tracker client's own words", state.Retries[0].Failure)
	}
}

// The same writes stalled after the tracker took them are read back, found to
// have landed, and never made a second time: one claim, one copy of the outcome
// note, and the closure answered by the read-back rather than by a second close.
func TestATrackerWriteThatStallsAfterLandingIsNeverMadeTwice(t *testing.T) {
	t.Parallel()
	tracker, _, state := stalledTrackerRun(t, true)

	if claims := testharness.Calls(tracker, "claim"); claims != 1 {
		t.Errorf("claims made = %d, want the one that landed and no second: %v", claims, tracker.Calls)
	}
	if records := testharness.Calls(tracker, "record"); records != 1 {
		t.Errorf("outcome notes appended = %d, want one copy: %q", records, tracker.NoteRecords)
	}
	if closes := testharness.Calls(tracker, "complete"); closes != 1 {
		t.Errorf("closures asked for = %d, want the one that landed and no second: %v", closes, tracker.Calls)
	}
	// One wait each, before the read-back that found the write had landed.
	if attempts := state.RetryAttempts(runstate.RetryTrackerWrite); attempts != 3 {
		t.Fatalf("retries recorded at the tracker = %d, want one per stalled write: %#v", attempts, state.Retries)
	}
}

// The conservative half at the same boundary: a tracker that answered is an
// answer, and asking again earns the same one. A run that could not close its
// item because the item is not there has to reach a person now.
func TestATrackerThatAnsweredIsNotWaitedOnAtAll(t *testing.T) {
	t.Parallel()

	repository := testharness.PipelineRepository(t)
	tracker := &orchestratortest.Tracker{
		Item:        beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"},
		CompleteErr: errors.New("bd close failed with status failed and exit code 1: issue yoyodyne-task not found"),
	}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, testharness.ApproveVerdict)
	pipeline, store := testharness.NewAutomaticPipeline(t, repository, tracker, provider, []string{"exit 0"})
	pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err == nil {
		t.Fatal("Run() error = nil, want the tracker's own answer to end the run")
	}
	if !strings.Contains(outcome.Failure, "not found") {
		t.Fatalf("failure = %q, want the tracker's own words", outcome.Failure)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if attempts := state.RetryAttempts(runstate.RetryTrackerWrite); attempts != 0 {
		t.Errorf("retries at the tracker = %d, want an answer reported at once: %#v", attempts, state.Retries)
	}
}

// A merge whose connection keeps dropping spends the boundary's own window
// first, every wait inside it and the last one at the cap. Past the window the
// run is not handed to a person for it any more: it waits for GitHub with the
// promotion lease given back and asks the merge again in place until GitHub
// answers (forgewait.go), and then lands with nothing outstanding.
func TestASpentRecoveryWindowAtTheMergeIsFollowedByWaitingForGitHub(t *testing.T) {
	t.Parallel()

	repository, remote := testharness.PublishedRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	// More resets than the window has room for, so the window is spent and the
	// wait for GitHub is what outlasts the rest.
	forge := &orchestratortest.Forge{Remote: remote, MergeResets: 40}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, testharness.ApproveVerdict)
	pipeline, store := testharness.NewPublishingPipeline(t, repository, tracker, provider, forge, []string{"exit 0"})
	pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

	outcome, err := pipeline.Run(context.Background(), "yoyodyne-task")
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if outcome.PublishFailure != "" || outcome.PullRequest == nil || !outcome.PullRequest.Merged {
		t.Fatalf("publish failure = %q, pull request = %#v; want the merge waited for and made", outcome.PublishFailure, outcome.PullRequest)
	}
	if outcome.ForgeWaited == nil || outcome.ForgeWaited.Tries == 0 {
		t.Fatalf("outcome wait = %#v, want the run to have waited for GitHub past the window", outcome.ForgeWaited)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	// Every wait is inside the window, and the last one reached the cap: a series
	// that stopped short of either would be bounding something else.
	waited := state.RetryWaited(runstate.RetryMerge)
	if waited > recovery.Window {
		t.Errorf("waited %s at the merge, which is past the %s window", waited, recovery.Window)
	}
	if attempts := state.RetryAttempts(runstate.RetryMerge); attempts < 15 {
		t.Errorf("retries at the merge = %d over %s; the window should buy the whole series", attempts, waited)
	}
	if last := state.Retries[len(state.Retries)-1]; last.Delay() != recovery.MaxInterval {
		t.Errorf("last interval = %s, want the %s cap", last.Delay(), recovery.MaxInterval)
	}
}

// The provider half of the same rule. The relaunch budget is the right bound for
// a provider dying in ways nobody can classify; a dropped connection is not one
// of those, so the run carries on past the budget rather than blocking an item
// whose change is already written.
func TestARecoverableProviderDeathCarriesOnPastTheRelaunchBudget(t *testing.T) {
	t.Parallel()

	repository := testharness.PipelineRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	// Four deaths against a budget of two: two relaunches, then two waits.
	provider := testharness.TransientDeathBackend(4, testharness.ApproveVerdict)
	pipeline, store := testharness.NewAutomaticPipeline(t, repository, tracker, provider, []string{"exit 0"})
	pipeline.Config.Execution.TransientRelaunchesBeforeBlocking = 2
	pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err != nil {
		t.Fatalf("Run() error = %v, want the dropped connections waited out", err)
	}
	if tracker.Blocked || outcome.Blocked {
		t.Fatalf("the run blocked the item: tracker=%t outcome=%t", tracker.Blocked, outcome.Blocked)
	}
	if attempts := len(requestsServed(provider, domain.RoleDeveloper)); attempts != 5 {
		t.Fatalf("developer invocations = %d, want the four deaths and the attempt that served the work", attempts)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	// The budget is spent exactly as configured and the recovery is counted apart
	// from it: they bound different things and a reader has to be able to tell
	// which one carried the run.
	if state.TransientRelaunches != 2 {
		t.Errorf("relaunches = %d, want the configured budget spent", state.TransientRelaunches)
	}
	if attempts := state.RetryAttempts(runstate.RetryProviderInvocation); attempts != 2 {
		t.Fatalf("provider retries = %d, want the two deaths past the budget: %#v", attempts, state.Retries)
	}
	// The session is the whole reason a relaunch is worth taking, and a wait past
	// the budget must not drop it.
	if state.ProviderSessionID != provider.DeveloperSessionID() {
		t.Errorf("session = %q, want the reissued attempts to have continued %q", state.ProviderSessionID, provider.DeveloperSessionID())
	}
}

// The conservative half: a death the harness cannot classify keeps the behavior
// it always had, so the relaunch budget goes on being the bound for everything
// the recoverable classes do not name.
func TestAnUnclassifiableProviderDeathStillBlocksOnTheRelaunchBudget(t *testing.T) {
	t.Parallel()

	repository := testharness.PipelineRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	provider := testharness.OpaqueDeathBackend(10, testharness.ApproveVerdict)
	pipeline, store := testharness.NewAutomaticPipeline(t, repository, tracker, provider, []string{"exit 0"})
	pipeline.Config.Execution.TransientRelaunchesBeforeBlocking = 2

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err == nil {
		t.Fatal("Run() error = nil, want the budget to stop a death nothing classifies")
	}
	if !outcome.Blocked {
		t.Fatalf("outcome = %#v, want the item blocked", outcome)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(state.Retries) != 0 {
		t.Errorf("retries = %#v, want none: nothing here was classified as recoverable", state.Retries)
	}
	if state.StopClass != runstate.StopRelaunchBudget || outcome.StopClass != state.StopClass {
		t.Errorf("saved cause = %q, outcome cause = %q; want the relaunch budget", state.StopClass, outcome.StopClass)
	}
}

// The AI provider's window is thirty minutes on the clock from the first wait,
// not the two hours the forge, the remote and the tracker keep, because every
// ask there is a full paid invocation. A connection that comes back at 29
// minutes is still asked, on the last wait cut to end at the window's edge.
func TestAProviderDropThatRecoversAt29MinutesIsCarriedOn(t *testing.T) {
	t.Parallel()
	outcome, state, clock, _, err := runProviderDownUntil(t, 29*time.Minute)
	if err != nil || outcome.Blocked {
		t.Fatalf("Run() = blocked %t, %v; want the drop waited out inside thirty minutes", outcome.Blocked, err)
	}
	if outcome.Integration == nil || !outcome.WorkItemClosed {
		t.Fatalf("outcome = %#v, want the change promoted and the item closed", outcome)
	}
	if waited := clock.Instant.Sub(testharness.BaseTime); waited > recovery.ProviderWindow {
		t.Errorf("the run waited %s at the provider, want no more than %s", waited, recovery.ProviderWindow)
	}
	if attempts := state.RetryAttempts(runstate.RetryProviderInvocation); attempts < 2 {
		t.Errorf("provider retries = %d, want the series taken: %#v", attempts, state.Retries)
	}
}

// Still down at 31 minutes, the run stops outside the work with its change kept
// and nothing charged, and the stop says it was the AI provider, how many times
// it was asked, and that the thirty-minute window ran out.
func TestAProviderDropStillDownAt31MinutesStopsOnTheThirtyMinuteWindow(t *testing.T) {
	t.Parallel()
	outcome, state, clock, blocker, err := runProviderDownUntil(t, 31*time.Minute)
	if err == nil || !outcome.Blocked {
		t.Fatalf("Run() = blocked %t, %v; want the spent window to stop the run", outcome.Blocked, err)
	}
	if state.StopClass != runstate.StopRecoveryWindow || outcome.StopClass != state.StopClass {
		t.Fatalf("saved cause = %q, outcome cause = %q; want the recovery window", state.StopClass, outcome.StopClass)
	}
	if waited := clock.Instant.Sub(testharness.BaseTime); waited != recovery.ProviderWindow {
		t.Errorf("the run stopped %s after the first wait, want exactly %s", waited, recovery.ProviderWindow)
	}
	if waited := state.RetryWaited(runstate.RetryProviderInvocation); waited >= recovery.Window {
		t.Errorf("waited %s at the provider; the two-hour window must not apply there", waited)
	}
	if !runstate.StopKeptOutOfHoldAfter(state.StopClass, state.Retries) {
		t.Error("the spent provider window counts toward the hold; want it outside the work")
	}
	if outcome.RepairAttempts != 0 {
		t.Errorf("repair attempts = %d, want nothing charged", outcome.RepairAttempts)
	}
	if state.Branch == "" || state.WorktreePath == "" {
		t.Errorf("branch %q, worktree %q; want the change kept", state.Branch, state.WorktreePath)
	}
	attempts := state.RetryAttempts(runstate.RetryProviderInvocation)
	for _, want := range []string{"The AI provider kept dropping the connection", fmt.Sprintf("asked again %d time(s)", attempts), "thirty-minute window"} {
		if !strings.Contains(outcome.Failure, want) {
			t.Errorf("failure %q does not say %q", outcome.Failure, want)
		}
		if !strings.Contains(blocker, want) {
			t.Errorf("blocker %q does not say %q", blocker, want)
		}
	}
}

// runProviderDownUntil runs an item whose developer's connection drops on every
// invocation until downFor has passed on the controlled clock, and is served
// after that. The clock moves only when the harness waits, so the first drop is
// met at testharness.BaseTime.
func runProviderDownUntil(t *testing.T, downFor time.Duration) (orchestrator.Outcome, runstate.State, *testharness.PausingClock, string, error) {
	t.Helper()
	repository := testharness.PipelineRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	clock := &testharness.PausingClock{Instant: testharness.BaseTime}
	provider := testharness.TransientDeathBackend(1<<30, testharness.ApproveVerdict)
	served := testharness.TransientDeathBackend(0, testharness.ApproveVerdict)
	dying := provider.Respond
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleDeveloper && clock.Instant.Before(testharness.BaseTime.Add(downFor)) {
			return dying(request)
		}
		return served.Respond(request)
	}
	pipeline, store := testharness.NewAutomaticPipeline(t, repository, tracker, provider, []string{"exit 0"})
	pipeline.Config.Execution.TransientRelaunchesBeforeBlocking = 2
	pipeline = testharness.Waiting(pipeline, clock, 6*time.Hour, 6*time.Hour)
	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	state, loadErr := store.Load(outcome.RunID)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	return outcome, state, clock, tracker.BlockReason, err
}

// A process that dies mid-wait must come back to the window it had already
// spent. Without this the recovery is unbounded across restarts, which is the
// difference between waiting a network out and never stopping.
func TestARestartCannotBuyAFreshRecoveryWindow(t *testing.T) {
	t.Parallel()

	state := runstate.State{}
	spent := time.Duration(0)
	for attempt := 1; ; attempt++ {
		delay := recovery.Interval(attempt)
		if spent+delay > recovery.Window {
			break
		}
		state.Retries = append(state.Retries, runstate.Retry{
			Boundary: runstate.RetryMerge, Attempt: attempt,
			DelaySeconds: int64(delay / time.Second), At: testharness.BaseTime,
		})
		spent += delay
	}
	if got := state.RetryWaited(runstate.RetryMerge); got != spent {
		t.Fatalf("RetryWaited() = %s, want the %s the record carries", got, spent)
	}
	// Read back off the record, the next attempt is past the window rather than
	// the first of a new series.
	next := state.RetryAttempts(runstate.RetryMerge) + 1
	if spent+recovery.Interval(next) <= recovery.Window {
		t.Fatalf("attempt %d still fits in the window after %s; the record is not bounding anything", next, spent)
	}
	// A boundary this run has not met yet keeps its own window, because a network
	// that dropped a push says nothing about a merge.
	if waited := state.RetryWaited(runstate.RetryPublishBranch); waited != 0 {
		t.Errorf("the push boundary has waited %s, want a window of its own", waited)
	}
}

// Nothing that is an answer about the work may be turned into a wait, whichever
// boundary it arrives at. This is the assertion that the wrapping is a wait
// around the existing behavior rather than a second opinion about it.
func TestAForgeRefusalIsReportedAtOnceRatherThanRetried(t *testing.T) {
	t.Parallel()

	repository, remote := testharness.PublishedRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	refusal := errors.New("the forge refused to merge pull request 1 with the merge method: the pull request conflicts with the base branch (DIRTY)")
	forge := &orchestratortest.Forge{Remote: remote, MergeErr: refusal}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, testharness.ApproveVerdict)
	pipeline, store := testharness.NewPublishingPipeline(t, repository, tracker, provider, forge, []string{"exit 0"})
	pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

	outcome, err := pipeline.Run(context.Background(), "yoyodyne-task")
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if !strings.Contains(outcome.PublishFailure, "conflicts with the base branch") {
		t.Fatalf("publish failure = %q, want the forge's own refusal", outcome.PublishFailure)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(state.Retries) != 0 {
		t.Errorf("retries = %#v, want a refusal reported at once", state.Retries)
	}
}

// requestsServed is every invocation provider served for role. It reads through
// the accessor both sets of fakes answer, because the backend a shared helper
// builds may be either.
func requestsServed(provider testharness.RecordingBackend, role domain.AgentRole) []backend.RunRequest {
	var matching []backend.RunRequest
	for _, request := range provider.RequestsMade() {
		if request.Role == role {
			matching = append(matching, request)
		}
	}
	return matching
}

// A person asking a run to stop while it waits on the tracker ends the wait:
// the stop is honoured at the next time the run asks, and nothing else is made.
func TestARunWaitingOnTheTrackerHonoursAStopRequest(t *testing.T) {
	t.Parallel()
	repository := testharness.PipelineRepository(t)
	tracker := &orchestratortest.Tracker{
		Item:              beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"},
		ClaimFailures:     1 << 20,
		TransientClaimErr: testharness.TrackerStalled,
	}
	developers := 0
	provider := orchestratortest.RoleBackend(func(backend.RunRequest) error {
		developers++
		return nil
	}, testharness.ApproveVerdict)
	pipeline, store := testharness.NewAutomaticPipeline(t, repository, tracker, provider, []string{"exit 0"})
	clock := &testharness.PausingClock{Instant: testharness.BaseTime}
	pipeline = testharness.Waiting(pipeline, clock, 6*time.Hour, 6*time.Hour)
	saved := &testharness.LastSaved{StateStore: pipeline.Store}
	pipeline.Store = saved
	asked := false
	clock.OnSleep = func() {
		if asked || saved.Last.TrackerPause == nil {
			return
		}
		asked = true
		if err := store.RecordStop(runstate.StopRequest{
			SchemaVersion: runstate.StopSchemaVersion,
			ProductID:     "yoyodyne",
			RunID:         saved.Last.RunID,
			WorkItemID:    tracker.Item.ID,
			RequestedAt:   testharness.BaseTime,
			Reason:        "stop waiting on the tracker",
		}); err != nil {
			t.Errorf("RecordStop() error = %v", err)
		}
	}

	outcome, err := pipeline.Run(context.Background(), tracker.Item.ID)
	if err == nil && outcome.Status != runstate.StatusCancelled {
		t.Fatalf("Run() = %q, %v, want the run stopped", outcome.Status, err)
	}
	if !asked || developers != 0 || tracker.Claimed {
		t.Fatalf("stop asked %t, developers = %d, claimed = %t, want the wait ended with nothing made", asked, developers, tracker.Claimed)
	}
	state, err := store.Load(outcome.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !state.Status.Terminal() || state.TrackerPause != nil {
		t.Fatalf("status = %q, park = %#v, want the run ended with no park left on it", state.Status, state.TrackerPause)
	}
}
