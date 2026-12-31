package cli

// `yoyo document` answers, from document headers, the target branch's history,
// the record of document checks and the work recorded as building each document
// (documentmarks.go), which documents cover a file, which code no part description
// covers, which documents are behind the code they cover, and which are due;
// those spend nothing and change nothing, and internal/doccoverage works out
// every answer. `yoyo document check` and `yoyo document update` spend: the
// first makes the quick check of the one document a person names
// (internal/doccheck, one.go), for a project run by hand
// (docs/designs/design-document-upkeep.md, section 8), and the second takes one
// writing turn of the architect's document upkeep conversation on it
// (docupkeep.go).

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/governeddoc"
	"github.com/mason-bryant/yoyodyne/internal/home"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
)

func runDocument(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printDocumentUsage(stderr)
		return 2
	}
	switch args[0] {
	case "covers":
		return documentCommand(ctx, "covers", args[1:], 1, stdout, stderr, marked(documentCovers))
	case "tree":
		return runDocumentTree(ctx, args[1:], stdout, stderr)
	case "uncovered":
		return documentCommand(ctx, "uncovered", args[1:], 0, stdout, stderr, documentUncovered)
	case "behind":
		return documentCommand(ctx, "behind", args[1:], 0, stdout, stderr, marked(documentBehind))
	case "due":
		return documentCommand(ctx, "due", args[1:], 0, stdout, stderr, marked(documentDue))
	case "builds":
		return runDocumentBuilds(ctx, args[1:], stdout, stderr)
	case "check":
		return documentCommand(ctx, "check", args[1:], 1, stdout, stderr, documentCheckOne)
	case "judge":
		return runDocumentJudge(ctx, args[1:], stdout, stderr)
	case "update":
		return runDocumentUpdate(ctx, args[1:], stdout, stderr)
	case "help", "-h", "--help":
		printDocumentUsage(stdout)
		return 0
	}
	fmt.Fprintf(stderr, "unknown document command %q\n", args[0])
	printDocumentUsage(stderr)
	return 2
}

func printDocumentUsage(writer io.Writer) {
	fmt.Fprintln(writer, `Usage: yoyo document <command> [options]

Commands:
  covers <path>   list the documents that cover a file or folder, nearest first,
                  each with its chain of parents up to the overview
  tree [id]       print the document tree from the overview, or from the
                  document named, down: each document's level, its size against
                  its level's limit, its built value and its state, then what
                  the tree check finds
  uncovered       list the code files no part description covers
  behind          list the documents whose code has changed since they were last checked
  due             list the documents due, what their last check found, and the
                  week's budget for document upkeep
  builds          list the work items that name a document marked proposed or
                  partly built and do not say whether they build it, 20 at a time
  check <id>      make the quick check of that one document against the target
                  branch now, record what it found, and spend against the budget
  update <document>
                  have the architect revise one document, by id or path, to match
                  the code it covers
  judge <id> <entry>
                  record your own judgment of what one judgment entry of the
                  document's evidence names: --holds or --does-not-hold, with
                  --words saying what you found

All but check, update, judge and tree read only the documents' headers, the record of
document checks and the target branch's history, and spend nothing; tree also
reads the documents' text, and builds the work items, and neither spends anything
either. Check asks
the lightest model of the architect's provider about the one document named and
nothing else; epic mode never refuses it. Options: --config <path>, --json.

update takes one turn of the architect's conversation kept for document
upkeep, on the cheaper model, charged against the week's budget for document
upkeep. What it writes is checked, confirmed and landed through a reviewed run
like anything the architect writes. Options: --config <path>.

judge records your judgment beside the document's other check results, against
the document as the main branch holds it now, and spends nothing. It changes no
document. The document's page shows it, and a revision that changes the passage's
words afterwards ends it. A judgment given again counts in place of the earlier
one. It is refused from a process the harness launched for a role. Options:
--config <path>.`)
}

func runDocumentUpdate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("document update", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	parsed, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(parsed) != 1 {
		fmt.Fprintf(stderr, "document update takes 1 argument, the document's id or path, and was given %d\n", len(parsed))
		printDocumentUsage(stderr)
		return 2
	}
	return documentUpdate(ctx, *configPath, parsed[0], stdout, stderr)
}

