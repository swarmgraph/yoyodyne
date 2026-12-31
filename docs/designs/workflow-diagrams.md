---
id: workflow-diagrams
kind: design
title: 'A picture of the workflow drawn from the configuration: the roles, their models, and who hands work to whom'
supports:
    - v1-goals
    - configurable-workflows
covers:
    - internal/workflow
checked_at: 575fea716704a06554ea5e45e94a219bf123f29a
built: proposed
parent: configuration
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-31T01:43:42.169645Z
    reason: 'Two changes to the section on the roles, cut further because the last try was 241 bytes over the size a design may be. (1) The approved change about who proposes a change to a document: with the change that makes one edit made in chat and on the document page end as one proposal (yoyodyne-6iudq), a conversation''s reply is read for proposals too, so the list of handoffs gains those entries and the picture draws the Lead Product Manager''s proposals to the architect. (2) The operator''s direction of December 30, 2026: changing supported settings from the picture later has to stay possible. A short part says what keeps it possible, and no editor is designed. Some rows are joined, with a sentence saying that a joined row is one entry for each giver or taker.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-31T01:43:42.169645Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 277, for document-277.1 under the automatic approval policy
---
# A picture of the workflow, drawn from the configuration

Part of: overview > configuration

## What this is for

On December 29, 2026 the operator asked for "a visual representation of the workflows -- for example, PM -> architect, dev manager, reviewer, developer, etc.", and said it "should be built dynamically from the configurations as they're defined." He wants to see at a glance who hands work to whom in this factory as it is set up now, and to trust the picture because nobody drew it by hand.

On December 30, 2026 he added: "I'd like real attention paid to that so we avoid having having multiple sources of truth about anything, especially this." This revision answers that. It changes where each fact in the picture comes from, and it removes the parts of the earlier revision that would have been a second statement of what the code does.

The page shows the roles first and the steps of a run below them. It serves the goal that the harness's surfaces read clearly, and the brief's goal that the operator can see what the system does on their behalf. The work is the epic on a picture of the workflow (yoyodyne-7i1g6). It builds on [configurable workflows](configurable-workflows.md), which made the steps of a run a definition a person can read.

What this says about how a change leaves the merge queue was read at main 67b81a843 on December 30, 2026. What it says about the other handoffs traced below, the development manager's decisions, how a role is chosen for a pass, how an agent is chosen for a role, and program managers was read at main 8e5eff38c the same day. The rest of what it says about the code was read between main 9dadde116 and da65beed1 on December 29, 2026. Nothing was run to confirm any of it.

## A short account for the operator

The earlier design kept three tables of arrows by hand, and a file describing the merge queue, with tests to compare them with the code. Tests of that kind find a difference after somebody has made one. They do not stop there being two statements.

Reading the code showed that this is not only a risk for the picture. When the merge queue sends a developer's change back for repair, its record can say that the developer moves next. The developer gets the change only where it has to be brought up to date with the target branch. Otherwise the development manager gets it, to decide. The queue's status repeats the record, so in that case it names the wrong role today. It is right about the changes the queue itself records as the development manager's. A picture that copied the record would have been wrong wherever status is.

So the rule is now: the picture reads each fact from the place the running code acts on. Where the code has no single place, one is made first, and the running code uses it as well. What stays written by hand is a few words for each handoff, and the link between who gives and who takes where no code can be asked. A test has to carry real work across every link. The merge queue gets no description of its own, because the only honest ways to have one were a second statement or a rewrite of working code for the sake of a picture.

The cost is two pieces of work before there is anything to look at, and no drawing of the inside of the merge queue.

## The rules

Each is held in code by a test, not left to habit.

1. **Nothing in the picture is a second statement of what the code does.** Every fact comes from the place named in the next section.
2. **What is not configured is not drawn.** There is no empty place for it, and no words about it.
3. **Drawing changes nothing.** It reads and it writes nothing.
4. **Everything the picture says, the words say.** No difference rests on colour, position or a line's style alone.
5. **What could not be read says so in its own box.** It is never left out and never guessed.
6. **No secret and no person's account is shown.** Never shown: a credential, a token, an account's name, a channel's or a sender's identifier, a tool's arguments, a command, or the name of a person.

## One source for each fact

This is the decision on the review's finding about more than one source of truth.

### Who owns each kind of fact

| Fact | The one place it is held | How the picture gets it |
|---|---|---|
| which agents, program managers and lanes there are | the configuration | reads the loaded configuration |
| each model, and when it is used | the configuration, through the code a run uses to choose a model | calls that code |
| which agent does a role's work | one function, new in piece 1 | calls it |
| who may give work by an act in a conversation | the permission the conversation checks before the act | asks whether each agent holds it, through `AgentConfig.Holds` |
| who moves a waiting thing the ownership registry has a rule for | `ownership.Resolve` | calls it with the kind of entry and the facts the handoff names |
| who takes any other piece of work | the list of handoffs | reads the list |
| to whom any role escalates | `ownership.EscalatesTo` | calls it |
| which role owns a document | `artifact.Owner` | calls it |
| what has to reach the operator, and why | `internal/ownership/registry.go` | names the kind of entry there |
| which stopped runs reach the development manager | `State.StopGoesOnTheList` | says that the harness decides, and never lists the cases |
| how a change lands | one function, new in piece 1 | calls it |
| who was given a change the merge queue sent back | the queue's own record of the entry, written by the one step every such change goes through, new in piece 1 | names the entries of the list that step can record |
| the steps of a run | the workflow definition | draws the compiled definition |
| what the inside of the merge queue is doing | the queue's records, shown on the surfaces that already show them | not drawn |
| the words beside an arrow, and which path it belongs to | the list of handoffs | reads the list |
| where a box stands on the page | the layout code | it is not a fact about the workflow |

### The list of handoffs

There is one list, in Go, in `internal/workflow/handoffs`. Each entry has:

- an identifier;
- **who gives:** the act in a conversation whose permission is checked; or the developer or the reviewer, where the work comes out of a run; or the operator, the reader of outside messages, or how a change lands;
- **who takes:** a kind of waiting entry and its facts, where the ownership registry has a rule for what is handed over. Otherwise a role, the owner of the document, the operator, or how a change lands;
- **when it applies:** nothing, or the name of a function that the running code also asks;
- the few words on the arrow, and which path it is part of.

