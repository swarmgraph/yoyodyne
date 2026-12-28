// Package doctree is the document tree check (docs/designs/documents-pass.md,
// decision 14): the rules that hold the governed documents to one tree under
// the overview, worked out from the documents' headers, their text and Git,
// and calling no model.
//
// While any document in the tree names no parent, the tree rules are reported
// and fail nothing, so documents can be placed one landing at a time. From the
// landing that places the last one they fail, except three that stay reported
// only: code no part description covers, a "Part of" line that no longer
// matches its chain, which the harness mends itself, and a parent missing its
// link down to a child, because a new document and that link land separately
// (docs/designs/document-tree-for-every-project.md, decision 4). The history
// rule fails from the start. `yoyo artifact check` also leaves the rule that no
// code file is covered by two part descriptions reported only (FailingDocuments),
// while this repository's own test fails on it (Failing). The rule that every
// link outside the history folder resolves is the link check's
// (internal/doclink), which `make test` already runs; it is not repeated here.
package doctree

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doclink"
)

// Rule names one rule of the tree check.
type Rule string

const (
	RuleParent       Rule = "one existing parent"
	RuleLoop         Rule = "no loops"
	RuleReachable    Rule = "reachable from the overview"
	RuleChildLink    Rule = "parent links to child"
	RuleSize         Rule = "within its level's size"
	RuleCovers       Rule = "covers inside its parent's"
	RuleCoveredTwice Rule = "no file covered by two part descriptions"
	RuleHistory      Rule = "history never edited"
	RulePartOf       Rule = "Part of line matches its chain"
)

// Level limits: the text below the header, by level (decision 12).
const (
	OverviewLimit = 12 << 10
	LevelOneLimit = 16 << 10
	LowerLimit    = 60 << 10
)

// Node is one document in the tree.
type Node struct {
	ID     string   `json:"id"`
	Title  string   `json:"title,omitempty"`
	Kind   string   `json:"kind"`
	Path   string   `json:"path"`
	Parent string   `json:"parent,omitempty"`
	Built  string   `json:"built,omitempty"`
	Covers []string `json:"covers,omitempty"`
	// Bytes is the size of the text below the header.
	Bytes int `json:"bytes"`
	// PartOf is the "Part of" line under the title, empty where there is none.
	PartOf string `json:"part_of,omitempty"`
	links  map[string]bool
}

// Tree is every document in force outside the history folder, which is what
// the tree holds; invariants are kept apart by the loader and sit outside it.
type Tree struct {
	Nodes []Node
	// Overview is the overview's id, empty where none is recorded.
	Overview string
	// Unread is the files that open with a header this build could not read, so
	// whether each is a document in force, and under which parent, is not known.
	// Only the tree read at a commit fills it (AtCommit.Tree).
	Unread []UnreadFile
	byID   map[string]int
	// outside is the ids the set records that are not in the tree: documents
	// that stopped applying.
	outside map[string]bool
	// manyParents is the files the loader could not read whose header names
	// more than one parent.
	manyParents []Finding
}

// Read builds the tree from the set, reading each document's text under root.
func Read(root string, set artifact.Set) (Tree, error) {
	tree := Tree{byID: map[string]int{}, outside: map[string]bool{}}
	inForce := map[string]bool{}
	for _, recorded := range set.InForce() {
		if recorded.Kind == artifact.KindInvariant || doclink.InHistory(recorded.Path) {
			continue
		}
		inForce[recorded.ID] = true
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(recorded.Path)))
		if err != nil {
			return Tree{}, fmt.Errorf("read %s: %w", recorded.Path, err)
		}
		node, err := readNode(root, recorded, content)
		if err != nil {
			return Tree{}, err
		}
		if recorded.Kind == artifact.KindOverview {
			tree.Overview = recorded.ID
		}
		tree.Nodes = append(tree.Nodes, node)
	}
	tree.index()
	for _, recorded := range set.Artifacts {
		if !inForce[recorded.ID] {
			tree.outside[recorded.ID] = true
		}
	}
	// A header naming two parents is refused by the loader, so the document is
	// not in the set; it is named here too so the tree check says why.
	for _, problem := range set.Problems {
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(problem.Path)))
		if err != nil {
			continue
		}
		if parentKeys(string(content)) > 1 {
			tree.manyParents = append(tree.manyParents, Finding{Rule: RuleParent, Path: problem.Path,
				Detail: "its header names more than one parent; a document sits under exactly one"})
		}
	}
	return tree, nil
}

