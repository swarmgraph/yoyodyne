package health

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
)

const agentLabel = "com.yoyodyne.supervisor.yoyodyne"

const setupCommand = "yoyo setup --launch-agent --directory '/repo'"

// atLogin is the whole factory with the supervisor's start at login answered
// as given, and services enabled or not.
func atLogin(t *testing.T, login readmodel.LoginStart, servicesEnabled bool) Observer {
	t.Helper()
	observer, _ := whole(t)
	standing := observer.standing(context.Background())
	services := *standing.Services
	services.AtLogin = &login
	standing.Services = &services
	if login.Problem != "" {
		standing.ServicesProblem = "whether the supervisor starts when you log in could not be read: " + login.Problem
	}
	observer.Standing = func(context.Context) readmodel.Standing { return standing }
	observer.ServicesEnabled = servicesEnabled
	observer.SetupCommand = setupCommand
	return observer
}

func loginConditions(observation Observation) []Anomaly {
	var found []Anomaly
	for _, anomaly := range observation.Anomalies {
		if anomaly.Classification == ClassNotStartedAtLogin {
			found = append(found, anomaly)
		}
	}
	return found
}

// The observation every role is handed carries the same answer as the
// `at login:` line of `yoyo status`, in each of its four states, and only
// nothing starting the supervisor, with services enabled, is a condition.
func TestTheObservationSaysWhatStartsTheSupervisorAtLogin(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		login    readmodel.LoginStart
		state    string
		says     string
		complete bool
		raised   bool
	}{
		{name: "installed", login: readmodel.LoginStart{Starts: true, Label: agentLabel}, state: "starts",
			says: "the launch agent " + agentLabel + " starts the supervisor when you log in", complete: true},
		{name: "missing", login: readmodel.LoginStart{Label: agentLabel}, state: "nothing starts",
			says: "nothing starts the supervisor when you log in", complete: true, raised: true},
		{name: "turned off", login: readmodel.LoginStart{TurnedOff: true, Label: agentLabel}, state: "turned off",
			says: "the launch agent " + agentLabel + " is turned off on this machine", complete: true},
		{name: "unreadable", login: readmodel.LoginStart{Label: agentLabel, Problem: "launchctl print-disabled gui/501: Operation not permitted (exit 1)"}, state: "not read",
			says: "could not be read: launchctl print-disabled gui/501: Operation not permitted"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			observation := atLogin(t, tc.login, true).Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
			login := observation.AtLogin
			if login == nil || login.State != tc.state || login.Label != agentLabel || !strings.Contains(login.Says, tc.says) {
				t.Fatalf("AtLogin = %+v, want state %q saying %q", login, tc.state, tc.says)
			}
			if observation.Complete != tc.complete {
				t.Errorf("Complete = %t, want %t: %+v", observation.Complete, tc.complete, observation.Failures)
			}
			if raised := loginConditions(observation); (len(raised) == 1) != tc.raised || len(raised) > 1 {
				t.Errorf("conditions about the start at login = %+v, want raised %t, and at most once", raised, tc.raised)
			}
			if section := Section(observation); !strings.Contains(section, `"at_login":{"state":"`+tc.state+`"`) {
				t.Errorf("the pass's section does not carry the answer:\n%s", section)
			}
		})
	}
}

// Nothing starting the supervisor is raised once, in plain words, naming the
// command, why a person runs it from an ordinary terminal, and that it is safe
// to run again where the agent is already installed; it is the development
// manager's to ask for, and it is gone once the agent is installed.
func TestNothingStartingTheSupervisorAtLoginIsRaisedOnceAndClearsWhenInstalled(t *testing.T) {
	t.Parallel()

	missing := atLogin(t, readmodel.LoginStart{Label: agentLabel}, true)
	first := missing.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	condition := find(t, first, "yoyodyne/-/not-started-at-login:"+agentLabel)
	if !condition.Actionable || condition.Owner != ownership.MoverDevelopmentManager {
		t.Errorf("condition = %+v, want an actionable one for the development manager", condition)
	}
	if !strings.Contains(condition.Says, "after the machine restarts the product stays down") {
		t.Errorf("Says = %q, want what follows from it said", condition.Says)
	}
	for _, want := range []string{
		"a person runs `" + setupCommand + "` from an ordinary terminal",
		"an AI session's sandbox allows neither, so no role can run it",
		"It is safe to run again: where the agent is already installed and loaded for this checkout it changes nothing",
		"clears at the first observation after the agent is installed",
		"launchctl disable gui/$(id -u)/" + agentLabel,
	} {
		if !strings.Contains(condition.Needs, want) {
			t.Errorf("Needs = %q\nwant it to contain %q", condition.Needs, want)
		}
	}
	if len(condition.Needs) > MaxNeedsBytes || len(condition.Says) > MaxTextBytes || strings.HasSuffix(condition.Needs, "[…]") {
		t.Errorf("the condition is cut: says %d bytes, needs %d bytes", len(condition.Says), len(condition.Needs))
	}
	if again := missing.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil); find(t, again, condition.Key).Key != condition.Key || len(loginConditions(again)) != 1 {
		t.Errorf("a second observation names the condition again as another: %+v", loginConditions(again))
	}

	installed := atLogin(t, readmodel.LoginStart{Starts: true, Label: agentLabel}, true)
	if cleared := installed.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil); len(loginConditions(cleared)) != 0 {
		t.Errorf("after the agent is installed: %+v, want the condition gone", loginConditions(cleared))
	}
}

// A product whose configuration enables no service has no supervisor meant
// to be running, so nothing starting one is not raised; nor is it in an
// observation restricted to some runs, which carries only their conditions.
func TestNothingStartingTheSupervisorIsNotRaisedWithoutServicesOrForARestrictedObservation(t *testing.T) {
	t.Parallel()

	off := atLogin(t, readmodel.LoginStart{Label: agentLabel}, false).Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if len(loginConditions(off)) != 0 || off.AtLogin == nil || off.AtLogin.State != "nothing starts" {
		t.Errorf("services off: conditions %+v, answer %+v; want the answer carried and nothing raised", loginConditions(off), off.AtLogin)
	}
	restricted := atLogin(t, readmodel.LoginStart{Label: agentLabel}, true).Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, []string{"run-a"})
	if len(loginConditions(restricted)) != 0 {
		t.Errorf("restricted: %+v, want nothing raised", loginConditions(restricted))
	}
}
