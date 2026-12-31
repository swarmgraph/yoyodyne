package doccheck

// A document larger than one check is sent is checked section by section: it
// is cut at its Markdown headings into parts of at most MaxDocumentBytes, each
// part is put to the model on its own with the same change to the code, and
// the answers are joined into one check of the whole document. Untrue in any
// part makes the document untrue; otherwise cannot tell in any part, or a part
// that could not be asked, makes it cannot tell; only every part still true
// makes it still true. So a large document found true leaves the list of
// documents due as a small one does, and one not checked whole stays listed.
//
// The quick check after a landing (doccheck.go), a person's check (one.go) and
// the scheduled pass (upkeep.go) all ask through askDocument, and each part is
// one provider call with its own permission from internal/budget.

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// MaxDocumentParts bounds how many parts, and so how many provider calls, one
// document's check may take. A document needing more is recorded as cannot
// tell and nothing is sent.
const MaxDocumentParts = 4

// documentPart is one part of a document as it is sent.
type documentPart struct {
	// Index counts from one, of Count parts.
	Index, Count int
	// First and Last are the headings the part begins and ends with, empty for
	// text above the first heading.
	First, Last string
	Text        string
	// from and to are the sections the part holds, as sectionsOf counts them
	// across the whole document, to not included; both zero for a document
	// sent whole.
	from, to int
}

// whole says the part is the whole document.
func (p documentPart) whole() bool { return p.Count <= 1 }

// note is the line a part's message carries saying which part it is, empty
// for a document sent whole.
func (p documentPart) note() string {
	if p.whole() {
		return ""
	}
	from, to := quoted(p.First), quoted(p.Last)
	span := "from " + from + " to " + to
	if from == to {
		span = "the section " + from
	}
	return fmt.Sprintf("This message holds part %d of %d of the document, %s. The other parts are checked on their own, so judge only what this part states.\n\n", p.Index, p.Count, span)
}

func quoted(heading string) string {
	if heading == "" {
		return "the text above its first heading"
	}
	return `"` + heading + `"`
}

// splitDocument cuts text into parts of at most limit bytes, each made of
// whole sections: a section begins at a Markdown heading outside a code fence
// and the frontmatter, and text above the first heading is a section of its
// own. Sections are joined in order into as few parts as fit. A document that
// fits whole is one part. The reason is set, and no parts returned, where one
// section alone is over limit or the document needs more than MaxDocumentParts.
func splitDocument(text string, limit int) ([]documentPart, string) {
	parts, oversized := cutDocument(text, limit)
	if oversized != nil {
		return nil, fmt.Sprintf("the document is %d KiB, more than the %d KiB one check is sent, and its section %s alone is %d KiB, so it cannot be checked section by section and nothing was sent",
			len(text)>>10, limit>>10, quoted(oversized.heading), len(oversized.text)>>10)
	}
	if len(parts) > MaxDocumentParts {
		return nil, fmt.Sprintf("the document is %d KiB, which section by section is %d parts of at most %d KiB, more than the %d one check may take, so nothing was sent",
			len(text)>>10, len(parts), limit>>10, MaxDocumentParts)
	}
	return parts, ""
}

// cutDocument is splitDocument with no bound on how many parts: the parts, or
// the first section alone over limit, which leaves no parts. Each part keeps
// the range of sections it holds, as sectionsOf(text) counts them.
func cutDocument(text string, limit int) ([]documentPart, *section) {
	if len(text) <= limit {
		return []documentPart{{Index: 1, Count: 1, Text: text}}, nil
	}
	var parts []documentPart
	for index, section := range sectionsOf(text) {
		if len(section.text) > limit {
			return nil, &section
		}
		if n := len(parts); n > 0 && len(parts[n-1].Text)+len(section.text) <= limit {
			parts[n-1].Text += section.text
			parts[n-1].Last = section.heading
			parts[n-1].to = index + 1
			continue
		}
		parts = append(parts, documentPart{First: section.heading, Last: section.heading, Text: section.text, from: index, to: index + 1})
	}
	for index := range parts {
		parts[index].Index, parts[index].Count = index+1, len(parts)
	}
	return parts, nil
}

type section struct {
	heading string
	text    string
	// level is the heading's number of '#' marks, zero for text above the
	// first heading.
	level int
}

// sectionsOf cuts text at every heading line outside the frontmatter and code
// fences, keeping every byte, so the sections joined are the text.
func sectionsOf(text string) []section {
	lines := strings.SplitAfter(text, "\n")
	var sections []section
	current := section{}
	fence := ""
	inFrontmatter := len(lines) > 0 && strings.TrimRight(lines[0], "\r\n") == "---"
	for index, line := range lines {
		bare := strings.TrimRight(line, "\r\n")
		trimmed := strings.TrimSpace(bare)
		switch {
		case inFrontmatter:
			if index > 0 && bare == "---" {
				inFrontmatter = false
			}
		case fence != "":
			if strings.HasPrefix(trimmed, fence) {
				fence = ""
			}
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			fence = trimmed[:3]
		case isHeading(bare):
			if current.text != "" {
				sections = append(sections, current)
			}
			current = section{heading: strings.TrimSpace(strings.TrimLeft(bare, "#")), level: len(bare) - len(strings.TrimLeft(bare, "#"))}
		}
		current.text += line
	}
	if current.text != "" {
		sections = append(sections, current)
	}
	return sections
}

