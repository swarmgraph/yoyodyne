package dashboard

// These tests are the evidence for the operator's acts from the page: an
// approve, a decline, and an ask carried out for a person holding the grant
// the decision needs, and every refusal the design names — no token, the
// shared token, a person without the grant, a decision no longer waiting, an
// act that is not one of the three, and every provenance check the reads
// hold — each with its reason, nothing carried out, and nothing of the request
// reflected back.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

// Two people's own tokens, long enough to be bound, and the four decisions the
// actor holds as waiting: a change to a design, a change to the goals, and a
// document written and a question asked in the Lead Product Manager's
// conversation.
var (
	ownerToken   = strings.Repeat("a1", tokenBytes)
	readerToken  = strings.Repeat("b2", tokenBytes)
	architectDoc = readmodel.OperatorDecision{Kind: readmodel.DecisionAmendment, ID: "amendment-3f9a1c2e8b7d4f6a9c1e2b3d4f5a6b7c", Label: "proposed document change", Role: domain.RoleDeveloper, Owner: domain.RoleArchitect, AskRole: domain.RoleDeveloper, AskAgent: "developer", Digest: "sha256:3f"}
	goalsChange  = readmodel.OperatorDecision{Kind: readmodel.DecisionAmendment, ID: "amendment-7c2b9e4d1a6f3c8e5b0d2f4a6c8e1b3d", Label: "proposed document change", Role: domain.RoleArchitect, Owner: domain.RoleProductManager, Digest: "sha256:7c"}
	document     = readmodel.OperatorDecision{Kind: readmodel.DecisionDocument, ID: "document-41.1", Label: "document to approve", Role: domain.RoleProductManager, Agent: "product-manager", ConversationID: "chat-41", Digest: "sha256:41"}
	question     = readmodel.OperatorDecision{Kind: readmodel.DecisionConcern, ID: "c41.1", Label: "question to answer", Role: domain.RoleProductManager, Agent: "product-manager", ConversationID: "chat-41", Digest: "sha256:c4"}
)

// recordingActor is an Actor that holds what it was asked to do.
type recordingActor struct {
	mu      sync.Mutex
	waiting []readmodel.OperatorDecision
	decided []string
	asked   []string
	// sentTo is the role each ask about a passage named, empty for the Lead
	// Product Manager.
	sentTo []domain.AgentRole
	judged []readmodel.PassageJudgment
}

// JudgePassage refuses a judgment of an entry called "gone", as one the
// document does not name.
func (a *recordingActor) JudgePassage(_ context.Context, judgment readmodel.PassageJudgment) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if judgment.Entry == "gone" {
		return "", errors.New("the document names no such evidence")
	}
	a.judged = append(a.judged, judgment)
	return "recorded your judgment of " + judgment.Entry, nil
}

func (a *recordingActor) Find(_ context.Context, kind readmodel.DecisionKind, agent, conversation, id string) (readmodel.OperatorDecision, error) {
	for _, decision := range a.waiting {
		if decision.Kind == kind && decision.Agent == agent && decision.ID == id && (conversation == "" || decision.ConversationID == conversation) {
			return decision, nil
		}
	}
	return readmodel.OperatorDecision{}, ErrNotWaiting
}

func (a *recordingActor) Decide(_ context.Context, decision readmodel.OperatorDecision, approve bool, reason string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	verb := "declined"
	if approve {
		verb = "approved"
	}
	a.decided = append(a.decided, verb+" "+decision.ID+" "+reason)
	return verb + " " + decision.ID, nil
}

func (a *recordingActor) Answer(_ context.Context, decision readmodel.OperatorDecision, answer string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.decided = append(a.decided, "answered "+decision.ConversationID+" "+decision.ID+" "+decision.Digest+" "+answer)
	return "answered " + decision.ID, nil
}

func (a *recordingActor) Ask(_ context.Context, decision readmodel.OperatorDecision, question string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, decision.ID+" "+question)
	return "asked the " + decision.AskRole.Title() + " about " + decision.ID, nil
}

func (a *recordingActor) AskAboutPassage(_ context.Context, ask readmodel.PassageAsk) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.asked = append(a.asked, readmodel.PassageMessage(ask))
	a.sentTo = append(a.sentTo, ask.To)
	return "sent to the Lead Product Manager about " + ask.Document + "#" + ask.Address, nil
}

