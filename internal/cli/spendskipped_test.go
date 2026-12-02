package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// A spend ledger holding a line this build cannot read still gives the cost by
// kind of every line it can, and both `yoyo status --spend` and `yoyo cost` say
// how many lines were left out.
func TestCostByKindSaysHowManyLedgerLinesWereSkipped(t *testing.T) {
	t.Parallel()

	calls, err := runstate.NewSpendStore(t.TempDir(), "yoyodyne")
	if err != nil {
		t.Fatalf("NewSpendStore() error = %v", err)
	}
	readable := runstate.Spend{
		SchemaVersion:  runstate.SpendSchemaVersion,
		ProductID:      "yoyodyne",
		At:             time.Now().UTC(),
		Role:           "product-manager",
		Phase:          runstate.SpendPhaseConversation,
		Classification: runstate.SpendKnown,
		AmountUSD:      2,
		AccountAlias:   "default",
		ConfigRevision: "cfg-0123456789ab",
		ConversationID: "chat-0123456789abcdef0123456789abcdef",
		Backend:        "claude-code",
	}
	if err := calls.Append(readable); err != nil {
		t.Fatalf("Append() error = %v", err)
	}
	file, err := os.OpenFile(filepath.Clean(calls.Path()), os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatalf("OpenFile() error = %v", err)
	}
	if _, err := file.WriteString("{\"schema_version\":1,\"phase\":\"document-check\"\n"); err != nil {
		t.Fatalf("WriteString() error = %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}

	kinds, problem, log := costKinds(calls, runstate.SpendQuery{Now: time.Now()})
	if problem != "" || kinds == nil || kinds.Calls != 1 || kinds.ReportedUSD != 2 {
		t.Fatalf("costKinds() = %+v, %q, want the one readable call", kinds, problem)
	}
	var status strings.Builder
	printCostKinds(&status, kinds, problem, log)
	if !strings.Contains(status.String(), "\n1 line of the spend ledger could not be read and is not counted\n") {
		t.Fatalf("status --spend prints %q", status.String())
	}

	total, _, problem, skipped := itemCostKinds(components{spend: calls}, "")
	if problem != "" || total == nil || total.Calls != 1 || skipped != 1 {
		t.Fatalf("itemCostKinds() = %+v, %q, %d, want the one readable call and one skipped", total, problem, skipped)
	}
	var cost strings.Builder
	printItemCostKinds(&cost, costOutput{CostKinds: total, CostKindsSkipped: skipped}, "")
	if !strings.Contains(cost.String(), "\n1 line of the spend ledger could not be read and is not counted\n") {
		t.Fatalf("yoyo cost prints %q", cost.String())
	}
}
