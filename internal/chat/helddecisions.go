package chat

// A decision on a held document made while its writer's conversation is in the
// middle of a turn (docs/designs/held-document-decisions-made-during-a-turn.md).
// The development manager's session keeps it on her own record
// (runstate.KeptDocumentDecision); the writer's session writes it onto the held
// revision under its own hold at the start of PublishDocuments; and her session,
// at the start of each of her messages, tells her what became of it and drops
// it. Only her session writes the kept decisions, and only the writer's session
// writes the writer's record.

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// keepHeldDocumentDecision keeps a decision the writer's conversation could not
// take now because it is mid-turn, and says so.
func (s *Session) keepHeldDocumentDecision(outcome *TrackerOutcome, conversationID string, write runstate.PendingWrite, decision runstate.DocumentReturnsDecision) {
	if len(s.state.HeldDocumentDecisions) >= runstate.MaxKeptDocumentDecisions {
		outcome.fail(fmt.Errorf("this conversation already keeps %d decisions waiting for their writers to finish a turn, the most it keeps, so nothing was recorded; decide document %s again once one of those has been carried out", runstate.MaxKeptDocumentDecisions, write.ID))
		return
	}
	s.state.HeldDocumentDecisions = append(s.state.HeldDocumentDecisions, runstate.KeptDocumentDecision{
		Conversation: conversationID, Write: write.ID, Artifact: strings.TrimSpace(write.Artifact), Decision: decision,
	})
	if err := s.record(); err != nil {
		s.state.HeldDocumentDecisions = s.state.HeldDocumentDecisions[:len(s.state.HeldDocumentDecisions)-1]
		outcome.fail(fmt.Errorf("record your decision on document %s: %w", write.ID, err))
		return
	}
	verb := "release"
	if decision.Decision == runstate.DocumentReturnsDecline {
		verb = "decline"
	}
	outcome.applied("recorded your decision to %s document %s (%s); its writer's conversation is in the middle of a turn, so the decision is carried out when that turn finishes, and you are told when it has been", verb, write.ID, strings.TrimSpace(write.Artifact))
}

// keptDecisionOn is the decision this session keeps on one held revision, where
// it keeps one. It is read from the session's own state, which may be ahead of
// its saved record.
func (s *Session) keptDecisionOn(conversationID, writeID string) (runstate.KeptDocumentDecision, bool) {
	return runstate.KeptDecisionOn([]runstate.Conversation{{HeldDocumentDecisions: s.state.HeldDocumentDecisions}}, conversationID, writeID)
}

// settleKeptDecisions is the start of PublishDocuments for both sides of a kept
// decision: the writer carries out what another conversation keeps for one of
// its held revisions, and the decider is told what became of the ones she
// keeps. It reads the recorded conversations only where either has something
// to do, and a list that cannot be read leaves both for the next message.
func (s *Session) settleKeptDecisions() error {
	adopting := s.undecidedHeldRevisions()
	if len(adopting) == 0 && len(s.state.HeldDocumentDecisions) == 0 {
		return nil
	}
	recorded, err := s.options.Store.Recorded()
	if err != nil {
		return nil
	}
	s.adoptKeptDecisions(adopting, recorded)
	return s.reportKeptDecisions(recorded)
}

// undecidedHeldRevisions are this conversation's revisions held for the
// development manager that nobody has decided yet.
func (s *Session) undecidedHeldRevisions() []*writeRecord {
	var held []*writeRecord
	for _, record := range s.writes {
		if !record.decided && record.pending.recorded().AwaitsDevelopmentManager() {
			held = append(held, record)
		}
	}
	return held
}

// adoptKeptDecisions writes onto each held revision the earliest decision any
// recorded conversation keeps for it, with the time it is taken up, and counts
// it as something this conversation is told. The loop that settles held
// revisions then carries it out exactly as a decision written directly.
func (s *Session) adoptKeptDecisions(held []*writeRecord, recorded []runstate.Conversation) {
	for _, record := range held {
		kept, ok := runstate.KeptDecisionOn(recorded, s.state.ConversationID, record.pending.ID)
		if !ok {
			continue
		}
		decision := kept.Decision
		decision.AdoptedAt = s.options.clock().Now().UTC()
		record.pending.ReturnsHold.Decision = &decision
		s.state.Told++
	}
}

