package amendment

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func testLanding(id, artifactID string) Landing {
	return Landing{
		SchemaVersion: SchemaVersion,
		ProposalID:    id,
		Artifact:      artifactID,
		Revision:      7,
		Run:           "run-landed",
		Commit:        "09270b79",
		LandedAt:      time.Date(2026, 11, 26, 9, 0, 0, 0, time.UTC),
	}
}

// approvedPair is two approved changes to the same design, the second approved
// after the first.
func approvedPair(t *testing.T) (Proposal, Proposal, []Record) {
	t.Helper()
	first := validProposal()
	second := validProposal()
	second.ID = "amendment-fedcba9876543210fedcba9876543210"
	firstApproval, err := first.DecideAsOwner(domain.RoleArchitect, VerdictApproved, "", "chat-architect", time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("DecideAsOwner() error = %v", err)
	}
	secondApproval, err := second.Decide(VerdictApproved, DeciderOperator, "", time.Date(2026, 11, 21, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Decide() error = %v", err)
	}
	return first, second, []Record{{Proposal: &first}, {Proposal: &second}, {Decision: &secondApproval}, {Decision: &firstApproval}}
}

func unlandedIDs(owed []Approved) []string {
	ids := make([]string, 0, len(owed))
	for _, approved := range owed {
		ids = append(ids, approved.Proposal.ID)
	}
	return ids
}

// An approved change leaves the list only when a landed revision names it. A
// revision of the same document that names another change, landing after both
// approvals, leaves it on the list.
func TestAnApprovedChangeIsWrittenOnlyWhenALandedRevisionNamesIt(t *testing.T) {
	t.Parallel()

	first, second, records := approvedPair(t)
	owed := Unlanded(records)
	if got := unlandedIDs(owed); len(got) != 2 || got[0] != first.ID || got[1] != second.ID {
		t.Fatalf("Unlanded() = %v, want both, oldest approval first", got)
	}
	if owed[0].Approval.Verdict != VerdictApproved || owed[0].Proposal.Artifact != "v1-design" {
		t.Fatalf("Unlanded()[0] = %#v, want the document and the approval", owed[0])
	}

	// A revision of v1-design lands naming only the second change.
	landing := testLanding(second.ID, "v1-design")
	if err := MayLand(records, landing); err != nil {
		t.Fatalf("MayLand() error = %v", err)
	}
	records = append(records, Record{Landing: &landing})
	if got := unlandedIDs(Unlanded(records)); len(got) != 1 || got[0] != first.ID {
		t.Fatalf("Unlanded() = %v, want only %s left: a revision of the same document that does not name it does not write it", got, first.ID)
	}
	if _, landed := LandingOn(records, first.ID); landed {
		t.Fatal("LandingOn() read a landing naming another change as this one's")
	}
	if got, landed := LandingOn(records, second.ID); !landed || got.Commit != "09270b79" {
		t.Fatalf("LandingOn() = %#v, %v", got, landed)
	}
	if forArchitect := UnlandedFor(records, domain.RoleArchitect); len(forArchitect) != 1 {
		t.Fatalf("UnlandedFor(architect) = %v", unlandedIDs(forArchitect))
	}
	if forProductManager := UnlandedFor(records, domain.RoleProductManager); len(forProductManager) != 0 {
		t.Fatalf("UnlandedFor(product-manager) = %v, want none", unlandedIDs(forProductManager))
	}
}

// A landing is refused unless it names an approved, not yet landed change to
// the same document; and a landing record of another document is never read as
// carrying the change, even where one reached the log.
func TestALandingMustNameAnApprovedChangeToTheSameDocument(t *testing.T) {
	t.Parallel()

	first, second, records := approvedPair(t)
	undecided := validProposal()
	undecided.ID = "amendment-00000000000000000000000000000001"
	records = append(records, Record{Proposal: &undecided})

	for name, tc := range map[string]struct {
		landing Landing
		want    string
	}{
		"nothing raised":     {testLanding("amendment-00000000000000000000000000000002", "v1-design"), "no proposed change"},
		"another document":   {testLanding(first.ID, "v1-goals"), "cannot carry it"},
		"not approved":       {testLanding(undecided.ID, "v1-design"), "is not approved"},
		"no commit recorded": {func() Landing { l := testLanding(first.ID, "v1-design"); l.Commit = " "; return l }(), "commit is required"},
	} {
		err := MayLand(records, tc.landing)
		if err == nil {
			err = tc.landing.Validate()
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want %q", name, err, tc.want)
		}
	}

	landing := testLanding(second.ID, "v1-design")
	records = append(records, Record{Landing: &landing})
	if err := MayLand(records, testLanding(second.ID, "v1-design")); err == nil || !strings.Contains(err.Error(), "already landed") {
		t.Fatalf("MayLand() of a landed change = %v, want a refusal", err)
	}

	stray := testLanding(first.ID, "v1-goals")
	records = append(records, Record{Landing: &stray})
	if _, landed := LandingOn(records, first.ID); landed {
		t.Fatal("a landing of another document was read as carrying the change")
	}
}

func TestARecordCarriesOneOfAProposalADecisionOrALanding(t *testing.T) {
	t.Parallel()

	proposal := validProposal()
	landing := testLanding(proposal.ID, proposal.Artifact)
	if err := (Record{Landing: &landing}).Validate(); err != nil {
		t.Fatalf("Validate() of a landing = %v", err)
	}
	if err := (Record{Proposal: &proposal, Landing: &landing}).Validate(); err == nil {
		t.Fatal("Validate() accepted a record carrying a proposal and a landing")
	}
}

func TestAnUnlandedChangeIsRenderedWithItsDocumentAndApproval(t *testing.T) {
	t.Parallel()

	first, _, records := approvedPair(t)
	owed := Unlanded(records)
	rendered := owed[0].RenderUnlanded()
	for _, want := range []string{first.ID, "v1-design", "approved by the architect under the architect's authority", "change: say which of the two orderings holds"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("RenderUnlanded() = %q, want %q", rendered, want)
		}
	}
}
