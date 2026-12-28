package orchestrator

// Which documents a run is handed for the code its work touches.
//
// Every run is handed the documents covering the code its item touches, and no
// others (docs/designs/design-document-upkeep.md, section 3). Before a run has
// a change, the code an item touches is the paths its text names and the code
// covered by the documents it names, which is how a document answering an item
// is found: the harness's note on the item names it. Once a run has a change,
// it is the paths the change touches, which is what the reviewer is handed
// documents for. doccoverage.ForPaths orders them, part descriptions first,
// the closest to the code and then those above it, then guides, and contextbundle carries them within the budget, naming any
// left out.
//
// Nothing waits on this. A set of documents that cannot be read hands no
// covering documents rather than stopping the run: the document check reports
// what is wrong with the set, and a run held for a document would break the
// design's rule that nothing waits for a document.

import (
	"context"
	"os"
	"path/filepath"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
)

// coveringDocuments loads the documents in force from the repository at root,
// as the configuration files them.
func (p Pipeline) coveringDocuments(root string) ([]doccoverage.Document, bool) {
	set, err := artifact.StoreFor(root, p.Config.Product).Load()
	if err != nil {
		return nil, false
	}
	return doccoverage.Documents(set, invariant.Set{}), true
}

// itemCovering is the documents covering the code an item names, as paths the
// context bundle reads, read from the repository at root.
func (p Pipeline) itemCovering(root string, item beads.WorkItem) []string {
	documents, ok := p.coveringDocuments(root)
	if !ok {
		return nil
	}
	exists := func(relative string) bool {
		_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(relative)))
		return err == nil
	}
	touched := doccoverage.NamedPaths([]string{item.Title, item.Description, item.Design, item.AcceptanceCriteria, item.Notes}, documents, exists)
	return documentPaths(doccoverage.ForPaths(documents, touched))
}

// changeCovering is the documents covering the paths a run's change touches,
// read from the run's worktree. A change whose paths cannot be read hands none.
func (a *activeRun) changeCovering(ctx context.Context) []string {
	p := a.pipeline
	if p.Worktrees == nil {
		return nil
	}
	changed, err := p.Worktrees.ChangedPaths(ctx, a.worktree)
	if err != nil || len(changed) == 0 {
		return nil
	}
	documents, ok := p.coveringDocuments(a.worktree.Path)
	if !ok {
		return nil
	}
	return documentPaths(doccoverage.ForPaths(documents, changed))
}

// coveringContradictions is, by document path, what each document in force at
// root was found to contradict, read from the record of
// document checks in the state folder, so a developer run touching code such
// a document covers is told both passages (docs/designs/documents-pass.md,
// decision 15). A record that cannot be read hands none, as covering
// documents that cannot be read do.
func (p Pipeline) coveringContradictions(root string) map[string][]string {
	if p.StateRoot == "" {
		return nil
	}
	documents, ok := p.coveringDocuments(root)
	if !ok {
		return nil
	}
	record, err := doccheck.NewRecord(p.StateRoot, p.Config.Product.ID)
	if err != nil {
		return nil
	}
	found, err := doccheck.Contradicted(documents, record)
	if err != nil || len(found) == 0 {
		return nil
	}
	byPath := make(map[string][]string, len(found))
	for _, each := range found {
		for _, contradiction := range each.Contradictions {
			byPath[each.Document.Path] = append(byPath[each.Document.Path], contradiction.Says())
		}
	}
	return byPath
}

func documentPaths(documents []doccoverage.Document) []string {
	paths := make([]string, 0, len(documents))
	for _, document := range documents {
		paths = append(paths, document.Path)
	}
	return paths
}
