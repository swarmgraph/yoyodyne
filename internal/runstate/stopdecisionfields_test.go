package runstate

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// recordFull records one decision on the run's own record with every field the
// item's triage record keeps for it, bound to the run's latest stop.
func recordFull(t *testing.T, run *listedRun, record StopDecisionRecord) RecordedStopDecision {
	t.Helper()
	record.StopDecisionRequest.WorkItemID = run.state.WorkItemID
	record.StopDecisionRequest.RunID = run.state.RunID
	record.StopDecisionRequest.Binding = bound(t, run.state)
	record.StopDecisionRequest.Decider = developmentManager
	if record.Conversation == "" {
		record.Conversation = "chat-decisions"
	}
	recorded, written, err := run.runs.RecordStopDecision(context.Background(), record)
	if err != nil {
		t.Fatalf("RecordStopDecision(%s) error = %v", record.Decision, err)
	}
	if !written {
		t.Fatalf("RecordStopDecision(%s) recorded nothing", record.Decision)
	}
	run.state = reload(t, run.runs, run.state.RunID)
	return recorded
}

// readBack is the decision the run's record keeps about its latest stop, read
// from the record as stored.
func readBack(t *testing.T, run *listedRun) RecordedStopDecision {
	t.Helper()
	state := reload(t, run.runs, run.state.RunID)
	stop, _ := state.LatestStop()
	decision, found := state.StopDecisionOf(stop)
	if !found {
		t.Fatalf("run %s keeps no decision about its latest stop", state.RunID)
	}
	return decision
}

// Every field the item's triage record keeps for a decision is recorded on the
// run's record and read back unchanged: the role an escalation goes to, the
// operator's reason with the credential it needs, the hand, and the re-run it
// replaced; and the reading every caller cites carries each of them.
func TestTheRunRecordKeepsEverythingADecisionCarries(t *testing.T) {
	t.Parallel()
	replaced := &TriageReplacement{Decision: TriageDecisionRerun, DecidedAt: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC), DecidedBy: "development-manager", Allowance: RerunAllowanceGivenBack}
	cases := []struct {
		name   string
		record StopDecisionRecord
		check  func(TriageDecision) bool
	}{
		{
			name:   "an escalation to the architect",
			record: StopDecisionRecord{StopDecisionRequest: StopDecisionRequest{Decision: TriageDecisionEscalate}, Reason: "the design leaves the order open", EscalatedTo: domain.RoleArchitect},
			check:  func(d TriageDecision) bool { return d.EscalatedTo == domain.RoleArchitect },
		},
		{
			name: "an escalation to the operator for a credential",
			record: StopDecisionRecord{StopDecisionRequest: StopDecisionRequest{Decision: TriageDecisionEscalate}, Reason: "the forge login lapsed",
				OperatorReason: ownership.OperatorCredential, Credential: &ownership.Credential{Needs: ownership.CredentialAccount, What: "the GitHub login gh uses"}},
			check: func(d TriageDecision) bool {
				return d.OperatorReason == ownership.OperatorCredential && d.Credential != nil && d.Credential.What == "the GitHub login gh uses"
			},
		},
		{
			name:   "an escalation handed to the operator's hand",
			record: StopDecisionRecord{StopDecisionRequest: StopDecisionRequest{Decision: TriageDecisionEscalate}, Reason: "the item's limit needs raising past mine", Hand: ownership.HandCapCrossing},
			check:  func(d TriageDecision) bool { return d.Hand == ownership.HandCapCrossing },
		},
		{
			name:   "a decision replacing a re-run",
			record: StopDecisionRecord{StopDecisionRequest: StopDecisionRequest{Decision: TriageDecisionRescope}, Reason: "the item needs rescoping instead", Replaces: replaced},
			check:  func(d TriageDecision) bool { return reflect.DeepEqual(d.Replaces, replaced) },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			run, stoppedAt := stoppedListedRun(t)
			tc.record.At = stoppedAt.Add(10 * time.Minute)
			recorded := recordFull(t, run, tc.record)
			if back := readBack(t, run); !reflect.DeepEqual(back, recorded) {
				t.Fatalf("read back %+v, want what was recorded %+v", back, recorded)
			}
			standing, decided := standingFor(t, run, stoppedAt.Add(20*time.Minute))
			if !decided || standing.Source != StopDecisionOnRunRecord {
				t.Fatalf("standing = %+v (decided %v), want the decision on the run record", standing, decided)
			}
			if cited := standing.TriageDecision(); !tc.check(cited) {
				t.Fatalf("the decision as cited = %+v, lost a field it was recorded with", cited)
			}
		})
	}
}

