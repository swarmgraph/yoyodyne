package chat

import (
	"errors"
	"fmt"
)

// The two helpers below read a tracker block and report any refusal as one
// error, whether the block was refused whole or one of its actions was refused
// on its own. They exist for the many tests that check what an action may say,
// which ask only whether the harness would refuse it and in what words; tests
// of which refusal it was call extractTrackerBlock and decodeTrackerBlock.

// extractTrackerActions is extractTrackerBlock with every refused action
// reported as the error, and nothing returned to run beside it.
func extractTrackerActions(reply string) (string, []TrackerAction, int, error) {
	prose, actions, refused, requested, err := extractTrackerBlock(reply)
	if err != nil {
		return prose, actions, requested, err
	}
	if err := joinRefused(refused); err != nil {
		return "", nil, requested, err
	}
	return prose, actions, requested, nil
}

// decodeTrackerActions is decodeTrackerBlock with every refused action
// reported as the error, and nothing returned to run beside it.
func decodeTrackerActions(payload string) ([]TrackerAction, int, error) {
	actions, refused, requested, err := decodeTrackerBlock(payload)
	if err != nil {
		return actions, requested, err
	}
	if err := joinRefused(refused); err != nil {
		return nil, requested, err
	}
	return actions, requested, nil
}

func joinRefused(refused []refusedTrackerAction) error {
	var problems []error
	for _, one := range refused {
		problems = append(problems, fmt.Errorf("actions[%d]: %w", one.Action.position-1, one.Err))
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("invalid tracker actions: %w", errors.Join(problems...))
}
