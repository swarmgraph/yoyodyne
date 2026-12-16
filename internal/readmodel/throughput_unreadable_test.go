package readmodel

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// One run record nobody can read used to blank the whole throughput reading
// (yoyodyne-rin3i). It is skipped and named, and every other run is counted,
// including one that started before the windows and ended inside them, which
// the run index has to choose by when it ended.
func TestThroughputSkipsAndNamesARecordNobodyCanRead(t *testing.T) {
	t.Parallel()
	store, err := runstate.NewStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	record := func(started, completed time.Time, status runstate.Status) {
		t.Helper()
		id, err := runstate.NewRunID()
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Create(runstate.State{
			SchemaVersion: runstate.StateSchemaVersion,
			RunID:         id,
			ProductID:     "yoyodyne",
			RepositoryID:  "yoyodyne",
			WorkItemID:    "yoyodyne-ifd.1",
			Backend:       "claude-code",
			Status:        status,
			StartedAt:     started,
			UpdatedAt:     completed,
			CompletedAt:   &completed,
		}); err != nil {
			t.Fatal(err)
		}
	}
	record(noon.Add(-3*time.Hour), noon.Add(-time.Hour), runstate.StatusSucceeded)
	// Started before the week and ended yesterday: counted by its ending.
	record(noon.Add(-20*24*time.Hour), noon.Add(-30*time.Hour), runstate.StatusCancelled)
	record(noon.Add(-30*24*time.Hour), noon.Add(-29*24*time.Hour), runstate.StatusFailed)

	spoiled, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	encoded := `{"schema_version": 9999, "run_id": "` + spoiled + `", "work_item_id": "yoyodyne-old", "status": "succeeded"}`
	if err := os.WriteFile(filepath.Join(store.Root(), spoiled+".json"), []byte(encoded), 0o600); err != nil {
		t.Fatal(err)
	}

	reading := ReadThroughput(context.Background(), ThroughputSources{Runs: store, Now: func() time.Time { return noon }})
	if reading.RunsProblem != "" {
		t.Fatalf("RunsProblem = %q, want the reading made past the record nobody can read", reading.RunsProblem)
	}
	week := window(t, reading, "last 7 days")
	if week.Started != 1 || week.Succeeded != 1 || week.Cancelled != 1 || week.Stopped != 0 {
		t.Fatalf("the week counted %+v: one run succeeded today, and one started weeks ago was cancelled yesterday", week)
	}
	if len(reading.UnreadableRuns) != 1 || reading.UnreadableRuns[0].RunID != spoiled {
		t.Fatalf("UnreadableRuns = %+v, want %s named", reading.UnreadableRuns, spoiled)
	}
	if said := describeThroughput(reading); !strings.Contains(said, "Not counted in any window: the run record "+spoiled) {
		t.Fatalf("the pass opening says:\n%s\nwant the skipped record named", said)
	}
}
