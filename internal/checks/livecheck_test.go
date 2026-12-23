package checks

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
)

// writeLiveCheck puts an executable script in a repository folder of its own
// and returns the repository. The script is written whole and closed, and the
// close checked, before anything runs it.
func writeLiveCheck(t *testing.T, body string) string {
	t.Helper()
	repository := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repository, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(repository, "scripts", "is-live"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("#!/bin/sh\n" + body + "\n"); err != nil {
		file.Close()
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	return repository
}

// textFileBusyTries bounds how often runLiveCheck runs a check again after
// Linux refused to start its script as busy.
const textFileBusyTries = 5

// runLiveCheck is RunLiveCheck for these tests' freshly written scripts.
//
// On Linux, starting a program that was just written can fail with "text file
// busy" even though the file was closed: a test running beside this one may
// fork at the moment the script is open for writing, and the new process keeps
// a copy of that descriptor until it has started its own program. That refusal
// says nothing about the live check, so the check is run again, a bounded
// number of times with a short wait; any other answer is returned at once.
func runLiveCheck(check LiveCheck) LiveCheckResult {
	return retryTextFileBusy(func() LiveCheckResult {
		return RunLiveCheck(context.Background(), execution.OSProcessRunner{}, check)
	}, 50*time.Millisecond)
}

// retryTextFileBusy calls run until it gives something other than a failure
// saying "text file busy", or textFileBusyTries calls are spent, waiting a
// little longer after each refusal.
func retryTextFileBusy(run func() LiveCheckResult, wait time.Duration) LiveCheckResult {
	for try := 1; ; try++ {
		result := run()
		if result.Outcome != LiveCheckFailed || try == textFileBusyTries || !strings.Contains(strings.ToLower(result.Detail), "text file busy") {
			return result
		}
		time.Sleep(time.Duration(try) * wait)
	}
}

// Only the busy refusal is tried again, and only so many times; any other
// failure, and any answer, comes back from the first call.
func TestOnlyATextFileBusyRefusalIsTriedAgain(t *testing.T) {
	t.Parallel()

	busy := LiveCheckResult{Outcome: LiveCheckFailed, Detail: "the live check scripts/is-live could not be run: fork/exec scripts/is-live: text file busy"}
	for name, test := range map[string]struct {
		answers []LiveCheckResult
		want    LiveCheckResult
		calls   int
	}{
		"busy then live": {answers: []LiveCheckResult{busy, busy, {Outcome: LiveCheckLive}}, want: LiveCheckResult{Outcome: LiveCheckLive}, calls: 3},
		"busy then another failure": {
			answers: []LiveCheckResult{busy, {Outcome: LiveCheckFailed, Detail: "exit code 2"}},
			want:    LiveCheckResult{Outcome: LiveCheckFailed, Detail: "exit code 2"}, calls: 2,
		},
		"another failure": {
			answers: []LiveCheckResult{{Outcome: LiveCheckFailed, Detail: "could not be run: no such file or directory"}, {Outcome: LiveCheckLive}},
			want:    LiveCheckResult{Outcome: LiveCheckFailed, Detail: "could not be run: no such file or directory"}, calls: 1,
		},
		"not yet":     {answers: []LiveCheckResult{{Outcome: LiveCheckNotYet}, {Outcome: LiveCheckLive}}, want: LiveCheckResult{Outcome: LiveCheckNotYet}, calls: 1},
		"always busy": {answers: []LiveCheckResult{busy, busy, busy, busy, busy, {Outcome: LiveCheckLive}}, want: busy, calls: textFileBusyTries},
	} {
		calls := 0
		got := retryTextFileBusy(func() LiveCheckResult {
			answer := test.answers[calls]
			calls++
			return answer
		}, 0)
		if got != test.want || calls != test.calls {
			t.Errorf("%s: got %#v after %d calls, want %#v after %d", name, got, calls, test.want, test.calls)
		}
	}
}

// Exit 0 is live, 1 is not yet, and anything else is a failed check, with the
// landed commit given to the command and its relative path found in the
// repository rather than the temporary folder it runs from.
func TestALiveCheckAnswersByItsExitCode(t *testing.T) {
	t.Parallel()

	for name, test := range map[string]struct {
		body string
		want LiveCheckOutcome
		says string
	}{
		"live":     {body: `[ "$YOYO_COMMIT" = abc123 ] || exit 3; exit 0`, want: LiveCheckLive},
		"not yet":  {body: `[ "$YOYO_COMMIT" = abc123 ] || exit 3; exit 1`, want: LiveCheckNotYet},
		"failed":   {body: `echo the service did not answer >&2; exit 2`, want: LiveCheckFailed, says: "the service did not answer"},
		"its args": {body: `[ "$1" = --service ] && [ "$2" = api ] || exit 1; exit 0`, want: LiveCheckLive},
	} {
		repository := writeLiveCheck(t, test.body)
		got := runLiveCheck(LiveCheck{
			Command: []string{"scripts/is-live", "--service", "api"}, Repository: repository, Commit: "abc123",
		})
		if got.Outcome != test.want || !strings.Contains(got.Detail, test.says) {
			t.Errorf("%s: result = %#v, want %s saying %q", name, got, test.want, test.says)
		}
	}
}

// The check runs from a temporary folder of its own, never the repository, and
// the folder is gone afterwards.
func TestALiveCheckRunsFromATemporaryFolderItLeavesNothingIn(t *testing.T) {
	t.Parallel()

	record := filepath.Join(t.TempDir(), "where")
	repository := writeLiveCheck(t, `pwd -P > "`+record+`"; touch left-behind; exit 0`)
	if got := runLiveCheck(LiveCheck{
		Command: []string{"scripts/is-live"}, Repository: repository, Commit: "abc123",
	}); got.Outcome != LiveCheckLive {
		t.Fatalf("result = %#v", got)
	}
	where, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	folder := strings.TrimSpace(string(where))
	if !strings.Contains(filepath.Base(folder), "yoyo-live-check-") {
		t.Fatalf("the check ran in %s, want a temporary folder of its own", folder)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Fatalf("the check's folder %s is still there: %v", folder, err)
	}
}

// A check that runs past its time limit, or cannot be started, is a failed
// check rather than an answer.
func TestALiveCheckThatOverrunsOrCannotStartFailed(t *testing.T) {
	t.Parallel()

	repository := writeLiveCheck(t, `sleep 5; exit 0`)
	slow := runLiveCheck(LiveCheck{
		Command: []string{"scripts/is-live"}, Repository: repository, Commit: "abc123", TimeLimit: 200 * time.Millisecond,
	})
	if slow.Outcome != LiveCheckFailed || !strings.Contains(slow.Detail, "time limit") {
		t.Fatalf("an overrunning check = %#v, want a failure naming its time limit", slow)
	}
	missing := runLiveCheck(LiveCheck{
		Command: []string{"scripts/not-there"}, Repository: repository, Commit: "abc123",
	})
	if missing.Outcome != LiveCheckFailed || !strings.Contains(missing.Detail, "could not be run") {
		t.Fatalf("a check that cannot start = %#v", missing)
	}
	if LiveCheckTimeLimit != 60*time.Second {
		t.Fatalf("the live check's limit is %s, want the 60 seconds the design sets", LiveCheckTimeLimit)
	}
}
