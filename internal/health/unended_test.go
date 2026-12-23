package health

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

type unendedRuns struct {
	fakeRuns
	unended []runstate.UnendedDecision
	err     error
}

func (u unendedRuns) UnendedDecisions(time.Time) ([]runstate.UnendedDecision, error) {
	return u.unended, u.err
}

// A decision the harness skipped without carrying it out, refusing it or
// leaving a wait is reported by the next observation, as a condition the
// development manager acts on, named by its run and when it was decided.
func TestADecisionSkippedWithoutAnEndingIsReported(t *testing.T) {
	t.Parallel()
	observer, _ := whole(t)
	decidedAt := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	observer.Sources.Runs = unendedRuns{unended: []runstate.UnendedDecision{{
		RunID: "run-skipped", WorkItemID: "yoyodyne-skipped", Decision: runstate.TriageDecisionRerun, DecidedAt: decidedAt,
	}}}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	var found *Anomaly
	for index := range observation.Anomalies {
		if observation.Anomalies[index].Classification == ClassUnendedDecision {
			found = &observation.Anomalies[index]
		}
	}
	if found == nil || found.Identity.Run != "run-skipped" || !found.Actionable || found.Owner != ownership.MoverDevelopmentManager ||
		!strings.Contains(found.Says, "has not been carried out, refused or left waiting") ||
		!strings.Contains(found.Identity.Condition, "decision-never-ended:") {
		t.Fatalf("skipped decision = %+v, want it reported for the development manager", found)
	}
	if !observation.Complete {
		t.Fatalf("observation = %+v, want every source read whole", observation.Sources)
	}
}

// Where the decisions could not all be read, the observation says so and is
// never a healthy one.
func TestUnreadableDecisionsMakeTheObservationPartial(t *testing.T) {
	t.Parallel()
	observer, _ := whole(t)
	observer.Sources.Runs = unendedRuns{err: errors.New("the triage record of yoyodyne-x could not be read")}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if observation.Complete || !strings.Contains(strings.Join(observation.Failures, "; "), SourceUnended) {
		t.Fatalf("observation failures = %v, want the decisions named as not read whole", observation.Failures)
	}
}
