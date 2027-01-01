package orchestrator

// The daily unmet-goal review (docs/designs/unmet-goal-review.md, sections 1,
// 2, 4 and 5).
//
// Once a day, at the first pull from 09:00 on the operator's local clock,
// whether or not any developer is idle, the harness reads every goal and the
// work serving it and records a review. For each goal it works out a
// fingerprint of what it read (internal/goalreview) and compares it with the
// one recorded by the last review that went through that goal and completed.
// A goal whose fingerprint is unchanged is said in one line, with the time of
// the review that went through it, and no provider call is spent on it. Where
// every goal is unchanged, nobody is woken: the review is still recorded, as
// the list of unchanged goals and the items the operator raised on purpose.
//
// # Two passes, the architect's first
//
// Where a goal changed, the architect's recurring task is summoned out of its
// cadence first, with the review's reason and the goals to go through. Her
// pass writes one entry for each, saying which holds the goal back from the
// designs' side, in the "goals" field of her account (sweep.Goal). The entries
// are recorded on the review as her pass ends.
//
// The Lead Product Manager's task is summoned next, at the first pull after
// the architect's pass has ended, or an hour after the review started where it
// has not: the review does not wait longer than that on her. Its message
// carries the review's report and the architect's entry under each goal, and
// names the goals it goes through without one. Her ordinary pass's work comes
// with it, so the review takes the place of one of her passes rather than
// adding one. Where no recurring task of the architect's is configured, the
// Lead Product Manager's pass is started at once and told so.
//
// Each step is recorded before the pass it starts, and the record is what
// makes each pass start once across every process. Only a Lead Product
// Manager's pass that completes records the goals it went through as gone
// through; one that did not leaves them changed, so the next day's review goes
// through them again rather than calling them unchanged since a review nobody
// finished.
//
// # When developers have nothing to start
//
// The review is also started when developer slots have had nothing to start
// for as long as execution.goal_review_idle_after, 30 minutes by default
// (section 1). The stretch of idleness is counted from the scheduler's own
// accounts of its empty slots on the watch log, and ends when a developer run
// starts (readmodel.CurrentIdleStretch, runstate.Store.LastRunStartedSince).
// Every goal counts as unmet for starting it, because no review records a goal
// as met yet. It is started once for a stretch, through the same two passes as
// the daily review, and is recorded with when the stretch began, so a stretch
// that goes on does not start it again. A stretch in which every goal is
// unchanged since a review last went through it is recorded as a review that
// started no pass, saying why, and wakes nobody. It is begun only while no
// other review's passes are under way and the day's review is not owed, which
// go first.
//
// The alarm that work has stopped (internal/watchdog, internal/slack) is not
// touched by any of this: it fires over ready work nothing starts, and goes on
// firing beside an idle stretch's review. Where developers are still idle an
// hour after a stretch reached its limit and no review has finished since,
// one warning report is filed to the Lead Product Manager for that stretch,
// which reaches the operator in the regular summaries.
//
// # A review that could not run
//
// Where the Lead Product Manager's pass could not be claimed or did not
// complete, the review could not run, and one warning report is filed to her
// saying why, once for that review (section 4). The architect's pass failing
// is not that: the review goes on without her account and says so.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/goalreview"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
)

// GoalReviewSource reads what the review goes through: the goals in force and
// the work items, each with the goal it serves. It is satisfied in the CLI
// over the goals documents and the tracker.
type GoalReviewSource interface {
	Read(ctx context.Context) (goalreview.Reading, error)
}

// GoalReviewRecord is where each review is recorded. It is satisfied by
// *runstate.GoalReviewStore.
type GoalReviewRecord interface {
	Load() (runstate.GoalReviews, bool, error)
	Begin(ctx context.Context, review runstate.GoalReview, goals []string) (runstate.GoalReviews, error)
	ArchitectDone(ctx context.Context, startedAt time.Time, completed bool, problem string, entries []runstate.GoalArchitectEntry, at time.Time) (runstate.GoalReviews, error)
	Lead(ctx context.Context, startedAt time.Time, without []string, at time.Time) (runstate.GoalReviews, error)
	Finish(ctx context.Context, startedAt time.Time, completed bool, problem string, at time.Time) (runstate.GoalReviews, error)
	Warned(ctx context.Context, startedAt time.Time, at time.Time) (bool, error)
	IdleWarned(ctx context.Context, since time.Time, at time.Time) (bool, error)
}

