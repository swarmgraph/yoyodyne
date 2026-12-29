---
id: stopping-a-runaway-command
kind: design
title: 'One run cannot use up the machine''s processes: counting what each run holds and stopping a runaway command'
supports:
    - v1-goals
covers:
    - internal/orchestrator/runprocesses.go
    - internal/execution/process.go
    - internal/execution/afterreply.go
checked_at: 1cfeb4c41e6e925fa3acc132c5124e32da9532d6
built: proposed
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
      words: A process is counted for a run by
      changed: 0
    - id: p0.5
      at: 1-counting/5
      words: Counting uses the reading yoyodyne-6878g adds, so there
      changed: 0
    - id: p0.6
      at: 2-the-limit/1
      words: The limit is for one run, all its
      changed: 0
    - id: p0.7
      at: 2-the-limit/2
      words: Left unset, it is an eighth of the
      changed: 0
    - id: p0.8
      at: 2-the-limit/3
      words: It is never more than a quarter of
      changed: 0
    - id: p0.9
      at: 2-the-limit/4
      words: Where the machine sets no limit, or it
      changed: 0
    - id: p0.10
      at: 2-the-limit/5
      words: The builder measures the most processes ordinary runs
      changed: 0
    - id: p0.11
      at: 2-the-limit/6
      words: When the user's total reaches four fifths of
      changed: 0
    - id: p0.12
      at: 3-what-is-stopped/1
      words: When a full reading finds a run over
      changed: 0
    - id: p0.13
      at: 3-what-is-stopped/2
      words: The session's own programs are never the runaway
      changed: 0
    - id: p0.14
      at: 3-what-is-stopped/3
      words: Each other process of the run belongs to
      changed: 0
    - id: p0.15
      at: 3-what-is-stopped/4
      words: The command holding the most processes is stopped
      changed: 0
    - id: p0.16
      at: 3-what-is-stopped/5
      words: A check is itself one command. A check
      changed: 0
    - id: p0.17
      at: 3-what-is-stopped/6
      words: If the run is still over its limit
      changed: 0
    - id: p0.18
      at: 3-what-is-stopped/7
      words: In a developer's session a command is what
      changed: 0
    - id: p0.19
      at: 4-how-it-is-stopped/1
      words: The ordinary stop asks a process to end
      changed: 0
    - id: p0.20
      at: 4-how-it-is-stopped/2
      words: The harness pauses every process of the command
      changed: 0
    - id: p0.21
      at: 4-how-it-is-stopped/3
      words: It reads the list again and pauses any
      changed: 0
    - id: p0.22
      at: 4-how-it-is-stopped/4
      words: It kills them all (SIGKILL) and looks for
      changed: 0
    - id: p0.23
      at: 4-how-it-is-stopped/5
      words: Before every signal the process's start time is
      changed: 0
    - id: p0.24
      at: 4-how-it-is-stopped/6
      words: The rule that leaves a process running while
      changed: 0
    - id: p0.25
      at: 5-after-the-last-reply/1
      words: The watch goes on while the harness waits
      changed: 0
    - id: p0.26
      at: 6-telling-the-developer/1
      words: 'The words are the same everywhere, for example:'
      changed: 0
    - id: p0.27
      at: 6-telling-the-developer/2
      words: A Claude Code developer is told at their
      changed: 0
    - id: p0.28
      at: 6-telling-the-developer/3
      words: A session that ends before it was told
      changed: 0
    - id: p0.29
      at: 6-telling-the-developer/4
      words: A Codex developer cannot be told while the
      changed: 0
    - id: p0.30
      at: 6-telling-the-developer/5
      words: A session ended under section 3 point 5
      changed: 0
    - id: p0.31
      at: 6-telling-the-developer/6
      words: A check that was stopped has failed because
      changed: 0
    - id: p0.32
      at: 6-telling-the-developer/7
      words: A hand back under points 3 to 5
      changed: 0
    - id: p0.33
      at: 6-telling-the-developer/8
      words: A reviewer's session is watched and stopped in
      changed: 0
    - id: p0.34
      at: 7-what-is-recorded/1
      words: Each stop is written to the run's log
      changed: 0
    - id: p0.35
      at: 7-what-is-recorded/2
      words: The field added to the run's record is
      changed: 0
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-29T02:44:59.28957Z
    reason: The item on one run using up the machine's processes (yoyodyne-2hhyz) waits on a design. It asks how the harness counts each run's processes, stops a runaway command without ending the session or starting a program, and tells the developer. Written from main 1cfeb4c41 and from the change for a check that failed because the machine could not start a program (yoyodyne-6878g) at bc2e05086.
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-29T02:44:59.28957Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7653, for document-7653.1 under the automatic approval policy
---
# One run cannot use up the machine's processes

