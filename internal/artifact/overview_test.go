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

// The starting page setup writes is replaced by the architect's first real
// version, which waits for the owner whatever the designs setting says; the
// revision after that follows the setting.
func TestTheFirstRevisionOfSetupsOverviewWaitsForTheOwnerAndTheSecondFollowsTheDesignsSetting(t *testing.T) {
	t.Parallel()

	store := overviewStore(t)
	policy := Policy{Designs: domain.ApprovalAutomatic}
	now := moment()
	setup := Write{Action: WriteCreate, ID: "overview", Kind: KindOverview, Title: "example", Directory: "docs", Body: "# example\n\nThe brief and goals are not written yet.\n", Reason: SetupOverviewReason}
	if _, err := store.Create(domain.RoleArchitect, setup.Draft(), now); err != nil {
		t.Fatalf("Create(setup's overview) error = %v", err)
	}
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if page, _ := set.Find("overview"); !page.IsSetupOverview() {
		t.Fatalf("setup's page is not recognised as setup's: %#v", page)
	}

	first := Write{Action: WriteRevise, ID: "overview", Body: "# example\n\nWhat it is, who it serves, and its parts.\n", Reason: "the first real overview"}
	if _, confirmed, err := store.PrepareConfirmation(domain.RoleArchitect, first, policy, "automatic", now.Add(time.Hour)); err != nil || confirmed {
		t.Fatalf("PrepareConfirmation(first revision of setup's page) = %v, %v; it waits for the owner", confirmed, err)
	}
	if waits, err := store.OverviewWaitsForOwner(first); err != nil || !waits {
		t.Fatalf("OverviewWaitsForOwner(first revision) = %v, %v", waits, err)
	}
	// The owner approves it, and it lands.
	if _, err := store.Amend(domain.RoleArchitect, "overview", first.Amendment(), now.Add(time.Hour)); err != nil {
		t.Fatalf("Amend() error = %v", err)
	}
	set, err = store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if page, _ := set.Find("overview"); page.IsSetupOverview() {
		t.Fatal("the architect's first real version still reads as setup's page")
	}

	second := Write{Action: WriteRevise, ID: "overview", Body: "# example\n\nWhat it is, and one more part.\n", Reason: "a part added"}
	candidate, confirmed, err := store.PrepareConfirmation(domain.RoleArchitect, second, policy, "automatic", now.Add(2*time.Hour))
	if err != nil || !confirmed {
		t.Fatalf("PrepareConfirmation(second revision) = %v, %v; it follows the designs setting", confirmed, err)
	}
	if approval, ok := candidate.Artifact.LatestApproval(); !ok || approval.Policy != "approvals.designs" {
		t.Fatalf("approval = %#v", approval)
	}
	if _, confirmed, err := store.PrepareConfirmation(domain.RoleArchitect, second, Policy{Designs: domain.ApprovalHuman}, "automatic", now.Add(2*time.Hour)); err != nil || confirmed {
		t.Fatalf("PrepareConfirmation(second revision, human setting) = %v, %v", confirmed, err)
	}
}

// Only a creation carrying setup's reason is setup's page: an overview the
// architect created, and one whose later revision merely quotes that reason,
// are not.
func TestOnlySetupsCreationIsRecognisedAsSetupsOverview(t *testing.T) {
	t.Parallel()

	at := moment()
	setups := Artifact{Kind: KindOverview, Revisions: []Revision{{Action: ActionCreated, By: domain.RoleArchitect, At: at, Reason: SetupOverviewReason}}}
	if !setups.IsSetupOverview() {
		t.Fatal("setup's creation is not recognised")
	}
	cases := map[string]Artifact{
		"the architect's creation": {Kind: KindOverview, Revisions: []Revision{{Action: ActionCreated, By: domain.RoleArchitect, At: at, Reason: "write it"}}},
		"a revision quoting setup": {Kind: KindOverview, Revisions: []Revision{
			{Action: ActionCreated, By: domain.RoleArchitect, At: at, Reason: SetupOverviewReason},
			{Action: ActionAmended, By: domain.RoleArchitect, At: at.Add(time.Hour), Reason: SetupOverviewReason},
		}},
		"a design with setup's reason": {Kind: KindDesign, Revisions: []Revision{{Action: ActionCreated, By: domain.RoleArchitect, At: at, Reason: SetupOverviewReason}}},
	}
	for name, recorded := range cases {
		if recorded.IsSetupOverview() {
			t.Errorf("%s is recognised as setup's overview", name)
		}
	}
}

