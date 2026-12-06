package artifact

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

const guidesHome = config.DefaultGuides

func guideStore(t *testing.T) Store {
	t.Helper()
	store := newStore(t)
	store.Homes = append(store.Homes, partsHome, guidesHome)
	store.KindHomes = map[Kind]string{KindPart: partsHome, KindGuide: guidesHome, KindDesign: designsHome}
	return store
}

// withBuilt puts built into a rendered document's frontmatter, just above its
// status line.
func withBuilt(rendered, built string) string {
	return strings.Replace(rendered, "status: ", "built: "+built+"\nstatus: ", 1)
}

// A guide filed in the guides folder, a subfolder included, loads as a
// document of the guide kind with its covered code, its last check and how
// much of it is built. It is the architect's, governed as her designs are, and
// need not trace to the brief, because it supports nothing.
func TestAGuideInTheGuidesFolderLoads(t *testing.T) {
	t.Parallel()

	store := guideStore(t)
	write(t, store, guidesHome+"/running/starting.md", withBuilt(withHeader(document("starting", "guide", "Starting the product", nil, "active"), []string{"internal/supervisor"}, checkedCommit), "built")+"\n# Starting the product\n\nIt starts with the machine.\n")
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(set.Problems) != 0 || len(set.ReferenceProblems) != 0 {
		t.Fatalf("problems = %v, reference problems = %v", set.Problems, set.ReferenceProblems)
	}
	loaded, found := set.Find("starting")
	if !found || loaded.Kind != KindGuide || loaded.Path != guidesHome+"/running/starting.md" || strings.Join(loaded.Covers, ",") != "internal/supervisor" || loaded.CheckedAt != checkedCommit || loaded.Built != BuiltBuilt {
		t.Fatalf("loaded = %#v, found = %v", loaded, found)
	}
	if owner, placed := Owner(KindGuide); !placed || owner != domain.RoleArchitect {
		t.Fatalf("Owner(guide) = %q, %v", owner, placed)
	}
	if setting, _, governed := (Policy{}).Setting(KindGuide); !governed || setting != "approvals.designs" {
		t.Fatalf("Setting(guide) = %q, %v", setting, governed)
	}
	if err := Authorize(domain.RoleDeveloper, KindGuide); err == nil {
		t.Fatal("Authorize(developer, guide) = nil; a developer corrects one in a reviewed change, never through the write action")
	}
}

// An empty guides folder, or none at all, is a set with no guides rather than
// a broken load.
func TestNoGuidesFolderIsNoGuides(t *testing.T) {
	t.Parallel()

	set, err := guideStore(t).Load()
	if err != nil || len(set.Artifacts) != 0 || len(set.Problems) != 0 {
		t.Fatalf("Load() = %+v, %v", set, err)
	}
}

// The guides folder's own index, this repository's copy of it included, is a
// directory index rather than a guide: the loader skips it, so a folder that
// holds only its index is a set with no guides and nothing refused.
func TestTheGuidesFolderIndexIsSkipped(t *testing.T) {
	t.Parallel()

	index, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(guidesHome), "README.md"))
	if err != nil {
		t.Fatalf("this repository's guides folder index: %v", err)
	}
	store := guideStore(t)
	write(t, store, guidesHome+"/README.md", string(index))
	write(t, store, guidesHome+"/running/README.md", "# Running\n")
	set, err := store.Load()
	if err != nil || len(set.Artifacts) != 0 || len(set.Problems) != 0 {
		t.Fatalf("Load() = %+v, %v", set, err)
	}
}

