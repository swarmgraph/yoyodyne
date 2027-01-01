package config

// The scheduled queries a project declares: which read tool the harness calls on
// a schedule, how it asks for a time window, where the messages are in the
// answer, whose messages count, which rules judge them, where a question goes,
// and the daily limits (docs/designs/scheduled-message-intake.md, sections 1
// and 2).
//
// Nothing here runs a query, reads a message, or launches the message reader.
// What this file settles is what loads. A project that says nothing has no queries, and
// its configuration serializes and digests as it did before the key existed.
//
// All of it is the operator's, as the mcp section is: a role's write to any
// part of it is refused (roleapply.go). It names and narrows and grants
// nothing: a query's tool has to be a tool the mcp section already declares as
// read, so no line here makes a tool callable that was not, or lets a schedule
// take an act.

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// Intake is the project's intake section: its scheduled queries, by name.
type Intake struct {
	Queries map[string]IntakeQuery `yaml:"queries,omitempty" json:"queries,omitempty"`
}

// Declared reports whether the project declares any scheduled query at all.
func (i Intake) Declared() bool { return len(i.Queries) > 0 }

// RulesPaths are the rules documents the project's queries name, each once and
// in order. A rules document is read by the message reader and by nobody else,
// so these are kept out of the product documents every role is given.
func (i Intake) RulesPaths() []string {
	seen := map[string]bool{}
	var paths []string
	for _, query := range i.Queries {
		if query.Rules == "" || seen[query.Rules] {
			continue
		}
		seen[query.Rules] = true
		paths = append(paths, query.Rules)
	}
	sort.Strings(paths)
	return paths
}

// IntakeQuery is one scheduled query.
type IntakeQuery struct {
	// Tool is the read tool the query calls, written as server and tool. It has
	// to be declared under mcp as read.
	Tool string `yaml:"tool" json:"tool"`
	// Arguments are literal arguments handed to the tool on every call.
	Arguments map[string]any `yaml:"arguments,omitempty" json:"arguments,omitempty"`
	// SinceArgument and UntilArgument name the two arguments the harness fills
	// with the start and end of the time window it is reading. A query names
	// both of them, or CountArgument instead.
	SinceArgument string `yaml:"since_argument" json:"since_argument"`
	UntilArgument string `yaml:"until_argument" json:"until_argument"`
	// CountArgument names the argument of a source that can return only its
	// newest messages that says how many to return, and Count is the most it
	// is asked for: DefaultIntakeCount where the query names none. The harness
	// keeps the time window itself (Newest). Count is kept as written, so a
	// query that names none serializes as one built before the setting
	// existed; AskCount says the count that applies.
	CountArgument string `yaml:"count_argument,omitempty" json:"count_argument,omitempty"`
	Count         int    `yaml:"count,omitempty" json:"count,omitempty"`
	// TimeFormat is how the harness writes the window's two times and reads
	// each message's sent_at. It is kept as written, so a query that names none
	// serializes and digests as one built before the setting existed; Format
	// says the format that applies.
	TimeFormat IntakeTimeFormat `yaml:"time_format,omitempty" json:"time_format,omitempty"`
	// MoreField optionally names the field saying the source held back more
	// than it returned.
	MoreField string `yaml:"more_field,omitempty" json:"more_field,omitempty"`
	// Every is how often the query runs: an hour unless set, and never less
	// than five minutes.
	Every Duration `yaml:"every" json:"every"`
	// Items is the field of the answer that holds the messages.
	Items string `yaml:"items" json:"items"`
	// Fields says which field of each message holds each of its parts.
	Fields IntakeFields `yaml:"fields" json:"fields"`
	// Senders is the exact identifiers, as the source gives them, whose
	// messages count. Anyone replaces the list; a query sets exactly one.
	Senders []string `yaml:"senders,omitempty" json:"senders,omitempty"`
	Anyone  bool     `yaml:"anyone,omitempty" json:"anyone,omitempty"`
	// Reader is the provider and model the message reader runs on for this
	// query. The reader is a session the harness starts, not a role, so this
	// names nothing else, and both are required (section 3 of the design).
	Reader IntakeReader `yaml:"reader" json:"reader"`
	// Rules is the repository-relative path of the Markdown rules document the
	// reader judges by. Each project keeps its rules wherever it chooses, so the
	// harness fixes no path; the document is read as the target branch holds it
	// (internal/intakerules).
	Rules string `yaml:"rules" json:"rules"`
	// Questions is who a question about a message goes to: the Lead Product
	// Manager, the default, or a person, which only the operator can choose.
	Questions IntakeQuestions `yaml:"questions" json:"questions"`
	// Limits bound what one run and one day may read, start and ask.
	Limits IntakeLimits `yaml:"limits" json:"limits"`

	// readerWritten is the reader setting as written, kept so a plain name or a
	// key nobody has is refused when the configuration is checked; it is never
	// serialized.
	readerWritten *intakeReaderDocument
	// countWritten says count was written, so a count of zero written in the
	// file is refused rather than read as the default; it is never serialized.
	countWritten bool
	// countNotWhole says the count written was not a whole number.
	countNotWhole bool
}

