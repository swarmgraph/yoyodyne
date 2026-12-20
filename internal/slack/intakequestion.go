package slack

// A question about an intake message, put to the operator where he reserved
// the query's questions for himself (questions: person), and his answer in its
// thread (docs/designs/scheduled-message-intake.md, section 7).
//
// It is a direct message to each operator and never a channel message: the
// link to the source message and one line of the AI reader's words come from
// outside, and the design lets them reach him only on his own surfaces. The
// rest is the harness's own wording: the query, the sender, the rules that
// might apply. The link is posted exactly as the source gave it, on a line of
// its own and only as a link, never inside a sentence the harness writes; the
// reader's line is cut to 300 bytes, has the values the harness holds as
// secrets removed before it gets here, is escaped so it cannot mention anybody
// or make a link, and is marked as written by the AI reader and not checked.
//
// Each ask is remembered in the decision map the stopped-line asks use, under
// a mark of its own, so an operator is asked once about one question and a
// reply in its thread is read as the answer: `ignore`, or `start <rule>`. The
// answer goes through the intake package, as `yoyo intake answer` does, and
// nothing here decides anything about the message.

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/intake"
	"github.com/mason-bryant/yoyodyne/internal/notify"
)

// IntakeQuestions is the intake record's questions reserved for the operator.
type IntakeQuestions interface {
	// Open is the number of every question asked of the operator that is still
	// open.
	Open() ([]string, error)
	// Question is one of them as he is shown it.
	Question(ctx context.Context, number string) (intake.OperatorQuestion, error)
	// Answer records his answer, ignore or start with a rule, and says what
	// it recorded.
	Answer(ctx context.Context, number string, decision intake.Decision, rule string) (string, error)
}

// intakeQuestionMark is what an ask about an intake message is remembered
// under in the decision map, before the message's number.
const intakeQuestionMark = "intake-question:"

// askIntake puts every open question reserved for the operator to each
// operator not yet asked about it. Like the stopped-line ask, it reports no
// error: a workspace that will not take a direct message costs that message,
// which is asked again on the next pass.
func (s *Sink) askIntake(ctx context.Context) {
	if s.intakeQuestions == nil || s.steering == nil || len(s.operators) == 0 {
		return
	}
	numbers, err := s.intakeQuestions.Open()
	if err != nil {
		s.log("the questions about intake messages could not be read, so nobody was asked about one: %v", err)
		return
	}
	if len(numbers) == 0 {
		return
	}
	asked, err := s.store.LoadDecisions()
	if err != nil {
		s.log("what has already been asked could not be read, so nobody was asked about an intake message: %v", err)
		return
	}
	for _, number := range numbers {
		mark := intakeQuestionMark + number
		var question *intake.OperatorQuestion
		for _, member := range s.operators {
			member = strings.TrimSpace(member)
			if member == "" || asked.AskedOf(mark, member) {
				continue
			}
			if ctx.Err() != nil {
				return
			}
			if question == nil {
				read, err := s.intakeQuestions.Question(ctx, number)
				if err != nil {
					s.log("the question about intake message %s could not be read, so it is put on a later pass: %v", number, err)
					break
				}
				question = &read
			}
			put, err := s.putIntake(ctx, member, *question)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				s.log("the question about intake message %s could not be put to %s; it is put to them again on the next pass: %v", number, member, err)
				continue
			}
			asked.Record(put)
			if err := s.store.SaveDecisions(asked); err != nil {
				s.log("%s was asked about intake message %s, but that could not be remembered, so a reply in that thread will not be read as the answer: %v", member, number, err)
				return
			}
		}
	}
}

// putIntake sends one question to one operator, and says where it was asked.
// It is posted as written, without the rendering that shows work items with
// their state, because the reader's line and the link are words from outside
// that nothing should rewrite.
func (s *Sink) putIntake(ctx context.Context, member string, question intake.OperatorQuestion) (Decision, error) {
	channel, err := s.openConversation(ctx, member)
	if err != nil {
		return Decision{}, fmt.Errorf("open the direct message with %s: %w", member, err)
	}
	identity := s.appearance.Identity(notify.Harness())
	emoji, iconURL := icon(identity.Avatar)
	if err := s.pace.wait(ctx); err != nil {
		return Decision{}, err
	}
	opened, err := s.api.Post(ctx, Message{
		Channel:   channel,
		Text:      intakeQuestionText(question),
		Username:  identity.Name,
		IconEmoji: emoji,
		IconURL:   iconURL,
	})
	if err != nil {
		return Decision{}, err
	}
	s.log("asked %s about intake message %s", member, question.Number)
	return Decision{
		Mark:           intakeQuestionMark + question.Number,
		Member:         member,
		Channel:        channel,
		ThreadTS:       opened,
		Stopped:        fmt.Sprintf("the question about intake message %s from query %s", question.Number, question.Query),
		IntakeQuestion: question.Number,
		AskedAt:        s.clock().UTC(),
	}, nil
}

