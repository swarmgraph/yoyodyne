package cli

import (
	"context"
	"errors"
	"fmt"
	"path"
	"runtime"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/intakerules"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/readiness"
	"github.com/mason-bryant/yoyodyne/internal/repowrite"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/spend"

	"github.com/mason-bryant/yoyodyne/internal/buildinfo"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/intake"
	"github.com/mason-bryant/yoyodyne/internal/mcpcall"
	"github.com/mason-bryant/yoyodyne/internal/mcpcredential"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
	"github.com/mason-bryant/yoyodyne/internal/slack"
)

// intakeQueriesFrom is the project's scheduled intake queries as a watching
// session runs them beside its pulls (internal/intake), or nil for a project
// that declares none: such a project's sessions run, record and show exactly
// what they did before intake existed. The queries' calls go through the one
// MCP call path, built here as runMCPCalls builds a developer's, with the same
// credentials, the same operator's pause and the same call record.
//
// It is returned as an interface, nil as a value, so no caller holds a typed
// nil pointer that compares as set.
func intakeQueriesFrom(parts components) orchestrator.ScheduleIntake {
	cfg := parts.config
	if !cfg.Intake.Declared() || parts.holds == nil {
		return nil
	}
	calls, err := mcpcall.NewRecords(parts.stateRoot, cfg.Product.ID)
	if err != nil {
		return nil
	}
	records, err := intake.NewRecords(parts.stateRoot, cfg.Product.ID)
	if err != nil {
		return nil
	}
	stores := mcpcredential.Stores{StateRoot: parts.stateRoot, Product: cfg.Product.ID}
	if runtime.GOOS == "darwin" {
		stores.Keychain = slack.Keychain{Runner: execution.OSProcessRunner{}}
	}
	path := &mcpcall.Path{
		Config:        cfg,
		Stores:        stores,
		Hold:          parts.holds,
		Records:       calls,
		RedactValues:  parts.redactValues,
		ClientVersion: buildinfo.Commit(),
		Attribution:   passFailureAttribution(cfg),
	}
	runner := &intake.Runner{Config: cfg, Records: records, Calls: path, Hold: parts.holds, Attribution: passFailureAttribution(cfg)}
	var reader *intake.Reader
	if parts.intake != nil && parts.spend != nil {
		reader = &intake.Reader{Config: cfg, Records: records, Hold: parts.holds, IntakeHold: parts.intake,
			Rules: intakeRulesSource(parts), Launch: messageReaderLaunch(parts), Attribution: passFailureAttribution(cfg),
			// A decision to start admits its item in the harness's own tracker,
			// after the readiness checks the scheduler asks of every item.
			Tracker: parts.tracker(), Readiness: intakeReadiness(parts.repository)}
	}
	// The store is assigned only when there is one, since a nil store in the
	// interface reads as set.
	if parts.reports != nil {
		path.Notes = parts.reports
		runner.Notes = parts.reports
		if reader != nil {
			reader.Notes = parts.reports
			reader.Handlings = parts.reports
		}
	}
	return intakeQueries{runner: runner, reader: reader}
}

// intakeMessagesFrom is the intake record a run reads the message an item was
// started from out of, or nil for a project that declares no intake query. It
// is returned as an interface, nil as a value, for the reason
// intakeQueriesFrom's is.
func intakeMessagesFrom(parts components) orchestrator.IntakeMessages {
	if !parts.config.Intake.Declared() {
		return nil
	}
	records, err := intake.NewRecords(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		return nil
	}
	return records
}

// intakeReadiness is the readiness checks the scheduler asks of an item before
// it is pulled (readiness.ReadWith), asked of the item a rule describes before
// it is admitted: what the item says it needs, read against the repository
// as it stands. What they find unmet is the refusal, in their own words.
func intakeReadiness(repository string) intake.Readiness {
	return func(candidate beads.WorkItem) string {
		// What could not be read refuses nothing, as at a pull: only what was
		// read and found unmet does.
		reading, _ := readiness.Read(candidate, &readiness.Repository{Root: repository})
		if len(reading.Unmet) == 0 {
			return ""
		}
		return readiness.Describe(reading.Unmet)
	}
}