// readNode is the document recorded, whose file holds content, as the tree
// reads it.
func readNode(root string, recorded artifact.Artifact, content []byte) (Node, error) {
	body, err := artifact.DocumentBody(content)
	if err != nil {
		return Node{}, fmt.Errorf("read %s: %w", recorded.Path, err)
	}
	node := Node{
		ID: recorded.ID, Title: recorded.Title, Kind: string(recorded.Kind), Path: recorded.Path,
		Parent: strings.TrimSpace(recorded.Parent), Built: string(recorded.Built),
		Covers: recorded.Covers, Bytes: len(strings.TrimSpace(body)),
		PartOf: partOfLine(body), links: map[string]bool{},
	}
	for _, target := range doclink.LinkTargets(root, recorded.Path, body) {
		node.links[target] = true
	}
	return node, nil
}

// index sorts the nodes by path and indexes them by id.
func (t *Tree) index() {
	sort.Slice(t.Nodes, func(i, j int) bool { return t.Nodes[i].Path < t.Nodes[j].Path })
	t.byID = make(map[string]int, len(t.Nodes))
	for index, node := range t.Nodes {
		t.byID[node.ID] = index
	}
}

// WithDocument is the tree as it reads once the confirmed document lands in the
// repository at root: the document's earlier copy taken out, and the confirmed
// copy put in its place unless it is out of the tree, as a retired document, an
// invariant or one no longer in force is. The tree it is called on is left as
// it was.
func (t Tree) WithDocument(root string, document artifact.ConfirmedDocument) (Tree, error) {
	recorded := document.Artifact
	next := Tree{Overview: t.Overview, outside: map[string]bool{}, manyParents: t.manyParents}
	for id := range t.outside {
		next.outside[id] = true
	}
	for _, node := range t.Nodes {
		if node.ID != recorded.ID {
			next.Nodes = append(next.Nodes, node)
		}
	}
	if recorded.Kind == artifact.KindInvariant || doclink.InHistory(recorded.Path) || !recorded.InForce() {
		next.outside[recorded.ID] = true
		if next.Overview == recorded.ID {
			next.Overview = ""
		}
	} else {
		node, err := readNode(root, recorded, []byte(document.Content))
		if err != nil {
			return Tree{}, err
		}
		next.Nodes = append(next.Nodes, node)
		delete(next.outside, recorded.ID)
		if recorded.Kind == artifact.KindOverview {
			next.Overview = recorded.ID
		}
	}
	next.index()
	return next, nil
}

// Introduced is the findings that fail in after (Failing) and did not fail in
// before: what one change, such as a document landing, adds to the tree's
// failures, leaving out what already failed without it. A document over its
// size limit is the same finding whatever its size, and two part descriptions
// covering the same files the same finding however many files they share.
func Introduced(before, after Report) []Finding {
	failed := map[string]bool{}
	for _, finding := range before.Failing() {
		failed[finding.key()] = true
	}
	var introduced []Finding
	for _, finding := range after.Failing() {
		if !failed[finding.key()] {
			introduced = append(introduced, finding)
		}
	}
	return introduced
}

// key is what makes two findings the same finding for Introduced.
func (f Finding) key() string {
	detail := f.Detail
	switch f.Rule {
	case RuleSize:
		detail = ""
	case RuleCoveredTwice:
		detail, _, _ = strings.Cut(detail, " both cover ")
	}
	return string(f.Rule) + "\x00" + f.Path + "\x00" + detail
}

// Find is the document with an id in the tree.
func (t Tree) Find(id string) (Node, bool) {
	index, found := t.byID[id]
	if !found {
		return Node{}, false
	}
	return t.Nodes[index], true
}

// Children is the documents naming id as their parent, by path.
func (t Tree) Children(id string) []Node {
	var children []Node
	for _, node := range t.Nodes {
		if node.Parent == id && node.ID != id {
			children = append(children, node)
		}
	}
	return children
}

// Unplaced is every document but the overview that names no parent.
func (t Tree) Unplaced() []Node {
	var unplaced []Node
	for _, node := range t.Nodes {
		if node.Parent == "" && node.Kind != string(artifact.KindOverview) {
			unplaced = append(unplaced, node)
		}
	}
	return unplaced
}

// Chain is the ids above id, the top first and its parent last.
func (t Tree) Chain(id string) []string {
	parents := make(map[string]string, len(t.Nodes))
	for _, node := range t.Nodes {
		parents[node.ID] = node.Parent
	}
	return Chain(parents, id)
}

