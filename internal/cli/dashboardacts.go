package cli

// The operator's decisions, taken from the dashboard and carried out here by
// the code the command-line verbs run.
//
// The dashboard decides who is acting and whether they may (internal/dashboard,
// acts.go); this is what it hands an allowed act to, and it invents nothing the
// command line cannot do. A proposed change to a document is decided through
// recordAmendmentDecision, which is `yoyo amendment approve` and `decline`. A
// document an owning role wrote, and work an agent proposed, are decided in
// that agent's conversation by the message `yoyo agent chat <agent> --message`
// carries — "approve document-4.1", "decline 3.1 <reason>" — read by the same
// session methods, which record the operator's approval exactly as they do for
// a message typed at a terminal. A document is decided only as the page showed
// it: in the conversation it was shown from, and only while the text waiting
// under its number is the text shown (chat.Session.DecideShownWrite). A
// question a role asked is answered the same way (chat.Session.AnswerShownConcern),
// with the record "answer c5.1 <answer>" makes and where it was given beside
// it. Unlike that command, a message here that
// turns out to decide nothing is refused rather than said to the agent, so a
// decision made elsewhere in the meantime never becomes a provider turn.
//
// Asking first is the one act that reaches a role: the question goes to the
// conversation of the role that raised the decision, or the Lead Product
// Manager's where that role cannot be reached in one, as the message
// `yoyo agent chat <agent> --message` sends, and decides nothing. It is sent in
// the background, under the dashboard's own lifetime, because a turn takes
// minutes and a page cannot hold a request open that long; the answer is in
// that conversation, where every answer the role gives is. A message about a
// passage of a document is kept on disk until that conversation holds it
// (pagemessages.go).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/dashboard"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/intervention"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// dashboardActor is the dashboard's Actor over this product's records.
type dashboardActor struct {
	configPath string
	// lifetime is the dashboard's own, which an ask's turn runs under once the
	// request that asked it has been answered.
	lifetime context.Context
	stderr   io.Writer
	// asking is the conversations a question from the page is in flight in, so
	// a second press waits for the first rather than queuing a second turn.
	mu     sync.Mutex
	asking map[string]bool
	// converse is the conversation one message is sent through; it is converse
	// itself everywhere but a test.
	converse func(ctx context.Context, role domain.AgentRole, request conversationRequest, stdin io.Reader, stdout, stderr io.Writer) int
	// decideInConversation carries out one decision in an agent's
	// conversation; it is decideInConversation everywhere but a test.
	decideInConversation func(ctx context.Context, configPath string, decision readmodel.OperatorDecision, approve bool, reason string, stderr io.Writer) (string, error)
	// answerInConversation gives one answer in an agent's conversation; it is
	// answerInConversation everywhere but a test.
	answerInConversation func(ctx context.Context, configPath string, decision readmodel.OperatorDecision, answer, givenOn string, stderr io.Writer) (string, error)
	// records opens what keeps the messages sent from a document's page; it is
	// openPageMessageRecords everywhere but a test.
	records func() (pageMessageRecords, error)
}

var _ dashboard.Actor = (*dashboardActor)(nil)

func newDashboardActor(lifetime context.Context, configPath string, stderr io.Writer) *dashboardActor {
	return &dashboardActor{
		configPath: configPath, lifetime: lifetime, stderr: stderr, asking: map[string]bool{},
		converse:             converse,
		answerInConversation: answerInConversation,
		records:              func() (pageMessageRecords, error) { return openPageMessageRecords(configPath) },
		decideInConversation: func(ctx context.Context, configPath string, decision readmodel.OperatorDecision, approve bool, reason string, stderr io.Writer) (string, error) {
			return decideInConversation(ctx, lifetime, configPath, decision, approve, reason, stderr)
		},
	}
}

// Find reads the decision fresh, from the same derivation the page's list
// came from.
func (a *dashboardActor) Find(_ context.Context, kind readmodel.DecisionKind, agent, conversation, id string) (readmodel.OperatorDecision, error) {
	found, ok, problem := readmodel.FindOperatorDecision(standingSources(a.configPath), kind, agent, conversation, id)
	if ok {
		return found, nil
	}
	if problem != "" {
		return readmodel.OperatorDecision{}, errors.New(problem)
	}
	return readmodel.OperatorDecision{}, dashboard.ErrNotWaiting
}

