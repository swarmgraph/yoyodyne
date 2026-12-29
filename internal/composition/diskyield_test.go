package composition

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// `make test` starts the suite under taskpolicy, so that its disk use gives way
// to everything else's, only on macOS and only where taskpolicy answers. Where
// it does not, the suite has to start as it would without it rather than not at
// all. The recipe is printed and not run, with stand-ins for uname and
// taskpolicy, so each case is held on GitHub's Linux machines too.
func TestTheTestTargetGivesWayOnDiskUseOnlyWhereItCan(t *testing.T) {
	t.Parallel()

	requireTool(t, "make")
	for name, test := range map[string]struct {
		system, taskpolicy string
		yields             bool
	}{
		"macOS":                         {"Darwin", "exit 0", true},
		"macOS that refuses taskpolicy": {"Darwin", "exit 1", false},
		"another system":                {"Linux", "exit 0", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			bin := t.TempDir()
			for program, body := range map[string]string{"uname": "echo " + test.system, "taskpolicy": test.taskpolicy} {
				if err := os.WriteFile(filepath.Join(bin, program), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			command := exec.Command("make", "-n", "test", "GO=the-go-command")
			command.Dir = repositoryRoot
			command.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
			output, err := command.CombinedOutput()
			if err != nil {
				t.Fatalf("make -n test: %v: %s", err, output)
			}
			started := 0
			for line := range strings.Lines(string(output)) {
				line = strings.TrimSpace(line)
				if !strings.HasSuffix(line, "|| failed=1; \\") {
					continue
				}
				started++
				want := "the-go-command test "
				if test.yields {
					want = "taskpolicy -d throttle " + want
				}
				if !strings.HasPrefix(line, want) {
					t.Errorf("make test starts the suite with %q, want it to begin %q", line, want)
				}
			}
			if started != 2 {
				t.Errorf("make test starts the suite in %d places, want the 2 this test reads; output:\n%s", started, output)
			}
		})
	}
}
