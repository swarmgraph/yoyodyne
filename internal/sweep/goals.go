package sweep

import (
	"errors"
	"fmt"
	"strings"
)

// GoalHolds is what the architect's pass found holds one unmet goal back, from
// the design's side (docs/designs/unmet-goal-review.md, section 2). The list is
// closed, and it is the whole of what the Lead Product Manager's review is told
// about the designs behind each goal.
type GoalHolds string

const (
	// GoalDesignWrong is a design serving the goal that is wrong or missing.
	GoalDesignWrong GoalHolds = "design-wrong-or-missing"
	// GoalUncheckedAssumption is a design resting on an unchecked assumption
	// about a system outside the repository.
	GoalUncheckedAssumption GoalHolds = "unchecked-assumption"
	// GoalBuildClosed is every build item a design named closed while the goal
	// is still unmet, so the design missed something.
	GoalBuildClosed GoalHolds = "build-closed-goal-unmet"
	// GoalNothingInDesigns is nothing about the designs holding the goal back.
	GoalNothingInDesigns GoalHolds = "nothing-in-the-designs"
)

var goalHolds = []GoalHolds{GoalDesignWrong, GoalUncheckedAssumption, GoalBuildClosed, GoalNothingInDesigns}

// Valid reports a finding on the closed list.
func (h GoalHolds) Valid() bool {
	for _, known := range goalHolds {
		if h == known {
			return true
		}
	}
	return false
}

func goalHoldsList() string {
	quoted := make([]string, len(goalHolds))
	for i, holds := range goalHolds {
		quoted[i] = fmt.Sprintf("%q", holds)
	}
	return strings.Join(quoted, ", ")
}

// The bounds on the goals one account carries. A goal entry is a sentence or a
// short paragraph; a pass with more to say about one goal writes the design.
const (
	MaxGoals          = 40
	MaxPassGoals      = MaxGoals * MaxMergedTurns
	maxGoalsText      = "40"
	maxGoalEntryBytes = 1 << 10
)

// Goal is the architect's entry for one unmet goal in a review of unmet goals.
type Goal struct {
	// Goal is the goal's reference, as the review listed it.
	Goal  string    `json:"goal"`
	Holds GoalHolds `json:"holds"`
	// Entry is what she found and did: the design corrected or written, or when
	// she will; the assumption; what the closed build missed; or why nothing in
	// the designs holds the goal back.
	Entry string `json:"entry"`
	// WhoCanCheck is, for an unchecked assumption, who can reach the outside
	// system to check it: a role through a read it holds, a check the
	// development manager runs, or a person under a reason on the operator's
	// closed list. Never a developer, whose run reaches nothing outside its
	// worktree.
	WhoCanCheck string `json:"who_can_check,omitempty"`
}

// Validate reports every contract violation in the entry at once.
func (g Goal) Validate() error {
	var problems []error
	switch goal := strings.TrimSpace(g.Goal); {
	case goal == "":
		problems = append(problems, errors.New("goal is required"))
	case len(goal) > MaxTextBytes:
		problems = append(problems, fmt.Errorf("goal is %d bytes, limit is %d", len(goal), MaxTextBytes))
	}
	if !g.Holds.Valid() {
		problems = append(problems, fmt.Errorf("holds %q must be one of %s", g.Holds, goalHoldsList()))
	}
	switch entry := strings.TrimSpace(g.Entry); {
	case entry == "":
		problems = append(problems, errors.New("entry says what you found and did"))
	case len(entry) > maxGoalEntryBytes:
		problems = append(problems, fmt.Errorf("entry is %d bytes, limit is %d", len(entry), maxGoalEntryBytes))
	}
	who := strings.TrimSpace(g.WhoCanCheck)
	switch {
	case g.Holds == GoalUncheckedAssumption && who == "":
		problems = append(problems, errors.New("an unchecked assumption names who can check it"))
	case g.Holds != GoalUncheckedAssumption && who != "":
		problems = append(problems, errors.New("who_can_check belongs to an unchecked assumption only"))
	case len(who) > MaxTextBytes:
		problems = append(problems, fmt.Errorf("who_can_check is %d bytes, limit is %d", len(who), MaxTextBytes))
	}
	if err := errors.Join(problems...); err != nil {
		return fmt.Errorf("invalid goal entry: %w", err)
	}
	return nil
}

// Says is the entry as the Lead Product Manager's review is handed it, and as
// the goal's fingerprint reads it.
func (g Goal) Says() string {
	said := string(g.Holds) + ": " + strings.Join(strings.Fields(g.Entry), " ")
	if who := strings.Join(strings.Fields(g.WhoCanCheck), " "); who != "" {
		said += " Who can check it: " + who
	}
	return said
}

// GoalEntry is what the account says about one goal, and false where it says
// nothing. A later entry stands over an earlier one, as LeftReason reads the
// last.
func (r Result) GoalEntry(goal string) (Goal, bool) {
	goal = strings.TrimSpace(goal)
	var entry Goal
	found := false
	for _, candidate := range r.Goals {
		if strings.TrimSpace(candidate.Goal) == goal {
			entry, found = candidate, true
		}
	}
	return entry, found
}

// GoalsContract is what the architect's pass in a review of unmet goals is told
// about the "goals" field. It is separate, as the reports contract is, because
// no other pass carries the field.
func GoalsContract() string {
	return strings.Join([]string{
		`Your block also carries "goals": one entry for every goal listed above as one to go through, at most ` + maxGoalsText + ` in one turn:`,
		"",
		`"goals":[{"goal":"the goal's reference as listed","holds":"one of the findings below","entry":"what you found and did, in a sentence or two"},{"goal":"...","holds":"unchecked-assumption","entry":"what is assumed and how to check it","who_can_check":"who can reach it"}]`,
		"",
		`The findings are ` + goalHoldsList() + `. "design-wrong-or-missing": a design serving the goal is wrong or missing; correct or write it on this pass where you can write, and otherwise say when you will. "unchecked-assumption": a design rests on something about a system outside the repository that nobody has checked; say what, how to check it, and in "who_can_check" who can reach it: a role through a read it holds, a check the development manager runs, or a person under a reason on the operator's closed list, never a developer, whose run reaches nothing outside its worktree. "build-closed-goal-unmet": every build item a design named has closed and the goal is still unmet; say what the design missed. "nothing-in-the-designs": nothing about the designs holds the goal back; say why in a sentence.`,
		`The harness hands these entries to the Lead Product Manager's review of the same goals. A goal you give no entry is handed to her as one the architect said nothing about.`,
	}, "\n")
}
