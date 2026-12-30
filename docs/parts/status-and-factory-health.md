---
id: status-and-factory-health
kind: part
title: 'Status and factory health: how the harness says what the factory is doing and what is wrong with it'
supports:
    - design-document-upkeep
covers:
    - internal/health
checked_at: f92e8fa1d85e8bd4be5b2c69c5ffd458e9173a91
parent: overview
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-27T21:56:30.086189Z
    reason: The low disk space design names the status and factory health part as its parent, but the part did not link to it. This adds one line for it to the part's list of documents under it, after the design on clearing leftovers of finished work; every other line is unchanged. This continues adding the missing links from parent documents to their children (yoyodyne-kdknb).
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-27T21:56:30.086189Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7376, for document-7376.1 under the automatic approval policy
---
# Status and factory health

Part of: overview

## What the part does

This part answers two questions about the factory: what is it doing now, and what is wrong with it.

Factory health takes one observation of the factory each time it is asked. It reads the runs in flight, the work held after a stopped run, the finished runs whose checkout was kept, the repairs and re-runs the development manager decided that nothing has carried out, refused or left a wait for, the factory problems the shared status reading raised, the merge queues, the supervisor's record of the services, what each running copy of a service recorded as it started, the watch log's moves onto a new build since midnight with the merge queues' recent passes, the pass records, and whether each management role is unavailable, as the shared status reading decides it from the pass records, the epic events owed to each role, and the provider's refusals (`readmodel.RoleAvailabilityOf`). From those it lists every condition it finds, each with who acts next and what moves it. It also carries the day's moves onto a new build: how long each held new work back, counted from the moment its restart began, and the day's total against the thirty minutes a day may spend on them, read from the same calculation the factory-flow program manager's reading uses. A management role asks for an observation through the observe tool, and the harness takes one by itself before every scheduled pass of the development manager and of the program manager that watches how work flows through the factory. An observation is always taken fresh from the records; it never comes from the events since a pass or from what a conversation was briefed with when it opened.

The status command prints the factory's standing as four labelled lines: Running, Working, Not startable, and Needs a human. Under Running, which lists only the runs a live process is working on, a waiting line lists every other run in flight with what it waits on, worked out once in the read model's code for run waits (`internal/readmodel/runwaits.go`), which the dashboard's Running now and Waiting sections show too. A banner can stand above them, for a cause that holds back more than one item: the harness paused on the provider, the state being moved to the new home, the team pause, a run waiting for GitHub at its merge step, or new work held back because as many pull requests as the limit allows wait for a person to merge them. The same lines are printed in a terminal and said in a channel. A message nobody asked for carries a brief form of them, which drops the entries under each line and keeps the heads.

This description claims the factory health folder, which was read whole. Of the folder that builds the status reading, only the first 29 KiB of the 48 KiB file that renders the four lines was read; the rest of that folder is not described here, and a later revision extends this once it has been read.

## Rules that must hold

1. Every source an observation reads is named with whether it was read whole, and each read failure is said. An observation with any source not read whole is never called healthy, whatever it found; its sentence opens with "Partial".
2. Every condition has an identity made of the product, the run where it is a run's, and the condition. A newer run of an item is never the same condition as an older stoppage of it.
3. When a condition was first seen, and how many passes it has been put to, come from the pass records: each pass record keeps the identities its observation found.
4. One observation shows at most 20 conditions, actionable ones first. The rest are counted exactly, named by identity, and handed back 20 at a time by the follow tool for fifteen minutes. After that a follow is refused and the caller observes again.
5. A wait is not actionable. Waiting on other work, any other legitimate wait, an approved change waiting its turn in the merge queue, and a kept checkout ask nothing of a role; every other kind of condition asks for a decision or an action.
6. What a condition says is cut at 600 bytes and what it needs at 2 KiB, at the end of a whole word with the cut marked, and both are masked for secrets, as are search paths, configuration file names, maintenance problems, and merge queue titles and steps.
7. Restricting an observation to named runs restricts only the run conditions. Factory problems, empty slots, services, missing commands and configuration files, and maintenance failures are then left out, though their sources are still read.
8. Every status line is always printed. A line with nothing in it says "nothing" in words, and a line whose source could not be read says so rather than saying "nothing". A count read from a source that answered in part says so under itself, and the brief form keeps that caveat.
9. The brief form is the full rendering with the entries removed, never a second derivation, so the two can differ in how much they say and never in what they say.
10. The Needs a human line counts only what waits on the operator, each with the reason from his closed list. A role's decision the harness cannot yet carry out for it is counted apart, as the harness's missing capability. What waits on a role, the harness, the forge, or nobody is printed under its own head. Work outside every open epic is counted once and under no owner. An entry that names the operator without a step he can take is printed as a fault in the harness.

