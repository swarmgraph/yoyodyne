package orchestrator

// A check on the queue's candidate pull request that a job's own time limit
// cancelled judged nothing about the change, and the forge holds the merge for
// good behind it. The queue takes that as an answer: it has the check run
// again once at once, and when it ends that way again, or cannot be run again,
// it withdraws the merge at once rather than waiting out the stuck-merge
// limit.

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// candidateChecks is a forge whose candidate pull request reads as given, and
// that records each check it was asked to run again.
type candidateChecks struct {
	// f, where set, has a reading naming no head reported for the candidate's
	// own commit, as GitHub reports a pull request whose head is the candidate.
	f       *promotionFixture
	reading publish.CheckReading
	refuse  error
	reruns  []int64
}

func (c *candidateChecks) Checks(context.Context, int, string) (publish.CheckReading, error) {
	reading := c.reading
	if reading.HeadCommit == "" && c.f != nil {
		reading.HeadCommit = currentCandidate(c.f)
	}
	return reading, nil
}

// JobLogTail names no test, as a cancelled job's log does not.
func (c *candidateChecks) JobLogTail(context.Context, int64, int) (string, error) {
	return "", nil
}

func (c *candidateChecks) RerunCheck(_ context.Context, checkRun int64) error {
	if c.refuse != nil {
		return c.refuse
	}
	c.reruns = append(c.reruns, checkRun)
	return nil
}

// cancelledBuild is the case of pull request #1697: the build job cancelled by
// its own time limit on its last step, everything else passed.
func cancelledBuild() publish.CheckReading {
	return publish.CheckReading{Passing: 3, Failing: []publish.FailedCheck{{Name: "build", ID: 77, Conclusion: "cancelled"}}}
}

func (f *promotionFixture) passNow() runstate.MergeQueuePass {
	f.t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.driver().Pass(ctx, queueKey)
}
