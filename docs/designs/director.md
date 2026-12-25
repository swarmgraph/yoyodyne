---
id: director
kind: design
title: 'The director: one person runs several separate factories on one machine as a set'
supports:
    - director-goals
built: partly built
parent: supervisor
status: active
revision: 14
changed:
    action: amended
    by: architect
    at: 2026-12-25T10:23:51.33315Z
    reason: Reports f362e673 (product manager) and f704c3f4 (reviewer) say the build-piece list disagrees with section 2's five-minute reading and section 12's five-minute tree read limit, and report 5d449926 (harness) says the director epic (yoyodyne-47vxq) quotes internal/cli/director.go, which only the previous revision's header named. This revision corrects piece 2, gives piece 10 its five-minute limit (TreeReadLimit = ReadLimit in internal/director/director.go at 56ea04fe), marks piece 9 on main (scripts/director, landed under yoyodyne-z4e2z), adds piece 11 for the admitted five-minute reading item (yoyodyne-fu9h9), and names internal/cli/director.go. Sections 3 and 12 still carry 'every minute' and 'that minute' and are revised next.
approved:
    policy: approvals.designs
    revision: 14
    by: harness
    at: 2026-12-25T10:23:51.33315Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7013, for document-7013.1 under the automatic approval policy
---
# The director

Part of: overview > supervisor

Serves the director goal in [the director goals](../product/director-goals.md): one person runs several separate factories on one machine through one director, which shows the state of all of them in one place, tells the operator when one stops, brings the operator one list of the decisions waiting on them, and coordinates a change that spans several products so that its parts land in an order that keeps those products working together. Each factory keeps its own intent, roles, tracker and approvals. It answers the design item for the director (yoyodyne-47vxq.2), in the director epic (yoyodyne-47vxq), and the item for one view of every factory's document tree (yoyodyne-hn8o7).

The standing goals apply throughout: everything the director shows is in ordinary words, and every decision named here belongs to a role or to the director's own code, never put to the operator for approval. The director approves nothing on anybody's behalf.

This is not [project groups](project-groups.md). A group shares one statement of intent and one set of management roles. The factories here share neither, and nothing in this design moves a factory's intent, roles, tracker or approvals.

## What the operator decided, and what this design decides

The operator decided, on December 21, 2026: the director is one thin layer over separate factories; each factory keeps its own supervisor, watch and tracker server; the director acts on a factory only through that factory's own commands; an AI model runs it; the main case is one change that spans several services; and each service says how to tell its part is done, by a command that shows whether the change is live, by a person recording the release, or, only for a service marked that way, by its change having merged.

On December 22, 2026 he added that nothing built now should rule out reaching factories that run on other machines later, over a connection such as HTTPS or SSH, while nothing for that is built now. Section 12 says how the design leaves room for it. The same day he asked to be able to look at the document trees of every factory on the machine sooner, and for one dashboard process serving every factory. Section 13 rules the first; the second has a design of its own, whose first page is the view section 13 describes.

The operator's assistant proposed a list of further points. This design takes each as follows:

- **A small store of the director's own, holding only changes that span products.** Taken, as files rather than a second tracker (section 6).
- **The director asks each factory's Lead Product Manager for that factory's part, and she admits it or pushes back.** Taken (section 7).
- **An item held behind a part in another factory by that factory's own code.** Taken, but not through the tracker's `external:<project>:<capability>` form (section 8 says why).
- **Watching and alerting are plain code needing no provider.** Taken (sections 2 and 3).
- **The AI director is woken only when something changes.** Taken (section 9).
- **It never approves, changes a goal, runs an epic command or deploys.** Taken, and enforced by what the director is given, not by its instructions (section 9).
- **One machine only, nothing about one factory's product sent to another machine.** Taken as today's limit (section 10), with room left for other machines later (section 12).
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

The watch reads each factory every five minutes, at most four at once, through the factory's own commands and nothing else:

- **Its standing:** `yoyo status --json` for that project, run with the binary that factory's supervisor is started from, and given that factory's configuration path. A factory developing its own harness runs a binary it built itself; reading it with that binary means the reader and the records it reads were built together.
- **Whether its supervisor is alive:** from the same command's report on the supervisor and its services.

Every read, and every other command the director or a factory's pick runs in another factory, goes through the one way of reaching a factory that section 12 describes.

**How often, and why five minutes.** Ruled on December 25, 2026, from the developer's report on the slow tracker listings item (yoyodyne-ifd.428.126.4.43). This design first said once a minute. A healthy factory's `yoyo status --json` takes one to two minutes and costs its tracker store a few seconds of work, and the factory's own tracker call record counted about 132 status readings an hour, around the clock, of which the director's watch made sixty for each factory. Reading that often keeps the store busy enough for the factory's own listings to queue behind it, which slows the work the director exists to watch. So:

