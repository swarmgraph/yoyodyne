package doctor

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/timemachine"
)

// TimeMachineFolders are the folders the factory churns that are kept out of
// Time Machine, for the configuration resolved and the state root this shell
// resolves. `yoyo setup` marks the same list, so the two never disagree about
// which folders are meant.
func TimeMachineFolders(resolved config.Resolved, stateRoot, temporary string) []timemachine.Folder {
	return timemachine.Folders(stateRoot, timemachine.WorktreeRoot(resolved, stateRoot), temporary)
}

// checkTimeMachine says which of the factory's churning folders Time Machine
// still keeps, and how many local snapshots the disk holding the state
// directory has (docs/designs/low-disk-space.md, section 6). Where the machine
// has no tmutil it says nothing at all. A folder that is not there yet churns
// nothing and is not asked about; setup marks it once a run has made it.
//
// It is a warning at worst: a folder Time Machine still keeps costs disk space
// through the snapshots that hold its deleted files, and stops no work.
func (d *diagnosis) checkTimeMachine(ctx context.Context, resolved config.Resolved) []Finding {
	tool := timemachine.Tool{Runner: d.env.Runner, LookPath: d.lookPath, Timeout: d.env.Timeout}
	if _, present := tool.Present(); !present {
		return nil
	}
	stateRoot := ""
	if root, err := runstate.ResolveRoot(d.getenv, d.homeDir, d.env.GOOS); err == nil {
		stateRoot = root.Path
	}

	var excluded, included, absent, unreadable []string
	var includedPaths, unreadablePaths []string
	for _, folder := range TimeMachineFolders(resolved, stateRoot, d.temporaryDirectory()) {
		named := fmt.Sprintf("%s (%s)", folder.What, folder.Path)
		if info, err := os.Stat(folder.Path); err != nil || !info.IsDir() {
			absent = append(absent, named)
			continue
		}
		kept, err := tool.Excluded(ctx, folder.Path)
		switch {
		case err != nil:
			unreadable = append(unreadable, fmt.Sprintf("%s: %v", named, err))
			unreadablePaths = append(unreadablePaths, shellQuote(folder.Path))
		case kept:
			excluded = append(excluded, named)
		default:
			included = append(included, named)
			includedPaths = append(includedPaths, shellQuote(folder.Path))
		}
	}

	var detail []string
	if len(excluded) > 0 {
		detail = append(detail, "excluded: "+strings.Join(excluded, ", "))
	}
	if len(absent) > 0 {
		detail = append(detail, "not there yet, so nothing in them is kept: "+strings.Join(absent, ", "))
	}
	if stateRoot != "" {
		detail = append(detail, d.describeLocalSnapshots(ctx, tool, stateRoot))
	}

	finding := Finding{Check: "time-machine", Status: StatusOK}
	switch {
	case len(included) > 0:
		finding.Status = StatusWarning
		finding.Summary = "not excluded from Time Machine: " + strings.Join(included, ", ") +
			"; its local snapshots keep every file the factory deletes there for about a day"
		finding.Remedy = "tmutil addexclusion " + strings.Join(includedPaths, " ")
	case len(unreadable) > 0:
		finding.Status = StatusWarning
		finding.Summary = "whether Time Machine keeps these folders out could not be read: " + strings.Join(unreadable, "; ")
		finding.Remedy = "tmutil isexcluded " + strings.Join(unreadablePaths, " ")
	case len(excluded) == 0:
		finding.Summary = "none of the folders the factory fills and empties is there yet, so Time Machine keeps none of them; yoyo setup excludes them once a run has made them"
	default:
		finding.Summary = "every folder the factory fills and empties is excluded from Time Machine"
	}
	if len(included) > 0 && len(unreadable) > 0 {
		detail = append(detail, "could not be read: "+strings.Join(unreadable, "; "))
	}
	finding.Detail = strings.Join(detail, "; ")
	return []Finding{finding}
}

// describeLocalSnapshots says how many local snapshots the disk holding the
// state directory has, and from when the oldest is.
func (d *diagnosis) describeLocalSnapshots(ctx context.Context, tool timemachine.Tool, stateRoot string) string {
	mount, err := timemachine.MountPoint(stateRoot)
	if err != nil {
		return fmt.Sprintf("the disk holding the state directory could not be found to read its local snapshots: %v", err)
	}
	snapshots, err := tool.LocalSnapshots(ctx, mount)
	if err != nil {
		return fmt.Sprintf("the local snapshots of the disk at %s could not be read: %v", mount, err)
	}
	return fmt.Sprintf("the disk at %s, which holds the state directory, has %s", mount, snapshots.Describe())
}

func (d *diagnosis) temporaryDirectory() string {
	if d.env.TemporaryDirectory == nil {
		return os.TempDir()
	}
	return d.env.TemporaryDirectory()
}
