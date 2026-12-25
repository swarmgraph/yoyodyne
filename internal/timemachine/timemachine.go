// Package timemachine keeps the folders the factory fills and empties every
// hour out of macOS's Time Machine, and reads how many local snapshots a disk
// holds (docs/designs/low-disk-space.md, sections 1 and 6).
//
// A local snapshot keeps every file deleted after it was taken for about a day.
// The factory writes and deletes many gigabytes an hour in its run checkouts,
// scratch folders, build cache, and the temporary folders of its checks, so
// unless those folders are excluded each hour's churn stays on the disk. Marking
// them is `tmutil addexclusion` without `-p`, the form that needs no
// administrator password; the mark is kept on the folder itself, so a folder
// that is removed and made again has to be marked again, which `yoyo setup` does
// on its next run and `yoyo doctor` says until then.
//
// Everything here is asked of `tmutil` and nothing else. Where the machine has
// no `tmutil` there is no Time Machine to keep anything out of, and every
// caller says nothing at all about it.
package timemachine

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
)

// Program is the macOS tool every question here is asked of.
const Program = "tmutil"

// DefaultTimeout bounds one `tmutil` call. Each one answers at once on a
// healthy machine, so a call that does not is itself what is wrong.
const DefaultTimeout = 30 * time.Second

// Folder is one folder the factory churns, named by what it holds.
type Folder struct {
	What string
	Path string
}

// Folders are the folders kept out of Time Machine, in the order they are
// reported: the run checkouts folder, the scratch folder, the shared build
// cache folder, and the harness's own folder in the temporary folder, where
// each check is given a temporary folder of its own (section 5 of the low disk
// space design). A blank root leaves out the folders under it.
func Folders(stateRoot, worktreeRoot, temporary string) []Folder {
	var folders []Folder
	if strings.TrimSpace(worktreeRoot) != "" {
		folders = append(folders, Folder{What: "the run checkouts folder", Path: filepath.Clean(worktreeRoot)})
	}
	if strings.TrimSpace(stateRoot) != "" {
		root := filepath.Clean(stateRoot)
		folders = append(folders,
			Folder{What: "the scratch folder", Path: filepath.Join(root, execution.ScratchDirectoryName)},
			Folder{What: "the shared build cache folder", Path: filepath.Join(root, execution.BuildCacheDirectoryName)},
		)
	}
	if strings.TrimSpace(temporary) != "" {
		folders = append(folders, Folder{What: "the harness's temporary folder", Path: filepath.Join(filepath.Clean(temporary), execution.TemporaryDirectoryName)})
	}
	return folders
}

// WorktreeRoot is where a configuration has its run checkouts cut, resolved
// the way the commands that cut them resolve it (resolveRoots in
// internal/cli/run.go): `auto` is the product's folder under the state root,
// and anything else is a path, relative to the project directory where it is
// not absolute. It reads and creates nothing.
func WorktreeRoot(resolved config.Resolved, stateRoot string) string {
	cfg := resolved.Config
	configured := strings.TrimSpace(cfg.Execution.WorktreeRoot)
	if configured == "" {
		return ""
	}
	if configured == "auto" {
		if strings.TrimSpace(stateRoot) == "" {
			return ""
		}
		return home.WorktreeDirectory(stateRoot, string(cfg.Product.ID), string(cfg.Product.RepositoryID))
	}
	if !filepath.IsAbs(configured) {
		configured = filepath.Join(config.ProjectDirectory(resolved.Path), configured)
	}
	return filepath.Clean(configured)
}

// Tool asks `tmutil`. Every way it reaches the machine is a field, so a test
// stands a script in for the program and for its absence.
type Tool struct {
	Runner   execution.ProcessRunner
	LookPath func(string) (string, error)
	Timeout  time.Duration
}

// Present reports whether this machine has `tmutil`, and where it is.
func (t Tool) Present() (string, bool) {
	if t.LookPath == nil || t.Runner == nil {
		return "", false
	}
	path, err := t.LookPath(Program)
	if err != nil || strings.TrimSpace(path) == "" {
		return "", false
	}
	return path, true
}

