package orchestrator

// While GitHub holds a merge the queue asked for, every pass asks GitHub what
// the merge is waiting on and keeps the answer on the entry. A withdrawal for
// waiting too long names what GitHub last said; a read that failed is kept as
// a failure and not counted as GitHub holding the merge; and a required check
// that failed ends the wait at once.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// recordedGitHub answers the GitHub client's merge-wait question with a reply
// recorded under internal/publish/testdata/mergewait, or fails it with the
// message given, as the gh command line does when GitHub cannot be reached.
type recordedGitHub struct {
	reply  string
	refuse string
	asked  int
}

func (r *recordedGitHub) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	joined := strings.Join(command.Args, " ")
	switch {
	case strings.Contains(joined, "remote get-url"):
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "https://example.invalid/acme/thing\n"}, nil
	case strings.Contains(joined, "mergeStateStatus"):
		r.asked++
		if r.refuse != "" {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: r.refuse}, nil
		}
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: r.reply}, nil
	}
	return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "not recorded: " + joined}, nil
}

func recordedReply(t *testing.T, name string) string {
	t.Helper()
	reply, err := os.ReadFile(filepath.Join("..", "publish", "testdata", "mergewait", name))
	if err != nil {
		t.Fatalf("read the recorded reply %s: %v", name, err)
	}
	return string(reply)
}

// heldMergeFixture is a merge GitHub holds for the queue's first entry, with
// the promoter asking GitHub through gh answered from a recording.
func heldMergeFixture(t *testing.T, github *recordedGitHub) (*promotionFixture, *withdrawingForge, *recordingRepair) {
	t.Helper()
	f, withdrawer, _ := queuedMergeFixture(t)
	repair := &recordingRepair{}
	f.promoter.Repair = repair
	f.promoter.Waits, f.promoter.Readings = onCandidate{f: f, waits: publish.GitHub{Runner: github}}, f.queue
	return f, withdrawer, repair
}

// onCandidate answers as waits does, reporting the checks for the candidate's
// own commit where the answer names no head, as GitHub does for a pull request
// whose head is the candidate.
type onCandidate struct {
	f     *promotionFixture
	waits MergeQueueMergeWaits
}

func (w onCandidate) MergeWait(ctx context.Context, number int) (publish.MergeWait, error) {
	wait, err := w.waits.MergeWait(ctx, number)
	if err == nil && wait.HeadCommit == "" {
		wait.HeadCommit = currentCandidate(w.f)
	}
	return wait, err
}

// passAt runs a pass whose driver reads the time as now plus ahead, with the
// limit on a held merge's wait set to an hour.
func (f *promotionFixture) passAt(ahead time.Duration) runstate.MergeQueuePass {
	f.t.Helper()
	f.worker.Pipeline.Config.Triage.StuckMergeAge = config.Duration(time.Hour)
	driver := f.driver()
	driver.Now = func() time.Time { return time.Now().Add(ahead) }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return driver.Pass(ctx, queueKey)
}

func (f *promotionFixture) forgeReading() runstate.MergeQueueForgeReading {
	f.t.Helper()
	reading, found, err := f.queue.ForgeReading(queueKey, f.entry.EntryID)
	if err != nil || !found {
		f.t.Fatalf("ForgeReading() = %t, %v; want the latest reading kept on the entry", found, err)
	}
	return reading
}

// A required check still running keeps the merge waiting even beside one that
// failed, since GitHub may yet be waiting on a re-run of it.
func TestAFailedRequiredCheckBesideOneStillRunningLeavesTheMergeWaiting(t *testing.T) {
	t.Parallel()

	wait := publish.MergeWait{Required: []publish.HeldMergeCheck{
		{Name: "build", State: publish.RequiredCheckFailed, Conclusion: "failure"},
		{Name: "race", State: publish.RequiredCheckPending},
	}}
	if got := requiredFailure(wait, 1); got != "" {
		t.Errorf("requiredFailure() = %q, want nothing while a required check runs", got)
	}
	wait.Required[1] = publish.HeldMergeCheck{Name: "race", State: publish.RequiredCheckFailed, Conclusion: "cancelled"}
	if got := requiredFailure(wait, 1); !strings.Contains(got, `"build" (failure)`) || strings.Contains(got, "race") {
		t.Errorf("requiredFailure() = %q, want the failed build named and the cancelled race left to its re-run", got)
	}
}
