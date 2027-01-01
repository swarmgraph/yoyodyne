---
id: workflow-diagrams
kind: design
title: 'A picture of the workflow drawn from the configuration: the roles, their models, and who hands work to whom'
supports:
    - v1-goals
    - configurable-workflows
covers:
    - internal/workflow
checked_at: 12ea76cdd2b8a8f8354c797ca25a4d5bd1dc3ab0
built: partly built
parent: configuration
status: active
revision: 13
changed:
    action: amended
    by: architect
    at: 2027-01-01T22:00:49.147365Z
    reason: Carries two approved changes from the Lead Product Manager. In the wide arrangement no arrow may cross the words of another arrow, on any named path and in the steps of a run, with All handoffs the one exception. Where the merge queue lands changes, the steps of a run show an end of their own for a change that joined the queue, so that a run that succeeds no longer looks as if it has no end. Also records that the steps of a run landed on January 1, 2027, says that the shipped summaries were reworded, gives the decision about publishing and checks on GitHub as the checks design on main now has it, and says that the rule against running counts does not rule out showing past use. Read at main e723120ae. No test was run.
approved:
    policy: approvals.designs
    revision: 13
    by: harness
    at: 2027-01-01T22:00:49.147365Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 576, for document-576.1 under the automatic approval policy
---
# A picture of the workflow, drawn from the configuration

Part of: overview > configuration

## What this is for

On December 29, 2026 the operator asked for "a visual representation of the workflows -- for example, PM -> architect, dev manager, reviewer, developer, etc.", and said it "should be built dynamically from the configurations as they're defined." He wants to see at a glance who hands work to whom in this factory as it is set up now, and to trust the picture because nobody drew it by hand.

On December 30, 2026 he added: "I'd like real attention paid to that so we avoid having having multiple sources of truth about anything, especially this." The rules below answer that.

The page shows the roles first and the steps of a run below them. It serves the goal that the harness's surfaces read clearly, and the brief's goal that the operator can see what the system does on their behalf. The work is the epic on a picture of the workflow (yoyodyne-7i1g6). It builds on [configurable workflows](configurable-workflows.md), which made the steps of a run a definition a person can read.

**What is built.** Pieces 1 to 4 and piece 7 of the build list. The sizes that list gives for pieces 3, 4 and 7 are what was expected of them before they were built.

- **Pieces 1 and 2:** one place for each fact the running code decides, and the one list of handoffs.
- **Piece 3:** `yoyo workflow draw`, which draws the roles, each agent's own model, how a change lands and every handoff, in words or as a picture.
- **Piece 4:** the Workflow page, at `/workflow` and linked from the header of the dashboard's main page. It has both arrangements, the choice of path, following a path one arrow at a time, and the whole outline in words. The command gained `--narrow` and `--path`. An agent or a setting that cannot be read says so in its own box, on the page and from the command. A guide, Reading the Workflow page, describes both.
- **Piece 7:** the steps of a run, below the roles on the page and as `yoyo workflow draw run`. Each step says who does it, and the picture says which definition runs follow.

**What is not built.** Pieces 5 and 6: the other models an agent may use and the boxes that open; and the record of which configuration the scheduler last loaded, and drawing again while the page is open. Two corrections to what is built are not made yet either: the end of a run whose change joined the merge queue (yoyodyne-s3o0h), and arrows that cross the words of other arrows (yoyodyne-y55rj).

