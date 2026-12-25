package recoverytests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A pull request the forge would not open, for a reason the harness does not
// recognise, stops the run with its change kept and leaves it for the
// development manager to decide, and the run's record and the note on its item
// say so in those words. A forge command killed with nothing printed is such a
// reason: nobody can tell from it whether asking again would work, so it is not
// waited out, and it is not left for a reader to guess that a person must act.
func TestAPullRequestThatCannotBeOpenedIsHeldForTheDevelopmentManager(t *testing.T) {
	t.Parallel()

	repository, remote := testharness.PublishedRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	forge := &orchestratortest.Forge{Remote: remote, EnsureErr: errors.New("open pull request for yoyodyne/task was killed by signal 9 (killed), and printed nothing")}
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
		for _, want := range []string{"killed by signal 9", "the change is kept on branch " + state.Branch, "the development manager decides what becomes of the run"} {
			if !strings.Contains(record, want) {
				t.Errorf("%q does not say %q", record, want)
			}
		}
	}
}