**It repeats nothing another place holds.** An entry names an act and not the permission for it. It names a function for a setting and not the setting. Where the registry decides who moves next, it names the registry's kind and not the role.

**The registry comes first.** `ownership.Resolve` already decides who moves an item that waits for a design, a stopped run, a decision about work under way, and a pull request that was dropped or cannot be brought up to date. For those the entry holds no role. A test fails if an entry states a role itself while going through a kind the registry has a rule for.

**Running code that names the role itself is changed to ask,** where it can ask with no change in what it does:

| What is handed over | Where the role is chosen today | What it asks |
|---|---|---|
| an item that waits for a design, to the architect | by name in four places. Three start the ordinary pass: `needsDesignWake` and `claimNeedsDesignWake` in `internal/orchestrator/needsdesignwake.go`, and the candidate for that pass in `internal/orchestrator/recurringfirings.go`. The fourth is `otherHolds` in `internal/readmodel/epicstate.go`, whose answer starts the pass while epics are named | the registry's rule for held work, which already says the architect |
| the daily review of unmet goals, to the Lead Product Manager | `goalReviewWired` in `internal/orchestrator/goalreview.go`, through `productManagerTask` in `internal/orchestrator/criticalreports.go` | the list |
| a design that landed naming pieces to build, to the Lead Product Manager | `designLandingsWaiting` in `internal/orchestrator/designlandingwake.go`, through the same `productManagerTask` | the list |

For the last two, `productManagerTask` and `architectTask` become one function that takes a role and gives the first enabled recurring task that wakes it. The caller passes the role the list gives. The pass that delivers critical reports goes on passing the Lead Product Manager itself: any role's reports reach her, which the picture writes inside her box and not as an arrow.

**The taker is a role, because that is how the code chooses.** The earlier revision drew an arrow to every agent with a certain permission. The code does not do that. For a run, a pass or a question, it takes the first agent of the role in the order of their names (`agentForRole` in `internal/orchestrator/pipeline.go`, `agentNameForRole` in `internal/cli/run.go` and again in `internal/orchestrator/reports.go`). So a project with two reviewers would have been shown an arrow to one that is never given a change. An agent that fills a role definition of the project's own still counts as its role, because the configuration resolves it to the shipped role it extends. Program managers are the exception: each has its own work.

**The giver is whoever may do the act.** The operator can hold a conversation with any agent by its name, so there the arrow is drawn from every configured agent that holds the permission. No agent gets an arrow to itself.

### Three handoffs, from the code to the picture

**An approved change into the merge queue, and back.**

1. The run asks whether changes land without a person (`automatic`, in `internal/orchestrator/pipeline.go`), and then whether this one goes to the queue (`admitsToMergeQueue`, in `internal/orchestrator/mergequeueadmission.go`). The second function also refuses any change that lands in a separate intent repository. The earlier revision restated these two as a table of settings and missed the intent repository.
2. When the queue cannot land the change, it records why, what follows, and who should move next (`MergeQueueHandback`, in `internal/runstate/mergequeuelanding.go`). For a change one developer wrote, with repair attempts left, that can be the developer.
3. One step of the queue then gives the change to somebody: `handBack` on `queuePromotion`, in `internal/orchestrator/mergequeuerecovery.go`. Everything that sends a change back goes through it, a person's command and the development manager's own decision to set the change aside included. It has two routes:
   - **Straight to the development manager's list,** through `Report`: a failure no single change answers for, a run that lacks what a repair needs, a change she set aside, and an approved change withdrawn from the queue a second time.
   - **To the change's run,** through `MergeQueueRunHandback.HandBack`: everything else. That function first tries to have the change brought up to date with its target branch, or puts it back in the queue where it merges again. If the queue let the change go for a reason that says nothing about it, the harness takes it up again. Where the work item is already closed, it writes a note on the item and nothing else. Otherwise the run is stopped. If the run's record will not take what this writes, the step takes the first route after all.
4. The queue's status (`internal/readmodel/mergequeues.go`) says the next move is that of whoever step 2 recorded, except for a change that was let go, where it gives only the reason. So it is right for the first route. It is wrong for a developer's change that was sent back for repair and not brought up to date, because the development manager has it. It is wrong for a document that was refused, because its owner has it.

*What changes:* one function says how a change lands, and both the run and the picture ask it. And the step in point 3 records what became of the change, on the queue's record of the entry, in the same save that already records when it was given. `HandBack` tells the step what it did, and `Report` always means the development manager. Neither writes the record itself. What can be recorded is a closed list:

| What became of it | When | On the picture |
|---|---|---|
| given to the developer, to bring it up to date | the change was put back in its run for that | an arrow |
| given to the development manager | by the first route; or the run was stopped and `State.StopGoesOnTheList` puts it on her list | an arrow |
| given to the owner of the document | the run was stopped and `State.DocumentJudged` says the document has to be revised | an arrow |
| back in the queue | the change merges again as it is | none: nobody is handed anything |
| taken up again by the harness | nothing judged the change; or its run has no developer, and the harness makes it again | none, for the same reason |
| given to nobody, because its work item was already closed | the item was closed while the change waited | none, for the same reason |

Status shows this record: who was given the change and when, or that nobody was and why. Until the step has finished, status says that the change has not been given to anybody yet, and why where that is known. The second column says which code is asked. The step works nothing out for itself that one of those functions already decides.

Two ways out of the queue do not go through that step, and each is already recorded where it happens: a change moved to the other kind of queue, and an entry the development manager passes over because the queue cannot get past it. Status already says both. A change found already on the target branch does go through the step, and stays recorded as landed.

*What is drawn:* one arrow into the box for how a change lands, and the three arrows out of it in the table. None is taken from the record in point 2.

**A stopped run to the development manager, and her decision.**

