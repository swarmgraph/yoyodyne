package budget

import (
	"strings"
	"testing"
	"time"
)

func TestTheFirstTurnOfAMessageIsPermitted(t *testing.T) {
	t.Parallel()
	decision := Decide(Spent{}, Limits{})
	if decision.Stop != "" || !decision.Permission.Granted() || decision.Permission.Closing() {
		t.Fatalf("decision = %+v", decision)
	}
	if (Permission{}).Granted() {
		t.Fatal("a permission nobody decided is granted")
	}
}

// Each limit stops the message on its own, and says which in ordinary words.
func TestEachLimitStopsTheMessageAndSaysWhy(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name   string
		spent  Spent
		limits Limits
		want   string
	}{
		{name: "turns", spent: Spent{Turns: 3}, limits: Limits{Turns: 3}, want: "this message has taken 3 provider turns, the most one message may take"},
		{name: "one turn", spent: Spent{Turns: 1}, limits: Limits{Turns: 1}, want: "taken 1 provider turn,"},
		{name: "default turns", spent: Spent{Turns: DefaultMessageTurns}, want: "the most one message may take"},
		{name: "elapsed", spent: Spent{Turns: 1, Elapsed: 10*time.Minute + 5*time.Second}, limits: Limits{Elapsed: 10 * time.Minute}, want: "answered for 10 minutes 5 seconds, the longest one message may run (10 minutes)"},
		{name: "spend", spent: Spent{Turns: 1, SpendUSD: 2.5}, limits: Limits{SpendUSD: 2}, want: "this message has cost $2.50, the most one message may spend ($2.00)"},
		{name: "closing turn taken", spent: Spent{Turns: 3, ToolLimit: "reading the repository", ToolLimitTurn: 2}, want: "reading the repository reached the most one message may do, and the turn after that was its last"},
	} {
		decision := Decide(test.spent, test.limits)
		if decision.Permission.Granted() || !strings.Contains(decision.Stop, test.want) {
			t.Errorf("%s: decision = %+v, want a stop saying %q", test.name, decision, test.want)
		}
	}
}

// Spend is not a limit unless one is set, and nothing below a limit stops.
func TestAMessageInsideItsLimitsContinues(t *testing.T) {
	t.Parallel()
	decision := Decide(Spent{Turns: 2, Elapsed: time.Minute, SpendUSD: 100}, Limits{Turns: 5, Elapsed: time.Hour})
	if !decision.Permission.Granted() || decision.Permission.Closing() || decision.Stop != "" {
		t.Fatalf("decision = %+v", decision)
	}
}

// Once a tool's own limit is reached, exactly one more turn is permitted, and
// it is marked as the message's last.
func TestAToolLimitAllowsOneClosingTurnAndNoMore(t *testing.T) {
	t.Parallel()
	spent := Spent{Turns: 2, ToolLimit: "reading runs", ToolLimitTurn: 2}
	closing := Decide(spent, Limits{})
	if !closing.Permission.Granted() || !closing.Permission.Closing() {
		t.Fatalf("closing decision = %+v", closing)
	}
	spent.Turns++
	if after := Decide(spent, Limits{}); after.Permission.Granted() || after.Stop == "" {
		t.Fatalf("a turn after the closing one was permitted: %+v", after)
	}
}

// The overall limits still apply to the closing turn: a message already at its
// turn limit does not get one more because a tool reached its own.
func TestTheClosingTurnStaysInsideTheMessageLimits(t *testing.T) {
	t.Parallel()
	decision := Decide(Spent{Turns: 4, ToolLimit: "reading runs", ToolLimitTurn: 4}, Limits{Turns: 4})
	if decision.Permission.Granted() || !strings.Contains(decision.Stop, "4 provider turns") {
		t.Fatalf("decision = %+v", decision)
	}
}

// The operator's pause stops a turn before any limit is weighed, and says when
// it was placed and what lifts it.
func TestAPauseStopsTheTurn(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)
	decision := Decide(Spent{}, Limits{Pause: Pause{Held: true, Since: since}})
	if decision.Permission.Granted() || !strings.Contains(decision.Stop, "paused") ||
		!strings.Contains(decision.Stop, since.Format(time.RFC3339)) || !strings.Contains(decision.Stop, "yoyo resume") {
		t.Fatalf("decision = %+v, want the pause to stop the turn and say why", decision)
	}
}

