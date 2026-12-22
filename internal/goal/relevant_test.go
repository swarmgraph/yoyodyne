package goal

import (
	"slices"
	"strings"
	"testing"
)

func TestRelevantGoalsResolveLikeTheServedGoal(t *testing.T) {
	set := setWithGoals(t, "Keep the work traceable.", "Use ordinary words.")
	got, err := set.ResolveRelevant([]string{"keep the work traceable", "Use ordinary words."})
	if err != nil || !slices.Equal(got, []string{"Keep the work traceable.", "Use ordinary words."}) {
		t.Fatalf("resolved = %q, %v", got, err)
	}
	for _, invalid := range [][]string{{"Unknown goal."}, {""}, {"two\nlines"}, make([]string, MaxRelevantGoals+1)} {
		if _, err := set.ResolveRelevant(invalid); err == nil {
			t.Fatalf("accepted %q", invalid)
		}
	}
	untouched, err := set.ResolveRelevant(nil)
	if err != nil || untouched != nil {
		t.Fatalf("omitted list = %v, %v", untouched, err)
	}
	cleared, err := set.ResolveRelevant([]string{})
	if err != nil || cleared == nil || len(cleared) != 0 {
		t.Fatalf("clear = %v, %v", cleared, err)
	}
}

func TestALongGoalWithAnIdentityIsListedAsRelevantByThatIdentity(t *testing.T) {
	set := setWithGoals(t, "[director] "+directorGoal, "[plain-language] Use ordinary words.")
	got, err := set.ResolveRelevant([]string{"[director]", "[plain-language]"})
	if err != nil || !slices.Equal(got, []string{"[director]", "[plain-language] Use ordinary words."}) {
		t.Fatalf("resolved = %q, %v", got, err)
	}
	// What is stored is checked again when the tracker writes it; the full words
	// of the director goal would have the whole list refused there.
	if err := ValidateRelevant(got); err != nil {
		t.Fatalf("the resolved list is refused where it is written: %v", err)
	}
	if described := set.DescribeRelevant(got); !strings.Contains(described, "[director] One person can run") {
		t.Fatalf("described = %q", described)
	}
}
