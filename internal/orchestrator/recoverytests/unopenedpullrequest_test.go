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
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A pull request the forge would not open, for a reason the harness does not
// recognise, stops the run with its change kept and leaves it for the
// development manager to decide, and the run's record and the note on its item
// say so in those words. An error from the forge that is on none of the lists
// of failures waited out is such a reason: nobody can tell from it whether
// asking again would work, so it is not waited out, and it is not left for a
// reader to guess that a person must act.
func TestAPullRequestThatCannotBeOpenedIsHeldForTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	repository, remote := testharness.PublishedRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	forge := &orchestratortest.Forge{Remote: remote, EnsureErr: errors.New("open pull request for yoyodyne/task failed with exit code 1: GraphQL: Something went wrong while executing your query (createPullRequest)")}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, testharness.ApproveVerdict)
	pipeline, store := testharness.NewPublishingPipeline(t, repository, tracker, provider, forge, []string{"exit 0"})
	pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

	outcome, err := pipeline.Run(context.Background(), "yoyodyne-task")
	if err == nil {
		t.Fatal("Run() error = nil, want the run stopped on the pull request the forge would not open")
	}
	state, loadErr := store.Load(outcome.RunID)
	if loadErr != nil {
		t.Fatalf("Load() error = %v", loadErr)
	}
	if state.Status != runstate.StatusFailed || state.StopClass != runstate.StopPublish {
		t.Fatalf("status = %s, stop = %s, want a failed run stopped while publishing", state.Status, state.StopClass)
	}
	if outcome.Preservation == nil || !outcome.Preservation.BranchPresent || !outcome.Preservation.WorktreePresent {
		t.Fatalf("preservation = %#v, want the change kept on its branch and in its worktree", outcome.Preservation)
	}
	if mover := readmodel.StoppageMover(state, nil, false); mover != readmodel.MoverDevelopmentManager {
		t.Fatalf("who moves next = %q, want the development manager", mover)
	}
	for _, record := range map[string]string{"the run's record": state.Failure, "the note on its item": tracker.Notes} {
		for _, want := range []string{"failed with exit code 1: GraphQL", "the change is kept on branch " + state.Branch, "the development manager decides what becomes of the run"} {
			if !strings.Contains(record, want) {
				t.Errorf("%q does not say %q", record, want)
			}
		}
	}
}

// A GitHub command killed or stopped at its time limit while opening the pull
// request is waited out and asked again, as it was when its record read "failed
// with exit code -1:", and the run lands once the forge answers.
func TestAKilledOrTimedOutForgeCommandIsStillWaitedOut(t *testing.T) {
	t.Parallel()

	for name, ended := range map[string]execution.ProcessResult{
		"killed":    {Status: execution.ProcessFailed, ExitCode: -1, Signal: "9 (killed)"},
		"timed out": {Status: execution.ProcessTimedOut, ExitCode: -1, Limit: 2 * time.Minute},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			repository, remote := testharness.PublishedRepository(t)
			tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
			failure := fmt.Errorf("open pull request for yoyodyne/task %s", execution.DescribeEnding(ended, nil, ""))
			forge := &orchestratortest.Forge{Remote: remote, EnsureOnce: failure}
			provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
				return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
			}, testharness.ApproveVerdict)
			pipeline, store := testharness.NewPublishingPipeline(t, repository, tracker, provider, forge, []string{"exit 0"})
			pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

			outcome, err := pipeline.Run(context.Background(), "yoyodyne-task")
			if err != nil {
				t.Fatalf("Run() error = %v, want %q waited out", err, failure)
			}
			if outcome.PullRequest == nil || !outcome.PullRequest.Merged {
				t.Fatalf("pull request = %#v, want the request opened on the second try and merged", outcome.PullRequest)
			}
			state, err := store.Load(outcome.RunID)
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if attempts := state.RetryAttempts(runstate.RetryOpenPullRequest); attempts != 1 {
				t.Fatalf("waits recorded while opening the pull request = %d, want the one failure waited out: %#v", attempts, state.Retries)
			}
		})
	}
}
