package runstate

import (
	"os"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/report"
)

// Two runs file the same fact, differing only in a run identifier, a commit
// and a number. The pile keeps one standing report, written once and never
// edited, and one repeat record naming it.
func TestAReportThatRepeatsAStandingOneIsKeptAsARepeatOfIt(t *testing.T) {
	t.Parallel()

	store := newTestReportStore(t, t.TempDir())
	standing := testReport("report-0123456789abcdef0123456789abcdef", report.SeverityWarning, "run run-1111aaaa left a server on port 8080 at 6ab5a03f")
	filed, err := store.File(standing, "", nil)
	if err != nil || filed.Repeat != nil {
		t.Fatalf("File(first) = %#v, %v", filed, err)
	}
	before, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}

	again := testReport("report-fedcba9876543210fedcba9876543210", report.SeverityNote, "run run-2222bbbb left a server on port 9090 at b8f3ef41")
	again.RunID = "run-fedcba9876543210fedcba9876543210"
	filed, err = store.File(again, "", nil)
	if err != nil || filed.Repeat == nil || filed.Repeat.ReportID != standing.ID || filed.Count != 1 || filed.Repeat.Message != again.Message || filed.Repeat.RunID != again.RunID {
		t.Fatalf("File(repeat) = %#v, %v", filed, err)
	}
	named := testReport("report-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", report.SeverityWarning, "the same server, worded otherwise")
	filed, err = store.File(named, standing.ID, []string{standing.ID})
	if err != nil || filed.Repeat == nil || !filed.Repeat.Named || filed.Count != 2 {
		t.Fatalf("File(named) = %#v, %v", filed, err)
	}

	after, err := os.ReadFile(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatal("the standing report's log changed when it was repeated")
	}
	reports, err := store.List()
	if err != nil || len(reports) != 1 {
		t.Fatalf("List() = %d reports, %v", len(reports), err)
	}
	repeats, err := store.Repeats()
	if err != nil || len(repeats) != 2 {
		t.Fatalf("Repeats() = %#v, %v", repeats, err)
	}

	// A name that was not on the run's list files a new report and says why.
	unlisted := testReport("report-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", report.SeverityNote, "worded otherwise again")
	filed, err = store.File(unlisted, standing.ID, nil)
	if err != nil || filed.Repeat != nil || !strings.Contains(filed.NotUsed, "not on the list") {
		t.Fatalf("File(unlisted) = %#v, %v", filed, err)
	}
}

// A handling of the standing report covers its repeats. A matching report
// filed after it on an unrelated work item is a new report, because the
// unhandled check is made again under the lock the repeat would be written
// under.
func TestAReportFiledAfterTheStandingOneWasHandledIsANewReportOnAnotherItem(t *testing.T) {
	t.Parallel()

	store := newTestReportStore(t, t.TempDir())
	standing := testReport("report-0123456789abcdef0123456789abcdef", report.SeverityWarning, "the sandbox refused the temporary folder")
	if _, err := store.File(standing, "", nil); err != nil {
		t.Fatal(err)
	}
	if err := store.Handle(testHandling(standing.ID, "admitted as work")); err != nil {
		t.Fatal(err)
	}
	again := testReport("report-fedcba9876543210fedcba9876543210", report.SeverityWarning, "the sandbox refused the temporary folder")
	again.WorkItemID = "yoyodyne-elsewhere"
	filed, err := store.File(again, standing.ID, []string{standing.ID})
	if err != nil || filed.Repeat != nil || !strings.Contains(filed.NotUsed, "handled since") {
		t.Fatalf("File(after handling) = %#v, %v", filed, err)
	}
	if reports, err := store.List(); err != nil || len(reports) != 2 {
		t.Fatalf("List() = %d, %v", len(reports), err)
	}
}

// A report handled by admitting work, then three filings on the same item: the
// same fact again, the same fact with more, and something else. The first is
// kept as a repeat of the handled report, saying which item answers it, and is
// not in the pile; the second is a new report naming the handled one; the third
// is a new report naming nothing.
func TestAReportRepeatingOneAlreadyHandledIsMatchedToItsHandling(t *testing.T) {
	t.Parallel()

	store := newTestReportStore(t, t.TempDir())
	handled := testReport("report-0123456789abcdef0123456789abcdef", report.SeverityWarning, "the tracker stalled for 41 seconds")
	if _, err := store.File(handled, "", nil); err != nil {
		t.Fatal(err)
	}
	handling := testHandling(handled.ID, "admitted as work")
	handling.Requests = []report.Request{{Request: "stop the stall", Admitted: "yoyodyne-stall"}}
	if err := store.Handle(handling); err != nil {
		t.Fatal(err)
	}

	repeat := testReport("report-fedcba9876543210fedcba9876543210", report.SeverityWarning, "the tracker stalled for 93 seconds")
	filed, err := store.File(repeat, "", nil)
	if err != nil || filed.Repeat == nil || filed.Repeat.ReportID != handled.ID || !filed.Repeat.Answered || !strings.Contains(filed.Answer, "answered by yoyodyne-stall") {
		t.Fatalf("File(repeat of handled) = %#v, %v", filed, err)
	}
	if says := filed.Counted().Says(); !strings.Contains(says, "which was already handled") || !strings.Contains(says, "answered by yoyodyne-stall") {
		t.Fatalf("closing line = %q", says)
	}

	adds := testReport("report-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", report.SeverityWarning, "the tracker stalled for 93 seconds, and the pull after it timed out")
	filed, err = store.File(adds, "", nil)
	if err != nil || filed.Repeat != nil || filed.Report.Earlier != handled.ID {
		t.Fatalf("File(adds to handled) = %#v, %v", filed, err)
	}

	unrelated := testReport("report-bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", report.SeverityWarning, "a test server was left running")
	filed, err = store.File(unrelated, "", nil)
	if err != nil || filed.Repeat != nil || filed.Report.Earlier != "" {
		t.Fatalf("File(unrelated) = %#v, %v", filed, err)
	}

	reports, err := store.List()
	if err != nil || len(reports) != 3 || reports[1].Earlier != handled.ID || reports[2].Earlier != "" {
		t.Fatalf("List() = %#v, %v", reports, err)
	}
	handlings, err := store.Handlings()
	if err != nil {
		t.Fatal(err)
	}
	// The repeat is not offered to anybody as a new report.
	for _, open := range report.Unhandled(reports, handlings) {
		if open.ID == repeat.ID || open.ID == handled.ID {
			t.Fatalf("%s is offered as unhandled", open.ID)
		}
	}
}

// A repeat record a restart cut short is dropped when read, and the ones
// around it still count.
func TestARepeatCutShortIsDroppedWhenRead(t *testing.T) {
	t.Parallel()

	store := newTestReportStore(t, t.TempDir())
	standing := testReport("report-0123456789abcdef0123456789abcdef", report.SeverityWarning, "a test server was left running")
	if _, err := store.File(standing, "", nil); err != nil {
		t.Fatal(err)
	}
	again := testReport("report-fedcba9876543210fedcba9876543210", report.SeverityWarning, "a test server was left running")
	if _, err := store.File(again, "", nil); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(store.RepeatPath(), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(`{"schema_version":1,"report_id":"report-0123`); err != nil {
		t.Fatal(err)
	}
	file.Close()
	repeats, err := store.Repeats()
	if err != nil || len(repeats) != 1 {
		t.Fatalf("Repeats() = %#v, %v", repeats, err)
	}
}
