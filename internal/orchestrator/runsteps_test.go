package orchestrator

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
)

// Every outcome a step can come to is said in words, and nothing else is.
func TestEveryOutcomeOfAStepHasWords(t *testing.T) {
	t.Parallel()
	for action, answers := range deliveryAnswers {
		if len(answerWordsByAction[action]) != len(answers) {
			t.Errorf("%s has %d outcomes and words for %d", action, len(answers), len(answerWordsByAction[action]))
		}
		for _, answer := range answers {
			if answerWordsByAction[action][answer] == "" {
				t.Errorf("%s has no words for %s", action, answer)
			}
		}
	}
}

// This repository's own copy of the definition can be drawn. What it may differ
// in is TestThisRepositorysDeliveryDefinitionMatchesTheBuiltIn's to hold.
func TestThisRepositorysStepsAreRead(t *testing.T) {
	t.Parallel()
	c, err := config.Load(repositoryConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	steps := DeliverySteps(c, repositoryConfigPath)
	if steps.Problem != "" || steps.Initial != deliveryClaim || len(steps.Steps) == 0 || len(steps.Ends) == 0 {
		t.Errorf("the steps are %+v", steps)
	}
}
