package runstate

import (
	"slices"
	"strings"
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// The one closed list of what a role's decision about a run is recorded as is
// the twelve triage words and run.recover's continue and finish-merge, and the
// triage words themselves are left as they are
// (docs/designs/stopped-runs-decisions.md, section 3, point 3).
func TestTheStopDecisionVocabularyIsTheTwelveTriageWordsAndTheTwoRecoveryActions(t *testing.T) {
	t.Parallel()
	triageWords := TriageDecisionVocabulary()
	if len(triageWords) != 12 || slices.Contains(triageWords, StopDecisionContinue) || slices.Contains(triageWords, StopDecisionFinishMerge) {
		t.Fatalf("TriageDecisionVocabulary() = %v, want the twelve triage words alone", triageWords)
	}
	words := StopDecisionVocabulary()
	if len(words) != 14 || !slices.Equal(words[:12], triageWords) || words[12] != "continue" || words[13] != "finish-merge" {
		t.Fatalf("StopDecisionVocabulary() = %v, want the twelve triage words, then continue and finish-merge", words)
	}
	for _, decision := range stopDecisions {
		if !slices.Contains(words, decision) {
			t.Errorf("%q answers a stop and is not on the closed list", decision)
		}
	}
}

// The recording function refuses any action off the closed list, and the
// triage record takes continue and finish-merge only as a decision bound to a
// stop, which goes onto the run's own record.
func TestRecordingRefusesAnActionOffTheClosedList(t *testing.T) {
	t.Parallel()
	store, err := NewStore(t.TempDir(), domain.ProductID("yoyodyne"))
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	for _, word := range []string{"resume", "finish the merge", "settled"} {
		_, err := store.CheckStopDecision(StopDecisionRequest{RunID: "run-1a2b3c4d5e6f708192a3b4c5d6e7f809", Decision: word, Decider: StopDecider{Role: domain.RoleDevelopmentManager}})
		if err == nil || !strings.Contains(err.Error(), "answers no stop") {
			t.Errorf("CheckStopDecision(%q) error = %v, want it refused as answering no stop", word, err)
		}
	}
	unbound := TriageDecision{Decision: StopDecisionFinishMerge, RunID: "run-1a2b3c4d5e6f708192a3b4c5d6e7f809", Reason: "finish it", DecidedBy: "Development manager", Conversation: "chat-dm", DecidedAt: approvedStoppedState(t).UpdatedAt}
	if err := unbound.Validate(); err == nil || !strings.Contains(err.Error(), "run.recover action") {
		t.Fatalf("Validate() of a finish-merge bound to no stop = %v, want it refused", err)
	}
	unbound.Answer = &StopAnswer{}
	if err := unbound.Validate(); err != nil {
		t.Fatalf("Validate() of a finish-merge bound to a stop = %v, want it valid", err)
	}
}

// A finish is accepted only for a stop whose change is approved and stopped
// short of its promotion, or whose merge the forge accepted and then dropped;
// a continue only for a run still in flight. The entry the triage decision
// reads offers neither, because the triage decision does not carry them.
func TestFinishAndContinueAreAcceptedOnlyWhereTheyApply(t *testing.T) {
	t.Parallel()
	approved := approvedStoppedState(t)
	accepted, refused := DecisionsAccepted(approved)
	if !slices.Contains(accepted, StopDecisionFinishMerge) {
		t.Fatalf("an approved change stopped short of its promotion accepts %v (refused %v), want finish-merge among them", accepted, refused)
	}
	if why := refused[StopDecisionContinue]; !strings.Contains(why, "only a run still in flight is continued") {
		t.Fatalf("continue on a run that has ended is refused for %q, want it refused as ended", why)
	}

	checks := approved
	checks.Phase, checks.IntegrationStop, checks.ReviewDecision = PhaseChecking, nil, ""
	if accepted, refused := DecisionsAccepted(checks); slices.Contains(accepted, StopDecisionFinishMerge) || !strings.Contains(refused[StopDecisionFinishMerge], "no merge to finish") {
		t.Fatalf("a run that stopped at its checks accepts %v and refuses finish-merge for %q, want finish-merge refused", accepted, refused[StopDecisionFinishMerge])
	}

	inFlight := approved
	inFlight.Status = StatusRunning
	if accepted, _ := DecisionsAccepted(inFlight); !slices.Contains(accepted, StopDecisionContinue) || slices.Contains(accepted, StopDecisionFinishMerge) {
		t.Fatalf("a run still in flight accepts %v, want continue and not finish-merge", accepted)
	}
}
