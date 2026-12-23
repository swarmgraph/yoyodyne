package supervise

// Where a product's move onto its newest installed build stands, as
// `yoyo update` answers it.
//
// A product moves onto a new build by itself: the supervisor reads the binary
// on disk at every look, moves the dashboard and the Slack process onto it,
// waits for the scheduler to wind down and move itself, and re-executes into
// it once nothing holds it back (deploy.go, internal/maintain). So asking a
// product to take up its newest build needs nothing new inside it, and
// `yoyo update` records nothing and signals nothing: it reads the
// supervisor's record and the binary on disk and says how far the move it is
// already making has got. That is the command a person, or the director's
// `yoyo director update`, types to ask (docs/designs/director.md, section 5).

import (
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// MoveState is where a product's move onto its newest installed build stands.
type MoveState string

const (
	// MoveOnNewest is a product whose supervisor and every part that says
	// which build it runs are on the newest installed build.
	MoveOnNewest MoveState = "on_newest"
	// MoveUnderway is a product still moving: something named in Waiting is
	// winding down or being restarted, and it moves on by itself.
	MoveUnderway MoveState = "moving"
	// MoveRefused is a product that does not move while a release is being
	// cut. It moves once the cut has finished, which Says names.
	MoveRefused MoveState = "refused"
	// MoveCannot is a product nothing moves: it is not running, or which
	// build it runs or has installed cannot be told.
	MoveCannot MoveState = "cannot_move"
)

// UnreadAfter is how long a binary written over the supervisor's may go
// unread before it is taken not to be the one the supervisor watches. The
// supervisor reads its binary every DefaultPoll, so a binary written longer
// ago than this that its record does not name is another file, such as a
// `yoyo` on the PATH that is not the one the product runs from.
const UnreadAfter = time.Minute

// Update is `yoyo update`'s answer.
type Update struct {
	Product domain.ProductID `json:"product"`
	State   MoveState        `json:"state"`
	// Says is the whole answer in one sentence.
	Says string `json:"says"`
	// Newest is the build installed on disk, which the product moves onto,
	// and Supervisor the build the supervisor runs.
	Newest     string `json:"newest,omitempty"`
	Supervisor string `json:"supervisor_build,omitempty"`
	// Waiting is what the move still waits on, one entry per part.
	Waiting []string `json:"waiting,omitempty"`
	// Notes are parts the move cannot be read for, which hold nothing back.
	Notes []string `json:"notes,omitempty"`
}

// UpdateStanding judges where the move stands from the supervisor's record and
// whether its lease is held. Unread is the build of a binary written over the
// supervisor's in the last few seconds, which the supervisor has not read yet
// (UnreadAfter), and empty otherwise: the newest build is then the one the
// supervisor last read from disk.
func UpdateStanding(product domain.ProductID, recorded runstate.Supervision, found, running bool, unread string) Update {
	update := Update{Product: product}
	if !running {
		update.State = MoveCannot
		update.Says = "the product is not running, so nothing moves it onto a new build; `yoyo start` starts it, on the newest build installed"
		return update
	}
	if !found {
		update.State = MoveUnderway
		update.Says = "the supervisor is running and has not recorded where it stands yet; it does at its first look, within seconds"
		return update
	}
	update.Supervisor, update.Newest = recorded.Build, recorded.Deployed
	if unread != "" {
		update.Newest = unread
	}
	switch {
	case update.Newest == "":
		update.State = MoveCannot
		update.Says = "which build the binary on disk is could not be read, so nothing is taken up"
		return update
	case recorded.Build == "":
		update.State = MoveCannot
		update.Says = "the supervisor's own build carries no revision, so whether it is behind the binary on disk cannot be told"
		return update
	}
	if recorded.Deployed != update.Newest {
		update.Waiting = append(update.Waiting, fmt.Sprintf("the binary on disk is build %s, which the supervisor has not read yet; it reads it within seconds", short(update.Newest)))
	} else if recorded.Build != update.Newest {
		wait := recorded.TakeUpWait
		if wait == "" {
			wait = "at its next look"
		}
		if strings.HasPrefix(wait, runstate.TakeUpWaitRelease) {
			update.State = MoveRefused
			update.Says = fmt.Sprintf("not moving while a release is being cut: the supervisor is on build %s and moves onto %s %s",
				short(recorded.Build), short(update.Newest), wait)
			return update
		}
		update.Waiting = append(update.Waiting, fmt.Sprintf("the supervisor is on build %s and moves onto it %s", short(recorded.Build), wait))
	}
	for _, child := range recorded.Children {
		switch child.State {
		case runstate.ChildDegraded:
			update.Notes = append(update.Notes, fmt.Sprintf("the %s is left down (%s); it starts on the newest build when it is started again", child.Service, child.Reason))
			continue
		case runstate.ChildRunning, runstate.ChildDown:
		default:
			continue
		}
		switch {
		case child.RestartingInto != "":
			update.Waiting = append(update.Waiting, fmt.Sprintf("the %s is being moved onto build %s%s", child.Service, short(child.RestartingInto), clause(child.Redeploy)))
		case child.Build != "" && child.Build != update.Newest:
			update.Waiting = append(update.Waiting, fmt.Sprintf("the %s is on build %s%s", child.Service, short(child.Build), clause(firstOf(child.MoveHeld, child.Redeploy))))
		case child.Build == "" && child.State == runstate.ChildRunning:
			update.Notes = append(update.Notes, fmt.Sprintf("the %s has not said which build it runs", child.Service))
		}
	}
	if len(update.Waiting) == 0 {
		update.State = MoveOnNewest
		update.Says = fmt.Sprintf("every part is on the newest installed build %s", short(update.Newest))
		return update
	}
	update.State = MoveUnderway
	update.Says = fmt.Sprintf("moving onto build %s: %s", short(update.Newest), strings.Join(update.Waiting, "; "))
	return update
}

func clause(text string) string {
	if text == "" {
		return ""
	}
	return ": " + text
}

func firstOf(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