// Newest reports a query whose source can return only its newest messages:
// it names count_argument rather than a time window's two arguments.
func (q IntakeQuery) Newest() bool { return q.CountArgument != "" }

// AskCount is the most messages a newest-messages query asks for in one call:
// the count it names, or DefaultIntakeCount where it names none.
func (q IntakeQuery) AskCount() int {
	if q.Count == 0 && !q.countWritten {
		return DefaultIntakeCount
	}
	return q.Count
}

// Format is the time format the query's times are written and read in:
// the one it names, or RFC 3339 where it names none.
func (q IntakeQuery) Format() IntakeTimeFormat {
	if q.TimeFormat == "" {
		return IntakeTimeRFC3339
	}
	return q.TimeFormat
}

// IntakeTimeFormat is how a query's times are written: the start and end of the
// window the harness asks for, and each message's sent_at in the answer.
type IntakeTimeFormat string

const (
	// IntakeTimeRFC3339 is a date and time in UTC to the whole second, such as
	// 2026-11-20T08:00:00Z. It is the default.
	IntakeTimeRFC3339 IntakeTimeFormat = "rfc3339"
	// IntakeTimeUnixSeconds is the whole seconds since the start of 1970 in UTC,
	// such as 1795161600. A sent_at may carry a decimal part, which is dropped.
	IntakeTimeUnixSeconds IntakeTimeFormat = "unix_seconds"
)

// IntakeFields names the field of a message that holds each of its parts.
type IntakeFields struct {
	ID     string `yaml:"id" json:"id"`
	Sender string `yaml:"sender" json:"sender"`
	Text   string `yaml:"text" json:"text"`
	SentAt string `yaml:"sent_at" json:"sent_at"`
	// Link is optional: a source that gives no link is still readable.
	Link string `yaml:"link,omitempty" json:"link,omitempty"`
}

// IntakeQuestions is who a query's questions go to.
type IntakeQuestions string

const (
	// IntakeQuestionsLeadProductManager sends questions to the Lead Product
	// Manager, without the message's text. It is the default.
	IntakeQuestionsLeadProductManager IntakeQuestions = "lead-product-manager"
	// IntakeQuestionsPerson reserves a query's questions for the operator.
	IntakeQuestionsPerson IntakeQuestions = "person"
)

// ForPerson reports that the questions are reserved for the operator.
func (q IntakeQuestions) ForPerson() bool { return q == IntakeQuestionsPerson }

// IntakeLimits bound one query's reading, starting and asking.
type IntakeLimits struct {
	MessagesPerRun  int `yaml:"messages_per_run" json:"messages_per_run"`
	MessagesPerDay  int `yaml:"messages_per_day" json:"messages_per_day"`
	StartsPerDay    int `yaml:"starts_per_day" json:"starts_per_day"`
	QuestionsPerDay int `yaml:"questions_per_day" json:"questions_per_day"`
	TextBytes       int `yaml:"text_bytes" json:"text_bytes"`
}

