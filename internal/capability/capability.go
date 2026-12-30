// Package capability is the vocabulary an action declares its authority in.
//
// The point of the vocabulary is that it is closed. A workflow definition
// selects which registered actions run and in what order; it never mints one,
// and it never widens what one is permitted to do. That only holds if the set
// of things an action can require is a list in Go rather than a string some
// definition supplies, so a capability nothing here declares is refused where
// the registry is built — before any definition has been read and long before
// anything could be dispatched.
//
// What is written down is a primitive rather than a role. Two steps that need
// the same authority say so identically, which is what will let a later
// authority model answer "what may this role do" by reading the actions it may
// select instead of reading the code inside them.
//
// The vocabulary is in two halves, and the second is why the first is no longer
// the whole of it. The delivery names below are what the pipeline's own steps
// need; the names after them are derived from the authority inventory —
// `docs/guides/developing-yoyo/authority-inventory.md` and the rest of its rows
// in `authority-inventory-runs.md` beside it, held to the code by
// `internal/authority` — which is the enumeration of what the harness authorizes
// today. Deriving them from
// the inventory rather than inventing them is the order the design records: a
// name here that answers no check the inventory lists is authority nobody
// enforces.
//
// Which role holds which of these is `internal/rolecapability`, deliberately not
// here. A capability stays a primitive: two roles that need the same authority
// name it identically, and the sentence "the architect may amend a design" is one
// package away rather than folded into the vocabulary the actions declare
// against.
package capability

import "slices"

// Capability is one primitive an action requires in order to perform its work.
type Capability string

