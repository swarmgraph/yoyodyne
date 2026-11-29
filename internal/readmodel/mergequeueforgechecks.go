package readmodel

// GitHub's required checks on a merge queue candidate, as status shows them.
//
// Where GitHub's required checks stand in for a candidate's full check, the
// candidate is pushed and its pull request opened once its quick local checks
// pass, and GitHub then has to give each required check a machine before it
// runs. Those are two different waits — one on GitHub starting the checks, one
// on the checks themselves — and only the second is the change's to shorten,
// so they are said apart: how long GitHub took, from the push, to start the
// first required check, and how long the checks have run since. Both are read
// off the candidate's push and the queue's latest reading of GitHub's checks,
// which records when GitHub says each one began running (runstate's
// CICheckEvidence.StartedAt). A reading taken before that was recorded, or one
// GitHub gave no start time in, says the checks have not started.

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// QueueForgeChecks is GitHub's required checks on an entry's newest candidate,
// as the queue last read them.
type QueueForgeChecks struct {
	// PullRequest is the pull request that carries the candidate, and zero
	// where it was not recorded as opened.
	PullRequest int `json:"pull_request,omitempty"`
	// PushedAt is when the candidate was pushed for GitHub's checks, which is
	// where the wait for GitHub to start them is counted from.
	PushedAt time.Time `json:"pushed_at"`
	// ReadAt is the queue's latest reading of the checks, and nil where none
	// was recorded for this candidate.
	ReadAt *time.Time `json:"read_at,omitempty"`
	// StartedAt is when GitHub began running the first required check, and nil
	// where none had begun at the reading.
	StartedAt *time.Time `json:"started_at,omitempty"`
	// WaitedToStartSeconds is the time from the push to the first check
	// starting, or to the reading where none had started.
	WaitedToStartSeconds int64 `json:"waited_to_start_seconds"`
	// RanSeconds is the time from the first check starting to the reading.
	RanSeconds int64 `json:"ran_seconds,omitempty"`
	// NotStarted is the required checks GitHub had not begun to run, and
	// Running those it had begun and not finished, at the reading.
	NotStarted []string `json:"not_started,omitempty"`
	Running    []string `json:"running,omitempty"`
	// Says is all of it in ordinary words, as every surface prints it.
	Says string `json:"says"`
}

// forgeChecksOf is GitHub's checks on a candidate pushed for them, and nil for
// one that was not.
func forgeChecksOf(generation runstate.MergeQueueGeneration) *QueueForgeChecks {
	push := generation.ForgePush
	if push == nil || push.Binding != generation.Binding() || push.PushedAt.IsZero() || len(generation.Checks.ForgeChecks) == 0 {
		return nil
	}
	checks := &QueueForgeChecks{PullRequest: push.PullRequest, PushedAt: push.PushedAt.UTC()}
	reading := generation.CIChecks
	if reading == nil || reading.Binding != generation.Binding() || reading.Commit != generation.Candidate || reading.ReadAt.IsZero() {
		checks.NotStarted = append([]string(nil), generation.Checks.ForgeChecks...)
		checks.Says = checks.says()
		return checks
	}
	readAt := reading.ReadAt.UTC()
	checks.ReadAt = &readAt
	first, unstarted := reading.ChecksStarted()
	checks.NotStarted = unstarted
	for _, check := range reading.Checks {
		if check.Result == "pending" && !check.StartedAt.IsZero() {
			checks.Running = append(checks.Running, check.Name)
		}
	}
	if first.IsZero() {
		checks.WaitedToStartSeconds = seconds(readAt.Sub(checks.PushedAt))
	} else {
		first = first.UTC()
		checks.StartedAt = &first
		checks.WaitedToStartSeconds = seconds(first.Sub(checks.PushedAt))
		checks.RanSeconds = seconds(readAt.Sub(first))
	}
	checks.Says = checks.says()
	return checks
}

// seconds is a span in whole seconds, and never below zero: GitHub's clock and
// this machine's may disagree by a little.
func seconds(span time.Duration) int64 {
	if span < 0 {
		return 0
	}
	return int64(span / time.Second)
}

// spanWords is a span in words, with anything under a minute said as such.
func spanWords(secs int64) string {
	if secs < 60 {
		return "under a minute"
	}
	return waitedWords(time.Duration(secs) * time.Second)
}

// carrier is the pull request that carries the candidate, in words.
func (c QueueForgeChecks) carrier() string {
	if c.PullRequest > 0 {
		return fmt.Sprintf("pull request %d", c.PullRequest)
	}
	return "the candidate"
}

func (c QueueForgeChecks) says() string {
	pushed := localMoment(c.PushedAt)
	switch {
	case c.ReadAt == nil:
		return fmt.Sprintf("waiting for GitHub to start its required checks (%s) on %s, pushed at %s; the queue has not read them yet",
			strings.Join(c.NotStarted, ", "), c.carrier(), pushed)
	case c.StartedAt == nil:
		return fmt.Sprintf("waiting for GitHub to start its required checks (%s) on %s: none had started at the reading of %s, %s after the push at %s",
			strings.Join(c.NotStarted, ", "), c.carrier(), localMoment(*c.ReadAt), spanWords(c.WaitedToStartSeconds), pushed)
	}
	said := fmt.Sprintf("GitHub took %s to start the first of its required checks on %s, from the push at %s to %s; they had run %s at the reading of %s",
		spanWords(c.WaitedToStartSeconds), c.carrier(), pushed, localMoment(*c.StartedAt), spanWords(c.RanSeconds), localMoment(*c.ReadAt))
	switch {
	case len(c.Running) == 0 && len(c.NotStarted) == 0:
		said += ", and every one had finished"
	case len(c.Running) > 0:
		said += ", with " + strings.Join(c.Running, ", ") + " still running"
	}
	if len(c.NotStarted) > 0 {
		said += "; " + strings.Join(c.NotStarted, ", ") + " not started yet"
	}
	return said
}

// forgeChecksStep is the step of a candidate whose own checks and review are
// done and which waits only on GitHub's checks, and when it began: waiting for
// GitHub to start them since the push, or for them to finish since the first
// started, or for the queue to act on them once all have ended, since the
// reading that found them so.
func forgeChecksStep(checks QueueForgeChecks) (string, time.Time) {
	switch {
	case checks.StartedAt == nil:
		return "waiting for GitHub to start its required checks on " + checks.carrier(), checks.PushedAt
	case len(checks.Running) == 0 && len(checks.NotStarted) == 0:
		return "waiting for the queue to act on GitHub's finished required checks on " + checks.carrier(), *checks.ReadAt
	}
	return "waiting for GitHub's required checks on " + checks.carrier() + " to finish", *checks.StartedAt
}
