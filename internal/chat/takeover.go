package chat

// What a new conversation takes over from the one it replaces, as the role and
// whoever started it are told, and how its things are kept apart from new ones.
// What is taken over, and how the record keeps it, is internal/runstate/takeover.go.

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// maxTakenOverMessageBytes bounds the messages taken over that one turn is
// given, shared equally between them.
const maxTakenOverMessageBytes = 64 << 10

// maxTookOverTitles and maxTookOverTitleBytes keep the account whoever started
// a conversation is given to two lines: the titles it names of each kind of
// thing, and how much of each. The role is given every title.
const (
	maxTookOverTitles     = 3
	maxTookOverTitleBytes = 80
)

// unusedID is the first identifier of a turn, counting from first, that nothing
// this conversation holds already has: turns count from the start again in a
// new conversation, so what it took over can hold one.
func unusedID(prefix string, turn, first int, held func(id string) bool) string {
	for position := first; ; position++ {
		if id := fmt.Sprintf("%s%d.%d", prefix, turn, position); !held(id) {
			return id
		}
	}
}

func (s *Session) holdsProposal(id string) bool {
	return slices.ContainsFunc(s.proposals, func(r *proposalRecord) bool { return r.pending.ID == id })
}

func (s *Session) holdsConcern(id string) bool {
	return slices.ContainsFunc(s.concerns, func(r *concernRecord) bool { return r.pending.ID == id })
}

func (s *Session) holdsWrite(id string) bool {
	return slices.ContainsFunc(s.writes, func(r *writeRecord) bool { return r.pending.ID == id }) ||
		slices.ContainsFunc(s.state.HandedBack, func(back runstate.HandedBackDocument) bool { return back.ID == id })
}

// takenFrom is the conversation something was taken over from, as the record
// names it: empty for what was written in this one.
func (s *Session) takenFrom(conversationID string) string {
	if conversationID == s.state.ConversationID {
		return ""
	}
	return conversationID
}

// recordedWrite is a write as this conversation's record keeps it, naming the
// conversation it was taken over from where it was.
func (s *Session) recordedWrite(pending PendingWrite) runstate.PendingWrite {
	recorded := pending.recorded()
	recorded.WrittenIn = s.takenFrom(pending.ConversationID)
	return recorded
}

// conversations is this conversation and the ones it took over from, oldest
// first: whose document runs are its documents' own.
func (s *Session) conversations() []string {
	return append(slices.Clone(s.state.Replaced), s.state.ConversationID)
}

// logTakenOver puts a document taken over on this conversation's log as it was
// written, before the log says what became of it, so the log can be read
// without the one it was written in.
func (s *Session) logTakenOver(record *writeRecord) error {
	if s.takenFrom(record.pending.ConversationID) == "" {
		return nil
	}
	return s.emit(execution.EventDocumentDrafted, record.pending)
}

// renderTakeover tells the role, on the first turn of a conversation that
// replaced another, everything it took over, by title.
func (s *Session) renderTakeover() string {
	s.takeoverInPrompt = false
	if !s.state.TakeoverUntold {
		return ""
	}
	s.takeoverInPrompt = true
	var out strings.Builder
	fmt.Fprintf(&out, "# What this conversation took over\n\nThis conversation replaces conversation %s. The discussion there is not carried over. What was not finished there is yours here, and goes on as it stood: nothing below has to be written, proposed or asked again. Each keeps its identifier.\n",
		s.state.Replaced[len(s.state.Replaced)-1])
	section := func(heading string, lines []string) {
		if len(lines) > 0 {
			fmt.Fprintf(&out, "\n%s:\n- %s\n", heading, strings.Join(lines, "\n- "))
		}
	}
	var lines []string
	for _, record := range s.writes {
		if record.decided || s.takenFrom(record.pending.ConversationID) == "" {
			continue
		}
		lines = append(lines, fmt.Sprintf("%s (%s, %s). %s", documentTitle(record.pending.Write.Title, record.pending.Write.ID), strings.TrimSpace(record.pending.Write.ID), record.pending.ID, s.whereItStands(record)))
	}
	section("Documents not landed yet, sent when they would have been sent", lines)
	lines = nil
	for _, back := range s.state.HandedBack {
		if back.WrittenIn != "" {
			lines = append(lines, fmt.Sprintf("%s (%s), handed back%s: %s", back.Artifact, back.ID, handedBackBy(back.RunID), back.Reason))
		}
	}
	section("Documents handed back to you", lines)
	lines = nil
	for _, id := range slices.Sorted(maps.Keys(s.state.DocumentReturns)) {
		line := fmt.Sprintf("%s: %s", id, plural(s.state.DocumentReturns[id], "returned run", "returned runs"))
		for _, run := range s.state.DocumentReturnedRuns[id] {
			line += "\n  - " + strings.TrimSpace(run.Run+": ") + " " + singleLine(run.Findings, maxNoticeBytes)
		}
		lines = append(lines, line)
	}
	section(fmt.Sprintf("Runs that returned a document, which still count toward the %d that stop its publication", runstate.MaxDocumentReturns), lines)
	lines = nil
	for _, pending := range s.Proposals() {
		if s.takenFrom(pending.ConversationID) != "" {
			lines = append(lines, fmt.Sprintf("%s (proposal %s)", strings.TrimSpace(pending.Proposal.Title), pending.ID))
		}
	}
	section("Proposals waiting for a decision", lines)
	lines = nil
	for _, pending := range s.Concerns() {
		if s.takenFrom(pending.ConversationID) != "" {
			lines = append(lines, fmt.Sprintf("%s (question %s): %s", strings.TrimSpace(pending.Concern.Subject), pending.ID, singleLine(pending.Concern.Question, maxNoticeBytes)))
		}
	}
	section("Questions you asked the operator, waiting for an answer", lines)
	lines = nil
	for _, call := range s.state.UnsentBlockCalls {
		lines = append(lines, fmt.Sprintf("%s (%s), shown whole in this turn", call.Block, call.ID))
	}
	section("Blocks sent as tool calls and not settled", lines)
	out.WriteString(s.renderTakenOverMessages())
	if s.state.PendingTrackerResults != "" {
		out.WriteString("\nWhat the harness had not yet told you there is given below, before the message.\n")
	}
	return out.String() + "\n"
}

