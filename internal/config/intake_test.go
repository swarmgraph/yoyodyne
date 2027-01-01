package config

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// intakeServers is an mcp section with one read tool and one act tool for a
// query to name.
const intakeServers = `mcp:
  servers:
    slack:
      command: [slack-mcp]
      tools:
        search: read
        post: act
`

// intakeQuery is the design's example query, under intake.queries.
const intakeQuery = `    slack-bugs:
      tool: slack.search
      arguments: {query: in-bugs, channels: [bugs, support]}
      since_argument: after
      until_argument: before
      more_field: has_more
      every: 1h
      items: messages
      fields: {id: ts, sender: user, text: text, sent_at: ts, link: permalink}
      senders: [U123, U456]
      reader: {provider: claude-code, model: claude-haiku-5-5}
      rules: docs/intake/rules.md
      questions: lead-product-manager
      limits: {messages_per_run: 20, messages_per_day: 100, starts_per_day: 5, questions_per_day: 5, text_bytes: 4096}
`

// readerLine is the example query's reader setting.
const readerLine = "reader: {provider: claude-code, model: claude-haiku-5-5}"

const intakeProject = validBootstrapConfig + intakeServers + "intake:\n  queries:\n" + intakeQuery

// intakeWith is the example project with one line of the query replaced, or
// removed where with is empty.
func intakeWith(t *testing.T, line, with string) string {
	t.Helper()
	old := "      " + line + "\n"
	if !strings.Contains(intakeProject, old) {
		t.Fatalf("the example query has no line %q", line)
	}
	if with != "" {
		with = "      " + with + "\n"
	}
	return strings.Replace(intakeProject, old, with, 1)
}

func TestTheIntakeSectionLoadsEveryPartOfAQuery(t *testing.T) {
	t.Parallel()

	cfg, err := Decode(strings.NewReader(intakeProject))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	query, ok := cfg.Intake.Queries["slack-bugs"]
	if !ok || !cfg.Intake.Declared() {
		t.Fatalf("intake = %#v, want the slack-bugs query", cfg.Intake)
	}
	if query.Tool != "slack.search" || query.Arguments["query"] != "in-bugs" || query.SinceArgument != "after" || query.UntilArgument != "before" || query.MoreField != "has_more" {
		t.Errorf("the call = %#v", query)
	}
	if query.Every.Duration() != time.Hour || query.Items != "messages" {
		t.Errorf("schedule and items = %s, %q", query.Every, query.Items)
	}
	if query.Fields != (IntakeFields{ID: "ts", Sender: "user", Text: "text", SentAt: "ts", Link: "permalink"}) {
		t.Errorf("fields = %#v", query.Fields)
	}
	if strings.Join(query.Senders, ",") != "U123,U456" || query.Anyone {
		t.Errorf("senders = %v, anyone = %v", query.Senders, query.Anyone)
	}
	if query.Reader != (IntakeReader{Provider: "claude-code", Model: "claude-haiku-5-5"}) || query.Rules != "docs/intake/rules.md" || query.Questions != IntakeQuestionsLeadProductManager {
		t.Errorf("reader, rules, questions = %v, %q, %q", query.Reader, query.Rules, query.Questions)
	}
	if query.Limits != (IntakeLimits{MessagesPerRun: 20, MessagesPerDay: 100, StartsPerDay: 5, QuestionsPerDay: 5, TextBytes: 4096}) {
		t.Errorf("limits = %#v", query.Limits)
	}
}

