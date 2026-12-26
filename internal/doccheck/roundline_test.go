package doccheck

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// A round adds one line to the record: its commit and time, how many
// documents were behind, how many it checked, and how many it left over, by
// why. The line is not a check, so the list of checks skips it.
func TestARoundOfChecksRecordsWhatItCheckedAndLeftOver(t *testing.T) {
	t.Parallel()

	count := MaxChecksPerRound + 3
	repo, head, documents := manyBehind(t, count)
	// A second landing changes d00's code by more than a check is sent: five
	// files of 40 KiB each are five parts of the change, more than one check
	// may take.
	files := map[string]string{}
	for index := 0; index < MaxChangeParts+1; index++ {
		files[fmt.Sprintf("internal/d00/file%d.go", index)] = strings.Repeat("x\n", 20<<10)
	}
	second := repo.commit(files)
	ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
	c := checker(t, repo, ask, documents)

	if _, err := c.CheckRound(context.Background(), second, []string{head, second}); err != nil {
		t.Fatalf("CheckRound() error = %v", err)
	}
	rounds, err := c.Record.Rounds()
	if err != nil || len(rounds) != 1 {
		t.Fatalf("Rounds() = %+v, %v; want one line", rounds, err)
	}
	round := rounds[0]
	if round.Commit != second || !round.At.Equal(at) || round.Behind != count || round.Checked != MaxChecksPerRound ||
		round.Left(LeftTooLarge) != 1 || round.Left(LeftRoundLimit) != 2 || len(round.LeftOver) != 2 {
		t.Fatalf("round = %+v; want %d behind, %d checked, 1 too large to send and 2 left at the limit", round, count, MaxChecksPerRound)
	}
	checks, err := c.Record.List()
	if err != nil || len(checks) != MaxChecksPerRound+1 {
		t.Fatalf("List() = %d checks, %v; want the %d checks and the one too large", len(checks), err, MaxChecksPerRound)
	}
}

// A round stopped by the reserve kept for the daily pass, or by the week's
// budget being spent, says so on its line.
func TestARoundLineSaysWhenTheReserveOrTheBudgetStoppedIt(t *testing.T) {
	t.Parallel()

	repo, head, documents := manyBehind(t, 3)
	for _, test := range []struct {
		spent  float64
		reason LeftReason
	}{{8, LeftReserve}, {10, LeftBudget}} {
		c := checker(t, repo, &asker{reply: `{"answer": "still true", "why": "fine"}`}, documents)
		week := Budget{LimitUSD: 10, SpentUSD: test.spent}
		c.Budget = func() (Budget, error) { return week, nil }
		if _, err := c.CheckRound(context.Background(), head, []string{head}); err != nil {
			t.Fatalf("CheckRound() with $%v spent: %v", test.spent, err)
		}
		rounds, err := c.Record.Rounds()
		if err != nil || len(rounds) != 1 || rounds[0].Checked != 0 || rounds[0].Left(test.reason) != 3 {
			t.Fatalf("with $%v spent, rounds = %+v, %v; want 3 left for %s", test.spent, rounds, err, test.reason)
		}
	}
}

// A round ended by the supervisor stopping records no line, so the next
// round takes its documents.
func TestARoundEndedByAStopRecordsNoLine(t *testing.T) {
	t.Parallel()

	repo, head, documents := manyBehind(t, 2)
	c := checker(t, repo, &asker{reply: `{"answer": "still true", "why": "fine"}`}, documents)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.CheckRound(ctx, head, []string{head}); err == nil {
		t.Fatal("CheckRound() with its context ended reported no error")
	}
	if rounds, err := c.Record.Rounds(); err != nil || len(rounds) != 0 {
		t.Fatalf("Rounds() = %+v, %v; want none", rounds, err)
	}
}

// The line on checks missed counts the documents behind the code with no
// check since their code changed and the oldest of them, and adds up the
// rounds of the last 24 hours, saying in words what each left over, in local
// time with the zone named.
func TestTheLineOnChecksMissedIsWorkedOutFromTheRounds(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 25, 18, 0, 0, 0, time.UTC)
	oldest := now.Add(-30 * time.Hour)
	covers := []string{"internal/a"}
	standings := []doccoverage.Standing{
		{Document: doccoverage.Document{ID: "a", Covers: covers}, Changes: []doccoverage.Commit{{}}, BehindSince: now.Add(-2 * time.Hour)},
		{Document: doccoverage.Document{ID: "b", Covers: covers}, Changes: []doccoverage.Commit{{}}, BehindSince: oldest},
		{Document: doccoverage.Document{ID: "c", Covers: covers}},
	}
	rounds := []RoundRecord{
		// Older than 24 hours: not counted.
		{Commit: "old", At: now.Add(-25 * time.Hour), Behind: 9, Checked: 9, LeftOver: []LeftOver{{Reason: LeftRoundLimit, Documents: 50}}},
		{Commit: "one", At: now.Add(-3 * time.Hour), Behind: 20, Checked: 12, LeftOver: []LeftOver{{Reason: LeftRoundLimit, Documents: 7}, {Reason: LeftTooLarge, Documents: 1}}},
		{Commit: "two", At: now.Add(-time.Hour), Behind: 10, Checked: 8, LeftOver: []LeftOver{{Reason: LeftRoundLimit, Documents: 2}}},
	}
	nextWeek := time.Date(2026, 12, 28, 8, 0, 0, 0, time.UTC)

	missed := MissedChecksOf(standings, rounds, now, nextWeek)
	if missed.Behind != 2 || !missed.OldestSince.Equal(oldest) || missed.Rounds != 2 || missed.Checks != 20 || !missed.NextWeek.IsZero() {
		t.Fatalf("missed = %+v", missed)
	}
	want := "document checks: 2 documents are behind the code with no check since their code changed, the oldest since " +
		oldest.Local().Format("Jan 2 15:04 MST") +
		"; in the last 24 hours, 20 checks were made in 2 rounds, 9 documents were left for a later round because a round reached its limit, and 1 document was too large to send"
	if line := missed.Line(); line != want {
		t.Fatalf("line =\n%s\nwant\n%s", line, want)
	}

	// Nothing left over is said in those words.
	clean := MissedChecksOf(standings[2:], rounds[2:3], now, nextWeek)
	clean.LeftOver = nil
	if line := clean.Line(); !strings.Contains(line, "no document is behind the code") || !strings.HasSuffix(line, "8 checks were made in 1 round, and nothing was left over") {
		t.Fatalf("line with nothing left over = %q", line)
	}

	// A round stopped by the budget says so, and when the next week begins.
	budget := MissedChecksOf(nil, []RoundRecord{{Commit: "three", At: now.Add(-time.Minute), Behind: 4, LeftOver: []LeftOver{{Reason: LeftBudget, Documents: 4}}}}, now, nextWeek)
	if line := budget.Line(); !strings.Contains(line, "4 documents were left because the week's budget for document upkeep is spent") ||
		!strings.HasSuffix(line, "the next week's budget begins "+nextWeek.Local().Format("Mon Jan 2 15:04 MST")) {
		t.Fatalf("line with the budget spent = %q", line)
	}

	if line := MissedChecksOf(nil, nil, now, nextWeek).Line(); line != "document checks: no document is behind the code with no check since its code changed; no round of checks was made in the last 24 hours" {
		t.Fatalf("line with no rounds = %q", line)
	}
}