// IntakeReader is the provider and the model one query's messages are read on.
// It takes nothing else: the message reader's instructions are the harness's
// own, and it holds no tools, persona or memory for a setting to name.
type IntakeReader struct {
	Provider domain.Backend `yaml:"provider" json:"provider"`
	Model    string         `yaml:"model" json:"model"`
}

// intakeReaderDocument is the reader setting as written. It is read by hand so
// a plain name, such as the agent name an earlier draft of the design showed,
// and a key nobody has are each refused saying the two fields it takes, rather
// than as a decoding error about types.
type intakeReaderDocument struct {
	IntakeReader
	// plain is the name written where a mapping belongs, and extra every key
	// other than the two it takes.
	plain string
	extra []string
}

func (d *intakeReaderDocument) UnmarshalYAML(unmarshal func(any) error) error {
	var plain string
	if err := unmarshal(&plain); err == nil {
		d.plain = plain
		if strings.TrimSpace(plain) == "" {
			d.plain = `""`
		}
		return nil
	}
	var written map[string]any
	if err := unmarshal(&written); err != nil {
		return fmt.Errorf("an intake query's reader is a mapping of provider and model, such as {provider: claude-code, model: claude-haiku-5-5}: %w", err)
	}
	for key, value := range written {
		text, isText := value.(string)
		switch key {
		case "provider":
			d.Provider = domain.Backend(strings.TrimSpace(text))
		case "model":
			d.Model = strings.TrimSpace(text)
		default:
			d.extra = append(d.extra, key)
			continue
		}
		if !isText && value != nil {
			d.extra = append(d.extra, key+" (not written as text)")
		}
	}
	sort.Strings(d.extra)
	return nil
}

// The schedule's default and its shortest allowed interval.
const (
	DefaultIntakeEvery = Duration(time.Hour)
	MinimumIntakeEvery = Duration(5 * time.Minute)
)

// The count a newest-messages query asks for where it names none, and the
// bounds a count it names is held to: the least that can be asked for, and a
// most that keeps one answer of ordinary messages near the 32 KiB a call may
// return.
const (
	DefaultIntakeCount = 20
	MinimumIntakeCount = 1
	MaximumIntakeCount = 200
)

// DefaultIntakeLimits are the limits a query that names none runs under.
var DefaultIntakeLimits = IntakeLimits{
	MessagesPerRun:  20,
	MessagesPerDay:  100,
	StartsPerDay:    5,
	QuestionsPerDay: 5,
	TextBytes:       4096,
}

// intakeDocument is the intake section as one layer writes it. The section
// replaces an inherited one entirely, as mcp does, because a query assembled
// from two layers is one nobody wrote; the pointers are only so a value left
// out takes its default rather than zero.
type intakeDocument struct {
	Queries map[string]intakeQueryDocument `yaml:"queries"`
}

type intakeQueryDocument struct {
	Tool          string                `yaml:"tool"`
	Arguments     map[string]any        `yaml:"arguments"`
	SinceArgument string                `yaml:"since_argument"`
	UntilArgument string                `yaml:"until_argument"`
	CountArgument string                `yaml:"count_argument"`
	Count         *intakeCountDocument  `yaml:"count"`
	TimeFormat    IntakeTimeFormat      `yaml:"time_format"`
	MoreField     string                `yaml:"more_field"`
	Every         *Duration             `yaml:"every"`
	Items         string                `yaml:"items"`
	Fields        IntakeFields          `yaml:"fields"`
	Senders       []string              `yaml:"senders"`
	Anyone        bool                  `yaml:"anyone"`
	Reader        *intakeReaderDocument `yaml:"reader"`
	Rules         string                `yaml:"rules"`
	Questions     *IntakeQuestions      `yaml:"questions"`
	Limits        *intakeLimitsDocument `yaml:"limits"`
}

// intakeCountDocument is the count as written. It is read by hand so a number
// with a decimal part, which YAML would otherwise cut to a whole one, is
// refused rather than quietly asked for as less.
type intakeCountDocument struct {
	value    int
	notWhole bool
}

