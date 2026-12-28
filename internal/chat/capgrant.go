package chat

// The Lead Product Manager's grant of a further raise of one item's limit.
//
// The development manager raises an item's limit herself five times
// (runstate.MaxDelegatedCapCrossings). Past those five, whether the item is worth
// more spending is a judgment of its value against the other work waiting, and
// the architect's ruling gives that judgment to the Lead Product Manager: she may
// grant up to five more raises for the item, each the same size as one of the
// development manager's and each with her reason, and no role raises an item past
// ten in all (`docs/designs/stopped-runs-design.md`, section 6, the ruling on raises past
// the development manager's five). Until this action existed her decision waited
// on the operator typing `yoyo triage override`.
//
// A grant states how many attempts it gives, one unless it says more, and each
// attempt is one of her raises: a grant of two moves the cap two past what the
// item has spent and counts as two of her five. The whole of it is recorded or
// none of it is, so a grant asking for more than the item has left is refused
// with how many remain.
//
// A grant is carried out as it is recorded, with nobody typing anything: the raise
// is written to the item's durable triage record, a note naming it lands on the
// item, and the operator is told afterwards in the channel. Like the development
// manager's crossing it spends nothing and starts nothing by itself: the decision
// it makes recordable — a repair, a re-run — is still the development manager's
// to record, and once she records it the run starts with no raise of hers spent.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// CapGrants records the Lead Product Manager's grant of a further raise of one
// item's limit. It is satisfied by a caller that supplies the configured caps and
// the clock, and names her as the one granting, for the reason TriageBudgets
// names the development manager: whose authority a record is written under is a
// fact about the wiring, and a conversation that could state it could state any
// of them.
type CapGrants interface {
	GrantCap(ctx context.Context, workItemID, budget, reason string, attempts int) (runstate.TriageCrossing, error)
}

// grantAttempts is how many attempts a grant gives: the number it states, or one.
func (a TrackerAction) grantAttempts() int {
	if a.Attempts == nil {
		return 1
	}
	return *a.Attempts
}

// grantProblems holds a grant to naming the cap it raises and the reason for it,
// and to a number of attempts it could give.
// The budget is required rather than inferred, for the reason a crossing's is: an
// item can be refused by two caps, and a grant that guessed would raise one while
// the other went on refusing.
func (a TrackerAction) grantProblems() []error {
	var problems []error
	switch budget := strings.TrimSpace(a.Budget); {
	case budget == "":
		problems = append(problems, fmt.Errorf("grant requires \"budget\", the cap being raised: %s",
			strings.Join(runstate.TriageOverrideBudgets(), ", ")))
	case !slices.Contains(runstate.TriageOverrideBudgets(), budget):
		problems = append(problems, fmt.Errorf("grant budget %q is not a cap; the caps are %s",
			budget, strings.Join(runstate.TriageOverrideBudgets(), ", ")))
	}
	if a.Attempts != nil && (*a.Attempts < 1 || *a.Attempts > runstate.MaxLeadCapGrants) {
		problems = append(problems, fmt.Errorf("grant \"attempts\" is %d, and a grant gives between 1 and %d more attempts", *a.Attempts, runstate.MaxLeadCapGrants))
	}
	if strings.TrimSpace(a.Reason) == "" {
		problems = append(problems, errors.New("grant requires \"reason\", why the item is worth another raise: it is recorded on the item as your decision and reported to the operator"))
	}
	return problems
}

// carryOutCapGrant records one grant and writes it onto the item.
//
// The raise is written before the note, the order the development manager's
// crossing keeps: a process that dies between the two has raised a cap it did not
// write down, rather than written down a raise nothing permits, and the durable
// triage record carries the reason either way.
func (s *Session) carryOutCapGrant(ctx context.Context, outcome *TrackerOutcome) {
	action := outcome.Action
	id := strings.TrimSpace(action.ID)
	budget := strings.TrimSpace(action.Budget)
	if s.options.CapGrants == nil {
		outcome.fail(errors.New("no triage record is wired to this conversation, so a raise cannot be granted and nothing was recorded"))
		return
	}
	attempts := action.grantAttempts()
	granted, err := s.options.CapGrants.GrantCap(ctx, id, budget, strings.TrimSpace(action.Reason), attempts)
	if err != nil {
		// Each refusal says what to do instead — the raise is still the development
		// manager's, or ten is reached and the item is to be rewritten, split or
		// closed — so it is kept whole rather than cut to a line.
		outcome.refused(err)
		return
	}
	outcome.noteLanded("the %s cap for %s is raised to %d on the item's durable triage record, %s past the development manager's own, and granting again would spend another",
		granted.Budget, id, granted.Cap, grantNumbers(granted))
	cost := "a cost the record does not carry"
	if granted.CostSoFar != nil {
		cost = granted.CostSoFar.Text()
	}
	verb := fmt.Sprintf("Granted: %s on the %s cap, raised to %d on the Lead Product Manager's decision, which is %s past the development manager's own %d raises, and raise %d of the %d no role may pass for this item. The item has cost %s so far",
		attemptsText(attempts), granted.Budget, granted.Cap, grantNumbers(granted), runstate.MaxDelegatedCapCrossings,
		granted.Counters.RoleRaises(), runstate.MaxRoleCapRaises, cost)
	note := s.trackerProvenance(verb, action.Reason)
	if _, err := s.options.Tracker.Update(ctx, id, beads.WorkItemChange{AppendNotes: note}); err != nil {
		outcome.fail(err)
		s.settleTrackerNote(ctx, outcome, id, note, "the grant recorded on the item")
		return
	}
	// The figures travel with the outcome so that what the operator is told in
	// the channel afterwards is the record's own account.
	outcome.Crossing = &CapCrossing{
		Budget:    granted.Budget,
		Cap:       granted.Cap,
		Crossing:  granted.Number,
		Crossings: granted.Bound,
	}
	if granted.Raises > 1 {
		outcome.Crossing.Raises = granted.Raises
	}
	if granted.CostSoFar != nil {
		outcome.Crossing.CostSoFar = &ItemCost{
			TotalUSD:    granted.CostSoFar.TotalUSD,
			Runs:        granted.CostSoFar.Runs,
			UnknownRuns: granted.CostSoFar.UnknownRuns,
		}
	}
	outcome.applied("granted %s %s on its %s cap, raised to %d, which is %s past the development manager's own and raise %d of the %d no role may pass, with the item at %s so far; the operator is told afterwards. Nothing was spent and nothing started yet: once the development manager records the repair or re-run it permits, that run starts without her spending a raise of her own",
		id, attemptsText(attempts), granted.Budget, granted.Cap, grantNumbers(granted), granted.Counters.RoleRaises(), runstate.MaxRoleCapRaises, cost)
}

// attemptsText is a grant's attempts in words: "one more attempt", "3 more
// attempts".
func attemptsText(attempts int) string {
	if attempts == 1 {
		return "one more attempt"
	}
	return fmt.Sprintf("%d more attempts", attempts)
}

// grantNumbers says which of her grants a record made: "grant 1 of 5", or
// "grants 2 to 4 of 5" for one that stated several attempts.
func grantNumbers(granted runstate.TriageCrossing) string {
	if granted.Raises <= 1 {
		return fmt.Sprintf("grant %d of %d", granted.Number, granted.Bound)
	}
	return fmt.Sprintf("grants %d to %d of %d", granted.Number-granted.Raises+1, granted.Number, granted.Bound)
}