func (a *recordingActor) nothingDone(t *testing.T) {
	t.Helper()
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.decided)+len(a.asked)+len(a.judged) != 0 {
		t.Fatalf("an act was carried out: decided %v, asked %v", a.decided, a.asked)
	}
}

// acting is a server with an actor holding the four decisions, a person who
// owns intent and decides amendments, and a person granted only direct-work.
func acting(t *testing.T) (*world, *recordingActor) {
	t.Helper()
	w := serve(t, stubReader{standing: standingWith("title")})
	actor := &recordingActor{waiting: []readmodel.OperatorDecision{architectDoc, goalsChange, document, question}}
	w.server.SetActor(actor)
	if err := w.server.BindPerson(ownerToken, Person{Name: "mason", Grants: []config.Grant{config.GrantOwnIntent, config.GrantDirectWork, config.GrantDecideAmendments}}); err != nil {
		t.Fatal(err)
	}
	if err := w.server.BindPerson(readerToken, Person{Name: "colleague", Grants: []config.Grant{config.GrantDirectWork}}); err != nil {
		t.Fatal(err)
	}
	return w, actor
}

// act posts one act as the page does.
func (w *world) act(path, body string, shapes ...func(*http.Request)) (*http.Response, string) {
	w.t.Helper()
	return w.request(http.MethodPost, path, func(request *http.Request) {
		request.Body = ioNopCloser(body)
		request.ContentLength = int64(len(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Origin", "http://127.0.0.1:"+port)
		for _, shape := range shapes {
			shape(request)
		}
	})
}

func approveOf(decision readmodel.OperatorDecision) string {
	shown := `"digest":"` + decision.Digest + `",`
	if decision.ConversationID != "" {
		shown += `"conversation_id":"` + decision.ConversationID + `",`
	}
	return `{"kind":"` + string(decision.Kind) + `","agent":"` + decision.Agent + `","id":"` + decision.ID + `",` + shown + `"verdict":"approve"}`
}

func answerOf(t *testing.T, body string) actAnswer {
	t.Helper()
	var answer actAnswer
	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		t.Fatalf("answer %q: %v", body, err)
	}
	return answer
}

func TestAPersonApprovesDeclinesAndAsksFromThePage(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)

	response, body := w.act(decidePath, approveOf(architectDoc), bearer(ownerToken))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("approve: %d %s", response.StatusCode, body)
	}
	if answer := answerOf(t, body); !answer.Decided || answer.Person != "mason" || answer.Done != "approved "+architectDoc.ID {
		t.Fatalf("approve answered %+v", answer)
	}

	decline := `{"kind":"document","agent":"product-manager","id":"document-41.1","conversation_id":"chat-41","digest":"sha256:41","verdict":"decline","reason":"not yet"}`
	if response, body := w.act(decidePath, decline, bearer(ownerToken)); response.StatusCode != http.StatusOK {
		t.Fatalf("decline: %d %s", response.StatusCode, body)
	}
	// A decline's reason is optional here; the verb carrying it out decides
	// whether the record needs one.
	bare := `{"kind":"amendment","agent":"","id":"` + goalsChange.ID + `","digest":"sha256:7c","verdict":"decline"}`
	if response, body := w.act(decidePath, bare, bearer(ownerToken)); response.StatusCode != http.StatusOK {
		t.Fatalf("decline with no reason: %d %s", response.StatusCode, body)
	}

	ask := `{"kind":"amendment","agent":"","id":"` + architectDoc.ID + `","question":"which section?"}`
	response, body = w.act(askPath, ask, bearer(ownerToken))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("ask: %d %s", response.StatusCode, body)
	}
	if answer := answerOf(t, body); answer.Decided || !strings.Contains(answer.Done, "asked the developer") {
		t.Fatalf("ask answered %+v", answer)
	}

	actor.mu.Lock()
	defer actor.mu.Unlock()
	want := []string{"approved " + architectDoc.ID + " ", "declined document-41.1 not yet", "declined " + goalsChange.ID + " "}
	if strings.Join(actor.decided, "|") != strings.Join(want, "|") {
		t.Fatalf("decided %q, want %q", actor.decided, want)
	}
	if len(actor.asked) != 1 || actor.asked[0] != architectDoc.ID+" which section?" {
		t.Fatalf("asked %q", actor.asked)
	}
}