// A query that leaves out what has a default runs every hour, sends its questions to the Lead Product Manager, and runs
// under the design's limits; a limit it does set is kept and the rest default.
func TestAnIntakeQueryTakesTheDefaultsItLeavesOut(t *testing.T) {
	t.Parallel()

	input := intakeProject
	for _, line := range []string{"every: 1h", "questions: lead-product-manager", "more_field: has_more", "fields: {id: ts, sender: user, text: text, sent_at: ts, link: permalink}"} {
		with := ""
		if strings.HasPrefix(line, "fields:") {
			with = "      fields: {id: ts, sender: user, text: text, sent_at: ts}\n"
		}
		input = strings.Replace(input, "      "+line+"\n", with, 1)
	}
	input = strings.Replace(input, "      limits: {messages_per_run: 20, messages_per_day: 100, starts_per_day: 5, questions_per_day: 5, text_bytes: 4096}\n", "      limits: {starts_per_day: 2}\n", 1)
	cfg, err := Decode(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	query := cfg.Intake.Queries["slack-bugs"]
	want := DefaultIntakeLimits
	want.StartsPerDay = 2
	if query.Every != DefaultIntakeEvery || query.Questions != IntakeQuestionsLeadProductManager || query.Limits != want || query.MoreField != "" || query.Fields.Link != "" {
		t.Fatalf("query = %#v, want the defaults with starts_per_day 2", query)
	}
	// A query that names no time format is kept as written, so it digests as
	// one from before the setting existed, and its times are RFC 3339.
	if query.TimeFormat != "" || query.Format() != IntakeTimeRFC3339 {
		t.Fatalf("time format = %q, format %q, want none written and rfc3339 applied", query.TimeFormat, query.Format())
	}
}

// A query may name either time format, and the one it names is the one that
// applies; naming the default changes the configuration's revision, naming
// none does not.
func TestAnIntakeQueryNamesItsTimeFormat(t *testing.T) {
	t.Parallel()

	without, err := Decode(strings.NewReader(intakeProject))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	for _, format := range []IntakeTimeFormat{IntakeTimeRFC3339, IntakeTimeUnixSeconds} {
		cfg, err := Decode(strings.NewReader(intakeWith(t, "items: messages", "items: messages\n      time_format: "+string(format))))
		if err != nil {
			t.Fatalf("%s: Decode() error = %v", format, err)
		}
		if query := cfg.Intake.Queries["slack-bugs"]; query.TimeFormat != format || query.Format() != format {
			t.Fatalf("%s: query time format = %q, format %q", format, query.TimeFormat, query.Format())
		}
		if cfg.Revision() == without.Revision() {
			t.Fatalf("%s: naming a time format left the revision unchanged", format)
		}
	}
}

func TestAQueryMayTakeMessagesFromAnyoneAndSendQuestionsToAPerson(t *testing.T) {
	t.Parallel()

	input := strings.Replace(intakeWith(t, "senders: [U123, U456]", "anyone: true"), "questions: lead-product-manager", "questions: person", 1)
	cfg, err := Decode(strings.NewReader(input))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if query := cfg.Intake.Queries["slack-bugs"]; !query.Anyone || query.Senders != nil || query.Questions != IntakeQuestionsPerson {
		t.Fatalf("query = %#v", query)
	}
}

// Every refusal the item names, and the others the section is held to, is made
// as the file loads and says in plain words what is wrong and what to write.
func TestTheIntakeSectionIsRefusedInPlainWords(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		name, input string
		want        []string
	}{
		{"an act tool", intakeWith(t, "tool: slack.search", "tool: slack.post"), []string{`intake.queries.slack-bugs.tool "slack.post"`, `declared "act"`, `only a "read" tool`, "nobody watching"}},
		{"an undeclared tool", intakeWith(t, "tool: slack.search", "tool: slack.history"), []string{`"slack.history"`, `does not name "history"`, "read tool declared there"}},
		{"an undeclared server", intakeWith(t, "tool: slack.search", "tool: mail.search"), []string{`"mail.search"`, `declares no server "mail"`}},
		{"a tool not written as server.tool", intakeWith(t, "tool: slack.search", "tool: search"), []string{`"search" is not written as server.tool`}},
		{"no tool", intakeWith(t, "tool: slack.search", ""), []string{"names no tool"}},
		{"no since argument", intakeWith(t, "since_argument: after", ""), []string{"names no since_argument", "one time window at a time", "window's start"}},
		{"no until argument", intakeWith(t, "until_argument: before", ""), []string{"names no until_argument", "window's end"}},
		{"neither time argument", strings.Replace(intakeWith(t, "since_argument: after", ""), "      until_argument: before\n", "", 1), []string{"names neither since_argument and until_argument nor count_argument"}},
		{"one argument for both ends", intakeWith(t, "until_argument: before", "until_argument: after"), []string{`"after" as both`}},
		{"a literal for a filled argument", intakeWith(t, "arguments: {query: in-bugs, channels: [bugs, support]}", "arguments: {query: in-bugs, after: '0'}"), []string{`sets "after"`, "fills in itself"}},
		{"a count argument beside a time window", intakeWith(t, "items: messages", "items: messages\n      count_argument: limit"), []string{"names count_argument and also since_argument or until_argument", "never both"}},
		{"a count argument beside one time argument", newestWith(t, "count_argument: limit", "count_argument: limit\n      until_argument: before"), []string{"names count_argument and also since_argument or until_argument"}},
		{"a count with no count argument", intakeWith(t, "items: messages", "items: messages\n      count: 20"), []string{"sets count but names no count_argument"}},
		{"a count of zero", newestWith(t, "count: 50", "count: 0"), []string{"intake.queries.slack-bugs.count is 0", "a whole number from 1 to 200, and 20 where it is left out"}},
		{"a count over 200", newestWith(t, "count: 50", "count: 201"), []string{"count is 201", "from 1 to 200"}},
		{"a negative count", newestWith(t, "count: 50", "count: -1"), []string{"count is -1"}},
		{"a count that is not a whole number", newestWith(t, "count: 50", "count: 2.5"), []string{"count is not a whole number", "from 1 to 200"}},
		{"a literal for the count argument", newestWith(t, "arguments: {query: in-bugs, channels: [bugs, support]}", "arguments: {query: in-bugs, limit: 5}"), []string{`sets "limit"`, "fills in itself"}},
		{"no senders and no anyone", intakeWith(t, "senders: [U123, U456]", ""), []string{"lists no senders and does not say anyone: true"}},
		{"an empty senders list", intakeWith(t, "senders: [U123, U456]", "senders: []"), []string{"lists no senders and does not say anyone: true"}},
		{"anyone: false and no senders", intakeWith(t, "senders: [U123, U456]", "anyone: false"), []string{"lists no senders and does not say anyone: true"}},
		{"senders and anyone", intakeWith(t, "items: messages", "items: messages\n      anyone: true"), []string{"sets both senders and anyone: true"}},
		{"a sender twice", intakeWith(t, "senders: [U123, U456]", "senders: [U123, U123]"), []string{`lists "U123" twice`}},
		{"a schedule under five minutes", intakeWith(t, "every: 1h", "every: 4m59s"), []string{"intake.queries.slack-bugs.every is 4m59s", "at most every 5m0s"}},
		{"no items", intakeWith(t, "items: messages", ""), []string{"names no items"}},
		{"a missing field", intakeWith(t, "fields: {id: ts, sender: user, text: text, sent_at: ts, link: permalink}", "fields: {id: ts, text: text, sent_at: ts}"), []string{"fields names no sender"}},
		{"a plain reader name", intakeWith(t, readerLine, "reader: message-reader"), []string{`reader is the plain name message-reader`, "not an agent or a role", "exactly two fields, provider and model"}},
		{"an agent's name as reader", intakeWith(t, readerLine, "reader: pm"), []string{`plain name pm`, "exactly two fields, provider and model"}},
		{"no reader", intakeWith(t, readerLine, ""), []string{"names no reader", "exactly two fields, provider and model"}},
		{"a reader with no model", intakeWith(t, readerLine, "reader: {provider: claude-code}"), []string{"reader names no model", "exactly two fields"}},
		{"a reader with no provider", intakeWith(t, readerLine, "reader: {model: claude-haiku-5-5}"), []string{"reader names no provider", "exactly two fields"}},
		{"a reader with a persona", intakeWith(t, readerLine, "reader: {provider: claude-code, model: claude-haiku-5-5, persona: p.md, tools: [Bash]}"), []string{"reader also sets persona, tools", "exactly two fields"}},
		{"a reader on an undeclared provider", intakeWith(t, readerLine, "reader: {provider: gemini, model: g}"), []string{`reader.provider "gemini" is not a provider`, "claude-code, codex"}},
		{"a reader on a provider that cannot start it", intakeWith(t, readerLine, "reader: {provider: codex, model: gpt-6.1-sol}"), []string{"intake query slack-bugs names the provider codex for its reader", "cannot start the message reader", "no tools at all"}},
		{"no rules", intakeWith(t, "rules: docs/intake/rules.md", ""), []string{"names no rules", "the path of the rules document"}},
		{"rules outside the repository", intakeWith(t, "rules: docs/intake/rules.md", "rules: ../rules.md"), []string{`intake.queries.slack-bugs.rules "../rules.md" climbs out of the repository`}},
		{"rules by an absolute path", intakeWith(t, "rules: docs/intake/rules.md", "rules: /etc/rules.md"), []string{`"/etc/rules.md" is absolute`}},
		{"rules by an id rather than a path", intakeWith(t, "rules: docs/intake/rules.md", "rules: intake-rules"), []string{`"intake-rules" does not name a Markdown file ending in .md`, "by its path in the repository"}},
		{"rules by a path not written plainly", intakeWith(t, "rules: docs/intake/rules.md", "rules: docs/./intake/rules.md"), []string{`write it as "docs/intake/rules.md"`}},
		{"a time format nobody has", intakeWith(t, "items: messages", "items: messages\n      time_format: iso8601"), []string{`intake query slack-bugs sets time_format to "iso8601"`, `"rfc3339", the default, or "unix_seconds"`}},
		{"a time format of whole days", intakeWith(t, "items: messages", "items: messages\n      time_format: date"), []string{`time_format to "date"`, `"rfc3339", the default, or "unix_seconds"`}},
		{"a questions setting nobody has", intakeWith(t, "questions: lead-product-manager", "questions: operator"), []string{`questions is "operator"`, `"lead-product-manager", the default, or "person"`}},
		{"a zero limit", intakeWith(t, "limits: {messages_per_run: 20, messages_per_day: 100, starts_per_day: 5, questions_per_day: 5, text_bytes: 4096}", "limits: {starts_per_day: 0}"), []string{"limits.starts_per_day is 0; it must be at least 1"}},
		{"a key nobody has", intakeWith(t, "items: messages", "items: messages\n      cursor: next"), []string{"field cursor not found"}},
		{"a bad query name", strings.Replace(intakeProject, "    slack-bugs:\n", "    Slack_Bugs:\n", 1), []string{"intake query name"}},
		{"team mode", intakeProject + "team:\n  enabled: true\n", []string{"intake is set while team.enabled is on", "both start work from one message", "turn team mode off"}},
	} {
		_, err := Decode(strings.NewReader(test.input))
		if err == nil {
			t.Errorf("%s: Decode() = nil, want it refused", test.name)
			continue
		}
		for _, want := range test.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: Decode() error = %v, want it to say %q", test.name, err, want)
			}
		}
	}
}

