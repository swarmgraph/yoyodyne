package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"strings"
	"sync"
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

// directorReaderFor is the reader for one director command, naming the command
// to every factory command it runs, so a factory's `yoyo status` records its
// tracker calls as made for that command (director.OnBehalfOfVariable).
func directorReaderFor(command string) (director.Reader, error) {
	reader, err := newDirectorReader()
	reader.OnBehalfOf = command
	return reader, err
}

func runDirector(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printDirectorUsage(stdout)
		return 0
	}
	switch args[0] {
	case "status":
		return directorStatus(ctx, args[1:], stdout, stderr)
	case "waiting":
		return directorWaiting(ctx, args[1:], stdout, stderr)
	case "documents":
		return directorDocuments(ctx, args[1:], stdout, stderr)
	case "update":
		return directorUpdate(ctx, args[1:], stdout, stderr)
	case "changes":
		return directorChanges(ctx, args[1:], stdout, stderr)
	case "chat":
		return directorChat(ctx, args[1:], stdout, stderr)
	case "start":
		return directorStart(ctx, args[1:], stdout, stderr)
	case "stop":
		return directorStop(ctx, args[1:], stdout, stderr)
	case "dashboard":
		return directorDashboard(ctx, args[1:], stdout, stderr)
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
	reader, err := directorReaderFor("yoyo director status")
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	reader.Still = stillBeingRead(stderr, "status", director.ReadLimit)
	report, err := reader.Status(ctx, director.LoadConfig)
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	// The watch reads each factory every five minutes and keeps no copy of
	// what it read beyond what it told the operator, so this command reads
	// them itself either way, and says whether the watch is running.
	if pid, started, err := directorWatchHolder(report.Home); err == nil && pid != 0 {
		report.WatchRunning = true
		report.Watch = director.WatchRunning
		if pid > 0 {
			report.WatchPID = pid
			since := ""
			if !started.IsZero() {
				report.WatchStarted = started
				since = ", started " + started.In(time.Local).Format("2006-01-02 15:04 MST")
			}
			report.Watch = fmt.Sprintf("The director's watch is running as pid %d%s. %s", pid, since, director.ReadJustNow)
		}
	}
	if spent, err := director.LoadSpend(report.Home); err == nil {
		report.AIDirector = &spent
	} else {
		fmt.Fprintf(stderr, "director status: %v\n", err)
	}
	if *jsonOutput {
		return writeJSON(stdout, stderr, report)
	}
	fmt.Fprint(stdout, report.Render(time.Local))
	return 0
}

// directorWaiting lists the decisions each factory's own status says wait on
// the operator, counting its other entries in one line and listing them too
// under --all; --json carries every entry, each marked. It takes none of them, and the director has no command that
// would: each is taken in its own factory (docs/designs/director.md,
// section 4).
func directorWaiting(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("director waiting", flag.ContinueOnError)
	flags.SetOutput(stderr)
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON, with every entry, each marked as yours or not")
	all := flags.Bool("all", false, "list the entries that are not yours as well")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "director waiting does not accept positional arguments")
		return 2
	}
	reader, err := directorReaderFor("yoyo director waiting")
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	reader.Still = stillBeingRead(stderr, "status", director.ReadLimit)
	report, err := reader.Waiting(ctx, director.LoadConfig)
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	if *jsonOutput {
		return writeJSON(stdout, stderr, report)
	}
	fmt.Fprint(stdout, report.Render(time.Local, *all))
	return 0
}

// directorDocuments shows every factory's document tree, each read through
// that factory's own `yoyo document tree`. It only shows them: it changes no
// document and copies nothing into another factory (docs/designs/director.md,
// section 13).
func directorDocuments(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("director documents", flag.ContinueOnError)
	flags.SetOutput(stderr)
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON, with each factory's whole document tree answer")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "director documents does not accept positional arguments")
		return 2
	}
	reader, err := directorReaderFor("yoyo director documents")
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	reader.Still = stillBeingRead(stderr, "document tree", director.TreeReadLimit)
	report, err := reader.Documents(ctx, director.LoadConfig, *jsonOutput)
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	if *jsonOutput {
		return writeJSON(stdout, stderr, report)
	}
	fmt.Fprint(stdout, report.Render(time.Local))
	return 0
}

