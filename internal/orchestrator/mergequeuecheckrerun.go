package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MergeQueueCheckReruns is the record of the checks the queue ran again. It
// is satisfied by *runstate.MergeQueueStore.
type MergeQueueCheckReruns interface {
	CheckReruns(key runstate.MergeQueueKey, entryID string) ([]runstate.MergeQueueCheckRerun, error)
	RecordCheckRerun(ctx context.Context, key runstate.MergeQueueKey, entryID string, rerun runstate.MergeQueueCheckRerun) error
	RefuseCheckRerun(ctx context.Context, key runstate.MergeQueueKey, entryID string, rerun runstate.MergeQueueCheckRerun, why string) error
}

// unjudgedConclusions are how a check ends in the runner rather than on the
// change: cancelled (a job's own time limit cancels it), out of time, or never
// started. Such a check judged nothing, and a required one holds the merge
// for good, because the forge does not run it again by itself.
var unjudgedConclusions = map[string]bool{
	"cancelled":       true,
	"timed_out":       true,
	"startup_failure": true,
}

// answerUnjudgedChecks treats a check on the candidate's pull request that
// ended without judging the change as an answer rather than a wait. The first
// time a check ends that way the forge is asked to run it again, and the
// re-run is written down before it is asked for. A reading that still shows
// the check-run number the queue asked to run again is waiting on that re-run.
// A check that ends that way again on another check-run number after its
// re-run, or that the forge will not run again, leaves the
// forge nothing that will make the merge once no other check is still
// running, so the merge is marked for the driver to withdraw at once with that
// as its reason, rather than held until the stuck-merge limit. What it did is
// the promotion's Waiting, which the pass records for status and the
// dashboard.
//
// The reading is the one readHeldChecks took of the candidate's pull request,
// and is only ever one GitHub reported for the candidate's own commit: a
// reading of any other head is no evidence about the candidate and never
// reaches here. Each re-run is recorded with that commit, and only a re-run
// recorded for the candidate's commit is counted against it, so a re-run or a
// cancellation on another head never is. A re-run the forge would not make is
// marked refused on its record, so a later reading never takes it for a
// re-run still to start. A promoter wired with no record of re-runs leaves the
// merge waiting as it was.
func (q *queuePromotion) answerUnjudgedChecks(ctx context.Context, reading publish.CheckReading) error {
	if q.p.Checks == nil || q.p.Reruns == nil {
		return nil
	}
	attempt := q.attempt()
	var unjudged []publish.FailedCheck
	for _, failing := range reading.Failing {
		if unjudgedConclusions[strings.ToLower(failing.Conclusion)] {
			unjudged = append(unjudged, failing)
		}
	}
	if len(unjudged) == 0 {
		return nil
	}
	reruns, err := q.p.Reruns.CheckReruns(q.key, q.entry.EntryID)
	if err != nil {
		return fmt.Errorf("read the checks the queue ran again for entry %d: %w", q.entry.Order, err)
	}
	var askedAgain, awaiting, unanswered []string
	for _, check := range unjudged {
		ended := fmt.Sprintf("%s (%s)", check.Name, describeUnjudged(check.Conclusion))
		if rerun, found := ranAgain(reruns, attempt.PullRequest, attempt.Candidate, check.Name); found {
			if rerun.Refused != "" {
				unanswered = append(unanswered, fmt.Sprintf("%s, and the forge would not run it again: %s", ended, rerun.Refused))
				continue
			}
			// The forge gives a job it runs again a new check-run number, so a
			// reading that still shows the number the queue asked about was
			// taken before the forge listed the new job: that is the same
			// ending read twice, and the re-run is still to come.
			if check.ID > 0 && rerun.CheckRun == check.ID {
				awaiting = append(awaiting, check.Name)
				continue
			}
			unanswered = append(unanswered, ended+" again after the queue had it run again")
			continue
		}
		if check.ID <= 0 {
			unanswered = append(unanswered, ended+", and the forge names no job to run again")
			continue
		}
		rerun := runstate.MergeQueueCheckRerun{PullRequest: attempt.PullRequest, Check: check.Name, CheckRun: check.ID, Conclusion: check.Conclusion, At: q.now(), Commit: attempt.Candidate}
		if err := q.p.Reruns.RecordCheckRerun(ctx, q.key, q.entry.EntryID, rerun); err != nil {
			return fmt.Errorf("record running %s again on pull request %d: %w", check.Name, attempt.PullRequest, err)
		}
		if err := q.p.Checks.RerunCheck(ctx, check.ID); err != nil {
			why := err.Error()
			if errors.Is(err, publish.ErrForgeAccessRefused) {
				why = "the forge would not let the harness's token run the job again"
			}
			if err := q.p.Reruns.RefuseCheckRerun(ctx, q.key, q.entry.EntryID, rerun, why); err != nil {
				return fmt.Errorf("record that the forge would not run %s again on pull request %d: %w", check.Name, attempt.PullRequest, err)
			}
			unanswered = append(unanswered, fmt.Sprintf("%s, and the forge would not run it again: %s", ended, why))
			continue
		}
		askedAgain = append(askedAgain, ended)
	}
	var says []string
	if len(askedAgain) > 0 {
		says = append(says, fmt.Sprintf("on the candidate's pull request %d, %s ended without judging the change, so the queue asked the forge to run it again", attempt.PullRequest, strings.Join(askedAgain, " and ")))
	}
	if len(awaiting) > 0 {
		says = append(says, fmt.Sprintf("on the candidate's pull request %d, the forge has not yet started the run of %s the queue asked for", attempt.PullRequest, strings.Join(awaiting, " and ")))
	}
	if len(unanswered) > 0 {
		ended := fmt.Sprintf("on the candidate's pull request %d, %s", attempt.PullRequest, strings.Join(unanswered, "; "))
		says = append(says, ended)
		if len(askedAgain) == 0 && len(awaiting) == 0 && len(reading.Pending) == 0 {
			q.outcome.Unjudged = ended + "; nothing else is running there, so the forge will never make the merge"
		}
	}
	q.outcome.Waiting = fmt.Sprintf("the forge holds the merge of pull request %d queued; %s", attempt.PullRequest, strings.Join(says, "; "))
	return nil
}