// newestProject is the example query read from a source that can return only
// its newest messages: count_argument in place of the time window's two
// arguments.
func newestProject(t *testing.T) string {
	t.Helper()
	project := strings.Replace(intakeProject, "      since_argument: after\n      until_argument: before\n", "      count_argument: limit\n      count: 50\n", 1)
	if project == intakeProject {
		t.Fatal("the example query has no time window to replace")
	}
	return project
}

// newestWith is newestProject with one line replaced, or removed where with
// is empty.
func newestWith(t *testing.T, line, with string) string {
	t.Helper()
	project := newestProject(t)
	old := "      " + line + "\n"
	if !strings.Contains(project, old) {
		t.Fatalf("the newest-messages query has no line %q", line)
	}
	if with != "" {
		with = "      " + with + "\n"
	}
	return strings.Replace(project, old, with, 1)
}

// A query may name a source that can return only its newest messages, by
// count_argument in place of the time window's two arguments, with the count
// it names or 20 where it names none.
func TestAnIntakeQueryMayNameASourceWithNoTimeWindow(t *testing.T) {
	t.Parallel()

	cfg, err := Decode(strings.NewReader(newestProject(t)))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	query := cfg.Intake.Queries["slack-bugs"]
	if !query.Newest() || query.CountArgument != "limit" || query.AskCount() != 50 || query.SinceArgument != "" || query.UntilArgument != "" {
		t.Fatalf("query = %#v, want a newest-messages query asking for 50 under limit", query)
	}
	unset, err := Decode(strings.NewReader(newestWith(t, "count: 50", "")))
	if err != nil {
		t.Fatalf("Decode() with no count error = %v", err)
	}
	if query := unset.Intake.Queries["slack-bugs"]; query.Count != 0 || query.AskCount() != DefaultIntakeCount || DefaultIntakeCount != 20 {
		t.Fatalf("query with no count = count %d, asks %d; want none written and 20 asked", query.Count, query.AskCount())
	}
	for _, bound := range []int{MinimumIntakeCount, MaximumIntakeCount} {
		cfg, err := Decode(strings.NewReader(newestWith(t, "count: 50", "count: "+strconv.Itoa(bound))))
		if err != nil {
			t.Fatalf("count %d: Decode() error = %v", bound, err)
		}
		if got := cfg.Intake.Queries["slack-bugs"].AskCount(); got != bound {
			t.Fatalf("count %d: asks %d", bound, got)
		}
	}
	// A query with a time window is read as it always was.
	window, err := Decode(strings.NewReader(intakeProject))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if query := window.Intake.Queries["slack-bugs"]; query.Newest() || query.Count != 0 {
		t.Fatalf("the time-window query = %#v, want no count", query)
	}
	encoded, err := json.Marshal(window.Intake)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "count") {
		t.Fatalf("a query with a time window serializes a count: %s", encoded)
	}
}

