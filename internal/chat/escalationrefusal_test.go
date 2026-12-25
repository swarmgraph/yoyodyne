package chat

import (
	"context"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// An escalation with no report addressed to the role it names is refused
// alone: the other decision in the same tracker block is recorded, the report
// the reply filed is filed, and the refusal is handed back to the role within
// the same message and written down for its next turn as well.
func TestARefusedEscalationLeavesTheRestOfTheReplyCarriedOut(t *testing.T) {
	t.Parallel()

	answer := reportReply(
		trackerReply("Two decisions.",
			`{"action":"triage","id":"yoyodyne-ifd.311","run":"`+stoppedRun+`","decision":"wait","reason":"the forge still has the merge"}`,
			`{"action":"triage","id":"yoyodyne-ifd.90","run":"`+stoppedRun+`","decision":"escalate","to":"architect","reason":"the design does not say where the Codex home is"}`),
		`{"severity":"warning","message":"the merge queue is slow today."}`)
	tracker := &fakeTracker{items: map[string]beads.WorkItem{
		"yoyodyne-ifd.311": {ID: "yoyodyne-ifd.311", Title: "the waiting item", Status: "open"},
		"yoyodyne-ifd.90":  {ID: "yoyodyne-ifd.90", Title: "the item for the architect", Status: "open"},
	}}
	backend := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", ResolvedModel: "claude-opus-5-20260514", FinalText: answer},
		{SessionID: "session-1", ResolvedModel: "claude-opus-5-20260514", FinalText: "Understood."},
	}}
	options := testOptions(t, backend)
	options.Role = domain.RoleDevelopmentManager
	options.Agent = string(domain.RoleDevelopmentManager)
	options.Tracker = tracker
	reports := &fakeReports{}
	options.Reports = reports
	session := openTestSession(t, options)

	reply, err := session.Send(context.Background(), "Work the docket.")
	if err != nil {
		t.Fatalf("Send() error = %v, want the escalation refused alone", err)
	}
	if len(reply.Actions) != 1 || reply.Actions[0].Action.ID != "yoyodyne-ifd.311" || !reply.Actions[0].Applied {
		t.Fatalf("actions = %#v, want the wait on yoyodyne-ifd.311 carried out", reply.Actions)
	}
	if len(reports.appended) != 1 {
		t.Fatalf("reports = %#v, want the reply's report filed", reports.appended)
	}
	if len(tracker.blocked) != 0 {
		t.Fatalf("the refused escalation blocked an item: %#v", tracker.blocked)
	}
	if len(reply.RefusedBlocks) != 1 || !strings.Contains(reply.RefusedBlocks[0], "yoyodyne-ifd.90 to the architect") {
		t.Fatalf("refused blocks = %#v", reply.RefusedBlocks)
	}
	if len(backend.requests) != 2 || !strings.Contains(backend.requests[1].Prompt, "An escalation in your last reply was refused") {
		t.Fatalf("the refusal was not handed back in the same message: %d requests", len(backend.requests))
	}
	if !strings.Contains(session.state.PendingTrackerResults, "An escalation in your last reply was refused") ||
		!strings.Contains(session.state.PendingTrackerResults, "yoyodyne-ifd.90") {
		t.Fatalf("the refusal is not waiting for the next turn: %q", session.state.PendingTrackerResults)
	}
}

