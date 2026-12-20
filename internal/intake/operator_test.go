package intake

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
)

// A message the reader decided to ignore records no ending line, and it still
// stands as ignored, and the operator can still start it.
func TestTheOperatorCanStartAMessageTheReaderIgnored(t *testing.T) {
	f, tracker := newStartFixture(t, config.DefaultIntakeLimits)
	number := f.message(t, "m1", "The export button crashes the page.", f.now.Add(-time.Hour))
	f.replies = []string{block(`{"decision":"ignore","reason":"not a report"}`)}
	f.read(t)
	got := f.recorded(t, number)
	if got.Ending != "" || got.Standing() != StandingIgnored || !got.EndedIgnored() || got.Standing().Waits() {
		t.Fatalf("ending %q, standing %q; want it ignored by the reader's decision", got.Ending, got.Standing())
	}
	if _, err := f.reader.Answer(context.Background(), number, DecisionStart, "slack-bug-report", AnsweredByOperator); err != nil {
		t.Fatalf("the operator's answer to an ignored message was refused: %v", err)
	}
	if got := f.recorded(t, number); got.Standing() != StandingAwaitingStart {
		t.Fatalf("standing %q after the answer, want it waiting to start", got.Standing())
	}
	if result := f.read(t); result.Started != 1 || len(tracker.created) != 1 {
		t.Fatalf("result = %+v, want the answer's item admitted", result)
	}
	if got := f.recorded(t, number); got.Standing() != StandingStarted || got.Standing().Waits() {
		t.Fatalf("standing %q, want started", got.Standing())
	}
}

// A message whose reading decided to start, or which is unread, has no
// question, and an answer to it is refused.
func TestAnAnswerIsRefusedForAMessageWithNoQuestionThatWasNotIgnored(t *testing.T) {
	f := newQuestionFixture(t, config.DefaultIntakeLimits, config.IntakeQuestionsPerson)
	number := f.message(t, "m1", "The export button crashes the page.", f.now.Add(-time.Hour))
	if got := f.recorded(t, number); got.Standing() != StandingUnread || !got.Standing().Waits() {
		t.Fatalf("standing %q, want unread", got.Standing())
	}
	_, err := f.reader.Answer(context.Background(), number, DecisionIgnore, "", AnsweredByOperator)
	if err == nil || !strings.Contains(err.Error(), "no question to answer") {
		t.Fatalf("Answer() = %v, want it refused", err)
	}
}

// The operator is shown the query, the listed sender, the rules with their
// wording, the link as the source gave it, and at most 300 bytes of the
// reader's words with secrets removed.
func TestTheOperatorsQuestionCarriesTheLinkAndOneBoundedLineOfTheReadersWords(t *testing.T) {
	f := newQuestionFixture(t, config.DefaultIntakeLimits, config.IntakeQuestionsPerson)
	number := f.askedMessage(t, "m1")
	f.read(t)
	state := f.state(t)
	if open := state.OpenOperatorQuestions(); len(open) != 1 || open[0] != number {
		t.Fatalf("open = %v, want %s", open, number)
	}
	message, _ := state.ByNumber(number)
	if message.Standing() != StandingQuestion {
		t.Fatalf("standing %q, want question", message.Standing())
	}
	redact := func(text string) string { return strings.ReplaceAll(text, "marmalade", "[REDACTED]") }
	question := QuestionForOperator(message, f.reader.Config.Intake.Queries["bugs"], questionRules, redact)
	if question.Query != "bugs" || question.Sender != "U-listed" || question.Link != hostileLink || question.AskedAt.IsZero() {
		t.Fatalf("question = %+v", question)
	}
	if len(question.Rules) != 2 || question.Rules[0].ID != "slack-bug-report" || !strings.Contains(question.Rules[0].Wording, "broken") {
		t.Fatalf("rules = %+v", question.Rules)
	}
	if question.ReaderLine != readerAskText[:len("is ")]+"[REDACTED] a crash" || question.ByHarness {
		t.Fatalf("reader line = %q", question.ReaderLine)
	}
	long := message
	decided := *message.Decided
	decided.Question = strings.Repeat("word\n", 200)
	long.Decided = &decided
	if line := QuestionForOperator(long, f.reader.Config.Intake.Queries["bugs"], questionRules, nil).ReaderLine; len(line) > MaxReaderLineBytes || strings.Contains(line, "\n") {
		t.Fatalf("the reader's line is %d bytes or more than one line", len(line))
	}

	// Once answered, it is no longer open.
	if _, err := f.reader.Answer(context.Background(), number, DecisionIgnore, "", AnsweredByOperator); err != nil {
		t.Fatal(err)
	}
	if open := f.state(t).OpenOperatorQuestions(); len(open) != 0 {
		t.Fatalf("open = %v after the answer", open)
	}
}
