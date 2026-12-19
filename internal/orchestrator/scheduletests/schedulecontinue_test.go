package scheduletests

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
)

// A paused run the pass could not read for continuing is said on the pass,
// not only in its JSON.
func TestAContinuationProblemIsSaidOnThePass(t *testing.T) {
	t.Parallel()
	rendered := orchestrator.Schedule{ContinuationProblem: "read what yoyodyne-task waits on: the tracker did not answer"}.Render()
	if !strings.Contains(rendered, "was not continued: read what yoyodyne-task waits on") {
		t.Fatalf("the pass reads:\n%s\nwant the continuation problem said", rendered)
	}
}
