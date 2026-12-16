package readmodel

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// askedMember is the fixture's member closed without its change landing, which
// waits on the Lead Product Manager.
const askedMember, askedEpic = "yoyodyne-ep.1", "yoyodyne-ep"

// replying is the Lead Product Manager's conversation, recording each reply at
// its moment.
func replying(t *testing.T, replies map[time.Time]string) loggedConversations {
	t.Helper()
	logged := loggedConversations{fakeConversations: fakeConversations{recorded: []runstate.Conversation{
		{ConversationID: "chat-1", Role: domain.RoleProductManager},
	}}}
	for at, text := range replies {
		payload, err := json.Marshal(map[string]string{"text": text})
		if err != nil {
			t.Fatal(err)
		}
		logged.events = append(logged.events, execution.Event{Type: execution.EventAgentMessage, Timestamp: at, Payload: payload})
	}
	return logged
}

// waitOn is the wait of the fixture's epic about the member.
func waitOn(t *testing.T, standing Standing, member string) (OpenEpic, EpicWait) {
	t.Helper()
	for _, open := range standing.Epics.Open {
		for _, wait := range open.Waits {
			if open.WorkItemID == askedEpic && wait.WorkItemID == member {
				return open, wait
			}
		}
	}
	t.Fatalf("no wait about %s: %+v", member, standing.Epics.Open)
	return OpenEpic{}, EpicWait{}
}

// A member whose step the Lead Product Manager answered, in a reply to a pass
// the harness started for it, by asking the operator to take it out of the
// epic waits on the operator: status names him, quotes the command and says
// when it was asked; the step is no longer a problem of hers, and no pass is
// started for it again.
func TestAStepAnsweredWithAnEpicCommandWaitsOnTheOperator(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	before := ReadStanding(context.Background(), sources)
	if _, wait := waitOn(t, before, askedMember); wait.Owner != MoverProductManager {
		t.Fatalf("before any answer, the wait is with %s, want the Lead Product Manager", wait.Owner)
	}
	passed := raiseEveryStep(t, root, stepEvents(before))

	command := `yoyo epic remove yoyodyne-ep yoyodyne-ep.1 --words "a check with nothing to land"`
	asked := passed.Add(time.Minute)
	sources.Conversations = replying(t, map[time.Time]string{
		asked: "**Keep the record should come out of the epic.**\n\nTo the operator's assistant: please run\n`" + command + "`.\nNothing here needs the operator himself.",
	})
	standing := ReadStanding(context.Background(), sources)

	open, wait := waitOn(t, standing, askedMember)
	if !wait.Owner.IsOperator() || wait.NotTaken != nil || wait.AskedOfOperator == nil {
		t.Fatalf("wait = %+v, want it the operator's, asked of him and not a step not taken", wait)
	}
	if got := wait.AskedOfOperator; got.Command != command || !got.AskedAt.Equal(asked) || got.Role != domain.RoleProductManager || got.Conversation != "chat-1" {
		t.Fatalf("AskedOfOperator = %+v, want the command, the moment and the conversation it was asked in", got)
	}
	for _, want := range []string{"waits on the operator", "`" + command + "`", "the " + domain.RoleProductManager.Title() + " asked for at " + localMoment(asked)} {
		if !strings.Contains(wait.Says, want) {
			t.Fatalf("Says = %q, want it to say %q", wait.Says, want)
		}
	}
	if !strings.Contains(standing.RenderEpics(), "Waiting on the operator: "+wait.Says) {
		t.Fatalf("Render() does not list the wait under the operator:\n%s", standing.RenderEpics())
	}
	// The epic still has a member running, so it is working; nothing about the
	// member is said as the Lead Product Manager's any more.
	if open.State != EpicWorking {
		t.Fatalf("State = %s, want working while a member runs", open.State)
	}
	for _, problem := range standing.Epics.Problems {
		if strings.Contains(problem, "passes of the Lead Product Manager ended without settling it") && strings.Contains(problem, askedMember) {
			t.Fatalf("Problems still call the answered step hers: %q", problem)
		}
	}
	for _, entry := range standing.NeedsHuman {
		if entry.Kind == AttentionEpicStepNotTaken && entry.WorkItemID == askedMember {
			t.Fatalf("NeedsHuman still lists the answered step as not taken: %+v", entry)
		}
	}
	for _, event := range stepEvents(standing) {
		if slicesHas(event.Items, askedMember) {
			t.Fatalf("an event still wakes a role for the answered step: %+v", event)
		}
	}
}

