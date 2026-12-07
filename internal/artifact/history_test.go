package artifact

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// historyStore holds two designs, one placed under the other and covering
// code, ready to be retired.
func historyStore(t *testing.T) Store {
	t.Helper()
	store := newStore(t)
	store.KindHomes = map[Kind]string{KindDesign: designsHome, KindDecision: decisionsHome}
	now := moment()
	if _, err := store.Create(domain.RoleArchitect, Draft{ID: "upkeep", Kind: KindDesign, Title: "Upkeep", Directory: designsHome, Body: "# Upkeep\n", Reason: "write it"}, now); err != nil {
		t.Fatalf("Create(upkeep) error = %v", err)
	}
	if _, err := store.Create(domain.RoleArchitect, Draft{ID: "old-design", Kind: KindDesign, Title: "Old design", Covers: []string{"internal/old"}, Parent: "upkeep", Directory: designsHome, Body: "# Old design\n\nWhat was decided.\n", Reason: "write it"}, now); err != nil {
		t.Fatalf("Create(old-design) error = %v", err)
	}
	return store
}

// A retire moves the file into the history folder under the folder of its
// kind, clears what it covers and its parent, records the reason as its
// changed line, and the id still resolves. It is never in force again, so it
// is never handed to a run or checked after a landing, and it is never revised.
func TestARetireMovesTheDocumentIntoTheHistoryFolder(t *testing.T) {
	t.Parallel()

	store := historyStore(t)
	retired, err := store.Retire(domain.RoleArchitect, "old-design", "replaced by the upkeep design", moment().Add(time.Hour))
	if err != nil {
		t.Fatalf("Retire() error = %v", err)
	}
	if retired.Path != historyHome+"/designs/old-design.md" {
		t.Fatalf("retired to %s", retired.Path)
	}
	if _, err := os.Lstat(filepath.Join(store.RepositoryRoot, designsHome, "old-design.md")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the file it moved from is still there: %v", err)
	}
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(set.Problems) != 0 {
		t.Fatalf("problems = %v", set.Problems)
	}
	loaded, found := set.Find("old-design")
	if !found || loaded.Path != historyHome+"/designs/old-design.md" {
		t.Fatalf("the retired id does not resolve: %#v, %v", loaded, found)
	}
	ended, hasEnding := loaded.Ended()
	if loaded.Status != StatusRetired || !hasEnding || ended.Action != ActionRetired || ended.Reason != "replaced by the upkeep design" {
		t.Fatalf("retired = %#v", loaded)
	}
	if len(loaded.Covers) != 0 || loaded.CheckedAt != "" || loaded.Parent != "" {
		t.Fatalf("covers %v, checked at %q and parent %q were kept", loaded.Covers, loaded.CheckedAt, loaded.Parent)
	}
	for _, current := range set.InForce() {
		if current.ID == "old-design" {
			t.Fatal("a retired document is still in force, so it would be handed to runs and checked after landings")
		}
	}
	if body := documentBody(t, store, loaded.Path); !strings.Contains(body, "What was decided.") || strings.Contains(body, "Part of:") {
		t.Fatalf("body = %q", body)
	}

	title := "Revived"
	if _, err := store.Amend(domain.RoleArchitect, "old-design", Amendment{Title: &title, Reason: "revive it"}, moment().Add(2*time.Hour)); err == nil {
		t.Fatal("Amend() revised a retired document")
	}
	if err := store.CheckWrite(domain.RoleArchitect, Write{Action: WriteRevise, ID: "old-design", Body: "# Old\n", Reason: "revive it"}); err == nil {
		t.Fatal("CheckWrite() let a retired document be revised")
	}
	if _, err := store.Retire(domain.RoleArchitect, "old-design", "again", moment().Add(2*time.Hour)); err == nil {
		t.Fatal("Retire() retired a document twice")
	}
	if _, err := store.Approve("old-design", "approved afterwards", moment().Add(2*time.Hour)); err == nil {
		t.Fatal("Approve() wrote into the history folder")
	}
}

