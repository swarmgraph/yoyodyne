package cli

// `yoyo intake list`, `show` and `answer`: the operator's own reading of the
// intake record, and his answer to a question about one message
// (docs/designs/scheduled-message-intake.md, sections 7 and 8).
//
// The record holds the text of every message a query kept, and that text is
// untrusted words from outside. So all three refuse a process the harness
// launched for a role before they read anything: no role holds a way to read
// the record, and the text reaches only the operator at his terminal. The
// counts on `yoyo status` and the dashboard are the read model's, and carry
// none of it; where Slack is not in use, `yoyo status` also lists each question
// reserved for him with its link and the reader's line (intakestatus.go).

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/intake"
	"github.com/mason-bryant/yoyodyne/internal/intakerules"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/slack"
)

func runIntake(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printIntakeUsage(stdout)
		return 0
	}
	switch args[0] {
	case "list":
		return listIntakeMessages(args[1:], stdout, stderr)
	case "show":
		return showIntakeMessage(args[1:], stdout, stderr)
	case "answer":
		return answerIntakeQuestion(ctx, args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown intake command %q\n\n", args[0])
		printIntakeUsage(stderr)
		return 2
	}
}

func printIntakeUsage(writer io.Writer) {
	fmt.Fprintln(writer, `Usage: yoyo intake <list|show|answer> [options]

  list                     every message the intake queries kept, newest first, without its text
  show <number>            one message whole: its text, its link, and what was decided about it
  answer <number> ignore   answer the question about a message, or reopen one that ended as ignored
  answer <number> start <rule>

Options:
  --config <path>   configuration file (default: the nearest .yoyodyne/config.yaml)
  --json            emit machine-readable JSON (list and show)

list options:
  --waiting         only messages whose handling has not ended
  --query <name>    only messages the named query recorded first

These read the intake record on this machine, which holds text from outside, so
they are refused to a process the harness started for a role. Every time is in
your local time.`)
}

// intakeRecordFor opens the product's intake record, refusing a role's process
// first.
func intakeRecordFor(verb, configPath string) (*intake.Records, config.Resolved, error) {
	if err := refusedToAgentProcess(verb, "the intake record holds text from outside, which only the operator reads, at his own terminal"); err != nil {
		return nil, config.Resolved{}, err
	}
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		return nil, config.Resolved{}, err
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		return nil, config.Resolved{}, err
	}
	records, err := intake.NewRecords(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		return nil, config.Resolved{}, err
	}
	return records, resolved, nil
}

// intakeListed is one message as `yoyo intake list --json` gives it: no text,
// no link and none of the reader's words.
type intakeListed struct {
	Number   string          `json:"number"`
	Query    string          `json:"query"`
	Sender   string          `json:"sender"`
	SentAt   time.Time       `json:"sent_at"`
	Size     int             `json:"size"`
	Standing intake.Standing `json:"standing"`
	Says     string          `json:"says"`
}

