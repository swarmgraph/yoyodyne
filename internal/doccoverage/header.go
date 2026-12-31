package doccoverage

// Moving checked_at in a document's header, for the weekly header landing
// (docs/designs/design-document-upkeep.md, section 5). The move rewrites the
// one header line that holds the field and leaves every other byte of the
// file as it was, so a reviewer, and the check that refuses anything more,
// can compare the file line by line.

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
)

// checkedAtLine is the header line that records checked_at at commit.
func checkedAtLine(commit string) string { return "checked_at: " + commit }

// headerLines splits content into its lines and says which of them are the
// header: the lines between the opening "---" and the next "---".
func headerLines(content []byte) ([]string, int, error) {
	lines := strings.SplitAfter(string(content), "\n")
	if len(lines) == 0 || strings.TrimRight(lines[0], "\r\n") != "---" {
		return nil, 0, errors.New("the document has no header")
	}
	for index := 1; index < len(lines); index++ {
		if strings.TrimRight(lines[index], "\r\n") == "---" {
			return lines, index, nil
		}
	}
	return nil, 0, errors.New("the document's header is not closed")
}

// unquoted is a header value without the quotes YAML allows around it.
func unquoted(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		return value[1 : len(value)-1]
	}
	return value
}

// checkedAtIndex is the header line holding checked_at, and its value.
func checkedAtIndex(lines []string, end int) (int, string, bool) {
	for index := 1; index < end; index++ {
		if value, found := strings.CutPrefix(strings.TrimRight(lines[index], "\r\n"), "checked_at:"); found {
			return index, unquoted(value), true
		}
	}
	return 0, "", false
}

// MoveCheckedAt is content with the header's checked_at moved from one commit
// to another, and nothing else changed. It refuses a document whose header
// does not record checked_at at from.
func MoveCheckedAt(content []byte, from, to string) ([]byte, error) {
	lines, end, err := headerLines(content)
	if err != nil {
		return nil, err
	}
	index, value, found := checkedAtIndex(lines, end)
	if !found {
		return nil, errors.New("the document's header records no checked_at")
	}
	if value != from {
		return nil, fmt.Errorf("the document's header records checked_at %s, not %s", short(value), short(from))
	}
	ending := lines[index][len(strings.TrimRight(lines[index], "\r\n")):]
	lines[index] = checkedAtLine(to) + ending
	return []byte(strings.Join(lines, "")), nil
}

func oneLineCut(line string) string {
	if len(line) > 120 {
		return line[:120] + "..."
	}
	return line
}

// HeaderEdit is everything the weekly header landing may change in one file
// (docs/designs/documents-pass.md, decisions 3 and 4): checked_at moved from
// one commit to another, built written where the header has none or in place of
// the one value the edit names, and the "Part of" line under the title rewritten from the chain of parents. Each is
// left alone where the edit does not ask for it: checked_at where From and To
// are the same, built where Built is empty, and the "Part of" line where
// RewritePartOf is false.
type HeaderEdit struct {
	From, To string
	Built    string
	// BuiltFrom is the value Built replaces, empty for a header with none.
	BuiltFrom     string
	PartOf        []string
	RewritePartOf bool
}

// builtLine is the header line that records built.
func builtLine(value string) string { return "built: " + value }

// builtIndex is the header line holding built, and false where there is none.
func builtIndex(lines []string, end int) (int, bool) {
	for index := 1; index < end; index++ {
		if strings.HasPrefix(strings.TrimRight(lines[index], "\r\n"), "built:") {
			return index, true
		}
	}
	return 0, false
}

