package cli

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// The line at the top of every turn counts an invariant a contradiction marks,
// as the document map that `yoyo status` and the dashboard read does.
func TestTheLineAtTheTopOfATurnCountsAMarkedInvariant(t *testing.T) {
	configPath := writeConfig(t, withOwnProduct(validConfig, "marked-invariant"))
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	writeArtifact(t, project, "docs/designs/lending.md", artifactDocument("lending", "design", "Lending", nil)+"\nA tool may be lent twice.\n")
	if _, stderr, code := runCLI(t, "invariant", "create", "--config", configPath,
		"--title", "A tool is lent once", "--statement", "A tool is lent once.", "--rationale", "Two borrowers would each expect it.",
		"--established-by", "lending", "--reason", "the lending design", "lent-once"); code != 0 {
		t.Fatalf("invariant create code = %d, stderr = %q", code, stderr)
	}
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		t.Fatal(err)
	}
	stateRoot := t.TempDir()
	record, err := doccheck.NewRecord(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Hour)
	if err := record.Append(doccheck.Check{ID: "document-check-1", DocumentID: "lending", Commit: "abc1234", At: later, Answer: doccoverage.AnswerUntrue,
		Contradiction: &doccheck.ContradictionQuestion{Asked: []string{"lent-once"}, Found: []doccoverage.Contradiction{{
			Lower: "lent-once", Upper: "lending", LowerPassage: "A tool is lent once.", UpperPassage: "A tool may be lent twice.", Commit: "abc1234", At: later, Related: doccoverage.RelationLinkedBy}}}}); err != nil {
		t.Fatal(err)
	}
	found, err := conversationContradictions(project, resolved.Config.Product, stateRoot)()
	if err != nil {
		t.Fatal(err)
	}
	if len(found) != 1 || found[0].Document.ID != "lent-once" || found[0].Document.Kind != doccoverage.KindInvariant {
		t.Fatalf("contradicted = %+v; want the invariant counted", found)
	}
}
