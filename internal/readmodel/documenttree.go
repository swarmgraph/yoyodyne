package readmodel

// The document tree the Design Documents page draws (docs/designs/
// documents-pass.md, decision 17), and the page for one document its lines
// link to. Both are read from the target branch at the commit the page's
// reading was taken at: the tree's sizes from the files Git holds there,
// through the reading copy where there is one, and one document's text from
// Git itself, never from the project's checkout.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
)

// TreeDocument is one document in the tree as the page draws its line: where
// it sits, its size against its level's limit, and the address of its own
// page. Where it stands against the code is on the same id in Documents.
type TreeDocument struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	// Parent is the id the document names as its parent, empty for the
	// overview and for a document not placed yet.
	Parent string `json:"parent,omitempty"`
	Built  string `json:"built,omitempty"`
	// Moved is what a planned document says where the code it covers changed
	// since it was written (doccoverage.MovedSinceWritten), and Labels what
	// both pages show of the document, in words (LabelTree).
	Moved  string              `json:"moved,omitempty"`
	Labels []doccoverage.Label `json:"labels,omitempty"`
	// Supports is the ids of the documents its header says it supports, and
	// Covers the code its header says it describes, which the graph of what a
	// passage connects to is drawn from (documentlinks.go).
	Supports []string `json:"supports,omitempty"`
	Covers   []string `json:"covers,omitempty"`
	// marked is the addresses of the passages its header marks agreed.
	marked []string
	// Mark is how the document's mark was worked out, which the words beside its
	// agreed passages start from (documentwords.go).
	Mark *doccoverage.Mark `json:"-"`
	// Level is its level in the tree, and Limit the most text that level may
	// hold below the header (decision 12).
	Level int `json:"level"`
	Limit int `json:"limit"`
	// Bytes is the size of its text below the header at the reading's commit,
	// and -1 where that could not be read; SizeProblem then says why.
	Bytes       int    `json:"bytes"`
	SizeProblem string `json:"size_problem,omitempty"`
	// Address is the dashboard's own page for this one document.
	Address string `json:"address"`
	// HeldBelow is how many documents held until epic mode ends sit at this
	// one and below it in the tree, as the page draws it (treeheld.go).
	HeldBelow int `json:"held_below"`
	// DirectlyUnder is how many documents sit directly under this one, and
	// DirectlyUnderSays the same in the words both pages show, empty where
	// there is none (countDirectlyUnder).
	DirectlyUnder     int    `json:"directly_under"`
	DirectlyUnderSays string `json:"directly_under_says,omitempty"`
	// Problems are what is wrong with where this document sits in the tree, as
	// the tree check finds it, each in words with who fixes it (treeProblems);
	// empty for most.
	Problems []TreeProblem `json:"problems,omitempty"`
	// OpenEdits are the edits to its agreed passages with no outcome yet, as
	// its header records them at the reading's commit; empty for most.
	OpenEdits []OpenPassageEdit `json:"open_edits,omitempty"`
	// Unsettled is how much is unsettled in this document alone, as its own
	// page says, and UnsettledBelow how much is at it and below it in the tree,
	// as that page shows on each branch (countUnsettledBelow): a document due a
	// review or an update, or in a contradiction that marks neither of two,
	// counts one, and so does each of its problems and each of its open edits.
	Unsettled      int `json:"unsettled"`
	UnsettledBelow int `json:"unsettled_below"`
	// Stage is where the document stands on its way to the target branch, in
	// words (stageTree).
	Stage DocumentStage `json:"stage"`
}

// TreeProblem is one thing wrong with where a document sits in the tree, as
// the page for the document and its tree show it: what is wrong, and who
// fixes it.
type TreeProblem struct {
	// Short is the problem in a few words, for the one line the tree shows.
	Short   string `json:"short"`
	Says    string `json:"says"`
	FixedBy string `json:"fixed_by"`
}

