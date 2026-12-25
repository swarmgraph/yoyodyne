//go:build unix

package execution

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Each of the five ways a command can end is recorded in words of its own. A
// command that ended with exit code -1 used to be recorded with that number
// alone, which reads the same whether it was killed, ran out of time, or was
// cancelled, so nobody reading the record could say whether trying it again
// would have worked.
func TestDescribeEndingTellsTheFiveEndingsApart(t *testing.T) {
	t.Parallel()

	// The budget is fired by the test itself, so what ends the process is the
	// limit and not a guess at how long a loaded machine takes to start one.
	spent := func(time.Duration) (<-chan time.Time, func()) {
		fired := make(chan time.Time, 1)
		fired <- time.Now()
		return fired, func() {}
	}
	cancelled, cancel := context.WithCancelCause(context.Background())
	cancel(errors.New("the operator stopped the run"))

	for _, ending := range []struct {
		name    string
		runner  OSProcessRunner
		ctx     context.Context
		command Command
		want    []string
		refuse  []string
	}{
		{
			name:    "could not be started",
			command: Command{Name: filepath.Join(t.TempDir(), "no-such-binary")},
			want:    []string{"could not be started: ", "no-such-binary"},
		},
		{
			name:    "timed out",
			runner:  OSProcessRunner{budget: spent},
			command: Command{Name: "sh", Args: []string{"-c", "sleep 30"}, Timeout: 90 * time.Second},
			want:    []string{"timed out after its limit of 1m30s, and printed nothing"},
		},
		{
			name:    "cancelled",
			ctx:     cancelled,
			command: Command{Name: "sh", Args: []string{"-c", "exit 0"}},
			want:    []string{"was cancelled by the operator stopped the run, and printed nothing"},
		},
		{
			name:    "killed",
			command: Command{Name: "sh", Args: []string{"-c", "kill -9 $$"}},
			want:    []string{"was killed by signal 9 (killed), and printed nothing"},
			refuse:  []string{"exit code"},
		},
		{
			name:    "exited",
			command: Command{Name: "sh", Args: []string{"-c", "echo 'no such pull request' >&2; exit 3"}},
			want:    []string{"failed with exit code 3: no such pull request"},
		},
	} {
		t.Run(ending.name, func(t *testing.T) {
			t.Parallel()
			ctx := ending.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			result, err := ending.runner.Run(ctx, ending.command, nil)
			said := DescribeEnding(result, err, result.Stderr)
			for _, want := range ending.want {
				if !strings.Contains(said, want) {
					t.Errorf("DescribeEnding() = %q, want it to say %q", said, want)
				}
			}
			for _, refused := range ending.refuse {
				if strings.Contains(said, refused) {
					t.Errorf("DescribeEnding() = %q, want it not to say %q", said, refused)
				}
			}
		})
	}
}

// A process the runner stopped for going quiet says how long it was quiet, and
// one ended by a deadline on the caller's context says so without a limit it
// was never given.
func TestDescribeEndingSaysTheIdleBoundAndAContextDeadline(t *testing.T) {
	t.Parallel()

	stalled := DescribeEnding(ProcessResult{Status: ProcessStalled, ExitCode: -1, Limit: 5 * time.Minute}, nil, "")
	if stalled != "produced no output for 5m0s, so it was stopped, and printed nothing" {
		t.Errorf("stalled = %q", stalled)
	}
	deadline := DescribeEnding(ProcessResult{Status: ProcessTimedOut, ExitCode: -1}, nil, "partial")
	if deadline != "timed out: it ran past the deadline it was given: partial" {
		t.Errorf("deadline = %q", deadline)
	}
	unread := DescribeEnding(ProcessResult{Status: ProcessFailed, ExitCode: -1}, nil, "")
	if strings.Contains(unread, "exit code -1") {
		t.Errorf("unread = %q, want no bare exit code -1", unread)
	}
}
