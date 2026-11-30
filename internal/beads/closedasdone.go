package beads

import "strings"

// ClosedAsDone opens the close reason a role's conversation records when it
// closes an item as done by its own decision (internal/chat), followed by who
// and where: "Closed as done by the Lead Product Manager in conversation chat-1,
// after turn 5612." It is kept here so the words written and the words read
// back are one string.
const ClosedAsDone = "Closed as done"

// ClosedAsDoneBy is who closed a closed item as done by a role's decision, and
// where, as its close reason records it: the reason's first line after
// "Closed as done ", such as "by the Lead Product Manager in conversation
// chat-1, after turn 5612". It is empty for open work and for an item closed
// any other way, a run's landing or a retirement among them.
func (w WorkItem) ClosedAsDoneBy() string {
	if w.Status != "closed" {
		return ""
	}
	reason := strings.TrimSpace(w.CloseReason)
	if !strings.HasPrefix(reason, ClosedAsDone+" by ") {
		return ""
	}
	first, _, _ := strings.Cut(strings.TrimPrefix(reason, ClosedAsDone+" "), "\n")
	return strings.TrimSuffix(strings.TrimSpace(first), ".")
}
