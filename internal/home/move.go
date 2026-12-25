package home

// The steps of moving the harness's state into the machine home, carried out
// from a record of how far they got: docs/designs/machine-home.md, "The steps
// of the move" and "If the move is interrupted or fails". The supervisor's move
// and `yoyo home migrate` both reach them through run state's
// CarryOutHomeMove, which adds the parts only run state can do — rewriting run
// records and state-root markers, the lease that keeps two movers apart, and
// the reports; MoveHome here runs the same steps without those parts.
//
// home-move.json in the new home lists every step and marks each done as soon
// as it is done, and keeps every rename a step made the moment it made it, so
// an interrupted move is finished from it and a failed one is undone from it.
// While it is there, no process does work in either home (RefuseDuringMove).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// MoveRecordName is the record of a move under way, at the top of the home the
// state is moving into.
const MoveRecordName = "home-move.json"

// MovingFileName is the supervisor's notice, at the top of the home the state
// is leaving, that it has stopped starting new work so the state can move. The
// steps of the move never write it; undoing a move removes it, so work starts
// again on the earlier home.
const MovingFileName = "moving.json"

// MoveLeaseName is the lease whoever carries the steps out holds for as long as
// it does, beside the record, so two movers never carry them out at once.
const MoveLeaseName = "home-move.lease"

// The seven steps, in the order they are carried out.
const (
	StepCreateHome     = "create the home"
	StepProducts       = "move each product's records and write its binding"
	StepConfigurations = "move each external configuration"
	StepWorktrees      = "move the worktrees and repair each"
	StepRunRecords     = "rewrite each run record's worktree path"
	StepMachineWide    = "move the machine-wide records to the top"
	StepMarker         = "leave a marker in the earlier home"
)

// MoveSteps is every step, in order.
var MoveSteps = []string{StepCreateHome, StepProducts, StepConfigurations, StepWorktrees, StepRunRecords, StepMachineWide, StepMarker}

// RetryWaits is how long a failing step waits before each try again. A step
// that fails once more after the last of them is not tried again: the steps
// already done are undone.
var RetryWaits = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}

// Rename is one rename a step made, with the root each end is confined to, so
// undoing it is the same rename the other way.
type Rename struct {
	From     string `json:"from"`
	To       string `json:"to"`
	FromRoot string `json:"from_root"`
	ToRoot   string `json:"to_root"`
	// Worktree marks a moved worktree, which is repaired again at its old path
	// when the rename is undone.
	Worktree bool `json:"worktree,omitempty"`
}

// StepRecord is one step in home-move.json.
type StepRecord struct {
	Name   string     `json:"name"`
	Done   bool       `json:"done"`
	DoneAt *time.Time `json:"done_at,omitempty"`
	// Renames and Created are what the step made, in order, so an undo can take
	// each back. Created names only files the move itself wrote, such as a
	// binding or the marker; nothing that was there before the move is ever in it.
	Renames []Rename `json:"renames,omitempty"`
	Created []string `json:"created,omitempty"`
	// Failures counts the tries that failed, and LastError says why the last did.
	Failures  int    `json:"failures,omitempty"`
	LastError string `json:"last_error,omitempty"`
}

// MoveRecord is the whole of home-move.json.
type MoveRecord struct {
	From              string            `json:"from"`
	To                string            `json:"to"`
	ConfigurationHome string            `json:"configuration_home,omitempty"`
	MachineFrom       string            `json:"machine_from,omitempty"`
	MachineTo         string            `json:"machine_to,omitempty"`
	Checkouts         map[string]string `json:"checkouts,omitempty"`
	StartedAt         time.Time         `json:"started_at"`
	By                string            `json:"by,omitempty"`
	// CreatedHome says the move made the new home, so undoing it may take the
	// directory away again once nothing is left in it.
	CreatedHome bool `json:"created_home,omitempty"`
	// Products and Configured are the products whose records, and whose external
	// configurations, this move brought into the new home, across every try.
	Products   []string `json:"products,omitempty"`
	Configured []string `json:"configured,omitempty"`
	// Undoing is set once the move has given up and is taking its steps back.
	Undoing bool         `json:"undoing,omitempty"`
	Steps   []StepRecord `json:"steps"`
}

