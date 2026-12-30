package readmodel

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Every kind of stop asks a question, names who decides, and offers at least
// two choices with what follows from each. A kind added to the run records
// fails here until its words are written in wordsByKind.
func TestEveryKindOfStopHasItsQuestion(t *testing.T) {
	t.Parallel()
	for _, kind := range decisionKinds() {
		decision := decisionOf(kind, ownership.MoverDevelopmentManager, "", moment)
		if _, written := wordsByKind[kind]; !written || decision.ChoicesSay != "" {
			t.Errorf("%s has no words written for it", kind)
			continue
		}
		if decision.Decider != "The development manager decides" || !strings.HasSuffix(decision.Asks, "?") || decision.Happened == "" || decision.Since == nil {
			t.Errorf("%s = %+v, want who decides, a question, what happened and since when", kind, decision)
		}
		if len(decision.Asks) > maxRowSaysBytes || strings.Count(decision.Asks, ". ")+1 > 2 {
			t.Errorf("%s asks %q, which is more than two sentences or does not fit on a row", kind, decision.Asks)
		}
		if len(decision.Choices) < 2 {
			t.Errorf("%s offers %d choices, want at least two", kind, len(decision.Choices))
		}
		for _, choice := range decision.Choices {
			if choice.Name == "" || choice.Follows == "" {
				t.Errorf("%s offers %+v with nothing said to follow", kind, choice)
			}
		}
	}
	if len(wordsByKind) != len(decisionKinds()) {
		t.Errorf("words are written for %d kinds, and there are %d", len(wordsByKind), len(decisionKinds()))
	}
	unwritten := decisionOf("a-new-kind", ownership.MoverDevelopmentManager, "it hit a wall", time.Time{})
	if !strings.Contains(unwritten.Happened, "a-new-kind") || !strings.Contains(unwritten.Happened, "it hit a wall") || unwritten.ChoicesSay != "The choices are not recorded." || unwritten.Since != nil {
		t.Errorf("a kind with no words = %+v, want what is known and that the choices are not recorded", unwritten)
	}
	theirs := ownership.Resolve(ownership.KindOperatorAction, ownership.Record{Reason: ownership.OperatorCredential}).Owner
	if decision := decisionOf(runstate.StopChecks, theirs, "", moment); decision.Decider != "You decide" {
		t.Errorf("a decision of the operator's names %q", decision.Decider)
	}
}

// markedInProgress is an item under way in the tracker, with whose name it is under.
func markedInProgress(id string) beads.WorkItem {
	return beads.WorkItem{ID: id, Title: "Item " + id, Assignee: "Ada", StartedAt: moment.Add(-72 * time.Hour)}
}

// statusLine is what `yoyo status` says of an item under a heading.
func statusLine(t *testing.T, rendered, heading, id string) string {
	t.Helper()
	_, under, found := strings.Cut(rendered, heading)
	for _, line := range strings.Split(under, "\n")[1:] {
		if !strings.HasPrefix(line, "  ") {
			break
		}
		if strings.Contains(strings.SplitN(line, " — ", 2)[0], id) {
			return line
		}
	}
	t.Fatalf("nothing under %q names %s (heading found: %v):\n%s", heading, id, found, rendered)
	return ""
}

