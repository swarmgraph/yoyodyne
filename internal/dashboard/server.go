// Package dashboard serves the read model over HTTP, to a browser on this
// machine and to nothing else.
//
// It is the repository's first web service, and the dashboard design
// (docs/designs/dashboard-design.md, under "Web security") establishes the
// conventions it holds to here, so that the next web
// surface starts from them rather than rediscovering each one:
//
//   - It binds loopback only — the configured services.dashboard.bind where
//     that is a loopback address, and a refusal where it is not — and loopback
//     alone is not trusted: every request
//     for the read model carries a bearer token — one the process generated at
//     start and printed once, or one read from the store the configuration
//     names and never printed — in the Authorization header and never in a URL, where
//     it would reach a browser history, a referrer, and every log a proxy
//     keeps. It is never in a cookie either: a cookie on 127.0.0.1 is sent to
//     every other service on every other port of 127.0.0.1, so a cookie would
//     hand the credential to whatever else the operator's browser visits on
//     this machine. The page keeps it in the browser's local storage, which
//     is scoped to this origin, port included, and shared by its tabs and
//     windows.
//   - The Host and Origin headers are validated against the address it bound,
//     and the names services.dashboard.allowed_hosts adds for a dashboard the
//     supervisor starts, and anything else is refused. A page on some other origin that scripts a
//     request at this port is refused on the Origin; a DNS name a browser is
//     pointed at that resolves here is refused on the Host.
//   - Every response carries a content-security policy that allows nothing but
//     this origin's own script and style, so nothing is loaded from a CDN and no
//     inline script runs — including one that reached the page through a value
//     that was not escaped.
//   - Every value that reaches HTML goes through html/template, so a product id
//     renders as text; everything the read model says reaches the page through
//     JSON and is written by the page's script as text.
//   - Every failure fails closed. A missing or wrong token, a foreign Host, a
//     foreign Origin, a polled reading no build has ever produced, and a work
//     item or report that cannot be read each produce a refusal that carries
//     no part of the read model, never a page with a quarter of the answer on
//     it. A polled reading whose later build failed is served whole as the
//     last good one, with the failure beside its age.
//
// What is served without a token is each page's shell, at the addresses
// internal/dashboard/pages lists for this dashboard and the one dashboard
// alike, and their own script and
// style — the chart library both pages draw with, and the Markdown library
// the page for one document formats with, included where the build carries
// them (chartlib.go, markdownlib.go): static
// text compiled into the binary, with nothing of the read model in it, which
// is what a browser needs before it can present a token at all.
// Everything that reads state is behind the token: the standing, the owner
// summary at /api/summary, the throughput, the spend, the delivery measures at
// /api/delivery, which is what the delivery page charts, what the spend accomplished at /api/accomplishment, one work item
// at a time at /api/items/<id>, which is
// what the page opens a card from, and one program manager instance's lane
// report at a time at /api/program-managers/<agent>, and every work item the
// tracker holds, open and closed, at /api/backlog, which is what the backlog
// page charts, and every work item with the one state it is in at
// /api/work-items, which is what the main page lists as work items, and every document that covers code and where it stands
// against the target branch at /api/documents, which is what the Design
// Documents page lists, and one document's text at /api/documents/<id>, which
// is what the page for one document shows, and a search of every document's
// title and text at /api/document-search, which that page's search asks, which of
// them the pages' filter shows at /api/document-filter, and what changed
// in one document at /api/document-changes, which that page's Changes view
// asks, with what became of each edit in it at
// /api/documents/<id>/change-outcomes, what a change to one passage would affect at
// /api/documents/<id>/impact, which that page's editor and impact panel ask,
// what became of each edit to one passage at
// /api/documents/<id>/outcomes, which that page's outcome panel asks,
// and the work that carries out one passage at
// /api/documents/<id>/delivery, which that page's delivery panel asks, and,
// with no passage, its Conflicts view, and whether one passage has been
// checked at /api/documents/<id>/verification, which that page's verification
// panel asks.
// The picture of the workflow is at /api/workflow, which the Workflow page
// draws from.
// The page never reads the tracker; the card and the backlog are
// the read model's projections of it, served here like the rest.
//
// Who it accepts can change while it runs: the people bound to their own
// tokens, the stored shared token, and the allowed hosts are replaced whole by
// the process that started it, which re-reads them (internal/cli, the
// dashboard's access), and every request is checked against the set as it
// stands when the request arrives. The address and port it listens on are
// fixed for its life; a new one is a new dashboard.
//
// It is a projection, never an engine: it owns no workflow, conversation,
// provider, or configuration state. The one thing it takes besides reads is
// the operator's own approve, decline, answer, and ask on what waits on his decision,
// at /api/acts/decide and /api/acts/ask, from a session holding a person's own
// token rather than the shared one; acts.go says how, and every act is carried
// out by the same code the command-line verb runs. What it holds is the tokens
// and the latest snapshot of each polled reading, in memory, for exactly as
// long as the process runs. Restarting it changes nothing about the harness
// and loses no history, because the history is in the durable records it
// reads.
package dashboard

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/dashboard/pages"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/workflow/drawing"
)

//go:embed assets
var assets embed.FS

// shell is the page, parsed once. Every value the template is handed is escaped
// by the package on the way into HTML, which is the whole reason the page is a
// template rather than a string.
var shell = template.Must(template.ParseFS(assets, "assets/shell.html"))

// backlogShell is the backlog page, parsed once and escaped the same way.
var backlogShell = template.Must(template.ParseFS(assets, "assets/backlog.html"))

// deliveryShell is the delivery page, parsed once and escaped the same way.
var deliveryShell = template.Must(template.ParseFS(assets, "assets/delivery.html"))

// documentsShell is the Design Documents page, parsed once and escaped the
// same way.
var documentsShell = template.Must(template.ParseFS(assets, "assets/documents.html"))

// documentShell is the page for one document, parsed once and escaped the
// same way.
var documentShell = template.Must(template.ParseFS(assets, "assets/document.html"))

// workflowShell is the Workflow page, parsed once and escaped the same way.
var workflowShell = template.Must(template.ParseFS(assets, "assets/workflow.html"))

// workflowPath is where the Workflow page's reading is served.
const workflowPath = "/api/workflow"

// tokenBytes is the entropy behind one token. Thirty-two bytes is more than any
// guess on a loopback port could ever cover, and it renders as sixty-four hex
// characters, which is short enough to paste.
const tokenBytes = 32

// AccessEvery is how often a running dashboard re-reads who it accepts: the
// people bound to their own tokens, its own stored token, and the allowed
// hosts. Each re-read is a configuration load and one store read per bound
// person, which is cheap; ten seconds is the page's own polling interval, so a
// person whose token was just stored is accepted by the time the page asks
// again.
const AccessEvery = 10 * time.Second

// shutdownGrace bounds how long a stop waits for requests in flight. A reading
// is bounded by the tracker timeout, so anything still open past this is stuck
// rather than working.
const shutdownGrace = 5 * time.Second

// policy is the content-security policy every response carries, refusals
// included. Nothing is allowed from anywhere but this origin, and inline script
// and style are not allowed at all: a script that reaches the page through an
// unescaped value has nowhere to run.
const policy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

