package testharness

import (
	"context"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/beads"
)

func (h *ScheduleHarness) RecordSchedulingWait(_ context.Context, id, class, reason string, at time.Time) (beads.WorkItem, error) {
	h.Mu.Lock()
	written := h.OnSchedulingWait
	h.Mu.Unlock()
	if written != nil {
		defer written(h)
	}
	h.Mu.Lock()
	defer h.Mu.Unlock()
	for i := range h.Items {
		if h.Items[i].ID == id {
			h.Items[i].SchedulingWait, _ = beads.NextSchedulingWait(h.Items[i].SchedulingWait, class, reason, at)
			return h.Items[i], nil
		}
	}
	return beads.WorkItem{}, nil
}
