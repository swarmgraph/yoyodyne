package dashboard

// The operator's own decisions, taken from the page.
//
// The dashboard reads, and it takes exactly five acts besides: approve and
// decline one thing waiting on the operator's decision, answer a question a
// role put to the operator, ask about one of them before deciding it, and judge whether an agreed passage of a document holds, where
// its evidence is a judgment. What waits is the read model's list
// (readmodel.ReadOperatorDecisions), which is what the attention line names as
// the operator's and a verb decides — never an owner the page works out for
// itself — and each act is carried out by the Actor the process is handed, which does
// what the command-line verb for the same decision does and records it the
// same way. Nothing here records anything itself, and nothing here can do
// what the command line cannot.
//
// Who acts is a person, never a token. The shared token the dashboard serves
// under reads everything and resolves to nobody, so a session holding it is
// refused every act with the reason. A person who binds a token of their own
// under operators.<name>.dashboard_token is that person while the tab holds
// it, and an act is then allowed only where that person holds the grant the
// decision needs: own-intent for a document, proposed work or a question, and
// decide-amendments for a proposed change, with own-intent beside it where the
// change is to a document the Lead Product Manager owns.
//
// Every rule the reads hold, the acts hold too: the Host and Origin checks, the
// content security policy, the token only in the Authorization header, every
// value written by the page as text, and every refusal carrying its reason and
// nothing of the request. An act must also arrive as JSON, which a page on
// another origin cannot send here without the Origin this server refuses.

