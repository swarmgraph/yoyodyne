package testharness

import (
	"context"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/publish"
)

// QueueTestLog is entry 30's failure on November 10: one test failing in
// internal/orchestrator, which the candidate does not touch.
const QueueTestLog = "--- FAIL: TestTheTestRunsDecidedRepairTakesTheHoldsStartAndItsLandingLiftsTheHold (12.01s)\n" +
	"    hold_test.go:211: hold not lifted\n" +
	"FAIL\n" +
	"FAIL\tgithub.com/mason-bryant/yoyodyne/internal/orchestrator\t88.2s\n" +
	"FAIL\n" +
	"##[error]Process completed with exit code 2."

// HeldChecks is GitHub's checks of the candidate's pull request, the log of a
// failing job, and the further runs asked for. Before each further run is
// asked, it reads the landing record to see the request was written down.
type HeldChecks struct {
	F        *PromotionFixture
	Reading  publish.CheckReading
	Log      string
	Refuse   error
	Reruns   []int64
	Recorded []bool
}

func (h *HeldChecks) Checks(context.Context, int, string) (publish.CheckReading, error) {
	reading := h.Reading
	attempts := h.F.Landing().Attempts
	reading.HeadCommit = attempts[len(attempts)-1].Candidate
	return reading, nil
}

func (h *HeldChecks) JobLogTail(context.Context, int64, int) (string, error) { return h.Log, nil }

func (h *HeldChecks) RerunCheck(_ context.Context, checkRun int64) error {
	attempts := h.F.Landing().Attempts
	rerun := attempts[len(attempts)-1].ForgeRerun
	h.Recorded = append(h.Recorded, rerun != nil && rerun.AskedAt == nil)
	if h.Refuse != nil {
		return h.Refuse
	}
	h.Reruns = append(h.Reruns, checkRun)
	return nil
}

func FailingBuild(id int64, paths ...string) publish.CheckReading {
	if len(paths) == 0 {
		paths = []string{".github"}
	}
	return publish.CheckReading{
		Files:   []string{"feature.txt"},
		Failing: []publish.FailedCheck{{Name: "build", Paths: paths, ID: id, Conclusion: "failure"}},
		Passing: 3,
	}
}

func HeldChecksFixture(t *testing.T) (*PromotionFixture, *WithdrawingForge, *RecordingRepair, *HeldChecks) {
	t.Helper()
	f, withdrawer, _ := QueuedMergeFixture(t)
	repair := &RecordingRepair{}
	f.Promoter.Repair = repair
	checks := &HeldChecks{F: f, Reading: FailingBuild(9001), Log: QueueTestLog}
	f.Promoter.Checks = checks
	return f, withdrawer, repair, checks
}

// GithubQueueDrop is GitHub's own merge queue having removed the candidate's
// pull request because the build failed on its merge commit, in a test the
// candidate does not touch.
func GithubQueueDrop(f *PromotionFixture, id int64) {
	f.Forge.Forge.Removal = publish.QueueRemoval{Events: []publish.QueueEvent{{Kind: "RemovedFromMergeQueueEvent"}}}
	f.Forge.Forge.QueuedMerge = publish.QueuedMergeChecks{
		Commit:  "5505b7794135000000000000000000000000beef",
		Failing: []publish.FailedCheck{{Name: "build", Paths: []string{".github"}, ID: id, Conclusion: "failure"}},
	}
	f.Forge.DropQueuedMerge()
}