- A factory's next reading starts five minutes after its previous reading ended, never while one is still running, so a slow factory is read less often rather than twice at once.
- A factory whose latest reading put it in Not readable, Stopped, Paused or Stuck, where the reading before put it in Working or Idle, is read again one minute after that reading ended, instead of five. That is the second of the two readings in a row section 3 asks for before telling the operator, so a stopped factory is reported about one minute after it is first seen, as before, and only the first sighting can come later.
- `yoyo director status` and the other commands a person runs still read every factory afresh each time they run, as below; the five minutes is the watch's alone.

This makes the watch's own cost twelve readings an hour for each factory instead of sixty. The price is that a factory that stops can go unseen for up to five minutes plus one reading before the watch first sees it, which is still well inside the same afternoon, and the four-hour reminder of section 3 is unchanged. The interval is fixed in code rather than configured: it is set by what a status reading costs a factory, which is the same for every factory on the machine.

**Naming who ran `yoyo status`.** A factory's tracker call record names, for each slow call, who it was for, by the words a caller hands to `OnBehalfOf` in `internal/beads/client.go`. `yoyo status` hands none today, so its calls are recorded with no caller, and the report could not tell the director's readings from any other. From this ruling, `yoyo status` names its tracker calls with the text of the environment variable `YOYO_ON_BEHALF_OF` where it is set and not empty, and otherwise with the words "yoyo status, with no caller named". The director sets it on every status reading it makes through the one way of reaching a factory: "the director's watch" for the watch, and the command's own name, such as "yoyo director status", for a command a person ran. The value is only words for a record a person reads; nothing decides anything on it, and it is never a credential.

An environment variable rather than an option on the command line, because the director runs each factory's own binary, which may be older than the director's: an older binary refuses an option it does not know, and the factory would read as Not readable, while it ignores an environment variable it does not know.

**Building it** is one piece of about 250 changed lines with its tests, in the watch's loop in `internal/director`, in `Reach` and `Command` in `internal/director/reach.go`, which set the variable, and in `internal/cli/status.go`, which reads it. Tests: a factory read at one moment is not read again until five minutes after that reading ended; one whose reading still runs is not read a second time; one that has just turned Stopped is read again after one minute and alerted after that second reading; a status reading the director makes carries the watch's words in the factory's tracker call record, and one with no variable set carries "yoyo status, with no caller named"; an older binary given the variable still answers. It comes after the slow status read fix (yoyodyne-3iqbz), which it builds on, and is listed among the build pieces as a later revision of that list.

Rejected: keeping one reading a minute and making `yoyo status` cheaper instead, because making it cheaper is the factory's own work under the slow listings item and the director still needs nothing like sixty readings an hour; reading only whether the supervisor is alive between full readings, because that needs either a second command in every factory or a look into its state directory, which the operator ruled the director never takes; letting the operator set the interval, because it measures a factory's cost, not a preference.

**Which binary.** The binary and the configuration path come from the factory's launch agent, the file setup installs in the user's `Library/LaunchAgents` under the label `com.yoyodyne.supervisor.<project id>`. Its program arguments are the binary followed by `start --foreground --config <path>`. The director takes the first argument as the binary and the value after `--config` as the configuration path, and reads nothing else from that file; the environment the file carries is never read, copied or shown. Reading this file is not acting on the factory: it lies outside the factory's state directory, and it only chooses which binary runs the factory's own command.

- Where a factory has no launch agent, the director runs the command with its own binary and the factory's block says so, in the words "read with the director's own binary: this factory has no launch agent".
- Where the launch agent names a binary that no longer exists, or names no `--config` path, the factory is Not readable, with that reason and the path it named. The director never falls back to its own binary quietly in that case, because the file says which binary the factory expects.

The supervisor's own record was rejected as the source. It holds a process id and the builds the supervisor runs and has installed, but no path to a binary, and it lives in the factory's state directory, which the director never opens. A factory reporting its binary through one of its own commands was rejected too, because the director needs a binary to run that command in the first place.

One limit is accepted and stated: a supervisor someone started by hand from a different binary than its launch agent names is read with the launch agent's binary. Its status still comes from the factory's own command, only possibly built from a different revision than the running supervisor.

Each read has a time limit of five minutes, the limit section 12 sets for a status read, where every caller's limit and the reason for it are given. Section 12 also says what a person sees while a read is slow and what the watch does with a slow read. A read that fails, times out or returns something the watch cannot parse makes that factory's entry say so in plain words, with the error, and never makes the factory read as healthy. The watch never opens a factory's state directory, tracker store or tracker server itself. That is the operator's decision that the director acts only through each factory's commands, and it is also what keeps the read model invariant: every number the director shows is one the factory's own read model produced, as [the read model invariant](../decisions/invariants/surfaces-project-one-read-model.md) requires. The director adds only facts about the machine, such as which factories it could not read and which binary it read each with.

A factory is in exactly one of these states, judged in this order:

