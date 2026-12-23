package orchestrator

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// A run whose merge the forge dropped is listed as a stopped run and, from its
// record alone, as a stuck publication before any build has written the
// publication's line. A decision the development manager records on that
// publication then stands over every build after it: the line the next build
// would write, dated by that build, is not read as a publication newer than
// her decision, so the publication is never shown as waiting again.
func TestAPublicationDecidedFromItsRecordBeforeItsLineStaysDecided(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	runs, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	docket, err := runstate.NewDocketStore(root, "yoyodyne")
	if err != nil {
		t.Fatalf("NewDocketStore() error = %v", err)
	}
	state := droppedPublication()
	if err := runs.Create(state); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	recorded := &recordedDecisions{}
	docketer := func(at time.Time) Docketer {
		return Docketer{Docket: docket, Runs: runs, Decisions: recorded, Reruns: recorded,
			Caps: docketedCaps, Triage: docketedTriage, Clock: docketClockAt{at: at}}
	}
	stopped, err := runs.Load(state.RunID)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	// The stop is listed from the run's record, and no line is written for it.
	if created, err := docketer(docketedNow.Add(-2 * time.Hour)).RecordStoppedRun(stopped); err != nil || created {
		t.Fatalf("RecordStoppedRun() = %t, %v, want no line written", created, err)
	}

	key := triage.PublicationKey(state.RunID, state.PullRequest.Number)
	listed, err := docket.List()
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if !hasKey(listed, key) {
		t.Fatalf("listing = %+v, want the publication listed from the run's record", listed)
	}
	rearm := triage.Closure{SchemaVersion: triage.ClosureSchemaVersion, Key: key, ProductID: "yoyodyne", RunID: state.RunID,
		WorkItemID: docketedItem, Decision: runstate.TriageDecisionRearm, Reason: "the required check has since passed",
		DecidedBy: "the development manager in conversation chat-1", ClosedAt: docketedNow.Add(-time.Hour)}
	if decided, err := docket.Decide(rearm); err != nil || !decided {
		t.Fatalf("Decide() = %t, %v, want the publication decided", decided, err)
	}

	for _, at := range []time.Time{docketedNow, docketedNow.Add(48 * time.Hour)} {
		built, err := docketer(at).Build()
		if err != nil {
			t.Fatalf("Build() at %s error = %v", at, err)
		}
		for _, entry := range built.Listed() {
			if entry.Class == triage.ClassPublication {
				t.Fatalf("build at %s lists the decided publication again: %+v", at, entry)
			}
		}
		after, err := docket.List()
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		for _, entry := range after {
			if entry.Class == triage.ClassPublication && (entry.Closed == nil || entry.Closed.Decision != runstate.TriageDecisionRearm) {
				t.Fatalf("after the build at %s the publication reads %+v, want the re-arm standing", at, entry.Closed)
			}
		}
	}
}

func hasKey(entries []triage.Entry, key string) bool {
	for _, entry := range entries {
		if entry.Key == key {
			return true
		}
	}
	return false
}