// Chain is the ids above id by the parents given, the top first. It stops at a
// parent that names nothing, and before closing a loop.
func Chain(parents map[string]string, id string) []string {
	var chain []string
	seen := map[string]bool{id: true}
	for parent := parents[id]; parent != "" && !seen[parent]; parent = parents[parent] {
		seen[parent] = true
		chain = append(chain, parent)
		if _, found := parents[parent]; !found {
			break
		}
	}
	for first, last := 0, len(chain)-1; first < last; first, last = first+1, last-1 {
		chain[first], chain[last] = chain[last], chain[first]
	}
	return chain
}

// Level is the document's level: 0 for the overview, 1 for a part description
// and the product home, and otherwise its depth under the overview, at least 2.
func (t Tree) Level(node Node) int {
	return LevelOf(node.Kind, t.Chain(node.ID), t.Overview)
}

// LevelOf is the level of a document of kind whose chain of parents, the top
// first, is chain, in a tree whose overview is overview. It is Tree.Level for
// a reader that holds the parents rather than a Tree, such as the dashboard's
// tree page.
func LevelOf(kind string, chain []string, overview string) int {
	switch artifact.Kind(kind) {
	case artifact.KindOverview:
		return 0
	case artifact.KindPart, artifact.KindBrief, artifact.KindGoals, artifact.KindNonGoals, artifact.KindRules:
		return 1
	}
	if len(chain) > 2 && overview != "" && chain[0] == overview {
		return len(chain)
	}
	return 2
}

// Limit is the most text a document at level may hold below its header.
func Limit(level int) int {
	switch level {
	case 0:
		return OverviewLimit
	case 1:
		return LevelOneLimit
	}
	return LowerLimit
}

// Finding is one rule a document breaks.
type Finding struct {
	Rule   Rule   `json:"rule"`
	Path   string `json:"path"`
	Detail string `json:"detail"`
	// Child is the child a parent does not link to, on a finding of
	// RuleChildLink, so a reader can say the problem on both documents.
	Child string `json:"child,omitempty"`
}

func (f Finding) String() string { return fmt.Sprintf("%s: %s (%s)", f.Path, f.Detail, f.Rule) }

// Report is what the check found.
type Report struct {
	// Placed says the overview is recorded and every other document in the
	// tree names a parent, from which point the tree rules fail.
	Placed   bool      `json:"placed"`
	Unplaced []string  `json:"unplaced,omitempty"`
	Findings []Finding `json:"findings,omitempty"`
	// Uncovered is how many code files no part description covers, which is
	// reported only.
	Uncovered int `json:"uncovered"`
	// HistoryCannotTell says why the history rule could not be checked, empty
	// where it was.
	HistoryCannotTell string `json:"history_cannot_tell,omitempty"`
}

// Failing is the findings that fail this repository's own test: the history
// rule always, the other tree rules once every document is placed, and never
// the Part of line or a parent's missing link down to a child.
func (r Report) Failing() []Finding { return r.failing("") }

// FailingDocuments is the findings that fail `yoyo artifact check`, the check
// a document landing runs: Failing without the rule that no code file is
// covered by two part descriptions. A code change can break that rule, and a
// document landing failing over a code change would hold up an unrelated
// document (docs/designs/document-tree-for-every-project.md, decision 2).
func (r Report) FailingDocuments() []Finding { return r.failing(RuleCoveredTwice) }

// failing is the findings that fail, leaving out reported, a rule the caller
// reports and never fails.
func (r Report) failing(reported Rule) []Finding {
	var failing []Finding
	for _, finding := range r.Findings {
		switch {
		case finding.Rule == RuleHistory:
			failing = append(failing, finding)
		case finding.Rule == RulePartOf, finding.Rule == RuleChildLink, finding.Rule == reported:
		case r.Placed:
			failing = append(failing, finding)
		}
	}
	return failing
}

// heldToParentCovers reports whether node's covers must sit inside its
// parent's (documents-pass, decision 11). Three are not held to it: a child of
// the overview, which covers nothing; a guide, whose covers say which guides are
// read again after a landing and handed to a run touching that code, not which
// part a file belongs to; and a document directly under a part description that
// is not itself one, such as a design or decision, whose covers say which code
// its decisions bind, and which may span two parts while sitting under one. A
// part under a part, and a document split out of another document, are still
// held to it.
func heldToParentCovers(tree Tree, node, parent Node) bool {
	switch {
	case parent.ID == tree.Overview:
		return false
	case node.Kind == string(artifact.KindGuide):
		return false
	case parent.Kind == string(artifact.KindPart) && node.Kind != string(artifact.KindPart):
		return false
	}
	return true
}

