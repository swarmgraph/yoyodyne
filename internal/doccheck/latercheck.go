package doccheck

// A round's later check of a document whose last check sent nothing because
// the document, or the change to its code, was too large
// (docs/designs/checking-documents-too-large-to-check.md, point 3). A round
// takes these documents after every ordinary one, with the calls it has left,
// and each may make up to MaxCallsPerLaterCheck calls. The change from the
// document's starting point is tried first, cut into parts as an ordinary
// check cuts it but into as many as the allowance holds; where that needs too
// many calls, the covered files are handed whole as the round's commit holds
// them, cut at file boundaries, and such a check has seen everything. Where
// neither fits, the document is recorded once as too large to check even in
// parts, and a round does not try it again until its covered code or its own
// file changes (behindAt).

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// MaxCallsPerLaterCheck bounds the calls a round's later check of one
// document may make, counting the document's parts times the parts of the
// change or of the covered files. A document needing more describes too much
// code to be checked as one.
const MaxCallsPerLaterCheck = 24

// checkLater makes the later check of one document at head, from where
// document says its change starts, and says, as check does, how many calls it
// made and whether permit had no room for them.
func (c Checker) checkLater(ctx context.Context, permit func(calls int) (budget.Permission, bool), head string, document behindDocument) (Check, int, bool, error) {
	id, err := NewCheckID()
	if err != nil {
		return Check{}, 0, false, err
	}
	doc := document.Document
	check := Check{ID: id, DocumentID: doc.ID, Path: doc.Path, Commit: head, From: document.From, Whole: document.Whole, Later: true}
	tooLarge := func(reason string) (Check, int, bool, error) {
		check.Answer, check.At, check.TooLarge, check.TooLargeEvenInParts = doccoverage.AnswerCannotTell, c.now(), true, true
		check.Reason = bound(reason+"; the document should cover less code or be split", maxReasonBytes)
		return check, 0, false, nil
	}
	text, err := c.Git.Show(ctx, head, doc.Path)
	if err != nil {
		check.Answer, check.At = doccoverage.AnswerCannotTell, c.now()
		check.Reason = fmt.Sprintf("the document could not be read as %s holds it, so nothing was sent: %s", short(head), oneLine(err.Error()))
		return check, 0, false, nil
	}
	parts, reason := splitDocument(string(text), MaxDocumentBytes)
	if reason != "" {
		return tooLarge(fmt.Sprintf("a later check sent nothing either: the document is %d KiB, and %s", len(text)>>10, reason))
	}
	allowed := MaxCallsPerLaterCheck / len(parts)
	changeWords := ""
	if !document.Whole {
		change, err := c.Git.DiffBetween(ctx, document.From, head, doc.Covers)
		if err != nil {
			return Check{}, 0, false, fmt.Errorf("read the change to the code %s covers from %s to %s: %w", doc.ID, short(document.From), short(head), err)
		}
		changes := cutChange(ctx, c.Git, head, change, MaxChangeBytes)
		if len(changes) <= allowed {
			message := func(part documentPart, change changePart) string {
				return prompt(doc, document.From, head, part, change)
			}
			return c.askLater(ctx, check, parts, changes, message, permit)
		}
		changeWords = fmt.Sprintf("the change to the code it covers from its starting point at %s is %d KiB, which with the document in %d parts needs %d calls",
			short(document.From), len(change)>>10, len(parts), len(parts)*len(changes))
	}
	files, size, complete, err := coveredFileParts(ctx, c.Git, head, doc.Covers, MaxChangeBytes, allowed)
	if err != nil {
		return Check{}, 0, false, fmt.Errorf("read the code %s covers as %s holds it: %w", doc.ID, short(head), err)
	}
	if complete && len(files) > 0 && len(files) <= allowed {
		check.From, check.Whole = "", true
		message := func(part documentPart, files changePart) string { return filesPrompt(doc, head, part, files) }
		return c.askLater(ctx, check, parts, files, message, permit)
	}
	filesWords := fmt.Sprintf("the code it covers is %d KiB whole, which with the document in %d parts needs %d calls", size>>10, len(parts), len(parts)*len(files))
	if !complete {
		filesWords = fmt.Sprintf("the code it covers is more than %d KiB whole, which with the document in %d parts needs more than %d calls", size>>10, len(parts), MaxCallsPerLaterCheck)
	}
	if len(files) == 0 {
		filesWords = "it covers no file the commit holds"
	}
	both := filesWords
	if changeWords != "" {
		both = changeWords + ", and " + filesWords
	}
	return tooLarge(fmt.Sprintf("too large to check even in parts, so nothing was sent: %s, more than the %d calls a later check may make", both, MaxCallsPerLaterCheck))
}

