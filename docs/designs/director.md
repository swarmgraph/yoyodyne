---
id: director
kind: design
title: 'The director: one person runs several separate factories on one machine as a set'
supports:
    - director-goals
built: proposed
parent: supervisor
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-22T16:21:50.577057Z
    reason: 'Writes approved amendment b612c0ea and answers the reviewer''s report on director piece 2 (yoyodyne-vzvov): the watch keeps no copy of its readings, so yoyo director status reads every factory itself each time and says whether the watch runs and which process holds its lease.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-22T16:21:50.577057Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6607, for document-6607.1 under the automatic approval policy
---
# The director

Part of: overview > supervisor

Serves the director goal in [the director goals](../product/director-goals.md): one person runs several separate factories on one machine through one director, which shows the state of all of them in one place, tells the operator when one stops, brings the operator one list of the decisions waiting on them, and coordinates a change that spans several products so that its parts land in an order that keeps those products working together. Each factory keeps its own intent, roles, tracker and approvals. It answers the design item for the director (yoyodyne-47vxq.2), in the director epic (yoyodyne-47vxq).

The standing goals apply throughout: everything the director shows is in ordinary words, and every decision named here belongs to a role or to the director's own code, never put to the operator for approval. The director approves nothing on anybody's behalf.

This is not [project groups](project-groups.md). A group shares one statement of intent and one set of management roles. The factories here share neither, and nothing in this design moves a factory's intent, roles, tracker or approvals.

## What the operator decided, and what this design decides

The operator decided, on December 21, 2026: the director is one thin layer over separate factories; each factory keeps its own supervisor, watch and tracker server; the director acts on a factory only through that factory's own commands; an AI model runs it; the main case is one change that spans several services; and each service says how to tell its part is done, by a command that shows whether the change is live, by a person recording the release, or, only for a service marked that way, by its change having merged.

The operator's assistant proposed a list of further points. This design takes each as follows:

- **A small store of the director's own, holding only changes that span products.** Taken, as files rather than a second tracker (section 6).
- **The director asks each factory's Lead Product Manager for that factory's part, and she admits it or pushes back.** Taken (section 7).
- **An item held behind a part in another factory by that factory's own code.** Taken, but not through the tracker's `external:<project>:<capability>` form (section 8 says why).
- **Watching and alerting are plain code needing no provider.** Taken (sections 2 and 3).
- **The AI director is woken only when something changes.** Taken (section 9).
- **It never approves, changes a goal, runs an epic command or deploys.** Taken, and enforced by what the director is given, not by its instructions (section 9).
- **One machine only, nothing about one factory's product sent to another machine.** Taken (section 10).
- **First piece: a status view across the factories, with health checks and the alert.** Taken: build pieces 1 and 2.

## 1. What the director is

The director is two things on the operator's machine:

- **The director's watch**, a long-running process of plain code started by `yoyo director start` and kept running by its own launch agent on macOS. It reads every factory, alerts, gathers the decisions waiting on the operator, and wakes the AI director when something changes. It asks no provider anything.
- **The AI director**, a conversation the watch runs through the same provider adapter the factories use, for changes that span products. It is woken by the watch and by the operator's messages, and never runs on a clock.

Its files sit at the top of the machine home, as `director/`, beside `projects/`, because no single project owns them. The [machine home](machine-home.md) design is revised to list it once this design lands.

A factory is a project directory under `projects/` in the machine home, as `yoyo project list --json` names them. The director covers every listed project by default; its configuration, `director/config.yaml`, may leave a project out by its id. A factory needs nothing new to be covered: no setting, no process, no grant.

**One watch per machine.** The watch holds a lease in `director/`, as the supervisor holds one per product. A second start is refused, naming the process that holds it. It moves onto a new build the way the supervisor does, through the same code that notices its binary has been replaced and re-executes into it.

**The watch sits outside every factory's supervisor** on purpose: its first job is to notice that a supervisor has stopped, which a process that the supervisor runs cannot do.

