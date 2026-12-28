---
id: bd-inside-the-turn
kind: design
title: 'Every bd write on this machine waits its turn: Git hooks, the tracker server, and bd started outside the harness'
supports:
    - v1-goals
covers:
    - internal/beads/turns.go
    - internal/beads/trackerserver.go
    - internal/execution/environment.go
    - internal/execution/toolsfirst.go
    - internal/hookbd
    - internal/cli/bdscript.go
    - internal/doctor/bdscript.go
checked_at: 95e941f12d33b4e13ed4b67434684a6f43f3e002
built: partly built
parent: tracker
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-28T23:23:04.113968Z
    reason: 'Carries the approved change amendment-60b49f8a69dfea9655006ce894285b79: a reading for a person''s turn may now go ahead of readings that only refresh a page, for at most 30 seconds, which the change recording a person''s message first (yoyodyne-77pir) builds, read at 44ea6bca2. The order against writes and every decision in the design are unchanged.'
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-28T23:23:04.113968Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7610, for document-7610.1 under the automatic approval policy
---
# Every bd write on this machine waits its turn

Part of: overview > tracker

This design answers the work item on keeping every bd write on this machine inside the harness's turn before the tracker server is used (yoyodyne-j592). It serves the autonomy goal, and the goal that the chain from intent to code stays traceable, because a tracker that loses or rewinds a write breaks that chain without anyone seeing it.

## The problem

The harness's own bd calls wait in one line at the store, in the order they asked, with one exception: a reading for a person's turn may go ahead of waiting readings that only refresh a page, and a page's reading that has been passed over for 30 seconds keeps its place (internal/beads/turns.go). The order against writes is unchanged: no reading goes ahead of a write that asked before it. Three kinds of bd call do not wait in that line today:

1. **bd's own Git hooks.** The primary checkout's Git settings point the hooks folder at .beads/hooks. bd 1.1.2 has five hooks there: one before a commit, one while the commit message is prepared, one after a merge, one after a checkout, and one before a push. Each runs `bd hooks run` with the hook's name. Most of the harness's Git commands already turn hooks off with `-c core.hooksPath=/dev/null`. A few keep them on on purpose, `git worktree add` among them. A developer's own commits in its worktree also run them, because every worktree shares the primary checkout's Git settings. Each of those runs bd outside the line, whether the store is opened directly or through the server.
2. **The harness's own calls once the server runs.** `takesTurns` skips the line for a client in server mode, on the reasoning that a server lets many callers in at once. That is the very thing Beads issue #5752 makes unsafe: a commit made inside an open transaction can write rows another caller had just committed back to their earlier values. bd 1.1.2 was built before any fix for it.
3. **bd started by a person or a tool the harness did not start.** Such a bd opens the store files directly. Beside a running server it would be a second writer on one store, unless something keeps it out.

The setting that kept the server off has been empty since November 26 (the item on switching on the tracker server, yoyodyne-ifd.428.126.4.41). So the server starts as soon as a dolt that can serve is installed. Installing dolt 2.7.6 is harness work under condition 4 of [the tracker store size design](tracker-store-size.md), after this work lands.

## Decisions

### 1. bd's hooks do nothing in this repository when the harness, or anything it started, runs Git

The harness does not turn hooks off for those Git commands. That would also drop the project's own hooks, and here it would drop the tracker export step in the hook that runs before a commit, which keeps a committed export no older than the tracker. Instead, only bd's part of a hook does nothing:

- The harness writes one small script named `bd` into the folder `tools/path` under its state directory. That folder holds the script and nothing else. It is not the `tools` folder itself, because that folder holds the harness's own dolt (internal/dolttool), and the tracker store size design keeps that dolt off every session's search path. The harness writes the script when it starts, and writes it again whenever the content differs. The folder is never the services folder, and every session on both providers can read and run it. The script holds two absolute paths: the real bd the harness found on its own search path, and the shared Git folder of the managed repository.
- The script does one thing and passes everything else on unchanged. When its first argument is `hooks` and `BD_GIT_HOOK` is 1, which is what bd's hook files set, it asks Git for the shared Git folder of the repository the hook runs in. If that folder is the managed repository's, it exits 0 and prints nothing. In every other case it runs the real bd with the same arguments.
- The `tools/path` folder goes first on the search path of every process the harness launches for a run, a conversation, or a check: in the environment built in internal/execution/environment.go, beside the build cache and the Git maintenance settings. The harness's own Git commands get it the same way. So `git worktree add`, a developer's commit, and a check's commit in the managed repository all skip bd's hook. A test that sets up its own repository with its own hooks, such as the export commit test in internal/beads, still runs the real bd, because its repository is not the managed one. A test holds that the folder on the search path contains only the script, so nothing else the harness keeps under `tools` is ever found through it.
- The tracker client finds the real bd with the `tools/path` folder left out of the search. Otherwise a harness process started by another harness process, such as `yoyo tracker export` running inside the hook before a commit, would find the script instead of bd.

**What the hooks did that is lost.** bd's source is not in this repository, so I have not read what each hook does in bd 1.1.2. The build establishes it. Its run summary records what each of the five does on bd 1.1.2, from bd's own help and from a run against a copy of the store. Nothing the harness relies on is expected:

- The export is the harness's: `export.auto` is off in .beads/config.yaml, and the hook before a commit takes it with `yoyo tracker export`.
- An automatic import of a committed export back into the store, on merge or checkout, is something the harness must never have. The store is the authority, and an import from an older export would rewind it.
- `sync.remote` in .beads/config.yaml stays set. The harness does not use the Dolt remote it names. But the build of the script (yoyodyne-j592.1) found that on bd 1.1.2 bd's hook after a merge imports .beads/issues.jsonl into the store unless `sync.remote` is set, and that on a copy of the store with it unset the import did change the store. So the setting is a second guard beside the script. It is the only guard while the script is missing or out of date, such as before a supervisor on the build that writes it has started. No change removes it, and a repository test is to fail when it is empty; that test is not built yet.

If the build finds that a hook does something the harness does rely on, it stops and reports to the architect rather than landing.

**Rejected:**
- *Turning hooks off for every harness Git command.* It loses the project's own hooks, and the tracker export step with them.
- *Editing the hook files so bd's part is skipped.* bd owns the text between its markers and rewrites it when its hooks are reinstalled. The edit would also reach only this repository's hooks, never another project's.
- *Running the hooks inside the line.* A hook runs inside a Git command the harness is waiting on, which may itself be inside a turn, so the two would wait on each other. It would also keep doing work the harness does not want, such as an import.
- *Relying on the script alone and leaving `sync.remote` free to change.* The script is written by a running supervisor, so there are times it is absent or old, and a merge at such a time with the setting gone would rewind the store from an older export.
- *Putting the whole `tools` folder on the search path.* It holds the harness's dolt, which would then be found by every session and every check, against the tracker store size design's rule that the harness's dolt is used only by the harness.

### 2. The harness's own calls take their turn whatever way the store is reached

`takesTurns` no longer leaves out a client in server mode. One harness call reaches the store at a time, through the server or directly. What the server still gives is that the store is opened once rather than on every call, and that was the reason for running it ([the tracker store size design](tracker-store-size.md), "Running the server"). Calls in parallel were never the reason. The rebuild, which holds the store lock exclusive, still makes its calls without a turn.

This stays until a bd release containing the fix for #5752 is the oldest bd the harness accepts. Lifting it then is a design change, not a setting.

### 3. A bd the harness did not start never writes beside the running server

This decision follows condition 3 of [the tracker store size design](tracker-store-size.md), which governs where the two differ. As first written here, the supervisor kept a block in the store's .env file naming server mode and a user the server does not have, so that an outside bd was refused at the server. bd 1.3.4 reads no server or credential settings from that file, so that block can no longer do anything. Now:

