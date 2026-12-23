package contextbundle

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/triage"
)

// An entry whose repair or re-run is being carried out is listed on the
// development manager's docket with the decision shown as being carried out,
// asking nothing of her.
func TestAnEntryWhoseDecisionIsBeingCarriedOutShowsItSo(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	entry := docketEntry("run-0123456789abcdef0123456789abcdef", "yoyodyne-carrying")
	entry.Closed = &triage.Closure{SchemaVersion: triage.ClosureSchemaVersion, Key: entry.Key, ProductID: "yoyodyne", RunID: entry.RunID,
		WorkItemID: entry.WorkItemID, Decision: "rerun", Reason: "start it again", DecidedBy: "the development manager", ClosedAt: now.Add(-20 * time.Minute)}
	entry.CarryingOut = true
	window := TriageDocketWindow(ProductRequest{TriageDocket: []triage.Entry{entry}, TriageDocketAt: now}, nil, nil)
	if len(window.Listed) != 1 || !window.Listed[0].CarryingOut {
		t.Fatalf("listed = %+v, want the one entry, shown as being carried out", window.Listed)
	}
	if !strings.Contains(window.Text, "Being carried out: Your rerun, decided at 2026-12-23T11:40:00Z, is being carried out by the harness") {
		t.Fatalf("docket = %q, want the decision shown as being carried out", window.Text)
	}

	entry.CarryingOut = false
	if settled := TriageDocketWindow(ProductRequest{TriageDocket: []triage.Entry{entry}, TriageDocketAt: now}, nil, nil); len(settled.Listed) != 0 {
		t.Fatalf("listed = %+v, want a settled decision not being carried out left off", settled.Listed)
	}
}