// Decide carries the decision out with the verb that makes it.
func (a *dashboardActor) Decide(ctx context.Context, decision readmodel.OperatorDecision, approve bool, reason string) (string, error) {
	reason = strings.TrimSpace(reason)
	var done string
	var err error
	if decision.Kind == readmodel.DecisionAmendment {
		done, err = a.decideAmendment(decision, approve, reason)
	} else {
		done, err = a.decideInConversation(ctx, a.configPath, decision, approve, reason, a.stderr)
	}
	if err == nil {
		kind, verb := intervention.KindDecline, "declined"
		if approve {
			kind, verb = intervention.KindApprove, "approved"
		}
		noteActThroughMachine(ctx, a.configPath, a.stderr, kind, decision.Label+" "+decision.ID, verb+" "+decision.Label+" "+decision.ID)
	}
	return done, err
}

// Answer gives a role's question the person's answer.
func (a *dashboardActor) Answer(ctx context.Context, decision readmodel.OperatorDecision, answer string) (string, error) {
	givenOn := "the dashboard"
	if acting, ok := dashboard.ActingFrom(ctx); ok {
		givenOn = acting.Via()
	}
	done, err := a.answerInConversation(ctx, a.configPath, decision, answer, givenOn, a.stderr)
	if err == nil {
		noteActThroughMachine(ctx, a.configPath, a.stderr, intervention.KindMessage, decision.Label+" "+decision.ID, "answered the "+decision.Role.Title()+"'s question "+decision.ID)
	}
	return done, err
}

// answerInConversation opens the agent's conversation and answers the question
// there, as the message "answer c5.1 <answer>" does, and starts no turn. Like a
// decision, it does not wait for a conversation taking one.
func answerInConversation(ctx context.Context, configPath string, decision readmodel.OperatorDecision, answer, givenOn string, stderr io.Writer) (string, error) {
	prepared, err := prepareChat(ctx, decision.Role, decision.Agent, configPath, stderr)
	if err != nil {
		return "", err
	}
	hold, err := prepared.store.TryClaim(prepared.identity)
	if errors.Is(err, runstate.ErrConversationHeld) {
		return "", fmt.Errorf("the %s's conversation is taking a turn right now; send it again once it has ended", decision.Role.Title())
	}
	if err != nil {
		return "", err
	}
	defer hold.Release()
	session, err := prepared.open(ctx, hold, false, true, stderr)
	if err != nil {
		return "", err
	}
	return answerInSession(session, decision, answer, givenOn)
}

// answerInSession answers the question in an open conversation, only as the
// page showed it, and says what was answered and what happens next.
func answerInSession(session *chat.Session, decision readmodel.OperatorDecision, answer, givenOn string) (string, error) {
	outcome, err := session.AnswerShownConcern(chat.ShownConcern{
		ConversationID: decision.ConversationID, ConcernID: decision.ID, Digest: decision.Digest,
	}, answer, givenOn)
	if err != nil {
		return "", err
	}
	return readmodel.AnsweredSays(decision, outcome.Answer), nil
}

// decisionMessage is the message the conversation's own verb reads for a
// decision other than a document's: "approve 3.1", or "decline 3.1" with the
// reason after it.
func decisionMessage(decision readmodel.OperatorDecision, approve bool, reason string) string {
	verb := "decline"
	if approve {
		verb = "approve"
	}
	message := verb + " " + decision.ID
	if reason = strings.TrimSpace(reason); !approve && reason != "" {
		message += " " + reason
	}
	return message
}

func (a *dashboardActor) decideAmendment(decision readmodel.OperatorDecision, approve bool, reason string) (string, error) {
	resolved, err := loadConfiguration(a.configPath)
	if err != nil {
		return "", err
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		return "", err
	}
	store, err := runstate.NewAmendmentStore(stateRoot, resolved.Config.Product.ID)
	if err != nil {
		return "", err
	}
	verdict, how := amendment.VerdictDeclined, "the dashboard's Decline"
	if approve {
		verdict, how = amendment.VerdictApproved, "the dashboard's Approve"
	}
	found, _, err := recordAmendmentDecision(store, a.configPath, decision.ID, verdict, reason, how, a.stderr)
	if err != nil {
		return "", err
	}
	if approve {
		return fmt.Sprintf("approved the proposed change %s to %s, under the %s's authority; nothing was written to %s, and the %s makes the change",
			found.ID, found.Artifact, found.Owner.Title(), found.Artifact, found.Owner.Title()), nil
	}
	return fmt.Sprintf("declined the proposed change %s to %s, under the %s's authority, because: %s", found.ID, found.Artifact, found.Owner.Title(), reason), nil
}

