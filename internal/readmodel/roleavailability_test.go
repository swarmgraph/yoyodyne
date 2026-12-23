package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

var availabilityStart = time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)

var developmentManager = ManagedRole{Role: domain.RoleDevelopmentManager, Agent: "development-manager", Every: time.Hour}

func minute(minutes int) time.Time {
	return availabilityStart.Add(time.Duration(minutes) * time.Minute)
}

func roleCompletedPass(role domain.AgentRole, started int) runstate.Sweep {
	return runstate.Sweep{Task: string(role) + "-sweep", Role: role, StartedAt: minute(started), EndedAt: minute(started + 5), Turns: 1}
}

func roleFailedPass(role domain.AgentRole, started int) runstate.Sweep {
	pass := roleCompletedPass(role, started)
	pass.Failed = true
	return pass
}

func availabilityOf(t *testing.T, in RoleAvailabilityInputs) RoleAvailability {
	t.Helper()
	if len(in.Roles) == 0 {
		in.Roles = []ManagedRole{developmentManager}
	}
	answers := RoleAvailabilityOf(in)
	if len(answers) != len(in.Roles) {
		t.Fatalf("got %d answers for %d roles: %+v", len(answers), len(in.Roles), answers)
	}
	return answers[0]
}

func wantUnavailable(t *testing.T, answer RoleAvailability, reason UnavailableReason, since time.Time) {
	t.Helper()
	if !answer.Unavailable || answer.Reason != reason || !answer.Since.Equal(since) {
		t.Fatalf("answer = %+v, want unavailable for %s since %s", answer, reason, since)
	}
	if !strings.Contains(answer.Says, localMoment(since)) {
		t.Fatalf("says %q, want it to name %s in local time", answer.Says, localMoment(since))
	}
}

func wantAvailable(t *testing.T, answer RoleAvailability) {
	t.Helper()
	if answer.Unavailable || len(answer.Because) > 0 {
		t.Fatalf("answer = %+v, want available", answer)
	}
}

// With epic mode off, a pass that has not completed for twice its interval is
// overdue from the end of those two intervals; a short interval waits an hour.
func TestARolesPassOverdueOnTheClock(t *testing.T) {
	t.Parallel()
	passes := []runstate.Sweep{roleCompletedPass(domain.RoleDevelopmentManager, 0)}
	wantAvailable(t, availabilityOf(t, RoleAvailabilityInputs{Passes: passes, Now: minute(5 + 119)}))
	answer := availabilityOf(t, RoleAvailabilityInputs{Passes: passes, Now: minute(5 + 121)})
	wantUnavailable(t, answer, UnavailableOverdue, minute(5+120))

	short := ManagedRole{Role: domain.RoleDevelopmentManager, Agent: "development-manager", Every: 10 * time.Minute}
	wantAvailable(t, availabilityOf(t, RoleAvailabilityInputs{Roles: []ManagedRole{short}, Passes: passes, Now: minute(5 + 59)}))
	wantUnavailable(t, availabilityOf(t, RoleAvailabilityInputs{Roles: []ManagedRole{short}, Passes: passes, Now: minute(5 + 61)}), UnavailableOverdue, minute(5+60))

	// A skipped firing is the schedule keeping time with nothing owed.
	skipped := append(passes, runstate.Sweep{Role: domain.RoleDevelopmentManager, StartedAt: minute(100), EndedAt: minute(100), Skipped: &runstate.SkippedPass{}})
	wantAvailable(t, availabilityOf(t, RoleAvailabilityInputs{Passes: skipped, Now: minute(5 + 121)}))
}

