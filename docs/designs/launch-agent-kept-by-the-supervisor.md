---
id: launch-agent-kept-by-the-supervisor
kind: design
title: The supervisor writes the product's login launch agent itself, and puts it back when it goes missing or goes stale
supports:
    - v1-goals
    - milestone-goals
covers:
    - internal/launchd
    - internal/cli/setup.go
    - internal/cli/status.go
    - internal/health/observe.go
checked_at: 5da0ae07eb7629553b7a2305837dc57f39c9118a
built: partly built
parent: supervisor
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-30T17:23:34.363725Z
    reason: 'Corrects the built mark, which still said proposed. Both build pieces landed on December 25, 2026 (yoyodyne-ifd.434.59.1 and yoyodyne-ifd.434.59.2). The mark is partly built and not built, because the design also asks the dashboard to show what starts the product at login, and nothing under internal/dashboard does at 5da0ae07e. The section now names that missing part. This answers both findings of the review that refused document-102.1: the mark, and a false sentence on the size of the pieces, which is gone. No decision changes. It is one of the four corrections yoyodyne-hczrn asks for.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-30T17:23:34.363725Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 103, for document-103.1 under the automatic approval policy
---
# The supervisor writes the product's login launch agent itself, and puts it back when it goes missing or goes stale

Part of: overview > supervisor

This design answers the item on the launch agent that puts itself back (yoyodyne-ifd.434.59). It serves the autonomy goal, which is one of the two standing goals. It also serves the milestone goal of a week on Yoyodyne's own repository in which no hour passes with ready work waiting and a developer slot idle, because a factory that stays down after a restart leaves every slot idle until a person notices. And it serves operating rule 6de828a8: Slack, the dashboard, the scheduler and maintenance are started, stopped, restarted and moved onto a new build by the product, not by a person.

It was written from main at commit bf96e1133242. The code read was `internal/launchd/launchd.go`, `ensureLaunchAgent` in `internal/cli/setup.go`, `launchAgentAtLogin` in `internal/cli/status.go`, `readAtLogin` in `internal/health/observe.go`, `internal/supervise/update.go`, and the [supervisor part](../parts/supervisor.md).

## The problem

On macOS the factory comes back after a restart only if a launch agent in `~/Library/LaunchAgents` starts `yoyo start --foreground` at login. Today only `yoyo setup` writes that file, and a walk that answers its own questions writes it only when `--launch-agent` is given. The change that reports the gap (yoyodyne-ifd.434.56) raises a health finding, "nothing starts the product at login", owned by the development manager. Its remedy is a person typing `yoyo setup --launch-agent`. Nothing writes the file back once it goes missing, and nothing corrects one that names a binary or a configuration that no longer exists. After the next restart the whole factory stays down until a person notices.

## The question the item asks, and the decision

The item asks: may the harness add a login item to a person's machine that they never asked for, or may it only repair one they set up once? And what does `yoyo setup` say about it?

**Decision: where the project's services section turns services on, the supervisor writes the launch agent itself, without being asked, within the bounds below. A person who said no, or who turned the agent off, is never overridden.**

Why this rather than the alternatives:

- **Repair only an agent somebody installed once (rejected).** This needs a record of "was once installed" that the machine does not reliably keep. A machine moved to a new home, or a file removed by a clean-up tool, looks exactly like one never set up. And the report this item came from is about a machine that never had one. A repair-only rule leaves that machine down after every restart, which is the defect.
- **Keep asking a person (rejected).** Writing a file in the person's own launch agents folder is not on the closed list of steps only a person can take. The harness can do it from outside every AI session's sandbox. Asking would route a decision to the operator that the configuration has already made.
- **Write it from any `yoyo` command (rejected).** Commands run from scripts, tests and AI sessions. A login item is a lasting change to the machine, so only the process the agent exists to start, the supervisor, writes it.

What decided it: turning services on in the configuration already says that this project's parts run unattended on this machine. A supervisor that stays up only while one terminal stays open does not do what that setting asks. The supervisor already changes this same folder: it removes the operator's old maintenance job from it ([supervisor part](../parts/supervisor.md)). So this is the product starting its own parts, not new authority.

This is a design decision, not an invariant. It binds the supervisor and `yoyo setup`, and no other code has reason to touch launch agents.