## 2. Reading each factory

The watch reads each factory once a minute, at most four at once, through the factory's own commands and nothing else:

- **Its standing:** `yoyo status --json` for that project, run with the binary that factory's supervisor is started from, and given that factory's configuration path. A factory developing its own harness runs a binary it built itself; reading it with that binary means the reader and the records it reads were built together.
- **Whether its supervisor is alive:** from the same command's report on the supervisor and its services.

**Which binary.** The binary and the configuration path come from the factory's launch agent, the file setup installs in the user's `Library/LaunchAgents` under the label `com.yoyodyne.supervisor.<project id>`. Its program arguments are the binary followed by `start --foreground --config <path>`. The director takes the first argument as the binary and the value after `--config` as the configuration path, and reads nothing else from that file; the environment the file carries is never read, copied or shown. Reading this file is not acting on the factory: it lies outside the factory's state directory, and it only chooses which binary runs the factory's own command.

- Where a factory has no launch agent, the director runs the command with its own binary and the factory's block says so, in the words "read with the director's own binary: this factory has no launch agent".
- Where the launch agent names a binary that no longer exists, or names no `--config` path, the factory is Not readable, with that reason and the path it named. The director never falls back to its own binary quietly in that case, because the file says which binary the factory expects.

The supervisor's own record was rejected as the source. It holds a process id and the builds the supervisor runs and has installed, but no path to a binary, and it lives in the factory's state directory, which the director never opens. A factory reporting its binary through one of its own commands was rejected too, because the director needs a binary to run that command in the first place.

One limit is accepted and stated: a supervisor someone started by hand from a different binary than its launch agent names is read with the launch agent's binary. Its status still comes from the factory's own command, only possibly built from a different revision than the running supervisor.

Each read has a time limit of 30 seconds. A read that fails, times out or returns something the watch cannot parse makes that factory's entry say so in plain words, with the error, and never makes the factory read as healthy. The watch never opens a factory's state directory, tracker store or tracker server itself. That is the operator's decision that the director acts only through each factory's commands, and it is also what keeps the read model invariant: every number the director shows is one the factory's own read model produced, as [the read model invariant](../decisions/invariants/surfaces-project-one-read-model.md) requires. The director adds only facts about the machine, such as which factories it could not read and which binary it read each with.

A factory is in exactly one of these states, judged in this order:

1. **Not readable**: its status command failed or timed out, or its launch agent names a binary that does not exist.
2. **Stopped**: no supervisor is running for it.
3. **Paused**: the operator's pause is set, or the factory has paused on its provider (not logged in, or out of usage).
4. **Stuck**: its own stall reading says nothing has moved, or a service the supervisor runs is left down.
5. **Working** or **Idle**, as its own Running and Working lines say.

`yoyo director status` prints one block per factory: its id, its state in words, its four status lines in their brief form exactly as the factory prints them, when it was read, and, where it was read with the director's own binary, the line saying so. `--json` carries the same with each factory's whole `status --json` under it and the binary path each was read with.

**The command reads every factory itself, each time it runs.** It reads them the same way the watch does, at most four at once under the same time limit, and it never depends on the watch. The watch keeps no copy of its readings. What it keeps is `alerts.json` (section 3), the last state it told the operator about for each factory, and the command never shows that as a factory's status. Above the blocks, the command says whether the watch is running: where it is, which process holds the watch's lease, by its process id and when it started; where it is not, a line saying the watch is not running and that every factory was read just now. `--json` carries the same as fields.

Showing what the watch last read was rejected. A stored copy of each factory's standing is a second record that can disagree with the factory's own commands, and it can be up to a minute old; reading afresh costs at most a few seconds for a handful of factories. A later piece that needs the watch's readings kept, for example to show how a factory's state changed over a day, has to be ruled in this design first, naming the file in `director/`, what it holds and how long it is kept, before it is built.