// Team mode with no intake section loads as it always did.
func TestTeamModeWithNoIntakeSectionLoads(t *testing.T) {
	t.Parallel()
	if _, err := Decode(strings.NewReader(validBootstrapConfig + intakeServers + "team:\n  enabled: true\n")); err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
}

// A project with no intake section has no queries, and a configuration that
// serializes and digests exactly as it did before the key existed; an empty
// section is no section.
func TestAProjectWithNoIntakeSectionIsUnchanged(t *testing.T) {
	t.Parallel()

	cfg, err := Decode(strings.NewReader(validBootstrapConfig))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if cfg.Intake.Declared() || cfg.Intake.Queries != nil {
		t.Fatalf("a file with no intake section has %#v", cfg.Intake)
	}
	encoded, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), `"intake"`) || strings.Contains(string(encoded), `"queries"`) {
		t.Fatalf("a configuration with no intake section serializes an intake key: %s", encoded)
	}
	for _, empty := range []string{"intake: {}\n", "intake:\n  queries: {}\n"} {
		decoded, err := Decode(strings.NewReader(validBootstrapConfig + empty))
		if err != nil {
			t.Fatalf("Decode(%q) error = %v", empty, err)
		}
		if decoded.Revision() != cfg.Revision() {
			t.Fatalf("%q moved the revision from %s to %s", empty, cfg.Revision(), decoded.Revision())
		}
	}
	declared, err := Decode(strings.NewReader(intakeProject))
	if err != nil {
		t.Fatal(err)
	}
	withServers, err := Decode(strings.NewReader(validBootstrapConfig + intakeServers))
	if err != nil {
		t.Fatal(err)
	}
	if declared.Revision() == withServers.Revision() {
		t.Fatal("declaring a query left the revision where it was, so a run record could not tell the two configurations apart")
	}
}

