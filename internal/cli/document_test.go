package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccheck"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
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

	// A product of its own (withOwnProduct), so the repository its state
	// records is no other test's, nor this test's on an earlier run.
	configPath := writeConfig(t, withOwnProduct(validConfig, "headers-and-history"))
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
	// Nothing is behind the code, and the design is due once for its mark, which
	// nobody has read the code for yet.
	if code != 0 || !strings.Contains(stdout, "nobody has read the code for it yet") || strings.Contains(stdout, "to the code it covers") || !strings.Contains(stdout, "code files no part description covers; `yoyo document uncovered` lists them") {
		t.Fatalf("behind before a change code = %d, stdout = %q", code, stdout)
	}

	writeArtifact(t, project, "internal/queue/order.go", "package queue\n\nfunc Next() {}\n")
	gitIn(t, project, "commit", "-q", "-am", "change the queue")
	stdout, _, code = runCLI(t, "document", "behind", "--config", configPath)
	// The built value comes first on the line.
	if code != 0 || !strings.Contains(stdout, "Partly built · queue: needs review") || !strings.Contains(stdout, "1 commit to the code it covers") {
		t.Fatalf("behind after a change code = %d, stdout = %q", code, stdout)
	}
	// The list of documents due names the same document with what was found of
	// it, and the week's budget, and spends nothing.
	stdout, stderr, code = runCLI(t, "document", "due", "--config", configPath)
	if code != 0 || !strings.Contains(stdout, "queue: needs review") || !strings.Contains(stdout, "0 found wrong and 1 need a review") ||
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

	configPath := writeConfig(t, withOwnProduct(validConfig, "missing-cover"))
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

	configPath := writeConfig(t, withOwnProduct(validConfig, "held-documents"))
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
	if strings.Contains(said, "covers no code") {
		t.Fatalf("due says a document covering code covers none:\n%s", said)
	}
}

// A held document whose header names no covered code cannot be released by
// naming or extending an epic, since it has no code for one to touch, so
// `yoyo document due` does not offer that and says what does release it: a
// write from its owner's conversation that names an open epic or a work item
// in one among what it answers.
func TestDocumentDueTellsAHeldDocumentCoveringNoCodeWhatReleasesIt(t *testing.T) {
	t.Parallel()

	configPath := writeConfig(t, withOwnProduct(validConfig, "held-no-code"))
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	writeArtifact(t, project, "docs/designs/notes.md",
		strings.Replace(artifactDocument("notes", "design", "How notes work", nil), "status: ", "built: partly built\nstatus: ", 1)+"\nProse.\n")
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "design")
	head := gitIn(t, project, "rev-parse", "HEAD")

	loaded, err := loadDocumentMap(configPath)
	if err != nil {
		t.Fatalf("loadDocumentMap() error = %v", err)
	}
	if loaded.checks == nil {
		loaded.checks = map[string]doccoverage.CheckResult{}
	}
	loaded.checks["notes"] = doccoverage.CheckResult{Commit: head, At: time.Now(), Answer: doccoverage.AnswerUntrue, Reason: "the notes moved"}
	scope := maystart.Scope{On: true, Epics: []maystart.ScopeEpic{{ID: "yoyodyne-epic"}}}
	var stdout, stderr bytes.Buffer
	if code := listDocumentsDue(context.Background(), loaded, scope, "", false, &stdout, &stderr); code != 0 {
		t.Fatalf("listDocumentsDue() = %d, stderr = %q", code, stderr.String())
	}
	said := stdout.String()
	for _, want := range []string{
		"Partly built · notes: Behind the code",
		"held until epic mode ends",
		"released when the operator runs `yoyo document update notes`, or when its owner, writing it from their own conversation, names an open epic or a work item in one among what it answers; it covers no code, so naming or extending an epic does not release it",
		"each is released when the operator runs `yoyo document update <name>` for it, or when its owner, writing it from their own conversation, names an open epic",
	} {
		if !strings.Contains(said, want) {
			t.Fatalf("due does not say %q:\n%s", want, said)
		}
	}
	if strings.Contains(said, "an epic covering its code is named or extended") {
		t.Fatalf("due offers extending an epic to a document that covers no code:\n%s", said)
	}
	stdout.Reset()
	if code := listDocumentsDue(context.Background(), loaded, scope, "", true, &stdout, &stderr); code != 0 {
		t.Fatalf("listDocumentsDue(json) = %d, stderr = %q", code, stderr.String())
	}
	if got := stdout.String(); strings.Contains(got, "an epic covering its code") || !strings.Contains(got, "it covers no code") {
		t.Fatalf("the JSON listing offers extending an epic to a document that covers no code:\n%s", got)
	}
}

