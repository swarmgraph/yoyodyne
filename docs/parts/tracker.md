---
id: tracker
kind: part
title: The tracker and how the harness reads and writes it
supports:
    - design-document-upkeep
covers:
    - internal/beads
checked_at: 0c01b3f23cbf6e6f8fd5879a85dcbe65ccde7409
parent: overview
passages:
    - id: p6.1
      at: rules-that-must-hold/1
      words: Every call to the tracker goes through one
      changed: 7
    - id: p6.2
      at: rules-that-must-hold/2
      words: A listing that was cut short is refused,
      changed: 6
    - id: p6.3
      at: rules-that-must-hold/3
      words: The harness's own calls on one store are
      changed: 6
    - id: p6.4
      at: rules-that-must-hold/4
      words: Writes to the same item wait for one
      changed: 6
    - id: p6.5
      at: rules-that-must-hold/5
      words: A rebuild of the store holds the store
      changed: 6
    - id: p6.6
      at: rules-that-must-hold/6
      words: Every harness process on the machine that reaches
      changed: 7
    - id: p6.7
      at: rules-that-must-hold/7
      words: A busy tracker is told apart from a
      changed: 6
    - id: p6.8
      at: rules-that-must-hold/8
      words: Values written are read back. A price is
      changed: 6
    - id: p6.9
      at: rules-that-must-hold/9
      words: Closing an item ends its place first in
      changed: 6
    - id: p6.10
      at: rules-that-must-hold/10
      words: Writes are checked before they reach the tracker.
      changed: 6
    - id: p6.11
      at: rules-that-must-hold/11
      words: A fresh export is always taken before a
      changed: 6
evidence:
    - name: calls are served in the order they asked
      passage: p6.3
      kind: check
      names: test
      test: TestTheHarnesssCallsTakeTurnsInTheOrderTheyAsked
    - name: a person's reading goes ahead of page readings only
      passage: p6.3
      kind: check
      names: test
      test: TestAPersonsReadingGoesAheadOfPageReadingsAndNeverOfAWrite
    - name: a page reading keeps its place after 30 seconds
      passage: p6.3
      kind: check
      names: test
      test: TestAPageReadingIsPassedOverForAtMostItsBound
    - name: the readings of one page share the 30 seconds
      passage: p6.3
      kind: check
      names: test
      test: TestTheReadingsOfOnePictureShareTheTimeTheyMayBePassedOver
    - name: no two calls run at once beside an earlier build
      passage: p6.3
      kind: check
      names: test
      test: TestAnEarlierBuildsTicketSharesTheLineAndNoTwoCallsRunAtOnce
    - name: which calls take no ticket
      passage: p6.3
      kind: judgment
      names: In takesTurns in internal/beads/turns.go, only the store rebuild, a client of a tracker running as a server, and a client set to skip the line make their calls on the live store without a ticket.
status: active
revision: 9
changed:
    action: amended
    by: architect
    at: 2026-12-30T23:51:44.592299Z
    reason: 'The work on documents that misstate what is built (yoyodyne-hczrn), step 4: the rule on the order tracker calls are served in was built by yoyodyne-77pir and had no named evidence, so the document page could only show it as not checked. This names the five tests that show it, and one judgment for which calls take no ticket. The code and the tests were read at main 0c01b3f23cbf and agree with the rule. No text changes.'
approved:
    policy: approvals.designs
    revision: 9
    by: harness
    at: 2026-12-30T23:51:44.592299Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 217, for document-217.1 under the automatic approval policy
---
# The tracker and how the harness reads and writes it

Part of: overview

## What the part does

The harness keeps its work items in Beads, a tracker that stores them in a database inside the repository and is driven by its own command. This part is the only way the harness reads or writes that tracker. Developer runs and the management roles never run the tracker's command themselves: the harness runs it for them and hands back what it found.

It does five things:

- Reads one item at a time, lists the unfinished items and the ready items, and searches for the items started from one intake message by the number their origin carries.
- Writes to items: status, labels, notes, claims, prices, the mark saying which revision an item was closed on, origins, and an item's place first in line.
- Takes exports of the store into the repository, so a worktree and a commit carry the work items as they stand.
- Brings in rows exported on another machine.
- Records every call it makes, how long it waited for its turn and how long it ran.

