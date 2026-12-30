package cli

// The evidence documents name for their agreed passages
// (docs/designs/verification-made-real.md): the owner's judgment, from the
// command and from a document's page; what a role's document write is checked
// against; and the reviewer's approvals a passage's state is read from.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/goal"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

func runDocumentJudge(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("document judge", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	holds := flags.Bool("holds", false, "the passage holds, as you judge it")
	fails := flags.Bool("does-not-hold", false, "the passage does not hold, as you judge it")
	words := flags.String("words", "", "what you found, in your own words")
	parsed, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(parsed) != 2 || *holds == *fails {
		fmt.Fprintln(stderr, "document judge takes the document's id, the name of one of its judgment entries, and one of --holds and --does-not-hold")
		printDocumentUsage(stderr)
		return 2
	}
	if err := refusedToAgentProcess("yoyo document judge", "the owner judges a passage"); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	said, err := recordJudgment(ctx, *configPath, readmodel.PassageJudgment{Document: parsed[0], Entry: parsed[1], Holds: *holds, Words: *words})
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, said)
	return 0
}

// recordJudgment records one judgment as the owner's own act, against the
// document as the target branch holds it now, and says what it recorded.
func recordJudgment(ctx context.Context, configPath string, judgment readmodel.PassageJudgment) (string, error) {
	loaded, err := loadDocumentMap(configPath)
	if err != nil {
		return "", err
	}
	found, known := loaded.artifacts.Find(judgment.Document)
	if !known {
		return "", fmt.Errorf("%w: no document is recorded under the id %q", doccheck.ErrNoResult, judgment.Document)
	}
	commit, err := loaded.git.Head(ctx)
	if err != nil {
		return "", fmt.Errorf("find the main branch's commit: %w", err)
	}
	content, err := loaded.git.Show(ctx, commit, found.Path)
	if err != nil {
		return "", fmt.Errorf("read %s on the main branch: %w", found.Path, err)
	}
	document, err := artifact.ParseDocument(content)
	if err != nil {
		return "", fmt.Errorf("read %s on the main branch: %w", found.Path, err)
	}
	result, err := doccheck.ResultFor(document, judgment.Entry, artifact.EvidenceJudgment, judgment.Holds, judgment.Words)
	if err != nil {
		return "", err
	}
	at := slices.IndexFunc(document.Passages, func(passage artifact.PassageEntry) bool { return passage.ID == result.Passage })
	if at < 0 {
		return "", fmt.Errorf("%w: passage %s is no longer agreed in %s", doccheck.ErrNoResult, result.Passage, document.ID)
	}
	if judgment.Changed != nil && *judgment.Changed != document.Passages[at].Changed {
		return "", fmt.Errorf("%w: revision %d has changed the passage since it was shown to you; read it again before judging it", doccheck.ErrNoResult, document.Passages[at].Changed)
	}
	result.Commit, result.At, result.Person = commit, time.Now().UTC(), judgment.Person
	record, err := evidenceRecord(configPath)
	if err != nil {
		return "", err
	}
	if err := record.AppendEvidence(result); err != nil {
		return "", err
	}
	verdict := "holds"
	if !judgment.Holds {
		verdict = "does not hold"
	}
	return fmt.Sprintf("recorded your judgment of %q in %s: passage %s %s, as revision %d words it", result.Entry, document.ID, result.Passage, verdict, document.Passages[at].Changed), nil
}

// JudgePassage records a person's judgment from the page, as
// `yoyo document judge` does.
func (a *dashboardActor) JudgePassage(ctx context.Context, judgment readmodel.PassageJudgment) (string, error) {
	return recordJudgment(ctx, a.configPath, judgment)
}

// evidenceFacts is what the evidence a role's document write names is checked
// against (chat.EvidenceFacts). The configuration is read afresh each time, so
// a check declared since the conversation opened is known.
type evidenceFacts struct {
	configPath string
	git        doccoverage.Git
}

func conversationEvidence(parts components) evidenceFacts {
	return evidenceFacts{configPath: parts.configPath, git: doccoverage.Git{Process: parts.runner, Directory: parts.repository}}
}

func (f evidenceFacts) DeclaredChecks() ([]string, error) {
	resolved, err := loadConfiguration(f.configPath)
	if err != nil {
		return nil, err
	}
	return append(slices.Clone(resolved.Config.MainChecks), resolved.Config.MainForgeChecks...), nil
}

func (f evidenceFacts) InTrackedFile(ctx context.Context, text string) (bool, error) {
	commit, err := f.git.Head(ctx)
	if err != nil {
		return false, err
	}
	return f.git.Contains(ctx, commit, text)
}

func (f evidenceFacts) AlreadyTrueNames(ctx context.Context, document artifact.Artifact, path, commit, passage string) ([]string, error) {
	line := readmodel.TreeDocument{ID: document.ID, Kind: string(document.Kind), Path: path}
	return readmodel.AlreadyTrueNames(ctx, line, commit, passage, f.git.Landings, f.git.Show)
}

// conversationEvidenceResults is the record a role's observation is kept in, or
// nil where it could not be opened, so the act says nothing was recorded.
func conversationEvidenceResults(parts components) chat.EvidenceResults {
	record, err := doccheck.NewRecord(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		return nil
	}
	return record
}

// evidenceRecord is a product's record of judgments and observations.
func evidenceRecord(configPath string) (*doccheck.Record, error) {
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		return nil, err
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		return nil, err
	}
	return doccheck.NewRecord(stateRoot, resolved.Config.Product.ID)
}

func evidenceResults(configPath string) ([]doccheck.EvidenceResult, error) {
	record, err := evidenceRecord(configPath)
	if err != nil {
		return nil, err
	}
	return record.EvidenceResults()
}

// runsOfItem lists one work item's runs from the run index.
type runsOfItem interface {
	Runs(workItemID string) ([]runstate.State, error)
}

var _ runsOfItem = (*runstate.Store)(nil)

// passageApprovals is the reviewer's approvals of changes that landed for work
// serving an agreed passage, read through the run index. The work items are
// listed once however many passages one reading asks about.
func passageApprovals(open func() readmodel.Sources) func(ctx context.Context, passage goal.ServedPassage) ([]readmodel.PassageApproval, error) {
	var items []beads.WorkItem
	var indexed runsOfItem
	return func(ctx context.Context, passage goal.ServedPassage) ([]readmodel.PassageApproval, error) {
		if indexed == nil {
			sources := open()
			runs, ok := sources.Runs.(runsOfItem)
			if !ok {
				return nil, errors.New("the record of runs could not be opened")
			}
			listed, err := readmodel.ReadEveryWorkItem(ctx, sources)
			if err != nil {
				return nil, fmt.Errorf("the work items: %w", err)
			}
			items, indexed = listed, runs
		}
		return readmodel.PassageApprovals(items, passage, indexed.Runs)
	}
}