// An item marked in progress is where its records put it, and the page and
// `yoyo status` say the same of it.
func TestAnItemMarkedInProgressIsPlacedAlikeOnThePageAndInStatus(t *testing.T) {
	t.Parallel()
	piece, deep := beads.WorkItem{ID: "ex-whole.1", Title: "The closed middle", Parent: "ex-whole"}, beads.WorkItem{ID: "ex-whole.1.1", Title: "The open end", Parent: "ex-whole.1"}
	ended := placedRun(1, "ex-ended", runstate.StatusCancelled, runstate.PhaseDeveloping)
	ended.StopClass, ended.Failure = runstate.StopChecks, "the unit tests failed"
	sources := placingSources(map[string][]beads.WorkItem{"open": {deep}, "closed": {piece},
		"in_progress": {markedInProgress("ex-whole"), markedInProgress("ex-hand"), markedInProgress("ex-ended"), markedInProgress("ex-going")}},
		ended, placedRun(2, "ex-going", runstate.StatusRunning, runstate.PhaseDeveloping))
	standing := ReadStanding(context.Background(), sources)
	list, rows := placedRows(t, sources)
	rendered := standing.Render()

	never := "Marked in progress, with no run on record (2 items):"
	whole := rows["ex-whole"]
	if whole.State != WorkItemHeldBack || whole.Detail != DetailCovered || whole.Says != "1 smaller piece still open" || whole.After == nil || whole.After.Title != "The open end" {
		t.Errorf("with an open piece = %+v, want it covered, with the count and the first by title", whole)
	}
	if line := statusLine(t, rendered, never, "ex-whole"); !strings.Contains(line, "Covered by its own smaller pieces: "+whole.Says) || !strings.Contains(line, "The open end") {
		t.Errorf("status says %q", line)
	}
	hand := rows["ex-hand"]
	if hand.State != WorkItemWorkedOn || hand.Detail != DetailByHand || hand.Mover != "Nobody" || hand.Since == nil || !hand.Since.Equal(moment.Add(-72*time.Hour)) {
		t.Errorf("with no open piece = %+v, want it marked as taken by hand since the mark", hand)
	}
	line := statusLine(t, rendered, never, "ex-hand")
	for _, want := range []string{"under the name Ada", "the harness has no run of it", "the mark clears when"} {
		if !strings.Contains(hand.Says, want) || !strings.Contains(line, want) {
			t.Errorf("the row says %q and status %q, want %q in both", hand.Says, line, want)
		}
	}
	if unrecorded := markedByHandSays("", time.Time{}); !strings.Contains(unrecorded, "under no name, since when is not recorded") {
		t.Errorf("a mark with nothing recorded says %q", unrecorded)
	}
	stopped, decision := rows["ex-ended"], list.Decisions["ex-ended"]
	if stopped.State != WorkItemStopped || stopped.Detail != DetailNeedsDecision || stopped.Says != wordsByKind[runstate.StopChecks].asks || stopped.Mover != decision.Decider {
		t.Errorf("with a run that ended = %+v, want the question for its stop", stopped)
	}
	if !strings.Contains(decision.Happened, "the unit tests failed") || decision.Since == nil {
		t.Errorf("its decision = %+v, want the record's account and since when", decision)
	}
	if !strings.Contains(rendered, decision.Says()) {
		t.Errorf("status does not say %q:\n%s", decision.Says(), rendered)
	}
	if going := rows["ex-going"]; going.Detail != DetailDeveloping || strings.Contains(rendered, "ex-going — marked") || len(standing.Running) != 1 {
		t.Errorf("with a run in flight = %+v", going)
	}
	if _, asked := list.Decisions["ex-hand"]; asked || len(list.Decisions) != 1 {
		t.Errorf("%d decisions are owed, want the ended run's alone", len(list.Decisions))
	}
	for _, claim := range standing.ClaimedNoRun {
		if claim.RunID == "" && claim.Owner.Owner != ownership.MoverNobody {
			t.Errorf("%s waits on %s for its mark alone", claim.WorkItemID, claim.Owner.Owner)
		}
	}
	if standing.AwaitingDecision > 1 {
		t.Errorf("status counts %d decisions owed", standing.AwaitingDecision)
	}
}