import (
	"cmp"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The paths the acts are taken at. Nothing else is taken at all.
const (
	decidePath  = "/api/acts/decide"
	askPath     = "/api/acts/ask"
	sessionPath = "/api/session"
)

// maxActBytes bounds one act's body. A reason or a question is a paragraph,
// and the verbs carrying them out hold them to their own, smaller, bounds.
const maxActBytes = 16 << 10

// minPersonTokenBytes is the shortest token a person may bind. A person's token
// authorizes acts, so it is held to the entropy the generated shared token
// has: thirty-two random bytes written as hex.
const minPersonTokenBytes = 2 * tokenBytes

// ErrNotWaiting is a decision the records no longer hold as waiting: decided
// since the page last read, or never raised.
var ErrNotWaiting = errors.New("nothing is waiting on a decision under that id")

// Person is a human a session's own token resolves to: their name in the
// operators mapping and what they were granted there.
type Person struct {
	Name   string         `json:"name"`
	Grants []config.Grant `json:"grants"`
}

// Holds reports whether the person was granted an authority.
func (p Person) Holds(grant config.Grant) bool {
	return slices.Contains(p.Grants, grant)
}

// Actor carries out the operator's decisions as the command-line verbs do.
type Actor interface {
	// Find reads one waiting decision fresh from the durable records, by its
	// kind, the agent whose conversation holds it (empty for a proposed change),
	// the conversation the page showed it from (empty where the page named
	// none), and its id. One no longer waiting there is ErrNotWaiting.
	Find(ctx context.Context, kind readmodel.DecisionKind, agent, conversation, id string) (readmodel.OperatorDecision, error)
	// Decide approves or declines it, recording the decision exactly as the
	// verb a person types does, and says what came of it. A document is
	// decided only where its conversation and the digest of its text, as the
	// decision passed names them, still match what waits; it is refused
	// otherwise, with nothing written.
	Decide(ctx context.Context, decision readmodel.OperatorDecision, approve bool, reason string) (string, error)
	// Answer gives a role's question the person's answer, exactly as the
	// conversation's own command does, and says what was answered and what
	// happens next. It starts no turn. It is refused, with nothing recorded,
	// where the conversation and digest the decision passed names no longer
	// match a question that waits.
	Answer(ctx context.Context, decision readmodel.OperatorDecision, answer string) (string, error)
	// Ask puts the person's question about it to the conversation of the role
	// that raised it, or the Lead Product Manager's where that role cannot be
	// reached in one, and decides nothing. It says where the question went.
	Ask(ctx context.Context, decision readmodel.OperatorDecision, question string) (string, error)
	// AskAboutPassage sends a question about one passage of a document, or an
	// edit to it, to the Lead Product Manager's conversation as the person's
	// own message, as `yoyo chat --message` sends one, and decides nothing. An
	// ask that names the role it is To, which is an ask for news of an open
	// edit, goes to that role's conversation, or to hers where that role
	// cannot be reached in one.
	// Nothing writes the document: she writes the revision where it is hers,
	// or proposes it to its owner. It says where the message went.
	AskAboutPassage(ctx context.Context, ask readmodel.PassageAsk) (string, error)
	// JudgePassage records the person's judgment of what one judgment entry of
	// a document's evidence names, as `yoyo document judge` does, and says what
	// it recorded. It is refused where the passage's words have changed since
	// the page showed them.
	JudgePassage(ctx context.Context, judgment readmodel.PassageJudgment) (string, error)
}

type personToken struct {
	token  string
	person Person
}

// SetActor is what carries out the acts. A server with none refuses every act
// with the reason.
func (s *Server) SetActor(actor Actor) { s.actor = actor }

// MovingReading says whether the state is being moved to the new home, and, as
// one sentence that opens by saying so, who began the move and when. It is the
// harness's record of the move (runstate.MovingStore), read and never written
// here.
type MovingReading func() (said string, underway bool, err error)

// SetMoving is how the server reads whether the state is being moved to the
// new home. While it is, every act is refused with a message saying so and to
// try again after the move, because an act writes state the move is about to
// carry; the pages go on reading what the state holds, and the standing's
// banner says the move is under way. A server given none takes acts as
// before.
func (s *Server) SetMoving(moving MovingReading) { s.moving = moving }

// movingRefusal is the refusal of an act while the state is being moved, and
// empty when it is not. A record that cannot be read refuses the act too,
// saying why, because an act written into a move nobody can read is what the
// record exists to stop.
func (s *Server) movingRefusal() string {
	if s.moving == nil {
		return ""
	}
	said, underway, err := s.moving()
	switch {
	case err != nil:
		return fmt.Sprintf("whether the harness's state is being moved to the new home could not be read, so nothing was done; try again in a few minutes: %v", err)
	case underway:
		return said + "; nothing was done, so try again after the move"
	}
	return ""
}

// PersonBinding is one person's own token, as read from the store their entry
// in the operators mapping names, and who it resolves to.
type PersonBinding struct {
	Token  string
	Person Person
}

// BindPerson accepts one person's own token beside those already bound. A
// token too short to authorize anything, the shared token itself, and a token
// another person already bound are refused, and the refused person is left
// unbound: a token two people hold resolves to neither, and the shared token
// resolving to somebody would make every reader of the page that person.
func (s *Server) BindPerson(token string, person Person) error {
	s.access.Lock()
	defer s.access.Unlock()
	token = strings.TrimSpace(token)
	if err := s.bindable(token, person); err != nil {
		return err
	}
	for index, bound := range s.people {
		if subtle.ConstantTimeCompare([]byte(token), []byte(bound.token)) == 1 {
			s.people = slices.Delete(s.people, index, index+1)
			return sameToken(bound.person, person)
		}
	}
	s.people = append(s.people, personToken{token: token, person: person})
	return nil
}

// BindPeople replaces every person's binding at once with the ones given, by
// the rules BindPerson holds each to, and returns why each person it left
// unbound was refused, by name. It is how the people the configuration binds
// now are applied to a dashboard already serving: a person newly bound is
// accepted from the next request on, and a token that changed, or a person no
// longer bound, is refused from the next request on. The shared token is
// compared as it stands, so set it first where it changed too.
func (s *Server) BindPeople(bindings []PersonBinding) map[string]error {
	s.access.Lock()
	defer s.access.Unlock()
	refused := map[string]error{}
	var people []personToken
	for _, binding := range bindings {
		token := strings.TrimSpace(binding.Token)
		if err := s.bindable(token, binding.Person); err != nil {
			refused[binding.Person.Name] = err
			continue
		}
		people = append(people, personToken{token: token, person: binding.Person})
	}
	// A token two people bound resolves to neither of them, however many hold it.
	kept := make([]personToken, 0, len(people))
	for index, candidate := range people {
		shared := false
		for other, bound := range people {
			if other != index && subtle.ConstantTimeCompare([]byte(candidate.token), []byte(bound.token)) == 1 {
				refused[candidate.person.Name] = sameToken(bound.person, candidate.person)
				shared = true
				break
			}
		}
		if !shared {
			kept = append(kept, candidate)
		}
	}
	s.people = kept
	return refused
}

// bindable is why a token cannot be bound to a person on its own terms, or nil.
// It is called with access held.
func (s *Server) bindable(token string, person Person) error {
	switch {
	case len(token) < minPersonTokenBytes:
		return fmt.Errorf("the dashboard token bound for %s is %d characters, and a token that authorizes acts is at least %d, as `openssl rand -hex 32` makes", person.Name, len(token), minPersonTokenBytes)
	case s.token != "" && subtle.ConstantTimeCompare([]byte(token), []byte(s.token)) == 1:
		return fmt.Errorf("the dashboard token bound for %s is the shared token the dashboard serves under, which reads only; bind a token of the person's own", person.Name)
	}
	return nil
}

func sameToken(first, second Person) error {
	return fmt.Errorf("the dashboard tokens bound for %s and %s are the same token, which resolves to neither of them; each person binds a token of their own", first.Name, second.Name)
}

// presenter is who presented the request's token: whether it was one this
// server accepts at all, and the person it resolves to where it is a person's.
// The shared token is accepted and resolves to nobody.
func (s *Server) presenter(request *http.Request) (*Person, bool) {
	candidate, found := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
	if !found {
		return nil, false
	}
	candidate = strings.TrimSpace(candidate)
	s.access.RLock()
	defer s.access.RUnlock()
	var resolved *Person
	for _, bound := range s.people {
		if subtle.ConstantTimeCompare([]byte(candidate), []byte(bound.token)) == 1 {
			person := bound.person
			resolved = &person
		}
	}
	if resolved != nil {
		return resolved, true
	}
	return nil, sharedToken(candidate, s.token)
}

// actRequest is one act as the page sends it.
type actRequest struct {
	Kind  readmodel.DecisionKind `json:"kind"`
	Agent string                 `json:"agent"`
	ID    string                 `json:"id"`
	// Digest is the digest of what the page showed, which every decision and
	// answer has to carry. Conversation is the conversation the page showed it
	// from, needed beside it for a document and a question: their ids are
	// counted per conversation, so the id alone can name one the person never
	// saw.
	Conversation string `json:"conversation_id,omitempty"`
	Digest       string `json:"digest,omitempty"`
	Verdict      string `json:"verdict,omitempty"`
	Reason       string `json:"reason,omitempty"`
	Question     string `json:"question,omitempty"`
	// Answer is the person's answer to a role's question: the number of an
	// answer offered, or their own words.
	Answer string `json:"answer,omitempty"`
	// Passage is the passage of a document an ask is about, from the page for
	// one document, in place of a decision: such an ask names no kind, agent
	// or id. It carries a question, or an edit, never both.
	Passage *passageAct `json:"passage,omitempty"`
	// Judgment is the person's judgment of one evidence entry, in place of a
	// decision on something waiting: such an act names nothing else.
	Judgment *judgmentAct `json:"judgment,omitempty"`
}

// judgmentAct is one judgment as the page sends it. Changed is the revision
// whose wording of the passage the page showed.
type judgmentAct struct {
	Document string `json:"document"`
	Entry    string `json:"entry"`
	Changed  *int   `json:"changed"`
	Holds    *bool  `json:"holds"`
	Words    string `json:"words"`
}

// passageAct is the passage an ask is about, as the page read it, and the
// edit where the ask submits one.
type passageAct struct {
	Document string `json:"document"`
	Title    string `json:"title"`
	Revision string `json:"revision"`
	Address  string `json:"address"`
	// Identity is the passage's identity where the header records one.
	Identity string `json:"identity,omitempty"`
	Heading  string `json:"heading"`
	Text     string `json:"text"`
	// Draft is an edit not yet submitted, sent beside a question.
	Draft string `json:"draft,omitempty"`
	// Highlight is the words highlighted on the page that a question is
	// about, exactly as the browser gave them; the passage is the one the
	// highlight starts in.
	Highlight string `json:"highlight,omitempty"`
	// Edit is the passage as the person would have it, Change the change in
	// words, and Meaning what they mean by it.
	Edit    string `json:"edit,omitempty"`
	Change  string `json:"change,omitempty"`
	Meaning string `json:"meaning,omitempty"`
	// NewsOf is the revision whose open edit to this passage the ask wants
	// news of. The question and the role it goes to are then the server's,
	// from the document's own record of the edit.
	NewsOf *int `json:"news_of,omitempty"`
	// Replaces is the identity of the failed message this one is sent in place
	// of, as the passage's thread gave it.
	Replaces string `json:"replaces,omitempty"`
}

// actAnswer is what an act that was carried out returns.
type actAnswer struct {
	Done     string `json:"done"`
	Decided  bool   `json:"decided"`
	Person   string `json:"person"`
	Decision string `json:"decision"`
}

// sessionAnswer is who the session is, for the page to say before anybody
// presses anything.
type sessionAnswer struct {
	Person *Person `json:"person,omitempty"`
	Says   string  `json:"says"`
	Acts   bool    `json:"acts"`
}

// unboundReason is what a session bound to nobody is told it cannot do: the act
// named, or everyAct before one was tried. It is read by the person at the page,
// so it says what to do there — the page offers a way to use a different token
// beside it — and names no configuration key: the operations guide is where
// setting a token up is described, and the reason points there by name.
func unboundReason(act string) string {
	return "This page is using the dashboard's shared token, which can read everything but cannot " + act + ". That needs your own dashboard token: choose Use a different token and paste yours. If you have no token of your own yet, the section on deciding from the page in the operations guide says how to set one up."
}

// everyAct is every kind of act, for a session told what it cannot do before
// it tries anything.
const everyAct = "approve, decline, answer, ask, or record a judgment"

// triedAct names the act a request asks for, for its refusal to say. It is one
// of the names here and never words of the request's own, and a request that
// does not read is refused by a name for any act at its address.
func triedAct(writer http.ResponseWriter, request *http.Request) string {
	unread := "approve, decline, answer, or record a judgment"
	if request.URL.Path == askPath {
		unread = "ask a question"
	}
	var act actRequest
	if err := json.NewDecoder(http.MaxBytesReader(writer, request.Body, maxActBytes)).Decode(&act); err != nil {
		return unread
	}
	switch {
	case act.Judgment != nil:
		return "record a judgment"
	case act.Passage != nil && act.Passage.NewsOf != nil:
		return "ask what became of an edit"
	case act.Passage != nil && (act.Passage.Edit != "" || act.Passage.Change != ""):
		return "suggest an edit to a passage"
	case act.Passage != nil:
		return "ask about a passage"
	case request.URL.Path == askPath:
		return "ask a question"
	case act.Kind == readmodel.DecisionConcern:
		return "answer a question"
	case act.Verdict == "approve":
		return "approve"
	case act.Verdict == "decline":
		return "decline"
	}
	return unread
}

// serveSession says who the session is.
func (s *Server) serveSession(writer http.ResponseWriter, request *http.Request, person *Person, unbound func(act string) string) {
	answer := sessionAnswer{}
	switch {
	case person == nil:
		answer.Says = unbound(everyAct)
	case s.actor == nil:
		answer.Person = person
		answer.Says = "this session is " + person.Name + ", and this dashboard was started with nothing to carry out an act, so it reads only"
	default:
		answer.Person = person
		answer.Acts = true
		answer.Says = "this session is " + person.Name + ", and an approve, decline, answer, or ask from here is recorded as theirs"
	}
	writeJSON(writer, request, http.StatusOK, answer)
}

// serveAct takes one act. The order is the reads' order carried on: the
// request is checked before anything is read, the person before the decision,
// and the decision before anything is done.
func (s *Server) serveAct(writer http.ResponseWriter, request *http.Request, person *Person, unbound func(act string) string) {
	if person == nil {
		refuse(writer, request, http.StatusForbidden, unbound(triedAct(writer, request)))
		return
	}
	if refusal := s.movingRefusal(); refusal != "" {
		refuse(writer, request, http.StatusServiceUnavailable, refusal)
		return
	}
	if mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type")); err != nil || mediaType != "application/json" {
		refuse(writer, request, http.StatusUnsupportedMediaType, "an act is sent as application/json")
		return
	}
	if s.actor == nil {
		refuse(writer, request, http.StatusServiceUnavailable, "this dashboard was started with nothing to carry out an act, so it reads only")
		return
	}
	var act actRequest
	decoder := json.NewDecoder(io.LimitReader(request.Body, maxActBytes+1))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&act); err != nil {
		refuse(writer, request, http.StatusBadRequest, "the act could not be read: it is one JSON object naming kind, agent, id, and verdict and reason, or answer, or question")
		return
	}
	if act.Judgment != nil {
		s.serveJudgment(writer, request, *person, act)
		return
	}
	if act.Passage != nil {
		s.servePassageAsk(writer, request, *person, act)
		return
	}
	if problem := act.problem(request.URL.Path); problem != "" {
		refuse(writer, request, http.StatusBadRequest, problem)
		return
	}
	decision, err := s.actor.Find(request.Context(), act.Kind, act.Agent, act.Conversation, act.ID)
	if errors.Is(err, ErrNotWaiting) && act.Conversation != "" {
		refuse(writer, request, http.StatusConflict, "that is no longer waiting in the conversation this page showed it from: it was decided since, or a later revision took its place. Nothing was done; look at what is waiting again")
		return
	}
	if errors.Is(err, ErrNotWaiting) {
		refuse(writer, request, http.StatusConflict, "that is no longer waiting on a decision: it was decided since this page last read, or it was never raised. Nothing was done")
		return
	}
	if err != nil {
		refuse(writer, request, http.StatusServiceUnavailable, err.Error())
		return
	}
	if missing := missingGrant(*person, decision); missing != "" {
		refuse(writer, request, http.StatusForbidden, missing)
		return
	}
	if request.URL.Path == askPath {
		done, err := s.actor.Ask(request.Context(), decision, act.Question)
		if err != nil {
			refuse(writer, request, http.StatusConflict, "the question was not asked: "+err.Error())
			return
		}
		writeJSON(writer, request, http.StatusOK, actAnswer{Done: done, Person: person.Name, Decision: decision.Key()})
		return
	}
	// Checked here so a stale page is answered at once; for a document and a
	// question the conversation checks it again while it holds the record, which
	// is the check that decides (chat.Session.DecideShownWrite and
	// AnswerShownConcern).
	if decision.Digest != act.Digest {
		refuse(writer, request, http.StatusConflict, "the "+decision.Label+" waiting under that id now reads differently from the text this page showed. Nothing was done; look at it again before deciding")
		return
	}
	if decision.Kind != readmodel.DecisionAmendment {
		decision.ConversationID = act.Conversation
	}
	if decision.Kind.Answered() {
		done, err := s.actor.Answer(request.Context(), decision, act.Answer)
		if err != nil {
			refuse(writer, request, http.StatusConflict, "your answer was not sent: "+err.Error())
			return
		}
		writeJSON(writer, request, http.StatusOK, actAnswer{Done: done, Decided: true, Person: person.Name, Decision: decision.Key()})
		return
	}
	done, err := s.actor.Decide(request.Context(), decision, act.Verdict == "approve", act.Reason)
	if err != nil {
		refuse(writer, request, http.StatusConflict, "nothing was decided: "+err.Error())
		return
	}
	writeJSON(writer, request, http.StatusOK, actAnswer{Done: done, Decided: true, Person: person.Name, Decision: decision.Key()})
}