## What it connects to

- The run store. Factory health asks it for the runs in flight, whether a process is behind each, and the finished runs whose checkout was kept. The kept checkouts are an optional capability: where the store cannot be asked, nothing is said and no source is marked unread. So are the decisions that ended none of the three ways a carried-out decision ends (`runstate.Store.UnendedDecisions`): a repair or re-run decided more than fifteen minutes ago with no carry-out on the run's record, no finding on the item's record, no re-run claimed and no wait left by an unknown result is a condition the development manager acts on, because the harness skipped it with nothing saying so.
- The shared status reading. It gives the held work, what holds each developer slot, why a slot stands empty, the factory problems, the merge queues, and the services. The status command prints from the same reading.
- The ownership rules. They name who acts next on each condition.
- The supervisor's record. It gives each service's state, the build on disk, and the stops it had to force. Each running copy's own record gives its build, start time, search path, and configuration file.
- What starts the supervisor when the operator logs in: the same answer as the `at login:` line of `yoyo status`, carried on the observation under `at_login` as one of "starts", "nothing starts", "turned off" (the owner ran `launchctl disable` on the launch agent), "declined" (a person said no in `yoyo setup`), "no launchd" (a system other than macOS) or "not read", with the line's words. The status reading gets it from the launch agent's file, launchd's own list of jobs turned off (`launchctl print-disabled`), and the supervisor's record of keeping the agent written (`launch-agent.json`), so an agent turned off is told apart from one nobody installed; for 24 hours after the supervisor wrote the agent, the words say what it wrote, where, at what local time and why. Where nothing starts the supervisor and the configuration enables any service, it is one condition, identified by the agent's label, whose words say why: the harness owns it while the supervisor is running and its latest keeping held nothing back, so its next pass writes the agent; the development manager owns it for a failed write with its error, a file that keeps going missing, a temporary folder, another checkout's agent, a system with no launchd, or no supervisor running, where it says a person can run `yoyo setup --launch-agent` from an ordinary terminal because an AI session's sandbox cannot write or load the agent. It is gone from the first observation after the agent is installed. An agent turned off, a decline, an answer not read, and an observation restricted to runs raise nothing. An answer not read, or a record of keeping that could not be read, makes the services source not read whole.
- The pass records. They give each condition's history, and the maintenance failures since the caller's last pass, each with whether a finding has carried it to a role. A finding is raised once a pass has failed the threshold number of times in a row. A pass somebody asked for that failed is a condition from its first failure, until a later pass of its task carries out its work.
- The watch log and the merge queues' recent passes. They give each move onto a new build since midnight, how long it held new work back and what began its hold, at what time, through the same calculation the factory-flow program manager's reading uses (`runstate.MovesToday`). A watch log that cannot be read makes the observation not whole; an observer given no watch log says nothing about moves.
- The shared status reading's answer for each management role, whether it is unavailable, since when and why, carried whole on the observation under `management_roles` and masked for secrets, and never counted as a condition.
- The observation keeper. It keeps each observation for following, up to the number of identities a pass record holds.

The documents filed under this part:

- [Forward progress](../designs/forward-progress.md): every admitted item either moves or stops with someone responsible for it, developer slots fill when there is work and room for it, recovery ends, and the harness makes bounded repairs when management cannot.
- [Fresh factory health and recovering kept runs](../designs/fresh-factory-health-and-preserved-run-recovery.md): why an observation is always taken fresh from the records, and how a run whose work was kept is picked up again.
- [Clearing leftovers of finished work](../designs/clearing-leftovers-of-finished-work.md): kept changes on closed items, maintenance tasks that keep failing, and what the dashboard counts as work standing still.
- [Low disk space](../designs/low-disk-space.md): how the harness reads free space, warns, holds new work below a lower level, and clears its own temporary leftovers.
- [How work items and wording are shown to you](../guides/reporting/names-and-wording.md): the guide to how the status lines and reports name work items and choose their words.
- [Reading where things stand](../guides/reading-where-things-stand.md): the guide to the summary `yoyo status` and the dashboard open with, and to the Running, Working, and Not startable lines under it.
- [What waits on you, and who owns it](../guides/what-waits-on-you.md): the guide to the fourth line, Needs a human: what waits on the operator, on whom everything else waits, what each decision put to the operator says, who owns each kind of entry, and what is printed above and under the four lines.
- [The Blocked list and the problems list](../guides/blocked-list-and-problems.md): the guide to what `yoyo status --json` carries under `standing.needs_human`, `standing.capacity_blocked`, and `standing.problems`, and to the Blocked list and the reports not yet handled printed under the four lines.
- [Why work is not starting](../guides/why-work-is-not-starting.md): the guide to the reason the scheduler keeps for an item it passed over, to the stalls `yoyo status` reads back when nothing started at all, to claims a dead run left behind and the assignee a claim sets, and to conversation-carried work a pull closes once it has landed.

## Where its code is

Factory health is the health folder under internal, in three files:

- The tool and its types: the request and its checks, the descriptions of both tools, the closed list of condition kinds, and the observation's shape.
- Taking an observation: reading each source, classifying what it finds, ordering it, counting it, masking it, keeping it, and following it.
- Delivering an observation to a scheduled pass, together with what the pass record keeps of it.

The four status lines are written in one file in the folder under internal that builds the shared status reading. It is the only place the format of those lines is written down.

## How to test it

The observer takes its clock, its file lookups, its sources, and its keeper as fields, so a test can arrange a missing configuration file, a missing provider command, a run with no process behind it, or a source that fails without touching the machine. The folder carries tests of the observation and of how waits are classified; they were not read for this description. A reviewer can check rules 1, 4, and 7 by arranging one failing source, 25 conditions, and a restriction to one run, then reading the sentence, the cursor, and the conditions back. Rules 8 and 9 can be checked by rendering one standing both ways and confirming every line of the brief form appears in the full one.

## Known traps

- Three kinds of condition have no place in the order conditions are listed in: an empty developer slot, an unresolved recovery hold, and a recovery whose outcome is not known. They tie for first place with a run whose developer slot was freed, and so sort ahead of runs with no process behind them. That may be intended for the two recovery kinds; it is probably not intended for the empty slot.
- A running copy whose build recorded no search path makes the environment source not read whole, so every observation is partial until that copy restarts.
- A run's checks follow a fixed precedence. An unread recovery request comes first, then a recovery hold, then a wait, then a freed slot, and only then whether a process is behind it. A run with a recovery hold and no process is therefore listed only as held.
- A pass record keeps the identities its observation left out as well as those it showed. A condition's count of passes therefore includes passes that only named it.
- A copy's build is said as newer or older than the build on disk only where the product's repository holds both revisions and its history says which came first (`BuildPlace` in the shared status reading). Where the repository is not the harness's own source, or the two builds are on separate lines of history, the copy is said as not the build on disk, classified as a copy on a build other than the one on disk, and never called old. A copy on a newer build is classified the same way, never as a copy on an old build.
- A copy the supervisor's record names neither as its own nor as an earlier dashboard it started is said as started outside the supervisor, with its process and its start in local time. Where it runs while none of the supervisor's own copies of that part does, it is still an extra copy running.
- A copy on an old build is not a condition while the scheduler or the supervisor is moving onto the new build within its limit. It becomes one only once that limit has passed, or where the supervisor did not start the copy. While the scheduler is within its limit, its entry among the services says in plain words that the newer build is waiting and the time the scheduler is to be on it, as the supervisor recorded that time, so a reader does not take a move under way for a missed one.
- `launchctl print-disabled` is refused inside an AI session's sandbox, so a `yoyo status` typed there says the start at login could not be read, and its services section is a partial read. The harness's own observations run outside any sandbox and read it.
- A provider command is looked for only for the scheduler and the Slack service, because no other service launches one. A command absent from the search path but present in one of the usual install folders is not missing, because the service will start it from there.
- The status reading's Running head counts empty developer slots and dispatches waiting out a tracker failure, because the brief form keeps only heads. A long wait reads as a problem rather than as nothing.