---
id: workflow-diagrams
kind: design
title: 'A picture of the workflow drawn from the configuration: the roles, their models, and who hands work to whom'
supports:
    - v1-goals
    - configurable-workflows
covers:
    - internal/workflow
checked_at: 58ca78e52d05b5f40ec90d7b9ec77a2be802c35f
built: proposed
parent: configuration
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-30T07:07:31.641846Z
    reason: 'yoyodyne-7i1g6.1: redesigns the workflow picture so that the roles, their models and who hands work to whom come first. It answers both findings of the review that refused document-17.1. Where a person merges the pull request, the table now has the two arrows that go straight back to the developer: changes a person asked for, and a conflict met while bringing the request up to date. The notes and the closing checklist say the same. The code was then searched for every place that puts a run back to work, which added one more row, for the development manager''s decision to ask GitHub again to merge. A tenth test goes through those places, and test 8 now also goes through every decision the development manager can record.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-30T07:07:31.641846Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 24, for document-24.1 under the automatic approval policy
---
# A picture of the workflow, drawn from the configuration

Part of: overview > configuration

## What this is for

On December 29, 2026 the operator asked for "a visual representation of the workflows -- for example, PM -> architect, dev manager, reviewer, developer, etc.", and said it "should be built dynamically from the configurations as they're defined." He wants to see at a glance who hands work to whom in this factory as it is set up now, and to trust the picture because nobody drew it by hand.

The earlier revision of this design drew one box for each workflow. This one shows the roles first. The steps of a run come after them, on the same page.

It serves the goal that the harness's surfaces read clearly, and the brief's goal that the operator can see what the system does on their behalf. The work is the epic on a picture of the workflow (yoyodyne-7i1g6). It builds on [configurable workflows](configurable-workflows.md), which made the steps of a run a definition a person can read.

What this says about the code was read at main 9dadde116 on December 29, 2026. What it says about stopped runs, about documents that could not be published, and about how a change lands and what comes back from there was read again the same day at 2639bbe3f. What it says about escalations, about what reaches the operator, and about the decisions a role records from its conversation was read the same day at e80418ca3. What it says about a pull request a person merges, and about every place that puts a run back to work, was read the same day at da65beed1.

## The rules

Each is held in code by a test, not left to habit.

1. **Nothing in the picture is written for the picture.** Every role, program manager, model and step comes from the configuration, the role definitions or the workflow definition. An arrow comes from the table below, whose ends are what an agent may do and never a role's name.
2. **What is not configured is not drawn.** There is no empty place for it, and no words about it.
3. **Drawing changes nothing.** It reads and it writes nothing. The one record this design adds is written by the scheduler, not by drawing.
4. **Everything the picture says, the words say.** No difference rests on colour, position or a line's style alone.
5. **What could not be read says so in its own box.** It is never left out and never guessed.
6. **No secret and no person's account is shown.** Never shown: a credential, a token, an account's name, a channel's or a sender's identifier, a tool's arguments, a command, or the name of a person.
7. **A fixed description describes the code and never drives it.** No code chooses a next step from one. The loader that runs workflows refuses a file marked as a description, and the loader for descriptions refuses a workflow that runs.

## The picture of the roles

This is what a reader sees first.

### The boxes

- **The operator:** one box, always there.
- **One box for each configured agent.** It carries the agent's configured name, the title of its role, and its models. An agent filling a role definition of the project's own shows that definition's name too.
- **Each program manager** has its own box, with its configured name and its lane. The box says when it runs: the interval in `triggers.every`, the events in `triggers.on`, or "runs only when asked" where neither is set.
- **The reader of outside messages,** with its model, only where the intake section has a query that is on.
- **How a change lands:** one box, worded from the settings as the next section says.

**Program managers that are off or paused.** The Lead Product Manager decided that such a box stays and says so. Today no setting turns one program manager off or pauses it: an agent block has no such key, and a program manager with no triggers still runs when asked. So the box says one of the two things above. A change that adds such a setting adds its words to the box. The test described under Models below fails until it does.

**Not in the picture:** short sessions the harness runs for itself, such as the helper that answers a question about the repository. They take no work from a role and hand none on. The outline names them in one line, so that a reader does not think they were missed.

### How a change lands

Three settings decide this, and between them they give four ways. The names in the first column are the ones the table of arrows uses.

| Way | `approvals.integration` | `execution.merge_queue` | `approvals.publishing` | What the box says |
|---|---|---|---|---|
| the harness lands it | `automatic` | off | either | The harness puts an approved change on the target branch. |
| the merge queue lands it | `automatic` | on | either | An approved change joins the merge queue, which lands it. |
| a person merges its pull request | `human` | either | `automatic` | The harness opens a pull request for an approved change, and a person merges it. |
| a person merges its branch | `human` | either | `human` | An approved change stays on its own branch, for a person to merge. No pull request is opened. |

**By default a person merges, and no pull request is opened.** The shipped configuration sets both approvals to `human` (`internal/config/builtin/v1/bundle.yaml`). The harness lands a change itself only in a project that has set `approvals.integration` to `automatic`.

**The merge queue needs two settings.** A run whose change a person merges is handed over before it reaches the queue (`verifyReviewAndFinish` in `internal/orchestrator/pipeline.go`). So `execution.merge_queue: true` has no effect while `approvals.integration` is `human`, and the words "merge queue" then appear nowhere.

**A project may also name a team's branch,** in `execution.upstream_branch`, that differs from the branch its work lands on. Then landing is not the end, and the box adds: "The team then merges it into its own branch." The team is not a role here, so it has no box. This adds nothing where a person merges a change's branch, because the harness records no landing there.

**The picture reads settings and not the repository.** Where `approvals.publishing` is `automatic` and the repository has no remote of the configured name, a run opens no pull request (`resolvePublishing` in `internal/orchestrator/publish.go`). The outline says so in one line under the box wherever publishing is automatic.

