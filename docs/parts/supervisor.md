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
checked_at: da65beed1fd0ca48da51ce1acf3a2223c3e9eb6c
built: built
parent: overview
passages:
    - id: p9.1
      at: rules-that-must-hold/1
      words: One supervisor per product. It holds the product's
      changed: 9
    - id: p9.2
      at: rules-that-must-hold/2
      words: Started parts outlive the supervisor. A supervisor that
      changed: 10
    - id: p9.3
      at: rules-that-must-hold/3
      words: A failing part is left down, not restarted
      changed: 10
    - id: p9.4
      at: rules-that-must-hold/4
      words: The supervisor asks the AI provider only about
      changed: 10
    - id: p9.5
      at: rules-that-must-hold/5
      words: The scheduler is never stopped to take up
      changed: 10
    - id: p9.6
      at: rules-that-must-hold/6
      words: No moment with nothing serving. The dashboard is
      changed: 9
    - id: p9.7
      at: rules-that-must-hold/7
      words: Earlier copies are stopped. A part keeps a
      changed: 9
    - id: p9.8
      at: rules-that-must-hold/8
      words: Nothing is restarted while the provider is down.
      changed: 10
    - id: p9.9
      at: rules-that-must-hold/9
      words: The maintenance pass changes a work item's status
      changed: 10
    - id: p9.10
      at: rules-that-must-hold/10
      words: A stop signal always works. The first stop
      changed: 10
    - id: p9.11
      at: rules-that-must-hold/11
      words: The stall reading asks no model. Anything that
      changed: 9
    - id: p9.12
      at: rules-that-must-hold/12
      words: yoyo doctor only reads. It installs, authenticates, restarts
      changed: 10
evidence:
    - name: the three jobs that run AI sessions
      passage: p9.4
      kind: judgment
      names: internal/cli/product.go starts the document check and the daily document pass inside the supervisor and gives the maintenance pass the sandbox checks; internal/cli/doccheck.go, docupkeep.go and sandboxcheck.go make their provider calls.
    - name: what doctor reads of slack.env
      passage: p9.12
      kind: judgment
      names: internal/doctor/slack.go calls InspectSlackEnv in internal/harnesssecrets/slackenv.go, which compares the tokens and reports no value.
status: active
revision: 10
changed:
    action: amended
    by: architect
    at: 2026-12-30T06:42:17.29197Z
    reason: 'Report 3f6c72ae from the developer clearing away ended AI sessions (yoyodyne-nw3mq): this section said the supervisor asks no provider anything, but the document check after a landing, the daily document pass and the live sandbox checks run AI sessions inside it. The rule now names the three. The last rule also takes the correction still owed on publishing this document (yoyodyne-80xto): yoyo doctor reads the Slack tokens in slack.env to compare them, and prints none. Read at main e80418ca3. Six other rules are shortened with the same meaning, to stay within the size limit.'
    outcomes:
        - passage: p9.2
          outcome: wording-only
        - passage: p9.3
          outcome: wording-only
        - passage: p9.4
          outcome: already-true
          names: the three jobs that run AI sessions
        - passage: p9.5
          outcome: wording-only
        - passage: p9.8
          outcome: wording-only
        - passage: p9.9
          outcome: wording-only
        - passage: p9.10
          outcome: wording-only
        - passage: p9.12
          outcome: already-true
          names: what doctor reads of slack.env
    impact:
        passages:
            - passage: p9.4
              answers:
                - item: yoyodyne-0i1dw
                  why: It asks that documents agree with the code and with each other. Its owed correction to this part is the paragraph on releases, which is in another section and is not touched.
                - item: yoyodyne-80xto
                  why: It publishes the corrected rule on what yoyo doctor reads, which this revision carries. It says nothing about AI sessions in the supervisor.
                - item: yoyodyne-dyot
                  why: It is about the reason and time written into a revision's header, and names this file only as an example. No rule here bears on it.
                - item: yoyodyne-nw3mq
                  why: It clears away ended AI sessions that the supervisor and other parts started, so it already rests on the supervisor running such sessions. The corrected rule says what it found and changes no limit or behaviour of the run.
                - item: yoyodyne-wk3ma.3
                  why: It asks that every document be brought to agree with the code, and this revision does that for one rule.
            - passage: p9.12
        follows:
            - Nothing is built from this. Both rules now describe code already on main at e80418ca3.
