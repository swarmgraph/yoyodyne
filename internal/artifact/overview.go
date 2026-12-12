package artifact

// The overview, and where every document is read from.
//
// The overview is the one document at the top of the document tree
// (docs/designs/documents-pass.md, decision 11). It is filed at one fixed file
// outside every artifact home, config.DefaultOverview, so it is read and
// written as that file rather than found by walking a folder: walking the
// folder it sits in would read every other Markdown file beside it. One file
// is also what keeps there from being two overviews — a document of the kind
// anywhere else is refused when the set loads, and so is a creation filed
// anywhere else.
//
// Who approves it is publication.go's: its revisions follow the designs
// approval setting as every document the architect owns does, and the first
// real version waits on the operator, once — the write creating it, or the
// first revision of the starting page setup wrote (OverviewWaitsForOwner,
// docs/designs/document-tree-for-every-project.md, decision 6).
//
// Once a project has an overview, every new document but the overview and an
// invariant names its parent when it is created (requireParent, decision 5).

import (
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
)

// SetupOverviewReason is the reason the starting overview `yoyo setup` writes
// records on its creation. It is how that page is told from a real overview:
// an overview whose changed line is still a creation carrying exactly this
// reason is the page setup wrote, and its first revision is the architect's
// first real version, which waits for the owner.
const SetupOverviewReason = "written by yoyo setup; the architect replaces it once the brief and goals are approved"

// setupOverviewApproval is the reason on the operator's approval of the
// starting page: running setup is his own act, and the page holds nothing to
// approve beyond that.
const setupOverviewApproval = "approved by the operator by running yoyo setup, which wrote it; the page holds no intent of its own"

// StartingOverview renders the starting page `yoyo setup` writes at the
// overview's file (docs/designs/document-tree-for-every-project.md, decision
// 3): a document of kind overview titled with the product's id, saying the
// brief and goals are not written yet and linking to the product home's index
// at productIndex, a link relative to the overview's own folder. Its creation
// is recorded under the architect, who owns the overview, with
// SetupOverviewReason, which is what marks it as setup's page; it is approved
// by the operator; it names no parent and covers no code.
func StartingOverview(productID, productIndex string, now time.Time) ([]byte, error) {
	at := now.UTC()
	recorded := Artifact{
		ID:     idForPath(config.DefaultOverview),
		Kind:   KindOverview,
		Title:  productID,
		Status: StatusActive,
		Revisions: []Revision{{
			Action: ActionCreated,
			By:     domain.RoleArchitect,
			At:     at,
			Reason: SetupOverviewReason,
		}},
		Approvals: []Approval{{
			Revision: 0,
			By:       ApproverOperator,
			At:       at,
			Reason:   setupOverviewApproval,
		}},
	}
	if err := recorded.Validate(); err != nil {
		return nil, fmt.Errorf("the starting overview for %q: %w", productID, err)
	}
	body := fmt.Sprintf("# %s\n\n"+
		"The product brief and goals are not written yet, so this page does not yet say what %s is or who it is for. "+
		"The architect replaces it once the brief and goals are approved.\n\n"+
		"[The product home](%s) is where the brief and goals will be filed.\n", productID, productID, productIndex)
	rendered, err := render(recorded, body)
	if err != nil {
		return nil, err
	}
	return []byte(rendered), nil
}

// IsSetupOverview reports an overview that is still the starting page setup
// wrote: its header's last change is setup's creation. A placement never moves
// the changed line, and any revision the architect records replaces it, so the
// page stops being setup's with the first revision that lands.
func (a Artifact) IsSetupOverview() bool {
	if a.Kind != KindOverview {
		return false
	}
	changed, ok := a.ChangedRevision()
	return ok && changed.Action == ActionCreated && strings.TrimSpace(changed.Reason) == SetupOverviewReason
}

// OverviewWaitsForOwner reports a write to the overview that waits for the
// owner's approval whatever the setting for designs says: one creating it, and
// one revising the starting page setup wrote. Every other write follows the
// setting for designs, because the overview restates the brief and the goals
// and adds no intent of its own.
func (s Store) OverviewWaitsForOwner(write Write) (bool, error) {
	switch write.Action {
	case WriteCreate:
		return write.Kind == KindOverview, nil
	case WriteRevise:
		set, err := s.Load()
		if err != nil {
			return false, err
		}
		existing, found := set.Find(strings.TrimSpace(write.ID))
		return found && existing.IsSetupOverview(), nil
	}
	return false, nil
}

// overviewOf is the project's overview, and false where it has none.
func (set Set) overviewOf() (Artifact, bool) {
	for _, candidate := range set.Artifacts {
		if candidate.Kind == KindOverview {
			return candidate, true
		}
	}
	return Artifact{}, false
}

