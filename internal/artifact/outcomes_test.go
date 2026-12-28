package artifact

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The three fields as a short header writes them: outcomes on the changed
// line, and open_edits and settled beside passages.
const (
	outcomesHeader = "    outcomes:\n" +
		"        - passage: p1.1\n" +
		"          outcome: new-work\n" +
		"          names: yoyodyne-abc1\n" +
		"        - passage: p1.2\n" +
		"          outcome: wording-only\n"
	openEditsHeader = "open_edits:\n" +
		"    - revision: 0\n" +
		"      passage: p0.4\n" +
		"      next: architect\n" +
		"      opened: 2026-08-16T09:30:00Z\n"
	settledHeader = "settled:\n" +
		"    - revision: 0\n" +
		"      passage: p0.2\n" +
		"      outcome: declined\n" +
		"      names: The lender decides.\n"
)

var (
	wantOutcomes  = []PassageOutcome{{Passage: "p1.1", Outcome: OutcomeNewWork, Names: "yoyodyne-abc1"}, {Passage: "p1.2", Outcome: OutcomeWordingOnly}}
	wantOpenEdits = []OpenEdit{{Passage: "p0.4", Next: domain.RoleArchitect, Opened: time.Date(2026, 8, 16, 9, 30, 0, 0, time.UTC)}}
	wantSettled   = []SettledEdit{{Passage: "p0.2", Outcome: OutcomeDeclined, Names: "The lender decides."}}
)

const (
	outcomesShortForm = "revision: 1\nchanged:\n    action: amended\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: r\n" + outcomesHeader
	outcomesBody      = "# Lending\n\nWords.\n"
)

func outcomesStore(t *testing.T, form string) (Store, Artifact) {
	t.Helper()
	store := newStore(t)
	store.KindHomes = map[Kind]string{KindDesign: designsHome, KindDecision: decisionsHome}
	write(t, store, designsHome+"/lending.md", "---\nid: lending\nkind: design\ntitle: Lending\ncovers:\n    - internal/lending\n"+
		openEditsHeader+settledHeader+"status: active\n"+form+"---\n"+outcomesBody)
	return store, loadLending(t, store)
}

func loadLending(t *testing.T, store Store) Artifact {
	t.Helper()
	set, err := store.Load()
	if err != nil || len(set.Problems) != 0 {
		t.Fatalf("Load() = %v, %v", set.Problems, err)
	}
	loaded, found := set.Find("lending")
	if !found {
		t.Fatal("lending was not loaded")
	}
	return loaded
}

// requireEdits checks that the file holds open_edits and settled exactly as
// they were first written, and the changed line's outcomes where it should.
func requireEdits(t *testing.T, store Store, outcomes bool) {
	t.Helper()
	loaded := loadLending(t, store)
	header := headerOf(t, readFile(t, store, loaded.Path)) + "\n"
	if !strings.Contains(header, openEditsHeader) || !reflect.DeepEqual(loaded.OpenEdits, wantOpenEdits) {
		t.Errorf("open_edits changed: %#v\n%s", loaded.OpenEdits, header)
	}
	if !strings.Contains(header, settledHeader) || !reflect.DeepEqual(loaded.Settled, wantSettled) {
		t.Errorf("settled changed: %#v\n%s", loaded.Settled, header)
	}
	changed, _ := loaded.ChangedRevision()
	if outcomes && (!strings.Contains(header, outcomesHeader) || !reflect.DeepEqual(changed.Outcomes, wantOutcomes)) {
		t.Errorf("outcomes changed: %#v\n%s", changed.Outcomes, header)
	}
	if !outcomes && (strings.Contains(header, "outcomes:") || changed.Outcomes != nil) {
		t.Errorf("a revision carries the outcomes of the one it replaced:\n%s", header)
	}
}

// A long header is folded into the short form with each field as it was.
func TestEditOutcomesSurviveTheShortForm(t *testing.T) {
	t.Parallel()

	entry := func(action, outcomes string) string {
		return "    - action: " + action + "\n      by: architect\n      at: 2026-08-17T12:00:00Z\n      reason: r\n" + outcomes
	}
	store, _ := outcomesStore(t, "revisions:\n"+entry("created", "")+entry("amended", strings.ReplaceAll(outcomesHeader, "    outcomes", "      outcomes")))
	if _, err := store.Approve("lending", "approved in conversation", moment()); err != nil {
		t.Fatalf("Approve() error = %v", err)
	}
	if header := headerOf(t, readFile(t, store, designsHome+"/lending.md")); strings.Contains(header, "revisions:") {
		t.Fatalf("the long header was not folded:\n%s", header)
	}
	requireEdits(t, store, true)
}

// A revision that keeps the changed line keeps its outcomes. One that replaces
// the line replaces them with it, because they say what became of the earlier
// revision's edits. Every revision keeps the open edits and the settled ones.
func TestEditOutcomesSurviveARevision(t *testing.T) {
	t.Parallel()

	store, _ := outcomesStore(t, outcomesShortForm)
	built := BuiltProposed
	if _, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Built: &built, Reason: "placed"}, moment()); err != nil {
		t.Fatalf("Amend(built) error = %v", err)
	}
	requireEdits(t, store, true)

	body := "# Lending\n\nOther words.\n"
	if _, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Body: &body, Reason: "reworded"}, moment()); err != nil {
		t.Fatalf("Amend(body) error = %v", err)
	}
	requireEdits(t, store, false)
}

