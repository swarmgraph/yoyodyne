package chat

// What a pass an event of a named epic started is sent:
// docs/designs/epic-mode-second-part.md, "What a woken role is sent: piece 14".

import (
	"context"
	"strings"
	"testing"
	"time"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/contextbundle"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A pass an event started begins a provider session of its own from the role's
// instructions, its memories, the previous recurring turn's account, the
// product intent whole and its own message. The queue, the docket, the list of
// shipped documentation and the pile of reports, which a recurring turn is
// given, are left out, and it is told how to read each of them by name. The
// recurring turn after it is given them again.
func TestAnEventPassStartsItsOwnSessionWithOnlyWhatTheDesignLists(t *testing.T) {
	t.Parallel()
	provider := &sizedConversationBackend{speakingBackend: &speakingBackend{results: []backendapi.RunResult{
		{SessionID: "pass-1", FinalText: "The recurring pass: I will look at the stopped member next.\n" +
			memoryBlock(`{"memories":[{"action":"remember","memory":"member-first","summary":"What member-first holds","text":"The stopped member goes first."}]}`)},
		{SessionID: "pass-2", FinalText: "The event's pass."},
		{SessionID: "pass-3", FinalText: "The next recurring pass."},
	}}}
	options := testOptions(t, provider)
	options.Briefing.Text = assembledBriefing(t, 20<<10, 10<<10, 5<<10)
	pile := &fakeReports{appended: []report.Report{{ID: "report-pile", Role: domain.RoleDeveloper, Severity: report.SeverityWarning,
		Message: "a report in the pile about something else", RecordedAt: time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC)}}}
	options.Reports = pile
	options.Tracker = &fakeTracker{}
	memories, err := runstate.NewMemoryStore(t.TempDir(), options.ProductID)
	if err != nil {
		t.Fatal(err)
	}
	options.Memories = memories
	session := openTestSession(t, options)
	ctx := context.Background()
	pass := func(event bool, name, message string) backendapi.RunRequest {
		t.Helper()
		if event {
			session.ForEventPass(name)
		} else {
			session.ForPass(name)
		}
		if _, err := session.Send(ctx, message); err != nil {
			t.Fatal(err)
		}
		if err := session.EndPass(); err != nil {
			t.Fatal(err)
		}
		return provider.requests[len(provider.requests)-1]
	}
	recurring := pass(false, "lead-pass#1", "The recurring pass's message.")
	for _, want := range []string{"yoyodyne-ifd.7", "a report in the pile about something else", "README.md"} {
		if !strings.Contains(recurring.Prompt, want) {
			t.Fatalf("the recurring pass was not given %q, which the event's pass is compared against", want)
		}
	}

	sent := pass(true, "lead-pass#2", "The event's message: epic yoyodyne-ep, a stopped member.")
	if sent.SessionID != "" {
		t.Fatalf("the event's pass resumed session %q", sent.SessionID)
	}
	for _, want := range []string{"The product turns intent into software.", standingGoalsLine} {
		if !strings.Contains(sent.SystemPrompt, want) {
			t.Errorf("the product intent %q was not given", want)
		}
	}
	for _, want := range []string{
		"The event's message: epic yoyodyne-ep, a stopped member.",
		"What your previous recurring turn said", "I will look at the stopped member next.",
		"- member-first: What member-first holds [",
		contextbundle.EventPassHeading, `{"action":"survey"}`, "repository read",
		"An event of an epic the operator named started this pass",
	} {
		if !strings.Contains(sent.Prompt, want) {
			t.Errorf("the event's pass was not given %q", want)
		}
	}
	for _, left := range []string{"yoyodyne-ifd.7", "## Beads work items", "## What the product ships today", "README.md", "docs/guide.md", "### Command help", "a report in the pile about something else", reportSectionHeading} {
		if strings.Contains(sent.SystemPrompt+sent.Prompt, left) {
			t.Errorf("the event's pass was given %q", left)
		}
	}

	again := pass(false, "lead-pass#3", "The next recurring pass's message.")
	for _, want := range []string{"yoyodyne-ifd.7", "a report in the pile about something else", "README.md"} {
		if !strings.Contains(again.Prompt, want) {
			t.Errorf("the recurring pass after the event's was not given %q", want)
		}
	}
	if strings.Contains(again.Prompt, contextbundle.EventPassHeading) {
		t.Error("the recurring pass after the event's was told it is an event's pass")
	}
}
