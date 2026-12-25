package doctree

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// fixture is a repository holding an overview, one part description under it,
// and a design under the part, every one placed, linked and in its limits.
type fixture struct {
	root  string
	files map[string]string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("EvalSymlinks() error = %v", err)
	}
	f := &fixture{root: root, files: map[string]string{}}
	f.put("docs/overview.md", "overview", "overview", "", nil, "[The merge queue](parts/merge-queue.md) lands changes.\n")
	f.put("docs/parts/merge-queue.md", "merge-queue", "part", "overview", []string{"internal/queue"}, partBody("[The queue design](../designs/queue.md) says why.\n"))
	f.put("docs/designs/queue.md", "queue", "design", "merge-queue", []string{"internal/queue/order.go"}, "What was decided.\n")
	return f
}

func partBody(extra string) string {
	var body strings.Builder
	for _, section := range artifact.PartSections() {
		fmt.Fprintf(&body, "## %s\n\nSome words.\n\n", section)
	}
	return body.String() + extra
}

// put records one document; its Part of line is written from the parents
// already put, as the harness writes it.
func (f *fixture) put(relative, id, kind, parent string, covers []string, text string) {
	f.files[relative] = document(id, kind, parent, covers, f.chain(parent), text)
}

func (f *fixture) chain(parent string) []string {
	parents := map[string]string{"overview": "", "merge-queue": "overview", "queue": "merge-queue"}
	if parent == "" {
		return nil
	}
	return append(Chain(parents, parent), parent)
}

func document(id, kind, parent string, covers, chain []string, text string) string {
	var header strings.Builder
	fmt.Fprintf(&header, "---\nid: %s\nkind: %s\ntitle: %s\n", id, kind, id)
	if len(covers) > 0 {
		header.WriteString("covers:\n")
		for _, cover := range covers {
			fmt.Fprintf(&header, "    - %s\n", cover)
		}
	}
	if kind == "design" || kind == "part" {
		header.WriteString("built: built\n")
	}
	if parent != "" {
		fmt.Fprintf(&header, "parent: %s\n", parent)
	}
	header.WriteString("status: active\nrevisions:\n    - action: created\n      by: architect\n      at: 2026-12-01T00:00:00Z\n      reason: write it\n---\n")
	body := artifact.PlacePartOf("# "+id+"\n\n"+text, chain)
	return header.String() + body
}

