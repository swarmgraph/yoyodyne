package cli

// Refusing a command that would write state while the state is being moved to
// the new home (docs/designs/machine-home.md, step 2 of the move, and
// internal/runstate/moving.go).
//
// The refusal is made once, before the command runs, from the table below of
// the commands that write state: a command that only reads goes on reading what
// the state holds, and leaves unsettled any run whose process is gone, which it
// would otherwise settle first (settleRunsWithNoProcess). `yoyo chat` is not in the table, because a conversation
// refuses a typed message, and a command that writes, itself (chat/moving.go);
// nor are the commands that start, stop, or move the product's own parts —
// start, stop, update and home — nor setup, init and the services, because the
// supervisor and `yoyo home migrate` are what carry out the move.

import (
	"fmt"
	"io"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// writingCommands is every command that writes state, by its first word, with
// the subcommands that do where only some of them do. A nil list is the whole
// command. "State" here is everything a command records: the harness's own
// records, the tracker, and the governed documents a command writes for a
// role or a person.
//
// The supervisor runs reconcile, forge-check and the document checks on
// schedules of its own, and every schedule of its that starts work reads the
// same record first, so a refusal here is only ever a person's to read
// (TestTheSupervisorsSchedulesReadTheRecordOfTheMove).
//
// `yoyo work --watch` is not refused (writesState): each of its pulls reads the
// record and starts nothing, and the supervisor has to be able to start it
// again during a move, or a watch session that ended would be a part that will
// not start.
//
// Left out on purpose, besides chat and the product's own parts named above:
// the commands that only read (status, reports, sweeps, stale, invocations,
// exchange, evaluation, item, doctor, version, help and the listing
// subcommands), `yoyo tracker export`, which writes the tracker's export for
// Git and its hooks rather than recording anything, and `yoyo director`, which
// acts on each factory only through that factory's own commands, each refused
// here in its turn.
var writingCommands = map[string][]string{
	"pause":        nil,
	"resume":       nil,
	"release":      nil,
	"run":          nil,
	"work":         nil,
	"review":       nil,
	"reconcile":    nil,
	"triage":       nil,
	"forge-check":  nil,
	"merge-check":  nil,
	"conformance":  nil,
	"landing":      {"hold", "release"},
	"gate":         {"record"},
	"directive":    {"record", "resolve", "withdraw"},
	"intervention": {"record", "backfill"},
	"epic":         {"start", "add", "end", "remove", "budget", "off", "land", "keep", "send-back"},
	"queue":        {"transfer", "retry", "hand-back"},
	"amendment":    {"approve", "decline"},
	"artifact":     {"approve", "identify"},
	"invariant":    {"create", "amend", "retire"},
	"goals":        {"witness", "reattribute", "origins"},
	"intake":       {"answer"},
	"agent":        {"pass"},
	"role":         {"activate"},
	"part":         {"ask"},
	"model-trial":  {"defect"},
	"heavy-checks": {"release"},
	"state-root":   {"rebind"},
	"mcp":          {"login"},
	"config":       {"baseline"},
	"project":      {"bind", "rename"},
	"pull-request": {"track", "untrack"},
	"tracker":      {"unassign"},
	"document":     {"check", "update"},
}

// writingFlags is the commands that write state only when given a flag, with
// those flags.
var writingFlags = map[string][]string{
	"cost": {"record", "reprice"},
}

// writesState reports whether the command args name writes state.
func writesState(args []string) bool {
	if len(args) == 0 || asksForHelp(args[1:]) {
		return false
	}
	for _, name := range writingFlags[args[0]] {
		if givenFlag(args[1:], name) {
			return true
		}
	}
	if args[0] == "work" && givenFlag(args[1:], "watch") {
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

// givenFlag reports whether args set the named true-or-false flag.
func givenFlag(args []string, name string) bool {
	for _, arg := range args {
		flag := strings.TrimLeft(arg, "-")
		if strings.HasPrefix(arg, "-") && (flag == name || strings.HasPrefix(flag, name+"=") && !strings.HasSuffix(flag, "=false")) {
			return true
		}
	}
	return false
}

// movingFrom is the record for a reader that takes a nil one as no move, since
// an interface holding a nil store is not nil.
func movingFrom(store *runstate.MovingStore) movingRecords {
	if store == nil {
		return nil
	}
	return store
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
		fmt.Fprintf(stderr, "yoyo %s was not run: %s; nothing was changed, so try again after the move\n", args[0], record.Says())
		return true
	}
	return false
}
