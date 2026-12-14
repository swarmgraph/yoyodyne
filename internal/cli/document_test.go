package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/maystart"
)

// gitIn runs Git in dir for a test, under a fixed identity and no user
// configuration.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	command := exec.Command("git", args...)
	command.Dir = dir
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.com",
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// coveringDesign is a design whose header names the code it covers and the
// commit it was last checked at.
func coveringDesign(id string, covers []string, checkedAt string) string {
	rendered := artifactDocument(id, "design", "How "+id+" works", nil)
	header := "covers:\n"
	for _, entry := range covers {
		header += "    - " + entry + "\n"
	}
	header += "checked_at: " + checkedAt + "\nbuilt: partly built\n"
	return strings.Replace(rendered, "status: ", header+"status: ", 1) + "\nProse.\n"
}

// A project whose design covers a folder is answered from the headers and
// Git alone: which document covers a file, which code nothing covers, and
// which document is behind once a change lands in the code it covers.
func TestDocumentCommandsAnswerFromHeadersAndHistory(t *testing.T) {
	t.Parallel()

	configPath := writeConfig(t, validConfig)
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	writeArtifact(t, project, "internal/queue/order.go", "package queue\n")
	writeArtifact(t, project, "internal/lease/lease.go", "package lease\n")
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "code")
	checked := gitIn(t, project, "rev-parse", "HEAD")
	writeArtifact(t, project, "docs/designs/queue.md", coveringDesign("queue", []string{"internal/queue"}, checked))
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "design")

	stdout, stderr, code := runCLI(t, "document", "covers", "internal/queue/order.go", "--config", configPath)
	if code != 0 || !strings.Contains(stdout, "  [partly built] queue (design): docs/designs/queue.md") {
		t.Fatalf("covers code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	stdout, _, code = runCLI(t, "document", "uncovered", "--config", configPath)
	// No part description exists, so both code files are uncovered, and the
	// design itself, filed in a document home, is not code.
	if code != 0 || !strings.Contains(stdout, "internal/queue/order.go") || !strings.Contains(stdout, "internal/lease/lease.go") || strings.Contains(stdout, "docs/designs/queue.md\n") {
		t.Fatalf("uncovered code = %d, stdout = %q", code, stdout)
	}
	stdout, _, code = runCLI(t, "document", "behind", "--config", configPath)
	// The code no part description covers is counted on the same list.
	if code != 0 || !strings.Contains(stdout, "is current") || !strings.Contains(stdout, "code files no part description covers; `yoyo document uncovered` lists them") {
		t.Fatalf("behind before a change code = %d, stdout = %q", code, stdout)
	}

	writeArtifact(t, project, "internal/queue/order.go", "package queue\n\nfunc Next() {}\n")
	gitIn(t, project, "commit", "-q", "-am", "change the queue")
	stdout, _, code = runCLI(t, "document", "behind", "--config", configPath)
	// The built value comes first on the line.
	if code != 0 || !strings.Contains(stdout, "[partly built] queue: needs review") || !strings.Contains(stdout, "1 commit to the code it covers") {
		t.Fatalf("behind after a change code = %d, stdout = %q", code, stdout)
	}
	// The list of documents due names the same document with what was found of
	// it, and the week's budget, and spends nothing.
	stdout, stderr, code = runCLI(t, "document", "due", "--config", configPath)
	if code != 0 || !strings.Contains(stdout, "queue: needs review") || !strings.Contains(stdout, "0 need an update and 1 need a review") ||
		!strings.Contains(stdout, "document upkeep budget") || strings.Contains(stdout, "outside the open epics") {
		t.Fatalf("due code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
	}
	// A person's check names the one document it checks.
	_, stderr, code = runCLI(t, "document", "check", "--config", configPath)
	if code != 2 || !strings.Contains(stderr, "document check takes 1 argument(s)") {
		t.Fatalf("check with no document code = %d, stderr = %q", code, stderr)
	}
}

// `yoyo artifact check` fails on a header naming a path the repository does
// not hold, naming the path.
func TestArtifactCheckRefusesAHeaderCoveringAPathThatDoesNotExist(t *testing.T) {
	t.Parallel()

	configPath := writeConfig(t, validConfig)
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	writeArtifact(t, project, "internal/queue/order.go", "package queue\n")
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "code")
	checked := gitIn(t, project, "rev-parse", "HEAD")
	writeArtifact(t, project, "docs/designs/queue.md", coveringDesign("queue", []string{"internal/queueing"}, checked))
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "design")

	_, stderr, code := runCLI(t, "artifact", "check", "--config", configPath)
	if code != 1 || !strings.Contains(stderr, `covers "internal/queueing"`) {
		t.Fatalf("check code = %d, stderr = %q", code, stderr)
	}
}

