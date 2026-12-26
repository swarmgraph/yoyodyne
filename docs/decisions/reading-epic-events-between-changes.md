---
id: reading-epic-events-between-changes
kind: decision
title: The scheduler reuses one status picture for epic events until something it reads changes
supports:
    - v1-goals
built: built
parent: epic-mode-design
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-26T09:13:36.793639Z
    reason: The code this decision describes has landed (the fix to the idle scheduler's CPU use, yoyodyne-wqzv), so it is marked built and the section names where the code and tests are. The previous revision (document-7246.1) was refused for listing code outside its parent's covered code; this one lists none.
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-26T09:13:36.793639Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7247, for document-7247.1 under the automatic approval policy
---
# The scheduler reuses one status picture for epic events until something it reads changes

Part of: overview > epic-mode > epic-mode-design

Decided on December 11, 2026 by the architect, for the fix to the idle scheduler's CPU use (yoyodyne-wqzv), from the developer's report on its first run. Read from main at commit a0aa0d33.

## What was wrong

While epic mode is on, the scheduler asks at every pull which role's pass the named epics' events start (`epicWakes.Owed` in `internal/cli/epicwake.go`). To answer, it rebuilds the whole status picture (`readmodel.ReadStanding`), which reads every run record, about 1,700 of them, and decodes their JSON. The first run for this item made the other per-pull question, whether a check of the whole epic is owed, cheap (`readmodel.EpicCheckMayBeOwed`). The epic events still rebuild the picture at every pull, so an idle scheduler keeps a large share of a core busy.

## Decision

The epic events keep the last status picture they built and reuse it at later pulls. They build it again at the first pull after any of these:

1. Five minutes have passed since it was built.
2. The unhandled reports have changed: a report was filed, or one was handled. The reports and their handlings are already read at every pull, and they are cheap, so the comparison costs nothing more.
3. A pass or a developer run this scheduler started has ended since the picture was built.
4. The record of the epics the operator named has changed: an epic named, ended, or a member added or taken out. That record is already read at every pull.

The picture is kept in the scheduler's memory and nowhere else. A restart starts with none, so its first pull builds one. Everything else `epicWakes.Owed` does at a pull stays as it is: the epic record, the epics' progress and the reports are read afresh, and the events are worked out from them and the kept picture.

One pull never builds the picture twice. Where the check of the whole epic must build it at the same pull, it uses the picture the epic events built at that pull, or the other way round.

## Why five minutes

Events are gathered for ten minutes before a pass starts, so several cost one pass. A picture up to five minutes old therefore leaves the start of a pass unchanged in most cases, and delays it by at most five minutes in the rest. At most one full rebuild every five minutes keeps an idle scheduler's cost to a small part of a core. A critical report reaches its role without waiting, because a new report rebuilds the picture at the next pull.

## What a person sees

Status, the dashboard and Slack build their own pictures and are not changed by this. The one thing the kept picture feeds that a person reads is the question filed to the operator about a document kept waiting for the epics, which may be filed up to five minutes later than now.

## Rejected

- **A narrower reading of the epics' waits**, as was done for the check of the whole epic. The steps each epic waits on come from nearly every record the picture reads: runs, the tracker, the merge queues, reports, follow-ups, proposals and document runs. A second copy of that reasoning would drift from what status shows, and the design for when each role runs requires that what wakes a role is what status names.
- **Rebuilding only when a fingerprint of every source changes.** Nothing in the harness gives one counter for all those sources. One source left out of the fingerprint would leave events stale with nothing to show it.
- **Building the picture only on a timer**, with no rebuild for a new report or an ended pass. A critical report waiting on the development manager or the architect would wait up to the full interval.

## How it is checked

Built, and checked on main at commit edc208c6. The kept picture is in `internal/cli/keptstanding.go`, the epic events use it from `internal/cli/epicwake.go`, and the tests are in `internal/cli/keptstanding_test.go`.

The build is injected, as the epic check's test already does (`internal/cli/epiccheck.go`), and the tests count the builds:

- ten pulls with nothing changed and the clock moved less than five minutes build the picture once;
- a report filed or handled between two pulls builds it again at the second;
- a pass ended between two pulls builds it again;
- an epic named or ended between two pulls builds it again;
- the clock moved past five minutes builds it again;
- a new scheduler builds it at its first pull;
- one pull builds it once for the epic events and the check of the whole epic together.

The idle measurement the item asks for, the scheduler's CPU over at least ten minutes with about 1,700 run records, is not a step for the operator. The scheduler can record its own CPU time, which the process can read for itself, and the harness can show it. Asking the operator to take it would break the standing goal that development runs nearly autonomously.

## Not decided here

Whether the idle dashboard and Slack rebuild the same picture on their own timers was not measured. If they do, the same reuse applies, but that is decided once it is measured.
