package intake

// Reading a source that can return only its newest messages
// (docs/designs/scheduled-message-intake.md, section 1, "A source that returns
// only its newest messages").
//
// Such a source takes a count and no time window, so the harness keeps the
// window itself. The window is the same as for any query: from the time the
// query has read up to, until ten minutes before now. One call asks for the
// count the query will ask for next, and every message in the answer is
// judged by its sent_at, whatever order the source returned them in: one sent
// at or after the time read up to and before the window's end is written
// down; one sent earlier was already read, and one sent later is read by a
// later run once it has settled. Then the time read up to moves to the
// window's end.
//
// Where the answer holds as many messages as were asked for, or the source
// says it holds more, and its oldest message is newer than the time read up
// to, messages sent in between may never have been seen. That stretch is
// recorded on the query as possibly missed, counted on `yoyo status`, and
// reported once to the development manager; the query still moves on, so one
// busy hour does not stop it.
//
// An answer over the call path's 32 KiB halves the count and asks again,
// within the run's calls; one that fits doubles it again, up to the query's
// count, and the count to ask next is written down after every call. Where a
// count of one is still too large, the window is skipped and reported. Here,
// and only here, the source saying it holds more does not count an answer as
// cut, because it means older messages exist.

import (
	"context"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/mcpcall"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// readNewest is one run of a query whose source returns only its newest
// messages.
func (q *queryRun) readNewest(ctx context.Context, caller mcpcall.Caller, now time.Time) {
	readUpTo := q.standing.ReadUpTo
	edge := now.Add(-Settle).Truncate(time.Second)
	if !edge.After(readUpTo) {
		q.result.Outcome, q.result.Reason = RunNothingDue, "no time old enough to read has passed since the last run"
		return
	}
	window := Window{From: readUpTo, Until: edge}
	most := q.query.AskCount()
	count := q.standing.NextCount
	if count <= 0 || count > most {
		count = most
	}
	for q.result.Calls < MaxCallsPerRun {
		answer, ok := q.callFilled(ctx, caller, map[string]any{q.query.CountArgument: count})
		if !ok {
			return
		}
		if answer.Cut {
			if count <= 1 {
				q.skipNewest(window)
				q.result.Outcome = RunRead
				return
			}
			asked := count
			count = max(asked/2, 1)
			if err := q.runner.Records.append(Line{Kind: KindNarrowed, Query: q.name, Run: q.id, From: window.From, Until: window.Until, Count: asked, NextCount: count}); err != nil {
				q.fail(FailureCall, "the smaller count could not be recorded: "+err.Error())
				return
			}
			continue
		}
		messages, more, problem := readAnswer(answer.Result, q.query)
		if problem != "" {
			q.fail(FailureShape, problem)
			return
		}
		var oldest time.Time
		for _, message := range messages {
			if oldest.IsZero() || message.SentAt.Before(oldest) {
				oldest = message.SentAt
			}
		}
		// Every kept message is written down before the time read up to moves,
		// so a run stopped in between asks again and finds what it wrote.
		for _, message := range messages {
			if message.SentAt.Before(window.From) || !message.SentAt.Before(window.Until) {
				continue
			}
			if err := q.write(message); err != nil {
				q.fail(FailureCall, "a message could not be recorded: "+err.Error())
				return
			}
		}
		line := Line{Kind: KindWindow, Query: q.name, Run: q.id, From: window.From, Until: window.Until, Count: count, NextCount: min(2*count, most)}
		if (len(messages) >= count || more) && len(messages) > 0 && oldest.After(window.From) {
			missed := Window{From: window.From, Until: oldest}
			if missed.Until.After(window.Until) {
				missed.Until = window.Until
			}
			line.Missed = &missed
		}
		if err := q.runner.Records.append(line); err != nil {
			q.fail(FailureCall, "the window read could not be recorded: "+err.Error())
			return
		}
		if line.Missed != nil {
			q.result.Missed = append(q.result.Missed, *line.Missed)
			q.file(report.Entry{Severity: report.SeverityWarning, For: domain.RoleDevelopmentManager, Message: missedMessage(q.name, *line.Missed, len(messages))},
				"intake-missed:"+q.name+"@"+line.Missed.From.Format(time.RFC3339))
		}
		q.result.Outcome = RunRead
		return
	}
	// Every call this run may make was spent halving the count; the next run
	// carries on from the count the last one left.
	q.result.Outcome = RunRead
}

// missedMessage is the warning for a stretch whose messages may have been
// missed, in the design's words, with the times in the machine's local zone.
// returned is how many messages the answer held, which is the count asked for
// unless the source said it held more.
func missedMessage(query string, missed Window, returned int) string {
	return fmt.Sprintf("The intake query %s may have missed messages sent between %s and %s. "+
		"Its source can return only its newest messages, and all %d it returned were sent after %s, so anything sent in that time was not read. "+
		"If this keeps happening, the query's count is too small for how busy the source is, or the query should run more often; "+
		"both are set in the intake section of the configuration, which only the operator changes.",
		query, localTime(missed.From), localTime(missed.Until), returned, localTime(missed.Until))
}

// skipNewest records a window whose newest message alone was too large to
// read in one call, moves past it, and files one warning for the development
// manager, as for a minute too large.
func (q *queryRun) skipNewest(window Window) {
	if err := q.runner.Records.append(Line{Kind: KindWindow, Query: q.name, Run: q.id, From: window.From, Until: window.Until,
		Count: 1, NextCount: 1, Skipped: true, Reason: "the newest message alone was too large to read in one call"}); err != nil {
		q.fail(FailureCall, "the skipped window could not be recorded: "+err.Error())
		return
	}
	q.result.Skipped = append(q.result.Skipped, window)
	message := fmt.Sprintf("Intake query %s skipped the messages sent from %s to %s: its source can return only its newest messages, and even the newest one alone "+
		"was more than the 32 KiB one call may return. The messages sent in that time are not read; the query has moved on past it and goes on reading. "+
		"`yoyo status` counts the windows skipped. If this keeps happening, the query's arguments may need to ask for less, which is the operator's to change in the intake section.",
		q.name, localTime(window.From), localTime(window.Until))
	q.file(report.Entry{Severity: report.SeverityWarning, For: domain.RoleDevelopmentManager, Message: message}, "intake-skipped:"+q.name+"@"+window.From.Format(time.RFC3339))
}