func (f *fixture) tree(t *testing.T) Tree {
	t.Helper()
	for relative, content := range f.files {
		location := filepath.Join(f.root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(location), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(location, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	set, err := artifact.Store{
		RepositoryRoot: f.root,
		Homes:          []string{"docs/designs", "docs/decisions", "docs/parts", "docs/guides"},
		Overview:       "docs/overview.md",
		History:        "docs/history",
	}.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	tree, err := Read(f.root, set)
	if err != nil {
		t.Fatalf("Read() error = %v", err)
	}
	return tree
}

func rules(findings []Finding) []Rule {
	var named []Rule
	for _, finding := range findings {
		named = append(named, finding.Rule)
	}
	return named
}

func hasRule(findings []Finding, rule Rule) bool {
	for _, finding := range findings {
		if finding.Rule == rule {
			return true
		}
	}
	return false
}

var tracked = []string{"internal/queue/order.go", "internal/queue/order_test.go", "internal/other/x.go", "internal/other/testdata/y.go", "docs/parts/merge-queue.md"}

func TestAPlacedTreeThatHoldsEveryRuleFailsNothing(t *testing.T) {
	t.Parallel()

	report := Check(newFixture(t).tree(t), tracked, History{})
	if !report.Placed || len(report.Findings) != 0 {
		t.Fatalf("report = %+v", report)
	}
	if report.Uncovered != 1 {
		t.Fatalf("uncovered = %d, want 1: internal/other/x.go alone, tests and testdata left out", report.Uncovered)
	}
}

func TestWhileADocumentIsUnplacedTheTreeRulesAreReportedAndFailNothing(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.put("docs/designs/loose.md", "loose", "design", "", nil, "Not placed yet.\n")
	f.put("docs/designs/big.md", "big", "design", "merge-queue", nil, strings.Repeat("x", LowerLimit+1))
	report := Check(f.tree(t), tracked, History{})
	if report.Placed || strings.Join(report.Unplaced, ",") != "loose" {
		t.Fatalf("placed = %v, unplaced = %v", report.Placed, report.Unplaced)
	}
	if !hasRule(report.Findings, RuleSize) || len(report.Failing()) != 0 {
		t.Fatalf("findings = %v, failing = %v", report.Findings, report.Failing())
	}
}

func TestOnceEveryDocumentIsPlacedEachTreeRuleFails(t *testing.T) {
	t.Parallel()

	cases := map[Rule]func(f *fixture){
		RuleParent: func(f *fixture) {
			f.put("docs/designs/orphan.md", "orphan", "design", "nothing-here", nil, "Words.\n")
		},
		RuleLoop: func(f *fixture) {
			f.put("docs/designs/a.md", "a", "design", "b", nil, "[b](b.md)\n")
			f.put("docs/designs/b.md", "b", "design", "a", nil, "[a](a.md)\n")
		},
		RuleReachable: func(f *fixture) {
			f.put("docs/designs/a.md", "a", "design", "b", nil, "[c](c.md)\n")
			f.put("docs/designs/b.md", "b", "design", "a", nil, "[a](a.md)\n")
			f.put("docs/designs/c.md", "c", "design", "a", nil, "Words.\n")
		},
		RuleSize: func(f *fixture) {
			f.put("docs/overview.md", "overview", "overview", "", nil, "[The merge queue](parts/merge-queue.md)\n"+strings.Repeat("x", OverviewLimit))
		},
		RuleCovers: func(f *fixture) {
			// A part under a part is held to its parent's covers.
			f.put("docs/parts/merge-queue.md", "merge-queue", "part", "overview", []string{"internal/queue"},
				partBody("[The queue design](../designs/queue.md) says why. [Inner](inner.md) too.\n"))
			f.put("docs/parts/inner.md", "inner", "part", "merge-queue", []string{"internal/other"}, partBody(""))
		},
		RuleCoveredTwice: func(f *fixture) {
			// Two equally specific entries: the same folder in both.
			f.put("docs/parts/other.md", "other", "part", "overview", []string{"internal/queue"}, partBody(""))
			f.put("docs/overview.md", "overview", "overview", "", nil, "[q](parts/merge-queue.md) [o](parts/other.md)\n")
		},
	}
	for rule, change := range cases {
		t.Run(string(rule), func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			change(f)
			report := Check(f.tree(t), tracked, History{})
			if !report.Placed {
				t.Fatalf("unplaced = %v", report.Unplaced)
			}
			if !hasRule(report.Failing(), rule) {
				t.Fatalf("failing = %v, want one for %q", rules(report.Failing()), rule)
			}
		})
	}
}

// A new document and its parent's line linking down to it land separately, so
// whichever lands first would break a rule: the link that a parent misses is
// listed and never fails, in this repository or any other
// (docs/designs/document-tree-for-every-project.md, decision 4).
func TestAParentMissingItsLinkDownIsReportedAndNeverFails(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.put("docs/designs/unlinked.md", "unlinked", "design", "merge-queue", nil, "Words.\n")
	report := Check(f.tree(t), tracked, History{})
	if !report.Placed || !hasRule(report.Findings, RuleChildLink) {
		t.Fatalf("placed = %v, findings = %v", report.Placed, rules(report.Findings))
	}
	if len(report.Failing()) != 0 || len(report.FailingDocuments()) != 0 {
		t.Fatalf("failing = %v, failing documents = %v", rules(report.Failing()), rules(report.FailingDocuments()))
	}
}

// A code change can make two part descriptions cover one file, so the check a
// document landing runs reports that and never fails on it, while this
// repository's own test still fails on it.
func TestTwoPartDescriptionsCoveringOneFileFailOnlyThisRepositorysTest(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.put("docs/parts/other.md", "other", "part", "overview", []string{"internal/queue"}, partBody(""))
	f.put("docs/overview.md", "overview", "overview", "", nil, "[q](parts/merge-queue.md) [o](parts/other.md)\n")
	report := Check(f.tree(t), tracked, History{})
	if !report.Placed || !hasRule(report.Failing(), RuleCoveredTwice) {
		t.Fatalf("placed = %v, failing = %v", report.Placed, rules(report.Failing()))
	}
	if hasRule(report.FailingDocuments(), RuleCoveredTwice) {
		t.Fatalf("failing documents = %v, want the rule reported only", rules(report.FailingDocuments()))
	}
}

func TestAHeaderNamingTwoParentsIsNamed(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.files["docs/designs/twice.md"] = strings.Replace(document("twice", "design", "queue", nil, nil, "Words.\n"), "parent: queue\n", "parent: queue\nparent: merge-queue\n", 1)
	report := Check(f.tree(t), tracked, History{})
	if !hasRule(report.Failing(), RuleParent) {
		t.Fatalf("failing = %v", report.Failing())
	}
}

func TestAPartOfLineThatNoLongerMatchesIsReportedOnly(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.files["docs/designs/queue.md"] = strings.Replace(f.files["docs/designs/queue.md"], "Part of: overview > merge-queue", "Part of: overview", 1)
	report := Check(f.tree(t), tracked, History{})
	if !report.Placed || !hasRule(report.Findings, RulePartOf) || len(report.Failing()) != 0 {
		t.Fatalf("findings = %v, failing = %v", report.Findings, report.Failing())
	}
}

func TestTheLevelOfADocumentSetsItsLimit(t *testing.T) {
	t.Parallel()

	tree := newFixture(t).tree(t)
	for id, want := range map[string]int{"overview": 0, "merge-queue": 1, "queue": 2} {
		node, _ := tree.Find(id)
		if got := tree.Level(node); got != want {
			t.Errorf("level of %s = %d, want %d", id, got, want)
		}
	}
	if Limit(0) != 12<<10 || Limit(1) != 16<<10 || Limit(3) != 60<<10 {
		t.Fatal("limits differ from decision 12")
	}
}

// gitRepository makes a repository at root with one commit adding
// docs/history/old.md, and returns a way to run Git in it.
func gitRepository(t *testing.T, root string) func(args ...string) {
	t.Helper()
	run := func(args ...string) {
		t.Helper()
		command := exec.Command("git", args...)
		command.Dir = root
		command.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := command.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	writeFile(t, root, "README.md", "start\n")
	run("add", ".")
	run("commit", "-q", "-m", "start")
	writeFile(t, root, "docs/history/old.md", "what was true\n")
	run("add", ".")
	run("commit", "-q", "-m", "create the history folder")
	return run
}

func writeFile(t *testing.T, root, relative, content string) {
	t.Helper()
	location := filepath.Join(root, filepath.FromSlash(relative))
	if err := os.MkdirAll(filepath.Dir(location), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(location, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func historyOf(t *testing.T, root string) History {
	t.Helper()
	return historyFrom(t, root, "")
}

// historyFrom is the history rule read with the change in hand starting at
// base, empty for none.
func historyFrom(t *testing.T, root, base string) History {
	t.Helper()
	history, err := CheckHistory(context.Background(), doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: root}, "docs/history", base)
	if err != nil {
		t.Fatalf("CheckHistory() error = %v", err)
	}
	return history
}

// revision is the commit Git names for what, in root.
func revision(t *testing.T, root, what string) string {
	t.Helper()
	command := exec.Command("git", "rev-parse", what)
	command.Dir = root
	out, err := command.Output()
	if err != nil {
		t.Fatalf("git rev-parse %s: %v", what, err)
	}
	return strings.TrimSpace(string(out))
}

func TestAddingToTheHistoryFolderPassesAndEditingOrDeletingFailsFromTheStart(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	run := gitRepository(t, root)
	addedOld := revision(t, root, "HEAD")
	writeFile(t, root, "docs/history/new.md", "a correction naming old.md\n")
	run("add", ".")
	run("commit", "-q", "-m", "add to history")
	addedNew := revision(t, root, "HEAD")
	if history := historyOf(t, root); len(history.Edits) != 0 || history.CannotTell != "" {
		t.Fatalf("an addition was read as an edit: %+v", history)
	}

	writeFile(t, root, "docs/history/old.md", "rewritten\n")
	uncommitted := historyOf(t, root)
	if len(uncommitted.Edits) != 1 || uncommitted.Edits[0].Commit != "" || uncommitted.Edits[0].Path != "docs/history/old.md" {
		t.Fatalf("an uncommitted edit = %+v", uncommitted)
	}
	run("commit", "-q", "-am", "edit history")
	run("rm", "-q", "docs/history/new.md")
	run("commit", "-q", "-m", "delete history")
	history := historyOf(t, root)
	want := []doccoverage.FolderEdit{
		{Commit: addedOld, Change: "M", Path: "docs/history/old.md"},
		{Commit: addedNew, Change: "D", Path: "docs/history/new.md"},
	}
	if !reflect.DeepEqual(history.Edits, want) {
		t.Fatalf("edits = %+v, want the edit and the deletion, each naming the commit that added it: %+v", history.Edits, want)
	}
	// An unplaced document does not hold the history rule back.
	f := newFixture(t)
	f.put("docs/designs/loose.md", "loose", "design", "", nil, "Words.\n")
	report := Check(f.tree(t), tracked, history)
	if report.Placed || len(report.Failing()) != 2 || report.Failing()[0].Rule != RuleHistory {
		t.Fatalf("failing = %v", report.Failing())
	}
	for _, finding := range report.Failing() {
		if !strings.Contains(finding.Detail, addedOld) && !strings.Contains(finding.Detail, addedNew) {
			t.Errorf("finding %q does not name the commit that added the file", finding)
		}
	}
}

func TestAnEditPutBackExactlyPasses(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	run := gitRepository(t, root)
	writeFile(t, root, "docs/history/old.md", "rewritten\n")
	run("commit", "-q", "-am", "edit history")
	if history := historyOf(t, root); len(history.Edits) != 1 {
		t.Fatalf("the edit was not found: %+v", history)
	}
	writeFile(t, root, "docs/history/old.md", "what was true\n")
	run("commit", "-q", "-am", "put it back")
	if history := historyOf(t, root); len(history.Edits) != 0 || history.CannotTell != "" {
		t.Fatalf("an edit put back exactly still fails: %+v", history)
	}
}

func TestAChangeMayFinishAFileItAddsOverSeveralOfItsOwnCommits(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	run := gitRepository(t, root)
	addedOld := revision(t, root, "HEAD")
	run("checkout", "-q", "-b", "work")
	writeFile(t, root, "docs/history/run.md", "figures to come\n")
	run("add", ".")
	run("commit", "-q", "-m", "saved before the figures were filled in")
	writeFile(t, root, "docs/history/run.md", "the figures\n")
	run("commit", "-q", "-am", "the figures")
	writeFile(t, root, "docs/history/run.md", "the figures, read again\n")

	git := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: root}
	base := ChangeBase(context.Background(), git)
	if base != addedOld {
		t.Fatalf("ChangeBase() = %q, want the commit main stands at, %s", base, addedOld)
	}
	if history := historyFrom(t, root, base); len(history.Edits) != 0 {
		t.Fatalf("the change's own file was judged commit by commit: %+v", history)
	}
	// Judged with no base, the file's own adding commit is what it must hold.
	if history := historyFrom(t, root, ""); len(history.Edits) != 2 {
		t.Fatalf("with no base, edits = %+v, want the committed and the uncommitted change", history.Edits)
	}

	// A file that was there before the change is still held to its adding commit.
	run("commit", "-q", "-am", "read again")
	writeFile(t, root, "docs/history/old.md", "rewritten\n")
	run("commit", "-q", "-am", "edit an older account")
	history := historyFrom(t, root, base)
	if want := []doccoverage.FolderEdit{{Commit: addedOld, Change: "M", Path: "docs/history/old.md"}}; !reflect.DeepEqual(history.Edits, want) {
		t.Fatalf("edits = %+v, want %+v", history.Edits, want)
	}
	writeFile(t, root, "docs/history/old.md", "what was true\n")
	run("commit", "-q", "-am", "put it back")

	// Landed with a merge, the landing is what added the file on main, so main
	// holds what it added.
	run("checkout", "-q", "main")
	run("merge", "-q", "--no-ff", "-m", "land the change", "work")
	landed := ChangeBase(context.Background(), git)
	if landed != revision(t, root, "HEAD") {
		t.Fatalf("on main, ChangeBase() = %q, want HEAD", landed)
	}
	if history := historyFrom(t, root, landed); len(history.Edits) != 0 || history.CannotTell != "" {
		t.Fatalf("after landing, history = %+v", history)
	}
}

// runCommits commits a file added under docs/history in one commit and
// finished in the next, both naming run-a, on a branch named work, with what
// between them commits whatever lies between; it returns the adding commit.
func runCommits(t *testing.T, root string, run func(args ...string), between func()) string {
	t.Helper()
	run("checkout", "-q", "-b", "work")
	writeFile(t, root, "docs/history/run.md", "figures to come\n")
	run("add", ".")
	run("commit", "-q", "-m", "saved before the figures were filled in", "-m", "Run: run-a")
	added := revision(t, root, "HEAD")
	between()
	writeFile(t, root, "docs/history/run.md", "the figures\n")
	run("commit", "-q", "-am", "the figures", "-m", "Run: run-a")
	return added
}

// editOnlyRunMD is the history rule's finding for an edit of run.md alone,
// naming the commit that added it.
func editOnlyRunMD(added string) []doccoverage.FolderEdit {
	return []doccoverage.FolderEdit{{Commit: added, Change: "M", Path: "docs/history/run.md"}}
}

func TestATargetMovedStraightOntoARunsCommitsJudgesTheFileAgainstTheRunsLastCommit(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	run := gitRepository(t, root)
	added := runCommits(t, root, run, func() {})
	run("checkout", "-q", "main")
	run("merge", "-q", "--ff-only", "work")
	git := doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: root}
	if history := historyFrom(t, root, ChangeBase(context.Background(), git)); len(history.Edits) != 0 || history.CannotTell != "" {
		t.Fatalf("on the target, a file the run finished in its own later commit was read as edited: %+v", history)
	}

	// A later, unrelated change still passes.
	writeFile(t, root, "README.md", "later\n")
	run("commit", "-q", "-am", "an unrelated change", "-m", "Run: run-c")
	if history := historyOf(t, root); len(history.Edits) != 0 {
		t.Fatalf("after an unrelated change, history = %+v", history)
	}

	// A later landing naming another run, or naming none, may not edit it, and
	// neither may the same run once another landing came between.
	for _, message := range [][]string{{"-m", "edit it", "-m", "Run: run-b"}, {"-m", "edit it by hand"}, {"-m", "edit it again", "-m", "Run: run-a"}} {
		writeFile(t, root, "docs/history/run.md", "rewritten\n")
		run(append([]string{"commit", "-q", "-a"}, message...)...)
		if history := historyOf(t, root); !reflect.DeepEqual(history.Edits, editOnlyRunMD(added)) {
			t.Fatalf("after %v, edits = %+v, want %+v", message, history.Edits, editOnlyRunMD(added))
		}
		run("reset", "-q", "--hard", "HEAD^")
	}
}

func TestACommitNamingNoRunBetweenARunsCommitsEndsItsLanding(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	run := gitRepository(t, root)
	added := runCommits(t, root, run, func() {
		writeFile(t, root, "README.md", "a person's change\n")
		run("commit", "-q", "-am", "a person's change")
	})
	run("checkout", "-q", "main")
	run("merge", "-q", "--ff-only", "work")
	history := historyOf(t, root)
	if !reflect.DeepEqual(history.Edits, editOnlyRunMD(added)) {
		t.Fatalf("edits = %+v, want %+v", history.Edits, editOnlyRunMD(added))
	}
	report := Check(newFixture(t).tree(t), tracked, history)
	if failing := report.Failing(); len(failing) != 1 || !strings.Contains(fmt.Sprint(failing[0]), "docs/history/run.md") || !strings.Contains(fmt.Sprint(failing[0]), added) {
		t.Fatalf("failing = %v, want one finding naming docs/history/run.md and %s", failing, added)
	}
}

func TestALandingByAMergeCommitIsJudgedAsBefore(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	run := gitRepository(t, root)
	runCommits(t, root, run, func() {})
	run("checkout", "-q", "main")
	run("merge", "-q", "--no-ff", "-m", "land the change", "-m", "Run: run-a", "work")
	landing := revision(t, root, "HEAD")
	if history := historyOf(t, root); len(history.Edits) != 0 || history.CannotTell != "" {
		t.Fatalf("after a merge landing, history = %+v", history)
	}
	for _, message := range [][]string{{"-m", "edit it", "-m", "Run: run-b"}, {"-m", "edit it by hand"}} {
		writeFile(t, root, "docs/history/run.md", "rewritten\n")
		run(append([]string{"commit", "-q", "-a"}, message...)...)
		if history := historyOf(t, root); !reflect.DeepEqual(history.Edits, editOnlyRunMD(landing)) {
			t.Fatalf("after %v, edits = %+v, want the edit naming the merge that landed the file: %+v", message, history.Edits, editOnlyRunMD(landing))
		}
		run("reset", "-q", "--hard", "HEAD^")
	}
}

func TestAShallowCloneWithoutTheAddingCommitSaysItCouldNotTell(t *testing.T) {
	t.Parallel()

	origin := t.TempDir()
	run := gitRepository(t, origin)
	writeFile(t, origin, "docs/history/old.md", "rewritten\n")
	run("commit", "-q", "-am", "edit history")
	clone := filepath.Join(t.TempDir(), "clone")
	run("clone", "-q", "--depth", "1", "file://"+origin, clone)
	history := historyOf(t, clone)
	if !strings.Contains(history.CannotTell, "docs/history/old.md") || len(history.Edits) != 0 {
		t.Fatalf("history = %+v, want could not tell for old.md", history)
	}
	if report := Check(newFixture(t).tree(t), tracked, history); report.HistoryCannotTell == "" || len(report.Failing()) != 0 {
		t.Fatalf("report = %+v", report)
	}
	// An uncommitted change is still read.
	writeFile(t, clone, "docs/history/old.md", "rewritten again\n")
	if history := historyOf(t, clone); len(history.Edits) != 1 || history.Edits[0].Commit != "" {
		t.Fatalf("an uncommitted edit on a shallow clone = %+v", history)
	}
}

func TestAFolderNeverCreatedHasNothingToCheck(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	run := gitRepository(t, root)
	run("rm", "-rq", "docs/history")
	run("commit", "-q", "-m", "drop it")
	history, err := CheckHistory(context.Background(), doccoverage.Git{Process: execution.OSProcessRunner{}, Directory: root}, "docs/elsewhere", "")
	if err != nil || len(history.Edits) != 0 || history.CannotTell != "" {
		t.Fatalf("history = %+v, err = %v", history, err)
	}
}

// Where two part descriptions both cover a file, the more specific entry
// decides which one covers it: a file beats a pattern, a pattern beats a
// folder, and a deeper folder beats a shallower one. Only two equally specific
// entries break the rule that no file is covered twice.
func TestTheMostSpecificCoversEntryDecidesWhichPartCoversAFile(t *testing.T) {
	t.Parallel()

	files := []string{"internal/queue/order.go", "internal/queue/order_more.go", "internal/queue/deep/order.go", "internal/queue/other.go"}
	cases := []struct {
		name         string
		first, other []string
		twice        bool
	}{
		{"a pattern beats a folder", []string{"internal/queue"}, []string{"internal/queue/order*.go"}, false},
		{"a file beats a pattern", []string{"internal/queue/order*.go"}, []string{"internal/queue/order.go"}, false},
		{"a deeper folder beats a shallower one", []string{"internal"}, []string{"internal/queue"}, false},
		{"two equal patterns share a file", []string{"internal/queue/order*.go"}, []string{"internal/queue/*.go"}, true},
		{"the same file twice", []string{"internal/queue/order.go"}, []string{"internal/queue/order.go"}, true},
	}
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.put("docs/parts/merge-queue.md", "merge-queue", "part", "overview", each.first, partBody("[The queue design](../designs/queue.md) says why.\n"))
			f.put("docs/designs/queue.md", "queue", "design", "merge-queue", nil, "What was decided.\n")
			f.put("docs/parts/other.md", "other", "part", "overview", each.other, partBody(""))
			f.put("docs/overview.md", "overview", "overview", "", nil, "[q](parts/merge-queue.md) [o](parts/other.md)\n")
			report := Check(f.tree(t), files, History{})
			if got := hasRule(report.Findings, RuleCoveredTwice); got != each.twice {
				t.Fatalf("findings = %v, want covered twice %v", report.Findings, each.twice)
			}
		})
	}
}