// goalReviewSummons is what a daily review's pass records as having brought it
// out of its cadence, and goalReviewIdleSummons what a review idle developers
// started records.
const (
	goalReviewSummons     = "the daily review of unmet goals"
	goalReviewIdleSummons = "the review of unmet goals started because developers had nothing to start"
)

// goalReviewSummoned is what a review's passes record as having brought them
// out of their cadence, which also names the review in what is said about it.
func goalReviewSummoned(review runstate.GoalReview) string {
	if review.Trigger == runstate.GoalReviewIdle {
		return goalReviewIdleSummons
	}
	return goalReviewSummons
}

// DefaultGoalReviewIdleAfter is how long developer slots go with nothing to
// start before the review is started, where the trigger is given no limit.
const DefaultGoalReviewIdleAfter = 30 * time.Minute

// goalReviewIdleWarnAfter is how long past the idle limit a stretch may go on
// with no review finished before the warning is filed (section 4).
const goalReviewIdleWarnAfter = time.Hour

// GoalReviewWatchLog is the scheduler's watch log, read for the stretch of
// idleness that starts the review. It is satisfied by *runstate.WatchStore.
type GoalReviewWatchLog interface {
	List() ([]runstate.WatchTransition, error)
}

// GoalReviewRunStarts says when a developer run last started at or after a
// moment. It is satisfied by *runstate.Store.
type GoalReviewRunStarts interface {
	LastRunStartedSince(since time.Time) (time.Time, error)
}

// goalReviewWired reports a trigger that runs the daily review, and the task it
// is delivered through: that of the role the list of handoffs says takes it.
func (t Trigger) goalReviewWired() (string, config.RecurringTask, bool) {
	if t.GoalReview == nil || t.GoalReviews == nil {
		return "", config.RecurringTask{}, false
	}
	return t.taskForRole(handoffs.TakerRole(handoffs.GoalsReviewed))
}

// goalReviewFirstTask is the task the review's first pass is taken as: that of
// the role the list of handoffs says hands the review over.
func (t Trigger) goalReviewFirstTask() (string, config.RecurringTask, bool) {
	return t.taskForRole(handoffs.GiverRole(handoffs.GoalsReviewed))
}

// goalReviewStep is what the review owes at one pull.
type goalReviewStep struct {
	// begin is today's review, not yet recorded, due since due.
	begin bool
	due   time.Time
	// idle is a review owed to the stretch of idleness that began at
	// idleSince, and due since due, when the stretch reached its limit.
	idle      bool
	idleSince time.Time
	// warnIdle is the warning owed to that stretch, which reached its limit at
	// idleReached an hour ago with no review finished since.
	warnIdle    bool
	idleReached time.Time
	// lead is a review waiting on the architect whose Lead Product Manager's
	// pass may now start.
	lead   bool
	review runstate.GoalReview
}

// goalReviewOwed reports what the review owes at now. It reads only the
// record, and where idle developers are wired the watch log and the run index,
// so a pull on which nothing is owed reads neither the goals nor the tracker. A
// review waiting on the architect is carried on before a new one is begun,
// which the record ends as never reaching its second pass; the day's review is
// begun before one for idle developers, which then finds the goals it went
// through unchanged.
func (t Trigger) goalReviewOwed(now time.Time) (goalReviewStep, error) {
	step := goalReviewStep{due: goalreview.DailyStart(now, t.GoalReviewZone)}
	record, _, err := t.GoalReviews.Load()
	if err != nil {
		return step, fmt.Errorf("read the record of the daily goal reviews, so the review waits until it can be read: %w", err)
	}
	idle, idleErr := t.goalReviewIdle(record, now)
	step.warnIdle, step.idleSince, step.idleReached = idle.warn, idle.since, idle.reached
	if last, found := record.Last(); found && last.Outcome == runstate.GoalReviewWaitingOnArchitect {
		step.lead, step.review = last.LeadDue(now), last
		if step.lead {
			step.due = last.StartedAt
		}
		return step, idleErr
	}
	_, done := record.Daily(goalreview.Day(step.due, t.GoalReviewZone))
	step.begin = !done
	if step.begin {
		return step, idleErr
	}
	if last, found := record.Last(); found && !last.Finished() {
		return step, idleErr
	}
	if idle.begin {
		step.idle, step.due = true, idle.reached
	}
	return step, idleErr
}