## When the supervisor writes it

Each maintenance pass takes one new step, named "launch agent". The first pass after the supervisor starts takes it too. The step changes nothing in the tracker. It is recorded with the pass, like every other step, either as taken or as skipped with its reason.

The step writes the product's agent, `com.yoyodyne.supervisor.<product>`, only when all of these hold:

1. The machine is macOS. On any other system the step is skipped, and the health reading says plainly that nothing starts the product at login on this system, as setup already says.
2. The configuration's services section turns services on.
3. launchd's own list of jobs turned off does not hold the agent's label (`Agent.Disabled`). An agent the owner turned off with `launchctl disable` stays off, and status keeps saying it is turned off.
4. No person has declined it. A decline is the record described under *What setup says*.
5. Neither the configuration file nor the binary the supervisor runs from is under a temporary folder: the system temporary folder, `/tmp`, `/private/tmp` or `/private/var/folders`. A scratch project or a test build is not made to start at every login. Health says so in those words, and gives `yoyo setup --launch-agent` as how a person makes it start anyway.
6. Fewer than three writes have been made in the last 24 hours. Something that keeps removing the file must not be fought every ten minutes.

When those hold, the step compares the file on disk with the one wanted:

- **Wanted.** The step renders it with the same `launchd.Render` and `launchd.Spec` setup uses. The program is the file the supervisor was started from, as `internal/redeploy` names it. The binary is replaced in place on a new build, so this path stays the same across builds. The arguments are `start --foreground --config <this configuration>`, the working directory is the project directory, the log is the supervisor log, and the environment is `launchd.Environment` of the supervisor's own environment.
- **Missing.** It writes the file.
- **Same apart from its PATH** (`launchd.Same`). It leaves the file alone. This is the agent already installed.
- **Names this configuration file but differs otherwise**, such as an older binary path or a moved log. It writes the file over it.
- **Names another configuration file.** If that file exists, the agent belongs to another checkout of the same product, and it is left alone. Health says which configuration it starts. If that file no longer exists, the agent starts nothing, and the step writes over it.
- **Names a program that does not exist.** It writes over it.

The write is `Agent.Install`, confined to the home directory as it already is. **The supervisor never runs launchctl to load, unload or restart the job.** launchd reads every file in the launch agents folder at login, so the written file starts the factory at the next login. Loading it now would gain nothing. If this supervisor was started by hand, the job's own supervisor would be refused by the lease and exit cleanly, and launchd does not restart a clean exit. If this supervisor was started by the agent, unloading the agent would end the supervisor doing the writing. So the step only ever reads launchd's state (`print-disabled`) and writes or leaves the file. A changed file takes effect at the next login, and the step says so.

## What is recorded, and what a person sees

The product's supervision folder gets one new record, `launch-agent.json`, written by the confined state writer like the supervisor's other records. It holds:

- the latest write: when, the path, whether it put back a missing file or replaced a stale one (and what the old one named), and the program and configuration it now names;
- the writes of the last 24 hours, for the limit of three;
- the latest failure: when, and the error in plain words;
- a decline, where a person gave one: when, and that `yoyo setup` recorded it.

The read model's `LoginStart` carries the latest write and the latest failure. `yoyo status`'s "at login" line, the health reading's `AtLogin`, and the dashboard show them from there. None of them works out anything of its own, under the one-read-model invariant. For 24 hours after a write, the line says it once, in words like these: "the supervisor wrote the launch agent com.yoyodyne.supervisor.yoyodyne at ~/Library/LaunchAgents/com.yoyodyne.supervisor.yoyodyne.plist at 09:14 PST, because it was missing; the factory now starts when you log in". For a stale file it says "because it named a binary that no longer exists", or whatever the reason was. After 24 hours the line goes back to the ordinary "starts" sentence.

## When it cannot be written

The health finding "nothing starts the product at login" stays, with its words saying why:

- **The write failed.** It says "the supervisor could not write the launch agent at <path>: <the error>", and tries again at the next pass, within the limit of three a day.
- **The file keeps going missing.** After three writes in 24 hours it says "the launch agent has been put back three times today and keeps going missing; something on this machine is removing it", and writes no more until 24 hours after the first of those writes.
- **A temporary folder, a decline, or another system.** It says which, in those words.

