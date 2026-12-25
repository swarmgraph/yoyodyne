package cli

// Refusing a command that would write state while the state is being moved to
// the new home (docs/designs/machine-home.md, step 2 of the move, and
// internal/runstate/moving.go).
//
// The refusal is made once, before the command runs, from the table below of
// the commands that write state: a command that only reads goes on reading what
// the state holds. `yoyo chat` is not in the table, because a conversation
// refuses a typed message itself and still takes a command (chat.MovingRefusal);
// nor are the commands that start, stop, or move the product's own parts —
// start, stop, update and home — nor setup, init and the services, because the
// supervisor and `yoyo home migrate` are what carry out the move.

import (
	"fmt"
	"io"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// writingCommands is every command that writes state, by its first word, with
// the subcommands that do where only some of them do. A nil list is the whole
// command.
var writingCommands = map[string][]string{
	"pause":        nil,
	"resume":       nil,
	"release":      nil,
	"run":          nil,
	"work":         nil,
	"review":       nil,
	"reconcile":    nil,
	"triage":       nil,
	"landing":      {"hold", "release"},
	"gate":         {"record"},
	"directive":    {"record", "resolve", "withdraw"},
	"intervention": {"record", "backfill"},
	"epic":         {"add", "remove", "start", "end", "keep", "land", "send-back", "off"},
	"queue":        {"transfer", "retry", "hand-back"},
	"amendment":    {"approve", "decline"},
	"artifact":     {"approve"},
	"intake":       {"answer"},
	"project":      {"bind", "rename"},
	"pull-request": {"track", "untrack"},
	"tracker":      {"unassign"},
	"document":     {"update"},
}

// writesState reports whether the command args name writes state.
func writesState(args []string) bool {
	if len(args) == 0 || asksForHelp(args[1:]) {
		return false
	}
	subcommands, known := writingCommands[args[0]]
	if !known {
		return false
	}
	if subcommands == nil {
		return true
	}
	if len(args) < 2 {
		return false
	}
	for _, subcommand := range subcommands {
		if args[1] == subcommand {
			return true
		}
	}
	return false
}

// movingRecords says whether the state is being moved. It is satisfied by
// *runstate.MovingStore.
type movingRecords interface {
	Underway() (runstate.Moving, bool, error)
}

// refuseWhileMoving refuses a command that would write state while the state
// is being moved, saying so and to try again after, and reports whether it
// refused. A record that cannot be read refuses the command too, saying why.
func refuseWhileMoving(args []string, moving movingRecords, stderr io.Writer) bool {
	if moving == nil || !writesState(args) {
		return false
	}
	record, underway, err := moving.Underway()
	switch {
	case err != nil:
		fmt.Fprintf(stderr, "yoyo %s was not run: whether the harness's state is being moved to the new home could not be read, so nothing was changed; try again in a few minutes: %v\n", args[0], err)
		return true
	case underway:
		fmt.Fprintf(stderr, "yoyo %s was not run: the harness's state is being moved to the new home, so nothing was changed; try again after the move. (%s)\n", args[0], record.Says())
		return true
	}
	return false
}
