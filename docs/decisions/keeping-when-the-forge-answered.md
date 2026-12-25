---
id: keeping-when-the-forge-answered
kind: decision
title: Keeping when the forge answered a run's wait, and saying when a pull could not read the merge queue
covers:
    - internal/runstate/state.go
    - internal/runstate/watch.go
checked_at: 7738c511cf1b9758b2eb856d9c9d530a10217e45
built: proposed
parent: checks-on-the-forge
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-25T04:59:57.808965Z
    reason: 'Rules on the two developer reports from the investigation of the November 23 wait (yoyodyne-ifd.428.208): when GitHub''s decision was first read is lost once a run''s wait ends, and a pull''s failed merge queue reading is recorded nowhere.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-25T04:59:57.808965Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6938, for document-6938.1 under the automatic approval policy
---
# Keeping when the forge answered a run's wait, and saying when a pull could not read the merge queue

Part of: overview > checks > checks-on-the-forge

Two facts were missing when the investigation into why a priority 0 run waited behind priority 1 re-runs on November 23 (yoyodyne-ifd.428.208) had to work out what happened. Both had to be guessed from the order runs started in. This record decides how each one is kept, so the next investigation can read them rather than guess.

## What was missing

1. **When GitHub's decision was first read.** While a run waits for the forge's required checks, its record holds the wait (`CIWait` in `internal/runstate/state.go`). The first time a scheduler pull finds the checks decided, it writes `CIWait.Decided`, with the time it read the decision. When the run is continued and the wait ends, the whole wait is removed and only `CIWaitEnd` is kept. `CIWaitEnd` records when the wait ended, but not when GitHub's decision was first read. So how long a decided run waited for a free developer slot cannot be read back afterwards.
2. **That a pull could not read the merge queue.** When a scheduler pull fails to read the merge queue, nothing is written anywhere. A pull that leaves the session's account of itself unchanged writes nothing to the watch log, so a failed reading looks the same as a reading that found nothing.

## Decision

1. **The end of a wait keeps when the decision was first read.** `CIWaitEnd` gains two fields: `pushed_at`, copied from the wait's `PushedAt`, and `decided_at`, copied from `CIWait.Decided.At` where the wait had one. The harness writes both in the same update that ends the wait, and never changes them after that. `decided_at` is left out where the wait ended without a decision read by a pull, such as a wait the run itself ended when it was continued. Nothing else about the ended wait changes, and `CountsFor` ignores both fields.
2. **A failed merge queue reading is written to the watch log.** When a scheduler pull cannot read the merge queue, it records one transition in the watch log the session already keeps (`WatchStore.Record` in `internal/runstate/watch.go`), whatever else the pull did. Its reason names the target branch and the error, bounded like every other recorded failure. Failures in a row are written once: the first failure is recorded, and the following ones are not. The next reading that succeeds records one more transition saying the queue was read again, and how long it could not be read. The session remembers which queues are failing only in memory. After a restart, the first failure is recorded again, which is correct, because it is the first that session saw.

A surface that shows the ended wait, such as `yoyo run show` or the dashboard's run page, may add one clause: "GitHub decided at 14:02 PST; the run was continued at 14:40 PST". Times are shown in the operator's local time with the zone named. That clause is optional and is not a reason to hold the build.

## Alternatives rejected

- **Keep every ended wait on the run record.** A run that waits several times, after a conflict or a repair, would carry a list that grows with its attempts. The investigation needed only the last wait, and `CIWait.Follows` already says what ended the one before it. The run record stays bounded by keeping only the last wait.
- **A new store for failed queue readings.** The watch log already exists, is append-only, and is what anyone diagnosing a pull reads first. A second store would split one account of what a session did into two places.
- **A line in the watch log for every pull.** That records many lines that say nothing during a long outage, and the watch log is deliberately quiet when nothing changes. Writing the first failure and the recovery says the same thing in two lines.
- **Filing a report when the queue cannot be read.** A reading that fails once is usually the network, and the operator's rule is that a flaky network is waited out. If failures go on long enough to matter, the merge queue's own wait for GitHub (`MergeQueueGitHubWait`) already tells the development manager.

## What decided it

The records already exist: the run record, which every surface reads for a run, and the watch log, which every investigation of a pull reads. This decision adds two time fields to one and two kinds of line to the other. It needs no new store, no new waiting record, and no invariant. Nothing in it is a safety boundary, and it is not a limit of the current build that a person has to work around.

## Build

One work item, well under the 300-line lower end of the usual size, so it should be combined with a neighbouring change to the same code where one is ready:

- the two fields on `CIWaitEnd`, written where the wait ends, with a test that a decided wait, once continued and ended, still reads its decision time;
- the watch log transition for a failed reading and for the first reading that succeeds after it, with a test that three failures in a row write one line and the recovery writes one more.

A reviewer can check the build against this record alone. The ended wait keeps both times, a failed reading is in the watch log, and nothing else changes.
