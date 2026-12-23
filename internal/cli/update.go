package cli

// `yoyo update`: asking one product to take up its newest installed build.
//
// The product already moves onto a build installed over it by itself
// (internal/supervise/update.go says how), so this command records nothing,
// stops nothing and signals nothing. It reads the supervisor's record, and the
// binary the product's launch agent names, and says how far that move has got:
// on the newest build, still moving and what it waits on, not moving while a
// release is being cut, or not able to move. `yoyo director update` runs it in
// every factory at once (docs/designs/director.md, section 5).

import (
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/launchd"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/supervise"
)

// launchAgentBinary names the binary a product's launch agent starts its
// supervisor from, and nothing where there is no agent. It is a variable so a
// test can name a binary of its own.
var launchAgentBinary = func(agent *launchd.Agent) string {
	if agent == nil {
		return ""
	}
	content, found, err := agent.Installed()
	if err != nil || !found {
		return ""
	}
	args, err := launchd.ProgramArguments(content)
	if err != nil || len(args) == 0 {
		return ""
	}
	return args[0]
}

func runUpdate(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("update", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "update does not accept positional arguments")
		printUpdateUsage(stderr)
		return 2
	}
	p, err := openProduct(*configPath)
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, fmt.Errorf("update failed: %w", err))
	}
	update, err := p.update(time.Now())
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, fmt.Errorf("update failed: %w", err))
	}
	if *jsonOutput {
		if code := writeJSON(stdout, stderr, update); code != 0 {
			return code
		}
	} else {
		fmt.Fprintf(stdout, "%s: %s\n", update.Product, update.Says)
		for _, note := range update.Notes {
			fmt.Fprintf(stdout, "  note: %s\n", note)
		}
	}
	switch update.State {
	case supervise.MoveRefused, supervise.MoveCannot:
		return 1
	}
	return 0
}

// update reads where the product's move onto its newest installed build
// stands.
func (p *product) update(now time.Time) (supervise.Update, error) {
	running, err := p.store.Running()
	if err != nil {
		return supervise.Update{}, fmt.Errorf("whether the supervisor is running could not be read: %w", err)
	}
	recorded, found, err := p.store.Load()
	if err != nil {
		return supervise.Update{}, fmt.Errorf("the supervisor's record could not be read: %w", err)
	}
	unread := ""
	if running && found && runtime.GOOS == "darwin" {
		unread = unreadBuild(launchAgentBinary(p.agent), recorded, now)
	}
	return supervise.UpdateStanding(p.resolved.Config.Product.ID, recorded, found, running, unread), nil
}

// unreadBuild is the build of the binary at path where it was written after
// the supervisor last read its binary, within supervise.UnreadAfter of now,
// and names a build the record does not: a build installed a moment ago that
// the supervisor's next look takes up. Anything else is nothing, and the
// record's own reading stands.
func unreadBuild(path string, recorded runstate.Supervision, now time.Time) string {
	if path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil || !info.ModTime().After(recorded.DeployedAt) || now.Sub(info.ModTime()) > supervise.UnreadAfter {
		return ""
	}
	revision, err := supervise.Revision(path)
	if err != nil || revision == "" || revision == recorded.Deployed {
		return ""
	}
	return revision
}

func printUpdateUsage(writer io.Writer) {
	fmt.Fprintln(writer, strings.TrimSpace(`
Usage: yoyo update [--config path] [--json]

Asks this product to take up the newest build installed over it, and says how
far that has got. The product already moves by itself once a build is
installed: its scheduler starts nothing new, lets the runs it has in flight
finish within execution.redeploy_drain_limit, and moves itself; the supervisor
moves the dashboard and the Slack process, then itself. So this command
records nothing, stops nothing, and builds or installs nothing; it says one of:

  on the newest build   every part that says which build it runs is on it
  moving                what each part still waits on
  not moving            a release is being cut; it moves once the cut has
                        finished (exit status 1)
  cannot move           the product is not running, or which build it runs
                        or has installed cannot be told (exit status 1)

Run it again to see the move go on, or run `+"`yoyo director update`"+` to ask
every factory on this machine at once and follow each one.`))
}
