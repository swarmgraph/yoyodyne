package readmodel

// The sections of a standing that a page keeps through a failure.
//
// A standing is one reading of many sources, so one source that cannot be read
// must neither refuse the whole reading nor blank its own section: the section
// goes on showing what it last read, with when that was and why nothing newer
// is shown, while every other section shows this reading. A section some of
// whose sources were read is a different thing. Its figures are this reading's,
// incomplete, and its problem field says what they lack.
//
// Only a surface that goes on showing one page keeps them (KeptSections); a
// reading made once, as `yoyo status` makes it, has no earlier one to show.

import (
	"fmt"
	"slices"
	"time"
)

// SectionHealth is how one section of a reading stands: when the figures shown
// were read and, where the latest reading of them failed, what it said and
// when. TakenAt is zero where the section has never been read, and its problem
// field then carries the failure in place of figures.
type SectionHealth struct {
	// What is the section in words, as "the runs in flight".
	What     string    `json:"what"`
	TakenAt  time.Time `json:"taken_at,omitzero"`
	Failure  string    `json:"failure,omitempty"`
	FailedAt time.Time `json:"failed_at,omitzero"`
	// Partly says the failure was of some of the section's records: the rest of
	// it is this reading's, each entry kept says when it was read itself, and
	// TakenAt is when all of it was last read (keptentries.go).
	Partly bool `json:"partly,omitempty"`
}

// OutOfDate reports figures from an earlier reading, shown because the latest
// one failed.
func (h SectionHealth) OutOfDate() bool { return h.Failure != "" && !h.TakenAt.IsZero() }

// says is an out-of-date section in one sentence.
func (h SectionHealth) says(now time.Time) string {
	return fmt.Sprintf("the latest reading of %s failed at %s: %s; what is shown was read at %s and may be out of date",
		h.What, summaryMoment(h.FailedAt, now), h.Failure, summaryMoment(h.TakenAt, now))
}

// The sections a summary or a page asks after by name.
const (
	sectionRunning      = "running"
	sectionNotStartable = "not_startable"
	sectionMergeQueues  = "merge_queues"
	sectionEpics        = "epics"
)

// standingSection is one section a standing keeps: its name in SectionHealth,
// where it says what could not be read, whether that was the whole of it, and
// how its fields are carried from one standing to another.
type standingSection struct {
	name, what string
	problem    func(*Standing) *string
	// unread is asked only where problem says something. It is nil where the
	// section has one source, whose failure is always the whole of it.
	unread func(*Standing) bool
	take   func(to, from *Standing)
}