1. **Not readable**: its status command failed or timed out, or its launch agent names a binary that does not exist.
2. **Stopped**: no supervisor is running for it.
3. **Paused**: the operator's pause is set, or the factory has paused on its provider (not logged in, or out of usage).
4. **Stuck**: its own stall reading says nothing has moved, or a service the supervisor runs is left down.
5. **Working** or **Idle**, as its own Running and Working lines say.

`yoyo director status` prints one block per factory: its name, its state in words, its four status lines in their brief form exactly as the factory prints them, when it was read, and, where it was read with the director's own binary, the line saying so. `--json` carries the same with each factory's whole `status --json` under it and the binary path each was read with. That path is shown, never kept.

**The command reads every factory itself, each time it runs.** It reads them the same way the watch does, at most four at once under the same time limit, and it never depends on the watch. The watch keeps no copy of its readings. What it keeps is `alerts.json` (section 3), the last state it told the operator about for each factory, and the command never shows that as a factory's status. Above the blocks, the command says whether the watch is running: where it is, which process holds the watch's lease, by its process id and when it started; where it is not, a line saying the watch is not running and that every factory was read just now. `--json` carries the same as fields.

Showing what the watch last read was rejected. A stored copy of each factory's standing is a second record that can disagree with the factory's own commands, and it can be up to five minutes old. Reading afresh costs what each factory's own status command costs, which was measured at one to two minutes for a healthy factory (yoyodyne-3iqbz), with four factories read at once; the command says which factories are still being read while it waits, as section 12 describes. A later piece that needs the watch's readings kept, for example to show how a factory's state changed over a day, has to be ruled in this design first, naming the file in `director/`, what it holds and how long it is kept, before it is built.

## 3. Telling the operator when a factory stops

The watch keeps, in `director/alerts.json`, the last state it told the operator about for each factory, keyed by the factory's name as section 12 writes it. When a factory enters Not readable, Stopped, Paused or Stuck, and stays in it for two readings in a row, the watch tells the operator once; when it leaves that state for Working or Idle, it says so once. While a factory stays in one of those states, the reminder is repeated every four hours, no more often.

The message is one line: the factory's name, its state, since when (local time with the zone named), and the command that shows more, `yoyo director status`. It carries nothing about the product's work.

On macOS the message is a desktop notification from the watch's own process. Where the operator gives the director a Slack incoming webhook in its configuration, the same line is posted there too; the webhook is the operator's credential, kept only in the director's configuration, and is never shown. Telling the operator needs no provider, so it works when the provider login has lapsed, which is exactly when every factory stops at once. In that case the watch sends one message naming every factory that paused for it, rather than one per factory.

Two readings rather than one keep a factory moving onto a new build, which stops its scheduler for a moment, from raising an alert. A move that runs past its own limit is reported by the factory as Stuck and is alerted then.

**Why `alerts.json` needs none of the four lists.** The file outlives the watch's process, and the four-hour reminder repeats something on a clock, so [the waiting records invariant](../decisions/invariants/new-waiting-records-need-a-ruling.md) asks why none of its four lists fits. None does, for three reasons. First, each of the four lists lives inside one factory and is about that factory's own boundaries, runs, held checks or picks, while the watch sits outside every factory and must keep working when a factory's supervisor, scheduler and follow-up store have all stopped, which is the case it exists to report. Second, the file holds nothing back: no work, run, item or intake waits on it, and nothing is owed through it. A stopped factory is already recorded where it belongs, by that factory's own status and its own lists, and the watch only reads that. Third, the file records only what the operator has already been told, one entry per factory: the state, when it began, and when he was last told. Losing it costs at most one repeated message, and it can never hide a stop, because after a restart the watch reads every factory again before telling anyone.

The reminder adds no new check: the watch reads every factory every minute anyway, and the four-hour rule decides only whether a reading already taken is told again. The file has one writer, the watch, which holds the one lease per machine and writes the file whole through the harness's checked state writer. Build piece 3 keeps the last count of each factory's waiting decisions as one more field in the same entry, written the same way, and this ruling covers it. Any other writer to the file, or any other file of this kind in `director/`, needs its own ruling.

## 4. One list of the decisions waiting on the operator

`yoyo director waiting` lists, for each factory, the entries its own status puts under `standing.needs_human` that wait on the operator. Those are the entries the factory names him as the owner of, each with its reason from the operator's closed list exactly as the factory gives it, and the entries where a role has decided and he has to type the command, each with what the factory says to type. Each entry is shown with the command that takes the decision in that factory. The factory's other entries, which wait on one of its roles, are not listed: one line under the factory says how many there are. `yoyo director waiting --all` lists those too, each naming the role the factory says it waits on. `yoyo director waiting --json` carries every entry, each marked as the operator's or not. The dashboard of each factory takes its decisions as it does today. The director lists them; it never takes one, and it has no command that would.

Listing every entry was the first version. The item that trimmed the list to the operator's entries (yoyodyne-8ihj9) changed it, because one factory listed 87 entries that were not the operator's, and they buried the few that were. That is the opposite of one list of the decisions waiting on him. Leaving the other entries out with no trace was rejected, because the count tells him a factory's roles have work waiting without asking him to read it. A second command for the other entries was rejected, because one command with one option is less to learn.

