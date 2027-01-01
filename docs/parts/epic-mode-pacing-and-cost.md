---
id: epic-mode-pacing-and-cost
kind: part
title: 'Epic mode: when a role''s pass starts, and what an epic costs'
supports:
    - design-document-upkeep
covers:
    - internal/epicwake/*.go
    - internal/epiccost/*.go
checked_at: 20d6ba39017af286c5b2eed6db84581b98886854
built: built
parent: epic-mode
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-25T07:38:03.300841Z
    reason: 'The epic mode part is at its 16,384-byte limit, so nothing can record new epic mode behaviour there (yoyodyne-q4ia1). This first half of the split moves the pacing of role passes and the cost of an epic into a child part. Its covers are file patterns inside the parent''s two folders, so the document-tree check finds no file covered twice and nothing outside the parent. The text is moved from the parent as it stands at main d1731869, with the pacing numbers and the send-back limit checked against internal/epicwake/epicwake.go. The parent''s revision is my next document: it drops the moved bullets, rules and traps, and adds the line linking down here.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-25T07:38:03.300841Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6973, for document-6973.1 under the automatic approval policy
---
Part of: overview > epic-mode

## What the part does

This part is two of the folders behind epic mode: what starts a role's pass while epic mode is on, and what each named epic has cost against its budget. It sits under [the epic mode part](epic-mode.md), which holds the record of named epics, the one decision on whether something may start, what is remembered of each naming, and what is done about each piece made to join one. It was split out of that part when the part reached its size limit. The rules it carries out are stated in [the epic mode design](../designs/epic-mode-design.md).

It is two folders:

- The pacing of role passes, `internal/epicwake`: while epic mode is on, a pass of the Lead Product Manager, the development manager or the architect is started by an event of an open epic that the role owes a step for, never by the clock. Three passes of the Lead Product Manager start outside those events while an epic is open: one delivering a critical report to her, one for a question the harness filed her about an intake message (`intakeQuestion` in `internal/readmodel/epicwake.go`), and one for an architect's design or ruling that landed naming build pieces, which she is woken to admit (`designlandingwake.go` in `internal/orchestrator`). One more starts for whichever role owns a parent document, hers or the architect's: the pass for a link to a child that has been missing for a day (`childlinkwake.go` in `internal/orchestrator`). `store.go` keeps the record of which events have woken which role, and when.
- The cost of an epic and its budget, `internal/epiccost`: what each naming has cost in provider reported cost, and whether its limit refuses its next new start. `Of` adds up one naming's runs and paid calls; `ReadFrom` and `ReadFromWakes` read the run records, the cost log and the wake record for it.

## Rules that must hold

1. While epic mode is on, the clock starts no role pass, the architect's pass over items labelled needs-design does not start, no program manager pass starts, and the review of unmet goals does not start. While an epic is open, an intake question waiting on the Lead Product Manager starts her pass.
2. A budget refuses only new starts: ready work, a run the operator named, and a rerun that was decided. A run already under way finishes its repairs, its review and its landing whatever the epic has spent, and a check of the whole epic that is owed is made past the limit.
3. Cost that cannot be priced is never counted as nothing and never counts toward a limit. It is said beside the figure. A run reserved for two namings is shared equally between them, and a pass woken for several is shared the same way.
4. Sending work back needs a reason of at most 1000 bytes (`MaxSendBackReasonBytes`), starts the count of passes again, and is refused whole where the role it would go back to has no conversation a pass could be taken in.

## What it connects to

- [The epic mode part](epic-mode.md), whose record of named epics and progress files these folders read and never write.
- The read model and status, which work out the events that wake roles and show each epic's cost.
- The scheduler, which starts the passes these events call for, and asks the epic's budget before a new start.
- The run records and the cost log, which price an epic's runs and paid calls.

## Where its code is

- `internal/epicwake/epicwake.go` holds the pacing numbers (`Gather`, `Again`, `Soon`), the event for a held document (`HeldDocumentEvent`) and the send-back limit; `store.go` reads and writes the wake record.
- `internal/epiccost/epiccost.go` prices a naming and decides whether its budget refuses a new start; `Dollars` writes a figure for people.

## How to test it

Run the project's Go tests for `internal/epicwake` and `internal/epiccost`. The records are plain files under a state root, so a test makes a state root of its own and writes the records it needs. A change to pacing needs a case where several events arrive inside ten minutes and cost one pass. A change to the budget needs a case where a run under way passes the limit and still finishes, and one where cost that cannot be priced is shown beside the figure and not counted.

## Known traps

- **Pacing numbers.** An event waits ten minutes so several cost one pass. A pass that did not settle it is followed by another after an hour. After two such passes it moves up to the Lead Product Manager, and after hers to status as a problem, where nothing more starts for it. An item named first for a role's pass wakes that role and goes from it straight to status, naming it. A member a held revision answers waits on the development manager. A pass that recorded a document moved its events forward, so it is not counted, and the next is due ten minutes after it ended. A role's next pass starts within a minute instead where two or more events wait on it, or one does and its last pass ended with more to do and did not fail, at most three times in a row and not after such a pass that carried nothing out; it takes every event waiting on the role and counts toward the two (`internal/orchestrator/quickstart.go`).
- **A member a role's conversation carries.** While a piece broken out of it, or an item it or an item it was broken out of depends on, is unfinished, it waits on nobody and wakes no role. Then one with pieces is the Lead Product Manager's to close; any other is its role's (`carriedByConversation` in `internal/readmodel/epicstate.go`).
- **A step answered with a command only the operator can run.** A role records it as a report addressed to no role, with `epic` naming the epic and `epic_command` holding the whole `yoyo epic add` or `yoyo epic remove`. Where the latest such report names a member, the read model (`epicaskedofoperator.go` in `internal/readmodel`) says the member waits on the operator, and the step wakes no role and is not put on status as a problem. It goes back to the role once the Lead Product Manager handles that report, the role files a newer one about the epic not naming the member, or the command's effect shows. A reply that only quotes a command is never read for this.
- **The events read a kept picture.** Inside the scheduler, the status picture the events are worked out from is kept between pulls and built again after five minutes, a report filed or handled, a run or pass that scheduler started ending, or a change to the named epics; one pull builds it at most once for the events and the check of the whole epic together (`internal/cli/keptstanding.go`). It carries the cost of no epic but an open one with a limit, and reads that cost through what it keeps of the cost log and of run prices, so a build reads only the lines added to the log since the last one (`OverEpicLimits` in `internal/readmodel/keptstanding.go`). Status, and the decision on a new start, still read the cost afresh.
- **A long event is cut, and says so.** A woken pass lists each event on one line of at most 2 KiB, and a report's message on its event at most 512 bytes. A line that is cut says it was cut and where the whole is kept (`eventSays` in `internal/orchestrator/epicwakes.go`, `reportSays` in `internal/readmodel/epicwake.go`).
- **The event for a held document** wakes its writer once and never comes back.
- **Skipped lines of the cost log** are said beside the figure where the epic has paid calls priced from that log, because nobody can say which call a skipped line belonged to.