package chat

// Documents while epic mode is on (docs/designs/design-document-upkeep.md,
// section 7). A document is inside an open epic when it answers an open epic or
// a member of one, or covers code a member touches; maystart.Scope.Inside is
// that test. Here a conversation applies it in three places:
//
//   - a write that is not inside is refused when the block arrives, before
//     anything is recorded or checked, with the epics and members the role can
//     name, so it writes the document again in the same reply, except the one
//     document a person's own command asked the pass for (ForPersonsCommand),
//     and a revision that only adds links to children an open follow-up of the
//     role's names (addsOnlyChildLinks in childlinks.go);
//   - every turn of a role that writes documents opens with one line naming the
//     open epics, so it does not draft one it cannot land;
//   - a confirmed document kept waiting since before epic mode began, because it
//     named nothing inside, is tied to what it serves with "tie", and then its
//     publishing run starts with the text as it was confirmed.
//
// A write inside only through the code it covers is not made the design or
// ruling of the member that code matched: the member is recorded on the write
// and its handoff as covered (runstate.DocumentPublication.Covering), which the
// start decision counts beside what it answers, and the role is told which.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// EpicDocuments reads the open epics and their open members, for the role
// writing a document: Scope.On is false while epic mode is off. The harness wires
// it from the record of named epics, the tracker and the run records (cli's
// epicDocumentScope).
// Code says whether the code each member touches is wanted: the line that
// opens a turn needs only the epics and how many members each has.
type EpicDocuments interface {
	DocumentScope(ctx context.Context, role domain.AgentRole, code bool) (maystart.Scope, error)
}

// documentCovers is the part of the document store that says what a recorded
// document covers, so a revision that leaves "covers" out is judged by the code
// it keeps covering. It is satisfied by artifact.Store.
type documentCovers interface {
	CoversOf(id string) ([]string, bool)
}

// OutsideEpicsError refuses a block writing a document that is inside no open
// epic. Nothing in the block is recorded.
type OutsideEpicsError struct {
	Documents []string
	Scope     maystart.Scope
	// ChildLinks says, for each document owed links to its children, why the
	// write was not let through as only adding them (addsOnlyChildLinks).
	ChildLinks []string
}

func (e *OutsideEpicsError) Error() string {
	var said strings.Builder
	fmt.Fprintf(&said, "Epic mode is on, and %s %s no open epic or member of one in \"answers\" and %s no code such a member changes in \"covers\". Write it again in this reply naming one of them.\n\n",
		strings.Join(e.Documents, " and "), either(len(e.Documents), "names", "name"), either(len(e.Documents), "lists", "list"))
	for _, why := range e.ChildLinks {
		said.WriteString(why + "\n\n")
	}
	said.WriteString(strings.TrimRight(e.Scope.Members(), "\n"))
	return said.String()
}

