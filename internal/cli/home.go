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
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func runHome(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printHomeUsage(stderr)
		return 2
	}
	switch args[0] {
	case "migrate":
		return migrateHome(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		printHomeUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown home command %q\n\n", args[0])
		printHomeUsage(stderr)
		return 2
	}
}

// migrateHome moves a home laid out the way earlier builds kept it into the
// machine home, once nothing in it is in flight, and says what it moved and what
// it left behind. docs/designs/machine-home.md is the design, and
// docs/guides/setting-up.md#moving-into-the-machine-home is the operator's account.
func migrateHome(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("home migrate", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration, where there is one)")
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "home migrate does not accept positional arguments")
		return 2
	}
	fail := func(err error) int { return commandFailure(stdout, stderr, *jsonOutput, err) }

	plan, err := planHomeMigration(os.Getenv, os.UserHomeDir, runtime.GOOS)
	if err != nil {
		return fail(err)
	}
	// A move another process is carrying out, or the supervisor's drain before
	// one, is refused before anything else is read.
	underWay, err := runstate.HomeMoveUnderWay(plan.From, plan.To)
	if err != nil {
		return fail(err)
	}
	if len(underWay) > 0 {
		return fail(&runstate.HomeMoveUnderWayError{What: underWay})
	}
	// Both homes are read for what is in flight: a migration run again after one
	// that stopped part way has records on both sides.
	var inFlight []string
	for _, root := range uniqueHomes(plan.From, plan.To) {
		named, err := runstate.HomeInFlight(root)
		if err != nil {
			return fail(err)
		}
		inFlight = append(inFlight, named...)
	}
	if len(inFlight) > 0 {
		return fail(&runstate.InFlightError{Home: plan.From, InFlight: inFlight})
	}
	if plan.Interrupted {
		fmt.Fprintf(stderr, "finishing the move of the state from %s to %s that %s shows was interrupted\n",
			plan.From, plan.To, filepath.Join(plan.To, home.MoveRecordName))
	}

	// The checkout this was run from, where a configuration is found for it, is
	// the one the binding of its product is written from.
	checkouts := map[string]string{}
	var reportProduct domain.ProductID
	var repositoryID string
	if resolved, err := loadConfiguration(*configPath); err == nil {
		reportProduct, repositoryID = resolved.Config.Product.ID, string(resolved.Config.Product.RepositoryID)
		if repository, err := resolvePath(config.ProjectDirectory(resolved.Path), resolved.Config.Product.Repository); err == nil {
			checkouts[string(resolved.Config.Product.ID)] = repository
		}
	} else if *configPath != "" {
		return fail(err)
	}

	// Said before anything moves, on the error stream so a --json answer stays
	// the one document on standard output.
	fmt.Fprintln(stderr, handStartedDashboardWarning)
	now := time.Now()
	by := home.ProcessAccount()
	migration, outcome, err := runstate.CarryOutHomeMove(context.Background(), runstate.HomeMoveOptions{
		MigrateOptions: home.MigrateOptions{
			From:              plan.From,
			To:                plan.To,
			ConfigurationHome: plan.ConfigurationHome,
			MachineFrom:       plan.MachineFrom,
			MachineTo:         plan.MachineTo,
			Checkouts:         checkouts,
			Now:               func() time.Time { return now },
			BoundBy:           by,
		},
		ReportProduct: reportProduct,
		RepositoryID:  repositoryID,
		Build:         buildinfo.Commit(),
		Tried: func(step string, err error, next time.Duration) {
			fmt.Fprintf(stderr, "the step %q failed (%v); trying it again at %s\n", step, err, time.Now().Add(next).Format("15:04 MST"))
		},
	})
	if err != nil {
		var conflict *home.ConflictError
		if !errors.As(err, &conflict) && (len(migration.Moved) > 0 || len(migration.LeftBehind) > 0) {
			reportMigration(stdout, stderr, *jsonOutput, migration)
		}
		return fail(err)
	}
	if outcome.Undone || outcome.UndoFailed {
		return fail(&homeMoveGaveUp{migration: migration, outcome: outcome})
	}
	code := reportMigration(stdout, stderr, *jsonOutput, migration)
	if code == 0 && migration.Failed() {
		return 1
	}
	return code
}

