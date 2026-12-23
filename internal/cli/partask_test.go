package cli

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// `yoyo part ask` files the director's request as one report addressed to the
// Lead Product Manager, attributed to the change, and a request over the
// report store's limit files nothing.
func TestPartAskFilesTheRequestForTheLeadProductManager(t *testing.T) {
	// Not parallel: the state root is set here.
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	configPath := writeConfig(t, validConfig)
	change := "change-0123456789abcdef"
	request := "From the director: change " + change + " spans several products, and this factory is asked for its part."

	stdout, stderr, code := runCLI(t, "part", "ask", "--change", change, "--message", request, "--json", "--config", configPath)
	if code != 0 {
		t.Fatalf("part ask code = %d, stderr = %q, stdout = %q", code, stderr, stdout)
	}
	var answer partAskOutput
	if err := json.Unmarshal([]byte(stdout), &answer); err != nil || !report.ValidID(answer.ReportID) {
		t.Fatalf("part ask --json = %q, %v", stdout, err)
	}
	stdout, stderr, code = runCLI(t, "reports", "--json", "--config", configPath)
	if code != 0 {
		t.Fatalf("reports code = %d, stderr = %q", code, stderr)
	}
	var pile reportsOutput
	if err := json.Unmarshal([]byte(stdout), &pile); err != nil || len(pile.Reports) != 1 {
		t.Fatalf("reports --json = %q, %v", stdout, err)
	}
	filed := pile.Reports[0]
	if filed.ID != answer.ReportID || filed.Message != request || filed.Addressee() != domain.RoleProductManager ||
		filed.Role != report.HarnessReporter || filed.RunID != director.PartAskRun+change {
		t.Fatalf("filed %+v", filed.Report)
	}

	tooLarge := strings.Repeat("x", director.MaxRequestBytes+1)
	if stdout, _, code := runCLI(t, "part", "ask", "--change", change, "--message", tooLarge, "--json", "--config", configPath); code != 1 || !strings.Contains(stdout, "over the 4096") {
		t.Fatalf("a request too large: code %d, %q", code, stdout)
	}
	if _, _, code := runCLI(t, "part", "ask", "--change", "not-a-change", "--message", request, "--config", configPath); code != 1 {
		t.Fatalf("a change the director does not name: code %d", code)
	}
}

// `yoyo item show --json` carries the item's description, which is where the
// director looks for the holding marker.
func TestItemShowCarriesTheDescription(t *testing.T) {
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	configPath := writeConfig(t, validConfig)
	original := itemShowRead
	itemShowRead = func(_ context.Context, _ components, id string) (beads.WorkItem, error) {
		return beads.WorkItem{ID: id, Title: "Call the payment service", Status: "open", Description: "waits-on-factory: garden:garden-7"}, nil
	}
	t.Cleanup(func() { itemShowRead = original })
	stdout, stderr, code := runCLI(t, "item", "show", "shop-3", "--json", "--config", configPath)
	if code != 0 {
		t.Fatalf("item show code = %d, stderr = %q", code, stderr)
	}
	var shown itemShowOutput
	if err := json.Unmarshal([]byte(stdout), &shown); err != nil || shown.WorkItemID != "shop-3" || shown.Description != "waits-on-factory: garden:garden-7" || shown.Status != "open" {
		t.Fatalf("item show --json = %q, %v", stdout, err)
	}
}

// `yoyo director changes` reads each open change's handling back, records
// it, and saves the record.
func TestDirectorChangesRecordsTheItemAdmitted(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	change, err := director.NewChange("Pay by card.", "", []director.Part{{Factory: "garden", Does: "Answer POST /pay."}}, now)
	if err != nil {
		t.Fatal(err)
	}
	change.Parts[0].Asked = "report-" + strings.Repeat("a", 32)
	if err := director.SaveChange(home, change); err != nil {
		t.Fatal(err)
	}
	listing := `{"home":"` + home + `","projects":[{"id":"garden","bound":true,"binding":{"repository":"/repos/garden"}}]}`
	reader := director.Reader{Self: "yoyo", Now: func() time.Time { return now }, Run: func(_ context.Context, _ string, args []string, _ string, _ time.Duration) ([]byte, error) {
		switch args[0] {
		case "project":
			return []byte(listing), nil
		case "reports":
			return []byte(`{"handlings":[{"report_id":"` + change.Parts[0].Asked + `","requests":[{"request":"part","admitted":"garden-7"}],"recorded_at":"2026-12-23T10:00:00Z"}]}`), nil
		}
		return []byte(`{"answer":"not_landed","words":"not landed"}`), nil
	}}
	shown, err := followChanges(context.Background(), reader, home)
	if err != nil || len(shown.Changes) != 1 || shown.Changes[0].Parts[0].Item != "garden-7" || shown.Changes[0].Unsaved != "" {
		t.Fatalf("followChanges = %+v, %v", shown, err)
	}
	saved, err := director.LoadChanges(home)
	if err != nil || len(saved) != 1 || saved[0].Parts[0].Admitted != "garden-7" {
		t.Fatalf("saved %+v, %v", saved, err)
	}
	if text := shown.Render(time.UTC); !strings.Contains(text, "garden: Answer POST /pay.") || !strings.Contains(text, "garden admitted item garden-7") {
		t.Fatalf("rendered:\n%s", text)
	}
}