// idleOwed is what a stretch of idleness owes at one pull.
type idleOwed struct {
	since, reached time.Time
	begin, warn    bool
}

// goalReviewIdleAfter is the limit in force.
func (t Trigger) goalReviewIdleAfter() time.Duration {
	if t.GoalReviewIdleAfter > 0 {
		return t.GoalReviewIdleAfter
	}
	return DefaultGoalReviewIdleAfter
}

// goalReviewIdle reads the stretch of idleness standing at now, and what it
// owes: its review, where it has reached the limit and none is recorded for
// it, and the warning, where it went on an hour past the limit with no review
// finished since and no warning filed for it or for its review. A trigger
// wired without the watch log owes nothing for idleness.
func (t Trigger) goalReviewIdle(record runstate.GoalReviews, now time.Time) (idleOwed, error) {
	if t.IdleSessions == nil {
		return idleOwed{}, nil
	}
	sessions, err := t.IdleSessions.List()
	if err != nil {
		return idleOwed{}, fmt.Errorf("read the watch log for whether developers have had nothing to start, so the review for idle developers waits until it can be read: %w", err)
	}
	stretch, standing := readmodel.CurrentIdleStretch(sessions)
	if !standing {
		return idleOwed{}, nil
	}
	if t.RunStarts != nil {
		started, err := t.RunStarts.LastRunStartedSince(stretch.Since)
		if err != nil {
			return idleOwed{}, fmt.Errorf("read when a developer run last started, so the review for idle developers waits until it can be read: %w", err)
		}
		stretch = stretch.After(started)
	}
	owed := idleOwed{since: stretch.Since, reached: stretch.Since.Add(t.goalReviewIdleAfter())}
	if now.Before(owed.reached) {
		return idleOwed{}, nil
	}
	review, found := record.Idle(owed.since)
	owed.begin = !found
	if !now.Before(owed.reached.Add(goalReviewIdleWarnAfter)) && !record.IdleWarned.Equal(owed.since.UTC()) &&
		!record.FinishedSince(owed.reached) && (!found || review.WarnedAt.IsZero()) {
		owed.warn = true
	}
	return owed, nil
}

// warnIdleStretch files the one warning report for a stretch of idleness that
// went on an hour past its limit with no review finished. The record says
// whether it has already been filed for the stretch, so it is filed once.
func (t Trigger) warnIdleStretch(ctx context.Context, since, reached time.Time) error {
	if t.Breakage == nil {
		return nil
	}
	now := t.now()
	write, stopWriting := recordContext(ctx)
	first, err := t.GoalReviews.IdleWarned(write, since, now)
	stopWriting()
	if err != nil {
		return fmt.Errorf("record that the warning about developers left idle with no review of unmet goals was filed, so it is not filed: %w", err)
	}
	if !first {
		return nil
	}
	attribution := t.Attribution
	attribution.Role = report.HarnessReporter
	attribution.Agent = ""
	attribution.RunID = "goal-review-idle@" + since.UTC().Format(time.RFC3339)
	attribution.WorkItemID = ""
	collected, err := report.Collect([]report.Entry{{
		Severity: report.SeverityWarning,
		For:      domain.RoleProductManager,
		Message:  goalReviewIdleWarning(since, reached, t.goalReviewIdleAfter(), t.GoalReviewZone),
	}}, attribution, now)
	if err != nil {
		return fmt.Errorf("compose the warning about developers left idle with no review of unmet goals: %w", err)
	}
	for _, reported := range collected {
		if err := t.Breakage.Append(reported); err != nil {
			return fmt.Errorf("file the warning about developers left idle with no review of unmet goals: %w", err)
		}
	}
	return nil
}

// goalReviewIdleWarning is the two sentences that warning is said in.
func goalReviewIdleWarning(since, reached time.Time, limit time.Duration, zone *time.Location) string {
	return fmt.Sprintf("Developer slots have had nothing to start since %s, past the %s limit by more than an hour since %s, and no review of unmet goals has finished in that time. "+
		"Nobody has checked the admitted work against the unmet goals while developers wait; `yoyo sweeps` has the review's passes and why they did not finish.",
		goalreview.Moment(since, zone), limit, goalreview.Moment(reached, zone))
}

