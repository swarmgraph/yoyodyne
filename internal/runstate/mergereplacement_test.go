package runstate

import (
	"strings"
	"testing"
	"time"
)

// lostMergeState is a run recorded as merged at a commit a read of its target
// branch did not find, with the disagreement that read wrote.
func lostMergeState(t *testing.T) State {
	t.Helper()
	state := testState(t, StatusSucceeded)
	commit := strings.Repeat("a", 40)
	state.Integration = &Integration{TargetBranch: "main", SourceCommit: commit, TargetCommit: commit, ThroughPullRequest: true}
	state.PullRequest = &PullRequest{Remote: "origin", Branch: "yoyodyne/task/1", Number: 7, HeadCommit: commit, State: "CLOSED"}
	state.MergeDisagreement = &MergeDisagreement{
		FoundAt: state.StartedAt.Add(time.Hour), TargetBranch: "main", Commit: commit, PullRequest: 7,
		Cause: MergeCauseUncertain, Detail: "main does not carry the run's commit",
	}
	return state
}

func replacementOf(t *testing.T, state State) MergeReplacement {
	t.Helper()
	return MergeReplacement{
		FoundAt: state.StartedAt.Add(2 * time.Hour), TargetBranch: "main", RunID: "run-" + strings.Repeat("b", 32),
		WorkItemID: state.WorkItemID + ".1", PullRequest: 9, Commit: strings.Repeat("c", 40),
		Detail: "main carries the later run's commit",
	}
}

// A run recorded as merged at a commit its target branch lacks is counted as
// merged until a replacement is recorded; a genuine merge never carries one.
// Once recorded the replacement names the change, the run is no longer counted
// as merged or listed, and recording it again writes nothing.
func TestAReplacedMergeIsNotCountedAsMerged(t *testing.T) {
	t.Parallel()

	lost := lostMergeState(t)
	if !lost.RecordedAsMerged() || !publicationMayBeListed(lost) {
		t.Fatal("a lost change is not counted as merged and listed")
	}
	replacement := replacementOf(t, lost)
	if err := replacement.Validate(lost.RunID); err != nil {
		t.Fatalf("Validate(replacement) = %v", err)
	}
	at := lost.StartedAt.Add(2 * time.Hour)
	replaced, changed, err := ApplyUpdate(lost, MergeReplacementFound{Replacement: replacement, At: at})
	if err != nil || !changed || replaced.MergeReplacement == nil || replaced.MergeReplacement.Commit != replacement.Commit {
		t.Fatalf("ApplyUpdate() = %+v, %t, %v; want the replacement recorded", replaced.MergeReplacement, changed, err)
	}
	if replaced.RecordedAsMerged() || publicationMayBeListed(replaced) {
		t.Fatal("a replaced run is still counted as merged or listed")
	}
	for _, want := range []string{replacement.RunID, replacement.WorkItemID, replacement.Commit, "pull request #9"} {
		if !strings.Contains(replacement.Says(), want) {
			t.Errorf("Says() = %q, want it to name %q", replacement.Says(), want)
		}
	}
	if _, changed, err := ApplyUpdate(replaced, MergeReplacementFound{Replacement: replacement, At: at}); err != nil || changed {
		t.Fatalf("a second replacement changed %t, %v; want nothing written", changed, err)
	}
}

// Only a run whose own change a read already found missing can be replaced,
// and only by another run.
func TestAReplacementIsRefusedWithoutADisagreementOrNamingItself(t *testing.T) {
	t.Parallel()

	genuine := lostMergeState(t)
	genuine.MergeDisagreement = nil
	if _, changed, err := ApplyUpdate(genuine, MergeReplacementFound{Replacement: replacementOf(t, genuine), At: genuine.StartedAt}); err != nil || changed {
		t.Fatalf("a genuine merge took a replacement: %t, %v", changed, err)
	}
	lost := lostMergeState(t)
	itself := replacementOf(t, lost)
	itself.RunID = lost.RunID
	if _, _, err := ApplyUpdate(lost, MergeReplacementFound{Replacement: itself, At: lost.StartedAt}); err == nil {
		t.Fatal("a run was recorded as replaced by itself")
	}
	written := lostMergeState(t)
	replacement := replacementOf(t, written)
	written.MergeReplacement = &replacement
	written.MergeDisagreement = nil
	if err := written.Validate(); err == nil || !strings.Contains(err.Error(), "merge_replacement requires the merge disagreement") {
		t.Fatalf("Validate() = %v, want a replacement with no disagreement refused", err)
	}
}
