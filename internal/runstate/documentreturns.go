package runstate

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Holding a document whose automatic publication stopped, and the development
// manager's decision about it. This is point 7 of the document landing route
// (docs/designs/document-landing-route.md): after MaxDocumentReturns returned
// runs of one document in one conversation, the writer's next revision is kept
// on the conversation's record, unsent, until she releases it for one run or
// declines it. The decision is written on the revision itself, and the writer's
// conversation carries it out at its next message (chat's documentreturns.go).
// A decision made while the writer is mid-turn is kept on the decider's own
// record and written onto the revision by the writer's own session afterwards
// (docs/designs/held-document-decisions-made-during-a-turn.md).

// DocumentReturnsHold is why one revision is held after automatic publication
// of its document stopped, and what was decided about it.
type DocumentReturnsHold struct {
	HeldAt time.Time `json:"held_at"`
	// Why is which way out of the stop the revision did not meet.
	Why string `json:"why"`
	// LastRun is the run that last returned the document, where it is known.
	LastRun string `json:"last_run,omitempty"`
	// Decision is empty while the development manager has not decided, and Told
	// says the writer has been told of a release.
	Decision *DocumentReturnsDecision `json:"decision,omitempty"`
	Told     bool                     `json:"told,omitempty"`
}

// ReturnedRun is one run that returned a document without landing it after
// judging it, and what it said. A conversation keeps the latest
// MaxDocumentReturns of them for each document (Conversation.DocumentReturnedRuns),
// and a revision written once publication has stopped carries them
// (PendingWrite.ReturnedRuns), so the development manager reads why every one
// of the runs that stopped it returned it.
type ReturnedRun struct {
	// Run is the returning run, where it is known.
	Run string `json:"run,omitempty"`
	// Findings is what the run said, at most MaxHandedBackReasonBytes.
	Findings string    `json:"findings"`
	At       time.Time `json:"at"`
}

// KeepReturnedRun adds one returned run to a document's, keeping the latest
// MaxDocumentReturns.
func KeepReturnedRun(runs []ReturnedRun, run ReturnedRun) []ReturnedRun {
	kept := append(append([]ReturnedRun(nil), runs...), run)
	if len(kept) > MaxDocumentReturns {
		kept = kept[len(kept)-MaxDocumentReturns:]
	}
	return kept
}

// validateReturnedRuns refuses more runs than the stop counts, or findings past
// their bound.
func validateReturnedRuns(runs []ReturnedRun) error {
	if len(runs) > MaxDocumentReturns {
		return fmt.Errorf("%d returned runs are kept, limit is %d", len(runs), MaxDocumentReturns)
	}
	for i, run := range runs {
		if strings.TrimSpace(run.Findings) == "" || run.At.IsZero() {
			return fmt.Errorf("returned run %d records no findings or no time", i)
		}
		if len(run.Findings) > MaxHandedBackReasonBytes {
			return fmt.Errorf("returned run %d keeps %d bytes of findings, limit is %d", i, len(run.Findings), MaxHandedBackReasonBytes)
		}
	}
	return nil
}

// The two things the development manager decides about a held revision.
const (
	DocumentReturnsRelease = "release"
	DocumentReturnsDecline = "decline"
)

// DocumentReturnsDecision is what was decided about a held revision: release,
// which starts one reviewed run of it, or decline.
type DocumentReturnsDecision struct {
	Decision  string    `json:"decision"`
	Reason    string    `json:"reason"`
	DecidedBy string    `json:"decided_by"`
	DecidedAt time.Time `json:"decided_at"`
	// AdoptedAt is when the writer's conversation took up a decision that was
	// kept elsewhere because it was mid-turn (KeptDocumentDecision); it is zero
	// for a decision written onto the revision directly.
	AdoptedAt time.Time `json:"adopted_at,omitzero"`
}

// Validate refuses a decision that is not one of the two, or that does not say
// why, by whom, and when.
func (d DocumentReturnsDecision) Validate() error {
	if d.Decision != DocumentReturnsRelease && d.Decision != DocumentReturnsDecline {
		return fmt.Errorf("%q does not decide a held document; the decisions are %q and %q", d.Decision, DocumentReturnsRelease, DocumentReturnsDecline)
	}
	if strings.TrimSpace(d.Reason) == "" || strings.TrimSpace(d.DecidedBy) == "" || d.DecidedAt.IsZero() {
		return errors.New("a decision about a held document records why, by whom, and when it was decided")
	}
	if len(d.Reason) > MaxHandedBackReasonBytes {
		return fmt.Errorf("the reason is %d bytes, limit is %d", len(d.Reason), MaxHandedBackReasonBytes)
	}
	return nil
}

// Validate refuses a hold with no reason or an unusable decision.
func (h DocumentReturnsHold) Validate() error {
	if h.HeldAt.IsZero() || strings.TrimSpace(h.Why) == "" {
		return errors.New("a document held after returned runs records why and since when")
	}
	if h.Decision != nil {
		return h.Decision.Validate()
	}
	return nil
}

// AwaitsDevelopmentManager reports a revision held after returned runs that
// nobody has decided yet.
func (w PendingWrite) AwaitsDevelopmentManager() bool {
	return w.Publication == nil && w.ReturnsHold != nil && w.ReturnsHold.Decision == nil
}

// ErrWriterMidTurn reports that the writer's conversation is in the middle of a
// turn, so a decision on one of its held revisions could not be written there
// now. It comes with the held revision as it was read without the writer's
// hold; the deciding session keeps the decision on its own record
// (Conversation.HeldDocumentDecisions) and the writer's conversation carries it
// out once its turn ends (docs/designs/held-document-decisions-made-during-a-turn.md).
var ErrWriterMidTurn = errors.New("the writer's conversation is in the middle of a turn")

