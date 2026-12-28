package home

// The migration's half of the machine home: where earlier builds kept what this
// one keeps in the home, and the steps that bring it there, which move.go
// carries out from home-move.json for `yoyo home migrate` and the supervisor
// alike, once nothing is in flight, which run state decides because only it can
// read the runs. This file moves files and knows nothing about what is in them
// beyond a configuration's product id. docs/designs/machine-home.md is the design.
//
// It is also the one place allowed to name the configurations home earlier
// builds kept at ~/.config/yoyodyne, which the configuration package's
// TestNothingButTheMigrationNamesTheEarlierConfigurationsHome holds to: the
// migration reads it, and so does the machine file's fallback below until the
// migration has moved the file out of it.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"go.yaml.in/yaml/v3"
)

// MigrateCommand is the one command that moves a home laid out the earlier way
// into the machine home.
const MigrateCommand = "yoyo home migrate"

// earlierConfigurationHomeVariable moved the configurations home earlier builds
// kept, as XDG_CONFIG_HOME did; both are honoured where the migration reads it,
// because whoever set one put the files there.
const earlierConfigurationHomeVariable = "YOYODYNE_CONFIG_HOME"

// EarlierConfigurationHome is where earlier builds kept a machine's settings
// file and each repository's external configuration: YOYODYNE_CONFIG_HOME, then
// XDG_CONFIG_HOME/yoyodyne, then ~/.config/yoyodyne.
func EarlierConfigurationHome(getenv func(string) string, userHomeDir func() (string, error)) (string, error) {
	if value := strings.TrimSpace(getenv(earlierConfigurationHomeVariable)); value != "" {
		if !filepath.IsAbs(value) {
			return "", fmt.Errorf("%s must be an absolute path and is %q", earlierConfigurationHomeVariable, value)
		}
		return filepath.Clean(value), nil
	}
	if value := strings.TrimSpace(getenv("XDG_CONFIG_HOME")); value != "" {
		if !filepath.IsAbs(value) {
			return "", errors.New("XDG_CONFIG_HOME must be an absolute path")
		}
		return filepath.Join(filepath.Clean(value), "yoyodyne"), nil
	}
	home, err := userHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home directory: %w", err)
	}
	return filepath.Join(home, ".config", "yoyodyne"), nil
}

// EarlierMachinePath is where earlier builds kept the machine file, whether or
// not it is there.
func EarlierMachinePath(getenv func(string) string, userHomeDir func() (string, error)) (string, error) {
	configurations, err := EarlierConfigurationHome(getenv, userHomeDir)
	if err != nil {
		return "", err
	}
	return filepath.Join(configurations, MachineFileName), nil
}

// MovedMarkerName is the file the migration leaves in the home it emptied,
// naming the home the state went to. Run state's marker check reads it, so a
// checkout whose state-root marker names the earlier home follows the state to
// where it went rather than refusing every command over a split nothing made.
const MovedMarkerName = "moved-to-machine-home"

// MovedTo is the home a migrated home's state went to, read off the marker the
// migration left in it, or nothing where there is no marker.
func MovedTo(root string) (string, bool) {
	content, err := os.ReadFile(filepath.Join(root, MovedMarkerName))
	if err != nil {
		return "", false
	}
	first, _, _ := strings.Cut(string(content), "\n")
	moved := strings.TrimSpace(first)
	if moved == "" || !filepath.IsAbs(moved) {
		return "", false
	}
	return filepath.Clean(moved), true
}

// StillEarlier is the sentence a process says while the home it resolved is
// still laid out the earlier way, or nothing where it is not. A home the
// variable named is the operator's explicit choice for that shell, which is how
// the migration is deferred, so it is not said there.
func StillEarlier(resolved Resolved) (string, bool) {
	if resolved.Origin == OriginEnvironment || !EarlierLayout(resolved.Path) {
		return "", false
	}
	return fmt.Sprintf("the harness's state is still in %s, laid out the way earlier builds kept it, and this build moves nothing on its own; "+
		"`%s` moves it into the machine home once nothing is in flight", resolved.Path, MigrateCommand), true
}

// Moved is one thing the migration moved: what it is, in words, and both ends.
type Moved struct {
	What string `json:"what"`
	From string `json:"from"`
	To   string `json:"to"`
}

