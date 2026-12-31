// Package budget decides whether one more paid call may be taken. It owns the
// rule and nothing else: it keeps no store of its own, and what has been spent
// stays on whatever already records it. A caller says what has been spent and
// which limits apply, and the decision says whether one more may be taken or,
// when it may not, why, in words an operator can read.
//
// The first thing it decides is a provider turn in a management conversation.
// One message from a person, or one recurring pass, may take several turns: the
// role asks for something (the tracker, research, a repository read, a log, a
// run, the factory's health, a recovery), the harness carries it out, and the
// result goes back to the role in another turn. Every one of those turns is
// paid for, so each is taken only on a Permission this package grants.
//
// It also decides whether a provider call may be charged to the account it is
// about to be made on. That decision is asked immediately before the provider
// process starts, with the account routing and any fallback finally chose, and
// the permission it returns names that account: the one function that starts a
// process (execution.OSProcessRunner.Run) refuses a call whose permission was
// refused or was asked for another account, so an account replaced after the
// decision is never charged on the strength of it. The same question reads the
// operator's pause, so no caller can leave it out: a call asked for while the
// pause stands, or while it cannot be read, is refused.
package budget

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Default limits on one message. A message is one thing a person said, or one
// recurring pass, however many provider turns answering it takes.
//
// DefaultMessageTurns leaves room for every tool's own per-message limit to be
// used once in a message that uses several of them, and stops a role that keeps
// asking well before an outside deadline would. DefaultMessageElapsed is longer
// than one turn's own time limit, so one slow turn is not cut short by it; time
// spent waiting out a provider that refused is not counted against it, because
// waiting costs nothing.
const (
	DefaultMessageTurns   = 16
	DefaultMessageElapsed = 45 * time.Minute
)

// Limits are what one message may spend. Turns and Elapsed always apply; a zero
// takes the default. SpendUSD applies only where it is set above zero and the
// provider reports what each turn cost.
//
// Pause is the operator's pause over everything the harness spends. It is not
// configured: the caller reads it at the moment it asks, so a decision always
// says whether the pause stood then rather than when the message began.
type Limits struct {
	Turns    int
	Elapsed  time.Duration
	SpendUSD float64
	Pause    Pause
	// Account is the provider account the call will be charged to, and what
	// the configuration budgets it at. The zero Account names none and limits
	// nothing.
	Account Account
}

// Pause is the operator's pause as read when a decision is asked for. A pause
// stops new work and new attempts; it never ends an attempt already running,
// because nothing here is asked again once a provider process has started.
//
// Unread is why the pause could not be read, nil where it was. A pause nobody
// can read is taken as one that stands.
type Pause struct {
	Held   bool
	Since  time.Time
	Unread error
}

// PauseReader reads the operator's pause as it stands now. Nil is a harness
// with no pause to read, which nothing can pause.
type PauseReader func() (Pause, error)

// Read is the pause now, with one that cannot be read answered as standing.
func (r PauseReader) Read() Pause {
	if r == nil {
		return Pause{}
	}
	pause, err := r()
	if err != nil {
		return Pause{Held: true, Unread: err}
	}
	return pause
}

// PausedError is a provider call refused because the operator's pause stands or
// could not be read. The call was never started, so it has not failed: it is no
// answer, uses up no attempt or allowance, and is owed once the pause lifts.
type PausedError struct{ Pause Pause }

func (e PausedError) Error() string {
	if e.Pause.Unread != nil {
		return "whether the operator has paused all harness activity could not be read, so no provider call is started: " + e.Pause.Unread.Error()
	}
	return "the operator paused all harness activity" + pausedSince(e.Pause.Since) + ", so no provider call is started until `yoyo resume` lifts it"
}

func (e PausedError) Unwrap() error { return e.Pause.Unread }

// PausedBy is the refusal for the pause err carries, nil where it carries none.
func PausedBy(err error) *PausedError {
	var paused PausedError
	if errors.As(err, &paused) {
		return &paused
	}
	return nil
}

