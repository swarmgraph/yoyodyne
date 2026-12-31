package readmodel

// What changed in one document, for the Changes view on its page
// (docs/designs/document-tree-as-the-specification.md, section 7): the changes
// to it that landed on the target branch, newest first, each with the passages
// it reworded, added and removed. A header keeps only the document's latest
// revision, so the history is the file's own in Git, read when the view is
// opened and kept nowhere. Which of them the owner has seen is his browser's to
// know.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// MaxDocumentLandings is how many of a document's latest landed changes are
// read, each of which is a file read from Git.
const MaxDocumentLandings = 20

// What became of a passage in a landed change.
const (
	PassageReworded = "reworded"
	PassageAdded    = "added"
	PassageRemoved  = "removed"
)

// DocumentChanges is what changed in one document up to Commit.
type DocumentChanges struct {
	Commit string `json:"commit"`
	// Landings are newest first. One that changed the document's header alone
	// is left out.
	Landings []DocumentLanding `json:"landings"`
	// Earlier is set where the document has landed changes older than the
	// MaxDocumentLandings read.
	Earlier bool `json:"earlier,omitempty"`
}

// DocumentLanding is one change to the document that landed.
type DocumentLanding struct {
	Commit string    `json:"commit"`
	At     time.Time `json:"at"`
	// Revision is the revision the header records as of it, and By and Why who
	// wrote that revision and why, where this change is what brought it.
	Revision int    `json:"revision"`
	By       string `json:"by,omitempty"`
	Why      string `json:"why,omitempty"`
	// First is set on the oldest change there is, in which the document first
	// appears at its path; its passages are not listed one by one.
	First    bool            `json:"first,omitempty"`
	Passages []PassageChange `json:"passages"`
	// Problem says why the passages it changed cannot be said, empty where they
	// can.
	Problem string `json:"problem,omitempty"`
}

// PassageChange is one passage a landed change reworded, added or removed.
type PassageChange struct {
	What    string `json:"what"`
	Heading string `json:"heading,omitempty"`
	Before  string `json:"before,omitempty"`
	After   string `json:"after,omitempty"`
	// Passage is where it stands in the text at Commit, its identity where it
	// has one and otherwise its address, and empty where it is not there now.
	Passage string `json:"passage,omitempty"`
}

// changedPassage is what the version a landed change left, or for a removed
// passage the one before it, records of a passage in its list: its identity,
// whether it is agreed, and why that version's header could not be read, empty
// where it could.
type changedPassage struct {
	identity      string
	agreed        bool
	headerProblem string
}

func changedIn(version *documentVersion, at int) changedPassage {
	return changedPassage{identity: version.passages[at].ID, agreed: version.passages[at].Agreed, headerProblem: version.headerProblem}
}

// documentVersion is the document as one landed change left it.
type documentVersion struct {
	body     string
	passages []artifact.PassageReading
	revision int
	changed  artifact.Revision
	problem  string
	// header is what its header records, and headerProblem why that could not
	// be read, which leaves its text readable.
	header        artifact.Artifact
	headerProblem string
	// now is where each passage stands in the newest version, by index.
	now map[int]string
}

// ReadDocumentChanges is what changed in the document id names, up to the
// commit the reading was taken at. landings lists the commits that landed a
// change to a path, newest first, and read reads one file at a commit. An id
// the reading's tree does not hold is ErrNoSuchDocument.
func ReadDocumentChanges(ctx context.Context, reading DesignDocuments, id string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error)) (DocumentChanges, error) {
	changes, _, err := readChanges(ctx, reading, id, landings, read)
	return changes, err
}

