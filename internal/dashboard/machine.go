package dashboard

// Serving the one dashboard (docs/designs/one-dashboard.md, sections 2 and 3).
//
// A factory's dashboard set to serve the one dashboard listens on a second
// loopback port the operating system chooses, which no browser is told. It
// answers there only a request carrying, as its bearer token, the secret this
// process made as it started; the secret is published beside the token in
// the dashboard's folder under the services folder, which no session the
// harness starts can read, and `yoyo dashboard address` hands it to the one
// dashboard. A restart makes a new secret, so the one an earlier start made
// opens nothing.
//
// Behind the secret, the port serves exactly the routes the dashboard's own
// port serves, at the same paths: the one dashboard takes /factories/<name>
// off the front of an address before passing it on. Who acts is not the
// secret, which is the one dashboard's and resolves to nobody, but the person
// named in PersonHeader, which only the one dashboard's forwarding sets and
// which is believed only on a request that carried the secret. That name is
// checked against this factory's own operators settings and grants, as a
// person's own token is on the dashboard's own port; a name this factory does
// not know acts on nothing, and a request with no name reads and acts on
// nothing either. An act carries in its context who took it and that it came
// through the one dashboard (ActingFrom), so whatever carries it out records
// that on the factory's own records.
//
// The Host header is held to the port's own loopback address, and a request
// carrying an Origin header is refused, as the readiness port refuses one: no
// page is ever served from this port's address, so an Origin here is a page
// elsewhere scripting at it. The one dashboard checks the browser's Origin
// against its own address and leaves it off what it forwards.

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/config"
)

// PersonHeader names the person whose own token the one dashboard accepted.
// Only the one dashboard's forwarding sets it, and a factory's dashboard
// believes it only beside the secret, on the port it serves the one dashboard
// on; on its own port it is ignored.
const PersonHeader = "X-Yoyodyne-Person"

// ThroughMachine is how an act taken through the one dashboard is said to
// have come in, on the factory's own records.
const ThroughMachine = "the one dashboard"

// machineUnboundReason is what a request through the one dashboard carrying no
// person's name is told it cannot do, as unboundReason tells the dashboard's own
// page: the one dashboard sends no name for its shared token, which reads and
// acts on nothing.
func machineUnboundReason(act string) string {
	return "This request came through the one dashboard with no person's name on it, which happens when the one dashboard was signed in to with its shared token. That token can read everything but cannot " + act + ". That needs your own token: sign in to the one dashboard with it."
}

// Acting is who took an act and how it reached this factory: the person, the
// namespace they were known by, and whether it came through the one dashboard.
type Acting struct {
	Person         string
	Namespace      config.Namespace
	ThroughMachine bool
}

// Via is where the act came in, in words a record keeps.
func (a Acting) Via() string {
	if a.ThroughMachine {
		return ThroughMachine
	}
	return "the dashboard"
}

type actingKey struct{}

// ActingFrom is who took the act a request carries, as the server put it in
// the request's context before handing the act on.
func ActingFrom(ctx context.Context) (Acting, bool) {
	acting, ok := ctx.Value(actingKey{}).(Acting)
	return acting, ok
}

// WithActing puts who took an act into a context, as the server does before it
// hands an act on; the code that carries acts out is tested with it.
func WithActing(ctx context.Context, acting Acting) context.Context {
	return context.WithValue(ctx, actingKey{}, acting)
}

// ListenMachine binds the port the dashboard serves the one dashboard on, on
// 127.0.0.1 at a port the operating system chooses, and makes the secret a
// request there has to carry. It is called before Serve, once.
func (s *Server) ListenMachine() (int, string, error) {
	secret, err := NewToken()
	if err != nil {
		return 0, "", fmt.Errorf("dashboard: make the one dashboard's secret: %w", err)
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return 0, "", fmt.Errorf("dashboard: bind the port for the one dashboard: %w", err)
	}
	s.machineOn(listener, secret)
	return s.MachinePort(), secret, nil
}

// machineOn fixes the listener and secret, and the Host values that name the
// port. It is what a test calls with a listener of its own.
func (s *Server) machineOn(listener net.Listener, secret string) {
	s.machineListener = listener
	s.machineSecret = secret
	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	s.machineHosts = map[string]bool{"127.0.0.1:" + port: true, "localhost:" + port: true}
}

// MachinePort is the port the dashboard serves the one dashboard on, and zero
// where it serves none.
func (s *Server) MachinePort() int {
	if s.machineListener == nil {
		return 0
	}
	return s.machineListener.Addr().(*net.TCPAddr).Port
}

// KnowOperators replaces who a name the one dashboard forwards may resolve
// to: every person in this factory's operators settings, with their grants.
// It is the configuration's operators mapping, re-read while the server runs,
// so a person taken out of it is refused from the next request on.
func (s *Server) KnowOperators(people []Person) {
	s.access.Lock()
	defer s.access.Unlock()
	s.operators = make(map[string]Person, len(people))
	for _, person := range people {
		s.operators[person.Name] = Person{Name: person.Name, Grants: append([]config.Grant(nil), person.Grants...)}
	}
}

// machinePresented reports whether a request carries the secret.
func (s *Server) machinePresented(request *http.Request) bool {
	candidate, found := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
	return found && sharedToken(strings.TrimSpace(candidate), s.machineSecret)
}

// forwardedPerson is the person a request through the one dashboard names,
// and, where it names somebody this factory does not know, the refusal any
// act from them gets.
func (s *Server) forwardedPerson(request *http.Request) (*Person, func(act string) string) {
	name := strings.TrimSpace(request.Header.Get(PersonHeader))
	if name == "" {
		return nil, machineUnboundReason
	}
	s.access.RLock()
	defer s.access.RUnlock()
	if person, known := s.operators[name]; known {
		return &person, nil
	}
	return nil, func(string) string {
		return "The person the one dashboard names on this request is not among this factory's operators, so nothing they ask for here is done. A person acts in a factory only where its configuration names them under operators, with the grant the decision needs."
	}
}

// serveMachine is every request on the port the dashboard serves the one
// dashboard on: the same headers as every response, the port's own Host, and
// the secret before anything else is looked at.
func (s *Server) serveMachine(writer http.ResponseWriter, request *http.Request) {
	setResponseHeaders(writer)
	if !s.machineHosts[strings.ToLower(request.Host)] {
		refuse(writer, request, http.StatusForbidden, "this dashboard answers only to the address it was started on")
		return
	}
	if request.Header.Get("Origin") != "" {
		refuse(writer, request, http.StatusForbidden, "the port for the one dashboard answers no page; the one dashboard checks the browser's origin and leaves it off what it forwards")
		return
	}
	if !s.machinePresented(request) {
		refuse(writer, request, http.StatusUnauthorized, "this port answers only the one dashboard, with the secret this dashboard made when it started")
		return
	}
	if !s.allowedMethod(writer, request) {
		return
	}
	person, unbound := s.forwardedPerson(request)
	s.route(writer, request, func(*http.Request) (*Person, bool) { return person, true }, unbound, true)
}
