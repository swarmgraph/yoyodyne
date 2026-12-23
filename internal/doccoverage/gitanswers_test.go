package doccoverage

import (
	"context"
	"reflect"
	"strings"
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

// However many documents a reading asks about, each with a commit of its own,
// whether each is on the branch is answered from one listing of the branch's
// history, not two Git commands a commit; and the answers are Git's own.
func TestOneListingAnswersWhetherEveryCommitIsOnTheBranch(t *testing.T) {
	t.Parallel()

	r := newRepository(t)
	var commits []string
	for index := range 12 {
		commits = append(commits, r.commit(day.Add(time.Duration(index)*time.Hour), map[string]string{"internal/queue/order.go": strings.Repeat("x", index+1)}))
	}
	head := r.git("rev-parse", "HEAD")
	r.git("checkout", "-q", "-b", "aside", commits[3])
	aside := r.commit(day.Add(20*time.Hour), map[string]string{"internal/aside.go": "aside"})
	r.git("checkout", "-q", "-")
	runs := &atomic.Int64{}
	git := Git{Process: countingRunner{runs: runs}, Directory: r.dir}.remembering()

	ctx := context.Background()
	for _, commit := range commits {
		if on, err := git.OnBranch(ctx, commit, head); err != nil || !on {
			t.Fatalf("OnBranch(%s) = %v, %v, want on the branch", commit, on, err)
		}
	}
	for _, commit := range []string{aside, strings.Repeat("a", 40)} {
		if on, err := git.OnBranch(ctx, commit, head); err != nil || on {
			t.Fatalf("OnBranch(%s) = %v, %v, want not on the branch", commit, on, err)
		}
	}
	// A later commit asked against an earlier one is answered from the same
	// listing, as merge-base would answer it.
	if on, err := git.OnBranch(ctx, commits[5], commits[2]); err != nil || on {
		t.Fatalf("OnBranch(later, earlier) = %v, %v, want false", on, err)
	}
	if on, err := git.OnBranch(ctx, commits[2], commits[5]); err != nil || !on {
		t.Fatalf("OnBranch(earlier, later) = %v, %v, want true", on, err)
	}
	if runs.Load() != 1 {
		t.Fatalf("%d commits were checked with %d Git commands, want one", len(commits)+4, runs.Load())
	}
	// A commit outside the listed history, as a head, is asked of Git itself.
	if on, err := git.OnBranch(ctx, commits[3], aside); err != nil || !on {
		t.Fatalf("OnBranch(%s, aside) = %v, %v, want true", commits[3], on, err)
	}
}
