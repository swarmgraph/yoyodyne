package orchestrator

import (
	"context"
	"slices"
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
	if got := *evidence.Identical; got.RunID != f.entry.RunID || got.ApprovedHead != f.head || got.ApprovedTree != generation.Content ||
		got.Candidate != generation.Candidate || got.CandidateTree != generation.Content {
		t.Fatalf("identical = %#v, want the run, both heads and both trees", got)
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

// A candidate of several entries carries files no single approval judged, so
// the run's approval is never recorded as its review, whatever its trees.
func TestACandidateOfSeveralEntriesIsNeverCoveredByTheRunsApproval(t *testing.T) {
	t.Parallel()

	f := approvedWithModel(newQueueFixtureOn(t, false))
	verification, err := f.work()
	if err != nil || !verification.Verified || verification.Generation.Review.Identical == nil {
		t.Fatalf("Work() = %#v, %v; want the one-entry candidate covered", verification, err)
	}
	several := verification.Generation
	several.Heads = append(slices.Clone(several.Heads), strings.Repeat("a", 40))
	run, err := f.runs.Load(f.entry.RunID)
	if err != nil {
		t.Fatal(err)
	}
	evidence, identical, err := f.worker.identicalToApproved(context.Background(), f.entry, run, several)
	if err != nil || identical || evidence != nil {
		t.Fatalf("identicalToApproved() = %#v, %v, %v; want a candidate of two entries reviewed itself", evidence, identical, err)
	}
}

// fakeTrees answers one commit's tree as another, so Git reads a candidate's
// files as other than the ones recorded.
type fakeTrees struct {
	MergeQueueLander
	commit, tree string
}

func (f fakeTrees) CommitTree(ctx context.Context, commit string) (string, error) {
	if commit == f.commit {
		return f.tree, nil
	}
	return f.MergeQueueLander.CommitTree(ctx, commit)
}

func TestACandidateLandsOnTheRunsApprovalOfIdenticalFilesWithItsChecksRun(t *testing.T) {
	t.Parallel()

	f := newPromotionFixtureOn(t, landLocally, approvedWithModel(newQueueFixtureOn(t, false)))
	generation := f.verify()
	if generation.Review.Identical == nil || f.reviewer.calls() != 0 || f.checks.calls() != 1 {
		t.Fatalf("review = %#v with %d reviews and %d check runs, want the approval reused and the checks run", generation.Review, f.reviewer.calls(), f.checks.calls())
	}
	promoted, err := f.promote()
	if err != nil || !promoted.Landed {
		t.Fatalf("Promote() = %#v, %v; want the candidate landed", promoted, err)
	}
	if f.local("main") != generation.Candidate {
		t.Fatalf("main = %s, want the candidate %s", f.local("main"), generation.Candidate)
	}
}

// The recorded trees agree, and Git, read again under the promotion lease just
// before landing, does not: nothing lands, the generation is set aside, and
// nothing is charged, so the entry is built again and reviewed itself.
func TestACandidateWhoseFilesDifferAtLandingDoesNotLandOnTheEarlierApproval(t *testing.T) {
	t.Parallel()

	f := newPromotionFixtureOn(t, landLocally, approvedWithModel(newQueueFixtureOn(t, false)))
	generation := f.verify()
	if generation.Review.Identical == nil {
		t.Fatalf("review = %#v, want the approval reused", generation.Review)
	}
	base := f.local("main")
	f.promoter.Lander = fakeTrees{MergeQueueLander: f.lander, commit: generation.Candidate, tree: strings.Repeat("e", 40)}
	promoted, err := f.promote()
	if err != nil {
		t.Fatalf("Promote() error = %v", err)
	}
	if promoted.Landed || !promoted.Drift || promoted.Refusal != "" {
		t.Fatalf("Promote() = %#v, want nothing landed and the candidate set aside to be built again", promoted)
	}
	if f.local("main") != base {
		t.Fatal("a candidate whose files differ from the approved head's moved main")
	}
	generations := f.generations()
	latest := generations[len(generations)-1]
	if latest.Invalidated == nil || latest.Invalidated.Reason != runstate.MergeQueueReviewedFilesDiffer {
		t.Fatalf("generation invalidated = %#v, want it set aside because its files differ", latest.Invalidated)
	}
	attempts := f.landing().Attempts
	if len(attempts) != 1 || attempts[0].SetAside == nil || !attempts[0].SetAside.Drift ||
		!strings.Contains(attempts[0].SetAside.Reason, "does not answer for it") || len(attempts[0].Mutations) != 0 {
		t.Fatalf("attempts = %#v, want the one attempt set aside before any change, charged nothing", attempts)
	}
}
