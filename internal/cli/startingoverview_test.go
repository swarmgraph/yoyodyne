package cli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
)

// Setup in an empty repository whose project is not Go writes the starting
// overview, names `yoyo artifact check` as the project's document check and
// leaves its checks as detection found them, and `yoyo artifact check` then
// passes with the overview present and naming no parent
// (docs/designs/document-tree-for-every-project.md, decisions 2 and 3).
func TestSetupInAProjectInAnotherLanguageWritesAnOverviewThatArtifactCheckPasses(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	// A Node project and nothing else: no Makefile, nothing in Go.
	if err := os.Remove(filepath.Join(world.project, "Makefile")); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}
	if err := os.WriteFile(filepath.Join(world.project, "package.json"), []byte(`{"name":"calc","scripts":{"test":"node --test"}}`+"\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
	world.answers = "\n\n"
	report := world.walk()

	if step := world.step(report, stepOverview); step.Status != setupAlready && step.Status != setupDone {
		t.Fatalf("overview step = %s (%s), want the overview there", step.Status, step.Summary)
	}
	overviewPath := filepath.Join(world.project, filepath.FromSlash(config.DefaultOverview))
	content, err := os.ReadFile(overviewPath)
	if err != nil {
		t.Fatalf("setup wrote no overview: %v", err)
	}
	page, err := artifact.ParseDocument(content)
	if err != nil {
		t.Fatalf("the starting overview does not parse: %v\n%s", err, content)
	}
	if page.Kind != artifact.KindOverview || page.Title != "calc" || page.Parent != "" || len(page.Covers) != 0 {
		t.Fatalf("starting overview = kind %q, title %q, parent %q, covers %v", page.Kind, page.Title, page.Parent, page.Covers)
	}
	if !page.IsSetupOverview() {
		t.Fatalf("the starting overview is not recognised as setup's page:\n%s", content)
	}
	if summary, ok := page.Summary(); !ok || summary.Approved == nil || summary.Approved.By != artifact.ApproverOperator {
		t.Fatalf("the starting overview is not recorded as approved by the operator:\n%s", content)
	}
	if !strings.Contains(string(content), "](product/README.md)") {
		t.Fatalf("the starting overview does not link to the product home's index:\n%s", content)
	}

	configPath := filepath.Join(world.project, config.DirectoryName, config.FileName)
	loaded, err := config.Load(configPath)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if !slices.Equal(loaded.DocumentChecks, []string{config.DefaultDocumentCheck}) {
		t.Fatalf("document_checks = %q, want only %q", loaded.DocumentChecks, config.DefaultDocumentCheck)
	}
	if slices.Contains(loaded.Checks, config.DefaultDocumentCheck) {
		t.Fatalf("checks = %q, want yoyo artifact check left out of them", loaded.Checks)
	}
	if want := config.DetectChecks(world.project).Commands(); !slices.Equal(loaded.Checks, want) {
		t.Fatalf("checks = %q, want what detection found, %q", loaded.Checks, want)
	}

	// The check reads Git for the history folder, so the project is committed.
	gitIn(t, world.project, "init", "-q", "-b", "main")
	gitIn(t, world.project, "add", "-A")
	gitIn(t, world.project, "commit", "-q", "-m", "setup")
	checked, code := checkTreeJSON(t, configPath)
	if code != 0 || len(checked.Defects) != 0 || !checked.TreePlaced {
		t.Fatalf("yoyo artifact check after setup: code = %d, report = %+v", code, checked)
	}
}

// An overview already there is somebody's document: init leaves it byte for
// byte, `--force` included, and setup reports it as already there.
func TestSetupAndInitLeaveAnExistingOverviewAsItIs(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	overviewPath := filepath.Join(world.project, filepath.FromSlash(config.DefaultOverview))
	theirs := "---\nid: overview\n---\n# Ours\n\nWritten by hand, and not setup's to replace.\n"
	if err := os.MkdirAll(filepath.Dir(overviewPath), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(overviewPath, []byte(theirs), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	world.answers = "\n\n"
	report := world.walk()
	if step := world.step(report, stepOverview); step.Status != setupAlready {
		t.Fatalf("overview step = %s (%s), want the existing overview left alone", step.Status, step.Summary)
	}
	if _, err := initializeProject(initializeOptions{Directory: world.project, ProductID: "calc", Force: true}); err != nil {
		t.Fatalf("initializeProject(--force) error = %v", err)
	}
	content, err := os.ReadFile(overviewPath)
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if string(content) != theirs {
		t.Fatalf("an existing overview was changed:\n%s", content)
	}
}

// A setup walk that finds the overview gone writes it again, asking first, and
// a second walk finds it there and asks nothing about it.
func TestSetupWritesAMissingOverviewAndThenLeavesIt(t *testing.T) {
	t.Parallel()

	world := newSetupWorld(t)
	world.answers = "\n\n"
	world.walk()
	overviewPath := filepath.Join(world.project, filepath.FromSlash(config.DefaultOverview))
	if err := os.Remove(overviewPath); err != nil {
		t.Fatalf("Remove() error = %v", err)
	}

	world.answers = "y\nn\n" // write the overview, and leave reporting off
	report := world.walk()
	if step := world.step(report, stepOverview); step.Status != setupDone {
		t.Fatalf("overview step = %s (%s), want it written", step.Status, step.Summary)
	}
	if _, err := os.Stat(overviewPath); err != nil {
		t.Fatalf("setup wrote no overview: %v", err)
	}

	world.answers = "n\n"
	again := world.walk()
	if step := world.step(again, stepOverview); step.Status != setupAlready {
		t.Fatalf("overview step = %s (%s) on a second walk, want it left alone", step.Status, step.Summary)
	}
}

// The link to the product home's index is relative to the overview's folder,
// wherever the project files its specifications.
func TestTheStartingOverviewLinksToTheProductHomeWhereverItIs(t *testing.T) {
	t.Parallel()

	for specifications, want := range map[string]string{
		"":              "product/README.md",
		"docs/product":  "product/README.md",
		"docs/intent/":  "intent/README.md",
		"specs/product": "../specs/product/README.md",
	} {
		if got := productIndexLink(config.Product{Specifications: specifications}); got != want {
			t.Errorf("productIndexLink(%q) = %q, want %q", specifications, got, want)
		}
	}
	content, err := artifact.StartingOverview("calc", "product/README.md", time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("StartingOverview() error = %v", err)
	}
	body, err := artifact.DocumentBody(content)
	if err != nil {
		t.Fatalf("DocumentBody() error = %v", err)
	}
	if !strings.HasPrefix(body, "# calc\n") || !strings.Contains(body, "not written yet") {
		t.Fatalf("starting overview body = %q", body)
	}
}
