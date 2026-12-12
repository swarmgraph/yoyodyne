package epicwake

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// An item named first for the development manager is not handed to the Lead
// Product Manager
// when the development manager's passes leave it: in a factory where nothing
// else happens, it wakes her pass after Gather and once more an hour after it,
// and then goes on status as a problem still named as hers, with no pass after.
func TestAStepOnlyItsRoleCanTakeGoesToStatusNamingThatRole(t *testing.T) {
	t.Parallel()
	for _, key := range []string{PassFirstEvent + "yoyodyne-one.1:development-manager:x"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()
			now := start
			store, err := Open(t.TempDir(), "yoyodyne", func() time.Time { return now })
			must(t, err)
			events := []Event{owed(key, domain.RoleDevelopmentManager, one)}
			var started []time.Time
			for ; now.Before(start.Add(12 * time.Hour)); now = now.Add(time.Minute) {
				due, err := store.Owed(events)
				must(t, err)
				for role, owes := range due {
					if role != domain.RoleDevelopmentManager {
						t.Fatalf("a pass of the %s was owed at %v; want only the development manager's", role.Title(), now)
					}
					pass := "pass-" + now.Format("150405")
					must(t, store.Woken(role, pass, owes.Events))
					must(t, store.EndedWith(pass, Ended{Turns: 1, Known: true}))
					started = append(started, now)
				}
			}
			if len(started) != PassesBeforeMoving || !started[0].Equal(start.Add(Gather)) || !started[1].Equal(started[0].Add(Again)) {
				t.Fatalf("passes started at %v; want %d, the first %v after the step was seen and the next %v after it", started, PassesBeforeMoving, Gather, Again)
			}
			record, err := Read(store.stateRoot, "yoyodyne")
			must(t, err)
			raised := record.Raised()
			if len(raised) != 1 || raised[0].Role != domain.RoleDevelopmentManager || raised[0].From != "" {
				t.Fatalf("raised = %+v; want the step on status as the development manager's, never moved up", raised)
			}
			if _, err := store.SendBack("yoyodyne-one", "try again", SentByOperator, func(domain.AgentRole) bool { return true }); err == nil {
				t.Fatal("a step that never moved up was sent back; want it refused, because there is no role to send it back to")
			}
		})
	}
}

// An ordinary step of the development manager, and a revision held for her,
// still move up to the Lead Product Manager after her passes leave them.
func TestAnOrdinaryStepAndAHeldRevisionStillMoveUp(t *testing.T) {
	t.Parallel()
	if (Event{Key: "step:x"}).OwnRoleOnly() || !(Event{Key: PassFirstEvent + "x"}).OwnRoleOnly() || (Event{Key: HeldForDevelopmentManagerEvent + "x"}).OwnRoleOnly() {
		t.Fatal("OwnRoleOnly does not tell an item named first from the other steps")
	}
	for _, key := range []string{"step:x", HeldForDevelopmentManagerEvent + "chat-1/document-2.1"} {
		kept := Kept{Event: owed(key, domain.RoleDevelopmentManager, one)}
		kept.moveUp(start)
		if kept.Role != domain.RoleProductManager || kept.From != domain.RoleDevelopmentManager || kept.Raised != nil {
			t.Fatalf("kept = %+v; want it moved up to the Lead Product Manager", kept)
		}
	}
}
