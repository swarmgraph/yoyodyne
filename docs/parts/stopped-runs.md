---
id: stopped-runs
kind: part
title: 'Stopped runs: why a run stopped, the development manager''s list and decisions, waiting out dropped connections, the recovery tool, and follow-ups'
supports:
    - design-document-upkeep
covers:
    - internal/runrecover
    - internal/recovery
    - internal/followup
    - internal/triage
    - internal/runstate/stopclass.go
    - internal/runstate/stopcause.go
    - internal/runstate/runstop.go
    - internal/runstate/docket.go
    - internal/runstate/triage.go
    - internal/runstate/triagecarryout.go
    - internal/runstate/triagedecision.go
    - internal/runstate/triageoverride.go
    - internal/runstate/startdecision.go
    - internal/runstate/stopdecision.go
    - internal/runstate/stopdecisionrecord.go
    - internal/runstate/stopdecisionspend.go
    - internal/runstate/rerun.go
    - internal/runstate/escalation.go
    - internal/runstate/escalationended.go
    - internal/runstate/integrationresume.go
    - internal/chat/triagestart.go
    - internal/orchestrator/triage.go
    - internal/orchestrator/triagecaps.go
    - internal/orchestrator/carryout.go
    - internal/orchestrator/carryoutcause.go
    - internal/orchestrator/carryoutstart.go
    - internal/orchestrator/startitem.go
    - internal/orchestrator/rerun.go
    - internal/orchestrator/repaircontinue.go
    - internal/orchestrator/resumable.go
    - internal/orchestrator/stopcauses.go
    - internal/orchestrator/escalate.go
    - internal/orchestrator/docketnothingkept.go
    - internal/orchestrator/docketredispatch.go
    - internal/orchestrator/docketsupersededruns.go
    - internal/orchestrator/followups.go
    - internal/orchestrator/forgewait.go
checked_at: cc46e061d08fa0ad6cf528e1dca1891c8690e0db
parent: overview
status: active
revision: 9
changed:
    action: amended
    by: architect
    at: 2026-12-23T06:09:09.909608Z
    reason: 'Report fa89c386 from the reviewer, and my approved amendment: rule 23 listed eleven decisions, but main at 0212cfae already has twelve (cause-cleared, in internal/runstate/triagedecision.go, was missing), and the recovery tool''s decisions piece (yoyodyne-ifd.428.99.4.1.5) adds continue and finish-merge, making fourteen. Rule 23 also said every decision not on a run''s record is kept on the item''s record; internal/chat/triage.go keeps only a start there and closes the other decisions on the decision log, as rule 22 says. Rules 7 and 26 are shortened, with no change of meaning, to keep the part under its size limit; the part is split before its next addition.'
approved:
    policy: approvals.designs
    revision: 9
    by: harness
    at: 2026-12-23T06:09:09.909608Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6695, for document-6695.1 under the automatic approval policy
---
# Stopped runs: why a run stopped, the development manager's list and decisions, waiting out dropped connections, the recovery tool, and follow-ups

Part of: overview

## What the part does

A developer run can stop before its change lands. This part holds what the harness records about why, what it waits out instead of recording as a stop, how a stop reaches the development manager, what she may decide about it, and how the harness carries that decision out.

It does six things:

- Records, at the moment a run stops, the one reason that stopped it, from a closed list, so nobody has to work the reason out afterwards from what the record happens to hold.
- Tells a dropped connection, a missing network or a refusing gateway apart from a real answer about the work, and waits the first kind out with growing pauses instead of failing the run.
- Keeps the development manager's list of stopped work, called the triage docket, puts each entry in front of her in her own conversation, and records her decision about it against the item's limits on attempts.
- Carries out a recorded repair or rerun itself, on the same pass that chooses other work, so nobody has to type a command for it.
- Carries out the development manager's recovery requests on one run through the recovery tool, which has a part of its own, the recovery tool part, filed beside this one.
- Keeps the record of each wait one role leaves for another, called a follow-up: who waits, who has to act, the one check whose passing ends it, and its two deadlines.

## Rules that must hold