// Reader is the read model as the server is handed it. It is an interface so
// the security conventions can be driven without a state directory, which is
// the only way a refusal nobody may weaken gets a test that holds it.
//
// A reading whose source cannot be read is returned as an error, never as an
// empty reading with the reason inside it: the error is what keeps the last
// good one on the page. A problem said inside a reading is for figures that are
// there and incomplete.
type Reader interface {
	// Standing reads the read model. An error is a refusal of the whole answer,
	// never a partial one: what the read model could answer with a source missing
	// it says inside the Standing, line by line.
	Standing(ctx context.Context) (readmodel.Standing, error)
	// Throughput reads what landed over the model's two windows. It is a second
	// reading rather than part of the first because it reads every recorded run
	// rather than the ones in flight. The same rule holds: an error refuses the
	// whole answer, and a run record that would not read is named inside it.
	Throughput(ctx context.Context) (readmodel.Throughput, error)
	// Spend reads what the harness spent over the last twenty-four hours and
	// the last seven local days, and what each of the last thirty days cost. It
	// is a reading of its own because it prices every event log the month
	// holds, which is seconds of work the page asks for once a minute rather
	// than once every ten seconds. The same rule holds.
	Spend(ctx context.Context) (readmodel.Spend, error)
	// Delivery reads the factory's delivery measures, day by day and week by
	// week in the zone the reading names, for the delivery page. It is a reading of its own
	// because it reads every run's event log and the whole tracker; the page
	// asks for it once a minute. The same rule holds.
	Delivery(ctx context.Context) (readmodel.Delivery, error)
	// Accomplishment reads what the spend of the current week and the three
	// before it accomplished: each role's passes by what they led to, each
	// review by whether it prevented a defect, and each completed item's full
	// cost. It is a reading of its own because it reads the whole spend log and
	// every conversation's tracker actions; the page asks for it every fifteen
	// minutes. The same rule holds.
	Accomplishment(ctx context.Context) (readmodel.Accomplishment, error)
	// WorkItem reads one work item whole — the tracker's fields and the run the
	// harness last made for it — for the card the page opens on an item. It is
	// asked for one item at a time, when a card is opened, because it costs a
	// tracker command. An error refuses the whole answer: one that is
	// readmodel.ErrNoSuchWorkItem is the tracker holding nothing under the id,
	// and any other is the item not being readable.
	WorkItem(ctx context.Context, id string) (readmodel.WorkItem, error)
	// ProgramManagerReport reads one program manager instance — the instance as
	// the standing carries it, and its current lane report whole — for the card
	// the page opens on an instance's report. It is asked for when that card is
	// opened. An error refuses the whole answer: one that is
	// readmodel.ErrNoSuchProgramManager is the read model knowing no instance by
	// the name, and any other is the state not being readable.
	ProgramManagerReport(ctx context.Context, agent string) (readmodel.ProgramManagerReport, error)
	// Backlog reads every work item the tracker holds, open and closed, for the
	// backlog page's chart. It is asked for when that page asks, rather than
	// polled, because it lists the whole tracker. An error refuses the whole
	// answer; a tracker that could not be listed is said inside it.
	Backlog(ctx context.Context) (readmodel.Backlog, error)
	// DesignDocuments reads every document that covers code and where it
	// stands against the target branch, for the Design Documents page and the
	// count beside the main page's link to it. It reads document headers,
	// the target branch's history, the record of document checks and the work
	// recorded as building each document, and spends nothing; the page asks for it
	// once a minute. The same rule holds.
	DesignDocuments(ctx context.Context) (readmodel.DesignDocuments, error)
	// DocumentText reads one file as the target branch holds it at a commit,
	// from Git and never from the project's checkout, for the page for one
	// document. It is asked for when that page asks, at the commit the latest
	// documents reading names.
	DocumentText(ctx context.Context, commit, path string) ([]byte, error)
	// DocumentLandings lists the changes to one file that landed on the target
	// branch up to a commit, newest first and at most limit of them, from Git,
	// for that page's Changes view. It is asked for when the view is opened.
	DocumentLandings(ctx context.Context, commit, path string, limit int) ([]doccoverage.Commit, error)
	// WaitingOverlaps counts the changes to one document that wait to be
	// published, and lists the admitted work they overlap, for that page's
	// account of what a change to a passage would affect. An error costs the
	// answer that work, which it then says.
	WaitingOverlaps(ctx context.Context, document string) (readmodel.WaitingOverlaps, error)
	// WaitingChanges lists the same changes to one document, and the changes
	// proposed to it, without the work they overlap, for the message an edit
	// from that page is sent as. What could be read comes back beside an error,
	// which the message says rather than refusing the edit.
	WaitingChanges(ctx context.Context, document string) ([]readmodel.WaitingChange, error)
	// WorkItemTitles lists every work item's title, closed work included, for
	// the work an account of what a change affects names. It is asked for only
	// where one names work whose title is not already read.
	WorkItemTitles(ctx context.Context) (*readmodel.WorkItemTitles, error)
	// DeliveryRecords is where that page's delivery panel and Conflicts view
	// read the work linked to a document's passages. Nothing is read until the
	// reading asks, and a record that fails is said in the answer.
	DeliveryRecords() readmodel.DeliveryRecords
	// VerificationRecords is where that page's verification panel, and the
	// state its delivery and impact panels show, read what each piece of
	// evidence came to. The same holds of a record that fails.
	VerificationRecords() readmodel.VerificationRecords
	// WorkflowPicture reads the roles the configuration file names now, their
	// models and who hands work to whom, for the Workflow page. It is asked for
	// when that page opens, and reads the configuration alone. An agent or a
	// setting that cannot be read is said in its own box; an error is the whole
	// file not loading.
	WorkflowPicture(ctx context.Context) (readmodel.WorkflowPicture, error)
}

// Server is one dashboard process: the token it generated or was handed, the
// address it bound, and the read model it projects.
type Server struct {
	// Product is the product id, for the page's title. It is repository-supplied
	// text and is escaped like everything else.
	Product string
	reader  Reader
	// files is where the page's scripts, style, and chart library are served
	// from: the binary's own assets, unless a test hands it others.
	files fs.FS

	// access guards who the server accepts, which the process that started it
	// replaces while it runs: the shared token, every person's own token, and
	// the allowed hosts. An empty token accepts nothing.
	access sync.RWMutex
	token  string

	listener net.Listener
	// standing, throughput, spend, and delivery are the readings the pages
	// poll, each built in the background once per interval and served to every
	// request as the latest snapshot with its age.
	standing   *snapshot
	throughput *snapshot
	spend      *snapshot
	delivery   *snapshot
	// accomplishment is the same, on a slower clock (snapshot.go).
	accomplishment *snapshot
	// documents is the Design Documents page's reading, every minute.
	documents *snapshot
	// placed is the last list of work items a standing could work out
	// (workitems.go).
	placed placedWorkItems
	// sections is the last good reading of each section of the standing, which a
	// standing that could not read one is served with. Only the standing's own
	// build uses it, and one runs at a time.
	sections readmodel.KeptSections
	// words is the words last worked out for the documents' agreed passages.
	words heldWords
	// hosts is every Host header that names the bound address or an allowed
	// host, and origins every Origin header that does, lower-cased. The bound
	// address is fixed at Listen; the allowed hosts (allowed) are replaced by
	// AllowHosts, and both maps with them, under access.
	boundHost string
	boundPort int
	allowed   []string
	hosts     map[string]bool
	origins   map[string]bool

	// The supervisor's readiness, which a dashboard it starts holds to
	// (readiness.go). A dashboard started by hand is ready from the start.
	gated         bool
	ready         atomic.Bool
	blocked       string
	startID       string
	build         string
	onReady       func()
	readyOnce     sync.Once
	readyListener net.Listener
	readyHosts    map[string]bool
	// readyBySecret has the readiness request accepted on the one dashboard's
	// port with its secret instead of the shared token (ConfirmBySecret).
	readyBySecret bool
	// people is every person's own token and who it resolves to, replaced under
	// access, and actor what carries out their acts, fixed before Serve; see
	// acts.go.
	people []personToken
	actor  Actor
	// threads reads the thread beside one passage out of the Lead Product
	// Manager's conversation, fixed before Serve; see SetThreads.
	threads Threads
	// moving says whether the state is being moved to the new home, fixed
	// before Serve; see SetMoving.
	moving MovingReading
	// hideSummary leaves the owner summary out of the page, as
	// services.dashboard.hide_summary says; fixed before Serve (HideSummary).
	hideSummary bool
	// The port the dashboard serves the one dashboard on, the secret a request
	// there carries, and the Host values that name it, fixed before Serve; and
	// every person this factory's operators settings name, which a name the
	// one dashboard forwards resolves to, replaced under access (machine.go).
	machineListener net.Listener
	machineSecret   string
	machineHosts    map[string]bool
	operators       map[string]Person
}

// HideSummary leaves the owner summary section out of the page the server
// serves, for services.dashboard.hide_summary. It is called before Serve, and
// changes the page alone: /api/summary still answers.
func (s *Server) HideSummary(hide bool) {
	s.hideSummary = hide
}

// New makes a server holding a fresh token for the read model it is handed. The
// token is the process's whole credential, so a source of randomness that fails
// is a server that does not start.
func New(product string, reader Reader) (*Server, error) {
	if reader == nil {
		return nil, errors.New("dashboard: no read model to serve")
	}
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, fmt.Errorf("dashboard: generate token: %w", err)
	}
	return withSnapshots(&Server{Product: product, reader: reader, token: hex.EncodeToString(raw)}), nil
}