// A guide's covers, and those of a design or decision directly under a part
// description, may reach past the part's, because they say which documents are
// read again when that code changes rather than which part a file belongs to; a
// part under a part, and a design under a design, covering the same code are
// still held to their parent's covers (documents-pass, decision 11).
func TestOnlyAPartOrADocumentSplitFromAnotherIsHeldToItsParentsCovers(t *testing.T) {
	t.Parallel()

	for _, each := range []struct {
		name, kind, path, parent string
		reported                 bool
	}{
		{name: "guide under a part", kind: "guide", path: "docs/guides/queue-settings.md", parent: "merge-queue", reported: false},
		{name: "design under a part", kind: "design", path: "docs/designs/queue-settings.md", parent: "merge-queue", reported: false},
		{name: "decision under a part", kind: "decision", path: "docs/decisions/queue-settings.md", parent: "merge-queue", reported: false},
		{name: "part under a part", kind: "part", path: "docs/parts/queue-settings.md", parent: "merge-queue", reported: true},
		{name: "design under a design", kind: "design", path: "docs/designs/queue-settings.md", parent: "queue", reported: true},
	} {
		t.Run(each.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			if each.parent == "queue" {
				f.put("docs/designs/queue.md", "queue", "design", "merge-queue", []string{"internal/queue/order.go"},
					"What was decided. [Settings](../"+strings.TrimPrefix(each.path, "docs/")+") says how.\n")
			} else {
				f.put("docs/parts/merge-queue.md", "merge-queue", "part", "overview", []string{"internal/queue"},
					partBody("[The queue design](../designs/queue.md) says why. [Settings](../"+strings.TrimPrefix(each.path, "docs/")+") says how.\n"))
			}
			text := "How to set it.\n"
			if each.kind == "part" {
				text = partBody("")
			}
			f.put(each.path, "queue-settings", each.kind, each.parent, []string{"internal/queue/order.go", "internal/orchestrator"}, text)
			report := Check(f.tree(t), tracked, History{})
			if !report.Placed {
				t.Fatalf("unplaced = %v", report.Unplaced)
			}
			if got := hasRule(report.Failing(), RuleCovers); got != each.reported {
				t.Fatalf("findings = %v, want a covers finding %v", report.Findings, each.reported)
			}
			if !each.reported && len(report.Findings) != 0 {
				t.Fatalf("findings = %v, want none", report.Findings)
			}
		})
	}
}

