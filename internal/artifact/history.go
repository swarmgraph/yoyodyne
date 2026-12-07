package artifact

// The history folder, and retiring a document into it.
//
// A document that stopped applying is not deleted and not left among the
// documents that say how the product works now: it is moved into the history
// folder, under the folder of its kind, where it is kept as it was and never
// edited (docs/designs/documents-pass.md, decision 13). The set still reads it
// there, so an approval, an agreement note or a work item naming its id still
// finds it; and because it is retired and covers nothing, it is never handed to
// a run, checked after a landing, or revised again.
//
// A retire is refused while any file outside the history folder links to the
// document, naming each, because moving it would leave every one of those links
// naming nothing. The owner points them at what replaces it first.

import (
	"errors"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doclink"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// InHistory reports a repository-relative path inside the history folder.
func (s Store) InHistory(relative string) bool {
	return s.History != "" && within(path.Clean(relative), []string{path.Clean(s.History)})
}

// historyFolder is the folder a document filed in an artifact home is moved
// into when it is retired: the history folder, then the name of that home, so
// a design goes to docs/history/designs, a part description to
// docs/history/parts and a guide in any folder under docs/guides to
// docs/history/guides. A document in no home has none, which is the overview's
// case: it is the top of the tree and is revised rather than retired.
func (s Store) historyFolder(documentPath string) (string, bool) {
	if s.History == "" {
		return "", false
	}
	homes, err := resolveDirectories("artifact home", s.Homes)
	if err != nil {
		return "", false
	}
	for _, home := range homes {
		if within(path.Dir(documentPath), []string{home}) {
			return path.Clean(s.History) + "/" + path.Base(home), true
		}
	}
	return "", false
}

// historyFolders is the folder in the history folder for every artifact home,
// which is what the set reads there. Nothing else in it is read: accounts of
// past failures and release notes are kept there too, and are not governed
// documents.
func (s Store) historyFolders() ([]string, error) {
	if s.History == "" {
		return nil, nil
	}
	if _, err := resolveDirectories("history folder", []string{s.History}); err != nil {
		return nil, err
	}
	homes, err := resolveDirectories("artifact home", s.Homes)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var folders []string
	for _, home := range homes {
		if folder := path.Clean(s.History) + "/" + path.Base(home); !seen[folder] {
			seen[folder] = true
			folders = append(folders, folder)
		}
	}
	sort.Strings(folders)
	return folders, nil
}

// LinkedError is a retire refused because files outside the history folder
// still link to the document. Linking names each of them, so the owner knows
// exactly which to point at the replacement first.
type LinkedError struct {
	ID      string
	Path    string
	History string
	Linking []string
}

func (e *LinkedError) Error() string {
	return fmt.Sprintf("artifact %q is not retired while files outside %s link to %s, because moving it would leave each of those links naming nothing; point them at what replaces it first: %s",
		e.ID, e.History, e.Path, strings.Join(e.Linking, ", "))
}

// Retire moves a document into the history folder: the file goes to the
// folder of its kind there, its covers, checked commit and parent are cleared,
// and the reason is recorded as its changed line. Only the role that owns the
// kind may, and it is refused while any file outside the history folder links
// to the document.
func (s Store) Retire(role domain.AgentRole, id, reason string, now time.Time) (Artifact, error) {
	recorded, body, from, err := s.prepareRetire(role, id, reason, now)
	if err != nil {
		return Artifact{}, err
	}
	if err := s.write(recorded.Path, recorded, body); err != nil {
		return Artifact{}, err
	}
	root, err := repowrite.NewRoot(s.RepositoryRoot)
	if err != nil {
		return Artifact{}, err
	}
	if _, err := root.RemoveFile(from); err != nil {
		// Two files claiming one id are both left out of the set, so the copy
		// just written is taken back rather than leaving the id answered by
		// neither.
		if _, undo := root.RemoveFile(recorded.Path); undo != nil {
			return Artifact{}, fmt.Errorf("retire artifact %q: remove %s: %w; and the copy written to %s could not be removed: %v", id, from, err, recorded.Path, undo)
		}
		return Artifact{}, fmt.Errorf("retire artifact %q: remove %s: %w", id, from, err)
	}
	return recorded.Short(), nil
}

// prepareRetire checks everything about retiring a document and returns it as
// it would be recorded in the history folder, the document below its header,
// and the file it moves from, writing nothing.
func (s Store) prepareRetire(role domain.AgentRole, id, reason string, now time.Time) (Artifact, string, string, error) {
	id = strings.TrimSpace(id)
	existing, body, err := s.loadOne(id)
	if err != nil {
		return Artifact{}, "", "", err
	}
	if err := Authorize(role, existing.Kind); err != nil {
		return Artifact{}, "", "", err
	}
	if ended, hasEnding := existing.Ended(); hasEnding {
		return Artifact{}, "", "", fmt.Errorf("artifact %q was already %s on %s: %s", id, ended.Action, ended.At.UTC().Format(time.RFC3339), ended.Reason)
	}
	if s.InHistory(existing.Path) {
		return Artifact{}, "", "", fmt.Errorf("artifact %q is already in the history folder at %s", id, existing.Path)
	}
	folder, ok := s.historyFolder(existing.Path)
	switch {
	case existing.Kind == KindOverview:
		return Artifact{}, "", "", errors.New("the overview is the top of the document tree and is revised rather than retired")
	case !ok:
		return Artifact{}, "", "", fmt.Errorf("this project does not say where a retired document is kept, so artifact %q at %s cannot be retired", id, existing.Path)
	}
	if err := s.refuseLinked(existing); err != nil {
		return Artifact{}, "", "", err
	}
	destination := folder + "/" + path.Base(existing.Path)
	root, err := resolveRoot(s.RepositoryRoot)
	if err != nil {
		return Artifact{}, "", "", err
	}
	location, err := root.Resolve(destination)
	if err != nil {
		return Artifact{}, "", "", err
	}
	if _, err := os.Lstat(location); err == nil {
		return Artifact{}, "", "", fmt.Errorf("artifact %q cannot be retired to %s, which already holds a file; the history folder is never edited", id, destination)
	} else if !errors.Is(err, os.ErrNotExist) {
		return Artifact{}, "", "", fmt.Errorf("inspect %s: %w", destination, err)
	}
	retired := existing
	retired.Status = StatusRetired
	retired.Covers, retired.CheckedAt, retired.Parent = nil, "", ""
	retired.Path = destination
	retired.Revisions = append(append([]Revision(nil), existing.Revisions...), Revision{
		Action: ActionRetired,
		By:     role,
		At:     now.UTC(),
		Reason: strings.TrimSpace(reason),
	})
	if err := retired.Validate(); err != nil {
		return Artifact{}, "", "", err
	}
	return retired, body, existing.Path, nil
}

// refuseLinked refuses a retire while any file outside the history folder
// links to the document, naming each of them.
func (s Store) refuseLinked(recorded Artifact) error {
	root, err := resolveRoot(s.RepositoryRoot)
	if err != nil {
		return err
	}
	linking, err := doclink.LinkingDocuments(root.Path(), recorded.Path)
	if err != nil {
		return fmt.Errorf("find the files linking to %s before retiring it: %w", recorded.Path, err)
	}
	if len(linking) > 0 {
		return &LinkedError{ID: recorded.ID, Path: recorded.Path, History: s.History, Linking: linking}
	}
	return nil
}
