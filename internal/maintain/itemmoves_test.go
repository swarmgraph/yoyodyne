package maintain

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// movingItems is a product whose items a test puts where it likes.
type movingItems struct {
	f       *fixture
	reports *runstate.ReportStore
	states  *runstate.WorkItemStatesStore
	rows    []readmodel.WorkItemRow
	problem string
}

func withItems(t *testing.T) *movingItems {
	t.Helper()
	root := t.TempDir()
	items := &movingItems{f: newFixture(t)}
	var err error
	if items.reports, err = runstate.NewReportStore(root, "calc"); err != nil {
		t.Fatal(err)
	}
	if items.states, err = runstate.NewWorkItemStatesStore(root, "calc"); err != nil {
		t.Fatal(err)
	}
	runs, err := runstate.NewStore(root, "calc")
	if err != nil {
		t.Fatal(err)
	}
	pass := items.f.pass
	pass.Reports, pass.RepositoryID, pass.ItemRuns, pass.ItemStates = items.reports, "calc", runs, items.states
	pass.WorkItems = func(context.Context) *readmodel.WorkItemList {
		return &readmodel.WorkItemList{ObservedAt: items.f.now, Items: items.rows, Problem: items.problem}
	}
	return items
}

// at puts each item in a state and takes the next pass.
func (m *movingItems) at(t *testing.T, state readmodel.WorkItemStateKey, detail readmodel.WorkItemDetailKey, ids ...string) runstate.SweepStep {
	t.Helper()
	m.rows = nil
	filed := m.f.now.Add(-240 * time.Hour)
	for _, id := range ids {
		m.rows = append(m.rows, readmodel.WorkItemRow{ID: id, Title: "Item " + id, State: state, Detail: detail, Filed: &filed})
	}
	m.f.now = m.f.now.Add(11 * time.Minute)
	return stepNamed(t, m.f.pass1(t), StepItemMoves)
}

func (m *movingItems) ready(t *testing.T, ids ...string) runstate.SweepStep {
	return m.at(t, readmodel.WorkItemReady, readmodel.DetailNoSlot, ids...)
}

// approved is where a ready item can only come by way of a run, and these have
// none.
func (m *movingItems) approved(t *testing.T, ids ...string) runstate.SweepStep {
	return m.at(t, readmodel.WorkItemApproved, readmodel.DetailInQueue, ids...)
}

// A move not in the list is reported once to the architect, naming both states,
// an item and the time, and not again for another item until it is handled.
func TestAMoveNotInTheListIsReportedOnceToTheArchitect(t *testing.T) {
	t.Parallel()
	items := withItems(t)
	if step := items.ready(t, "calc-1", "calc-2", "calc-3"); step.Outcome != runstate.StepRan || !strings.Contains(step.Detail, "nothing was compared") {
		t.Fatalf("the first pass = %+v, want nothing compared", step)
	}
	step := items.approved(t, "calc-1")
	if step.Outcome != runstate.StepRan || !strings.Contains(step.Detail, "calc-1 went from ready (2) to approved (5)") || !strings.Contains(step.Detail, "1 reported now") {
		t.Fatalf("step = %+v, want the move named and reported", step)
	}
	filed := listReports(t, items.reports)
	if len(filed) != 1 {
		t.Fatalf("filed %d reports, want one: %+v", len(filed), filed)
	}
	got := filed[0]
	if got.For != domain.RoleArchitect || got.Severity != report.SeverityWarning || got.Role != report.HarnessReporter {
		t.Errorf("report = %+v, want the harness's warning to the architect", got)
	}
	for _, want := range []string{"calc-1", "ready (2)", "approved (5)", local(items.f.now)} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("the report says %q, want %q in it", got.Message, want)
		}
	}

	// Two more items make the same move while the report is open.
	items.ready(t, "calc-2", "calc-3")
	if step := items.approved(t, "calc-2", "calc-3"); !strings.Contains(step.Detail, "0 reported now") {
		t.Errorf("step = %+v, want nothing new reported", step)
	}
	if count := len(listReports(t, items.reports)); count != 1 {
		t.Fatalf("%d reports after a second item made the move, want one", count)
	}

	// Once it is handled, the move happening again is news, told once.
	if err := items.reports.Handle(report.Handling{SchemaVersion: report.HandlingSchemaVersion, ReportID: got.ID, Role: domain.RoleArchitect,
		RunID: "chat-1", ProductID: "calc", RepositoryID: "calc", Reason: "the list now has it", RecordedAt: items.f.now}); err != nil {
		t.Fatal(err)
	}
	items.ready(t, "calc-4")
	items.approved(t, "calc-4")
	if count := len(listReports(t, items.reports)); count != 2 {
		t.Fatalf("%d reports after the first was handled, want two", count)
	}
}

// Losing the last states, or finding them spoiled, costs one comparison.
func TestLosingTheLastStatesCostsOneComparison(t *testing.T) {
	t.Parallel()
	for name, spoil := range map[string]func(string) error{
		"lost":    os.Remove,
		"spoiled": func(path string) error { return os.WriteFile(path, []byte("{not json"), 0o600) },
	} {
		items := withItems(t)
		items.ready(t, "calc-1", "calc-2")
		if err := spoil(items.states.Path()); err != nil {
			t.Fatal(err)
		}
		if step := items.approved(t, "calc-1"); step.Outcome != runstate.StepRan || !strings.Contains(step.Detail, "nothing was compared") {
			t.Errorf("%s: step = %+v, want nothing compared and nothing stopped", name, step)
		}
		if recorded, _ := items.f.pass.Last(); recorded.Problem != "" {
			t.Errorf("%s: the pass has the problem %q", name, recorded.Problem)
		}
		items.ready(t, "calc-2")
		items.approved(t, "calc-2")
		if count := len(listReports(t, items.reports)); count != 1 {
			t.Errorf("%s: %d reports, want the next comparison made", name, count)
		}
	}
}

type itemMovePile struct {
	*runstate.ReportStore
	refuse bool
}

func (r *itemMovePile) Append(reported report.Report) error {
	if r.refuse {
		return errors.New("the disk is full")
	}
	return r.ReportStore.Append(reported)
}

// While the items cannot be read or a report cannot be filed, the last states
// stay, so the next pass makes the comparison.
func TestAPassThatCannotReadOrReportLeavesTheComparisonToTheNext(t *testing.T) {
	t.Parallel()
	items := withItems(t)
	pile := &itemMovePile{ReportStore: items.reports, refuse: true}
	items.f.pass.Reports = pile
	items.ready(t, "calc-1")
	items.problem = "the tracker is locked"
	if step := items.approved(t); step.Outcome != runstate.StepFailed || !strings.Contains(step.Detail, "the tracker is locked") {
		t.Errorf("step = %+v, want it failed saying why", step)
	}
	items.problem = ""
	if step := items.approved(t, "calc-1"); step.Outcome != runstate.StepFailed || !strings.Contains(step.Detail, "the disk is full") {
		t.Errorf("step = %+v, want it failed saying why", step)
	}
	pile.refuse = false
	items.approved(t, "calc-1")
	if count := len(listReports(t, items.reports)); count != 1 {
		t.Fatalf("%d reports, want the move reported once it could be", count)
	}
}
