package machinedash

// Forwarding a factory's pages and acts to that factory's own dashboard
// (docs/designs/one-dashboard.md, sections 2 to 4).
//
// A request for /factories/<name>/... is sent to the loopback port the
// factory's dashboard serves the one dashboard on, with /factories/<name> taken
// off the front of its address and the rest of the address and its body as
// they came. The browser's token is replaced by the factory's secret, Host is
// 127.0.0.1:<port>, and the name of the person whose own token was accepted is
// put in PersonHeader, after any header of that name the browser sent is
// removed; a request made with the shared token carries no name, so every act
// it asks for is refused by the factory. Origin, cookies and the referrer are
// left off: the factory's port refuses any Origin, and the one dashboard has
// already checked the browser's against its own address.
//
// The body is copied, never parsed, so a request can be sent again once. A
// reading, a GET or a HEAD, is sent again after any failure. Every other
// request is an act, sent again only where it is certain the factory did
// nothing with the first: it refused the secret, which it does before it looks
// at anything else, or no connection to its port could be opened. After any
// other failure the factory may have taken the act, so it is not sent again,
// and the answer says that this is not known (notKnown). Only the answer's
// status is read, to see a refused secret; the answer goes back with its
// headers and body as they came.
//
// Where the factory listens is asked of the factory itself, through its own
// `yoyo dashboard address --json`, run the one way the director reaches a
// factory (Reaching). The answer is kept in memory only, and asked for again
// after a refused secret or any other failure. What became of the
// last request to each factory is kept beside it, also in memory only, so the
// page the one dashboard draws in its place can say why.
//
// Each forwarded request, asking for the address included, has ForwardLimit,
// and nothing one factory's request waits on is held while another factory's
// runs, so one slow factory holds up no other. The one dashboard takes no act
// of its own and keeps no record of acts: each act is checked and recorded by
// the factory it reaches.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
)

// ForwardLimit is how long one forwarded request may take.
const ForwardLimit = 30 * time.Second

// PersonHeader names the person whose own token the one dashboard accepted.
// It is the factory dashboard's name for it (internal/dashboard/machine.go);
// it is written out here because the one dashboard reaches each factory only
// through that factory's own commands and dashboard, and shares none of its
// code but the list of pages a browser may open (internal/dashboard/pages).
const PersonHeader = "X-Yoyodyne-Person"

// maxForwardBody bounds a body copied to be sent again. A factory accepts an
// act of at most 16 KiB, so nothing it would take is near it.
const maxForwardBody = 1 << 20

// AddressCommand is the command a factory answers where its dashboard serves
// the one dashboard.
const AddressCommand = "yoyo dashboard address"

// OwnDashboardCommand opens a factory's own dashboard, run in that factory.
const OwnDashboardCommand = "yoyo dashboard"

// Address is a factory's answer to `yoyo dashboard address --json`.
type Address struct {
	Serving   bool      `json:"serving"`
	Why       string    `json:"why,omitempty"`
	Port      int       `json:"port,omitempty"`
	Secret    string    `json:"secret,omitempty"`
	Build     string    `json:"build,omitempty"`
	StartedAt time.Time `json:"started_at,omitzero"`
	// Older is a factory whose build does not know the command at all.
	Older bool `json:"-"`
}

// Factories is how the one dashboard finds a factory's dashboard: whether the
// director covers a factory, and where its dashboard serves the one dashboard.
// Address answers ErrNotCovered for a factory the director does not cover.
type Factories interface {
	Covers(ctx context.Context, id string) (bool, error)
	Address(ctx context.Context, id string) (Address, error)
}

// Unserved is why a factory's own pages cannot be shown here. Cannot is a
// factory whose build does not know AddressCommand or whose dashboard is not
// serving the one dashboard, and its page names OwnDashboardCommand; otherwise
// its dashboard is not answering.
type Unserved struct {
	Cannot bool
	Why    string
}

// forwarder is what the one dashboard holds of each factory, in memory only.
type forwarder struct {
	factories Factories
	client    *http.Client
	limit     time.Duration
	// bound gives one forwarded request its time limit. Only a test replaces
	// it, to end the limit at a moment it chooses rather than by the clock.
	bound func(context.Context) (context.Context, context.CancelFunc)

	lock   sync.Mutex
	known  map[string]Address
	failed map[string]Unserved
}

