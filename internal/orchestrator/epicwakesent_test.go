package orchestrator

// What a pass an event of a named epic started is sent, and what its epic's
// cost record keeps of it: docs/designs/epic-mode-design.md, section 9, "What a
// woken role is sent".

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// sentRole keeps every message and the options it came with, and says what each
// turn's session started from.
type sentRole struct {
	messages []string
	options  []RecurringTurnOptions
}

func (r *sentRole) Wake(_ context.Context, role domain.AgentRole, _, _, _, message string, options RecurringTurnOptions) (Turn, error) {
	r.messages = append(r.messages, message)
	r.options = append(r.options, options)
	return Turn{ConversationID: "chat-" + string(role), CostUSD: 0.5, StartBytes: 1234, Result: complete("looked")}, nil
}

// briefedSource is the harness's events with what a pass is told of each epic
// and report, and what it was sent written as the harness writes it.
type briefedSource struct {
	*wakeSource
	epics   map[string]EpicBrief
	reports map[string]report.Report
}

func (b *briefedSource) Owed(ctx context.Context) (EpicWakeDue, error) {
	due, err := b.wakeSource.Owed(ctx)
	if due.On {
		due.Epics, due.Reports = b.epics, b.reports
	}
	return due, err
}

func (b *briefedSource) Ended(pass string, fired Fired) error {
	return b.store.EndedWith(pass, epicwake.Ended{CostUSD: fired.CostUSD, Known: EpicWakeKnown(fired), Turns: fired.Turns, SentBytes: fired.SentBytes})
}

const pileSection = "## Work waiting in your conversation\n\n- the whole queue (yoyodyne-queue) [P1]\n"

type queueWork struct{}

func (queueWork) Read(context.Context, domain.AgentRole, StandingRulings, CarriedWaits) (ConversationWorkReading, error) {
	return ConversationWorkReading{Section: pileSection}, nil
}

// An event's pass is given the events, the epic's description, the members the
// events concern and the reports that are the events, each in a session of its
// own, and none of what a recurring pass adds about the queue: not the work
// waiting in the conversation, the task's sweep of it, the failures of earlier
// passes or the pull requests waiting on a person. It takes one turn and no
// more, and what it was sent and cost is in its epic's cost record. With epic
// mode off, a pass by the clock is given those again and is no event's pass.
func TestAnEventPassIsSentOnlyWhatTheDesignLists(t *testing.T) {
	t.Parallel()
	b := newWakeBench(t)
	role := &sentRole{}
	b.trigger.Roles = role
	for name, task := range b.trigger.Tasks {
		task.Prompt = "SWEEP THE WHOLE QUEUE"
		b.trigger.Tasks[name] = task
	}
	b.trigger.ConversationWork = queueWork{}
	b.trigger.PassFailures = func(domain.AgentRole, string) string { return "EARLIER PASSES FAILED" }
	b.trigger.WaitingPullRequests = func() string { return "PULL REQUESTS WAIT ON A PERSON" }
	source := &briefedSource{wakeSource: b.source,
		epics: map[string]EpicBrief{namedEpic: {Title: "The epic", Description: "Deliver the whole feature the operator asked for.",
			Items: map[string]string{"yoyodyne-member": "The member that stopped", "yoyodyne-other": "A member no event concerns"}}},
		reports: map[string]report.Report{"report-member": {ID: "report-member", Role: domain.RoleDeveloper, For: domain.RoleProductManager,
			Severity: report.SeverityWarning, WorkItemID: "yoyodyne-member", Message: "The member's tests depend on a clock. " + strings.Repeat("detail ", 80) + "THE END OF THE REPORT"}},
	}
	b.trigger.EpicWakes = source

	b.owe(
		epicwake.Event{Key: "step:stopped", Role: domain.RoleProductManager, Namings: []epicprogress.Naming{epicNaming},
			Items: []string{"yoyodyne-member"}, Says: "epic " + namedEpic + ": a stopped member"},
		epicwake.Event{Key: "report:report-member", Role: domain.RoleProductManager, Namings: []epicprogress.Naming{epicNaming},
			Items: []string{"yoyodyne-member"}, Report: "report-member", Says: "epic " + namedEpic + ": report report-member"},
	)
	b.pull(recurringNow)
	if woken := b.pull(recurringNow.Add(epicwake.Gather)); !slices.Equal(woken, []domain.AgentRole{domain.RoleProductManager}) {
		t.Fatalf("woke %v, want the Lead Product Manager once", woken)
	}
	if len(role.messages) != 1 || !role.options[0].EpicEvents {
		t.Fatalf("the pass took %d turns with options %+v, want one turn of an event's pass", len(role.messages), role.options)
	}
	sent := role.messages[0]
	for _, want := range []string{
		"a stopped member", "report report-member", "not by the clock",
		"# Epic " + namedEpic + ": The epic", "Deliver the whole feature the operator asked for.",
		"- yoyodyne-member: The member that stopped",
		"# The reports that are these events", "The member's tests depend on a clock.", "THE END OF THE REPORT",
		"not given the rest of the queue",
	} {
		if !strings.Contains(sent, want) {
			t.Errorf("the event's pass was not sent %q:\n%s", want, sent)
		}
	}
	for _, left := range []string{"SWEEP THE WHOLE QUEUE", "yoyodyne-queue", "EARLIER PASSES FAILED", "PULL REQUESTS WAIT ON A PERSON", "A member no event concerns"} {
		if strings.Contains(sent, left) {
			t.Errorf("the event's pass was sent %q", left)
		}
	}

	record, err := epicwake.Read(b.root, "yoyodyne")
	if err != nil || len(record.Passes) != 1 {
		t.Fatalf("passes = %+v, %v", record.Passes, err)
	}
	pass := record.Passes[0]
	if !slices.Equal(pass.Events, []string{"step:stopped", "report:report-member"}) || pass.Ended == nil ||
		pass.Ended.Turns != 1 || pass.Ended.SentBytes != 1234 || pass.Ended.CostUSD != 0.5 || !pass.Ended.Known {
		t.Fatalf("the epic's cost record keeps %+v (ended %+v), want both events, one turn of 1234 bytes at $0.50", pass, pass.Ended)
	}

	// Settled, nothing more is sent, however long the day.
	b.owe()
	if woken := b.day(recurringNow.Add(time.Hour), 6*time.Hour); len(woken) != 0 || len(role.messages) != 1 {
		t.Fatalf("with nothing owed the day woke %v and sent %d turns", woken, len(role.messages))
	}

	b.off()
	b.source.off = true
	b.pull(recurringNow.Add(8 * time.Hour))
	var clock []string
	for at, options := range role.options {
		if !options.EpicEvents {
			clock = append(clock, role.messages[at])
		}
	}
	if !slices.ContainsFunc(clock, func(message string) bool {
		return strings.Contains(message, "SWEEP THE WHOLE QUEUE") && strings.Contains(message, "yoyodyne-queue") && strings.Contains(message, "EARLIER PASSES FAILED")
	}) {
		t.Fatalf("with epic mode off the passes by the clock were not given the queue again: %q", clock)
	}
}