// A pattern covers only the files directly in its folder that it matches, so
// a file in a folder below, or one it does not match, is still uncovered.
func TestAPatternCoversOnlyTheFilesDirectlyInItsFolderThatItMatches(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.put("docs/parts/merge-queue.md", "merge-queue", "part", "overview", []string{"internal/queue/order*.go"}, partBody("[The queue design](../designs/queue.md) says why.\n"))
	f.put("docs/designs/queue.md", "queue", "design", "merge-queue", []string{"internal/queue/order.go"}, "What was decided.\n")
	files := []string{"internal/queue/order.go", "internal/queue/order_more.go", "internal/queue/deep/order_x.go", "internal/queue/other.go"}
	report := Check(f.tree(t), files, History{})
	if report.Uncovered != 2 {
		t.Fatalf("uncovered = %d, want 2 (the file below and the one not matched)", report.Uncovered)
	}
	if hasRule(report.Findings, RuleCovers) {
		t.Fatalf("findings = %v; a file the parent's pattern matches is inside what the parent covers", report.Findings)
	}
}

// confirmed is a confirmed document as a landing would write it, read from the
// fixture's own text for it.
func (f *fixture) confirmed(t *testing.T, relative, id, kind, parent string, covers []string, text string) artifact.ConfirmedDocument {
	t.Helper()
	content := document(id, kind, parent, covers, f.chain(parent), text)
	recorded := artifact.Artifact{ID: id, Kind: artifact.Kind(kind), Path: relative, Parent: parent, Covers: covers, Status: artifact.StatusActive}
	return artifact.ConfirmedDocument{Artifact: recorded, Content: content}
}

