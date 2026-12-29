package readmodel

// What a change a role is writing affects, for the check of the account it
// gives (docs/designs/impact-before-work.md, rulings 2 and 7). It is the list
// the page shows, worked out from the documents in the checkout the role's
// writes are checked against.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
)

// WrittenDocuments is the recorded documents and their text. It is satisfied by
// artifact.Store.
type WrittenDocuments interface {
	Load() (artifact.Set, error)
	Text(artifact.Artifact) (string, error)
}

// writtenGraph is the graph over the checkout's documents, with revised, where
// there is one, in place of the document it revises.
func writtenGraph(documents WrittenDocuments, revised *artifact.WrittenEdits) (*documentGraph, map[string]string, error) {
	set, err := documents.Load()
	if err != nil {
		return nil, nil, err
	}
	reading, identities := DesignDocuments{texts: map[string]string{}}, map[string]string{}
	for _, recorded := range set.Artifacts {
		if _, ended := recorded.Ended(); ended || doclink.InHistory(recorded.Path) {
			continue
		}
		var text string
		if revised != nil && recorded.ID == revised.Recorded.ID {
			recorded, text = revised.Recorded, revised.Body
		} else if text, err = documents.Text(recorded); err != nil {
			return nil, nil, err
		}
		line := TreeDocument{ID: recorded.ID, Title: recorded.Title, Kind: string(recorded.Kind), Path: recorded.Path,
			Parent: recorded.Parent, Supports: recorded.Supports, Address: DocumentAddress(recorded.ID)}
		for _, entry := range recorded.Passages {
			identities[passageKey(recorded.ID, entry.At)] = entry.ID
			if entry.Marked {
				line.marked = append(line.marked, entry.At)
			}
		}
		reading.Tree = append(reading.Tree, line)
		reading.texts[recorded.ID] = text
	}
	graph := buildGraph(context.Background(), reading, func(context.Context, string, string) ([]byte, error) {
		return nil, errors.New("the document was not read")
	})
	return graph, identities, nil
}

// affectedBy is one changed passage of a document with everything that depends
// on it and the work the change overlaps, in the order the page lists them.
func (g *documentGraph) affectedBy(document string, passage artifact.ChangedPassage, identities map[string]string, work []OverlappedWork) artifact.AffectedPassage {
	affected := artifact.AffectedPassage{ChangedPassage: passage}
	for _, dependent := range g.dependentsOf(passageKey(document, passage.At)) {
		id, at, _ := strings.Cut(strings.TrimPrefix(dependent.key, "passage:"), "#")
		affected.Dependents = append(affected.Dependents, artifact.ImpactDependent{Document: id, Passage: identities[dependent.key], At: at, Says: g.nodes[dependent.key].Name})
	}
	for _, item := range work {
		if !slices.ContainsFunc(affected.Dependents, func(each artifact.ImpactDependent) bool { return each.Item == item.ID }) {
			affected.Dependents = append(affected.Dependents, artifact.ImpactDependent{Item: item.ID, Says: "work already admitted: " + item.Title})
		}
	}
	return affected
}

// AffectedByRevision is each agreed passage a revision changes in more than
// wording, with what depends on it. A passage the revision adds is read in the
// text it would leave, and any other in the text it changes.
func AffectedByRevision(documents WrittenDocuments, edits artifact.WrittenEdits, work []OverlappedWork) ([]artifact.AffectedPassage, error) {
	var affected []artifact.AffectedPassage
	var before, after *documentGraph
	var beforeIDs, afterIDs map[string]string
	var err error
	for _, passage := range edits.Changed {
		graph, identities, revised := &before, &beforeIDs, (*artifact.WrittenEdits)(nil)
		if passage.Added {
			graph, identities, revised = &after, &afterIDs, &edits
		}
		if *graph == nil {
			if *graph, *identities, err = writtenGraph(documents, revised); err != nil {
				return nil, err
			}
		}
		affected = append(affected, (*graph).affectedBy(edits.Recorded.ID, passage, *identities, work))
	}
	return affected, nil
}

// AffectedByProposal is each agreed passage a proposed change's account names,
// with what depends on it. An account naming a passage the document does not
// hold is refused: which passages the change would edit is the proposer's to
// say, and nothing else in a proposal says it.
func AffectedByProposal(documents WrittenDocuments, document string, account *artifact.Impact, work []OverlappedWork) ([]artifact.AffectedPassage, error) {
	graph, identities, err := writtenGraph(documents, nil)
	if err != nil {
		return nil, err
	}
	var affected []artifact.AffectedPassage
	var unknown []error
	for _, entry := range account.Passages {
		named := strings.TrimSpace(entry.Passage)
		at := named
		for key, id := range identities {
			if found, of := strings.CutPrefix(key, passageKey(document, "")); of && id == named {
				at = found
			}
		}
		key := passageKey(document, at)
		if !graph.agreed[key] {
			unknown = append(unknown, fmt.Errorf("impact has an entry for %q, and %s has no agreed passage of that name", named, document))
			continue
		}
		affected = append(affected, graph.affectedBy(document, artifact.ChangedPassage{ID: identities[key], At: at, Says: graph.nodes[key].Name}, identities, work))
	}
	return affected, errors.Join(unknown...)
}