// The item the project's work was filed under: ten open children, marked in
// progress, a name on it and never a run.
func TestAnItemTheWorkIsFiledUnderIsCoveredAndNeverStopped(t *testing.T) {
	t.Parallel()
	items := map[string][]beads.WorkItem{"in_progress": {markedInProgress("ex-ifd")}}
	for number := 1; number <= 10; number++ {
		items["open"] = append(items["open"], beads.WorkItem{ID: fmt.Sprintf("ex-ifd.%d", number), Title: fmt.Sprintf("Piece %d", number), Parent: "ex-ifd"})
	}
	sources := placingSources(items)
	_, rows := placedRows(t, sources)
	row := rows["ex-ifd"]
	if row.State != WorkItemHeldBack || row.Detail != DetailCovered || !strings.Contains(row.Says, "10 smaller pieces") || row.After == nil || row.After.Title != "Piece 1" {
		t.Errorf("it is placed %+v, want it covered by its ten open pieces", row)
	}
	line := statusLine(t, ReadStanding(context.Background(), sources).Render(), "Marked in progress, with no run on record (1 item):", "ex-ifd")
	for _, said := range []string{row.Says + row.StepSays + row.Mover, line} {
		if lower := strings.ToLower(said); strings.Contains(lower, "stop") || strings.Contains(lower, "decision") || strings.Contains(lower, "development manager") {
			t.Errorf("%q speaks of a stop nobody made", said)
		}
	}
}

// What holds an item is said whether or not it is also marked in progress, and
// the mark then is not.
func TestWhatHoldsAnItemIsSaidBeforeItsMark(t *testing.T) {
	t.Parallel()
	talk, parked, design, step, taken := markedInProgress("ex-talk"), markedInProgress("ex-parked"), markedInProgress("ex-design"), markedInProgress("ex-step"), markedInProgress("ex-step-taken")
	talk.Executor = "conversation:architect"
	parked.Parking = domain.WorkItemParking("until the new year")
	design.Labels = []string{domain.NeedsDesignLabel}
	step.Description = "human-gate: soak-reviewed — read a week of soak runs"
	taken.Description = step.Description
	sources := placingSources(map[string][]beads.WorkItem{"in_progress": {talk, parked, design, step, taken},
		"open": {{ID: "ex-talk.1", Title: "A piece", Parent: "ex-talk"}}})
	sources.Gates = fakeGates{discharged: map[string][]string{"ex-step-taken": {"soak-reviewed"}}}
	_, rows := placedRows(t, sources)
	rendered := ReadStanding(context.Background(), sources).Render()
	for id, want := range map[string]struct {
		detail WorkItemDetailKey
		mover  string
	}{"ex-talk": {DetailConversation, "The architect"}, "ex-parked": {DetailParked, "The Lead Product Manager"},
		"ex-design": {DetailNeedsDesign, "The architect"}, "ex-step": {DetailPersonStep, "The operator"}, "ex-step-taken": {DetailByHand, "Nobody"}} {
		row := rows[id]
		if row.Detail != want.detail || row.Mover != want.mover {
			t.Errorf("%s = %s moved by %q, want %s by %q", id, row.Detail, row.Mover, want.detail, want.mover)
		}
		if marked := strings.Contains(row.Says, "marked in progress"); marked != (want.detail == DetailByHand) {
			t.Errorf("%s says %q", id, row.Says)
		}
		line := statusLine(t, rendered, "Marked in progress, with no run on record", id)
		if want.detail != DetailByHand && (!strings.Contains(line, want.mover) || strings.Contains(line, "the mark clears")) {
			t.Errorf("status says %q of %s", line, id)
		}
	}
}

