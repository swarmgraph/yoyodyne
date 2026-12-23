package ownership

import (
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// A role's decision the harness cannot yet carry out keeps the role as its
// owner and carries the operator's hand: the capability the harness lacks, what
// he types, and the work item that closes the gap. None of them names him as
// the owner, because none is his decision.
func TestARolesDecisionThatNeedsTheOperatorsHandKeepsTheRoleAsOwner(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		kind     Kind
		record   Record
		owner    Mover
		need     HandNeed
		closedBy string
		types    string
	}{
		{
			// The shipped owners decide their own amendments, so the case is an
			// owner the harness has not given the decision.
			name:   "an amendment whose owner cannot decide it",
			kind:   KindAmendment,
			record: Record{Role: domain.RoleDevelopmentManager, Command: "yoyo amendment approve|decline amendment-1 --reason \"<why>\""},
			owner:  MoverDevelopmentManager,
			need:   HandAmendmentDecision,
			types:  "yoyo amendment approve|decline amendment-1",
		},
		{
			name:     "an operational-configuration recommendation the Lead Product Manager handled",
			kind:     KindOperatorAction,
			record:   Record{FromReport: true, Role: domain.RoleProductManager, Hand: HandOperationalConfiguration},
			owner:    MoverProductManager,
			need:     HandOperationalConfiguration,
			closedBy: "yoyodyne-ifd.434.8",
			types:    ".yoyodyne/config.yaml",
		},
		{
			name:   "a document an architect wrote from a conversation",
			kind:   KindDocumentApproval,
			record: Record{Role: domain.RoleArchitect, Command: "yoyo agent chat architect --message \"approve document-7.1\""},
			owner:  MoverArchitect,
			need:   HandDocumentConfirmation,
			types:  "yoyo agent chat architect --message \"approve document-7.1\"",
		},
		{
			// A finished design the harness cannot land is the architect's
			// finished work, product intent or not: nobody is asked to decide it.
			name:   "a finished document waiting for a person to put it in place",
			kind:   KindDocumentApproval,
			record: Record{Role: domain.RoleArchitect, FundamentalIntent: true, Hand: HandDocumentPlacement, Command: "commit the text confirmed as document-7.1 to docs/designs/x.md"},
			owner:  MoverArchitect,
			need:   HandDocumentPlacement,
			types:  "docs/designs/x.md",
		},
	}
	for _, c := range cases {
		answer := Resolve(c.kind, c.record)
		if answer.Owner != c.owner {
			t.Errorf("%s: owned by %q, want the role that decided it, %q", c.name, answer.Owner, c.owner)
		}
		if answer.Owner.IsOperator() || answer.Reason != "" {
			t.Errorf("%s: names the operator as owner (%+v), want the role's decision with his hand", c.name, answer)
		}
		if !answer.NeedsHand() {
			t.Fatalf("%s: carries no hand: %+v", c.name, answer)
		}
		hand := answer.Hand
		if !hand.Who.IsOperator() || hand.Need != c.need || hand.ClosedBy != c.closedBy {
			t.Errorf("%s: hand %+v, want the operator's for %q closed by %q", c.name, hand, c.need, c.closedBy)
		}
		if strings.TrimSpace(hand.Missing) == "" || !strings.Contains(hand.Types, c.types) {
			t.Errorf("%s: hand %+v does not name the missing capability and %q to type", c.name, hand, c.types)
		}
		said := hand.Says(answer.Owner)
		if !strings.HasPrefix(said, answer.Owner.Possessive()+" decision") || !strings.Contains(said, hand.Types) {
			t.Errorf("%s: says %q, want the deciding role and what to type", c.name, said)
		}
		if c.closedBy != "" && !strings.Contains(said, c.closedBy) {
			t.Errorf("%s: says %q, want the item that ends the need", c.name, said)
		}
		if c.need.BySetting() && (hand.Setting == "" || hand.Ends == "") {
			t.Errorf("%s: hand %+v does not carry the setting and what stops the wait", c.name, hand)
		}
		if !c.need.BySetting() && (hand.Setting != "" || hand.Ends != "") {
			t.Errorf("%s: hand %+v names a setting for a capability the harness lacks", c.name, hand)
		}
		if c.need.BySetting() && (strings.Contains(said, "yoyodyne-") || !strings.Contains(said, "approval setting") || !strings.Contains(said, "changing that setting")) {
			t.Errorf("%s: says %q, want the project's approval setting as the reason and no work item", c.name, said)
		}
	}
}