// decideInConversation opens the agent's conversation and carries out one
// decision message there, as `yoyo agent chat <agent> --message` does before
// it would speak to the agent. A conversation taking a turn is not waited
// for: the page is told to try again, rather than held open for minutes.
//
// An approval that hands a document to a reviewed run is followed by that
// run's publication, as the command line follows it (reportChatWriteDecisions).
// The run takes as long as its checks and review do, so it is started in the
// background under the dashboard's own lifetime, still holding the
// conversation, and the page is answered at once with what was started.
func decideInConversation(ctx, lifetime context.Context, configPath string, decision readmodel.OperatorDecision, approve bool, reason string, stderr io.Writer) (string, error) {
	prepared, err := prepareChat(ctx, decision.Role, decision.Agent, configPath, stderr)
	if err != nil {
		return "", err
	}
	hold, err := prepared.store.TryClaim(prepared.identity)
	if errors.Is(err, runstate.ErrConversationHeld) {
		return "", fmt.Errorf("the %s's conversation is taking a turn right now; decide again once it has ended", decision.Role.Title())
	}
	if err != nil {
		return "", err
	}
	held := true
	defer func() {
		if held {
			hold.Release()
		}
	}()
	session, err := prepared.open(ctx, hold, false, true, stderr)
	if err != nil {
		return "", err
	}
	said, publish, err := decideInSession(ctx, session, decision, approve, reason)
	if err != nil || !publish {
		return said, err
	}
	held = false
	go func() {
		defer hold.Release()
		publishFromDashboard(lifetime, session, decision, stderr)
	}()
	return said + " " + publishingStarted(decision), nil
}

// decideInSession carries out one decision in an open conversation, and says
// whether a document it approved waits on its reviewed run, which whoever took
// the decision starts straight after (publishFromDashboard). A document is
// decided by DecideShownWrite, against the conversation and the digest of the
// text the page showed, and refused with nothing written where either differs
// from what waits; it saves the conversation's record as it decides, so a
// declined document leaves the record and with it the attention line and the
// page.
func decideInSession(ctx context.Context, session *chat.Session, decision readmodel.OperatorDecision, approve bool, reason string) (string, bool, error) {
	if decision.Kind == readmodel.DecisionDocument {
		outcome, decided, err := session.DecideShownWrite(chat.ShownWrite{
			ConversationID: decision.ConversationID, WriteID: decision.ID, Digest: decision.Digest,
		}, approve, reason)
		if !decided {
			return "", false, dashboard.ErrNotWaiting
		}
		if errors.Is(err, chat.ErrShownWriteChanged) {
			return "", false, err
		}
		rendered := outcome.Render()
		if err != nil {
			return "", false, fmt.Errorf("%w%s", err, prefixed(rendered))
		}
		return strings.TrimSpace(rendered), outcome.Publishing != "", nil
	}
	decided, settled, err := session.Decide(ctx, decisionMessage(decision, approve, reason))
	if !settled {
		return "", false, dashboard.ErrNotWaiting
	}
	if err != nil {
		return "", false, fmt.Errorf("%w%s", err, prefixed(renderDecisions(decided)))
	}
	return strings.TrimSpace(renderDecisions(decided)), false, nil
}

// publishFromDashboard publishes the conversation's approved documents, as
// the command line does after an approval, and says where what came of it is
// recorded when it could not finish: the owning role is told in its
// conversation either way.
func publishFromDashboard(lifetime context.Context, session *chat.Session, decision readmodel.OperatorDecision, stderr io.Writer) {
	if _, err := session.PublishApproved(lifetime); err != nil {
		fmt.Fprintf(stderr, "the reviewed run for document %s, approved from the dashboard, could not start or finish: %v; it is kept and tried again at the next message to the %s\n",
			decision.ID, err, decision.Role.Title())
	}
}