// intakeRulesSource reads a query's rules document as the branch the
// repository's checkout is on holds it, never from a working tree, with the
// recorded goals each rule's goal is checked against (internal/intakerules).
func intakeRulesSource(parts components) intake.RulesSource {
	return func(ctx context.Context, query string, declared config.IntakeQuery) (intakerules.Rules, error) {
		manager, err := gitworktree.New(gitworktree.Options{
			Runner:         parts.runner,
			RepositoryRoot: parts.repository,
			WorktreeRoot:   parts.worktreeRoot,
			Remote:         parts.config.Execution.Remote,
		})
		if err != nil {
			return intakerules.Rules{}, err
		}
		branch, err := manager.CurrentBranch(ctx)
		if err != nil {
			return intakerules.Rules{}, fmt.Errorf("find the branch the rules are read from: %w", err)
		}
		goals, _ := loadGoals(parts.repository, parts.config.Product)
		return intakerules.Read(ctx, manager, intakerules.Request{Query: query, Path: declared.Rules, TargetBranch: branch, Goals: goals})
	}
}

// messageReaderLimit bounds one start of the message reader, which reads one
// short message and answers with one block.
const messageReaderLimit = 5 * time.Minute

// messageReaderLaunch starts the message reader once: a session outside the
// six roles, on the provider and model the query names and that provider's
// ordinary account, with no tools, no MCP servers, no session to resume and
// nothing named beside its prompt (backend.RunRequest.MessageReader), in an
// empty folder made for this one start under the product's intake record and
// removed when it ends. What it costs is recorded under the message reader's
// own kind.
func messageReaderLaunch(parts components) intake.Launch {
	return func(ctx context.Context, call intake.ReaderCall) (intake.ReaderReply, error) {
		cfg := parts.config
		account, err := cfg.IntakeReaderEndpoint(parts.stateRoot, call.Reader)
		if err != nil {
			return intake.ReaderReply{}, err
		}
		root, err := repowrite.NewRoot(parts.stateRoot)
		if err != nil {
			return intake.ReaderReply{}, err
		}
		folder := path.Join(home.ProductDirectoryWithin(parts.stateRoot, string(cfg.Product.ID)), intake.RecordDirectoryName, "readers", call.Reading)
		directory, err := root.MakeDirectory(folder, 0o700)
		if err != nil {
			return intake.ReaderReply{}, fmt.Errorf("make the message reader's empty folder: %w", err)
		}
		defer func() { _, _ = root.RemoveDirectory(folder) }()
		provider := spend.Metered{
			Provider: providerBackendIn(cfg, parts.stateRoot, call.Reader.Provider, parts.runner, account.Directory),
			Log:      parts.spend,
			ToolUse:  parts.toolUse(),
			Attribution: spend.Attribution{
				ProductID:       cfg.Product.ID,
				Phase:           runstate.SpendPhaseMessageReader,
				AccountAlias:    account.Alias,
				ConfigRevision:  cfg.Revision(),
				Backend:         call.Reader.Provider,
				IntakeReadingID: call.Reading,
				Billing:         cfg.AccountBilling(account.Alias),
			},
		}
		redactor := execution.NewRedactor(parts.redactValues...)
		result, err := provider.Run(ctx, backend.RunRequest{
			RunID:            call.Reading,
			MessageReader:    true,
			WorkingDirectory: directory,
			Prompt:           redactor.Redact(call.Prompt),
			SystemPrompt:     call.System,
			Model:            call.Reader.Model,
			Timeout:          messageReaderLimit,
			IdleTimeout:      messageReaderLimit,
			RedactValues:     parts.redactValues,
			AccountAlias:     account.Alias,
			AccountConfigDir: account.Directory,
			// The adapter asks the budget, with the account the request carries
			// as its process starts, whether this call may be charged to it.
			AskBudget: cfg.AskBudget(),
			// What the reader decided is kept in the intake record, and what it
			// cost in the cost log; its events are nobody's log.
			EventSink: func(execution.Event) error { return nil },
		})
		// An exhausted usage limit is recorded where every process outside a
		// run records one; the message stays unread and is read once the
		// account has capacity again.
		if limit := result.UsageLimit; limit != nil && (err != nil || result.IsError) && parts.usageLimits != nil {
			refusal := runstate.UsageLimitExhaustion{
				SchemaVersion: runstate.UsageLimitSchemaVersion,
				ProductID:     cfg.Product.ID,
				At:            time.Now().UTC(),
				Waiting:       "the message reader, reading intake message " + call.Reading,
				Kind:          limit.Kind,
				AccountAlias:  account.Alias,
				Model:         strings.TrimSpace(call.Reader.Model),
			}
			if !limit.ResetsAt.IsZero() {
				resets := limit.ResetsAt.UTC()
				refusal.ResetsAt = &resets
			}
			if recordErr := parts.usageLimits.Record(refusal); recordErr != nil {
				err = errors.Join(err, fmt.Errorf("record the provider's refusal: %w", recordErr))
			}
		}
		if err != nil {
			return intake.ReaderReply{}, err
		}
		if result.IsError {
			return intake.ReaderReply{}, errors.New("the message reader's session ended in an error: " + oneline.Fold(result.DescribeFailure(), 300))
		}
		return intake.ReaderReply{Text: redactor.Redact(result.FinalText)}, nil
	}
}

