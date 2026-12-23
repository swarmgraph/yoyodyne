---
id: supervisor
kind: part
title: 'Supervisor: the one process that keeps the product''s parts running, moves them onto new builds, and takes the maintenance pass'
supports:
    - design-document-upkeep
covers:
    - internal/supervise
    - internal/maintain
    - internal/maintenancejob
    - internal/launchd
    - internal/doctor
    - internal/home
    - internal/redeploy
    - internal/shutdown
    - internal/watchdog
checked_at: 351e80af94644166c482b32e0e2f06a3486ae023
built: built
parent: overview
status: active
revision: 4
changed:
    action: amended
    by: architect
    at: 2026-12-23T08:57:49.555623Z
    reason: The 'Program managers' paragraph put the maintenance pass's own request to move onto a new build beside the restart a program manager may ask for, so it read as a program manager's request; the reviewer of the director update piece (yoyodyne-w98y3) read it that way. The code at main 351e80af (internal/supervise/host.go TakeUp, called by internal/maintain/maintain.go) shows the pass makes that request itself and program managers can ask only for a restart. The paragraph now says so; the rest of the section is unchanged.
approved:
    policy: approvals.designs
    revision: 4
    by: harness
    at: 2026-12-23T08:57:49.555623Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6723, for document-6723.1 under the automatic approval policy
---
# Supervisor

Part of: overview

This describes how the supervisor part works now. It was written on December 8, 2026 from main commit fbc86ebd525f. For each folder it covers, the package description at the top of the main file was read. Also read were the restart limits, the interfaces each started process answers, and the move onto a new build. The tests and most function bodies were not read. Where this description says nothing about something, that is why.

The design it builds is [management and supervision](../designs/management-and-supervision.md).

