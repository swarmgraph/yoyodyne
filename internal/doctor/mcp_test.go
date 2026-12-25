package doctor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/mcpcredential"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const mcpConfig = healthyConfig + `mcp:
  servers:
    mail:
      command: [mail-mcp, --stdio]
      login: [mail-mcp, login]
      tools:
        search: read
    tickets:
      url: https://mcp.example.com/
      credential: file
      tools:
        list_open: read
    calendar:
      url: https://calendar.example.com/
      credential: keychain
      tools:
        list: read
`

// A project that declares no MCP server is told nothing about MCP.
func TestAProjectWithNoMCPServerIsToldNothingAboutThem(t *testing.T) {
	t.Parallel()
	report := newWorld(t).diagnose()
	for _, finding := range report.Findings {
		if strings.HasPrefix(finding.Check, "mcp:") {
			t.Fatalf("a project with no mcp section was reported %+v", finding)
		}
	}
}

// Each server whose credential or login is missing is a warning naming the
// server and the one command that fixes it.
func TestAMissingMCPCredentialNamesTheServerAndTheCommandToRun(t *testing.T) {
	t.Parallel()
	world := newWorld(t)
	world.configuration = mcpConfig
	world.unstored = map[string]bool{"yoyo-mcp.yoyodyne.calendar": true}
	report := world.diagnose()

	for check, want := range map[string]struct{ summary, remedy string }{
		"mcp:mail":     {"mail", "yoyo mcp login mail"},
		"mcp:tickets":  {"tickets", "yoyo-mcp.yoyodyne.tickets"},
		"mcp:calendar": {"yoyo-mcp.yoyodyne.calendar", "cat > " + runstate.HarnessSecretFile(world.stateRoot, "yoyo-mcp.yoyodyne.calendar")},
	} {
		finding, ok := findingFor(report, check)
		if !ok {
			t.Fatalf("no %s finding in %+v", check, report.Findings)
		}
		if finding.Status != StatusWarning || !strings.Contains(finding.Summary, want.summary) || !strings.Contains(finding.Remedy, want.remedy) {
			t.Errorf("%s = %s %q remedy %q; want a warning naming %q with a remedy carrying %q", check, finding.Status, finding.Summary, finding.Remedy, want.summary, want.remedy)
		}
	}
	if !report.Healthy() {
		t.Fatalf("a missing MCP credential stopped the installation being healthy: %+v", report)
	}
	for _, command := range world.runner.commands {
		if strings.Contains(strings.Join(command, " "), "yoyo-mcp") && contains(command, "-w") {
			t.Fatalf("the diagnosis asked the keychain for the credential itself: %v", command)
		}
	}
}

func TestAStoredMCPCredentialIsReportedWithoutItsValue(t *testing.T) {
	t.Parallel()
	world := newWorld(t)
	world.configuration = mcpConfig
	file := mcpcredential.File(world.stateRoot, "yoyodyne", "tickets")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("tickets-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(mcpcredential.ServerDirectory(world.stateRoot, "yoyodyne", "mail"), 0o700); err != nil {
		t.Fatal(err)
	}
	report := world.diagnose()
	for _, check := range []string{"mcp:mail", "mcp:tickets", "mcp:calendar"} {
		finding, _ := findingFor(report, check)
		if finding.Status != StatusOK {
			t.Errorf("%s = %s %q, want ok", check, finding.Status, finding.Summary)
		}
		if strings.Contains(finding.Summary+finding.Detail, "tickets-secret") {
			t.Fatalf("%s carries the credential: %+v", check, finding)
		}
	}
}

const reviewThreadsConfig = mcpConfig + `review_threads:
  server: mail
  post_tool: send
  read_tool: search
  channel: C0123456789
  reviewers: [U0AAAA1111]
