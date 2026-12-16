package epiccheck

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
)

// What each check of the whole epic found is read by the epic's name from its
// progress, whatever its notes hold: each check on a line of its own, oldest
// first, with the commit it read, what it found missing and which round of
// correction it was, and nothing a check found met. The third, which owes no
// correction, is read as plainly as the two that did.
func TestEveryChecksFindingIsReadByTheEpicsName(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	naming := named(t, root)
	for round := 1; round <= 3; round++ {
		checkOnce(t, root, naming, fmt.Sprintf("check-%d", round), met,
			epicprogress.Finding{Asks: fmt.Sprintf("thing %d", round), Answer: epicprogress.NotMet, Says: fmt.Sprintf("missing piece %d", round)})
	}
	said, err := storeOf(t, root).ChecksOf(epic)
	must(t, err)
	lines := strings.Split(said, "\n")
	if len(lines) != 3 {
		t.Fatalf("ChecksOf() gave %d lines, want one for each of the three checks:\n%s", len(lines), said)
	}
	for round, line := range lines {
		for _, want := range []string{
			fmt.Sprintf("check-%d,", round+1),
			"read commit " + commit,
			fmt.Sprintf("round %d of correction: thing %d: missing piece %d", round+1, round+1, round+1),
		} {
			if !strings.Contains(line, want) {
				t.Errorf("line %d is %q, want it to carry %q", round+1, line, want)
			}
		}
		if strings.Contains(line, met.Asks) {
			t.Errorf("line %d is %q, which names a thing the check found met", round+1, line)
		}
	}
	if said, err := storeOf(t, root).ChecksOf("yoyodyne-other"); err != nil || said != "" {
		t.Fatalf("ChecksOf() of an item never named = %q, %v; want nothing", said, err)
	}
}
