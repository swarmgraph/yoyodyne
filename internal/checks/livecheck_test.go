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
// and returns the repository.
func writeLiveCheck(t *testing.T, body string) string {
	t.Helper()
	repository := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repository, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repository, "scripts", "is-live"), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return repository
}

// runWrittenLiveCheck runs a check whose script the test has just written. On
// Linux, a process another parallel test forks at that moment inherits the
// write handle the script was written through until it starts its own program,
// and running the script meanwhile is refused as "text file busy". That refusal
// says nothing about the check, so it is run again, a few times at most; every
// other result is returned as it came.
func runWrittenLiveCheck(t *testing.T, check LiveCheck) LiveCheckResult {
	t.Helper()
	var got LiveCheckResult
	for try := 0; try < 20; try++ {
		got = RunLiveCheck(context.Background(), execution.OSProcessRunner{}, check)
		if !strings.Contains(got.Detail, "text file busy") {
			return got
		}
		time.Sleep(50 * time.Millisecond)
	}
	return got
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
		got := runWrittenLiveCheck(t, LiveCheck{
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
	if got := runWrittenLiveCheck(t, LiveCheck{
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
	slow := runWrittenLiveCheck(t, LiveCheck{
		Command: []string{"scripts/is-live"}, Repository: repository, Commit: "abc123", TimeLimit: 200 * time.Millisecond,
	})
	if slow.Outcome != LiveCheckFailed || !strings.Contains(slow.Detail, "time limit") {
		t.Fatalf("an overrunning check = %#v, want a failure naming its time limit", slow)
	}
	missing := RunLiveCheck(context.Background(), execution.OSProcessRunner{}, LiveCheck{
		Command: []string{"scripts/not-there"}, Repository: repository, Commit: "abc123",
	})
	if missing.Outcome != LiveCheckFailed || !strings.Contains(missing.Detail, "could not be run") {
		t.Fatalf("a check that cannot start = %#v", missing)
	}
	if LiveCheckTimeLimit != 60*time.Second {
		t.Fatalf("the live check's limit is %s, want the 60 seconds the design sets", LiveCheckTimeLimit)
	}
}