// directorSleep is how `yoyo director update` waits between asks, a variable
// so a test can follow the factories without waiting on the clock.
var directorSleep func(ctx context.Context, wait time.Duration) bool

// directorUpdate asks every factory at once, through its own `yoyo update`,
// to take up its newest build, and follows each until it is on it, refuses,
// cannot move, or the follow limit passes. It signals no process and builds
// or installs nothing (docs/designs/director.md, section 5). Each answer that
// changes is printed as it comes, on standard output, or on standard error
// with --json so the JSON stays one answer.
func directorUpdate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("director update", flag.ContinueOnError)
	flags.SetOutput(stderr)
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON once every factory is settled, with progress on standard error")
	follow := flags.Duration("follow", director.FollowLimit, "how long to follow a factory still moving before saying so and stopping")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "director update does not accept positional arguments")
		return 2
	}
	if *follow <= 0 {
		fmt.Fprintln(stderr, "director update: --follow must be longer than nothing")
		return 2
	}
	reader, err := directorReaderFor("yoyo director update")
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	progress := stdout
	if *jsonOutput {
		progress = stderr
	}
	var mu sync.Mutex
	updater := director.Updater{
		Reader: reader,
		Follow: *follow,
		Sleep:  directorSleep,
		Progress: func(moved director.Moved) {
			mu.Lock()
			defer mu.Unlock()
			fmt.Fprintln(progress, director.ProgressLine(moved, time.Local))
		},
	}
	if !*jsonOutput {
		fmt.Fprintln(stdout, "Asking every factory at once to take up its newest build, through its own `yoyo update`. Each finishes its running work first and moves itself; answers follow as they change.")
	}
	report, err := updater.Update(ctx, director.LoadConfig)
	if err != nil {
		return commandFailure(stdout, stderr, *jsonOutput, err)
	}
	code := 0
	if !report.AllOnNewest() {
		code = 1
	}
	if *jsonOutput {
		if written := writeJSON(stdout, stderr, report); written != 0 {
			return written
		}
		return code
	}
	fmt.Fprint(stdout, report.Render(time.Local))
	return code
}

// stillBeingRead says on standard error, while a command waits on a slow
// factory, which factories are still being read and for how long, so the
// command does not go quiet for minutes. Standard error keeps the report on
// standard output, the JSON one included, as it was.
func stillBeingRead(stderr io.Writer, command string, limit time.Duration) func([]director.Slow) {
	return func(still []director.Slow) {
		names := make([]string, 0, len(still))
		for _, slow := range still {
			names = append(names, fmt.Sprintf("%s (for %s)", slow.ID, time.Since(slow.Since).Round(time.Second)))
		}
		fmt.Fprintf(stderr, "Still being read: %s. Each factory's %s command may take %s before it is shown as not readable; the others are read meanwhile.\n",
			strings.Join(names, ", "), command, limit)
	}
}

