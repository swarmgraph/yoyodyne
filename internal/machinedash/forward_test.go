package machinedash

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
)

const personToken = "a-person's-own-token-that-is-long-enough-to-be-bound-by-the-one-dashboard-here"

// seen is one request as a factory's dashboard received it.
type seen struct {
	method, path, query, host, authorization, person, origin, cookie, body string
}

// factoryDashboard is a factory's dashboard serving the one dashboard on a
// loopback port: it answers only its secret, and records what reached it.
type factoryDashboard struct {
	server *httptest.Server
	secret string
	lock   sync.Mutex
	got    []seen
}

func newFactoryDashboard(t *testing.T, secret string, handle func(http.ResponseWriter, *http.Request)) *factoryDashboard {
	t.Helper()
	f := &factoryDashboard{secret: secret}
	f.server = httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		f.lock.Lock()
		f.got = append(f.got, seen{request.Method, request.URL.EscapedPath(), request.URL.RawQuery, request.Host,
			request.Header.Get("Authorization"), request.Header.Get(PersonHeader), request.Header.Get("Origin"), request.Header.Get("Cookie"), string(body)})
		f.lock.Unlock()
		if request.Header.Get("Authorization") != "Bearer "+f.secret {
			http.Error(writer, "this port answers only the one dashboard", http.StatusUnauthorized)
			return
		}
		if handle != nil {
			handle(writer, request)
			return
		}
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		writer.Header().Set("X-From-The-Factory", "yes")
		writer.WriteHeader(http.StatusTeapot)
		_, _ = io.WriteString(writer, "<p>drawn by the factory</p>")
	}))
	t.Cleanup(f.server.Close)
	return f
}

func (f *factoryDashboard) port() int {
	return f.server.Listener.Addr().(*net.TCPAddr).Port
}

func (f *factoryDashboard) requests() []seen {
	f.lock.Lock()
	defer f.lock.Unlock()
	return append([]seen(nil), f.got...)
}

// stubFactories answers each factory's address from a queue, the last answer
// repeating, and counts the asks.
type stubFactories struct {
	lock    sync.Mutex
	answers map[string][]stubAnswer
	asked   map[string]int
}

type stubAnswer struct {
	address Address
	err     error
}

func (s *stubFactories) Covers(_ context.Context, id string) (bool, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	_, found := s.answers[id]
	return found, nil
}

func (s *stubFactories) Address(_ context.Context, id string) (Address, error) {
	s.lock.Lock()
	defer s.lock.Unlock()
	queue, found := s.answers[id]
	if !found {
		return Address{}, ErrNotCovered
	}
	if s.asked == nil {
		s.asked = map[string]int{}
	}
	s.asked[id]++
	answer := queue[0]
	if len(queue) > 1 {
		s.answers[id] = queue[1:]
	}
	return answer.address, answer.err
}

func (s *stubFactories) asks(id string) int {
	s.lock.Lock()
	defer s.lock.Unlock()
	return s.asked[id]
}

func serving(f *factoryDashboard, secret string) stubAnswer {
	return stubAnswer{address: Address{Serving: true, Port: f.port(), Secret: secret, Build: "v-shop"}}
}

func forwardingServer(t *testing.T, factories *stubFactories) *Server {
	t.Helper()
	server := testServer(t, func(context.Context) (director.Report, error) { return twoFactories(), nil })
	server.BindPeople([]Person{{Name: "mason-bryant", token: personToken}})
	server.Reach(factories)
	return server
}

func send(server *Server, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, path, reader)
	request.Host = "127.0.0.1:8760"
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, request)
	return recorder
}

