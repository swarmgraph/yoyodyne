---
id: reading-what-the-recurring-tasks-found
kind: guide
title: Reading what the recurring tasks found with yoyo sweeps
covers:
    - internal/cli/recurring.go
    - internal/runstate/sweep.go
    - internal/runstate/sweepcontinue.go
    - internal/sweep
    - internal/health
    - internal/runstate/healthobservations.go
    - internal/factoryflow
    - internal/runstate/mergequeuerecords.go
    - internal/readmodel/operatorwaits.go
    - internal/orchestrator/closedwork.go
    - internal/orchestrator/overdue.go
    - internal/readmodel/amendments.go
    - internal/readmodel/failingtasks.go
    - internal/slack/failingtasks.go
checked_at: 175fc56fe42f69cd84cb709e0cc170ec8a6bac5d
built: built
parent: conversations
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T04:53:47.455202Z
    reason: The check refused earlier revisions for the word 'cadence' and for 'whose move', neither of which the project's register of terms defines. This replaces them with plain words (a schedule, who has to act, waiting on you) and drops the heading anchor that carried 'cadence'; nothing else changes, and the claims I checked against the code at commit 0e6fbb50d619 still hold.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T04:53:47.455202Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 70, for document-70.1 under the automatic approval policy
---
# Reading what the recurring tasks found with yoyo sweeps

Part of: overview > conversations

This guide is for an operator reading back the passes the roles' recurring tasks made while nobody was watching. It answers how `yoyo sweeps` lists them and how far back it reads; what happens to a pass whose closing report is missing or refused, and when a pass is marked failed or partial or its role is given a fresh conversation; what each pass's header says about its model, how long it waited and ran, and the work it was handed; how its questions, findings and fixes are shown; how a program manager instance's passes appear; which writes a failed pass keeps; what marks a pass `UNTRACED`; and the open pull requests the harness itself names on a development manager's pass. It then answers what each pass is handed beyond that: the health observation a development manager's or factory-flow program manager's pass opens with, the open pull requests and documents waiting to land, what waits on you, the Lead Product Manager's audit of closed work and the overdue items she must act on, and the proposed changes a document owner decides; then the outcomes a listing tells apart, a task that keeps failing before its first turn, and where the reports are kept and how a damaged log is read.

## Reading what the recurring tasks found

A [recurring task](configuration/recurring-tasks.md) wakes a role on a schedule to
look at its own domain. Nobody is watching those turns, so each firing ends in a
durable report, and `yoyo sweeps` is where they are read:

```sh
yoyo sweeps                                  # the 20 most recent passes, newest first
yoyo sweeps --limit 200                      # read further back
yoyo sweeps --limit 0                        # every pass recorded
yoyo sweeps --task development-manager-sweep # one task's passes
yoyo sweeps --json                           # the whole log, machine-readable
```

**The default is twenty passes, which for an hourly task is under a day.** That
is a bound on what fits a terminal rather than on what the log holds, and it is
worth knowing which you are looking at: the question these reports exist to
answer — whether a week of fixes filed root-cause work, or quietly repaired the
same thing seven times — needs the week. `--limit` widens it, `--limit 0` reads
all of it, and a listing showing part of the pile says so and says how to see the
rest. `--json` is never bounded and always carries the whole log.

It is read-only. A sweep is written once and never revised, and nothing here
fires one, retires one, or decides anything about what a pass found.

**A reply without its closing report is asked for the block alone, once in each
turn that leaves it out.** The harness quotes the block's shape in the same
conversation, without asking the role to repeat its work. A valid second reply
is that turn's account. Both replies' costs and every action and write already
recorded remain part of the pass; the request spends no work-item budget and is
not one of the pass's turns. A reply that already carries the block is never
asked again.

