package readmodel

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backlog"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// placedRun is a run of an item with a valid identifier, ended or not.
func placedRun(number int, item string, status runstate.Status, phase runstate.Phase) runstate.State {
	run := runstate.State{RunID: fmt.Sprintf("run-%032x", number), WorkItemID: item, Status: status, Phase: phase,
		StartedAt: moment.Add(-3 * time.Hour), UpdatedAt: moment.Add(-2 * time.Hour)}
	if status.Terminal() {
		ended := moment.Add(-2 * time.Hour)
		run.CompletedAt = &ended
		run.Branch, run.WorktreePath = "yoyodyne/"+item, "/state/"+item
		if status == runstate.StatusFailed {
			run.Blocker = "a check still failed after every permitted attempt"
		}
	}
	return run
}

func approvedRun(run runstate.State) runstate.State {
	run.ReviewDecision, run.ReviewSessionID = runstate.ReviewApprove, "review-1"
	return run
}

// placingSources is a harness holding the items and runs given.
func placingSources(items map[string][]beads.WorkItem, runs ...runstate.State) Sources {
	sources := quietSources()
	tracker := fakeTracker{byStatus: items}
	for _, item := range items["open"] {
		if len(item.Dependencies) == 0 {
			tracker.ready = append(tracker.ready, item)
		}
	}
	sources.Tracker = statusTracker{tracker}
	var going []runstate.State
	for _, run := range runs {
		if run.Status.InFlight() {
			going = append(going, run)
		}
	}
	sources.Runs = &outlinedRuns{latestRuns: latestRuns{fakeRuns: fakeRuns{incomplete: going, recorded: runs, prices: map[string]runstate.ItemPrice{}},
		latest: latestPerItem(runs, func(run runstate.State) bool { return run.WorkItemID != "" })}}
	sources.Stoppages = fakeStoppages{runs: runs}
	sources.Decisions = recordedDecisions{}
	sources.Remains = survivingExcept{}
	return sources
}

// outlinedRuns answers the outline of each run and one run's record as the
// store does, and notes which records it was asked for.
type outlinedRuns struct {
	latestRuns
	unreadable map[string]string
	mu         sync.Mutex
	read       []string
}

func (o *outlinedRuns) RunOutlines() ([]runstate.RunOutline, error) {
	var outlines []runstate.RunOutline
	for _, at := range runstate.NewestFirstOrder(o.recorded) {
		run := o.recorded[at]
		outline := runstate.RunOutline{RunID: run.RunID, WorkItemID: run.WorkItemID, StartedAt: run.StartedAt, Unreadable: o.unreadable[run.RunID]}
		outline.LandedAt, outline.Landed = run.RecordedLanding()
		if run.Document != nil {
			outline.Answers = run.Document.AnsweredItems()
		}
		outlines = append(outlines, outline)
	}
	return outlines, nil
}

func (o *outlinedRuns) Read(runID string) (runstate.State, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.read = append(o.read, runID)
	for _, run := range o.recorded {
		if run.RunID == runID {
			return run, nil
		}
	}
	return runstate.State{}, errors.New("no such run")
}

func placedRows(t *testing.T, sources Sources) (*WorkItemList, map[string]WorkItemRow) {
	t.Helper()
	list := ReadStanding(context.Background(), sources).WorkItems
	if list == nil || list.Problem != "" {
		t.Fatalf("the work items were not placed: %+v", list)
	}
	rows := map[string]WorkItemRow{}
	for _, row := range list.Items {
		rows[row.ID] = row
	}
	return list, rows
}

func waiting(class runstate.PassedOverClass, reason string) *beads.SchedulingWait {
	return &beads.SchedulingWait{Class: string(class), Reason: reason, FirstPassedOver: moment.Add(-2 * time.Hour), ReasonSince: moment.Add(-time.Hour)}
}

