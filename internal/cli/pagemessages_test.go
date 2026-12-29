package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// pageTestActor is a dashboard's actor over a state root of the test's own.
func pageTestActor(t *testing.T, lifetime context.Context, root string) *dashboardActor {
	t.Helper()
	actor := newDashboardActor(lifetime, filepath.Join(root, "none.yaml"), t.Output())
	actor.records = func() (pageMessageRecords, error) { return pageMessageRecordsIn(root, "yoyodyne") }
	// Nothing is still being written to the root as the test removes it.
	t.Cleanup(func() { waitUntilSent(t, actor) })
	return actor
}

// pageWorld is one role's conversation over real stores, and the messages from
// document pages kept beside it.
type pageWorld struct {
	t        *testing.T
	prepared preparedChat
	provider *capturingBackend
	records  pageMessageRecords
}

func newPageWorld(t *testing.T) *pageWorld {
	t.Helper()
	// The project has no tracker, so a turn's picture is gathered without one.
	parts, err := buildComponents(writeProjectConfig(t, withOwnProduct(portableConfig, "page-messages")))
	if err != nil {
		t.Fatal(err)
	}
	provider := &capturingBackend{result: backend.RunResult{Backend: domain.BackendClaudeCode, SessionID: "session-1", FinalText: "Fix it."}}
	prepared := preparedChat{parts: parts, provider: provider}
	if prepared.name, prepared.agent, err = conversationAgent(parts.config, domain.RoleProductManager, ""); err != nil {
		t.Fatal(err)
	}
	if prepared.account, err = conversationAccount(parts.config, parts.stateRoot, prepared.name); err != nil {
		t.Fatal(err)
	}
	prepared.identity = runstate.ConversationIdentity{Agent: prepared.name, Role: domain.RoleProductManager}
	if prepared.memories, err = runstate.NewMemoryStore(parts.stateRoot, parts.config.Product.ID); err != nil {
		t.Fatal(err)
	}
	records, err := pageMessageRecordsIn(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	prepared.store = records.conversations
	return &pageWorld{t: t, prepared: prepared, provider: provider, records: records}
}

// actor is a dashboard's actor over the world, whose sending the caller sets.
func (w *pageWorld) actor(lifetime context.Context) *dashboardActor {
	actor := newDashboardActor(lifetime, filepath.Join(w.t.TempDir(), "none.yaml"), w.t.Output())
	actor.records = func() (pageMessageRecords, error) { return w.records, nil }
	return actor
}

// dashboard is a dashboard over the world, whose messages go through the
// conversation itself, and a channel told as each sending ends.
func (w *pageWorld) dashboard(lifetime context.Context) (*dashboardActor, chan int) {
	actor, ended := w.actor(lifetime), make(chan int, 8)
	actor.converse = func(ctx context.Context, _ domain.AgentRole, request conversationRequest, stdin io.Reader, stdout, stderr io.Writer) int {
		code := converseWith(ctx, w.prepared, request, stdin, stdout, stderr)
		ended <- code
		return code
	}
	return actor, ended
}

const pageTestWords = "The operator asks why the queue is fair."

// accepted is a message a dashboard accepted, and then stopped.
func (w *pageWorld) accepted(at time.Time, before func(*runstate.HeldPageMessage)) string {
	w.t.Helper()
	held, err := w.records.messages.Accept(runstate.PageMessage{AcceptedAt: at, Document: "goals", Passage: "goals/1",
		Role: domain.RoleProductManager, Agent: w.prepared.name, Message: pageTestWords})
	if err != nil {
		w.t.Fatal(err)
	}
	if before != nil {
		before(held)
	}
	if err := held.Release(); err != nil {
		w.t.Fatal(err)
	}
	return held.Message().ID
}

// look has a dashboard look once and waits until nothing it began is left.
func (w *pageWorld) look(actor *dashboardActor) {
	w.t.Helper()
	if err := actor.lookForMessages(time.Now()); err != nil {
		w.t.Fatal(err)
	}
	w.idle(actor)
}

func (w *pageWorld) idle(actor *dashboardActor) {
	w.t.Helper()
	waitUntilSent(w.t, actor)
}

// waitUntilSent waits until the actor is sending nothing.
func waitUntilSent(t *testing.T, actor *dashboardActor) {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		actor.mu.Lock()
		left := len(actor.asking)
		actor.mu.Unlock()
		if left == 0 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("a sending never ended")
		}
	}
}

