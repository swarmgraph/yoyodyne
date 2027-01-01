package orchestrator

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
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

// The step that checks a change says it waits for GitHub exactly where a run
// does, whatever else the project says about pull requests and landing.
func TestTheStepsWaitForGitHubWhereARunDoes(t *testing.T) {
	t.Parallel()
	for _, enabled := range []bool{true, false} {
		for _, integration := range []domain.ApprovalMode{domain.ApprovalAutomatic, domain.ApprovalHuman} {
			for _, publishing := range []domain.ApprovalMode{domain.ApprovalAutomatic, domain.ApprovalHuman} {
				var c config.Config
				c.Approvals.Integration, c.Approvals.Publishing = integration, publishing
				c.Checks = []string{"make one", "make two"}
				c.Execution.CIChecks = config.CIChecks{Enabled: enabled, Local: []string{"make one"}, Required: []string{"suite"}}
				run := &activeRun{pipeline: Pipeline{Config: c, CIForge: struct{ CIForge }{}}}
				steps := readmodel.ReadRunSteps(c, config.Unread{}, DeliverySteps(c, ""), chat.MayGive)
				says := fmt.Sprint(slices.Concat(steps.Rows...))
				if got := strings.Contains(says, "waits for these checks on GitHub: suite."); got != run.ciFlow() {
					t.Errorf("checks on GitHub %v, integration %s, publishing %s: a run waits for them %v, and the steps say so %v", enabled, integration, publishing, run.ciFlow(), got)
				}
			}
		}
	}
}