func (d *intakeCountDocument) UnmarshalYAML(unmarshal func(any) error) error {
	var written string
	if err := unmarshal(&written); err != nil {
		return fmt.Errorf("an intake query's count is a whole number from %d to %d: %w", MinimumIntakeCount, MaximumIntakeCount, err)
	}
	value, err := strconv.Atoi(strings.TrimSpace(written))
	if err != nil {
		d.notWhole = true
		return nil
	}
	d.value = value
	return nil
}

type intakeLimitsDocument struct {
	MessagesPerRun  *int `yaml:"messages_per_run"`
	MessagesPerDay  *int `yaml:"messages_per_day"`
	StartsPerDay    *int `yaml:"starts_per_day"`
	QuestionsPerDay *int `yaml:"questions_per_day"`
	TextBytes       *int `yaml:"text_bytes"`
}

// resolveIntake is a layer's section with every default filled in, copied
// rather than aliased so nothing later edits what the document holds. An empty
// section is no section, so `queries: {}` digests as a file that never wrote
// the key.
func resolveIntake(document intakeDocument) Intake {
	if len(document.Queries) == 0 {
		return Intake{}
	}
	resolved := Intake{Queries: make(map[string]IntakeQuery, len(document.Queries))}
	for name, written := range document.Queries {
		query := IntakeQuery{
			Tool:          strings.TrimSpace(written.Tool),
			Arguments:     copyIntakeArguments(written.Arguments),
			SinceArgument: strings.TrimSpace(written.SinceArgument),
			UntilArgument: strings.TrimSpace(written.UntilArgument),
			CountArgument: strings.TrimSpace(written.CountArgument),
			TimeFormat:    IntakeTimeFormat(strings.TrimSpace(string(written.TimeFormat))),
			MoreField:     strings.TrimSpace(written.MoreField),
			Every:         DefaultIntakeEvery,
			Items:         strings.TrimSpace(written.Items),
			Fields:        written.Fields,
			Senders:       append([]string(nil), written.Senders...),
			Anyone:        written.Anyone,
			Rules:         strings.TrimSpace(written.Rules),
			Questions:     IntakeQuestionsLeadProductManager,
			Limits:        DefaultIntakeLimits,
		}
		if written.Every != nil {
			query.Every = *written.Every
		}
		if written.Count != nil {
			query.Count, query.countWritten, query.countNotWhole = written.Count.value, true, written.Count.notWhole
		}
		if written.Reader != nil {
			query.Reader = written.Reader.IntakeReader
			query.readerWritten = written.Reader
		}
		if written.Questions != nil {
			query.Questions = *written.Questions
		}
		if limits := written.Limits; limits != nil {
			for _, limit := range []struct {
				written *int
				into    *int
			}{
				{limits.MessagesPerRun, &query.Limits.MessagesPerRun},
				{limits.MessagesPerDay, &query.Limits.MessagesPerDay},
				{limits.StartsPerDay, &query.Limits.StartsPerDay},
				{limits.QuestionsPerDay, &query.Limits.QuestionsPerDay},
				{limits.TextBytes, &query.Limits.TextBytes},
			} {
				if limit.written != nil {
					*limit.into = *limit.written
				}
			}
		}
		resolved.Queries[name] = query
	}
	return resolved
}

func copyIntakeArguments(arguments map[string]any) map[string]any {
	if len(arguments) == 0 {
		return nil
	}
	copied := make(map[string]any, len(arguments))
	for name, value := range arguments {
		copied[name] = copyIntakeValue(value)
	}
	return copied
}

func copyIntakeValue(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		return copyIntakeArguments(typed)
	case []any:
		copied := make([]any, len(typed))
		for index, element := range typed {
			copied[index] = copyIntakeValue(element)
		}
		return copied
	}
	return value
}

// intakeProblems reports everything wrong with the intake section at once.
func (c Config) intakeProblems() []string {
	if !c.Intake.Declared() {
		return nil
	}
	var problems []string
	if c.Team.Enabled {
		// Each machine keeps its own message records, so two factories sharing a
		// repository could both start work from one message.
		problems = append(problems, "intake is set while team.enabled is on; each machine keeps its own record of the messages it has read, so two machines working this repository could both start work from one message. Take out the intake section or turn team mode off")
	}
	names := make([]string, 0, len(c.Intake.Queries))
	for name := range c.Intake.Queries {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		problems = append(problems, c.intakeQueryProblems(name, c.Intake.Queries[name])...)
	}
	return problems
}

