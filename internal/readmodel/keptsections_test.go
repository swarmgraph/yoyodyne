package readmodel

import (
	"testing"
	"time"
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