What this says about pieces 1 and 2 was read at main faacf7c31, and about piece 3 at main 118d98d1d, both on December 31, 2026. What it says about piece 4 was read the same day at commit 22fb2a7b5 of its pull request (#6933), which landed on main on January 1, 2027. What it says about piece 7, and about the two corrections, was read on January 1, 2027 at main e723120ae. The rest of what it says about the code was read between main 9dadde116 and 8e5eff38c on December 29 and 30, 2026. Nothing was run to confirm any of it.

## A short account for the operator

The first design kept three tables of arrows by hand, and a file describing the merge queue, with tests to compare them with the code. Tests of that kind find a difference after somebody has made one. They do not stop there being two statements.

Reading the code showed that this was not only a risk for the picture. When the merge queue sent a developer's change back for repair, its record could say that the developer moved next, while the development manager had the change. Status repeated the record, so it named the wrong role. Piece 1 mended that.

So the rule is: the picture reads each fact from the place the running code acts on. Where the code had no single place, one was made first, and the running code uses it as well. What stays written by hand is a few words for each handoff, and the link between who gives and who takes where no code can be asked. A test has to carry real work across every link. The merge queue gets no description of its own, because the only honest ways to have one were a second statement or a rewrite of working code for the sake of a picture.

The cost was two pieces of work before there is anything to look at, and no drawing of the inside of the merge queue.

## The rules

Each is held in code by a test, not left to habit.

1. **Nothing in the picture is a second statement of what the code does.** Every fact comes from the place named in the next section.
2. **What is not configured is not drawn.** There is no empty place for it, and no words about it.
3. **Drawing changes nothing.** It reads and it writes nothing.
4. **Everything the picture says, the words say.** No difference rests on colour, position or a line's style alone.
5. **What could not be read says so in its own box.** It is never left out and never guessed.
6. **No secret and no person's account is shown.** Never shown: a credential, a token, an account's name, a channel's or a sender's identifier, a tool's arguments, a command, or the name of a person.

## One source for each fact

### Who owns each kind of fact

| Fact | The one place it is held | How the picture gets it |
|---|---|---|
| which agents, program managers and lanes there are | the configuration | reads the loaded configuration |
| each model, and when it is used | the configuration, through the code a run uses to choose a model | calls that code |
| which agent does a role's work | `AgentNameForRole` in `internal/config/rolework.go` | calls it |
| who may give work by an act in a conversation | the permission the conversation checks before the act | asks whether each agent holds it, through `AgentConfig.Holds` |
| who moves a waiting thing the ownership registry has a rule for | `ownership.Resolve` | calls it with the kind of entry and the facts the handoff names |
| who takes any other piece of work | the list of handoffs | reads the list |
| to whom any role escalates | `ownership.EscalatesTo` | calls it |
| which role owns a document | `artifact.Owner` | calls it |
| what has to reach the operator, and why | `internal/ownership/registry.go` | names the kind of entry there |
| which stopped runs reach the development manager | `State.StopGoesOnTheList` | says that the harness decides, and never lists the cases |
| how a change lands | `ChangeLands` in `internal/config/changelanding.go` | calls it |
| who was given a change the merge queue sent back | the queue's own record of the entry, written by the one step every such change goes through | names the entries of the list that step can record |
| the steps of a run | the workflow definition | draws the compiled definition |
| what the inside of the merge queue is doing | the queue's records, shown on the surfaces that already show them | not drawn |
| the words beside an arrow, and which path it belongs to | the list of handoffs | reads the list |
| where a box stands on the page | the layout code | it is not a fact about the workflow |

### The list of handoffs

Built. There is one list, in Go: `All` in `internal/workflow/handoffs/list.go`. **It is the one place that says which handoffs there are, and this document repeats none of its rows.** Each entry has:

- an identifier that never changes;
- **who gives:** the act in a conversation whose permission is checked; or the developer or the reviewer, where the work comes out of a run; or the operator, the reader of outside messages, the owner of a document, or how a change lands;
- **who takes:** a kind of waiting entry and its facts, where the ownership registry has a rule for what is handed over. Otherwise a role, the owner of the document, the operator, or how a change lands;
- **when it applies:** nothing, or a function that asks what the running code also asks (`internal/workflow/handoffs/conditions.go`);
- the few words on the arrow, and which paths it is part of.

**It repeats nothing another place holds.** An entry names an act and not the permission for it. It names a function for a setting and not the setting. Where the registry decides who moves next, it names the registry's kind and not the role.

**The registry comes first.** `ownership.Resolve` already decides who moves an item that waits for a design, a stopped run, a decision about work under way, and a pull request that was dropped or cannot be brought up to date. For those the entry holds no role. A test fails if an entry states a role itself while going through a kind the registry has a rule for.

**Running code that named the role itself was changed to ask:**

| What is handed over | What the code asks now |
|---|---|
| an item that waits for a design, in the four places that named the architect | the registry's rule for held work, through `ResolveNeedsDesign` in `internal/ownership/needsdesign.go` |
| the daily review of unmet goals, for both the role that hands it over and the role that takes it | the list |
| a design that landed naming pieces to build | the list |

The recurring task each of the last two is taken as is the first enabled one that wakes the role, from one function (`TaskForRole` in `internal/config/rolework.go`). The pass that delivers critical reports goes on naming the Lead Product Manager itself: any role's reports reach her, which the picture writes inside her box and not as an arrow.

**The taker is a role, because that is how the code chooses.** For a run, a pass or a question, it takes the first agent of the role in the order of their names. So a project with two reviewers has an arrow only to the one that is given changes. An agent that fills a role definition of the project's own still counts as its role, because the configuration resolves it to the shipped role it extends. Program managers are the exception: each has its own work.

**The giver is whoever may do the act.** The operator can hold a conversation with any agent by its name, so there the arrow is drawn from every configured agent that holds the permission. No agent gets an arrow to itself.

### Three handoffs, from the code to the picture

**An approved change into the merge queue, and back.**

1. The run asks `ChangeLands` how its change lands, and says whether the change is to a separate intent repository, which the queue does not serve.
2. When the queue cannot land the change, it records why, what follows, and who was expected to move next (`MergeQueueHandback`, in `internal/runstate/mergequeuelanding.go`).
3. One step of the queue then gives the change to somebody: `handBack` on `queuePromotion`, in `internal/orchestrator/mergequeuerecovery.go`. Everything that sends a change back goes through it, a person's command and the development manager's own decision to set the change aside included. It has two routes:
   - **Straight to the development manager's list,** through `Report`: a failure no single change answers for, a run that lacks what a repair needs, a change she set aside, and an approved change withdrawn from the queue a second time.
   - **To the change's run,** through `MergeQueueRunHandback.HandBack`: everything else. That function first tries to have the change brought up to date with its target branch, or puts it back in the queue where it merges again. If the queue let the change go for a reason that says nothing about it, the harness takes it up again. Where the work item is already closed, it writes a note on the item and nothing else. Otherwise the run is stopped. If the run's record will not take what this writes, the step takes the first route after all.
4. The step records what became of the change, on the queue's record of the entry, in the same save that records when it was given. `HandBack` tells the step what it did, and `Report` always means the development manager. Neither writes the record itself.
5. Status shows that record: who was given the change and when, or that nobody was and why. Until the step has finished, it says that the change has not been given to anybody yet. It no longer repeats who was expected to move next.

What can be recorded is a closed list, in `internal/runstate/mergequeuehandbackbecame.go`:

| What became of it | When | On the picture |
|---|---|---|
| given to the developer, to bring it up to date | the change was put back in its run for that | an arrow |
| given to the development manager | by the first route; or the run was stopped and `State.StopGoesOnTheList` puts it on her list | an arrow |
| given to the owner of the document | the run was stopped and `State.DocumentJudged` says the document has to be revised | an arrow |
| back in the queue | the change merges again as it is | none: nobody is handed anything |
| taken up again by the harness | nothing judged the change; or its run has no developer, and the harness makes it again | none, for the same reason |
| given to nobody, because its work item was already closed | the item was closed while the change waited | none, for the same reason |

The second column says which code is asked. The step works nothing out for itself that one of those functions already decides.

**The weekly run that brings document headers up to date** has no developer. Where the queue sent its change back because it no longer merged, the harness makes the change again. Sent back for any other reason, the run is on the development manager's list like any stopped run.

Two ways out of the queue do not go through that step, and each is already recorded where it happens: a change moved to the other kind of queue, and an entry the development manager passes over because the queue cannot get past it. Status already says both. A change found already on the target branch does go through the step, and stays recorded as landed.

*What is drawn:* the arrow for an approved change into the box for how a change lands, the one out of it that asks the reviewer to judge the change combined with the target branch, and the three in the table. None is taken from the record in point 2.

**A stopped run to the development manager, and her decision.**

1. When a run stops, the store asks one function whether she has to decide (`State.StopGoesOnTheList`, in `internal/runstate/runstop.go`) and marks the stop with the answer. Her list is worked out from that mark.
2. Her decision is one of a closed list of words, and only a conversation holding the permission `work.triage` can record it. The whole list is the one her conversation accepts: `triageDecisions` in `internal/chat/triage.go`.
3. Each word either names the handoffs it makes or has a stated reason why it hands nothing over, in `decisionHandoffs` in `internal/chat/handoffs_test.go`. Splitting work off an item, and putting an item back in the queue, have no arrow of their own, because the item is then pulled like any other.

*What is drawn:* an arrow to the role the registry gives for a stopped run, and the arrows the list gives for her decisions. The page never lists which stops reach her.

**An item that waits for a design.**

1. An agent that may label adds the label in its conversation, or a developer says that the design has to answer something first and the harness adds the label (`returnForDesign`, in `internal/orchestrator/pipeline.go`).
2. The registry says who moves such an item, which is the architect. Status asks it.
3. At each pull the scheduler reads the label and not who set it, and starts a pass of the role the registry gives.

*What is drawn:* an arrow to the role the registry gives, from each agent that may label, and one from the developer.

### When somebody adds a handoff

They add one entry to the list. The code that hands the work over asks the registry who takes it, where the registry has a rule for it, and that entry where it has not. They add or change one test that carries real work across it. If it depends on a setting, the entry names the function their code asks. They change nothing in the drawing, the page or this document.

### How an arrow that cannot happen is caught

- Where the running code asks the registry or the list, a wrong taker would send the work to the wrong role, and the ordinary tests of that code fail.
- Every entry has to be crossed by a test that carries work through the real code. That test compares the role that got the work, and the role or act it came from, with the entry. An entry no test crosses fails.
- An act that no configured agent is permitted has no arrow, because the picture asks the same permission the conversation does.
- A handoff that depends on a setting asks the function the run asks. The piece that draws the roles adds a test that draws every combination of the settings for landing and compares it with what a run does under the same settings.

### How a handoff left out is caught

- **The lists the code already keeps are gone through whole:** the ways work starts (`maystart.Paths`), the kinds of entry on the development manager's list (`triage.Classes`), every decision her conversation accepts (`triageDecisions`), the acts a role may ask for (`trackerActionNames`), the kinds of waiting entry that have an owner (`ownership.Kinds`), the roles each role escalates to, the ways a change can leave the merge queue (`MergeQueueContinuation`) and what can become of it then (the closed list above), and every permission there is (`capability.All`). Each member is named by a handoff, or has a stated reason why it hands nothing over. A new member in neither place fails. The tests are `internal/workflow/handoffs/members_test.go`, and `internal/chat/handoffs_test.go` for the two lists that are private to that package.
- **The calls that deliver work are found in the source** (`internal/workflow/handoffs/calls_test.go`): starting a developer or making a run live again, asking a reviewer, starting a role's pass, putting an entry on the development manager's list, telling a document's owner, and opening a follow-up for a role. Each place found is named beside a handoff, or has a stated reason.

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
| highlighting everything a box leads to | one choice for the reader | work goes round, so nearly every box would light up; the named paths take its place |
| the chosen one: ask the running code, with one short list for the rest | one place for each fact, and a real fault in status was mended on the way | two pieces before anything can be seen, and no drawing of the queue's inside |

**The browser and the exported file share one meaning, and need not share one drawing.** The arrows, words and order come from one reading. Go works out the positions for both, because a second layout in the browser would be a second thing to keep right. Another layout could replace it later without touching any fact.

## What was decided on the review's other findings

These were the reviewing agent's suggestions, not the operator's.

1. **Too many lines at once: accepted.** The page opens on the usual delivery route, with every box and every agent's own model shown. The reader chooses to see one path or all handoffs. The outline always holds everything.
2. **Following a path: accepted, and changed.** There are named paths, followed one handoff at a time, on the first page that is built.
3. **Fit with the dashboard: accepted.** Readable role names come before configuration keys. Choosing, filtering, the list with the same choices, and returning to one's place work as on the document graph. A role links to a document or to work only where a record already ties them. The diagram's parts are added to the dashboard's list of parts by the piece that builds them.
4. **Accuracy: each point was checked in the code, and all four hold.**
   - Only the program manager of the lane `factory-flow` may read runs, although the permission is held by the role (`outsideFactoryFlow` in `internal/chat/runinspect.go`). The panel asks that function's rule, so another lane's box does not claim it.
   - The operator as well as the Lead Product Manager can ask a program manager for a pass (`internal/cli/agentpass.go`). There is an entry for each.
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

`ChangeLands` gives one of these answers from the loaded configuration. The run asks it, and so does the picture.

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

### Easy to get wrong about the handoffs

- **No approval setting decides whether a change to what the product is for reaches the operator** (`PrepareConfirmation` in `internal/artifact/publication.go`). One the Lead Product Manager records as consistent with intent is approved as hers. Every other one is the operator's, whatever `approvals.brief` and `approvals.goals` say.
- **A design can reach the operator where designs are approved automatically:** when its change raises a question only he can answer, and once for the first real version of the overview. Where a person merges changes, he is asked for each design (`confirmDocument` in `internal/chat/documentpublication.go`).
- **An ordinary comment on a document's pull request goes to the development manager,** as one on a developer's change does. The document's owner is not told. `TestACommentOnADocumentsPullRequestGoesToTheDevelopmentManager` shows it.
- **Nothing brings the architect's answer about a stopped item back to the development manager,** so no arrow says it does. `Return` in `internal/orchestrator/triage.go` looks only for what was sent to the Lead Product Manager.
- **A reviewer proposes no change to a document.** The harness reads proposals from a developer's run, and from the conversation of an agent that holds `amendment.propose`. No arrow is drawn for a document the giver's own role owns.
- **A failed check, and a conflict met while a run waits for GitHub's checks, are not arrows.** They are shown in the steps of a run.

What an agent puts to the operator comes back to it as an approval, a refusal or an answer. The outline says so once, and no arrow is drawn for it. Which agents may ask an agent a question, and that any role's reports reach the Lead Product Manager, are written inside the box, because they would draw a line between almost every pair. Work handed over only while the operator has named an epic is not drawn, because naming an epic is not a setting.

### How it is laid out

Go works out every position. The browser only highlights and opens what is there.

- **Wide:** the operator is at the top, then the roles that decide, then the roles that work inside a run, and last how a change lands. An agent works inside a run if it holds `worktree.mutate` or `review.verdict`. Program managers share a row, which wraps after four. A longer arrow runs in a channel of its own at the side, so that no two lie on each other.
- **One column,** for a window under 640 pixels: the same boxes in the same order. The arrows that leave a box are lines of text under it, such as "to reviewer: a change to judge".

Two boxes with more than one arrow between them in the same direction get one line. It carries the words of each, up to three. Where there are more, it carries the first two and how many more there are, and the panel and the outline give them all. The line keeps the identifier of every handoff it stands for.

Long names wrap inside their box and are never cut. A test lays out a configuration with twelve program managers and names of sixty characters, in both arrangements, and fails if two boxes overlap, if text leaves its box, if two labels touch, or if an arrow crosses a box. The same input always gives the same bytes.

**In the wide arrangement, no arrow crosses the words of another arrow.** This holds on every named path, also when the reader shows only the arrows of chosen roles, and in the steps of a run. All handoffs is the one exception, because it holds every arrow at once. A filled background behind the words does not count as keeping the rule, because the reader still cannot see where the covered arrow goes. The layout test fails on a crossing. This is not built: at main e723120ae the test compares an arrow with boxes and with other arrows, and never with another arrow's words. The fix is admitted (yoyodyne-y55rj).

How the lines and words are placed is the developer's choice. One way is always open. No upright line runs to the left of the boxes, so an arrow's level line can reach out there and carry its words. That makes the picture wider and can make it taller, so it is for an arrow whose words fit nowhere nearer.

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
- **Design, Repair, Stopped work** and **Documents.**
- **Requests between the roles:** work a role carries out in its own conversation, and that work finished; requests for a program manager's pass; and the requests and summary each pass sends.
- **What reaches the operator.**
- **All handoffs.**

Every box is shown whatever is chosen. An arrow not on the path is not drawn, and a line says how many are left out. A path with nothing in this configuration is not offered. Which path an entry belongs to is part of the entry, so an entry without one fails a test. An entry may be on more than one.

**Delivery holds only handoffs on the way from what the operator wants to a landed change.** An entry that fits no path is not put on Delivery for want of a better place, because Delivery is the first thing a reader sees. A test holds this. It draws a configuration with two program managers, work admitted without asking, the daily review of unmet goals and the merge queue on. It fails if Delivery draws more than 18 arrows, or if the route from the operator to how a change lands is broken. The shipped configuration draws too few arrows to show the fault. The path for requests and this test are built by the fix to what the page opens on (yoyodyne-t5rmk). Until that is on main, those requests are on Delivery.

**Following a path.** Choosing an arrow marks it and says it in words. Next offers the arrows of the same path that leave the box it reached; where there are several, the reader chooses. Back goes to the one before, and Reset to the whole path. A path that comes round to a box already visited says so. Everything can be done from the list under the picture, which has the same choices.

**Choosing a box** opens a panel beside the picture, or under the box on a narrow window. It says what the role is responsible for, what it may do in plain words, every model with when it is used, its arrows in and out, and which settings all of that came from. Each permission has one plain sentence in a table that a test holds complete. The panel has no control that changes anything.

**No running counts.** The picture says how the factory is set up. What is running now is on the front page. This does not rule out showing how often a handoff was used in a time the reader chooses, which the operator asked for on January 1, 2027 (yoyodyne-q9f37).

**Reading it without a mouse, without colour and without the picture.** Every box and arrow is reached with Tab in the order it is drawn, opened with Enter and closed with Escape, which returns to where the reader was. The page follows [the dashboard's styles](../parts/dashboard-styles.md): named colours only, which give both colour schemes; at least 24 pixels to tap; and nothing off the side at 390 pixels. Browser tests cover a phone, a tablet and a desktop window. Under the picture is the whole outline as text. For the roles it looks like this:

```
Program manager factory-flow-pm, lane factory-flow
  model: sonnet, served by claude-code
  set to run every 45 minutes
  hands to the Lead Product Manager: requests, and a summary of each pass
  hands to the developer: work it admits inside its own lane
  hands to the architect: an item in its lane that waits for a design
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

- **Who does it.** Where the step's action calls an AI provider, it is the agent `AgentNameForRole` gives for that role. Where it does not, it is the harness. Where no configured agent can do it, the step says so.
- **Which checks run,** by the name of each check and never its command. Where a check has no name apart from its command, it is counted.
- **How it lands,** in the same words as the box in the roles picture.

**Whichever way a change lands, the arrows from the first step reach an end that is a success,** and no step is drawn without an arrow out of it. A picture that shows only where runs stop says that every run fails.

**Each end says in its own words whether the run finished or stopped.** For an end in the definition those words are its summary, and the page adds no judgment of its own. In the shipped definitions the summary of each end for a run that stopped says so, and the others say where the change is.

Seven facts about the code have to be shown truthfully:

1. **The definition is followed beside a run and does not drive it** (`internal/orchestrator/declarative.go`). So where `execution.declarative_delivery` is off, or the project's own copy differs from the one the build ships (`DeliveryDefinitionDrift`), the page says so, says that runs follow the built steps, and lists what differs.
2. **A project where a person merges follows another definition,** `delivery-human-approval`. The page draws the one this project's runs are given.
3. **Where that project opens no pull request for an approved change, its publishing step opens none.** The step is in the definition either way. Where `approvals.publishing` is `human`, the page says beside it: "This project opens no pull requests, so the change stays on its branch." One pair of settings needs a second sentence for now. Where `execution.ci_checks` is on as well, a run opens a draft pull request before its review, so that GitHub can check the change, and the step that runs the checks says that the draft is opened only for that. On January 1, 2027 it was decided that this pair is to be refused when the configuration is read, which is not built. [The checks design](checks-design.md) records that decision. The change that builds the refusal takes the second sentence out.
4. **Where the merge queue lands changes, a run ends when its change joins the queue** (`internal/orchestrator/mergequeueadmission.go`), and the harness records that run as succeeded. The picture shows this as an end of its own:
   - An arrow goes to it from the landing step, and it is drawn like the other ends. It is named for what happens, such as "joins the merge queue".
   - It says that the run is finished and that the queue lands the change. It never says that the change is delivered, because the queue may still send it back. It links to the box for how a change lands.
   - It is not in the definition, so it comes from the answer of `ChangeLands` and is drawn only where that answer is that the queue lands the change. Its identifier is its own and is never one a definition could give an end.
   - The outcomes of the run's landing step are not shown, because such a run never meets them.
   - The text outline, the command and both arrangements show the same end.

   This end is not built: at main e723120ae the landing step says it in words, and no arrow leaves it. The fix is admitted (yoyodyne-s3o0h).
5. **Who hears of a stopped run is decided by one function, not by which end it reached.** The next section says what the picture shows for it.
6. **A run can end in ways the definition has no outcome for.** In two of them a role hands the item on (`raisesAnEscalation` in `internal/orchestrator/declarative.go`): a developer or a reviewer says that the item cannot be met, or a developer says that the design has to answer something first. The others are failures. Under the steps the page gives the two, from the list of handoffs, and then says: "A run can also end because something failed that these steps do not name." It never presents the two as the whole list.
7. **The summaries in the shipped definitions are words for a person.** Some were reworded before they were shown: one used a word the operator has ruled out, and two said who decides about a stopped run, or that nobody does. Tests in `internal/workflow/drawing/steps_test.go` hold both points. A later rewording changes this repository's own copy under `.yoyodyne/workflows` in the same change, because a summary counts toward the definition's digest. That path needs a grant on the work item.

The steps are drawn by the same arrangement as the roles, so the rule that no arrow crosses the words of another arrow holds here too, for each of the four ways a change can land. The end for a change that joined the queue is part of what it covers.

### What the picture says about a run that stopped

The definition has two ends for a run that stopped, `blocked` and `abandoned`. Neither says by itself whether anybody is asked to decide. `State.StopGoesOnTheList` decides that for each run, from the run's own record.

**The page does not repeat that function's cases.** Under the two ends it says: "When a run stops, the harness decides from the run's record whether the development manager has to decide what happens next. Her list shows which runs those are."

A run that publishes a document has a sentence of its own: "A document that was judged and refused goes back to the role that owns it. One that could not be published, and that nothing judged, goes to the development manager when trying it again would not help."

A test fails if the summary of either end says who decides, or that nobody does.

## What to build

In this order. Sizes are changed lines, code and tests together. The Lead Product Manager admits and orders these; the development manager may split them further.

| Piece | What | Size | Work item |
|---|---|---|---|
| 1 | **One place for each fact the running code decides.** | built | yoyodyne-7i1g6.6 |
| 2 | **The list of handoffs,** with its paths and words and the tests that hold it. | built | yoyodyne-7i1g6.7 |
| 3 | **The roles picture from the command line.** The reading of agents, each agent's own model, program managers and how a change lands; the drawing component with text and the wide SVG; `yoyo workflow draw`. | built; about 800 was expected | yoyodyne-ifd.436.29 |
| 4 | **The Workflow page.** The page and its place in the menu, both arrangements, both colour schemes, the choice of path, following a path from the picture and from the list, the outline, and the guide to the page and the command. | built; about 900 was expected | yoyodyne-ifd.436.33 |
| 5 | **Every model, and boxes that open.** The remaining model lines with the test that keeps the list whole; the panel, the plain sentence for each permission, and the settings each box came from. | about 700 | yoyodyne-7i1g6.2 |
| 6 | **Which configuration is drawn.** The scheduler's file, the sentences at the top, what changed, and drawing again in place. | about 500 | yoyodyne-7i1g6.3 |
| 7 | **The steps of a run,** with their labels, below the roles and as `yoyo workflow draw run`; the seven facts, with the reworded summaries and their test, and the sentences about a run that stopped. | built; about 600 was expected | yoyodyne-ifd.436.30 |

Pieces 1 to 4 and piece 7 are on main. Pieces 4 and 7 landed on January 1, 2027.

**Two corrections to what is built** are admitted as items of their own:

- **The end of a run whose change joined the merge queue** (yoyodyne-s3o0h), about 200 changed lines. It comes first, because the picture says something untrue until it lands. It is kept apart from the next one so that it need not wait for it.
- **No arrow across the words of another arrow** (yoyodyne-y55rj), 300 to 600 changed lines, for the named paths and for the steps of a run.

**One of the pieces left is over the usual range on purpose.** In piece 5 the panel is where a reader sees when each model is used, so its lines and the panel are checked together.

Pieces 5 and 6 each need piece 4, because what they add goes on the page. Neither needs the other.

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

The merge queue's step gives the change first and then saves what became of it. If the harness stops between the two, the next pass takes the same step again. Both routes find what they did the first time and do it only once, and they have to give the same answer as before, worked out from the run's record or from the note on the closed item.

The record of what became of a change follows [the rules for records several builds share](../decisions/records-shared-across-builds.md). An entry from before it was kept has none. Where the queue's record already shows that the change was put to the development manager, status goes on naming her. Otherwise it gives the reason the change came back and says that who was given it is not recorded.

## What a reviewer can check

- No agent, model, program manager or step is named in the drawing code or in the page's files, and no role is named there as giving or taking work.
- No entry in the list states a role where the registry has a rule, a permission, or a setting.
- What became of a change the merge queue sent back is recorded in one place, the queue's own step, and status names whoever has it or says that nobody does.
- Every decision the development manager's conversation accepts is named by a handoff or has a stated reason why it hands nothing over.
- The picture of the shipped configuration says that a person merges and that no pull request is opened, with no arrow about a pull request and no words about a merge queue.
- That picture has arrows from the development manager to the Lead Product Manager, the architect and the operator for stopped items, and one back from the Lead Product Manager only.
- A project with two reviewers has review arrows only at the one that is given changes.
- The page opens on the delivery path with every box shown, and the outline says everything the SVG of all handoffs does.
- The page lists no cases for which stopped runs reach the development manager.
- For each of the four ways a change can land, the arrows from the first step reach an end that is a success, and every step has an arrow out of it.
- In the wide arrangement the layout test fails on an arrow that crosses another arrow's words, on every named path and in the steps of a run.
- A missing `workflow-picture.json` is never described as a configuration that was not loaded.
- `workflow-picture.json` has one writer and holds nothing rule 6 excludes. A test with a configuration full of accounts, tokens, channels and people finds none of them in the file or on the page.
- The four tests of the epic's conditions pass on every surface the change adds.

## Still open

- **The look.** The operator has seen a prototype and has not said whether its look is right. A change he asks for is a change to the layout in piece 3 and to nothing else here.