const (
	// WorkItemRead and WorkItemMutate are the tracker: reading what an item says,
	// and claiming, annotating, blocking, or closing it. They are apart because
	// almost everything reads the item and only the ends of a run change it.
	WorkItemRead   Capability = "work-item.read"
	WorkItemMutate Capability = "work-item.mutate"
	// RepositoryRead is reading repository content — the context a developer is
	// given, the paths a change touched, the diff a reviewer is shown. It carries
	// no write of any kind, which is what makes it the capability a step that only
	// looks at a change can be held to.
	RepositoryRead Capability = "repository.read"
	// RepositoryList is being told the names one directory of the repository
	// holds, at a recorded commit. It is apart from RepositoryRead because the two
	// answer different questions and are held by different roles: every role has
	// repository content read on its behalf — the diff, the context bundle — and
	// only the roles that hold both may name a path of their own to be read, which
	// is the management conversations' repository block. A role that may be told
	// what the tree holds is the role that may ask for one thing in it, and the
	// reviewer, whose evidence is the change, holds neither in that sense. It is
	// granted by the configurable-workflows design's authority-model section.
	RepositoryList Capability = "repository.list"
	// RepositorySearch is having one pattern searched across the files Git
	// tracks at a recorded commit, optionally under one path prefix, and being
	// told each matching path, line number, and line. It is apart from the read
	// and the list because it answers a question neither does — where something
	// is, across the tree — and because only the roles whose bundles name it are
	// given it, per the tool-interface design's "Searching the repository".
	RepositorySearch Capability = "repository.search"
	// RepositoryAsk is having one question about the repository answered by a
	// session the harness runs on the provider's lightest model, which is handed
	// the files Git tracks at the commit the turn reads at and nothing else, and
	// being told back paths, line ranges and a bounded amount of text
	// (internal/repositoryask). It is apart from the read and the search because
	// it spends a provider call, and because only the roles whose bundles name it
	// are given it, per section 7 of
	// docs/designs/reducing-what-the-factory-costs.md.
	RepositoryAsk Capability = "repository.ask"
	// LogRead reads bounded, redacted operational records under the state root.
	LogRead Capability = "log.read"
	// RunInspect is being shown one run as it stands: its record, who holds its
	// lease, whether its worker is live, whether its branch and worktree are
	// there, and what it waits on. RunVerify is checking one expected state of one
	// run against the same evidence. Both read and decide nothing; they are what
	// a manager establishes a recovery's effect with, and they are two names
	// because the architect is shown runs and checks no recovery
	// (docs/designs/fresh-factory-health-and-preserved-run-recovery.md, "Who
	// holds what").
	RunInspect Capability = "run.inspect"
	RunVerify  Capability = "run.verify"
	// RunRecover is carrying out one recovery decision on one run, from the
	// closed list the design names, under the run's lease and against what the
	// caller expected of it. It is the one recovery act a conversation may ask
	// for, and only the development manager holds it
	// (docs/designs/fresh-factory-health-and-preserved-run-recovery.md, "Who
	// holds what").
	RunRecover Capability = "run.recover"
	// HealthObserve is taking one fresh observation of the factory's health:
	// every actionable anomaly with its identity and history, every legitimate
	// wait, the supervised services, and which sources were read whole.
	// HealthFollow is reading the next part of what one observation left out
	// of its rendering. Both read and decide nothing
	// (docs/designs/fresh-factory-health-and-preserved-run-recovery.md, "The
	// five capabilities").
	HealthObserve Capability = "health.observe"
	HealthFollow  Capability = "health.follow"
	// WorktreeMutate is writing inside the run's own isolated worktree and on its
	// own branch: creating it, committing what a developer left, removing it once
	// its work is somewhere else. It never reaches the branch a run promotes into,
	// which is the next capability and deliberately not this one.
	WorktreeMutate Capability = "worktree.mutate"
	// TargetBranchMutate is moving the branch a run promotes into. It is the most
	// consequential thing the harness does and it is named on its own so that an
	// action requiring it is visible as such in the registry, without anybody
	// having to read what the action does.
	TargetBranchMutate Capability = "target-branch.mutate"
	// PromotionLease is taking the lease that admits one promotion at a time into
	// a target branch. It is separate from moving the branch because the lease is
	// what makes the move safe: an action that moves the branch without it is the
	// race the lease exists to stop, and separating them is what makes that
	// legible where the actions are declared.
	PromotionLease Capability = "promotion.lease"
	// ProviderInvoke is spending a provider invocation. It is the largest thing
	// this harness spends and the one every budget, hold, and pause is about.
	ProviderInvoke Capability = "provider.invoke"
	// ChecksExecute is running the project's configured checks. It executes
	// project-supplied commands, which is why it is its own capability rather than
	// part of reading a change: it is the one place a definition can cause
	// arbitrary project code to run.
	ChecksExecute Capability = "checks.execute"
	// ForgePublish is everything that reaches the forge and the remote: pushing a
	// run branch, opening and updating a pull request, asking for a merge, and
	// deleting the branch afterwards.
	ForgePublish Capability = "forge.publish"
	// RunStateMutate is writing the harness's own durable store: the run's record,
	// its event log, and the per-work-item counters kept beside it — the review
	// rounds an item has spent, which outlive any one run and are still the
	// harness's own bookkeeping rather than the tracker's. It is deliberately not
	// WorkItemMutate: nothing under this capability reaches the work item, and a
	// step that writes a counter here has not touched what the tracker says.
	//
	// Nearly every step needs it, and it is still named: a step that records
	// nothing about itself is a step reconciliation cannot reason about, so
	// declaring it is what makes the exceptions visible.
	RunStateMutate Capability = "run-state.mutate"
)