// everyState is a tracker with an item in most details, and what each row is to
// say: its state, its detail, its bars and its step in words.
func everyState() (Sources, map[string]WorkItemRow) {
	going := func(number int, item string, phase runstate.Phase) runstate.State {
		return placedRun(number, item, runstate.StatusRunning, phase)
	}
	stopped := func(number int, item string) runstate.State {
		return placedRun(number, item, runstate.StatusFailed, runstate.PhaseChecking)
	}
	github, answered := going(3, "ex-github", runstate.PhaseChecking), going(4, "ex-answered", runstate.PhaseChecking)
	github.CIWait = &runstate.CIWait{Commit: strings.Repeat("a", 40), Required: []string{"test"}, PushedAt: moment.Add(-30 * time.Minute)}
	wait := *github.CIWait
	wait.Decided = &runstate.CIWaitDecision{At: moment.Add(-10 * time.Minute), Says: "one required check failed on the commit pushed"}
	answered.CIWait = &wait
	answered.ContinuationWait = &runstate.ContinuationWait{Why: "no developer slot is free", Since: moment.Add(-9 * time.Minute)}
	repair := going(5, "ex-repair", runstate.PhaseDeveloping)
	repair.RepairAttempts = 2
	paused := going(6, "ex-paused", runstate.PhaseDeveloping)
	paused.DependencyPause = &runstate.DependencyPause{Blockers: []string{"ex-ready"}}
	queued := approvedRun(placedRun(8, "ex-queued", runstate.StatusSucceeded, runstate.PhaseIntegrating))
	queued.MergeQueue = &runstate.MergeQueueAdmissionRecord{EntryID: "mqe-1", AdmittedAt: moment.Add(-20 * time.Minute)}
	raise := placedRun(12, "ex-raised", runstate.StatusSucceeded, runstate.PhaseComplete)
	raise.LandingOutcome, raise.LandingReason = runstate.LandingEscalate, "the criterion contradicts itself"
	asks := placedRun(13, "ex-asks-design", runstate.StatusSucceeded, runstate.PhaseComplete)
	asks.LandingOutcome, asks.LandingReason = runstate.LandingNeedsDesign, "which of two screens is meant"
	merged := placedRun(20, "ex-merged", runstate.StatusSucceeded, runstate.PhaseComplete)
	merged.PullRequest = &runstate.PullRequest{Merged: true, Number: 7}
	part := placedRun(21, "ex-part-landed", runstate.StatusSucceeded, runstate.PhaseComplete)
	part.PullRequest = &runstate.PullRequest{Merged: true, Number: 8}
	part.LandingOutcome = runstate.LandingEvidence

	on := func(id, blocker string) beads.WorkItem {
		return beads.WorkItem{ID: id, Title: "Item " + id, Dependencies: []beads.Dependency{{ID: blocker, IssueID: id, Type: "blocks", Status: "open"}}}
	}
	plain := func(id string) beads.WorkItem {
		return beads.WorkItem{ID: id, Title: "Item " + id, CreatedAt: moment.Add(-48 * time.Hour)}
	}
	parked := func(id, why string) beads.WorkItem {
		item := plain(id)
		item.Parking, item.ParkedAt = domain.WorkItemParking(why), moment.Add(-time.Hour)
		return item
	}
	kept := func(id string, wait *beads.SchedulingWait) beads.WorkItem {
		item := plain(id)
		item.SchedulingWait = wait
		return item
	}
	labelled := func(id string) beads.WorkItem {
		item := plain(id)
		item.Labels = []string{domain.NeedsDesignLabel}
		return item
	}
	conversation := plain("ex-conversation")
	conversation.Executor = "conversation:architect"
	piece := plain("ex-split.1")
	piece.Parent = "ex-split"
	undecidedPiece := plain("ex-undecided.1")
	undecidedPiece.Parent = "ex-undecided"
	sources := placingSources(map[string][]beads.WorkItem{
		"open": {plain("ex-ready"), kept("ex-files", waiting(runstate.PassedOverSequencedBehindWork, "it changes the same files as ex-repair, which is under way")),
			kept("ex-other-slot", waiting(runstate.PassedOverLeftForAnotherSlot, "the free slot prefers another label")),
			kept("ex-outside", waiting(runstate.PassedOverOutsideNamedEpics, "it is in none of the open epics")),
			kept("ex-elsewhere", waiting(runstate.PassedOverPrerequisiteUnmet, "the folder it names is not there")),
			on("ex-after", "ex-ready"), parked("ex-parked", "until the new year"), parked("ex-parked-stop", "until the new year"), parked("ex-part-landed", "the rest waits"),
			parked("ex-raised", runstate.RaiseParking(raise.RunID, "the criterion contradicts itself")),
			labelled("ex-design"), labelled("ex-asks-design"), conversation, piece, undecidedPiece},
		"blocked": {plain("ex-stopped"), plain("ex-stopped-approved"), plain("ex-decided"), plain("ex-waits"), plain("ex-split"), plain("ex-undecided")},
		"in_progress": {plain("ex-github"), plain("ex-answered"), plain("ex-repair"), plain("ex-paused"), plain("ex-developing"), plain("ex-review"),
			plain("ex-landing"), plain("ex-queued"), plain("ex-nobody")},
		"closed": {plain("ex-merged"), plain("ex-retired")},
	}, github, answered, repair, paused, going(7, "ex-developing", runstate.PhaseDeveloping), going(9, "ex-review", runstate.PhaseReviewing),
		approvedRun(going(10, "ex-landing", runstate.PhaseIntegrating)), queued, raise, asks, merged, part,
		stopped(14, "ex-parked-stop"), stopped(15, "ex-stopped"), approvedRun(placedRun(16, "ex-stopped-approved", runstate.StatusFailed, runstate.PhaseReviewing)),
		stopped(17, "ex-decided"), stopped(18, "ex-waits"), stopped(19, "ex-split"), stopped(22, "ex-undecided"))
	sources.Capacity = 20
	decide := func(item string, number int, decision, waitsOn string) runstate.TriageCounters {
		run := fmt.Sprintf("run-%032x", number)
		return runstate.TriageCounters{WorkItemID: item, Reruns: 1, Decisions: []runstate.TriageDecision{{Decision: decision, RunID: run, Reason: "because",
			DecidedBy: "development-manager", Conversation: "chat-dm", Turn: 1, DecidedAt: moment.Add(-time.Hour), WaitsOn: waitsOn}}}
	}
	sources.Decisions = recordedDecisions{
		"ex-decided": decide("ex-decided", 17, runstate.TriageDecisionRerun, ""),
		"ex-waits":   decide("ex-waits", 18, runstate.TriageDecisionWait, "ex-ready"),
		"ex-split":   decide("ex-split", 19, runstate.TriageDecisionRescope, ""),
	}
	row := func(state WorkItemStateKey, detail WorkItemDetailKey, step int, says string) WorkItemRow {
		return WorkItemRow{State: state, Detail: detail, Step: step, StepSays: says}
	}
	return sources, map[string]WorkItemRow{
		"ex-ready":       row(WorkItemReady, DetailNotStarting, 2, "Step 2 of 5"),
		"ex-split.1":     row(WorkItemReady, DetailNotStarting, 2, "Step 2 of 5"),
		"ex-undecided.1": row(WorkItemReady, DetailNotStarting, 2, "Step 2 of 5"),
		"ex-files":       row(WorkItemReady, DetailSameFiles, 2, "Step 2 of 5"),
		"ex-other-slot":  row(WorkItemReady, DetailTriedAgain, 2, "Step 2 of 5"),
		"ex-outside":     row(WorkItemHeldBack, DetailOutsideEpics, 1, "Step 1 of 5"),
		"ex-elsewhere":   row(WorkItemHeldBack, DetailElsewhere, 1, "Step 1 of 5"),
		"ex-after":       row(WorkItemHeldBack, DetailComesAfter, 1, "Step 1 of 5"),
		"ex-parked":      row(WorkItemHeldBack, DetailParked, 1, "Step 1 of 5"),
		// Held back after a run that stopped keeps that run's step.
		"ex-parked-stop": row(WorkItemHeldBack, DetailParked, 3, "Held at step 3 of 5"),
		"ex-split":       row(WorkItemHeldBack, DetailCovered, 3, "Held at step 3 of 5"),
		// A change that landed without finishing its item leaves it at step 1.
		"ex-part-landed":  row(WorkItemHeldBack, DetailParked, 1, "Step 1 of 5"),
		"ex-design":       row(WorkItemHeldBack, DetailNeedsDesign, 1, "Step 1 of 5"),
		"ex-conversation": row(WorkItemHeldBack, DetailConversation, 1, "Step 1 of 5"),
		"ex-github":       row(WorkItemWorkedOn, DetailChecksGitHub, 3, "Step 3 of 5"),
		"ex-answered":     row(WorkItemWorkedOn, DetailAnswered, 3, "Step 3 of 5"),
		"ex-repair":       row(WorkItemWorkedOn, DetailRepair, 3, "Step 3 of 5"),
		"ex-paused":       row(WorkItemWorkedOn, DetailPaused, 3, "Step 3 of 5"),
		"ex-developing":   row(WorkItemWorkedOn, DetailDeveloping, 3, "Step 3 of 5"),
		"ex-review":       row(WorkItemWorkedOn, DetailInReview, 3, "Step 3 of 5"),
		"ex-landing":      row(WorkItemApproved, DetailLanding, 4, "Step 4 of 5"),
		"ex-queued":       row(WorkItemApproved, DetailInQueue, 4, "Step 4 of 5"),
		"ex-raised":       row(WorkItemStopped, DetailCannotBeMet, 3, "Stopped at step 3 of 5"),
		"ex-asks-design":  row(WorkItemStopped, DetailDesignFirst, 3, "Stopped at step 3 of 5"),
		"ex-stopped":      row(WorkItemStopped, DetailNeedsDecision, 3, "Stopped at step 3 of 5"),
		// An undecided stop stays stopped however many pieces are open.
		"ex-undecided":        row(WorkItemStopped, DetailNeedsDecision, 3, "Stopped at step 3 of 5"),
		"ex-stopped-approved": row(WorkItemStopped, DetailNeedsDecision, 4, "Stopped at step 4 of 5"),
		"ex-decided":          row(WorkItemStopped, DetailDecided, 3, "Stopped at step 3 of 5"),
		"ex-waits":            row(WorkItemStopped, DetailWaitsDecided, 3, "Stopped at step 3 of 5"),
		"ex-nobody":           row(WorkItemWorkedOn, DetailByHand, 0, "Step not known"),
		"ex-merged":           row(WorkItemMerged, DetailMerged, 5, "Step 5 of 5"),
		"ex-retired":          row(WorkItemNotMerged, DetailNotMerged, 0, ""),
	}
}

