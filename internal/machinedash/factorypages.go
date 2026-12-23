package machinedash

// The routes under /factories/<name>: the address without its last slash,
// sent on to the address with it; every other address under it forwarded to
// that factory's own dashboard (forward.go); and, where the factory's pages
// cannot be shown, the one dashboard's own page in their place, saying why in
// the words of section 4 of the design.

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/director"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// readyRest is the factory dashboard's readiness request, which is its
// supervisor's and is never passed on from a browser.
const readyRest = "/api/ready"

func (s *Server) serveFactory(writer http.ResponseWriter, request *http.Request) {
	escaped := strings.TrimPrefix(request.URL.EscapedPath(), FactoriesPrefix)
	id, rest, slash := strings.Cut(escaped, "/")
	if domain.ValidateIdentifier("factory", id) != nil || s.forward == nil {
		refuse(writer, request, http.StatusNotFound, ErrNoPage.Error())
		return
	}
	rest = "/" + rest
	if !slash {
		s.sendOn(writer, request, id)
		return
	}
	switch request.Method {
	case http.MethodGet, http.MethodHead, http.MethodPost:
	default:
		refuse(writer, request, http.StatusMethodNotAllowed, "the one dashboard passes on only what a factory's dashboard answers: reading, and its approve, decline and ask")
		return
	}
	person, signed := s.signIn(request)
	if !signed && (request.Method == http.MethodPost || strings.HasPrefix(rest, "/api/")) {
		refuse(writer, request, http.StatusUnauthorized, "the one dashboard requires its token, as a bearer token")
		return
	}
	if rest == readyRest {
		refuse(writer, request, http.StatusNotFound, "a factory's readiness request is its supervisor's, and the one dashboard does not pass it on")
		return
	}
	unserved, err := s.forward.forward(writer, request, id, rest, person)
	switch {
	case errors.Is(err, ErrNotCovered):
		refuse(writer, request, http.StatusNotFound, ErrNotCovered.Error())
	case errors.Is(err, errTooLarge):
		refuse(writer, request, http.StatusRequestEntityTooLarge, err.Error())
	case err != nil:
		refuse(writer, request, http.StatusBadGateway, id+": "+err.Error())
	case unserved != nil && isPage(request, rest):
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
