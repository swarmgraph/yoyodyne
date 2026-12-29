package cli

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

const judgedGoals = `---
id: lending
kind: goals
title: Lending goals
passages:
    - id: p1.1
      at: goals/1
      words: A tool
      changed: 2
evidence:
    - name: reads well
      passage: p1.1
      kind: judgment
      names: Whether it reads well
status: active
revision: 2
changed:
    action: amended
    by: product-manager
    at: 2026-12-20T10:00:00Z
    reason: a longer loan
---
# Lending goals

## Goals

- A tool is lent for a week.
`

// judgedProject is a project of its own whose main branch holds the goals.
func judgedProject(t *testing.T, product, goals string) string {
	t.Helper()
	configPath := writeConfig(t, withOwnProduct(validConfig, product))
	project := filepath.Dir(configPath)
	gitIn(t, project, "init", "-q", "-b", "main")
	writeArtifact(t, project, "docs/product/lending.md", goals)
	gitIn(t, project, "add", "-A")
	gitIn(t, project, "commit", "-q", "-m", "goals")
	return configPath
}

// The owner's judgment is one record, whether it is given at the command line
// or from the page, and each gives the passage its state.
func TestTheOwnersJudgmentIsTheSameFromTheCommandAndFromThePage(t *testing.T) {
	t.Parallel()

	configPath := judgedProject(t, "owner-judges", judgedGoals)
	loaded, err := loadDocumentMap(configPath)
	if err != nil {
		t.Fatal(err)
	}
	standing := func() readmodel.PassageVerification {
		t.Helper()
		reading := readmodel.DesignDocuments{Commit: "main", Tree: []readmodel.TreeDocument{{ID: "lending", Kind: "goals", Title: "Lending goals", Path: "docs/product/lending.md", Address: "/documents/lending"}}}
		records := dashboardReader{configPath: configPath}.VerificationRecords()
		records.Approvals = nil
		found, err := readmodel.ReadPassageVerification(context.Background(), reading, "lending", "p1.1", loaded.git.Landings, loaded.git.Show, records)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	if found := standing(); found.Standing.State != readmodel.PassageNotChecked {
		t.Fatalf("before any judgment: %+v", found.Standing)
	}

	stdout, stderr, code := runCLI(t, "document", "judge", "lending", "reads well", "--holds", "--words", "plain enough", "--config", configPath)
	if code != 0 || !strings.Contains(stdout, `recorded your judgment of "reads well" in lending: passage p1.1 holds, as revision 2 words it`) {
		t.Fatalf("code %d, stdout %q, stderr %q", code, stdout, stderr)
	}
	if found := standing(); found.Standing.State != readmodel.PassageVerified || !strings.Contains(found.Evidence[0].Says, "The owner judged that it holds: “plain enough”") {
		t.Fatalf("after the command: %+v, %+v", found.Standing, found.Evidence)
	}

	actor := newDashboardActor(context.Background(), configPath, io.Discard)
	shown, before := 2, 1
	judgment := readmodel.PassageJudgment{Document: "lending", Entry: "reads well", Changed: &shown, Words: "a week is unclear", Person: "mason"}
	if _, err := actor.JudgePassage(context.Background(), judgment); err != nil {
		t.Fatal(err)
	}
	if found := standing(); found.Standing.State != readmodel.PassageNotMet || !strings.Contains(found.Evidence[0].Says, "does not hold: “a week is unclear”") {
		t.Fatalf("after the page: %+v, %+v", found.Standing, found.Evidence)
	}
	judgment.Changed = &before
	if _, err := actor.JudgePassage(context.Background(), judgment); err == nil || !strings.Contains(err.Error(), "revision 2 has changed the passage since it was shown to you") {
		t.Fatalf("a judgment of words since changed: %v", err)
	}
	results, err := evidenceResults(configPath)
	if err != nil || len(results) != 2 || results[0].Person != "" || results[1].Person != "mason" || results[0].Of != results[1].Of || results[0].Revision != results[1].Revision || results[0].Commit != results[1].Commit {
		t.Fatalf("recorded %+v, %v", results, err)
	}
}

// withoutApprovals is the dashboard's own reading in a project with no tracker
// to find the reviewer's approvals through.
type withoutApprovals struct{ dashboardReader }

func (r withoutApprovals) VerificationRecords() readmodel.VerificationRecords {
	records := r.dashboardReader.VerificationRecords()
	records.Approvals = nil
	return records
}

// A passage unchanged since its document was created was last changed at
// revision 0. The page sends back the revision the reading gave it, so that one
// is judged as any other is.
func TestAPassageUnchangedSinceItsDocumentWasCreatedIsJudgedFromThePage(t *testing.T) {
	t.Parallel()

	configPath := judgedProject(t, "owner-judges-created", strings.NewReplacer("changed: 2", "changed: 0", "revision: 2", "revision: 0", "amended", "created").Replace(judgedGoals))

	server, err := dashboard.New("owner-judges-created", withoutApprovals{dashboardReader{configPath: configPath}})
	if err != nil {
		t.Fatal(err)
	}
	server.SetActor(newDashboardActor(context.Background(), configPath, io.Discard))
	token := strings.Repeat("ab", 32)
	if refused := server.BindPeople([]dashboard.PersonBinding{{Token: token, Person: dashboard.Person{Name: "mason", Grants: []config.Grant{config.GrantOwnIntent}}}}); len(refused) != 0 {
		t.Fatal(refused)
	}
	if _, err := server.Listen(0); err != nil {
		t.Skipf("this environment grants no listener: %v", err)
	}
	served := make(chan struct{})
	ctx, stop := context.WithCancel(context.Background())
	go func() { defer close(served); _ = server.Serve(ctx) }()
	t.Cleanup(func() { stop(); <-served })
	send := func(method, address, body string) string {
		t.Helper()
		request := httptest.NewRequest(method, server.URL()+address, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		recorder := httptest.NewRecorder()
		server.Handler().ServeHTTP(recorder, request)
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s %s: %d %s", method, address, recorder.Code, recorder.Body.String())
		}
		return recorder.Body.String()
	}

	const address = "api/documents/lending/verification?passage=p1.1"
	var reading map[string]json.RawMessage
	if err := json.Unmarshal([]byte(send(http.MethodGet, address, "")), &reading); err != nil {
		t.Fatal(err)
	}
	judgment := map[string]any{"document": "lending", "entry": "reads well", "holds": true, "words": "plain enough"}
	if changed, sent := reading["changed"]; sent {
		judgment["changed"] = changed
	}
	body, err := json.Marshal(map[string]any{"judgment": judgment})
	if err != nil {
		t.Fatal(err)
	}
	if done := send(http.MethodPost, "api/acts/decide", string(body)); !strings.Contains(done, "as revision 0 words it") {
		t.Fatalf("judged: %s", done)
	}
	var after readmodel.PassageVerification
	if err := json.Unmarshal([]byte(send(http.MethodGet, address, "")), &after); err != nil || len(after.Evidence) != 1 || after.Evidence[0].State != readmodel.EvidencePassed {
		t.Fatalf("after the judgment: %+v, %v", after, err)
	}
	if results, err := evidenceResults(configPath); err != nil || len(results) != 1 || results[0].Person != "mason" || results[0].Revision != 0 {
		t.Fatalf("recorded %+v, %v", results, err)
	}
}

func TestTheJudgeCommandRefusesWhatItCannotRecord(t *testing.T) {
	t.Parallel()

	configPath := judgedProject(t, "owner-judges-refused", judgedGoals)
	for _, each := range []struct {
		args []string
		code int
		says string
	}{
		{[]string{"lending", "reads well", "--words", "x"}, 2, "one of --holds and --does-not-hold"},
		{[]string{"lending", "reads well", "--holds"}, 1, "say in words"},
		{[]string{"lending", "reads badly", "--holds", "--words", "x"}, 1, `names no evidence called "reads badly"`},
		{[]string{"nowhere", "reads well", "--holds", "--words", "x"}, 1, `no document is recorded under the id "nowhere"`},
	} {
		_, stderr, code := runCLI(t, append(append([]string{"document", "judge"}, each.args...), "--config", configPath)...)
		if code != each.code || !strings.Contains(stderr, each.says) {
			t.Errorf("%q: code %d, stderr %q, want %d saying %q", each.args, code, stderr, each.code, each.says)
		}
	}
	if results, err := evidenceResults(configPath); err != nil || len(results) != 0 {
		t.Errorf("recorded %+v, %v", results, err)
	}

	// The facts a role's evidence is checked against are the project's own.
	facts := evidenceFacts{configPath: configPath}
	loaded, err := loadDocumentMap(configPath)
	if err != nil {
		t.Fatal(err)
	}
	facts.git = loaded.git
	for text, want := range map[string]bool{"A tool is lent for a week.": true, "TestNobodyWrote": false} {
		if found, err := facts.InTrackedFile(context.Background(), text); err != nil || found != want {
			t.Errorf("%q in a tracked file: %v, %v, want %v", text, found, err, want)
		}
	}
	if _, err := facts.DeclaredChecks(); err != nil {
		t.Error(err)
	}
}
