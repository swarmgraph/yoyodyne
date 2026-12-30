package artifact

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

const evidenceHeader = "evidence:\n" +
	"    - name: lending check\n" +
	"      passage: p1.1\n" +
	"      kind: check\n" +
	"      names: make race\n" +
	"      test: TestLending\n" +
	"    - name: reads well\n" +
	"      passage: p1.1\n" +
	"      kind: judgment\n" +
	"      names: Whether the notice reads clearly\n" +
	"    - name: forge limit\n" +
	"      passage: p0.2\n" +
	"      kind: outside\n" +
	"      names: The forge\n" +
	"      reader: development-manager\n"

var wantEvidence = []EvidenceEntry{
	{Name: "lending check", Passage: "p1.1", Kind: EvidenceCheck, Names: "make race", Test: "TestLending"},
	{Name: "reads well", Passage: "p1.1", Kind: EvidenceJudgment, Names: "Whether the notice reads clearly"},
	{Name: "forge limit", Passage: "p0.2", Kind: EvidenceOutside, Names: "The forge", Reader: domain.RoleDevelopmentManager},
}

func requireEvidence(t *testing.T, content string) {
	t.Helper()
	recorded, err := ParseDocument([]byte(content))
	if err != nil || !reflect.DeepEqual(recorded.Evidence, wantEvidence) || !strings.Contains(content, evidenceHeader) {
		t.Fatalf("evidence changed: %+v, %v\n%s", recorded.Evidence, err, content)
	}
}

// Evidence in a header is written back exactly as read by each write that
// rewrites the header, whether or not it changes the text.
func TestAHeadersEvidenceIsReadAndWrittenBackUnchanged(t *testing.T) {
	t.Parallel()

	reworded := "# Lending\n\nOther words.\n"
	built := BuiltProposed
	for name, change := range map[string]func(Store) error{
		"a revision of the text": func(store Store) error {
			_, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Body: &reworded, Reason: "reworded"}, moment())
			return err
		},
		"a revision of the header": func(store Store) error {
			_, err := store.Amend(domain.RoleArchitect, "lending", Amendment{Built: &built, Reason: "placed"}, moment())
			return err
		},
		"an approval": func(store Store) error {
			_, err := store.Approve("lending", "approved in conversation", moment())
			return err
		},
		"a retire": func(store Store) error {
			_, err := store.Retire(domain.RoleArchitect, "lending", "replaced", moment())
			return err
		},
	} {
		store, _ := outcomesStore(t, evidenceHeader+outcomesShortForm)
		if err := change(store); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		requireEvidence(t, readFile(t, store, loadLending(t, store).Path))
	}

	store, _ := outcomesStore(t, evidenceHeader+outcomesShortForm)
	confirmed, ok, err := store.PrepareConfirmation(domain.RoleArchitect, Write{Action: WriteRevise, ID: "lending", Body: outcomesBody, Built: BuiltProposed, Reason: "placed"},
		Policy{Designs: domain.ApprovalAutomatic}, "confirmed by the harness", moment())
	if err != nil || !ok {
		t.Fatalf("PrepareConfirmation() = %v, %v", ok, err)
	}
	requireEvidence(t, confirmed.Content)
}

