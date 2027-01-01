package readmodel

import (
	"slices"

	"github.com/mason-bryant/yoyodyne/internal/capability"
	"github.com/mason-bryant/yoyodyne/internal/config"
)

// maySentences is each permission in one plain sentence, read under the words
// "What it may do". Where the harness does the act on an agent's behalf, the
// sentence says the harness does it.
var maySentences = map[capability.Capability]string{
	capability.WorkItemRead:              "Read the work items, the collected reports and the proposed changes.",
	capability.WorkItemMutate:            "Change what a work item says and how it stands.",
	capability.RepositoryRead:            "Be given the repository's files as a recorded commit holds them.",
	capability.RepositoryList:            "Be told what is in a folder of the repository.",
	capability.RepositorySearch:          "Have the repository's files searched for some words.",
	capability.RepositoryAsk:             "Have a question about the repository answered by a short session on a small model.",
	capability.LogRead:                   "Read the harness's own logs, with passwords and keys removed.",
	capability.RunInspect:                "See how one run stands.",
	capability.RunVerify:                 "Check whether a run is in the state it should be in.",
	capability.RunRecover:                "Have the harness carry out its decision on one stopped run.",
	capability.HealthObserve:             "See what is wrong in the factory now, and what is only waiting.",
	capability.HealthFollow:              "Read the rest of a long account of what is wrong in the factory.",
	capability.WorktreeMutate:            "Change files in the separate copy of the repository its run works in.",
	capability.TargetBranchMutate:        "Put changes on the branch they land on.",
	capability.PromotionLease:            "Hold the lock that lets one change land at a time.",
	capability.ProviderInvoke:            "Have the harness start an AI session for its work.",
	capability.ChecksExecute:             "Have the project's checks run over its change.",
	capability.ForgePublish:              "Have the harness push its branch and open a pull request for its change.",
	capability.RunStateMutate:            "Have the harness keep a record of its run.",
	capability.BacklogAdmit:              "Add work to the backlog, close it, and withdraw it.",
	capability.BacklogOrder:              "Decide the order of the work, and set work aside.",
	capability.WorkItemRepairState:       "Correct what a work item's record says where it is out of date.",
	capability.WorkDecompose:             "Divide admitted work into smaller items.",
	capability.WorkTriage:                "Decide what happens to work that stopped.",
	capability.ArtifactProductMutate:     "Write the brief, the goals and the other documents about the product.",
	capability.ArtifactDesignMutate:      "Write the designs, the specifications and the records of decisions.",
	capability.InvariantMutate:           "Record the rules every change has to keep to.",
	capability.ResearchCommission:        "Ask the research sources this project allows.",
	capability.EvaluationRecord:          "Record what it recommends about an idea.",
	capability.ProposalRaise:             "Propose work for the operator to approve.",
	capability.ConcernRaise:              "Stop and ask the operator about what the product is for.",
	capability.ExchangeAsk:               "Ask another role a question.",
	capability.ExchangeAnswer:            "Be asked a question by another role, and answer it.",
	capability.ReviewVerdict:             "Approve a change or send it back.",
	capability.AgentContextMutate:        "Keep notes of its own from one conversation to the next.",
	capability.WorkItemAdmit:             "Add work to the backlog in its own lane.",
	capability.WorkItemAttribute:         "Say which goal an item in its lane serves.",
	capability.WorkItemUpdate:            "Change what an item in its lane says.",
	capability.WorkItemLabel:             "Put labels on items in its lane, and take them off.",
	capability.WorkItemReprioritize:      "Change the priority of items in its lane.",
	capability.WorkItemPark:              "Set items in its lane aside.",
	capability.WorkItemUnpark:            "Bring back items in its lane that were set aside.",
	capability.WorkItemLink:              "Make an item in its lane wait for another.",
	capability.WorkItemUnlink:            "Stop an item in its lane waiting for another.",
	capability.WorkItemReparent:          "Move an item in its lane under another one there.",
	capability.WorkItemAgreementNote:     "Note on a work item that a design agrees with it.",
	capability.WorkItemFinishedNote:      "Say that an item it carried in its own conversation is finished.",
	capability.OutsideObserve:            "Record what it saw when it checked that a document is still true.",
	capability.ReadModelRead:             "Read the figures the dashboard and the status command show.",
	capability.ForgeSettingsRead:         "Read the repository's settings where it is hosted.",
	capability.LaneReportWrite:           "Write the report on its own lane.",
	capability.StopCauseRecord:           "Keep an account of why runs stopped.",
	capability.ReportFile:                "File a report.",
	capability.ReportHandleAddressed:     "Record what became of a report addressed to its role.",
	capability.AmendmentPropose:          "Propose a change to a document another role owns.",
	capability.AmendmentDecide:           "Accept or decline a change proposed to a document its role owns.",
	capability.ServiceRequestRestart:     "Ask for a part of the product to be restarted.",
	capability.PassRequest:               "Ask for a program manager's next pass.",
	capability.RunRecordLandedDefect:     "Record a defect found in a change that has landed.",
	capability.ConfigurationWriteRoleKey: "Ask for a setting its role decides to be changed.",
	capability.MCPRead:                   "Have the harness call the outside tools on its list that only read.",
	capability.MCPAct:                    "Have the harness call the outside tools on its list that change something.",
}

// factoryFlowOnly is the permissions every program manager's role holds and only
// the one that watches how work flows through the factory may use.
var factoryFlowOnly = []capability.Capability{capability.RunInspect, capability.RunVerify, capability.HealthObserve, capability.HealthFollow}

// LaneMayUse reports whether an agent with this lane may use a permission its
// role holds. An agent with no lane is not held back by one.
func LaneMayUse(lane string, permission capability.Capability) bool {
	return lane == "" || lane == FactoryFlowLane || !slices.Contains(factoryFlowOnly, permission)
}

// may is what an agent is permitted and can use as the project is set up, in
// the order the permissions are declared.
func (r pictureReading) may(name string) []PicturePermission {
	agent := r.config.Agents[name]
	var may []PicturePermission
	for _, permission := range capability.All() {
		if !agent.Holds(permission) || !LaneMayUse(r.config.AgentLane(name), permission) || !r.hasUseFor(name, permission) {
			continue
		}
		may = append(may, PicturePermission{ID: permission, Words: maySentences[permission]})
	}
	return may
}

// hasUseFor is whether the configuration gives a permission anything to reach.
func (r pictureReading) hasUseFor(name string, permission capability.Capability) bool {
	switch permission {
	case capability.ResearchCommission:
		return len(r.config.Research.Sources) > 0
	case capability.ForgePublish:
		return r.config.OpensPullRequests(false)
	case capability.PassRequest:
		return len(r.config.ProgramManagerPasses()) > 0
	case capability.MCPRead, capability.MCPAct:
		return slices.ContainsFunc(r.config.MCPToolsFor(name), func(tool config.MCPTool) bool {
			return (tool.Class == config.MCPAct) == (permission == capability.MCPAct)
		})
	}
	return true
}