// readChanges is ReadDocumentChanges with, for each landed change it lists and
// in the same order, what is recorded of each passage in the change's list.
func readChanges(ctx context.Context, reading DesignDocuments, id string,
	landings func(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error),
	read func(ctx context.Context, commit, path string) ([]byte, error)) (DocumentChanges, [][]changedPassage, error) {
	line, found := reading.FindTreeDocument(id)
	if !found {
		return DocumentChanges{}, nil, ErrNoSuchDocument
	}
	commits, err := landings(ctx, reading.Commit, line.Path, MaxDocumentLandings+1)
	if err != nil {
		return DocumentChanges{}, nil, fmt.Errorf("read the history of %s at %s: %w", line.Path, shortCommit(reading.Commit), err)
	}
	changes := DocumentChanges{Commit: reading.Commit, Landings: []DocumentLanding{}, Earlier: len(commits) > MaxDocumentLandings}
	var changed [][]changedPassage
	versions := make([]*documentVersion, len(commits))
	// readable is the oldest version read so far, which the next is compared
	// with to follow each passage to where it stands now.
	var readable *documentVersion
	for i, commit := range commits {
		version := readVersion(ctx, commit.ID, line, read)
		versions[i] = version
		if version.problem != "" {
			continue
		}
		if readable == nil {
			for n, passage := range version.passages {
				version.now[n] = passage.Address
				if passage.ID != "" {
					version.now[n] = passage.ID
				}
			}
		} else {
			for later, earlier := range artifact.ContinuedPassages(version.passages, readable.passages) {
				if at, stands := readable.now[later]; stands {
					version.now[earlier] = at
				}
			}
		}
		readable = version
	}
	for i, commit := range commits[:min(len(commits), MaxDocumentLandings)] {
		var before *documentVersion
		if i+1 < len(versions) {
			before = versions[i+1]
		}
		if landing, passages, said := landingOf(commit, before, versions[i]); said {
			changes.Landings = append(changes.Landings, landing)
			changed = append(changed, passages)
		}
	}
	return changes, changed, nil
}

func readVersion(ctx context.Context, commit string, line TreeDocument, read func(ctx context.Context, commit, path string) ([]byte, error)) *documentVersion {
	version := &documentVersion{now: map[int]string{}}
	content, err := read(ctx, commit, line.Path)
	if err != nil {
		version.problem = err.Error()
		return version
	}
	if version.body, err = artifact.DocumentBody(content); err != nil {
		version.body = string(content)
	}
	version.passages = artifact.ReadPassages(artifact.Kind(line.Kind), version.body)
	if recorded, err := artifact.ParseDocument(content); err != nil {
		version.headerProblem = err.Error()
	} else {
		version.header = recorded
		version.revision = recorded.RevisionNumber()
		version.changed, _ = recorded.ChangedRevision()
		plain := make([]artifact.Passage, len(version.passages))
		for i, passage := range version.passages {
			plain[i] = passage.Passage
		}
		for i, passage := range artifact.WithIdentities(plain, recorded.Passages, version.revision) {
			version.passages[i].Passage = passage
		}
	}
	return version
}

// landingOf is one landed change, from the document before it, nil where there
// was none, and after it, with what is recorded of each passage in its list. It
// is false for one that changed the header alone.
func landingOf(commit doccoverage.Commit, before, after *documentVersion) (DocumentLanding, []changedPassage, bool) {
	landing := DocumentLanding{Commit: commit.ID, At: commit.At, Revision: after.revision, Passages: []PassageChange{}}
	if after.problem != "" {
		landing.Problem = "the document's text could not be read as this change left it: " + after.problem
		return landing, nil, true
	}
	if before == nil || !before.changed.At.Equal(after.changed.At) {
		landing.By, landing.Why = after.changed.By.Title(), after.changed.Reason
	}
	switch {
	case before == nil:
		landing.First = true
		return landing, nil, true
	case before.problem != "":
		landing.Problem = "the document's text could not be read as it was before this change: " + before.problem
		return landing, nil, true
	case strings.TrimSpace(before.body) == strings.TrimSpace(after.body):
		return landing, nil, false
	}
	continues := artifact.ContinuedPassages(before.passages, after.passages)
	kept := map[int]bool{}
	var changed []changedPassage
	for n, passage := range after.passages {
		change := PassageChange{What: PassageAdded, Heading: passage.Heading, After: passage.Words, Passage: after.now[n]}
		if earlier, continued := continues[n]; continued {
			kept[earlier] = true
			if before.passages[earlier].Words == passage.Words {
				continue
			}
			change.What, change.Before = PassageReworded, before.passages[earlier].Words
		}
		landing.Passages = append(landing.Passages, change)
		changed = append(changed, changedIn(after, n))
	}
	for o, passage := range before.passages {
		if !kept[o] {
			landing.Passages = append(landing.Passages, PassageChange{What: PassageRemoved, Heading: passage.Heading, Before: passage.Words})
			changed = append(changed, changedIn(before, o))
		}
	}
	return landing, changed, true
}