// Every endpoint refused: a usage limit with a reset, and a lapsed login.
func TestARoleWhoseEveryEndpointIsRefused(t *testing.T) {
	t.Parallel()
	endpoints := []AgentEndpoint{{Name: "development-manager", Provider: domain.Backend("claude-code"), Model: "opus"}}
	passes := []runstate.Sweep{roleCompletedPass(domain.RoleDevelopmentManager, 0)}
	resets := minute(300)
	refusals := []runstate.UsageLimitExhaustion{{At: minute(30), Model: "opus", ResetsAt: &resets, Waiting: "a conversation turn"}}
	answer := availabilityOf(t, RoleAvailabilityInputs{Endpoints: endpoints, Passes: passes, Refusals: refusals, Now: minute(40)})
	wantUnavailable(t, answer, UnavailableNoEndpoint, minute(30))
	if !strings.Contains(answer.Says, "usage limit") {
		t.Fatalf("says %q, want it to name the usage limit", answer.Says)
	}

	// A refusal of another model holds this role on nothing.
	other := []runstate.UsageLimitExhaustion{{At: minute(30), Model: "sonnet", ResetsAt: &resets}}
	wantAvailable(t, availabilityOf(t, RoleAvailabilityInputs{Endpoints: endpoints, Passes: passes, Refusals: other, Now: minute(40)}))

	outage := &runstate.ProviderOutage{Cause: domain.ProviderUnauthenticated, Provider: domain.Backend("claude-code"), Since: minute(20), LastSeen: minute(35)}
	answer = availabilityOf(t, RoleAvailabilityInputs{Endpoints: endpoints, Passes: passes, Outage: outage, Now: minute(40)})
	wantUnavailable(t, answer, UnavailableNoEndpoint, minute(20))
	if !strings.Contains(answer.Says, "login") {
		t.Fatalf("says %q, want it to name the lapsed login", answer.Says)
	}

	// An alternate on another provider still serves the role.
	failover := []AgentEndpoint{{Name: "development-manager", Provider: domain.Backend("claude-code"), Model: "opus", Alternate: "gpt-5", AlternateProvider: domain.Backend("codex")}}
	wantAvailable(t, availabilityOf(t, RoleAvailabilityInputs{Endpoints: failover, Passes: passes, Outage: outage, Now: minute(40)}))
}

// Three passes in a row that did not complete hold from the end of the third;
// a pass stopped for a restart is not one of them.
func TestARoleWhoseLastThreePassesFailed(t *testing.T) {
	t.Parallel()
	passes := []runstate.Sweep{
		roleCompletedPass(domain.RoleDevelopmentManager, 0),
		roleFailedPass(domain.RoleDevelopmentManager, 10),
		roleFailedPass(domain.RoleDevelopmentManager, 20),
	}
	wantAvailable(t, availabilityOf(t, RoleAvailabilityInputs{Passes: passes, Now: minute(50)}))
	restart := roleFailedPass(domain.RoleDevelopmentManager, 25)
	restart.StoppedForRestart = true
	passes = append(passes, restart, roleFailedPass(domain.RoleDevelopmentManager, 30))
	wantUnavailable(t, availabilityOf(t, RoleAvailabilityInputs{Passes: passes, Now: minute(50)}), UnavailablePassesFailing, minute(35))
}

// A pass that completes makes the role available again, whichever reason held.
func TestACompletedPassMakesARoleAvailableAgain(t *testing.T) {
	t.Parallel()
	endpoints := []AgentEndpoint{{Name: "development-manager", Provider: domain.Backend("claude-code"), Model: "opus"}}
	resets := minute(300)
	refusals := []runstate.UsageLimitExhaustion{{At: minute(30), Model: "opus", ResetsAt: &resets}}
	passes := []runstate.Sweep{
		roleFailedPass(domain.RoleDevelopmentManager, 0),
		roleFailedPass(domain.RoleDevelopmentManager, 10),
		roleFailedPass(domain.RoleDevelopmentManager, 20),
	}
	in := RoleAvailabilityInputs{Endpoints: endpoints, Refusals: refusals, Passes: passes, Now: minute(40)}
	if answer := availabilityOf(t, in); len(answer.Because) != 2 {
		t.Fatalf("answer = %+v, want both reasons before the pass completes", answer)
	}
	in.Passes = append(passes, roleCompletedPass(domain.RoleDevelopmentManager, 35))
	in.Now = minute(45)
	wantAvailable(t, availabilityOf(t, in))
}

