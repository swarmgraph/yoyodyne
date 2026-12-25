package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/followup/checkrun"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/timemachine"
)

// The folders whose disks are read for free space, and the folders the
// maintenance pass measures for what the factory holds of them
// (docs/designs/low-disk-space.md, section 1).

// runTemporaryFolderName is the folder inside the harness's temporary folder
// that each check's own temporary folder is made in (the design's section 5,
// internal/checks, checktemp.go); it is measured whether or not anything has
// made it yet.
const runTemporaryFolderName = checks.CheckTemporaryFolder

// The keys name each place in one token, which the hold on new work for low
// disk space and its follow-up name the folder whose disk is low by
// (docs/designs/low-disk-space.md, section 4).

// diskPlaces is the state directory, the repository, and the harness's
// temporary folder: each disk holding one of them is read once.
func diskPlaces(stateRoot, repository string) []diskspace.Place {
	places := []diskspace.Place{diskPlace(diskspace.KeyState, stateRoot)}
	if repository != "" {
		places = append(places, diskPlace(diskspace.KeyRepository, repository))
	}
	return append(places, diskPlace(diskspace.KeyTemporary, os.TempDir()))
}

func diskPlace(key, path string) diskspace.Place {
	return diskspace.Place{Name: diskspace.NameOfKey(key), Path: path, Key: key}
}

// diskFolders is what the maintenance pass walks: the run checkouts, the
// scratch folders, and the run temporary folders. The tracker's store and the
// shared build cache are measured by the steps that already read them.
func diskFolders(worktreeRoot, stateRoot string) []diskspace.Place {
	var folders []diskspace.Place
	if worktreeRoot != "" {
		folders = append(folders, diskspace.Place{Name: "run checkouts", Path: worktreeRoot})
	}
	return append(folders,
		diskspace.Place{Name: "scratch folders", Path: execution.ScratchFolder(stateRoot)},
		diskspace.Place{Name: "run temporary folders", Path: filepath.Join(os.TempDir(), runTemporaryFolderName)},
	)
}

// diskHoldReader says the hold on new work for low disk space, read from the
// product's follow-ups where the hold is kept, for status.
type diskHoldReader struct{ followUps checkrun.Lister }

func (r diskHoldReader) DiskHeld() string {
	hold, standing, _ := checkrun.ReadDiskHold(r.followUps)
	if !standing {
		return ""
	}
	return "follow-up " + hold.FollowUp + ", the development manager's, placed " + hold.Since.Local().Format("Jan 2 15:04 MST")
}

// diskReader reads free space on the disks holding places.
type diskReader []diskspace.Place

func (r diskReader) Read() diskspace.Reading { return diskspace.Read(r) }

// localSnapshotTimeout bounds the one tmutil call a status reading makes for a
// disk under the warning level, so a stuck tmutil holds a reading for seconds
// rather than the half minute setup and doctor allow it.
const localSnapshotTimeout = 10 * time.Second

// localSnapshotReader says a disk's local snapshots through tmutil, for the
// low disk space condition (docs/designs/low-disk-space.md, section 1). Where
// the machine has no tmutil it says nothing. tmutil reports no size for local
// snapshots, so none is said.
type localSnapshotReader struct{ tool timemachine.Tool }

func newLocalSnapshotReader() localSnapshotReader {
	return localSnapshotReader{tool: timemachine.Tool{Runner: execution.OSProcessRunner{}, LookPath: exec.LookPath, Timeout: localSnapshotTimeout}}
}

func (r localSnapshotReader) LocalSnapshots(folder string) string {
	if _, present := r.tool.Present(); !present {
		return ""
	}
	mount, err := timemachine.MountPoint(folder)
	if err != nil {
		return fmt.Sprintf("the disk's local snapshots could not be read: where it is mounted could not be found: %v", err)
	}
	snapshots, err := r.tool.LocalSnapshots(context.Background(), mount)
	if err != nil {
		return fmt.Sprintf("the local snapshots of the disk at %s could not be read: %v", mount, err)
	}
	return fmt.Sprintf("the disk at %s has %s", mount, snapshots.Describe())
}

// worktreeRootIn is where the product's run checkouts are cut, read the way
// resolveRoots reads it under a state directory already resolved, and empty
// where the configured root cannot be resolved.
func worktreeRootIn(resolved config.Resolved, stateRoot string) string {
	cfg := resolved.Config
	if cfg.Execution.WorktreeRoot == "auto" {
		return home.WorktreeDirectory(stateRoot, string(cfg.Product.ID), string(cfg.Product.RepositoryID))
	}
	root, err := resolvePath(config.ProjectDirectory(resolved.Path), cfg.Execution.WorktreeRoot)
	if err != nil {
		return ""
	}
	return root
}
