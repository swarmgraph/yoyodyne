package artifact

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func addresses(passages []Passage) []string {
	var found []string
	for _, passage := range passages {
		mark := ""
		if passage.Agreed {
			mark = " agreed"
		}
		found = append(found, passage.Address+mark)
	}
	return found
}

// A passage is a paragraph or a list entry at the top of the text, addressed
// by the nearest heading's anchor and its place under it; text above every
// heading is under top. A fenced code block, a table, a quotation and a rule
// are not passages, a nested list is part of the entry it is under, and an
// entry with no words keeps its place without being a passage.
func TestPassagesAreAddressedByTheirHeadingAndPlace(t *testing.T) {
	t.Parallel()

	text := strings.Join([]string{
		"Above every heading.",
		"",
		"# One pass",
		"",
		"## 17. The tree page",
		"",
		"Every branch opens.",
		"",
		"- built first",
		"  - its id",
		"    - and its kind",
		"-",
		"- then its size",
		"",
		"1. The first step",
		"2. The second step",
		"",
		"| Column | What it says |",
		"| --- | --- |",
		"| Built | the built value |",
		"",
		"```sh",
		"- not a list",
		"# not a heading",
		"```",
		"",
		"> ## Quoted",
		"",
		"---",
		"",
		"It says `needs review` in **bold** words.",
		"",
		"## Quoted",
		"",
		"Under the second heading with those words.",
	}, "\n")
	want := []string{
		"top/1",
		"17-the-tree-page/1",
		"17-the-tree-page/2",
		"17-the-tree-page/4",
		"17-the-tree-page/5",
		"17-the-tree-page/6",
		"17-the-tree-page/7",
		"quoted-1/1",
	}
	if got := addresses(Passages(KindDesign, text)); !reflect.DeepEqual(got, want) {
		t.Fatalf("passages = %q, want %q", got, want)
	}
}

// A passage is agreed under an agreed heading for its document's kind, at any
// level above it and with a section number left out, and nowhere else; the
// same text in a document of another kind has none.
func TestPassagesAreAgreedUnderTheAgreedHeadingsOfTheirKind(t *testing.T) {
	t.Parallel()

	text := strings.Join([]string{
		"# Sample goals",
		"",
		"Description.",
		"",
		"## Goals",
		"",
		"- [lend-tools] A neighbour can borrow a tool.",
		"  *Supports: sharing.*",
		"- [fair-queue] The first to ask is offered it first.",
		"",
		"### Kept short",
		"",
		"Still under the goals.",
		"",
		"## 3. Decision",
		"",
		"Decided.",
		"",
		"## How the goals were chosen",
		"",
		"From three conversations.",
	}, "\n")
	cases := map[Kind][]string{
		KindGoals:  {"sample-goals/1", "goals/1 agreed", "goals/2 agreed", "kept-short/1 agreed", "3-decision/1", "how-the-goals-were-chosen/1"},
		KindDesign: {"sample-goals/1", "goals/1", "goals/2", "kept-short/1", "3-decision/1 agreed", "how-the-goals-were-chosen/1"},
		KindGuide:  {"sample-goals/1", "goals/1", "goals/2", "kept-short/1", "3-decision/1", "how-the-goals-were-chosen/1"},
	}
	for kind, want := range cases {
		if got := addresses(Passages(kind, text)); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: passages = %q, want %q", kind, got, want)
		}
	}
	for _, passage := range Passages(KindGoals, text) {
		if passage.Agreed != (passage.AgreedBy == "heading") {
			t.Fatalf("passage %s says agreed %v by %q", passage.Address, passage.Agreed, passage.AgreedBy)
		}
	}
}

// The line rules follow the page's Markdown library where a simple splitter
// would part from it: a list entry interrupts a paragraph only when it has
// words and, numbered, starts at 1; underlined text is a heading; a line
// carried on after a list entry stays in it; and a heading's anchor leaves
// out its marks and a link's address.
func TestPassagesFollowThePagesMarkdownLibrary(t *testing.T) {
	t.Parallel()

	text := strings.Join([]string{
		"Para",
		"2. does not interrupt",
		"- interrupts",
		"carried on",
		"",
		"Setext *heading*",
		"---",
		"",
		"One",
		"",
		"# A [link](https://example.com) and `code` &amp; snake_case_word",
		"",
		"Two",
		"",
		"[ref]: https://example.com",
		"",
		"Three",
	}, "\n")
	want := []string{"top/1", "top/2", "setext-heading/1", "a-link-and-code--snake_case_word/1", "a-link-and-code--snake_case_word/2"}
	if got := addresses(Passages(KindDesign, text)); !reflect.DeepEqual(got, want) {
		t.Fatalf("passages = %q, want %q", got, want)
	}
}

const passagesHeader = "passages:\n" +
	"    - id: p12.3\n" +
	"      at: goals/1\n" +
	"      words: A neighbour can borrow a tool for\n" +
	"      changed: 12\n" +
	"    - id: p14.1\n" +
	"      at: how-it-reads/2\n" +
	"      words: Every goal is read in plain words\n" +
	"      changed: 14\n" +
	"      marked: true\n"

