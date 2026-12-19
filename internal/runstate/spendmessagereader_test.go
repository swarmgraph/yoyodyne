package runstate

import "testing"

// A reading of an intake message is spent by the message reader, which is no
// role: its line names the reading alone, under its own kind, with no role,
// and a total of the log counts it while a query narrowed to another kind does
// not.
func TestAMessageReadingIsSpentUnderItsOwnKindWithNoRole(t *testing.T) {
	t.Parallel()
	line := testSpend(SpendPhaseMessageReader, 0.001)
	line.Role, line.Agent = "", ""
	line.RunID, line.WorkItemID = "", ""
	line.IntakeReadingID = "intake-0123456789-1"
	if err := line.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if line.StreamKind() != StreamMessageReader || StreamMessageReader.Followable() {
		t.Fatalf("kind = %q", line.StreamKind())
	}
	if !(SpendQuery{}).Covers(line) || !(SpendQuery{Match: line.IntakeReadingID}).Covers(line) {
		t.Fatal("a query naming no kind, or the reading itself, does not count the reading")
	}
	if (SpendQuery{Kinds: []StreamKind{StreamRun}}).Covers(line) {
		t.Fatal("a query narrowed to runs counts a message reading")
	}
	for name, change := range map[string]func(*Spend){
		"a role":                    func(s *Spend) { s.Role = "reviewer" },
		"a run as well":             func(s *Spend) { s.RunID = "run-0123456789abcdef0123456789abcdef" },
		"another kind":              func(s *Spend) { s.Phase = SpendPhaseDocumentUpkeep; s.Role = "architect" },
		"no reading under its kind": func(s *Spend) { s.IntakeReadingID = ""; s.DocumentCheckID = "document-check-0123456789abcdef" },
	} {
		changed := line
		change(&changed)
		if err := changed.Validate(); err == nil {
			t.Errorf("a message reader's line with %s was accepted", name)
		}
	}
	// Every other kind still needs a role.
	other := testSpend(SpendPhaseReview, 0.01)
	other.Role = ""
	if err := other.Validate(); err == nil {
		t.Fatal("a review line naming no role was accepted")
	}
}
