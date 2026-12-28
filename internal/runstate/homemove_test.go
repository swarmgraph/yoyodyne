package runstate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// moveFixture is an earlier home holding one product's records with a run
// record naming a kept worktree of a real repository, the machine-wide records,
// the per-product machine identifier, an external configuration of a second
// product, and the machine file where earlier builds kept it. The machine home
// is ~/.yoyodyne of a home directory the test sets, so a process resolving
// either home finds the move's record.
type moveFixture struct {
	base, from, to, configurations string
	checkout, other, worktree      string
	runID                          string
	options                        HomeMoveOptions
	waits                          []time.Duration
}

func gitRun(t *testing.T, directory string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", directory}, args...)...)
	command.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, output)
	}
	return string(output)
}

func committedRepository(t *testing.T) string {
	t.Helper()
	repository := t.TempDir()
	gitRun(t, repository, "init", "-q")
	gitRun(t, repository, "commit", "-q", "--allow-empty", "-m", "start")
	return repository
}

func writeMoveFile(t *testing.T, target, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func newMoveFixture(t *testing.T) *moveFixture {
	t.Helper()
	base := t.TempDir()
	t.Setenv("HOME", base)
	f := &moveFixture{base: base, from: filepath.Join(base, "earlier"), to: filepath.Join(base, home.DirectoryName),
		configurations: filepath.Join(base, ".config", "yoyodyne")}
	f.checkout, f.other = committedRepository(t), committedRepository(t)
	f.worktree = filepath.Join(f.from, "worktrees", "yoyodyne", "yoyodyne", "yoyodyne-task-01234567")
	for _, directory := range []string{filepath.Dir(f.worktree), filepath.Join(f.from, "products", "yoyodyne")} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	gitRun(t, f.checkout, "worktree", "add", "-q", "-b", "yoyodyne/task/01234567", f.worktree)

	store, err := NewStore(f.from, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	run := testState(t, StatusFailed)
	run.WorktreePath, run.Branch, run.BaseCommit, run.TargetBranch = f.worktree, "yoyodyne/task/01234567", strings.Repeat("a", 40), "main"
	if err := store.Create(run); err != nil {
		t.Fatal(err)
	}
	f.runID = run.RunID
	if _, err := store.machine(); err != nil {
		t.Fatal(err)
	}
	if _, err := home.MachineIdentity(f.from); err != nil {
		t.Fatal(err)
	}
	writeMoveFile(t, filepath.Join(f.from, home.OperatorHoldFileName), "{}\n")
	writeMoveFile(t, filepath.Join(f.from, home.AccountsDirectoryName, "work", "settings.json"), "{\"account\":\"work\"}\n")
	writeMoveFile(t, filepath.Join(f.from, home.LogsDirectoryName, "harness.log"), "a line\n")
	writeMoveFile(t, filepath.Join(f.configurations, home.ProjectsDirectoryName, "0123abcd", home.ConfigFileName),
		"version: 1\nproduct:\n  id: other\n  repository: "+f.other+"\n")
	writeMoveFile(t, filepath.Join(f.configurations, home.ProjectsDirectoryName, "0123abcd", "personas", "developer.md"), "# developer\n")
	writeMoveFile(t, filepath.Join(f.configurations, home.MachineFileName), "# this machine\n")
	if err := AgreeRoot(f.checkout, ResolvedRoot{Path: f.from, Origin: RootOriginEarlierDefault}); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	f.options = HomeMoveOptions{
		MigrateOptions: home.MigrateOptions{From: f.from, To: f.to, ConfigurationHome: f.configurations,
			MachineFrom: filepath.Join(f.configurations, home.MachineFileName), MachineTo: filepath.Join(f.to, home.MachineFileName),
			Checkouts: map[string]string{"yoyodyne": f.checkout}, Now: func() time.Time { return now }, BoundBy: "the test"},
		ReportProduct: "yoyodyne",
		Wait: func(_ context.Context, wait time.Duration) error {
			f.waits = append(f.waits, wait)
			return nil
		},
	}
	return f
}

// roots is every directory the move reads or writes.
func (f *moveFixture) roots() []string { return []string{f.from, f.to, f.configurations} }

// snapshot is every file and directory under the move's roots with its
// contents, leaving out the move's own record, which marks steps done.
func (f *moveFixture) snapshot(t *testing.T) map[string]string {
	t.Helper()
	listed := map[string]string{}
	for _, root := range f.roots() {
		_ = filepath.WalkDir(root, func(target string, entry fs.DirEntry, err error) error {
			if err != nil || entry.Name() == home.MoveRecordName || entry.Name() == home.MoveLeaseName {
				return nil
			}
			if entry.IsDir() {
				listed[target] = "directory"
				return nil
			}
			content, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(content)
			listed[target] = hex.EncodeToString(sum[:])
			return nil
		})
	}
	return listed
}

// originals is every file under the move's roots, by name and contents.
func (f *moveFixture) originals(t *testing.T) []string {
	t.Helper()
	var files []string
	for target, sum := range f.snapshot(t) {
		if sum != "directory" {
			files = append(files, filepath.Base(target)+" "+sum)
		}
	}
	sort.Strings(files)
	return files
}

// assertNothingLost finds every file that was under the move's roots before it
// under one of them now, with its contents, except the two kinds of file the
// move rewrites on purpose: a run record, and a moved worktree's link to its
// repository.
func (f *moveFixture) assertNothingLost(t *testing.T, before []string) {
	t.Helper()
	now := map[string]int{}
	names := map[string]int{}
	for _, file := range f.originals(t) {
		now[file]++
		names[strings.Fields(file)[0]]++
	}
	for _, file := range before {
		name := strings.Fields(file)[0]
		if name == ".git" || strings.HasSuffix(name, ".json") && strings.HasPrefix(name, "run-") {
			if names[name] == 0 {
				t.Errorf("%s was under one of the homes before the move and is in neither now", name)
			}
			names[name]--
			continue
		}
		if now[file] == 0 {
			t.Errorf("%s was under one of the homes before the move and is in neither now", file)
		}
		now[file]--
	}
}

func readFile(t *testing.T, target string) string {
	t.Helper()
	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

func reportsOf(t *testing.T, root string) []report.Report {
	t.Helper()
	store, err := NewReportStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	reports, err := store.List()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return reports
}

// Each of the seven steps, carried out a second time straight after the first,
// changes nothing in either home; the move then finishes, every record is where
// the machine home keeps it, the machine keeps both the identity at the top of
// the home and the one among its run records, and every file the earlier home
// held is in the new one.
func TestEveryStepOfTheHomeMoveCarriedOutTwiceChangesNothingTheSecondTime(t *testing.T) {
	f := newMoveFixture(t)
	before := f.originals(t)
	identity := readFile(t, filepath.Join(f.from, home.MachineIdentityFileName))
	perProduct := readFile(t, filepath.Join(f.from, "products", "yoyodyne", "runs", machineFileName))

	steps := HomeMoveSteps(f.options)
	for _, step := range home.MoveSteps {
		if _, err := home.CarryOutStep(steps, step); err != nil {
			t.Fatalf("CarryOutStep(%q) = %v", step, err)
		}
		first := f.snapshot(t)
		again, err := home.CarryOutStep(steps, step)
		if err != nil || len(again.Moved) != 0 {
			t.Fatalf("CarryOutStep(%q) again = %+v, %v; want nothing moved", step, again.Moved, err)
		}
		if second := f.snapshot(t); !reflect.DeepEqual(first, second) {
			t.Fatalf("carrying out %q again changed the homes:\nfirst  %v\nsecond %v", step, first, second)
		}
	}
	if _, outcome, err := CarryOutHomeMove(context.Background(), f.options); err != nil || !outcome.Finished {
		t.Fatalf("CarryOutHomeMove() after every step = %+v, %v; want it finished", outcome, err)
	}
	if _, found, _ := home.ReadMoveRecord(f.to); found {
		t.Fatal("home-move.json is still there after the move finished")
	}

	if got := readFile(t, filepath.Join(f.to, home.MachineIdentityFileName)); got != identity {
		t.Errorf("the machine's identity after the move = %q, want %q", got, identity)
	}
	if got := readFile(t, filepath.Join(home.ProjectDirectory(f.to, "yoyodyne"), home.StateDirectoryName, "runs", machineFileName)); got != perProduct {
		t.Errorf("the run records' machine identifier after the move = %q, want %q", got, perProduct)
	}
	moved := filepath.Join(home.ProjectDirectory(f.to, "yoyodyne"), home.WorktreesDirectoryName, "yoyodyne-task-01234567")
	if listing := gitRun(t, f.checkout, "worktree", "list", "--porcelain"); !strings.Contains(listing, "yoyodyne-task-01234567") || strings.Contains(listing, f.worktree) {
		t.Errorf("git worktree list = %s, want the worktree at %s and not at %s", listing, moved, f.worktree)
	}
	gitRun(t, moved, "status", "--short")
	store, _ := NewStore(f.to, "yoyodyne")
	recorded, err := store.Load(f.runID)
	if err != nil || recorded.HomeMigration == nil || recorded.HomeMigration.FromWorktreePath != f.worktree || !strings.HasSuffix(recorded.WorktreePath, "yoyodyne-task-01234567") {
		t.Fatalf("the run record after the move = %+v, %v; want the new path with the old one kept", recorded.HomeMigration, err)
	}
	if movedTo, ok := home.MovedTo(f.from); !ok || !home.SameDirectory(movedTo, f.to) {
		t.Errorf("the marker in the earlier home names %q, %v; want %s", movedTo, ok, f.to)
	}
	if _, err := os.Stat(filepath.Join(home.ProjectDirectory(f.to, "other"), home.ConfigFileName)); err != nil {
		t.Errorf("the external configuration is not in its project directory: %v", err)
	}
	for _, id := range []string{"yoyodyne", "other"} {
		if _, err := os.Stat(home.BindingPath(f.to, id)); err != nil {
			t.Errorf("the binding of %s was not written: %v", id, err)
		}
	}
	f.assertNothingLost(t, before)
}

// A process starting while home-move.json shows a step not done does no work in
// either home: it is refused before it records anything, whichever home it
// resolved. Carrying the move out again finishes it from the record, and the
// refusal goes with the record.
func TestAProcessStartingDuringAnInterruptedMoveDoesNoWorkAndTheMoveFinishes(t *testing.T) {
	f := newMoveFixture(t)
	before := f.originals(t)
	steps := HomeMoveSteps(f.options)
	for _, step := range home.MoveSteps[:3] {
		if _, err := home.CarryOutStep(steps, step); err != nil {
			t.Fatalf("CarryOutStep(%q) = %v", step, err)
		}
	}
	fresh := committedRepository(t)
	for _, root := range []string{f.to, f.from} {
		var underWay *home.MoveUnderWayError
		if err := AgreeRoot(fresh, ResolvedRoot{Path: root}); !errors.As(err, &underWay) || underWay.Step != home.StepWorktrees {
			t.Fatalf("AgreeRoot() on %s during the move = %v, want it refused naming the step not done", root, err)
		}
		if _, err := os.Stat(filepath.Join(fresh, ".git", filepath.FromSlash(RootMarkerName))); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a refused process recorded a state-root marker (%v)", err)
		}
	}
	if named, err := HomeMoveUnderWay(f.from, f.to); err != nil || len(named) != 0 {
		t.Fatalf("HomeMoveUnderWay() = %v, %v; want an interrupted move with nobody carrying it out left to be finished", named, err)
	}

	if _, outcome, err := CarryOutHomeMove(context.Background(), f.options); err != nil || !outcome.Finished {
		t.Fatalf("CarryOutHomeMove() = %+v, %v; want the interrupted move finished", outcome, err)
	}
	if err := AgreeRoot(f.checkout, ResolvedRoot{Path: f.to}); err != nil {
		t.Fatalf("AgreeRoot() after the move = %v", err)
	}
	f.assertNothingLost(t, before)
}

// A step that keeps failing is tried again after one, five and fifteen minutes,
// and on its fourth failure every step already done is undone, each as a
// rename: the worktree is back and repaired at its old path, the run record has
// a second note restoring its old path, home-move.json is gone, the record of
// earlier attempts to move is as it was, and one warning report goes to the development manager naming the step, its
// error, and both homes. Nothing the homes held is lost.
func TestAStepFailingFourTimesUndoesTheMoveAndReportsIt(t *testing.T) {
	f := newMoveFixture(t)
	// The accounts cannot move onto accounts already in the machine home.
	writeMoveFile(t, filepath.Join(f.to, home.AccountsDirectoryName, "already-there"), "x\n")
	before := f.originals(t)
	moving, err := NewMovingStore(f.from)
	if err != nil {
		t.Fatal(err)
	}
	endWith(t, moving, MovingEnded, 2)
	kept, err := os.ReadFile(moving.Path())
	if err != nil {
		t.Fatal(err)
	}

	migration, outcome, err := CarryOutHomeMove(context.Background(), f.options)
	if err != nil || !outcome.Undone || migration.Failed() && !strings.Contains(migration.LeftBehind[len(migration.LeftBehind)-1].What, "accounts") || outcome.FailedStep != home.StepMachineWide {
		t.Fatalf("CarryOutHomeMove() = %+v, %v; want it undone after the machine-wide step failed", outcome, err)
	}
	if want := []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute}; !reflect.DeepEqual(f.waits, want) {
		t.Errorf("waits between tries = %v, want %v", f.waits, want)
	}
	for _, gone := range []string{filepath.Join(f.to, home.MoveRecordName), home.ProjectDirectory(f.to, "yoyodyne")} {
		if _, err := os.Lstat(gone); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is still there after the move was undone (%v)", gone, err)
		}
	}
	if after, err := os.ReadFile(moving.Path()); err != nil || string(after) != string(kept) {
		t.Errorf("moving.json after the undo = %q, %v; want the attempts it keeps left as they were: %q", after, err, kept)
	}
	if !home.EarlierLayout(f.from) {
		t.Error("the earlier home no longer holds the products' records")
	}
	if listing := gitRun(t, f.checkout, "worktree", "list", "--porcelain"); !strings.Contains(listing, "earlier/worktrees/yoyodyne") {
		t.Errorf("git worktree list = %s, want the worktree back at %s", listing, f.worktree)
	}
	gitRun(t, f.worktree, "status", "--short")
	store, _ := NewStore(f.from, "yoyodyne")
	recorded, err := store.Load(f.runID)
	if err != nil || recorded.WorktreePath != f.worktree || recorded.HomeMigration == nil || recorded.HomeMigrationUndone == nil ||
		!strings.Contains(recorded.HomeMigrationUndone.FromWorktreePath, home.DirectoryName) {
		t.Fatalf("the run record after the undo = %+v / %+v / %+v, %v; want its old path back with both notes",
			recorded.WorktreePath, recorded.HomeMigration, recorded.HomeMigrationUndone, err)
	}
	reports := reportsOf(t, f.from)
	if len(reports) != 1 || reports[0].Severity != report.SeverityWarning || reports[0].For != "development-manager" {
		t.Fatalf("reports = %+v, want one warning to the development manager", reports)
	}
	for _, want := range []string{home.StepMachineWide, "already exists", f.from, f.to} {
		if !strings.Contains(reports[0].Message, want) {
			t.Errorf("report = %q, want it to name %q", reports[0].Message, want)
		}
	}
	if err := AgreeRoot(f.checkout, ResolvedRoot{Path: f.from}); err != nil {
		t.Errorf("AgreeRoot() on the earlier home after the undo = %v, want work to start there again", err)
	}
	f.assertNothingLost(t, before)
}