func TestEveryWorkItemIsInExactlyOneState(t *testing.T) {
	t.Parallel()
	sources, want := everyState()
	list, rows := placedRows(t, sources)

	for id, expected := range want {
		row, listed := rows[id]
		if !listed {
			t.Errorf("%s is not listed", id)
			continue
		}
		if row.State != expected.State || row.Detail != expected.Detail || row.Step != expected.Step || row.StepSays != expected.StepSays {
			t.Errorf("%s = %s/%s, %d bars, %q; want %s/%s, %d, %q (it says %q)", id, row.State, row.Detail, row.Step, row.StepSays,
				expected.State, expected.Detail, expected.Step, expected.StepSays, row.Says)
		}
		if row.Mover == "" && row.After == nil {
			t.Errorf("%s names nobody who moves it next", id)
		}
	}
	if len(rows) != len(want) || len(list.Items) != len(want) || list.Total != len(want) {
		t.Fatalf("%d rows for %d items, total %d, want %d", len(list.Items), len(rows), list.Total, len(want))
	}
	states, details := 0, 0
	for _, state := range list.States {
		states += state.Count
		for _, detail := range state.Details {
			details += detail.Count
		}
	}
	priorities := 0
	for _, priority := range list.Priorities {
		priorities += priority.Count
	}
	if states != list.Total || details != list.Total || priorities != list.Total {
		t.Fatalf("the counts add up to %d by state, %d by detail and %d by priority, want %d", states, details, priorities, list.Total)
	}
	if unfinished := list.Unfinished(); len(unfinished.Items) != list.Total-2 || unfinished.WithFinished || unfinished.Total != list.Total {
		t.Fatalf("the first answer sends %d rows of %d", len(unfinished.Items), unfinished.Total)
	}
}