func viewOf(t *testing.T, server *Server, page string) View {
	t.Helper()
	answer := get(server, "/api/view?page="+url.QueryEscape(page), bearer)
	if answer.Code != http.StatusOK {
		t.Fatalf("view of %s = %d %s", page, answer.Code, answer.Body)
	}
	var view View
	if err := json.Unmarshal(answer.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return view
}

func TestThePersonsOwnTokenAndTheSharedTokenSignInAndNothingElseDoes(t *testing.T) {
	server := forwardingServer(t, &stubFactories{})
	for name, token := range map[string]string{"the shared token": testToken, "a person's own token": personToken} {
		if answer := get(server, "/api/view?page=/", map[string]string{"Authorization": "Bearer " + token}); answer.Code != http.StatusOK {
			t.Errorf("%s = %d, want it to read", name, answer.Code)
		}
	}
	for _, header := range []string{"", "Bearer wrong", "Bearer " + personToken[:40], personToken} {
		if answer := get(server, "/api/view?page=/", map[string]string{"Authorization": header}); answer.Code != http.StatusUnauthorized {
			t.Errorf("Authorization %q = %d, want it refused", header, answer.Code)
		}
	}
	if answer := get(server, "/api/view?page=/&token="+personToken, nil); answer.Code != http.StatusUnauthorized {
		t.Errorf("a token in the address = %d, want it refused", answer.Code)
	}
}

func TestARequestIsForwardedWholeWithTheSecretTheHostAndTheAcceptedPersonsName(t *testing.T) {
	shop := newFactoryDashboard(t, "shop-secret", nil)
	factories := &stubFactories{answers: map[string][]stubAnswer{"shop": {serving(shop, "shop-secret")}}}
	server := forwardingServer(t, factories)

	act := `{"decision":"document:product-manager:document-1.1","verb":"approve"}`
	answer := send(server, http.MethodPost, "/factories/shop/api/acts/decide?x=1&y=%2F", act, map[string]string{
		"Authorization": "Bearer " + personToken, PersonHeader: "somebody-else", "Origin": "http://127.0.0.1:8760",
		"Cookie": "a=b", "Content-Type": "application/json",
	})
	if answer.Code != http.StatusTeapot || answer.Body.String() != "<p>drawn by the factory</p>" || answer.Header().Get("X-From-The-Factory") != "yes" {
		t.Fatalf("answer = %d %q %v, want the factory's answer as it came", answer.Code, answer.Body, answer.Header())
	}
	got := shop.requests()
	if len(got) != 1 {
		t.Fatalf("the factory received %d requests, want 1", len(got))
	}
	want := seen{method: http.MethodPost, path: "/api/acts/decide", query: "x=1&y=%2F", host: "127.0.0.1:" + strconv.Itoa(shop.port()),
		authorization: "Bearer shop-secret", person: "mason-bryant", body: act}
	if got[0] != want {
		t.Errorf("the factory received %+v, want %+v", got[0], want)
	}

	// The shared token reaches the factory with no name, whatever the browser
	// sent, so every act it asks for is refused there.
	send(server, http.MethodPost, "/factories/shop/api/acts/decide", act, map[string]string{"Authorization": "Bearer " + testToken, PersonHeader: "mason-bryant"})
	if got := shop.requests(); len(got) != 2 || got[1].person != "" || got[1].authorization != "Bearer shop-secret" {
		t.Errorf("a shared-token act reached the factory as %+v, want no person's name", got[len(got)-1])
	}

	// A page's shell needs no token, as on the factory's own port, and carries
	// no name; a reading or an act without one is refused here and not sent.
	if answer := send(server, http.MethodGet, "/factories/shop/backlog", "", nil); answer.Code != http.StatusTeapot {
		t.Errorf("a shell without a token = %d, want it forwarded", answer.Code)
	}
	for _, refused := range []struct{ method, path string }{{http.MethodGet, "/factories/shop/api/standing"}, {http.MethodPost, "/factories/shop/api/acts/decide"}} {
		if answer := send(server, refused.method, refused.path, act, nil); answer.Code != http.StatusUnauthorized {
			t.Errorf("%s %s without a token = %d, want it refused", refused.method, refused.path, answer.Code)
		}
	}
	for _, path := range []string{"/factories/shop/api/ready", "/factories/shop/%61pi/ready", "/factories/shop/api/ready/"} {
		if answer := send(server, http.MethodGet, path, "", bearer); answer.Code != http.StatusNotFound {
			t.Errorf("the factory's readiness request as %s = %d, want it never passed on", path, answer.Code)
		}
	}
	// An address that reads as a reading only once decoded needs the token
	// like any reading, and never reaches the factory without it.
	for _, path := range []string{"/factories/shop/%61pi/standing", "/factories/shop/%61pi/ready", "/factories/shop/whatever"} {
		if answer := send(server, http.MethodGet, path, "", nil); answer.Code != http.StatusUnauthorized {
			t.Errorf("%s without a token = %d, want it refused", path, answer.Code)
		}
	}
	if got := shop.requests(); len(got) != 3 || got[2].path != "/backlog" || got[2].person != "" {
		t.Errorf("the factory received %+v, want only the shell besides the two acts", got)
	}
	if factories.asks("shop") != 1 {
		t.Errorf("the address was asked %d times, want once and kept in memory", factories.asks("shop"))
	}
}

func TestTheAddressWithoutItsLastSlashIsSentOnAndAFactoryNotCoveredIsNotFound(t *testing.T) {
	shop := newFactoryDashboard(t, "s", nil)
	server := forwardingServer(t, &stubFactories{answers: map[string][]stubAnswer{"shop": {serving(shop, "s")}}})
	answer := send(server, http.MethodPost, "/factories/shop?since=week", "", nil)
	if answer.Code != http.StatusPermanentRedirect || answer.Header().Get("Location") != "/factories/shop/?since=week" {
		t.Errorf("/factories/shop = %d to %q, want 308 to /factories/shop/?since=week", answer.Code, answer.Header().Get("Location"))
	}
	for _, path := range []string{"/factories/old", "/factories/old/", "/factories/old/api/standing"} {
		if answer := send(server, http.MethodGet, path, "", bearer); answer.Code != http.StatusNotFound || answer.Header().Get("Location") != "" {
			t.Errorf("%s = %d, want not found and never sent on", path, answer.Code)
		}
	}
}

func TestAStaleSecretOrAPortThatDoesNotAnswerIsAskedForAgain(t *testing.T) {
	shop := newFactoryDashboard(t, "after-restart", nil)
	closed := httptest.NewServer(http.NotFoundHandler())
	closedPort := closed.Listener.Addr().(*net.TCPAddr).Port
	closed.Close()
	factories := &stubFactories{answers: map[string][]stubAnswer{
		"shop": {serving(shop, "before-restart"), serving(shop, "after-restart")},
		"blog": {{address: Address{Serving: true, Port: closedPort, Secret: "s"}}, serving(shop, "after-restart")},
	}}
	server := forwardingServer(t, factories)
	if answer := send(server, http.MethodGet, "/factories/shop/", "", bearer); answer.Code != http.StatusTeapot {
		t.Fatalf("after a refused secret = %d %s, want the page from the secret asked for again", answer.Code, answer.Body)
	}
	if factories.asks("shop") != 2 {
		t.Errorf("shop's address was asked %d times, want twice", factories.asks("shop"))
	}
	if answer := send(server, http.MethodGet, "/factories/blog/", "", bearer); answer.Code != http.StatusTeapot {
		t.Fatalf("after a port that did not answer = %d %s", answer.Code, answer.Body)
	}
	if factories.asks("blog") != 2 {
		t.Errorf("blog's address was asked %d times, want twice", factories.asks("blog"))
	}
}

// deadAddress is an address on a port where nothing listens.
func deadAddress() stubAnswer {
	closed := httptest.NewServer(http.NotFoundHandler())
	port := closed.Listener.Addr().(*net.TCPAddr).Port
	closed.Close()
	return stubAnswer{address: Address{Serving: true, Port: port, Secret: "s"}}
}

// hangUp closes the connection once the request has been read, with no answer.
func hangUp(writer http.ResponseWriter, _ *http.Request) {
	connection, _, err := writer.(http.Hijacker).Hijack()
	if err == nil {
		_ = connection.Close()
	}
}

const (
	askPath = "/factories/shop/api/acts/ask"
	askBody = `{"question":"why?"}`
)

// checkNotKnown holds an answer to saying that it is not known whether shop
// took the act.
func checkNotKnown(t *testing.T, answer *httptest.ResponseRecorder) {
	t.Helper()
	var says struct {
		Error    string `json:"error"`
		NotKnown bool   `json:"not_known"`
	}
	if err := json.Unmarshal(answer.Body.Bytes(), &says); err != nil || answer.Code != http.StatusBadGateway || !says.NotKnown ||
		!strings.HasPrefix(says.Error, "It is not known whether shop took this. Its dashboard stopped answering before it replied. The error was: ") {
		t.Errorf("answer = %d %s, want 502 saying it is not known whether shop took it", answer.Code, answer.Body)
	}
}

func TestAnActTheFactoryMayHaveTakenIsNeverSentAgain(t *testing.T) {
	// The time limit runs out when the silent factory says on read that it has
	// read the act, and never by the clock.
	read := make(chan struct{}, 1)
	limit := func(ctx context.Context) (context.Context, context.CancelFunc) {
		ctx, end := context.WithCancelCause(ctx)
		go func() {
			select {
			case <-read:
				end(context.DeadlineExceeded)
			case <-ctx.Done():
			}
		}()
		return ctx, func() { end(nil) }
	}
	silent := func(_ http.ResponseWriter, request *http.Request) {
		read <- struct{}{}
		<-request.Context().Done()
	}
	for name, each := range map[string]struct {
		handle func(http.ResponseWriter, *http.Request)
		err    string
	}{
		"it closes the connection":            {hangUp, ""},
		"it answers nothing within the limit": {silent, context.DeadlineExceeded.Error()},
	} {
		t.Run(name, func(t *testing.T) {
			shop := newFactoryDashboard(t, "s", each.handle)
			factories := &stubFactories{answers: map[string][]stubAnswer{"shop": {serving(shop, "s")}}}
			server := forwardingServer(t, factories)
			server.forward.bound = limit
			answer := send(server, http.MethodPost, askPath, askBody, bearer)
			checkNotKnown(t, answer)
			if !strings.Contains(answer.Body.String(), each.err) {
				t.Errorf("answer = %s, want the error %q after the sentence", answer.Body, each.err)
			}
			if got := shop.requests(); len(got) != 1 || got[0].body != askBody {
				t.Errorf("the factory received %+v, want the act once", got)
			}
			// The address it held is dropped, so the next request asks for it.
			send(server, http.MethodPost, askPath, askBody, bearer)
			if factories.asks("shop") != 2 {
				t.Errorf("the address was asked %d times, want again for the next request", factories.asks("shop"))
			}
		})
	}

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		shop := newFactoryDashboard(t, "s", hangUp)
		server := forwardingServer(t, &stubFactories{answers: map[string][]stubAnswer{"shop": {serving(shop, "s")}}})
		answer := send(server, method, "/factories/shop/api/standing", "", bearer)
		if got := shop.requests(); len(got) != 2 || answer.Code != http.StatusBadGateway || strings.Contains(answer.Body.String(), "not_known") {
			t.Errorf("a %s whose connection was closed = %d %s after %d requests, want it sent twice and said not answering", method, answer.Code, answer.Body, len(got))
		}
	}
}

