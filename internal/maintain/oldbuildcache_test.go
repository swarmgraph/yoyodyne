package maintain

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The build cache the harness kept under the repository's .git directory is
// left while anything still points at it -- a run still going that another
// build started, GOCACHE in the supervisor's environment, GOCACHE in the Go
// settings file -- and the step says which. Once nothing does, one pass removes
// it, says how large it was, removes a link in it as a link, and every pass
// after that finds nothing.
func TestAPassRemovesTheOldBuildCacheOnlyOnceNothingPointsAtIt(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	runs, err := runstate.NewStore(t.TempDir(), "calc")
	if err != nil {
		t.Fatal(err)
	}
	f.pass.Runs = runs
	const thisBuild, olderBuild = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "cccccccccccccccccccccccccccccccccccccccc"
	f.pass.Build = thisBuild
	f.pass.Environ = []string{"GOENV=off"}

	repository := t.TempDir()
	f.pass.Repository = repository
	cache := filepath.Join(repository, ".git", "yoyodyne", "go-build")
	if err := os.MkdirAll(filepath.Join(cache, "0a"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "0a", "0a1b-d"), make([]byte, 1000), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cache, "README"), make([]byte, 24), 0o600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(target, []byte("not the harness's\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(cache, "0a", "outside")); err != nil {
		t.Skipf("this filesystem does not support symlinks: %v", err)
	}

	started := f.now.Add(-time.Hour)
	id, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	going := runstate.State{
		SchemaVersion: runstate.StateSchemaVersion, RunID: id, ProductID: "calc", RepositoryID: "calc",
		WorkItemID: "calc-1", Backend: "claude-code", Status: runstate.StatusRunning, StartedAt: started, UpdatedAt: started,
		Build: olderBuild,
	}
	if err := runs.Create(going); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	stillThere := func(when string) {
		t.Helper()
		if _, err := os.Stat(filepath.Join(cache, "0a", "0a1b-d")); err != nil {
			t.Fatalf("the old build cache was removed %s: %v", when, err)
		}
	}
	next := func() runstate.SweepStep {
		t.Helper()
		step := stepNamed(t, f.pass1(t), StepOldScratch)
		f.now = f.now.Add(f.pass.Every)
		return step
	}

	// A run an older build started is still going.
	step := next()
	if step.Outcome != runstate.StepRan || !strings.Contains(step.Detail, "left the old shared build cache") || !strings.Contains(step.Detail, "run "+id+" is still going and was started by build "+olderBuild) {
		t.Fatalf("scratch step with an older build's run going = %+v, want the cache left saying why", step)
	}
	stillThere("while a run an older build started was going")

	// That run is picked up by this build; the supervisor's environment points
	// GOCACHE inside the old cache.
	going.Build = thisBuild
	if err := runs.Save(going); err != nil {
		t.Fatalf("Save() error = %v", err)
	}
	f.pass.Environ = []string{"GOENV=off", "GOCACHE=" + filepath.Join(cache, "0a")}
	step = next()
	if !strings.Contains(step.Detail, "the supervisor's environment sets GOCACHE to") {
		t.Fatalf("scratch step with GOCACHE in the environment = %+v, want the cache left saying why", step)
	}
	stillThere("while the environment's GOCACHE pointed at it")

	// The Go settings file names it.
	settings := filepath.Join(t.TempDir(), "env")
	if err := os.WriteFile(settings, []byte("GOPROXY=off\nGOCACHE="+cache+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.pass.Environ = []string{"GOENV=" + settings, "GOCACHE=" + filepath.Join(t.TempDir(), "elsewhere")}
	step = next()
	if !strings.Contains(step.Detail, "the Go settings file "+settings+" sets GOCACHE to") {
		t.Fatalf("scratch step with GOCACHE in the Go settings file = %+v, want the cache left saying why", step)
	}
	stillThere("while the Go settings file pointed at it")

	// Nothing points at it: the run still going is this build's own. Its size
	// is its files' and the link's own.
	link, err := os.Lstat(filepath.Join(cache, "0a", "outside"))
	if err != nil {
		t.Fatal(err)
	}
	size := fmt.Sprintf("%d bytes", 1000+24+link.Size())
	f.pass.Environ = []string{"GOENV=off"}
	step = next()
	if step.Outcome != runstate.StepRan || !strings.Contains(step.Detail, "removed the old shared build cache") || !strings.Contains(step.Detail, "go-build") {
		t.Fatalf("scratch step with nothing pointing at the cache = %+v, want it removed", step)
	}
	if !strings.Contains(step.Detail, size) {
		t.Errorf("the step does not say how large the removed cache was: %s", step.Detail)
	}
	if _, err := os.Lstat(filepath.Join(repository, ".git", "yoyodyne")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the emptied yoyodyne folder under .git is still there (err = %v)", err)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("removing the old build cache removed what a link in it pointed at: %v", err)
	}

	step = next()
	if step.Outcome != runstate.StepSkipped || !strings.Contains(step.Detail, "no old build cache") {
		t.Fatalf("scratch step once the cache is gone = %+v, want it skipped saying so", step)
	}
}

// A build that records no revision of its own cannot show any run still going
// was handed the new cache, so the old one is left while any run is going.
func TestTheOldBuildCacheIsLeftWhileAnyRunIsGoingOnABuildWithNoRevision(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	runs, err := runstate.NewStore(t.TempDir(), "calc")
	if err != nil {
		t.Fatal(err)
	}
	f.pass.Runs = runs
	f.pass.Build = ""
	f.pass.Environ = []string{"GOENV=off"}
	repository := t.TempDir()
	f.pass.Repository = repository
	cache := filepath.Join(repository, ".git", "yoyodyne", "go-build")
	if err := os.MkdirAll(cache, 0o700); err != nil {
		t.Fatal(err)
	}
	started := f.now.Add(-time.Hour)
	id, err := runstate.NewRunID()
	if err != nil {
		t.Fatal(err)
	}
	if err := runs.Create(runstate.State{
		SchemaVersion: runstate.StateSchemaVersion, RunID: id, ProductID: "calc", RepositoryID: "calc",
		WorkItemID: "calc-1", Backend: "claude-code", Status: runstate.StatusRunning, StartedAt: started, UpdatedAt: started,
	}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	step := stepNamed(t, f.pass1(t), StepOldScratch)
	if !strings.Contains(step.Detail, "left the old shared build cache") || !strings.Contains(step.Detail, "this build records no revision") {
		t.Fatalf("scratch step = %+v, want the cache left saying why", step)
	}
	if _, err := os.Stat(cache); err != nil {
		t.Fatalf("the old build cache was removed while a run was going: %v", err)
	}
}