approved:
    policy: approvals.designs
    revision: 10
    by: harness
    at: 2026-12-30T06:42:17.29197Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 23, for document-23.1 under the automatic approval policy
---
# Supervisor

Part of: overview

This describes how the supervisor part works now. It was written on December 8, 2026 from main commit fbc86ebd525f. For each folder it covers, the package description at the top of the main file was read. Also read were the restart limits, the interfaces each started process answers, and the move onto a new build. The tests and most function bodies were not read. Where this description says nothing about something, that is why.

The design it builds is [management and supervision](../designs/management-and-supervision.md).

- [The director](../designs/director.md): the layer above every factory's supervisor on one machine. It shows all the factories in one place, alerts when one stops, lists the decisions waiting on the operator, updates the factories together, and coordinates one change across several products. It acts on a factory only through that factory's own commands. Its status view across the factories, its watch, which tells the operator when one stops or when a factory's list of decisions waiting on him grows, its list of those decisions (`yoyo director waiting`), and its view of every factory's document tree (`yoyo director documents`) are built in `internal/director`, each reaching a factory the one way `reach.go` holds, and so is its asking every factory at once to take up its newest build (`yoyo director update`, through each factory's own `yoyo update`); and so is [the one dashboard](../designs/one-dashboard.md) (`yoyo director dashboard`, in `internal/machinedash`): its All factories page, its menu of factories, its Document trees page, drawn from `yoyo director documents --json`, its sign in with its shared token or a person's own, and each factory's pages and acts forwarded to that factory's own dashboard, and run beside the watch by a launch agent of its own; the rest of the director is designed and not yet built.

## What the part does

Each product has one supervisor: one long-running process, started by `yoyo start`. It starts every part of the product that the configuration's services section turns on, keeps each one running, and stops restarting one that keeps failing. The parts it starts are the Slack process, the dashboard and the scheduler. Each is a process of its own that records that it is running and holds a lease. The supervisor also runs the tracker's server where the project uses one.

Beyond starting and stopping, it does five things.

- **It moves the parts onto a new build.** It watches the binary the parts are started from. When that file is replaced, it moves each part onto the new build, then re-executes itself into the new build. `yoyo update` says how far that move has got, from the supervisor's record; it records and stops nothing, because the move needs no asking.
- **It rebuilds the binary.** In a harness developing itself, the binary is built from the checkout it develops. It is built again when main lands a change under `cmd`, `internal`, `go.mod` or `go.sum`, at the first thirty-second look at which the day has room for the move the build causes: at once where no developer run is counted against a slot and the day's moves have held work back no more than 25 of their 30 minutes, and while runs are counted only where they have held no more than 10. Otherwise the landing is kept, and newer landings join it, until a look that allows it, a new day beginning at midnight local time ([how often the factory moves onto a new build](../decisions/how-often-the-factory-moves-onto-a-new-build.md); `runstate.BuildMoveDay`). While a landing is kept, the supervisor's record carries which landing, since when and why (`runstate.KeptLanding`), which `yoyo status`, the factory health check and the pass's rebuild step say. A change that touches only documents builds nothing.
- **It runs the maintenance pass.** This is a pass the supervisor takes itself, by default every ten minutes. Each pass is written down with every step it took and every step it skipped, and why.
- **It notices when the harness has gone quiet.** The stall reading is taken by plain code reading the records, which keeps running whatever else stops.
- **It writes the bd script.** Before any part of the product starts, it writes a small script named `bd` into `tools/path` in the state directory, and it looks again every five minutes, writing it again where it differs (`internal/cli/bdscript.go`, `internal/hookbd`). Every process the harness launches has that folder first on its search path, so bd's own Git hooks do nothing in the managed repository and every other bd call reaches the real bd. `yoyo doctor` reports a missing or wrong script under `bd-script`.

`yoyo doctor` belongs to this part too. It answers whether work can run on this machine and, where it cannot, gives a command that puts it right. Also here are the machine home, where the harness keeps what it keeps on this machine, and the launch agent that starts the supervisor with the machine on macOS.

## Rules that must hold

**One supervisor per product.** It holds the product's supervisor lease.

**Started parts outlive the supervisor.** A supervisor that comes back finds its parts through their leases and takes them back as they are, never restarting them.

**A failing part is left down, not restarted forever.** A part that dies within two minutes of starting has failed quickly. Five quick failures in a row are restarted, each after a wait that doubles from one second up to thirty. The next leaves the part down, reported as not working. A part that ran longer starts a fresh count. A part that cannot start at all, such as Slack with no tokens stored, is reported at once.

**The supervisor asks the AI provider only about documents and the sandbox.** Three jobs inside it run AI sessions: the document check after a landing, the daily document pass, which writes through the architect's document upkeep conversation, and the live sandbox checks. Otherwise it invokes no role itself. A part it starts passes every check it would pass if started by hand, and holds no more than that. The configuration says which parts run and grants nothing.

**The scheduler is never stopped to take up a build.** Stopping it would leave every run it hosts, though kept, standing still until it starts again. So it moves onto a new build itself, between runs, which costs no run any time, and the supervisor waits for it. The supervisor stops it only when the move has not begun by its limit or has run too long. That restart is the ordinary one, and what the scheduler had put aside for the move is kept.

**No moment with nothing serving.** The dashboard is moved by starting its replacement, confirming it is ready, and only then stopping the old one. The Slack process is restarted only between two of its passes.

**Earlier copies are stopped.** A part keeps a record of each start the supervisor made of it. Copies the supervisor started before the current one are stopped. Copies nobody can account for are named, not stopped.

**Nothing is restarted while the provider is down.** While the provider is not answering or not logged in, the maintenance pass holds every restart it would make, and says so.

**The maintenance pass changes a work item's status in one case only.** Settling interrupted runs is `yoyo reconcile`, which records each settlement with a note. The release step adds notes to release items. It also closes a release item that the run landing its notes left open only for its tag, once origin holds that tag, and the close records the tag and the commit it names (`internal/releasecut/owed.go`).

**A stop signal always works.** The first stop signal asks the process to stop. Normal handling is put back at once, so a second signal ends the process. If it has not stopped by itself within its grace period, it exits where it stands.

**The stall reading asks no model.** Anything that asks a model pauses when provider usage runs out, which is exactly when the factory goes quiet. The stall reading notices and records. It restarts nothing.

**`yoyo doctor` only reads.** It installs, authenticates, restarts and edits nothing, and prints no credential's value. It reads one only where `slack.env` assigns Slack tokens, to compare them with the services files. Every finding that is not healthy comes with a command somebody can paste.

## What it connects to

**The scheduler, the dashboard and Slack.** The supervisor starts them and moves them onto new builds. What each does is its own part: [the backlog order and scheduler](backlog-order-and-scheduler.md), [the dashboard](dashboard.md) and [Slack](slack.md).

**The run records.** The maintenance pass rebuilds the index of run records, settles what interrupted runs left behind through `yoyo reconcile`, and stops leftover processes of runs that have ended. It reports a process still running after three passes to the development manager once.

**The tracker.** The maintenance pass cleans up the tracker's store when it has grown, measures it weekly, and rebuilds it from its export when it is too large or too slow. It warns the development manager when the store is past its limits. It reads the tracker's export, which is committed to Git, for keys and tokens, and names the item and the kind of secret without the value. Those rules are in the [tracker store size design](../designs/tracker-store-size.md).

**The provider's sandbox.** Once a day, and when the installed version changes, the maintenance pass runs the [live sandbox checks](../designs/live-sandbox-checks.md) on Claude Code. It records each result, and tells the development manager of a failing check.

**Releases and the checks on main.** Where `approvals.releases` is `automatic`, the maintenance pass cuts a release the Lead Product Manager decided, beside the pass rather than inside it. Where it is `human`, the default, a person cuts it, and the pass says so once on the release item. Under either, the pass looks for a pushed release tag GitHub never published, and may ask GitHub once to run its release workflow again ([the release guide](../guides/release-cuts-and-unpublished-tags.md)). While a release cut is under way, or the supervisor is itself running the checks on main, it takes up no new build. Neither starts while the state is being moved to the new home.

**Program managers.** The one thing a program manager may ask of the supervisor is to restart a part. A maintenance pass answers each such request, and a restart made this way is counted as if the part had died. A program manager cannot ask for a new build, and cannot have anything started, stopped or killed any other way. Moving onto a new build is the maintenance pass's own step, taken whenever a deployed build is waiting and nothing such as a release cut holds it back; nobody asks for it.

**The operator's old maintenance job.** A launch job the operator wrote by hand once did this part's work every ten minutes. Two managers of one process fought each other, so `yoyo doctor` reports the job, and the supervisor removes it when the supervisor is installed. Only a job in this user's own launch agents folder is removed. One loaded from anywhere else is reported and left alone.

**The launch agent.** On macOS it runs `yoyo start --foreground` from the binary that installed it, and only that. `yoyo setup` writes it, and the maintenance pass's `launch-agent` step writes it again where it is missing or stale (`launchd.Keep`, under [the launch agent design](../designs/launch-agent-kept-by-the-supervisor.md)), never where launchd lists it as turned off or a person declined it in `yoyo setup`, and runs launchctl only to read that list; each keeping, and a decline, is recorded in `launch-agent.json` in the supervision folder. `yoyo setup --launch-agent` clears a decline and runs `launchctl enable` on an agent turned off, and the removal command it prints also runs `launchctl disable`, so a removed agent stays away. The director's watch has a launch agent of its own, `com.yoyodyne.director`, written by the same code (`launchd.DirectorAgent`), which runs `yoyo director start --foreground` and names no product. It is set to leave the supervisor's processes running when the job itself ends. Without that setting, launchd killed every process the job had started at the end of each pass. The one dashboard has one too, `com.yoyodyne.director.dashboard` (`launchd.DirectorDashboardAgent`), installed beside the watch's by `yoyo director start` and removed by `yoyo director stop`; while it is installed for this machine home, a factory stating no `services.dashboard.serve` serves the one dashboard alone.

**Records several builds share.** While the parts move onto a new build, an older and a newer build read and write the same records. [A record several builds share keeps the fields an older build does not know](../decisions/records-shared-across-builds.md) is the decision on how such a record is kept, and on when a change raises the record's version.

## Where its code is

- `internal/supervise`: the supervisor, its restart limits, moving parts onto a new build and saying how far a move has got for `yoyo update` (`update.go`), rebuilding the binary, stopping earlier copies, why it started, the tracker's server, reading the machine's sleep history on macOS, and what a part whose settings changed under it needs.
- `internal/maintain`: the maintenance pass and its steps.
- `internal/maintenancejob`: finding and removing the operator's old maintenance job.
- `internal/launchd`: the macOS launch agent.
- `internal/doctor`: `yoyo doctor`. Its Slack check is described with [Slack](slack.md).
- `internal/home`: the machine home and the machine's identity, and the seven steps of moving the state into the machine home, carried out from `home-move.json` (`move.go`), which `yoyo home migrate` and the supervisor's move reach through run state's `CarryOutHomeMove`.
- `internal/redeploy`: which file a process was started from, whether it has been replaced, and re-executing into it.
- `internal/shutdown`: what a stop signal does.
- `internal/watchdog`: the stall reading.

## Guides for this part

- [Setting up, and checking the installation](../guides/setting-up.md): `yoyo setup`, `yoyo doctor`, and where the harness keeps its state.
- [Starting and stopping](../guides/starting-and-stopping.md): `yoyo start`, `yoyo stop`, the launch agent, and moving onto a new build.
- [The supervisor's maintenance pass, and its checks](../guides/supervisor-passes.md): what each step of the pass does and records.
- [Cutting a decided release, and a pushed release tag that was never published](../guides/release-cuts-and-unpublished-tags.md): how a release the Lead Product Manager decided is cut, by a person or by the maintenance pass, and what the pass does about a release tag GitHub never published.

## How to test it

The tests were not read for this description. What the code read shows is how it is built to be tested. A part the supervisor drives is an interface with four methods: its name, whether it is running, make it run, and stop it. The tests drive fake parts through the same contract, so restarts, limits and moves onto a new build can be run without real processes.

## Known traps

- **A part not started by the supervisor is not restarted by it.** If its settings change, `yoyo doctor` and `yoyo status` say so and give the command to stop it by hand.
- **A process cannot replace itself on every platform.** Where it cannot, a session keeps running on its old build and does everything else as before.
- **The machine's sleep history is read only on macOS.**
- **The maintenance pass measures the tracker's store for a while.** The weekly measurement holds the pass up while it runs, which is why it runs only weekly.
- **`yoyo reconcile` and `yoyo forge-check` host runs, and are asked to stop at their limit rather than killed.** Each is given fifteen minutes. At that limit it is sent the stop signal and given just over two minutes (`shutdown.KillAfter`) before it is killed, because every developer session a run it hosts starts is a process group of its own: killed outright, it would leave those sessions running with nothing reading them. Asked, it ends them and puts each run down for a restart, which a watching session takes up.