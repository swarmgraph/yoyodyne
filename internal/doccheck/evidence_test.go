package doccheck

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func lendingEvidence() artifact.Artifact {
	return artifact.Artifact{ID: "lending", Evidence: []artifact.EvidenceEntry{
		{Name: "reads well", Passage: "p1.1", Kind: artifact.EvidenceJudgment, Names: "Whether it reads well"},
		{Name: "forge length", Passage: "p1.1", Kind: artifact.EvidenceOutside, Names: "The forge's setting", Reader: domain.RoleArchitect},
	}}
}

// A judgment and an observation are kept beside the document checks, oldest
// first, each a line that the checks' own reading passes over.
func TestJudgmentsAndObservationsAreKeptBesideTheChecks(t *testing.T) {
	t.Parallel()

	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	observed, err := ResultFor(lendingEvidence(), "forge length", artifact.EvidenceOutside, false, "it says a month")
	if err != nil {
		t.Fatal(err)
	}
	observed.At, observed.Role, observed.Read = at.Add(time.Hour), domain.RoleArchitect, "t3.1"
	judged, err := ResultFor(lendingEvidence(), " reads well ", artifact.EvidenceJudgment, true, "  plain enough ")
	if err != nil {
		t.Fatal(err)
	}
	judged.At, judged.Person = at, "mason"
	for _, result := range []EvidenceResult{observed, judged, judged} {
		if err := record.AppendEvidence(result); err != nil {
			t.Fatal(err)
		}
	}
	results, err := record.EvidenceResults()
	if err != nil || len(results) != 3 {
		t.Fatalf("%+v, %v; want a judgment given twice kept twice", results, err)
	}
	if first := results[0]; first.Entry != "reads well" || first.Words != "plain enough" || !first.Held || first.SchemaVersion != 3 || first.Of.Names != "Whether it reads well" {
		t.Errorf("the judgment is %+v", first)
	}
	if last := results[2]; last.Held || last.Read != "t3.1" || last.Role != domain.RoleArchitect {
		t.Errorf("the observation is %+v", last)
	}
	if checks, err := record.List(); err != nil || len(checks) != 0 {
		t.Errorf("read as document checks: %+v, %v", checks, err)
	}
}

func TestAResultIsRefusedWhereTheEntryDoesNotTakeIt(t *testing.T) {
	t.Parallel()

	for _, each := range []struct {
		name  string
		kind  artifact.EvidenceKind
		words string
		says  string
	}{
		{"reads badly", artifact.EvidenceJudgment, "x", `names no evidence called "reads badly"`},
		{"forge length", artifact.EvidenceJudgment, "x", `is evidence of kind "outside"`},
		{"reads well", artifact.EvidenceJudgment, " ", "say in words"},
		{"reads well", artifact.EvidenceJudgment, strings.Repeat("x", artifact.MaxReasonBytes+1), "limit is 1024"},
	} {
		if _, err := ResultFor(lendingEvidence(), each.name, each.kind, true, each.words); !errors.Is(err, ErrNoResult) || !strings.Contains(err.Error(), each.says) {
			t.Errorf("%s as a %s: %v, want %q", each.name, each.kind, err, each.says)
		}
	}
	record, err := NewRecord(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	noRead, err := ResultFor(lendingEvidence(), "forge length", artifact.EvidenceOutside, true, "x")
	if err != nil {
		t.Fatal(err)
	}
	noRead.At, noRead.Role = at, domain.RoleArchitect
	if err := record.AppendEvidence(noRead); err == nil {
		t.Error("an observation resting on no read was kept")
	}
}
