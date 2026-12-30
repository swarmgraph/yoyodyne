package orchestrator

// Starts epic mode lets go ahead though they are for no open epic. Each is made
// and recorded on its run as outside the epics, and no epic's progress or budget
// is touched.

import (
	"context"
	"errors"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// namedOneMember names one epic with a budget and a member under root, wires
// the pipeline to it as the harness does, and returns a check that nothing was
// written into the epic's progress and its budget stands as it was given.
func namedOneMember(t *testing.T, root string, pipeline *Pipeline) (untouched func()) {
	t.Helper()
	limit := 25.0
	operator, err := epicscope.ForOperator(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := operator.Start(epicscope.Naming{Epic: namedEpic, From: "terminal", Members: []string{blockedMember}}, baseTime); err != nil {
		t.Fatal(err)
	}
	if _, err := operator.SetBudget(namedEpic, limit, baseTime); err != nil {
		t.Fatal(err)
	}
	return wireEpics(t, root, pipeline)
}

func wireEpics(t *testing.T, root string, pipeline *Pipeline) (untouched func()) {
	t.Helper()
	progress, err := epicprogress.Open(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	pipeline.MayStart = func(start maystart.Start) maystart.Decision {
		return maystart.Ask(root, "yoyodyne", start, baseTime)
	}
	pipeline.EpicStarts = progress.ReserveRunOf
	before, err := epicscope.Read(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		record, err := epicscope.Read(root, "yoyodyne")
		if err != nil {
			t.Fatal(err)
		}
		view, err := epicprogress.Read(root, "yoyodyne", record)
		if err != nil {
			t.Fatal(err)
		}
		if entry, _ := view.Entry(epicprogress.Of(record.Epics[0])); len(entry.Reservations) != 0 {
			t.Errorf("the epic's progress points to %+v, want nothing", entry.Reservations)
		}
		was, is := before.Epics[0].Budget, record.Epics[0].Budget
		if (was == nil) != (is == nil) || was != nil && *was != *is {
			t.Errorf("the epic's budget went from %+v to %+v", was, is)
		}
	}
}

func TestTheWeeklyHeaderLandingLandsForDocumentsInNoOpenEpic(t *testing.T) {
	t.Parallel()
	pipeline, _, landing, _ := headerLandingFixture(t)
	untouched := namedOneMember(t, t.TempDir(), &pipeline)
	state, started, err := pipeline.LandDocumentHeaders(context.Background(), landing)
	if err != nil || !started || state.Status != runstate.StatusSucceeded || state.Integration == nil {
		t.Fatalf("LandDocumentHeaders() = %s, %v, %v, failure %q; want it landed", state.Status, started, err, state.Failure)
	}
	if !state.OutsideEpics {
		t.Error("the run is not recorded as started outside the epics")
	}
	untouched()

	// Ordinary work outside the open epics is refused as before, by the decision
	// and, were that to change its mind, where its start is written down.
	var outside *OutsideNamedEpicsError
	if _, err := pipeline.Run(context.Background(), "yoyodyne-task"); !errors.As(err, &outside) || !outside.Decision.Outside {
		t.Fatalf("Run() of an item in no open epic = %v, want it refused", err)
	}
	if start, err := pipeline.EpicStarts.reserve(runstate.State{RunID: "run-ordinary", WorkItemID: "yoyodyne-task"}); !errors.As(err, &outside) || start.Outside {
		t.Fatalf("reserve() of an item in no open epic = %+v, %v, want it refused", start, err)
	}
}

func TestTheWeeklyHeaderLandingIsRecordedInNoEpicOnlyWhileEpicModeIsOn(t *testing.T) {
	t.Parallel()
	pipeline, _, landing, _ := headerLandingFixture(t)
	progress, err := epicprogress.Open(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	pipeline.EpicStarts = progress.ReserveRunOf
	state, _, err := pipeline.LandDocumentHeaders(context.Background(), landing)
	if err != nil || state.Integration == nil || state.OutsideEpics {
		t.Fatalf("with epic mode off = %+v, %v; want it landed and nothing said of the epics", state.OutsideEpics, err)
	}
}

// A document let through epic mode, by a person's own command, for adding only
// links to its children, or by the operator's answer, starts and is recorded
// the same way. One that is none of those is still refused.
func TestADocumentLetThroughIsPublishedAndRecordedOutsideTheEpics(t *testing.T) {
	t.Parallel()
	for name, let := range map[string]func(*testing.T, *epicscope.Operator, *runstate.DocumentPublication){
		"a person's own command": func(_ *testing.T, _ *epicscope.Operator, d *runstate.DocumentPublication) { d.ForPerson = true },
		"only links to children": func(_ *testing.T, _ *epicscope.Operator, d *runstate.DocumentPublication) {
			d.ForChildLinks = []string{"a-child"}
		},
		"the operator's answer": func(t *testing.T, operator *epicscope.Operator, d *runstate.DocumentPublication) {
			answer := epicscope.DocumentAnswer{DocumentID: d.Candidate.Artifact.ID, WriteID: d.WriteID, Choice: epicscope.DocumentLand, By: "the operator", From: "terminal"}
			if _, err := operator.AnswerDocument(answer, baseTime); err != nil {
				t.Fatal(err)
			}
		},
		"nothing": nil,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, root, _, pipeline, store := documentPipeline(t)
			untouched := namedOneMember(t, root, &pipeline)
			design := epicDesign(t, pipeline, "a-design", "document-1.1", "yoyodyne-other: ruled", "yoyodyne-out")
			if let != nil {
				operator, err := epicscope.ForOperator(root, "yoyodyne")
				if err != nil {
					t.Fatal(err)
				}
				let(t, operator, &design)
			}
			delivery, err := pipeline.PublishDocument(context.Background(), design)
			if err != nil || delivery.Landed != (let != nil) {
				t.Fatalf("PublishDocument() = %+v, %v; want landed %t", delivery, err, let != nil)
			}
			untouched()
			if let == nil {
				return
			}
			state, err := store.Load(design.RunID())
			if err != nil || !state.OutsideEpics {
				t.Fatalf("run = %+v, %v; want it recorded as started outside the epics", state.OutsideEpics, err)
			}
		})
	}
}
