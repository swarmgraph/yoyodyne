package report

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

var findingClock = time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC)

// harnessFiling is one hourly warning from the limits step, as maintenance
// files it, the nth of a series.
func harnessFiling(n int, finding string, over, listings int) Report {
	return Report{
		SchemaVersion: SchemaVersion, ID: fmt.Sprintf("report-%032x", n), Role: HarnessReporter,
		RunID: TrackerLimitsRun + findingClock.Add(time.Duration(n)*time.Hour).Format("20060102T150405"), ProductID: "yoyodyne", RepositoryID: "yoyodyne",
		Severity: SeverityWarning, For: domain.RoleDevelopmentManager, Finding: finding,
		Message:    fmt.Sprintf("Maintenance found the tracker past its limits (the limits step): %d of the %d listings of open or ready work the harness made in the hour before took longer than their bound of 10 seconds; the slowest, listing caller %d, took 12s.", over, listings, n),
		RecordedAt: findingClock.Add(time.Duration(n) * time.Hour),
	}
}

func TestTheHarnessFilingsOfOneFindingAreOneEntryWithTheLatestFigures(t *testing.T) {
	t.Parallel()
	listings := TrackerLimitsFinding([]string{"listings"})
	filed := []Report{harnessFiling(1, listings, 3, 221), harnessFiling(2, listings, 2, 192), harnessFiling(3, listings, 1, 223)}

	open := Unhandled(filed, nil)
	if len(open) != 1 {
		t.Fatalf("Unhandled() = %d entries, want 1", len(open))
	}
	entry := open[0]
	if entry.ID != filed[2].ID || entry.Message != filed[2].Message || !entry.RecordedAt.Equal(filed[2].RecordedAt) {
		t.Fatalf("entry = %s at %s, want the latest filing %s", entry.ID, entry.RecordedAt, filed[2].ID)
	}
	if entry.Filings == nil || entry.Filings.Count != 3 || !entry.Filings.First.Equal(filed[0].RecordedAt) ||
		strings.Join(entry.Filings.IDs, ",") != filed[0].ID+","+filed[1].ID+","+filed[2].ID {
		t.Fatalf("entry.Filings = %#v", entry.Filings)
	}
	pacific, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := entry.Filings.Says(entry.RecordedAt, pacific), "filed 3 times, the first at 11:00 PST on Dec 3 and the latest at 13:00 PST on Dec 3"; !strings.HasPrefix(got, want) {
		t.Fatalf("Says() = %q, want it to open %q", got, want)
	}

	pile := Summarize(filed, nil, findingClock.Add(5*time.Hour))
	if pile.Collected != 3 || pile.Unhandled != 1 || !pile.Oldest.Equal(filed[0].RecordedAt) {
		t.Fatalf("Summarize() = %+v, want 3 collected, 1 unhandled, oldest the first filing", pile)
	}
	if len(pile.Addressees) != 1 || pile.Addressees[0].Unhandled != 1 {
		t.Fatalf("Summarize().Addressees = %+v, want the development manager waited on once", pile.Addressees)
	}

	// A filing once is left as it was filed.
	if alone := Unhandled(filed[:1], nil); len(alone) != 1 || alone[0].Filings != nil {
		t.Fatalf("Unhandled(one filing) = %#v", alone)
	}
}

func TestADifferentFindingOrRoleIsKeptApart(t *testing.T) {
	t.Parallel()
	listings := TrackerLimitsFinding([]string{"listings"})
	store := TrackerLimitsFinding([]string{"store"})
	other := harnessFiling(4, listings, 1, 200)
	other.For = domain.RoleArchitect
	louder := harnessFiling(5, listings, 1, 200)
	louder.Severity = SeverityCritical
	role := standingReport(fmt.Sprintf("report-%032x", 6), SeverityWarning, harnessFiling(6, "", 1, 200).Message, findingClock)
	filed := []Report{
		harnessFiling(1, listings, 3, 221), harnessFiling(2, store, 0, 0), harnessFiling(3, listings, 2, 192),
		other, louder, role,
		// A harness report with no finding named is never folded.
		{SchemaVersion: SchemaVersion, ID: fmt.Sprintf("report-%032x", 7), Role: HarnessReporter, RunID: "forge-trust", ProductID: "yoyodyne", RepositoryID: "yoyodyne", Severity: SeverityWarning, For: domain.RoleDevelopmentManager, Message: "same", RecordedAt: findingClock},
		{SchemaVersion: SchemaVersion, ID: fmt.Sprintf("report-%032x", 8), Role: HarnessReporter, RunID: "forge-trust", ProductID: "yoyodyne", RepositoryID: "yoyodyne", Severity: SeverityWarning, For: domain.RoleDevelopmentManager, Message: "same", RecordedAt: findingClock},
	}
	open := Unhandled(filed, nil)
	if len(open) != 7 {
		t.Fatalf("Unhandled() = %d entries, want the two listings filings as one and the other six apart", len(open))
	}
	for _, entry := range open {
		if entry.Filings != nil && entry.ID != filed[2].ID {
			t.Fatalf("%s was folded: %#v", entry.ID, entry.Filings)
		}
	}
	if got := Summarize(filed, nil, findingClock).Unhandled; got != 7 {
		t.Fatalf("Summarize().Unhandled = %d, want 7", got)
	}
}