func newForwarder(factories Factories) *forwarder {
	f := &forwarder{
		factories: factories,
		// A redirect from a factory goes back to the browser as it came.
		// No proxy is ever asked, whatever the environment says: the factory
		// is on this machine's loopback.
		client: &http.Client{
			Transport:     &http.Transport{Proxy: nil, MaxIdleConnsPerHost: 4, IdleConnTimeout: 90 * time.Second},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		limit:  ForwardLimit,
		known:  map[string]Address{},
		failed: map[string]Unserved{},
	}
	f.bound = func(ctx context.Context) (context.Context, context.CancelFunc) {
		return context.WithTimeout(ctx, f.limit)
	}
	return f
}

// address is the factory's address as last read, or read now.
func (f *forwarder) address(ctx context.Context, id string, fresh bool) (Address, *Unserved, error) {
	f.lock.Lock()
	known, found := f.known[id]
	f.lock.Unlock()
	if found && !fresh {
		return known, nil, nil
	}
	f.forget(id)
	read, err := f.factories.Address(ctx, id)
	if errors.Is(err, ErrNotCovered) {
		return Address{}, nil, err
	}
	var unserved *Unserved
	switch {
	case err != nil:
		unserved = &Unserved{Why: "where its dashboard listens could not be read with `" + AddressCommand + "`: " + err.Error()}
	case read.Older:
		unserved = &Unserved{Cannot: true, Why: "its build does not know `" + AddressCommand + "`, so its pages cannot be shown here"}
	case !read.Serving:
		unserved = &Unserved{Cannot: true, Why: "its dashboard is not serving the one dashboard: " + read.Why}
	case read.Port <= 0 || read.Port > 65535 || strings.TrimSpace(read.Secret) == "":
		unserved = &Unserved{Why: "its `" + AddressCommand + "` answered with no port or no secret"}
	}
	f.lock.Lock()
	defer f.lock.Unlock()
	if unserved != nil {
		f.failed[id] = *unserved
		return Address{}, unserved, nil
	}
	f.known[id] = read
	return read, nil, nil
}

func (f *forwarder) forget(id string) {
	f.lock.Lock()
	delete(f.known, id)
	f.lock.Unlock()
}

// served is why the factory's pages cannot be shown here, as the last request
// to it found, or nil where they can. A factory not asked yet is asked now.
func (f *forwarder) served(ctx context.Context, id string) *Unserved {
	f.lock.Lock()
	failure, failed := f.failed[id]
	_, known := f.known[id]
	f.lock.Unlock()
	if failed {
		return &failure
	}
	if known {
		return nil
	}
	_, unserved, err := f.address(ctx, id, false)
	if err != nil {
		return &Unserved{Why: err.Error()}
	}
	return unserved
}

// notKnown is an act a factory may or may not have taken: its dashboard stopped
// answering once the act could have reached it.
type notKnown struct {
	id  string
	err error
}

func (n *notKnown) Error() string {
	err := n.err
	// The words around the error already say what was asked and of whom.
	var asked *url.Error
	if errors.As(err, &asked) {
		err = asked.Err
	}
	return "It is not known whether " + n.id + " took this. Its dashboard stopped answering before it replied. The error was: " + err.Error()
}

// errSecretRefused is a factory's dashboard refusing the secret, which it does
// before it looks at anything else in a request.
var errSecretRefused = errors.New("it refused the secret its own `" + AddressCommand + "` gave")

// forward sends the request on to the factory and writes its answer back, or
// answers why it could not, with nothing written: a notKnown error where the
// factory may have taken the act.
func (f *forwarder) forward(writer http.ResponseWriter, request *http.Request, id, rest, person string) (*Unserved, error) {
	ctx, cancel := f.bound(request.Context())
	defer cancel()
	var body []byte
	if request.Body != nil {
		copied, err := io.ReadAll(io.LimitReader(request.Body, maxForwardBody+1))
		if err != nil {
			return nil, fmt.Errorf("the request's body could not be copied: %w", err)
		}
		if len(copied) > maxForwardBody {
			return nil, errTooLarge
		}
		body = copied
	}
	address, unserved, err := f.address(ctx, id, false)
	if err != nil || unserved != nil {
		return unserved, err
	}
	reading := request.Method == http.MethodGet || request.Method == http.MethodHead
	answer, nothingDone, tryErr := f.try(ctx, request, address, rest, person, body)
	if tryErr != nil && (reading || nothingDone) {
		// The factory's dashboard may have restarted, so its address is asked
		// for again.
		address, unserved, err = f.address(ctx, id, true)
		if err != nil || unserved != nil {
			return unserved, err
		}
		answer, nothingDone, tryErr = f.try(ctx, request, address, rest, person, body)
	}
	if tryErr != nil {
		f.forget(id)
		failure := Unserved{Why: "its dashboard is not answering: " + tryErr.Error()}
		f.lock.Lock()
		f.failed[id] = failure
		f.lock.Unlock()
		if !reading && !nothingDone {
			return nil, &notKnown{id: id, err: tryErr}
		}
		return &failure, nil
	}
	defer answer.Body.Close()
	f.lock.Lock()
	delete(f.failed, id)
	f.lock.Unlock()
	header := writer.Header()
	for name, values := range answer.Header {
		header[name] = append([]string(nil), values...)
	}
	writer.WriteHeader(answer.StatusCode)
	_, _ = io.Copy(writer, answer.Body)
	return nil, nil
}

var errTooLarge = errors.New("the request's body is larger than any factory accepts")

// dropped are the browser's headers never sent on to a factory. The two
// idempotency keys are among them because Go's web client sends a POST that
// carries either again by itself when a connection breaks.
var dropped = map[string]bool{
	"Authorization": true, "Cookie": true, "Origin": true, "Referer": true, PersonHeader: true,
	"Connection": true, "Keep-Alive": true, "Proxy-Authorization": true, "Proxy-Connection": true,
	"Te": true, "Trailer": true, "Transfer-Encoding": true, "Upgrade": true,
	"Idempotency-Key": true, "X-Idempotency-Key": true,
}

// try sends the request once. Where it fails, nothingDone is whether it is
// certain that the factory did nothing with it: it refused the secret, or no
// connection to its port could be opened. A connection the client gave up on
// before writing to it is followed by a new one, so a failure to open that one
// counts too.
func (f *forwarder) try(ctx context.Context, request *http.Request, address Address, rest, person string, body []byte) (answer *http.Response, nothingDone bool, err error) {
	host := "127.0.0.1:" + strconv.Itoa(address.Port)
	target := "http://" + host + rest
	if request.URL.RawQuery != "" {
		target += "?" + request.URL.RawQuery
	}
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	connected := false
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { connected = true }})
	out, err := http.NewRequestWithContext(ctx, request.Method, target, reader)
	if err != nil {
		return nil, true, err
	}
	for name, values := range request.Header {
		if !dropped[http.CanonicalHeaderKey(name)] {
			out.Header[name] = append([]string(nil), values...)
		}
	}
	out.Host = host
	out.Header.Set("Authorization", "Bearer "+address.Secret)
	if person != "" {
		out.Header.Set(PersonHeader, person)
	}
	answer, err = f.client.Do(out)
	if err != nil {
		var opening *net.OpError
		return nil, !connected || (errors.As(err, &opening) && opening.Op == "dial"), err
	}
	if answer.StatusCode == http.StatusUnauthorized {
		answer.Body.Close()
		return nil, true, errSecretRefused
	}
	return answer, false, nil
}

