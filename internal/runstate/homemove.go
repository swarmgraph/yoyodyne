package runstate

// The one way the steps of moving the state into the machine home are carried
// out, for the supervisor's move and `yoyo home migrate` alike: home.CarryOut's
// steps, with the parts only run state can do — the run records, the
// state-root markers, the lease that keeps two movers apart, and the reports —
// wired in. docs/designs/machine-home.md, "The steps of the move" and "If the
// move is interrupted or fails", is the design.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// HomeMoveOptions is one move of the home.
type HomeMoveOptions struct {
	home.MigrateOptions
	// Wait, Waits and Tried are home.CarryOutOptions', for a clock a test
	// controls and a person watching.
	Wait  func(ctx context.Context, wait time.Duration) error
	Waits []time.Duration
	Tried func(step string, err error, next time.Duration)
	// ReportProduct is the product whose pile the move's one report goes to,
	// where it ends with one; the first product the move carries where empty.
	ReportProduct domain.ProductID
	// RepositoryID is the report's repository, the product id where empty, as a
	// configuration that states none derives it.
	RepositoryID string
	Build        string
}

// HomeMoveUnderWayError refuses a move of the home while another is being
// carried out, or while the supervisor has stopped starting work so the state
// can move, naming which.
type HomeMoveUnderWayError struct {
	What []string
}

func (e *HomeMoveUnderWayError) Error() string {
	return fmt.Sprintf("%s moved nothing, because %s; the move finishes, or gives up, without anything run by hand",
		home.MigrateCommand, joinNamed(e.What))
}

// HomeMoveUnderWay names a move of the home some live process is carrying
// out — one holding the lease beside home-move.json in to — and the
// supervisor's notice, moving.json in from, that it has stopped starting work
// so the state can move. A moving.json in the phase ended is read as none, and
// one that cannot be read is an error. A home-move.json with nobody holding its lease is not
// named: that move was interrupted, and carrying it out again finishes it.
func HomeMoveUnderWay(from, to string) ([]string, error) {
	var named []string
	for _, root := range uniqueRoots(from, to) {
		store, err := NewMovingStore(root)
		if err != nil {
			return nil, err
		}
		_, underway, err := store.Underway()
		if err != nil {
			return nil, fmt.Errorf("%s moved nothing, because whether the supervisor's move of the state is under way could not be read: %w", home.MigrateCommand, err)
		}
		if underway {
			named = append(named, fmt.Sprintf("the supervisor's move of the state is under way, as %s says", filepath.Join(root, home.MovingFileName)))
		}
	}
	if _, found, _ := home.ReadMoveRecord(to); found {
		lease, taken, err := TryLeasePath(filepath.Join(to, home.MoveLeaseName), "the move of the home")
		if err != nil {
			return nil, err
		}
		if taken {
			if err := lease.Release(); err != nil {
				return nil, err
			}
		} else {
			named = append(named, fmt.Sprintf("another process is carrying out the move %s records", filepath.Join(to, home.MoveRecordName)))
		}
	}
	return named, nil
}

func uniqueRoots(from, to string) []string {
	if home.SameDirectory(from, to) {
		return []string{from}
	}
	return []string{from, to}
}

// CarryOutHomeMove carries out the seven steps of the move, or finishes or
// takes back one home-move.json in options.To shows was interrupted, holding
// the move's lease throughout. A move that gives up files one warning report to
// the development manager naming the step, its error, and both homes; one whose
// undoing fails too files one critical report naming what each home holds, and
// leaves the record, so nothing starts in either home until the move is
// finished from it. Whoever calls it has already found nothing in flight.
//
// It leaves moving.json as it is, however the move ends. Marking an attempt
// ended is a write only the supervisor carrying it may make
// (MovingStillCarriedBy), so a supervisor that calls this marks its own attempt
// ended from the outcome; `yoyo home migrate` is refused while one is under way
// (HomeMoveUnderWay), so it never has one to end.
func CarryOutHomeMove(ctx context.Context, options HomeMoveOptions) (home.Migration, home.MoveOutcome, error) {
	now := options.Now
	if now == nil {
		now = time.Now
	}
	// The record is read first so a move under way keeps the homes it began
	// with whatever this caller resolved.
	to := filepath.Clean(options.To)
	if record, found, err := home.ReadMoveRecord(to); err != nil {
		return home.Migration{}, home.MoveOutcome{}, err
	} else if found {
		options.From, options.To = record.From, record.To
	}
	var lease *Lease
	acquire := func() error {
		if lease != nil {
			return nil
		}
		held, taken, err := TryLeasePath(filepath.Join(to, home.MoveLeaseName), "the move of the home")
		if err != nil {
			return err
		}
		if !taken {
			return &HomeMoveUnderWayError{What: []string{fmt.Sprintf("another process is carrying out the move %s records", filepath.Join(to, home.MoveRecordName))}}
		}
		lease = held
		return nil
	}
	defer func() {
		if lease != nil {
			_ = lease.Release()
		}
	}()
	carry := HomeMoveSteps(options)
	// The lease is taken once the record is there, so the home is never made
	// for a lease file alone; a mover starting at the same moment reads the
	// record the other wrote and is refused the lease.
	carry.Started = acquire
	migration, outcome, err := home.CarryOut(ctx, carry)
	if err != nil {
		return migration, outcome, err
	}
	if outcome.Undone || outcome.UndoFailed {
		if reportErr := fileHomeMoveReport(options, migration, outcome, now()); reportErr != nil {
			migration.LeftBehind = append(migration.LeftBehind, home.LeftBehind{What: "the report to the development manager",
				Path: options.From, Why: reportErr.Error(), Failed: true})
		}
	}
	return migration, outcome, nil
}

