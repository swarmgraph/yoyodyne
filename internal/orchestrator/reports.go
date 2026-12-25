package orchestrator

// What an agent noticed while its own work succeeded reaches the operator only
// through here. Nothing in this file may change what a run did: a report is
// collected beside the run rather than on it, and a report the harness cannot
// read or cannot store is recorded as that on the outcome rather than failing
// the attempt it arrived with.

import (
	"fmt"
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/runstate"
	"github.com/mason-bryant/yoyodyne/internal/workref"
)

// ReportCollector is where collected reports are kept. It is satisfied by
// runstate.ReportStore.
type ReportCollector interface {
	Append(reported report.Report) error
}

// collectFromReply takes what an agent reported and what it proposed out of what
// it said, records both, and returns the rest — which is the agent's own account,
// without the blocks the operator was never meant to read as prose. A block that
// could not be read leaves the text exactly as it arrived, because the summary is
// the run's evidence and neither channel must cost it.
//
// Reports are taken first and the proposals out of what is left, so a reply
// carrying both loses neither, and an unreadable report block still has the
// proposals in front of it read rather than swallowed with it.
func (a *activeRun) collectFromReply(role domain.AgentRole, text string) string {
	unread, kept := len(a.outcome.UnreadReports), len(a.outcome.RefusedReports)
	rest, entries, refused, err := report.ExtractKeeping(text)
	switch {
	case err != nil:
		a.auditUnreadableTool(role, capability.ReportFile)
		a.noteReportProblem(role, err)
	case len(entries) == 0 && len(refused) > 0:
		a.auditUnreadableTool(role, capability.ReportFile)
	default:
		a.collectReports(role, entries)
	}
	a.keepRefusedReports(role, refused)
	a.noteUnreachedReports(unread, kept)
	rest, proposed, err := amendment.Extract(rest)
	if err != nil {
		a.auditUnreadableTool(role, capability.AmendmentPropose)
		a.noteAmendmentProblem(role, err)
		return rest
	}
	a.collectAmendments(role, proposed)
	return rest
}

// collectReports records what one agent invocation reported. Every failure here
// is noted and swallowed: a run that failed because an agent mentioned a risk
// would teach every agent to stop mentioning them.
func (a *activeRun) collectReportsWithoutToolAudit(role domain.AgentRole, entries []report.Entry) {
	if len(entries) == 0 {
		return
	}
	// A pipeline with nowhere to collect loses all of them at once, and says so
	// once: one note per lost report would describe the same missing store
	// several times over.
	if a.pipeline.Reports == nil {
		a.noteReportProblem(role, fmt.Errorf("nothing collects reports for this run, so the %d thing(s) the %s reported were not kept", len(entries), role))
		return
	}
	collected, err := report.Collect(entries, report.Attribution{
		Role:       role,
		Agent:      a.pipeline.agentNameForRole(role),
		RunID:      a.state.RunID,
		WorkItemID: a.state.WorkItemID,
		// The build the run's record pins rather than this process's own: a run
		// resumed or repaired by a later binary was still reserved, and its
		// decisions made, by the one it records.
		Build:        a.state.Build,
		ProductID:    a.pipeline.Config.Product.ID,
		RepositoryID: string(a.pipeline.Config.Product.RepositoryID),
		References:   findReferences(a.pipeline.ReferenceFinder),
	}, a.pipeline.clock().Now())
	if err != nil {
		a.noteReportProblem(role, err)
		return
	}
	for index, reported := range collected {
		filed, err := fileReport(a.pipeline.Reports, reported, entries[index].Repeats, a.state.StandingReportsOffered)
		if err != nil {
			a.noteReportProblem(role, err)
			continue
		}
		if filed.Repeat != nil {
			a.outcome.Repeats = append(a.outcome.Repeats, filed.Counted())
			continue
		}
		if filed.NotUsed != "" {
			note := fmt.Sprintf("report %s was filed as a new report because %s", reported.ID, filed.NotUsed)
			if a.outcome.ReportNotes != "" {
				note = a.outcome.ReportNotes + "; " + note
			}
			a.outcome.ReportNotes = note
		}
		a.outcome.Reports = append(a.outcome.Reports, filed.Report)
		if report.ReadersOf(a.pipeline.Config.RecurringPassRoles()).ReachesNoPass(reported.For) {
			a.outcome.UnreadReports = append(a.outcome.UnreadReports, filed.Report)
		}
	}
}

// keepRefusedReports keeps what a run's agent said in report entries the
// harness could not accept as written. Each refusal is said in the run's
// closing lines, with what was wrong and that the fact is kept, and its message
// is kept on the outcome for what the run prints when it ends and for the
// item's notes (noteUnreachedReports).
func (a *activeRun) keepRefusedReports(role domain.AgentRole, refused []report.Refused) {
	for _, entry := range refused {
		a.outcome.RefusedReports = append(a.outcome.RefusedReports, report.RefusedBy{Role: role, Refused: entry})
		a.addReportProblem(entry.Says(role))
	}
}

