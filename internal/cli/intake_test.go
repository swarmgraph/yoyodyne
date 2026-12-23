package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

const intakeCLIConfig = validConfig + `mcp:
  servers:
    slack:
      command: [slack-mcp]
      tools:
        search: read
intake:
  queries:
    slack-bugs:
      tool: slack.search
      since_argument: after
      until_argument: before
      items: messages
      fields: {id: ts, sender: user, text: text, sent_at: ts}
      senders: [U123, U456]
      reader: {provider: claude-code, model: claude-haiku-5-5}
      rules: docs/intake/rules.md
    open-reports:
      tool: slack.search
      since_argument: after
      until_argument: before
      every: 15m
      time_format: unix_seconds
      items: messages
      fields: {id: ts, sender: user, text: text, sent_at: ts}
      anyone: true
      reader: {provider: claude-code, model: claude-sonnet-5-5}
      rules: docs/intake/rules.md
      questions: person
    history:
      tool: slack.search
      count_argument: limit
      count: 50
      time_format: unix_seconds
      items: messages
      fields: {id: ts, sender: user, text: text, sent_at: ts}
      senders: [U123]
      reader: {provider: claude-code, model: claude-haiku-5-5}
      rules: docs/intake/rules.md
`

// `yoyo config show` shows each query, says in words where one takes messages
// from anyone and prints anyone: true where it is set, and a project with no
// intake section prints nothing about intake at all.
func TestConfigShowShowsTheIntakeQueriesAndAnyone(t *testing.T) {
	t.Parallel()

	stdout, stderr, code := runCLI(t, "config", "show", "--config", writeConfig(t, intakeCLIConfig))
	if code != 0 {
		t.Fatalf("config show: code %d, stderr %q", code, stderr)
	}
	for _, want := range []string{
		"# intake query open-reports: calls slack.search every 15m0s with times written as unix_seconds (whole seconds since 1970), messages from anyone (anyone: true), read by claude-sonnet-5-5 on claude-code and judged by the rules in docs/intake/rules.md, questions to person\n",
		"# intake query slack-bugs: calls slack.search every 1h0m0s with times written as rfc3339 (a date and time in UTC), messages from 2 listed senders, read by claude-haiku-5-5 on claude-code and judged by the rules in docs/intake/rules.md, questions to lead-product-manager\n",
		"# intake query history: calls slack.search every 1h0m0s for its newest 50 messages, the count put in its limit argument, with each message's time read as unix_seconds (whole seconds since 1970), messages from 1 listed sender, read by claude-haiku-5-5 on claude-code and judged by the rules in docs/intake/rules.md, questions to lead-product-manager\n",
		"count_argument: limit\n",
		"count: 50\n",
		"intake:\n",
		"anyone: true\n",
		"- U123\n",
		"messages_per_day: 100\n",
		"time_format: unix_seconds\n",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("config show does not say %q:\n%s", want, stdout)
		}
	}
	if strings.Count(stdout, "anyone:") != 2 {
		t.Errorf("config show prints anyone for a query that did not set it:\n%s", stdout)
	}
	// A query that names no format is written out as it was before the
	// setting existed, so its configuration's revision does not move.
	if strings.Count(stdout, "time_format:") != 2 {
		t.Errorf("config show prints time_format for a query that did not set it:\n%s", stdout)
	}

	stdout, _, code = runCLI(t, "config", "show", "--json", "--config", writeConfig(t, intakeCLIConfig))
	var payload struct {
		Effective struct {
			Intake struct {
				Queries map[string]struct {
					Anyone  bool     `json:"anyone"`
					Senders []string `json:"senders"`
				} `json:"queries"`
			} `json:"intake"`
		} `json:"effective"`
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &payload) != nil {
		t.Fatalf("config show --json: code %d\n%s", code, stdout)
	}
	if queries := payload.Effective.Intake.Queries; !queries["open-reports"].Anyone || queries["slack-bugs"].Anyone || len(queries["slack-bugs"].Senders) != 2 {
		t.Fatalf("config show --json intake = %#v", queries)
	}

	stdout, _, code = runCLI(t, "config", "show", "--config", writeConfig(t, validConfig))
	if code != 0 || strings.Contains(stdout, "\nintake:") || strings.Contains(stdout, "intake query") || strings.Contains(stdout, "anyone") {
		t.Fatalf("config show with no intake section mentions intake:\n%s", stdout)
	}
	stdout, _, _ = runCLI(t, "config", "show", "--json", "--config", writeConfig(t, validConfig))
	if strings.Contains(stdout, `"intake"`) {
		t.Fatalf("config show --json with no intake section mentions intake:\n%s", stdout)
	}
}