// goalReview records a review, today's or, where idleSince is not zero, the
// one for the stretch of idleness that began then, and, where any goal changed
// since a review last went through it, claims its first pass: the architect's,
// or the Lead Product Manager's where no task of the architect's is configured.
func (t Trigger) goalReview(ctx context.Context, name string, task config.RecurringTask, due, idleSince time.Time) (claimedFiring, bool, error) {
	record, _, err := t.GoalReviews.Load()
	if err != nil {
		return claimedFiring{}, false, fmt.Errorf("read the record of the daily goal reviews: %w", err)
	}
	reading, err := t.GoalReview.Read(ctx)
	if err != nil {
		return claimedFiring{}, false, fmt.Errorf("read the goals and the work serving them for the daily review, so it waits for a pull that can: %w", err)
	}
	now := t.now()
	prior := make(map[string]goalreview.Prior, len(record.Goals))
	reading.ArchitectEntries = make(map[string]string, len(record.Goals))
	for goal, reviewed := range record.Goals {
		prior[goal] = goalreview.Prior{Fingerprint: reviewed.Fingerprint, ReviewedAt: reviewed.ReviewedAt}
		reading.ArchitectEntries[goal] = reviewed.ArchitectEntry
	}
	outcomes := goalreview.Compare(reading, prior, now)
	raised := goalreview.Raised(reading.Items)

	review := runstate.GoalReview{
		Trigger:   runstate.GoalReviewDaily,
		Day:       goalreview.Day(due, t.GoalReviewZone),
		Reason:    fmt.Sprintf("It is the day's review, due from %s.", goalreview.Moment(due, t.GoalReviewZone)),
		StartedAt: now,
		Report:    goalreview.Report(outcomes, raised, t.GoalReviewZone),
	}
	if !idleSince.IsZero() {
		review.Trigger, review.Day, review.IdleSince = runstate.GoalReviewIdle, "", idleSince
		review.Reason = fmt.Sprintf("Developer slots have had nothing to start since %s, which reached the %s limit at %s, and no goal is recorded as met.",
			goalreview.Moment(idleSince, t.GoalReviewZone), t.goalReviewIdleAfter(), goalreview.Moment(due, t.GoalReviewZone))
	}
	goals := make([]string, 0, len(outcomes))
	for _, outcome := range outcomes {
		goals = append(goals, outcome.Goal.Reference)
		entry := runstate.GoalReviewEntry{Goal: outcome.Goal.Reference, Fingerprint: outcome.Fingerprint, Basis: outcome.Basis}
		if outcome.Unchanged {
			entry.Since = outcome.Since
			review.Unchanged = append(review.Unchanged, entry)
			continue
		}
		review.GoneThrough = append(review.GoneThrough, entry)
	}
	for _, item := range raised {
		review.Raised = append(review.Raised, item.ID)
	}
	architect, architectTask, hasArchitect := t.goalReviewFirstTask()
	if hasArchitect {
		review.Architect = &runstate.GoalReviewArchitect{Task: architect, StartedAt: now}
	}
	write, stopWriting := recordContext(ctx)
	_, err = t.GoalReviews.Begin(write, review, goals)
	stopWriting()
	if errors.Is(err, runstate.ErrGoalReviewRecorded) {
		return claimedFiring{}, false, nil
	}
	if err != nil {
		return claimedFiring{}, false, fmt.Errorf("record %s, so it is not started until it can be: %w", goalReviewSummoned(review), err)
	}
	// Every goal unchanged: the review is recorded and nobody is woken.
	if len(review.GoneThrough) == 0 {
		return claimedFiring{}, false, nil
	}
	if !hasArchitect {
		section, without := goalreview.ArchitectSection(goneThrough(review), nil, "no recurring task of the architect's is configured, so no pass of hers went first", "")
		review.WithoutArchitect = without
		return t.goalReviewLeadPass(ctx, name, task, review, section, due)
	}
	return t.goalReviewArchitectPass(ctx, architect, architectTask, review, due)
}