func either(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// epicScope reads the scope for this role, and false where there is nothing to
// judge against: no reader is wired, epic mode is off, or the scope could not
// be read. A scope that could not be read refuses nothing here, and the role is
// told so: the start decision still holds a document outside the epics before
// any run of it, so the only loss is that it learns of that later.
func (s *Session) epicScope(ctx context.Context) (maystart.Scope, bool) {
	if s.options.EpicDocuments == nil {
		return maystart.Scope{}, false
	}
	scope, err := s.options.EpicDocuments.DocumentScope(ctx, s.state.Role, true)
	if err != nil {
		s.notice("which epics are open could not be read, so documents written now are not checked against them until their run is about to start: %v", err)
		return maystart.Scope{}, false
	}
	return scope, scope.On
}

// writeCovers is the code a write covers: what it names in "covers", or for a
// revision that leaves it out or a settle, what the document's header already covers.
func (s *Session) writeCovers(write artifact.Write) []string {
	if write.Covers != nil {
		return *write.Covers
	}
	if write.Action != artifact.WriteRevise && write.Action != artifact.WriteSettle {
		return nil
	}
	if store, ok := s.options.Documents.(documentCovers); ok {
		covers, _ := store.CoversOf(write.ID)
		return covers
	}
	return nil
}

// writeAnswers is what a write answers: its "answers", and the item its reason
// names by its first word, which still counts.
func writeAnswers(write artifact.Write) []string {
	answers := trimmedItems(write.Answers)
	if named := runstate.ReasonAnswers(write.Reason); named != "" && !slices.Contains(answers, named) {
		answers = append(answers, named)
	}
	return answers
}

// ForPersonsCommand marks the pass under way as one a person's own command
// asked for, to revise the one document named: `yoyo document update`, run
// through the architect's document upkeep conversation. Epic mode never refuses
// a person's command (docs/designs/design-document-upkeep.md, section 7), so a
// write of that document in this pass is not refused for being outside the open
// epics, and its handoff is marked so its publishing run is not held for them
// either (runstate.DocumentPublication.ForPerson). A write of any other
// document in the same pass is judged as every role's write is. Only trusted
// code calls this; nothing a role writes sets it. ForPass and EndPass clear it.
func (s *Session) ForPersonsCommand(documentID string) {
	s.forPerson = strings.TrimSpace(documentID)
}

// forPersonsCommand says the write is of the document a person's own command
// asked this pass to revise.
func (s *Session) forPersonsCommand(write artifact.Write) bool {
	return s.forPerson != "" && strings.TrimSpace(write.ID) == s.forPerson
}

// refuseOutsideEpics refuses a block writing any document that is inside no open
// epic, and remembers for the rest of the block the members whose code each
// document covers, which recordWrites keeps on the write. The document a
// person's own command asked for is never refused (ForPersonsCommand), and nor is
// a revision that only adds links its owner owes (addsOnlyChildLinks).
func (s *Session) refuseOutsideEpics(ctx context.Context, writes []artifact.Write) error {
	s.epicCovering, s.epicInside, s.epicChildLinks = nil, nil, nil
	scope, on := s.epicScope(ctx)
	if !on {
		return nil
	}
	var outside, childLinks []string
	linked := map[string][]string{}
	covering := map[string][]string{}
	insideEpics := map[string]bool{}
	for _, write := range writes {
		inside, holds := scope.Inside(writeAnswers(write), s.writeCovers(write))
		if !holds {
			if s.forPersonsCommand(write) {
				continue
			}
			children, why := s.addsOnlyChildLinks(ctx, write)
			if len(children) > 0 {
				linked[strings.TrimSpace(write.ID)] = children
				continue
			}
			if why != "" {
				childLinks = append(childLinks, why)
			}
			outside = append(outside, strings.TrimSpace(write.ID))
			continue
		}
		insideEpics[strings.TrimSpace(write.ID)] = true
		if len(inside.Covered) > 0 {
			// Bounded as what a document answers is, which its handoff is held to;
			// one member is enough to place it inside.
			covering[strings.TrimSpace(write.ID)] = inside.Covered[:min(len(inside.Covered), artifact.MaxWriteAnswers)]
		}
	}
	if len(outside) > 0 {
		return &OutsideEpicsError{Documents: outside, Scope: scope, ChildLinks: childLinks}
	}
	s.epicCovering, s.epicInside, s.epicChildLinks = covering, insideEpics, linked
	return nil
}

// answersOpenEpic reads whether a waiting document answers an item of an open
// epic, or covers code one changes, for a document kept until there is room
// that is let in as places free. scope is read once by the caller, only when
// the places are full; nil or off answers false.
func (s *Session) answersOpenEpic(scope *maystart.Scope, record *writeRecord) bool {
	if scope == nil || !scope.On {
		return false
	}
	_, holds := scope.Inside(writeAnswers(record.pending.Write), s.writeCovers(record.pending.Write))
	return holds
}

// coveringNotice tells the role which members a document is inside the epics
// through, where it is inside only through the code it covers.
func coveringNotice(pending PendingWrite) string {
	if len(pending.Covering) == 0 {
		return ""
	}
	return fmt.Sprintf("Document %s is inside the open epics because the code it covers is code %s %s; that is recorded on it, and it is not written into %s notes as %s design or ruling.\n",
		pending.ID, strings.Join(pending.Covering, " and "), either(len(pending.Covering), "changes", "change"),
		either(len(pending.Covering), "that member's", "those members'"), either(len(pending.Covering), "its", "their"))
}

// renderEpicModeLine is the line that opens a turn of a role that writes
// documents while epic mode is on, and nothing otherwise.
func (s *Session) renderEpicModeLine() string {
	if len(artifact.Owned(s.state.Role)) == 0 || s.options.EpicDocuments == nil {
		return ""
	}
	scope, err := s.options.EpicDocuments.DocumentScope(context.Background(), s.state.Role, false)
	if err != nil {
		return "Whether epic mode is on could not be read this turn, so a document you write is checked against the open epics only before its run starts: " + singleLine(err.Error(), maxTrackerFailureBytes) + "\n\n"
	}
	if line := scope.Line(); line != "" {
		return line + "\n"
	}
	return ""
}

// tieWrites carries out a role's ties of its own confirmed documents kept
// waiting for the epics, and says what became of each. It reports whether any
// was tied, so that its publishing run is started in this message.
func (s *Session) tieWrites(ctx context.Context, ties []artifact.Tie) (string, bool, error) {
	if len(ties) == 0 {
		return "", false, nil
	}
	var out strings.Builder
	out.WriteString("# Tied documents\n\n")
	scope, on := s.epicScope(ctx)
	tied := false
	for _, tie := range ties {
		id := strings.TrimSpace(tie.Write)
		said, done, err := s.tieWrite(ctx, scope, on, tie)
		if err != nil {
			return out.String(), tied, err
		}
		tied = tied || done
		fmt.Fprintf(&out, "- %s: %s\n", id, said)
	}
	return out.String() + "\n", tied, s.record()
}

// tieWrite ties one document and says what became of it; only a failure to
// record is returned as an error.
func (s *Session) tieWrite(ctx context.Context, scope maystart.Scope, on bool, tie artifact.Tie) (string, bool, error) {
	id := strings.TrimSpace(tie.Write)
	var record *writeRecord
	for _, candidate := range s.writes {
		if candidate.pending.ID == id && !candidate.decided {
			record = candidate
		}
	}
	if record == nil {
		return "refused. No document of yours with that name is waiting in this conversation; a document another role wrote, or one already settled, is not yours to tie.", false, nil
	}
	if err := record.pending.Write.Authorize(s.state.Role); err != nil {
		return "refused. " + err.Error(), false, nil
	}
	if !on {
		return "refused. Epic mode is off, or which epics are open could not be read, so nothing is kept waiting for the epics and there is nothing to tie it to.", false, nil
	}
	publication := record.pending.Publication
	if publication == nil {
		return "refused. It is not confirmed yet, so it is not kept waiting for the epics; write it again naming what it serves in \"answers\", and the new revision replaces it.", false, nil
	}
	if standing := s.standingOf(record); standing.Started {
		return fmt.Sprintf("refused. Its run %s has started, so it is not kept waiting for the epics.", standing.RunID), false, nil
	}
	if _, inside := scope.Inside(publication.EpicItems(), s.writeCovers(record.pending.Write)); inside {
		return "refused. It is already inside an open epic, so it is not kept waiting for the epics and needs no tie.", false, nil
	}
	var outside []string
	for _, item := range trimmedItems(tie.Answers) {
		if !scope.Holds(item) {
			outside = append(outside, item)
		}
	}
	if len(outside) > 0 {
		return fmt.Sprintf("refused, and nothing in it was carried out. %s %s not an open epic or an open member of one.\n%s", strings.Join(outside, " and "), either(len(outside), "is", "are"), indentLines(scope.Members())), false, nil
	}
	answers := trimmedItems(record.pending.Write.Answers)
	var added []string
	for _, item := range trimmedItems(tie.Answers) {
		if !slices.Contains(answers, item) && !slices.Contains(added, item) {
			added = append(added, item)
		}
	}
	if len(answers)+len(added) > artifact.MaxWriteAnswers {
		return fmt.Sprintf("refused. It already answers %d work items, and with these it would answer %d; at most %d.", len(answers), len(answers)+len(added), artifact.MaxWriteAnswers), false, nil
	}
	record.pending.Write.Answers = append(answers, added...)
	publication.Answers = append(slices.Clone(publication.Answers), added...)
	record.failure = ""
	summary := record.pending.recordedSummary()
	summary["tied_to"] = added
	summary["reason"] = strings.TrimSpace(tie.Reason)
	summary["by"] = string(s.state.Role)
	if err := s.emit(execution.EventDocumentTied, summary); err != nil {
		return "", false, fmt.Errorf("record tied document %s: %w", record.pending.ID, err)
	}
	noted := record.pending
	noted.Write.Answers = added
	noted.Write.Reason = strings.TrimSpace(tie.Reason)
	if err := s.noteAnsweredItems(ctx, []PendingWrite{noted}); err != nil {
		return "", true, err
	}
	return fmt.Sprintf("tied to %s. It is inside the open epics now and lands as it was confirmed: no new revision, no new confirmation and no second check of its words.", strings.Join(added, " and ")), true, nil
}

// indentLines indents every line of a listing under a bullet.
func indentLines(text string) string {
	var out strings.Builder
	for _, line := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		out.WriteString("  " + line + "\n")
	}
	return strings.TrimRight(out.String(), "\n")
}