// documentIDShape is what a document id may be: its file name without the
// extension, as the artifact store names documents.
var documentIDShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)

// ValidDocumentID reports an id of the shape a document's may have, so a path
// carrying anything else is refused before anything is read.
func ValidDocumentID(id string) bool {
	return documentIDShape.MatchString(id) && !strings.Contains(id, "..")
}

// DocumentAddress is the dashboard's page for one document.
func DocumentAddress(id string) string { return "/documents/" + url.PathEscape(id) }

// inTree reports a document the tree holds: anything in force but invariants
// and what sits in the history folder (doctree.Read).
func inTree(document doccoverage.Document) bool {
	return document.Kind != doccoverage.KindInvariant && !doclink.InHistory(document.Path)
}

// TreeLines is each document in the tree, for a reading of their passages that
// needs no size or place of any.
func TreeLines(documents []doccoverage.Document) []TreeDocument {
	var lines []TreeDocument
	for _, document := range documents {
		if inTree(document) {
			lines = append(lines, TreeDocument{ID: document.ID, Title: document.Title, Kind: document.Kind, Path: document.Path, Address: DocumentAddress(document.ID)})
		}
	}
	return lines
}

// activeInvariants is what a page needs to name each active invariant, which
// has no line in the tree and no page of its own, so none has an Address.
func activeInvariants(documents []doccoverage.Document) []TreeDocument {
	var invariants []TreeDocument
	for _, document := range documents {
		if document.Kind == doccoverage.KindInvariant {
			invariants = append(invariants, TreeDocument{ID: document.ID, Title: document.Title, Kind: document.Kind, Path: document.Path})
		}
	}
	return invariants
}

// readTree is every document in the tree, in the order given, with the
// overview's id. Each size is read at head: from the reading copy in
// copyFolder where there is one, and otherwise from Git. One that cannot be
// read costs that line's size and nothing else. The tree's problems on each
// line are the tree check's (internal/doctree), run over the same texts, and
// texts is each readable document's text below its header, by id, which search
// looks through (SearchDocuments).
func readTree(ctx context.Context, git doccoverage.Git, documents []doccoverage.Document, head, copyFolder string) ([]TreeDocument, string, map[string]string) {
	parents := map[string]string{}
	overview := ""
	for _, document := range documents {
		if !inTree(document) {
			continue
		}
		parents[document.ID] = document.Parent
		if document.Kind == string(artifact.KindOverview) {
			overview = document.ID
		}
	}
	tree := []TreeDocument{}
	sources := []doctree.Source{}
	texts := map[string]string{}
	for _, document := range documents {
		if !inTree(document) {
			continue
		}
		level := doctree.LevelOf(document.Kind, doctree.Chain(parents, document.ID), overview)
		line := TreeDocument{
			ID: document.ID, Title: document.Title, Kind: document.Kind, Path: document.Path,
			Parent: document.Parent, Built: document.BuiltLabel(), Mark: document.Mark,
			Supports: document.Supports, Covers: document.Covers,
			Level: level, Limit: doctree.Limit(level), Bytes: -1,
			Address: DocumentAddress(document.ID),
		}
		source := doctree.Source{ID: document.ID, Kind: document.Kind, Path: document.Path,
			Parent: document.Parent, Built: document.Built, Covers: document.Covers, Unread: true}
		content, err := documentAt(ctx, git, head, copyFolder, document.Path)
		if err == nil {
			line.OpenEdits = openEditsIn(content)
			var body string
			if body, err = artifact.DocumentBody(content); err == nil {
				line.Bytes = len(strings.TrimSpace(body))
				source.Body, source.Unread = body, false
				texts[document.ID] = body
				line.marked = markedPassages(content)
			}
		}
		if err != nil {
			line.SizeProblem = err.Error()
		}
		tree = append(tree, line)
		sources = append(sources, source)
	}
	report := doctree.Check(doctree.FromSources(git.Directory, sources), nil, doctree.History{})
	treeProblems(tree, report)
	return tree, overview, texts
}

