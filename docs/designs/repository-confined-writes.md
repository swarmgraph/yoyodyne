---
id: repository-confined-writes
kind: design
title: 'Repository-confined writes: physical containment for every owned writer'
supports:
    - v1-goals
covers:
    - internal/repowrite
    - internal/slack/launch.go
    - internal/slack/state.go
checked_at: 981b735c0b8d1580b935e9f09a24159b985985ba
parent: developer-runs
status: active
revision: 8
changed:
    action: amended
    by: architect
    at: 2026-12-19T04:39:58.397056Z
    reason: 'Slack log and Slack state item (yoyodyne-k5w): writes down the November 24 ruling, which was never sent. The process that starts a program often exits first, so a hidden yoyo command copies each started program''s output from a pipe. It runs in its own session, holds no secrets, is never restarted, appends in batches of at most 64 KiB, and writes one stop file then discards if its checks stop it. Programs receive and discard the broken pipe signal rather than ignoring it. The rule covers everything internal/slack/launch.go starts: the Slack service, dashboard, scheduler and supervisor. Build step 1 also moves Slack''s state store onto the confined writer. Rejected: the starter, the program itself, the supervisor, or a named pipe copying the output. Checked against main 981b735c; the code list adds launch.go and state.go.'
approved:
    policy: approvals.designs
    revision: 8
    by: harness
    at: 2026-12-19T04:39:58.397056Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6386, for document-6386.1 under the automatic approval policy
---
# Repository-confined writes: physical containment for every owned writer

Part of: overview > developer-runs

## What this is for

The August 21 security analysis confirmed that the artifact, invariant, and initialization writers could be led outside the repository. Checking a path as a string is not containment when any existing part of the path can be a symbolic link, and symbolic links are legal repository content. A write made for the repository could create or change content outside it by following a link, by a path being replaced, or by a missing file being treated as safe to create.

A later review of the preserved implementation found two more ways out that a check made before writing cannot close:

- a directory the writer holds open can be moved outside the root after it was checked, so the write lands outside;
- a file can gain a second link from outside the root after it was checked, so writing to it changes a file outside.

This design is the one boundary that closes the whole class. It serves the goal that safety invariants hold whatever the configuration says: keeping writes inside the repository is not something a project's content should be able to switch off. The standing rule it carries is [repository-writes-are-physically-confined](../decisions/invariants/repository-writes-are-physically-confined.md).