// serveJudgment records the person's judgment of what one evidence entry of a
// document names. It is held to the grant to own intent, because the passage
// judged is agreed intent and the judgment says whether the product keeps it.
func (s *Server) serveJudgment(writer http.ResponseWriter, request *http.Request, person Person, act actRequest) {
	if problem := act.judgmentProblem(request.URL.Path); problem != "" {
		refuse(writer, request, http.StatusBadRequest, problem)
		return
	}
	if !person.Holds(config.GrantOwnIntent) {
		refuse(writer, request, http.StatusForbidden, noPermission(person, config.GrantOwnIntent, "recording whether a passage holds", "recorded"))
		return
	}
	judgment := act.Judgment
	done, err := s.actor.JudgePassage(request.Context(), readmodel.PassageJudgment{
		Document: judgment.Document, Entry: judgment.Entry, Changed: judgment.Changed, Holds: *judgment.Holds, Words: judgment.Words, Person: person.Name,
	})
	if err != nil {
		refuse(writer, request, http.StatusConflict, "your judgment was not recorded: "+err.Error())
		return
	}
	writeJSON(writer, request, http.StatusOK, actAnswer{Done: done, Decided: true, Person: person.Name, Decision: judgment.Document})
}

// judgmentProblem says what makes a judgment unusable before anything is
// looked up.
func (a actRequest) judgmentProblem(path string) string {
	judgment := a.Judgment
	switch {
	case path != decidePath:
		return "a passage is judged at " + decidePath
	case a.Passage != nil || a.Kind != "" || a.Agent != "" || a.ID != "" || a.Conversation != "" || a.Digest != "" || a.Verdict != "" || a.Reason != "" || a.Question != "" || a.Answer != "":
		return "a judgment names the document's evidence and nothing else"
	case !readmodel.ValidDocumentID(judgment.Document):
		return "a judgment names the document by its id"
	case strings.TrimSpace(judgment.Entry) == "":
		return "a judgment names the evidence entry it is of"
	case judgment.Changed == nil:
		return "a judgment names the revision whose wording it is of"
	case judgment.Holds == nil:
		return "a judgment says whether the passage holds or does not"
	case strings.TrimSpace(judgment.Words) == "":
		return "a judgment says in your own words what you found"
	}
	return ""
}

