package cli

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/chat"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/runrecover"
)

// answeringRecoverer gives every recovery decision the one outcome.
type answeringRecoverer struct{ outcome runrecover.Outcome }

func (r answeringRecoverer) RecoverFor(_ context.Context, _ runrecover.Requester, request runrecover.Request) runrecover.Result {
	return runrecover.Result{Request: request.ID, Run: request.Run, Action: request.Action, Outcome: r.outcome, Says: "as asked"}
}

// A pass whose only act is a recovery decision on a run did something: the next
// pass is told of it, and starts at once after a quick start too. A decision
// that was refused did nothing, so the usual wait applies again. The decision
// counts whether the pass's own turn made it or the reply to the request for
// its missing report did.
func TestAPassWhoseOnlyActIsARecoveryCarriedSomethingOut(t *testing.T) {
	t.Parallel()
	const recovery = "```yoyodyne-recover\n" + `{"requests":[{"request":"dm-1","run":"run-1a2b3c4d","observation":"health-20261016T163000Z-0a1b2c3d","expect_status":"running","expect_phase":"developing","action":"wait","reason":"a dependency was added while the developer worked","wait":{"on":"dependencies"}}]}` + "\n```"
	for name, test := range map[string]struct {
		outcome runrecover.Outcome
		second  []string
	}{
		"applied":                       {runrecover.Applied, []string{recovery, moreToDo}},
		"applied when asked for report": {runrecover.Applied, []string{"No block.", recovery, moreToDo}},
		"refused":                       {runrecover.Refused, []string{recovery, moreToDo}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			replies := append([]string{moreToDo}, test.second...)
			p := newReportRecoveryPassWithOptions(t, func(options *chat.Options) {
				options.RunRecoverer = answeringRecoverer{test.outcome}
			}, append(replies, recoveredReport)...)
			task := p.trigger.Tasks["architect-pass"]
			task.Role = domain.RoleDevelopmentManager
			p.trigger.Tasks["architect-pass"] = task

			p.fire(t)
			p.clock.at = p.clock.at.Add(-59 * time.Minute)
			if second := p.fire(t); second.QuickStart == nil {
				t.Fatalf("second pass = %+v, want it started without the usual wait", second)
			}
			p.clock.at = p.clock.at.Add(-59 * time.Minute)
			applied := test.outcome == runrecover.Applied
			if !applied {
				if fired, err := p.trigger.Fire(context.Background()); err != nil || len(fired.Fired) != 0 {
					t.Fatalf("Fire() = %+v, %v; want the usual wait after a quick pass that did nothing", fired, err)
				}
				return
			}
			if third := p.fire(t); third.QuickStart == nil || third.QuickStart.InARow != 2 {
				t.Fatalf("third pass = %+v, want the second quick start in a row", third)
			}
			opening := p.backend.requests[len(p.backend.requests)-1].Prompt
			if !strings.Contains(opening, `- recovery decision "wait" on run run-1a2b3c4d`) || strings.Contains(opening, "Nothing was recorded as carried out for it.") {
				t.Fatalf("the next pass does not open with the recovery:\n%s", opening)
			}
		})
	}
}
