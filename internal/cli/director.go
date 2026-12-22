package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
)

// newDirectorReader is the reader `yoyo director status` uses, a variable so
// a test can put a reader with its own runner in its place.
var newDirectorReader = func() (director.Reader, error) {
	self, err := os.Executable()
	if err != nil {
		return director.Reader{}, fmt.Errorf("which binary this is could not be read: %w", err)
	}
	reader := director.Reader{Self: self, Run: director.RunCommand}
	if runtime.GOOS == "darwin" {
		reader.Locate = director.LaunchAgent
	}
	return reader, nil
}

func runDirector(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printDirectorUsage(stdout)
		return 0
	}
	switch args[0] {
	case "status":
		return directorStatus(ctx, args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown director command %q\n\n", args[0])
		printDirectorUsage(stderr)
		return 2
	}
}

// directorStatus shows every factory on this machine in one of the director's
// five states, each read through its own status command.
func directorStatus(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("director status", flag.ContinueOnError)
	flags.SetOutput(stderr)
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON, with each factory's whole status answer")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "director status does not accept positional arguments")
		return 2
	}
	reader, err := newDirectorReader()
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	report, err := reader.Status(ctx, director.LoadConfig)
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	if *jsonOutput {
		return writeJSON(stdout, stderr, report)
	}
	fmt.Fprint(stdout, report.Render(time.Local))
	return 0
}

func printDirectorUsage(writer io.Writer) {
	fmt.Fprintln(writer, strings.TrimSpace(`
Usage: yoyo director status [--json]

The director shows every factory on this machine in one place: every project
`+"`yoyo project list`"+` names, less any its configuration leaves out.

  status            read every factory through its own `+"`yoyo status --json`"+`,
                    run with the binary its supervisor runs from, and show each
                    in one state: Not readable, Stopped, Paused, Stuck, Working,
                    or Idle, with its four status lines in brief

status options:
  --json            emit machine-readable JSON, with each factory's whole
                    status answer under it

Each factory is read with the binary and configuration its launch agent
names, or with this binary where it has none, at most four at once. It is
shown as Not readable where its launch agent names a binary that is not there
or no configuration, or where its status command fails, gives no answer
within 30 seconds, or answers with something that cannot be read.

The director's configuration is director/config.yaml in the machine home. It
may leave projects out by id:

  leave_out:
    - calc`))
}