// documentMap is what every document command reads: the documents in force
// with their headers, where they are filed, and the repository's history.
type documentMap struct {
	documents []doccoverage.Document
	// markRefused are the documents left out of those because their header's
	// built value is none it may hold. Only the dashboard's pages show them,
	// saying so; nothing checks them or counts them due.
	markRefused []doccoverage.Document
	homes       []string
	// codeFolders is product.code_folders: where the code is, empty for every
	// tracked file outside the document homes.
	codeFolders []string
	git         doccoverage.Git
	// checks is the latest quick check of each document, empty where the
	// record of document checks is not there to read.
	checks map[string]doccoverage.CheckResult
	// budget reads the week's budget for document upkeep, and upkeepRoom the
	// places for waiting documents free in the architect's document upkeep
	// conversation.
	budget     func() (doccheck.Budget, error)
	upkeepRoom func() (int, error)
	// rounds reads the rounds of checks in the record of document checks,
	// nil where there is no record to read.
	rounds func() ([]doccheck.RoundRecord, error)
	// record is the record of document checks, nil where there is none, and
	// marksProblem what could not be read for the marks (withMarks).
	record       *doccheck.Record
	marksProblem string
	// configPath is the configuration the map was read from, which a command
	// that builds more than the map reads again.
	configPath string
	// repository and artifacts are the checkout and the governed documents read
	// from it, which the document tree is built from.
	repository string
	artifacts  artifact.Set
	// history is the folder documents that stopped applying are kept in.
	history string
}

func documentCommand(ctx context.Context, name string, args []string, positional int, stdout, stderr io.Writer,
	answer func(context.Context, documentMap, []string, bool, io.Writer, io.Writer) int) int {
	flags := flag.NewFlagSet("document "+name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	parsed, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(parsed) != positional {
		fmt.Fprintf(stderr, "document %s takes %d argument(s), and was given %d\n", name, positional, len(parsed))
		printDocumentUsage(stderr)
		return 2
	}
	loaded, err := loadDocumentMap(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return answer(ctx, loaded, parsed, *jsonOutput, stdout, stderr)
}

// documentInvariants is the invariants the document map lists beside the
// documents, and none where the project files none.
func documentInvariants(repository string, product config.Product) (invariant.Set, error) {
	if strings.TrimSpace(product.Invariants) == "" {
		return invariant.Set{}, nil
	}
	set, err := invariant.Store{RepositoryRoot: product.IntentRoot(repository), Directory: product.Invariants}.Load()
	if err != nil {
		return invariant.Set{}, fmt.Errorf("read the invariants in %s: %w", product.Invariants, err)
	}
	return set, nil
}

func loadDocumentMap(configPath string) (documentMap, error) {
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		return documentMap{}, err
	}
	repository, err := resolvePath(config.ProjectDirectory(resolved.Path), resolved.Config.Product.Repository)
	if err != nil {
		return documentMap{}, fmt.Errorf("resolve product repository: %w", err)
	}
	product := resolved.Config.Product
	artifacts, err := artifactStore(repository, product).Load()
	if err != nil {
		return documentMap{}, err
	}
	invariants, err := documentInvariants(repository, product)
	if err != nil {
		return documentMap{}, err
	}
	stateRoot, stateErr := productStateRoot(resolved)
	checks, err := latestDocumentChecks(resolved, stateRoot, stateErr)
	if err != nil {
		return documentMap{}, err
	}
	var rounds func() ([]doccheck.RoundRecord, error)
	var record *doccheck.Record
	if stateErr == nil {
		if record, err = doccheck.NewRecord(stateRoot, product.ID); err != nil {
			return documentMap{}, err
		}
		rounds = record.Rounds
	}
	git := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository}
	if stateErr == nil {
		// What Git said about the documents' covered code is kept for the next
		// reading in the product's folder (doccoverage, savedanswers.go).
		git.SavedIn = home.ProductDirectory(stateRoot, string(product.ID))
	}
	return documentMap{
		documents:   doccoverage.Documents(artifacts, invariants),
		markRefused: doccoverage.Documents(artifact.Set{Artifacts: artifacts.MarkRefused}, invariant.Set{}),
		homes:       readHomes(artifacts.Homes, product),
		codeFolders: product.CodeFolders,
		git:         git,
		checks:      checks,
		budget:      statusUpkeepBudget(resolved),
		upkeepRoom:  upkeepRoomFor(resolved),
		rounds:      rounds,
		record:      record,
		configPath:  resolved.Path,
		repository:  repository,
		artifacts:   artifacts,
		history:     product.HistoryHome(),
	}, nil
}