func TestAnActTheFactoryDidNothingWithIsSentAgainOnceAndJudgedTheSameWay(t *testing.T) {
	restarted := func() *factoryDashboard { return newFactoryDashboard(t, "before-restart", nil) }
	for name, first := range map[string]stubAnswer{"a stale secret": serving(restarted(), "stale"), "a port where nothing listens": deadAddress()} {
		shop := newFactoryDashboard(t, "s", nil)
		server := forwardingServer(t, &stubFactories{answers: map[string][]stubAnswer{"shop": {first, serving(shop, "s")}}})
		if answer := send(server, http.MethodPost, askPath, askBody, bearer); answer.Code != http.StatusTeapot {
			t.Errorf("an act after %s = %d %s, want the factory's answer", name, answer.Code, answer.Body)
		}
		if got := shop.requests(); len(got) != 1 || got[0].body != askBody {
			t.Errorf("after %s the right port received %+v, want the act once", name, got)
		}

		// The second try may be the one whose answer is lost.
		lost := newFactoryDashboard(t, "s", hangUp)
		server = forwardingServer(t, &stubFactories{answers: map[string][]stubAnswer{"shop": {first, serving(lost, "s")}}})
		checkNotKnown(t, send(server, http.MethodPost, askPath, askBody, bearer))
		if got := lost.requests(); len(got) != 1 {
			t.Errorf("after %s the act reached the factory %d times, want once", name, len(got))
		}
	}

	server := forwardingServer(t, &stubFactories{answers: map[string][]stubAnswer{"shop": {deadAddress(), deadAddress()}}})
	answer := send(server, http.MethodPost, askPath, askBody, bearer)
	if answer.Code != http.StatusBadGateway || !strings.Contains(answer.Body.String(), "not answering") || strings.Contains(answer.Body.String(), "not_known") {
		t.Errorf("an act with both ports closed = %d %s, want it said not answering, with nothing not known", answer.Code, answer.Body)
	}
}

