package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/launchd"
	"github.com/mason-bryant/yoyodyne/internal/redeploy"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/slack"
)

// The director's watch as commands: `yoyo director start` runs it, kept
// running by its own launch agent on macOS and detached elsewhere, and
// `yoyo director stop` ends it (docs/designs/director.md, sections 1 and 3).
// Its lease, in the director's directory of the machine home, makes it one
// watch per machine, and it names the process holding it, so a second start
// is refused saying which process is the watch.

// directorWatchLabel names the watch's lease, so a failure to take or let go
// of it says which.
const directorWatchLabel = "director's watch"

// directorStartWait is how long `yoyo director start` waits for the watch it
// started to take its lease, so it can say which process it is, and how long
// `yoyo director stop` waits for it to let the lease go. A variable so a test
// waits less.
var directorStartWait = 10 * time.Second

// directorLeaseWait is how long a starting watch keeps trying for its lease
// before it takes another process holding it as a second watch
// (takeDirectorLease). A variable so a test can shorten it.
var directorLeaseWait = 3 * time.Second

// directorLeaseRefused is called each time takeDirectorLease finds the lease
// held and is about to try again. It is nil except in a test, which uses it to
// let the lease go only once the watch has been refused, rather than after a
// timer a busy machine could outrun.
var directorLeaseRefused func()

// Variables so a test can put its own in place: the longest the watch sleeps
// between readings, the binary it re-executes into a new build from, how it
// tells the operator,
// the launch agent it is kept running by (nil where there is no launchd), and
// how it is started detached where there is no launch agent.
var (
	directorInterval = director.Interval
	// directorReadEvery is director.ReadEvery, and directorReadAgain
	// director.ReadAgainAfter, where left zero: a test of the watch's loop sets
	// them, and nothing else does.
	directorReadEvery, directorReadAgain time.Duration
	directorRunning                      = redeploy.Running
	directorTeller                       = func() director.Teller {
		return director.Teller{Desktop: runtime.GOOS == "darwin", Run: director.RunCommand}
	}
	directorAgent = func() *launchd.Agent {
		if runtime.GOOS != "darwin" {
			return nil
		}
		return launchd.DirectorAgent(launchd.Controller{Runner: execution.OSProcessRunner{}, UserHomeDir: os.UserHomeDir, Getuid: os.Getuid})
	}
	directorLauncher slack.Launcher = slack.DetachedLauncher{}
)

// directorHome is the machine home, as `yoyo project list --json` names it.
func directorHome(ctx context.Context, reader director.Reader) (string, error) {
	listing, err := reader.Projects(ctx)
	if err != nil {
		return "", err
	}
	return listing.Home, nil
}

func directorLease(home string) string {
	return filepath.Join(home, director.DirectoryName, director.LeaseFile)
}

// directorWatchHolder is the process holding the watch's lease and when it took
// it, and zero where none does. It finds out by taking the lease for an instant
// and letting it go, so a watch starting at that instant may be refused once;
// the watch waits that out (directorLeaseWait).
func directorWatchHolder(home string) (int, time.Time, error) {
	lease, held, err := runstate.TryLeasePath(directorLease(home), directorWatchLabel)
	if err != nil {
		return 0, time.Time{}, err
	}
	if held {
		return 0, time.Time{}, lease.Release()
	}
	pid, started, err := runstate.LeaseHolderPID(directorLease(home))
	if err != nil {
		return 0, time.Time{}, err
	}
	if pid == 0 {
		// Held by a watch that has not yet written its id: still a watch.
		pid = -1
	}
	return pid, started, nil
}