## Rules that must hold

1. Every call to the tracker goes through one path. That path waits its turn for the store; drops any copy it holds of an item the call may change; ends the use of every shared answer (rule 6) before and after any call that writes; keeps up to 256 MiB of output; and records the call.
2. A listing that was cut short is refused, naming how many whole items it did read. A partial listing is never taken for the whole.
3. The harness's own calls on one store are served in the order they asked, except that a reading for a person's turn goes ahead of waiting readings that only refresh a page. It never goes ahead of a write or of a call that does not say what it is for. Once the readings of one page have been passed over for 30 seconds between them, they keep their places. Each call takes a ticket in a line kept inside the store's folder and shared by every harness process, and holds one running lock while it runs, so no two run at once. The store rebuild, a tracker running as a server, and clients set to skip the line make their calls without a ticket.
4. Writes to the same item wait for one another, across processes, on a lock kept inside the store. The store is found the same way the tracker's own command finds it, so two routes to one store share one lock.
5. A rebuild of the store holds the store lock exclusively and every other call holds it shared. New calls queue behind a waiting rebuild, so a rebuild cannot be kept waiting forever.
6. Every harness process on the machine that reaches one store shares three answers: the open list, the ready list, and a read of several items in one call. A shared answer is handed out for at most 30 seconds, and a write by any of those processes ends its use. Nothing the harness decides on the way to a write comes from a shared answer. An answer that was being read while a write ran, or that failed, is not kept.
7. A busy tracker is told apart from a refusal. A call that ran out its time limit, a write that waited out another write's lock on the same item, a call that waited out its limit in the line, and an export that never started behind another export all read as the tracker not answering in time. The caller leaves its work standing and asks again later.
8. Values written are read back. A price is checked at the precision it was written with. The closing revision mark is read back, because a mark that was never stored would let the next pull close the item a second time. An origin is written only onto an item that has none.
9. Closing an item ends its place first in line and clears its claim. Reopening an item and parking it are one write, because an item reopened unparked could be pulled at once. Sending an item back for design adds the needs-design label in the same write that reopens it.
10. Writes are checked before they reach the tracker. A label in an unsupported form, the same label named twice, or a label both added and removed in one write is refused before any call.
11. A fresh export is always taken before a worktree is prepared and before a commit that carries the export. The output is checked before it is written, so a failed export leaves the previous copy whole.

## What it connects to

- The scheduler, which reads the ready listing to choose work and writes claims, status and placement.
- Developer runs and reviews, whose tracker requests the harness carries out here.
- The management roles' conversations and passes, whose tracker actions are read, note and survey requests carried out here.
- Status and factory health, which read listings and the record of calls.
- Git, through the export: worktrees and commits carry it, and rows from another machine come in through it.
- The tracker's own command, which this part runs as a separate process, or a tracker running as a server where one is configured.

These designs, decisions and guides sit under this description:

- [Beads is the durable workflow store](../decisions/beads-durable-workflow-store.md): why the work items are kept in Beads.
- [Each tracker note the harness writes opens with a line giving its length](../decisions/tracker-note-length-marker.md): how a note that was cut short is told apart from a whole one.
- [At least one label per work item, from a configured list](../designs/one-label-per-item.md): which labels an item must carry, and where the list of them is kept.
- [Keeping the tracker store small](../designs/tracker-store-size.md): which writes change, when the store is rebuilt from its export, and the limit the harness keeps.
- [Every bd write on this machine waits its turn](../designs/bd-inside-the-turn.md): how bd's Git hooks, the tracker server, and a bd started outside the harness are kept from writing out of turn.
- [Scratch trackers in tests](../designs/scratch-trackers-in-tests.md): how a test gets a tracker, and how many are held at once.
- [The tracker version CI pins, and the times the tracker records](../guides/developing-yoyo/the-tracker-ci-pins.md): which version of the tracker the project's checks use, and how the times it records are read.

## Where its code is