## 3. Telling the operator when a factory stops

The watch keeps, in `director/alerts.json`, the last state it told the operator about for each factory. When a factory enters Not readable, Stopped, Paused or Stuck, and stays in it for two readings in a row, the watch tells the operator once; when it leaves that state for Working or Idle, it says so once. While a factory stays in one of those states, the reminder is repeated every four hours, no more often.

The message is one line: the factory's id, its state, since when (local time with the zone named), and the command that shows more, `yoyo director status`. It carries nothing about the product's work.

On macOS the message is a desktop notification from the watch's own process. Where the operator gives the director a Slack incoming webhook in its configuration, the same line is posted there too; the webhook is the operator's credential, kept only in the director's configuration, and is never shown. Telling the operator needs no provider, so it works when the provider login has lapsed, which is exactly when every factory stops at once. In that case the watch sends one message naming every factory that paused for it, rather than one per factory.

Two readings rather than one keep a factory moving onto a new build, which stops its scheduler for a moment, from raising an alert. A move that runs past its own limit is reported by the factory as Stuck and is alerted then.

**Why `alerts.json` needs none of the four lists.** The file outlives the watch's process, and the four-hour reminder repeats something on a clock, so [the waiting records invariant](../decisions/invariants/new-waiting-records-need-a-ruling.md) asks why none of its four lists fits. None does, for three reasons. First, each of the four lists lives inside one factory and is about that factory's own boundaries, runs, held checks or picks, while the watch sits outside every factory and must keep working when a factory's supervisor, scheduler and follow-up store have all stopped, which is the case it exists to report. Second, the file holds nothing back: no work, run, item or intake waits on it, and nothing is owed through it. A stopped factory is already recorded where it belongs, by that factory's own status and its own lists, and the watch only reads that. Third, the file records only what the operator has already been told, one entry per factory: the state, when it began, and when he was last told. Losing it costs at most one repeated message, and it can never hide a stop, because after a restart the watch reads every factory again before telling anyone.

The reminder adds no new check: the watch reads every factory every minute anyway, and the four-hour rule decides only whether a reading already taken is told again. The file has one writer, the watch, which holds the one lease per machine and writes the file whole through the harness's checked state writer. Build piece 3 keeps the last count of each factory's waiting decisions as one more field in the same entry, written the same way, and this ruling covers it. Any other writer to the file, or any other file of this kind in `director/`, needs its own ruling.

## 4. One list of the decisions waiting on the operator

`yoyo director waiting` prints every entry each factory's own status puts under `standing.needs_human`, grouped by factory, each with its reason from the operator's closed list exactly as the factory gives it, and the command that takes the decision in that factory. The dashboard of each factory takes its decisions as it does today. The director lists them; it never takes one, and it has no command that would.

The watch also counts these. When a factory's list grows, the operator is told once, in the same way as section 3, naming the factory and how many decisions wait. A growing list is the one case the watch tells him about something other than a stop, because it is the one other thing that waits on him alone.

## 5. Updating every factory together

`yoyo director update` asks every covered factory, through its own command, to take up the newest build, and then shows each factory's progress until each is on the new build or has failed to move.

Each factory moves exactly as it does today: its scheduler winds down, starting nothing new and waiting out the runs it has in flight, then moves onto the new build itself, and the supervisor moves the other services. So each factory finishes its running work first, within the limit its own design sets, and nothing new is needed inside a factory to move it. Where a factory has no command a person can type for the request a program manager already makes to take up a new build, build piece 4 adds one; the director never signals a factory's processes itself.

The factories move at the same time, not one after another: each winds down independently, and moving them in turn would hold the last one back by the sum of all the others' runs. A factory that is cutting a release refuses the request as it does today, and the director prints that refusal and moves the others.

For a factory that runs a binary it built itself, the newest build is its own, and the request only asks it to take that up. The director never builds or installs a binary for a factory.

