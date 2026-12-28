package backend

import (
	"context"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// SandboxCheck is what one live check of a provider's sandbox came to
// (docs/designs/live-sandbox-checks.md): what it checks, whether it passed, and
// one line saying what was tried and what came back.
type SandboxCheck struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Line   string `json:"line"`
}

// Invoker makes one invocation. Every adapter is one, and so is whatever wraps
// an adapter to meter what it spends.
type Invoker interface {
	Run(ctx context.Context, request RunRequest) (RunResult, error)
}

// SandboxCheckRequest is what an adapter's live sandbox checks are made with.
type SandboxCheckRequest struct {
	// Folder is an empty throwaway folder the caller made and removes. Every
	// repository, worktree and file the checks make is in it, but for the
	// session's scratch folder, which the checks make under the state directory
	// for RunID and remove.
	Folder string
	// Git runs the Git commands that lay out the throwaway repository. It is not
	// the adapter's own runner, which starts the provider's program whatever the
	// command names.
	Git execution.ProcessRunner
	// RunID names the sessions the checks start. It is no run's.
	RunID string
	// Model and Effort are what every session is started on.
	Model  string
	Effort string
	// AccountAlias, AccountConfigDir and AskBudget are each session's, as on a
	// RunRequest: the budget is asked before every one starts.
	AccountAlias     string
	AccountConfigDir string
	AskBudget        budget.Ask
	RedactValues     []string
	// Meter, where set, wraps the adapter the sessions are started through, so
	// what each one spends is recorded.
	Meter func(Invoker) Invoker
}