// servePassageAsk sends a question about one passage, or an edit to it, to
// the Lead Product Manager, and an ask for news of an open edit to the role
// the document names as moving it next. It is held to the grant to own intent, as asking
// about a document waiting on the person is, because what the owner asks or
// edits on a document's page is the first half of changing what it says.
func (s *Server) servePassageAsk(writer http.ResponseWriter, request *http.Request, person Person, act actRequest) {
	if problem := act.passageProblem(request.URL.Path); problem != "" {
		refuse(writer, request, http.StatusBadRequest, problem)
		return
	}
	if !person.Holds(config.GrantOwnIntent) {
		refuse(writer, request, http.StatusForbidden, noPermission(person, config.GrantOwnIntent, "asking about a passage or suggesting an edit to it", "sent"))
		return
	}
	passage := *act.Passage
	ask := readmodel.PassageAsk{
		Document: passage.Document, Title: passage.Title, Revision: passage.Revision,
		Address: passage.Address, Identity: passage.Identity, Heading: passage.Heading, Text: passage.Text,
		Question: act.Question, Draft: passage.Draft, Highlight: passage.Highlight,
		Edit: passage.Edit, Change: passage.Change, Meaning: passage.Meaning, Replaces: passage.Replaces,
	}
	if passage.NewsOf != nil {
		latest, err := s.documents.latest(request.Context())
		if err != nil {
			refuseReading(writer, request, err)
			return
		}
		reading, _ := latest.(readmodel.DesignDocuments)
		edit, open := reading.OpenEditOf(passage.Document, passage.Identity, *passage.NewsOf)
		if !open {
			refuse(writer, request, http.StatusConflict, "nothing was sent: the document as last read records no open edit to that passage in that revision, so it has an outcome now; look at it again")
			return
		}
		ask.Question, ask.To = readmodel.NewsQuestion(edit), edit.Next
	}
	if ask.IsEdit() {
		ask.Waiting = s.waitingTo(request.Context(), passage.Document, passage.Address, passage.Identity)
	}
	done, err := s.actor.AskAboutPassage(request.Context(), ask)
	if err != nil {
		refuse(writer, request, http.StatusConflict, "nothing was sent: "+err.Error())
		return
	}
	writeJSON(writer, request, http.StatusOK, actAnswer{Done: done, Person: person.Name, Decision: passage.Document + "#" + passage.Address})
}

