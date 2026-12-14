---
id: reading-what-the-recurring-tasks-found
kind: guide
title: Reading what the recurring tasks found with yoyo sweeps
covers:
    - internal/cli/recurring.go
    - internal/runstate/sweep.go
    - internal/runstate/sweepcontinue.go
    - internal/sweep
checked_at: ff7ee5c6299366be2dc243ac7ba190a43fa32a2f
built: built
parent: conversations
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-14T07:00:00Z
    reason: "moved out of docs/operations.md into the guides folder, a piece of splitting the operations guide by reader; the first half of the section 'Reading what the recurring tasks found', up to the paragraph on the health observation each development manager and factory-flow program manager pass opens with, is moved as it was, with only its relative links fixed for the new folder, and this opening paragraph added."
---
# Reading what the recurring tasks found with yoyo sweeps

Part of: overview > conversations

This guide is for an operator reading back the passes the roles' recurring tasks made while nobody was watching. It answers how `yoyo sweeps` lists them and how far back it reads; what happens to a pass whose closing report is missing or refused, and when a pass is marked failed or partial or its role is given a fresh conversation; what each pass's header says about its model, how long it waited and ran, and the work it was handed; how its questions, findings and fixes are shown; how a program manager instance's passes appear; which writes a failed pass keeps; what marks a pass `UNTRACED`; and the open pull requests the harness itself names on a development manager's pass. What each pass is handed beyond that, and the outcomes a listing tells apart, are in [the rest of the section](../operations.md#reading-what-the-recurring-tasks-found) in the operations guide.

## Reading what the recurring tasks found

A [recurring task](configuration/recurring-tasks.md) wakes a role on a cadence to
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

**A reply without its closing report is asked once for the block alone.** The
harness quotes the block's shape in the same conversation and on the same pass,
without asking the role to repeat its work. A valid second reply records one
ordinary pass with its findings. Both replies' costs and every action and write
already recorded remain part of that pass; the request spends no work-item
budget and is outside the pass's work-turn bound. A reply that already carries
the block is never asked again, and a pass gets at most one such request, even
when it takes several work turns.

**A closing report the harness refuses is handed back once to be corrected.**
Where the block is there but the harness cannot accept it — a required field is
missing, such as the assumptions a decision under `settled` must write down —
the harness tells the role, in the same conversation and on the same pass, the
reason it refused the block, and asks for the corrected block alone, without
repeating any work. A corrected block it accepts is the pass's account, and the
record says the first one was refused and why. A corrected block that is still
refused fails the pass, and the record gives both reasons. A pass gets at most
one such request however many turns it takes, separate from the one request for
a missing report, and it is outside the pass's work-turn bound.

Every turn after a pass's first is told again what its closing report must
hold, whatever sends the pass on. If a later turn still gives no report, and an
earlier turn of the same pass gave a valid one, the pass keeps the account its
earlier turns gave: it is marked as having more to do and recorded as partial
rather than failed, what the later turn found is only in the conversation, and
every write, report and admission stands. The listing says the pass kept the
account its earlier turns gave. The same holds where a later turn, or its
request for the missing report, fails at the provider or is cut off rather
than answering: the pass keeps the earlier account as partial, and the record
names the turn that failed and why. A turn whose reply the harness refused to
carry out still fails the pass, because what failed there is the role's own
answer. It does not count toward the repeated-failure
finding, and a program manager's event cursor moves past it as after any
partial pass; it does count toward the bound below on opening a fresh conversation.

If no turn of the pass gave a valid report, the listing marks the pass **FAILED PASS**:
its findings remain unrecorded, its writes stand, and it counts toward the
repeated-failure finding watched by the factory-flow program manager and
resolved by the development manager, or by another role where the failing pass
is her own (see [the maintenance pass](supervisor-passes.md#the-supervisors-maintenance-pass)). A program manager's failed pass also keeps
its event cursor where it was. After
`execution.missing_reports_before_fresh_conversation` consecutive passes still
omit the block on some turn, failed or kept — three by default — the next pass opens a fresh conversation
for that role or program manager instance, with its normal memory and briefing.
The pass records the previous and new conversation and the reason for replacing
it, and the listing says so. The earlier conversation's durable records remain
available. A recovered report ends the count; a conversation already replaced
by another task or by the operator is reused.

Each pass's header names the model its turns ran on — the task's own
[`model`](configuration/recurring-tasks.md#a-tasks-own-model) where it names one, the role's
configured model where it does not, and the alternate where a failover answered
— and `--json` carries it as `model`. A pass recorded before passes named their
model, or one that took no turn, has none.

Under the header a pass says how long it stood due before it was taken —
`fell due at 2026-09-29T16:43:47Z and waited 1h1m0s before it was taken` — and
`--json` carries the due time as `due_at`. A pass waits while its role's
conversation is taking another pass's turns, or while every firing a session
takes at once is in flight; firings of different roles are taken side by side,
so a wait of more than a poll or two on a busy cadence is the thing to look at.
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
conversation, in order: yoyodyne-ifd.414.1 (P0) NOT TAKEN — no reason given;
yoyodyne-ab2 (P0) taken; …` — and `--json` carries it as `delivered`. The role's
account says which items it left and why in its `left` entries; an item it
neither acted on in the tracker nor named in a finding it acted on is not taken.
A pass recorded before passes carried this, and a program manager instance's
pass, which is handed no such list, say nothing about it.
`--json` carries, on each delivered item, `held_outside` where the tracker said
something outside the role holds it, `left_in_a_row` on a first item the pass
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