// A confirmed document is judged by what its landing adds to the tree's
// failures: each tree rule the landing run's document check would fail on is
// found before the run, and a document that keeps the tree whole adds nothing.
func TestIntroducedNamesWhatAConfirmedDocumentWouldBreak(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		change func(f *fixture) []artifact.ConfirmedDocument
		rule   Rule
		path   string
	}{
		"a child covering code its parent does not": {
			change: func(f *fixture) []artifact.ConfirmedDocument {
				return []artifact.ConfirmedDocument{f.confirmed(t, "docs/parts/merge-queue.md", "merge-queue", "part", "overview",
					[]string{"internal/queue"}, partBody("[The queue design](../designs/queue.md) says why. [Inner](inner.md) too.\n")),
					f.confirmed(t, "docs/parts/inner.md", "inner", "part", "merge-queue", []string{"internal/other"}, partBody(""))}
			},
			rule: RuleCovers, path: "docs/parts/inner.md",
		},
		"a parent that stops covering what its child covers": {
			change: func(f *fixture) []artifact.ConfirmedDocument {
				f.put("docs/parts/merge-queue.md", "merge-queue", "part", "overview", []string{"internal/queue"},
					partBody("[The queue design](../designs/queue.md) says why. [Inner](inner.md) too.\n"))
				f.put("docs/parts/inner.md", "inner", "part", "merge-queue", []string{"internal/queue/order.go"}, partBody(""))
				return []artifact.ConfirmedDocument{f.confirmed(t, "docs/parts/merge-queue.md", "merge-queue", "part", "overview",
					[]string{"internal/queue/other.go"}, partBody("[The queue design](../designs/queue.md) says why. [Inner](inner.md) too.\n"))}
			},
			rule: RuleCovers, path: "docs/parts/inner.md",
		},
		"a document over its level's size": {
			change: func(f *fixture) []artifact.ConfirmedDocument {
				return []artifact.ConfirmedDocument{f.confirmed(t, "docs/designs/queue.md", "queue", "design", "merge-queue",
					[]string{"internal/queue/order.go"}, strings.Repeat("x", LowerLimit+1))}
			},
			rule: RuleSize, path: "docs/designs/queue.md",
		},
		"a part covering a file another part covers": {
			change: func(f *fixture) []artifact.ConfirmedDocument {
				f.put("docs/overview.md", "overview", "overview", "", nil, "[q](parts/merge-queue.md) [o](parts/other.md)\n")
				f.put("docs/parts/other.md", "other", "part", "overview", []string{"internal/other"}, partBody(""))
				return []artifact.ConfirmedDocument{f.confirmed(t, "docs/parts/other.md", "other", "part", "overview",
					[]string{"internal/other", "internal/queue"}, partBody(""))}
			},
			rule: RuleCoveredTwice, path: "docs/parts/merge-queue.md",
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			documents := c.change(f)
			before := f.tree(t)
			after := before
			for _, confirmed := range documents {
				var err error
				if after, err = after.WithDocument(f.root, confirmed); err != nil {
					t.Fatalf("WithDocument() error = %v", err)
				}
			}
			introduced := Introduced(Check(before, tracked, History{}), Check(after, tracked, History{}))
			if len(introduced) != 1 || introduced[0].Rule != c.rule || introduced[0].Path != c.path {
				t.Fatalf("introduced = %v, want one %q finding on %s", introduced, c.rule, c.path)
			}
			if len(Check(before, tracked, History{}).Failing()) != 0 {
				t.Fatalf("the tree failed before the document: %v", Check(before, tracked, History{}).Failing())
			}
		})
	}
}