1. The reason a run stopped is written where the run is stopped, and by nothing that reads the record afterwards. A record written before the reason existed reads as unknown. Its reason is never guessed from the failing checks, refused paths or review findings it carries, because a run that is still repairing carries all of those.
2. The reasons are a closed list, and a reason not on it is refused when the record is saved. A reason written by a newer build is shown as unknown, with the value the record holds.
3. A change handed to the merge queue that has neither landed nor come back has not stopped, and records no reason. The reviewer's session running out of time has a reason of its own, apart from the developer's, because the reviewer's time is outside the work.
4. Only a closed list of transport failures is waited out instead of failing the run: a connection reset or closed, a network or name lookup that is not there, a connection refused or timed out before anything read the request, and a gateway refusing in words. Anything else keeps the behaviour it already had.
5. A refused credential is never waited out, whatever the connection said after it. Asking again earns the same refusal until somebody loads the key or logs in.
6. The pauses between attempts run 1, 1, 2, 3, 5, 8 seconds and so on, and never exceed thirty minutes. One step's whole wait ends after two hours. None of this is configurable: how long a connection takes to come back is the same for every project.
7. Rules 7 to 17 moved to the recovery tool part on December 21, 2026, as its rules 1 to 11, with their wording unchanged. Their numbers stay here so later rules keep theirs.
18. A follow-up names who waits and who owns it. The operator owns one only for a reason on his closed list, and never one that he or his assistant recorded. It is about at least one record, has one check from a closed list, and has two deadlines: back to its owner, then later to the owner's manager.
19. A follow-up ends only when its check passes, or when its owner, whoever waits, or the operator closes it with a reason. Being read or acknowledged ends nothing.
20. A check that could not be run has not passed. A follow-up's latest result is written only when it changes, so it says when the current answer began.
21. A triage docket entry is one of seven kinds: a stopped run, a run that died before it took its item, an attempt that never became a run, an item a developer or reviewer raised as unmeetable, an unfinished publication, an item the target branch is not ready for, and the Lead Product Manager's decision about a run still in flight.
22. The docket is kept per product. A stop of a run that has a run record, and every decision about that stop, the development manager's and the harness's alike, are kept on that run's record, and the list shows one entry for each such stop and kind. Every other entry is kept in two logs that are only ever added to: one line for each stop, and one line for each decision about a stop, joined by the stop's key when the list is read. Lines written to the logs before decisions moved onto run records are still read, and a role's decision there made after the harness's closure on the run's record is read over that closure. One key stands for one stop: a second line under the same key with no decision between them is the same stop written twice, and a stop recorded after the decision that settled the last one opens the key again. Where the development manager's last reading of the list stopped is kept in a third file, so her next pass carries on past it.
23. The development manager's decisions are a closed list of fourteen: repair, rerun, rescope, re-arm a dropped merge, wait, escalate, stop a run in flight, let a run in flight finish, retire a raised item whose owner amended it, clear the kept change of a run whose item is closed, start a ready item that has never had a run, close a start failure whose cause cleared, and the recovery tool's continue and finish a merge. A decision names the stopped run, or for a start the item, with her reason (at most 4 KiB), who recorded it and in which conversation. A decision about a stop of a run that has a run record is kept on that run's record, a start on the item's record, and every other decision on the decision log. One decision stands per stop, and a later one replaces it, except a wait recorded over a repair or rerun still to be carried out, which leaves that decision standing.
24. Each work item keeps one record of what triage has spent on it across all its runs: review rounds, repair grants, reruns and merge re-arms. A decision that spends one of them is checked against that record's limit, and refused by it, before it is recorded and before anything acts on it. Where the decision is kept on the run's record, the decision and what it spends are written while the item's lock for triage decisions is held, the run's record first and the item's record after it, and a refusal by either keeps neither. A process that dies between the two writes leaves the decision recorded with nothing spent for it, and recording it again spends it. Replacing a standing decision gives back what that decision had reserved and not used. Recording a decision is the development manager's; acting on it is the harness's.
25. The development manager may raise one of an item's limits herself five times, each with her reason, reported to the operator as it happens. After her five, the Lead Product Manager may grant up to five more, one at a time. No role raises an item's limit past ten in all. One item's record carries at most sixteen raises, the operator's included.
26. Each stopped run, and each raised item, is put in front of the development manager in her own conversation once. The delivery is claimed against the docket entry before it is made, so two processes delivering at once produce one delivery and one refusal. A delivery that failed is tried again, at most three times. The operator's pause on spending stops a delivery.
27. The harness carries out a recorded repair, rerun or start by itself, through the same checks a command typed by hand passes: the intake hold, the item's limits, the one rerun for each stop, the rules for what the stopped run kept, and developer capacity. A rerun is claimed against its stop before the fresh run starts, while the item's lock for triage decisions is held, so a decision replacing it and the claim never interleave, and the claim records what became of the stopped run's branch and worktree.
28. An approved change that something outside the work stopped on its way to the target branch is taken up again at the step it stopped at, with the approval it already had, and charges the item nothing. One run is taken up this way at most sixteen times; past that, it needs a rerun or a person.
29. The harness settles three kinds of entry by itself, each with its reason, written on the run's record where the entry is a stop of a run that has one, and on the decision log otherwise: a cancelled run that kept nothing, an attempt that never became a run once its item has been started again, and an older stopped run once a later run of the same item has started after it and had its change approved.
30. Every decision answering a stop of a run that has a run record passes one check before it is recorded, and only one: only the development manager decides; the decision names the stop it answers and the run's status and step, and is refused, saying the state moved, where those differ; and the list offers exactly the decisions that check accepts. No second check is added beside it.

