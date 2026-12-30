---
id: stopping-what-a-run-started
kind: design
title: Stopping every process a run started when the run ends
supports:
    - v1-goals
covers:
    - internal/execution/runprocesses.go
    - internal/execution/runprocesses_connections.go
    - internal/execution/runprocesses_connections_linux.go
    - internal/execution/runprocesses_darwin.go
    - internal/execution/runprocesses_linux.go
    - internal/execution/runprocesses_lsof.go
    - internal/execution/runprocesses_other.go
    - internal/execution/runprocesses_systemread.go
    - internal/execution/runprocesses_inuse.go
    - internal/execution/startedby.go
checked_at: 53445783cc87524180e24a9be953f0e418caafe8
built: built
parent: developer-runs
status: active
revision: 6
changed:
    action: amended
    by: architect
    at: 2026-12-30T23:24:10.941692Z
    reason: The work on documents that no longer match what is built (yoyodyne-hczrn). Corrects the two findings that sent document-204.1 back. The status example for a process in use now has the words the harness prints. The exceptions section now says how the second extra sign works and why it is safe; the design on stopping a runaway command describes that sign too in its section 4, on main since 53445783cc87. As before, this revision names the exceptions for a run over its process limit (yoyodyne-2hhyz), says that each signal goes to one process and never to a group, and describes the build pieces as finished.
approved:
    policy: approvals.designs
    revision: 6
    by: harness
    at: 2026-12-30T23:24:10.941692Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 207, for document-207.1 under the automatic approval policy
---
# Stopping every process a run started when the run ends

Part of: overview > developer-runs

This design answers the item on stopping every process a run started (yoyodyne-ifd.428.218). It serves the goal that implementation tasks are isolated in worktrees the harness manages: a run's work must not outlive the run and reach into later runs. Decision 6, on a process that something still alive is using, answers the item on the helper check (yoyodyne-ifd.428.233).

All of it is built. The code was read at main 719874b54 on December 30, 2026; no test was run for this account.

## What happened

In the operator's game server plugin project, a developer run started a Java test server at 19:35 PST on November 26, 2026. About 14 hours later it was still running, with these traits:

- it was listening on a local port;
- its working directory was in the run's scratch folder;
- its parent was process 1, and it led its own process group.

The developer and the reviewer could not stop it from inside the sandbox, and ending the run did not stop it. A server left holding a port can make a later run's tests fail for a reason that has nothing to do with that run's change.

At that time the harness ended a session only by ending its process group. A process that left the group, as this one did, was out of reach. The developer's question asked how the harness can tell which processes outside the group are the run's.

## Decision 1: a run's processes carry its identifier

The harness puts `YOYODYNE_RUN_ID`, set to the run's identifier, in the environment of every developer session, every reviewer session, and every check it runs for that run. A process passes its environment to the processes it starts unless it is made to clear it. A server started by a test started by a shell keeps the identifier after it leaves the group and after its parent ends.

The identifier is the run's own, so two runs never share one, and attempts within one run share it on purpose.

## Decision 2: what counts as the run's, and what is only named

The harness lists the processes of the user it runs as. It never looks at another user's processes, at process 1, or at the harness's own process and the processes it descends from.

For each process it reads the environment the process started with. On macOS this is the kernel's argument and environment record for the process. On Linux it is the process's environ file. macOS can withhold that record. On November 27, 2026, in a developer run's sandbox, it gave no environment for a test process running /bin/sleep, while it gave one for the same kind of process started from the Go test binary. A process whose environment cannot be read is treated as carrying no identifier. It is never taken to be the run's on that account alone.

A process is the run's when any of these holds, and is stopped unless Decision 6 leaves it running:

- its starting environment carries this run's identifier;
- a process it descends from, still running, carries this run's identifier;
- it holds the file the harness already hands a launch to tell whether anything from it still lives.

A process that carries another run's identifier is that run's, whatever it descends from or holds.

The second sign covers a run's own program starting a system program whose environment macOS withholds. It is as safe as the first, because the parent's identifier shows the run started the chain. A process whose parents have all ended passes to process 1 and loses this sign. That is accepted: it is then named as the next paragraph says.

A process whose working directory is inside the run's worktree or scratch folder, but which shows none of these signs, is **never stopped** by this decision. It is named on the run and on `yoyo status`, with the words "not stopped: it carries no sign that this run started it". Where its environment could not be read, the words are "not stopped: its starting environment could not be read, and it carries no other sign that this run started it". This is the case of a process that cleared its environment, of a system program whose environment is withheld, and also of a person's own shell opened in the worktree.

**Stopping the wrong process is the worse mistake.** It can destroy a person's work, or another run's, and nothing brings that back. A process missed is named and can still be stopped, so a miss costs a port or some memory until someone acts.

