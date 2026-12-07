package artifact

// The size line every editor is handed with a document: its level in the
// document tree, its size below the header against its level's limit, the room
// left, the chain of parents above it, and, when less than a tenth of the limit
// is left, the words "split rather than add" (docs/designs/documents-pass.md,
// decision 12). It is told up front so a role, a developer, the upkeep turn or a
// reviewer knows before adding to a document whether it has room for it.

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v3"
)

// OverviewID is the id of the one document at the top of the tree, level 0.
const OverviewID = "overview"

// The limits by level, counted as the bytes of the text below the header.
const (
	MaxOverviewBytes   = 12 << 10
	MaxLevelOneBytes   = MaxPartBytes
	MaxLevelTwoBytes   = 60 << 10
	splitRatherThanAdd = "Less than a tenth of the limit is left: split rather than add."
)

// Size is where one document stands against its level's limit.
type Size struct {
	ID    string
	Level int
	// Bytes is the text below the header, trimmed as PartProblems trims it.
	Bytes int
	Limit int
	// Chain is the ids above the document, the top first and its own parent
	// last, empty for a document not placed in the tree yet.
	Chain []string
}

// Room is what is left below the limit, negative for a document over it.
func (s Size) Room() int { return s.Limit - s.Bytes }

// Crowded reports a document with less than a tenth of its limit left.
func (s Size) Crowded() bool { return s.Room()*10 < s.Limit }

// LimitForLevel is the limit for a document at level.
func LimitForLevel(level int) int {
	switch {
	case level <= 0:
		return MaxOverviewBytes
	case level == 1:
		return MaxLevelOneBytes
	default:
		return MaxLevelTwoBytes
	}
}

// LevelOf is the level of a document of kind with id, given the chain above
// it. The overview is level 0; part descriptions and the product home are level
// 1 wherever they sit; everything else is level 2, or one below its parent's
// level where the chain runs deeper than a part description.
func LevelOf(id string, kind Kind, chain []string) int {
	switch {
	case id == OverviewID && len(chain) == 0:
		return 0
	case kind == KindPart || kind == KindBrief || kind == KindGoals || kind == KindNonGoals || kind == KindRules:
		return 1
	default:
		return max(2, len(chain))
	}
}

// SizeOfDocument reads content, a governed document's whole file, into its
// Size. It reports false for content that is not such a document: no header,
// a header that names no id or kind, or an invariant, which sits outside the
// tree. The chain is read from the "Part of" line the harness writes under the
// title where that line ends in the header's parent, and is the parent alone
// otherwise, because a line written before the parent last changed names a
// chain that no longer holds.
func SizeOfDocument(content string) (Size, bool) {
	metadata, body, err := splitDocument(content)
	if err != nil {
		return Size{}, false
	}
	var header struct {
		ID     string `yaml:"id"`
		Kind   Kind   `yaml:"kind"`
		Parent string `yaml:"parent"`
	}
	if err := yaml.Unmarshal([]byte(metadata), &header); err != nil {
		return Size{}, false
	}
	id, parent := strings.TrimSpace(header.ID), strings.TrimSpace(header.Parent)
	if id == "" || !header.Kind.Valid() || header.Kind == KindInvariant {
		return Size{}, false
	}
	var chain []string
	if parent != "" {
		chain = []string{parent}
		if written := partOfChain(body); len(written) > 0 && written[len(written)-1] == parent {
			chain = written
		}
	}
	level := LevelOf(id, header.Kind, chain)
	return Size{ID: id, Level: level, Bytes: len(strings.TrimSpace(body)), Limit: LimitForLevel(level), Chain: chain}, true
}

// partOfChain is the chain the "Part of" line under body's title names, or
// nil where it has none.
func partOfChain(body string) []string {
	lines := strings.Split(body, "\n")
	for index, line := range lines {
		if !strings.HasPrefix(line, "# ") {
			continue
		}
		for _, next := range lines[index+1:] {
			if strings.TrimSpace(next) == "" {
				continue
			}
			if !strings.HasPrefix(next, PartOfPrefix) {
				return nil
			}
			var chain []string
			for _, id := range strings.Split(strings.TrimPrefix(next, PartOfPrefix), strings.TrimSpace(partOfSeparator)) {
				if id = strings.TrimSpace(id); id != "" {
					chain = append(chain, id)
				}
			}
			return chain
		}
		return nil
	}
	return nil
}

// Line is the sentence handed with the document, on one line.
func (s Size) Line() string {
	var line strings.Builder
	fmt.Fprintf(&line, "Size of %s: level %d, %s of its %s byte limit below the header, ", s.ID, s.Level, groupedBytes(s.Bytes), groupedBytes(s.Limit))
	if room := s.Room(); room >= 0 {
		fmt.Fprintf(&line, "%s bytes left.", groupedBytes(room))
	} else {
		fmt.Fprintf(&line, "%s bytes over the limit, so nothing is left.", groupedBytes(-room))
	}
	if len(s.Chain) == 0 {
		line.WriteString(" It is not placed in the document tree yet, so no document is above it.")
	} else {
		fmt.Fprintf(&line, " Above it: %s.", strings.Join(s.Chain, partOfSeparator))
	}
	if s.Crowded() {
		line.WriteString(" " + splitRatherThanAdd)
	}
	return line.String()
}

// DocumentSizeLine is Line for content where it is a governed document, and
// empty otherwise.
func DocumentSizeLine(content string) string {
	size, ok := SizeOfDocument(content)
	if !ok {
		return ""
	}
	return size.Line()
}

// groupedBytes writes a count with commas between each three digits.
func groupedBytes(count int) string {
	digits := fmt.Sprint(count)
	var grouped strings.Builder
	for index, digit := range digits {
		if index > 0 && (len(digits)-index)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteRune(digit)
	}
	return grouped.String()
}
