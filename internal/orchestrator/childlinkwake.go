package orchestrator

// Waking a parent document's owner for a link to a child it has been missing
// for a day (docs/designs/missing-child-links-reach-their-owner.md, decision 3).
//
// What waits is read from the open follow-ups childlinks.go writes: one is due
// once it is past its first deadline and no pass its owner was woken for it has
// completed in the last ChildLinkWakeEvery. That pass is recorded on the
// follow-up itself (followup.FollowUp.OwnerWokenAt), so a restart loses nothing.
//
// The wake is delivered as the one for a landed design is
// (designlandingwake.go): a firing of the owner's own recurring task, in place
// of that task's own firing, carrying its prompt, and started by the path of a
// prompted pass, which epic mode lets start. A pass that did not complete
// records nothing, and the next is not taken sooner than the recurring minimum
// after the task last fired. The follow-up ends only by its check.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/sweep"
)

// ChildLinkWakeStore is the follow-ups the wake reads and marks. It is
// satisfied by *runstate.FollowUpStore.
type ChildLinkWakeStore interface {
	List() ([]followup.FollowUp, error)
	OwnerWoken(id string, at time.Time) (followup.FollowUp, error)
}

// ChildLinkWakeEvery is how long after a completed pass its owner is left
// before being woken for the same missing link again.
const ChildLinkWakeEvery = 24 * time.Hour

// maxLinkParentsListed bounds the parents one wake lists; the rest wait for the
// next.
const maxLinkParentsListed = 20

// childLinkWake is one owner's overdue links, as a firing of its task.
type childLinkWake struct {
	name    string
	task    config.RecurringTask
	due     time.Time
	parents []overdueParent
}

// overdueParent is one parent and the due follow-ups for its missing children.
type overdueParent struct {
	id    string
	due   time.Time
	links []followup.FollowUp
}

// childLinkDue is when a follow-up next wakes its owner: its first deadline, or
// ChildLinkWakeEvery after the last completed pass for it.
func childLinkDue(link followup.FollowUp) time.Time {
	if link.OwnerWokenAt != nil {
		if next := link.OwnerWokenAt.Add(ChildLinkWakeEvery); next.After(link.BackToOwnerAt) {
			return next
		}
	}
	return link.BackToOwnerAt
}

// childLinksOverdue is the wake each owner with an enabled recurring task is
// owed, at most maxLinkParentsListed parents each, the longest due first. It
// claims nothing. Follow-ups that could not be read are said in the error, and
// the rest are still answered.
func (t Trigger) childLinksOverdue() ([]childLinkWake, error) {
	if t.LinkFollowUps == nil {
		return nil, nil
	}
	now := t.now()
	var problems []error
	kept, err := t.LinkFollowUps.List()
	if err != nil {
		problems = append(problems, fmt.Errorf("read every follow-up for a parent missing a link to a child, so an owner may not be woken for one: %w", err))
	}
	owned := map[domain.AgentRole]map[string]*overdueParent{}
	for _, link := range kept {
		role := domain.AgentRole(link.Owner)
		due := childLinkDue(link)
		if link.State != followup.StateOpen || link.Check.Name != followup.CheckChildLinked || !role.Valid() || now.Before(due) {
			continue
		}
		if owned[role] == nil {
			owned[role] = map[string]*overdueParent{}
		}
		id := link.Check.Arguments[followup.ArgParent]
		parent := owned[role][id]
		if parent == nil {
			parent = &overdueParent{id: id, due: due}
			owned[role][id] = parent
		}
		if due.Before(parent.due) {
			parent.due = due
		}
		parent.links = append(parent.links, link)
	}
	var wakes []childLinkWake
	for _, role := range domain.Roles() {
		if len(owned[role]) == 0 {
			continue
		}
		name, task, found := t.taskOf(role)
		if !found {
			continue
		}
		last, fired, err := t.Claims.Find(name)
		if err != nil {
			problems = append(problems, fmt.Errorf("read when the recurring task %s last fired, so the %s is not woken for a missing link until it can be: %w", name, role.Title(), err))
			continue
		}
		if fired && now.Before(last.FiredAt.Add(config.MinRecurringInterval)) {
			continue
		}
		wake := childLinkWake{name: name, task: task}
		for _, parent := range owned[role] {
			wake.parents = append(wake.parents, *parent)
		}
		sort.Slice(wake.parents, func(i, j int) bool {
			a, b := wake.parents[i], wake.parents[j]
			if !a.due.Equal(b.due) {
				return a.due.Before(b.due)
			}
			return a.id < b.id
		})
		wake.parents = wake.parents[:min(len(wake.parents), maxLinkParentsListed)]
		wake.due = wake.parents[0].due
		wakes = append(wakes, wake)
	}
	return wakes, errors.Join(problems...)
}

