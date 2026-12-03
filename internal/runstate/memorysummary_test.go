package runstate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every revision written from now on carries a one-line summary within its
// bound, and one without is refused with the sentinel a caller refuses only that
// write over.
func TestAMemoryWrittenWithoutASummaryIsRefused(t *testing.T) {
	t.Parallel()

	store := newMemoryStore(t, t.TempDir())
	for name, summary := range map[string]string{
		"no summary":         "",
		"a blank summary":    "   ",
		"a long summary":     strings.Repeat("s", MaxMemorySummaryBytes+1),
		"a two-line summary": "first line\nsecond line",
	} {
		revision := testMemoryRevision()
		revision.Summary = summary
		_, err := store.Remember(context.Background(), revision)
		if err == nil {
			t.Errorf("%s: Remember() recorded it", name)
			continue
		}
		if missing := strings.TrimSpace(summary) == ""; missing != errors.Is(err, ErrMemorySummaryMissing) {
			t.Errorf("%s: Remember() error = %v, missing summary sentinel %v", name, err, errors.Is(err, ErrMemorySummaryMissing))
		}
	}
	memories, _, err := store.Memories("product-manager")
	if err != nil || len(memories) != 0 {
		t.Fatalf("Memories() = %d memories, %v; want none recorded", len(memories), err)
	}

	// A retirement is a revision too, and carries one.
	revision := testMemoryRevision()
	revision.Summary = strings.Repeat("s", MaxMemorySummaryBytes)
	if _, err := store.Remember(context.Background(), revision); err != nil {
		t.Fatalf("Remember() at the summary bound error = %v", err)
	}
	retirement := testMemoryRevision()
	retirement.Summary = ""
	retirement.Retired = true
	if _, err := store.Remember(context.Background(), retirement); !errors.Is(err, ErrMemorySummaryMissing) {
		t.Errorf("Remember() a retirement without a summary error = %v, want it refused", err)
	}
}

// A record written before summaries and the every-turn mark existed reads back
// exactly as it was written, is listed by its first sentence cut to the summary
// bound and said to be derived, is never rewritten, and is mended only when the
// agent next writes it with a summary.
func TestAMemoryRecordedBeforeSummariesIsReadWithoutLoss(t *testing.T) {
	t.Parallel()

	store := newMemoryStore(t, t.TempDir())
	// A line in the shape the store wrote before this change: no summary and no
	// mark, which is what an older build's encoder produces.
	older := testMemoryRevision()
	older.Summary = ""
	older.Sequence = 1
	older.Text = "The race check takes eleven minutes on this machine. Plan reviews around it."
	short, err := encodeMemoryRevision(older)
	if err != nil {
		t.Fatal(err)
	}
	longer := older
	longer.Memory = "a-long-first-sentence"
	longer.Text = strings.Repeat("word ", 60) + "ends here. A second sentence."
	long, err := encodeMemoryRevision(longer)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(short), "summary") || strings.Contains(string(short), "every_turn") {
		t.Fatalf("the older record carries a new field: %s", short)
	}
	if err := os.MkdirAll(store.Root(), 0o700); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(store.Root(), "product-manager.memory.jsonl")
	if err := os.WriteFile(logPath, append(short, long...), 0o600); err != nil {
		t.Fatal(err)
	}
	stored, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}

	memories, problems, err := store.Memories("product-manager")
	if err != nil || len(problems) != 0 {
		t.Fatalf("Memories() = %v, %v", problems, err)
	}
	byName := map[string]Memory{}
	for _, memory := range memories {
		byName[memory.Name] = memory
	}
	current := byName["how-the-operator-reads"].Current()
	if current.Text != older.Text || current.Summary != "" || current.EveryTurn {
		t.Fatalf("the older record read back as %+v", current)
	}
	summary, derived := current.ListedSummary()
	if summary != "The race check takes eleven minutes on this machine." || !derived {
		t.Errorf("ListedSummary() = %q, derived %v; want the first sentence, derived", summary, derived)
	}
	if line := MemoryListLine(current); !strings.Contains(line, "(taken from its text)") || !strings.HasSuffix(line, "]\n") {
		t.Errorf("MemoryListLine() = %q, want the derived summary said to be one", line)
	}
	summary, derived = byName["a-long-first-sentence"].Current().ListedSummary()
	if !derived || len(summary) > MaxMemorySummaryBytes || !strings.HasSuffix(summary, "...") {
		t.Errorf("ListedSummary() of a long first sentence = %q (%d bytes), want it cut to %d and shown as cut", summary, len(summary), MaxMemorySummaryBytes)
	}

	// Another memory can be written beside the older records, which leaves them
	// as they were written.
	fresh := testMemoryRevision()
	fresh.Memory = "something-new"
	if _, err := store.Remember(context.Background(), fresh); err != nil {
		t.Fatalf("Remember() beside an older record error = %v", err)
	}
	after, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(after), string(stored)) {
		t.Error("writing beside the older records rewrote them")
	}

	// Revising the older memory needs a summary; with one, it is mended.
	revision := testMemoryRevision()
	revision.Summary = ""
	if _, err := store.Remember(context.Background(), revision); !errors.Is(err, ErrMemorySummaryMissing) {
		t.Fatalf("Remember() revising an older memory without a summary error = %v", err)
	}
	revision.Summary = "how long the race check takes"
	mended, err := store.Remember(context.Background(), revision)
	if err != nil {
		t.Fatalf("Remember() revising an older memory error = %v", err)
	}
	if mended.Sequence != 2 {
		t.Errorf("the revision is numbered %d, want 2", mended.Sequence)
	}
	if summary, derived := mended.ListedSummary(); summary != revision.Summary || derived {
		t.Errorf("ListedSummary() after the revision = %q, derived %v", summary, derived)
	}
}

