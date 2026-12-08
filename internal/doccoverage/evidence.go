package doccoverage

import (
	"bufio"
	"context"
	"fmt"
	"path"
	"strings"
	"time"
)

// Answer is what a quick check after a landing found a document to be
// against the change (internal/doccheck), always said as words.
type Answer string

const (
	AnswerStillTrue  Answer = "still true"
	AnswerUntrue     Answer = "untrue"
	AnswerCannotTell Answer = "cannot tell"
)

// Valid reports one of the three answers.
func (a Answer) Valid() bool {
	return a == AnswerStillTrue || a == AnswerUntrue || a == AnswerCannotTell
}

// CheckResult is the latest quick check of one document, as the record of
// document checks in the harness's state folder holds it.
type CheckResult struct {
	// Commit is the landing the document was checked against.
	Commit string    `json:"commit"`
	At     time.Time `json:"at"`
	Answer Answer    `json:"answer"`
	Reason string    `json:"reason"`
	// Scheduled says the scheduled document pass made the check, against the
	// target branch as it then stood, rather than the quick check after one
	// landing.
	Scheduled bool `json:"scheduled,omitempty"`
	// ByPerson says a person's `yoyo document check` made the check, against
	// the target branch as it then stood.
	ByPerson bool `json:"by_person,omitempty"`
	// Written names the revision a writing turn of the architect's document
	// upkeep conversation wrote, empty for any other check. Such a check says
	// the revision waits to land, which stops being true once the document's
	// own file changes on the target branch after Commit (Stand).
	Written string `json:"written,omitempty"`
	// Built is how much of what the document describes the check found built,
	// for a document whose header does not say (Document.BuiltMissing), empty
	// where the check said nothing of it. The weekly header landing writes it
	// into the header (docs/designs/documents-pass.md, decision 3).
	Built string `json:"built,omitempty"`
	// Contradictions are the standing contradictions that mark this document
	// as the lower of two (Contradiction), whatever the latest answer above
	// says; a result may hold them and no answer at all, where the document
	// was never checked against the code.
	Contradictions []Contradiction `json:"contradictions,omitempty"`
}

// by says who made the check and against what, as a finding names it.
func (c CheckResult) by() string {
	if c.Scheduled {
		return "the scheduled document pass at " + short(c.Commit)
	}
	if c.ByPerson {
		return "a person's check at " + short(c.Commit)
	}
	return "the check after the landing of " + short(c.Commit)
}

// ReviewSummaryPath is the summary of the review of every design against the
// code (yoyodyne-ifd.437.84), whose table of verdicts seeds the first list of
// documents due. A repository without it is seeded with nothing.
const ReviewSummaryPath = "docs/history/diagnoses/yoyodyne-ifd-437-84-0.md"

// reviewReadBy is the end of the day the review read the code, November 21,
// 2026, in Pacific time. A document revised after it was revised knowing the
// review's findings or written after it, so the review says nothing of it.
var reviewReadBy = time.Date(2026, 11, 22, 8, 0, 0, 0, time.UTC)

// seed is what the review found of one design, as the list starts from it.
type seed struct {
	state   State
	finding string
}

// readSeeds reads the review's table of verdicts at head: one row for each
// design, naming it and its verdict. A verdict saying the design is current
// seeds it as current; any other, partly stale or mostly a plan not built,
// seeds it as needs update.
func readSeeds(ctx context.Context, git Git, head string) (map[string]seed, error) {
	exists, err := git.Exists(ctx, head, ReviewSummaryPath)
	if err != nil || !exists {
		return nil, err
	}
	content, err := git.Show(ctx, head, ReviewSummaryPath)
	if err != nil {
		return nil, fmt.Errorf("read the design review's summary: %w", err)
	}
	return parseSeeds(string(content)), nil
}

func parseSeeds(content string) map[string]seed {
	seeds := map[string]seed{}
	inTable := false
	scanner := bufio.NewScanner(strings.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if strings.HasPrefix(line, "## ") {
			inTable = line == "## Verdict for each document"
			continue
		}
		if !inTable || !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		if len(cells) < 3 {
			continue
		}
		name, verdict := strings.TrimSpace(cells[1]), strings.TrimSpace(cells[2])
		if fields := strings.Fields(name); len(fields) > 0 {
			name = fields[0]
		}
		if name == "" || name == "Document" || strings.HasPrefix(name, "-") {
			continue
		}
		state := StateNeedsUpdate
		if strings.HasPrefix(verdict, "current") {
			state = StateCurrent
		}
		seeds[name] = seed{state: state,
			finding: fmt.Sprintf("the review of every design against the code (yoyodyne-ifd.437.84) found it %s; see %s and the group report beside it", verdict, ReviewSummaryPath)}
	}
	return seeds
}

// seedFor is where the review leaves a document that has neither a check nor
// a header saying it was checked: what the review found, for a design it
// read; needs review, for a design it did not read; and nothing for anything
// else, or for a document revised since the review.
func seedFor(seeds map[string]seed, document Document) (seed, bool) {
	if seeds == nil || document.Kind != kindDesign || document.Revised.After(reviewReadBy) {
		return seed{}, false
	}
	if found, ok := seeds[strings.TrimSuffix(path.Base(document.Path), ".md")]; ok {
		return found, true
	}
	return seed{state: StateNeedsReview,
		finding: "the review of every design against the code (yoyodyne-ifd.437.84) has no findings for it, and no check of it is recorded"}, true
}

// kindDesign is the kind of a design document.
const kindDesign = "design"