// intakeQueries adapts the intake runner to what the session asks of it: how
// each run went is in the intake record, which `yoyo status` counts, so the
// session is told only what the record could not keep.
type intakeQueries struct {
	runner *intake.Runner
	// reader reads what the query recorded, and is nil where the session has
	// no intake hold or cost log to read it under.
	reader *intake.Reader
}

func (q intakeQueries) Due(now time.Time) ([]string, error) { return q.runner.Due(now) }

// Run runs the query, then the message reader over what it has recorded and
// not yet read, so a message is read in the same schedule window it was
// recorded in, or a later one where the limits held it back.
func (q intakeQueries) Run(ctx context.Context, query string) error {
	_, err := q.runner.Run(ctx, query)
	if q.reader == nil {
		return err
	}
	_, readErr := q.reader.Read(ctx, query)
	return errors.Join(err, readErr)
}

// conversationIntakeQuestions is how the Lead Product Manager's intake.test
// and intake.answer reach the intake record, through the same message reader a
// watching session runs (internal/intake/question.go). It is nil for every
// other role and for a project that declares no intake query, whose
// conversation then refuses both actions.
func conversationIntakeQuestions(parts components, role domain.AgentRole) chat.IntakeQuestions {
	cfg := parts.config
	if role != domain.RoleProductManager || !cfg.Intake.Declared() || parts.holds == nil || parts.spend == nil {
		return nil
	}
	records, err := intake.NewRecords(parts.stateRoot, cfg.Product.ID)
	if err != nil {
		return nil
	}
	reader := &intake.Reader{Config: cfg, Records: records, Hold: parts.holds, IntakeHold: parts.intake,
		Rules: intakeRulesSource(parts), Launch: messageReaderLaunch(parts), Attribution: passFailureAttribution(cfg)}
	// The answered question's report is recorded as handled where the report
	// store is open; the store is assigned only then, since a nil store in the
	// interface reads as set.
	if parts.reports != nil {
		reader.Handlings = parts.reports
	}
	return intakeQuestionHand{reader: reader}
}

// intakeQuestionHand adapts the message reader to the conversation's actions,
// answering as the Lead Product Manager.
type intakeQuestionHand struct{ reader *intake.Reader }

func (h intakeQuestionHand) Test(ctx context.Context, message, question string) (string, error) {
	word, err := h.reader.Test(ctx, message, question)
	return string(word), err
}

func (h intakeQuestionHand) Answer(ctx context.Context, message, decision, rule string) (string, error) {
	answer, err := h.reader.Answer(ctx, message, intake.Decision(decision), rule, intake.AnsweredByProductManager)
	if err != nil {
		return "", err
	}
	if answer.Decision == intake.DecisionStart {
		return fmt.Sprintf("start rule %s, as the rules document holds it at commit %s; its item is admitted from the rule at the query's next reading pass", answer.Rule, answer.Commit), nil
	}
	return "ignore", nil
}
