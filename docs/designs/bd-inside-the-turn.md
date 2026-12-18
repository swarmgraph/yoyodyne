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
checked_at: 45fd7813a11b821eb254ce916d7c8ff64ef507d3
built: proposed
parent: tracker
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-18T23:31:34.910079Z
    reason: 'yoyodyne-j592: design for keeping every bd write inside the harness''s turn. bd''s hooks do nothing in the managed repository through a bd script on every launched process''s search path; the harness''s calls take their turn in server mode too, because of Beads issue #5752; a bd started outside the harness is refused by the server; whether bd writes on its own is measured by the build.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-18T23:31:34.910079Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6330, for document-6330.1 under the automatic approval policy
---
# Every bd write on this machine waits its turn

Part of: overview > tracker

This design answers the work item on keeping every bd write on this machine inside the harness's turn before the tracker server is used (yoyodyne-j592). It serves the autonomy goal, and the goal that the chain from intent to code stays traceable, because a tracker that loses or rewinds a write breaks that chain without anyone seeing it.

## The problem

The harness's own bd calls wait in one line at the store, in the order they asked (internal/beads/turns.go). Three kinds of bd call do not wait in that line today:

1. **bd's own Git hooks.** The primary checkout's Git settings point the hooks folder at .beads/hooks. bd 1.1.2 has five hooks there: one before a commit, one while the commit message is prepared, one after a merge, one after a checkout, and one before a push. Each runs `bd hooks run` with the hook's name. Most of the harness's Git commands already turn hooks off with `-c core.hooksPath=/dev/null`. A few keep them on on purpose, `git worktree add` among them. A developer's own commits in its worktree also run them, because every worktree shares the primary checkout's Git settings. Each of those runs bd outside the line, whether the store is opened directly or through the server.
2. **The harness's own calls once the server runs.** `takesTurns` skips the line for a client in server mode, on the reasoning that a server lets many callers in at once. That is the very thing Beads issue #5752 makes unsafe: a commit made inside an open transaction can write rows another caller had just committed back to their earlier values. bd 1.1.2 was built before any fix for it.
3. **bd started by a person or a tool the harness did not start.** While the server runs, the supervisor writes the server's address and the path of its password file into the store's .env file, so every other bd on the machine goes through the server beside the harness's calls.

The setting that kept the server off has been empty since November 26 (the item on switching on the tracker server, yoyodyne-ifd.428.126.4.41). So the server starts as soon as a dolt that can serve is installed. Installing dolt 2.7.6 is the operator's step, and it stays his, after this work lands.

## Decisions

### 1. bd's hooks do nothing in this repository when the harness, or anything it started, runs Git

The harness does not turn hooks off for those Git commands. That would also drop the project's own hooks, and here it would drop the tracker export step in the hook that runs before a commit, which keeps a committed export no older than the tracker. Instead, only bd's part of a hook does nothing:

- The harness writes one small script named `bd` into the folder `tools` under its state directory. It writes the script when it starts, and writes it again whenever the content differs. That folder is never the services folder, and every session on both providers can read and run it. The script holds two absolute paths: the real bd the harness found on its own search path, and the shared Git folder of the managed repository.
- The script does one thing and passes everything else on unchanged. When its first argument is `hooks` and `BD_GIT_HOOK` is 1, which is what bd's hook files set, it asks Git for the shared Git folder of the repository the hook runs in. If that folder is the managed repository's, it exits 0 and prints nothing. In every other case it runs the real bd with the same arguments.
- The `tools` folder goes first on the search path of every process the harness launches for a run, a conversation, or a check: in the environment built in internal/execution/environment.go, beside the build cache and the Git maintenance settings. The harness's own Git commands get it the same way. So `git worktree add`, a developer's commit, and a check's commit in the managed repository all skip bd's hook. A test that sets up its own repository with its own hooks, such as the export commit test in internal/beads, still runs the real bd, because its repository is not the managed one.
- The tracker client finds the real bd with the `tools` folder left out of the search. Otherwise a harness process started by another harness process, such as `yoyo tracker export` running inside the hook before a commit, would find the script instead of bd.

**What the hooks did that is lost.** bd's source is not in this repository, so I have not read what each hook does in bd 1.1.2. The build establishes it. Its run summary records what each of the five does on bd 1.1.2, from bd's own help and from a run against a copy of the store. Nothing the harness relies on is expected:

- The export is the harness's: `export.auto` is off in .beads/config.yaml, and the hook before a commit takes it with `yoyo tracker export`.
- An automatic import of a committed export back into the store, on merge or checkout, is something the harness must never have. The store is the authority, and an import from an older export would rewind it.
- The harness does not use the Dolt remote that `sync.remote` names.

If the build finds that a hook does something the harness does rely on, it stops and reports to the architect rather than landing.

**Rejected:**
- *Turning hooks off for every harness Git command.* It loses the project's own hooks, and the tracker export step with them.
- *Editing the hook files so bd's part is skipped.* bd owns the text between its markers and rewrites it when its hooks are reinstalled. The edit would also reach only this repository's hooks, never another project's.
- *Running the hooks inside the line.* A hook runs inside a Git command the harness is waiting on, which may itself be inside a turn, so the two would wait on each other. It would also keep doing work the harness does not want, such as an import.

### 2. The harness's own calls take their turn whatever way the store is reached

`takesTurns` no longer leaves out a client in server mode. One harness call reaches the store at a time, through the server or directly. What the server still gives is that the store is opened once rather than on every call, and that was the reason for running it ([the tracker store size design](tracker-store-size.md), "Running the server"). Calls in parallel were never the reason. The rebuild, which holds the store lock exclusive, still makes its calls without a turn.

This stays until a bd release containing the fix for #5752 is the oldest bd the harness accepts. Lifting it then is a design change, not a setting.

### 3. A bd the harness did not start is refused by the server, never let in beside the harness

The block the supervisor writes into the store's .env file still names server mode, the host and the port, so a bd that reads it never opens the store directly while the server holds it. That protection stays. The block no longer names the password file, and it names the user `run-bd-through-yoyodyne`, which the server does not have. Such a bd is refused when it connects. dolt's refusal names that user, and the user's name says why in as few words as bd lets the harness put there. The harness's own calls are unaffected: they pass the server user, the port and the password file in their own environment, which bd reads ahead of the .env file. The build confirms that order on bd 1.1.2 with a test against a real dolt.

A person who needs bd while the server runs uses `yoyo stop`. That returns the store to direct opening, as the message a waiting call already gives says. `yoyo doctor` says the same in one line while the server runs.

**Rejected:**
- *Writing nothing into .env.* A person's bd would then open the store directly while the server holds it open. That is worse than a refusal.
- *A new command that runs bd inside the line for a person.* It may come later. It is not needed to keep the store safe, and it adds a command to learn.

### 4. Whether bd writes on its own while the server runs is established, not assumed

The build starts the server on a copy of the store, makes no calls for ten minutes, and compares the store's Dolt commit log before and after. It does the same once after each kind of harness call: a read, a write, and an export. Its run summary records the result. A write nobody asked for is switched off in .beads/config.yaml where bd has a setting for it. Where bd has none, the build sets the hold that keeps the server off, names the cause there, and reports to the architect.

## Build pieces

The development manager may split these differently. Neither waits on the other, and both must land before dolt 2.7.6 is installed.

1. **The bd script on every launched process's search path** (decision 1), with the client finding the real bd past it. Tests: a commit, a `git worktree add` and a merge in a managed repository whose bd's hook would write a marker file leave no marker; the same in a repository that is not the managed one does leave it; a harness process started inside a hook reaches the real bd; the run summary records what each hook does. About 400 changed lines.
2. **The line in server mode, the .env block that refuses outsiders, and the check for writes nobody asked for** (decisions 2 to 4). Tests: two harness calls through a server never overlap; a bd reading only the .env block is refused, and a harness call beside it succeeds; the test against a real dolt is skipped where no dolt is installed, as the existing real dolt check is. About 350 changed lines.

## Who owns it, restarts, and what anyone can see

The supervisor writes the bd script and the .env block, as it already writes the .env block today. A restart writes both again from what is current, so a script left by an older build is replaced. Nothing is kept beyond the two files, so there is no old record to mend. `yoyo doctor` reports a missing or wrong script, and while the server runs it says that a bd started outside the harness is refused and what to do instead.

## What is built

Nothing yet.
