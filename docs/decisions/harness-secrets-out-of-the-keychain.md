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
checked_at: 755d820826cd0f000ed352e0cab9e1a2939a6215
built: partly built
parent: developer-runs
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-31T00:50:03.523091Z
    reason: 'yoyodyne-hczrn: the decision was still marked proposed, though build pieces 1 and 2 landed on December 25, 2026 (yoyodyne-awr8t) and piece 4 on December 27 (yoyodyne-tejwj). This replaces document-237.1, which the reviewer refused for two mistakes: it said the supervisor moves every keychain entry and yoyo doctor names any left, which is not true of a person''s own token for the one dashboard, and it left the one dashboard design off the list of corrections owed. Both are now said, and the missing doctor check is listed as not built. The mark becomes partly built. No decision changes. Read at main 755d820826cd.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-31T00:50:03.523091Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 242, for document-242.1 under the automatic approval policy
---
Part of: overview > developer-runs

## What was asked

The live confirmation of the services folder (yoyodyne-ifd.428.126.4.38) filed two warnings for the architect on December 24, 2026, from a Claude Code developer run on build fe1f11666215:

- From inside the run, `security find-generic-password` found both of this product's Slack token entries in the operator's login keychain, `yoyo-slack-bot.yoyodyne` and `yoyo-slack-app.yoyodyne`, and the sandbox did not refuse it. Reading their passwords with `-w` was not tried.
- Connecting to a socket path in the harness's services folder returned 'No such file or directory'. Nothing was listening there, so the answer says nothing about whether the sandbox refuses the connection. The only refusal seen came from the general refusal of every socket file, on `/var/run/mDNSResponder`.

On December 25, 2026, the developer of the test that no agent process the harness starts holds a Slack token (yoyodyne-ifd.68.32) reported a third place: the Slack sink's tokens can sit in `~/.config/yoyo/<product>/slack.env`, under the home every session the harness starts is given, and nothing shows a session's sandbox stops it reading that file. Point 5 rules on it, answering the item that asks whether a session's sandbox is denied that file (yoyodyne-gqz1u).

This serves the goal that safety invariants hold whatever the configuration says. A secret any session can read can be repeated in a review, a report or a note that a later run is handed, which is the reason [the decision on local services](developer-runs-and-local-services.md) denies every role the services folder.

## What was read

Read at main b80655a5, on December 24, 2026:

- `internal/cli/setup.go`: setup stores each secret with `security add-generic-password -s <name> -a yoyo -w`, giving no list of programs allowed to read it.
- `internal/slack/supervise.go`: the Slack sink reads its two tokens from the keychain under the account `yoyo`.
- `internal/dashboard/token.go`: the dashboard's token is kept in the keychain where there is one, and as a file in the dashboard's folder under the services folder where there is none.
- The design for tools through the harness, which lets an outside tool server's credential be kept in the keychain or as a file under the product's state folder in `mcp/`.
- The invariant [no session the harness starts reaches a service the harness runs for itself](invariants/harness-services-are-out-of-every-session-reach.md).

Read at main 6857d67e, on December 25, 2026, for point 5:

- `internal/slack/supervise.go`: the sink the harness starts reads its tokens only from owner-only files under `services/secrets/` and hands them to the one process it starts. It never reads `slack.env`.
- `internal/cli/setup.go` and `internal/doctor/slack.go`: both still treat `~/.config/yoyo/<product>/slack.env` as a place this project's tokens are stored. Where the file exists, doctor checks it instead of the services files and reports the tokens as stored.
- `internal/slack/envfile.go`: reads which token names the file assigns, never their values.
- The Slack setup guide, `docs/guides/slack/slack-setup.md`, which offers the file as a way to start the sink from the operator's own terminal.
- `internal/backend/conformance/slacktokens_test.go`: shows no launch is handed a token, and exempts `slack.env` as the one file allowed to hold them.
- `internal/backend/claudecode/backend.go`: the settings written for a session deny reading the services folder and nothing else.

Not tried: reading a password with `-w` from inside a session, or reading `slack.env` from inside one. This decision does not wait for either answer, for the reason below.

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
   This belongs to build pieces 1 and 2, and so to the item that builds them, moving the harness's secrets out of the keychain (yoyodyne-awr8t). Leaving the login folder where it is, because the server rather than the harness writes it, was rejected: the session that could read it is the one the services folder keeps out, and a refresh token in it opens the service as surely as one the harness wrote. A reviewer can check that no code path reads or writes a tool server's credential or folder under `projects/<product>/mcp/` except to move it.
