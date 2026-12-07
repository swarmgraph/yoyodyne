package cli

// The document tree check over this repository's own documents
// (docs/designs/documents-pass.md, decision 14; internal/doctree). While any
// document is not placed in the tree, the tree rules are logged and fail
// nothing, so documents can be placed one landing at a time; from the landing
// that places the last one they fail here. The history rule fails from the
// start. The link rule is TestThisRepositoryOwnDocumentationLinksResolve's, in
// internal/doclink.

import (
	"context"
	"testing"
)

func TestThisRepositoryDocumentTreeHolds(t *testing.T) {
	t.Parallel()

	repository, product := repositoryProduct(t)
	set, err := artifactStore(repository, product).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	tree, report, err := checkDocumentTree(context.Background(), repository, set, product.HistoryHome())
	if err != nil {
		t.Fatalf("checkDocumentTree() error = %v", err)
	}
	// A tree that read nothing would hold every rule, which is the one way
	// this check can pass while checking nothing.
	if len(tree.Nodes) == 0 {
		t.Fatal("no document was read into the tree; the check is looking in the wrong place")
	}
	failing := map[string]bool{}
	for _, finding := range report.Failing() {
		failing[finding.String()] = true
		t.Errorf("the document tree does not hold: %s", finding)
	}
	for _, finding := range report.Findings {
		if !failing[finding.String()] {
			t.Logf("reported, not failed: %s", finding)
		}
	}
	if report.HistoryCannotTell != "" {
		t.Logf("the history rule could not be checked: %s", report.HistoryCannotTell)
	}
	if !report.Placed {
		t.Logf("%d of %d documents are not placed in the tree yet, so only the history rule fails", len(report.Unplaced), len(tree.Nodes))
	}
	t.Logf("%d code files are covered by no part description", report.Uncovered)
}
