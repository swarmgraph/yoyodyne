package runstate

import (
	"strings"
	"testing"
)

// identicalGeneration is a verified generation whose review is the approval of
// its first head, whose files it carries.
func identicalGeneration(t *testing.T) MergeQueueGeneration {
	t.Helper()
	generation := verifiedGeneration(t)
	generation.Review.Identical = &MergeQueueIdenticalApproval{RunID: "run-earlier", ApprovedHead: generation.Heads[0], Content: generation.Content}
	return generation
}

func TestAnEarlierApprovalOfIdenticalFilesPassesTheLandingCheck(t *testing.T) {
	t.Parallel()
	generation := identicalGeneration(t)
	if err := generation.validate(); err != nil {
		t.Fatalf("validate() = %v", err)
	}
	if err := generation.Gate(testChecks); err != nil {
		t.Fatalf("Gate() = %v, want an approval of identical files to answer for the candidate", err)
	}
	if says := generation.Review.Says(); !strings.Contains(says, "identical to "+generation.Heads[0][:12]) || !strings.Contains(says, "run run-earlier") || !strings.Contains(says, "session-reviewer") {
		t.Fatalf("Says() = %q", says)
	}
}

func TestAnEarlierApprovalThatDoesNotAnswerForTheCandidateIsRefused(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(*MergeQueueGeneration){
		"other files":       func(g *MergeQueueGeneration) { g.Review.Identical.Content = strings.Repeat("8", 40) },
		"a head not merged": func(g *MergeQueueGeneration) { g.Review.Identical.ApprovedHead = strings.Repeat("9", 40) },
		"no run":            func(g *MergeQueueGeneration) { g.Review.Identical.RunID = "" },
		"not an approval":   func(g *MergeQueueGeneration) { g.Review.Decision = "repair" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			generation := identicalGeneration(t)
			change(&generation)
			if err := generation.Gate(testChecks); err == nil {
				t.Fatal("Gate() = nil, want the candidate refused")
			}
			if name != "not an approval" {
				if err := generation.validate(); err == nil || !strings.Contains(err.Error(), "earlier approval") {
					t.Fatalf("validate() = %v, want the earlier approval refused", err)
				}
			}
		})
	}
}
