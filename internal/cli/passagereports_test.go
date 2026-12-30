package cli

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A missed passage is reported once to the Lead Product Manager at warning. It
// is not reported again at the same wording, and is once its wording changes.
func TestAMissedPassageIsReportedOnceForEachWording(t *testing.T) {
	reports, err := runstate.NewReportStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	product := config.Product{ID: "yoyodyne", RepositoryID: "yoyodyne"}
	at := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	file := func(changed, want int, says string) {
		t.Helper()
		missed := []readmodel.MissedPassage{{Document: "lending", Passage: "p1.1", Changed: changed, Says: says}}
		if filed, err := reportMissedPassages(reports, missed, product, at); err != nil || filed != want {
			t.Fatalf("revision %d: filed %d, %v; want %d", changed, filed, err, want)
		}
	}
	file(3, 1, "An agreed passage was missed. "+strings.Repeat("A long story. ", 500))
	file(3, 0, "An agreed passage was missed.")
	file(4, 1, "An agreed passage was missed.")
	filed, err := reports.List()
	if err != nil || len(filed) != 2 {
		t.Fatalf("%+v, %v", filed, err)
	}
	for _, each := range filed {
		if each.Severity != report.SeverityWarning || each.For != domain.RoleProductManager || each.Role != report.HarnessReporter ||
			!strings.HasPrefix(each.Message, "An agreed passage was missed.") || !strings.Contains(each.Message, "Admit the work that corrects it") {
			t.Errorf("%+v", each)
		}
	}
}