// A member whose role has not answered with a command stays with the role, as
// status always said it: a reply only copying the choices it was sent, one
// naming another member, and one recorded before any pass was started for the
// step are none of them an answer.
func TestAStepNotAnsweredWithAnEpicCommandStaysWithItsRole(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	before := ReadStanding(context.Background(), sources)
	passed := raiseEveryStep(t, root, stepEvents(before))
	sources.Conversations = replying(t, map[time.Time]string{
		passed.Add(time.Minute):     "It waits: admit it again, have it replaced, or ask the operator to take it out (yoyo epic remove yoyodyne-ep yoyodyne-ep.1 --words <text>).",
		passed.Add(2 * time.Minute): "Please run `yoyo epic add yoyodyne-ep yoyodyne-out` for the other item.",
		moment.Add(-time.Hour):      "Please run `yoyo epic remove yoyodyne-ep yoyodyne-ep.1 --words \"earlier\"`.",
	})
	standing := ReadStanding(context.Background(), sources)
	_, wait := waitOn(t, standing, askedMember)
	if wait.Owner != MoverProductManager || wait.AskedOfOperator != nil || wait.NotTaken == nil {
		t.Fatalf("wait = %+v, want it still the Lead Product Manager's, raised as a step not taken", wait)
	}
	if !strings.Contains(standing.RenderEpics(), "Waiting on the "+domain.RoleProductManager.Title()+": Keep the record") {
		t.Fatalf("Render() does not name the Lead Product Manager:\n%s", standing.RenderEpics())
	}
}

// A member whose role asked the operator to add it to an epic it is already in
// does not wait on him: the add is made, so the wait stays with the role and
// says what the member waits on. That holds whether the member was in the epic
// before the role asked, or was put back in by the operator after it asked.
func TestAnEpicAddAlreadyMadeDoesNotWaitOnTheOperator(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		addedAfter bool
	}{
		{name: "member before the ask"},
		{name: "added after the ask", addedAfter: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root, sources := epicFixture(t)
			before := ReadStanding(context.Background(), sources)
			_, owed := waitOn(t, before, askedMember)
			passed := raiseEveryStep(t, root, stepEvents(before))

			command := "yoyo epic add " + askedEpic + " " + askedMember
			asked := passed.Add(time.Minute)
			sources.Conversations = replying(t, map[time.Time]string{
				asked: "To the operator: please run `" + command + "`.",
			})
			if tc.addedAfter {
				operator := operatorOf(t, root)
				if _, err := operator.Remove(askedEpic, askedMember, "taken out to be put back", passed); err != nil {
					t.Fatal(err)
				}
				if _, err := operator.Add(askedEpic, askedMember, asked.Add(time.Minute)); err != nil {
					t.Fatal(err)
				}
			}
			standing := ReadStanding(context.Background(), sources)

			_, wait := waitOn(t, standing, askedMember)
			if wait.Owner != MoverProductManager || wait.AskedOfOperator != nil {
				t.Fatalf("wait = %+v, want it still the Lead Product Manager's and not asked of the operator", wait)
			}
			if wait.step != owed.step {
				t.Fatalf("wait step = %q, want the step the member owed before the ask, %q", wait.step, owed.step)
			}
			rendered := standing.RenderEpics()
			if strings.Contains(rendered, "`"+command+"`") {
				t.Fatalf("Render() still asks the operator for the add already made:\n%s", rendered)
			}
			if !strings.Contains(rendered, "Waiting on the "+domain.RoleProductManager.Title()+": Keep the record") {
				t.Fatalf("Render() does not say what the member waits on:\n%s", rendered)
			}
		})
	}
}