// Each state and detail is listed once, and the first setting hides what the
// operator asked to have hidden.
func TestTheFirstSettingShowsOnlyWorkUnderWayStoppedApprovedOrUnreadable(t *testing.T) {
	t.Parallel()
	seen := map[WorkItemDetailKey]bool{}
	for _, state := range WorkItemStates() {
		for _, detail := range state.Details {
			if seen[detail.Key] {
				t.Errorf("%s is listed twice", detail.Key)
			}
			seen[detail.Key] = true
			hidden := (state.Number == 1 && detail.Key != DetailUnreadable) || state.Number == 2 || state.Number == 6 || state.Number == 0
			if detail.Hidden != hidden {
				t.Errorf("%s/%s hidden at first = %v, want %v", state.Key, detail.Key, detail.Hidden, hidden)
			}
			if detail.Name == "" || detail.Says == "" || state.Says == "" {
				t.Errorf("%s/%s has no words", state.Key, detail.Key)
			}
		}
	}
	if steps := WorkItemSteps(); len(steps) != 5 || steps[4].Number != 5 {
		t.Fatalf("steps = %+v", steps)
	}
}

// GitHub moves a change it is still checking, and the harness one it has
// answered about, which the row says in the record's words with why nothing has
// carried it on.
func TestAChangeGitHubHasAnsweredAboutIsTheHarnesssToMove(t *testing.T) {
	t.Parallel()
	sources, _ := everyState()
	_, rows := placedRows(t, sources)
	if row := rows["ex-github"]; row.Mover != "GitHub" || row.Since == nil || !row.Since.Equal(moment.Add(-30*time.Minute)) {
		t.Errorf("a change at GitHub's checks = %+v", row)
	}
	row := rows["ex-answered"]
	if row.Mover != "The harness" || row.Since == nil || !row.Since.Equal(moment.Add(-10*time.Minute)) {
		t.Errorf("a change GitHub answered about = %+v, want the harness to move it since the answer was read", row)
	}
	for _, want := range []string{"one required check failed", "not continued since", "no developer slot is free"} {
		if !strings.Contains(row.Says, want) {
			t.Errorf("the row says %q, want %q in it", row.Says, want)
		}
	}
}