**A pass says how it ended.** Under its header the listing says how many times
it was asked for a missing report, why it ended — its last report said the work
was done, it used all its turns, two turns in a row gave no report even when
asked, the harness was restarting onto a new version, the AI provider failed,
and so on — and whether the role's next pass was started without the usual
wait. A pass that was itself started that way says why, and how many there have
been in a row ([when a pass is followed at
once](configuration/recurring-tasks.md)). `--json` carries
these as `report_requests`, `ended`, `next_started_quickly` and `quick_start`,
beside `turns`, and what the pass carried out as `acted_on`, `documents`,
`acts` (a line for each recovery decision on a run, restart request or other
request block that took effect) and `other_actions`. A pass recorded before passes carried them says none of it,
and its `turns` counted a request for a missing report as one.

**A closing report the harness refuses is handed back once to be corrected.**
Where the block is there but the harness cannot accept it — a required field is
missing, such as the assumptions a decision under `settled` must write down —
the harness tells the role, in the same conversation and on the same pass, the
reason it refused the block, and asks for the corrected block alone, without
repeating any work. A corrected block it accepts is the pass's account, and the
record says the first one was refused and why. A corrected block that is still
refused is a turn without a report, which fails the pass where no turn gave one,
and the record gives both reasons. A pass gets at most
one such request however many turns it takes, separate from the requests for
a missing report, and it is outside the pass's work-turn bound.

Every turn after a pass's first is told again what its closing report must
hold, whatever sends the pass on. Where the last report given said there is more
to do, one later turn without a report does not end the pass: the next turn is
told to report what that one found. If two in a row give none, the pass ends and
keeps the account its earlier turns gave: it is marked as having more to do and recorded as partial
rather than failed, what those turns found is only in the conversation, and
every write, report and admission stands. The listing says the pass kept the
account its earlier turns gave. The same holds where a later turn, or its
request for the missing report, fails at the provider or is cut off rather
than answering: the pass keeps the earlier account as partial, and the record
names the turn that failed and why. A turn whose reply the harness refused to
carry out still fails the pass, because what failed there is the role's own
answer. It does not count toward the repeated-failure
finding, and a program manager's event cursor moves past it as after any
partial pass, and it does not count toward the bound below on opening a fresh conversation.

