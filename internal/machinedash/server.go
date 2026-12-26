package machinedash

// The one dashboard's server holds to every rule under Web security in the
// dashboard design (docs/designs/dashboard-design.md), as a factory's
// dashboard does (internal/dashboard/server.go):
//
//   - it listens only on a loopback address, refused by name otherwise;
//   - every request that reads state carries the token, in the Authorization
//     header only, compared in constant time;
//   - Host and Origin must name the bound address or localhost on the bound
//     port;
//   - every response carries a content security policy that allows only this
//     origin's own script and style;
//   - nothing from a factory reaches the page as markup: the page's shell is
//     static, and its script writes what /api/view answers as text;
//   - any failure refuses the whole answer, carrying nothing of any factory.
//
// What is served without the token is the page's shell, its script and its
// style, static text with nothing of any factory in it, which a browser needs
// before it can present the token at all. Under /factories/<name>/ the same
// holds of what is forwarded without it (forward.go): only a page's shell or
// asset, which the factory's dashboard serves on its own port to anyone;
// every reading and every act there needs the one dashboard's token, the
// shared one or a person's own (people.go).

import (
	"context"
	"crypto/subtle"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
)

//go:embed assets
var assets embed.FS

// DefaultPort is the port the one dashboard listens on unless told another.
const DefaultPort = 8760

// DefaultBind is the loopback address it listens on.
const DefaultBind = "127.0.0.1"

// ViewPath is the one reading the page asks for.
const ViewPath = "/api/view"

const policy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

const shutdownGrace = 5 * time.Second

// Read is one reading of every factory the director covers, as
// `yoyo director status --json` reads them.
type Read func(ctx context.Context) (director.Report, error)

// ReadDocuments is one reading of every covered factory's document tree, as
// `yoyo director documents --json` reads them.
type ReadDocuments func(ctx context.Context) (director.DocumentsReport, error)

// Server is the one dashboard.
type Server struct {
	read      Read
	documents ReadDocuments
	token     string
	zone      *time.Location
	// people is every person bound to a token of their own, replaced whole
	// whenever dashboard.people is read again (FollowPeople), and forward what
	// reaches each factory's dashboard, fixed before Serve.
	peopleLock sync.RWMutex
	people     []Person
	forward    *forwarder

	listener net.Listener
	hosts    map[string]bool
	origins  map[string]bool

	// base is what a reading runs under, so a page closed while its reading
	// is under way does not cancel the reading another page shares.
	base context.Context
	// now is the clock a reading's end and when it falls due are told by.
	now func() time.Time

	statuses shared[director.Report]
	trees    shared[director.DocumentsReport]
}

// shared is the latest reading of one kind, held with the time it ended and
// answered to every request until it falls due (docs/designs/one-dashboard.md,
// section 7), and the reading under way once it has, joined by every request
// that arrives while it runs. Nothing is held before the first reading ends.
type shared[T any] struct {
	// again is how long after a reading ended it falls due, judged from what
	// it found and from what the reading held before it found (nil where there
	// was none, or it failed).
	again   func(before *T, value T, err error) time.Duration
	lock    sync.Mutex
	current *reading[T]
	held    *reading[T]
}

type reading[T any] struct {
	done  chan struct{}
	value T
	err   error
	ended time.Time
	// due is when the reading falls due, set as it ends.
	due time.Time
}

// statusAgain is when a held status reading falls due: ReadAgainAfter where
// the reading failed, or where it first finds a factory out of Working or Idle
// (director.FirstSeenOut), so a stop shows about a minute after it is first
// seen, as the watch tells it; ReadEvery otherwise, a factory that stays
// stopped included. Both times and the rule are the director's own, so the one
// dashboard reads a factory no more often than the watch does.
func statusAgain(before *director.Report, report director.Report, err error) time.Duration {
	if err != nil {
		return director.ReadAgainAfter
	}
	seen := map[string]director.State{}
	if before != nil {
		for _, factory := range before.Factories {
			seen[factory.ID] = factory.State
		}
	}
	for _, factory := range report.Factories {
		if director.FirstSeenOut(seen[factory.ID], factory.State) {
			return director.ReadAgainAfter
		}
	}
	return director.ReadEvery
}

// treesAgain is when held trees fall due: ReadEvery after they ended,
// whatever they found, because each reading runs every factory's tree command.
func treesAgain(*director.DocumentsReport, director.DocumentsReport, error) time.Duration {
	return director.ReadEvery
}

