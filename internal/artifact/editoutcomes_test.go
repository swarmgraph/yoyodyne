package artifact

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// lendingStore holds one design with two agreed passages, p0.1 and p0.2.
func lendingStore(t *testing.T) Store {
	t.Helper()
	store := newStore(t)
	store.KindHomes = map[Kind]string{KindDesign: designsHome, KindDecision: decisionsHome}
	if _, err := store.Create(domain.RoleArchitect, Draft{ID: "lending", Kind: KindDesign, Title: "Lending", Directory: designsHome, Body: lendingText("Tools are lent for a week.", "Late tools are fetched by the lender."), Reason: "first"}, moment()); err != nil {
		t.Fatal(err)
	}
	return store
}

func lendingText(passages ...string) string {
	return "# Lending\n\n## Decision\n\n" + strings.Join(passages, "\n\n") + "\n"
}

// reviseLending is a revision of the design to these passages, saying outcomes.
func reviseLending(passages []string, outcomes ...PassageOutcome) Write {
	return Write{Action: WriteRevise, ID: "lending", Body: lendingText(passages...), Reason: "revised", Outcomes: outcomes}
}

func amendLending(t *testing.T, store Store, write Write) Artifact {
	t.Helper()
	if err := store.CheckWrite(domain.RoleArchitect, write); err != nil {
		t.Fatalf("CheckWrite() = %v", err)
	}
	if _, err := store.Amend(domain.RoleArchitect, "lending", write.Amendment(), moment()); err != nil {
		t.Fatal(err)
	}
	return loadLending(t, store)
}

const (
	week      = "Tools are lent for a week."
	fortnight = "Tools are lent for a fortnight."
	fetched   = "Late tools are fetched by the lender."
	insured   = "Every tool worth more than fifty pounds is insured before it leaves."
)

// openLending is the design after a revision that leaves the edit of p0.1 open.
func openLending(t *testing.T) Store {
	t.Helper()
	store := lendingStore(t)
	amendLending(t, store, reviseLending([]string{fortnight, fetched}, PassageOutcome{"p0.1", OutcomeOpen, "development-manager"}))
	return store
}

// A revision's entries are written on its line in the header, an added
// passage's under the identity the harness gave it, and an edit with no outcome
// yet is kept under open_edits, open from when the role wrote it.
func TestARevisionIsPublishedWithWhatBecameOfEachEdit(t *testing.T) {
	t.Parallel()

	store := lendingStore(t)
	write := reviseLending([]string{fortnight, insured},
		PassageOutcome{"p0.1", OutcomeOpen, "development-manager"},
		PassageOutcome{"p0.2", OutcomeReplaced, "decision/2"},
		PassageOutcome{"decision/2", OutcomeExistingWork, "yoyodyne-abc1"})
	write.Passages = []PassageClaim{{At: "decision/2", New: true}}
	write.MadeAt = moment().Add(-time.Hour)
	if err := store.CheckWrite(domain.RoleArchitect, write); err != nil {
		t.Fatalf("CheckWrite() = %v", err)
	}
	confirmed, ok, err := store.PrepareConfirmation(domain.RoleArchitect, write, Policy{Designs: domain.ApprovalAutomatic}, "confirmed", moment())
	if err != nil || !ok {
		t.Fatalf("PrepareConfirmation() = %v, %v", ok, err)
	}
	if err := confirmed.Validate(); err != nil {
		t.Fatal(err)
	}
	published, err := parse(confirmed.Content)
	if err != nil {
		t.Fatal(err)
	}
	changed, _ := published.ChangedRevision()
	if want := []PassageOutcome{{"p0.1", OutcomeOpen, "development-manager"}, {"p0.2", OutcomeReplaced, "p1.1"}, {"p1.1", OutcomeExistingWork, "yoyodyne-abc1"}}; !reflect.DeepEqual(changed.Outcomes, want) {
		t.Errorf("outcomes = %+v, want %+v", changed.Outcomes, want)
	}
	if want := []OpenEdit{{Revision: 1, Passage: "p0.1", Next: domain.RoleDevelopmentManager, Opened: write.MadeAt}}; !reflect.DeepEqual(published.OpenEdits, want) {
		t.Errorf("open_edits = %+v, want %+v", published.OpenEdits, want)
	}
}

