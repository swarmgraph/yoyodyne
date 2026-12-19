package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// idleLog is the scheduler's watch log as a test writes it.
type idleLog struct {
	transitions []runstate.WatchTransition
}

func (l *idleLog) List() ([]runstate.WatchTransition, error) { return l.transitions, nil }

// say writes one account of the empty slots, as the scheduler does when its
// account changes.
func (l *idleLog) say(at time.Time, account runstate.EmptySlots) {
	account.At = at.UTC()
	if !account.Cleared {
		account.Since = account.At
	}
	l.transitions = append(l.transitions, runstate.WatchTransition{SessionID: "watch-1", State: runstate.WatchWatching, At: at.UTC(), EmptySlots: &account})
}

// runStarted is when a test's last developer run started.
type runStarted struct{ at time.Time }

func (r *runStarted) LastRunStartedSince(since time.Time) (time.Time, error) {
	if r.at.IsZero() || r.at.Before(since) {
		return time.Time{}, nil
	}
	return r.at, nil
}

var (
	queueEmpty = runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsNoReadyWork}
	slotFilled = runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsFilled}
)

// idleReview is the daily review's trigger with idle developers wired, the
// day's review already recorded for the 20th so only idleness starts one.
func idleReview(t *testing.T) (*dailyReview, *idleLog, *runStarted) {
	t.Helper()
	r := newDailyReview(t)
	day := runstate.GoalReview{Trigger: runstate.GoalReviewDaily, Day: "2026-11-20", StartedAt: novemberDay(20, 9, 0)}
	if _, err := r.reviews.Begin(context.Background(), day, nil); err != nil {
		t.Fatalf("Begin() error = %v", err)
	}
	log, started := &idleLog{}, &runStarted{}
	r.trigger.IdleSessions = log
	r.trigger.RunStarts = started
	return r, log, started
}

func (r *dailyReview) idle(t *testing.T, since time.Time) (runstate.GoalReview, bool) {
	t.Helper()
	record, _, err := r.reviews.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	return record.Idle(since.UTC())
}

// A stretch counts from the first free slot with nothing to start. It starts
// the review once when it reaches the 30 minute limit, through the same pass
// the daily review uses, and not again while it goes on.
func TestAnIdleStretchStartsTheReviewOnceAtItsLimit(t *testing.T) {
	t.Parallel()

	r, log, _ := idleReview(t)
	log.say(novemberDay(20, 9, 50), slotFilled)
	log.say(novemberDay(20, 10, 0), queueEmpty)

	if fired := r.pull(t, novemberDay(20, 10, 29)); len(fired.Fired) != 0 {
		t.Fatalf("fired at 10:29 = %+v, want nothing before the limit", fired.Fired)
	}
	fired := r.pull(t, novemberDay(20, 10, 30))
	if len(fired.Fired) != 1 || fired.Fired[0].Task != "lead-pm" || fired.Fired[0].Summoned != goalReviewIdleSummons {
		t.Fatalf("fired at 10:30 = %+v, want the review's pass, started by idle developers", fired.Fired)
	}
	message := r.role.messages[len(r.role.messages)-1]
	for _, want := range []string{
		"# Review of unmet goals: developers have had nothing to start",
		"This pass is also this review of the goals, started because developers had nothing to start",
		"Developer slots have had nothing to start since 10:00 PST on Nov 20, 2026, which reached the 30m0s limit at 10:30 PST on Nov 20, 2026",
		"Work that a free developer slot can start now is what this review most has to find or admit.",
		"Goals to go through (2)",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("message lacks %q:\n%s", want, message)
		}
	}
	review, found := r.idle(t, novemberDay(20, 10, 0))
	if !found || review.Trigger != runstate.GoalReviewIdle || review.Outcome != runstate.GoalReviewCompleted || len(review.GoneThrough) != 2 {
		t.Fatalf("idle review = %+v, %v, want it completed over both goals", review, found)
	}

	// The stretch goes on: nothing more starts, and the goals changing does not
	// start it again.
	r.source.reading.Items[0].Priority = 0
	turns := len(r.role.messages)
	for _, at := range []time.Time{novemberDay(20, 11, 0), novemberDay(20, 13, 0)} {
		if fired := r.pull(t, at); len(fired.Fired) != 0 || len(r.role.messages) != turns {
			t.Fatalf("fired at %s = %+v, want the review started once for the stretch", at.Format(time.Kitchen), fired.Fired)
		}
	}
}