// A remove of a member the operator has already taken out leaves him nothing
// to run either.
func TestAlreadyDoneKnowsAnEpicRemoveAlreadyMade(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	if _, err := operatorOf(t, root).Remove(askedEpic, askedMember, "done with", moment); err != nil {
		t.Fatal(err)
	}
	standing := ReadStanding(context.Background(), sources)
	epics := &epicStandings{epicFacts: epicFacts{view: standing.Epics.view}}
	for _, epic := range standing.Epics.record.Epics {
		if epic.WorkItemID != askedEpic {
			continue
		}
		if !epics.alreadyDone(epic, "yoyo epic remove "+askedEpic+" "+askedMember+` --words "x"`, askedMember) {
			t.Fatal("a remove of a member already taken out is not known as made")
		}
		if epics.alreadyDone(epic, "yoyo epic remove "+askedEpic+" yoyodyne-ep.2", "yoyodyne-ep.2") {
			t.Fatal("a remove of a member still inside is known as made")
		}
		if !epics.alreadyDone(epic, "yoyo epic add "+askedEpic+" yoyodyne-ep.2", "yoyodyne-ep.2") {
			t.Fatal("an add of a member already inside is not known as made")
		}
		if epics.alreadyDone(epic, "yoyo epic add "+askedEpic+" "+askedMember, askedMember) {
			t.Fatal("an add of a member taken out is known as made")
		}
		return
	}
	t.Fatalf("no epic %s in the record", askedEpic)
}

// The free-slots line the dashboard shows says the wait in the read model's
// words, under the operator.
func TestTheFreeSlotsLineSaysAStepAskedOfTheOperator(t *testing.T) {
	t.Parallel()
	asked := EpicAskedOfOperator{Role: domain.RoleProductManager, Command: "yoyo epic remove yoyodyne-fh yoyodyne-fh.3 --words \"done\"", AskedAt: moment.Add(-4 * time.Hour), Conversation: "chat-1"}
	resolvedOwner := resolved(Attention{Kind: AttentionOperatorAction, OperatorAction: &OperatorAction{Needs: asked.Command, Reason: "own-hold"}}).Ownership.Owner
	wait := EpicWait{WorkItemID: "yoyodyne-fh.3", Owner: resolvedOwner, Says: asked.Says("yoyodyne-fh.3"), AskedOfOperator: &asked}
	standing := Standing{ObservedAt: moment, EmptySlots: outsideEpicsAccount(), Epics: epicModeWith(OpenEpic{
		WorkItemID: "yoyodyne-fh", Waiting: 1, EpicStanding: EpicStanding{State: EpicWaitsOnOperator, Waits: []EpicWait{wait}},
	})}
	standing.settleEmptySlotsForEpics(1, false)
	if slots := standing.EmptySlotsForEpics; slots == nil || slots.NotTaken != 0 || len(slots.Waits) != 1 || slots.Waits[0].Says != wait.Says {
		t.Fatalf("EmptySlotsForEpics = %+v, want the wait carried as the operator's", standing.EmptySlotsForEpics)
	}
	rendered := standing.renderRunning()
	if want := "in yoyodyne-fh, waiting on the operator: yoyodyne-fh.3: " + wait.Says; !strings.Contains(rendered, want) {
		t.Fatalf("renderRunning() = %q, want %q", rendered, want)
	}
}

func TestEpicCommandForFindsTheCommandNamingTheMember(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ text, want string }{
		{"please run `yoyo epic remove ep ep.1 --words \"why\"`.", `yoyo epic remove ep ep.1 --words "why"`},
		{"run yoyo epic add ep other ep.1.", "yoyo epic add ep other ep.1"},
		{"run `yoyo epic add ep other`", ""},
		{"run `yoyo epic add other ep.1`", ""},
		{"or yoyo epic remove ep ep.1 --words <text>", ""},
		{"`yoyo epic remove ep ep.12 --words \"x\"`", ""},
		{"the flag `yoyo epic remove ep --words ep.1`", ""},
	} {
		if got := epicCommandFor(tc.text, "ep", "ep.1"); got != tc.want {
			t.Errorf("epicCommandFor(%q) = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func slicesHas(items []string, item string) bool {
	for _, each := range items {
		if each == item {
			return true
		}
	}
	return false
}