// treeProblems says on each line, in words with who fixes each, the problems
// the document page shows with where a document sits in the tree
// (docs/designs/document-tree-as-the-specification.md, section 7), as the tree
// check found them in report: a document with no parent, which the Lead
// Product Manager places or retires; a parent the tree does not hold
// (doctree.RuleParent), the same; and a parent that does not link to a child
// naming it (doctree.RuleChildLink), said on both documents, which the
// parent's owner fixes. The check's other rules are not about a document's
// place and are not shown here.
func treeProblems(tree []TreeDocument, report doctree.Report) {
	byID, byPath := map[string]int{}, map[string]int{}
	for i, line := range tree {
		byID[line.ID] = i
		byPath[line.Path] = i
	}
	placer := "The Lead Product Manager places it under a parent, or retires it."
	for _, id := range report.Unplaced {
		if at, found := byID[id]; found {
			tree[at].Problems = append(tree[at].Problems, TreeProblem{Short: "no parent recorded", Says: "It records no parent, so it is not placed in the document tree.", FixedBy: placer})
		}
	}
	for _, finding := range report.Findings {
		at, found := byPath[finding.Path]
		if !found {
			continue
		}
		switch finding.Rule {
		case doctree.RuleParent:
			short := "parent not in the tree"
			says := fmt.Sprintf("It records %s as its parent, and no document in the tree has that id.", tree[at].Parent)
			if _, held := byID[tree[at].Parent]; held || tree[at].Parent == "" {
				// The overview naming a parent: the check's own words say why.
				short = "wrong place in the tree"
				says = "Where it sits breaks the tree's rule of one existing parent: " + finding.Detail + "."
			}
			tree[at].Problems = append(tree[at].Problems, TreeProblem{Short: short, Says: says, FixedBy: placer})
		case doctree.RuleChildLink:
			child, found := byID[finding.Child]
			if !found {
				continue
			}
			parent := titleOf(tree[at])
			tree[child].Problems = append(tree[child].Problems, TreeProblem{
				Short:   "no link from its parent",
				Says:    fmt.Sprintf("Its parent, %s, does not link to it, so a reader of the parent cannot find it.", parent),
				FixedBy: fmt.Sprintf("The owner of %s adds the link.", parent)})
			tree[at].Problems = append(tree[at].Problems, TreeProblem{
				Short:   "no link to a child",
				Says:    fmt.Sprintf("It does not link to its child %s.", titleOf(tree[child])),
				FixedBy: "This document's owner adds the link."})
		}
	}
}

// titleOf is the name a tree line is shown by: its title, or its id where it
// has none.
func titleOf(line TreeDocument) string {
	if line.Title != "" {
		return line.Title
	}
	return line.ID
}

// documentAt is one document's file at head, from the reading copy where it
// holds it and otherwise from Git.
func documentAt(ctx context.Context, git doccoverage.Git, head, copyFolder, path string) ([]byte, error) {
	if copyFolder != "" {
		if content, err := os.ReadFile(filepath.Join(copyFolder, filepath.FromSlash(path))); err == nil {
			return content, nil
		}
	}
	return git.Show(ctx, head, path)
}

// ErrNoSuchDocument is an id that names no document in the tree the page's
// latest reading holds.
var ErrNoSuchDocument = errors.New("no document in the tree is recorded under that id")