// A developer run starting ends the stretch, whether or not the watch log says
// so; the next stretch counts from the run's start. A stretch in which nothing
// the review reads has changed starts no pass, and the record says so and why.
func TestANewStretchWithNothingChangedStartsNoReview(t *testing.T) {
	t.Parallel()

	r, log, started := idleReview(t)
	log.say(novemberDay(20, 10, 0), queueEmpty)
	if fired := r.pull(t, novemberDay(20, 10, 30)); len(fired.Fired) != 1 {
		t.Fatalf("fired = %+v, want the first stretch's review", fired.Fired)
	}

	// A run starts into one slot while another stays free with nothing ready,
	// so the scheduler's account does not change.
	started.at = novemberDay(20, 11, 0).UTC()
	if fired := r.pull(t, novemberDay(20, 11, 29)); len(fired.Fired) != 0 {
		t.Fatalf("fired at 11:29 = %+v, want nothing before the new stretch's limit", fired.Fired)
	}
	turns := len(r.role.messages)
	if fired := r.pull(t, novemberDay(20, 11, 30)); len(fired.Fired) != 0 || len(r.role.messages) != turns {
		t.Fatalf("fired at 11:30 = %+v, want no pass and no provider call over unchanged goals", fired.Fired)
	}
	review, found := r.idle(t, novemberDay(20, 11, 0))
	if !found || review.Outcome != runstate.GoalReviewNothingChanged || len(review.Unchanged) != 2 {
		t.Fatalf("idle review = %+v, %v, want the new stretch recorded with every goal unchanged", review, found)
	}
	for _, want := range []string{"nothing to start since 11:00 PST on Nov 20, 2026", "It started no pass and spent no provider call, because every goal is unchanged since a review last went through it."} {
		if !strings.Contains(review.Reason, want) {
			t.Errorf("reason lacks %q: %s", want, review.Reason)
		}
	}

	// The scheduler filling the slots and then finding the queue empty again
	// is a third stretch, which goes through a goal that changed.
	log.say(novemberDay(20, 12, 0), slotFilled)
	log.say(novemberDay(20, 12, 10), queueEmpty)
	r.source.reading.Items[1].Priority = 0
	fired := r.pull(t, novemberDay(20, 12, 40))
	if len(fired.Fired) != 1 || fired.Fired[0].Summoned != goalReviewIdleSummons {
		t.Fatalf("fired at 12:40 = %+v, want the third stretch's review", fired.Fired)
	}
	if message := r.role.messages[len(r.role.messages)-1]; !strings.Contains(message, "Goals to go through (1)") {
		t.Errorf("message does not go through the changed goal alone:\n%s", message)
	}
}

// Ready work every slot could start is not idleness: an account that leaves a
// slot empty only because a slot is still counted taken does not start the
// review, and neither does a session whose slots are all taken.
func TestSlotsThatAreNotFreeStartNoReview(t *testing.T) {
	t.Parallel()

	r, log, _ := idleReview(t)
	log.say(novemberDay(20, 10, 0), runstate.EmptySlots{Cause: ownership.EmptySlotStillCounted, Reason: "a slot is still counted for yoyodyne-9", Slots: []int{1}})
	log.say(novemberDay(20, 10, 5), runstate.EmptySlots{Cleared: true, Ended: runstate.EmptySlotsEveryTaken, Taken: 1, TakenBy: []runstate.EmptySlotHolder{{WorkItemID: "yoyodyne-9"}}})
	if fired := r.pull(t, novemberDay(20, 12, 0)); len(fired.Fired) != 0 {
		t.Fatalf("fired = %+v, want nothing while no slot is free", fired.Fired)
	}
	record, _, err := r.reviews.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if last, _ := record.Last(); last.Trigger == runstate.GoalReviewIdle {
		t.Fatalf("last review = %+v, want none recorded for idleness", last)
	}
}