1. When a run stops, the store asks one function whether she has to decide (`State.StopGoesOnTheList`, in `internal/runstate/runstop.go`) and marks the stop with the answer. Her list is worked out from that mark.
2. Her decision is one of a closed list of words, and only a conversation holding the permission `work.triage` can record it. The whole list is the one her conversation accepts: `triageDecisions` in `internal/chat/triage.go`. It has twenty words: the twelve in `TriageDecisionVocabulary` and eight of the conversation's own.
3. What each hands over is one of these:

| Her decision | Who gets work from it |
|---|---|
| `repair`, `rerun`, `start`, `repair-from-feedback`, `give-back-claim` | the developer |
| `rescope`, which splits work off into a child item, and `retire-raise`, which puts the item back in the queue | the developer, when the item is pulled like any other. No arrow of their own |
| `rearm` | how a change lands: GitHub is asked again to merge |
| `escalate` | whoever `ownership.EscalatesTo` names for her |
| `retry-document` | the reviewer: the same text is published again by a fresh run |
| `retire-document`, `retire-kept-change`, `wait`, `stop`, `proceed`, `cause-cleared`, `cross`, `leave-claim-spent`, and the two about a cleanup, to try it again or to stop trying | nobody. Each is on the short list of things that hand nothing over, with this reason |

*What changes:* nothing in how she decides. *What is drawn:* an arrow to the role the registry gives for a stopped run, and the arrows in the table. The page never lists which stops reach her.

**An item that waits for a design.**

1. An agent that may label adds the label in its conversation, or a developer says that the design has to answer something first and the harness adds the label (`returnForDesign`, in `internal/orchestrator/pipeline.go`).
2. The registry says the architect moves such an item (`heldWorkRule`, in `internal/ownership/registry.go`). Status asks it.
3. At each pull the scheduler reads the label and not who set it, and starts a pass of the architect. It does not ask the registry. The four places in the table above name the architect themselves.

*What changes:* those four places ask the registry. *What is drawn:* an arrow to the role the registry gives, from each agent that may label, and one from the developer.

### When somebody adds a handoff

They add one entry to the list. The code that hands the work over asks the registry who takes it, where the registry has a rule for it, and that entry where it has not. They add or change one test that carries real work across it. If it depends on a setting, the entry names the function their code asks. They change nothing in the drawing, the page or this document.

### How an arrow that cannot happen is caught

- Where the running code asks the registry or the list, a wrong taker would send the work to the wrong role, and the ordinary tests of that code fail.
- Every entry has to be crossed by a test that carries work through the real code. That test compares the role that got the work, and the role or act it came from, with the entry. An entry no test crosses fails.
- An act that no configured agent is permitted has no arrow, because the picture asks the same permission the conversation does.
- A handoff that depends on a setting asks the function the run asks. A test draws every combination of the settings for landing and compares it with what a run does under the same settings.

### How a handoff left out is caught

- **The lists the code already keeps are gone through whole:** the ways work starts (`maystart.Paths`), the kinds of entry on the development manager's list (`triage.Classes`), every decision her conversation accepts (`triageDecisions`), the acts a role may ask for (`trackerActionNames`), the kinds of waiting entry that have an owner (`ownership.Kinds`), the roles each role escalates to, the ways a change can leave the merge queue (`MergeQueueContinuation`) and what can become of it then (the closed list above), and every permission there is (`capability.All`). Each member is named by a handoff, or is on a short list with the reason it hands nothing over. A new member in neither place fails. `triageDecisions` and `trackerActionNames` are private to `internal/chat`, so the test that goes through those two is in that package and reads the lists themselves. No copy is made for it.
- **The calls that deliver work are found in the source,** as `internal/maystart/launches_test.go` already finds every place that starts a developer. The calls are: starting a developer or making a run live again, asking a reviewer, starting a role's pass, putting an entry on the development manager's list, telling a document's owner, and opening a follow-up for a role. Each place found is named beside a handoff, or on the short list with a reason.

**What this cannot catch** is work handed over in a wholly new way that uses none of those calls and adds to none of those lists. The comment above the list tells the reviewer of such a change to look for its entry.

### What stays duplicated, and why

| What | Why it stays | What holds it |
|---|---|---|
| the words on each arrow | words for a person cannot be worked out from code | they are kept beside the entry and nowhere else |
| the link from a giver to a taker, for the handoffs whose code is not changed to ask | inside a run, the order of review, repair and landing is the control code itself, and asking a list there would change working code for a picture | the test that carries work across each entry |
| the steps of a run, held by the definition and by the code | this was so before the picture: the definition is followed beside a run and does not drive it | the harness compares the two on every run and records a difference, and the page says which one runs follow |
| what happens outside the harness, such as a team merging into its own branch | no code here decides it | the words say who does it |

### The alternatives, and what each would cost

| Alternative | For it | Why it is not chosen |
|---|---|---|
| three tables kept by hand, with tests against the code | the least change to running code | two statements of one fact, which tests find apart only after the event |
| all handoffs driven from one table, runs included | no duplication at all | it rewrites the order of review, repair and landing, which works, for the sake of a picture |
| arrows in the configuration | a project could read them there | a person would then draw the picture by hand in another file, and it could say what the code never does |
| arrows worked out from past runs and conversations | always true of what happened | a new project would have none, and one with no stopped run would lack that arrow |
| a description of the merge queue beside its code | its inside could be drawn | it is a second statement of the queue, or a rewrite of the queue to follow it |
| the function that gives a change to its run recording who got it | one small change | several kinds of change reach the development manager without that function, so status would say that nobody has them |
| the chosen one: ask the running code, with one short list for the rest | one place for each fact, and a real fault in status is mended on the way | two pieces before anything can be seen, and no drawing of the queue's inside |

**The browser and the exported file share one meaning, and need not share one drawing.** The arrows, words and order come from one reading. Go works out the positions for both, because a second layout in the browser would be a second thing to keep right. Another layout could replace it later without touching any fact.

## What was decided on the review's other findings

These were the reviewing agent's suggestions, not the operator's.