- **Nothing is written into .env.** The supervisor writes no server settings into `.beads/.env`, and takes out the lines it wrote there before. The harness's own calls pass the server user, the port and the password file in bd's environment, and nothing the harness needs reads them from a file.
- **An outside bd opens the store directly and waits.** While the server holds the store it holds the store's lock file, so a bd a person or another program runs on this machine waits on that lock without opening anything until the server stops. That it waits rather than writes is measured on a copy of the store with the bd the factory runs, and measured again whenever that bd changes. If a direct bd is ever found writing beside the server, the server is switched off and the store is opened directly until a measurement shows it is not.
- **The server is not started beside one.** Before the supervisor starts or restarts the server, it checks whether any process outside the harness holds the store's files. Where one does, it does not start the server and checks again on its next pass. `yoyo doctor` and `yoyo status` name the process by its command and process number.

A person who needs bd while the server runs uses `yoyo stop`, which returns the store to direct opening. `yoyo doctor` says that in one line while the server runs.

**Rejected:**
- *Keeping the .env block with a refused user.* bd 1.3.4 ignores it, so it would protect nothing and only mislead a reader of the file.
- *Putting the server's address in the committed tracker configuration, `.beads/metadata.json`.* It would move every contributor's clone onto a server their machine does not run.
- *A new command that runs bd inside the line for a person.* It may come later. It is not needed to keep the store safe, and it adds a command to learn.

### 4. Whether bd writes on its own while the server runs is established, not assumed

The build starts the server on a copy of the store, makes no calls for ten minutes, and compares the store's Dolt commit log before and after. It does the same once after each kind of harness call: a read, a write, and an export. Its run summary records the result. A write nobody asked for is switched off in .beads/config.yaml where bd has a setting for it. Where bd has none, the build sets the hold that keeps the server off, names the cause there, and reports to the architect.

## Build pieces

The development manager may split these differently. Neither waits on the other, and both must land before dolt 2.7.6 is installed.

1. **The bd script on every launched process's search path** (decision 1), with the client finding the real bd past it. Tests: a commit, a `git worktree add` and a merge in a managed repository whose bd's hook would write a marker file leave no marker; the same in a repository that is not the managed one does leave it; a harness process started inside a hook reaches the real bd; the run summary records what each hook does. About 400 changed lines.
2. **The line in server mode, nothing written into .env, the check before each server start, and the check for writes nobody asked for** (decisions 2 to 4). Tests: two harness calls through a server never overlap; the supervisor leaves no server settings in `.beads/.env` and removes lines an older build wrote there; the server is not started while a process outside the harness holds the store's files, and doctor names that process; a bd opening the store directly beside a running server waits and writes nothing, measured with the bd the factory runs; the tests against a real dolt are skipped where no dolt is installed, as the existing real dolt check is. About 350 changed lines.

## Who owns it, restarts, and what anyone can see

The supervisor writes the bd script, and removes any server lines an older build left in `.beads/.env`. A restart writes the script again from what is current, so a script left by an older build is replaced. Nothing else is kept, so there is no old record to mend. `yoyo doctor` reports a missing or wrong script, names any process outside the harness holding the store's files, and while the server runs says that a bd started outside the harness waits for the store and that `yoyo stop` frees it.

## What is built

Build piece 1, the bd script first on every launched process's search path (decision 1), landed on December 24, 2026 at a0e32c240 under the bd Git hooks fix (yoyodyne-j592.1):

- `internal/hookbd` writes the script into `tools/path` under the state directory, and checks what is there against what this build would write.
- `internal/execution/toolsfirst.go` puts that folder first on the search path of every process the harness launches, and finds the real bd past it.
- `internal/cli/bdscript.go` is the supervisor's upkeep of the script: written as the supervisor starts, then looked at again every five minutes and rewritten where it differs.
- `internal/doctor/bdscript.go` reports a missing or wrong script.
- The tracker part description records what each of bd 1.1.2's five hooks does, as the build found it.

Build piece 2 (decisions 2 to 4) is not built. `takesTurns` in internal/beads/turns.go still leaves a client in server mode out of the line, which is what the tracker part's rule 3 describes, so the part is right about the code as it stands today. The repository test that fails when `sync.remote` is empty is not built either.
