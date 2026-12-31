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
	// FirstSection and LastSection are the headings the part a check made in
	// parts found untrue begins and ends with, the first empty where the part
	// begins above the first heading, and both empty where none was recorded.
	FirstSection string `json:"first_section,omitempty"`
	LastSection  string `json:"last_section,omitempty"`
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
	// Unmarked are the standing contradictions recorded as marking neither
	// document, held under the one in Lower (the function Unmarked).
	Unmarked []Contradiction `json:"unmarked,omitempty"`
	// From is the commit the change the check was handed starts from, or would
	// have started from where it sent nothing, and Whole says it was handed the
	// covered files whole instead (docs/designs/checking-documents-too-large-to-check.md,
	// point 1). Both are empty for a line written before checks recorded them.
	// For such a line that sent nothing, From is read from the latest earlier
	// check of the document that sent something, and where there is none both
	// stay empty, which means the header's checked_at, or the covered files
	// whole where the header has none (point 6, Resolve).
	From  string `json:"from,omitempty"`
	Whole bool   `json:"whole,omitempty"`
	// SentNothing says the check sent nothing, so it never moves the
	// document's starting point: Stand takes From as the last check instead of
	// Commit. TooLarge says it sent nothing because something was too large.
	SentNothing bool `json:"sent_nothing,omitempty"`
	// SentBefore says, of a check that sent nothing, that an earlier check of
	// the document did send something, so the document has been checked.
	SentBefore bool `json:"sent_before,omitempty"`
	TooLarge   bool `json:"too_large,omitempty"`
	// TooLargeEvenInParts says neither the change from the starting point nor
	// the covered files whole fit in the calls a round's later check may make,
	// so the document should cover less code or be split.
	TooLargeEvenInParts bool `json:"too_large_even_in_parts,omitempty"`
	// OwedAt is when a check that sent nothing was made, where this check is
	// the first since it that sent something, and Owed and OwedWhole the
	// starting point it left the document at, read as From and Whole are. Such
	// a check clears the document only where it saw everything since that
	// starting point (SawEverything). OwedAt is the zero time for every other
	// check.
	Owed      string    `json:"owed,omitempty"`
	OwedWhole bool      `json:"owed_whole,omitempty"`
	OwedAt    time.Time `json:"owed_at,omitzero"`
}

// owes says the check is the first that sent something after one that sent
// nothing, so what it saw has to be held against where that one left the
// document.
func (c CheckResult) owes() bool { return !c.OwedAt.IsZero() }

// Resolve fills in, from header, the document's checked_at, a starting point
// the record leaves to the header: that of a line that sent nothing and was
// written before checks recorded where their change started, with no earlier
// check that sent something, and the same one owed by the check after it. An
// empty header is the covered files whole.
func (c CheckResult) Resolve(header string) CheckResult {
	if c.SentNothing && c.From == "" && !c.Whole {
		c.From, c.Whole = header, header == ""
	}
	if c.owes() && c.Owed == "" && !c.OwedWhole {
		c.Owed, c.OwedWhole = header, header == ""
	}
	return c
}

// SawEverything says the check saw everything since the document's starting
// point, so a still true answer from it may clear the document (point 2 of
// docs/designs/checking-documents-too-large-to-check.md): it owes nothing, it
// was handed the covered files whole, or its change started at that starting
// point or an earlier commit on the target branch. A line written before
// checks recorded where their change started, owing a starting point, is not
// taken as having seen it. Nothing is owed from a check that sent nothing
// made before revised, the document's latest revision, which was written from
// the code. c is a result already Resolved against the document's header.
func (c CheckResult) SawEverything(ctx context.Context, git Git, revised time.Time) (bool, error) {
	if !c.owes() || c.Whole || (!revised.IsZero() && c.OwedAt.Before(revised)) {
		return true, nil
	}
	if c.OwedWhole || c.From == "" {
		return false, nil
	}
	if c.From == c.Owed {
		return true, nil
	}
	return git.OnBranch(ctx, c.From, c.Owed)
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
	// plan is finding for a planned document, in words about the plan.
	plan string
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
			finding: fmt.Sprintf("the review of every design against the code (yoyodyne-ifd.437.84) found it %s; see %s and the group report beside it", verdict, ReviewSummaryPath),
			plan:    fmt.Sprintf("The review of every design found the plan %s; see %s and the group report beside it", verdict, ReviewSummaryPath)}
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
	if found, ok := seeds[seedName(document)]; ok {
		return found, true
	}
	return seed{state: StateNeedsReview,
		finding: "the review of every design against the code (yoyodyne-ifd.437.84) has no findings for it, and no check of it is recorded"}, true
}

// neverChecked says nothing has ever compared the document with the code it
// covers: its header names no check, no recorded check of it sent anything,
// and the review of every design did not read it. It is about whether any
// check was made, not whether the last one still counts, so a document whose
// check was of an older revision, or at a commit not on the target branch, was
// checked. A document that covers no code has nothing to be checked against,
// so it is not one never checked.
func neverChecked(document Document, check CheckResult, seeds map[string]seed) bool {
	if !document.DescribesCode() || document.CheckedAt != "" || check.SentBefore {
		return false
	}
	if check.Answer != "" && !check.SentNothing {
		return false
	}
	_, reviewed := seeds[seedName(document)]
	return !reviewed || document.Kind != kindDesign
}

// seedName is the name the review of every design lists the document under.
func seedName(document Document) string {
	return strings.TrimSuffix(path.Base(document.Path), ".md")
}

// kindDesign is the kind of a design document.
const kindDesign = "design"
