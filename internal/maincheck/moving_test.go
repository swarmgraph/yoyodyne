package maincheck_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/publish"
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
	return runstate.Moving{Phase: runstate.MovingDraining, CreatedBy: runstate.MovingSupervisor{ProductID: "calc", Process: 42}, CreatedAt: time.Date(2026, 11, 15, 8, 0, 0, 0, time.UTC), DrainLimit: 2 * time.Hour}, true, nil
}

// While the state is being moved, or whether it is cannot be read, neither a
// run here nor a reading of the forge starts and nothing is recorded. Both stay
// due, so both start at the first look after the move, and why is said once.
func TestTheChecksOnMainWaitForTheMoveAndStayDue(t *testing.T) {
	for _, held := range []movingRecord{{underway: true}, {err: errors.New("permission denied")}} {
		f, reader := newForgeFixture(t)
		f.check.Commands = []string{"make race"}
		f.checks.results = []checks.Result{passing("make race")}
		started := f.now.Add(-25 * time.Minute)
		reader.checks[cleanCommit] = []publish.RequiredCheck{forgeCheck("race", publish.CheckPassed, started), forgeCheck("test", publish.CheckPassed, started)}
		var said []string
		f.check.Log = func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) }
		f.check.Moving = held
		for range 2 {
			if _, ran := f.look(t); ran {
				t.Fatalf("a run started with %+v", held)
			}
			if _, looked := f.lookForge(t); looked {
				t.Fatalf("the forge was read with %+v", held)
			}
			f.now = f.now.Add(time.Minute)
		}
		if runs := f.forgeRuns(t); len(runs) != 0 || len(f.checks.requests) != 0 || len(reader.asked) != 0 {
			t.Fatalf("recorded %+v, ran %d, asked the forge %d time(s); want nothing", runs, len(f.checks.requests), len(reader.asked))
		}
		if len(said) != 1 || !strings.Contains(said[0], "the new home") {
			t.Fatalf("said %q; want why said once", said)
		}

		f.check.Moving = movingRecord{}
		_, ran := f.look(t)
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		_, looked := f.check.WaitForge(ctx)
		cancel()
		if !ran || !looked || len(f.forgeRuns(t)) != 2 {
			t.Fatalf("after the move: ran %v, read the forge %v, recorded %d; want both at the first look", ran, looked, len(f.forgeRuns(t)))
		}
	}
}
