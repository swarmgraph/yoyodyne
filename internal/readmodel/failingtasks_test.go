package readmodel

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A task is failing from its second pre-turn failure since the last firing
// that took a turn. A firing that asked nothing for another reason — the
// provider refusing it, the outage wait — neither counts toward it nor ends
// it; only a turn ends it. The mover is read off the latest cause.
func TestAFailingTaskIsCountedFromTheLastFiringThatTookATurn(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 9, 26, 6, 39, 0, 0, time.UTC)
	pass := func(task string, hour int, turns int, cause runstate.PreTurnCause) runstate.Sweep {
		return runstate.Sweep{
			Task: task, Role: domain.RoleDevelopmentManager, StartedAt: at.Add(time.Duration(hour) * time.Hour),
			Turns: turns, NotStarted: cause, Problem: "problem at hour " + time.Duration(hour).String(),
		}
	}
	passes := []runstate.Sweep{
		// dm: failed, took a turn, then failed, provider-refused, failed, failed.
		pass("dm", 0, 0, runstate.PreTurnMessageRefused),
		pass("dm", 1, 1, ""),
		pass("dm", 2, 0, runstate.PreTurnMessageRefused),
		pass("dm", 3, 0, ""),
		pass("dm", 4, 0, runstate.PreTurnMessageRefused),
		pass("dm", 5, 0, runstate.PreTurnConversationUnopened),
		// pm: one failure only.
		pass("pm", 0, 1, ""),
		pass("pm", 1, 0, runstate.PreTurnContextUnassembled),
		// arch: two failures, then a turn.
		pass("arch", 0, 0, runstate.PreTurnContextUnassembled),
		pass("arch", 1, 0, runstate.PreTurnContextUnassembled),
		pass("arch", 2, 2, ""),
	}
	failing := FailingTasksOf(passes)
	if len(failing) != 1 {
		t.Fatalf("failing = %+v, want only dm", failing)
	}
	dm := failing[0]
	if dm.Task != "dm" || dm.Failures != 3 {
		t.Fatalf("dm = %+v, want 3 failures since the turn at hour 1", dm)
	}
	if !dm.FirstAt.Equal(at.Add(2*time.Hour)) || !dm.RaisedAt.Equal(at.Add(4*time.Hour)) || !dm.LatestAt.Equal(at.Add(5*time.Hour)) {
		t.Fatalf("dm moments = first %s raised %s latest %s", dm.FirstAt, dm.RaisedAt, dm.LatestAt)
	}
	// A conversation that will not open is the harness's to fix: none of what
	// stops one opening is on the operator's closed list.
	if mover := FailingTaskAttention(dm).Mover; dm.Cause != runstate.PreTurnConversationUnopened || mover != MoverHarness {
		t.Fatalf("dm cause %q mover %q, want the latest cause and the harness's move", dm.Cause, mover)
	}
}

// The scheduled document pass refused its start twice in a row is one of the
// problems on status, with why and since when, and goes once the pass starts.
func TestTheDocumentPassRefusedItsStartTwiceIsAProblemUntilItStarts(t *testing.T) {
	t.Parallel()
	record, err := doccheck.NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 12, 29, 20, 14, 0, 0, time.UTC)
	problem := func() *Problem {
		t.Helper()
		standing := ReadStanding(context.Background(), Sources{DocumentPassStarts: record})
		for _, problem := range standing.Problems {
			if problem.Entry.Kind == AttentionFailingTask {
				return &problem
			}
		}
		return nil
	}
	try := func(at time.Time, refused error) {
		t.Helper()
		if err := record.AppendPassStart(at, refused, nil); err != nil {
			t.Fatal(err)
		}
	}
	refusal := errors.New("the documents could not be read")
	try(first, refusal)
	if got := problem(); got != nil {
		t.Fatalf("after one refusal = %+v, want nothing said", got)
	}
	try(first.Add(time.Hour), refusal)
	got := problem()
	if got == nil || got.Kind != ProblemBroken || got.Since == nil || !got.Since.Equal(first) || got.Entry.Mover != MoverDevelopmentManager {
		t.Fatalf("after two refusals = %+v, want a problem since %s that is the development manager's", got, first)
	}
	want := "the scheduled document upkeep pass was refused its start 2 times in a row since " + localMoment(first) + ": the documents could not be read"
	if said := got.Entry.What(); said != want {
		t.Fatalf("said %q, want %q", said, want)
	}
	try(first.Add(2*time.Hour), nil)
	if got := problem(); got != nil {
		t.Fatalf("once the pass started = %+v, want it gone", got)
	}
}

// The weekly header landing refused on two passes in a row is a problem of its
// own, which does not say the pass was refused, and goes once a pass runs
// without that.
func TestTheHeaderLandingRefusedTwiceIsAProblemUntilItIsNot(t *testing.T) {
	t.Parallel()
	record, err := doccheck.NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 12, 29, 20, 14, 0, 0, time.UTC)
	said := func() []string {
		t.Helper()
		var said []string
		for _, problem := range ReadStanding(context.Background(), Sources{DocumentPassStarts: record}).Problems {
			if problem.Entry.Kind == AttentionFailingTask {
				if problem.Entry.Mover != MoverDevelopmentManager {
					t.Fatalf("mover = %q, want the development manager", problem.Entry.Mover)
				}
				said = append(said, problem.Entry.What())
			}
		}
		return said
	}
	for day, refused := range []error{errors.New("no reviewer"), errors.New("uncommitted changes"), nil} {
		if err := record.AppendPassStart(first.AddDate(0, 0, day), nil, refused); err != nil {
			t.Fatal(err)
		}
		got := said()
		if day != 1 {
			if len(got) != 0 {
				t.Fatalf("day %d said %q, want nothing", day, got)
			}
			continue
		}
		want := "the weekly header landing, which the scheduled document upkeep pass makes, was refused or failed 2 times in a row since " + localMoment(first) + ": uncommitted changes"
		if len(got) != 1 || got[0] != want {
			t.Fatalf("said %q, want %q", got, want)
		}
	}
}
