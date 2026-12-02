package artifact

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

const checkedCommit = "0123456789abcdef0123456789abcdef01234567"

// withHeader puts covers and checked_at into a rendered document's
// frontmatter, just above its status line.
func withHeader(rendered string, covers []string, checkedAt string) string {
	var header strings.Builder
	if len(covers) > 0 {
		header.WriteString("covers:\n")
		for _, entry := range covers {
			header.WriteString("    - " + entry + "\n")
		}
	}
	if checkedAt != "" {
		header.WriteString("checked_at: " + checkedAt + "\n")
	}
	return strings.Replace(rendered, "status: ", header.String()+"status: ", 1)
}

// A design names the code it covers and the commit it was last checked at, and
// both survive a load and an amendment that does not mention them, so a
// revision of the prose never loses what the document covers.
func TestCoveredCodeAndLastCheckAreReadAndKeptThroughAnAmendment(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	write(t, store, designsHome+"/merge-queue.md", withHeader(document("merge-queue", "design", "The merge queue", nil, "active"),
		[]string{"internal/orchestrator/queue.go", "internal/publish"}, checkedCommit)+"\nHow the queue works.\n")

	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(set.Problems) != 0 {
		t.Fatalf("problems = %v", set.Problems)
	}
	loaded, _ := set.Find("merge-queue")
	if strings.Join(loaded.Covers, ",") != "internal/orchestrator/queue.go,internal/publish" || loaded.CheckedAt != checkedCommit {
		t.Fatalf("loaded = %#v", loaded)
	}

	body := "\nHow the queue works now.\n"
	amended, err := store.Amend(domain.RoleArchitect, "merge-queue", Amendment{Body: &body, Reason: "say how it works now"}, time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Amend() error = %v", err)
	}
	if strings.Join(amended.Covers, ",") != "internal/orchestrator/queue.go,internal/publish" || amended.CheckedAt != checkedCommit {
		t.Fatalf("amended = %#v", amended)
	}
	reloaded, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	again, _ := reloaded.Find("merge-queue")
	if strings.Join(again.Covers, ",") != strings.Join(loaded.Covers, ",") || again.CheckedAt != checkedCommit {
		t.Fatalf("reloaded = %#v", again)
	}
}

// A malformed header is refused, naming what is wrong with it; a document with
// no covers at all is accepted, because it describes no code.
func TestAMalformedCoversHeaderIsRefused(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		kind      string
		covers    []string
		checkedAt string
		reason    string
	}{
		{name: "absolute", kind: "design", covers: []string{"/etc/passwd"}, checkedAt: checkedCommit, reason: "must be a path inside the repository"},
		{name: "climbing", kind: "design", covers: []string{"../elsewhere"}, checkedAt: checkedCommit, reason: "must be a path inside the repository"},
		{name: "unclean", kind: "design", covers: []string{"internal/publish/"}, checkedAt: checkedCommit, reason: `must be written as "internal/publish"`},
		{name: "too long", kind: "design", covers: []string{strings.Repeat("a", MaxCoverPathBytes+1)}, checkedAt: checkedCommit, reason: "limit is 512"},
		{name: "commit without covers", kind: "design", checkedAt: checkedCommit, reason: "checked_at is recorded only beside covers"},
		{name: "short commit", kind: "design", covers: []string{"internal/publish"}, checkedAt: "0123456", reason: "must be a full commit id"},
		{name: "goals cover no code", kind: "goals", covers: []string{"internal/publish"}, checkedAt: checkedCommit, reason: "a goals describes no code"},
	}
	for _, each := range cases {
		t.Run(each.name, func(t *testing.T) {
			t.Parallel()
			store := newStore(t)
			write(t, store, designsHome+"/the-document.md", withHeader(document("the-document", each.kind, "The document", nil, "active"), each.covers, each.checkedAt)+"\nProse.\n")
			set, err := store.Load()
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if len(set.Artifacts) != 0 || len(set.Problems) != 1 || !strings.Contains(set.Problems[0].Reason, each.reason) {
				t.Fatalf("set = %#v, want one problem saying %q", set, each.reason)
			}
		})
	}
}

// A document a role has written and the harness has not yet published covers
// its code with no checked_at: the run that publishes it sets that.
func TestCoversWithoutACheckIsAcceptedUntilTheDocumentIsPublished(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	write(t, store, designsHome+"/queue.md", withHeader(document("queue", "design", "The queue", nil, "active"), []string{"internal/queue"}, "")+"\nProse.\n")
	set, err := store.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if len(set.Problems) != 0 || len(set.Artifacts) != 1 || set.Artifacts[0].CheckedAt != "" {
		t.Fatalf("set = %#v", set)
	}
}

