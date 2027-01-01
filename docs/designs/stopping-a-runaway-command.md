---
id: stopping-a-runaway-command
kind: design
title: 'One run cannot use up the machine''s processes: counting what each run holds and stopping a runaway command'
supports:
    - v1-goals
covers:
    - internal/orchestrator/runprocesses.go
    - internal/orchestrator/processlimit.go
    - internal/execution/process.go
    - internal/execution/afterreply.go
    - internal/execution/runwatch.go
    - internal/execution/processstop.go
checked_at: f1a29f9824192ab09c63f107994a84707cdb905c
built: built
parent: developer-runs
passages:
    - id: p0.1
      at: 1-counting/1
      words: While at least one session or check is
      changed: 0
    - id: p0.2
      at: 1-counting/2
      words: Every second the watch counts the user's processes
      changed: 0
    - id: p0.3
      at: 1-counting/3
      words: It makes a full reading, which finds whose
      changed: 0
    - id: p0.4
      at: 1-counting/4
      words: A process is counted for a run when
      changed: 0
    - id: p0.5
      at: 1-counting/5
      words: The new sign is as safe as the
      changed: 0
    - id: p0.6
      at: 1-counting/6
      words: The third sign used today, holding the file
      changed: 0
    - id: p0.7
      at: 1-counting/7
      words: Counting uses the reading made by the change
      changed: 0
    - id: p0.8
      at: 1-counting/8
      words: In this document an unmarked process is one
      changed: 0
    - id: p0.9
      at: 2-the-limit/1
      words: The limit is for one run, all its
      changed: 0
    - id: p0.10
      at: 2-the-limit/2
      words: Left unset, it is an eighth of the
      changed: 0
    - id: p0.11
      at: 2-the-limit/3
      words: It is never more than a quarter of
      changed: 0
    - id: p0.12
      at: 2-the-limit/4
      words: Where the machine sets no limit, or it
      changed: 0
    - id: p0.13
      at: 2-the-limit/5
      words: The builder measures the most processes ordinary runs
      changed: 0
    - id: p0.14
      at: 2-the-limit/6
      words: When the user's total reaches four fifths of
      changed: 0
    - id: p0.15
      at: 3-what-is-stopped/1
      words: When a full reading finds a run over
      changed: 0
    - id: p0.16
      at: 3-what-is-stopped/2
      words: The session's own programs are never the runaway
      changed: 0
    - id: p0.17
      at: 3-what-is-stopped/3
      words: Each other process of the run belongs to
      changed: 0
    - id: p0.18
      at: 3-what-is-stopped/4
      words: The command holding the most processes is stopped
      changed: 0
    - id: p0.19
      at: 3-what-is-stopped/5
      words: A check is itself one command. A check
      changed: 0
    - id: p0.20
      at: 3-what-is-stopped/6
      words: If the run is still over its limit
      changed: 0
    - id: p0.21
      at: 3-what-is-stopped/7
      words: In a developer's session a command is what
      changed: 0
    - id: p0.22
      at: 4-how-it-is-stopped/1
      words: The ordinary stop asks a process to end
      changed: 0
    - id: p0.23
      at: 4-how-it-is-stopped/2
      words: The harness pauses every process of the command
      changed: 0
    - id: p0.24
      at: 4-how-it-is-stopped/3
      words: It reads the list again and pauses any
      changed: 0
    - id: p0.25
      at: 4-how-it-is-stopped/4
      words: It kills them all (SIGKILL) and looks for
      changed: 0
    - id: p0.26
      at: 4-how-it-is-stopped/5
      words: Before every signal the process's start time is
      changed: 1
    - id: p0.27
      at: 4-how-it-is-stopped/6
      words: The rule that leaves a process running while
      changed: 0
    - id: p0.28
      at: 5-after-the-last-reply/1
      words: The watch goes on while the harness waits
      changed: 0
    - id: p0.29
      at: 6-telling-the-developer/1
      words: 'The words are the same everywhere, for example:'
      changed: 0
    - id: p0.30
      at: 6-telling-the-developer/2
      words: The words are made from the stop's entry
      changed: 0
    - id: p0.31
      at: 6-telling-the-developer/3
      words: A Claude Code developer is told at their
      changed: 0
    - id: p0.32
      at: 6-telling-the-developer/4
      words: The harness records that the developer was told
      changed: 0
    - id: p0.33
      at: 6-telling-the-developer/5
      words: A session that ends before it was told
      changed: 0
    - id: p0.34
      at: 6-telling-the-developer/6
      words: A Codex developer cannot be told while the
      changed: 0
    - id: p0.35
      at: 6-telling-the-developer/7
      words: A session ended under section 3 point 5,
      changed: 0
    - id: p0.36
      at: 6-telling-the-developer/8
      words: A check that was stopped has failed because
      changed: 0
    - id: p0.37
      at: 6-telling-the-developer/9
      words: A hand back under points 4 to 6
      changed: 0
    - id: p0.38
      at: 6-telling-the-developer/10
      words: A reviewer's session is watched and stopped in
      changed: 0
    - id: p0.39
      at: 7-what-is-recorded/1
      words: Each stop is written to the run's log
      changed: 0
    - id: p0.40
      at: 7-what-is-recorded/2
      words: its number within the run, and when it
      changed: 0
    - id: p0.41
      at: 7-what-is-recorded/3
      words: the command, with secrets masked and cut at
      changed: 0
    - id: p0.42
      at: 7-what-is-recorded/4
      words: how many processes it held, the limit, and
      changed: 0
    - id: p0.43
      at: 7-what-is-recorded/5
      words: the three most common programs with their counts;
      changed: 0
    - id: p0.44
      at: 7-what-is-recorded/6
      words: whether the session went on;
      changed: 0
    - id: p0.45
      at: 7-what-is-recorded/7
      words: whether the developer still has to be told,
      changed: 0
    - id: p0.46
      at: 7-what-is-recorded/8
      words: The record keeps the last ten entries, and
      changed: 0
    - id: p0.47
      at: 7-what-is-recorded/9
      words: The entries are one new field in the
      changed: 0
    - id: p0.48
      at: 7-what-is-recorded/10
      words: The field is one an older build can
      changed: 0
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2027-01-01T07:58:59.788817Z
    reason: Carries the approved change from the developer of the second build piece (yoyodyne-bvf17). The account of what is built now says that a developer whose session went on is told what was stopped, names the code, and says what was not tested. The build pieces say the same. No rule changes.
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2027-01-01T07:58:59.788817Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 495, for document-495.1 under the automatic approval policy
---
# One run cannot use up the machine's processes

