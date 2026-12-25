package execution

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
)

// DescribeEnding says how a command ended, in words that complete a sentence
// whose subject is the command: "open pull request for x failed with exit code
// 1: ...". It is the one place a caller recording a command failure gets those
// words from, so every record tells the five endings apart:
//
//   - it could not be started, with the error that refused it;
//   - it timed out, with the limit it ran past, or stopped producing output for
//     longer than its idle bound allowed;
//   - it was cancelled, and by what where its context named a cause;
//   - it was killed, with the signal;
//   - it exited, with its code.
//
// said is what the command printed, as the caller chose to keep it (its
// standard error, both streams, or only their first line, already redacted
// where it needs to be); it follows the ending, and its absence is said rather
// than left as a blank after a colon. A command that ended with exit code -1
// used to be recorded with only that number, which reads the same whether the
// command was killed, timed out, or was cancelled, and so never said whether
// trying it again could have worked.
//
// err is the error Run returned, nil where it returned none.
func DescribeEnding(result ProcessResult, err error, said string) string {
	said = strings.TrimSpace(said)
	ending := Ending(result, err)
	switch {
	case said != "":
		return ending + ": " + said
	case err != nil:
		return ending
	default:
		return ending + ", and printed nothing"
	}
}

// Ending is DescribeEnding's account of how the command ended and nothing about
// what it printed, for a caller that says something else in its place, such as
// a check that "named no failing test".
func Ending(result ProcessResult, err error) string {
	var ending string
	switch {
	case err != nil && errors.Is(err, ErrProcessNotStarted):
		ending = "could not be started: " + err.Error()
	case err != nil:
		ending = "failed before it finished: " + err.Error()
	case result.Status == ProcessTimedOut && result.Limit > 0:
		ending = fmt.Sprintf("timed out after its limit of %s", result.Limit)
	case result.Status == ProcessTimedOut:
		ending = "timed out: it ran past the deadline it was given"
	case result.Status == ProcessStalled && result.Limit > 0:
		ending = fmt.Sprintf("produced no output for %s, so it was stopped", result.Limit)
	case result.Status == ProcessStalled:
		ending = "stopped producing output, so it was stopped"
	case result.Status == ProcessCancelled && result.CancelledBy != "":
		ending = "was cancelled by " + result.CancelledBy
	case result.Status == ProcessCancelled:
		ending = "was cancelled"
	case result.Signal != "":
		ending = "was killed by signal " + result.Signal
	case result.ExitCode == -1:
		ending = "ended with no exit code and no signal the harness could read"
	default:
		ending = fmt.Sprintf("failed with exit code %d", result.ExitCode)
	}
	return ending
}

// signalOf names the signal that killed a process, such as "9 (killed)", and is
// empty for a process that exited on its own.
func signalOf(state *os.ProcessState) string {
	status, ok := state.Sys().(interface {
		Signaled() bool
		Signal() syscall.Signal
	})
	if !ok || !status.Signaled() {
		return ""
	}
	signal := status.Signal()
	return fmt.Sprintf("%d (%s)", int(signal), signal)
}

// cancelledBy is what cancelled a context, from the cause it was cancelled
// with, and empty where it was cancelled with none.
func cancelledBy(ctx context.Context) string {
	cause := context.Cause(ctx)
	if cause == nil || errors.Is(cause, context.Canceled) && cause.Error() == context.Canceled.Error() {
		return ""
	}
	return cause.Error()
}