// Where the project has an overview, creating a document that names no parent
// is refused when it is written, naming the parent its kind usually takes;
// the overview and an invariant are left out, and revising an older document
// that has no parent is accepted.
func TestANewDocumentNamingNoParentIsRefusedOnceAnOverviewExists(t *testing.T) {
	t.Parallel()

	store := overviewStore(t)
	now := moment()
	write(t, store, designsHome+"/old-design.md", document("old-design", "design", "An old design", nil, "active")+"\n# An old design\n\nWritten before the tree.\n")
	unplaced := Write{Action: WriteCreate, ID: "new-design", Kind: KindDesign, Title: "A new design", Directory: designsHome, Body: "# A new design\n", Reason: "design it"}
	// Before the overview exists, nothing asks for a parent.
	if err := store.CheckWrite(domain.RoleArchitect, unplaced); err != nil {
		t.Fatalf("CheckWrite() with no overview = %v", err)
	}

	overview := Write{Action: WriteCreate, ID: "overview", Kind: KindOverview, Title: "Overview", Directory: "docs", Body: "# Overview\n", Reason: "write it"}
	if err := store.CheckWrite(domain.RoleArchitect, overview); err != nil {
		t.Fatalf("CheckWrite(overview) error = %v; the overview names no parent", err)
	}
	if _, err := store.Create(domain.RoleArchitect, overview.Draft(), now); err != nil {
		t.Fatalf("Create(overview) error = %v", err)
	}

	err := store.CheckWrite(domain.RoleArchitect, unplaced)
	if err == nil {
		t.Fatal("CheckWrite() let a new design with no parent through once an overview exists")
	}
	for _, want := range []string{`"new-design" names no parent`, config.DefaultOverview, "usually sits under the part description it is about", `"parent"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q does not say %q", err, want)
		}
	}
	if _, err := store.Create(domain.RoleArchitect, unplaced.Draft(), now); err == nil {
		t.Fatal("Create() let a new design with no parent through once an overview exists")
	}
	if _, _, err := store.PrepareConfirmation(domain.RoleArchitect, unplaced, Policy{Designs: domain.ApprovalAutomatic}, "automatic", now); err == nil {
		t.Fatal("PrepareConfirmation() let a new design with no parent through once an overview exists")
	}

	placed := unplaced
	placed.Parent = "old-design"
	if err := store.CheckWrite(domain.RoleArchitect, placed); err != nil {
		t.Fatalf("CheckWrite() with a parent = %v", err)
	}

	revision := Write{Action: WriteRevise, ID: "old-design", Body: "# An old design\n\nStill unplaced, and revised.\n", Reason: "correct it"}
	if err := store.CheckWrite(domain.RoleArchitect, revision); err != nil {
		t.Fatalf("CheckWrite(revise an unplaced document) = %v; a revision is not refused for having no parent", err)
	}
	if _, err := store.Amend(domain.RoleArchitect, "old-design", revision.Amendment(), now.Add(time.Hour)); err != nil {
		t.Fatalf("Amend(an unplaced document) = %v", err)
	}
}

// The refusal names the parent each kind usually takes.
func TestUsualParentNamesTheParentEachKindUsuallyTakes(t *testing.T) {
	t.Parallel()

	cases := map[Kind]string{
		KindPart:     `a part description usually sits under the overview, "overview"`,
		KindBrief:    `a brief usually sits under the overview, "overview"`,
		KindGoals:    "a goals document usually sits under the brief",
		KindRules:    "a rules document usually sits under the brief",
		KindDecision: "a decision usually sits under the part description it is about",
		KindGuide:    "a guide usually sits under the part description its reader comes to it through",
	}
	for kind, want := range cases {
		if got := UsualParent(kind, "overview"); !strings.Contains(got, want) {
			t.Errorf("UsualParent(%s) = %q, want it to contain %q", kind, got, want)
		}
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
