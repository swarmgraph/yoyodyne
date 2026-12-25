package health

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/readmodel"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// fakeSessions is a watch log whose lines a test sets.
type fakeSessions struct {
	transitions []runstate.WatchTransition
	err         error
}

func (f fakeSessions) List() ([]runstate.WatchTransition, error) { return f.transitions, f.err }

// The health check says how long each move onto a new build today held new
// work back, counted from when its restart began rather than from when the
// build was found, and the day's total against the thirty minutes a day may
// spend on them. The moves are read at noon in this machine's own zone, so the
// day is the same day wherever the test runs.
func TestTheHealthCheckShowsEachMovesHeldTimeAndTheDaysTotal(t *testing.T) {
	t.Parallel()

	noon := time.Date(2026, 10, 16, 12, 0, 0, 0, time.Local)
	at := func(minutes int) time.Time { return noon.Add(time.Duration(minutes) * time.Minute) }
	observer, _ := whole(t)
	observer.Now = func() time.Time { return noon }
	observer.Sources.Sessions = fakeSessions{transitions: []runstate.WatchTransition{
		{SessionID: "watch-a", State: runstate.WatchWatching, At: at(-120), Build: "aaa"},
		// Found the build at 10:30, waited for a queue check while new work
		// still started, and began holding work at 10:52.
		{SessionID: "watch-a", State: runstate.WatchStopped, At: at(-67), Build: "aaa", Restarting: true,
			Draining: &runstate.WatchDrain{Since: at(-90), BoundSeconds: 900, Until: at(-75), BoundReached: true, PausedSince: at(-68), PausedBy: runstate.DrainHoldRunStopped}},
		{SessionID: "watch-b", State: runstate.WatchWatching, At: at(-64), Build: "bbb"},
	}}

	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	moves := observation.BuildMoves
	if moves == nil || len(moves.Moves) != 1 {
		t.Fatalf("build moves = %+v, want the one move today", moves)
	}
	if moves.TotalMinutes != 4 || moves.LimitMinutes != 30 || moves.Moves[0].Minutes != 4 {
		t.Fatalf("build moves = %+v, want 4 minutes held of the 30 a day may spend", moves)
	}
	if !strings.Contains(moves.Says, "held new work back for 4 minutes in all today, within the 30 minutes") {
		t.Fatalf("says %q", moves.Says)
	}
	if !strings.Contains(moves.Moves[0].Says, "held new work back for 4 minutes, from "+at(-68).Format("15:04 MST")) {
		t.Fatalf("move says %q", moves.Moves[0].Says)
	}
	if moves.Moves[0].HeldBy != runstate.DrainHoldRunStopped || !strings.Contains(moves.Moves[0].Says, "its hold began at "+at(-68).Format("15:04 MST")+", when a run was stopped for the restart") {
		t.Fatalf("move = %+v, want its line to say a stopped run began its hold at %s", moves.Moves[0], at(-68).Format("15:04 MST"))
	}
	if !observation.Complete {
		t.Fatalf("observation = %+v, want it read whole", observation.Failures)
	}
}

// A watch log that cannot be read is a source not read whole, so the day is
// never shown as one with no moves.
func TestTheHealthCheckSaysWhenTheWatchLogCannotBeRead(t *testing.T) {
	t.Parallel()

	observer, _ := whole(t)
	observer.Sources.Sessions = fakeSessions{err: errors.New("disk gone")}
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if observation.BuildMoves != nil || observation.Complete {
		t.Fatalf("observation = %+v, want the moves left out and the reading not whole", observation)
	}
	if !strings.Contains(strings.Join(observation.Failures, "\n"), "disk gone") {
		t.Fatalf("failures = %v, want the watch log's failure said", observation.Failures)
	}
}

// The health check carries whether each management role is unavailable as the
// shared reading decided it, says it read that, and masks what each answer
// says.
func TestTheHealthCheckSaysWhetherEachManagementRoleIsUnavailable(t *testing.T) {
	t.Parallel()
	observer, _ := whole(t)
	observer.RedactValues = []string{"hunter2"}
	since := time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)
	roles := []readmodel.RoleAvailability{
		{Role: domain.RoleDevelopmentManager, Unavailable: true, Since: since, Reason: readmodel.UnavailablePassesFailing,
			Because: []readmodel.UnavailableBecause{{Reason: readmodel.UnavailablePassesFailing, Since: since, Says: "its last 3 passes failed: hunter2"}},
			Says:    "the development manager has been unavailable since then: hunter2"},
		{Role: domain.RoleArchitect, Says: "the architect is available"},
	}
	standing := observer.Standing(context.Background())
	standing.RoleAvailability = roles
	observer = withStanding(observer, standing)
	observation := observer.Observe(context.Background(), Caller{Role: domain.RoleDevelopmentManager}, nil)
	if len(observation.Roles) != 2 || !observation.Roles[0].Unavailable || observation.Roles[0].Reason != readmodel.UnavailablePassesFailing || observation.Roles[1].Unavailable {
		t.Fatalf("roles = %+v", observation.Roles)
	}
	if strings.Contains(observation.Roles[0].Says, "hunter2") || strings.Contains(observation.Roles[0].Because[0].Says, "hunter2") {
		t.Fatalf("roles were not masked: %+v", observation.Roles[0])
	}
	if !strings.Contains(roles[0].Says, "hunter2") {
		t.Fatal("masking the observation rewrote the standing it was read from")
	}
	found := false
	for _, source := range observation.Sources {
		found = found || (source.Name == SourceRoles && source.Complete)
	}
	if !found || !observation.Complete {
		t.Fatalf("sources = %+v, want the roles read whole", observation.Sources)
	}
}
