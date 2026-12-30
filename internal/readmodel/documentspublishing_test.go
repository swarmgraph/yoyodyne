package readmodel

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A row says when the run entered its phase, and a run whose record does not
// hold that says no time, whatever other times its record has.
func TestARunsRowSaysWhenItsPhaseBeganOrThatNothingRecordedIt(t *testing.T) {
	t.Parallel()
	began, checks := moment.Add(-40*time.Minute), moment.Add(-20*time.Minute)
	phases := map[string]runstate.Phase{"starting": "", "developing": runstate.PhaseDeveloping, "checking": runstate.PhaseChecking,
		"reviewing": runstate.PhaseReviewing, "integrating": runstate.PhaseIntegrating}
	for _, recorded := range []bool{true, false} {
		number := 0
		var runs []runstate.State
		var items []beads.WorkItem
		add := func(id string, phase runstate.Phase) *runstate.State {
			number++
			run := placedRun(number, id, runstate.StatusRunning, phase)
			if recorded {
				run.PhaseSince = &began
			}
			runs, items = append(runs, run), append(items, beads.WorkItem{ID: id, Title: id})
			return &runs[len(runs)-1]
		}
		for id, phase := range phases {
			add(id, phase)
		}
		add("own-time", runstate.PhaseChecking).CheckStage = &runstate.CheckStage{StartedAt: checks}
		// Approved, with the review still the recorded phase: when it was
		// approved is on no record.
		approved := add("approved", runstate.PhaseReviewing)
		*approved = approvedRun(*approved)
		sources := placingSources(map[string][]beads.WorkItem{"in_progress": items}, runs...)
		sources.Capacity = 20
		_, rows := placedRows(t, sources)
		for id := range phases {
			if since := rows[id].Since; recorded && (since == nil || !since.Equal(began)) || !recorded && since != nil {
				t.Errorf("recorded %t: %s since = %v", recorded, id, since)
			}
		}
		if since := rows["own-time"].Since; since == nil || !since.Equal(checks) {
			t.Errorf("recorded %t: checks since = %v, want when they started", recorded, since)
		}
		if row := rows["approved"]; row.Detail != DetailLanding || row.Since != nil {
			t.Errorf("recorded %t: approved = %+v, want no time", recorded, row)
		}
	}
}

// publishingRun is a run publishing one document, replacing the file before
// names, or adding a new one where it names none.
func publishingRun(number int, status runstate.Status, phase runstate.Phase, id, title, before string) runstate.State {
	run := placedRun(number, "", status, phase)
	run.WorkItemID = run.RunID
	run.Document = &runstate.DocumentPublication{Candidate: artifact.ConfirmedDocument{Before: before,
		Artifact: artifact.Artifact{ID: id, Title: title, Kind: artifact.KindDesign}}}
	return run
}

