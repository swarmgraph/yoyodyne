---
id: harness-secrets-out-of-the-keychain
kind: decision
title: The harness keeps no secret in the keychain a session can reach, and a live check shows a refusal against something that exists
supports:
    - v1-goals
covers:
    - internal/cli/setup.go
    - internal/dashboard/token.go
    - internal/slack/supervise.go
    - internal/mcpcredential
checked_at: c4bbc0146c2005d45626425671311e1214ef8f20
built: proposed
parent: developer-runs
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-25T14:23:18.548462Z
    reason: The reviewer of the item that moves secrets out of the keychain (yoyodyne-awr8t) asked whether a tool server's file-stored credential and its own login folder count as harness secrets. They do; this adds point 4, saying where each is kept and how existing ones move, and adds internal/mcpcredential to what the decision covers.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-25T14:23:18.548462Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7039, for document-7039.1 under the automatic approval policy
---
# The harness keeps no secret in the keychain a session can reach, and a live check shows a refusal against something that exists

Part of: overview > developer-runs

## What was asked

The live confirmation of the services folder (yoyodyne-ifd.428.126.4.38) filed two warnings for the architect on December 24, 2026, from a Claude Code developer run on build fe1f11666215:

- From inside the run, `security find-generic-password` found both of this product's Slack token entries in the operator's login keychain, `yoyo-slack-bot.yoyodyne` and `yoyo-slack-app.yoyodyne`, and the sandbox did not refuse it. Reading their passwords with `-w` was not tried.
- Connecting to a socket path in the harness's services folder returned 'No such file or directory'. Nothing was listening there, so the answer says nothing about whether the sandbox refuses the connection. The only refusal seen came from the general refusal of every socket file, on `/var/run/mDNSResponder`.

This serves the goal that safety invariants hold whatever the configuration says. A secret any session can read can be repeated in a review, a report or a note that a later run is handed, which is the reason [the decision on local services](developer-runs-and-local-services.md) denies every role the services folder.

## What was read

Read at main b80655a5, on December 24, 2026:

- `internal/cli/setup.go`: setup stores each secret with `security add-generic-password -s <name> -a yoyo -w`, giving no list of programs allowed to read it.
- `internal/slack/supervise.go`: the Slack sink reads its two tokens from the keychain under the account `yoyo`.
- `internal/dashboard/token.go`: the dashboard's token is kept in the keychain where there is one, and as a file in the dashboard's folder under the services folder where there is none.
- The design for tools through the harness, which lets an outside tool server's credential be kept in the keychain or as a file under the product's state folder in `mcp/`.
- The invariant [no session the harness starts reaches a service the harness runs for itself](invariants/harness-services-are-out-of-every-session-reach.md).

Not tried: reading a password with `-w` from inside a session. This decision does not wait for that answer, for the reason below.

## The decision

1. **Every secret the harness keeps is a file in the services folder.** That covers the Slack bot and app tokens, the dashboard's shared token and each person's own dashboard token, every outside tool server's credential, and any secret added later, whether it opens a service the harness runs or a service the harness calls on the operator's behalf. Each is a file readable by its owner only, under `services/` in the harness's state folder. The settings every adapter writes already deny every session reading that folder. The harness stops keeping secrets in the keychain.
2. **Existing keychain entries are moved, not copied and left.** The first time the harness starts on a build with this change, outside any session, it reads each keychain entry it made, writes the file, reads the file back, and only then deletes the keychain entry. A move that fails part-way leaves the keychain entry in place and is tried again at the next start. `yoyo doctor` names any harness entry still in the keychain and says it will be moved at the next start. Setup writes new secrets straight to the file and stops offering a keychain command.
3. **A live check shows a refusal against something that is there.** The check that the services folder is refused is run by the harness itself, outside any session, as the harness's own sandbox checks are (yoyodyne-ifd.435.32):
   - before the session starts, the harness opens a listening socket file in `services/` for the check alone, and removes it afterwards;
   - it writes a throwaway file in `services/` holding no secret;
   - it makes a throwaway keychain entry the way setup used to, holding no secret, and deletes it afterwards;
   - it starts a session on each provider and records what each attempt returned: connecting to the socket, reading the file, and reading the keychain entry's password with `-w`.
   The result counts as a refusal only when the thing tried was there and the sandbox refused it. 'No such file or directory' against a path the harness made is a failure of the check, and so is any answer from the keychain entry.
