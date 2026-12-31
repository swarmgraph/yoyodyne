package goal

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The lines a work item's notes keep for the documents it builds
// (docs/designs/what-is-built-and-what-is-wanted.md, ruling 1), beside the ones
// for the passages it serves (passages.go). Like those, they are only ever
// added, and the newest line for a document decides.

// BuildsPrefix opens the line that records that the item builds a document,
// BuildsEndedPrefix the one that ends that, and BuildsNothing is the whole line
// that says only that the question was answered for the item: a document
// recorded later still counts.
const (
	BuildsPrefix      = "Builds document:"
	BuildsEndedPrefix = "No longer builds document:"
	BuildsNothing     = "Builds no document"
)

// MaxBuiltDocuments is the most documents one list of a tracker action names.
const MaxBuiltDocuments = 3

// BuiltDocument is one document an item builds, and the revision it stood at
// when that was recorded.
type BuiltDocument struct {
	Document string
	Revision int
}

var (
	buildsLine      = regexp.MustCompile(`^` + BuildsPrefix + ` (\S+) at revision ([0-9]{1,9})$`)
	buildsEndedLine = regexp.MustCompile(`^` + BuildsEndedPrefix + ` (\S+)$`)
)

// Note is the line that records the link. Everything that writes one goes
// through here, so what is written is always what BuildsIn reads back.
func (b BuiltDocument) Note() string {
	return fmt.Sprintf("%s %s at revision %d", BuildsPrefix, b.Document, b.Revision)
}

// EndedNote is the line that records that the item no longer builds the
// document.
func (b BuiltDocument) EndedNote() string { return BuildsEndedPrefix + " " + b.Document }

// BuildsIn is the documents a work item's notes say it builds, newest line
// first.
func BuildsIn(notes string) []BuiltDocument {
	building, _ := readBuilds(notes)
	return building
}

// HoldsBuildsLine reports whether text holds any of the three lines. For an
// item's notes that is whether anybody has said which document it builds.
func HoldsBuildsLine(text string) bool {
	_, held := readBuilds(text)
	return held
}

func readBuilds(notes string) (building []BuiltDocument, held bool) {
	var decided []string
	for _, line := range slices.Backward(strings.Split(notes, "\n")) {
		line = strings.TrimSpace(line)
		if line == BuildsNothing {
			held = true
		} else if found := buildsEndedLine.FindStringSubmatch(line); found != nil {
			held = true
			decided = append(decided, found[1])
		} else if found := buildsLine.FindStringSubmatch(line); found != nil {
			held = true
			if revision, err := strconv.Atoi(found[2]); err == nil && !slices.Contains(decided, found[1]) {
				decided = append(decided, found[1])
				building = append(building, BuiltDocument{Document: found[1], Revision: revision})
			}
		}
	}
	return building, held
}

// SaysBuildsNothing reports whether a work item's notes hold the line saying it
// builds no document.
func SaysBuildsNothing(notes string) bool {
	return slices.ContainsFunc(strings.Split(notes, "\n"), func(line string) bool { return strings.TrimSpace(line) == BuildsNothing })
}

// The two lines that answer whether an item is an epic
// (docs/designs/epics-nobody-has-named.md, ruling 1): work with one outcome,
// finished when its pieces are, or a heading that only collects work of one
// kind. They are only ever added, and the newest decides.
const (
	CountsAsEpic = "Counts as an epic"
	NotAnEpic    = "Does not count as an epic"
)

// EpicNote is the line that records the answer.
func EpicNote(epic bool) string {
	if epic {
		return CountsAsEpic
	}
	return NotAnEpic
}

// EpicAnswer is what a work item's notes say of whether it counts as an epic,
// and whether they say it at all.
func EpicAnswer(notes string) (epic, answered bool) {
	for _, line := range slices.Backward(strings.Split(notes, "\n")) {
		switch strings.TrimSpace(line) {
		case CountsAsEpic:
			return true, true
		case NotAnEpic:
			return false, true
		}
	}
	return false, false
}