func listIntakeMessages(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("intake list", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	waiting := flags.Bool("waiting", false, "only messages whose handling has not ended")
	query := flags.String("query", "", "only messages the named query recorded first")
	asJSON := flags.Bool("json", false, "emit machine-readable JSON")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 0 {
		fmt.Fprintln(stderr, "intake list takes no arguments, only options")
		return 2
	}
	records, _, err := intakeRecordFor("yoyo intake list", *configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	state, err := records.Read()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if state.Unreadable > 0 {
		fmt.Fprintf(stderr, "%d line(s) of the intake record in %s could not be read\n", state.Unreadable, records.Directory())
	}
	zone := operatorZone()
	listed := []intakeListed{}
	for _, message := range state.Listed() {
		standing := message.Standing()
		if (*waiting && !standing.Waits()) || (*query != "" && message.Query != *query) {
			continue
		}
		listed = append(listed, intakeListed{Number: message.Number, Query: message.Query, Sender: message.Sender, SentAt: message.SentAt,
			Size: message.Size, Standing: standing, Says: intakeStandingSays(message, zone)})
	}
	if *asJSON {
		return writeJSON(stdout, stderr, map[string]any{"messages": listed})
	}
	if len(listed) == 0 {
		fmt.Fprintln(stdout, "the intake record holds no message to list")
		return 0
	}
	for _, message := range listed {
		fmt.Fprintf(stdout, "%s  %s  sent %s by %s, %d bytes: %s\n", message.Number, message.Query,
			intakeMoment(message.SentAt, zone), terminalSafe(message.Sender), message.Size, message.Says)
	}
	return 0
}

func showIntakeMessage(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("intake show", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	asJSON := flags.Bool("json", false, "emit machine-readable JSON")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	if len(positional) != 1 {
		fmt.Fprintln(stderr, "intake show takes one message number, as `yoyo intake list` gives it")
		return 2
	}
	records, resolved, err := intakeRecordFor("yoyo intake show", *configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	state, err := records.Read()
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	message, ok := state.ByNumber(strings.TrimSpace(positional[0]))
	if !ok {
		fmt.Fprintf(stderr, "the intake record holds no message %q; `yoyo intake list` gives each message's number\n", positional[0])
		return 1
	}
	if *asJSON {
		return writeJSON(stdout, stderr, message)
	}
	printIntakeMessage(stdout, message, resolved.Config.Intake.Queries[message.Query], operatorZone())
	return 0
}

// printIntakeMessage is one message whole, for the operator.
func printIntakeMessage(out io.Writer, message intake.Recorded, declared config.IntakeQuery, zone *time.Location) {
	fmt.Fprintf(out, "Intake message %s, recorded by query %s", message.Number, message.Query)
	if len(message.Queries) > 1 {
		fmt.Fprintf(out, " and returned by %s too", strings.Join(message.Queries[1:], ", "))
	}
	fmt.Fprintln(out)
	fmt.Fprintf(out, "Where it stands: %s\n", intakeStandingSays(message, zone))
	listed := "not on the query's list"
	for _, sender := range declared.Senders {
		if sender == message.Sender {
			listed = "on the query's list"
		}
	}
	fmt.Fprintf(out, "Sender: %s (%s)\n", terminalSafe(message.Sender), listed)
	fmt.Fprintf(out, "Sent: %s; recorded %s\n", intakeMoment(message.SentAt, zone), intakeMoment(message.RecordedAt, zone))
	if message.Link != "" {
		fmt.Fprintf(out, "Link, as the source gave it: %s\n", terminalSafe(message.Link))
	}
	if message.LatestDigest != "" && message.LatestDigest != message.Digest {
		fmt.Fprintln(out, "It was edited after it was recorded; the text below is as first read, and the edit was not read.")
	}
	if decided := message.Decided; decided != nil {
		fmt.Fprintf(out, "Decided at rules commit %s, after %d start(s) of the message reader: %s\n", shortIntakeCommit(decided.Commit), message.Starts, intakeDecisionSays(*decided))
		writtenBy := "written by the AI reader from the message, not checked"
		if decided.ByHarness {
			writtenBy = "written by the harness"
		}
		if decided.Reason != "" {
			fmt.Fprintf(out, "  Reason (%s): %s\n", writtenBy, terminalSafe(decided.Reason))
		}
		if decided.Question != "" {
			fmt.Fprintf(out, "  Question (%s): %s\n", writtenBy, terminalSafe(decided.Question))
		}
	} else if message.Starts > 0 {
		fmt.Fprintf(out, "The message reader was started on it %d time(s) and has not decided.\n", message.Starts)
	}
	if asked := message.Asked; asked != nil {
		fmt.Fprintf(out, "Question asked %s, of %s\n", intakeMoment(asked.At, zone), intakeQuestionOwner(message))
	}
	for index, test := range message.Tests {
		word := string(test.Word)
		if word == "" {
			word = "no word came back"
		}
		fmt.Fprintf(out, "Test %d, %s: %q: %s\n", index+1, intakeMoment(test.At, zone), test.Question, word)
	}
	if reread := message.Reread; reread != nil {
		fmt.Fprintf(out, "Read again after the rules changed, at rules commit %s: %s\n", shortIntakeCommit(reread.Commit), intakeDecisionSays(*reread))
	}
	if answer := message.Answer; answer != nil {
		fmt.Fprintf(out, "Answered %s by %s: %s\n", intakeMoment(answer.At, zone), intakeAnswererSays(answer.By), intakeAnswerSays(*answer))
	}
	if message.Text == "" && message.Size == 0 {
		fmt.Fprintln(out, "No text was kept.")
		return
	}
	kept := fmt.Sprintf("%d bytes", message.Size)
	if message.TextCut {
		kept = fmt.Sprintf("%d bytes, of which the first %d were kept", message.Size, len(message.Text))
	}
	fmt.Fprintf(out, "\nText (%s), untrusted text from outside, between the two lines:\n----\n%s\n----\n", kept, terminalSafe(message.Text))
}

func answerIntakeQuestion(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("intake answer", flag.ContinueOnError)
	flags.SetOutput(stderr)
	configPath := flags.String("config", "", "configuration file path (default: the nearest project configuration)")
	positional, err := parseArguments(flags, args)
	if err != nil {
		return 2
	}
	decision, rule, problem := parseIntakeAnswer(positional)
	if problem != "" {
		fmt.Fprintln(stderr, problem)
		return 2
	}
	if err := refusedToAgentProcess("yoyo intake answer", "the operator answers a question about an intake message himself"); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	parts, err := buildComponents(*configPath)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	answered, err := operatorIntakeAnswerer(parts)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	said, err := answered(ctx, positional[0], decision, rule)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, said)
	return 0
}

// parseIntakeAnswer reads `<number> ignore` or `<number> start <rule>`.
func parseIntakeAnswer(positional []string) (intake.Decision, string, string) {
	const usage = "intake answer takes a message number and either ignore or start with a rule: `yoyo intake answer <number> ignore` or `yoyo intake answer <number> start <rule>`"
	switch {
	case len(positional) == 2 && positional[1] == string(intake.DecisionIgnore):
		return intake.DecisionIgnore, "", ""
	case len(positional) == 3 && positional[1] == string(intake.DecisionStart):
		return intake.DecisionStart, positional[2], ""
	}
	return "", "", usage
}

// intakeAnswerFunc records the operator's answer to one message and says
// what it recorded.
type intakeAnswerFunc func(ctx context.Context, number string, decision intake.Decision, rule string) (string, error)

// operatorIntakeAnswerer is the operator's answer, through the same message
// reader a watching session runs: a start is checked against the rules
// document as the target branch holds it now, and is admitted at the query's
// next reading pass. Where the question was put to the Lead Product Manager,
// her report is recorded as handled.
func operatorIntakeAnswerer(parts components) (intakeAnswerFunc, error) {
	cfg := parts.config
	if !cfg.Intake.Declared() {
		return nil, errors.New("this project declares no intake query, so there is no message to answer")
	}
	records, err := intake.NewRecords(parts.stateRoot, cfg.Product.ID)
	if err != nil {
		return nil, err
	}
	reader := &intake.Reader{Config: cfg, Records: records, Rules: intakeRulesSource(parts), Attribution: passFailureAttribution(cfg)}
	// Assigned only where there is a store, since a nil store in the
	// interface reads as set.
	if parts.reports != nil {
		reader.Handlings = parts.reports
	}
	return func(ctx context.Context, number string, decision intake.Decision, rule string) (string, error) {
		answer, err := reader.Answer(ctx, strings.TrimSpace(number), decision, strings.TrimSpace(rule), intake.AnsweredByOperator)
		if err != nil {
			return "", fmt.Errorf("nothing was recorded: %w", err)
		}
		if answer.Decision == intake.DecisionStart {
			return fmt.Sprintf("recorded your answer to intake message %s: start rule %s, as the rules document holds it at commit %s; its item is admitted at the query's next reading pass, within the intake hold and the day's limit on starts",
				strings.TrimSpace(number), answer.Rule, shortIntakeCommit(answer.Commit)), nil
		}
		return fmt.Sprintf("recorded your answer to intake message %s: ignore; nothing is started from it", strings.TrimSpace(number)), nil
	}, nil
}

// intakeStandingSays is where a message's handling stands, in words. Whose an
// open question is comes from the ownership registry.
func intakeStandingSays(message intake.Recorded, zone *time.Location) string {
	switch message.Standing() {
	case intake.StandingUnread:
		return "waiting to be read"
	case intake.StandingQuestion:
		if message.Asked == nil {
			return "a question about it waits to be asked, past the query's limit on questions for the day"
		}
		says := fmt.Sprintf("a question about it, asked %s, waits on %s", intakeMoment(message.Asked.At, zone), intakeQuestionOwner(message))
		if message.AskedOfPerson() {
			says += fmt.Sprintf("; answer it with `yoyo intake answer %s ignore` or `yoyo intake answer %s start <rule>`", message.Number, message.Number)
		}
		return says
	case intake.StandingAwaitingStart:
		rule, _ := message.StartRule()
		return fmt.Sprintf("decided to start rule %s, and waiting to be admitted", rule)
	case intake.StandingStarted:
		rule, _ := message.StartRule()
		if rule == "" && message.Decided != nil {
			rule = message.Decided.Rule
		}
		return fmt.Sprintf("started work item %s under rule %s", message.Item, rule)
	case intake.StandingCouldNotStart:
		return "could not start: " + message.EndingReason
	case intake.StandingIgnored:
		switch {
		case message.Answer != nil:
			return "ignored, answered so by " + intakeAnswererSays(message.Answer.By)
		case message.EndingReason != "":
			return "ignored: " + message.EndingReason
		}
		return "ignored: the message reader judged it to fall under none of the rules"
	}
	return string(message.Standing())
}

// intakeQuestionOwner is who an asked question waits on, as the ownership
// registry resolves it.
func intakeQuestionOwner(message intake.Recorded) string {
	answer := ownership.Resolve(ownership.KindIntakeQuestion, ownership.Record{QuestionsToPerson: message.AskedOfPerson()})
	if answer.Owner.IsOperator() {
		return "you, a step only you can take because you reserved the query's questions for yourself"
	}
	return "the Lead Product Manager"
}

func intakeDecisionSays(decided intake.Decided) string {
	switch decided.Decision {
	case intake.DecisionStart:
		return "start rule " + decided.Rule
	case intake.DecisionAsk:
		if len(decided.Candidates) == 0 {
			return "ask, naming no rule"
		}
		return "ask, naming the rules " + strings.Join(decided.Candidates, ", ")
	}
	return string(decided.Decision)
}

func intakeAnswerSays(answer intake.Answer) string {
	if answer.Decision == intake.DecisionStart {
		return fmt.Sprintf("start rule %s, checked at rules commit %s", answer.Rule, shortIntakeCommit(answer.Commit))
	}
	return string(answer.Decision)
}

func intakeAnswererSays(by intake.AnsweredBy) string {
	if by == intake.AnsweredByOperator {
		return "you"
	}
	return "the Lead Product Manager"
}

func shortIntakeCommit(commit string) string {
	if len(commit) > 12 {
		return commit[:12]
	}
	return commit
}

// intakeMoment is a moment in the operator's zone, with the zone named.
func intakeMoment(at time.Time, zone *time.Location) string {
	if at.IsZero() {
		return "at a time not recorded"
	}
	return at.In(zone).Format("2006-01-02 15:04 MST")
}

// terminalSafe keeps text from outside from driving the operator's terminal:
// every control character but a line break and a tab is shown as its escape,
// so an escape sequence in a message is printed rather than obeyed.
func terminalSafe(text string) string {
	var safe strings.Builder
	for _, r := range text {
		switch {
		case r == '\n' || r == '\t':
			safe.WriteRune(r)
		case unicode.IsControl(r) || r == ' ' || r == ' ' || unicode.Is(unicode.Bidi_Control, r):
			fmt.Fprintf(&safe, "\\u%04x", r)
		default:
			safe.WriteRune(r)
		}
	}
	return safe.String()
}

// slackIntakeQuestions is the questions reserved for the operator as the
// Slack process puts them to him and takes his answers, read from the same
// intake record and answered through the same message reader as
// `yoyo intake answer`. The reader's words are passed through the harness's
// secret values before they leave the record.
func slackIntakeQuestions(parts components) (slack.IntakeQuestions, error) {
	answer, err := operatorIntakeAnswerer(parts)
	if err != nil {
		return nil, err
	}
	records, err := intake.NewRecords(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		return nil, err
	}
	return operatorIntakeQuestions{
		records: records, config: parts.config, rules: intakeRulesSource(parts),
		redact: execution.NewRedactor(parts.redactValues...).Redact, answer: answer,
	}, nil
}

type operatorIntakeQuestions struct {
	records *intake.Records
	config  config.Config
	rules   intake.RulesSource
	redact  func(string) string
	answer  intakeAnswerFunc
}

func (q operatorIntakeQuestions) Open() ([]string, error) {
	state, err := q.records.Read()
	if err != nil {
		return nil, err
	}
	return state.OpenOperatorQuestions(), nil
}

func (q operatorIntakeQuestions) Question(ctx context.Context, number string) (intake.OperatorQuestion, error) {
	state, err := q.records.Read()
	if err != nil {
		return intake.OperatorQuestion{}, err
	}
	message, ok := state.ByNumber(number)
	if !ok {
		return intake.OperatorQuestion{}, fmt.Errorf("%w: %q", intake.ErrNoSuchMessage, number)
	}
	declared, ok := q.config.Intake.Queries[message.Query]
	if !ok {
		return intake.OperatorQuestion{}, fmt.Errorf("message %s was recorded by query %s, which the configuration no longer declares", number, message.Query)
	}
	rules, err := q.rules(ctx, message.Query, declared)
	if err != nil {
		return intake.OperatorQuestion{}, fmt.Errorf("read the rules the question names: %w", err)
	}
	return intake.QuestionForOperator(message, declared, rules, q.redact), nil
}

func (q operatorIntakeQuestions) Answer(ctx context.Context, number string, decision intake.Decision, rule string) (string, error) {
	return q.answer(ctx, number, decision, rule)
}

// intakeQuestionsOnStatus reports a project whose questions reserved for the
// operator are listed on `yoyo status`: one that declares an intake query and
// has no Slack configured. Where Slack is configured they reach him by direct
// message, and the status shows them as a count, as it did before.
func intakeQuestionsOnStatus(cfg config.Config) bool {
	return !cfg.Slack.Enabled && cfg.Intake.Declared()
}

// intakeQuestionEntries renders each open question reserved for the operator
// that the record holds. A question whose rules cannot be read is still
// listed, saying so, because the question waits on him either way.
func intakeQuestionEntries(ctx context.Context, record interface {
	Read() (intake.State, error)
}, cfg config.Config, rules intake.RulesSource, redact func(string) string, zone *time.Location) []string {
	state, err := record.Read()
	if err != nil {
		return nil
	}
	var entries []string
	for _, number := range state.OpenOperatorQuestions() {
		message, ok := state.ByNumber(number)
		if !ok {
			continue
		}
		declared := cfg.Intake.Queries[message.Query]
		var held intakerules.Rules
		var problem string
		if _, ok := cfg.Intake.Queries[message.Query]; !ok {
			problem = "the configuration no longer declares query " + message.Query
		} else if read, err := rules(ctx, message.Query, declared); err != nil {
			problem = err.Error()
		} else {
			held = read
		}
		entries = append(entries, intakeQuestionEntry(intake.QuestionForOperator(message, declared, held, redact), problem, zone))
	}
	return entries
}
