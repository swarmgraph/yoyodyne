package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// fakeFindings has "yoyodyne-ep" open and records each finding admitted.
type fakeFindings struct {
	admitted []string
}

func (f *fakeFindings) MayAdmitFinding(epic string) error {
	if epic != "yoyodyne-ep" {
		return errors.New(epic + " is not an open epic the operator named")
	}
	return nil
}

func (f *fakeFindings) AdmitFinding(epic, item, reportID, digest string) error {
	f.admitted = append(f.admitted, epic+" "+item+" "+reportID)
	return nil
}

const foundReport = "report-3f2ac1904e6b48d0b5e7c2a10d9f4a77"

const findingAction = `{"action":"create","kind":"feature","title":"Bound the retry loop","description":"Make it stop.","goal":"` + theGoal +
	`","report":"` + foundReport + `","epic_finding":"yoyodyne-ep","epic_why":"the member asks for it","reason":"the developer found it"}`

// admitFinding runs one creation in a conversation of the role.
func admitFinding(t *testing.T, role domain.AgentRole, action string, findings EpicFindings) (TrackerOutcome, *fakeTracker) {
	t.Helper()
	tracker := &fakeTracker{}
	options := testOptions(t, &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", FinalText: trackerReply("Admitting it.", action)},
		{SessionID: "session-1", FinalText: "Admitted."},
	}})
	options.Tracker = tracker
	options.Goals = recordedGoals(theGoal)
	options.Role, options.Agent = role, string(role)
	options.Reports = &fakeReports{appended: []report.Report{filedReport(foundReport, "the retry loop never gives up")}}
	options.EpicFindings = findings
	reply, err := openTestSession(t, options).Send(context.Background(), "Go on.")
	if err != nil {
		t.Fatalf("Send() error = %v", err)
	}
	if len(reply.Actions) == 0 {
		return TrackerOutcome{}, tracker
	}
	return reply.Actions[0], tracker
}

// The Lead Product Manager's admission naming an open epic creates the item, with
// no parent, and records it as a finding of that epic from the report it cites.
func TestAFindingNamingAnOpenEpicIsRecordedForItsJudgment(t *testing.T) {
	t.Parallel()
	findings := &fakeFindings{}
	outcome, tracker := admitFinding(t, domain.RoleProductManager, findingAction, findings)
	if !outcome.Applied || len(tracker.created) != 1 || tracker.created[0].Parent != "" || !strings.Contains(outcome.Summary, "as a finding that may belong to epic yoyodyne-ep") {
		t.Fatalf("outcome %#v, created %#v", outcome, tracker.created)
	}
	if len(findings.admitted) != 1 || findings.admitted[0] != "yoyodyne-ep yoyodyne-1 "+foundReport {
		t.Fatalf("admitted %v", findings.admitted)
	}
}

// It is refused before anything is created for another role, for an epic that is
// not open or while epic mode is off, and where nothing can record it; and refused
// whole without the report it was admitted from, or beside a check.
func TestAFindingThatCannotBeJudgedIsRefused(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		role     domain.AgentRole
		action   string
		findings EpicFindings
		says     string
	}{
		"another role":       {domain.RoleDevelopmentManager, strings.Replace(findingAction, `"kind"`, `"parent":"yoyodyne-9","kind"`, 1), &fakeFindings{}, "only the Lead Product Manager"},
		"not open":           {domain.RoleProductManager, strings.Replace(findingAction, `"epic_finding":"yoyodyne-ep"`, `"epic_finding":"yoyodyne-closed"`, 1), &fakeFindings{}, "is not an open epic"},
		"nothing records it": {domain.RoleProductManager, findingAction, nil, "no record of the epics' progress"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			outcome, tracker := admitFinding(t, test.role, test.action, test.findings)
			if outcome.Applied || len(tracker.created) != 0 || !strings.Contains(outcome.Failure, test.says) {
				t.Fatalf("outcome %#v, created %d; want refused saying %q", outcome, len(tracker.created), test.says)
			}
		})
	}
	for _, action := range []string{
		strings.Replace(findingAction, `"report":"`+foundReport+`",`, "", 1),
		strings.Replace(findingAction, `"epic_finding":"yoyodyne-ep"`, `"epic_finding":"yoyodyne-ep","epic_check":"check-1","parent":"yoyodyne-ep"`, 1),
	} {
		findings := &fakeFindings{}
		if outcome, tracker := admitFinding(t, domain.RoleProductManager, action, findings); outcome.Applied || len(tracker.created) != 0 || len(findings.admitted) != 0 {
			t.Errorf("%s was carried out: %#v", action, outcome)
		}
	}
}
