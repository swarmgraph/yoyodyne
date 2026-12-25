package mergequeuetests

import (
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/testharness"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// threeDesigns is a queue landing locally whose first entry is priority 4
// code with three designs admitted behind it, each changing a file of its own
// and each granted by its work item.
func threeDesigns(t *testing.T, way testharness.LandingWay) (*testharness.PromotionFixture, []runstate.MergeQueueEntry) {
	t.Helper()
	f := testharness.NewPromotionFixture(t, way)
	f.Tracker.Item.Priority = 4
	pipeline := f.Worker.Pipeline
	pipeline.Config.Checks = []string{"true"}
	pipeline.Config.DocumentChecks = []string{"true"}
	pipeline.Config.Product.Designs = "docs/designs"
	base := testharness.GitLine(t, f.Repository, "rev-parse", "main")
	admitted := f.Runs.(*testharness.AdmittedRun)
	admitted.State.BaseCommit = testharness.GitLine(t, f.Repository, "merge-base", "main", f.Head)
	var designs []runstate.MergeQueueEntry
	for _, name := range []string{"first", "second", "third"} {
		item := "yoyodyne-design-" + name
		f.Tracker.HoldsItem(beads.WorkItem{ID: item, Title: "The " + name + " design", Status: "in_progress", Priority: 2,
			Description: "Publish the " + name + " design.\nprotected-path grant: docs/designs/" + name + ".md\n"})
		design := f.AdmitAnotherFor(testharness.QueueKey, item, name+"-design", "docs/designs/"+name+".md", "# "+name+"\n")
		admitted.Others[design.RunID] = withBase(admitted.Others[design.RunID], base)
		designs = append(designs, design)
	}
	// The fixture's own code entry, admitted before the designs, waits on the
	// first design's item, so it is not code already waiting that the
	// designs may not start ahead of.
	f.Tracker.Item.Dependencies = []beads.Dependency{{ID: "yoyodyne-design-first", Type: beads.BlocksDependency, Status: "open"}}
	return f, designs
}

func TestThreeDocumentsAreCheckedReviewedAndLandedAsOneCandidate(t *testing.T) {
	t.Parallel()

	f, designs := threeDesigns(t, testharness.LandLocally)
	verification, err := f.Work()
	if err != nil || !verification.Verified || verification.Entry.EntryID != designs[0].EntryID {
		t.Fatalf("Work() verified entry %d (verified %v, refusal %q), %v; want the first design verified", verification.Entry.Order, verification.Verified, verification.Refusal, err)
	}
	generation := verification.Generation
	entries, err := generation.CandidateEntries()
	if err != nil || len(entries) != 3 || len(generation.Heads) != 3 {
		t.Fatalf("candidate entries = %#v, %v (heads %v); want all three designs", entries, err, generation.Heads)
	}
	for index, design := range designs {
		if entries[index].EntryID != design.EntryID || entries[index].Head != design.Head() || entries[index].WorkItemID != design.WorkItemID {
			t.Fatalf("entry %d of the candidate = %#v, want design %s in admission order", index+1, entries[index], design.EntryID)
		}
	}
	if !slices.Equal(generation.Checks.Commands, []string{"true"}) || generation.CheckRun == nil || len(generation.CheckRun.Results) != 1 {
		t.Fatalf("checks = %#v ran %#v, want the declared document checks run once", generation.Checks, generation.CheckRun)
	}
	if len(f.Reviewer.Requests) != 1 || len(f.Reviewer.Requests[0].CandidateEntries) != 3 {
		t.Fatalf("the reviewer was asked %d times, want once about all three designs", len(f.Reviewer.Requests))
	}
	if generation.Paths == nil || len(generation.Paths.Refused) != 0 {
		t.Fatalf("protected-path check = %#v, want each design granted by its own item", generation.Paths)
	}
	for _, design := range designs[1:] {
		if !generation.AuthoredBy("developer-session-" + strings.TrimPrefix(design.WorkItemID, "yoyodyne-design-") + "-design") {
			t.Fatalf("authors = %s and %v, want the session that wrote %s among them", generation.AuthorSession, generation.OtherAuthors, design.EntryID)
		}
	}

	promotion, err := f.Promote()
	if err != nil {
		t.Fatalf("Promote() error = %v", err)
	}
	completion := f.LandingOf(designs[0]).Completion
	if completion == nil {
		t.Fatalf("promotion = %#v, landed nothing", promotion)
	}
	if completion == nil || completion.Landed != generation.Candidate || len(completion.With) != 2 {
		t.Fatalf("completion = %#v, want the candidate landed naming the other two designs", completion)
	}
	for _, design := range designs[1:] {
		if with := f.LandingOf(design).LandedWith; with == nil || with.EntryID != designs[0].EntryID || with.Landed != generation.Candidate {
			t.Fatalf("landing of entry %d = %#v, want it landed with the first design's candidate", design.Order, with)
		}
	}
	if f.Local("main") != generation.Candidate {
		t.Fatalf("main = %s, want the candidate %s", f.Local("main"), generation.Candidate)
	}
}

func TestThreeDocumentsLandThroughOnePullRequestNamingEachItem(t *testing.T) {
	t.Parallel()

	f, designs := threeDesigns(t, testharness.LandProtected)
	generation := f.Verify()
	if len(generation.Entries) != 3 {
		t.Fatalf("candidate carries %d entries, want the three designs", len(generation.Entries))
	}
	landed, err := f.Promote()
	for tries := 0; err == nil && !landed.Landed && tries < 3; tries++ {
		landed, err = f.Promote()
	}
	if err != nil || !landed.Landed {
		t.Fatalf("Promote() = %#v, %v; want the candidate landed through its pull request", landed, err)
	}
	opened := f.Forge.OpenedRequests()
	if len(opened) != 1 {
		t.Fatalf("opened %d pull requests, want one for the candidate of three", len(opened))
	}
	if want := "3 changes: yoyodyne-design-first, yoyodyne-design-second, yoyodyne-design-third"; opened[0].Title != want {
		t.Fatalf("title = %q, want %q", opened[0].Title, want)
	}
	for _, design := range designs {
		if want := "- " + design.WorkItemID + ": " + design.WorkItemTitle + " (entry " + design.EntryID + ", run " + design.RunID; !strings.Contains(opened[0].Body, want) {
			t.Fatalf("body = %q, want %q", opened[0].Body, want)
		}
	}
	for _, design := range designs[1:] {
		if with := f.LandingOf(design).LandedWith; with == nil || with.EntryID != designs[0].EntryID {
			t.Fatalf("landing of entry %d = %#v, want it landed with the first design's candidate", design.Order, with)
		}
	}
}