// Account is the provider account a call will be charged to, named by its
// configured alias, and the weekly budget the configuration puts on it.
type Account struct {
	Alias string
	// Budgeted says the configuration states a weekly budget for the account,
	// and WeeklyUSD is that budget. An account budgeted at zero has been stood
	// down by the operator while it keeps its login, and is never charged for
	// new work. How much of a non-zero budget is left is decided where the
	// account is chosen (config's pool), and a call already under way is not
	// ended by it.
	Budgeted  bool
	WeeklyUSD float64
}

// MessageLimits is limits with every unset field given its default.
func MessageLimits(limits Limits) Limits {
	if limits.Turns <= 0 {
		limits.Turns = DefaultMessageTurns
	}
	if limits.Elapsed <= 0 {
		limits.Elapsed = DefaultMessageElapsed
	}
	if limits.SpendUSD < 0 {
		limits.SpendUSD = 0
	}
	return limits
}

// Spent is what one message has spent so far.
type Spent struct {
	// Turns is how many provider turns the message has taken.
	Turns int
	// Elapsed is how long the message has been answered for, less any time spent
	// waiting out a provider that refused it.
	Elapsed time.Duration
	// SpendUSD is what the provider reported the message's turns cost.
	SpendUSD float64
	// ToolLimit names, in ordinary words, the first tool whose own per-message
	// limit was reached, and is empty while none has been. ToolLimitTurn is how
	// many turns the message had taken when that happened.
	ToolLimit     string
	ToolLimitTurn int
}

// Permission is leave to take one provider turn. Only Decide grants one: its
// fields are unexported, so code outside this package cannot make a valid one,
// and a turn that requires one cannot be taken without asking.
type Permission struct {
	granted bool
	closing bool
	// What the permission was decided on, so each attempt the turn makes asks
	// the same decision again with the pause read at that moment (Attempt).
	spent  Spent
	limits Limits
	// asked says the permission came from Decide, granted or not, and account
	// and refusal are what it was asked for and, when it was refused, why.
	asked   bool
	account string
	refusal string
	// paused is set where the pause is why it was refused.
	paused *PausedError
}

// Granted says whether this permission came from a decision that allowed the
// turn. The zero Permission is not granted.
func (p Permission) Granted() bool { return p.granted }

// Closing says the permitted turn is the last one the message may take, because
// a tool's own limit has been reached. Whatever it asks for is carried out, but
// nothing it produces is answered with another turn.
func (p Permission) Closing() bool { return p.closing }

// Asked says the permission came from a decision, whether or not it allowed the
// call. The zero Permission was never asked.
func (p Permission) Asked() bool { return p.asked }

// Account is the alias of the account the decision was asked for, and empty
// where it named none.
func (p Permission) Account() string { return p.account }

// Refusal is why the decision did not allow the call, and empty where it did.
func (p Permission) Refusal() string { return p.refusal }

// Paused is the refusal where the operator's pause is why the decision did not
// allow the call, and nil for every other answer.
func (p Permission) Paused() *PausedError { return p.paused }

// For says why this permission does not allow a call charged to the named
// account, and is empty where it does: a permission refused, or one asked for
// another account, allows nothing. A decision is for the account it was asked
// with, so a call whose account was changed after it asks again.
func (p Permission) For(account string) string {
	switch {
	case !p.asked:
		return "the budget was not asked whether this call may be made"
	case !p.granted:
		return p.refusal
	case p.account != account:
		return fmt.Sprintf("the budget was asked about account %q, and this call would be charged to account %q; it has to be asked again for the account that will be charged", p.account, account)
	}
	return ""
}

// Ask is how a provider call asks the budget, immediately before its process
// starts, whether it may be charged to the account it is about to be made on.
// The caller that knows the configuration supplies it, and the provider
// adapter asks it with the account the request finally carries, after any
// fallback has changed it. An Ask always answers through Decide.
type Ask func(account string) Permission

// AskFor is the Ask for a set of account budgets and the operator's pause:
// budgets says what the configuration budgets an account at, by alias, and nil
// budgets no account; pause is read each time the question is asked, and nil
// reads none.
func AskFor(budgets func(alias string) Account, pause PauseReader) Ask {
	return func(account string) Permission {
		limit := Account{Alias: account}
		if budgets != nil {
			limit = budgets(account)
			limit.Alias = account
		}
		return Decide(Spent{}, Limits{Account: limit, Pause: pause.Read()}).Permission
	}
}

