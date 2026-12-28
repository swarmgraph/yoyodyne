package cli

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The pass as a watch session starts reads the project's committed documents
// and records, in the project's own follow-ups, one for the link the brief is
// missing to a design under it, and says so on the session's log. A second
// start writes and says nothing.
func TestAWatchSessionsStartWritesAFollowUpForALinkMissingOnTheTargetBranch(t *testing.T) {
	t.Parallel()
	configPath, _ := treeProject(t, overviewAndBrief(map[string]string{"docs/designs/queue.md": designUnder("queue", "brief")}))
	parts, err := buildComponents(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	writeChildLinksAtStart(context.Background(), configPath, &log)
	store, err := runstate.NewFollowUpStore(parts.stateRoot, parts.config.Product.ID)
	if err != nil {
		t.Fatal(err)
	}
	kept, err := store.List()
	if err != nil || len(kept) != 1 {
		t.Fatalf("kept = %+v, %v, log %q; want one follow-up", kept, err, log.String())
	}
	if got := kept[0]; got.Owner != ownership.MoverProductManager || got.Check.Name != followup.CheckChildLinked ||
		got.Check.Arguments[followup.ArgParent] != "brief" || got.Check.Arguments[followup.ArgChild] != "queue" {
		t.Fatalf("follow-up = %+v, want the Lead Product Manager's, for the brief's link to the design", got)
	}
	if from := kept[0].ReadFrom; from == nil || from.Branch != "main" || len(from.Commit) != 40 {
		t.Fatalf("read from %+v, want main at its commit", from)
	}
	if !strings.Contains(log.String(), "wrote 1 follow-up") {
		t.Fatalf("log = %q, want what was written", log.String())
	}
	log.Reset()
	writeChildLinksAtStart(context.Background(), configPath, &log)
	if again, err := store.List(); err != nil || len(again) != 1 || log.Len() != 0 {
		t.Fatalf("a second start kept %d, %v, and said %q; want nothing more", len(again), err, log.String())
	}

	writeChildLinksAtStart(context.Background(), filepath.Join(t.TempDir(), "absent.yaml"), &log)
	if !strings.Contains(log.String(), "could not read which parents are missing a link") {
		t.Fatalf("log = %q, want the start that could not read to say so", log.String())
	}
}