The watch also counts the entries that wait on the operator. When that count grows for a factory, the operator is told once, in the same way as section 3, naming the factory and how many decisions wait on him. A growing list is the one case the watch tells him about something other than a stop, because it is the one other thing that waits on him alone. Entries that wait on a role are never counted toward it.

## 5. Updating every factory together

`yoyo director update` asks every covered factory, through its own command, to take up the newest build, and then shows each factory's progress until each is on the new build or has failed to move.

Each factory moves exactly as it does today: its scheduler winds down, starting nothing new and waiting out the runs it has in flight, then moves onto the new build itself, and the supervisor moves the other services. So each factory finishes its running work first, within the limit its own design sets, and nothing new is needed inside a factory to move it. Where a factory has no command a person can type for the request a program manager already makes to take up a new build, build piece 4 adds one; the director never signals a factory's processes itself.

The factories move at the same time, not one after another: each winds down independently, and moving them in turn would hold the last one back by the sum of all the others' runs. A factory that is cutting a release refuses the request as it does today, and the director prints that refusal and moves the others.

For a factory that runs a binary it built itself, the newest build is its own, and the request only asks it to take that up. The director never builds or installs a binary for a factory.

## 6. A change that spans products

The AI director keeps one record for each change that spans products, as a file in `director/changes/`, named by an id the director gives it. The record holds:

- the purpose, in the operator's words, as he gave it to the director;
- the agreed interface between the products, as text of at most 8 KiB;
- one part per product, each naming the factory by its name as section 12 writes it, what that part must do, the item the factory admitted for it once there is one, and whether it was declined and why;
- the order: for each part, which other parts must be done before it starts;
- when the record was opened and each time it changed, with why.

The record holds no copy of any part's progress. Whether a part's item is open, running, landed or live is read from its factory each time it is needed (section 8), because a copy would disagree with the factory without anything noticing. It holds no path, binary, launch agent or process id of any factory either: those are found afresh each time the factory is reached (section 12).

This is a new record of what is still owed, so [the waiting records invariant](../decisions/invariants/new-waiting-records-need-a-ruling.md) asks why none of its four lists fits. They do not fit because each of them lives inside one factory, and a change that spans products must belong to none of them: putting it in one factory's tracker would make that factory the owner of the others' order. The record is written only by the director's own code, through the harness's checked state writer, and is read by `yoyo director changes`, which lists every open change with each part's state read live.

A second tracker for the director, with its own server, was rejected: it would be a third process per machine to keep alive, its ready and blocked logic would be unused because progress is read from the factories, and it would be one more store a lapsed provider login or a crash could leave half written.

## 7. Asking a factory for its part

The director asks a factory for a part by filing a report in that factory, addressed to its Lead Product Manager, through a new command in the factory, `yoyo part ask`, run through the one way of reaching a factory (section 12). The report says it comes from the director, names the change, and carries the purpose, what this factory's part must do, the agreed interface or the part of it this factory needs, and which parts in other factories must be done first, each named as section 12 writes it. It is at most 4 KiB, the report store's limit; a request that does not fit is refused at the director, which splits or shortens it.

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

**Holding an item behind a part in another factory.** An item that must wait declares it in its own description, with a marker naming the other factory and the item there: `waits-on-factory: <factory>:<item>`, where the factory is written as section 12 says. The marker is read only from the description, never from the notes, as the marker for a step only a person can take is.

When the factory picks its next work, an item with such a marker is not ready until the other factory answers `yoyo item live` with live. The pick asks through the one way of reaching a factory (section 12), so it runs that command with the other factory's own binary, as section 2 does. The reason the item was passed over is recorded in the existing list of reasons a pick records for ready work it did not start, naming the other factory and item. That adds one entry to one of the four lists, so it meets the waiting records invariant without a new record. When the other factory cannot be read, or its name names a machine (which no build reaches yet), the item stays held and the reason says why: an unreadable factory never releases an item.

So the order holds when the director is down, stopped or logged out, because each factory's own code holds it. The director asks for the marker in its request (section 7). After the item is admitted, the director reads the item and, if the marker is missing, files one more report to that Lead Product Manager saying so.

The tracker's `external:<project>:<capability>` dependency was rejected. Nothing in the harness reads it today, it needs the other project's tracker store to be reachable by the tracker's own command, which is untested where each factory runs its own tracker server, and it would make one factory's readiness depend on another factory's tracker server being up. It would also say only that an item closed, while the operator decided that done means live.

## 9. The AI director

A turn of the AI director starts only when one of these happens: the operator sends it a message (`yoyo director chat`), a part's state changes (admitted, declined, landed, live, or its check failed), or a factory that holds a part of an open change enters or leaves a state section 3 alerts on. The watch starts the turns for the last two. `yoyo director chat` runs the turn for the operator's message itself, in its own process. Events within ten minutes of each other are put to it in one turn. With no open change and no message, it is never woken.