func TestAnActReachesTheFactoryWithoutTheHeadersThatMakeGoSendItAgain(t *testing.T) {
	var got http.Header
	shop := newFactoryDashboard(t, "s", func(_ http.ResponseWriter, request *http.Request) { got = request.Header.Clone() })
	server := forwardingServer(t, &stubFactories{answers: map[string][]stubAnswer{"shop": {serving(shop, "s")}}})
	for _, name := range []string{"Idempotency-Key", "X-Idempotency-Key"} {
		answer := send(server, http.MethodPost, askPath, askBody, map[string]string{"Authorization": "Bearer " + testToken, name: "k", "X-Kept": "yes"})
		if answer.Code != http.StatusOK || got.Get("X-Kept") != "yes" || len(got.Values(name)) != 0 {
			t.Errorf("an act with %s = %d and reached the factory with %v, want it without that header", name, answer.Code, got)
		}
	}
}

func TestAFactoryWhoseDashboardIsNotAnsweringSaysSoWithTheError(t *testing.T) {
	shop := newFactoryDashboard(t, "the-real-secret", nil)
	factories := &stubFactories{answers: map[string][]stubAnswer{"shop": {serving(shop, "a-wrong-secret")}}}
	server := forwardingServer(t, factories)
	answer := send(server, http.MethodGet, "/factories/shop/backlog", "", bearer)
	if answer.Code != http.StatusBadGateway || !strings.Contains(answer.Body.String(), `<select id="menu">`) {
		t.Fatalf("a page = %d %s, want the one dashboard's own page in its place", answer.Code, answer.Body)
	}
	// A reading or an act from the factory's open page is refused as JSON,
	// in the shape its page script reads, with the not-answering words.
	for _, each := range []struct{ method, path string }{{http.MethodGet, "/factories/shop/api/standing"}, {http.MethodPost, "/factories/shop/api/acts/decide"}} {
		reading := send(server, each.method, each.path, `{}`, bearer)
		var refusal struct {
			Error string `json:"error"`
		}
		if reading.Code != http.StatusBadGateway || !strings.HasPrefix(reading.Header().Get("Content-Type"), "application/json") ||
			json.Unmarshal(reading.Body.Bytes(), &refusal) != nil ||
			!strings.Contains(refusal.Error, "shop: its dashboard is not answering: it refused the secret its own `yoyo dashboard address` gave") {
			t.Errorf("%s %s = %d %q %s, want JSON whose error says its dashboard is not answering, with the error", each.method, each.path, reading.Code, reading.Header().Get("Content-Type"), reading.Body)
		}
	}
	// A refused reading without a token is JSON too.
	if unsigned := send(server, http.MethodGet, "/factories/shop/api/standing", "", nil); unsigned.Code != http.StatusUnauthorized ||
		!strings.HasPrefix(unsigned.Header().Get("Content-Type"), "application/json") {
		t.Errorf("an unsigned reading = %d %q, want a JSON refusal", unsigned.Code, unsigned.Header().Get("Content-Type"))
	}
	view := viewOf(t, server, "/factories/shop/backlog")
	lines := strings.Join(view.Factory.Lines, " ")
	if !strings.Contains(lines, "shop: its dashboard is not answering: it refused the secret its own `yoyo dashboard address` gave") ||
		view.Factory.Command != StatusCommand || view.ThisPage != "shop: Working" {
		t.Errorf("shop's page = %+v, want it said its dashboard is not answering, with the error", view)
	}
}