// join answers the held reading, and when it ended, while it is not due. Otherwise it joins the
// reading under way, or starts one under base, and waits for it or for ctx to
// end. The reading runs under the server's lifetime and the director's own
// time limits, so a page closed while it is under way does not cancel the
// reading another page shares, and what it finds is held all the same.
func (s *shared[T]) join(ctx, base context.Context, now func() time.Time, read func(context.Context) (T, error)) (T, time.Time, error) {
	s.lock.Lock()
	if held := s.held; held != nil && s.current == nil && now().Before(held.due) {
		s.lock.Unlock()
		return held.value, held.ended, held.err
	}
	current := s.current
	if current == nil {
		current = &reading[T]{done: make(chan struct{})}
		s.current = current
		go func() {
			value, err := read(base)
			ended := now()
			s.lock.Lock()
			var before *T
			if s.held != nil && s.held.err == nil {
				before = &s.held.value
			}
			current.value, current.err, current.ended = value, err, ended
			current.due = ended.Add(s.again(before, value, err))
			s.current, s.held = nil, current
			s.lock.Unlock()
			close(current.done)
		}()
	}
	s.lock.Unlock()
	select {
	case <-current.done:
		return current.value, current.ended, current.err
	case <-ctx.Done():
		var none T
		return none, time.Time{}, ctx.Err()
	}
}

// New is a server that reads the factories with read and their document trees
// with documents, accepts token, and shows times in zone.
func New(read Read, documents ReadDocuments, token string, zone *time.Location) (*Server, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("the one dashboard needs a token")
	}
	if read == nil || documents == nil {
		return nil, errors.New("the one dashboard needs both its readings")
	}
	if zone == nil {
		zone = time.Local
	}
	return &Server{read: read, documents: documents, token: token, zone: zone, base: context.Background(), now: time.Now,
		statuses: shared[director.Report]{again: statusAgain},
		trees:    shared[director.DocumentsReport]{again: treesAgain},
	}, nil
}

// BindPeople replaces, whole, who has a token of their own. It may be called
// while the server serves; the next request is checked against the new set.
func (s *Server) BindPeople(people []Person) {
	bound := append([]Person(nil), people...)
	s.peopleLock.Lock()
	s.people = bound
	s.peopleLock.Unlock()
}

// boundPeople is who has a token of their own now.
func (s *Server) boundPeople() []Person {
	s.peopleLock.RLock()
	defer s.peopleLock.RUnlock()
	return s.people
}

// Reach fixes how each factory's dashboard is found. It is called before
// Serve; without it no factory's pages are forwarded.
func (s *Server) Reach(factories Factories) { s.forward = newForwarder(factories) }

// LoopbackBind refuses an address that is not on this machine's loopback.
func LoopbackBind(bind string) error {
	ip := net.ParseIP(strings.TrimSpace(bind))
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("%q is not a loopback address, and the one dashboard listens only on this machine", bind)
	}
	return nil
}

// Listen binds the loopback address on the port, or on one the operating
// system chooses where the port is zero, and answers the address a browser is
// pointed at, which carries no token.
func (s *Server) Listen(bind string, port int) (string, error) {
	if port < 0 || port > 65535 {
		return "", fmt.Errorf("one dashboard: port %d is not a port", port)
	}
	if err := LoopbackBind(bind); err != nil {
		return "", fmt.Errorf("one dashboard: %w", err)
	}
	network := "tcp4"
	if ip := net.ParseIP(bind); ip.To4() == nil {
		network = "tcp6"
	}
	listener, err := net.Listen(network, net.JoinHostPort(bind, strconv.Itoa(port)))
	if err != nil {
		return "", fmt.Errorf("one dashboard: listen on %s: %w", net.JoinHostPort(bind, strconv.Itoa(port)), err)
	}
	s.listener = listener
	address := listener.Addr().(*net.TCPAddr)
	s.bound(address.IP.String(), address.Port)
	return "http://" + listener.Addr().String() + "/", nil
}

// bound fixes the Host and Origin values that name this server: the address
// itself and localhost, on the port.
func (s *Server) bound(host string, port int) {
	s.hosts, s.origins = map[string]bool{}, map[string]bool{}
	for _, name := range []string{host, "localhost"} {
		address := strings.ToLower(net.JoinHostPort(name, strconv.Itoa(port)))
		s.hosts[address] = true
		s.origins["http://"+address] = true
	}
}

// Serve answers requests until the context ends.
func (s *Server) Serve(ctx context.Context) error {
	if s.listener == nil {
		return errors.New("one dashboard: Serve before Listen")
	}
	s.base = ctx
	server := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	stopped := make(chan error, 1)
	go func() { stopped <- server.Serve(s.listener) }()
	select {
	case err := <-stopped:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		grace, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		return server.Shutdown(grace)
	}
}

// Handler is every route, behind the checks every request passes first.
func (s *Server) Handler() http.Handler { return http.HandlerFunc(s.serve) }

