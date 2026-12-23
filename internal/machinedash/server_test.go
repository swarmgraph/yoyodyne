package machinedash

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/director"
)

const testToken = "a-token-for-the-test"

// testServer is a server bound, without a listener, to 127.0.0.1:8760, whose
// document trees are those of severalTrees.
func testServer(t *testing.T, read Read) *Server {
	t.Helper()
	return testServerWithTrees(t, read, func(context.Context) (director.DocumentsReport, error) { return severalTrees(), nil })
}

func testServerWithTrees(t *testing.T, read Read, documents ReadDocuments) *Server {
	t.Helper()
	server, err := New(read, documents, testToken, time.UTC)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	server.bound(DefaultBind, DefaultPort)
	return server
}

func get(server *Server, path string, headers map[string]string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodGet, path, nil)
	request.Host = "127.0.0.1:8760"
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	recorder := httptest.NewRecorder()
	server.Handler().ServeHTTP(recorder, request)
	return recorder
}

var bearer = map[string]string{"Authorization": "Bearer " + testToken}

func TestTheViewIsReadAfreshForEachRequestAndCarriesTheMenuAndBlocks(t *testing.T) {
	var reads atomic.Int32
	server := testServer(t, func(context.Context) (director.Report, error) {
		reads.Add(1)
		return twoFactories(), nil
	})
	for range 2 {
		answer := get(server, "/api/view?page=/", bearer)
		if answer.Code != http.StatusOK {
			t.Fatalf("view = %d %s", answer.Code, answer.Body)
		}
		var view View
		if err := json.Unmarshal(answer.Body.Bytes(), &view); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(view.Menu) != 5 || len(view.Blocks) != 3 || view.Blocks[1].More != StatusCommand {
			t.Fatalf("view = %+v", view)
		}
		if policy := answer.Header().Get("Content-Security-Policy"); !strings.Contains(policy, "script-src 'self'") {
			t.Errorf("policy = %q", policy)
		}
	}
	if reads.Load() != 2 {
		t.Errorf("read %d times for two requests, want each request read afresh and nothing kept", reads.Load())
	}
}

func TestEveryRefusalCarriesNothingOfAnyFactory(t *testing.T) {
	server := testServer(t, func(context.Context) (director.Report, error) { return twoFactories(), nil })
	cases := []struct {
		name    string
		path    string
		headers map[string]string
		host    string
		status  int
	}{
		{"no token", "/api/view?page=/", nil, "", http.StatusUnauthorized},
		{"a wrong token", "/api/view?page=/", map[string]string{"Authorization": "Bearer wrong"}, "", http.StatusUnauthorized},
		{"the token in the address", "/api/view?page=/&token=" + testToken, nil, "", http.StatusUnauthorized},
		{"a foreign origin", "/api/view?page=/", map[string]string{"Authorization": "Bearer " + testToken, "Origin": "http://evil.example"}, "", http.StatusForbidden},
		{"a foreign host", "/api/view?page=/", bearer, "evil.example:8760", http.StatusForbidden},
		{"a factory not covered", "/api/view?page=/factories/old/", bearer, "", http.StatusNotFound},
		{"an address that is no page", "/api/view?page=/factories/shop", bearer, "", http.StatusNotFound},
		{"the shell of a page that is none", "/factories/a/b/", nil, "", http.StatusNotFound},
		{"the trees without a token", "/api/view?page=/documents", nil, "", http.StatusUnauthorized},
		{"a document of a factory not covered", "/api/view?page=/factories/old/documents/brief", bearer, "", http.StatusNotFound},
	}
	for _, each := range cases {
		request := httptest.NewRequest(http.MethodGet, each.path, nil)
		request.Host = "127.0.0.1:8760"
		if each.host != "" {
			request.Host = each.host
		}
		for name, value := range each.headers {
			request.Header.Set(name, value)
		}
		answer := httptest.NewRecorder()
		server.Handler().ServeHTTP(answer, request)
		if answer.Code != each.status {
			t.Errorf("%s: status %d, want %d", each.name, answer.Code, each.status)
		}
		for _, id := range []string{"shop", "blog", "calc"} {
			if strings.Contains(answer.Body.String(), id) {
				t.Errorf("%s: the refusal names %s: %s", each.name, id, answer.Body)
			}
		}
	}
	post := httptest.NewRequest(http.MethodPost, "/api/view?page=/", nil)
	post.Host = "127.0.0.1:8760"
	post.Header.Set("Authorization", "Bearer "+testToken)
	answer := httptest.NewRecorder()
	server.Handler().ServeHTTP(answer, post)
	if answer.Code != http.StatusMethodNotAllowed {
		t.Errorf("a post = %d, want it refused: the one dashboard only reads", answer.Code)
	}
}

