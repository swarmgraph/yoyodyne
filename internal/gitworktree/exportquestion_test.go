package gitworktree

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// trackedQuestionRunner answers the question whether the export is tracked
// from its list of results, one per time it is asked, and runs every other Git
// command for real. Once the list is spent it asks the real Git too.
type trackedQuestionRunner struct {
	execution.ProcessRunner
	mu      sync.Mutex
	answers []execution.ProcessResult
	asked   int
}

func (r *trackedQuestionRunner) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	if !slices.Contains(command.Args, "ls-files") || !slices.Contains(command.Args, exportPath) || slices.Contains(command.Args, "-v") {
		return r.ProcessRunner.Run(ctx, command, observer)
	}
	r.mu.Lock()
	r.asked++
	var answer *execution.ProcessResult
	if len(r.answers) > 0 {
		answer = &r.answers[0]
		r.answers = r.answers[1:]
	}
	r.mu.Unlock()
	if answer == nil {
		return r.ProcessRunner.Run(ctx, command, observer)
	}
	return *answer, nil
}

func (r *trackedQuestionRunner) times() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.asked
}

// The run that stopped asked whether the export was tracked, and Git exited 0
// having printed nothing on stderr; what stopped it was the runner's label on
// that answer, not the answer. Git's exit code is what decides, so a
// successful, empty answer is "not tracked" and setup carries on.
func TestASuccessfulEmptyAnswerToWhetherTheExportIsTrackedLetsSetupContinue(t *testing.T) {
	t.Parallel()
	for _, status := range []execution.ProcessStatus{execution.ProcessSucceeded, execution.ProcessTimedOut, execution.ProcessCancelled} {
		t.Run(string(status), func(t *testing.T) {
			t.Parallel()
			repository := newExportRepository(t)
			manager := newExportManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
			writeFile(t, repository, exportPath, currentExport)
			runner := &trackedQuestionRunner{ProcessRunner: manager.runner, answers: []execution.ProcessResult{{Status: status, ExitCode: 0}}}
			manager.runner = runner

			worktree, err := manager.Create(context.Background(), CreateRequest{RunID: testRunID, WorkItemID: "yoyodyne-lggwp", BaseRef: "HEAD", TargetBranch: "main"})
			if err != nil {
				t.Fatalf("Create() error = %v, want setup to continue on an empty successful answer", err)
			}
			if runner.times() != 1 {
				t.Fatalf("the question was asked %d times, want once: an answer is not asked again", runner.times())
			}
			// Not tracked and not ignored, so nothing is copied: the worktree keeps
			// what its commit carries and holds nothing the run did not write.
			if content := readFile(t, worktree.Path, exportPath); content != committedExport {
				t.Fatalf("worktree export = %q, want the committed copy %q", content, committedExport)
			}
		})
	}
}

// A Git that answered exit 0 and named the path is "tracked" whatever label
// the runner put on it, so the copy is refreshed and held out of the change.
func TestAnAnswerNamingTheExportIsTrackedWhateverTheRunnersLabel(t *testing.T) {
	t.Parallel()
	repository := newExportRepository(t)
	manager := newExportManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
	writeFile(t, repository, exportPath, currentExport)
	manager.runner = &trackedQuestionRunner{ProcessRunner: manager.runner, answers: []execution.ProcessResult{{Status: execution.ProcessTimedOut, ExitCode: 0, Stdout: exportPath + "\x00"}}}

	worktree, err := manager.Create(context.Background(), CreateRequest{RunID: testRunID, WorkItemID: "yoyodyne-lggwp", BaseRef: "HEAD", TargetBranch: "main"})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if content := readFile(t, worktree.Path, exportPath); content != currentExport {
		t.Fatalf("worktree export = %q, want the primary checkout's copy %q", content, currentExport)
	}
	if held, err := manager.heldOutOfChange(context.Background(), worktree.Path, exportPath); err != nil || !held {
		t.Fatalf("heldOutOfChange() = %v, %v; want the tracked export held out of the change", held, err)
	}
}

// A Git that gave no answer is asked once more, and the second answer is used.
func TestAGitThatGaveNoAnswerIsAskedOnceMore(t *testing.T) {
	t.Parallel()
	repository := newExportRepository(t)
	manager := newExportManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
	writeFile(t, repository, exportPath, currentExport)
	runner := &trackedQuestionRunner{ProcessRunner: manager.runner, answers: []execution.ProcessResult{{Status: execution.ProcessTimedOut, ExitCode: -1}}}
	manager.runner = runner

	worktree, err := manager.Create(context.Background(), CreateRequest{RunID: testRunID, WorkItemID: "yoyodyne-lggwp", BaseRef: "HEAD", TargetBranch: "main"})
	if err != nil {
		t.Fatalf("Create() error = %v, want the second, real answer used", err)
	}
	if runner.times() != 2 {
		t.Fatalf("the question was asked %d times, want twice", runner.times())
	}
	if content := readFile(t, worktree.Path, exportPath); content != currentExport {
		t.Fatalf("worktree export = %q, want the primary checkout's copy %q", content, currentExport)
	}
}

// Two failures stop setup, saying in plain words what was asked and how each
// try ended, and nothing asks a third time.
func TestAGitThatFailsTwiceStopsSetupSayingWhy(t *testing.T) {
	t.Parallel()
	repository := newExportRepository(t)
	manager := newExportManager(t, repository, filepath.Join(t.TempDir(), "worktrees"))
	writeFile(t, repository, exportPath, currentExport)
	runner := &trackedQuestionRunner{ProcessRunner: manager.runner, answers: []execution.ProcessResult{
		{Status: execution.ProcessTimedOut, ExitCode: -1},
		{Status: execution.ProcessFailed, ExitCode: 128, Stderr: "fatal: index file corrupt\n"},
	}}
	manager.runner = runner

	_, err := manager.Create(context.Background(), CreateRequest{RunID: testRunID, WorkItemID: "yoyodyne-lggwp", BaseRef: "HEAD", TargetBranch: "main"})
	if err == nil {
		t.Fatal("Create() succeeded on two failed answers")
	}
	if runner.times() != 2 {
		t.Fatalf("the question was asked %d times, want twice", runner.times())
	}
	for _, want := range []string{
		"Git was asked twice whether .beads/issues.jsonl is tracked in the run's worktree and gave no answer either time",
		"the first time Git was stopped at its time limit with exit code -1 and printed nothing",
		"the second time Git exited with exit code 128: fatal: index file corrupt",
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to say %q", err, want)
		}
	}
}
