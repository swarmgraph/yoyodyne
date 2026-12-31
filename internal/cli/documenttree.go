package cli

// `yoyo document tree [id]` prints the document tree from the overview, or
// from the document named, down: each document with its level, its size below
// its header against its level's limit, its built value and its state, then
// the documents not placed yet and what the tree check finds
// (docs/designs/documents-pass.md, decision 14; internal/doctree).

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

func runDocumentTree(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("document tree", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	jsonOutput := flags.Bool("json", false, "emit machine-readable JSON")
	parsed, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(parsed) > 1 {
		fmt.Fprintf(stderr, "document tree takes at most 1 argument, a document's id, and was given %d\n", len(parsed))
		printDocumentUsage(stderr)
		return 2
	}
	loaded, err := loadDocumentMap(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return marked(documentTree)(ctx, loaded, parsed, *jsonOutput, stdout, stderr)
}

// checkDocumentTree builds the tree from the repository's documents and holds
// it to the tree check, reading the tracked files and the history folder from
// Git. It is what `yoyo document tree` prints and what `make test` fails on.
func checkDocumentTree(ctx context.Context, repository string, set artifact.Set, history string) (doctree.Tree, doctree.Report, error) {
	tree, err := doctree.Read(repository, set)
	if err != nil {
		return doctree.Tree{}, doctree.Report{}, err
	}
	git := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: repository}
	head, err := git.Head(ctx)
	if err != nil {
		return doctree.Tree{}, doctree.Report{}, fmt.Errorf("read the commit the tree is checked against: %w", err)
	}
	tracked, err := git.TrackedFiles(ctx, head)
	if err != nil {
		return doctree.Tree{}, doctree.Report{}, err
	}
	kept, err := doctree.CheckHistory(ctx, git, history, doctree.ChangeBase(ctx, git))
	if err != nil {
		return doctree.Tree{}, doctree.Report{}, err
	}
	return tree, doctree.Check(tree, tracked, kept), nil
}

// treeEntry is one document as the tree prints it, with the documents under it.
type treeEntry struct {
	ID       string      `json:"id"`
	Kind     string      `json:"kind"`
	Path     string      `json:"path"`
	Level    int         `json:"level"`
	Bytes    int         `json:"bytes"`
	Limit    int         `json:"limit"`
	Built    string      `json:"built,omitempty"`
	State    string      `json:"state"`
	Children []treeEntry `json:"children,omitempty"`
}

func documentTree(ctx context.Context, loaded documentMap, args []string, jsonOutput bool, stdout, stderr io.Writer) int {
	tree, report, err := checkDocumentTree(ctx, loaded.repository, loaded.artifacts, loaded.history)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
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
	states := make(map[string]string, len(standings))
	for _, standing := range standings {
		states[standing.Document.ID] = string(standing.State)
	}
	marks := make(map[string]string, len(loaded.documents))
	for _, document := range loaded.documents {
		marks[document.ID] = document.Built
	}
	shown := map[string]bool{}
	var build func(node doctree.Node) treeEntry
	build = func(node doctree.Node) treeEntry {
		shown[node.ID] = true
		level := tree.Level(node)
		state := states[node.ID]
		if state == "" {
			state = "no code to check it against"
		}
		entry := treeEntry{ID: node.ID, Kind: node.Kind, Path: node.Path, Level: level, Bytes: node.Bytes,
			Limit: doctree.Limit(level), Built: marks[node.ID], State: state}
		for _, child := range tree.Children(node.ID) {
			if !shown[child.ID] {
				entry.Children = append(entry.Children, build(child))
			}
		}
		return entry
	}
	var roots, unplaced, elsewhere []treeEntry
	if len(args) == 1 {
		node, found := tree.Find(strings.TrimSpace(args[0]))
		if !found {
			fmt.Fprintf(stderr, "no document in the tree has the id %q; a document that stopped applying is outside it\n", args[0])
			return 1
		}
		roots = []treeEntry{build(node)}
	} else {
		if node, found := tree.Find(tree.Overview); found {
			roots = []treeEntry{build(node)}
		}
		for _, node := range tree.Unplaced() {
			unplaced = append(unplaced, build(node))
		}
		for _, node := range tree.Nodes {
			if !shown[node.ID] {
				elsewhere = append(elsewhere, build(node))
			}
		}
	}
	if jsonOutput {
		return writeJSON(stdout, stderr, struct {
			Tree      []treeEntry    `json:"tree"`
			Unplaced  []treeEntry    `json:"unplaced,omitempty"`
			Elsewhere []treeEntry    `json:"elsewhere,omitempty"`
			Report    doctree.Report `json:"report"`
		}{Tree: roots, Unplaced: unplaced, Elsewhere: elsewhere, Report: report})
	}
	if len(args) == 1 {
		if chain := tree.Chain(roots[0].ID); len(chain) > 0 {
			fmt.Fprintln(stdout, artifact.PartOfText(chain))
		}
	} else if tree.Overview == "" {
		fmt.Fprintln(stdout, "no overview is recorded yet, so nothing is placed under one")
	}
	printTree(stdout, roots, 0)
	if len(unplaced) > 0 {
		fmt.Fprintf(stdout, "\nnot placed in the tree yet, %s:\n", countOf(len(unplaced), "document"))
		printTree(stdout, unplaced, 1)
	}
	if len(elsewhere) > 0 {
		fmt.Fprintf(stdout, "\nnot reachable from the overview, because a parent is missing or the parents loop, %s:\n", countOf(len(elsewhere), "document"))
		printTree(stdout, elsewhere, 1)
	}
	if len(args) == 0 {
		printTreeReport(stdout, report)
	}
	return 0
}

func printTree(stdout io.Writer, entries []treeEntry, depth int) {
	for _, entry := range entries {
		built := ""
		if entry.Built != "" {
			built = "[" + entry.Built + "] "
		} else if artifact.CarriesBuilt(artifact.Kind(entry.Kind)) {
			built = "[" + doccoverage.BuiltNotStated + "] "
		}
		fmt.Fprintf(stdout, "%s%s%s (%s): level %d, %s of %s, %s\n", strings.Repeat("  ", depth), built, entry.ID, entry.Kind,
			entry.Level, kilobytes(entry.Bytes), kilobytes(entry.Limit), entry.State)
		printTree(stdout, entry.Children, depth+1)
	}
}

func kilobytes(bytes int) string {
	return fmt.Sprintf("%.1f KB", float64(bytes)/1024)
}

// printTreeReport says what the tree check found and which of it fails
// `make test` now.
func printTreeReport(stdout io.Writer, report doctree.Report) {
	failing := report.Failing()
	fmt.Fprintln(stdout)
	switch {
	case len(report.Findings) == 0:
		fmt.Fprintln(stdout, "the tree check finds nothing wrong")
	case report.Placed:
		fmt.Fprintf(stdout, "the tree check finds %s, and %d of them fail make test:\n", countOf(len(report.Findings), "problem"), len(failing))
	default:
		fmt.Fprintf(stdout, "the tree check finds %s; while a document is not placed only the history rule fails make test, and %d do:\n", countOf(len(report.Findings), "problem"), len(failing))
	}
	for _, finding := range report.Findings {
		fmt.Fprintf(stdout, "  %s\n", finding)
	}
	if report.HistoryCannotTell != "" {
		fmt.Fprintf(stdout, "the history rule could not be checked: %s\n", report.HistoryCannotTell)
	}
	fmt.Fprintf(stdout, "%s that no part description covers\n", countOf(report.Uncovered, "code file"))
}
