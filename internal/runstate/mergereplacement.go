package runstate

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// MergeReplacement records that a run whose record says its change merged never
// landed that change, and that its work item's work reached the target branch
// through another run's change instead. It is written only on a run that already
// carries a merge disagreement, so a read of the target branch had already found
// the run's own commit missing, and only once the target branch was read again
// and found to carry the replacing run's landing commit (orchestrator's
// mergedisagreement.go).
//
// A run carrying one is no longer recorded as merged (RecordedAsMerged), and its
// merge disagreement is no longer listed for the development manager: the
// question the disagreement asked, where the work went, has its answer here. The
// rest of the record, its integration included, is kept as it was written, so
// what the run once claimed stays readable beside what became of it.
type MergeReplacement struct {
	FoundAt      time.Time `json:"found_at"`
	TargetBranch string    `json:"target_branch"`
	// RunID and WorkItemID name the run whose change carried the work, and the
	// item it ran: the same item, or one filed beneath it to rebuild it.
	RunID      string `json:"run_id"`
	WorkItemID string `json:"work_item_id"`
	// PullRequest is the replacing run's pull request, where it had one.
	PullRequest int `json:"pull_request,omitempty"`
	// Commit is the replacing change's commit the target branch was read to
	// carry.
	Commit string `json:"commit"`
	// Detail says what was read, in a sentence.
	Detail string `json:"detail"`
}

// Validate rejects a replacement that cannot name the change that carried the
// work. runID is the replaced run, which cannot be its own replacement.
func (r MergeReplacement) Validate(runID string) error {
	var problems []error
	if r.FoundAt.IsZero() {
		problems = append(problems, errors.New("merge_replacement found_at is required"))
	}
	if !validLocalBranch(r.TargetBranch) {
		problems = append(problems, fmt.Errorf("merge_replacement target_branch %q is invalid", r.TargetBranch))
	}
	if !ValidRunID(r.RunID) || r.RunID == runID {
		problems = append(problems, errors.New("merge_replacement must name another run"))
	}
	if err := mergeQueueText("work item", r.WorkItemID, true); err != nil {
		problems = append(problems, fmt.Errorf("merge_replacement work_item_id: %w", err))
	}
	if r.PullRequest < 0 {
		problems = append(problems, fmt.Errorf("merge_replacement pull_request %d is invalid", r.PullRequest))
	}
	if !commitPattern.MatchString(r.Commit) {
		problems = append(problems, fmt.Errorf("merge_replacement commit %q is invalid", r.Commit))
	}
	if strings.TrimSpace(r.Detail) == "" {
		problems = append(problems, errors.New("merge_replacement detail is required"))
	}
	return errors.Join(problems...)
}

// Says is the replacement in a clause: the change that carried the run's work.
func (r MergeReplacement) Says() string {
	via := ""
	if r.PullRequest > 0 {
		via = fmt.Sprintf(" through pull request #%d", r.PullRequest)
	}
	return fmt.Sprintf("replaced by run %s (%s), whose change landed on %s at %s%s", r.RunID, r.WorkItemID, r.TargetBranch, r.Commit, via)
}

// MergeReplacementFound writes onto a run whose merge disagreement stands that
// another run's change carried its work onto the target branch. It changes
// nothing on a run that already names a replacement, carries no disagreement,
// was retired, or has no integration, so making it again is safe.
type MergeReplacementFound struct {
	Replacement MergeReplacement
	At          time.Time
}

func (u MergeReplacementFound) apply(state *State) (bool, error) {
	if state.MergeReplacement != nil || state.MergeDisagreement == nil || state.Retirement != nil || state.Integration == nil {
		return false, nil
	}
	if err := u.Replacement.Validate(state.RunID); err != nil {
		return false, err
	}
	replacement := u.Replacement
	state.MergeReplacement = &replacement
	state.UpdatedAt = u.At
	return true, nil
}
