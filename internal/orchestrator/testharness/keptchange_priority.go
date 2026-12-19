package testharness

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/orchestrator"
)

// CarriedTask is the task the pass handed the carry-out for an item.
func (h *ScheduleHarness) CarriedTask(t *testing.T, workItemID string) orchestrator.CarryOutTask {
	t.Helper()
	h.Mu.Lock()
	defer h.Mu.Unlock()
	for _, task := range h.Carried {
		if task.WorkItemID == workItemID {
			return task
		}
	}
	t.Fatalf("carried = %#v, want a task for %s", h.Carried, workItemID)
	return orchestrator.CarryOutTask{}
}