func (s *Server) serve(writer http.ResponseWriter, request *http.Request) {
	header := writer.Header()
	header.Set("Content-Security-Policy", policy)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cache-Control", "no-store")
	if !s.hosts[strings.ToLower(request.Host)] {
		refuse(writer, request, http.StatusForbidden, "the one dashboard answers only to the address it was started on")
		return
	}
	if origin := request.Header.Get("Origin"); origin != "" && !s.origins[strings.ToLower(origin)] {
		refuse(writer, request, http.StatusForbidden, "the one dashboard refuses requests from any other origin")
		return
	}
	path := request.URL.Path
	if strings.HasPrefix(path, FactoriesPrefix) {
		s.serveFactory(writer, request)
		return
	}
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		refuse(writer, request, http.StatusMethodNotAllowed, "the one dashboard only reads; a factory's acts are sent on to that factory")
		return
	}
	switch {
	case path == ViewPath:
		if _, signed := s.signIn(request); !signed {
			refuse(writer, request, http.StatusUnauthorized, "the one dashboard requires its token, as a bearer token")
			return
		}
		s.serveView(writer, request)
	case path == "/assets/machinedash.js":
		serveAsset(writer, "assets/machinedash.js", "text/javascript; charset=utf-8")
	case path == "/assets/machinedash.css":
		serveAsset(writer, "assets/machinedash.css", "text/css; charset=utf-8")
	default:
		if _, err := ParsePage(path); err != nil {
			refuse(writer, request, http.StatusNotFound, ErrNoPage.Error())
			return
		}
		serveAsset(writer, "assets/page.html", "text/html; charset=utf-8")
	}
}

// signIn says whether the request carries the shared token or a person's own,
// in the Authorization header only, and whose: the person's name, or empty for
// the shared token. Every token is compared, each in constant time, so how
// long it takes says nothing of which one matched.
func (s *Server) signIn(request *http.Request) (string, bool) {
	candidate, found := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
	if !found {
		return "", false
	}
	presented := []byte(strings.TrimSpace(candidate))
	signed := subtle.ConstantTimeCompare(presented, []byte(s.token)) == 1
	person := ""
	for _, each := range s.boundPeople() {
		if subtle.ConstantTimeCompare(presented, []byte(each.token)) == 1 {
			person, signed = each.Name, true
		}
	}
	return person, signed
}

func (s *Server) serveView(writer http.ResponseWriter, request *http.Request) {
	page := request.URL.Query().Get("page")
	parsed, err := ParsePage(page)
	if err != nil {
		refuse(writer, request, http.StatusNotFound, ErrNoPage.Error())
		return
	}
	var documents director.DocumentsReport
	var documentsErr error
	var documentsEnded time.Time
	var both sync.WaitGroup
	if parsed.Trees {
		// The trees are read beside the status the menu needs, not after it.
		both.Add(1)
		go func() {
			defer both.Done()
			documents, documentsEnded, documentsErr = s.trees.join(request.Context(), s.base, s.now, s.documents)
		}()
	}
	report, ended, err := s.statuses.join(request.Context(), s.base, s.now, s.read)
	both.Wait()
	if err != nil {
		refuse(writer, request, http.StatusBadGateway, "the factories could not be read"+s.at(ended)+": "+err.Error())
		return
	}
	if documentsErr != nil {
		refuse(writer, request, http.StatusBadGateway, "the document trees could not be read"+s.at(documentsEnded)+": "+documentsErr.Error())
		return
	}
	var view View
	if parsed.Trees {
		view = BuildTrees(report, documents, s.zone)
	} else {
		view, err = Build(report, page, s.zone)
	}
	if err == nil && parsed.Factory != "" {
		s.unserved(request.Context(), report, parsed, &view)
	}
	if errors.Is(err, ErrNotCovered) || errors.Is(err, ErrNoPage) {
		refuse(writer, request, http.StatusNotFound, err.Error())
		return
	}
	if err != nil {
		refuse(writer, request, http.StatusInternalServerError, err.Error())
		return
	}
	body, err := json.Marshal(view)
	if err != nil {
		refuse(writer, request, http.StatusInternalServerError, "the page could not be written")
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(body)
}

// at is when a failed reading ended, in words, so a page answered from a
// held failure says when it happened; empty where the request ended first.
func (s *Server) at(ended time.Time) string {
	if ended.IsZero() {
		return ""
	}
	return " at " + ended.In(s.zone).Format(timeLayout)
}

func serveAsset(writer http.ResponseWriter, name, contentType string) {
	content, err := assets.ReadFile(name)
	if err != nil {
		http.Error(writer, "nothing is served at that address", http.StatusNotFound)
		return
	}
	writer.Header().Set("Content-Type", contentType)
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(content)
}

// refuse is every refusal: JSON at an API address, plain text otherwise. It
// reflects nothing from the request.
func refuse(writer http.ResponseWriter, request *http.Request, status int, reason string) {
	if readsJSON(request) {
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.WriteHeader(status)
		_ = json.NewEncoder(writer).Encode(map[string]string{"error": reason})
		return
	}
	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
	writer.WriteHeader(status)
	_, _ = fmt.Fprintln(writer, reason)
}

// readsJSON is a request whose page reads its answer as JSON: one of the one
// dashboard's own readings, or a factory's reading or act forwarded under
// /factories/<name>/, so a refusal there reaches the factory's page script with
// its reason in the {"error": ...} shape that script reads.
func readsJSON(request *http.Request) bool {
	path := request.URL.Path
	if strings.HasPrefix(path, "/api/") {
		return true
	}
	rest, found := strings.CutPrefix(path, FactoriesPrefix)
	if !found {
		return false
	}
	_, rest, _ = strings.Cut(rest, "/")
	return strings.HasPrefix(rest, "api/") || request.Method == http.MethodPost
}