// A report the role filed in an earlier round of the same message, addressed
// to the role an escalation names, counts for that escalation.
func TestAReportFiledEarlierInTheMessageCountsForAnEscalation(t *testing.T) {
	t.Parallel()

	first := reportReply(
		trackerReply("Reading it first.", `{"action":"read","id":"yoyodyne-ifd.90"}`),
		`{"severity":"warning","for":"architect","message":"yoyodyne-ifd.90 needs the architect to say where the Codex home is."}`)
	second := trackerReply("Escalating.",
		`{"action":"triage","id":"yoyodyne-ifd.90","run":"`+stoppedRun+`","decision":"escalate","to":"architect","reason":"the design does not say where the Codex home is"}`)
	tracker := &fakeTracker{items: map[string]beads.WorkItem{
		"yoyodyne-ifd.90": {ID: "yoyodyne-ifd.90", Title: "the item for the architect", Status: "open"},
	}}
	backend := &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", ResolvedModel: "claude-opus-5-20260514", FinalText: first},
		{SessionID: "session-1", ResolvedModel: "claude-opus-5-20260514", FinalText: second},
		{SessionID: "session-1", ResolvedModel: "claude-opus-5-20260514", FinalText: "Escalated."},
	}}
	options := testOptions(t, backend)
	options.Role = domain.RoleDevelopmentManager
	options.Agent = string(domain.RoleDevelopmentManager)
	options.Tracker = tracker
	options.Reports = &fakeReports{}

	reply, err := openTestSession(t, options).Send(context.Background(), "Work the docket.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.RefusedBlocks) != 0 {
		t.Fatalf("refused blocks = %#v, want the earlier report to count", reply.RefusedBlocks)
	}
	if len(tracker.blocked) != 1 || tracker.blocked[0][0] != "yoyodyne-ifd.90" {
		t.Fatalf("blocked = %#v, want the escalation recorded", tracker.blocked)
	}
}

// One earlier report covers one escalation: a second escalation to the same
// role later in the message still needs its own.
func TestAnEarlierReportCoversOnlyOneEscalation(t *testing.T) {
	t.Parallel()

	escalate := func(id string) TrackerAction {
		return TrackerAction{Action: actionTriage, ID: id, Run: stoppedRun, Decision: decisionEscalate, To: "architect", Reason: "why"}
	}
	earlier := []report.Report{{Severity: report.SeverityWarning, For: domain.RoleArchitect}}
	kept, refused := unreportedEscalations([]TrackerAction{escalate("yoyodyne-ifd.91")}, nil, earlier, []TrackerAction{escalate("yoyodyne-ifd.90")})
	if len(kept) != 0 || len(refused) != 1 || refused[0].WorkItemID != "yoyodyne-ifd.91" || refused[0].For != domain.RoleArchitect {
		t.Fatalf("kept %#v, refused %#v; want the second escalation refused", kept, refused)
	}
	kept, refused = unreportedEscalations([]TrackerAction{escalate("yoyodyne-ifd.91")}, nil, earlier, nil)
	if len(kept) != 1 || len(refused) != 0 {
		t.Fatalf("kept %#v, refused %#v; want the earlier report to cover it", kept, refused)
	}
}

// The refusal says in plain words what the escalation lacks, what to add, and
// that the rest of the reply was carried out.
func TestAnEscalationRefusalSaysWhatToAdd(t *testing.T) {
	t.Parallel()

	toRole := (&EscalationError{WorkItemID: "yoyodyne-al3l", For: domain.RoleArchitect}).Error()
	for _, want := range []string{
		"the escalation of yoyodyne-al3l to the architect was not recorded",
		"no report in the reply, or filed earlier in the same message, is addressed to the architect",
		`{"reports":[{"severity":"warning","for":"architect",`,
		"Every other action in that reply was carried out",
	} {
		if !strings.Contains(toRole, want) {
			t.Fatalf("refusal %q does not say %q", toRole, want)
		}
	}
	toOperator := (&EscalationError{WorkItemID: "yoyodyne-al3l"}).Error()
	for _, want := range []string{
		"the escalation of yoyodyne-al3l to the operator was not recorded",
		"each escalation needs a report of its own",
		`{"reports":[{"severity":"warning","message":`,
	} {
		if !strings.Contains(toOperator, want) {
			t.Fatalf("refusal %q does not say %q", toOperator, want)
		}
	}
	told := renderRefusedBlock(refusedBlock{Kind: blockEscalation, Block: fenceName(trackerFence), Err: &EscalationError{WorkItemID: "yoyodyne-al3l", For: domain.RoleArchitect}})
	if !strings.Contains(told, "Only that escalation was refused") || strings.Contains(told, "Nothing in that block happened") {
		t.Fatalf("the role is told %q", told)
	}
}