// goalReviewArchitectPass claims the architect's pass of a review just begun.
// A claim that fails ends her part of the review, so the Lead Product
// Manager's pass goes ahead at the next pull without her account.
func (t Trigger) goalReviewArchitectPass(ctx context.Context, name string, task config.RecurringTask, review runstate.GoalReview, due time.Time) (claimedFiring, bool, error) {
	now := review.StartedAt
	claimed, err := t.Claims.Summon(ctx, name, now)
	if err != nil {
		problem := fmt.Sprintf("the architect's pass for it could not be claimed: %v", err)
		write, stopWriting := recordContext(ctx)
		_, doneErr := t.GoalReviews.ArchitectDone(write, now, false, problem, nil, now)
		stopWriting()
		return claimedFiring{}, false, errors.Join(fmt.Errorf("claim the firing of the recurring task %s for the daily review of unmet goals: %w", name, err), doneErr)
	}
	goals := goneThrough(review)
	return claimedFiring{take: func(ctx context.Context) Fired {
		batch := t.amendmentBatch(task)
		addressed := t.addressedTo(task)
		return t.run(ctx, firing{
			name:      name,
			pass:      passName(claimed),
			task:      task,
			trigger:   runstate.PassTriggerSchedule,
			summoned:  goalReviewSummoned(review),
			message:   goalReviewArchitectMessage(review) + "\n\n" + wakeMessage(name, task, "", t.overdueFor(task), addressed, batch) + "\n" + sweep.GoalsContract(),
			batch:     batch,
			addressed: addressed,
			due:       due,
			account: func(answered bool, result *sweep.Result) string {
				var entries []runstate.GoalArchitectEntry
				put := make(map[string]bool, len(goals))
				other := map[string]bool{}
				if result != nil {
					for _, goal := range goals {
						put[goal] = true
						if entry, found := result.GoalEntry(goal); found {
							entries = append(entries, runstate.GoalArchitectEntry{Goal: goal, Entry: entry.Says()})
						}
					}
					for _, entry := range result.Goals {
						if goal := strings.TrimSpace(entry.Goal); !put[goal] {
							other[goal] = true
						}
					}
				}
				problem := ""
				if !answered {
					problem = "her pass did not complete"
				}
				write, stopWriting := recordContext(ctx)
				defer stopWriting()
				if _, err := t.GoalReviews.ArchitectDone(write, now, answered, problem, entries, t.now()); err != nil {
					return fmt.Sprintf("what the architect's pass of the daily review of unmet goals came to could not be recorded, so the Lead Product Manager's pass goes through the goals without her account an hour after the review started: %v", err)
				}
				if len(other) > 0 && answered {
					return fmt.Sprintf("the architect's account named %d goal(s) that the review did not put to her, and those entries are not handed on", len(other))
				}
				return ""
			},
		})
	}}, true, nil
}

// goalReviewLead claims the Lead Product Manager's pass of a review waiting on
// the architect, once the architect's pass has ended or an hour has passed.
func (t Trigger) goalReviewLead(ctx context.Context, name string, task config.RecurringTask, review runstate.GoalReview) (claimedFiring, bool, error) {
	now := t.now()
	absent := ""
	switch architect := review.Architect; {
	case architect == nil:
		absent = "no pass of hers went first"
	case architect.Running():
		absent = fmt.Sprintf("her pass had not finished an hour after the review started at %s, and the review does not wait longer than that", goalreview.Moment(review.StartedAt, t.GoalReviewZone))
	case architect.Outcome != runstate.GoalReviewCompleted:
		absent = "her pass did not complete"
		if why := strings.TrimSpace(architect.Problem); why != "" {
			absent += " (" + why + ")"
		}
	}
	taskName := ""
	if review.Architect != nil {
		taskName = review.Architect.Task
	}
	section, without := goalreview.ArchitectSection(goneThrough(review), review.ArchitectEntry, absent, taskName)
	write, stopWriting := recordContext(ctx)
	_, err := t.GoalReviews.Lead(write, review.StartedAt, without, now)
	stopWriting()
	if errors.Is(err, runstate.ErrGoalReviewLeadStarted) {
		return claimedFiring{}, false, nil
	}
	if err != nil {
		return claimedFiring{}, false, fmt.Errorf("record that the Lead Product Manager's pass of the daily review of unmet goals starts, so it is not started until it can be: %w", err)
	}
	review.WithoutArchitect = without
	return t.goalReviewLeadPass(ctx, name, task, review, section, review.StartedAt)
}

