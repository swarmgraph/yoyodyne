---
id: program-managers
kind: guide
title: Program managers
covers:
    - internal/chat
    - internal/logread
    - internal/runinspect
    - internal/health
    - internal/runrecover
checked_at: 05873d5efb9b8eb2d99bc251f31bb0408c57d626
built: built
parent: conversations
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-06T23:30:00Z
    reason: moved from docs/conversation.md into the guides folder and split by reader, so no file is over about 60 KB
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T15:39:31.816293Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5673, for document-5673.1 under the automatic approval policy
---

# Program managers

Part of: overview > conversations

For an operator who runs program managers. It answers what a program manager's
lane is, which tools it holds for reading logs, runs and the factory's health,
what its lane report and post-mortems hold, and how to ask one for a pass.

## A program manager's lane

A [program manager](../../designs/program-manager.md) instance owns one tracker label,
its `lane`, and every tracker write it holds is confined to it but one, the
handling of a report addressed to its role, described last below. The confinement
is in the harness's authority table rather than in anything the role is sent,
and it is read from the tracker as each action runs.

- **A creation carries the lane label in the write that admits it**, whether or
  not the reply named it, with any other labels beside it. Its notes record the
  lane and the instance. A parent it names has to carry the lane label too.
- **Every other action is refused unless the item carries the lane label at the
  moment of the act.** A survey that showed the label earlier is not the item as
  it stands, so a listing that has moved does not widen the lane. An item the
  tracker will not describe counts as outside it.
- **The lane label is never removed by its owner.** A `label` removing it is
  refused. Taking an item out of a lane is the Lead Product Manager's or the
  development manager's act.
- **A lane item may be linked to wait on any item.** Linking an item outside the
  lane to wait on a lane item is refused.
- **A reparent needs the item and its new parent both in the lane.**
- **Priority inside the lane is the instance's to set freely.**
- **Recording what became of a report addressed to the program manager role is
  the one write not held to the lane.** A report is addressed to the role, not
  to a lane, so any instance may record a `handle` of one, whatever item it
  names, with the note it leaves on each item it names as covering a request.
  The handling names the instance that recorded it, and the report is then
  offered neither to any instance nor to the Lead Product Manager again. A
  handling of a report addressed to another role, or to none, is refused.

