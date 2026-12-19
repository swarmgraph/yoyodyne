package epicprogress

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/epicscope"
)

// What each check of the whole epic found carries, for a check that could not
// tell and owes a correction, the evidence the Lead Product Manager named for
// it, whole, because that answer is kept nowhere else a role reads. A check that
// found something missing owes what it found, which its line already says, so
// it is not said twice.
func TestChecksSaidCarriesTheWholeEvidenceACorrectionOwes(t *testing.T) {
	t.Parallel()
	named := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	epic := epicscope.Epic{WorkItemID: epicA, NamedAt: named}
	evidence := strings.Repeat("The browser test has no recorded run on this machine. ", 50) + "What would settle it is that test passing in a run the harness records."
	entry := Entry{Checks: []Check{
		{ID: "check-tell", Commit: "c1", Found: FoundCannotTell, At: named.Add(time.Hour),
			Findings: []Finding{{Asks: "the browser test passes", Answer: CannotBeTold, Says: "no run shows it"}},
			Owed:     &Correction{Missing: evidence, At: named.Add(2 * time.Hour)}},
		{ID: "check-asking", Commit: "c2", Found: FoundCannotTell, At: named.Add(3 * time.Hour),
			Findings: []Finding{{Asks: "the page loads", Answer: CannotBeTold, Says: "not run"}}},
		{ID: "check-missing", Commit: "c3", Found: FoundNotMet, At: named.Add(4 * time.Hour),
			Findings: []Finding{{Asks: "the guide is written", Answer: NotMet, Says: "it is not"}},
			Owed:     &Correction{Missing: "the guide is written: it is not", At: named.Add(5 * time.Hour)}},
	}}
	lines := strings.Split(ChecksSaid(epic, entry), "\n")
	if len(lines) != 3 {
		t.Fatalf("ChecksSaid gave %d lines, want 3:\n%s", len(lines), strings.Join(lines, "\n"))
	}
	if want := "could not tell: the browser test passes: no run shows it. The correction it owes has to give this evidence, as the Lead Product Manager named it: " + evidence; !strings.HasSuffix(lines[0], want) {
		t.Errorf("the check that owes a correction for evidence says\n%s\nwant it to end\n%s", lines[0], want)
	}
	if strings.Contains(lines[1], "The correction it owes") {
		t.Errorf("a check whose question is not yet answered names a correction:\n%s", lines[1])
	}
	if strings.Count(lines[2], "the guide is written: it is not") != 1 || strings.Contains(lines[2], "The correction it owes") {
		t.Errorf("a check that found something missing says it other than once:\n%s", lines[2])
	}
}
