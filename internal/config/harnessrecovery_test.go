package config

import (
	"encoding/json"
	"strings"
	"testing"
)

// execution.harness_recovery_per_hour reads as four when left out, is left out
// of the digested form so a project that says nothing keeps its revision, is a
// value a role may apply, and is refused outside 1 to 30.
func TestHarnessRecoveryPerHourDefaultsAndBounds(t *testing.T) {
	t.Parallel()

	inherited := loadProject(t, minimalProjectConfig, nil)
	if got := inherited.Config.Execution.HarnessRecoveryPerHourInForce(); got != 4 {
		t.Fatalf("inherited harness_recovery_per_hour = %d, want 4", got)
	}
	encoded, err := json.Marshal(inherited.Config)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "harness_recovery_per_hour") {
		t.Fatalf("a project that sets no limit carries it in its digested form: %s", encoded)
	}
	set := loadProject(t, minimalProjectConfig+"execution:\n  harness_recovery_per_hour: 2\n", nil)
	if got := set.Config.Execution.HarnessRecoveryPerHourInForce(); got != 2 {
		t.Fatalf("harness_recovery_per_hour = %d, want 2", got)
	}
	if err := RoleMayApply("execution.harness_recovery_per_hour"); err != nil {
		t.Fatalf("RoleMayApply() = %v, want it applicable", err)
	}
	for _, value := range []string{"-1", "31"} {
		_, err = loadProjectError(t, minimalProjectConfig+"execution:\n  harness_recovery_per_hour: "+value+"\n", nil)
		if err == nil || !strings.Contains(err.Error(), "execution.harness_recovery_per_hour must be from 1 to 30") {
			t.Fatalf("LoadResolved(%s) error = %v, want it refused", value, err)
		}
	}
}