// A settle moves an open edit under settled, changes no text, raises only the
// revision number, and is confirmed whatever the approval setting asks,
// carrying no approval of its own.
func TestASettleRecordsWhatBecameOfAnOpenEdit(t *testing.T) {
	t.Parallel()

	store := openLending(t)
	if _, err := store.Approve("lending", "approved by the operator in conversation", moment()); err != nil {
		t.Fatal(err)
	}
	before := loadLending(t, store)
	write := Write{Action: WriteSettle, ID: "lending", Reason: "the work is admitted", Settle: []SettledEdit{{1, "p0.1", OutcomeNewWork, "yoyodyne-abc1"}}}
	if err := store.CheckWrite(domain.RoleArchitect, write); err != nil {
		t.Fatalf("CheckWrite() = %v", err)
	}
	confirmed, ok, err := store.PrepareConfirmation(domain.RoleArchitect, write, Policy{Designs: domain.ApprovalHuman}, "confirmed", moment().Add(time.Hour))
	if err != nil || !ok {
		t.Fatalf("PrepareConfirmation() = %v, %v, want a settle confirmed under any setting", ok, err)
	}
	if err := confirmed.Validate(); err != nil {
		t.Fatal(err)
	}
	if confirmed.OperatorApproved() || !confirmed.Decided() || confirmed.Settle == nil {
		t.Errorf("a settle reads as approved by the operator, or as undecided: %+v", confirmed.Settle)
	}
	after, err := parse(confirmed.Content)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.OpenEdits) != 0 || !reflect.DeepEqual(after.Settled, write.Settle) {
		t.Errorf("open_edits = %+v, settled = %+v", after.OpenEdits, after.Settled)
	}
	was, _ := before.ChangedRevision()
	is, _ := after.ChangedRevision()
	if after.RevisionNumber() != before.RevisionNumber()+1 || !reflect.DeepEqual(is, was) || after.ApprovalState() != ApprovalApproved || after.RevisionsSinceApproval() != before.RevisionsSinceApproval() {
		t.Errorf("a settle moved more than the revision number: %+v, was %+v; approval %q", is, was, after.ApprovalState())
	}
	if !strings.HasSuffix(confirmed.Content, lendingText(fortnight, fetched)) {
		t.Errorf("a settle changed the text:\n%s", confirmed.Content)
	}

	if _, err := store.Settle(domain.RoleArchitect, "lending", write.Settle, "the work is admitted", moment()); err != nil {
		t.Fatal(err)
	}
	if kept := loadLending(t, store); len(kept.OpenEdits) != 0 || !reflect.DeepEqual(kept.Settled, write.Settle) {
		t.Errorf("written to the checkout, open_edits = %+v, settled = %+v", kept.OpenEdits, kept.Settled)
	}
}