// A guide that names something it supports, or a built value nobody defined,
// is refused by the document check with the reason.
func TestAGuideThatSupportsSomethingOrStatesAnUnknownBuiltIsRefused(t *testing.T) {
	t.Parallel()

	store := guideStore(t)
	write(t, store, guidesHome+"/supporting.md", withHeader(document("supporting", "guide", "Supporting", []string{"v1-goals"}, "active"), []string{"internal/supervisor"}, "")+"\nBody.\n")
	write(t, store, guidesHome+"/unknown-built.md", withBuilt(withHeader(document("unknown-built", "guide", "Unknown built", nil, "active"), []string{"internal/supervisor"}, ""), "mostly")+"\nBody.\n")
	write(t, store, guidesHome+"/history-built.md", withBuilt(withHeader(document("history-built", "guide", "History built", nil, "active"), []string{"internal/supervisor"}, ""), "history")+"\nBody.\n")
	write(t, store, "docs/product/goals.md", withBuilt(document("goals", "goals", "Goals", []string{"brief"}, "active"), "built")+"\n## Goals\n\n- One.\n  *Supports: x.*\n")
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	reasons := map[string]string{}
	for _, problem := range set.Problems {
		reasons[problem.Path] = problem.Reason
	}
	if !strings.Contains(reasons[guidesHome+"/supporting.md"], "a guide supports nothing") {
		t.Fatalf("supporting guide: %q", reasons[guidesHome+"/supporting.md"])
	}
	if !strings.Contains(reasons[guidesHome+"/unknown-built.md"], `built "mostly"`) {
		t.Fatalf("unknown built: %q", reasons[guidesHome+"/unknown-built.md"])
	}
	// A document that is only history moves to the history folder rather than
	// saying so in built, so "history" is refused like any other unknown value,
	// and the refusal names the three accepted ones.
	if reason := reasons[guidesHome+"/history-built.md"]; !strings.Contains(reason, `built "history" must be "proposed", "partly built", or "built", or left out`) {
		t.Fatalf("history built: %q", reason)
	}
	if _, ok := set.Find("history-built"); ok {
		t.Fatal("a guide stating built: history was read into the set")
	}
	if !strings.Contains(reasons["docs/product/goals.md"], "describes no code; leave built out") {
		t.Fatalf("goals stating built: %q", reasons["docs/product/goals.md"])
	}
}

// The architect writes a guide into the guides folder or a subfolder of it,
// and nowhere else; a
// revision that does not mention built keeps it.
func TestTheArchitectFilesAGuideInTheGuidesFolderAndARevisionKeepsBuilt(t *testing.T) {
	t.Parallel()

	store := guideStore(t)
	now := time.Date(2026, 12, 6, 18, 0, 0, 0, time.UTC)
	if err := store.checkFiling(KindGuide, designsHome); err == nil {
		t.Fatal("checkFiling() let a guide be filed among the designs")
	}
	if err := store.checkFiling(KindGuide, guidesHome+"/running"); err != nil {
		t.Fatalf("checkFiling() refused a subfolder of the guides folder: %v", err)
	}
	if _, err := store.Create(domain.RoleArchitect, Draft{ID: "upstream", Kind: KindGuide, Title: "Upstream", Supports: []string{"v1-goals"}, Directory: guidesHome, Body: "# Upstream\n", Reason: "write the guide"}, now); err == nil {
		t.Fatal("Create() recorded a guide that supports something")
	}
	created, err := store.Create(domain.RoleArchitect, Draft{ID: "starting", Kind: KindGuide, Title: "Starting the product", Covers: []string{"internal/supervisor"}, Directory: guidesHome, Body: "# Starting the product\n", Reason: "write the guide"}, now)
	if err != nil || created.Path != guidesHome+"/starting.md" {
		t.Fatalf("Create() = %+v, %v", created, err)
	}

	write(t, store, guidesHome+"/stopping.md", withBuilt(withHeader(document("stopping", "guide", "Stopping the product", nil, "active"), []string{"internal/supervisor"}, ""), "partly built")+"\n# Stopping\n")
	title := "Stopping the product, and restarting it"
	amended, err := store.Amend(domain.RoleArchitect, "stopping", Amendment{Title: &title, Reason: "retitle"}, now)
	if err != nil || amended.Built != BuiltPartly {
		t.Fatalf("Amend() = %+v, %v", amended, err)
	}
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if reloaded, found := set.Find("stopping"); !found || reloaded.Built != BuiltPartly || reloaded.Title != title {
		t.Fatalf("reloaded = %+v, %v", reloaded, found)
	}
}