1. **Too many lines at once: accepted.** The page opens on the usual delivery route, with every box and every agent's own model shown. The reader chooses to see one path or all handoffs. The outline always holds everything.
2. **Following a path: accepted, and changed.** Highlighting everything reachable from a box would light nearly all of them, because work goes round. Instead there are named paths, followed one handoff at a time, on the first page that is built. The earlier last piece is no longer needed.
3. **Fit with the dashboard: accepted.** Readable role names come before configuration keys. Choosing, filtering, the list with the same choices, and returning to one's place work as on the document graph. A role links to a document or to work only where a record already ties them. The diagram's parts are added to the dashboard's list of parts by the piece that builds them.
4. **Accuracy: each point was checked in the code, and all four hold.**
   - Only the program manager of the lane `factory-flow` may read runs, although the permission is held by the role (`outsideFactoryFlow` in `internal/chat/runinspect.go`). The panel asks that function's rule, so another lane's box does not claim it.
   - The operator as well as the Lead Product Manager can ask a program manager for a pass (`internal/cli/agentpass.go`). There is a row for each.
   - A program manager's set times and events are not the same as whether a pass may start. While the operator has named epics, its passes do not start (`internal/maystart/maystart.go`). So the box says "set to run", and the outline says that the harness decides at the time whether a pass starts.
   - A missing or old record of the loaded configuration proves nothing about what is active. The section on that says "last confirmed" and "not known".

## The picture of the roles

### The boxes

- **The operator:** one box, always there.
- **One box for each configured agent.** It carries the title of its role first, then the agent's configured name, and its models. An agent filling a role definition of the project's own shows that definition's name too.
- **Each program manager** has its own box, with its configured name and its lane. The box says when it is set to run: the interval in `triggers.every`, the events in `triggers.on`, both, or "runs only when asked" where neither is set.
- **The reader of outside messages,** with its model, only where the intake section has a query that is on.
- **How a change lands:** one box, worded from the settings as the next section says.

**Not in the picture:** short sessions the harness runs for itself, such as the helper that answers a question about the repository. They take no work from a role and hand none on. The outline names them in one line.

### How a change lands

One function, new in piece 1, gives one of these answers from the loaded configuration. The run asks it, and so does the picture.

| Way | What the box says |
|---|---|
| the harness lands it | The harness puts an approved change on the target branch. |
| the merge queue lands it | An approved change joins the merge queue, which lands it. |
| a person merges its pull request | The harness opens a pull request for an approved change, and a person merges it. |
| a person merges its branch | An approved change stays on its own branch, for a person to merge. No pull request is opened. |

- **By default a person merges, and no pull request is opened.** The shipped configuration sets both approvals to `human` (`internal/config/builtin/v1/bundle.yaml`).
- **The merge queue needs two settings.** A run whose change a person merges is handed over before it reaches the queue. So `execution.merge_queue: true` has no effect while `approvals.integration` is `human`, and the words "merge queue" then appear nowhere.
- **A change to a separate intent repository never joins the queue.** Where a project has such a repository and the queue lands its other changes, the box says so in one line.
- **A project may also name a team's branch,** in `execution.upstream_branch`. Then the box adds: "The team then merges it into its own branch." The team is not a role here, so it has no box. This adds nothing where a person merges a change's branch, because the harness records no landing there.
- **The picture reads settings and not the repository.** Where `approvals.publishing` is `automatic` and the repository has no remote of the configured name, a run opens no pull request. The outline says so in one line wherever publishing is automatic.

### Models

A box lists every model its agent may use, one line each, saying the model, the provider that serves it, and when it is used. A version is shown where one is pinned.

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

A setting that names a kind, such as `cheaper`, is shown as the model that kind means for that provider. The pair for a slot comes from the code a run uses, `ResolveDeveloperEndpoints` and `ResolveReviewerEndpoints`. Their answers also carry the account, so the reading copies out only the model, version, provider and the name of the setting.

**A test keeps this list whole.** It goes through every key the configuration accepts (`config.SchemaKeys`). Each key that names a model, and each key that decides when an agent runs, is either used by the reading or on a short list with the reason it is not shown. A new setting on neither fails the test.

### Where the list of handoffs starts

These are the rows piece 2 begins from. They leave this document once that piece is on main, because the list in the code is the one place from then on. The first column gives a role, or the permission an act needs; the entry in the code names the act. A row that names several givers or takers is one entry for each. Where the registry has a rule for a row's taker, the entry names the kind and not the role shown here. Piece 2 checks each function again and corrects a row that is wrong.

**To and from the operator:**

| Gives | Takes | What | Carried by |
|---|---|---|---|
| the operator | Lead Product Manager | what they want | `(*Session).recordOperatorMessage` |
| the operator | a program manager | a request to look at something now | `internal/cli/agentpass.go` |
| `concern.raise` | the operator | a question only they can answer | `(*Session).recordConcerns` |
| `artifact.product.mutate` | the operator | a change to what the product is for, to approve | `(*Session).recordWrites` |
| `artifact.design.mutate` | the operator | a question that a change to a design raises; and, where designs or landing need a person, a design to approve | `(*Session).recordWrites` |
| developer; `amendment.propose` | the operator | a proposed change to what the product is for, from a run; from a conversation | `(*activeRun).collectAmendments`; `(*Session).proposeAmendments` |
| `work.triage` | the operator | a stopped item that needs a step only a person can take | `(*Session).carryOutTriage` |
| `backlog.admit`; `report.handle-addressed` | the operator | a report that needs a step only a person can take | `(*Session).recordReportHandling` |
| `work.decompose`; `work-item.admit` | the operator | a step in a work item that only a person can take | `humanGateAttention` |
| `lane-report.write` | the operator | work in its lane that only a person can move | `laneHumanBlockAttention` |
| the reader of outside messages, where a query's `questions` is `person` | the operator | a message that no rule covers | `(*readerPass).ask` |

**Between the roles:**

