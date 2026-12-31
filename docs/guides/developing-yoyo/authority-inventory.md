---
id: authority-inventory
kind: guide
title: The authority inventory
covers:
    - internal/authority
checked_at: 1db5b2a97e88e38d7ebf9c267acd5e85d6393b4a
built: built
parent: checks
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-12T00:00:00Z
    reason: 'Moved out of docs/authority-inventory.md, with the rows from protectedpath.set to the end in authority-inventory-runs.md, so that each file can be read whole (yoyodyne-9hg1.7). The text is moved word for word, with this opening paragraph added, its links repointed, and the sentence saying which tables internal/authority reads naming both files.'
---
# The authority inventory

Part of: overview > checks

For someone changing yoyo itself, and for anyone re-expressing what a role may
do. It answers where the harness enforces role authority, which role each check
binds and what it refuses, and how `internal/authority` and
`internal/rolecapability` hold that list to the code. The inventory's table
begins here and runs to `amendment.operator-decides`; the rows from
`protectedpath.set` to the end are in
[the rest of the authority inventory](authority-inventory-runs.md), under the
same column headings, and
what the sweep finds that is deliberately not listed is in [not an authority
check](not-authority-checks.md).

This is every place the harness enforces role authority, named one row at a
time: where the check lives, which role it binds, and what it refuses. It is the
statement of what is true today rather than a design for what should be true,
and the point of writing it down is that nothing can be re-expressed as
capabilities before what exists has been stated. The capability vocabulary in
`internal/capability` says as much in its own words: the full inventory belongs
to the authority workstream, derived from what the harness actually authorizes
rather than from what looks tidy in advance.

A role here is one of the six the harness has —
Lead Product Manager, architect, development manager, developer, reviewer, and
[program manager](../../designs/program-manager.md) — and a
row's **Binds** column names whose authority the check enforces. Some rows bind
*the harness*: a guard that stops the harness itself doing two of something at
once, or doing one of them where no agent can reach it, is authority in the same
sense and belongs in the same list.

## How this stays true

`internal/authority` reads the table below, the rest of its rows in [the rest
of the authority inventory](authority-inventory-runs.md), and the table in [not
an authority check](not-authority-checks.md), and holds them against
the code, under `make test`, so this is a check rather than a document somebody
remembers to update. Each failure names the file and line of the row it is
about, and a missing file fails the check rather than reading as an empty table.
It fails in four ways:

- a row naming a file that is not there, or a declaration that file no longer
  declares — which is a listed check that moved or was renamed;
- a place in the code that looks like an authorization site and is in neither
  table — which is a new check nobody listed;
- an exemption for something the sweep no longer finds, which is a sentence that
  has stopped being true;
- one declaration in both tables, which is two answers to one question.

What the sweep looks for is deliberately narrow, and it is a floor rather than a
fence. It finds a function that names a role and constructs a refusal, anything
whose declared name carries `authoriz` or `authorit`, and the three boundaries
that bind a role without ever naming one: `protect`, `independen`, and `lease`.
A check that does none of those things is caught by a reviewer and not by this,
which is the same bargain the coined-terms register makes and for the same
reason: no deterministic rule tells an authorization site from an ordinary
refusal, so the mechanical part covers what it can and says so.

The inventory is broader than the sweep. Several rows below — the contracts, the
grant marker, the promotion under lease — are listed and pinned without the
sweep finding them, because listing is what makes them reviewable and pinning is
what stops them moving silently.

## What re-expresses it

[`internal/rolecapability`](../../../internal/rolecapability/rolecapability.go) is this
document said once more, in capabilities rather than in role names: six bundles,
one per role, built from the vocabulary
[`internal/capability`](../../../internal/capability/capability.go) declares. It is held
to the inventory by a table that answers every row here with the capability
question that row becomes, or with the reason there is not one. A row added below
and left unanswered fails that check, which is what stops the re-expression
quietly falling behind the thing it re-expresses.

The rows that turn on a role's identity now read their answer out of it rather
than naming a role: which role owns a kind of document
(`artifact.owner`, `artifact.authorize`, `artifact.unauthorized-revisions`, and
the three store rows underneath them), which may change an invariant
(`invariant.authorize` and everything routed through it), what a role may ask for
in a conversation (`conversation.authority-derived`, which the rest of the
conversation rows read through), and whose judgement gates an integration
(`review.policy`). Every other row is answered in that table with the reason a
bundle cannot express it — a contract's prose, a path gate, the separation of two
invocations, which tools a role may use, or an authority no role holds at all — and those rows
still name what they name.

