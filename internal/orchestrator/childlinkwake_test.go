package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/doctree"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// linkWake is follow-ups written at childLinksAt through the real store, the
// two owners' recurring tasks, and a clock the test moves. Each task last fired
// as the follow-ups were written and runs weekly, so within the days a test
// covers whatever fires is fired by a link.
type linkWake struct {
	clock     *movingRecurringClock
	role      *wokenRole
	tree      *linkTree
	followUps *runstate.FollowUpStore
	trigger   Trigger
}

func newLinkWake(t *testing.T, decide StartDecision, missing ...doctree.MissingLink) linkWake {
	t.Helper()
	tree := &linkTree{head: "c1", missing: map[string][]doctree.MissingLink{"c1": missing}}
	links, store := newChildLinks(t, tree)
	if written, err := links.Landed(context.Background(), followup.BranchReading{Branch: "main", Commit: "c1"}); err != nil || len(written.Written) != len(missing) {
		t.Fatalf("Landed() = %+v, %v, want %d follow-ups", written, err, len(missing))
	}
	sweeps := sweepStore(t)
	tasks := map[string]config.RecurringTask{}
	for name, role := range map[string]domain.AgentRole{"architect-pass": domain.RoleArchitect, "product-pass": domain.RoleProductManager} {
		tasks[name] = config.RecurringTask{Role: role, Every: config.Duration(7 * 24 * time.Hour), Enabled: true, Prompt: "the prompt of " + name, MaxTurns: 1}
		if _, err := sweeps.Claim(context.Background(), name, time.Hour, childLinksAt); err != nil {
			t.Fatal(err)
		}
		if _, err := sweeps.Settle(context.Background(), name, ""); err != nil {
			t.Fatal(err)
		}
	}
	clock := &movingRecurringClock{now: childLinksAt}
	role := &wokenRole{}
	for range 10 {
		role.answers = append(role.answers, scriptedTurn{result: complete("added the links")})
	}
	return linkWake{clock: clock, role: role, tree: tree, followUps: store,
		trigger: Trigger{Tasks: tasks, Claims: sweeps, Reports: sweeps, Roles: role, Clock: clock,
			LinkFollowUps: store, LinkTree: tree, MayStart: decide}}
}

// at makes one pull at a time after the follow-ups were written, and answers
// the tasks fired.
func (w linkWake) at(t *testing.T, after time.Duration) []string {
	t.Helper()
	w.clock.now = childLinksAt.Add(after)
	swept, err := w.trigger.Fire(context.Background())
	if err != nil {
		t.Fatalf("Fire() at +%s error = %v", after, err)
	}
	var fired []string
	for _, one := range swept.Fired {
		fired = append(fired, one.Task)
	}
	return fired
}

func (w linkWake) lastMessage(t *testing.T) string {
	t.Helper()
	if len(w.role.messages) == 0 {
		t.Fatal("no role was asked anything")
	}
	return w.role.messages[len(w.role.messages)-1]
}

func titled(link doctree.MissingLink, title string) doctree.MissingLink {
	link.ChildTitle = title
	return link
}

