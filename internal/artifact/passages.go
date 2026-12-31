package artifact

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// This file is the one rule for a document's passages and which of them are
// agreed (docs/designs/passage-identity.md, section 1). A passage is a
// paragraph or a list entry at the top of a document's text, as the dashboard's
// page for one document draws them; its address is the anchor of the nearest
// heading above it and its place under that heading, counting from 1, and text
// above every heading is under "top". The page draws the text with the
// markdown-it library (internal/dashboard/assets/markdown-it.min.js), so the
// block rules in markdown.go follow that library's, rule for rule, as far as
// they decide where a top-level paragraph, list entry or heading begins and
// ends. The page marks Agreed from this list and holds no rule of its own, and
// a browser test fails where the two disagree on a fixture document.

// PassageEntry is one agreed passage's identity as a document's header records
// it under `passages` (passage-identity, section 2). The harness alone writes
// the field, when a revision its owner wrote is recorded (MatchPassages); a
// revision that carries no text, a retire and the folding of the header keep
// it exactly as read.
type PassageEntry struct {
	ID      string `yaml:"id" json:"id"`
	At      string `yaml:"at" json:"at"`
	Words   string `yaml:"words" json:"words"`
	Changed int    `yaml:"changed" json:"changed"`
	Marked  bool   `yaml:"marked,omitempty" json:"marked,omitempty"`
}

var passageID = regexp.MustCompile(`^p[0-9]{1,9}\.[0-9]{1,9}$`)

// passageEntryProblems reports what makes the header's passages field
// unusable: too many entries, an identity not of the form p12.3, or an address
// or first words that are empty or too long. Every string the header carries is
// bounded this way, so a run record holding a document stays a known size.
func passageEntryProblems(entries []PassageEntry) []error {
	var problems []error
	if len(entries) > MaxPassageEntries {
		problems = append(problems, fmt.Errorf("passages has %d entries, limit is %d", len(entries), MaxPassageEntries))
	}
	for index, entry := range entries {
		switch {
		case !passageID.MatchString(entry.ID):
			problems = append(problems, fmt.Errorf("passages[%d] id %q must be p, a revision number, a dot and a number, such as p12.3", index, entry.ID))
		case entry.At == "" || len(entry.At) > MaxPassageAddressBytes:
			problems = append(problems, fmt.Errorf("passages[%d] at is %d bytes; it must name an address of at most %d", index, len(entry.At), MaxPassageAddressBytes))
		case len(entry.Words) > MaxPassageWordsBytes:
			problems = append(problems, fmt.Errorf("passages[%d] words is %d bytes, limit is %d", index, len(entry.Words), MaxPassageWordsBytes))
		case entry.Changed < 0:
			problems = append(problems, fmt.Errorf("passages[%d] changed is %d; a revision number is never negative", index, entry.Changed))
		}
	}
	return problems
}

// Passage is one paragraph or list entry of a document's text: its address,
// and whether it is agreed and why. AgreedBy is "heading" where an agreed
// heading covers it, "marked" where its owner marked it agreed, and empty
// where it is not agreed. ID and Changed are its identity and the revision
// that last changed its words, where the header records one for it
// (WithIdentities), and Reworded is that revision where it is the revision
// being read and the passage was written in an earlier one.
type Passage struct {
	Address  string `json:"address"`
	Agreed   bool   `json:"agreed"`
	AgreedBy string `json:"agreed_by,omitempty"`
	ID       string `json:"id,omitempty"`
	Changed  int    `json:"changed,omitempty"`
	Reworded int    `json:"reworded,omitempty"`
}

// passageText is a passage with its words and the heading it sits under, in
// words, which the match reads and a refusal names, and its Markdown as
// written, code blocks left out.
type passageText struct {
	Passage
	words   string
	heading string
	source  string
	under   []string
}

// PassageReading is a passage with its words as the page draws them, the
// heading it sits under in words, empty above every heading, and its Markdown
// as written, code blocks left out, which its links are read from. Under is the
// anchor of every heading above it, outermost first: the sections it is in.
type PassageReading struct {
	Passage
	Words   string
	Heading string
	Source  string
	Under   []string
}

// ReadPassages is Passages with what each passage says and where it sits.
func ReadPassages(kind Kind, text string) []PassageReading {
	found := []PassageReading{}
	for _, each := range passageTexts(kind, text) {
		found = append(found, PassageReading{Passage: each.Passage, Words: each.words, Heading: each.heading, Source: each.source, Under: each.under})
	}
	return found
}