// Undoing a move leaves the record of an attempt still under way in place,
// because only the supervisor carrying the attempt may mark it ended.
func TestUndoingAMoveLeavesAnAttemptUnderWayToItsSupervisor(t *testing.T) {
	f := newMoveFixture(t)
	writeMoveFile(t, filepath.Join(f.to, home.AccountsDirectoryName, "already-there"), "x\n")
	moving, err := NewMovingStore(f.from)
	if err != nil {
		t.Fatal(err)
	}
	endWith(t, moving, MovingMoving, 1)
	if _, outcome, err := CarryOutHomeMove(context.Background(), f.options); err != nil || !outcome.Undone {
		t.Fatalf("CarryOutHomeMove() = %+v, %v; want it undone", outcome, err)
	}
	if record, underway, err := moving.Underway(); err != nil || !underway || record.Phase != MovingMoving || record.CreatedBy != movingCreator || record.GaveUpInARow != 1 {
		t.Fatalf("moving.json after the undo = %+v, %v, %v; want the attempt left for its supervisor to end", record, underway, err)
	}
	if _, wrote, err := moving.Write(context.Background(), MovingStillCarriedBy(movingCreator), func(current Moving, _ bool) Moving {
		current.Phase = MovingEnded
		return current
	}); err != nil || !wrote {
		t.Fatalf("the supervisor ending its attempt: wrote %v, %v", wrote, err)
	}
	if named, err := HomeMoveUnderWay(f.from, f.to); err != nil || len(named) != 0 {
		t.Fatalf("HomeMoveUnderWay() once the attempt ended = %v, %v; want nothing under way", named, err)
	}
}