**Who owns the finding.** The harness owns it while the supervisor will write the file at its next pass. The development manager owns it when a write has failed, when the file keeps going missing, or when nothing is running that could write it. A decline, or an agent its owner turned off, is the owner's own choice and raises no finding at all. It is shown only on status's "at login" line. None of these is the operator's: none needs a credential, a repository setting or a protected file. The ownership design's row for a degraded service already gives the harness first and the development manager next, so it needs no new kind. Its words for this condition are revised once this design is built.

## What setup says

- **A person answers the question.** `yoyo setup` still asks, proposing yes. Above the question it now adds: "If you say no, the supervisor will not install it either. `yoyo setup --launch-agent` changes that later." A person's no writes the decline into `launch-agent.json`.
- **A walk that answers its own questions without `--launch-agent`.** It records no decline and writes no agent. Its step reads: "<product> does not start with the machine yet; the supervisor installs the launch agent when it starts, because services are turned on". Where services are off, it reads as it does today.
- **`yoyo setup --launch-agent`.** A person asked by name, so it clears any decline. Where launchd lists the label as turned off, it runs `launchctl enable gui/<uid>/<label>` before loading, and says it did. Otherwise it installs and loads as it does today.
- **Removing the agent.** `Agent.UninstallCommand` becomes `launchctl bootout gui/$(id -u)/<label>; launchctl disable gui/$(id -u)/<label>; rm <path>`. Removing the file alone no longer keeps the agent away, because the supervisor writes a missing file back. So the documented way to remove it also turns it off in launchd, and the supervisor leaves an agent turned off that way alone.

## What does not change

- The property list itself: `RunAtLoad`, `KeepAlive` on an unsuccessful exit only, `AbandonProcessGroup`, and the carried environment.
- The director's agents, `com.yoyodyne.director` and `com.yoyodyne.director.dashboard`. `yoyo director start` and `yoyo director stop` own those, and this step does not touch them.
- No AI session gains any reach. The step runs in the supervisor, outside every session's sandbox, and the launch agents folder stays outside every session's write grant.

## Build pieces

Both pieces landed on December 25, 2026. **One thing this design asks for is not built: the dashboard shows nothing about what starts the product at login.** `yoyo status` and the health reading do. This was read on main at 5da0ae07e on December 30, 2026.

1. **The step and its record** (`internal/launchd`, `internal/runstate`, `internal/maintain`), built by yoyodyne-ifd.434.59.1. This adds the decision as one function in `internal/launchd`, about the six conditions, the comparison and the write, taking the controller, the wanted spec, this configuration path and the record. It adds the `launch-agent.json` record and the maintenance step. Tests use an injected home directory and a fake launchctl, and no test writes under the real home. They cover: a missing agent written; a stale agent (old binary path, missing program, missing other configuration) replaced; a PATH-only difference left alone; another checkout's agent left alone; an agent turned off in launchd, a decline and a temporary folder each skipped with their reason; a failed write recorded; and the fourth write in 24 hours refused.
2. **What is shown, and setup** (`internal/readmodel`, `internal/health`, `internal/cli/status.go`, `internal/cli/setup.go`), built by yoyodyne-ifd.434.59.2. This carries the latest write and failure on `LoginStart`, and gives the status line and the health finding the words above, with the owner as above. It adds setup's added sentence, its decline record, the clearing and `launchctl enable` under `--launch-agent`, and the new uninstall command. It also updates the starting-and-stopping guide's section on the launch agent. Tests cover each line's words and the decline round trip.

**Still to build:** the dashboard shows the same sentence as status's "at login" line, from `LoginStart` in the read model, and works out nothing of its own. It is expected to be under 150 changed lines, so it goes with other work on the same page.

The limit of three writes in 24 hours is looked at only once a write is found to be needed, so a file already as wanted is reported as left alone and not as held back.

## How a reviewer checks it

- No code path other than the maintenance step and `yoyo setup` calls `Agent.Install` for a product's agent.
- The step calls launchctl only for `print-disabled`.
- Every skip, write and failure appears in the pass record and on status's "at login" line, in the words above.
- No test touches the real `~/Library/LaunchAgents`.