// childLinkCandidate is the wake as a firing the pull may claim.
func (t Trigger) childLinkCandidate(wake childLinkWake) candidate {
	return candidate{
		name: wake.name, role: wake.task.Role, conversation: roleConversationKey(wake.task.Role), kind: firingTask,
		due: wake.due, known: true,
		find: func(context.Context) (passDue, error) {
			return passDue{
				start: maystart.Pass(maystart.PromptedPass, wake.task.Role).Due("child-links", wake.parents[0].links[0].ID),
				claim: func(ctx context.Context) (claimedFiring, bool, error) {
					return t.wakeForChildLinks(ctx, wake)
				},
			}, nil
		},
	}
}

// wakeForChildLinks claims a firing of the owner's task for its overdue links,
// and records on each once the pass completed that its owner was woken for it.
func (t Trigger) wakeForChildLinks(ctx context.Context, wake childLinkWake) (claimedFiring, bool, error) {
	now := t.now()
	claimed, err := t.Claims.Summon(ctx, wake.name, now)
	if err != nil {
		return claimedFiring{}, false, fmt.Errorf("claim the firing of the recurring task %s for a parent missing a link to a child: %w", wake.name, err)
	}
	parents := make([]string, 0, len(wake.parents))
	for _, parent := range wake.parents {
		parents = append(parents, parent.id)
	}
	return claimedFiring{take: func(ctx context.Context) Fired {
		return t.run(ctx, firing{
			name:     wake.name,
			pass:     passName(claimed),
			task:     wake.task,
			trigger:  runstate.PassTriggerSummons,
			message:  childLinkMessage(wake, t.readMissingLinks(ctx, wake), now),
			summoned: boundedProblem([]string{"links to children missing for a day or more from " + strings.Join(parents, ", ")}),
			due:      wake.due,
			finish:   func(answered bool) string { return t.childLinksPut(wake, answered) },
		})
	}}, true, nil
}

// childLinksPut records on each link the pass listed that its owner's pass for
// it completed, and answers what could not be. A follow-up that ended while the
// pass ran owes nothing more.
func (t Trigger) childLinksPut(wake childLinkWake, answered bool) string {
	if !answered {
		return fmt.Sprintf("the pass did not complete, so the missing links it listed are not recorded as put to the %s, and the harness wakes that role for them again", wake.task.Role.Title())
	}
	at := t.now()
	var unmarked []string
	for _, parent := range wake.parents {
		for _, link := range parent.links {
			if _, err := t.LinkFollowUps.OwnerWoken(link.ID, at); err != nil && !errors.Is(err, followup.ErrNotOpen) {
				unmarked = append(unmarked, err.Error())
			}
		}
	}
	if len(unmarked) > 0 {
		return fmt.Sprintf("the missing links this pass listed could not all be recorded as put to the %s, so the harness wakes that role for those again: %s", wake.task.Role.Title(), strings.Join(unmarked, "; "))
	}
	return ""
}

// missingLinksRead is the links missing on each branch the follow-ups name, by
// branch, and why a branch could not be read.
type missingLinksRead struct {
	missing map[string][]doctree.MissingLink
	unread  map[string]error
}

