package main

// The questions scenario: two questions the Lead Product Manager asked in a
// real conversation, kept in a temporary folder, and an actor that answers them
// by the conversation's own code. So a browser test can answer one and read the
// conversation's record for what the role will be told.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// questionsReply is the reply that asks them: one offering answers and naming a
// work item, and one offering none.
const questionsReply = "Two of these are yours.\n\n```yoyodyne-concern\n" + `{"concerns":[
 {"kind":"unplaceable","subject":"A billing page for hosted customers","detail":"No goal names billing, and the non-goals rule out a hosted control plane.","question":"Should the goals admit hosted billing, or is it out of scope?","options":["Add a goal for hosted billing","Leave it out of scope","Ask again after the first release"],"work_item":"yoyodyne-bill"},
 {"kind":"unplaceable","subject":"Reminders by text message","detail":"No goal names reminders outside the page.","question":"Who would read a reminder sent by text message?"}
]}` + "\n```\n"

// questions is the reader and the actor of the scenario. The embedded Actor is
// nil: the page offers none of the acts it does not define here.
type questions struct {
	fixtureReader
	dashboard.Actor
	root  string
	store *runstate.ConversationStore
}

type questionsBackend struct{}

func (questionsBackend) Run(context.Context, backend.RunRequest) (backend.RunResult, error) {
	return backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "session-1", FinalText: questionsReply}, nil
}

type questionsTracker struct{ chat.Tracker }

func (questionsTracker) Show(_ context.Context, id string) (beads.WorkItem, error) {
	return beads.WorkItem{ID: id, Title: "Billing for hosted customers"}, nil
}

func askQuestions(ctx context.Context, model fixtureReader) (*questions, error) {
	root, err := os.MkdirTemp("", "dashboard-questions-")
	if err != nil {
		return nil, err
	}
	asked := &questions{fixtureReader: model, root: root}
	if asked.store, err = runstate.NewConversationStore(root, "yoyodyne"); err == nil {
		var session *chat.Session
		if session, err = asked.open(); err == nil {
			_, err = session.Send(ctx, "What is waiting on me?")
		}
	}
	if err != nil {
		asked.remove()
		return nil, err
	}
	return asked, nil
}

func (q *questions) remove() { _ = os.RemoveAll(q.root) }

func (q *questions) open() (*chat.Session, error) {
	return chat.Open(chat.Options{
		Role: domain.RoleProductManager, Agent: string(domain.RoleProductManager), Backend: questionsBackend{}, Store: q.store, Tracker: questionsTracker{},
		Model: "opus", Provider: domain.BackendClaudeCode, AccountAlias: config.DefaultAccountAlias,
		Repository: q.root, ProductID: "yoyodyne", RepositoryID: "yoyodyne",
		Briefing: chat.Briefing{Text: "a sample product", GatheredAt: time.Now().UTC()},
	})
}

// serveOn hands the server the actor and the two people, and puts what a test
// needs to be one of them on the line it is told.
func (q *questions) serveOn(server *dashboard.Server, line *served) error {
	server.SetActor(q)
	line.Owner, line.Colleague, line.State = strings.Repeat("a1", 32), strings.Repeat("b2", 32), q.root
	return errors.Join(
		server.BindPerson(line.Owner, dashboard.Person{Name: "mason", Grants: []config.Grant{config.GrantOwnIntent}}),
		server.BindPerson(line.Colleague, dashboard.Person{Name: "colleague", Grants: []config.Grant{config.GrantDirectWork}}),
	)
}

// Standing is the fixture's, with what waits on the operator read from the
// conversation each time.
func (q *questions) Standing(ctx context.Context) (readmodel.Standing, error) {
	standing, err := q.fixtureReader.Standing(ctx)
	standing.OperatorDecisions, _ = readmodel.ReadOperatorDecisions(q.sources())
	return standing, err
}

func (q *questions) sources() readmodel.Sources { return readmodel.Sources{Conversations: q.store} }

func (q *questions) Find(_ context.Context, kind readmodel.DecisionKind, agent, conversation, id string) (readmodel.OperatorDecision, error) {
	if found, ok, _ := readmodel.FindOperatorDecision(q.sources(), kind, agent, conversation, id); ok {
		return found, nil
	}
	return readmodel.OperatorDecision{}, dashboard.ErrNotWaiting
}

func (q *questions) Answer(ctx context.Context, decision readmodel.OperatorDecision, answer string) (string, error) {
	hold, err := q.store.TryClaim(runstate.ConversationIdentity{Agent: decision.Agent, Role: decision.Role})
	if err != nil {
		return "", err
	}
	defer hold.Release()
	session, err := q.open()
	if err != nil {
		return "", err
	}
	outcome, err := session.AnswerShownConcern(chat.ShownConcern{
		ConversationID: decision.ConversationID, ConcernID: decision.ID, Digest: decision.Digest,
	}, answer, "the dashboard")
	if err != nil {
		return "", err
	}
	return readmodel.AnsweredSays(decision, outcome.Answer), nil
}

func (q *questions) Ask(_ context.Context, decision readmodel.OperatorDecision, _ string) (string, error) {
	return fmt.Sprintf("asked the %s about %s %s; nothing was decided", decision.AskRole.Title(), decision.Label, decision.ID), nil
}
