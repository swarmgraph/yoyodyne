package artifact

// The "Part of" line the harness writes under a document's title: the chain of
// parents from the top of the document tree down to the document's own parent,
// by id (docs/designs/documents-pass.md, decision 11). It is the harness's line
// rather than the owner's, so every write of the document drops whatever line
// stood there and writes it afresh from the parents as they now stand.

import (
	"fmt"
	"strings"
)

// PartOfPrefix opens the line.
const PartOfPrefix = "Part of: "

// partOfSeparator joins the ids in the line, the top of the tree first.
const partOfSeparator = " > "

// maxParentChain bounds how far up a chain is followed, so a tree with a loop
// written by hand cannot make a write walk forever.
const maxParentChain = 32

// ParentChain is the ids above a document in the tree, the top first and the
// document's own parent last, empty for one with no parent. A parent that names
// no document in the set ends the chain there, and so does a loop, which the
// write of the document that would close it refuses (checkParent).
func ParentChain(set Set, recorded Artifact) []string {
	var chain []string
	seen := map[string]bool{recorded.ID: true}
	parent := strings.TrimSpace(recorded.Parent)
	for parent != "" && !seen[parent] && len(chain) < maxParentChain {
		seen[parent] = true
		chain = append(chain, parent)
		above, found := set.Find(parent)
		if !found {
			break
		}
		parent = strings.TrimSpace(above.Parent)
	}
	for first, last := 0, len(chain)-1; first < last; first, last = first+1, last-1 {
		chain[first], chain[last] = chain[last], chain[first]
	}
	return chain
}

// checkParent refuses a parent that names no document in the set, and one
// whose own chain runs back through the document being written, which would
// make the tree a loop.
func checkParent(set Set, recorded Artifact) error {
	parent := strings.TrimSpace(recorded.Parent)
	if parent == "" {
		return nil
	}
	above, found := set.Find(parent)
	if !found {
		return fmt.Errorf("parent %q names no document recorded in %s; a parent is the id of an existing document", parent, strings.Join(set.Homes, ", "))
	}
	for steps := 0; steps < maxParentChain; steps++ {
		next := strings.TrimSpace(above.Parent)
		if next == "" {
			return nil
		}
		if next == recorded.ID {
			return fmt.Errorf("parent %q sits under %q itself, so the tree would loop; a document is never above its own parent", parent, recorded.ID)
		}
		if above, found = set.Find(next); !found {
			return nil
		}
	}
	return nil
}

// PartOfText is the "Part of" line chain gives.
func PartOfText(chain []string) string {
	return PartOfPrefix + strings.Join(chain, partOfSeparator)
}

// PartOfLine is the "Part of" line body holds where PlacePartOf looks for it,
// directly under its title, and false where it holds none.
func PartOfLine(body string) (string, bool) {
	lines := strings.Split(body, "\n")
	next := 0
	for index, line := range lines {
		if strings.HasPrefix(line, "# ") {
			next = index + 1
			break
		}
	}
	for next < len(lines) && strings.TrimSpace(lines[next]) == "" {
		next++
	}
	if next < len(lines) && strings.HasPrefix(lines[next], PartOfPrefix) {
		return strings.TrimRight(lines[next], "\r"), true
	}
	return "", false
}

// withPartOf is body with the "Part of" line under its title written from the
// document's parents as the set now holds them, after refusing a parent that
// cannot stand. A document with no parent has the line removed.
func (s Store) withPartOf(recorded Artifact, body string) (string, error) {
	if recorded.Kind == KindInvariant {
		return body, nil
	}
	set, err := s.Load()
	if err != nil {
		return "", err
	}
	if err := checkParent(set, recorded); err != nil {
		return "", fmt.Errorf("artifact %q: %w", recorded.ID, err)
	}
	return PlacePartOf(body, ParentChain(set, recorded)), nil
}

// PlacePartOf is body with any "Part of" line directly under its title
// removed, and, where chain names any parent, a fresh one written there. The
// title is the first level one heading; a body with none takes the line at its
// top.
func PlacePartOf(body string, chain []string) string {
	lines := strings.Split(body, "\n")
	title := -1
	for index, line := range lines {
		if strings.HasPrefix(line, "# ") {
			title = index
			break
		}
	}
	// Drop an existing line: the first non-blank line after the title, or the
	// first non-blank line of a body with no title.
	start := title + 1
	next := start
	for next < len(lines) && strings.TrimSpace(lines[next]) == "" {
		next++
	}
	if next < len(lines) && strings.HasPrefix(lines[next], PartOfPrefix) {
		end := next + 1
		for end < len(lines) && strings.TrimSpace(lines[end]) == "" {
			end++
		}
		if title >= 0 {
			// Keep one blank line between the title and what follows it.
			kept := []string{}
			if end < len(lines) {
				kept = []string{""}
			}
			lines = append(append(append([]string(nil), lines[:start]...), kept...), lines[end:]...)
		} else {
			lines = append(append([]string(nil), lines[:next]...), lines[end:]...)
		}
	}
	if len(chain) == 0 {
		return strings.Join(lines, "\n")
	}
	line := PartOfText(chain)
	inserted := []string{line, ""}
	if title >= 0 {
		inserted = []string{"", line}
		if start >= len(lines) || strings.TrimSpace(lines[start]) != "" {
			inserted = append(inserted, "")
		}
	} else if start < len(lines) && strings.TrimSpace(lines[start]) == "" {
		// The body opens with a blank line, which stays above the new line.
		start++
		inserted = []string{line, ""}
	}
	lines = append(append(append([]string(nil), lines[:start]...), inserted...), lines[start:]...)
	return strings.Join(lines, "\n")
}
