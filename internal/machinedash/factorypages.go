package machinedash

// The routes under /factories/<name>: the address without its last slash,
// sent on to the address with it; every other address under it forwarded to
// that factory's own dashboard (forward.go); and, where the factory's pages
// cannot be shown, the one dashboard's own page in their place, saying why in
// the words of section 4 of the design.

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/dashboard/pages"
	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// readyRest is the factory dashboard's readiness request, which is its
// supervisor's and is never passed on from a browser.
const readyRest = "/api/ready"

func (s *Server) serveFactory(writer http.ResponseWriter, request *http.Request) {
	// Every decision below is taken on the address the factory will route on,
	// which is the decoded one, never on the address as the browser wrote it
	// (section 2 of the one-dashboard design): /%61pi/standing is a factory's
	// /api/standing. An address that could read differently once decoded or
	// cleaned is refused before anything else, token or none, and what is
	// forwarded is the decoded address encoded again in the one standard way,
	// so the factory receives exactly the address that was judged.
	if why := ambiguousAddress(request.URL.EscapedPath(), request.URL.Path); why != "" {
		refuse(writer, request, http.StatusBadRequest, "the one dashboard refuses this address because "+why+", which could name another page once a factory decodes it; nothing was sent on")
		return
	}
	id, decoded, slash := strings.Cut(strings.TrimPrefix(request.URL.Path, FactoriesPrefix), "/")
	if domain.ValidateIdentifier("factory", id) != nil || s.forward == nil {
		refuse(writer, request, http.StatusNotFound, ErrNoPage.Error())
		return
	}
	if !slash {
		s.sendOn(writer, request, id)
		return
	}
	decoded = "/" + decoded
	rest := (&url.URL{Path: decoded}).EscapedPath()
	switch request.Method {
	case http.MethodGet, http.MethodHead, http.MethodPost:
	default:
		refuse(writer, request, http.StatusMethodNotAllowed, "the one dashboard passes on only what a factory's dashboard answers: reading, and its approve, decline, answer, ask and judgment")
		return
	}
	person, signed := s.signIn(request)
	if !signed && !shellAddress(request, decoded) {
		refuse(writer, request, http.StatusUnauthorized, "the one dashboard requires its token, as a bearer token")
		return
	}
	if decoded == readyRest || strings.HasPrefix(decoded, readyRest+"/") {
		refuse(writer, request, http.StatusNotFound, "a factory's readiness request is its supervisor's, and the one dashboard does not pass it on")
		return
	}
	unserved, err := s.forward.forward(writer, request, id, rest, person)
	var unknown *notKnown
	switch {
	case errors.As(err, &unknown):
		// Always JSON, whatever address the act was sent to: not_known is what
		// a factory's page reads to say so (assets/page-words.js there).
		writer.Header().Set("Content-Type", "application/json; charset=utf-8")
		writer.WriteHeader(http.StatusBadGateway)
		_ = json.NewEncoder(writer).Encode(map[string]any{"error": unknown.Error(), "not_known": true})
	case errors.Is(err, ErrNotCovered):
		refuse(writer, request, http.StatusNotFound, ErrNotCovered.Error())
	case errors.Is(err, errTooLarge):
		refuse(writer, request, http.StatusRequestEntityTooLarge, err.Error())
	case err != nil:
		refuse(writer, request, http.StatusBadGateway, id+": "+err.Error())
	case unserved != nil && isPage(request, decoded):
		// The one dashboard's own page, whose reading says why.
		writer.Header().Set("Content-Type", "text/html; charset=utf-8")
		content, _ := assets.ReadFile("assets/page.html")
		writer.WriteHeader(http.StatusBadGateway)
		if request.Method != http.MethodHead {
			_, _ = writer.Write(content)
		}
	case unserved != nil:
		refuse(writer, request, http.StatusBadGateway, id+": "+unserved.Why)
	}
}