// DocumentPage is one document as the target branch holds it at the commit
// the tree page's reading was taken at: its header and its text exactly as
// written. The page formats the text in the browser where the Markdown library
// is in the build (docs/designs/documents-pass-what-is-shown.md, Formatted and
// Raw), and Documents is what it resolves the text's links against.
type DocumentPage struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	// Labels are its tree line's, shown under its title.
	Labels []doccoverage.Label `json:"labels,omitempty"`
	// Commit is the commit the text was read at, the one the tree page names.
	Commit string `json:"commit"`
	// Header is the YAML between the document's fences, and Text everything
	// below it.
	Header string `json:"header"`
	Text   string `json:"text"`
	// Passages are Text's paragraphs and list entries in reading order, each
	// with its address and whether it is agreed, worked out by the one rule
	// for passages (artifact.Passages). The page marks Agreed from them and
	// holds no list of agreed headings of its own.
	Passages []artifact.Passage `json:"passages"`
	// Threads are the passages with a thread in the Lead Product Manager's
	// conversation (ReadPassagesWithThreads), which the page marks, and
	// ThreadsUnread is what of her conversation could not be read for it.
	Threads       []PassageWithThread `json:"threads,omitempty"`
	ThreadsUnread []string            `json:"threads_unread,omitempty"`
	// Revision is the revision the header records, zero where it cannot be
	// read. A link naming a passage's identity that no passage here carries
	// names a passage that was removed, and the page says so with it.
	Revision int `json:"revision"`
	// Outcomes is what became of each edit the header's changed line made to
	// an agreed passage, OpenEdits the edits with no outcome yet, and Settled
	// the outcomes recorded later for edits that were open, each as the header
	// records it and left out where it records none (artifact's outcomes.go).
	// What became of every edit to one passage is read from the document's
	// history apart from this (documentoutcomes.go).
	Outcomes  []artifact.PassageOutcome `json:"outcomes,omitempty"`
	OpenEdits []OpenPassageEdit         `json:"open_edits,omitempty"`
	Settled   []artifact.SettledEdit    `json:"settled,omitempty"`
	// Evidenced is the identity of each agreed passage the header names
	// evidence for, so the page says none is named only of the others.
	Evidenced []string `json:"evidenced,omitempty"`
	// HeaderUnread says the header could not be read, so whether evidence is
	// named for a passage is not known.
	HeaderUnread bool `json:"header_unread,omitempty"`
	// Conflicts are the recorded contradictions this document is on either side
	// of, each with both passages and what is not known (documentconflicts.go).
	Conflicts []DocumentConflict `json:"conflicts"`
	// Parent is the document this one sits under, as the page shows it near
	// the top in both views.
	Parent DocumentParent `json:"parent"`
	// Problems are what is wrong with where the document sits in the tree, as
	// its tree line says them, and Stage is its line's stage.
	Problems []TreeProblem `json:"problems"`
	Stage    DocumentStage `json:"stage"`
	// Documents is every document in the tree at the same commit, by its
	// repository path, so the page's script turns a relative link to one of
	// them into a link to its page by looking it up here, and counts nothing
	// of its own.
	Documents []DocumentPath `json:"documents"`
}

// DocumentPath is one document in the tree by its repository path, with the
// address of its page.
type DocumentPath struct {
	Path    string `json:"path"`
	ID      string `json:"id"`
	Address string `json:"address"`
}

// DocumentParent is the parent a document records, as the page for that
// document shows it. Where the parent is in the tree, Address is its page and
// the page links to it by Title; where there is no page to link to, Address is
// empty and Says is what the page shows instead, in plain words: the overview
// has no parent, a document may record none, and the one it records may be no
// document in the tree at the reading's commit.
type DocumentParent struct {
	ID      string `json:"id,omitempty"`
	Title   string `json:"title,omitempty"`
	Address string `json:"address,omitempty"`
	Says    string `json:"says,omitempty"`
}

// parentOf is the parent of the document line names, looked up in the
// reading's tree.
func parentOf(reading DesignDocuments, line TreeDocument) DocumentParent {
	if line.Parent == "" {
		if line.Kind == string(artifact.KindOverview) || line.ID == reading.Overview {
			return DocumentParent{Says: "This is the overview, the top of the document tree, so it has no parent."}
		}
		return DocumentParent{Says: "This document records no parent, so it is not placed in the document tree yet."}
	}
	parent, found := reading.FindTreeDocument(line.Parent)
	if !found {
		return DocumentParent{ID: line.Parent, Says: fmt.Sprintf(
			"This document records %s as its parent, but no document in the tree is recorded under that id at this commit, so there is no page to link to.", line.Parent)}
	}
	title := parent.Title
	if title == "" {
		title = parent.ID
	}
	return DocumentParent{ID: parent.ID, Title: title, Address: parent.Address}
}