// An escalation to a role, read back from the run's record, still names that
// role and never reads as one to the operator.
func TestAnEscalationToTheArchitectReadsBackAsTheArchitect(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	recordFull(t, run, StopDecisionRecord{
		StopDecisionRequest: StopDecisionRequest{Decision: TriageDecisionEscalate},
		Reason:              "which of two behaviours a caller gets is the architect's",
		EscalatedTo:         domain.RoleArchitect,
		At:                  stoppedAt.Add(10 * time.Minute),
	})
	standing, _ := standingFor(t, run, stoppedAt.Add(20*time.Minute))
	cited := standing.TriageDecision()
	if cited.EscalatedTo != domain.RoleArchitect || cited.EscalatesToOperator() {
		t.Fatalf("the escalation reads as to %q (to the operator: %v), want the architect", cited.EscalatedTo, cited.EscalatesToOperator())
	}
}

// The harness's closure of a run in flight the development manager asked to be
// stopped is kept on the stopped run's own record, carrying the item doing the
// work instead, and is read back unchanged.
func TestTheClosureOfAStoppedRunInFlightIsKeptOnItsRecord(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	stop, _ := run.state.LatestStop()
	recorded, written, err := run.runs.RecordHarnessClosure(context.Background(), HarnessStopClosure{
		RunID: run.state.RunID, Attempt: stop.Attempt, StoppedAt: stop.StoppedAt,
		Decision:     TriageDecisionStop,
		Reason:       "the work is done by the rebuilt item instead",
		DecidedBy:    "development manager in conversation chat-decisions",
		At:           stoppedAt.Add(time.Minute),
		SupersededBy: "yoyodyne-ifd.1.2",
	})
	if err != nil || !written {
		t.Fatalf("RecordHarnessClosure() = %+v, %v, %v; want it recorded", recorded, written, err)
	}
	run.state = reload(t, run.runs, run.state.RunID)
	back := readBack(t, run)
	if !reflect.DeepEqual(back, recorded) || !back.Harness || back.SupersededBy != "yoyodyne-ifd.1.2" {
		t.Fatalf("read back %+v, want the harness's closure %+v naming the item doing the work", back, recorded)
	}
	standing, _ := standingFor(t, run, stoppedAt.Add(2*time.Minute))
	if cited := standing.TriageDecision(); cited.SupersededBy != "yoyodyne-ifd.1.2" {
		t.Fatalf("the closure as cited = %+v, lost the item doing the work", cited)
	}
}

func harnessClose(t *testing.T, run *listedRun, decision, landed string, at time.Time) (RecordedStopDecision, bool) {
	t.Helper()
	stop, _ := run.state.LatestStop()
	recorded, written, err := run.runs.RecordHarnessClosure(context.Background(), HarnessStopClosure{
		RunID: run.state.RunID, Attempt: stop.Attempt, StoppedAt: stop.StoppedAt,
		Decision: decision, Reason: "the harness's own closure", DecidedBy: "the harness, reading the run records",
		At: at, Landed: landed,
	})
	if err != nil {
		t.Fatalf("RecordHarnessClosure(%s) error = %v", decision, err)
	}
	run.state = reload(t, run.runs, run.state.RunID)
	return recorded, written
}

// A closure by the harness that takes the work on stands against a later
// decision by a role.
func TestAHarnessClosureTakingTheWorkOnStandsAgainstARole(t *testing.T) {
	t.Parallel()
	run, stoppedAt := stoppedListedRun(t)
	closed, written := harnessClose(t, run, triage.ContinuedStallDecision, "", stoppedAt.Add(time.Minute))
	if !written {
		t.Fatalf("the harness's closure was not recorded")
	}
	if _, written := recordOnRun(t, run, TriageDecisionRescope, "rescope it", stoppedAt.Add(10*time.Minute)); written {
		t.Fatalf("a role's decision replaced the harness taking the work on")
	}
	if standing := readBack(t, run); standing.ID != closed.ID {
		t.Fatalf("standing = %+v, want the harness's closure still", standing)
	}
}