func TestARowSaysWhySinceWhenAndWhoMovesIt(t *testing.T) {
	t.Parallel()
	sources, _ := everyState()
	_, rows := placedRows(t, sources)
	for id, want := range map[string]WorkItemRow{
		"ex-ready":   {Mover: "The harness", Says: noReasonOnRecord},
		"ex-parked":  {Mover: "The Lead Product Manager", Says: "until the new year"},
		"ex-design":  {Mover: "The architect"},
		"ex-stopped": {Mover: "The development manager decides", Says: wordsByKind[runstate.StopUnknown].asks},
		"ex-merged":  {Mover: "Nobody"},
	} {
		row := rows[id]
		if row.Mover != want.Mover || want.Says != "" && row.Says != want.Says {
			t.Errorf("%s = mover %q, says %q; want %q, %q", id, row.Mover, row.Says, want.Mover, want.Says)
		}
	}
	// A moment nothing recorded is absent, and the filing time stays apart.
	if row := rows["ex-ready"]; row.Since != nil || row.Filed == nil {
		t.Errorf("a ready item with no recorded moment = %+v", row)
	}
	if row := rows["ex-files"]; row.Since == nil || row.After == nil || row.After.ID != "ex-repair" || !strings.Contains(row.Says, "same files") {
		t.Errorf("a ready item with a kept reason = %+v", row)
	}
	if row := rows["ex-after"]; row.After == nil || row.After.Title != "Item ex-ready" {
		t.Errorf("an item that comes after another = %+v", row)
	}
	if row := rows["ex-waits"]; row.After == nil || row.After.ID != "ex-ready" || row.Since == nil || !row.Since.Equal(moment.Add(-time.Hour)) {
		t.Errorf("a stop waiting on other work = %+v, want it since the decision", row)
	}
}

