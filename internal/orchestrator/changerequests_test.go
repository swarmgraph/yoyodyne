package orchestrator

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const askedChange = "review-61"

// changesAsked is a person-merge fixture, of a member of an open epic, whose pull
// request carries one change request beside the comment and approval it has.
func changesAsked(t *testing.T) (personMergeRepairFixture, Reconciler) {
	t.Helper()
	f := newPersonMergeRepairFixture(t)
	number := f.run.PullRequest.Number
	reading := f.feedback.readings[number]
	reading.Reviews = append(reading.Reviews, publish.FeedbackReview{ID: 61, Author: "teammate", State: publish.ReviewChangesRequested, Body: "Please rename the flag.", At: reading.Comments[0].At})
	f.feedback.readings[number] = reading
	decide, add := epicMode(t, blockedMember)
	add(f.run.WorkItemID)
	reconciler := f.reconciler(t)
	reconciler.Feedback, reconciler.Reports, reconciler.MayStart = f.feedback, f.reports, decide
	reconciler.Capacity, reconciler.RepairLimit = 1, 3
	return f, reconciler
}

// earlierRequests is what an earlier build put to the Lead Product Manager.
type earlierRequests struct {
	answered, unanswered []string
	readErr, writeErr    error
}

func (e *earlierRequests) Asked(context.Context, string, int) ([]string, []string, error) {
	return slices.Clone(e.answered), slices.Clone(e.unanswered), e.readErr
}

func (e *earlierRequests) ToRepair(_ context.Context, _ string, _ int, ids []string) error {
	if e.writeErr != nil {
		return e.writeErr
	}
	e.unanswered = slices.DeleteFunc(e.unanswered, func(id string) bool { return slices.Contains(ids, id) })
	return nil
}

func takeUp(t *testing.T, reconciler Reconciler) FeedbackSettlement {
	t.Helper()
	settled, err := reconciler.TakeUpFeedback(context.Background())
	if err != nil || len(settled) != 1 {
		t.Fatalf("settled = %#v, %v; want the one waiting pull request", settled, err)
	}
	return settled[0]
}

// A change request on a member's open pull request starts its repair with no
// provider call before it, once, and the repaired change is independently reviewed
// before it reaches the pull request.
func TestAChangeRequestOnAMembersPullRequestGoesStraightToItsRepairAndThenToReview(t *testing.T) {
	t.Parallel()
	f, reconciler := changesAsked(t)
	calls, reviews, head := len(f.provider.RequestsMade()), f.reviews(), f.run.PullRequest.HeadCommit
	if settled := takeUp(t, reconciler); !settled.RepairStarted || settled.Listed != 1 {
		t.Fatalf("settled = %#v; want the round started and the comment listed", settled)
	}
	if made := len(f.provider.RequestsMade()) - calls; made != 0 {
		t.Fatalf("%d provider calls were made before the repair, want none", made)
	}
	live := f.load(t)
	if live.ForgeFeedback == nil || live.ForgeFeedback.PullRequest != f.run.PullRequest.Number || len(live.ForgeFeedback.Items) != 1 || live.ForgeFeedback.Items[0].ID != askedChange {
		t.Fatalf("the round answers %#v, want the change request on the same pull request", live.ForgeFeedback)
	}

	f.repairing.Store(true)
	continued, err := reconciler.ContinueFeedbackRepairs(context.Background())
	if err != nil || len(continued) != 1 || continued[0].Failure != "" {
		t.Fatalf("continued = %#v, %v", continued, err)
	}
	repaired := f.load(t)
	if made := f.reviews() - reviews; made != 1 {
		t.Fatalf("the repaired change was reviewed %d times, want once", made)
	}
	if !repaired.WaitingOnAPersonsMerge() || repaired.PullRequest.HeadCommit == head || repaired.ReviewHeadCommit == "" || repaired.RepairAttempts != f.run.RepairAttempts+1 {
		t.Fatalf("run = %s, head %s, reviewed %s, %d attempts; want the reviewed repair on the pull request", repaired.Status, repaired.PullRequest.HeadCommit, repaired.ReviewHeadCommit, repaired.RepairAttempts)
	}
	if settled := takeUp(t, reconciler); settled.New != 0 || settled.RepairStarted {
		t.Fatalf("settled again = %#v; want nothing new", settled)
	}
}

