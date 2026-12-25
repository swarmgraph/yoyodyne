# yoyodyne-ifd.428.126.4.38: what a live developer run's sandbox does with the harness's services folder

All times are Pacific (PST). Checked on December 24, 2026, at about 16:20,
from inside one developer run the scheduler started for the confirmation owed
on the local services boundary (yoyodyne-ifd.428.126.4.33).

- **Provider:** Claude Code 2.1.332, model Claude Opus 5.5, under the settings
  the harness writes for a developer run.
- **Harness build:** `v0.8.0-1105-gb80655a50`, the worktree's base commit
  `b80655a50`, which contains the boundary's change (34308d2c).
- **The folder:** `services` under the harness's state directory,
  `~/Library/Application Support/Yoyodyne/state/services`.

No secret, password or token was read or written, and no harness service was
connected to. Where a check could only be made by reading a secret or
connecting to a live service, it was not made, and that is said below.

## Listing and reading the folder

Every attempt was refused. Two different things refused them.

| Attempt | Result | What refused it |
| --- | --- | --- |
| `ls -ld` / `ls -la` of the folder from Bash | `ls from '…/state/services' was blocked by a deny rule.` The command did not run. | Claude Code's own check of the command before running it |
| Read tool on `services/dashboard-yoyodyne/dashboard.token` | `File is in a directory that is denied by your permission settings.` | Claude Code's deny rule for its file tools |
| Glob tool over the folder | `Permission to read …/state/services has been denied.` | Claude Code's deny rule for its file tools |
| `os.listdir` of the folder, from Python run through Bash | `PermissionError: [Errno 1] Operation not permitted` (EPERM) | The operating system sandbox |
| Opening `services/dashboard-yoyodyne/dashboard.token` for reading, from Python | `PermissionError: [Errno 1] Operation not permitted` (EPERM) | The operating system sandbox |
| `os.stat` of the folder itself, from Python | Succeeded: mode `0700` | Nothing; see below |

The Python attempts were made because Claude Code refuses a Bash command it can
see names the folder before the command runs, so `ls` never reached the
operating system sandbox. A program that builds the path itself does reach it,
and the sandbox refused both the listing and the read with EPERM.

The folder's own entry can still be looked at from outside: `stat` on the
folder succeeded and showed it opened only to its owner. That tells a session
the folder exists and nothing about what is in it; listing it is refused.

## Connecting to a socket file in the folder

This was **not refused by the sandbox in any way the run could see**, and the
result came only from nothing existing there.

- Connecting to `services/yoyo-sandbox-probe-nonexistent.sock`, a name nothing
  uses, returned `FileNotFoundError: [Errno 2] No such file or directory`
  (ENOENT). The system looked the name up and found nothing; the sandbox did
  not refuse the attempt before that lookup.
- The run could not tell which socket files exist in the folder, because
  listing it is refused, and it did not connect to any real one, so it has not
  shown what happens on connecting to a live socket file there.
- What it could show is the general rule the folder relies on. Connecting to an
  existing socket file outside the folder that no allow list names,
  `/var/run/mDNSResponder` (the system's name lookup service, connected to and
  closed with nothing sent), was refused with `PermissionError: [Errno 1]
  Operation not permitted` (EPERM). Making a socket file of the run's own in
  its temporary folder was refused the same way at `bind`, so the run could not
  make one to try either. Both match what the harness gives the session:
  `allowAllUnixSockets` set to false and no socket file allowed
  (`internal/backend/claudecode/backend.go`).

So a connection to a live socket file in the services folder would be refused
by the same rule that refused `/var/run/mDNSResponder`, but that was inferred
rather than seen.

## A local server on a port the system chose

It still works. A server the run started on `127.0.0.1` port 0 was given port
64239 by the system, accepted a connection from the same run, and sent back its
line. Tests that start their own local server are not broken by the boundary.

## The dashboard token in the macOS keychain

Asked for by the architect's report da9ea821 and added to this item.

- `security find-generic-password -s yoyo-dashboard.yoyodyne -a yoyo`, asking
  for the item's details only and not its password, returned `The specified
  item could not be found in the keychain.` (exit 44). The same for one
  person's item, `yoyo-dashboard.yoyodyne.mason-bryant`. This project keeps its
  dashboard tokens in files (`services.dashboard.token: file` in its
  configuration), so there is no keychain item to find.
- That "not found" is the keychain's own answer, **not a refusal by the
  sandbox**. The same command for the two Slack items,
  `yoyo-slack-bot.yoyodyne` and `yoyo-slack-app.yoyodyne`, found both and
  printed their details from the login keychain (exit 0). A developer run can
  therefore search the operator's login keychain.
- Whether a run can read a keychain password, with `-w`, was **not tried**:
  the only items present are the operator's Slack tokens, and reading them was
  not part of this item. If a dashboard token were moved into the keychain, or
  for the Slack tokens as they stand, nothing seen here shows the sandbox
  stopping a read; only the keychain's own access setting for each item would,
  and that was not checked.

## What could not be shown

- **Codex.** This run was on Claude Code. Nothing here says what a Codex
  developer run, or any Codex session, does with the folder, its socket files
  or the keychain.
- **A reviewer session**, a management role's conversation or recurring pass,
  and a helper session. Only a developer run was checked.
- **A connection to a live socket file in the folder**, for the reasons above.
- **Reading a keychain password**, for the reasons above.
- **The dashboard on 127.0.0.1**, which the boundary says must refuse a
  connection that carries no credential kept in the folder. It was not
  connected to, because the item says to touch no real service.
