package cli

// The quick check after each landing (internal/doccheck), as the supervisor
// hosts it: a resident that watches the primary checkout's branch, and the
// one provider call each check makes, on the lightest model of the
// architect's provider, metered into the cost log under document upkeep. The
// scheduled document pass (docupkeep.go) makes its calls through the same
// documentAsker, on the cheaper model.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/spend"
)

// documentCheckLimit bounds one quick check's session. It answers one
// three-way question about one document, so anything slower is stuck.
const documentCheckLimit = 5 * time.Minute

// documentCheck is the resident that checks documents after each landing, or
// false for a supervisor with no process runner.
func (p *product) documentCheck(repository string, log func(format string, args ...any)) (*doccheck.Watch, bool) {
	if p.runner == nil {
		return nil, false
	}
	moving, err := runstate.NewMovingStore(p.stateRoot)
	if err != nil {
		if log != nil {
			log("%s: is not running: %v", doccheck.Name, err)
		}
		return nil, false
	}
	configPath := p.resolved.Path
	watch := &doccheck.Watch{
		Git:     doccoverage.Git{Process: p.runner, Directory: repository},
		Checker: func() (doccheck.Checker, error) { return documentChecker(configPath) },
		Moving:  moving,
		Pause:   p.operatorPause(),
		Log:     log,
	}
	if reports, err := runstate.NewReportStore(p.stateRoot, p.resolved.Config.Product.ID); err == nil {
		watch.After = missedPassageReports(configPath, reports, p.resolved.Config.Product, log)
	} else if log != nil {
		log("%s: reports no missed passage: %v", doccheck.Name, err)
	}
	// The last landing checked is kept in the record of document checks, so a
	// restart onto a new build carries on from it. A record that cannot be
	// opened leaves it in memory, as before.
	if record, err := doccheck.NewRecord(p.stateRoot, p.resolved.Config.Product.ID); err == nil {
		watch.Kept = record
	} else if log != nil {
		log("%s: keeps the last landing checked in memory only: %v", doccheck.Name, err)
	}
	return watch, true
}

// documentChecker builds the checker from the configuration and documents as
// they are now. A provider that names no lightest model makes no check: the
// design keeps the quick check off the dearer models, and the documents the
// landing touched are left behind the code.
func documentChecker(configPath string) (doccheck.Checker, error) {
	parts, err := buildComponents(configPath)
	if err != nil {
		return doccheck.Checker{}, err
	}
	cfg := parts.config
	name := agentNameForRole(cfg, domain.RoleArchitect)
	architect, ok := cfg.Agents[name]
	if !ok {
		return doccheck.Checker{}, errors.New("no agent is configured for the architect, whose provider the quick check runs on")
	}
	model, named := cfg.Execution.ModelOfKind(architect.Backend, config.ModelKindLightest)
	if !named {
		return doccheck.Checker{}, fmt.Errorf("the architect's provider %s names no lightest model in execution.model_kinds, so no quick check is made", architect.Backend)
	}
	account, err := cfg.AgentAccountEndpoint(parts.stateRoot, name)
	if err != nil {
		return doccheck.Checker{}, err
	}
	record, err := doccheck.NewRecord(parts.stateRoot, cfg.Product.ID)
	if err != nil {
		return doccheck.Checker{}, err
	}
	loaded, err := loadDocumentMap(configPath)
	if err != nil {
		return doccheck.Checker{}, err
	}
	loaded = loaded.withMarks(context.Background())
	return doccheck.Checker{
		Git:       loaded.git,
		Root:      loaded.git.Directory,
		Documents: func() ([]doccoverage.Document, []string, error) { return loaded.documents, loaded.homes, nil },
		Asker:     documentAsker{parts: parts, agent: name, model: model, account: account, backend: architect.Backend},
		Record:    record,
		MayStart:  documentCheckMayStart(parts),
		Budget:    upkeepBudget(parts.spend, cfg.Documents),
		ReportUnmarked: func(id string, found doccoverage.Contradiction) error {
			if parts.reports == nil {
				return errors.New("no record of reports is open")
			}
			reported, err := unmarkedContradictionReport(id, found, cfg.Product.ID, string(cfg.Product.RepositoryID), time.Now())
			if err != nil {
				return err
			}
			return parts.reports.Append(reported)
		},
	}, nil
}

// unmarkedContradictionRun opens the run identifier of the report filed when
// two product documents are found to contradict each other; the question that
// found it follows.
const unmarkedContradictionRun = "document-contradiction:"

// unmarkedContradictionReport tells the Lead Product Manager that two product
// documents, both hers, contradict each other
// (docs/designs/contradictions-across-branches.md, section 3), quoting both
// passages and naming the commit they were read at.
func unmarkedContradictionReport(id string, found doccoverage.Contradiction, product domain.ProductID, repository string, at time.Time) (report.Report, error) {
	message := fmt.Sprintf("Two product documents say opposite things: %s. "+
		"You own both, so nobody else corrects either: change whichever is wrong the way any product document is changed. "+
		"Until then both documents' pages list it under Conflicts, and this is the only report of it while it stands.", found.Says())
	reportID, err := report.NewID()
	if err != nil {
		return report.Report{}, err
	}
	return report.Report{
		SchemaVersion: report.SchemaVersion, ID: reportID, Role: report.HarnessReporter, RunID: unmarkedContradictionRun + id,
		Build: buildinfo.Commit(), ProductID: product, RepositoryID: repository,
		Severity: report.SeverityWarning, For: domain.RoleProductManager,
		Message: oneline.Fold(message, report.MaxMessageBytes-len(oneline.Marker)), RecordedAt: at.UTC(),
	}, nil
}

