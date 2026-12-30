package runstate

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"
)

// The write that changes a run's phase records when, every other write keeps
// that time whatever its copy says, and a run stored without the time goes on
// without one until its phase next changes.
func TestTheSaveThatChangesThePhaseRecordsWhenItBegan(t *testing.T) {
	t.Parallel()
	store, run := stoppingStore(t)
	since := func(want *time.Time, when string) State {
		t.Helper()
		stored := reload(t, store, run.RunID)
		if (stored.PhaseSince == nil) != (want == nil) || want != nil && !stored.PhaseSince.Equal(*want) {
			t.Fatalf("%s: phase since = %v, want %v", when, stored.PhaseSince, want)
		}
		return stored
	}
	save := func(state State, phase Phase, at time.Time) {
		t.Helper()
		state.Phase, state.UpdatedAt = phase, at
		if err := store.Save(state); err != nil {
			t.Fatalf("Save() error = %v", err)
		}
	}
	created, reviewed := run.UpdatedAt, run.UpdatedAt.Add(time.Hour)
	stored := since(&created, "created")

	later := created.Add(10 * time.Minute)
	stored.PhaseSince = &later
	save(stored, PhaseChecking, later)
	stored = since(&created, "saved in the same phase from a copy with another time")

	save(stored, PhaseReviewing, reviewed)
	stored = since(&reviewed, "saved in a new phase")

	if _, err := store.Update(context.Background(), run.RunID, phaseMove{phase: PhaseReviewing, at: reviewed.Add(time.Minute)}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	since(&reviewed, "updated in the same phase")
	integrating := reviewed.Add(2 * time.Minute)
	if _, err := store.Update(context.Background(), run.RunID, phaseMove{phase: PhaseIntegrating, at: integrating}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	since(&integrating, "updated into a new phase")

	// A run whose record was written before the time was kept.
	path, err := store.statePath(run.RunID)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &record); err != nil {
		t.Fatal(err)
	}
	if _, written := record["phase_since"]; !written {
		t.Fatal("the record carries no phase_since")
	}
	delete(record, "phase_since")
	if encoded, err = json.Marshal(record); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	stored = since(nil, "stored without the time")
	save(stored, PhaseIntegrating, integrating.Add(time.Hour))
	stored = since(nil, "saved in the same phase with none stored")
	completing := integrating.Add(2 * time.Hour)
	save(stored, PhaseCompleting, completing)
	since(&completing, "saved in the next phase")
}

type phaseMove struct {
	phase Phase
	at    time.Time
}

func (m phaseMove) apply(state *State) (bool, error) {
	state.Phase, state.UpdatedAt = m.phase, m.at
	return true, nil
}