// The names below are the rest of what the harness authorizes, one per authority
// the inventory's rows actually tell roles apart by. They are not the pipeline's:
// no registered action requires one, and what requires them instead is the
// authorization sites the inventory lists, which ask who holds one rather than
// which role they are talking to. What they are for is that a role's authority can
// be stated in capabilities at all — a bundle built only from the delivery names
// above would say nothing about the four roles that never enter a run.
//
// The granularity is the inventory's rather than a tidier one. Where a row tells
// two roles apart, there is a name for what it tells them apart by; where it does
// not, there is not one.
const (
	// BacklogAdmit is putting new work into the backlog and taking it out again —
	// admitting, closing, retiring. It is apart from WorkItemMutate because that is
	// the boundary the harness enforces most often: the development manager may
	// build structure underneath admitted work all day and may not admit any, and
	// an item admitted by anything but the product manager is work nobody chose.
	BacklogAdmit Capability = "backlog.admit"
	// BacklogOrder is what is pulled next: priority, and parking admitted work out
	// of reach without taking it out of the queue. Order is the product manager's
	// in the same breath as admission and is still its own name, because a role
	// that may reorder without admitting is a coherent thing to write down.
	BacklogOrder Capability = "backlog.order"
	// WorkItemRepairState is correcting backlog state the records have made
	// stale: a blocked status left over from a stoppage that ended, a dependency
	// on work that closed, an attribution orphaned by an amendment to the goals.
	// It is the product manager's over her own backlog, granted by the
	// configurable-workflows design's authority-model section.
	//
	// It is apart from WorkItemMutate because its subject is not what an item
	// says but whether what the tracker records about it is still true, and apart
	// from BacklogAdmit because it is state hygiene rather than a decision about
	// scope: nothing held under it closes work, retires it, or takes it out of
	// the order, and an act under it is refused where the records do not say the
	// old state is stale.
	WorkItemRepairState Capability = "work-item.repair-state"
	// WorkDecompose is creating work underneath something already admitted. It is
	// the development manager's whole tracker authority beyond annotation, and it is
	// deliberately not BacklogAdmit: decomposition underneath an admitted parent is
	// not admission, which is the distinction the parent requirement enforces today.
	WorkDecompose Capability = "work.decompose"
	// WorkTriage is recording what was decided about work that stopped moving. Its
	// subject is a stopped run rather than the item's own fields, which is why it is
	// not WorkItemMutate: a decision nobody can find is the state triage exists to
	// leave behind.
	WorkTriage Capability = "work.triage"
	// ArtifactProductMutate and ArtifactDesignMutate are authorship of the
	// canonical documents, split the way ownership is: the brief, the goals and the
	// non-goals are the product manager's, and the designs, the specifications and
	// the decision records are the architect's.
	//
	// They are two names rather than one because one name would answer the
	// ownership check wrongly. "May this role amend an artifact?" is a question with
	// no true answer — it depends on the kind — and a vocabulary that could only ask
	// it that way would let the architect through on a goals document. The design
	// settles the eventual shape as one capability with a typed artifact-kind scope;
	// until scopes exist, these two are that scope written into the names.
	ArtifactProductMutate Capability = "artifact.product.mutate"
	ArtifactDesignMutate  Capability = "artifact.design.mutate"
	// InvariantMutate is creating, amending, or retiring an architectural
	// invariant. It is the architect's and is not folded into the design documents
	// it is extracted from: an invariant binds work that never reads the design, and
	// the harness refuses a change to one from every other role by name.
	InvariantMutate Capability = "invariant.mutate"
	// ResearchCommission is having the harness gather evidence from outside this
	// machine, and EvaluationRecord is writing down a durable recommendation about
	// an idea. Both are the product manager's today. They stay apart for the reason
	// the conversation authority already keeps them apart: one reaches outside and
	// decides nothing, the other decides nothing and is authority over what the
	// product's own record says it was advised.
	ResearchCommission Capability = "research.commission"
	EvaluationRecord   Capability = "evaluation.record"
	// ProposalRaise is handing the operator work to approve, and ConcernRaise is
	// stopping to put a question to them instead. They belong to the role that
	// decides what is admitted, and they are two names because they are the two
	// flags the conversation authority carries: a role that may propose and may not
	// stop is a different role from one that may do both.
	ProposalRaise Capability = "proposal.raise"
	ConcernRaise  Capability = "concern.raise"
	// ExchangeAsk is putting a question to another role on the inter-role ask
	// channel, and ExchangeAnswer is being put one. Neither carries authority to
	// decide anything — an ask is judgment-only and an answer resolves nothing —
	// and both are still capabilities, because whether the harness will carry a
	// question from a role, or to it, is a boundary the harness enforces.
	//
	// They are two names because the program manager's design names the two ends
	// separately; every role on the channel today holds both, which is the same
	// membership the one name used to state.
	ExchangeAsk    Capability = "exchange.ask"
	ExchangeAnswer Capability = "exchange.answer"
	// ReviewVerdict is returning the judgement a change is gated on. It is the
	// reviewer's alone, and naming it is what lets "no role but the reviewer decides
	// a verdict" and "the development manager may not override one" be the same
	// question asked twice rather than two rules kept in two places.
	ReviewVerdict Capability = "review.verdict"
	// AgentContextMutate is writing an agent's own durable memory: what it knows
	// about this project, recorded as revisions that enter its later invocations.
	// The `### Agent memory` section of `docs/designs/configurable-workflows.md`
	// requires that agent-authored memory be written only through typed context
	// actions the role contract owns, and this is the authority those actions
	// declare — so a role that may not hold it may not remember anything, whatever
	// a workflow definition or a persona says.
	//
	// Reading is deliberately not a capability beside it. What an agent knows is
	// assembled into its own prompt by the runtime, which is prompt assembly and
	// stays runtime-internal; what an operator reads is the audit history, which the
	// design settles as a CLI surface and never an agent one.
	AgentContextMutate Capability = "agent-context.mutate"
)