// logged is the identities on the conversation's log, in order.
func (w *pageWorld) logged() []string {
	w.t.Helper()
	conversation, err := w.prepared.store.Read(w.prepared.identity)
	if errors.Is(err, runstate.ErrNoConversation) {
		return nil
	}
	if err != nil {
		w.t.Fatal(err)
	}
	events, err := w.prepared.store.LoadEvents(conversation.ConversationID)
	if err != nil {
		w.t.Fatal(err)
	}
	var ids []string
	for _, event := range events {
		if mark, ok := runstate.PageMessageMarkOf(event); ok {
			ids = append(ids, mark.ID)
		}
	}
	return ids
}

func (w *pageWorld) kept() []runstate.PageMessage {
	w.t.Helper()
	kept, unread, err := w.records.messages.Messages()
	if err != nil || len(unread) > 0 {
		w.t.Fatal(unread, err)
	}
	return kept
}

func (w *pageWorld) wantSentOnce(id string) {
	w.t.Helper()
	if logged := w.logged(); len(logged) != 1 || logged[0] != id {
		w.t.Fatalf("the log holds %q, want %s once", logged, id)
	}
	if kept := w.kept(); len(kept) != 0 {
		w.t.Fatalf("the folder still holds %+v", kept)
	}
	if left, err := os.ReadDir(filepath.Join(filepath.Dir(w.records.conversations.Root()), "page-messages")); err != nil || len(left) != 0 {
		w.t.Fatalf("the folder still holds files %v, %v", left, err)
	}
	if w.provider.calls != 1 {
		w.t.Fatalf("the role was asked %d times, want once", w.provider.calls)
	}
}

// converse opens the conversation as a dashboard would and hands it over.
func (w *pageWorld) converse(do func(session interface {
	RecordPageMessage(string, runstate.PageMessageMark) error
}, conversationID string)) {
	w.t.Helper()
	hold, err := w.prepared.store.TryClaim(w.prepared.identity)
	if err != nil {
		w.t.Fatal(err)
	}
	defer hold.Release()
	session, err := w.prepared.open(context.Background(), hold, false, true, io.Discard)
	if err != nil {
		w.t.Fatal(err)
	}
	do(session, session.Evidence().ConversationID)
}

// begun is a conversation with a log already, and its identifier.
func (w *pageWorld) begun() string {
	w.t.Helper()
	if code := converseWith(context.Background(), w.prepared, conversationRequest{message: "Good morning."}, strings.NewReader(""), io.Discard, w.t.Output()); code != 0 {
		w.t.Fatal("the conversation could not be begun")
	}
	w.provider.calls = 0
	conversation, err := w.prepared.store.Read(w.prepared.identity)
	if err != nil {
		w.t.Fatal(err)
	}
	return conversation.ConversationID
}

func (w *pageWorld) attempt(held *runstate.HeldPageMessage, conversationID string) {
	w.t.Helper()
	size, err := w.records.conversations.LogBytes(conversationID)
	if err != nil {
		w.t.Fatal(err)
	}
	if err := held.Attempt(runstate.PageMessageAttempt{ConversationID: conversationID, LogBytes: size}); err != nil {
		w.t.Fatal(err)
	}
}

func TestAMessageADashboardStoppedBeforeSendingIsSentOnceByTheNext(t *testing.T) {
	t.Parallel()
	w := newPageWorld(t)
	id := w.accepted(time.Now(), nil)
	actor, _ := w.dashboard(context.Background())
	w.look(actor)
	w.wantSentOnce(id)
	w.look(actor)
	w.wantSentOnce(id)
}

func TestAMessageWhoseSendingBeganAndWasNotRecordedIsSentOnceByTheNext(t *testing.T) {
	t.Parallel()
	w := newPageWorld(t)
	conversation := w.begun()
	id := w.accepted(time.Now(), func(held *runstate.HeldPageMessage) { w.attempt(held, conversation) })
	actor, _ := w.dashboard(context.Background())
	w.look(actor)
	w.wantSentOnce(id)
}

// The dashboard stopped just after the message was recorded, with its file
// still there: the next one finds it on the log, sends nothing and removes the
// file.
func TestAMessageAlreadyOnTheLogIsNotSentAgain(t *testing.T) {
	t.Parallel()
	w := newPageWorld(t)
	w.begun()
	id := w.accepted(time.Now(), func(held *runstate.HeldPageMessage) {
		w.converse(func(session interface {
			RecordPageMessage(string, runstate.PageMessageMark) error
		}, conversation string) {
			w.attempt(held, conversation)
			if err := session.RecordPageMessage(pageTestWords, runstate.PageMessageMark{ID: held.Message().ID, AcceptedAt: held.Message().AcceptedAt}); err != nil {
				t.Fatal(err)
			}
		})
	})
	actor, _ := w.dashboard(context.Background())
	w.look(actor)
	if logged, kept := w.logged(), w.kept(); len(logged) != 1 || logged[0] != id || len(kept) != 0 || w.provider.calls != 0 {
		t.Fatalf("the log holds %q and the folder %+v, and the role was asked %d times", logged, kept, w.provider.calls)
	}
}