// A link wakes its parent's owner a day after its follow-up was written and not
// before, with epic mode off and on, naming the child, how long the link has
// been missing and what a links-only revision may do; and after a pass that
// completed, not again within 24 hours of it.
func TestALinkMissingForADayWakesTheParentsOwner(t *testing.T) {
	t.Parallel()
	for name, decide := range map[string]StartDecision{"epic mode off": nil, "epic mode on": epicModeOn(t)} {
		t.Run(name, func(t *testing.T) {
			if decide != nil && decide(maystart.Pass(maystart.RecurringPass, domain.RoleArchitect)).MayStart() {
				t.Fatal("epic mode lets her scheduled pass start, so this proves nothing about the wake")
			}
			w := newLinkWake(t, decide, titled(designMissesChild, "A parent's missing links"))
			if fired := w.at(t, 24*time.Hour-time.Minute); len(fired) != 0 {
				t.Fatalf("fired %v before the day was out", fired)
			}
			if fired := w.at(t, 27*time.Hour); len(fired) != 1 || fired[0] != "architect-pass" {
				t.Fatalf("fired %v, want the architect's task", fired)
			}
			message := w.lastMessage(t)
			for _, want := range []string{
				"- document-tree-for-every-project, at docs/designs/document-tree-for-every-project.md\n",
				"    - A parent's missing links (missing-child-links-reach-their-owner, at docs/designs/missing-child-links-reach-their-owner.md): missing since " +
					runstate.LocalStamp(childLinksAt) + ", 1 day and 3 hours\n",
				"a revision that only adds those links is let through",
				"the prompt of architect-pass",
			} {
				if !strings.Contains(message, want) {
					t.Errorf("the wake is missing %q:\n%s", want, message)
				}
			}
			for _, after := range []time.Duration{28 * time.Hour, 51*time.Hour - time.Minute} {
				if fired := w.at(t, after); len(fired) != 0 {
					t.Fatalf("fired %v at +%s, within 24 hours of a completed pass", fired, after)
				}
			}
			if fired := w.at(t, 51*time.Hour); len(fired) != 1 {
				t.Fatalf("fired %v 24 hours after the completed pass, want the owner woken again", fired)
			}
		})
	}
}

// A link the brief or a goals document is missing wakes the Lead Product
// Manager, and each owner is told only of its own.
func TestALinkTheBriefOrAGoalsDocumentMissesWakesTheLeadProductManager(t *testing.T) {
	t.Parallel()
	goals := doctree.MissingLink{Parent: "v1-goals", ParentKind: "goals", ParentPath: "docs/product/goals/v1-goals.md", Child: "more-goals", ChildPath: "docs/product/goals/more-goals.md"}
	for _, link := range []doctree.MissingLink{briefMissesChild, goals} {
		w := newLinkWake(t, epicModeOn(t), link)
		if fired := w.at(t, 25*time.Hour); len(fired) != 1 || fired[0] != "product-pass" || !strings.Contains(w.lastMessage(t), link.ChildPath) {
			t.Fatalf("fired %v for a link %s misses, want the Lead Product Manager's task naming the child", fired, link.Parent)
		}
	}
	both := newLinkWake(t, nil, briefMissesChild, designMissesChild)
	// Fire takes one firing a pull, so the second owner's goes at the next.
	if fired := append(both.at(t, 25*time.Hour), both.at(t, 25*time.Hour+time.Minute)...); len(fired) != 2 || fired[0] == fired[1] {
		t.Fatalf("fired %v, want both owners woken", fired)
	}
	for _, message := range both.role.messages {
		if strings.Contains(message, briefMissesChild.ChildPath) == strings.Contains(message, designMissesChild.ChildPath) {
			t.Errorf("a wake does not name exactly its own owner's child:\n%s", message)
		}
	}
}

// A pass that did not complete leaves the link due, and the next comes no
// sooner than the recurring minimum after it.
func TestALinkWhosePassDidNotCompleteWakesItsOwnerAgain(t *testing.T) {
	t.Parallel()
	w := newLinkWake(t, nil, designMissesChild)
	w.role.answers[0] = scriptedTurn{err: errors.New("the provider refused")}
	w.at(t, 25*time.Hour)
	if len(w.role.messages) != 1 || kept(t, w.followUps)[0].OwnerWokenAt != nil {
		t.Fatalf("asked %d time(s), follow-up %+v; want one pass and nothing recorded for it", len(w.role.messages), kept(t, w.followUps)[0])
	}
	if fired := w.at(t, 25*time.Hour+config.MinRecurringInterval-time.Second); len(fired) != 0 || len(w.role.messages) != 1 {
		t.Fatalf("fired %v within the recurring minimum", fired)
	}
	if fired := w.at(t, 25*time.Hour+config.MinRecurringInterval); len(fired) != 1 || len(w.role.messages) != 2 {
		t.Fatalf("fired %v, want the owner woken again after the recurring minimum", fired)
	}
}

