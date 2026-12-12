package cli

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
)

// treeProject is a project in Git holding the index at the door of every home
// and the documents given, committed, with no code in any language but a
// plain file for part descriptions to cover. Nothing in it is Go.
func treeProject(t *testing.T, documents map[string]string) (string, string) {
	t.Helper()
	configPath := writeConfig(t, validConfig)
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	writeHomeIndexes(t, configPath)
	writeArtifact(t, project, "src/queue/order.txt", "the queue\n")
	for relative, content := range documents {
		writeArtifact(t, project, relative, content)
	}
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "documents")
	return configPath, project
}

// partWithSections is a part description's six sections, then extra.
func partWithSections(extra string) string {
	var part strings.Builder
	for _, section := range artifact.PartSections() {
		part.WriteString("## " + section + "\n\nWords.\n\n")
	}
	return part.String() + extra
}

// checkTreeJSON runs `yoyo artifact check --json` and reads its report.
func checkTreeJSON(t *testing.T, configPath string) (governedCheck, int) {
	t.Helper()
	stdout, stderr, code := runCLI(t, "artifact", "check", "--config", configPath, "--json")
	var report governedCheck
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("check --json stdout = %q, stderr = %q: %v", stdout, stderr, err)
	}
	return report, code
}

// withRule is the entries naming rule.
func withRule(entries []governedDefect, rule doctree.Rule) []governedDefect {
	var named []governedDefect
	for _, entry := range entries {
		if strings.Contains(entry.Detail, "(rule: "+string(rule)+")") {
			named = append(named, entry)
		}
	}
	return named
}

const overviewOnly = "[The product home](product/README.md)\n"

// overviewAndBrief is an overview linking down to the brief, and the brief
// placed under it, so a design supporting the brief traces to it.
func overviewAndBrief(documents map[string]string) map[string]string {
	documents["docs/overview.md"] = placedDocument("overview", "overview", "", nil, nil, overviewOnly+"[The brief](product/brief.md)\n")
	documents["docs/product/brief.md"] = placedDocument("brief", "brief", "overview", nil, []string{"overview"}, briefStatingOneGoal)
	return documents
}

// designUnder is a design supporting the brief, under parent.
func designUnder(id, parent string) string {
	var chain []string
	if parent != "" {
		chain = []string{parent}
	}
	return strings.Replace(placedDocument(id, "design", parent, nil, chain, "Decided.\n"), "status: ", "supports:\n    - brief\nstatus: ", 1)
}

