package epicjoin

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/beads"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The rule for a piece edited after it joined: docs/designs/epic-mode-design.md, section 5, "A piece edited after it joined".

func (b *bench) reports() *runstate.ReportStore {
	b.t.Helper()
	reports, err := runstate.NewReportStore(b.root, product)
	b.must(err)
	return reports
}

func (b *bench) edit(id string, change func(*beads.WorkItem)) {
	b.t.Helper()
	for at := range b.items {
		if b.items[at].ID == id {
			change(&b.items[at])
			return
		}
	}
	b.t.Fatalf("no item %s", id)
}

func (b *bench) read(id string) beads.WorkItem {
	for _, item := range b.items {
		if item.ID == id {
			return item
		}
	}
	return beads.WorkItem{}
}

// waits is why the code that starts a developer would not give it this text.
func (b *bench) waits(id string) string {
	b.t.Helper()
	why, err := epicprogress.TextWaits(b.root, product, b.read(id))
	b.must(err)
	return why
}

// joinedInside is a piece an earlier build's reviewer judged inside, so it joined.
func joinedInside(t *testing.T) *bench {
	t.Helper()
	b := newBench(t)
	b.split(piece, member)
	b.judged(piece, epicprogress.AnswerInside)
	b.wants(piece, epicprogress.AnswerInside, true)
	if why := b.waits(piece); why != "" {
		t.Fatalf("the text it was judged on waits: %s", why)
	}
	return b
}

func TestAPieceIsKeptWithADigestOfTitleDescriptionAndAcceptanceCriteriaOnly(t *testing.T) {
	t.Parallel()
	b := joinedInside(t)
	asked, _ := b.entry().Asked(piece)
	if asked.Digest == "" || asked.Digest != epicprogress.TextDigest(b.read(piece)) {
		t.Fatalf("it is kept with digest %q", asked.Digest)
	}
	b.edit(piece, func(item *beads.WorkItem) {
		item.Notes += "\n\nA later note."
		item.Priority = 0
		item.Labels = []string{"reliability"}
		item.Design = "guidance written since"
	})
	if why := b.waits(piece); why != "" || b.leadDecides(piece) {
		t.Fatalf("a change to its notes, priority, labels or design waits: %q", why)
	}
	b.rounds()
	for name, change := range map[string]func(*beads.WorkItem){
		"title":               func(item *beads.WorkItem) { item.Title += "!" },
		"description":         func(item *beads.WorkItem) { item.Description += " and more" },
		"acceptance criteria": func(item *beads.WorkItem) { item.AcceptanceCriteria = "a new condition" },
	} {
		edited := b.read(piece)
		change(&edited)
		if epicprogress.TextDigest(edited) == asked.Digest {
			t.Errorf("a change to its %s keeps the digest", name)
		}
	}
}

func TestAJoinedPieceEditedByHandWaitsForTheLeadProductManager(t *testing.T) {
	t.Parallel()
	b := joinedInside(t)
	first := b.read(piece).Description
	edited := func(text string) {
		t.Helper()
		b.edit(piece, func(item *beads.WorkItem) { item.Description = text })
		b.rounds()
		if why := b.waits(piece); !strings.Contains(why, "waits for the Lead Product Manager to decide it in or out") || !b.leadDecides(piece) {
			t.Fatalf("the changed text waits saying %q, and she decides it: %t", why, b.leadDecides(piece))
		}
	}
	edited("a wider text")
	b.edit(piece, func(item *beads.WorkItem) { item.Description = first })
	if why := b.waits(piece); why != "" {
		t.Fatalf("the text that joined waits: %q", why)
	}
	edited("another text")
	b.decides(domain.RoleProductManager, true, piece)
	if why := b.waits(piece); why != "" || b.leadDecides(piece) {
		t.Errorf("decided in, it waits: %q", why)
	}
}

func TestAnItemTheOperatorAddedIsNeverCompared(t *testing.T) {
	t.Parallel()
	b := joinedInside(t)
	_, err := b.operator().Add(epic, piece, b.now)
	b.must(err)
	b.edit(piece, func(item *beads.WorkItem) { item.Description = "edited after the operator added it" })
	for _, id := range []string{piece, member} {
		if why := b.waits(id); why != "" {
			t.Errorf("%s waits: %s", id, why)
		}
	}
	if b.leadDecides(piece) {
		t.Error("the Lead Product Manager is asked about an item the operator added")
	}
}

func TestAPieceThatJoinedBeforeTextsWereKeptWaitsForTheLeadProductManager(t *testing.T) {
	t.Parallel()
	b := joinedInside(t)
	// What a build before the rule kept: no digest.
	b.keeps(piece, func(kept *epicprogress.Piece) { kept.Digest = "" })
	if asked, _ := b.entry().Asked(piece); asked.Digest != "" {
		t.Fatal("the digest was not taken out")
	}
	if why := b.waits(piece); why == "" {
		t.Fatal("a piece with no digest starts a developer")
	}
	b.rounds()
	b.decides(domain.RoleProductManager, true, piece)
	if why := b.waits(piece); why != "" {
		t.Errorf("decided in, it waits: %q", why)
	}
}

func TestWithNoEpicNamedNoTextWaits(t *testing.T) {
	t.Parallel()
	why, err := epicprogress.TextWaits(t.TempDir(), product, beads.WorkItem{ID: piece, Title: "anything"})
	if why != "" || err != nil {
		t.Errorf("it waits: %q, %v", why, err)
	}
}