// The names below are the program manager's, from the capability set its design
// fixes (docs/designs/program-manager.md, "The fixed capability set"). They are
// declared here because that design names them in the registry's vocabulary and
// the vocabulary did not have them: a primitive a design names and nothing
// declares is one no bundle can hold.
//
// The first ten are the tracker writes a program manager may ask for, one per
// tracker action. They are deliberately not the product manager's and the
// development manager's names — BacklogAdmit, BacklogOrder, WorkItemMutate,
// WorkDecompose — because those are unscoped, and every one of these is scoped to
// the instance's lane: a program manager holding BacklogAdmit would hold close
// and retire with it, and one holding WorkItemMutate would hold every item in the
// tracker. A name per action is what lets the lane be a scope over each of them
// rather than a second list beside them.
const (
	// WorkItemAdmit is admitting new work to the backlog inside the lane, through
	// the same approvals.work_items door the product manager's admissions pass.
	// It is not BacklogAdmit: nothing under it closes or retires anything.
	WorkItemAdmit Capability = "work-item.admit"
	// WorkItemAttribute is recording which goal a lane item serves.
	WorkItemAttribute Capability = "work-item.attribute"
	// WorkItemUpdate is rewriting a lane item's own fields and appending to its
	// notes.
	WorkItemUpdate Capability = "work-item.update"
	// WorkItemLabel is putting a label on a lane item or taking one off — never
	// the lane's own label, which only the product manager or the development
	// manager takes off.
	WorkItemLabel Capability = "work-item.label"
	// WorkItemReprioritize, WorkItemPark, and WorkItemUnpark are what is pulled
	// next, inside the lane, at any priority.
	WorkItemReprioritize Capability = "work-item.reprioritize"
	WorkItemPark         Capability = "work-item.park"
	WorkItemUnpark       Capability = "work-item.unpark"
	// WorkItemLink and WorkItemUnlink are making a lane item wait on another item,
	// and undoing it. The reverse — an outside item made to wait on the lane — is
	// a mutation of the outside item and is not covered.
	WorkItemLink   Capability = "work-item.link"
	WorkItemUnlink Capability = "work-item.unlink"
	// WorkItemReparent is moving a lane item under a lane parent.
	WorkItemReparent Capability = "work-item.reparent"
	// WorkItemAgreementNote is having the harness add one note to a work item
	// saying the architect checked a named revision of a named document against
	// the item as it stood at a named time and found they agree
	// (docs/designs/unpublished-designs-and-admitted-work.md, section 5). It
	// writes that one note and nothing else on the item, notes are only added to,
	// and only the harness writes it, from the architect's action.
	WorkItemAgreementNote Capability = "work-item.agreement-note"
	// WorkItemFinishedNote is having the harness record that the role finished
	// a work item carried in its own conversation: one note on the item and one
	// follow-up owned by the Lead Product Manager, who closes the item or sends
	// it back (docs/designs/finished-conversation-work.md). It closes nothing and
	// writes nothing else on the item.
	WorkItemFinishedNote Capability = "work-item.finished-note"
	// OutsideObserve is recording what the role observed for an evidence entry
	// that names it as the reader, resting on a read the harness made for it
	// (docs/designs/verification-made-real.md, ruling 3). It adds one line to
	// the record of document checks and writes nothing in the tracker.
	OutsideObserve Capability = "outside.observe"
	// ReadModelRead is being handed the one read model's queries: the standing,
	// the throughput windows, the capacity state, the docket and the reports pile
	// as counts, and the other instances' status lines. It reads the record the
	// operator's surfaces are projected from, and never a surface itself.
	ReadModelRead Capability = "readmodel.read"
	// ForgeSettingsRead is having the harness read the repository's settings on
	// the forge — the target branch's protection, the rulesets that apply to it,
	// and how the repository lets changes merge — and hand back what it read. It
	// reads and changes nothing; it is what lets a role learn a setting rather
	// than ask the operator to confirm one.
	ForgeSettingsRead Capability = "forge.read"
	// LaneReportWrite is rewriting the instance's own lane report and nothing
	// else: the brief, pulled summary of where its lane stands.
	LaneReportWrite Capability = "lane-report.write"
	// StopCauseRecord is appending to the instance's own account of why runs
	// stopped and nothing else: counting the stops its pass was handed against
	// the cause each run record names, attaching the one report filed about a
	// cause, and noting a correction to it. It changes no report already filed.
	StopCauseRecord Capability = "stop-cause.record"
	// ReportFile is filing a report at one of the three severities, the pass's
	// digest to the product manager included.
	ReportFile Capability = "report.file"
	// ReportHandleAddressed is recording what became of a report addressed to
	// the role by name, from the role's own conversation, exactly as the Lead
	// Product Manager's handling records it. It reaches no other report: the
	// unaddressed pile, and a report addressed to another role, stay with the
	// role they are for. It is not BacklogAdmit, which handles any report and
	// carries admission, closing, and retiring with it.
	ReportHandleAddressed Capability = "report.handle-addressed"
	// AmendmentPropose is proposing a change to a governed document its role does
	// not own, to be decided under the owner's authority.
	AmendmentPropose Capability = "amendment.propose"
	// AmendmentDecide is approving or declining a proposed change to a document
	// the role owns, from its own conversation, under its own authority. It is
	// held by the architect over the designs, specifications, and decision records
	// and by the Lead Product Manager over the product home. Whose document a
	// proposal is follows from the document's kind rather than from anything the
	// role says, and a change to the brief or the goals that does
	// not say it is consistent with their intent is refused to both, because it
	// stays the operator's (authority-by-capability, as amended for
	// yoyodyne-ifd.437.14).
	AmendmentDecide Capability = "amendment.decide"
	// ServiceRequestRestart is writing one durable request that the supervisor
	// restart a part the services section declares. It restarts nothing itself:
	// the supervisor's pass is the only executor, and the harness the only
	// invoker.
	ServiceRequestRestart Capability = "service.request-restart"
	// PassRequest is recording one request for a program manager instance's
	// pass, which the scheduler takes at its next pull. It invokes nothing
	// itself: the scheduler is what wakes the instance, and the harness the only
	// invoker.
	PassRequest Capability = "pass.request"
	// RunRecordLandedDefect is recording, on one run whose change landed, a
	// defect traced to that change afterwards. It is the development manager's,
	// for the trial of starting developers on the cheaper model: a defect on a
	// run that started cheaper stops the trial at once. It writes one narrow
	// update to the run's record and changes no work.
	RunRecordLandedDefect Capability = "run.record-landed-defect"
	// ConfigurationWriteRoleKey is asking for one key of the project's
	// configuration to be set, checked by config.WriteRoleKey against the keys
	// the asking role decides, the value it saw, and whether the file still
	// loads (docs/designs/portable-agent-configuration.md, section 6). It is the
	// development manager's. It writes nothing to the repository itself: the
	// change lands only through a reviewed run.
	ConfigurationWriteRoleKey Capability = "configuration.write-role-key"
	// MCPRead and MCPAct are asking the harness to make an MCP call: MCPRead a
	// call to a tool the project marks read, which changes nothing outside the
	// harness, and MCPAct one to a tool it marks act, which may. They are two
	// names because the design fixes which roles may hold each
	// (docs/designs/mcp-tools-through-the-harness.md, section 1): a developer and
	// a program manager hold the read alone, and a reviewer neither. Holding one
	// reaches nothing by itself; the agent's own list in the configuration names
	// the exact tools, and internal/mcpcall makes, checks and records every call.
	MCPRead Capability = "mcp.read"
	MCPAct  Capability = "mcp.act"
)