// Each attempt a permitted turn makes asks the same decision again with the
// pause as it reads then: a pause placed after the turn was permitted stops
// the next attempt, and lifting it lets one start again.
func TestAnAttemptAsksAgainWithThePauseReadNow(t *testing.T) {
	t.Parallel()
	permit := Decide(Spent{Turns: 3}, Limits{Turns: 4}).Permission
	if !permit.Granted() {
		t.Fatal("the turn was not permitted")
	}
	if decision := permit.Attempt(Pause{}); decision.Stop != "" || !decision.Permission.Granted() {
		t.Fatalf("Attempt() with no pause = %+v, want the attempt permitted", decision)
	}
	if decision := permit.Attempt(Pause{Held: true}); decision.Stop == "" || decision.Permission.Granted() {
		t.Fatalf("Attempt() under a pause = %+v, want it stopped", decision)
	}
	if decision := (Permission{}).Attempt(Pause{}); decision.Stop == "" {
		t.Fatalf("Attempt() on a permission nobody decided = %+v, want it stopped", decision)
	}
}

// An account budgeted at zero is never charged, whatever else the call has
// left; an unbudgeted account, or one with money in its budget, is.
func TestAnAccountBudgetedAtZeroIsNeverCharged(t *testing.T) {
	t.Parallel()
	stood := Decide(Spent{}, Limits{Account: Account{Alias: "spare", Budgeted: true}})
	if stood.Permission.Granted() || !strings.Contains(stood.Stop, `account "spare" is budgeted at $0 a week`) {
		t.Fatalf("decision = %+v", stood)
	}
	if got := stood.Permission.For("spare"); got != stood.Stop {
		t.Fatalf("a refused permission says %q for its own account, want its refusal %q", got, stood.Stop)
	}
	for _, account := range []Account{{Alias: "default"}, {Alias: "second", Budgeted: true, WeeklyUSD: 100}} {
		decision := Decide(Spent{}, Limits{Account: account})
		if !decision.Permission.Granted() || decision.Permission.Account() != account.Alias {
			t.Fatalf("%s: decision = %+v", account.Alias, decision)
		}
		if why := decision.Permission.For(account.Alias); why != "" {
			t.Fatalf("%s: a granted permission refuses its own account: %s", account.Alias, why)
		}
	}
}

// A permission is for the account it was asked about: a call charged to any
// other account, and a call nobody asked about, is not allowed by it.
func TestAPermissionIsForTheAccountItWasAskedAbout(t *testing.T) {
	t.Parallel()
	granted := Decide(Spent{}, Limits{Account: Account{Alias: "second"}}).Permission
	if why := granted.For("spare"); !strings.Contains(why, `asked about account "second"`) || !strings.Contains(why, `charged to account "spare"`) {
		t.Fatalf("a permission for one account allowed another: %q", why)
	}
	if why := (Permission{}).For("second"); why == "" || (Permission{}).Asked() {
		t.Fatalf("a permission nobody asked for allowed a call: %q", why)
	}
}

// The pause and the account are two rules of the one decision: a pause stops a
// call on any account, and an attempt asked again under a permission keeps the
// account the permission was asked about, so a $0 account stays refused.
func TestThePauseAndTheAccountAreAskedInOneDecision(t *testing.T) {
	t.Parallel()
	paused := Decide(Spent{}, Limits{Pause: Pause{Held: true}, Account: Account{Alias: "second"}})
	if paused.Permission.Granted() || !strings.Contains(paused.Stop, "paused") {
		t.Fatalf("decision under a pause = %+v", paused)
	}
	permit := Decide(Spent{}, Limits{Account: Account{Alias: "second"}}).Permission
	attempt := permit.Attempt(Pause{})
	if !attempt.Permission.Granted() || attempt.Permission.For("second") != "" {
		t.Fatalf("an attempt asked again lost its account: %+v", attempt)
	}
}
