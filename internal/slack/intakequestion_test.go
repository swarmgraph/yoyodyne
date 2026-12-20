package slack

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/intake"
)

const testIntakeNumber = "1a2b3c4d5e"

// fakeIntakeQuestions holds one open question and records each answer.
type fakeIntakeQuestions struct {
	open     []string
	question intake.OperatorQuestion
	answers  []string
}

func (f *fakeIntakeQuestions) Open() ([]string, error) { return f.open, nil }

func (f *fakeIntakeQuestions) Question(_ context.Context, number string) (intake.OperatorQuestion, error) {
	if number != f.question.Number {
		return intake.OperatorQuestion{}, errors.New("no such question")
	}
	return f.question, nil
}

func (f *fakeIntakeQuestions) Answer(_ context.Context, number string, decision intake.Decision, rule string) (string, error) {
	if rule == "no-such-rule" {
		return "", errors.New("the rules document holds no rule \"no-such-rule\"")
	}
	f.answers = append(f.answers, number+" "+string(decision)+" "+rule)
	f.open = nil
	return "your answer to intake message " + number + ": " + string(decision), nil
}

func newIntakeAskingSink(t *testing.T, link, readerLine string, operators ...string) (*Sink, *fakeIntakeQuestions, *recordedPosts) {
	t.Helper()
	sink, _, posts := newSteeringSink(t, operators...)
	questions := &fakeIntakeQuestions{open: []string{testIntakeNumber}, question: intake.OperatorQuestion{
		Number: testIntakeNumber, Query: "open-reports", Sender: "U999", Size: 64,
		SentAt: time.Date(2026, 11, 20, 16, 5, 0, 0, time.UTC), AskedAt: time.Date(2026, 11, 20, 17, 0, 0, 0, time.UTC),
		Rules: []intake.QuestionRule{{ID: "slack-bug-report", Wording: "A person reports something in the product that is broken."}},
		Link:  link, ReaderLine: readerLine,
	}}
	sink.intakeQuestions = questions
	return sink, questions, posts
}

// A question reserved for the operator reaches each operator once, as a
// direct message carrying the query, the sender, the rules, the link on a line
// of its own, and the reader's line, escaped and marked as not checked.
func TestAnIntakeQuestionIsPutToEachOperatorOnceInADirectMessage(t *testing.T) {
	t.Parallel()

	const link = "https://example.slack.com/archives/C1/p1?a=1&b=2"
	sink, _, posts := newIntakeAskingSink(t, link, "is it a crash <!channel> <@U1|boss>", testOperator, testStranger)
	for round := 0; round < 3; round++ {
		if err := sink.pass(context.Background()); err != nil {
			t.Fatalf("pass() error = %v", err)
		}
	}
	if len(posts.opened) != 2 || len(posts.requests) != 2 {
		t.Fatalf("opened %v and posted %d message(s), want each of the two operators asked once", posts.opened, len(posts.requests))
	}
	asked := posts.requests[0]
	if asked.Channel != "D"+testOperator || asked.ThreadTS != "" {
		t.Fatalf("the question = %#v, want it opening the direct message", asked)
	}
	for _, want := range []string{
		"A question about intake message " + testIntakeNumber + " is waiting on you", "Query open-reports", "Sender: U999",
		"• [slack-bug-report] A person reports something in the product that is broken.",
		"\n<https://example.slack.com/archives/C1/p1?a=1&amp;b=2>\n",
		"Written by the AI reader from the message, and not checked:\n> is it a crash &lt;!channel&gt; &lt;@U1|boss&gt;",
		"`ignore`", "`start <rule>`", "yoyo intake show " + testIntakeNumber,
	} {
		if !strings.Contains(asked.Text, want) {
			t.Errorf("the question does not say %q:\n%s", want, asked.Text)
		}
	}
	if strings.Contains(asked.Text, "<!channel>") || strings.Contains(asked.Text, "<@U1") {
		t.Errorf("the reader's line can mention somebody:\n%s", asked.Text)
	}
	decisions, err := sink.store.LoadDecisions()
	if err != nil {
		t.Fatal(err)
	}
	if !decisions.AskedOf(intakeQuestionMark+testIntakeNumber, testOperator) || !decisions.AskedOf(intakeQuestionMark+testIntakeNumber, testStranger) {
		t.Fatalf("decisions = %+v, want both asks remembered", decisions)
	}
}