5. **The Slack environment file under the operator's home stops being a place the harness keeps the tokens.** `~/.config/yoyo/<product>/slack.env` is under the home every session is given, and the settings the adapters write deny only the services folder, so the safe reading is that a session can read it. The tokens move out of it rather than each provider's settings denying one more path.
   - At each start, outside any session, beside the move in point 2, the harness reads the file if it is there. Where it assigns both token names, the harness writes each value to its owner-only file, `services/secrets/yoyo-slack-bot.<product>` and `services/secrets/yoyo-slack-app.<product>`, reads both back, and only then removes the two token assignments from the file. Where the file holds nothing else but comments, blank lines and `YOYO_SLACK_SECRET_NAMESPACE`, it is removed. Otherwise it is rewritten in place, with its mode kept, holding every other line as it was. The supervisor's log says in plain words what was moved and from where, and never a value.
   - Where a services file already holds a token that differs from the file's, nothing is moved and nothing is removed, because which one the operator means is not the harness's to guess. `yoyo doctor` names both files and says they disagree, without printing either value, and gives the command that stores the one the operator wants.
   - A move that fails part-way leaves the file as it was and is tried again at the next start, as in point 2.
   - Setup and `yoyo doctor` stop treating the file as storage. Doctor checks the services files alone, and names a `slack.env` that still assigns a token as a warning: a token in a file every session can read, to be moved at the next start. Setup stops offering the file.
   - The setup guide drops the launcher that sources the environment file; the launcher that reads the files in the services folder stays as the way to start the sink from a terminal.
   This is build piece 4.

## Why

An entry made by `security add-generic-password` with no list of allowed programs can be read by the `security` program itself, without asking anyone. Any process running as the operator can run that program, and the developer run showed that a session reaches the keychain. So the safe reading is that a session can read these passwords now, and the safe course is to stop keeping them where it can. Trying it first would mean a run reading the operator's real Slack token to prove the point.

The services folder is the one place every session is already denied, by a rule each adapter writes and no configuration removes. Keeping every secret there puts them behind the boundary the harness already maintains, rather than a second one. The same reasoning decides point 5: the harness's own sink never reads `slack.env`, so moving the tokens out of it costs only the operator's second way of starting the sink by hand, which the launcher reading the files in the services folder already gives them.

## Alternatives rejected

- **Keychain entries that only the yoyo program may read.** `yoyo` is rebuilt and deployed many times a day, and the keychain treats each new build as a different program, so the operator would be asked to allow it after every deploy. A request for permission in an unattended service also stops it until a person answers.
- **Denying sessions the keychain in the sandbox settings.** The settings each adapter writes today deny files and network connections. I have not found a rule either provider offers that denies the keychain service, and a boundary the harness cannot write for every provider does not meet the invariant.
- **A separate keychain file with its own password.** Its password would have to be kept somewhere a session cannot read, which is the services folder, so it adds a step and no protection.
- **Testing `-w` on the real entries first.** It reads the operator's real secret into a session, which is what is being prevented.
- **Counting 'No such file or directory' as a refusal.** It shows only that nothing was there.
- **Denying sessions `slack.env` in the settings each adapter writes.** It would be a second denied path in every adapter, for every kind of session, including those given no tools, and its place depends on each operator's home. Every secret added later would ask for another. The invariant names one folder as the boundary so that a change adding a secret has one place to put it, and a second list is how one gets missed.
- **Leaving `slack.env` as it is because the operator wrote it.** The harness's setup and doctor present it as where this project's tokens are kept, so it is a secret the harness keeps, and the session that could read it is the one the services folder keeps out.

## Build pieces

Each is bounded and verified on its own. Turning them into work items and their dependencies is the development manager's; their order is the Lead Product Manager's.

1. **Secrets as files in the services folder.** The Slack sink, the dashboard and outside tool server credentials read their secrets from owner-only files under `services/`, and setup writes new ones there. Tests show each reader finds its secret in the file and that no code path writes a harness secret to the keychain.
2. **Moving what is already in the keychain.** The move at start in point 2, safe to run again, with the `yoyo doctor` line. Tests use a fake keychain and show the entry is deleted only after the file reads back, and is left in place when writing the file fails.
3. **The live check against things that exist.** Point 3, added to the harness's own sandbox checks (yoyodyne-ifd.435.32), recorded with the provider and the build.
4. **Moving the Slack tokens out of `slack.env`.** Point 5: the move at start, safe to run again; setup and doctor reading the services files alone and naming a `slack.env` that still assigns a token; the guide's launcher line. The test that no launch carries a Slack token (`internal/backend/conformance/slacktokens_test.go`) puts the tokens in the services files rather than `slack.env`, and stops exempting any file under the home outside `services/`. Tests show the tokens are removed from the file only after both services files read back, that other lines and the file's mode are kept, that a disagreeing services file stops the move with nothing removed, and that a failed write leaves the file as it was. Expected at about 450 to 550 changed lines, code, tests and the guide together, inside this project's work item range.

