package cli

// The scheduled document pass (internal/doccheck, upkeep.go) as the supervisor
// hosts it, and the week's budget for document upkeep that it and the quick
// check after each landing spend against.

import (
	"errors"
	"fmt"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// upkeepBudget reads the week's budget for document upkeep from the spend log,
// in the week the weekly cost figures count.
func upkeepBudget(spend *runstate.SpendStore, documents config.Documents) func() (doccheck.Budget, error) {
	return func() (doccheck.Budget, error) {
		if spend == nil {
			return doccheck.Budget{}, errors.New("no spend log is open to count document upkeep against")
		}
		lines, err := spend.List()
		if err != nil {
			return doccheck.Budget{}, fmt.Errorf("read the spend log: %w", err)
		}
		return doccheck.WeekBudget(lines, documents.UpkeepWeeklyBudget, time.Now(), readmodel.DeliveryZone()), nil
	}
}

// statusUpkeepBudget is upkeepBudget for a reader with only the configuration,
// such as `yoyo status`.
func statusUpkeepBudget(resolved config.Resolved) func() (doccheck.Budget, error) {
	return func() (doccheck.Budget, error) {
		stateRoot, err := productStateRoot(resolved)
		if err != nil {
			return doccheck.Budget{}, err
		}
		spend, err := runstate.NewSpendStore(stateRoot, resolved.Config.Product.ID)
		if err != nil {
			return doccheck.Budget{}, err
		}
		return upkeepBudget(spend, resolved.Config.Documents)()
	}
}

// documentUpkeep is the resident that makes the scheduled document pass once a
// day, or false for a supervisor with no process runner.
func (p *product) documentUpkeep(log func(format string, args ...any)) (*doccheck.PassWatch, bool) {
	if p.runner == nil {
		return nil, false
	}
	configPath := p.resolved.Path
	record, err := doccheck.NewRecord(p.stateRoot, p.resolved.Config.Product.ID)
	if err != nil {
		return nil, false
	}
	return &doccheck.PassWatch{
		Record: record,
		Pass:   func() (doccheck.UpkeepPass, error) { return documentUpkeepPass(configPath) },
		Log:    log,
	}, true
}

// documentUpkeepPass builds the pass from the configuration and documents as
// they are now. It runs on the standard model of the architect's provider, the
// one execution.model_kinds names cheaper, never the strongest; a provider that
// names none makes no pass.
func documentUpkeepPass(configPath string) (doccheck.UpkeepPass, error) {
	parts, err := buildComponents(configPath)
	if err != nil {
		return doccheck.UpkeepPass{}, err
	}
	cfg := parts.config
	name := agentNameForRole(cfg, domain.RoleArchitect)
	architect, ok := cfg.Agents[name]
	if !ok {
		return doccheck.UpkeepPass{}, errors.New("no agent is configured for the architect, whose provider the document pass runs on")
	}
	model, named := cfg.Execution.ModelOfKind(architect.Backend, config.ModelKindCheaper)
	if !named {
		return doccheck.UpkeepPass{}, fmt.Errorf("the architect's provider %s names no cheaper model in execution.model_kinds, so no document pass is made", architect.Backend)
	}
	account, err := cfg.AgentAccountEndpoint(parts.stateRoot, name)
	if err != nil {
		return doccheck.UpkeepPass{}, err
	}
	record, err := doccheck.NewRecord(parts.stateRoot, cfg.Product.ID)
	if err != nil {
		return doccheck.UpkeepPass{}, err
	}
	loaded, err := loadDocumentMap(configPath)
	if err != nil {
		return doccheck.UpkeepPass{}, err
	}
	return doccheck.UpkeepPass{
		Git:       loaded.git,
		Documents: func() ([]doccoverage.Document, error) { return loaded.documents, nil },
		Asker:     documentAsker{parts: parts, agent: name, model: model, account: account, backend: architect.Backend},
		Record:    record,
		Budget:    upkeepBudget(parts.spend, cfg.Documents),
		MayStart:  documentCheckMayStart(parts),
		Scope:     documentCheckScope(parts),
	}, nil
}
