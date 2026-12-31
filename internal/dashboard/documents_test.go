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
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
	"github.com/mason-bryant/yoyodyne/internal/outsidefile"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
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
		`<a class="page-link" href="./">`, `<script src="assets/page-address.js"></script>`, `<script src="assets/documents.js"></script>`,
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
	if strings.Count(main, `href="documents"`) != 1 || !regexp.MustCompile(`<a class="page-link" href="documents">Design Documents</a> <span id="documents-due"></span>`).MatchString(main) {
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
		if strings.TrimSpace(fetched[1]) != `root + "api/documents"` {
			t.Fatalf("documents.js fetches %s, not this origin's documents reading", fetched[1])
		}
	}
	// Every state a document can be filtered by is named, and its labels are
	// the read model's words.
	for _, state := range doccoverage.States() {
		if !strings.Contains(script, `"`+string(state)+`"`) {
			t.Fatalf("documents.js does not name the state %q in words", state)
		}
	}
	if !strings.Contains(script, `pageWords.label(label)`) || !strings.Contains(script, `var noCode = "covers no code";`) {
		t.Fatal("documents.js does not draw the read model's labels, or does not name a document covering no code")
	}
	// Each name links to the document's own page in a tab of its own, and
	// the script puts no handler on it, so a click with Cmd, Ctrl or the
	// middle button stays the browser's.
	for _, words := range []string{`name.setAttribute("href", pageAddress.under(root, each.address));`, `name.setAttribute("target", "_blank");`} {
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
	for _, words := range []string{`pageWords.stateWord("kept waiting", "waiting")`, `pageWords.stateWord("kept by your answer", "waiting")`, `make("p", "", each.says + ".")`, "reading.held_problem"} {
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
	for _, expected := range []string{`<script src="../assets/page-address.js"></script>`, `<script src="../assets/document.js"></script>`, `id="document-header"`, `id="document-text"`, `<a class="page-link" href="../documents">`} {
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
	for _, expected := range []string{`"commit":"` + reading.Commit + `"`, `"header":"id: merge-queue\nkind: design"`, `"text":"# The merge queue\n\nThe text \u003cas written\u003e.\n"`, `"path":"docs/designs/merge-queue.md"`,
		// Every document in the tree by its path, which the page resolves the
		// text's links against rather than working anything out itself.
		`"documents":[{"path":"docs/overview.md","id":"overview","address":"/documents/overview"},{"path":"docs/designs/merge-queue.md","id":"merge-queue","address":"/documents/merge-queue"}`} {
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

// Search covers every document in the tree, worked out on the server at the
// commit the documents reading names, and only with the token: a word only
// another document's text holds finds that document, with its passage quoted.
func TestSearchesEveryDocumentsTextToTheTokenAlone(t *testing.T) {
	t.Parallel()
	reading := documentsFixture()
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading, texts: map[string]string{
		reading.Commit + ":docs/overview.md":            "---\nid: overview\nkind: overview\n---\n# Yoyodyne\n\nNothing here.\n",
		reading.Commit + ":docs/designs/merge-queue.md": "---\nid: merge-queue\nkind: design\n---\n# The merge queue\n\nOne promotion holds the lease.\n",
	}})
	if response, body := w.get("/api/document-search?words=lease", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "promotion") {
		t.Fatalf("search without the token: %d %s", response.StatusCode, body)
	}
	response, body := w.get("/api/document-search?words=LEASE", bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK {
		t.Fatalf("search with the token: %d %s", response.StatusCode, body)
	}
	for _, expected := range []string{`"commit":"` + reading.Commit + `"`, `"searched":2`,
		`"found":[{"id":"merge-queue","title":"The merge queue","kind":"design","address":"/documents/merge-queue","in_title":false,"matches":1,"passages":["One promotion holds the lease."]}]`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("the search lacks %s: %s", expected, body)
		}
	}
	if response, _ := w.get("/api/document-search?words="+strings.Repeat("a", readmodel.MaxSearchWordsBytes+1), bearer(w.server.Token())); response.StatusCode != http.StatusBadRequest {
		t.Fatalf("overlong words: %d", response.StatusCode)
	}
	broken := serve(t, stubReader{failure: errors.New("the target branch could not be read")})
	if response, _ := broken.get("/api/document-search?words=lease", bearer(broken.server.Token())); response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("search of an unreadable repository: %d", response.StatusCode)
	}
}

// What a passage connects to is read to the token alone, and a key naming
// nothing the reading holds is refused without naming it back.
func TestWhatAPassageConnectsToIsReadBehindTheToken(t *testing.T) {
	t.Parallel()
	reading := documentsFixture()
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading, texts: map[string]string{
		reading.Commit + ":docs/overview.md":            "---\nid: overview\nkind: overview\n---\n# Yoyodyne\n\nSee [the queue](designs/merge-queue.md).\n",
		reading.Commit + ":docs/designs/merge-queue.md": "---\nid: merge-queue\nkind: design\n---\n# The merge queue\n\nOne promotion holds the lease.\n",
	}})
	address := passageLinksPath + "?at=" + url.QueryEscape("passage:overview#yoyodyne/1")
	if response, body := w.get(address, nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "queue") {
		t.Fatalf("without the token: %d %s", response.StatusCode, body)
	}
	response, body := w.get(address, bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.Contains(body, `"commit":"`+reading.Commit+`"`) ||
		!strings.Contains(body, `"name":"The merge queue (design), the whole document","address":"/documents/merge-queue"`) {
		t.Fatalf("with the token: %d %s", response.StatusCode, body)
	}
	for at, want := range map[string]int{"": http.StatusBadRequest, strings.Repeat("a", maxLinkKeyBytes+1): http.StatusBadRequest,
		"passage:overview#yoyodyne/9": http.StatusNotFound, "document:%3Cb%3E": http.StatusNotFound} {
		if response, body := w.get(passageLinksPath+"?at="+url.QueryEscape(at), bearer(w.server.Token())); response.StatusCode != want || strings.Contains(body, "yoyodyne/9") {
			t.Fatalf("%.40q: %d %s, want %d", at, response.StatusCode, body, want)
		}
	}
	broken := serve(t, stubReader{failure: errors.New("the target branch could not be read")})
	if response, _ := broken.get(address, bearer(broken.server.Token())); response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("an unreadable repository: %d", response.StatusCode)
	}
}