// Step is the record of the named step.
func (r *MoveRecord) Step(name string) *StepRecord {
	for index := range r.Steps {
		if r.Steps[index].Name == name {
			return &r.Steps[index]
		}
	}
	return nil
}

// NotDone is the first step not marked done, or nothing where every step is.
func (r MoveRecord) NotDone() string {
	for _, step := range r.Steps {
		if !step.Done {
			return step.Name
		}
	}
	return ""
}

// ReadMoveRecord reads home-move.json from a home, reporting whether there is one.
func ReadMoveRecord(root string) (MoveRecord, bool, error) {
	target := filepath.Join(filepath.Clean(root), MoveRecordName)
	content, err := os.ReadFile(target)
	if errors.Is(err, os.ErrNotExist) {
		return MoveRecord{}, false, nil
	}
	if err != nil {
		return MoveRecord{}, false, fmt.Errorf("read the record of the home's move %s: %w", target, err)
	}
	var record MoveRecord
	if err := json.Unmarshal(content, &record); err != nil {
		return MoveRecord{}, true, fmt.Errorf("read the record of the home's move %s: %w", target, err)
	}
	return record, true, nil
}

// MoveUnderWayError is the refusal of a process that finds a move of the home
// not finished: it does no work in either home until the move is finished or
// undone.
type MoveUnderWayError struct {
	Record string
	From   string
	To     string
	Step   string
	// Undoing says the move gave up and its undoing did not finish.
	Undoing bool
}

func (e *MoveUnderWayError) Error() string {
	where := fmt.Sprintf("the step %q is not marked done", e.Step)
	if e.Undoing {
		where = "it gave up and taking its steps back did not finish"
	}
	return fmt.Sprintf("the harness's state is being moved from %s to %s, and %s in %s, so this process does no work in either home; "+
		"the move is finished from that record by the supervisor's next start or by `%s`", e.From, e.To, where, e.Record, MigrateCommand)
}

// RefuseDuringMove refuses with a MoveUnderWayError where the home a process
// resolved, or the machine home ~/.yoyodyne, holds a move's record: a move into
// the machine home keeps its record there, and the home it is emptying may by
// then look like no earlier home at all. Every process that opens a home for a
// product asks it first (run state's AgreeRoot); the steps themselves do not,
// since finishing or undoing the move is the one work allowed.
func RefuseDuringMove(root string, userHomeDir func() (string, error)) error {
	candidates := []string{filepath.Clean(root)}
	if fresh, err := DefaultPath(userHomeDir); err == nil && !SameDirectory(fresh, root) {
		candidates = append(candidates, fresh)
	}
	for _, candidate := range candidates {
		record, found, err := ReadMoveRecord(candidate)
		if !found {
			continue
		}
		path := filepath.Join(candidate, MoveRecordName)
		if err != nil {
			return &MoveUnderWayError{Record: path, From: "an earlier home", To: candidate, Step: "(the record could not be read: " + err.Error() + ")"}
		}
		return &MoveUnderWayError{Record: path, From: record.From, To: record.To, Step: record.NotDone(), Undoing: record.Undoing}
	}
	return nil
}