Part of: overview > developer-runs

## What this is for

This design answers the item on one run using up the machine's processes (yoyodyne-2hhyz). It serves the goal that implementation tasks are isolated from each other, and the standing goal that development runs nearly without a person: on December 28, 2026 one run stopped nearly all other work on the machine for nine minutes.

That run's developer had put a counting program in front of git, and the program called itself without end. About 9,700 git processes were left, against a limit of 10,666 for one user. The developer saw it, but the sandbox refused to let them stop the processes. After the session's last reply the harness waited its usual five minutes for work left in the background, and only then stopped everything.

It was written against main at 1cfeb4c41 on December 28, 2026, and against the change for a check that failed because the machine could not start a program (yoyodyne-6878g), read at bc2e05086 before it landed. Below, that change is called the change that reads the machine. Where the text below says "today", it means the code as it stood then.

## What is built and what is not

Both build pieces are built. The code was read for this account; no test was run for it.

The first build piece (yoyodyne-2hhyz), read at main 9b22b17fe on December 30, 2026:

- Counting what each run holds, the limit, and the stop, in sections 1 to 5: `internal/execution/runwatch.go`. The words and the entry made for each stop are in `internal/execution/processstop.go`.
- The setting `execution.run_process_limit`. Left unset, it is an eighth of the machine's limit, as section 2 says. The warning from `yoyo doctor` is in `internal/doctor/processlimit.go`.
- Watching every developer session, reviewer session and check of a run, and handing an ended developer session back as a failed check: `internal/orchestrator/processlimit.go`.
- The entry on the run's record, in `internal/runstate/processstop.go`.
- The rule that a check the harness stopped is the change's failure, in `internal/checks/runner.go`.

