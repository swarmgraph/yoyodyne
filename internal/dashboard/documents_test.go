package dashboard

// These tests are the evidence for the Design Documents page: its handler and
// the link from the main page that reaches it, the reading it is drawn from
// served to the token alone, and that the page and its script load nothing
// from anywhere else and write every state as words.

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

func documentsFixture() readmodel.DesignDocuments {
	return readmodel.DesignDocuments{
		Commit: strings.Repeat("a", 40), Due: 1, NeedsReview: 1, Current: 1, Editor: "vscode",
		Documents: []readmodel.DesignDocument{
			{ID: "merge-queue", Title: "The merge queue", Kind: "design", Path: "docs/designs/merge-queue.md", State: doccoverage.StateNeedsReview,
				LateDays: 4, Changes: 3, Finding: "3 commits to the code it covers since it was last checked",
				CompareURL: "https://github.com/o/r/compare/b...a", OpenURL: "vscode://file/state/document-reading-copy/a/docs/designs/merge-queue.md"},
			{ID: "lease", Title: "The lease", Kind: "design", Path: "docs/designs/lease.md", State: doccoverage.StateCurrent},
		},
	}
}

func TestServesTheDocumentsPageWithoutTheTokenAndLinksItFromTheMainPage(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title"), documents: documentsFixture()})
	w.server.Product = injected

	response, body := w.get("/documents", nil)
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("documents page: %d %s", response.StatusCode, body)
	}
	for _, expected := range []string{
		`<main id="page" data-state="signin">`, "state-loading", "state-error", "state-ready",
		`id="documents-groups"`, `<input id="documents-current" type="checkbox">`,
		"Nothing on this page spends anything or changes anything",
		`<a class="page-link" href="/">`, `<script src="/assets/documents.js"></script>`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("the documents page lacks %q:\n%s", expected, body)
		}
	}
	// Static text only: nothing of the reading, and the product escaped.
	if strings.Contains(body, "merge-queue") || strings.Contains(body, injected) {
		t.Fatalf("the documents page carries read-model or unescaped text:\n%s", body)
	}
	if response, _ := w.get("/assets/documents.js", nil); response.StatusCode != http.StatusOK {
		t.Fatalf("documents.js: %d", response.StatusCode)
	}
	if response, _ := w.request(http.MethodPost, "/documents", bearer(w.server.Token())); response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /documents: %d", response.StatusCode)
	}

	// One link from the main page, with a place for the number due beside it.
	_, main := w.get("/", nil)
	if strings.Count(main, `href="/documents"`) != 1 || !regexp.MustCompile(`<a class="page-link" href="/documents">Design Documents</a> <span id="documents-due"></span>`).MatchString(main) {
		t.Fatalf("the main page does not carry one link to the documents page with its count:\n%s", main)
	}
	_, script := w.get("/assets/dashboard.js", nil)
	if !strings.Contains(script, `read("/api/documents", current,`) || !strings.Contains(script, `"(" + reading.due + " due)"`) {
		t.Fatal("the main page's script does not put the number due beside the link")
	}
}

func TestServesTheDocumentsReadingToTheTokenAlone(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title"), documents: documentsFixture()})

	response, body := w.get("/api/documents", bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("documents with the token: %d %s", response.StatusCode, body)
	}
	for _, expected := range []string{`"due":1`, `"state":"needs review"`, `"state":"current"`, `"late_days":4`, `"changes":3`, `"compare_url":"https://github.com/o/r/compare/b...a"`, `"open_url":"vscode://file/`, `"snapshot":`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("the documents reading lacks %s: %s", expected, body)
		}
	}
	if response, body := w.get("/api/documents", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "merge-queue") {
		t.Fatalf("documents without the token: %d %s", response.StatusCode, body)
	}
	broken := serve(t, stubReader{failure: errors.New("the target branch could not be read")})
	if response, body := broken.get("/api/documents", bearer(broken.server.Token())); response.StatusCode != http.StatusServiceUnavailable || strings.Contains(body, "merge-queue") {
		t.Fatalf("documents from an unreadable repository: %d %s", response.StatusCode, body)
	}
}

func TestTheDocumentsPageLoadsNothingFromAnywhereElseAndNamesEveryStateInWords(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})

	_, page := w.get("/documents", nil)
	for _, forbidden := range []string{"<script>", "<style", " style=", "onload=", "http://", "https://", "//cdn"} {
		if strings.Contains(page, forbidden) {
			t.Fatalf("the documents page depends on %q:\n%s", forbidden, page)
		}
	}
	_, script := w.get("/assets/documents.js", nil)
	for _, forbidden := range []string{"http://", "https://", ".style.", ".style=", "innerHTML", "eval(", "new Function", "XMLHttpRequest", "WebSocket"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("documents.js carries %q", forbidden)
		}
	}
	for _, fetched := range regexp.MustCompile(`fetch\(([^,)]*)`).FindAllStringSubmatch(script, -1) {
		if strings.TrimSpace(fetched[1]) != `"/api/documents"` {
			t.Fatalf("documents.js fetches %s, not this origin's documents reading", fetched[1])
		}
	}
	// Every state is written out as its word, beside the colour its class
	// gives it, and current is hidden until asked for.
	for _, state := range doccoverage.States() {
		if !strings.Contains(script, `"`+string(state)+`"`) {
			t.Fatalf("documents.js does not name the state %q in words", state)
		}
	}
	if !strings.Contains(script, `make("span", "document-state", each.state)`) || !strings.Contains(script, `state === "current" && !showCurrent.checked`) {
		t.Fatal("documents.js does not write each state as words, or does not hide current until asked")
	}
}
