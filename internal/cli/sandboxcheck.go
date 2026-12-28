package cli

// The live checks of the installed provider's sandbox, as the supervisor's
// maintenance pass takes them (internal/maintain, sandboxchecks.go): which
// provider is checked, on which account and model, and how each call asks the
// budget and is metered.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maintain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/spend"
)

// sandboxCheckEffort is the lowest effort Claude Code takes.
const sandboxCheckEffort = "low"

// openSandboxProvider reads the configuration as it is at each pass, so an
// account or a model changed since the supervisor started is the one used.
func openSandboxProvider(configPath string, runner execution.ProcessRunner) maintain.OpenSandboxProvider {
	return func() (maintain.SandboxProvider, string, error) {
		parts, err := buildComponents(configPath)
		if err != nil {
			return maintain.SandboxProvider{}, "", err
		}
		return sandboxProvider(parts, runner)
	}
}

// sandboxProvider is the provider the checks are taken on, or why there is
// none. Claude Code's checks are the only ones there are, so an agent on it is
// looked for, the developer first.
func sandboxProvider(parts components, runner execution.ProcessRunner) (maintain.SandboxProvider, string, error) {
	cfg := parts.config
	name := sandboxCheckAgent(cfg)
	if name == "" {
		return maintain.SandboxProvider{}, "no agent of this project runs on Claude Code, the one provider the live sandbox checks are written for", nil
	}
	provider := cfg.Agents[name].Backend
	model, named := cfg.Execution.ModelOfKind(provider, config.ModelKindLightest)
	if !named {
		return maintain.SandboxProvider{}, fmt.Sprintf("%s names no lightest model in execution.model_kinds, so its sandbox is not checked", provider), nil
	}
	account, err := cfg.AgentAccountEndpoint(parts.stateRoot, name)
	if err != nil {
		return maintain.SandboxProvider{}, "", err
	}
	adapter, ok := providerBackendIn(cfg, parts.stateRoot, provider, runner, account.Directory).(claudecode.Backend)
	if !ok {
		return maintain.SandboxProvider{}, "", fmt.Errorf("%s is not run by the Claude Code adapter", provider)
	}
	ask := sandboxCheckBudget(cfg, parts.holds)
	runID := sandboxCheckRunID(cfg.Product.ID)
	redactor := execution.NewRedactor(parts.redactValues...).WithSecretShapes()
	return maintain.SandboxProvider{
		Provider: provider,
		Version: func(ctx context.Context) (string, string, error) {
			found, err := adapter.CheckAvailability(ctx)
			// Whether it is signed in is asked after the version, and is the
			// checks' own finding, so a version already read stands.
			if err != nil && found.Version == "" {
				return "", "", err
			}
			if !found.Installed {
				return "", found.Missing, nil
			}
			return found.Version, "", nil
		},
		Refused: func() string { return ask(account.Alias).For(account.Alias) },
		Check: func(ctx context.Context, folder string) ([]backend.SandboxCheck, error) {
			taken, err := adapter.SandboxChecks(ctx, backend.SandboxCheckRequest{
				Folder: folder, Git: runner, RunID: runID, Model: model, Effort: sandboxCheckEffort,
				AccountAlias: account.Alias, AccountConfigDir: account.Directory, AskBudget: ask, RedactValues: parts.redactValues,
				Meter: func(invoker backend.Invoker) backend.Invoker {
					return sandboxCheckLimits{parts: parts, invoker: spend.Metered{
						Provider: invoker,
						Log:      parts.spend,
						ToolUse:  parts.toolUse(),
						Attribution: spend.Attribution{
							ProductID:      cfg.Product.ID,
							Phase:          runstate.SpendPhaseSandboxCheck,
							AccountAlias:   account.Alias,
							ConfigRevision: cfg.Revision(),
							Backend:        provider,
							SandboxCheckID: runID,
							Billing:        cfg.AccountBilling(account.Alias),
						},
					}}
				},
			})
			// A line quotes what a session said, and is published on the pass's
			// record and in a report.
			for index := range taken {
				taken[index].Line = redactor.Redact(taken[index].Line)
			}
			return taken, err
		},
	}, "", nil
}

// sandboxCheckLimits records an exhausted usage limit one of the checks met,
// where every process outside a run records one. The round takes no reading, and
// the step tries again later.
type sandboxCheckLimits struct {
	parts   components
	invoker backend.Invoker
}

func (l sandboxCheckLimits) Run(ctx context.Context, request backend.RunRequest) (backend.RunResult, error) {
	result, err := l.invoker.Run(ctx, request)
	limit := result.UsageLimit
	if limit == nil || (err == nil && !result.IsError) || l.parts.usageLimits == nil {
		return result, err
	}
	refusal := runstate.UsageLimitExhaustion{
		SchemaVersion: runstate.UsageLimitSchemaVersion,
		ProductID:     l.parts.config.Product.ID,
		At:            time.Now().UTC(),
		Waiting:       "the live checks of the provider's sandbox",
		Kind:          limit.Kind,
		AccountAlias:  request.AccountAlias,
		Model:         request.Model,
	}
	if !limit.ResetsAt.IsZero() {
		resets := limit.ResetsAt.UTC()
		refusal.ResetsAt = &resets
	}
	if recordErr := l.parts.usageLimits.Record(refusal); recordErr != nil {
		err = errors.Join(err, fmt.Errorf("record the provider's refusal: %w", recordErr))
	}
	return result, err
}

// sandboxCheckAgent is the agent whose provider, account and login the checks
// use: a developer on Claude Code where there is one, then any other agent on
// it, by name.
func sandboxCheckAgent(cfg config.Config) string {
	var names []string
	for name, agent := range cfg.Agents {
		if descriptor, known := providerDescriptor(cfg, agent.Backend); known && descriptor.Adapter == domain.BackendClaudeCode {
			names = append(names, name)
		}
	}
	sort.Slice(names, func(i, j int) bool {
		first, second := cfg.Agents[names[i]].Role == domain.RoleDeveloper, cfg.Agents[names[j]].Role == domain.RoleDeveloper
		if first != second {
			return first
		}
		return names[i] < names[j]
	})
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

// sandboxCheckBudget is how each call asks whether it may be made: the
// operator's pause as it stands at that moment, and the account's budget. A
// pause that cannot be read refuses the call.
func sandboxCheckBudget(cfg config.Config, holds *runstate.OperatorHoldStore) budget.Ask {
	return func(account string) budget.Permission {
		hold, held, err := holds.Held()
		limits := budget.Limits{Account: cfg.AccountBudget(account), Pause: budget.Pause{Held: held || err != nil}}
		if held {
			limits.Pause.Since = hold.HeldAt.Local()
		}
		return budget.Decide(budget.Spent{}, limits).Permission
	}
}

// sandboxCheckRunID names the product's checks, the same every time, so a
// scratch folder left by a supervisor that was killed is the next round's to
// clear. It is no run's identifier.
func sandboxCheckRunID(product domain.ProductID) string {
	sum := sha256.Sum256([]byte("sandbox checks\x00" + string(product)))
	return "run-" + hex.EncodeToString(sum[:16])
}
