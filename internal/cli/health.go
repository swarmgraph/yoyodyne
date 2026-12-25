package cli

// The factory's health as a manager observes it, through health.observe and
// health.follow, and as the harness hands it to every scheduled pass of the
// development manager and of the factory-flow program manager.

import (
	"context"
	"sort"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/backend/adapters"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/health"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// productHealth observes one product. The sources are built afresh for every
// observation, over the same records `yoyo status` reads, so an observation
// reads the configuration and the records as they stand when it is taken and
// never as they stood when a conversation or a session opened.
type productHealth struct {
	parts components
}

func (p productHealth) observer() health.Observer {
	observer := health.Observer{
		Product:          p.parts.config.Product.ID,
		Sources:          standingSources(p.parts.configPath),
		ProviderCommands: providerCommands(p.parts.config),
		InstallFolders:   adapters.UsualInstallFolders(),
		FolderCommands:   folderCommands(p.parts.config),
		ServicesEnabled:  len(p.parts.config.Services.EnabledServices()) > 0,
		SetupCommand:     setupLaunchAgentCommand(p.parts.configPath),
		RedactValues:     p.parts.redactValues,
	}
	// An interface holding a nil store is not nil, so the keeper is set only
	// where there is one; the observation then says it could not be kept.
	if store, err := runstate.NewHealthObservationStore(p.parts.stateRoot, p.parts.config.Product.ID); err == nil {
		observer.Keeper = store
	}
	return observer
}

func (p productHealth) Observe(ctx context.Context, caller health.Caller, runs []string) health.Observation {
	return p.observer().Observe(ctx, caller, runs)
}

func (p productHealth) Follow(id, cursor string) (health.Part, error) {
	return p.observer().Follow(id, cursor)
}

// Deliver is the observation a scheduled pass is handed.
// The development manager's pass opens with the acts the harness took on its
// own since her last completed pass (harnessActsSince).
func (p productHealth) Deliver(ctx context.Context, role domain.AgentRole, agent string) (string, *runstate.SweepHealth) {
	section, record := p.observer().Deliver(ctx, health.Caller{Role: role, Agent: agent})
	if role == domain.RoleDevelopmentManager {
		section = health.HarnessActsSection(p.harnessActsSince()) + section
	}
	return section, record
}

// harnessActListedFor bounds how far back the acts are read where she has
// never completed a pass.
const harnessActListedFor = 7 * 24 * time.Hour

// harnessActsSince is the acts the harness took on its own since the
// development manager's last completed pass. A record that cannot be read
// lists nothing rather than holding up her pass.
func (p productHealth) harnessActsSince() []runstate.HarnessActOnStop {
	parts := p.parts
	if parts.store == nil || parts.docket == nil || parts.stateRoot == "" {
		return nil
	}
	sweeps, err := runstate.NewSweepStore(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		return nil
	}
	passes, _, err := sweeps.List()
	if err != nil {
		return nil
	}
	since := runstate.LastCompletedPassEnd(passes, domain.RoleDevelopmentManager)
	if floor := time.Now().Add(-harnessActListedFor); since.Before(floor) {
		since = floor
	}
	entries, err := parts.docket.List()
	if err != nil {
		return nil
	}
	runs, err := orchestrator.HarnessActRuns(parts.store, entries, since)
	if err != nil {
		return nil
	}
	return runstate.HarnessActsSince(runs, since)
}

// providerCommands is the command every configured agent's provider launches,
// and its alternate's where it fails over to another provider, as the
// configuration resolves each: the commands a part that launches roles has to
// find on its search path.
func providerCommands(cfg config.Config) []string {
	seen := map[string]bool{}
	var commands []string
	add := func(named domain.Backend) {
		if named == "" {
			return
		}
		descriptor, found := providerDescriptor(cfg, named)
		if !found {
			descriptor = backend.Descriptor{Adapter: named}
		}
		if binary := adapters.Binary(descriptor); binary != "" && !seen[binary] {
			seen[binary] = true
			commands = append(commands, binary)
		}
	}
	for _, endpoint := range agentEndpoints(cfg) {
		add(endpoint.Provider)
		add(endpoint.AlternateProvider)
	}
	sort.Strings(commands)
	return commands
}

// folderCommands is the provider commands nothing configured a path for, which
// the adapter also looks for in the usual install folders.
func folderCommands(cfg config.Config) map[string]bool {
	folders := map[string]bool{}
	add := func(named domain.Backend) {
		if named == "" {
			return
		}
		descriptor, found := providerDescriptor(cfg, named)
		if !found {
			descriptor = backend.Descriptor{Adapter: named}
		}
		if descriptor.Binary == "" {
			if binary := adapters.Binary(descriptor); binary != "" {
				folders[binary] = true
			}
		}
	}
	for _, endpoint := range agentEndpoints(cfg) {
		add(endpoint.Provider)
		add(endpoint.AlternateProvider)
	}
	return folders
}

// conversationHealthObserver is the health hand a conversation is wired with,
// or nil where there is no state root to keep observations under, which the
// conversation refuses plainly.
func conversationHealthObserver(parts components) chat.HealthObserver {
	if parts.stateRoot == "" {
		return nil
	}
	return productHealth{parts: parts}
}
