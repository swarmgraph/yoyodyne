---
id: stopped-work-decisions
kind: part
title: 'The development manager''s list of stopped work and her decisions: what is listed, what she may decide, what it spends, and how the harness carries it out'
supports:
    - design-document-upkeep
covers:
    - internal/triage/*.go
checked_at: 7e749faaa6689139d7fcccb5e349e26b0fcb894d
built: built
parent: stopped-runs
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-23T13:46:36.516851Z
    reason: 'yoyodyne-a6qaz: the stopped-runs part is about 10 bytes under its size limit after slice 4c (yoyodyne-ifd.428.99.5.5), and slices 4b and 4c need room to describe their changes. This child takes rules 21 to 30 unchanged as its rules 1 to 10, with their code description, test advice and traps. It covers only the files directly in internal/triage, by a pattern more specific than the parent''s folder entry, so it stays inside what its parent covers and shares no file; the run state and orchestrator files stay with the parent, as the follow-ups split did. The parent''s own revision, replacing those rules with a pointer and linking down, follows once this lands.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-23T13:46:36.516851Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6763, for document-6763.1 under the automatic approval policy
---
Part of: overview > stopped-runs

## What the part does

When a run stops, the harness puts the stop on the development manager's list of stopped work, called the triage docket, delivers each entry into her own conversation, records what she decides about it against the item's limits on attempts, and carries a recorded repair, rerun or start out by itself.

This part was split out of [the stopped runs part](stopped-runs.md) on December 23, 2026, because that part had reached its size limit. Its rules 1 to 10 are that part's rules 21 to 30, with their wording unchanged.

## Rules that must hold

1. A triage docket entry is one of seven kinds: a stopped run, a run that died before it took its item, an attempt that never became a run, an item a developer or reviewer raised as unmeetable, an unfinished publication, an item the target branch is not ready for, and the Lead Product Manager's decision about a run still in flight.
2. The docket is kept per product. A stop of a run that has a run record, and every decision about that stop, the development manager's and the harness's alike, are kept on that run's record, and the list shows one entry for each such stop and kind. Every other entry is kept in two logs that are only ever added to: one line for each stop, and one line for each decision about a stop, joined by the stop's key when the list is read. Lines written to the logs before decisions moved onto run records are still read, and a role's decision there made after the harness's closure on the run's record is read over that closure. One key stands for one stop: a second line under the same key with no decision between them is the same stop written twice, and a stop recorded after the decision that settled the last one opens the key again. Where the development manager's last reading of the list stopped is kept in a third file, so her next pass carries on past it.
3. The development manager's decisions are a closed list of fourteen: repair, rerun, rescope, re-arm a dropped merge, wait, escalate, stop a run in flight, let a run in flight finish, retire a raised item whose owner amended it, clear the kept change of a run whose item is closed, start a ready item that has never had a run, close a start failure whose cause cleared, and the recovery tool's continue and finish a merge. A decision names the stopped run, or for a start the item, with her reason (at most 4 KiB), who recorded it and in which conversation. A decision about a stop of a run that has a run record is kept on that run's record, a start on the item's record, and every other decision on the decision log. One decision stands per stop, and a later one replaces it, except a wait recorded over a repair or rerun still to be carried out, which leaves that decision standing.
4. Each work item keeps one record of what triage has spent on it across all its runs: review rounds, repair grants, reruns and merge re-arms. A decision that spends one of them is checked against that record's limit while the item's lock for triage decisions is held, and one asking for more than is left is refused at once, naming what is left, before anything is recorded or acts on it. Where the decision is kept on the run's record, what it spends is taken from the item's record first, under the decision's identifier, and the decision is written on the run's record after it, both under that lock. Taking again under an identifier the item's record already names takes nothing, so a process that dies between the two writes is mended by recording the same decision again, which spends nothing more. Replacing a standing decision gives back what that decision had reserved and not used. Recording a decision is the development manager's; acting on it is the harness's.
5. The development manager may raise one of an item's limits herself five times, each with her reason, reported to the operator as it happens. After her five, the Lead Product Manager may grant up to five more, one at a time. No role raises an item's limit past ten in all. One item's record carries at most sixteen raises, the operator's included.
6. Each stopped run, and each raised item, is put in front of the development manager in her own conversation once. The delivery is claimed against the docket entry before it is made, so two processes delivering at once produce one delivery and one refusal. A delivery that failed is tried again, at most three times. The operator's pause on spending stops a delivery.
7. The harness carries out a recorded repair, rerun or start by itself, through the same checks a command typed by hand passes: the intake hold, the item's limits, the one rerun for each stop, the rules for what the stopped run kept, and developer capacity. A rerun is claimed against its stop before the fresh run starts, while the item's lock for triage decisions is held, so a decision replacing it and the claim never interleave, and the claim records what became of the stopped run's branch and worktree.
8. An approved change that something outside the work stopped on its way to the target branch is taken up again at the step it stopped at, with the approval it already had, and charges the item nothing. One run is taken up this way at most sixteen times; past that, it needs a rerun or a person.
9. The harness settles three kinds of entry by itself, each with its reason, written on the run's record where the entry is a stop of a run that has one, and on the decision log otherwise: a cancelled run that kept nothing, an attempt that never became a run once its item has been started again, and an older stopped run once a later run of the same item has started after it and had its change approved.
10. Every decision answering a stop of a run that has a run record passes one check before it is recorded, and only one: only the development manager decides; the decision names the stop it answers and the run's status and step, and is refused, saying the state moved, where those differ; and the list offers exactly the decisions that check accepts. No second check is added beside it.

Rules 1 to 8 and 10 are enforced in code with a refusal.

## What it connects to

- The pipeline, which writes the stop each entry is made from.
- The work session, which carries out recorded repairs, reruns and starts, and finishes an approved change's merge when it carries out recorded decisions.
- The development manager's conversation, which each entry is delivered into and where her decisions are recorded.
- The ownership registry, which resolves the role an escalation goes to.

The design this part carries out is [the stopped run decisions design](../designs/stopped-runs-decisions.md).

## Where its code is

What a docket entry is, its seven kinds and how the development manager is shown a part of the list at a time, is in the triage folder, `internal/triage`, which this part covers. The two logs, the item's record of what triage spent and decided, the raises of its limits, the rerun record, the delivery record and the record of an integration taken up again are files of the run state folder, `internal/runstate`; those files, and the orchestrator files below, are still covered by the stopped runs part. The one check on a decision about a stop is `stopdecision.go` there, and recording that decision on the run's record, recording the harness's own closures of a stop on the same record, and reading the decision that stands is `stopdecisionrecord.go`. Each carry-out sweep asks one `StopDecisionReading` there about every stopped run; the log and rerun records are read again only when their files change. The development manager's decisions on a stop of a run that has a run record reach that record through the item's triage record, `stopdecisionspend.go`, which spends and gives back on the item's record and writes the decision on the run's record under the item's triage lock, the lock the rerun claim also takes. Entries are built from run records beside the one listing function, in that folder's `docketentry.go`, `docketstops.go`, `docketpublications.go` and `docketdocuments.go`. A decision not yet ended is listed as being carried out (`CarryingOut`). An escalation to the Lead Product Manager holds its item until she answers, whatever the stopped run kept (`awaitsLead` in `internal/readmodel/holds.go`); her note, update, release from parking or grant on the item, applied in her conversation (`internal/chat/escalationanswer.go`), hands the stop back to the development manager through `EscalationAnswers.Return` in the orchestrator's `triage.go`, which closes the entry with the harness's closure that hands an escalation back, and the walk through the list puts every entry so closed ahead of the rest (`Entry.Critical` in `internal/triage/window.go`). Delivering entries, carrying decisions out, reruns, continuing a repair, and the three entries the harness settles itself are files of the orchestrator folder, `internal/orchestrator`.

`DocketStore.List` lists the docket: a stop, an unfinished publication or a stopped document run its run's record keeps is listed from it, one entry per stop and kind, a stop closed by that record's own decision before the log's, and other entries from their lines ([the stopped runs design](../designs/stopped-runs-design.md), step 2). `DocketStore.Close`, which every closure the harness makes goes through, writes the closure of such a stop onto the run's record and not to the decision log; closures of other entries, and a role's decision word sent through it, still go to the log. A role's decision in the older records made after the harness's closure on the run's record is read over it, because decisions written there before decisions moved onto run records are still read. The development manager's decision on the stop of a run that has a run record is kept on that record, and it also settles the run's other entries open when she made it, such as an unfinished publication (`closedByRoleDecision`).

## How to test it

Run the project's Go tests for `internal/triage`, and the run state and orchestrator tests for the files named above. A change to recording a decision needs a test that a grant larger than what is left is refused with nothing written, and that recording the same decision again after a crash between the two writes spends nothing more. A change to delivery needs a test that two processes delivering the same entry at once make one delivery.

## Known traps

- **Spending is not carrying out.** A decision spends the item's limits when it is recorded. A rerun replaced before it ran is given back by the replacing decision, not by editing the item's record by hand.
- **A closure on a run that is held moves its record on.** The harness's closure of a stop is a narrow update to the run's record, so a run that closes its own item's entries while it still holds its record takes the closure in afterwards (`runstate.WithStopDecisionsFrom`), or its next save is refused as stale.
- **A run of the harness's own can name itself as its item.** The weekly header landing is recorded under its own run identifier where a work item belongs, and the tracker holds no such item. The list offers it only `wait`, `escalate` and `retire` (`ownItemRefusal` and `retirableHeaderLanding` in `internal/runstate/stopdecision.go`, asked through `State.NamesItselfAsItem`). A `wait` or `escalate` is kept on the run's record in one write, with nothing saved on an item's record under the run's name (`recordDecisionBeside`, `refuseUnboundOwnItem`), and the conversation never looks the run up in the tracker or writes to it (`internal/chat/ownitemdecision.go`). A `retire` goes the document publication's way (`DocumentDecider.RetireDocument`) and is recorded by `runstate.HeaderLandingRetired`. A document publication is recorded the same way but answered by its own `retry` and `retire`. A decision that names such a run and no item at all is read as one naming the run as its item; a decision naming alone a run made for a work item is refused by itself, naming that item, and the rest of its block is still carried out (`namesRunAlone` and `takeRunAsItsOwnItem` in `internal/chat/ownitemdecision.go`). Refusing it at the reading of the reply refused the whole block, and failed the pass that carried it.
- **A key is not a stop.** One run's key can carry a second stop after a repair. Compare when the stop was recorded with when the last decision was made.
- **A run can stop before its first step.** A run that dies while its worktree is set up saves no step, and a decision's stop never names a blank one, so the entry lists it as stopped before its first step and its stop names `"step":"before-first-step"` (`runstate.StepBeforeFirst`). Build and compare a stop's step through `runstate.BoundStep`, never from the run's phase directly, or every decision on such a run, the harness's closures included, is refused.
