package config

import (
	"fmt"
	"time"
)

// execution.goal_review_idle_after: how long developer slots may have nothing
// to start before the review of unmet goals is started, once for that stretch
// of idleness (docs/designs/unmet-goal-review.md, section 1). It changes when
// a review is started and grants nothing.

const (
	// DefaultGoalReviewIdleAfter is the design's 30 minutes.
	DefaultGoalReviewIdleAfter = Duration(30 * time.Minute)
	// MinGoalReviewIdleAfter is the shortest a project may set: shorter, a gap
	// of a few polls between one run ending and the next starting would start
	// a review, which is two provider passes.
	MinGoalReviewIdleAfter = Duration(5 * time.Minute)
)

// GoalReviewIdleAfterInForce is execution.goal_review_idle_after, with zero
// read as the default.
func (e Execution) GoalReviewIdleAfterInForce() time.Duration {
	if e.GoalReviewIdleAfter <= 0 {
		return DefaultGoalReviewIdleAfter.Duration()
	}
	return e.GoalReviewIdleAfter.Duration()
}

// goalReviewIdleProblems is what is refused when the setting is read: a value
// under the shortest allowed, negative ones included.
func goalReviewIdleProblems(c Config) []string {
	if limit := c.Execution.GoalReviewIdleAfter; limit != 0 && limit < MinGoalReviewIdleAfter {
		return []string{fmt.Sprintf("execution.goal_review_idle_after must be at least %s", time.Duration(MinGoalReviewIdleAfter))}
	}
	return nil
}