Part of: overview > developer-runs

## What this is for

This design answers the item on one run using up the machine's processes (yoyodyne-2hhyz). It serves the goal that implementation tasks are isolated from each other, and the standing goal that development runs nearly without a person: on December 28, 2026 one run stopped nearly all other work on the machine for nine minutes.

That run's developer had put a counting program in front of git, and the program called itself without end. About 9,700 git processes were left, against a limit of 10,666 for one user. The developer saw it, but the sandbox refused to let them stop the processes. After the session's last reply the harness waited its usual five minutes for work left in the background, and only then stopped everything.

It was written against main at 1cfeb4c41 on December 28, 2026, and against the change for a check that failed because the machine could not start a program (yoyodyne-6878g), read at bc2e05086 before it landed.

## What exists today

- [Stopping every process a run started](stopping-what-a-run-started.md) marks a run's processes with its identifier and stops them when a session or the run ends. Nothing looks while a session or a check is going.
- The process runner (`internal/execution/process.go`) starts each session and each check as the leader of a process group of its own. After a session's last reply it waits up to five minutes for the process to end.
- The change for yoyodyne-6878g adds a reading of the machine (`internal/execution/machineroom.go`): the user's processes, the most the machine allows one user, and how many belong to one check. It reads the operating system's own records and starts no program. On Linux it counts threads, because the limit there does. It also tells the runner's caller which process a command is, as soon as the command starts.
- Before each shell command of a Claude Code developer, the harness runs a check of its own (`yoyo goals guard`). It can refuse the command, and the session is shown the reason. A Codex developer has no such check.

## The ruling

### 1. Counting

1. While at least one session or check is going, each harness process that started one keeps one watch over all of those it started. There is one watch for each harness process, not one for each run.
2. Every second the watch counts the user's processes from the kernel's process list, without reading any process's environment. This is cheap.
3. It makes a full reading, which finds whose each process is, every five seconds. It makes one at once when the user's count has risen by 200 or more since the last full reading.
4. A process is counted for a run by the signs used today: it carries the run's identifier, it descends from a running process that does, or it is in the process group the harness made for that run's session or check. The nearest identifier decides, so a process carrying another run's identifier is never counted for this one.
5. Counting uses the reading yoyodyne-6878g adds, so there is one way to count. Nothing in it starts a program, and no list is kept beyond the last reading.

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
5. If the run is still over its limit after that, or passes it a third time in one session, the session is ended.

In a developer's session a command is what the developer ran, such as one `make test` with everything under it.

### 4. How it is stopped

The ordinary stop asks a process to end and gives it ten seconds. A program that keeps starting copies of itself uses those ten seconds to start more. So this stop is different:

1. The harness pauses every process of the command (SIGSTOP). A paused process can start nothing.
2. It reads the list again and pauses any that appeared in between, until a reading finds no new one, at most 20 times.
3. It kills them all (SIGKILL) and looks for up to five seconds to see that they are gone.

Before every signal the process's start time is compared with the reading, as today, so a number now used by another process is left alone. The harness's own process and those it descends from, process 1, other users' processes, other runs' processes and unmarked ones are never signalled.

The rule that leaves a process running while something else is connected to it does not apply here. On macOS reading connections starts a program, which may be impossible at that moment, and leaving a runaway running harms every run on the machine. Anything the kill does not end is named on the run as the ordinary stop names it.

### 5. After the last reply

The watch goes on while the harness waits for work a session left in the background. If the run is over its limit then, every process it left is stopped at once in the way of section 4, and the wait ends. If it is not over, the usual five minutes stand.

### 6. Telling the developer

The words are the same everywhere, for example:

```text
The harness stopped a command this session started, because it held 1,412 processes and one run may hold 1,333. The command was: make test. Most of its processes were git (1,377). It kept starting new processes, so find out why before running it again.
```

