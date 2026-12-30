package runstate

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// Recent reads the end of the log and not the whole of it: the line its reading
// starts part-way through is left out, and the latest passes are whole.
func TestRecentReadsTheEndOfTheLog(t *testing.T) {
	t.Parallel()
	store := newSweepStore(t)
	at := time.Date(2026, 9, 5, 9, 0, 0, 0, time.UTC)
	pass := func(task string, at time.Time) Sweep {
		return Sweep{Task: task, Role: domain.RoleArchitect, StartedAt: at, EndedAt: at, Turns: 1, Ended: PassEndComplete,
			Result: &sweep.Result{Status: sweep.StatusComplete, Summary: "looked"}}
	}
	if recent, err := store.Recent(); err != nil || len(recent) != 0 {
		t.Fatalf("Recent() = %v, %v; want nothing before the first pass", recent, err)
	}
	if err := store.Append(pass("early", at)); err != nil {
		t.Fatal(err)
	}
	log, err := os.OpenFile(store.Path(), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := log.WriteString(strings.Repeat("x", recentSweepBytes) + "\n"); err != nil {
		t.Fatal(err)
	}
	if err := log.Close(); err != nil {
		t.Fatal(err)
	}
	if err := store.Append(pass("late", at.Add(time.Hour))); err != nil {
		t.Fatal(err)
	}
	recent, err := store.Recent()
	if err != nil || len(recent) != 1 || recent[0].Task != "late" {
		t.Fatalf("Recent() = %+v, %v; want only the pass at the end of the log", recent, err)
	}
}

// A pass that names an ending or a quick start this harness does not have is
// not recorded.
func TestAPassRecordsOnlyTheEndingsAndQuickStartsThereAre(t *testing.T) {
	t.Parallel()
	quick := QuickStart{Reason: QuickTurnLimit, After: time.Date(2026, 9, 5, 9, 0, 0, 0, time.UTC), InARow: MaxQuickStarts}
	if problems := (Sweep{Ended: PassEndTwoUnreported, QuickStart: &quick}).validatePassEnd(); len(problems) != 0 {
		t.Fatalf("problems = %v, want none", problems)
	}
	fourth := quick
	fourth.InARow++
	for _, refused := range []Sweep{{Ended: "tired"}, {QuickStart: &fourth}, {QuickStart: &QuickStart{Reason: "eager", After: quick.After, InARow: 1}}, {ReportRequests: -1}} {
		if len(refused.validatePassEnd()) == 0 {
			t.Errorf("%+v was accepted", refused)
		}
	}
}