// CarryOutOptions is a move: where from and to, and the parts only run state
// can carry out, each of which may be nil.
type CarryOutOptions struct {
	MigrateOptions
	// RewriteRunRecords is step 5: rewrite the worktree path of every run record
	// of the products under to that names a worktree moved out of from.
	RewriteRunRecords func(from, to string, products []string) ([]Moved, []LeftBehind, error)
	// UndoRunRecords takes step 5 back: every run record a move started at
	// startedAt rewrote gains a second note restoring the path it had.
	UndoRunRecords func(from, to string, products []string, startedAt time.Time) ([]Moved, []LeftBehind, error)
	// FollowRootMarkers, in step 7, points every bound repository's state-root
	// marker naming from at to, and ReturnRootMarkers points them back.
	FollowRootMarkers func(from, to string) ([]Moved, []LeftBehind)
	ReturnRootMarkers func(from, to string) ([]Moved, []LeftBehind)
	// Wait is the clock between tries; it returns early, with ctx's error, when
	// ctx ends. Waits is the schedule, RetryWaits where nil.
	Wait  func(ctx context.Context, wait time.Duration) error
	Waits []time.Duration
	// Tried is told of each failed try and when the next one is, for a person
	// watching; it may be nil.
	Tried func(step string, err error, next time.Duration)
	// Started is called once the record is there and before any step is
	// carried out, for the lease that keeps two movers apart; an error from it
	// ends the move having carried out nothing.
	Started func() error
}

// MoveOutcome is how a move ended.
type MoveOutcome struct {
	// Finished is every step done and the record removed.
	Finished bool `json:"finished"`
	// Undone is a step that failed once past its last try, and every step done
	// before it taken back, with the record and moving.json removed.
	Undone bool `json:"undone,omitempty"`
	// UndoFailed is the undoing failing too, which leaves the record in place.
	UndoFailed bool   `json:"undo_failed,omitempty"`
	FailedStep string `json:"failed_step,omitempty"`
	StepError  string `json:"step_error,omitempty"`
	UndoError  string `json:"undo_error,omitempty"`
	// FromHolds and ToHolds name what is at the top of each home once the move
	// stopped, for a person deciding what to do about a failed undo.
	FromHolds []string `json:"from_holds,omitempty"`
	ToHolds   []string `json:"to_holds,omitempty"`
}

// MoveHome carries out the steps of the move without the parts only run state
// can carry out. CarryOut is the whole of it.
func MoveHome(options MigrateOptions) (Migration, error) {
	migration, _, err := CarryOut(context.Background(), CarryOutOptions{MigrateOptions: options})
	return migration, err
}