### Models

A box lists every model its agent may use, one line each, saying the model, the provider that serves it, and when it is used. A version is shown where one is pinned. The lines come from:

| Line | From |
|---|---|
| the agent's own model | the agent's `model`, `model_version` and `backend` |
| when the first has no capacity | the agent's `failover`, where it is on |
| for a program manager's own passes | `triggers.model` |
| for one named recurring task | that task's `model`, where the task names this agent |
| for work carrying a label | `execution.developer_models` |
| for one developer slot, first and second choice | that slot's `routing` in `execution.developer_slots` |
| for a developer's first attempt, where runs start on a cheaper model | the settings read by `internal/config/cheaperfirst.go` |
| for coding a developer hands to a smaller session | the agent's or slot's `subagents`, where on |
| for reviews of code, and of documents | `execution.reviewer_models` |

A setting that names a kind, such as `cheaper`, is shown as the model that kind means for that provider. The pair for a slot comes from the code a run uses, `ResolveDeveloperEndpoints` and `ResolveReviewerEndpoints`, so the picture and a run cannot choose differently. Their answers also carry the account and where each setting was written. The reading copies out only the model, version, provider and the name of the setting.

**A test keeps this list whole.** It goes through every key the configuration accepts (`config.SchemaKeys`). Each key that names a model, and each key that decides when an agent runs, is either used by the reading or on a short list with the reason it is not shown. A new setting on neither fails the test.

### Where each arrow comes from

The configuration and the role definitions say what each agent may do. They do not say who hands what to whom: that is known only by the code that carries it. So the arrows come from one table in Go. Each row has the end that hands work over, the end that takes it, what is handed over in a few plain words, the function that carries it, and the settings it depends on, if any.

**An end is what an agent may do, never a role.** An arrow is drawn from every configured agent that holds everything at one end to every configured agent that holds everything at the other, asked through `AgentConfig.Holds`. That already takes account of an agent whose tools were narrowed and of a project's own role definitions. An agent never gets an arrow to itself. The only other ends are the boxes that are not agents: the operator, the reader of outside messages, and how a change lands.

**A row is drawn only where its settings hold.** The tables start as these. The piece that builds them checks each function again.

**To and from the operator:**

| Hands over | Takes it | What | Carried by |
|---|---|---|---|
| the operator | `backlog.admit` | what they want | `(*Session).recordOperatorMessage` |
| `concern.raise` | the operator | a question only they can answer | `(*Session).recordConcerns` |
| `artifact.product.mutate` | the operator | a change to what the product is for, to approve | `(*Session).recordWrites` |
| `artifact.design.mutate` | the operator | a question that a change to a design raises | `(*Session).recordWrites` |
| `artifact.design.mutate`, where `approvals.designs` or `approvals.integration` is `human` | the operator | a design to approve | `(*Session).recordWrites` |
| `worktree.mutate` and `amendment.propose` | the operator | a proposed change to what the product is for | `(*activeRun).collectAmendments` |
| `work.triage` | the operator | a stopped work item that needs a step only a person can take | `(*Session).carryOutTriage` |
| `backlog.admit` | the operator | a report that needs a step only a person can take | `(*Session).recordReportHandling` |
| `report.handle-addressed` | the operator | a report that needs a step only a person can take | `(*Session).recordReportHandling` |
| `work.decompose` | the operator | a step in a work item that only a person can take | `humanGateAttention` |
| `work-item.admit` | the operator | a step in a work item that only a person can take | `humanGateAttention` |
| `lane-report.write` | the operator | work in its lane that only a person can move | `laneHumanBlockAttention` |
| the reader of outside messages, where a query's `questions` is `person` | the operator | a message that no rule covers | `(*readerPass).ask` |

**Between the roles:**

