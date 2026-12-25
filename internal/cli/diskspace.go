package cli

import (
	"os"
	"path/filepath"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/diskspace"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/home"
)

// The folders whose disks are read for free space, and the folders the
// maintenance pass measures for what the factory holds of them
// (docs/designs/low-disk-space.md, section 1).

// runTemporaryFolderName is the folder inside the harness's temporary folder
// that each check's own temporary folder is made in (the design's section 5,
// internal/checks, checktemp.go); it is measured whether or not anything has
// made it yet.
const runTemporaryFolderName = checks.CheckTemporaryFolder

// diskPlaces is the state directory, the repository, and the harness's
// temporary folder: each disk holding one of them is read once.
func diskPlaces(stateRoot, repository string) []diskspace.Place {
	places := []diskspace.Place{{Name: "the state directory", Path: stateRoot}}
	if repository != "" {
		places = append(places, diskspace.Place{Name: "the repository", Path: repository})
	}
	return append(places, diskspace.Place{Name: "the temporary folder", Path: os.TempDir()})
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

// diskReader reads free space on the disks holding places.
type diskReader []diskspace.Place

func (r diskReader) Read() diskspace.Reading { return diskspace.Read(r) }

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