// ambiguousAddress says why an address could read differently once decoded
// or cleaned, or nothing where it cannot: an encoded slash or backslash, a
// backslash, a "." or ".." part, two slashes together, or a character no
// address carries once decoded.
func ambiguousAddress(escaped, decoded string) string {
	lower := strings.ToLower(escaped)
	switch {
	case strings.Contains(lower, "%2f"):
		return "it carries an encoded slash"
	case strings.Contains(lower, "%5c"), strings.Contains(decoded, "\\"):
		return "it carries a backslash"
	case strings.Contains(decoded, "//"):
		return "it carries two slashes together"
	}
	for _, part := range strings.Split(decoded, "/") {
		if part == "." || part == ".." {
			return "it carries a \"" + part + "\" part"
		}
	}
	for _, r := range decoded {
		if r < 0x20 || r == 0x7f {
			return "it carries a control character"
		}
	}
	return ""
}

// shellAddress is a request the one dashboard forwards without its token: a
// read of one of a factory's page shells or static files, which the factory's
// dashboard serves on its own port to anyone, judged on the decoded address by
// the list of pages that dashboard serves from (internal/dashboard/pages).
// Anything else, a reading or an act, needs the token.
func shellAddress(request *http.Request, decoded string) bool {
	if request.Method != http.MethodGet && request.Method != http.MethodHead {
		return false
	}
	return pages.Is(decoded) || strings.HasPrefix(decoded, pages.Assets)
}

// isPage is a request a browser opens as a page, rather than a reading, an
// act or an asset.
func isPage(request *http.Request, rest string) bool {
	return request.Method != http.MethodPost && !strings.HasPrefix(rest, "/api/") && !strings.HasPrefix(rest, "/assets/")
}

// sendOn answers /factories/<name> with no slash after the name by sending
// the browser on to /factories/<name>/, keeping the query and the method. A
// name the director does not cover is not found, and never sent on.
func (s *Server) sendOn(writer http.ResponseWriter, request *http.Request, id string) {
	covered, err := s.forward.factories.Covers(request.Context(), id)
	if err != nil {
		refuse(writer, request, http.StatusBadGateway, "the factories could not be listed: "+err.Error())
		return
	}
	if !covered {
		refuse(writer, request, http.StatusNotFound, ErrNotCovered.Error())
		return
	}
	target := FactoryPath(id)
	if request.URL.RawQuery != "" {
		target += "?" + request.URL.RawQuery
	}
	writer.Header().Set("Location", target)
	writer.WriteHeader(http.StatusPermanentRedirect)
}

// unserved puts on a factory's page why its own pages cannot be shown here,
// where they cannot. A factory stopped or not readable keeps the director's
// words for it, and is not asked.
func (s *Server) unserved(ctx context.Context, report director.Report, page Page, view *View) {
	if s.forward == nil {
		return
	}
	for _, factory := range report.Factories {
		if factory.ID != page.Factory || needsCommand(factory.State) || factory.State == director.EarlierHome {
			continue
		}
		if why := s.forward.served(ctx, factory.ID); why != nil {
			view.Factory = unservedPage(factory, page.Document, *why)
		}
	}
}

// unservedPage says why a factory's pages cannot be shown here, and what to
// run instead: its own dashboard, where its build or its setting cannot serve
// the one dashboard, or `yoyo director status` where its dashboard is not
// answering.
func unservedPage(factory director.Factory, document string, why Unserved) *FactoryPage {
	page := &FactoryPage{ID: factory.ID, Lines: []string{factory.ID + ": " + why.Why + "."}}
	if !why.Cannot {
		page.Lines = append(page.Lines, "Its state, from its status, is "+factory.StateSays+". This command shows more:")
		page.Command = StatusCommand
		return page
	}
	where := "in " + factory.Directory
	if factory.Directory == "" {
		where = "in its checkout"
	}
	if document != "" {
		page.Lines = append(page.Lines, "The page for "+document+" is at /documents/"+document+" on its own dashboard.")
	}
	page.Lines = append(page.Lines, "Open its own dashboard by running this command "+where+":")
	page.Command = OwnDashboardCommand
	return page
}