// What a change to a passage would affect is read to the token alone, for one
// passage at a time, and a document or passage the reading does not hold is
// refused without naming it back.
func TestWhatAChangeWouldAffectIsReadBehindTheToken(t *testing.T) {
	t.Parallel()
	reading := documentsFixture()
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading,
		overlaps: map[string]readmodel.WaitingOverlaps{"overview": {Waiting: 1, Work: []readmodel.OverlappedWork{{ID: "yoyodyne-1", Title: "Hold one lease", Why: "the document names this item"}}}},
		texts: map[string]string{
			reading.Commit + ":docs/overview.md":            "---\nid: overview\nkind: overview\n---\n# Yoyodyne\n\nOne change lands at a time.\n",
			reading.Commit + ":docs/designs/merge-queue.md": "---\nid: merge-queue\nkind: design\n---\n# The merge queue\n\n## The ruling\n\nIt serves [the overview](../overview.md#yoyodyne).\n",
		}})
	const address = "/api/documents/overview/impact?passage=yoyodyne/1"
	if response, body := w.get(address, nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "lease") {
		t.Fatalf("without the token: %d %s", response.StatusCode, body)
	}
	response, body := w.get(address, bearer(w.server.Token()))
	for _, expected := range []string{`"commit":"` + reading.Commit + `"`, `"says":"A change to this passage would affect 1 agreed passage and 1 admitted work item."`,
		`“It serves the overview.”","why":"It links to the section this passage is in.","address":"/documents/merge-queue#the-ruling/1"`, `"name":"Work already admitted: Hold one lease (yoyodyne-1)"`} {
		if response.StatusCode != http.StatusOK || !strings.Contains(body, expected) {
			t.Fatalf("with the token: %d %s lacks %s", response.StatusCode, body, expected)
		}
	}
	for at, want := range map[string]int{"overview/impact": http.StatusBadRequest, "overview/impact?passage=%3Cb%3E": http.StatusBadRequest,
		"overview/impact?passage=elsewhere/7": http.StatusNotFound, "nobody/impact?passage=yoyodyne/1": http.StatusNotFound, "..%2Fx/impact?passage=yoyodyne/1": http.StatusNotFound} {
		if response, body := w.get("/api/documents/"+at, bearer(w.server.Token())); response.StatusCode != want || strings.Contains(body, "elsewhere") || strings.Contains(body, "nobody") {
			t.Fatalf("%s: %d %s, want %d", at, response.StatusCode, body, want)
		}
	}
	if response, _ := w.request(http.MethodPost, address, bearer(w.server.Token())); response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", response.StatusCode)
	}
	broken := serve(t, stubReader{failure: errors.New("the target branch could not be read")})
	if response, _ := broken.get(address, bearer(broken.server.Token())); response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("an unreadable repository: %d", response.StatusCode)
	}
}

// What changed in a document is read to the token alone, at the commit the
// latest reading names, and an id naming no document is refused as a path the
// dashboard does not serve.
func TestWhatChangedInADocumentIsReadBehindTheToken(t *testing.T) {
	t.Parallel()
	reading := documentsFixture()
	const header = "---\nid: merge-queue\nkind: design\n---\n# The merge queue\n\n"
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading,
		landings: map[string][]doccoverage.Commit{"docs/designs/merge-queue.md": {{ID: "two"}, {ID: "one"}}},
		texts: map[string]string{
			"two:docs/designs/merge-queue.md": header + "One promotion holds the lease.\n",
			"one:docs/designs/merge-queue.md": header + "One promotion holds a lock.\n",
		}})
	address := documentChangesPath + "?document="
	if response, body := w.get(address+"merge-queue", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "promotion") {
		t.Fatalf("without the token: %d %s", response.StatusCode, body)
	}
	response, body := w.get(address+"merge-queue", bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.Contains(body, `"commit":"`+reading.Commit+`"`) ||
		!strings.Contains(body, `{"what":"reworded","heading":"The merge queue","before":"One promotion holds a lock.","after":"One promotion holds the lease.","passage":"the-merge-queue/1"}`) {
		t.Fatalf("with the token: %d %s", response.StatusCode, body)
	}
	for id, want := range map[string]int{"": http.StatusBadRequest, "../secret": http.StatusBadRequest, "nobody": http.StatusNotFound} {
		if response, body := w.get(address+url.QueryEscape(id), bearer(w.server.Token())); response.StatusCode != want || id != "" && strings.Contains(body, id) {
			t.Fatalf("%q: %d %s, want %d", id, response.StatusCode, body, want)
		}
	}
	if response, _ := w.request(http.MethodPost, address+"merge-queue", bearer(w.server.Token())); response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", response.StatusCode)
	}
}