func TestAFactoryThatCannotServeTheOneDashboardSaysSoAndNamesItsOwnDashboard(t *testing.T) {
	report := twoFactories()
	report.Factories = append(report.Factories, director.Factory{ID: "game", State: director.Idle, StateSays: "Idle", Why: "nothing is waiting", Directory: "/src/game"})
	factories := &stubFactories{answers: map[string][]stubAnswer{
		"shop": {{address: Address{Older: true}}},
		"game": {{address: Address{Serving: false, Why: `services.dashboard.serve is "own"`}}},
	}}
	server := testServer(t, func(context.Context) (director.Report, error) { return report, nil })
	server.Reach(factories)
	for id, says := range map[string]string{
		"shop": "shop: its build does not know `yoyo dashboard address`, so its pages cannot be shown here.",
		"game": `game: its dashboard is not serving the one dashboard: services.dashboard.serve is "own".`,
	} {
		answer := send(server, http.MethodGet, "/factories/"+id+"/", "", nil)
		if answer.Code != http.StatusBadGateway || !strings.Contains(answer.Body.String(), `<select id="menu">`) {
			t.Errorf("%s's page = %d, want the one dashboard's own page", id, answer.Code)
		}
		view := viewOf(t, server, "/factories/"+id+"/")
		if view.Factory.Lines[0] != says || view.Factory.Command != OwnDashboardCommand ||
			!strings.Contains(strings.Join(view.Factory.Lines, " "), "in /src/"+id) {
			t.Errorf("%s's page = %+v, want %q and `yoyo dashboard` in its checkout", id, view.Factory, says)
		}
		// Its menu entry still shows its state, from its status.
		found := false
		for _, entry := range view.Menu {
			found = found || strings.HasPrefix(entry.Label, id+": ")
		}
		if !found {
			t.Errorf("%s has no menu entry with its state: %+v", id, view.Menu)
		}
	}
	// A stopped factory keeps the director's words, and is not asked.
	view := viewOf(t, server, "/factories/blog/")
	if strings.Join(view.Factory.Lines, " ") != "blog is stopped: no supervisor is running for it." || factories.asks("blog") != 0 {
		t.Errorf("blog's page = %+v, asked %d times", view.Factory, factories.asks("blog"))
	}
}

