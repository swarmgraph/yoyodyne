package runstate

import (
	"strings"
	"testing"
)

// identicalGeneration is a verified generation of one entry whose review is
// the approval of its head, whose files it carries.
func identicalGeneration(t *testing.T) MergeQueueGeneration {
	t.Helper()
	return identicalOf(t, verifiedGeneration(t).Heads[:1])
}

// identicalOf is identicalGeneration merging heads, its evidence bound to it.
func identicalOf(t *testing.T, heads []string) MergeQueueGeneration {
	t.Helper()
	generation := verifiedGeneration(t)
	generation.Heads = heads
	binding := generation.Binding()
	generation.Paths.Binding, generation.CheckRun.Binding, generation.Review.Binding = binding, binding, binding
	generation.Review.Identical = &MergeQueueIdenticalApproval{RunID: "run-earlier", ApprovedHead: heads[0], ApprovedTree: generation.Content,
		Candidate: generation.Candidate, CandidateTree: generation.Content}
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
		"other approved files":  func(g *MergeQueueGeneration) { g.Review.Identical.ApprovedTree = strings.Repeat("8", 40) },
		"other candidate files": func(g *MergeQueueGeneration) { g.Review.Identical.CandidateTree = strings.Repeat("8", 40) },
		"another candidate":     func(g *MergeQueueGeneration) { g.Review.Identical.Candidate = strings.Repeat("8", 40) },
		"a head not merged":     func(g *MergeQueueGeneration) { g.Review.Identical.ApprovedHead = strings.Repeat("9", 40) },
		"no run":                func(g *MergeQueueGeneration) { g.Review.Identical.RunID = "" },
		"not an approval":       func(g *MergeQueueGeneration) { g.Review.Decision = "repair" },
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

// A candidate of several entries carries files no single approval judged, so
// an earlier approval never stands as its review, even of its first head.
func TestAnEarlierApprovalNeverStandsForACandidateOfSeveralEntries(t *testing.T) {
	t.Parallel()
	generation := identicalOf(t, verifiedGeneration(t).Heads)
	if len(generation.Heads) < 2 {
		t.Fatalf("the fixture merges %d heads, want several", len(generation.Heads))
	}
	if err := generation.Gate(testChecks); err == nil || !strings.Contains(err.Error(), "merges 2 heads") {
		t.Fatalf("Gate() = %v, want a candidate of several entries refused", err)
	}
	if err := generation.validate(); err == nil {
		t.Fatal("validate() = nil, want a candidate of several entries refused")
	}
}
