package readmodel

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// askedMember is the fixture's member closed without its change landing, which
// waits on the Lead Product Manager.
const askedMember, askedEpic = "yoyodyne-ep.1", "yoyodyne-ep"

// asking is a report a role filed asking the operator to run command about
// epic, numbered so each has its own identifier.
func asking(number int, role domain.AgentRole, epic, command string, at time.Time) report.Report {
	return report.Report{
		SchemaVersion: report.SchemaVersion, ID: fmt.Sprintf("report-%032x", number), Role: role, RunID: "chat-1",
		ProductID: "yoyodyne", RepositoryID: "yoyodyne", Severity: report.SeverityNote,
		Message: "only the operator can take this step", Epic: epic, EpicCommand: command, RecordedAt: at,
	}
}

// handledBy is the Lead Product Manager's handling of a report.
func handledBy(id string, at time.Time) report.Handling {
	return report.Handling{SchemaVersion: report.HandlingSchemaVersion, ReportID: id, Role: domain.RoleProductManager,
		RunID: "chat-1", ProductID: "yoyodyne", RepositoryID: "yoyodyne", Reason: "the operator answered otherwise", RecordedAt: at}
}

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

// stillTheRoles fails unless the member's wait is still the Lead Product
// Manager's, raised as a step not taken, and says what it waits on.
func stillTheRoles(t *testing.T, standing Standing) {
	t.Helper()
	_, wait := waitOn(t, standing, askedMember)
	if wait.Owner != MoverProductManager || wait.AskedOfOperator != nil || wait.NotTaken == nil {
		t.Fatalf("wait = %+v, want it still the Lead Product Manager's, raised as a step not taken", wait)
	}
	if !strings.Contains(standing.RenderEpics(), "Waiting on the "+domain.RoleProductManager.Title()+": Keep the record") {
		t.Fatalf("Render() does not name the Lead Product Manager:\n%s", standing.RenderEpics())
	}
}

