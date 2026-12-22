// Package itemlive answers whether a work item's landed change is live, which
// is how a factory says a part is done (docs/designs/director.md, section 8).
//
// The answer is one of four: not landed, landed and not live, live, or the
// factory's live check failed. Which facts decide it is the factory's release
// setting: a live check it runs, a person's record, or landing alone.
package itemlive

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/checks"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// PersonStep is the name a person records the change live under, with
// `yoyo gate record live --for <item>`, for a factory whose release is a
// person's record.
const PersonStep = "live"

// KeptFor is how long an answer is given again rather than judged again.
const KeptFor = 5 * time.Minute

// Landing is the item's landed change on its target branch, and whether it
// has one.
type Landing struct {
	Commit string
	Branch string
}

// Facts is what an answer is judged from.
type Facts interface {
	// Landed is the item's own landed change, and whether it has one.
	Landed(ctx context.Context, workItemID string) (Landing, bool, error)
	// PersonRecorded is the act recording the item live, and whether a person
	// recorded one.
	PersonRecorded(workItemID string) (runstate.HumanAct, bool, error)
}

// LiveCheck runs the factory's live check against one commit.
type LiveCheck func(ctx context.Context, commit string) checks.LiveCheckResult

// Setting is the release setting as an answer is kept against: the way in
// force, with the command where there is one, so a changed command is judged
// afresh.
func Setting(release config.Release) string {
	way := release.InForce()
	if way != config.ReleaseLiveCheck {
		return way
	}
	return way + ": " + strings.Join(release.LiveCheck, " ")
}

// Judge answers for one item under release. An error is a fact that could not
// be read, which is no answer at all: a caller holding work behind the item
// keeps holding it.
func Judge(ctx context.Context, release config.Release, workItemID string, facts Facts, check LiveCheck, now time.Time) (runstate.LiveAnswer, error) {
	answer := runstate.LiveAnswer{WorkItemID: workItemID, JudgedAt: now.UTC()}
	landing, landed, err := facts.Landed(ctx, workItemID)
	if err != nil {
		return runstate.LiveAnswer{}, fmt.Errorf("whether %s has landed could not be read: %w", workItemID, err)
	}
	if !landed {
		answer.Answer = runstate.LiveNotLanded
		answer.Detail = "no change of this item's is on its target branch"
		return answer, nil
	}
	answer.Commit = landing.Commit
	switch release.InForce() {
	case config.ReleaseMerged:
		answer.Answer = runstate.LiveLive
		answer.Detail = fmt.Sprintf("this factory counts a change live once it lands, and it is on %s", landing.Branch)
	case config.ReleaseLiveCheck:
		if check == nil {
			return runstate.LiveAnswer{}, fmt.Errorf("no live check was wired to judge %s", workItemID)
		}
		result := check(ctx, landing.Commit)
		switch result.Outcome {
		case checks.LiveCheckLive:
			answer.Answer = runstate.LiveLive
			answer.Detail = "the live check says this commit, or a later one, is live"
		case checks.LiveCheckNotYet:
			answer.Answer = runstate.LiveLandedNotLive
			answer.Detail = "the live check says this commit is not live yet"
		default:
			answer.Answer = runstate.LiveCheckFailed
			answer.Detail = result.Detail
		}
	default:
		act, recorded, err := facts.PersonRecorded(workItemID)
		if err != nil {
			return runstate.LiveAnswer{}, fmt.Errorf("whether a person recorded %s live could not be read: %w", workItemID, err)
		}
		if recorded {
			answer.Answer = runstate.LiveLive
			answer.Detail = fmt.Sprintf("%s recorded it live at %s: %s", act.Person, act.RecordedAt.UTC().Format(time.RFC3339), act.Statement)
		} else {
			answer.Answer = runstate.LiveLandedNotLive
			answer.Detail = fmt.Sprintf("this factory needs a person to record the change live, and nobody has; once it is, record it with: yoyo gate record %s --for %s --did \"what you saw\"", PersonStep, workItemID)
		}
	}
	return answer, nil
}

// Words is an answer as a person reads it.
func Words(answer string) string {
	switch answer {
	case runstate.LiveNotLanded:
		return "not landed"
	case runstate.LiveLandedNotLive:
		return "landed and not live"
	case runstate.LiveLive:
		return "live"
	case runstate.LiveCheckFailed:
		return "the live check failed"
	}
	return answer
}