// judgedOnly is a reading without the checks that ended without judging the
// change, which answerUnjudgedChecks has already answered, so that what is
// left is weighed as failures of the change or of tests it does not touch.
func judgedOnly(reading publish.CheckReading) publish.CheckReading {
	failing := make([]publish.FailedCheck, 0, len(reading.Failing))
	for _, check := range reading.Failing {
		if !unjudgedConclusions[strings.ToLower(check.Conclusion)] {
			failing = append(failing, check)
		}
	}
	reading.Failing = failing
	return reading
}

// ranAgain finds the latest re-run the queue already asked for of a check on
// this pull request and this candidate commit. A re-run recorded for another
// commit, or by an older build that recorded none, is not about this
// candidate and is never counted against it.
func ranAgain(reruns []runstate.MergeQueueCheckRerun, pullRequest int, candidate, check string) (runstate.MergeQueueCheckRerun, bool) {
	for index := len(reruns) - 1; index >= 0; index-- {
		rerun := reruns[index]
		if candidate != "" && rerun.PullRequest == pullRequest && rerun.Check == check && rerun.Commit == candidate {
			return rerun, true
		}
	}
	return runstate.MergeQueueCheckRerun{}, false
}

// describeUnjudged says how a check ended in the runner, in ordinary words.
func describeUnjudged(conclusion string) string {
	switch strings.ToLower(conclusion) {
	case "cancelled":
		return "cancelled, as a job's own time limit cancels it"
	case "timed_out":
		return "out of time"
	case "startup_failure":
		return "never started"
	}
	return conclusion
}