A lane admission is an admission, so it goes through
[`approvals.work_items`](../configuration/goals.md#what-reaches-the-queue) exactly as the
Lead Product Manager's does. At `human` the creation is not admitted. It is put to
you as a proposal with the lane named on the card, and approving it creates the
item in the lane. A proposal carries the title, description, goal, relevant goals, parent, and
class. Anything else the creation named, such as its priority, is listed in the
result for the instance to set once the item is admitted. The one exception is
[the documents the item builds](../configuration/goals.md#the-documents-an-item-builds),
which this role cannot set afterwards: the result says who will be asked for them,
or that the instance should tell the Lead Product Manager. At `automatic` it is
admitted against a goal you approved, through the same duplicate-admission guard
and the same done-condition check. A goal whose document nobody approved puts it
to you as a proposal instead. Close and retire are refused everywhere. An
instance configured with no lane has nothing inside one, so every one of its
tracker writes is refused but the handling of a report addressed to its role.

## Tools and the program manager's log reads

A tool is a registered action the harness performs on a role's behalf from a
typed reply block. It is described once in trusted code: its parameters, bounds,
scope, checks and evidence framing. Each role's contract includes a generated
list of its granted tools before its configured persona and remit. Neither a
persona nor a remit grants a tool, and existing handler authority and admission
checks still apply. These are harness actions; provider inspection access stays
subject to its existing sandbox. A developer's or a reviewer's run is sent a shorter
list: only the tools a run carries out, which are filing a report and, for the
developer, proposing a change to a document. Reading or surveying work items is
part of a conversation and is not offered inside a run.

The development manager and the program manager hold `log.read`. Either may request pass records, watch
transitions or scheduler output, the docket, a named run record, the usage-limit
log, the provider-outage record, and the record of the operator's hand steps and
messages of this product. It cannot request arbitrary
paths, tokens, memory, another agent's conversation records, or repository
content. Repository content uses the existing repository block, where the
program manager may also [search](the-other-agents.md#reading-the-repository-at-a-recorded-commit)
with `repository.search`.

````text
```yoyodyne-log
{"requests":[{"record":"watch","cursor":0,"max_bytes":4096}]}
```
````

`record` is `pass`, `watch`, `docket`, `run` (with the run's identifier in
`name`), `usage-limit`, `provider-outage`, or `intervention`, and
`"name":"output"` on a watch read returns the scheduler's output. Every request
gives `max_bytes`, from 1 to 49152, and either a byte `cursor` at a record
boundary, a `since` and `until` window of at most 24 hours, or both; a pass
read may name one recurring task in `task`, or a role, such as
`development-manager`, for that role's passes, which are recorded under a task
named differently from the role (`development-manager-sweep`). A reply may name six records and
return at most 96 KiB, in at most two rounds of one message. A read returns
whole entries and, wherever it stopped before the end, a `next` request that
carries on from there. The records come back with secrets removed, as untrusted
evidence, and every request is audited.

## Looking at one run, and checking a recovery's effect

`run.inspect` shows one run of this product as it stands, and `run.verify`
checks one expected state of it. The development manager holds both, the
architect holds `run.inspect` only, and the program manager holds both but may
use them only on the instance watching the `factory-flow` lane; any other call
is refused. Both are asked with one block, one run a request, at most four
requests a reply and two rounds a message:

````text
```yoyodyne-run
{"requests":[{"action":"inspect","run":"run-1a2b3c4d"},{"action":"verify","run":"run-1a2b3c4d","expect":"worker live"}]}
```
````

An inspection hands back the run record, cut at 48 KiB with the cut declared;
the run's worker, the process holding its lease, and whether that worker is
live, absent, or uncertain; whether the run's branch and worktree are there;
whether the run still holds its work item and a developer slot; any wait and
what releases it; the last continuation and the last refusal to continue; and,
for a run that stopped, the whole reason it stopped. A worker reads as live only
when the process that took the run is still running the program that took it;
anything that cannot be confirmed reads as uncertain, never live.

A verification names one expected state from a closed list and no other:
worker live, wait recorded, reservation released, continuation started, repair
started, rerun holds the item, integration completed, item given back, question
recorded, or unresolved hold recorded. It answers met, not met, or unknown, with
what was read and when; anything that could not be read makes the answer
unknown, never met. A continuation, repair or re-run counts only if it was taken
up after the run's latest stop.

Neither tool takes the run's lease: a reading is never a second owner of the
run. What comes back is redacted, handed back as untrusted evidence in the same
message, and audited like every tool.

## Observing the factory's health

`health.observe` takes a fresh observation of this product's health, and
`health.follow` reads the next part of what one observation left out. The
development manager, the architect, and the program manager hold both, and the
program manager may use them only on the instance watching the `factory-flow`
lane; any other call is refused. Both are asked with one block, at most two
requests a reply and three rounds a message:

````text
```yoyodyne-health
{"requests":[{"action":"observe"},{"action":"follow","observation":"health-…","cursor":"20"}]}
```
````

An observation is read from the records as they stand when it is taken, and may
be restricted to at most twenty runs. It hands back an identifier, the time it
was taken, every source it read and whether it read it whole, each read failure,
and every condition it found: those needing a decision or an action first, then
the waits, then finished runs whose checkout the harness kept. The sources are
the runs in flight and whether a process is behind each, work held after a
stopped run, the factory problems `yoyo status` lists, the services the
supervisor hosts and the build each runs, the merge queues' entries and the step
each is on, the moves onto a new build since midnight, and the pass records. The
moves are shown under `build_moves_today`: in a sentence, how long the day's
moves held new work back in all against the thirty minutes a day may spend on
them, and for each move how long it held new work back, from when its restart
began until work started again on the new build, and what began its hold (a
start into a free seat declined, a pass that was due not started, or a run
stopped for the restart) and at what time, under `held_by` and in its line. A move is counted from the
moment its restart began holding work back, not from when the build was found,
so time spent waiting for a merge queue check while new work still started is
not counted; a session that ended without recording its restart is counted
too. Each condition says whose it is, what it
needs, which for a wait is what releases it, and when it was first and last
seen. At most twenty conditions are rendered; the totals are exact, the rest
are named, and `health.follow` with the observation and the cursor it handed
back returns the next twenty. An observation can be followed for fifteen
minutes; after that, observe again. One with a source not read whole says so
first, and is never said to be healthy.

A pass somebody asked for, with `yoyo agent pass` or from the Lead Product
Manager's conversation, that failed is a condition the first time it fails,
naming the instance, who asked, when it failed, and why, and the development
manager resolves its cause; it is gone once a later pass of that instance
carries out its work. A pass an instance's own triggers started is said only
once it has failed three times in a row, when a finding carries it.

A developer slot the scheduler left empty while ready work waited is a
condition too, needing an action: it carries the reason the scheduler recorded
— a hold on new work and who placed it, a rule keeping work out and which item
it kept out, a slot still counted as taken and for what, no eligible item and
why the first ready items were passed over, a pull still running and for how
long, a free slot the scheduler has not reported, or that the reason is not
known — with since when and who moves it. Its identity is the reason's kind, so the same
reason recurs across passes and a different one is a new condition.
[The running line](../reading-where-things-stand.md#where-the-harness-stands-the-four-lines) says the same.

Every observation also carries, under `management_roles`, whether each
management role is unavailable, since when and why, exactly as `yoyo status`
[says it under the four lines](../what-waits-on-you.md#what-is-printed-above-and-under-the-four-lines),
and names that reading among its sources. An unavailable role is not one of the
conditions counted above.

A run carrying an unresolved recovery hold is reported as its own condition,
owned by the role the hold names and needing the hold's next action. So is a
run carrying a `run.recover` request whose write was not read back, owned by
the development manager.

Neither tool takes any lease or changes anything. What comes back is redacted,
handed back as untrusted evidence in the same message, and audited like every
tool.

## Carrying out a recovery decision on one run

`run.recover` carries out one of the development manager's recovery decisions
on one run. Only she holds it; the reply of any other role carrying the block
is refused. It is asked with one block, at most two requests a reply and two
rounds a message:

````text
```yoyodyne-recover
{"requests":[{"request":"dm-1016-1","run":"run-1a2b3c4d","observation":"health-…","expect_status":"running","expect_phase":"developing","action":"wait","reason":"a dependency was added while the developer worked","wait":{"on":"dependencies"}}]}
```
````

A request names an identifier she makes up and never reuses, the run, the
`health.observe` observation the decision rests on, the status and phase she
expects the run to have, one action, and why. The actions are one closed list:
continue, repair, rerun, finish the merge, wait, give the item back, record an
unresolved hold, ask the lead product manager, and release the reservation. A
hold also says who moves next and when it is looked at again, and names a
managing role, never the operator.

The harness takes the run's lease and reads its record under it before deciding
anything, and acts only if no other process holds the lease: a live or uncertain
worker keeps its run. It then refuses the request where the run is not at the
status and phase she expected, where a later stop has replaced the one she
answered, where the observation is more than fifteen minutes old, and where the
action does not fit the run as it stands. Each action:

- **continue** records a request for the work session to take the same run up
  from its recorded phase, in its own branch, worktree and session. It is
  refused for a run that has ended, for one the pipeline cannot take up from
  its record, and while the run's item still waits on unfinished work. A
  watching `yoyo work` session takes it up at its next pull, beside the runs a
  redeploy put down, and says why in what it started.
- **finish the merge** records a request for the work session to finish the
  integration of an approved change the environment stopped short of its
  promotion. The work session's carry-out of recorded decisions makes it
  through the same resumer `yoyo triage resume` uses, with that resumer's
  checks, at the first pull that can take it, including in a session started
  after the request was accepted. It is found from the run's own record, so it
  needs no docket entry, and a wait she records about the same run beside it
  does not set it aside; any other decision about the run recorded after the
  request does. While it waits for the intake hold, the operator's pause, or a
  free developer slot, what it waits on is written onto the request and noted
  on the item. A refusal there is written onto the request and noted on the
  item, and it is not tried again until she asks again.
- **wait** records a dependency wait at the phase the run was interrupted at. It
  is refused when the item waits on nothing, and for a run interrupted inside
  its integration or with its promotion recorded: that run is owed the
  settlement of its integration, which reconciliation makes and a wait would
  hide. The run keeps its item, branch,
  worktree, session and every counter, and gives back its developer slot,
  because the wait is written; a watching session continues it at the first
  pull after that work closes.
- **record an unresolved hold** writes the hold. A run carrying one is not
  settled by `yoyo reconcile` or by the claim audit, however long it sits, and
  every health observation reports it until something later replaces it.
- **release the reservation** is refused for every run in this build. A run in
  flight is continued, waits, or is held. A run that has ended holds no
  developer slot and no files, because both are counted only from runs still in
  flight, and `run.verify` "reservation released" reads met for it; if its item
  is still claimed after the stop, that claim is given back by giving the item
  back. The answer says all of this.
- **repair** and **rerun** answer a stop on her list of stopped runs, so each
  names that stop as the list shows it, and a repair may say how many attempts
  it grants with `"attempts"`. Each is checked as the same decision through the
  triage action is, recorded as her repair or rerun on that stop, and spent
  against the item's limits, before the request's own entry is written; one the
  item's limits refuse writes nothing. A run still in flight is refused: it is
  continued, waits or is held. The work session then carries the decision out,
  as it carries out every repair and rerun decided on the list: it records the
  carry-out on the stopped run under the run's lease before it acts and what it
  came to after, leaves alone a run another process holds or that is still
  recorded in flight, answers the same decision carried again from that record
  without acting a second time, and checks an act that was taken with
  `run.verify`, "repair started" for a repair and "rerun holds the item" for a
  rerun.
- **give the item back** and **ask the lead product manager** are refused as
  not yet built, naming stopped-run recovery, which builds them.

Every request is answered applied, refused or unknown, with what was done or
why not, whose move comes next and what it is, and the `run.verify` expected
state that checks the effect. Applied means the change was written with the
request, in one write, and read back; it does not mean the run recovered. Refused
means nothing was changed, the run's record included. Unknown means the write
could not be read back. Nobody acts on that run until a later request — a
repeat of the same one is the plainest — has the harness read it back under the
lease, which it does before anything else. A repeat with the same identifier
and content is answered from the record without acting again, even while
another process holds the run. One with the same identifier and other content is
refused.

## A program manager's lane report

A [program manager](../../designs/program-manager.md) keeps one report on its lane: a
short summary of how the lane is going, what remains, and what is blocking it.
Nobody is sent it. The operator and the other roles read it when they choose.

**It opens with three lists, ahead of its summary**: what the instance
completed in the last 24 hours, what it handed off to another agent in that
time, and what is blocked on a human. Every surface shows them first, as lists
with one line per entry naming its item by what it is, so the layout never
depends on how the instance wrote its summary. The first two are not written by
the instance: the read model derives them from its recorded acts. **Completed**
is the items it admitted, or that carry its lane's label, that closed in those
24 hours, and its own reports, amendments, and exchanges decided or answered in
them. **Handed off** is the items its passes admitted, each to a developer, or
to the role whose conversation the item names; the reports it filed, to the
role each is for, or the Lead Product Manager; the amendments it proposed, to
the document's owner; and the exchanges it asked, to the role that answers. It
names an agent and never a person.

**Blocked on a human** is the instance's own list, and holds only what needs
the operator himself. Each entry names the `item` where there is one, `what`
the operator must do, its `reason` from the ownership registry's closed list —
`fundamental-intent`, `credential`, `repository-setting`, `protected-file`,
`human-gate`, `own-hold`, or `diverged-history`, each said in plain words in
[what comes back to you](../reporting/what-agents-report.md#who-reads-them-and-what-became-of-each-one)
— the waiting record his act is recorded on as `cites` (a report, an
amendment, or a directive), and `since` when. An entry under
`credential` also names the secret or account only you hold, in `credential`
(`{"needs": "secret" or "account", "what": "..."}`); one without it, and one
whose step needs only read access to an outside system, is refused on its own,
and the program manager reports the missing capability to the Lead Product
Manager instead. **An entry stays
until his act is recorded on that record**, never dropped for its age: the
harness carries it from version to version, so a later report that leaves it
out does not remove it. A report's entry is cleared once the report's latest
handling no longer says it needs the operator, an amendment's once it is
decided, and a directive's once it is resolved, withdrawn, or resolved into
what carries it. Each entry is also on [the "Needs a human"
line](../what-waits-on-you.md#the-fourth-line-needs-a-human), once per item
however many passes or instances name it, as a `blocked-on-a-human` entry the
operator moves; the registry names the Lead Product Manager instead for an
entry whose reason is not on the list.

**It is rewritten whole by one block.** A program manager's reply ends with a
`yoyodyne-lane-report` block, which carries four fields and nothing else:

```text
{"blocked_on_a_human":[{"item":"<item-id>","what":"renew the forge token","reason":"credential",
   "credential":{"needs":"secret","what":"the forge token"},"cites":"report-7","since":"<date>T09:40:00-07:00"}],
 "summary":"where the lane stands","remaining":["what is still to do"],
 "blockers":[{"what":"what is blocked","waiting_on":"product-manager","cites":"report-8"}]}
```

**Only the program manager may write one.** Writing a lane report is
`lane-report.write`, which only the program manager's bundle holds. The block
in any other role's reply is refused like any block a role has no authority
for: the turn fails, and nothing is written. No other contract describes the
block.

## A program manager's post-mortems of stopped runs

A program manager's pass that is handed stopped runs post-mortems every one,
grouped by cause. A cause is three things the harness reads off the run
record: the stop cause the record prints, the class it was stopped in (the
work, a bound on the work, or something outside the work), and the step it
stopped at. The pass's message lists each cause it was handed, with how many
stops it has had once this pass's are counted, the report it already cites,
and whether it is owed one. It ends with the stops to count, ready to copy.
The instance ends its reply with one block:

```text
{"stops":[{"run":"run-…","stopped_at":"<date>T08:04:05-07:00"}],"reports":[{"cause":"check-time-limit/bound/checking","fault":"bound","remedy":"what to change","account":"what happened"}],"notes":[{"report":"report-…","note":"the correction"}]}
```

fenced as `yoyodyne-stop-causes`. Each stop is counted once, by its run and the
moment it stopped, against the cause the harness read when it handed the stop
over. A stop the pass was not handed is refused, and one already counted adds
nothing, so a pass run again after it failed counts nothing twice. A report is
the post-mortem of a cause: whether the bound, the work, or the environment was
at fault, the remedy, and what happened. The harness files it at `warning` with
the cause's count and runs, and attaches it to the cause. A cause gets one
report. While it stands, a second is refused and the digest carries the count
against it instead. Once the Lead Product Manager has handled it, a new report
naming the handled one is taken after three more stops, or at once after a stop
of priority 0 work. A filed report is never changed: a note is kept beside it
as a correction. The result names, for the digest, each cause with its count
and the report it cites.

## Asking a program manager for a pass

A program manager instance with no `triggers` passes only when asked, and any
instance may be asked between its own passes. The operator asks with
`yoyo agent pass <agent>`; the Lead Product Manager asks by ending a reply with
one block:

```text
{"agent":"technical-health-pm","focus":{"area":"test quality"}}
```

under a `yoyodyne-pass-request` fence. `focus` is optional: one `area` the
instance's remit lists, or up to ten repository `paths`, never both. The harness
records the request as hers, with her conversation and turn, and tells her on
her next turn that nothing has run yet. The scheduler takes the request at its
next pull, and the pass it takes records the request and who asked; `yoyo
status` shows under the instance whether the request is waiting, taken,
completed, or failed, and since when
([a program manager instance's passes](../configuration/program-manager-passes.md)).
An agent that is not a configured program manager instance, or a focus naming
both an area and paths, is refused and nothing is recorded.

**Only the Lead Product Manager may ask from a conversation.** Asking is
`pass.request`, which only her bundle holds. The block in any other role's reply
is refused like any block a role has no authority for, and a role that wants a
pass asks her for one.

## What a program manager's pass opens with, and what it files

A [program manager](../../designs/program-manager.md)'s pass is woken with the product
as the read model has it. It is read fresh for each pass, from the same records
`yoyo status` and the dashboard show, because the instance's conversation is
resumed rather than opened and what it was told when it opened is old. The
pass's first message carries six things, as counts rather than listings:

- the standing: the four lines of `yoyo status`, each counted;
- the throughput windows, today and the last seven days;
- the capacity state: developer slots in use, and anything the provider is
  holding or has parked;
- the triage docket: how many stopped runs wait on the development manager, how
  many of them are critical, and how long the oldest has waited;
- the reports pile: how many reports are unhandled, how old the oldest is, and
  how many are critical;
- one line for each other program manager: its name, its lane, its status, and
  the ids of its open requests.

Where a count is not enough, the reply may ask for one query in full, with a
`yoyodyne-readmodel` block naming it:

```text
{"query":"docket"}
```

What the pass has to say outside its lane goes to the Lead Product Manager as
one digest, filed in its report block, and she decides it with her `handle`
action. [What comes back to you](../reporting/what-agents-report.md#a-program-managers-digest) has
its shape and what refuses one.