// CarryOut carries out the seven steps in order, from home-move.json where the
// new home holds one — so an interrupted move is finished and one whose undoing
// stopped is tried forward again — and from options where it does not. It
// refuses before anything moves where a product's records would land on records
// already in the new home. A failing step is tried again after each wait in the
// schedule; one more failure undoes every step already done, in reverse order.
func CarryOut(ctx context.Context, options CarryOutOptions) (Migration, MoveOutcome, error) {
	record, err := beginMove(options.MigrateOptions)
	migration := Migration{From: record.From, To: record.To, Moved: []Moved{}, LeftBehind: []LeftBehind{}, Products: []string{}}
	if err != nil {
		return migration, MoveOutcome{}, err
	}
	if options.Started != nil {
		if err := options.Started(); err != nil {
			return migration, MoveOutcome{}, err
		}
	}
	toRoot, err := repowrite.NewRoot(record.To)
	if err != nil {
		return migration, MoveOutcome{}, fmt.Errorf("open the machine home %s: %w", record.To, err)
	}
	save := recordSaver(&record, toRoot)
	if record.Undoing {
		// An undoing that stopped is not resumed backwards: every step checks
		// itself, so carrying them all out again finishes the move from wherever
		// the undoing left each thing.
		record.Undoing = false
		for index := range record.Steps {
			record.Steps[index].Done, record.Steps[index].DoneAt = false, nil
			record.Steps[index].Failures, record.Steps[index].LastError = 0, ""
		}
		if err := save(); err != nil {
			return migration, MoveOutcome{}, err
		}
	}
	waits := options.Waits
	if waits == nil {
		waits = RetryWaits
	}
	wait := options.Wait
	if wait == nil {
		wait = sleep
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	for index := range record.Steps {
		step := &record.Steps[index]
		if step.Done {
			continue
		}
		for {
			attempt := Migration{Moved: []Moved{}, LeftBehind: []LeftBehind{}}
			stepErr := runStep(&record, step, &attempt, options, save)
			if stepErr == nil {
				merge(&migration, attempt)
				at := now().UTC()
				step.Done, step.DoneAt, step.LastError = true, &at, ""
				if err := save(); err != nil {
					return migration, MoveOutcome{}, err
				}
				break
			}
			step.Failures++
			step.LastError = stepErr.Error()
			if err := save(); err != nil {
				return migration, MoveOutcome{}, err
			}
			if step.Failures > len(waits) {
				merge(&migration, attempt)
				outcome := undoMove(&record, options, save, &migration)
				outcome.FailedStep, outcome.StepError = step.Name, stepErr.Error()
				return migration, outcome, nil
			}
			next := waits[step.Failures-1]
			if options.Tried != nil {
				options.Tried(step.Name, stepErr, next)
			}
			if err := wait(ctx, next); err != nil {
				merge(&migration, attempt)
				return migration, MoveOutcome{FailedStep: step.Name, StepError: stepErr.Error()},
					fmt.Errorf("the move stopped while waiting to try %q again, and %s finishes it from its record: %w", step.Name, MigrateCommand, err)
			}
		}
	}
	migration.Products = append([]string(nil), record.Products...)
	sort.Strings(migration.Products)
	if _, err := toRoot.RemoveFile(MoveRecordName); err != nil {
		return migration, MoveOutcome{}, fmt.Errorf("every step of the move is done, and its record %s could not be removed: %w", filepath.Join(record.To, MoveRecordName), err)
	}
	_, _ = toRoot.RemoveFile(MoveLeaseName)
	return migration, MoveOutcome{Finished: true}, nil
}

// recordSaver writes the record into the home it is moving into.
func recordSaver(record *MoveRecord, toRoot repowrite.Root) func() error {
	return func() error {
		content, err := json.MarshalIndent(record, "", "  ")
		if err != nil {
			return err
		}
		if _, err := toRoot.WriteFile(MoveRecordName, append(content, '\n')); err != nil {
			return fmt.Errorf("record how far the move got in %s: %w", filepath.Join(record.To, MoveRecordName), err)
		}
		return nil
	}
}

// CarryOutStep carries out the named step once, from the record in the new
// home, begun where there is none, whether or not the step is marked done, and
// marks it done where it succeeds. It is how a step is shown to change nothing
// when carried out again; a move is CarryOut, which retries and undoes.
func CarryOutStep(options CarryOutOptions, name string) (Migration, error) {
	record, err := beginMove(options.MigrateOptions)
	attempt := Migration{From: record.From, To: record.To, Moved: []Moved{}, LeftBehind: []LeftBehind{}}
	if err != nil {
		return attempt, err
	}
	step := record.Step(name)
	if step == nil {
		return attempt, fmt.Errorf("%q is not a step of the move this build knows", name)
	}
	toRoot, err := repowrite.NewRoot(record.To)
	if err != nil {
		return attempt, err
	}
	save := recordSaver(&record, toRoot)
	if err := runStep(&record, step, &attempt, options, save); err != nil {
		return attempt, err
	}
	at := time.Now().UTC()
	step.Done, step.DoneAt = true, &at
	return attempt, save()
}

// beginMove reads the record of a move already begun in the new home, or
// starts one: the conflict check, the home created, and the record written with
// the first step done.
func beginMove(options MigrateOptions) (MoveRecord, error) {
	from, to := filepath.Clean(options.From), filepath.Clean(options.To)
	record, found, err := ReadMoveRecord(to)
	if err != nil {
		return MoveRecord{From: from, To: to}, err
	}
	if found {
		// A checkout the caller knows and the record does not is one more a
		// binding not yet written can be written from.
		for id, checkout := range options.Checkouts {
			if _, known := record.Checkouts[id]; !known {
				if record.Checkouts == nil {
					record.Checkouts = map[string]string{}
				}
				record.Checkouts[id] = checkout
			}
		}
		return record, nil
	}
	record = MoveRecord{From: from, To: to, ConfigurationHome: strings.TrimSpace(options.ConfigurationHome),
		MachineFrom: strings.TrimSpace(options.MachineFrom), MachineTo: strings.TrimSpace(options.MachineTo),
		Checkouts: options.Checkouts, By: options.BoundBy}
	if options.Now != nil {
		record.StartedAt = options.Now().UTC()
	} else {
		record.StartedAt = time.Now().UTC()
	}
	products, err := earlierProducts(from)
	if err != nil {
		return record, err
	}
	var conflicts []string
	for _, id := range products {
		if destination := filepath.Join(ProjectDirectory(to, id), StateDirectoryName); exists(destination) {
			conflicts = append(conflicts, fmt.Sprintf("the records of %s would go to %s, which exists", id, destination))
		}
	}
	if len(conflicts) > 0 {
		return record, &ConflictError{Conflicts: conflicts}
	}
	// Step 1, which is already done when the record exists: the record is kept in
	// the home it creates.
	record.CreatedHome = !exists(to)
	if err := os.MkdirAll(to, homeDirectoryMode); err != nil {
		return record, fmt.Errorf("create the machine home %s: %w", to, err)
	}
	at := record.StartedAt
	for _, name := range MoveSteps {
		record.Steps = append(record.Steps, StepRecord{Name: name})
	}
	record.Steps[0].Done, record.Steps[0].DoneAt = true, &at
	content, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return record, err
	}
	root, err := repowrite.NewRoot(to)
	if err != nil {
		return record, fmt.Errorf("open the machine home %s: %w", to, err)
	}
	// Created rather than written, so of two movers starting at once one begins
	// the move and the other reads its record.
	if _, created, err := root.CreateFile(MoveRecordName, append(content, '\n')); err != nil {
		return record, fmt.Errorf("record the move in %s: %w", filepath.Join(to, MoveRecordName), err)
	} else if !created {
		record, _, err = ReadMoveRecord(to)
		return record, err
	}
	return record, nil
}

