package artifact

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// A covers entry is a folder, a file, or a pattern: a folder followed by a file
// name holding "*", matched as path.Match matches against the names of the
// files directly in that folder and not in folders below it, such as
// internal/orchestrator/mergequeue*.go (docs/designs/documents-pass.md,
// decision 14). Where entries in two part descriptions both match a file, the
// more specific one covers it: a file beats a pattern, a pattern beats a
// folder, and a deeper folder beats a shallower one. CoverSpecificity is that
// ranking, and every place that asks which part covers a file reads it.

// Ranks above every folder's depth, which counts the folder's segments.
const (
	coverFileRank    = 1 << 16
	coverPatternRank = 1 << 15
)

// CoverIsPattern reports a covers entry that names files by a pattern: one
// whose last segment holds "*".
func CoverIsPattern(entry string) bool {
	return strings.Contains(path.Base(entry), "*")
}

// CoverSpecificity is how specifically a covers entry matches a repository
// path, or -1 where it does not match: highest where the entry names the path
// itself, then where a pattern matches it, then where a folder holds it, a
// deeper folder higher than a shallower one. Two entries with the same
// specificity for one file are equally specific.
func CoverSpecificity(entry, file string) int {
	entry = path.Clean(strings.TrimSpace(entry))
	file = path.Clean(strings.TrimSpace(file))
	if entry == "" || entry == "." || file == "" || file == "." {
		return -1
	}
	if file == entry {
		return coverFileRank
	}
	if CoverIsPattern(entry) {
		if path.Dir(file) != path.Dir(entry) {
			return -1
		}
		if matched, err := path.Match(path.Base(entry), path.Base(file)); err != nil || !matched {
			return -1
		}
		return coverPatternRank
	}
	if strings.HasPrefix(file, entry+"/") {
		return strings.Count(entry, "/") + 1
	}
	return -1
}

// CoverHolds reports whether a covers entry holds another covers entry: the
// same entry, a file or pattern inside a folder it names, or a file a pattern
// matches. A pattern holds another pattern only where the two are the same.
func CoverHolds(outer, inner string) bool {
	outer = path.Clean(strings.TrimSpace(outer))
	inner = path.Clean(strings.TrimSpace(inner))
	if outer == inner {
		return true
	}
	if CoverIsPattern(outer) {
		return !CoverIsPattern(inner) && CoverSpecificity(outer, inner) >= 0
	}
	return strings.HasPrefix(inner, outer+"/")
}

// coverPatternProblem is what makes a pattern entry unusable, or nil for an
// entry that is not a pattern or is a usable one. Only the file name may hold
// pattern characters, and it must be a pattern path.Match can read.
func coverPatternProblem(index int, entry string) error {
	folder, name := path.Split(entry)
	if strings.Contains(folder, "*") {
		return fmt.Errorf("covers[%d] %q has pattern characters in its folder; only the file name may hold them", index, entry)
	}
	if !CoverIsPattern(entry) {
		return nil
	}
	if folder == "" {
		return fmt.Errorf("covers[%d] %q is a pattern with no folder; write it as a folder followed by a file name holding *", index, entry)
	}
	if strings.ContainsAny(folder, `?[]\`) {
		return fmt.Errorf("covers[%d] %q has pattern characters in its folder; only the file name may hold them", index, entry)
	}
	if _, err := path.Match(name, ""); err != nil {
		return fmt.Errorf("covers[%d] %q is not a pattern that can be read: %v", index, entry, err)
	}
	return nil
}

// checkCoverPatterns refuses a pattern entry that matches no file directly in
// its folder, because a pattern that names nothing covers nothing and reads as
// though it did. Entries that are not patterns are left to the other checks.
func (s Store) checkCoverPatterns(covers []string) error {
	var problems []error
	var root repowrite.Root
	opened := false
	for _, entry := range trimmedList(covers) {
		entry = path.Clean(entry)
		if !CoverIsPattern(entry) {
			continue
		}
		if !opened {
			var err error
			if root, err = repowrite.NewRoot(s.RepositoryRoot); err != nil {
				return fmt.Errorf("read the repository to check covers: %w", err)
			}
			opened = true
		}
		matched, err := patternMatchesAFile(root, entry)
		if err != nil {
			return err
		}
		if !matched {
			problems = append(problems, fmt.Errorf("covers %q matches no file in %s; a pattern names files directly in its folder, and one that matches none covers nothing", entry, path.Dir(entry)))
		}
	}
	return errors.Join(problems...)
}

// patternMatchesAFile reports whether any regular file directly in the
// pattern's folder matches it. A folder that does not exist matches nothing.
func patternMatchesAFile(root repowrite.Root, pattern string) (bool, error) {
	folder := path.Dir(pattern)
	resolved, err := root.ResolveDirectory(folder)
	if err != nil {
		return false, nil
	}
	entries, err := os.ReadDir(resolved)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read %s to check covers %q: %w", folder, pattern, err)
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			continue
		}
		if matched, _ := path.Match(path.Base(pattern), entry.Name()); matched {
			return true, nil
		}
	}
	return false, nil
}
