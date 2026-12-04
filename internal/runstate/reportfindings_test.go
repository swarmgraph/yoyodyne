package runstate

import (
	"fmt"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

func limitsFiling(n int, finding string) report.Report {
	at := time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC).Add(time.Duration(n) * time.Hour)
	return report.Report{
		SchemaVersion: report.SchemaVersion, ID: fmt.Sprintf("report-%032x", n), Role: report.HarnessReporter,
		RunID: report.TrackerLimitsRun + at.Format("20060102T150405"), ProductID: "yoyodyne", RepositoryID: "yoyodyne",
		Severity: report.SeverityWarning, For: domain.RoleDevelopmentManager, Finding: finding,
		Message:    fmt.Sprintf("Maintenance found the tracker past its limits: %d of the 200 listings took longer than their bound.", n),
		RecordedAt: at,
	}
}

// The development manager handles the one entry the hourly warnings read as,
// and every filing in it is handled; a filing of another finding is not, and a
// filing after the handling starts a new entry.
func TestHandlingTheHarnessFilingsEntryHandlesEveryFilingInIt(t *testing.T) {
	t.Parallel()
	store := newTestReportStore(t, t.TempDir())
	listings := report.TrackerLimitsFinding([]string{"listings"})
	for _, filed := range []report.Report{limitsFiling(1, listings), limitsFiling(2, listings), limitsFiling(3, report.TrackerLimitsFinding([]string{"store"})), limitsFiling(4, listings)} {
		if err := store.Append(filed); err != nil {
			t.Fatal(err)
		}
	}
	reports, err := store.List()
	if err != nil {
		t.Fatal(err)
	}
	open := report.Unhandled(reports, nil)
	if len(open) != 2 || open[1].ID != limitsFiling(4, "").ID || open[1].Filings == nil || open[1].Filings.Count != 3 {
		t.Fatalf("Unhandled() = %#v, want the store warning and one entry for three listings warnings", open)
	}

	handling := testHandling(open[1].ID, "the slow listings are admitted as yoyodyne-abc")
	handling.Role, handling.Agent = domain.RoleDevelopmentManager, "development-manager"
	if err := store.Handle(handling); err != nil {
		t.Fatalf("Handle() = %v", err)
	}
	handlings, err := store.Handlings()
	if err != nil {
		t.Fatal(err)
	}
	if len(handlings) != 3 || handlings[0].ReportID != handling.ReportID || handlings[0].Covers != "" {
		t.Fatalf("Handlings() = %#v, want the handling asked for and one for each other filing", handlings)
	}
	for _, covered := range handlings[1:] {
		if covered.Covers != handling.ReportID || covered.Reason != handling.Reason {
			t.Fatalf("covered handling = %#v", covered)
		}
	}
	open = report.Unhandled(reports, handlings)
	if len(open) != 1 || open[0].ID != limitsFiling(3, "").ID {
		t.Fatalf("Unhandled() after handling = %#v, want only the store warning", open)
	}

	if err := store.Append(limitsFiling(5, listings)); err != nil {
		t.Fatal(err)
	}
	if reports, err = store.List(); err != nil {
		t.Fatal(err)
	}
	open = report.Unhandled(reports, handlings)
	if len(open) != 2 || open[1].ID != limitsFiling(5, "").ID || open[1].Filings != nil {
		t.Fatalf("Unhandled() after a later filing = %#v, want it standing alone", open)
	}

	// A report the harness does not fold is handled alone, as before.
	if err := store.Handle(testHandling(limitsFiling(3, "").ID, "the store is compacted")); err != nil {
		t.Fatal(err)
	}
	if handlings, err = store.Handlings(); err != nil || len(handlings) != 4 {
		t.Fatalf("Handlings() = %d, %v, want one more", len(handlings), err)
	}
}
