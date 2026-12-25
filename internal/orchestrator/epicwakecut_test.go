package orchestrator

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// A pass woken to write the piece that corrects a check of the whole epic that
// could not tell is given the whole of the evidence the Lead Product Manager
// named, however long, and the event's own line, where it has to be cut, says
// that it was cut and where the whole is, rather than stopping partway through
// a sentence as if it had finished.
func TestALongCorrectionEventSaysWhereItWasCutAndThePassCarriesTheWholeEvidence(t *testing.T) {
	t.Parallel()
	named := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	epic := epicscope.Epic{WorkItemID: "yoyodyne-ep", NamedAt: named}
	ending := "What would settle it is the dashboard's browser test passing in a run the harness records."
	evidence := strings.Repeat("The check read the dashboard's pages and found no record of the browser test having run on the machine. ", 30) + ending
	check := epicprogress.Check{
		ID: "review-long", Commit: "commit1", Found: epicprogress.FoundCannotTell, At: named.Add(time.Hour),
		Findings: []epicprogress.Finding{{Asks: "the browser test passes", Answer: epicprogress.CannotBeTold, Says: "no run shows it"}},
		Owed:     &epicprogress.Correction{Missing: evidence, At: named.Add(2 * time.Hour)},
	}
	entry := epicprogress.Entry{Checks: []epicprogress.Check{check}}
	event := epicwake.Kept{Event: epicwake.Event{Key: "step:correct", Role: domain.RoleDevelopmentManager,
		Namings: []epicprogress.Naming{epicprogress.Of(epic)},
		Says:    "epic yoyodyne-ep: write the piece that corrects the check review-long of the whole epic, naming that check: " + evidence}}
	message := epicWakeMessage("manager-sweep", []epicwake.Kept{event}, EpicWakeDue{Epics: map[string]EpicBrief{
		"yoyodyne-ep": {Description: "Build the dashboard.", Checks: epicprogress.ChecksSaid(epic, entry)},
	}}, domain.RoleDevelopmentManager, amendmentBatch{})
	if !strings.Contains(message, "The correction it owes has to give this evidence, as the Lead Product Manager named it: "+evidence) {
		t.Errorf("the pass is not given the whole of the evidence the correction owes:\n%s", message)
	}
	var line string
	for _, candidate := range strings.Split(message, "\n") {
		if strings.HasPrefix(candidate, "- epic yoyodyne-ep: write the piece") {
			line = candidate
		}
	}
	if line == "" {
		t.Fatalf("the message does not list the event:\n%s", message)
	}
	if strings.Contains(line, ending) {
		t.Fatalf("the event's line was expected to be cut, being %d bytes:\n%s", len(line), line)
	}
	for _, want := range []string{"[cut here: this line gives ", " bytes; where it is about a check of the whole epic", "given whole under the epic below and with a read of yoyodyne-ep by name]"} {
		if !strings.Contains(line, want) {
			t.Errorf("the cut event's line does not say %q:\n%s", want, line)
		}
	}
}

// An event that fits is given whole and says nothing of a cut.
func TestAShortEventIsGivenWholeWithNoWordOfACut(t *testing.T) {
	t.Parallel()
	says := "epic yoyodyne-ep: write the piece that corrects the check review-short of the whole epic, naming that check: what would settle it is the browser test passing."
	event := epicwake.Kept{Event: epicwake.Event{Key: "step:x", Role: domain.RoleDevelopmentManager, Namings: []epicprogress.Naming{{WorkItemID: "yoyodyne-ep"}}, Says: says}}
	if got := eventSays(event, maxEpicEventSaysBytes); got != says {
		t.Fatalf("eventSays = %q, want it whole", got)
	}
}

// A cut report event names the report, which is given whole under the reports,
// and an event of no epic and no report says that the rest is not given.
func TestACutEventNamesWhereTheRestIsForReportsAndSaysSoOtherwise(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("word ", 100)
	reported := eventSays(epicwake.Kept{Event: epicwake.Event{Report: "report-1", Says: "report report-1 (warning): " + long}}, 100)
	if !strings.HasSuffix(reported, "; report report-1 is given whole under the reports below]") || len(reported) > 300 {
		t.Errorf("a cut report event says %q", reported)
	}
	alone := eventSays(epicwake.Kept{Event: epicwake.Event{Says: long}}, 100)
	if !strings.HasSuffix(alone, "of its 499 bytes; the rest is not given here]") {
		t.Errorf("a cut event of no epic says %q", alone)
	}
}

// A step that waits on the Lead Product Manager's answer to a report is handed
// that report whole under the reports, as a report that is an event is.
func TestAStepWaitingOnAReportsAnswerIsHandedTheReport(t *testing.T) {
	t.Parallel()
	const id = "report-0123456789abcdef0123456789abcdef"
	event := epicwake.Kept{Event: epicwake.Event{Key: "step:blocker", Role: domain.RoleProductManager, Report: id,
		Namings: []epicprogress.Naming{{WorkItemID: "yoyodyne-ep"}},
		Says:    "epic yoyodyne-ep: Other (yoyodyne-other) is open outside the epic and could block Two (yoyodyne-ep.2), so it waits on the Lead Product Manager's answer to report " + id}}
	message := epicWakeMessage("product-sweep", []epicwake.Kept{event}, EpicWakeDue{
		Epics:   map[string]EpicBrief{"yoyodyne-ep": {Description: "Build the dashboard."}},
		Reports: map[string]report.Report{id: {ID: id, Severity: report.SeverityWarning, Role: report.HarnessReporter, For: domain.RoleProductManager, WorkItemID: "yoyodyne-other", Message: "A question about scope: whether to add yoyodyne-other."}},
	}, domain.RoleProductManager, amendmentBatch{})
	if !strings.Contains(message, "## "+id+" (warning") || !strings.Contains(message, "A question about scope: whether to add yoyodyne-other.") {
		t.Errorf("the pass is not handed the report its step waits on:\n%s", message)
	}
}
