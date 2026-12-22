package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// intakeExample is the worked query the message intake guide ships
// (docs/guides/setting-up-message-intake.md): an example to copy and adapt,
// which nothing loads as a default. intakeNewestExample is the guide's second
// one, a source that can return only its newest messages.
var (
	intakeExample       = filepath.Join("..", "..", "docs", "examples", "intake-query.yaml")
	intakeNewestExample = filepath.Join("..", "..", "docs", "examples", "intake-query-newest.yaml")
)

// The worked query loads the way a project that copied it would: its mcp and
// intake sections are put into the configuration `yoyo init` writes, and the
// result is read through Load like any project's file. A change to the
// configuration that refuses the example fails here.
func TestTheIntakeWorkedExampleLoadsIntoAnInitProject(t *testing.T) {
	t.Parallel()

	cfg := loadIntakeExample(t, intakeExample)
	query, ok := cfg.Intake.Queries["slack-bugs"]
	if !ok {
		t.Fatalf("the loaded configuration has no slack-bugs query: %+v", cfg.Intake)
	}
	if query.Tool != "slack.search_messages" || query.Reader.Provider == "" || query.Reader.Model == "" || len(query.Senders) == 0 || query.Anyone {
		t.Fatalf("the loaded query = %+v", query)
	}
	if query.Rules != "docs/product/intake/intake-rules.md" || query.Questions != IntakeQuestionsLeadProductManager {
		t.Fatalf("the loaded query's rules and questions = %q, %q", query.Rules, query.Questions)
	}
	// Slack's ts is seconds since 1970, so a Slack query copied from the
	// example has to read times in that form, as the guide says.
	if query.Format() != IntakeTimeUnixSeconds {
		t.Fatalf("the loaded query's time format = %q, want %q", query.Format(), IntakeTimeUnixSeconds)
	}
	if query.Newest() {
		t.Fatalf("the time-window example reads as a newest-messages query: %+v", query)
	}
}

// The second worked example, a source that can return only its newest
// messages, loads the same way and names a count rather than a window.
func TestTheNewestMessagesWorkedExampleLoadsIntoAnInitProject(t *testing.T) {
	t.Parallel()

	cfg := loadIntakeExample(t, intakeNewestExample)
	query, ok := cfg.Intake.Queries["bugs"]
	if !ok {
		t.Fatalf("the loaded configuration has no bugs query: %+v", cfg.Intake)
	}
	if !query.Newest() || query.CountArgument != "limit" || query.AskCount() != DefaultIntakeCount || query.SinceArgument != "" || query.UntilArgument != "" {
		t.Fatalf("the loaded query = %+v, want a newest-messages query asking for 20 under limit", query)
	}
	if query.Tool != "slack.slack_get_channel_history" || query.Format() != IntakeTimeUnixSeconds {
		t.Fatalf("the loaded query's tool and time format = %q, %q", query.Tool, query.Format())
	}
}

// loadIntakeExample puts an example's mcp and intake sections into the
// configuration `yoyo init` writes and loads the result as a project would.
func loadIntakeExample(t *testing.T, file string) Config {
	t.Helper()
	example, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read the worked example: %v", err)
	}
	if !strings.HasPrefix(string(example), "# AN EXAMPLE TO COPY AND ADAPT. Yoyodyne never loads this file.") {
		t.Fatalf("the worked example %s does not open by saying it is an example to copy and adapt", file)
	}

	scaffold, err := NewScaffold(BuiltinV1, ScaffoldOptions{ProductID: "example", Repository: "."})
	if err != nil {
		t.Fatalf("NewScaffold() error = %v", err)
	}
	// Not a default: what init writes declares no query and no server.
	if bytes.Contains(scaffold.Config.Content, []byte("\nintake:")) || bytes.Contains(scaffold.Config.Content, []byte("\nmcp:")) {
		t.Fatalf("the configuration init writes carries intake or MCP settings:\n%s", scaffold.Config.Content)
	}
	directory := filepath.Join(t.TempDir(), ".yoyodyne")
	for _, written := range scaffold.Files() {
		target := filepath.Join(directory, written.Path)
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, written.Content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	var project, copied yaml.Node
	if err := yaml.Unmarshal(scaffold.Config.Content, &project); err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(example, &copied); err != nil {
		t.Fatalf("the worked example is not YAML: %v", err)
	}
	root, from := project.Content[0], copied.Content[0]
	for _, section := range []string{"mcp", "intake"} {
		value := mappingValue(from, section)
		if value == nil {
			t.Fatalf("the worked example has no %s section", section)
		}
		root.Content = append(root.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: section}, value)
	}
	merged, err := yaml.Marshal(&project)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, FileName)
	if err := os.WriteFile(path, merged, 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("the worked example %s does not load into a project init wrote: %v", file, err)
	}
	return cfg
}