The maintenance pass works outside any sandbox. Its account says whether macOS gives the harness the environment of a system program such as /bin/sleep there. A test covers the second sign with a child whose environment the test's process list hides and whose parent carries the identifier.

Rejected: stopping any process in the run's folders whose environment cannot be read, because a person's shell in the worktree is such a process. Rejected: matching processes by command name, because a person runs the same commands.

For a run over its process limit, two further signs are used, as [the exceptions](#exceptions-for-a-run-over-its-process-limit) say.

## Decision 3: when it runs

1. **When a developer or reviewer session ends**, before the harness starts the run's next step. Nothing of that session should be running while the checks run.
2. **When the run ends, however it ends**: approved, failed, stopped, kept for a continuation, or paused for a move onto a new build. A run kept for later starts fresh sessions when it goes on, so nothing left from before is of use to it.
3. **On the scheduler's start and on every maintenance pass.** These cover a harness that stopped or crashed between a session's end and the stop. The pass finds every process carrying a run's identifier, of any run. It stops one only where that run's record shows no session and no check going now.

A process is never stopped while a session or check of its own run is going, except where the run is over its process limit, as [the exceptions](#exceptions-for-a-run-over-its-process-limit) say. The code that ends the session or the run makes the first two calls itself, before it lets go of the run.

## Decision 4: how a process is stopped

1. When it finds a process, the harness records its number and the time it started.
2. Before every signal, it reads the start time again. If the number now belongs to a process started at a different time, that process is left alone. It also reads the process's connections again, and leaves it running if Decision 6 now holds.
3. It sends the stop signal to each process it found, by that process's own number. It never signals a whole process group, because a group can hold a process that is not the run's or that Decision 6 leaves running.
4. It waits up to 10 seconds, then sends the kill signal and waits up to 5 more seconds.
5. A process that is gone is stopped.

The harness runs outside the developer's sandbox, so the sandbox that stopped the developer and the reviewer does not stop it.

## Decision 5: a process that could not be stopped is named

A process the harness could not stop is written into the run's record with:

- its number;
- its command;
- every address and port it listens on, read as Decision 6 reads connections: with `lsof` on macOS, and on Linux from the process's entries under /proc and by asking the kernel;
- why it could not be stopped.

The same record is kept for a process named under Decision 2. The record names at most 20 processes from one stop. `yoyo status` shows each one under its run, for example:

```text
a process this run started is still running: process 4242, java, listening on 127.0.0.1:25565; the harness could not stop it: permission refused
```

Every maintenance pass tries again and clears the line once the process is gone. A process still running after three passes files one report to the development manager, naming the run, the process and the port. A named process that carries no sign of the run is shown and never reported, because only a person can say whether it is theirs.

## Decision 6: a process something still alive is using is left running

The case that matters is a build server or other helper a run started, which another run, a person, or the harness itself has connected to since. Stopping it would break work that is not this run's.

Before any stop under Decision 3, whichever of its three points calls it, the harness reads each found process's open local connections: connections over 127.0.0.1 or the machine's other loopback addresses, and connections over a socket file. On macOS it reads them with `lsof`. On Linux it reads them from the process's entries under /proc and by asking the kernel for its open sockets, without running `lsof`. For each connection it finds the process at the other end.

A found process is **in use, and left running**, when any of its open local connections leads to:

- a process this stop would leave alone: another run's process while that run has something going, a person's process, or the harness's own; or
- a process the harness cannot find, or a connection whose other end it cannot read.

The second case leans toward leaving the process running for the same reason as Decision 2: stopping the wrong process is the worse mistake.

These are **not** use:

- a port the process listens on with nothing connected;
- a connection to another process the same stop is stopping.

Connections are read when the process is found and again before every signal, as Decision 4 says, so a connection made between one look and the next keeps the process running.

An in-use process is written into the run's record and shown on `yoyo status` under its run, naming the process at the other end, for example:

```text
a process this run started is still running: process 4242, gradle, listening on 127.0.0.1:5000, left running because process 5150 (java, run run-1a2b3c4d) is connected to it over TCP between 127.0.0.1:5000 and 127.0.0.1:61000
```

Being in use is not a fault, so it never counts toward the three passes of Decision 5 and files no report. Every maintenance pass checks it again. Once nothing that would be left alone is connected, that pass stops it and clears the line.

This decision does not apply to a run over its process limit, as [the exceptions](#exceptions-for-a-run-over-its-process-limit) say.

## Exceptions for a run over its process limit

One run can start so many processes that no other work on the machine can start any. [The design on stopping a runaway command](stopping-a-runaway-command.md) counts what each run holds while its sessions and checks are going, and stops the command that takes a run over its limit (yoyodyne-2hhyz). For such a run, and only while it is over its limit, four decisions above give way.

**Decision 2, which processes are the run's.** Two more signs count. Each is enough even where the process's parents have all ended and its environment cannot be read. A process carrying another run's identifier is still never stopped.

- **It is in the process group the harness made for that run's session or check.** Only what that session or check started is in that group.
- **It is in a group the stopped command made for itself.** A developer's shell often puts a command in a group of its own, and macOS withholds the environment of the shells such a command is made of. Once their parents have ended, the group is all that shows whose they are. This sign is safe because the harness starts every session and check in a login session of its own, and the operating system lets a process join a group only inside its own login session. So a person's process, or another run's, cannot be in the command's group. The harness also leaves out any group that holds a session or check it is watching, or the harness itself.

**Decision 3, when a process is stopped.** Its processes may be stopped while its own session or check is going.

**Decision 4, how a process is stopped.** Its processes are paused and then killed. They get no stop signal and no ten seconds, because a program that keeps starting copies of itself would use that time to start more. The start time is still compared before every signal, and each signal still goes to one process.

**Decision 6, on a process something is using.** It does not apply. Reading connections on macOS starts a program, which may be impossible at that moment, and leaving a runaway command going harms every run on the machine.

The design on stopping a runaway command says how the counting, the choice of what to stop, and the pausing and killing work. Everything else here holds for such a run too. The stop at the end of its session, the stop at the end of the run, and the maintenance pass keep to the decisions above without these exceptions.

## Where it lives

The search and the stop belong to `internal/execution`, the package the provider adapters hand each command to. It starts the commands for both providers, so one owner both marks a process and stops it. The code that reads another process's environment, working directory and connections is split by operating system: on macOS it uses the kernel's process records and `lsof`, and on Linux it reads /proc and asks the kernel.

The orchestrator calls it at the end of a session and of a run, in `internal/orchestrator/runprocesses.go`. The scheduler's start and the maintenance pass call it as point 3 of Decision 3 says, in `internal/maintain/leftovers.go`. Neither keeps a list of its own.

The stop for a run over its limit is in the same package, in `internal/execution/runwatch.go`, and belongs to the design on stopping a runaway command.

## Not covered here

Checks the merge queue runs on a candidate belong to a queue entry rather than a run. They are left as they are. The same rule can later mark them with the entry's identifier, as a separate item.

## Alternatives rejected

- **The file handed to a launch, alone.** The reported server never held it: the shell tool in a Claude Code session does not pass it on.
- **The working directory, alone.** It would have caught the reported server. It would also stop a person's shell opened in the worktree, and miss a server that moves to the root folder.
- **Watching the process tree while the session runs.** A server that starts itself in the background passes to process 1 between one look and the next. The later watch for a run over its limit counts processes for a different purpose and does not replace this stop.
- **Process groups alone.** That is how this server got away.
- **Grouping the processes in the kernel.** macOS has nothing like Linux's control groups.
- **Leaving every marked process running while it listens on a port.** Every leftover test server listens, so nothing would ever be stopped, and the reported server would still be running.
- **Stopping an in-use process and letting its users start another.** A build another run has under way would fail for a reason that has nothing to do with that run's change, which is the harm this design exists to prevent.

## Build pieces

All have landed:

1. The identifier in the environment, the search for each operating system, the stop of Decision 4, the calls at the end of a session and of a run, and the record and status line of Decision 5 (yoyodyne-ifd.428.218).
2. The calls from the scheduler's start and from maintenance, and the report after three passes (yoyodyne-ifd.428.218.1).
3. Decision 6: reading each process's local connections and the processes at their other ends, leaving an in-use process running, and its record and status line (yoyodyne-ifd.428.218.2). Its tests were made to run on Linux as well as on macOS afterwards (yoyodyne-ifd.428.237).

The exceptions for a run over its process limit were built with the first piece of the design on stopping a runaway command (yoyodyne-2hhyz).

## What a reviewer can check

- A test session starts a child that leaves the run's process group and its session and keeps listening on a port. When the run ends, the child is gone.
- A process with its working directory in the worktree and no identifier is named on the run and on status, and is still running afterwards.
- A process number reused by a process with a different start time is not signalled.
- A process that ignores the stop signal is gone after the kill signal.
- A process that cannot be signalled is shown on status with its number and port.
- A harness stopped between a session's end and the stop finds the process on its next start or maintenance pass and stops it. A process of a run with a session still going is left alone.
- Another run's process, which carries that run's identifier, is untouched.
- A marked process of a run with nothing going, with an open local connection from a process that carries no identifier, is left running and shown on status naming that process. After that connection closes, the next maintenance pass stops it.
- A marked process that only listens, with nothing connected, is stopped.
- A connection made after the process was found but before the signal keeps it running.
- make test passes.
