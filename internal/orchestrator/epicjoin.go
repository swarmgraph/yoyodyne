package orchestrator

import (
	"context"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// ScheduleEpicJoins makes the round over the pieces that may join an epic the
// operator named (internal/epicjoin). Neither Owed nor Judge calls a provider for a
// piece. Judge does what is owed and answers what it cost.
type ScheduleEpicJoins interface {
	Owed(ctx context.Context) (bool, error)
	Judge(ctx context.Context) (float64, error)
}

// epicJoinsTask names the round, and is the conversation it holds: it belongs to
// none, so it keeps no role's pass waiting.
const epicJoinsTask = "the round over the pieces that may join a named epic"

// judgeEpicPieces does what is owed about the pieces, beside the pull, one round at
// a time. It stops nothing: what could not be done is said and tried again.
func (s Scheduler) judgeEpicPieces(ctx context.Context, schedule *Schedule, pull Pull, firings *recurringFirings, starting bool) {
	if pull.EpicJoins == nil || firings == nil || !starting || firings.taking(epicJoinsTask) {
		return
	}
	owed, err := pull.EpicJoins.Owed(ctx)
	schedule.epicJoined(err)
	if err != nil || !owed {
		return
	}
	firings.launchTurn(StartedFiring{Task: epicJoinsTask, Role: domain.RoleReviewer, Conversation: epicJoinsTask},
		func(ctx context.Context) func(*Schedule) {
			cost, err := pull.EpicJoins.Judge(ctx)
			return func(schedule *Schedule) {
				schedule.SpentUSD += cost
				schedule.epicJoined(err)
			}
		}, s.now)
}

func (s *Schedule) epicJoined(err error) {
	s.EpicJoinProblem = ""
	if err != nil {
		s.EpicJoinProblem = fmt.Sprintf("what is owed about the pieces of a named epic could not be done, so a piece may not have started: %v", err)
	}
}
