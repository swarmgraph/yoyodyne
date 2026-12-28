package cli

// Resolving the provider an agent named into the adapter that runs it.
//
// A backend identifier is not always one this build ships. A project may declare
// a provider of its own — which roles it serves, which tool postures it can hold
// them to, which compiled adapter launches it, which binary that adapter runs,
// and how to read what it says about rate limits, retries, and reset times — and
// an agent may name it. This is the one place that turns the name into a running
// adapter, so a declared dialect actually reads the stream rather than sitting
// in a registry nothing consults.

import (
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/adapters"
	"github.com/mason-bryant/yoyodyne/internal/backend/claudecode"
	"github.com/mason-bryant/yoyodyne/internal/backend/codex"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// providerDescriptor is what this project says about one backend: the built-in
// description for a backend this build ships, the project's own for one it
// declared, and nothing for a name neither covers. A configuration that will not
// resolve answers nothing rather than guessing, because it has already been
// refused where it was loaded.
func providerDescriptor(cfg config.Config, named domain.Backend) (backend.Descriptor, bool) {
	registry, err := cfg.ProviderRegistry()
	if err != nil {
		return backend.Descriptor{}, false
	}
	return registry.Lookup(named)
}

// providerRegistry is the set of providers this project may name, and nothing
// when the configuration will not resolve one — which is a configuration that
// has already been refused where it was loaded. A caller handed nothing falls
// back to the backends this build ships, which is what every project that
// declares no provider of its own gets anyway.
func providerRegistry(cfg config.Config) *backend.Registry {
	registry, err := cfg.ProviderRegistry()
	if err != nil {
		return nil
	}
	return registry
}

// providerExecutables are the executables every provider this project may name
// launches, which the checks are not allowed to find on their search path. The
// built-ins' defaults are named even where the configuration will not resolve,
// because a check passing on an installed provider CLI is the same mistake
// whatever the configuration says.
func providerExecutables(cfg config.Config) []string {
	executables := []string{
		adapters.Binary(backend.Descriptor{Adapter: domain.BackendClaudeCode}),
		adapters.Binary(backend.Descriptor{Adapter: domain.BackendCodex}),
	}
	registry := providerRegistry(cfg)
	for _, named := range registry.Backends() {
		descriptor, _ := registry.Lookup(named)
		if binary := adapters.Binary(descriptor); binary != "" {
			executables = append(executables, binary)
		}
	}
	return executables
}

// providerBackend builds the adapter that runs one agent's provider. A backend
// this project does not describe, or one no compiled adapter can launch, still
// yields an adapter: what refuses it is the run pipeline and the conversation,
// which say so in their own terms and before anything is claimed. Building one
// here that says nothing is what keeps this from becoming a second place that
// decides whether work may start.
//
// stateRoot is the product's state root as productStateRoot agreed it. The
// services folder every session is refused is found there, so a session other
// than a developer's is not started where it is empty, and each adapter records
// there the usage windows its invocations hear.
func providerBackend(cfg config.Config, stateRoot string, named domain.Backend, runner execution.ProcessRunner) backend.Backend {
	return providerBackendIn(cfg, stateRoot, named, runner, "")
}

// providerBackendIn is the same adapter pointed at one account's provider home.
// Which provider runs an agent is the project's decision and which login it runs
// under is this machine's, so they are separate arguments rather than one
// resolved value: an invocation that named no account runs where the machine is
// already signed in, which is what a single-account installation has always
// done.
func providerBackendIn(cfg config.Config, stateRoot string, named domain.Backend, runner execution.ProcessRunner, configDir string) backend.Backend {
	if descriptor, known := providerDescriptor(cfg, named); known {
		if provider, built := adapters.For(descriptor, named, runner, configDir); built {
			// What a role is given beside its prompt is what this project names
			// for the adapter running it, and nothing from the account's own
			// home. A relative path is read from the checkout the harness itself
			// reads, which the components set as the product's repository, never
			// from a worktree a reviewer is inspecting.
			switch adapter := provider.(type) {
			case codex.Backend:
				adapter.Context = cfg.Codex.Anchored(cfg.Product.Repository)
				adapter.ModelProvider = cfg.Codex.ModelProvider
				adapter.UsageWindows = usageWindowRecorder(cfg, stateRoot)
				adapter.StateRoot = stateRoot
				return adapter
			case claudecode.Backend:
				adapter.Context = cfg.ClaudeCode.Anchored(cfg.Product.Repository)
				adapter.UsageWindows = usageWindowRecorder(cfg, stateRoot)
				adapter.StateRoot = stateRoot
				return adapter
			}
			return provider
		}
	}
	// Nothing here describes the backend, or nothing in this build launches it.
	// The default adapter is still handed back so that this does not become a
	// second place that decides whether work may start; what refuses it is the
	// run pipeline and the conversation, which say so in their own terms and
	// before anything is claimed.
	return claudecode.Backend{Runner: runner, Provider: named, ConfigDir: configDir, StateRoot: stateRoot, Context: cfg.ClaudeCode.Anchored(cfg.Product.Repository), UsageWindows: usageWindowRecorder(cfg, stateRoot)}
}

// usageWindowRecorder is where every invocation this process makes records the
// usage windows its provider reports, as they are read: the product's
// usage-window record under the state root the caller opened through
// productStateRoot. A caller with no state root records nothing beyond the
// event log rather than refusing to run. A reading heard by an invocation that
// named no account is recorded under the account this configuration runs under.
func usageWindowRecorder(cfg config.Config, stateRoot string) backend.UsageWindowRecorder {
	if strings.TrimSpace(stateRoot) == "" {
		return nil
	}
	store, err := runstate.NewUsageWindowStore(stateRoot, cfg.Product.ID)
	if err != nil {
		return nil
	}
	account := cfg.AccountAlias()
	if account == "" {
		account = config.DefaultAccountAlias
	}
	return accountedUsageWindows{store: store, account: account}
}

type accountedUsageWindows struct {
	store   backend.UsageWindowRecorder
	account string
}

func (r accountedUsageWindows) RecordUsageWindows(readings []backend.UsageWindowReading) error {
	for index := range readings {
		if strings.TrimSpace(readings[index].Account) == "" {
			readings[index].Account = r.account
		}
	}
	return r.store.RecordUsageWindows(readings)
}

// usageWindowAccounts is every configured account under each provider that
// reports its usage windows and can run there, each of which the surfaces say
// "no reading yet" for until one arrives. Claude Code is said for every account
// but one stated to be another provider's. Codex is said for every account
// stated to be its own, and, where an agent is configured to run on Codex, for
// every account stated to be nobody's. A project that names no account runs
// under the default one.
func usageWindowAccounts(cfg config.Config) []readmodel.UsageAccount {
	aliases := cfg.AccountAliases()
	if len(aliases) == 0 {
		aliases = []string{config.DefaultAccountAlias}
	}
	codexServes := false
	for _, agent := range cfg.Agents {
		codexServes = codexServes || agent.Backend == domain.BackendCodex
	}
	accounts := make([]readmodel.UsageAccount, 0, len(aliases))
	for _, alias := range aliases {
		stated := cfg.AccountProvider(alias)
		if stated == "" || stated == domain.BackendClaudeCode {
			accounts = append(accounts, readmodel.UsageAccount{Provider: domain.BackendClaudeCode, Account: alias})
		}
		if stated == domain.BackendCodex || (stated == "" && codexServes) {
			accounts = append(accounts, readmodel.UsageAccount{Provider: domain.BackendCodex, Account: alias})
		}
	}
	return accounts
}

// providerRuns reports a backend this build can actually launch: one it ships an
// adapter for, or one the project declared that runs on one of those. It is what
// the surfaces ask before they start a run or open a conversation, so a provider
// that could never be launched is refused with its own reason rather than
// failing partway through an invocation.
func providerRuns(cfg config.Config, named domain.Backend) bool {
	descriptor, known := providerDescriptor(cfg, named)
	return known && descriptor.Runnable()
}

// developerBackendsFrom is what a continuation needs to invoke a stopped run's
// developer on the backend the run recorded rather than the one the developer
// is configured for now: the configured backend, and an adapter for any other
// the project describes and this build can launch.
func developerBackendsFrom(parts components) orchestrator.DeveloperBackends {
	cfg := parts.config
	return orchestrator.DeveloperBackends{
		Configured: agentForRole(cfg, domain.RoleDeveloper).Backend,
		Other:      recordedBackends(cfg, parts.stateRoot, parts.runner),
		Adapter: func(named domain.Backend) domain.Backend {
			if descriptor, known := providerDescriptor(cfg, named); known && descriptor.Adapter != "" {
				return descriptor.Adapter
			}
			return named
		},
		Models: parts.spend,
	}
}

// recordedBackends builds the adapter for a backend a run recorded, and
// reports false for one this project no longer describes or this build cannot
// launch.
func recordedBackends(cfg config.Config, stateRoot string, runner execution.ProcessRunner) func(domain.Backend) (backend.Backend, bool) {
	return func(named domain.Backend) (backend.Backend, bool) {
		if !providerRuns(cfg, named) {
			return nil, false
		}
		return providerBackend(cfg, stateRoot, named, runner), true
	}
}