**One turn at a time.** Every turn, whichever starts it, holds the turn lease, `director/turn.lease`, from before its first provider call until its record is written. A turn that finds the lease held waits up to 45 minutes and is then not started, and says why: the chat command tells the operator, and the watch writes it to `watch.log`. Nothing is owed through a turn that did not start, because the next turn reads every change record afresh.

**The watch's readings never wait on a turn.** The watch looks at the open changes and runs turns alongside its readings, never inside them, so a slow or waiting turn holds back no alert. Its readings and alerts ask no provider anything, so the operator is still told when every factory's provider login has lapsed.

**Why the chat command runs its own turn** (ruled December 23, 2026, for the AI director piece, yoyodyne-j754q). Handing the message to the watch would need either a file of messages waiting for the watch, which is a new record of waiting work, or a connection the watch listens on, which is a new local service. Neither gains anything: the lease already keeps turns one at a time, a turn starts from the change records and its conversation file rather than from the process that runs it, and its tools are fixed in code wherever it runs. Running the turn in the command also lets the operator talk to the AI director while the watch is stopped. Rejected: a file of waiting messages, because it is a second account of what waits that can disagree with the conversation after a crash, and a message in it goes unanswered whenever the watch is down; and a connection to the watch, because it is one more service to keep out of every session's reach, for no gain.

Its model is set in `director/config.yaml`; the default is the most capable model the factories' accounts offer, which is Opus 5.5 (`claude-opus-5-5`) today. It uses the machine's provider accounts, as every factory does. What each turn spends is recorded in `director/turns.jsonl` and shown by `yoyo director status` per turn and in total, so its cost is visible like any factory's.

What it can do is exactly the tools it is given in code:

- read each factory's status, an item, and a report, through the factory's own commands;
- read and write the change records;
- ask a factory for a part (`yoyo part ask`) and file the follow-up report of section 8;
- say something to the operator in its conversation.

Each tool that touches a factory goes through the one way of reaching a factory (section 12). It is given no tool that approves anything, changes a goal or any other document, runs an epic command, deploys, starts or stops a factory, or writes a factory's tracker. It is not given the document trees of section 13 either; a later need for them is ruled here first. Those limits are what it is given, not what its instructions ask of it, so no configuration and no instruction can widen them, as [the configuration invariant](../decisions/invariants/configuration-never-grants-authority.md) requires. A deploy stays the operator's explicit approval inside the factory that deploys, as the operations goals say; the director only reads, through `yoyo item live`, whether the change is live.

## 10. One machine, and what crosses between factories

**Today's limit.** The director goal says one machine, and this design builds only that: the director reads only the factories in its own machine's home. It sends nothing to another machine except its own provider calls, which carry what any factory's calls carry, and the alert line of section 3, which names a factory and its state and nothing of its work.

**The operator's direction.** On December 22, 2026 the operator asked that reaching factories on other machines, over something such as HTTPS or SSH, stay possible later. Nothing for it is built, and building it would first need the operator to change the director goal, which says one machine; the Lead Product Manager drafts that change when he asks for it. Section 12 is what keeps it possible.

One factory learns about another's product only through what the director puts in a request: the purpose, the interface, and the order. That is the point of the director. It never copies one factory's documents, reports or items into another.

**Showing is not copying.** The rule above is about what a factory receives. The director may show the operator what each factory's own commands print, its status, its waiting decisions and its document tree (section 13), side by side, because he owns every factory and reads each one's documents already. What is shown is read for that showing, printed, and dropped: it is written to no file, handed to no factory, and given to no AI session, the AI director's included.

## 11. What happens on a restart, and what is mended

- **The watch restarts:** it reads every factory again before alerting, and compares with `alerts.json`, so a restart does not repeat an alert or miss one that happened while it was down.
- **The AI director's turn is cut off:** the change records are written one at a time through the checked writer, so a record is either as it was or as written. The next turn starts from the records, not from the conversation.
- **A factory moves or is renamed:** the director follows `yoyo project list --json` each reading. A change whose part names a factory that is no longer listed says so in `yoyo director changes` and to the AI director, which tells the operator.
- **A part's item is closed without landing, or deleted:** the factory's `yoyo item live` answers not landed, and the AI director tells the operator; it does not ask for a new part on its own.

No change record, marker or entry of `alerts.json` exists yet, so there are no broken records to mend, and none will need rewriting when other machines are added, because each already names a factory in the form section 12 sets.

## 12. Naming and reaching a factory, so other machines can be added later

This section answers the item asking the design to leave room for factories on other machines (yoyodyne-2bsk2). It settles what is kept and where the one change would go, and builds nothing for other machines.

