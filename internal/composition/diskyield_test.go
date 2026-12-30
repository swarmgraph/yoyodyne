package composition

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// `make test` and `make race` start their tests under taskpolicy, so that their
// disk use gives way to everything else's, only on macOS and only where
// taskpolicy answers. Where it does not, the tests have to start as they would
// without it rather than not at all. The recipe is printed and not run, with
// stand-ins for uname and taskpolicy, so each case is held on GitHub's Linux
// machines too.
func TestTheTestAndRaceTargetsGiveWayOnDiskUseOnlyWhereTheyCan(t *testing.T) {
	t.Parallel()

	requireTool(t, "make")
	targets := map[string]struct {
		// starts is in every recipe line that starts the suite, and nowhere else.
		starts, unyielding string
		places             int
	}{
		"test": {"|| failed=1; \\", "the-go-command test ", 2},
		"race": {"scripts/race-run.sh", "sh scripts/race-run.sh 'the-go-command' ", 1},
	}
	for name, machine := range map[string]struct {
		// taskpolicy is what the stand-in does; empty is a machine without it.
		system, taskpolicy string
		yields             bool
	}{
		"macOS":                         {"Darwin", "exit 0", true},
		"macOS that refuses taskpolicy": {"Darwin", "exit 1", false},
		"macOS without taskpolicy":      {"Darwin", "", false},
		"another system":                {"Linux", "exit 0", false},
	} {
		for target, suite := range targets {
			t.Run(target+" on "+name, func(t *testing.T) {
				t.Parallel()

				bin := t.TempDir()
				standIns := map[string]string{"uname": "echo " + machine.system, "taskpolicy": machine.taskpolicy}
				path := bin + string(os.PathListSeparator) + os.Getenv("PATH")
				if machine.taskpolicy == "" {
					// A real Mac keeps taskpolicy in /usr/sbin, so that folder is
					// left off the path as well as the stand-in.
					delete(standIns, "taskpolicy")
					path = strings.Join([]string{bin, "/usr/bin", "/bin"}, string(os.PathListSeparator))
				}
				for program, body := range standIns {
					if err := os.WriteFile(filepath.Join(bin, program), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
						t.Fatal(err)
					}
				}
				command := exec.Command("make", "-n", target, "GO=the-go-command")
				command.Dir = repositoryRoot
				command.Env = append(os.Environ(), "PATH="+path)
				output, err := command.CombinedOutput()
				if err != nil {
					t.Fatalf("make -n %s: %v: %s", target, err, output)
				}
				want := suite.unyielding
				if machine.yields {
					want = "taskpolicy -d throttle " + want
				}
				started := 0
				for line := range strings.Lines(string(output)) {
					line = strings.TrimSpace(line)
					if !strings.Contains(line, suite.starts) {
						continue
					}
					started++
					if !strings.HasPrefix(line, want) {
						t.Errorf("make %s starts the suite with %q, want it to begin %q", target, line, want)
					}
				}
				if started != suite.places {
					t.Errorf("make %s starts the suite in %d places, want the %d this test reads; output:\n%s", target, started, suite.places, output)
				}
			})
		}
	}
}
