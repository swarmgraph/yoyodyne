package health

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// The health observation says what ends a run stopped for a restart from the
// same reading status does: `yoyo run` where the run's own blocker is all that
// stands on its item, and no `yoyo run` step where somebody else blocked it.
func TestTheHealthObservationNamesOnlyAStepTheHarnessAcceptsForARunStoppedForARestart(t *testing.T) {
	t.Parallel()
	observer, _ := whole(t)
	stopped := func(id, item, blocker string) runstate.State {
		state := run(id, item)
		state.Phase = runstate.PhaseReviewing
		state.Blocker = blocker
		state.RedeployStop = &runstate.RedeployStop{At: observedAt.Add(-3 * time.Hour), Phase: runstate.PhaseReviewing, BoundSeconds: 900, SessionID: "watch-before"}
		return state
	}
	observer.Sources.Runs = fakeRuns{
		states: []runstate.State{
			stopped("run-own", "yoyodyne-5wdx4", "The merge queue is switched on, and this approved change is held."),
			stopped("run-other", "yoyodyne-other", ""),
		},
		absent: map[string]bool{"run-own": true, "run-other": true},
	}
	observer.Sources.Tracker = trackerOf{"blocked": {
		{ID: "yoyodyne-5wdx4", Title: "Link the director guide", Status: "blocked"},
		{ID: "yoyodyne-other", Title: "Other work", Status: "blocked"},
	}}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)

	needs := map[string]string{}
	for _, anomaly := range observation.Anomalies {
		if strings.HasPrefix(anomaly.Key, "yoyodyne/run-own/") || strings.HasPrefix(anomaly.Key, "yoyodyne/run-other/") {
			needs[anomaly.Identity.Run] = anomaly.Needs
		}
	}
	if own := needs["run-own"]; !strings.Contains(own, "claims the item again") || !strings.Contains(own, "`yoyo run yoyodyne-5wdx4`") {
		t.Fatalf("needs for the run over its own blocker = %q, want the item claimed again and `yoyo run` named; anomalies %+v", own, observation.Anomalies)
	}
	other := needs["run-other"]
	if !strings.Contains(other, "not by this run's own blocker") || strings.Contains(other, "`yoyo run yoyodyne-other`") {
		t.Fatalf("needs for the run whose item somebody else blocked = %q, want no `yoyo run` step; anomalies %+v", other, observation.Anomalies)
	}
}
