# Yoyodyne configuration

**A Yoyodyne project owns its configuration outright.** `yoyo init` writes a
complete `.yoyodyne/config.yaml` — every agent, backend, model selector,
provider account, instance count, and persona reference stated in the file — and copies the
personas themselves into `.yoyodyne/personas/`. Nothing is inherited at load
time, so what the file says is what runs, and an edit to it is an edit to the
harness's behavior with nothing in between.

The executable still contains a versioned, read-only bundle of agent definitions
and personas. It is the **template `init` generates from**, not a layer
underneath your project. A project therefore never needs access to the Yoyodyne
source checkout, and nobody reading its configuration has to be told where a
value came from.

**What owning your defaults costs.** A later Yoyodyne that improves a persona or
corrects a model selector does not change a project that already has its own
copy — nothing is inherited, so nothing arrives. It does say so, and moving a
value stays yours. That report, and inheritance for projects wanting the other
half of the trade, are both under
[Extending a built-in bundle](guides/configuration/setup.md#extending-a-built-in-bundle).

## [Writing a project configuration](guides/configuration/setup.md)

What `yoyo init` writes, the file's layout, where the harness looks for the
configuration, keeping it outside the repository, where the harness keeps its
state, how the layers combine, which parts of the product the `services` section
starts, and how to read back what a project runs under are in
[the setup guide](guides/configuration/setup.md).

### [Precedence](guides/configuration/setup.md#precedence)

Which layer's value wins is
[in the setup guide](guides/configuration/setup.md#precedence). This heading
stays here because documents written before that guide moved link to it.

## [Product specifications](guides/configuration/artifacts.md#product-specifications)

Where every role reads the product's intent from, which files count as code,
what identifies a document, how an approval is recorded, who may change which
document, and what a developer's change may not touch are configured as
[the artifacts configuration guide](guides/configuration/artifacts.md) says.
This heading stays here because the v1 harness design links to it.

## [Checks](guides/configuration/runs.md#checks)

The checks every change has to pass, the environment they run in, what they may
leave behind, how long they may take, where the whole suite runs, and what
happens to a check that could not run, are configured as
[the runs configuration guide](guides/configuration/runs.md#checks) says. This
heading stays here because every `.yoyodyne/config.yaml` that `yoyo init` wrote
before that guide moved points readers at it.

## [Scheduling ready work](guides/configuration/runs.md#scheduling-ready-work)

How ready work is picked up and how much of it runs at once, the developer
slots and the models each run is given, watching the queue instead of draining
it, and what a configuration change does to work already running, are
configured as
[the runs configuration guide](guides/configuration/runs.md#scheduling-ready-work)
says. The section below stays here, with the same example the guide gives,
because a test reads that example as this project's configuration; the guide's
own copy of
[a developer slot that prefers a label](guides/configuration/runs.md#a-developer-slot-that-prefers-a-label)
is the one to read.

### A developer slot that prefers a label

Each unit of `max_concurrent_developers` is a **developer slot**: the capacity
one developer run takes. By default every slot pulls in the order you set. A
slot can instead prefer a **label** — the tracker's own labels, which the
Lead Product Manager and the development manager put on work items — and then it
pulls the ready work carrying that label first, wherever that sits in the
order below priority 0, and the rest of the backlog only when none of its
label's work is ready.
On 2026-09-19 the operator directed that one of Yoyodyne's own developer
[seats](terms.md#the-register) — one running developer, as against the slot,
which is the capacity it fills — be dedicated to the `reliability` label, and
this is the block that does it, by giving the slot that seat fills a preference
for the label. The block is the operator's to paste into the project's
configuration by hand, because `.yoyodyne/` is a
[protected path](guides/configuration/artifacts.md#protected-paths-in-a-developers-change) no run may write, so
a project whose file does not yet carry it has a reliability seat that is
directed and not yet configured:

```yaml
execution:
  max_concurrent_developers: 3
  developer_slots:
    - prefer: [reliability]   # developer slot 1 pulls reliability-labelled work first
    # slots 2 and 3 are not named, so they prefer nothing
```

The reliability label means, in the operator's words, bugs, anything that
keeps the system from stalling, and anything that keeps the system from making
mistakes. The admission practice that goes with it, from the same day: every
item admitted under the reliability directive, every bug, and every stall or
mistake fix carries the `reliability` label from admission, put on by the
Lead Product Manager's `labels` field in the same write that admits the item, so the
item never exists unlabelled. The [conversation guide](guides/conversation/proposals-and-the-backlog.md#backlog-state-that-has-stopped-being-true)
states the same practice where it describes the `labels` and `label` actions,
in the section on an item's tracker state.

`developer_slots` is one entry per slot, in slot order, and it may be shorter
than the capacity — the slots it does not name prefer nothing — and never
longer, because a preference for a slot the capacity does not have is one
nothing would ever act on, so a longer list is refused when the file loads. An
entry names the labels it prefers under `prefer`, any one of which on an item is
enough; an entry written as `{}` or with `prefer: []` is a slot with no
preference, which is how the first slot is left alone and the second given one.
A slot may prefer more than one label, and more than one slot may prefer the
same label. Each label is held to the rule the tracker's actions hold a label to
— one word of letters, digits, dots, underscores, and hyphens, up to 64 bytes —
and compared exactly, so `Dashboard` and `dashboard` are two labels. A list in a
later layer replaces an inherited one whole, as `checks` does.

**What a preference changes is which item a slot pulls first, and nothing
else.** The item a preferring slot starts is claimed, developed, checked,
reviewed, and promoted exactly as it would be from any slot, under the same
contract and the same authority table. Configuration selects what a slot pulls
and never widens what it may do.

Three things follow from a preference, in the order a pull applies them:

- **A preferring slot pulls its label's ready work first.** With the example
  above and a reliability-labelled bug at priority 2 under an unlabelled item
  at priority 1, slot 1 pulls the bug ahead of the unlabelled one; the run's
  recorded reason says it was pulled into developer slot 1, which prefers the
  reliability label the item carries. This holds against priority 0 too: a
  preferring slot takes its label's ready work ahead of priority 0 work that
  carries none of its labels, whether or not it is marked `dedicated`, and no
  setting, timer or wait changes that. A priority 0 item that no slot's labels
  cover is taken by a slot with no preference, in the order, or by a preferring
  slot once none of its own label's work is ready. While every free slot has
  its own labelled work instead, the pass reports the item as waiting for a
  developer slot with none of its own labelled work ready, naming it and what
  the slot took, and [`yoyo status`](operations.md#where-the-harness-stands-the-four-lines)
  says how long it has waited.
- **A slot with no preference leaves labelled work to a preferring slot that is
  free to take it.** With slots 1 and 2 both free, the reliability item goes to
  slot 1 and slot 2 takes the next unlabelled item down the order. Where no
  preferring slot is free — the seat in slot 1 is working on one reliability
  item and another is ready — the label is only a preference, and slot 2 takes the
  reliability item in the order like any other. A label dedicates capacity to
  its work; it never withholds the rest of the machine from it.
- **A preferring slot never idles on an empty label.** Once none of its label's
  work is ready, slot 1 pulls from the rest of the backlog in the order like a
  slot with no preference, and its recorded reason says it fell back. The next
  reliability item admitted is pulled the next time slot 1 is free.

A replay test in `internal/orchestrator` reads the block above out of this
document, loads it as a configuration, and drives the scheduler over it, so the
example is held to doing what these three points say rather than described as
doing it.

A run's record can name the slot it occupies. Where it does, that is the run's
slot and no other: a change of labels, a different start order, a restart, or a
lowered `max_concurrent_developers` never moves it, and a run whose recorded
slot lies beyond the capacity is reported beyond the slots, keeping its number.
The one move is a run taken up again — a repair, a continuation, or a run picked
up by a new worker after a restart — while another run holds its recorded slot:
it goes on in the lowest free slot instead of waiting, records that slot, the
one it moved from, when, and why, says so in its history and on its status line,
and reads its sub-agent setting from the new slot. A run that keeps its slot's
endpoint pair moves the same way and is switched to the new slot's own
endpoints — that slot's pair, or the developer's own endpoint where the slot has
none — so no slot runs another slot's pair; the earlier and the new endpoints
and the configuration revision of each are recorded with the move, its
unfinished developer operation is kept as it stood, and its next developer
attempt starts a new session on the new endpoints rather than resuming the old
one. Every path that takes a run up again hands the store the slots'
endpoints: the pipeline's own, a decided repair, a continuation after a silent
provider stream or at the checks, a resumed merge, the merge queue's attempt to
bring a change up to date, and the reconciling sweep's. While no slot is free
the run waits for any slot to free, not for its own, and its record and its
work item say every developer slot is occupied. When two runs that recorded one slot are due to be continued in one pass,
each goes on in a free slot of its own, the older first.
A run the scheduler pulled into a slot records that slot in every project, or
the first free one, in the order below, where that was taken by the time the run recorded it, and
then its selection reason names the slot it runs in. The recorded slot is also
where the run's sub-agent setting is read from
([developer sub-agents](guides/configuration/recovery.md#developer-sub-agents-on-a-cheaper-model)). A run started with no slot named — a re-run or
fresh run a development manager's decision started, or a run started by name —
records the first free slot in the order the slots' preferences place it: a
slot preferring one of its labels, then a slot preferring nothing, then any
other. A run taken up again whose record names no slot records the first free one,
in the same order, as it is taken up. So the health check's list of what holds each slot and
the running line of `yoyo status` name the slot the record names. For a run
recorded before slots were, or one that found no number free, which slot a run is in is read off what is in flight against what the slots prefer, the same way every
time, by the scheduler and by `yoyo status` alike. A run over labelled work is in a slot that prefers its
label while one is unassigned, and everything else is in a slot with no
preference first and in a preferring slot only once those are full — which is
that slot having fallen back. Labels are read from what each run recorded at
its claim, so a run started by `yoyo run` counts against the slots exactly as a
scheduled one does. Where any slot prefers a label, the running line of
[`yoyo status`](operations.md#where-the-harness-stands-the-four-lines) says which slot each run is in and what that slot
prefers, and names each free slot with its preference under the runs; where
none does, the line reads as it always did. [The dashboard's Running now
section](operations.md#watching-from-a-browser-the-dashboard) names every slot whatever it prefers: each run's
slot with its preferred labels, a slot with none said to prefer no label, and
each idle slot listed under the runs. An item the only free slots walked
past for their label — an unlabelled item ranked above the reliability item
slot 1 pulled, with no other slot free — is reported by the pass as **left for
another developer slot** rather than as deferred, naming the slot and what it
pulled ahead of the item: the item waits on nothing about itself, and what
takes it is the next slot with no preference to come free, or slot 1 once its
label's work is exhausted.

## Running a work item against the workflow definition

The delivery loop's sequence is also written down as data, in the two built-in
workflow definitions this build ships — `delivery.yaml` for a project whose
integration the harness takes, and `delivery-human-approval.yaml` for one where a
person still approves it. **Every new run compiles the one its integration policy
binds and executes it beside the run**, which is the default and takes no
configuration at all. A project that wants its own sequence
[writes one and owns it whole](#the-definition-is-the-projects-to-own).

What "executes" means here is exact, and it is worth being plain about: the
definition resolves where the run goes next and records it. It does not perform
anything. What runs a work item is the same Go control flow it always was — the
run claims the item, invokes the developer, runs the checks, buys the verdict and
takes the promotion lease exactly as it always has — and the conversion that
moves the performing too is a later step with its own configuration.

A new run records a **workflow instance** beside its own record, standing on the
definition's first state, and every boundary the run crosses is put to the
definition: the state the run just performed, the outcome it produced, and the
transition the definition resolves from them. The doors the definition holds are
the registered delivery steps with their bodies replaced by nothing at all, so
delivery is untouched and what the instance costs is one small file write per
boundary.

### The definition is the project's to own

The built-in is the default and not the only option. A project that wants its own
sequence writes it beside its personas, under the same configuration directory,
named for the workflow it replaces:

```
.yoyodyne/workflows/delivery.yaml                  # automatic integration
.yoyodyne/workflows/delivery-human-approval.yaml   # a person still approves
```

Which of the two a run reads is the integration policy above, exactly as it is
for the built-ins: a project whose `approvals.integration` is `automatic` binds
`delivery`, and one where it is not binds `delivery-human-approval`. A project
that keeps neither file runs what this build ships, which is what every project
did before this existed and still takes no configuration at all.

**Nothing is merged between the two.** A project that writes one owns the whole
sequence from then on — the states, the transitions, the terminals — which is the
only arrangement where reading the file tells you what its runs execute. The
other side of that is the cost: a later Yoyodyne that improves the built-in does
not change a project that ejected a copy, so the copy is worth a header saying
where it came from. What it does do is say so. `yoyo config drift` compares each
copy with the built-in this build ships and lists, under `workflow`, every
transition the built-in routes that the copy does not route at all, as
*available*, with both sides; `yoyo config validate` and `yoyo doctor` say the
same in one line on standard error, naming each transition. A run of the copy
that produces such an outcome records a divergence, so offering it takes away
nothing the project chose. Every other difference — a transition the copy sends
somewhere else, a summary it words differently — is listed as *yours* and never
offered, because without a record of what the copy was made from nothing can
tell a project's edit from a later improvement. Nothing is adopted for you:
adopting one is an edit to the copy. Yoyodyne's own repository keeps one —
`.yoyodyne/workflows/delivery.yaml` here was copied from the built-in verbatim,
adopted so that this project runs the arrangement it ships, and a test holds the
two to one sequence: any difference fails it except a transition the built-in
has added and the copy has not yet adopted, which the test names.

**What a copy can change is the sequence and nothing else.** It selects among the
actions this build registered — `work-item.claim`, `candidate.develop`,
`candidate.check`, `candidate.review`, `candidate.integrate`, `run.complete` and
`run.clean-up` — and each action's authority is declared in Go, so no file can
make a run do anything the built-in could not. A state selecting an action
nothing registers, a transition to a destination that does not exist, an outcome
the step it selected never produces, a file answering to another workflow's name,
or a key the schema does not describe: each is refused, all of them are reported
together, and the file is refused whole.

The gate is not among the things a file can rearrange away. A definition that can
reach the promotion without a state that runs the checks and a state that buys an
independent verdict between the last write of the change and the promotion is
refused at compile, whatever order it puts its states in. Configuration selects
the sequence; it cannot make a guarantee optional.

**A copy that is wrong stops the run before it claims anything.** The refusal
names the file and the defect, and nothing falls back to the built-in — a run
that quietly executed a sequence nobody chose, under a name the project had
already used for something else, is the failure this location exists to prevent.
Refusing it costs nothing: no work item has been claimed, no worktree exists, and
no provider has been paid.

A run already in flight is treated differently, because by then the work is under
way and what is broken is only the watching. Such a run finishes exactly as it
would have and records a `workflow_divergence` naming the file, which is the same
thing it records when a definition is edited under an instance already running
it: an instance keeps the digest it pinned and is never migrated, so an edit — a
correct one included — stops the observation of the runs already going and
reaches the next one.

**The rollback is one key.** A project that wants the legacy path — the same
delivery with nothing observing it — writes:

```yaml
execution:
  declarative_delivery: false   # the rollback; the default is true
```

That is the whole of it. It reaches new runs only: everything already in flight
finishes on whatever it started on, in both directions, which is the section
below. `yoyo config show --effective` prints the value that applies and
`--origins` names the file it came from, so a rollback is something you can
confirm rather than assume.

Three fields on the run say what happened:

- `workflow_instance_id` names the instance, and a run carrying one is a run
  executing the definition. It is written when the run is created and never
  afterwards.
- `workflow_unobserved` is why a run has none although its project asked for
  one: the definition could not be built, or the instance could not be created.
  The run delivers as it would have and what is lost is the watching. Without
  it, such a run reads like a rolled-back one and is counted as one the
  definition agreed with.
- `workflow_divergence` is why the run stopped being observed: the definition
  sent it somewhere it did not go, refused an outcome it produced, could not be
  stepped at all, or had no outcome for the way the run ended. A run carrying one
  is a run to read before the definition is trusted with anything, which is still
  ahead of it.

  That last case is what keeps the record honest. A run can end by a route no
  definition expresses — a review that ended without a verdict and without the
  operator's stop, a `complete` that failed, a worktree that could not be cut
  before the first attempt — and none of those is observed, deliberately, because
  naming the nearest outcome would record the run ending somewhere it did not. So
  the instance is left standing where the two last agreed, and a run that reaches
  a terminal status with its instance still mid-graph records the gap itself as
  the divergence, naming the state it stopped in.

  That holds however the run reaches its terminal. A run its own process ends
  records it there; a run whose process died and is settled by `yoyo reconcile`
  has the same gap recorded by the sweep, in the same words, whether the
  settlement completes it, blocks it, or fails it. The completed case is the one
  worth naming: the work lands and the item is settled on it, so a run whose observation
  stopped halfway would otherwise read exactly like one that walked the
  definition to the end.

  **What is recorded is the gap, not the settlement.** A process that died can
  still have left its instance on a terminal — an ending the definition has an
  outcome for is stepped before the process stops writing — and such a run is
  settled carrying no divergence, on every one of those three settlements. That
  is the recorded baseline's blocked trace:
  `reconciliation-blocks-a-run-interrupted-while-developing` stops writing as the
  developer's attempt ends, the developer's ending sends its instance to
  `abandoned`, and the sweep blocks the run with nothing to record. An empty
  divergence there is the observation having finished rather than the sweep
  having missed it, which is why it is measured rather than left to be read off
  an absent field.

All three are on the run's summary, so `yoyo status <beads-id>` and its `--json`
carry them like every other fact about a run, and a divergence and an unobserved
run each get a line there. Neither is a reason a run ended: the run delivered
exactly as it would have, and what diverged or went unwatched is the observation.

Three divergences are already known and expected. The first two are
interrupted processes rather than anything about the work. A run interrupted while its
reviewer was being asked resumes at the checks rather than at the review, because
a resumed run re-earns the whole gate, and no definition has a transition from
the review back to the check; such a run records a divergence naming both. A run
whose merge a person approves, stopped to restart onto a new build while its
approved change was being pushed, is the same case one state later: its instance
is left standing in `publish` rather than sent to `abandoned`, and the resumed
run's checks record the divergence from there. A
process killed inside integration is settled by the sweep as succeeded with its
instance still standing in `integrate`, and records the gap that leaves. (That
is a local promotion; a process killed while landing through a pull request is
settled on the forge's answer instead, as
[a protected target lands through its pull request](guides/configuration/publishing.md#a-protected-target-lands-through-its-pull-request)
says.) Both are
left as divergences deliberately — the definition is missing a path the pipeline
takes, and an observation that quietly agreed with itself would be worth nothing.
The third is a replay conflict handed back to its developer, and only where a
project's own copy predates the transition for it: `integrate` answers
`reconciling`, which the built-in routes back to `develop`, so a run observed
through the built-in walks from the conflict to the developer and on without
diverging. A copy made before that transition existed does not route the
outcome, so a run executing it records the refusal as its divergence until the
copy adopts the line `reconciling: develop` under `integrate`; `yoyo config
drift` offers it, as the paragraph on copies above says. This repository's own
copy is one of those until a change carrying it lands.

**The default and the rollback both reach new runs only.** Whether a run is
observed is settled once, when the run is reserved, and read back off the run's
own record by every later process. So a run already in flight when you roll back
keeps being observed to its terminal, and a run started under a rollback you have
since undone carries on to its own terminal with no instance and nothing watching
it. There is no migration in either direction, which is the same rule an
in-flight instance is held to when the definition itself changes: it keeps
running the definition it was pinned to, or it stops being stepped and says so.

That is the price of the rollback, and it is worth stating plainly: writing
`declarative_delivery: false` does not stop the runs that are already going. It
decides what the next one does.

## Triage thresholds

Triage is what looks at work that has stopped moving. Its numbers are
configuration rather than constants, because each one is a judgement about a
project's pace — how long a merge may take before nobody merging it is news, how
many times one change may go round with a reviewer before going round again is
the problem:

```yaml
triage:
  stuck_merge_age: 2h        # how long an approved publication may sit unmerged
  review_rounds_cap: 4       # total review rounds one item may accumulate
  repair_grant_attempts: 2   # what a grant is worth, when triage grants one
```

**These are read by the triage docket**, which is where work that has stopped
moving — and work that never started, because the tree does not meet a
prerequisite the item states — is collected and delivered to the development
manager: `stuck_merge_age`
decides when an unmerged publication is docketed, and the item's budgets —
rounds spent, repair grants, re-runs, merge re-arms — are carried on every
entry so a decision about one is made against what the item is allowed to
spend rather than against the evidence alone. Deciding what becomes
of a docketed item is the development manager's; the caps are what refuse a
decision that would spend more than the item is allowed.

**The docket reads the record the guards enforce, not a count of its own.** Every
figure on an entry — the rounds spent, each decision recorded, and each cap
beside it — comes from the [per-item counters](#what-one-work-item-has-been-given)
a decision spends, and the re-runs already carried out come from the per-stoppage
re-run records under `<state root>/projects/<product id>/state/reruns/`. It
is read as the docket is read rather than written into the entry: the entry is
recorded once as the work stops and every decision about it is made afterwards,
so an entry frozen at docket time could only ever show every decision as absent.
That was the defect — a re-run decided and durably recorded, a resubmission
refused as one of one re-runs spent, and a docket showing nothing decided, which
nearly had one authorized recovery spent twice. An item whose record cannot be
read says so on its entries instead of rendering as an item nobody has decided
anything about.

The docket is built when something scans: `yoyo reconcile`, the moment a
development manager conversation opens, and every firing of a
[recurring task](#recurring-tasks) of hers, which carries the docket in the
message that wakes her — and beside it the "Needs a human" entries whose move is
the operator's, each with its age
([operations](operations.md#where-the-harness-stands-the-four-lines)). Only that last is scheduled, and only where a project
configures one, so `stuck_merge_age` is a floor rather than a promise — a
publication becomes docketable at that age and is docketed the next time one of
those happens.

**All three are read.** The docket above consumes `stuck_merge_age` — an approved
publication older than it is docketed at the next scan — and `review_rounds_cap`
bounds the [per-item counters](#what-one-work-item-has-been-given) below, which
every run writes to and `yoyo status <id>` reports. The development manager's
triage decisions spend them: a decision of `repair` takes a grant of
`repair_grant_attempts` rounds truncated to what the cap has room for, and
`rerun` and `rearm` each spend a budget of their own. Every one of the three has
a budget nothing else spends, and is refused once that budget is gone; the two
that buy review rounds — a repair grant and a re-run — are bounded again by the
round cap, which they share with each other and with every run of the item. The
[table below](#what-one-work-item-has-been-given) says which bound refuses
which.

Recording a decision and carrying it out are two steps, and three of the eight
decisions have an action for the second. Two of them are the opposite answers to
a run that stopped: `yoyo triage rerun` starts the item over in a fresh run,
from the change the stopped run kept where its branch is still there, and `yoyo triage
repair` continues the run that stopped on the change it already has. The third,
`yoyo triage rearm`, is about a publication rather than a run: it repeats the
merge request the forge dropped. A fourth action carries out no decision:
`yoyo triage resume` promotes an approved change the environment stopped short
of the target branch, spending nothing and asking nobody, because nothing about
such a stop is a verdict —
[the conversation guide](guides/conversation/the-triage-docket.md#resuming-an-approved-change-the-environment-stopped)
says what it records and what refuses it.

`yoyo triage rerun <run-id>` starts a fresh run of the item whose stopped run the
docket entry names. It takes the run and nothing else: the decision it carries
out and the reasoning it records come from the item's durable triage record
rather than from a flag. It is refused unless that run is terminally recorded and
still standing on whichever of the two docketed it — its blocker, or, for a run
that died before anything recorded one, the change it left behind — read from the
run's own record rather than from the
docket entry — and one docketed stoppage is re-run once, whatever the item's
budget still says. It is also refused unless a re-run decision about this
stoppage stands on that record, and names what is missing when none does. The
decision spends the item's re-run budget in the same write and authorizes exactly
one re-run, so what has already been claimed is read back against what was
decided. A stoppage nothing was decided about is refused, and so is one decided
otherwise; an item whose decisions have all been carried out is refused too. A
second stoppage needs a second decision — the counter is a total nothing clears,
so neither it nor a decision about the first stoppage says anything about this
one — which past the once-per-item cap is an escalation rather than a larger
budget. It is refused, finally, unless the work item itself is one
a run may start on — open or blocked, with nothing it depends on outstanding.
Blocked is deliberately among them: stopping the run blocked the item, and a
status written when work stops and never rewritten when what stopped it clears is
not something to refuse a decision over, so re-entry supersedes the standing
blocker rather than waiting for somebody to remember to reopen the item. What
still refuses is unfinished work the item waits for, and an item that has left
the backlog. The intake hold applies too, because the harness is the one
choosing the work; a re-run under a hold starts nothing and claims nothing, so the
stoppage keeps its re-run for after the hold is lifted. A
[step only a person can take](guides/work/choosing-the-work.md#a-step-only-a-person-can-take) that
the item declares and nobody has recorded applies for the same reason and in the
same way: the re-run is refused before the claim, in the words the queue holds
the item with, and the stoppage keeps its re-run for after the act is recorded —
the development manager deciding a re-run is not the operator taking the step the
item reserved for them. The fresh run records
the development manager as having chosen it, cites the decision it read that from
— whose, which conversation, which turn — and carries the reasoning recorded with
it, which is what `selected-work-passes-intake-and-records-why` asks of anything
the harness chooses, made checkable.

**Every one of those refusals is made before the stoppage's re-run is claimed**,
and the claim is what spends it. A condition asked after the claim would spend
the budget on refusing to use it: the item's status is the one that showed this,
where a re-run of a blocked item was refused for the status and the next attempt
was then refused by the once-only guard, for a run that had never happened. So a
refused re-run leaves the stoppage its re-run and says so, along with what would
make it stop refusing, and asking again once that is true carries out the same
decision. The opposite order holds past the claim, deliberately: the claim is
taken before the run is started, so a process that dies between the two has spent
a re-run nobody took rather than taken one nobody recorded.

**A refusal the fresh run meets past the claim gives the claim back**, because
the pipeline asks the item's state, the repository's and the provider's again
where it would start, and any of them can have changed since this action asked
its own. A refusal made there reserved no run, so it claimed no work item, cut no
worktree and invoked no agent, and what says which side of the reservation it
stopped on is whether the outcome names a run at all. So the claim goes back, the
refusal says so, and asking again once it no longer refuses carries out the same
decision. A refusal that does name a run is a run that existed and did something:
its claim stands and is settled like any other.

**A parked item holds a re-run until it is unparked.** A parking is somebody
deciding the item is not to be started yet, and a re-run is the harness choosing
work, so a re-run decided about a stoppage of a parked item waits as the
scheduler's pull does: nothing is claimed, the decision stands, and the first
pass after the item is unparked carries it out with nobody deciding it again.
The development manager is told so when she records the re-run, with who parked
the item; the pass records the wait on the item's triage record at once, and the
docket, `yoyo status`, and the item's hold read it as waiting on whoever parked
the item rather than as something the harness owes. The one parking that does
not hold a re-run is the one the stopped run placed on its own item, such as an
evidence landing's, because the re-run is the decision that parking waited for;
a raise's own parking still waits for its owner to release it.

**A full harness is a state rather than a refusal.** `execution.max_concurrent_developers`
is read before the claim, from the same runs in flight the reservation counts, and
every slot being taken neither refuses the carry-out nor fails it: nothing is
claimed, the decision stands until it is carried out or the development manager
withdraws it, and asking again once a slot frees carries out the same one. The
item is meanwhile the open work the scheduler pulls from, which is the other way
it reaches a developer, and the two agree because this claimed nothing. The last
slot can also go between that reading and the reservation; a claim taken for a
run the reservation then refused for capacity is **given back**, because that run
provably never started — a reservation refused for capacity creates no run
record, claims no work item and runs no agent. A claim carrying a run is refused
rather than removed. A withdrawal the harness could not write is reported rather
than swallowed: the stoppage has then spent its re-run on a run that never
started. The claim stays recorded as spent, and the development manager's list
names it — on the entry of the fresh run where one was recorded, and otherwise
on the stopped run's own entry, which comes back onto her list until she decides
about the claim. Whether it goes back is her decision, which the harness carries
out — [a re-run claim spent on a run that bought
nothing](operations.md#recovering-interrupted-runs) says how. Nobody edits the
record by hand.

**A pause the fresh run meets gives the claim back too**, and for the same
reason. The operator's hold on all activity, an unresolved directive, work the
item waits on, and a held intake are all read where the run would start, which is
past the claim, and each of them stops the pipeline before it reserves a run,
claims the item, or invokes an agent. So a paused outcome carrying no run is that
same nothing: the claim is given back, the pause is reported in place of the run,
and lifting it and asking again carries out the same decision — rather than
meeting the once-only guard for a run nobody ever made. Two of the four are read
before the claim as well, which is not the same question twice: that reading
keeps a harness already held from spending anything, and this covers one that
arrives while the claim is being taken.

**A fresh run the environment refused before any agent of it ran gives the claim
back as well**, and it is one of two give-backs on the far side of the
reservation. A
worktree whose checkout the harness's own budget ended is the case it was built
for: the run was reserved and its record says what stopped it, but no developer
was invoked and no change was delivered, so the claim bought nothing. Both halves
come off the run's own record rather than from anybody's word for it — the
refusing site writes that nothing of the round ran, because it is the only thing
that can know, and the run's settle marks the round refused only once it has
proved the round delivered nothing. Every other claim carrying a run stands and
is settled like any other, whatever became of that run, including one whose round
the settle could not classify: a claim given back twice is one decision starting
two runs.

**A fresh run that ended before it took the work item gives the claim back
too**, and it is the other. Its claim was refused by the tracker or never
confirmed, so it cut no worktree and invoked no agent: it never held the item,
and the claim bought nothing. The run's own record is what says so — it records
no claim time, no worktree, and the failure that ended it — and the item is
given a note saying the stoppage's re-run was given back and the decision still
stands. A run that took the item and then failed keeps the claim.

The re-run is recorded beside the counters, one file per docketed stoppage at
`<state root>/projects/<product id>/state/reruns/`, and it carries what the stopped
run preserved. Its branch and worktree are **kept** while the fresh run has not
integrated — that is what a development manager's guidance points at when it says
what to cherry-pick — and **retired** explicitly once it has. Anything that could
not be retired stays kept with the reason recorded: a worktree holding
uncommitted work and a branch whose work nothing promoted are both left exactly
where they are, because nothing else records what they hold. Nothing automated
deletes the record, for the reason nothing deletes a counter file — save the
withdrawals above, which remove a claim that provably bought nothing: one whose
fresh run the pipeline answered before it reserved anything, one whose fresh
run the environment refused before any agent of it ran, and one whose fresh run
ended before it took the work item. A claim the development
manager decided to give back is not removed: the record says it was given back,
on whose decision, why, and who carried it out, and it no longer counts as
spent, so the stoppage may be claimed again — the new claim keeping every
earlier give-back.

A retirement is written onto the stopped run itself as well, under that run's own
lease, because its record is what `yoyo status` and the docket read to say
whether its branch and worktree are still there. A stopped run promoted nothing,
so the removal names the run that superseded it — `artifacts_retired_by` on the
run's state — which is the second way a recorded removal is earned beside a
promotion of the run's own. The third is `worktree_swept_at`, written by the
[convergence sweep](operations.md#recovering-interrupted-runs) when it retires
an old stoppage's checkout to keep a machine's worktree registrations bounded;
it earns the checkout alone. Where that checkout held uncommitted work,
`preserved_work_ref` names the ref it was recorded on first — the run's record is
the only place that connects the ref to the item it belonged to, and the sweep
writes the ref onto the work item too, so the person picking that item up has a
route to the work rather than only the failed run's own note naming a directory
that is gone. The fourth is `branch_swept_at`, written by the same sweep when it
deletes a branch whose work the target provably carries; it earns the branch
alone, and it is recorded because `Preserved()` asks `branch_removed` and nothing
else — a deletion nothing wrote down leaves the run advertising a branch that is
not there. A
retirement the harness could not write onto that run is reported rather than
swallowed: the artifacts are gone and its record still says otherwise, which is
a thing to go and correct.

The pull request the stopped run published is the third artifact, and it is
retired at the same moment: once the fresh run has integrated, that request
carries work that landed by another vehicle and will never merge, so it is closed
with a comment naming that vehicle and the remote branch it published is
deleted. The run's own record keeps which vehicle retired it — `superseded` on
its `pull_request` — which is what stops the
[convergence sweep](operations.md#recovering-interrupted-runs) asking the forge
about a request that is already closed. That sweep closes the same requests for
every stopped run nothing triaged, so a project wired without forge access here
loses timeliness rather than the cleanup. The fresh run integrating nothing
retires nothing: the request stays open, as pending work on a preserved branch.
A promoted run's publication that nothing asked the forge to merge, handed back
by the re-run, is retired the same way once the fresh run lands — its record then
carries both `handed_back` and `superseded`.

`yoyo triage repair <run-id>` is the other half of the same pair, and it starts
nothing over. It re-enters the stopped run's
own repair loop: the same branch, the same worktree, the same developer session,
and the reviewer's findings handed back exactly as they were written, beside
the decision and the item as it now stands
([what a repair is given](guides/work/running-an-item.md#what-a-repair-is-given)). A run
whose record holds no developer session — its session's budget ran out before
the provider reported one, the provider never returned one, or the harness
carried the run on itself at a step with no developer — is not refused for it:
the repair starts a fresh developer session in the same worktree on the same
change, hands it the failure, the run's record, and the work item, and spends
the grant exactly as re-entering a session would. The run's record says the
repair started a fresh session and why. A stall or a check-stage continuation
still needs the session it stopped in. A developer attempt whose provider
reports no session keeps the session the run already held on its record, so a
run the harness continues past a silent session does not lose it.

**What it may hand the run is the grant the development manager already
recorded**, and it spends nothing of its own. Deciding `repair` is what takes the
item's grant — `repair_grant_attempts` rounds, truncated there to what the round
cap had room for — so this reads that record for how many attempts it is worth
and hands the run exactly that. Like a re-run, it takes the run and nothing else:
the decision it carries out and the reasoning the run and the item record come
from the durable triage record of the item that run was made for, and the
account it writes cites the conversation and the turn the decision was recorded
on. A stoppage with no repair decision standing about it on that record is
refused naming the record that is missing — which is also what a repair
recorded about some other run meets, so a decision is only ever carried out
against the run it names — and a run whose own record names a different item
from its docket entry is refused naming both. An item whose grant the harness
has already carried out is refused too, which it counts from the continuations
the item's runs record. Past the once-per-item cap a second is an escalation rather than a larger
budget, and an item with no rounds left never gets a grant to carry out at all.

Five more things refuse it. The stopped run has to be really over, terminal and
still standing on whichever of the two docketed it, read from the run's own
record rather than from the docket
entry. The run has to have recorded a repair input — a replay conflict is one,
recorded on the run before it stops — or be a stall; a run whose provider kept
refusing never had a failure returned to its developer and has no attempt to
carry on with, and a re-run is what it needs. A stall is continued rather than re-run: the harness is what stopped
it, before anything judged the work, so what it is owed is the attempt it was
stopped in, resumed in the session it stalled in — and the continuation counts
no review round and no repair attempt, because a stall judges nothing. A run
whose record says its approved change conflicted on replay is continued like
any other repair input (yoyodyne-ifd.132): the change is moved onto the target
first, with the conflict left in the worktree, and the run's current developer session is
handed it to reconcile. The
preserved worktree has
to be as the harness left it: what a continued developer is handed back is
whatever is in that worktree, so a HEAD that moved — an operator mid-surgery, an
agent that committed — is a person's to decide about, and the refusal leaves the
item blocked and says so. And that worktree has to still hold the change: a
checkout the harness would call its own and that holds nothing passes the gate
above and fails this one, and a developer handed the reviewer's findings and an
empty directory delivers an empty repair or reinvents the change from them, with
nothing in the run's record afterwards to tell either from a repair that went
well. A stall is not held to that last one, for the reason the resumed run below
exempts the same case: nothing was handed back to be about a change, and an
empty worktree is what the attempt it is owed starts from.
And the decision standing about the stoppage has to still be the repair:
one decision stands per stopped run, and a re-run, an escalation, or a wait
recorded in the repair's place released the rounds the repair had reserved (see
[what spends a round and what does not](#what-spends-a-round-and-what-does-not)),
so a repair carried out on that run afterwards would spend attempts the item's
record no longer holds room for, on a decision nobody holds any more. The intake
hold applies for the reason it applies to a re-run: this spends on a provider,
and the development manager naming the item is not the operator naming it.

**The resumed run asks the same question again**, and blocks rather than
spending where the answer has changed. That is the enforcement rather than a
second opinion: it binds every route into a run that continues a change — this
action, an interrupted process a later invocation picks up, and whatever
re-entry is built next — because a worktree that lost its change looks exactly
like a valid one and is caught by nothing else. It is asked of every resume whose
worktree is supposed to hold a change already, which is two different cases: a
run picked up inside its repair loop, which carries a failure returned about a
change it made, and a run picked up at the checks or at the review, which has
completed a developer attempt and has nothing else for those steps to judge. Only
the run owed its first attempt is exempt, because an empty worktree is what that
attempt starts from. The blocker it records names the run's branch as where the
preserved work is, and says plainly that nothing was developed, checked, or
reviewed, because the empty diff behind it is not a verdict on the change.

**A fresh run is refused where a repair is owed**, which is the same loss
arriving by the opposite route: nothing is handed back at all, and a run starts
clean on an item whose last run stopped with its change preserved. The fresh
worktree is a perfectly valid one off the target branch, so nothing downstream
notices; what makes it visible is the stopped run's own record — terminal, its
blocker standing, a failure returned to its developer, and a branch that still
carries the change. So `yoyo run` reads that record before it reserves anything,
and refuses, naming both the repair that would continue the change and the re-run
that would deliberately start a fresh run, carrying the kept change forward with
any conflicts left for its developer to resolve, or starting from the target
branch where that change's branch is gone. The one fresh run of such an item that is
right is the re-run, and it says so in the record before it starts: triage claims
it against the stoppage, and a claim naming that run is what lets the fresh run
through. Nothing is reserved, claimed, or created by the refusal, so carrying out
either decision afterwards costs the stoppage nothing.

**And the repair itself is dispatched to the run it is about**, which is the
other end of the same loss. Every recorded instance of a repair round going
missing was a dispatch that started something fresh instead — the scheduler
pulling the item off the backlog, or somebody naming it with `yoyo run` — so a
carry-out that only named the item was one a fresh run satisfied. It names the
run as well, and the entry point it names it to re-enters that run or refuses:
it reserves nothing, claims nothing, and creates no worktree, whatever it finds.
A dispatch that finds no run in flight, or a different run of the same item,
says which of the two it found and stops there, leaving the stoppage and its
branch as they were. The refusal in `yoyo run` above is then the backstop for
the routes that never carried repair intent at all, rather than the only thing
standing between a repair and a clean worktree.

**A repair supersedes the blocker rather than needing somebody to remember to.**
The run that stopped blocked its item and recorded the blocker on its own state,
which `yoyo status`, `yoyo reconcile`, and the docket all read as the fact that
it has stopped. So re-entry clears both at the moment it happens: the item is put
back with the decision recorded on it first, and the run's blocker is cleared onto
the continuation that supersedes it, which keeps the words it was recorded in and
the grant that bought the attempt. The order is the item first, because a run
recorded as running behind an item that still says it is blocked is the one
half-finished state nothing else here would notice. The note before the claim
describes preparation, and the success note is appended only after the run's
continuation has been saved and read back. A refused claim or an unconfirmed save
reports that outcome and dispatches no developer. A save that replaced the record
but failed to confirm its durability is reported as uncertain, even when the
continuation can be read back.

Recovery reads the item and run before making another transition. It reuses an
item already claimed and confirms a continuation already recorded for the
standing repair decision without adding another continuation, attempt, or grant.
The recorded continuation carries `dispatch_pending` until the pipeline confirms
that it adopted and accepted the named run. A pause before adoption can name the
existing run without accepting it, so its dispatch remains pending. Later
scheduling passes offer a pending continuation whose run has no live lease
holder, even though it has consumed its grant and still occupies a developer
slot. Recovery confirms durability and reuses that slot before dispatching; it
takes no new slot or grant. A live leased run is left to finish, and an accepted
dispatch is not offered again. A repeated repair command reads and reports an
already served continuation without another continuation or dispatch. Success
notes carry a separate `success_note_pending` marker on their continuation.
Accepted dispatch and a completed run leave an unconfirmed note pending: later
pulls retry note delivery without taking a developer slot, making a new
continuation, or charging another attempt. Recovery checks the item's existing
notes before appending a missing success note or recognizing one whose response
was lost, then records its confirmation. It leaves live leased runs alone.
Once the continuation is confirmed, a failed note is reported alongside it
rather than making a recorded continuation look absent.

The continuations are recorded on the run itself, under `repair_continuations` in
its state file, and they are what the continued run's repair loop adds to
`execution.repair_attempts_before_replan` to know what it may spend. They are
also how the harness knows what a grant has already bought: summed across an
item's runs, they are what a second re-entry is refused against.

`yoyo triage rearm <run-id> --reason "<the recorded decision>"` is the third
carry-out, and it is about the other thing that stops: an approved change
published to a forge that queued its merge and then dropped it. **It repeats
exactly the request the reviewer's verdict authorized** — the same pull request,
by the method that verdict's own merge recorded rather than one this action picks,
pinned to the commit that was integrated — and it overrides nothing to do it.
Administrator privileges are never used, and repeating an identical request is
not merging past a requirement: the forge's requirement machinery runs again in
full, which is the whole reason the design permits it.

**It is bounded per publication rather than per item**, at one. The development
manager's decision spends that publication's budget as it is recorded, and what
says the decision has been acted on is the publication's own durable counter, on
the run's record, written before the request is made. A publication with as many
re-arms made as decided has had everything triage decided about it carried out,
so a second drop of it is refused here and recorded as an escalation on the item:
the blocker the sweep leaves for a second drop says so in as many words. The
decision itself is read back too, as the re-run's is: one decision stands per
stopped run, so a re-arm the development manager recorded and then decided to
escalate instead leaves the budget spent and the standing decision an escalation,
and a re-arm is refused on that record rather than carried out on a decision
nobody holds any more. The account it reports cites the conversation and the
turn the decision was recorded on; the `--reason` is the words given to this
command, attributed to that rather than to the role.

**What refuses it, all of it asked before anything is spent.** The forge's own
merge state has to name nothing only a person can satisfy — a conflict with the
base branch, a request still in draft, a base branch that has moved ahead, a
protection rule the request does not meet — and a state that could not be read
refuses too, because this is a gate. The request has to be unchanged: its head is
still the commit the run integrated, and the remote target still passes the same
pre-merge content check the original gate ran. And the work has to be settled —
the run that made the publication terminally recorded, and no run of the item in
flight — which is the precondition a live incident bought, where a publication
re-armed under a live run left a hand-written amendment stranded on a preserved
branch. The intake hold does not apply, because a re-arm chooses no work: it
repeats a merge request an approving verdict already authorized, for a change
that already passed every gate. On an unprotected target that change is already
integrated locally; on a protected one it is on its pull request and nowhere
else ([a protected target lands through its pull request](guides/configuration/publishing.md#a-protected-target-lands-through-its-pull-request)), and the re-arm
is how it lands — either way, nothing new is selected.

It takes the target branch's promotion lease before it asks the forge for
anything, so it queues behind whatever is promoting into that branch now — a
re-arm is an integration retry against the target branch, and
`one-promotion-per-target-branch` binds it as it binds the promotion itself. The
lease covers the forge reads and the pre-merge check as well as the merge, and
not the merge alone: that check on the remote target is the evidence the repeated
request stands on, and a promotion admitted between the check and the merge
invalidates it. Everything answerable from the harness's own records — nothing
docketed, a live run, no decision left to carry out — refuses in front of the
lease, so an ordinary refusal holds up no promotion. A merge the forge queues
again puts the run back where `yoyo reconcile` settles it, and clears the run's
own record of the drop — the publication failure and the blocker that said the
forge had let the merge go — so `yoyo status` stops describing a publication that
needs a person while the forge is holding the merge again. The work item's
blocker is the sweep's to settle on what the forge does next: a merge closes the
item, and a second drop writes a fresh one there.

The other four decisions still carry themselves out no further than the record:
a re-scope, a wait, and an escalation ask for no action at all, and a crossing
moves a cap and asks for nothing either — what it makes recordable is the
decision it was for, and that decision is carried out as above. The budget is
spent when the decision is recorded, which is the same order every counter here
is written in — an attempt nobody took rather than one nobody counted — so a
decision nobody acts on has still cost the item its budget.

`stuck_merge_age` is how long an approved publication may sit unmerged before it
is docketed. It is an age rather than a deadline because what makes a
publication stuck is that nothing has happened to it, and nothing happening
offers no event to hang a deadline on. It must be positive: an age of no time at
all dockets every publication the instant it is made, which is a docket of
everything and a triage of nothing.

It is also how long a merge may wait with the forge. A merge still queued, or
dropped and waiting to be brought up to date, this long after it was queued is
asked about by `yoyo reconcile`, withdrawn where the forge still holds it, and
recorded as not merged with the forge's reason, on the development manager's
docket of stopped runs
([operations](operations.md#recovering-interrupted-runs)).

It is also how long a decision to `wait` leaves that entry alone, whether the
entry is a publication or a stopped run. Waiting says "not yet" rather than
deciding anything, so the entry comes back once it has been sitting there this
long again — otherwise a merge or a stopped run nothing is happening to would
disappear on the strength of a decision to look at it later, since nothing about
it will ever change to bring it back. Until then the development manager's
docket still lists it, after every entry nobody has decided, saying until when.
A wait that names the admitted work item it depends on takes no window from this
age at all: it lasts until that item is closed or retired
([how a wait names its item](guides/conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work)).

`review_rounds_cap` bounds the review rounds one work item may accumulate in
total — across repairs, across runs — past which triage may no longer hand it
back for another repair. Past the cap triage still has three things it may do:
escalate the item, re-scope it, or cross the cap. `0` is a choice somebody can
mean and is accepted as one: an item that reaches triage at all is never
repaired again without a crossing. What crosses it for a single item is
[a recorded crossing](#crossing-a-cap-the-operator-decides-to-cross): the operator's
own override, to any ceiling, or the development manager's, far enough for the
one decision that was refused and five times per item — which is what makes an
escalation answerable rather than only
sayable, and what stops most of them being needed.

`repair_grant_attempts` is how many repair attempts triage hands an item when it
decides the work is worth another go. Leave it out and it follows
`execution.repair_attempts_before_replan`, tracking that budget rather than
copying it: raise the budget and the grant rises with it. It may not be zero,
because a grant of nothing leaves the item exactly where granting nothing would
have. A project that configured no routine repair attempts at all still gets a
derived grant of 1 rather than a configuration that fails to load — the grant is
triage's deliberate exception to that budget, not another helping of it.

A grant is counted in repair attempts, and a decision buys one. Carrying out a
decision of `repair` hands the run the attempts that one grant was worth when it
was recorded, as the round cap left it, and no more: an earlier grant the item's
record still holds that nothing carried out — its run could not be re-entered,
or a re-run was decided in its place — is not added to it. The run's record and
the item's notes say both: one repair grant, what it bought, and how many of
those attempts the run was handed.

### What one work item has been given

The thresholds above bound something, and what they bound is a durable record
per work item: the repair grants triage has given it, the re-runs it has caused,
the merge re-arms it has made — with what each publication of the item has had of
them — and the **review rounds** the item has cost across every run of it. It lives beside the runs under the state directory, one file per
item, and it outlives them — a run is settled and its worktree and branch are
removed, and what the item has been given is still there.

That it is not on a run is the whole point. Every budget a run spends starts
again at zero in the next run, so an item handed back, run again, and handed back
again is an item nothing was bounding. `yoyo status <id>` reports it under that
item's runs, in text and in `--json`:

```text
triage of yoyodyne-ifd.90: triage has spent 2 passes on it
  review rounds: 3 spent across every run of this item, under the cap of 4
```

At or past the cap — 4 of 4 exactly included, because a grant needs a round and
none remains — the same line reads: `review rounds: 6 spent across every run of
this item — at or past the cap of 4, so no decision that buys a round remains`,
and the line under it names the one thing that changes that, so the dead end and
the way out are read in the same breath:

```text
    `yoyo triage override --budget "review round" --cap <n> --by "<you>" --reason "<why>" yoyodyne-ifd.90` crosses it to any ceiling; the development manager may also cross it far enough for one more decision, 5 times per item, and the Lead Product Manager may grant 5 more past those, and each of those reaches you in the channel as it happens
```

What may still happen without crossing anything is what the budget lines beside
it say: waiting, re-scoping, and escalating spend nothing, and a merge re-arm
spends only its own budget, whatever the rounds say.

```text
  repair grants: 1 of 1 permitted; re-runs: 0 of 1; each is refused by its own budget or once no round remains
  merge re-arms: 1 across every publication of this item, 1 permitted per publication
    publication:run-a#92: 1 of 1 permitted
  1 grant(s) were cut down to the rounds the cap still had room for; 1 round(s) were granted in total
  waiting, re-scoping, and escalating spend nothing and stay available; a re-arm spends only its own budget, whatever the rounds say
```

The re-arm line is the one that reads differently, because its ceiling is not
the item's. A re-arm repeats one already-authorized merge request, so it is
bounded per publication: the count is the item's total across every publication
it has made, the cap is what one publication may spend, and each publication
that has spent any of it is named beneath. An item that published three times has
three separate budgets, and one publication being out says nothing about the
others.

**The first line counts what has been spent, not how many times triage looked.**
Three of the development manager's eight decisions spend a budget here — a
repair grant, a re-run, a merge re-arm — and `wait`, `rescope`, `escalate`, and
`retire-raise` cost nothing and reach no counter, so an item that was escalated reads `triage
has spent nothing on it`. A `cross` reaches no counter here either: it moves a
cap rather than spending one, and where it is reported is the crossing lines
under these budgets. Whether stopped work has been decided, and what was
decided, is recorded on the work item itself — and on the docket entry, which
every decision about a stoppage closes, so a stoppage settled without spending
anything still leaves the docket rather than being put to the development
manager again. A `cross` closes nothing, because it settles nothing: the entry
stays until the decision it made recordable is recorded.

**This is also what the docket reports.** Every entry for an item carries these
counters and these caps, read as the docket is read, so what `yoyo status` says
about an item, what a docket entry says about it, and what refuses the next
decision about it are one record rather than three counts of it.

**A round is a reviewer verdict that sent a developer attempt back**, counted
across every run of the item. A re-review no developer attempt produced is not
one, so a promotion that [loses its race](guides/configuration/publishing.md#losing-a-race-for-the-target-branch)
and gets a fresh verdict on the replayed change is not charged for it — counting
that would charge an item for losing a race it did not cause. A review re-asked
for after an interrupted process is the same case and is counted once for the
same reason. Rounds are recorded whatever a cap says, because a round is
something that happened rather than something being asked for.

**A verdict that approved the change is not a round either.** The cap stops an
item buying the same argument another round, and an approval ends that argument
rather than taking another turn of it; what becomes of an approved change
afterwards — a promotion that conflicted, a merge the forge dropped — is not the
change disputing with its reviewer. Charging it walked items toward the cap on
their own success, and one such item reached triage with every recorded decision
about it refused.

**Neither is a repair whose whole residue is one out-of-scope finding.** The
reviewer said the work is right and named one thing beside it that is not this
change's to do — outside what the item asked for, or too trivial to hold the
change for — which is the same ending with a note attached rather than another
turn of the argument. The reviewer says so with the finding's `disposition`,
`out_of_scope`, which is separate from its severity: `minor` says how serious a
problem is, and the disposition says whether this change has to fix it. The
budget reads the disposition and never the severity, so one minor finding with
no disposition is charged like any repair; reading the severity made a real
defect labelled minor a free round (yoyodyne-ifd.359). One out-of-scope finding
is the whole of the rule: two notes is a list and a list is the reviewer still
arguing. The work still goes back to the developer and the run still spends an
attempt on it — what changes is the item's bill, not what happens to the
change. This is the operator's direction of 2026-09-05, after four items in a
week reached their caps on rounds of exactly these two shapes and each took a
person to unstick.

**It loosens no bound**, and what holds that is other budgets rather than the
rounds. An approval sends the change to promotion rather than back to the
developer, so the only thing that asks for another verdict inside the same run is
a promotion that lost its race and replayed. A replay that passes spends no
budget; a replay that is stopped on the change, or conflicts, makes its lost
race one of the five counted before the run gives back its slot, and
`execution.integration_retries_before_reconciliation` bounds the replays that
stop on the change. A replay that applies cleanly and passes its checks is
counted by nothing, so the approvals it asks for are bounded only by the target
branch ceasing to move. A trivial residue
does send the change back, and `execution.repair_attempts_before_replan` bounds
that: an attempt is spent by the attempt, whether or not the verdict that asked
for it cost a round. How many runs an item gets is bounded in turn by the repair
grant and the re-run, each once per item.
None of those budgets is the round cap and none can be spent through it,
which is what stops the exclusions turning into a budget nothing bounds.

**An uncharged verdict is recorded without being counted**, and that is what
keeps the replay exclusion above true rather than nearly true. Both exclusions are
one mechanism: an attempt a reviewer has already answered about is charged at
most once, whichever way either answer went. A promotion only follows an
approval, so an approval nothing recorded would leave the replayed attempt
looking unjudged — and the replay's fresh verdict can be a repair, because the
ground moved — which is the race charged to the item after all.

**Each counter is written before the action it counts takes effect**, so a
process that dies between the two has recorded a grant it did not give rather
than given one it did not record — an unspent attempt rather than a duplicated
one. **The decision that authorized the spend is written in the same
update** — the word, the stoppage, the reasoning verbatim, and where it was
recorded — so a record cannot say a budget went without saying what was decided.
That is what the actions carrying a decision out read, rather than words from
whoever ran the command. Decisions that spend nothing are recorded too, and one
stands per stopped run. Concurrent updates are serialized per item, so no increment is lost, and a
record that cannot be read is a refusal rather than an empty budget: an
unreadable budget read as empty is every cap in it stopping to mean anything.
Recovery from one is a decision, not a repair: the record is one JSON file per
item at `<state root>/projects/<product id>/state/triage/`, named by a slugged
rendering of the item id with a digest suffix (so a listing reads which item
each file belongs to, and two ids that render alike still get their own files
— match on the slug). Read it and fix what is malformed if the history is
worth keeping — or delete it, which resets every budget the item had spent,
and is therefore a deliberate re-budgeting to record on the work item in the
same breath, not a cleanup. Nothing automated deletes one, for exactly the
reason nothing reads one as empty.

Which threshold refuses which action:

| Action | Refused by |
| --- | --- |
| another repair grant | one per item, and `triage.review_rounds_cap`, truncated to the rounds it still has room for — one precondition among several: the decision recorded here spends the budget, and `yoyo triage repair` re-enters the stopped run's repair loop on it, which is a claim the harness makes rather than the operator, so `selected-work-passes-intake-and-records-why` also requires the intake hold consulted before the run is continued and the reasoning recorded in the run's durable state. That action is bounded again by what the grant has already bought, read back from the continuations the item's runs record, and it refuses a preserved worktree that is not as the harness left it and a run whose standing decision is no longer a repair |
| another whole run of the item | one per item, and `triage.review_rounds_cap`, refused outright once none remain — one precondition among several: the invariant `selected-work-passes-intake-and-records-why` also requires the intake hold consulted before the claim and the selection reason recorded in the run's durable state. The decision recorded here spends the budget and is written beside it, naming the stoppage and where it was recorded; `yoyo triage rerun` starts the run, is bounded again by one re-run per docketed stoppage, and reads that decision back — with this counter, against the re-runs already claimed — as the proof that one is there to carry out and as the words its attribution is built from |
| re-arming a merge the forge dropped | one per **publication**, not per item — a re-arm repeats one already-authorized merge request, so an item that published three times has three separate budgets. One precondition among several: a re-arm is an integration retry against the target branch, so `one-promotion-per-target-branch` binds `yoyo triage rearm`, which takes the target branch's promotion lease and repeats only the identical already-authorized request. The decision recorded here spends that publication's budget and is written beside it, naming the run whose publication it is about; the action reads both back — the budget against the re-arms the publication's own record says the harness has made, and the decision as the one still standing about that run — as the proof that a decision is there to carry out, and a second drop is an escalation rather than another re-arm |

The first two buy review rounds, so the round cap bounds them, and a grant is
**truncated** rather than refused where some rounds remain: at the defaults an
item that has been through its repair budget once has spent three rounds of
four, so the configured grant of two attempts is cut to the one round that is
left, and the truncation is recorded. An untruncated grant would promise a round
nothing would let it take, and one that overshot the cap would make the cap
decorative.

The room it is cut to counts what a grant already recorded has promised, not
only the rounds the item has produced. A grant is spendable from the moment it
is written, so two taken before either is carried out would otherwise be cut
against the same room and promise between them more than the cap has, with
neither one overshooting it. What a grant has promised and the item has not
spent is a reservation, and it is released where the round is not going to be
produced — see [what spends a round and what does not](#what-spends-a-round-and-what-does-not)
below — so the room a later decision is cut to is what the item may still
actually cost.

**The round cap is not their only bound, and could not be.** Each of those two
is also once per item, which is not configured because it is the workflow rather
than a judgement about pace: triage takes its own decisions about one item once,
and a second is an escalation rather than a bigger budget. The rounds cannot
stand in for it — they bound what an item costs, and an item whose runs stop
before any reviewer verdict, on a provider that kept refusing or a replay that
conflicts, costs no rounds at all. With only the round cap, that item could be
handed back and re-run without bound while every counter read zero.

A merge re-arm buys no round at all, which is exactly why it needs a bound of
its own: an action that costs nothing to take is the one that can be taken
forever. It is also the only one of the three that is not the item's. What a
re-arm repeats is one merge request the reviewer's verdict already authorized,
so the governed design bounds it at **once per publication** and calls a second
drop of the same publication an escalation.

It shipped keyed to the item and sized by
`execution.integration_retries_before_reconciliation`, which was a different
bound in both halves: it granted one publication a second re-arm the design
calls an escalation, and it refused a later publication of the same item its
first. It is now once per publication and reads no configuration at all, so an
operator raising the integration retries cannot move it back.

#### What spends a round and what does not

Stated once, because the rule above — an approval is not a round, and neither
is a trivial residue — was yoyodyne-ifd.279's and the record afterwards showed
it not holding: eleven approved overrides in five days, every one on an
undisputed change. So yoyodyne-ifd.391 completed it: **the cap counts only
rounds that ended in a verdict requiring repair against a change that was
present.** The counter is charged at verdict time and by nothing else. A round
spends when the reviewer sent the work back with anything but a single
out-of-scope note, about a change that was in the worktree to be judged. A round
spends nothing when it approved the change; when its whole residue was one
finding the reviewer disposed of as out of scope; when
the reviewer escalated the item instead of judging the change, which hands
nothing back; when it judged an empty diff, whatever it said about it — a
mis-selected run, a stale worktree, and a developer that delivered nothing all
put the same empty diff in front of a reviewer, and the development manager
reported those rounds counting identically to real repair rounds; when it was
granted and never executed; and when a promotion after an approval conflicted
on replay, which reached no verdict and leaves the approval standing on the
stopped run for the conflict path to re-enter through. What bounds a developer
that delivers nothing is the run's own repair budget, exactly as it bounds a
trivial residue. Whether a diff is empty is measured against the run's recorded
base commit, not against what happens to be uncommitted: the harness commits
each attempt before the reviewer sees it, whatever `approvals.publishing` says,
so a committed change judged with a clean status is a change that was present,
and a repair verdict on it spends a round
([the counters of the first such run](diagnoses/yoyodyne-ifd-399-empty-diff-rule-is-base-relative.md)
say so).

The last two are about the reservation a grant makes rather than about a
verdict. A repair grant reserves its rounds against the cap the moment it is
recorded, so that a second grant cannot promise the same room twice, and the
round budget refuses against what the item is committed to rather than what it
has cost. That reservation is released, not spent, where the round it promised
is not going to be produced: by a granted round whose verdict charged nothing,
one round at a time and only for a round of the run the repair was decided
about — a verdict in some other run of the item reserved nothing and releases
nothing — and by a decision recorded in the repair's place — a re-run, an
escalation, a wait — for what the repair reserved and the item never spent.
Both regression cases cost an operator override before this held. On
2026-09-15 yoyodyne-ifd.349's granted round approved the change and the
promotion stopped on a replay conflict, and the re-run was refused at 4 of 4
with three rounds spent — the approving round counted through the commitment.
On 2026-09-18 a repair on yoyodyne-ifd.309 reserved the cap's last round, the
harness found the run's worktree retired and refused to carry it out, and the
re-run recorded in its place was refused at 6 of 6 — a round that never ran
counted the same way. Each repair decision records the rounds it reserved,
which is what the decision superseding it releases; a repair superseded by a
repair keeps both reservations and records their sum; and `yoyo triage repair`
refuses a run whose standing decision is no longer a repair, because the rounds
that repair reserved have gone with it.

#### Crossing a cap the operator decides to cross

**A cap refuses the answer to an escalation as readily as it refuses a machine,
so a cap is crossable — in a record, by somebody named, and for a stated
reason.** Every cap above stops triage handing an item back again, which is what
they are for — but they stopped the recording as well as the carrying out. A
development manager past the round cap could not record a re-run of the item;
`yoyo triage rerun` refuses without that record; and escalating recorded neither.
So a cap-exhausted item was unrunnable by every path the harness keeps a record
of, and an operator who read the escalation and ruled that the work should be run
again had that ruling carried out by admitting fresh work in its place.

There are two crossings and they are not the same size. **The operator's is
`yoyo triage override`, below: any ceiling, any budget, including lifting one
entirely.** **The development manager's is one step, five times per item, and
only with a justification** — described under
[a crossing the development manager takes himself](#a-crossing-the-development-manager-takes-himself).

```bash
yoyo triage override --budget "review round" --cap 8 \
  --by "mason" --reason "REBUILD: the rounds went on a base that had moved" yoyodyne-ifd.143
yoyo triage override --budget "re-run" --clear --by "mason" --reason "driven by hand until it lands" yoyodyne-ifd.143
```

`--budget` names the budget in the words a refusal uses — `review round`,
`repair grant`, `re-run`, or `merge re-arm` — and `--cap` raises it while
`--clear` lifts it entirely. `--by` and `--reason` are required, because an
override nobody is named for is the thing this record exists to replace; the
override is kept on the item's own triage record, and `yoyo status <beads-id>`
and every docket entry for the item report it beside the budgets it changed.

**It clears or raises and never lowers.** An override that would leave a budget no
larger than it already stands is refused and nothing is recorded, so an item's
overrides are a monotonic account of who gave it more room and why. Lowering a cap
is a judgement about the project's pace rather than a decision about one item, and
`review_rounds_cap` above is where that is made.

That holds after the configuration moves, too. The ceiling that applies to an item is
the larger of the configured cap and its override, not the override — so raising
`review_rounds_cap` from 4 to 10 over an item carrying an override to 8 gives that
item 10 like every other, rather than pinning it to the 8 somebody once gave it. An
override only ever adds room.

**An unbounded raise is yours and nobody else's.** No role can produce one: a
crossing recorded by the development manager raises one budget just far enough
for the decision it was refused and can never clear one, and the actions that carry decisions out read overrides
rather than write them. It is a terminal command for the reason `yoyo release` is
one — the switch that answers an escalation has to work with no conversation
open.

**Nothing crosses a cap except a recorded crossing, and the refusal names both
kinds.** An override recorded anywhere else — in the work item's notes, in the
escalation, in the conversation that raised it — crosses nothing, because no
guard reads prose. That is not a hypothetical misreading: a refusal that said
only "the operator can record an override against the item" was twice answered in
the item's notes, exactly as those words directed, and the resubmitted decision
came back with the identical message. The development manager's refusal now
prints the crossing that is his own and the command above that is yours, each
with the budget that refused, the item, and the ceiling that would permit the
decision already in it.

**A decision two spent budgets refuse is refused by both at once.** A repair
grant and a re-run each stand behind two budgets — their own and the rounds — and
a refusal that named only the first was true and incomplete: the operator crossed
the budget it named, the same decision was asked for again, and the second budget
refused it in turn. On 2026-09-05 that cost two override ceremonies two minutes
apart on each of two items, four recorded overrides for two decisions. The
refusal now names every budget that refused, what each has spent, and the
override command for each, and says that both are needed:

```text
repair grant is refused for yoyodyne-ifd.272: 1 of 1 permitted repair grant(s)
are spent, and 4 of 4 permitted review round(s) are spent. What permits it is a
repair grant cap of 2 and a review round cap of 5
```

**It carries nothing out.** Recording an override changes what the guards will
permit and nothing else. The development manager then records the decision the
escalation was about, which spends the item's budget exactly as it always did, and
the next scheduling pass carries that decision out — or `yoyo triage rerun` or
`yoyo triage repair` fires it now — under every condition either already asks:
the intake hold, the stoppage being over, the item being one a run may start on,
a free developer slot. Crossing a cap and spending it are two decisions and stay
two.

**These budgets are per machine unless team mode is on.** With team mode off,
the count on one machine is the whole count. With team mode on, every spend is a
record in the shared records reference, the count a spend is held to is the
count across every factory, only the factory holding the item's claim spends, and
a spend that cannot be pushed to the shared remote is not made and is not charged.
So a cap of one is a cap of one for the team, and a factory that takes over an
item starts from what the earlier one spent. Each factory still applies its own
configured caps to that shared count. See
[`docs/guides/team-mode/team-mode-scope.md`](guides/team-mode/team-mode-scope.md#a-recorded-gap-per-item-budgets-are-per-machine)
and section 8 of
[the design for working alongside other contributors](designs/working-alongside-other-contributors.md#8-each-items-budgets-across-machines).

#### A crossing the development manager takes himself

**The development manager may cross a cap that refused him, far enough for the
one decision it refused, five times per item, and only with the reason
recorded.** Every override recorded in
the week to 2026-09-06 was granted, most of them within minutes of the escalation
that asked for it, under the operator's own standing direction — so the operator
step was latency rather than judgement. What replaced it keeps the judgement and
removes the wait: he crosses the cap, and the operator reads about it.

He records it as a triage decision like any other, naming the budget the refusal
named:

```json
{"action":"triage","id":"yoyodyne-ifd.143","run":"run-…","decision":"cross","budget":"review round","reason":"the change was right and the ground moved under it"}
```

**Three things bound it, and they are what the operator delegated it on.**

- **Exactly the ceiling the refusal named.** The crossing raises that one budget
  to one more than the item has spent against it, which is the figure the refusal
  already quotes as permitting the decision. It is measured from the spend rather
  than from the ceiling, and the two differ on every item that is past its cap
  rather than level with it — rounds are counted whatever a cap says, so the "6
  spent … at or past the cap of 4" above is an ordinary state, and a crossing that
  stepped from the ceiling would move it to 5, meet the same refusal, and cost him
  another crossing and you another message for every round of the gap. The
  merge re-arm is bounded per publication, and a crossing names no publication:
  it steps from the most any publication of the item has had — which is the one
  that refused, whenever any did — and the ceiling it raises is the one every
  publication of the item is held to. An
  unbounded raise, a cleared budget, and any ceiling beyond the one that permits
  the decision are operator acts and are refused to him.
- **Five per item.** A sixth crossing of the same item is refused, naming the
  Lead Product Manager as the one who decides past it: the development manager
  escalates the item to her. The crossings are counted across every budget
  together: what is bounded is how often he may decide the item deserves more
  room.
- **Five more from the Lead Product Manager, and never past ten.** Past the
  development manager's five, whether the item is worth more spending is the
  Lead Product Manager's judgment. She grants a raise from her own conversation
  with the `grant` action, naming the item, the cap, and her reason; each grant
  is the same size as one of his crossings, and she may grant five for one item.
  The harness carries a grant out as she records it, with nobody typing
  anything, and tells you afterwards in the channel. Each grant records what the
  item's runs have cost so far, priced from the same run records `yoyo cost`
  reads, on the item's triage record and its note, and the message you get
  states that cost; a grant whose item's cost cannot be read is refused and
  nothing is recorded. A grant is refused while the development manager still
  has crossings of his own, and any raise by either
  role is refused once the item has ten in all, saying that ten is the limit no
  role may pass: the item is then rewritten or split, or closed. Your own
  `yoyo triage override` is not counted against either bound.
- **A justification, always.** A crossing carrying no reason is refused outright.
  The reason is recorded on the item beside the cap and the crossing number, and
  it is reported to the operator in the channel at the moment of the crossing.

**The channel message is the veto.** A crossing applies from the moment it is
recorded, so nothing waits for the operator's answer — what keeps their say is
that they are told at once, at `warning` severity, with the item, the cap, which
crossing of the five it was, and the reason. Disagreeing means undoing the work it
bought, not withholding permission. A crossing that reached nobody would be the
delegation without the condition it was granted under.

`yoyo status <beads-id>` lists each recorded crossing and grant beside the
operator's own overrides, and says how many of the item's five are spent; a
grant is labelled `raise granted by the Lead Product Manager`, with a line under
it saying how many of her five are spent:

```text
  cap crossed on delegated authority: raised the review round cap to 5, crossed by the development manager on delegated authority at 2026-09-06T09:00:00Z: the change was right and the ground moved under it
  1 of 5 cap crossing(s) the development manager may take herself are recorded; past those the Lead Product Manager may grant 5 more, and no role raises the item past 10 in all
```

**It carries nothing out and buys nothing.** A crossing spends none of the
budgets: it moves one cap, and the decision it makes recordable is still a
decision he records afterwards, refused by everything it was always refused by.

## [Merge and removal semantics](guides/configuration/setup.md#merge-and-removal-semantics)

How the layers of a configuration combine, and what refuses a configuration when
it loads, are in
[the setup guide](guides/configuration/setup.md#merge-and-removal-semantics).
These two headings stay here because documents written before that guide moved
link to them.

### [What fails closed](guides/configuration/setup.md#what-fails-closed)

The list of what refuses a configuration when it loads is
[in the setup guide](guides/configuration/setup.md#what-fails-closed).


## [Provider accounts](guides/configuration/agents.md#provider-accounts)

Provider accounts, and pooling work across several of them, are configured as
[the agents configuration guide](guides/configuration/agents.md#provider-accounts)
says. This heading stays here because every `.yoyodyne/config.yaml` that
`yoyo init` wrote before that guide moved points readers at it.

## Reporting to Slack

`yoyo slack` reports what the harness is doing into a Slack channel: one thread
per work item, one message per milestone, and every report an agent filed at the
severity it was filed under. The project says where to report and what each
speaker looks like; nothing else about reporting is configurable here.

```yaml
slack:
  enabled: true
  channel: C0123456789   # a channel id, or a #name
```

The whole block is optional, and a project that omits it reports nothing — which
is every project until it opts in. `channel` takes a channel id or a name;
an id is worth preferring because renaming the channel does not break it.

**`yoyo init` writes it commented out**, together with the
[`operators`](guides/configuration/agents.md#operators) example beside it, so the generated file shows the
shape and says the capability exists rather than leaving both to be found in
[`docs/guides/slack/slack-setup.md`](guides/slack/slack-setup.md). Deleting the leading `# ` from each
line is the whole of turning it on; `yoyo setup` does the same edit for you, and
replaces the commented example rather than writing a second block under it.

### Avatars

Each speaker posts under its own name and picture, and the picture is the
project's to choose:

```yaml
slack:
  enabled: true
  channel: C0123456789
  avatars:
    harness: ":gear:"
    developer: ":ship-it:"                              # a custom emoji works
    reviewer: https://example.com/faces/reviewer.png
```

Keys are roles — `product-manager`, `architect`, `development-manager`,
`developer`, `reviewer`, `program-manager` — or `harness` for what no persona did. A value is
either an **emoji shortcode**, including a custom emoji this workspace added
itself, or the **https URL of an image** Slack fetches. Both shapes need the
`chat:write.customize` scope the [app manifest](slack/manifest.yaml) already
declares, so neither costs a reinstall.

The mapping is optional and so is every entry in it. A speaker with no entry
keeps the avatar the harness ships, so naming one persona's picture does not
blank the rest. An avatar that is neither shape is refused when the
configuration loads, whether or not reporting is switched on — Slack accepts an
unknown shortcode or an unreachable image without complaint and quietly shows
the app's own icon, so nothing downstream would ever say so.

Entries **merge across layers** rather than replacing each other, the way agents
do: a project that extends a bundle and changes the developer's picture keeps
every other one it inherited.

**Only the picture is configurable.** The name a message appears under, and
whose account it is, are not here and are not meant to be — who speaks is a
claim about who did the work, and a project that could rewrite it could
attribute a promotion to a developer. The avatar carries none of that:
everything it distinguishes is already distinguished by the name beside it and
the voice below it, so a reader whose client renders no picture loses nothing.

**Every name says which product it speaks for**, from
[`product.id`](guides/configuration/setup.md#layout): `Development Manager (yoyodyne)`,
`Yoyodyne (yoyodyne)`, and a project that configured a second agent for a role
reads `Developer (opus) (yoyodyne)` — the product is last on every name, in the
same shape, for every speaker including the harness. It is applied by the voice
layer from the id the configuration already carries, never authored per message
and not configurable beside the avatars, because it is a fact about which
harness is talking rather than a claim about who did the work. An operator with
two products in development is running two harnesses, and where both are read in
one channel this is the only thing a message carries that tells them apart.

**Who may steer the harness from a thread is not configured here.** The
allow-list is derived from [`operators`](guides/configuration/agents.md#operators): the humans granted
`direct-work` who have bound a `slack_member_id`, and nobody else. It is a
derivation rather than a second list because a list maintained beside those
grants is a list that disagrees with them — silently, and about authority. A
human granted `direct-work` who has bound no member id simply is not on it: they
hold the authority, and Slack is not a boundary they can reach it through.

An instruction from somebody on that list is recorded as a directive against the
item whose thread it was said in, and reaches the work exactly as one typed at a
terminal does; a question from them is answered by the Lead Product Manager in the
same thread and recorded as nothing. The same list is who the sink asks, each in
a direct message, when the line has stopped over ready work, and whose reply in
that thread is recorded as the decision — see
[deciding a stopped line from a direct message](guides/slack/slack-steering.md#deciding-a-stopped-line-from-a-direct-message). A reply from a human this mapping names who is not on it is
answered in the thread saying it was not acted on, naming the grant they are
missing — visibly, because a channel that silently ignores some people looks
broken rather than closed. What a reply may say is in
[`docs/guides/slack/slack-steering.md`](guides/slack/slack-steering.md#steering-the-work-from-a-thread).

**Somebody the mapping does not name at all gets a different answer**, and gets
it once: *I don't know you. Please reach out to … if you need something*, with
the humans this mapping names filling in the gap — by the names it files them
under, rather than as Slack mentions, so telling one stranger who to ask does not
notify everybody. It is said at most once per thread — in a thread this sink
opened, or under the message that @-mentioned the app — and everything the same
person says after it in that thread is written to the sink's log and answered
with nothing, so an unknown user cannot make the app talk by repeating
themselves. A project whose mapping names nobody has drawn no boundary and has
nobody to name as a contact, so it says this to nobody.

An earlier shape put this list under `slack` as `slack.operators`. It is gone,
and a file that still carries it is refused when the configuration loads, with a
message naming the entry to write instead.

**The credentials are not here and must never be.** The sink reads
`SLACK_BOT_TOKEN` and `SLACK_APP_TOKEN` from its own process environment and
from nowhere else: never from this file, never from a work item, never from a
prompt. That is what keeps the boundary structural rather than behavioral — one
separate process posts, and the harness builds every run's environment from an
allowlist rather than handing down its own, so no run process, and therefore no
agent's subprocess tree, has a Slack token in its environment at all, even on a
machine where the pair is exported in a shell profile. The Git commands the
harness runs itself are held to the same rule, and for a reason of their own —
a Git hook is a program the repository supplies and the harness executes; see
[the environment the harness's own Git and forge commands run
in](guides/configuration/runs.md#the-environment-the-harnesss-own-git-and-forge-commands-run-in). What such an export does
still cost is the harness's own process and the sink: they are read from a
store only the sink's own launch looks at, under names that carry the product —
`yoyo-slack-bot.<product id>` and `yoyo-slack-app.<product id>`. The product is
in the name because a machine running more than one harness has more than one
pair, and a sink launched from a shell holding the wrong one connects,
authenticates, and posts this project's work into another project's channel.
`yoyo doctor` asks whether this project's pair is stored, and whether the sink
that is running was launched with it; [`docs/guides/slack/slack-setup.md`](guides/slack/slack-setup.md#5-store-the-two-tokens-under-this-projects-names)
has the launcher.

Reporting is an observation and never a gate: a workspace that is down, slow, or
misconfigured changes nothing about any run. [`docs/guides/slack/slack-setup.md`](guides/slack/slack-setup.md)
takes a workspace from nothing to live reporting, and the app manifest it asks
for is checked in beside it.

## Recurring tasks

Everything else the harness starts is reactive: an item is admitted, a run stops,
somebody asks. A recurring task is the other shape — a role woken every so often
to look at its own domain and deal with what it finds — and it is configuration
because what runs and how often is a project's judgement rather than a release's:

```yaml
recurring_tasks:
  development-manager-sweep:
    role: development-manager
    every: 1h
    enabled: true
    max_turns: 4
    prompt: |
      Sweep for unresolved issues: stoppages nobody has decided, claims on work
      nothing is running, deliveries that have stopped moving. Fix what your
      authority allows, ask the architect where a ruling is needed, and file
      root-cause work with the Lead Product Manager for every fix you make.
```

**Configuration decides which role is woken, when, and on which model, and
nothing else.** There is
no key here for a capability, a tool, an account, or an authority of any kind,
and the absence is deliberate rather than an omission to be filled in later: a
role woken on a cadence holds exactly what its role already holds, resolved from
the harness's own registry the same way it is resolved for a conversation you
open by hand. A scheduled turn also reads the role's own persona, so the
personality that answers is the one the project configured and not a second
version of it. The loader is strict about keys, so a `capabilities:` or `tools:`
written under a task fails the configuration rather than being ignored.

A development manager's task is handed one thing no prompt has to ask for: the
[triage docket](guides/conversation/the-other-agents.md#roles-asking-each-other-things) as it stands,
built for each firing and put in the message that wakes her, ahead of the
prompt. A pass resumes her conversation rather than opening it, so the docket
that conversation opened with is not what is waiting on her now.

A Lead Product Manager's task is handed the work closed since that task's last
completed pass, with what landed for each and the audits program manager
instances made of their own lanes, on its first turn, for the audit of closed
work against the standing goals that `yoyo init`'s commented
`product-manager-sweep` example asks for as its third job.
[The operations guide](operations.md#reading-what-the-recurring-tasks-found)
says what the pass is handed and how a violation is corrected.

Every recurring task turn also receives the live work assigned to that role's
conversation, with each item's priority shown. The harness lists it in backlog
order: highest priority first (P0 before P1), then within each priority the
items the Lead Product Manager placed first, then oldest admitted, using the
same order as a developer pull. Parked and finished items
are excluded. This list is read again for each turn, so an architect's pass
receives a newer P0 design before an older P2 without relying on the prompt to
reorder an old briefing. The role reads each item in full before deciding.
Reports and proposed amendments keep their own ordering, described below.

`yoyo init` includes a commented `architect-pass` example at `every: 1h`, whose
prompt says to take work by priority first, then age within each priority. A
project chooses its own cadence; this repository uses `45m` to keep passes
closer together after the operator observed more cached opening input below
an hour. That observation is a reason for the setting, not a provider guarantee.

The architect is also woken without any recurring task, by the `needs-design`
label. In a project with an agent in the architect's role, a work item
carrying the label that she has not yet been woken for wakes her conversation
at the next pull, with the item named; an item labelled twice wakes her once,
and one that loses the label and gets it again later wakes her again. The
label is read from the tracker as it stands, so it wakes her whichever path
added it: a conversation's label action, an item created with it, or a
developer's raise. If any item still carries the label a day after her last
such pass, she is woken once more with all of them listed, which catches a wake
that was lost; while no item carries it, nothing is taken. While a turn is
going in her conversation, the wake waits for it rather than being refused.
The wake lists the labelled items in the backlog's order, each with its
position and how many ready items stand ahead of it, and asks her to take them
nearest the head first. An item with fewer ready items ahead of it than twice
`execution.max_concurrent_developers` is marked next to be picked, and wakes
her again even if she was woken for it when it was labelled; it does so once
for each time it comes that near the head. The backlog is read only on a pull
where the wake could be taken; where it cannot be read, the items are listed by
when they were labelled and none is marked. No item without the label is held
or delayed by any of this (docs/designs/design-document-upkeep.md, section 6).
These passes are recorded under `architect-needs-design`, which `yoyo sweeps
--task architect-needs-design` reads, and a recurring task may not take that
name. The wake has no key of its own, so nothing here is needed to turn it on,
and an `architect-pass` is not needed to catch labelled work.

The Lead Product Manager's recurring task also carries the daily review of
unmet goals (docs/designs/unmet-goal-review.md). At the first pull from 09:00
on this machine's clock, whether or not any developer is idle, the harness
reads every goal in force and the work items serving it, and records a
fingerprint for each goal: its wording, the open items and those closed in the
last seven days that serve it with their status and priority, and the
architect's entry for it. A goal whose fingerprint matches the one recorded by
the last review that went through it and finished is one line, "unchanged
since" with that review's time, and costs no provider call. Where any goal
changed, her task fires out of its cadence with those goals listed, each with
up to eight unfinished items serving it in priority order and a count of the
rest, fewer where the whole review would pass 24 KiB. The items carrying the
`raised-by-operator` label are listed apart, up to twenty with a count of the
rest. That pass takes the place of
her next ordinary pass rather than beside it. Where none changed, nobody is
woken and the review is still recorded, as the unchanged goals and the raised
items. Each review is recorded under the state root, in
`product-manager/goal-reviews.json`, which is what the next one reads. A
project whose Lead Product Manager has no recurring task runs no daily review.
The review has no key of its own.

| Key | What it says |
| --- | --- |
| `role` | which role is woken. It must be a role this project configures an agent for; a task naming a role nobody fills is refused rather than discovered as silence. |
| `every` | the cadence, measured from the last firing rather than against a wall-clock grid. The shortest accepted is `5m`, which is what keeps `1m` written where `1h` was meant from becoming sixty times the spend. |
| `enabled` | the switch. It is explicit so a task can be turned off for a week without deleting its prompt and cadence. |
| `prompt` | what the role is told. It is the task, not a personality. |
| `max_turns` | how many work turns one firing may take, defaulting to 3 and capped at 10. Three turns are outside this bound: one request for a missing closing report, one request to correct a closing report the harness refused, and one turn sending the pass back to decide or ask about an item its passes keep leaving ([operations](operations.md#where-the-harness-stands-the-four-lines)). |
| `model` | the model this task's turns ask for. Optional: leave it out and the turns ask for the role's own configured `model`, which is what every task did before the key existed. See [a task's own model](#a-tasks-own-model). |
| `skip_when_unchanged` | whether a scheduled firing is skipped when nothing its role would be handed has changed since the task's last completed pass. Optional, and on when left out. See [skipping a pass with nothing new](#skipping-a-pass-with-nothing-new). |
| `full_pass_every` | the longest the role goes without a full pass while passes with nothing new are skipped. Optional, defaulting to `4h`; anything under `1h` or over `12h` is refused when the configuration loads. |

### Skipping a pass with nothing new

Before the harness starts a scheduled firing, it checks, without asking any
AI provider, whether anything the pass would be handed has changed since the
task's last completed pass. It looks at:

- the target branch, for a change landed on it;
- the work items the role's conversation carries, is assigned, or, for a
  program manager, that carry its lane's label;
- the unhandled reports addressed to the role (for the Lead Product Manager,
  every unhandled report) and the undecided changes proposed to its documents;
- what is waiting in the role's conversation to be told, which is where a
  question from another role, a message from you, or a document handed back
  arrives;
- the role's documents sent to land, and how each run carrying one stands;
- the follow-ups the role owns whose deadline has passed;
- for the architect and the Lead Product Manager, the unpublished documents
  that overlap an open work item and are not yet answered;
- for the development manager, her list of stopped runs; and for her and the
  program manager whose lane is `factory-flow`, the factory's health problems;
- for a program manager, the events in its lane since its last pass.

Where none of these has changed, the pass is not started. `yoyo sweeps` shows
it as `SKIPPED`, with the completed pass nothing changed since and when the next
full pass is owed; it costs nothing and counts as that window's firing, so the
schedule runs on from it. Anything the check cannot read counts as a change, and
so does a task with no completed pass yet. Every role still has a full pass at
least every `full_pass_every`, whatever the check finds, so a change it does not
look at waits no longer than that. For the development manager and the
`factory-flow` program manager, a health problem still present an hour or more
after the last completed pass counts as a change too, so an idle slot with ready
work or a run left waiting is looked at within the hour even though the problem
has not changed.

What the check reads is fixed in the harness for each role and is not
configurable: a list a project could edit could hide a change from the role that
has to act on it. Passes started by anything other than the schedule (a program
manager's events, the intake brake's summons, a request for a pass, a critical
report) are never skipped. A program manager instance takes the same two keys
under its `triggers` block, applied to its scheduled pass:

```yaml
agents:
  flow-pm:
    role: program-manager
    lane: factory-flow
    triggers:
      every: 1h
      on: [stoppages]
      full_pass_every: 2h
```

### A task's own model

**Model spend follows the work rather than the role.** A routine pass over a
domain and a decision about one stoppage are both the development manager's
turns, in the same conversation, and only the decision needs the role's model.
A task that names a `model` has its turns ask for that one, and every turn the
task does not cover — a message you send, a docket decision, a directive, a
summons delivered some other way — asks for the role's own model as before:

```yaml
recurring_tasks:
  development-manager-sweep:
    role: development-manager
    every: 1h
    enabled: true
    max_turns: 4
    model: sonnet
    prompt: |
      ...
  report-triage:
    role: product-manager
    every: 12h
    enabled: true
    model: sonnet
    prompt: |
      ...
```

It is the operator's direction of 2026-09-19, off the same seven-day reading as
[the developer mapping](guides/configuration/runs.md#a-developer-model-chosen-by-the-items-label): the
management roles on their own model were $317 of $1,431, and most of it was
routine sweep passes. The lines are the operator's to paste into the project's
own configuration by hand, because `.yoyodyne/` is a
[protected path](guides/configuration/artifacts.md#protected-paths-in-a-developers-change) no run may write; a
task whose block does not carry the key runs on the role's model.

**It selects a model for the task's turns and nothing more.** The turn is taken
in the role's own conversation, under the account that role's agent names,
holding the authority the role holds and reading the persona it reads — so
configuration still selects and never widens what a role may do. The
[account pool](guides/configuration/agents.md#pooling-work-across-several-accounts) and the
[failover rules](guides/configuration/recovery.md#serving-a-turn-from-a-permitted-alternate-model) apply
unchanged: a pass whose model has no capacity is served by the agent's
alternate where it has enabled one. Two things follow from the model being
another one. A [pinned version](guides/configuration/recovery.md#pinning-an-agent-to-a-model-version) is a
version of the agent's own family, so a task naming another model carries no
pin — and a task naming the agent's own model keeps it. And an alternate that
*is* the task's model, on the agent's own provider, is dropped for that pass,
because failing over to the endpoint whose window just closed is a second
refusal rather than an alternate.

**The model is validated exactly as an agent's is**, and refused when the
configuration loads with the same reason: a selector longer than the bound, one
with whitespace in it, and one that begins with `-`. Leaving the key out, or
writing it empty, is not a refusal; it is the role's model.

**Every pass records the model it ran on**, beside its turns and its cost, as a
run's record names its developer's model. It is the model that served — the
task's own, the role's where the task names none, or the alternate where a
failover answered — and [`yoyo sweeps`](operations.md#reading-what-the-recurring-tasks-found)
prints it on each pass's header. [`yoyo status --spend`](operations.md#following-a-run-a-conversation-or-a-branch-review)
reads the same records and adds a table under its totals: each task's passes,
turns, and cost, by the model they ran on. It is a split of the conversations
figure above it rather than an addition to it, since a pass is conversation
turns. A pass recorded before passes named their model is shown as
`(not recorded)`.

**A firing costs what conversation turns cost.** The cadence is therefore the
spending decision: `every: 1h` is a turn an hour for as long as a `yoyo work
--watch` session is running.

**Each turn of a pass starts a provider session of its own.** It does not resume
the conversation's session. It starts from the role's instructions, its
memories, the product briefing with the product intent whole and the other
documents left out to be read on demand, what the previous recurring turn said,
and the pass's message, bounded to a third of the provider's context window. The
conversation's own session is put back for the turns the operator opens. See
[what a recurring turn starts from](guides/conversation/how-fresh-the-picture-is.md#how-fresh-the-conversations-picture-is-and-how-to-refresh-it).

**Firings of different roles do not wait on one another, and none holds the
pull.** A pull claims the firings that are due and takes their turns beside
itself, each in its role's own conversation — a program manager instance's in
the instance's own — so the queue is read and started from, stopped work is
delivered, and other roles are woken while a pass is still taking its turns. A
multi-turn pass holds its own role's conversation and nothing else: a second
task of the same role waits for it, because a conversation takes one turn at a
time, and a stopped run's delivery to the development manager waits while her
pass is in flight. At most four firings are in flight at once, a bound that is
the harness's and not configured. Where it is reached, the firing that has
waited longest since it fell due goes next, whatever kind it is; a [critical
report's delivery](#working-the-report-pile-on-a-cadence) waits by when the
oldest report it carries was filed, so it never takes a firing from another
role that fell due before it. [`yoyo sweeps`](operations.md#reading-what-the-recurring-tasks-found)
says how long each pass waited after it fell due. Before 2026-09-30 a pull made
one firing, tasks first, and took its turns inside the pull: on 2026-09-29 the
Lead Product Manager's several-turn sweep kept the development manager's sweep
and a program manager's pass unfired for more than an hour, four times, and the
critical reports of those misses woke her into the one firing they were waiting
for; on 2026-09-30 one pass that spanned a machine sleep held every pull for
three and a half hours.

**What bounds that spend is the session's own
[`--budget`](guides/configuration/runs.md#watching-instead-of-draining)**, which counts a firing's turns
exactly as it counts a run it started or a stopped run it delivered — so a
session given a budget stops on it rather than sweeping past it, and a session
given none is bounded by the cadence and nothing else.

**`yoyo pause` is the switch that stops firings**, exactly as it stops runs and
conversation turns. The pause is read at the start of a pass, before anything is
claimed, so a task a held pause was in place for keeps its cadence and fires once
the pause lifts. One narrow case costs a cadence rather than keeping it: a pause
placed in the moment between a task's claim and its turn arrives after the claim
has already moved the clock, so that firing is recorded as one the role could not
be reached for and the task waits for its next cadence rather than firing when
the pause lifts. It costs one pass of one task, and only for a pause that lands
inside that window. **Holding intake does not stop them.**
The hold stops the harness choosing work, and a firing chooses none: it is read
before the hold on every pull, so a task fires under a held intake exactly as it
does under a clear one. That is deliberate — a held queue is often waiting on
exactly the kind of look a sweep takes — but it is the opposite of what an
operator reaching for the hold to stop spending expects, so it is worth saying
plainly: to stop paying for a cadence, pause rather than hold.

**A heavy pass iterates rather than truncating.** A role that has more to do than
one turn holds says so in its account, and the harness gives it another turn up
to `max_turns`. The one work turn past that bound is the turn that sends a pass
back when it ends having left an item it was told to decide or ask about,
because its passes have left that item twice in a row with nothing outside the
role holding it. A pass that still had more to do when the bound ran out is
recorded as partial, so a truncated pass and a finished one are never the same
short report.

**A missing closing report is requested once on the same pass.** The request
quotes the report's shape and asks for the block alone, without repeating any
action. Every turn after a pass's first is told again what its report must
hold. If a later turn still gives none and an earlier turn of the same pass gave
a valid one, the pass keeps the earlier turns' account, marked as having more to
do and recorded as partial rather than failed; only that turn's findings are
left unrecorded. A later turn, or its request for the report, that fails at the
provider or is cut off keeps the earlier account the same way. If no turn gave a valid report, the pass fails with its
findings unrecorded. Either way earlier writes and every reply's cost stand.
This extra request spends no work-item budget and does not consume a work turn
under `max_turns`. A report the harness refuses for its shape, such as a
decision under `settled` with no assumptions, is handed back once a pass with
the reason it was refused, and the corrected report is recorded; one still
refused fails the pass with both reasons on its record. That request is outside
`max_turns` too. After consecutive passes still omit the report on some turn,
whether they failed or kept an earlier account, the next opens a fresh
conversation with the role's memory and briefing. This bound covers all recurring roles,
including program manager instances:

```yaml
execution:
  missing_reports_before_fresh_conversation: 3  # the default; zero also uses three
```

The value must be nonnegative. A recovered report resets the count, as does
replacing the conversation. The pass record and `yoyo sweeps` name the old and
new conversations and why the replacement happened. Existing conversations and
their events remain durable. See
[reading the passes](operations.md#reading-what-the-recurring-tasks-found).

The development manager's continuation turns also carry the next slice of her
live docket, through the same listing as the first turn. Entries already
delivered on that pass are not repeated, and decisions and closed work are read
again before each slice. The harness continues while live entries remain
undelivered, even if a turn's account says complete. A stoppage she decided to
wait on, while its wait still stands, is listed where there is room but never
counts as undelivered, so a docket whose remaining entries are all standing
waits does not keep the pass going; once a wait runs out the stoppage counts
again. A reply without an account
must recover it through the one block-only request; otherwise the pass goes no
further. It keeps the account an earlier turn gave, recorded as partial, or
fails where no turn gave one. If the turn bound or a provider refusal ends the pass first, its
record counts the entries never delivered and names the oldest; the next pass
puts them ahead of entries already shown.

**A reply with more than one account keeps the last.** The contract is one
sweep block per reply, and a role that answers with two — a `more` and then a
`complete`, which is the shape the slip takes — has slipped rather than failed.
The last block is recorded as the pass's account, and the record notes beside
it that more than one was sent, rather than the pass being thrown away over
the shape of its reply after its decisions were taken. Everything else the
reply asked for is carried out as usual, and the role is told at the start of
its next turn that it wrote more than one, so it writes one next time. A sweep
block that cannot be read is still refused wherever it sits, and a reply with
one block is recorded exactly as before. Any other block the harness cannot
read is refused on its own and named on the pass's record beside what the pass
decided ([one bad block loses only itself](guides/conversation/the-conversation.md#one-bad-block-loses-only-itself)).

**A firing that failed waits for its next cadence.** It is not retried at once:
the next pass looks at everything this one would have, and retrying immediately
would spend turns against whatever was already failing. What stopped it is
recorded against the task, so a schedule that is running and producing nothing is
something you can find.

**A run in flight does not hold the cadence.** A watching session waiting on a
run of its own goes back round to the schedule when the next task falls due,
fires it, and returns to waiting. Before this, the wait ended only when the run
did: on 2026-09-13 one run took twenty hours and the development manager's hourly
task fired nothing in all of them. A session waiting out a redeploy goes on
firing its tasks on their cadence for as long as it still hosts a run, because
the [drain](guides/configuration/runs.md#watching-instead-of-draining) is about the runs it hosts and not
about the schedule. Once it hosts none it starts no new pass — the session that
comes back takes it at its first pull, since the cadence is claimed durably —
and it waits for a pass still taking its turns before it restarts, until the
drain bound: a session restarting past the bound stops every pass still taking
its turns, and none is recorded as failed. One that an earlier turn gave its
account keeps it as partial, one with no account yet is recorded as a missed
pass, and either way the task is due again at once, so the session that comes
back tries the pass again at its first pull.

**A task that goes a whole interval unfired is recorded as missed, with what
kept it.** A task is missed once it is a whole interval past the time it fell
due. Anything shorter is the ordinary shape of a cadence: a task waits while
its role's conversation is taking another pass's turns, or while every firing a
session takes at once is in flight. A miss is found at the
first pull that reaches the schedule afterwards. A gap is recorded once, even across a restart:
a session finding a gap already in the sweep log records and reports nothing.
`yoyo sweeps` shows it as a pass that took no turn, spanning the gap, and its
problem names the cause. Each cause is also reported differently:

- **The harness held its own cadence.** The schedule could not be fired, the
  harness could not be read, or the task was kept behind another firing — its
  conversation taking another pass's turns, named, or every firing a session
  takes at once in flight, named. This is filed as the
  harness's own report at `critical`, which puts it in front of the operator.
- **The firing was turned away before it reached the role.** The provider had
  no capacity, the provider was answering nobody, or the role's conversation was
  held by another process. The miss quotes the refusal, including the reset the
  provider named. Where the session's own reading of the provider says more, such
  as the usage window and when it resets, that is added. This is reported at
  `warning`, since the provider's wait already has a notice of its own. In
  practice a refused firing is itself recorded as the pass for that cadence,
  so this cause names a miss only where the cadence was held without moving.
- **No session was running** when the task fell due. This is reported at
  `warning`, since whoever stopped the harness knows. If this session did open
  late but then found the task held by one of the causes above, that cause is
  what gets named. With supervisor history available, a session opening after
  the due time alone does not prove that no earlier session was running.
- **The operator's pause** is recorded and reported to nobody.
- **Nothing recorded.** No cause was found at or after the time the task fell
  due, for example because the session spent the interval somewhere other than
  its schedule. The miss then says the session recorded nothing that kept the
  task, and is reported at `critical`. It never names a hold from before the task
  fell due, because that describes the pass before the gap and not its cause. A
  task's own firing is never named as what kept it.

When supervisor observations are available, a miss names the machine's sleep
from OS power history, an observed interval with the scheduler down, or the
recurring pass it waited behind. More than one may apply to the same gap. Sleep
and observed downtime are warnings; waiting behind another pass is reported at
critical severity. Current scheduler holds, including refusals and capacity
resets, remain named alongside these observations, with the hold's severity
retained unless an observed wait behind another pass makes it critical; an
operator's pause remains quiet. Unavailable history and gaps between supervisor
looks are described separately as incomplete evidence, never as established
causes. An unfinished pass whose ending is missing is identified as uncertain
rather than treated as proof that it held the whole gap. The last
pass's failure is not the cause of a later miss. A stopped provider response
also carries the observations available during that response; absence of sleep
evidence does not turn a transport failure into a claim about the machine.
These observations remain in the run's event log even if a later attempt
recovers and completes the run.

The harness records the interval it adopts and when it first reads a changed
one. A new cadence owes nothing before that observation: its due time is the
later of the last firing plus the new interval and the observation time.
Reading the same interval after a restart retains that time. A missed-pass
account gives the age of the last actual firing separately from time overdue
under this effective schedule. Older records with no adoption evidence say
that earlier timing is unavailable and measure lateness only from the first
observation; the age of an old firing cannot establish missed obligations under
the current interval. This applies to shortening and lengthening intervals and
to program manager instances' schedule triggers. Event triggers keep their own
settling and minimum-interval rules.

The cadence is not moved by a miss. The task is still due, and fires on its own at
the first pull that reaches it once the cause clears.

**A program manager instance's passes are covered by the same detection**,
keyed by the instance and the trigger that owed the pass. Its `triggers.every`
is missed exactly as a task's interval is; its `triggers.on` events are missed
once a wake past its cursor has stood takeable — its streams settled, and the
recurring minimum passed since its last pass — for half an hour with no pass
taken. The causes and their severities are the ones above. A pass that was
taken and cancelled before it completed is a missed pass too: one whose session
was stopped under its turn is recorded as one at once — tried again at once
where what stopped it was a restart into a new build — and one whose process
died carrying it, which records nothing, is recorded by the next pull that
considers the instance once the claim has stood five minutes with no ending and
no turn in flight on its conversation. See
[reading what the recurring tasks found](operations.md#reading-what-the-recurring-tasks-found).

**The intake brake summons a development manager's task out of its cadence.**
The first enabled task whose role is `development-manager` is the one the
[failure-storm brake](guides/configuration/runs.md#watching-instead-of-draining) fires the moment it trips,
whether or not the task is due: the same conversation, the same turn bound, the
same durable report, with the runs that blocked and the reason each blocked in
the message that wakes her ahead of the task's own prompt. It is a firing like
any other — it counts, it is charged to the session's `--budget`, and the
cadence runs on from it, so the hourly pass does not follow a summons a minute
later over the same ground — and `yoyo sweeps` shows it as summoned, naming
what tripped the brake. A project that schedules no such task gets no summons;
its brake is decided by the cooldown's probe rather than by her, and the hold
says so. The provider answering nobody refuses a summons exactly as it refuses
a scheduled firing, and the pause covers both. The summons is taken the way a
recurring pass is: beside the session's poll, which goes on pulling while she
answers, and holding her conversation so that no pass of hers is started into
it until the summons ends. While it is being taken the cooldown running out
starts no probe. A trip that finds a pass of hers, or any other turn this
session is taking, still in her conversation does not summon her into it — the
summons claims her task's firing before it asks her anything, so it would spend
that claim on a turn the conversation is held against — and summons her at the
first pull after that turn ends, provided the brake's hold still stands and has
not been escalated; a stopped run's delivery to her waits for her pass the same
way. A wake for a tracker block the harness refused is taken beside the poll
too, one at a time: a refusal in a conversation a pass or other turn of this
session is using waits for it to end and is woken for at the next pull after,
and one in a conversation another process is mid-turn with is refused before
anything is claimed and made at a later pass.

**A development manager's pass also reads the forge.** On every firing of a
task whose role is `development-manager`, and only that role's, the harness
itself lists the open pull requests of the repository the project publishes into
and adds a finding for each one the forge is holding open for nothing: a request
whose work item is closed, and a request whose head branch is already contained
in the branch it targets. Which work is closed is read from the tracker whole
rather than from the first page of its listing, so a request superseded long ago
is reported as such and not passed over as live because its item fell past a
page. The finding names the request, the work item, and which
of the two holds, and it is `left` rather than `fixed` — the harness closes
nothing, and neither does the role on its account; the request is there for
somebody to decide about. Each request is reported once, keyed on its number,
however many passes find it still open afterwards: the requests a pass reported
are recorded on its report, and the next pass reads them back before it looks.
The reading is taken beside the role's turns rather than by the role, so it
happens whether or not the role could be reached, and a forge that could not be
read is a problem on the record rather than a lost pass. The reading is taken
under exactly the setting the harness opens requests under:
[`approvals.publishing: automatic`](guides/configuration/publishing.md#publishing-without-automatic-integration), which is
the only value that pushes a branch or opens a pull request. Under `human`, the
other value, the harness opens no requests and reads no forge, so a request
somebody opened by hand in such a project is not noticed here.

**A pass of a role that owns documents is put the changes proposed to them.**
On every firing of a task whose role owns artifacts — the architect the designs,
specifications, and decision records; the Lead Product Manager the brief and
the goals — the harness reads the [proposed
amendments](guides/configuration/artifacts.md#proposing-a-change-to-a-document-you-do-not-own) nobody has
decided against that role's documents and puts them in the message that wakes
it, ahead of the task's own prompt: oldest first, at most ten a pass, and never
one the role already argued on an earlier pass while the operator has not
decided it, so the pass moves on to what has not been argued rather than
re-arguing the same ten every cadence. The wake says how many wait behind the
batch and how many already carry a recommendation. The role's account then
carries a `recommendations` entry for each — `approve`, `decline`, or `merge`
with another, with the reason — and that batch is on the durable report. A role
that owns no documents, or has nothing undecided against them, is told nothing
about any of this. See [working the amendment queue on a
cadence](#working-the-amendment-queue-on-a-cadence) for the task that exists for
it.

Every firing ends in a durable report, read with
[`yoyo sweeps`](operations.md#reading-what-the-recurring-tasks-found). The reports
outlive the session that produced them and are written once and never revised.

### Working the report pile on a cadence

The other standing loop worth configuring is the one that drains the
[collected reports](guides/reporting/what-agents-report.md#who-reads-them-and-what-became-of-each-one).
Every role files what it noticed into one pile, and the Lead Product Manager is the only
role that can record what became of any report; the architect and the
development manager record it only for reports addressed to that role by name.
Until something wakes the Lead Product Manager for that, the pile is worked only when you happen to open a conversation. Reports
arrive at twenty to forty-five a day in this project, which is more than that
reaches.

`yoyo init` writes this entry into the generated configuration, commented out and
beside the development manager's sweep, so a new project has it to uncomment
rather than to compose. **A project that has not uncommented it has no cadence
over the pile**,
and no part of the harness supplies one on its behalf — the schedule is where a
project says which roles are woken and how often, and a task nobody wrote is a
task that does not fire:

```yaml
recurring_tasks:
  report-triage:
    role: product-manager
    every: 1h
    enabled: true
    max_turns: 4
    prompt: |
      Work the collected reports. The unhandled ones are carried into this turn
      already, oldest first with anything critical ahead of them; decide about
      every one you are shown and record each decision with the "handle"
      action, whether that decision is work to admit, a proposal to make, a
      question to raise, or that it needs nothing. Check anything you would
      admit against the work already admitted first. Say in your pass's summary
      how many you decided and how many are still behind them, and keep the
      findings for what was worth more than a handling; a pass that has more of
      the pile to work than one turn holds says so and takes another.
```

Every decision is on the record twice, which is why the prompt does not ask for
one finding per report: the `handle` action writes what became of each report
beside the pile, and the pass's own account in `yoyo sweeps` is the summary of
the pass — bounded at twenty findings a turn, which a pass working forty reports
would otherwise spend on bookkeeping.

Nothing about that turn is special, which is the point: the same persona, the
same authority, and the same bounded delivery a conversation you open yourself
gets. What makes the loop converge is the delivery being a walk with a durable
position rather than a listing — see
[the walk](guides/reporting/what-agents-report.md#who-reads-them-and-what-became-of-each-one) — so each
firing takes the next slice of the pile instead of the same worst one. Whether
it is keeping up is answered by the count and the oldest undecided report's age
that every listing of the pile now leads with.

This task is also what a critical report is delivered through. The first
enabled task that wakes the product manager, in name order, is fired out of its
cadence on the pull after a critical is filed, with that report in the message
— a firing of her conversation alone, so it never holds up a pass of another
role that fell due before it; its passes are refused as complete while a critical they were shown stands
unhandled; and they name a program manager's warnings and notes left unhandled
through two passes as overdue. What each of those does is in
[the reporting guide](guides/reporting/what-agents-report.md#who-reads-them-and-what-became-of-each-one).
A project with no such task has none of the three.

### Working the amendment queue on a cadence

The third standing loop is the one that decides the [proposed
amendments](guides/configuration/artifacts.md#proposing-a-change-to-a-document-you-do-not-own). A developer that
finds a design wrong proposes the change and carries on; the proposal waits on
the architect's decision; and until something woke her for it, that happened
only when somebody opened her conversation. This
project stood at forty-four undecided proposals against the designs, the oldest
weeks old, before the pass existed.

`yoyo init` writes this entry into the generated configuration, commented out
and beside the two above, so a new project has it to uncomment rather than to
compose. **A project that has not uncommented it has no cadence over the
queue**, and no part of the harness supplies one on its behalf:

```yaml
recurring_tasks:
  architect-amendments:
    role: architect
    every: 6h
    enabled: true
    max_turns: 4
    prompt: |
      Work the changes other roles have proposed to your documents. The
      undecided ones are carried into this turn already, oldest first and at
      most ten a pass, and nothing else wakes you to decide them, so a queue
      nobody wakes you for is a queue nothing drains.
      Read the document each one names, and decide every one that is yours
      with the "amendment" action, approve or decline, with your reason. A
      change the wake says the operator decides is a change of fundamental
      intent: recommend approve, decline, or merge with another for it, with
      the reason, in the "recommendations" of your block. Deciding edits no
      document -- an approved change is then yours to make as a revision.
      Say in your summary how many you decided, how many you recommended to
      the operator, and how many wait behind them.
      When nothing is undecided, that is the report.
      Name every work item by what it is, with its identifier after it:
      "retiring the maintenance job (434.9)", never "434.9" on its own. An
      identifier alone is a defect -- nobody reading later knows the item.
```

What the pass produces is the architect's decisions on her own documents, and
recommendations on anything you decide. The harness puts the undecided
proposals in the wake, oldest first and at most ten a pass, and the batch closes
at the first proposal that would take the wake past its size bound. A proposal
she decides is put to her on every pass until she has decided it, whatever an
earlier pass said about it; one you decide that she already argued on an
earlier pass is not put again while it waits on you. Each decision she makes is
recorded on the proposal with the `amendment` action and said to you afterwards;
the firing's report in `yoyo sweeps` lists what she recommended.

**What she recommends to you reaches you once, as one decision list.** Each pass
that argued something you decide that is still undecided is a [finding that
needs your hand](operations.md#where-a-finding-that-needs-your-hand-goes): it is
sent to you directly, tagged by member id, through the same operator-action
message every such finding uses, naming each proposal with what she recommends
and why, and it is not sent again. `yoyo status` names it on the needs-a-human
line — never folded into the count of things not named — until every proposal
in it is decided. A recommendation on a proposal its owner decides is in no
batch, because nothing about it is yours. Deciding the rest is yours, from the
same two verbs as before:

```sh
yoyo status                                     # each pass's batch waiting on you, and each undecided proposal
yoyo sweeps --task architect-amendments         # her reasons, pass by pass
yoyo amendment approve <id> --reason ...        # record the change as authorized
yoyo amendment decline <id> --reason ...        # turn it down, keeping why
```

A `merge` recommendation names the proposal it folds into; the record has no
merge of its own, so it is carried out as one approval and one decline whose
reason names the other. A proposal decided between her pass and your reading is
dropped from the batch wherever the batch is read — `yoyo status` derives it
from the sweep records and the amendment log together — so the batch is always
what you still have to decide rather than what she once said, and a batch whose
every proposal is decided stops being named. The same cadence works for the
Lead Product Manager over the product home, which is where the proposals you
decide arrive: changes to the brief or the goals that do not
say they are consistent with what those documents intend.

Whether the queue is draining is answered the way the pile's is: `yoyo status`
carries the undecided count and the oldest undecided proposal's age on every
reading, and names the queue on the needs-a-human line once that age passes a
week, as the move of whoever decides its oldest proposal — the owning role, or
you where that one is a change of fundamental intent. A queue this old says the
task is not keeping up, or is not enabled.

### A program manager instance's passes

A [program manager instance](guides/configuration/setup.md#a-program-manager-instance) is woken the way a
recurring task is, by its own `triggers` block rather than by an entry here, and
its pass **is** a recurring-task firing: everything above holds of it unchanged.
The pause stops a pass and the intake hold does not; the claim is taken before
the first turn; an instance's pass is taken beside the pull and beside other
roles' firings, in the instance's own conversation, and where the bound on
firings in flight is reached it waits its turn by how long it has stood due like
a task's; a provider answering nobody is recorded as the wait; and every pass
ends in a durable record [`yoyo sweeps`](operations.md#reading-what-the-recurring-tasks-found)
reads, filed under the instance's name — `yoyo sweeps --task reliability-pm` —
with the model its turns ran on. A recurring task named for a program manager
instance is refused when the file loads, because the two would share one
cadence and one record.

An instance whose lane is a standing goal audits the work that closed in its
lane against that goal on its passes, records each item it checked under
`audits` in its account, and admits a priority 0 correction for a violation
under the same bound and duplicate check the Lead Product Manager's sweep
works under; her sweep is handed those audits rather than repeating them
([the operations guide](operations.md#reading-what-the-recurring-tasks-found)).
Which lanes are standing goals is the instance's remit to say: every instance's
pass message carries the audit's contract and tells an instance in such a lane
to use it, and the program manager persona says so too, both the copy this
repository's instances read and the one `yoyo init` ships.

```yaml
agents:
  reliability-pm:
    role: program-manager
    # backend, model, persona, remit as any instance
    lane: reliability
    triggers:
      every: 2h
      on: [landings, stoppages]
```

- **`every`** is the instance's schedule, measured from its last pass like a
  task's, and floored at the same `5m`. An instance with `every` fires as a
  recurring task on that cadence whether or not anything happened; one without
  it is woken by its events alone.
- **`on`** is what else wakes it: `landings` (a run that landed its change),
  `stoppages` (every developer run ending `failed`, `timed_out`, or `cancelled`,
  or leaving its work item waiting on a decision), and `admissions` (work created
  in the tracker). Stoppages include runs that end during checks or without a
  durable blocker, and runs a developer or reviewer escalates for the development
  manager to decide. Each carries its work item, run, and recorded reason;
  a record giving no reason says so. A run still in progress is not a stoppage.
  The first two are read from the run records by when each run ended, and
  admissions from the tracker's item export by when each item was created.

**A burst wakes an instance once.** Each instance keeps a cursor per stream —
the run records and the tracker — under the state root, at
`projects/<product id>/state/program-managers/<agent>/cursor.json`, beside its lane
report. An event past the cursor arms one wake. The wake is taken at the next
pull once the streams have been quiet for **two minutes**, or at once where
`every` is due, whichever comes first; the pass is handed everything between the
cursor and the moment it was taken, grouped by stream in its first message; and
the cursor moves to that moment only once every turn of the pass was answered. A
product manager admitting thirty items in one turn is one pass carrying thirty
admissions, which `yoyo sweeps` shows under the pass's header as
`carried 30 admissions since its last pass`. A pass that fails leaves the cursor
where it was, says so on its record, and the next pass carries the same events.
What the failed pass wrote into its memory and its lane report before it failed
stands, and the next pass is told which of those writes are already saved so it
does not make them twice; [reading what the recurring tasks
found](operations.md#reading-what-the-recurring-tasks-found) says how the record
names them.

**An event that arrives late is still carried.** The tracker's export is written
after the tracker's own write, and a run record is readable only once it is
saved, so an entry can say it happened before a pass was taken and appear only
after that pass moved the cursor past it. Each stream is therefore read again
from fifteen minutes behind its cursor — never from before the instance began
watching it — and the cursor keeps, by item or run, what completed passes
carried from inside that reach: the late entry goes to the next pass, and
nothing a pass already carried is handed again. An entry later than fifteen
minutes is outside what a pass promises to carry.

Four more things decide whether a wake is taken, and none of them is configured.
An instance seen for the first time, or a stream it has just begun to watch, is
positioned at that moment, so its first pass is handed what happened since it was
watched rather than every run the product has recorded. A turn in flight on the
instance's conversation queues the pass behind it, within the scheduled turn's
fifteen-minute bound or the caller's earlier deadline. A wait that runs out is
recorded as a missed pass naming the holder, and the events wait past the cursor.
A wake armed by events is not taken sooner than the
`5m` minimum after the instance's last pass, which also paces the retry of a pass
that failed. And while the provider is answering nobody an armed wake waits
rather than being recorded as a refusal on every pull; the schedule, which its
cadence paces, is what records the wait. A pass taken for events moves the
cadence as a scheduled one does, so the scheduled pass is not taken a minute
later over the same ground.

**A pass may be asked for.** Any instance may be asked for a pass, and one with
no `triggers` block passes only when asked — never on a timer and never because
work landed. Two people ask, and nobody else: the operator, with
`yoyo agent pass <agent>`, and the Lead Product Manager, from her conversation
(another role that wants a pass asks her). A request may name a focus — one area
the instance's remit lists, or up to ten repository paths — which the pass
inspects in place of the next area in its rotation; `--focus` takes a value
naming a file or directory in the repository as a path and anything else as an
area, and is repeated for each path. Each request is appended to
`projects/<product id>/state/program-managers/<agent>/requests.jsonl` with who
asked and when, and the scheduler takes it at its next pull under every rule
above: the pause holds it, a turn in flight on the instance's conversation goes
first, and a provider answering nobody leaves it waiting with that reason
written on it. At most one request per instance is open; one made while another
is open is recorded as joined to it, its focus is added to the open one's, and
the one pass answers both. The request is recorded as taken, naming the pass,
before that pass's first turn; the pass's record in `yoyo sweeps` names the
request and who asked, and the pass closes the request, completed or failed — a
failed one is not retried, and whoever asked may ask again. A request is never
dropped for age, and lives in that file rather than in the scheduler, so one
waiting when the scheduler restarts is taken by the next one, and one whose pass
a stopped scheduler was carrying is taken again — unless a turn is in flight on
the instance's conversation, which means another process is still carrying it.
`yoyo status` lists each instance's requests — every open one and the latest
five of the rest — as waiting, taken, joined, completed, or failed, with when. A requested pass is not held to the `5m` minimum, and it moves the
cadence as an events pass does.

**The triggers may name a model of their own.** A `model` under `triggers` is
the model the passes those triggers start ask for — the scheduled pass and a pass
its events wake — so a trial of a cheaper model for routine passes leaves every
other turn of the instance on the agent's own `model`:

```yaml
agents:
  factory-flow-pm:
    role: program-manager
    model: opus
    lane: factory-flow
    triggers:
      every: 2h
      on: [stoppages]
      model: sonnet
```

It is the [`model`](#a-tasks-own-model) key a recurring task carries, applied to
the instance, and it works the same way: it selects a model and nothing more,
the turn is served under the agent's account, and its failover alternate and
pinned version follow the rules given there. A pass somebody asked for was not
started by the triggers, so it asks for the agent's own model, as does a message
the operator sends and every other turn in the instance's conversation. Leaving
the key out, or writing it empty, is the agent's own model.

The value is a model, or one of the kinds `stronger`, `cheaper`, and `lightest`,
which the passes ask for as the model `execution.model_kinds` names for the
agent's provider (on Claude Code, `opus`, `sonnet`, and `haiku` unless the
project names others). It is refused when the configuration loads, naming it,
where it cannot name a model — longer than the bound, with whitespace in it, or
beginning with `-` — or where the agent's provider cannot serve it: a kind the
provider names no model for, and on Codex a model outside the catalog this build
carries or one that does not accept the agent's `effort`. Each pass's record names the model that served it, which `yoyo sweeps`
prints on the pass's header and `yoyo status --spend` splits the instance's cost
by, as for a recurring task.

## Personas

A persona is a Markdown file describing how an agent works. Personas specialize
behavior; they never grant it. The harness invariants — agent authority,
worktree sandboxing, the protected paths a developer's change may not touch, the
review verdict contract, integration preconditions, and cleanup — are enforced in
Go and are not configurable, so a persona cannot weaken them:

- the developer prompt starts with the harness contract verbatim, and the
  persona follows it as subordinate guidance;
- the reviewer's system prompt starts with the immutable review contract, and
  the persona follows it; the decision vocabulary and the JSON response format
  are not negotiable, and a persona cannot authorize approving a change the
  reviewer cannot see;
- untrusted developer output is never treated as configuration, and configured
  text never replaces harness policy.

Persona rules:

- `version` is a free-form revision label recorded in the effective
  configuration, so a change of guidance is visible in diagnostics.
- `path` is relative to the directory the configuration file is in, and must name
  a Markdown file inside it. Absolute paths, `..` traversal, and symlinks that
  escape the directory are rejected. For the ordinary project that is the
  `.yoyodyne` directory, and for a configuration
  [kept outside the repository](guides/configuration/setup.md#keeping-the-configuration-outside-the-repository)
  it is the directory `init --external` wrote, which is what lets that directory
  be moved as one. A `.yoyodyne.yaml` uses the `.yoyodyne` directory beside it,
  which is where migrating it would put the personas; and a `config.yaml` placed
  by hand somewhere of its own falls back to a `.yoyodyne` directory beside it
  when the persona is not there, so an arrangement that predates this goes on
  loading.
- A persona is limited to 32 KiB. It is role guidance, not a document to paste
  into every prompt.

The template ships six personas, one per role: `product-manager.md`,
`architect.md`, `development-manager.md`, `developer.md`, `reviewer.md`, and
`program-manager.md`. A test holds it to exactly one per role the harness knows,
so a role added without its persona fails there rather than in a project. `init`
copies all six, although it configures only five agents: the program manager's
persona is there for the project that later
[configures an instance](guides/configuration/setup.md#a-program-manager-instance), which binds
`personas/program-manager.md` rather than writing its own. Like the rest of the
persona, it says how the role works and grants nothing — the role's contract and
the lane decide what an instance may do.

Every shipped persona and role contract carries the rule that the role
applies the standing goals to everything it writes and every decision it
makes, whichever goal the work item or its lane serves. The standing set is
read from the goals documents' `Standing goals` section under the configured
`product.specifications` home, delivered as authoritative product intent;
in Yoyodyne it is [the plain-language and autonomy goals](product/goals/v1-goals.md#standing-goals).
An output or decision that breaks one is a defect to report, naming the goal
and where it was broken. The pass prompts `init` writes carry the same rule,
and a program manager applies it to its lane report and post-mortems too.
Every program manager remit this repository's instances read, under
`.yoyodyne/remits`, carries the rule as well, naming the lane report and,
for the factory-flow remit, the post-mortems on stopped runs; no remit is
shipped in the template, and a test fails if any of them lacks it.

Every shipped persona, every role contract, the pass prompts `init` writes,
and this repository's factory-flow remit also carry the rule for writing for a
person: anything a person reads uses the ordinary word for a thing, says what
happened rather than the harness's name for its own mechanism, coins no terms,
and gives every time in the operator's local time with the zone named. Its
model is a plain account of a stopped run: *the AI session running the
developer produced no output for five minutes, so the harness ended the run;
the cause was outside the work, so no repair attempt was spent and the change
was kept.* The shipped personas and this repository's copies under
`.yoyodyne/personas` carry the same section word for word, and a test holds
them to it.

In a project `init` wrote, every persona is already a file in
`.yoyodyne/personas/`: change how the reviewer works by editing
`personas/reviewer.md`, and bump the `version` label beside it in the
configuration so the change is visible in diagnostics.

```yaml
agents:
  reviewer:
    persona:
      version: house-1            # bumped from v1 after editing the file
      path: personas/reviewer.md
```

In a project that uses `extends`, the same block is how one inherited persona is
replaced without changing anything else.

**A persona change is done when the live copy carries it.** The copy a role
reads is the file its agent binds — under `.yoyodyne/personas/` — and never the
template the executable ships, which only `init` reads. Yoyodyne's own
repository is where the two sit side by side: `internal/config/builtin/v1/personas/`
is what a new project is given, `.yoyodyne/personas/` is what this repository's
roles read, and a change made to the first alone reaches no role here. On
2026-09-27 two rules — that no role routes an approval to the operator, and that
a work item is named by what it is — landed in the template alone and closed as
done while every role ran without them. So the developer contract says a run
whose deliverable is a persona or contract change is done only when the copy
the roles read carries it, and otherwise lands as evidence naming the gap
`yoyo config drift` reports, or the files where it reports none; the reviewer's
contract refuses a persona change that lands in the template alone without
saying so; and a test holds every passage of the shipped personas to being in
this repository's copies, which may say more than the template but never less.
A template passage this repository's copies deliberately do not carry is
declared in that test with the reason, which is where saying so is recorded;
today those are the passages the live copies were rewritten into plain words
ahead of the template, and a declaration that stops matching anything fails the
test so it is removed once the template catches up. A role contract is compiled
into the harness, so it reaches the roles with the build they run.

## [Extending a built-in bundle](guides/configuration/setup.md#extending-a-built-in-bundle)

Inheriting from the built-in bundle, `yoyo config drift`, migrating from
`.yoyodyne.yaml`, and reading back what a project runs under are in
[the setup guide](guides/configuration/setup.md#extending-a-built-in-bundle).
These headings stay here because documents written before that guide moved link
to them.

### [Converting an inheriting configuration to an explicit one](guides/configuration/setup.md#converting-an-inheriting-configuration-to-an-explicit-one)

The steps are
[in the setup guide](guides/configuration/setup.md#converting-an-inheriting-configuration-to-an-explicit-one).
