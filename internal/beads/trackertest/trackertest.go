// Package trackertest is where every scratch tracker a Go test uses comes from.
//
// Making a tracker with `bd init` writes far more to the disk than using one,
// and the disk is shared with the project's real tracker, so a suite that made
// one for every test slowed every reading of the real one. Here the installed
// bd makes one tracker for the whole test program, each test is given a copy of
// it to run the real bd on, and only a few tests hold one at a time.
//
// Only tests import it. It does not import the tracker client, so the client's
// own tests can use it.
package trackertest

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// folder is the name of the folder a tracker is made in, which bd takes the
// prefix of its item identifiers from.
const folder = "tracker"

// New gives a test a scratch tracker of its own and answers the folder bd runs
// in, which goes with the test's temporary folder. The tracker is a copy of one
// the installed bd made, so every copy in a test program carries the same
// project identity; a test that needs another uses Init.
//
// It waits until few enough other tests hold a tracker (atOnce). So a test asks
// for its tracker after t.Parallel, because a test Go has paused would keep its
// place while it waits, and before it starts any time limit of its own. A test
// that holds one starts no parallel subtests: they would wait for a turn that
// tests waiting for a place are using.
//
// It skips where bd is not installed. bd is a required dependency of the harness
// rather than an optional integration, so that is a statement about the machine
// running the tests and not about these checks being optional. A skip reads as
// `ok` in a suite run without -v, so where YOYODYNE_REQUIRE_BD is set a missing
// bd fails instead, which is how a machine that is meant to have run them says so.
func New(t testing.TB) string {
	t.Helper()

	hold(t)
	made, err := original()
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(t.TempDir(), folder)
	if err := made.writeTo(project); err != nil {
		t.Fatalf("copy the scratch tracker: %v", err)
	}
	return project
}

// Init makes a tracker in a folder with a `bd init` of the test's own, given
// these arguments, for a test the copied tracker will not do for. It waits for
// a place, and skips, as New does.
func Init(t testing.TB, directory string, args ...string) {
	t.Helper()

	hold(t)
	if err := initialize(directory, args...); err != nil {
		t.Fatal(err)
	}
}

// hold skips a test that has no bd to run, and otherwise takes it a place.
func hold(t testing.TB) {
	t.Helper()

	if _, err := exec.LookPath("bd"); err != nil {
		if os.Getenv("YOYODYNE_REQUIRE_BD") != "" {
			t.Fatalf("bd is not installed and YOYODYNE_REQUIRE_BD is set, so this check fails rather than skipping: %v", err)
		}
		t.Skipf("SKIPPED, not passed: bd is not installed: %v", err)
	}
	program.take(t)
}

func initialize(directory string, args ...string) error {
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	for _, command := range [][]string{
		{"git", "init", "-q", "-b", "main"},
		// bd init commits what it writes, which needs an identity the machine
		// may not have configured.
		{"git", "config", "user.email", "yoyodyne@example.invalid"},
		{"git", "config", "user.name", "Yoyodyne Test"},
		append([]string{"bd", "init"}, args...),
	} {
		run := exec.Command(command[0], command[1:]...)
		run.Dir = directory
		if output, err := run.CombinedOutput(); err != nil {
			return fmt.Errorf("%s: %w: %s", strings.Join(command, " "), err, output)
		}
	}
	return nil
}

// original is the one tracker the installed bd makes for this test program. It
// is held in memory, a few megabytes, so nothing is left on the disk to clear.
var original = sync.OnceValues(func() (*snapshot, error) {
	root, err := os.MkdirTemp("", "yoyodyne-trackertest-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(root)
	// bd writes the path of the folder it is in with every link followed.
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return nil, err
	}
	project := filepath.Join(root, folder)
	if err := initialize(project); err != nil {
		return nil, fmt.Errorf("make the scratch tracker: %w", err)
	}
	return read(project)
})

// snapshot is a folder's whole content: every folder, empty ones included, and
// every file, in the order they are written back.
type snapshot struct {
	from    string
	entries []entry
}

type entry struct {
	path    string
	mode    fs.FileMode
	content []byte
}

func read(root string) (*snapshot, error) {
	made := &snapshot{from: root}
	err := filepath.WalkDir(root, func(path string, found fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := found.Info()
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		read := entry{path: relative, mode: info.Mode()}
		switch {
		case info.IsDir():
		case info.Mode().IsRegular():
			if read.content, err = os.ReadFile(path); err != nil {
				return err
			}
		default:
			return fmt.Errorf("the scratch tracker holds %s, which is neither a file nor a folder", relative)
		}
		made.entries = append(made.entries, read)
		return nil
	})
	return made, err
}

// gitConfig is the one file of a tracker that names the folder it is in: bd
// sets Git's core.hooksPath to a whole path.
var gitConfig = filepath.Join(".git", "config")

func (s *snapshot) writeTo(root string) error {
	resolved := root
	for _, entry := range s.entries {
		path := filepath.Join(root, entry.path)
		if entry.mode.IsDir() {
			if err := os.MkdirAll(path, entry.mode.Perm()); err != nil {
				return err
			}
			if entry.path == "." {
				var err error
				if resolved, err = filepath.EvalSymlinks(root); err != nil {
					return err
				}
			}
			continue
		}
		content := entry.content
		if entry.path == gitConfig {
			content = bytes.ReplaceAll(content, []byte(s.from), []byte(resolved))
		}
		if err := os.WriteFile(path, content, entry.mode.Perm()); err != nil {
			return err
		}
	}
	return nil
}