var standingSections = []standingSection{
	{sectionRunning, "the runs in flight",
		func(s *Standing) *string { return &s.RunningProblem },
		func(s *Standing) bool { return s.Running == nil },
		func(to, from *Standing) {
			to.Running, to.PausedRuns, to.RunningSays, to.NoDeveloperSays = from.Running, from.PausedRuns, from.RunningSays, from.NoDeveloperSays
			to.DeveloperSlots, to.FreeSlots, to.EmptySlotsForEpics = from.DeveloperSlots, from.FreeSlots, from.EmptySlotsForEpics
		}},
	{"working", "the conversations with a turn in flight",
		func(s *Standing) *string { return &s.WorkingProblem },
		func(s *Standing) bool { return s.Working == nil },
		func(to, from *Standing) { to.Working = from.Working }},
	// StartsStopped is left out: it says no new run can start now, which an
	// earlier reading cannot say.
	{sectionNotStartable, "the work that is not starting",
		func(s *Standing) *string { return &s.NotStartableProblem },
		func(s *Standing) bool { return s.AdmittedItems == nil },
		func(to, from *Standing) {
			to.NotStartable, to.NotStartableGroups, to.NotStartableForOperator = from.NotStartable, from.NotStartableGroups, from.NotStartableForOperator
			to.AlsoHeld, to.WaitingForSlot = from.AlsoHeld, from.WaitingForSlot
			to.Admitted, to.AdmittedItems = from.Admitted, from.AdmittedItems
			to.Startable, to.StartableItems = from.Startable, from.StartableItems
			to.SchedulingWaits, to.SchedulingWaitProblems = from.SchedulingWaits, from.SchedulingWaitProblems
			to.AwaitingDecision, to.AwaitingCarryOut, to.AwaitingWork = from.AwaitingDecision, from.AwaitingCarryOut, from.AwaitingWork
			to.AwaitingTime, to.AwaitingNamedEpics = from.AwaitingTime, from.AwaitingNamedEpics
			to.CarryOutsRefused, to.CarryOutsUnattempted = from.CarryOutsRefused, from.CarryOutsUnattempted
		}},
	{"reports", "the reports",
		func(s *Standing) *string { return &s.ReportsProblem }, nil,
		func(to, from *Standing) {
			to.Reports, to.ReportsSays, to.ReportGroups = from.Reports, from.ReportsSays, from.ReportGroups
			to.KeptReports = from.listedReports()
		}},
	{sectionEpics, "the open epics",
		func(s *Standing) *string {
			if s.Epics == nil {
				return new(string)
			}
			return &s.Epics.RecordProblem
		}, nil,
		func(to, from *Standing) {
			if from.Epics == nil {
				return
			}
			epics := *from.Epics
			if to.Epics != nil {
				// What is refused while the record cannot be read is said now.
				epics.Problems, epics.FactoryWide = to.Epics.Problems, to.Epics.FactoryWide
			}
			to.Epics = &epics
		}},
	{sectionMergeQueues, "the merge queues",
		func(s *Standing) *string { return &s.MergeQueuesProblem },
		func(s *Standing) bool {
			return !slices.ContainsFunc(s.MergeQueues, func(queue MergeQueueStanding) bool { return !queue.unread })
		},
		func(to, from *Standing) { to.MergeQueues = from.MergeQueues }},
	{"mcp_calls", "the MCP calls",
		func(s *Standing) *string { return &s.MCPCallsProblem }, nil,
		func(to, from *Standing) { to.MCPCalls = from.MCPCalls }},
	{"intake_queries", "the intake queries",
		func(s *Standing) *string { return &s.IntakeQueriesProblem }, nil,
		func(to, from *Standing) { to.IntakeQueries = from.IntakeQueries }},
	{"waiting_for_team_merge", "the items waiting for the team's merge",
		func(s *Standing) *string { return &s.WaitingForTeamMergeProblem }, nil,
		func(to, from *Standing) {
			to.WaitingForTeamMerge, to.WaitingForTeamMergeSays = from.WaitingForTeamMerge, from.WaitingForTeamMergeSays
		}},
	{"batch_pull_request", "the batch pull request",
		func(s *Standing) *string { return &s.BatchPullRequestProblem }, nil,
		func(to, from *Standing) { to.BatchPullRequestSays = from.BatchPullRequestSays }},
	{"records_not_shared", "the records not yet shared with the team",
		func(s *Standing) *string { return &s.RecordsNotSharedProblem }, nil,
		func(to, from *Standing) {
			to.RecordsNotShared, to.RecordsNotSharedSays = from.RecordsNotShared, from.RecordsNotSharedSays
		}},
	{"team_branch_updates", "the target branch's updates from the team's branch",
		func(s *Standing) *string { return &s.TeamBranchUpdateProblem }, nil,
		func(to, from *Standing) {
			to.TeamBranchUpdates, to.TeamBranchUpdateSays = from.TeamBranchUpdates, from.TeamBranchUpdateSays
		}},
	{"usage_windows", "the provider usage",
		func(s *Standing) *string { return &s.UsageWindows.Problem },
		func(s *Standing) bool {
			return !slices.ContainsFunc(s.UsageWindows.Accounts, func(account AccountUsage) bool {
				return account.SevenDay != nil || account.FiveHour != nil || len(account.Models) > 0
			})
		},
		func(to, from *Standing) { to.UsageWindows = from.UsageWindows }},
	{"owner_interventions", "the operator's interventions",
		func(s *Standing) *string { return &s.OwnerInterventions.Problem },
		func(s *Standing) bool { return !s.OwnerInterventions.Recorded() },
		func(to, from *Standing) { to.OwnerInterventions = from.OwnerInterventions }},
	{"raised_items", "the items the operator raised",
		func(s *Standing) *string { return &s.RaisedItems.Problem },
		func(s *Standing) bool { return len(s.RaisedItems.Items) == 0 },
		func(to, from *Standing) { to.RaisedItems = from.RaisedItems }},
}