// noteUnreachedReports writes into the work item's notes the reports no pass
// reads and the refused messages one reply added to the outcome, after the
// first unread and refused ones already there. It is the same text the run
// prints when it ends, and the durable copy of it: what a run prints is gone
// with the process, and a run the scheduler started prints to nobody. A note
// that cannot be written costs the run nothing and is said on its outcome.
func (a *activeRun) noteUnreachedReports(unread, refused int) {
	block := report.ClosingBlock(a.outcome.UnreadReports[unread:], a.outcome.RefusedReports[refused:])
	if block == "" || a.pipeline.Tracker == nil || a.state.WorkItemID == "" {
		return
	}
	ctx, cancel := runTrackerContext(a.state.RunID, a.state.WorkItemID)
	defer cancel()
	if _, err := a.pipeline.Tracker.RecordOutcome(ctx, a.state.WorkItemID, "Yoyodyne run "+a.state.RunID+".\n"+block); err != nil {
		a.addReportProblem("the reports above could not be written into the work item's notes: " + singleLine(err.Error(), maxReportProblemBytes))
	}
}

// RepeatFiler is a collector that can keep a report as a repeat of a standing
// one. It is satisfied by runstate.ReportStore; a collector that is not one
// keeps every report as a new one.
type RepeatFiler interface {
	File(reported report.Report, named string, offered []string) (runstate.Filed, error)
}

// fileReport keeps one report a run's agent filed, as a repeat where the
// collector can keep one and the report repeats a standing one.
func fileReport(collector ReportCollector, reported report.Report, named string, offered []string) (runstate.Filed, error) {
	if filer, ok := collector.(RepeatFiler); ok {
		return filer.File(reported, named, offered)
	}
	return runstate.Filed{Report: reported}, collector.Append(reported)
}

// StandingReports is a collector that can say what stands in the project, for
// the list a developer or reviewer is handed at its start.
type StandingReports interface {
	List() ([]report.Report, error)
	Handlings() ([]report.Handling, error)
	Repeats() ([]report.Repeat, error)
}

// standingReportsSection is the list of standing reports handed to the
// developer or the reviewer at its start, recording on the run which reports
// were on it, since those are the only ones its reports may name. Ahead of it
// go the handled reports this role's earlier filings on the item said again,
// with what answers each, so it is told once its next turn starts and does not
// file them again (report.AnsweredFor). It is empty where nothing stands or
// nothing could be read: a run is never held up for the list.
func (a *activeRun) standingReportsSection(role domain.AgentRole) string {
	pile, ok := a.pipeline.Reports.(StandingReports)
	if !ok {
		return ""
	}
	offered, answered := offerStanding(pile, role, a.state.WorkItemID)
	for _, id := range offered.IDs {
		if len(a.state.StandingReportsOffered) < runstate.MaxStandingReportsOffered && !slices.Contains(a.state.StandingReportsOffered, id) {
			a.state.StandingReportsOffered = append(a.state.StandingReportsOffered, id)
		}
	}
	var section string
	if answered != "" {
		section += answered + "\n"
	}
	if offered.Text != "" {
		section += offered.Text + "\n"
	}
	return section
}

// developerStandingReports is standingReportsSection for the developer, the
// role every developer prompt is built for.
func (a *activeRun) developerStandingReports() string {
	return a.standingReportsSection(domain.RoleDeveloper)
}

func offerStanding(pile StandingReports, role domain.AgentRole, workItem string) (report.Offered, string) {
	reports, err := pile.List()
	if err != nil {
		return report.Offered{}, ""
	}
	handlings, err := pile.Handlings()
	if err != nil {
		return report.Offered{}, ""
	}
	repeats, err := pile.Repeats()
	if err != nil {
		return report.Offered{}, ""
	}
	return report.OfferStanding(reports, handlings, repeats), report.AnsweredFor(role, workItem, reports, handlings, repeats, nil)
}

// maxReportProblemBytes keeps one lost report to a readable line of the outcome.
const maxReportProblemBytes = 512

// noteReportProblem records a report that did not reach the collected pile. It
// accumulates rather than replaces, because losing the first report and then
// losing a second is two facts.
//
// It is written to the run's state as well as to its outcome. The outcome is
// what `yoyo run` prints and is gone with the process; the record is what
// anybody reads afterwards, and a report lost only on the outcome was, after the
// fact, a report nobody ever filed.
func (a *activeRun) noteReportProblem(role domain.AgentRole, cause error) {
	a.addReportProblem(fmt.Sprintf("a %s report was not collected: %s", role, singleLine(cause.Error(), maxReportProblemBytes)))
}

// addReportProblem adds one sentence to what the run says of its reports'
// problems, on its outcome and its record.
func (a *activeRun) addReportProblem(problem string) {
	if a.outcome.ReportProblem == "" {
		a.outcome.ReportProblem = problem
	} else {
		a.outcome.ReportProblem += "; " + problem
	}
	a.state.ReportProblem = runstate.RecordChannelProblem(a.outcome.ReportProblem)
}

// agentNameForRole names the configured agent that fills a role, so a report
// says which agent made it and not only which contract it was working under.
func (p Pipeline) agentNameForRole(role domain.AgentRole) string {
	for _, name := range p.agentNames() {
		if p.Config.Agents[name].Role == role {
			return name
		}
	}
	return ""
}

// findReferences is what finds the work items a report's message names as it
// is collected, from one listing of the tracker, or nil where nothing was wired
// to list it or it could not be listed.
func findReferences(finder func() func(text string) []workref.Reference) func(text string) []workref.Reference {
	if finder == nil {
		return nil
	}
	return finder()
}