func TestEvidenceAHeaderMayNotCarryIsRefused(t *testing.T) {
	t.Parallel()

	entry := EvidenceEntry{Name: "lending check", Passage: "p1.1", Kind: EvidenceCheck, Names: "make race"}
	with := func(change func(*EvidenceEntry)) []EvidenceEntry {
		changed := entry
		change(&changed)
		return []EvidenceEntry{changed}
	}
	many := func(count, passages int) []EvidenceEntry {
		var entries []EvidenceEntry
		for i := range count {
			each := entry
			each.Name, each.Passage = fmt.Sprint("check ", i), fmt.Sprintf("p1.%d", i%passages)
			entries = append(entries, each)
		}
		return entries
	}
	for _, each := range []struct {
		entries []EvidenceEntry
		want    string
	}{
		{many(MaxEvidence, MaxEvidence/MaxPassageEvidence), ""},
		{many(MaxEvidence+1, MaxEvidence), "evidence has 101 entries, limit is 100"},
		{many(MaxPassageEvidence+1, 1), "one more than the 10 entries"},
		{[]EvidenceEntry{entry, entry}, "is used twice"},
		{with(func(e *EvidenceEntry) { e.Name = " " }), "name is required"},
		{with(func(e *EvidenceEntry) { e.Names = "" }), "names is required"},
		{with(func(e *EvidenceEntry) { e.Passage = "goals/1" }), "passage \"goals/1\" must be p"},
		{with(func(e *EvidenceEntry) { e.Kind = "review" }), "kind \"review\" must be one of"},
		{with(func(e *EvidenceEntry) { e.Names = strings.Repeat("x", MaxReasonBytes+1) }), "names is 1025 bytes, limit is 1024"},
		{with(func(e *EvidenceEntry) { e.Kind = EvidenceOutside }), "reader is required for outside evidence"},
		{with(func(e *EvidenceEntry) { e.Kind, e.Test = EvidenceJudgment, "TestLending" }), "test is only for a check"},
	} {
		problems := Artifact{Evidence: each.entries}.evidenceProblems()
		if each.want == "" && len(problems) != 0 || each.want != "" && (len(problems) != 1 || !strings.Contains(problems[0].Error(), each.want)) {
			t.Errorf("problems = %v, want %q", problems, each.want)
		}
	}
}

// revised is a revision of the lending design that keeps its text as it is and
// changes only its evidence.
func revised(changes ...EvidenceChange) Write {
	write := reviseLending([]string{week, fetched})
	write.Evidence = changes
	return write
}

func added(name, passage string, kind EvidenceKind, names string) EvidenceChange {
	return EvidenceChange{EvidenceEntry: EvidenceEntry{Name: name, Passage: passage, Kind: kind, Names: names}}
}

func removed(name string) EvidenceChange {
	return EvidenceChange{EvidenceEntry: EvidenceEntry{Name: name}, Remove: true}
}

func readByManager(change EvidenceChange) EvidenceChange {
	change.Reader = domain.RoleDevelopmentManager
	return change
}

func testedBy(change EvidenceChange, test string) EvidenceChange {
	change.Test = test
	return change
}

// A role's block adds an entry of each kind and takes one away again, the
// header keeps what is left, and a revision that names none keeps them all.
func TestARoleAddsAndRemovesEvidenceOfEachKind(t *testing.T) {
	t.Parallel()

	store := lendingStore(t)
	reply := WriteFence + "\n" + fmt.Sprintf(`{"documents":[{"action":"revise","id":"lending","body":%q,"reason":"named its evidence","evidence":[
{"name":"lending check","passage":"p0.1","kind":"check","names":"make race","test":"TestLending"},
{"name":"reads well","passage":"decision/2","kind":"judgment","names":"Whether the notice reads clearly"},
{"name":"forge limit","passage":"p0.1","kind":"outside","names":"The forge","reader":"development-manager"}]}]}`, lendingText(week, fetched)) + "\n```"
	_, writes, err := ExtractWrites(reply)
	if err != nil || len(writes) != 1 {
		t.Fatalf("ExtractWrites() = %+v, %v", writes, err)
	}
	recorded := amendLending(t, store, writes[0])
	want := []EvidenceEntry{
		{Name: "lending check", Passage: "p0.1", Kind: EvidenceCheck, Names: "make race", Test: "TestLending"},
		{Name: "reads well", Passage: "p0.2", Kind: EvidenceJudgment, Names: "Whether the notice reads clearly"},
		{Name: "forge limit", Passage: "p0.1", Kind: EvidenceOutside, Names: "The forge", Reader: domain.RoleDevelopmentManager},
	}
	if !reflect.DeepEqual(recorded.Evidence, want) {
		t.Fatalf("evidence = %+v, want %+v", recorded.Evidence, want)
	}
	if kept := amendLending(t, store, reviseLending([]string{fortnight, fetched}, PassageOutcome{"p0.1", OutcomeOpen, "architect"})); !reflect.DeepEqual(kept.Evidence, want) {
		t.Fatalf("a revision naming no evidence left %+v", kept.Evidence)
	}
	write := reviseLending([]string{fortnight, fetched})
	write.Evidence = []EvidenceChange{removed("lending check"), removed("reads well"), added("reads well", "p0.2", EvidenceJudgment, "Whether it is polite")}
	left := amendLending(t, store, write).Evidence
	if len(left) != 2 || left[0].Name != "forge limit" || left[1].Names != "Whether it is polite" {
		t.Fatalf("evidence = %+v, want the forge's entry and the replaced judgment", left)
	}
}