// The shared token reads everything and acts on nothing, and a request with
// no token, or a token nobody bound, is refused before anything is read.
func TestTheTokenAloneNeverAuthorizesAnAct(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	cases := []struct {
		name   string
		shape  func(*http.Request)
		status int
		says   string
	}{
		{"no token", nil, http.StatusUnauthorized, "requires the token"},
		{"a token nobody bound", bearer(strings.Repeat("c3", tokenBytes)), http.StatusUnauthorized, "requires the token"},
		{"the shared token", bearer(w.server.Token()), http.StatusForbidden, "needs your own dashboard token"},
	}
	for _, each := range cases {
		shapes := []func(*http.Request){}
		if each.shape != nil {
			shapes = append(shapes, each.shape)
		}
		response, body := w.act(decidePath, approveOf(architectDoc), shapes...)
		if response.StatusCode != each.status || !strings.Contains(body, each.says) {
			t.Fatalf("%s: %d %s", each.name, response.StatusCode, body)
		}
		if response, body := w.act(askPath, `{"kind":"amendment","agent":"","id":"`+architectDoc.ID+`","question":"why?"}`, shapes...); response.StatusCode != each.status {
			t.Fatalf("%s asking: %d %s", each.name, response.StatusCode, body)
		}
	}
	actor.nothingDone(t)

	// What the session is, said to the page before anything is pressed.
	_, body := w.get(sessionPath, bearer(w.server.Token()))
	var shared sessionAnswer
	if err := json.Unmarshal([]byte(body), &shared); err != nil || shared.Acts || shared.Person != nil || !strings.Contains(shared.Says, "needs your own dashboard token") {
		t.Fatalf("the shared token's session: %s", body)
	}
	_, body = w.get(sessionPath, bearer(ownerToken))
	var own sessionAnswer
	if err := json.Unmarshal([]byte(body), &own); err != nil || !own.Acts || own.Person == nil || own.Person.Name != "mason" {
		t.Fatalf("a person's session: %s", body)
	}
	// A person's own token reads what the shared one does.
	if response, _ := w.get("/api/standing", bearer(ownerToken)); response.StatusCode != http.StatusOK {
		t.Fatalf("a person's token reading the standing: %d", response.StatusCode)
	}
}

// Every act the shared token is refused is named in the refusal, by the
// dashboard's own word for it, whichever port it came in on, and nothing the
// request says is said back.
func TestTheSharedTokensRefusalNamesTheActTried(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	passage := func(more string) string {
		return `{"agent":"product-manager","passage":{"document":"one-screen","heading":"One","text":"words"` + more + `}}`
	}
	decision := `"kind":"amendment","agent":"","id":"` + architectDoc.ID + `"`
	for _, each := range []struct{ name, path, body, act string }{
		{"approve", decidePath, `{` + decision + `,"verdict":"approve"}`, "approve"},
		{"decline", decidePath, `{` + decision + `,"verdict":"decline","reason":"no"}`, "decline"},
		{"ask", askPath, `{` + decision + `,"question":"why?"}`, "ask a question"},
		{"answer", decidePath, answerTo("1"), "answer a question"},
		{"judge", decidePath, judgmentOf, "record a judgment"},
		{"passage ask", askPath, passage(""), "ask about a passage"},
		{"passage edit", askPath, passage(`,"edit":"other words"`), "suggest an edit to a passage"},
		{"news of an edit", askPath, passage(`,"news_of":2`), "ask what became of an edit"},
		{"an act nobody has", decidePath, `{"verdict":"delete everything"}`, "approve, decline, answer, or record a judgment"},
		{"a body that does not read", askPath, `{"question":`, "ask a question"},
		{"a body past its bound", askPath, `{"question":"` + strings.Repeat("a", maxActBytes) + `"}`, "ask a question"},
	} {
		response, body := w.act(each.path, each.body, bearer(w.server.Token()))
		if want := "cannot " + each.act + ". That needs your own dashboard token"; response.StatusCode != http.StatusForbidden || !strings.Contains(body, want) {
			t.Errorf("%s: %d %s; want %q", each.name, response.StatusCode, body, want)
		}
		if strings.Contains(body, "delete everything") {
			t.Errorf("%s: the refusal says the request's own words back: %s", each.name, body)
		}
	}
	actor.nothingDone(t)
	if said := machineUnboundReason("record a judgment"); !strings.Contains(said, "cannot record a judgment. That needs your own token") {
		t.Errorf("through the one dashboard: %s", said)
	}
}