// reportKeptDecisions tells the decider what became of each decision she keeps,
// read from the writer's record, and drops every one that has an answer. One
// still waiting on a writer mid-turn is kept as it is.
func (s *Session) reportKeptDecisions(recorded []runstate.Conversation) error {
	if len(s.state.HeldDocumentDecisions) == 0 {
		return nil
	}
	var told strings.Builder
	var still []runstate.KeptDocumentDecision
	for _, kept := range s.state.HeldDocumentDecisions {
		said, waiting := keptDecisionOutcome(kept, recorded)
		if waiting {
			still = append(still, kept)
			continue
		}
		told.WriteString(said + "\n")
	}
	if told.Len() == 0 {
		return nil
	}
	s.state.HeldDocumentDecisions = still
	return s.carryResults(told.String())
}

// keptDecisionOutcome says what became of one kept decision, in the words the
// decider reads, or reports that it still waits for its writer.
func keptDecisionOutcome(kept runstate.KeptDocumentDecision, recorded []runstate.Conversation) (string, bool) {
	verb := "release"
	if kept.Decision.Decision == runstate.DocumentReturnsDecline {
		verb = "decline"
	}
	named := fmt.Sprintf("Your decision to %s document %s (%s) in conversation %s", verb, kept.Write, kept.Artifact, kept.Conversation)
	var writer *runstate.Conversation
	for i := range recorded {
		if recorded[i].ConversationID == kept.Conversation {
			writer = &recorded[i]
		}
	}
	if writer == nil {
		return named + " was not carried out: that conversation has been replaced, so the revision you decided is no longer waiting anywhere and nothing is asked of you for it.", false
	}
	for _, write := range writer.PendingWrites {
		if write.ID != kept.Write {
			continue
		}
		if write.AwaitsDevelopmentManager() {
			return "", true
		}
		if hold := write.ReturnsHold; hold != nil && hold.Decision != nil {
			decided := hold.Decision
			if decided.DecidedBy == kept.Decision.DecidedBy && decided.DecidedAt.Equal(kept.Decision.DecidedAt) {
				at := decided.AdoptedAt
				if at.IsZero() {
					at = decided.DecidedAt
				}
				return fmt.Sprintf("%s was carried out at %s, once its writer's conversation finished its turn.", named, localTime(at)), false
			}
			return fmt.Sprintf("%s was not carried out: the revision was already decided %q by %s at %s, and that decision stands.", named, decided.Decision, decided.DecidedBy, localTime(decided.DecidedAt)), false
		}
		return named + " was not carried out: the revision is no longer held for your decision, so nothing is asked of you for it.", false
	}
	for _, back := range writer.HandedBack {
		if back.ID == kept.Write {
			return fmt.Sprintf("%s was carried out, and the revision has since ended without landing, at %s.", named, localTime(back.At)), false
		}
	}
	for _, write := range writer.PendingWrites {
		if kept.Artifact == "" || strings.TrimSpace(write.Artifact) != kept.Artifact {
			continue
		}
		next := " The new revision is not held for you, so nothing is asked of you for it."
		if write.AwaitsDevelopmentManager() {
			next = " The new revision is on your list of held documents, for you to decide on its own text."
		}
		return fmt.Sprintf("%s was not carried out: its writer replaced it with %s during the turn, and your decision was on the text you read, not the new one.%s", named, write.ID, next), false
	}
	return named + " is no longer waiting in its writer's conversation: either its writer withdrew it, or it was carried out and has since landed. Nothing is asked of you for it.", false
}

// localTime is a moment as the operator reads it, in local time with the zone.
func localTime(at time.Time) string {
	return at.Local().Format("2006-01-02 15:04 MST")
}
