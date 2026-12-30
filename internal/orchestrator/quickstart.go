package orchestrator

// Starting a role's next pass without the usual wait.
//
// A pass that ends with more to do, or a role with two or more events of the
// named epics waiting on it, is not left to its schedule or to the pacing of
// those events: the next pass starts at the first pull after, which is within a
// minute. runstate.Sweep.QuickStartAfter decides it from the record of the
// role's last pass, and how many such starts there have been in a row is on
// that record, so nothing here keeps a count or a queue of its own.
//
// Only the wait is taken away. The firing is a candidate like every other
// (recurringfirings.go), so the operator's pause, a provider that is away or out
// of capacity, the one pass of a conversation at a time, the bound on firings in
// flight and the decision on what may start while only named epics are worked
// are asked of it as of any pass. While epic mode is on the three roles' passes
// start only from events, so a quick start of theirs needs one waiting.
//
// Outside epic mode the other steps that start a pass out of its cadence, such
// as a critical report or a landed document, already start it at the next pull,
// so only a pass with more to do needs this there.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// recentReports is the pass log read from its end, which a log that offers it
// is read by at every pull in place of the whole of it.
type recentReports interface {
	Recent() ([]runstate.Sweep, error)
}

// passConversation is whose passes follow one another: a role's, or one program
// manager instance's.
type passConversation struct {
	role  domain.AgentRole
	agent string
}

// latestPasses is each conversation's latest pass that took a turn, or that was
// started quickly and took none.
func (t Trigger) latestPasses() (map[passConversation]runstate.Sweep, error) {
	if t.Reports == nil {
		return nil, nil
	}
	var recorded []runstate.Sweep
	var err error
	if recent, offered := t.Reports.(recentReports); offered {
		recorded, err = recent.Recent()
	} else {
		recorded, _, err = t.Reports.List()
	}
	if err != nil {
		return nil, fmt.Errorf("read the latest pass of each role, so none is started without its usual wait: %w", err)
	}
	latest := map[passConversation]runstate.Sweep{}
	for _, pass := range recorded {
		if pass.Turns > 0 || pass.QuickStart != nil {
			latest[passConversation{pass.Role, pass.Agent}] = pass
		}
	}
	return latest, nil
}

// quickStart is a pass that may start without the usual wait, and when the pass
// before it ended, which is when it fell due.
type quickStart struct {
	runstate.QuickStart
	due time.Time
}

// quickAfter is the quick start last earns, where it earns one and nothing has
// been claimed under the name since it ended: a pass claimed since is running,
// or died, and either way the next waits for its usual time.
func (t Trigger) quickAfter(last runstate.Sweep, name string, steps int) (*quickStart, error) {
	earned, earns := last.QuickStartAfter(steps)
	if !earns {
		return nil, nil
	}
	claim, found, err := t.Claims.Find(name)
	if err != nil {
		return nil, fmt.Errorf("read when %s last started: %w", name, err)
	}
	if found && claim.FiredAt.After(last.EndedAt) {
		return nil, nil
	}
	return &quickStart{QuickStart: earned, due: last.EndedAt}, nil
}

// quickTasks is the quick start each role's task has earned, by the task that
// takes it: the last pass's own where it is still enabled, and otherwise the
// first enabled one of the role.
func (t Trigger) quickTasks(latest map[passConversation]runstate.Sweep, epicMode bool) (map[string]*quickStart, error) {
	quick := map[string]*quickStart{}
	for whose, last := range latest {
		if whose.agent != "" || (epicMode && wokenByEpicEvents(whose.role)) {
			continue
		}
		name := last.Task
		if task, configured := t.Tasks[name]; !configured || !task.Enabled || task.Role != whose.role {
			var found bool
			if name, _, found = t.taskOf(whose.role); !found {
				continue
			}
		}
		earned, err := t.quickAfter(last, name, 0)
		if err != nil {
			return nil, err
		}
		if earned != nil {
			quick[name] = earned
		}
	}
	return quick, nil
}

// quickTask is the pass a task takes without its usual wait. The check for
// anything new since the last pass is not made: what that one left to do is why
// this one starts.
func (t Trigger) quickTask(name string, task config.RecurringTask, quick *quickStart, away bool) passDue {
	if away {
		return passDue{}
	}
	return passDue{
		start: maystart.Pass(maystart.RecurringPass, task.Role).Due(scheduleSource(name), quick.due.UTC().Format(time.RFC3339Nano)),
		claim: func(ctx context.Context) (claimedFiring, bool, error) {
			claimed, err := t.Claims.Summon(ctx, name, t.now())
			if err != nil {
				return claimedFiring{}, false, fmt.Errorf("claim the firing of the recurring task %s: %w", name, err)
			}
			return claimedFiring{take: func(ctx context.Context) Fired {
				return t.runTask(ctx, name, task, claimed, quick.due, quick)
			}}, true, nil
		},
	}
}

// lastPassSection opens a pass with what the role's last one came to: why it
// ended, whether it left more to do, what was carried out for it, and where its
// last reply is. The reply itself is given by the conversation, which keeps the
// whole of it (chat's renderPassStart). It is empty where there was no pass.
func (t Trigger) lastPassSection(role domain.AgentRole, agent string, quick *quickStart) (string, error) {
	latest, err := t.latestPasses()
	if err != nil {
		return "", err
	}
	last, found := latest[passConversation{role, agent}]
	if !found {
		return "", nil
	}
	lines := []string{"# Your last pass", ""}
	if quick != nil {
		lines = append(lines, fmt.Sprintf("This pass started without the usual wait because %s.", quick.Reason.Describe()), "")
	}
	ended := ""
	if last.Ended != "" {
		ended = fmt.Sprintf(" It ended because %s.", last.Ended.Describe())
	}
	lines = append(lines, fmt.Sprintf("It ran from %s to %s and took %d turn(s).%s", runstate.LocalStamp(last.StartedAt), runstate.LocalStamp(last.EndedAt), last.Turns, ended))
	if last.Result != nil && last.Result.Status == sweep.StatusMore {
		lines = append(lines, "It left more to do: carry on with that first.")
	}
	if carried := last.CarriedOut(); len(carried) > 0 {
		lines = append(lines, "", "What was carried out for it, which is done and is not to be done again:")
		for _, line := range carried {
			lines = append(lines, "- "+line)
		}
	} else {
		lines = append(lines, "", "Nothing was recorded as carried out for it.")
	}
	lines = append(lines, "", `Its last reply is given above, under "What your previous recurring turn said".`)
	return strings.Join(lines, "\n"), nil
}