// Each thing the document itself can answer is refused when the write is
// checked, with the problem named, and by the store as well.
func TestAnOutcomeTheDocumentDoesNotBearOutIsRefused(t *testing.T) {
	t.Parallel()

	reword := []string{fortnight, fetched}
	settle := func(edit SettledEdit) Write {
		return Write{Action: WriteSettle, ID: "lending", Reason: "settled", Settle: []SettledEdit{edit}}
	}
	for name, test := range map[string]struct {
		role  domain.AgentRole
		write Write
		says  string
	}{
		"a changed passage with no entry":          {"", reviseLending(reword), `p0.1, reworded, which now reads "Tools are lent for a fortnight."`},
		"an added passage with no entry":           {"", reviseLending([]string{week, fetched, insured}), "decision/3, added"},
		"a removed passage with no entry":          {"", reviseLending([]string{week}), "p0.2, removed"},
		"an entry for a passage it did not change": {"", reviseLending(reword, PassageOutcome{"p0.1", OutcomeWordingOnly, ""}, PassageOutcome{"p0.2", OutcomeWordingOnly, ""}), "outcomes has an entry for p0.2, and this revision did not change"},
		"two entries for one passage":              {"", reviseLending(reword, PassageOutcome{"p0.1", OutcomeWordingOnly, ""}, PassageOutcome{"decision/1", OutcomeWordingOnly, ""}), "two entries for decision/1"},
		"a word that is not one of the seven":      {"", reviseLending(reword, PassageOutcome{"p0.1", "done", ""}), `"done"`},
		"open with no role":                        {"", reviseLending(reword, PassageOutcome{"p0.1", OutcomeOpen, ""}), `"open" needs names, the role`},
		"open with a role that does not exist":     {"", reviseLending(reword, PassageOutcome{"p0.1", OutcomeOpen, "lender"}), `"lender", which is not a role`},
		"existing work with no work item":          {"", reviseLending(reword, PassageOutcome{"p0.1", OutcomeExistingWork, ""}), "existing-work names"},
		"declined with no reason":                  {"", reviseLending(reword, PassageOutcome{"p0.1", OutcomeDeclined, ""}), `"declined" needs names`},
		"replaced by a passage that is not there":  {"", reviseLending(reword, PassageOutcome{"p0.1", OutcomeReplaced, "p7.1"}), `replaced names "p7.1", and this document has no such passage or revision`},
		"replaced by a revision that is not there": {"", reviseLending(reword, PassageOutcome{"p0.1", OutcomeReplaced, "9"}), `replaced names "9"`},
		"names past its limit":                     {"", reviseLending(reword, PassageOutcome{"p0.1", OutcomeDeclined, strings.Repeat("w", MaxReasonBytes+1)}), "names is 1025 bytes, limit is 1024"},
		"settling an edit that is not open":        {"", settle(SettledEdit{0, "p0.1", OutcomeDeclined, "no"}), "the edit of p0.1 in revision 0, which is not open"},
		"settling an edit as open":                 {"", settle(SettledEdit{0, "p0.1", OutcomeOpen, "architect"}), "open is no outcome to settle an edit with"},
		"settling another role's document":         {domain.RoleProductManager, settle(SettledEdit{0, "p0.1", OutcomeDeclined, "no"}), "architect"},
	} {
		store := lendingStore(t)
		role := domain.RoleArchitect
		if test.role != "" {
			role = test.role
		}
		err := store.CheckWrite(role, test.write)
		if err == nil || !strings.Contains(err.Error(), test.says) {
			t.Errorf("%s: CheckWrite() = %v, want it to say %q", name, err, test.says)
		}
		if _, _, err := store.PrepareConfirmation(role, test.write, Policy{Designs: domain.ApprovalAutomatic}, "confirmed", moment()); err == nil {
			t.Errorf("%s: the store confirmed it", name)
		}
	}
}

// An uncertain match is refused before any outcome is asked for, so an entry
// always names a passage the harness has matched.
func TestAnUncertainMatchIsRefusedBeforeItsOutcomes(t *testing.T) {
	t.Parallel()

	err := lendingStore(t).CheckWrite(domain.RoleArchitect, reviseLending([]string{"A borrower asks first.", "Nothing leaves without a name."}))
	if err == nil || !strings.Contains(err.Error(), "cannot be matched with certainty") || strings.Contains(err.Error(), "outcomes has no entry") {
		t.Fatalf("CheckWrite() = %v, want only the uncertain match refused", err)
	}
}