// Merged is read from records: the wording of a close reason changes no item's
// state, and each kind of landing on record counts.
func TestMergedComesFromRecordsAndNeverFromACloseReason(t *testing.T) {
	t.Parallel()
	place := func(reason string) map[string]WorkItemRow {
		sources, _ := everyState()
		tracker := sources.Tracker.(statusTracker)
		for at := range tracker.byStatus["closed"] {
			tracker.byStatus["closed"][at].CloseReason = reason
		}
		_, rows := placedRows(t, sources)
		return rows
	}
	plain := place("")
	for _, reason := range []string{"Merged as pull request 12", "retired: not wanted", "integrated and landed on main"} {
		if rows := place(reason); !reflect.DeepEqual(rows, plain) {
			t.Errorf("the close reason %q changed a row", reason)
		}
	}

	direct := placedRun(1, "a", runstate.StatusSucceeded, runstate.PhaseComplete)
	direct.Integration = &runstate.Integration{TargetBranch: "main"}
	person := placedRun(2, "a", runstate.StatusSucceeded, runstate.PhaseComplete)
	at := moment.Add(-time.Minute)
	person.PersonMerge = &runstate.PersonMerge{MergedAt: &at}
	document := placedRun(3, "", runstate.StatusSucceeded, runstate.PhaseComplete)
	document.Integration = &runstate.Integration{TargetBranch: "main"}
	document.Document = &runstate.DocumentPublication{Answers: []string{"a"}}
	unlanded := placedRun(4, "a", runstate.StatusFailed, runstate.PhaseReviewing)
	for name, test := range map[string]struct {
		run  runstate.State
		want WorkItemStateKey
	}{"merged with no pull request": {direct, WorkItemMerged}, "merged by a person": {person, WorkItemMerged},
		"a document that answers it": {document, WorkItemMerged}, "a run that stopped": {unlanded, WorkItemNotMerged}} {
		sources := placingSources(map[string][]beads.WorkItem{"closed": {{ID: "a", Title: "A"}}}, test.run)
		if _, rows := placedRows(t, sources); rows["a"].State != test.want {
			t.Errorf("%s: %s, want %s", name, rows["a"].State, test.want)
		}
	}
}

// The queue's own record is what says an approved change is landing or was
// handed back, and that one landed.
func TestAMergeQueuesRecordPlacesItsChanges(t *testing.T) {
	t.Parallel()
	queued := func(number int, item string) runstate.State {
		run := approvedRun(placedRun(number, item, runstate.StatusSucceeded, runstate.PhaseIntegrating))
		run.MergeQueue = &runstate.MergeQueueAdmissionRecord{EntryID: "mqe-" + item, AdmittedAt: moment.Add(-time.Hour)}
		return run
	}
	runs := []runstate.State{queued(1, "landing"), queued(2, "back"), queued(3, "landed")}
	since, landed := moment.Add(-5*time.Minute), moment.Add(-4*time.Minute)
	standing := &Standing{ObservedAt: moment, MergeQueues: []MergeQueueStanding{{
		Entries: []QueueEntryStanding{
			{RunID: runs[0].RunID, State: QueueEntryVerifying, Step: "under independent review", StepSince: &since},
			{RunID: runs[1].RunID, State: QueueEntryHandedBack, Step: "handed back for repair", StepSince: &since}},
		landedRuns: map[string]time.Time{runs[2].RunID: landed}}}}
	sources := placingSources(nil, runs...)
	list := readWorkItemList(context.Background(), sources, standing, &queuePlaces{holds: backlog.ReadHolds(nil)}, EpicScope{},
		[]beads.WorkItem{{ID: "landing", Status: "in_progress"}, {ID: "back", Status: "in_progress"}, {ID: "landed", Status: "closed"}}, nil)
	want := map[string]WorkItemDetailKey{"landing": DetailLanding, "back": DetailHandedBack, "landed": DetailMerged}
	for _, row := range list.Items {
		if row.Detail != want[row.ID] || row.Since == nil {
			t.Errorf("%s = %+v, want %s with its time", row.ID, row, want[row.ID])
		}
	}
	if len(list.Items) != len(want) {
		t.Fatalf("placed %d items: %+v", len(list.Items), list)
	}
}

