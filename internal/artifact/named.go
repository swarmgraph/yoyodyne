package artifact

import (
	pathpkg "path"
	"slices"
	"strings"
)

// NamedIn reports a work item's text naming the document as a document, in a
// form ordinary prose does not produce:
//
//   - its repository-relative path, "docs/designs/follow-ups.md";
//   - its file name as a whole word, "follow-ups.md";
//   - its identifier as a whole word, only where the identifier is three or
//     more words joined by hyphens or carries a digit: "v1-harness-design",
//     "portable-agent-configuration".
//
// An identifier of one word ("brief", "dashboard") or two ("follow-ups",
// "epic-mode") is as often the ordinary word in a sentence as the document,
// and an item counted as naming a document waits on a revision of it that may
// never come, so those identifiers written alone name nothing. Identifiers
// are matched as written, so "artifact-contract-notes" does not name
// "artifact-contract".
func (a Artifact) NamedIn(text string) bool {
	path := strings.TrimSpace(a.Path)
	if path != "" && strings.Contains(text, path) {
		return true
	}
	if name := pathpkg.Base(path); path != "" && strings.HasSuffix(name, ".md") && containsWord(text, name) {
		return true
	}
	id := strings.TrimSpace(a.ID)
	return unlikeProse(id) && containsWord(text, id)
}

// unlikeProse reports an identifier that ordinary prose does not write: three
// or more words joined by hyphens, or two or more with a digit among them.
func unlikeProse(id string) bool {
	words := strings.Split(id, "-")
	if len(words) < 2 || slices.Contains(words, "") {
		return false
	}
	return len(words) >= 3 || strings.ContainsAny(id, "0123456789")
}

// containsWord reports word in text with no identifier byte either side of
// it, so a match running into a longer identifier is not one.
func containsWord(text, word string) bool {
	if word == "" {
		return false
	}
	for offset := 0; ; {
		found := strings.Index(text[offset:], word)
		if found < 0 {
			return false
		}
		start := offset + found
		end := start + len(word)
		if (start == 0 || !artifactIDByte(text[start-1])) && (end == len(text) || !artifactIDByte(text[end])) {
			return true
		}
		offset = start + 1
	}
}

// artifactIDByte reports a byte that can continue an artifact identifier, so a
// match running into one is part of a longer word.
func artifactIDByte(b byte) bool {
	return b == '-' || b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
