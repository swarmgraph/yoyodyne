package review

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/gitworktree"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// Check output past the part kept for check results is cut, oldest check
// first, and every check's command and result is still shown, with each cut
// saying how much it left out and where the whole is.
func TestCheckOutputPastItsShareIsCutOldestFirstWithEveryResultShown(t *testing.T) {
	t.Parallel()

	var results []checks.Result
	for index := 0; index < 24; index++ {
		results = append(results, checks.Result{Command: fmt.Sprintf("make check-%02d", index), Process: execution.ProcessResult{
			ExitCode: 1,
			Stdout:   strings.Repeat(fmt.Sprintf("line of check %02d\n", index), 1<<10),
			Stderr:   strings.Repeat("e\n", 4<<10),
		}})
	}
	request := Request{RunID: "run-1", Checks: results, UntouchedReruns: strings.Repeat("r\n", 2<<10), Environments: "env ok"}
	rendered := boundedCheckResults(request)
	if len(rendered) > PostCheckReserveBytes {
		t.Fatalf("check results are %d bytes, want at most %d", len(rendered), PostCheckReserveBytes)
	}
	for _, result := range results {
		if !strings.Contains(rendered, "- "+result.Command+": passed=false status=") {
			t.Errorf("check %s is not shown with its result", result.Command)
		}
	}
	first := strings.Index(rendered, "- make check-00:")
	firstCut := strings.Index(rendered[first:], "bytes of this check's quoted output were left out")
	if firstCut < 0 || firstCut > 400 {
		t.Fatalf("the oldest check's output was not the one cut:\n%.2000s", rendered)
	}
	if !strings.Contains(rendered, "line of check 23") {
		t.Errorf("the newest check's output was cut although older ones were cut first")
	}
	if !strings.Contains(rendered, "the whole is in ") || !strings.Contains(rendered, "kept for them, oldest check first") {
		t.Errorf("a cut does not say where the whole is")
	}

	// Nothing is cut where everything fits.
	small := Request{RunID: "run-1", Checks: results[:1]}
	if got := boundedCheckResults(small); strings.Contains(got, "left out") {
		t.Errorf("a small check result was cut:\n%s", got)
	}

	// The recorded checks, from the run's record, are cut the same way.
	recorded := runstate.ChecksPassed{}
	for _, result := range results {
		recorded.Ran = append(recorded.Ran, runstate.RecordedCheck{Command: result.Command, Status: execution.ProcessSucceeded, Stdout: strings.Repeat("o", runstate.MaxRecordedCheckOutputBytes), Stderr: strings.Repeat("e", runstate.MaxRecordedCheckOutputBytes)})
	}
	for index := 0; index < 3; index++ {
		recorded.Ran = append(recorded.Ran, recorded.Ran...)
	}
	fromRecord := boundedCheckResults(Request{RunID: "run-1", RecordedChecks: &recorded})
	if len(fromRecord) > PostCheckReserveBytes || !strings.Contains(fromRecord, "quoted output were left out") {
		t.Fatalf("recorded check results are %d bytes and cut=%v, want them cut to at most %d", len(fromRecord), strings.Contains(fromRecord, "left out"), PostCheckReserveBytes)
	}
}

// Where every check's quoted output is out and the results still do not fit,
// the text rendered from the run's record is cut, saying so.
func TestTheRecordedCheckTextIsCutOnceEveryQuoteIsOut(t *testing.T) {
	t.Parallel()

	request := Request{RunID: "run-1", Checks: []checks.Result{{Command: "make test", Passed: true}}, UntouchedReruns: strings.Repeat("a rerun's first failure\n", 4<<10)}
	rendered := boundedCheckResults(request)
	if len(rendered) > PostCheckReserveBytes || !strings.Contains(rendered, "bytes of this were left out to keep the check results within") || !strings.Contains(rendered, "- make test: passed=true") {
		t.Fatalf("results are %d bytes; want the reruns cut with a note and the check still shown:\n%.1000s", len(rendered), rendered)
	}
}

