package maintain

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	goingRun = "run-1111111111111111aaaaaaaaaaaaaaaa"
	endedRun = "run-2222222222222222bbbbbbbbbbbbbbbb"
)

// temporaryFixture is a harness temporary folder holding a check folder for
// each of a going and an ended run, and a run store that knows both.
type temporaryFixture struct {
	temporary string
	store     *runstate.Store
	clearing  *TemporaryFolders
	now       time.Time
}

func newTemporaryFixture(t *testing.T) temporaryFixture {
	t.Helper()
	temporary, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	store, err := runstate.NewStore(t.TempDir(), "calc")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(store.Root(), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{goingRun, endedRun} {
		if err := os.WriteFile(filepath.Join(store.Root(), id+".json"), []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	return temporaryFixture{
		temporary: temporary,
		store:     store,
		now:       now,
		clearing:  &TemporaryFolders{Root: temporary, Runs: store, Age: 24 * time.Hour, Now: func() time.Time { return now }},
	}
}

// folder makes a folder under the temporary folder with one file in it, and
// sets everything in it to have changed at changed.
func (f temporaryFixture) folder(t *testing.T, relative string, changed time.Time) string {
	t.Helper()
	path := filepath.Join(f.temporary, relative)
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "object"), []byte("compiled"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, each := range []string{filepath.Join(path, "object"), path} {
		if err := os.Chtimes(each, changed, changed); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

// The step leaves the folder of a run whose lease is held, saying so, and
// removes the folder of a run that has ended, saying what it freed.
func TestTheStepLeavesAGoingRunsCheckFolderAndRemovesAnEndedRuns(t *testing.T) {
	t.Parallel()
	f := newTemporaryFixture(t)
	going := f.folder(t, filepath.Join(checks.CheckTemporaryFolder, checks.CheckFolderID(goingRun)), f.now)
	ended := f.folder(t, filepath.Join(checks.CheckTemporaryFolder, checks.CheckFolderID(endedRun)+"-0a0b0c0d"), f.now)
	lease, held, err := f.store.TryIdleRun(goingRun)
	if err != nil || !held {
		t.Fatalf("TryIdleRun() = %v, %v", held, err)
	}
	defer lease.Release()

	step := f.clearing.Clear(context.Background())
	if step.Outcome != runstate.StepRan {
		t.Fatalf("step = %#v, want it ran", step)
	}
	if _, err := os.Stat(going); err != nil {
		t.Fatalf("the going run's folder was removed: %v", err)
	}
	if _, err := os.Lstat(ended); !os.IsNotExist(err) {
		t.Fatalf("the ended run's folder is still there: %v", err)
	}
	for _, want := range []string{"removed 1 folder(s)", ended, "8 bytes", going + ", because run " + goingRun + " is going"} {
		if !strings.Contains(step.Detail, want) {
			t.Errorf("step detail = %q, want it to say %q", step.Detail, want)
		}
	}
	// The ended run's lease was let go of once its folder was removed.
	again, free, err := f.store.TryIdleRun(endedRun)
	if err != nil || !free {
		t.Fatalf("the ended run's lease is still held after the step: %v, %v", free, err)
	}
	again.Release()
}

// A folder whose run this harness has no record of is left, with the reason,
// since it may be another factory's run on this machine.
func TestTheStepLeavesACheckFolderWhoseRunItCannotFind(t *testing.T) {
	t.Parallel()
	f := newTemporaryFixture(t)
	other := f.folder(t, filepath.Join(checks.CheckTemporaryFolder, "run-99999999"), f.now.Add(-30*24*time.Hour))

	step := f.clearing.Clear(context.Background())
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("a folder of a run this harness does not know was removed: %v", err)
	}
	if !strings.Contains(step.Detail, "no run of this product has an id beginning run-99999999") {
		t.Fatalf("step detail = %q, want why it was left", step.Detail)
	}
}

// A Go build folder in which something changed within the age is left; one in
// which nothing has changed for longer is removed, in the harness's temporary
// folder and in a provider session's.
func TestTheStepRemovesOnlyGoBuildFoldersOlderThanTheAge(t *testing.T) {
	t.Parallel()
	f := newTemporaryFixture(t)
	session, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f.clearing.SessionFolders = []string{session, filepath.Join(session, "not-there")}
	recent := f.folder(t, "go-build111", f.now.Add(-time.Hour))
	old := f.folder(t, "go-build222", f.now.Add(-25*time.Hour))
	sessionOld := filepath.Join(session, "go-build333")
	if err := os.MkdirAll(sessionOld, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(sessionOld, f.now.Add(-48*time.Hour), f.now.Add(-48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	notGo := f.folder(t, "go-buildcache", f.now.Add(-48*time.Hour))
	// One file changed recently keeps an otherwise old folder.
	mixed := f.folder(t, "go-build444", f.now.Add(-48*time.Hour))
	if err := os.WriteFile(filepath.Join(mixed, "fresh"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(mixed, "fresh"), f.now.Add(-time.Minute), f.now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}

	step := f.clearing.Clear(context.Background())
	if step.Outcome != runstate.StepRan {
		t.Fatalf("step = %#v, want it ran", step)
	}
	for _, kept := range []string{recent, notGo, mixed} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("%s was removed: %v", kept, err)
		}
	}
	for _, gone := range []string{old, sessionOld} {
		if _, err := os.Lstat(gone); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", gone, err)
		}
	}
	for _, want := range []string{"removed 2 folder(s)", recent + ", because something in it changed 1h0m0s ago, within 24h0m0s"} {
		if !strings.Contains(step.Detail, want) {
			t.Errorf("step detail = %q, want it to say %q", step.Detail, want)
		}
	}
}

// A link inside a folder the step removes is removed as a link: what it names
// is left as it was.
func TestTheStepRemovesALinkInAFolderAsALink(t *testing.T) {
	t.Parallel()
	f := newTemporaryFixture(t)
	// A link's own time cannot be set back, so the step is run as if three
	// days from now, when everything made here is past the age.
	later := time.Now().Add(72 * time.Hour)
	f.clearing.Now = func() time.Time { return later }
	outside := t.TempDir()
	kept := filepath.Join(outside, "kept")
	if err := os.WriteFile(kept, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	ended := f.folder(t, filepath.Join(checks.CheckTemporaryFolder, checks.CheckFolderID(endedRun)), time.Now())
	old := f.folder(t, "go-build555", time.Now())
	for _, folder := range []string{ended, old} {
		if err := os.Symlink(outside, filepath.Join(folder, "out")); err != nil {
			t.Fatal(err)
		}
	}
	// A go-build name that is itself a link is not a folder, and is left.
	linked := filepath.Join(f.temporary, "go-build666")
	if err := os.Symlink(outside, linked); err != nil {
		t.Fatal(err)
	}

	f.clearing.Clear(context.Background())
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("what a link named was removed: %v", err)
	}
	for _, gone := range []string{ended, old} {
		if _, err := os.Lstat(gone); !os.IsNotExist(err) {
			t.Errorf("%s is still there: %v", gone, err)
		}
	}
	if _, err := os.Lstat(linked); err != nil {
		t.Fatalf("a link named like a Go build folder was removed: %v", err)
	}
}

// A main branch check's folder is left while this harness's run of main's
// checks is under way, and while anything in it changed within the age.
func TestTheStepJudgesAMainBranchChecksFolderByTheRunAndItsAge(t *testing.T) {
	t.Parallel()
	f := newTemporaryFixture(t)
	running := &underwayStub{says: "the checks on main are running"}
	f.clearing.MainCheck = running
	folder := f.folder(t, filepath.Join(checks.CheckTemporaryFolder, "main-check-a"), f.now.Add(-48*time.Hour))

	f.clearing.Clear(context.Background())
	if _, err := os.Stat(folder); err != nil {
		t.Fatalf("a main branch check's folder was removed while the run was under way: %v", err)
	}
	running.says = ""
	f.clearing.Clear(context.Background())
	if _, err := os.Lstat(folder); !os.IsNotExist(err) {
		t.Fatalf("an old main branch check's folder is still there with no run under way: %v", err)
	}
}

type underwayStub struct{ says string }

func (u *underwayStub) Underway() string { return u.says }

// With nothing under the harness's temporary folder the step says so.
func TestTheStepSaysWhenNothingIsLeft(t *testing.T) {
	t.Parallel()
	f := newTemporaryFixture(t)
	step := f.clearing.Clear(context.Background())
	if step.Outcome != runstate.StepSkipped || !strings.Contains(step.Detail, "no folder a check left") {
		t.Fatalf("step = %#v", step)
	}
}