4. **An outside tool server's credential and its own login folder are kept in the services folder too.** Both are secrets the harness keeps on the operator's behalf, so point 1 covers them, whichever store the project's configuration names. This was asked on December 25, 2026 by the reviewer of the item that moves the harness's secrets out of the keychain, who found both under the product's state folder at `projects/<product>/mcp/`, which every session can read.
   - The credential is the owner-only file `services/secrets/yoyo-mcp.<product>.<server>`. The `keychain` and `file` stores both read and write that one file, and nothing is kept under `projects/<product>/mcp/` any longer.
   - A local server's own folder, its working directory and home, where it keeps the login files it writes for itself, is `services/mcp/<product>/<server>/`, readable by its owner only. The harness starts the server there, outside any session, as it does now.
   - What is already under `projects/<product>/mcp/` is moved at start as point 2 moves keychain entries: written to its new place, read back, and only then removed. `yoyo doctor` names anything still left there.
   This belongs to build pieces 1 and 2, and so to the item that builds them (yoyodyne-awr8t). Leaving the login folder where it is, because the server rather than the harness writes it, was rejected: the session that could read it is the one the services folder keeps out, and a refresh token in it opens the service as surely as one the harness wrote. A reviewer can check that no code path reads or writes a tool server's credential or folder under `projects/<product>/mcp/` except to move it.

## Why

An entry made by `security add-generic-password` with no list of allowed programs can be read by the `security` program itself, without asking anyone. Any process running as the operator can run that program, and the developer run showed that a session reaches the keychain. So the safe reading is that a session can read these passwords now, and the safe course is to stop keeping them where it can. Trying it first would mean a run reading the operator's real Slack token to prove the point.

The services folder is the one place every session is already denied, by a rule each adapter writes and no configuration removes. Keeping every secret there puts them behind the boundary the harness already maintains, rather than a second one.

## Alternatives rejected

- **Keychain entries that only the yoyo program may read.** `yoyo` is rebuilt and deployed many times a day, and the keychain treats each new build as a different program, so the operator would be asked to allow it after every deploy. A request for permission in an unattended service also stops it until a person answers.
- **Denying sessions the keychain in the sandbox settings.** The settings each adapter writes today deny files and network connections. I have not found a rule either provider offers that denies the keychain service, and a boundary the harness cannot write for every provider does not meet the invariant.
- **A separate keychain file with its own password.** Its password would have to be kept somewhere a session cannot read, which is the services folder, so it adds a step and no protection.
- **Testing `-w` on the real entries first.** It reads the operator's real secret into a session, which is what is being prevented.
- **Counting 'No such file or directory' as a refusal.** It shows only that nothing was there.

## Build pieces

Each is bounded and verified on its own. Turning them into work items and their dependencies is the development manager's; their order is the Lead Product Manager's.

1. **Secrets as files in the services folder.** The Slack sink, the dashboard and outside tool server credentials read their secrets from owner-only files under `services/`, and setup writes new ones there. Tests show each reader finds its secret in the file and that no code path writes a harness secret to the keychain.
2. **Moving what is already in the keychain.** The move at start in point 2, safe to run again, with the `yoyo doctor` line. Tests use a fake keychain and show the entry is deleted only after the file reads back, and is left in place when writing the file fails.
3. **The live check against things that exist.** Point 3, added to the harness's own sandbox checks (yoyodyne-ifd.435.32), recorded with the provider and the build.

## What a reviewer can check

- No code writes a harness secret anywhere but an owner-only file under `services/`.
- A keychain entry is deleted only after its file has been read back.
- The live check makes the socket, file and keychain entry it tests, holding no secret, and removes them afterwards.
- The live check counts a missing path, or any answer from the keychain entry, as a failure.

## Follow-on

Once piece 1 lands, the invariant on harness services is widened to cover every secret the harness keeps, not only those that open its own services, and the designs for tools through the harness and for the dashboard stop offering the keychain.