package dashboard

// These tests are the evidence for a factory's dashboard serving the one
// dashboard (machine.go): its port answers nothing without the secret this
// start made, a secret an earlier start made opens nothing, a forwarded
// person's name is believed only beside the secret and only for a person this
// factory's operators settings name with the grant the decision needs, and an
// act taken that way carries who took it and that it came through the one
// dashboard.

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

const machinePort = "45991"

// fixedListener is a listener on a port the test names, for a sandbox that
// grants no real one; nothing is ever accepted from it.
type fixedListener struct{ port int }

func (fixedListener) Accept() (net.Conn, error) { return nil, net.ErrClosed }
func (fixedListener) Close() error              { return nil }
func (l fixedListener) Addr() net.Addr {
	return &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: l.port}
}

// actingActor records who each act came from, as the context told it.
type actingActor struct {
	recordingActor
	mu     sync.Mutex
	acting []Acting
}

func (a *actingActor) Decide(ctx context.Context, decision readmodel.OperatorDecision, approve bool, reason string) (string, error) {
	acting, _ := ActingFrom(ctx)
	a.mu.Lock()
	a.acting = append(a.acting, acting)
	a.mu.Unlock()
	return a.recordingActor.Decide(ctx, decision, approve, reason)
}

// machineWorld is a dashboard serving the one dashboard under a fresh secret,
// knowing two people from its operators settings: one who decides amendments
// and owns intent, and one granted only direct-work.
func machineWorld(t *testing.T) (*Server, string, *actingActor) {
	t.Helper()
	server, err := New("shop", stubReader{standing: standingWith("title")})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := NewToken()
	if err != nil {
		t.Fatal(err)
	}
	server.machineOn(fixedListener{port: 45991}, secret)
	actor := &actingActor{recordingActor: recordingActor{waiting: []readmodel.OperatorDecision{architectDoc, goalsChange, document}}}
	server.SetActor(actor)
	server.KnowOperators([]Person{
		{Name: "mason", Grants: []config.Grant{config.GrantOwnIntent, config.GrantDecideAmendments}},
		{Name: "colleague", Grants: []config.Grant{config.GrantDirectWork}},
	})
	return server, secret, actor
}

func machineRequest(t *testing.T, server *Server, method, path, body string, shape func(*http.Request)) (int, string) {
	t.Helper()
	request := httptest.NewRequest(method, "http://127.0.0.1:"+machinePort+path, strings.NewReader(body))
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
	}
	if shape != nil {
		shape(request)
	}
	recorder := httptest.NewRecorder()
	http.HandlerFunc(server.serveMachine).ServeHTTP(recorder, request)
	return recorder.Code, recorder.Body.String()
}

func named(person string) func(*http.Request) {
	return func(request *http.Request) { request.Header.Set(PersonHeader, person) }
}

func both(shapes ...func(*http.Request)) func(*http.Request) {
	return func(request *http.Request) {
		for _, shape := range shapes {
			shape(request)
		}
	}
}

func TestThePortForTheOneDashboardAnswersOnlyItsSecret(t *testing.T) {
	t.Parallel()
	server, secret, _ := machineWorld(t)
	if port := server.MachinePort(); port != 45991 {
		t.Fatalf("machine port = %d", port)
	}
	for name, shape := range map[string]func(*http.Request){
		"no token":         nil,
		"the shared token": bearer(server.Token()),
		"another secret":   bearer(strings.Repeat("c3", tokenBytes)),
		"the secret in the address": func(request *http.Request) {
			request.URL.RawQuery = "token=" + secret
		},
	} {
		code, body := machineRequest(t, server, http.MethodGet, "/api/standing", "", shape)
		if code != http.StatusUnauthorized || strings.Contains(body, "title") {
			t.Fatalf("%s: %d %s, want a refusal carrying nothing of the reading", name, code, body)
		}
	}
	// A Host that is not the port's own is refused even with the secret.
	request := httptest.NewRequest(http.MethodGet, "http://shop.example:"+machinePort+"/api/standing", nil)
	bearer(secret)(request)
	recorder := httptest.NewRecorder()
	http.HandlerFunc(server.serveMachine).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("foreign Host: %d", recorder.Code)
	}
	// An Origin header is refused even with the secret, whatever it names: no
	// page is served from this port's address, and the one dashboard leaves the
	// browser's Origin off what it forwards.
	for _, origin := range []string{"http://127.0.0.1:" + machinePort, "http://evil.example"} {
		code, body := machineRequest(t, server, http.MethodGet, "/api/standing", "", both(bearer(secret), func(request *http.Request) { request.Header.Set("Origin", origin) }))
		if code != http.StatusForbidden || strings.Contains(body, "title") {
			t.Fatalf("Origin %s: %d %s, want a refusal carrying nothing of the reading", origin, code, body)
		}
	}
	if code, body := machineRequest(t, server, http.MethodGet, "/", "", bearer(secret)); code != http.StatusOK || !strings.Contains(body, "shop") {
		t.Fatalf("the main page with the secret: %d %s", code, body)
	}
}