// latestDocumentChecks reads the record of document checks in the product's
// state folder. A state folder that cannot be named has no record to read,
// which leaves every document where its header puts it.
func latestDocumentChecks(resolved config.Resolved, stateRoot string, stateErr error) (map[string]doccoverage.CheckResult, error) {
	if stateErr != nil {
		return nil, nil
	}
	record, err := doccheck.NewRecord(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		return nil, err
	}
	return record.Latest()
}

func documentCovers(_ context.Context, loaded documentMap, args []string, jsonOutput bool, stdout, stderr io.Writer) int {
	covering := doccoverage.Covering(loaded.documents, args[0])
	parents := make(map[string]string, len(loaded.documents))
	overview := ""
	for _, document := range loaded.documents {
		parents[document.ID] = document.Parent
		if document.Kind == string(artifact.KindOverview) {
			overview = document.ID
		}
	}
	chains := make(map[string][]string, len(covering))
	for _, document := range covering {
		chains[document.ID] = doctree.Chain(parents, document.ID)
	}
	if jsonOutput {
		return writeJSON(stdout, stderr, struct {
			Path      string                 `json:"path"`
			Documents []doccoverage.Document `json:"documents"`
			// Chains is each document's parents, the top of the tree first.
			Chains map[string][]string `json:"chains"`
		}{Path: args[0], Documents: covering, Chains: chains})
	}
	if len(covering) == 0 {
		fmt.Fprintf(stdout, "no document covers %s\n", args[0])
		return 0
	}
	fmt.Fprintf(stdout, "%s covered by %s, nearest first:\n", args[0], countOf(len(covering), "document"))
	for _, document := range covering {
		fmt.Fprintf(stdout, "  %s%s (%s): %s\n", builtFirst(document), document.ID, document.Kind, document.Path)
		fmt.Fprintf(stdout, "    %s\n", chainUp(document, chains[document.ID], overview))
	}
	return 0
}