// KeptSections is the last good reading of each section, held in memory by a
// surface that shows one standing after another. It is used by one reading at
// a time.
type KeptSections struct {
	good map[string]keptSection
	// whole is when each section made from many records was last read whole, and
	// the rest is what was last read of its entries and rows (keptentries.go).
	whole    map[string]time.Time
	entries  map[string]keptEntries
	managers map[string]keptRow[ProgramManager]
	roles    map[string]keptRow[RoleAvailability]
	epics    map[string]keptRow[OpenEpic]
}

// keptSection is a standing holding one section's fields alone, with when they
// were read and what the items they name were called.
type keptSection struct {
	figures Standing
	takenAt time.Time
	names   map[string]string
}

// Keep takes the sections this standing read, puts back the last good figures
// of each section it could not read, and says on the standing how each stands.
// A section put back no longer says it could not be read: its health says so,
// beside figures that were. One never read keeps its problem.
func (k *KeptSections) Keep(standing *Standing) {
	if k.good == nil {
		k.good, k.whole, k.entries = map[string]keptSection{}, map[string]time.Time{}, map[string]keptEntries{}
		k.managers, k.roles, k.epics = map[string]keptRow[ProgramManager]{}, map[string]keptRow[RoleAvailability]{}, map[string]keptRow[OpenEpic]{}
	}
	standing.SectionHealth = make(map[string]SectionHealth, len(standingSections))
	for _, section := range standingSections {
		problem := section.problem(standing)
		if *problem == "" || (section.unread != nil && !section.unread(standing)) {
			kept := keptSection{takenAt: standing.ObservedAt, names: standing.WorkItemNames}
			section.take(&kept.figures, standing)
			*section.problem(&kept.figures) = *problem
			k.good[section.name] = kept
			standing.SectionHealth[section.name] = SectionHealth{What: section.what, TakenAt: standing.ObservedAt}
			continue
		}
		health := SectionHealth{What: section.what, Failure: *problem, FailedAt: standing.ObservedAt}
		if kept, found := k.good[section.name]; found {
			health.TakenAt = kept.takenAt
			section.take(standing, &kept.figures)
			*section.problem(standing) = *section.problem(&kept.figures)
			standing.alsoName(kept.names)
		}
		standing.SectionHealth[section.name] = health
	}
	k.keepEntries(standing)
	k.keepRows(standing)
}

// listedReports is the entries the report groups name, from the problems list of
// the reading that made the groups or, in a section already kept, from
// KeptReports.
func (s *Standing) listedReports() []Problem {
	listed := listedIdentities(s.ReportGroups)
	var reports []Problem
	for _, from := range [][]Problem{s.Problems, s.KeptReports} {
		for _, problem := range from {
			if listed[problem.Identity] {
				reports = append(reports, problem)
			}
		}
	}
	return reports
}

// alsoName adds the names of items this standing does not name. The map is
// made again, because an earlier standing's may still be being served.
func (s *Standing) alsoName(names map[string]string) {
	all := make(map[string]string, len(names)+len(s.WorkItemNames))
	for _, from := range []map[string]string{names, s.WorkItemNames} {
		for id, name := range from {
			all[id] = name
		}
	}
	if len(all) > 0 {
		s.WorkItemNames = all
	}
}

// outOfDate is the health of each named section shown from an earlier reading.
func (s *Standing) outOfDate(names ...string) []SectionHealth {
	var old []SectionHealth
	for _, name := range names {
		if health := s.SectionHealth[name]; health.OutOfDate() {
			old = append(old, health)
		}
	}
	return old
}