// requireParent refuses a creation that names no parent where the project has
// an overview, so a document is placed in the tree while its writer still holds
// the reasoning rather than found unplaced at a landing. The overview, at the
// top, and an invariant, which binds the whole repository by the paths it
// names, are left out. A revision is never refused for this: a project placing
// its older documents does it one at a time.
func requireParent(set Set, kind Kind, id, parent string) error {
	if strings.TrimSpace(parent) != "" || kind == KindOverview || kind == KindInvariant {
		return nil
	}
	overview, has := set.overviewOf()
	if !has {
		return nil
	}
	return fmt.Errorf("new %s %q names no parent, and this project has an overview (%s), so every new document but the overview and an invariant is placed in the document tree when it is written: %s Put that document's id in \"parent\"", kind, strings.TrimSpace(id), overview.Path, UsualParent(kind, overview.ID))
}

// UsualParent says, in a sentence, the document a new document of a kind
// usually sits under (docs/designs/documents-pass.md, decision 11).
func UsualParent(kind Kind, overview string) string {
	switch kind {
	case KindPart, KindBrief:
		return fmt.Sprintf("a %s usually sits under the overview, %q.", kindName(kind), overview)
	case KindGoals, KindNonGoals, KindRules:
		return fmt.Sprintf("a %s document usually sits under the brief.", kind)
	case KindGuide:
		return "a guide usually sits under the part description its reader comes to it through, such as the configuration part for a guide to a setting."
	default:
		return fmt.Sprintf("a %s usually sits under the part description it is about, or under the document it was split out of.", kind)
	}
}

// kindName is a kind as a reader names it.
func kindName(kind Kind) string {
	if kind == KindPart {
		return "part description"
	}
	return string(kind)
}

// overviewDirectory is the directory a creation names when it is the
// overview's own folder and file name, so path can file it there although the
// folder is no artifact home; it is empty for any other directory and name.
func (s Store) overviewDirectory(directory, name string) (string, error) {
	if s.Overview == "" {
		return "", nil
	}
	targets, err := resolveDirectories("artifact directory", []string{directory})
	if err != nil {
		return "", err
	}
	if targets[0] == path.Dir(s.Overview) && name == path.Base(s.Overview) {
		return targets[0], nil
	}
	return "", nil
}

// overviewFiling refuses a creation of the overview anywhere but its one file,
// and any other kind of document at that file.
func (s Store) overviewFiling(kind Kind, relative string) error {
	switch {
	case kind == KindOverview && s.Overview == "":
		return errors.New("this project does not say where its overview is filed, so there is nowhere to write one")
	case kind == KindOverview && relative != s.Overview:
		return fmt.Errorf("the overview is one document, filed at %s with the id %q; one filed at %s is refused", s.Overview, idForPath(s.Overview), relative)
	case kind != KindOverview && s.Overview != "" && relative == s.Overview:
		return fmt.Errorf("%s is the overview's file, and a %s is not filed there", s.Overview, kind)
	}
	return nil
}

// placementProblem refuses a document filed where its kind or its status may
// not be: an overview anywhere but its one file, another kind at that file, and
// a document in the history folder that has not stopped applying. Each is
// reported as a file that is not in the set, as any unreadable file is.
func (s Store) placementProblem(recorded Artifact) error {
	switch {
	case recorded.Kind == KindOverview && recorded.Path != s.Overview:
		return unreadableError{reason: fmt.Sprintf("its kind is overview, and the one overview is filed at %q; a second overview, or one filed anywhere else, is not read", s.Overview)}
	case recorded.Kind != KindOverview && s.Overview != "" && recorded.Path == s.Overview:
		return unreadableError{reason: fmt.Sprintf("it is the overview's file, and its kind is %s rather than overview", recorded.Kind)}
	}
	if _, ended := recorded.Ended(); s.InHistory(recorded.Path) && !ended {
		return unreadableError{reason: fmt.Sprintf("it is in the history folder, which keeps only documents that stopped applying, and its status is %s", recorded.Status)}
	}
	return nil
}

// documentFiles lists every file the set is read from: the Markdown in each
// home, then the overview's file where it exists, then the history folder's
// kind folders. Excluded folders are skipped in all of them.
func (s Store) documentFiles(root repowrite.Root, homes, excluded []string) ([]discovered, error) {
	var files []discovered
	for _, home := range homes {
		found, err := discover(root, home, excluded)
		if err != nil {
			return nil, err
		}
		files = append(files, found...)
	}
	if s.Overview != "" {
		if _, err := resolveDirectories("overview file", []string{s.Overview}); err != nil {
			return nil, err
		}
		location, err := root.Resolve(s.Overview)
		if err != nil {
			return nil, err
		}
		if _, err := os.Lstat(location); err == nil {
			files = append(files, discovered{relative: s.Overview, location: location})
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("inspect the overview %q: %w", s.Overview, err)
		}
	}
	folders, err := s.historyFolders()
	if err != nil {
		return nil, err
	}
	for _, folder := range folders {
		found, err := discover(root, folder, excluded)
		if err != nil {
			return nil, err
		}
		files = append(files, found...)
	}
	return files, nil
}