// A later edit of a passage ends an earlier one still open, which is settled as
// replaced by that revision, unless the later edit changes only the wording.
func TestALaterEditReplacesAnOpenOneOfTheSamePassage(t *testing.T) {
	t.Parallel()

	store := openLending(t)
	reworded := amendLending(t, store, reviseLending([]string{"Tools are lent for a fortnight, no longer.", fetched}, PassageOutcome{"p0.1", OutcomeWordingOnly, ""}))
	if len(reworded.OpenEdits) != 1 || reworded.OpenEdits[0].Revision != 1 || len(reworded.Settled) != 0 {
		t.Fatalf("a wording-only edit moved the open one: %+v, %+v", reworded.OpenEdits, reworded.Settled)
	}
	again := amendLending(t, store, reviseLending([]string{"Tools are lent for a month, no longer.", fetched}, PassageOutcome{"p0.1", OutcomeOpen, "architect"}))
	if len(again.OpenEdits) != 1 || again.OpenEdits[0].Revision != 3 {
		t.Errorf("open_edits = %+v, want only the edit of revision 3", again.OpenEdits)
	}
	if want := []SettledEdit{{1, "p0.1", OutcomeReplaced, "3"}}; !reflect.DeepEqual(again.Settled, want) {
		t.Errorf("settled = %+v, want %+v", again.Settled, want)
	}
}

// A document whose header holds no passage identities yet gains them all in one
// revision, and only the passage that revision changed needs an entry.
func TestADocumentGainingItsIdentitiesIsAskedOnlyForWhatChanged(t *testing.T) {
	t.Parallel()

	store := newStore(t)
	store.KindHomes = map[Kind]string{KindDesign: designsHome}
	write(t, store, designsHome+"/lending.md", "---\nid: lending\nkind: design\ntitle: Lending\nstatus: active\nrevision: 0\nchanged:\n    action: created\n    by: architect\n    at: 2026-08-17T12:00:00Z\n    reason: r\n---\n"+lendingText(week, fetched))
	err := store.CheckWrite(domain.RoleArchitect, reviseLending([]string{week, fetched, insured}))
	if err == nil || !strings.Contains(err.Error(), "decision/3, added") || strings.Contains(err.Error(), "decision/1") {
		t.Fatalf("CheckWrite() = %v, want an entry asked for the added passage alone", err)
	}
	amendLending(t, store, reviseLending([]string{week, fetched, insured}, PassageOutcome{"decision/3", OutcomeDeclined, "the insurer asks for nothing yet"}))
}

// manyPassages is a design of this many agreed passages, all different.
func manyPassages(count int, says string) []string {
	passages := make([]string, count)
	for index := range passages {
		passages[index] = fmt.Sprintf("Shelf %d holds %s.", index, says)
	}
	return passages
}

// A revision that would leave a fifty-first edit open is refused, saying to
// settle some first, and settling in the same revision makes the room.
func TestADocumentHoldsAtMostFiftyOpenEdits(t *testing.T) {
	t.Parallel()

	store := lendingStore(t)
	passages := append([]string{week, fetched}, manyPassages(MaxOpenEdits+1, "ladders")...)
	outcomes := make([]PassageOutcome, 0, len(passages))
	for index := range MaxOpenEdits + 1 {
		outcomes = append(outcomes, PassageOutcome{fmt.Sprintf("decision/%d", index+3), OutcomeOpen, "architect"})
	}
	err := store.CheckWrite(domain.RoleArchitect, reviseLending(passages, outcomes...))
	if err == nil || !strings.Contains(err.Error(), "would leave 51 edits open, and a document holds at most 50; settle some of them first") {
		t.Fatalf("CheckWrite() = %v, want the fifty-first open edit refused", err)
	}
	full := amendLending(t, store, reviseLending(passages[:len(passages)-1], outcomes[:MaxOpenEdits]...))
	if len(full.OpenEdits) != MaxOpenEdits {
		t.Fatalf("%d edits are open, want %d", len(full.OpenEdits), MaxOpenEdits)
	}
	last := reviseLending(passages, outcomes[MaxOpenEdits])
	if err := store.CheckWrite(domain.RoleArchitect, last); err == nil {
		t.Fatal("an edit left open past the limit was not refused")
	}
	last.Settle = []SettledEdit{{full.OpenEdits[0].Revision, full.OpenEdits[0].Passage, OutcomeDeclined, "not wanted"}}
	if after := amendLending(t, store, last); len(after.OpenEdits) != MaxOpenEdits || len(after.Settled) != 1 {
		t.Fatalf("%d open and %d settled, want %d and 1", len(after.OpenEdits), len(after.Settled), MaxOpenEdits)
	}
}