// publishingStarted is what the page is told once the reviewed run is asked
// for.
func publishingStarted(decision readmodel.OperatorDecision) string {
	return fmt.Sprintf("Its reviewed run has been started; `yoyo status` shows it until it merges, and the %s's conversation says how it went.", decision.Role.Title())
}

func prefixed(rendered string) string {
	if strings.TrimSpace(rendered) == "" {
		return ""
	}
	return "; " + strings.TrimSpace(rendered)
}

// Ask sends the person's question to the role that raised the decision.
func (a *dashboardActor) Ask(ctx context.Context, decision readmodel.OperatorDecision, question string) (string, error) {
	question = strings.TrimSpace(question)
	asker, from := "the operator", "the dashboard"
	if acting, ok := dashboard.ActingFrom(ctx); ok && acting.ThroughMachine {
		asker, from = acting.Person, dashboard.ThroughMachine
	}
	message := readmodel.DecisionQuestion(decision, asker, from, question)
	if len(message) > chat.MaxOperatorMessageBytes {
		return "", fmt.Errorf("the question is %d bytes with what it is about, and a message is at most %d", len(message), chat.MaxOperatorMessageBytes)
	}
	role, agent, fallback := a.askWhom(decision.AskRole, decision.AskAgent, "that raised it")
	records, err := a.records()
	if err != nil {
		return "", err
	}
	key, err := a.beginAsk(records, role, agent, "ask again")
	if err != nil {
		return "", err
	}
	go func() {
		defer a.ended(key)
		code := a.converse(a.lifetime, role, conversationRequest{agentName: agent, configPath: a.configPath, message: message, jsonOutput: true}, strings.NewReader(""), io.Discard, a.stderr)
		if code != 0 {
			fmt.Fprintf(a.stderr, "the question from the dashboard about %s %s was not answered by the %s; its conversation says why\n", decision.Label, decision.ID, role.Title())
		}
	}()
	reads := "yoyo chat"
	if role != domain.RoleProductManager {
		reads = "yoyo agent chat " + agent
	}
	said := fmt.Sprintf("asked the %s about %s %s in its conversation; its answer is recorded there and read with `%s`, and nothing was decided", role.Title(), decision.Label, decision.ID, reads)
	noteActThroughMachine(ctx, a.configPath, a.stderr, intervention.KindMessage, decision.Label+" "+decision.ID, "asked the "+role.Title()+" about "+decision.Label+" "+decision.ID)
	if fallback != "" {
		said += "; " + fallback
	}
	return said, nil
}

