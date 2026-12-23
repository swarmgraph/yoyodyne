package readmodel

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The summary's cost line is the figure `yoyo status --spend` prints for the
// same day, over real event logs: one terminal writing model_usage as the list
// the Claude Code adapter writes, one writing the provider's map, and one log
// with a line that truly cannot be read. The unreadable log is named behind the
// line and the calls that could be read in it are still counted; the list-form
// terminal is counted rather than read as nothing.
func TestTheSummaryCostLineAgreesWithTheSpendViewOverEveryModelUsageShape(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store, err := runstate.NewStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	streams, err := runstate.NewStreamStore(root, "yoyodyne")
	if err != nil {
		t.Fatal(err)
	}
	record := func(session string, cost float64, modelUsage any, broken bool) string {
		t.Helper()
		id, err := runstate.NewRunID()
		if err != nil {
			t.Fatal(err)
		}
		completed := noon.Add(-time.Hour)
		if err := store.Create(runstate.State{
			SchemaVersion: runstate.StateSchemaVersion, RunID: id, ProductID: "yoyodyne", RepositoryID: "yoyodyne",
			WorkItemID: "yoyodyne-ifd.1", Backend: "claude-code", Status: runstate.StatusSucceeded,
			StartedAt: noon.Add(-2 * time.Hour), UpdatedAt: completed, CompletedAt: &completed,
		}); err != nil {
			t.Fatal(err)
		}
		for sequence, event := range []struct {
			kind    execution.EventType
			payload map[string]any
		}{
			{execution.EventRunStarted, map[string]any{"session_id": session}},
			{execution.EventRunCompleted, map[string]any{"role": "developer", "session_id": session, "total_cost_usd": cost, "model_usage": modelUsage}},
		} {
			recorded, err := execution.NewEvent(id, uint64(sequence+1), completed, event.kind, "claude-code", event.payload)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.AppendEvent(recorded); err != nil {
				t.Fatal(err)
			}
		}
		if broken {
			log, err := os.OpenFile(filepath.Join(store.Root(), id+".events.jsonl"), os.O_APPEND|os.O_WRONLY, 0o600)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := log.WriteString(`{"type":"run.completed","payload":{"total_cost_usd":` + "\n"); err != nil {
				t.Fatal(err)
			}
			if err := log.Close(); err != nil {
				t.Fatal(err)
			}
		}
		return id
	}
	record("session-list", 3.5, []map[string]any{{"model": "claude-opus-4", "cost_usd": 3.5, "input_tokens": 10}}, false)
	record("session-map", 1.25, map[string]any{"claude-opus-4": map[string]any{"costUSD": 1.25}}, false)
	unreadable := record("session-broken", 0.5, []map[string]any{{"model": "claude-haiku-4", "cost_usd": 0.5}}, true)

	// What `yoyo status --spend 1` adds up for today.
	view, err := streams.Spend(runstate.SpendQuery{Days: 1, Now: noon})
	if err != nil {
		t.Fatal(err)
	}
	totals := view.Totals()
	if totals.Calls != 3 || fmt.Sprintf("%.2f", totals.CostUSD) != "5.25" || !view.Floor() {
		t.Fatalf("the spend view prices $%.2f from %d calls (floor %t), want $5.25 from 3 with the broken log a floor", totals.CostUSD, totals.Calls, view.Floor())
	}

	reading := ReadSpend(context.Background(), SpendSources{Ledger: streams, Now: func() time.Time { return noon }})
	cost := Summarize(SummaryInputs{Spend: &reading, Period: SummaryToday, Now: noon}).Cost
	want := fmt.Sprintf("at least $%.2f across %d provider calls, because 1 event log could not be read in full", totals.CostUSD, totals.Calls)
	if cost.Unread || cost.Says != want {
		t.Fatalf("the cost line says %q, want the spend view's figure: %q", cost.Says, want)
	}
	detail := strings.Join(cost.Detail, "\n")
	if !strings.Contains(detail, unreadable) || !strings.Contains(detail, "1 event log holds a line") {
		t.Fatalf("the detail behind the line does not name the unreadable log %s:\n%s", unreadable, detail)
	}
}
