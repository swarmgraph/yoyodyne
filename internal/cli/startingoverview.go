package cli

// The starting overview setup writes, so a new project's document tree has a
// top from its first document on (docs/designs/document-tree-for-every-project.md,
// decision 3). It is written where the folder indexes are written, into the
// repository that holds the project's intent, and never over a file that is
// already there: an overview somebody wrote is theirs, `--force` included.

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/artifacthome"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// overviewMissing reports whether the overview's file is absent from root.
// Anything that is not a plain absence, a file that could not be looked at
// included, is an error rather than a reason to write over it.
func overviewMissing(root repowrite.Root, product config.Product) (bool, error) {
	resolved, err := root.Resolve(product.OverviewPath())
	if err != nil {
		return false, err
	}
	if _, err := os.Lstat(resolved); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("inspect %s: %w", product.OverviewPath(), err)
	}
	return true, nil
}

// writeStartingOverview writes setup's starting overview into root where no
// file is at the overview's path, and reports whether it wrote one.
func writeStartingOverview(root repowrite.Root, product config.Product, now time.Time) (bool, error) {
	missing, err := overviewMissing(root, product)
	if err != nil || !missing {
		return false, err
	}
	content, err := artifact.StartingOverview(string(product.ID), productIndexLink(product), now)
	if err != nil {
		return false, err
	}
	if _, err := root.WriteFile(product.OverviewPath(), content); err != nil {
		return false, fmt.Errorf("write %s: %w", product.OverviewPath(), err)
	}
	return true, nil
}

// productIndexLink is the link from the overview's folder to the index setup
// writes at the door of the product home, the specifications folder.
func productIndexLink(product config.Product) string {
	specifications := strings.Trim(filepath.ToSlash(strings.TrimSpace(product.Specifications)), "/")
	if specifications == "" {
		specifications = config.DefaultSpecifications
	}
	index := path.Join(specifications, artifacthome.FileName)
	relative, err := filepath.Rel(filepath.FromSlash(path.Dir(product.OverviewPath())), filepath.FromSlash(index))
	if err != nil {
		return index
	}
	return filepath.ToSlash(relative)
}