// LeftBehind is one thing the migration did not move, and why. Failed is a move
// that was attempted and did not happen, which a second run of the migration
// attempts again; the rest are left on purpose.
type LeftBehind struct {
	What   string `json:"what"`
	Path   string `json:"path"`
	Why    string `json:"why"`
	Failed bool   `json:"failed,omitempty"`
}

// MigrateOptions is what one migration moves, from where to where.
type MigrateOptions struct {
	// From is the home the state is in now, and To the machine home it moves
	// into. They are the same directory where the home is not the platform's
	// earlier default — the machine file or XDG_STATE_HOME named it — and then
	// it is laid out the new way where it stands.
	From string
	To   string
	// ConfigurationHome is the configurations home earlier builds kept, whose
	// external configurations move into their project directories.
	ConfigurationHome string
	// MachineFrom and MachineTo are the machine file's earlier place and its
	// place in the machine home.
	MachineFrom string
	MachineTo   string
	// Checkouts names, by product id, a checkout of the repository a product's
	// state belongs to, where the caller knows one: the checkout the command
	// was run from. The binding of every other product is written from a
	// checkout its records name — a preserved worktree, or the repository an
	// external configuration names — or at its first start.
	Checkouts map[string]string
	Now       func() time.Time
	BoundBy   string
}

// Migration is what one migration did.
type Migration struct {
	From       string       `json:"from"`
	To         string       `json:"to"`
	Moved      []Moved      `json:"moved"`
	LeftBehind []LeftBehind `json:"left_behind"`
	// Products are the products whose records are under To once it is done.
	Products []string `json:"moved_products"`
	// Bound says each binding the migration wrote, in the sentence a first
	// start says.
	Bound []string `json:"bound,omitempty"`
}

// Failed reports a migration that attempted a move and did not make it.
func (m Migration) Failed() bool {
	for _, left := range m.LeftBehind {
		if left.Failed {
			return true
		}
	}
	return false
}

// homeDirectoryMode is what the home and the directories the migration creates
// in it are given: the records are this user's and nobody else's.
const homeDirectoryMode = 0o700

// ConflictError is a migration refused before anything moved, because a
// product's records would land on records already in the machine home.
type ConflictError struct {
	Conflicts []string
}

func (e *ConflictError) Error() string {
	return fmt.Sprintf("nothing was moved, because the machine home already holds records where these would go: %s; "+
		"a home that has been used since it was created is not one the migration merges into, so move those records aside first",
		strings.Join(e.Conflicts, "; "))
}

// mover is one try of one step of the move: the homes it reads and writes, the
// account a person reads, and the step's record in home-move.json, saved after
// every rename so an undo knows each one however the try ends.
type mover struct {
	record           *MoveRecord
	step             *StepRecord
	migration        *Migration
	options          CarryOutOptions
	save             func() error
	from, to         string
	inPlace          bool
	fromRoot, toRoot repowrite.Root
	failures         []string
}

// fail names a move attempted and not made, which fails the step's try.
func (m *mover) fail(left LeftBehind) {
	left.Failed = true
	m.migration.LeftBehind = append(m.migration.LeftBehind, left)
	m.failures = append(m.failures, fmt.Sprintf("%s (%s): %s", left.What, left.Path, left.Why))
}

// leave names something left on purpose, which does not fail the step.
func (m *mover) leave(left LeftBehind) {
	m.migration.LeftBehind = append(m.migration.LeftBehind, left)
}

func (m *mover) move(what string, source repowrite.Root, sourcePath string, target repowrite.Root, targetPath string, worktree bool) bool {
	from := filepath.Join(source.Path(), filepath.FromSlash(sourcePath))
	landed, err := repowrite.Move(source, sourcePath, target, targetPath, homeDirectoryMode)
	if err != nil {
		m.fail(LeftBehind{What: what, Path: from, Why: err.Error()})
		return false
	}
	m.migration.Moved = append(m.migration.Moved, Moved{What: what, From: from, To: landed})
	m.step.Renames = append(m.step.Renames, Rename{From: from, To: filepath.Join(target.Path(), filepath.FromSlash(targetPath)),
		FromRoot: source.Path(), ToRoot: target.Path(), Worktree: worktree})
	if err := m.save(); err != nil {
		m.fail(LeftBehind{What: "the record of " + what, Path: filepath.Join(m.to, MoveRecordName), Why: err.Error()})
	}
	return true
}