## 6. A change that spans products

The AI director keeps one record for each change that spans products, as a file in `director/changes/`, named by an id the director gives it. The record holds:

- the purpose, in the operator's words, as he gave it to the director;
- the agreed interface between the products, as text of at most 8 KiB;
- one part per product, each naming the factory, what that part must do, the item the factory admitted for it once there is one, and whether it was declined and why;
- the order: for each part, which other parts must be done before it starts;
- when the record was opened and each time it changed, with why.

The record holds no copy of any part's progress. Whether a part's item is open, running, landed or live is read from its factory each time it is needed (section 8), because a copy would disagree with the factory without anything noticing.

This is a new record of what is still owed, so [the waiting records invariant](../decisions/invariants/new-waiting-records-need-a-ruling.md) asks why none of its four lists fits. They do not fit because each of them lives inside one factory, and a change that spans products must belong to none of them: putting it in one factory's tracker would make that factory the owner of the others' order. The record is written only by the director's own code, through the harness's checked state writer, and is read by `yoyo director changes`, which lists every open change with each part's state read live.

A second tracker for the director, with its own server, was rejected: it would be a third process per machine to keep alive, its ready and blocked logic would be unused because progress is read from the factories, and it would be one more store a lapsed provider login or a crash could leave half written.

## 7. Asking a factory for its part

The director asks a factory for a part by filing a report in that factory, addressed to its Lead Product Manager, through a new command in the factory, `yoyo part ask`. The report says it comes from the director, names the change, and carries the purpose, what this factory's part must do, the agreed interface or the part of it this factory needs, and which parts in other factories must be done first. It is at most 4 KiB, the report store's limit; a request that does not fit is refused at the director, which splits or shortens it.

The Lead Product Manager handles it as she handles any report addressed to her. She admits an item against her own goals, recording the mapping to the item she created, or she declines with her reason. Design and breakdown stay in her factory: her architect designs the part and her development manager splits it. If her goals do not admit the work, she declines it; the director never changes a goal and cannot.

The director reads her handling back with the factory's own report read command, in `--json`, and records in the change which item was admitted or why the part was declined. A declined part is put to the operator by the AI director in its conversation, saying which factory declined and why, because only he can decide whether the change should go on without it or a factory's goals should change; a change of a factory's goals is then his and that factory's Lead Product Manager's, never the director's.

A report rather than a message into her conversation was chosen because a report addressed to a role stays in front of her on every pass until she records what became of it, and its handling is the record the director reads back. Intake rules were rejected because a rule alone says what the work is, and a part's work comes from the change.

## 8. Done for a part, and holding an item behind a part in another factory

**Done.** Each factory says in its own configuration how to tell that a landed change is live, under `release`:

- `live_check`: a command, run without a shell, from a temporary directory, with the landed commit in the environment as `YOYO_COMMIT`. It exits 0 when that commit, or a later one, is live; 1 when it is not yet; anything else is a failed check. It has a time limit of 60 seconds.
- `person`: a person records that the change is live, through the harness's one existing way of recording a step only a person can take (`yoyo gate record`), naming the item.
- `merged`: the change is live once it has landed on the target branch.

A factory with no `release` setting counts as `person`, because the operator decided that merged is enough only for a service marked that way.

The factory answers `yoyo item live <item> --json` with one of: not landed, landed and not live, live, or the check failed, with the commit and when it was judged. It keeps the last answer for each item for five minutes, so several readers asking at once run the check once. That kept answer is a cache, not a record of waiting work.

**A part is done** when its factory says its item is live. The director never judges this itself.

**Holding an item behind a part in another factory.** An item that must wait declares it in its own description, with a marker naming the other factory and the item there: `waits-on-factory: <project>:<item>`. The marker is read only from the description, never from the notes, as the marker for a step only a person can take is.

