package dashboard

// These tests are the evidence for the Design Documents page: its handler and
// the link from the main page that reaches it, the reading it is drawn from
// served to the token alone, and that the page and its script load nothing
// from anywhere else and write every state as words. The page for one
// document, which each name on the tree links to, is held to the same: its
// shell served without the token, its text read at the commit the page's
// reading names and served to the token alone, and an id that names no
// document answered as any path the dashboard does not serve. The tree itself
// is drawn and checked in a browser (browser/tests/documents.spec.js).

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
		Commit: strings.Repeat("a", 40), Due: 2, NeedsUpdate: 1, NeedsReview: 1, Current: 1, Contradicted: 1, Editor: "vscode",
		Documents: []readmodel.DesignDocument{
			{ID: "merge-queue", Title: "The merge queue", Kind: "design", Path: "docs/designs/merge-queue.md", State: doccoverage.StateNeedsReview,
				LateDays: 4, Changes: 3, Finding: "3 commits to the code it covers since it was last checked",
				CompareURL: "https://github.com/o/r/compare/b...a", OpenURL: "vscode://file/state/document-reading-copy/a/docs/designs/merge-queue.md"},
			{ID: "lease", Title: "The lease", Kind: "design", Path: "docs/designs/lease.md", State: doccoverage.StateCurrent},
			{ID: "queue-part", Title: "The queue part", Kind: "part", Path: "docs/parts/queue.md", State: doccoverage.StateNeedsUpdate,
				Finding:        "queue-part contradicts merge-queue",
				Contradictions: []doccoverage.Contradiction{{Lower: "queue-part", Upper: "merge-queue", LowerPassage: "No queue.", UpperPassage: "Every run is queued.", Commit: strings.Repeat("a", 40)}}},
		},
		Overview: "overview",
		Tree: []readmodel.TreeDocument{
			{ID: "overview", Title: "Yoyodyne", Kind: "overview", Path: "docs/overview.md", Level: 0, Limit: 12 << 10, Bytes: 100, Address: "/documents/overview"},
			{ID: "merge-queue", Title: "The merge queue", Kind: "design", Path: "docs/designs/merge-queue.md", Parent: "overview", Level: 2, Limit: 60 << 10, Bytes: 2000, Address: "/documents/merge-queue"},
		},
		Held: []readmodel.HeldDocument{
			{DocumentID: "a-design", WriteID: "document-1.1", Title: "A design", Writer: "architect",
				Next: "waiting on the architect, to tie it to the epic member it serves, withdraw it, or leave it waiting",
				Line: "A design (a-design), written by the architect and confirmed on 2026-12-01; waiting on the architect, to tie it to the epic member it serves, withdraw it, or leave it waiting"},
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
		`id="documents-groups"`, `<ul id="documents-tree"`, `<select id="documents-filter">`,
		`<option value="needs review">`, `<option value="needs update">`, `<option value="either">`,
		`<input id="documents-workable" type="checkbox"> only what can be worked now`,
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
	if !strings.Contains(script, `read("/api/documents", current,`) || !strings.Contains(script, `"(" + reading.due + " due" +`) ||
		!strings.Contains(script, `reading.contradicted + " contradicting another document"`) {
		t.Fatal("the main page's script does not put the number due, and the number contradicting another document, beside the link")
	}
}

