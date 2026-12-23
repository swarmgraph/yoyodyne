package health

import (
	"fmt"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MaxHarnessActsListed is how many of the harness's own acts one pass's
// message lists; the rest are counted.
const MaxHarnessActsListed = 20

// HarnessActsSection is what opens the development manager's pass after the
// harness took acts of its own on stops while she was unavailable: each act
// with its stop, its reason and what run.verify found. It is empty where the
// harness took none since her last completed pass, so it is listed at the
// start of every pass until one completes.
func HarnessActsSection(acts []runstate.HarnessActOnStop) string {
	if len(acts) == 0 {
		return ""
	}
	var out strings.Builder
	out.WriteString("## What the harness did on its own while you were unavailable\n\n")
	fmt.Fprintf(&out, "Since your last completed pass the harness took %d act(s) of its own on stops on your list. Each was bound to a health observation and checked with run.verify. None repaired, re-ran or gave back an item; every stop it did not continue or finish is still on your list for you to decide.\n\n", len(acts))
	for index, act := range acts {
		if index == MaxHarnessActsListed {
			fmt.Fprintf(&out, "- and %d more, each on its run's record (run.inspect shows them)\n", len(acts)-index)
			break
		}
		checked := act.Request.Harness.Verified
		if checked == "" {
			checked = "not checked yet"
		}
		fmt.Fprintf(&out, "- %s on run %s (%s), for its stop at attempt %d (%s, at %s), at %s. Why: %s Check: %s.\n",
			act.Request.Action, act.RunID, act.WorkItemID, act.Stop.Attempt, act.Stop.Reason, act.Stop.StoppedAt.Local().Format("Jan 2 15:04 MST"),
			act.Request.RequestedAt.Local().Format("Jan 2 15:04 MST"), strings.TrimSpace(act.Request.Reason), checked)
	}
	return out.String() + "\n"
}
