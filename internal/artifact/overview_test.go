package artifact

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// overviewStore is a store that files the overview at its one file, as
// StoreFor assembles it.
func overviewStore(t *testing.T) Store {
	t.Helper()
	store := newStore(t)
	store.Overview = config.DefaultOverview
	store.KindHomes = map[Kind]string{KindDesign: designsHome, KindDecision: decisionsHome, KindOverview: "docs"}
	return store
}

// The overview at its one file loads as the overview kind, owned by the
// architect and governed as her designs are, and need not trace to the brief.
func TestTheOverviewAtItsOneFileLoads(t *testing.T) {
	t.Parallel()

	store := overviewStore(t)
	write(t, store, config.DefaultOverview, document("overview", "overview", "Yoyodyne", nil, "active")+"\n# Yoyodyne\n\nWhat it is.\n")
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(set.Problems) != 0 || len(set.ReferenceProblems) != 0 {
		t.Fatalf("problems = %v, reference problems = %v", set.Problems, set.ReferenceProblems)
	}
	loaded, found := set.Find("overview")
	if !found || loaded.Kind != KindOverview || loaded.Path != config.DefaultOverview {
		t.Fatalf("loaded = %#v, found = %v", loaded, found)
	}
	if owner, placed := Owner(KindOverview); !placed || owner != domain.RoleArchitect {
		t.Fatalf("Owner(overview) = %q, %v", owner, placed)
	}
	if setting, _, governed := (Policy{}).Setting(KindOverview); !governed || setting != "approvals.designs" {
		t.Fatalf("Setting(overview) = %q, %v", setting, governed)
	}
}

// A second overview, or one filed anywhere else, is refused when the set
// loads, and so is another kind of document at the overview's file.
func TestAnOverviewFiledElsewhereIsRefused(t *testing.T) {
	t.Parallel()

	store := overviewStore(t)
	write(t, store, config.DefaultOverview, document("overview", "overview", "Yoyodyne", nil, "active")+"\n# Yoyodyne\n")
	write(t, store, designsHome+"/second-overview.md", document("second-overview", "overview", "Another overview", nil, "active")+"\n# Another\n")
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if _, found := set.Find("second-overview"); found {
		t.Fatal("a second overview filed among the designs was read")
	}
	if len(set.Problems) != 1 || set.Problems[0].Path != designsHome+"/second-overview.md" || !strings.Contains(set.Problems[0].Reason, "the one overview is filed at") {
		t.Fatalf("problems = %v", set.Problems)
	}
	if _, found := set.Find("overview"); !found {
		t.Fatal("the overview at its own file was dropped over a second one elsewhere")
	}

	other := overviewStore(t)
	write(t, other, config.DefaultOverview, document("overview", "design", "Not an overview", nil, "active")+"\n# Not\n")
	set, err = other.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(set.Problems) != 1 || !strings.Contains(set.Problems[0].Reason, "rather than overview") {
		t.Fatalf("problems = %v", set.Problems)
	}
}