// Where the log cannot be read past the attempt, is shorter than the attempt
// says, or is gone, nothing is sent and the message says it is not known.
func TestAMessageWhoseLogCannotBeReadPastTheAttemptIsNotSentAndSaysSo(t *testing.T) {
	t.Parallel()
	for name, damage := range map[string]func(path string) error{
		"a line that cannot be read": func(path string) error {
			file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
			if err != nil {
				return err
			}
			_, err = file.WriteString("{\"torn")
			return errors.Join(err, file.Close())
		},
		"a log cut short": func(path string) error { return os.Truncate(path, 1) },
		"no log":          os.Remove,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newPageWorld(t)
			conversation := w.begun()
			w.accepted(time.Now(), func(held *runstate.HeldPageMessage) { w.attempt(held, conversation) })
			if err := damage(filepath.Join(w.records.conversations.Root(), conversation+".events.jsonl")); err != nil {
				t.Fatal(err)
			}
			actor, _ := w.dashboard(context.Background())
			w.look(actor)
			w.look(actor)
			kept := w.kept()
			if w.provider.calls != 0 || len(kept) != 1 || kept[0].Ending == nil || !kept[0].Ending.NotKnown || !strings.Contains(kept[0].Ending.Reason, "log of conversation") {
				t.Fatalf("the role was asked %d times, and the folder holds %+v", w.provider.calls, kept)
			}
		})
	}
}

func TestTwoDashboardsLookingAtOneMessageAtOnceSendItOnce(t *testing.T) {
	t.Parallel()
	w := newPageWorld(t)
	id := w.accepted(time.Now(), nil)
	first, _ := w.dashboard(context.Background())
	second, _ := w.dashboard(context.Background())
	start := make(chan struct{})
	var looking sync.WaitGroup
	for _, actor := range []*dashboardActor{first, second} {
		looking.Go(func() {
			<-start
			for range 20 {
				if err := actor.lookForMessages(time.Now()); err != nil {
					t.Error(err)
				}
			}
		})
	}
	close(start)
	looking.Wait()
	w.idle(first)
	w.idle(second)
	w.wantSentOnce(id)
}