All of it is in the tracker folder, `internal/beads`. Most files there have a test file beside them. Seven do not:

- `storelock.go`, the store lock;
- `writelock.go`, `writelock_unix.go` and `writelock_other.go`, the lock on each item's writes and its two forms for Unix and other systems;
- `exportidentity_unix.go` and `exportidentity_other.go`, which tell whether the export file is still the one that was read, in two forms for Unix and other systems;
- `exportversions.go`.

A developer changing one of these finds which tests in the folder drive it before relying on them. The parts described here are:

- the client: every item read and write, the one path every call takes, and how unusual stored values are read;
- the answers every harness process shares (`sharedanswers.go`), and the shared listings and listing reads;
- the line every call waits in;
- the store lock and the lock on each item's writes;
- the record of tracker calls;
- the export.

The same folder also holds code this description does not yet cover: the store rebuild, the tracker server, the remote copy, clearing up after finished work, the code that brings in rows from another machine, placement, the code that waits on other items, and the measurement of the store. A developer changing any of those reads the code first, and adds what it does here in the same change.

## How to test it

Run the project's Go tests for the tracker folder. Most tests drive the tracker's real command against a store of the test's own. That store comes from `internal/beads/trackertest` and nowhere else: the installed command makes one tracker for each test program, each test is given a copy of it, and only a few tests in one program hold one at a time, because making a tracker writes several times what one change to it does and the disk is shared with the real tracker. A test calls `trackertest.New` after `t.Parallel` and before it starts any time limit, or `trackertest.Init` where it needs arguments of its own for making the store. `TestEveryScratchTrackerComesFromThisPackage` there fails, naming the file and line, when a test makes one any other way. Measurements of how long calls wait are made on a copy of the live store, and calls made against a measurement's copy are left out of the record of calls, so a measurement never shows up as the factory's own traffic.

A change to the line, the locks or the shared listings needs a test with several callers at once. Every trap below was found under load and none of them shows up with one caller.

## Known traps

