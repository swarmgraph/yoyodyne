package config

import (
	"fmt"
	"math"
)

// Documents is how the harness keeps the project's documents true of the code
// they cover (docs/designs/design-document-upkeep.md, section 5).
type Documents struct {
	// UpkeepWeeklyBudget is the most, in dollars, the harness spends on keeping
	// documents true of the code in one week: the quick check after each
	// landing and the scheduled document pass together, by provider reported
	// cost. Nil leaves it at a tenth of the previous week's known provider
	// spend, and unlimited in a project's first recorded week
	// (internal/doccheck.WeekBudget). Zero spends nothing on upkeep.
	UpkeepWeeklyBudget *float64 `yaml:"upkeep_weekly_budget,omitempty" json:"upkeep_weekly_budget,omitempty"`
}

// documentsDocument is the documents section as a layer writes it.
type documentsDocument struct {
	UpkeepWeeklyBudget *float64 `yaml:"upkeep_weekly_budget"`
}

func documentsProblems(documents Documents) []string {
	if budget := documents.UpkeepWeeklyBudget; budget != nil && (math.IsNaN(*budget) || math.IsInf(*budget, 0) || *budget < 0) {
		return []string{fmt.Sprintf("documents.upkeep_weekly_budget %v must be a number of dollars, zero or more", *budget)}
	}
	return nil
}
