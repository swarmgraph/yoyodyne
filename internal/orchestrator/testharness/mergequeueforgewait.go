package testharness

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// PassAt runs a pass whose driver reads the time as now plus ahead, with the
// limit on a held merge's wait set to an hour.
func (f *PromotionFixture) PassAt(ahead time.Duration) runstate.MergeQueuePass {
	f.T.Helper()
	f.Worker.Pipeline.Config.Triage.StuckMergeAge = config.Duration(time.Hour)
	driver := f.Driver()
	driver.Now = func() time.Time { return time.Now().Add(ahead) }
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return driver.Pass(ctx, QueueKey)
}

func (f *PromotionFixture) ForgeReading() runstate.MergeQueueForgeReading {
	f.T.Helper()
	reading, found, err := f.Queue.ForgeReading(QueueKey, f.Entry.EntryID)
	if err != nil || !found {
		f.T.Fatalf("ForgeReading() = %t, %v; want the latest reading kept on the entry", found, err)
	}
	return reading
}

// RecordedGitHub answers the GitHub client's merge-wait question with a reply
// recorded under internal/publish/testdata/mergewait, or fails it with the
// message given, as the gh command line does when GitHub cannot be reached.
type RecordedGitHub struct {
	Reply  string
	Refuse string
	Asked  int
}

func (r *RecordedGitHub) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	joined := strings.Join(command.Args, " ")
	switch {
	case strings.Contains(joined, "remote get-url"):
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "https://example.invalid/acme/thing\n"}, nil
	case strings.Contains(joined, "mergeStateStatus"):
		r.Asked++
		if r.Refuse != "" {
			return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: r.Refuse}, nil
		}
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: r.Reply}, nil
	}
	return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "not recorded: " + joined}, nil
}

// RecordedReply reads a reply recorded under internal/publish/testdata/mergewait.
// The path is relative to the test's own folder, which for every package that
// uses this harness is one folder below internal/orchestrator.
func RecordedReply(t *testing.T, name string) string {
	t.Helper()
	reply, err := os.ReadFile(filepath.Join("..", "..", "publish", "testdata", "mergewait", name))
	if err != nil {
		t.Fatalf("read the recorded reply %s: %v", name, err)
	}
	return string(reply)
}

// HeldMergeFixture is a merge GitHub holds for the queue's first entry, with
// the promoter asking GitHub through gh answered from a recording.
func HeldMergeFixture(t *testing.T, github *RecordedGitHub) (*PromotionFixture, *WithdrawingForge, *RecordingRepair) {
	t.Helper()
	f, withdrawer, _ := QueuedMergeFixture(t)
	repair := &RecordingRepair{}
	f.Promoter.Repair = repair
	f.Promoter.Waits, f.Promoter.Readings = OnCandidate{F: f, Waits: publish.GitHub{Runner: github}}, f.Queue
	return f, withdrawer, repair
}

// OnCandidate answers as waits does, reporting the checks for the candidate's
// own commit where the answer names no head, as GitHub does for a pull request
// whose head is the candidate.
type OnCandidate struct {
	F     *PromotionFixture
	Waits orchestrator.MergeQueueMergeWaits
}

func (w OnCandidate) MergeWait(ctx context.Context, number int) (publish.MergeWait, error) {
	wait, err := w.Waits.MergeWait(ctx, number)
	if err == nil && wait.HeadCommit == "" {
		wait.HeadCommit = CurrentCandidate(w.F)
	}
	return wait, err
}