// takeDirectorLease takes the watch's lease, trying again for up to
// directorLeaseWait. A check that the watch is running — `yoyo director
// status`, `start` saying which process it started, `stop` waiting for it to
// end — holds the lease for an instant, and a watch refused at that instant
// would exit cleanly and stay down, because its launch agent restarts it only
// after a failed exit. Only a lease still held after the wait is another watch.
func takeDirectorLease(ctx context.Context, home string) (*runstate.Lease, bool, error) {
	deadline := time.Now().Add(directorLeaseWait)
	for {
		lease, held, err := runstate.TryLeasePathNamingHolder(directorLease(home), directorWatchLabel)
		if err != nil || held || !time.Now().Before(deadline) || ctx.Err() != nil {
			return lease, held, err
		}
		if directorLeaseRefused != nil {
			directorLeaseRefused()
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func refusedSecondWatch(stdout io.Writer, pid int) int {
	if pid > 0 {
		fmt.Fprintf(stdout, "director start refused: the director's watch is already running as pid %d; nothing was started\n", pid)
	} else {
		fmt.Fprintln(stdout, "director start refused: the director's watch is already running; nothing was started")
	}
	// Exits cleanly: a launch agent that read a refusal as a failure would
	// start another every few seconds for as long as the first one ran.
	return 0
}

func directorStart(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("director start", flag.ContinueOnError)
	flags.SetOutput(stderr)
	foreground := flags.Bool("foreground", false, "run the watch in this process rather than through its launch agent")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "director start does not accept positional arguments")
		return 2
	}
	reader, err := directorReaderFor("yoyo director start")
	if err != nil {
		fmt.Fprintf(stderr, "director start failed: %v\n", err)
		return 1
	}
	home, err := directorHome(ctx, reader)
	if err != nil {
		fmt.Fprintf(stderr, "director start failed: %v\n", err)
		return 1
	}
	if *foreground {
		return runDirectorWatch(ctx, reader, home, stdout, stderr)
	}
	pid, _, err := directorWatchHolder(home)
	if err != nil {
		fmt.Fprintf(stderr, "director start failed: %v\n", err)
		return 1
	}
	agent := directorAgent()
	// A watch its launch agent runs is moved onto the binary this start is run
	// from, before the one dashboard is installed from that same binary: a
	// watch left on an older build could refuse a director configuration the
	// one dashboard's build writes keys into (docs/designs/one-dashboard.md,
	// section 5). A watch running any other way is never a second one to start.
	if pid != 0 && (agent == nil || !directorAgentLoaded(ctx, agent)) {
		return refusedSecondWatch(stdout, pid)
	}
	log := filepath.Join(home, director.DirectoryName, director.LogFile)
	if agent != nil {
		if err := startDirectorAgent(ctx, agent, reader.Self, home, log, pid != 0); err != nil {
			fmt.Fprintf(stderr, "director start failed: %v\n", err)
			return 1
		}
		if pid != 0 {
			fmt.Fprintf(stdout, "moved the director's watch, which was running as pid %d, onto the build at %s through its launch agent %s%s, logging to %s\n", pid, reader.Self, agent.Label, startedAs(ctx, home, pid), log)
		} else {
			fmt.Fprintf(stdout, "started the director's watch through its launch agent %s%s, logging to %s\n", agent.Label, startedAs(ctx, home, 0), log)
		}
		if dashboard := oneDashboardAgent(); dashboard != nil {
			restarted, err := installOneDashboard(ctx, dashboard, reader.Self, home)
			if err != nil {
				fmt.Fprintf(stderr, "director start failed: the director's watch is running, and the one dashboard could not be started: %v\n", err)
				return 1
			}
			if restarted {
				fmt.Fprintf(stdout, "restarted the one dashboard on the same build through its launch agent %s, so it reads director/config.yaml as it is now, logging to %s; it has a new token, which `yoyo director dashboard token` prints and each open page asks for once\n", dashboard.Label, filepath.Join(home, director.DirectoryName, oneDashboardLogFile))
				dashboardPeopleSaid(ctx, home, stdout, stderr)
				return 0
			}
			fmt.Fprintf(stdout, "started the one dashboard from the same build through its launch agent %s, logging to %s; `yoyo director dashboard token` prints its token, and every factory here that does not state services.dashboard.serve now serves it alone\n", dashboard.Label, filepath.Join(home, director.DirectoryName, oneDashboardLogFile))
			dashboardPeopleSaid(ctx, home, stdout, stderr)
		}
		return 0
	}
	if _, err := directorLauncher.Launch(slack.Launch{
		Program: reader.Self,
		Args:    []string{"director", "start", "--foreground"},
		Dir:     home,
		Env:     slack.WithoutSecrets(os.Environ()),
		LogRoot: home,
		Log:     director.DirectoryName + "/" + director.LogFile,
	}); err != nil {
		fmt.Fprintf(stderr, "director start failed: start the director's watch: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "started the director's watch%s, logging to %s\n", startedAs(ctx, home, 0), log)
	return 0
}

// directorAgentLoaded reports whether launchd holds the watch's job; a
// question launchctl cannot answer reads as no.
func directorAgentLoaded(ctx context.Context, agent *launchd.Agent) bool {
	loaded, err := agent.Loaded(ctx)
	return err == nil && loaded
}

// startDirectorAgent installs the watch's launch agent where it is missing or
// different, and has launchd start it. With restart, a watch already running
// from an unchanged property list is stopped and started again, so it runs the
// binary as it now is.
func startDirectorAgent(ctx context.Context, agent *launchd.Agent, self, home, log string, restart bool) error {
	wanted := launchd.Render(launchd.Spec{
		Label:            agent.Label,
		Program:          self,
		Args:             []string{"director", "start", "--foreground"},
		WorkingDirectory: home,
		Log:              log,
		Environment:      launchd.Environment(os.Environ()),
	})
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
	if loaded && restart {
		return agent.Restart(ctx)
	}
	if loaded {
		return agent.Kickstart(ctx)
	}
	return agent.Bootstrap(ctx)
}

// startedAs waits, bounded, for the watch just started to take its lease, and
// says which process it is. A watch that was running as previous is waited
// out, so the process named is the one that replaced it.
func startedAs(ctx context.Context, home string, previous int) string {
	deadline := time.Now().Add(directorStartWait)
	for time.Now().Before(deadline) && ctx.Err() == nil {
		if pid, _, err := directorWatchHolder(home); err == nil && pid > 0 && pid != previous {
			return fmt.Sprintf(" as pid %d", pid)
		}
		time.Sleep(100 * time.Millisecond)
	}
	return ""
}

// runDirectorWatch is the watch itself: it holds the lease, reads each factory
// five minutes after its last reading ended, or one minute after one that first
// found it stopped (director.ReadEvery, director.ReadAgainAfter), and moves onto a new build the way the supervisor
// does, by letting its lease go and re-executing into the binary written over
// it.
func runDirectorWatch(ctx context.Context, reader director.Reader, home string, stdout, stderr io.Writer) int {
	lease, held, err := takeDirectorLease(ctx, home)
	if err != nil {
		fmt.Fprintf(stderr, "director start failed: %v\n", err)
		return 1
	}
	if !held {
		pid, _, _ := runstate.LeaseHolderPID(directorLease(home))
		return refusedSecondWatch(stdout, pid)
	}
	defer lease.Release()
	// Every factory command the watch runs names the watch, whichever command
	// started it.
	reader.OnBehalfOf = director.WatchCaller
	self, selfErr := directorRunning()
	watch := &director.Watch{Reader: reader, Load: director.LoadConfig, Tell: directorTeller().Tell, Zone: time.Local, Log: stderr, Wake: directorWaker(reader, home, stderr), Every: directorReadEvery, Again: directorReadAgain}
	// A slow factory's read runs on past a reading, so the watch ends those
	// still running whenever it stops, leaving no factory command behind.
	defer watch.Stop()
	fmt.Fprintf(stderr, "director watch: running as pid %d, reading each factory %s after its last reading ended, or %s after one that first finds it stopped\n", os.Getpid(), director.ReadEvery, director.ReadAgainAfter)
	for {
		if err := watch.Pass(ctx); err != nil && ctx.Err() == nil {
			fmt.Fprintf(stderr, "director watch: this reading failed, and the next one is in %s: %v\n", watch.Next(), err)
		}
		if self != nil {
			if replaced, err := self.Replaced(); err == nil && replaced {
				watch.Stop()
				if err := lease.Release(); err != nil {
					fmt.Fprintf(stderr, "director watch: %v\n", err)
				}
				fmt.Fprintf(stderr, "director watch: re-executing %s to take up the build written over it\n", self.Path())
				err := self.Take(self.Args())
				// Exits non-zero so the launch agent starts it again from the new build.
				fmt.Fprintf(stderr, "director watch: let its lease go to take up the new build and could not re-execute: %v; the launch agent starts it again\n", err)
				return 1
			}
		} else if selfErr != nil && !errors.Is(selfErr, redeploy.ErrUnsupported) {
			fmt.Fprintf(stderr, "director watch: which binary this is could not be read, so it will not move onto a new build by itself: %v\n", selfErr)
			selfErr = nil
		}
		timer := time.NewTimer(min(watch.Next(), directorInterval))
		select {
		case <-ctx.Done():
			timer.Stop()
			fmt.Fprintln(stderr, "director watch: asked to stop; stopping")
			return 0
		case <-timer.C:
		}
	}
}

// directorStop ends the watch: through its launch agent where launchd holds
// it, removing that agent's property list so nothing starts the watch again
// until the next `yoyo director start`, and otherwise by asking the process
// holding its lease to stop.
func directorStop(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("director stop", flag.ContinueOnError)
	flags.SetOutput(stderr)
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "director stop does not accept positional arguments")
		return 2
	}
	reader, err := directorReaderFor("yoyo director stop")
	if err != nil {
		fmt.Fprintf(stderr, "director stop failed: %v\n", err)
		return 1
	}
	home, err := directorHome(ctx, reader)
	if err != nil {
		fmt.Fprintf(stderr, "director stop failed: %v\n", err)
		return 1
	}
	// The one dashboard is stopped and its agent removed first, so the
	// factories here go back to serving their own page by default whatever
	// becomes of the watch.
	if dashboard := oneDashboardAgent(); dashboard != nil {
		if err := removeOneDashboard(ctx, dashboard); err != nil {
			fmt.Fprintf(stderr, "director stop failed: the one dashboard could not be stopped: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "the one dashboard is stopped and its launch agent %s removed, so every factory here that does not state services.dashboard.serve serves its own page again\n", dashboard.Label)
	}
	// The watch's launch agent is booted out and its property list removed, so
	// launchd does not start the watch again at the next login; `yoyo director
	// start` installs it again where it is missing (startDirectorAgent).
	if agent := directorAgent(); agent != nil {
		if loaded, err := agent.Loaded(ctx); err == nil && loaded {
			if err := agent.Bootout(ctx); err != nil {
				fmt.Fprintf(stderr, "director stop failed: %v\n", err)
				return 1
			}
		}
		_, installed, err := agent.Installed()
		if err == nil && installed {
			err = agent.Remove()
		}
		if err != nil {
			fmt.Fprintf(stderr, "director stop failed: the director's watch's launch agent %s could not be removed, so it would start the watch again at the next login: %v\n", agent.Label, err)
			return 1
		}
		if installed {
			fmt.Fprintf(stdout, "the director's watch's launch agent %s is removed, so it does not start the watch at the next login\n", agent.Label)
		}
	}
	pid, _, err := directorWatchHolder(home)
	if err != nil {
		fmt.Fprintf(stderr, "director stop failed: %v\n", err)
		return 1
	}
	if pid > 0 {
		process, err := os.FindProcess(pid)
		if err == nil {
			err = process.Signal(syscall.SIGTERM)
		}
		if err != nil && !errors.Is(err, os.ErrProcessDone) {
			fmt.Fprintf(stderr, "director stop failed: ask pid %d to stop: %v\n", pid, err)
			return 1
		}
	}
	deadline := time.Now().Add(directorStartWait)
	for {
		holder, _, err := directorWatchHolder(home)
		if err == nil && holder == 0 {
			if pid > 0 {
				fmt.Fprintf(stdout, "the director's watch, which was running as pid %d, is stopped\n", pid)
			} else {
				fmt.Fprintln(stdout, "the director's watch was not running")
			}
			fmt.Fprintln(stdout, "nothing starts the director's watch or the one dashboard again, at login or otherwise, until `yoyo director start` is run")
			return 0
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			fmt.Fprintf(stderr, "director stop failed: the director's watch was asked to stop and still holds its lease after %s\n", directorStartWait)
			return 1
		}
		time.Sleep(100 * time.Millisecond)
	}
}