// Each of the three closures by the harness that hold nothing gives way to a
// later decision by a role: handing an escalation back, ending a wait because
// the work it waited on landed, and ending a wait that could never end.
func TestHarnessClosuresHoldingNothingGiveWayToARole(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name    string
		first   StopDecisionRecord
		closure string
		landed  string
	}{
		{
			name:    "an escalation handed back",
			first:   StopDecisionRecord{StopDecisionRequest: StopDecisionRequest{Decision: TriageDecisionEscalate}, Reason: "his to decide", OperatorReason: ownership.OperatorHumanGate},
			closure: triage.EscalationReturnedDecision,
		},
		{
			name:    "a wait whose work landed",
			first:   StopDecisionRecord{StopDecisionRequest: StopDecisionRequest{Decision: TriageDecisionWait}, Reason: "waiting on the fix", WaitsOn: "yoyodyne-ifd.9"},
			closure: triage.WaitLandedDecision,
			landed:  "yoyodyne-ifd.9",
		},
		{
			name:    "a wait that could never end",
			first:   StopDecisionRecord{StopDecisionRequest: StopDecisionRequest{Decision: TriageDecisionWait}, Reason: "waiting on the parent", WaitsOn: "yoyodyne-ifd.9"},
			closure: triage.WaitNeverEndsDecision,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			run, stoppedAt := stoppedListedRun(t)
			tc.first.At = stoppedAt.Add(time.Minute)
			recordFull(t, run, tc.first)
			if _, written := harnessClose(t, run, tc.closure, tc.landed, stoppedAt.Add(5*time.Minute)); !written {
				t.Fatalf("the harness's %q closure did not replace the %s", tc.closure, tc.first.Decision)
			}
			decided, written := recordOnRun(t, run, TriageDecisionRescope, "rescope it", stoppedAt.Add(10*time.Minute))
			if !written {
				t.Fatalf("a role's decision did not replace the harness's %q closure", tc.closure)
			}
			if standing := readBack(t, run); standing.ID != decided.ID || standing.Decision != TriageDecisionRescope {
				t.Fatalf("standing = %+v, want the role's re-scope", standing)
			}
		})
	}
}

// A closure by the harness carries only what the harness's own closures carry,
// and a role's decision carries none of the harness's fields.
func TestAHarnessClosureIsRefusedWhatOnlyARoleRecords(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	base := RecordedStopDecision{
		ID:        "decision-0123456789abcdef0123456789abcdef",
		Stop:      StopBinding{Attempt: 1, StoppedAt: at, Status: StatusFailed, Step: PhaseChecking},
		Decision:  triage.ContinuedStallDecision,
		Reason:    "continued",
		DecidedBy: "the harness",
		DecidedAt: at,
		Harness:   true,
	}
	if err := base.Validate(); err != nil {
		t.Fatalf("a plain harness closure is refused: %v", err)
	}
	for name, change := range map[string]func(*RecordedStopDecision){
		"a role's word":                 func(d *RecordedStopDecision) { d.Decision = TriageDecisionRepair },
		"an escalation":                 func(d *RecordedStopDecision) { d.EscalatedTo = domain.RoleArchitect },
		"attempts":                      func(d *RecordedStopDecision) { d.Attempts = 1 },
		"superseded by on another word": func(d *RecordedStopDecision) { d.SupersededBy = "yoyodyne-ifd.1" },
		"landed on another word":        func(d *RecordedStopDecision) { d.Landed = "yoyodyne-ifd.1" },
		"a landed wait naming no item":  func(d *RecordedStopDecision) { d.Decision = triage.WaitLandedDecision },
		"superseded by on a role's stop": func(d *RecordedStopDecision) {
			d.Harness, d.Decision, d.Conversation, d.SupersededBy = false, TriageDecisionRescope, "chat", "x"
		},
		"an escalation on a role's rerun": func(d *RecordedStopDecision) {
			d.Harness, d.Decision, d.Conversation, d.EscalatedTo = false, TriageDecisionRerun, "chat", domain.RoleArchitect
		},
	} {
		decision := base
		change(&decision)
		if err := decision.Validate(); err == nil {
			t.Errorf("%s: Validate() = nil, want a refusal", name)
		}
	}
}
