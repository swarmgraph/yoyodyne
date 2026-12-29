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
    - yoyodyne-07720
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
      at: 2026-12-28T05:28:53.505189Z
      reason: 'Reports 8f5c9f07 and 4ccf96c4 from the reviewer of the change moving the Slack tokens out of slack.env (yoyodyne-tejwj): the rule named neither the folder holding slack.env nor the LaunchAgents folder. The last revision was refused in run-8d69399b2ee0b1a3774d2cf184d4db02 because its closed list left out iTerm2''s settings, which /terminal-setup changes with macOS''s defaults command (setUpITerm in internal/console/setup.go). This one allows that one change and says how a change made by another program''s command is treated, covers VS Code Insiders, adds the machine home and the separate intent repository, which the harness already writes through the primitive, and makes the closing sentence about changes that add a write somewhere new. Checked against main at cdc49c5b. The protection against links is unchanged.'
    - action: amended
      by: architect
      at: 2026-12-29T23:51:06.873364Z
      reason: 'Report report-0a48fe803083d5f85945ecc157671076 from the reviewer of the change giving Claude Code its instructions in a file (yoyodyne-07720): the rule allowed only a folder for each check in a temporary folder, while the provider adapters design requires one for each Claude Code session, and the Codex adapter, a check stage''s search path and a conformance reading already make their own. The rule now allows a new folder the harness makes for one piece of its own work. Naming only the session folders was rejected, because the other uses would still break the rule and each new one would need an amendment. Checked against main at 529f2b2ca and the change at 18cee995c. The protection against links, the duty to use the shared write primitive, and what may be removed of other programs'' files are unchanged.'
---

## Must hold

Every write the harness owns passes through the shared write primitive and declares the root it is confined to: the repository, or the separate intent repository where a project keeps its documents in one; a harness-managed worktree; the machine home; the harness's state directory, including every write under the harness's state directory; a temporary folder the harness or a session it started writes to, which is the system temporary folder and each provider's session temporary folder the harness knows; or one of the places outside these that the paragraph after next names.

In a temporary folder the harness writes only inside folders of its own. Each is a new folder it makes for one piece of its own work, such as one check, one provider session or one command, and never a folder that was already there; they may sit together in one folder the harness keeps for them. It removes each when that work ends. One left behind because the harness was stopped is never used again, and may be cleared later by the harness or left for the system to clear. The harness removes nothing else there but the leftovers of its own runs' build tools that the low disk space design names.

These places in the operator's own folders may be changed too, each only by the acts named with it:

- `~/Library/LaunchAgents`: the harness writes and removes its own launch agents, and removes the operator's old maintenance job when it retires that job.
- `~/.config/yoyo/<product>/slack.env`: it takes the Slack tokens out, by replacing that file or removing it.
- The folders where earlier builds kept their configuration and the machine file: it moves those files into the machine home, and removes a folder the move left empty, the configuration folder itself included. Where that move is undone, it puts the same files back where they were, making their folder again where it is gone.
- The `keybindings.json` of VS Code or VS Code Insiders, whichever the operator runs `/terminal-setup` in: it adds the one entry for shift-return and keeps everything else in the file as it was.

A write to one of these places may declare the operator's home, or the folder that holds the place, as its root, so that a missing folder can be made or an empty one removed; it changes nothing else there. A change that adds a write by the harness to any other place outside these roots needs this rule amended first.

Some settings are changed by running another program's own command, which does the writing itself, so the shared write primitive does not carry it. One such change to the operator's own settings files is allowed: when the operator runs `/terminal-setup` in iTerm2, the harness runs macOS's `defaults` command to add the one key binding for shift-return to iTerm2's settings. It adds nothing where shift-return already has a binding, and leaves every other setting as it was. A change that has the harness edit any other program's settings this way needs this rule amended first. A command is never used to write a file the harness could write through the primitive.

No write the harness makes changes anything that physically resolves outside its root, whether by following a symbolic link, by a symbolic link that points at nothing, by a path replaced between the check and the change, by a held directory moved out of the root, or by writing to a file that has gained a link outside it. No existing file is changed in place, except a lock file: new content is published as a new file. No caller opts out, and no code outside the approved low-level package writes directly to a file under any of these roots.

## Why

Checking a path as a string was proven insufficient by confirmed escapes in the artifact, invariant, and initialization writers: symbolic links are legal repository content, so a path string never proves where a write lands. A later review found two more ways out that a check made only before writing cannot close, because a directory can be moved and a file can gain a link after the check; so a held directory is checked on both sides of every change, and content is published as a new file that no later link can reach. The state directory is held to the same rule because the harness owning a directory does not stop a link inside it from pointing out.

The temporary folders are roots because some work has to be done there. A check's temporary folder has to sit on a short path: on macOS a socket file's path is limited to 104 characters, and the state directory's path leaves no room for one under it. A provider session may need a folder outside the repository and its settings, or a file that lasts only as long as the session, such as the one holding its instructions. A temporary folder is shared with other programs. What keeps their files safe is that the harness writes only inside new folders of its own and removes only those and what its own runs left, and that every such write is held to the same rule against links. The kind of work a folder is for does not change that, so the rule gives examples of it and not a closed list.

The places in the operator's own folders are named because the work there can be done nowhere else: macOS reads launch agents only from its own folder, VS Code reads only its own file, and a file an earlier build or an earlier guide put in the operator's home can only be moved out of the place it is in, or put back there. They hold the operator's own files too, so the rule names the acts and not only the places. iTerm2's settings go through macOS's command because macOS keeps those settings in memory and may write its own copy over a file changed underneath it.

Containment held by each writer is containment each new writer can silently lack; one primitive with no opt-out is a boundary a reviewer can find violations of by looking for writes that bypass it.
