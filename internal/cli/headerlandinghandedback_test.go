package cli

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// yoyo status shows a weekly header landing handed back because it no longer
// merges as handed back, in the words the run's summary gives, and not as
// waiting in the merge queue.
func TestStatusShowsAHeaderLandingHandedBack(t *testing.T) {
	t.Parallel()

	var out strings.Builder
	printRunQueue(&out, runstate.RunSummary{HandedBack: "it was handed back because it no longer merges onto main"})
	if got := out.String(); got != "  weekly header landing: it was handed back because it no longer merges onto main\n" {
		t.Fatalf("status prints %q", got)
	}
}