// EditHeader is content with the edit made and nothing else changed. It
// refuses a header that does not record checked_at at From where the edit
// moves it, and one whose built value is not the one the edit names it as
// replacing.
func EditHeader(content []byte, edit HeaderEdit) ([]byte, error) {
	if edit.From != edit.To {
		moved, err := MoveCheckedAt(content, edit.From, edit.To)
		if err != nil {
			return nil, err
		}
		content = moved
	}
	lines, end, err := headerLines(content)
	if err != nil {
		return nil, err
	}
	if edit.Built != "" {
		if index, found := builtIndex(lines, end); found || edit.BuiltFrom != "" {
			if held := builtIn(content); held != edit.BuiltFrom || held == "" {
				return nil, fmt.Errorf("the document's header records built as %q, and the landing names %q as the value it replaces", held, edit.BuiltFrom)
			}
			ending := lines[index][len(strings.TrimRight(lines[index], "\r\n")):]
			lines[index] = builtLine(edit.Built) + ending
			return partOfEdited(lines, end, edit), nil
		}
		// built goes under checked_at where the header has it, as a write
		// places it, and otherwise at the end of the header.
		at, ending := end, "\n"
		if index, _, found := checkedAtIndex(lines, end); found {
			at = index + 1
			ending = lines[index][len(strings.TrimRight(lines[index], "\r\n")):]
		}
		lines = append(append(append([]string(nil), lines[:at]...), builtLine(edit.Built)+ending), lines[at:]...)
		end++
	}
	return partOfEdited(lines, end, edit), nil
}

// partOfEdited is lines joined, with the "Part of" line rewritten where the
// edit asks for it.
func partOfEdited(lines []string, end int, edit HeaderEdit) []byte {
	if edit.RewritePartOf {
		header := strings.Join(lines[:end+1], "")
		body := strings.Join(lines[end+1:], "")
		return []byte(header + artifact.PlacePartOf(body, edit.PartOf))
	}
	return []byte(strings.Join(lines, ""))
}

// OnlyHeaderEdited refuses after unless it is before with exactly the edit
// made and nothing else changed: no other line, no line added or taken away,
// and no built line that was already there changed.
func OnlyHeaderEdited(before, after []byte, edit HeaderEdit) error {
	expected, err := EditHeader(before, edit)
	if err != nil {
		return err
	}
	if bytes.Equal(expected, after) {
		return nil
	}
	wanted, got := strings.Split(string(expected), "\n"), strings.Split(string(after), "\n")
	for index := 0; index < len(wanted) && index < len(got); index++ {
		if wanted[index] != got[index] {
			return fmt.Errorf("line %d changed, and only checked_at, the built value the landing names and the Part of line may: %q", index+1, oneLineCut(got[index]))
		}
	}
	return fmt.Errorf("the file has %d lines where the landing's edit leaves %d, and only checked_at, the built value the landing names and the Part of line may change", len(got), len(wanted))
}

// PartOfStale reports a document whose "Part of" line under its title is not
// the one the chain of parents gives: a line naming another chain, a line
// where the document has no parent, or no line where it has one.
func PartOfStale(content []byte, chain []string) (bool, error) {
	lines, end, err := headerLines(content)
	if err != nil {
		return false, err
	}
	current, found := artifact.PartOfLine(strings.Join(lines[end+1:], ""))
	if len(chain) == 0 {
		return found, nil
	}
	return !found || current != artifact.PartOfText(chain), nil
}

// SameText reports two copies of a document that say the same thing: they
// differ in nothing but what a weekly header landing writes, which is
// checked_at, built, and the "Part of" line under the title.
func SameText(before, after []byte) (bool, error) {
	if bytes.Equal(before, after) {
		return true, nil
	}
	first, err := textOf(before)
	if err != nil {
		return false, err
	}
	second, err := textOf(after)
	return err == nil && first == second, err
}

// textOf is a document without the parts a weekly header landing writes.
func textOf(content []byte) (string, error) {
	lines, end, err := headerLines(content)
	if err != nil {
		return "", err
	}
	var kept strings.Builder
	for _, line := range lines[:end+1] {
		if !strings.HasPrefix(line, "checked_at:") && !strings.HasPrefix(line, "built:") {
			kept.WriteString(line)
		}
	}
	kept.WriteString(artifact.PlacePartOf(strings.Join(lines[end+1:], ""), nil))
	return kept.String(), nil
}