// NewWithToken makes a server holding the token it is handed — one read from
// the store the configuration names, which is what lets the token outlive a
// restart. The server holds it exactly as it holds a generated one: in memory,
// accepted from the bearer header alone. An empty token is refused, because a
// server that required nothing would be a server with no credential at all.
func NewWithToken(product string, reader Reader, token string) (*Server, error) {
	if reader == nil {
		return nil, errors.New("dashboard: no read model to serve")
	}
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("dashboard: the supplied token is empty")
	}
	return withSnapshots(&Server{Product: product, reader: reader, token: strings.TrimSpace(token)}), nil
}

// withSnapshots gives the server its background readings, on the pages' own
// clocks: the standing every ten seconds, the throughput, the spend, and the
// delivery measures every minute, and what the spend accomplished every
// fifteen minutes.
func withSnapshots(s *Server) *Server {
	s.ready.Store(true)
	s.standing = newSnapshot(standingInterval, readmodel.StandingDeadline, func(ctx context.Context) (any, error) {
		standing, err := s.reader.Standing(ctx)
		// A build told to stop is not a whole reading, so its list is not kept.
		if err == nil && ctx.Err() == nil {
			s.placed.keep(standing)
			s.sections.Keep(&standing)
		}
		return standing, err
	})
	s.throughput = newSnapshot(minuteInterval, readingDeadline, func(ctx context.Context) (any, error) { return s.reader.Throughput(ctx) })
	s.spend = newSnapshot(minuteInterval, readingDeadline, func(ctx context.Context) (any, error) { return s.reader.Spend(ctx) })
	s.delivery = newSnapshot(minuteInterval, readingDeadline, func(ctx context.Context) (any, error) { return s.reader.Delivery(ctx) })
	s.accomplishment = newSnapshot(accomplishmentInterval, accomplishmentDeadline, func(ctx context.Context) (any, error) { return s.reader.Accomplishment(ctx) })
	s.documents = newSnapshot(minuteInterval, readingDeadline, func(ctx context.Context) (any, error) { return s.reader.DesignDocuments(ctx) })
	return s
}

// Token is the credential every request for the read model has to present. It
// is for the process that started the server to print once where the token was
// generated, and never where it was supplied; nothing here writes it anywhere.
func (s *Server) Token() string {
	s.access.RLock()
	defer s.access.RUnlock()
	return s.token
}

// SetToken replaces the shared token, for a token read from a store that has
// since changed. An empty token is one that could not be read, and the server
// then accepts no shared token at all until it is set again: a token taken
// out of its store is refused rather than left working.
func (s *Server) SetToken(token string) {
	s.access.Lock()
	defer s.access.Unlock()
	s.token = strings.TrimSpace(token)
}

// LoopbackBind refuses a bind address that is not on this machine's loopback
// interface, in the words the dashboard, the supervisor, and the status
// surfaces all say it in. The dashboard listens only on this machine: it is
// local and unhosted, and it takes the operator's own decisions.
func LoopbackBind(bind string) error {
	ip := net.ParseIP(strings.TrimSpace(bind))
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("services.dashboard.bind %q is not a loopback address, and the dashboard listens only on this machine; set it to %s, or another loopback address", bind, config.DefaultDashboardBind)
	}
	return nil
}

// Listen binds loopback on the port asked for, or on one the operating system
// chooses when the port is zero, and returns the URL a browser is pointed at.
// It binds 127.0.0.1 by number rather than "localhost", which on some machines
// resolves to an IPv6 address the listener is not on.
func (s *Server) Listen(port int) (string, error) {
	return s.ListenOn(config.DefaultDashboardBind, port)
}

// ListenOn binds the loopback address asked for on the port asked for, and
// refuses any address that is not loopback (LoopbackBind).
func (s *Server) ListenOn(bind string, port int) (string, error) {
	if port < 0 || port > 65535 {
		return "", fmt.Errorf("dashboard: port %d is not a port", port)
	}
	if err := LoopbackBind(bind); err != nil {
		return "", fmt.Errorf("dashboard: %w", err)
	}
	listener, err := net.Listen(network(bind), net.JoinHostPort(strings.TrimSpace(bind), strconv.Itoa(port)))
	if err != nil {
		return "", fmt.Errorf("dashboard: bind loopback: %w", err)
	}
	return s.listening(listener), nil
}

// ListenShared binds loopback on the port the way a supervised dashboard does:
// shared with the dashboard it is replacing, which shares it the same way, so
// the new one serves before the old one stops (listen_unix.go). A port held by
// any process that did not share it is refused exactly as Listen refuses it.
func (s *Server) ListenShared(port int) (string, error) {
	return s.ListenSharedOn(config.DefaultDashboardBind, port)
}

// ListenSharedOn is ListenShared on the loopback address asked for, refusing
// any address that is not loopback.
func (s *Server) ListenSharedOn(bind string, port int) (string, error) {
	if port <= 0 || port > 65535 {
		return "", fmt.Errorf("dashboard: port %d is not a port a supervised dashboard can share", port)
	}
	if err := LoopbackBind(bind); err != nil {
		return "", fmt.Errorf("dashboard: %w", err)
	}
	listener, err := listenShared(network(bind), net.JoinHostPort(strings.TrimSpace(bind), strconv.Itoa(port)))
	if err != nil {
		return "", fmt.Errorf("dashboard: bind loopback: %w", err)
	}
	return s.listening(listener), nil
}

// network is the listener's network for an address: IPv4 for an IPv4 address,
// so 127.0.0.1 is never widened to the IPv6 loopback, and IPv6 otherwise.
func network(bind string) string {
	if ip := net.ParseIP(strings.TrimSpace(bind)); ip != nil && ip.To4() == nil {
		return "tcp6"
	}
	return "tcp4"
}

func (s *Server) listening(listener net.Listener) string {
	s.listener = listener
	address := listener.Addr().(*net.TCPAddr)
	s.boundOn(address.IP.String(), address.Port)
	return s.URL()
}

// bound fixes the Host and Origin values that name this server on the loopback
// default, from the port it is on. It is what a test calls in place of a
// listener the sandbox it runs in will not grant.
func (s *Server) bound(port int) {
	s.boundOn(config.DefaultDashboardBind, port)
}

// boundOn fixes the address the server is on, and with it every Host and
// Origin value that names it: the address itself, `localhost` beside a
// loopback address, and the allowed hosts.
func (s *Server) boundOn(host string, port int) {
	s.access.Lock()
	defer s.access.Unlock()
	s.boundHost, s.boundPort = host, port
	s.deriveHosts()
}

// AllowHosts replaces the names, beyond the bound address, a request may carry
// as its Host and Origin, on the port the server is bound to. It is the
// configuration's services.dashboard.allowed_hosts, re-read while the server
// runs, so a name taken out of the list is refused from the next request on.
func (s *Server) AllowHosts(hosts []string) {
	s.access.Lock()
	defer s.access.Unlock()
	s.allowed = s.allowed[:0]
	for _, host := range hosts {
		if trimmed := strings.TrimSpace(host); trimmed != "" {
			s.allowed = append(s.allowed, trimmed)
		}
	}
	s.deriveHosts()
}

// deriveHosts rebuilds the Host and Origin sets from the bound address and the
// allowed hosts. It is called with access held.
func (s *Server) deriveHosts() {
	if s.boundHost == "" {
		return
	}
	names := []string{s.boundHost}
	if ip := net.ParseIP(s.boundHost); ip != nil && ip.IsLoopback() {
		names = append(names, "localhost")
	}
	names = append(names, s.allowed...)
	port := strconv.Itoa(s.boundPort)
	s.hosts = make(map[string]bool, len(names))
	s.origins = make(map[string]bool, len(names))
	for _, name := range names {
		address := strings.ToLower(net.JoinHostPort(name, port))
		s.hosts[address] = true
		s.origins["http://"+address] = true
	}
}

// accepts reports whether a request's Host names this server, and its Origin,
// where it carries one, this server's origin.
func (s *Server) accepts(host, origin string) (hostAccepted, originAccepted bool) {
	s.access.RLock()
	defer s.access.RUnlock()
	return s.hosts[strings.ToLower(host)], origin == "" || s.origins[strings.ToLower(origin)]
}

// Port is the port the server is listening on, once it is.
func (s *Server) Port() int {
	if s.listener == nil {
		return 0
	}
	return s.listener.Addr().(*net.TCPAddr).Port
}

// URL is where the server is listening, once it is. It carries no token: the
// token is presented in a header, never in a URL.
func (s *Server) URL() string {
	if s.listener == nil {
		return ""
	}
	return "http://" + s.listener.Addr().String() + "/"
}