## What a reviewer can check

- No code writes a harness secret anywhere but an owner-only file under `services/`.
- A keychain entry is deleted only after its file has been read back.
- The live check makes the socket, file and keychain entry it tests, holding no secret, and removes them afterwards.
- The live check counts a missing path, or any answer from the keychain entry, as a failure.
- No code path treats `~/.config/yoyo/<product>/slack.env` as storage except the move at start, and a token is removed from it only after both services files read back.

## Follow-on

This section was read against the code on main at 755d820826cd on December 30, 2026. No test was run for it.

Built:

- **Pieces 1 and 2, secrets as files and the move out of the keychain,** with the item that moves the harness's secrets out of the keychain (yoyodyne-awr8t), December 25, 2026, apart from one check named below. The Slack tokens, the dashboard's tokens and each outside tool server's credential are read from owner-only files in the services folder.
  - At each start the supervisor moves what an earlier build left of the product's own secrets, in the keychain or under `projects/<product>/mcp/` (`internal/runstate/keychainmove.go`, `internal/harnesssecrets/harnesssecrets.go`, `internal/mcpcredential/mcpcredential.go`). `yoyo doctor` names any of those still there.
  - A person's own token for the one dashboard belongs to the machine and not to a product, so the supervisor does not move it. The one dashboard moves it as it starts, before it reads the token (`internal/cli/directordashboard.go`).
  - Where a keychain entry and its services file hold different values, the entry is left, and the program that tried the move says so, as point 5 rules for `slack.env`.
  - A configuration may still say `keychain` where it names a store. That word now means the secret's file in the services folder.
- **Piece 4, moving the Slack tokens out of `slack.env`** (yoyodyne-tejwj), December 27, 2026 (`internal/harnesssecrets/slackenv.go`). The test that no launch carries a Slack token no longer exempts that file. The Slack setup guide no longer offers it, and says how tokens still in it are moved.
- **The rule on harness services** covers every secret the harness keeps: [no session reaches a service the harness runs for itself, or any secret it keeps](invariants/harness-services-are-out-of-every-session-reach.md).

Not built:

- **Piece 3, the live check against things that exist.** The harness runs its own live sandbox checks each day, but none of them yet tries a socket, a file or a keychain entry the harness made. Its item is open (yoyodyne-ifd.435.113), and [the design for the live sandbox checks](../designs/live-sandbox-checks.md) says where it goes.
- **One check of piece 2: `yoyo doctor` does not look for a person's token for the one dashboard.** Point 2 has it name any harness entry still in the keychain. It asks only for the product's own (`internal/doctor/secrets.go`), so an entry named `yoyo-director-dashboard.<name>` that the one dashboard could not move is said only where that dashboard writes what it did. Doctor is to ask for the entry of each person bound under `dashboard.people` in the director's configuration, where that configuration exists, and give starting the one dashboard as the remedy. Expected at about 150 changed lines with its tests.

What has been seen live until piece 3 lands comes from one developer run on Claude Code, on December 24, 2026. The sandbox refused it both listing the services folder and reading a token file in it ([the record of that run](../history/diagnoses/yoyodyne-ifd-428-126-4-33-services-folder.md)). That run did not show what happens on connecting to a socket that exists in the folder, or on reading a keychain password. It says nothing about a reviewer, a management role or any Codex session. For those, the refusal rests on the settings each adapter writes.

Still to write, because this decision replaces what each of these says about where a secret is kept:

- [The design for tools through the harness](../designs/mcp-tools-through-the-harness.md): section 1 names the keychain, and a file under the product's own state folder, as the places a tool server's credential is kept, and puts a local server's own folder under the product's state folder. Its section on the risks accepted says a refresh token sits in the keychain or a file.
- [The dashboard design](../designs/dashboard-design.md): the section on who a session is says a person's token is kept in the keychain or in a file under the state root.
- [The one dashboard design](../designs/one-dashboard.md): section 3 says a person's own token is kept in the keychain or the services folder.