When the factory picks its next work, an item with such a marker is not ready until the other factory answers `yoyo item live` with live. The pick runs that command with the other factory's own binary, as section 2 does. The reason the item was passed over is recorded in the existing list of reasons a pick records for ready work it did not start, naming the other factory and item. That adds one entry to one of the four lists, so it meets the waiting records invariant without a new record. When the other factory cannot be read, the item stays held and the reason says the other factory could not be read: an unreadable factory never releases an item.

So the order holds when the director is down, stopped or logged out, because each factory's own code holds it. The director asks for the marker in its request (section 7). After the item is admitted, the director reads the item and, if the marker is missing, files one more report to that Lead Product Manager saying so.

The tracker's `external:<project>:<capability>` dependency was rejected. Nothing in the harness reads it today, it needs the other project's tracker store to be reachable by the tracker's own command, which is untested where each factory runs its own tracker server, and it would make one factory's readiness depend on another factory's tracker server being up. It would also say only that an item closed, while the operator decided that done means live.

## 9. The AI director

The watch starts the AI director's turn only when one of these happens: the operator sends it a message (`yoyo director chat`), a part's state changes (admitted, declined, landed, live, or its check failed), or a factory that holds a part of an open change enters or leaves a state section 3 alerts on. Events within ten minutes of each other are put to it in one turn. With no open change and no message, it is never woken.

Its model is set in `director/config.yaml`; the default is the most capable model the factories' accounts offer, which is Opus 5.5 (`claude-opus-5-5`) today. It uses the machine's provider accounts, as every factory does. What each turn spends is recorded in `director/` and shown by `yoyo director status` per turn and in total, so its cost is visible like any factory's.

What it can do is exactly the tools the watch gives it:

- read each factory's status, an item, and a report, through the factory's own commands;
- read and write the change records;
- ask a factory for a part (`yoyo part ask`) and file the follow-up report of section 8;
- say something to the operator in its conversation.

It is given no tool that approves anything, changes a goal or any other document, runs an epic command, deploys, starts or stops a factory, or writes a factory's tracker. Those limits are what it is given, not what its instructions ask of it, so no configuration and no instruction can widen them, as [the configuration invariant](../decisions/invariants/configuration-never-grants-authority.md) requires. A deploy stays the operator's explicit approval inside the factory that deploys, as the operations goals say; the director only reads, through `yoyo item live`, whether the change is live.

## 10. One machine, and what crosses between factories

The director runs on one machine and reads only the factories in that machine's home. It sends nothing to another machine except its own provider calls, which carry what any factory's calls carry, and the alert line of section 3, which names a factory and its state and nothing of its work.

One factory learns about another's product only through what the director puts in a request: the purpose, the interface, and the order. That is the point of the director. It never copies one factory's documents, reports or items into another.

## 11. What happens on a restart, and what is mended

- **The watch restarts:** it reads every factory again before alerting, and compares with `alerts.json`, so a restart does not repeat an alert or miss one that happened while it was down.
- **The AI director's turn is cut off:** the change records are written one at a time through the checked writer, so a record is either as it was or as written. The next turn starts from the records, not from the conversation.
- **A factory moves or is renamed:** the director follows `yoyo project list --json` each reading. A change whose part names a factory that is no longer listed says so in `yoyo director changes` and to the AI director, which tells the operator.
- **A part's item is closed without landing, or deleted:** the factory's `yoyo item live` answers not landed, and the AI director tells the operator; it does not ask for a new part on its own.

Nothing exists yet, so there are no broken records to mend.

## Alternatives rejected

- **The director as a role inside one factory.** That factory's supervisor going down would take the director with it, which is the case it most needs to report, and one factory would hold the others' order.
- **Reading a factory's state files directly.** It would be faster, but it ties the director to every factory's private format and breaks the operator's decision that it acts only through a factory's commands.
- **An AI model watching the factories.** A lapsed provider login stops every factory and the AI at once, so the one moment the operator most needs telling is the one it could not tell him.
- **One list of decisions the director takes itself.** Taking a decision is the operator's act in the factory it belongs to; a second place to take it would be a second record of one act.
- **Moving factories onto a new build one after another.** It holds the last factory back by the time every other factory spends winding down.

