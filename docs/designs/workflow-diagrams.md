---
id: workflow-diagrams
kind: design
title: 'A picture of the workflow drawn from the configuration: the roles, their models, and who hands work to whom'
supports:
    - v1-goals
    - configurable-workflows
covers:
    - internal/workflow
checked_at: 8e5eff38c217d9bc567095189b3a3c253c35ba44
built: proposed
parent: configuration
status: active
revision: 4
changed:
    action: amended
    by: architect
    at: 2026-12-30T19:31:07.945267Z
    reason: The review of where each fact in the workflow picture comes from (yoyodyne-7i1g6.5), checked at main 8e5eff38c. The picture now reads each fact from the place the running code acts on, and one is made where there is none. One short list of handoffs replaces three hand tables, holds only who takes the work, the link and the words, and is asked by running code where that changes nothing it does. The description of the merge queue goes, because no code would have followed it. Three handoffs are traced from the code to the picture, and the record of a change the merge queue sent back is shown to name the wrong role in one case. The review's other findings are answered, and the build pieces and sizes are changed to match.
approved:
    policy: approvals.designs
    revision: 4
    by: harness
    at: 2026-12-30T19:31:07.945267Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 142, for document-142.1 under the automatic approval policy
---
# A picture of the workflow, drawn from the configuration

Part of: overview > configuration

## What this is for

On December 29, 2026 the operator asked for "a visual representation of the workflows -- for example, PM -> architect, dev manager, reviewer, developer, etc.", and said it "should be built dynamically from the configurations as they're defined." He wants to see at a glance who hands work to whom in this factory as it is set up now, and to trust the picture because nobody drew it by hand.

On December 30, 2026 he added: "I'd like real attention paid to that so we avoid having having multiple sources of truth about anything, especially this." This revision answers that. It changes where each fact in the picture comes from, and it removes the parts of the earlier revision that would have been a second statement of what the code does.

The page shows the roles first and the steps of a run below them. It serves the goal that the harness's surfaces read clearly, and the brief's goal that the operator can see what the system does on their behalf. The work is the epic on a picture of the workflow (yoyodyne-7i1g6). It builds on [configurable workflows](configurable-workflows.md), which made the steps of a run a definition a person can read.

What this says about the three handoffs traced below, about how an agent is chosen for a role, about the merge queue and about program managers was read at main 8e5eff38c on December 30, 2026. The rest of what it says about the code was read between main 9dadde116 and da65beed1 on December 29, 2026. Nothing was run to confirm any of it.

## A short account for the operator

The earlier design kept three tables of arrows by hand, and a file describing the merge queue, with tests to compare them with the code. Tests of that kind find a difference after somebody has made one. They do not stop there being two statements.

Reading the code showed that this is not only a risk for the picture. When the merge queue sends a change back for repair, its own record says the developer moves next. The code that carries it out usually gives the change to the development manager. The queue's status repeats the record, so it can name the wrong role today. A picture that copied that record would have been wrong too.

So the rule is now: the picture reads each fact from the place the running code acts on. Where the code has no single place, one is made first, and the running code uses it as well. What stays written by hand is a few words for each handoff, and the link between who gives and who takes. A test has to carry real work across every link. The merge queue gets no description of its own, because the only honest ways to have one were a second statement or a rewrite of working code for the sake of a picture.

The cost is two pieces of work before there is anything to look at, and no drawing of the inside of the merge queue.

## One source for each fact

This is the decision on the review's finding about more than one source of truth.

### Who owns each kind of fact

| Fact | The one place it is held | How the picture gets it |
|---|---|---|
| which agents, program managers and lanes there are | the configuration | reads the loaded configuration |
| each model, and when it is used | the configuration, through the code a run uses to choose a model | calls that code |
| which agent does a role's work | one function, new in piece 1 | calls it |
| who may give work by an act in a conversation | the permission the conversation checks before the act (`trackerCapabilities`, `laneCapabilities` and the tool catalog) | asks whether each agent holds that permission |
| who takes a piece of work | the list of handoffs, which the running code asks | reads the list |
| to whom the development manager, or any other role, escalates | `ownership.EscalatesTo` | calls it |
| which role owns a document | `artifact.Owner` | calls it |
| what has to reach the operator, and why | the registry in `internal/ownership/registry.go` | names the kind of entry there |
| which stopped runs reach the development manager | `State.StopGoesOnTheList` | says that the harness decides, and never lists the cases |
| how a change lands | one function, new in piece 1 | calls it |
| who got a change the merge queue sent back | the code that gave it, which records it, new in piece 1 | names the entries of the list that code uses |
| the steps of a run | the workflow definition | draws the compiled definition |
| what the inside of the merge queue is doing | the queue's records, shown on the surfaces that already show them | not drawn |
| the words beside an arrow, and which path it belongs to | the list of handoffs | reads the list |
| where a box stands on the page | the layout code | it is not a fact about the workflow |

### The list of handoffs

There is one list, in Go, in `internal/workflow/handoffs`. Each entry has:

- an identifier;
- **who gives:** the act in a conversation whose permission is checked, or the developer or the reviewer where the work comes out of a run, or the operator, the reader of outside messages, or how a change lands;
- **who takes:** a role, the owner of the document, the operator, or how a change lands;
- **when it applies:** nothing, or the name of a function that the running code also asks;
- the few words on the arrow, and which path it is part of.

**It repeats nothing another place holds.** An entry names an act and not the permission for it. It names a function for a setting and not the setting. It names the registry's kind of entry for the operator and not the reason.

**The running code asks it who takes the work,** wherever that code names a role itself today and can ask with no change in what it does. Two such places are changed with the list: the pass that wakes the architect for an item waiting for a design (`needsDesignWake`), and the daily review of unmet goals (`goalReviewLead`). For the handoffs in the table of three below, and for the rest, the section on what stays duplicated says which are not changed.