// documentCheckMayStart is the decision every check of a document and every
// writing turn of the document upkeep asks first: whether work may start this
// way for this product, read from the record of the epics the operator named
// (internal/maystart).
func documentCheckMayStart(parts components) func(maystart.Start) maystart.Decision {
	return func(start maystart.Start) maystart.Decision {
		return maystart.Decide(parts.stateRoot, parts.config.Product.ID, start)
	}
}

// documentCheckScope reads the open epics and the code their members touch,
// which the document upkeep's writing turn on each document is judged against
// while epic mode is on: the same reading a writing role's documents are
// judged by (epicdocuments.go), so a document the pass may rewrite is one its
// owner may write.
func documentCheckScope(parts components) func(context.Context) (maystart.Scope, error) {
	return func(ctx context.Context) (maystart.Scope, error) {
		return conversationEpicDocuments(parts, chatTracker(parts.runner, parts.repository)).DocumentScope(ctx, domain.RoleArchitect, true)
	}
}

// documentAsker makes one quick check's call.
type documentAsker struct {
	parts   components
	agent   string
	model   string
	account config.AccountEndpoint
	backend domain.Backend
}

func (a documentAsker) Ask(ctx context.Context, permit budget.Permission, request doccheck.Request) (doccheck.Reply, error) {
	if !permit.Granted() {
		return doccheck.Reply{}, errors.New("nothing permitted this call")
	}
	parts, cfg := a.parts, a.parts.config
	var line *runstate.Spend
	provider := spend.Metered{
		Provider: providerBackendIn(cfg, parts.stateRoot, a.backend, parts.runner, a.account.Directory),
		Log:      parts.spend,
		ToolUse:  parts.toolUse(),
		Recorded: func(recorded runstate.Spend) { line = &recorded },
		Attribution: spend.Attribution{
			ProductID:       cfg.Product.ID,
			Agent:           a.agent,
			Phase:           runstate.SpendPhaseDocumentUpkeep,
			AccountAlias:    a.account.Alias,
			ConfigRevision:  cfg.Revision(),
			Backend:         a.backend,
			DocumentCheckID: request.ID,
			Billing:         cfg.AccountBilling(a.account.Alias),
		},
	}
	redactor := execution.NewRedactor(parts.redactValues...)
	// The parts of a document checked section by section share the check's
	// name, which their cost lines carry; each call is told apart by its part.
	runID := request.ID
	if request.Part > 0 {
		runID = fmt.Sprintf("%s-part-%d", request.ID, request.Part)
	}
	result, err := provider.Run(ctx, backend.RunRequest{
		RunID:            runID,
		Role:             domain.RoleArchitect,
		WorkingDirectory: parts.repository,
		RepositoryRoot:   parts.repository,
		Prompt:           redactor.Redact(request.Prompt),
		SystemPrompt:     request.System,
		Model:            a.model,
		// No tools: the check reads what it is handed and nothing else.
		AllowedTools:     []string{},
		Timeout:          documentCheckLimit,
		IdleTimeout:      documentCheckLimit,
		RedactValues:     parts.redactValues,
		AccountAlias:     a.account.Alias,
		AccountConfigDir: a.account.Directory,
		// The adapter asks the budget, with the account the request carries as
		// its process starts, whether this call may be charged to it.
		AskBudget: cfg.AskBudget(operatorPause(parts.holds)),
		// What the check found is kept in the record of document checks, and
		// what it cost in the cost log; its events are nobody's log.
		EventSink: func(execution.Event) error { return nil },
	})
	// An exhausted usage limit is recorded where every process outside a run
	// records one; the check itself is kept as could not tell, and the
	// document stays behind the code until a later landing is checked.
	if limit := result.UsageLimit; limit != nil && (err != nil || result.IsError) && parts.usageLimits != nil {
		refusal := runstate.UsageLimitExhaustion{
			SchemaVersion: runstate.UsageLimitSchemaVersion,
			ProductID:     cfg.Product.ID,
			At:            time.Now().UTC(),
			Waiting:       "the quick check of a document after a landing, " + request.ID,
			Kind:          limit.Kind,
			AccountAlias:  a.account.Alias,
			Model:         strings.TrimSpace(a.model),
		}
		if !limit.ResetsAt.IsZero() {
			resets := limit.ResetsAt.UTC()
			refusal.ResetsAt = &resets
		}
		if recordErr := parts.usageLimits.Record(refusal); recordErr != nil {
			err = errors.Join(err, fmt.Errorf("record the provider's refusal: %w", recordErr))
		}
	}
	reply := doccheck.Reply{Text: redactor.Redact(result.FinalText), Model: a.model}
	if line != nil {
		reply.CostUSD, reply.CostKnown = line.AmountUSD, line.Known()
	}
	if limit := result.UsageLimit; limit != nil && (err != nil || result.IsError) {
		// Joined so the scheduled pass stops at it (doccheck.UsageLimitClosed);
		// the quick check after a landing reads only the message.
		closed := &doccheck.UsageLimitClosed{Kind: limit.Kind, ResetsAt: limit.ResetsAt}
		if err == nil {
			err = errors.New("the session ended in an error: " + oneline.Fold(reply.Text, 512))
		}
		return reply, errors.Join(err, closed)
	}
	if err != nil {
		return reply, err
	}
	if result.IsError {
		return reply, errors.New("the session ended in an error: " + oneline.Fold(reply.Text, 512))
	}
	return reply, nil
}