// Check holds the tree to every rule but the links, given the files Git
// tracks and what the history folder's check found.
func Check(tree Tree, tracked []string, history History) Report {
	report := Report{HistoryCannotTell: history.CannotTell}
	for _, node := range tree.Unplaced() {
		report.Unplaced = append(report.Unplaced, node.ID)
	}
	report.Placed = tree.Overview != "" && len(report.Unplaced) == 0
	report.Findings = append(report.Findings, tree.manyParents...)
	report.Findings = append(report.Findings, tree.chainFindings()...)
	for _, node := range tree.Nodes {
		if level := tree.Level(node); node.Bytes > Limit(level) {
			report.Findings = append(report.Findings, Finding{Rule: RuleSize, Path: node.Path,
				Detail: fmt.Sprintf("it is %d bytes below its header, over the %d a level %d document may hold; split it rather than add to it", node.Bytes, Limit(level), level)})
		}
		parent, found := tree.Find(node.Parent)
		if !found || node.Parent == node.ID {
			continue
		}
		if missesLink(parent, node) {
			report.Findings = append(report.Findings, Finding{Rule: RuleChildLink, Path: parent.Path, Child: node.ID,
				Detail: fmt.Sprintf("it does not link to its child %s at %s", node.ID, node.Path)})
		}
		if heldToParentCovers(tree, node, parent) {
			for _, cover := range node.Covers {
				if !within(cover, parent.Covers) {
					report.Findings = append(report.Findings, Finding{Rule: RuleCovers, Path: node.Path,
						Detail: fmt.Sprintf("it covers %s, which is outside what its parent %s covers", cover, parent.ID)})
				}
			}
		}
	}
	for _, node := range tree.Nodes {
		want := ""
		if node.Parent != "" {
			want = artifact.PartOfText(tree.Chain(node.ID))
		}
		if node.PartOf != want {
			report.Findings = append(report.Findings, Finding{Rule: RulePartOf, Path: node.Path,
				Detail: fmt.Sprintf("its Part of line reads %q, and its chain of parents gives %q", node.PartOf, want)})
		}
	}
	twice, uncovered := tree.coverage(tracked)
	report.Findings = append(report.Findings, twice...)
	report.Uncovered = uncovered
	for _, edit := range history.Edits {
		var what string
		switch {
		case edit.Commit == "" && edit.Change == "D":
			what = "it is deleted, uncommitted in the checkout"
		case edit.Commit == "":
			what = "it is changed, uncommitted in the checkout"
		case edit.Change == "D":
			what = "it is gone; commit " + edit.Commit + " added it"
		default:
			what = "it no longer holds what commit " + edit.Commit + ", which added it, put there"
		}
		report.Findings = append(report.Findings, Finding{Rule: RuleHistory, Path: edit.Path,
			Detail: what + "; a file in the history folder is never edited or deleted, and a correction is a new file naming the one it corrects"})
	}
	return report
}

// chainFindings follows each placed document's parents to the overview,
// reporting a parent that is not in the tree, a loop once, and a document
// whose chain stops short of the overview.
func (t Tree) chainFindings() []Finding {
	var findings []Finding
	loops := map[string]bool{}
	for _, node := range t.Nodes {
		if node.Kind == string(artifact.KindOverview) {
			if node.Parent != "" {
				findings = append(findings, Finding{Rule: RuleParent, Path: node.Path,
					Detail: fmt.Sprintf("it names %s as its parent, and the overview is the top of the tree", node.Parent)})
			}
			continue
		}
		if node.Parent == "" {
			continue
		}
		if _, found := t.Find(node.Parent); !found {
			detail := fmt.Sprintf("its parent %s names no document", node.Parent)
			if t.outside[node.Parent] {
				detail = fmt.Sprintf("its parent %s has stopped applying and is outside the tree", node.Parent)
			}
			findings = append(findings, Finding{Rule: RuleParent, Path: node.Path, Detail: detail})
			continue
		}
		path := []string{node.ID}
		seen := map[string]int{node.ID: 0}
		current := node
		for {
			parent, found := t.Find(current.Parent)
			if !found {
				// Its own parent's finding is on the document that names it.
				break
			}
			if at, looped := seen[parent.ID]; looped {
				members := append([]string(nil), path[at:]...)
				sort.Strings(members)
				if key := strings.Join(members, " "); at == 0 && !loops[key] {
					loops[key] = true
					findings = append(findings, Finding{Rule: RuleLoop, Path: node.Path,
						Detail: "its parents run in a loop through " + strings.Join(path[at:], ", ")})
				} else if at != 0 {
					findings = append(findings, Finding{Rule: RuleReachable, Path: node.Path,
						Detail: fmt.Sprintf("its chain of parents runs into a loop at %s, so it is not reachable from the overview", parent.ID)})
				}
				break
			}
			if parent.ID == t.Overview {
				break
			}
			if parent.Parent == "" {
				findings = append(findings, Finding{Rule: RuleReachable, Path: node.Path,
					Detail: fmt.Sprintf("its chain of parents stops at %s, which names no parent, so it is not reachable from the overview", parent.ID)})
				break
			}
			seen[parent.ID] = len(path)
			path = append(path, parent.ID)
			current = parent
		}
	}
	return findings
}