**The taker is a role, because that is how the code chooses.** The earlier revision drew an arrow to every agent with a certain permission. The code does not do that. For a run, a pass or a question, it takes the first agent of the role in the order of their names (`agentForRole` in `internal/orchestrator/pipeline.go`, `agentNameForRole` in `internal/cli/run.go` and again in `internal/orchestrator/reports.go`). So a project with two reviewers would have been shown an arrow to one that is never given a change. An agent that fills a role definition of the project's own still counts as its role, because the configuration resolves it to the shipped role it extends. Program managers are the exception: each has its own work.

**The giver is whoever may do the act.** The operator can hold a conversation with any agent by its name, so there the arrow is drawn from every configured agent that holds the permission.

### Three handoffs, from the code to the picture

**An approved change into the merge queue, and back.**

1. The run asks whether changes land without a person (`automatic`, in `internal/orchestrator/pipeline.go`), and then whether this one goes to the queue (`admitsToMergeQueue`, in `internal/orchestrator/mergequeueadmission.go`). The second function also refuses any change that lands in a separate intent repository. The earlier revision restated these two as a table of settings and missed the intent repository.
2. When the queue cannot land the change, it records a reason and who should move next (`decide`, in `internal/orchestrator/mergequeuerecovery.go`). For a change one developer wrote, with repair attempts left, it records the developer.
3. The code that carries this out (`MergeQueueRunHandback.HandBack`) does something else. It first tries to have the change brought up to date with its target branch, which gives it to the developer. If the queue let the change go for a reason that says nothing about it, the harness takes it up again. Otherwise the item is blocked and the run goes on the development manager's list. A document goes back to its owner.
4. The queue's status (`internal/readmodel/mergequeues.go`) says the next move is that of whoever step 2 recorded.

*What changes:* one function says how a change lands, and both the run and the picture ask it. `HandBack` records who it gave the change to, using the identifier in the list, once it has done so. Status shows that, and until then says that the change has not been given to anybody yet. *What is drawn:* one arrow into the box for how a change lands, and the arrows out of it that `HandBack` can record. None is taken from the record in step 2.

**A stopped run to the development manager, and her decision.**

1. When a run stops, the store asks one function whether she has to decide (`State.StopGoesOnTheList`, in `internal/runstate/runstop.go`) and marks the stop with the answer. Her list is worked out from that mark.
2. Her decision is one of a closed list of words (`TriageDecisionVocabulary`), and only a conversation holding the permission `work.triage` can record it.
3. The harness carries a repair, a fresh run or a direct start out through a closed list of the ways work starts (`Paths`, in `internal/maystart/paths.go`). An escalation goes to one of the roles `ownership.EscalatesTo` gives.

*What changes:* nothing in the running code. *What is drawn:* an arrow to her with words that say a run stopped and never which runs, an arrow from whoever holds that permission to the developer, and one to each role `EscalatesTo` gives.

**A work item that waits for a design, to the architect.**

1. A role with the act of labelling adds the label, or a developer says that the item needs an answer from the design (`returnForDesign`).
2. At each pull the scheduler reads the label and not who set it (`needsDesignWake`, in `internal/orchestrator/needsdesignwake.go`), and starts a pass of the architect, whose role is written there by name.

*What changes:* that function asks the list for the role. *What is drawn:* an arrow to the architect from each agent that may label, and one from the developer.

### When somebody adds a handoff

They add one entry to the list, and the code that hands the work over asks that entry who takes it. They add or change one test that carries real work across it. If it depends on a setting, the entry names the function their code asks. They change nothing in the drawing, the page or this document.

### How an arrow that cannot happen is caught

- Where the running code asks the list, a wrong taker would send the work to the wrong role, and the ordinary tests of that code fail.
- Every entry has to be crossed by a test that carries work through the real code. That test compares the role that got the work, and the role or act it came from, with the entry. An entry no test crosses fails.
- An act that no configured agent is permitted has no arrow, because the picture asks the same permission the conversation does.
- A handoff that depends on a setting asks the function the run asks. A test draws every combination of the settings for landing and compares it with what a run does under the same settings.

### How a handoff left out is caught

- **The lists the code already keeps are gone through whole:** the ways work starts (`maystart.Paths`), the kinds of entry on the development manager's list (`triage.Classes`), her decisions (`TriageDecisionVocabulary`), the acts a role may ask for (`trackerActionNames`), the kinds of waiting entry that have an owner (`ownership.Kinds`), the roles each role escalates to, the ways a change can leave the merge queue (`MergeQueueContinuation`), and every permission there is (`capability.All`). Each member is named by a handoff, or is on a short list with the reason it hands nothing over. A new member in neither place fails.
- **The calls that deliver work are found in the source,** as `internal/maystart/launches_test.go` already finds every place that starts a developer. The calls are: starting a developer or making a run live again, asking a reviewer, starting a role's pass, putting an entry on the development manager's list, telling a document's owner, and opening a follow-up for a role. Each place found is named beside a handoff, or on the short list with a reason.

**What this cannot catch** is work handed over in a wholly new way that uses none of those calls and adds to none of those lists. The comment above the list tells the reviewer of such a change to look for its entry.

### What stays duplicated, and why

| What | Why it stays | What holds it |
|---|---|---|
| the words on each arrow | words for a person cannot be worked out from code | they are kept beside the entry and nowhere else |
| the link from a giver to a taker, for the handoffs whose code is not changed to ask | inside a run, the order of review, repair and landing is the control code itself, and asking a list there would change working code for a picture | the test that carries work across each entry |
| the steps of a run, held by the definition and by the code | this was so before the picture: the definition is followed beside a run and does not drive it | the harness compares the two on every run and records a difference, and the page says which one runs follow |
| what happens outside the harness, such as a team merging into its own branch | no code here decides it | the words say who does it |
| a handoff that rests on a role's judgment | a role may escalate and need not | the words say "may" |

### Alternatives weighed

