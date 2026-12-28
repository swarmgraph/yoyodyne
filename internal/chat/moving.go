package chat

// What a conversation refuses while the state is being moved to the new home
// (docs/designs/machine-home.md, step 2 of the move, and runstate/moving.go):
// a message typed at a terminal, a command that starts work or records
// something, and putting a waiting decision to the person.
//
// A message is refused with one line asking the person to send it again after the
// move, rather than kept: keeping it would need a new store for something that
// happens once on a machine, and the person is at the terminal to read the
// line. A message from Slack is kept instead, in the Slack sink's own queue.

import (
	"fmt"
	"io"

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

// StateMoving reports whether this conversation holds back what it would
// record because the state is being moved to the new home, or because whether
// it is could not be read.
func (s *Session) StateMoving() bool { return s.movingRefusal() != "" }

// carriedOutWhileMoving is the commands still carried out while the state is
// being moved, because they record nothing in it. Every other command the
// conversation has is refused, so a new one is refused until it is named here.
var carriedOutWhileMoving = map[string]bool{
	"/status":         true,
	"/backlog":        true,
	"/show":           true,
	"/diff":           true,
	"/reports":        true,
	"/intake":         true,
	"/directives":     true,
	"/help":           true,
	"/terminal-setup": true,
	"/wait":           true,
	"/exit":           true,
	"/quit":           true,
}

// commandMovingRefusal is why one command is not carried out while the state
// is being moved, and nil when it is. A name that is no command at all is left
// to the dispatcher, which says so.
func (s *Session) commandMovingRefusal(name string) error {
	if _, known := singleMessage[name]; !known || carriedOutWhileMoving[name] || s.options.Moving == nil {
		return nil
	}
	_, underway, err := s.options.Moving.Underway()
	switch {
	case err != nil:
		return fmt.Errorf("%s was not carried out: whether the harness's state is being moved to the new home could not be read, so nothing was changed; try again in a few minutes: %w", name, err)
	case underway:
		return fmt.Errorf("%s was not carried out: the harness's state is being moved to the new home, so nothing was changed; try again after the move", name)
	}
	return nil
}

// leaveForTheMove leaves what waits on the person's decision waiting while the
// state is being moved, because deciding it records it, and reports whether it
// did. It is said once however many kinds of thing are left, and the console
// puts them once the move has ended (putWaiting).
func (s *Session) leaveForTheMove(out io.Writer) bool {
	if !s.StateMoving() {
		return false
	}
	if !s.leftForMove {
		s.leftForMove = true
		fmt.Fprint(out, "What is waiting on your decision here stays waiting: nothing can be recorded while the harness's state is being moved to the new home, or while whether it is cannot be read. It is put to you after that.\n\n")
	}
	return true
}