// A dashboard that stops while the message waits for a busy conversation
// leaves the message on its way, and the next one sends it.
func TestADashboardThatIsStoppingWritesNoEnding(t *testing.T) {
	t.Parallel()
	w := newPageWorld(t)
	id := w.accepted(time.Now(), nil)
	hold, err := w.prepared.store.TryClaim(w.prepared.identity)
	if err != nil {
		t.Fatal(err)
	}
	lifetime, stop := context.WithCancel(context.Background())
	stopping, _ := w.dashboard(lifetime)
	if err := stopping.lookForMessages(time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := stopping.lookForMessages(time.Now()); err != nil {
		t.Fatal(err)
	}
	stop()
	w.idle(stopping)
	if kept := w.kept(); len(kept) != 1 || kept[0].Ending != nil || kept[0].Attempt != nil {
		t.Fatalf("after the dashboard stopped the folder holds %+v, want the message still on its way", kept)
	}
	if err := hold.Release(); err != nil {
		t.Fatal(err)
	}
	next, _ := w.dashboard(context.Background())
	w.look(next)
	w.wantSentOnce(id)
}

func TestAMessageAcceptedMoreThanADayAgoIsNotSentAndSaysSo(t *testing.T) {
	t.Parallel()
	w := newPageWorld(t)
	w.accepted(time.Now().Add(-25*time.Hour), nil)
	actor, _ := w.dashboard(context.Background())
	w.look(actor)
	kept := w.kept()
	if len(w.logged()) != 0 || len(kept) != 1 || kept[0].Ending == nil || kept[0].Ending.NotKnown || !strings.Contains(kept[0].Ending.Reason, "No dashboard was running to send it for a day") {
		t.Fatalf("the folder holds %+v", kept)
	}
	// It is shown for seven days after it ended, and then removed.
	if err := actor.lookForMessages(time.Now().Add(6 * 24 * time.Hour)); err != nil || len(w.kept()) != 1 {
		t.Fatalf("after six days the folder holds %+v, %v", w.kept(), err)
	}
	if err := actor.lookForMessages(time.Now().Add(8 * 24 * time.Hour)); err != nil || len(w.kept()) != 0 {
		t.Fatalf("after eight days the folder holds %+v, %v", w.kept(), err)
	}
}

// The same words sent again after an answer that failed are the same message
// to the role, and reach the log under the identity they were sent with then.
func TestTheSameWordsSentAgainAfterAFailedAnswerReachTheLogUnderTheNewIdentity(t *testing.T) {
	t.Parallel()
	w := newPageWorld(t)
	w.provider.err = errors.New("the provider went away")
	first := w.accepted(time.Now(), nil)
	actor, _ := w.dashboard(context.Background())
	w.look(actor)
	w.provider.err = nil
	second := w.accepted(time.Now(), nil)
	w.look(actor)
	if logged := w.logged(); len(logged) != 2 || logged[0] != first || logged[1] != second {
		t.Fatalf("the log holds %q, want %s and then %s", logged, first, second)
	}
	if kept := w.kept(); len(kept) != 0 {
		t.Fatalf("the folder still holds %+v", kept)
	}
}

// A message the conversation could not be opened for ends as not sent, with
// the reason, and is not tried again by itself.
func TestAMessageThatCouldNotBePutToTheConversationIsNotSent(t *testing.T) {
	t.Parallel()
	w := newPageWorld(t)
	w.accepted(time.Now(), nil)
	actor := w.actor(context.Background())
	asked := 0
	actor.converse = func(_ context.Context, _ domain.AgentRole, request conversationRequest, _ io.Reader, _, _ io.Writer) int {
		asked++
		request.page.failed(errors.New("no agent holds that role"))
		return 1
	}
	w.look(actor)
	w.look(actor)
	if kept := w.kept(); asked != 1 || len(kept) != 1 || kept[0].Ending == nil || kept[0].Ending.NotKnown || kept[0].Ending.Reason != "no agent holds that role" {
		t.Fatalf("it was tried %d times, and the folder holds %+v", asked, kept)
	}
}

// An accepted message is on disk, in its passage's thread and on its way from
// before the page is answered, whoever asks for it, and another to the same
// role is refused by the next dashboard too until it has gone.
func TestAnAcceptedMessageIsInItsThreadBeforeItsConversationHoldsIt(t *testing.T) {
	t.Parallel()
	w := newPageWorld(t)
	configPath := writeConfig(t, validConfig)
	lifetime, stop := context.WithCancel(context.Background())
	defer stop()
	actor := w.actor(lifetime)
	actor.configPath = configPath
	actor.converse = func(ctx context.Context, _ domain.AgentRole, _ conversationRequest, _ io.Reader, _, _ io.Writer) int {
		<-ctx.Done() // Her conversation is held by another turn throughout.
		return 1
	}
	ask := readmodel.PassageAsk{Document: "goals", Address: "goals/1", Text: "The queue is fair.", Question: "Why?"}
	ctx := dashboard.WithActing(context.Background(), dashboard.Acting{Person: "mason"})
	if _, err := actor.AskAboutPassage(ctx, ask); err != nil {
		t.Fatal(err)
	}
	thread, err := readmodel.ReadPassageThread(w.records.conversations, "goals", "goals/1", "")
	if err != nil || len(thread.Messages) != 1 {
		t.Fatalf("the thread reads %+v, %v", thread, err)
	}
	if sent := thread.Messages[0]; sent.Text != "Why?" || sent.Step != readmodel.StepOnItsWay || sent.AcceptedAt.IsZero() || !sent.StepAt.Equal(sent.AcceptedAt) {
		t.Fatalf("the message reads %+v", sent)
	}
	if kept := w.kept(); kept[0].By != "mason" {
		t.Fatalf("kept as %+v", kept[0])
	}
	stop()
	w.idle(actor)
	next := w.actor(context.Background())
	next.configPath = configPath
	if _, err := next.AskAboutPassage(ctx, ask); err == nil || !strings.Contains(err.Error(), "still on its way") {
		t.Fatalf("a second message was taken while the first waits: %v", err)
	}
}

// A message sent in place of one that failed names it, and takes its file away
// once it is itself kept. One about another document, and one still to be sent,
// stay.
func TestAMessageSentInPlaceOfAFailedOneRemovesItsFile(t *testing.T) {
	t.Parallel()
	w := newPageWorld(t)
	fail := func(held *runstate.HeldPageMessage) {
		if err := held.End(runstate.PageMessageEnding{Reason: "it could not be sent", At: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	failed := w.accepted(time.Now(), fail)
	actor := w.actor(context.Background())
	actor.configPath = writeConfig(t, validConfig)
	actor.converse = func(_ context.Context, _ domain.AgentRole, request conversationRequest, _ io.Reader, _, _ io.Writer) int {
		request.page.failed(errors.New("no agent holds that role"))
		return 1
	}
	ask := func(document string) {
		t.Helper()
		if _, err := actor.AskAboutPassage(context.Background(), readmodel.PassageAsk{Document: document, Address: "goals/1", Text: "Fair.", Question: "Why?", Replaces: failed}); err != nil {
			t.Fatal(err)
		}
		w.idle(actor)
	}
	ask("brief")
	if kept := w.kept(); len(kept) != 2 || kept[0].ID != failed {
		t.Fatalf("a message about another document took the failed one's file: %+v", kept)
	}
	ask("goals")
	kept := w.kept()
	if len(kept) != 2 || kept[0].Document != "brief" || kept[1].Document != "goals" || kept[1].Replaces != failed {
		t.Fatalf("the folder holds %+v", kept)
	}
	waiting := w.accepted(time.Now(), nil)
	if err := removeReplaced(w.records.messages, readmodel.PassageAsk{Document: "goals", Replaces: waiting}); err != nil || len(w.kept()) != 3 {
		t.Fatalf("a message still to be sent was taken away: %+v, %v", w.kept(), err)
	}
}

func TestAMessageThatCannotBeKeptIsRefused(t *testing.T) {
	t.Parallel()
	w := newPageWorld(t)
	// A link to a folder outside the state is a place the store will not write.
	folder := filepath.Join(filepath.Dir(w.records.conversations.Root()), "page-messages")
	if err := os.MkdirAll(filepath.Dir(folder), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), folder); err != nil {
		t.Fatal(err)
	}
	actor := w.actor(context.Background())
	actor.configPath = writeConfig(t, validConfig)
	actor.converse = func(context.Context, domain.AgentRole, conversationRequest, io.Reader, io.Writer, io.Writer) int {
		t.Error("a message that was refused was sent")
		return 0
	}
	ask := readmodel.PassageAsk{Document: "goals", Address: "goals/1", Text: "The queue is fair.", Question: "Why?"}
	for range 2 {
		if _, err := actor.AskAboutPassage(context.Background(), ask); err == nil || !strings.Contains(err.Error(), "could not be kept on this machine, so it was not accepted") {
			t.Fatalf("AskAboutPassage() error = %v", err)
		}
	}
}

// The factory's record of an act taken through the one dashboard says "a
// question" and "an edit".
func TestTheRecordOfAnActSaysAQuestionAndAnEdit(t *testing.T) {
	t.Setenv("YOYODYNE_STATE_HOME", t.TempDir())
	configPath := writeConfig(t, validConfig)
	ctx := dashboard.WithActing(context.Background(), dashboard.Acting{Person: "mason", ThroughMachine: true})
	for _, ask := range []readmodel.PassageAsk{
		{Document: "goals", Address: "goals/1", Text: "Fair.", Question: "Why?"},
		{Document: "goals", Address: "goals/1", Text: "Fair.", Edit: "Quite fair."},
	} {
		actor := pageTestActor(t, context.Background(), t.TempDir())
		actor.configPath = configPath
		done := make(chan struct{})
		actor.converse = func(context.Context, domain.AgentRole, conversationRequest, io.Reader, io.Writer, io.Writer) int {
			close(done)
			return 0
		}
		if _, err := actor.AskAboutPassage(ctx, ask); err != nil {
			t.Fatal(err)
		}
		<-done
	}
	resolved, err := loadConfiguration(configPath)
	if err != nil {
		t.Fatal(err)
	}
	store, err := interventionStoreOf(resolved)
	if err != nil {
		t.Fatal(err)
	}
	recorded, err := store.List()
	if err != nil || len(recorded) != 2 {
		t.Fatalf("recorded %+v, %v", recorded, err)
	}
	if !strings.Contains(recorded[0].Said, "sent the Lead Product Manager a question about passage") ||
		!strings.Contains(recorded[1].Said, "sent the Lead Product Manager an edit to passage") {
		t.Fatalf("recorded %q and %q", recorded[0].Said, recorded[1].Said)
	}
}
