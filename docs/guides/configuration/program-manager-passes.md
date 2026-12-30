---
id: program-manager-passes
kind: guide
title: Configuring a program manager instance's passes
covers:
    - internal/config
    - internal/sweep
built: built
parent: agents
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-08T18:00:00Z
    reason: 'Moved out of the agents configuration guide (agents.md) to bring it under the 60 KB guide limit (splitting the agents guide, second part, yoyodyne-zr90). The section on a program manager instance''s passes is moved word for word, with an opening paragraph added and every link to it repointed.'
---
# Configuring a program manager instance's passes

Part of: overview > configuration > agents

This guide is for an operator setting up when a program manager instance is
woken, in its `triggers` block in `.yoyodyne/config.yaml`. It answers how an
instance's schedule and events wake it, how a burst of events becomes one pass,
how a late event is still carried, who may ask for a pass, and which model the
passes its triggers start ask for. Everything [the recurring tasks
guide](recurring-tasks.md) says about a firing holds of an instance's pass too.

A [program manager instance](configuration-roles.md#a-program-manager-instance) is woken the way a
recurring task is, by its own `triggers` block rather than by an entry here, and
its pass **is** a recurring-task firing: everything above holds of it unchanged.
The pause stops a pass and the intake hold does not; the claim is taken before
the first turn; an instance's pass is taken beside the pull and beside other
roles' firings, in the instance's own conversation, and where the bound on
firings in flight is reached it waits its turn by how long it has stood due like
a task's; a provider answering nobody is recorded as the wait; and every pass
ends in a durable record [`yoyo sweeps`](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found)
reads, filed under the instance's name — `yoyo sweeps --task reliability-pm` —
with the model its turns ran on. A recurring task named for a program manager
instance is refused when the file loads, because the two would share one
cadence and one record.

An instance whose lane is a standing goal audits the work that closed in its
lane against that goal on its passes, records each item it checked under
`audits` in its account, and admits a correction for a violation, at the
priority it gives or at priority 1 where it gives none, under the same bound and
duplicate check the Lead Product Manager's sweep works under; her sweep is handed those audits rather than repeating them
([the guide on reading what the recurring tasks found](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found)).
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
  it is woken by its events, and by nothing else but a request for a pass and
  work its last pass left (below).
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
found](../reading-what-the-recurring-tasks-found.md#reading-what-the-recurring-tasks-found) says how the record
names them.

**A pass with work left is followed at once.** Where an instance's last pass
ended with more to do and did not fail, its next one starts within a minute,
with no new event and no schedule due, and without the two minutes of quiet or
the `5m` minimum below. It is handed whatever events stand past the cursor, as a
scheduled pass is, and moves the cadence as one does. The rules are every recurring pass's: at most
three such starts in a row, none after one that carried nothing out, and all the
same pauses and limits ([a pass with work left](recurring-tasks.md)). An instance
with no `triggers` block is never started this way, and while epic mode is on no
instance is.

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
that failed; only a pass asked for, or one that follows a pass with work left, is
taken sooner. And while the provider is answering nobody an armed wake waits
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
the model the passes those triggers start ask for — the scheduled pass, a pass
its events wake, and one that follows at once a pass with work left — so a trial of a cheaper model for routine passes leaves every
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

It is the [`model`](recurring-tasks.md#a-tasks-own-model) key a recurring task carries, applied to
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
