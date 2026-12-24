package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goalsStatingNothing is a goals document with a `Goals` heading and no goal
// under it, the document that once passed its own run and then failed every
// later one.
const goalsStatingNothing = "\n## Goals\n\nNothing here yet.\n"

// retiredGoalsDocument is a goals document that was retired, still on disk
// because retiring keeps the file.
func retiredGoalsDocument(id string) string {
	return "---\nid: " + id + "\nkind: goals\ntitle: Retired goals\nsupports:\n    - brief\nstatus: retired\nrevisions:\n" +
		"    - action: created\n      by: product-manager\n      at: 2026-08-17T12:00:00Z\n      reason: recorded\n" +
		"    - action: retired\n      by: product-manager\n      at: 2026-08-18T12:00:00Z\n      reason: it states no goals\n" +
		"---\n" + goalsStatingNothing
}

// sharedCheckoutWithWorktree makes a shared checkout whose governed documents
// are committed, a configuration outside it naming it by its full path, and a
// worktree added from it, and returns the configuration, the shared checkout,
// and the worktree.
func sharedCheckoutWithWorktree(t *testing.T, documents map[string]string) (configPath, shared, worktree string) {
	t.Helper()
	shared = filepath.Join(t.TempDir(), "shared")
	if err := os.MkdirAll(shared, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, shared, "init", "-q", "-b", "main")
	git(t, shared, "config", "user.email", "test@example.com")
	git(t, shared, "config", "user.name", "Test")
	git(t, shared, "config", "commit.gpgsign", "false")
	configPath = filepath.Join(t.TempDir(), ".yoyodyne.yaml")
	if err := os.WriteFile(configPath, []byte(strings.Replace(validConfig, "repository: .", "repository: "+shared, 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		t.Fatalf("loadConfiguration() error = %v", err)
	}
	if resolved.Config.Product.Repository != shared {
		t.Fatalf("the configuration names %q, want the shared checkout %q", resolved.Config.Product.Repository, shared)
	}
	writeArtifact(t, shared, "docs/product/brief.md", artifactDocument("brief", "brief", "Product brief", nil)+briefStatingOneGoal)
	writeArtifact(t, shared, "docs/product/goals/v1-goals.md",
		artifactDocument("v1-goals", "goals", "V1 goals", []string{"brief"})+oneGoalOnOneLine)
	for path, content := range documents {
		writeArtifact(t, shared, path, content)
	}
	// writeHomeIndexes writes beside the configuration; the indexes belong in
	// the checkout the documents are read from.
	writeHomeIndexes(t, configPath)
	moveIndexes(t, filepath.Dir(configPath), shared)
	git(t, shared, "add", "-A")
	git(t, shared, "commit", "-q", "-m", "documents")
	worktree = filepath.Join(t.TempDir(), "run")
	git(t, shared, "worktree", "add", "-q", "-b", "run-1", worktree)
	return configPath, shared, worktree
}

// moveIndexes moves every index writeHomeIndexes wrote under from into the
// same place under to.
func moveIndexes(t *testing.T, from, to string) {
	t.Helper()
	err := filepath.Walk(filepath.Join(from, "docs"), func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		relative, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		writeArtifact(t, to, filepath.ToSlash(relative), string(content))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// checkFrom runs the check with the working directory at directory, as a
// document landing runs it in its worktree.
func checkFrom(t *testing.T, directory, configPath string, extra ...string) (string, string, int) {
	t.Helper()
	t.Chdir(directory)
	return runCLI(t, append([]string{"artifact", "check", "--config", configPath}, extra...)...)
}

// A run's worktree is judged on its own copy, though the configuration names
// the shared checkout by its full path: a defect only the run's change carries
// fails it, where it once passed because the shared checkout was read instead.
func TestCheckInARunsWorktreeJudgesTheWorktreesOwnCopy(t *testing.T) {
	configPath, shared, worktree := sharedCheckoutWithWorktree(t, nil)

	if _, stderr, code := checkFrom(t, shared, configPath); code != 0 {
		t.Fatalf("the shared checkout is clean, yet the check exited %d: %s", code, stderr)
	}
	writeArtifact(t, worktree, "docs/product/goals/v2-goals.md",
		artifactDocument("v2-goals", "goals", "V2 goals", []string{"brief"})+goalsStatingNothing)

	_, stderr, code := checkFrom(t, worktree, configPath)
	if code != 1 {
		t.Fatalf("the worktree adds a goals document with no goals, yet the check exited %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "docs/product/goals/v2-goals.md") || !strings.Contains(stderr, "states no goals") {
		t.Fatalf("the check does not name the worktree's own defect:\n%s", stderr)
	}
	if strings.Contains(stderr, "already has") {
		t.Fatalf("the worktree's own defect is said to be the target branch's:\n%s", stderr)
	}

	stdout, _, code := checkFrom(t, worktree, configPath, "--json")
	var report governedCheck
	if err := json.Unmarshal([]byte(stdout), &report); err != nil {
		t.Fatalf("unmarshal %q: %v", stdout, err)
	}
	if code != 1 || len(report.Defects) != 1 || report.Checkout == "" || len(report.AlreadyOnTarget) != 0 {
		t.Fatalf("--json code %d = %+v, want the one defect, the worktree named, and nothing on the target branch", code, report)
	}
}

// A defect the target branch already carries is said apart from what the
// change adds and fails nothing, so a bad document already landed no longer
// fails every later document run; what the change adds still fails.
func TestCheckInARunsWorktreeSaysWhatTheTargetBranchAlreadyCarries(t *testing.T) {
	configPath, _, worktree := sharedCheckoutWithWorktree(t, map[string]string{
		"docs/product/goals/v2-goals.md": artifactDocument("v2-goals", "goals", "V2 goals", []string{"brief"}) + goalsStatingNothing,
	})

	stdout, stderr, code := checkFrom(t, worktree, configPath)
	if code != 0 {
		t.Fatalf("only the target branch carries the defect, yet the check exited %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "already has 1 defect") || !strings.Contains(stderr, "docs/product/goals/v2-goals.md") {
		t.Fatalf("the check does not say what the target branch already carries:\n%s", stderr)
	}
	if !strings.Contains(stdout, "this change adds no defect") {
		t.Fatalf("stdout = %q, want it to say the change adds none", stdout)
	}

	writeArtifact(t, worktree, "docs/designs/v2-harness.md",
		artifactDocument("v2-harness", "design", "V2 harness design", []string{"goals-nobody-wrote"}))
	_, stderr, code = checkFrom(t, worktree, configPath)
	if code != 1 {
		t.Fatalf("the change adds a defect of its own, yet the check exited %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "2 defects in the governed documents that this change adds") || !strings.Contains(stderr, "already has 1 defect") ||
		!strings.Contains(stderr, "docs/designs/v2-harness.md: dangling-reference") {
		t.Fatalf("the check does not keep the change's defect apart from the target branch's:\n%s", stderr)
	}
}

// Retiring a goals document that states no goals passes the check: a retired
// document is not held to stating goals, and the run removing the bad document
// from force is not failed for it.
func TestCheckPassesTheRetirementOfAGoalsDocumentStatingNoGoals(t *testing.T) {
	configPath, _, worktree := sharedCheckoutWithWorktree(t, map[string]string{
		"docs/product/goals/v2-goals.md": artifactDocument("v2-goals", "goals", "V2 goals", []string{"brief"}) + goalsStatingNothing,
	})
	writeArtifact(t, worktree, "docs/product/goals/v2-goals.md", retiredGoalsDocument("v2-goals"))

	stdout, stderr, code := checkFrom(t, worktree, configPath)
	if code != 0 {
		t.Fatalf("the retirement exited %d: %s", code, stderr)
	}
	if strings.Contains(stderr, "states no goals") {
		t.Fatalf("the retired document is held to stating goals:\n%s", stderr)
	}
	if !strings.Contains(stdout, "well-formed") {
		t.Fatalf("stdout = %q, want a clean report once the document is retired", stdout)
	}
}
