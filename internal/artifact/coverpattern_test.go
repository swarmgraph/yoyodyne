package artifact

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The ranking every place that asks which part covers a file reads: a file
// beats a pattern, a pattern beats a folder, a deeper folder beats a shallower
// one, and a pattern reaches only the files directly in its folder.
func TestCoverSpecificityRanksAFileThenAPatternThenFoldersByDepth(t *testing.T) {
	t.Parallel()

	file := "internal/orchestrator/mergequeue.go"
	exact := CoverSpecificity(file, file)
	pattern := CoverSpecificity("internal/orchestrator/mergequeue*.go", file)
	deep := CoverSpecificity("internal/orchestrator", file)
	shallow := CoverSpecificity("internal", file)
	if !(exact > pattern && pattern > deep && deep > shallow && shallow >= 0) {
		t.Fatalf("ranks = file %d, pattern %d, deeper folder %d, shallower folder %d", exact, pattern, deep, shallow)
	}
	for _, unmatched := range []string{"internal/orchestrator/sub/mergequeue.go", "internal/orchestrator/pipeline.go", "internal/orchestratorx/mergequeue.go"} {
		if rank := CoverSpecificity("internal/orchestrator/mergequeue*.go", unmatched); rank >= 0 {
			t.Errorf("the pattern matched %s", unmatched)
		}
	}
	if !CoverHolds("internal/orchestrator", "internal/orchestrator/mergequeue*.go") || !CoverHolds("internal/orchestrator/mergequeue*.go", file) {
		t.Fatal("CoverHolds refused an entry inside a folder or a file a pattern matches")
	}
	if CoverHolds("internal/orchestrator/mergequeue*.go", "internal/orchestrator") {
		t.Fatal("a pattern held the folder above it")
	}
}

// Only the file name may hold pattern characters, a pattern names a folder,
// and it must be a pattern path.Match can read.
func TestAPatternThatCannotBeReadIsRefused(t *testing.T) {
	t.Parallel()

	for entry, want := range map[string]string{
		"internal/orchestrator/mergequeue*.go": "",
		"internal/*/order.go":                  "pattern characters in its folder",
		"*.go":                                 "no folder",
		"internal/queue/[order*.go":            "not a pattern that can be read",
	} {
		problems := coverPathProblems([]string{entry})
		switch {
		case want == "" && len(problems) != 0:
			t.Errorf("%s refused: %v", entry, problems)
		case want != "" && (len(problems) != 1 || !strings.Contains(problems[0].Error(), want)):
			t.Errorf("%s problems = %v, want %q", entry, problems, want)
		}
	}
}

// The document write refuses a pattern that matches no file directly in its
// folder, before anybody is asked, and lets one that matches a file through.
func TestTheWriteRefusesAPatternThatMatchesNoFile(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	write(t, store, "internal/orchestrator/mergequeue.go", "package orchestrator\n")
	write(t, store, "internal/orchestrator/deep/mergequeue_x.go", "package deep\n")
	if err := store.checkCoverPatterns([]string{"internal/orchestrator", "internal/orchestrator/mergequeue*.go"}); err != nil {
		t.Fatalf("checkCoverPatterns() refused a pattern that matches a file: %v", err)
	}
	for _, unmatched := range []string{"internal/orchestrator/gone*.go", "internal/orchestrator/mergequeue_x*.go", "internal/nowhere/a*.go"} {
		err := store.CheckWrite(domain.RoleArchitect, Write{
			Action: WriteCreate, ID: "queue-design", Kind: KindDesign, Title: "Queue",
			Directory: "docs/designs", Body: "# Queue\n", Reason: "why", Covers: &[]string{unmatched},
		})
		if err == nil || !strings.Contains(err.Error(), "matches no file") {
			t.Errorf("CheckWrite(covers %s) = %v, want the pattern refused", unmatched, err)
		}
	}
}