// declared is every capability this repository has, in the order above. It is
// the list Known answers from, so adding a constant without adding it here
// leaves the constant unusable rather than silently half-declared — which the
// package's own test is what catches.
var declared = []Capability{
	WorkItemRead,
	WorkItemMutate,
	RepositoryRead,
	RepositoryList,
	RepositorySearch,
	RepositoryAsk,
	LogRead,
	RunInspect,
	RunVerify,
	RunRecover,
	HealthObserve,
	HealthFollow,
	WorktreeMutate,
	TargetBranchMutate,
	PromotionLease,
	ProviderInvoke,
	ChecksExecute,
	ForgePublish,
	RunStateMutate,
	BacklogAdmit,
	BacklogOrder,
	WorkItemRepairState,
	WorkDecompose,
	WorkTriage,
	ArtifactProductMutate,
	ArtifactDesignMutate,
	InvariantMutate,
	ResearchCommission,
	EvaluationRecord,
	ProposalRaise,
	ConcernRaise,
	ExchangeAsk,
	ExchangeAnswer,
	ReviewVerdict,
	AgentContextMutate,
	WorkItemAdmit,
	WorkItemAttribute,
	WorkItemUpdate,
	WorkItemLabel,
	WorkItemReprioritize,
	WorkItemPark,
	WorkItemUnpark,
	WorkItemLink,
	WorkItemUnlink,
	WorkItemReparent,
	WorkItemAgreementNote,
	WorkItemFinishedNote,
	OutsideObserve,
	ReadModelRead,
	ForgeSettingsRead,
	LaneReportWrite,
	StopCauseRecord,
	ReportFile,
	ReportHandleAddressed,
	AmendmentPropose,
	AmendmentDecide,
	ServiceRequestRestart,
	PassRequest,
	RunRecordLandedDefect,
	ConfigurationWriteRoleKey,
	MCPRead,
	MCPAct,
}