func TestADocumentThatKeepsTheTreeWholeIntroducesNothing(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	before := f.tree(t)
	after, err := before.WithDocument(f.root, f.confirmed(t, "docs/designs/queue.md", "queue", "design", "merge-queue",
		[]string{"internal/queue/order.go"}, "What was decided, and now why.\n"))
	if err != nil {
		t.Fatalf("WithDocument() error = %v", err)
	}
	if introduced := Introduced(Check(before, tracked, History{}), Check(after, tracked, History{})); len(introduced) != 0 {
		t.Fatalf("introduced = %v, want none", introduced)
	}
	if len(after.Nodes) != len(before.Nodes) {
		t.Fatalf("a revision changed the number of documents from %d to %d", len(before.Nodes), len(after.Nodes))
	}
}

// What already failed without the document is not the document's to answer
// for, so a size finding already standing is not found again for a document
// that only changes its size.
func TestAFailureThatStoodBeforeTheDocumentIsNotIntroduced(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.put("docs/designs/queue.md", "queue", "design", "merge-queue", []string{"internal/queue/order.go"}, strings.Repeat("x", LowerLimit+1))
	before := f.tree(t)
	after, err := before.WithDocument(f.root, f.confirmed(t, "docs/designs/queue.md", "queue", "design", "merge-queue",
		[]string{"internal/queue/order.go"}, strings.Repeat("x", LowerLimit+2)))
	if err != nil {
		t.Fatalf("WithDocument() error = %v", err)
	}
	if introduced := Introduced(Check(before, tracked, History{}), Check(after, tracked, History{})); len(introduced) != 0 {
		t.Fatalf("introduced = %v, want none", introduced)
	}
}