// What became of a passage's edits is served to the token alone, as the
// document's text is.
func TestWhatBecameOfAPassagesEditsIsReadBehindTheToken(t *testing.T) {
	t.Parallel()
	reading := documentsFixture()
	text := func(revision, term string) string {
		return "---\nid: merge-queue\nkind: design\ntitle: The merge queue\nstatus: active\nrevision: " + revision + "\n---\n# The merge queue\n\n## Decision\n\n- One promotion holds a " + term + ".\n"
	}
	const path = "docs/designs/merge-queue.md"
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading,
		landings: map[string][]doccoverage.Commit{path: {{ID: "two"}, {ID: "one"}}},
		texts:    map[string]string{reading.Commit + ":" + path: text("2", "lease"), "two:" + path: text("2", "lease"), "one:" + path: text("1", "lock")}})
	address := func(id, passage string) string {
		return "/api/documents/" + id + "/outcomes?passage=" + url.QueryEscape(passage)
	}
	const rule = "decision/1"
	if response, body := w.get(address("merge-queue", rule), nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "promotion") {
		t.Fatalf("without the token: %d %s", response.StatusCode, body)
	}
	response, body := w.get(address("merge-queue", rule), bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.Contains(body, `"commit":"`+reading.Commit+`"`) ||
		!strings.Contains(body, `"after":"One promotion holds a lease.","state":"before-outcomes"`) {
		t.Fatalf("with the token: %d %s", response.StatusCode, body)
	}
	for asked, want := range map[string]int{address("nobody", rule): http.StatusNotFound, address("merge-queue", "rules/9"): http.StatusNotFound, address("merge-queue", "x"): http.StatusBadRequest} {
		if response, body := w.get(asked, bearer(w.server.Token())); response.StatusCode != want {
			t.Fatalf("%s: %d %s, want %d", asked, response.StatusCode, body, want)
		}
	}
}

// The work that carries out a passage, what the passage said at a revision, and
// the document's flagged work are served to the token alone.
func TestThePassagesDeliveryIsReadBehindTheToken(t *testing.T) {
	t.Parallel()
	reading := documentsFixture()
	const path = "docs/designs/merge-queue.md"
	text := func(revision, words string) string {
		return "---\nid: merge-queue\nkind: design\ntitle: The merge queue\npassages:\n    - id: p1.1\n      at: decision/1\n      words: One promotion holds\n      changed: " + revision +
			"\nstatus: active\nrevision: " + revision + "\nchanged:\n    action: amended\n    by: architect\n    at: 2026-12-0" + revision + "T10:00:00Z\n    reason: why\n---\n# The merge queue\n\n## Decision\n\n- One promotion holds a " + words + ".\n"
	}
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading,
		work:     []beads.WorkItem{{ID: "ex-1", Title: "Hold one lease", Status: "open", Notes: "Serves passage: merge-queue p1.1 at revision 1"}},
		landings: map[string][]doccoverage.Commit{path: {{ID: "two"}, {ID: "one"}}},
		texts:    map[string]string{reading.Commit + ":" + path: text("2", "lease"), "two:" + path: text("2", "lease"), "one:" + path: text("1", "lock")}})
	const address = "/api/documents/merge-queue/delivery"
	for asked, expected := range map[string]string{
		address + "?passage=p1.1":                    `"title":"Hold one lease"`,
		address + "?passage=decision/1":              `"says":"Recorded by the work item, at revision 1."`,
		address + "?passage=p1.1&revision=1":         `"words":"One promotion holds a lock.","says":"Its words have changed since."`,
		address:                                      `"state":"Based on an older revision"`,
		"/api/documents/merge-queue/change-outcomes": `"landings":{"one":[],"two":[{"agreed":true,"edit":{"revision":2,`,
	} {
		if response, body := w.get(asked, nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "lease") {
			t.Fatalf("%s without the token: %d %s", asked, response.StatusCode, body)
		}
		if response, body := w.get(asked, bearer(w.server.Token())); response.StatusCode != http.StatusOK || !strings.Contains(body, expected) {
			t.Fatalf("%s with the token: %d %s lacks %s", asked, response.StatusCode, body, expected)
		}
		if response, _ := w.request(http.MethodPost, asked, bearer(w.server.Token())); response.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("POST %s: %d", asked, response.StatusCode)
		}
	}
	for asked, want := range map[string]int{
		"/api/documents/nobody/delivery?passage=p1.1": http.StatusNotFound, "/api/documents/nobody/delivery": http.StatusNotFound, "/api/documents/nobody/change-outcomes": http.StatusNotFound,
		address + "?passage=p9.9": http.StatusNotFound, address + "?passage=x": http.StatusBadRequest, address + "?revision=1": http.StatusBadRequest,
		address + "?passage=p1.1&revision=-1": http.StatusBadRequest, address + "?passage=p1.1&revision=x": http.StatusBadRequest,
		address + "?passage=decision/1&revision=1": http.StatusBadRequest,
	} {
		if response, body := w.get(asked, bearer(w.server.Token())); response.StatusCode != want {
			t.Fatalf("%s: %d %s, want %d", asked, response.StatusCode, body, want)
		}
	}
}

