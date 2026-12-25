package chat

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/console"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// /reports shows a standing report once, with how often later runs repeated
// it and which run did so last.
func TestReportsListingShowsAStandingReportOnceWithItsRepeats(t *testing.T) {
	t.Parallel()
	standing := report.Report{
		SchemaVersion: report.SchemaVersion, ID: "report-0123456789abcdef0123456789abcdef", Role: "developer",
		RunID: "run-1111", ProductID: "yoyodyne", RepositoryID: "yoyodyne", Severity: report.SeverityWarning,
		Message: "a test server was left running", RecordedAt: fixedClock{}.Now(),
	}
	repeated := report.RepeatsOf([]report.Repeat{
		{ReportID: standing.ID, RunID: "run-2222", WorkItemID: "yoyodyne-one", RecordedAt: fixedClock{}.Now().Add(time.Hour)},
		{ReportID: standing.ID, RunID: "run-3333", WorkItemID: "yoyodyne-two", RecordedAt: fixedClock{}.Now().Add(2 * time.Hour)},
	})
	rendered := renderCollectedReports(console.NewTheme(func(string) string { return "" }, nil), []report.Report{standing}, map[string]report.Handling{}, repeated, nil, nil, fixedClock{}.Now())
	if strings.Count(rendered, standing.ID) != 1 || !strings.Contains(rendered, "repeated 2 times, the latest by run run-3333 on yoyodyne-two at ") {
		t.Fatalf("renderCollectedReports() = %q", rendered)
	}
}

// /reports shows a report that adds to one already handled with that
// handling beside it.
func TestReportsListingShowsTheEarlierHandlingBesideAReportThatAddsToIt(t *testing.T) {
	t.Parallel()
	const handledID = "report-0123456789abcdef0123456789abcdef"
	adds := report.Report{
		SchemaVersion: report.SchemaVersion, ID: "report-fedcba9876543210fedcba9876543210", Role: "developer",
		RunID: "run-2222", ProductID: "yoyodyne", RepositoryID: "yoyodyne", Severity: report.SeverityWarning,
		Message: "the tracker stalled, and the pull after it timed out", RecordedAt: fixedClock{}.Now(), Earlier: handledID,
	}
	handled := map[string]report.Handling{handledID: {
		ReportID: handledID, Role: "product-manager", Reason: "admitted as work", RecordedAt: fixedClock{}.Now(),
		Requests: []report.Request{{Request: "stop the stall", Admitted: "yoyodyne-stall"}},
	}}
	rendered := renderCollectedReports(console.NewTheme(func(string) string { return "" }, nil), []report.Report{adds}, handled, nil, nil, nil, fixedClock{}.Now())
	if !strings.Contains(rendered, "adds to "+handledID+", already answered by yoyodyne-stall") {
		t.Fatalf("renderCollectedReports() = %q", rendered)
	}
}
