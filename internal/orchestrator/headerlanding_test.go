package orchestrator

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/backend"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/orchestrator/orchestratortest"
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
	if err == nil || !strings.Contains(err.Error(), "docs/designs/slots.md") || !strings.Contains(err.Error(), "only checked_at, the built value the landing names and the Part of line may") {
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
// Part of line, beside moving checked_at; its check refuses a built line
// changed in any way the landing does not name, and a Part of line naming any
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
	// Where the landing names the value a file already holds, that change passes
	// and the reviewer is told both.
	landing.Moves[0].Built, landing.Moves[0].BuiltFrom = "built", "partly built"
	pair = [2][]byte{[]byte(strings.Replace(string(before), "checked_at: "+headerFromCommit+"\n", "checked_at: "+headerFromCommit+"\nbuilt: partly built\n", 1)), []byte(strings.Replace(string(after), "built: partly built", "built: built", 1))}
	if err := headerChangeRefusal(landing, landing.Paths(), read); err != nil {
		t.Fatalf("the named change of built was refused: %v", err)
	}
	if account := headerAccount(landing); !strings.Contains(account, `built "partly built" becomes "built"`) {
		t.Fatalf("the reviewer is told:\n%s", account)
	}
	if !strings.Contains(headerReview, "a built line added or changed in any other way than named for that file") {
		t.Fatalf("the reviewer is not told to refuse a change of built the landing does not name: %s", headerReview)
	}
}

// headerLandingFixture is an automatic pipeline over a repository holding one
// design whose header is checked at headerFromCommit, with the document checks
// declared, and the landing that moves it.
func headerLandingFixture(t *testing.T) (Pipeline, *orchestratortest.Backend, runstate.HeaderLanding, []string) {
	t.Helper()
	repository, _, provider, pipeline, _ := automaticFixture(t)
	writeCommitted(t, repository, "docs/designs/queue.md", string(headerFile(headerFromCommit, "# The queue\n")))
	pipeline.Config.Product.Specifications, pipeline.Config.Product.Designs, pipeline.Config.Product.Decisions, pipeline.Config.Product.Invariants = "docs/product", "docs/designs", "docs/decisions", "docs/decisions/invariants"
	_, marker, _, documentChecks := documentCheckMarkers(t)
	pipeline.Config.DocumentChecks = documentChecks
	landing := runstate.HeaderLanding{Week: time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), TargetCommit: headerToCommit, Moves: []runstate.HeaderMove{
		{DocumentID: "queue", Path: "docs/designs/queue.md", From: headerFromCommit, To: headerToCommit},
	}}
	return pipeline, provider, landing, []string{marker}
}

// The weekly header landing records the list of checks it passed as, as a
// confirmed document does, so the promotion's reading of the gate finds the
// evidence it holds the landing to and lands the approved change. Recorded as
// empty, the promotion refused it: "the checks passed as check set "" and the
// document's landing now runs ...".
func TestAnApprovedWeeklyHeaderLandingLandsOnTheDocumentChecksItPassed(t *testing.T) {
	t.Parallel()

	pipeline, _, landing, _ := headerLandingFixture(t)
	state, started, err := pipeline.LandDocumentHeaders(context.Background(), landing)
	if err != nil || !started {
		t.Fatalf("LandDocumentHeaders() = %v, %v", started, err)
	}
	if state.Status != runstate.StatusSucceeded || state.Integration == nil {
		t.Fatalf("run = %s, failure %q, want the header landing landed", state.Status, state.Failure)
	}
	if passed := state.ChecksPassed; passed == nil || passed.CheckSet != config.CheckSetDigest(pipeline.Config.DocumentChecks) {
		t.Fatalf("evidence = %+v, want the document checks' set digest", passed)
	}
}

// A document landing whose list of checks changed after its checks passed and
// its review approved it is checked again by the harness over the approved
// change, with the list now in force, and lands without a second review; it is
// not stopped for evidence of the list it no longer runs.
func TestAnApprovedDocumentLandingWhoseChecksChangedIsCheckedAgainAndLands(t *testing.T) {
	t.Parallel()

	pipeline, provider, landing, _ := headerLandingFixture(t)
	changedTo := filepath.Join(t.TempDir(), "changed-checks-ran")
	// The landing's document checks change while its review is under way: the
	// list the run holds shares its backing array with this one.
	documentChecks := pipeline.Config.DocumentChecks
	original := provider.Respond
	provider.Respond = func(request backend.RunRequest) (backend.RunResult, error) {
		if request.Role == domain.RoleReviewer {
			documentChecks[0] = "touch " + changedTo
		}
		return original(request)
	}
	state, _, err := pipeline.LandDocumentHeaders(context.Background(), landing)
	if err != nil {
		t.Fatalf("LandDocumentHeaders() error = %v", err)
	}
	if state.Status != runstate.StatusSucceeded || state.Integration == nil {
		t.Fatalf("run = %s, failure %q, want it checked again and landed", state.Status, state.Failure)
	}
	if _, err := os.Stat(changedTo); err != nil {
		t.Fatalf("the changed document checks were not run over the approved change: %v", err)
	}
	if passed := state.ChecksPassed; passed == nil || passed.CheckSet != config.CheckSetDigest([]string{"touch " + changedTo}) {
		t.Fatalf("evidence = %+v, want the changed list's digest", passed)
	}
	if reviews := len(provider.RequestsForRole(domain.RoleReviewer)); reviews != 1 {
		t.Fatalf("reviewed %d times, want the one approval to stand", reviews)
	}
}
