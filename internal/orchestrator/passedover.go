package orchestrator

// What a recurring pass was handed of the work waiting in its role's
// conversation, which of it the pass took, and the note on the item first in
// its order when the pass did not take that one.
//
// A pass is handed that work in backlog order, highest priority first and then
// oldest admitted, so the first item is the one the role was asked to reach
// first. A pass that leaves it and takes something else may be right to, but
// it has to leave a trace: without one, an item can sit first in the order of
// pass after pass and nobody can tell from the item, from the pass records, or
// from `yoyo status` whether the passes ran, failed, or took something else.
//
// # How taking is judged
//
// An item is taken where one of the pass's tracker actions changed it, or where
// its account names it in a finding the role did something about. It is left
// where neither holds, and where the account's "left" entries name it the role's
// reason is kept beside it; failing that, a finding the role marked "left"
// that names the item is its reason. A role that names an item in "left" and
// also acts on it in the tracker took it: the tracker is what happened.
//
// An item the account says it decided, with its assumptions, or put one
// question about is taken, and the record says which of the two
// (repeatleave.go): that is what a pass told it keeps leaving an item is asked
// to do with it, and it stands over a "left" entry for the same item.
//
// An item a document kept held for sending answers was taken too, and is
// recorded as held for sending with that document, because its design or
// ruling is finished and only the sending waits. An item the account lists
// under "held" with no such document was not taken, whatever its findings say:
// a hold delays only the sending, so an item with nothing written for it is not
// ruled and not held, and the reason recorded says so.
//
// # When the note is written
//
// Only on a pass that answered with its account. A pass that delivered nothing,
// took no turn, or failed before giving an account leaves no note on any item:
// there was no passing-over to say, only a pass that did not run or did not
// finish, and its own record says which. The note is appended, never replaces
// what the item's notes already hold, and is written once per reason: a pass
// that leaves the item for the reason the task's last note on it gave writes
// nothing and is counted instead (notePassedOver). That is judged from the pass
// records and, where the tracker can be read, from the item's own last note, so
// passes in between that took the item or put another first do not make the
// same reason worth another note.

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// boundedDelivery is a reading's items held to what the record keeps. The
// listing a turn carries names no more than this, so nothing is cut in
// practice; the bound is here so a longer listing costs its tail rather than
// the pass's report.
func boundedDelivery(items []runstate.DeliveredWork) []runstate.DeliveredWork {
	var kept []runstate.DeliveredWork
	for _, item := range items {
		if strings.TrimSpace(item.ID) == "" {
			continue
		}
		if len(kept) == runstate.MaxSweepDelivered {
			break
		}
		children, more := runstate.BoundedChildren(item.Children())
		kept = append(kept, runstate.DeliveredWork{ID: strings.TrimSpace(item.ID), Priority: max(item.Priority, 0), HeldOutside: boundedLeftReason(item.HeldOutside),
			NamedFirst: boundedLeftReason(item.NamedFirst), Apart: item.Apart, WaitsOnChildren: boundedLeftReason(item.WaitsOnChildren),
			OpenChildren: children, MoreOpenChildren: max(item.MoreOpenChildren, 0) + more})
	}
	return kept
}

// judgeDelivered marks each delivered item taken or left, as the package
// comment says, with the role's reason against an item it left where its
// account gave one.
func judgeDelivered(delivered []runstate.DeliveredWork, actedOn []string, heldForSending map[string]string, account *sweep.Result) []runstate.DeliveredWork {
	if len(delivered) == 0 {
		return nil
	}
	changed := make(map[string]bool, len(actedOn))
	for _, id := range actedOn {
		changed[strings.TrimSpace(id)] = true
	}
	judged := make([]runstate.DeliveredWork, len(delivered))
	for i, item := range delivered {
		item.Taken, item.Reason, item.HeldForSending, item.Settled = false, "", "", ""
		document := strings.TrimSpace(heldForSending[item.ID])
		var settled sweep.Settled
		var answered bool
		if account != nil {
			settled, answered = account.SettledItem(item.ID)
		}
		switch {
		case item.Apart:
			// Listed apart from the work to take, so the pass owed it nothing; it
			// is taken only where the pass acted on it anyway.
			item.Taken = changed[item.ID]
		case answered:
			// A decision or a question is what the pass was told to do with an item
			// it kept leaving, so it is the item taken, and the record says which.
			item.Taken, item.HeldForSending, item.Settled = true, document, runstate.SettledAsked
			if settled.Decided() {
				item.Settled = runstate.SettledDecided
			}
		case changed[item.ID]:
			item.Taken, item.HeldForSending = true, document
		case document != "":
			item.Taken, item.HeldForSending = true, document
		case account == nil:
		case account.HeldItem(item.ID):
			item.Reason = boundedLeftReason("the account lists this item as held for sending, but the conversation keeps no document held for sending that answers it, so its design or ruling is not finished")
		default:
			reason, left := account.LeftReason(item.ID)
			if !left {
				var dealt bool
				dealt, reason = findingsAbout(account.Findings, item.ID)
				item.Taken = dealt
			}
			if !item.Taken {
				item.Reason = boundedLeftReason(reason)
			}
		}
		judged[i] = item
	}
	return judged
}

