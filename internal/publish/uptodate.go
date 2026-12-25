package publish

// Whether a branch's protection requires a pull request to be up to date with
// it before GitHub merges it ("When main moves after a candidate was sent to
// GitHub" in docs/designs/merge-queue-landing-through-github.md). The harness
// reads `main` and asks for a merge straight after, and only this setting
// closes the moment between the two, so yoyo doctor reports it missing. It is
// a repository setting only a person changes; nothing here changes it.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// UpToDateRequirement is what GitHub says about a branch requiring a pull
// request to be up to date with it before merging. By names the mechanism
// that requires it, "ruleset" or "branch protection", and is empty where
// nothing does.
type UpToDateRequirement struct {
	Required bool
	By       string
}

// UpToDateRequired reads whether the branch requires a pull request to be up
// to date before it is merged, both ways GitHub can require it: a ruleset's
// required status checks rule with its strict policy, and the older per-branch
// protection's strict required status checks. A question GitHub does not
// answer is an error, never "not required".
func (g GitHub) UpToDateRequired(ctx context.Context, branch string) (UpToDateRequirement, error) {
	if err := validateArgument("branch", branch); err != nil {
		return UpToDateRequirement{}, err
	}
	rules, err := g.api(ctx, "repos/{owner}/{repo}/rules/branches/"+branch)
	if err != nil {
		return UpToDateRequirement{}, fmt.Errorf("ask GitHub which rulesets apply to %s: %w", branch, err)
	}
	if rules.Status != execution.ProcessSucceeded {
		return UpToDateRequirement{}, fmt.Errorf("ask GitHub which rulesets apply to %s: %s",
			branch, execution.DescribeEnding(rules, nil, g.redact(firstLine(strings.TrimSpace(rules.Stderr)))))
	}
	var applied []struct {
		Type       string `json:"type"`
		Parameters struct {
			Strict bool `json:"strict_required_status_checks_policy"`
		} `json:"parameters"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(rules.Stdout)), &applied); err != nil {
		return UpToDateRequirement{}, fmt.Errorf("decode the rulesets that apply to %s: %w", branch, err)
	}
	for _, rule := range applied {
		if rule.Type == "required_status_checks" && rule.Parameters.Strict {
			return UpToDateRequirement{Required: true, By: "ruleset"}, nil
		}
	}
	protection, err := g.Protection(ctx, branch)
	if err != nil {
		return UpToDateRequirement{}, err
	}
	if protection.By != "branch protection" {
		return UpToDateRequirement{}, nil
	}
	checks, err := g.api(ctx, "repos/{owner}/{repo}/branches/"+branch+"/protection/required_status_checks")
	if err != nil {
		return UpToDateRequirement{}, fmt.Errorf("ask GitHub which status checks %s requires: %w", branch, err)
	}
	if checks.Status != execution.ProcessSucceeded {
		said := strings.TrimSpace(checks.Stderr + "\n" + checks.Stdout)
		// GitHub answers a protected branch with no required status checks this
		// way, which is an answer: nothing requires it to be up to date.
		if strings.Contains(said, "Required status checks not enabled") {
			return UpToDateRequirement{}, nil
		}
		return UpToDateRequirement{}, fmt.Errorf("ask GitHub which status checks %s requires (reading branch protection needs administrator rights on the repository): %s",
			branch, execution.DescribeEnding(checks, nil, g.redact(firstLine(said))))
	}
	var required struct {
		Strict *bool `json:"strict"`
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(checks.Stdout)), &required); err != nil {
		return UpToDateRequirement{}, fmt.Errorf("decode the status checks %s requires: %w", branch, err)
	}
	if required.Strict == nil {
		return UpToDateRequirement{}, fmt.Errorf("GitHub's answer about the status checks %s requires does not say whether it must be up to date", branch)
	}
	if *required.Strict {
		return UpToDateRequirement{Required: true, By: "branch protection"}, nil
	}
	return UpToDateRequirement{}, nil
}
