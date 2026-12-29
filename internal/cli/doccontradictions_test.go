package cli

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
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

// The report of two product documents that contradict each other is a warning
// for the Lead Product Manager that quotes both passages, at their longest
// too, and names the commit.
func TestAContradictionBetweenTwoProductDocumentsIsReportedToTheLeadProductManager(t *testing.T) {
	t.Parallel()

	ours, theirs := strings.Repeat("For one person. ", 37), strings.Repeat("For a whole team", 37)
	found := doccoverage.Contradiction{Lower: "goals", Upper: "brief", LowerPassage: ours, UpperPassage: theirs, Commit: "abc1234", At: time.Now(), Related: doccoverage.RelationSupports, Unmarked: true}
	reported, err := unmarkedContradictionReport("document-check-1", found, "yoyodyne", "yoyodyne", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := reported.Validate(); err != nil {
		t.Fatalf("the report is not one the record accepts: %v", err)
	}
	if reported.For != domain.RoleProductManager || reported.Severity != report.SeverityWarning || reported.Role != report.HarnessReporter || reported.RunID != "document-contradiction:document-check-1" {
		t.Fatalf("report = %+v", reported)
	}
	for _, want := range []string{strings.TrimSpace(ours), theirs, "abc1234", "goals says in its header that it supports brief", "neither is marked", "You own both"} {
		if !strings.Contains(reported.Message, want) {
			t.Errorf("the report does not say %q:\n%s", want, reported.Message)
		}
	}
}
