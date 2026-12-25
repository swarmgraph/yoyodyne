package contextbundle

// What a pass an event of a named epic started begins from:
// docs/designs/epic-mode-design.md, section 9, "What a woken role is sent".

import (
	"strings"
	"testing"
)

// It keeps the product intent whole and leaves out the rest of the queue and the
// list of shipped documentation, saying how to read either by name; the
// recurring turn's briefing is unchanged.
func TestAnEventPassBriefingKeepsTheIntentAndLeavesOutTheQueueAndShippedDocumentation(t *testing.T) {
	t.Parallel()
	text := sizedBriefing() + "\n## Triage docket\n\n- a stopped run\n"
	fit := EventPassContext(text)
	for _, want := range []string{"# Product context", "## Recorded product intent", "## Standing goals", "brief line of text", PassHeading, "docs/designs/one.md", EventPassHeading, `{"action":"survey"}`, `{"action":"read","id":"beads-id"}`, `{"action":"read","amendment":"amendment-id"}`, "repository read"} {
		if !strings.Contains(fit.Text, want) {
			t.Errorf("the event pass's briefing lacks %q", want)
		}
	}
	for _, left := range []string{"## Beads work items", "- current work", "## Triage docket", "a stopped run", "## What the product ships today", "Label for what ships", "### Command help", "HELP", "README.md", "docs/guide.md", "readme line of text", "The shipped documentation is 100 bytes"} {
		if strings.Contains(fit.Text, left) {
			t.Errorf("the event pass's briefing still carries %q", left)
		}
	}
	for _, section := range fit.Sections {
		if section.Kind == "Shipped documentation" || section.Kind == "Command help" {
			t.Errorf("the left-out list names %+v, which the pass is not given a list of", section)
		}
	}
	// The opening that does not move is the recurring turn's, so the provider's
	// cache of it serves both.
	if event, _ := SplitUnchanging(fit.Text); event != func() string { opening, _ := SplitUnchanging(PassContext(text).Text); return opening }() {
		t.Fatal("the event pass's unchanging opening differs from the recurring turn's")
	}
	if recurring := PassContext(text).Text; !strings.Contains(recurring, "- current work") || !strings.Contains(recurring, "## What the product ships today") || strings.Contains(recurring, EventPassHeading) {
		t.Fatal("a recurring turn's briefing changed")
	}
}
