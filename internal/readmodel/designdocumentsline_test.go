package readmodel

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/doccoverage"
)

// Status says how many documents need an update and a review and which has
// waited longest, in words, and says plainly when none is due.
func TestTheDocumentsDueLineCountsBothStatesAndNamesTheOldest(t *testing.T) {
	t.Parallel()
	since := time.Date(2026, 11, 22, 8, 0, 0, 0, time.UTC)
	oldest := DesignDocument{ID: "queue-order", State: doccoverage.StateNeedsUpdate, DueSince: since}
	due := DesignDocuments{Due: 3, NeedsUpdate: 2, NeedsReview: 1, Documents: []DesignDocument{oldest}, Oldest: &oldest}
	line := due.Line()
	for _, says := range []string{"2 need an update, 1 need a review", "the longest waiting is queue-order, needs update (since " + since.Local().Format("Jan 2, 2006"), "`yoyo document behind`"} {
		if !strings.Contains(line, says) {
			t.Errorf("line %q does not say %q", line, says)
		}
	}
	unknown := DesignDocument{ID: "lease", State: doccoverage.StateNeedsReview}
	if line := (DesignDocuments{Due: 1, NeedsReview: 1, Oldest: &unknown}).Line(); !strings.Contains(line, "with no record of when it was last true") {
		t.Errorf("line = %q", line)
	}
	if line := (DesignDocuments{Current: 2}).Line(); line != "documents due: none; all 2 that cover code are current" {
		t.Errorf("line = %q", line)
	}
}
