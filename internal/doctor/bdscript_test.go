package doctor

import (
	"os"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/hookbd"
)

// TestDoctorReportsAMissingOrWrongBDScript holds the doctor to naming a bd
// script that is not there, and one that says something other than what the
// supervisor would write, each as a warning with the start that writes it.
func TestDoctorReportsAMissingOrWrongBDScript(t *testing.T) {
	t.Parallel()

	for name, spoil := range map[string]func(t *testing.T, stateRoot string){
		"missing": func(t *testing.T, stateRoot string) {
			if err := os.Remove(hookbd.Path(stateRoot)); err != nil {
				t.Fatal(err)
			}
		},
		"wrong": func(t *testing.T, stateRoot string) {
			if _, err := hookbd.Ensure(stateRoot, hookbd.Want{RealBD: "/somewhere/else/bd", SharedGit: healthySharedGit}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			world := newWorld(t)
			spoil(t, world.stateRoot)
			finding, found := findingFor(world.diagnose(), bdScriptCheck)
			if !found {
				t.Fatal("no bd-script finding")
			}
			if finding.Status != StatusWarning || finding.Remedy != "yoyo start" || !strings.Contains(finding.Summary, "bd's own Git hooks run outside the harness's turn") {
				t.Fatalf("bd-script finding = %+v, want a warning naming the hooks and the start that writes it", finding)
			}
		})
	}

	healthy, found := findingFor(newWorld(t).diagnose(), bdScriptCheck)
	if !found || healthy.Status != StatusOK {
		t.Fatalf("bd-script finding on a healthy world = %+v, want ok", healthy)
	}
}
