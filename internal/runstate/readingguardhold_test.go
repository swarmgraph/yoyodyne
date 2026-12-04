package runstate

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// The reading guard hold is kept in a file of its own, so a developer's
// launch settings hold and a reading session's hold never lift or reopen each
// other; it opens once for repeated refusals, and its one report is critical
// and says what is held and that developers carry on.
func TestAReadingGuardHoldIsKeptApartFromTheDevelopersAndReportedOnce(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	reading, err := NewReadingGuardHoldStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewReadingGuardHoldStore() error = %v", err)
	}
	developers, err := NewLaunchSettingsHoldStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewLaunchSettingsHoldStore() error = %v", err)
	}
	at := time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC)
	observed := LaunchSettingsObservation{
		Provider: domain.BackendClaudeCode, Version: "2.1.400", Build: "abc123",
		NotInForce: []string{"its policy turns every hook off"}, Waiting: "the review of run-1 of yoyodyne-task", At: at,
	}
	hold, opened, err := reading.Notice(observed)
	if err != nil || !opened {
		t.Fatalf("Notice() = %+v, %t, %v, want the first refusal to open the hold", hold, opened, err)
	}
	observed.At = at.Add(time.Minute)
	if again, opened, err := reading.Notice(observed); err != nil || opened || again.Refusals != 2 {
		t.Fatalf("second Notice() = %+v, %t, %v, want the same hold counted, not opened again", again, opened, err)
	}
	if _, standing, err := developers.Standing(); err != nil || standing {
		t.Fatalf("developers' Standing() = %t, %v, want a reading hold to hold no developer", standing, err)
	}

	said := hold.SaysReading()
	for _, want := range []string{"No reviewer or reading architect is started on claude-code", "2.1.400", "its policy turns every hook off", "without spending a repair attempt"} {
		if !strings.Contains(said, want) {
			t.Fatalf("SaysReading() = %q, want it to contain %q", said, want)
		}
	}
	filed, err := ReadingGuardHoldReport(hold, "", "yoyodyne", at)
	if err != nil {
		t.Fatalf("ReadingGuardHoldReport() error = %v", err)
	}
	if filed.Severity != report.SeverityCritical || !strings.Contains(filed.Message, "developers carry on") {
		t.Fatalf("report = %+v, want one critical report saying developers carry on", filed)
	}

	if _, cleared, err := reading.Clear(); err != nil || !cleared {
		t.Fatalf("Clear() = %t, %v, want the hold lifted", cleared, err)
	}
	if _, standing, err := reading.Standing(); err != nil || standing {
		t.Fatalf("Standing() after Clear() = %t, %v, want nothing standing", standing, err)
	}
}