// findingsAbout reads the findings for one item: whether one the role did
// something about names it, and otherwise what the first one it left says.
func findingsAbout(findings []sweep.Finding, id string) (bool, string) {
	reason := ""
	for _, finding := range findings {
		named := namesItem(finding.Issue, id) || namesItem(finding.Detail, id)
		for _, filed := range finding.Filed {
			named = named || strings.TrimSpace(filed) == id
		}
		if !named {
			continue
		}
		if finding.Disposition != sweep.DispositionLeft {
			return true, ""
		}
		if reason == "" {
			reason = strings.TrimSpace(finding.Issue)
			if detail := strings.TrimSpace(finding.Detail); detail != "" {
				reason += ": " + detail
			}
		}
	}
	return false, reason
}

// namesItem reports whether text names the item by its identifier as a whole
// word, so "yoyodyne-ifd.414.1" is not found inside "yoyodyne-ifd.414.12". A
// full stop after it is the end of a sentence where nothing follows it but a
// space or the end of the text.
func namesItem(text, id string) bool {
	if id == "" {
		return false
	}
	for from := 0; ; {
		at := strings.Index(text[from:], id)
		if at < 0 {
			return false
		}
		start, end := from+at, from+at+len(id)
		before := start == 0 || !identifierByte(text[start-1])
		after := end == len(text) || !identifierByte(text[end]) ||
			(text[end] == '.' && (end+1 == len(text) || !identifierByte(text[end+1])))
		if before && after {
			return true
		}
		from = start + 1
	}
}