// goalReviewLeadPass claims the Lead Product Manager's pass that goes through
// the review's goals, handed the architect's account as section says it.
func (t Trigger) goalReviewLeadPass(ctx context.Context, name string, task config.RecurringTask, review runstate.GoalReview, section string, due time.Time) (claimedFiring, bool, error) {
	now := t.now()
	claimed, err := t.Claims.Summon(ctx, name, now)
	if err != nil {
		problem := fmt.Sprintf("the Lead Product Manager's pass for it could not be claimed: %v", err)
		write, stopWriting := recordContext(ctx)
		_, finishErr := t.GoalReviews.Finish(write, review.StartedAt, false, problem, now)
		stopWriting()
		warnErr := t.warnGoalReview(ctx, review, problem)
		return claimedFiring{}, false, errors.Join(fmt.Errorf("claim the firing of the recurring task %s for the daily review of unmet goals: %w", name, err), finishErr, warnErr)
	}
	goals := len(review.GoneThrough) + len(review.Unchanged)
	return claimedFiring{take: func(ctx context.Context) Fired {
		// What her ordinary pass is put comes with the review: see claimTask.
		batch := t.amendmentBatch(task)
		missing := t.reportMissingCapabilities(ctx, task.Role)
		addressed := t.addressedTo(task)
		return t.run(ctx, firing{
			name:      name,
			pass:      passName(claimed),
			task:      task,
			trigger:   runstate.PassTriggerSchedule,
			summoned:  goalReviewSummoned(review),
			message:   goalReviewMessage(review, goals, section) + "\n\n" + wakeMessage(name, task, "", t.overdueFor(task), addressed, batch) + missingCapabilitySection(missing),
			batch:     batch,
			addressed: addressed,
			due:       due,
			finish: func(answered bool) string {
				problem := ""
				if !answered {
					problem = "the Lead Product Manager's pass did not complete"
				}
				write, stopWriting := recordContext(ctx)
				defer stopWriting()
				if _, err := t.GoalReviews.Finish(write, review.StartedAt, answered, problem, t.now()); err != nil {
					return fmt.Sprintf("what became of the daily review of unmet goals could not be recorded, so its goals are gone through again at the next review: %v", err)
				}
				if !answered {
					said := fmt.Sprintf("the daily review's pass did not complete, so the %d goal(s) it was to go through are gone through again at the next review", len(review.GoneThrough))
					if err := t.warnGoalReview(ctx, review, problem); err != nil {
						said += "; " + err.Error()
					}
					return said
				}
				return ""
			},
		})
	}}, true, nil
}

// warnGoalReview files the one warning report to the Lead Product Manager that
// a review could not run, naming why. The record says whether it has already
// been filed for this review, so it is filed once.
func (t Trigger) warnGoalReview(ctx context.Context, review runstate.GoalReview, why string) error {
	if t.Breakage == nil {
		return nil
	}
	now := t.now()
	write, stopWriting := recordContext(ctx)
	first, err := t.GoalReviews.Warned(write, review.StartedAt, now)
	stopWriting()
	if err != nil {
		return fmt.Errorf("record that the warning about the daily review of unmet goals was filed, so it is not filed: %w", err)
	}
	if !first {
		return nil
	}
	attribution := t.Attribution
	attribution.Role = report.HarnessReporter
	attribution.Agent = ""
	attribution.RunID = "goal-review@" + review.StartedAt.UTC().Format(time.RFC3339)
	attribution.WorkItemID = ""
	collected, err := report.Collect([]report.Entry{{
		Severity: report.SeverityWarning,
		For:      domain.RoleProductManager,
		Message:  goalReviewWarning(review, why, t.GoalReviewZone),
	}}, attribution, now)
	if err != nil {
		return fmt.Errorf("compose the warning about the daily review of unmet goals: %w", err)
	}
	for _, reported := range collected {
		if err := t.Breakage.Append(reported); err != nil {
			return fmt.Errorf("file the warning about the daily review of unmet goals: %w", err)
		}
	}
	return nil
}

// goalReviewWarning is the two sentences the warning is said in.
func goalReviewWarning(review runstate.GoalReview, why string, zone *time.Location) string {
	if review.Trigger == runstate.GoalReviewIdle {
		return fmt.Sprintf("The review of unmet goals started at %s because developers had nothing to start could not run: %s. "+
			"Its %d changed goal(s) were not gone through, so nobody checked the order of admitted work against them while developers waited; the next review goes through them again, and `yoyo sweeps` has the pass's record.",
			goalreview.Moment(review.StartedAt, zone), strings.TrimSpace(why), len(review.GoneThrough))
	}
	return fmt.Sprintf("The daily review of unmet goals that started at %s could not run: %s. "+
		"Its %d changed goal(s) were not gone through, so nobody checked the order of admitted work against them today; the next day's review goes through them again, and `yoyo sweeps` has the pass's record.",
		goalreview.Moment(review.StartedAt, zone), strings.TrimSpace(why), len(review.GoneThrough))
}