// Each thing wrong with the evidence a write names refuses it back, saying what.
func TestEvidenceAWriteMayNotCarryIsRefusedNamingTheProblem(t *testing.T) {
	t.Parallel()

	store := lendingStore(t)
	amendLending(t, store, revised(added("reads well", "p0.1", EvidenceJudgment, "Whether it reads clearly")))
	var overPassage, overDocument []EvidenceChange
	for index := range MaxPassageEvidence {
		overPassage = append(overPassage, added(fmt.Sprint("judgment ", index), "p0.1", EvidenceJudgment, "It"))
	}
	for index := range MaxEvidence {
		overDocument = append(overDocument, added(fmt.Sprint("judgment ", index), "p0.2", EvidenceJudgment, "It"))
	}
	gone := reviseLending([]string{fetched}, PassageOutcome{"p0.1", OutcomeDeclined, "nobody asks"})
	settled := Write{Action: WriteSettle, ID: "lending", Reason: "r", Settle: []SettledEdit{{1, "p0.1", OutcomeDeclined, "r"}}, Evidence: []EvidenceChange{removed("reads well")}}
	for _, each := range []struct {
		write Write
		want  string
	}{
		{revised(added("a", "p7.7", EvidenceJudgment, "It")), `evidence "a" names passage p7.7, and this document has no agreed passage of that name`},
		{revised(added("a", "context/1", EvidenceJudgment, "It")), "names passage context/1, and this document has no agreed passage"},
		{revised(added("reads well", "p0.2", EvidenceJudgment, "It")), `uses the name "reads well" twice`},
		{revised(added("a", "p0.1", "review", "It")), `kind "review" must be one of`},
		{revised(added("a, b", "p0.1", EvidenceJudgment, "It")), "name holds a comma"},
		{revised(added("a", "p0.1", EvidenceOutside, "The forge")), "reader is required for outside evidence"},
		{revised(func() EvidenceChange {
			change := added("a", "p0.1", EvidenceOutside, "The forge")
			change.Reader = "librarian"
			return change
		}()), `reader "librarian" is not a role`},
		{revised(added("a", "p0.1", EvidenceJudgment, strings.Repeat("x", MaxReasonBytes+1))), "names is 1025 bytes, limit is 1024"},
		{revised(testedBy(added("a", "p0.1", EvidenceCheck, "make race"), strings.Repeat("x", MaxReasonBytes+1))), "test is 1025 bytes, limit is 1024"},
		{revised(added(strings.Repeat("x", MaxReasonBytes+1), "p0.1", EvidenceJudgment, "It")), "name is 1025 bytes, limit is 1024"},
		{revised(overPassage...), "one more than the 10 entries passage"},
		{revised(overDocument...), "evidence has 101 entries, limit is 100"},
		{revised(removed("no such")), `evidence removes "no such", and the document names no evidence called that`},
		{gone, `passage p0.1 is no longer agreed in this document and still has evidence; remove "reads well"`},
		{settled, "refuses evidence"},
	} {
		if err := store.CheckWrite(domain.RoleArchitect, each.write); err == nil || !strings.Contains(err.Error(), each.want) {
			t.Errorf("CheckWrite() = %v, want %q", err, each.want)
		}
	}
	gone.Evidence = []EvidenceChange{removed("reads well")}
	if left := amendLending(t, store, gone).Evidence; len(left) != 0 {
		t.Errorf("evidence = %+v, want none once the passage and its entry are gone", left)
	}
}

