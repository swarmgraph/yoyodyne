package doccheck

// A change to a document's covered code larger than one call is sent is
// checked in parts (docs/designs/document-checks-that-keep-up.md, point 4). The
// patch is cut at file boundaries into parts of at most MaxChangeBytes, at most
// MaxChangeParts, and each part is one call, handed with the document (or each
// of the document's parts, where the document is checked section by section)
// and told which part of the change it holds. The answers combine as a large
// document's parts do: one untrue makes the document untrue and the later calls
// are not made; any cannot tell makes it cannot tell; only every call found
// still true makes it still true. No document makes more than
// MaxCallsPerDocument calls, counting document parts times change parts.
//
// One file whose own change is over MaxChangeBytes is shown whole as it stands
// at the round's commit, where that fits; otherwise it is named as changed but
// too large to show, and the call holding it can answer at most cannot tell.
//
// Only the round's check against the code (doccheck.go) asks this way. A
// person's check (one.go) and the scheduled pass (upkeep.go) keep their own
// limits on what they are handed.

import (
	"context"
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/budget"
	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

const (
	// MaxChangeParts bounds how many parts one change is cut into.
	MaxChangeParts = 4
	// MaxCallsPerDocument bounds the calls one document's check may make,
	// counting its own parts times the change's parts. A document needing more
	// is recorded as cannot tell and nothing is spent on it.
	MaxCallsPerDocument = 8
)

// changePart is one part of a change as it is sent.
type changePart struct {
	// Index counts from one, of Count parts.
	Index, Count int
	Text         string
	// Unshown names the files in the part that were too large to show, so the
	// call holding it can answer at most cannot tell.
	Unshown []string
	// Files says the part holds covered files whole as the round's commit
	// holds them, rather than a change (latercheck.go).
	Files bool
}

// whole says the part is the whole change.
func (p changePart) whole() bool { return p.Count <= 1 }

// note is the line a part's message carries saying which part of the change
// it holds, empty for a change sent whole.
func (p changePart) note() string {
	if p.whole() {
		return ""
	}
	if p.Files {
		return fmt.Sprintf("This message holds part %d of %d of the code the document covers, cut at file boundaries. The other parts of that code are checked on their own, so judge only what the code in this part shows.\n\n", p.Index, p.Count)
	}
	return fmt.Sprintf("This message holds part %d of %d of the change, cut at file boundaries. The other parts of the change are checked on their own, so judge only what this part changes.\n\n", p.Index, p.Count)
}

// fileChange is the patch for one file, with the path it names.
type fileChange struct {
	path string
	text string
}

// filesOf cuts a patch at each "diff --git " line, keeping every byte, so the
// pieces joined are the patch. Text above the first such line, which Git does
// not write, is a piece of its own with no path.
func filesOf(patch string) []fileChange {
	var files []fileChange
	current := fileChange{}
	for _, line := range strings.SplitAfter(patch, "\n") {
		if strings.HasPrefix(line, "diff --git ") {
			if current.text != "" {
				files = append(files, current)
			}
			current = fileChange{path: patchPath(line)}
		}
		current.text += line
	}
	if current.text != "" {
		files = append(files, current)
	}
	return files
}

// patchPath is the path a "diff --git a/<old> b/<new>" line names after the
// change. Git writes the two paths the same where the file was not renamed, so
// the line is split in the middle where it can be; otherwise at the last " b/".
func patchPath(line string) string {
	rest := strings.TrimPrefix(strings.TrimRight(line, "\r\n"), "diff --git ")
	if half := (len(rest) - 1) / 2; len(rest)%2 == 1 && rest[half] == ' ' && strings.HasPrefix(rest, "a/") && rest[half+1:half+3] == "b/" && rest[2:half] == rest[half+3:] {
		return rest[half+3:]
	}
	if cut := strings.LastIndex(rest, " b/"); cut >= 0 {
		return rest[cut+3:]
	}
	return rest
}

// shower reads one file as a commit holds it.
type shower interface {
	Show(ctx context.Context, commit, path string) ([]byte, error)
}

// splitChange cuts change into parts of at most limit bytes, each made of
// whole files' patches, joined in order into as few parts as fit. A change
// that fits whole is one part. A file whose own patch is over limit is shown
// whole as head holds it where that fits, and otherwise named as too large to
// show. The reason is set, and no parts returned, where the change needs more
// than MaxChangeParts.
func splitChange(ctx context.Context, git shower, head, change string, limit int) ([]changePart, string) {
	parts := cutChange(ctx, git, head, change, limit)
	if len(parts) > MaxChangeParts {
		return nil, fmt.Sprintf("the change to the code it covers since its last check is %d KiB, which cut at file boundaries is %d parts of at most %d KiB, more than the %d one check may take, so nothing was sent",
			len(change)>>10, len(parts), limit>>10, MaxChangeParts)
	}
	return parts, ""
}

// cutChange cuts change as splitChange does, into however many parts it
// takes, numbered.
func cutChange(ctx context.Context, git shower, head, change string, limit int) []changePart {
	if len(change) <= limit {
		return []changePart{{Index: 1, Count: 1, Text: change}}
	}
	return pack(filesOf(change), limit, func(file fileChange) (string, string) { return oversizedFile(ctx, git, head, file, limit) })
}

// pack joins pieces, in order, into as few numbered parts of at most limit
// bytes as fit, never cutting one. A piece over limit is replaced by what
// oversize says stands for it, and the path oversize returns, where it
// returns one, is named in its part as too large to show.
func pack(pieces []fileChange, limit int, oversize func(fileChange) (string, string)) []changePart {
	var parts []changePart
	for _, piece := range pieces {
		text, unshown := piece.text, ""
		if len(text) > limit {
			text, unshown = oversize(piece)
		}
		if n := len(parts); n > 0 && len(parts[n-1].Text)+len(text) <= limit {
			parts[n-1].Text += text
			if unshown != "" {
				parts[n-1].Unshown = append(parts[n-1].Unshown, unshown)
			}
			continue
		}
		part := changePart{Text: text}
		if unshown != "" {
			part.Unshown = []string{unshown}
		}
		parts = append(parts, part)
	}
	for index := range parts {
		parts[index].Index, parts[index].Count = index+1, len(parts)
	}
	return parts
}

// oversizedFile is what stands in a part for one file whose own patch is over
// limit: the file whole as head holds it, where that fits in limit, or a line
// naming it as too large to show, with its path returned as unshown.
func oversizedFile(ctx context.Context, git shower, head string, file fileChange, limit int) (string, string) {
	name := file.path
	if name == "" {
		name = "a file"
	}
	if file.path != "" {
		if content, err := git.Show(ctx, head, file.path); err == nil {
			whole := fmt.Sprintf("--- %s changed by more than %d KiB, so instead of its patch it is shown whole as it stands at commit %s:\n%s\n--- end of %s\n",
				file.path, limit>>10, short(head), content, file.path)
			if len(whole) <= limit {
				return whole, ""
			}
		}
	}
	return fmt.Sprintf("--- %s changed by %d KiB, and is too large to show either as its patch or whole, so what it changed is not in this message.\n", name, len(file.text)>>10), name
}

// askChange puts every pair of a document part and a change part to the
// model, the change's parts in order and the document's parts within each, and
// joins the answers. A change in one part with nothing left unshown is asked
// exactly as askDocument asks it. permit is asked for the first call and the
// last before any is made, so a document is never begun that its calls cannot
// finish.
func askChange(ctx context.Context, asker Asker, id, system string, parts []documentPart, changes []changePart, message func(documentPart, changePart) string,
	permit func(calls int) (budget.Permission, bool), failed string) asked {
	if len(changes) == 1 && len(changes[0].Unshown) == 0 {
		return askDocument(ctx, asker, id, system, parts, func(part documentPart) string { return message(part, changes[0]) }, permit, failed)
	}
	var result asked
	total := len(parts) * len(changes)
	if _, ok := permit(0); !ok {
		result.NoRoom = true
		return result
	}
	if _, ok := permit(total - 1); !ok {
		result.NoRoom = true
		return result
	}
	result.CostKnown = true
	var cannotTell []string
	for _, change := range changes {
		offset := result.Calls
		got := askDocument(ctx, numberedAsker{Asker: asker, offset: offset, perPart: len(parts) > 1},
			id, system, parts, func(part documentPart) string { return message(part, change) },
			func(calls int) (budget.Permission, bool) { return permit(offset + calls) }, failed)
		label := fmt.Sprintf("change part %d of %d", change.Index, change.Count)
		switch {
		case change.Files && change.whole():
			label = "the covered code"
		case change.Files:
			label = fmt.Sprintf("covered code part %d of %d", change.Index, change.Count)
		case change.whole():
			label = "the change"
		}
		if got.NoRoom {
			cannotTell = append(cannotTell, label+" was not asked, because nothing more was permitted")
			break
		}
		result.Calls += got.Calls
		result.Model = got.Model
		result.CostUSD += got.CostUSD
		result.CostKnown = result.CostKnown && got.CostKnown
		if result.Paused = got.Paused; result.Paused != nil {
			return result
		}
		switch {
		case got.Answer == doccoverage.AnswerUntrue:
			// One untrue call settles the document; the rest is not paid for.
			result.Answer, result.Part = doccoverage.AnswerUntrue, got.Part
			result.Reason = bound(fmt.Sprintf("%s, and with %s the document is untrue: %s", changeIntro(changes), label, got.Reason), maxReasonBytes)
			return result
		case got.Answer == doccoverage.AnswerCannotTell:
			cannotTell = append(cannotTell, label+": "+got.Reason)
		case len(change.Unshown) > 0:
			cannotTell = append(cannotTell, fmt.Sprintf("%s was found still true, but %s changed too much to be shown, so it can answer at most cannot tell", label, strings.Join(change.Unshown, ", ")))
		}
	}
	if len(cannotTell) > 0 {
		result.Answer = doccoverage.AnswerCannotTell
		result.Reason = bound(changeIntro(changes)+", and not every call found the document still true; "+strings.Join(cannotTell, "; "), maxReasonBytes)
		return result
	}
	result.Answer = doccoverage.AnswerStillTrue
	if changes[0].Files {
		result.Reason = fmt.Sprintf("it was checked against the code it covers whole, in %d parts cut at file boundaries, in %d calls, and every call found the document still true", len(changes), result.Calls)
		return result
	}
	result.Reason = fmt.Sprintf("the change is larger than one call is sent, so it was checked in %d parts cut at file boundaries, in %d calls, and every call found the document still true", len(changes), result.Calls)
	return result
}

// changeIntro opens the reason a check of a change, or of the covered files
// whole, in parts records.
func changeIntro(changes []changePart) string {
	count := len(changes)
	if count > 0 && changes[0].Files {
		if count == 1 {
			return "the code it covers was sent whole in one part with a file in it too large to show"
		}
		return fmt.Sprintf("the code it covers was checked whole in %d parts cut at file boundaries", count)
	}
	if count == 1 {
		return "the change was sent in one part with a file in it too large to show"
	}
	return fmt.Sprintf("the change was checked in %d parts cut at file boundaries", count)
}

// numberedAsker numbers each call of a check made in several calls across the
// whole check, counting from one, so no two calls of the check carry the same
// part number. perPart says the document itself is in parts, whose own number
// askDocument already gives.
type numberedAsker struct {
	Asker
	offset  int
	perPart bool
}

func (a numberedAsker) Ask(ctx context.Context, permit budget.Permission, request Request) (Reply, error) {
	if a.perPart {
		request.Part += a.offset
	} else {
		request.Part = a.offset + 1
	}
	return a.Asker.Ask(ctx, permit, request)
}
