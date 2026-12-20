package cli

// The questions about intake messages a query reserved for the operator
// (questions: person), as `yoyo status` lists them under "Yours to decide"
// where Slack is not in use (docs/designs/scheduled-message-intake.md,
// section 7).
//
// Section 7 lets a question's source link and one line of the AI reader's
// words reach him two ways only: the direct message the Slack process puts it
// in (internal/slack/intakequestion.go), or the list of what needs him where
// Slack is not in use. This is the second. It is read here, at his terminal,
// and handed to the standing's renderer as entries already written
// (readmodel.Standing.RenderLinesWithQuestions), so the standing never holds
// them and nothing that reads a standing — a channel message, a role's
// briefing, the dashboard, `yoyo status --json` — can carry them. A process
// the harness launched for a role gets none of it, as `yoyo intake show` is
// refused to one.

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/intake"
	"github.com/mason-bryant/yoyodyne/internal/intakerules"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
)

// statusIntakeQuestions is every open question reserved for the operator, each
// rendered as one entry under "Yours to decide", oldest asked first. It is
// nil, and the status shows what it did before, where Slack is configured,
// where the project declares no intake query, where the process was launched
// for a role, or where the record cannot be read (the intake line on the same
// status says why).
func statusIntakeQuestions(ctx context.Context, configPath string) []string {
	if _, launched := execution.LaunchedForRole(nil); launched {
		return nil
	}
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		return nil
	}
	cfg := resolved.Config
	if !intakeQuestionsOnStatus(cfg) {
		return nil
	}
	roots, err := resolveRoots(resolved)
	if err != nil {
		return nil
	}
	cfg.Product.Repository = roots.repository
	records, err := intake.NewRecords(roots.stateRoot, cfg.Product.ID)
	if err != nil {
		return nil
	}
	parts := components{config: cfg, repository: roots.repository, stateRoot: roots.stateRoot, worktreeRoot: roots.worktreeRoot}
	return intakeQuestionEntries(ctx, records, cfg, intakeRulesSource(parts),
		execution.NewRedactor(execution.SensitiveEnvironmentValues(os.Environ())...).Redact, operatorZone())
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

// intakeQuestionEntry is one question as an entry under "Yours to decide": a
// first line in the shape every entry there takes, then what the direct
// message would carry, each on a line of its own beneath it. The link is on a
// line with nothing else, exactly as the source gave it; the reader's line is
// under a line saying who wrote it.
func intakeQuestionEntry(question intake.OperatorQuestion, rulesProblem string, zone *time.Location) string {
	answer := ownership.Resolve(ownership.KindIntakeQuestion, ownership.Record{QuestionsToPerson: true})
	var entry strings.Builder
	fmt.Fprintf(&entry, "  the question about intake message %s from query %s — waiting on you to %s: `yoyo intake answer %s ignore` or `yoyo intake answer %s start <rule>`",
		question.Number, terminalSafe(question.Query), answer.Remedy, question.Number, question.Number)
	// The registry gives the reason as human-gate, whose own words name a work
	// item; this says it for a query, in the words the intake line on the same
	// status uses (readmodel.IntakeQueryCounts.says).
	entry.WriteString("; a step only you can take because you reserved the query's questions for yourself\n")
	fmt.Fprintf(&entry, "    Sender: %s\n", terminalSafe(oneLine(question.Sender)))
	fmt.Fprintf(&entry, "    Sent %s, %d bytes of text", intakeMoment(question.SentAt, zone), question.Size)
	if !question.AskedAt.IsZero() {
		fmt.Fprintf(&entry, "; asked %s, and it ends as ignored %d days after that unless you answer",
			intakeMoment(question.AskedAt, zone), int(intake.QuestionLife.Hours()/24))
	}
	entry.WriteString("\n")
	switch {
	case rulesProblem != "":
		fmt.Fprintf(&entry, "    Rules that might apply: could not be read: %s\n", terminalSafe(oneLine(rulesProblem)))
	case len(question.Rules) == 0:
		entry.WriteString("    Rules that might apply: the reader named none that the rules document holds now\n")
	default:
		entry.WriteString("    Rules that might apply:\n")
		for _, rule := range question.Rules {
			fmt.Fprintf(&entry, "      [%s] %s\n", terminalSafe(rule.ID), terminalSafe(oneLine(rule.Wording)))
		}
	}
	if question.Dropped > 0 && rulesProblem == "" {
		fmt.Fprintf(&entry, "    The reader also named %d rule(s) the rules document does not hold, left out here\n", question.Dropped)
	}
	if link, ok := plainWebLink(question.Link); ok {
		entry.WriteString("    The source message:\n")
		entry.WriteString("      " + link + "\n")
	} else if strings.TrimSpace(question.Link) != "" {
		fmt.Fprintf(&entry, "    The source's link is not a plain web address, so it is not shown here; `yoyo intake show %s` shows it\n", question.Number)
	}
	if question.ReaderLine != "" {
		if question.ByHarness {
			entry.WriteString("    Why it was asked, written by the harness:\n")
		} else {
			entry.WriteString("    Written by the AI reader from the message, and not checked:\n")
		}
		entry.WriteString("      > " + terminalSafe(oneLine(question.ReaderLine)) + "\n")
	}
	fmt.Fprintf(&entry, "    `yoyo intake show %s` shows the whole message\n", question.Number)
	return entry.String()
}

// plainWebLink is a source's link exactly as the source gave it, and false
// where it is not a plain web address: one with a space or a control
// character could be made to show other words, or drive the terminal, so it
// is not shown rather than shown changed.
func plainWebLink(link string) (string, bool) {
	if link == "" {
		return "", false
	}
	for _, r := range link {
		if unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) {
			return "", false
		}
	}
	parsed, err := url.Parse(link)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", false
	}
	return link, true
}

// oneLine keeps a value from outside on the line it is printed on.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}