// Serve answers requests until the context is cancelled, and then stops,
// waiting shutdownGrace for anything in flight. It returns nil on a stop that
// was asked for and the failure otherwise.
func (s *Server) Serve(ctx context.Context) error {
	if s.listener == nil && s.machineListener == nil {
		return errors.New("dashboard: Serve before Listen")
	}
	// The readings are built under the server's lifetime, so stopping the
	// server stops their building with it.
	for _, reading := range []*snapshot{s.standing, s.throughput, s.spend, s.delivery, s.accomplishment, s.documents} {
		reading.live(ctx)
	}
	// The standing is the page's main view and the reading a restarted
	// dashboard is asked for first, so its first build starts now rather than
	// when that request arrives.
	s.standing.start()
	server := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		// The server's own log is left where it defaults, standard error, and
		// nothing here logs a request: a request line is where a token would
		// otherwise end up.
	}
	var servers []*http.Server
	var listeners []net.Listener
	if s.listener != nil {
		servers = append(servers, server)
		listeners = append(listeners, s.listener)
	}
	if s.readyListener != nil {
		servers = append(servers, &http.Server{Handler: http.HandlerFunc(s.serveReadiness), ReadHeaderTimeout: 10 * time.Second})
		listeners = append(listeners, s.readyListener)
	}
	if s.machineListener != nil {
		servers = append(servers, &http.Server{Handler: http.HandlerFunc(s.serveMachine), ReadHeaderTimeout: 10 * time.Second})
		listeners = append(listeners, s.machineListener)
	}
	stopped := make(chan error, len(servers))
	for index := range servers {
		go func() { stopped <- servers[index].Serve(listeners[index]) }()
	}
	stop := func() error {
		grace, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		var problems []error
		for _, each := range servers {
			if err := each.Shutdown(grace); err != nil {
				problems = append(problems, err)
			}
		}
		// The readings were cancelled with the server's lifetime; a build that
		// was under way is waited for within the same grace, so nothing this
		// dashboard started is still reading or writing once Serve returns. A
		// build still running when the grace ends is left to its own bound.
		for _, reading := range []*snapshot{s.standing, s.throughput, s.spend, s.delivery, s.accomplishment, s.documents} {
			if !reading.settled(grace.Done()) {
				break
			}
		}
		if err := errors.Join(problems...); err != nil {
			return fmt.Errorf("dashboard: stop: %w", err)
		}
		return nil
	}
	select {
	case err := <-stopped:
		// One listener failing is the dashboard failing: the other is stopped
		// with it rather than left serving half of what it was started for.
		_ = stop()
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		return stop()
	}
}

// Handler is every route, behind the checks every request passes first.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(s.serve)
}

// serve is the one entry every request takes. The order is deliberate: the
// headers that make a refusal safe are set before anything can be refused, the
// request's provenance is checked before anything is served, and the credential
// is checked before anything is read.
func (s *Server) serve(writer http.ResponseWriter, request *http.Request) {
	setResponseHeaders(writer)

	// A Host that is not the bound address is a request that was not addressed
	// here — a name a browser was pointed at that happens to resolve to loopback,
	// or a rebinding attack that relies on exactly that. The refusal reflects
	// nothing back, because the one thing known about the request is that it
	// came from somewhere it should not have.
	hostAccepted, originAccepted := s.accepts(request.Host, request.Header.Get("Origin"))
	if !hostAccepted {
		refuse(writer, request, http.StatusForbidden, "this dashboard answers only to the address it was started on")
		return
	}
	// An Origin is sent by a browser making a request from a page, and one from
	// any origin but this one is a page elsewhere scripting requests at this
	// port. A request with no Origin is a navigation or a tool, and the token
	// decides those.
	if !originAccepted {
		refuse(writer, request, http.StatusForbidden, "this dashboard refuses requests from any other origin")
		return
	}
	if !s.allowedMethod(writer, request) {
		return
	}
	s.route(writer, request, s.presenter, unboundReason, false)
}

// setResponseHeaders sets the headers that make any answer, a refusal
// included, safe to hand a browser, before anything can be refused.
func setResponseHeaders(writer http.ResponseWriter) {
	header := writer.Header()
	header.Set("Content-Security-Policy", policy)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("X-Frame-Options", "DENY")
	header.Set("Referrer-Policy", "no-referrer")
	header.Set("Cache-Control", "no-store")
}

// allowedMethod refuses every method and POST address the dashboard does not
// take. Reads are GET and HEAD, and the operator's acts are POST to the two act
// paths; there is nothing else to send.
func (s *Server) allowedMethod(writer http.ResponseWriter, request *http.Request) bool {
	if request.Method != http.MethodGet && request.Method != http.MethodHead && request.Method != http.MethodPost {
		refuse(writer, request, http.StatusMethodNotAllowed, "this dashboard reads, and takes nothing but the operator's approve, decline, answer, ask, and judgment")
		return false
	}
	if request.Method == http.MethodPost && request.URL.Path != decidePath && request.URL.Path != askPath {
		refuse(writer, request, http.StatusMethodNotAllowed, "this dashboard takes nothing but approve and decline, an answer to a question, and a judgment of a passage, at "+decidePath+" and ask at "+askPath)
		return false
	}
	return true
}

// route serves a request whose provenance has been checked: by its Host and
// Origin on the dashboard's own port, or by the secret on the port it serves
// the one dashboard on (machine.go). presenter says who the request is from
// and whether it may read at all; unbound is what a request from nobody is
// told when it asks to act; machine is whether it came through the one
// dashboard.
func (s *Server) route(writer http.ResponseWriter, request *http.Request, presenter func(*http.Request) (*Person, bool), unbound func(act string) string, machine bool) {
	// The health answer is served whatever the dashboard's readiness, and the
	// readiness request is what makes it ready; everything else waits for it.
	switch request.URL.Path {
	case healthPath:
		s.serveHealth(writer, request)
		return
	case readyPath:
		s.serveReady(writer, request, machine)
		return
	}
	if !s.ready.Load() {
		refuse(writer, request, http.StatusServiceUnavailable, s.notReady())
		return
	}
	// An act is taken only once the dashboard is ready, like any read.
	if request.Method == http.MethodPost {
		person, accepted := presenter(request)
		if !accepted {
			refuse(writer, request, http.StatusUnauthorized, "this dashboard requires the token it printed when it started, as a bearer token")
			return
		}
		if person != nil {
			request = request.WithContext(WithActing(request.Context(), Acting{Person: person.Name, Namespace: config.NamespaceDashboardToken, ThroughMachine: machine}))
		}
		s.serveAct(writer, request, person, unbound)
		return
	}

	switch {
	case pages.Is(request.URL.Path):
		s.serveShell(writer, request)
	case strings.HasPrefix(request.URL.Path, pages.Assets):
		s.serveAsset(writer, request)
	case request.URL.Path == "/api/standing", request.URL.Path == summaryPath, request.URL.Path == "/api/throughput", request.URL.Path == "/api/spend", request.URL.Path == "/api/backlog", request.URL.Path == workItemsPath, request.URL.Path == "/api/delivery", request.URL.Path == "/api/accomplishment", request.URL.Path == "/api/documents", strings.HasPrefix(request.URL.Path, "/api/documents/"), request.URL.Path == documentSearchPath, request.URL.Path == documentFilterPath, request.URL.Path == passageThreadPath, request.URL.Path == passageLinksPath, request.URL.Path == documentChangesPath, request.URL.Path == sessionPath, request.URL.Path == workflowPath, strings.HasPrefix(request.URL.Path, "/api/items/"), strings.HasPrefix(request.URL.Path, "/api/program-managers/"):
		// The routes that read state, and so the ones the token guards. A
		// person's own token reads everything the shared one does.
		person, accepted := presenter(request)
		if !accepted {
			refuse(writer, request, http.StatusUnauthorized, "this dashboard requires the token it printed when it started, as a bearer token")
			return
		}
		switch {
		case request.URL.Path == sessionPath:
			s.serveSession(writer, request, person, unbound)
		case request.URL.Path == "/api/throughput":
			s.serveSnapshot(writer, request, s.throughput)
		case request.URL.Path == "/api/spend":
			s.serveSnapshot(writer, request, s.spend)
		case request.URL.Path == "/api/delivery":
			s.serveSnapshot(writer, request, s.delivery)
		case request.URL.Path == "/api/accomplishment":
			s.serveSnapshot(writer, request, s.accomplishment)
		case request.URL.Path == "/api/documents":
			s.serveSnapshot(writer, request, s.documents)
		case strings.HasPrefix(request.URL.Path, "/api/documents/") && strings.HasSuffix(request.URL.Path, documentOutcomesSuffix):
			s.serveDocumentOutcomes(writer, request)
		case strings.HasPrefix(request.URL.Path, "/api/documents/"):
			s.serveDocument(writer, request)
		case request.URL.Path == documentFilterPath:
			s.serveDocumentFilter(writer, request)
		case request.URL.Path == documentSearchPath:
			s.serveDocumentSearch(writer, request)
		case request.URL.Path == passageThreadPath:
			s.servePassageThread(writer, request)
		case request.URL.Path == passageLinksPath:
			s.servePassageLinks(writer, request)
		case request.URL.Path == documentChangesPath:
			s.serveDocumentChanges(writer, request)
		case request.URL.Path == "/api/standing":
			s.serveSnapshot(writer, request, s.standing)
		case request.URL.Path == summaryPath:
			s.serveSummary(writer, request)
		case request.URL.Path == "/api/backlog":
			s.serveReading(writer, request, func(ctx context.Context) (any, error) { return s.reader.Backlog(ctx) })
		case request.URL.Path == workItemsPath:
			s.serveWorkItems(writer, request)
		case request.URL.Path == workflowPath:
			s.serveReading(writer, request, s.workflow)
		case strings.HasPrefix(request.URL.Path, "/api/program-managers/"):
			s.serveProgramManager(writer, request)
		default:
			s.serveWorkItem(writer, request)
		}
	default:
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
	}
}