// A member whose step the Lead Product Manager answered by filing a report
// asking the operator to take it out of the epic waits on the operator: status
// names him, quotes the command and says when it was asked and in which
// report; the step is no longer a problem of hers, and no pass is started for
// it again.
func TestAStepAnsweredWithAFiledEpicCommandWaitsOnTheOperator(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	before := ReadStanding(context.Background(), sources)
	if _, wait := waitOn(t, before, askedMember); wait.Owner != MoverProductManager {
		t.Fatalf("before any report, the wait is with %s, want the Lead Product Manager", wait.Owner)
	}
	passed := raiseEveryStep(t, root, stepEvents(before))

	command := `yoyo epic remove yoyodyne-ep yoyodyne-ep.1 --words "a check with nothing to land"`
	asked := passed.Add(time.Minute)
	filed := asking(1, domain.RoleProductManager, askedEpic, command, asked)
	sources.Reports = fakeReports{reports: []report.Report{filed}}
	standing := ReadStanding(context.Background(), sources)

	open, wait := waitOn(t, standing, askedMember)
	if !wait.Owner.IsOperator() || wait.NotTaken != nil || wait.AskedOfOperator == nil {
		t.Fatalf("wait = %+v, want it the operator's, asked of him and not a step not taken", wait)
	}
	if got := wait.AskedOfOperator; got.Command != command || !got.AskedAt.Equal(asked) || got.Role != domain.RoleProductManager || got.Report != filed.ID {
		t.Fatalf("AskedOfOperator = %+v, want the command, the moment and the report it was asked in", got)
	}
	for _, want := range []string{"waits on the operator", "`" + command + "`", "the " + domain.RoleProductManager.Title() + " asked for at " + localMoment(asked), filed.ID} {
		if !strings.Contains(wait.Says, want) {
			t.Fatalf("Says = %q, want it to say %q", wait.Says, want)
		}
	}
	if !strings.Contains(standing.RenderEpics(), "Waiting on the operator: "+wait.Says) {
		t.Fatalf("Render() does not list the wait under the operator:\n%s", standing.RenderEpics())
	}
	if strings.Contains(standing.RenderEpics(), "Waiting on the "+domain.RoleProductManager.Title()+": Keep the record") {
		t.Fatalf("Render() still names the Lead Product Manager as the one the member waits on:\n%s", standing.RenderEpics())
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

// A reply that only quotes the command, with no report filed, moves nothing:
// the step stays with the role, as status always said it.
func TestAReplyQuotingAnEpicCommandMovesNothing(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	before := ReadStanding(context.Background(), sources)
	passed := raiseEveryStep(t, root, stepEvents(before))
	sources.Conversations = replying(t, map[time.Time]string{
		passed.Add(time.Minute): "To the operator's assistant: please run\n`yoyo epic remove yoyodyne-ep yoyodyne-ep.1 --words \"done with\"`.",
	})
	sources.Reports = fakeReports{}
	stillTheRoles(t, ReadStanding(context.Background(), sources))
}

// A filed report hands the step over only where it is the role's own, about
// this naming of this epic, and names the member: one naming another member,
// one about another epic, one from another role, and one filed before the epic
// was named are none of them an answer.
func TestAFiledEpicCommandAboutSomethingElseLeavesTheStepWithItsRole(t *testing.T) {
	t.Parallel()
	root, sources := epicFixture(t)
	before := ReadStanding(context.Background(), sources)
	passed := raiseEveryStep(t, root, stepEvents(before))
	at := passed.Add(time.Minute)
	sources.Reports = fakeReports{reports: []report.Report{
		asking(1, domain.RoleProductManager, askedEpic, "yoyo epic add yoyodyne-ep yoyodyne-out", at),
		asking(2, domain.RoleProductManager, "yoyodyne-old", `yoyo epic remove yoyodyne-old yoyodyne-ep.1 --words "x"`, at.Add(time.Minute)),
		asking(3, domain.RoleArchitect, askedEpic, `yoyo epic remove yoyodyne-ep yoyodyne-ep.1 --words "x"`, at.Add(2*time.Minute)),
		asking(4, domain.RoleProductManager, askedEpic, `yoyo epic remove yoyodyne-ep yoyodyne-ep.1 --words "x"`, moment.Add(-time.Hour)),
	}}
	stillTheRoles(t, ReadStanding(context.Background(), sources))
}

// The step stops being the operator's once the role files a newer report about
// the epic that does not name the member, or once the Lead Product Manager
// records what became of the report that asked.
func TestAFiledEpicCommandSettles(t *testing.T) {
	t.Parallel()
	command := `yoyo epic remove yoyodyne-ep yoyodyne-ep.1 --words "done with"`
	for _, tc := range []struct {
		name   string
		pile   func(at time.Time) fakeReports
		theirs bool
	}{
		{name: "asked", theirs: true, pile: func(at time.Time) fakeReports {
			return fakeReports{reports: []report.Report{asking(1, domain.RoleProductManager, askedEpic, command, at)}}
		}},
		{name: "a newer report from the role", pile: func(at time.Time) fakeReports {
			return fakeReports{reports: []report.Report{
				asking(1, domain.RoleProductManager, askedEpic, command, at),
				asking(2, domain.RoleProductManager, askedEpic, "yoyo epic add yoyodyne-ep yoyodyne-out", at.Add(time.Minute)),
			}}
		}},
		{name: "handled by the Lead Product Manager", pile: func(at time.Time) fakeReports {
			filed := asking(1, domain.RoleProductManager, askedEpic, command, at)
			return fakeReports{reports: []report.Report{filed}, handlings: []report.Handling{handledBy(filed.ID, at.Add(time.Minute))}}
		}},
		{name: "a pile that cannot be read", pile: func(at time.Time) fakeReports {
			return fakeReports{reports: []report.Report{asking(1, domain.RoleProductManager, askedEpic, command, at)}, handleErr: fmt.Errorf("torn")}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root, sources := epicFixture(t)
			before := ReadStanding(context.Background(), sources)
			passed := raiseEveryStep(t, root, stepEvents(before))
			sources.Reports = tc.pile(passed.Add(time.Minute))
			standing := ReadStanding(context.Background(), sources)
			if !tc.theirs {
				stillTheRoles(t, standing)
				return
			}
			if _, wait := waitOn(t, standing, askedMember); !wait.Owner.IsOperator() {
				t.Fatalf("wait = %+v, want it the operator's", wait)
			}
		})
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
			sources.Reports = fakeReports{reports: []report.Report{asking(1, domain.RoleProductManager, askedEpic, command, asked)}}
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
	parse := func(command string) report.EpicCommand {
		parsed, err := report.ParseEpicCommand(command)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	for _, epic := range standing.Epics.record.Epics {
		if epic.WorkItemID != askedEpic {
			continue
		}
		if !epics.alreadyDone(epic, parse("yoyo epic remove "+askedEpic+" "+askedMember+` --words "x"`), askedMember) {
			t.Fatal("a remove of a member already taken out is not known as made")
		}
		if epics.alreadyDone(epic, parse("yoyo epic remove "+askedEpic+` yoyodyne-ep.2 --words "x"`), "yoyodyne-ep.2") {
			t.Fatal("a remove of a member still inside is known as made")
		}
		if !epics.alreadyDone(epic, parse("yoyo epic add "+askedEpic+" yoyodyne-ep.2"), "yoyodyne-ep.2") {
			t.Fatal("an add of a member already inside is not known as made")
		}
		if epics.alreadyDone(epic, parse("yoyo epic add "+askedEpic+" "+askedMember), askedMember) {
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
	asked := EpicAskedOfOperator{Role: domain.RoleProductManager, Command: "yoyo epic remove yoyodyne-fh yoyodyne-fh.3 --words \"done\"", AskedAt: moment.Add(-4 * time.Hour), Report: "report-00000000000000000000000000000001"}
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

func slicesHas(items []string, item string) bool {
	for _, each := range items {
		if each == item {
			return true
		}
	}
	return false
}