// HomeMoveSteps is the steps of the move as run state carries them out: the
// home package's, with the run records and the state-root markers wired in.
func HomeMoveSteps(options HomeMoveOptions) home.CarryOutOptions {
	now := options.Now
	if now == nil {
		now = time.Now
	}
	by := options.BoundBy
	return home.CarryOutOptions{
		MigrateOptions: options.MigrateOptions,
		Wait:           options.Wait,
		Waits:          options.Waits,
		Tried:          options.Tried,
		RewriteRunRecords: func(from, to string, products []string) ([]home.Moved, []home.LeftBehind, error) {
			return RewriteMigratedWorktrees(from, to, products, now(), by)
		},
		UndoRunRecords: func(from, to string, products []string, startedAt time.Time) ([]home.Moved, []home.LeftBehind, error) {
			return UndoMigratedWorktrees(from, to, products, startedAt, now(), by)
		},
		FollowRootMarkers: FollowMovedRootMarkers,
		ReturnRootMarkers: ReturnRootMarkers,
	}
}

// fileHomeMoveReport files the one report a move that gave up owes the
// development manager, in the pile of the product it is attributed to, in
// whichever home holds that product's records now.
func fileHomeMoveReport(options HomeMoveOptions, migration home.Migration, outcome home.MoveOutcome, now time.Time) error {
	product := options.ReportProduct
	if product == "" {
		products, _ := home.ProductIDs(options.From)
		if len(products) == 0 {
			products, _ = home.ProductIDs(options.To)
		}
		if len(products) == 0 {
			return fmt.Errorf("no product's records are in %s or %s to file the report among", options.From, options.To)
		}
		product = domain.ProductID(products[0])
	}
	repositoryID := strings.TrimSpace(options.RepositoryID)
	if repositoryID == "" {
		repositoryID = string(product)
	}
	root := options.From
	if _, err := os.Stat(home.ProductDirectory(options.From, string(product))); err != nil {
		root = options.To
	}
	severity := report.SeverityWarning
	message := fmt.Sprintf("Moving the harness's state from %s to %s gave up: the step %q failed four times, the last with: %s. "+
		"Every step already done was taken back, so every product works on %s as before, and the move is not tried again until the build changes.",
		options.From, options.To, outcome.FailedStep, outcome.StepError, options.From)
	if outcome.UndoFailed {
		severity = report.SeverityCritical
		message = fmt.Sprintf("Moving the harness's state from %s to %s failed at the step %q (%s), and taking the move back failed too (%s), "+
			"so nothing starts in either home until it is finished from %s. %s now holds %s; %s now holds %s. "+
			"Once the cause is mended, the supervisor's next start or `%s` finishes the move.",
			options.From, options.To, outcome.FailedStep, outcome.StepError, outcome.UndoError, filepath.Join(options.To, home.MoveRecordName),
			options.From, joinNamed(outcome.FromHolds), options.To, joinNamed(outcome.ToHolds), home.MigrateCommand)
	}
	collected, err := report.Collect([]report.Entry{{
		Severity: severity,
		For:      domain.RoleDevelopmentManager,
		Message:  oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)),
	}}, report.Attribution{Role: report.HarnessReporter, RunID: "home-move:" + now.UTC().Format("20060102T150405"),
		Build: options.Build, ProductID: product, RepositoryID: repositoryID}, now)
	if err != nil {
		return err
	}
	store, err := NewReportStore(root, product)
	if err != nil {
		return err
	}
	return store.Append(collected[0])
}

// ReturnRootMarkers is FollowMovedRootMarkers turned round, for a move of the
// home that gave up: every repository bound into to whose state-root marker
// names to is pointed back at from. It reads the bindings in to, so it runs
// before the undo takes them away.
func ReturnRootMarkers(from, to string) ([]home.Moved, []home.LeftBehind) {
	if home.SameDirectory(from, to) {
		return nil, nil
	}
	projects, err := home.Projects(to)
	if err != nil {
		return nil, []home.LeftBehind{{What: "the state-root markers of the bound repositories", Path: to, Why: err.Error(), Failed: true}}
	}
	var returned []home.Moved
	var left []home.LeftBehind
	for _, project := range projects {
		if !project.Bound || !project.Binding.Present() {
			continue
		}
		marker, moved, err := followMovedRoot(project.Binding.GitCommonDirectory, to, from)
		if err != nil {
			left = append(left, home.LeftBehind{What: "the state-root marker of " + project.ID, Path: marker, Why: err.Error(), Failed: true})
			continue
		}
		if moved {
			returned = append(returned, home.Moved{What: "the state-root marker of " + project.ID + " (" + marker + ")", From: to, To: from})
		}
	}
	return returned, left
}

// refuseDuringHomeMove is AgreeRoot's first check: no process opens a home for
// a product while a move of the home is not finished.
func refuseDuringHomeMove(root string) error {
	return home.RefuseDuringMove(root, os.UserHomeDir)
}
