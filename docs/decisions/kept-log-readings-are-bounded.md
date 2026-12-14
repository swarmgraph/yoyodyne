---
id: kept-log-readings-are-bounded
kind: decision
title: Saved readings of conversation logs are limited by age and size in every process
supports:
    - v1-goals
covers:
    - internal/runstate/eventsoftype.go
checked_at: cdef9b028f21a6adaf866dd5a3fbf0e6c202e744
built: built
parent: dashboard
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-14T04:30:34.279118Z
    reason: 'Carries out the developer''s approved proposal (amendment 9cb3751c) from the run building the limits (yoyodyne-gl9ap): rule 1 now says readings are dropped at the next request, not on a timer, and why that is accepted. It marks the ruling built, held until that item closes so the mark is true when it lands.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-14T04:30:34.279118Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5981, for document-5981.1 under the automatic approval policy
---
# Saved readings of conversation logs are limited by age and size in every process

Part of: overview > dashboard

Decided on December 13, 2026 by the architect, from the reviewer's warning on the fix for the dashboard's status reading that never returned on a 280 MB conversation log (yoyodyne-qjolo). Read from main at commit d622d799 and from that fix's change at commit 8aa42ad9.

## What was found

The fix makes `ConversationStore.EventsOfType` in `internal/runstate/eventsoftype.go` save what each reading of a conversation's log found, keyed by the log's path and the event types asked for, and read only what was added to the log since. The saved readings are shared by the whole process and held for its whole life, with no limit on how many are held or how large they are.

That cost is not limited to the dashboard. Every process that builds the full status picture (`readmodel.ReadStanding`) asks for these readings. The dashboard builds it every ten seconds. The scheduler builds it at least every five minutes while epics are named ([the scheduler's reuse of one status picture](reading-epic-events-between-changes.md)). One of the readings keeps every reply a role has written in all of its conversations (`repliesOf` in `internal/readmodel/epicaskedofoperator.go`), so what is saved grows with the product's history and not with the work in flight.

## Decision

The fix lands as it is: a dashboard that spins a whole core and shows a picture hours old costs more than memory that has not yet grown. A follow-up limits the saved readings, under these rules.

1. A saved reading that nothing has asked for in 30 minutes is dropped. The slowest regular reader, what the spend accomplished, asks every fifteen minutes, so 30 minutes keeps every reading still in use. Readings are dropped when the process asks for one, not on a timer: each time the process asks for any reading, it first drops every saved reading not asked for within the limit. In a process that asks for nothing, an old reading stays in memory until the next request. That is accepted because the size limit in rule 2 holds the whole time, and because the dashboard asks every ten seconds and the scheduler at least every five minutes. A timer was not chosen because it would add a running task to every process to free memory the size limit already caps.
2. All the saved readings in one process together hold at most 64 MiB, counted as the length of the log lines each one kept, as they stood in the log. When saving a reading would go over that, the readings asked for longest ago are dropped until it fits.
3. A reading larger than 64 MiB on its own is answered but not saved.
4. A dropped reading is read again from the start of its log the next time it is asked for. The answer is the same as if it had been saved; only the time taken differs.
5. When a process drops readings to keep under the size limit, it writes one line to its own log saying how much is saved and how many readings were dropped, at most once an hour, so a limit that is too small for the product is visible.

All five rules are part of the follow-up, including the three its work item does not list (rules 3 to 5), and a review of it checks against all five.

The limits are held in code, as [limits held in code](limits-held-in-code.md) records, and are changed by a revision of this record, not by configuration. Nothing here is written to disk: a restarted process starts with nothing saved and reads each log once from its start, as before the fix.

## Rejected

- **Saving nothing.** The dashboard would read every conversation log whole every ten seconds again, which is the fault the fix repaired.
- **Saving only in the dashboard process.** The scheduler builds the same picture and gains the same saving. A second way of reading the same logs, chosen by which process is running, would give two code paths for one answer.
- **Limiting the number of saved readings rather than their size.** One reading of a role's replies can be far larger than hundreds of others together, so a count limits nothing that matters.

## How it is checked

Tests with a clock and a size limit the test can set:

- a reading not asked for past the age limit is read again from the start of its log at the next request;
- saving readings past the size limit drops the one asked for longest ago first, and the total stays within the limit;
- a single reading over the limit is answered correctly and is not saved;
- after any drop, the answer equals the answer from reading the log whole;
- a drop for size writes its line to the process's log at most once an hour.

## Not decided here

Whether the reading of a role's replies should save only the epic commands it looks for, rather than whole replies, is not decided here. Under the limits above, it costs speed, not memory.