func TestTheWordsBesidePassagesAreReadBehindTheTokenAndHeldForOneReading(t *testing.T) {
	t.Parallel()
	reading := documentsFixture()
	at := slices.IndexFunc(reading.Tree, func(line readmodel.TreeDocument) bool { return line.ID == "merge-queue" })
	line := &reading.Tree[at]
	line.Labels = doccoverage.Labels(line.Kind, "partly built", false, false, "")
	line.Mark = &doccoverage.Mark{Read: &doccoverage.MarkReading{Commit: "one", Passages: map[string]string{"p1.1": "built"}}}
	text := "---\nid: merge-queue\nkind: design\ntitle: The merge queue\npassages:\n    - id: p1.1\n      at: decision/1\n      words: One promotion holds\n      changed: 1\nstatus: active\nrevision: 1\nchanged:\n    action: amended\n    by: architect\n    at: 2026-12-01T10:00:00Z\n    reason: why\n---\n# The merge queue\n\n## Decision\n\n- One promotion holds a lease.\n"
	texts := map[string]string{reading.Commit + ":" + line.Path: text, "one:" + line.Path: text}
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading, landings: map[string][]doccoverage.Commit{line.Path: {{ID: "one"}}}, texts: texts})
	const address = "/api/documents/merge-queue/words"
	if response, body := w.get(address, nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "Built") {
		t.Fatalf("without the token: %d %s", response.StatusCode, body)
	}
	for range 2 {
		response, body := w.get(address, bearer(w.server.Token()))
		if response.StatusCode != http.StatusOK || !strings.Contains(body, `"word":"Built"`) || !strings.Contains(body, `"counts":"1 built"`) {
			t.Fatalf("%d %s", response.StatusCode, body)
		}
		// The second answer is the one held, so it needs no text.
		clear(texts)
	}
	for _, asked := range []string{"/api/documents/nobody/words", "/api/documents/a/b/words"} {
		if response, body := w.get(asked, bearer(w.server.Token())); response.StatusCode != http.StatusNotFound {
			t.Fatalf("%s: %d %s", asked, response.StatusCode, body)
		}
	}
}

func TestWhetherAPassageHasBeenCheckedIsReadBehindTheToken(t *testing.T) {
	t.Parallel()
	reading := documentsFixture()
	const path = "docs/designs/merge-queue.md"
	text := "---\nid: merge-queue\nkind: design\ntitle: The merge queue\npassages:\n    - id: p1.1\n      at: decision/1\n      words: One promotion holds\n      changed: 1\n" +
		"evidence:\n    - name: one lease\n      passage: p1.1\n      kind: check\n      names: make race\nstatus: active\nrevision: 1\nchanged:\n    action: amended\n    by: architect\n    at: 2026-12-01T10:00:00Z\n    reason: why\n---\n# The merge queue\n\n## Decision\n\n- One promotion holds a lease.\n"
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading,
		checks:   readmodel.RecordedMainChecks{Runs: []runstate.MainCheckRun{{Branch: "main", Commit: "one", Checks: []runstate.MainCheckResult{{Command: "make race", Outcome: runstate.MainCheckPassed}}}}},
		landings: map[string][]doccoverage.Commit{path: {{ID: "one"}}},
		texts:    map[string]string{reading.Commit + ":" + path: text, "one:" + path: text}})
	const verified = `"standing":{"state":"Verified","says":"Of 1 piece of evidence named for this passage, 1 passed."}`
	const address = "/api/documents/merge-queue/verification"
	for asked, expected := range map[string]string{
		address + "?passage=p1.1":                              verified,
		address + "?passage=decision/1":                        verified,
		"/api/documents/merge-queue/standings":                 "Of 1 agreed passage here: 0 have evidence that failed, 1 verified, 0 not checked.",
		"/api/documents/merge-queue/delivery?passage=p1.1":     `"checks":{"state":"Verified"`,
		"/api/documents/merge-queue/impact?passage=decision/1": "As it reads now, this passage is verified.",
	} {
		if response, body := w.get(asked, nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(strings.ToLower(body), "verified") {
			t.Fatalf("%s without the token: %d %s", asked, response.StatusCode, body)
		}
		if response, body := w.get(asked, bearer("not the token")); response.StatusCode != http.StatusUnauthorized || strings.Contains(strings.ToLower(body), "verified") {
			t.Fatalf("%s with another token: %d %s", asked, response.StatusCode, body)
		}
		if response, body := w.get(asked, bearer(w.server.Token())); response.StatusCode != http.StatusOK || !strings.Contains(body, expected) {
			t.Fatalf("%s with the token: %d %s lacks %s", asked, response.StatusCode, body, expected)
		}
	}
	for asked, want := range map[string]int{
		"/api/documents/nobody/standings": http.StatusNotFound, "/api/documents/nobody/verification?passage=p1.1": http.StatusNotFound, address + "?passage=p9.9": http.StatusNotFound,
		address: http.StatusBadRequest, address + "?passage=x": http.StatusBadRequest,
	} {
		if response, body := w.get(asked, bearer(w.server.Token())); response.StatusCode != want {
			t.Fatalf("%s: %d %s, want %d", asked, response.StatusCode, body, want)
		}
	}
}

