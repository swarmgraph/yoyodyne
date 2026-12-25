package orchestrator

import (
	"strings"
	"testing"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/publish"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
)

// blockedReply is GitHub's account of a candidate's pull request it reports as
// BLOCKED: the required build ended as build says (empty for still running),
// and the required race is still running.
func blockedReply(build string) string {
	buildCheck := `{"__typename":"CheckRun","name":"build","status":"IN_PROGRESS","conclusion":null,"databaseId":5521,"isRequired":true}`
	if build != "" {
		buildCheck = `{"__typename":"CheckRun","name":"build","status":"COMPLETED","conclusion":"` + build + `","databaseId":5521,"isRequired":true}`
	}
	return `{"data":{"repository":{"pullRequest":{"mergeable":"MERGEABLE","mergeStateStatus":"BLOCKED","isDraft":false,"reviewDecision":null,"mergeQueueEntry":null,"commits":{"nodes":[{"commit":{"statusCheckRollup":{"contexts":{"nodes":[` +
		buildCheck + `,{"__typename":"CheckRun","name":"race","status":"IN_PROGRESS","conclusion":null,"databaseId":5522,"isRequired":true}]}}}}]}}}}}`
}

// blockedFixture is a verified candidate GitHub reports as BLOCKED, whose
// account of the pull request is read as github answers it.
func blockedFixture(t *testing.T, github *recordedGitHub) (*promotionFixture, *recordingRepair) {
	t.Helper()
	f := newDirectMergeFixture(t)
	f.forge.MergeStatus = "BLOCKED"
	repair := &recordingRepair{}
	f.promoter.Repair = repair
	f.promoter.Withdrawer = &withdrawingForge{forge: f.forge.Forge}
	f.promoter.Waits, f.promoter.Readings = onCandidate{f: f, waits: publish.GitHub{Runner: github}}, f.queue
	f.verify()
	return f, repair
}

// A candidate GitHub reports as blocked because a required check failed,
// while another still runs, has the failed check named on the entry at every
// pass. Past triage.stuck_merge_age it is withdrawn, with no merge asked for,
// and handed back naming that check, for the development manager to decide on
// because the failure may be the change's own.
func TestABlockedCandidateWithAFailedCheckNamesItAndIsWithdrawnPastTheLimit(t *testing.T) {
	t.Parallel()

	f, repair := blockedFixture(t, &recordedGitHub{reply: blockedReply("FAILURE")})

	pass := f.passAt(30 * time.Minute)
	if pass.Outcome != runstate.MergeQueuePassWaiting || !strings.Contains(pass.Says, `the required check "build" ended`) {
		t.Fatalf("Pass() = %#v, want it waiting and naming the failed build", pass)
	}
	if reading := f.forgeReading(); len(reading.FailedChecks) != 1 || reading.FailedChecks[0] != "build" || len(reading.PendingChecks) != 1 {
		t.Fatalf("reading = %#v, want the failed build named on the entry beside the race still running", reading)
	}

	pass = f.passAt(90 * time.Minute)
	if pass.Outcome != runstate.MergeQueuePassHandedBack || repair.count() != 1 {
		t.Fatalf("Pass() = %#v, handed back %d; want the candidate withdrawn past the limit", pass, repair.count())
	}
	if len(f.forge.MergeRequests()) != 0 {
		t.Fatalf("merges = %#v, want none asked for", f.forge.MergeRequests())
	}
	handback := f.landing().Handback
	if handback == nil || handback.Mover != ownership.MoverDevelopmentManager {
		t.Fatalf("hand-back = %#v, want it the development manager's to decide on", handback)
	}
	for _, want := range []string{withdrawnUnaskedLead, "longer than the 1 hour a merge may wait (triage.stuck_merge_age)", `the required check "build" ended`} {
		if !strings.Contains(handback.Reason, want) {
			t.Errorf("hand-back does not say %q:\n%s", want, handback.Reason)
		}
	}
}
