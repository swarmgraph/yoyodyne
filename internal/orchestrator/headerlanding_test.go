package orchestrator

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

const (
	headerFromCommit = "1111111111111111111111111111111111111111"
	headerToCommit   = "2222222222222222222222222222222222222222"
)

func weeklyHeaderLanding() runstate.HeaderLanding {
	return runstate.HeaderLanding{
		Week:         time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
		TargetCommit: headerToCommit,
		Moves: []runstate.HeaderMove{
			{DocumentID: "queue", Path: "docs/designs/queue.md", From: headerFromCommit, To: headerToCommit},
			{DocumentID: "slots", Path: "docs/designs/slots.md", From: headerFromCommit, To: headerToCommit},
		},
	}
}

func headerFile(checkedAt, body string) []byte {
	return []byte("---\nid: queue\nkind: design\ncovers:\n    - internal/queue\nchecked_at: " + checkedAt + "\n---\n" + body)
}

// The weekly header landing is refused before any check runs where its change
// does anything but move checked_at in the files it names: a body line
// changed, or a file it names no move for. The move alone passes.
func TestAWeeklyHeaderLandingWithAnotherChangeIsRefused(t *testing.T) {
	t.Parallel()

	landing := weeklyHeaderLanding()
	before := headerFile(headerFromCommit, "# The queue\n")
	moved := headerFile(headerToCommit, "# The queue\n")
	files := map[string][2][]byte{
		"docs/designs/queue.md": {before, moved},
		"docs/designs/slots.md": {before, moved},
	}
	read := func(path string) ([]byte, []byte, error) {
		pair, ok := files[path]
		if !ok {
			return nil, nil, errors.New("no such file")
		}
		return pair[0], pair[1], nil
	}
	if err := headerChangeRefusal(landing, landing.Paths(), read); err != nil {
		t.Fatalf("the moves alone were refused: %v", err)
	}

	files["docs/designs/slots.md"] = [2][]byte{before, headerFile(headerToCommit, "# The queue, rewritten\n")}
	err := headerChangeRefusal(landing, landing.Paths(), read)
	if err == nil || !strings.Contains(err.Error(), "docs/designs/slots.md") || !strings.Contains(err.Error(), "only checked_at, a missing built and the Part of line may") {
		t.Fatalf("a body line changed beside the move: %v", err)
	}

	files["docs/designs/slots.md"] = [2][]byte{before, moved}
	files["docs/designs/other.md"] = [2][]byte{before, moved}
	err = headerChangeRefusal(landing, append(landing.Paths(), "docs/designs/other.md"), read)
	if err == nil || !strings.Contains(err.Error(), "docs/designs/other.md: the landing names no move for it") {
		t.Fatalf("a file the landing names no move for: %v", err)
	}
}

// Its reviewer, the run's and the merge queue's candidate reviewer alike, is
// told that only checked_at may change and to refuse anything else, and the
// bookkeeping item grants exactly the files it names.
func TestTheWeeklyHeaderLandingsReviewerIsToldOnlyCheckedAtMayChange(t *testing.T) {
	t.Parallel()

	landing := weeklyHeaderLanding()
	account, context := candidateDeveloperSummary(runstate.State{Headers: &landing})
	for _, said := range []string{account, headerItem(landing).Description} {
		if !strings.Contains(said, headerReview) || !strings.Contains(said, "docs/designs/slots.md (slots): checked_at "+headerFromCommit+" becomes "+headerToCommit) {
			t.Fatalf("the reviewer is told:\n%s", said)
		}
	}
	if !strings.Contains(context, "no developer") {
		t.Fatalf("context = %q", context)
	}
	if !strings.Contains(headerItem(landing).Description, "\nprotected-path grant: docs/designs/queue.md\nprotected-path grant: docs/designs/slots.md") {
		t.Fatalf("item = %q", headerItem(landing).Description)
	}
	if !slices.Equal(headerGrants(landing), landing.Paths()) {
		t.Fatalf("grants = %v", headerGrants(landing))
	}
	if state := (runstate.State{Headers: &landing}); !state.HarnessAuthored() {
		t.Fatal("the weekly header landing is not the harness's own run")
	}
}