## What is enforced in code

- The director reads and acts on a factory only by running that factory's own commands; no director code opens a factory's state directory, tracker store or tracker server.
- The AI director's tools are exactly those listed in section 9; none approves, changes a document or goal, runs an epic command, deploys, starts or stops a factory, or writes a factory's tracker.
- Alerting runs with no provider and no AI call.
- An item carrying `waits-on-factory` is never ready until the other factory answers live, and an unreadable factory never releases it.
- A factory with no `release` setting counts as needing a person to record the release.
- One watch per machine, by its lease.

Once build piece 6 lands, the architect writes the first rule above as an invariant, because a later change inside a factory could take a shortcut into another factory's files while its own work is correct.

## What a reviewer can check

- With two factories, one stopped: `yoyo director status` shows it as Stopped and the other as it is, with each factory's lines exactly as its own `yoyo status` prints them in brief.
- A factory whose status command times out is shown as Not readable with the error, never as healthy.
- With the provider logged out, the watch sends one desktop notification naming every factory that paused, and no provider is called.
- A factory that stops for one reading and comes back raises no alert; one that stays stopped for two raises one, and its recovery raises one more.
- `yoyo director waiting` lists each factory's waiting decisions with their reasons and commands, and offers no way to take one.
- `yoyo director update` asks every factory to move at once, and a factory cutting a release is reported as refusing while the others move.
- `yoyo item live` answers each of the four states for a factory set to `live_check`, `person` and `merged`, and a factory with no setting needs a person's record.
- An item with `waits-on-factory` is passed over, with a reason naming the other factory, until the other item is live; with the other factory unreadable it stays passed over.
- A request made with `yoyo part ask` reaches the Lead Product Manager as a report addressed to her; her handling is read back and recorded in the change.
- The AI director, given an instruction to approve a document, has no tool to do it.

## Build pieces, for the Lead Product Manager to admit under the director goal

Each is expected at about 300 to 600 changed lines.

1. **The status view across factories.** `yoyo director status` and `--json`: every project from `yoyo project list --json`, each read through its own `yoyo status --json` with its supervisor's binary, the five states of section 2, time limits, and Not readable for a failed read.
2. **The watch and the alert.** `yoyo director start` and `stop`, its launch agent, its lease, reading every minute, `alerts.json`, the desktop notification, one message when the provider login lapses for every factory at once, and the optional Slack webhook. Pieces 1 and 2 together are the first thing the epic delivers.
3. **One list of waiting decisions.** `yoyo director waiting`, and the alert when a factory's list grows.
4. **Updating together.** `yoyo director update`, and a command in each factory for the request to take up a new build where it has none.
5. **Done for a part.** The `release` setting, `yoyo item live`, the live check run with its limits, the person's record through the existing command, and the five-minute kept answer.
6. **Holding an item behind a part in another factory.** The `waits-on-factory` marker, the pick reading the other factory's `yoyo item live`, and the reason recorded and shown.
7. **Change records and asking for a part.** `director/changes/`, `yoyo director changes`, `yoyo part ask` in each factory, and reading the handling back.
8. **The AI director.** `yoyo director chat`, waking on events, its tools and nothing else, its model setting, and its spend recorded and shown.
9. **A validation with two factories on one machine**, covering every check under What a reviewer can check.

Piece 1 comes first; 2, 3 and 4 need it. Piece 6 needs 5. Piece 7 needs 1. Piece 8 needs 5, 6 and 7. Piece 9 comes last.

## Documents this changes

- [The machine home](machine-home.md) gains `director/` in its list of what sits at the top of the home. The architect writes that revision once this design lands.
- [The supervisor part](../parts/supervisor.md) gains a line linking down to this design.
