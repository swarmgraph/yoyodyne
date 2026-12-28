package doccheck

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// movingRecord is the record of the move to the new home as a test sets it.
type movingRecord struct {
	underway bool
	err      error
}

func (m movingRecord) Underway() (runstate.Moving, bool, error) {
	if m.err != nil || !m.underway {
		return runstate.Moving{}, false, m.err
	}
	return runstate.Moving{Phase: runstate.MovingDraining, CreatedBy: runstate.MovingSupervisor{ProductID: "calc", Process: 42}, CreatedAt: at, DrainLimit: 2 * time.Hour}, true, nil
}

// heldReadings is what holds a schedule back: a move under way, and a record
// that cannot be read.
var heldReadings = []movingRecord{{underway: true}, {err: errors.New("permission denied")}}

// No pass starts while the state is being moved; the day's pass stays due, so
// it starts at the first look after the move, and why is said once.
func TestThePassWaitsForTheMoveAndStaysDue(t *testing.T) {
	t.Parallel()

	for _, held := range heldReadings {
		record, err := NewRecord(t.TempDir(), "yoyodyne")
		if err != nil {
			t.Fatal(err)
		}
		built := 0
		var said []string
		watch := &PassWatch{Record: record, Moving: held,
			Pass: func() (UpkeepPass, error) { built++; return UpkeepPass{}, context.Canceled },
			Log:  func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }}
		watch.Look(context.Background(), at)
		watch.Look(context.Background(), at.Add(time.Minute))
		if built != 0 || len(said) != 1 || !strings.Contains(said[0], "the new home") {
			t.Fatalf("built %d time(s) and said %q with %+v; want no pass and why said once", built, said, held)
		}
		watch.Moving = movingRecord{}
		watch.Look(context.Background(), at.Add(2*time.Minute))
		if built != 1 {
			t.Fatalf("the pass was built %d time(s) at the first look after the move, want 1", built)
		}
	}
}

// No round starts while the state is being moved, and the last landing seen and
// kept stays where it was, so what landed during the move is checked after it.
func TestTheWatchChecksAfterTheMoveWhatLandedDuringIt(t *testing.T) {
	t.Parallel()

	for _, held := range heldReadings {
		repo := newRepository(t)
		first := repo.commit(map[string]string{"internal/a.go": "one\n", "docs/designs/a.md": "# A\n"})
		ask := &asker{reply: `{"answer": "still true", "why": "fine"}`}
		c := checker(t, repo, ask, []doccoverage.Document{{ID: "a", Path: "docs/designs/a.md", Covers: []string{"internal"}}})
		rounds := 0
		watch := &Watch{Git: repo.reader(), Every: time.Nanosecond, Kept: c.Record, Checker: func() (Checker, error) { rounds++; return c, nil }}
		ctx := context.Background()
		watch.Look(ctx, at)
		waitForChecks(t, watch)

		watch.Moving = held
		repo.commit(map[string]string{"internal/a.go": "two\n"})
		watch.Look(ctx, at.Add(time.Minute))
		last := repo.commit(map[string]string{"internal/a.go": "three\n"})
		watch.Look(ctx, at.Add(2*time.Hour))
		waitForChecks(t, watch)
		if kept, _, err := c.Record.LastLanding(); err != nil || kept != first || rounds != 1 || len(ask.asked) != 0 {
			t.Fatalf("kept %q, %v after %d round(s) and %d call(s) with %+v; want nothing started and %s kept", kept, err, rounds, len(ask.asked), held, first)
		}

		watch.Moving = movingRecord{}
		watch.Look(ctx, at.Add(2*time.Hour+time.Minute))
		waitForChecks(t, watch)
		if kept, _, err := c.Record.LastLanding(); err != nil || kept != last || len(ask.asked) != 1 {
			t.Fatalf("kept %q, %v and asked %d time(s) after the move; want one check, and %s kept", kept, err, len(ask.asked), last)
		}
		if prompt := ask.asked[0].Prompt; !strings.Contains(prompt, "+three") || !strings.Contains(prompt, "-one") {
			t.Fatalf("prompt = %q; want the change from both landings made during the move", prompt)
		}
	}
}
