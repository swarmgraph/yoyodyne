package contextbundle

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The developer and the reviewer are told whether the harness owes a tag for
// the item, so neither summary says a tag will be cut when none is owed.
func TestTheWorkItemSaysWhetherAReleaseTagIsOwed(t *testing.T) {
	t.Parallel()

	origin := domain.WorkItemOrigin{Asker: domain.AskerOperator, AdmittedBy: domain.RoleProductManager}
	decided := renderWorkItem(beads.WorkItem{ID: "a", Title: "Cut v0.9.0: notes", Status: "in_progress", Origin: origin})
	if !strings.Contains(decided, "## Release tag") || !strings.Contains(decided, "the harness owes its tag") {
		t.Errorf("a decided release is not told its tag is owed:\n%s", decided)
	}
	misnamed := renderWorkItem(beads.WorkItem{ID: "b", Title: "Release v0.8.0: notes", Status: "in_progress", Labels: []string{"release"}, Origin: origin})
	if !strings.Contains(misnamed, "No release tag is owed for this item") || !strings.Contains(misnamed, "Do not say in your summary that a tag will be cut") {
		t.Errorf("a misnamed release is not told no tag is owed:\n%s", misnamed)
	}
	if ordinary := renderWorkItem(beads.WorkItem{ID: "c", Title: "Fix it", Status: "open"}); strings.Contains(ordinary, "Release tag") {
		t.Errorf("ordinary work is told about a release tag:\n%s", ordinary)
	}
}
