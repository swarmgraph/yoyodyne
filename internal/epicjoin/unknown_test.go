package epicjoin

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// sentAndLost makes the judgment of the piece once with nothing kept of its
// answer, so its result cannot be known once it is looked up.
func (b *bench) sentAndLost() {
	b.t.Helper()
	stopped := b.joiner()
	stopped.Log = cutOff{stopped.Log, execution.EventReviewCompleted}
	if stopped.Round(context.Background()) == nil {
		b.t.Fatal("it was not stopped")
	}
}

// unknownReports is the reports the harness filed about calls whose result
// cannot be known, oldest first.
func (b *bench) unknownReports() []report.Report {
	b.t.Helper()
	listed, err := b.reports().List()
	b.must(err)
	var filed []report.Report
	for _, reported := range listed {
		if strings.HasPrefix(reported.RunID, "epic-call:") {
			filed = append(filed, reported)
		}
	}
	return filed
}

func (b *bench) handle(id string, role domain.AgentRole) {
	b.t.Helper()
	b.must(b.reports().Handle(report.Handling{SchemaVersion: report.HandlingSchemaVersion, ReportID: id, Role: role, RunID: "chat-1", ProductID: product, RepositoryID: "yoyodyne", Reason: "decided", RecordedAt: b.now}))
}

// A paid call whose result cannot be known files one report to the development
// manager, its identifier written beside the result; nothing more is sent until
// her handling is recorded, and then the call is made once more. Where that
// result cannot be known either, the report goes to the Lead Product Manager,
// and nothing more is sent until hers is.
func TestAnUnknownResultIsReportedAndMadeOnceMoreAfterItsHandling(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.split(piece, member)
	b.sentAndLost()
	b.round() // looked up, and its result cannot be known
	b.round() // the report is filed
	b.round()
	filed := b.unknownReports()
	reserved, _ := b.entry().Reservation(b.requests[0].ID)
	if len(filed) != 1 || filed[0].Addressee() != domain.RoleDevelopmentManager || filed[0].WorkItemID != epic || filed[0].DuringEpic != epic ||
		reserved.Result == nil || !reserved.Result.Unknown || reserved.Result.Report != filed[0].ID || len(b.requests) != 1 {
		t.Fatalf("reports %+v, reservation %+v, %d calls; want one report to the development manager written beside the result", filed, reserved, len(b.requests))
	}
	if !strings.Contains(filed[0].Message, "the judgment of whether "+piece+" joins") {
		t.Errorf("the report does not say what the call was for: %s", filed[0].Message)
	}

	b.handle(filed[0].ID, domain.RoleDevelopmentManager)
	b.sentAndLost() // made once more, and lost again
	if len(b.requests) != 2 {
		t.Fatalf("%d calls were made after her handling, want it made once more", len(b.requests))
	}
	b.round()
	b.round()
	b.round()
	filed = b.unknownReports()
	reserved, _ = b.entry().Reservation(b.requests[0].ID)
	if len(filed) != 2 || filed[1].Addressee() != domain.RoleProductManager || reserved.Result.Report != filed[1].ID || len(reserved.Unknowns) != 1 || len(b.requests) != 2 {
		t.Fatalf("reports %+v, reservation %+v, %d calls; want the second to the Lead Product Manager and nothing sent", filed, reserved, len(b.requests))
	}

	b.handle(filed[1].ID, domain.RoleProductManager)
	b.round()
	if len(b.requests) != 3 {
		t.Fatalf("%d calls, want it made once more after her handling", len(b.requests))
	}
	b.wants(piece, epicprogress.AnswerInside, true)
}

// A report whose identifier was written and that a stop kept from being filed is
// filed under that identifier.
func TestAnUnknownResultsReportKeptFromBeingFiledIsFiledUnderItsIdentifier(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.split(piece, member)
	b.sentAndLost()
	b.round()
	j := b.joiner()
	j.Evidence.Reports = &fakeReports{appendErr: context.Canceled}
	if j.Round(context.Background()) == nil {
		t.Fatal("the report was filed")
	}
	reserved, _ := b.entry().Reservation(b.requests[0].ID)
	if reserved.Result == nil || reserved.Result.Report == "" || len(b.unknownReports()) != 0 {
		t.Fatalf("reservation %+v; want the identifier written and nothing filed", reserved)
	}
	b.round()
	if filed := b.unknownReports(); len(filed) != 1 || filed[0].ID != reserved.Result.Report {
		t.Fatalf("reports %+v, want one under %s", filed, reserved.Result.Report)
	}
}

// The report about a check whose answer was refused says it was refused and why,
// rather than that its result cannot be known, and says it is not made again
// until the report is handled.
func TestTheReportAboutARefusedAnswerSaysWhy(t *testing.T) {
	t.Parallel()
	b := newBench(t)
	b.split(piece, member)
	reserved := epicprogress.Reservation{ID: "check-1", For: epicprogress.CheckFor + " " + epic + " at commit abc", At: b.now,
		Result: &epicprogress.Result{At: b.now, Says: epicprogress.RefusedSays + "the operator's record holds no removal of yoyodyne-other", Unknown: true}}
	filed, err := b.joiner().unknownReport(b.entry().Naming, reserved, "", b.now)
	b.must(err)
	for _, says := range []string{"answered, and its answer was refused, so nothing of it was kept: the operator's record holds no removal of yoyodyne-other", "It is not made again on its own", "reserved as check-1"} {
		if !strings.Contains(filed.Message, says) {
			t.Errorf("the report does not say %q: %s", says, filed.Message)
		}
	}
	if strings.Contains(filed.Message, "cannot be known") || filed.Addressee() != domain.RoleDevelopmentManager {
		t.Errorf("the report is for %s and says: %s", filed.Addressee(), filed.Message)
	}
}
