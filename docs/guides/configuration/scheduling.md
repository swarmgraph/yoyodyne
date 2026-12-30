---
id: scheduling
kind: guide
title: 'Scheduling ready work: how many runs start at once, slots that prefer a label, and when a setting takes effect'
covers:
    - internal/config
    - internal/orchestrator
    - internal/developerslot
checked_at: 73922587ea0e3c686c71460df6b51f7b6314b69b
built: built
parent: runs
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-08T09:00:00Z
    reason: 'Split out of docs/guides/configuration/runs.md, the second part of bringing that guide under 60 KB (yoyodyne-nsx2.1). The text is moved, with an opening paragraph added, its headings raised one level, and its links repointed; nothing else in it changes.'
---
<!--
internal/orchestrator/scheduletests/scheduleslots_test.go reads the example
under A developer slot that prefers a label, so renaming that heading or moving
its first YAML block breaks the test.
-->
# Scheduling ready work: how many runs start at once, slots that prefer a label, and when a setting takes effect

Part of: overview > configuration > runs

This guide is for an operator deciding, in `.yoyodyne/config.yaml`, how the
harness picks up ready work. It answers how many developer runs start at once,
which items a pass passes over and why, how a developer slot can prefer work
carrying a label, when a change to the configuration reaches the work, and why
each run records why it was chosen. [Configuring the checks a change has to
pass](runs.md) says what every change has to pass; [the models a run is
given](run-models.md) says which provider, account and model each run uses; and
[watching and waiting](watching-and-waiting.md) says how a session that keeps
watching the queue behaves and what it waits on.

## Scheduling ready work

`yoyo run <id>` is you naming an item. `yoyo work` is the harness choosing:

```yaml
execution:
  max_concurrent_developers: 1   # the default
```

