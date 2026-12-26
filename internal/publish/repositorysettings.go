package publish

// Reading a repository's own settings off the forge: a branch's protection, the
// rulesets that apply to it, and how the repository lets changes be merged. It
// is what the harness reads before a role names the operator for a forge or
// repository setting (ownership.CheckOperatorStep), so he is never asked to
// confirm what the harness can read for itself, and what a role reads when it
// asks for the setting (the yoyodyne-forge block, internal/chat). Nothing here
// changes a setting.

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// RepositorySettings is what the forge said about one repository and one of
// its branches, at one moment. A field the forge did not show the harness's
// account is nil rather than false: "not shown" and "off" are different
// answers, and only the second is a reading.
type RepositorySettings struct {
	Forge         string
	Branch        string
	DefaultBranch string
	ReadAt        time.Time
	// BranchProtection is the older per-branch protection being on, and
	// RequiredChecks the checks it requires by name, where the forge shows them.
	BranchProtection bool
	RequiredChecks   []string
	// Rulesets are the rulesets whose rules apply to the branch, each with the
	// rules it carries there.
	Rulesets []RulesetReading
	// The repository's merge settings.
	AllowMergeCommit    *bool
	AllowSquashMerge    *bool
	AllowRebaseMerge    *bool
	AllowAutoMerge      *bool
	AllowUpdateBranch   *bool
	DeleteBranchOnMerge *bool
}

// RulesetReading is one ruleset that applies to the branch.
type RulesetReading struct {
	ID   int
	Name string
	// Enforcement is "active", "evaluate" or "disabled" where the forge said.
	Enforcement string
	// Rules are the rule types it applies to the branch, such as merge_queue
	// or pull_request, in the order the forge listed them.
	Rules []string
	// RequiredChecks are the checks its required_status_checks rule names.
	RequiredChecks []string
}

// RepositorySettingsReader is a forge adapter that can read a repository's
// settings. A question the forge did not answer is an error, never a reading.
type RepositorySettingsReader interface {
	RepositorySettings(ctx context.Context, branch string) (RepositorySettings, error)
}

var _ RepositorySettingsReader = GitHub{}

// repositorySettingsFields is what the repository read keeps: gh selects
// them before the runner bounds the output.
const repositorySettingsFields = `{default_branch, allow_merge_commit, allow_squash_merge, allow_rebase_merge, allow_auto_merge, allow_update_branch, delete_branch_on_merge}`

// RepositorySettings reads the repository's merge settings, the branch's
// per-branch protection and the checks it requires, and every ruleset that
// applies to the branch, by name. An empty branch reads the default branch.
// A ruleset whose name the forge would not give is named by its number rather
// than failing the reading, because which rules apply is the part an ask turns
// on.
func (g GitHub) RepositorySettings(ctx context.Context, branch string) (RepositorySettings, error) {
	if g.Runner == nil {
		return RepositorySettings{}, fmt.Errorf("pull request process runner is required")
	}
	var repository struct {
		DefaultBranch       string `json:"default_branch"`
		AllowMergeCommit    *bool  `json:"allow_merge_commit"`
		AllowSquashMerge    *bool  `json:"allow_squash_merge"`
		AllowRebaseMerge    *bool  `json:"allow_rebase_merge"`
		AllowAutoMerge      *bool  `json:"allow_auto_merge"`
		AllowUpdateBranch   *bool  `json:"allow_update_branch"`
		DeleteBranchOnMerge *bool  `json:"delete_branch_on_merge"`
	}
	if err := g.readJSON(ctx, "the repository's settings", &repository, "repos/{owner}/{repo}", "--jq", repositorySettingsFields); err != nil {
		return RepositorySettings{}, err
	}
	if branch == "" {
		branch = repository.DefaultBranch
	}
	if err := validateArgument("branch", branch); err != nil {
		return RepositorySettings{}, err
	}
	settings := RepositorySettings{
		Forge: "github", Branch: branch, DefaultBranch: repository.DefaultBranch, ReadAt: time.Now().UTC(),
		AllowMergeCommit: repository.AllowMergeCommit, AllowSquashMerge: repository.AllowSquashMerge,
		AllowRebaseMerge: repository.AllowRebaseMerge, AllowAutoMerge: repository.AllowAutoMerge,
		AllowUpdateBranch: repository.AllowUpdateBranch, DeleteBranchOnMerge: repository.DeleteBranchOnMerge,
	}
	// The branch's own record carries its protection flag and, for a reader of
	// the repository, the checks that protection requires; Protection explains
	// why this is read rather than the endpoint only an administrator can read.
	var reported struct {
		Protected  *bool `json:"protected"`
		Protection *struct {
			RequiredStatusChecks *struct {
				Contexts []string `json:"contexts"`
			} `json:"required_status_checks"`
		} `json:"protection"`
	}
	if err := g.readJSON(ctx, "what protects "+branch, &reported, "repos/{owner}/{repo}/branches/"+branch); err != nil {
		return RepositorySettings{}, err
	}
	if reported.Protected == nil {
		return RepositorySettings{}, fmt.Errorf("the forge's answer about %s does not say whether it is protected", branch)
	}
	settings.BranchProtection = *reported.Protected
	if settings.BranchProtection && reported.Protection != nil && reported.Protection.RequiredStatusChecks != nil {
		settings.RequiredChecks = append(settings.RequiredChecks, reported.Protection.RequiredStatusChecks.Contexts...)
	}
	var applied []struct {
		Type       string `json:"type"`
		RulesetID  int    `json:"ruleset_id"`
		Parameters *struct {
			RequiredStatusChecks []struct {
				Context string `json:"context"`
			} `json:"required_status_checks"`
		} `json:"parameters"`
	}
	if err := g.readJSON(ctx, "which rulesets apply to "+branch, &applied, "repos/{owner}/{repo}/rules/branches/"+branch); err != nil {
		return RepositorySettings{}, err
	}
	byID := map[int]*RulesetReading{}
	var order []int
	for _, rule := range applied {
		ruleset, ok := byID[rule.RulesetID]
		if !ok {
			ruleset = &RulesetReading{ID: rule.RulesetID}
			byID[rule.RulesetID] = ruleset
			order = append(order, rule.RulesetID)
		}
		ruleset.Rules = append(ruleset.Rules, rule.Type)
		if rule.Parameters != nil {
			for _, check := range rule.Parameters.RequiredStatusChecks {
				ruleset.RequiredChecks = append(ruleset.RequiredChecks, check.Context)
			}
		}
	}
	for _, id := range order {
		ruleset := byID[id]
		if id != 0 {
			var named struct {
				Name        string `json:"name"`
				Enforcement string `json:"enforcement"`
			}
			if err := g.readJSON(ctx, fmt.Sprintf("ruleset %d", id), &named, fmt.Sprintf("repos/{owner}/{repo}/rulesets/%d", id)); err == nil {
				ruleset.Name, ruleset.Enforcement = named.Name, named.Enforcement
			}
		}
		settings.Rulesets = append(settings.Rulesets, *ruleset)
	}
	return settings, nil
}