// yoyo document due says a disagreement with another document apart from being
// behind the code, and lists the same documents in the same state for either.
func TestDocumentDueTellsADisagreementFromBeingBehindTheCode(t *testing.T) {
	t.Parallel()

	configPath := writeConfig(t, withOwnProduct(validConfig, "two-reasons"))
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	for _, id := range []string{"above", "behind", "both", "disagrees"} {
		writeArtifact(t, project, "docs/designs/"+id+".md",
			strings.Replace(artifactDocument(id, "design", id, nil), "status: ", "built: built\nstatus: ", 1)+"\nProse.\n")
	}
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "designs")
	head := gitIn(t, project, "rev-parse", "HEAD")

	loaded, err := loadDocumentMap(configPath)
	if err != nil {
		t.Fatalf("loadDocumentMap() error = %v", err)
	}
	against := func(id string) []doccoverage.Contradiction {
		return []doccoverage.Contradiction{{Lower: id, Upper: "above", LowerPassage: "First.", UpperPassage: "Last.", Commit: head, At: time.Now()}}
	}
	untrue := doccoverage.CheckResult{Commit: head, At: time.Now(), Answer: doccoverage.AnswerUntrue, Reason: "the order moved"}
	both := untrue
	both.Contradictions = against("both")
	loaded.checks = map[string]doccoverage.CheckResult{"behind": untrue, "both": both, "disagrees": {Contradictions: against("disagrees")}}
	var stdout, stderr bytes.Buffer
	if code := listDocumentsDue(context.Background(), loaded, maystart.Scope{}, "", true, &stdout, &stderr); code != 0 {
		t.Fatalf("listDocumentsDue(json) = %d, stderr = %q", code, stderr.String())
	}
	const disagrees, behind = "Disagrees with another document: ", "Behind the code: "
	text := stdout.String()
	for _, want := range []string{disagrees, behind} {
		if strings.Count(text, want) != 2 {
			t.Fatalf("the JSON listing gives %q %d times, want 2:\n%s", want, strings.Count(text, want), text)
		}
	}
	stdout.Reset()
	if code := listDocumentsDue(context.Background(), loaded, maystart.Scope{}, "", false, &stdout, &stderr); code != 0 {
		t.Fatalf("listDocumentsDue() = %d, stderr = %q", code, stderr.String())
	}
	said := stdout.String()
	// The three are listed, and no other, longest waiting first.
	if first, second, third := strings.Index(said, "· behind:"), strings.Index(said, "· both:"), strings.Index(said, "· disagrees:"); first < 0 || second < first || third < second || strings.Count(said, "Built · ") != 3 {
		t.Errorf("the documents due or their order changed:\n%s", said)
	}
	for id, want := range map[string][2]bool{"behind": {false, true}, "both": {true, true}, "disagrees": {true, false}} {
		_, entry, found := strings.Cut(said, "Built · "+id+": ")
		if !found {
			t.Fatalf("%s is not listed:\n%s", id, said)
		}
		entry, _, _ = strings.Cut(entry, "Built · ")
		// Each reason is a line of its own, after the path, and there is no other.
		reasons := 0
		for _, is := range want {
			if is {
				reasons++
			}
		}
		if entry, _, _ = strings.Cut(entry, "\n\n"); strings.Count(entry, "\n  ") != 1+reasons || strings.Contains(entry, "nothing it covers has changed") {
			t.Errorf("%s: gives something that is no reason:\n%s", id, entry)
		}
		if got := [2]bool{strings.Contains(entry, "\n  "+disagrees), strings.Contains(entry, "\n  "+behind)}; got != want {
			t.Errorf("%s: disagrees and behind %v, want %v:\n%s", id, got, want, entry)
		}
	}
}

