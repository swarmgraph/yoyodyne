package chat

// A message typed at a terminal while the state is being moved to the new home
// (docs/designs/machine-home.md, step 2 of the move, and runstate/moving.go).
//
// It is refused with one line asking the person to send it again after the
// move, rather than kept: keeping it would need a new store for something that
// happens once on a machine, and the person is at the terminal to read the
// line. A message from Slack is kept instead, in the Slack sink's own queue.

import (
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Moving is the record of the move to the new home, read and never written by a
// conversation. It is satisfied by *runstate.MovingStore.
type Moving interface {
	Underway() (runstate.Moving, bool, error)
}

// MovingRefusal is the one line a message typed at a terminal is refused with
// while the state is being moved to the new home, and empty when it is not. A
// record that cannot be read refuses the message too, saying why.
func MovingRefusal(moving Moving) string {
	if moving == nil {
		return ""
	}
	_, underway, err := moving.Underway()
	switch {
	case err != nil:
		return fmt.Sprintf("Not sent: whether the harness's state is being moved to the new home could not be read, so nothing was said; send it again in a few minutes (%v).", err)
	case underway:
		return "Not sent: the harness's state is being moved to the new home, so nothing was said; send your message again after the move."
	}
	return ""
}

// movingRefusal is MovingRefusal over this conversation's own record.
func (s *Session) movingRefusal() string { return MovingRefusal(s.options.Moving) }
