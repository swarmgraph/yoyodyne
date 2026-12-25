package chat

import (
	"context"
	"strconv"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// One wrong action in a manager's list costs that action and not the list
// (docs/designs/one-wrong-tracker-action.md). Here two of four are wrong, one
// for what it says and one for a field no action takes: the other two are
// carried out and recorded, each wrong one is handed back in its own place with
// its reason, and nothing about the turn reads as a refused block, so a pass
// built on it is not failed.
func TestOneWrongTrackerActionIsRefusedAloneAndTheRestAreCarriedOut(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	tracker := &fakeTracker{items: map[string]beads.WorkItem{
		"yoyodyne-1": {ID: "yoyodyne-1", Title: "first", Status: "open"},
		"yoyodyne-2": {ID: "yoyodyne-2", Title: "second", Status: "open"},
		"yoyodyne-3": {ID: "yoyodyne-3", Title: "third", Status: "open"},
		"yoyodyne-4": {ID: "yoyodyne-4", Title: "fourth", Status: "open"},
	}}
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Closing what landed.",
			`{"action":"close","id":"yoyodyne-1","reason":"it landed"}`,
			`{"action":"close","id":"yoyodyne-2"}`,
			`{"action":"close","id":"yoyodyne-3","reason":"it landed","also":"and this"}`,
			`{"action":"close","id":"yoyodyne-4","reason":"it landed"}`)},
		{SessionID: "session-1", FinalText: "Two closed; I will look at the other two again."},
	}}
	options := testOptions(t, provider)
	options.Store = newTestStore(t, root)
	options.Tracker = tracker
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "close what landed")
	if err != nil {
		t.Fatalf("Send() error = %v, want a turn with one refused action to end well", err)
	}
	if len(tracker.closed) != 2 || tracker.closed[0][0] != "yoyodyne-1" || tracker.closed[1][0] != "yoyodyne-4" {
		t.Fatalf("closed = %#v, want the two right actions carried out in order", tracker.closed)
	}
	if len(reply.Actions) != 4 {
		t.Fatalf("actions = %#v, want an outcome for every action asked for", reply.Actions)
	}
	for i, outcome := range reply.Actions {
		if want := "t1." + strconv.Itoa(i+1); outcome.ID != want {
			t.Fatalf("outcome %d is numbered %q, want %q, its place in the block", i, outcome.ID, want)
		}
		refused := i == 1 || i == 2
		if outcome.Refused != refused || outcome.Applied == refused {
			t.Fatalf("outcome %s = applied %t, refused %t, want refused %t", outcome.ID, outcome.Applied, outcome.Refused, refused)
		}
	}
	if len(reply.HandedBack) != 0 {
		t.Fatalf("handed back = %#v, want no block refused whole", reply.HandedBack)
	}
	if recorded := loadTestConversation(t, root, options); recorded.RefusedBlock != nil {
		t.Fatalf("refused block = %#v, want nothing recorded that would fail a pass or wake the role", *recorded.RefusedBlock)
	}

	// The role is told, in the results round, which action was not carried out and
	// why, in its place among the others.
	results := provider.requests[1].Prompt
	for _, want := range []string{
		"- t1.1: ",
		"- t1.2: Action 2 (close on yoyodyne-2) was not carried out: reason is required. Nothing about it changed; issue it again corrected if you still want it.",
		`- t1.3: Action 3 (close on yoyodyne-3) was not carried out: the harness could not read it: json: unknown field "also". Nothing about it changed`,
		"- t1.4: ",
	} {
		if !strings.Contains(results, want) {
			t.Fatalf("the results round does not say %q:\n%s", want, results)
		}
	}
	if strings.Index(results, "- t1.2: ") > strings.Index(results, "- t1.3: ") || strings.Index(results, "- t1.3: ") > strings.Index(results, "- t1.4: ") {
		t.Fatalf("the results round lists the actions out of the block's order:\n%s", results)
	}

	// Each refused action is recorded as refused, never as asked for and failed,
	// and no block is recorded as refused.
	refusedEvents, requested := 0, 0
	for _, event := range loadTestEvents(t, root, session) {
		switch event.Type {
		case execution.EventTrackerActionRefused:
			refusedEvents++
			if !strings.Contains(string(event.Payload), `"position":`) || !strings.Contains(string(event.Payload), `"reason":`) {
				t.Fatalf("refused event = %s, want its position and reason", event.Payload)
			}
		case execution.EventTrackerActionRequested:
			requested++
		case execution.EventTrackerBlockRefused:
			t.Fatalf("a block was recorded as refused: %s", event.Payload)
		}
	}
	if refusedEvents != 2 || requested != 2 {
		t.Fatalf("recorded %d refused and %d requested action(s), want 2 and 2", refusedEvents, requested)
	}
}