// The total memory budget is 128 KiB: sixteen memories at the per-memory bound
// fill it, and the seventeenth is refused.
func TestTheMemoryBudgetIs128KiB(t *testing.T) {
	t.Parallel()

	if MaxMemoryLiveBytes != 128<<10 {
		t.Fatalf("MaxMemoryLiveBytes = %d, want 128 KiB", MaxMemoryLiveBytes)
	}
	store := newMemoryStore(t, t.TempDir())
	for index := 0; index < MaxMemoryLiveBytes/MaxMemoryTextBytes; index++ {
		revision := testMemoryRevision()
		revision.Memory = fmt.Sprintf("full-%02d", index)
		revision.Text = strings.Repeat("a", MaxMemoryTextBytes)
		if _, err := store.Remember(context.Background(), revision); err != nil {
			t.Fatalf("Remember() memory %d of %d error = %v", index+1, MaxMemoryLiveBytes/MaxMemoryTextBytes, err)
		}
	}
	over := testMemoryRevision()
	over.Memory = "one-too-many"
	over.Text = "a"
	if _, err := store.Remember(context.Background(), over); !errors.Is(err, ErrMemoryBudget) || !strings.Contains(err.Error(), "budget is 131072") {
		t.Fatalf("Remember() past the budget error = %v, want ErrMemoryBudget naming 131072", err)
	}
}

// The list of summaries a turn starts from is held to 12 KiB, measured the way
// MemoryListLine writes it; a store already past it may still retire, and may not
// grow the list.
func TestTheListOfSummariesIsHeldTo12KiB(t *testing.T) {
	t.Parallel()

	store := newMemoryStore(t, t.TempDir())
	var written []MemoryRevision
	for index := 0; ; index++ {
		revision := testMemoryRevision()
		revision.Memory = fmt.Sprintf("listed-%03d", index)
		revision.Summary = strings.Repeat("s", MaxMemorySummaryBytes)
		revision.Text = "short"
		recorded, err := store.Remember(context.Background(), revision)
		if err == nil {
			written = append(written, recorded)
			if index > MaxMemoryListBytes/MaxMemorySummaryBytes {
				t.Fatalf("wrote %d memories with %d-byte summaries under a %d-byte list", index+1, MaxMemorySummaryBytes, MaxMemoryListBytes)
			}
			continue
		}
		if !errors.Is(err, ErrMemoryBudget) || !strings.Contains(err.Error(), "list") {
			t.Fatalf("Remember() error = %v, want the list's bound named", err)
		}
		break
	}
	_, listed, _ := memoryMeasures(written)
	if listed > MaxMemoryListBytes || listed+len(MemoryListLine(written[0])) <= MaxMemoryListBytes {
		t.Errorf("the list stopped at %d bytes, want the last line that fits under %d", listed, MaxMemoryListBytes)
	}

	// A store already past the bound, as one written before it can be, retires and
	// compacts its way back under rather than being refused every write.
	tip := &memoryTip{Heads: map[string]memoryHead{}, Live: append(append([]MemoryRevision(nil), written...), written...)}
	for index := range tip.Live[len(written):] {
		tip.Live[len(written)+index].Memory = fmt.Sprintf("over-%03d", index)
	}
	retirement := written[0]
	retirement.Retired = true
	if err := tip.affordable(retirement); err != nil {
		t.Errorf("affordable() a retirement over the bound error = %v", err)
	}
	another := written[0]
	another.Memory = "one-more"
	if err := tip.affordable(another); !errors.Is(err, ErrMemoryBudget) {
		t.Errorf("affordable() a new memory over the bound error = %v, want ErrMemoryBudget", err)
	}
}

// The memories marked to load every turn are held to 4 KiB together. Marking
// past it is refused, the same text unmarked is not, and a revision without the
// mark takes a memory off every turn and makes room.
func TestTheMemoriesMarkedForEveryTurnAreHeldTo4KiB(t *testing.T) {
	t.Parallel()

	store := newMemoryStore(t, t.TempDir())
	mark := func(name string, size int, everyTurn bool) error {
		revision := testMemoryRevision()
		revision.Memory = name
		revision.Text = strings.Repeat("m", size)
		revision.EveryTurn = everyTurn
		_, err := store.Remember(context.Background(), revision)
		return err
	}
	if err := mark("marked-a", MaxMemoryEveryTurnBytes/2, true); err != nil {
		t.Fatal(err)
	}
	if err := mark("marked-b", MaxMemoryEveryTurnBytes/2, true); err != nil {
		t.Fatalf("Remember() up to the bound error = %v", err)
	}
	err := mark("marked-c", 1, true)
	if !errors.Is(err, ErrMemoryBudget) || !strings.Contains(err.Error(), `"marked-a"`) || !strings.Contains(err.Error(), "every turn") {
		t.Fatalf("Remember() past the bound error = %v, want ErrMemoryBudget naming the marked memories", err)
	}
	if err := mark("marked-c", 1, false); err != nil {
		t.Fatalf("Remember() the same memory unmarked error = %v", err)
	}
	if err := mark("marked-a", MaxMemoryEveryTurnBytes/2, false); err != nil {
		t.Fatalf("Remember() taking the mark off error = %v", err)
	}
	if err := mark("marked-c", 1, true); err != nil {
		t.Fatalf("Remember() marking after the mark came off error = %v", err)
	}
	live, _, err := store.Live("product-manager")
	if err != nil {
		t.Fatal(err)
	}
	marked := map[string]bool{}
	for _, memory := range live {
		marked[memory.Name] = memory.Current().EveryTurn
	}
	if marked["marked-a"] || !marked["marked-b"] || !marked["marked-c"] {
		t.Errorf("marks read back as %v", marked)
	}
}