func TestAFailedReadingShowsNoFactory(t *testing.T) {
	server := testServer(t, func(context.Context) (director.Report, error) {
		return director.Report{}, errors.New("the projects on this machine could not be listed")
	})
	answer := get(server, "/api/view?page=/", bearer)
	if answer.Code != http.StatusBadGateway || !strings.Contains(answer.Body.String(), "could not be listed") {
		t.Errorf("a failed reading = %d %s", answer.Code, answer.Body)
	}
}

func TestTheShellAndItsAssetsAreServedWithoutTheTokenAndHoldNoFactory(t *testing.T) {
	var reads atomic.Int32
	server := testServer(t, func(context.Context) (director.Report, error) {
		reads.Add(1)
		return twoFactories(), nil
	})
	for _, path := range []string{"/", "/documents", "/factories/shop/", "/factories/shop/documents/brief", "/assets/machinedash.js", "/assets/machinedash.css"} {
		answer := get(server, path, nil)
		if answer.Code != http.StatusOK {
			t.Errorf("%s = %d", path, answer.Code)
		}
	}
	page := get(server, "/", nil).Body.String()
	if !strings.Contains(page, `<select id="menu">`) || strings.Contains(page, "<script>") {
		t.Errorf("the shell = %s, want the menu and no inline script", page)
	}
	if reads.Load() != 0 {
		t.Errorf("serving the shell read the factories %d times", reads.Load())
	}
}

func TestListenRefusesAnAddressThatIsNotLoopback(t *testing.T) {
	server := testServer(t, func(context.Context) (director.Report, error) { return director.Report{}, nil })
	if _, err := server.Listen("0.0.0.0", 0); err == nil || !strings.Contains(err.Error(), "not a loopback address") {
		t.Errorf("Listen(0.0.0.0) = %v, want it refused", err)
	}
}

func TestTheTreesPageReadsEveryTreeAfreshForEachRequestBesideTheStatus(t *testing.T) {
	var statuses, trees atomic.Int32
	server := testServerWithTrees(t, func(context.Context) (director.Report, error) {
		statuses.Add(1)
		return twoFactories(), nil
	}, func(context.Context) (director.DocumentsReport, error) {
		trees.Add(1)
		return severalTrees(), nil
	})
	for range 2 {
		answer := get(server, "/api/view?page=/documents", bearer)
		if answer.Code != http.StatusOK {
			t.Fatalf("trees = %d %s", answer.Code, answer.Body)
		}
		var view View
		if err := json.Unmarshal(answer.Body.Bytes(), &view); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if view.Title != DocumentTrees || view.Refresh != TreesRefreshSeconds || len(view.Trees) != 4 || len(view.Menu) != 5 {
			t.Fatalf("view = %+v, want the document trees page with four trees, read again in five minutes", view)
		}
	}
	if statuses.Load() != 2 || trees.Load() != 2 {
		t.Errorf("read the status %d and the trees %d times for two requests, want each read afresh and nothing kept", statuses.Load(), trees.Load())
	}
	get(server, "/api/view?page=/", bearer)
	if trees.Load() != 2 {
		t.Errorf("the All factories page read the trees too")
	}
}

func TestTheTreesPageShowsNoFactoryWhenTheTreesCannotBeListed(t *testing.T) {
	server := testServerWithTrees(t, func(context.Context) (director.Report, error) { return twoFactories(), nil },
		func(context.Context) (director.DocumentsReport, error) {
			return director.DocumentsReport{}, errors.New("the projects on this machine could not be listed")
		})
	answer := get(server, "/api/view?page=/documents", bearer)
	if answer.Code != http.StatusBadGateway || !strings.Contains(answer.Body.String(), "the document trees could not be read") ||
		strings.Contains(answer.Body.String(), "shop") {
		t.Errorf("a failed reading of the trees = %d %s", answer.Code, answer.Body)
	}
}