// An already-true outcome names entries of its own passage, in the same write or
// already in the header, and holds them there until another outcome replaces it.
func TestAnAlreadyTrueOutcomeNamesEvidenceAndHoldsIt(t *testing.T) {
	t.Parallel()

	store := lendingStore(t)
	write := reviseLending([]string{fortnight, fetched}, PassageOutcome{"p0.1", OutcomeAlreadyTrue, "lending check, reads well"})
	write.Evidence = []EvidenceChange{added("lending check", "p0.1", EvidenceCheck, "make race"), added("reads well", "p0.2", EvidenceJudgment, "It")}
	want := `names "reads well", which is no evidence entry of that passage`
	if err := store.CheckWrite(domain.RoleArchitect, write); err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), `names "lending check"`) {
		t.Fatalf("CheckWrite() = %v, want %q alone", err, want)
	}
	for _, none := range []string{"", ",", " , ,"} {
		write.Outcomes[0].Names = none
		if err := store.CheckWrite(domain.RoleArchitect, write); err == nil || !strings.Contains(err.Error(), `"already-true" needs names`) {
			t.Fatalf("CheckWrite() naming %q = %v, want it refused as naming nothing", none, err)
		}
	}
	write.Outcomes[0].Names = "lending check"
	amendLending(t, store, write)

	keep := []string{fortnight, fetched}
	drop := reviseLending(keep)
	drop.Evidence = []EvidenceChange{removed("lending check")}
	if err := store.CheckWrite(domain.RoleArchitect, drop); err == nil || !strings.Contains(err.Error(), `removes "lending check", which the "already-true" outcome of passage p0.1 still names`) {
		t.Fatalf("CheckWrite() = %v, want the removal refused", err)
	}
	drop.Evidence = append(drop.Evidence, added("lending check", "p0.1", EvidenceCheck, "make test"))
	amendLending(t, store, drop)

	other := reviseLending([]string{"Tools are lent for a month.", fetched}, PassageOutcome{"p0.1", OutcomeOpen, "architect"})
	amendLending(t, store, other)
	settle := []SettledEdit{{3, "p0.1", OutcomeAlreadyTrue, "make test passes"}}
	asSettle := Write{Action: WriteSettle, ID: "lending", Reason: "r", Settle: settle}
	open := loadLending(t, store).OpenEdits
	asSettle.Settle[0].Revision = open[0].Revision
	if err := store.CheckWrite(domain.RoleArchitect, asSettle); err == nil || !strings.Contains(err.Error(), "settle for p0.1 says \"already-true\" and names \"make test passes\"") {
		t.Fatalf("CheckWrite() = %v, want words refused as evidence", err)
	}
	asSettle.Settle[0].Names = ","
	if err := store.CheckWrite(domain.RoleArchitect, asSettle); err == nil || !strings.Contains(err.Error(), `"already-true" needs names`) {
		t.Fatalf("CheckWrite() = %v, want a settlement naming nothing refused", err)
	}
	asSettle.Settle[0].Names = "lending check"
	if err := store.CheckWrite(domain.RoleArchitect, asSettle); err != nil {
		t.Fatalf("CheckWrite() = %v, want the entry in the header taken", err)
	}
	if _, err := store.Settle(domain.RoleArchitect, "lending", asSettle.Settle, "r", moment()); err != nil {
		t.Fatal(err)
	}
	last := reviseLending([]string{"Tools are lent for a month.", fetched})
	last.Evidence = []EvidenceChange{removed("lending check")}
	if err := store.CheckWrite(domain.RoleArchitect, last); err == nil || !strings.Contains(err.Error(), "still names") {
		t.Fatalf("CheckWrite() = %v, want the settled outcome to hold its entry", err)
	}
}

// Naming evidence says something, so a revision that also places the document
// is an amendment, whose line the approval count reads.
func TestAPlacementThatNamesEvidenceIsAnAmendment(t *testing.T) {
	t.Parallel()

	store := lendingStore(t)
	write := revised(readByManager(added("forge limit", "p0.1", EvidenceOutside, "The forge")))
	write.Built = BuiltProposed
	if last, _ := amendLending(t, store, write).LatestRevision(); last.Action != ActionAmended {
		t.Errorf("recorded as %+v", last)
	}
}