Both are asked whether the item is in an epic you named, where you have named
any. While the factory works only on those epics, these starts are refused for any
other item: the scheduler leaves it in the queue, a fresh run or repair the
development manager decided keeps its decision and spends nothing, a repair
asked for on a pull request is left for the next check, a run decided on to
resolve a conflict with the team's branch waits with its round unspent, a pinned
outside file is passed over, a change queued to merge or waiting for a person's merge is
not brought up to date, a run stopped because GitHub refused the harness's login
stays stopped, the attempt to repair a change the merge queue handed back stays
owed, a run already begun waits before its next call to a provider with
its slot given back, and a run you name is refused with the command that
adds the item to an open epic. Adding the item, its [joining the
epic](../choosing-what-the-factory-works-on.md#what-joins-a-named-epic), or turning epic mode off, lets
the same start go ahead. Being in a named epic lifts
no other check: a member held for its design still waits for it. [Which epics the
factory works on](../epic-mode/which-epics-the-factory-works-on.md#which-epics-the-factory-works-on) has every
start that asks.

`yoyo work` reads the admitted work in the order you set — highest priority first — takes
the items the tracker itself reports as ready to pull, and starts as many of them
at once as this leaves free. Each run gets a worktree and a branch of its own,
and the command returns once every run it started has ended. `--limit <n>` stops
it after that many runs; without one it drains what is ready, and
[`--watch`](watching-and-waiting.md#watching-instead-of-draining) keeps it open instead.

Nothing about running several at once relaxes anything. Capacity is enforced at
the reservation rather than by the scheduler, so two schedulers, or a scheduler
and a `yoyo run` beside it, share one limit rather than getting one each — a run
that loses the race for the last slot is reported as declined, not as a failure.
Integration stays serial: at most one promotion into a given target branch
happens at a time, and a change whose target moved while it was being reviewed is
replayed onto where the target went and promoted by fast-forward — or, on a
target the forge protects, replayed the same way and then landed through its
pull request rather than by a local fast-forward
([a protected target lands through its pull request](publishing.md#a-protected-target-lands-through-its-pull-request)).
A replay that conflicts is handed back to a developer to reconcile on top of
the target, and the result is checked and reviewed again. Each of the first
three conflicts is one of the run's reconciliation attempts, made in a new
session and spending no repair attempt; the fourth stops the run for the
development manager, whatever repair attempts are left. Nothing is ever forced.

Fourteen things keep an item out of a pass, reported at two different grains. The
first eleven are named against the item, because nothing else would report that
this item was passed over; the last three are facts about the pass rather than
about any one item.
[Letting the harness choose the work](../work/choosing-the-work.md#what-keeps-an-item-out-of-a-pass) lists the same
fourteen in the same order, and a test fails when the two lists differ:

<!-- selection-rules: the same names, in the same order, as docs/guides/work/choosing-the-work.md; internal/doclink/selectionrules_test.go holds them together -->
1. **An unresolved directive** withholds the item until a person resolves the
   directive, and is named in the directive's own words.
2. **Unfinished children that carry its execution** withhold a container while
   any child it was broken into is queued, blocked, or claimed, and release it
   once the last of them leaves the backlog.
3. **A race with work in flight** withholds an item that shares an epic
   decomposition or files with a run in flight, and releases it at the first
   pull after that run ends. Files alone never hold a priority-0 item behind a
   run over less urgent work, nor an epic member behind a run waiting because
   its item is in none of the epics you named.
4. **A conversation executor** withholds an item whose `executor` names a
   persona conversation from every developer run; nothing clears it, and what
   moves the item is somebody opening the conversation it names.
5. **Parking** withholds an item the Lead Product Manager parked however far the
   queue drains, and only her `unpark` releases it.
6. **The needs-design label** withholds an item labelled `needs-design` from
   every start the harness chooses until a document in docs/designs naming the
   item lands and the label comes off, which the development manager does by
   hand for now; a run already going on the item carries on, and one you name is not held.
7. **A hold** withholds an item whose stopped run left its change on a branch,
   or whose publication did not finish, or whose approved change is still in
   the merge queue, until the development manager's decision is carried out,
   the escalation is answered, `yoyo reconcile` settles the publication, or the
   queue lands the change or records handing it back on the run. A queue entry
   that was released but whose hand-back the run does not record still holds
   the item, so its blocked status is never cleared as left over and no fresh
   run starts beside the approved change.
8. **A step only a person can take** withholds an item that declares a
   `human-gate:` nobody has recorded taking, and only a person's
   `yoyo gate record <name> --for <item>` releases it; closing an item never does.
9. **An item in another factory that is not live** withholds an item whose
   description has a `waits-on-factory: <factory>:<item>` line until that
   factory answers `yoyo item live` with live; a factory that cannot be read,
   is too slow to answer, or is named on another machine keeps it held, and
   only the live answer releases it.
10. **A prerequisite the tree does not meet** withholds an item that pinpoints
   code the repository no longer has, or says in its own words that something
   must land first; a pinpoint releases it when the code lands, and a sentence
   when the item is amended or the dependency recorded.
11. **A label another slot prefers** withholds an item every free developer slot
    walked past for its preferred label, and the next slot with no preference to
    come free — or the preferring slot, once its label's work is exhausted —
    releases it. A priority-0 item carrying none of a slot's labels is walked
    past like any other while that slot has its own labelled work ready,
    whether or not the slot is marked dedicated, with no exception after a wait.
12. **The tracker not calling it ready** withholds an item with unfinished
    dependencies or a status that is not open, and the tracker's own readiness
    releases it.
13. **A run already in flight for it** withholds the item while that run lasts,
    and the run ending releases it.
14. **No free developer slot** withholds everything once the slots are taken,
    and any run ending releases one.
<!-- /selection-rules -->

Parking is the one to know about if you watch the queue: it is how deferred
work stays admitted without being pulled, and it exists because a
draining queue once reached work a scope decision had put off, started it, and spent
$34.38 on a run nobody wanted. A priority cannot do that job — the bottom of the
order is the last thing pulled, not the thing never pulled. The conversation
executor is the same kind of marker for work a role does in conversation rather
than in a developer run.

The children rule is there because a decomposed epic and the child doing its
work are both reported as ready, and starting both buys the same change twice —
two developers over one file, the second of them guaranteed a conflict at
integration. A race is sequenced behind the run it would have raced rather than
started beside it, named with that run and what the two share — the epic one of
them was broken out of and the other is, or overlapping files. Two items merely
filed under one epic are not racing:
an epic is as often a heading as it is one piece of work broken into several,
nothing tells the two apart from the outside, and holding every child of a
heading behind whichever started first serializes the queue rather than
declining a race. That one
is a wait rather than a refusal: the conflicts are re-read at every pull from
what is actually in flight, so the item is pulled at the first pull where the run
it would have raced has ended, and the slot the hold freed is spent on the next
item down the order that races nothing. A priority-0 item is not held behind a
run over less urgent work for sharing files with it: it is started, and the
less urgent change is the one likely to replay. It still waits behind a run
over the epic it was broken out of. An item says which files it will change
by naming them after `conflict-surface:` on a line of its own, in its title,
description, design guidance, or acceptance criteria. Only an entry that can
be a path counts there — one with a slash, one starting with a full stop, or one
ending in an extension — so ordinary words on the line are left out, a top-level
file or folder is written with a slash (`./Makefile`, `docs/`), and a line with
no such entry counts as no line at all. The role that admits or updates the item
is told which words were left out. An item that declares
nothing has those same fields read for the files it plainly names, and that
inference takes only a path with a separator and an extension on the end, because
a surface invented out of prose would hold unrelated work back. Either way, a
path no developer run may write is left out — a design, a decision record, the
product's documents, the harness's configuration folder, a role definition, or
the tracker's export — unless the item grants it on a `protected-path grant:`
line, so two items that both name the design they answer to are not held
behind each other for it. An item the tree
is not ready for — one that pinpoints a `file:line` or a package-qualified
symbol the repository no longer has, or that says in its own authored words that
something must land before it starts — is named with the unmet prerequisite and
routed to the [triage docket](triage-thresholds.md#triage-thresholds) rather than
to a run; [how work flows](../work/choosing-the-work.md#work-the-repository-is-not-ready-for) says what
the two readings are, and what the executor, parking, and hold rules each
record. An item every free
[developer slot](#a-developer-slot-that-prefers-a-label) walked past for its
preferred label is named as left for another slot, with the slot and what it
pulled ahead of the item: it waits on nothing about itself. An item that
declares a step only a person can take — named after `human-gate:` on a line of
its own, in those same authored fields — is passed over with that step and what
records it both named, until somebody has recorded taking it with `yoyo gate
record <name> --for <item>`. That one is neither a wait nor something any run
clears: closing a work item does not pass it, which is the whole reason it
exists. The act is recorded against the item that declared the step and passes it
there and nowhere else, so a name a later item declares again is a step somebody
still has to take. See
[a step only a person can take](../work/choosing-the-work.md#a-step-only-a-person-can-take) for
what it replaced. The last three
rules are reported as facts about the pass — the
stop reason names which of them ended the choosing, and a pass that got as far as
reading the queue prints how many items were admitted, how many the tracker
called ready to pull, and how many slots were taken. Those are counts rather than
a list on purpose: naming every unready item would print a line per backlog entry
on every pass and bury the deferrals worth reading. A pass that stopped before
reading the queue at all — held intake, or every slot already taken — says
nothing about the backlog rather than reporting zeroes it never looked up.

A decided repair or re-run is fired by the same pass. One that builds on a
change a run already wrote and kept — a repair of a stopped run whose branch or
worktree is still there, or a re-run of a run whose branch is still there,
whatever stopped it, which starts from that change,
like the harness's own continuations and a finished merge — takes a freed
developer slot ahead of fresh work of any priority, whatever label the slot
prefers, the highest priority first among several, and its reason names the
ready work of higher priority it went ahead of. Every other decision goes ahead
of ready work at its item's priority or below and behind ready work of a higher
priority, oldest decision first. A confirmed document waiting to land takes no
developer slot at all: it is counted against `execution.document_landings`
rather than `max_concurrent_developers`, and starts as soon as a document
landing frees, whatever the developer slots hold; nothing already running is
stopped for it.
[How work flows](../work/decisions-and-watching.md#carrying-out-her-decisions) has the whole
rule; it changes no check and nothing a decision costs.

A fifteenth thing deliberately keeps nothing out: an item whose goal was amended
after it was admitted is pulled exactly as it would have been, and what changed
goes into the run's recorded reason instead. See
[what a change upstream leaves stale](goals.md#what-a-change-upstream-leaves-stale) for
why staleness reports rather than decides.

`max_concurrent_developers` cannot exceed the number of developer `instances` you
configured, and the default of `1` is deliberate: raising it is a decision about
your machine, and [how long a check may take](runs.md#how-long-a-check-may-take) is the
setting that has to move with it.

More than one run means more than one process writing to the tracker, and `bd`
does not protect two writes to one item from each other: two notes appended to
one item at the same moment can leave only one of them, with both commands
reporting success. So the harness queues its writes to any one item, across
every process using the same tracker, on a lock file per item under
`yoyodyne-writes/` in the tracker's own directory (`.beads/` in an ordinary
checkout). That directory is found the way `bd` finds it, so a process reaching
the tracker from a subdirectory, a linked worktree, or a redirect queues on the
same lock. Writes to different items do not wait for each other.
A write that waits longer than the tracker command limit for the one ahead of
it fails with an error rather than going ahead unqueued. The queue covers the
harness's own writes only: a `bd update` typed by hand is not in it.
[The diagnosis](../../history/diagnoses/yoyodyne-ifd-433-23-concurrent-writes-to-one-item.md)
has the measurements.

## A developer slot that prefers a label

Each unit of `max_concurrent_developers` is a **developer slot**: the capacity
one developer run takes. By default every slot pulls in the order you set. A
slot can instead prefer a **label** — the tracker's own labels, which the
Lead Product Manager and the development manager put on work items — and then it
pulls the ready work carrying that label first, wherever that sits in the
order below priority 0, and the rest of the backlog only when none of its
label's work is ready.
The operator once directed that one of Yoyodyne's own developer
[seats](../../terms.md#the-register) — one running developer, as against the slot,
which is the capacity it fills — be dedicated to the `reliability` label, and
this is the block that does it, by giving the slot that seat fills a preference
for the label. The block is the operator's to paste into the project's
configuration by hand, because `.yoyodyne/` is a
[protected path](protected-paths-and-proposals.md#protected-paths-in-a-developers-change) no run may write, so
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
item never exists unlabelled. The [conversation guide](../conversation/proposals-and-the-backlog.md#backlog-state-that-has-stopped-being-true)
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
  the slot took, and [`yoyo status`](../reading-where-things-stand.md#where-the-harness-stands-the-four-lines)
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
guide, loads it as a configuration, and drives the scheduler over it, so the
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
([developer sub-agents](agent-models.md#developer-sub-agents-on-a-cheaper-model)). A run started with no slot named — a re-run or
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
[`yoyo status`](../reading-where-things-stand.md#where-the-harness-stands-the-four-lines) says which slot each run is in and what that slot
prefers, and names each free slot with its preference under the runs; where
none does, the line reads as it always did. [The dashboard's Running now
section](../reading-the-dashboard-page.md#what-the-page-presents) names every slot whatever it prefers: each run's
slot with its preferred labels, a slot with none said to prefer no label, and
each idle slot listed under the runs. An item the only free slots walked
past for their label — an unlabelled item ranked above the reliability item
slot 1 pulled, with no other slot free — is reported by the pass as **left for
another developer slot** rather than as deferred, naming the slot and what it
pulled ahead of the item: the item waits on nothing about itself, and what
takes it is the next slot with no preference to come free, or slot 1 once its
label's work is exhausted.

### A slot dedicated to its label

A slot that prefers a label may also be marked `dedicated: true`. The mark adds
nothing to the order. A preference alone already holds against priority 0
work: any slot that prefers a label takes its label's ready work ahead of
priority 0 work that does not carry it, as above, and there is no time-based
exception — no setting or wait after which a priority 0 item that no slot's
labels cover goes ahead of a slot's own labelled work. What the mark changes is
only how the slot is named: the recorded reason and the running line of
`yoyo status` say it is kept for its label rather than that it prefers it.
Preferring a label is how a slot is given to one kind of work whose items sit
below priority 0 — how teams share one repository, say — without raising those
items to priority 0, which would pull them into every slot:

```yaml
execution:
  max_concurrent_developers: 3
  developer_slots:
    - prefer: [reliability]
    - {}
    - prefer: [team-development]
      dedicated: true   # slot 3 is said to be kept for team-development work
```

The order a freed slot that prefers a label, dedicated or not, takes work in
is:

1. work on a change a run has already written and kept, carrying its label;
2. such work carrying any other label, or none;
3. fresh ready work carrying its label, in the Lead Product Manager's order —
   highest priority first, then, within one priority, the items she placed
   first (earliest placement first), then oldest admitted;
4. the ordinary order every other slot uses.

The first two are the operating rule that work on a change a run already wrote
goes first on every slot; a slot that prefers a label only puts the work on
its own label first among it, and then takes the rest by priority and then by
longest wait. The last is why such a slot never sits idle: with none of its
label's work ready it takes the ordinary order, and its run's recorded reason
says it found none of that work ready.

Where some slot is dedicated, the running line of `yoyo status` says what the
slot is doing in plain words: a run in it is either working on work carrying
its label, or working outside its label because none of its work was ready,
and a free dedicated slot is said as kept for its label. A ready priority 0
item that no slot's labels cover, walked past by a slot taking its own label's
work with no other slot free to take it, is reported by the pass as waiting for
a developer slot with none of its own labelled work ready, naming the item and
what the slot took instead, each by its title with its identifier after it;
status adds how long it has waited, and sets no limit on the wait.

A slot marked dedicated that names no label under `prefer` is refused when the
file is read, naming the slot and why: there is no work it is kept for. Every
developer slot may be dedicated: each still falls back to the ordinary order
once none of its own work is ready, so a priority 0 item no slot's labels cover
starts when some slot has none of its own work ready. Where such an item should
move sooner, the Lead Product Manager tells the operator, as the operating
rule on developer seats says, and may give it a slot's label. `dedicated` is a key a build
reads, so every running part of the product has to be moved onto a build that
reads it before a project's file carries it.

The same slot entries may also carry a `routing` endpoint pair and an optional
`number` confirming their position. [Developer slot endpoints](run-models.md#developer-slot-endpoints)
states precedence, defaults, validation and reviewer selection. A developer run pulled into a slot with a pair starts on its
primary and moves to its alternate once per operation on a usage limit, as that
section describes. Label preferences keep their existing behavior. An entry may
also carry `subagents`, which turns the developer's sub-agents on or off for
that slot and names their model
([developer sub-agents](agent-models.md#developer-sub-agents-on-a-cheaper-model)).

## When a configuration change takes effect

**At the next selection.** `yoyo work` re-reads the configuration before every
pull, not once when it starts, so a capacity you raise or a priority you reorder
while it is running is picked up the next time it chooses something. That is the
same answer every other command gives — each one loads the configuration fresh —
and it is what makes reordering the backlog steer the work rather than steering
the work after a restart.

A run already in flight keeps the configuration its own pull read. Its capacity,
its check budget, and its repair budget were fixed when it was reserved, and
changing them under a running developer would mean a run judged by rules it was
never started under.

A watching session is the same answer said again: `work_poll`,
`blocked_runs_before_intake_hold`, `max_waiting_pull_requests`, `brake_cooldown`,
`brake_escalation_cycles`, and `redeploy_drain_limit` are re-read at every pull
too, so an interval you shorten, a brake you loosen, or a drain bound you
lengthen under a draining session takes effect at the next wait rather than at
the next restart, and a bound you tighten under a standing loop is heard at the
next probe.

## A setting a running build does not know

A change can add a setting and set it in `.yoyodyne/config.yaml` at once,
while the parts of the product still run the build from before it. Such a
part checks whether the repository holding the file has moved past the commit
its build was made from. If it has, the part treats each setting it does not
know as one added since, leaves it out, names it once in its log, and reads
the rest; `yoyo doctor` and `yoyo status` name the part, its build, and the
settings until it moves onto a build that reads them. A build at the
repository's own commit, or one that cannot place itself in the repository's
history, refuses a setting it does not know as a misspelling, as it always
has. So a misspelled setting is still refused by the current build, by every
check, and by `yoyo config validate`. A part on a build from before this
behaviour refuses the whole file until it moves onto a newer build.

## Why each run says why it was there

Every run `yoyo work` starts records, in durable state, why that item was chosen:
where it sat in the order, how much of the queue was pullable, how much of the
machine was free, and anything upstream of it that had changed since it was
admitted. `yoyo status` and a conversation's survey both read it back.

This is not bookkeeping. Work the harness chose and cannot account for looks
exactly like work happening behind your back, and holding intake — which stops
`yoyo work` choosing anything more while what is running finishes — is worth
having only if the thing that chooses actually consults it. Both halves are
enforced rather than conventional: an item you name yourself is exempt from the
hold, because naming it is you deciding it is the exception.
