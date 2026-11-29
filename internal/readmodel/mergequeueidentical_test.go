package readmodel

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A candidate whose review was not run, because its files are identical to
// the approved head, says so in its standing and its step, naming the earlier
// review; one its reviewer judged says nothing of the kind.
func TestAQueuedCandidateNotReviewedAgainSaysWhyAndNamesTheEarlierReview(t *testing.T) {
	t.Parallel()
	entry := fixtureEntry(1, "yoyodyne-ifd.429.327", "Skip the review of an identical candidate", runstate.MergeQueueHarness)
	generation := verifiedQueueGeneration(entry)
	if judged := readQueueOf(t, entry, []runstate.MergeQueueGeneration{generation}, nil, nil); strings.Contains(judged.Why+judged.Step, "no new review") {
		t.Fatalf("a candidate its reviewer judged reads %q / %q, want nothing said of a review not run", judged.Why, judged.Step)
	}
	generation.Review.SessionID = "earlier-reviewer-session"
	generation.Review.Identical = &runstate.MergeQueueIdenticalApproval{RunID: entry.RunID, ApprovedHead: entry.ApprovedHead, ApprovedTree: generation.Content, Candidate: generation.Candidate, CandidateTree: generation.Content}
	read := readQueueOf(t, entry, []runstate.MergeQueueGeneration{generation}, nil, nil)
	if read.State != QueueEntryVerified {
		t.Fatalf("state = %q, want verified on the earlier approval", read.State)
	}
	for _, said := range []string{read.Why, read.Step} {
		for _, want := range []string{"no new review was run", "files are identical to " + entry.ApprovedHead[:12], "run " + entry.RunID, "earlier-reviewer-session"} {
			if !strings.Contains(said, want) {
				t.Fatalf("%q does not say %q", said, want)
			}
		}
	}
}
