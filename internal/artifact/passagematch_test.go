package artifact

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

const identityGoals = "# Lending goals\n\n## Goals\n\n" +
	"- A neighbour can borrow a tool for a week and return it.\n" +
	"- Every loan is written down with who has the tool.\n"

// identityStore holds a goals document created through the store, as its
// owner would write it, so its agreed passages already carry identities.
func identityStore(t *testing.T) Store {
	t.Helper()
	store := generatedStore(t.TempDir())
	if _, err := store.Create(domain.RoleProductManager, Draft{ID: "lending", Kind: KindGoals, Title: "Lending goals", Directory: productHome, Body: identityGoals, Reason: "created by owner"}, moment()); err != nil {
		t.Fatal(err)
	}
	return store
}

func passagesOf(t *testing.T, store Store) []PassageEntry {
	t.Helper()
	set, err := store.Load()
	if err != nil || len(set.Problems) != 0 {
		t.Fatalf("Load() = %v, %v", set.Problems, err)
	}
	found, ok := set.Find("lending")
	if !ok {
		t.Fatal("lending is not in the set")
	}
	return found.Passages
}

// A new document's agreed passages each take an identity from its first
// revision, with its address and first words, and nothing else does.
func TestANewDocumentsAgreedPassagesTakeIdentitiesFromItsFirstRevision(t *testing.T) {
	t.Parallel()

	got := passagesOf(t, identityStore(t))
	want := []PassageEntry{
		{ID: "p0.1", At: "goals/1", Words: "A neighbour can borrow a tool for a", Changed: 0},
		{ID: "p0.2", At: "goals/2", Words: "Every loan is written down with who has", Changed: 0},
	}
	if len(got) != len(want) {
		t.Fatalf("passages = %#v", got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("passages[%d] = %#v, want %#v", index, got[index], want[index])
		}
	}
}