// A record that cannot be read leaves its items listed as ones that cannot be
// read, with the reason; a tracker that cannot be read places nothing and says
// so, so that no surface shows an empty list as the answer.
func TestWhatCannotBeReadIsSaidAndNeverLeftOut(t *testing.T) {
	t.Parallel()
	sources, want := everyState()
	stoppages := sources.Stoppages.(fakeStoppages)
	stoppages.fail = errors.New("the record of ex-stopped is not JSON")
	sources.Stoppages = stoppages
	list, rows := placedRows(t, sources)
	if len(rows) != len(want) || list.Total != len(want) {
		t.Fatalf("%d of %d items are listed", len(rows), len(want))
	}
	if row := rows["ex-ready"]; row.Detail != DetailUnreadable || row.StepSays != "Step not known" || row.Step != 0 || !strings.Contains(row.Says, "is not JSON") {
		t.Errorf("an item no test can place = %+v", row)
	}
	if row := rows["ex-developing"]; row.Detail != DetailDeveloping {
		t.Errorf("an item a run carries = %+v, want it placed all the same", row)
	}

	sources, _ = everyState()
	sources.Tracker = statusTracker{fakeTracker{fail: errors.New("the tracker is locked")}}
	if list := ReadStanding(context.Background(), sources).WorkItems; list == nil || !strings.Contains(list.Problem, "the tracker is locked") || len(list.Items) != 0 {
		t.Fatalf("with no tracker the list = %+v, want its problem said", list)
	}
}

// A run's record is read only for an unfinished item, so a reading costs what
// the unfinished work does however long the history; and an item whose latest
// run will not read says so rather than being placed by an older one.
func TestOnlyUnfinishedItemsHaveTheirRunsRead(t *testing.T) {
	t.Parallel()
	older, latest := placedRun(1, "open", runstate.StatusFailed, runstate.PhaseChecking), placedRun(2, "open", runstate.StatusFailed, runstate.PhaseChecking)
	latest.StartedAt = older.StartedAt.Add(time.Minute)
	merged := placedRun(3, "closed", runstate.StatusSucceeded, runstate.PhaseComplete)
	merged.PullRequest = &runstate.PullRequest{Merged: true, Number: 7}
	sources := placingSources(map[string][]beads.WorkItem{"open": {{ID: "open", Title: "Open"}}, "closed": {{ID: "closed", Title: "Closed"}}}, older, latest, merged)
	runs := sources.Runs.(*outlinedRuns)
	_, rows := placedRows(t, sources)
	if rows["closed"].State != WorkItemMerged || slices.Contains(runs.read, merged.RunID) {
		t.Errorf("the closed item is %s, and the records read were %v; want it merged from the outline alone", rows["closed"].State, runs.read)
	}
	if count := len(runs.read); count == 0 || count > 2 {
		t.Errorf("%d records were read for one unfinished item: %v", count, runs.read)
	}
	runs.unreadable = map[string]string{latest.RunID: "unexpected EOF"}
	if _, rows = placedRows(t, sources); rows["open"].Detail != DetailUnreadable || !strings.Contains(rows["open"].Says, "unexpected EOF") {
		t.Errorf("an item whose latest run will not read = %+v", rows["open"])
	}
}