- **The tracker's own command does not queue.** A process that finds the store taken sleeps and tries again, sleeping longer each time, so under steady use the caller that has waited longest keeps losing to newer ones and runs out its time limit. On a copy of the live store, six readers waited up to 48 seconds for calls that took under two alone. Do not remove the line, or bypass it, without measuring.
- **Ticket order depends on how a ticket is taken.** A ticket is named for the moment it was taken. Reading the clock, making the file and locking it happen under one lock, because a call paused between reading the clock and making its file would otherwise make a ticket named earlier than one already let through, and the two would run at once.
- **A person's reading goes ahead of a page's, and of nothing else.** A ticket's name ends by saying whether it is a reading for a person's turn or one that only refreshes a page (`internal/beads/turnkind.go`). A person's passes waiting page readings, never a write or a call that says nothing of itself. A page's reading passed over for 30 seconds writes that on its ticket and is passed no more, and the readings of one picture share those 30 seconds. Once they are used up, the rest of that picture's readings keep their places from when they join the line. One picture is what is read under one `ForPageRefresh`; a client that says only that it refreshes pages, as Slack's does, has each status reading made under `OnePicture`, all of it. Because names alone no longer order two calls, each also holds one running lock while it runs. A build from before this ignores the ending and waits for every older ticket, so the two share the line safely.
- **Tickets left by a process that died.** The operating system releases a ticket's lock when its holder dies. A ticket nobody holds that is older than two seconds is removed by the next caller. A ticket that cannot be looked at is treated as held, so a call never jumps the line on a doubt about one ticket.
- **A show of several items holds the store for each of them.** A `bd show` naming several items held the store about half a second for each one (20 items 11 seconds, 50 items 31 seconds, on an idle copy), while `bd list --id` of the same items took about 0.4 seconds, and every listing waiting behind it ran out its limit. Read several items with `ShowMany`, which asks with `bd list --id`. `TestNoCodeShowsSeveralWorkItemsInOneCall` in `internal/beads/batchedshow_test.go` fails, naming the file and line, when code outside the test files passes more than one item to `bd show`, unless the file is on the list of exceptions there, which is empty.
- **`ShowMany` costs a second listing for the items linked to.** It gives each link the linked item's status and title, as `bd show` does, by listing every item linked to in one more call for each fifty. A caller that needs only an item's status, closed time and parent reads with `ItemsAsListed`, one listing for each fifty. The reading of the development manager's decisions to wait used `ShowMany` and, read by every status reading and every pull, was about half the store's time in an hour with no slow listing (`docs/history/diagnoses/yoyodyne-ifd-428-126-4-43-slow-listings.md`). A status reading now takes those items from the listing of every item it already has, and only a pull and a conversation ask for them.
- **Overlapping writes to one item lose notes.** Measured: 4 of 15 batches lost a write before the lock on each item existed.
- **Holding the listing lock while waiting in the line slows every listing.** It made listings wait about three times as long as other calls. Clients in the line take no listing lock; only clients outside the line do.
- **Shared answers are files beside the locks.** The open and ready listings, and a read of several items, are kept in `yoyodyne-writes/shared-answers` for every harness process. Each write replaces a mark there before and after it runs, and an answer whose mark no longer matches is not used. A `bd` run by hand replaces no mark, so its change can go unseen for 30 seconds. A reading that leads to a write goes through `live`, which never uses a shared answer.
- **A shared read can fail for a reason that is not the tracker's.** If the read failed only because the caller it ran for gave up, a waiter that has not given up reads again instead of taking that failure.
- **Which process runs the command is left out of what makes two listings the same.** The process runner holds functions that cannot be compared, and two runners asking one store the same question get one answer.
- **Unusual stored values are read in fixed ways.** A parking value that is not text reads as unparked. An executor nobody recognises is kept as written, so no run takes the item. A partial price reads as no price. A date that cannot be read reads as unknown.
- **A timed out call says why.** It names who the call was for, and whether the tracker's own limit stopped it or the caller's shorter deadline did. Keep both when changing the path, because they are how slow calls are diagnosed.
- **A call's time limit has to outlive whoever made it.** Each call to the tracker's command runs in a process group of its own, so the group kill that ends a yoyo process does not reach it, and a timer in that process ends with it. A listing whose caller had gone held the store for more than two hours, and every call behind it waited. So the one path starts the command with a watcher in its own group that carries the limit itself: five seconds past the limit it writes one line to the system log, tagged `yoyo`, naming the command with its arguments, how long it ran and which process started it, and kills the whole group (`EndsOnItsOwn` in `internal/execution/owndeadline.go`). While the caller still waits, its own timer ends the call first and the watcher goes with it. `TestTrackerCommandLeftByItsCallerIsEndedAtItsLimit` in `internal/beads/leftbehind_test.go` starts a call from a helper process that exits at once and checks the command and its child are gone.
- **bd's own Git hooks run bd outside the line.** Each hook in `.beads/hooks` runs `bd hooks run <hook>` with `BD_GIT_HOOK=1`, on every commit, worktree and merge. So every process the harness launches has a bd script first on its `PATH` (`internal/hookbd`, `internal/execution/toolsfirst.go`) that does nothing for those calls in the managed repository and hands every other call to the real bd. The process runner finds a bare `bd` past the script, so a client started inside a hook still reaches the real bd. On bd 1.1.2, from its help and a run on a copy of the store: `pre-commit`, `post-checkout` and `pre-push` run chained hooks, of which there are none here; `prepare-commit-msg` adds an agent identity trailer, and added nothing on the copy; `post-merge` imports `issues.jsonl` into the store, skipped only while `sync.remote` is set in `.beads/config.yaml`, and on the copy with it unset it did change the store. Each hook skips bd's backup and automatic export. The harness relies on none of it.
- **Exports are limited.** Apart from the fresh export before a worktree or commit, an export is taken at most every five minutes, and only if the store's files changed. Exports queue on their own lock, and one that queued behind a newer export uses that export's result.
- **Bringing in rows from another machine.** This holds each item's write lock, taken in sorted order. It skips any item that changed here since the comparison was made, and removes labels and dependencies the incoming rows would otherwise leave behind.