// The overview is created only at its one file under the id that file gives
// it, names no parent and covers no code; another kind is not filed there.
func TestTheOverviewIsCreatedOnlyAtItsOneFile(t *testing.T) {
	t.Parallel()

	store := overviewStore(t)
	now := moment()
	refusals := map[string]Write{
		"another id":           {Action: WriteCreate, ID: "product-overview", Kind: KindOverview, Title: "Overview", Directory: "docs", Body: "# Overview\n", Reason: "write it"},
		"another folder":       {Action: WriteCreate, ID: "overview", Kind: KindOverview, Title: "Overview", Directory: designsHome, Body: "# Overview\n", Reason: "write it"},
		"a parent":             {Action: WriteCreate, ID: "overview", Kind: KindOverview, Title: "Overview", Directory: "docs", Parent: "brief", Body: "# Overview\n", Reason: "write it"},
		"covered code":         {Action: WriteCreate, ID: "overview", Kind: KindOverview, Title: "Overview", Directory: "docs", Covers: &[]string{"internal"}, Body: "# Overview\n", Reason: "write it"},
		"a design at its file": {Action: WriteCreate, ID: "overview", Kind: KindDesign, Title: "Overview", Directory: "docs", Body: "# Overview\n", Reason: "write it"},
	}
	for name, refused := range refusals {
		if err := store.CheckWrite(domain.RoleArchitect, refused); err == nil {
			t.Errorf("CheckWrite() with %s = nil", name)
		}
		if refused.Kind == KindOverview {
			if _, err := store.Create(domain.RoleArchitect, refused.Draft(), now); err == nil {
				t.Errorf("Create() with %s = nil", name)
			}
		}
	}
	creation := Write{Action: WriteCreate, ID: "overview", Kind: KindOverview, Title: "Overview", Directory: "docs", Body: "# Overview\n", Reason: "write it"}
	if err := store.CheckWrite(domain.RoleProductManager, creation); err == nil {
		t.Fatal("CheckWrite() let the Lead Product Manager write the overview, which is the architect's")
	}
	if err := store.CheckWrite(domain.RoleArchitect, creation); err != nil {
		t.Fatalf("CheckWrite() error = %v", err)
	}
	created, err := store.Create(domain.RoleArchitect, creation.Draft(), now)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.Path != config.DefaultOverview {
		t.Fatalf("created at %s", created.Path)
	}
	if err := store.CheckWrite(domain.RoleArchitect, creation); err == nil {
		t.Fatal("CheckWrite() let a second overview be created over the first")
	}
	filing, err := store.Filing(domain.RoleArchitect)
	if err != nil {
		t.Fatalf("Filing() error = %v", err)
	}
	if !containsHome(filing, KindHome{Kind: KindOverview, Directory: "docs"}) {
		t.Fatalf("Filing() = %v", filing)
	}
}

// Creating the overview waits on the operator whatever the designs setting
// says; a revision of it after that follows the setting.
func TestTheOverviewsFirstVersionWaitsOnTheOperatorAndItsRevisionsFollowTheDesignsSetting(t *testing.T) {
	t.Parallel()

	store := overviewStore(t)
	policy := Policy{Designs: domain.ApprovalAutomatic}
	now := moment()
	creation := Write{Action: WriteCreate, ID: "overview", Kind: KindOverview, Title: "Overview", Directory: "docs", Body: "# Overview\n", Reason: "write it"}
	if _, confirmed, err := store.PrepareConfirmation(domain.RoleArchitect, creation, policy, "automatic", now); err != nil || confirmed {
		t.Fatalf("PrepareConfirmation(create overview) = %v, %v; the first version is the operator's", confirmed, err)
	}
	if _, err := store.Create(domain.RoleArchitect, creation.Draft(), now); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	revision := Write{Action: WriteRevise, ID: "overview", Body: "# Overview\n\nMore.\n", Reason: "say more"}
	candidate, confirmed, err := store.PrepareConfirmation(domain.RoleArchitect, revision, policy, "automatic", now.Add(time.Hour))
	if err != nil || !confirmed {
		t.Fatalf("PrepareConfirmation(revise overview) = %v, %v; a revision follows the designs setting", confirmed, err)
	}
	if approval, ok := candidate.Artifact.LatestApproval(); !ok || approval.Policy != "approvals.designs" {
		t.Fatalf("approval = %#v", approval)
	}
	if _, confirmed, err := store.PrepareConfirmation(domain.RoleArchitect, revision, Policy{Designs: domain.ApprovalHuman}, "automatic", now.Add(time.Hour)); err != nil || confirmed {
		t.Fatalf("PrepareConfirmation(revise overview, human setting) = %v, %v", confirmed, err)
	}
}

func containsHome(filing []KindHome, wanted KindHome) bool {
	for _, home := range filing {
		if home == wanted {
			return true
		}
	}
	return false
}
