package readmodel

// Two steps of an open epic's items that nothing in where the epic stands
// names, and that only one role can take, so that while epic mode is on, when
// the clock starts no pass, they wake that role themselves (EpicWakeEvents):
//
//   - an item the Lead Product Manager named first for the development
//     manager's or the architect's next pass (beads.PassFirst). Naming it is her
//     deciding that role's step on it cannot wait, and the step is often on an
//     item some other role carries, so it is never in that role's own queue;
//   - a document revision held for the development manager after returned runs
//     (runstate.DocumentReturnsHold), which only she releases or declines, where
//     it names an item of an open epic and is not already the step a member
//     waits on (epicstate.go, heldRevisionWait), which wakes her as its own step.
//
// An item named first is owed only to its role: internal/epicwake puts it on
// status as that role's problem once its passes leave it, rather than moving it
// up to the Lead Product Manager, who put it to that role herself
// (epicwake.Event.OwnRoleOnly). A held revision moves up from the development
// manager as any of her steps does.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// namedFirstEvents is an event for each unfinished item of an open epic named
// first for a role an event can wake. The key carries when it was named, so
// naming it again after its passes left it is a new step with its count of
// passes started over. The event is settled when the request ends, which a pass
// that took the item does, or when the item closes.
func namedFirstEvents(items []beads.WorkItem, record epicscope.Record, view epicprogress.View) []epicwake.Event {
	var events []epicwake.Event
	for _, item := range items {
		for _, role := range beads.PassFirstRoles {
			named := item.FirstInPassOf(role)
			if named == nil || !slices.Contains(epicwake.Roles, role) {
				continue
			}
			holder, inside := holdingEpic(record, view, item.ID)
			if !inside {
				continue
			}
			title := ""
			if trimmed := singleLine(item.Title, maxCitedTitleBytes); trimmed != "" {
				title = " (" + trimmed + ")"
			}
			event := epicwake.Event{
				Key:  epicwake.PassFirstEvent + item.ID + ":" + string(role) + ":" + named.At.UTC().Format("20060102T150405.000000000Z"),
				Role: role, Namings: []epicprogress.Naming{epicprogress.Of(holder)},
				Says: fmt.Sprintf("epic %s: %s%s was %s. Take the %s's step on it, or say in your account why it cannot be taken",
					holder.WorkItemID, item.ID, title, named.Line(), role.Title()),
			}
			if item.ID != holder.WorkItemID {
				event.Items = []string{item.ID}
			}
			events = append(events, event)
		}
	}
	return events
}

// heldRevisionSteps is the reference of each held revision some open epic's
// member already waits on as the development manager's step.
func heldRevisionSteps(epics *Epics) map[string]bool {
	steps := map[string]bool{}
	for _, open := range epics.Open {
		for _, wait := range open.Waits {
			if reference, found := strings.CutPrefix(wait.step, heldRevisionStep); found {
				steps[reference] = true
			}
		}
	}
	return steps
}

// heldForDevelopmentManagerEvents is an event for the development manager for
// each revision held for her that answers, covers or names an item of an open
// epic, or the epic itself, and that no member waits on as her step already
// (stepped), so one revision is one event. It is settled when she releases or
// declines it, or when its writer replaces or withdraws it, because the
// revision is then no longer held.
func heldForDevelopmentManagerEvents(held []DocumentReturnsWait, record epicscope.Record, view epicprogress.View, stepped map[string]bool) []epicwake.Event {
	var events []epicwake.Event
	for _, wait := range held {
		if stepped[wait.Reference] {
			continue
		}
		var namings []epicprogress.Naming
		var epics, items []string
		for _, item := range wait.Items {
			holder, inside := holdingEpic(record, view, item)
			if !inside {
				continue
			}
			if naming := epicprogress.Of(holder); !slices.Contains(namings, naming) {
				namings = append(namings, naming)
				epics = append(epics, holder.WorkItemID)
			}
			if item != holder.WorkItemID && !slices.Contains(items, item) {
				items = append(items, item)
			}
		}
		if len(namings) == 0 {
			continue
		}
		about := "epic " + epics[0]
		if len(epics) > 1 {
			about = "epics " + strings.Join(epics, ", ")
		}
		events = append(events, epicwake.Event{
			Key:  epicwake.HeldForDevelopmentManagerEvent + wait.Reference,
			Role: domain.RoleDevelopmentManager, Namings: namings, Items: items,
			Says: fmt.Sprintf("%s: %s. Release it for one reviewed run or decline it with a reason, with \"held_document\" naming %s",
				about, wait.Says(), wait.Reference),
		})
	}
	return events
}
