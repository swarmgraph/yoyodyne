package testharness

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/publish"
)

// BlockedReply is GitHub's account of a candidate's pull request it reports as
// BLOCKED: the required build ended as build says (empty for still running),
// and the required race is still running.
func BlockedReply(build string) string {
	buildCheck := `{"__typename":"CheckRun","name":"build","status":"IN_PROGRESS","conclusion":null,"databaseId":5521,"isRequired":true}`
	if build != "" {
		buildCheck = `{"__typename":"CheckRun","name":"build","status":"COMPLETED","conclusion":"` + build + `","databaseId":5521,"isRequired":true}`
	}
	return `{"data":{"repository":{"pullRequest":{"mergeable":"MERGEABLE","mergeStateStatus":"BLOCKED","isDraft":false,"reviewDecision":null,"mergeQueueEntry":null,"commits":{"nodes":[{"commit":{"statusCheckRollup":{"contexts":{"nodes":[` +
		buildCheck + `,{"__typename":"CheckRun","name":"race","status":"IN_PROGRESS","conclusion":null,"databaseId":5522,"isRequired":true}]}}}}]}}}}}`
}

// BlockedFixture is a verified candidate GitHub reports as BLOCKED, whose
// account of the pull request is read as github answers it.
func BlockedFixture(t *testing.T, github *RecordedGitHub) (*PromotionFixture, *RecordingRepair) {
	t.Helper()
	f := NewDirectMergeFixture(t)
	f.Forge.MergeStatus = "BLOCKED"
	repair := &RecordingRepair{}
	f.Promoter.Repair = repair
	f.Promoter.Withdrawer = &WithdrawingForge{Forge: f.Forge.Forge}
	f.Promoter.Waits, f.Promoter.Readings = OnCandidate{F: f, Waits: publish.GitHub{Runner: github}}, f.Queue
	f.Verify()
	return f, repair
}