// A restart makes a new secret, and the one the earlier start made opens
// nothing on the dashboard that replaced it.
func TestASecretFromBeforeARestartStopsWorking(t *testing.T) {
	t.Parallel()
	before, oldSecret, _ := machineWorld(t)
	after, newSecret, _ := machineWorld(t)
	if oldSecret == newSecret {
		t.Fatal("two starts made the same secret")
	}
	if code, body := machineRequest(t, after, http.MethodGet, "/", "", bearer(oldSecret)); code != http.StatusUnauthorized {
		t.Fatalf("the earlier start's secret: %d %s", code, body)
	}
	if code, _ := machineRequest(t, after, http.MethodGet, "/", "", bearer(newSecret)); code != http.StatusOK {
		t.Fatalf("the new start's secret: %d", code)
	}
	if code, _ := machineRequest(t, before, http.MethodGet, "/", "", bearer(newSecret)); code != http.StatusUnauthorized {
		t.Fatalf("the later secret on the earlier dashboard: %d", code)
	}
}

func TestAnActThroughTheOneDashboardIsTakenAsTheNamedPerson(t *testing.T) {
	t.Parallel()
	server, secret, actor := machineWorld(t)
	code, body := machineRequest(t, server, http.MethodPost, decidePath, approveOf(architectDoc), both(bearer(secret), named("mason")))
	if code != http.StatusOK {
		t.Fatalf("approve: %d %s", code, body)
	}
	if answer := answerOf(t, body); !answer.Decided || answer.Person != "mason" {
		t.Fatalf("approve answered %+v", answer)
	}
	actor.mu.Lock()
	defer actor.mu.Unlock()
	want := Acting{Person: "mason", Namespace: config.NamespaceDashboardToken, ThroughMachine: true}
	if len(actor.acting) != 1 || actor.acting[0] != want {
		t.Fatalf("the act came from %+v, want %+v", actor.acting, want)
	}
	if actor.acting[0].Via() != ThroughMachine {
		t.Fatalf("via = %q", actor.acting[0].Via())
	}
}

func TestAnActThroughTheOneDashboardIsRefusedWithoutAKnownGrantedPerson(t *testing.T) {
	t.Parallel()
	server, secret, actor := machineWorld(t)
	for name, shape := range map[string]func(*http.Request){
		"no name":                    bearer(secret),
		"a name nobody configured":   both(bearer(secret), named("stranger")),
		"a person without the grant": both(bearer(secret), named("colleague")),
		"a name without the secret":  named("mason"),
	} {
		code, body := machineRequest(t, server, http.MethodPost, decidePath, approveOf(architectDoc), shape)
		if code == http.StatusOK {
			t.Fatalf("%s: the act was accepted: %s", name, body)
		}
		if strings.Contains(body, "stranger") {
			t.Fatalf("%s: the refusal named the request back: %s", name, body)
		}
	}
	actor.nothingDone(t)
	if code, body := machineRequest(t, server, http.MethodPost, decidePath, approveOf(architectDoc), bearer(secret)); code != http.StatusForbidden || !strings.Contains(body, "no person's name") {
		t.Fatalf("no name: %d %s", code, body)
	}
	// A person taken out of the operators settings acts on nothing from the
	// next request on.
	server.KnowOperators(nil)
	if code, _ := machineRequest(t, server, http.MethodPost, decidePath, approveOf(architectDoc), both(bearer(secret), named("mason"))); code != http.StatusForbidden {
		t.Fatalf("a person no longer configured: %d", code)
	}
	actor.nothingDone(t)
}