// The weekly header landing runs the declared document checks in place of
// the configured checks, holds a document landing rather than a developer
// slot, and in the merge queue it is a document: it never starts ahead of
// code already waiting, so it never takes a code change's turn.
func TestTheWeeklyHeaderLandingRunsOnlyTheDocumentChecksAndTakesNoCodeTurn(t *testing.T) {
	t.Parallel()

	landing := weeklyHeaderLanding()
	var cfg config.Config
	cfg.Product.Specifications, cfg.Product.Designs, cfg.Product.Decisions, cfg.Product.Invariants = "docs/product", "docs/designs", "docs/decisions", "docs/decisions/invariants"
	cfg.Checks = []string{"make test"}
	cfg.DocumentChecks = []string{"make doccheck"}
	a := &activeRun{pipeline: Pipeline{Config: cfg}, state: runstate.State{Headers: &landing}}
	if commands, declared := a.documentChecks(); !declared || !slices.Equal(commands, []string{"make doccheck"}) {
		t.Fatalf("checks = %v, %v, want the document checks alone", commands, declared)
	}
	if !changeIsDocument(cfg, landing.Paths()) {
		t.Fatalf("the landing's paths %v are not a document's", landing.Paths())
	}
	running := runstate.State{Status: runstate.StatusRunning, Headers: &landing}
	if !running.HoldsDocumentLanding() || running.HoldsDeveloperSlot() {
		t.Fatalf("a running header landing holds a document landing %v and a developer slot %v", running.HoldsDocumentLanding(), running.HoldsDeveloperSlot())
	}

	got := chooseFrom(t, true,
		orderEntry{id: "p3", paths: code, priority: 3},
		orderEntry{id: "headers", paths: landing.Paths(), recordedAsDocument: true},
		orderEntry{id: "p1", paths: code, priority: 1},
	)
	if got.Entry.EntryID != "p1" || got.Document || strings.Join(got.Order, ",") != "p1,p3,headers" {
		t.Fatalf("chose %s (document %v), order %v: the header landing went ahead of code already waiting", got.Entry.EntryID, got.Document, got.Order)
	}
}

// The landing may write built into a header that has none and rewrite a stale
// Part of line, beside moving checked_at; its check refuses a built line that
// was already there, changed or written over, and a Part of line naming any
// other chain. Its reviewer is told each edit.
func TestAWeeklyHeaderLandingWritesBuiltAndThePartOfLineAndNothingElse(t *testing.T) {
	t.Parallel()

	landing := runstate.HeaderLanding{Week: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), TargetCommit: headerToCommit, Moves: []runstate.HeaderMove{
		{DocumentID: "queue", Path: "docs/designs/queue.md", From: headerFromCommit, To: headerToCommit, Built: "partly built", RewritePartOf: true, PartOf: []string{"overview", "queue-part"}},
	}}
	if err := landing.Validate(); err != nil {
		t.Fatal(err)
	}
	before := headerFile(headerFromCommit, "# The queue\n\nPart of: queue-part\n\nText.\n")
	after := []byte("---\nid: queue\nkind: design\ncovers:\n    - internal/queue\nchecked_at: " + headerToCommit + "\nbuilt: partly built\n---\n# The queue\n\nPart of: overview > queue-part\n\nText.\n")
	pair := [2][]byte{before, after}
	read := func(string) ([]byte, []byte, error) { return pair[0], pair[1], nil }
	if err := headerChangeRefusal(landing, landing.Paths(), read); err != nil {
		t.Fatalf("the edits alone were refused: %v", err)
	}

	for name, changed := range map[string][2][]byte{
		"another built value": {before, []byte(strings.Replace(string(after), "built: partly built", "built: built", 1))},
		"another chain":       {before, []byte(strings.Replace(string(after), "overview > queue-part", "overview", 1))},
		"a built line already there": {
			[]byte(strings.Replace(string(before), "checked_at: "+headerFromCommit+"\n", "checked_at: "+headerFromCommit+"\nbuilt: proposed\n", 1)),
			after,
		},
	} {
		pair = changed
		if err := headerChangeRefusal(landing, landing.Paths(), read); err == nil {
			t.Errorf("%s: not refused", name)
		}
	}

	account := headerAccount(landing)
	if !strings.Contains(account, headerReview) || !strings.Contains(account, `docs/designs/queue.md (queue): checked_at `+headerFromCommit+` becomes `+headerToCommit+`; built "partly built" is added; the Part of line becomes "Part of: overview > queue-part"`) {
		t.Fatalf("the reviewer is told:\n%s", account)
	}
	if !strings.Contains(headerReview, "a built line that was already there changed") {
		t.Fatalf("the reviewer is not told to refuse a change to a built line already there: %s", headerReview)
	}
}
