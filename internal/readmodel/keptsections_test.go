package readmodel

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/home"
)

// Every section kept is put back whole after a failure and left alone where
// only part of it could not be read, and one never read keeps its problem.
func TestEverySectionKeepsItsLastGoodFigures(t *testing.T) {
	t.Parallel()
	first := time.Date(2026, 12, 30, 20, 0, 0, 0, time.UTC)
	readable := func() *Standing {
		return &Standing{ObservedAt: first, Epics: &Epics{Mode: "goal"}, Running: []RunningRun{}, Working: []WorkingTurn{}, NotStartable: []Refused{}, AdmittedItems: []WorkItemRef{{WorkItemID: "ex-1"}},
			Admitted: 1, WorkItemNames: map[string]string{"ex-1": "One (ex-1)"}}
	}
	for _, section := range standingSections {
		t.Run(section.name, func(t *testing.T) {
			failed := func(at time.Time) *Standing {
				standing := &Standing{ObservedAt: at, Epics: &Epics{}}
				*section.problem(standing) = "disk"
				return standing
			}
			var never KeptSections
			unread := failed(first)
			never.Keep(unread)
			if health := unread.SectionHealth[section.name]; *section.problem(unread) != "disk" || health.OutOfDate() || health.Failure != "disk" {
				t.Fatalf("a section never read says %+v", health)
			}

			var kept KeptSections
			kept.Keep(readable())
			for _, at := range []time.Time{first.Add(time.Minute), first.Add(2 * time.Minute)} {
				old := failed(at)
				kept.Keep(old)
				if health := old.SectionHealth[section.name]; !health.OutOfDate() || !health.TakenAt.Equal(first) || !health.FailedAt.Equal(at) || *section.problem(old) != "" {
					t.Fatalf("a section that failed says %+v beside %q", health, *section.problem(old))
				}
			}
			back := readable()
			back.ObservedAt = first.Add(3 * time.Minute)
			kept.Keep(back)
			if health := back.SectionHealth[section.name]; health.Failure != "" || !health.TakenAt.Equal(back.ObservedAt) {
				t.Fatalf("a section read again says %+v", health)
			}
		})
	}

	var kept KeptSections
	kept.Keep(readable())
	lost := &Standing{ObservedAt: first.Add(time.Minute), NotStartableProblem: "disk"}
	kept.Keep(lost)
	if lost.Admitted != 1 || lost.WorkItemNames["ex-1"] != "One (ex-1)" {
		t.Fatalf("the admitted work and its names were not put back: %d %v", lost.Admitted, lost.WorkItemNames)
	}
	partly := readable()
	partly.ObservedAt, partly.Admitted, partly.NotStartableProblem = first.Add(2*time.Minute), 2, "one source"
	kept.Keep(partly)
	if health := partly.SectionHealth["not_startable"]; health.Failure != "" || partly.Admitted != 2 || partly.NotStartableProblem != "one source" {
		t.Fatalf("a section read in part was replaced: %+v", health)
	}
}

// keptOf is the entries put back that one kind of attention holds.
func keptOf(standing Standing, is func(Attention) bool) []KeptProblem {
	var kept []KeptProblem
	for _, problem := range standing.KeptProblems {
		if is(problem.Entry) {
			kept = append(kept, problem)
		}
	}
	return kept
}

// A step no pass will take is kept where the record of epic events cannot be
// read on disk, though the epics themselves can.
func TestAStepNotTakenIsKeptWhenTheEpicEventsCannotBeRead(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	raiseEveryStep(t, root, stepEvents(ReadStanding(context.Background(), sources)))
	step := func(entry Attention) bool { return entry.Kind == AttentionEpicStepNotTaken }
	var kept KeptSections
	good := ReadStanding(context.Background(), sources)
	steps := len(good.Epics.stepsNotTaken())
	kept.Keep(&good)
	if steps == 0 || len(keptOf(good, step)) != 0 {
		t.Fatalf("%d steps not taken, and %d kept, before anything failed", steps, len(keptOf(good, step)))
	}

	path := filepath.Join(home.ProductDirectory(root, "yoyodyne"), "epic-wakes.json")
	if err := os.Rename(path, path+"-aside"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	lost := ReadStanding(context.Background(), sources)
	kept.Keep(&lost)
	back := keptOf(lost, step)
	if len(back) != steps || !back[0].LastReadAt.Equal(good.ObservedAt) || lost.SectionHealth["problems"].Failure == "" {
		t.Fatalf("with the epic events unreadable, %d of %d steps are kept: %+v", len(back), steps, lost.SectionHealth["problems"])
	}
}

// A stall on parked epic work is kept where how long the slots have been idle
// cannot be read.
func TestAParkedStallIsKeptWhenTheIdleTimeCannotBeRead(t *testing.T) {
	t.Parallel()
	b := parkedBench(t, hours(3))
	parked := func(entry Attention) bool { return entry.parkedStall() != nil }
	var kept KeptSections
	good := b.standing()
	if _, found := parkedStallEntry(good); !found {
		t.Fatal("the fixture has no stall on parked work")
	}
	kept.Keep(&good)
	b.sources.Sessions = fakeSessions{fail: errors.New("disk")}
	lost := b.standing()
	kept.Keep(&lost)
	if back := keptOf(lost, parked); len(back) != 1 || !back[0].LastReadAt.Equal(good.ObservedAt) {
		t.Fatalf("with the idle time unreadable the stall is kept as %+v", back)
	}
}
