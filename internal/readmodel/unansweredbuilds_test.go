package readmodel

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/maystart"
)

func buildDesign(id string, built artifact.Built) artifact.Artifact {
	return artifact.Artifact{ID: id, Kind: artifact.KindDesign, Title: "Design " + id, Path: "docs/designs/" + id + ".md", Built: built, Status: artifact.StatusActive}
}

func listedIDs(list []UnansweredBuild) string {
	var ids []string
	for _, entry := range list {
		ids = append(ids, entry.WorkItemID)
	}
	return strings.Join(ids, " ")
}

// Whoever made an item, it is on the list while it names a planned document and
// holds none of the three lines, and an answer takes it off for good.
func TestAnItemNamingAPlannedDocumentIsListedUntilItIsSettled(t *testing.T) {
	t.Parallel()

	documents := []artifact.Artifact{buildDesign("lending-tools-out", artifact.BuiltProposed)}
	names := "Build docs/designs/lending-tools-out.md."
	after, before := buildsAskedFrom.Add(time.Hour), buildsAskedFrom.Add(-time.Hour)
	for name, test := range map[string]struct {
		item beads.WorkItem
		want bool
	}{
		"filed by the harness":       {beads.WorkItem{Status: "open", Description: names, Origin: domain.WorkItemOrigin{AdmittedBy: "harness"}}, true},
		"named in the title":         {beads.WorkItem{Status: "blocked", Title: "Build lending-tools-out"}, true},
		"named only in its notes":    {beads.WorkItem{Status: "open", Notes: names}, false},
		"closed since":               {beads.WorkItem{Status: "closed", Description: names, ClosedAt: after}, true},
		"closed before the date":     {beads.WorkItem{Status: "closed", Description: names, ClosedAt: before}, false},
		"settled with an empty list": {beads.WorkItem{Status: "open", Description: names, Notes: "Builds no document"}, false},
		"settled once closed":        {beads.WorkItem{Status: "closed", Description: names, ClosedAt: after, Notes: "Builds document: lending-tools-out at revision 1"}, false},
		"a link ended":               {beads.WorkItem{Status: "open", Description: names, Notes: "No longer builds document: lending-tools-out"}, false},
	} {
		if got := len(UnansweredBuilds([]beads.WorkItem{test.item}, documents, maystart.Scope{}, nil)) == 1; got != test.want {
			t.Errorf("%s: listed = %t, want %t", name, got, test.want)
		}
	}
}

func TestAnItemJoinsTheListWhenItsBuiltDocumentBecomesPartlyBuilt(t *testing.T) {
	t.Parallel()

	items := []beads.WorkItem{{ID: "ex-1", Status: "open", Description: "Add to lending-tools-out."}}
	for built, want := range map[artifact.Built]int{artifact.BuiltBuilt: 0, artifact.BuiltPartly: 1, "": 0} {
		if got := UnansweredBuilds(items, []artifact.Artifact{buildDesign("lending-tools-out", built)}, maystart.Scope{}, nil); len(got) != want {
			t.Errorf("with the document marked %q the list is %+v, want %d", built, got, want)
		}
	}
}

func TestTheListPutsOpenEpicsFirstAndClosedItemsLast(t *testing.T) {
	t.Parallel()

	at := buildsAskedFrom.Add(time.Hour)
	item := func(id, status string, admitted int) beads.WorkItem {
		return beads.WorkItem{ID: id, Title: "Work " + id, Status: status, Description: "lending-tools-out", CreatedAt: at.Add(time.Duration(admitted) * time.Minute), ClosedAt: at}
	}
	scope := maystart.Scope{On: true, Epics: []maystart.ScopeEpic{{ID: "ex-9", Members: []maystart.ScopeMember{{ID: "ex-4"}}}}}
	list := UnansweredBuilds([]beads.WorkItem{item("ex-1", "closed", 0), item("ex-2", "open", 2), item("ex-3", "open", 1), item("ex-4", "in_progress", 3)},
		[]artifact.Artifact{buildDesign("lending-tools-out", artifact.BuiltPartly)}, scope, nil)
	if got := listedIDs(list); got != "ex-4 ex-3 ex-2 ex-1" {
		t.Errorf("order = %s", got)
	}
	if section := UnansweredBuildsSection(list); !strings.Contains(section, `- Work ex-1 (ex-1), closed, names "Design lending-tools-out" (lending-tools-out; Partly built)`) || strings.Contains(section, "more are left") {
		t.Errorf("section = %s", section)
	}
}

