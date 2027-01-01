package cli

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
)

// heldUnder is every file and folder below a root, with what each holds and
// when it was last written.
func heldUnder(t *testing.T, root string) map[string]string {
	t.Helper()
	found := map[string]string{}
	if err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		held := info.Mode().String() + info.ModTime().String()
		if info.Mode().IsRegular() {
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			held += string(content)
		}
		found[path] = held
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return found
}

// Not parallel: it gives the command a home and a state folder of its own, so
// that anything written to either is seen.
func TestDrawingTheWorkflowWritesNothing(t *testing.T) {
	root := t.TempDir()
	home, state, project := filepath.Join(root, "home"), filepath.Join(root, "state"), filepath.Join(root, "project")
	path := filepath.Join(project, config.DirectoryName, config.FileName)
	for _, directory := range []string{home, state, filepath.Dir(path)} {
		if err := os.MkdirAll(directory, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte(portableConfig), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("YOYODYNE_STATE_HOME", state)
	t.Chdir(project)
	before := heldUnder(t, root)
	for _, format := range []string{"text", "svg"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"workflow", "draw", "--format", format}, &stdout, &stderr, "test"); code != 0 || stderr.Len() != 0 {
			t.Fatalf("%s: exit %d, %s", format, code, stderr.String())
		}
		for _, want := range []string{"Drawn from the configuration file as it is now.", "How a change lands", "Developer", "claude-opus-5-20260514"} {
			if !strings.Contains(stdout.String(), want) {
				t.Errorf("%s does not say %q", format, want)
			}
		}
	}
	if after := heldUnder(t, root); !reflect.DeepEqual(after, before) {
		t.Errorf("drawing changed the files: before %d, after %d", len(before), len(after))
	}
}

func TestWorkflowDrawRefusesWhatItDoesNotTake(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{"workflow", "paint"}, {"workflow", "draw", "--format", "png"}, {"workflow", "draw", "run"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr, "test"); code != 2 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "yoyo workflow draw") {
			t.Errorf("%q: exit %d, %q, %q", args, code, stdout.String(), stderr.String())
		}
	}
}
