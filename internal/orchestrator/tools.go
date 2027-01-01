package orchestrator

import (
	"context"
	"errors"
	"fmt"

	"github.com/mason-bryant/yoyodyne/internal/action"
	"github.com/mason-bryant/yoyodyne/internal/amendment"
	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
	"github.com/mason-bryant/yoyodyne/internal/domain"
	"github.com/mason-bryant/yoyodyne/internal/execution"
	"github.com/mason-bryant/yoyodyne/internal/report"
	"github.com/mason-bryant/yoyodyne/internal/toolcatalog"
)

func (a *activeRun) emitTool(kind execution.EventType, audit execution.ToolAudit) error {
	if a.pipeline.Store == nil {
		return errors.New("no run store is available for tool auditing")
	}
	event, err := execution.NewEvent(a.state.RunID, a.state.LastSequence+1, a.pipeline.clock().Now(), kind, "harness", audit)
	if err != nil {
		return err
	}
	return a.sink(event)
}

func (a *activeRun) runTool(role domain.AgentRole, id capability.Capability, count int, perform func(), problem func() bool) error {
	registered, found := toolcatalog.Registry().Lookup(string(id))
	if !found {
		return fmt.Errorf("no registered tool describes %s", id)
	}
	// The agent's own entry for the tool carries the limits it is held to,
	// which its tools key may have lowered below the descriptor's.
	held, allowed := toolcatalog.Lookup(agentTools(role, a.pipeline.Config.AgentForRole(role)), id)
	bounds := registered.Tool.Bounds
	if allowed {
		bounds = held.Tool.Bounds
	}
	audit := execution.ToolAudit{ID: fmt.Sprintf("tool-%d", a.state.LastSequence+1), Tool: id, Role: role, Requests: count, Bounds: bounds}
	if err := a.emitTool(execution.EventToolRequested, audit); err != nil {
		return fmt.Errorf("tool request audit failed; nothing was recorded: %w", err)
	}
	var refused error
	if !allowed {
		refused = errors.New("the role holds no grant for this tool")
	} else if count > audit.Bounds.RequestsPerReply {
		refused = errors.New("tool request count exceeds the limit this agent is held to")
	} else {
		refused = registered.Perform(context.Background(), toolcatalog.Call{Perform: func(context.Context) error { perform(); return nil }})
	}
	event := execution.EventToolPerformed
	if refused != nil || problem() {
		event = execution.EventToolRefused
	}
	if err := a.emitTool(event, audit); err != nil {
		return fmt.Errorf("tool outcome could not be audited: %w", err)
	}
	return refused
}

func (a *activeRun) collectReports(role domain.AgentRole, entries []report.Entry) {
	if len(entries) == 0 {
		return
	}
	before := a.outcome.ReportProblem
	if err := a.runTool(role, capability.ReportFile, len(entries), func() { a.collectReportsWithoutToolAudit(role, entries) }, func() bool { return a.outcome.ReportProblem != before }); err != nil {
		a.noteReportProblem(role, err)
	}
}

func (a *activeRun) auditUnreadableTool(role domain.AgentRole, id capability.Capability) {
	if err := a.runTool(role, id, 1, func() {}, func() bool { return true }); err != nil {
		if id == capability.ReportFile {
			a.noteReportProblem(role, err)
		} else {
			a.noteAmendmentProblem(role, err)
		}
	}
}

func (a *activeRun) collectAmendments(role domain.AgentRole, entries []amendment.Entry) {
	if len(entries) == 0 {
		return
	}
	before := a.outcome.AmendmentProblem
	if err := a.runTool(role, capability.AmendmentPropose, len(entries), func() { a.collectAmendmentsWithoutToolAudit(role, entries) }, func() bool { return a.outcome.AmendmentProblem != before }); err != nil {
		a.noteAmendmentProblem(role, err)
	}
}

// agentTools is the tools the configured agent filling a role holds, each at
// the limits it is held to: its own set where a role definition or its tools
// key narrowed it, and the role's shipped grant otherwise, with any limit its
// tools key lowered.
func agentTools(role domain.AgentRole, agent config.AgentConfig) []action.Action[toolcatalog.Call] {
	if agent.OwnToolSet() {
		return toolcatalog.HeldBy(agent).Granted()
	}
	return toolcatalog.Limited(toolcatalog.Granted(role), agent.ToolLimits())
}

// developerTools is what the configured developer agent holds, which decides
// the blocks the developer's run instructions describe and the limits they
// give: a tool its role definition or tools key took away is not offered to
// it, as it is refused when it asks (runTool). With no developer configured it
// is the developer role's shipped grant.
func (p Pipeline) developerTools() toolcatalog.Held {
	agent := p.Config.AgentForRole(domain.RoleDeveloper)
	if agent.Role == "" {
		return toolcatalog.RoleHeld(domain.RoleDeveloper)
	}
	return toolcatalog.HeldBy(agent)
}

// shippedDeveloperTools is the developer role's shipped grant, for a prompt
// built with no configured agent behind it.
func shippedDeveloperTools() toolcatalog.Held {
	return toolcatalog.RoleHeld(domain.RoleDeveloper)
}
