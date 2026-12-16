package readmodel

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// raiseEveryStep takes every step event an open epic owes now through the wake
// record until the Lead Product Manager's passes have run out on each, as the
// scheduler's pulls would, and returns the moment it stopped.
func raiseEveryStep(t *testing.T, root string, owed []epicwake.Event) time.Time {
	t.Helper()
	now := moment
	store, err := epicwake.Open(root, "yoyodyne", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	for range 40 {
		due, err := store.Owed(owed)
		if err != nil {
			t.Fatal(err)
		}
		for role, owes := range due {
			if err := store.Woken(role, "pass-"+string(role)+"-"+now.String(), owes.Events); err != nil {
				t.Fatal(err)
			}
		}
		now = now.Add(epicwake.Gather)
	}
	return now
}

// stepEvents is the events of steps the open epics owe a role, as the pull works
// them out from a standing.
func stepEvents(standing Standing) []epicwake.Event {
	var steps []epicwake.Event
	for _, event := range EpicWakeEvents(standing.Epics, standing.Epics.record, standing.Epics.view, nil, nil) {
		if strings.HasPrefix(event.Key, "step:") {
			steps = append(steps, event)
		}
	}
	return steps
}

// A member that waits on a step its role was woken for until the passes ran out
// is a problem: the step's line, the line under the free slots, the needs line
// and the problems list all say so, naming the member, the role, the step and
// since when, and the free slots are no longer said as expected.
func TestAStepNoPassWillTakeMakesTheFreeSlotsAProblem(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	before := ReadStanding(context.Background(), sources)
	if before.Epics == nil || before.Epics.Mode != epicscope.ModeEpic {
		t.Fatalf("Epics = %+v, want epic mode on", before.Epics)
	}
	owed := []epicwake.Event{{Key: "unrelated", Role: domain.RoleDevelopmentManager, Says: "not a step"}}
	var waited EpicWait
	for _, open := range before.Epics.Open {
		for _, wait := range open.Waits {
			if _, owes := wakesRole(wait.Owner); owes && waited.Says == "" {
				waited = wait
			}
		}
	}
	steps := stepEvents(before)
	if len(steps) == 0 || waited.Says == "" {
		t.Fatalf("the fixture owes no role a step; waits = %+v", before.Epics.Open)
	}
	if before.EmptySlotsForEpics != nil && before.EmptySlotsForEpics.NotTaken != 0 {
		t.Fatalf("before any pass, EmptySlotsForEpics = %+v, want nothing not taken", before.EmptySlotsForEpics)
	}
	raiseEveryStep(t, root, append(owed, steps...))

	standing := ReadStanding(context.Background(), sources)
	notTaken := standing.Epics.stepsNotTaken()
	if len(notTaken) != len(steps) {
		t.Fatalf("steps not taken = %+v, want one for each of the %d steps owed", notTaken, len(steps))
	}
	step := notTaken[0]
	if step.Role != domain.RoleProductManager || step.Passes != epicwake.PassesBeforeMoving || step.Raised.IsZero() || step.Since.IsZero() || step.Said != step.Line() {
		t.Fatalf("step = %+v, want the Lead Product Manager's, raised after her passes", step)
	}

	// The needs line and the problems list carry it, as a stalled problem of the
	// role the step is with.
	var entry *Attention
	for index := range standing.NeedsHuman {
		if standing.NeedsHuman[index].Kind == AttentionEpicStepNotTaken {
			entry = &standing.NeedsHuman[index]
			break
		}
	}
	if entry == nil || entry.Mover != MoverProductManager {
		t.Fatalf("NeedsHuman = %+v, want the step as the Lead Product Manager's", standing.NeedsHuman)
	}
	stalled := false
	for _, problem := range standing.Problems {
		stalled = stalled || (problem.Kind == ProblemStalled && problem.Entry.Kind == AttentionEpicStepNotTaken && problem.Since != nil)
	}
	if !stalled {
		t.Fatalf("Problems = %+v, want the step among the stalled problems with since when", standing.Problems)
	}
	what := entry.What()
	for _, want := range []string{step.member(), "the epic " + step.Epic, "waits on the " + domain.RoleProductManager.Title(),
		"did not take: " + singleLine(step.Step, maxEpicReasonBytes), "since " + localMoment(step.Since), "2 passes", "this is a problem"} {
		if !strings.Contains(what, want) {
			t.Fatalf("What() = %q, want it to say %q", what, want)
		}
	}
	rendered := standing.Render()
	if !strings.Contains(rendered, "Waiting on the "+domain.RoleProductManager.Title()) {
		t.Fatalf("Render() does not list the step under its role:\n%s", rendered)
	}

	// Where the slots stand free over the epics, the line says it is a problem.
	if slots := standing.EmptySlotsForEpics; slots != nil {
		if slots.NotTaken == 0 || strings.Contains(slots.Says(), "not a problem") || !strings.Contains(slots.Says(), "This is a problem") {
			t.Fatalf("Says() = %q, want the free slots said as a problem", slots.Says())
		}
		if !strings.Contains(standing.renderRunning(), step.Line()) {
			t.Fatalf("renderRunning() does not name the step not taken:\n%s", standing.renderRunning())
		}
	}
}

// The line under the free slots says them as a problem where one wait is a step
// no pass will take, and names that step with its role and since when; with
// none, it says what it always said.
func TestTheFreeSlotsLineSaysAStepNotTakenIsAProblem(t *testing.T) {
	t.Parallel()
	since, raised := moment.Add(-14*time.Hour), moment.Add(-12*time.Hour)
	untaken := &EpicStepNotTaken{Key: "step:k", Epic: "yoyodyne-fh", WorkItemID: "yoyodyne-fh.3", Role: domain.RoleProductManager,
		Step: "closed without its change having landed", Passes: 2, Since: since, Raised: raised}
	waits := []EpicWait{
		{WorkItemID: "yoyodyne-fh.3", Owner: MoverProductManager, Says: "closed without its change having landed", NotTaken: untaken},
		{WorkItemID: "yoyodyne-fh.4", Owner: MoverForge, Says: "its pull request waits for GitHub's checks"},
	}
	standing := Standing{ObservedAt: moment, EmptySlots: outsideEpicsAccount(), Epics: epicModeWith(OpenEpic{
		WorkItemID: "yoyodyne-fh", Waiting: 2, EpicStanding: EpicStanding{Waits: waits},
	})}
	standing.settleEmptySlotsForEpics(2, false)
	slots := standing.EmptySlotsForEpics
	if slots == nil || slots.NotTaken != 1 {
		t.Fatalf("EmptySlotsForEpics = %+v, want one step not taken counted", slots)
	}
	said := slots.Says()
	if strings.Contains(said, "This is not a problem") ||
		!strings.Contains(said, "This is a problem: 1 step a member waits on was not taken by the role woken for it, and no pass starts for it again; the members wait on:") {
		t.Fatalf("Says() = %q", said)
	}
	rendered := standing.renderRunning()
	for _, want := range []string{
		"in yoyodyne-fh, waiting on the " + domain.RoleProductManager.Title() + ": yoyodyne-fh.3: closed without its change having landed. It has waited on the " +
			domain.RoleProductManager.Title() + " since " + localMoment(since) + ", 2 passes of the " + domain.RoleProductManager.Title() +
			" ended without taking it, and no pass has started for it since " + localMoment(raised) + ", so this is a problem\n",
		"in yoyodyne-fh, waiting on the forge: yoyodyne-fh.4: its pull request waits for GitHub's checks\n",
	} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("renderRunning() = %q, want it to contain %q", rendered, want)
		}
	}

	// Taken, the same reading says what it said before.
	waits[0].NotTaken = nil
	again := Standing{ObservedAt: moment, EmptySlots: outsideEpicsAccount(), Epics: epicModeWith(OpenEpic{
		WorkItemID: "yoyodyne-fh", Waiting: 2, EpicStanding: EpicStanding{Waits: waits},
	})}
	again.settleEmptySlotsForEpics(2, false)
	if said := again.EmptySlotsForEpics.Says(); !strings.Contains(said, "This is not a problem") {
		t.Fatalf("Says() = %q, want the ordinary line with nothing not taken", said)
	}
}

// Work that moved up and was not taken names the command that gives it back.
func TestAStepNotTakenThatMovedUpNamesTheCommandThatSendsItBack(t *testing.T) {
	t.Parallel()
	entry := epicStepNotTakenAttention(EpicStepNotTaken{Key: "step:k", Epic: "yoyodyne-fh", WorkItemID: "yoyodyne-fh.3",
		Role: domain.RoleProductManager, From: domain.RoleArchitect, Step: "write the part description", Passes: 2,
		Since: moment.Add(-3 * time.Hour), Raised: moment.Add(-time.Hour), SendBack: "yoyodyne-fh.3"})
	if entry.Mover != MoverProductManager || entry.Ownership.Remedy == "" {
		t.Fatalf("entry = %+v, want the Lead Product Manager's with a remedy", entry)
	}
	if whose := entry.Whose(); !strings.Contains(whose, "`yoyo epic send-back yoyodyne-fh.3 --reason <why>` gives it back to the "+domain.RoleArchitect.Title()) {
		t.Fatalf("Whose() = %q", whose)
	}
}