| Gives | Takes | What | Carried by |
|---|---|---|---|
| the reader of outside messages | Lead Product Manager | a message that may be work | `(Scheduler).startIntakeRuns` |
| `backlog.admit` | a role with work of its own | work to carry out in its own conversation | `readmodel.ConversationWork` |
| `work-item.finished-note` | Lead Product Manager | that work, finished | `(*Session).recordFinished` |
| `work-item.mutate`; `work-item.label` | architect | an item that waits for a design | `(Trigger).needsDesignWake` |
| developer | architect | a question the design has to answer | `(*activeRun).returnForDesign` |
| architect | Lead Product Manager | a landed design that names pieces to build | `(Trigger).wakeForDesignLandings` |
| architect, where the daily review is set up | Lead Product Manager | what holds back each goal not yet met | `(Trigger).goalReviewWired` |
| `backlog.admit`; `work.decompose`; `work-item.admit` | developer | work to build; pieces of larger work; work it admits inside its own lane | `(Scheduler).Schedule` |
| `lane-report.write` | Lead Product Manager | requests, and a summary of each pass | `(*Session).recordReports` |
| `pass.request` | a program manager | a request to look at something now | `(*Session).performPassRequest` |
| developer | reviewer | a change to judge | `(*activeRun).reviewChange` |
| reviewer | developer | what to fix | `(*activeRun).handBackForRepair` |
| the owner of a document | reviewer | a document to judge | `(Pipeline).PublishDocument` |
| reviewer | the owner of the document | a document to revise | `documentDelivery` |
| the owner of a document | development manager | a document that could not be published and that nothing judged | `(Pipeline).handOverDocument` |
| the owner of a document | development manager | a new version of a document sent back too many times | `(*Session).holdForReturns` |
| `work.triage` | the owner of the document | whether that version is sent | `(*Session).decideHeldDocument` |
| `work.triage` | reviewer | a stopped document, to be published again | `(DocumentDecider).RetryDocument` |
| developer; `amendment.propose` | the owner of the document | a proposed change to a document, from a run; from a conversation | `(*activeRun).collectAmendments`; `(*Session).proposeAmendments` |
| developer | development manager | a run that stopped | `(Docketer).Build` |
| developer; reviewer | development manager | an item that cannot be met as it is written | `(*activeRun).escalate` |
| `work.triage` | developer | a decision to repair it, run it again, or start an item next | `(CarryOut).Carry` |
| `work.triage` | Lead Product Manager; architect | a stopped item whose purpose is in question; whose design is | `(*Session).carryOutTriage` |
| `backlog.admit` | development manager | what was decided about that item | `(*Session).returnAnsweredEscalation` |
| `backlog.admit` | development manager | a decision that work under way is no longer wanted as it stands | `(*Session).carryOutInFlightDecision` |
| `work.triage`, where runs stopped in a row hold new work | Lead Product Manager | whether new work may start again | `(*Session).decideBrake` |

**To and from how a change lands.** One end of each row is that box.

| Drawn where | Gives | Takes | What | Carried by |
|---|---|---|---|---|
| the harness or the merge queue lands it | reviewer | the box | an approved change | `(*activeRun).promoteApproved` |
| a person merges | reviewer | the box | an approved change | `(*activeRun).handOverApproved` |
| a person merges | the box | the operator | a change to merge | `(*activeRun).handOverApproved` |
| the harness lands it | the box | developer | a change to bring up to date | `(*activeRun).continueOnRebaseConflict` |
| the harness lands it, with pull requests | the box | development manager | an approved change that GitHub did not merge | `(Reconciler).settleDroppedMergeWith` |
| the harness lands it, with pull requests | `work.triage` | the box | a decision to ask GitHub again to merge it | `(CarryOut).CarryRearms` |
| the harness lands it | the box | the owner of the document | a document that no longer applies there | `documentDelivery` |
| the merge queue lands it | the box | reviewer | the change combined with the target branch, to judge | `(MergeQueueWorker).ask` |
| the merge queue lands it | the box | development manager; developer | a change the queue sent back; a change to bring up to date | `(*queuePromotion).handBack` |
| the merge queue lands it | the box | the owner of the document | a document that was refused there | `(*queuePromotion).handBack`, and then `documentDelivery` tells the owner |
| a person merges its pull request | the box | developer | changes a person asked for on the pull request | `(Reconciler).takeUpFeedback` |
| a person merges its pull request | the box | developer | a change to bring up to date | `(*activeRun).handUpToDateConflict` |
| a person merges its pull request | the box | development manager | an ordinary comment on the pull request | `(Reconciler).listComment` |
| a person merges its pull request | the box | development manager | a pull request that cannot be brought up to date | `(Reconciler).refusePersonMergeUpdate` |
| a person merges its pull request | the box | Lead Product Manager | a pull request closed without being merged | `(Reconciler).returnPersonMergeClosed` |
| a team's branch is named, unless a person merges the change's branch | the box | development manager | what the team said on its pull request | `(Reconciler).listTeamFeedback` |
| the same | the box | Lead Product Manager | a team's pull request closed without being merged | `(Reconciler).returnTeamPullRequestItem` |
| a team's branch is named | the box | development manager | a target branch that cannot be brought up to date with the team's | `(*teamBranchRun).tell` |

Two more rows run from `work.triage` to the developer because of what comes back from that box: a repair of something said on a pull request, carried by `(TeamFeedbackRepairer).CarryOut`; and, where a team's branch is named, a conflict with it to resolve, carried by `(*Session).decideTeamConflict`.

**Easy to get wrong:**

- **No approval setting decides whether a change to what the product is for reaches the operator** (`PrepareConfirmation` in `internal/artifact/publication.go`). One the Lead Product Manager records as consistent with intent is approved as hers. Every other one is the operator's, whatever `approvals.brief` and `approvals.goals` say.
- **A design can reach the operator where designs are approved automatically:** when its change raises a question only he can answer, and once for the first real version of the overview. Where a person merges changes, he is asked for each design (`confirmDocument` in `internal/chat/documentpublication.go`).
- **Nothing brings the architect's answer about a stopped item back to the development manager,** so no arrow says it does. `Return` in `internal/orchestrator/triage.go` looks only for what was sent to the Lead Product Manager.
- **A reviewer proposes no change to a document.** The harness reads proposals from a developer's run, and from the conversation of an agent that holds `amendment.propose`: the Lead Product Manager, a program manager or a developer. So the Lead Product Manager has an arrow to the architect for them. No arrow is drawn for a document the giver's own role owns. The entries for a conversation were read on the branch of the change that builds them (yoyodyne-6iudq), and join the list only once it is on main.
- **A failed check, and a conflict met while a run waits for GitHub's checks, are not arrows.** They are shown in the steps of a run.

