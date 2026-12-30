package runstate

// What an agent's new conversation takes over from the one it replaces.
//
// An agent has one conversation record, so starting a new conversation writes
// over the old one's. What the old one still owed, or was still owed, goes into
// the new record in the same save: documents not landed, with the runs that
// returned them; revisions handed back; proposals nobody decided; questions
// nobody answered; people's messages whose answers were not finished; blocks
// sent as tool calls and not settled; and results the role had not been told.
// The discussion, the provider session and the picture of the repository stay
// behind.
//
// Identifiers are unique only within one conversation, and a new conversation
// counts its turns from the start again. So each thing taken over keeps the
// identifier it had and names the conversation it was written in (WrittenIn),
// and the two together are what a decision, a run or a person's answer finds it
// by. The new conversation gives nothing new an identifier it already holds.

import (
	"errors"
	"slices"
)

// MaxReplacedConversations bounds the earlier conversations a record names, and
// MaxTakenOverMessages the unanswered messages it holds from them. The latest
// are kept.
const (
	MaxReplacedConversations = 32
	MaxTakenOverMessages     = 32
)

// writtenIn is the conversation something was written in: the one it names, and
// otherwise the one whose record holds it.
func writtenIn(origin, holder string) string {
	if origin != "" {
		return origin
	}
	return holder
}

// WrittenInConversation is the conversation the document was written in, given
// the conversation whose record holds it.
func (w PendingWrite) WrittenInConversation(holder string) string {
	return writtenIn(w.WrittenIn, holder)
}

// WrittenInConversation is the conversation the revision was written in, given
// the conversation whose record holds it.
func (h HandedBackDocument) WrittenInConversation(holder string) string {
	return writtenIn(h.WrittenIn, holder)
}

// WrittenInConversation is the conversation the proposal was made in, given the
// conversation whose record holds it.
func (p PendingProposal) WrittenInConversation(holder string) string {
	return writtenIn(p.WrittenIn, holder)
}

// WrittenInConversation is the conversation the question was asked in, given
// the conversation whose record holds it.
func (c PendingConcern) WrittenInConversation(holder string) string {
	return writtenIn(c.WrittenIn, holder)
}

// Same reports two names of one message: a sequence counts within one
// conversation's log, so the log is compared with it.
func (m UnansweredMessage) Same(other UnansweredMessage) bool {
	return m.Sequence == other.Sequence && m.WrittenIn == other.WrittenIn
}

// Continues reports whether what one conversation left unfinished is this
// record's now: it is that conversation, or it replaced it.
func (c Conversation) Continues(conversationID string) bool {
	return conversationID != "" && (c.ConversationID == conversationID || slices.Contains(c.Replaced, conversationID))
}

// Holder is the recorded conversation that holds what one conversation left
// unfinished, where there is one.
func Holder(recorded []Conversation, conversationID string) (Conversation, bool) {
	at := slices.IndexFunc(recorded, func(c Conversation) bool { return c.Continues(conversationID) })
	if at < 0 {
		return Conversation{}, false
	}
	return recorded[at], true
}

// TakeOver puts into a new conversation's record what the one it replaces had
// not finished, and reports whether there was anything. Nothing of the old
// record is changed: the caller saves the new one over it, in one write.
func (c *Conversation) TakeOver(old Conversation) bool {
	from := func(origin string) string { return writtenIn(origin, old.ConversationID) }
	c.Replaced = lastOf(append(slices.Clone(old.Replaced), old.ConversationID), MaxReplacedConversations)

	c.PendingWrites = slices.Clone(old.PendingWrites)
	for i := range c.PendingWrites {
		c.PendingWrites[i].WrittenIn = from(c.PendingWrites[i].WrittenIn)
	}
	c.DocumentReturns = old.DocumentReturns
	c.DocumentLastReturn = old.DocumentLastReturn
	c.DocumentReturnedRuns = old.DocumentReturnedRuns
	c.HandedBack = slices.Clone(old.HandedBack)
	for i := range c.HandedBack {
		c.HandedBack[i].WrittenIn = from(c.HandedBack[i].WrittenIn)
	}
	c.PendingProposals = slices.Clone(old.PendingProposals)
	for i := range c.PendingProposals {
		c.PendingProposals[i].WrittenIn = from(c.PendingProposals[i].WrittenIn)
	}
	c.PendingConcerns = slices.Clone(old.PendingConcerns)
	for i := range c.PendingConcerns {
		c.PendingConcerns[i].WrittenIn = from(c.PendingConcerns[i].WrittenIn)
	}
	c.UnansweredMessages = slices.Clone(lastOf(old.UnansweredMessages, MaxTakenOverMessages))
	for i := range c.UnansweredMessages {
		c.UnansweredMessages[i].WrittenIn = from(c.UnansweredMessages[i].WrittenIn)
	}
	c.UnsentBlockCalls = slices.Clone(old.UnsentBlockCalls)
	c.PendingTrackerResults = old.PendingTrackerResults
	c.PendingNotices = slices.Clone(old.PendingNotices)
	c.PendingNoticesDropped = old.PendingNoticesDropped

	c.TakeoverUntold = len(c.PendingWrites)+len(c.HandedBack)+len(c.PendingProposals)+len(c.PendingConcerns)+
		len(c.UnansweredMessages)+len(c.UnsentBlockCalls)+len(c.PendingNotices) > 0 ||
		c.PendingTrackerResults != "" || len(c.DocumentReturns) > 0
	return c.TakeoverUntold
}

// lastOf is the latest entries of a list, at most limit of them.
func lastOf[T any](list []T, limit int) []T {
	return list[max(len(list)-limit, 0):]
}

// validateTakeover refuses a record naming an earlier conversation nothing
// could have been taken over from.
func (c Conversation) validateTakeover() error {
	named := slices.Clone(c.Replaced)
	if len(named) > MaxReplacedConversations {
		return errors.New("replaced_conversations names more conversations than a record keeps")
	}
	for _, write := range c.PendingWrites {
		named = append(named, writtenIn(write.WrittenIn, c.ConversationID))
	}
	for _, back := range c.HandedBack {
		named = append(named, writtenIn(back.WrittenIn, c.ConversationID))
	}
	for _, proposal := range c.PendingProposals {
		named = append(named, writtenIn(proposal.WrittenIn, c.ConversationID))
	}
	for _, concern := range c.PendingConcerns {
		named = append(named, writtenIn(concern.WrittenIn, c.ConversationID))
	}
	for _, message := range c.UnansweredMessages {
		named = append(named, writtenIn(message.WrittenIn, c.ConversationID))
	}
	for _, id := range named {
		if id != c.ConversationID && !conversationIDPattern.MatchString(id) {
			return errors.New("something taken over does not name the conversation it was written in")
		}
	}
	return nil
}
