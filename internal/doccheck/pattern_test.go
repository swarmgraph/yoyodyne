package doccheck

import (
	"context"
	"strings"
	"testing"
)

// A document never checked is handed its covered files whole. For a pattern
// entry those are the files directly in its folder that it matches, and not
// those in folders below it or those it does not match.
func TestANeverCheckedDocumentWithAPatternIsHandedTheFilesItMatches(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	head := repo.commit(map[string]string{
		"internal/orchestrator/mergequeue.go":        "package queue\n",
		"internal/orchestrator/mergequeue_worker.go": "package worker\n",
		"internal/orchestrator/pipeline.go":          "package pipeline\n",
		"internal/orchestrator/deep/mergequeue_x.go": "package deep\n",
	})
	text, err := coveredFiles(context.Background(), repo.reader(), head, []string{"internal/orchestrator/mergequeue*.go"}, 1<<20)
	if err != nil {
		t.Fatalf("coveredFiles() error = %v", err)
	}
	for _, want := range []string{"## internal/orchestrator/mergequeue.go", "## internal/orchestrator/mergequeue_worker.go"} {
		if !strings.Contains(text, want) {
			t.Errorf("handed text lacks %s:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"pipeline.go", "deep/mergequeue_x.go"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("handed text holds %s:\n%s", unwanted, text)
		}
	}
}