// A document whose id is the last part of the delivery address is still served
// at its own address, and its delivery one part further.
func TestADocumentCalledDeliveryIsServedAtItsOwnAddress(t *testing.T) {
	t.Parallel()
	const path = "docs/designs/delivery.md"
	reading := documentsFixture()
	reading.Tree = append(reading.Tree, readmodel.TreeDocument{ID: "delivery", Title: "Delivery", Kind: "design", Path: path, Parent: "overview", Level: 2, Address: "/documents/delivery"})
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading, texts: map[string]string{
		reading.Commit + ":" + path: "---\nid: delivery\nkind: design\n---\n# Delivery\n\nHow work is delivered.\n",
	}})
	for asked, want := range map[string]struct{ holds, lacks string }{
		"/api/documents/delivery":          {holds: `"text":"# Delivery\n\nHow work is delivered.\n"`, lacks: `"flagged"`},
		"/api/documents/delivery/delivery": {holds: `"flagged"`, lacks: `"text"`},
	} {
		response, body := w.get(asked, bearer(w.server.Token()))
		if response.StatusCode != http.StatusOK || !strings.Contains(body, want.holds) || strings.Contains(body, want.lacks) {
			t.Fatalf("%s: %d %s, want %s and not %s", asked, response.StatusCode, body, want.holds, want.lacks)
		}
	}
}

// The filter both pages load reads this origin's filter reading and nothing
// else, and the reading is refused without the token.
func TestTheDocumentFilterReadsNothingFromAnywhereElse(t *testing.T) {
	t.Parallel()
	reading := readmodel.DesignDocuments{Tree: []readmodel.TreeDocument{{ID: "queue", Kind: "design", Built: "partly built"}}}
	reading.LabelTree()
	w := serve(t, stubReader{standing: standingWith("title"), documents: reading})
	_, script := w.get("/assets/document-filter.js", nil)
	for _, forbidden := range []string{"http://", "https://", ".style.", ".style=", "innerHTML", "eval(", "new Function", "XMLHttpRequest", "WebSocket", "sendBeacon"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("document-filter.js carries %q", forbidden)
		}
	}
	if strings.Count(script, "fetch(") != 1 || !strings.Contains(script, `fetch(page.root + "api/document-filter?show=" + encodeURIComponent(chosen.join(","))`) {
		t.Fatal("document-filter.js fetches something other than this origin's filter reading")
	}
	response, body := w.get("/api/document-filter?show=partly-built", bearer(w.server.Token()))
	if response.StatusCode != http.StatusOK || !strings.Contains(body, `"matches":["queue"]`) || !strings.Contains(body, `"says":"Partly built: 1 of 1"`) {
		t.Fatalf("the filter with the token: %d %s", response.StatusCode, body)
	}
	if response, body := w.get("/api/document-filter", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "choices") {
		t.Fatalf("the filter without the token: %d %s", response.StatusCode, body)
	}
}

// The epics a document belongs to come from the standing's own reading, behind
// the token, and a document with none is answered with an empty list.
func TestTheWorkOnADocumentIsServedFromTheStandingBehindTheToken(t *testing.T) {
	t.Parallel()
	standing := readmodel.Standing{WorkItems: &readmodel.WorkItemList{Items: []readmodel.WorkItemRow{{ID: "ep.1", State: readmodel.WorkItemWorkedOn, Detail: readmodel.DetailInReview}}},
		Epics: &readmodel.Epics{Open: []readmodel.OpenEpic{{WorkItemID: "ep", Title: "Lend a tool", Done: 2, Running: 1, EpicStanding: readmodel.EpicStanding{State: readmodel.EpicWorking}}}}}
	standing.NameDocumentWork([]beads.WorkItem{{ID: "ep.1", Notes: "Builds document: queue at revision 1"}}, nil, []readmodel.EpicItems{{ID: "ep", Items: []string{"ep.1"}}}, nil)
	w := serve(t, stubReader{standing: standing})
	response, body := w.get("/api/documents/queue/work", bearer(w.server.Token()))
	want := `{"epics":[{"work_item_id":"ep","title":"Lend a tool","state":"working","landed":"2 of 3 pieces landed","address":"/#epic-ep"}],"being_built":{"state":"being-built","says":"Being built now"}}`
	if response.StatusCode != http.StatusOK || strings.TrimSpace(body) != want {
		t.Fatalf("the work on a document: %d %s, want %s", response.StatusCode, body, want)
	}
	if _, body := w.get("/api/documents/lease/work", bearer(w.server.Token())); strings.TrimSpace(body) != `{"epics":[]}` {
		t.Fatalf("a document with no work: %s", body)
	}
	if response, body := w.get("/api/documents/queue/work", nil); response.StatusCode != http.StatusUnauthorized || strings.Contains(body, "epics") {
		t.Fatalf("without the token: %d %s", response.StatusCode, body)
	}
}

// epicReader answers the standing with one epic of the document queue, and once
// told to, fails instead.
type epicReader struct {
	stubReader
	failing atomic.Bool
}

func (r *epicReader) Standing(context.Context) (readmodel.Standing, error) {
	if r.failing.Load() {
		return readmodel.Standing{}, errors.New("the state root cannot be read")
	}
	return r.standing, nil
}

