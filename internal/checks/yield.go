package checks

import (
	"os"
	"runtime"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// A check run with Request.Yield is started at a lower priority than the
// harness's own processes, so that it takes the machine's spare time rather
// than the time the tracker's calls need.
//
// The supervisor's whole-module run on main (internal/maincheck) is the case
// it is for. That run keeps every core busy and the machine paging for twenty
// minutes and more, and while it ran every tracker call took about seven times
// as long as at any other hour, so the harness's line of calls filled and
// listings of open and ready work waited past their 10-second bound
// (docs/history/diagnoses/yoyodyne-ifd-428-126-4-24-slow-listings.md, "What was left:
// the run of checks on main"). A check of a developer's change is not run this
// way: its time is part of the run waiting on it.
//
// On macOS the check runs under taskpolicy with the utility clamp and its disk
// reads and writes throttled behind everyone else's. Utility still runs on
// every core when they are free. The background clamp, which keeps a process
// to the efficiency cores, protected the tracker more in the measurement, but
// it would leave a suite that fills every core in twenty minutes a fraction of
// the machine, against a per-check limit of two hours and Go's own 43-minute
// test limit here. Elsewhere it runs under nice. Where the program is missing the check starts
// as it would have, because a slower tracker is better than a check that never
// ran.
const (
	taskpolicyPath = "/usr/sbin/taskpolicy"
	nicePath       = "/usr/bin/nice"
)

// yielding answers command started at the lower priority Request.Yield asks for.
func yielding(command execution.Command) execution.Command {
	return yieldingOn(runtime.GOOS, executable, command)
}

// yieldingOn is yielding for the operating system goos, where has says whether
// a program is there to run.
func yieldingOn(goos string, has func(string) bool, command execution.Command) execution.Command {
	var prefix []string
	switch {
	case goos == "darwin" && has(taskpolicyPath):
		prefix = []string{"-c", "utility", "-d", "throttle"}
		command.Args = append(append(append(prefix, "--"), command.Name), command.Args...)
		command.Name = taskpolicyPath
	case goos != "darwin" && has(nicePath):
		prefix = []string{"-n", "10"}
		command.Args = append(append(prefix, command.Name), command.Args...)
		command.Name = nicePath
	}
	return command
}

func executable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}
