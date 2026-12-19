package publish

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// endpointRunner answers each gh api call by its exact endpoint, because the
// branch, its protection, and its rulesets all have paths containing
// branches/main.
type endpointRunner struct {
	answers map[string]execution.ProcessResult
	asked   []string
}

func (r *endpointRunner) Run(_ context.Context, command execution.Command, _ execution.OutputObserver) (execution.ProcessResult, error) {
	joined := strings.Join(command.Args, " ")
	r.asked = append(r.asked, joined)
	if strings.Contains(joined, "remote get-url") {
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: "https://example.invalid/acme/thing\n"}, nil
	}
	for index, arg := range command.Args {
		if arg == "GET" && index+1 < len(command.Args) {
			if answer, ok := r.answers[command.Args[index+1]]; ok {
				return answer, nil
			}
		}
	}
	return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: "unexpected call: " + joined}, nil
}

func TestUpToDateRequiredReadsRulesetsAndBranchProtection(t *testing.T) {
	t.Parallel()

	const (
		rules    = "repos/{owner}/{repo}/rules/branches/main"
		branch   = "repos/{owner}/{repo}/branches/main"
		required = "repos/{owner}/{repo}/branches/main/protection/required_status_checks"
	)
	ok := func(stdout string) execution.ProcessResult {
		return execution.ProcessResult{Status: execution.ProcessSucceeded, Stdout: stdout}
	}
	refused := func(stderr string) execution.ProcessResult {
		return execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1, Stderr: stderr}
	}
	cases := []struct {
		name    string
		answers map[string]execution.ProcessResult
		want    UpToDateRequirement
		wantErr string
	}{
		{
			name:    "a ruleset requiring checks with the strict policy",
			answers: map[string]execution.ProcessResult{rules: ok(`[{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":true}}]`)},
			want:    UpToDateRequirement{Required: true, By: "ruleset"},
		},
		{
			name: "a ruleset requiring checks without it, and no branch protection",
			answers: map[string]execution.ProcessResult{
				rules:  ok(`[{"type":"required_status_checks","parameters":{"strict_required_status_checks_policy":false}}]`),
				branch: ok(`{"name":"main","protected":false}`),
			},
		},
		{
			name: "branch protection with strict checks",
			answers: map[string]execution.ProcessResult{
				rules: ok(`[]`), branch: ok(`{"name":"main","protected":true}`), required: ok(`{"strict":true,"contexts":["test"]}`),
			},
			want: UpToDateRequirement{Required: true, By: "branch protection"},
		},
		{
			name: "branch protection whose checks need not be up to date",
			answers: map[string]execution.ProcessResult{
				rules: ok(`[]`), branch: ok(`{"name":"main","protected":true}`), required: ok(`{"strict":false,"contexts":["test"]}`),
			},
		},
		{
			name: "branch protection requiring no checks at all",
			answers: map[string]execution.ProcessResult{
				rules: ok(`[]`), branch: ok(`{"name":"main","protected":true}`), required: refused("gh: Required status checks not enabled (HTTP 404)\n"),
			},
		},
		{
			name: "branch protection the account cannot read",
			answers: map[string]execution.ProcessResult{
				rules: ok(`[]`), branch: ok(`{"name":"main","protected":true}`), required: refused("gh: Not Found (HTTP 404)\n"),
			},
			wantErr: "administrator rights",
		},
		{
			name:    "rulesets GitHub would not list",
			answers: map[string]execution.ProcessResult{rules: refused("gh: Server Error (HTTP 502)\n")},
			wantErr: "HTTP 502",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runner := &endpointRunner{answers: tc.answers}
			got, err := (GitHub{Runner: runner}).UpToDateRequired(context.Background(), "main")
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("UpToDateRequired() = %#v, %v; want an error naming %q", got, err, tc.wantErr)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("UpToDateRequired() = %#v, %v; want %#v", got, err, tc.want)
			}
			for _, asked := range runner.asked {
				if strings.Contains(asked, "--method PUT") || strings.Contains(asked, "--method PATCH") || strings.Contains(asked, "--method POST") || strings.Contains(asked, "--method DELETE") {
					t.Fatalf("a setting was changed: %s", asked)
				}
			}
		})
	}
}
