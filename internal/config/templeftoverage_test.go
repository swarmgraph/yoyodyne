package config

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestTheTemporaryLeftoverAgeIsADayUnlessTheProjectSetsIt(t *testing.T) {
	t.Parallel()

	inherited := loadProject(t, minimalProjectConfig, nil)
	if got := inherited.Config.Execution.TempLeftoverAge(); got != 24*time.Hour {
		t.Fatalf("inherited age = %s, want 24h", got)
	}
	if origin := inherited.Origins["execution.temp_leftover_age_hours"]; origin != BuiltinV1 {
		t.Fatalf("origin = %q, want %q", origin, BuiltinV1)
	}
	if got := (Execution{}).TempLeftoverAge(); got != 24*time.Hour {
		t.Fatalf("a configuration built in code reads the age as %s, want 24h", got)
	}
	set := loadProject(t, minimalProjectConfig+"execution:\n  temp_leftover_age_hours: 6\n", nil)
	if got := set.Config.Execution.TempLeftoverAge(); got != 6*time.Hour {
		t.Fatalf("set to 6: age = %s", got)
	}
	generated := loadScaffold(t, ScaffoldOptions{ProductID: "example", Repository: "."}).Config
	if got := generated.Execution.TempLeftoverAgeHours; got != 24 {
		t.Fatalf("generated age = %d, want 24", got)
	}
}

// An age under six hours is refused, and so is one under twice the longest
// time limit a configured check has, because a running test binary changes
// nothing in its build folder for as long as the test runs.
func TestATemporaryLeftoverAgeUnderItsBoundIsRefused(t *testing.T) {
	t.Parallel()

	if got := loadProject(t, minimalProjectConfig+"execution:\n  temp_leftover_age_hours: 0\n", nil).Config.Execution.TempLeftoverAge(); got != 24*time.Hour {
		t.Fatalf("set to zero: age = %s, want the default", got)
	}
	for _, value := range []int{-1, 5} {
		_, err := loadProjectError(t, fmt.Sprintf("%sexecution:\n  temp_leftover_age_hours: %d\n", minimalProjectConfig, value), nil)
		if err == nil || !strings.Contains(err.Error(), "execution.temp_leftover_age_hours is") || !strings.Contains(err.Error(), "at least 6h0m0s here") {
			t.Fatalf("%d: error = %v, want it refused naming the bound", value, err)
		}
	}
	longLanding := minimalProjectConfig + "execution:\n  landing_check_timeout: 4h\n  temp_leftover_age_hours: %d\n"
	_, err := loadProjectError(t, fmt.Sprintf(longLanding, 7), nil)
	if err == nil || !strings.Contains(err.Error(), "at least 8h0m0s here") {
		t.Fatalf("seven hours beside a four-hour landing check: error = %v, want it refused at twice that limit", err)
	}
	if got := loadProject(t, fmt.Sprintf(longLanding, 8), nil).Config.Execution.TempLeftoverAge(); got != 8*time.Hour {
		t.Fatalf("eight hours beside a four-hour landing check: age = %s", got)
	}
}