// A retire is refused while any file outside the history folder links to the
// document, and the refusal names each of them. A link from inside the history
// folder does not hold it back, and nothing is written while it is refused.
func TestARetireIsRefusedWhileFilesOutsideTheHistoryFolderLinkToIt(t *testing.T) {
	t.Parallel()

	store := historyStore(t)
	write(t, store, "README.md", "# Read me\n\nSee [the old design](docs/designs/old-design.md#old-design).\n")
	write(t, store, "docs/guides/running.md", "# Running\n\nSee [it](/docs/designs/old-design.md).\n")
	write(t, store, historyHome+"/diagnoses/past.md", "# Past\n\nSee [it](../../designs/old-design.md).\n")
	write(t, store, "docs/elsewhere.md", "# Elsewhere\n\n`[not a link](designs/old-design.md)` and [another](designs/upkeep.md).\n")
	before := snapshot(t, store.RepositoryRoot)

	_, err := store.Retire(domain.RoleArchitect, "old-design", "replaced", moment().Add(time.Hour))
	var linked *LinkedError
	if !errors.As(err, &linked) {
		t.Fatalf("Retire() error = %v, want a refusal naming the files that link to it", err)
	}
	if want := []string{"README.md", "docs/guides/running.md"}; !reflect.DeepEqual(linked.Linking, want) {
		t.Fatalf("linking = %v, want %v", linked.Linking, want)
	}
	if !strings.Contains(err.Error(), "README.md, docs/guides/running.md") {
		t.Fatalf("the refusal does not name the files: %v", err)
	}
	assertUnchanged(t, before, snapshot(t, store.RepositoryRoot))

	retire := Write{Action: WriteRetire, ID: "old-design", Reason: "replaced"}
	if err := store.CheckWrite(domain.RoleArchitect, retire); !errors.As(err, &linked) {
		t.Fatalf("CheckWrite(retire) = %v, want the same refusal before anybody is asked", err)
	}

	write(t, store, "README.md", "# Read me\n\nSee [the upkeep design](docs/designs/upkeep.md).\n")
	write(t, store, "docs/guides/running.md", "# Running\n")
	if _, err := store.Retire(domain.RoleArchitect, "old-design", "replaced", moment().Add(time.Hour)); err != nil {
		t.Fatalf("Retire() once nothing links to it: %v", err)
	}
}