// serveShell serves the page at an address the list both dashboards read names
// (internal/dashboard/pages), so a page left off that list opens on neither.
func (s *Server) serveShell(writer http.ResponseWriter, request *http.Request) {
	switch path := request.URL.Path; {
	case path == pages.Main:
		s.servePage(writer)
	case path == pages.Backlog:
		s.serveBacklogPage(writer)
	case path == pages.Delivery:
		s.serveDeliveryPage(writer)
	case path == pages.Documents:
		s.serveDocumentsPage(writer)
	case path == pages.Workflow:
		s.serveWorkflowPage(writer)
	case path == pages.WorkItems:
		leadToWorkItems(writer)
	case strings.HasPrefix(path, pages.Document):
		s.serveDocumentPage(writer, request)
	default:
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
	}
}

// The token is accepted from the Authorization header alone: not a query
// string, and not a cookie. presented compares the shared token, and presenter
// in acts.go a person's as well, in constant time, because a comparison that
// stops at the first wrong byte says how many bytes were right. The readiness
// request takes the shared token alone: it is the supervisor's, and no person
// is the supervisor.
func (s *Server) presented(request *http.Request) bool {
	candidate, found := strings.CutPrefix(request.Header.Get("Authorization"), "Bearer ")
	if !found {
		return false
	}
	s.access.RLock()
	defer s.access.RUnlock()
	return sharedToken(strings.TrimSpace(candidate), s.token)
}

// sharedToken compares a presented token with the shared one. A shared token
// that could not be read is empty and matches nothing, an empty presentation
// included.
func sharedToken(candidate, token string) bool {
	return token != "" && subtle.ConstantTimeCompare([]byte(candidate), []byte(token)) == 1
}

// servePage is the shell: the page with its states — asking for the token,
// loading, error, ready — and its eight sections, the owner summary first, each
// with an empty, a loading, and an error state of its own, and a ninth, the
// merge queues, hidden until
// the product has a merge queue record, and nothing of the read model in any of them.
// Where services.dashboard.hide_summary is set the summary is not in it at
// all, and the script, finding no summary section, neither draws nor asks for
// one. It is static text the page's own script then fills from the JSON, so it
// is served to a browser that has no token yet, which is every browser before
// it signs in.
func (s *Server) servePage(writer http.ResponseWriter) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_ = shell.Execute(writer, struct {
		Product     string
		HideSummary bool
		Build       string
	}{Product: s.Product, HideSummary: s.hideSummary, Build: s.build})
}

// serveBacklogPage is the backlog page's shell, served without a token for the
// same reason the main shell is: it is static text the page's script fills
// from /api/backlog, which is behind the token. It loads the chart library
// only where this build carries it and it matches its record (chartlib.go), so
// a build without it asks for nothing that is not there.
func (s *Server) serveBacklogPage(writer http.ResponseWriter) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_ = backlogShell.Execute(writer, struct {
		Product      string
		ChartLibrary bool
		Build        string
	}{Product: s.Product, ChartLibrary: chartLibraryLoads(s.assetFiles()), Build: s.build})
}

// serveDeliveryPage is the delivery page's shell, served without a token as
// the backlog page's is: static text its script fills from /api/delivery,
// which is behind the token. It loads the same chart library on the same
// terms, the one copy this build carries.
func (s *Server) serveDeliveryPage(writer http.ResponseWriter) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_ = deliveryShell.Execute(writer, struct {
		Product      string
		ChartLibrary bool
		Build        string
	}{Product: s.Product, ChartLibrary: chartLibraryLoads(s.assetFiles()), Build: s.build})
}

// serveDocumentsPage is the Design Documents page's shell, served without a
// token as the other pages' are: static text its script fills from
// /api/documents, which is behind the token.
func (s *Server) serveDocumentsPage(writer http.ResponseWriter) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_ = documentsShell.Execute(writer, struct{ Product, Build string }{Product: s.Product, Build: s.build})
}

// serveWorkflowPage is the Workflow page's shell, served without a token as the
// other pages' are: static text its script fills from /api/workflow.
func (s *Server) serveWorkflowPage(writer http.ResponseWriter) {
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_ = workflowShell.Execute(writer, struct{ Product, Build string }{Product: s.Product, Build: s.build})
}

// workflowReading is the Workflow page's answer: the picture as it is drawn, and
// when the configuration was read for it.
type workflowReading struct {
	ObservedAt time.Time `json:"observed_at"`
	drawing.Page
}

func (s *Server) workflow(ctx context.Context) (any, error) {
	picture, err := s.reader.WorkflowPicture(ctx)
	if err != nil {
		return nil, err
	}
	return workflowReading{time.Now(), drawing.ForPage(picture)}, nil
}

// serveDocumentPage is the page for one document, served without a token as
// the other pages are: static text its script fills from /api/documents/<id>,
// which is behind the token. A path whose last part is not of a document id's
// shape is refused as any path the dashboard does not serve; whether an id of
// that shape names a document is said by the reading behind the token, so the
// page served without one says nothing of which documents there are. It loads
// the Markdown library only where this build carries it and it matches its
// record (markdownlib.go), so a build without it shows the text as written.
func (s *Server) serveDocumentPage(writer http.ResponseWriter, request *http.Request) {
	if !readmodel.ValidDocumentID(strings.TrimPrefix(request.URL.Path, "/documents/")) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	writer.Header().Set("Content-Type", "text/html; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	_ = documentShell.Execute(writer, struct {
		Product         string
		MarkdownLibrary bool
		Build           string
	}{Product: s.Product, MarkdownLibrary: markdownLibraryLoads(s.assetFiles()), Build: s.build})
}

// serveDocument is one document's header and text as JSON, read at the commit
// the latest documents reading was taken at, so the page for one document and
// the tree page that links to it name the same commit, with which of its
// passages have a thread. An id the reading's
// tree does not hold gets the answer for a path the dashboard does not serve.
func (s *Server) serveDocument(writer http.ResponseWriter, request *http.Request) {
	id := strings.TrimPrefix(request.URL.Path, "/api/documents/")
	if document, isImpact := strings.CutSuffix(id, documentImpactSuffix); isImpact {
		s.servePassageImpact(writer, request, document)
		return
	}
	if document, isDelivery := strings.CutSuffix(id, documentDeliverySuffix); isDelivery {
		s.serveDocumentDelivery(writer, request, document)
		return
	}
	if document, isChanges := strings.CutSuffix(id, documentChangeOutcomesSuffix); isChanges {
		s.serveChangeOutcomes(writer, request, document)
		return
	}
	if document, isStandings := strings.CutSuffix(id, documentStandingsSuffix); isStandings {
		s.serveDocumentStandings(writer, request, document)
		return
	}
	if document, isWork := strings.CutSuffix(id, documentWorkSuffix); isWork {
		s.serveDocumentWork(writer, request, document)
		return
	}
	if document, isWords := strings.CutSuffix(id, documentWordsSuffix); isWords {
		s.serveDocumentWords(writer, request, document)
		return
	}
	if document, isVerification := strings.CutSuffix(id, documentVerificationSuffix); isVerification {
		s.serveDocumentVerification(writer, request, document)
		return
	}
	if !readmodel.ValidDocumentID(id) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	page, err := readmodel.ReadDocumentPage(request.Context(), reading, id, s.reader.DocumentText)
	if errors.Is(err, readmodel.ErrNoSuchDocument) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	if err == nil && s.threads != nil {
		// Conversations that cannot be read cost the marks on passages, said
		// in words, and never the document.
		threads, unread, failure := s.threads.PassagesWithThreads(request.Context(), id, page.Passages)
		if failure != nil {
			unread = append(unread, failure.Error())
		}
		page.Threads, page.ThreadsUnread = threads, unread
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return page, err })
}

