package publicationtests

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The reproduction of the lost change request (yoyodyne-r5gkq), as a member of
// the order-of-events suite (internal/runstate/orderofevents_test.go). The
// suite's tests are in the run store's package, and this component's fixture
// is not, so it follows the suite's pattern here: every check after the first
// is made by a process started after a restart, through a run store opened
// anew over the same state folder, and the acts outside the harness — a repair
// round started, a comment put on the development manager's list — are
// counted.
//
// The forge lists a pull request's reviews, its comments on lines, and its
// comments on the request in three separate reads. A check whose read of the
// reviews finished before a review was left can still find, in its read of the
// comments, a comment left a second later. The harness records what it acted
// on by the forge's identifier for each piece, so the next check still finds
// the review; a record of the newest time read would have hidden it.

// restartedStore is a run store opened anew over the state folder store keeps
// its records in, as a process started after a restart opens it.
func restartedStore(t *testing.T, store *runstate.Store) *runstate.Store {
	t.Helper()
	for root := filepath.Dir(store.Root()); root != filepath.Dir(root); root = filepath.Dir(root) {
		reopened, err := runstate.NewStore(root, "yoyodyne")
		if err == nil && reopened.Root() == store.Root() {
			return reopened
		}
	}
	t.Fatalf("no state folder opens the run store at %s", store.Root())
	return nil
}

// feedbackActs counts the acts outside the harness a check takes.
type feedbackActs struct{ rounds, listed, carried int }

// checkAs is one check of the forge by a process whose run store is store.
func (f *feedbackFixture) checkAs(t *testing.T, store *runstate.Store, reading publish.FeedbackReading, reports *collectedReports, acts *feedbackActs) orchestrator.FeedbackSettlement {
	t.Helper()
	reconciler := f.reconciler(t, &feedbackReader{reading: reading}, reports, 1, 3)
	reconciler.Store = waitingListing{store}
	settled, err := reconciler.TakeUpFeedback(context.Background())
	if err != nil {
		t.Fatalf("TakeUpFeedback() error = %v", err)
	}
	if len(settled) != 1 {
		if len(settled) == 0 {
			return orchestrator.FeedbackSettlement{}
		}
		t.Fatalf("TakeUpFeedback() = %#v, want the one request waiting", settled)
	}
	if settled[0].Failure != "" {
		t.Fatalf("check failed: %s", settled[0].Failure)
	}
	if settled[0].RepairStarted {
		acts.rounds++
	}
	acts.listed += settled[0].Listed
	acts.carried += settled[0].Carried
	return settled[0]
}

// hostRound carries a repair round the check started through to its repaired
// change pushed to the pull request, as the sweep that hosts it would, in a
// process whose run store is store.
func (f *feedbackFixture) hostRound(t *testing.T, store *runstate.Store) runstate.State {
	t.Helper()
	pipeline := f.pipeline
	pipeline.Store = store
	repairer := f.reconciler(t, &feedbackReader{}, &collectedReports{}, 1, 3)
	repairer.Store = waitingListing{store}
	repairer.Continue = pipeline.Continue
	hosted, err := repairer.ContinueFeedbackRepairs(context.Background())
	if err != nil || len(hosted) != 1 || !hosted[0].Continued || hosted[0].Failure != "" {
		t.Fatalf("ContinueFeedbackRepairs() = %#v, %v, want the round hosted", hosted, err)
	}
	repaired := testharness.LoadRun(t, store, f.run.RunID)
	if !repaired.WaitingOnAPersonsMerge() {
		t.Fatalf("repaired run = %s %s, want it waiting for a person again", repaired.Status, repaired.Phase)
	}
	return repaired
}