func TestOneSlowFactoryHoldsUpNoOtherAndIsCutAtItsLimit(t *testing.T) {
	// slowFactory answers nothing until release is closed or the request
	// ends, and says on arrived when a request has reached it.
	slowFactory := func(arrived chan<- struct{}, release <-chan struct{}) *factoryDashboard {
		return newFactoryDashboard(t, "s", func(writer http.ResponseWriter, request *http.Request) {
			select {
			case arrived <- struct{}{}:
			default:
			}
			select {
			case <-release:
			case <-request.Context().Done():
			}
		})
	}

	// While blog's request is held at its factory, shop's is answered.
	arrived, release := make(chan struct{}, 1), make(chan struct{})
	slow, shop := slowFactory(arrived, release), newFactoryDashboard(t, "s", nil)
	server := forwardingServer(t, &stubFactories{answers: map[string][]stubAnswer{"blog": {serving(slow, "s")}, "shop": {serving(shop, "s")}}})
	done := make(chan int, 1)
	go func() { done <- send(server, http.MethodGet, "/factories/blog/api/standing", "", bearer).Code }()
	<-arrived
	if answer := send(server, http.MethodGet, "/factories/shop/api/standing", "", bearer); answer.Code != http.StatusTeapot {
		t.Errorf("shop beside a slow factory = %d, want its own answer", answer.Code)
	}
	select {
	case code := <-done:
		t.Fatalf("blog's request ended with %d before it was released, so shop was not answered beside it", code)
	default:
	}
	close(release)
	if code := <-done; code != http.StatusOK {
		t.Errorf("blog once released = %d, want its own answer", code)
	}

	// A factory that never answers is cut at the limit and said not answering.
	cutArrived, never := make(chan struct{}, 1), make(chan struct{})
	defer close(never)
	stuck := slowFactory(cutArrived, never)
	cut := forwardingServer(t, &stubFactories{answers: map[string][]stubAnswer{"blog": {serving(stuck, "s")}}})
	cut.forward.limit = 200 * time.Millisecond
	started := time.Now()
	answer := send(cut, http.MethodGet, "/factories/blog/api/standing", "", bearer)
	if took := time.Since(started); answer.Code != http.StatusBadGateway || !strings.Contains(answer.Body.String(), "not answering") || took > 20*time.Second {
		t.Errorf("a factory that never answers = %d %s after %s, want it cut at its limit and said not answering", answer.Code, answer.Body, took)
	}
}