func identifierByte(b byte) bool {
	return b == '-' || b == '.' || b == '_' || (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// maxPassedOverReasonBytes is how much of the role's reason the record and the
// note carry. The account bounds a "left" reason well under it; a finding's
// issue and detail together can run longer, and are cut rather than refused.
const maxPassedOverReasonBytes = 1 << 10

func boundedLeftReason(reason string) string {
	reason = strings.Join(strings.Fields(reason), " ")
	if len(reason) <= maxPassedOverReasonBytes {
		return reason
	}
	const marker = " […]"
	cut := maxPassedOverReasonBytes - len(marker)
	for cut > 0 && !utf8.RuneStart(reason[cut]) {
		cut--
	}
	return strings.TrimSpace(reason[:cut]) + marker
}

// notePassedOver writes the note on the item first in the pass's order where
// the pass answered with its account and did not take that item, and returns
// what the pass's record should say where the note could not be written.
//
// earlier is the task's passes before this one. Where the latest of them left
// the same item for the same reason, the note on the item already says what
// this one would, so none is written: the record marks the pass a repeat, and
// every surface that shows the note says how many passes have left the item
// again since and when the latest did (runstate.PassedOverRepeats). A changed
// reason, or a pass reaching a new stage of leaving it in a row
// (leftInARowSays), writes a new note.
func (t Trigger) notePassedOver(ctx context.Context, pass string, role domain.AgentRole, recorded *runstate.Sweep, earlier []runstate.Sweep) string {
	first, handed := recorded.FirstDelivered()
	if !handed || first.Taken || recorded.Turns == 0 || recorded.Result == nil {
		return ""
	}
	// A trigger wired without a tracker still records the item as not taken,
	// which is what the record exists to say; only the note is left unwritten,
	// and the record says so, so no later pass counts itself a repeat of it.
	if t.ItemNotes == nil {
		recorded.Delivered[0].NoteUnwritten = true
		return ""
	}
	if runstate.RepeatsPassedOverNote(earlier, first) {
		recorded.Delivered[0].NoteRepeated = true
		return ""
	}
	write, stopWriting := trackerRecordContext(ctx)
	defer stopWriting()
	// The pass records end a run of leaves at any pass that took the item or put
	// another first, and are kept on one machine; the item's own notes are what a
	// reader sees, so a leave its last note from this task already says is a
	// repeat however the records between read. A read that fails writes the
	// note, as before there was a read.
	if reader, ok := t.ItemNotes.(RecurringItemNotesReader); ok {
		if notes, err := reader.ItemNotes(write, first.ID); err == nil && repeatsLastPassedOverNote(notes, role, recorded.Task, first) {
			recorded.Delivered[0].NoteRepeated = true
			return ""
		}
	}
	if err := t.ItemNotes.AppendNote(write, first.ID, passedOverNote(pass, role, *recorded, first)); err != nil {
		recorded.Delivered[0].NoteUnwritten = true
		return fmt.Sprintf("%s was first in the order this pass was handed and the pass did not take it, and the note saying so could not be written on the item: %v", first.ID, err)
	}
	return ""
}

// passedOverNote is the note the item carries: which pass, when, where the
// item stood in what the pass was handed, and the role's reason or that it
// gave none. It is read by a person opening the item, so it says the pass by
// the name `yoyo sweeps` lists it under and the time in local time with the
// zone named.
func passedOverNote(pass string, role domain.AgentRole, recorded runstate.Sweep, first runstate.DeliveredWork) string {
	reason := first.Reason
	if reason == "" {
		reason = "no reason given"
	}
	handed := recorded.ToTake()
	where := fmt.Sprintf("was first of the %d items it was handed", handed)
	took := "; it took none of the others"
	switch taken := takenCount(recorded.Delivered); {
	case handed == 1:
		where, took = "was the only item it was handed", ""
	case taken > 0:
		took = fmt.Sprintf("; it took %d of the others", taken)
	}
	return fmt.Sprintf(
		"Passed over by the %s's recurring pass %s at %s: this item (P%d) %s from the work waiting in the %s's conversation, and the pass did not take it%s. Reason: %s.%s",
		role.Title(), pass, recorded.StartedAt.Local().Format("15:04 MST on January 2, 2006"),
		first.Priority, where, role.Title(), took, strings.TrimSuffix(reason, "."), leftInARowSays(role, first))
}

// repeatsLastPassedOverNote reports whether the last passed-over note the
// task wrote among the item's notes gives first's reason at first's stage of
// leaving it in a row, so the note this pass would write says nothing new. The
// note's count of items handed and taken, its time and the pass's number are
// not compared: they change on every pass while the reason does not.
func repeatsLastPassedOverNote(notes string, role domain.AgentRole, task string, first runstate.DeliveredWork) bool {
	if strings.TrimSpace(task) == "" {
		return false
	}
	plain := beads.PlainNotes(notes)
	opening := fmt.Sprintf("Passed over by the %s's recurring pass %s#", role.Title(), task)
	at := -1
	for end := len(plain); end > 0; {
		found := strings.LastIndex(plain[:end], opening)
		if found < 0 {
			break
		}
		if found == 0 || plain[found-1] == '\n' {
			at = found
			break
		}
		end = found
	}
	if at < 0 {
		return false
	}
	line, _, _ := strings.Cut(plain[at:], "\n")
	_, said, found := strings.Cut(line, ". Reason: ")
	if !found {
		return false
	}
	reason := first.Reason
	if reason == "" {
		reason = "no reason given"
	}
	stage, same := strings.CutPrefix(strings.TrimSpace(said), strings.TrimSuffix(reason, ".")+".")
	if !same {
		return false
	}
	return passedOverStageSaid(stage) >= 0 && passedOverStageSaid(stage) == passedOverStageSaid(leftInARowSays(role, first))
}

// passedOverStageSaid reads which stage of leaving an item in a row a note's
// closing sentences say (leftInARowSays): 0 where they say nothing, 1 where the
// next pass is told to decide it or ask, 2 where a pass told so left it anyway,
// and -1 where they are none of those, which matches nothing.
func passedOverStageSaid(said string) int {
	said = strings.TrimSpace(said)
	switch {
	case said == "":
		return 0
	case strings.HasPrefix(said, "This is the ") && strings.HasSuffix(said, "so the next pass is told to decide it, writing down its assumptions, or to put one question about it."):
		return 1
	case strings.HasPrefix(said, "This is the ") && strings.HasSuffix(said, "The development manager is told at that role's next pass."):
		return 2
	}
	return -1
}

// leftInARowSays is what the note adds where passes in a row have left the
// item with nothing outside the role holding it (repeatleave.go).
func leftInARowSays(role domain.AgentRole, first runstate.DeliveredWork) string {
	switch {
	case first.LeftInARow > runstate.LeftInARowBeforeSettling:
		return fmt.Sprintf(" This is the %s pass in a row to leave it with nothing outside the %s's role holding it. The pass was told at its start to decide it, writing down its assumptions, or to put one question about it%s, and it did neither. The development manager is told at that role's next pass.",
			ordinal(first.LeftInARow), role.Title(), sentBackSays(first.SentBack))
	case first.LeftInARow == runstate.LeftInARowBeforeSettling:
		return fmt.Sprintf(" This is the %s pass in a row to leave it with nothing outside the %s's role holding it, so the next pass is told to decide it, writing down its assumptions, or to put one question about it.",
			ordinal(first.LeftInARow), role.Title())
	}
	return ""
}

func takenCount(delivered []runstate.DeliveredWork) int {
	taken := 0
	for _, item := range delivered {
		if item.Taken {
			taken++
		}
	}
	return taken
}
