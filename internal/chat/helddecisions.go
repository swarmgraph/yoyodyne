package chat

// A decision on a held document made while its writer's conversation is in the
// middle of a turn (docs/designs/held-document-decisions-made-during-a-turn.md).
// The development manager's session keeps it in a file of her own beside her
// conversation record (runstate.ConversationStore.SaveKeptDecisions), never on
// the record itself; the writer's session writes it onto the held revision
// under its own hold at the start of PublishDocuments; and her session, at the
// start of each of her messages, tells her what became of it and drops it. Only
// her session writes her file, and only the writer's session writes the
// writer's record.

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// keptDecisionStore keeps the decisions one agent made on held documents while
// their writers were mid-turn, in a file of that agent's own. It is satisfied
// by *runstate.ConversationStore; a store without it keeps none.
type keptDecisionStore interface {
	KeptDecisions(identity runstate.ConversationIdentity) ([]runstate.KeptDocumentDecision, error)
	AllKeptDecisions() ([]runstate.KeptDocumentDecision, error)
	SaveKeptDecisions(identity runstate.ConversationIdentity, decisions []runstate.KeptDocumentDecision) error
}

func (s *Session) keptDecisions() keptDecisionStore {
	keeper, _ := s.options.Store.(keptDecisionStore)
	return keeper
}

// keepHeldDocumentDecision keeps a decision the writer's conversation could not
// take now because it is mid-turn, and says so.
func (s *Session) keepHeldDocumentDecision(outcome *TrackerOutcome, conversationID string, write runstate.PendingWrite, decision runstate.DocumentReturnsDecision) {
	keeper := s.keptDecisions()
	if keeper == nil {
		outcome.fail(fmt.Errorf("the writer's conversation is in the middle of a turn and this conversation cannot keep a decision until it finishes, so nothing was recorded; decide document %s again later", write.ID))
		return
	}
	kept, err := keeper.KeptDecisions(s.options.identity())
	if err != nil {
		outcome.fail(fmt.Errorf("read the decisions this conversation keeps, so nothing was recorded on document %s: %w", write.ID, err))
		return
	}
	if len(kept) >= runstate.MaxKeptDocumentDecisions {
		outcome.fail(fmt.Errorf("this conversation already keeps %d decisions waiting for their writers to finish a turn, the most it keeps, so nothing was recorded; decide document %s again once one of those has been carried out", runstate.MaxKeptDocumentDecisions, write.ID))
		return
	}
	kept = append(kept, runstate.KeptDocumentDecision{
		Conversation: conversationID, Write: write.ID, Artifact: strings.TrimSpace(write.Artifact), Decision: decision,
	})
	if err := keeper.SaveKeptDecisions(s.options.identity(), kept); err != nil {
		outcome.fail(fmt.Errorf("record your decision on document %s: %w", write.ID, err))
		return
	}
	verb := "release"
	if decision.Decision == runstate.DocumentReturnsDecline {
		verb = "decline"
	}
	outcome.applied("recorded your decision to %s document %s (%s); its writer's conversation is in the middle of a turn, so the decision is carried out when that turn finishes, and you are told when it has been", verb, write.ID, strings.TrimSpace(write.Artifact))
}

// keptDecisionOn is the decision this conversation keeps on one held revision,
// where it keeps one.
func (s *Session) keptDecisionOn(conversationID, writeID string) (runstate.KeptDocumentDecision, bool) {
	keeper := s.keptDecisions()
	if keeper == nil {
		return runstate.KeptDocumentDecision{}, false
	}
	kept, err := keeper.KeptDecisions(s.options.identity())
	if err != nil {
		return runstate.KeptDocumentDecision{}, false
	}
	return runstate.KeptDecisionOn(kept, conversationID, writeID)
}