// Filings recorded before reports named their finding are named from their
// words, so the ones already standing fold with the ones filed since.
func TestAWarningFiledBeforeFindingsWereNamedFoldsWithTheOnesAfter(t *testing.T) {
	t.Parallel()
	listings := TrackerLimitsFinding([]string{"listings"})
	before := harnessFiling(1, "", 3, 221)
	storeBefore := harnessFiling(2, "", 0, 0)
	storeBefore.Message = "Maintenance found the tracker past its limits (the limits step): the tracker's store is 9 GB on disk, past its bound of 4096 MB."
	open := Unhandled([]Report{before, storeBefore, harnessFiling(3, listings, 1, 200)}, nil)
	if len(open) != 2 || open[1].Filings == nil || open[1].Filings.Count != 2 {
		t.Fatalf("Unhandled() = %#v, want the older listings warning folded into the newer and the store warning apart", open)
	}
}

func TestHandlingTheEntryNamesEveryOtherFilingInIt(t *testing.T) {
	t.Parallel()
	listings := TrackerLimitsFinding([]string{"listings"})
	filed := []Report{harnessFiling(1, listings, 3, 221), harnessFiling(2, listings, 2, 192), harnessFiling(3, listings, 1, 223), harnessFiling(4, TrackerLimitsFinding([]string{"store"}), 0, 0)}
	others := FiledWith(filed[2].ID, filed, nil)
	if strings.Join(others, ",") != filed[0].ID+","+filed[1].ID {
		t.Fatalf("FiledWith() = %v", others)
	}
	handled := []Handling{{ReportID: filed[0].ID, RecordedAt: findingClock}}
	if others := FiledWith(filed[2].ID, filed, handled); len(others) != 1 || others[0] != filed[1].ID {
		t.Fatalf("FiledWith() after one was handled = %v", others)
	}
	if others := FiledWith(filed[3].ID, filed, nil); len(others) != 0 {
		t.Fatalf("FiledWith(store) = %v, want nothing", others)
	}
}

func TestOnlyTheHarnessNamesAFindingAndAFoldedEntryIsNeverFiled(t *testing.T) {
	t.Parallel()
	filing := harnessFiling(1, TrackerLimitsFinding([]string{"listings"}), 1, 200)
	if err := filing.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	role := standingReport(filing.ID, SeverityWarning, "a role's words", findingClock)
	role.Finding = "tracker-limits:listings"
	if err := role.Validate(); err == nil || !strings.Contains(err.Error(), "only the harness") {
		t.Fatalf("Validate(role naming a finding) = %v", err)
	}
	spaced := filing
	spaced.Finding = "two words"
	if err := spaced.Validate(); err == nil {
		t.Fatal("a finding of two words was accepted")
	}
	folded := filing
	folded.Filings = &Filings{Count: 2, First: findingClock}
	if err := folded.Validate(); err == nil || !strings.Contains(err.Error(), "never filed") {
		t.Fatalf("Validate(folded) = %v", err)
	}
	covering := Handling{SchemaVersion: HandlingSchemaVersion, ReportID: filing.ID, Covers: filing.ID, Role: domain.RoleDevelopmentManager, RunID: "chat-1", ProductID: "yoyodyne", RepositoryID: "yoyodyne", Reason: "done", RecordedAt: findingClock}
	if err := covering.Validate(); err == nil || !strings.Contains(err.Error(), "covers") {
		t.Fatalf("Validate(handling covering itself) = %v", err)
	}
}