// covers is a field of the document write action. A creation that gives it
// puts it in the header; a revision that leaves it out keeps it; a revision
// that gives an empty list removes it, and the commit it was checked at with
// it.
func TestTheWriteActionCarriesCovers(t *testing.T) {
	t.Parallel()

	store := generatedStore(t.TempDir())
	covers := []string{"internal/queue", "cmd/yoyo/main.go"}
	created, err := store.Create(domain.RoleArchitect, Write{Action: WriteCreate, ID: "queue", Kind: KindDesign, Title: "The queue", Directory: designsHome, Covers: &covers, Body: "# The queue", Reason: "how the queue works"}.Draft(), moment())
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if strings.Join(created.Covers, ",") != "internal/queue,cmd/yoyo/main.go" || created.CheckedAt != "" {
		t.Fatalf("created = %#v", created)
	}

	// The publishing run's stamp is in the file now, as it would be after a
	// landing; a revision that does not mention covers keeps both fields.
	stamped := created
	stamped.CheckedAt = checkedCommit
	if err := store.write(stamped.Path, stamped, "\n# The queue\n"); err != nil {
		t.Fatal(err)
	}
	kept, err := store.Amend(domain.RoleArchitect, "queue", Write{Action: WriteRevise, ID: "queue", Body: "# The queue, revised", Reason: "say more"}.Amendment(), moment())
	if err != nil {
		t.Fatalf("Amend() error = %v", err)
	}
	if strings.Join(kept.Covers, ",") != "internal/queue,cmd/yoyo/main.go" || kept.CheckedAt != checkedCommit {
		t.Fatalf("a revision without covers = %#v", kept)
	}

	none := []string{}
	removed, err := store.Amend(domain.RoleArchitect, "queue", Write{Action: WriteRevise, ID: "queue", Covers: &none, Body: "# The queue, about process now", Reason: "no longer about code"}.Amendment(), moment())
	if err != nil {
		t.Fatalf("Amend() error = %v", err)
	}
	if removed.Covers != nil || removed.CheckedAt != "" {
		t.Fatalf("a revision with an empty covers = %#v", removed)
	}
}

// A covers path in a write is held to the header's rules before anybody is
// asked about it, and an invariant names its paths as scope instead.
func TestAWriteRefusesAMalformedCovers(t *testing.T) {
	t.Parallel()

	bad := []string{"../outside"}
	err := Write{Action: WriteCreate, ID: "queue", Kind: KindDesign, Title: "The queue", Directory: designsHome, Covers: &bad, Body: "# The queue", Reason: "why"}.Validate()
	if err == nil || !strings.Contains(err.Error(), "must be a path inside the repository") {
		t.Fatalf("Validate() = %v", err)
	}
	paths := []string{"internal/queue"}
	err = Write{Action: WriteCreate, ID: "one-lease", Kind: KindInvariant, Title: "One lease", Directory: invariantsHome, EstablishedBy: []string{"x"}, Covers: &paths, Body: "## Must hold\n\nx\n\n## Why\n\ny", Reason: "why"}.Validate()
	if err == nil || !strings.Contains(err.Error(), "covers is refused on an invariant") {
		t.Fatalf("Validate() on an invariant = %v", err)
	}
}

// The run that publishes a document sets checked_at to the commit it started
// from, in the confirmed content and its identity alike, and a document
// landed with that stamp is still the one that was confirmed.
func TestThePublishingRunRecordsTheCommitTheDocumentWasCheckedAgainst(t *testing.T) {
	t.Parallel()

	store := generatedStore(t.TempDir())
	covers := []string{"internal/queue"}
	candidate, automatic, err := store.PrepareConfirmation(domain.RoleArchitect, Write{Action: WriteCreate, ID: "queue", Kind: KindDesign, Title: "The queue", Directory: designsHome, Covers: &covers, Body: "# The queue", Reason: "how it works"}, Policy{Designs: domain.ApprovalAutomatic}, "confirmed under policy", moment())
	if err != nil || !automatic {
		t.Fatalf("confirmation: %v, %v", automatic, err)
	}
	stamped, changed, err := candidate.CheckedAgainst(checkedCommit)
	if err != nil || !changed {
		t.Fatalf("CheckedAgainst() = %v, %v", changed, err)
	}
	if stamped.Artifact.CheckedAt != checkedCommit || !strings.Contains(stamped.Content, "checked_at: "+checkedCommit) || !strings.HasSuffix(stamped.Content, "---\n# The queue") {
		t.Fatalf("stamped = %#v", stamped)
	}
	if err := stamped.Validate(); err != nil {
		t.Fatalf("the stamped candidate does not hold together: %v", err)
	}
	if again, changed, _ := stamped.CheckedAgainst(checkedCommit); changed || again.Content != stamped.Content {
		t.Fatal("stamping at the same commit again changed the document")
	}
	if _, _, err := candidate.CheckedAgainst("abc123"); err == nil {
		t.Fatal("a short commit id was accepted")
	}
	if !LandedAsConfirmed([]byte(stamped.Content), candidate.Content) {
		t.Fatal("the landed document with its checked_at is not recognised as the one confirmed")
	}
	if LandedAsConfirmed([]byte(strings.Replace(stamped.Content, "# The queue", "# Another queue", 1)), candidate.Content) {
		t.Fatal("a landed document with other text is recognised as the one confirmed")
	}

	// A document that covers no code is left exactly as confirmed.
	plain, _, err := store.PrepareConfirmation(domain.RoleArchitect, Write{Action: WriteCreate, ID: "process", Kind: KindDecision, Title: "Process", Directory: decisionsHome, Body: "# Process", Reason: "a ruling"}, Policy{Designs: domain.ApprovalAutomatic}, "confirmed under policy", moment())
	if err != nil {
		t.Fatal(err)
	}
	if same, changed, err := plain.CheckedAgainst(checkedCommit); err != nil || changed || same.Content != plain.Content {
		t.Fatalf("a document covering no code was stamped: %v, %v", changed, err)
	}
}
