package trackertest

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func bd(t *testing.T, project string, args ...string) string {
	t.Helper()
	command := exec.Command("bd", args...)
	command.Dir = project
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("bd %v: %v: %s", args, err, output)
	}
	return string(output)
}

// Each copy is a tracker the real bd works on, a write to one is not seen in
// another, and nothing in one leads back to the folder the first was made in.
func TestEachCopyIsATrackerOfItsOwn(t *testing.T) {
	t.Parallel()

	changed, other := New(t), New(t)
	program.mu.Lock()
	using := program.held[t.Name()]
	program.mu.Unlock()
	if using != 2 {
		t.Errorf("a test holding two trackers is counted as using its place %d times, want 2", using)
	}

	bd(t, changed, "create", "written to one copy", "--description", "d")
	if listed := bd(t, changed, "list"); !strings.Contains(listed, "written to one copy") {
		t.Errorf("the copy written to lists\n%s", listed)
	}
	if listed := bd(t, other, "list"); strings.Contains(listed, "written to one copy") {
		t.Errorf("the other copy lists what was written to the first:\n%s", listed)
	}

	made, err := original()
	if err != nil {
		t.Fatal(err)
	}
	// The one folder name nothing else has, however the path to it is spelled.
	origin := []byte(filepath.Base(filepath.Dir(made.from)))
	for _, project := range []string{changed, other} {
		err := filepath.WalkDir(project, func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() {
				return err
			}
			content, err := os.ReadFile(path)
			if bytes.Contains(content, origin) {
				t.Errorf("%s names the folder the first tracker was made in", path)
			}
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		command := exec.Command("git", "config", "core.hooksPath")
		command.Dir = project
		hooks, err := command.Output()
		resolved, resolveErr := filepath.EvalSymlinks(project)
		if resolveErr != nil {
			t.Fatal(resolveErr)
		}
		if want := filepath.Join(resolved, ".beads", "hooks"); err != nil || strings.TrimSpace(string(hooks)) != want {
			t.Errorf("core.hooksPath = %q, %v, want %s", hooks, err, want)
		}
	}
}

func TestInitMakesATrackerWithTheArgumentsGiven(t *testing.T) {
	t.Parallel()

	project := filepath.Join(t.TempDir(), "elsewhere")
	Init(t, project, "--prefix", "calc", "--non-interactive", "--skip-hooks", "--skip-agents")
	if created := bd(t, project, "create", "first", "--description", "d", "--json"); !strings.Contains(created, `"calc-`) {
		t.Errorf("bd create answered %s, want an item with the prefix asked for", created)
	}
}

// A snapshot is written back whole: contents, permissions, and empty folders.
func TestACopyKeepsPermissionsAndEmptyFolders(t *testing.T) {
	t.Parallel()

	from, to := filepath.Join(t.TempDir(), "from"), filepath.Join(t.TempDir(), "to")
	if err := os.MkdirAll(filepath.Join(from, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(from, "hook"), []byte("#!/bin/sh\n"), 0o500); err != nil {
		t.Fatal(err)
	}
	made, err := read(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := made.writeTo(to); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(to, "empty")); err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
		t.Errorf("the empty folder came back as %v, %v", info, err)
	}
	info, err := os.Stat(filepath.Join(to, "hook"))
	if err != nil || info.Mode().Perm() != 0o500 {
		t.Errorf("the file came back as %v, %v", info, err)
	}
	if content, _ := os.ReadFile(filepath.Join(to, "hook")); string(content) != "#!/bin/sh\n" {
		t.Errorf("the file came back holding %q", content)
	}
}

// part stands in for one test or subtest, so that a test here can say when it ends.
type part struct {
	testing.TB
	name string
	ends []func()
}

func (p *part) Name() string       { return p.name }
func (p *part) Cleanup(end func()) { p.ends = append(p.ends, end) }
func (p *part) end() {
	for _, end := range p.ends {
		end()
	}
}

// Were a place to belong to a tracker, these two would each hold one, wait for
// the other's, and never finish.
func TestTwoTestsThatEachAskForTwoTrackersBothFinish(t *testing.T) {
	t.Parallel()

	held := newPlaces(2)
	var bothHoldOne, done sync.WaitGroup
	bothHoldOne.Add(2)
	for _, name := range []string{"TestOne", "TestOther"} {
		done.Go(func() {
			whole, subtest := &part{name: name}, &part{name: name + "/a_part_of_it"}
			held.take(whole)
			bothHoldOne.Done()
			bothHoldOne.Wait()
			held.take(whole)
			held.take(subtest)
			subtest.end()
			whole.end()
		})
	}
	done.Wait()
	if len(held.held) != 0 {
		t.Errorf("places still held once both ended: %v", held.held)
	}
}

func TestOnlySoManyTestsHoldATrackerAtOnce(t *testing.T) {
	t.Parallel()

	held := newPlaces(2)
	var now, most atomic.Int32
	var done sync.WaitGroup
	for _, name := range strings.Fields("A B C D E F G H I J K L") {
		done.Go(func() {
			test := &part{name: name}
			held.take(test)
			count := now.Add(1)
			for seen := most.Load(); count > seen && !most.CompareAndSwap(seen, count); seen = most.Load() {
			}
			time.Sleep(time.Millisecond)
			now.Add(-1)
			test.end()
		})
	}
	done.Wait()
	if most.Load() > 2 {
		t.Errorf("%d tests held a tracker at once, want at most 2", most.Load())
	}
}