// The section records the layer it came from, as every other effective value
// does, and a project's section replaces an inherited one whole.
func TestTheIntakeSectionRecordsItsOrigin(t *testing.T) {
	t.Parallel()

	resolved, err := DecodeResolved(strings.NewReader(intakeProject))
	if err != nil {
		t.Fatalf("DecodeResolved() error = %v", err)
	}
	if resolved.Origins["intake"] == "" {
		t.Fatalf("the intake section has no origin: %v", resolved.Origins)
	}
}

// Resolving copies a query's arguments, so the resolved configuration never
// shares a map or list with the document it came from.
func TestResolvingCopiesAQuerysArguments(t *testing.T) {
	t.Parallel()

	channels := []any{"bugs"}
	document := intakeDocument{Queries: map[string]intakeQueryDocument{"q": {Arguments: map[string]any{"channels": channels}}}}
	resolved := resolveIntake(document)
	resolved.Queries["q"].Arguments["channels"].([]any)[0] = "changed"
	if channels[0] != "bugs" {
		t.Fatal("editing the resolved arguments edited the document's")
	}
}

// No part of the section is a role's to write.
func TestARoleMayNotApplyTheIntakeSection(t *testing.T) {
	t.Parallel()
	for _, key := range []string{
		"intake",
		"intake.queries",
		"intake.queries.slack-bugs.senders",
		"intake.queries.slack-bugs.anyone",
		"intake.queries.slack-bugs.questions",
		"intake.queries.slack-bugs.limits.starts_per_day",
		"intake.queries.slack-bugs.every",
	} {
		err := RoleMayApply(key)
		if err == nil || !strings.Contains(err.Error(), "stays the operator's") || !strings.Contains(err.Error(), "whose messages can start work") || !strings.Contains(err.Error(), key) {
			t.Errorf("RoleMayApply(%q) = %v, want it refused as the operator's, saying why", key, err)
		}
	}
}