// readJSON runs one GET and decodes its answer into into.
func (g GitHub) readJSON(ctx context.Context, what string, into any, endpoint string, options ...string) error {
	result, err := g.apiQuery(ctx, "GET", endpoint, options...)
	if err != nil {
		return fmt.Errorf("ask the forge for %s: %w", what, err)
	}
	if result.Status != execution.ProcessSucceeded {
		return fmt.Errorf("ask the forge for %s: exit code %d: %s", what, result.ExitCode, g.redact(firstLine(strings.TrimSpace(result.Stderr+"\n"+result.Stdout))))
	}
	if err := json.Unmarshal([]byte(strings.TrimSpace(result.Stdout)), into); err != nil {
		return fmt.Errorf("decode the forge's answer for %s: %w", what, err)
	}
	return nil
}

// MergeQueueRequired is whether a ruleset that is enforced requires the
// forge's merge queue on the branch.
func (s RepositorySettings) MergeQueueRequired() bool {
	for _, ruleset := range s.Rulesets {
		if ruleset.Enforcement != "" && ruleset.Enforcement != "active" {
			continue
		}
		for _, rule := range ruleset.Rules {
			if rule == "merge_queue" {
				return true
			}
		}
	}
	return false
}

// Lines is the reading in ordinary words, one setting a line, as an ask to
// the operator and a role's answer show it.
func (s RepositorySettings) Lines() []string {
	branch := s.Branch
	if branch == s.DefaultBranch && branch != "" {
		branch += " (the default branch)"
	}
	var lines []string
	if s.BranchProtection {
		line := "branch protection on " + branch + ": on"
		if len(s.RequiredChecks) > 0 {
			line += ", requiring the checks " + quotedList(s.RequiredChecks)
		}
		lines = append(lines, line)
	} else {
		lines = append(lines, "branch protection on "+branch+": off")
	}
	if len(s.Rulesets) == 0 {
		lines = append(lines, "rulesets that apply to "+s.Branch+": none")
	}
	for _, ruleset := range s.Rulesets {
		name := fmt.Sprintf("ruleset %d", ruleset.ID)
		if ruleset.Name != "" {
			name = fmt.Sprintf("ruleset %q", ruleset.Name)
		}
		state := ""
		if ruleset.Enforcement != "" {
			state = " (" + ruleset.Enforcement + ")"
		}
		rules := append([]string(nil), ruleset.Rules...)
		line := fmt.Sprintf("%s%s applies to %s with the rules %s", name, state, s.Branch, strings.Join(rules, ", "))
		if len(ruleset.RequiredChecks) > 0 {
			line += ", requiring the checks " + quotedList(ruleset.RequiredChecks)
		}
		lines = append(lines, line)
	}
	if s.MergeQueueRequired() {
		lines = append(lines, "the forge's merge queue is required on "+s.Branch)
	} else {
		lines = append(lines, "the forge's merge queue is not required on "+s.Branch)
	}
	merge := []struct {
		name  string
		value *bool
	}{
		{"merge commits", s.AllowMergeCommit},
		{"squash merging", s.AllowSquashMerge},
		{"rebase merging", s.AllowRebaseMerge},
		{"auto-merge", s.AllowAutoMerge},
		{"updating a pull request's branch", s.AllowUpdateBranch},
		{"deleting a branch once merged", s.DeleteBranchOnMerge},
	}
	var allowed, refused, unseen []string
	for _, setting := range merge {
		switch {
		case setting.value == nil:
			unseen = append(unseen, setting.name)
		case *setting.value:
			allowed = append(allowed, setting.name)
		default:
			refused = append(refused, setting.name)
		}
	}
	if len(allowed) > 0 {
		lines = append(lines, "the repository allows "+strings.Join(allowed, ", "))
	}
	if len(refused) > 0 {
		lines = append(lines, "the repository does not allow "+strings.Join(refused, ", "))
	}
	if len(unseen) > 0 {
		lines = append(lines, "the forge did not show the harness's account whether it allows "+strings.Join(unseen, ", "))
	}
	return lines
}

// Says is the reading as one passage: when it was read, in the machine's local
// time with its zone named, and each setting.
func (s RepositorySettings) Says() string {
	return fmt.Sprintf("read from the forge at %s: %s", s.ReadAt.Local().Format("15:04 MST on January 2, 2006"), strings.Join(s.Lines(), "; "))
}
