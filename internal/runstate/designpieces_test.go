package runstate

import (
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

const piecesDesign = "# A design\n\n## Build pieces\n\n1. **The first piece.** What it does.\n2. The second piece.\n"

func landedDesignRun(owner domain.AgentRole, content, before string) State {
	return State{
		RunID:       "run-1",
		Status:      StatusSucceeded,
		Integration: &Integration{TargetBranch: "main", TargetCommit: "abc"},
		Document: &DocumentPublication{
			Owner:     owner,
			Candidate: artifact.ConfirmedDocument{Content: content, Before: before},
		},
	}
}

// A landed architect's document naming pieces its earlier revision did not
// waits on the Lead Product Manager until a pass marks it; nothing else does.
func TestOnlyALandedArchitectsDocumentNamingNewPiecesWaits(t *testing.T) {
	t.Parallel()

	waiting := landedDesignRun(domain.RoleArchitect, piecesDesign, "")
	if !waiting.DesignPiecesWaiting() || len(waiting.DesignPieces()) != 2 {
		t.Fatalf("DesignPieces() = %q, want the two pieces waiting", waiting.DesignPieces())
	}
	notLanded := waiting
	notLanded.Integration = nil
	queued := waiting
	queued.Status = StatusFailed
	for name, state := range map[string]State{
		"not landed":           notLanded,
		"handed back":          queued,
		"another role's":       landedDesignRun(domain.RoleProductManager, piecesDesign, ""),
		"naming no pieces":     landedDesignRun(domain.RoleArchitect, "# A ruling\n\n## Why\n\n1. A reason.\n", ""),
		"repeating its pieces": landedDesignRun(domain.RoleArchitect, piecesDesign+"\nMore.\n", piecesDesign),
		"not a document run":   {RunID: "run-2", Status: StatusSucceeded, Integration: &Integration{}},
	} {
		if state.DesignPiecesWaiting() {
			t.Errorf("%s run waits on the Lead Product Manager, want it not to", name)
		}
	}

	at := time.Date(2026, 12, 4, 8, 30, 0, 0, time.UTC)
	marked, changed, err := ApplyUpdate(waiting, DesignPiecesWokenRecorded{At: at})
	if err != nil || !changed || marked.DesignPiecesWaiting() || !marked.DesignPiecesWoken.Equal(at) {
		t.Fatalf("ApplyUpdate() = %+v, %v, %v; want the run marked at the moment given", marked.DesignPiecesWoken, changed, err)
	}
	if _, changed, err := ApplyUpdate(marked, DesignPiecesWokenRecorded{At: at.Add(time.Hour)}); err != nil || changed {
		t.Fatalf("marking again = %v, %v; want nothing changed", changed, err)
	}
	if _, _, err := ApplyUpdate(notLanded, DesignPiecesWokenRecorded{At: at}); err == nil {
		t.Fatal("marking a run that landed no pieces succeeded, want it refused")
	}
}
