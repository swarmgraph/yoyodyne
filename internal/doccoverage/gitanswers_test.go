package doccoverage

import (
	"context"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// countingRunner runs each command as the operating system does, and counts
// them.
type countingRunner struct {
	runs *atomic.Int64
}

func (r countingRunner) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	r.runs.Add(1)
	return execution.OSProcessRunner{}.Run(ctx, command, observer)
}

// A reading asks Git each question once: whether a commit is on the branch,
// and which commits changed some paths since one, are answered from what it
// was told the first time, the same answer asking again gives.
func TestAReadingAsksGitEachQuestionOnce(t *testing.T) {
	t.Parallel()

	r := newRepository(t)
	first := r.commit(day, map[string]string{"internal/queue/order.go": "one"})
	r.commit(day.Add(time.Hour), map[string]string{"internal/queue/order.go": "two"})
	head := r.git("rev-parse", "HEAD")
	runs := &atomic.Int64{}
	git := Git{Process: countingRunner{runs: runs}, Directory: r.dir}.remembering()

	ctx := context.Background()
	on, err := git.OnBranch(ctx, first, head)
	if err != nil || !on {
		t.Fatalf("OnBranch() = %v, %v, want the first commit on the branch", on, err)
	}
	changes, err := git.ChangesSince(ctx, first, head, []string{"internal/queue"})
	if err != nil || len(changes) != 1 {
		t.Fatalf("ChangesSince() = %v, %v, want the one later commit", changes, err)
	}
	asked := runs.Load()
	again, _ := git.OnBranch(ctx, first, head)
	changedAgain, _ := git.ChangesSince(ctx, first, head, []string{"internal/queue"})
	if runs.Load() != asked || !again || !reflect.DeepEqual(changedAgain, changes) {
		t.Fatalf("asking again ran %d more command(s) and answered %v, %v; want none and the same answers", runs.Load()-asked, again, changedAgain)
	}
	if other, _ := git.ChangesSince(ctx, first, head, []string{"internal/elsewhere"}); len(other) != 0 || runs.Load() == asked {
		t.Fatalf("a different question was answered %v without asking Git", other)
	}
}