// What stops every new start is said on a ready item ahead of the scheduler's
// older reason for it, and a full machine is said as no free slot.
func TestAReadyItemSaysWhatStopsEveryStart(t *testing.T) {
	t.Parallel()
	sources, _ := everyState()
	sources.OperatorHolds = fakeOperatorHolds{hold: runstate.OperatorHold{HeldAt: moment.Add(-time.Hour)}, held: true}
	_, rows := placedRows(t, sources)
	for _, id := range []string{"ex-ready", "ex-other-slot"} {
		if row := rows[id]; row.Detail != DetailStartsHeld || row.Since == nil || row.Mover == "" {
			t.Errorf("%s under a hold = %+v", id, row)
		}
	}
	full := placingSources(map[string][]beads.WorkItem{"open": {{ID: "next", Title: "Next"}}, "in_progress": {{ID: "going", Title: "Going"}}},
		placedRun(1, "going", runstate.StatusRunning, runstate.PhaseDeveloping))
	full.Capacity = 1
	if _, rows := placedRows(t, full); rows["next"].Detail != DetailNoSlot {
		t.Errorf("with every slot taken the next item = %+v", rows["next"])
	}
}

// thousandsOfItems is 5,000 items, 500 of them unfinished, with titles as long
// as the longest real ones and a reason kept on each unfinished one.
func thousandsOfItems() (every, unfinished []beads.WorkItem) {
	for number := range 5000 {
		item := beads.WorkItem{ID: fmt.Sprintf("example-ab%d.%d", number, number%9), Priority: number % 5, CreatedAt: moment.Add(-time.Duration(number) * time.Minute),
			Title: strings.TrimSpace(strings.Repeat("a title of ordinary words ", 9))}
		item.Status = "closed"
		if number < 500 {
			item.Status = "open"
			item.SchedulingWait = waiting(runstate.PassedOverLeftForAnotherSlot, strings.Repeat("the scheduler's own account of it ", 12))
		}
		if every = append(every, item); number < 500 {
			unfinished = append(unfinished, item)
		}
	}
	return every, unfinished
}

func TestThousandsOfItemsFitTheFirstAnswerFromOneListing(t *testing.T) {
	t.Parallel()
	sources := placingSources(nil)
	every, unfinished := thousandsOfItems()
	tracker := newCountingTracker(every, unfinished)
	sources.Tracker = tracker
	list, _ := placedRows(t, sources)
	body, err := json.Marshal(list.Unfinished())
	if err != nil {
		t.Fatal(err)
	}
	if len(body) > 512<<10 {
		t.Errorf("the first answer is %d bytes, want at most 512 KiB", len(body))
	}
	if len(list.Unfinished().Items) != 500 || list.Total != 5000 {
		t.Errorf("%d rows of %d", len(list.Unfinished().Items), list.Total)
	}
	if len(tracker.listings) != 1 || tracker.readies != 1 {
		t.Errorf("the tracker was listed %d times and asked what is ready %d times, want once each, as a standing asks", len(tracker.listings), tracker.readies)
	}

	// Placing the items asks nothing further: not the tracker, and not Git or
	// the forge, which it is given no way to reach.
	standing := ReadStanding(context.Background(), sources)
	asked := newCountingTracker(nil, nil)
	alone := Sources{Tracker: asked, Runs: sources.Runs, Remains: askedNothing{t}}
	placed := readWorkItemList(context.Background(), alone, &standing, &queuePlaces{holds: backlog.ReadHolds(nil)}, EpicScope{}, every, nil)
	if placed.Total != 5000 || len(asked.listings) != 0 || asked.readies != 0 {
		t.Errorf("placing %d items listed the tracker %d times and asked it %d times", placed.Total, len(asked.listings), asked.readies)
	}
}

// askedNothing is a repository that fails the test when anything is asked of it.
type askedNothing struct{ t *testing.T }

func (a askedNothing) Survives(context.Context, gitworktree.Worktree) (gitworktree.Survival, error) {
	a.t.Error("placing the items asked Git about a run's change")
	return gitworktree.Survival{}, nil
}