| Hands over | Takes it | What | Carried by |
|---|---|---|---|
| the reader of outside messages | `backlog.admit` | a message that may be work | `(Scheduler).startIntakeRuns` |
| `backlog.admit` | `work-item.finished-note` | work to carry out in its own conversation | `readmodel.ConversationWork` |
| `work-item.finished-note` | `backlog.admit` | that work, finished | `(*Session).recordFinished` |
| `work-item.mutate` | `artifact.design.mutate` | a work item that waits for a design | `(Trigger).needsDesignWake` |
| `work-item.label` | `artifact.design.mutate` | a work item that waits for a design | `(Trigger).needsDesignWake` |
| `backlog.admit` | `worktree.mutate` | work to build | `(Scheduler).Schedule` |
| `work.decompose` without `backlog.admit` | `worktree.mutate` | pieces of larger work | `(Scheduler).Schedule` |
| `work-item.admit` | `worktree.mutate` | work it admits inside its own lane | `(Scheduler).Schedule` |
| `lane-report.write` and `report.file` | `backlog.admit` | requests, and a summary of each pass | `(*Session).recordReports` |
| `pass.request` | `lane-report.write` | a request to look at something now | `(*Session).performPassRequest` |
| `artifact.design.mutate`, where `recurring_tasks` has a task that is on for each of the two | `backlog.admit` | what holds back each goal not yet met | `(Trigger).goalReviewLead` |
| `worktree.mutate` | `review.verdict` | a change to judge | `(*activeRun).reviewChange` |
| `review.verdict` | `worktree.mutate` | what to fix | `(*activeRun).handBackForRepair` |
| `artifact.design.mutate` | `review.verdict` | a document to judge | `(Pipeline).PublishDocument` |
| `artifact.product.mutate` | `review.verdict` | a document to judge | `(Pipeline).PublishDocument` |
| `review.verdict` | `artifact.design.mutate` | a document to revise | `documentDelivery` |
| `review.verdict` | `artifact.product.mutate` | a document to revise | `documentDelivery` |
| `artifact.design.mutate` | `work.triage` | a document that could not be published and that nothing judged | `(Pipeline).handOverDocument` |
| `artifact.product.mutate` | `work.triage` | a document that could not be published and that nothing judged | `(Pipeline).handOverDocument` |
| `artifact.design.mutate` | `work.triage` | a new version of a document sent back too many times | `(*Session).holdForReturns` |
| `artifact.product.mutate` | `work.triage` | a new version of a document sent back too many times | `(*Session).holdForReturns` |
| `work.triage` | `artifact.design.mutate` | whether that version is sent | `(*Session).decideHeldDocument` |
| `work.triage` | `artifact.product.mutate` | whether that version is sent | `(*Session).decideHeldDocument` |
| `worktree.mutate` | `artifact.design.mutate` | a question the design has to answer | `(*activeRun).returnForDesign` |
| `worktree.mutate` and `amendment.propose` | `amendment.decide` | a proposed change to a document | `(*activeRun).collectAmendments` |
| `worktree.mutate` | `work.triage` | a run that stopped | `(Docketer).Build` |
| `worktree.mutate` | `work.triage` | a work item that cannot be met as it is written | `(*activeRun).escalate` |
| `review.verdict` | `work.triage` | a work item that cannot be met as it is written | `(*activeRun).escalate` |
| `work.triage` | `worktree.mutate` | a decision to repair it, to run it again, or to start a work item next | `(CarryOut).Carry` |
| `work.triage` | `backlog.admit` | a stopped work item whose purpose is in question | `(*Session).carryOutTriage` |
| `backlog.admit` | `work.triage` | what was decided about that item | `(*Session).returnAnsweredEscalation` |
| `work.triage` | `artifact.design.mutate` | a stopped work item whose design is in question | `(*Session).carryOutTriage` |
| `backlog.admit` | `work.triage` | a decision that work under way is no longer wanted as it stands | `(*Session).carryOutInFlightDecision` |
| `work.triage`, where `execution.blocked_runs_before_intake_hold` is above 0 | `backlog.admit` | whether new work may start again after several runs stopped in a row | `(*Session).decideBrake` |

**To and from how a change lands.** In each row one end is that box. The first column says in which of the four ways the row is drawn.

| Drawn where | Hands over | Takes it | What | Carried by |
|---|---|---|---|---|
| the harness or the merge queue lands it | `review.verdict` | the box | an approved change | `(*activeRun).promoteApproved` |
| a person merges its pull request or its branch | `review.verdict` | the box | an approved change | `(*activeRun).handOverApproved` |
| a person merges its pull request or its branch | the box | the operator | a change to merge | `(*activeRun).handOverApproved` |
| the harness lands it | the box | `worktree.mutate` | a change to bring up to date with the target branch | `(*activeRun).continueOnRebaseConflict` |
| the harness lands it, and `approvals.publishing` is `automatic` | the box | `work.triage` | an approved change that GitHub did not merge | `(Reconciler).settleDroppedMergeWith` |
| the harness lands it, and `approvals.publishing` is `automatic` | `work.triage` | the box | a decision to ask GitHub again to merge it | `(CarryOut).CarryRearms` |
| the harness lands it | the box | `artifact.design.mutate` | a document that no longer applies there | `documentDelivery` |
| the harness lands it | the box | `artifact.product.mutate` | a document that no longer applies there | `documentDelivery` |
| the merge queue lands it | the box | `review.verdict` | the change combined with the target branch, to judge | `(MergeQueueWorker).ask` |
| the merge queue lands it | the box | `work.triage` | a change that failed there | `(MergeQueueRunHandback).HandBack` |
| the merge queue lands it | the box | `worktree.mutate` | a change to bring up to date with the target branch | `(MergeQueueRunHandback).catchUp` |
| the merge queue lands it | the box | `artifact.design.mutate` | a document that was refused there | `documentDelivery` |
| the merge queue lands it | the box | `artifact.product.mutate` | a document that was refused there | `documentDelivery` |
| a person merges its pull request | the box | `worktree.mutate` | changes a person asked for on the pull request | `(Reconciler).takeUpFeedback` |
| a person merges its pull request | the box | `worktree.mutate` | a change to bring up to date with the target branch | `(*activeRun).handUpToDateConflict` |
| a person merges its pull request | the box | `work.triage` | an ordinary comment on the pull request | `(Reconciler).listComment` |
| a person merges its pull request | the box | `work.triage` | a pull request that cannot be brought up to date | `(Reconciler).refusePersonMergeUpdate` |
| a person merges its pull request | the box | `backlog.admit` | a pull request closed without being merged | `(Reconciler).returnPersonMergeClosed` |
| a team's branch is named, in every way but the last | the box | `work.triage` | what the team said on its pull request | `(Reconciler).listTeamFeedback` |
| a team's branch is named, in every way but the last | the box | `backlog.admit` | a team's pull request closed without being merged | `(Reconciler).returnTeamPullRequestItem` |
| a team's branch is named | the box | `work.triage` | a target branch that cannot be brought up to date with the team's | `(*teamBranchRun).tell` |

Two more rows run from `work.triage` to `worktree.mutate` because of what comes back from that box:

- Where a person merges a pull request, or a team's branch is named in any way but the last: a decision to repair something said on a pull request, carried by `(TeamFeedbackRepairer).CarryOut`.
- Where a team's branch is named: a conflict with the team's branch to resolve, carried by `(*Session).decideTeamConflict`.

Eleven things here are easy to get wrong:

- **The development manager hands stopped work on as well as taking it.** One of her recorded decisions is to escalate, and it has three directions: to the Lead Product Manager on what the item is for, to the architect on its design, and to the operator for a step only a person can take (`EscalatesTo` in `internal/ownership/ladder.go`, `escalationProblems` in `internal/chat/triage.go`). No setting turns any of them off. When the Lead Product Manager acts on the item, the harness puts the stopped run back on the development manager's list, so that arrow has one coming back. Nothing in the code does the same for the architect's answer (`Return` in `internal/orchestrator/triage.go` looks only for an escalation to the Lead Product Manager), so no arrow says it does. The change that adds it adds its row.
- **No approval setting decides whether a change to what the product is for reaches the operator.** The brief, the goals, the non-goals and the operating rules answer to none (`PrepareConfirmation` in `internal/artifact/publication.go`). A change the Lead Product Manager records as consistent with intent is approved as hers. Every other one is the operator's, even where `approvals.brief` and `approvals.goals` are both `automatic`. So that row has no condition.
- **A design can reach the operator where designs are approved automatically.** That happens when its change raises a question only he can answer, and once for the first real version of the overview. So there are two rows for designs, and only the second depends on settings.
- **Where a person merges a change's branch, no arrow about a pull request is drawn.** The code that reads what was said, brings a request up to date and handles its closing acts only for a run that has a pull request (`awaitsPersonMerge` in `internal/orchestrator/pipeline.go`, `WaitingForPersonMerge` in `internal/runstate/personmerge.go`). With no team's branch named, that box has one arrow in, from the reviewer, and one out, to the operator. It has none back to the developer.
- **Where a person merges a change's pull request, the developer can get it back with no role deciding.** Two things do this. A review that asks for changes, or a comment on a line of the change, starts a repair on the same run. And when the target branch has moved past the waiting request, the harness brings the change up to date, and where the two conflict the developer settles it, up to three times (`runstate.MaxUpToDateConflicts`). Of what is said on that pull request, only an ordinary comment waits for the development manager's decision. An approval is only recorded. A run that has used all its repair attempts, or all three conflicts, stops, and the row for a run that stopped covers it. A team's own pull request is different: everything said there except an approval goes to the development manager first.
- **A pull request that waits for a person can also need the development manager.** When the target branch has moved past it and the harness cannot bring it up to date, because the run's worktree, branch, approval or developer session is gone, she decides what becomes of it. The run has already succeeded, so the row for a run that stopped does not cover this. The person can still merge or close the request meanwhile.
- **A reviewer proposes no change to a document.** The harness reads proposals from a developer's reply and from no other. A program manager also holds `amendment.propose`, but nothing reads a proposal from its conversation yet (`declaredAhead` in `internal/rolecapability/bundles.go`). So the end is both permissions together. That gives a program manager no such arrow, and none to a developer whose permission to propose was taken away. The change that starts reading proposals from a conversation adds a row for it.
- **Either the developer or the reviewer can say that a work item cannot be met.** The run ends there, the item is set aside, and the development manager decides (`State.EscalatedBy` in `internal/runstate/state.go` names which of the two said it). So there are two rows, and the reviewer's box has an arrow to the development manager.
- **A change the harness lands itself can come back.** Where the target branch moved and the approved change no longer applies to it, a developer gets the change back to bring it up to date, as the outcome `reconciling` in the shipped definition says. A run has up to three such attempts (`runstate.MaxReconciliations`). When they are used up, or when other changes have landed first too many times, the run stops, and the row for a run that stopped covers it. A change that is brought up to date is checked and reviewed again by the same run, so the row for a change to judge covers that. The one ending those two rows do not cover comes after the run has asked GitHub to merge its pull request: where GitHub gives the merge up, or the harness takes it back because its checks fail, the development manager decides. She can have it run again, or have GitHub asked again, which is the one arrow from her to this box. Where those checks fail on the target branch itself, the harness asks again without her once the work items filed for them are closed, so that has no arrow. A project that opens no pull requests has no such ending.
- **A change that fails in the merge queue goes to the development manager,** who decides what happens to it, with two exceptions:
  - A developer gets it back directly to bring it up to date with the target branch. Where the approved change no longer merges, a run has up to three such attempts (`runstate.MaxReconciliations`), and the count includes attempts it used on a conflict met before the queue. Where a check fails only with the change merged onto the target, and passes on the target alone, a run has one separate attempt (`QueueCheckCatchUp`). A run that has used its attempts, or that can no longer be continued, goes to the development manager instead.
  - Where the queue lets an approved change go for a reason that says nothing about the change, the harness takes it up again itself, so nobody is handed anything and there is no arrow.
- **A document that was judged and refused goes back to the role that owns it,** never to a developer, whether its own run or the merge queue refused it. So does one that was approved and then met a conflict on the target branch. The development manager has a part in two cases. A document whose publishing stopped with nothing judging it goes to her when the harness cannot usefully try it again: after the last of its attempts, or at once where the copy on the target branch changed after the text was written (`handOverDocument` in `internal/orchestrator/documentpublication.go`). And after a document has been sent back three times in one conversation, the next version waits for her to release it or decline it, unless it was written against a newer copy on the target branch (`internal/chat/documentreturns.go`).

**Documents follow the project's way of landing too.** Where a person merges, the harness cannot land a design it confirmed by itself, so it confirms none. The operator is asked for each one even where `approvals.designs` is `automatic` (`confirmDocument` in `internal/chat/documentpublication.go`). A change to what the product is for that the Lead Product Manager records as consistent with intent is different: it is approved as hers in every way of landing, as long as a reviewed run can carry it. An approved document of either kind is then reviewed and left for a person to merge (`reviewDocument` in `internal/orchestrator/documentpublication.go`).

**The operator's answer has no arrow of its own.** What an agent puts to the operator comes back to that agent as an approval, a refusal or an answer. The outline says so once, under the operator's box.

The picture and the outline give no number of attempts. The numbers above are for whoever builds the table, and the code is where they are set.

A check that fails before a review also sends the change back to the developer. So does a conflict with the target branch met while a run waits for GitHub's checks before its review. The harness runs or reads the checks and no box stands for them, so neither is an arrow here. A failing check is shown in the steps of a run.