**A factory's name.** Everywhere a factory is written down to be kept or shown, it is written as its project id, optionally followed by `@` and a machine name: `shop` is the factory with that project id on this machine, and `shop@studio` would be one on a machine named studio. No machine name always means this machine. This one form is used in the `waits-on-factory` marker, the parts and order of a change record, the keys of `alerts.json`, the requests `yoyo part ask` files, and everything the director prints.

The form is read and written by one function, beside the code that reaches a factory. Until a build adds other machines, it accepts a name with no machine name and refuses one that has one, in the words "this names a factory on another machine, which no build reaches yet". So a marker or a record written now never has to be rewritten, and one written by a later build with a machine name is refused clearly rather than read as a local factory. The function also refuses a project id containing `@`; piece 6 adds the same refusal where a project is created, if that check allows `@` today.

A machine name in the record as a separate field was rejected for the kept files: it would make the marker, which a person writes in an item's description, a different form from the records. Writing the machine name first, as `studio:shop`, was rejected because the marker already uses `:` between the factory and the item.

**One way to reach a factory.** One piece of code, in `internal/director`, takes a factory and a command, finds the factory's binary and configuration as section 2 says, runs the command in the factory's directory with the time limit its caller gives it, and answers what it printed or why it could not, in the same plain words section 2 uses for a factory that is not readable. It is the only code that turns a factory into a process. The watch, `yoyo director status`, `yoyo director waiting`, `yoyo director documents`, updating together, the pick's `yoyo item live`, `yoyo part ask`, reading a report's handling back, and every tool of the AI director call it, and none of them finds a binary or starts another factory's command itself.

Piece 10 (yoyodyne-00q5b) moved this code out of the status reader into `Reach` and `Command` in `internal/director/reach.go`, and the status reader and the document tree view call it. Piece 6 calls it too and does not move it again. Piece 6 adds the name form, so until it lands the code takes a listed project as it does now.

**How long each caller waits.** The code holds no time limit of its own; each caller gives one, and these are the limits. Section 2 and section 13 state the same limits and point here for the reason.

- A status read, by the watch or by `yoyo director status`, `yoyo director waiting` or updating together: five minutes. A healthy factory's `yoyo status --json` was measured taking 60 and then 103 seconds (yoyodyne-3iqbz), so a shorter limit called working factories unreadable.
- A document tree read: five minutes, for the same reason.
- The pick's `yoyo item live`: 30 seconds. A pick stands still while it waits, so its limit is the short one.

**What a person sees while a read is slow.** A command a person runs, such as `yoyo director status`, prints on standard error, every 30 seconds while any factory is still being read, one line naming each such factory and how long its read has taken so far. Standard output is unchanged, so the `--json` form stays one answer.

**What the watch does with a slow read.** The watch starts a factory's next read only once its previous read has finished, so a slow factory never has two reads at once and never holds up the other factories' readings that minute. While a read is in flight, that factory keeps the state it was last judged in for the alerting of section 3, and it is judged Not readable only when the read runs past its five minutes. No new state is added and nothing new is kept or shown: the watch shows nothing but its alerts, and `yoyo director status` reads every factory afresh, as section 2 says.

A watch state "Still being read", shown with the factory's last reading, was proposed and rejected. Section 2 already rejects keeping or showing what the watch last read, because a stored copy can disagree with the factory's own commands, and the watch has no surface of its own to show such a state on.

**What the pick does with a slow check.** An item carrying the `waits-on-factory` marker whose check does not answer within 30 seconds stays held, and the reason recorded says, in these words with the names filled in, "<factory> did not say within 30 seconds whether <item> is live". The pick runs each such check at most once a minute, and never makes an item with no marker wait on another item's check: items without the marker are judged and started as they are today, whether or not a check is still running.

A later build that reaches other machines changes only this code, and what it uses to reach each machine. Whether that is HTTPS, SSH or something else is not decided here and waits for that build.

**Nothing local is kept.** No kept file, marker or record holds another factory's path, binary, launch agent, configuration path or process id. Those are found afresh each time the factory is reached, because they mean nothing on another machine and go stale on this one. What the director shows may include them, as section 2's binary path does, and is never kept. The watch's own lease holds the watch's own process id, which is a fact about this machine's watch rather than about a factory.

**What changes in the pieces still to build.**

- Piece 6 (yoyodyne-580lp) writes and reads the marker in the name form above, adds the one function for names, and reaches the other factory only through `Reach` and `Command`, with the 30 second limit and the behaviour on a slow check above.
- Piece 7 (yoyodyne-v0zm3): change records name each part's factory in the name form and keep nothing local, and `yoyo part ask` and reading the handling back go through the reaching code.
- Pieces 4 and 8 reach factories through the same code and key what they keep by factory name.
- Pieces 1, 2, 3, 5 and 10, on main, need no rewrite for the name form. The slow status read fix (yoyodyne-3iqbz) changes pieces 1, 2 and 10 to the limits and the waiting behaviour above.

## 13. Every factory's document tree

