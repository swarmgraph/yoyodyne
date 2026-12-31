package readmodel

// Search on the page for one document
// (docs/designs/document-tree-as-the-specification.md, section 7): the titles
// and the text of every document in the tree, at the commit the Design
// Documents reading was taken at, worked out here rather than in the browser,
// which holds only the document it shows.

import (
	"context"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// The bounds on one search: the longest words it takes, the most documents it
// answers with, the most passages it quotes from one document, and the most
// bytes of one quoted passage.
const (
	MaxSearchWordsBytes  = 200
	maxSearchDocuments   = 50
	maxSearchPassages    = 3
	maxSearchQuotedBytes = 240
)

// DocumentSearch is what a search found. Searched is how many documents were
// looked through, and Unread how many of them by title only, because their
// text could not be read; More says documents past the first
// maxSearchDocuments were found and left out.
type DocumentSearch struct {
	Words    string          `json:"words"`
	Commit   string          `json:"commit"`
	Searched int             `json:"searched"`
	Unread   int             `json:"unread"`
	Found    []DocumentFound `json:"found"`
	More     bool            `json:"more,omitempty"`
}

// DocumentFound is one document holding the words: whether its title holds
// them, how many of its passages do, and up to three of those passages quoted.
type DocumentFound struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Kind     string   `json:"kind"`
	Address  string   `json:"address"`
	InTitle  bool     `json:"in_title"`
	Matches  int      `json:"matches"`
	Passages []string `json:"passages"`
}

// SearchDocuments looks for words, as one phrase and ignoring case, in the
// title and text of every document in the reading's tree. A document's text
// is the one the reading kept; where it kept none, as a reading built
// elsewhere keeps none, it is read with read at the reading's commit, and one
// that cannot be read is searched by its title alone and counted under Unread.
// Documents whose title holds the words come first, then those with the most
// passages holding them. shown is the filter in force on the tree
// (FilterDocuments), and only documents it shows are looked through.
func SearchDocuments(ctx context.Context, reading DesignDocuments, words, shown string, read func(ctx context.Context, commit, path string) ([]byte, error)) DocumentSearch {
	search := DocumentSearch{Words: words, Commit: reading.Commit, Found: []DocumentFound{}}
	wanted := strings.ToLower(strings.TrimSpace(words))
	if wanted == "" {
		return search
	}
	filter := FilterDocuments(reading, shown)
	for _, line := range reading.Tree {
		if !filter.Holds(line.ID) {
			continue
		}
		search.Searched++
		text, kept := reading.texts[line.ID]
		if !kept {
			content, err := read(ctx, reading.Commit, line.Path)
			switch body, bodyErr := artifact.DocumentBody(content); {
			case err != nil:
				search.Unread++
			case bodyErr != nil:
				// A file whose header cannot be told apart is searched whole, as
				// its page shows it whole.
				text = string(content)
			default:
				text = body
			}
		}
		found := DocumentFound{ID: line.ID, Title: titleOf(line), Kind: line.Kind, Address: line.Address,
			InTitle: strings.Contains(strings.ToLower(titleOf(line)), wanted), Passages: []string{}}
		for _, passage := range passagesOf(text) {
			at := strings.Index(strings.ToLower(passage), wanted)
			if at < 0 {
				continue
			}
			found.Matches++
			if len(found.Passages) < maxSearchPassages {
				found.Passages = append(found.Passages, quoteAround(passage, at))
			}
		}
		if found.InTitle || found.Matches > 0 {
			search.Found = append(search.Found, found)
		}
	}
	sort.SliceStable(search.Found, func(i, j int) bool {
		first, second := search.Found[i], search.Found[j]
		if first.InTitle != second.InTitle {
			return first.InTitle
		}
		if first.Matches != second.Matches {
			return first.Matches > second.Matches
		}
		return first.Title < second.Title
	})
	if len(search.Found) > maxSearchDocuments {
		search.Found, search.More = search.Found[:maxSearchDocuments], true
	}
	return search
}

// passagesOf is a document's text in passages, as the page draws them near
// enough: lines with no blank line between them, each joined into one line.
func passagesOf(text string) []string {
	var passages []string
	for _, block := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n\n") {
		if joined := strings.Join(strings.Fields(block), " "); joined != "" {
			passages = append(passages, joined)
		}
	}
	return passages
}

// quoteAround is a passage cut to at most maxSearchQuotedBytes around the
// place at, with an ellipsis where it was cut, on whole characters.
func quoteAround(passage string, at int) string {
	if len(passage) <= maxSearchQuotedBytes {
		return passage
	}
	start := max(at-maxSearchQuotedBytes/3, 0)
	for start > 0 && !utf8.RuneStart(passage[start]) {
		start--
	}
	end := min(start+maxSearchQuotedBytes, len(passage))
	for end < len(passage) && !utf8.RuneStart(passage[end]) {
		end++
	}
	quoted := passage[start:end]
	if start > 0 {
		quoted = "…" + quoted
	}
	if end < len(passage) {
		quoted += "…"
	}
	return quoted
}