// The refusal the shared token gets is read by the person at the page, so it
// says what to do in words and names no configuration key: no dotted key path,
// and no key's own name. The page's render fixture carries the same words, so
// the render a reviewer is shown is the refusal the server sends.
func TestTheSharedTokensRefusalSaysWhatToDoWithoutAConfigurationKey(t *testing.T) {
	t.Parallel()
	w, _ := acting(t)
	response, body := w.act(decidePath, approveOf(architectDoc), bearer(w.server.Token()))
	var refusal struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(body), &refusal); err != nil || response.StatusCode != http.StatusForbidden {
		t.Fatalf("the shared token's act: %d %s", response.StatusCode, body)
	}
	_, body = w.get(sessionPath, bearer(w.server.Token()))
	var shared sessionAnswer
	if err := json.Unmarshal([]byte(body), &shared); err != nil {
		t.Fatalf("the shared token's session: %s", body)
	}
	keyPath := regexp.MustCompile(`[A-Za-z_]+\.(<[^>]*>|[A-Za-z_]+)\.[A-Za-z_]+|[a-z]+_[a-z]+`)
	for _, said := range []string{refusal.Error, shared.Says} {
		if found := keyPath.FindString(said); found != "" {
			t.Errorf("the refusal names the configuration key %q: %s", found, said)
		}
		for _, words := range []string{"your own dashboard token", "Use a different token", "deciding from the page"} {
			if !strings.Contains(said, words) {
				t.Errorf("the refusal does not say %q: %s", words, said)
			}
		}
	}
	render, err := os.ReadFile(filepath.Join("testdata", "render.js"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(render), strconv.Quote(unboundReason(everyAct))) {
		t.Errorf("testdata/render.js does not carry the shared token's refusal as the server words it: %s", unboundReason(everyAct))
	}
}

// answerTo is an answer to the question the actor holds, as the page sends it.
func answerTo(answer string) string {
	return `{"kind":"concern","agent":"product-manager","id":"c41.1","conversation_id":"chat-41","digest":"sha256:c4","answer":"` + answer + `"}`
}

// A question is answered with the conversation and the text it was shown from,
// for a person granted own-intent alone: the shared token and a person without
// the grant are refused, and nothing reaches the actor.
func TestAPersonAnswersAQuestionFromThePage(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	for name, each := range map[string]struct{ token, says string }{
		"the shared token":            {w.server.Token(), "cannot answer a question"},
		"a person without own-intent": {readerToken, "answering this question, or asking about it, needs it"},
	} {
		response, body := w.act(decidePath, answerTo("1"), bearer(each.token))
		if response.StatusCode != http.StatusForbidden || !strings.Contains(body, each.says) {
			t.Fatalf("%s: %d %s", name, response.StatusCode, body)
		}
	}
	actor.nothingDone(t)
	response, body := w.act(decidePath, answerTo("1"), bearer(ownerToken))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("answer: %d %s", response.StatusCode, body)
	}
	if answer := answerOf(t, body); !answer.Decided || answer.Person != "mason" || answer.Done != "answered c41.1" {
		t.Fatalf("answer answered %+v", answer)
	}
	if want := "answered chat-41 c41.1 sha256:c4 1"; len(actor.decided) != 1 || actor.decided[0] != want {
		t.Fatalf("the actor was given %q, want %q", actor.decided, want)
	}
}

