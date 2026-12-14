---
id: dating-a-stall-from-outside-the-scheduler
kind: design
title: 'Dating a stall from outside the scheduler: the scheduler stamps each pull''s start beside its watch lock, and the stall check outside it reads that stamp'
supports:
    - milestone-goals
covers:
    - internal/readmodel/emptyslots.go
    - internal/cli/schedule.go
checked_at: 58ff2c7c3ed8d0aa88d06f77af41fbd618fa15ce
built: built
parent: forward-progress
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-14T04:47:51.309129Z
    reason: The scheduler-stall fix (yoyodyne-yrcv) builds everything this design decides, so it moves from proposed to built and names the one extra file the fix changed.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-14T04:47:51.309129Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5988, for document-5988.1 under the automatic approval policy
---
Part of: overview > status-and-factory-health > forward-progress

## What this is for

This design settles the fault behind the scheduler's apparent 15-minute gaps: the first on December 3 from 20:28 to 20:43 PST, and four more on December 13 (the scheduler-stall item, yoyodyne-yrcv). It serves the goal in [the milestone goals](../product/milestone-goals.md) for Yoyodyne's first week on its own repository: no hour with ready work waiting and a developer slot idle. That goal can only be measured if the stall record says truthfully when ready work began to wait. It sits under [forward progress](forward-progress.md), which owns how a stall is counted.

Its list of code names only the two files its parent also lists. The decision below also changes `internal/runstate/watch.go`, and the check in `internal/cli/reconcile.go` comes to call `internal/watchdog/watchdog.go` differently. Those three are named here so a reviewer checks them too.

## What was found

The developer's run on main at 9dab362b found the cause, and this design rests on that finding. In none of the five cases was the scheduler's loop away from its top. Each time, the next piece of a chain became ready only when the piece before it closed, and the scheduler started it 1.9 to 4.3 minutes later.

The stalls were opened by the stall check that `yoyo reconcile` takes (`checkForStall` in `internal/cli/reconcile.go`), not by the scheduler's own check. That check calls `Checker.Check` in `internal/watchdog/watchdog.go`, which passes no pull time. With no pull time and no record of empty slots standing, `ReadyWaitingSince` in `internal/readmodel/emptyslots.go` dates the wait from when the scheduler's session started, often hours earlier. So a stall dated about 14 minutes back opened seconds after a chain piece closed, and the pull that started that piece a minute or so later closed the stall again.

The scheduler's own check is not affected: it calls `Checker.CheckBeforePull` with the start of its previous pull (from `internal/cli/schedule.go`). The fault is that nothing outside the scheduler can learn that time, because the session writes nothing for a pull that leaves its account of itself unchanged.

## Decision

1. **The scheduler stamps the start of each pull beside its watch lock.** `WatchHolder` in `internal/runstate/watch.go` gains one field, `pulled_at`: when the session holding the watch began its latest pull. The session rewrites the holder file at the start of every pull, through the same whole-file replace `stampHolder` already uses, keeping its session, process, build and `held_at` as they are. The session holding the lease is the only writer, as it is today.
2. **The stall check outside the scheduler uses that stamp.** Before `checkForStall` takes its reading, it asks whether the watch lease is held (`WatchStore.Held`) and reads the holder (`WatchStore.Holder`). Where the lease is held, the holder's session is the newest running session on the watch log, and `pulled_at` is set, it takes the reading through `Checker.CheckBeforePull` with that time, exactly as the scheduler does of itself. In every other case it passes no pull time, as today.
3. **Nothing else about counting a stall changes.** A record of empty slots standing still dates the wait from when that stretch began. A stamp written by an older build has no `pulled_at` and reads as no pull time.

This still catches a stuck scheduler. A session whose loop has stopped stops stamping, so its `pulled_at` grows old and the wait is dated from it. A session that is pulling every minute dates any wait from under a minute ago, so the check outside it opens no stall for work that became ready since that pull.

Under the rule that a new record of waiting work needs a ruling ([new waiting records need a ruling](../decisions/invariants/new-waiting-records-need-a-ruling.md)), this is a field added to an existing record, written only through that record's existing way of saving and by its one writer. It is not a new record. The check in `yoyo reconcile` only reads it.

## Rejected

- **Having the check outside the scheduler leave stalls to a live session that holds the watch lock.** A session can be alive and stuck, and catching that is what the check outside it is for.
- **Dating the wait from the newest closed item or from the session's last idle line.** The first needs a tracker read on every check, and neither covers work that became ready because it was admitted rather than because something closed. Both are partial.
- **Writing each pull to the watch log.** That adds about 1,440 lines a day per product to a log every status reading parses, to carry one moment of which only the newest value matters.

## Not decided here

The 1.9 to 4.3 minutes between a chain piece closing and the next piece starting is real delay, separate from the false stalls. Whether the scheduler should notice sooner that a landing made linked work ready is not decided here, and nothing in this item builds it.

## What a reviewer can check

- The holder file carries `pulled_at`, rewritten at the start of each pull by the session holding the lease, through the existing whole-file replace, and no other process writes it.
- A test of the check in `yoyo reconcile`: a live session that stamped a pull 30 seconds ago, ready work, a chain piece closed seconds ago and the session started hours ago opens no stall.
- A test: the same with `pulled_at` 20 minutes old opens a stall dated from that pull.
- A test: with the lease not held, or a holder naming another session, or no `pulled_at`, the reading is the same as today.
- The scheduler's own check is unchanged.

The item's first point of done is met by the developer's diagnosis above. Its third point, recording which step the loop is in, is not needed, because the records showed the cause.

The scheduler-stall fix (yoyodyne-yrcv) built all of this. Besides the files named above, it also changed `internal/orchestrator/schedule.go` to start each pull by writing down its time, so a reviewer of later changes to how a pull begins should check that file too.
