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

// testServer is a server bound, without a listener, to 127.0.0.1:8760, that
// counts its readings.
func testServer(t *testing.T, read Read) *Server {
	t.Helper()
	server, err := New(read, testToken, time.UTC)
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
		if len(view.Menu) != 4 || len(view.Blocks) != 3 || view.Blocks[1].More != StatusCommand {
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
	for _, path := range []string{"/", "/factories/shop/", "/assets/machinedash.js", "/assets/machinedash.css"} {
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