// A new project holding only the overview setup writes passes: the overview
// names no parent, and nothing else is there to place.
func TestArtifactCheckPassesAProjectHoldingOnlyAnOverview(t *testing.T) {
	t.Parallel()

	configPath, _ := treeProject(t, map[string]string{
		"docs/overview.md": placedDocument("overview", "overview", "", nil, nil, overviewOnly),
	})
	report, code := checkTreeJSON(t, configPath)
	if code != 0 || len(report.Defects) != 0 || len(report.Reported) != 0 || !report.TreePlaced {
		t.Fatalf("check code = %d, report = %+v", code, report)
	}
	stdout, stderr, code := runCLI(t, "artifact", "check", "--config", configPath)
	if code != 0 || !strings.Contains(stdout, "well-formed") || strings.Contains(stderr, "document tree") {
		t.Fatalf("check code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
}

// Once the overview is the only other document, the tree is placed and its
// rules fail: a design whose parent is no document fails, naming the role that
// owns it. A design naming no parent at all is a document still to place, and
// while one is, only the history rule fails (decision 2 of the design for a
// document tree for every project).
func TestArtifactCheckFailsADesignWithNoParentOnceTheOverviewIsTheOnlyOtherDocument(t *testing.T) {
	t.Parallel()

	configPath, _ := treeProject(t, overviewAndBrief(map[string]string{
		"docs/designs/lost.md": designUnder("lost", "nowhere"),
	}))
	report, code := checkTreeJSON(t, configPath)
	failed := withRule(report.Defects, doctree.RuleParent)
	if code != 1 || !report.TreePlaced || len(report.Defects) != 1 || len(failed) != 1 || failed[0].Path != "docs/designs/lost.md" {
		t.Fatalf("check code = %d, report = %+v", code, report)
	}
	if failed[0].Owner != "architect" || !strings.Contains(failed[0].Detail, "the architect owns this document") {
		t.Fatalf("the finding does not name the architect as the owner: %+v", failed[0])
	}

	configPath, _ = treeProject(t, overviewAndBrief(map[string]string{
		"docs/designs/loose.md": designUnder("loose", ""),
	}))
	report, code = checkTreeJSON(t, configPath)
	if code != 0 || report.TreePlaced || strings.Join(report.Unplaced, ",") != "loose" {
		t.Fatalf("an unplaced design: check code = %d, report = %+v", code, report)
	}
}

// While a document is still to place, every tree rule but the history rule is
// reported and fails nothing, and the output says how many are left; an
// edited file in the history folder fails from the start.
func TestArtifactCheckWithUnplacedDocumentsFailsOnlyOnAnEditedHistoryFile(t *testing.T) {
	t.Parallel()

	configPath, project := treeProject(t, overviewAndBrief(map[string]string{
		"docs/designs/loose.md":               designUnder("loose", ""),
		"docs/designs/lost.md":                designUnder("lost", "nowhere"),
		"docs/history/diagnoses/old-cause.md": "# An old diagnosis\n\nWhat was found.\n",
	}))

	report, code := checkTreeJSON(t, configPath)
	if code != 0 || report.TreePlaced || len(withRule(report.Reported, doctree.RuleParent)) != 1 {
		t.Fatalf("before the history edit: check code = %d, report = %+v", code, report)
	}

	writeArtifact(t, project, "docs/history/diagnoses/old-cause.md", "# An old diagnosis\n\nWhat was found, rewritten.\n")
	gitIn(t, project, "commit", "-q", "-am", "rewrite history")
	report, code = checkTreeJSON(t, configPath)
	if code != 1 || len(report.Defects) != 1 || report.Defects[0].Path != "docs/history/diagnoses/old-cause.md" ||
		len(withRule(report.Defects, doctree.RuleHistory)) != 1 {
		t.Fatalf("after the history edit: check code = %d, defects = %+v", code, report.Defects)
	}
	if len(withRule(report.Reported, doctree.RuleParent)) != 1 {
		t.Fatalf("the missing parent is not reported: %+v", report.Reported)
	}

	_, stderr, _ := runCLI(t, "artifact", "check", "--config", configPath)
	if !strings.Contains(stderr, "1 document still to place under a parent") {
		t.Fatalf("check does not say how many documents are still to place:\n%s", stderr)
	}
}

// A new document and its parent's line down to it land separately, so a
// parent missing that line is listed with its owner and fails nothing, in a
// fully placed tree too.
func TestArtifactCheckReportsAParentMissingItsLinkDownAndPasses(t *testing.T) {
	t.Parallel()

	configPath, _ := treeProject(t, map[string]string{
		"docs/overview.md":    placedDocument("overview", "overview", "", nil, nil, overviewOnly),
		"docs/parts/queue.md": placedDocument("queue", "part", "overview", []string{"src/queue"}, []string{"overview"}, partWithSections("")),
	})
	report, code := checkTreeJSON(t, configPath)
	missing := withRule(report.Reported, doctree.RuleChildLink)
	if code != 0 || !report.TreePlaced || len(report.Defects) != 0 || len(missing) != 1 {
		t.Fatalf("check code = %d, report = %+v", code, report)
	}
	if missing[0].Path != "docs/overview.md" || missing[0].Owner != "architect" {
		t.Fatalf("the missing link is not on the overview with its owner: %+v", missing[0])
	}
}

// A code change can leave two part descriptions covering one file, so the
// check a document landing runs reports that and passes; this repository's
// own test still fails on it (doctree.Report.Failing).
func TestArtifactCheckReportsTwoPartDescriptionsCoveringOneFileAndPasses(t *testing.T) {
	t.Parallel()

	configPath, _ := treeProject(t, map[string]string{
		"docs/overview.md":    placedDocument("overview", "overview", "", nil, nil, "[q](parts/queue.md) [o](parts/order.md)\n"),
		"docs/parts/queue.md": placedDocument("queue", "part", "overview", []string{"src/queue"}, []string{"overview"}, partWithSections("")),
		"docs/parts/order.md": placedDocument("order", "part", "overview", []string{"src/queue"}, []string{"overview"}, partWithSections("")),
	})
	report, code := checkTreeJSON(t, configPath)
	if code != 0 || !report.TreePlaced || len(report.Defects) != 0 || len(withRule(report.Reported, doctree.RuleCoveredTwice)) != 1 {
		t.Fatalf("check code = %d, report = %+v", code, report)
	}
}