func (c Config) intakeQueryProblems(name string, query IntakeQuery) []string {
	var problems []string
	if err := domain.ValidateIdentifier("intake query name", name); err != nil {
		problems = append(problems, err.Error())
	}
	key := "intake.queries." + name
	problems = append(problems, c.intakeToolProblems(key, query.Tool)...)

	problems = append(problems, intakeCountProblems(key, query)...)
	switch {
	case query.Newest() && (query.SinceArgument != "" || query.UntilArgument != ""):
		problems = append(problems, fmt.Sprintf("%s names count_argument and also since_argument or until_argument; a query names either the two arguments of a time window, for a source that can be asked for one, or count_argument, for a source that can return only its newest messages, never both", key))
	case query.Newest():
	case query.SinceArgument == "" && query.UntilArgument == "":
		problems = append(problems, fmt.Sprintf("%s names neither since_argument and until_argument nor count_argument; a query names the two arguments the harness fills with a time window's start and end, or, for a source that can return only its newest messages, count_argument, the argument that says how many to return", key))
	case query.SinceArgument == "":
		problems = append(problems, fmt.Sprintf("%s names no since_argument; the harness reads a source one time window at a time, so a query has to name the argument it fills with the window's start", key))
	case query.UntilArgument == "":
		problems = append(problems, fmt.Sprintf("%s names no until_argument; the harness reads a source one time window at a time, so a query has to name the argument it fills with the window's end", key))
	case query.SinceArgument == query.UntilArgument:
		problems = append(problems, fmt.Sprintf("%s names %q as both since_argument and until_argument; the start and end of a window are two arguments", key, query.SinceArgument))
	}
	for _, filled := range []string{query.SinceArgument, query.UntilArgument, query.CountArgument} {
		if _, written := query.Arguments[filled]; filled != "" && written {
			problems = append(problems, fmt.Sprintf("%s.arguments sets %q, which is an argument the harness fills in itself; leave it out of arguments", key, filled))
		}
	}

	switch query.TimeFormat {
	case "", IntakeTimeRFC3339, IntakeTimeUnixSeconds:
	default:
		problems = append(problems, fmt.Sprintf("intake query %s sets time_format to %q; it is %q, the default, or %q", name, query.TimeFormat, IntakeTimeRFC3339, IntakeTimeUnixSeconds))
	}

	if query.Every < MinimumIntakeEvery {
		problems = append(problems, fmt.Sprintf("%s.every is %s; a query runs at most every %s", key, query.Every, MinimumIntakeEvery))
	}
	if query.Items == "" {
		problems = append(problems, fmt.Sprintf("%s names no items, the field of the answer that holds the messages", key))
	}
	for _, field := range []struct{ name, value string }{
		{"id", query.Fields.ID},
		{"sender", query.Fields.Sender},
		{"text", query.Fields.Text},
		{"sent_at", query.Fields.SentAt},
	} {
		if strings.TrimSpace(field.value) == "" {
			problems = append(problems, fmt.Sprintf("%s.fields names no %s, the field of each message that holds it", key, field.name))
		}
	}

	switch {
	case query.Anyone && len(query.Senders) > 0:
		problems = append(problems, fmt.Sprintf("%s sets both senders and anyone: true; anyone: true takes messages from everybody and replaces the list, so set one or the other", key))
	case !query.Anyone && len(query.Senders) == 0:
		problems = append(problems, fmt.Sprintf("%s lists no senders and does not say anyone: true; list the exact sender identifiers whose messages count, or say anyone: true to take messages from everybody", key))
	}
	seen := map[string]bool{}
	for _, sender := range query.Senders {
		switch {
		case strings.TrimSpace(sender) == "":
			problems = append(problems, fmt.Sprintf("%s.senders holds an empty entry", key))
		case seen[sender]:
			problems = append(problems, fmt.Sprintf("%s.senders lists %q twice", key, sender))
		}
		seen[sender] = true
	}

	problems = append(problems, c.intakeReaderProblems(key, query)...)
	if query.Rules == "" {
		problems = append(problems, fmt.Sprintf("%s names no rules, the path of the rules document its messages are judged by", key))
	} else if problem := IntakeRulesPathProblem(query.Rules); problem != "" {
		problems = append(problems, fmt.Sprintf("%s.rules %q %s; it names the rules document by its path in the repository, such as docs/intake/rules.md", key, query.Rules, problem))
	}
	switch query.Questions {
	case IntakeQuestionsLeadProductManager, IntakeQuestionsPerson:
	default:
		problems = append(problems, fmt.Sprintf("%s.questions is %q; it is %q, the default, or %q", key, query.Questions, IntakeQuestionsLeadProductManager, IntakeQuestionsPerson))
	}
	for _, limit := range []struct {
		name  string
		value int
	}{
		{"messages_per_run", query.Limits.MessagesPerRun},
		{"messages_per_day", query.Limits.MessagesPerDay},
		{"starts_per_day", query.Limits.StartsPerDay},
		{"questions_per_day", query.Limits.QuestionsPerDay},
		{"text_bytes", query.Limits.TextBytes},
	} {
		if limit.value < 1 {
			problems = append(problems, fmt.Sprintf("%s.limits.%s is %d; it must be at least 1", key, limit.name, limit.value))
		}
	}
	return problems
}

