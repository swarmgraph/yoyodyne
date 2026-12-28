package doccoverage

import (
	"context"
	"strings"
	"testing"
	"time"
)

// A pattern entry covers the files directly in its folder that it matches,
// and no others: not a file in a folder below, and not one it does not match.
func TestAPatternCoversOnlyTheMatchingFilesDirectlyInItsFolder(t *testing.T) {
	t.Parallel()

	documents := []Document{{ID: "queue-part", Kind: kindPart, Covers: []string{"internal/orchestrator/mergequeue*.go"}}}
	for file, want := range map[string]bool{
		"internal/orchestrator/mergequeue.go":         true,
		"internal/orchestrator/mergequeue_worker.go":  true,
		"internal/orchestrator/pipeline.go":           false,
		"internal/orchestrator/sub/mergequeue_x.go":   false,
		"internal/orchestratorx/mergequeue.go":        false,
		"internal/orchestrator/mergequeue_worker.txt": false,
	} {
		if got := len(Covering(documents, file)) == 1; got != want {
			t.Errorf("Covering(%s) = %v, want %v", file, got, want)
		}
		if got := len(Uncovered(documents, []string{file}, nil, nil)) == 0; got != want {
			t.Errorf("Uncovered(%s) covered = %v, want %v", file, got, want)
		}
	}
}

// The upkeep map (Covering), yoyo document covers (which prints Covering) and
// the documents handed to a run (ForPaths) name the same part description for
// the same file: the one whose entry is most specific. None of these parts sits
// under another, so ForPaths adds none above it. Other kinds are listed
// whenever they cover the file.
func TestEveryPlaceNamesTheMostSpecificPartForAFile(t *testing.T) {
	t.Parallel()

	documents := []Document{
		{ID: "runs-part", Kind: kindPart, Covers: []string{"internal/orchestrator"}},
		{ID: "queue-part", Kind: kindPart, Covers: []string{"internal/orchestrator/mergequeue*.go"}},
		{ID: "worker-part", Kind: kindPart, Covers: []string{"internal/orchestrator/mergequeue_worker.go"}},
		{ID: "top-part", Kind: kindPart, Covers: []string{"internal"}},
		{ID: "queue-design", Kind: "design", Covers: []string{"internal/orchestrator"}},
	}
	cases := map[string]string{
		"internal/orchestrator/mergequeue_worker.go": "worker-part",
		"internal/orchestrator/mergequeue.go":        "queue-part",
		"internal/orchestrator/pipeline.go":          "runs-part",
		"internal/chat/chat.go":                      "top-part",
	}
	for file, want := range cases {
		if got := ids(CoveringParts(documents, file)); got != want {
			t.Errorf("CoveringParts(%s) = %s, want %s", file, got, want)
		}
		var parts []string
		for _, document := range ForPaths(documents, []string{file}) {
			if document.Kind == kindPart {
				parts = append(parts, document.ID)
			}
		}
		if got := strings.Join(parts, ","); got != want {
			t.Errorf("ForPaths(%s) parts = %s, want %s", file, got, want)
		}
	}
	if got := ids(Covering(documents, "internal/orchestrator/mergequeue.go")); got != "queue-part,queue-design" {
		t.Fatalf("Covering = %s, want the part and the design that covers the folder", got)
	}
	// A whole folder an item names is handed every part inside it, and of the
	// parts holding the folder only the most specific: runs-part names it, so
	// top-part, which names the folder above, is not handed.
	if got := ids(ForPaths(documents, []string{"internal/orchestrator"})); got != "runs-part,queue-part,worker-part,queue-design" {
		t.Fatalf("ForPaths(folder) = %s", got)
	}
}

// Two equally specific entries both name the file; the tree check refuses that.
func TestEquallySpecificPartsAreBothNamed(t *testing.T) {
	t.Parallel()

	documents := []Document{
		{ID: "a", Kind: kindPart, Covers: []string{"internal/queue/*.go"}},
		{ID: "b", Kind: kindPart, Covers: []string{"internal/queue/order*.go"}},
	}
	if got := ids(CoveringParts(documents, "internal/queue/order.go")); got != "a,b" {
		t.Fatalf("CoveringParts = %s", got)
	}
}

// The header check counts a pattern as naming something only where the commit
// holds a file directly in its folder that it matches, and the diff of a
// pattern reaches no folder below it.
func TestHeadersAndDiffsReadAPattern(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n", "internal/queue/deep/order_x.go": "one\n"})
	head := repo.commit(day.Add(time.Hour), map[string]string{"internal/queue/order.go": "two\n", "internal/queue/deep/order_x.go": "two\n"})
	documents := []Document{
		{ID: "good", Path: "docs/designs/good.md", Covers: []string{"internal/queue/order*.go"}, CheckedAt: base},
		{ID: "missing", Path: "docs/designs/missing.md", Covers: []string{"internal/queue/gone*.go"}, CheckedAt: base},
		{ID: "below", Path: "docs/designs/below.md", Covers: []string{"internal/queue/order_x*.go"}, CheckedAt: base},
	}
	problems, err := CheckHeaders(context.Background(), repo.reader(), documents, head)
	if err != nil {
		t.Fatalf("CheckHeaders() error = %v", err)
	}
	var got []string
	for _, problem := range problems {
		got = append(got, problem.ID)
	}
	if strings.Join(got, ",") != "missing,below" {
		t.Fatalf("problems = %v", problems)
	}
	diff, err := repo.reader().Diff(context.Background(), head, []string{"internal/queue/*.go"})
	if err != nil {
		t.Fatalf("Diff() error = %v", err)
	}
	if !strings.Contains(diff, "internal/queue/order.go") || strings.Contains(diff, "deep/order_x.go") {
		t.Fatalf("diff = %s", diff)
	}
}

// The list of documents behind the code reads a pattern as it covers: a change
// to a matching file in a folder below does not mark the document behind, and
// a change to a matching file directly in its folder does.
func TestChangesSinceReadsAPatternOnlyInItsFolder(t *testing.T) {
	t.Parallel()

	repo := newRepository(t)
	base := repo.commit(day, map[string]string{"internal/queue/order.go": "one\n", "internal/queue/deep/order_x.go": "one\n"})
	below := repo.commit(day.Add(time.Hour), map[string]string{"internal/queue/deep/order_x.go": "two\n"})
	pattern := []string{"internal/queue/*.go"}
	changes, err := repo.reader().ChangesSince(context.Background(), base, below, pattern)
	if err != nil {
		t.Fatalf("ChangesSince() error = %v", err)
	}
	if len(changes) != 0 {
		t.Fatalf("a change in a folder below counted: %v", changes)
	}
	direct := repo.commit(day.Add(2*time.Hour), map[string]string{"internal/queue/order.go": "two\n"})
	changes, err = repo.reader().ChangesSince(context.Background(), base, direct, pattern)
	if err != nil {
		t.Fatalf("ChangesSince() error = %v", err)
	}
	if len(changes) != 1 {
		t.Fatalf("changes = %v, want the one change to a matching file in the folder", changes)
	}
}