// readPast is the record an earlier build left of a change request it judged
// outside the epic: read, with no repair.
func readPast(t *testing.T, f personMergeRepairFixture, reading publish.FeedbackReading) {
	t.Helper()
	items := slices.DeleteFunc(feedbackItemsOf(reading), func(item runstate.ForgeFeedbackItem) bool { return item.ID != askedChange })
	if len(items) != 1 {
		t.Fatalf("the reading holds %#v", items)
	}
	_, lease, err := f.store.AdoptRun(context.Background(), f.run.RunID)
	if err != nil {
		t.Fatal(err)
	}
	defer lease.Release()
	if _, err := f.store.Update(context.Background(), f.run.RunID, runstate.FeedbackRead{Number: f.run.PullRequest.Number, Read: items, At: items[0].At, Answered: []string{askedChange}}); err != nil {
		t.Fatal(err)
	}
}

// A change request an earlier build judged outside keeps the Lead Product Manager's
// answer, and one she has not answered is repaired at the next check, once.
func TestAnEarlierChangeRequestKeepsItsAnswerOrIsRepaired(t *testing.T) {
	t.Parallel()
	for _, recorded := range []bool{true, false} {
		name := "read past by the earlier build"
		if !recorded {
			name = "judged and not yet read past"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			for _, answered := range []bool{true, false} {
				f, reconciler := changesAsked(t)
				if recorded {
					readPast(t, f, f.feedback.readings[f.run.PullRequest.Number])
				}
				earlier := &earlierRequests{unanswered: []string{askedChange, "review-gone"}}
				if answered {
					earlier = &earlierRequests{answered: []string{askedChange}}
				}
				reconciler.EarlierChangeRequests = earlier
				settled := takeUp(t, reconciler)
				if settled.RepairStarted == answered || settled.Failure != "" {
					t.Fatalf("answered %t: settled = %#v", answered, settled)
				}
				if answered {
					if again := takeUp(t, reconciler); again.New != 0 || again.RepairStarted {
						t.Fatalf("settled again = %#v; want nothing new", again)
					}
					continue
				}
				if live := f.load(t); live.RepairAttempts != 1 || len(live.ForgeFeedback.Items) != 1 || live.PullRequest.Feedback.Carried != nil {
					t.Fatalf("run = %d attempts answering %#v, feedback %#v; want one round for the request", live.RepairAttempts, live.ForgeFeedback, live.PullRequest.Feedback)
				}
				if !slices.Equal(earlier.unanswered, []string{"review-gone"}) {
					t.Errorf("still to put back = %v, want only what the pull request does not show", earlier.unanswered)
				}
				f.repairing.Store(true)
				if _, err := reconciler.ContinueFeedbackRepairs(context.Background()); err != nil {
					t.Fatal(err)
				}
				if again := takeUp(t, reconciler); again.New != 0 || again.RepairStarted {
					t.Fatalf("settled again = %#v; want no second repair", again)
				}
			}
		})
	}
}

// What cannot be read or written of an earlier change request starts nothing, and
// the next check repairs it once.
func TestAnEarlierChangeRequestThatCannotBePutBackIsLeftForTheNextCheck(t *testing.T) {
	t.Parallel()
	f, reconciler := changesAsked(t)
	readPast(t, f, f.feedback.readings[f.run.PullRequest.Number])
	earlier := &earlierRequests{unanswered: []string{askedChange}, readErr: errors.New("the disk is full")}
	reconciler.EarlierChangeRequests = earlier
	for range 2 {
		if settled := takeUp(t, reconciler); settled.RepairStarted || settled.Listed != 0 || !strings.Contains(settled.Failure, "the disk is full") {
			t.Fatalf("settled = %#v; want everything left", settled)
		}
		earlier.readErr, earlier.writeErr = nil, errors.New("the disk is full")
	}
	earlier.writeErr = nil
	if settled := takeUp(t, reconciler); !settled.RepairStarted {
		t.Fatalf("settled = %#v; want the repair", settled)
	}
	if live := f.load(t); live.RepairAttempts != 1 || len(live.ForgeFeedback.Items) != 1 {
		t.Fatalf("run = %d attempts answering %#v; want one round for the request", live.RepairAttempts, live.ForgeFeedback)
	}
}
