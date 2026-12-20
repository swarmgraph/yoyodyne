package chat

// The Lead Product Manager's two actions on a question about an intake message
// (docs/designs/scheduled-message-intake.md, section 7).
//
// She is never shown the message: the question she is given holds its number,
// its query, the sender where the query lists it, the candidate rules with
// their wording, its size and when it was sent. "intake.test" has a fresh
// message reader answer one question of hers about it, to be answered yes or no, and hands back
// only yes, no or unclear, at most three times for one message. "intake.answer"
// answers it with ignore or a rule the rules document holds now. Neither names
// a work item: a message is not one. Both are carried out by internal/intake,
// which holds every limit, and an answer to start is admitted by the piece
// that starts work, not here.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

const (
	actionIntakeTest   = "intake.test"
	actionIntakeAnswer = "intake.answer"
)

// IntakeQuestions carries out the two actions. It is wired into the Lead
// Product Manager's conversation where the project declares an intake query,
// and a conversation without one refuses both.
type IntakeQuestions interface {
	// Test returns the one word a fresh reader answered: yes, no or unclear.
	Test(ctx context.Context, message, question string) (string, error)
	// Answer records ignore, or the rule to start, and says what it recorded.
	Answer(ctx context.Context, message, decision, rule string) (string, error)
}

// intakeMessageNumber is the shape of a message's number on the record.
var intakeMessageNumber = regexp.MustCompile(`^[0-9a-f]{10}$`)

func (a TrackerAction) intakeProblems() []error {
	var problems []error
	if !intakeMessageNumber.MatchString(strings.TrimSpace(a.IntakeMessage)) {
		problems = append(problems, fmt.Errorf("%s requires \"message\", the message's number exactly as the question gives it", a.Action))
	}
	switch a.Action {
	case actionIntakeTest:
		if question := strings.TrimSpace(a.IntakeQuestion); question == "" {
			problems = append(problems, errors.New("intake.test requires \"question\", one question about the message answered yes or no"))
		} else if len(question) > 300 {
			problems = append(problems, errors.New("intake.test's \"question\" is at most 300 bytes"))
		}
	case actionIntakeAnswer:
		switch decision, rule := strings.TrimSpace(a.Decision), strings.TrimSpace(a.IntakeRule); {
		case decision == "ignore" && rule != "":
			problems = append(problems, errors.New("intake.answer's ignore names no rule"))
		case decision == "start" && rule == "":
			problems = append(problems, errors.New("intake.answer's start names the rule in \"rule\""))
		case decision != "ignore" && decision != "start":
			problems = append(problems, fmt.Errorf("intake.answer's \"decision\" is ignore or start, not %q", decision))
		}
	}
	return problems
}

func (s *Session) carryOutIntakeQuestion(ctx context.Context, outcome *TrackerOutcome) {
	action := outcome.Action
	if s.options.IntakeQuestions == nil {
		outcome.fail(errors.New("this project runs no intake query, so there is no question to act on and nothing was recorded"))
		return
	}
	number := strings.TrimSpace(action.IntakeMessage)
	switch action.Action {
	case actionIntakeTest:
		word, err := s.options.IntakeQuestions.Test(ctx, number, strings.TrimSpace(action.IntakeQuestion))
		if err != nil {
			outcome.refused(fmt.Errorf("the test of intake message %s was not answered: %w", number, err))
			return
		}
		outcome.applied("tested intake message %s; the reader answered: %s", number, word)
	case actionIntakeAnswer:
		recorded, err := s.options.IntakeQuestions.Answer(ctx, number, strings.TrimSpace(action.Decision), strings.TrimSpace(action.IntakeRule))
		if err != nil {
			outcome.refused(fmt.Errorf("the answer to intake message %s was not recorded: %w", number, err))
			return
		}
		outcome.applied("answered intake message %s: %s", number, recorded)
	}
}