// A person acts only where they hold the grant the decision needs: own-intent
// for a document, and decide-amendments for a proposed change, with own-intent
// beside it for a change to a document the Lead Product Manager owns.
func TestAPersonWithoutTheGrantIsRefusedWithIt(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	for _, decision := range []readmodel.OperatorDecision{architectDoc, document} {
		response, body := w.act(decidePath, approveOf(decision), bearer(readerToken))
		if response.StatusCode != http.StatusForbidden || !strings.Contains(body, "You are signed in as colleague, who does not have permission to decide ") {
			t.Fatalf("%s: %d %s", decision.ID, response.StatusCode, body)
		}
	}
	actor.nothingDone(t)

	partial := serve(t, stubReader{standing: standingWith("title")})
	partial.server.SetActor(actor)
	if err := partial.server.BindPerson(ownerToken, Person{Name: "reviewer", Grants: []config.Grant{config.GrantDecideAmendments}}); err != nil {
		t.Fatal(err)
	}
	response, body := partial.act(decidePath, approveOf(goalsChange), bearer(ownerToken))
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("a change to the goals without own-intent: %d %s", response.StatusCode, body)
	}
	if want := "You are signed in as reviewer, who does not have permission to decide what this product is for, and approving, declining, or asking about this needs it. Nothing was done. Ask the person who has that permission to do this. If that is not you, choose Use a different token and paste your own."; !strings.Contains(body, want) {
		t.Fatalf("the refusal reads %s, want %q", body, want)
	}
	if response, body := partial.act(decidePath, approveOf(architectDoc), bearer(ownerToken)); response.StatusCode != http.StatusOK {
		t.Fatalf("a change to a design with decide-amendments: %d %s", response.StatusCode, body)
	}
}

// A person refused for want of a permission reads it in ordinary words, never
// as the configuration writes it, whichever grant and act it is.
func TestTheRefusalForAMissingPermissionNamesNoStoredValue(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	for name, each := range map[string]struct{ path, body, says string }{
		"a document":              {decidePath, approveOf(document), "permission to decide what this product is for"},
		"a proposed change":       {decidePath, approveOf(architectDoc), "permission to decide changes proposed to this product's documents"},
		"a question":              {decidePath, answerTo("1"), "permission to decide what this product is for"},
		"a judgment of a passage": {decidePath, judgmentOf, "Nothing was recorded."},
		"a question on a passage": {askPath, passageQuestion, "Nothing was sent."},
	} {
		response, body := w.act(each.path, each.body, bearer(readerToken))
		if response.StatusCode != http.StatusForbidden || !strings.Contains(body, each.says) || !strings.Contains(body, "Ask the person who has that permission") {
			t.Errorf("%s: %d %s, want it refused saying %q and what to do", name, response.StatusCode, body, each.says)
		}
		for _, grant := range []config.Grant{config.GrantOwnIntent, config.GrantDirectWork, config.GrantDecideAmendments} {
			if strings.Contains(body, string(grant)) {
				t.Errorf("%s: the refusal names the stored permission %q: %s", name, grant, body)
			}
		}
	}
	actor.nothingDone(t)
}