// agreedHeadings are the headings whose passages are agreed, by the kind of
// document they are in, in lower case with any section number left out: a
// goal under a goals document's Goals, a non-goal under Non-goals, a rule
// under Rules or a part's Rules that must hold, a decision under a design's or
// decision record's Decision or The ruling, and an invariant's Must hold.
var agreedHeadings = map[Kind][]string{
	KindGoals: {"goals"}, KindNonGoals: {"non-goals"}, KindRules: {"rules"}, KindPart: {"rules that must hold"},
	KindDesign: {"decision", "the ruling"}, KindDecision: {"decision", "the ruling"}, KindInvariant: {"must hold"},
}

var sectionNumber = regexp.MustCompile(`^\s*\d+(\.\d+)*\.?\s+`)

// AgreedHeading says whether a heading's words make the passages under it
// agreed in a document of kind.
func AgreedHeading(kind Kind, heading string) bool {
	words := strings.ToLower(strings.TrimSpace(sectionNumber.ReplaceAllString(heading, "")))
	for _, agreed := range agreedHeadings[kind] {
		if words == agreed {
			return true
		}
	}
	return false
}

// Passages splits a document's text, everything below its header, into its
// passages in reading order. A passage is agreed where any heading it sits
// under, at any level above it, is an agreed heading for kind. A list entry
// with no words still takes its place under its heading but is not a passage,
// as on the page.
func Passages(kind Kind, text string) []Passage {
	found := []Passage{}
	for _, each := range passageTexts(kind, text) {
		found = append(found, each.Passage)
	}
	return found
}

// passageTexts is Passages with each passage's words and heading.
func passageTexts(kind Kind, text string) []passageText {
	state := newBlockState(text)
	state.tokenize(0, state.lineMax)
	type heading struct {
		level        int
		text, anchor string
	}
	var (
		found  []passageText
		above  []heading
		used   = map[string]int{}
		counts = map[string]int{}
	)
	take := func(words, source string) {
		key, under := "top", ""
		if len(above) > 0 {
			key, under = above[len(above)-1].anchor, above[len(above)-1].text
		}
		counts[key]++
		if strings.TrimSpace(words) == "" {
			return
		}
		passage := passageText{Passage: Passage{Address: key + "/" + strconv.Itoa(counts[key])}, words: strings.Join(strings.Fields(words), " "), heading: under, source: source}
		for _, each := range above {
			passage.under = append(passage.under, each.anchor)
			if !passage.Agreed && AgreedHeading(kind, each.text) {
				passage.Agreed, passage.AgreedBy = true, "heading"
			}
		}
		found = append(found, passage)
	}
	tokens := state.tokens
	for index := 0; index < len(tokens); index++ {
		token := tokens[index]
		switch {
		case token.kind == "heading":
			// Every heading takes an anchor, wherever it is, so a heading inside a
			// list or a quotation numbers the ones after it as on the page.
			words := inlineText(token.content, state.references)
			anchor := headingAnchor(words, used)
			if token.level != 0 {
				continue
			}
			for len(above) > 0 && above[len(above)-1].level >= token.heading {
				above = above[:len(above)-1]
			}
			above = append(above, heading{level: token.heading, text: strings.TrimSpace(words), anchor: anchor})
		case token.kind == "paragraph" && token.level == 0:
			take(inlineText(token.content, state.references), token.content)
		case token.kind == "item" && token.nesting == 1 && token.level == 1:
			var words, source strings.Builder
			for index++; index < len(tokens) && !(tokens[index].kind == "item" && tokens[index].nesting == -1 && tokens[index].level == 1); index++ {
				inner := tokens[index]
				switch inner.kind {
				case "heading", "paragraph", "cell":
					source.WriteString(inner.content + "\n\n")
				}
				switch inner.kind {
				case "heading":
					headingAnchor(inlineText(inner.content, state.references), used)
					words.WriteString(inlineText(inner.content, state.references))
				case "paragraph", "cell":
					words.WriteString(inlineText(inner.content, state.references))
				case "code":
					words.WriteString(inner.content)
				}
			}
			take(words.String(), source.String())
		}
	}
	return found
}

// HeadingAnchor is the anchor the page gives the first heading with these words.
func HeadingAnchor(words string) string { return headingAnchor(words, map[string]int{}) }

// headingAnchor is the anchor the page gives a heading: its words in lower
// case, with letters, digits, underscores and hyphens kept, every space made a
// hyphen and everything else left out, numbered where an earlier heading took
// the same anchor. used holds the anchors taken so far, as the page's does.
func headingAnchor(words string, used map[string]int) string {
	var slug strings.Builder
	for _, r := range strings.ToLower(strings.TrimFunc(words, scriptSpace)) {
		switch {
		case isLetterOrNumber(r), r == '_', r == '-':
			slug.WriteRune(r)
		case scriptSpace(r):
			slug.WriteByte('-')
		}
	}
	anchor := slug.String()
	if n, taken := used[anchor]; taken {
		used[anchor] = n + 1
		return anchor + "-" + strconv.Itoa(n+1)
	}
	used[anchor] = 0
	return anchor
}