// created records a file the move itself wrote, which an undo removes.
func (m *mover) created(target string) {
	m.step.Created = append(m.step.Created, target)
	if err := m.save(); err != nil {
		m.fail(LeftBehind{What: "the record of " + target, Path: filepath.Join(m.to, MoveRecordName), Why: err.Error()})
	}
}

// runStep carries out one try of one step. Every step first looks for what is
// left for it to do — a source still where it was, a binding not yet written —
// and does only that, so a step tried again, or carried out again on a move
// finished from its record, changes nothing that is done. A try fails where any
// move it attempted was not made.
func runStep(record *MoveRecord, step *StepRecord, migration *Migration, options CarryOutOptions, save func() error) error {
	m := &mover{record: record, step: step, migration: migration, options: options, save: save,
		from: filepath.Clean(record.From), to: filepath.Clean(record.To)}
	m.inPlace = SameDirectory(m.from, m.to)
	var err error
	if step.Name != StepCreateHome {
		if m.fromRoot, err = repowrite.NewRoot(m.from); err != nil {
			return fmt.Errorf("open the earlier home %s: %w", m.from, err)
		}
	}
	if err := os.MkdirAll(m.to, homeDirectoryMode); err != nil {
		return fmt.Errorf("create the machine home %s: %w", m.to, err)
	}
	if m.toRoot, err = repowrite.NewRoot(m.to); err != nil {
		return fmt.Errorf("open the machine home %s: %w", m.to, err)
	}
	switch step.Name {
	case StepCreateHome:
	case StepProducts:
		m.moveProducts()
	case StepConfigurations:
		m.moveExternalConfigurations()
	case StepWorktrees:
		m.moveWorktrees()
	case StepRunRecords:
		if options.RewriteRunRecords != nil {
			moved, left, err := options.RewriteRunRecords(m.from, m.to, record.Products)
			migration.Moved = append(migration.Moved, moved...)
			for _, l := range left {
				if l.Failed {
					m.fail(l)
				} else {
					m.leave(l)
				}
			}
			if err != nil {
				m.fail(LeftBehind{What: "the recorded worktree paths", Path: m.to, Why: err.Error()})
			}
		}
	case StepMachineWide:
		m.moveMachineWide()
	case StepMarker:
		m.leaveMarker()
	default:
		return fmt.Errorf("%q is not a step of the move this build knows", step.Name)
	}
	if len(m.failures) > 0 {
		return errors.New(strings.Join(m.failures, "; "))
	}
	return nil
}

// moveProducts is step 2: each product's records into its project directory,
// and its binding written from the checkout its records name.
func (m *mover) moveProducts() {
	products, err := earlierProducts(m.from)
	if err != nil {
		m.fail(LeftBehind{What: "the products' records", Path: m.from, Why: err.Error()})
		return
	}
	for _, id := range products {
		if m.move("the records of "+id, m.fromRoot, path.Join(earlierProductsDirectoryName, id),
			m.toRoot, path.Join(ProjectsDirectoryName, id, StateDirectoryName), false) && !contains(m.record.Products, id) {
			m.record.Products = append(m.record.Products, id)
			_ = m.save()
		}
	}
	removeIfEmpty(m.fromRoot, earlierProductsDirectoryName)
	m.bind(m.record.Products)
}

// bind writes the binding of each product id that has none yet, from the
// checkout the moved records name. One with no checkout named is left for its
// first start to bind, as a first start binds any project.
func (m *mover) bind(ids []string) {
	checkouts := m.checkouts()
	for _, id := range ids {
		if exists(BindingPath(m.to, id)) {
			continue
		}
		checkout, known := checkouts[id]
		if !known {
			m.leave(LeftBehind{What: "the binding of " + id, Path: BindingPath(m.to, id),
				Why: fmt.Sprintf("nothing moved names a checkout of %s's repository, so its first start from that repository binds it and says so", id)})
			continue
		}
		agreement, err := Agree(AgreeOptions{Root: m.to, ProductID: id, Checkout: checkout, Now: m.options.Now, BoundBy: m.options.BoundBy})
		if err != nil {
			m.fail(LeftBehind{What: "the binding of " + id, Path: BindingPath(m.to, id), Why: err.Error()})
			continue
		}
		if agreement.Bound {
			m.migration.Bound = append(m.migration.Bound, agreement.Says(id))
			m.created(BindingPath(m.to, id))
		}
	}
}