// Where developers are still idle an hour after the stretch reached its limit
// and no review has finished, one warning report goes to the Lead Product
// Manager, once for the stretch.
func TestAStretchAnHourPastItsLimitWithNoReviewFinishedWarnsOnce(t *testing.T) {
	t.Parallel()

	r, log, _ := idleReview(t)
	filed := &filedReports{}
	r.trigger.Breakage = filed
	r.trigger.Attribution = report.Attribution{ProductID: "example", RepositoryID: "example"}
	log.say(novemberDay(20, 10, 0), queueEmpty)
	// The stretch's review began in another process at its limit, and its
	// Lead Product Manager's pass is still going there.
	running := runstate.GoalReview{
		Trigger: runstate.GoalReviewIdle, IdleSince: novemberDay(20, 10, 0), StartedAt: novemberDay(20, 10, 30),
		GoneThrough: []runstate.GoalReviewEntry{{Goal: "nearly-autonomous", Fingerprint: "f"}},
	}
	if _, err := r.reviews.Begin(context.Background(), running, []string{"nearly-autonomous", "plain-language"}); err != nil {
		t.Fatalf("Begin() error = %v", err)
	}

	if r.pull(t, novemberDay(20, 11, 29)); len(filed.filed) != 0 {
		t.Fatalf("reports at 11:29 = %+v, want none before the hour is out", filed.filed)
	}
	r.pull(t, novemberDay(20, 11, 30))
	if len(filed.filed) != 1 {
		t.Fatalf("reports at 11:30 = %+v, want one warning", filed.filed)
	}
	warning := filed.filed[0]
	if warning.Severity != report.SeverityWarning || warning.For != domain.RoleProductManager || warning.Role != report.HarnessReporter {
		t.Errorf("report = %+v, want the harness's warning to the Lead Product Manager", warning)
	}
	for _, want := range []string{"Developer slots have had nothing to start since 10:00 PST on Nov 20, 2026", "past the 30m0s limit by more than an hour since 10:30 PST on Nov 20, 2026", "no review of unmet goals has finished"} {
		if !strings.Contains(warning.Message, want) {
			t.Errorf("warning lacks %q: %s", want, warning.Message)
		}
	}
	r.pull(t, novemberDay(20, 13, 0))
	if len(filed.filed) != 1 {
		t.Fatalf("reports = %d, want the warning filed once for the stretch", len(filed.filed))
	}
}

// A stretch whose review finished files no warning however long it goes on,
// and neither does one whose review could not run, which has filed its own.
func TestAStretchWhoseReviewEndedFilesNoIdleWarning(t *testing.T) {
	t.Parallel()

	for _, failing := range []bool{false, true} {
		r, log, _ := idleReview(t)
		filed := &filedReports{}
		r.trigger.Breakage = filed
		r.trigger.Attribution = report.Attribution{ProductID: "example", RepositoryID: "example"}
		log.say(novemberDay(20, 10, 0), queueEmpty)
		if failing {
			r.role.failure = errors.New("the provider refused the turn")
		}
		r.pull(t, novemberDay(20, 10, 30))
		r.role.failure = nil
		r.pull(t, novemberDay(20, 12, 0))
		want := 0
		if failing {
			want = 1
		}
		if len(filed.filed) != want {
			t.Fatalf("failing = %v: reports = %+v, want %d", failing, filed.filed, want)
		}
		if failing && !strings.Contains(filed.filed[0].Message, "because developers had nothing to start could not run") {
			t.Errorf("the review's own warning does not say which review it was: %s", filed.filed[0].Message)
		}
	}
}

// The limit is the trigger's where it is given one.
func TestTheIdleLimitIsConfigurable(t *testing.T) {
	t.Parallel()

	r, log, _ := idleReview(t)
	r.trigger.GoalReviewIdleAfter = 10 * time.Minute
	log.say(novemberDay(20, 10, 0), queueEmpty)
	if fired := r.pull(t, novemberDay(20, 10, 10)); len(fired.Fired) != 1 || fired.Fired[0].Summoned != goalReviewIdleSummons {
		t.Fatalf("fired at 10:10 = %+v, want the review at the configured 10 minutes", fired.Fired)
	}
}