1. **A Claude Code developer is told at their next shell command.** The harness's check before that command refuses it once, with these words and the line "This command was not run. Run it again if you still need it." The words wait in a file in the run's folder in the harness's state, which the session cannot write. The check takes the file away as it answers, so one stop refuses one command. If it cannot read the file it allows the command, as it does today for a call it cannot read.
2. **A session that ends before it was told** has the words put at the top of the run's next prompt to a developer.
3. **A Codex developer cannot be told while the session goes on.** The command is stopped, the session is ended, and the run is handed back to the developer with the words.
4. **A session ended under section 3 point 5** is handed back in the same way.
5. **A check that was stopped** has failed because of the change. The words go to the developer as the check's failure.

A hand back under points 3 to 5 takes the route a failing check takes today and spends a repair attempt. When no attempt is left, the run ends as it does for any failing check, with these words as the reason, and goes to the development manager on the list she already has. No new cause of a stop and no new waiting record is added.

A reviewer's session is watched and stopped in the same way. What was stopped is recorded on the run. A reviewer's session that has to be ended is treated as a review that gave no verdict is today.

### 7. What is recorded

Each stop is written to the run's log and to the run's record: when, the command with secrets masked and cut at 200 bytes, how many processes it held, the limit, the user's total, the three most common programs with their counts, and whether the session went on. The record keeps the last ten. `yoyo status` and the run's card show the latest in one line. The record says it was the change's own doing, so [the rule for a machine that could not start a program](waiting-out-failures.md) never counts that check as the machine's failure. Another run's check that failed in the meantime still falls under that rule.

The field added to the run's record is one an older build can do without, so it follows [the decision on records several builds share](../decisions/records-shared-across-builds.md) and raises no version.

## Restarts

The watch keeps nothing that has to survive. A harness that stops between pausing and killing leaves paused processes that still carry the run's identifier. The scheduler's next start and every maintenance pass already find those, and their kill signal ends a paused process. A harness that takes a session up again starts watching it as it does so.

## What this does not catch

- A process that cleared its environment, left the process group, and whose parents have all ended is counted for nobody. It is named and not stopped, as today.
- A process marked by a test with another run's identifier counts for that identifier. The harness's own tests do this with a few processes.
- Commands the harness runs outside a run, such as the merge queue's checks, carry no run's identifier and are not watched.
- A program that fills the machine within a second is stopped after the harm and not before it. The pause and the kill need no new process, so the harness can still end it.

## Considered and not chosen

- **The operating system's own limit on processes, set for each session.** It counts all of the user's processes and not one run's, so a low limit would stop every run.
- **Ending the whole session every time.** It throws away the developer's work and tells them nothing.
- **Asking the processes to end first.** It gives a runaway ten more seconds to grow.
- **Letting the developer stop their own processes from the sandbox.** It would widen what a session may reach, and a machine with no room cannot start the command that does it.
- **Having the harness's check run after each command as well, to tell the developer sooner.** It would start one more program for every command of every session, for something that is rare.

## Build pieces

Both build on yoyodyne-6878g and start after it lands, because they use its reading and change the same files.

1. **Counting and stopping**, about 600 changed lines: sections 1 to 5, the setting, the line in the run's log, and a check that was stopped being the change's failure. The program names come from each provider's adapter.
2. **Telling the developer, and the record**, about 450 changed lines: section 6 points 1 to 4, and section 7's record, status line and card. It starts after piece 1.

Piece 1 is useful alone: the machine is protected and the run's log says why. Until piece 2 lands, a developer sees only that their command was killed.

Before writing piece 1, the builder looks at the processes of one real session of each provider and records which process group a command runs in and which programs are the session's own. If a command cannot be told from the session's own programs, the builder stops and asks the architect.

## What a reviewer can check

- A command under a run's identifier that keeps starting processes is stopped at the limit. The process standing for the session, another run's process and an unmarked process are still running afterwards.
- The same holds when each new process outlives its parent.
- A process that appears between the first reading and the pause is stopped too.
- Counting and stopping are shown to start no program, with a process runner that fails the test if it is asked to start one.
- After a session's last reply, leftovers over the limit are stopped at once, and leftovers under it get the usual wait.
- The next shell command after a stop is refused once with the words, and the one after it is allowed.
- A session that ended before it was told has the words in the next prompt.
- A Codex session is ended and handed back with the words.
- A check over the limit is a failure of the change, and the run does not wait for the machine.
- A setting above a quarter of the machine's limit is held to the quarter, and `yoyo doctor` says so.
- The tests that start real processes run on macOS and on Linux, each with a low limit so that they never load the machine.
