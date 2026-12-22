package readmodel

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// wakeRecords is epic mode on with a working epic and a delivered one.
func wakeRecords(t *testing.T) (epicscope.Record, epicprogress.View) {
	t.Helper()
	root := t.TempDir()
	operator := operatorOf(t, root)
	for _, naming := range []epicscope.Naming{
		{Epic: "yoyodyne-ep", Members: []string{"yoyodyne-ep.1"}, From: "terminal"},
		{Epic: "yoyodyne-done", Members: []string{"yoyodyne-done.1"}, From: "terminal"},
	} {
		if _, err := operator.Start(naming, moment); err != nil {
			t.Fatal(err)
		}
	}
	record, err := epicscope.Read(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	view, err := epicprogress.Read(root, "yoyodyne", record)
	if err != nil {
		t.Fatal(err)
	}
	return record, view
}

func wakeEpics(waits []EpicWait, working bool) *Epics {
	delivered := OpenEpic{WorkItemID: "yoyodyne-done", EpicStanding: EpicStanding{State: EpicIntegrated,
		Feedback: []EpicFeedback{{Comment: "comment-7", Member: "yoyodyne-done.1", PullRequest: 7, Says: "the label is wrong", WorkItemID: "yoyodyne-fb"}}}}
	epics := &Epics{Open: []OpenEpic{delivered}}
	if working {
		epics.Open = append(epics.Open, OpenEpic{WorkItemID: "yoyodyne-ep", EpicStanding: EpicStanding{State: EpicWorking, Waits: waits}})
	}
	return epics
}

// Feedback after delivery is the Lead Product Manager's event while some epic is
// open and not delivered, and nobody's while none is.
func TestFeedbackAfterDeliveryWakesTheLeadProductManagerOnlyWhileAnEpicIsOpen(t *testing.T) {
	t.Parallel()
	record, view := wakeRecords(t)
	events := EpicWakeEvents(wakeEpics(nil, true), record, view, nil, nil)
	if len(events) != 1 || events[0].Role != domain.RoleProductManager || events[0].Key != "feedback:yoyodyne-done@"+moment.UTC().Format("20060102T150405.000000000Z")+":comment-7" ||
		!strings.Contains(events[0].Says, "yoyodyne-fb") {
		t.Fatalf("events = %+v, want the feedback as the Lead Product Manager's", events)
	}
	if events := EpicWakeEvents(wakeEpics(nil, false), record, view, nil, nil); len(events) != 0 {
		t.Fatalf("with only the delivered epic open, events = %+v", events)
	}
}

// Which reports are events: one waiting on one of the three roles that names a
// member, one waiting on a program manager that names a member, for the Lead
// Product Manager, and a critical one waiting on the development manager or the
// architect. A critical one waiting on her or a program manager is delivered to
// her as a pass of its own, and any other waiting on a program manager stays on
// its list.
func TestWhichReportsAreEvents(t *testing.T) {
	t.Parallel()
	record, view := wakeRecords(t)
	at := moment
	filed := func(id string, role domain.AgentRole, severity report.Severity, item string) report.Report {
		at = at.Add(time.Minute)
		return report.Report{ID: id, Role: domain.RoleDeveloper, For: role, Severity: severity, WorkItemID: item, Message: id, RecordedAt: at}
	}
	reports := []report.Report{
		filed("dm-member", domain.RoleDevelopmentManager, report.SeverityNote, "yoyodyne-ep.1"),
		filed("arch-member", domain.RoleArchitect, report.SeverityWarning, "yoyodyne-ep.1"),
		filed("lead-member", domain.RoleProductManager, report.SeverityNote, "yoyodyne-ep.1"),
		filed("pm-member", domain.RoleProgramManager, report.SeverityNote, "yoyodyne-ep.1"),
		filed("dm-critical", domain.RoleDevelopmentManager, report.SeverityCritical, ""),
		filed("arch-critical", domain.RoleArchitect, report.SeverityCritical, "yoyodyne-outside"),
		filed("lead-critical", domain.RoleProductManager, report.SeverityCritical, ""),
		filed("pm-critical", domain.RoleProgramManager, report.SeverityCritical, ""),
		filed("pm-other", domain.RoleProgramManager, report.SeverityWarning, "yoyodyne-outside"),
		filed("dm-other", domain.RoleDevelopmentManager, report.SeverityWarning, ""),
		filed("handled", domain.RoleDevelopmentManager, report.SeverityCritical, ""),
	}
	handlings := []report.Handling{{ReportID: "handled", Reason: "dealt with", RecordedAt: at}}
	events := EpicWakeEvents(&Epics{}, record, view, reports, handlings)
	var got []string
	for _, event := range events {
		got = append(got, strings.TrimPrefix(event.Key, "report:")+" "+string(event.Role))
	}
	want := []string{
		"dm-member development-manager", "arch-member architect", "lead-member product-manager", "pm-member product-manager",
		"dm-critical development-manager", "arch-critical architect",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("events = %q, want %q", got, want)
	}
	if events[0].Namings[0].WorkItemID != "yoyodyne-ep" || len(events[4].Namings) != 0 {
		t.Fatalf("a report naming a member is for its epic and one naming none for none: %+v", events)
	}
}

// A question about an intake message waiting on the Lead Product Manager starts
// her pass while an epic is open, and names no epic, because intake's spend is
// its own (docs/designs/epic-mode-design.md, section 2, rule 10). The same
// words filed by a role, one already handled, and one with no epic open start
// nothing.
func TestAnIntakeQuestionWakesTheLeadProductManagerWhileAnEpicIsOpen(t *testing.T) {
	t.Parallel()
	record, view := wakeRecords(t)
	question := report.Report{ID: "intake-q", Role: report.HarnessReporter, RunID: report.IntakeQuestionRun + "41",
		For: domain.RoleProductManager, Severity: report.SeverityNote, Message: "does rule bugs apply to message 41?", RecordedAt: moment}
	byRole := question
	byRole.ID, byRole.Role = "by-role", domain.RoleDeveloper
	answered := question
	answered.ID, answered.RunID = "answered", report.IntakeQuestionRun+"42"
	handlings := []report.Handling{{ReportID: "answered", Reason: "answered: ignore", RecordedAt: moment}}
	events := EpicWakeEvents(&Epics{}, record, view, []report.Report{question, byRole, answered}, handlings)
	if len(events) != 1 || events[0].Key != "report:intake-q" || events[0].Role != domain.RoleProductManager ||
		events[0].Report != "intake-q" || len(events[0].Namings) != 0 || !strings.Contains(events[0].Says, "message 41") {
		t.Fatalf("events = %+v, want the one intake question as her event, for no epic", events)
	}

	root := t.TempDir()
	operator := operatorOf(t, root)
	if _, err := operator.Start(epicscope.Naming{Epic: "yoyodyne-ep", Members: []string{"yoyodyne-ep.1"}, From: "terminal"}, moment); err != nil {
		t.Fatal(err)
	}
	if _, err := operator.End("yoyodyne-ep", "", moment); err != nil {
		t.Fatal(err)
	}
	ended, err := epicscope.Read(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if events := EpicWakeEvents(&Epics{}, ended, epicprogress.View{Record: ended}, []report.Report{question}, nil); len(events) != 0 {
		t.Fatalf("with no epic open, events = %+v, want none", events)
	}
}

// An event no pass settled is said on status as a problem.
func TestAnEventNoPassSettledIsAProblemOnStatus(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	now := moment
	store, err := epicwake.Open(root, "yoyodyne", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	owed := []epicwake.Event{{Key: "step", Role: domain.RoleProductManager, Says: "epic yoyodyne-ep: a question about scope"}}
	for range 2 {
		due, err := store.Owed(owed)
		if err == nil && len(due[domain.RoleProductManager].Events) == 0 {
			now = now.Add(epicwake.Gather)
			due, err = store.Owed(owed)
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Woken(domain.RoleProductManager, "pass-"+now.String(), due[domain.RoleProductManager].Events); err != nil {
			t.Fatal(err)
		}
		now = now.Add(epicwake.Again)
	}
	if _, err := store.Owed(owed); err != nil {
		t.Fatal(err)
	}
	rendered := ReadStanding(context.Background(), sources).RenderEpics()
	if !strings.Contains(rendered, "nothing more starts for this, because 2 passes of the Lead Product Manager ended without settling it: epic yoyodyne-ep: a question about scope") {
		t.Fatalf("status does not name the event:\n%s", rendered)
	}
	// Her own work has no role below her to go back to, so no command is offered.
	if strings.Contains(rendered, "send-back") {
		t.Fatalf("status offers to send back work that never moved up:\n%s", rendered)
	}
}

// Work that moved up from the architect and was put on status names the one
// command that gives it back to her.
func TestStatusNamesTheCommandThatSendsRaisedWorkBack(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	now := moment
	store, err := epicwake.Open(root, "yoyodyne", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	owed := []epicwake.Event{{Key: "step", Role: domain.RoleArchitect, Items: []string{"yoyodyne-ep.1"}, Says: "epic yoyodyne-ep: write the part descriptions"}}
	for range 40 {
		due, err := store.Owed(owed)
		if err != nil {
			t.Fatal(err)
		}
		for role, owes := range due {
			if err := store.Woken(role, "pass-"+now.String(), owes.Events); err != nil {
				t.Fatal(err)
			}
		}
		now = now.Add(epicwake.Gather)
	}
	rendered := ReadStanding(context.Background(), sources).RenderEpics()
	if !strings.Contains(rendered, "It moved up from the architect; `yoyo epic send-back yoyodyne-ep.1 --reason <why>` gives it back to that role") {
		t.Fatalf("status does not name the command that sends it back:\n%s", rendered)
	}
}

// Each event names the members it concerns and, where it is a report, the
// report, so the pass it wakes is given those beside it (piece 14); a step or a
// report about the epic itself names no member.
func TestAnEventNamesTheMembersAndTheReportItConcerns(t *testing.T) {
	t.Parallel()
	record, view := wakeRecords(t)
	waits := []EpicWait{
		{WorkItemID: "yoyodyne-ep.1", Owner: MoverDevelopmentManager, Says: "a stopped member"},
		{WorkItemID: "yoyodyne-ep", Owner: MoverProductManager, Says: "a question about the epic"},
	}
	reports := []report.Report{
		{ID: "about-member", Role: domain.RoleDeveloper, For: domain.RoleArchitect, Severity: report.SeverityNote, WorkItemID: "yoyodyne-ep.1", Message: "m", RecordedAt: moment},
		{ID: "about-epic", Role: domain.RoleDeveloper, For: domain.RoleArchitect, Severity: report.SeverityNote, WorkItemID: "yoyodyne-ep", Message: "e", RecordedAt: moment.Add(time.Minute)},
	}
	events := EpicWakeEvents(wakeEpics(waits, true), record, view, reports, nil)
	got := map[string]epicwake.Event{}
	for _, event := range events {
		got[event.Says] = event
	}
	stopped := got["epic yoyodyne-ep: a stopped member"]
	question := got["epic yoyodyne-ep: a question about the epic"]
	if !slices.Equal(stopped.Items, []string{"yoyodyne-ep.1"}) || len(question.Items) != 0 || stopped.Report != "" {
		t.Fatalf("steps = %+v and %+v", stopped, question)
	}
	var member, epic epicwake.Event
	for _, event := range events {
		switch event.Report {
		case "about-member":
			member = event
		case "about-epic":
			epic = event
		}
	}
	if !slices.Equal(member.Items, []string{"yoyodyne-ep.1"}) || epic.Key != "report:about-epic" || len(epic.Items) != 0 {
		t.Fatalf("reports = %+v and %+v", member, epic)
	}
}

// A report's message that is too long for its event's line is cut there with a
// word saying so and naming the report that keeps the whole of it, as the
// question the harness files when a check of the whole epic could not tell is;
// one that fits is given whole.
func TestALongReportEventSaysItWasCutAndWhereTheWholeIs(t *testing.T) {
	t.Parallel()
	long := report.Report{ID: "report-long", Message: "The check of the whole epic yoyodyne-ep, review-1, could not tell: " + strings.Repeat("the browser test has no recorded run; ", 30) + "What would settle it is ..."}
	said := reportSays(long)
	if !strings.HasSuffix(said, "… [cut here; report report-long keeps the whole of it]") {
		t.Errorf("a cut report event says %q", said)
	}
	if strings.Contains(said, "What would settle it") {
		t.Errorf("the report event was expected to be cut, being %d bytes", len(said))
	}
	if got := reportSays(report.Report{ID: "report-short", Message: "a short\nmessage"}); got != "a short message" {
		t.Errorf("a short report event says %q, want it whole on one line", got)
	}
}