func documentUncovered(ctx context.Context, loaded documentMap, _ []string, jsonOutput bool, stdout, stderr io.Writer) int {
	head, err := loaded.git.Head(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	files, err := loaded.git.TrackedFiles(ctx, head)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	uncovered := doccoverage.Uncovered(loaded.documents, files, loaded.codeFolders, loaded.homes)
	if jsonOutput {
		return writeJSON(stdout, stderr, struct {
			Commit string   `json:"commit"`
			Files  []string `json:"files"`
		}{Commit: head, Files: uncovered})
	}
	if len(uncovered) == 0 {
		fmt.Fprintln(stdout, "a part description covers every code file")
		return 0
	}
	for _, file := range uncovered {
		fmt.Fprintln(stdout, file)
	}
	fmt.Fprintf(stdout, "\n%s that no part description covers, outside %s\n", countOf(len(uncovered), "code file"), strings.Join(loaded.homes, ", "))
	return 0
}

func documentBehind(ctx context.Context, loaded documentMap, _ []string, jsonOutput bool, stdout, stderr io.Writer) int {
	head, err := loaded.git.Head(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	standings, err := doccoverage.Stand(ctx, loaded.git, loaded.documents, head, loaded.checks)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	// Code no part description covers is due a part description, so the list
	// counts it beside the documents and `yoyo document uncovered` names it.
	files, err := loaded.git.TrackedFiles(ctx, head)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	uncovered := len(doccoverage.Uncovered(loaded.documents, files, loaded.codeFolders, loaded.homes))
	if jsonOutput {
		return writeJSON(stdout, stderr, struct {
			Commit        string                 `json:"commit"`
			Documents     []doccoverage.Standing `json:"documents"`
			UncoveredCode int                    `json:"uncovered_code"`
		}{Commit: head, Documents: standings, UncoveredCode: uncovered})
	}
	defer func() {
		if uncovered > 0 {
			fmt.Fprintf(stdout, "%s no part description covers; `yoyo document uncovered` lists them\n", countOf(uncovered, "code file"))
		}
	}()
	now := time.Now()
	printed := 0
	for _, standing := range standings {
		if standing.State == doccoverage.StateCurrent {
			continue
		}
		printed++
		late := ""
		if standing.Behind() {
			late = fmt.Sprintf(", %s late", plural(standing.LateDays(now), "day", "days"))
		}
		reasons := strings.Join(standing.DueReasons(doccoverage.MovedSinceWritten(ctx, loaded.git, standing, head)), "\n  ")
		fmt.Fprintf(stdout, "%s%s: %s%s\n  %s\n  %s\n", labelFirst(standing.Document), standing.Document.ID, standing.StandsSays(), late, standing.Document.Path, reasons)
	}
	counts := doccoverage.Count(standings)
	if len(standings) == 0 {
		fmt.Fprintln(stdout, "no document records the code it covers yet")
		return 0
	}
	if printed == 0 {
		fmt.Fprintf(stdout, "every one of the %s that cover code is current\n", countOf(len(standings), "document"))
		return 0
	}
	fmt.Fprintf(stdout, "\n%s, %s, and %d are current\n",
		doccoverage.FoundWrongSays(counts[doccoverage.StateNeedsUpdate]), doccoverage.NeedReviewSays(counts[doccoverage.StateNeedsReview]), counts[doccoverage.StateCurrent])
	return 0
}

// documentDue lists the documents due, needs update first and then needs
// review, the longest waiting first in each, as the scheduled pass takes them,
// with what each one's last check found, and the week's budget for document
// upkeep. While epic mode is on it marks each document inside none of the open
// epics, which stays listed and is not settled until epic mode ends.
func documentDue(ctx context.Context, loaded documentMap, _ []string, jsonOutput bool, stdout, stderr io.Writer) int {
	scope, scopeProblem := documentEpicScope(ctx, loaded.configPath)
	return listDocumentsDue(ctx, loaded, scope, scopeProblem, jsonOutput, stdout, stderr)
}

// listDocumentsDue is documentDue with the open epics already read, so a
// test can hand it epic mode without a tracker.
func listDocumentsDue(ctx context.Context, loaded documentMap, scope maystart.Scope, scopeProblem string, jsonOutput bool, stdout, stderr io.Writer) int {
	head, err := loaded.git.Head(ctx)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	standings, err := doccoverage.Stand(ctx, loaded.git, loaded.documents, head, loaded.checks)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	due := doccheck.DueInOrder(standings)
	budgetLine := ""
	var week *doccheck.Budget
	if read, err := loaded.budget(); err != nil {
		budgetLine = "the week's budget for document upkeep could not be read: " + err.Error()
	} else {
		week, budgetLine = &read, read.Line()
	}
	type dueDocument struct {
		doccoverage.Standing
		// OutsideEpics says epic mode is on and the document is inside none of
		// the open epics, so it is held until epic mode ends: the scheduled
		// pass checks it and does not revise it; HeldSays is that label and how it is
		// released, in the words the Design Documents page uses.
		// HeldReason says why, in plain words.
		OutsideEpics bool   `json:"outside_epics,omitempty"`
		HeldSays     string `json:"held_says,omitempty"`
		HeldReason   string `json:"held_reason,omitempty"`
		// Reasons is why the document is due, a disagreement with another
		// document apart from how it stands against the code.
		Reasons []string `json:"reasons"`
	}
	listed := make([]dueDocument, 0, len(due))
	for _, standing := range due {
		entry := dueDocument{Standing: standing, Reasons: standing.DueReasons(doccoverage.MovedSinceWritten(ctx, loaded.git, standing, head))}
		if scope.On {
			_, inside := scope.Inside(standing.Document.Answers, standing.Document.Covers)
			entry.OutsideEpics = !inside && !standing.WaitsOnlyForReading()
			if entry.OutsideEpics {
				entry.HeldSays = doccoverage.HeldSays(standing.Document.ID, standing.Document.Covers)
				entry.HeldReason = "held because " + doccoverage.HeldReason
			}
		}
		listed = append(listed, entry)
	}
	now := time.Now()
	// The line on checks missed, worked out as `yoyo status` works it out.
	var missed *doccheck.MissedChecks
	missedLine := ""
	if loaded.rounds != nil {
		if rounds, err := loaded.rounds(); err != nil {
			missedLine = "the rounds of document checks could not be read: " + err.Error()
		} else {
			nextWeek := time.Time{}
			if week != nil {
				nextWeek = week.NextWeek
			}
			found := doccheck.MissedChecksOf(standings, rounds, now, nextWeek)
			missed, missedLine = &found, found.Line()
		}
	}
	if jsonOutput {
		return writeJSON(stdout, stderr, struct {
			Commit           string                 `json:"commit"`
			Documents        []dueDocument          `json:"documents"`
			Budget           *doccheck.Budget       `json:"budget,omitempty"`
			BudgetLine       string                 `json:"budget_line"`
			MissedChecks     *doccheck.MissedChecks `json:"missed_checks,omitempty"`
			MissedChecksLine string                 `json:"missed_checks_line,omitempty"`
			EpicMode         bool                   `json:"epic_mode,omitempty"`
			EpicsProblem     string                 `json:"epics_problem,omitempty"`
		}{Commit: head, Documents: listed, Budget: week, BudgetLine: budgetLine, MissedChecks: missed, MissedChecksLine: missedLine, EpicMode: scope.On, EpicsProblem: scopeProblem})
	}
	outside, outsideNoCode := 0, 0
	for _, entry := range listed {
		late := ""
		if entry.Behind() {
			late = fmt.Sprintf(", %s late", plural(entry.LateDays(now), "day", "days"))
		}
		mark, release := "", ""
		if entry.OutsideEpics {
			outside++
			if !entry.Document.DescribesCode() {
				outsideNoCode++
			}
			mark = ", " + doccoverage.HeldLabel
			release = "\n  " + entry.HeldReason + "\n  " + doccoverage.HeldRelease(entry.Document.ID, entry.Document.Covers)
		}
		fmt.Fprintf(stdout, "%s%s: %s%s%s\n  %s\n  %s%s\n", labelFirst(entry.Document), entry.Document.ID, entry.StandsSays(), late, mark, entry.Document.Path, strings.Join(entry.Reasons, "\n  "), release)
	}
	if len(listed) == 0 {
		fmt.Fprintln(stdout, "no document is due")
	} else {
		counts := doccoverage.Count(standings)
		fmt.Fprintf(stdout, "\n%s and %s\n", doccoverage.FoundWrongSays(counts[doccoverage.StateNeedsUpdate]), doccoverage.NeedReviewSays(counts[doccoverage.StateNeedsReview]))
	}
	if outside > 0 {
		verb, pronoun := "are", "them"
		if outside == 1 {
			verb, pronoun = "is", "it"
		}
		fmt.Fprintf(stdout, "epic mode is on: %d can be worked now and %s %s %s, because no open epic covers %s; the scheduled pass checks %s and does not revise %s, and %s; `yoyo document check <id>` still checks one\n",
			len(listed)-outside, countOf(outside, "document"), verb, doccoverage.HeldLabel, pronoun, pronoun, pronoun, doccoverage.HeldReleaseCounted(outside-outsideNoCode, outsideNoCode))
	}
	if scopeProblem != "" {
		fmt.Fprintf(stdout, "which documents are inside the open epics could not be read: %s\n", scopeProblem)
	}
	fmt.Fprintln(stdout, budgetLine)
	if missedLine != "" {
		fmt.Fprintln(stdout, missedLine)
	}
	return 0
}

// documentEpicScope is the open epics and the code their members touch while
// epic mode is on, as the scheduled pass judges documents by
// (documentCheckScope), and an empty scope while it is off. What could not be
// read is said rather than failing the list.
func documentEpicScope(ctx context.Context, configPath string) (maystart.Scope, string) {
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		return maystart.Scope{}, err.Error()
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		return maystart.Scope{}, ""
	}
	record, err := epicscope.Read(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		return maystart.Scope{}, err.Error()
	}
	if !record.On() {
		return maystart.Scope{}, ""
	}
	parts, err := buildComponents(configPath)
	if err != nil {
		return maystart.Scope{}, err.Error()
	}
	scope, err := documentCheckScope(parts)(ctx)
	if err != nil {
		return maystart.Scope{}, err.Error()
	}
	return scope, ""
}

// documentDueScope is documentEpicScope as the reading of the documents due
// takes it, for the Design Documents page and `yoyo status`.
func documentDueScope(configPath string) func(context.Context) (maystart.Scope, error) {
	return func(ctx context.Context) (maystart.Scope, error) {
		scope, problem := documentEpicScope(ctx, configPath)
		if problem != "" {
			return maystart.Scope{}, errors.New(problem)
		}
		return scope, nil
	}
}

// documentCheckOne makes the quick check of the one document named, against
// the target branch now, and says what it found. It is a person's own command,
// so epic mode never refuses it.
func documentCheckOne(ctx context.Context, loaded documentMap, args []string, jsonOutput bool, stdout, stderr io.Writer) int {
	checker, err := documentChecker(loaded.configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	check, err := checker.CheckOne(ctx, strings.TrimSpace(args[0]))
	if errors.Is(err, doccheck.ErrWaitsForRound) {
		// Nothing was sent or recorded, which is not a failure: the document
		// waits for a round of checks, and the message says roughly when.
		if jsonOutput {
			return writeJSON(stdout, stderr, struct {
				Recorded bool   `json:"recorded"`
				Message  string `json:"message"`
			}{false, err.Error()})
		}
		fmt.Fprintln(stdout, err)
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if jsonOutput {
		return writeJSON(stdout, stderr, check)
	}
	cost := "nothing was sent, so nothing was spent"
	if check.Spent {
		cost = "its cost is not known"
		if check.CostKnown {
			cost = fmt.Sprintf("it cost $%.4f", check.CostUSD)
		}
	}
	fmt.Fprintf(stdout, "%s: %s, against %s\n  %s\n  %s; recorded as %s\n", check.DocumentID, check.Answer, shortCommit(check.Commit), check.Reason, cost, check.ID)
	return 0
}

// documentHeaderDefects is what the repository shows wrong with the documents'
// covered paths and last-checked commits, as defects routed like every other
// governed-document finding. A set where no document covers code asks Git
// nothing, so a checkout that is not a Git repository is not refused over
// headers nobody wrote.
//
// The second answer is what the check could not tell, each naming its
// document and why: a checked_at a checkout made without its history does not
// hold. Those are said, never refused.
func documentHeaderDefects(ctx context.Context, repository string, set artifact.Set) ([]governeddoc.Defect, []string, error) {
	documents := doccoverage.Documents(set, invariant.Set{})
	describes := false
	for _, document := range documents {
		describes = describes || document.DescribesCode()
	}
	if !describes {
		return nil, nil, nil
	}
	git := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository}
	head, err := git.Head(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("read the commit the document headers are checked against: %w", err)
	}
	problems, err := doccoverage.CheckHeaders(ctx, git, documents, head)
	if err != nil {
		return nil, nil, err
	}
	defects := make([]governeddoc.Defect, 0, len(problems))
	var cannotTell []string
	for _, problem := range problems {
		if problem.CannotTell {
			cannotTell = append(cannotTell, problem.String())
			continue
		}
		defects = append(defects, governeddoc.Defect{Path: problem.Path, Detail: "its header does not hold against the repository: " + problem.Reason})
	}
	return defects, cannotTell, nil
}

// chainUp says the chain from a document up to the overview, nearest first,
// or that it is not placed in the tree yet.
func chainUp(document doccoverage.Document, chain []string, overview string) string {
	if len(chain) == 0 {
		if document.Kind == string(artifact.KindOverview) {
			return "the top of the document tree"
		}
		return "not placed in the document tree yet"
	}
	up := make([]string, 0, len(chain))
	for index := len(chain) - 1; index >= 0; index-- {
		up = append(up, chain[index])
	}
	line := "parents, nearest first: " + strings.Join(up, ", ")
	if chain[0] != overview || overview == "" {
		line += "; this chain does not reach the overview"
	}
	return line
}

// labelFirst is how much of the document is built in the words its label has on
// the dashboard, ahead of everything else on its line, or nothing for a kind
// that does not carry it.
func labelFirst(document doccoverage.Document) string {
	if says := document.BuiltSays(); says != "" {
		return says + " · "
	}
	return ""
}

// builtFirst is the document's built value in square brackets, ahead of
// everything else on its line, or nothing for a kind that does not carry one.
func builtFirst(document doccoverage.Document) string {
	if label := document.BuiltLabel(); label != "" {
		return "[" + label + "] "
	}
	return ""
}
