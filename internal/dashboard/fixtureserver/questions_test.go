package main

// The questions sample: two questions the Lead Product Manager asked in a
// real conversation, kept in a temporary folder, and an actor that answers them
// by the conversation's own code. So a browser test can answer one and read the
// conversation's record for what the role will be told.
//
// It is in this package's test binary and not in the command, because every
// conversation the product opens goes through the command line's one way in
// (internal/cli/conversationauthority_test.go), and only a test opens another.
// The browser tests build the binary (browser/setup.js) and start it with
// YOYO_QUESTIONS_SAMPLE naming the fixture directory.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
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

// servedQuestions is the line that says where the sample is served. Owner and
// Colleague are the tokens of two people, the second without the grant
// answering needs, and State the folder the conversation is kept in.
type servedQuestions struct {
	served
	Owner     string `json:"owner"`
	Colleague string `json:"colleague"`
	State     string `json:"state"`
}

func TestMain(m *testing.M) {
	if fixtures := os.Getenv("YOYO_QUESTIONS_SAMPLE"); fixtures != "" {
		if err := serveQuestions(fixtures); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

// serveQuestions serves the sample until standard input closes, so it ends with
// the test that started it however that ends.
func serveQuestions(fixtures string) error {
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		stop()
	}()
	asked, err := askQuestions(ctx, fixtures)
	if err != nil {
		return err
	}
	defer asked.remove()
	server, err := dashboard.New("yoyodyne", asked)
	if err != nil {
		return err
	}
	url, err := server.Listen(0)
	if err != nil {
		return err
	}
	line := servedQuestions{served: served{Scenario: "questions", URL: url, Token: server.Token()}}
	if err := asked.serveOn(server, &line); err != nil {
		return err
	}
	if err := json.NewEncoder(os.Stdout).Encode(line); err != nil {
		return err
	}
	return server.Serve(ctx)
}

// The sample holds the two questions, and an answer to one takes it off the
// list and leaves the other.
func TestTheQuestionsSampleTakesAnAnswer(t *testing.T) {
	asked, err := askQuestions(context.Background(), filepath.Join("..", "testdata", "fixtures"))
	if err != nil {
		t.Fatal(err)
	}
	defer asked.remove()
	before, err := asked.Standing(context.Background())
	if err != nil || len(before.OperatorDecisions) != 2 {
		t.Fatalf("the sample lists %+v, %v; want its two questions", before.OperatorDecisions, err)
	}
	said, err := asked.Answer(context.Background(), before.OperatorDecisions[0], "2")
	if err != nil || !strings.Contains(said, "Leave it out of scope") {
		t.Fatalf("Answer() = %q, %v", said, err)
	}
	if after, err := asked.Standing(context.Background()); err != nil || len(after.OperatorDecisions) != 1 {
		t.Fatalf("after the answer the sample lists %+v, %v; want the other question", after.OperatorDecisions, err)
	}
}

// questionsReply is the reply that asks them: one offering answers and naming a
// work item, and one offering none.
const questionsReply = "Two of these are yours.\n\n```yoyodyne-concern\n" + `{"concerns":[
 {"kind":"unplaceable","subject":"A billing page for hosted customers","detail":"No goal names billing, and the non-goals rule out a hosted control plane.","question":"Should the goals admit hosted billing, or is it out of scope?","options":["Add a goal for hosted billing","Leave it out of scope","Ask again after the first release"],"work_item":"yoyodyne-bill"},
 {"kind":"unplaceable","subject":"Reminders by text message","detail":"No goal names reminders outside the page.","question":"Who would read a reminder sent by text message?"}
]}` + "\n```\n"

// questions is the reader and the actor of the sample. The embedded Actor is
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

func askQuestions(ctx context.Context, fixtures string) (*questions, error) {
	model, err := reader(fixtures, scenarios["quiet"])
	if err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp("", "dashboard-questions-")
	if err != nil {
		return nil, err
	}
	asked := &questions{fixtureReader: model.(fixtureReader), root: root}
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
func (q *questions) serveOn(server *dashboard.Server, line *servedQuestions) error {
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