// Who holds an item marked in progress is said as its row says it, on its card
// and in `yoyo status <item>`, which read the same line: what holds it and who
// moves it, and the mark only where nothing else holds the item.
func TestTheHolderOfAMarkedItemIsSaidAsItsRowSaysIt(t *testing.T) {
	t.Parallel()
	talk, parked, design, step, taken, whole := markedInProgress("ex-talk"), markedInProgress("ex-parked"), markedInProgress("ex-design"), markedInProgress("ex-step"), markedInProgress("ex-taken"), markedInProgress("ex-whole")
	talk.Executor = "conversation:architect"
	parked.Parking = domain.WorkItemParking("until the new year")
	design.Labels = []string{domain.NeedsDesignLabel}
	step.Description = "human-gate: soak-reviewed — read a week of soak runs"
	taken.Description = step.Description
	marked := []beads.WorkItem{talk, parked, design, step, taken, whole}
	sources := placingSources(map[string][]beads.WorkItem{"in_progress": marked,
		"closed": {{ID: "ex-whole.1", Title: "A finished piece", Parent: "ex-whole", Status: "closed"}},
		"open":   {{ID: "ex-whole.1.1", Title: "The piece left", Parent: "ex-whole.1"}}})
	sources.Gates = fakeGates{discharged: map[string][]string{"ex-taken": {"soak-reviewed"}}}
	list, rows := placedRows(t, sources)
	read := func(item beads.WorkItem, items ItemLister) WorkItem {
		t.Helper()
		item.Status = "in_progress"
		card, err := ReadWorkItem(context.Background(), WorkItemSources{Tracker: &fakeItemTracker{items: map[string]beads.WorkItem{item.ID: item}},
			Items: items, Gates: sources.Gates, Runs: &fakeHistories{}, Now: func() time.Time { return moment }}, item.ID)
		if err != nil {
			t.Fatal(err)
		}
		list.OnCard(&card)
		return card
	}
	for _, item := range marked {
		card, row := read(item, sources.Tracker), rows[item.ID]
		says := card.HeldBy.Says
		if card.HeldBy.Kind != HeldByNobody || card.Placed == nil || card.Placed.Detail != row.Detail {
			t.Errorf("the card of %s is placed %+v and held by %+v, and its row says %s", item.ID, card.Placed, card.HeldBy, row.Detail)
		}
		if item.ID == "ex-taken" {
			if says != "nobody the harness knows of; "+row.Says || !strings.Contains(says, "under the name Ada") {
				t.Errorf("the item taken by hand is held by %q", says)
			}
			continue
		}
		mover := map[string]string{"ex-talk": "The architect", "ex-parked": "The Lead Product Manager", "ex-design": "The architect",
			"ex-step": "The operator", "ex-whole": "The piece left (ex-whole.1.1)"}[item.ID]
		if says != "nobody. "+list.stateSays(row) || !strings.HasSuffix(says, mover) || strings.Contains(says, "marked in progress") {
			t.Errorf("%s is held by %q, want its row's words %q, moved by %s, and nothing of the mark", item.ID, says, list.stateSays(row), mover)
		}
	}
	if says := read(whole, nil).HeldBy.Says; strings.Contains(says, "the mark clears") || !strings.Contains(says, "could not be read") {
		t.Errorf("an item whose pieces could not be listed is held by %q", says)
	}
}

// A decision the development manager passed on names who has it now, and a stop
// made because other work took the run's place asks about that.
func TestADecisionNamesWhoHasItNow(t *testing.T) {
	t.Parallel()
	decide := func(decision runstate.TriageDecision) (WorkItemRow, WorkItemDecision, Standing) {
		run := placedRun(1, "ex-a", runstate.StatusFailed, runstate.PhaseChecking)
		decision.RunID, decision.Reason, decision.DecidedBy, decision.Conversation, decision.Turn, decision.DecidedAt = run.RunID, "which of two is meant", "development-manager", "chat-dm", 1, moment.Add(-time.Hour)
		sources := placingSources(map[string][]beads.WorkItem{"blocked": {{ID: "ex-a", Title: "A"}}}, run)
		sources.Decisions = recordedDecisions{"ex-a": {WorkItemID: "ex-a", Decisions: []runstate.TriageDecision{decision}}}
		list, rows := placedRows(t, sources)
		return rows["ex-a"], list.Decisions["ex-a"], ReadStanding(context.Background(), sources)
	}
	for role, want := range map[domain.AgentRole]string{domain.RoleProductManager: "The Lead Product Manager decides", domain.RoleArchitect: "The architect decides"} {
		row, decision, standing := decide(runstate.TriageDecision{Decision: runstate.TriageDecisionEscalate, EscalatedTo: role})
		if row.Mover != want || row.Says != wordsByKind[decisionPassedOn].asks || !strings.Contains(decision.Happened, "which of two is meant") {
			t.Errorf("passed to %s = %+v, %+v", role, row, decision)
		}
		if rendered := standing.Render(); !strings.Contains(rendered, decision.Says()) {
			t.Errorf("status does not say %q:\n%s", decision.Says(), rendered)
		}
	}
	if row, _, _ := decide(runstate.TriageDecision{Decision: runstate.TriageDecisionEscalate}); row.Mover != "The development manager decides" {
		t.Errorf("an escalation giving no reason only the operator can act on names %q", row.Mover)
	}
	if row, decision, _ := decide(runstate.TriageDecision{Decision: runstate.TriageDecisionEscalate, OperatorReason: ownership.OperatorCredential}); row.Mover != "You decide" || decision.Decider != "You decide" {
		t.Errorf("an escalation to the operator names %q", row.Mover)
	}
}

