package main

import (
	"context"
	"fmt"
	"os"
	"runtime"

	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/cli"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/shutdown"
	"github.com/mason-bryant/yoyodyne/internal/supervise"
)

// version is what the linker stamps into a release build and what "make build"
// fills with a git description. It stays a plain constant initializer because
// that is what "go build -ldflags -X" can overwrite. A binary from
// "go install" has no stamp, so buildinfo resolves the rest.
var version = "dev"

// A stop signal cancels the command and, where the command does not stop on the
// cancellation, ends the process anyway. See the shutdown package for why the
// cancellation on its own turned out not to be enough.
func main() {
	// First, before anything here can start a process: what this process already
	// has as children is what tells the sessions a part started before moving
	// onto this build from the ones it starts now. It is here rather than in
	// each part so that every part that moves has it.
	if err := supervise.CollectInherited(); err != nil {
		fmt.Fprintf(os.Stderr, "sessions this process started before it moved onto this build are not cleared from the process table as they end: %v\n", err)
	}
	ctx, stop := shutdown.Answering(context.Background(), os.Stderr)
	cli.KeepTrackerCalls(os.Args[1:])
	// Whether the director runs the one dashboard decides a factory's
	// services.dashboard.serve where the factory states none. It is read off
	// this machine, so it is set here, for the executable, and never by a
	// test, which loads every configuration as `own` unless it says otherwise.
	config.OneDashboardRuns = func() bool { return cli.OneDashboardRuns(os.Getenv, os.UserHomeDir, runtime.GOOS) }
	code := cli.RunContext(ctx, os.Args[1:], os.Stdout, os.Stderr, buildinfo.Resolve(version))
	stop()
	os.Exit(code)
}