What an agent puts to the operator comes back to it as an approval, a refusal or an answer. The outline says so once, and no arrow is drawn for it. Which agents may ask an agent a question, and that any role's reports reach the Lead Product Manager, are written inside the box, because they would draw a line between almost every pair. Work handed over only while the operator has named an epic is not drawn, because naming an epic is not a setting.

### How it is laid out

Go works out every position. The browser only highlights and opens what is there.

- **Wide:** the operator is at the top, then the roles that decide, then the roles that work inside a run, and last how a change lands. An agent works inside a run if it holds `worktree.mutate` or `review.verdict`. Program managers share a row, which wraps after four. A longer arrow runs in a channel of its own at the side, so that no two lie on each other.
- **One column,** for a window under 640 pixels: the same boxes in the same order. The arrows that leave a box are lines of text under it, such as "to reviewer: a change to judge".

Two boxes with more than one arrow between them in the same direction get one line. It carries the words of each, up to three. Where there are more, it carries the first two and how many more there are, and the panel and the outline give them all. The line keeps the identifier of every handoff it stands for.

Long names wrap inside their box and are never cut. A test lays out a configuration with twelve program managers and names of sixty characters, in both arrangements, and fails if two boxes overlap, if text leaves its box, if two labels touch, or if an arrow crosses a box. The same input always gives the same bytes.

### Leaving room to change settings from the picture later

On December 30, 2026 the operator asked that changing supported settings from the picture stay possible later. No editor is designed or approved here, and "drawing changes nothing" does not rule one out. From piece 3, two things keep it possible:

- The reading gives each box, model line and handoff a lasting identifier, and names the setting it came from, where there is one.
- The drawing works only from the reading. A later editor would change the configuration through the harness's own checked way of writing it, and the picture would be drawn again from the result.

## The page and the command

**One page, named Workflow,** at `/workflow`, in the dashboard's menu beside Backlog and Delivery. The roles come first and the steps of a run are below them, each with a heading that can be linked to.

**The command:** `yoyo workflow draw` draws the roles with every handoff, and `yoyo workflow draw run` the steps of a run. `--format text` is the default and `--format svg` gives the picture. `--narrow` gives the one column, and `--path` one path.

Both read one new reading in the read model and give it to one drawing component. This keeps [the rule that every surface shows one read model](../decisions/invariants/surfaces-project-one-read-model.md).

**What to show** is a choice above the picture:

- **Delivery,** which is what the page opens on: from what the operator wants, through admission, building and review, to landing.
- **Design, Repair, Stopped work, Documents,** and **What reaches the operator.**
- **All handoffs.**

Every box is shown whatever is chosen. An arrow not on the path is not drawn, and a line says how many are left out. A path with nothing in this configuration is not offered. Which path an entry belongs to is part of the entry, so an entry without one fails a test. An entry may be on more than one.

**Following a path.** Choosing an arrow marks it and says it in words. Next offers the arrows of the same path that leave the box it reached; where there are several, the reader chooses. Back goes to the one before, and Reset to the whole path. A path that comes round to a box already visited says so. Everything can be done from the list under the picture, which has the same choices.

**Choosing a box** opens a panel beside the picture, or under the box on a narrow window. It says what the role is responsible for, what it may do in plain words, every model with when it is used, its arrows in and out, and which settings all of that came from. Each permission has one plain sentence in a table that a test holds complete. The panel has no control that changes anything.

**No running counts.** The picture says how the factory is set up. What is running now is on the front page and the work items page.

