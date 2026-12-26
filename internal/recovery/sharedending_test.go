package recovery_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/recovery"
)

// A Git or GitHub command that was killed, ran out of time, was cancelled, or
// ended with no exit code used to be recorded as "failed with exit code -1:",
// and that phrase is what had it waited out. The shared wording says which of
// those happened instead, and each is still waited out, worded exactly as a
// forge or remote caller words it. What is not waited out stays an answer: a
// command that could not start, and one that exited with a code and said why.
func TestTheSharedEndingsOfAKilledCommandAreStillWaitedOut(t *testing.T) {
	t.Parallel()

	forgeFailure := func(result execution.ProcessResult, err error, said string) error {
		return fmt.Errorf("open pull request for yoyodyne/task %s", execution.DescribeEnding(result, err, said))
	}
	for name, ending := range map[string]struct {
		failure error
		waited  bool
	}{
		"killed, printing nothing":      {forgeFailure(execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: -1, Signal: "9 (killed)"}, nil, ""), true},
		"killed, printing something":    {forgeFailure(execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: -1, Signal: "15 (terminated)"}, nil, "partial"), true},
		"timed out at its limit":        {forgeFailure(execution.ProcessResult{Status: execution.ProcessTimedOut, ExitCode: -1, Limit: 2 * time.Minute}, nil, ""), true},
		"timed out at a deadline":       {forgeFailure(execution.ProcessResult{Status: execution.ProcessTimedOut, ExitCode: -1}, nil, "partial"), true},
		"cancelled by a cause":          {forgeFailure(execution.ProcessResult{Status: execution.ProcessCancelled, ExitCode: -1, CancelledBy: "the watch session restarted"}, nil, ""), true},
		"cancelled, printing nothing":   {forgeFailure(execution.ProcessResult{Status: execution.ProcessCancelled, ExitCode: -1}, nil, ""), true},
		"cancelled, printing something": {forgeFailure(execution.ProcessResult{Status: execution.ProcessCancelled, ExitCode: -1}, nil, "partial"), true},
		"no exit code and no signal":    {forgeFailure(execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: -1}, nil, ""), true},
		"could not be started":          {forgeFailure(execution.ProcessResult{ExitCode: -1}, fmt.Errorf("%w: start \"gh\": not found", execution.ErrProcessNotStarted), ""), false},
		"exited with an answer":         {forgeFailure(execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: 1}, nil, "a pull request for branch yoyodyne/task already exists"), false},
	} {
		if got := recovery.Recoverable(ending.failure); got != ending.waited {
			t.Errorf("%s: Recoverable(%q) = %v, want %v", name, ending.failure, got, ending.waited)
		}
	}
	// The refusal of a credential stays an answer whatever ended the command.
	refused := errors.New(execution.DescribeEnding(execution.ProcessResult{Status: execution.ProcessFailed, ExitCode: -1, Signal: "9 (killed)"}, nil, "Permission denied (publickey)."))
	if recovery.Recoverable(refused) {
		t.Errorf("Recoverable(%q) = true, want a refused key never waited out", refused)
	}
}