A program manager always has the two arrows the Lead Product Manager asked for: one for its requests to her, and one for work it admits in its own lane. The table gives it others, for a work item that waits for a design and for what only a person can move.

Two things that would draw an arrow between almost every pair of boxes are written inside the box instead: which agents may ask it a question (`exchange.ask` and `exchange.answer`), and that any role's reports reach it (`report.file`). A program manager's own reports are the exception above, because that is how it asks for work outside its lane.

Work handed over only while the operator has named an epic is not drawn, because naming an epic is not a setting. One example is a request on a pull request that falls outside the epic, which goes to the Lead Product Manager as a question.

Where `approvals` has the operator approve work items or releases, an arrow for that kind goes to the operator from the agents that produce it.

**Ten tests hold the table to the code:**

1. Every function a row names exists. A renamed or removed function fails the test, which names the row.
2. Every capability in `capability.All()` is used by a row, or is on a list of those that hand nothing over, with a reason. Most only read. A new capability on neither list fails.
3. The tests that already carry work from one role to another, such as a review sent back or a stopped run put to the development manager, note which row they went through, and which agent or box really gave the work and which took it. A row that no test goes through fails. So does a note whose giver or taker does not hold what that end of the row says. The second half is what finds a row that names a real function and the wrong role.
4. In both shipped definitions, every outcome of the step that lands or publishes a change, other than the one that goes on to the next step, is named by a row for that way of landing, or is on a short list with the reason it is not. `superseded` is on that list, because the same run checks the change again and nobody is handed anything.
5. The harness already decides in one place who moves a published change that is waiting (`publicationRule` in `internal/ownership/registry.go`). The test puts every combination of the facts that rule reads through `ownership.Resolve`. Each answer that names a role or the operator has a row from the box to an agent of that role, or to the operator, in the way of landing that can have those facts, or is on a short list with the reason it does not. The answers about clearing up after a run are on that list, because they are not about the change. This is the test that would have found the row for a pull request that cannot be brought up to date.
6. A picture is drawn for each of the four ways of landing, with and without a team's branch. The arrows at the box are exactly those the table gives for those settings. Where a person merges a change's branch and no team's branch is named, the words "pull request" appear on no arrow. This is the test that would have found arrows drawn for a project that opens no pull request.
7. For every role, each role `ownership.EscalatesTo` gives has a row between agents of the two, or is on a short list with the reason it does not. So does each target the development manager's escalation accepts, the operator included. This is the test that would have found her missing escalations.
8. Three lists the code already keeps are gone through whole: every action a role may ask for in the tracker block (`trackerActionNames` in `internal/chat/tracker.go`), every kind of waiting entry that has an owner (`ownership.Kinds`), and every decision the development manager can record (`TriageDecisionVocabulary` in `internal/runstate/triagedecision.go`). Each is used by a row, or is on a short list with the reason it hands nothing from one box to another. An action that only reads, or that changes the order of work already handed over, is on that list. So is a kind the harness itself moves, and so is her decision to wait. A new entry in any of the three that is in neither place fails. This is the test that would have found her decision to have GitHub asked again.
9. A design and a change to what the product is for, the second both with and without the mark that it is consistent with intent, go through `confirmDocument` under every combination of `approvals.brief`, `approvals.goals`, `approvals.designs` and `approvals.integration`. Wherever the document is left for the operator, the picture for those settings has the arrow. This is the test that would have found the wrong condition on the row for the brief and the goals.
10. Every place in the code that makes a run that ended live again, and every place that hands a developer work inside a run, is gone through: each function that calls `ReserveLive`, and each that calls `develop`. `internal/maystart/launches_test.go` already finds these by reading the source, and this test finds them the same way. Each is the function a row names, is called by that function, or is on a short list with the reason no row names it. Three kinds are on that list: the first attempt at a work item; a repair after a failed check, for which no box stands; and a place where the harness takes a run up again itself and nobody is handed anything. `updatePersonMerge` is of the third kind, because it only brings a request up to date, and a conflict it meets goes on to `handUpToDateConflict`, which has a row. A new place that is in none of these fails. This is the test that would have found both ways a waiting pull request goes straight back to the developer: `PutBackForFeedback` and `PutBackToBringUpToDate` are each called only from a function that calls `ReserveLive`.

These are what "a test fails if the picture and the code disagree" means here. What they cannot catch is a new way of handing work over that adds nothing to any of these lists: no capability, no tracker action, no kind of waiting entry, no decision of the development manager's, no escalation, no outcome in a shipped definition, and no new place that puts a run back to work. The reviewer of such a change is told by the comment above the table to look for its row.

**What is missing from the configuration.** Nothing has to be added to it, or to the role definitions. Adding a list of arrows there was considered and is rejected below.

### How it is laid out

Go works out every position. The browser only highlights and opens what is there.

- **Wide:** the operator is at the top, then the roles that decide, then the roles that work inside a run, and last how a change lands. An agent works inside a run if it holds `worktree.mutate` or `review.verdict`. Program managers share a row, which wraps after four. An arrow between neighbouring rows is direct. A longer one runs in a channel of its own at the side, so that no two lie on each other.
- **One column,** for a window under 640 pixels: the same boxes in the same order. The arrows that leave a box are lines of text under it, such as "to reviewer: a change to judge".

Two boxes with more than one arrow between them in the same direction get one line. It carries the words of each, up to three. Where there are more, it carries the first two in the table's order and how many more there are, and the panel and the outline give them all.

Long names wrap inside their box and are never cut. A test lays out a configuration with twelve program managers and names of sixty characters, in both arrangements, and fails if two boxes overlap, if text leaves its box, or if an arrow crosses a box. The same input always gives the same bytes.

## The page and the command