// yoyo document due closes with the line on checks missed, worked out from the
// rounds of checks in the record, and the JSON listing carries the same.
func TestDocumentDueSaysWhatTheRoundsOfChecksLeftOver(t *testing.T) {
	t.Parallel()

	configPath := writeConfig(t, withOwnProduct(validConfig, "missed-checks"))
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	writeArtifact(t, project, "docs/designs/notes.md", artifactDocument("notes", "design", "How notes work", nil)+"\nProse.\n")
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "design")

	loaded, err := loadDocumentMap(configPath)
	if err != nil {
		t.Fatalf("loadDocumentMap() error = %v", err)
	}
	loaded.rounds = func() ([]doccheck.RoundRecord, error) {
		return []doccheck.RoundRecord{{Commit: "abc", At: time.Now().Add(-time.Hour), Behind: 5, Checked: 3,
			LeftOver: []doccheck.LeftOver{{Reason: doccheck.LeftRoundLimit, Documents: 2}}}}, nil
	}
	var stdout, stderr bytes.Buffer
	if code := listDocumentsDue(context.Background(), loaded, maystart.Scope{}, "", false, &stdout, &stderr); code != 0 {
		t.Fatalf("listDocumentsDue() = %d, stderr = %q", code, stderr.String())
	}
	want := "in the last 24 hours, 3 checks were made in 1 round, and 2 documents were left for a later round because a round reached its limit"
	if said := stdout.String(); !strings.Contains(said, "document checks: ") || !strings.Contains(said, want) {
		t.Fatalf("due does not say %q:\n%s", want, said)
	}
	stdout.Reset()
	if code := listDocumentsDue(context.Background(), loaded, maystart.Scope{}, "", true, &stdout, &stderr); code != 0 {
		t.Fatalf("listDocumentsDue(json) = %d, stderr = %q", code, stderr.String())
	}
	if got := stdout.String(); !strings.Contains(got, `"missed_checks_line"`) || !strings.Contains(got, `"rounds":1`) {
		t.Fatalf("the JSON listing carries no line on checks missed:\n%s", got)
	}
}

// The two lists a person reads open each line with the words the document's
// page has for how much of it is built, never the value its header stores.
func TestDocumentDueAndBehindSayHowMuchIsBuiltInThePagesWords(t *testing.T) {
	t.Parallel()

	configPath := writeConfig(t, withOwnProduct(validConfig, "built-words"))
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	want := map[string]string{"plan": "Planned, not built yet", "part": "Partly built", "whole": "Built", "silent": "Not stated"}
	for id, header := range map[string]string{"plan": "built: proposed\n", "part": "built: partly built\n", "whole": "built: built\n", "silent": ""} {
		writeArtifact(t, project, "docs/designs/"+id+".md",
			strings.Replace(artifactDocument(id, "design", id, nil), "status: ", header+"status: ", 1)+"\nProse.\n")
	}
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "designs")
	head := gitIn(t, project, "rev-parse", "HEAD")
	loaded, err := loadDocumentMap(configPath)
	if err != nil {
		t.Fatalf("loadDocumentMap() error = %v", err)
	}
	untrue := doccoverage.CheckResult{Commit: head, At: time.Now(), Answer: doccoverage.AnswerUntrue, Reason: "the order moved"}
	loaded.checks = map[string]doccoverage.CheckResult{"plan": untrue, "part": untrue, "whole": untrue, "silent": untrue}
	var due, behind, stderr bytes.Buffer
	if code := listDocumentsDue(context.Background(), loaded, maystart.Scope{}, "", false, &due, &stderr); code != 0 {
		t.Fatalf("listDocumentsDue() = %d, stderr = %q", code, stderr.String())
	}
	if code := documentBehind(context.Background(), loaded, nil, false, &behind, &stderr); code != 0 {
		t.Fatalf("documentBehind() = %d, stderr = %q", code, stderr.String())
	}
	for command, said := range map[string]string{"due": due.String(), "behind": behind.String()} {
		for id, words := range want {
			if !strings.Contains("\n"+said, "\n"+words+" · "+id+": ") {
				t.Errorf("%s does not open %s with %q:\n%s", command, id, words, said)
			}
		}
		for _, stored := range []string{"proposed", "partly built", "[", "built not stated", "needs update"} {
			if strings.Contains(said, stored) {
				t.Errorf("%s shows the stored value %q:\n%s", command, stored, said)
			}
		}
	}
}
