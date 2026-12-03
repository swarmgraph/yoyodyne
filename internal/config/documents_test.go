package config

import (
	"strings"
	"testing"
)

// The weekly budget for document upkeep is read from the project file, left
// unset where the project names none, and refused where it is not a number of
// dollars zero or more.
func TestDocumentUpkeepWeeklyBudgetIsReadAndMustNotBeNegative(t *testing.T) {
	t.Parallel()

	named := loadProject(t, minimalProjectConfig+"documents:\n  upkeep_weekly_budget: 42.5\n", nil)
	if got := named.Config.Documents.UpkeepWeeklyBudget; got == nil || *got != 42.5 {
		t.Fatalf("upkeep weekly budget = %v, want 42.5", got)
	}
	if origin := named.Origins["documents.upkeep_weekly_budget"]; origin == OriginDefault || origin == "" {
		t.Errorf("upkeep weekly budget origin = %q, want the project file", origin)
	}
	if unset := loadProject(t, minimalProjectConfig, nil).Config.Documents.UpkeepWeeklyBudget; unset != nil {
		t.Fatalf("upkeep weekly budget = %v, want none for a project that named none", *unset)
	}
	zero := loadProject(t, minimalProjectConfig+"documents:\n  upkeep_weekly_budget: 0\n", nil)
	if got := zero.Config.Documents.UpkeepWeeklyBudget; got == nil || *got != 0 {
		t.Fatalf("upkeep weekly budget = %v, want zero kept as zero", got)
	}
	_, err := loadProjectError(t, minimalProjectConfig+"documents:\n  upkeep_weekly_budget: -1\n", nil)
	if err == nil || !strings.Contains(err.Error(), "documents.upkeep_weekly_budget") {
		t.Fatalf("LoadResolved() with a negative budget error = %v", err)
	}
}
