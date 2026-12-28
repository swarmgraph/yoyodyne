package dashboard

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// relativeOnThisOrigin is an address a page names relative to itself, so it
// is found under whatever address the page was served from: no scheme, no
// host, and not a path from the root (assets/page-address.js).
func relativeOnThisOrigin(reference string) bool {
	parsed, err := url.Parse(reference)
	return err == nil && parsed.Scheme == "" && parsed.Host == "" && !strings.HasPrefix(reference, "/")
}

// Every page a factory's dashboard serves names its stylesheet, its scripts
// and its links relative to itself, so each is found under the address the
// page was served from: at the dashboard's own root, and under
// /factories/<name>/, where the one dashboard sends a request on with the rest
// of its address. Each page's scripts ask for their readings under the root
// they work out from the page's own address, with the page's depth below it.
func TestEveryPageFindsWhatItNamesUnderTheAddressItWasServedFrom(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title"), documents: documentsFixture()})
	pages := []struct {
		path   string
		script string // the page's own script
		below  string // the folders the page sits below its root, as its script says
	}{
		{"/", "dashboard.js", "0"}, {"/backlog", "backlog.js", "0"}, {"/delivery", "delivery.js", "0"},
		{"/documents", "documents.js", "0"}, {"/documents/merge-queue", "document.js", "1"},
		{"/work-items", "work-items.js", "0"},
	}
	for _, prefix := range []string{"", "/factories/shop"} {
		handler := w.handler
		if prefix != "" {
			handler = http.StripPrefix(prefix, w.handler)
		}
		get := func(path string, token bool) (int, string) {
			t.Helper()
			request := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:"+port+path, nil)
			if token {
				request.Header.Set("Authorization", "Bearer "+w.server.Token())
			}
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, request)
			body, err := io.ReadAll(recorder.Result().Body)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			return recorder.Code, string(body)
		}
		for _, page := range pages {
			served := prefix + page.path
			if prefix != "" && page.path == "/" {
				served = prefix + "/"
			}
			status, body := get(served, false)
			if status != http.StatusOK {
				t.Fatalf("%s: %d, want the page:\n%s", served, status, body)
			}
			base, err := url.Parse("http://127.0.0.1:" + port + served)
			if err != nil {
				t.Fatal(err)
			}
			named := regexp.MustCompile(`(?:src|href)="([^"#][^"]*)"`).FindAllStringSubmatch(body, -1)
			if len(named) == 0 {
				t.Fatalf("%s names nothing to load or follow:\n%s", served, body)
			}
			for _, reference := range named {
				if !relativeOnThisOrigin(reference[1]) {
					t.Fatalf("%s names %q, which is not relative to the page, so it is not found under %s/", served, reference[1], prefix)
				}
				resolved, err := base.Parse(reference[1])
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(resolved.Path, prefix+"/") {
					t.Fatalf("%s names %q, which is %s, outside %s/", served, reference[1], resolved.Path, prefix)
				}
				if status, _ := get(resolved.Path, false); status != http.StatusOK {
					t.Fatalf("%s names %q, which is %s and answers %d", served, reference[1], resolved.Path, status)
				}
				if resolved.Path != prefix+"/assets/"+page.script {
					continue
				}
				// The page's own script: it works out its root from the page's
				// address at the page's depth, and asks for nothing but under it.
				_, script := get(resolved.Path, false)
				if !strings.Contains(script, "var root = pageAddress.root(window.location && window.location.pathname, "+page.below+");") {
					t.Fatalf("%s does not work out the root of %s, %s folders below it", resolved.Path, served, page.below)
				}
				for _, fetched := range regexp.MustCompile(`fetch\(([^,]*),`).FindAllStringSubmatch(script, -1) {
					asked := strings.TrimSpace(fetched[1])
					if !strings.HasPrefix(asked, `root + "api/`) && asked != "pageAddress.under(root" {
						t.Fatalf("%s fetches %s, which is not under the root its page was served from", resolved.Path, asked)
					}
				}
			}
		}
		// A reading the scripts ask for under the root answers there to the token.
		if status, body := get(prefix+"/api/standing", true); status != http.StatusOK {
			t.Fatalf("%s/api/standing: %d:\n%s", prefix, status, body)
		}
	}
}