// MaxKeptDocumentDecisions bounds the decisions one conversation keeps for
// writers that were mid-turn when they were made.
const MaxKeptDocumentDecisions = 16

// KeptDocumentDecision is a decision on a held revision made while its writer's
// conversation was in a turn, kept on the deciding conversation's own record
// until the writer's conversation carries it out or the revision stops being
// held. Only the deciding conversation's session writes it; the writer's
// conversation only reads it.
type KeptDocumentDecision struct {
	// Conversation is the writer's conversation and Write the held revision,
	// as her list named them.
	Conversation string `json:"conversation"`
	Write        string `json:"write"`
	// Artifact is the document the revision is of, so what became of it can be
	// told by name and a replacement found.
	Artifact string                  `json:"artifact,omitempty"`
	Decision DocumentReturnsDecision `json:"decision"`
}

// Reference is the held revision as her list names it.
func (k KeptDocumentDecision) Reference() string {
	return k.Conversation + "/" + k.Write
}

// Validate refuses a kept decision that does not name the revision or cannot
// be carried out.
func (k KeptDocumentDecision) Validate() error {
	if !strings.HasPrefix(k.Conversation, "chat-") || !strings.HasPrefix(k.Write, "document-") {
		return fmt.Errorf("a kept decision names a held document as a conversation and a write; %q is not one", k.Reference())
	}
	return k.Decision.Validate()
}

// KeptDecisionOn is the earliest decision any of the given conversations keeps
// on one held revision, where one does.
func KeptDecisionOn(conversations []Conversation, conversationID, writeID string) (KeptDocumentDecision, bool) {
	var found KeptDocumentDecision
	ok := false
	for _, conversation := range conversations {
		for _, kept := range conversation.HeldDocumentDecisions {
			if kept.Conversation != conversationID || kept.Write != writeID {
				continue
			}
			if !ok || kept.Decision.DecidedAt.Before(found.Decision.DecidedAt) {
				found, ok = kept, true
			}
		}
	}
	return found, ok
}

// DecideReturnedDocument records the development manager's decision on a held
// revision of one conversation and counts it as something that conversation is
// told, so its next pass is not skipped. It tries the writer's conversation
// once and never waits for it: where the writer is mid-turn it records nothing
// there and returns the held revision with ErrWriterMidTurn, for the deciding
// session to keep the decision itself. A revision some conversation already
// keeps a decision on is refused as decided.
func (s *ConversationStore) DecideReturnedDocument(_ context.Context, conversationID, writeID string, decision DocumentReturnsDecision) (PendingWrite, error) {
	if err := decision.Validate(); err != nil {
		return PendingWrite{}, err
	}
	conversations, err := s.Recorded()
	if err != nil {
		return PendingWrite{}, err
	}
	if kept, ok := KeptDecisionOn(conversations, conversationID, writeID); ok {
		return PendingWrite{}, alreadyDecided(writeID, kept.Decision)
	}
	var found *Conversation
	for i := range conversations {
		if conversations[i].ConversationID == conversationID {
			found = &conversations[i]
		}
	}
	if found == nil {
		return PendingWrite{}, fmt.Errorf("no recorded conversation %s holds a document to decide; nothing was recorded", conversationID)
	}
	hold, err := s.TryClaim(found.Identity())
	if errors.Is(err, ErrConversationHeld) {
		// Read without the writer's hold, so the decision is kept only for a
		// revision that was held and undecided a moment ago; the writer checks
		// again under its own hold before carrying it out.
		write, err := heldForDecision(*found, writeID)
		if err != nil {
			return PendingWrite{}, err
		}
		return write, ErrWriterMidTurn
	}
	if err != nil {
		return PendingWrite{}, err
	}
	defer hold.Release()
	current, err := s.Load(found.Identity())
	if err != nil {
		return PendingWrite{}, err
	}
	if current.ConversationID != conversationID {
		return PendingWrite{}, fmt.Errorf("conversation %s has been replaced by %s, so nothing was recorded", conversationID, current.ConversationID)
	}
	if _, err := heldForDecision(current, writeID); err != nil {
		return PendingWrite{}, err
	}
	for i := range current.PendingWrites {
		write := &current.PendingWrites[i]
		if write.ID != writeID {
			continue
		}
		write.ReturnsHold.Decision = &decision
		current.Told++
		if err := s.Save(current); err != nil {
			return PendingWrite{}, err
		}
		return *write, nil
	}
	return PendingWrite{}, fmt.Errorf("document %s is not waiting in conversation %s; nothing was recorded", writeID, conversationID)
}

// heldForDecision is the revision writeID of one conversation where it is held
// for the development manager and undecided, and otherwise says why not.
func heldForDecision(conversation Conversation, writeID string) (PendingWrite, error) {
	for _, write := range conversation.PendingWrites {
		if write.ID != writeID {
			continue
		}
		switch {
		case write.ReturnsHold == nil || write.Publication != nil:
			return PendingWrite{}, fmt.Errorf("document %s is not held for your decision; nothing was recorded", writeID)
		case write.ReturnsHold.Decision != nil:
			return PendingWrite{}, alreadyDecided(writeID, *write.ReturnsHold.Decision)
		}
		return write, nil
	}
	return PendingWrite{}, fmt.Errorf("document %s is not waiting in conversation %s; its writer may have replaced or withdrawn it, so nothing was recorded", writeID, conversation.ConversationID)
}

func alreadyDecided(writeID string, decision DocumentReturnsDecision) error {
	return fmt.Errorf("document %s was already decided %q at %s, which stands; nothing was recorded", writeID, decision.Decision, decision.DecidedAt.Local().Format("2006-01-02 15:04 MST"))
}