func TestReachingAsksTheFactoryThroughTheDirectorsOneWay(t *testing.T) {
	var ran [][]string
	answers := map[string]string{}
	reader := director.Reader{Self: "/bin/yoyo", Run: func(_ context.Context, name string, args []string, dir string, _ time.Duration) ([]byte, error) {
		ran = append(ran, append([]string{name, dir}, args...))
		if args[0] == "project" {
			return []byte(`{"home":"/h","projects":[{"id":"shop","bound":true,"present":true,"configuration":"/c/shop.yaml","binding":{"repository":"/src/shop"}},{"id":"old","bound":true,"present":true,"configuration":"/c/old.yaml"}]}`), nil
		}
		if answer := answers["shop"]; strings.HasPrefix(answer, "error:") {
			return nil, errors.New(strings.TrimPrefix(answer, "error:"))
		}
		return []byte(answers["shop"]), nil
	}}
	reaching := Reaching{Reader: reader, Load: func(string) (director.Config, error) { return director.Config{LeaveOut: []string{"old"}}, nil }}

	answers["shop"] = `{"product":"shop","serving":true,"port":4567,"secret":"sh","build":"v1","ready":true}`
	address, err := reaching.Address(context.Background(), "shop")
	if err != nil || !address.Serving || address.Port != 4567 || address.Secret != "sh" || address.Build != "v1" {
		t.Fatalf("Address = %+v, %v", address, err)
	}
	last := strings.Join(ran[len(ran)-1], " ")
	if last != "/bin/yoyo /src/shop dashboard address --json --config /c/shop.yaml" {
		t.Errorf("ran %q, want the factory's own command from its checkout with its configuration", last)
	}
	answers["shop"] = "error:it exited with status 2: dashboard does not accept positional arguments"
	if address, err := reaching.Address(context.Background(), "shop"); err != nil || !address.Older {
		t.Errorf("an older build = %+v, %v, want it known as older", address, err)
	}
	if _, err := reaching.Address(context.Background(), "old"); !errors.Is(err, ErrNotCovered) {
		t.Errorf("a factory left out = %v, want ErrNotCovered", err)
	}
	if covered, err := reaching.Covers(context.Background(), "shop"); err != nil || !covered {
		t.Errorf("Covers(shop) = %v, %v", covered, err)
	}
}