If no turn of the pass gave a valid report, the listing marks the pass **FAILED PASS**:
its findings remain unrecorded, its writes stand, and it counts toward the
repeated-failure finding watched by the factory-flow program manager and
resolved by the development manager, or by another role where the failing pass
is her own (see [the maintenance pass](supervisor-passes.md#the-supervisors-maintenance-pass)). A program manager's failed pass also keeps
its event cursor where it was. After
`execution.missing_reports_before_fresh_conversation` consecutive passes — three
by default — that each gave no valid report on any turn and published or
recorded nothing, the next pass opens a fresh conversation
for that role or program manager instance, with its normal memory and briefing, and the last reply given.
The new conversation
[takes over what the old one had not finished](conversation/how-fresh-the-picture-is.md).
The pass records the previous and new conversation, the reason for replacing
it, and what was taken over, and the listing says so. The earlier conversation's
event log remains available. A pass that gave a valid report on any turn, or
published or recorded something such as a document, a tracker action, a report
or a memory, starts the count again from none; a conversation already replaced
by another task or by the operator is reused.

Each pass's header names the model its turns ran on — the task's own
[`model`](configuration/recurring-tasks.md#a-tasks-own-model) where it names one, the role's
configured model where it does not, and the alternate where a failover answered
— and `--json` carries it as `model`. A pass recorded before passes named their
model, or one that took no turn, has none.

Under the header a pass says how long it stood due before it was taken —
`fell due at 2026-09-29 09:43 PDT and waited 1h1m0s before it was taken` — and
`--json` carries the due time as `due_at`. A pass waits while its role's
conversation is taking another pass's turns, or while every firing a session
takes at once is in flight; firings of different roles are taken side by side,
so a wait of more than a poll or two on a task that repeats often is the thing to look at.
A task's first pass, a summoned pass, and one recorded before passes carried it
say nothing about waiting.

Once taken, a pass may still wait for its role's conversation to be free — the
operator mid-turn in it, or another process taking a turn there. The pass says
that wait and its running time as two figures —
`waited 16m0s for its conversation to be free, then ran 9m12s` — and `--json`
carries them as `conversation_wait` and `ran`, in nanoseconds. A turn's time
limit starts once the turn holds the conversation, so only the running counts
against it; the wait is bounded by the agent's message limit instead, and a
pass whose wait reaches that is recorded as missed rather than failed. A pass recorded
before passes carried these says neither.

A pass handed the work waiting in its role's conversation says under its header
what it was handed, in the order it was handed it, with each item's priority and
whether it was taken — `handed 4 items of the work waiting in the architect's
conversation, in order: <item-id> (P0) NOT TAKEN — no reason given;
<item-id> (P0) taken; …` — and `--json` carries it as `delivered`. The role's
account says which items it left and why in its `left` entries; an item it
neither acted on in the tracker nor named in a finding it acted on is not taken.
A pass recorded before passes carried this, and a program manager instance's
pass, which is handed no such list, say nothing about it.

Items the harness listed apart from the work to take, because each waits only
on its own open child items, on the harness sending its document, or, once its
role recorded it finished, on the Lead Product Manager closing it
([reading where things stand](reading-where-things-stand.md) says which), are
said after it and never counted as handed: `listed 1 item apart from the work to
take, needing no decision while it waits: <item-id> (P1) waits on its open
child items <child-id>`. A pass handed nothing else says only that. Such an item
needed no `left` entry, so it is never written as not taken.

`--json` carries, on each delivered item, `held_outside` where the tracker said
something outside the role holds it, or what an item listed apart waits on;
`apart` on an item listed apart, which follows the work to take;
`waits_on_children`, naming the pass whose `left` entry said the item waits on
its own open child items, with `open_children` (the children open then, joined
by a comma and a space, at most ten) and `more_open_children` (how many more);
`waits_on_dropped` where a `left` entry said so of an item with no open child,
so the word was dropped, and `waits_on_dropped_told` where a later turn of the
same pass was told so; `left_in_a_row` on a first item the pass
left, `settled` (`decided` or `asked`) on an item the pass decided or asked
about, `sent_back` on the pass that was sent back to do that,
`note_repeated` on a first item the pass left for the reason the note on it
already gives and so wrote no note, and `note_unwritten` where the tracker
refused the note; the account's
`settled` entries carry the decision and its assumptions, or the question and
who it was put to.

Each entry leads with **the questions the pass could not settle itself**, because
that is the one part of a report that asks for anything: a report with no
questions needs no attention, which is what makes reading these at leisure
possible. Below them come the pass's summary and what it found, each finding with
what the role did about it — `fixed`, `filed`, `consulted`, or `left` — and the
work filed for its root cause.

**A fix that filed nothing is named as one.** That is the whole of what a week of
these reports is read for: a repair that leaves its cause in place is a repair
the next pass makes again, and a listing that could not tell the two apart could
not show it either way.

**A program manager instance's passes are here too**, under the instance's
name — `yoyo sweeps --task reliability-pm` — because each is a recurring-task
firing. A pass its events woke says what it was handed under its header,
`carried 1 landing, 30 admissions since its last pass`, and `--json` carries the
counts by class as `events`. A pass that failed says its cursor was not moved,
and the next pass of the instance carries the same events.

**A pass that failed keeps every memory and lane-report write it made before
it failed.** Each one is saved in its store the moment it is made, and a turn
failing afterwards undoes none of them. The pass's record says which writes
stood and what failed after them — `turn 2 of the recurring task factory-watch
failed, …; before that failure the pass of factory-watch saved 2 write(s),
which stand and were not undone: memory "line-stalls-at-review" (remember,
revision 1), lane report version 1` — and `--json` carries the record as
`failed`, with the writes under `saved`, each as its `kind`, `action`, `memory`,
and `revision`. The pass run after it, which is handed the same events, is told
in its message which memories and which lane report versions the failed pass
already saved, so it does not write them twice. That holds for every role that
keeps a memory, on a recurring task's pass as on a program manager instance's.
It is told of every pass since the last one that completed, so two failures in a
row are both named, and once a pass completes the one after it is told nothing
of them.
[A program manager instance's passes](configuration/program-manager-passes.md)
says what wakes one.

**A pass whose findings left no trace is marked `UNTRACED`.** A finding has to
leave a memory written, a lane report changed, a report filed, or work admitted
on the same pass, because the account here is not something the role reads back
and its conversation is compacted. A pass that reported findings of the role's
own and left none of the four says so under its findings, and `--json` carries
`untraced` with the traces the harness counted: `saved`, `reports_filed`, and
`admitted`. The task's next pass that takes a turn is told the findings in its
message and asked to leave the trace then; until that pass the untraced pass is
an `untraced-pass` entry on [the "Needs a human"
line](what-waits-on-you.md#the-fourth-line-needs-a-human), under the head for the role
whose pass it was, and never among the operator's.
[What comes back to you](reporting/what-agents-report.md#whether-the-pile-is-draining) says why.

**Some findings on a development manager's pass are the harness's own.** Beside
what the role reported, the harness lists the forge's open pull requests on every
firing of that role's task and states each one held open for nothing: a request
whose work item is closed, or whose head branch its target branch already
contains. Those findings are always `left`, because noticing is all the harness
does — it closes nothing — and each request is stated once, on the first pass
that finds it, rather than once an hour. The `--json` form carries them a second
time as `pull_requests` on the record, by number, which is what the next pass
reads to know what was already said. [Recurring
tasks](configuration/recurring-tasks.md) says when the reading is taken.

**Every development manager pass, and every factory-flow program manager
pass, opens with a fresh health observation.** Before the pass's first turn the
harness takes the observation `health.observe` takes ([observing the factory's
health](conversation/program-managers.md#observing-the-factorys-health)) and puts it at the top
of the message: the runs in flight with no process behind them, the work held
after a stopped run, the factory problems, each service's running copies with
their builds, search paths, provider commands and configuration files, the
maintenance failures no finding has carried yet, each pass somebody asked for
that failed, from its first failure, with the instance, when and why, every merge queue entry with
its place, its step and the time that step began, the legitimate waits, and the
finished runs whose checkout was kept (which ask nothing of anybody), with
every source named and whether it was read whole. It is taken whatever the
events since the pass's last one, so a quiet hour still shows a run that lost
its worker. A source that could not be read is said, and such an observation is
never presented as a healthy one. The pass's record keeps the observation's
identifier and the identity of each condition it carried, in the `health` field
`yoyo sweeps --json` shows.

**Every factory-flow program manager pass also shows the open pull requests
and the documents waiting to land.** The harness reads the forge itself, since
no role can, and lists every pull request it opened that is still open: what it
carries, how long it has been open, whether it can merge, and its checks. Beside
them are the document landings and who holds each, the documents waiting for one
to free, and the approved documents waiting in the merge queue. A document with
more than one open publication pull request, and every document landing held for
longer than three hours, are added to the pass's account as findings of their
own. A forge that could not be read is said as not known rather than shown as an
empty list. The same section says what moving onto new builds has cost since
midnight, in this machine's zone: each move, from the moment its restart began
holding work back — a start into a free seat it declined, a recurring pass or
merge queue pass that was due and that it did not start, or a run it stopped —
until the session on the new build wrote its first line and
every merge queue whose work the restart set aside was working again, and the
day's total against the thirty minutes a day may spend on them. Time a move
spent waiting for a merge queue check while new work still started is not
counted. A session that was winding down for a move and ended without recording
its restart, such as one the supervisor stopped past its limit, is counted too,
once a session on a newer build has written. The watch log records the moment
the hold began on the drain, as `paused_since`, and what began it, as
`paused_by` (`declined-start`, `pass-not-started` or `run-stopped`). A later
pull that fills a free seat, or finds every seat taken, ends a hold a declined
start or a pass began, because nothing then waits on a free seat; a run stopped
for the move stays held until the session on the new build continues it, so no
pull ends that hold. A busy factory whose pulls find every seat taken all the
time it winds down therefore counts only its restart. The pull in which the
session found the move holds work back only where it declined a start into a
free seat. The factory health check shows the same moves and the same total,
from the same reading, and each move's line there says what began its hold and
at what time; a move recorded before holds were named says the record does not
say, and one that held nothing back before its restart says only the restart is
counted. While the supervisor keeps a landing unbuilt because the day has no
room for the move its build would cause, or could not be read, the factory
health check also carries, as `landing_kept_unbuilt`, the line `yoyo status`
says for it: the newest landing kept, since when, and why
([starting and stopping](starting-and-stopping.md)). It is not a condition,
because the landing is kept on purpose. A queue is working again once a pass on the new build starts a
candidate's checks or review, lands or hands back an entry, or finds nothing to
move; each queue keeps its last 720 passes beside it, in `pass-history.json`,
each saying when it got the queue moving (`moved`) and whether it ended because
of a restart (`for_restart`), which is what the account reads and what says,
afterwards, what a queue was waiting on.

**A development manager's pass carries what waits on you, beside her docket.**
Every firing of her task, scheduled or summoned by the brake, has two sections
in the message that wakes her: the triage docket, and `Waiting on the operator`
— every entry on [the "Needs a human" line](what-waits-on-you.md#the-fourth-line-needs-a-human)
that is waiting on you, read from the same standing `yoyo status` reads. Each entry
gives its kind and the record it is about, what it says, since when in this
machine's zone, and how long ago — `[owed-step run-…, item …] … — since
2026-09-28 09:40 PDT, 3 hours ago`. Each is dated from its own record: a hold
from when it was placed, a finding from when it was recorded, an owed step from
when its run ended, a publication from the drop where the forge dropped its
merge and otherwise from when its run ended, and so on. Two kinds carry no
moment on this line, and say `since when is not recorded on it`: work marked
for a conversation and work waiting on a step only a person can take, because
what the line carries of each is the work item and its marker, which hold no
time. The
section lists at most twenty and counts the rest, and says so when the line
could not be read whole. Her sweep was once told to check
what appears to wait on you without needing you, and was shown only her own
docket: owed steps, other roles' escalations, unresolved directives, and
publications named as yours were out of her sight. The section asks what her
prompt asks: only a change to the fundamental goals is truly yours; each other
entry she settles if it is hers or sends to the role that owns it, files a
defect with the Lead Product Manager saying why it reached you, and records
what she did on the record the entry is about — a note on the work item, her
decision on the run's stoppage, or, where she can write to neither, a finding
on her pass naming the entry.

**The Lead Product Manager's sweep has three jobs, and the third is an audit of
the work closed since its last pass.** The first two are its own reading: where
the goals, designs, decisions, and admitted work disagree, and whether a
release should be cut. The third is the standing goals' check after the fact.
The reviewer judges every change against them before it lands, and a goal
enforced only where the reviewer happened to look is not enforced, so every
pass of a recurring task of hers is handed, ahead of its prompt, the work items
closed since that task's last completed pass, oldest first, each with what
landed — the independent reviewer's summary of the approved change, or the
reason the tracker closed it with where there is none — at most fifteen a pass,
with how many more closed after them; the next pass starts where the listing
stopped, so nothing closed is skipped for a listing being full. She checks each
one against every standing goal and records it in the pass's account under
`audits`: the goals checked, `met` or `broken`, and for a violation where it
breaks the goal and either the correction or `deferred`. For each violation she
admits a correction: a work item whose `corrects` names the closed items it
corrects. Its priority is hers to give, as the operating rules give it for any
defect, so a rewording is not priority 0, and a correction she gives none is
admitted at priority 1. Three things keep corrections from filling the queue
every time the task repeats. The duplicate check matches a correction against every
correction that already names one of the same closed items, so one violation
across several closed items or several passes is one item, widened by an
update naming the further items rather than filed again. One pass admits at
most three corrections, taking first the violation shared by the most closed
items, and a fourth is refused and named in the account as deferred for a later
pass. And the audit is shared by lane: a
[program manager](../designs/program-manager.md) instance whose lane is a standing
goal audits the closed work in its lane on its own passes and records those
audits the same way, and her sweep is handed them under **Audits the program
managers already made** rather than auditing those items against that goal
again. `yoyo init` writes the sweep as the commented `product-manager-sweep`
example; [recurring tasks](configuration/recurring-tasks.md) says how to turn it
on. A listing the tracker would not give is said in the pass's message and on
its record, and the next pass is handed the same range.

**Her sweep is handed every release and every priority 0 item waiting more than
seven days, and acts on each or explains it.** The first turn of every pass of a
recurring task of hers opens with the latest release tag, when it was made and
how many days ago; each open release item she decided, with every open item it
waits on and how long each has gone without a developer run; and every open
priority 0 item, parked or not, that has had no developer run and no closing in
the past seven days, with how long ago it was admitted, its parking reason where
it is parked, and what it waits on. An item past seven days is marked
`PAST SEVEN DAYS`: a release item open more than seven days while the latest
tag is more than seven days old, and each of those priority 0 items. For each
one the pass's account carries an entry under `overdue` with an act from a
closed list — `ordered`, `started`, `unblocked`, `parking-corrected`,
`parking-lifted`, `dropped-from-release`, `retired`, or `explained` — and the
reason. Every act but `explained` must be borne out by a tracker action of the
same pass on the item or on something it waits on; `explained` says by name why
the item still waits, in the entry's reason, which is kept with the account on
the pass's record and shown under `overdue` by `yoyo sweeps --json`.
There is no act for deferring. An item with no entry, an act off the list, or an
act no tracker action bears out is read as deferred again, and the pass is sent
back once, in a further turn, naming each such item, with everything else it did
kept. If it still only defers one, the pass's record says so by name. At most
ten items hold a pass at once, the release items first and then the priority 0
items longest waiting first; the rest are handed to the next pass. A reading the tracker or Git would not give is said in the pass's
message and on its record, and holds the pass to nothing. This is the operator's
direction that a priority 0 item waiting more than seven
days is acted on or explained rather than deferred again.

**A pass of a role that owns documents decides the changes proposed to them,
and carries what it recommended on the ones you decide.** The harness puts the
undecided proposals against the role's documents in front of it on every
firing — oldest first, at most ten a pass. One the role decides is put again on
every pass until it is decided; one you decide that the role already argued on
an earlier pass is not put again while it waits on you. The role decides its
own with its `amendment` action, which records the decision on the proposal
under its own authority, and you are told afterwards. On a change to the brief
or the goals that does not say it is consistent with their
intent, the account carries a recommendation instead: `approve`, `decline`, or
`merge` with another, with the reason. The listing shows them after the
findings, as `> recommends approve for <id>` with the reason under it. A
recommendation settles nothing: `yoyo amendment approve` and `yoyo amendment
decline` record your decision under the owner's authority, and each pass's
batch of what you decide is [a finding that needs your
hand](steps-only-you-can-take.md#where-a-finding-that-needs-your-hand-goes): sent to you once and named by
[`yoyo status`](what-waits-on-you.md#the-fourth-line-needs-a-human) while it waits on you —
derived from these records, and dropping any proposal decided since.

**The same pass is put the approved changes it has not yet written.** An
approval writes nothing, so every approved change to one of the role's
documents stays owed until a landed revision of that document names it as
carried; a revision of the same document that does not name it, whenever it
lands, leaves it owed. The role names the changes a revision carries in its
document write, `"carries":["amendment-…"]`, by whole id; the write is refused
unless each is an approved change to that document that has not landed. Each
firing lists the owed changes under `Approved changes not yet written into your
documents`, oldest approval first, at most ten, counting the rest. A change no
revision names yet says "not yet written"; one a revision carries lists each
revision and run that has tried to land it and says "not landed yet", because a
returned run means the change is written again. `yoyo amendment list` shows the
same list after the undecided proposals, and `--json` carries it under
`unlanded`, each entry with its proposal, its approval and, under `carried`,
those revisions and runs; `yoyo amendment show <id>` lists the same revisions
and runs and, once one has landed, the revision, run and commit that carry it. [Working the amendment queue on a
schedule](configuration/recurring-tasks.md) says how
the pass is configured.

These outcomes look similar in a listing and are not the same thing:

- **A pass that found nothing** shows its own summary and no findings. On a
  healthy harness that is most of them, and a run of passes that keeps finding
  things is itself a signal about the harness rather than about the sweep.
- **A pass that produced no account** says so and names what stopped it — a
  turn the provider failed, or a role that still omitted the closing block after
  the harness's request for it. It is recorded as failed and never shown as
  a quiet or completed pass.
- **A missed firing** is shown the same way: a pass that took no turn, starting
  when the task fell due and ending when the miss was noticed, and naming what
  kept the task from firing, under a `MISSED PASS` line naming the trigger that
  owed it. It is recorded once a task has gone a whole interval
  unfired; see [recurring tasks](configuration/recurring-tasks.md) for which
  causes are also reported to the operator. **A program manager instance's
  passes are covered by the same detection**, keyed by the instance and the
  trigger: its schedule is missed once it has gone a whole `every` unfired, as a
  task's is, and its events once a wake past its cursor has stood takeable for
  half an hour with no pass taken — both recorded under the instance's name,
  with the same causes, reported the same way. So is a pass that was **taken and
  cancelled before it completed**: one whose session was stopped under its turn
  is recorded as a missed pass at once — where what stopped it was a restart
  into a new build, it is not counted as failed and is tried again at once —
  and one whose process died carrying it —
  a watch session killed mid-pass, which writes nothing at all, as the
  factory-flow instance's first pass once was — is found by the next
  pull that considers the instance, once the claim has stood five minutes with
  no ending and no turn in flight, and recorded then, starting when the pass was
  taken. `--json` marks each with `missed`, carrying the `trigger` (`schedule`,
  `events`, or `summons`) and `how` (`unfired`, `cancelled`, or
  `conversation-held`). The last is a pass whose bounded wait behind a turn in
  flight ended before its first turn, naming the holder rather than recording
  a failed firing. The latest
  missed pass since an instance's last completed one is also on its line in
  `yoyo status`, as the harness's move — see [the program managers'
  lines](what-waits-on-you.md#what-is-printed-above-and-under-the-four-lines).
- **A pass stopped by its turn bound** is recorded as partial, naming the bound,
  so a truncated pass is never mistaken for a finished one.
- **A pass the provider compacted** says so on a line for each compaction:
  when it happened, the sizes before and after where the provider reported
  them, and the provider's reason where it gave one. `--json` carries them as
  `compactions`. Each turn of a pass starts from a third of the provider's
  window, so a compaction means the turn outgrew that while it worked. A turn
  compacted twice ends its pass as partial, and the rest waits for the next
  firing. See [what a recurring turn starts
  from](conversation/how-fresh-the-picture-is.md#how-fresh-the-conversations-picture-is-and-how-to-refresh-it).
- **A development manager's pass that leaves docket entries unread** records
  how many live entries were never delivered and names the oldest, including
  when a provider refusal ended the pass. Its continuation turns carry each
  next slice, without repeating entries already delivered on that pass. The
  next pass starts with the unread entries. A stoppage she decided to wait on,
  while its wait stands, is never counted as unread. `--json` carries this evidence in
  `docket`: the delivered count, the ordered `undelivered` entries, and `oldest`.
- **A firing that failed before its first turn** is recorded as a failed firing,
  not a partial pass, and its header says `FAILED FIRING` with the cause:
  the harness refused the message it composed for the pass, the role's
  conversation could not be opened, or what the turn would carry could not be
  assembled. Nothing was asked of the role and nothing was spent, and the record
  keeps the refusal's own words — `scheduled pass's message is 47768 bytes,
  limit is 32768`, say. `--json` carries the cause as `not_started`
  (`message-refused`, `conversation-unopened`, or `context-unassembled`). A
  firing the provider refused, or one the
  [outage wait](waiting-out-a-provider-or-network.md#waiting-out-a-provider-nobody-can-reach) recorded, is not one
  of these: waiting ends those, and nothing waiting does ends this.
- **A scheduled firing skipped with nothing new** says `SKIPPED` with the
  reason: nothing the role would be handed had changed since its last completed
  pass, which it names with its start time, and when the next full pass is owed
  whatever changes. Nothing was asked and nothing was spent, it is not a failure,
  and it counts as that window's firing. `--json` carries it as `skipped`, and
  every pass that was started carries the `fingerprints` the next scheduled
  firing is compared with. See [skipping a pass with nothing
  new](configuration/recurring-tasks.md#skipping-a-pass-with-nothing-new).
- **A pass whose reply carried more than one block** shows the last block as its
  account and says beside it that more than one was sent. It is an account, not
  a lost pass: the role slipped on the one-block contract, and the decisions it
  took are on the record rather than thrown away over the shape of the reply.

**A task that fails before its first turn twice in a row is raised rather than
left in this log.** Once, every development manager sweep
was refused before its first turn, six times in a row, and every triage
decision those sweeps would have made waited a day; the only account was one
line per firing here, and it was found by somebody reading the log. So from the
second such firing in a row — counted back to the last firing that took a turn,
with firings the provider refused neither counting nor resetting the count —
the task is an entry on `yoyo status`'s fourth line naming the task,
the cause, the latest refusal, and how many in a row — under `Needs a human`
where the operator is the one to end it, and under `Waiting on the harness` where the
harness is:

```text
Needs a human: nothing
Waiting on the harness (1):
  the recurring task development-manager-sweep has failed before its first turn 2 times in a row since 2026-09-25 23:39 PDT: the harness refused the message it composed for the pass; latest: scheduled pass's message is 47768 bytes, limit is 32768; … — the harness's — the harness refuses what it composed for the pass, which is a defect in the harness rather than anything waiting it out will end; every firing meets the same refusal until the harness is fixed, and the first firing that takes a turn clears this
```

Who has to act follows the cause. A message the harness refused, or a turn it
could not assemble, is **the harness's**: it composed what it then refused. A
conversation that would not open is **the operator's**: what stops it is a role
no agent fills, a conversation record that will not load, or a session somebody
else is holding. `--json` carries the entry with kind `failing-task`, the task
as its `id`, and the record under `failing_task`: the task, role, cause, latest
problem, the count as `failures`, and `first_at`, `raised_at` (the second
failure), and `latest_at`. The scheduled document pass refused its start twice in
a row is an entry of the same kind, marked `refused_start`, and so is its weekly
header landing refused on two passes in a row, marked `refused_landing`, though
neither is a recurring task or in any listing here
([when the scheduled pass is refused its start](documents/keeping-documents-true.md#when-the-scheduled-pass-is-refused-its-start)).
The dashboard's list of what is waiting, and on whom, opens
the same record.

[The channel](reporting/reporting-into-slack.md#a-recurring-task-failing-before-its-first-turn) says
it once as a `warning` when it becomes an entry, and once more as `critical`,
sent to the operators directly as well, once it has stood two hours. It is not
said again beyond that. The first firing that takes a turn ends these pre-turn
messages. Once three executions have failed, the broader
[product pass finding](supervisor-passes.md#the-supervisors-maintenance-pass) also stands, with the
factory-flow program manager watching and the development manager resolving the
cause, unless the failing pass is one of theirs; only a successful pass clears
that finding.

One turn may report at most twenty findings and five questions, and a whole
firing holds what its turns come to. A pass that ran past even that says so in
its own summary, naming how many entries are not listed — a shortened list that
said nothing would read as a pass that found less than it did.

The reports live beside the run state, under
`<state root>/projects/<product id>/state/sweeps/`, with each task's schedule recorded
in its own file there. Nothing in the repository holds them: like the collected
reports, a sweep outlives the session that produced it.

The log is appended to once per firing and never rewritten, and a write of a
whole pass is not atomic, so a process killed partway through one can leave a
torn line behind. A listing names that line and carries on rather than failing:
one interrupted write must not cost every report around it, on the only surface
those reports are read from. What it will not do is drop the line quietly — a
listing short by a record it never mentioned is a worse answer than the failure
it replaced.

A log that cannot be read **to the end** is the same rule one step further. A
line too long for the reader stops the reading dead rather than being set aside,
so nothing past it is seen at all — and what was read before it is still shown,
with a line after the listing saying it stops where the reading stopped rather
than where the log does. The command still exits non-zero, and `--json` carries
the same sentence in its `error` field beside the passes it did read. The reports
before such a line are ordinary records and worth having; what a reader must not
be left with is a listing that looks complete and is not.