// intakeQuestionText is the one message a question is put in.
func intakeQuestionText(question intake.OperatorQuestion) string {
	var text strings.Builder
	fmt.Fprintf(&text, "*A question about intake message %s is waiting on you.* Query %s could not tell whether the message falls under one of its rules, and you reserved its questions for yourself. "+
		"Reply in this thread with `ignore`, or `start <rule>` naming a rule the rules document holds now.\n\n",
		question.Number, slackEscape(question.Query))
	fmt.Fprintf(&text, "Sender: %s\n", slackEscape(question.Sender))
	fmt.Fprintf(&text, "Sent: %s; %d bytes of text\n", question.SentAt.Local().Format("2006-01-02 15:04 MST"), question.Size)
	if !question.AskedAt.IsZero() {
		fmt.Fprintf(&text, "Asked: %s; it ends as ignored %d days after that unless you answer, and an answer after that still counts\n",
			question.AskedAt.Local().Format("2006-01-02 15:04 MST"), int(intake.QuestionLife.Hours()/24))
	}
	if len(question.Rules) == 0 {
		text.WriteString("Rules that might apply: the reader named none that the rules document holds now.\n")
	} else {
		text.WriteString("Rules that might apply:\n")
		for _, rule := range question.Rules {
			fmt.Fprintf(&text, "• [%s] %s\n", slackEscape(rule.ID), slackEscape(rule.Wording))
		}
	}
	if question.Dropped > 0 {
		fmt.Fprintf(&text, "The reader also named %d rule(s) the document does not hold, left out here.\n", question.Dropped)
	}
	if link, ok := slackLink(question.Link); ok {
		fmt.Fprintf(&text, "\nThe source message:\n%s\n", link)
	} else if strings.TrimSpace(question.Link) != "" {
		text.WriteString("\nThe source's link is not a plain web address, so it is not shown here.\n")
	}
	if question.ReaderLine != "" {
		if question.ByHarness {
			text.WriteString("\nWhy it was asked, written by the harness:\n")
		} else {
			text.WriteString("\nWritten by the AI reader from the message, and not checked:\n")
		}
		fmt.Fprintf(&text, "> %s\n", slackEscape(question.ReaderLine))
	}
	fmt.Fprintf(&text, "\n`yoyo intake show %s` at your terminal shows the whole message.", question.Number)
	return text.String()
}

// slackLink is a source's link as Slack shows a link and nothing else, and
// false where it is not a plain web address: one with spaces or the characters
// Slack reads as the edges of a link could be made to show other words.
func slackLink(link string) (string, bool) {
	link = strings.TrimSpace(link)
	if link == "" || strings.ContainsAny(link, " \t\r\n<>|") {
		return "", false
	}
	parsed, err := url.Parse(link)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return "", false
	}
	return "<" + strings.ReplaceAll(link, "&", "&amp;") + ">", true
}

// slackEscape escapes the three characters Slack reads as control, so text
// from outside cannot mention anybody, make a link, or name a channel.
func slackEscape(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text)
}

// answerIntake is what a reply in the thread of a question about an intake
// message does, and the sentence that says so.
func (s *steering) answerIntake(ctx context.Context, asked Decision, message inboundMessage) string {
	if !s.operators[message.user] {
		return "Nothing was recorded: this project has not granted you direct-work with a bound Slack member id, and an answer is only taken from somebody who holds it. `operators` in .yoyodyne/config.yaml is where that grant lives."
	}
	if s.sink.intakeQuestions == nil {
		return "Nothing was recorded: this Slack process was started without the intake record, so the answer cannot be written here. `yoyo intake answer " + asked.IntakeQuestion + " ignore` or `yoyo intake answer " + asked.IntakeQuestion + " start <rule>` at your terminal records it."
	}
	decision, rule, ok := parseIntakeReply(message.text)
	if !ok {
		return "Nothing was recorded: reply with `ignore`, or `start <rule>` naming a rule the rules document holds."
	}
	said, err := s.sink.intakeQuestions.Answer(ctx, asked.IntakeQuestion, decision, rule)
	if err != nil {
		return "Nothing was recorded: " + err.Error()
	}
	return "Recorded: " + said
}

// parseIntakeReply reads `ignore` or `start <rule>`, in any case, with
// nothing else.
func parseIntakeReply(text string) (intake.Decision, string, bool) {
	words := strings.Fields(strings.TrimSpace(text))
	switch {
	case len(words) == 1 && strings.EqualFold(words[0], string(intake.DecisionIgnore)):
		return intake.DecisionIgnore, "", true
	case len(words) == 2 && strings.EqualFold(words[0], string(intake.DecisionStart)):
		return intake.DecisionStart, strings.Trim(words[1], "`"), true
	}
	return "", "", false
}
