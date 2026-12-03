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

// OnlyCheckedAtMoved refuses after unless it is before with the header's
// checked_at moved from one commit to the other and nothing else changed: no
// other line, no line added or taken away.
func OnlyCheckedAtMoved(before, after []byte, from, to string) error {
	expected, err := MoveCheckedAt(before, from, to)
	if err != nil {
		return err
	}
	if bytes.Equal(expected, after) {
		return nil
	}
	wanted, got := strings.Split(string(expected), "\n"), strings.Split(string(after), "\n")
	for index := 0; index < len(wanted) && index < len(got); index++ {
		if wanted[index] != got[index] {
			return fmt.Errorf("line %d changed, and only checked_at may: %q", index+1, oneLineCut(got[index]))
		}
	}
	return fmt.Errorf("the file has %d lines where moving checked_at leaves %d, and only checked_at may change", len(got), len(wanted))
}

func oneLineCut(line string) string {
	if len(line) > 120 {
		return line[:120] + "..."
	}
	return line
}