// intakeCountProblems refuses a count outside its bounds, and a count on a
// query that names no count_argument, which would ask for nothing.
func intakeCountProblems(key string, query IntakeQuery) []string {
	if query.Count == 0 && !query.countWritten {
		return nil
	}
	var problems []string
	if !query.Newest() {
		problems = append(problems, fmt.Sprintf("%s sets count but names no count_argument; count is how many messages to ask a source that can return only its newest messages for, so it needs count_argument, the argument that carries it", key))
	}
	if query.countNotWhole || query.Count < MinimumIntakeCount || query.Count > MaximumIntakeCount {
		problems = append(problems, fmt.Sprintf("%s.count is %s; it is a whole number from %d to %d, and %d where it is left out", key, describeIntakeCount(query), MinimumIntakeCount, MaximumIntakeCount, DefaultIntakeCount))
	}
	return problems
}

func describeIntakeCount(query IntakeQuery) string {
	if query.countNotWhole {
		return "not a whole number"
	}
	return strconv.Itoa(query.Count)
}

// intakeReaderTakes is what a refusal of the reader setting says it takes.
const intakeReaderTakes = "it takes exactly two fields, provider and model, such as reader: {provider: claude-code, model: claude-haiku-5-5}"

// intakeReaderProblems refuses a reader setting that is not a provider and a
// model, a provider the configuration does not declare, and a provider whose
// adapter cannot start the message reader: a session with no tools at all.
func (c Config) intakeReaderProblems(key string, query IntakeQuery) []string {
	said := key + ".reader"
	// A configuration built in code, or read back from its JSON form, carries
	// no written setting, and is judged by the two fields alone.
	written := query.readerWritten
	if written == nil {
		written = &intakeReaderDocument{IntakeReader: query.Reader}
	}
	switch {
	case written.plain != "":
		return []string{fmt.Sprintf("%s is the plain name %s; the message reader is a session the harness starts, not an agent or a role, so %s", said, written.plain, intakeReaderTakes)}
	case query.Reader == (IntakeReader{}) && len(written.extra) == 0:
		return []string{fmt.Sprintf("%s names no reader, the provider and model its messages are read on; %s", key, intakeReaderTakes)}
	}
	var problems []string
	if len(written.extra) > 0 {
		problems = append(problems, fmt.Sprintf("%s also sets %s; %s", said, strings.Join(written.extra, ", "), intakeReaderTakes))
	}
	if query.Reader.Model == "" {
		problems = append(problems, fmt.Sprintf("%s names no model; the model is chosen for this reading and is required, so %s", said, intakeReaderTakes))
	}
	if query.Reader.Provider == "" {
		return append(problems, fmt.Sprintf("%s names no provider; %s", said, intakeReaderTakes))
	}
	providers, err := c.ProviderRegistry()
	if err != nil {
		// The declarations are refused where they are checked; this says
		// nothing more about them.
		return problems
	}
	descriptor, known := providers.Lookup(query.Reader.Provider)
	switch {
	case !known:
		problems = append(problems, fmt.Sprintf("%s.provider %q is not a provider this configuration has; it names one of %s", said, query.Reader.Provider, describeProviders(providers)))
	case !descriptor.MessageReader:
		problems = append(problems, fmt.Sprintf("intake query %s names the provider %s for its reader, and %s cannot start the message reader, because it has no way to start a session with no tools at all; name a provider that can, such as %s", strings.TrimPrefix(key, "intake.queries."), query.Reader.Provider, query.Reader.Provider, domain.BackendClaudeCode))
	}
	return problems
}

