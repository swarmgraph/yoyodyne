package chat

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs"
	"github.com/mason-bryant/yoyodyne/internal/workflow/handoffs/crossing"
)

// answersRecorded keeps every hand-back asked of it.
type answersRecorded struct {
	asked    []EscalationAnswer
	returned int
	err      error
}

func (a *answersRecorded) ReturnAnswered(_ context.Context, answer EscalationAnswer) (int, error) {
	a.asked = append(a.asked, answer)
	return a.returned, a.err
}

// The Lead Product Manager's note, update, release from parking and grant on an
// item each ask for its escalated stop to be handed back, saying what she did,
// where and when, and the outcome says it went back. Every other action, an act
// that was not applied, and the same act in another role's conversation ask
// for nothing.
func TestTheLeadProductManagersAnsweringActsHandAnEscalationBack(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		action TrackerAction
		act    string
	}{
		{"a note", TrackerAction{Action: actionUpdate, ID: "yoyodyne-2kr.2", Note: "the label rules stand as written"}, "added a note to the item"},
		{"an update", TrackerAction{Action: actionUpdate, ID: "yoyodyne-2kr.2", Description: "narrowed to the label rules"}, "updated the item"},
		{"a release from parking", TrackerAction{Action: actionUnpark, ID: "yoyodyne-2kr.2"}, "released the item from parking"},
		{"a grant", TrackerAction{Action: actionGrant, ID: "yoyodyne-2kr.2", Budget: "repair"}, "granted a further raise of the item's limits"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			answers := &answersRecorded{returned: 1}
			session := &Session{
				options: Options{EscalationAnswers: answers, Clock: fixedClock{}},
				state:   runstate.Conversation{Role: domain.RoleProductManager, ConversationID: "chat-lpm", Turns: 12},
			}
			outcome := &TrackerOutcome{Action: tc.action, Applied: true, Summary: "done"}
			session.returnAnsweredEscalation(context.Background(), outcome)
			if len(answers.asked) != 1 {
				t.Fatalf("asked %#v, want one hand-back", answers.asked)
			}
			asked := answers.asked[0]
			if asked.WorkItemID != "yoyodyne-2kr.2" || asked.Act != tc.act || asked.Where != "in conversation chat-lpm, after turn 12" || !asked.At.Equal(fixedClock{}.Now()) {
				t.Fatalf("asked %#v, want %q on yoyodyne-2kr.2 in chat-lpm at the session's clock", asked, tc.act)
			}
			if !strings.Contains(outcome.Summary, "is back on her list of stopped runs for a decision") {
				t.Fatalf("summary = %q, want it to say the stop went back", outcome.Summary)
			}
			gave := handoffs.Giver{Act: handoffs.Act(outcome.Action.Action), Only: session.state.Role}
			took := handoffs.Of(readmodel.StoppageMover(runstate.State{Status: runstate.StatusFailed}, nil, false))
			switch tc.action.Action {
			case actionUpdate:
				crossing.Crossed(t, handoffs.AnsweredByUpdate, gave, took)
			case actionUnpark:
				crossing.Crossed(t, handoffs.AnsweredByRelease, gave, took)
			case actionGrant:
				crossing.Crossed(t, handoffs.AnsweredByGrant, gave, took)
			}
		})
	}

	for _, tc := range []struct {
		name    string
		role    domain.AgentRole
		action  TrackerAction
		applied bool
	}{
		{"another action", domain.RoleProductManager, TrackerAction{Action: actionReprioritize, ID: "yoyodyne-2kr.2"}, true},
		{"an act that was not applied", domain.RoleProductManager, TrackerAction{Action: actionUpdate, ID: "yoyodyne-2kr.2", Note: "x"}, false},
		{"the development manager's own note", domain.RoleDevelopmentManager, TrackerAction{Action: actionUpdate, ID: "yoyodyne-2kr.2", Note: "x"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			answers := &answersRecorded{returned: 1}
			session := &Session{
				options: Options{EscalationAnswers: answers, Clock: fixedClock{}},
				state:   runstate.Conversation{Role: tc.role, ConversationID: "chat-x", Turns: 3},
			}
			session.returnAnsweredEscalation(context.Background(), &TrackerOutcome{Action: tc.action, Applied: tc.applied})
			if len(answers.asked) != 0 {
				t.Fatalf("asked %#v, want nothing handed back", answers.asked)
			}
		})
	}
}

// A hand-back that fails leaves her act standing and says the stop stays held
// until her next act on the item; one that finds nothing escalated says nothing.
func TestAHandBackThatFailsIsSaidAndOneThatFindsNothingIsSilent(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		answers *answersRecorded
		says    string
	}{
		{"failed", &answersRecorded{err: errors.New("the docket could not be read")}, "could not be put back on her list (the docket could not be read)"},
		{"nothing escalated", &answersRecorded{}, ""},
	} {
		session := &Session{
			options: Options{EscalationAnswers: tc.answers, Clock: fixedClock{}},
			state:   runstate.Conversation{Role: domain.RoleProductManager, ConversationID: "chat-lpm", Turns: 2},
		}
		outcome := &TrackerOutcome{Action: TrackerAction{Action: actionUnpark, ID: "yoyodyne-ifd.429.256"}, Applied: true, Summary: "released"}
		session.returnAnsweredEscalation(context.Background(), outcome)
		if !outcome.Applied {
			t.Fatalf("%s: the act was undone, want it to stand", tc.name)
		}
		if tc.says == "" && outcome.Summary != "released" {
			t.Fatalf("%s: summary = %q, want nothing added", tc.name, outcome.Summary)
		}
		if tc.says != "" && !strings.Contains(outcome.Summary, tc.says) {
			t.Fatalf("%s: summary = %q, want it to say %q", tc.name, outcome.Summary, tc.says)
		}
	}
}