Rules 1, 2, 18, 19, 21 to 28 and 30 are enforced in code with a refusal. Rules 4 to 6 are enforced by the closed lists of phrases in the recovery folder, and rule 3 by how the stop reason is read back.

## What it connects to

- The pipeline, which writes the stop reason.
- The work session, which carries out recorded repairs and reruns, and which finishes an approved change's merge when it carries out recorded decisions.
- The development manager's conversation, which each docket entry is delivered into and where her decisions are recorded.
- The ownership registry, which resolves a follow-up's owner and the role an escalation goes to.
- Git, the forge, the tracker's command and the provider programs, whose printed failures the transport rules read.

These designs and guides sit under this description:

- [Stopped runs](../designs/stopped-runs-design.md): why a run stops, what is waited out and what counts as an answer, every step from the stop to the run going on, and what each step may never do.
- [Follow-ups](../designs/follow-ups.md): every wait has an owner, a check the harness runs, and two deadlines.
- [Fewer lifecycle states](../designs/fewer-lifecycle-states.md): one record for every wait and hold, one meaning for each recovery decision, and one writer for each store.
- [Deciding what becomes of stopped work](../guides/conversation/deciding-stopped-work.md): how the development manager decides on a run that stopped.
- [The triage docket](../guides/conversation/the-triage-docket.md): the list of stopped work waiting for a decision.
- [Causes outside the work, and refused decisions](../guides/run-stops/causes-and-refusals.md): stops whose cause was outside the work, and decisions the harness refused to carry out.
- The recovery tool part: the development manager's requests on one run.

## Where its code is

The recovery tool's two files in the run recovery folder, `internal/runrecover`, are described in the recovery tool part. Waiting out dropped connections is in the recovery folder, `internal/recovery`, and the forge's own wait is one file of the orchestrator folder. The follow-up record is in the follow-up folder, `internal/followup`, and the runner that checks open follow-ups is one file of the orchestrator folder.

