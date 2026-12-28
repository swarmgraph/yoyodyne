package runrecover

// The wait an unknown result leaves on a run.
//
// Step 4 of docs/designs/stopped-runs-design.md (section 7, "Three results"):
// unknown means the write could not be read back, and the run then carries a
// wait that keeps its stop listed, owned by the development manager, whose
// check is that the run has been reloaded and what it holds established;
// nothing acts on the run until then. The wait is a follow-up, kept in the
// follow-up store, with the check the closed list names for it
// (followup.CheckRunReloaded). The check runner ends it once the run's record
// reads again (RunReloaded), and the next carry-out of the decision then
// settles what the record holds before it does anything else.
//
// Only the harness's carrying of a decision leaves it. A request a
// conversation sends whose write could not be read back is settled by the next
// request on that run instead (rule 5 of the recovery tool part), so a wait
// that held every request back would hold back the one that settles it.

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/followup"
	"github.com/mason-bryant/yoyodyne/internal/followup/checkrun"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// UnknownWaits is where the wait an unknown result leaves is kept. It is
// satisfied by *runstate.FollowUpStore.
type UnknownWaits interface {
	Add(followup.FollowUp) (followup.FollowUp, error)
	List() ([]followup.FollowUp, error)
}

// The wait's two deadlines: back to the development manager, then to her
// manager. The check runner looks at the run every few minutes, so a wait
// still open after half an hour is one whose run will not read.
const (
	unknownWaitBackToOwnerAfter = 30 * time.Minute
	unknownWaitToManagerAfter   = 4 * time.Hour
)

// UnknownWait is the wait an unknown result leaves on the run: a follow-up
// about the run and its latest stop, keeping that stop on the development
// manager's list, owned by her, whose check is the run read again.
func UnknownWait(state runstate.State, now time.Time) followup.FollowUp {
	about := []followup.Subject{{Kind: followup.SubjectRun, ID: state.RunID}}
	if item := state.WorkItemID; item != "" {
		about = append(about, followup.Subject{Kind: followup.SubjectWorkItem, ID: item})
	}
	keeps := false
	if stop, found := state.LatestStop(); found {
		about = append(about, followup.Subject{Kind: followup.SubjectStop, ID: state.RunID + "@" + strconv.Itoa(stop.Attempt)})
		keeps = true
	}
	return followup.FollowUp{
		SchemaVersion:   followup.SchemaVersion,
		Waits:           ownership.MoverDevelopmentManager,
		Owner:           ownership.MoverDevelopmentManager,
		About:           about,
		KeepsStopListed: keeps,
		Check:           followup.Check{Name: followup.CheckRunReloaded, Arguments: map[string]string{followup.ArgRun: state.RunID}},
		BackToOwnerAt:   now.Add(unknownWaitBackToOwnerAfter),
		ToManagerAt:     now.Add(unknownWaitToManagerAfter),
		Origin:          followup.Origin{Kind: followup.OriginHarness},
		CreatedAt:       now,
		State:           followup.StateOpen,
	}
}

// openUnknownWait is the open wait an earlier unknown result left on the run,
// where one stands. A store that cannot be listed is read as holding one, with
// the reason, because acting on a run whose last result is unknown is what the
// wait exists to stop.
func (r Recoverer) openUnknownWait(runID string) (string, bool) {
	if r.Waits == nil {
		return "", false
	}
	kept, err := r.Waits.List()
	if err != nil {
		return fmt.Sprintf("the follow-ups could not be read to see whether an earlier result on run %s is still unknown (%v)", runID, err), true
	}
	for _, standing := range kept {
		if standing.State == followup.StateOpen && standing.Check.Name == followup.CheckRunReloaded &&
			standing.Check.Arguments[followup.ArgRun] == runID {
			return fmt.Sprintf("follow-up %s, left when an earlier result on run %s was unknown, is still open until the run's record is read again", standing.ID, runID), true
		}
	}
	return "", false
}

// leaveUnknownWait writes the wait an unknown result leaves, and says what was
// left or what could not be.
func (r Recoverer) leaveUnknownWait(state runstate.State) string {
	if r.Waits == nil {
		return "nothing is wired to keep the wait an unknown result leaves, so nothing holds the decision back once the run reads again"
	}
	if says, open := r.openUnknownWait(state.RunID); open {
		return says
	}
	left, err := r.Waits.Add(UnknownWait(state, r.now()))
	if err != nil {
		return fmt.Sprintf("the wait an unknown result leaves could not be written (%v), so the next carry-out settles the run from its records", err)
	}
	return fmt.Sprintf("follow-up %s now waits, owned by the development manager and keeping the stop on her list, until the run's record is read again; nothing acts on the run before then", left.ID)
}

// RunReloaded runs the check an unknown result's wait carries: the run's
// record read again, and what it holds said. It passes once the record reads.
type RunReloaded struct {
	Runs interface {
		Load(runID string) (runstate.State, error)
	}
}

// Evaluate reads the run the follow-up's check names.
func (c RunReloaded) Evaluate(_ context.Context, standing followup.FollowUp) checkrun.Finding {
	runID := standing.Check.Arguments[followup.ArgRun]
	if c.Runs == nil {
		return checkrun.Finding{CouldNotRun: "no run store is wired to read the run again"}
	}
	state, err := c.Runs.Load(runID)
	if err != nil {
		return checkrun.Finding{Detail: fmt.Sprintf("run %s's record still does not read: %v", runID, err)}
	}
	carrying := 0
	for _, request := range state.RecoveryRequests {
		if request.Outcome == runstate.RecoveryCarrying {
			carrying++
		}
	}
	return checkrun.Finding{Passed: true, Detail: fmt.Sprintf("run %s reads again: %s at its %s step, with %d carried decision(s) recorded and not yet settled, which the next carry-out settles from the run's records",
		runID, state.Status, state.Phase, carrying)}
}