**Reading it without a mouse, without colour and without the picture.** Every box and arrow is reached with Tab in the order it is drawn, opened with Enter and closed with Escape, which returns to where the reader was. The page follows [the dashboard's styles](../parts/dashboard-styles.md): named colours only, which give both colour schemes; at least 24 pixels to tap; and nothing off the side at 390 pixels. Browser tests cover a phone, a tablet and a desktop window. Under the picture is the whole outline as text. For the roles it looks like this:

```
Program manager factory-flow-pm, lane factory-flow
  model: sonnet, served by claude-code
  set to run every 45 minutes
  hands to the Lead Product Manager: requests, and a summary of each pass
  hands to the developer: work it admits inside its own lane
  hands to the architect: an item that waits for a design
  hands to the operator: work in its lane that only a person can move
  takes from the Lead Product Manager: a request to look at something now
  takes from the operator: a request to look at something now
```

The SVG uses the names of the styles, never colour values. When the command writes one to a file, it adds a style block with the values for both schemes, and a test compares those with `dashboard.css`. Every name is escaped before it goes into an SVG.

## Which configuration is drawn

The scheduler reads the configuration file again before every pull (`openPull` in `internal/cli/schedule.go`), and a run keeps what its own pull read. The dashboard is a separate process and reads the file afresh. So the file can hold a change that no pull has read yet, or one that no pull can read.

After each successful pull the scheduler works out the reading. If it differs from the one it kept, it replaces one file, `workflow-picture.json`, in the product's state folder. The file holds the reading, the configuration's revision, when it was first loaded, and what was added, removed or changed since the one before. At every such pull it also renews the time at which that reading was last confirmed, no more than once a minute.

**The file is evidence of what was loaded, and its absence is evidence of nothing.** A write can fail without stopping a pull. So the page draws from the file, says when it was last confirmed, and says one of these:

| When | What it says |
|---|---|
| the file gives the same reading | Drawn from the configuration last confirmed at 14:05 PST. |
| the configuration gives a different one | The same, then: The configuration file has changed since. Whether the scheduler has loaded the change is not known here. It lists what differs. |
| the configuration cannot be loaded | The same, then: The configuration file cannot be loaded now. It gives the reason, without any value from the file. |
| no scheduler is running | The same, then: No scheduler is running. |
| there is no such file, or it cannot be read | Drawn from the configuration file as it is now. Which configuration the scheduler has loaded is not known. |

While the page is open it asks again as the other pages do. When the reading has changed it draws again, says what changed, and keeps the path, the open box and the place the reader had scrolled to. If the open box is gone, the panel says so.

The file has one writer, the scheduler. It holds back no work and remembers nothing that is owed, so it is not a record of waiting work. If it is lost, the next pull writes it again. It follows [the rules for records several builds share](../decisions/records-shared-across-builds.md). It holds only what the picture may show, so rule 6 is kept where it is written and not only where it is drawn.

## The steps of a run

Below the roles, the page draws the workflow definition a run of this project follows, from the same compiled definition the harness loads. For each step it shows the step, what it does, and where each outcome goes, with words for "goes back to" and "ends". Steps are ordered by their distance from the start. The labels come from the configuration:

- **Who does it.** Where the step's action calls an AI provider, it is the agent the one function from piece 1 gives for that role. Where it does not, it is the harness. Where no configured agent can do it, the step says so.
- **Which checks run,** by the name of each check and never its command. Where a check has no name apart from its command, it is counted.
- **How it lands,** in the same words as the box in the roles picture.

Seven facts about the code have to be shown truthfully:

1. **The definition is followed beside a run and does not drive it** (`internal/orchestrator/declarative.go`). So where `execution.declarative_delivery` is off, or the project's own copy differs from the one the build ships (`DeliveryDefinitionDrift`), the page says so, says that runs follow the built steps, and lists what differs.
2. **A project where a person merges follows another definition,** `delivery-human-approval`. The page draws the one this project's runs are given.
3. **Where that project opens no pull requests, its publishing step opens none.** The step is in the definition either way. Where `approvals.publishing` is `human`, the page says beside it: "This project opens no pull requests, so the change stays on its branch."
4. **Where the merge queue lands changes, a run ends when its change joins the queue** (`internal/orchestrator/mergequeueadmission.go`). The page says so at that step, and points to the box for how a change lands. It does not show the outcomes of the run's landing step as though the run met them.
5. **Who hears of a stopped run is decided by one function, not by which end it reached.** The next section says what the picture shows for it.
6. **A run can end in ways the definition has no outcome for.** In two of them a role hands the item on (`raisesAnEscalation` in `internal/orchestrator/declarative.go`): a developer or a reviewer says that the item cannot be met, or a developer says that the design has to answer something first. The others are failures. Under the steps the page gives the two, from the list of handoffs, and then says: "A run can also end because something failed that these steps do not name." It never presents the two as the whole list.
7. **Some summaries in the shipped definitions have to be reworded before they are shown.** The one at the top uses a word the operator has ruled out, the one named in the last of the operating rules. The summary of the `blocked` end says a person decides, where it is the development manager. The summary of the `abandoned` end in `internal/orchestrator/delivery.yaml` says there is nothing for anybody to decide, which is not true of every run that ends there. The piece that draws the steps rewords them, and this repository's own copy under `.yoyodyne/workflows` in the same change, because a summary counts toward the definition's digest. That path needs a grant on the work item.

### What the picture says about a run that stopped

The definition has two ends for a run that stopped, `blocked` and `abandoned`. Neither says by itself whether anybody is asked to decide. `State.StopGoesOnTheList` decides that for each run, from the run's own record.

**The page does not repeat that function's cases.** Under the two ends it says: "When a run stops, the harness decides from the run's record whether the development manager has to decide what happens next. Her list shows which runs those are."

A run that publishes a document has a sentence of its own: "A document that was judged and refused goes back to the role that owns it. One that could not be published, and that nothing judged, goes to the development manager when trying it again would not help."

A test fails if the summary of either end says who decides, or that nobody does.

## What goes from the earlier revision

- **The description of the merge queue,** with its loader, its fields and its command. The box, its arrows and the queue's own status say what a reader needs.
- **The three tables as a thing the code keeps,** and the ten tests that compared them with it. The tests in "One source for each fact" take their place.
- **Highlighting everything a box leads to.** The named paths take its place.

**A passage elsewhere that this makes out of date.** The section "Definitions and validation" of [configurable workflows](configurable-workflows.md) ends with a paragraph that begins "A definition can also be drawn." It says that fixed descriptions of intake, the merge queue and what happens after a change lands are added. None is. Until that paragraph is corrected, this document is the one to follow. It is replaced by:

> A project's workflow can also be drawn. [A picture of the workflow](workflow-diagrams.md) sets `yoyo workflow draw` and a dashboard page. Both show first the project's roles, their models and who hands work to whom, and then the steps of the definition a run follows. Each fact is read from the place the running code acts on, and nothing outside a definition is described as though it were one. Drawing adds nothing a definition may configure, and it is not the visual authoring the conversion order below leaves for demonstrated need: it shows how the project is set up and never edits it.

The architect owns both documents and publishes that correction as its own revision, once this one is on main.

## What to build

In this order. Sizes are changed lines, code and tests together. The Lead Product Manager admits and orders these; the development manager may split them further.

| Piece | What | Size | Work item |
|---|---|---|---|
| 1 | **One place for each fact the running code decides.** One function for which agent does a role's work, in place of the three there are; one for how a change lands, asked by the run; the four places that name the architect for an item waiting for a design ask the registry; the merge queue's own step records what became of each change it sends back, by either route, and status shows that. | about 600 | new |
| 2 | **The list of handoffs,** with its paths and words, the tests that cross every entry, and the tests that go through the code's own lists and calls; the daily review and a landed design take their role from it. | about 700 | new |
| 3 | **The roles picture from the command line.** The reading of agents, each agent's own model, program managers and how a change lands; the drawing component with text and the wide SVG; `yoyo workflow draw`. | about 800 | change yoyodyne-ifd.436.29 to this |
| 4 | **The Workflow page.** The page and its place in the menu, both arrangements, both colour schemes, the choice of path, following a path from the picture and from the list, the outline, and the guide to the page and the command. | about 900 | change yoyodyne-ifd.436.33 to this |
| 5 | **Every model, and boxes that open.** The remaining model lines with the test that keeps the list whole; the panel, the plain sentence for each permission, and the settings each box came from. | about 700 | change yoyodyne-7i1g6.2 to this |
| 6 | **Which configuration is drawn.** The scheduler's file, the sentences at the top, what changed, and drawing again in place. | about 500 | change yoyodyne-7i1g6.3 to this |
| 7 | **The steps of a run,** with their labels, below the roles and as `yoyo workflow draw run`; the seven facts, with the reworded summaries and their test, and the sentences about a run that stopped. | about 600 | change yoyodyne-ifd.436.30 to this |

**Four pieces are over the usual range on purpose.** The list in piece 2 cannot be checked without the tests that cross it. Piece 3's reading alone would give the operator nothing to open. In piece 4, a page without the choice of path would open on every arrow at once, which is what the review found unreadable. In piece 5 the panel is where a reader sees when each model is used, so its lines and the panel are checked together.

Piece 2 needs piece 1, piece 3 needs piece 2, and piece 4 needs piece 3. Pieces 5 and 6 need piece 4. Piece 7 needs piece 4 too, because its steps go on the page.

**Retire three items.** The merge queue's steps (yoyodyne-ifd.436.31) is not built. Following one path at a time (yoyodyne-7i1g6.4) is now in piece 4. The descriptions of intake and of what happens after a landing (yoyodyne-ifd.436.32) stay retired.

Until piece 5 is on main, a box whose agent has another model set says "and others, not shown yet". Until piece 6 is, the page and the command draw the file as it is now and say exactly that.

## The epic's four conditions, and the test that shows each

Each test loads a configuration from a file, as the harness does, and looks at the text, the wide SVG and the narrow SVG. Each piece that adds a surface runs the same four on it, in the browser for the page.

| Condition | Test | What it does |
|---|---|---|
| no merge queue configured, none shown | `TestNoMergeQueueAppearsWhenItIsOffOrAbsent` | With `approvals.integration: automatic`, two cases: `merge_queue: false`, and no such key. The words appear nowhere, and how a change lands is still there. A third turns the queue on while a person merges, and the words still appear nowhere. A fourth turns it on with automatic integration, and finds it. |
| every program manager has its own box | `TestAProgramManagersBoxComesAndGoesWithItsConfiguration` | Adds one by name and lane, and finds its box and its arrows. Removes it, and finds none. With none at all, no words mention one. |
| every agent's box shows its model now | `TestABoxShowsTheModelConfiguredNow` | For every configured agent, changes its model and finds the new one and not the old. Piece 5 repeats it for a slot, a label, a failover and a trigger. |
| nothing is written by hand | `TestAPictureOfAnotherConfigurationHoldsOnlyWhatItConfigures` | Draws a project with other agent names, other models, a role definition of its own, fewer roles and its own workflow. Every agent, model, lane and step in the picture is in that configuration, and none of this project's names appears. |

## Cost, restarts and failures

Drawing calls no AI provider. The reading is worked out from a configuration the scheduler has already loaded, once for each pull. A restart loses nothing: the page draws from the file, and the scheduler writes it again if it is gone. An agent or setting that cannot be read marks its own box and leaves the rest whole.

Piece 1 changes running code. The merge queue's step gives the change first and then saves what became of it, in the save it makes today. If the harness stops between the two, the next pass takes the same step again. Both routes already find what they did the first time and do it only once, and they then have to give the same answer as before, worked out from the run's record or from the note on the closed item. A test stops the harness there for each answer.

The new field follows [the rules for records several builds share](../decisions/records-shared-across-builds.md). An entry from before this piece has no such record. Where the queue's record already shows that the change was put to the development manager, status goes on naming her. Otherwise it gives the reason the change came back and says that who was given it is not recorded. It no longer names whoever was expected to move next.

## What a reviewer can check

- No agent, model, program manager or step is named in the drawing code or in the page's files, and no role is named there as giving or taking work.
- No entry in the list states a role where the registry has a rule, a permission, or a setting.
- The four places that named the architect for an item waiting for a design ask the registry, and the pass starts as before.
- What became of a change the merge queue sent back is recorded in one place, the queue's own step. A test takes a change through each of these and finds status naming whoever has it, or saying that nobody does: a failure no single change answers for; a run that lacks what a repair needs; a change set aside by the development manager; a second withdrawal; a run whose record refuses the write; a change brought up to date; one that merges again; one the harness takes up again; a developer's change stopped for a decision, with repair attempts left and with none; a document that was refused; and a change whose work item is already closed.
- For none of the changes already on the development manager's list does status say that nobody has been given them.
- Every one of the twenty decisions the development manager's conversation accepts is named by a handoff or is on the short list with a reason.
- The picture of the shipped configuration says that a person merges and that no pull request is opened, with no arrow about a pull request and no words about a merge queue.
- That picture has arrows from the development manager to the Lead Product Manager, the architect and the operator for stopped items, and one back from the Lead Product Manager only.
- A project with two reviewers has review arrows only at the one that is given changes.
- The page opens on the delivery path with every box shown, and the outline says everything the SVG of all handoffs does.
- The page lists no cases for which stopped runs reach the development manager.
- A missing `workflow-picture.json` is never described as a configuration that was not loaded.
- `workflow-picture.json` has one writer and holds nothing rule 6 excludes. A test with a configuration full of accounts, tokens, channels and people finds none of them in the file or on the page.
- The four tests of the epic's conditions pass on every surface the change adds.

## Still open

- **The look.** The operator has seen a prototype and has not said whether its look is right. A change he asks for is a change to the layout in piece 3 and to nothing else here.
- **What a person says on a document's pull request.** The rows for what is said on a pull request were followed for a developer's change. Whether the same code also acts on a document's, and who then gets the document back, was not followed. Piece 2 finds out, and adds an entry if one is needed.
- **The weekly run that brings document headers up to date.** It has no developer, and the harness makes it again where the queue sent it back only because it no longer merged. What becomes of it after any other reason was not followed. Piece 1 follows it, and records one of the answers in the table.
- **The rows the list starts from.** The rows for outside messages, and for a step in a work item that only a person can take, are the least certain: the function was found, and what it hands over was not followed from end to end. Piece 2 confirms each.