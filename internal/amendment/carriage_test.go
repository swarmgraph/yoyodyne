package amendment

import (
	"strings"
	"testing"
	"time"
)

func testCarriage(id, artifactID string, revision int, run string) Carriage {
	return Carriage{
		SchemaVersion: SchemaVersion,
		ProposalID:    id,
		Artifact:      artifactID,
		Revision:      revision,
		Run:           run,
		Conversation:  "chat-architect",
		Write:         "document-12.1",
		CarriedAt:     time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC),
	}
}

// One proposal is driven through being made, approved, carried by a revision
// whose run is returned, carried again by a later revision, and landed. Each
// entry is on its record in order, and it stays owed until the landing.
func TestACarriedChangeKeepsEveryRevisionAndRunAndLeavesTheListOnlyWhenItLands(t *testing.T) {
	t.Parallel()

	first, _, records := approvedPair(t)

	// Approved and written by no revision: owed, and said to be not written.
	owed := UnlandedFor(records, first.Owner)
	if len(owed) != 2 || owed[0].Proposal.ID != first.ID || len(owed[0].Carried) != 0 {
		t.Fatalf("UnlandedFor() = %#v, want both approved changes owed and neither carried", owed)
	}
	if rendered := owed[0].RenderUnlanded(); !strings.Contains(rendered, "not yet written: no revision names it as carried") {
		t.Fatalf("RenderUnlanded() of an unwritten change = %q", rendered)
	}

	// Revision 4 carries it; its run is returned to the architect.
	returned := testCarriage(first.ID, "v1-design", 4, "run-returned")
	if err := MayCarry(records, first.ID, "v1-design"); err != nil {
		t.Fatalf("MayCarry() of an approved change = %v", err)
	}
	records = append(records, Record{Carriage: &returned})

	// Revision 5 carries it again and lands.
	again := testCarriage(first.ID, "v1-design", 5, "run-landed")
	if err := MayCarry(records, first.ID, "v1-design"); err != nil {
		t.Fatalf("MayCarry() after a returned run = %v, want the change carried again", err)
	}
	records = append(records, Record{Carriage: &again})

	owed = UnlandedFor(records, first.Owner)
	if len(owed) != 2 || owed[0].Proposal.ID != first.ID {
		t.Fatalf("UnlandedFor() = %v, want a carried change still owed until it lands", unlandedIDs(owed))
	}
	if got := owed[0].Carried; len(got) != 2 || got[0].Run != "run-returned" || got[0].Revision != 4 || got[1].Run != "run-landed" || got[1].Revision != 5 {
		t.Fatalf("Carried = %#v, want the returned run's revision then the later one", got)
	}
	rendered := owed[0].RenderUnlanded()
	for _, want := range []string{"carried by revision 4 of v1-design, handed to run run-returned", "carried by revision 5 of v1-design, handed to run run-landed", "not landed yet"} {
		if !strings.Contains(rendered, want) {
			t.Errorf("RenderUnlanded() = %q, want %q", rendered, want)
		}
	}

	landing := testLanding(first.ID, "v1-design")
	landing.Revision, landing.Run = 5, "run-landed"
	if err := MayLand(records, landing); err != nil {
		t.Fatalf("MayLand() = %v", err)
	}
	records = append(records, Record{Landing: &landing})

	if got := unlandedIDs(UnlandedFor(records, first.Owner)); len(got) != 1 || got[0] == first.ID {
		t.Fatalf("UnlandedFor() = %v, want the landed change gone and the other still owed", got)
	}
	if got := CarriagesOn(records, first.ID); len(got) != 2 {
		t.Fatalf("CarriagesOn() after landing = %#v, want both carriages kept", got)
	}
	if got, landed := LandingOn(records, first.ID); !landed || got.Commit != "09270b79" || got.Revision != 5 || got.Run != "run-landed" {
		t.Fatalf("LandingOn() = %#v, %v, want the revision, run and commit", got, landed)
	}
	if err := MayCarry(records, first.ID, "v1-design"); err == nil || !strings.Contains(err.Error(), "already landed") {
		t.Fatalf("MayCarry() of a landed change = %v, want a refusal", err)
	}
}

// A revision may carry only an approved, unlanded change to its own document,
// named by its whole id.
func TestOnlyAnApprovedChangeToTheSameDocumentCanBeCarried(t *testing.T) {
	t.Parallel()

	first, _, records := approvedPair(t)
	undecided := validProposal()
	undecided.ID = "amendment-00000000000000000000000000000001"
	declined := validProposal()
	declined.ID = "amendment-00000000000000000000000000000003"
	declining, err := declined.Decide(VerdictDeclined, DeciderOperator, "no", time.Date(2026, 11, 22, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("Decide() error = %v", err)
	}
	records = append(records, Record{Proposal: &undecided}, Record{Proposal: &declined}, Record{Decision: &declining})

	for name, tc := range map[string]struct {
		id, artifact, want string
	}{
		"a prefix":         {first.ID[:20], "v1-design", "whole id"},
		"nothing raised":   {"amendment-00000000000000000000000000000002", "v1-design", "no proposed change"},
		"another document": {first.ID, "v1-goals", "cannot carry it"},
		"undecided":        {undecided.ID, "v1-design", "not decided yet"},
		"declined":         {declined.ID, "v1-design", "was declined"},
	} {
		if err := MayCarry(records, tc.id, tc.artifact); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: MayCarry() = %v, want %q", name, err, tc.want)
		}
	}

	stray := testCarriage(first.ID, "v1-goals", 2, "run-stray")
	records = append(records, Record{Carriage: &stray})
	if got := CarriagesOn(records, first.ID); len(got) != 0 {
		t.Fatalf("CarriagesOn() = %#v, want a carriage of another document never read as this change's", got)
	}
}

func TestACarriageIsValidatedAsOneRecord(t *testing.T) {
	t.Parallel()

	proposal := validProposal()
	carriage := testCarriage(proposal.ID, proposal.Artifact, 3, "run-a")
	if err := (Record{Carriage: &carriage}).Validate(); err != nil {
		t.Fatalf("Validate() of a carriage = %v", err)
	}
	if err := (Record{Proposal: &proposal, Carriage: &carriage}).Validate(); err == nil {
		t.Fatal("Validate() accepted a record carrying a proposal and a carriage")
	}
	blank := carriage
	blank.Run, blank.CarriedAt = " ", time.Time{}
	err := blank.Validate()
	if err == nil || !strings.Contains(err.Error(), "run is required") || !strings.Contains(err.Error(), "carried_at is required") {
		t.Fatalf("Validate() of a carriage with no run or time = %v", err)
	}
}