| Way | For it | Against it | Decision |
|---|---|---|---|
| Tables by hand, compared with the code by tests (the earlier revision) | no running code changes | two statements of everything. The tests find some differences late, and the tables had already missed the intent repository and the choice of agent | rejected |
| Draw what the code already records about who moves next | nothing new to keep | the record is wrong for a change the merge queue sends back, and `ownership.Resolve` says who moves a waiting entry and not who gave it | rejected as the only source, and used for what it does decide |
| Work every arrow out by reading the source | no list | the order of calls does not say what is handed over or in what case, and the result would be a guess | rejected for arrows, and used to find a handoff left out |
| One list that all control code follows, the inside of a run and the merge queue included | one statement of everything | it rewrites the most delicate code in the product for a picture. The queue's worker goes on from saved records after any interruption and does not walk through steps in order | rejected |
| One short list that points at what other code owns, and that running code asks where it can do so with no change in behaviour | each fact has one place, and an entry is one line to add | two pieces of work before anything can be seen, and links in the middle column above still rest on tests | **chosen** |

## The rules

Each is held in code by a test, not left to habit.

1. **The picture states no fact that other code owns.** It asks that code. What the list of handoffs holds itself is who takes the work, the link, and the words.
2. **What is not configured is not drawn.** There is no empty place for it, and no words about it.
3. **Drawing changes nothing.** It reads and it writes nothing. The one record this design adds for the picture is written by the scheduler.
4. **Everything the picture says, the words say.** No difference rests on colour, position or a line's style alone.
5. **What could not be read says so in its own box.** It is never left out and never guessed.
6. **No secret and no person's account is shown.** Never shown: a credential, a token, an account's name, a channel's or a sender's identifier, a tool's arguments, a command, or the name of a person.
7. **What is not shown is counted.** A view that leaves arrows out says how many, and how to see them.

## The picture of the roles

### The boxes

- **The operator:** one box, always there.
- **One box for each configured agent.** The title of its role comes first, then its configured name, then its models. An agent filling a role definition of the project's own shows that definition's name too. Where a project has more than one agent of a role, the box of each one that is not first by name says: "The harness gives this role's work to", and the name of the one that is.
- **Each program manager** has its own box, with its lane. The box says what is configured: the interval in `triggers.every`, the events in `triggers.on`, or both. Where neither is set it says that it runs only when asked. The operator or the Lead Product Manager can ask any of them for a pass.
- **The reader of outside messages,** with its model, only where the intake section has a query that is on.
- **How a change lands:** one box, worded as the next section says.

**What is configured is not the same as what may start now.** While the operator has named epics, no program manager's pass starts, whatever its triggers say (`decidePass` in `internal/maystart/maystart.go`). The box does not change. Where that decision refuses such a pass, one sentence above the picture gives the decision's own reason.

**Program managers that are off or paused.** The Lead Product Manager decided that such a box stays and says so. No setting turns one off today. A change that adds one adds its words to the box, and the test under Models fails until it does.

**Not in the picture:** short sessions the harness runs for itself, such as the helper that answers a question about the repository. The outline names them in one line.

### How a change lands

One function in `internal/config` answers this from the settings, and the run asks it too. These are its answers:

| Way | `approvals.integration` | `execution.merge_queue` | `approvals.publishing` | What the box says |
|---|---|---|---|---|
| the harness lands it | `automatic` | off | either | The harness puts an approved change on the target branch. |
| the merge queue lands it | `automatic` | on | either | An approved change joins the merge queue. It is checked and reviewed again, combined with the target branch, and then it lands. |
| a person merges its pull request | `human` | either | `automatic` | The harness opens a pull request for an approved change, and a person merges it. |
| a person merges its branch | `human` | either | `human` | An approved change stays on its own branch, for a person to merge. No pull request is opened. |

This table is for the reader of this design. The function is the statement of it, and the picture holds no copy.

**A document in a separate intent repository** never joins the merge queue. Where the project has such a repository and the queue is on, the function answers for the two separately, and the box adds: "A document lands in the project's intent repository without the queue."

**By default a person merges, and no pull request is opened.** The shipped configuration sets both approvals to `human` (`internal/config/builtin/v1/bundle.yaml`).

**A project may also name a team's branch,** in `execution.upstream_branch`, that differs from the branch its work lands on. The box then adds: "The team then merges it into its own branch." This adds nothing where a person merges a change's branch, because the harness records no landing there.

**The picture reads settings and not the repository.** Where `approvals.publishing` is `automatic` and the repository has no remote of the configured name, a run opens no pull request (`resolvePublishing` in `internal/orchestrator/publish.go`). The outline says so in one line under the box wherever publishing is automatic.

### Models

A box shows its agent's own model at first sight. Opening it lists every model the agent may use, one line each, saying the model, the provider that serves it, and when it is used:

| Line | From |
|---|---|
| the agent's own model | the agent's `model`, `model_version` and `backend` |
| when the first has no capacity | the agent's `failover`, where it is on |
| for a program manager's own passes | `ProgramManagerPasses`, which reads `triggers.model` |
| for one named recurring task | that task's `model`, where the task names this agent |
| for work carrying a label | `execution.developer_models` |
| for one developer slot, first and second choice | `ResolveDeveloperEndpoints`, for each slot in `execution.developer_slots` |
| for a developer's first attempt, where runs start on a cheaper model | the settings read by `internal/config/cheaperfirst.go` |
| for coding a developer hands to a smaller session | the agent's or slot's `subagents`, where on |
| for reviews of code, and of documents | `ResolveReviewerEndpoints` |

Where a setting names a kind, such as `cheaper`, the resolver gives the model that kind means for that provider. The resolvers' answers also carry the account and where each setting was written. The reading copies out only the model, version, provider and the name of the setting.

**A test keeps this list whole.** It goes through every key the configuration accepts (`config.SchemaKeys`). Each key that names a model, and each key that decides when an agent runs, is either used by the reading or on a short list with the reason it is not shown.

### The handoffs the list starts with