// Where undoing fails too, the record stays, so nothing starts in either home,
// and one critical report goes to the development manager naming the step,
// both homes, and what each holds.
func TestAFailedUndoLeavesTheMoveRecordedAndReportsItCritical(t *testing.T) {
	f := newMoveFixture(t)
	writeMoveFile(t, filepath.Join(f.to, home.AccountsDirectoryName, "already-there"), "x\n")
	blocker := filepath.Join(f.from, "products", "yoyodyne", "in-the-way")
	f.options.Wait = func(_ context.Context, wait time.Duration) error {
		f.waits = append(f.waits, wait)
		if len(f.waits) == 3 {
			writeMoveFile(t, blocker, "x\n")
		}
		return nil
	}
	migration, outcome, err := CarryOutHomeMove(context.Background(), f.options)
	for _, left := range migration.LeftBehind {
		if left.What == "the report to the development manager" {
			t.Fatalf("the report could not be filed: %s", left.Why)
		}
	}
	if err != nil || !outcome.UndoFailed || outcome.FailedStep != home.StepMachineWide || len(outcome.FromHolds) == 0 || len(outcome.ToHolds) == 0 {
		t.Fatalf("CarryOutHomeMove() = %+v, %v; want the undo to fail and say what each home holds", outcome, err)
	}
	record, found, err := home.ReadMoveRecord(f.to)
	if err != nil || !found || !record.Undoing {
		t.Fatalf("home-move.json = %+v, %v, %v; want it kept, marked as undoing", record, found, err)
	}
	var underWay *home.MoveUnderWayError
	if err := AgreeRoot(f.checkout, ResolvedRoot{Path: f.from}); !errors.As(err, &underWay) || !underWay.Undoing {
		t.Fatalf("AgreeRoot() after a failed undo = %v, want nothing started", err)
	}
	var critical []report.Report
	for _, root := range []string{f.from, f.to} {
		for _, filed := range reportsOf(t, root) {
			if filed.Severity == report.SeverityCritical {
				critical = append(critical, filed)
			}
		}
	}
	if len(critical) != 1 {
		t.Fatalf("critical reports = %+v, want one", critical)
	}
	for _, want := range []string{home.StepMachineWide, f.from, f.to, "now holds", home.MigrateCommand} {
		if !strings.Contains(critical[0].Message, want) {
			t.Errorf("report = %q, want it to name %q", critical[0].Message, want)
		}
	}
}