// documentImpactSuffix follows a document's own address where the page for one
// document reads what a change to a passage would affect, as
// ?passage=<heading>/<place>. No document's id holds a slash.
const documentImpactSuffix = "/impact"

// servePassageImpact is what a change to one passage would affect, worked out
// as it is asked (readmodel.ReadPassageImpact). A document or passage the
// latest reading does not hold is refused without naming it back.
func (s *Server) servePassageImpact(writer http.ResponseWriter, request *http.Request, id string) {
	if !readmodel.ValidDocumentID(id) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	address := request.URL.Query().Get("passage")
	if !readmodel.ValidPassageAddress(address) {
		refuse(writer, request, http.StatusBadRequest, "what a change would affect is read for one passage at a time, by its place in the document")
		return
	}
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	impact, err := readmodel.ReadPassageImpact(request.Context(), reading, id, address, s.reader.DocumentText, s.reader.WaitingOverlaps, s.reader.WorkItemTitles,
		s.reader.DocumentLandings, s.reader.VerificationRecords())
	if errors.Is(err, readmodel.ErrNoSuchLinkNode) {
		refuse(writer, request, http.StatusNotFound, "the dashboard's latest reading of the documents holds no such passage; the document may have changed since this page read it")
		return
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return impact, err })
}

// documentSearchPath is where the page for one document searches the titles
// and text of every document in the tree, as ?words=. It sits apart from
// /api/documents/<id> so no document's id can be taken for it.
const documentSearchPath = "/api/document-search"

// serveDocumentSearch is a search of every document in the latest documents
// reading's tree, at the commit that reading names (readmodel.SearchDocuments).
// Words longer than the search takes are refused rather than cut. ?show= holds
// the filter on the tree, as documentFilterPath takes it.
func (s *Server) serveDocumentSearch(writer http.ResponseWriter, request *http.Request) {
	words := request.URL.Query().Get("words")
	if len(words) > readmodel.MaxSearchWordsBytes {
		refuse(writer, request, http.StatusBadRequest, fmt.Sprintf("a search takes at most %d bytes of words", readmodel.MaxSearchWordsBytes))
		return
	}
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	search := readmodel.SearchDocuments(request.Context(), reading, words, request.URL.Query().Get("show"), s.reader.DocumentText)
	s.serveReading(writer, request, func(context.Context) (any, error) { return search, nil })
}

// documentFilterPath is where both pages of documents read which documents
// their filter shows, as ?show=<choices, separated by commas>.
const documentFilterPath = "/api/document-filter"

// serveDocumentFilter is the filter over the latest documents reading
// (readmodel.FilterDocuments).
func (s *Server) serveDocumentFilter(writer http.ResponseWriter, request *http.Request) {
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	filter := readmodel.FilterDocuments(reading, request.URL.Query().Get("show"))
	s.serveReading(writer, request, func(context.Context) (any, error) { return filter, nil })
}

// passageLinksPath is where the page for one document reads what a passage,
// or anything its graph has moved to, connects to, as ?at=<key>, the key the
// reading gives each thing (readmodel.LinkNode).
const passageLinksPath = "/api/passage-links"

// maxLinkKeyBytes is the longest key it takes: longer than any document's id
// with a passage's address after it, or a path in the repository.
const maxLinkKeyBytes = 1024

// servePassageLinks is one thing in the latest documents reading and every link
// to or from it (readmodel.ReadPassageLinks). A key naming nothing there is
// refused without naming it back.
func (s *Server) servePassageLinks(writer http.ResponseWriter, request *http.Request) {
	key := request.URL.Query().Get("at")
	if key == "" || len(key) > maxLinkKeyBytes {
		refuse(writer, request, http.StatusBadRequest, "what a passage connects to is read for one passage, document or piece of code at a time")
		return
	}
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	links, err := readmodel.ReadPassageLinks(request.Context(), reading, key, s.reader.DocumentText)
	if errors.Is(err, readmodel.ErrNoSuchLinkNode) {
		refuse(writer, request, http.StatusNotFound, "the dashboard's latest reading of the documents holds nothing at that place; the document may have changed since this page read it")
		return
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return links, err })
}

// documentChangesPath is where the page for one document reads what changed in
// it, as ?document=<id>. It sits apart from /api/documents/<id> so no
// document's id can be taken for it.
const documentChangesPath = "/api/document-changes"

// serveDocumentChanges is what changed in one document up to the commit of the
// latest documents reading (readmodel.ReadDocumentChanges). An id the reading's
// tree does not hold gets the answer for a path the dashboard does not serve.
func (s *Server) serveDocumentChanges(writer http.ResponseWriter, request *http.Request) {
	id := request.URL.Query().Get("document")
	if !readmodel.ValidDocumentID(id) {
		refuse(writer, request, http.StatusBadRequest, "what changed is read for one document at a time, by its id")
		return
	}
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	changes, err := readmodel.ReadDocumentChanges(request.Context(), reading, id, s.reader.DocumentLandings, s.reader.DocumentText)
	if errors.Is(err, readmodel.ErrNoSuchDocument) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return changes, err })
}

// documentChangeOutcomesSuffix is where the Changes view on the page for one
// document reads what became of every edit in its list, in one request, after
// the document's own address. It is cut as documentDeliverySuffix is.
const documentChangeOutcomesSuffix = "/change-outcomes"

// serveChangeOutcomes is what became of each edit in one document's changes up
// to the commit of the latest documents reading (readmodel.ReadChangeOutcomes).
func (s *Server) serveChangeOutcomes(writer http.ResponseWriter, request *http.Request, id string) {
	if !readmodel.ValidDocumentID(id) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	records := s.reader.DeliveryRecords()
	records.Placed = s.placed.rows()
	outcomes, err := readmodel.ReadChangeOutcomes(request.Context(), reading, id, s.reader.DocumentLandings, s.reader.DocumentText, records)
	if errors.Is(err, readmodel.ErrNoSuchDocument) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return outcomes, err })
}

// documentOutcomesSuffix is where the page for one document reads what became
// of each edit to a passage, after the document's own address, as
// ?passage=<identity or address>. No document's id holds a slash, so none can
// be taken for it.
const documentOutcomesSuffix = "/outcomes"

// serveDocumentOutcomes is what became of each edit to one passage up to the
// commit of the latest documents reading (readmodel.ReadPassageOutcomes).
func (s *Server) serveDocumentOutcomes(writer http.ResponseWriter, request *http.Request) {
	id := strings.TrimSuffix(strings.TrimPrefix(request.URL.Path, "/api/documents/"), documentOutcomesSuffix)
	passage := request.URL.Query().Get("passage")
	if !readmodel.ValidDocumentID(id) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	if !readmodel.ValidPassageIdentity(passage) && !readmodel.ValidPassageAddress(passage) {
		refuse(writer, request, http.StatusBadRequest, "what became of a passage's edits is read for one passage, by its identity or its address")
		return
	}
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	outcomes, err := readmodel.ReadPassageOutcomes(request.Context(), reading, id, passage, s.reader.DocumentLandings, s.reader.DocumentText, s.reader.WorkItemTitles)
	switch {
	case errors.Is(err, readmodel.ErrNoSuchDocument):
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	case errors.Is(err, readmodel.ErrNoSuchPassage):
		refuse(writer, request, http.StatusNotFound, "the document as last read holds no such passage")
		return
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return outcomes, err })
}

// documentDeliverySuffix is where the page for one document reads the work that
// carries out a passage, after the document's own address, as
// ?passage=<identity or address>. With &revision=<n> it is what the passage with
// that identity said at that revision, and with no passage it is the document's
// flagged work. It is cut from what follows /api/documents/, so a document whose
// id is "delivery" keeps its own address.
const documentDeliverySuffix = "/delivery"

