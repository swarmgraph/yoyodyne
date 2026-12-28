---
id: repository-writes-are-physically-confined
title: Harness-owned writes are physically confined to their declared root
status: active
established_by:
    - yoyodyne-ifd.136
    - yoyodyne-ifd.437.31
    - yoyodyne-ifd.437.26
    - yoyodyne-ifd.434.51
    - yoyodyne-tejwj
revisions:
    - action: created
      by: architect
      at: 2026-08-23T04:09:56.923059Z
      reason: Recorded while promoting the repository-confined-writes brief into governed designs under the operator's 2026-08-22 mandate; the one constraint of the brief's five that binds work which never mentions it.
    - action: amended
      by: architect
      at: 2026-11-05T15:47:29.730279Z
      reason: 'Brings the invariant up to the repository-confined-writes design as revised on October 14 and 20: names the three roots and every write under the state directory, adds directories moved out of the root and files that gain a link outside it, and records that no existing file but a lock file is changed in place. The additions waited until invariants could be sent from this conversation. The rule''s earlier meaning is unchanged; ''check-to-use race'' is put in plain words.'
    - action: amended
      by: architect
      at: 2026-12-19T12:45:36.218596Z
      reason: 'Report f98e23e6 from the reviewer of the low disk space design: section 5 gives each check its own folder under the system temporary folder and clears old Go build folders there and in provider session temporary folders, which the rule''s three roots did not allow. The folder cannot move under the state directory because of the 104-character socket path limit on macOS, so the rule admits those temporary folders as roots under the same link protection, with writes there limited to the harness''s own per-check folders and the named leftovers. Every write the rule already covered is unchanged.'
    - action: amended
      by: architect
      at: 2026-12-28T04:43:59.47672Z
      reason: 'Reports 8f5c9f07 and 4ccf96c4 from the reviewer of the change moving the Slack tokens out of slack.env (yoyodyne-tejwj): the rule listed neither the folder that holds slack.env, which point 5 of the keychain decision has the harness rewrite, nor the LaunchAgents folder the harness already writes to. Both are now named, with the folder earlier builds kept configuration in, which the move into the machine home already empties. Each is limited to the acts named. The protection against links, the shared write primitive and every root already listed are unchanged. Read at main 89f1865b.'
---

## Must hold

Every write the harness owns passes through the shared write primitive and declares the root it is confined to: the repository, a harness-managed worktree, the harness's state directory, including every write under the harness's state directory, a temporary folder the harness or a session it started writes to, which is the system temporary folder and each provider's session temporary folder the harness knows, or one of the three folders outside its state that the next paragraph names. In a temporary folder the harness only creates, writes and removes its own folder for each check, and removes nothing else there but the leftovers of its own runs' build tools that the low disk space design names.

Three folders outside the harness's state may be written to, each only for the acts named here. In `~/Library/LaunchAgents` the harness writes and removes its own launch agents, and removes the operator's old maintenance job when it retires that job. In `~/.config/yoyo/<product>` it takes the Slack tokens out of `slack.env`, by replacing that file or removing it, and does nothing else. In the folder where earlier builds kept their configuration, it moves that configuration into the machine home and removes folders the move left empty. A write to the launch agents folder may declare the operator's home as its root, so that the folder can be made where it is missing, and changes nothing else in that home. Writing to any other folder outside these roots needs this rule amended first.

No write changes anything that physically resolves outside its root, whether by following a symbolic link, by a symbolic link that points at nothing, by a path replaced between the check and the change, by a held directory moved out of the root, or by writing to a file that has gained a link outside it. No existing file is changed in place, except a lock file: new content is published as a new file. No caller opts out, and no code outside the approved low-level package writes directly to a file under any of these roots.

## Why

Checking a path as a string was proven insufficient by confirmed escapes in the artifact, invariant, and initialization writers: symbolic links are legal repository content, so a path string never proves where a write lands. A later review found two more ways out that a check made only before writing cannot close, because a directory can be moved and a file can gain a link after the check; so a held directory is checked on both sides of every change, and content is published as a new file that no later link can reach. The state directory is held to the same rule because the harness owning a directory does not stop a link inside it from pointing out. The temporary folders are roots because a check's temporary folder has to sit on a short path: on macOS a socket file's path is limited to 104 characters, and the state directory's path leaves no room for one under it. A temporary folder is shared with other programs, so the harness writes there only what is its own and removes only what its own runs left, and every such write is held to the same rule against links.

The three folders outside the state are named because the work there can be done nowhere else: macOS reads launch agents only from its own folder, and a file an earlier build or an earlier guide put in the operator's home can only be moved out of the place it is in. They hold the operator's own files too, so the rule names the acts and not only the folders. Containment held by each writer is containment each new writer can silently lack; one primitive with no opt-out is a boundary a reviewer can find violations of by looking for writes that bypass it.
