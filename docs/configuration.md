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