This section answers the item asking for one read-only view of every factory's document tree on the machine (yoyodyne-hn8o7). On December 22, 2026 the operator asked for a way to look, sooner, at the document trees of all the factories running on one machine.

**Where it lives.** The smallest version is a command, `yoyo director documents`. It lists the factories the director covers, as status does, and under each prints that factory's own `yoyo document tree` output exactly as the factory printed it: the tree from the overview down, the documents not placed, and what the tree check finds. `yoyo director documents --json` carries, for each factory, its name, when it was read, the binary it was read with, and that factory's whole `yoyo document tree --json` answer under it. Nothing is parsed or redrawn by the director, so the tree a person sees is the one the factory draws.

The one dashboard that serves every factory on the machine has its own design, and its first page draws this view from the same reading the `--json` form carries, so the view is never built somewhere it later moves from. The command comes first because it needs no answer to the questions only that design settles: which port, how the operator signs in, and how an act reaches the right factory.

**How each tree is read.** Through the one way of reaching a factory (section 12): the factory's own `yoyo document tree` (with `--json` for the JSON form), run with its own binary and configuration path, from its own directory, at most four factories at once. Each read has a time limit of five minutes, the same as a status read's, as section 12 says: a healthy factory's commands were measured taking more than a minute (yoyodyne-3iqbz), and the tree check also reads the history folder from Git. While any tree is still being read, the command prints on standard error what section 12 says a person sees while a read is slow, and its standard output is unchanged. The command reads every factory each time it runs; the watch does not read trees, and nothing is kept.

- A factory that cannot be reached, for any reason section 2 gives, is shown with that reason and nothing more.
- A factory whose command fails, runs past its five minutes or prints something that is not JSON in the `--json` form is shown with the error in plain words, and the others still show. A factory whose build has no `document tree` command fails this way, and the error says so.
- A factory bound to no repository has no documents to show and says so in those words.

**Why it does not break the rule against copying.** Section 10 says the director never copies one factory's documents into another, and this view copies nothing into anything: each tree is printed to the operator's own terminal, and is written to no file, handed to no factory, and given to no AI session. He owns every factory and can read each tree in each factory's own dashboard today; this puts them on one screen.

**It is read-only.** The command changes no document, no tracker and no factory, and the only commands it runs are each factory's own `yoyo document tree`.

**Later pieces.** Each is ruled in the design of the one dashboard, not here:

- the dashboard's page of every factory's tree, the first page of that dashboard;
- opening one document of any factory, through that factory's own reading of it;
- searching documents across the factories;
- counts across the factories, such as documents needing an update.

**Rejected.**

- *A page in each factory's own dashboard showing the others' trees.* One factory's process would read another factory, which is the director's job, and the page would move when the one dashboard arrives.
- *The director reading each factory's documents folder from its checkout.* It is faster, but it would be a second way of building a tree that can disagree with the factory's own, and it reads around the factory's command, which the operator decided the director never does.
- *Redrawing the trees from the JSON in the text form.* A second drawing of the tree would drift from the factory's own; printing the factory's text is exact and costs nothing.
- *Waiting for the one dashboard before showing anything.* The operator asked for this sooner, and the command is a few hundred lines that the dashboard page reuses.

## Alternatives rejected

- **The director as a role inside one factory.** That factory's supervisor going down would take the director with it, which is the case it most needs to report, and one factory would hold the others' order.
- **Reading a factory's state files directly.** It would be faster, but it ties the director to every factory's private format and breaks the operator's decision that it acts only through a factory's commands.
- **An AI model watching the factories.** A lapsed provider login stops every factory and the AI at once, so the one moment the operator most needs telling is the one it could not tell him.
- **One list of decisions the director takes itself.** Taking a decision is the operator's act in the factory it belongs to; a second place to take it would be a second record of one act.
- **Moving factories onto a new build one after another.** It holds the last factory back by the time every other factory spends winding down.
- **Building a connection to other machines now.** The goal says one machine, and nothing waits on it; leaving room for it costs one function now, and building it costs a goal change first.

## What is enforced in code

- The director reads and acts on a factory only by running that factory's own commands; no director code opens a factory's state directory, tracker store, tracker server or documents folder.
- Only the one reaching code of section 12 turns a factory into a running command; no other code finds another factory's binary or runs its command.
- A factory name with a machine name is refused until a build reaches other machines.
- No kept file, marker or record holds another factory's path, binary, configuration path or process id.
- What the director shows of a factory, its document tree included, is written to no file and given to no factory or AI session.
- The AI director's tools are exactly those listed in section 9; none approves, changes a document or goal, runs an epic command, deploys, starts or stops a factory, or writes a factory's tracker.
- Alerting runs with no provider and no AI call.
- An item carrying `waits-on-factory` is never ready until the other factory answers live, and an unreadable factory never releases it.
- A factory with no `release` setting counts as needing a person to record the release.
- One watch per machine, by its lease.

