package orchestrator

import (
	"context"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/publish"
)

// These drive the merge queue's half of yoyodyne-ifd.429.87.7: a candidate
// whose GitHub checks fail only in tests outside its change has the failing job
// run once more at once; a pass lets the landing go ahead; a second failure,
// or any other failure, withdraws the entry at once, naming the failing test,
// rather than waiting out triage.stuck_merge_age.

// queueTestLog is entry 30's failure on November 10: one test failing in
// internal/orchestrator, which the candidate does not touch.
const queueTestLog = "--- FAIL: TestTheTestRunsDecidedRepairTakesTheHoldsStartAndItsLandingLiftsTheHold (12.01s)\n" +
	"    hold_test.go:211: hold not lifted\n" +
	"FAIL\n" +
	"FAIL\tgithub.com/mason-bryant/yoyodyne/internal/orchestrator\t88.2s\n" +
	"FAIL\n" +
	"##[error]Process completed with exit code 2."

// heldChecks is GitHub's checks of the candidate's pull request, the log of a
// failing job, and the further runs asked for. Before each further run is
// asked, it reads the landing record to see the request was written down.
type heldChecks struct {
	f        *promotionFixture
	reading  publish.CheckReading
	log      string
	refuse   error
	reruns   []int64
	recorded []bool
}

func (h *heldChecks) Checks(context.Context, int, string) (publish.CheckReading, error) {
	reading := h.reading
	attempts := h.f.landing().Attempts
	reading.HeadCommit = attempts[len(attempts)-1].Candidate
	return reading, nil
}

func (h *heldChecks) JobLogTail(context.Context, int64, int) (string, error) { return h.log, nil }

func (h *heldChecks) RerunCheck(_ context.Context, checkRun int64) error {
	attempts := h.f.landing().Attempts
	rerun := attempts[len(attempts)-1].ForgeRerun
	h.recorded = append(h.recorded, rerun != nil && rerun.AskedAt == nil)
	if h.refuse != nil {
		return h.refuse
	}
	h.reruns = append(h.reruns, checkRun)
	return nil
}

func failingBuild(id int64, paths ...string) publish.CheckReading {
	if len(paths) == 0 {
		paths = []string{".github"}
	}
	return publish.CheckReading{
		Files:   []string{"feature.txt"},
		Failing: []publish.FailedCheck{{Name: "build", Paths: paths, ID: id, Conclusion: "failure"}},
		Passing: 3,
	}
}

func heldChecksFixture(t *testing.T) (*promotionFixture, *withdrawingForge, *recordingRepair, *heldChecks) {
	t.Helper()
	f, withdrawer, _ := queuedMergeFixture(t)
	repair := &recordingRepair{}
	f.promoter.Repair = repair
	checks := &heldChecks{f: f, reading: failingBuild(9001), log: queueTestLog}
	f.promoter.Checks = checks
	return f, withdrawer, repair, checks
}

// githubQueueDrop is GitHub's own merge queue having removed the candidate's
// pull request because the build failed on its merge commit, in a test the
// candidate does not touch.
func githubQueueDrop(f *promotionFixture, id int64) {
	f.forge.Forge.Removal = publish.QueueRemoval{Events: []publish.QueueEvent{{Kind: "RemovedFromMergeQueueEvent"}}}
	f.forge.Forge.QueuedMerge = publish.QueuedMergeChecks{
		Commit:  "5505b7794135000000000000000000000000beef",
		Failing: []publish.FailedCheck{{Name: "build", Paths: []string{".github"}, ID: id, Conclusion: "failure"}},
	}
	f.forge.DropQueuedMerge()
}