What a docket entry is, its seven kinds and how the development manager is shown a part of the list at a time, is in the triage folder, `internal/triage`. The two logs, the item's record of what triage spent and decided, the raises of its limits, the rerun record, the delivery record and the record of an integration taken up again are files of the run state folder, `internal/runstate`, named in the code list. The one check on a decision about a stop is `stopdecision.go` there, and recording that decision on the run's record, recording the harness's own closures of a stop on the same record, and reading the decision that stands is `stopdecisionrecord.go`. Each carry-out sweep asks one `StopDecisionReading` there about every stopped run; the log and re-run records are re-read only when their files change. The development manager's decisions on a stop of a run that has a run record reach that record through the item's triage record, `stopdecisionspend.go`, under the item's triage lock, which the re-run claim also takes. A repair or rerun spends first, naming its decision; recorded again after a crash, it spends nothing. Entries are built from run records beside the one listing function, in that folder's `docketentry.go`, `docketstops.go`, `docketpublications.go` and `docketdocuments.go`. Delivering them, carrying decisions out, reruns, continuing a repair, and the three entries the harness settles itself are files of the orchestrator folder, `internal/orchestrator`.

This description covers, but does not yet describe:

- what caused a stop, as `stopcause.go` and `stopcauses.go` decide it, and how the three causes and the hold on new work read it;
- runs parked to be run again later;
- noticing a run that has stalled, continuing after one, and waiting for a continuation;
- run inspection;
- the closed list of follow-up checks.

A developer changing any of those reads the code first, and adds what it does here in the same change.

`DocketStore.List` lists the docket: a stop, an unfinished publication or a stopped document run its run's record keeps is listed from it, one entry per stop and kind, a stop closed by that record's own decision before the log's, and other entries from their lines ([the stopped runs design](../designs/stopped-runs-design.md), step 2). `DocketStore.Close`, which every closure the harness makes goes through, writes the closure of such a stop onto the run's record and not to the decision log; closures of other entries, and a role's decision word sent through it, still go to the log. A role's decision in the older records made after the harness's closure on the run's record is read over it, because decisions written there before decisions moved onto run records are still read. The development manager's decision on the stop of a run that has a run record is kept on that record, and it also settles the run's other entries open when she made it, such as an unfinished publication (`closedByRoleDecision`). A document run's retry or retirement is kept on its record with the date of the publication it answers (`DocumentDecision.PublicationAt`), and settles every entry of the run dated no later, whatever its kind or key, the escalation its stop makes included, and none dated after (`State.DocumentDecisionSettles`, `closedByDocumentDecision`); one recorded before the date was kept is bound to the run's last stop before it was made. The run index names a run for its marked stops only while one of them is not settled for good (`State.keepsUnsettledListedStop`, `stopSettledForGood`): settled by the harness, by a document decision, or by her decision on a stop the run has stopped again after. A wait never settles for good.

## How to test it

Run the project's Go tests for the recovery, follow-up and triage folders, and the run state and orchestrator tests whose files this part names. A change to the transport phrases needs a test that a refused credential, followed by a closed connection, is still not waited out. A change to recording a decision needs a test that the decision and the spend it makes are written together and refused together. A change to delivery needs a test that two processes delivering the same entry at once make one delivery.

## Known traps

- **Never add a bare timeout, a bare status number or a bare denial to the transport phrases.** A check that timed out and a provider that answered with an error are answers about the work, and a protected branch refusing a push is the forge applying a rule. A bare number also turns up in commit identifiers and byte counts.
- **Read the credential refusal first.** SSH follows a refused key with a closed connection, and reading the second line alone would wait two hours on a key nobody is going to load.
- **Unreachable is narrower than recoverable.** Only a connection that was never opened means nothing was asked of the remote. A connection that reset part way may have delivered the request before the reply was lost.
- **Spending is not carrying out.** A decision spends the item's limits when it is recorded. A rerun replaced before it ran is given back by the replacing decision, not by editing the item's record by hand.
- **A closure on a run that is held moves its record on.** The harness's closure of a stop is a narrow update to the run's record, so a run that closes its own item's entries while it still holds its record takes the closure in afterwards (`runstate.WithStopDecisionsFrom`), or its next save is refused as stale.
- **A run settled for good is not on the list at all.** It leaves the run index, so the listing no longer reads it unless a docket line names it. Her decision on a run's latest stop keeps the run named, because the harness finds the repair, re-run, re-arm or merge it has to carry out by walking the list; counting such a decision as settled for good would leave it never carried out.
- **A key is not a stop.** One run's key can carry a second stop after a repair. Compare when the stop was recorded with when the last decision was made.