A later correction (yoyodyne-1t6aw) starts each session and check in a login session of its own as well as a process group, in `internal/execution/process_group_unix.go`. Without that, pausing a command could make the system end the session that ran it.

The second build piece (yoyodyne-bvf17), read on December 31, 2026 at commit 78c65d607 of its pull request (#6932), before it landed:

- The check before a shell command, `yoyo goals guard` in `internal/cli/goals.go`, refuses one command with the words of section 6. It reads the run's record through `internal/runstate/processstop.go` and never writes it. It is given the record's path in the variable `YOYODYNE_RUN_RECORD`, which is set for that check alone and not for the session.
- The adapter for Claude Code, in `internal/backend/claudecode/parser.go`, finds the refusal in the session's output by the stop's number and the line that follows it. It also tells commands sent at the same moment from one sent after the first refusal was answered.
- The harness marks the stop as told, or ends the session where the mark cannot be saved. It opens the run's next prompt with the words when a session ended before it was told. Where that prompt brought nothing back from the developer, the stop is marked as still to be told, so the next prompt says it again. All of this is in `internal/orchestrator/processlimit.go` and `internal/orchestrator/pipeline.go`.
- The entry says whether the developer has still to be told (`to_tell`) and when they were (`told_at`).
- The latest stop is one line on `yoyo status` and on the run's card.

A real Claude Code session confirmed that a refused command's result carries the check's words in full. The tests for this piece use a stand-in for the provider. No live session has yet gone the whole way from a stop to the refusal and the mark.

## What existed before this

- [Stopping every process a run started](stopping-what-a-run-started.md) marked a run's processes with its identifier and stopped them when a session or the run ended. Its Decision 3 says that a process is never stopped while a session or check of its own run is going, and nothing looked at that time.
- The process runner (`internal/execution/process.go`) started each session and each check as the leader of a process group of its own. After a session's last reply it waited up to five minutes for the process to end.
- The change that reads the machine (yoyodyne-6878g) added that reading in `internal/execution/machineroom.go`: the user's processes, the most the machine allows one user, and how many belong to one check. It reads the operating system's own records and starts no program. On Linux it counts threads, because the limit there does. It also tells the runner's caller which process a command is, as soon as the command starts.
- Before each shell command of a Claude Code developer, the harness runs a check of its own (`yoyo goals guard`). It can refuse the command, and the session is shown the reason. A Codex developer has no such check.

## Exceptions to two older designs

Both designs name these exceptions themselves, so a reader of either one finds them there too.

### To the design on stopping what a run started

[That design](stopping-what-a-run-started.md#exceptions-for-a-run-over-its-process-limit) holds for every run, with one set of exceptions for a run that is over its process limit, and only while it is over it:

- **Decision 2, which processes are the run's.** It stops a process only on one of its three signs. For a run over its limit, a process in the group the harness made for that run's session or check may also be stopped on that sign alone, even where its parents have all ended and its environment cannot be read. Section 1 says why that sign is safe. A process in a group the stopped command made for itself may be stopped with that command too, as section 4 says.
- **Decision 3, when a process is stopped.** Ordinarily a process is never stopped while a session or check of its own run is going. The processes of a run over its limit may be, as sections 3 to 5 below say.
- **Decision 4, how it is stopped.** They are paused and killed as section 4 below says, in place of the stop signal and the ten seconds.
- **Decision 6, on leaving a process running while something is connected to it,** does not apply.

Everything else in that design stays as it is. The reason for its rule is that a session's own work should not be cut off under it. A run over its limit is about to cut off everybody's work, its own included, because no session can start a command on a machine with no room.

### To the rule for a machine that could not start a program

[That rule](waiting-out-failures.md#a-check-that-failed-because-the-machine-could-not-start-a-program) makes a failed check the machine's failure when its output has the words and the harness read the machine as short. Its first exception is a check that held more than half of the user's processes. This design adds a second: a check the harness stopped under section 3 below is the change's failure, whatever its output says, whatever the machine's reading was, and however small a share of the processes it held. It is not waited out and not run again. The harness knows why that check failed, because the harness ended it. Any other check that failed at the same time, of this run or another, still falls under that rule.

## The ruling

### 1. Counting

1. While at least one session or check is going, each harness process that started one keeps one watch over all of those it started. There is one watch for each harness process, not one for each run.
2. Every second the watch counts the user's processes from the kernel's process list, without reading any process's environment. This is cheap.
3. It makes a full reading, which finds whose each process is, every five seconds. It makes one at once when the user's count has risen by 200 or more since the last full reading.
4. A process is counted for a run when it shows any of three signs. Two are used today: it carries the run's identifier, or it descends from a running process that does. The third is new here: it is in the process group the harness made for that run's session or check. The nearest identifier decides, so a process carrying another run's identifier is never counted for this one.
5. The new sign is as safe as the other two, because the harness makes that group for the session or check and only what the session or check started is in it. It finds a system program whose environment macOS withholds and whose parent has ended.
6. The third sign used today, holding the file the harness hands a launch, is not read here. On macOS finding who holds a file starts another program, and nothing here may. A process that shows only that sign is not counted, and the ordinary stop still finds it when the session ends.
7. Counting uses the reading made by the change that reads the machine (yoyodyne-6878g), so there is one way to count. Nothing in it starts a program, and no list is kept beyond the last reading.

In this document an unmarked process is one that shows none of the three signs in point 4.

### 2. The limit

1. The limit is for one run, all its sessions and checks together. The setting is `execution.run_process_limit`, a whole number of at least 200.
2. Left unset, it is an eighth of the most processes the machine allows one user. On the machine of December 28 that is 1,333.
3. It is never more than a quarter of that number. A larger setting is held to the quarter, and `yoyo doctor` says so.
4. Where the machine sets no limit, or it cannot be read, the default is 2,000 and the setting is used as written.
5. The builder measures the most processes ordinary runs hold, a full `make test` among them, and gives the figure in the summary. If the largest is more than half the default, the default becomes twice the largest, still held to the quarter. If twice the largest is more than the quarter, the builder stops and asks the architect.
6. When the user's total reaches four fifths of the machine's limit and no run is over its own, nothing is stopped. The run log of each run going then records the total and that run's count. Lowering every run's limit at that point was rejected, because it would stop ordinary work that did nothing wrong.

### 3. What is stopped

When a full reading finds a run over its limit, the harness stops the runaway command and everything it started, not the session.

1. **The session's own programs are never the runaway command.** They are the process the harness started, and any process below it in the same process group, in an unbroken line, whose program is one the provider's adapter names as its own. This covers a provider's command that is a small script starting the real program.
2. **Each other process of the run belongs to one command.** The command is its highest running ancestor that is not one of the session's own programs. Processes whose parents have all ended are put together by process group, and those left over are taken as one command.
3. The command holding the most processes is stopped first, then the next, until the run holds no more than half its limit.
4. **A check is itself one command.** A check over the limit is stopped whole.
5. If the run is still over its limit after that, or passes it a third time in one session, the session is ended. A session ended for this reason is handed back as section 6 says. It is never started again as a session whose connection dropped.

In a developer's session a command is what the developer ran, such as one `make test` with everything under it.

### 4. How it is stopped

The ordinary stop asks a process to end and gives it ten seconds. A program that keeps starting copies of itself uses those ten seconds to start more. So this stop is different:

1. The harness pauses every process of the command (SIGSTOP). A paused process can start nothing.
2. It reads the list again and pauses any that appeared in between, until a reading finds no new one, at most 20 times.
3. It kills them all (SIGKILL) and looks for up to five seconds to see that they are gone.

Before every signal the process's start time is compared with the reading, as today, so a number now used by another process is left alone. Each signal goes to one process, never to a whole group. The harness's own process and those it descends from, process 1, other users' processes, other runs' processes and unmarked ones are never signalled, with one exception: an unmarked process in a group the command made for itself is stopped with that command, because macOS hides the environment of the shells a command is made of.

The rule that leaves a process running while something else is connected to it is set aside for two reasons. On macOS reading connections starts a program, which may be impossible at that moment, and leaving a runaway running harms every run on the machine. Anything the kill does not end is named on the run as the ordinary stop names it.

### 5. After the last reply

The watch goes on while the harness waits for work a session left in the background. If the run is over its limit then, every process it left is stopped at once in the way of section 4, and the wait ends. If it is not over, the usual five minutes stand.

### 6. Telling the developer

The words are the same everywhere, for example:

```text
The harness stopped a command this session started, because it held 1,412 processes and one run may hold 1,333. The command was: make test. Most of its processes were git (1,377). It kept starting new processes, so find out why before running it again.
```

The words are made from the stop's entry in the run's record, which section 7 describes. The entry also says whether the developer has been told. There is no other place where they wait.

1. **A Claude Code developer is told at their next shell command.** The harness's check before that command reads the run's record. Where the record holds a stop the developer has not been told of, the check refuses the command with the words, the stop's number, and the line "This command was not run. Run it again if you still need it." The check only reads the record and never writes it. If it cannot read the record it allows the command, as it does today for a call it cannot read.
2. **The harness records that the developer was told** when it sees the refused command's result, with the stop's number, in the session's output. It sees that before the session can act on it, so the next command is allowed. Commands the session sent at the same moment may each be refused, which does no harm. If the harness sees the same stop's number in a second refusal sent after the first was answered, because the mark could not be saved, it ends the session as point 5 says. So a developer is never refused without end.
3. **A session that ends before it was told** has the words put at the top of the run's next prompt to a developer, and the entry is marked when that prompt is sent.
4. **A Codex developer cannot be told while the session goes on.** The command is stopped, the session is ended, and the run is handed back to the developer with the words.
5. **A session ended under section 3 point 5, or under point 2 here,** is handed back in the same way.
6. **A check that was stopped** has failed because of the change. The words go to the developer as the check's failure.

A hand back under points 4 to 6 takes the route a failing check takes today and spends a repair attempt. When no attempt is left, the run ends as it does for any failing check, with these words as the reason, and goes on the development manager's list of stopped runs. No new cause of a stop is added.

A reviewer's session is watched and stopped in the same way. What was stopped is recorded on the run, with nobody left to tell. A reviewer's session that has to be ended is treated as a review that gave no verdict is today.

### 7. What is recorded

Each stop is written to the run's log and as an entry in the run's record. The entry holds:

- its number within the run, and when it happened;
- the command, with secrets masked and cut at 200 bytes;
- how many processes it held, the limit, and the user's total;
- the three most common programs with their counts;
- whether the session went on;
- whether the developer still has to be told, and when they were.

The record keeps the last ten entries, and never drops one the developer has not been told of while a told one can go instead. `yoyo status` and the run's card show the latest in one line. The entry is how the harness knows that it stopped a check itself, which is what the second exception above rests on.

The entries are one new field in the run's existing record. Only the harness process working the run writes them, through that record's existing way of saving. [The rule on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md) says such a field is not a new record, so nothing is added to the places work can wait, and no second writer is added to the run's record. A file of its own for the words was rejected for that reason: the harness would have written it, the check would have removed it, and a restart would have had one more thing to put right.

The field is one an older build can do without, so it follows [the decision on records several builds share](../decisions/records-shared-across-builds.md) and raises no version.

## Restarts

- **The watch** keeps nothing that has to survive. A harness that takes a session up again starts watching it as it does so.
- **Words the developer has not been told** are in the run's record. A harness that takes the run up again finds them there, and tells the developer in the way of section 6 points 1 to 3.
- **A run that ends for good before its developer was told** owes nothing more. The entry stays on the record as an account of what happened. If the run is later continued, its next prompt to a developer carries the words.
- **Paused processes** left by a harness that stopped between pausing and killing are found by the scheduler's next start and by every maintenance pass, by the run's identifier or by descent from a process that carries it. The kill signal those send ends a paused process. Those passes keep to Decision 2 of the older design as it is, so one known only by its process group is not found by them. It can start nothing while paused, and it is named, as today, where it works inside the run's folders.

## What this does not catch

- An unmarked process, one that cleared its environment, left the process group, and whose parents have all ended, is counted for nobody. It is named and not stopped, as today, unless it is in the group of a command being stopped, as section 4 says.
- A process marked by a test with another run's identifier counts for that identifier. The harness's own tests do this with a few processes.
- Commands the harness runs outside a run, such as the merge queue's checks, carry no run's identifier and are not watched.
- A program that fills the machine within a second is stopped after the harm and not before it. The pause and the kill need no new process, so the harness can still end it.
- The harness knows a refusal only by its words in the command's result. If a later Claude Code stopped passing those words through, no stop would be marked as told while a session goes on, and every later shell command of that session would be refused. The run's next prompt would still tell the developer.
- A harness killed after it saved a prompt as sent, and before the session started, does not say that stop again. The entry stays on the run's record.

## Considered and not chosen

- **The operating system's own limit on processes, set for each session.** It counts all of the user's processes and not one run's, so a low limit would stop every run.
- **Ending the whole session every time.** It throws away the developer's work and tells them nothing.
- **Asking the processes to end first.** It gives a runaway ten more seconds to grow.
- **Letting the developer stop their own processes from the sandbox.** It would widen what a session may reach, and a machine with no room cannot start the command that does it.
- **Having the harness's check run after each command as well, to tell the developer sooner.** It would start one more program for every command of every session, for something that is rare.
- **Letting the check before a command mark the developer as told.** It is a separate process, so it would be a second writer to the run's record.
- **Waiting out a check the harness stopped, as the machine's failure.** It would run the same runaway up to three more times.

## Build pieces

1. **Counting, stopping, and handing back what was ended** (yoyodyne-2hhyz). Built, on main since December 28, 2026. It holds:
    - sections 1 to 5 and the setting;
    - the stop's line in the run's log and its entry in the run's record, without the part on whether the developer was told;
    - section 6 points 4 to 6, except the case in point 5 that comes from point 2: an ended session and a stopped check go back to the developer with the words;
    - the second exception above, that a check the harness stopped is the change's failure.
2. **Telling a developer whose session went on** (yoyodyne-bvf17). Built. It holds section 6 points 1 to 3 with the case in point 5 that comes from point 2, whether the developer was told in the entry, and the line on `yoyo status` and the card. An entry written before this piece has no such mark and is taken as told.

Piece 1 was planned at about 750 changed lines, above the 300 to 600 a piece aims for. Splitting it would have left a build that ends a session and has no rule for what the run does next. Piece 2 was planned at about 400 and came to about 1,080, tests and documents included.

Before writing piece 2, its builder had to confirm from one real Claude Code session that the result of a refused command carries the check's words. It does, as the account of what is built says.

## What a reviewer can check

Piece 1:

- A command under a run's identifier that keeps starting processes is stopped at the limit. The process standing for the session, another run's process and an unmarked process outside the command's own groups are still running afterwards.
- The same holds when each new process outlives its parent, and when only the process group shows whose it is.
- A process that appears between the first reading and the pause is stopped too.
- A run under its limit has none of its processes stopped while its session or check is going.
- Counting and stopping are shown to start no program, with a process runner that fails the test if it is asked to start one.
- After a session's last reply, leftovers over the limit are stopped at once, and leftovers under it get the usual wait.
- A session that passes the limit a third time is ended and handed back with the words. It is not started again as a dropped session.
- A Codex session is ended and handed back with the words.
- A check the harness stopped is a failure of the change and is not waited out, even where its output has the words "fork: Resource temporarily unavailable", the machine was read as short, and the check held less than half of the user's processes.
- A setting above a quarter of the machine's limit is held to the quarter, and `yoyo doctor` says so.
- The tests that start real processes run on macOS and on Linux, each with a low limit so that they never load the machine.

Piece 2:

- The next shell command after a stop is refused with the words, and the one after it is allowed. The check is shown to leave the run's record unchanged.
- With the harness restarted between the stop and the next command, the developer is still told.
- When the mark cannot be saved, the session is ended and handed back, and is not refused again and again.
- A session that ended before it was told has the words in the next prompt, once.