func printDirectorUsage(writer io.Writer) {
	fmt.Fprintln(writer, strings.TrimSpace(`
Usage: yoyo director status [--json]
       yoyo director waiting [--all] [--json]
       yoyo director documents [--json]
       yoyo director update [--follow duration] [--json]
       yoyo director changes [--json]
       yoyo director chat --message "..." [--json]
       yoyo director start [--foreground]
       yoyo director stop

The director shows every factory on this machine in one place: every project
`+"`yoyo project list`"+` names, less any its configuration leaves out.

  status            read every factory through its own `+"`yoyo status --json`"+`,
                    run with the binary its supervisor runs from, and show each
                    in one state: Not readable, Stopped, Paused, Stuck, Working,
                    or Idle, with its four status lines in brief

  waiting           list, factory by factory, the entries its own status puts
                    on its needs-a-human line that wait on you: what each is,
                    why it is yours in the factory's own words, and the
                    command that takes it in that factory. Each factory's
                    other entries, which wait on a role, are counted in one
                    line. The director takes no decision itself; each is
                    taken in its own factory

  documents         show every factory's document tree, as its own
                    `+"`yoyo document tree`"+` prints it; a factory whose tree
                    cannot be read is shown with the reason. It changes no
                    document and copies nothing between factories

  update            ask every factory at once, through its own `+"`yoyo update`"+`, to
                    take up its newest installed build, and follow each until
                    it is on it, refuses because it is cutting a release,
                    cannot move, or is still moving when --follow runs out.
                    Each factory finishes its running work first and moves
                    itself; the director stops no process and builds or
                    installs nothing

  changes           list every open change that spans products, each part with
                    its factory and its state read live from that factory, and
                    record what each factory's Lead Product Manager made of the
                    request for its part: the item admitted, or why declined.
                    Where an admitted item is not held behind the parts that
                    come first, one further report says so

  chat              say something to the AI director, which coordinates a
                    change that spans products, and print what it says back.
                    Its tools are fixed: read a factory's status, an item or
                    a report through that factory's own commands, read and
                    write the change records, ask a factory for its part and
                    file the follow-up report, and speak to you. None approves
                    anything, changes a document or goal, runs an epic
                    command, deploys, starts or stops a factory, or writes a
                    factory's tracker. The watch also wakes it when a part of
                    an open change is admitted, declined, landed, live or its
                    check failed, or a factory holding a part stops or starts
                    again, gathering what happens within ten minutes into one
                    turn; with no open change only your message wakes it.
                    `+"`yoyo director status`"+` shows what each turn spent and the total

  start             start the director's watch, which reads each factory five
                    minutes after its last reading ended, and one minute after
                    a reading that first finds it Not readable, Stopped,
                    Paused or Stuck after Working or Idle, and tells you when
                    one is in one of those states for two readings in a row,
                    and when it is Working or Idle again; on macOS its launch
                    agent com.yoyodyne.director keeps it running, and the one
                    dashboard's own, com.yoyodyne.director.dashboard, keeps
                    the one dashboard running from the same binary. One watch
                    runs per machine: a start while its launch agent runs it
                    moves it onto this binary first; any other second start
                    is refused, naming its pid
  stop              stop the director's watch, and stop the one dashboard and
                    remove its launch agent

status options:
  --json            emit machine-readable JSON, with each factory's whole
                    status answer under it

waiting options:
  --all             list the entries that are not yours as well, each with
                    which role it waits on
  --json            emit machine-readable JSON with every entry, yours and
                    not, each marked by "yours", and each factory's counts
                    under "yours" and "others"

documents options:
  --json            emit machine-readable JSON, with each factory's whole
                    `+"`yoyo document tree --json`"+` answer under it

Each factory's commands are run with the binary and configuration its launch
agent names, or with this binary where it has none, at most four factories at
once. A factory is shown as Not readable, or its tree as not readable, where
its launch agent names a binary that is not there or no configuration, or
where its command fails, gives no answer within five minutes, or answers with
something that cannot be read. While a factory is slow to answer, each command
says on standard error every 30 seconds that it is still being read, and reads
the others meanwhile; the watch goes on without it, telling nothing about it
until it answers or its five minutes run out.
A factory bound to no repository has no documents to show, and says so. A factory still kept in the earlier home is
read from the repository its worktrees belong to; where nothing names one it
is shown as Kept in the earlier home, with `+"`yoyo home migrate`"+` to move it,
and the watch says so once.

update options:
  --follow          how long to follow a factory still moving, one hour
                    by default; each is asked again every 15 seconds
  --json            emit machine-readable JSON once every factory is
                    settled, with each answer as it changes on standard error

start options:
  --foreground      run the watch in this process, as its launch agent does

The watch tells you in one line: the factory, its state, since when, and
`+"`yoyo director status`"+`. It shows a desktop notification on macOS, and posts
the same line to a Slack incoming webhook where the configuration gives one.
It tells you again every four hours while a factory stays that way, and names
every factory paused on its provider in one message. When the decisions a
factory lists as yours grow, it tells you once, naming the factory, how many
wait, and `+"`yoyo director waiting`"+`. Its readings and alerts ask no AI provider anything; only a turn of the AI director it wakes for an open change does, and none while `+"`yoyo pause`"+` stands. Its log is director/watch.log in the machine home.

The director's configuration is director/config.yaml in the machine home. It
may leave projects out by id, give the Slack webhook, which is never shown,
and name the AI director's model, claude-opus-5-5 where it names none:

  leave_out:
    - calc
  slack_webhook: https://hooks.slack.com/services/...
  model: claude-opus-5-5`))
}
