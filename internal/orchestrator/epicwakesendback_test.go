package orchestrator

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicwake"
)

// The Lead Product Manager's pass is told, beside work that moved up to her, the
// action that gives it back; the pass of the role it went back to is told who
// sent it, when, and why.
func TestAPassIsToldHowWorkGoesBackAndThatItCameBack(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 3, 14, 30, 0, 0, time.UTC)
	movedUp := epicwake.Kept{Event: epicwake.Event{Key: "parts", Role: domain.RoleProductManager, Items: []string{"yoyodyne-ufy5"}, Says: "epic yoyodyne-ihd7: write the part descriptions"}, From: domain.RoleArchitect, Seen: at}
	lead := epicWakeMessage("lead-sweep", []epicwake.Kept{movedUp}, EpicWakeDue{}, domain.RoleProductManager, amendmentBatch{})
	if !strings.Contains(lead, `so it is yours now; if the architect is the one to finish it, {"action":"send-back","id":"yoyodyne-ufy5"} with your reason gives it back with its count started again)`) {
		t.Fatalf("the Lead Product Manager is not told how to send it back:\n%s", lead)
	}

	back := movedUp
	back.Role, back.From = domain.RoleArchitect, ""
	back.SentBack = &epicwake.SentBack{At: at, By: epicwake.SentByLeadProductManager, Reason: "each pass of hers publishes a document"}
	architect := epicWakeMessage("architect-sweep", []epicwake.Kept{back}, EpicWakeDue{}, domain.RoleArchitect, amendmentBatch{})
	if !strings.Contains(architect, "it had moved up from you, and the Lead Product Manager sent it back to you at") ||
		!strings.Contains(architect, "with your count of passes started again: each pass of hers publishes a document)") {
		t.Fatalf("the architect is not told the work was sent back to her and why:\n%s", architect)
	}
}