**One page, named Workflow,** at `/workflow`, in the dashboard's menu beside Backlog and Delivery. The roles come first and the steps of a run are below them, each with a heading that can be linked to. Two pages were considered. One is better because the operator's question runs from one to the other, and following an arrow should not need a change of page.

**The command:** `yoyo workflow draw` draws the roles, `yoyo workflow draw run` the steps of a run, and `yoyo workflow draw queue` the merge queue where there is one. `--format text` is the default and `--format svg` gives the picture. `--narrow` gives the one column.

Both read one new reading in the read model and give it to one drawing component, so they cannot show different things. This keeps [the rule that every surface shows one read model](../decisions/invariants/surfaces-project-one-read-model.md).

**Choosing a box** opens a panel beside the picture, or under the box on a narrow window. It says what the role is responsible for, what it may do in plain words, every model with when it is used, its arrows in and out, and which settings all of that came from. Each capability has one plain sentence in a table that a test holds complete. The panel has no control that changes anything. A link opens the work items page as the reader left it: that page has no choice of role or lane today, and none is asked for here.

**No running counts.** The picture says how the factory is set up. What is running now is on the front page and the work items page, and a second place for it would be a second thing to keep right.

**Reading it without a mouse, without colour and without the picture.** Every box is reached with Tab in the order it is drawn, opened with Enter and closed with Escape, which returns to the box. The page follows [the dashboard's styles](../parts/dashboard-styles.md): named colours only, which give both colour schemes; at least 24 pixels to tap; and nothing off the side at 390 pixels. Under the picture is the whole outline as text. For the roles it looks like this:

```
factory-flow-pm (program manager), lane factory-flow
  model: sonnet, served by claude-code
  runs every 45 minutes
  hands to product-manager: requests, and a summary of each pass
  hands to developer: work it admits inside its own lane
  hands to architect: a work item that waits for a design
  hands to the operator: work in its lane that only a person can move
  takes from product-manager: a request to look at something now
```

The SVG uses the names of the styles, never colour values. When the command writes one to a file, it adds a style block with the values for both schemes, and a test compares those with `dashboard.css`. Every name is escaped before it goes into an SVG.

## Which configuration is drawn

The scheduler reads the configuration file again before every pull (`openPull` in `internal/cli/schedule.go`), and a run keeps what its own pull read. The dashboard is a separate process and reads the file afresh when it needs it. So the file can hold a change that no pull has read yet, or one that no pull can read.

**In service means what the scheduler read at its latest successful pull.** After each such pull the scheduler works out the reading. If it differs from the one it kept, it replaces one file, `workflow-picture.json`, in the product's state folder. The file holds the reading, the configuration's revision, when it was first loaded, and what was added, removed or changed since the one before.

The page draws from that file and says one of these at the top:

| When | What it says |
|---|---|
| the file gives the same reading | Drawn from the configuration loaded at 14:05 PST. |
| the file gives a different one | The same, then: The file has changed since. The change is not in service yet. It lists what differs. |
| the file cannot be loaded | The same, then: The file cannot be loaded now, so this is the last one that could be. It gives the reason, without any value from the file. |
| no scheduler is running | The same, then: No scheduler is running. This is what it last loaded. |
| no scheduler has ever recorded one | Drawn from the file as it is now. No scheduler has loaded it yet. |

While the page is open it asks again as the other pages do. When the reading has changed it draws again, says what was added, removed or changed, and keeps the box that was open and the place the reader had scrolled to. If the open box is gone, the panel says so.

**About the new file.** It has one writer, the scheduler. It holds back no work and remembers nothing that is owed, so it is not a record of waiting work. If it is lost or cannot be read, the next pull writes it again. It follows [the rules for records several builds share](../decisions/records-shared-across-builds.md). A failure to write it is logged and never stops a pull. It holds only what the picture may show, so rule 6 is kept where it is written and not only where it is drawn.

## The steps of a run

Below the roles, the page draws the workflow definition a run of this project follows, from the same compiled definition the harness loads. For each step it shows the step, what it does, and where each outcome goes, with words for "goes back to" and "ends". Steps are ordered by their distance from the start.

The labels come from the configuration:

- **Who does it.** Where the step's action calls an AI provider, it is the configured agent that holds everything the action needs. Where it does not, it is the harness. Where no configured agent holds it all, the step says so.
- **Which checks run,** by the name of each check and never its command. Where a check has no name apart from its command, it is counted.
- **How it lands,** in the same words as the box in the roles picture.

Seven facts about the code have to be shown truthfully:

1. **The definition is followed beside a run and does not drive it** (`internal/orchestrator/declarative.go`). So where `execution.declarative_delivery` is off, or the project's own copy differs from the one the build ships (`DeliveryDefinitionDrift`), the page says so, says that runs follow the built steps, and lists what differs.
2. **A project where a person merges follows another definition,** `delivery-human-approval`. The page draws the one this project's runs are given.
3. **Where that project opens no pull requests, its publishing step opens none.** The step is in the definition either way, and its summary says it pushes the change and opens a pull request. Where `approvals.publishing` is `human`, the page says beside that step: "This project opens no pull requests, so the change stays on its branch."
4. **Where the merge queue lands changes, a run ends when its change joins the queue** (`internal/orchestrator/mergequeueadmission.go`). What can happen to the change after that is drawn from the queue's description and not from the outcomes of the run's landing step.
5. **Who hears of a stopped run is decided by one function, not by which end it reached.** The next section says what the picture shows for it.
6. **A run can end in ways the definition has no outcome for.** In two of them a role hands the item on (`raisesAnEscalation` in `internal/orchestrator/declarative.go`): a developer or a reviewer says that the work item cannot be met, which goes to the development manager; or a developer says that the item needs an answer from the design first, which goes to the architect. The others are failures. The comment on `observeUnfinished` in the same file gives examples, such as a review that ended without a verdict. Under the steps the page describes the two in words, and then says: "A run can also end because something failed that these steps do not name." It never presents the two as the whole list. The definition is not changed for any of them.
7. **Some summaries in the shipped definitions have to be reworded before they are shown.** The one at the top uses a word the operator has ruled out, the one named in the last of the operating rules. The summary of the `blocked` end says a person decides, where it is the development manager. The summary of the `abandoned` end in `internal/orchestrator/delivery.yaml` says there is nothing for anybody to decide, which is not true of every run that ends there. The piece that draws the steps rewords them in the shipped definitions, and in this repository's own copy under `.yoyodyne/workflows` in the same change, because a summary counts toward the definition's digest. That path needs a grant on the work item.

### What the picture says about a run that stopped

The definition has two ends for a run that stopped, `blocked` and `abandoned`. Neither end says by itself whether anybody is asked to decide. One function decides that for each run, `State.StopGoesOnTheList` in `internal/runstate/runstop.go`, from the run's own record.

**The page does not repeat that function's cases.** Under the two ends it says: "When a run stops, the harness decides from the run's record whether the development manager has to decide what happens next. Her list shows which runs those are." This design does not list the cases either. That function is the only place they are stated. Two earlier versions of this section listed them in words, and both were wrong.

A run that publishes a document has a sentence of its own: "A document that was judged and refused goes back to the role that owns it. One that could not be published, and that nothing judged, goes to the development manager when trying it again would not help."

A test holds the reworded summaries to this. It fails if the summary of either end says who decides, or that nobody does.

## The merge queue

The queue is Go code and not a definition. It gets a fixed description, `queue.workflow.yaml`, beside the code it describes and built into the binary. It has the same steps, outcomes and ends as a definition, with these additions that only the description loader accepts:

- `describes: code` at the top, which marks it as a description;
- `code:` on each step, naming the Go function that performs it;
- `next:` on an end, naming where it hands work on;
- `follows:` at the top, naming the step of a run it starts from.

**Unless the queue lands this project's changes, nothing of it is drawn or read.** That needs both `approvals.integration: automatic` and `execution.merge_queue: true`. Otherwise the words "merge queue" are nowhere in the picture, the outline or the steps, and `yoyo workflow draw queue` says that this project lands changes another way. A switch that is off and one that is absent are one case in the code, because the switch is false unless a file turns it on. Each still has its own test, because each is a file somebody can write.

**A test fails when the description and the code disagree,** in two halves:

1. Every `code:` names a function that exists, and the outcomes the description lists for a step are exactly those the code declares for it. The code declares them as one list beside the function.
2. While the package's existing tests run, each step notes the step and the outcome through one call that decides nothing. Every move noted has to be one the description allows.

A failure names the step, the outcome, and which side lacks it.

## What goes from the earlier design

- **The description of intake.** The roles picture shows who admits work, which is what was asked. The steps inside intake were not asked for.
- **The description of what happens after a change lands.** The same.
- **The overview with one box for each workflow.** The roles picture takes its place.
- **Output in Mermaid.** Nobody asked for it, and it would be a third form to keep in step.

**A passage elsewhere that this makes out of date.** The section "Definitions and validation" of [configurable workflows](configurable-workflows.md) ends with a paragraph that begins "A definition can also be drawn." It says this design draws the definitions and adds fixed descriptions of intake, the merge queue and what happens after a change lands. The first is no longer the main thing drawn, and two of the three descriptions are gone. Until that paragraph is corrected, this document is the one to follow. It is replaced by:

> A project's workflow can also be drawn. [A picture of the workflow](workflow-diagrams.md) sets `yoyo workflow draw` and a dashboard page. Both show first the project's roles, their models and who hands work to whom, and then the steps of the definition a run follows. The merge queue, which is still Go code rather than a definition, gets a fixed description, which is shown only where the queue lands the project's changes. A fixed description is not a workflow: it carries `describes: code`, the loader for runnable definitions refuses it, only the description loader accepts its extra fields, and no code chooses a step from it. Drawing adds nothing a definition may configure, and it is not the visual authoring the conversion order below leaves for demonstrated need: it shows how the project is set up and never edits it.

The architect owns both documents and publishes that correction as its own revision, once this one is on main.

## What to build

In this order. Sizes are changed lines, code and tests together. The Lead Product Manager admits and orders these; the development manager may split them further.

| Piece | What | Size | Work item |
|---|---|---|---|
| 1 | **The roles picture from the command line.** The reading of agents, each agent's own model, program managers and how a change lands; the tables of arrows with their tests; the drawing component with text and the wide SVG; `yoyo workflow draw`. It draws from the file as it is now and says so. The operator can open the SVG in a browser. | about 1,200 | change yoyodyne-ifd.436.29 to this |
| 2 | **The Workflow page.** The page, its place in the menu, both arrangements, both colour schemes, Tab order, and the outline under the picture. | about 600 | change yoyodyne-ifd.436.33 to this |
| 3 | **Every model, and boxes that open.** The remaining model lines, for slots, labels, fallbacks, named tasks, first attempts, smaller sessions and reviews, with the test that keeps the list whole; the panel, the plain sentence for each capability, and the settings each box came from. | about 700 | new |
| 4 | **The configuration in service.** The scheduler's file, the sentences at the top, what changed, and drawing again in place. | about 500 | new |
| 5 | **The steps of a run,** with their labels, below the roles and as `yoyo workflow draw run`; the seven facts above, with the reworded summaries and their test, and the sentences about a run that stopped. | about 600 | change yoyodyne-ifd.436.30 to this |
| 6 | **The merge queue's description,** its loader and its test, drawn only where the queue lands changes. | about 600 | keep yoyodyne-ifd.436.31, after piece 5 |
| 7 | **Following one path at a time,** choosing an arrow or a box to highlight everything it leads to, with the same in words; and the guide's description of the page and the command. | about 350 | new |

**Two pieces are over the usual range on purpose.** Piece 1's reading or its tables alone would give the operator nothing to open, and the four conditions of the epic can only be tested on something drawn. To keep it within 1,200 lines, only each agent's own model is in it. Until piece 3 is on main, a box whose agent has another model set says "and others, not shown yet". In piece 3, the panel is where a reader sees when each model is used and which setting it came from, so its lines and the panel are checked together.

Pieces 2 and 5 need piece 1. Pieces 3 and 4 need piece 2. Piece 7 needs pieces 3 and 6.

**Retire yoyodyne-ifd.436.32,** the descriptions of intake and of what happens after a landing.

Until piece 4 is on main, the page and the command draw the file as it is now and say exactly that. They never claim it is in service.

## The epic's four conditions, and the test that shows each

Each test loads a configuration from a file, as the harness does, and looks at the text, the wide SVG and the narrow SVG. Each piece that adds a surface runs the same four on it, in the browser for the page.

| Condition | Test | What it does |
|---|---|---|
| no merge queue configured, none shown | `TestNoMergeQueueAppearsWhenItIsOffOrAbsent` | With `approvals.integration: automatic`, two cases: `merge_queue: false`, and no such key. The words appear nowhere, and how a change lands is still there, with its arrow back to the developer. A third case turns the queue on while a person merges, and the words still appear nowhere. A fourth turns it on with automatic integration, and finds it. |
| every program manager has its own box | `TestAProgramManagersBoxComesAndGoesWithItsConfiguration` | Adds one by name and lane, and finds its box, the arrow for its requests and the arrow for work it admits. Removes it, and finds no box and no arrow of its own. With none at all, no words mention one. |
| every agent's box shows its model now | `TestABoxShowsTheModelConfiguredNow` | For every configured agent, changes its model and finds the new one and not the old. Piece 3 repeats it for a slot, a label, a failover and a trigger. |
| nothing is written by hand | `TestAPictureOfAnotherConfigurationHoldsOnlyWhatItConfigures` | Draws a project with other agent names, other models, a role definition of its own, fewer roles and its own workflow. Every name in the picture is in that configuration, and none of this project's names appears. |

## Cost, restarts and failures

Drawing calls no AI provider. The reading is worked out from a configuration the scheduler has already loaded, once for each pull, and the file is written only when it changes. A restart loses nothing: the page draws from the file, and the scheduler writes it again if it is gone. An agent or setting that cannot be read marks its own box and leaves the rest of the picture whole.

## Alternatives rejected

- **A list of arrows in the configuration.** A person would then draw the picture by hand in another file. It could say that the reviewer hands work to the architect while the code does nothing of the kind.
- **Arrows worked out from past runs and conversations.** A new project would have none, and one that never had a stopped run would lack that arrow. It would show what has happened and not how the factory is set up.
- **Arrows between role names.** A project with its own role definition, or an agent whose tools were narrowed, would get arrows for things it may not do.
- **Listing on the page which stopped runs reach the development manager.** It would be a second statement of a rule one function owns, and the two would come apart.
- **Drawing in the browser with a script library.** That would be a second layout beside the text, and the two could disagree. One layout in Go gives every form.
- **An outside drawing program.** Every machine would have to install it first.
- **Drawing the file as it is on disk, always.** It would show a change as though it were already active when the scheduler had not read it, or could not.
- **Asking the running scheduler.** It serves nothing to other processes, and the page would be blank whenever it was stopped.

## What a reviewer can check

- No role, agent, model, program manager or step is named in the drawing code or in the page's files.
- The tables of arrows have no role in them, and their ten tests are there.
- The picture of the shipped configuration says that a person merges and that no pull request is opened. It has no arrow about a pull request and no words about a merge queue.
- That picture has arrows from the development manager to the Lead Product Manager, to the architect and to the operator for stopped work items, and one back to her from the Lead Product Manager.
- With `approvals.brief` and `approvals.goals` both `automatic`, there is still an arrow to the operator for a change to what the product is for.
- That picture has no arrow from the reviewer that says a change to a document is proposed, and has one from the reviewer to the development manager that says a work item cannot be met.
- Where the harness lands a change, where the merge queue does, and where a person merges its pull request, the developer gets work back directly from that box. In the third there are two such arrows, one for changes a person asked for and one for bringing the change up to date, and the developer can also get work back through the development manager's decision about an ordinary comment. Where a person merges its branch and no team's branch is named, nothing comes back from that box.
- The page does not present the two endings in which a role hands the item on as every ending the steps do not name.
- The page lists no cases for which stopped runs reach the development manager, and neither end's summary says who decides or that nobody does.
- The four tests of the epic's conditions pass on every surface the change adds.
- The outline says everything the SVG does.
- `workflow-picture.json` has one writer and holds nothing rule 6 excludes. A test with a configuration full of accounts, tokens, channels and people finds none of them in the file or on the page.
- Drawing writes nothing.

## Still open

- **The look.** The operator has seen a prototype and has not said whether its look is right. The arrangement above follows it. A change he asks for is a change to the layout in piece 1 and to nothing else here.
- **What a person says on a document's pull request.** The rows for what is said on a pull request a person merges were followed for a developer's change. Whether the same code also acts on a document's pull request, and who then gets the document back, was not followed. Piece 1 finds out, and adds a row to the role that owns the document if one is needed.
- **The functions in the tables of arrows.** On December 29, 2026 the rows for reviews, documents, proposed changes, stopped runs, escalations, work items that cannot be met, decisions about work under way, the daily review of unmet goals, and how a change lands were read in the code. For the rest, the function was found and what it hands over was not followed from end to end. The rows for outside messages, and for a step in a work item that only a person can take, are the least certain. Piece 1 confirms each and corrects these tables where one is wrong.