// One firing lists at most twenty parents, each with all its due children, and
// the next lists the rest.
func TestAWakeListsTwentyParentsAndLeavesTheRest(t *testing.T) {
	t.Parallel()
	var missing []doctree.MissingLink
	for i := range maxLinkParentsListed + 2 {
		for _, child := range []string{"a", "b"} {
			parent, id := fmt.Sprintf("parent-%02d", i), fmt.Sprintf("child-%02d-%s", i, child)
			missing = append(missing, doctree.MissingLink{Parent: parent, ParentKind: "design", ParentPath: "docs/designs/" + parent + ".md", Child: id, ChildPath: "docs/designs/" + id + ".md"})
		}
	}
	w := newLinkWake(t, nil, missing...)
	listed := map[string]int{}
	for pass, want := range []int{maxLinkParentsListed, 2} {
		if fired := w.at(t, 25*time.Hour+time.Duration(pass)*config.MinRecurringInterval); len(fired) != 1 {
			t.Fatalf("pull %d fired %v, want one pass", pass, fired)
		}
		message, parents := w.lastMessage(t), 0
		for i := range maxLinkParentsListed + 2 {
			if strings.Contains(message, fmt.Sprintf("\n- parent-%02d,", i)) {
				parents++
			}
		}
		if parents != want {
			t.Fatalf("pass %d listed %d parents, want %d", pass, parents, want)
		}
		for _, link := range missing {
			listed[link.Child] += strings.Count(message, "("+link.Child) + strings.Count(message, "- "+link.Child+",")
		}
	}
	for _, link := range missing {
		if listed[link.Child] != 1 {
			t.Errorf("%s was listed %d times over the two passes, want once", link.Child, listed[link.Child])
		}
	}
	if fired := w.at(t, 26*time.Hour); len(fired) != 0 {
		t.Fatalf("fired %v once every parent was listed", fired)
	}
}

// A tree that cannot be read still wakes the owner, by document id; a link the
// tree no longer shows is said to be so; and a follow-up that has ended, or an
// owner with no recurring task, wakes nobody.
func TestAWakeSaysWhatItCouldNotReadAndAnEndedLinkWakesNobody(t *testing.T) {
	t.Parallel()
	unread := newLinkWake(t, nil, designMissesChild)
	unread.trigger.LinkTree = nil
	unread.at(t, 25*time.Hour)
	if message := unread.lastMessage(t); !strings.Contains(message, "    - "+designMissesChild.Child+" (its title and path are not given, because the document tree on main could not be read") {
		t.Errorf("the wake does not say the tree could not be read:\n%s", message)
	}

	added := newLinkWake(t, nil, designMissesChild)
	added.tree.missing = map[string][]doctree.MissingLink{}
	added.at(t, 25*time.Hour)
	if message := added.lastMessage(t); !strings.Contains(message, "does not show this link as missing now") {
		t.Errorf("the wake does not say the link is no longer shown missing:\n%s", message)
	}

	ended := newLinkWake(t, nil, designMissesChild)
	if _, err := ended.followUps.Close(kept(t, ended.followUps)[0].ID, followup.ClosedByOwner, "not needed", childLinksAt); err != nil {
		t.Fatal(err)
	}
	if fired := ended.at(t, 25*time.Hour); len(fired) != 0 {
		t.Errorf("fired %v for a follow-up its owner closed", fired)
	}

	untasked := newLinkWake(t, nil, designMissesChild)
	untasked.trigger.Tasks = maps.Clone(untasked.trigger.Tasks)
	delete(untasked.trigger.Tasks, "architect-pass")
	if fired := untasked.at(t, 25*time.Hour); len(fired) != 0 {
		t.Errorf("fired %v where the owner has no recurring task", fired)
	}
}
