// Package documentcheck reads one document a role wrote from its conversation
// for what this repository's own document checks would refuse in it, before
// the harness records it.
//
// Those checks run under `make test` in the run that lands the document, so a
// word the coined-words check refuses or a link that leads nowhere used to be
// found there, after the document had been confirmed and a run had been spent
// on it, and handed back to its author a turn or more later. Every one of those
// findings was already decidable from the document and the repository it is
// written into. So the same rules are applied when the document is written, and
// what fails one is refused straight back to the role in the turn that wrote
// it, naming each word or link and the line it is on. They are applied once
// more when the harness confirms a waiting document, which may have been
// written by a build without them (internal/chat, confirmDocument).
//
// The document tree's rules read a document's header against every other
// document, so they are applied to the confirmed candidate instead, as the tree
// would read once it lands (CheckTree).
//
// It is the same check rather than a second one: the terms and doclink packages
// read the document exactly as they read it once it is filed. The landing run
// still runs the project's checks, which judge the whole repository and are
// the ones that decide whether the document lands.
package documentcheck

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/terms"
)

// The rules a problem is reported under, named as the role is told them.
const (
	RuleCoinedWords = "coined words"
	RuleLinks       = "links"
)

// Problem is one thing in the document a rule refuses, on the line of the body
// it is written on.
type Problem struct {
	Line   int
	Rule   string
	Reason string
}

// Refusal is a document refused for what the document checks found in it.
type Refusal struct {
	// Path is where the document would have been filed, repository-relative.
	Path     string
	Problems []Problem
}

func (r *Refusal) Error() string {
	var out strings.Builder
	fmt.Fprintf(&out, "the document for %s fails the checks the run landing it would run, so it was not recorded; correct each line below and write the document again. Lines are counted in the body you wrote:", r.Path)
	for _, problem := range r.Problems {
		fmt.Fprintf(&out, "\n- %s", problem)
	}
	return out.String()
}

// Check reads body as the document filed at documentPath in the repository at
// root, and returns a *Refusal naming every problem found, or nil when there is
// none. Any other error is a check that could not be run.
//
// A repository that keeps no register of coined words is not checked for them,
// because nothing there says which words are coined; its links are still
// resolved.
func Check(root, documentPath, body string) error {
	var problems []Problem
	coined, err := terms.CheckDocument(root, documentPath, body)
	if err != nil && !errors.Is(err, terms.ErrNoRegister) {
		return fmt.Errorf("check %s for coined words: %w", documentPath, err)
	}
	for _, problem := range coined {
		problems = append(problems, Problem{Line: problem.Line, Rule: RuleCoinedWords, Reason: problem.Reason})
	}
	links, err := doclink.CheckDocument(root, documentPath, body)
	if err != nil {
		return fmt.Errorf("check %s for links: %w", documentPath, err)
	}
	for _, problem := range links {
		problems = append(problems, Problem{Line: problem.Line, Rule: RuleLinks, Reason: problem.Reason})
	}
	if len(problems) == 0 {
		return nil
	}
	// In the order the body is written, whichever rule found each.
	sort.SliceStable(problems, func(i, j int) bool { return problems[i].Line < problems[j].Line })
	return &Refusal{Path: documentPath, Problems: problems}
}

// CheckLinksAtCommit reads body as the document filed at documentPath in the
// repository at root as commit holds it, for its links only, and returns a
// *Refusal naming every link that resolves to nothing there, or nil when there
// is none. Any other error is a check that could not be run.
//
// It is the check made when a document held until a work item closes is due to
// be sent: its words were checked when it was written, and its links are what
// the item's landing may have made true (internal/chat, sendinghold.go).
func CheckLinksAtCommit(ctx context.Context, root, commit, documentPath, body string) error {
	links, err := doclink.CheckDocumentAtCommit(ctx, root, commit, documentPath, body)
	if err != nil {
		return fmt.Errorf("check %s for links at %s: %w", documentPath, commit, err)
	}
	if len(links) == 0 {
		return nil
	}
	problems := make([]Problem, 0, len(links))
	for _, problem := range links {
		problems = append(problems, Problem{Line: problem.Line, Rule: RuleLinks, Reason: problem.Reason})
	}
	return &Refusal{Path: documentPath, Problems: problems}
}

// RuleTree is the rule a problem the document tree check finds is reported
// under; the tree rule it breaks is named in its reason.
const RuleTree = "document tree"

// CheckTree holds the confirmed document to the document tree check
// (internal/doctree) as the tree would read once it lands in the repository at
// root, whose documents are set and whose tracked files are tracked, and
// returns a *Refusal naming each tree rule the landing would newly break, or nil
// when it breaks none. A rule the tree already broke without the document is
// not the document's to answer for and is left out (doctree.Introduced).
//
// It is what keeps a document whose own text passes every check, but whose
// header puts the tree out of shape, from reaching a run: one over its level's
// size, one covering code its parent does not, a parent that stops covering
// what a child covers, or a part description covering a file another already
// does. Each of those fails the tree check under `make doccheck` in the landing
// run, after the run was spent. A tree finding names no line, because what it
// reads is the document's header and its size rather than one line of its text.
func CheckTree(root string, set artifact.Set, tracked []string, document artifact.ConfirmedDocument) error {
	before, err := doctree.Read(root, set)
	if err != nil {
		return fmt.Errorf("read the document tree: %w", err)
	}
	after, err := before.WithDocument(root, document)
	if err != nil {
		return fmt.Errorf("read the document tree with %s in it: %w", document.Artifact.Path, err)
	}
	introduced := doctree.Introduced(doctree.Check(before, tracked, doctree.History{}), doctree.Check(after, tracked, doctree.History{}))
	if len(introduced) == 0 {
		return nil
	}
	refusal := &Refusal{Path: document.Artifact.Path}
	for _, finding := range introduced {
		reason := fmt.Sprintf("%s (rule: %s)", finding.Detail, finding.Rule)
		if finding.Path != document.Artifact.Path {
			reason = fmt.Sprintf("%s: %s", finding.Path, reason)
		}
		refusal.Problems = append(refusal.Problems, Problem{Rule: RuleTree, Reason: reason})
	}
	return refusal
}

// String is the problem as a role is told it: its line, where it has one, the
// rule and the reason.
func (p Problem) String() string {
	if p.Line <= 0 {
		return fmt.Sprintf("%s: %s", p.Rule, p.Reason)
	}
	return fmt.Sprintf("line %d, %s: %s", p.Line, p.Rule, p.Reason)
}

// Split divides a refusal's problems into the links it found and everything
// else, each as a refusal of its own, nil where it found none of that kind.
func (r *Refusal) Split() (others, links *Refusal) {
	for _, problem := range r.Problems {
		target := &others
		if problem.Rule == RuleLinks {
			target = &links
		}
		if *target == nil {
			*target = &Refusal{Path: r.Path}
		}
		(*target).Problems = append((*target).Problems, problem)
	}
	return others, links
}