// A header carrying passages is read, kept on the document, and written back
// exactly as it was on a revision, on a revision of the text that moves every
// passage, when a long header is folded into the short form, and on a retire.
// Nothing is matched or written into it.
func TestAPassagesFieldIsReadAndWrittenBackUnchanged(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	store.KindHomes = map[Kind]string{KindDesign: designsHome, KindDecision: decisionsHome}
	write(t, store, designsHome+"/lending.md", "---\nid: lending\nkind: design\ntitle: Lending\nstatus: active\n"+passagesHeader+
		"revisions:\n    - action: created\n      by: architect\n      at: 2026-08-17T12:00:00Z\n      reason: r\n---\n# Lending\n\n## Goals\n\n- A neighbour can borrow a tool for a week.\n")
	want := []PassageEntry{
		{ID: "p12.3", At: "goals/1", Words: "A neighbour can borrow a tool for", Changed: 12},
		{ID: "p14.1", At: "how-it-reads/2", Words: "Every goal is read in plain words", Changed: 14, Marked: true},
	}
	set, err := store.Load()
	if err != nil || len(set.Problems) != 0 {
		t.Fatalf("Load() = %v, %v", set.Problems, err)
	}
	loaded, found := set.Find("lending")
	if !found || !reflect.DeepEqual(loaded.Passages, want) {
		t.Fatalf("read passages %#v", loaded.Passages)
	}
	unchanged := func(step string) {
		t.Helper()
		header := headerOf(t, readFile(t, store, loaded.Path))
		if !strings.Contains(header, passagesHeader) {
			t.Fatalf("after %s the header's passages changed:\n%s", step, header)
		}
	}

	title := "Lending tools"
	if _, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Title: &title, Reason: "retitled"}, moment()); err != nil {
		t.Fatalf("Amend(title) error = %v", err)
	}
	header := headerOf(t, readFile(t, store, loaded.Path))
	if strings.Contains(header, "revisions:") {
		t.Fatalf("the long header was not folded:\n%s", header)
	}
	unchanged("folding the header into its short form")

	body := "# Lending\n\nA new opening paragraph.\n\n## Goals\n\n- A new first goal.\n- A neighbour can borrow a tool for two weeks.\n"
	if _, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Body: &body, Reason: "reworded"}, moment().Add(time.Hour)); err != nil {
		t.Fatalf("Amend(body) error = %v", err)
	}
	unchanged("a revision of the text")

	retired, err := store.Retire(domain.RoleArchitect, "lending", "replaced", moment().Add(2*time.Hour))
	if err != nil {
		t.Fatalf("Retire() error = %v", err)
	}
	loaded.Path = retired.Path
	unchanged("a retire")
	if !reflect.DeepEqual(retired.Passages, want) {
		t.Fatalf("retired passages %#v", retired.Passages)
	}
}

// An entry carrying a key the header does not know is refused like any other
// unknown key, so a mistyped entry fails visibly.
func TestAPassageEntryWithAnUnknownKeyIsRefused(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	write(t, store, designsHome+"/bad.md", "---\nid: bad\nkind: design\ntitle: Bad\nstatus: active\npassages:\n    - id: p1.1\n      place: goals/1\nrevision: 0\nchanged:\n    action: created\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: r\n---\n# Bad\n")
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if _, found := set.Find("bad"); found || len(set.Problems) != 1 {
		t.Fatalf("loaded a passage entry with an unknown key: %v", set.Problems)
	}
}

// Every string the passages field carries is bounded: an identity not of the
// form p12.3, or an address or first words over their limit, is refused when
// the document loads, so a run record holding the document stays a known size.
func TestAPassageEntryOutsideItsBoundsIsRefused(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("w", MaxPassageWordsBytes+1)
	for name, entry := range map[string]string{
		"an identity of another form": "    - id: twelve\n      at: goals/1\n      words: w\n      changed: 1\n",
		"no address":                  "    - id: p1.1\n      at: \"\"\n      words: w\n      changed: 1\n",
		"first words over the limit":  "    - id: p1.1\n      at: goals/1\n      words: " + long + "\n      changed: 1\n",
	} {
		store := newStore(t)
		write(t, store, designsHome+"/bad.md", "---\nid: bad\nkind: design\ntitle: Bad\nstatus: active\npassages:\n"+entry+"revision: 1\nchanged:\n    action: created\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: r\n---\n# Bad\n")
		set, err := store.Load()
		if err != nil {
			t.Fatalf("%s: Load() error = %v", name, err)
		}
		if _, found := set.Find("bad"); found || len(set.Problems) != 1 || !strings.Contains(set.Problems[0].Reason, "passages[0]") {
			t.Fatalf("%s: loaded an entry outside its bounds: %v", name, set.Problems)
		}
	}
}
