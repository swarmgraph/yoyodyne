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
// before it can present the token at all.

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

// Server is the one dashboard.
type Server struct {
	read  Read
	token string
	zone  *time.Location

	listener net.Listener
	hosts    map[string]bool
	origins  map[string]bool

	// base is what a reading runs under, so a page closed while its reading
	// is under way does not cancel the reading another page shares.
	base context.Context

	flight   sync.Mutex
	inFlight *reading
}

// reading is one reading under way, shared by every request that arrives
// while it is, and dropped once it is answered: nothing is kept.
type reading struct {
	done   chan struct{}
	report director.Report
	err    error
}

// New is a server that reads with read, accepts token, and shows times in
// zone.
func New(read Read, token string, zone *time.Location) (*Server, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("the one dashboard needs a token")
	}
	if zone == nil {
		zone = time.Local
	}
	return &Server{read: read, token: token, zone: zone, base: context.Background()}, nil
}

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
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		refuse(writer, request, http.StatusMethodNotAllowed, "the one dashboard only reads")
		return
	}
	path := request.URL.Path
	switch {
	case path == ViewPath:
		if !s.presented(request) {
			refuse(writer, request, http.StatusUnauthorized, "the one dashboard requires its token, as a bearer token")
			return
		}
		s.serveView(writer, request)
	case path == "/assets/machinedash.js":
		serveAsset(writer, "assets/machinedash.js", "text/javascript; charset=utf-8")
	case path == "/assets/machinedash.css":
		serveAsset(writer, "assets/machinedash.css", "text/css; charset=utf-8")
	default:
		if _, err := PageFactory(path); err != nil {
			refuse(writer, request, http.StatusNotFound, ErrNoPage.Error())
			return
		}
		serveAsset(writer, "assets/page.html", "text/html; charset=utf-8")
	}
}

// presented compares the bearer token in constant time.
func (s *Server) presented(request *http.Request) bool {
	candidate, found := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
	return found && subtle.ConstantTimeCompare([]byte(strings.TrimSpace(candidate)), []byte(s.token)) == 1
}

func (s *Server) serveView(writer http.ResponseWriter, request *http.Request) {
	page := request.URL.Query().Get("page")
	if _, err := PageFactory(page); err != nil {
		refuse(writer, request, http.StatusNotFound, ErrNoPage.Error())
		return
	}
	report, err := s.reading(request.Context())
	if err != nil {
		refuse(writer, request, http.StatusBadGateway, "the factories could not be read: "+err.Error())
		return
	}
	view, err := Build(report, page, s.zone)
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

// reading joins the reading under way, or starts one, and waits for it or for
// the request to end. The reading itself runs under the server's lifetime and
// the director's own time limits, and is dropped once answered.
func (s *Server) reading(ctx context.Context) (director.Report, error) {
	s.flight.Lock()
	current := s.inFlight
	if current == nil {
		current = &reading{done: make(chan struct{})}
		s.inFlight = current
		go func() {
			current.report, current.err = s.read(s.base)
			s.flight.Lock()
			s.inFlight = nil
			s.flight.Unlock()
			close(current.done)
		}()
	}
	s.flight.Unlock()
	select {
	case <-current.done:
		return current.report, current.err
	case <-ctx.Done():
		return director.Report{}, ctx.Err()
	}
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
	if strings.HasPrefix(request.URL.Path, "/api/") {
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.WriteHeader(status)
		_ = json.NewEncoder(writer).Encode(map[string]string{"error": reason})
		return
	}
	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
	writer.WriteHeader(status)
	_, _ = fmt.Fprintln(writer, reason)
}
