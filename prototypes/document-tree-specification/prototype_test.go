package prototype

// The prototype promises that nothing done on it is real. These tests hold its
// files to that promise by reading them: a browser enforces the page's own
// content security policy, and the tests make sure that policy is there and
// that no file asks for what it refuses anyway.

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// webFiles is every file of the page itself, read from this folder.
func webFiles(t *testing.T) map[string]string {
	t.Helper()

	files := map[string]string{}
	for _, pattern := range []string{"*.html", "*.js", "*.css"} {
		names, err := filepath.Glob(pattern)
		if err != nil {
			t.Fatalf("Glob(%q) error = %v", pattern, err)
		}
		for _, name := range names {
			content, err := os.ReadFile(name)
			if err != nil {
				t.Fatalf("read %s: %v", name, err)
			}
			files[name] = string(content)
		}
	}
	for _, want := range []string{"index.html", "prototype.js", "example-data.js", "prototype.css"} {
		if _, ok := files[want]; !ok {
			t.Fatalf("the prototype has no %s, so these checks would hold nothing", want)
		}
	}
	return files
}

func sortedNames(files map[string]string) []string {
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// svgNamespace is the one address the page may carry: the name the browser
// gives drawn graphics, which is never requested.
const svgNamespace = "http://www.w3.org/2000/svg"

// The page makes no network calls: no script asks for a request, a socket, a
// worker or a new window, no file names an address on another machine, and the
// page's content security policy refuses every connection and form.
func TestThePrototypeMakesNoNetworkCalls(t *testing.T) {
	t.Parallel()

	forbidden := []struct {
		pattern *regexp.Regexp
		what    string
	}{
		{regexp.MustCompile(`\bfetch\s*\(`), "a fetch call"},
		{regexp.MustCompile(`XMLHttpRequest`), "an XMLHttpRequest"},
		{regexp.MustCompile(`WebSocket`), "a WebSocket"},
		{regexp.MustCompile(`EventSource`), "an EventSource"},
		{regexp.MustCompile(`sendBeacon`), "a beacon"},
		{regexp.MustCompile(`RTCPeerConnection`), "a peer connection"},
		{regexp.MustCompile(`\bWorker\b|serviceWorker|importScripts`), "a worker"},
		{regexp.MustCompile(`(?m)\bimport\s*\(|^\s*import\s|^\s*export\s`), "a module import"},
		{regexp.MustCompile(`window\.open\b`), "a new window"},
		{regexp.MustCompile(`(?i)<\s*(iframe|object|embed|img|video|audio|base)\b`), "an element that loads from an address"},
		{regexp.MustCompile(`(?i)\b(action|formaction|ping)\s*=`), "an address a form or link sends to"},
		// url(#name) points at a shape drawn on the page itself and loads nothing.
		{regexp.MustCompile(`(?i)\burl\s*\(\s*["']?[^#"'\s]|@import`), "a stylesheet loading from an address"},
	}
	address := regexp.MustCompile(`(?i)\b(https?|wss?|ftp)://[^\s"'<>)]*|//[a-z0-9.-]+\.[a-z]{2,}/`)

	files := webFiles(t)
	for _, name := range sortedNames(files) {
		content := files[name]
		for _, rule := range forbidden {
			if location := rule.pattern.FindStringIndex(content); location != nil {
				t.Errorf("%s holds %s (%q); the prototype must make no network calls", name, rule.what, content[location[0]:location[1]])
			}
		}
		for _, found := range address.FindAllString(content, -1) {
			if found != svgNamespace {
				t.Errorf("%s names the address %q; the prototype may name no address on another machine", name, found)
			}
		}
	}

	policy := regexp.MustCompile(`<meta http-equiv="Content-Security-Policy" content="([^"]*)">`).FindStringSubmatch(files["index.html"])
	if policy == nil {
		t.Fatal("index.html carries no content security policy, so the browser would allow any connection a script asked for")
	}
	for _, directive := range []string{"default-src 'none'", "connect-src 'none'", "form-action 'none'", "base-uri 'none'"} {
		if !strings.Contains(policy[1], directive) {
			t.Errorf("index.html's content security policy %q lacks %q", policy[1], directive)
		}
	}
	for _, directive := range strings.Split(policy[1], ";") {
		for _, source := range strings.Fields(directive)[1:] {
			switch source {
			case "'none'", "'self'", "file:", "data:":
			default:
				t.Errorf("index.html's content security policy allows %q in %q; only the page's own files are allowed", source, strings.TrimSpace(directive))
			}
		}
	}
}

// The page loads only files from its own folder.
func TestThePrototypeLoadsOnlyItsOwnFiles(t *testing.T) {
	t.Parallel()

	files := webFiles(t)
	references := regexp.MustCompile(`(?i)\b(src|href)\s*=\s*"([^"]*)"`).FindAllStringSubmatch(files["index.html"], -1)
	loaded := 0
	for _, reference := range references {
		target := reference[2]
		if strings.HasPrefix(target, "#") {
			continue
		}
		loaded++
		if strings.ContainsAny(target, "/\\:?") || strings.Contains(target, "..") {
			t.Errorf("index.html loads %q, which is not a file in this folder", target)
			continue
		}
		if _, ok := files[target]; !ok {
			t.Errorf("index.html loads %q, which this folder does not hold", target)
		}
	}
	if loaded == 0 {
		t.Fatal("index.html loads no file, so this check read nothing")
	}
}

// The page reaches no tracker and no conversation: it names none of the
// harness's stores, services or commands, and its scripts read only the
// example data.
func TestThePrototypeReachesNoTrackerOrConversation(t *testing.T) {
	t.Parallel()

	forbidden := []struct {
		pattern *regexp.Regexp
		what    string
	}{
		{regexp.MustCompile(`\.beads|issues\.jsonl|interactions\.jsonl|embeddeddolt`), "the tracker's store"},
		{regexp.MustCompile(`(?i)\bbd\s+(show|list|update|create|close|ready)\b`), "a tracker command"},
		{regexp.MustCompile(`(?i)\byoyo\s+[a-z]`), "a yoyo command"},
		{regexp.MustCompile(`/api/|/events\b|localhost|127\.0\.0\.1|\[::1\]`), "a service address"},
		{regexp.MustCompile(`\bchat-[0-9a-f]{8,}|\bconversations?/`), "a real conversation"},
		{regexp.MustCompile(`\.yoyodyne|Application Support`), "the harness's own files"},
		{regexp.MustCompile(`\bindexedDB\b|\bcaches\b|document\.cookie`), "storage beyond this page's own"},
	}
	files := webFiles(t)
	for _, name := range sortedNames(files) {
		for _, rule := range forbidden {
			if location := rule.pattern.FindStringIndex(files[name]); location != nil {
				t.Errorf("%s names %s (%q); the prototype reaches no tracker or conversation", name, rule.what, files[name][location[0]:location[1]])
			}
		}
	}
	// The scripts read only the example data the page itself carries.
	for _, name := range []string{"prototype.js", "example-data.js"} {
		for _, global := range regexp.MustCompile(`\bwindow\.([A-Za-z_]+)`).FindAllStringSubmatch(files[name], -1) {
			switch global[1] {
			case "EXAMPLE_DATA", "localStorage", "location", "setTimeout", "addEventListener", "removeEventListener", "scrollBy", "scrollTo":
			default:
				t.Errorf("%s reads window.%s; the scripts use only the example data and the page's own storage", name, global[1])
			}
		}
	}
}

// The scripts build every element from text, never from a string of markup,
// and run no code they were handed as text.
func TestThePrototypeBuildsNoMarkupFromStrings(t *testing.T) {
	t.Parallel()

	forbidden := regexp.MustCompile(`innerHTML|outerHTML|insertAdjacentHTML|document\.write|\beval\s*\(|new\s+Function\b|setAttribute\(\s*"on|setAttribute\(\s*"style`)
	files := webFiles(t)
	for _, name := range []string{"prototype.js", "example-data.js"} {
		if found := forbidden.FindString(files[name]); found != "" {
			t.Errorf("%s uses %q; build elements with createElement and textContent", name, found)
		}
	}
}

// Every screen carries the example-data mark: it is written into the page
// outside the area each screen is drawn in, and no script touches it.
func TestEveryScreenCarriesTheExampleDataMark(t *testing.T) {
	t.Parallel()

	files := webFiles(t)
	page := files["index.html"]
	mark := strings.Index(page, `id="example-mark"`)
	screen := strings.Index(page, `<main id="view"`)
	if mark == -1 || screen == -1 {
		t.Fatalf("index.html should hold the example-data mark and the screen area; mark at %d, screen at %d", mark, screen)
	}
	if mark > screen {
		t.Error("the example-data mark comes after the screen area; it must sit above every screen")
	}
	end := strings.Index(page[mark:], "</div>")
	if end == -1 || !strings.Contains(page[mark:mark+end], "EXAMPLE DATA") {
		t.Error("the example-data mark does not say EXAMPLE DATA")
	}
	if strings.Contains(page[screen:], "</main>") && strings.Contains(page[screen:strings.Index(page, "</main>")], "example-mark") {
		t.Error("the example-data mark is inside the screen area, where drawing a screen would remove it")
	}
	for _, name := range []string{"prototype.js", "example-data.js"} {
		if strings.Contains(files[name], "example-mark") {
			t.Errorf("%s refers to the example-data mark; no script may change or remove it", name)
		}
	}
	if !strings.Contains(files["prototype.js"], `document.getElementById("view")`) {
		t.Error("prototype.js does not draw its screens into the screen area")
	}
	if !strings.Contains(strings.ToLower(page[strings.Index(page, "<title>"):strings.Index(page, "</title>")]), "example data") {
		t.Error("the page's title does not say example data")
	}
	css := files["prototype.css"]
	if rule := regexp.MustCompile(`(?s)\.example-mark\s*\{[^}]*\}`).FindString(css); rule == "" || !strings.Contains(rule, "position: sticky") {
		t.Error("the example-data mark is not held at the top of the window while a screen scrolls")
	} else if strings.Contains(rule, "display: none") || strings.Contains(rule, "visibility: hidden") {
		t.Error("the stylesheet hides the example-data mark")
	}
}

// The folder stays out of the product: this package declares nothing anything
// could import, embeds nothing, and its tests use only the standard library.
func TestTheFolderIsKeptOutOfTheProduct(t *testing.T) {
	t.Parallel()

	sources, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("Glob error = %v", err)
	}
	for _, source := range sources {
		file, err := parser.ParseFile(token.NewFileSet(), source, nil, parser.ImportsOnly|parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", source, err)
		}
		for _, spec := range file.Imports {
			path := strings.Trim(spec.Path.Value, `"`)
			if first := strings.Split(path, "/")[0]; strings.Contains(first, ".") {
				t.Errorf("%s imports %s; the prototype's checks import nothing outside the standard library, and nothing from the product", source, path)
			}
		}
		content, err := os.ReadFile(source)
		if err != nil {
			t.Fatalf("read %s: %v", source, err)
		}
		if strings.Contains(string(content), "//go:"+"embed") {
			t.Errorf("%s embeds files, which would carry the prototype into a build", source)
		}
		if !strings.HasSuffix(source, "_test.go") {
			full, err := parser.ParseFile(token.NewFileSet(), source, nil, 0)
			if err != nil {
				t.Fatalf("parse %s: %v", source, err)
			}
			if len(full.Decls) != 0 {
				t.Errorf("%s declares something; the package declares nothing, so there is nothing to import", source)
			}
		}
	}
}

// Every work item in the example data is named by what it is, with its
// identifier after it in brackets, as the plain-language goal asks. An
// identifier may stand alone only as the value of an "id" field, which the
// page always shows after the item's name.
func TestEveryWorkItemIsNamedBeforeItsIdentifier(t *testing.T) {
	t.Parallel()

	identifier := regexp.MustCompile(`lan-[0-9]+`)
	files := webFiles(t)
	seen := 0
	for _, name := range []string{"example-data.js", "prototype.js"} {
		content := files[name]
		for _, location := range identifier.FindAllStringIndex(content, -1) {
			seen++
			start, end := location[0], location[1]
			named := start > 0 && content[start-1] == '(' && end < len(content) && content[end] == ')' &&
				start > 1 && content[start-2] == ' '
			field := strings.HasSuffix(content[:start], `id: "`)
			if !named && !field {
				line := strings.Count(content[:start], "\n") + 1
				t.Errorf("%s:%d names the work item %s by its identifier alone; name it first, with the identifier after in brackets", name, line, content[start:end])
			}
		}
	}
	if seen == 0 {
		t.Fatal("no work item identifier was found, so this check held nothing")
	}
}
