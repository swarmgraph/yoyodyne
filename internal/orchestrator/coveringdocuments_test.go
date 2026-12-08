package orchestrator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
)

// coveringRepository holds a part description, a guide and a design covering
// the queue, and a part description and a guide covering Slack. The queue's
// guide is in a subfolder of the guides folder.
func coveringRepository(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var sections strings.Builder
	for _, section := range artifact.PartSections() {
		sections.WriteString("\n## " + section + "\n\nText.\n")
	}
	files := map[string]string{
		"internal/queue/queue.go":            "package queue\n",
		"internal/slack/slack.go":            "package slack\n",
		"docs/parts/queue-part.md":           coveringHeader("queue-part", "part", "internal/queue") + sections.String(),
		"docs/parts/slack-part.md":           coveringHeader("slack-part", "part", "internal/slack") + sections.String(),
		"docs/designs/queue-design.md":       coveringHeader("queue-design", "design", "internal/queue/queue.go") + "\nWhy.\n",
		"docs/guides/running/queue-guide.md": strings.Replace(coveringHeader("queue-guide", "guide", "internal/queue"), "supports:\n    - brief\n", "", 1) + "\nHow to run it.\n",
		"docs/guides/slack-guide.md":         strings.Replace(coveringHeader("slack-guide", "guide", "internal/slack"), "supports:\n    - brief\n", "", 1) + "\nHow to set it up.\n",
		"docs/product/brief.md":              "---\nid: brief\nkind: brief\ntitle: Brief\nstatus: active\nrevisions:\n    - action: created\n      by: product-manager\n      at: 2026-08-17T12:00:00Z\n      reason: test\n---\n\nThe brief.\n",
	}
	for relative, content := range files {
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func coveringHeader(id, kind, covers string) string {
	return "---\nid: " + id + "\nkind: " + kind + "\ntitle: " + id + "\nsupports:\n    - brief\ncovers:\n    - " + covers +
		"\nstatus: active\nrevisions:\n    - action: created\n      by: architect\n      at: 2026-12-02T12:00:00Z\n      reason: test\n---\n"
}

func coveringPipeline() Pipeline {
	return Pipeline{Config: config.Config{Product: config.Product{Specifications: config.DefaultSpecifications, Designs: config.DefaultDesigns,
		Decisions: config.DefaultDecisions, Invariants: config.DefaultInvariants}}}
}

// A run is handed the documents covering the code its item names, part
// descriptions first, then guides, then designs, and none covering code it
// does not name.
func TestARunIsHandedTheDocumentsCoveringTheCodeItsItemNames(t *testing.T) {
	t.Parallel()

	root := coveringRepository(t)
	item := beads.WorkItem{ID: "yoyodyne-1", Description: "Change internal/queue/queue.go so it waits less."}
	got := strings.Join(coveringPipeline().itemCovering(root, item), ",")
	if got != "docs/parts/queue-part.md,docs/guides/running/queue-guide.md,docs/designs/queue-design.md" {
		t.Fatalf("itemCovering() = %s", got)
	}
	if got := coveringPipeline().itemCovering(root, beads.WorkItem{ID: "yoyodyne-2", Description: "Change cmd/yoyo."}); len(got) != 0 {
		t.Fatalf("itemCovering() = %v, want none for code no document covers", got)
	}
}

// The reviewer is handed the documents covering the paths the change touches,
// the guides beside the part descriptions.
func TestTheReviewerIsHandedThePartDescriptionsCoveringTheChange(t *testing.T) {
	t.Parallel()

	root := coveringRepository(t)
	pipeline := coveringPipeline()
	pipeline.Worktrees = slackChange{}
	run := &activeRun{pipeline: pipeline, worktree: gitworktree.Worktree{Path: root}}
	if got := strings.Join(run.changeCovering(context.Background()), ","); got != "docs/parts/slack-part.md,docs/guides/slack-guide.md" {
		t.Fatalf("changeCovering() = %s", got)
	}
}

type slackChange struct {
	orchestratortest.PartialWorktreeManager
}

func (slackChange) ChangedPaths(context.Context, gitworktree.Worktree) ([]string, error) {
	return []string{"internal/slack/slack.go"}, nil
}

// A developer run touching code a contradicted document covers is told both
// passages, read from the record of document checks in the state folder.
func TestARunIsToldWhatACoveringDocumentContradicts(t *testing.T) {
	t.Parallel()

	root := coveringRepository(t)
	state := t.TempDir()
	pipeline := coveringPipeline()
	pipeline.Config.Product.ID = "yoyodyne"
	if got := pipeline.coveringContradictions(root); got != nil {
		t.Fatalf("coveringContradictions() with no state folder = %v", got)
	}
	pipeline.StateRoot = state
	record, err := doccheck.NewRecord(state, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	found := doccoverage.Contradiction{Lower: "queue-part", Upper: "queue-design", LowerPassage: "No queue.", UpperPassage: "Every run is queued.", Commit: "abc", At: at}
	if err := record.Append(doccheck.Check{ID: "document-check-1", DocumentID: "queue-design", Commit: "abc", At: at, Answer: doccoverage.AnswerUntrue,
		Contradiction: &doccheck.ContradictionQuestion{Asked: []string{"queue-part"}, Found: []doccoverage.Contradiction{found}}}); err != nil {
		t.Fatal(err)
	}
	got := pipeline.coveringContradictions(root)
	says := got["docs/parts/queue-part.md"]
	if len(got) != 1 || len(says) != 1 || !strings.Contains(says[0], `"No queue."`) || !strings.Contains(says[0], `"Every run is queued."`) {
		t.Fatalf("coveringContradictions() = %v", got)
	}
}