// While epic mode is on, `yoyo document due` labels a document no open epic
// covers as held until epic mode ends, says why in plain words and how it is
// released, and counts
// what can be worked now apart from what is held
// (docs/designs/documents-pass.md, decision 16).
func TestDocumentDueLabelsADocumentOutsideEveryOpenEpicHeld(t *testing.T) {
	t.Parallel()

	// A product id of its own: every test in this package shares one state
	// folder, where reading the documents binds the product to this test's
	// repository, and a test binding the shared id would refuse the others.
	configPath := writeConfig(t, strings.Replace(validConfig, "id: yoyodyne\n", "id: held-documents\n", 1))
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	writeArtifact(t, project, "internal/queue/order.go", "package queue\n")
	writeArtifact(t, project, "internal/lease/lease.go", "package lease\n")
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "code")
	checked := gitIn(t, project, "rev-parse", "HEAD")
	writeArtifact(t, project, "docs/designs/queue.md", coveringDesign("queue", []string{"internal/queue"}, checked))
	writeArtifact(t, project, "docs/designs/lease.md", coveringDesign("lease", []string{"internal/lease"}, checked))
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "designs")
	writeArtifact(t, project, "internal/queue/order.go", "package queue\n\nfunc Next() {}\n")
	writeArtifact(t, project, "internal/lease/lease.go", "package lease\n\nfunc Take() {}\n")
	gitIn(t, project, "commit", "-q", "-am", "change both")

	loaded, err := loadDocumentMap(configPath)
	if err != nil {
		t.Fatalf("loadDocumentMap() error = %v", err)
	}
	scope := maystart.Scope{On: true, Epics: []maystart.ScopeEpic{{ID: "yoyodyne-epic", Members: []maystart.ScopeMember{
		{ID: "yoyodyne-m1", Touches: []string{"internal/queue/order.go"}},
	}}}}
	var stdout, stderr bytes.Buffer
	if code := listDocumentsDue(context.Background(), loaded, scope, "", false, &stdout, &stderr); code != 0 {
		t.Fatalf("listDocumentsDue() = %d, stderr = %q", code, stderr.String())
	}
	said := stdout.String()
	for _, want := range []string{
		"lease: needs review, 0 days late, held until epic mode ends",
		"held because no open epic covers it: it answers no open epic or work item in one, and no work item in an open epic touches the code it covers, so the document upkeep run does not revise it until epic mode ends",
		"released when the operator runs `yoyo document update lease`, or when an epic covering its code is named or extended",
		"epic mode is on: 1 can be worked now and 1 document is held until epic mode ends",
	} {
		if !strings.Contains(said, want) {
			t.Fatalf("due does not say %q:\n%s", want, said)
		}
	}
	if strings.Contains(said, "queue: needs review, 0 days late, held") || strings.Contains(said, "outside the open epics") {
		t.Fatalf("due labels the document inside an open epic, or uses the old words:\n%s", said)
	}
	// The listing in JSON carries the same reason on the held document.
	stdout.Reset()
	if code := listDocumentsDue(context.Background(), loaded, scope, "", true, &stdout, &stderr); code != 0 {
		t.Fatalf("listDocumentsDue(json) = %d, stderr = %q", code, stderr.String())
	}
	if got := stdout.String(); strings.Count(got, `"held_reason":"held because no open epic covers it`) != 1 {
		t.Fatalf("the JSON listing does not give the held document its reason once:\n%s", got)
	}
}