// checkouts is the checkout each product's binding is written from: the one
// the command was run from, else the repository an external configuration
// names outright, else the repository a worktree of the product belongs to,
// read where the worktree is now, before or after it moved.
func (m *mover) checkouts() map[string]string {
	checkouts := map[string]string{}
	for id, checkout := range m.record.Checkouts {
		checkouts[id] = checkout
	}
	for _, configuration := range m.externalConfigurations() {
		if _, known := checkouts[configuration.id]; !known && filepath.IsAbs(configuration.repository) {
			if common, err := CommonGitDirectory(configuration.repository); err == nil && common != "" {
				checkouts[configuration.id] = configuration.repository
			}
		}
	}
	for _, id := range m.record.Products {
		if _, known := checkouts[id]; known {
			continue
		}
		if repository := EarlierRepository(m.from, id); repository != "" {
			checkouts[id] = repository
		} else if repository := movedRepository(m.to, id); repository != "" {
			checkouts[id] = repository
		}
	}
	return checkouts
}

// movedRepository is EarlierRepository for a worktree already under its
// project.
func movedRepository(root, productID string) string {
	directory := filepath.Join(ProjectDirectory(root, productID), WorktreesDirectoryName)
	worktrees, err := os.ReadDir(directory)
	if err != nil {
		return ""
	}
	for _, worktree := range worktrees {
		candidate := filepath.Join(directory, worktree.Name())
		if !worktree.IsDir() || !isLinkedWorktree(candidate) {
			continue
		}
		if common, err := CommonGitDirectory(candidate); err == nil && common != "" {
			checkout := RepositoryOf(common)
			if info, err := os.Stat(checkout); err == nil && info.IsDir() && !SameDirectory(checkout, common) {
				return checkout
			}
		}
	}
	return ""
}

// moveMachineWide is step 6: the machine-wide records to the top, which they
// already are in a home laid out in place, and the machine file into the home.
func (m *mover) moveMachineWide() {
	if !m.inPlace {
		for _, name := range []string{OperatorHoldFileName, AccountsDirectoryName, LogsDirectoryName, HeavyChecksDirectoryName, MachineIdentityFileName} {
			if !exists(filepath.Join(m.from, name)) {
				continue
			}
			m.move(machineWideWhat(name), m.fromRoot, name, m.toRoot, name, false)
		}
	}
	if machineFrom := strings.TrimSpace(m.record.MachineFrom); machineFrom != "" && exists(machineFrom) {
		machineTo := filepath.Clean(m.record.MachineTo)
		if exists(machineTo) {
			m.leave(LeftBehind{What: "the earlier machine file", Path: machineFrom,
				Why: fmt.Sprintf("%s already exists and is the one read, so the earlier file is left for you to compare and remove", machineTo)})
		} else if sourceRoot, err := repowrite.NewRoot(filepath.Dir(machineFrom)); err != nil {
			m.fail(LeftBehind{What: "the machine file", Path: machineFrom, Why: err.Error()})
		} else if targetRoot, err := ensureRoot(filepath.Dir(machineTo)); err != nil {
			m.fail(LeftBehind{What: "the machine file", Path: machineFrom, Why: err.Error()})
		} else {
			m.move("the machine file", sourceRoot, filepath.Base(machineFrom), targetRoot, filepath.Base(machineTo), false)
		}
	}
	if configurations := strings.TrimSpace(m.record.ConfigurationHome); configurations != "" {
		if root, err := repowrite.NewRoot(configurations); err == nil {
			removeIfEmpty(root, ProjectsDirectoryName)
		}
		removeEmptyDirectory(configurations)
	}
}

