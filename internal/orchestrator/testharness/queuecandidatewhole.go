package testharness

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// GoModuleChange makes the repository a Go module with one package and returns
// a developer that changes that package, so the checks before review are
// narrowed to it.
func GoModuleChange(t *testing.T, repository string) func(backend.RunRequest) error {
	t.Helper()
	WriteCommitted(t, repository, "go.mod", "module example.com/project\n")
	WriteCommitted(t, repository, "internal/checks/runner.go", "package checks\n")
	return func(request backend.RunRequest) error {
		return os.WriteFile(filepath.Join(request.WorkingDirectory, "internal", "checks", "narrow.go"), []byte("package checks\n\nconst narrowed = true\n"), 0o600)
	}
}

// ToldCheck is a check that appends what it was told the change touches to a
// file, and the file.
func ToldCheck(t *testing.T) (string, string) {
	t.Helper()
	told := filepath.Join(t.TempDir(), "told.txt")
	return `printf '%s\n' "$` + checks.ChangedGoPackagesVariable + `" >> ` + told, told
}

func ReadTold(t *testing.T, told string) []string {
	t.Helper()
	read, err := os.ReadFile(told)
	if err != nil {
		t.Fatalf("the check did not write what it was told: %v", err)
	}
	return strings.Fields(string(read))
}

func NewGoQueueRun(t *testing.T) (*QueueRun, string) {
	t.Helper()
	repository := PipelineRepository(t)
	develop := GoModuleChange(t, repository)
	tracker := &orchestratortest.Tracker{Item: beads.WorkItem{ID: "yoyodyne-task", Title: "Change one package", Status: "open"}}
	provider := orchestratortest.RoleBackend(develop, ApproveVerdict, ApproveVerdict, ApproveVerdict)
	check, told := ToldCheck(t)
	pipeline, runs := NewAutomaticPipeline(t, repository, tracker, provider, []string{check})
	queue, err := runstate.NewMergeQueueStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	pipeline.MergeQueue = queue
	return &QueueRun{Repository: repository, Tracker: tracker, Pipeline: pipeline, Runs: runs, Queue: queue}, told
}