// goalReviewTitle is the heading a review's message opens with, and occasion
// what the message calls the review.
func goalReviewTitle(review runstate.GoalReview) (title, occasion string) {
	if review.Trigger == runstate.GoalReviewIdle {
		return "Review of unmet goals: developers have had nothing to start", "this review of the goals, started because developers had nothing to start"
	}
	return "Daily review of unmet goals", "today's review of the goals"
}

// goneThrough is the references of the goals a review goes through.
func goneThrough(review runstate.GoalReview) []string {
	goals := make([]string, 0, len(review.GoneThrough))
	for _, entry := range review.GoneThrough {
		goals = append(goals, entry.Goal)
	}
	return goals
}

// goalReviewArchitectMessage is what the review puts in front of the
// architect's pass, ahead of her ordinary wake.
func goalReviewArchitectMessage(review runstate.GoalReview) string {
	title, occasion := goalReviewTitle(review)
	lines := []string{
		"# " + title + ": the architect's part",
		"",
		fmt.Sprintf("This pass is also the first half of %s (docs/designs/unmet-goal-review.md). %d goal(s) changed since a review last went through them, or were never gone through, and are listed first below; do not stop at nothing waiting in your own inbox.", occasion, len(review.GoneThrough)),
		"For each goal to go through, read the designs that serve it and say which of these holds: a design is wrong or missing, and you correct or write it on this pass where you can, or say when you will; a design rests on an unchecked assumption about a system outside the repository, and you say who can check it; every build item a design named has closed and the goal is still unmet, and you say what the design missed; or nothing about the designs holds the goal back.",
		"Write one entry for each such goal in the \"goals\" field of your account, as the end of this message says. The Lead Product Manager's review of the same goals is handed your entries, and starts without them an hour after this review began.",
		"",
		strings.TrimSpace(review.Report),
	}
	return strings.Join(withIdleReason(lines, review), "\n")
}

// withIdleReason puts why a review idle developers started runs after the
// sentence that opens its message, so the pass knows that work able to start
// is what is most wanted.
func withIdleReason(lines []string, review runstate.GoalReview) []string {
	if review.Trigger != runstate.GoalReviewIdle || strings.TrimSpace(review.Reason) == "" || len(lines) < 3 {
		return lines
	}
	said := strings.TrimSpace(review.Reason) + " Work that a free developer slot can start now is what this review most has to find or admit."
	return append(append(append([]string(nil), lines[:3]...), said), lines[3:]...)
}

// goalReviewMessage is what the review puts in front of the Lead Product
// Manager's pass, ahead of her ordinary wake.
func goalReviewMessage(review runstate.GoalReview, goals int, architect string) string {
	title, occasion := goalReviewTitle(review)
	lines := []string{
		"# " + title,
		"",
		fmt.Sprintf("This pass is also %s (docs/designs/unmet-goal-review.md). Of %d goal(s), %d changed since a review last went through them, or were never gone through, and are listed first; the rest are unchanged since the review named and are not to be gone through again.", occasion, goals, len(review.GoneThrough)),
		"For each goal to go through: say in a sentence how far it is from met, counting work that is switched off, running in a dry run, or landed only on a branch other than the target as not met, and for such work admit making the switch decision ready where that is not done. Name the admitted work that would move it most and whether it can start now. Where it does not stand at the front of the order and no item the operator raised is in the way, move it there, by priority or by placing it first; that is your decision, reported afterwards. Where no admitted work serves the goal, or none can start, admit what can, from the architect's account and your own reading. Where what blocks it is something only a person can do, name that step under a reason on the operator's closed list.",
		"Leave the items the operator raised on purpose where he put them, and list them apart from what you reordered. Say in your account which goals you went through without an entry from the architect.",
		"",
		strings.TrimSpace(review.Report),
	}
	lines = withIdleReason(lines, review)
	if architect = strings.TrimSpace(architect); architect != "" {
		lines = append(lines, "", architect)
	}
	return strings.Join(lines, "\n")
}