// leaveMarker is step 7: name what is left in the earlier home, leave the
// marker naming the new one there, and point every bound repository's
// state-root marker at the new home.
func (m *mover) leaveMarker() {
	if m.inPlace {
		return
	}
	if entries, err := os.ReadDir(m.from); err == nil {
		for _, entry := range entries {
			switch entry.Name() {
			case MovedMarkerName, MovingFileName, MovingLockFileName:
				continue
			}
			m.leave(LeftBehind{What: entry.Name(), Path: filepath.Join(m.from, entry.Name()),
				Why: "it is not a record the harness keeps for a product or for the machine, so it is yours to keep or remove"})
		}
	}
	markerPath := filepath.Join(m.from, MovedMarkerName)
	if moved, ok := MovedTo(m.from); !ok || !SameDirectory(moved, m.to) {
		existed := exists(markerPath)
		marker := fmt.Sprintf("%s\nThe harness's state was moved from here to %s by `%s`. Nothing reads this directory any more.\n", m.to, m.to, MigrateCommand)
		if _, err := m.fromRoot.WriteFile(MovedMarkerName, []byte(marker)); err != nil {
			m.fail(LeftBehind{What: "the marker naming the machine home", Path: markerPath, Why: err.Error()})
			return
		}
		if !existed {
			m.created(markerPath)
		}
	}
	if m.options.FollowRootMarkers != nil {
		// A marker that could not be reached is named, NOT MOVED, and does not
		// fail the step: that checkout follows the state to its new place on its
		// next command, because the marker left in the earlier home says where.
		moved, left := m.options.FollowRootMarkers(m.from, m.to)
		m.migration.Moved = append(m.migration.Moved, moved...)
		for _, l := range left {
			m.leave(l)
		}
	}
}

// ProductIDs lists the products a home keeps records for, in whichever layout
// it is in, by the names of their directories.
func ProductIDs(root string) ([]string, error) {
	if EarlierLayout(root) {
		return earlierProducts(root)
	}
	return productDirectories(filepath.Join(root, ProjectsDirectoryName))
}

// earlierProducts lists the products a home laid out the earlier way keeps
// records for, by the names of their directories under products/.
func earlierProducts(root string) ([]string, error) {
	return productDirectories(filepath.Join(root, earlierProductsDirectoryName))
}

func productDirectories(listing string) ([]string, error) {
	entries, err := os.ReadDir(listing)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the products in %s: %w", listing, err)
	}
	var products []string
	for _, entry := range entries {
		if entry.IsDir() && domain.ValidateIdentifier("product id", entry.Name()) == nil {
			products = append(products, entry.Name())
		}
	}
	sort.Strings(products)
	return products, nil
}

// externalConfiguration is one external configuration, where it is now —
// still in the earlier configurations home, or already in its project
// directory — with the product id and repository it names.
type externalConfiguration struct {
	id, repository string
}

// externalConfigurations reads every external configuration a move carries,
// before or after it moved, for the checkouts their bindings are written from.
func (m *mover) externalConfigurations() []externalConfiguration {
	var found []externalConfiguration
	if configurations := strings.TrimSpace(m.record.ConfigurationHome); configurations != "" {
		keys, _ := os.ReadDir(filepath.Join(configurations, ProjectsDirectoryName))
		for _, key := range keys {
			if id, repository, err := externalProductID(filepath.Join(configurations, ProjectsDirectoryName, key.Name(), ConfigFileName)); err == nil {
				found = append(found, externalConfiguration{id: id, repository: repository})
			}
		}
	}
	for _, id := range m.record.Configured {
		if _, repository, err := externalProductID(filepath.Join(ProjectDirectory(m.to, id), ConfigFileName)); err == nil {
			found = append(found, externalConfiguration{id: id, repository: repository})
		}
	}
	return found
}

