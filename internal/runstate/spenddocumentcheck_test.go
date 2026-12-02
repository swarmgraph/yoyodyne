package runstate

import "testing"

// A quick check of a document after a landing belongs to no run or
// conversation: its line names the check alone, under document upkeep, and a
// total of the log counts it while a query narrowed to another kind does not.
func TestADocumentCheckIsSpentUnderDocumentUpkeepAndCountedInTheTotal(t *testing.T) {
	t.Parallel()
	line := testSpend(SpendPhaseDocumentUpkeep, 0.02)
	line.Role, line.Agent = "architect", "architect"
	line.RunID, line.WorkItemID = "", ""
	line.DocumentCheckID = "document-check-0123456789abcdef"
	if err := line.Validate(); err != nil {
		t.Fatalf("Validate() = %v", err)
	}
	if line.StreamKind() != StreamDocumentCheck || StreamDocumentCheck.Followable() {
		t.Fatalf("kind = %q", line.StreamKind())
	}
	if !(SpendQuery{}).Covers(line) || !(SpendQuery{Match: line.DocumentCheckID}).Covers(line) {
		t.Fatal("a query naming no kind, or the check itself, does not count the check")
	}
	if (SpendQuery{Kinds: []StreamKind{StreamRun}}).Covers(line) {
		t.Fatal("a query narrowed to runs counts a document check")
	}
	twice := line
	twice.RunID = "run-0123456789abcdef0123456789abcdef"
	if err := twice.Validate(); err == nil {
		t.Fatal("a line naming a run and a document check was accepted")
	}
}
