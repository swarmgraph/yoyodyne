package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	backendapi "github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

type fakeIntakeQuestions struct {
	tests, answers []string
	err            error
}

func (f *fakeIntakeQuestions) Test(_ context.Context, message, question string) (string, error) {
	f.tests = append(f.tests, message+": "+question)
	return "unclear", f.err
}

func (f *fakeIntakeQuestions) Answer(_ context.Context, message, decision, rule string) (string, error) {
	f.answers = append(f.answers, message+": "+decision+" "+rule)
	return decision + " " + rule, f.err
}

func intakeQuestionOptions(t *testing.T, questions IntakeQuestions, action string) Options {
	t.Helper()
	options := testOptions(t, &fakeBackend{results: []backendapi.RunResult{
		{SessionID: "session-1", ResolvedModel: "claude-opus-5-20260514", FinalText: trackerReply("Settling the intake question.", action)},
		{SessionID: "session-1", ResolvedModel: "claude-opus-5-20260514", FinalText: "Done."},
	}})
	options.Role = domain.RoleProductManager
	options.Agent = string(domain.RoleProductManager)
	options.Tracker = &fakeTracker{}
	if questions != nil {
		options.IntakeQuestions = questions
	}
	return options
}

// The Lead Product Manager tests a message and answers it; each reaches the
// intake record's actions with the message's number and her words, and the
// test hands back only its word.
func TestTheLeadProductManagerTestsAndAnswersAnIntakeQuestion(t *testing.T) {
	t.Parallel()

	questions := &fakeIntakeQuestions{}
	reply := triageSend(t, intakeQuestionOptions(t, questions,
		`{"action":"intake.test","message":"0123456789","question":"Does this report something broken?","reason":"whether the bug rule applies"}`))
	if len(reply.Actions) != 1 || !reply.Actions[0].Applied || !strings.HasSuffix(reply.Actions[0].Summary, "answered: unclear") {
		t.Fatalf("actions = %#v", reply.Actions)
	}
	if len(questions.tests) != 1 || questions.tests[0] != "0123456789: Does this report something broken?" {
		t.Fatalf("tests = %#v", questions.tests)
	}
	reply = triageSend(t, intakeQuestionOptions(t, questions,
		`{"action":"intake.answer","message":"0123456789","decision":"start","rule":"slack-bug-report","reason":"the test said it is broken"}`))
	if len(reply.Actions) != 1 || !reply.Actions[0].Applied || len(questions.answers) != 1 || questions.answers[0] != "0123456789: start slack-bug-report" {
		t.Fatalf("actions = %#v, answers = %#v", reply.Actions, questions.answers)
	}
}

// A refusal from the intake record is said, and a conversation with no intake
// query wired refuses both actions.
func TestAnIntakeQuestionActionIsRefusedWhereItCannotBeCarriedOut(t *testing.T) {
	t.Parallel()

	reply := triageSend(t, intakeQuestionOptions(t, &fakeIntakeQuestions{err: errors.New("message has had its 3 tests")},
		`{"action":"intake.test","message":"0123456789","question":"Is it broken?","reason":"r"}`))
	if len(reply.Actions) != 1 || reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Failure, "3 tests") {
		t.Fatalf("actions = %#v, want the refusal said", reply.Actions)
	}
	reply = triageSend(t, intakeQuestionOptions(t, nil, `{"action":"intake.answer","message":"0123456789","decision":"ignore","reason":"r"}`))
	if len(reply.Actions) != 1 || reply.Actions[0].Applied || !strings.Contains(reply.Actions[0].Failure, "no intake query") {
		t.Fatalf("actions = %#v, want it refused with no intake query", reply.Actions)
	}
}

func TestAnIntakeQuestionActionIsCheckedBeforeItIsCarriedOut(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct{ name, action, want string }{
		{"an id", `{"action":"intake.test","id":"yoyodyne-1","message":"0123456789","question":"q?","reason":"r"}`, `does not take an id`},
		{"no message", `{"action":"intake.test","question":"q?","reason":"r"}`, `requires "message"`},
		{"no question", `{"action":"intake.test","message":"0123456789","reason":"r"}`, `requires "question"`},
		{"start with no rule", `{"action":"intake.answer","message":"0123456789","decision":"start","reason":"r"}`, `names the rule`},
		{"ignore with a rule", `{"action":"intake.answer","message":"0123456789","decision":"ignore","rule":"x","reason":"r"}`, `names no rule`},
		{"ask", `{"action":"intake.answer","message":"0123456789","decision":"ask","reason":"r"}`, `ignore or start`},
		{"a rule on a test", `{"action":"intake.test","message":"0123456789","question":"q?","rule":"x","reason":"r"}`, `intake.test does not take "rule"`},
	} {
		_, _, _, err := extractTrackerActions("```yoyodyne-tracker\n{\"actions\":[" + tc.action + "]}\n```")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want it to mention %q", tc.name, err, tc.want)
		}
	}
}

// Only the Lead Product Manager may test or answer: the development manager's
// authority does not hold them.
func TestOnlyTheLeadProductManagerActsOnIntakeQuestions(t *testing.T) {
	t.Parallel()
	for _, role := range []domain.AgentRole{domain.RoleDevelopmentManager, domain.RoleArchitect} {
		authority, _ := AuthorityFor(role)
		if authority.MayAct(actionIntakeTest) || authority.MayAct(actionIntakeAnswer) {
			t.Errorf("the %s may act on intake questions", role)
		}
	}
	if authority, _ := AuthorityFor(domain.RoleProductManager); !authority.MayAct(actionIntakeTest) || !authority.MayAct(actionIntakeAnswer) {
		t.Error("the Lead Product Manager may not act on intake questions")
	}
}