- [The director](../designs/director.md): the layer above every factory's supervisor on one machine. It shows all the factories in one place, alerts when one stops, lists the decisions waiting on the operator, updates the factories together, and coordinates one change across several products. It acts on a factory only through that factory's own commands. Its status view across the factories, its watch, which tells the operator when one stops or when a factory's list of decisions waiting on him grows, its list of those decisions (`yoyo director waiting`), and its view of every factory's document tree (`yoyo director documents`) are built in `internal/director`, each reaching a factory the one way `reach.go` holds, and so is its asking every factory at once to take up its newest build (`yoyo director update`, through each factory's own `yoyo update`); so are the first two pieces of [the one dashboard](../designs/one-dashboard.md), its All factories page, its menu of factories and its Document trees page, drawn from `yoyo director documents --json` (`yoyo director dashboard`), in `internal/machinedash`; the rest is designed and not yet built.

## What the part does

Each product has one supervisor: one long-running process, started by `yoyo start`. It starts every part of the product that the configuration's services section turns on, keeps each one running, and stops restarting one that keeps failing. The parts it starts are the Slack process, the dashboard and the scheduler. Each is a process of its own that records that it is running and holds a lease. The supervisor also runs the tracker's server where the project uses one.

Beyond starting and stopping, it does four things.

- **It moves the parts onto a new build.** It watches the binary the parts are started from. When that file is replaced, it moves each part onto the new build, then re-executes itself into the new build. `yoyo update` says how far that move has got, from the supervisor's record; it records and stops nothing, because the move needs no asking.
- **It rebuilds the binary.** In a harness developing itself, the binary is built from the checkout it develops. It is built again when main lands a change under `cmd`, `internal`, `go.mod` or `go.sum`. A change that touches only documents builds nothing.
- **It runs the maintenance pass.** This is a pass the supervisor takes itself, by default every ten minutes. Each pass is written down with every step it took and every step it skipped, and why.
- **It notices when the harness has gone quiet.** The stall reading is taken by plain code reading the records, which keeps running whatever else stops.

`yoyo doctor` belongs to this part too. It answers whether work can run on this machine and, where it cannot, gives a command that puts it right. Also here are the machine home, where the harness keeps what it keeps on this machine, and the launch agent that starts the supervisor with the machine on macOS.

## Rules that must hold

**One supervisor per product.** It holds the product's supervisor lease.

**Started parts outlive the supervisor.** A supervisor that comes back finds its parts through their leases and takes them back as they are. It does not kill them and start them again.

**A failing part is left down, not restarted forever.** A part that dies within two minutes of starting has failed quickly. Five quick failures in a row are restarted, each after a wait that doubles from one second up to thirty. The next one leaves the part down and reports it as not working through the usual status surfaces. A part that ran longer than two minutes before dying starts a fresh count. A part that cannot start at all, such as Slack with no tokens stored, is reported at once without spending the five tries.

**The supervisor asks no provider anything.** It is not a second way of invoking roles. A part it starts passes every check it would pass if started by hand, and holds no more than that. The configuration says which parts run and grants nothing.

**The scheduler is never stopped to take up a build.** Stopping it would leave every run it hosts standing still until it starts again: each run is kept and continued on the next start, but none moves in the meantime. Moving between runs costs no run any time. So it moves onto a new build itself, between runs, and the supervisor waits for it. The supervisor stops it in one case only: when the move has not begun by its limit, or has run too long. That restart is the ordinary one, and what the scheduler had already put aside for the move is kept.

**No moment with nothing serving.** The dashboard is moved by starting its replacement, confirming it is ready, and only then stopping the old one. The Slack process is restarted only between two of its passes.

**Earlier copies are stopped.** A part keeps a record of each start the supervisor made of it. Copies the supervisor started before the current one are stopped. Copies nobody can account for are named, not stopped.

**Nothing is restarted while the provider is down.** While the provider is not answering or not logged in, the maintenance pass holds every restart it would choose to make, and says so.

**The maintenance pass writes no work item status of its own.** Settling interrupted runs is `yoyo reconcile`, which records each settlement with a note. The release step only adds notes to the release item it cut.

**A stop signal always works.** The first stop signal asks the process to stop. The operating system's normal handling of the signal is put back at that moment, so a second signal ends the process. If it has not stopped by itself within its grace period, it exits where it stands.

**The stall reading asks no model.** Anything that asks a model pauses when provider usage runs out, which is exactly when the factory goes quiet. The stall reading notices and records. It restarts nothing.

**`yoyo doctor` only reads.** It installs, authenticates, restarts and edits nothing, and reads no credential's value. Every finding that is not healthy comes with a command somebody can paste.

## What it connects to

**The scheduler, the dashboard and Slack.** The supervisor starts them and moves them onto new builds. What each does is its own part: [the backlog order and scheduler](backlog-order-and-scheduler.md), [the dashboard](dashboard.md) and [Slack](slack.md).

**The run records.** The maintenance pass rebuilds the index of run records, settles what interrupted runs left behind through `yoyo reconcile`, and stops leftover processes of runs that have ended. It reports a process still running after three passes to the development manager once.

**The tracker.** The maintenance pass cleans up the tracker's store when it has grown, measures it weekly, and rebuilds it from its export when it is too large or too slow. It warns the development manager when the store is past its limits. It reads the tracker's export, which is committed to Git, for keys and tokens, and names the item and the kind of secret without the value. Those rules are in the [tracker store size design](../designs/tracker-store-size.md).

**Releases and the checks on main.** The maintenance pass cuts a release the Lead Product Manager decided, beside the pass rather than inside it. While a release cut is under way, the supervisor takes up no new build.

**Program managers.** A maintenance pass may restart a part a program manager asked to have restarted, counted like a death. That restart is the only thing a program manager can ask of the supervisor. Separately, the pass itself asks the supervisor to move onto a new build once one is in place and nothing it waits for is under way; no program manager asks for that, and it is how a factory moves onto a new build by itself. The pass may not start, stop or kill anything any other way.

**The operator's old maintenance job.** A launch job the operator wrote by hand once did this part's work every ten minutes. Two managers of one process fought each other, so `yoyo doctor` reports the job, and the supervisor removes it when the supervisor is installed. Only a job in this user's own launch agents folder is removed. One loaded from anywhere else is reported and left alone.

**The launch agent.** On macOS it runs `yoyo start --foreground` from the binary that installed it, and only that. The director's watch has a launch agent of its own, `com.yoyodyne.director`, written by the same code (`launchd.DirectorAgent`), which runs `yoyo director start --foreground` and names no product. It is set to leave the supervisor's processes running when the job itself ends. Without that setting, launchd killed every process the job had started at the end of each pass.

## Where its code is

- `internal/supervise`: the supervisor, its restart limits, moving parts onto a new build and saying how far a move has got for `yoyo update` (`update.go`), rebuilding the binary, stopping earlier copies, why it started, the tracker's server, reading the machine's sleep history on macOS, and what a part whose settings changed under it needs.
- `internal/maintain`: the maintenance pass and its steps.
- `internal/maintenancejob`: finding and removing the operator's old maintenance job.
- `internal/launchd`: the macOS launch agent.
- `internal/doctor`: `yoyo doctor`. Its Slack check is described with [Slack](slack.md).
- `internal/home`: the machine home and the machine's identity.
- `internal/redeploy`: which file a process was started from, whether it has been replaced, and re-executing into it.
- `internal/shutdown`: what a stop signal does.
- `internal/watchdog`: the stall reading.

## Guides for this part

- [Setting up, and checking the installation](../guides/setting-up.md): `yoyo setup`, `yoyo doctor`, and where the harness keeps its state.
- [Starting and stopping](../guides/starting-and-stopping.md): `yoyo start`, `yoyo stop`, the launch agent, and moving onto a new build.
- [The supervisor's maintenance pass, and its checks](../guides/supervisor-passes.md): what each step of the pass does and records.

## How to test it

The tests were not read for this description. What the code read shows is how it is built to be tested. A part the supervisor drives is an interface with four methods: its name, whether it is running, make it run, and stop it. The tests drive fake parts through the same contract, so restarts, limits and moves onto a new build can be run without real processes.

## Known traps

- **A part not started by the supervisor is not restarted by it.** If its settings change, `yoyo doctor` and `yoyo status` say so and give the command to stop it by hand.
- **A process cannot replace itself on every platform.** Where it cannot, a session keeps running on its old build and does everything else as before.
- **The machine's sleep history is read only on macOS.**
- **The maintenance pass measures the tracker's store for a while.** The weekly measurement holds the pass up while it runs, which is why it runs only weekly.