// readMissingLinks reads the links missing now on each branch a wake's
// follow-ups name, for the children's titles and paths, which a follow-up does
// not hold. A branch that cannot be read stops nothing: its links are listed by
// document id.
func (t Trigger) readMissingLinks(ctx context.Context, wake childLinkWake) missingLinksRead {
	read := missingLinksRead{missing: map[string][]doctree.MissingLink{}, unread: map[string]error{}}
	for _, parent := range wake.parents {
		for _, link := range parent.links {
			branch := link.ReadFrom.Branch
			if _, done := read.missing[branch]; done || read.unread[branch] != nil {
				continue
			}
			missing, err := t.missingLinksOn(ctx, branch)
			if err != nil {
				read.unread[branch] = err
				continue
			}
			read.missing[branch] = missing
		}
	}
	return read
}

func (t Trigger) missingLinksOn(ctx context.Context, branch string) ([]doctree.MissingLink, error) {
	if t.LinkTree == nil {
		return nil, errors.New("the harness was started without a way to read the document tree")
	}
	commit, err := t.LinkTree.BranchCommit(ctx, branch)
	if err != nil {
		return nil, err
	}
	return t.LinkTree.MissingLinks(ctx, commit)
}

// childLinkMessage is what the harness says when it wakes an owner for missing
// links: why, each parent with the children it does not link to, what a
// revision that only adds the links may do, and the task's own prompt, because
// the pass stands in for the task's firing.
func childLinkMessage(wake childLinkWake, read missingLinksRead, now time.Time) string {
	lines := []string{
		fmt.Sprintf("The harness woke you because the document(s) below, which your role owns, have gone a day or more without a link down to one or more of their children, and only the owner of a parent writes that line. This pass is the firing of %q, taken now rather than at its schedule. Nobody is waiting at a terminal for this: what you produce is recorded and read later.", wake.name),
		"Your authority here is exactly the authority your role already holds — this turn grants you nothing extra.",
		"",
		"Parents, and the children each does not link to:",
	}
	for _, parent := range wake.parents {
		heading := "- " + parent.id
		var children []string
		for _, link := range parent.links {
			child, branch := link.Check.Arguments[followup.ArgChild], link.ReadFrom.Branch
			found := slices.IndexFunc(read.missing[branch], func(missing doctree.MissingLink) bool {
				return missing.Parent == parent.id && missing.Child == child
			})
			said := child
			switch {
			case found >= 0:
				missing := read.missing[branch][found]
				heading = "- " + parent.id + ", at " + missing.ParentPath
				said = missing.Child + ", at " + missing.ChildPath
				if title := strings.Join(strings.Fields(missing.ChildTitle), " "); title != "" {
					said = fmt.Sprintf("%s (%s, at %s)", title, missing.Child, missing.ChildPath)
				}
			case read.unread[branch] != nil:
				said += fmt.Sprintf(" (its title and path are not given, because the document tree on %s could not be read: %v)", branch, read.unread[branch])
			default:
				said += fmt.Sprintf(" (the document tree on %s does not show this link as missing now, so look at both documents before changing anything", branch)
				if link.LastResult != nil {
					said += "; when the harness last checked, " + link.LastResult.Says()
				}
				said += ")"
			}
			children = append(children, fmt.Sprintf("    - %s: missing since %s, %s", said, runstate.LocalStamp(link.CreatedAt), daysAndHours(now.Sub(link.CreatedAt))))
		}
		lines = append(lines, heading)
		lines = append(lines, children...)
	}
	lines = append(lines,
		"",
		"Revise each parent to add one line for each child listed, holding a link to the child's file and saying what the child covers. While only work on the epics the operator named may start, a revision that only adds those links is let through without naming an epic. One that changes anything else in the document is judged as every other write is, so keep other changes for a revision of their own. If a link is not owed, say why in your account.",
		"",
		strings.TrimSpace(wake.task.Prompt),
		"",
		sweep.Contract(),
	)
	return strings.Join(lines, "\n")
}

// daysAndHours says how long something has stood, in whole days and hours.
func daysAndHours(stood time.Duration) string {
	count := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit
		}
		return fmt.Sprintf("%d %ss", n, unit)
	}
	hours := int(stood / time.Hour)
	if days := hours / 24; days > 0 {
		if hours %= 24; hours == 0 {
			return count(days, "day")
		}
		return count(days, "day") + " and " + count(hours, "hour")
	}
	return count(hours, "hour")
}