func TestTheWorkOnADocumentIsKeptAndSaidToBeOlderWhereTheLatestReadingFailed(t *testing.T) {
	t.Parallel()
	standing := readmodel.Standing{WorkItems: &readmodel.WorkItemList{},
		Epics: &readmodel.Epics{Open: []readmodel.OpenEpic{{WorkItemID: "ep", Title: "Lend a tool", Done: 2, Running: 1, EpicStanding: readmodel.EpicStanding{State: readmodel.EpicWorking}}}}}
	standing.NameDocumentWork([]beads.WorkItem{{ID: "ep.1", Notes: "Builds document: queue at revision 1"}}, nil, []readmodel.EpicItems{{ID: "ep", Items: []string{"ep.1"}}}, nil)
	reader := &epicReader{stubReader: stubReader{standing: standing}}
	w := serve(t, reader)
	taken := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	clock := &heldClock{at: taken, asleep: make(chan struct{}), tick: make(chan bool)}
	w.server.standing.now, w.server.standing.sleep, w.server.standing.firstWait = clock.now, clock.sleep, time.Hour
	life, stop := context.WithCancel(context.Background())
	t.Cleanup(stop)
	w.server.standing.live(life)
	read := func() readmodel.DocumentWork {
		t.Helper()
		response, body := w.get("/api/documents/queue/work", bearer(w.server.Token()))
		var work readmodel.DocumentWork
		if err := json.Unmarshal([]byte(body), &work); err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("the work on a document: %d %s %v", response.StatusCode, body, err)
		}
		return work
	}

	if work := read(); len(work.Epics) != 1 || work.Problem != "" {
		t.Fatalf("from a reading that succeeded = %+v", work)
	}
	<-clock.asleep
	reader.failing.Store(true)
	clock.advance(5 * time.Minute)
	clock.tick <- true
	<-clock.asleep
	said := func(at time.Time) string { return at.Local().Format("2006-01-02 15:04 MST") }
	want := "The epics this document belongs to, and whether it is being built now, are from the dashboard's last good reading, taken " + said(taken) +
		", because the latest reading failed at " + said(taken.Add(5*time.Minute)) + ": the state root cannot be read."
	if work := read(); len(work.Epics) != 1 || work.Problem != want {
		t.Errorf("after a reading that failed = %+v, want the same epic and %q", work, want)
	}
	reader.failing.Store(false)
	clock.tick <- true
	<-clock.asleep
	if work := read(); len(work.Epics) != 1 || work.Problem != "" {
		t.Errorf("after a reading that succeeded again = %+v", work)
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
	for _, forbidden := range []string{"http://", "https://", "innerHTML", "eval(", "new Function", "XMLHttpRequest", "WebSocket"} {
		if strings.Contains(script, forbidden) {
			t.Fatalf("document.js carries %q", forbidden)
		}
	}
	// It reads the one document, the tree it sits in, the search of every
	// document's text, the standing that lists what waits on the owner, a work
	// item that list names, the thread beside a passage, what a passage
	// connects to, what a change to one would affect, what changed in the
	// document, and what became of a passage's edits, from this origin, and
	// posts the owner's acts from that list, the thread, the editor and an ask
	// for news of an open edit, and
	// from nowhere else (docs/designs/document-tree-as-the-specification.md,
	// sections 7 and 8).
	for _, fetched := range regexp.MustCompile(`fetch\(([^,]*),`).FindAllStringSubmatch(script, -1) {
		switch strings.TrimSpace(fetched[1]) {
		case `root + "api/documents/" + encodeURIComponent(id)`, `root + "api/documents/" + encodeURIComponent(id) + "/work"`, `root + "api/documents"`,
			`root + "api/document-search?words=" + encodeURIComponent(words) + "&show=" + encodeURIComponent(filter.shown())`, `root + "api/standing"`,
			`root + "api/items/" + encodeURIComponent(item)`, `root + "api/acts/" + act`, `root + "api/acts/ask"`, `root + "api/acts/decide"`,
			`root + "api/passage-thread?document=" + encodeURIComponent(shown.id) + "&passage=" + encodeURIComponent(passage.address) + byIdentity`,
			`root + "api/passage-links?at=" + encodeURIComponent(key)`,
			`root + "api/document-changes?document=" + encodeURIComponent(id)`,
			`root + "api/documents/" + encodeURIComponent(of || id) + path`:
		default:
			t.Fatalf("document.js fetches %s, not this origin's reading of one document, the tree, the search, the standing or a work item, or an act", fetched[1])
		}
	}
	for _, read := range regexp.MustCompile(`readOf\("([^"]*)"`).FindAllStringSubmatch(script, -1) {
		if !slices.Contains([]string{"/impact?passage=", "/outcomes?passage=", "/delivery?passage=", "/delivery", "/verification?passage=", "/standings", "/change-outcomes", "/words"}, read[1]) {
			t.Fatalf("document.js reads %s of the document", read[1])
		}
	}
	if strings.Contains(script, "sendBeacon") {
		t.Fatal("document.js sends a beacon; nothing on the page for one document does")
	}
	// The act addresses appear only in the five areas made from real records
	// that take an act: the list of what waits on the owner, the thread beside
	// a passage, the editor in place, what became of a passage's edits, and the
	// judgment of its evidence, each the section that begins at its own heading
	// and ends where the next area begins.
	section := func(from, to string) string {
		start, end := strings.Index(script, from), strings.Index(script, to)
		if start < 0 || end < start {
			t.Fatalf("document.js has no section from %q to %q", from, to)
		}
		return script[start:end]
	}
	waiting := section("// ---- what waits on the owner, from real records", "// ---- what became of a passage's edits, from real records")
	outcome := section("// ---- what became of a passage's edits, from real records", "// ---- the impact, delivery and verification panels")
	thread := section("// ---- the thread beside a passage, from her conversation", "// The graph, centred on the selected passage.")
	editor := section("// Editing in place:", "// changeInWords says what an edit takes out")
	judging := section("// judgeControls are", "// checkedEntry is one result:")
	outside := script
	for _, inside := range []string{waiting, outcome, thread, editor, judging} {
		outside = strings.Replace(outside, inside, "", 1)
	}
	for _, reach := range []string{"api/acts", "sendAct(", "postAsk("} {
		if strings.Contains(outside, reach) {
			t.Fatalf("document.js reaches for an act with %q outside the areas made from real records", reach)
		}
	}
	if !strings.Contains(waiting, `sendAct("decide"`) || !strings.Contains(waiting, `sendAct("ask"`) {
		t.Fatal("the list of what waits on the owner does not carry the decide act's approve, decline and ask")
	}
	if !strings.Contains(thread, `root + "api/acts/ask"`) || !strings.Contains(editor, "postAsk(body)") {
		t.Fatal("the thread and the editor do not send through the ask act")
	}
	// The tree's counts are the read model's; the page shows them and counts
	// nothing (docs/designs/documents-pass-what-is-shown.md).
	if !strings.Contains(script, "line.unsettled_below") || strings.Contains(script, "unsettledAt") {
		t.Fatal("document.js does not show the read model's count of what is unsettled under each branch")
	}
	// So is how many documents are directly under each one, which the Design
	// Documents page shows from the same field, in the same words.
	_, list := w.get("/assets/documents.js", nil)
	for name, shows := range map[string]string{"document.js": script, "documents.js": list} {
		if !strings.Contains(shows, "directly_under_says") || strings.Contains(shows, "directly under it\"") {
			t.Fatalf("%s does not take how many documents are directly under each one, and its words, from the read model", name)
		}
	}
	// Every area is drawn from records: there is no example file, and nothing on
	// the page says it is an example.
	if response, _ := w.get("/assets/document-examples.js", nil); response.StatusCode != http.StatusNotFound {
		t.Fatalf("an example file is still served: %d", response.StatusCode)
	}
	for name, text := range map[string]string{"the page": page, "document.js": script} {
		if strings.Contains(text, "documentExamples") || strings.Contains(text, "document-examples") || strings.Contains(text, "Example, not from your records") {
			t.Fatalf("%s still names an example", name)
		}
	}
	for _, area := range []string{"changes", "conflicts", "outcome", "delivery", "verification"} {
		if !strings.Contains(page, `<section id="`+area+`"`) {
			t.Fatalf("the page for one document has no %s section", area)
		}
	}
	if !strings.Contains(script, `text("document-text", reading.text);`) {
		t.Fatal("document.js does not write the document's text as text")
	}
}

