package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/health"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The reading guard hold, recorded where the harness records it, is shown by
// `yoyo status`, by the reading the dashboard serves, and by the factory health
// check while it stands, and by none of them once it lifts.
func TestTheReadingGuardHoldShowsOnStatusTheDashboardAndTheHealthCheckUntilItLifts(t *testing.T) {
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	configPath := writeConfig(t, twoArchitectsConfig)
	root, err := resolvedTestStateRoot()
	if err != nil {
		t.Fatal(err)
	}
	store, err := runstate.NewReadingGuardHoldStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if _, opened, err := store.Notice(runstate.LaunchSettingsObservation{
		Provider: domain.BackendClaudeCode, Version: "2.1.400", Build: "abc123",
		NotInForce: []string{"its policy turns every hook off"}, Waiting: "the review of run-1 of yoyodyne-task",
		At: time.Now().Add(-time.Hour),
	}); err != nil || !opened {
		t.Fatalf("Notice() = %t, %v, want the hold opened", opened, err)
	}
	const says = "No reviewer or reading architect is started on claude-code"

	statusSays := func() string {
		t.Helper()
		stdout, stderr, code := runCLI(t, "status", "--config", configPath)
		if code != 0 {
			t.Fatalf("status code = %d, stderr = %q", code, stderr)
		}
		return stdout
	}
	dashboardSays := func() []readmodel.Attention {
		t.Helper()
		standing, err := (dashboardReader{configPath: configPath, checkLaunches: &readmodel.CheckLaunchMemo{}}).Standing(context.Background())
		if err != nil {
			t.Fatalf("dashboard Standing() error = %v", err)
		}
		var found []readmodel.Attention
		for _, entry := range standing.NeedsHuman {
			if entry.ID == readmodel.HoldReadingGuard {
				found = append(found, entry)
			}
		}
		return found
	}
	healthSays := func() []health.Anomaly {
		t.Helper()
		observed := health.Observer{Product: "yoyodyne", Sources: standingSources(configPath)}.Observe(context.Background(), health.Caller{}, nil)
		var found []health.Anomaly
		for _, anomaly := range observed.Anomalies {
			if strings.Contains(anomaly.Says, says) {
				found = append(found, anomaly)
			}
		}
		return found
	}

	stdout := statusSays()
	for _, want := range []string{says, "Reviews and architect turns wait on this", "lifts by itself once a reviewer or reading architect starts on that provider"} {
		if !strings.Contains(stdout, want) {
			t.Errorf("status said %q, want %q in it", stdout, want)
		}
	}
	if entries := dashboardSays(); len(entries) != 1 || !strings.Contains(entries[0].What(), says) {
		t.Errorf("dashboard entries = %+v, want the hold once in its own words", entries)
	}
	if anomalies := healthSays(); len(anomalies) != 1 || anomalies[0].Classification != health.ClassFactoryProblem || !strings.Contains(anomalies[0].Needs, "lifts by itself") {
		t.Errorf("health anomalies = %+v, want the hold once as a factory problem with what lifts it", anomalies)
	}

	if _, cleared, err := store.Clear(); err != nil || !cleared {
		t.Fatalf("Clear() = %t, %v, want the hold lifted", cleared, err)
	}
	if stdout := statusSays(); strings.Contains(stdout, says) {
		t.Errorf("status still says the lifted hold: %q", stdout)
	}
	if entries := dashboardSays(); len(entries) != 0 {
		t.Errorf("dashboard entries after the hold lifted = %+v, want none", entries)
	}
	if anomalies := healthSays(); len(anomalies) != 0 {
		t.Errorf("health anomalies after the hold lifted = %+v, want none", anomalies)
	}
}