func TestServesTheDocumentsReadingToTheTokenAlone(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title"), documents: documentsFixture()})

	response, body := w.get("/api/documents", bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "application/json") {
		t.Fatalf("documents with the token: %d %s", response.StatusCode, body)
	}
	for _, expected := range []string{`"due":2`, `"contradicted":1`, `"contradictions":[{"lower":"queue-part","upper":"merge-queue","lower_passage":"No queue.","upper_passage":"Every run is queued."`, `"held":[{"document_id":"a-design"`, `"says":"A design (a-design), written by the architect`, `"state":"needs review"`, `"state":"current"`, `"late_days":4`, `"changes":3`, `"compare_url":"https://github.com/o/r/compare/b...a"`, `"open_url":"vscode://file/`, `"snapshot":`} {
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
	// gives it.
	for _, state := range doccoverage.States() {
		if !strings.Contains(script, `"`+string(state)+`"`) {
			t.Fatalf("documents.js does not name the state %q in words", state)
		}
	}
	if !strings.Contains(script, `make("span", "document-state", state)`) || !strings.Contains(script, `var noCode = "covers no code";`) {
		t.Fatal("documents.js does not write each state as words")
	}
	// Each name links to the document's own page in a tab of its own, and
	// the script puts no handler on it, so a click with Cmd, Ctrl or the
	// middle button stays the browser's.
	for _, words := range []string{`name.setAttribute("href", each.address);`, `name.setAttribute("target", "_blank");`} {
		if !strings.Contains(script, words) {
			t.Fatalf("documents.js does not carry %s", words)
		}
	}
	if regexp.MustCompile(`name\.addEventListener|preventDefault\(\)[^;]*;[^}]*name`).MatchString(script) || strings.Count(script, "preventDefault") != 2 {
		t.Fatal("documents.js listens on a document's name, or cancels a click other than the two forms'")
	}
	// The documents kept waiting for the epics are a group of their own, drawn
	// above the tree, with their state and who has to act next in words.
	drawn, tree := strings.Index(script, "drawHeld();"), strings.Index(script, "drawTree();")
	if drawn < 0 || tree < 0 || drawn > tree {
		t.Fatal("documents.js does not draw the documents kept waiting above the tree")
	}
	// Each contradiction is quoted beside its document, both passages, and
	// counted in the summary.
	for _, words := range []string{`standing.contradictions || []`, `found.lower_passage`, `found.upper_passage`, `reading.contradicted > 0`} {
		if !strings.Contains(script, words) {
			t.Fatalf("documents.js does not carry %s", words)
		}
	}
	for _, words := range []string{`make("span", "document-state", "kept waiting")`, `make("span", "document-state", "kept by your answer")`, `make("p", "", each.says + ".")`, "reading.held_problem"} {
		if !strings.Contains(script, words) {
			t.Fatalf("documents.js does not carry %s", words)
		}
	}
}

func TestServesThePageForOneDocumentWithoutTheTokenAndItsTextToTheTokenAlone(t *testing.T) {
	t.Parallel()
	reading := documentsFixture()
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading, texts: map[string]string{
		reading.Commit + ":docs/designs/merge-queue.md": "---\nid: merge-queue\nkind: design\n---\n# The merge queue\n\nThe text <as written>.\n",
	}})
	w.server.Product = injected

	response, page := w.get("/documents/merge-queue", nil)
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("the page for one document: %d %s", response.StatusCode, page)
	}
	for _, expected := range []string{`<script src="/assets/document.js"></script>`, `id="document-header"`, `id="document-text"`, `<a class="page-link" href="/documents">`} {
		if !strings.Contains(page, expected) {
			t.Fatalf("the page for one document lacks %q:\n%s", expected, page)
		}
	}
	if strings.Contains(page, "The text") || strings.Contains(page, injected) {
		t.Fatalf("the page for one document carries read-model or unescaped text:\n%s", page)
	}
	if response, _ := w.get("/documents/..%2Fsecret", nil); response.StatusCode != http.StatusNotFound {
		t.Fatalf("a path that is no document id: %d", response.StatusCode)
	}

	// The text is read at the commit the documents reading names, and only
	// with the token.
	if response, body := w.get("/api/documents/merge-queue", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "The text") {
		t.Fatalf("one document without the token: %d %s", response.StatusCode, body)
	}
	response, body := w.get("/api/documents/merge-queue", bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("one document with the token: %d %s", response.StatusCode, body)
	}
	for _, expected := range []string{`"commit":"` + reading.Commit + `"`, `"header":"id: merge-queue\nkind: design"`, `"text":"# The merge queue\n\nThe text \u003cas written\u003e.\n"`, `"path":"docs/designs/merge-queue.md"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("one document lacks %s: %s", expected, body)
		}
	}

	// An id the tree does not hold is answered as any path nothing is served at.
	_, unserved := w.get("/api/nowhere", bearer(w.server.Token()))
	for _, id := range []string{"nobody-wrote-this", "lease"} {
		response, body := w.get("/api/documents/"+id, bearer(w.server.Token()))
		if response.StatusCode != http.StatusNotFound || body != unserved {
			t.Fatalf("an id that names no document in the tree, %s: %d %s, want %s", id, response.StatusCode, body, unserved)
		}
	}
	broken := serve(t, stubReader{failure: errors.New("the target branch could not be read")})
	if response, _ := broken.get("/api/documents/merge-queue", bearer(broken.server.Token())); response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("one document from an unreadable repository: %d", response.StatusCode)
	}
}

func TestThePageForOneDocumentLoadsNothingFromAnywhereElse(t *testing.T) {
	t.Parallel()
	w := serve(t, stubReader{standing: standingWith("title")})
	_, page := w.get("/documents/merge-queue", nil)
	for _, forbidden := range []string{"<script>", "<style", " style=", "onload=", "http://", "https://", "//cdn"} {
		if strings.Contains(page, forbidden) {
			t.Fatalf("the page for one document depends on %q:\n%s", forbidden, page)
		}
	}
	_, script := w.get("/assets/document.js", nil)
	for _, forbidden := range []string{"http://", "https://", ".style.", ".style=", "innerHTML", "eval(", "new Function", "XMLHttpRequest", "WebSocket"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("document.js carries %q", forbidden)
		}
	}
	for _, fetched := range regexp.MustCompile(`fetch\(([^,]*),`).FindAllStringSubmatch(script, -1) {
		if strings.TrimSpace(fetched[1]) != `"/api/documents/" + encodeURIComponent(id)` {
			t.Fatalf("document.js fetches %s, not this origin's reading of one document", fetched[1])
		}
	}
	if !strings.Contains(script, `text("document-text", reading.text);`) {
		t.Fatal("document.js does not write the document's text as text")
	}
}