// The status listing, the diff stat and the list of new files are held to 32
// KiB together, cut in order: new files, then the diff stat, then the status
// listing, each saying how many entries it left out.
func TestTheListsDescribingAChangeAreHeldTo32KiBInOrder(t *testing.T) {
	t.Parallel()

	var status, stat []string
	var newFiles []string
	for index := 0; index < 600; index++ {
		path := fmt.Sprintf("internal/pkg%02d/file_%04d.go", index/50, index)
		status = append(status, " M "+path)
		stat = append(stat, " "+path+" | 1 +")
		newFiles = append(newFiles, path)
	}
	stat = append(stat, " 600 files changed, 600 insertions(+)")
	changes := gitworktree.ChangeDiff{Status: strings.Join(status, "\n"), DiffStat: strings.Join(stat, "\n"), UntrackedFiles: newFiles}
	gotStatus, gotStat, gotNew := boundedChangeLists(changes)
	total := len(gotStatus) + len(gotStat)
	for _, line := range gotNew {
		total += len(line) + 1
	}
	if total > MaxChangeListBytes {
		t.Fatalf("lists are %d bytes together, want at most %d", total, MaxChangeListBytes)
	}
	if len(gotNew) != 1 || !strings.Contains(gotNew[0], "600 further entries of this list are left out") {
		t.Fatalf("new files = %d entries (%q...), want every one left out first and counted", len(gotNew), gotNew[0])
	}
	if !strings.Contains(gotStat, "further entries of this list are left out") || !strings.Contains(gotStat, "600 files changed") {
		t.Fatalf("diff stat was not cut next, keeping its summary line:\n%.500s", gotStat[len(gotStat)-500:])
	}
	if strings.Contains(gotStatus, "left out") {
		t.Fatalf("the status listing was cut although the diff stat still had entries")
	}

	// A change whose lists fit is shown whole.
	small := gitworktree.ChangeDiff{Status: " M a.go", DiffStat: " a.go | 1 +", UntrackedFiles: []string{"b.go"}}
	if s, d, n := boundedChangeLists(small); s != small.Status || d != small.DiffStat || len(n) != 1 {
		t.Fatalf("small lists were changed: %q %q %q", s, d, n)
	}
	rendered := renderChanges(changes, evidenceLocation{})
	if !strings.Contains(rendered, "further entries of this list are left out") {
		t.Fatalf("the reviewer's copy does not carry the cut lists")
	}
}

// The size check's measure counts the copy without the repository evidence and
// the parts that exist only after checks, tells what comes from the change from
// what does not, and names the largest parts that do not.
func TestTheCopyIsMeasuredAsTheSizeCheckCountsIt(t *testing.T) {
	t.Parallel()

	request := newRequest(nil)
	request.Context = strings.Repeat("c", 300<<10)
	request.Invariants = strings.Repeat("i", 30<<10)
	request.Changes = gitworktree.ChangeDiff{Status: " M a.go", Patch: strings.Repeat("+x\n", 10<<10)}
	request.Checks = []checks.Result{{Command: "make test", Process: execution.ProcessResult{Stdout: strings.Repeat("o", 300<<10)}}}
	request.Repository = RepositoryEvidence{Contents: []RepositoryFile{{Path: "big.go", Content: strings.Repeat("r", 300<<10)}}}
	reviewer := Reviewer{Persona: strings.Repeat("p", 10<<10)}
	size := reviewer.MeasureCopy(request)
	if size.Bytes > 420<<10 {
		t.Fatalf("measured %d bytes; the checks and the repository evidence should not be counted", size.Bytes)
	}
	if size.ChangeBytes < 28<<10 || size.ChangeBytes > 40<<10 {
		t.Fatalf("change bytes = %d, want about the rendered patch", size.ChangeBytes)
	}
	if len(size.Parts) == 0 || size.Parts[0].Name != "the work item context" || size.Parts[0].Bytes < 300<<10 {
		t.Fatalf("parts = %+v, want the work item context first", size.Parts)
	}
	if size.TooLarge() {
		t.Fatalf("a %d-byte copy was measured too large", size.Bytes)
	}
	request.Context = strings.Repeat("c", 700<<10)
	size = reviewer.MeasureCopy(request)
	if !size.TooLarge() || !size.OutsideChangeTooLarge(256<<10) {
		t.Fatalf("a copy whose item alone fills it: too large %v, outside the change %v", size.TooLarge(), size.OutsideChangeTooLarge(256<<10))
	}
	if !strings.Contains(size.Largest(2), "the work item context, ") {
		t.Fatalf("largest = %q", size.Largest(2))
	}
}