// askLater asks every pair of a document part and a part of the change or of
// the covered files, and records the answer on check.
func (c Checker) askLater(ctx context.Context, check Check, parts []documentPart, changes []changePart, message func(documentPart, changePart) string, permit func(int) (budget.Permission, bool)) (Check, int, bool, error) {
	got := askChange(ctx, c.Asker, check.ID, systemPrompt, parts, changes, message, permit, "the check could not be made: ")
	if got.NoRoom {
		return Check{}, 0, true, nil
	}
	if got.Paused != nil {
		return Check{}, got.Calls, false, *got.Paused
	}
	check.Spent, check.Model, check.CostUSD, check.CostKnown = true, got.Model, got.CostUSD, got.CostKnown
	check.At, check.Calls = c.now(), got.Calls
	check.Answer, check.Reason, check.Part = got.Answer, got.Reason, got.Part
	return check, got.Calls, false, nil
}

// coveredFileParts is every file covers holds as head holds it, cut at file
// boundaries into numbered parts of at most limit bytes, with how many bytes
// it read. A file over limit is named as too large to show. It stops reading,
// with complete false, once what it would show is surely past maxParts parts,
// so a document covering a large folder is not read whole only to be refused.
func coveredFileParts(ctx context.Context, git doccoverage.Git, head string, covers []string, limit, maxParts int) ([]changePart, int, bool, error) {
	tracked, err := git.TrackedFiles(ctx, head)
	if err != nil {
		return nil, 0, false, err
	}
	var pieces []fileChange
	size, shown, complete := 0, 0, true
	for _, file := range tracked {
		if !underAny(file, covers) {
			continue
		}
		if shown > (maxParts+1)*limit {
			complete = false
			break
		}
		text, err := git.Show(ctx, head, file)
		if err != nil {
			return nil, 0, false, err
		}
		piece := fileChange{path: file, text: fmt.Sprintf("## %s\n\n%s\n\n", file, text)}
		size += len(text)
		if len(piece.text) <= limit {
			shown += len(piece.text)
		}
		pieces = append(pieces, piece)
	}
	parts := pack(pieces, limit, func(file fileChange) (string, string) {
		return fmt.Sprintf("## %s\n\nThis file is %d KiB, too large to show, so what it holds is not in this message.\n\n", file.path, len(file.text)>>10), file.path
	})
	for index := range parts {
		parts[index].Files = true
	}
	return parts, size, complete, nil
}

// filesPrompt is the document, or one part of it, and the covered files
// whole, or one part of them, as a later check is handed them.
func filesPrompt(document doccoverage.Document, head string, part documentPart, files changePart) string {
	var out strings.Builder
	fmt.Fprintf(&out, "# The document: %s (%s)\n\nIt covers %s.\n\n", document.Path, document.Title, strings.Join(document.Covers, ", "))
	out.WriteString(markNote(document))
	out.WriteString(part.note())
	out.WriteString(part.Text)
	fmt.Fprintf(&out, "\n\n# The code the document covers, whole as commit %s holds it, rather than a change\n\n", head)
	out.WriteString(files.note())
	out.WriteString(files.Text)
	return out.String()
}
