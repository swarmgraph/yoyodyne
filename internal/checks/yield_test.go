package checks

import (
	"context"
	"runtime"
	"slices"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// A check asked to yield is started under the operating system's program for a
// lower priority, with the command it would have run whole after it; one not
// asked is started exactly as before. The supervisor's whole run on main is the
// one that asks, because at its own priority it slowed every tracker call.
func TestACheckAskedToYieldStartsAtALowerPriorityAndOthersStartAsBefore(t *testing.T) {
	t.Parallel()

	wrapper := nicePath
	if runtime.GOOS == "darwin" {
		wrapper = taskpolicyPath
	}
	for _, yield := range []bool{false, true} {
		process := &recordingRunner{}
		_, _, err := (Runner{Process: process}).Run(context.Background(), Request{
			RunID: "main-check-0123456789ab", Directory: t.TempDir(),
			Commands: []string{"make race"}, Yield: yield,
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := process.command
		if !yield || !executable(wrapper) {
			if got.Name != "/bin/sh" || !slices.Equal(got.Args, []string{"-c", "make race"}) {
				t.Fatalf("yield %v: started %s %q; want /bin/sh -c make race as before", yield, got.Name, got.Args)
			}
			continue
		}
		if got.Name != wrapper {
			t.Fatalf("a check asked to yield was started at the harness's own priority: %s %q", got.Name, got.Args)
		}
		if tail := got.Args[len(got.Args)-3:]; !slices.Equal(tail, []string{"/bin/sh", "-c", "make race"}) {
			t.Fatalf("a check asked to yield ends %q; want the check's own command whole", tail)
		}
	}
}

// On macOS a yielding check runs under taskpolicy with the utility clamp, which
// keeps every core, and its disk use throttled; elsewhere under nice; and where
// the program is missing it starts as it would have.
func TestAYieldingCheckUsesTaskpolicyOnMacOSNiceElsewhereAndNothingWhereNeitherIsThere(t *testing.T) {
	t.Parallel()

	command := execution.Command{Name: "/bin/sh", Args: []string{"-c", "make race"}}
	present := func(string) bool { return true }
	missing := func(string) bool { return false }
	cases := []struct {
		goos string
		has  func(string) bool
		name string
		args []string
	}{
		{"darwin", present, taskpolicyPath, []string{"-c", "utility", "-d", "throttle", "--", "/bin/sh", "-c", "make race"}},
		{"linux", present, nicePath, []string{"-n", "10", "/bin/sh", "-c", "make race"}},
		{"darwin", missing, "/bin/sh", []string{"-c", "make race"}},
		{"linux", missing, "/bin/sh", []string{"-c", "make race"}},
	}
	for _, c := range cases {
		got := yieldingOn(c.goos, c.has, command)
		if got.Name != c.name || !slices.Equal(got.Args, c.args) {
			t.Fatalf("%s: %s %q; want %s %q", c.goos, got.Name, got.Args, c.name, c.args)
		}
	}
	if command.Name != "/bin/sh" || !slices.Equal(command.Args, []string{"-c", "make race"}) {
		t.Fatalf("the command given was changed: %s %q", command.Name, command.Args)
	}
}
