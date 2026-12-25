package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func (f *PromotionFixture) PassNow() runstate.MergeQueuePass {
	f.T.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return f.Driver().Pass(ctx, QueueKey)
}

// CandidateChecks is a forge whose candidate pull request reads as given, and
// that records each check it was asked to run again.
type CandidateChecks struct {
	// F, where set, has a reading naming no head reported for the candidate's
	// own commit, as GitHub reports a pull request whose head is the candidate.
	F       *PromotionFixture
	Reading publish.CheckReading
	Refuse  error
	Reruns  []int64
}

func (c *CandidateChecks) Checks(context.Context, int, string) (publish.CheckReading, error) {
	reading := c.Reading
	if reading.HeadCommit == "" && c.F != nil {
		reading.HeadCommit = CurrentCandidate(c.F)
	}
	return reading, nil
}

// JobLogTail names no test, as a cancelled job's log does not.
func (c *CandidateChecks) JobLogTail(context.Context, int64, int) (string, error) {
	return "", nil
}

func (c *CandidateChecks) RerunCheck(_ context.Context, checkRun int64) error {
	if c.Refuse != nil {
		return c.Refuse
	}
	c.Reruns = append(c.Reruns, checkRun)
	return nil
}

// CancelledBuild is the case of pull request #1697: the build job cancelled by
// its own time limit on its last step, everything else passed.
func CancelledBuild() publish.CheckReading {
	return publish.CheckReading{Passing: 3, Failing: []publish.FailedCheck{{Name: "build", ID: 77, Conclusion: "cancelled"}}}
}
