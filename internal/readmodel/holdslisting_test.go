package readmodel

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// countingRunner starts real processes and counts them.
type countingRunner struct {
	execution.OSProcessRunner
	started atomic.Int64
}

func (r *countingRunner) Run(ctx context.Context, command execution.Command, observer execution.OutputObserver) (execution.ProcessResult, error) {
	r.started.Add(1)
	return r.OSProcessRunner.Run(ctx, command, observer)
}

// askedPerRun is a repository that can only be asked about one run at a time.
type askedPerRun struct{ manager *gitworktree.Manager }

func (a askedPerRun) Survives(ctx context.Context, worktree gitworktree.Worktree) (gitworktree.Survival, error) {
	return a.manager.Survives(ctx, worktree)
}

// itemStoppages is fakeStoppages that lists one item's runs, and says whether
// every run was read.
type itemStoppages struct {
	fakeStoppages
	readWhole *bool
}

func (s itemStoppages) Recorded() ([]runstate.State, error) {
	*s.readWhole = true
	return s.fakeStoppages.Recorded()
}

func (s itemStoppages) Runs(workItemID string) ([]runstate.State, error) {
	var own []runstate.State
	for _, run := range s.runs {
		if run.WorkItemID == workItemID {
			own = append(own, run)
		}
	}
	return own, nil
}

// stoppedRunsInARepository is count stopped runs, each of its own item, over a
// real repository. In turn, a run has its branch alone, its checkout alone, and
// neither: heldBecause says what a hold on it has to name, and "" for no hold.
func stoppedRunsInARepository(t *testing.T, count int) (*gitworktree.Manager, *countingRunner, []runstate.State, map[string]string) {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repository, worktrees := filepath.Join(base, "repository"), filepath.Join(base, "worktrees")
	git := func(stdin string, arguments ...string) string {
		command := exec.Command("git", arguments...)
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		command.Stdin = strings.NewReader(stdin)
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", arguments, err, output)
		}
		return strings.TrimSpace(string(output))
	}
	git("", "init", "--quiet", "--initial-branch=main", repository)
	git("", "-C", repository, "commit", "--allow-empty", "--quiet", "-m", "seed")
	head := git("", "-C", repository, "rev-parse", "HEAD")

	var runs []runstate.State
	var refs strings.Builder
	heldBecause := map[string]string{}
	for index := range count {
		workItemID, short := fmt.Sprintf("yoyodyne-%d", index), fmt.Sprintf("%08x", index)
		run := preservedRun("run-"+short+strings.Repeat("0", 24), workItemID, noon)
		run.Branch = "yoyodyne/" + workItemID + "/" + short
		run.WorktreePath = filepath.Join(worktrees, workItemID+"-"+short)
		run.BaseCommit = head
		runs = append(runs, run)
		switch index % 3 {
		case 0:
			fmt.Fprintf(&refs, "create refs/heads/%s %s\n", run.Branch, head)
			heldBecause[workItemID] = "(branch checked and there)"
		case 1:
			if err := os.MkdirAll(run.WorktreePath, 0o700); err != nil {
				t.Fatal(err)
			}
			heldBecause[workItemID] = "(worktree checked and there)"
		default:
			heldBecause[workItemID] = ""
		}
	}
	git(refs.String(), "-C", repository, "update-ref", "--stdin")
	runner := &countingRunner{}
	manager, err := gitworktree.New(gitworktree.Options{Runner: runner, RepositoryRoot: repository, WorktreeRoot: worktrees, Timeout: 2 * time.Minute})
	if err != nil {
		t.Fatalf("gitworktree.New() error = %v", err)
	}
	return manager, runner, runs, heldBecause
}

// One reading starts one Git process however many stopped runs it looks at.
func TestAReadingOfHeldItemsStartsAsManyGitProcessesForTenTimesTheRuns(t *testing.T) {
	t.Parallel()
	for _, count := range []int{12, 120} {
		manager, runner, runs, _ := stoppedRunsInARepository(t, count)
		if _, err := HeldForAPerson(context.Background(), fakeStoppages{runs: runs}, recordedDecisions{}, manager, nil); err != nil {
			t.Fatalf("HeldForAPerson() error = %v", err)
		}
		if started := runner.started.Load(); started != 1 {
			t.Errorf("one reading over %d stopped runs started %d Git processes, want 1", count, started)
		}
	}
}

// What is held, and in what words, is the same answered from the listing as
// asked of Git a run at a time, and the same read for one item alone.
func TestTheListingHoldsTheSameRunsAsAskingGitAboutEach(t *testing.T) {
	t.Parallel()
	manager, _, runs, heldBecause := stoppedRunsInARepository(t, 9)
	ctx, readWhole := context.Background(), false
	stoppages := itemStoppages{fakeStoppages: fakeStoppages{runs: runs}, readWhole: &readWhole}
	listed, err := HeldForAPerson(ctx, stoppages, recordedDecisions{}, manager, nil)
	if err != nil {
		t.Fatalf("HeldForAPerson() from the listing error = %v", err)
	}
	asked, err := HeldForAPerson(ctx, stoppages, recordedDecisions{}, askedPerRun{manager}, nil)
	if err != nil {
		t.Fatalf("HeldForAPerson() asking about each run error = %v", err)
	}
	readWhole = false
	for workItemID, because := range heldBecause {
		hold, held := listed.Holding(workItemID)
		if held != (because != "") || !strings.Contains(hold.Reason, because) {
			t.Errorf("%s held = %v for %q, want it held only where something is left, naming %q", workItemID, held, hold.Reason, because)
		}
		if before, _ := asked.Holding(workItemID); before != hold {
			t.Errorf("%s from the listing = %#v, and asked of Git alone = %#v", workItemID, hold, before)
		}
		alone, err := ItemHeldForAPerson(ctx, stoppages, recordedDecisions{}, manager, nil, workItemID)
		if err != nil {
			t.Fatalf("ItemHeldForAPerson(%s) error = %v", workItemID, err)
		}
		if one, _ := alone.Holding(workItemID); one != hold {
			t.Errorf("%s read alone = %#v, and in the whole reading = %#v", workItemID, one, hold)
		}
	}
	if readWhole {
		t.Error("reading one item's hold read every run on record")
	}
}

// A decision naming another item's run is accounted for by that run's record,
// so the item read alone still says what the whole reading says.
func TestAnItemReadAloneAccountsForADecisionAboutAnotherItemsRun(t *testing.T) {
	t.Parallel()
	const item = "yoyodyne-1"
	other := preservedRun("run-other", "yoyodyne-2", noon)
	stoppages := itemStoppages{fakeStoppages: fakeStoppages{runs: []runstate.State{preservedRun("run-own", item, noon), other}}, readWhole: new(bool)}
	decisions := recordedDecisions{item: {Decisions: []runstate.TriageDecision{{
		Decision: runstate.TriageDecisionRerun, RunID: other.RunID, DecidedAt: noon.Add(time.Hour),
	}}}}
	whole, err := HeldForAPerson(context.Background(), stoppages, decisions, nil, nil)
	if err != nil {
		t.Fatalf("HeldForAPerson() error = %v", err)
	}
	alone, err := ItemHeldForAPerson(context.Background(), stoppages, decisions, nil, nil, item)
	if err != nil {
		t.Fatalf("ItemHeldForAPerson() error = %v", err)
	}
	if want, got := heldReason(t, whole, item), heldReason(t, alone, item); got != want || !strings.Contains(got, "belongs to yoyodyne-2") {
		t.Errorf("the item read alone is held for %q, want %q", got, want)
	}
}
