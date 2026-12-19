package readmodel

// Steps an open epic waits on that the role owing them answered by asking for
// a command only the operator can run.
//
// While epic mode is on, a step a role owes for a member wakes that role's
// pass (internal/epicwake). Some steps can only be ended by the operator: an
// item joins or leaves an epic only through `yoyo epic add` or
// `yoyo epic remove`, which only he, or his assistant, runs. A role that has
// decided such a step records it as a report addressed to no role, naming the
// epic and carrying the whole command in a field of its own, which the harness
// checks as it files the report (internal/report, epiccommand.go). Without
// that record the step stays with the role, every further pass of it is
// counted as one that did not take the step, and status ends by calling the
// role's silence a problem while the role is waiting on him.
//
// So the latest such report the role owing the step filed about the epic, since
// the epic was named, hands the step to the operator where its command names
// the member: the wait is his, quotes the command and says when it was asked.
// Once it is his, the step is no event of any role's, so no further pass is
// started for it. It stops being his when he runs the command, when the role
// files a newer such report about the epic that does not name the member, or
// when the Lead Product Manager records what became of the report. An add of an
// item already inside the epic, or a remove of one already taken out, leaves
// him nothing to run either. What a reply says is never read for this: a reply
// that only quotes a command moves nothing.

import (
	"fmt"
	"slices"
	"time"

	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/epicprogress"
	"github.com/mason-bryant/yoyodyne/internal/epicscope"
	"github.com/mason-bryant/yoyodyne/internal/ownership"
	"github.com/mason-bryant/yoyodyne/internal/report"
)

// EpicAskedOfOperator is the command a role asked the operator to run for a
// step it owed, and when it asked.
type EpicAskedOfOperator struct {
	// Role is the role the step was with, which asked.
	Role domain.AgentRole `json:"role"`
	// Command is the command as the report carries it.
	Command string `json:"command"`
	// AskedAt is when the report asking for it was filed, and Report the
	// report.
	AskedAt time.Time `json:"asked_at"`
	Report  string    `json:"report"`
}

// Says is the wait in plain words, naming the member.
func (a EpicAskedOfOperator) Says(member string) string {
	return fmt.Sprintf("%s waits on the operator to run `%s`, which the %s asked for at %s (%s); only the operator or his assistant can run it",
		member, a.Command, a.Role.Title(), localMoment(a.AskedAt), a.Report)
}

// askedReports is the reports that ask the operator for an epic add or remove,
// with what became of each, read once for a reading.
type askedReports struct {
	read    bool
	asking  []report.Report
	handled map[string]report.Handling
}

// askedOfOperator is the wait as the operator's, where the latest report the
// role it is with filed about the epic asks him for an epic add or remove
// naming the member. Every other wait is returned as it is.
func (s *epicStandings) askedOfOperator(epic epicscope.Epic, wait EpicWait) (EpicWait, bool) {
	role, owes := wakesRole(wait.Owner)
	if !owes || wait.WorkItemID == "" || wait.WorkItemID == epic.WorkItemID {
		return wait, false
	}
	latest, command, found := s.latestAsked(role, epic)
	if !found || !command.Names(wait.WorkItemID) || s.alreadyDone(epic, command, wait.WorkItemID) {
		return wait, false
	}
	if _, settled := s.askingOperator.handled[latest.ID]; settled {
		return wait, false
	}
	asked := &EpicAskedOfOperator{Role: role, Command: latest.EpicCommand, AskedAt: latest.RecordedAt, Report: latest.ID}
	// The operator is named through the registry: adding to an epic or taking
	// out of one is a step under his own epic mode.
	owner := resolved(Attention{Kind: AttentionOperatorAction, OperatorAction: &OperatorAction{
		Needs: asked.Command, Reason: ownership.OperatorOwnHold, WorkItemID: wait.WorkItemID,
	}}).Ownership.Owner
	s.answered[stepEventKey(epicprogress.Of(epic), role, wait)] = true
	return EpicWait{
		WorkItemID: wait.WorkItemID, Owner: owner, step: wait.step,
		Says: asked.Says(s.name(wait.WorkItemID, "")), AskedOfOperator: asked,
	}, true
}

// latestAsked is the latest report the role filed about this naming of the
// epic that asks the operator for an epic add or remove, and its command. A
// report filed before the epic was last named is about an earlier naming.
func (s *epicStandings) latestAsked(role domain.AgentRole, epic epicscope.Epic) (report.Report, report.EpicCommand, bool) {
	s.readAsked()
	var latest report.Report
	var command report.EpicCommand
	found := false
	for _, filed := range s.askingOperator.asking {
		parsed, asks := filed.AsksOperator()
		if !asks || filed.Role != role || parsed.Epic != epic.WorkItemID || filed.RecordedAt.Before(epic.NamedAt) {
			continue
		}
		if found && !filed.RecordedAt.After(latest.RecordedAt) {
			continue
		}
		latest, command, found = filed, parsed, true
	}
	return latest, command, found
}

// readAsked reads the pile once for a reading. A pile, or its handlings, that
// cannot be read gives nothing, which leaves every step with its role, as it
// stood before anything here read it; the pile's own line says it could not be
// read.
func (s *epicStandings) readAsked() {
	if s.askingOperator.read {
		return
	}
	s.askingOperator.read = true
	if s.reports == nil {
		return
	}
	Step(s.ctx, "reading the reports that ask the operator for an epic add or remove")
	filed, err := s.reports.List()
	if err != nil {
		return
	}
	handlings, err := s.reports.Handlings()
	if err != nil {
		return
	}
	for _, each := range filed {
		if _, asks := each.AsksOperator(); asks {
			s.askingOperator.asking = append(s.askingOperator.asking, each)
		}
	}
	s.askingOperator.handled = report.Handled(handlings)
}

// alreadyDone reports an asked command whose effect the epic already shows: an
// add naming a member already inside it, or a remove naming one already taken
// out. Whether the operator ran it after it was asked, or the item was inside
// before the role asked at all, nothing is left for him to do, so the ask hands
// him nothing and the step stays with the role that owes it, saying what the
// item waits on.
func (s *epicStandings) alreadyDone(epic epicscope.Epic, command report.EpicCommand, member string) bool {
	switch command.Verb {
	case "add":
		return slices.Contains(s.view.Items(epic), member)
	case "remove":
		return epic.TakenOut(member)
	}
	return false
}
