package cli

// `yoyo document` answers, from document headers and the target branch's
// history alone, which documents cover a file, which code no part description
// covers, and which documents are behind the code they cover. It spends
// nothing and changes nothing; internal/doccoverage works out every answer.

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/governeddoc"
	"github.com/mason-bryant/yoyodyne/internal/invariant"
)

func runDocument(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printDocumentUsage(stderr)
		return 2
	}
	switch args[0] {
	case "covers":
		return documentCommand(ctx, "covers", args[1:], 1, stdout, stderr, documentCovers)
	case "uncovered":
		return documentCommand(ctx, "uncovered", args[1:], 0, stdout, stderr, documentUncovered)
	case "behind":
		return documentCommand(ctx, "behind", args[1:], 0, stdout, stderr, documentBehind)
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
  covers <path>   list the documents that cover a file or folder, nearest first
  uncovered       list the code files no part description covers
  behind          list the documents whose code has changed since they were last checked

Each reads only the documents' headers and the target branch's history, and
spends nothing. Options: --config <path>, --json.`)
}

// documentMap is what every document command reads: the documents in force
// with their headers, where they are filed, and the repository's history.
type documentMap struct {
	documents []doccoverage.Document
	homes     []string
	// codeFolders is product.code_folders: where the code is, empty for every
	// tracked file outside the document homes.
	codeFolders []string
	git         doccoverage.Git
	// checks is the latest quick check of each document, empty where the
	// record of document checks is not there to read.
	checks map[string]doccoverage.CheckResult
	// budget reads the week's budget for document upkeep.
	budget func() (doccheck.Budget, error)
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
	var invariants invariant.Set
	if strings.TrimSpace(product.Invariants) != "" {
		invariants, err = invariant.Store{RepositoryRoot: product.IntentRoot(repository), Directory: product.Invariants}.Load()
		if err != nil {
			return documentMap{}, fmt.Errorf("read the invariants in %s: %w", product.Invariants, err)
		}
	}
	checks, err := latestDocumentChecks(resolved)
	if err != nil {
		return documentMap{}, err
	}
	return documentMap{
		documents:   doccoverage.Documents(artifacts, invariants),
		homes:       readHomes(artifacts.Homes, product),
		codeFolders: product.CodeFolders,
		git:         doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository},
		checks:      checks,
		budget:      statusUpkeepBudget(resolved),
	}, nil
}

// latestDocumentChecks reads the record of document checks in the product's
// state folder. A state folder that cannot be named has no record to read,
// which leaves every document where its header puts it.
func latestDocumentChecks(resolved config.Resolved) (map[string]doccoverage.CheckResult, error) {
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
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
	if jsonOutput {
		return writeJSON(stdout, stderr, struct {
			Path      string                 `json:"path"`
			Documents []doccoverage.Document `json:"documents"`
		}{Path: args[0], Documents: covering})
	}
	if len(covering) == 0 {
		fmt.Fprintf(stdout, "no document covers %s\n", args[0])
		return 0
	}
	fmt.Fprintf(stdout, "%s covered by %s, nearest first:\n", args[0], countOf(len(covering), "document"))
	for _, document := range covering {
		fmt.Fprintf(stdout, "  %s (%s): %s\n", document.ID, document.Kind, document.Path)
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
		fmt.Fprintf(stdout, "%s: %s%s\n  %s\n  %s\n", standing.Document.ID, standing.State, late, standing.Document.Path, standing.Finding)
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
	fmt.Fprintf(stdout, "\n%d need an update, %d need a review, and %d are current\n",
		counts[doccoverage.StateNeedsUpdate], counts[doccoverage.StateNeedsReview], counts[doccoverage.StateCurrent])
	return 0
}

// documentHeaderDefects is what the repository shows wrong with the documents'
// covered paths and last-checked commits, as defects routed like every other
// governed-document finding. A set where no document covers code asks Git
// nothing, so a checkout that is not a Git repository is not refused over
// headers nobody wrote.
func documentHeaderDefects(ctx context.Context, repository string, set artifact.Set) ([]governeddoc.Defect, error) {
	documents := doccoverage.Documents(set, invariant.Set{})
	describes := false
	for _, document := range documents {
		describes = describes || document.DescribesCode()
	}
	if !describes {
		return nil, nil
	}
	git := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository}
	head, err := git.Head(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the commit the document headers are checked against: %w", err)
	}
	problems, err := doccoverage.CheckHeaders(ctx, git, documents, head)
	if err != nil {
		return nil, err
	}
	defects := make([]governeddoc.Defect, 0, len(problems))
	for _, problem := range problems {
		defects = append(defects, governeddoc.Defect{Path: problem.Path, Detail: "its header does not hold against the repository: " + problem.Reason})
	}
	return defects, nil
}