These are what piece 2 begins from. It checks each one in the code again. **Once piece 2 is on main the list in the code is the only one, and the architect takes these tables out of this document,** so that they do not become a second statement.

A name such as `backlog.admit` stands for whoever is permitted the act that needs it.

**To and from the operator:**

| Gives | Takes | What | Where |
|---|---|---|---|
| the operator | the Lead Product Manager | what they want | `recordOperatorMessage` |
| the operator | a program manager | a request to look at something now | a pass on request |
| `concern.raise` | the operator | a question only they can answer | `recordConcerns` |
| `artifact.product.mutate` | the operator | a change to what the product is for, to approve | `recordWrites` |
| `artifact.design.mutate` | the operator | a question that a change to a design raises | `recordWrites` |
| `artifact.design.mutate`, where designs wait for approval | the operator | a design to approve | `recordWrites` |
| the developer | the operator | a proposed change to what the product is for | `collectAmendments` |
| `work.triage` | the operator | a stopped work item that needs a step only a person can take | `carryOutTriage` |
| `backlog.admit` or `report.handle-addressed` | the operator | a report that needs a step only a person can take | `recordReportHandling` |
| whoever may add a work item | the operator | a step in a work item that only a person can take | `humanGateAttention` |
| `lane-report.write` | the operator | work in its lane that only a person can move | `laneHumanBlockAttention` |
| the reader of outside messages, where a query puts its questions to a person | the operator | a message that no rule covers | `(*readerPass).ask` |

**Between the roles:**

| Gives | Takes | What | Where |
|---|---|---|---|
| the reader of outside messages | the Lead Product Manager | a message that may be work | `startIntakeRuns` |
| `backlog.admit` | a role that carries work in its own conversation | work to carry out there | `readmodel.ConversationWork` |
| `work-item.finished-note` | the Lead Product Manager | that work, finished | `recordFinished` |
| whoever may label a work item | the architect | a work item that waits for a design | `needsDesignWake` |
| the developer | the architect | a question the design has to answer | `returnForDesign` |
| whoever may add a work item | the developer | work to build | `Schedule` |
| `lane-report.write` | the Lead Product Manager | requests, and a summary of each pass | `recordReports` |
| `pass.request` | a program manager | a request to look at something now | `performPassRequest` |
| the architect, where each of the two has a task for it | the Lead Product Manager | what holds back each goal not yet met | `goalReviewLead` |
| the developer | the reviewer | a change to judge | `reviewChange` |
| the reviewer | the developer | what to fix | `handBackForRepair` |
| the document's owner | the reviewer | a document to judge | `PublishDocument` |
| the reviewer | the document's owner | a document to revise | `documentDelivery` |
| the document's owner | the development manager | a document that could not be published and that nothing judged | `handOverDocument` |
| the document's owner | the development manager | a new version of a document sent back too many times | `holdForReturns` |
| `work.triage` | the document's owner | whether that version is sent | `decideHeldDocument` |
| the developer | whoever owns the document | a proposed change to a document | `collectAmendments` |
| the developer | the development manager | a run that stopped | `StopGoesOnTheList` |
| the developer, or the reviewer | the development manager | a work item that cannot be met as it is written | `escalate` |
| `work.triage` | the developer | a decision to repair it, to run it again, or to start a work item next | `Carry` |
| `work.triage` | each role `EscalatesTo` gives | a stopped work item whose purpose or design is in question | `carryOutTriage` |
| `backlog.admit` | the development manager | what was decided about that item | `returnAnsweredEscalation` |
| `backlog.admit` | the development manager | a decision that work under way is no longer wanted as it stands | `carryOutInFlightDecision` |
| `work.triage`, where a hold follows several stopped runs | the Lead Product Manager | whether new work may start again | `decideBrake` |

**To and from how a change lands.** One end of each is that box.

| Drawn where | Gives | Takes | What | Where |
|---|---|---|---|---|
| always | the reviewer | the box | an approved change | `promoteApproved`, `handOverApproved` |
| a person merges | the box | the operator | a change to merge | `handOverApproved` |
| the harness or the merge queue lands it | the box | the developer | a change to bring up to date with the target branch | `continueOnRebaseConflict`, `catchUp` |
| the harness or the merge queue lands it | the box | the document's owner | a document that was refused there or no longer applies | `documentDelivery` |
| the harness lands it, with pull requests | the box | the development manager | an approved change that GitHub did not merge | `settleDroppedMergeWith` |
| the harness lands it, with pull requests | `work.triage` | the box | a decision to ask GitHub again to merge it | `CarryRearms` |
| the merge queue lands it | the box | the reviewer | the change combined with the target branch, to judge | `(MergeQueueWorker).ask` |
| the merge queue lands it | the box | the development manager | a change that failed there | `HandBack` |
| a person merges its pull request | the box | the developer | changes a person asked for on the pull request | `takeUpFeedback` |
| a person merges its pull request | the box | the developer | a change to bring up to date with the target branch | `handUpToDateConflict` |
| a person merges its pull request | the box | the development manager | an ordinary comment on the pull request | `listComment` |
| a person merges its pull request | the box | the development manager | a pull request that cannot be brought up to date | `refusePersonMergeUpdate` |
| a person merges its pull request | the box | the Lead Product Manager | a pull request closed without being merged | `returnPersonMergeClosed` |
| a team's branch is named, unless a person merges the change's branch | the box | the development manager | what the team said on its pull request | `listTeamFeedback` |
| a team's branch is named, unless a person merges the change's branch | the box | the Lead Product Manager | a team's pull request closed without being merged | `returnTeamPullRequestItem` |
| a team's branch is named | the box | the development manager | a target branch that cannot be brought up to date with the team's | `(*teamBranchRun).tell` |

Two more run from `work.triage` to the developer. Where a person merges a pull request, or a team's branch is named and changes land there: a decision to repair something said on a pull request (`(TeamFeedbackRepairer).CarryOut`). Where a team's branch is named: a conflict with it to resolve (`decideTeamConflict`).

