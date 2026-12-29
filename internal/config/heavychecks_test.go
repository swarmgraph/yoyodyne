package config

import (
	"strings"
	"testing"
)

func TestAHeavyCheckNamedWithNoNumberGetsOnePlace(t *testing.T) {
	resolved := resolveFixture(t, `
checks:
  - make test
  - make race RACE_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"
execution:
  heavy_checks:
    make race:
    make test: 2
`)
	if got := resolved.Config.Execution.HeavyChecks; got["make race"] != 1 || got["make test"] != 2 || len(got) != 2 {
		t.Fatalf("heavy_checks = %v, want make race 1 and make test 2", got)
	}
	if origin := resolved.Origins["execution.heavy_checks"]; !strings.Contains(origin, "config.yaml") {
		t.Fatalf("heavy_checks origin = %q, want the project file", origin)
	}
	name, limit, heavy := resolved.Config.Execution.HeavyCheck(`make race RACE_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"`)
	if !heavy || name != "make race" || limit != 1 {
		t.Fatalf("HeavyCheck = %q, %d, %t; want make race with one place", name, limit, heavy)
	}
	if _, _, heavy := resolved.Config.Execution.HeavyCheck("make racecar"); heavy {
		t.Fatal("make racecar was read as make race: a name matches only up to a space")
	}
	if _, _, heavy := resolved.Config.Execution.HeavyCheck("make vet"); heavy {
		t.Fatal("make vet, which no name matches, was read as heavy")
	}
}

func TestNoHeavyChecksDeclaredIsEveryCheckStartingAtOnce(t *testing.T) {
	resolved := resolveFixture(t, `
checks:
  - make race
`)
	if len(resolved.Config.Execution.HeavyChecks) != 0 {
		t.Fatalf("heavy_checks = %v, want none", resolved.Config.Execution.HeavyChecks)
	}
	if _, _, heavy := resolved.Config.Execution.HeavyCheck("make race"); heavy {
		t.Fatal("a check was heavy with none declared")
	}
}

func TestTheLongestHeavyCheckNameWins(t *testing.T) {
	execution := Execution{HeavyChecks: map[string]int{"make": 3, "make race": 1}}
	if name, limit, _ := execution.HeavyCheck("make race -v"); name != "make race" || limit != 1 {
		t.Fatalf("HeavyCheck = %q, %d; want the longer name", name, limit)
	}
}

func TestAHeavyCheckNamingNoConfiguredCheckOrNoPlaceIsRefused(t *testing.T) {
	_, err := resolveFixtureErr(t, `
checks:
  - make test
execution:
  heavy_checks:
    make rcae: 1
    make test: 0
`)
	if err == nil {
		t.Fatal("a heavy check naming no configured check was accepted")
	}
	for _, want := range []string{`execution.heavy_checks names "make rcae", which is no configured check`, `execution.heavy_checks gives "make test" 0 places`} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %v, want it to say %q", err, want)
		}
	}
}

func resolveFixture(t *testing.T, body string) Resolved {
	t.Helper()
	return loadProject(t, minimalProjectConfig+body, nil)
}

func resolveFixtureErr(t *testing.T, body string) (Resolved, error) {
	t.Helper()
	return loadProjectError(t, minimalProjectConfig+body, nil)
}

func TestTheHeavyCheckTotalIsTheSumOfTheCountsWhenNotSet(t *testing.T) {
	resolved := resolveFixture(t, `
checks:
  - make test
  - make race
execution:
  heavy_checks:
    make race: 2
    make test:
`)
	if resolved.Config.Execution.HeavyChecksTotal != nil {
		t.Fatalf("heavy_checks_total = %d, want it left unset", *resolved.Config.Execution.HeavyChecksTotal)
	}
	if got := resolved.Config.Execution.HeavyCheckTotal(); got != 3 {
		t.Fatalf("HeavyCheckTotal() = %d, want 3, the sum of two race places and one test place", got)
	}
	if got := (Execution{}).HeavyCheckTotal(); got != 0 {
		t.Fatalf("HeavyCheckTotal() with no heavy checks = %d, want 0", got)
	}
}

func TestASetHeavyCheckTotalIsRead(t *testing.T) {
	resolved := resolveFixture(t, `
checks:
  - make test
  - make race
execution:
  heavy_checks:
    make race: 2
    make test: 2
  heavy_checks_total: 3
`)
	if got := resolved.Config.Execution.HeavyCheckTotal(); got != 3 {
		t.Fatalf("HeavyCheckTotal() = %d, want 3", got)
	}
	if origin := resolved.Origins["execution.heavy_checks_total"]; !strings.Contains(origin, "config.yaml") {
		t.Fatalf("heavy_checks_total origin = %q, want the project file", origin)
	}
}

func TestAHeavyCheckTotalThatLetsNoneRunOrLimitsNothingIsRefused(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
	}{
		{"zero", "  heavy_checks:\n    make race: 2\n  heavy_checks_total: 0\n", "execution.heavy_checks_total is 0; at least one heavy check has to be able to run"},
		{"negative", "  heavy_checks:\n    make race: 2\n  heavy_checks_total: -1\n", "execution.heavy_checks_total is -1; at least one"},
		{"above the sum", "  heavy_checks:\n    make race: 2\n    make test: 1\n  heavy_checks_total: 4\n", "execution.heavy_checks_total is 4, more than the 3 places"},
		{"no heavy checks", "  heavy_checks_total: 2\n", "execution.heavy_checks_total is 2, but execution.heavy_checks names no check"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resolveFixtureErr(t, "\nchecks:\n  - make test\n  - make race\nexecution:\n"+tc.body)
			if err == nil {
				t.Fatal("the total was accepted")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %v, want it to say %q", err, tc.want)
			}
		})
	}
}

func TestTheRunProcessLimitIsReadAndHeldToItsLeast(t *testing.T) {
	resolved := resolveFixture(t, "\nexecution:\n  run_process_limit: 900\n")
	if got := resolved.Config.Execution.RunProcesses(); got != 900 {
		t.Fatalf("RunProcesses() = %d, want 900", got)
	}
	if origin := resolved.Origins["execution.run_process_limit"]; !strings.Contains(origin, "config.yaml") {
		t.Fatalf("run_process_limit origin = %q, want the project file", origin)
	}
	if got := (Execution{}).RunProcesses(); got != 0 {
		t.Fatalf("RunProcesses() with none set = %d, want 0", got)
	}
	if _, err := resolveFixtureErr(t, "\nexecution:\n  run_process_limit: 199\n"); err == nil || !strings.Contains(err.Error(), "execution.run_process_limit is 199") {
		t.Fatalf("error = %v, want 199 refused", err)
	}
}
