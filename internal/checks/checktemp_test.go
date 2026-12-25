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

// Each check is given a new empty folder of its own as TMPDIR, named for its
// run, and the folder is gone once the check has ended, whether it passed,
// failed or was stopped at its time limit (docs/designs/low-disk-space.md,
// section 5).
func TestEachChecksTemporaryFolderIsRemovedHoweverTheCheckEnds(t *testing.T) {
	t.Parallel()

	// The passing and failing checks get a limit no busy machine reaches. The
	// one stopped at its limit sleeps far past a limit that still leaves its
	// setup many seconds, so it ends at the limit however loaded the machine.
	for _, tc := range []struct {
		name    string
		command string
		limit   time.Duration
		status  execution.ProcessStatus
	}{
		{name: "passed", command: "exit 0", limit: time.Minute, status: execution.ProcessSucceeded},
		{name: "failed", command: "exit 3", limit: time.Minute, status: execution.ProcessFailed},
		{name: "time limit", command: "sleep 600", limit: 10 * time.Second, status: execution.ProcessTimedOut},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			temporary := t.TempDir()
			said := filepath.Join(t.TempDir(), "tmpdir")
			// The check writes into its folder, and under a folder of its own
			// there, before it ends, as a build tool does.
			command := `printf '%s' "$TMPDIR" > '` + said + `' && mkdir "$TMPDIR/go-build1" && : > "$TMPDIR/go-build1/a" && ` + tc.command
			results, _, err := (Runner{Process: execution.OSProcessRunner{}, Timeout: tc.limit, TemporaryRoot: temporary}).Run(
				context.Background(),
				Request{RunID: "run-0123456789abcdef0123456789abcdef", Directory: t.TempDir(), Commands: []string{command}},
				nil,
			)
			if err != nil {
				t.Fatalf("Run() error = %v", err)
			}
			if len(results) != 1 || results[0].Process.Status != tc.status {
				t.Fatalf("results = %#v, want one check ending %s", results, tc.status)
			}
			given, err := os.ReadFile(said)
			if err != nil {
				t.Fatalf("the check did not say its TMPDIR: %v", err)
			}
			resolved, _ := filepath.EvalSymlinks(temporary)
			want := filepath.Join(resolved, CheckTemporaryFolder, "run-01234567")
			if string(given) != want {
				t.Fatalf("TMPDIR = %q, want %q", given, want)
			}
			if _, err := os.Lstat(want); !os.IsNotExist(err) {
				t.Fatalf("the check's folder %s is still there after the check ended: %v", want, err)
			}
		})
	}
}

// A folder already standing under the check's name is never handed to the
// check: it may be another check's, so the check gets the name with a suffix,
// which still begins with the id the maintenance pass reads it back by.
func TestACheckWhoseFolderNameIsTakenGetsANewFolderAndLeavesTheOtherAlone(t *testing.T) {
	t.Parallel()

	temporary := t.TempDir()
	resolved, _ := filepath.EvalSymlinks(temporary)
	standing := filepath.Join(resolved, CheckTemporaryFolder, "run-01234567")
	if err := os.MkdirAll(standing, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(standing, "theirs"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	said := filepath.Join(t.TempDir(), "tmpdir")
	results, _, err := (Runner{Process: execution.OSProcessRunner{}, TemporaryRoot: temporary}).Run(
		context.Background(),
		Request{RunID: "run-0123456789abcdef0123456789abcdef", Directory: t.TempDir(), Commands: []string{`printf '%s' "$TMPDIR" > '` + said + `'`}},
		nil,
	)
	if err != nil || len(results) != 1 || !results[0].Passed {
		t.Fatalf("Run() = %#v, %v", results, err)
	}
	given, _ := os.ReadFile(said)
	if string(given) == standing || !strings.HasPrefix(filepath.Base(string(given)), "run-01234567-") {
		t.Fatalf("TMPDIR = %q, want a new folder beside %s named from the same id", given, standing)
	}
	if _, err := os.Stat(filepath.Join(standing, "theirs")); err != nil {
		t.Fatalf("the folder already standing was touched: %v", err)
	}
	if _, err := os.Lstat(string(given)); !os.IsNotExist(err) {
		t.Fatalf("the check's own folder is still there: %v", err)
	}
}

// A link a check leaves in its folder is removed as a link: what it names,
// outside the folder, is left as it was.
func TestALinkInACheckFolderIsRemovedAsALink(t *testing.T) {
	t.Parallel()

	outside := t.TempDir()
	kept := filepath.Join(outside, "kept")
	if err := os.WriteFile(kept, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	temporary := t.TempDir()
	results, _, err := (Runner{Process: execution.OSProcessRunner{}, TemporaryRoot: temporary}).Run(
		context.Background(),
		Request{RunID: "run-0123456789abcdef0123456789abcdef", Directory: t.TempDir(), Commands: []string{`ln -s '` + outside + `' "$TMPDIR/out"`}},
		nil,
	)
	if err != nil || len(results) != 1 || !results[0].Passed {
		t.Fatalf("Run() = %#v, %v", results, err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("what the link named was removed with it: %v", err)
	}
	resolved, _ := filepath.EvalSymlinks(temporary)
	if _, err := os.Lstat(filepath.Join(resolved, CheckTemporaryFolder, "run-01234567")); !os.IsNotExist(err) {
		t.Fatalf("the check's folder is still there: %v", err)
	}
}

// A request that names TMPDIR itself, as a check run under a developer
// session's restrictions does, keeps it, and no folder is made for it.
func TestARequestNamingItsOwnTemporaryFolderKeepsIt(t *testing.T) {
	t.Parallel()

	temporary := t.TempDir()
	own := t.TempDir()
	said := filepath.Join(t.TempDir(), "tmpdir")
	results, _, err := (Runner{Process: execution.OSProcessRunner{}, TemporaryRoot: temporary}).Run(
		context.Background(),
		Request{RunID: "run-0123456789abcdef0123456789abcdef", Directory: t.TempDir(), Env: []string{"TMPDIR=" + own}, Commands: []string{`printf '%s' "$TMPDIR" > '` + said + `'`}},
		nil,
	)
	if err != nil || len(results) != 1 || !results[0].Passed {
		t.Fatalf("Run() = %#v, %v", results, err)
	}
	if given, _ := os.ReadFile(said); string(given) != own {
		t.Fatalf("TMPDIR = %q, want the request's own %q", given, own)
	}
	if _, err := os.Lstat(filepath.Join(temporary, CheckTemporaryFolder)); !os.IsNotExist(err) {
		t.Fatalf("a folder was made for a check that names its own: %v", err)
	}
}

func TestACheckFolderIsNamedWithTheFirstTwelveCharactersOfItsID(t *testing.T) {
	t.Parallel()

	for id, want := range map[string]string{
		"run-0123456789abcdef":        "run-01234567",
		"mqe-abcdef0123-generation-2": "mqe-abcdef01",
		"main-check-abc":              "main-check-a",
		"short":                       "short",
		"a/b c":                       "a-b-c",
	} {
		if got := CheckFolderID(id); got != want {
			t.Errorf("CheckFolderID(%q) = %q, want %q", id, got, want)
		}
	}
}