Things that are easy to get wrong here, for whoever builds the list:

- **Nothing brings the architect's answer about a stopped item back to the development manager.** The harness does that only for the Lead Product Manager's (`Return` in `internal/orchestrator/triage.go`). So there is no such arrow.
- **No approval setting decides whether a change to what the product is for reaches the operator** (`PrepareConfirmation` in `internal/artifact/publication.go`). A change the Lead Product Manager records as consistent with intent is approved as hers. Every other one is the operator's. So that handoff has no condition.
- **A design can reach the operator where designs are approved automatically:** when its change raises a question only he can answer, and once for the first real version of the overview. Where a person merges, the harness confirms no design by itself, so each waits for him (`confirmDocument` in `internal/chat/documentpublication.go`). The condition for a design to approve is a function that code asks too.
- **Where a person merges a change's branch, nothing comes back from the box** unless a team's branch is named, and no arrow speaks of a pull request.
- **Where a person merges a pull request, the developer can get the change back with no role deciding:** for changes a person asked for, and for a conflict met while the harness brings the request up to date. Only an ordinary comment waits for the development manager. On a team's own pull request everything but an approval goes to her first.
- **A reviewer proposes no change to a document.** The harness reads proposals from a developer's reply and from no other. A program manager holds the permission, but nothing reads a proposal from its conversation yet (`declaredAhead` in `internal/rolecapability/bundles.go`).
- **A run or a health reading is not every program manager's.** The role holds both permissions, but only the one watching the factory-flow lane may use them (`outsideFactoryFlow` in `internal/chat/runinspect.go`). The box of any other does not claim them. The rule becomes one function that the conversation and the picture both ask.
- **A document that was judged and refused goes back to its owner,** never to a developer. The development manager has a part only where nothing judged it and trying again would not help, or after it was sent back three times in one conversation.
- **Where the harness takes a change up again by itself, nobody is handed anything,** so there is no arrow.

The picture and the outline give no number of attempts. The code is where those are set.

A check that fails before a review also sends the change back to the developer. No box stands for the checks, so that is not an arrow. It is shown in the steps of a run.

Two things that would draw an arrow between almost every pair of boxes are written inside the box instead: which agents may ask it a question, and that any role's reports reach it. A program manager's own reports are the exception above, because that is how it asks for work outside its lane.

Work handed over only while the operator has named an epic is not drawn, because naming an epic is not a setting. What an agent puts to the operator comes back to that agent as an approval, a refusal or an answer; the outline says so once, under the operator's box.

Where `approvals` has the operator approve work items or releases, an arrow for that kind goes to the operator from the agents that produce it.

### What became of the earlier ten tests

| Earlier test | Now |
|---|---|
| 1, each function named exists | gone. The test that carries work across each entry shows more |
| 2, every permission is used or listed | kept, under what is left out |
| 3, existing tests note the real giver and taker | kept, and it is the main test of a link |
| 4, the outcomes of the landing step in the shipped definitions | kept, because the definition is a separate statement |
| 5, a published change that waits, through `ownership.Resolve` | folded into going through `ownership.Kinds` |
| 6, the ways of landing, with and without a team's branch | kept, and it now compares with what a run does, the intent repository included |
| 7, escalations | gone, because the picture calls `EscalatesTo` |
| 8, the lists the code keeps | kept, with four more lists |
| 9, documents left for the operator | kept |
| 10, every place that puts a run back to work | kept, and widened to every call that delivers work |

### What is shown first

This checkout has about 10 boxes and more than 60 handoffs, which is too many to read at once.

- **Every box is always there,** with its role, its name and its own model.
- **The arrows of the usual delivery are drawn first:** the operator to the Lead Product Manager, work to build, a change to judge, what to fix, an approved change, and landing. A line under the picture says how many more there are.
- **A reader chooses what to follow:** delivery, design, repair, stopped work, documents, what reaches the operator, or everything. The path is a word on each entry in the list, except what reaches the operator, which is every arrow to or from that box. A test fails for an entry with no path.
- **One handoff at a time.** Choosing an arrow shows its two ends and its words, and offers the arrows of the same path that leave the box it arrives at. Back returns to the one before, and Reset to the start. Nothing lights up everything that can be reached, because through the arrows that come back that is nearly every box.

The outline always holds everything, grouped by box.

### How it is laid out

Go works out the boxes, the arrows, the words, and the positions for both a wide window and one column. The exported picture and the page need the same boxes, arrows, conditions and words. They need not put them in the same place, so the page may wrap or move a label for its window. A test compares what the two contain and not where it stands.

- **Wide:** the operator is at the top, then the roles that decide, then the developer and the reviewer, and last how a change lands. Program managers share a row, which wraps after four. An arrow between neighbouring rows is direct. A longer one runs in a channel of its own at the side.
- **One column,** for a window under 640 pixels: the same boxes in the same order. The arrows that leave a box are lines of text under it.

Two boxes with more than one arrow between them in the same direction get one line. It carries the words of each, up to three. Where there are more, it carries the first two and how many more there are.

Long names wrap inside their box and are never cut. A test lays out a configuration with twelve program managers and names of sixty characters, in both arrangements and with everything shown, and fails if two boxes overlap, if text leaves its box, if two labels overlap, or if an arrow crosses a box. The same input always gives the same bytes.

## The page and the command

**One page, named Workflow,** at `/workflow`, in the dashboard's menu beside Backlog and Delivery. The roles come first and the steps of a run are below them, each with a heading that can be linked to.

**The command:** `yoyo workflow draw` draws the roles and `yoyo workflow draw run` the steps of a run. `--format text` is the default and gives the whole outline. `--format svg` gives the picture. `--path` takes the name of a path, or `all`, and is `delivery` where it is left out. `--narrow` gives the one column.

Both read one new reading in the read model. This keeps [the rule that every surface shows one read model](../decisions/invariants/surfaces-project-one-read-model.md).

