package orchestrator

import (
	"context"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A confirmed design can wait a long time before it lands: held for want of
// access to the companion intent repository, held by the intake hold, waiting
// for another document's landing, or with a run in flight. While it waits, the
// Lead Product Manager may admit a work item that relies on what the landed
// design says and the architect's revision no longer says it, and neither role
// would be told. flagDesignConflicts is the check that tells both. It runs each
// time a confirmed design is offered for publication, before anything else is
// decided about it, and it never stops or changes the publication: any failure
// in it is ignored.
//
// What it finds is deliberately narrow. An item disagrees with the held design
// only when the item names the design (its artifact id as a whole word, or its
// path) and quotes a passage of the landed copy that the held copy does not
// contain. It finds only disagreements an item states by quoting the design, and
// nothing subtler: an item that paraphrases, or that contradicts the design
// without quoting it, is not found.
//
// The copies of documents the harness writes into an item's notes are not the
// item quoting anything (runstate.RulingNoteOpening), so what they quote is
// passed over. They still count as naming the design: an item a design answers
// relies on it.

// unfinishedLister is the part of a work tracker that lists every item not yet
// closed. beads.Client has it; a tracker without it is not checked against.
type unfinishedLister interface {
	ListUnfinished(ctx context.Context) ([]beads.WorkItem, error)
}

// reportLister is the part of a report collector that reads back what it holds.
// runstate.ReportStore has it. Without it the check cannot tell a conflict it
// has already reported from a new one, so it reports nothing rather than
// repeating itself at every message.
type reportLister interface {
	List() ([]report.Report, error)
}

// minQuotedPassage is the fewest characters, after whitespace is collapsed, that
// a quotation must have to count as an item relying on the design's wording. A
// shorter one is a phrase that turns up in any document.
const minQuotedPassage = 20

// maxConflictPassage cuts the passage shown in a report.
const maxConflictPassage = 200

var curlyQuoted = regexp.MustCompile(`“([^”]+)”`)

// quoteCut is where a quotation leaves words out.
var quoteCut = regexp.MustCompile(`\[(?:\.{3}|…)\]|\.{3}|…`)

// roleNoteOpening is the first line of a note a role's conversation writes
// (the chat package's trackerProvenance).
var roleNoteOpening = regexp.MustCompile(`(?m)^.* by the .+ in conversation chat-[0-9A-Za-z]+, after turn [0-9]+\.$`)

// collapseSpace folds every run of whitespace to one space, so a passage wrapped
// differently in the item and the design is still the same passage.
func collapseSpace(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// plainWords is text as a reader of the drawn page has it: without the marks
// for emphasis and code, and with every run of whitespace folded to one space.
// An underscore inside a word is part of a name and is kept.
func plainWords(text string) string {
	inWord := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
	runes := []rune(text)
	var plain strings.Builder
	for i, r := range runes {
		switch {
		case r == '*' || r == '`':
			continue
		case r == '_' && (i == 0 || i == len(runes)-1 || !inWord(runes[i-1]) || !inWord(runes[i+1])):
			continue
		}
		plain.WriteRune(r)
	}
	return collapseSpace(plain.String())
}

// designConflicts returns, for each item that disagrees with the held design,
// the first passage that makes it so. landed is empty for a design that has not
// landed, which no item can disagree with.
func designConflicts(design artifact.Artifact, landed, held string, items []beads.WorkItem) map[string]string {
	conflicts := map[string]string{}
	landed, held = plainWords(landed), plainWords(held)
	if landed == "" {
		return conflicts
	}
	for _, item := range items {
		if !namesDesign(strings.Join([]string{item.Title, item.Description, item.Design, item.AcceptanceCriteria, item.Notes}, "\n"), design) {
			continue
		}
		if passage, dropped := firstDropped(itemOwnTexts(item), landed, held); dropped {
			conflicts[item.ID] = passage
		}
	}
	return conflicts
}

// firstDropped is the first passage the texts quote that landed holds and held
// does not, as a report shows it.
func firstDropped(texts []string, landed, held string) (string, bool) {
	for _, text := range texts {
		for _, passage := range quotedIn(text) {
			for _, part := range quotedParts(passage, landed) {
				if !strings.Contains(held, part) {
					return shownPassage(part, held), true
				}
			}
		}
	}
	return "", false
}

// quotedParts is what a passage quotes from landed, or nothing where it is not
// a quotation of it: the whole passage, or, where the passage leaves words out
// with an ellipsis, each stretch between the cuts that is long enough to count.
func quotedParts(passage, landed string) []string {
	if strings.Contains(landed, passage) {
		return []string{passage}
	}
	var parts []string
	for _, part := range quoteCut.Split(passage, -1) {
		part = strings.TrimSpace(part)
		if utf8.RuneCountInString(part) < minQuotedPassage {
			continue
		}
		if !strings.Contains(landed, part) {
			return nil
		}
		parts = append(parts, part)
	}
	return parts
}

// shownPassage cuts a dropped passage for a report. A long one whose opening
// the held copy still has is shown from shortly before the first words that
// copy lacks, because a report showing only the opening names words that are
// still there.
func shownPassage(passage, held string) string {
	runes := []rune(passage)
	if len(runes) <= maxConflictPassage {
		return passage
	}
	kept := sort.Search(len(runes), func(n int) bool { return !strings.Contains(held, string(runes[:n+1])) })
	start := 0
	if kept >= maxConflictPassage/2 {
		start = kept - maxConflictPassage/2
	}
	shown := string(runes[start:min(start+maxConflictPassage, len(runes))])
	if start > 0 {
		shown = "..." + shown
	}
	if start+maxConflictPassage < len(runes) {
		shown += "..."
	}
	return shown
}

// itemOwnTexts is what the item itself says: its fields, and each of its notes
// but the copies of documents the harness wrote there. They are kept apart, so
// a quotation mark left open in one never pairs with a mark in the next.
func itemOwnTexts(item beads.WorkItem) []string {
	texts := []string{item.Title, item.Description, item.Design, item.AcceptanceCriteria}
	for _, note := range beads.NoteRecords(item.RecordedNotes()) {
		if !note.Framed {
			texts = append(texts, withoutCopies(note.Text)...)
		} else if !strings.HasPrefix(strings.TrimSpace(note.Text), runstate.RulingNoteOpening) {
			texts = append(texts, note.Text)
		}
	}
	return texts
}

// withoutCopies is a stretch of notes whose boundaries were not recorded, less
// the copies of documents in it. Such a copy says nowhere where it ends, so it
// is taken to run to the next note a role's conversation opened, or to the end
// of the stretch.
func withoutCopies(notes string) []string {
	var texts []string
	for {
		at := 0
		if !strings.HasPrefix(notes, runstate.RulingNoteOpening) {
			if at = strings.Index(notes, "\n"+runstate.RulingNoteOpening); at < 0 {
				return append(texts, notes)
			}
			at++
		}
		texts = append(texts, notes[:at])
		_, after, more := strings.Cut(notes[at:], "\n")
		if !more {
			return texts
		}
		next := roleNoteOpening.FindStringIndex(after)
		if next == nil {
			return texts
		}
		notes = after[next[0]:]
	}
}

// namesDesign reports whether text names the design: its artifact id as a whole
// word, or its path.
func namesDesign(text string, design artifact.Artifact) bool {
	if design.Path != "" && strings.Contains(text, design.Path) {
		return true
	}
	if design.ID == "" {
		return false
	}
	return regexp.MustCompile(`(^|[^A-Za-z0-9_-])` + regexp.QuoteMeta(design.ID) + `($|[^A-Za-z0-9_-])`).MatchString(text)
}

// quotedIn lists the passages in text between straight double quotes, curly
// quotes or backticks that are long enough to count, in plain words.
func quotedIn(text string) []string {
	quoted := betweenMarks(text, '"')
	for _, match := range curlyQuoted.FindAllStringSubmatch(text, -1) {
		quoted = append(quoted, match[1])
	}
	var passages []string
	for _, passage := range append(quoted, betweenMarks(text, '`')...) {
		if passage = plainWords(passage); utf8.RuneCountInString(passage) >= minQuotedPassage {
			passages = append(passages, passage)
		}
	}
	return passages
}

// betweenMarks lists what stands between a pair of the mark, which is the same
// character at both ends. A mark opens a quotation only where no letter or digit
// stands before it and no space after it, and closes one only where no space
// stands before it. Without that, one unpaired mark, or the three that open a
// code block, would turn every later pair inside out, and the text between two
// quotations would be read as quoted.
func betweenMarks(text string, mark byte) []string {
	var found []string
	for open := strings.IndexByte(text, mark); open >= 0; {
		length := strings.IndexByte(text[open+1:], mark)
		if length < 0 {
			break
		}
		end := open + 1 + length
		before, _ := utf8.DecodeLastRuneInString(text[:open])
		inside := text[open+1 : end]
		if inside == "" || unicode.IsLetter(before) || unicode.IsDigit(before) || strings.TrimSpace(inside) != inside {
			open = end
			continue
		}
		found = append(found, inside)
		next := strings.IndexByte(text[end+1:], mark)
		if next < 0 {
			break
		}
		open = end + 1 + next
	}
	return found
}

// flagDesignConflicts files the two reports for each admitted item that
// disagrees with a held design, once for each handoff and item.
func (p Pipeline) flagDesignConflicts(ctx context.Context, document runstate.DocumentPublication) {
	design := document.Candidate.Artifact
	if design.Kind != artifact.KindDesign || p.Reports == nil {
		return
	}
	lister, ok := p.Tracker.(unfinishedLister)
	if !ok {
		return
	}
	filed, ok := p.Reports.(reportLister)
	if !ok {
		return
	}
	ctx, stop := trackerCallContext(ctx)
	defer stop()
	landed := p.landedDocumentCopy(ctx, design.Path)
	if collapseSpace(landed) == "" {
		return
	}
	items, err := lister.ListUnfinished(ctx)
	if err != nil {
		return
	}
	conflicts := designConflicts(design, landed, document.Candidate.Content, items)
	if len(conflicts) == 0 {
		return
	}
	existing, err := filed.List()
	if err != nil {
		return
	}
	for _, item := range items {
		passage, conflicting := conflicts[item.ID]
		if !conflicting {
			continue
		}
		message := designConflictMessage(document, item, passage)
		for _, addressee := range []domain.AgentRole{document.Owner, domain.RoleProductManager} {
			if alreadyReported(existing, item.ID, addressee, document.WriteID) {
				continue
			}
			id, err := report.NewID()
			if err != nil {
				return
			}
			filing := report.Report{
				SchemaVersion: report.SchemaVersion, ID: id, Role: report.HarnessReporter,
				RunID: document.RunID(), WorkItemID: item.ID, Build: p.Build,
				ProductID: p.Config.Product.ID, RepositoryID: string(p.Config.Product.RepositoryID),
				Severity: report.SeverityWarning, Message: message, For: addressee,
				RecordedAt: p.clock().Now(),
			}
			if filing.Validate() != nil || p.Reports.Append(filing) != nil {
				continue
			}
			existing = append(existing, filing)
		}
	}
}

func designConflictMessage(document runstate.DocumentPublication, item beads.WorkItem, passage string) string {
	design := document.Candidate.Artifact
	return fmt.Sprintf("Design %s (%s), confirmed in conversation %s (document %s) and not yet landed, no longer says %q, which admitted work item %s (%s) quotes. One of them has to change: the %s revises the design, or the %s revises or withdraws the item.",
		design.ID, oneline.Fold(design.Title, 120), document.ConversationID, document.WriteID, passage,
		item.ID, oneline.Fold(item.Title, 120), document.Owner.Title(), domain.RoleProductManager.Title())
}

// alreadyReported reports whether a report for this item, addressed to this
// role, already names this handoff.
func alreadyReported(existing []report.Report, itemID string, addressee domain.AgentRole, writeID string) bool {
	for _, r := range existing {
		if r.WorkItemID == itemID && r.For == addressee && strings.Contains(r.Message, "(document "+writeID+")") {
			return true
		}
	}
	return false
}

// landedDocumentCopy is the document's file as the target branch of the
// repository its home is in holds it, or empty where it holds none or cannot be
// read. That repository is the companion intent repository where the project has
// one, and the project's own otherwise. A companion project whose pipeline has no
// manager for its repository is not checked: in production that happens only when
// the repository's folder is missing (buildIntentWorktrees in internal/cli), so
// there would be nothing to read. Only the branch's committed file is read, never
// a working tree.
func (p Pipeline) landedDocumentCopy(ctx context.Context, path string) string {
	tree := p.Worktrees
	if p.Config.Product.HasIntentRepository() {
		if p.IntentWorktrees == nil {
			return ""
		}
		tree = p.IntentWorktrees
	}
	if tree == nil {
		return ""
	}
	branch, err := tree.CurrentBranch(ctx)
	if err != nil {
		return ""
	}
	commit := branch
	if commits, ok := tree.(targetCommits); ok {
		if commit, err = commits.TargetCommit(ctx, branch); err != nil {
			return ""
		}
	}
	file, err := tree.FileAtCommit(ctx, commit, path, maxDocumentHistoryBytes)
	if err != nil {
		return ""
	}
	return string(file.Content)
}