// Anything but the acts the page takes is refused with the reason, and nothing about
// the request is reflected back.
func TestEveryOtherActIsRefusedWithTheReason(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	cases := []struct {
		name   string
		path   string
		body   string
		shape  func(*http.Request)
		status int
		says   string
	}{
		{"a decision no longer waiting", decidePath, `{"kind":"amendment","agent":"","id":"amendment-00000000000000000000000000000000","digest":"sha256:00","verdict":"approve"}`, nil, http.StatusConflict, "no longer waiting"},
		{"a kind the page does not decide", decidePath, `{"kind":"directive","agent":"","id":"directive-4f2c","verdict":"approve"}`, nil, http.StatusBadRequest, "is not something the dashboard decides"},
		{"a verdict that is neither", decidePath, `{"kind":"amendment","agent":"","id":"` + architectDoc.ID + `","digest":"sha256:3f","verdict":"later"}`, nil, http.StatusBadRequest, "is not one the dashboard takes"},
		{"an ask that decides", askPath, `{"kind":"amendment","agent":"","id":"` + architectDoc.ID + `","question":"why?","verdict":"approve"}`, nil, http.StatusBadRequest, "decides nothing"},
		{"an ask with no question", askPath, `{"kind":"amendment","agent":"","id":"` + architectDoc.ID + `"}`, nil, http.StatusBadRequest, "carries the question"},
		{"a field the act does not carry", decidePath, `{"kind":"amendment","agent":"","id":"` + architectDoc.ID + `","verdict":"approve","by":"operator"}`, nil, http.StatusBadRequest, "could not be read"},
		{"a concern approved rather than answered", decidePath, approveOf(question), nil, http.StatusBadRequest, "is answered, not approved or declined"},
		{"an empty answer", decidePath, answerTo("  "), nil, http.StatusBadRequest, "leaves the question open"},
		{"an answer that does not name the text shown", decidePath, strings.Replace(answerTo("1"), question.Digest, "", 1), nil, http.StatusBadRequest, "names the digest"},
		{"an answer that does not name the conversation", decidePath, strings.Replace(answerTo("1"), "chat-41", "", 1), nil, http.StatusBadRequest, "the conversation it was shown from"},
		{"an answer to a question reworded since", decidePath, strings.Replace(answerTo("1"), question.Digest, "sha256:old", 1), nil, http.StatusConflict, "reads differently"},
		{"an answer to a question answered elsewhere", decidePath, strings.Replace(answerTo("1"), "c41.1", "c41.2", 1), nil, http.StatusConflict, "no longer waiting"},
		{"a proposed change reworded since", decidePath, strings.Replace(approveOf(architectDoc), architectDoc.Digest, "sha256:old", 1), nil, http.StatusConflict, "reads differently"},
		{"a proposed change answered", decidePath, `{"kind":"amendment","agent":"","id":"` + architectDoc.ID + `","digest":"sha256:3f","answer":"yes"}`, nil, http.StatusBadRequest, "not answered"},
		{"a document named without its conversation", decidePath, `{"kind":"document","agent":"","id":"document-41.1","verdict":"approve"}`, nil, http.StatusBadRequest, "names the agent"},
		{"a form post", decidePath, approveOf(architectDoc), func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") }, http.StatusUnsupportedMediaType, "application/json"},
		{"another path", "/api/acts/release", approveOf(architectDoc), nil, http.StatusMethodNotAllowed, "takes nothing but approve and decline"},
		{"a post to a reading", "/api/standing", approveOf(architectDoc), nil, http.StatusMethodNotAllowed, "takes nothing but approve and decline"},
		{"a foreign origin", decidePath, approveOf(architectDoc), withOrigin("http://evil.example"), http.StatusForbidden, "refuses requests from any other origin"},
		{"a foreign host", decidePath, approveOf(architectDoc), withHost("evil.example:" + port), http.StatusForbidden, "answers only to the address"},
	}
	for _, each := range cases {
		shapes := []func(*http.Request){bearer(ownerToken)}
		if each.shape != nil {
			shapes = append(shapes, each.shape)
		}
		response, body := w.act(each.path, each.body, shapes...)
		if response.StatusCode != each.status || !strings.Contains(body, each.says) {
			t.Fatalf("%s: %d %s", each.name, response.StatusCode, body)
		}
		if response.Header.Get("Content-Security-Policy") != policy {
			t.Fatalf("%s: the refusal carries no policy", each.name)
		}
	}
	for _, method := range []string{http.MethodPut, http.MethodDelete, http.MethodPatch} {
		response, _ := w.request(method, decidePath, bearer(ownerToken))
		if response.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("%s %s: %d", method, decidePath, response.StatusCode)
		}
	}
	// An id carrying markup is refused without the markup coming back.
	response, body := w.act(decidePath, `{"kind":"amendment","agent":"","id":"`+strings.ReplaceAll(injected, `"`, `\"`)+`","digest":"sha256:3f","verdict":"approve"}`, bearer(ownerToken))
	if response.StatusCode != http.StatusConflict || strings.Contains(body, "<script>") {
		t.Fatalf("an id carrying markup: %d %s", response.StatusCode, body)
	}
	actor.nothingDone(t)
}

// A dashboard handed nothing to carry out an act reads only, and says so.
func TestADashboardWithNoActorReadsOnly(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	if err := w.server.BindPerson(ownerToken, Person{Name: "mason", Grants: []config.Grant{config.GrantOwnIntent, config.GrantDecideAmendments}}); err != nil {
		t.Fatal(err)
	}
	response, body := w.act(decidePath, approveOf(architectDoc), bearer(ownerToken))
	if response.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "reads only") {
		t.Fatalf("%d %s", response.StatusCode, body)
	}
}

