package config

import (
	"testing"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

func TestWhatTheSettingsAdmitUnasked(t *testing.T) {
	t.Parallel()
	exempt := domain.WorkItemClasses[0]
	for name, test := range map[string]struct {
		approvals           Approvals
		ordinary, exempted  bool
		someWorkOfSomeClass bool
	}{
		"nothing said":                {Approvals{}, false, false, false},
		"every item asked about":      {Approvals{WorkItems: domain.ApprovalHuman}, false, false, false},
		"one class exempt":            {Approvals{WorkItems: domain.ApprovalHuman, WorkItemExemptions: []domain.WorkItemClass{exempt}}, false, true, true},
		"admitted on the goal served": {Approvals{WorkItems: domain.ApprovalAutomatic}, true, true, true},
	} {
		if got := test.approvals.AdmitsUnasked(""); got != test.ordinary {
			t.Errorf("%s: work of no class admitted unasked = %v", name, got)
		}
		if got := test.approvals.AdmitsUnasked(exempt); got != test.exempted {
			t.Errorf("%s: %s work admitted unasked = %v", name, exempt, got)
		}
		if got := test.approvals.AdmitsSomeUnasked(); got != test.someWorkOfSomeClass {
			t.Errorf("%s: some work admitted unasked = %v", name, got)
		}
	}
}

func TestWhenBlockedRunsHoldIntake(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		limit, blocked int
		want           bool
	}{{0, 9, false}, {3, 0, false}, {3, 2, false}, {3, 3, true}, {3, 4, true}} {
		if got := BrakeReached(test.limit, test.blocked); got != test.want {
			t.Errorf("limit %d, %d blocked: held = %v", test.limit, test.blocked, got)
		}
	}
}

func TestABlankTeamBranchNamesNone(t *testing.T) {
	t.Parallel()
	if (Execution{UpstreamBranch: "  "}).NamesTeamBranch() || (Execution{UpstreamBranch: " main "}).TeamBranch() != "main" {
		t.Error("the team's branch is not read with the space round it taken off")
	}
}