// AskAboutPassage sends a question about one passage of a document, or an
// edit to it, to the Lead Product Manager's main conversation as the person's
// own message, as `yoyo chat --message` sends it, in the background as Ask
// does. It is on disk before this returns, and an error is that nothing was
// kept and nothing will be sent. The message is written by readmodel.PassageMessage, whose shape the
// thread beside the passage is read back by, and it never goes to a side
// thread, which that reading does not look in. An ask for news of an open edit
// goes to the role it names instead, whose conversation holds the answer.
func (a *dashboardActor) AskAboutPassage(ctx context.Context, ask readmodel.PassageAsk) (string, error) {
	ask.Asker = "The operator"
	if acting, ok := dashboard.ActingFrom(ctx); ok && acting.ThroughMachine {
		ask.Asker = acting.Person + ", through " + dashboard.ThroughMachine + ","
	}
	records, err := a.records()
	if err != nil {
		return "", err
	}
	message := records.redactor.Redact(readmodel.PassageMessage(ask))
	if len(message) > chat.MaxOperatorMessageBytes {
		return "", fmt.Errorf("the message is %d bytes with the passage it is about, and a message is at most %d", len(message), chat.MaxOperatorMessageBytes)
	}
	role, agent, fallback := domain.RoleProductManager, "", ""
	if ask.To != "" && ask.To != domain.RoleProductManager {
		role, agent, fallback = a.askWhom(ask.To, string(ask.To), "that moves the edit next")
	}
	key, err := a.beginAsk(records, role, agent, "send this")
	if err != nil {
		return "", err
	}
	acting, _ := dashboard.ActingFrom(ctx)
	held, err := records.messages.Accept(runstate.PageMessage{
		AcceptedAt: time.Now(), By: acting.Person, Document: ask.Document, Passage: ask.Address, Identity: ask.Identity,
		Role: role, Agent: agent, Message: message, Replaces: ask.Replaces,
	})
	if err != nil {
		a.ended(key)
		return "", fmt.Errorf("the message could not be kept on this machine, so it was not accepted: %w", err)
	}
	if ask.Replaces != "" {
		if err := removeReplaced(records.messages, ask); err != nil {
			fmt.Fprintf(a.stderr, "the failed message a new one from a document's page replaces could not be removed, so its thread still shows it: %v\n", err)
		}
	}
	what := "a question about"
	if ask.IsEdit() {
		what = "an edit to"
	}
	go a.sendKept(records, held, key)
	subject := what + " passage " + ask.Address + " of " + ask.Document
	noteActThroughMachine(ctx, a.configPath, a.stderr, intervention.KindMessage, ask.Document, "sent the "+role.Title()+" "+subject)
	if role != domain.RoleProductManager {
		return fmt.Sprintf("asked the %s for news in its conversation; its answer is recorded there and read with `yoyo agent chat %s`, and nothing was decided", role.Title(), agent), nil
	}
	if ask.IsEdit() {
		return "sent your edit to the Lead Product Manager's conversation as your own message; she writes the revision where the document is hers, or proposes it to its owner, so the usual approval decides it, and nothing was written to the document. Her answer appears in this thread, and `yoyo chat` reads it there too", nil
	}
	// News of an open edit is asked for beside the edit, where no thread is
	// shown, so the answer says where the thread is.
	thread := "this thread"
	if ask.To != "" {
		thread = "this passage's thread, which Ask about this opens"
	}
	said := "sent your question to the Lead Product Manager's conversation; it decides nothing. Her answer appears in " + thread + ", and `yoyo chat` reads it there too"
	if fallback != "" {
		said += "; " + fallback
	}
	return said, nil
}

// dashboardThreads reads the thread beside a passage, and which passages of a
// document have one, out of this product's
// conversations on each request, so a reply that landed since is in it. Each
// log is read through the saved reading the conversation store keeps of it, so
// a request reads only what was added since (readmodel.ReadPassageThread).
type dashboardThreads struct{ configPath string }

var _ dashboard.Threads = dashboardThreads{}

func (d dashboardThreads) PassageThread(_ context.Context, document, passage, identity string) (readmodel.PassageThread, error) {
	store, err := d.conversations()
	if err != nil {
		return readmodel.PassageThread{}, err
	}
	return readmodel.ReadPassageThread(store, document, passage, identity)
}

func (d dashboardThreads) PassagesWithThreads(_ context.Context, document string, passages []artifact.Passage) ([]readmodel.PassageWithThread, []string, error) {
	store, err := d.conversations()
	if err != nil {
		return nil, nil, err
	}
	return readmodel.ReadPassagesWithThreads(store, document, passages)
}

func (d dashboardThreads) conversations() (*runstate.ConversationStore, error) {
	resolved, err := loadConfiguration(d.configPath)
	if err != nil {
		return nil, err
	}
	stateRoot, err := productStateRoot(resolved)
	if err != nil {
		return nil, err
	}
	return runstate.NewConversationStore(stateRoot, resolved.Config.Product.ID)
}

// askWhom is whose conversation a question goes to: the agent named, by its
// name or its role's, where the configuration has it and the harness holds a
// conversation contract for its role, and the Lead Product Manager otherwise,
// with the reason, which says what the role asked for does with what the
// question is about.
func (a *dashboardActor) askWhom(asked domain.AgentRole, agent, does string) (domain.AgentRole, string, string) {
	resolved, err := loadConfiguration(a.configPath)
	if err == nil && agent != "" {
		if name, role, err := resolveAgent(resolved.Config, agent); err == nil {
			if _, known := chat.AuthorityFor(role); known {
				return role, name, ""
			}
		}
	}
	if asked == domain.RoleProductManager {
		return domain.RoleProductManager, "", ""
	}
	return domain.RoleProductManager, "", fmt.Sprintf("the %s %s cannot be reached in a conversation here, so the Lead Product Manager was asked instead", asked.Title(), does)
}
