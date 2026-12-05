package readmodel

// Steps an open epic waits on that the role owing them was woken for until its
// passes ran out, and did not take.
//
// While epic mode is on, a role's pass starts only for an event of an open
// epic, and after the Lead Product Manager's passes leave one as it was, no
// pass starts for it again (internal/epicwake, Kept.Raised). A member waiting
// on such a step waits on nobody who will move: it is a problem, said as one
// on the step's own line, on the line saying why the free developer slots take
// nothing, and among the problems the operator reads first, owned by the role
// the step is with.

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// EpicStepNotTaken is one step an open epic waits on that the role it is with
// was woken for, whose passes ended without taking it, and for which no pass
// starts again.
type EpicStepNotTaken struct {
	// Key is the event's key in the record of epic events.
	Key string `json:"key"`
	// Epic is the open epic, and WorkItemID the member the step is about, or
	// the epic itself where the step is about the whole epic.
	Epic       string `json:"epic"`
	WorkItemID string `json:"work_item_id"`
	// Role is the role the step is with now, and From the role it moved up
	// from, where it did.
	Role domain.AgentRole `json:"role"`
	From domain.AgentRole `json:"from,omitempty"`
	// Step is what is owed, in the words the epic's own line says it.
	Step string `json:"step"`
	// Passes is how many passes of Role were started for it and ended without
	// taking it.
	Passes int `json:"passes"`
	// Since is when the step reached Role, and Raised when no pass started for
	// it any more.
	Since  time.Time `json:"since"`
	Raised time.Time `json:"raised"`
	// SendBack is the item `yoyo epic send-back` names to give it back to From,
	// and empty where it did not move up.
	SendBack string `json:"send_back,omitempty"`
	// Said is Line, carried for a surface that does not render it itself.
	Said string `json:"line"`
}

// member is the member the step is about, or the epic where it is about the
// whole epic.
func (n EpicStepNotTaken) member() string {
	if n.WorkItemID == "" {
		return n.Epic
	}
	return n.WorkItemID
}

// passesEnded is the passes that ended without taking the step, in words.
func (n EpicStepNotTaken) passesEnded() string {
	if n.Passes == 1 {
		return "1 pass"
	}
	return fmt.Sprintf("%d passes", n.Passes)
}

// Says is the step as the problems list and the needs line say it: the member,
// the epic, the role, the step owed, and since when.
func (n EpicStepNotTaken) Says() string {
	who := n.member() + ", a member of the epic " + n.Epic + ","
	if n.member() == n.Epic {
		who = "the epic " + n.Epic
	}
	return fmt.Sprintf("%s waits on the %s for a step it was woken for and did not take: %s. %s",
		who, n.Role.Title(), singleLine(n.Step, maxEpicReasonBytes), n.Line())
}

// Line is when the step reached the role, how many of its passes left it, and
// since when no pass starts for it, as the line under a free slot says it.
func (n EpicStepNotTaken) Line() string {
	return fmt.Sprintf("It has waited on the %s since %s, %s of the %s ended without taking it, and no pass has started for it since %s, so this is a problem",
		n.Role.Title(), localMoment(n.Since), n.passesEnded(), n.Role.Title(), localMoment(n.Raised))
}

// Whose is what the role does about it, opening with whose it is.
func (n EpicStepNotTaken) whose(mover Mover) string {
	says := mover.Possessive() + " — no pass of the " + n.Role.Title() + " starts for this again on its own, so the epic does not move until the step is taken; it is taken when the " +
		n.Role.Title() + " is asked for it in its conversation"
	if n.From != "" && n.SendBack != "" {
		says += fmt.Sprintf(", or `yoyo epic send-back %s --reason <why>` gives it back to the %s, which is woken for it again with its count of passes started over",
			n.SendBack, n.From.Title())
	}
	return says
}

// epicStepNotTakenAttention is the step as one entry, whose owner the
// ownership registry names from the role it is with.
func epicStepNotTakenAttention(step EpicStepNotTaken) Attention {
	return resolved(Attention{
		Kind:       AttentionEpicStepNotTaken,
		ID:         step.Key,
		WorkItemID: step.member(),
		EpicStep:   &step,
	})
}

// markStepsNotTaken puts on each wait of an open epic the event no pass will be
// started for again, where the wait is one, matched by the key the wait's
// event has. A raised event no wait of an open epic still owes is left to the
// epics' own problem line, because nothing here can tell it still stands.
func (e *Epics) markStepsNotTaken(raised []epicwake.Kept) {
	if !e.read || len(raised) == 0 {
		return
	}
	byKey := make(map[string]epicwake.Kept, len(raised))
	for _, event := range raised {
		if event.Raised != nil {
			byKey[event.Key] = event
		}
	}
	for index := range e.Open {
		open := &e.Open[index]
		epic, named := e.record.Named(open.WorkItemID)
		if !named || !epic.Open() {
			continue
		}
		naming := epicprogress.Of(epic)
		var waits []EpicWait
		for at, wait := range open.Waits {
			role, owes := wakesRole(wait.Owner)
			if !owes {
				continue
			}
			event, found := byKey[stepEventKey(naming, role, wait)]
			if !found {
				continue
			}
			if waits == nil {
				// The waits may be shared with another reading of the epic, so
				// they are copied before one is marked.
				waits = slices.Clone(open.Waits)
			}
			step := EpicStepNotTaken{
				Key: event.Key, Epic: open.WorkItemID, WorkItemID: wait.WorkItemID,
				Role: event.Role, From: event.From, Step: wait.Says, Passes: len(event.Woken),
				Since: event.Seen, Raised: *event.Raised,
			}
			if event.From != "" {
				step.SendBack = event.Item()
			}
			step.Said = step.Line()
			waits[at].NotTaken = &step
		}
		if waits != nil {
			open.Waits = waits
		}
	}
}

// stepsNotTaken is every step of an open epic no pass will be started for
// again, in the epics' order.
func (e *Epics) stepsNotTaken() []EpicStepNotTaken {
	if e == nil {
		return nil
	}
	var steps []EpicStepNotTaken
	for _, open := range e.Open {
		for _, wait := range open.Waits {
			if wait.NotTaken != nil {
				steps = append(steps, *wait.NotTaken)
			}
		}
	}
	return steps
}

// stepNotTakenAttention is each of them as an entry.
func (e *Epics) stepNotTakenAttention() []Attention {
	var entries []Attention
	for _, step := range e.stepsNotTaken() {
		entries = append(entries, epicStepNotTakenAttention(step))
	}
	return entries
}

// stepsNotTakenSays is how many steps were not taken, in words, for the line
// under the free developer slots.
func stepsNotTakenSays(count int) string {
	if count == 1 {
		return "1 step a member waits on was not taken by the role woken for it, and no pass starts for it again"
	}
	return fmt.Sprintf("%d steps the members wait on were not taken by the roles woken for them, and no pass starts for them again", count)
}

// notTakenLine is the wait's line with what makes it a problem after it.
func notTakenLine(said string, step *EpicStepNotTaken) string {
	if step == nil {
		return said
	}
	return strings.TrimRight(said, ".") + ". " + step.Line()
}