// intakeReaders is every file outside tests that reads the intake section: the
// configuration that declares, loads and checks it, and `yoyo config show`. None of them
// builds a role's launch, writes a record, or feeds a surface other than that
// listing, so a project that declares nothing - whose revision is unchanged too
// (TestAProjectWithNoIntakeSectionIsUnchanged) - launches, records and shows
// everything exactly as it did before the key existed.
//
// A later piece that runs a query or reads the section anywhere else adds its
// file here, which is where a reviewer sees that it does.
//
// The three orchestrator files read only Intake.RulesPaths, to keep the rules
// documents the queries name out of the product intent a developer and a
// reviewer are given; with no intake section it names nothing and what they
// are given is unchanged (TestWithheldDocumentsAreNotCarriedAsIntent in
// internal/contextbundle). The conversations' briefing reads it the same way,
// in internal/cli/ground.go, through a field this walk does not name.
//
// The query run reads it in four more files, none of which builds a role's
// launch or instructions. internal/intake/run.go and internal/intake/answer.go
// run each declared query and read its answer, writing only the intake record;
// internal/cli/intakequeries.go builds that runner for a watching session, and
// returns nil where no query is declared, so a project with no intake section
// runs nothing and writes no record (TestAQueryWithNoIntakeSectionIsNeverDue in
// internal/intake); internal/mcpcall/path.go reads a query's one tool to build
// the caller whose call record keeps no result.
//
// The message reader reads it in one more: internal/intake/reader.go reads a
// query's limits and its reader's provider and model, and writes only the
// intake record; the reader's launch, built in internal/cli/intakequeries.go,
// is no role's launch and holds no tools.
//
// The operator's own surfaces read it in three more, none of which builds a
// role's launch or instructions: internal/cli/intakecommand.go, which serves
// `yoyo intake list`, `show` and `answer` at his terminal, builds what the
// Slack process asks him with, and finds the questions `yoyo status` lists for
// him where Slack is not in use; internal/cli/slack.go, which builds that only
// where a query is declared; and internal/intake/operator.go, which says who
// a sender is from a query's list for the question he is shown.
//
// The list of who hands work to whom reads it in one more:
// internal/workflow/handoffs/conditions.go says whether the handoffs from the
// reader of outside messages are in use under a configuration. Nothing that
// launches a role or writes a record asks it that.
//
// The workflow picture reads it in one more: internal/readmodel/workflowpicture.go
// reads whether a query is declared, and each query's name and its reader's
// provider and model, to draw the reader of outside messages for `yoyo workflow
// draw`. It writes nothing and launches nothing, and a project with no intake
// section is drawn with no reader (TestTheReaderOfMessagesIsDrawnOnlyWithAQuery
// in internal/workflow/drawing). drawable.go empties the section, in the copy of
// a refused configuration read for that picture alone, to find whether the
// section is what was refused. It gives no value of it on.
var intakeReaders = map[string]bool{
	"internal/intake/reader.go":                 true,
	"internal/config/config.go":                 true,
	"internal/config/document.go":               true,
	"internal/config/intake.go":                 true,
	"internal/config/drawable.go":               true,
	"internal/config/resolve.go":                true,
	"internal/cli/cli.go":                       true,
	"internal/cli/intake.go":                    true,
	"internal/orchestrator/branchreview.go":     true,
	"internal/orchestrator/mergequeueworker.go": true,
	"internal/orchestrator/pipeline.go":         true,
	"internal/intake/run.go":                    true,
	"internal/intake/answer.go":                 true,
	"internal/intake/question.go":               true,
	"internal/cli/intakequeries.go":             true,
	"internal/mcpcall/path.go":                  true,
	"internal/cli/intakecommand.go":             true,
	"internal/cli/slack.go":                     true,
	"internal/intake/operator.go":               true,
	"internal/workflow/handoffs/conditions.go":  true,
	"internal/readmodel/workflowpicture.go":     true,
}

