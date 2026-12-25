package runstate

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/oneline"
)

// QueueCheckCatchUp is the one attempt a run gets to bring its approved change
// up to date with its target where the harness's merge queue handed it back
// because a configured check failed on the candidate, the target with the
// change merged onto it, while the same check passed on the target alone at
// the candidate's base (MergeQueueHandback.BasePassed). Nothing about the
// change on its own was found wrong: what the target did since it was written
// breaks it, which is the same kind of event as a target that moved under it
// so that it no longer merges, and it is given the same kind of attempt
// (PutBackToCatchUpWithMergeQueue). The run is put back live at its developer
// attempt with the failing check as its repair input, the change is moved onto
// the target before the developer is invoked, and the attempt is counted as
// neither a repair attempt nor a fresh run. A run has one such attempt; a
// second hand-back of the same kind stops it for the development manager as
// before.
type QueueCheckCatchUp struct {
	// EntryID is the queue entry whose hand-back gave the attempt.
	EntryID      string `json:"entry_id"`
	TargetBranch string `json:"target_branch"`
	// TargetCommit is the candidate's base, where the check passed.
	TargetCommit string `json:"target_commit"`
	// Check is the check that failed on the candidate, and Tests the failing
	// tests the project's reading of it named, where it named any.
	Check string   `json:"check"`
	Tests []string `json:"tests,omitempty"`
	// RepairAttempts is the run's repair count when the attempt was given,
	// which the attempt does not change: a later repair attempt raises it, and
	// is no longer the catch-up (MakingQueueCheckCatchUp).
	RepairAttempts int       `json:"repair_attempts"`
	UsedAt         time.Time `json:"used_at"`
	// Moved is the change having been moved onto the target for the attempt,
	// so a run taken up again after the move does not move it a second time,
	// and MovedOnto is the target commit it was moved onto. Conflicts names
	// files the move left conflicting, which happens only where the target
	// moved again after the candidate was built.
	Moved     bool     `json:"moved,omitempty"`
	MovedOnto string   `json:"moved_onto,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
}

// maxQueueCheckCatchUpTestBytes bounds each failing test the record names.
const maxQueueCheckCatchUpTestBytes = 512

// Validate rejects a record that cannot describe a real attempt.
func (c QueueCheckCatchUp) Validate() error {
	var problems []error
	if strings.TrimSpace(c.EntryID) == "" || len(c.EntryID) > MaxMergeQueueTextBytes {
		problems = append(problems, errors.New("entry_id must be present and bounded"))
	}
	if !validLocalBranch(c.TargetBranch) {
		problems = append(problems, errors.New("target_branch must be a local branch name"))
	}
	if c.TargetCommit != "" && !commitPattern.MatchString(c.TargetCommit) {
		problems = append(problems, errors.New("target_commit must be a full commit hash"))
	}
	if c.MovedOnto != "" && !commitPattern.MatchString(c.MovedOnto) {
		problems = append(problems, errors.New("moved_onto must be a full commit hash"))
	}
	if strings.TrimSpace(c.Check) == "" || len(c.Check) > MaxMergeQueueTextBytes {
		problems = append(problems, errors.New("check must be present and bounded"))
	}
	if len(c.Tests) > MaxRecordedFailingChecks*8 {
		problems = append(problems, fmt.Errorf("%d failing tests are recorded, which exceeds the bound of %d", len(c.Tests), MaxRecordedFailingChecks*8))
	}
	for index, test := range c.Tests {
		if len(test) > maxQueueCheckCatchUpTestBytes {
			problems = append(problems, fmt.Errorf("tests[%d] exceeds %d bytes", index, maxQueueCheckCatchUpTestBytes))
		}
	}
	if len(c.Conflicts) > MaxConflictedPaths {
		problems = append(problems, fmt.Errorf("%d conflicting files are recorded, which exceeds the bound of %d", len(c.Conflicts), MaxConflictedPaths))
	}
	if c.RepairAttempts < 0 {
		problems = append(problems, errors.New("repair_attempts cannot be negative"))
	}
	if c.UsedAt.IsZero() {
		problems = append(problems, errors.New("used_at is required"))
	}
	return errors.Join(problems...)
}

// BoundQueueCheckCatchUpTests is the failing tests a catch-up record keeps:
// at most the record's bound, each cut to its length bound.
func BoundQueueCheckCatchUpTests(tests []string) []string {
	var kept []string
	for _, test := range tests {
		if test = strings.TrimSpace(test); test == "" {
			continue
		}
		if len(kept) == MaxRecordedFailingChecks*8 {
			break
		}
		kept = append(kept, oneline.Bound(test, maxQueueCheckCatchUpTestBytes))
	}
	return kept
}

// PutBackToCatchUpWithFailedQueueCheck is a run that ended waiting on the
// harness's merge queue, put back live at its developer attempt because a
// check failed on its candidate while the target passed it (QueueCheckCatchUp).
// The failing check becomes the run's only repair input, the checks the change
// passed before are cleared, and no repair attempt is counted: a developer
// attempt the run is taken up at is made again without being counted (the
// resume in the orchestrator's Pipeline.Continue). The resumption is recorded
// with the cause a change that no longer merges is put back with
// (CauseMergeQueueBehind), because it is the same thing — the target moving
// under a waiting change — and the same sweep hosts it. The caller saves it
// through Store.ReserveLive, which takes the run's developer slot in the same
// act.
func (s State) PutBackToCatchUpWithFailedQueueCheck(failure CheckFailure, catchUp QueueCheckCatchUp, reason string, at time.Time) State {
	resumed := s
	catchUp.RepairAttempts = s.RepairAttempts
	catchUp.UsedAt = at.UTC()
	catchUp.Moved, catchUp.MovedOnto, catchUp.Conflicts = false, "", nil
	resumed.QueueCheckCatchUp = &catchUp
	resumed.CheckFailure = &failure
	resumed.ReplayConflict = nil
	resumed.PathRefusal = nil
	resumed.ReviewBoundRefusal = nil
	resumed.ReviewFindingDetails = nil
	resumed.ChecksPassed = nil
	resumed.IntegrationResumptions = append(append([]IntegrationResumption{}, s.IntegrationResumptions...),
		IntegrationResumption{
			Cause:             CauseMergeQueueBehind,
			Reason:            reason,
			ResumedAt:         at,
			SupersededFailure: s.Failure,
			SupersededBlocker: s.Blocker,
		})
	resumed.Failure = ""
	resumed.Blocker = ""
	resumed.Status = StatusRunning
	resumed.Phase = PhaseDeveloping
	resumed.CompletedAt = nil
	resumed.SettledQuietSince = nil
	resumed.UpdatedAt = at
	return resumed
}

// MakingQueueCheckCatchUp reports a run in flight on its one attempt to bring
// its change up to date after a check failed on its merge queue candidate:
// put back for it and not yet past it to a repair attempt of its own.
func (s State) MakingQueueCheckCatchUp() bool {
	catchUp := s.QueueCheckCatchUp
	if catchUp == nil || s.ReplayConflict != nil || !s.CatchingUpWithMergeQueueTarget() || s.RepairAttempts != catchUp.RepairAttempts {
		return false
	}
	return s.IntegrationResumptions[len(s.IntegrationResumptions)-1].ResumedAt.Equal(catchUp.UsedAt)
}
