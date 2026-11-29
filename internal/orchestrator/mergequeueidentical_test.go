package orchestrator

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/review"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// approvedWithModel is the fixture's run with the model its review was made
// on, as every run's approval records.
func approvedWithModel(f *queueFixture) *queueFixture {
	f.runs.(*admittedRun).state.ReviewModel = "opus"
	f.runs.(*admittedRun).state.ReviewSummary = "The change adds feature.txt as asked."
	return f
}

func TestACandidateIdenticalToTheApprovedHeadIsNotReviewedAgain(t *testing.T) {
	t.Parallel()

	f := approvedWithModel(newQueueFixtureOn(t, false))
	verification, err := f.work()
	if err != nil {
		t.Fatalf("Work() error = %v", err)
	}
	if !verification.Verified {
		t.Fatalf("Work() = %#v, want the entry verified", verification)
	}
	if f.reviewer.calls() != 0 {
		t.Fatalf("reviewer asked %d times, want no review session for a candidate identical to the approved head", f.reviewer.calls())
	}
	generation := verification.Generation
	if content := gitLine(t, f.repository, "rev-parse", f.head+"^{tree}"); content != generation.Content {
		t.Fatalf("the fixture's candidate files %s are not the approved head's %s", generation.Content, content)
	}
	evidence := generation.Review
	if evidence == nil || evidence.Identical == nil {
		t.Fatalf("review = %#v, want the run's approval recorded as the candidate's review", evidence)
	}
	if evidence.Decision != string(review.DecisionApprove) || evidence.SessionID != "earlier-reviewer-session" || evidence.Model != "opus" ||
		evidence.Summary != "The change adds feature.txt as asked." || evidence.Binding != generation.Binding() {
		t.Fatalf("review = %#v, want the earlier approval's session, model and summary bound to this candidate", evidence)
	}
	if got := *evidence.Identical; got.RunID != f.entry.RunID || got.ApprovedHead != f.head || got.Content != generation.Content {
		t.Fatalf("identical = %#v, want the run, the approved head and its files", got)
	}
	says := evidence.Says()
	for _, want := range []string{"no new review was run", "identical to " + f.head[:12], "run " + f.entry.RunID, "earlier-reviewer-session"} {
		if !strings.Contains(says, want) {
			t.Fatalf("Says() = %q, want it to contain %q", says, want)
		}
	}
	if _, err := f.queue.VerifiedGeneration(queueKey, f.entry.EntryID, f.configured()); err != nil {
		t.Fatalf("VerifiedGeneration() error = %v, want the candidate verified on the earlier approval", err)
	}
	// Asked again, the evidence stands and still nothing is reviewed.
	if again, err := f.work(); err != nil || !again.Verified || f.reviewer.calls() != 0 {
		t.Fatalf("second Work() = %#v, %v with %d reviews, want it verified with none", again, err, f.reviewer.calls())
	}
}

func TestACandidateWhoseFilesDifferFromTheApprovedHeadIsReviewed(t *testing.T) {
	t.Parallel()

	// The target moved after the change was cut, so catching up with it brings
	// in a file the approving review never saw.
	f := approvedWithModel(newQueueFixture(t))
	verification, err := f.work()
	if err != nil || !verification.Verified {
		t.Fatalf("Work() = %#v, %v, want the entry verified", verification, err)
	}
	if f.reviewer.calls() != 1 {
		t.Fatalf("reviewer asked %d times, want a full review of a candidate whose files differ", f.reviewer.calls())
	}
	if evidence := verification.Generation.Review; evidence.Identical != nil || evidence.SessionID != "reviewer-session" || evidence.Says() != "" {
		t.Fatalf("review = %#v, want the candidate's own review", evidence)
	}
}

func TestAnIdenticalCandidateIsReviewedWhereTheRunsRecordDoesNotTieItsApprovalToTheHead(t *testing.T) {
	t.Parallel()

	for name, change := range map[string]func(*runstate.State){
		"no approval":       func(s *runstate.State) { s.ReviewDecision = runstate.ReviewRepair },
		"no reviewer model": func(s *runstate.State) { s.ReviewModel = "" },
		"an approval of another head": func(s *runstate.State) {
			s.ReviewHeadCommit, s.HarnessCommit = strings.Repeat("a", 40), ""
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := approvedWithModel(newQueueFixtureOn(t, false))
			change(&f.runs.(*admittedRun).state)
			verification, err := f.work()
			if err != nil {
				t.Fatalf("Work() error = %v", err)
			}
			if f.reviewer.calls() != 1 {
				t.Fatalf("reviewer asked %d times, want a full review", f.reviewer.calls())
			}
			if evidence := verification.Generation.Review; evidence == nil || evidence.Identical != nil {
				t.Fatalf("review = %#v, want the candidate's own review", evidence)
			}
		})
	}
}