// One revision carries at most a thousand entries. The header keeps the latest
// thousand settled edits, so a document that has settled that many can still
// settle one more.
func TestOutcomesAndSettledHoldAtMostAThousand(t *testing.T) {
	t.Parallel()

	many := make([]PassageOutcome, MaxOutcomeEntries+1)
	for index := range many {
		many[index] = PassageOutcome{fmt.Sprintf("p0.%d", index+1), OutcomeWordingOnly, ""}
	}
	if err := lendingStore(t).CheckWrite(domain.RoleArchitect, reviseLending([]string{fortnight, fetched}, many...)); err == nil || !strings.Contains(err.Error(), "outcomes has 1001 entries, limit is 1000") {
		t.Fatalf("CheckWrite() = %v, want 1001 outcomes refused", err)
	}

	recorded := Artifact{OpenEdits: []OpenEdit{{Revision: 7, Passage: "p7.1", Next: domain.RoleArchitect, Opened: moment()}}}
	for index := range MaxOutcomeEntries {
		recorded.Settled = append(recorded.Settled, SettledEdit{index, "p0.1", OutcomeWordingOnly, ""})
	}
	if err := recorded.settle([]SettledEdit{{7, "p7.1", OutcomeWordingOnly, ""}}); err != nil {
		t.Fatal(err)
	}
	if len(recorded.Settled) != MaxOutcomeEntries || recorded.Settled[0].Revision != 1 || recorded.Settled[MaxOutcomeEntries-1].Passage != "p7.1" {
		t.Fatalf("settled holds %d, from %+v to %+v", len(recorded.Settled), recorded.Settled[0], recorded.Settled[len(recorded.Settled)-1])
	}
}

// Entries count toward the limit on the whole file, which is refused back to
// the writer when the write is checked.
func TestOutcomesCountTowardTheFileLimit(t *testing.T) {
	t.Parallel()

	store := lendingStore(t)
	const count = 420
	passages := append([]string{week, fetched}, manyPassages(count, "ladders")...)
	outcomes := make([]PassageOutcome, count)
	for index := range outcomes {
		outcomes[index] = PassageOutcome{fmt.Sprintf("decision/%d", index+3), OutcomeDeclined, strings.Repeat("w", MaxReasonBytes)}
	}
	write := reviseLending(passages, outcomes...)
	write.Body += "\n## Notes\n\n" + strings.Repeat("Words. ", (MaxWriteBodyBytes-len(write.Body)-20)/7)
	err := store.CheckWrite(domain.RoleArchitect, write)
	if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("the limit is %d", MaxFileBytes)) {
		t.Fatalf("CheckWrite() = %v, want a file past %d bytes refused", err, MaxFileBytes)
	}
}

// Every role that writes documents is told of the entries, the seven words, the
// settle action and the limit on open edits.
func TestTheWriteContractDescribesOutcomesAndSettle(t *testing.T) {
	t.Parallel()

	store := generatedStore(t.TempDir())
	for _, role := range []domain.AgentRole{domain.RoleArchitect, domain.RoleProductManager, domain.RoleDevelopmentManager} {
		filing, err := store.Filing(role)
		if err != nil {
			t.Fatal(err)
		}
		contract := WriteContract(role, filing)
		if contract == "" {
			continue
		}
		required := []string{`"outcomes"`, `"action":"settle"`, `"settle":[{"revision":12,"passage":"p12.3"`, "at most 50 open edits"}
		for _, word := range Outcomes() {
			required = append(required, `"`+string(word)+`"`)
		}
		for _, said := range required {
			if !strings.Contains(contract, said) {
				t.Errorf("the %s's write contract does not state %s", role, said)
			}
		}
	}
}