// A change request and a later ordinary comment arrive through the three reads
// in every order, the comment first included, and in the same second: the
// change request starts exactly one repair round and the comment is listed
// exactly once, and checks after a restart, reading everything again, act on
// neither again. Where the change request is found first, its round takes the
// run off the list of those waiting on a person until the repaired head is
// pushed, so the comment is listed by the check after that.
func TestOrderAChangeRequestIsActedOnOnceWhateverOrderTheForgesReadsFindIt(t *testing.T) {
	t.Parallel()
	type arrival int
	const (
		together arrival = iota
		commentFirst
		requestFirst
	)
	for _, request := range []string{"review", "line comment"} {
		for _, comment := range []string{"comment", "commenting review"} {
			for _, order := range []arrival{together, commentFirst, requestFirst} {
				for _, gap := range []time.Duration{time.Second, 0} {
					name := fmt.Sprintf("%s then %s, order %d, %s apart", request, comment, order, gap)
					t.Run(name, func(t *testing.T) {
						t.Parallel()
						fixture := newFeedbackFixture(t)
						at := fixture.after(5)
						var asks, says publish.FeedbackReading
						if request == "review" {
							asks.Reviews = []publish.FeedbackReview{{ID: 101, Author: "ada", State: publish.ReviewChangesRequested, Body: "Please rename the flag.", At: at}}
						} else {
							asks.LineComments = []publish.FeedbackComment{{ID: 102, Author: "ada", Body: "Rename this.", At: at, Path: "feature.txt", Line: 1}}
						}
						if comment == "comment" {
							says.Comments = []publish.FeedbackComment{{ID: 103, Author: "linus", Body: "Why a flag?", At: at.Add(gap)}}
						} else {
							says.Reviews = []publish.FeedbackReview{{ID: 104, Author: "linus", State: publish.ReviewCommented, Body: "Why a flag?", At: at.Add(gap)}}
						}
						both := publish.FeedbackReading{
							Reviews:      append(append([]publish.FeedbackReview(nil), asks.Reviews...), says.Reviews...),
							LineComments: asks.LineComments,
							Comments:     says.Comments,
						}
						var polls []publish.FeedbackReading
						switch order {
						case together:
							polls = []publish.FeedbackReading{both}
						case commentFirst:
							polls = []publish.FeedbackReading{says, both}
						case requestFirst:
							polls = []publish.FeedbackReading{asks, both}
						}
						reports := &collectedReports{}
						acts := &feedbackActs{}
						store := fixture.store
						for index, poll := range polls {
							if index > 0 {
								store = restartedStore(t, fixture.store)
							}
							fixture.checkAs(t, store, poll, reports, acts)
						}
						if acts.rounds != 1 {
							t.Fatalf("acts = %+v, want one repair round", *acts)
						}
						// The round is carried through to its repaired head. While it
						// ran the run was not waiting on a person, so a comment the
						// round's check did not reach is read by the check after it;
						// the same reading replayed after a restart then acts on
						// nothing.
						fixture.hostRound(t, restartedStore(t, fixture.store))
						fixture.checkAs(t, restartedStore(t, fixture.store), both, reports, acts)
						if again := fixture.checkAs(t, restartedStore(t, fixture.store), both, reports, acts); again.New != 0 {
							t.Fatalf("replayed check = %#v, want nothing new", again)
						}
						if acts.rounds != 1 || acts.listed != 1 || len(reports.reports) != 1 {
							t.Fatalf("after a restart acts = %+v with %d report(s), want still one repair round and one comment listed", *acts, len(reports.reports))
						}
					})
				}
			}
		}
	}
}