Two capabilities belong to no role. The promotion lease and the branch it admits a
move onto are the harness's, as `promotion.lease`, `run.integrate-under-lease`,
and `converge.catch-up-under-lease` below already say and as
[`one-promotion-per-target-branch`](../../decisions/invariants/one-promotion-per-target-branch.md)
requires: no agent performs a promotion, so no role's bundle confers one.

## What holds the separation rules

Three of the rows below enforce a rule about two things rather than about one
role: the reviewer is never the author, two demonstrably independent provider
invocations gate an integration, and the roles that authorize a promotion cannot
perform one. Each is true today because of where Go control flow puts things —
`review.independent-invocation`, `run.independent-invocations`, and the three
lease rows — and none of that survives a sequence read out of a file.

[`internal/separation`](../../../internal/separation/separation.go) is those rules
written as named policies over the same vocabulary the bundles are written in,
held against whatever topology a workflow definition chooses. The `separation.*`
rows below are those policies, and `workflow.separation-at-compile` is where a
definition meets them. They do not replace the rows they come from: those bind
the one sequence the harness runs, and these bind every sequence a definition
could ask for.

## The inventory

| Check | Binds | File | Declaration | Refuses |
| --- | --- | --- | --- | --- |
| conversation.tool-grant | every role | `internal/chat/tool.go` | `auditTool` | A request for a tool whose required capabilities the shipped bundle does not grant. The request is audited before the handler runs; a failed outcome audit withholds returned evidence. Descriptors and personas grant nothing. `log.read` belongs to the development manager and the program manager, with named operational records, byte caps and a cursor or a time window as bounds. `repository.search` belongs to the program manager alone, and needs `repository.read` and `repository.list` beside it because it is asked for in the same block. `repository.ask`, one question answered by the reading helper in the `yoyodyne-reading-helper` block, belongs to the Lead Product Manager, the architect, and the program manager, and spends a provider call on the lightest model under the same permission as any other. `run.inspect` belongs to the architect, the development manager, and the program manager, and `run.verify` to the development manager and the program manager; both also refuse a program manager instance whose lane is not factory-flow. `health.observe` and `health.follow` belong to the architect, the development manager, and the program manager, and refuse a program manager instance whose lane is not factory-flow in the same way. `run.recover` belongs to the development manager alone. `mcp.read` and `mcp.act` share the `yoyodyne-mcp` block: the Lead Product Manager, the architect, and the development manager hold both, a program manager and a developer hold `mcp.read` alone, and a reviewer neither. Each call is recorded under the one its tool's class names, the class the project gave the tool, and which tools an agent may name is its own configured list, which `internal/mcpcall` checks call by call. A developer run asks in the same block during its attempt, and is held to `mcp.read` by `mcp.developer-caller`. |
| run.tool-grant | the developer, the reviewer | `internal/orchestrator/tools.go` | `(*activeRun).runTool` | A run reply asking for a tool its role does not hold, or more requests than its descriptor allows. Reports and amendments are audited before recording them and again once performed or refused. |
| review.tool-grant | the reviewer | `internal/orchestrator/branchreview.go` | `(BranchReviewer).collectReports` | A report block from a branch review without the reviewer's shipped tool grant, or more requests than the descriptor bounds. Both ends of the request are audited on the review's event stream. |
| conversation.authority-table | every role | `internal/chat/role.go` | `authorities` | Anything a role's row does not carry. The table is the whole of what each role may ask for in a conversation, in Go so that a persona cannot widen it. |
| conversation.authority-derived | every role | `internal/chat/role.go` | `buildAuthorities` | Reading the table above off anything but the role-capability registry. Every flag on a row is one capability the role holds, the tracker actions are the operations whose capability it holds, and the parent requirement is decomposition without admission — so what a role may ask for in a conversation and what a role may do are one statement rather than two that can drift. |
| conversation.authority-held | every role | `internal/chat/role.go` | `AuthorityHeld` | Reading what an agent filling a [role definition](../configuration/configuration-roles.md#protected-role-definitions) may ask for off its role's name: its row is derived from the definition's tool set — the shipped role's bundle with the definition's additions and without its removals — by the same derivation as the table, so a definition can narrow a row and, because the loader refuses every addition its shipped role may not hold, never widen one. The contract, the title, and what the role owns stay the shipped role's. |
| role-definition.activated-binding | every role | `internal/config/roles.go` | `(*Resolved).bindRoleDefinitions` | An agent taking a role definition's tool set unless the activation record says a person activated the definition's exact content from the file it now sits in. Binding and that check are one step: a loader handed no record refuses every agent naming a definition, so no reader of the configuration can bind one without asking, and one nobody activated, one amended since, or one whose file moved refuses the configuration whole. The role commands read the definitions and bind no agent, which is how a person activates one. |
| conversation.authority-limited | every role | `internal/chat/role.go` | `authorityLimited` | A conversation whose agent's [tools key](../configuration/configuration-roles.md#narrowing-one-agents-tools) narrowed its tools or lowered their limits being told, or held to, its role's whole row: the row is derived from the agent's own set by the same derivation as `AuthorityHeld`, and the tools section it carries describes each tool at the limit the agent is held to, which the configuration refuses above the tool's own. |
| conversation.role-is-known | every role | `internal/chat/role.go` | `AuthorityFor` | A role the table has no row for: it has no contract to send and no statement of what it may ask for. |
| conversation.session-opens | every role | `internal/chat/chat.go` | `(Options).validate` | Opening a conversation at all for a role the table has no row for. |
| conversation.authorize-reply | every role | `internal/chat/role.go` | `(*Session).authorize` | A parsed reply's document writes, proposals, concerns, research queries, evaluation, repository reads, ask, memory writes, restart request, stop causes, pass request, changes proposed to other roles' documents, configuration write, read-model query, or tracker actions that the role has no authority for. Nothing in the block is carried out. The repository block is the management roles' — the roles holding both `repository.read` and `repository.list` — so a developer's or a reviewer's conversation that names a path is refused here. A search in that block is refused here too unless the role also holds `repository.search`, which the program manager alone holds, so nothing in the block is read. The reading helper block, `yoyodyne-reading-helper`, is refused the same way to a role not holding `repository.ask` — the development manager, the developer, and the reviewer — so no question is put to the helper and no provider call is made. The memory block is refused the same way to a role not holding `agent-context.mutate`, and what passes here is still written through `agent-context.authorize` below. The lane report block is refused the same way to a role not holding `lane-report.write`, which is the program manager alone, whether or not the block could be read, so nothing is written. The restart block is refused the same way to a role not holding `service.request-restart`, which is the program manager's alone; what passes is recorded as a request and nothing more. The stop causes block is refused the same way to a role not holding `stop-cause.record`, which is the program manager's alone; what passes counts only the stops the pass was handed, against the cause the harness read off each run record, and files a cause's report only where the cause is owed one. The pass request block is refused the same way to a role not holding `pass.request`, which is the Lead Product Manager's alone; what passes is recorded as a request the scheduler takes at its next pull, and nothing is invoked from the conversation. The configuration write block, `yoyodyne-config-write`, is refused the same way to a role not holding `configuration.write-role-key`, which is the development manager's alone; what passes is checked by `config.WriteRoleKey`, which refuses every other role again, and nothing is written to the repository. The MCP block is refused the same way to a role holding neither `mcp.read` nor `mcp.act`, so nothing in it is called; what passes is checked call by call against the agent's own configured list by `internal/mcpcall`. |
| conversation.authorize-refused-block | every role | `internal/chat/refusedblock.go` | `(*Session).refusedBlockAuthority` | A block the harness could not read, or that failed a check before anything was recorded, of a kind the role holds no authority for: a memory block from the developer or the reviewer, for instance, read off the same grants `conversation.authorize-reply` reads. It refuses the whole reply, as a readable block of that kind is refused, so a block's being unreadable never turns a refusal of the reply into a refusal of the block alone. |
| conversation.tracker-action | every role | `internal/chat/role.go` | `(Authority).MayAct` | A tracker action outside the role's own list; one unauthorized action refuses the whole block. The `needs-design` label is put on by `label` or by a creation's `labels`, so only the Lead Product Manager, the development manager, and a program manager inside its lane can put it on in conversation; the architect, the developer, and the reviewer hold neither action. Nothing here lets the architect change an item, so she cannot take it off; the harness does when her design answering the item lands (`(documentItemRecorder).liftDesignHolds` in `internal/orchestrator/needsdesignlift.go`), and the development manager does where that write failed. A developer's raise puts it on through its run (`(*activeRun).returnForDesign`), and the harness makes that write. |
| ownership.operator-routing | every role | `internal/ownership/ladder.go` | `CheckOperatorRouting` | Naming the operator for a reason not on his closed list (`OperatorReasons`), in an escalation, a report handling, or an ask; the refusal names the rung of the escalation ladder the role uses instead (`Rung`). |
| conversation.escalation-ladder | the development manager | `internal/chat/triage.go` | `(TrackerAction).escalationProblems` | An `escalate` decision naming a role that is not a rung above the development manager, one naming the operator (or naming nobody, which names him) without a closed-list `operator_reason` or a `hand` from the closed set of capabilities the harness lacks (`ownership.HandNeeds`), one carrying both, and a target, reason, or hand on any other decision. That decision is refused on its own, nothing is recorded for it, and the item is not blocked; the rest of the block is carried out. |
| triage.escalation-target | the development manager | `internal/runstate/triagedecision.go` | `escalationProblems` | A durable triage decision, on the item's triage record (`(TriageDecision).Validate`) or on the run's own record (`(RecordedStopDecision).Validate`), recording an escalation target that is not a rung above the development manager, an operator reason off the closed list, a hand off its closed set, more than one of a target, a reason, and a hand at once, or any of them on a decision other than `escalate`. |
| conversation.contract | every role | `internal/chat/role.go` | `SystemPrompt` | A configured persona standing in for the contract: the contract is sent verbatim and first on every turn, including a resumed one, and the persona only ever follows it. |
| conversation.contract.product-manager | the Lead Product Manager | `internal/chat/chat.go` | `productManagerContract` | Anything outside what the Lead Product Manager owns — the brief, the goals, and what is admitted to the backlog and in what order. |
| conversation.contract.architect | the architect | `internal/chat/role.go` | `architectContract` | Writing a document other than through the typed write, which the harness confirms under the approval policy or the operator approves where that policy is not automatic, writing one it does not own, deciding product intent, and decomposing work; the architect proposes upstream changes instead. |
| conversation.contract.development-manager | the development manager | `internal/chat/role.go` | `developmentManagerContract` | Admitting work, reordering the backlog, closing or retiring an item, and overriding a reviewer's verdict. |
| conversation.contract.developer | the developer | `internal/chat/role.go` | `developerContract` | Describing a conversation as though it implemented, changed, or verified anything: there is no worktree and no run here. |
| conversation.contract.reviewer | the reviewer | `internal/chat/role.go` | `reviewerContract` | Describing a conversation as though it approved, rejected, or gated anything: there is no change here and no verdict. |
| conversation.contract.program-manager | the program manager | `internal/chat/role.go` | `programManagerContract` | Writing code, closing or retiring anything, recording a triage decision or crossing a cap, issuing or settling a directive, and writing any document; what it wants outside its lane it says for the Lead Product Manager to decide. |
| conversation.lane-scope | the program manager | `internal/chat/lane.go` | `(*Session).refuseOutsideLane` | What the block alone shows is outside the lane, refused whole before anything runs: any lane-scoped tracker action — admitting, attributing, updating, labelling, reparenting, reprioritizing, parking, unparking, linking, unlinking — from an instance configured with no lane; a `label` removing the instance's own lane label; and a `create` carrying out a directive. |
| conversation.passages-on-create | the program manager | `internal/chat/passageserving.go` | `refusePassages` | A `create` naming `passages`, the agreed passages of documents the work serves, from a role that may create work and may not use `serves`. The whole reply is refused before anything runs, so the item is not created without them. Only the Lead Product Manager and the development manager hold `serves`, through `work.decompose`; a role that may not create at all is refused by `conversation.tracker-action` first. |
| conversation.lane-at-act | the program manager | `internal/chat/lane.go` | `(*Session).laneRefusal` | A lane-scoped tracker action on an item that does not carry the lane label at the moment of the act, read from the tracker as the action runs, so a listing that has moved does not widen the lane; an item the tracker would not describe counts as outside it. A `link` making an outside item wait on a lane item is refused this way, and so is a `reparent` or a `create` naming a parent outside the lane. A `create` is never refused for the label: it carries the lane label in the write that admits it. |
| conversation.addressed-handling | the architect, the development manager, the program manager | `internal/chat/report.go` | `(*Session).refuseUnaddressedHandling` | A `handle` from a role that holds `report.handle-addressed` and not `backlog.admit`, of a report that is not addressed to that role by name: one addressed to another role, or to none, is refused before anything is written, read off the report as the pile holds it. The program manager's grant is the role's and not a lane's: any instance may handle a report addressed to the program manager role whatever item it names, and the handling names the instance that recorded it. Such a role is not delivered the unaddressed pile either. A handling by such a role that records a missing capability is refused as well (`recordReportHandling`), because the defect it leaves is the Lead Product Manager's to admit and a handled report is not offered to her. |
| conversation.finished-own-item | the architect, the development manager | `internal/finishedwork/finishedwork.go` | `Record` | Recording an item as finished by a role that does not hold `work-item.finished-note`, the Lead Product Manager included, who closes the item instead; and an item that is not carried in the acting role's own conversation, one already closed, or one already recorded finished and still waiting, refused before anything is written, read off the item and the follow-ups as they stand. It is reached from the `finished` tracker action, which `work-item.finished-note` grants, and from a recurring pass's `left` entry carrying `"waits_on":"close"`, which is that role's own pass. Recording it closes nothing: only the Lead Product Manager closes the item or sends it back. |
| conversation.admission-gate | the Lead Product Manager, the program manager | `internal/chat/tracker.go` | `(*Session).admissionRefusal` | A `create` that would admit work where the project asks about every item, or where the goal it names is not one the operator approved. Decomposition underneath an admitted parent is deliberately not admission. A program manager's lane creation that this gate would refuse is put to the operator as a proposal naming the lane instead, and is admitted only on their approval. |
| conversation.parent-required | the development manager | `internal/chat/role.go` | `(*Session).authorize` | A `create` or `reparent` naming no parent, which is the boundary between decomposing admitted work and admitting new work. |
| conversation.observed-own-evidence | the Lead Product Manager, the architect, the development manager, the program manager | `internal/chat/observed.go` | `(*Session).recordObserved` | An `observed` for an evidence entry the document on the target branch does not name, for one that is not outside evidence or names another role as its reader, and one resting on a read this conversation's own record does not hold as carried out for the role; each refused before anything is written. `outside.observe` grants the action, which adds one line to the record of document checks and changes no document and no work item. |
| conversation.repair-is-stale | the Lead Product Manager | `internal/backlogrepair/backlogrepair.go` | `Judge` | A `repair` of state the records do not say is stale: a status with unfinished work behind it, a dependency the tracker does not hold as closed, an attribution that still resolves. The correction rests on the records read at the moment of the act rather than on the listing the request was written against. |
| conversation.repair-hold | the Lead Product Manager | `internal/backlogrepair/backlogrepair.go` | `heldFor` | Any `repair` of an item somebody still has to release — a stoppage nobody has decided about, a change that exists only on a preserved branch, an active directive that pauses the work it affects. Such state is reported with the reason restated and never corrected, and holds that could not be read hold every item. |
| conversation.escalation-is-reported | the development manager | `internal/chat/triage.go` | `(*Session).refuseUnreportedEscalations` | A triage escalation carrying no report at warning severity or above, in its reply or filed earlier in the same message, refused alone while the rest of the reply is carried out, so an item is never left blocked by a decision nobody was told about. |
| conversation.triage-run-belongs-to-item | the development manager | `internal/chat/triage.go` | `(*Session).refuseTransposedStoppage` | A triage decision whose named run was made for another work item. |
| dashboard.person-act | the operator, from the dashboard | `internal/dashboard/acts.go` | `missingGrant` | An approve, decline, answer, or ask from the dashboard by a person who does not hold the grant the decision needs — `own-intent` for a document, proposed work, or a role's question, `decide-amendments` for a proposed change, with `own-intent` beside it for a change to a document the Lead Product Manager owns. A session holding the shared token resolves to nobody and is refused every act before this is asked. |
| sidestream.no-action | every role | `internal/sidestream/sidestream.go` | `Permits` | Everything a side conversation might ask for beyond reading the tracker and the evidence its role was given: a work-item mutation, an admission, a reorder, a decomposition, a triage decision, a proposal, a concern, research, an evaluation, an ask, and a memory write. A side thread judges and drafts, and every intent it forms is ratified by the main thread through its own single-threaded path. |
| conversation.side-stream-narrows | every role | `internal/chat/sidestream.go` | `(Authority).OnSideStream` | A role's own conversation authority, on a side thread, reduced to what a side thread holds. Every answer is the role's answer *and* the side thread's, so the narrowing can only take authority away — and the per-agent knob that chooses side threads at all selects behavior and never authority. |
| sidestream.side-thread-contract | every role | `internal/sidestream/contract.go` | `SideThreadContract` | Any action from a side thread: it judges, answers, reads, and drafts, and every intent it forms is ratified by the main thread. What it promises is best effort until that ratification, and the surface carrying its answer says so. |
| sidestream.reply-carries-no-authority | every role | `internal/sidestream/contract.go` | `ReadReply` | A side thread's reply carrying any harness block but its own draft, whole, whether or not the role read the contract. The turn is spent and the prose survives; nothing the block asked for happens. |
| sidestream.side-prompt | every role | `internal/chat/sidestream.go` | `SidePrompt` | The role's own conversation contract standing in on a side thread: what is sent is who the role is and the side thread's boundary, not the blocks and authority the main thread has. |
| conversation.crossing-is-justified | the development manager | `internal/chat/triage.go` | `(TrackerAction).crossingProblems` | A `cross` decision carrying no reason, or naming no cap or one nothing bounds, and a `budget` on any other decision. The justification is what reaches the operator, so a crossing without one is refused outright rather than recorded weakly. |
| triage.delegated-crossing | the development manager | `internal/runstate/triageoverride.go` | `(*TriageStore).CrossCap` | A crossing by any role but the development manager, one past `MaxDelegatedCapCrossings` for the item, one on an item that already has `MaxRoleCapRaises` raises in all, one that would clear a budget or raise it by more than a step, and one carrying no reason. The refusal past the bound names the Lead Product Manager, who grants raises past it. |
| triage.lead-grant | the Lead Product Manager | `internal/runstate/triageoverride.go` | `(*TriageStore).GrantCap` | A grant while the development manager has used fewer than `MaxDelegatedCapCrossings` raises of the item, one past `MaxLeadCapGrants` for the item, one on an item that already has `MaxRoleCapRaises` raises in all, which says ten is the limit no role may pass, and one carrying no reason. Only the Lead Product Manager's conversation is wired with it, and the `grant` action asks for the capability only she holds. |
| triage.override-is-the-operators | the operator | `internal/runstate/triageoverride.go` | `(*TriageStore).Override` | An override arriving with a delegated crossing on it, which would take the bounded path through the unbounded one. |
| triage.crossing-record | the development manager | `internal/runstate/triageoverride.go` | `(TriageOverride).Validate` | The same demand made of the durable record, so a crossing hand-edited to name another role, to clear a budget, or to argue nothing is refused as the record is read rather than only as it is written. |
| exchange.ask-authority | every role | `internal/chat/exchange.go` | `refuseUnauthorizedAsk` | An ask from a role not holding `exchange.ask`, an ask a role puts to its own role, and an ask put to a role not holding `exchange.answer`. |
| exchange.asking-contract | the asking role | `internal/exchange/contract.go` | `AskingContract` | An ask that is anything but judgment-only, decisionless, and durably recorded. |
| exchange.answering-contract | the answering role | `internal/exchange/contract.go` | `AnsweringContract` | Any authority in an answer: an answer admits nothing, orders nothing, edits nothing, and resolves nothing. |
| exchange.answer-carries-no-authority | the answering role | `internal/exchange/exchange.go` | `ReadAnswer` | An answer carrying any harness block at all, whole, whether or not the answering role read the contract. |
| exchange.answering-prompt | the answering role | `internal/chat/exchange.go` | `AnsweringPrompt` | The role's own conversation contract standing in here: what is sent is who the role is and the boundary, not blocks and authority that do not exist in an exchange. |
| exchange.evidence-access | both parties to an exchange | `internal/exchange/evidence.go` | `(Evidence).Resolve` | Supplying a round with anything but a named record of a kind the design lists, of this product, read by the harness: an agent's memory, a credential, a token, a provider's session, a conversation's history, another product's record, a kind nobody supplies, and a turn of a conversation neither party's role holds are refused naming the boundary, and nothing supplied grants either role any authority. |
| artifact.owner | the Lead Product Manager, the architect | `internal/artifact/ownership.go` | `Owner` | A kind of document nobody owns: an unknown kind has no owner rather than a default one. |
| artifact.authorize | every role | `internal/artifact/ownership.go` | `Authorize` | Creating, amending, superseding, or retiring an artifact by any role but the one that owns its kind. |
| artifact.unauthorized-error | every role | `internal/artifact/ownership.go` | `ErrUnauthorized` | What every refused artifact mutation returns, so a caller can tell refused authority from a malformed document. |
| artifact.unauthorized-revisions | every role | `internal/artifact/ownership.go` | `UnauthorizedRevisions` | Reports rather than refuses: a revision recorded under a role that does not own the document, read from the changed line of a short header, or from every entry of a header in the older long form. Refusing would drop the document and everything that names it, so this is a named problem instead; it stands until the owner's next write records the owner on the changed line, and the earlier entry stays in the file's Git history. |
| artifact.write-authorize | every role | `internal/artifact/write.go` | `(Write).Authorize` | A document written from a conversation by a role that does not own its kind, or by a role that owns no document at all, read off the same ownership table `artifact.authorize` reads; it refuses the whole reply before any of it is confirmed under policy or put to the operator. |
| artifact.check-write | every role | `internal/artifact/write.go` | `(Store).CheckWrite` | A document write refused before it is confirmed under policy or put to the operator: an unreadable shape, a kind the role does not own, a directory other than the home its kind is filed in, a revision of a document another role owns or that has ended, and a creation over an id something already answers to. A document confirmed under an automatic policy, and one the operator approves where a reviewed run can land it, is prepared by the same ownership-checked code and lands only through a reviewed run that may change that one file; where no run can land it, the operator's approval writes it through `artifact.create` or `artifact.amend`. |
| artifact.create | every role | `internal/artifact/store.go` | `(Store).Create` | A creation the owner did not make; the authority is checked before anything reaches the filesystem. |
| artifact.amend | every role | `internal/artifact/store.go` | `(Store).Amend` | An amendment the owner did not make. |
| artifact.prepare-create | every role | `internal/artifact/store.go` | `(Store).prepareCreate` | Preparing a creation under a role that does not own its kind, before either a direct write or a reviewed publication. |
| artifact.prepare-amend | every role | `internal/artifact/store.go` | `(Store).prepareAmend` | Preparing an amendment under a role that does not own the existing document, or amending one that has ended. Both direct writes and reviewed publications use this check. |
| artifact.confirm-under-policy | the Lead Product Manager, the architect | `internal/artifact/publication.go` | `(Store).PrepareConfirmation` | Confirming a write outside its owner's authority or its kind's home. Automatic confirmation also requires the kind's automatic approval policy. A document of the product's intent is never confirmed by policy: a creation or revision its owner recorded as consistent with intent, with a directing work item, is approved as the Lead Product Manager's own, and any other is the operator's whatever the setting. Other policies retain human confirmation. |
| artifact.prepare-approval | the Lead Product Manager, the architect | `internal/artifact/publication.go` | `(Store).PrepareApproval` | Preparing a document the operator approved outside its owner's authority or its kind's home, through the same checks as `artifact.confirm-under-policy`. It answers to no approval setting, because a person decided it, and records the operator rather than the harness as its approver; the candidate lands only through a reviewed run. |
| artifact.delegated-approval | the Lead Product Manager | `internal/artifact/approval.go` | `(Artifact).approvalProblems` | An approval recorded as the Lead Product Manager's on any revision but one she recorded herself, on a document of the product's intent, as consistent with intent with the directing work item opening its reason; also one naming an approval policy, and one whose own reason does not open with that item. It is refused as the file is read, so a hand-edited approval cannot claim the authority the operator delegated to her. |
| artifact.identify | every role | `internal/artifact/identity.go` | `(Store).Identify` | An identity revision of a goals document the owner did not make; also refused is a body that changes anything but the identifiers goal entries open with. |
| artifact.supersede-or-retire | every role | `internal/artifact/store.go` | `(Store).end` | Superseding a document in place under a role that does not own it. |
| artifact.retire | every role | `internal/artifact/history.go` | `(Store).Retire` | Retiring a document into the history folder under a role that does not own it; the authority is checked by `artifact.prepare-retire` before anything reaches the filesystem. |
| artifact.prepare-retire | every role | `internal/artifact/history.go` | `(Store).prepareRetire` | Preparing a retire under a role that does not own the document, of one that has ended or is already in the history folder, of the overview, or of a document files outside the history folder still link to. Both direct writes and reviewed publications use this check. |
| artifact.settle | every role | `internal/artifact/outcomes.go` | `(Store).Settle` | Recording what became of a document's open edits under a role that does not own it; the authority is checked by `artifact.prepare-settle` before anything reaches the filesystem. |
| artifact.prepare-settle | every role | `internal/artifact/outcomes.go` | `(Store).prepareSettle` | Preparing the outcomes of a document's open edits under a role that does not own the document, for one that has ended, or for an edit that is not open. Both direct writes and reviewed publications use this check. The owner's word is enough whatever the approval setting, because what became of an edit is the owning role's to say, and no approval is recorded. |
| invariant.authorize | every role | `internal/invariant/invariant.go` | `Authorize` | Creating, amending, or retiring an architectural invariant by any role but the architect. |
| invariant.unauthorized-error | every role | `internal/invariant/invariant.go` | `ErrUnauthorized` | What every refused invariant mutation returns. |
| invariant.revision-authorized | the architect | `internal/invariant/invariant.go` | `(Revision).Validate` | A recorded revision naming a role that is not the architect, so the authority a change was made under is checkable afterwards rather than merely intended. |
| invariant.create | every role | `internal/invariant/store.go` | `(Store).Create` | A new invariant from any role but the architect. |
| invariant.amend | every role | `internal/invariant/store.go` | `(Store).Amend` | An amendment from any role but the architect. |
| invariant.retire | every role | `internal/invariant/store.go` | `(Store).Retire` | A retirement from any role but the architect. |
| invariant.prepare-create | every role | `internal/invariant/store.go` | `(Store).PrepareCreate` | Preparing a new invariant, written nowhere, for any role but the architect; it is what `invariant.create` writes and what a reviewed run is handed for an invariant written from her conversation. |
| invariant.prepare-amend | every role | `internal/invariant/store.go` | `(Store).PrepareAmend` | Preparing an amendment, written nowhere, for any role but the architect, or of a retired invariant; it is what `invariant.amend` writes and what a reviewed run is handed for an amendment written from her conversation. |
| artifact.prepare-invariant | every role | `internal/artifact/invariantwrite.go` | `(Store).prepareInvariant` | An invariant written from a conversation by any role but the architect, and one outside the invariants directory's form: a body other than its two sections, a section revision, a supports list, a directory other than the invariants directory itself, a creation over an id an artifact or invariant answers to, or a revision that changes nothing. `artifact.check-write`, `artifact.confirm-under-policy` and `artifact.prepare-approval` route an invariant write through it. |
| artifact.record-invariant | every role | `internal/artifact/invariantwrite.go` | `(Store).RecordInvariant` | Writing into the checkout an invariant the operator approved where no reviewed run can land it, through `artifact.prepare-invariant` and then `invariant.create` or `invariant.amend`. |
| agent-context.authorize | every role | `internal/agentcontext/agentcontext.go` | `Authorize` | A memory write by a role whose bundle does not hold `agent-context.mutate`: the Lead Product Manager, the architect, the development manager, and the program manager keep a memory of their own, and the developer and the reviewer keep none, because accumulation and independence cannot live in one identity. |
| agent-context.unauthorized-error | every role | `internal/agentcontext/agentcontext.go` | `ErrUnauthorized` | What every refused memory write returns, so a caller can tell refused authority from a malformed revision or a spent budget. |
| agent-context.merge-through-the-one-door | every role | `internal/agentcontext/merge.go` | `(Conclusion).Conclude` | A side conversation's merge back that skipped the memory machinery: the merge composes a revision and hands it to `Remember`, so it is refused, redacted, budgeted, and audited exactly as any other write, and a role that keeps no memory merges nothing whatever its side thread found out. Concluding is one call that merges and then records the stream as ended, in that order — which is the pairing offered rather than a boundary enforced, because `runstate.SideStreamStore.Save` stays reachable and the store cannot reach this package to refuse it. It is not `sidestream.no-action` weakened: a side thread still may not ask for a memory write, and this is the harness writing when the thread has already ended. |
| amendment.decide-under-owner | every role | `internal/amendment/decision.go` | `(Proposal).Decide` | A decision taken under any authority but the owning role's; the authority follows from the document rather than being supplied. |
| amendment.decide-as-owner | the Lead Product Manager, the architect | `internal/amendment/decision.go` | `(Proposal).MayDecideAsOwner` | A role deciding a proposed change to a document it does not own, or to the brief or the goals where the proposal does not say it is consistent with their intent, which stays the operator's. The conversation's `amendment` action asks it before writing, and `(*runstate.AmendmentStore).Decide` asks it again of every owner's decision it records. |
| amendment.operator-decides | every role | `internal/cli/amendment.go` | `decideAmendment` | An operator naming the authority a change is decided under: it is the artifact's owner and is never asked for, so a design change cannot be decided under the Lead Product Manager's authority. |
