package maintain

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// removeOldBuildCache removes the Go build cache the harness kept under the
// repository's .git directory before it moved to cache/go-build/ under the
// state directory, and says what it removed and how large it was, or why it
// left it (execution.RemoveOldGoBuildCache). It is the clearing decision 5 of
// docs/decisions/shared-build-cache-outside-git.md asks for, taken in the same
// step as the old scratch folders: the first pass that finds nothing pointing
// at the folder removes it, and every pass after that finds nothing and says
// nothing. It says nothing where there is no such folder.
func (p *Pass) removeOldBuildCache(ctx context.Context) (string, error) {
	cache, err := execution.RemoveOldGoBuildCache(ctx, p.Repository, p.oldBuildCacheInUse)
	switch {
	case cache.Removed && cache.Link:
		return fmt.Sprintf("removed the link %s, where the shared build cache used to be under the repository's .git directory; what it pointed at was left alone", cache.Path), err
	case cache.Removed:
		return fmt.Sprintf("removed the old shared build cache %s under the repository's .git directory, %s", cache.Path, sayGiB(cache.Size)), err
	case cache.Why != "":
		return fmt.Sprintf("left the old shared build cache %s, because %s; a later pass removes it once nothing points at it", cache.Path, cache.Why), err
	}
	return "", err
}

// oldBuildCacheInUse answers, for the folder the shared build cache used to be
// in, whether anything may still point at it, and why. Three things can:
//
//   - a run still going that a build from before the move may have started or
//     picked up, and so handed the old path for its own commands and its checks.
//     A run whose record says this same build reserved it, and every process
//     that has worked it since, was given the new folder; any other build, or
//     none recorded, cannot be shown to have been;
//   - GOCACHE in the environment the supervisor was started with;
//   - GOCACHE in the Go command's own settings file (`go env -w`).
//
// Where the run records cannot be read, or none are wired, the folder counts as
// in use, because nothing shows no run holds it.
func (p *Pass) oldBuildCacheInUse(folder string) (bool, string) {
	environment := p.Environ
	if environment == nil {
		environment = os.Environ()
	}
	if value, found := lastSetting(environment, "GOCACHE"); found && pointsInto(value, folder) {
		return true, fmt.Sprintf("the supervisor's environment sets GOCACHE to %s", value)
	}
	if file := goSettingsFile(environment); file != "" {
		if content, err := os.ReadFile(file); err == nil {
			if value, found := lastSetting(settingLines(content), "GOCACHE"); found && pointsInto(value, folder) {
				return true, fmt.Sprintf("the Go settings file %s sets GOCACHE to %s", file, value)
			}
		}
	}
	if p.Runs == nil {
		return true, "no run store is wired, so no run can be shown not to have been handed it"
	}
	going, err := p.Runs.Incomplete()
	if err != nil {
		return true, fmt.Sprintf("the runs still going could not be read, so none can be shown not to have been handed it: %v", err)
	}
	for _, run := range going {
		if build := oldBuildOf(run, p.Build); build != "" {
			return true, fmt.Sprintf("run %s is still going and %s", run.RunID, build)
		}
	}
	return false, ""
}

// oldBuildOf says why a run still going may hold the old build cache path, and
// is empty where every process recorded for it ran this build.
func oldBuildOf(run runstate.State, build string) string {
	switch {
	case build == "":
		return "this build records no revision of its own to compare its build with"
	case run.Build == "":
		return "its record does not say which build started it"
	case run.Build != build:
		return fmt.Sprintf("was started by build %s, not this one", run.Build)
	case run.Worker != nil && run.Worker.Build != "" && run.Worker.Build != build:
		return fmt.Sprintf("was last worked by build %s, not this one", run.Worker.Build)
	}
	return ""
}

// lastSetting is the value the last NAME=value entry gives name, as an
// environment reads it.
func lastSetting(entries []string, name string) (string, bool) {
	value, found := "", false
	for _, entry := range entries {
		if rest, ok := strings.CutPrefix(entry, name+"="); ok {
			value, found = strings.TrimSpace(rest), true
		}
	}
	return value, found && value != ""
}

// settingLines is a Go settings file as NAME=value entries.
func settingLines(content []byte) []string {
	var lines []string
	scanner := bufio.NewScanner(bytes.NewReader(content))
	for scanner.Scan() {
		lines = append(lines, strings.TrimSpace(scanner.Text()))
	}
	return lines
}

// goSettingsFile is where the Go command keeps what `go env -w` sets, as the
// Go command finds it: GOENV, unless that is off, or go/env under the user's
// configuration directory.
func goSettingsFile(environment []string) string {
	if value, found := lastSetting(environment, "GOENV"); found {
		if value == "off" {
			return ""
		}
		return value
	}
	directory, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(directory, "go", "env")
}

// pointsInto says whether a GOCACHE value names folder or somewhere inside it,
// with links resolved on both sides where they resolve.
func pointsInto(value, folder string) bool {
	resolve := func(path string) string {
		path = filepath.Clean(path)
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			return resolved
		}
		return path
	}
	if !filepath.IsAbs(value) {
		return false
	}
	relative, err := filepath.Rel(resolve(folder), resolve(value))
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}