// moveExternalConfigurations is step 3: each repository's directory in the
// earlier configurations home into the project directory of the product id its
// configuration names, entry by entry, so personas kept beside a configuration
// stay beside it, and the binding of each such project that has none written.
func (m *mover) moveExternalConfigurations() {
	configurations := strings.TrimSpace(m.record.ConfigurationHome)
	if configurations == "" {
		return
	}
	keys, err := os.ReadDir(filepath.Join(configurations, ProjectsDirectoryName))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			m.fail(LeftBehind{What: "the external configurations", Path: configurations, Why: err.Error()})
		}
		m.bind(m.record.Configured)
		return
	}
	root, err := repowrite.NewRoot(configurations)
	if err != nil {
		m.fail(LeftBehind{What: "the external configurations", Path: configurations, Why: err.Error()})
		return
	}
	for _, key := range keys {
		if !key.IsDir() {
			continue
		}
		directory := filepath.Join(configurations, ProjectsDirectoryName, key.Name())
		id, _, err := externalProductID(filepath.Join(directory, ConfigFileName))
		if err != nil {
			m.leave(LeftBehind{What: "the external configuration " + key.Name(), Path: directory,
				Why: "its product id could not be read, so there is no project directory to move it into: " + err.Error()})
			continue
		}
		entries, err := os.ReadDir(directory)
		if err != nil {
			m.fail(LeftBehind{What: "the external configuration of " + id, Path: directory, Why: err.Error()})
			continue
		}
		for _, entry := range entries {
			what := "the external configuration of " + id
			if entry.Name() != ConfigFileName {
				what = fmt.Sprintf("%s, kept beside the external configuration of %s", entry.Name(), id)
			}
			if m.move(what, root, path.Join(ProjectsDirectoryName, key.Name(), entry.Name()), m.toRoot, path.Join(ProjectsDirectoryName, id, entry.Name()), false) &&
				entry.Name() == ConfigFileName && !contains(m.record.Configured, id) {
				m.record.Configured = append(m.record.Configured, id)
				_ = m.save()
			}
		}
		removeIfEmpty(root, path.Join(ProjectsDirectoryName, key.Name()))
	}
	m.bind(m.record.Configured)
}

// externalProductID reads the product id, and the repository where it is named
// outright, from an external configuration. Nothing else in it is read: the
// migration moves the file, and loading it is the configuration package's.
func externalProductID(configuration string) (string, string, error) {
	content, err := os.ReadFile(configuration)
	if err != nil {
		return "", "", err
	}
	var document struct {
		Product struct {
			ID         string `yaml:"id"`
			Repository string `yaml:"repository"`
		} `yaml:"product"`
	}
	if err := yaml.Unmarshal(content, &document); err != nil {
		return "", "", err
	}
	id := strings.TrimSpace(document.Product.ID)
	if err := domain.ValidateIdentifier("product id", id); err != nil {
		return "", "", err
	}
	return id, strings.TrimSpace(document.Product.Repository), nil
}

// moveWorktrees is step 4: every worktree the earlier layout cut under
// worktrees/<product id>/<repository id>/ to its project's worktrees/, with
// Git asked, from inside each, to record the path it now has: a linked worktree
// that moved still names its repository, and `git worktree repair` run in it
// rewrites both its own link and the repository's record of where it is.
func (m *mover) moveWorktrees() {
	from := m.from
	products, err := os.ReadDir(filepath.Join(from, earlierWorktreesDirectoryName))
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			m.fail(LeftBehind{What: "the worktrees", Path: filepath.Join(from, earlierWorktreesDirectoryName), Why: err.Error()})
		}
		return
	}
	for _, product := range products {
		id := product.Name()
		if !product.IsDir() || domain.ValidateIdentifier("product id", id) != nil {
			continue
		}
		repositories, err := os.ReadDir(filepath.Join(from, earlierWorktreesDirectoryName, id))
		if err != nil {
			m.fail(LeftBehind{What: "the worktrees of " + id, Path: filepath.Join(from, earlierWorktreesDirectoryName, id), Why: err.Error()})
			continue
		}
		for _, repository := range repositories {
			if !repository.IsDir() {
				continue
			}
			within := path.Join(earlierWorktreesDirectoryName, id, repository.Name())
			worktrees, err := os.ReadDir(filepath.Join(from, filepath.FromSlash(within)))
			if err != nil {
				m.fail(LeftBehind{What: "the worktrees of " + id, Path: filepath.Join(from, filepath.FromSlash(within)), Why: err.Error()})
				continue
			}
			for _, worktree := range worktrees {
				what := fmt.Sprintf("the worktree %s of %s", worktree.Name(), id)
				m.move(what, m.fromRoot, path.Join(within, worktree.Name()), m.toRoot, path.Join(ProjectsDirectoryName, id, WorktreesDirectoryName, worktree.Name()), true)
			}
			removeIfEmpty(m.fromRoot, within)
		}
		removeIfEmpty(m.fromRoot, path.Join(earlierWorktreesDirectoryName, id))
	}
	// worktrees/ is the earlier layout's alone, in a home laid out in place as
	// in the one emptied; the machine home keeps worktrees under each project.
	removeIfEmpty(m.fromRoot, earlierWorktreesDirectoryName)
	m.repairMoved()
}

