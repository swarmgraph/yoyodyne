package doccheck

import (
	"context"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
)

// guideFile is a guide as it is filed: its header names the code it covers and
// supports nothing.
const guideFile = `---
id: starting-the-product
kind: guide
title: Starting the product and stopping it
covers:
    - internal/supervisor
built: built
status: active
revisions:
    - action: created
      by: architect
      at: 2026-12-06T18:00:00Z
      reason: moved into the guides folder
---
# Starting the product and stopping it

It starts with the machine.
`

// A guide filed in the guides folder, in a subfolder, is read with the rest of
// the documents, and a landing that changes the code it covers asks about it,
// exactly as for a design.
func TestALandingInCodeAGuideCoversAsksAboutTheGuide(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	repo.commit(map[string]string{
		"internal/supervisor/start.go":                            "one\n",
		"internal/queue/order.go":                                 "one\n",
		config.DefaultGuides + "/running/starting-the-product.md": guideFile,
	})
	landing := repo.commit(map[string]string{"internal/supervisor/start.go": "two\n"})

	set, err := artifact.StoreFor(repo.dir, config.Product{Specifications: "docs/product", Designs: config.DefaultDesigns, Decisions: config.DefaultDecisions, Invariants: "docs/decisions/invariants"}).Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(set.Problems) != 0 {
		t.Fatalf("problems = %+v", set.Problems)
	}
	documents := doccoverage.Documents(set, invariant.Set{})
	if len(documents) != 1 || documents[0].Kind != string(artifact.KindGuide) || documents[0].Path != config.DefaultGuides+"/running/starting-the-product.md" {
		t.Fatalf("documents = %+v", documents)
	}

	ask := &asker{reply: `{"answer": "still true", "why": "It still starts with the machine."}`}
	c := checker(t, repo, ask, documents)
	c.Documents = func() ([]doccoverage.Document, []string, error) { return documents, set.Homes, nil }
	checks, err := c.CheckLanding(context.Background(), landing)
	if err != nil {
		t.Fatalf("CheckLanding() error = %v", err)
	}
	if len(checks) != 1 || checks[0].DocumentID != "starting-the-product" || checks[0].Answer != doccoverage.AnswerStillTrue || len(ask.asked) != 1 {
		t.Fatalf("checks = %+v", checks)
	}

	// A landing that changes only the guide is a landing of documents only, and
	// asks nothing.
	revised := repo.commit(map[string]string{config.DefaultGuides + "/running/starting-the-product.md": guideFile + "\nIt stops with it too.\n"})
	if checks, err := c.CheckLanding(context.Background(), revised); err != nil || len(checks) != 0 {
		t.Fatalf("a landing of the guide alone: %+v, %v", checks, err)
	}
}
