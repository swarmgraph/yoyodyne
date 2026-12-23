package orchestrator

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// A stopped document publication has no work item, so nothing writes a blocker
// for it, and an older copy whose pull request is still open is put to the
// development manager carrying no failure either. Its reason is why its
// document stopped, and the docket takes that as the reason rather than
// refusing the entry and failing the build over it.
func TestAStoppedDocumentPublicationWithNoWorkItemIsDocketedOnWhyItsDocumentStopped(t *testing.T) {
	t.Parallel()

	_, docketer, _, runs, last := stoppedPublication(t)
	older := runByID(t, runs, last.Document.RunIDFor(0))
	older.Blocker = ""
	older.Failure = ""
	older.PullRequest = &runstate.PullRequest{Remote: "origin", Branch: older.Branch, Number: 1170, URL: "https://github.example/yoyodyne/pull/1170", HeadCommit: older.BaseCommit, State: "OPEN"}
	if err := runs.Save(older); err != nil {
		t.Fatal(err)
	}

	built, err := docketer.Build()
	if err != nil {
		t.Fatalf("Build() error = %v, want the stopped publication docketed", err)
	}
	if len(built.NotDocketed) != 0 {
		t.Fatalf("not docketed = %#v, want every run docketed", built.NotDocketed)
	}
	var entry *triage.Entry
	for index := range built.Entries {
		if built.Entries[index].RunID == older.RunID {
			entry = &built.Entries[index]
		}
	}
	if entry == nil {
		t.Fatalf("docket = %+v, want the older copy's run on it", built.Entries)
	}
	if entry.Class != triage.ClassStoppedRun || entry.Blocker != "" || entry.Failure != "" || entry.StopUnrecorded != "" {
		t.Fatalf("entry = %+v, want a stopped run carrying its document's reason and nothing else", entry)
	}
	if entry.Document == nil || strings.TrimSpace(entry.Document.Stopped) == "" || entry.Document.PullRequest != 1170 {
		t.Fatalf("document = %+v, want why it stopped and its pull request", entry.Document)
	}
	if rendered := entry.Render(); !strings.Contains(rendered, "Why it stopped") || !strings.Contains(rendered, "#1170") {
		t.Fatalf("entry is missing why it stopped:\n%s", rendered)
	}
}

// A stopped run whose record carries no reason the docket accepts is listed
// saying so in plain words, and the build names it, rather than refusing it.
// A blocker of nothing but spaces is the shape the scan can meet: it reads as
// a blocker to the scan and as none to the entry.
func TestAStoppedRunWithNoRecordedReasonIsListedSayingSo(t *testing.T) {
	t.Parallel()

	state := stoppedState()
	state.Blocker = "   "
	state.Failure = ""
	docket := newStoreDocket(t)
	built, err := docketerOver([]runstate.State{state}, docket).Build()
	if err != nil || len(built.NotDocketed) != 0 {
		t.Fatalf("Build() = %v, not docketed %#v; want the run listed", err, built.NotDocketed)
	}
	if len(built.Entries) != 1 || built.Entries[0].RunID != state.RunID {
		t.Fatalf("docket = %+v, want the run on it", built.Entries)
	}
	if _, unrecorded := NewlyListed(nil, built); len(unrecorded) != 1 || unrecorded[0] != state.RunID {
		t.Fatalf("unrecorded = %v, want the run named", unrecorded)
	}
	entry := built.Entries[0]
	if !strings.Contains(entry.StopUnrecorded, "the run's record kept no words of its own for this stop") {
		t.Fatalf("stop_unrecorded = %q, want it to say the record kept no reason", entry.StopUnrecorded)
	}
	if rendered := entry.Render(); !strings.Contains(rendered, "No reason for this stop was recorded") {
		t.Fatalf("entry does not say no reason was recorded:\n%s", rendered)
	}
}

// One build meeting every shape at once finishes: the stoppage with no
// recorded reason is listed saying so, and the ordinary stoppage and a run the
// docket would refuse a line for are listed beside it from their records. No
// line is written for any of them, so a docket that refuses lines for one run
// costs that run nothing, and what the build put on the list is read from the
// list (NewlyListed).
func TestADocketBuildFinishesPastARunWithNoReasonAndARunItCannotWrite(t *testing.T) {
	t.Parallel()

	ordinary := stoppedState()
	unexplained := stoppedState()
	unexplained.RunID = "run-11111111111111111111111111111111"
	unexplained.Blocker = " "
	unwritable := stoppedState()
	unwritable.RunID = "run-22222222222222222222222222222222"
	docket := newStoreDocket(t)
	docket.FailOnRun = unwritable.RunID

	built, err := docketerOver([]runstate.State{ordinary, unexplained, unwritable}, docket).Build()
	if err != nil {
		t.Fatalf("Build() error = %v, want it to finish past both", err)
	}
	if built.Added != 0 || len(built.Entries) != 3 || len(built.NotDocketed) != 0 {
		t.Fatalf("build = %+v, want no line written and all three stoppages listed from their records", built)
	}
	added, unrecorded := NewlyListed(nil, built)
	if added != 3 {
		t.Fatalf("newly listed = %d, want all three stoppages", added)
	}
	if len(unrecorded) != 1 || unrecorded[0] != unexplained.RunID {
		t.Fatalf("unrecorded = %v, want the run with no reason named", unrecorded)
	}
	if again, unrecordedAgain := NewlyListed(built.Entries, built); again != 0 || len(unrecordedAgain) != 0 {
		t.Fatalf("newly listed against the same listing = %d, %v; want nothing new", again, unrecordedAgain)
	}
}
