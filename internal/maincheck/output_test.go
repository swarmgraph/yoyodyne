package maincheck_test

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/oneline"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// admittedReportBytes is how much of a report's words the notes of work
// admitted from it carry (maxTrackerFailureBytes in internal/chat's
// reportNote), and so how much of them the developer run that takes the work
// is given.
const admittedReportBytes = 512

const firstRunOutput = "ok  \tgithub.com/example/fine\t0.1s\n" +
	"=== RUN   TestQueue\n" +
	"queue: connecting with OPENAI_API_KEY=sk-proj-abcdefghijklmnopqrstuvwx\n" +
	"--- FAIL: TestQueue (0.01s)\n" +
	"    queue_test.go:12: first run: got 1, want 2 (held-by-the-harness-7f3a)\n" +
	"FAIL\n" +
	"FAIL\tgithub.com/example/queue\t0.2s\n"

const secondRunOutput = "--- FAIL: TestQueue (0.01s)\n" +
	"    queue_test.go:12: second run: got 1, want 2\n" +
	"FAIL\tgithub.com/example/queue\t0.1s\n"

func TestAFailedRunKeepsEachFailingTestsOutputFromBothRunsMaskedAndTheRecordAndReportNameIt(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.check.RedactValues = []string{"held-by-the-harness-7f3a"}
	f.git.head = brokenCommit
	f.checks.then = [][]checks.Result{{failing("make race", firstRunOutput)}, {failing("make race", secondRunOutput)}}
	outcome, ran := f.look(t)
	if !ran || outcome.Run.Outcome != runstate.MainCheckFailed {
		t.Fatalf("outcome = %+v; want a failed run", outcome)
	}

	runs, err := f.runs.List()
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %+v, %v", runs, err)
	}
	path := runs[0].OutputFile
	if filepath.Dir(path) != f.check.OutputRoot || !strings.HasSuffix(path, "-"+brokenCommit[:12]+".txt") {
		t.Fatalf("recorded output file = %q; want a file for the commit under %s", path, f.check.OutputRoot)
	}
	kept, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(kept)
	first, second, found := strings.Cut(text, "run once more with only the failing tests")
	if !found {
		t.Fatalf("the file does not hold the second run:\n%s", text)
	}
	for _, want := range []string{brokenCommit, `"make race", first run`, "--- TestQueue\n", "=== RUN   TestQueue", "first run: got 1, want 2", "--- github.com/example/queue\n"} {
		if !strings.Contains(first, want) {
			t.Errorf("the first run's part does not hold %q:\n%s", want, text)
		}
	}
	if !strings.Contains(second, "second run: got 1, want 2") {
		t.Errorf("the second run's part does not hold its output:\n%s", text)
	}
	for _, secret := range []string{"sk-proj-abcdefghijklmnopqrstuvwx", "held-by-the-harness-7f3a"} {
		if strings.Contains(text, secret) {
			t.Errorf("the file holds the secret %q:\n%s", secret, text)
		}
	}

	filed, err := f.reports.List()
	if err != nil || len(filed) != 1 || filed[0].Severity != report.SeverityCritical {
		t.Fatalf("reports = %+v, %v; want one critical report", filed, err)
	}
	// The pointer comes early enough to reach the work admitted from the
	// report, and through it the developer run that takes that work.
	if admitted := oneline.Fold(filed[0].Message, admittedReportBytes); !strings.Contains(admitted, path) {
		t.Fatalf("the words an admission keeps of the report do not name %s:\n%s", path, admitted)
	}
}

func TestATestFailingUnderLoadKeepsItsOutputAndItsWarningNamesTheFile(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.git.head = brokenCommit
	f.checks.then = [][]checks.Result{{failing("make race", firstRunOutput)}, {passing("make race")}}
	outcome, ran := f.look(t)
	if !ran || outcome.Run.Outcome != runstate.MainCheckPassed || outcome.Run.OutputFile == "" {
		t.Fatalf("outcome = %+v; want a pass on the second run that names its output file", outcome)
	}
	if kept, err := os.ReadFile(outcome.Run.OutputFile); err != nil || !strings.Contains(string(kept), "first run: got 1, want 2") {
		t.Fatalf("output file = %q, %v; want the first run's failure", kept, err)
	}
	filed, err := f.reports.List()
	if err != nil || len(filed) != 1 || !strings.Contains(filed[0].Message, outcome.Run.OutputFile) {
		t.Fatalf("reports = %+v, %v; want the warning naming %s", filed, err, outcome.Run.OutputFile)
	}
}

func TestAPassingRunKeepsNoOutputFile(t *testing.T) {
	f := newFixture(t, t.TempDir())
	f.checks.results = []checks.Result{passing("make race")}
	outcome, _ := f.look(t)
	if outcome.Run.OutputFile != "" {
		t.Fatalf("a passing run names output file %q", outcome.Run.OutputFile)
	}
	if _, err := os.Stat(f.check.OutputRoot); !os.IsNotExist(err) {
		t.Fatalf("a passing run made %s: %v", f.check.OutputRoot, err)
	}
}

func TestOnlyTheLatestTwentyRunsFilesAreKept(t *testing.T) {
	f := newFixture(t, t.TempDir())
	if err := os.MkdirAll(f.check.OutputRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	// A file not named as a run's file is never counted or removed.
	other := filepath.Join(f.check.OutputRoot, "notes.txt")
	if err := os.WriteFile(other, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	var written []string
	for i := range 23 {
		f.now = f.now.Add(4 * time.Hour)
		f.git.head = fmt.Sprintf("%040x", i+0xabc)
		f.checks.then = [][]checks.Result{{failing("make race", firstRunOutput)}, {failing("make race", secondRunOutput)}}
		outcome, ran := f.look(t)
		if !ran || outcome.Run.OutputFile == "" {
			t.Fatalf("run %d = %+v; want one that kept its output", i, outcome)
		}
		written = append(written, filepath.Base(outcome.Run.OutputFile))
	}
	entries, err := os.ReadDir(f.check.OutputRoot)
	if err != nil {
		t.Fatal(err)
	}
	var left []string
	for _, entry := range entries {
		if entry.Name() != "notes.txt" {
			left = append(left, entry.Name())
		}
	}
	sort.Strings(left)
	if strings.Join(left, ",") != strings.Join(written[3:], ",") {
		t.Fatalf("files left = %v; want the latest twenty, %v", left, written[3:])
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatalf("a file that is not a run's was removed: %v", err)
	}
}