// Exclude marks folder as kept out of Time Machine. A refusal comes back as
// the error, carrying what `tmutil` said.
func (t Tool) Exclude(ctx context.Context, folder string) error {
	_, err := t.run(ctx, "addexclusion", folder)
	return err
}

// Excluded reports whether Time Machine keeps folder out. `tmutil isexcluded`
// prints `[Excluded]` or `[Included]` before the path; anything else is an
// answer nothing here can read, and comes back as the error.
func (t Tool) Excluded(ctx context.Context, folder string) (bool, error) {
	output, err := t.run(ctx, "isexcluded", folder)
	if err != nil {
		return false, err
	}
	switch first := strings.TrimSpace(output); {
	case strings.HasPrefix(first, "[Excluded]"):
		return true, nil
	case strings.HasPrefix(first, "[Included]"):
		return false, nil
	default:
		return false, fmt.Errorf("tmutil isexcluded gave an answer that says neither excluded nor included: %q", firstLine(first))
	}
}

// Snapshots is what a disk's local snapshots come to. `tmutil
// listlocalsnapshotdates` reports no size for them, and no other figure is
// guessed at, so nothing here says how much space they hold.
type Snapshots struct {
	// Mount is the disk asked about, by where it is mounted.
	Mount string
	Count int
	// Oldest is when the oldest was taken, in the machine's local time; it is
	// zero where there are none.
	Oldest time.Time
}

// snapshotDate is how `tmutil` writes a local snapshot's date:
// 2026-12-25-080011, in the machine's local time.
var snapshotDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-\d{6}$`)

// LocalSnapshots reads the local snapshots of the disk mounted at mount.
func (t Tool) LocalSnapshots(ctx context.Context, mount string) (Snapshots, error) {
	output, err := t.run(ctx, "listlocalsnapshotdates", mount)
	if err != nil {
		return Snapshots{}, err
	}
	snapshots := Snapshots{Mount: mount}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if !snapshotDate.MatchString(line) {
			continue
		}
		taken, err := time.ParseInLocation("2006-01-02-150405", line, time.Local)
		if err != nil {
			continue
		}
		snapshots.Count++
		if snapshots.Oldest.IsZero() || taken.Before(snapshots.Oldest) {
			snapshots.Oldest = taken
		}
	}
	return snapshots, nil
}

// Describe says the snapshots in words, with the oldest's time in the
// machine's local time and its zone named.
func (s Snapshots) Describe() string {
	switch s.Count {
	case 0:
		return "no local snapshots"
	case 1:
		return "1 local snapshot, from " + s.Oldest.Format("15:04 MST on January 2, 2006")
	default:
		return fmt.Sprintf("%d local snapshots, the oldest from %s", s.Count, s.Oldest.Format("15:04 MST on January 2, 2006"))
	}
}

func (t Tool) run(ctx context.Context, args ...string) (string, error) {
	path, present := t.Present()
	if !present {
		return "", errors.New("this machine has no tmutil")
	}
	timeout := t.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	result, err := t.Runner.Run(ctx, execution.Command{Name: path, Args: args, Timeout: timeout}, nil)
	if err != nil {
		return "", fmt.Errorf("tmutil %s could not run: %w", args[0], err)
	}
	if result.Status != execution.ProcessSucceeded {
		said := firstLine(strings.TrimSpace(result.Stderr))
		if said == "" {
			said = firstLine(strings.TrimSpace(result.Stdout))
		}
		if said == "" {
			said = fmt.Sprintf("it ended %s with exit code %d", result.Status, result.ExitCode)
		}
		return "", fmt.Errorf("tmutil %s refused: %s", args[0], said)
	}
	return result.Stdout, nil
}

func firstLine(text string) string {
	if line, _, found := strings.Cut(text, "\n"); found {
		return strings.TrimSpace(line)
	}
	return text
}
