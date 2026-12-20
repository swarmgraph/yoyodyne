package cli

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/intake"
	"github.com/mason-bryant/yoyodyne/internal/intakerules"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

type statusIntakeRecord struct{ state intake.State }

func (r statusIntakeRecord) Read() (intake.State, error) { return r.state, nil }

// statusIntakeLink carries a work item's id, so a rendering that put a state
// beside an id inside it would be caught.
const statusIntakeLink = "https://chat.example.test/archives/C1/p17?ref=yoyodyne-ifd.7"

func statusIntakeFixture(questionWords string) (statusIntakeRecord, config.Config, intake.RulesSource) {
	asked := time.Date(2026, 12, 20, 17, 20, 0, 0, time.UTC)
	message := &intake.Recorded{
		Message: intake.Message{Number: "4f2a", Query: "bugs", Sender: "U-listed", SentAt: asked.Add(-10 * time.Minute),
			Link: statusIntakeLink, Text: "the export button does nothing", Size: 812},
		Decided: &intake.Decided{Decision: intake.DecisionAsk, Candidates: []string{"slack-bug-report", "gone-rule"}, Question: questionWords},
		Asked:   &intake.Asked{To: config.IntakeQuestionsPerson, At: asked},
	}
	toProductManager := &intake.Recorded{
		Message: intake.Message{Number: "9b1c", Query: "bugs", Sender: "U-listed", Link: "https://chat.example.test/other"},
		Decided: &intake.Decided{Decision: intake.DecisionAsk, Question: "not his"},
		Asked:   &intake.Asked{To: config.IntakeQuestionsLeadProductManager, At: asked},
	}
	state := intake.State{
		Messages: map[string]*intake.Recorded{"k1": message, "k2": toProductManager},
		Numbers:  map[string]string{"4f2a": "k1", "9b1c": "k2"},
		Queries:  map[string]*intake.QueryState{"bugs": {Messages: 2}},
	}
	cfg := config.Config{Intake: config.Intake{Queries: map[string]config.IntakeQuery{"bugs": {Senders: []string{"U-listed"}}}}}
	rules := func(context.Context, string, config.IntakeQuery) (intakerules.Rules, error) {
		return intakerules.Rules{Parsed: intakerules.Parsed{Rules: []intakerules.Rule{{ID: "slack-bug-report", Description: "Something in the product is broken."}}}}, nil
	}
	return statusIntakeRecord{state: state}, cfg, rules
}

// Where Slack is not in use, an open question reserved for the operator is on
// the needs-a-human line of `yoyo status`, counted as his, with the query, the
// sender, the rules that might apply, the link exactly as the source gave it
// on a line of its own, and the reader's line with secrets removed, marked as
// the AI reader's and not checked. Every time is in his zone, named.
func TestStatusListsTheOperatorsIntakeQuestionWithItsLinkAndTheReadersLine(t *testing.T) {
	record, cfg, rules := statusIntakeFixture("is the marmalade token\nleaking a crash?")
	zone := time.FixedZone("PST", -8*60*60)
	redact := func(text string) string { return strings.ReplaceAll(text, "marmalade", "[REDACTED]") }
	entries := intakeQuestionEntries(context.Background(), record, cfg, rules, redact, zone)
	if len(entries) != 1 {
		t.Fatalf("entries = %q, want only the question reserved for the operator", entries)
	}
	rendered := readmodel.Standing{}.RenderLinesWithQuestions(entries)
	for _, want := range []string{
		"Needs a human (1):\n  Yours to decide (1):\n",
		"the question about intake message 4f2a from query bugs — waiting on you to answer the question with ignore or a rule the rules document holds: `yoyo intake answer 4f2a ignore` or `yoyo intake answer 4f2a start <rule>`; a step only you can take because you reserved the query's questions for yourself\n",
		"      Sender: U-listed\n",
		"Sent 2026-12-20 09:10 PST, 812 bytes of text; asked 2026-12-20 09:20 PST, and it ends as ignored 7 days after that unless you answer",
		"        [slack-bug-report] Something in the product is broken.\n",
		"The reader also named 1 rule(s) the rules document does not hold",
		"      The source message:\n        " + statusIntakeLink + "\n",
		"      Written by the AI reader from the message, and not checked:\n        > is the [REDACTED] token leaking a crash?\n",
	} {
		if !strings.Contains(rendered, want) {
			t.Errorf("status does not say %q:\n%s", want, rendered)
		}
	}
	for _, line := range strings.Split(rendered, "\n") {
		if strings.Contains(line, statusIntakeLink) && strings.TrimSpace(line) != statusIntakeLink {
			t.Errorf("the link is inside a sentence: %q", line)
		}
	}
	for _, absent := range []string{"marmalade", "the export button", "not his", "UTC"} {
		if strings.Contains(rendered, absent) {
			t.Errorf("status shows %q:\n%s", absent, rendered)
		}
	}
}

// A link that is not a plain web address is not shown changed: it is left out,
// saying where it can be read whole.
func TestStatusLeavesOutAnIntakeLinkThatIsNotAPlainWebAddress(t *testing.T) {
	record, cfg, rules := statusIntakeFixture("a crash?")
	for _, link := range []string{"javascript:alert(1)", "https://x.test/a b", "https://x.test/\x1b[2J"} {
		record.state.Messages["k1"].Link = link
		entries := intakeQuestionEntries(context.Background(), record, cfg, rules, nil, time.UTC)
		if len(entries) != 1 || strings.Contains(entries[0], link) || !strings.Contains(entries[0], "is not a plain web address, so it is not shown here; `yoyo intake show 4f2a` shows it") {
			t.Errorf("link %q is shown as %q", link, entries)
		}
	}
}

// A question whose rules cannot be read is still listed, saying so.
func TestStatusListsAnIntakeQuestionWhoseRulesCannotBeRead(t *testing.T) {
	record, cfg, _ := statusIntakeFixture("a crash?")
	failing := func(context.Context, string, config.IntakeQuery) (intakerules.Rules, error) {
		return intakerules.Rules{}, errors.New("git is not there")
	}
	entries := intakeQuestionEntries(context.Background(), record, cfg, failing, nil, time.UTC)
	if len(entries) != 1 || !strings.Contains(entries[0], "Rules that might apply: could not be read: git is not there") || !strings.Contains(entries[0], statusIntakeLink) {
		t.Fatalf("entries = %q", entries)
	}
}

// Where Slack is configured, the questions reach the operator by direct
// message, and `yoyo status` shows them as it did before: no entry, so the
// needs-a-human line is RenderLines exactly.
func TestStatusListsIntakeQuestionsOnlyWhereSlackIsNotInUse(t *testing.T) {
	_, cfg, _ := statusIntakeFixture("a crash?")
	if !intakeQuestionsOnStatus(cfg) {
		t.Fatal("a project with intake and no Slack does not list its questions on status")
	}
	cfg.Slack.Enabled = true
	if intakeQuestionsOnStatus(cfg) {
		t.Fatal("a project with Slack configured lists its questions on status")
	}
	if intakeQuestionsOnStatus(config.Config{}) {
		t.Fatal("a project with no intake query lists questions on status")
	}
	standing := readmodel.Standing{}
	if got, want := standing.RenderLinesWithQuestions(nil), standing.RenderLines(); got != want || !strings.Contains(got, "Needs a human: nothing") {
		t.Fatalf("with no question the lines read\n%s\nwant\n%s", got, want)
	}
}