// intakeNames is every exported name the section's types and values go by.
var intakeNames = map[string]bool{
	"Intake": true, "IntakeQuery": true, "IntakeFields": true, "IntakeQuestions": true, "IntakeLimits": true,
	"IntakeQuestionsLeadProductManager": true, "IntakeQuestionsPerson": true, "IntakeReader": true,
	"DefaultIntakeEvery": true, "MinimumIntakeEvery": true, "DefaultIntakeLimits": true,
}

// The selector Intake also names the intake hold across the orchestrator, chat,
// Slack and the watchdog, so outside the configuration package this looks for
// what only the section is: one of its type or value names from the config
// package, the section reached through a resolved configuration
// (`<x>.Config.Intake`), or its queries (`<x>.Intake.Queries` and
// `<x>.Intake.Declared`). Inside the configuration package nothing else is
// called Intake, so every reference counts.
// The rules documents the queries name are listed once each, in order, and a
// project with no intake section lists none.
func TestRulesPathsNamesEachQuerysRulesDocumentOnce(t *testing.T) {
	t.Parallel()
	if paths := (Intake{}).RulesPaths(); paths != nil {
		t.Fatalf("RulesPaths() with no queries = %v, want none", paths)
	}
	intake := Intake{Queries: map[string]IntakeQuery{
		"b": {Rules: "setup/rules.md"},
		"a": {Rules: "docs/product/intake/rules.md"},
		"c": {Rules: "setup/rules.md"},
	}}
	if got := strings.Join(intake.RulesPaths(), ","); got != "docs/product/intake/rules.md,setup/rules.md" {
		t.Fatalf("RulesPaths() = %s", got)
	}
}

func TestNothingOnTheLaunchRecordOrSurfacePathReadsTheIntakeSection(t *testing.T) {
	t.Parallel()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	files := token.NewFileSet()
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name := entry.Name(); path != root && (strings.HasPrefix(name, ".") || name == "testdata" || name == "vendor") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		relative, _ := filepath.Rel(root, path)
		relative = filepath.ToSlash(relative)
		if intakeReaders[relative] {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		inConfig := parsed.Name.Name == "config" && strings.HasPrefix(relative, "internal/config/")
		ast.Inspect(parsed, func(node ast.Node) bool {
			switch typed := node.(type) {
			case *ast.Ident:
				if inConfig && intakeNames[typed.Name] {
					found = append(found, relative+": names "+typed.Name)
				}
			case *ast.SelectorExpr:
				if inConfig {
					return true
				}
				if pkg, ok := typed.X.(*ast.Ident); ok && pkg.Name == "config" && intakeNames[typed.Sel.Name] {
					found = append(found, relative+": names config."+typed.Sel.Name)
				}
				if typed.Sel.Name == "Intake" {
					if inner, ok := typed.X.(*ast.SelectorExpr); ok && inner.Sel.Name == "Config" {
						found = append(found, relative+": reads Config.Intake")
					}
				}
				if typed.Sel.Name == "Queries" || typed.Sel.Name == "Declared" {
					if inner, ok := typed.X.(*ast.SelectorExpr); ok && inner.Sel.Name == "Intake" {
						found = append(found, relative+": reads Intake."+typed.Sel.Name)
					}
				}
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(found)
	if len(found) > 0 {
		t.Fatalf("code outside the files that load and show the intake section reads it:\n%s", strings.Join(found, "\n"))
	}
}