func TestTheDocumentsBeingPublishedAreListedApartFromTheItems(t *testing.T) {
	t.Parallel()
	began := moment.Add(-10 * time.Minute)
	revised := publishingRun(1, runstate.StatusRunning, runstate.PhaseReviewing, "one-screen", "One screen", "sha256:old")
	revised.PhaseSince = &began
	added := publishingRun(2, runstate.StatusRunning, runstate.PhaseDeveloping, "new-screen", "New screen", "")
	invariant := publishingRun(3, runstate.StatusRunning, runstate.PhaseChecking, "one-rule", "One rule", "sha256:old")
	invariant.Document.Candidate.Artifact.Kind = artifact.KindInvariant
	headers := placedRun(4, "", runstate.StatusRunning, runstate.PhaseIntegrating)
	headers.WorkItemID, headers.Headers = headers.RunID, &runstate.HeaderLanding{}
	queued := publishingRun(5, runstate.StatusSucceeded, runstate.PhaseIntegrating, "queued-screen", "", "")
	queued.MergeQueue = &runstate.MergeQueueAdmissionRecord{EntryID: "mqe-1", AdmittedAt: moment.Add(-20 * time.Minute)}
	landed := publishingRun(6, runstate.StatusSucceeded, runstate.PhaseComplete, "landed-screen", "Landed", "sha256:old")
	stopped := publishingRun(7, runstate.StatusFailed, runstate.PhaseReviewing, "stopped-screen", "Stopped", "sha256:old")
	item := placedRun(8, "a", runstate.StatusRunning, runstate.PhaseDeveloping)
	sources := placingSources(map[string][]beads.WorkItem{"in_progress": {{ID: "a", Title: "A"}}}, revised, added, invariant, headers, queued, landed, stopped, item)

	standing := ReadStanding(context.Background(), sources)
	list := standing.WorkItems
	if list == nil || list.Problem != "" || list.Total != 1 || len(list.Items) != 1 {
		t.Fatalf("the items = %+v, want the one item and no document among them", list)
	}
	// The queue's entries are read apart, so the placer is given them here.
	step := moment.Add(-5 * time.Minute)
	standing.MergeQueues = []MergeQueueStanding{{Entries: []QueueEntryStanding{
		{RunID: queued.RunID, State: QueueEntryState("building"), Step: "making the candidate", StepSince: &step},
		{RunID: landed.RunID, State: QueueEntryLanded}}}}
	records := sources.Runs.(runOutlines)
	outlines, err := records.RunOutlines()
	if err != nil {
		t.Fatal(err)
	}
	placer := newWorkItemPlacer(context.Background(), sources, &standing, &queuePlaces{}, EpicScope{}, nil, records, outlines)
	documents, problem := placer.readPublishing()
	if problem != "" {
		t.Fatalf("problem = %q", problem)
	}
	want := []DocumentPublishing{
		{ID: "one-screen", Title: "One screen", Address: "/documents/one-screen", Step: "In review", Since: &began},
		{ID: "queued-screen", Title: "queued-screen", NoPage: "not on the main branch yet", Step: "In the merge queue: making the candidate", Since: &step},
		{ID: "new-screen", Title: "New screen", NoPage: "not on the main branch yet", Step: "Being prepared"},
		{ID: "one-rule", Title: "One rule", NoPage: "an architectural invariant has no page here", Step: "In checks here"},
		{Title: "The week's moves of document headers", NoPage: "a change to many documents, so it has no page", Step: "Approved, and landing"},
	}
	if len(documents) != len(want) {
		t.Fatalf("documents = %+v, want %d", documents, len(want))
	}
	for at, expected := range want {
		got := documents[at]
		if (got.Since == nil) != (expected.Since == nil) || got.Since != nil && !got.Since.Equal(*expected.Since) {
			t.Errorf("%s since = %v, want %v", expected.Title, got.Since, expected.Since)
		}
		// Only the queued one has no run in flight; the others say its cost.
		if run := got.Run; (run == nil) != (got.ID == "queued-screen") || run != nil && (run.RunID != got.RunID || run.UnknownCost == "") {
			t.Errorf("%s's run = %+v", expected.Title, run)
		}
		got.RunID, got.Since, got.Run, expected.Since = "", nil, nil, nil
		if got != expected {
			t.Errorf("document %d = %+v, want %+v", at, got, expected)
		}
	}

	// A document waiting to start and one held after returned runs are listed
	// with what each waits for, and either unread is said.
	standing.DocumentsWaitingForSlot = []DocumentSlotWait{{RunID: "run-w", DocumentID: "waiting-screen", Title: "Waiting screen", Since: moment.Add(-3 * time.Hour)}}
	standing.DocumentsHeld = []DocumentReturnsWait{{Document: "held-screen", Why: "the last review asked for more", Since: moment.Add(-4 * time.Hour)}}
	standing.DocumentsHeldProblem = "a conversation could not be read"
	documents, problem = placer.readPublishing()
	if len(documents) != 7 || documents[0].Title != "held-screen" || documents[0].Step != "Held for the development manager: the last review asked for more" ||
		documents[1].Title != "Waiting screen" || documents[1].Step != "Waiting to start: a document landing to free" || documents[1].NoPage == "" || problem != "a conversation could not be read" {
		t.Errorf("documents not started = %+v, problem %q", documents, problem)
	}
	standing.DocumentsWaitingForSlot, standing.DocumentsHeld, standing.DocumentsHeldProblem = nil, nil, ""

	// A queue that could not be read may hold one more, and the list says so.
	standing.MergeQueues, standing.MergeQueuesProblem = nil, "the merge queue could not be read"
	if documents, problem = placer.readPublishing(); len(documents) != 4 || !strings.Contains(problem, "merge queue") {
		t.Errorf("with the queue unread: %d documents, problem %q", len(documents), problem)
	}
}