// markdownFixture is a Markdown library, its license, and the records the
// harness leaves once it has fetched both, as plain files the server is
// handed in place of its own assets.
func markdownFixture() fstest.MapFS {
	library := []byte("/*! markdown-it 14.1.0 https://github.com/markdown-it/markdown-it @license MIT */\nwindow.markdownit = function () {};\n")
	license := []byte("Copyright (c) 2014 Vitaly Puzrin, Alex Kocharin.\n\nPermission is hereby granted, free of charge, to any person obtaining a copy\n")
	record := func(file, address string, content []byte) []byte {
		return []byte("file: " + file + "\nurl: " + address + "\nversion: 14.1.0\nlicense: MIT\nlicense_file: markdown-it-LICENSE\nfor: yoyodyne-xty1c\n" +
			"sha256: " + outsidefile.Checksum(content) + "\nsize: " + strconv.Itoa(len(content)) + "\nfetched_from: " + address + "\nfetched_at: 2026-12-14T15:00:00Z\n")
	}
	return fstest.MapFS{
		markdownLibraryAsset:                                    {Data: library},
		markdownLibraryAsset + outsidefile.RecordSuffix:         {Data: record("markdown-it.min.js", "https://cdn.jsdelivr.net/npm/markdown-it@14.1.0/dist/markdown-it.min.js", library)},
		"assets/markdown-it-LICENSE":                            {Data: license},
		"assets/markdown-it-LICENSE" + outsidefile.RecordSuffix: {Data: record("markdown-it-LICENSE", "https://cdn.jsdelivr.net/npm/markdown-it@14.1.0/LICENSE", license)},
	}
}