// serveDocumentDelivery is one of the three delivery readings of a document, up
// to the commit of the latest documents reading.
func (s *Server) serveDocumentDelivery(writer http.ResponseWriter, request *http.Request, id string) {
	query := request.URL.Query()
	passage := query.Get("passage")
	if !readmodel.ValidDocumentID(id) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	if passage != "" && !readmodel.ValidPassageIdentity(passage) && !readmodel.ValidPassageAddress(passage) {
		refuse(writer, request, http.StatusBadRequest, "a delivery is read for one passage, by its identity or its address")
		return
	}
	revision, err := strconv.Atoi(cmp.Or(query.Get("revision"), "0"))
	if err != nil || revision < 0 || query.Has("revision") && !readmodel.ValidPassageIdentity(passage) {
		refuse(writer, request, http.StatusBadRequest, "a passage is read at a revision by its identity and the revision's number")
		return
	}
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	records := s.reader.DeliveryRecords()
	records.Placed = s.placed.rows()
	records.Verification = s.reader.VerificationRecords()
	var delivery any
	switch {
	case query.Has("revision"):
		delivery, err = readmodel.ReadPassageAtRevision(request.Context(), reading, id, passage, revision, s.reader.DocumentLandings, s.reader.DocumentText)
	case passage != "":
		delivery, err = readmodel.ReadPassageDelivery(request.Context(), reading, id, passage, s.reader.DocumentLandings, s.reader.DocumentText, records)
	default:
		delivery, err = readmodel.ReadDocumentDelivery(request.Context(), reading, id, s.reader.DocumentLandings, s.reader.DocumentText, records)
	}
	switch {
	case errors.Is(err, readmodel.ErrNoSuchDocument):
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	case errors.Is(err, readmodel.ErrNoSuchPassage):
		refuse(writer, request, http.StatusNotFound, "the document as last read holds no such passage")
		return
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return delivery, err })
}

// documentVerificationSuffix is where the page for one document reads whether a
// passage has been checked, after the document's own address, as
// ?passage=<identity or address>. It is cut as documentDeliverySuffix is.
const documentVerificationSuffix = "/verification"

// serveDocumentVerification is how one passage stands at the commit of the
// latest documents reading (readmodel.ReadPassageVerification).
func (s *Server) serveDocumentVerification(writer http.ResponseWriter, request *http.Request, id string) {
	passage := request.URL.Query().Get("passage")
	if !readmodel.ValidDocumentID(id) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	if !readmodel.ValidPassageIdentity(passage) && !readmodel.ValidPassageAddress(passage) {
		refuse(writer, request, http.StatusBadRequest, "whether a passage has been checked is read for one passage, by its identity or its address")
		return
	}
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	verification, err := readmodel.ReadPassageVerification(request.Context(), reading, id, passage, s.reader.DocumentLandings, s.reader.DocumentText, s.reader.VerificationRecords())
	switch {
	case errors.Is(err, readmodel.ErrNoSuchDocument):
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	case errors.Is(err, readmodel.ErrNoSuchPassage):
		refuse(writer, request, http.StatusNotFound, "the document as last read holds no such passage")
		return
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return verification, err })
}

// documentStandingsSuffix is where the Conflicts view on the page for one
// document reads how each of its agreed passages stands, after the document's
// own address. It is cut as documentDeliverySuffix is.
const documentStandingsSuffix = "/standings"

// serveDocumentStandings is the document's agreed passages the product breaks
// and the ones not checked, at the commit of the latest documents reading
// (readmodel.ReadDocumentStandings).
func (s *Server) serveDocumentStandings(writer http.ResponseWriter, request *http.Request, id string) {
	if !readmodel.ValidDocumentID(id) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	standings, err := readmodel.ReadDocumentStandings(request.Context(), reading, id, s.reader.DocumentLandings, s.reader.DocumentText, s.reader.VerificationRecords())
	if errors.Is(err, readmodel.ErrNoSuchDocument) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return standings, err })
}

// documentWordsSuffix is where the page for one document reads how much of each
// agreed passage of it is built, after the document's own address.
const documentWordsSuffix = "/words"

// heldWords is the words last worked out for each document from one documents
// reading. Working them out follows a document's whole history, and every page
// showing the document asks again and again, so each is worked out once for a
// reading. One with something unread is not held, so it is put right as soon as
// that can be read.
type heldWords struct {
	mu       sync.Mutex
	observed time.Time
	commit   string
	words    map[string]readmodel.DocumentWords
}

func (h *heldWords) get(reading readmodel.DesignDocuments, id string) (readmodel.DocumentWords, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.observed.Equal(reading.ObservedAt) || h.commit != reading.Commit {
		return readmodel.DocumentWords{}, false
	}
	words, held := h.words[id]
	return words, held
}

func (h *heldWords) keep(reading readmodel.DesignDocuments, id string, words readmodel.DocumentWords) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if reading.ObservedAt.Before(h.observed) || words.Problem != "" {
		return
	}
	if h.words == nil || !h.observed.Equal(reading.ObservedAt) || h.commit != reading.Commit {
		h.observed, h.commit, h.words = reading.ObservedAt, reading.Commit, map[string]readmodel.DocumentWords{}
	}
	h.words[id] = words
}

// serveDocumentWords is the word beside each agreed passage of a document partly
// built, and their counts, at the commit of the latest documents reading
// (readmodel.ReadDocumentWords).
func (s *Server) serveDocumentWords(writer http.ResponseWriter, request *http.Request, id string) {
	if !readmodel.ValidDocumentID(id) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	latest, err := s.documents.latest(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	reading, _ := latest.(readmodel.DesignDocuments)
	words, held := s.words.get(reading, id)
	if !held {
		records := s.reader.DeliveryRecords()
		records.Verification = s.reader.VerificationRecords()
		words, err = readmodel.ReadDocumentWords(request.Context(), reading, id, s.reader.DocumentLandings, s.reader.DocumentText, records)
		if errors.Is(err, readmodel.ErrNoSuchDocument) {
			refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
			return
		}
		if err == nil {
			s.words.keep(reading, id, words)
		}
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return words, err })
}

// documentWorkSuffix is where the page for one document reads the epics the
// document belongs to and whether it is being built now, after the document's
// own address.
const documentWorkSuffix = "/work"

// serveDocumentWork is the work on one document as the latest reading of the
// standing worked it out (readmodel.Standing.WorkOn), so the page asks for it
// as often as it reads the standing, and an epic's count is the one its card
// shows. Where the latest reading failed, the answer is the last good one's and
// says so.
func (s *Server) serveDocumentWork(writer http.ResponseWriter, request *http.Request, id string) {
	if !readmodel.ValidDocumentID(id) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	latest, age, err := s.standing.latestWithAge(request.Context())
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	standing, _ := latest.(readmodel.Standing)
	work := standing.WorkOn(id)
	if age.Failure != "" {
		work = work.FromLastReading(age.TakenAt, age.FailedAt, age.Failure)
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return work, nil })
}

// passageThreadPath is where the page for one document reads the thread
// beside a passage, as ?document=<id>&passage=<address>, with
// &identity=<identity> where the passage has one. It sits apart from
// /api/documents/<id> so no document's id can be taken for it.
const passageThreadPath = "/api/passage-thread"

// Threads reads the thread beside one passage: what the owner asked about it
// and the edits he submitted, and the Lead Product Manager's replies, from
// her conversation (readmodel.ReadPassageThread). It is asked for when the
// page opens a thread, and again while a reply is awaited. It also names which
// of a document's passages have a thread, for the document's own reading.
type Threads interface {
	PassageThread(ctx context.Context, document, passage, identity string) (readmodel.PassageThread, error)
	PassagesWithThreads(ctx context.Context, document string, passages []artifact.Passage) ([]readmodel.PassageWithThread, []string, error)
}

// SetThreads is what reads the threads beside passages. A server with none
// refuses the reading with the reason.
func (s *Server) SetThreads(threads Threads) { s.threads = threads }

// servePassageThread is the thread beside one passage, whole or refused.
func (s *Server) servePassageThread(writer http.ResponseWriter, request *http.Request) {
	query := request.URL.Query()
	document, passage, identity := query.Get("document"), query.Get("passage"), query.Get("identity")
	if !readmodel.ValidDocumentID(document) || !readmodel.ValidPassageAddress(passage) {
		refuse(writer, request, http.StatusBadRequest, "a thread is read for one document, by its id, and one passage in it, by its address")
		return
	}
	if identity != "" && !readmodel.ValidPassageIdentity(identity) {
		refuse(writer, request, http.StatusBadRequest, "a passage's identity reads like p12.3")
		return
	}
	if s.threads == nil {
		refuse(writer, request, http.StatusServiceUnavailable, "this dashboard was started with nothing to read the Lead Product Manager's conversation, so no thread can be read")
		return
	}
	s.serveReading(writer, request, func(ctx context.Context) (any, error) {
		return s.threads.PassageThread(ctx, document, passage, identity)
	})
}

