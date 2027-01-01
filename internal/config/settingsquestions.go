package config

// What the settings decide, each question asked in one function. The running
// code and the list of who hands work to whom (internal/workflow/handoffs) ask
// the same one, so neither can come to answer it differently. How an approved
// change lands is ChangeLands, in changelanding.go.

import (
	"slices"
	"strings"

	"github.com/mason-bryant/yoyodyne/internal/domain"
)

// AsksPerItem reports the operator being asked about every work item before it
// is admitted, save an exempt class of work.
func (a Approvals) AsksPerItem() bool { return a.WorkItems != domain.ApprovalAutomatic }

// Exempts reports work of this class being admissible without the operator
// being asked about the item. Work that claims no class is never exempt.
func (a Approvals) Exempts(class domain.WorkItemClass) bool {
	return class != "" && slices.Contains(a.WorkItemExemptions, class)
}

// AdmitsUnasked reports that the settings let work of this class into the queue
// without the operator being asked about the item. The goal it serves is judged
// apart from the settings.
func (a Approvals) AdmitsUnasked(class domain.WorkItemClass) bool {
	return a.Exempts(class) || !a.AsksPerItem()
}

// AdmitsSomeUnasked is AdmitsUnasked of work of any class, or of none.
func (a Approvals) AdmitsSomeUnasked() bool {
	return a.AdmitsUnasked("") || slices.ContainsFunc(domain.WorkItemClasses, a.AdmitsUnasked)
}

// BrakeSet reports that execution.blocked_runs_before_intake_hold, as limit,
// holds intake after some number of blocked runs in a row. Zero never does.
func BrakeSet(limit int) bool { return limit > 0 }

// BrakeReached reports that this many blocked runs in a row hold intake.
func BrakeReached(limit, blocked int) bool { return BrakeSet(limit) && blocked >= limit }

// TeamBranch is execution.upstream_branch, and empty where the project names no
// branch of the team's.
func (e Execution) TeamBranch() string { return strings.TrimSpace(e.UpstreamBranch) }

// NamesTeamBranch reports that the project names a branch of the team's.
func (e Execution) NamesTeamBranch() bool { return e.TeamBranch() != "" }

// OpensPullRequests reports that the harness pushes an approved change and opens
// a pull request for it. separateIntentRepository is as ChangeLands takes it: no
// pull request is opened in that repository.
func (c Config) OpensPullRequests(separateIntentRepository bool) bool {
	return c.Approvals.Publishing == domain.ApprovalAutomatic && !separateIntentRepository
}