// Reaching finds each factory the director's one way: the projects through
// `yoyo project list --json`, those the director's configuration covers, and
// the factory's own `yoyo dashboard address --json`, run with the binary and
// configuration Reach finds for it.
type Reaching struct {
	Reader director.Reader
	Load   func(home string) (director.Config, error)
}

func (r Reaching) project(ctx context.Context, id string) (director.Project, bool, error) {
	listing, err := r.Reader.Projects(ctx)
	if err != nil {
		return director.Project{}, false, err
	}
	config, err := r.Load(listing.Home)
	if err != nil {
		return director.Project{}, false, err
	}
	covered, _ := director.Cover(listing, config)
	for _, project := range covered {
		if project.ID == id {
			return project, true, nil
		}
	}
	return director.Project{}, false, nil
}

// Covers is whether the director covers the factory.
func (r Reaching) Covers(ctx context.Context, id string) (bool, error) {
	_, found, err := r.project(ctx, id)
	return found, err
}

// Address asks the factory where its dashboard serves the one dashboard.
func (r Reaching) Address(ctx context.Context, id string) (Address, error) {
	project, found, err := r.project(ctx, id)
	if err != nil {
		return Address{}, err
	}
	if !found {
		return Address{}, ErrNotCovered
	}
	reached, unreachable := r.Reader.Reach(project)
	if unreachable != "" {
		return Address{}, errors.New(unreachable)
	}
	limit := ForwardLimit
	if deadline, set := ctx.Deadline(); set {
		limit = time.Until(deadline)
	}
	out, err := r.Reader.Command(ctx, reached, limit, "dashboard", "address", "--json")
	if err != nil {
		if olderBuild(err) {
			return Address{Older: true}, nil
		}
		return Address{}, err
	}
	var address Address
	if err := json.Unmarshal(out, &address); err != nil {
		return Address{}, fmt.Errorf("its answer could not be read: %v", err)
	}
	return address, nil
}

// olderBuild is the refusal a build from before `yoyo dashboard address` gives
// it: that build reads `address` as an argument its dashboard command does not
// take, and stops before it starts anything.
func olderBuild(err error) bool {
	return strings.Contains(err.Error(), "dashboard does not accept positional arguments")
}