// serveReading is one reading of the read model as JSON, whole or refused. What
// the model could not read it says inside the answer, source by source; what
// stops the model being read at all is a refusal carrying the reason and
// nothing else.
func (s *Server) serveReading(writer http.ResponseWriter, request *http.Request, read func(context.Context) (any, error)) {
	reading, err := read(request.Context())
	if err != nil {
		if errors.Is(err, readmodel.ErrNoSuchWorkItem) {
			// A thing that is not recorded is a different answer from state that
			// could not be read: a page told the first shows it, and a page told
			// the second keeps asking. The reason is fixed words rather than the
			// tracker's, which would name the id back.
			refuse(writer, request, http.StatusNotFound, "no work item is recorded under that id")
			return
		}
		if errors.Is(err, readmodel.ErrNoSuchProgramManager) {
			refuse(writer, request, http.StatusNotFound, "no program manager instance is recorded under that name")
			return
		}
		refuse(writer, request, http.StatusServiceUnavailable, err.Error())
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	if request.Method == http.MethodHead {
		return
	}
	encoder := json.NewEncoder(writer)
	// The JSON is read by script and never written into HTML as markup, but a
	// "<" in a title escaped here costs nothing and closes the case where some
	// later reader does.
	encoder.SetEscapeHTML(true)
	_ = encoder.Encode(reading)
}

// serveSnapshot is one of the polled readings as JSON: the latest snapshot,
// with its age under "snapshot". A request never builds one. It waits only
// where no build has ended yet, and for a few seconds at most (firstWait); it
// is refused with the failure only where every build so far has failed, and
// with how long the first build has been under way where it is still running.
// A failure after a reading was taken is said beside that reading's age
// instead, so the page goes on showing it.
func (s *Server) serveSnapshot(writer http.ResponseWriter, request *http.Request, reading *snapshot) {
	encoded, age, err := reading.get(request.Context())
	if err == nil {
		encoded, err = withAge(encoded, age)
	}
	if err != nil {
		refuseReading(writer, request, err)
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(http.StatusOK)
	if request.Method == http.MethodHead {
		return
	}
	_, _ = writer.Write(encoded)
}

// summaryPath is the owner summary: the five answers the page opens with,
// made from the standing, the throughput, and the spend.
const summaryPath = "/api/summary"

// serveSummary is the owner summary over the latest snapshot of each of the
// three readings it is made from, for the period the request names as
// ?since=today or ?since=week. It builds no reading of its own, so asking for
// it costs nothing the page's other polls have not already paid; a reading
// that has never been built, or whose builds have all failed, costs the
// answers made from it, which say they could not be read, and the summary is
// still served. A period that is not one of the two is refused, reflecting
// nothing back.
func (s *Server) serveSummary(writer http.ResponseWriter, request *http.Request) {
	period, err := readmodel.ParseSummaryPeriod(request.URL.Query().Get("since"))
	if err != nil {
		refuse(writer, request, http.StatusBadRequest, "the summary counts from today or over the last 7 days: ask with since=today or since=week")
		return
	}
	in := readmodel.SummaryInputs{Period: period}
	if reading, age, err := s.standing.latestWithAge(request.Context()); err != nil {
		in.StandingProblem = err.Error()
	} else if standing, ok := reading.(readmodel.Standing); ok {
		in.Standing, in.StandingHealth = &standing, age.health("the standing")
	}
	if reading, age, err := s.throughput.latestWithAge(request.Context()); err != nil {
		in.ThroughputProblem = err.Error()
	} else if throughput, ok := reading.(readmodel.Throughput); ok {
		in.Throughput, in.ThroughputHealth = &throughput, age.health("the throughput")
	}
	if reading, age, err := s.spend.latestWithAge(request.Context()); err != nil {
		in.SpendProblem = err.Error()
	} else if spend, ok := reading.(readmodel.Spend); ok {
		in.Spend, in.SpendHealth = &spend, age.health("the spend")
	}
	s.serveReading(writer, request, func(context.Context) (any, error) { return readmodel.Summarize(in), nil })
}

// serveWorkItem is one work item as JSON, whole or refused, for the card the
// page opens on it. The id is the rest of the path, and it is checked against
// the tracker's own shape before anything is asked: an id that is not one is
// refused as a path nothing is served at, reflecting nothing, rather than being
// put on a command line. An id the tracker holds nothing under is refused as
// not found, and an item that could not be read at all as unavailable, each
// with its reason and nothing of the read model beside it.
func (s *Server) serveWorkItem(writer http.ResponseWriter, request *http.Request) {
	id := strings.TrimPrefix(request.URL.Path, "/api/items/")
	if !readmodel.ValidWorkItemID(id) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	s.serveReading(writer, request, func(ctx context.Context) (any, error) {
		item, err := s.reader.WorkItem(ctx, id)
		s.placed.onCard(&item)
		return item, err
	})
}

// serveProgramManager is one program manager instance's lane report as JSON,
// whole or refused, for the card the page opens on it. The name is the rest of
// the path and is held to an agent's shape before anything is read, and refused
// as a path nothing is served at, reflecting nothing, where it is not one.
func (s *Server) serveProgramManager(writer http.ResponseWriter, request *http.Request) {
	agent := strings.TrimPrefix(request.URL.Path, "/api/program-managers/")
	if !readmodel.ValidProgramManagerName(agent) {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	s.serveReading(writer, request, func(ctx context.Context) (any, error) { return s.reader.ProgramManagerReport(ctx, agent) })
}

// serveAsset is the page's own script and style, from the binary. They are the
// only script and style the policy allows, and like the shell they are static
// text with nothing of the read model in them.
func (s *Server) serveAsset(writer http.ResponseWriter, request *http.Request) {
	name := strings.TrimPrefix(request.URL.Path, "/")
	content, err := fs.ReadFile(s.assetFiles(), name)
	if err != nil || strings.HasSuffix(name, ".html") {
		refuse(writer, request, http.StatusNotFound, "nothing is served at that path")
		return
	}
	switch {
	case strings.HasSuffix(name, ".css"):
		writer.Header().Set("Content-Type", "text/css; charset=utf-8")
	case strings.HasSuffix(name, ".svg"):
		writer.Header().Set("Content-Type", "image/svg+xml")
	case strings.HasSuffix(name, ".js"):
		writer.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	default:
		writer.Header().Set("Content-Type", "application/octet-stream")
	}
	writer.WriteHeader(http.StatusOK)
	if request.Method != http.MethodHead {
		_, _ = writer.Write(content)
	}
}

// assetFiles is what serveAsset serves, what the backlog and delivery pages
// look for the chart library in, and what the page for one document looks for
// the Markdown library in.
func (s *Server) assetFiles() fs.FS {
	if s.files != nil {
		return s.files
	}
	return assets
}

// firstReadingRetrySeconds is how long a page waits before it asks again for a
// reading whose first build is still under way, sent as Retry-After.
const firstReadingRetrySeconds = 3

// refuseReading is the refusal of a polled reading that cannot be served. A
// first build still under way is not a failure, so its refusal carries
// "first_reading_under_way": true beside the reason and a Retry-After, which is
// what lets a page say the reading is in progress and ask again by itself; any
// other refusal is the failure it is.
func refuseReading(writer http.ResponseWriter, request *http.Request, err error) {
	var underWay firstReadingUnderWay
	if !errors.As(err, &underWay) {
		refuse(writer, request, http.StatusServiceUnavailable, err.Error())
		return
	}
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.Header().Set("Retry-After", strconv.Itoa(firstReadingRetrySeconds))
	writer.WriteHeader(http.StatusServiceUnavailable)
	_ = json.NewEncoder(writer).Encode(map[string]any{"error": err.Error(), "first_reading_under_way": true})
}

// refuse is every refusal: JSON for a caller that asked for it or is at an API
// path, and plain text otherwise. It reflects nothing from the request.
func refuse(writer http.ResponseWriter, request *http.Request, status int, reason string) {
	if strings.HasPrefix(request.URL.Path, "/api/") || strings.Contains(request.Header.Get("Accept"), "application/json") {
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.WriteHeader(status)
		_ = json.NewEncoder(writer).Encode(map[string]string{"error": reason})
		return
	}
	writer.Header().Set("Content-Type", "text/plain; charset=utf-8")
	writer.WriteHeader(status)
	_, _ = fmt.Fprintln(writer, reason)
}