// settleKeptDecisions is the start of PublishDocuments for both sides of a kept
// decision: the writer carries out what any agent's file keeps for one of its
// held revisions, and the decider is told what became of the ones her own file
// keeps. It reads only where either has something to do, and files or records
// that cannot be read leave both for the next message.
func (s *Session) settleKeptDecisions() error {
	keeper := s.keptDecisions()
	if keeper == nil {
		return nil
	}
	if adopting := s.undecidedHeldRevisions(); len(adopting) > 0 {
		if all, err := keeper.AllKeptDecisions(); err == nil {
			s.adoptKeptDecisions(adopting, all)
		}
	}
	own, err := keeper.KeptDecisions(s.options.identity())
	if err != nil || len(own) == 0 {
		return nil
	}
	recorded, err := s.options.Store.Recorded()
	if err != nil {
		return nil
	}
	return s.reportKeptDecisions(keeper, own, recorded)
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

// adoptKeptDecisions writes onto each held revision the earliest decision kept
// for it, exactly as a decision written directly is written, with its decider,
// reason and time, and counts it as something this conversation is told. The
// loop that settles held revisions then carries it out as any other.
func (s *Session) adoptKeptDecisions(held []*writeRecord, kept []runstate.KeptDocumentDecision) {
	for _, record := range held {
		found, ok := runstate.KeptDecisionOn(kept, record.pending.ConversationID, record.pending.ID)
		if !ok {
			continue
		}
		decision := found.Decision
		record.pending.ReturnsHold.Decision = &decision
		s.state.Told++
	}
}

// reportKeptDecisions tells the decider what became of each decision her file
// keeps, read from the writer's record, and drops every one that has an
// answer; her file is removed once it keeps none. One still waiting on a
// writer mid-turn is kept as it is.
func (s *Session) reportKeptDecisions(keeper keptDecisionStore, own []runstate.KeptDocumentDecision, recorded []runstate.Conversation) error {
	now := s.options.clock().Now()
	var told strings.Builder
	var still []runstate.KeptDocumentDecision
	for _, kept := range own {
		said, waiting := keptDecisionOutcome(kept, recorded, now)
		if waiting {
			still = append(still, kept)
			continue
		}
		told.WriteString(said + "\n")
	}
	if told.Len() == 0 {
		return nil
	}
	if err := keeper.SaveKeptDecisions(s.options.identity(), still); err != nil {
		return nil
	}
	return s.carryResults(told.String())
}

// keptDecisionOutcome says what became of one kept decision, in the words the
// decider reads, or reports that it still waits for its writer.
func keptDecisionOutcome(kept runstate.KeptDocumentDecision, recorded []runstate.Conversation, now time.Time) (string, bool) {
	verb := "release"
	if kept.Decision.Decision == runstate.DocumentReturnsDecline {
		verb = "decline"
	}
	named := fmt.Sprintf("Your decision to %s document %s (%s) in conversation %s", verb, kept.Write, kept.Artifact, kept.Conversation)
	writer, found := runstate.Holder(recorded, kept.Conversation)
	if !found {
		return named + " was not carried out: that conversation has been replaced, so the revision you decided is no longer waiting anywhere and nothing is asked of you for it.", false
	}
	for _, write := range writer.PendingWrites {
		if write.ID != kept.Write || write.WrittenInConversation(writer.ConversationID) != kept.Conversation {
			continue
		}
		if write.AwaitsDevelopmentManager() {
			return "", true
		}
		if hold := write.ReturnsHold; hold != nil && hold.Decision != nil {
			decided := hold.Decision
			if decided.DecidedBy == kept.Decision.DecidedBy && decided.DecidedAt.Equal(kept.Decision.DecidedAt) {
				return fmt.Sprintf("%s was carried out once its writer's conversation finished its turn; it was first found carried out at %s, at the start of this message.", named, localTime(now)), false
			}
			return fmt.Sprintf("%s was not carried out: the revision was already decided %q by %s at %s, and that decision stands.", named, decided.Decision, decided.DecidedBy, localTime(decided.DecidedAt)), false
		}
		return named + " was not carried out: the revision is no longer held for your decision, so nothing is asked of you for it.", false
	}
	for _, back := range writer.HandedBack {
		if back.ID == kept.Write && back.WrittenInConversation(writer.ConversationID) == kept.Conversation {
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