// On the dashboard's own port the header is not believed: the shared token
// with a name beside it is still nobody.
func TestTheForwardedNameIsIgnoredOnTheDashboardsOwnPort(t *testing.T) {
	t.Parallel()
	w, actor := acting(t)
	w.server.KnowOperators([]Person{{Name: "mason", Grants: []config.Grant{config.GrantOwnIntent, config.GrantDecideAmendments}}})
	response, body := w.act(decidePath, approveOf(architectDoc), bearer(w.server.Token()), named("mason"))
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("shared token with a forwarded name: %d %s", response.StatusCode, body)
	}
	actor.nothingDone(t)
}

// A dashboard serving the one dashboard alone is confirmed on that port with
// the secret, never with the shared token there, and the request that confirms
// it gains nothing the shared token lacked: with the secret and no person's
// name it reads, and every act it asks for is refused
// (docs/designs/one-dashboard.md, section 5).
func TestADashboardServingTheOneDashboardAloneIsConfirmedByItsSecret(t *testing.T) {
	t.Parallel()
	server, secret, actor := machineWorld(t)
	readied := 0
	server.Supervise("dashboard-0123456789abcdef", "abc123", func() { readied++ })
	server.ConfirmBySecret()

	if code, body := machineRequest(t, server, http.MethodGet, "/api/standing", "", bearer(secret)); code != http.StatusServiceUnavailable || !strings.Contains(body, "the one dashboard's secret") {
		t.Fatalf("a reading before ready: %d %s, want refused until confirmed with the secret", code, body)
	}
	for name, shape := range map[string]func(*http.Request){
		"no token":         nil,
		"the shared token": bearer(server.Token()),
		"another secret":   bearer(strings.Repeat("c3", tokenBytes)),
	} {
		if code, _ := machineRequest(t, server, http.MethodGet, readyPath, "", shape); code != http.StatusUnauthorized || readied != 0 || server.Ready() {
			t.Fatalf("readiness with %s: %d (readied %d), want refused", name, code, readied)
		}
	}
	code, body := machineRequest(t, server, http.MethodGet, readyPath, "", bearer(secret))
	if code != http.StatusOK || readied != 1 || !server.Ready() || !strings.Contains(body, "dashboard-0123456789abcdef") || strings.Contains(body, secret) {
		t.Fatalf("readiness with the secret: %d %s (readied %d), want it ready, naming its start, without the secret", code, body, readied)
	}
	if code, body := machineRequest(t, server, http.MethodGet, "/api/standing", "", bearer(secret)); code != http.StatusOK || !strings.Contains(body, "title") {
		t.Fatalf("a reading with the secret once ready: %d %s", code, body)
	}
	if code, body := machineRequest(t, server, http.MethodPost, decidePath, approveOf(architectDoc), bearer(secret)); code != http.StatusForbidden || !strings.Contains(body, "no person's name") {
		t.Fatalf("an act with the secret and no name: %d %s, want refused", code, body)
	}
	actor.nothingDone(t)
}

// A dashboard that serves its own page as well is confirmed with its shared
// token on its readiness port as before: the secret on the one dashboard's
// port does not make it ready.
func TestADashboardServingBothIsNotConfirmedByTheSecret(t *testing.T) {
	t.Parallel()
	server, secret, _ := machineWorld(t)
	readied := 0
	server.Supervise("dashboard-0123456789abcdef", "abc123", func() { readied++ })
	if code, _ := machineRequest(t, server, http.MethodGet, readyPath, "", bearer(secret)); code != http.StatusUnauthorized || readied != 0 || server.Ready() {
		t.Fatalf("readiness with the secret on a dashboard confirmed by its token: %d (readied %d), want refused", code, readied)
	}
}