// The address a factory routes on is the decoded one, so that is the one
// judged and the one forwarded, encoded again the standard way; an address
// that could read differently once decoded or cleaned is refused as a bad
// request with nothing forwarded, with a token or without one.
func TestTheDecodedAddressIsJudgedAndForwardedAndAmbiguousOnesAreRefused(t *testing.T) {
	shop := newFactoryDashboard(t, "s", nil)
	server := forwardingServer(t, &stubFactories{answers: map[string][]stubAnswer{"shop": {serving(shop, "s")}}})
	person := map[string]string{"Authorization": "Bearer " + personToken}

	// (a) An encoded spelling reaches the factory as the reading it names.
	if answer := send(server, http.MethodGet, "/factories/shop/%61pi/standing?since=week", "", person); answer.Code != http.StatusTeapot {
		t.Fatalf("an encoded reading with a token = %d %s", answer.Code, answer.Body)
	}
	if got := shop.requests(); len(got) != 1 || got[0].path != "/api/standing" || got[0].query != "since=week" {
		t.Fatalf("the factory received %+v, want /api/standing", got)
	}

	// (b) Each form that could read differently once decoded or cleaned.
	for _, path := range []string{
		"/factories/shop/%2Fapi/standing", "/factories/shop/api%2fstanding",
		"/factories/shop/%5Capi/standing", "/factories/shop/api%5cstanding",
		"/factories/shop/./api/standing", "/factories/shop/api/./standing",
		"/factories/shop/assets/../api/standing", "/factories/shop/..",
		"/factories/shop//api/standing", "/factories/shop/api//standing",
		"/factories/shop/api/%00standing",
	} {
		for name, headers := range map[string]map[string]string{"with a token": person, "without one": nil} {
			answer := send(server, http.MethodGet, path, "", headers)
			if answer.Code != http.StatusBadRequest || !strings.Contains(answer.Body.String(), "nothing was sent on") {
				t.Errorf("%s %s = %d %s, want it refused as a bad request", path, name, answer.Code, answer.Body)
			}
		}
	}
	if got := shop.requests(); len(got) != 1 {
		t.Errorf("the factory received %d requests, want none of the refused ones: %+v", len(got), got)
	}

	// (c) Every encoded spelling of each reading the factory guards is that
	// reading: refused without a token, and forwarded as it with one.
	for _, reading := range []string{"/api/standing", "/api/summary", "/api/throughput", "/api/spend", "/api/backlog", "/api/work-items", "/api/delivery", "/api/workflow",
		"/api/accomplishment", "/api/documents", "/api/documents/brief", "/api/session", "/api/items/yoyodyne-1", "/api/program-managers/pm"} {
		for _, spelling := range spellings(reading) {
			if answer := send(server, http.MethodGet, "/factories/shop"+spelling, "", nil); answer.Code != http.StatusUnauthorized {
				t.Errorf("%s without a token = %d, want it refused as the reading %s", spelling, answer.Code, reading)
			}
			before := len(shop.requests())
			send(server, http.MethodGet, "/factories/shop"+spelling, "", person)
			got := shop.requests()
			if len(got) != before+1 || got[len(got)-1].path != reading {
				t.Errorf("%s with a token reached the factory as %+v, want %s", spelling, got[len(got)-1], reading)
			}
		}
	}
}

// spellings is an address as written, with each of its letters encoded in
// turn, upper and lower case, and with all of them encoded.
func spellings(address string) []string {
	out := []string{address}
	all := ""
	for index, r := range address {
		if r == '/' {
			all += "/"
			continue
		}
		upper, lower := fmt.Sprintf("%%%02X", r), fmt.Sprintf("%%%02x", r)
		all += upper
		out = append(out, address[:index]+upper+address[index+1:], address[:index]+lower+address[index+1:])
	}
	return append(out, all)
}
