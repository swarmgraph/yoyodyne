---
id: kept-run-records-are-bounded-by-work-in-flight
kind: decision
title: What the dashboard keeps of run records and logs is limited by the runs still in progress, not by age or size
supports:
    - v1-goals
covers:
    - internal/runstate/keptreading.go
checked_at: 7f675f8492b6ddd2caa71da7a734f01adcbb308e
built: proposed
parent: dashboard
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-14T06:00:54.041201Z
    reason: 'Settles the reviewer''s question on the dashboard rebuild fix (yoyodyne-y5ses): whether the conversation log limits should also cover kept run records and logs. They should not; what is kept is limited by the runs still in progress instead, and a follow-up builds it.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-14T06:00:54.041201Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5994, for document-5994.1 under the automatic approval policy
---
# What the dashboard keeps of run records and logs is limited by the runs still in progress, not by age or size

Part of: overview > dashboard

Decided on December 13, 2026 by the architect, from the reviewer's note on the fix that makes rebuilding the dashboard's status picture cheap (yoyodyne-y5ses). Read from main at commit 7f675f84 and from that fix's change at commit a1310b7c.

## What was found

The fix keeps, between the dashboard's builds of the status picture, every run record it decoded (`RecordMemo` in `internal/runstate/keptreading.go`), the price of every run of every named epic, and the decoded sweep log and cost log (`KeptReadings` in `internal/readmodel/keptstanding.go`). Each is kept while its file is unchanged, and nothing else limits it. The reviewer puts it at about 450 to 600 MB on the operator's machine, and it grows with every run the product has had, not with the work in progress.

The ruling that limits saved readings of conversation logs ([kept-log-readings-are-bounded](kept-log-readings-are-bounded.md)) covers only conversation logs, so it says nothing about these.

## Decision

The fix lands as it is: a dashboard that keeps a core busy all day and shows a picture minutes old costs more than memory that grows slowly. A follow-up limits what is kept, under these rules.

1. The age and size limits of the conversation log ruling do not apply here. Every build of the status picture reads every run record, so a record is never unused for 30 minutes and an age limit drops nothing. A size limit below what one build reads drops records that the same build then decodes again, so every build would decode nearly everything, which is the fault the fix repaired.
2. What is kept whole is limited by the runs the picture still needs whole, as the Slack reader's kept records already are (`KeptRecords.SetAside` in the same file). A run that has ended, whose record nothing writes again, is kept as its file's stamp and only the parts of it the status picture shows: its price and the fields the picture's lists read. It is decoded again only if its file changes.
3. The sweep log and the cost log are kept as what the status picture reads from them, not as every decoded line. Where the picture sums entries, the sum is kept and only new lines are added to it. Where the picture needs every entry of a log, the follow-up says so in its change and in a note on its work item, and that log is kept whole.
4. The answer is unchanged: any build through what is kept gives the same picture as a build that reads every file from the start.
5. Once an hour at most, the dashboard writes one line to its own log saying how many run records are kept whole and how many as stamps only, so growth that comes back is visible.

The follow-up also covers every other process that keeps these readings for its whole life, under the same rules.

## Rejected

- **Applying the conversation log limits.** For the reason in rule 1: they would drop nothing, or make every build slow again.
- **Limiting the number of kept records.** The same problem as a size limit: every record is read on every build.
- **Keeping nothing.** The dashboard would decode eight thousand run records every ten seconds again.

## How it is checked

- With many ended runs and a few in progress, the number of records kept whole stays at about the runs in progress, and ended runs are kept as stamps.
- A build through what is kept equals a build that reads every file from the start, including after an ended run's file changes.
- A test over a cost log and a sweep log grown by appending gives the same totals as reading them whole.
- The line in rule 5 is written at most once an hour.