// A raise of an item's cap past the development manager's five is the Lead
// Product Manager's to grant, and the harness carries it out, so an escalation or
// a handling recorded before that names her as the one deciding and carries no
// step for the operator to type. A new record naming it is refused with the path.
func TestACapRaisePastTheDevelopmentManagersFiveIsTheLeadProductManagersWithNoHand(t *testing.T) {
	t.Parallel()
	for _, record := range []Record{
		{FromEscalation: true, Hand: HandCapCrossing, Command: "yoyo triage override --budget \"review-rounds\" --cap <n> item-1"},
		{FromReport: true, Role: domain.RoleDevelopmentManager, Hand: HandCapCrossing},
	} {
		answer := Resolve(KindOperatorAction, record)
		if answer.Owner != MoverProductManager || answer.Hand != nil || answer.NeedsHand() || answer.Owner.IsOperator() {
			t.Errorf("%+v resolves to %+v, want the Lead Product Manager deciding with no hand", record, answer)
		}
		if strings.Contains(answer.Capability, "yoyo triage override") || strings.Contains(answer.Remedy, "operator") {
			t.Errorf("%+v resolves to %+v, which still carries a step for the operator", record, answer)
		}
	}
	if HandCapCrossing.Valid() || !HandCapCrossing.Known() || HandCapCrossing.CheckStored() != nil {
		t.Errorf("the cap-crossing hand reads as valid=%v known=%v stored=%v, want a closed gap a stored record may still name",
			HandCapCrossing.Valid(), HandCapCrossing.Known(), HandCapCrossing.CheckStored())
	}
	err := HandCapCrossing.Check()
	if err == nil || !strings.Contains(err.Error(), `"grant"`) || !strings.Contains(err.Error(), "product-manager") {
		t.Errorf("a new record naming the cap-crossing hand is checked as %v, want it refused with the Lead Product Manager's grant as the path", err)
	}
}

// The owners the harness ships decide their own amendments, so an amendment
// against their documents needs nobody's hand; a document stating the
// product's intent is the operator's own decision and is no role's needing his
// hand.
func TestAHandIsCarriedOnlyWhereTheHarnessLacksTheCapability(t *testing.T) {
	t.Parallel()
	for _, role := range []domain.AgentRole{domain.RoleArchitect, domain.RoleProductManager} {
		if answer := Resolve(KindAmendment, Record{Role: role}); answer.Hand != nil {
			t.Errorf("an amendment owned by the %s carries a hand %+v, though the %s decides it", role, answer.Hand, role)
		}
	}
	answer := Resolve(KindDocumentApproval, Record{Role: domain.RoleProductManager, FundamentalIntent: true})
	if !answer.Owner.IsOperator() || answer.Hand != nil {
		t.Errorf("a document stating the product's intent resolves to %+v, want the operator's with no hand", answer)
	}
	// A document the harness confirms by itself is nobody's decision, whatever
	// its kind: it is the harness's, with no hand.
	for _, record := range []Record{{Role: domain.RoleArchitect, HarnessConfirms: true}, {Role: domain.RoleProductManager, FundamentalIntent: true, HarnessConfirms: true}} {
		if answer := Resolve(KindDocumentApproval, record); answer.Owner != MoverHarness || answer.Hand != nil {
			t.Errorf("a document the harness confirms (%+v) resolves to %+v, want the harness's with no hand", record, answer)
		}
	}
	// A hand naming a gap nobody recorded is no hand: the finding goes back as
	// one naming the operator for no reason.
	answer = Resolve(KindOperatorAction, Record{FromReport: true, Hand: "a-gap-nobody-named"})
	if answer.Hand != nil || answer.Owner != MoverProductManager {
		t.Errorf("a finding with an unknown hand resolves to %+v, want the Lead Product Manager's with no hand", answer)
	}
}

// Every hand in every fixture record is on an answer naming a role, never the
// operator, the harness, or nobody.
func TestNoAnswerNamingAnybodyButARoleCarriesAHand(t *testing.T) {
	t.Parallel()
	for _, kind := range Kinds() {
		for _, record := range fixtureRecords() {
			for _, need := range append(HandNeeds(), "") {
				record.Hand = need
				answer := Resolve(kind, record)
				if answer.Hand != nil && !domain.AgentRole(answer.Owner).Valid() {
					t.Errorf("%s %+v resolves to %+v, a hand on an owner that is no role", kind, record, answer)
				}
			}
		}
	}
}

func TestEveryHandNeedNamesWhatIsMissing(t *testing.T) {
	t.Parallel()
	for _, need := range HandNeeds() {
		if !need.Valid() || strings.TrimSpace(need.Missing()) == "" || need.Check() != nil {
			t.Errorf("hand %q does not say what the harness lacks", need)
		}
	}
	if err := HandNeed("unknown").Check(); err == nil {
		t.Error("an unknown hand passes its check")
	}
}