func describeProviders(providers *backend.Registry) string {
	var names []string
	for _, id := range providers.Backends() {
		names = append(names, string(id))
	}
	return strings.Join(names, ", ")
}

// intakeToolProblems refuses a query's tool unless the mcp section declares it
// as read: a scheduled call runs with nobody watching, so it may only read.
func (c Config) intakeToolProblems(key, name string) []string {
	said := fmt.Sprintf("%s.tool %q", key, name)
	if name == "" {
		return []string{fmt.Sprintf("%s names no tool; a query calls one read tool declared under mcp, written as server.tool", key)}
	}
	server, tool, written := strings.Cut(name, ".")
	if !written || server == "" || tool == "" || strings.Contains(name, "*") {
		return []string{said + " is not written as server.tool"}
	}
	declared, ok := c.MCP.Servers[server]
	if !ok {
		return []string{fmt.Sprintf("%s: the mcp section declares no server %q, and a query may call only a read tool declared there", said, server)}
	}
	class, ok := declared.Tools[tool]
	if !ok {
		return []string{fmt.Sprintf("%s: mcp.servers.%s.tools does not name %q, and a query may call only a read tool declared there", said, server, tool)}
	}
	if class != MCPRead {
		return []string{fmt.Sprintf("%s is declared %q, and a query may call only a %q tool, because it runs on a schedule with nobody watching and must change nothing outside the harness", said, class, MCPRead)}
	}
	return nil
}

// IntakeRulesPathProblem says what is wrong with a path a query names its rules
// by, and nothing where it is one: a Markdown file named relative to the
// repository and inside it. The harness fixes no path, because each project
// keeps its rules wherever it chooses.
func IntakeRulesPathProblem(name string) string {
	switch {
	case strings.TrimSpace(name) == "":
		return "is empty"
	case strings.ContainsAny(name, "\\\x00") || strings.TrimSpace(name) != name:
		return "is not written as a plain repository path"
	case path.IsAbs(name):
		return "is absolute; name the file relative to the repository"
	case path.Clean(name) != name:
		return fmt.Sprintf("is not written plainly; write it as %q", path.Clean(name))
	case name == ".." || strings.HasPrefix(name, "../"):
		return "climbs out of the repository"
	case !strings.EqualFold(path.Ext(name), ".md"):
		return "does not name a Markdown file ending in .md"
	}
	return ""
}

// IntakeReaderEndpoint is the account a query's message reader is made under:
// the provider's ordinary choice, as an agent that named no account on that
// provider is given it (agentAccountAlias), because the reader is no agent and
// names no account of its own.
func (c Config) IntakeReaderEndpoint(stateRoot string, reader IntakeReader) (AccountEndpoint, error) {
	if alias := c.AccountAlias(); alias != "" {
		return c.Endpoint(stateRoot, alias)
	}
	providers, err := c.ProviderRegistry()
	if err != nil {
		return AccountEndpoint{}, err
	}
	for _, alias := range c.ActiveAccountAliases() {
		if c.accountServes(providers, alias, reader.Provider) == nil {
			return c.Endpoint(stateRoot, alias)
		}
	}
	return AccountEndpoint{}, fmt.Errorf("no active account can sign the provider %s in, so the message reader has no account to be made under", reader.Provider)
}