func TestTheListShowsTwentyAndSaysHowManyAreLeft(t *testing.T) {
	t.Parallel()

	if section := UnansweredBuildsSection(nil); section != "" {
		t.Errorf("with nothing to settle the pass is handed %q", section)
	}
	var items []beads.WorkItem
	for number := range 23 {
		items = append(items, beads.WorkItem{ID: fmt.Sprintf("ex-%02d", number), Title: "Work", Status: "open", Description: "lending-tools-out"})
	}
	section := UnansweredBuildsSection(UnansweredBuilds(items, []artifact.Artifact{buildDesign("lending-tools-out", artifact.BuiltProposed)}, maystart.Scope{}, nil))
	if strings.Count(section, "\n- ") != MaxUnansweredBuildsShown || !strings.Contains(section, "3 more are left") || !strings.Contains(section, "(23)") {
		t.Errorf("section = %s", section)
	}
}

func TestAGroupingAboveADocumentsWorkIsAskedOnceWhetherItCountsAsAnEpic(t *testing.T) {
	t.Parallel()

	documents := []artifact.Artifact{buildDesign("lending-tools-out", artifact.BuiltProposed)}
	carried := domain.ConversationWith(domain.RoleDevelopmentManager)
	named := func(id string) bool { return id == "named" }
	for name, test := range map[string]struct {
		above beads.WorkItem
		notes string
		want  string
	}{
		"nobody has said":            {beads.WorkItem{ID: "ex", Status: "open", Executor: carried, Notes: "Builds no document"}, buildsLending, "ex"},
		"it counts as one":           {beads.WorkItem{ID: "ex", Status: "open", Executor: carried, Notes: "Counts as an epic"}, buildsLending, ""},
		"it does not":                {beads.WorkItem{ID: "ex", Status: "open", Executor: carried, Notes: "Does not count as an epic"}, buildsLending, ""},
		"it is closed":               {beads.WorkItem{ID: "ex", Status: "closed", Executor: carried}, buildsLending, ""},
		"a developer run carries it": {beads.WorkItem{ID: "ex", Status: "open"}, buildsLending, ""},
		"the operator named it":      {beads.WorkItem{ID: "named", Status: "open", Executor: carried}, buildsLending, ""},
		"no document's work below":   {beads.WorkItem{ID: "ex", Status: "open", Executor: carried}, "", ""},
		"also names a document":      {beads.WorkItem{ID: "ex", Status: "open", Executor: carried, Description: "See lending-tools-out."}, buildsLending, "ex"},
	} {
		items := []beads.WorkItem{test.above, {ID: "mid", Status: "closed", Parent: test.above.ID}, {ID: "piece", Status: "open", Parent: "mid", Notes: test.notes}}
		list := UnansweredBuilds(items, documents, maystart.Scope{}, named)
		if got := listedIDs(list); got != test.want {
			t.Errorf("%s: listed %q, want %q", name, got, test.want)
		}
		section := UnansweredBuildsSection(list)
		if asks := strings.Contains(section, `does it count as an epic? "epic":true`) && strings.Contains(section, `or "epic":false if`); asks != (test.want != "") {
			t.Errorf("%s: section = %s", name, section)
		}
		if test.above.Description != "" && !strings.Contains(section, "names \"Design lending-tools-out\" (lending-tools-out; Planned, not built yet); and has work under it") {
			t.Errorf("%s: both questions are not in one entry: %s", name, section)
		}
	}
}
