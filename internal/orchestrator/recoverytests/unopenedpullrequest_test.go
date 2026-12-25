package recoverytests

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

func TestExplorePullRequestNotOpened(t *testing.T) {
	repository, remote := testharness.PublishedRepository(t)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Task", Status: "open"}}
	forge := &orchestratortest.Forge{Remote: remote, EnsureErr: errors.New("open pull request for yoyodyne/task was killed by signal 9 (killed) and printed nothing")}
	provider := orchestratortest.RoleBackend(func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "feature.txt"), []byte("implemented\n"), 0o600)
	}, testharness.ApproveVerdict)
	pipeline, store := testharness.NewPublishingPipeline(t, repository, tracker, provider, forge, []string{"exit 0"})
	pipeline = testharness.Waiting(pipeline, &testharness.PausingClock{Instant: testharness.BaseTime}, 6*time.Hour, 6*time.Hour)

	outcome, err := pipeline.Run(context.Background(), "yoyodyne-task")
	t.Logf("err=%v", err)
	state, loadErr := store.Load(outcome.RunID)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	t.Logf("status=%s class=%s phase=%s failure=%q blocker=%q pres=%#v", state.Status, state.StopClass, state.Phase, state.Failure, state.Blocker, outcome.Preservation)
	t.Logf("mover=%v", readmodel.StoppageMover(state, nil, false))
	t.Logf("notes=%s", tracker.Notes)
	t.Fail()
}
