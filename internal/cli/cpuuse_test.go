package cli

import (
	"bytes"
	"context"
	"os"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The stop recordCPUUse returns waits for the reading it took on starting, so
// once it returns the reading is written and nothing writes another: the
// folder the readings are kept in can be removed and stays removed.
func TestStoppingTheProcessorTimeReadingsWaitsForTheReadingBeingWritten(t *testing.T) {
	// Not parallel: the state root is set here.
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	resolved, err := loadConfiguration(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		t.Fatal(err)
	}
	store, err := runstate.NewCPUUseStore(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	for attempt := 0; attempt < 50; attempt++ {
		var stderr bytes.Buffer
		stop := recordCPUUse(context.Background(), resolved, "dashboard", &stderr)
		stop()
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want the reading recorded", stderr.String())
		}
		if _, found, err := store.Load("dashboard", os.Getpid()); err != nil || !found {
			t.Fatalf("attempt %d: after stop, reading found = %v, err = %v; want the first reading written before stop returned", attempt, found, err)
		}
		if err := os.RemoveAll(store.Root()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(store.Root()); !os.IsNotExist(err) {
		t.Fatalf("the readings folder came back after every stop had returned: %v", err)
	}
}

// A part that cannot record is handed a stop that does nothing, so every
// command can defer it whether or not its readings started.
func TestTheStopOfReadingsThatNeverStartedReturns(t *testing.T) {
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	resolved, err := loadConfiguration(writeConfig(t, validConfig))
	if err != nil {
		t.Fatal(err)
	}
	resolved.Config.Product.ID = "not a product id"
	var stderr bytes.Buffer
	stop := recordCPUUse(context.Background(), resolved, "dashboard", &stderr)
	stop()
	if stderr.Len() == 0 {
		t.Fatal("want the part to say it could not record its processor time")
	}
}