Once build piece 6 lands, the architect writes the first two rules above as one invariant, because a later change inside a factory could take a shortcut into another factory's files while its own work is correct. The invariant says a factory is reached only through its own commands, run by the one reaching code; it does not say those commands run on this machine.

## What a reviewer can check

- With two factories, one stopped: `yoyo director status` shows it as Stopped and the other as it is, with each factory's lines exactly as its own `yoyo status` prints them in brief.
- A factory whose status command times out is shown as Not readable with the error, never as healthy.
- With the provider logged out, the watch sends one desktop notification naming every factory that paused, and no provider is called.
- A factory that stops for one reading and comes back raises no alert; one that stays stopped for two raises one, and its recovery raises one more.
- `yoyo director waiting` lists each factory's waiting decisions with their reasons and commands, and offers no way to take one.
- `yoyo director documents` prints each factory's `yoyo document tree` output byte for byte under its name; `--json` carries each factory's whole tree answer; a factory whose tree command fails or times out is shown with the error while the others show; and no file under `director/` or any factory changes.
- `yoyo director update` asks every factory to move at once, and a factory cutting a release is reported as refusing while the others move.
- `yoyo item live` answers each of the four states for a factory set to `live_check`, `person` and `merged`, and a factory with no setting needs a person's record.
- An item with `waits-on-factory` is passed over, with a reason naming the other factory, until the other item is live; with the other factory unreadable it stays passed over; with a name carrying a machine name it stays passed over with the reason saying no build reaches other machines.
- A search of the code finds one place that turns a factory into a running command, and the watch, the status, waiting and documents commands, the pick and `yoyo part ask` all call it.
- `alerts.json`, a change record and a marker hold factory names and no path or process id of any factory.
- A request made with `yoyo part ask` reaches the Lead Product Manager as a report addressed to her; her handling is read back and recorded in the change.
- The AI director, given an instruction to approve a document, has no tool to do it.

## Build pieces, for the Lead Product Manager to admit under the director goal

Each is expected at about 300 to 600 changed lines. The director's commands are in `internal/cli/director.go`; what they do is in `internal/director`.

1. **The status view across factories.** On main. `yoyo director status` and `--json`: every project from `yoyo project list --json`, each read through its own `yoyo status --json` with its supervisor's binary, the five states of section 2, time limits, and Not readable for a failed read.
2. **The watch and the alert.** On main. `yoyo director start` and `stop`, its launch agent, its lease, the watch reading every factory, `alerts.json` keyed by factory name, the desktop notification, one message when the provider login lapses for every factory at once, and the optional Slack webhook. As built it reads once a minute; piece 11 changes that to the five minutes section 2 sets.
3. **One list of waiting decisions.** On main. `yoyo director waiting`, and the alert when a factory's list grows.
4. **Updating together.** On main. `yoyo director update`, and a command in each factory for the request to take up a new build where it has none.
5. **Done for a part.** On main. The `release` setting, `yoyo item live`, the live check run with its limits, the person's record through the existing command, and the five-minute kept answer.
6. **Holding an item behind a part in another factory.** On main. The factory name form and its one function, the `waits-on-factory` marker, the pick reading the other factory's `yoyo item live` through the reaching code, and the reason recorded and shown.
7. **Change records and asking for a part.** On main. `director/changes/` naming factories by name and keeping nothing local, `yoyo director changes`, `yoyo part ask` in each factory, and reading the handling back, all through the reaching code.
8. **The AI director.** On main. `yoyo director chat`, waking on events, its tools and nothing else, its model setting, and its spend recorded and shown.
9. **A validation with two factories on one machine** (yoyodyne-z4e2z), covering every check under What a reviewer can check. On main, in `scripts/director`.
10. **Every factory's document tree** (yoyodyne-00q5b). On main. The reaching code moved out of `Reader.Read` into its own function with status unchanged, `yoyo director documents` and `--json` as section 13 says, the five-minute limit section 12 sets for a tree read, and tests with several factories, one whose tree command fails, and one with no repository.
11. **Reading every five minutes, and naming who ran `yoyo status`** (yoyodyne-fu9h9). Not yet on main. About 250 changed lines with tests, as section 2 describes under Building it: the watch's next reading of a factory five minutes after its last one ended, one minute after a reading that first finds it out of Working or Idle, `YOYO_ON_BEHALF_OF` set by `Reach` and `Command` in `internal/director/reach.go`, and read by `internal/cli/status.go`.

Piece 1 came first; 2, 3, 4 and 10 needed it. Piece 6 needed 5. Piece 7 needed 1 and 6, because 6 adds the name form that 7 uses. Piece 8 needed 5, 6 and 7. Piece 9 came after them. Piece 11 needs 2 and the slow status read fix (yoyodyne-3iqbz), both on main, and is the only piece not yet built.

## Documents this changes

- [The machine home](machine-home.md) gains `director/` in its list of what sits at the top of the home. The architect writes that revision once this design lands.
- [The supervisor part](../parts/supervisor.md) gains a line linking down to this design.