// isHeading reports an ATX heading: one to six hashes at the start of the
// line, then a space.
func isHeading(line string) bool {
	hashes := 0
	for hashes < len(line) && line[hashes] == '#' {
		hashes++
	}
	return hashes >= 1 && hashes <= 6 && len(line) > hashes && line[hashes] == ' '
}

// asked is what putting one document to the model came to.
type asked struct {
	Answer doccoverage.Answer
	Reason string
	// Calls is how many provider calls were made; zero means nothing was sent.
	Calls     int
	Model     string
	CostUSD   float64
	CostKnown bool
	// NoRoom says permit had no room for every part, so nothing was sent.
	NoRoom bool
	// Built is the built value the reply gave, joined across parts
	// (joinBuilt), empty where it gave none.
	Built string
	// Part is the part found untrue, for a document asked section by section.
	Part *CheckedPart
	// Failed says a call failed rather than answered, which the answer of
	// cannot tell then records; Limit says it was refused because a usage
	// limit is closed, and no further part was asked.
	Failed bool
	Limit  *UsageLimitClosed
	// Paused is the operator's pause refusing a call as it was about to start:
	// nothing is answered, and Calls, Model and the cost are those of the parts
	// already asked.
	Paused *budget.PausedError
}

// askDocument puts the document's parts to the model one at a time, with the
// same instructions, and joins the answers. permit decides the next call given
// how many this document has already made; before any call it is asked for the
// first part and the last, so a document is never begun that its calls cannot
// finish.
// failed is how a call that could not be made, or whose answer could not be
// read, is worded.
func askDocument(ctx context.Context, asker Asker, id, system string, parts []documentPart, message func(documentPart) string,
	permit func(calls int) (budget.Permission, bool), failed string) asked {
	var result asked
	if _, ok := permit(0); !ok {
		result.NoRoom = true
		return result
	}
	if _, ok := permit(len(parts) - 1); !ok {
		result.NoRoom = true
		return result
	}
	result.CostKnown = true
	var cannotTell, built []string
	for _, part := range parts {
		allowed, ok := permit(result.Calls)
		if !ok {
			cannotTell = append(cannotTell, fmt.Sprintf("part %d of %d was not asked, because nothing more was permitted", part.Index, part.Count))
			break
		}
		reply, err := asker.Ask(ctx, allowed, Request{ID: id, Part: partNumber(part), System: system, Prompt: message(part)})
		if result.Paused = budget.PausedBy(err); result.Paused != nil {
			return result
		}
		result.Calls++
		result.Model = reply.Model
		result.CostUSD += reply.CostUSD
		result.CostKnown = result.CostKnown && reply.CostKnown
		var answer doccoverage.Answer
		var reason string
		if err != nil {
			result.Failed = true
			if result.Limit = closedLimit(err); result.Limit != nil {
				result.Answer, result.Reason = doccoverage.AnswerCannotTell, failed+oneLine(err.Error())
				return result
			}
			answer, reason = doccoverage.AnswerCannotTell, failed+oneLine(err.Error())
		} else if answer, reason, err = readReply(reply.Text); err != nil {
			answer, reason = doccoverage.AnswerCannotTell, err.Error()
		}
		if err == nil {
			built = append(built, readBuilt(reply.Text))
		}
		if part.whole() {
			result.Answer, result.Reason, result.Built = answer, reason, joinBuilt(built)
			return result
		}
		switch answer {
		case doccoverage.AnswerUntrue:
			// One untrue part settles the document; the rest is not paid for.
			result.Answer = doccoverage.AnswerUntrue
			result.Part = &CheckedPart{Index: part.Index, Count: part.Count, First: part.First, Last: part.Last}
			result.Reason = bound(fmt.Sprintf("checked section by section, part %d of %d (%s) is untrue: %s", part.Index, part.Count, partSpan(part), reason), maxReasonBytes)
			return result
		case doccoverage.AnswerCannotTell:
			cannotTell = append(cannotTell, fmt.Sprintf("part %d of %d (%s): %s", part.Index, part.Count, partSpan(part), reason))
		}
	}
	if len(cannotTell) > 0 {
		result.Answer = doccoverage.AnswerCannotTell
		result.Reason = bound("checked section by section, and not every part was found still true; "+strings.Join(cannotTell, "; "), maxReasonBytes)
		return result
	}
	result.Answer, result.Built = doccoverage.AnswerStillTrue, joinBuilt(built)
	result.Reason = fmt.Sprintf("checked section by section in %d parts, because it is larger than one check is sent, and every part was found still true", len(parts))
	return result
}

// partNumber is the part a request carries: zero for a document sent whole.
func partNumber(part documentPart) int {
	if part.whole() {
		return 0
	}
	return part.Index
}

func partSpan(part documentPart) string {
	if part.First == part.Last {
		return quoted(part.First)
	}
	return quoted(part.First) + " to " + quoted(part.Last)
}
