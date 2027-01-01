package handoffs

import (
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/artifact"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// Condition is when a handoff that depends on settings can happen. Holds asks
// the function the running code asks and never reads a setting itself, so the
// two cannot come to answer differently.
type Condition struct {
	// Settings are the keys of the configuration it reads.
	Settings []string
	Holds    func(config.Config) bool
}

var landingSettings = []string{"approvals.integration", "approvals.publishing", "execution.merge_queue"}

func lands(ways ...config.ChangeLanding) *Condition {
	return &Condition{Settings: landingSettings, Holds: func(c config.Config) bool {
		return slices.Contains(ways, c.ChangeLands(false))
	}}
}

var (
	harnessLands   = lands(config.HarnessLands)
	queueLands     = lands(config.MergeQueueLands)
	byHarness      = lands(config.HarnessLands, config.MergeQueueLands)
	byPerson       = lands(config.PersonMergesPullRequest, config.PersonMergesBranch)
	personMergesPR = lands(config.PersonMergesPullRequest)
	personMerges   = lands(config.PersonMergesBranch)

	harnessLandsPR = &Condition{Settings: landingSettings, Holds: func(c config.Config) bool {
		return harnessLands.Holds(c) && c.OpensPullRequests(false)
	}}

	teamNamed = &Condition{Settings: []string{"execution.upstream_branch"}, Holds: func(c config.Config) bool {
		return c.Execution.NamesTeamBranch()
	}}
	// The harness records no landing of a change a person merges from its
	// branch, so it follows none of them into the team's branch.
	teamFollowed = &Condition{Settings: append([]string{"execution.upstream_branch"}, landingSettings...), Holds: func(c config.Config) bool {
		return teamNamed.Holds(c) && !personMerges.Holds(c)
	}}

	feedbackRead = &Condition{Settings: teamFollowed.Settings, Holds: func(c config.Config) bool {
		return personMergesPR.Holds(c) || teamFollowed.Holds(c)
	}}

	// A design is approved by the harness only where its kind's setting says so
	// and the harness lands what it approves.
	personApprovesDesigns = &Condition{Settings: append([]string{"approvals.designs"}, landingSettings...), Holds: func(c config.Config) bool {
		_, automatic := artifact.PolicyOf(c.Approvals, c.Product).AutomaticFor(artifact.Artifact{Kind: artifact.KindDesign})
		return !automatic || byPerson.Holds(c)
	}}

	admitsUnasked = &Condition{Settings: []string{"approvals.work_items", "approvals.work_item_exemptions"}, Holds: func(c config.Config) bool {
		return c.Approvals.AdmitsSomeUnasked()
	}}

	brakeSet = &Condition{Settings: []string{"execution.blocked_runs_before_intake_hold"}, Holds: func(c config.Config) bool {
		return config.BrakeSet(c.Execution.BlockedRunsBeforeIntakeHold)
	}}

	messagesRead  = &Condition{Settings: []string{"intake.queries"}, Holds: func(c config.Config) bool { return c.Intake.Declared() }}
	asksPerson    = questions(true)
	asksManager   = questions(false)
	dailyReview   = passesOf(domain.RoleArchitect, domain.RoleProductManager)
	managerPasses = passesOf(domain.RoleProductManager)
)

// questions is a query that reserves its questions for the operator, or one
// that does not.
func questions(reserved bool) *Condition {
	return &Condition{Settings: []string{"intake.queries"}, Holds: func(c config.Config) bool {
		for _, query := range c.Intake.Queries {
			if query.Questions.ForPerson() == reserved {
				return true
			}
		}
		return false
	}}
}

// passesOf is every one of some roles having a recurring task that wakes it.
func passesOf(roles ...domain.AgentRole) *Condition {
	return &Condition{Settings: []string{"recurring_tasks"}, Holds: func(c config.Config) bool {
		for _, role := range roles {
			if _, _, found := config.TaskForRole(c.RecurringTasks, role); !found {
				return false
			}
		}
		return true
	}}
}