// The retire action carries the id and the reason and nothing else, and is
// confirmed as the file it lands in the history folder, bound to the file it
// moves from, which the run publishing it removes.
func TestTheRetireActionIsConfirmedAsAMoveIntoTheHistoryFolder(t *testing.T) {
	t.Parallel()

	store := historyStore(t)
	carried := Write{Action: WriteRetire, ID: "old-design", Reason: "replaced", Body: "# Old\n", Title: "Old"}
	if err := carried.Validate(); err == nil || !strings.Contains(err.Error(), "refuses title, body") {
		t.Fatalf("Validate() of a retire carrying a body and a title = %v", err)
	}
	if err := (Write{Action: WriteRetire, ID: "old-design"}).Validate(); err == nil {
		t.Fatal("Validate() accepted a retire with no reason")
	}

	retire := Write{Action: WriteRetire, ID: "old-design", Reason: "replaced by the upkeep design"}
	if got := retire.Describe(); got != "retire old-design into the history folder" {
		t.Fatalf("Describe() = %q", got)
	}
	before, err := os.ReadFile(filepath.Join(store.RepositoryRoot, designsHome, "old-design.md"))
	if err != nil {
		t.Fatalf("ReadFile() error = %v", err)
	}
	candidate, confirmed, err := store.PrepareConfirmation(domain.RoleArchitect, retire, Policy{Designs: domain.ApprovalAutomatic}, "automatic", moment().Add(time.Hour))
	if err != nil || !confirmed {
		t.Fatalf("PrepareConfirmation(retire) = %v, %v", confirmed, err)
	}
	if candidate.From != designsHome+"/old-design.md" || candidate.Artifact.Path != historyHome+"/designs/old-design.md" || candidate.Before != DocumentIdentity(before) {
		t.Fatalf("candidate from %q to %q, before %q", candidate.From, candidate.Artifact.Path, candidate.Before)
	}
	if want := []string{designsHome + "/old-design.md", historyHome + "/designs/old-design.md"}; !reflect.DeepEqual(candidate.Changes(), want) || candidate.Source() != candidate.From {
		t.Fatalf("changes = %v, source = %q", candidate.Changes(), candidate.Source())
	}
	if err := candidate.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
	parsed, err := ParseDocument([]byte(candidate.Content))
	if err != nil || parsed.Status != StatusRetired || len(parsed.Covers) != 0 || parsed.Parent != "" {
		t.Fatalf("content = %#v, %v", parsed, err)
	}
	moved := candidate
	moved.From = moved.Artifact.Path
	if err := moved.Validate(); err == nil {
		t.Fatal("Validate() accepted a retire that moves a document onto itself")
	}

	// A retire is still governed by where the document was filed: product
	// intent ending is the operator's, whatever the designs setting says.
	if _, err := store.Create(domain.RoleProductManager, Draft{ID: "old-goals", Kind: KindGoals, Title: "Old goals", Supports: []string{"brief"}, Directory: productHome, Body: "# Old goals\n\n## Goals\n\n- One.\n", Reason: "write it"}, moment()); err != nil {
		t.Fatalf("Create(old-goals) error = %v", err)
	}
	if _, confirmed, err := store.PrepareConfirmation(domain.RoleProductManager, Write{Action: WriteRetire, ID: "old-goals", Reason: "yoyodyne-x: replaced"}, Policy{Designs: domain.ApprovalAutomatic, Goals: domain.ApprovalAutomatic}, "automatic", moment().Add(time.Hour)); err != nil || confirmed {
		t.Fatalf("PrepareConfirmation(retire goals) = %v, %v; ending product intent is the operator's", confirmed, err)
	}
}

// A document in the history folder that has not stopped applying is refused
// when the set loads, and the overview is never retired.
func TestTheHistoryFolderKeepsOnlyDocumentsThatStoppedApplying(t *testing.T) {
	t.Parallel()

	store := overviewStore(t)
	store.History = historyHome
	write(t, store, historyHome+"/designs/still-active.md", document("still-active", "design", "Still active", nil, "active")+"\n# Still active\n")
	write(t, store, historyHome+"/diagnoses/an-account.md", "# An account with no header, which is not read\n")
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if _, found := set.Find("still-active"); found || len(set.Problems) != 1 || !strings.Contains(set.Problems[0].Reason, "keeps only documents that stopped applying") {
		t.Fatalf("found = %v, problems = %v", found, set.Problems)
	}

	if _, err := store.Create(domain.RoleArchitect, Draft{ID: "overview", Kind: KindOverview, Title: "Overview", Directory: "docs", Body: "# Overview\n", Reason: "write it"}, moment()); err != nil {
		t.Fatalf("Create(overview) error = %v", err)
	}
	if _, err := store.Retire(domain.RoleArchitect, "overview", "no longer wanted", moment().Add(time.Hour)); err == nil || !strings.Contains(err.Error(), "revised rather than retired") {
		t.Fatalf("Retire(overview) = %v", err)
	}
	if _, err := store.Create(domain.RoleArchitect, Draft{ID: "into-history", Kind: KindDesign, Title: "Filed in history", Directory: historyHome + "/designs", Body: "# Filed\n", Reason: "write it"}, moment()); err == nil {
		t.Fatal("Create() filed a new document in the history folder")
	}
}