// A token is bound to a person only where it can authorize anything: long
// enough, not the shared token, and nobody else's.
func TestAPersonsTokenIsRefusedWhereItWouldResolveToTheWrongPerson(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	if err := w.server.BindPerson("short", Person{Name: "mason"}); err == nil || !strings.Contains(err.Error(), "at least") {
		t.Fatalf("a short token: %v", err)
	}
	if err := w.server.BindPerson(w.server.Token(), Person{Name: "mason"}); err == nil || !strings.Contains(err.Error(), "shared token") {
		t.Fatalf("the shared token: %v", err)
	}
	if err := w.server.BindPerson(ownerToken, Person{Name: "mason"}); err != nil {
		t.Fatal(err)
	}
	if err := w.server.BindPerson(ownerToken, Person{Name: "colleague"}); err == nil || !strings.Contains(err.Error(), "resolves to neither") {
		t.Fatalf("a token two people bound: %v", err)
	}
	// Neither of the two resolves now: the token reads nothing at all.
	if response, _ := w.get(sessionPath, bearer(ownerToken)); response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("a token two people bound still reads: %d", response.StatusCode)
	}
}

func ioNopCloser(body string) *nopCloser { return &nopCloser{Reader: strings.NewReader(body)} }

type nopCloser struct{ *strings.Reader }

func (nopCloser) Close() error { return nil }

// An approve or decline of a document carries the conversation the page
// showed it from and the digest of the text shown. One that leaves either
// out, names a conversation where nothing waits under that number, or carries
// a digest the waiting document no longer has is refused, and nothing is done.
func TestADocumentIsDecidedOnlyAsThePageShowedIt(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	for _, each := range []struct {
		name, body, says string
		status           int
	}{
		{"no conversation", `{"kind":"document","agent":"product-manager","id":"document-41.1","digest":"sha256:41","verdict":"approve"}`, "the conversation it was shown from", http.StatusBadRequest},
		{"no digest", `{"kind":"document","agent":"product-manager","id":"document-41.1","conversation_id":"chat-41","verdict":"decline"}`, "digest of the text shown", http.StatusBadRequest},
		{"a replaced conversation", `{"kind":"document","agent":"product-manager","id":"document-41.1","conversation_id":"chat-40","digest":"sha256:41","verdict":"approve"}`, "a later revision took its place", http.StatusConflict},
		{"changed text", `{"kind":"document","agent":"product-manager","id":"document-41.1","conversation_id":"chat-41","digest":"sha256:40","verdict":"approve"}`, "reads differently", http.StatusConflict},
	} {
		response, body := w.act(decidePath, each.body, bearer(ownerToken))
		if response.StatusCode != each.status || !strings.Contains(body, each.says) {
			t.Fatalf("%s: %d %s, want %d saying %q", each.name, response.StatusCode, body, each.status, each.says)
		}
	}
	actor.nothingDone(t)
	if response, body := w.act(decidePath, approveOf(document), bearer(ownerToken)); response.StatusCode != http.StatusOK {
		t.Fatalf("the document as shown: %d %s", response.StatusCode, body)
	}
}

// While the state is being moved to the new home, an act is refused with a
// message saying so and to try again after, nothing is carried out, and the
// page goes on reading; once the move has ended the same act is taken.
func TestAnActIsRefusedWhileTheStateIsBeingMoved(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	var mu sync.Mutex
	underway := true
	w.server.SetMoving(func() (string, bool, error) {
		mu.Lock()
		defer mu.Unlock()
		return "the state is being moved to the new home: the supervisor of yoyodyne (process 7) began the move", underway, nil
	})

	response, body := w.act(decidePath, approveOf(architectDoc), bearer(ownerToken))
	if response.StatusCode != http.StatusServiceUnavailable || strings.Count(body, "being moved to the new home") != 1 || !strings.Contains(body, "try again after the move") {
		t.Fatalf("approve during the move: %d %s; want it refused, saying once that the state is being moved and to try again after", response.StatusCode, body)
	}
	actor.nothingDone(t)
	if response, body := w.request(http.MethodGet, "/api/standing", bearer(ownerToken)); response.StatusCode != http.StatusOK {
		t.Fatalf("reading during the move: %d %s; want the page still read", response.StatusCode, body)
	}

	mu.Lock()
	underway = false
	mu.Unlock()
	if response, body := w.act(decidePath, approveOf(architectDoc), bearer(ownerToken)); response.StatusCode != http.StatusOK {
		t.Fatalf("approve after the move: %d %s", response.StatusCode, body)
	}
}
