package cli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/launchd"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Running the one dashboard beside the director's watch
// (docs/designs/one-dashboard.md, section 5). On macOS the one dashboard is
// kept running by a launch agent of its own, which `yoyo director start`
// installs, from the binary it is run from, after it has moved the watch onto
// that binary, and `yoyo director stop` boots out and removes. That property
// list is also the one answer to whether the director runs the one dashboard
// for a machine home, which is what makes `machine` the default for a factory
// there (OneDashboardRuns); nothing else is written to say so.

// oneDashboardLogFile is the one dashboard's log, beside the watch's in the
// director's directory. A launched one dashboard never prints its token, so
// the log holds none.
const oneDashboardLogFile = "dashboard.log"

// oneDashboardLaunchedFlag is the argument the launch agent starts the one
// dashboard with: its output goes to a log, so it prints no token, and it
// moves onto a new build by exiting for its agent to start it again.
const oneDashboardLaunchedFlag = "--launched"

// oneDashboardAgent is the one dashboard's launch agent, nil where there is no
// launchd. A variable so a test can put its own in place.
var oneDashboardAgent = func() *launchd.Agent {
	if runtime.GOOS != "darwin" {
		return nil
	}
	return launchd.DirectorDashboardAgent(launchd.Controller{Runner: execution.OSProcessRunner{}, UserHomeDir: os.UserHomeDir, Getuid: os.Getuid})
}

// OneDashboardRuns reports whether the one dashboard's launch agent is
// installed for the machine home this process resolves. It reads one file and
// runs nothing, because every reader of a factory's dashboard setting asks it
// (config.OneDashboardRuns). Off macOS there is no such agent, so the answer
// is no and a factory's dashboard serves its own page by default.
func OneDashboardRuns(getenv func(string) string, userHomeDir func() (string, error), goos string) bool {
	if goos != "darwin" {
		return false
	}
	root, err := runstate.ResolveRoot(getenv, userHomeDir, goos)
	if err != nil {
		return false
	}
	return launchd.DirectorDashboardAgent(launchd.Controller{UserHomeDir: userHomeDir}).RunsFor(root.Path)
}

// oneDashboardSpec is the property list the one dashboard's agent is
// installed with: the same binary and environment as the watch's, run in the
// machine home it covers.
func oneDashboardSpec(agent *launchd.Agent, self, home string) []byte {
	return launchd.Render(launchd.Spec{
		Label:            agent.Label,
		Program:          self,
		Args:             []string{"director", "dashboard", oneDashboardLaunchedFlag},
		WorkingDirectory: home,
		Log:              filepath.Join(home, director.DirectoryName, oneDashboardLogFile),
		Environment:      launchd.Environment(os.Environ()),
	})
}

// installOneDashboard installs the one dashboard's agent from self where it
// is missing or different, and has launchd run it: a dashboard already
// running from a property list that changed is booted out first, so it comes
// back on the binary the list now names.
func installOneDashboard(ctx context.Context, agent *launchd.Agent, self, home string) error {
	wanted := oneDashboardSpec(agent, self, home)
	installed, found, err := agent.Installed()
	if err != nil {
		return err
	}
	loaded, err := agent.Loaded(ctx)
	if err != nil {
		return err
	}
	if !found || !launchd.Same(installed, wanted) {
		if loaded {
			if err := agent.Bootout(ctx); err != nil {
				return err
			}
			loaded = false
		}
		if err := agent.Install(wanted); err != nil {
			return err
		}
	}
	if loaded {
		return agent.Kickstart(ctx)
	}
	return agent.Bootstrap(ctx)
}

// removeOneDashboard stops the one dashboard and removes its agent, so the
// factories here go back to serving their own page by default.
func removeOneDashboard(ctx context.Context, agent *launchd.Agent) error {
	loaded, err := agent.Loaded(ctx)
	if err != nil {
		return err
	}
	if loaded {
		if err := agent.Bootout(ctx); err != nil {
			return err
		}
	}
	return agent.Remove()
}