It is the design the recovery of the shared confined writers (yoyodyne-xdj) is built against. Its revision for containment against directory moves and late links is yoyodyne-ifd.437.31. The state directory's part of it comes from the artifact kinds and state root ruling (yoyodyne-ifd.437.26). Who copies a started program's output to its log, and what happens when that copying stops, is ruled for the Slack log and Slack state item (yoyodyne-k5w) in [Output of a child process](#output-of-a-child-process).

## Where this stands

Read against the code at main 62d9a16a5 (November 21, 2026), from the [second comparison reading of the checks designs against the code](../history/diagnoses/yoyodyne-ifd-437-84-4b.md), and the launcher and Slack's state again at main 981b735c (December 18, 2026). Most of this design is a plan, not yet built, and the standing rule is not yet met. This section says exactly what is built; the sections after it say what must be true when the work is finished, and [Build order](#build-order) says how the gap is closed.

Built:

- A confined writer package, internal/repowrite, with two strengths. Root checks a path by resolving it, then writes by path; the package's own header says this does not hold if the path is swapped between the check and the write. PinnedRoot uses Go's os.Root handles, which keep lookups beneath the root.
- The artifact, invariant and initialization writers, document publication, the install cache, outside file landing, pinned files, the heavy check permits, the merge queue records, launch records, the dashboard, follow ups, tracker exports and locks, the MCP call record and the intake record write through one of the two.
- A shared table of seven fixed filesystem shapes, run against the artifact, invariant, initialization, worktree, Slack and two run state writers.
- Logs of MCP servers come through pipes the harness reads.

Not built:

- The descriptor walk with openat2 or openat, the checks of the held directory before and after each change, the exchange and no replace renames, link counts, batched appends with checks, the removal holding directory, the platform and filesystem list, and the test hooks.
- Refusing a symbolic link given as an absolute path: Root follows any link whose target resolves inside the root, absolute ones included. PinnedRoot refuses every symbolically linked directory, which is stricter than this design asks and is allowed.
- The state directory as a root written only through the confined writer. In internal/runstate, 56 files that are not tests write with plain file calls, and 51 of them never use the confined writer. Among them are the run record store, the conversation records, the intake hold and the reservation lock. Slack's state does the same: Store.write in internal/slack/state.go makes its temporary file and renames it with plain file calls, and the store creates its directory with one. Several worktree and setup files do the same, and the memory store takes its lock and renames its archive directly.
- A child's log through a pipe. The launcher in internal/slack/launch.go opens the log through the confined writer and hands that descriptor to every program it starts: the Slack service, the dashboard, the scheduler, and the supervisor when `yoyo start` detaches it.
- Never shortening a file in place: Root.Truncate cuts a file in place, and the memory store uses it.

## The contract

One shared write primitive, in a single small package, through which every write the harness owns passes. A root is the directory a writer declares:

- the repository;
- a harness-managed worktree;
- the harness's state directory.

The root is opened once and held by an open descriptor for the whole operation. The conformance suite proves each requirement below rather than assuming it.

- **Containment is physical, and proven when the change is made.** The primitive resolves the real filesystem and refuses any target with an existing part that resolves outside the root. A string prefix or a cleaned path proves nothing here and is not accepted as evidence.
- **Checking and changing are not separate steps.** The walk that checks is the walk that writes, relative to open descriptors beneath the root, one path part at a time.
- **A held directory is proven still beneath the root on both sides of every change.** A check made only before writing is not enough.
- **No existing file is changed in place, except a lock file.** Content is published as a new file, so a link that appeared later can never carry a write outside.
- **A missing descendant is accepted only under a contained ancestor.** Creation proceeds from the nearest existing ancestor that is physically inside the root, relative to its open descriptor, so the chain being created cannot be redirected while it is created.
- **A symbolic link is never written through.** A symbolic link as the last part of a write's target is refused, whether or not what it points at exists.
- **No caller can opt out.** The package offers no unconfined write. A writer whose real target is another root declares that root. No flag, parameter, or fallback waives containment.
- **No descriptor the primitive opened is handed to another process.** Every write to a file the primitive opened is made by the primitive, so every check below runs for it.
- **A refusal says what was refused and why, and leaves nothing behind.** It names the operation, the root, the path relative to the root, and one reason from the fixed list below. Neither the root nor anything outside it is left changed: a change the after check rejects is undone.

## Looking a path up

Every lookup starts from the root's descriptor. Each platform uses its own method, and every other platform is refused.

- **Linux, kernel 5.6 or later.** `openat2` with `RESOLVE_BENEATH`, `RESOLVE_NO_MAGICLINKS` and `RESOLVE_NO_XDEV`. The kernel refuses a lookup that would leave the root, and refuses one that would cross onto another mounted filesystem.
- **macOS 11 or later.** The walk opens each part with `openat` and `O_NOFOLLOW`, relative to the directory held before it. Where a part is a symbolic link, the walk reads it with `readlinkat` and resolves its target by the same walk from the directories already held. It refuses a target that is absolute, a `..` that would climb above the root, and a part on another device than the root. At most 40 links are followed in one lookup.

On both platforms, a symbolic link inside the root whose relative target stays inside the root is followed as before, so contained paths keep working.

A symbolic link written as an absolute path is refused even when it points inside the root. This narrows what the August text allowed, and it is deliberate: an absolute path names a place by string, and a string proves nothing about where it lands. The built Root does not yet refuse it; see [Where this stands](#where-this-stands).

The primitive records, for each directory it holds:

- the path relative to the root by which it was opened;
- its device and file number, taken with `fstat` on the held descriptor.

## Checking a held directory

The check looks the recorded relative path up again from the root's descriptor, by the method above. It then compares the device and file number found with those of the held descriptor. The held directory is still where it was, beneath the root, only if they match.

The check runs before every change and again after it. A directory moved out and back between the two checks leaves the change inside the root, which is where it rests.

## Each kind of change

New files are written under a name that begins `.yoyodyne-tmp-` and is unique for each write, in the target's own directory. They are created with `O_CREAT`, `O_EXCL` and `O_NOFOLLOW`, written, synced, and checked to have exactly one link before they are published. The built package names them `.yoyo-write-` followed by a unique part; the name is not part of the guarantee, and the build that strengthens the primitive may keep either.

Creating a file:

1. Check the held directory.
2. Write the new file under a temporary name.
3. Publish it under its real name by a rename that refuses to replace anything: `renameat2` with `RENAME_NOREPLACE` on Linux, `renameatx_np` with `RENAME_EXCL` on macOS.
4. Check the held directory again.
5. If that check fails, remove the published name, after confirming it is still the file just written by its device and file number. That returns the directory, wherever it now is, to how it was.

Replacing a file:

1. Check the held directory.
2. Write the new content under a temporary name.
3. Swap it with the existing file: `renameat2` with `RENAME_EXCHANGE` on Linux, `renameatx_np` with `RENAME_SWAP` on macOS.
4. Check the held directory again.
5. If that check fails, swap back.
6. In either case, remove the temporary name, which now holds the old content.

The old file's content is never changed, so a link to it from outside keeps exactly what it had.

Shortening a file is a replacement whose new content is the part kept. A file is never truncated in place.

Appending:

1. Open the file through the walk with `O_WRONLY`, `O_APPEND` and `O_NOFOLLOW`.
2. Before each batch of at most 64 KiB, check the held directory and confirm with `fstat` that the file has exactly one link.
3. After each batch, check both again.
4. If either fails, stop, refuse every further append to that file in this operation, and report it.

What appending means to a reader is unchanged.

The harness cannot stop another program running as the same user from linking a file it can see. What it guarantees is narrower and exact:

- it never writes to a file that already had a second link when checked;
- it stops within one batch of a link appearing;
- it never changes any file that was outside the root.

The batch already written when a link appeared is not undone, because undoing it would be another write through the same link.

### Output of a child process

The launcher in internal/slack/launch.go starts programs that must outlive whatever started them: the Slack service, the dashboard, the scheduler, and the supervisor when `yoyo start` detaches it. The process that calls the launcher, such as a short maintenance pass, often exits within seconds. So the process that started a program cannot be the one that copies its output: once it exits, nothing reads the pipe. This rule covers every program that launcher starts, and any program a later change has it start.

The started program is never given a descriptor for its log, because a program writing to it directly would skip the checks above. Instead, for each program it starts, the launcher:

1. Makes a pipe.
2. Starts a copying process first: a hidden `yoyo` command, not listed in its help, in a session of its own, so nothing that stops the caller stops it. It is given the pipe's reading end, the log's root and the log's path relative to that root, and nothing else. Its environment carries no tokens or other secrets; only what it needs to find its own files.
3. Starts the program in a session of its own, with the pipe's writing end as its standard output and standard error, and no descriptor that names the log.
4. Closes both ends of the pipe it holds, and returns.

The copying process:

- reads the pipe and appends what it reads to the log through the primitive, in batches of at most 64 KiB, with the checks before and after each batch;
- runs until the pipe closes, which is when the program and every process that inherited its output have ended, and then exits;
- is never restarted by anything. A program started again gets a new copying process with it.

If the checks stop the appends, the copying process writes one file through the primitive at the log's root, named after the log with `.stopped` added, saying in plain words which log stopped, why, and when. If that write is refused too, it writes nothing more. Either way it keeps reading the pipe and discards what it reads, so the program never blocks on a full pipe. `yoyo doctor` names a log that has such a file.

If the copying process ends while the program runs, the program's next write to its output fails with a broken pipe, and its further output is lost rather than written unchecked. No program the launcher starts ignores the broken pipe signal, because the programs it starts in turn would inherit that and could end up writing into nothing without knowing. A long-running program receives the signal and discards it, so the write returns an error and the program keeps running; it does not stop its work because its log is gone. The next time that program is started, it gets a new copying process and a working log.

Output that a service manager such as launchd writes for a service it runs is the service manager's write, not the harness's, and this design does not cover it; see the deferred list.

Rejected for this:

- **The process that started the program copies its output.** It is often a short pass that exits within seconds, leaving the pipe with no reader.
- **The program copies its own output.** A crash's last words go to standard error and would be lost with it, and the Slack service holds tokens that the copying code then shares a process with.
- **The supervisor copies every program's output.** The supervisor is itself started by this launcher, and is restarted for every new build; each restart would cut every program's log at once.
- **A named pipe in the state directory.** It is a path, which is what this design will not trust, any process as the same user can open it, and a crashed writer leaves it behind to clean up.

### Removing and creating

Removing a file:

1. Rename the checked name, without replacing anything, into the primitive's own holding directory, `.yoyodyne-removing` at the root.
2. Confirm that what arrived there is the file that was checked, by its device and file number.
3. If it is, remove it there. If it is not, rename it back and refuse.

A removal removes only the file that was checked.

Creating a directory:

1. Check the held directory.
2. Create the new directory with `mkdirat`.
3. Open it with `O_NOFOLLOW` and `O_DIRECTORY`, and record it.
4. Check the held directory again.
5. If that check fails, remove the new directory.

Lock files are the one exception to publishing new files. A lock is identified by the file itself, so it is created once with `O_EXCL` and never replaced, which keeps lock identity stable. Before and after every write to a lock file, the primitive checks the held directory and confirms the file has exactly one link. A lock file found with more than one link is refused and not written.

## Supported environments, and what is refused

Writes are supported on two platforms:

- Linux 5.6 or later, on ext4, XFS, Btrfs or tmpfs;
- macOS 11 or later, on APFS.

These are the filesystems that provide both the exchange and the rename that refuses to replace. On any other platform or filesystem the primitive refuses every write and names what it found. There is no fallback to an ordinary rename or an ordinary write, because neither keeps the guarantee. Today PinnedRoot refuses only two platforms Go names js and plan9, Root checks no platform, and nothing checks the kernel version or the filesystem.

Every refusal gives one reason from this list:

- a symbolic link leading outside the root;
- a symbolic link given as an absolute path;
- a symbolic link as the last part of the target;
- a path crossing onto another filesystem;
- a held directory no longer beneath the root;
- a file with more than one link;
- a removal target that changed before it was removed;
- an unsupported platform;
- an unsupported filesystem.

## The state directory

The harness's state directory is a root like the others. Every store in `internal/runstate`, the memory store, the conversation records, Slack's state and the lock files write through the primitive with the state directory declared as their root. Nothing written there is excused because the harness, rather than the project, owns the directory.

Most of those stores do not yet do so; [Build order](#build-order) moves them. Until the last of them has moved, the standing rule is held this way:

- A change that adds a direct write under any of the three roots, outside the confined writer's package, is refused by review and by the check in step 3 below.
- A change that touches a store still on that check's list, without adding a direct write, is not refused for the writes already there. Moving that store is its own step.

## Build order

Each step is one bounded piece of work, verified on its own, in this order:

1. **Every program the launcher starts has its output copied from a pipe, and Slack's state writes through the confined writer.** The launcher in internal/slack/launch.go starts a copying process and the program as [Output of a child process](#output-of-a-child-process) says, for every program it starts. The programs it starts receive and discard the broken pipe signal. Slack's state store in internal/slack/state.go makes its directory and writes and renames its files through the confined writer, with the state directory as its root. The writer table's row for a child's log runs against the copying process. This is the Slack log and Slack state item (yoyodyne-k5w), built over internal/repowrite as it stands.
2. **Shortening a file becomes a replacement.** Root.Truncate is replaced by a write of the kept part as a new file published over the old one, and the memory store uses it. No call that cuts a file in place is left in the package.
3. **A check in make test lists every direct writer.** It lists each file that is not a test and calls a direct file write (create, rename, open for writing, make directories, remove, truncate) under internal/runstate, internal/slack, internal/gitworktree, internal/cli and internal/home, outside internal/repowrite. The list is kept in the repository and may only shrink: a file added to it fails the check, and a file that no longer writes directly must be taken off it. This is the same kind of check the design for one owner for each guarantee uses.
4. **The run record store writes through the confined writer,** including its reservation lock and its appends, and leaves the list.
5. **The conversation records write through the confined writer,** and leave the list.
6. **The rest of the state directory moves,** in reviewable groups: the intake hold first, then the remaining run state stores a few files at a time, each group leaving the list.
7. **Lock files open through the confined writer's lock call,** including those in the run state stores that already use it for everything else and the worktree lease and registry.
8. **The confined writer is strengthened to the whole contract:** the descriptor walk on both platforms, the checks of the held directory before and after each change, the exchange and no replace renames, link counts, batched appends with checks, the removal holding directory, refusing an absolute symbolic link, the platform and filesystem list, the conformance rows for moved directories and added links, and the test hooks. This step may be split by kind of change. When it lands, every writer on the moved list is covered at once.

The order puts the strengthening last on purpose. Once every writer uses one package, making that package meet the contract is one change in one place. Strengthening it first would leave half the writers outside it while the rest moved onto a package that was itself still changing.

## The conformance suite

One shared table of filesystem shapes, run against each writer rather than once in the abstract, in disposable temporary directories. Its rows are:

- a normal path;
- an existing symbolic link to a file;
- a symbolic link as a directory part;
- a symbolic link that points at nothing;
- a symbolic link given as an absolute path, pointing inside the root;
- missing descendants under a safe ancestor;
- nested traversal;
- a path crossing onto another filesystem;
- a held directory moved outside the root between the first check and the change;
- a held directory moved outside the root between the change and the second check;
- an ancestor of the held directory moved outside the root;
- a second link from outside added to a new file before it is published;
- a second link from outside added to a file between two append batches;
- a second link from outside added to a child process's log between two batches copied from its pipe;
- a second link from outside added to a file being replaced or shortened;
- the file at a removal target swapped for another between the check and the removal;
- a lock file with a second link;
- an unsupported filesystem.

The built table, in internal/repowrite/writertest, has the first seven of these as fixed shapes. For a link to elsewhere in the root it accepts either following or refusing; once step 8 lands it requires refusal for an absolute link.

The moves and links happen at exact points through test hooks, so each row runs the same way every time. The hooks are compiled into the primitive's package rather than only into its tests, because the tests of other writers, such as the conversation store's, drive the same hooks and Go cannot reach a hook in another package unless a production file exports it. Three things keep that safe:

- The function that sets a hook calls `testing.Testing()` and panics when it reports that the program is not a test binary, so no production code path can install a hook.
- With no hook set, each hook point is one check that the hook is unset, and changes nothing.
- A test builds and runs a small program that is not a test binary, tries to set a hook, and confirms the panic.

The writers each row runs against are:

- artifact, invariant, and initialization writers;
- document publication;
- the stores in `internal/runstate` and the memory store;
- conversation records;
- Slack's state;
- lock files;
- the copying process for the logs of programs the harness starts;
- cleanup.

Each writer produces the same safe result, or the same kind of error, for each row. The minimal reproductions of the confirmed escapes are kept as regression tests, separate from the table, so the specific defects that forced this design cannot silently return.

## What is enforced in code

When the build order is finished:

- Every lookup is relative to an open descriptor beneath the root, by the platform's method above, and every other platform is refused.
- The held directory is checked against the root before and after every change, and a failed check after a change undoes it as that change's rule says.
- No existing file is written in place except a lock file.
- New files are created with one link on the root's device and published by a rename. Replacements are published by a swap that can be reversed.
- Appends check the link count and the held directory before and after each batch, and stop on failure.
- No descriptor the primitive opened is handed to another process. A started program's log is written from a pipe by a copying process that holds no secrets, and no program the launcher starts ignores the broken pipe signal.
- A removal removes only the checked file.
- The state directory is a root like the others, and its stores write through the primitive.
- A check in make test refuses any new direct write outside the primitive's package.
- A test hook cannot be set outside a test binary.

Nothing here is left to a writer's own care or to configuration.

## Alternatives rejected

- **A second check before writing.** It narrows the window between check and change and leaves it open. The item that asked for this revision says so, and the moved directory row proves it.
- **Locking the directory against change.** Advisory locks bind only programs that ask for them, and nothing makes another process ask.
- **Writing every file in place after checking its link count.** A link added between the check and the write carries the write outside. Publishing a new file is the only way a later link cannot change what was outside.
- **Refusing every symbolic link.** That would break contained paths that repositories legitimately use. Following only relative links that stay inside keeps them working.
- **A fallback to ordinary writes on other filesystems.** It would silently give up the guarantee wherever the swap is missing. Refusing with the filesystem named is honest, and the supported list can grow by revising this design.
- **Handing a child its log's descriptor, checked only when opened.** A link added after the opening would carry every later write by the child outside the root, which is exactly the case the append checks exist for.
- **Test hooks compiled only into tests by a build tag.** A test run without the tag would skip the rows for moved directories and added links without saying so, and a skipped row reads as a pass.
- **Narrowing the standing rule to the writers that already comply.** It would make the rule true by giving up the boundary the brief asks for. The rule stays, and the build order closes the gap.
- **Strengthening the primitive before moving the writers.** Rejected for the reason given under [Build order](#build-order).

The alternatives rejected for who copies a started program's output are under [Output of a child process](#output-of-a-child-process).

## When other v1 code may be built

Implementing other V1 code was held until, and only until, all of these hold:

- the shared contract is implemented;
- the artifact, invariant, and initialization writers use it;
- the known escape cases have regression coverage;
- the table passes for each of those writers, including the rows for moved directories and added links.

The hold is deliberately narrow. It restores delivery while closing the confirmed defects completely, and it does not extend: broader migration proceeds after it is lifted, not inside it. Lifting the hold releases implementing code; it is not a claim that filesystem security work is complete. An independent reviewer verifies physical containment and the table before the hold is lifted.

The hold was lifted with the artifact, invariant and initialization writers on Root and the seven fixed shapes passing. The rows for moved directories and added links did not exist then and do not exist now, so the last condition was not met as written; step 8 of the build order is what meets it.

## Deferred, deliberately

- Output a service manager such as launchd writes for a service the harness defines: that is the service manager's write, and checking the path the harness gives it is a later revision of this design.
- Git worktree, ref, branch publication, and remote boundary behavior, covered directly: changes to a remote are not assumed safe because ordinary file writers migrated.
- A security review stage after v1, triggered by risk and connected to management readiness rather than to a new security coordinator role.