func TestEditOutcomesSurviveARetire(t *testing.T) {
	t.Parallel()

	store, _ := outcomesStore(t, outcomesShortForm)
	if _, err := store.Retire(domain.RoleArchitect, "lending", "replaced", moment()); err != nil {
		t.Fatalf("Retire() error = %v", err)
	}
	requireEdits(t, store, false)
}

// A document confirmed for publication, and the commit its run stamps on it,
// carry the fields through the file the run lands.
func TestEditOutcomesSurvivePublication(t *testing.T) {
	t.Parallel()

	store, _ := outcomesStore(t, outcomesShortForm)
	confirmed, ok, err := store.PrepareConfirmation(domain.RoleArchitect, Write{Action: WriteRevise, ID: "lending", Body: outcomesBody, Built: BuiltProposed, Reason: "placed"},
		Policy{Designs: domain.ApprovalAutomatic}, "confirmed by the harness", moment())
	if err != nil || !ok {
		t.Fatalf("PrepareConfirmation() = %v, %v", ok, err)
	}
	stamped, changed, err := confirmed.CheckedAgainst(strings.Repeat("a", 40))
	if err != nil || !changed {
		t.Fatalf("CheckedAgainst() = %v, %v", changed, err)
	}
	if !LandedAsConfirmed([]byte(stamped.Content), confirmed.Content) {
		t.Fatal("the stamped document does not read as the confirmed one")
	}
	write(t, store, designsHome+"/lending.md", stamped.Content)
	requireEdits(t, store, true)
}

// A document that carries none of the fields is written exactly as it was
// before the header knew them, and no write adds one.
func TestNoWriteAddsAnEditOutcome(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	if _, err := store.Create(domain.RoleArchitect, Draft{ID: "lending", Kind: KindDesign, Title: "Lending", Directory: designsHome, Body: "# Lending\n\n## Decision\n\nA week.", Reason: "first"}, moment()); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	body := "# Lending\n\n## Decision\n\nA week.\n\nLate tools are fetched."
	if _, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Body: &body, Reason: "second"}, moment()); err != nil {
		t.Fatalf("Amend() error = %v", err)
	}
	want := "id: lending\nkind: design\ntitle: Lending\npassages:\n" +
		"    - id: p0.1\n      at: decision/1\n      words: A week.\n      changed: 0\n" +
		"    - id: p1.1\n      at: decision/2\n      words: Late tools are fetched.\n      changed: 1\n" +
		"status: active\nrevision: 1\nchanged:\n    action: amended\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: second"
	if header := headerOf(t, readFile(t, store, designsHome+"/lending.md")); header != want {
		t.Fatalf("header:\n%s\nwant:\n%s", header, want)
	}
}

// An entry with an unknown key, or outside its shape or size, is refused when
// the document loads, naming the field.
func TestAnUnusableEditOutcomeIsRefused(t *testing.T) {
	t.Parallel()

	const changed = "revision: 1\nchanged:\n    action: amended\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: r\n"
	open := func(revision, passage, next, opened string) string {
		return "open_edits:\n    - revision: " + revision + "\n      passage: " + passage + "\n      next: " + next + "\n" + opened
	}
	const opened = "      opened: 2026-08-16T09:30:00Z\n"
	long := strings.Repeat("w", MaxReasonBytes+1)
	for name, test := range map[string]struct{ fields, want string }{
		"a word that is not one of the seven": {changed + "    outcomes:\n        - passage: p1.1\n          outcome: done\n", "outcomes[0]"},
		"an outcome for no passage":           {changed + "    outcomes:\n        - passage: twelve\n          outcome: open\n", "outcomes[0]"},
		"an outcome with an unknown key":      {changed + "    outcomes:\n        - passage: p1.1\n          word: open\n", "word"},
		"an outcome naming too much":          {changed + "    outcomes:\n        - passage: p1.1\n          outcome: declined\n          names: " + long + "\n", "outcomes[0]"},
		"an open edit with no role":           {open("0", "p0.1", `""`, opened) + changed, "open_edits[0]"},
		"an open edit with no time":           {open("0", "p0.1", "architect", "") + changed, "open_edits[0]"},
		"an open edit of no revision":         {open("-1", "p0.1", "architect", opened) + changed, "open_edits[0]"},
		"too many open edits":                 {"open_edits:\n" + strings.Repeat(strings.TrimPrefix(open("0", "p0.1", "architect", opened), "open_edits:\n"), MaxOpenEdits+1) + changed, "open_edits has 51"},
		"a settled edit naming too much":      {"settled:\n    - revision: 0\n      passage: p0.1\n      outcome: declined\n      names: " + long + "\n" + changed, "settled[0]"},
		"a settled edit of no revision":       {"settled:\n    - revision: -1\n      passage: p0.1\n      outcome: declined\n" + changed, "settled[0]"},
	} {
		store := newStore(t)
		write(t, store, designsHome+"/bad.md", "---\nid: bad\nkind: design\ntitle: Bad\nstatus: active\n"+test.fields+"---\n# Bad\n")
		set, err := store.Load()
		if err != nil {
			t.Fatalf("%s: Load() error = %v", name, err)
		}
		if _, found := set.Find("bad"); found || len(set.Problems) != 1 || !strings.Contains(set.Problems[0].Reason, test.want) {
			t.Errorf("%s: loaded, or refused without naming %s: %v", name, test.want, set.Problems)
		}
	}
}