// homeMoveGaveUp is a migration whose step failed past its last try: what was
// done is taken back, or taking it back failed too, and the report says which.
type homeMoveGaveUp struct {
	migration home.Migration
	outcome   home.MoveOutcome
}

func (e *homeMoveGaveUp) Error() string {
	if e.outcome.UndoFailed {
		return fmt.Sprintf("the step %q failed four times (%s), and taking the move back failed too (%s); nothing starts in either home until it is finished: "+
			"%s holds %s, and %s holds %s; once the cause is mended, `%s` finishes it from %s",
			e.outcome.FailedStep, e.outcome.StepError, e.outcome.UndoError, e.migration.From, strings.Join(e.outcome.FromHolds, ", "),
			e.migration.To, strings.Join(e.outcome.ToHolds, ", "), home.MigrateCommand, filepath.Join(e.migration.To, home.MoveRecordName))
	}
	return fmt.Sprintf("the step %q failed four times (%s), so every step already done was taken back and the state is in %s as before; "+
		"the development manager has been sent a report", e.outcome.FailedStep, e.outcome.StepError, e.migration.From)
}

// handStartedDashboardWarning is what the migration says before it moves
// anything. A dashboard started by hand holds no lease the in-flight check can
// see, so one left running goes on reading the earlier home after its records
// have moved. The dashboard the supervisor runs is in flight with the
// supervisor and stops with the product under `yoyo stop`; one started by hand
// is the person's to stop.
const handStartedDashboardWarning = "before anything moves: stop any dashboard you started by hand with `yoyo dashboard`; " +
	"this command cannot see one, and one left running goes on reading the earlier home after its records have moved"

// homeMigrationPlan is which home moves where.
type homeMigrationPlan struct {
	From, To               string
	ConfigurationHome      string
	MachineFrom, MachineTo string
	// Interrupted is a move home-move.json shows was begun and not finished,
	// whose homes are the ones the record names.
	Interrupted bool
}

// planHomeMigration decides where the state is and where it goes. A home the
// platform's earlier default holds goes to ~/.yoyodyne, including the rest of
// one a migration that stopped part way left there; a home the machine file or
// XDG_STATE_HOME names is laid out the new way where it stands, because
// whoever named it asked for it there; and YOYODYNE_STATE_HOME is refused,
// because it is how the migration is deferred for as long as anybody likes.
func planHomeMigration(getenv func(string) string, homeDir func() (string, error), goos string) (homeMigrationPlan, error) {
	resolved, err := runstate.ResolveRoot(getenv, homeDir, goos)
	if err != nil {
		return homeMigrationPlan{}, err
	}
	if resolved.Origin == home.OriginEnvironment {
		return homeMigrationPlan{}, fmt.Errorf("%s names %s for this shell, which keeps the migration deferred; %s moved nothing, and unsetting it is what lets it run",
			home.StateHomeVariable, resolved.Path, home.MigrateCommand)
	}
	fresh, err := home.DefaultPath(homeDir)
	if err != nil {
		return homeMigrationPlan{}, err
	}
	plan := homeMigrationPlan{From: resolved.Path, To: resolved.Path}
	switch resolved.Origin {
	case home.OriginEarlierDefault:
		plan.To = fresh
	case home.OriginDefault:
		if earlier, err := home.EarlierDefault(getenv, homeDir, goos); err == nil && home.EarlierLayout(earlier) {
			plan.From = earlier
		}
	}
	if plan.ConfigurationHome, err = home.EarlierConfigurationHome(getenv, homeDir); err != nil {
		return homeMigrationPlan{}, err
	}
	if plan.MachineFrom, err = home.EarlierMachinePath(getenv, homeDir); err != nil {
		return homeMigrationPlan{}, err
	}
	if plan.MachineTo, err = home.MachinePath(homeDir); err != nil {
		return homeMigrationPlan{}, err
	}
	// A move begun and not finished is finished in the homes it began with,
	// which may no longer be the ones resolved: once its records have left the
	// earlier home, that home no longer reads as one laid out the earlier way.
	for _, candidate := range uniqueHomes(plan.To, fresh) {
		if record, found, err := home.ReadMoveRecord(candidate); err != nil {
			return homeMigrationPlan{}, err
		} else if found {
			return homeMigrationPlan{From: record.From, To: record.To, ConfigurationHome: record.ConfigurationHome,
				MachineFrom: record.MachineFrom, MachineTo: record.MachineTo, Interrupted: true}, nil
		}
	}
	return plan, nil
}

