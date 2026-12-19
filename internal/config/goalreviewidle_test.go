package config

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// execution.goal_review_idle_after reads as 30 minutes when left out, is left
// out of the digested form so a project that says nothing keeps its revision,
// is a value a role may apply, and is refused under five minutes.
func TestGoalReviewIdleAfterDefaultsAndBounds(t *testing.T) {
	t.Parallel()

	inherited := loadProject(t, minimalProjectConfig, nil)
	if got := inherited.Config.Execution.GoalReviewIdleAfterInForce(); got != 30*time.Minute {
		t.Fatalf("inherited goal_review_idle_after = %s, want 30m", got)
	}
	encoded, err := json.Marshal(inherited.Config)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "goal_review_idle_after") {
		t.Fatalf("a project that sets no idle limit carries it in its digested form: %s", encoded)
	}
	set := loadProject(t, minimalProjectConfig+"execution:\n  goal_review_idle_after: 45m\n", nil)
	if got := set.Config.Execution.GoalReviewIdleAfterInForce(); got != 45*time.Minute {
		t.Fatalf("goal_review_idle_after = %s, want 45m", got)
	}
	if err := RoleMayApply("execution.goal_review_idle_after"); err != nil {
		t.Fatalf("RoleMayApply() = %v, want it applicable", err)
	}
	_, err = loadProjectError(t, minimalProjectConfig+"execution:\n  goal_review_idle_after: 1m\n", nil)
	if err == nil || !strings.Contains(err.Error(), "execution.goal_review_idle_after must be at least 5m0s") {
		t.Fatalf("LoadResolved() error = %v, want the short limit refused", err)
	}
}
