package config

import "fmt"

// execution.harness_recovery_per_hour: the most continues the harness makes on
// its own in any hour across the product while the development manager is
// unavailable (docs/designs/forward-progress.md, point 4, "The bounds"). It
// narrows what the harness does by itself and grants nothing.

const (
	// DefaultHarnessRecoveryPerHour is the design's four.
	DefaultHarnessRecoveryPerHour = 4
	// MaxHarnessRecoveryPerHour is the most a project may set: past it the
	// harness would be continuing runs faster than a person could follow.
	MaxHarnessRecoveryPerHour = 30
)

// HarnessRecoveryPerHourInForce is execution.harness_recovery_per_hour, with
// zero read as the default.
func (e Execution) HarnessRecoveryPerHourInForce() int {
	if e.HarnessRecoveryPerHour <= 0 {
		return DefaultHarnessRecoveryPerHour
	}
	return e.HarnessRecoveryPerHour
}

// harnessRecoveryProblems refuses a negative value or one past the most allowed.
func harnessRecoveryProblems(c Config) []string {
	if limit := c.Execution.HarnessRecoveryPerHour; limit < 0 || limit > MaxHarnessRecoveryPerHour {
		return []string{fmt.Sprintf("execution.harness_recovery_per_hour must be from 1 to %d, or left out for %d", MaxHarnessRecoveryPerHour, DefaultHarnessRecoveryPerHour)}
	}
	return nil
}