func uniqueHomes(from, to string) []string {
	if home.SameDirectory(from, to) {
		return []string{from}
	}
	return []string{from, to}
}

func reportMigration(stdout, stderr io.Writer, jsonOutput bool, migration home.Migration) int {
	if jsonOutput {
		return writeJSON(stdout, stderr, migration)
	}
	fmt.Fprintln(stdout, describeMigration(migration))
	return 0
}

// describeMigration is what a person reads after a migration: where the state
// went, each thing moved, each thing left behind and why, and each binding
// written.
func describeMigration(migration home.Migration) string {
	var rendered strings.Builder
	if home.SameDirectory(migration.From, migration.To) {
		fmt.Fprintf(&rendered, "laid out the home %s the way the machine home keeps it\n", migration.To)
	} else {
		fmt.Fprintf(&rendered, "moved the harness's state from %s into the machine home %s\n", migration.From, migration.To)
	}
	if len(migration.Moved) == 0 {
		rendered.WriteString("moved: nothing; there was nothing left to move\n")
	} else {
		fmt.Fprintf(&rendered, "moved (%d):\n", len(migration.Moved))
		for _, moved := range migration.Moved {
			fmt.Fprintf(&rendered, "  %s: %s -> %s\n", moved.What, moved.From, moved.To)
		}
	}
	if len(migration.LeftBehind) == 0 {
		rendered.WriteString("left behind: nothing\n")
	} else {
		fmt.Fprintf(&rendered, "left behind (%d):\n", len(migration.LeftBehind))
		for _, left := range migration.LeftBehind {
			lead := ""
			if left.Failed {
				lead = "NOT MOVED: "
			}
			fmt.Fprintf(&rendered, "  %s%s, at %s: %s\n", lead, left.What, left.Path, left.Why)
		}
	}
	for _, bound := range migration.Bound {
		fmt.Fprintf(&rendered, "%s\n", bound)
	}
	if migration.Failed() {
		fmt.Fprintf(&rendered, "what is marked NOT MOVED is where it was; running `%s` again attempts it again", home.MigrateCommand)
	} else {
		rendered.WriteString("`yoyo start` starts the product on the machine home")
	}
	return rendered.String()
}

func printHomeUsage(writer io.Writer) {
	fmt.Fprintln(writer, strings.TrimSpace(`
Usage: yoyo home migrate [--config <path>] [--json]

Moves the harness's state from the home earlier builds kept it in — the folder
the platform keeps application data in, and ~/.config/yoyodyne for the machine
file and external configurations — into the machine home, ~/.yoyodyne: each product's
records into projects/<product id>/state/, its worktrees into
projects/<product id>/worktrees/ with Git told where each now is, each external
configuration into the project directory its product id names, and the
operator's pause, the provider accounts, the logs, and the record of heavy check
places to the top. Every bound repository's state-root marker is then pointed at
the machine home,
so a build that still resolves the earlier home is refused rather than started
there. It then says what it moved and what it left behind.

It moves nothing while any run, conversation turn, or recurring pass is in
flight, or while the supervisor's own move of the state is under way, and says
which. Each step is recorded as done in home-move.json in the machine home as
soon as it is, and every other command does nothing while that record is there,
so a move that was interrupted is finished by running this again. A step that
fails is tried again after one, five and fifteen minutes; if it fails a fourth
time, every step already done is moved back, a report goes to the development
manager, and the state stays where it was. Nothing else moves the state: a build that finds it in
the earlier home keeps using it there until this is run. It cannot see a
dashboard you started by hand with yoyo dashboard, so stop that first: one left
running goes on reading the earlier home after its records have moved. Do not create
~/.yoyodyne by hand first: a home that holds anything is the one every start
uses, and an empty one is a home with no state in it.

options:
  --config <path>   the configuration whose repository the binding is written
                    from (default: the nearest project configuration)
  --json            emit machine-readable JSON`))
}