// A round answers at most runstate.MaxForgeFeedbackItems requests for changes.
// With one more than that asked for at once, the round is given the first of
// them and the last is recorded as carried; once the round's change is pushed,
// the next check, after a restart, starts a second round for the carried
// request alone, whose time is older than the new head, and nothing is lost or
// answered twice.
func TestOrderARequestForChangesPastWhatOneRoundAnswersIsCarriedToTheNext(t *testing.T) {
	t.Parallel()
	fixture := newFeedbackFixture(t)
	// The head was pushed two hours ago, so every request is older than the
	// head the first round pushes, and the carried one is read again only
	// because it is carried.
	recorded := testharness.LoadRun(t, fixture.store, fixture.run.RunID)
	published := *recorded.PullRequest
	pushed := published.PushedAt.Add(-2 * time.Hour)
	published.PushedAt = &pushed
	recorded.PullRequest = &published
	if err := fixture.store.Save(recorded); err != nil {
		t.Fatal(err)
	}
	fixture.run = testharness.LoadRun(t, fixture.store, fixture.run.RunID)
	count := runstate.MaxForgeFeedbackItems + 1
	var reading publish.FeedbackReading
	for index := range count {
		reading.Reviews = append(reading.Reviews, publish.FeedbackReview{
			ID: int64(200 + index), Author: "ada", State: publish.ReviewChangesRequested,
			Body: fmt.Sprintf("Change number %d.", index+1), At: fixture.after(5 + index),
		})
	}
	reports := &collectedReports{}
	acts := &feedbackActs{}
	first := fixture.checkAs(t, fixture.store, reading, reports, acts)
	if !first.RepairStarted || first.New != count || first.Carried != 1 {
		t.Fatalf("first check = %#v, want a round started with one request carried", first)
	}
	live := testharness.LoadRun(t, fixture.store, fixture.run.RunID)
	if len(live.ForgeFeedback.Items) != runstate.MaxForgeFeedbackItems || live.ForgeFeedback.Items[0].ID != runstate.FeedbackID("review", 200) {
		t.Fatalf("round input = %d item(s) starting %s, want the first %d", len(live.ForgeFeedback.Items), live.ForgeFeedback.Items[0].ID, runstate.MaxForgeFeedbackItems)
	}
	last := runstate.FeedbackID("review", int64(200+count-1))
	if carried := live.PullRequest.Feedback.Carried; len(carried) != 1 || carried[0].ID != last {
		t.Fatalf("carried = %#v, want %s alone", carried, last)
	}

	if repaired := fixture.hostRound(t, restartedStore(t, fixture.store)); !reading.Reviews[count-1].At.Before(*repaired.PullRequest.PushedAt) {
		t.Fatalf("the carried request at %s is not older than the repaired head pushed at %s", reading.Reviews[count-1].At, repaired.PullRequest.PushedAt)
	}
	second := fixture.checkAs(t, restartedStore(t, fixture.store), reading, reports, acts)
	if !second.RepairStarted || second.New != 1 || second.Carried != 0 {
		t.Fatalf("check after the round = %#v, want a second round for the carried request alone", second)
	}
	live = testharness.LoadRun(t, fixture.store, fixture.run.RunID)
	if len(live.ForgeFeedback.Items) != 1 || live.ForgeFeedback.Items[0].ID != last || len(live.PullRequest.Feedback.Carried) != 0 {
		t.Fatalf("second round input = %#v carried %#v, want %s alone and nothing carried", live.ForgeFeedback.Items, live.PullRequest.Feedback.Carried, last)
	}
	fixture.hostRound(t, restartedStore(t, fixture.store))
	if again := fixture.checkAs(t, restartedStore(t, fixture.store), reading, reports, acts); again.New != 0 {
		t.Fatalf("replayed check = %#v, want nothing new", again)
	}
	if acts.rounds != 2 || acts.carried != 1 {
		t.Fatalf("acts = %+v, want two rounds and one request carried once", *acts)
	}
}

// A record an earlier build wrote kept only the newest time it read and the
// identifiers read at that time. A change request older than that time, which
// the earlier build never saw, starts its repair round once, even though no
// head has been pushed since; the comment the earlier build acted on is not
// listed again, and the time is dropped from the record.
func TestOrderAChangeRequestOlderThanAnEarlierBuildsTimeMarkIsActedOnOnce(t *testing.T) {
	t.Parallel()
	fixture := newFeedbackFixture(t)
	at := fixture.after(5)
	comment := publish.FeedbackComment{ID: 302, Author: "linus", Body: "Why a flag?", At: at.Add(time.Second)}
	review := publish.FeedbackReview{ID: 301, Author: "ada", State: publish.ReviewChangesRequested, Body: "Please rename the flag.", At: at}
	recorded := testharness.LoadRun(t, fixture.store, fixture.run.RunID)
	published := *recorded.PullRequest
	mark := comment.At
	published.Feedback = &runstate.PullRequestFeedback{ReadAt: mark, Through: &mark, ThroughIDs: []string{runstate.FeedbackID("comment", comment.ID)}}
	recorded.PullRequest = &published
	if err := fixture.store.Save(recorded); err != nil {
		t.Fatal(err)
	}
	reading := publish.FeedbackReading{Reviews: []publish.FeedbackReview{review}, Comments: []publish.FeedbackComment{comment}}
	reports := &collectedReports{}
	acts := &feedbackActs{}
	if settled := fixture.checkAs(t, restartedStore(t, fixture.store), reading, reports, acts); !settled.RepairStarted || settled.New != 1 {
		t.Fatalf("check = %#v, want the change request found and a round started", settled)
	}
	live := testharness.LoadRun(t, fixture.store, fixture.run.RunID)
	if feedback := live.PullRequest.Feedback; feedback.Through != nil || feedback.ThroughIDs != nil ||
		!feedback.Handled(runstate.ForgeFeedbackItem{ID: runstate.FeedbackID("comment", comment.ID)}) {
		t.Fatalf("record = %#v, want the time mark dropped and the comment still named as acted on", feedback)
	}
	fixture.hostRound(t, restartedStore(t, fixture.store))
	if again := fixture.checkAs(t, restartedStore(t, fixture.store), reading, reports, acts); again.New != 0 {
		t.Fatalf("replayed check = %#v, want nothing new", again)
	}
	if acts.rounds != 1 || acts.listed != 0 || len(reports.reports) != 0 {
		t.Fatalf("acts = %+v with %d report(s), want one round and the comment the earlier build acted on not listed again", *acts, len(reports.reports))
	}
}