**Choosing a box** opens a panel beside the picture, or under the box on a narrow window. It says what the role is responsible for, what it may do in plain words, every model with when it is used, its arrows in and out, and which settings all of that came from. Each permission has one plain sentence in a table that a test holds complete. The panel has no control that changes anything.

**It behaves as the page for one document does.** That page already has a graph beside a list, a way to choose, and a way back to where the reader started. The Workflow page uses the same parts for these, and what is chosen is in the page's address, so the browser's Back works too. What is new for a picture, such as how an arrow and a chosen box look, is added to [the dashboard's styles](../parts/dashboard-styles.md) by the piece that builds the page.

**Reading it without a mouse, without colour and without the picture.** Every box and arrow is reached with Tab in the order it is drawn, opened with Enter and closed with Escape, which returns to it. The arrow keys move between the arrows of an open box. Browser tests cover that, visible focus, the smallest type, at least 24 pixels to tap, both colour schemes, long names, resizing the panel, and widths of 390, 820 and 1280 pixels with nothing off the side.

For the roles the outline looks like this:

```
program manager (factory-flow-pm), lane factory-flow
  model: sonnet, served by claude-code
  runs every 45 minutes, and when work in its lane lands or stops
  hands to the Lead Product Manager: requests, and a summary of each pass
  hands to the developer: work to build
  hands to the architect: a work item that waits for a design
  hands to the operator: work in its lane that only a person can move
  takes from the Lead Product Manager: a request to look at something now
  takes from the operator: a request to look at something now
```

**No running counts.** What is running now is on the front page and the work items page. A second place for it would be a second thing to keep right.

The SVG uses the names of the styles, never colour values. When the command writes one to a file, it adds a style block with the values for both schemes, and a test compares those with `dashboard.css`. Every name is escaped before it goes into an SVG.

## Which configuration is drawn

The scheduler reads the configuration file again before every pull (`openPull` in `internal/cli/schedule.go`), and a run keeps what its own pull read. The dashboard is a separate process and reads the file afresh when it needs it. So the file can hold a change that no pull has read yet, or one that no pull can read.

After each pull that loads the configuration, the scheduler works out the reading and writes one file, `workflow-picture.json`, in the product's state folder. It holds the reading, the configuration's revision, when that reading was first loaded, when it was last confirmed, and what was added, removed or changed since the one before.

**A failure to write it never stops a pull,** so an old file or none proves nothing about what the scheduler loaded. The page says when the reading was last confirmed, and claims nothing beyond that:

| When | What it says |
|---|---|
| confirmed within the last three pulls' time, and the file on disk gives the same reading | Drawn from the configuration last confirmed at 14:05 PST. |
| the same, and the file on disk gives a different one | The same, then: The file has changed since, and the change was not in use at that time. It lists what differs. |
| the same, and the file on disk cannot be loaded | The same, then: The file cannot be loaded now. It gives the reason, without any value from the file. |
| not confirmed for longer than that | Last confirmed at 14:05 PST. Whether it is still in use is not known. Where no scheduler is running, it says that too. |
| there is no such record, or it cannot be read | Drawn from the file as it is now. Whether it is in use is not known. |

While the page is open it asks again as the other pages do. When the reading has changed it draws again, says what was added, removed or changed, and keeps the box that was open and the place the reader had scrolled to. If the open box is gone, the panel says so.

**About the new file.** It has one writer, the scheduler. It holds back no work and remembers nothing that is owed, so it is not a record of waiting work. If it is lost, the next pull writes it again. It follows [the rules for records several builds share](../decisions/records-shared-across-builds.md). It holds only what the picture may show, so rule 6 is kept where it is written.

## The steps of a run

Below the roles, the page draws the workflow definition a run of this project follows, from the same compiled definition the harness loads. For each step it shows the step, what it does, and where each outcome goes, with words for "goes back to" and "ends". Steps are ordered by their distance from the start.

The labels come from the configuration:

- **Who does it.** Where the step's action calls an AI provider, it is the agent that does that role's work. Where it does not, it is the harness.
- **Which checks run,** by the name of each check and never its command. Where a check has no name apart from its command, it is counted.
- **How it lands,** in the same words as the box in the roles picture.

Seven facts about the code have to be shown truthfully:

1. **The definition is followed beside a run and does not drive it** (`internal/orchestrator/declarative.go`). So where `execution.declarative_delivery` is off, or the project's own copy differs from the one the build ships (`DeliveryDefinitionDrift`), the page says so, says that runs follow the built steps, and lists what differs.
2. **A project where a person merges follows another definition,** `delivery-human-approval`. The page draws the one this project's runs are given.
3. **Where that project opens no pull requests, its publishing step opens none.** Where `approvals.publishing` is `human`, the page says beside that step: "This project opens no pull requests, so the change stays on its branch."
4. **Where the merge queue lands changes, a run ends when its change joins the queue.** What can happen to the change after that is the arrows from the box in the roles picture, and not the outcomes of the run's landing step.
5. **Who hears of a stopped run is decided by one function, not by which end it reached.** The next section says what the picture shows for it.
6. **A run can end in ways the definition has no outcome for.** In two of them a role hands the item on (`raisesAnEscalation` in `internal/orchestrator/declarative.go`): a work item that cannot be met goes to the development manager, and one that needs an answer from the design goes to the architect. The others are failures. Under the steps the page describes the two with the words of their handoffs, and then says: "A run can also end because something failed that these steps do not name." It never presents the two as the whole list.
7. **Some summaries in the shipped definitions have to be reworded before they are shown.** The one at the top uses a word the operator has ruled out, the one named in the last of the operating rules. The summary of the `blocked` end says a person decides, where it is the development manager. The summary of the `abandoned` end says there is nothing for anybody to decide, which is not true of every run that ends there. The piece that draws the steps rewords them in the shipped definitions, and in this repository's own copy under `.yoyodyne/workflows` in the same change, because a summary counts toward the definition's digest. That path needs a grant on the work item.

### What the picture says about a run that stopped

The definition has two ends for a run that stopped, `blocked` and `abandoned`. Neither says by itself whether anybody is asked to decide. `State.StopGoesOnTheList` in `internal/runstate/runstop.go` decides that for each run.

**The page does not repeat that function's cases.** Under the two ends it says: "When a run stops, the harness decides from the run's record whether the development manager has to decide what happens next. Her list shows which runs those are." This design does not list the cases either. Two earlier versions of this section listed them in words, and both were wrong.

A run that publishes a document has a sentence of its own: "A document that was judged and refused goes back to the role that owns it. One that could not be published, and that nothing judged, goes to the development manager when trying it again would not help."

A test fails if the summary of either end says who decides, or that nobody does.

## The merge queue

**Its inside is not drawn, and it gets no description of its own.** The earlier revision gave it a file, `queue.workflow.yaml`, that no code would have followed. The queue's worker is not a set of steps that a list could drive. It takes up whatever its saved records say is unfinished, may check two candidates at once, and waits on the machine, on GitHub and on the target branch. A list the worker followed would mean rewriting it. A list it did not follow would be a second source.

What a reader needs is there: the box says what the queue does in one sentence, and the arrows say who gets a change back. What the queue is doing with each change at this moment is already shown from its own records where the queue is shown today (`internal/readmodel/mergequeuesteps.go`).

**Unless the queue lands this project's changes, the words "merge queue" are nowhere** in the picture, the outline or the steps. A switch that is off and one that is absent each have their own test, because each is a file somebody can write.

## The other findings of the review

These are the reviewing agent's advice. None of them is the operator's ruling. The Lead Product Manager gave a view on each, and the decisions here are the architect's.

| Finding | Decision | Why |
|---|---|---|
| 1. Too much at once | accepted, with every role, program manager and own model kept at first sight | the operator asked to see those. The other models are one step away, in the panel |
| 2. Following a path | accepted. Named paths, one handoff at a time, Back and Reset, all in the first page. The earlier last piece goes | highlighting everything that can be reached lights nearly every box |
| 2. A prototype of the whole experience first | changed. The picture from the command line is what the operator sees early | it is drawn from the real configuration, and a prototype would be a second thing to throw away |
| 3. Fit with the dashboard | accepted: role names first, the document page's parts for choosing and returning, new conventions in the dashboard's styles, and the list of browser tests | the reader learns one way of moving about |
| 3. Links from a role to its documents and work | declined for now | no record ties a role to a document or to a filtered list of work, and a table of such links would be another thing kept by hand. The change that adds a choice of role or lane to the work items page can add the link |
| 4. Run and health readings are only for one program manager | confirmed and corrected | see the notes under the tables |
| 4. The operator can ask for a pass too | confirmed and corrected | the comment on `ProgramManagerPasses` in `internal/config/lane.go` says so |
| 4. Events as well as an interval, and named epics stop passes | confirmed and corrected | what is configured and what may start now are two sentences |
| 4. An old or missing record proves nothing | confirmed and corrected | the table of sentences now says what is not known |

## What goes from the earlier design

- The description of the merge queue, its loader and its test, and `yoyo workflow draw queue`.
- The descriptions of intake and of what happens after a change lands, the overview with one box for each workflow, and output in Mermaid. The revision before this one had already dropped these.
- The rule that no code may be driven by a description. There are no such descriptions now, and the list of handoffs is meant to be asked.

**A passage elsewhere that this makes out of date.** The section "Definitions and validation" of [configurable workflows](configurable-workflows.md) ends with a paragraph that begins "A definition can also be drawn." It says this design adds fixed descriptions of intake, the merge queue and what happens after a change lands. There are none. Until that paragraph is corrected, this document is the one to follow. It is replaced by:

> A project's workflow can also be drawn. [A picture of the workflow](workflow-diagrams.md) sets `yoyo workflow draw` and a dashboard page. Both show first the project's roles, their models and who hands work to whom, and then the steps of the definition a run follows. Code that is not a definition, such as the merge queue, gets no description of its own, because that would be a second statement of what the code does. Drawing adds nothing a definition may configure, and it is not the visual authoring the conversion order below leaves for demonstrated need: it shows how the project is set up and never edits it.

The architect owns both documents and publishes that correction as its own revision, once this one is on main.

## What to build

In this order. Sizes are changed lines, code and tests together. The Lead Product Manager admits and orders these; the development manager may split them further. None of this is asked for while the present epic on the document tree has the developers.

| Piece | What | Size | Work item |
|---|---|---|---|
| 1 | **One answer for each fact.** One function for how a change lands, asked by the run; one for which agent does a role's work, in place of three copies; one for which program manager may read runs and health; and the merge queue recording who it gave a change back to, with status showing that. Nothing else changes in what the harness does. | about 450 | new |
| 2 | **The list of handoffs,** with the tests for an arrow that cannot happen and for a handoff left out, and the two places that ask it who takes the work. | about 600 | new |
| 3 | **The roles picture from the command line.** The reading of agents, each agent's own model, and program managers; the layout, wide and one column; text and SVG; the paths; `yoyo workflow draw`. It draws from the file as it is now and says so. | about 700 | change yoyodyne-ifd.436.29 to this |
| 4 | **The Workflow page.** The page and its place in the menu, choosing a path, one handoff at a time with Back and Reset, the outline, keyboard use, both colour schemes, and the additions to the dashboard's styles. | about 700 | change yoyodyne-ifd.436.33 to this |
| 5 | **Every model, and boxes that open.** The remaining model lines with the test that keeps the list whole; the panel, the plain sentence for each permission, and the settings each box came from; and the guide's description of the page and the command. | about 700 | change yoyodyne-7i1g6.2 to this |
| 6 | **The configuration in use.** The scheduler's file, the sentences at the top, what changed, and drawing again in place. | about 500 | keep yoyodyne-7i1g6.3, with the new sentences |
| 7 | **The steps of a run,** with their labels, below the roles and as `yoyo workflow draw run`; the seven facts, with the reworded summaries and their test. | about 600 | keep yoyodyne-ifd.436.30, with fact 4 changed |

Piece 2 needs piece 1, piece 3 needs piece 2, and pieces 4 and 7 need piece 3. Piece 7 also adds its part to the page, so it comes after piece 4. Pieces 5 and 6 need piece 4.

**Retire three:** yoyodyne-ifd.436.31, the merge queue's description; yoyodyne-ifd.436.32, the descriptions of intake and of what happens after a landing; and yoyodyne-7i1g6.4, following a path, which is now in pieces 3 and 4.

**Pieces 3, 4 and 5 are the largest on purpose.** In piece 3, the reading or the layout alone would give nothing to look at or to test the epic's conditions on. In piece 4, a page without a way to choose a path would show either too little or too much. In piece 5, the panel is where a reader sees when each model is used, so its lines and the panel are checked together. Until piece 5 is on main, a box whose agent has another model set says "and others, not shown yet".

Until piece 6 is on main, the page and the command draw the file as it is now and say exactly that. They never claim it is in use.

## The epic's four conditions, and the test that shows each

Each test loads a configuration from a file, as the harness does, and looks at the text, the wide SVG and the narrow SVG, with every path shown. Each piece that adds a surface runs the same four on it, in the browser for the page.

| Condition | Test | What it does |
|---|---|---|
| no merge queue configured, none shown | `TestNoMergeQueueAppearsWhenItIsOffOrAbsent` | With `approvals.integration: automatic`, two cases: `merge_queue: false`, and no such key. The words appear nowhere, and how a change lands is still there, with its arrow back to the developer. A third case turns the queue on while a person merges, and the words still appear nowhere. A fourth turns it on with automatic integration, and finds it. |
| every program manager has its own box | `TestAProgramManagersBoxComesAndGoesWithItsConfiguration` | Adds one by name and lane, and finds its box, the arrow for its requests and the arrow for work it admits. Removes it, and finds no box and no arrow of its own. With none at all, no words mention one. |
| every agent's box shows its model now | `TestABoxShowsTheModelConfiguredNow` | For every configured agent, changes its model and finds the new one and not the old. Piece 5 repeats it for a slot, a label, a failover and a trigger. |
| nothing is written by hand | `TestAPictureOfAnotherConfigurationHoldsOnlyWhatItConfigures` | Draws a project with other agent names, other models, a role definition of its own, fewer roles and its own workflow. Every name in the picture is in that configuration, and none of this project's names appears. |

## Cost, restarts and failures

Drawing calls no AI provider. The reading is worked out from a configuration the scheduler has already loaded, once for each pull, and one small file is written then. A restart loses nothing. An agent or setting that cannot be read marks its own box and leaves the rest of the picture whole.

Who took a change the merge queue sent back is a new field on the queue's own record, and it may be absent. A record written before it, or by an older build, has none. Status then says that who took it was not recorded, and names nobody.

## Other ways rejected

The ways of holding the facts are weighed above, under one source for each fact. These are about the rest.

- **A list of arrows in the configuration.** A person would then draw the picture by hand in another file. It could say that the reviewer hands work to the architect while the code does nothing of the kind.
- **Arrows worked out from past runs and conversations.** A new project would have none, and one that never had a stopped run would lack that arrow.
- **Drawing in the browser with a script library, or with an outside program.** The first would work out the boxes and arrows a second time. The second would have to be installed on every machine.
- **Drawing the file as it is on disk, always.** It would show a change as though it were already active when the scheduler had not read it, or could not.
- **Asking the running scheduler.** It serves nothing to other processes, and the page would be blank whenever it was stopped.

## What a reviewer can check

- No role, agent, model, program manager or step is named in the drawing code or in the page's files.
- No entry in the list of handoffs states a permission, a setting's value, a reason for the operator or a model. Each names the code that owns it.
- The run and the picture ask one function how a change lands, and there is one function that chooses an agent for a role.
- The status of a change the merge queue sent back names the development manager where she got it, the developer where the change is being brought up to date, and nobody before it was given.
- Changing who takes an item that waits for a design, in the list alone, changes both the picture and whom the harness wakes.
- Removing an entry from the list fails a test, and so does adding one that no test carries work across.
- With two agents of one role, the arrows go to the first by name, and the other's box says so.
- With the merge queue on and a separate intent repository, the box says that a document lands without the queue.
- The picture of the shipped configuration says that a person merges and that no pull request is opened. It has no arrow about a pull request and no words about a merge queue.
- That picture has arrows from the development manager to the Lead Product Manager, to the architect and to the operator for stopped work items, and one back to her from the Lead Product Manager. It has none from the reviewer that says a change to a document is proposed.
- Every view that leaves arrows out says how many. The outline holds them all.
- The page and the exported picture hold the same boxes, arrows, conditions and words for the same path.
- The page lists no cases for which stopped runs reach the development manager, and does not present the two endings in which a role hands the item on as every ending the steps do not name.
- No sentence at the top of the page claims more than when the configuration was last confirmed.
- The four tests of the epic's conditions pass on every surface the change adds.
- `workflow-picture.json` has one writer and holds nothing rule 6 excludes. A test with a configuration full of accounts, tokens, channels and people finds none of them in the file or on the page.
- Drawing writes nothing.

## Still open

- **The look.** The operator has seen a prototype and has not said whether its look is right. A change he asks for is a change to the layout in piece 3 and to nothing else here.
- **What a person says on a document's pull request.** Whether the code that acts on a developer's pull request also acts on a document's, and who then gets the document back, was not followed. Piece 2 finds out, and adds an entry for the document's owner if one is needed.
- **The handoffs not traced from end to end.** Three were traced for this revision. For the others the function was found, and for some what it hands over was not followed. The ones for outside messages, and for a step only a person can take, are the least certain. Piece 2 has to carry work across each, which settles it, and corrects the list where a table here is wrong.
