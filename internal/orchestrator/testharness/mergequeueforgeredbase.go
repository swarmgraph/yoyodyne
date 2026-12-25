package testharness

import (
	"errors"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/publish"
)

// RaceRedEverywhere is a quick fixture whose forge fails the required race
// check on every commit, the candidate's base included, and whose log of that
// job names one failing test in internal/epicjoin.
func RaceRedEverywhere(t *testing.T) (*QueueFixture, *QueueForge) {
	t.Helper()
	f, forge := QuickFixture(t, func(_, name string, _ int) publish.CheckResult {
		if name == "race" {
			return publish.CheckFailed
		}
		return publish.CheckPassed
	})
	forge.Output = func(check publish.RequiredCheck) (publish.CheckOutput, error) {
		if check.Name != "race" {
			return publish.CheckOutput{}, errors.New("only race failed")
		}
		return publish.CheckOutput{FailingTests: []string{"TestAScopeQuestion"}, Tail: "--- FAIL: TestAScopeQuestion (0.01s)\n" +
			"    operator_test.go:40: data race\nFAIL\nFAIL\texample.com/shop/internal/epicjoin\t1.2s\n"}, nil
	}
	return f, forge
}
