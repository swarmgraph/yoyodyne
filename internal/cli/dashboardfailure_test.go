package cli

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The reader the running dashboard is handed answers a source it cannot read
// with a failure, so the last good reading is kept in place of an empty one;
// the standing, read from many sources, says which of its sections failed.
func TestTheDashboardsReaderFailsWhereItsRecordsCannotBeRead(t *testing.T) {
	// Not parallel: the state root the reader addresses is set here.
	stateRoot := t.TempDir()
	t.Setenv("YOYODYNE_STATE_HOME", stateRoot)
	reader := dashboardReader{configPath: writeConfig(t, validConfig)}
	ctx := context.Background()
	reads := map[string]func() error{
		"spend":      func() error { _, err := reader.Spend(ctx); return err },
		"throughput": func() error { _, err := reader.Throughput(ctx); return err },
		"delivery":   func() error { _, err := reader.Delivery(ctx); return err },
	}
	accomplished := func() error { _, err := reader.Accomplishment(ctx); return err }
	runs, err := runstate.NewStore(stateRoot, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(runs.Root(), 0o700); err != nil {
		t.Fatal(err)
	}
	spends, err := runstate.NewSpendStore(stateRoot, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	for name, read := range reads {
		if err := read(); err != nil {
			t.Fatalf("the %s over readable records: %v", name, err)
		}
	}
	if err := accomplished(); err != nil {
		t.Fatal(err)
	}
	var kept readmodel.KeptSections
	good, err := reader.Standing(ctx)
	if err != nil {
		t.Fatal(err)
	}
	kept.Keep(&good)

	// A file where the folder of run records was, and a folder where the spend
	// log was.
	if err := os.RemoveAll(runs.Root()); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(runs.Root(), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(spends.Path(), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, read := range reads {
		if err := read(); err == nil || !strings.Contains(err.Error(), "could not be read") {
			t.Fatalf("the %s over unreadable records: %v, want a failure saying so", name, err)
		}
	}
	if err := accomplished(); err == nil || !strings.Contains(err.Error(), "the spend log could not be read") {
		t.Fatalf("what the spend accomplished over an unreadable log: %v", err)
	}
	broken, err := reader.Standing(ctx)
	if err != nil || broken.RunningProblem == "" {
		t.Fatalf("the standing over unreadable runs: %q, %v", broken.RunningProblem, err)
	}
	kept.Keep(&broken)
	if health := broken.SectionHealth["running"]; !health.OutOfDate() || !health.TakenAt.Equal(good.ObservedAt) || broken.RunningProblem != "" || broken.Running == nil {
		t.Fatalf("the runs in flight are not kept: %+v, %q", health, broken.RunningProblem)
	}
}