// A change the merge queue handed back asks its question only while nobody has
// answered it: a decision already made says what it waits for, and one passed on
// names who has it.
func TestAHandedBackChangeAsksOnlyWhereADecisionIsOwed(t *testing.T) {
	t.Parallel()
	handedBackAt, decidedAt := moment.Add(-2*time.Hour), moment.Add(-time.Hour)
	decide := func(item beads.WorkItem, decision *runstate.TriageDecision, carryOut ...runstate.TriageCarryOut) (WorkItemRow, *WorkItemDecision, string) {
		t.Helper()
		run := approvedRun(placedRun(1, "ex-a", runstate.StatusSucceeded, runstate.PhaseIntegrating))
		run.MergeQueue = &runstate.MergeQueueAdmissionRecord{EntryID: "mqe-a", Order: 1, TargetBranch: "main", AdmittedAt: moment.Add(-3 * time.Hour)}
		item.ID, item.Title = "ex-a", "A"
		sources := placingSources(map[string][]beads.WorkItem{"blocked": {item}, "open": {{ID: "ex-other", Title: "The other work"}}}, run)
		sources.Stoppages = queueLandings{fakeStoppages: fakeStoppages{runs: []runstate.State{run}}, handbacks: map[uint64]runstate.MergeQueueHandback{
			1: {At: handedBackAt, Continuation: runstate.MergeQueueUnattributed, Reason: strings.Repeat("make test failed on the candidate; ", 12)}}}
		counters := runstate.TriageCounters{WorkItemID: "ex-a"}
		if decision != nil {
			decision.RunID, decision.Reason, decision.DecidedBy, decision.Conversation, decision.Turn, decision.DecidedAt = run.RunID, "the reason given", "development-manager", "chat-dm", 1, decidedAt
			counters.Decisions = []runstate.TriageDecision{*decision}
		}
		for at := range carryOut {
			carryOut[at].RunID, carryOut[at].DecidedAt = run.RunID, decidedAt
		}
		counters.CarryOuts = carryOut
		sources.Decisions = recordedDecisions{"ex-a": counters}
		list, rows := placedRows(t, sources)
		row := rows["ex-a"]
		if row.State != WorkItemApproved || row.Detail != DetailHandedBack || row.Since == nil || !row.Since.Equal(handedBackAt) {
			t.Errorf("it is placed %+v, want it approved and handed back since then", row)
		}
		rendered := ReadStanding(context.Background(), sources).Render()
		if owed, asked := list.Decisions["ex-a"]; asked {
			if row.Mover != owed.Decider || row.Says != owed.Asks || !strings.Contains(rendered, owed.Says()) {
				t.Errorf("the row says %q by %q, want %q, and in status:\n%s", row.Says, row.Mover, owed.Says(), rendered)
			}
			return row, &owed, rendered
		}
		if strings.Contains(rendered, wordsByKind[decisionHandedBack].asks) || strings.Contains(row.Mover, "decides") {
			t.Errorf("a question nobody owes is asked, by %q and in status:\n%s", row.Mover, rendered)
		}
		return row, nil, rendered
	}
	none := beads.WorkItem{}

	if row, owed, _ := decide(none, nil); owed == nil || row.Mover != "The development manager decides" || row.Says != wordsByKind[decisionHandedBack].asks || !strings.Contains(owed.Happened, "make test failed") {
		t.Errorf("undecided = %+v, %+v, want the open question", row, owed)
	}
	rerun := func() *runstate.TriageDecision {
		return &runstate.TriageDecision{Decision: runstate.TriageDecisionRerun}
	}
	if row, owed, rendered := decide(none, rerun()); owed != nil || row.Mover != "The harness" || row.Says != awaitingCarryOutClause || !strings.Contains(rendered, awaitingCarryOutClause) || !strings.Contains(rendered, "entry 1 in the merge queue") {
		t.Errorf("a decided re-run = %+v, want it the harness's, saying it is decided", row)
	}
	parkedWait := runstate.TriageCarryOut{Decision: runstate.TriageDecisionRerun, Gate: runstate.TriageGateParked, Waiting: true, RefusedAt: decidedAt}
	if row, owed, _ := decide(beads.WorkItem{Parking: "until the new year"}, rerun(), parkedWait); owed != nil || row.Mover != "The Lead Product Manager" || row.Says != awaitingUnparkingClause {
		t.Errorf("a decision waiting on the parking = %+v, want it waiting to be unparked", row)
	}
	epicWait := runstate.TriageCarryOut{Decision: runstate.TriageDecisionRerun, Gate: runstate.TriageGateNamedEpics, Waiting: true, RefusedAt: decidedAt}
	if row, owed, _ := decide(none, rerun(), epicWait); owed != nil || row.Mover != "The harness" || row.Says != awaitingNamedEpicsClause {
		t.Errorf("a decision waiting on the named epics = %+v, want it waiting on them", row)
	}
	if row, owed, _ := decide(none, &runstate.TriageDecision{Decision: runstate.TriageDecisionWait, WaitsOn: "ex-other"}); owed != nil || row.After == nil || row.After.Title != "The other work" || !strings.Contains(row.Says, "decided to wait") {
		t.Errorf("a wait on unfinished work = %+v, want it waiting on that work", row)
	}
	if row, owed, _ := decide(none, &runstate.TriageDecision{Decision: runstate.TriageDecisionEscalate, EscalatedTo: domain.RoleProductManager}); owed == nil || row.Mover != "The Lead Product Manager decides" || row.Says != wordsByKind[decisionPassedOn].asks {
		t.Errorf("passed to the Lead Product Manager = %+v, %+v", row, owed)
	}
	refused := runstate.TriageCarryOut{Decision: runstate.TriageDecisionRerun, Gate: "the item's budget", Refusal: "it is spent", Clears: "another decision", RefusedAt: decidedAt}
	if row, owed, _ := decide(none, rerun(), refused); owed == nil || row.Mover != "The development manager decides" || row.Says != wordsByKind[decisionNotCarried].asks {
		t.Errorf("a decision the harness was refused = %+v, %+v", row, owed)
	}
}

