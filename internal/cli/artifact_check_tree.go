package cli

// The document tree check inside `yoyo artifact check`
// (docs/designs/document-tree-for-every-project.md, decisions 2 and 4). The
// command is what a project names as its document checks, so it holds every
// project, in any language, to the tree this repository's own test holds it
// to, and needs nothing from the project but Git.

import (
	"context"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/governeddoc"
)

// treeFindings is what the tree check found, split into what fails the
// command and what it only reports.
type treeFindings struct {
	report doctree.Report
	// nodes is how many documents the tree holds, and overview whether one of
	// them is the overview.
	nodes    int
	overview bool
	// failing is doctree.Report.FailingDocuments; reported is every other
	// finding.
	failing, reported []governeddoc.Defect
	// owners is the role that owns each document in the tree, by path.
	owners     map[string]domain.AgentRole
	cannotTell []string
}

// documentTreeFindings holds the documents to the tree check. The documents
// and the history folder are read where every other reader reads them, the
// companion intent repository where the configuration names one; which files
// are code is read from the project's own repository.
//
// A directory Git cannot read a commit in is said rather than refused: the
// rules that read only the documents still run, and what needed Git is named
// as not checked, so a clean answer never claims the history rule held.
func documentTreeFindings(ctx context.Context, repository, intent string, set artifact.Set, product config.Product) (treeFindings, error) {
	tree, err := doctree.Read(intent, set)
	if err != nil {
		return treeFindings{}, fmt.Errorf("read the document tree: %w", err)
	}
	found := treeFindings{nodes: len(tree.Nodes), overview: tree.Overview != "", owners: map[string]domain.AgentRole{}}
	for _, node := range tree.Nodes {
		if owner, ok := artifact.Owner(artifact.Kind(node.Kind)); ok {
			found.owners[node.Path] = owner
		}
	}

	code := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository}
	var tracked []string
	if head, err := code.Head(ctx); err != nil {
		found.cannotTell = append(found.cannotTell, fmt.Sprintf(
			"the document tree: Git could not read a commit in %s, so no part description was checked for covering a file another covers: %v", repository, err))
	} else if tracked, err = code.TrackedFiles(ctx, head); err != nil {
		return treeFindings{}, fmt.Errorf("read the code files the part descriptions cover: %w", err)
	}

	documents := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: intent}
	var history doctree.History
	if _, err := documents.Head(ctx); err != nil {
		history.CannotTell = fmt.Sprintf("Git could not read a commit in %s, so whether a file in %s was edited could not be told: %v", intent, product.HistoryHome(), err)
	} else if history, err = doctree.CheckHistory(ctx, documents, product.HistoryHome(), doctree.ChangeBase(ctx, documents)); err != nil {
		return treeFindings{}, err
	}

	found.report = doctree.Check(tree, tracked, history)
	if found.report.HistoryCannotTell != "" {
		found.cannotTell = append(found.cannotTell, "the document tree's history rule: "+found.report.HistoryCannotTell)
	}
	failing := map[string]bool{}
	for _, finding := range found.report.FailingDocuments() {
		failing[finding.String()] = true
	}
	for _, finding := range found.report.Findings {
		defect := governeddoc.Defect{Path: finding.Path, Detail: found.detail(finding)}
		if failing[finding.String()] {
			found.failing = append(found.failing, defect)
		} else {
			found.reported = append(found.reported, defect)
		}
	}
	return found, nil
}

// detail is one finding in the words the report gives it, with the rule it
// breaks and the role that owns the document to fix.
func (f treeFindings) detail(finding doctree.Finding) string {
	detail := fmt.Sprintf("the document tree: %s (rule: %s)", finding.Detail, finding.Rule)
	if owner, ok := f.owners[finding.Path]; ok {
		detail += fmt.Sprintf("; the %s owns this document and fixes it", owner.Title())
	}
	return detail
}

// owned fills in the owner of each routed defect on a document in the tree
// that no artifact home names an owner for, such as a part description or the
// overview, from its kind.
func (f treeFindings) owned(routed []governeddoc.Routed) []governeddoc.Routed {
	for index, entry := range routed {
		if entry.Owner != "" {
			continue
		}
		if owner, ok := f.owners[entry.Path]; ok {
			routed[index].Owner = owner
		}
	}
	return routed
}

// placing is the line saying how many documents are still to place while the
// tree rules other than the history rule fail nothing, and empty once they
// fail or where there is no document at all.
func (f treeFindings) placing() string {
	if f.report.Placed || f.nodes == 0 {
		return ""
	}
	still := fmt.Sprintf("%s still to place under a parent", countOf(len(f.report.Unplaced), "document"))
	if !f.overview {
		still = "no overview is recorded yet, and " + still
	}
	return "the document tree: " + still + ", so of its rules only the history rule fails until the last is placed"
}