// renderTakenOverMessages gives the role each message a person sent and got no
// finished answer to, in full where it fits, read from the log it is on.
func (s *Session) renderTakenOverMessages() string {
	var taken []runstate.UnansweredMessage
	for _, message := range s.state.UnansweredMessages {
		if message.WrittenIn != "" {
			taken = append(taken, message)
		}
	}
	if len(taken) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("\nMessages a person sent that were never answered. Answer each in this reply; they are not put to you again:\n")
	logs := map[string]map[uint64]string{}
	for _, message := range taken {
		if logs[message.WrittenIn] == nil {
			logs[message.WrittenIn] = s.messagesOnLog(message.WrittenIn)
		}
		sent := message.RecordedAt.Local().Format("Jan 2 15:04 MST")
		text := logs[message.WrittenIn][message.Sequence]
		if text == "" {
			fmt.Fprintf(&out, "- sent %s: its text could not be read from the log of conversation %s; say so, and ask for it again.\n", sent, message.WrittenIn)
			continue
		}
		fmt.Fprintf(&out, "- sent %s:\n%s", sent, verbatim(boundText(text, maxTakenOverMessageBytes/len(taken))))
	}
	return out.String()
}

// messagesOnLog is the text of every message on one conversation's log, by its
// line's number, and none where the log cannot be read.
func (s *Session) messagesOnLog(conversationID string) map[uint64]string {
	texts := map[uint64]string{}
	events, err := s.options.Store.LoadEvents(conversationID)
	if err != nil {
		return texts
	}
	for _, event := range events {
		var payload struct {
			Text string `json:"text"`
		}
		if event.Type == execution.EventOperatorMessage && json.Unmarshal(event.Payload, &payload) == nil {
			texts[event.Sequence] = payload.Text
		}
	}
	return texts
}

// settleTakeover ends the telling once a turn that carried it was answered. The
// messages taken over were put to the role in that turn, so the record stops
// naming them.
func (s *Session) settleTakeover() {
	if !s.takeoverInPrompt {
		return
	}
	s.takeoverInPrompt = false
	s.state.TakeoverUntold = false
	s.setUnanswered(func(m runstate.UnansweredMessage) (runstate.UnansweredMessage, bool) { return m, m.WrittenIn == "" })
}

// TookOver tells whoever started this conversation what it took over from the
// one it replaced, and is empty where this process did not start it or there was
// nothing to take over.
func (s *Session) TookOver() string {
	if s.resumed || !s.state.TakeoverUntold {
		return ""
	}
	var parts []string
	add := func(count int, one, many string, titles ...string) {
		if count == 0 {
			return
		}
		part := plural(count, one, many)
		if len(titles) > 0 {
			shown := titles[:min(len(titles), maxTookOverTitles)]
			part += " (" + strings.Join(shown, "; ")
			if more := len(titles) - len(shown); more > 0 {
				part += fmt.Sprintf("; and %d more", more)
			}
			part += ")"
		}
		parts = append(parts, part)
	}
	titled := func(title string) string { return singleLine(title, maxTookOverTitleBytes) }
	var documents, handedBack, proposals, questions []string
	for _, write := range s.state.PendingWrites {
		documents = append(documents, titled(documentTitle(write.Title, write.Artifact)))
	}
	for _, back := range s.state.HandedBack {
		handedBack = append(handedBack, titled(back.Artifact))
	}
	for _, proposal := range s.state.PendingProposals {
		proposals = append(proposals, titled(proposal.Title))
	}
	for _, concern := range s.state.PendingConcerns {
		questions = append(questions, titled(concern.Subject))
	}
	add(len(documents), "document not landed yet", "documents not landed yet", documents...)
	add(len(handedBack), "document handed back", "documents handed back", handedBack...)
	add(len(s.state.DocumentReturns), "document's count of returned runs", "documents' counts of returned runs")
	add(len(proposals), "proposal waiting for a decision", "proposals waiting for a decision", proposals...)
	add(len(questions), "question waiting for an answer", "questions waiting for an answer", questions...)
	add(len(s.state.UnansweredMessages), "message never answered", "messages never answered")
	add(len(s.state.UnsentBlockCalls), "block sent as a tool call and not settled", "blocks sent as tool calls and not settled")
	if s.state.PendingTrackerResults != "" || len(s.state.PendingNotices) > 0 {
		parts = append(parts, "results the role had not been told")
	}
	return fmt.Sprintf("Took over from conversation %s, which it replaces: %s.\nEach goes on as it stood; the role is told of them on the first turn.",
		s.state.Replaced[len(s.state.Replaced)-1], strings.Join(parts, ", "))
}

// documentTitle is a document's title, or its identifier where a revision gave
// none.
func documentTitle(title, id string) string {
	if title = strings.TrimSpace(title); title != "" {
		return title
	}
	return strings.TrimSpace(id)
}