// All is every capability this repository declares, in declaration order.
func All() []Capability {
	return slices.Clone(declared)
}

// Known reports whether this is a capability the repository declares. Anything
// else is refused where a registry is built, which is the whole of what stops a
// name arriving from outside trusted code.
func (c Capability) Known() bool {
	return slices.Contains(declared, c)
}

func (c Capability) String() string {
	return string(c)
}

// NotTools is every capability whose operation no conversation or run request
// invokes, with why: the harness's own acts, and outputs that are not requests.
// Every other capability is a tool, which is what an agent block's tools list
// may name (internal/config/agenttools.go); toolcatalog.Excluded is this list,
// and its test holds every capability to exactly one of a descriptor or an
// entry here.
var NotTools = map[Capability]string{
	WorktreeMutate:     "a delivery run operation, never a conversation tool",
	TargetBranchMutate: "integration belongs only to the harness",
	PromotionLease:     "promotion lease belongs only to the harness",
	ProviderInvoke:     "the harness invokes roles; no role may invoke another",
	ChecksExecute:      "commands and gate evidence are never conversation tools",
	ForgePublish:       "publishing and pushing belong only to the harness",
	RunStateMutate:     "durable runtime bookkeeping, never requested by a role",
	ReviewVerdict:      "a run's output, never a tool request",
	InvariantMutate:    "the invariant CLI, not a conversation request",
	ExchangeAnswer:     "the harness invokes an advisory answer, not a requested action in the answering reply",
}

// Tool reports whether this is a capability a role asks for as a tool: one the
// repository declares and NotTools does not list.
func (c Capability) Tool() bool {
	_, not := NotTools[c]
	return c.Known() && !not
}