// coverage is one finding for each pair of part descriptions covering the
// same code files by equally specific entries, and how many code files none
// covers. Code is every tracked
// file outside docs/ but tests and anything in a testdata folder.
func (t Tree) coverage(tracked []string) ([]Finding, int) {
	var parts []Node
	for _, node := range t.Nodes {
		if node.Kind == string(artifact.KindPart) {
			parts = append(parts, node)
		}
	}
	type pair struct{ first, second int }
	shared := map[pair][]string{}
	uncovered := 0
	for _, file := range tracked {
		if strings.HasPrefix(file, "docs/") || strings.HasSuffix(file, "_test.go") ||
			strings.HasPrefix(file, "testdata/") || strings.Contains(file, "/testdata/") {
			continue
		}
		// Only the part descriptions holding the file by the most specific
		// entry cover it (artifact.CoverSpecificity), so two count as sharing
		// it only where their entries are equally specific.
		var covering []int
		best := -1
		for index, part := range parts {
			rank := specificity(file, part.Covers)
			switch {
			case rank < 0 || rank < best:
			case rank > best:
				best, covering = rank, []int{index}
			default:
				covering = append(covering, index)
			}
		}
		if len(covering) == 0 {
			uncovered++
		}
		for i := 0; i < len(covering); i++ {
			for j := i + 1; j < len(covering); j++ {
				key := pair{covering[i], covering[j]}
				shared[key] = append(shared[key], file)
			}
		}
	}
	keys := make([]pair, 0, len(shared))
	for key := range shared {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].first != keys[j].first {
			return keys[i].first < keys[j].first
		}
		return keys[i].second < keys[j].second
	})
	var findings []Finding
	for _, key := range keys {
		findings = append(findings, Finding{Rule: RuleCoveredTwice, Path: parts[key.first].Path,
			Detail: fmt.Sprintf("it and %s both cover %s, such as %s; each file is covered by one part description", parts[key.second].ID, files(len(shared[key])), shared[key][0])})
	}
	return findings, uncovered
}

// files is a count of code files in words.
func files(count int) string {
	if count == 1 {
		return "1 code file"
	}
	return fmt.Sprintf("%d code files", count)
}

// within reports whether a covers entry is held by one of covers: the same
// entry, inside a folder one names, or a file a pattern one names matches.
func within(entry string, covers []string) bool {
	for _, cover := range covers {
		if artifact.CoverHolds(cover, entry) {
			return true
		}
	}
	return false
}

// specificity is the most specific of covers' entries for file, or -1 where
// none holds it.
func specificity(file string, covers []string) int {
	best := -1
	for _, cover := range covers {
		if rank := artifact.CoverSpecificity(cover, file); rank > best {
			best = rank
		}
	}
	return best
}

// partOfLine is the "Part of" line directly under the body's title, as the
// harness writes it (artifact.PlacePartOf), or empty where there is none.
func partOfLine(body string) string {
	lines := strings.Split(body, "\n")
	start := 0
	for index, line := range lines {
		if strings.HasPrefix(line, "# ") {
			start = index + 1
			break
		}
	}
	for _, line := range lines[start:] {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.HasPrefix(line, artifact.PartOfPrefix) {
			return strings.TrimRight(line, " \r")
		}
		return ""
	}
	return ""
}

// parentKeys counts the parents a file's header names: each parent key, and a
// list given as one.
func parentKeys(content string) int {
	lines := strings.Split(strings.TrimPrefix(content, "\ufeff"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return 0
	}
	count := 0
	for index := 1; index < len(lines) && strings.TrimSpace(lines[index]) != "---"; index++ {
		value, found := strings.CutPrefix(lines[index], "parent:")
		if !found {
			continue
		}
		count++
		value = strings.TrimSpace(value)
		listed := value == "" && index+1 < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[index+1]), "- ")
		if strings.HasPrefix(value, "[") || listed {
			count++
		}
	}
	return count
}