// With epic mode on, the roles epics wake are overdue only on an event owed to
// them since their last completed pass; the program manager stays on the clock.
func TestEventStartedPassesAreOverdueOnlyOnAnEventOwed(t *testing.T) {
	t.Parallel()
	passes := []runstate.Sweep{roleCompletedPass(domain.RoleDevelopmentManager, 0)}
	quiet := RoleAvailabilityInputs{EpicMode: true, Passes: passes, Now: minute(24 * 60)}
	wantAvailable(t, availabilityOf(t, quiet))

	owed := []epicwake.Event{{Key: "stop:run-1", Role: domain.RoleDevelopmentManager, Says: "a stop waits on her decision"}}
	paced := map[string]epicwake.Kept{"stop:run-1": {Event: owed[0], Seen: minute(60)}}
	in := RoleAvailabilityInputs{EpicMode: true, Passes: passes, Owed: owed, Paced: paced, Now: minute(60 + 119)}
	wantAvailable(t, availabilityOf(t, in))
	in.Now = minute(60 + 121)
	wantUnavailable(t, availabilityOf(t, in), UnavailableOverdue, minute(60+120))

	// An event first seen before the last completed pass is not counted.
	paced["stop:run-1"] = epicwake.Kept{Event: owed[0], Seen: minute(-30)}
	wantAvailable(t, availabilityOf(t, in))

	// An event owed to another role does not make this one overdue.
	other := []epicwake.Event{{Key: "design:x", Role: domain.RoleArchitect}}
	wantAvailable(t, availabilityOf(t, RoleAvailabilityInputs{EpicMode: true, Passes: passes, Owed: other,
		Paced: map[string]epicwake.Kept{"design:x": {Event: other[0], Seen: minute(10)}}, Now: minute(24 * 60)}))

	// A role with no scheduled pass is still overdue on an event owed to it.
	off := ManagedRole{Role: domain.RoleDevelopmentManager, Agent: "development-manager"}
	paced["stop:run-1"] = epicwake.Kept{Event: owed[0], Seen: minute(60)}
	wantUnavailable(t, availabilityOf(t, RoleAvailabilityInputs{Roles: []ManagedRole{off}, EpicMode: true, Passes: passes, Owed: owed, Paced: paced, Now: minute(130)}), UnavailableOverdue, minute(120))

	manager := ManagedRole{Role: domain.RoleProgramManager, Agent: "factory-flow-pm", Every: time.Hour}
	pmPass := roleCompletedPass(domain.RoleProgramManager, 0)
	pmPass.Agent = "factory-flow-pm"
	wantUnavailable(t, availabilityOf(t, RoleAvailabilityInputs{Roles: []ManagedRole{manager}, EpicMode: true, Passes: []runstate.Sweep{pmPass}, Now: minute(130)}), UnavailableOverdue, minute(125))
}

// The decision asks no provider anything, so it answers whole while every
// provider refuses every call, naming each role as unavailable for it.
func TestTheDecisionAnswersWhileEveryProviderRefuses(t *testing.T) {
	t.Parallel()
	roles := []ManagedRole{
		{Role: domain.RoleProductManager, Agent: "product-manager", Every: time.Hour},
		developmentManager,
		{Role: domain.RoleArchitect, Agent: "architect", Every: time.Hour},
		{Role: domain.RoleProgramManager, Agent: "factory-flow-pm", Every: time.Hour},
	}
	var endpoints []AgentEndpoint
	for _, role := range roles {
		endpoints = append(endpoints, AgentEndpoint{Name: role.Agent, Provider: domain.Backend("claude-code"), Model: "opus"})
	}
	refusals := []runstate.UsageLimitExhaustion{{At: minute(10), Model: "opus"}}
	answers := RoleAvailabilityOf(RoleAvailabilityInputs{Roles: roles, Endpoints: endpoints, Refusals: refusals, UnknownResetPause: time.Hour, Now: minute(20)})
	if len(answers) != len(roles) {
		t.Fatalf("answers = %+v", answers)
	}
	for _, answer := range answers {
		wantUnavailable(t, answer, UnavailableNoEndpoint, minute(10))
		if !strings.Contains(answer.Says, "exhausted endpoint") {
			t.Fatalf("says %q, want a refusal with no reset named as an exhausted endpoint", answer.Says)
		}
	}
	standing := Standing{RoleAvailability: answers}
	rendered := standing.RenderRoleAvailability()
	if !strings.HasPrefix(rendered, "Management roles unavailable (4):\n") || !strings.Contains(rendered, "the Lead Product Manager has been unavailable since") {
		t.Fatalf("rendered:\n%s", rendered)
	}
	if (Standing{RoleAvailability: []RoleAvailability{{Role: domain.RoleArchitect}}}).RenderRoleAvailability() != "" {
		t.Fatal("a reading with every role available rendered a block")
	}
}