// FindTreeDocument is the line for id in the reading's tree.
func (d DesignDocuments) FindTreeDocument(id string) (TreeDocument, bool) {
	for _, line := range d.Tree {
		if line.ID == id {
			return line, true
		}
	}
	return TreeDocument{}, false
}

// ReadDocumentPage is the page for the document id names, read at the commit
// the reading was taken at by read, which reads one file from Git at a commit.
// An id the reading's tree does not hold is ErrNoSuchDocument.
func ReadDocumentPage(ctx context.Context, reading DesignDocuments, id string, read func(ctx context.Context, commit, path string) ([]byte, error)) (DocumentPage, error) {
	line, found := reading.FindTreeDocument(id)
	if !found {
		return DocumentPage{}, ErrNoSuchDocument
	}
	content, err := read(ctx, reading.Commit, line.Path)
	if err != nil {
		return DocumentPage{}, fmt.Errorf("read %s at %s: %w", line.Path, shortCommit(reading.Commit), err)
	}
	page := DocumentPage{ID: line.ID, Title: line.Title, Kind: line.Kind, Path: line.Path, Labels: line.Labels, Commit: reading.Commit, Parent: parentOf(reading, line), Problems: line.Problems, Stage: line.Stage, Documents: []DocumentPath{}}
	if page.Problems == nil {
		page.Problems = []TreeProblem{}
	}
	for _, document := range reading.Tree {
		page.Documents = append(page.Documents, DocumentPath{Path: document.Path, ID: document.ID, Address: document.Address})
	}
	if page.Header, page.Text, err = artifact.DocumentParts(content); err != nil {
		// A file whose header cannot be told apart is still shown, whole.
		page.Header, page.Text = "", string(content)
	}
	page.Text = strings.TrimLeft(page.Text, "\n")
	page.Passages = artifact.Passages(artifact.Kind(line.Kind), page.Text)
	// Where the header records identities, each passage carries its own, so
	// a link names it by identity and the page can say which were reworded
	// in the revision read (artifact.WithIdentities).
	if recorded, err := artifact.ParseDocument(content); err == nil {
		page.Passages = artifact.WithIdentities(page.Passages, recorded.Passages, recorded.RevisionNumber())
		page.Revision = recorded.RevisionNumber()
		changed, _ := recorded.ChangedRevision()
		page.Outcomes, page.OpenEdits, page.Settled = changed.Outcomes, openPassageEdits(recorded.OpenEdits), recorded.Settled
		for _, passage := range page.Passages {
			if passage.Agreed && len(recorded.EvidenceFor(passage.ID)) > 0 {
				page.Evidenced = append(page.Evidenced, passage.ID)
			}
		}
	} else {
		page.HeaderUnread = true
		// A line that already says its mark could not be read says why.
		if len(page.Labels) == 0 || page.Labels[0].State != doccoverage.LabelNotRead {
			page.Labels = markNotRead(page.Labels, "the document's header could not be read")
		}
	}
	page.Conflicts = documentConflicts(ctx, reading, line, artifact.ReadPassages(artifact.Kind(line.Kind), page.Text), read)
	return page, nil
}

// markedPassages is the addresses of the passages a document's header marks
// agreed, and none where it marks none or cannot be read.
func markedPassages(content []byte) []string {
	if !bytes.Contains(content, []byte("marked: true")) {
		return nil
	}
	recorded, err := artifact.ParseDocument(content)
	if err != nil {
		return nil
	}
	var marked []string
	for _, entry := range recorded.Passages {
		if entry.Marked {
			marked = append(marked, entry.At)
		}
	}
	return marked
}