// Decision is the answer to whether one more turn may be taken. Exactly one of
// its two halves is set: a granted Permission, or the Stop that says why not.
type Decision struct {
	Permission Permission
	Stop       string
}

// Decide says whether one more provider turn may be taken in a message that has
// spent what it has, under the given limits.
//
// A call to be charged to an account budgeted at zero is never permitted.
//
// A message stops when it has taken as many turns, run for as long, or spent as
// much as its limits allow. Once any tool's own limit has been reached, the
// message takes one closing turn, in which the role hears the last results it
// asked for and answers, and no more: a role that goes on asking after that is
// not answered with another paid turn, whichever tool it asks for.
//
// A pause the operator placed stops the turn before any limit is weighed.
func Decide(spent Spent, limits Limits) Decision {
	limits = MessageLimits(limits)
	permission := Permission{asked: true, account: limits.Account.Alias}
	if stop := decide(spent, limits); stop != "" {
		permission.refusal = stop
		if limits.Pause.Held {
			permission.paused = &PausedError{Pause: limits.Pause}
		}
		return Decision{Permission: permission, Stop: stop}
	}
	permission.granted, permission.closing = true, spent.ToolLimit != ""
	permission.spent, permission.limits = spent, limits
	return Decision{Permission: permission}
}

// decide is why one more turn may not be taken, and empty where it may.
func decide(spent Spent, limits Limits) string {
	if limits.Pause.Held {
		return PausedError{Pause: limits.Pause}.Error()
	}
	if account := limits.Account; account.Budgeted && account.WeeklyUSD <= 0 {
		return fmt.Sprintf("account %q is budgeted at $0 a week, which stands it down, so nothing new may be charged to it", account.Alias)
	}
	if spent.ToolLimit != "" && spent.Turns > spent.ToolLimitTurn {
		return fmt.Sprintf("%s reached the most one message may do, and the turn after that was its last", spent.ToolLimit)
	}
	if spent.Turns >= limits.Turns {
		return fmt.Sprintf("this message has taken %s, the most one message may take", plural(spent.Turns, "provider turn"))
	}
	if spent.Elapsed >= limits.Elapsed {
		return fmt.Sprintf("this message has been answered for %s, the longest one message may run (%s)", plainDuration(spent.Elapsed), plainDuration(limits.Elapsed))
	}
	if limits.SpendUSD > 0 && spent.SpendUSD >= limits.SpendUSD {
		return fmt.Sprintf("this message has cost $%.2f, the most one message may spend ($%.2f)", spent.SpendUSD, limits.SpendUSD)
	}
	return ""
}

// Attempt decides whether one provider attempt under this permission may start
// now: the first attempt of the turn, a move to a fallback, a retry after a
// refusal, or a retry of a request the provider refused for its size. It is the
// same decision the permission was granted on, asked again immediately before
// the provider process starts, with the pause as the caller has just read it.
// Nothing the turn spent since is counted again, because an attempt is part of
// the turn its permission already allowed.
func (p Permission) Attempt(pause Pause) Decision {
	if !p.granted {
		return Decision{Stop: "no provider call was permitted for this turn"}
	}
	limits := p.limits
	limits.Pause = pause
	return Decide(p.spent, limits)
}

func pausedSince(since time.Time) string {
	if since.IsZero() {
		return ""
	}
	return " at " + since.Format(time.RFC3339)
}

// plainDuration says a duration in minutes and seconds, the way a person would.
func plainDuration(d time.Duration) string {
	d = d.Round(time.Second)
	minutes, seconds := int(d/time.Minute), int((d%time.Minute)/time.Second)
	var parts []string
	if minutes > 0 {
		parts = append(parts, plural(minutes, "minute"))
	}
	if seconds > 0 || minutes == 0 {
		parts = append(parts, plural(seconds, "second"))
	}
	return strings.Join(parts, " ")
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}
