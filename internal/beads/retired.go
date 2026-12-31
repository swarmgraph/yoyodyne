package beads

import "strings"

// RetiredWithoutBeingDone is how the closing reason begins on an item that left
// the backlog without its work being done. The tracker holds finished and
// retired work in the same closed state, so these words are what tells them
// apart. They stand here alone: the action that retires an item writes them, and
// WorkItem.RetiredWithoutBeingDone reads them.
const RetiredWithoutBeingDone = "Retired from the backlog without being done"

// RetiredWithoutBeingDone reports a closed item that was retired rather than
// finished. An item closed for any other reason is finished work, one closed as
// delivered by another item included.
func (w WorkItem) RetiredWithoutBeingDone() bool {
	return strings.TrimSpace(w.Status) == statusClosed && strings.HasPrefix(strings.TrimSpace(w.CloseReason), RetiredWithoutBeingDone)
}