// A link that is not a plain web address is not shown, because a link Slack
// reads differently could show words a sender chose as something else.
func TestAnIntakeLinkThatIsNotAPlainWebAddressIsNotShown(t *testing.T) {
	t.Parallel()

	for _, link := range []string{"javascript:alert(1)", "https://x.test/a|click here", "https://x.test/a b", "not a link"} {
		text := intakeQuestionText(intake.OperatorQuestion{Number: testIntakeNumber, Query: "q", Link: link})
		if strings.Contains(text, link) || !strings.Contains(text, "not a plain web address") {
			t.Errorf("link %q: the question shows it or does not say why not:\n%s", link, text)
		}
	}
}

// A reply in the question's thread is the operator's answer, and anything
// other than ignore or start with a rule records nothing and says so.
func TestAReplyInAnIntakeQuestionsThreadIsTheAnswer(t *testing.T) {
	t.Parallel()

	sink, questions, posts := newIntakeAskingSink(t, "https://x.test/1", "is it a crash", testOperator)
	if err := sink.pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	thread := posts.timestamps[0]
	reply := func(user, text, ts string) string {
		before := len(posts.requests)
		sink.steering.handle(context.Background(), envelopeFor(map[string]any{
			"type": "message", "user": user, "text": text, "ts": ts, "thread_ts": thread, "channel": "D" + testOperator,
		}))
		if len(posts.requests) != before+1 {
			t.Fatalf("reply %q: %d message(s) said, want one answer", text, len(posts.requests)-before)
		}
		said := posts.requests[len(posts.requests)-1]
		if said.ThreadTS != thread {
			t.Fatalf("reply %q was answered outside its thread: %#v", text, said)
		}
		return said.Text
	}

	if said := reply(testOperator, "maybe later", "1750000001.000100"); !strings.Contains(said, "Nothing was recorded") || len(questions.answers) != 0 {
		t.Fatalf("an unreadable reply: %q, answers %v", said, questions.answers)
	}
	if said := reply(testOperator, "start no-such-rule", "1750000001.000200"); !strings.Contains(said, "holds no rule") || len(questions.answers) != 0 {
		t.Fatalf("a rule the document does not hold: %q", said)
	}
	if said := reply(testOperator, "Start slack-bug-report", "1750000001.000300"); !strings.Contains(said, "Recorded") ||
		len(questions.answers) != 1 || questions.answers[0] != testIntakeNumber+" start slack-bug-report" {
		t.Fatalf("an answer: %q, answers %v", said, questions.answers)
	}
}

// Somebody the project granted nothing cannot answer, even in the thread.
func TestOnlyAnOperatorCanAnswerAnIntakeQuestion(t *testing.T) {
	t.Parallel()

	sink, questions, posts := newIntakeAskingSink(t, "", "", testOperator)
	if err := sink.pass(context.Background()); err != nil {
		t.Fatal(err)
	}
	answer := sink.steering.answerIntake(context.Background(), Decision{IntakeQuestion: testIntakeNumber}, inboundMessage{user: testStranger, text: "ignore"})
	if !strings.Contains(answer, "has not granted you direct-work") || len(questions.answers) != 0 {
		t.Fatalf("answer = %q, answers %v", answer, questions.answers)
	}
	if text := posts.requests[0].Text; strings.Contains(text, "source message") || strings.Contains(text, "not checked") {
		t.Fatalf("a question with no link and no reader's line says it has them:\n%s", text)
	}
}

// A message typed in the direct message rather than in a question's thread is
// told where to answer.
func TestAMisplacedAnswerToAnIntakeQuestionIsToldWhereToAnswer(t *testing.T) {
	t.Parallel()

	said := misplaced(Decision{IntakeQuestion: testIntakeNumber, Stopped: "the question"}, "", true)
	if !strings.Contains(said, "Nothing was recorded") || !strings.Contains(said, "intake message "+testIntakeNumber) || strings.Contains(said, "cleared") {
		t.Fatalf("misplaced = %q", said)
	}
}