func merge(total *Migration, attempt Migration) {
	total.Moved = append(total.Moved, attempt.Moved...)
	total.LeftBehind = append(total.LeftBehind, attempt.LeftBehind...)
	total.Bound = append(total.Bound, attempt.Bound...)
}

func sleep(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// undoMove takes back every step that made anything, the latest first, and then
// removes the record, the lease, moving.json, and the directories the move made
// that are empty again. It removes no file that was there before the move.
func undoMove(record *MoveRecord, options CarryOutOptions, save func() error, migration *Migration) MoveOutcome {
	record.Undoing = true
	outcome := MoveOutcome{}
	fail := func(err error) MoveOutcome {
		outcome.UndoFailed, outcome.UndoError = true, err.Error()
		_ = save()
		outcome.FromHolds, outcome.ToHolds = holds(record.From), holds(record.To)
		return outcome
	}
	if err := save(); err != nil {
		return fail(err)
	}
	inPlace := SameDirectory(record.From, record.To)
	for index := len(record.Steps) - 1; index >= 0; index-- {
		step := &record.Steps[index]
		switch step.Name {
		case StepMarker:
			if options.ReturnRootMarkers != nil && !inPlace {
				moved, left := options.ReturnRootMarkers(record.From, record.To)
				migration.Moved = append(migration.Moved, moved...)
				for _, l := range left {
					if l.Failed {
						return fail(fmt.Errorf("%s: %s", l.What, l.Why))
					}
				}
			}
		case StepRunRecords:
			if options.UndoRunRecords != nil && (step.Done || step.Failures > 0) {
				moved, left, err := options.UndoRunRecords(record.From, record.To, record.Products, record.StartedAt)
				migration.Moved = append(migration.Moved, moved...)
				if err == nil {
					for _, l := range left {
						if l.Failed {
							err = fmt.Errorf("%s: %s", l.What, l.Why)
							break
						}
					}
				}
				if err != nil {
					return fail(err)
				}
			}
		}
		for created := len(step.Created) - 1; created >= 0; created-- {
			if err := removeCreated(step.Created[created]); err != nil {
				return fail(err)
			}
		}
		for renamed := len(step.Renames) - 1; renamed >= 0; renamed-- {
			back, err := undoRename(step.Renames[renamed])
			if err != nil {
				return fail(err)
			}
			if back {
				rename := step.Renames[renamed]
				migration.Moved = append(migration.Moved, Moved{What: "moved back", From: rename.To, To: rename.From})
			}
		}
		step.Done, step.DoneAt = false, nil
		if err := save(); err != nil {
			return fail(err)
		}
	}
	toRoot, err := repowrite.NewRoot(record.To)
	if err != nil {
		return fail(err)
	}
	removeEmptyBelow(toRoot, ProjectsDirectoryName)
	if fromRoot, err := repowrite.NewRoot(record.From); err == nil {
		if _, err := fromRoot.RemoveFile(MovingFileName); err != nil {
			return fail(err)
		}
	}
	if _, err := toRoot.RemoveFile(MoveRecordName); err != nil {
		return fail(err)
	}
	_, _ = toRoot.RemoveFile(MoveLeaseName)
	if record.CreatedHome && !inPlace {
		removeEmptyDirectory(record.To)
	}
	outcome.Undone = true
	return outcome
}

// undoRename moves one renamed thing back, and repairs a worktree at its old
// path. A rename found already taken back is not made twice, so an undo can
// meet one an earlier undo got to.
func undoRename(rename Rename) (bool, error) {
	if !exists(rename.To) && exists(rename.From) {
		return false, nil
	}
	toRoot, err := repowrite.NewRoot(rename.ToRoot)
	if err != nil {
		return false, err
	}
	fromRoot, err := ensureRoot(rename.FromRoot)
	if err != nil {
		return false, err
	}
	landed, err := filepath.Rel(rename.ToRoot, rename.To)
	if err != nil {
		return false, err
	}
	original, err := filepath.Rel(rename.FromRoot, rename.From)
	if err != nil {
		return false, err
	}
	if _, err := repowrite.Move(toRoot, filepath.ToSlash(landed), fromRoot, filepath.ToSlash(original), homeDirectoryMode); err != nil {
		return false, fmt.Errorf("move %s back to %s: %w", rename.To, rename.From, err)
	}
	if rename.Worktree && isLinkedWorktree(rename.From) {
		if err := repairWorktree(rename.From); err != nil {
			return true, fmt.Errorf("the worktree %s moved back and Git could not be told where it is: %w", rename.From, err)
		}
	}
	return true, nil
}

// removeCreated removes a file the move itself wrote.
func removeCreated(target string) error {
	root, err := repowrite.NewRoot(filepath.Dir(target))
	if errors.Is(err, os.ErrNotExist) || (err == nil && !exists(target)) {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = root.RemoveFile(filepath.Base(target))
	return err
}

// removeEmptyBelow removes every directory under relative that holds nothing
// but empty directories, deepest first, and relative itself once it is empty.
func removeEmptyBelow(root repowrite.Root, relative string) {
	entries, err := os.ReadDir(filepath.Join(root.Path(), filepath.FromSlash(relative)))
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			removeEmptyBelow(root, relative+"/"+entry.Name())
		}
	}
	removeIfEmpty(root, relative)
}

// holds names what is at the top of a home.
func holds(root string) []string {
	entries, err := os.ReadDir(root)
	if err != nil {
		return []string{fmt.Sprintf("(%s could not be read: %v)", root, err)}
	}
	named := make([]string, 0, len(entries))
	for _, entry := range entries {
		named = append(named, entry.Name())
	}
	return named
}