// Rewording an agreed passage under its own heading keeps its identity, takes
// its new address and words, and records the revision that changed it; a
// passage whose words did not change keeps the revision that last did.
func TestRewordingAnAgreedPassageUnderItsHeadingKeepsItsIdentity(t *testing.T) {
	t.Parallel()

	store := identityStore(t)
	reworded := "# Lending goals\n\n## Goals\n\n" +
		"- A new goal about borrowing ladders from the shed.\n" +
		"- A neighbour can borrow a tool for two weeks and return it.\n" +
		"- Every loan is written down with who has the tool.\n"
	revise := asWordingOnly(t, store, Write{Action: WriteRevise, ID: "lending", Body: reworded, Reason: "reworded"})
	if err := store.CheckWrite(domain.RoleProductManager, revise); err != nil {
		t.Fatalf("CheckWrite() = %v", err)
	}
	amended, err := store.Amend(domain.RoleProductManager, "lending", revise.Amendment(), moment().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	got := passagesOf(t, store)
	want := []PassageEntry{
		{ID: "p1.1", At: "goals/1", Words: "A new goal about borrowing ladders from the", Changed: 1},
		{ID: "p0.1", At: "goals/2", Words: "A neighbour can borrow a tool for two", Changed: 1},
		{ID: "p0.2", At: "goals/3", Words: "Every loan is written down with who has", Changed: 0},
	}
	if amended.RevisionNumber() != 1 || len(got) != len(want) {
		t.Fatalf("revision %d, passages = %#v", amended.RevisionNumber(), got)
	}
	for index := range want {
		if got[index] != want[index] {
			t.Fatalf("passages[%d] = %#v, want %#v", index, got[index], want[index])
		}
	}
}

// A revision whose passages cannot be matched with certainty is refused when
// the write is checked, naming each passage left in words: its heading and
// its first words, old and new. Once the role says which continues which, it
// is recorded, and an earlier passage nothing continues is removed.
func TestAnUncertainMatchIsRefusedNamingEachPassageAndConfirmedOnceTheRoleSays(t *testing.T) {
	t.Parallel()

	store := identityStore(t)
	replaced := "# Lending goals\n\n## Goals\n\n" +
		"- Tools go back to their owner on time.\n" +
		"- Each borrowing is kept on record.\n"
	revise := Write{Action: WriteRevise, ID: "lending", Body: replaced, Reason: "reworded both goals"}
	err := store.CheckWrite(domain.RoleProductManager, revise)
	if err == nil {
		t.Fatal("an uncertain match was not refused")
	}
	for _, said := range []string{
		"cannot be matched with certainty",
		`p0.1, under “Goals”, which read "A neighbour can borrow a tool for a"`,
		`p0.2, under “Goals”, which read "Every loan is written down with who has"`,
		`goals/1, under “Goals”, which reads "Tools go back to their owner on time."`,
		`goals/2, under “Goals”, which reads "Each borrowing is kept on record."`,
		`{"at":"goals/1","continues":"p0.1"}`,
	} {
		if !strings.Contains(err.Error(), said) {
			t.Fatalf("the refusal does not say %q: %v", said, err)
		}
	}
	// The store refuses it too, so a caller that skipped the check cannot
	// record it.
	if _, err := store.Amend(domain.RoleProductManager, "lending", revise.Amendment(), moment().Add(time.Hour)); err == nil {
		t.Fatal("the store recorded an uncertain match")
	}

	revise.Passages = []PassageClaim{{At: "goals/1", Continues: "p0.1"}, {At: "goals/2", New: true}}
	revise = asWordingOnly(t, store, revise)
	if err := store.CheckWrite(domain.RoleProductManager, revise); err != nil {
		t.Fatalf("CheckWrite() with the role's answer = %v", err)
	}
	if _, err := store.Amend(domain.RoleProductManager, "lending", revise.Amendment(), moment().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got := passagesOf(t, store)
	if len(got) != 2 || got[0].ID != "p0.1" || got[0].Changed != 1 || got[1].ID != "p1.1" {
		t.Fatalf("passages = %#v", got)
	}
}

// A claim that names an address with no passage, an identity the header does
// not hold, or that contradicts a certain match refuses the write, naming it.
func TestAPassagesClaimThatNamesNothingOrContradictsACertainMatchIsRefused(t *testing.T) {
	t.Parallel()

	store := identityStore(t)
	for name, test := range map[string]struct {
		claim PassageClaim
		says  string
	}{
		"no passage there":      {PassageClaim{At: "goals/9", New: true}, "the new text has no passage there"},
		"an unknown identity":   {PassageClaim{At: "goals/1", Continues: "p7.1"}, "the header holds no passage p7.1"},
		"new against a match":   {PassageClaim{At: "goals/1", New: true}, "certainly continues p0.1"},
		"another than a match":  {PassageClaim{At: "goals/1", Continues: "p0.2"}, "certainly continues p0.1"},
		"neither old nor new":   {PassageClaim{At: "goals/1"}, `give it "continues", "new" or "agreed"`},
		"both old and new":      {PassageClaim{At: "goals/1", Continues: "p0.1", New: true}, "one or the other"},
		"an identity misshapen": {PassageClaim{At: "goals/1", Continues: "first"}, "is not a passage's identity"},
	} {
		err := store.CheckWrite(domain.RoleProductManager, Write{Action: WriteRevise, ID: "lending", Body: identityGoals, Reason: "unchanged", Passages: []PassageClaim{test.claim}})
		if err == nil || !strings.Contains(err.Error(), test.says) {
			t.Fatalf("%s: CheckWrite() = %v, want it to say %q", name, err, test.says)
		}
	}
}

// A passage no agreed heading covers is agreed where its owner marks it so,
// keeps an entry marked as such, and is matched through later revisions like
// any other.
func TestAMarkedPassageIsAgreedAndMatchedThroughRevisions(t *testing.T) {
	t.Parallel()

	store := identityStore(t)
	body := identityGoals + "\n## How loans are kept\n\nThe shed key stays with the street's organiser.\n"
	mark := Write{Action: WriteRevise, ID: "lending", Body: body, Reason: "marks the key rule agreed", Passages: []PassageClaim{{At: "how-loans-are-kept/1", Agreed: true}}}
	if _, err := store.Amend(domain.RoleProductManager, "lending", asWordingOnly(t, store, mark).Amendment(), moment().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got := passagesOf(t, store)
	if len(got) != 3 || got[2].ID != "p1.1" || !got[2].Marked || got[2].At != "how-loans-are-kept/1" {
		t.Fatalf("passages = %#v", got)
	}
	reworded := identityGoals + "\n## How loans are kept\n\nThe shed key always stays with the street's organiser.\n"
	if _, err := store.Amend(domain.RoleProductManager, "lending", asWordingOnly(t, store, Write{Action: WriteRevise, ID: "lending", Body: reworded, Reason: "reworded"}).Amendment(), moment().Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	got = passagesOf(t, store)
	if len(got) != 3 || got[2].ID != "p1.1" || !got[2].Marked || got[2].Changed != 2 {
		t.Fatalf("passages after rewording = %#v", got)
	}
	shown := WithIdentities(Passages(KindGoals, PlacePartOf(reworded, nil)), got, 2)
	if last := shown[len(shown)-1]; !last.Agreed || last.AgreedBy != "marked" || last.ID != "p1.1" || last.Reworded != 2 {
		t.Fatalf("the marked passage reads %#v", last)
	}
}

// A document written before identities gains them the first time its owner
// revises it, and its header changes no other way: a revision carrying no
// text leaves it without them.
func TestADocumentGainsIdentitiesOnlyWhenItsOwnerRevisesItsText(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	write(t, store, productHome+"/goals/lending.md", "---\nid: lending\nkind: goals\ntitle: Lending goals\nsupports:\n    - brief\nstatus: active\nrevision: 3\nchanged:\n    action: amended\n    by: product-manager\n    at: 2026-08-17T12:00:00Z\n    reason: r\n---\n"+identityGoals)
	title := "Lending, the goals"
	if _, err := store.Amend(domain.RoleProductManager, "lending", Amendment{Title: &title, Reason: "retitled"}, moment()); err != nil {
		t.Fatal(err)
	}
	if got := passagesOf(t, store); len(got) != 0 {
		t.Fatalf("a revision with no text wrote passages %#v", got)
	}
	body := identityGoals
	if _, err := store.Amend(domain.RoleProductManager, "lending", Amendment{Body: &body, Reason: "revised"}, moment().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := passagesOf(t, store); len(got) != 2 || got[0].ID != "p5.1" || got[1].ID != "p5.2" {
		t.Fatalf("passages after the owner's revision = %#v", got)
	}
}

// The reading marks each passage with what its header entry records, and
// says a passage was reworded only in the revision that changed it.
func TestWithIdentitiesSaysWhichPassagesWereRewordedInTheRevisionRead(t *testing.T) {
	t.Parallel()

	entries := []PassageEntry{
		{ID: "p0.1", At: "goals/1", Words: "w", Changed: 4},
		{ID: "p4.1", At: "goals/2", Words: "w", Changed: 4},
		{ID: "p0.2", At: "goals/3", Words: "w", Changed: 2},
	}
	shown := WithIdentities(Passages(KindGoals, "## Goals\n\n- one\n- two\n- three\n- four\n"), entries, 4)
	if shown[0].ID != "p0.1" || shown[0].Reworded != 4 || shown[1].Reworded != 0 || shown[2].Reworded != 0 || shown[3].ID != "" {
		t.Fatalf("shown = %#v", shown)
	}
}
