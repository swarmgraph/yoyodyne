package readmodel

// A run epic mode holds outside the named epics, said in status beside each
// unfinished member that shares a file with it and which files, so the operator
// can choose to add it (orchestrator's takeOutsideEpics starts the member past
// it).

import (
	"context"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/protectedpath"
)

func TestARunHeldOutsideTheEpicsNamesTheMembersSharingItsFiles(t *testing.T) {
	t.Parallel()
	_, sources := epicFixture(t)
	tracker := sources.Tracker.(statusTracker)
	surfaces := func(status, id, text string) {
		for i := range tracker.byStatus[status] {
			if tracker.byStatus[status][i].ID == id {
				tracker.byStatus[status][i].Description = text
				return
			}
		}
		t.Fatalf("no %s item %s in the fixture", status, id)
	}
	// The held run and an open member both change amendment.go and both name a
	// design, which no run writes; a finished member changed amendment.go too.
	surfaces("in_progress", "yoyodyne-stop", "conflict-surface: internal/cli/amendment.go, internal/cli/epic.go, docs/designs/one.md")
	surfaces("open", "yoyodyne-ep.3", "conflict-surface: internal/cli/amendment.go internal/cli/epic.go docs/designs/one.md")
	surfaces("closed", "yoyodyne-ep.1", "conflict-surface: internal/cli/amendment.go")
	sources.Protected = protectedpath.Protect(config.Config{Product: config.Product{Designs: "docs/designs"}})

	says := ReadStanding(context.Background(), sources).RenderEpics()
	want := "Rename the flag (yoyodyne-stop) has stopped before its next step because it is not in an epic you named. Its work is kept. " +
		"It shares files with Ask the decision (yoyodyne-ep.3), in epic Epic mode (yoyodyne-ep), over internal/cli/amendment.go, internal/cli/epic.go. " +
		"Each of those starts without waiting for it, and it is brought up to date with their changes when it goes on. " +
		"To add it: yoyo epic add yoyodyne-ep yoyodyne-stop\n"
	if !strings.Contains(says, want) {
		t.Fatalf("status says\n%s\nwant the line\n%s", says, want)
	}
	if strings.Contains(says, "docs/designs/one.md") || strings.Contains(says, "Keep the record (yoyodyne-ep.1), in epic") {
		t.Fatalf("status names a design or a finished member as shared:\n%s", says)
	}

	// Sharing nothing, the line is as it was.
	surfaces("open", "yoyodyne-ep.3", "conflict-surface: internal/other/file.go")
	says = ReadStanding(context.Background(), sources).RenderEpics()
	if !strings.Contains(says, "Rename the flag (yoyodyne-stop) has stopped before its next step because it is not in an epic you named. Its work is kept.\n") {
		t.Fatalf("with nothing shared, status says\n%s", says)
	}
}