// A decision to wait until a set time answers the question until that time, and
// no longer: until then the row, the card and `yoyo status` say who decided to
// wait, when and until when, and ask nothing. The times are years away or
// already past by the test's own moment, so no date it runs on changes it.
func TestAWaitUntilASetTimeAsksNothingUntilItIsOver(t *testing.T) {
	t.Parallel()
	const counted = "1 awaits the development manager's decision"
	stoppedAt, decidedAt := moment.Add(-2*time.Hour), moment.Add(-time.Hour)
	stopped := placedRun(1, "ex-a", runstate.StatusFailed, runstate.PhaseChecking)
	handedBack := approvedRun(placedRun(1, "ex-a", runstate.StatusSucceeded, runstate.PhaseIntegrating))
	handedBack.MergeQueue = &runstate.MergeQueueAdmissionRecord{EntryID: "mqe-a", Order: 1, TargetBranch: "main", AdmittedAt: moment.Add(-3 * time.Hour)}
	for name, test := range map[string]struct {
		run    runstate.State
		state  WorkItemStateKey
		waits  WorkItemDetailKey
		asked  WorkItemDetailKey
		status string
	}{"a stopped run": {stopped, WorkItemStopped, DetailWaitsDecided, DetailNeedsDecision, "blocked"},
		"a stopped run still marked in progress": {stopped, WorkItemStopped, DetailWaitsDecided, DetailNeedsDecision, "in_progress"},
		"a handed-back change":                   {handedBack, WorkItemApproved, DetailHandedBack, DetailHandedBack, "blocked"}} {
		read := func(until time.Time) (WorkItemRow, WorkItem, Standing) {
			run := test.run
			run.Stops = []runstate.RunStop{{Attempt: 1, StoppedAt: stoppedAt}}
			run.StopDecisions = []runstate.RecordedStopDecision{{ID: "decision-1", Stop: runstate.StopBinding{Attempt: 1, StoppedAt: stoppedAt},
				Decision: runstate.TriageDecisionWait, Reason: "the machine is busy", DecidedBy: "development-manager", Conversation: "chat-dm", Turn: 1,
				DecidedAt: decidedAt, RevisitAfter: until}}
			sources := placingSources(map[string][]beads.WorkItem{test.status: {{ID: "ex-a", Title: "A"}}}, run)
			sources.Stoppages = queueLandings{fakeStoppages: fakeStoppages{runs: []runstate.State{run}}, handbacks: map[uint64]runstate.MergeQueueHandback{
				1: {At: stoppedAt, Continuation: runstate.MergeQueueUnattributed, Reason: "make test failed on the candidate"}}}
			list, rows := placedRows(t, sources)
			card := WorkItem{ID: "ex-a"}
			list.OnCard(&card)
			return rows["ex-a"], card, ReadStanding(context.Background(), sources)
		}

		until := moment.AddDate(500, 0, 0)
		row, card, standing := read(until)
		says, rendered := waitsUntilSays(decidedAt, until), standing.Render()
		if row.State != test.state || row.Detail != test.waits || row.Says != says || row.Mover != "The harness" {
			t.Errorf("%s, before the time: the row is %+v, want it waiting: %s", name, row, says)
		}
		if card.Decision != nil || card.Placed == nil || card.Placed.Says != says {
			t.Errorf("%s, before the time: the card holds %+v and %+v, want the wait and no question", name, card.Placed, card.Decision)
		}
		if standing.AwaitingDecision != 0 || standing.AwaitingTime != 1 || !strings.Contains(rendered, says) ||
			// An item marked in progress is not admitted, so no heading counts it.
			(test.status == "blocked" && !strings.Contains(rendered, "1 awaits a time the development manager set")) || strings.Contains(rendered, counted) || strings.Contains(rendered, "manager decides") {
			t.Errorf("%s, before the time: status counts %d decisions and %d waits:\n%s", name, standing.AwaitingDecision, standing.AwaitingTime, rendered)
		}

		// Once the time is past, and where the record gives a wait no time at all
		// to end at, the question is asked.
		row, card, standing = read(moment.Add(-time.Minute))
		if row.Detail != test.asked || row.Mover != "The development manager decides" || card.Decision == nil || row.Says != card.Decision.Asks || len(card.Decision.Choices) < 2 || card.Placed.Says != "" {
			t.Errorf("%s, after the time: the row is %+v and the card asks %+v, want the question again", name, row, card.Decision)
		} else if rendered := standing.Render(); standing.AwaitingDecision != 1 || standing.AwaitingTime != 0 || !strings.Contains(rendered, card.Decision.Says()) {
			t.Errorf("%s, after the time: status counts %d decisions and does not ask %q:\n%s", name, standing.AwaitingDecision, card.Decision.Says(), rendered)
		}
		if row, card, _ = read(time.Time{}); card.Decision == nil || row.Mover != "The development manager decides" {
			t.Errorf("%s, with no time recorded: the row is %+v, want the question", name, row)
		}
	}
}
