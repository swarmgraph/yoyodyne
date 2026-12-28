package prototype

import (
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func file(t *testing.T, name string) string {
	t.Helper()
	content, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}

// The page opens straight from the folder: the one file it loads is the
// invented sample beside it, and nothing asks for anything over a network.
func TestThePrototypeOpensOnItsOwnSample(t *testing.T) {
	t.Parallel()
	page := file(t, "index.html")
	loaded := regexp.MustCompile(`(?i)<(?:script|link|img|iframe)\b[^>]*\b(?:src|href)="([^"]*)"`).FindAllStringSubmatch(page, -1)
	if len(loaded) != 1 || loaded[0][1] != "sample.js" {
		t.Errorf("index.html loads %v, want sample.js alone", loaded)
	}
	if !strings.Contains(page, "EXAMPLE DATA") {
		t.Error("index.html does not say its work items are invented")
	}
	network := regexp.MustCompile(`\bfetch\s*\(|XMLHttpRequest|WebSocket|EventSource|sendBeacon|\bimport\s*\(|@import|https?://`)
	for _, name := range []string{"index.html", "sample.js", "states.svg"} {
		for _, found := range network.FindAllString(strings.ReplaceAll(file(t, name), "http://www.w3.org/2000/svg", ""), -1) {
			t.Errorf("%s holds %q; the prototype reaches nothing", name, found)
		}
	}
}

// The sample is invented, and no list of real work items sits beside it.
func TestTheSampleIsInvented(t *testing.T) {
	t.Parallel()
	names, err := filepath.Glob("*")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(names)
	if got := strings.Join(names, " "); got != "README.md doc.go index.html prototype_test.go sample.js states.svg" {
		t.Errorf("the folder holds %s", got)
	}
	sample := file(t, "sample.js")
	items := regexp.MustCompile(`(?m)^  \["([^"]*)", "([^"]*)", ([0-4]), "[a-z]+", "[^"]*", "([1-6x])",`).FindAllStringSubmatch(sample, -1)
	if rows := strings.Count(sample, "\n  ["); len(items) != rows || rows == 0 {
		t.Fatalf("%d of %d rows read as work items", len(items), rows)
	}
	states := map[string]bool{}
	for _, item := range items {
		states[item[4]] = true
		if !regexp.MustCompile(`^lamp-[0-9]+$`).MatchString(item[1]) {
			t.Errorf("the sample holds %q, which is not one of its invented items", item[1])
		}
	}
	if len(states) != 7 {
		t.Errorf("the sample shows %d states, want one item or more in each of the seven", len(states))
	}
}

// The diagram beside the page is whole: a browser shows nothing of a picture
// that is not well-formed.
func TestTheDiagramIsWellFormed(t *testing.T) {
	t.Parallel()
	var drawing struct {
		XMLName xml.Name
		Texts   []string `xml:"text"`
	}
	if err := xml.Unmarshal([]byte(file(t, "states.svg")), &drawing); err != nil {
		t.Fatal(err)
	}
	if drawing.XMLName.Local != "svg" || len(drawing.Texts) == 0 {
		t.Errorf("states.svg is a %s with %d labels", drawing.XMLName.Local, len(drawing.Texts))
	}
}