// repairMoved tells Git where every worktree this step has moved now is, on
// every try, including one moved by an earlier try whose repair failed: `git
// worktree repair` changes nothing where Git already knows.
func (m *mover) repairMoved() {
	for _, rename := range m.step.Renames {
		if !rename.Worktree || !isLinkedWorktree(rename.To) {
			continue
		}
		if err := repairWorktree(rename.To); err != nil {
			m.fail(LeftBehind{What: "the repository's record of the worktree " + filepath.Base(rename.To), Path: rename.To,
				Why: fmt.Sprintf("the worktree moved and Git could not be told where it is now (%v); `git worktree repair %s` run from its repository records it", err, rename.To)})
		}
	}
}

// MigratedWorktreePath is where a worktree path a run recorded in the earlier
// layout is once the migration has moved it — `worktrees/<id>/<repository
// id>/<name>` under from is `projects/<id>/worktrees/<name>` under to — and
// whether the recorded path is one the migration moves at all. It is read off
// the paths rather than off a record of the moves, so rewriting a run record is
// as safe to repeat as the move was.
func MigratedWorktreePath(from, to, productID, recorded string) (string, bool) {
	recorded = filepath.Clean(strings.TrimSpace(recorded))
	if recorded == "." || !filepath.IsAbs(recorded) {
		return "", false
	}
	for _, base := range []string{filepath.Clean(from), resolvedOrSelf(from)} {
		relative, err := filepath.Rel(filepath.Join(base, earlierWorktreesDirectoryName, productID), recorded)
		if err != nil {
			continue
		}
		parts := strings.Split(filepath.ToSlash(relative), "/")
		if len(parts) != 2 || parts[0] == ".." || parts[0] == "." || parts[1] == ".." {
			continue
		}
		return filepath.Join(ProjectDirectory(to, productID), WorktreesDirectoryName, parts[1]), true
	}
	return "", false
}

func resolvedOrSelf(value string) string {
	if resolved, err := filepath.EvalSymlinks(value); err == nil {
		return resolved
	}
	return filepath.Clean(value)
}

// isLinkedWorktree reports a directory whose .git is a file naming the
// repository it belongs to, which is every worktree the harness cuts.
func isLinkedWorktree(directory string) bool {
	info, err := os.Lstat(filepath.Join(directory, ".git"))
	return err == nil && info.Mode().IsRegular()
}

// repairWorktree tells the repository a linked worktree belongs to where the
// worktree now is.
func repairWorktree(worktree string) error {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	output, err := exec.CommandContext(ctx, "git", "-C", worktree, "worktree", "repair").CombinedOutput()
	if err != nil {
		if said := strings.TrimSpace(string(output)); said != "" {
			return fmt.Errorf("%w: %s", err, said)
		}
		return err
	}
	return nil
}

func machineWideWhat(name string) string {
	switch name {
	case OperatorHoldFileName:
		return "the operator's pause"
	case AccountsDirectoryName:
		return "the provider accounts"
	case HeavyChecksDirectoryName:
		return "the record of heavy check places"
	case MachineIdentityFileName:
		return "this machine's identity"
	default:
		return "the harness's logs"
	}
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func exists(target string) bool {
	_, err := os.Lstat(target)
	return err == nil
}

// ensureRoot is a directory to write through, created where it is missing.
func ensureRoot(directory string) (repowrite.Root, error) {
	if err := os.MkdirAll(directory, homeDirectoryMode); err != nil {
		return repowrite.Root{}, fmt.Errorf("create %s: %w", directory, err)
	}
	return repowrite.NewRoot(directory)
}

// removeIfEmpty removes a directory the migration emptied, and leaves one that
// still holds anything.
func removeIfEmpty(root repowrite.Root, relative string) {
	entries, err := os.ReadDir(filepath.Join(root.Path(), filepath.FromSlash(relative)))
	if err != nil || len(entries) > 0 {
		return
	}
	_, _ = root.RemoveDirectory(relative)
}

// removeEmptyDirectory removes the configurations home itself once nothing is
// left in it, through the directory that holds it.
func removeEmptyDirectory(directory string) {
	parent, err := repowrite.NewRoot(filepath.Dir(directory))
	if err != nil {
		return
	}
	removeIfEmpty(parent, filepath.Base(directory))
}
