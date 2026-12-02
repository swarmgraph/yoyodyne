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
		{name: "no commit", kind: "design", covers: []string{"internal/publish"}, reason: "checked_at is required beside covers"},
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