// A handling that rests on a creation refused in the same block fails on its own
// when it runs, and the report stays listed; nothing else in the block is lost.
func TestAHandlingAdmittedByARefusedCreationFailsAloneAndLeavesItsReportListed(t *testing.T) {
	t.Parallel()

	const (
		reportID = "report-00000000000000000000000000000002"
		request  = "the docket consumes closed status"
		title    = "The docket retires closed entries"
	)
	reports := &fakeReports{}
	seedReports(t, reports, collectedReport(reportID, report.SeverityWarning, "The docket should consume closed status.", 2))
	tracker := &fakeTracker{items: map[string]beads.WorkItem{
		"yoyodyne-1": {ID: "yoyodyne-1", Title: "first", Status: "open"},
	}}
	provider := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Admitting it and settling the report.",
			// No kind, so the creation is refused.
			`{"action":"create","title":"`+title+`","description":"d","goal":"`+recordedGoal+`","reason":"r"}`,
			`{"action":"handle","report":"`+reportID+`","requests":[{"request":"`+request+`","admitted":"`+title+`"}],"reason":"admitted"}`,
			`{"action":"close","id":"yoyodyne-1","reason":"it landed"}`)},
		{SessionID: "session-1", FinalText: "The close landed; the admission did not."},
	}}
	options := testOptions(t, provider)
	options.Reports = reports
	options.Tracker = tracker
	options.Goals = recordedGoals(recordedGoal)
	reply, err := openTestSession(t, options).Send(context.Background(), "admit it")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.Actions) != 3 {
		t.Fatalf("actions = %#v", reply.Actions)
	}
	create, handle, closing := reply.Actions[0], reply.Actions[1], reply.Actions[2]
	if !create.Refused || !strings.Contains(create.Failure, "kind is missing") {
		t.Fatalf("creation = %#v, want it refused naming the kind", create)
	}
	if handle.Applied || handle.Refused || !strings.Contains(handle.Failure, "did not happen") {
		t.Fatalf("handling = %#v, want it tried and failed because its creation did not happen", handle)
	}
	if !closing.Applied {
		t.Fatalf("close = %#v, want it carried out", closing)
	}
	if len(tracker.created) != 0 || len(reports.handled) != 0 {
		t.Fatalf("created %#v, handled %#v, want nothing admitted and the report left listed", tracker.created, reports.handled)
	}
}

// What leaves the harness unable to tell what was asked for, or to choose which
// actions to keep, still refuses the whole block; what is said of one action
// refuses that action alone.
func TestOnlyAnUnreadableOrOversizedTrackerBlockIsRefusedWhole(t *testing.T) {
	t.Parallel()

	read := `{"action":"read","id":"yoyodyne-1"}`
	for name, payload := range map[string]string{
		"not valid JSON":            `{"actions":[` + read,
		"content after the list":    `{"actions":[` + read + `]} {"actions":[]}`,
		"a field no block carries":  `{"actions":[` + read + `],"also":true}`,
		"no actions":                `{"actions":[]}`,
		"more actions than allowed": `{"actions":[` + strings.TrimSuffix(strings.Repeat(read+",", MaxTrackerActionsPerTurn+1), ",") + `]}`,
		"over the byte limit":       `{"actions":[{"action":"read","id":"` + strings.Repeat("x", MaxTrackerBlockBytes) + `"}]}`,
	} {
		actions, refused, _, err := decodeTrackerBlock(payload)
		if err == nil || len(actions) != 0 || len(refused) != 0 {
			t.Errorf("%s: decodeTrackerBlock() = %d action(s), %d refused, error %v; want the block refused whole", name, len(actions), len(refused), err)
		}
	}

	// One action that is not an object, one naming a creation nothing in the block
	// carries, and one the harness accepts.
	actions, refused, requested, err := decodeTrackerBlock(`{"actions":["close",` +
		`{"action":"handle","report":"report-00000000000000000000000000000002","requests":[{"request":"r","admitted":"Nothing by that name"}],"reason":"admitted"},` +
		read + `]}`)
	if err != nil {
		t.Fatalf("decodeTrackerBlock() error = %v, want the block read", err)
	}
	if requested != 3 || len(actions) != 1 || actions[0].Action != actionRead || actions[0].position != 3 {
		t.Fatalf("actions = %#v (of %d), want the read kept in its place", actions, requested)
	}
	if len(refused) != 2 || refused[0].Action.position != 1 || refused[1].Action.position != 2 ||
		!strings.Contains(refused[1].Err.Error(), `no "create" before this handle`) {
		t.Fatalf("refused = %#v, want the first two refused alone", refused)
	}
	line := TrackerOutcome{Action: refused[1].Action, Refused: true, Failure: refusedActionReason(refused[1].Err)}.refusedLine()
	if !strings.HasPrefix(line, "Action 2 (handle on report-00000000000000000000000000000002) was not carried out: request \"r\" is admitted by a creation titled") {
		t.Fatalf("refused line = %q, want its position, action, what it named and why", line)
	}
	if line := (TrackerOutcome{Action: refused[0].Action, Refused: true, Failure: refusedActionReason(refused[0].Err)}).refusedLine(); !strings.HasPrefix(line, "Action 1 (an action with no name the harness could read) was not carried out: the harness could not read it") {
		t.Fatalf("refused line = %q, want an unreadable action named by its place", line)
	}
}