`

// A refused review_threads section is the configuration that does not load, and
// the finding says which setting and why, in words.
func TestARefusedReviewThreadsSectionNamesTheSetting(t *testing.T) {
	t.Parallel()
	world := newWorld(t)
	world.configuration = strings.Replace(reviewThreadsConfig, "reviewers: [U0AAAA1111]", "reviewers: []", 1)
	report := world.diagnose()
	finding, found := findingFor(report, "configuration")
	if !found || finding.Status != StatusProblem {
		t.Fatalf("configuration = %#v, want a problem: %s", finding, render(report))
	}
	if !strings.Contains(finding.Detail, "review_threads.reviewers is empty") {
		t.Fatalf("detail = %q, want the setting named", finding.Detail)
	}
}

func TestAProjectWithNoReviewThreadsSectionIsToldNothingAboutIt(t *testing.T) {
	t.Parallel()
	if _, found := findingFor(newWorld(t).diagnose(), "review_threads"); found {
		t.Fatal("a project with no review_threads section was reported one")
	}
}

// A `file` credential still where earlier builds kept it, under the product's
// state directory, is not counted as stored, and the remedy is the start that
// moves it into the services folder; the diagnosis moves nothing itself.
func TestALegacyMCPCredentialFileIsNamedWithTheStartThatMovesIt(t *testing.T) {
	t.Parallel()
	world := newWorld(t)
	world.configuration = mcpConfig
	legacy := mcpcredential.LegacyFile(world.stateRoot, "yoyodyne", "tickets")
	if err := os.MkdirAll(filepath.Dir(legacy), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy, []byte("tickets-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	report := world.diagnose()
	finding, _ := findingFor(report, "mcp:tickets")
	if finding.Status != StatusWarning || finding.Remedy != "yoyo start" || !strings.Contains(finding.Detail, legacy) {
		t.Fatalf("mcp:tickets = %s %q detail %q remedy %q, want a warning naming the old file with yoyo start", finding.Status, finding.Summary, finding.Detail, finding.Remedy)
	}
	if strings.Contains(finding.Summary+finding.Detail, "tickets-secret") {
		t.Fatalf("the finding carries the credential: %+v", finding)
	}
	if _, err := os.Lstat(legacy); err != nil {
		t.Fatalf("the diagnosis moved the old file: %v", err)
	}
}

// Anything still in the product's MCP folder, where earlier builds kept
// servers' credentials and login files and every session can read them, is
// named with the start that moves it, and nothing is read or moved.
func TestWhatIsLeftInTheOldMCPFolderIsNamedWithTheStartThatMovesIt(t *testing.T) {
	t.Parallel()
	world := newWorld(t)
	world.configuration = mcpConfig
	folder := mcpcredential.LegacyServerDirectory(world.stateRoot, "yoyodyne", "mail")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	report := world.diagnose()
	finding, found := findingFor(report, "mcp-old-folder")
	if !found || finding.Status != StatusWarning || finding.Remedy != "yoyo start" || !strings.Contains(finding.Summary, folder) {
		t.Fatalf("mcp-old-folder = %+v, want a warning naming %s with yoyo start", finding, folder)
	}
	mail, _ := findingFor(report, "mcp:mail")
	if mail.Remedy != "yoyo start" {
		t.Fatalf("mcp:mail remedy = %q, want the start that moves its old folder", mail.Remedy)
	}
	if _, err := os.Lstat(folder); err != nil {
		t.Fatalf("the diagnosis moved the old folder: %v", err)
	}
}

// The diagnosis asks whether a secret is stored without reading it: a file its
// owner may write but not read is reported as stored, which a check that
// opened the file could not report, so no credential's value is read.
func TestTheDiagnosisReadsNoSecretsValue(t *testing.T) {
	t.Parallel()
	world := newWorld(t)
	world.configuration = mcpConfig
	world.storeSecrets()
	for _, name := range []string{"yoyo-mcp.yoyodyne.calendar", "yoyo-mcp.yoyodyne.tickets"} {
		file := runstate.HarnessSecretFile(world.stateRoot, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte("not-a-real-secret\n"), 0o200); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(file, 0o200); err != nil {
			t.Fatal(err)
		}
	}
	report := Diagnose(context.Background(), world.environment())
	for _, check := range []string{"mcp:calendar", "mcp:tickets"} {
		if finding, _ := findingFor(report, check); finding.Status != StatusOK {
			t.Errorf("%s = %s %q %q, want ok from a file it never opened", check, finding.Status, finding.Summary, finding.Detail)
		}
	}
}