// The page for one document loads the Markdown library only where it is in
// the build and matches its record, so a build without it, or with one that
// disagrees with its record, loads none and its script shows the text as
// written and says the formatted view is not available (document.js).
func TestThePageForOneDocumentLoadsTheMarkdownLibraryOnlyWhereItMatchesItsRecord(t *testing.T) {
	t.Parallel()
	const script = `<script src="../` + markdownLibraryAsset + `"></script>`
	recordOf := func(files fstest.MapFS) string {
		return string(files[markdownLibraryAsset+outsidefile.RecordSuffix].Data)
	}
	for _, test := range []struct {
		name  string
		shape func(fstest.MapFS)
		loads bool
	}{
		{name: "the library matches its record", shape: func(fstest.MapFS) {}, loads: true},
		{name: "the library is absent", shape: func(files fstest.MapFS) { delete(files, markdownLibraryAsset) }},
		{name: "the library is not the file its record's checksum names", shape: func(files fstest.MapFS) {
			files[markdownLibraryAsset] = &fstest.MapFile{Data: append([]byte("/* changed by hand */\n"), files[markdownLibraryAsset].Data...)}
		}},
		{name: "the record carries no checksum", shape: func(files fstest.MapFS) {
			files[markdownLibraryAsset+outsidefile.RecordSuffix] = &fstest.MapFile{Data: []byte(regexp.MustCompile(`(?m)^(sha256|size|fetched_from|fetched_at):.*\n`).ReplaceAllString(recordOf(files), ""))}
		}},
		{name: "the library does not name its recorded version", shape: func(files fstest.MapFS) {
			files[markdownLibraryAsset+outsidefile.RecordSuffix] = &fstest.MapFile{Data: []byte(strings.Replace(recordOf(files), "version: 14.1.0", "version: 14.1.1", 1))}
		}},
		{name: "the license is absent", shape: func(files fstest.MapFS) { delete(files, "assets/markdown-it-LICENSE") }},
		{name: "the record is absent", shape: func(files fstest.MapFS) { delete(files, markdownLibraryAsset+outsidefile.RecordSuffix) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			files := markdownFixture()
			test.shape(files)
			w := serve(t, stubReader{standing: standingWith("title")})
			w.server.files = files
			_, page := w.get("/documents/merge-queue", nil)
			if loads := strings.Contains(page, script); loads != test.loads {
				t.Fatalf("the page for one document loads the Markdown library: %v, want %v:\n%s", loads, test.loads, page)
			}
			// The switch is on the page either way; the script says which
			// views it can show.
			for _, expected := range []string{`id="view-formatted"`, `id="view-raw"`, `id="document-formatted"`, `id="document-text"`} {
				if !strings.Contains(page, expected) {
					t.Fatalf("the page for one document lacks %q:\n%s", expected, page)
				}
			}
		})
	}
}

// The build's own record for the Markdown library names an exact version in
// its address, under MIT, with the license pinned beside it from the same
// version; where the harness has brought the library in, it matches that
// record, is served as the recorded script, and the page loads it.
func TestTheMarkdownLibraryIsPinnedByItsRecord(t *testing.T) {
	t.Parallel()
	recordPath := markdownLibraryAsset + outsidefile.RecordSuffix
	content, err := fs.ReadFile(assets, recordPath)
	if err != nil {
		t.Fatalf("this build carries no %s, the record the harness fetches the Markdown library from: %v", recordPath, err)
	}
	record, err := outsidefile.ParseRecord(recordPath, content)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(record.URL, "markdown-it@"+record.Version+"/") || record.License != "MIT" || record.LicenseFile != "markdown-it-LICENSE" {
		t.Fatalf("%s records %s at %s under %s, license file %s", recordPath, record.Version, record.URL, record.License, record.LicenseFile)
	}
	licenseRecordPath := "assets/markdown-it-LICENSE" + outsidefile.RecordSuffix
	content, err = fs.ReadFile(assets, licenseRecordPath)
	if err != nil {
		t.Fatalf("this build carries no %s, the record its license is fetched from: %v", licenseRecordPath, err)
	}
	license, err := outsidefile.ParseRecord(licenseRecordPath, content)
	if err != nil {
		t.Fatal(err)
	}
	if license.Version != record.Version || !strings.Contains(license.URL, "markdown-it@"+record.Version+"/") {
		t.Fatalf("%s records %s at %s, not the library's version %s", licenseRecordPath, license.Version, license.URL, record.Version)
	}

	w := serve(t, stubReader{standing: standingWith("title")})
	_, page := w.get("/documents/merge-queue", nil)
	loads := strings.Contains(page, `<script src="../`+markdownLibraryAsset+`"></script>`)
	if _, err := fs.Stat(assets, markdownLibraryAsset); errors.Is(err, fs.ErrNotExist) {
		// Not brought in yet: the record is due, and the page loads nothing.
		if loads {
			t.Fatalf("this build carries no %s and the page asks for it", markdownLibraryAsset)
		}
		return
	}
	if _, err := markdownLibraryIn(assets); err != nil {
		t.Fatalf("this build's Markdown library does not match its record: %v", err)
	}
	if !loads {
		t.Fatalf("this build carries %s and the page for one document does not load it:\n%s", markdownLibraryAsset, page)
	}
	response, body := w.get("/"+markdownLibraryAsset, nil)
	if response.StatusCode != http.StatusOK || !strings.HasPrefix(response.Header.Get("Content-Type"), "text/javascript") {
		t.Fatalf("%s is not served as a script: %d %s", markdownLibraryAsset, response.StatusCode, response.Header.Get("Content-Type"))
	}
	if outsidefile.Checksum([]byte(body)) != record.SHA256 {
		t.Fatalf("%s is not served as the recorded file", markdownLibraryAsset)
	}
}