// waitingTo is the changes already waiting to a passage an edit is being sent
// to, by its identity where it has one, since the document may have moved since
// the page was read. Nothing here refuses the edit: what could not be read is
// said in the message it is sent as.
func (s *Server) waitingTo(ctx context.Context, document, address, identity string) readmodel.PassageWaiting {
	latest, err := s.documents.latest(ctx)
	if err != nil {
		return readmodel.PassageWaiting{Unread: err.Error()}
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	return readmodel.ReadPassageWaiting(ctx, reading, document, cmp.Or(identity, address), s.reader.DocumentText, s.reader.WaitingChanges)
}

// maxHighlight is the most highlighted text an ask carries, leaving room in
// the act's 16 KiB for the passage and the question beside it.
const maxHighlight = 8 << 10

// passageProblem says what makes an ask about a passage unusable before
// anything is sent.
func (a actRequest) passageProblem(path string) string {
	passage := a.Passage
	switch {
	case path != askPath:
		return "a passage is asked about at " + askPath + ", and nothing about it is decided"
	case a.Kind != "" || a.Agent != "" || a.ID != "" || a.Conversation != "" || a.Digest != "" || a.Verdict != "" || a.Reason != "" || a.Answer != "":
		return "an ask about a passage names the passage and nothing waiting on a decision"
	case !readmodel.ValidDocumentID(passage.Document):
		return "an ask about a passage names the document it is in by its id"
	case !readmodel.ValidPassageAddress(passage.Address):
		return "an ask about a passage names it by its address: the heading above it and its place under that heading"
	case passage.Identity != "" && !readmodel.ValidPassageIdentity(passage.Identity):
		return "a passage's identity reads like p12.3"
	case passage.Replaces != "" && !runstate.ValidPageMessageID(passage.Replaces):
		return "the message an ask replaces is named by the identity the thread gives it"
	case len(passage.Revision) > 32:
		return "a revision is a number"
	case passage.NewsOf != nil && (passage.Identity == "" || strings.TrimSpace(a.Question+passage.Edit+passage.Draft+passage.Highlight+passage.Change+passage.Meaning) != ""):
		return "an ask for news of an open edit names the passage by its identity and the edit by its revision, and carries nothing else to say"
	case passage.NewsOf != nil:
		return ""
	case strings.TrimSpace(passage.Edit) != "" && strings.TrimSpace(a.Question) != "":
		return "an ask about a passage carries a question or an edit, not both"
	case strings.TrimSpace(passage.Edit) == "" && strings.TrimSpace(a.Question) == "":
		return "an ask about a passage carries the question, or the edit"
	case strings.TrimSpace(passage.Edit) != "" && strings.TrimSpace(passage.Draft) != "":
		return "a submitted edit is the edit itself, so it carries no draft beside it"
	case strings.TrimSpace(passage.Edit) != "" && strings.TrimSpace(passage.Highlight) != "":
		return "highlighted words are sent with a question, not with a submitted edit"
	case len(passage.Highlight) > maxHighlight:
		return fmt.Sprintf("the highlighted words are %d bytes, more than the %d an ask carries; highlight fewer words", len(passage.Highlight), maxHighlight)
	}
	return ""
}

// problem says what makes an act unusable before anything is looked up.
func (a actRequest) problem(path string) string {
	if !a.Kind.Valid() {
		return fmt.Sprintf("kind %q is not something the dashboard decides; it decides %s", a.Kind, describeKinds())
	}
	if strings.TrimSpace(a.ID) == "" || len(a.ID) > 128 {
		return "an act names the id of what it decides"
	}
	if a.Kind == readmodel.DecisionAmendment {
		if a.Agent != "" {
			return "a proposed change is decided in no conversation, so an act on one names no agent"
		}
	} else if err := domain.ValidateIdentifier("agent", a.Agent); err != nil {
		return "an act on a document, proposed work, or a concern names the agent whose conversation holds it"
	}
	if path == askPath {
		if strings.TrimSpace(a.Question) == "" {
			return "an ask carries the question"
		}
		if a.Verdict != "" || a.Reason != "" || a.Answer != "" {
			return "an ask decides nothing, so it carries no verdict, no reason and no answer"
		}
		return ""
	}
	if strings.TrimSpace(a.Digest) == "" || a.Kind != readmodel.DecisionAmendment && strings.TrimSpace(a.Conversation) == "" {
		return "a decision names the digest of the text shown, and the conversation it was shown from where it is held in one, so only what you were shown is decided; reload the page and decide again"
	}
	if a.Kind.Answered() {
		switch {
		case a.Verdict != "" || a.Reason != "" || a.Question != "":
			return "a " + a.Kind.Label() + " is answered, not approved or declined, so an act on one carries the answer alone"
		case strings.TrimSpace(a.Answer) == "":
			return "an answer is needed: an empty one leaves the question open"
		}
		return ""
	}
	if a.Answer != "" {
		return "a " + a.Kind.Label() + " is approved or declined, not answered"
	}
	if a.Verdict != "approve" && a.Verdict != "decline" {
		return fmt.Sprintf("verdict %q is not one the dashboard takes; it takes \"approve\" and \"decline\"", a.Verdict)
	}
	if a.Question != "" {
		return "a decision carries a reason rather than a question"
	}
	return ""
}

// missingGrant is the refusal for a person who may not decide this, or empty
// where they may. Asking about a decision is held to the same grant as making
// it, because the ask is the first half of making it.
func missingGrant(person Person, decision readmodel.OperatorDecision) string {
	act := "approving, declining, or asking about this"
	if decision.Kind.Answered() {
		act = "answering this question, or asking about it,"
	}
	for _, grant := range decision.NeededGrants() {
		if !person.Holds(grant) {
			return noPermission(person, grant, act, "done")
		}
	}
	return ""
}

// noPermission is the refusal for a person without the grant an act needs. It
// is read by the person at the page, so it says the permission in ordinary
// words rather than as the configuration writes it, and what they can do.
// undone is what did not happen: "done", "recorded" or "sent".
func noPermission(person Person, grant config.Grant, act, undone string) string {
	return fmt.Sprintf("You are signed in as %s, who does not have permission to %s, and %s needs it. Nothing was %s. Ask the person who has that permission to do this. If that is not you, choose Use a different token and paste your own.", person.Name, permissionWords(grant), act, undone)
}

// permissionWords is what a grant lets a person do, to follow "permission to".
func permissionWords(grant config.Grant) string {
	switch grant {
	case config.GrantOwnIntent:
		return "decide what this product is for"
	case config.GrantDecideAmendments:
		return "decide changes proposed to this product's documents"
	}
	return "do this"
}

func describeKinds() string {
	names := make([]string, 0, len(readmodel.DecisionKinds()))
	for _, kind := range readmodel.DecisionKinds() {
		names = append(names, fmt.Sprintf("%q", kind))
	}
	return strings.Join(names, ", ")
}
