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
checked_at: 6abab9033b69eb6e9cb79d2024f5cc01b510ad89
parent: overview
status: active
revision: 6
changed:
    action: amended
    by: architect
    at: 2026-12-19T07:42:41.498987Z
    reason: 'yoyodyne-ifd.428.165 landed the development manager''s start decision, so rule 23 now lists eleven decisions and rule 27 says the harness carries out a recorded start. This replaces document-6405.1, which was refused at 16619 bytes: five rules are reworded shorter with the same meaning so the part fits its 16384-byte limit. The code list adds startdecision.go, startitem.go and internal/chat/triagestart.go, which the reviewer of 428.165 named.'
approved:
    policy: approvals.designs
    revision: 6
    by: harness
    at: 2026-12-19T07:42:41.498987Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6408, for document-6408.1 under the automatic approval policy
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
- Carries out the development manager's recovery requests on one run: continue it, finish the merge of its approved change, make it wait for the work its item depends on, or record a hold naming who acts next.
- Keeps the record of each wait one role leaves for another, called a follow-up: who waits, who has to act, the one check whose passing ends it, and its two deadlines.

## Rules that must hold

1. The reason a run stopped is written where the run is stopped, and by nothing that reads the record afterwards. A record written before the reason existed reads as unknown. Its reason is never guessed from the failing checks, refused paths or review findings it carries, because a run that is still repairing carries all of those.
2. The reasons are a closed list, and a reason not on it is refused when the record is saved. A reason written by a newer build is shown as unknown, with the value the record holds.
3. A change handed to the merge queue that has neither landed nor come back has not stopped, and records no reason. The reviewer's session running out of time has a reason of its own, apart from the developer's, because the reviewer's time is outside the work.
4. Only a closed list of transport failures is waited out instead of failing the run: a connection reset or closed, a network or name lookup that is not there, a connection refused or timed out before anything read the request, and a gateway refusing in words. Anything else keeps the behaviour it already had.
5. A refused credential is never waited out, whatever the connection said after it. Asking again earns the same refusal until somebody loads the key or logs in.
6. The pauses between attempts run 1, 1, 2, 3, 5, 8 seconds and so on, and never exceed thirty minutes. One step's whole wait ends after two hours. None of this is configurable: how long a connection takes to come back is the same for every project.
7. Only the development manager may use the recovery tool. Every other role is refused for having no grant.
8. A request names the run, the health observation the decision rests on, the status and phase the caller expects, optionally the stop it answers, one action and a reason. Each text it carries is at most 600 bytes. A wait carries what it waits on, and only a wait does. A hold carries its owner, next action and when it is looked at again, and only a hold does.
9. Every check is made as the harness acts, against the run's record read while the harness alone holds the run: what the caller expected, the observation's age (asked before taking the run and again just before acting), whether the item still waits on unfinished work, and whether another process holds the run.
10. A run another process holds is never acted on, so a live worker, or one whose state is uncertain, refuses every action.
11. A request is recorded on the run in the same write as its effect, then read back. Applied means written and read back, not that the run recovered. Unknown means the write could not be read back, and the next request on that run settles it before doing anything else.
12. A request whose identifier has been used before is answered from the record without acting again. A used identifier with other content is refused.
13. The recovery tool refuses repair, running again, giving the item back, and asking the Lead Product Manager as not yet built, each refusal naming the work that builds it. Repair and running again are carried out instead from a decision on the triage docket (rule 27).
14. Continuing is for a run still in flight that the pipeline can take up from its record. It is refused while the item still waits on unfinished work, because a continued run would only stop again. The work session's next pull takes it up.
15. A wait is only on the run's item's dependencies closing. A wait on anything else has nothing that would look at it again, so it is refused and recorded as a hold instead. A wait is refused on a run that lands a document, a run that brings an outside file in, and a run whose integration has begun or finished. A wait keeps the run's phase, branch, worktree and session, and gives back its developer slot until that work closes.
16. A hold's owner is one of the managing roles.
17. Releasing what a run holds is refused, in flight or ended: an ended run holds no developer slot and no files, since both are counted only from runs in flight, so saying it applied would claim a change nobody made.
18. A follow-up names who waits and who owns it. The operator owns one only for a reason on his closed list, and never one that he or his assistant recorded. It is about at least one record, has one check from a closed list, and has two deadlines: back to its owner, then later to the owner's manager.
19. A follow-up ends only when its check passes, or when its owner, whoever waits, or the operator closes it with a reason. Being read or acknowledged ends nothing.
20. A check that could not be run has not passed. A follow-up's latest result is written only when it changes, so it says when the current answer began.
21. A triage docket entry is one of seven kinds: a stopped run, a run that died before it took its item, an attempt that never became a run, an item a developer or reviewer raised as unmeetable, an unfinished publication, an item the target branch is not ready for, and the Lead Product Manager's decision about a run still in flight.
22. The docket is kept per product as two logs that are only ever added to: one line for each stop, and one line for each decision about a stop, joined by the stop's key when the list is read. One key stands for one stop: a second line under the same key with no decision between them is the same stop written twice, and a stop recorded after the decision that settled the last one opens the key again. Where the development manager's last reading of the list stopped is kept in a third file, so her next pass carries on past it.
23. The development manager's decisions are a closed list of eleven: repair, rerun, rescope, re-arm a dropped merge, wait, escalate, stop a run in flight, let a run in flight finish, retire a raised item whose owner amended it, clear the kept change of a run whose item is closed, and start a ready item that has never had a run. A decision names the stopped run, or for a start the item, with her reason (at most 4 KiB), who recorded it and in which conversation. A start is kept on the item's record instead. One decision stands per stopped run, and a later one replaces it, except a wait recorded over a repair or rerun still to be carried out, which leaves that decision standing.
24. Each work item keeps one record of what triage has spent on it across all its runs: review rounds, repair grants, reruns and merge re-arms. A decision that spends one of them is written to that record, with the decision itself, before anything acts on it, and is refused by the limit it finds. Recording a decision is the development manager's; acting on it is the harness's.
25. The development manager may raise one of an item's limits herself five times, each with her reason, reported to the operator as it happens. After her five, the Lead Product Manager may grant up to five more, one at a time. No role raises an item's limit past ten in all. One item's record carries at most sixteen raises, the operator's included.
26. Each stopped run, and each raised item, is put in front of the development manager in her own conversation once. The delivery is claimed against the docket entry before it is made, so two processes delivering at once produce one delivery and one refusal. A delivery that failed is tried again, at most three times. A delivery is a call to the AI provider, so the operator's pause on spending stops it.
27. The harness carries out a recorded repair, rerun or start by itself, through the same checks a command typed by hand passes: the intake hold, the item's limits, the one rerun for each stop, the rules for what the stopped run kept, and developer capacity. A rerun is claimed against its stop before the fresh run starts, and records what became of the stopped run's branch and worktree.
28. An approved change that something outside the work stopped on its way to the target branch is taken up again at the step it stopped at, with the approval it already had, and charges the item nothing. One run is taken up this way at most sixteen times; past that, it needs a rerun or a person.
29. The harness settles three kinds of entry by itself, each with the reason written on the decision log: a cancelled run that kept nothing, an attempt that never became a run once its item has been started again, and an older stopped run once a later run of the same item has started after it and had its change approved.

Rules 1, 2, 7 to 19 and 21 to 28 are enforced in code with a refusal. Rules 4 to 6 are enforced by the closed lists of phrases in the recovery folder, and rule 3 by how the stop reason is read back.

## What it connects to

- The pipeline, which writes the stop reason, and which says whether a run can be continued, whether its integration can be finished, and whether it may wait.
- The work session, whose next pull continues a run, which carries out recorded repairs and reruns, and which finishes an approved change's merge when it carries out recorded decisions.
- The development manager's conversation, which each docket entry is delivered into and where her decisions are recorded.
- The tracker, read as the harness acts, for what the run's item still waits on.
- Health observations, which every recovery request names, and run inspection, whose expected states are named in each answer as the way to check the effect.
- The ownership registry, which says who acts next, and which resolves a follow-up's owner and the role an escalation goes to.
- Git, the forge, the tracker's command and the provider programs, whose printed failures the transport rules read.

These designs and guides sit under this description:

- [Stopped runs](../designs/stopped-runs-design.md): why a run stops, what is waited out and what counts as an answer, every step from the stop to the run going on, and what each step may never do.
- [Follow-ups](../designs/follow-ups.md): every wait has an owner, a check the harness runs, and two deadlines.
- [Fewer lifecycle states](../designs/fewer-lifecycle-states.md): one record for every wait and hold, one meaning for each recovery decision, and one writer for each store.
- [Deciding what becomes of stopped work](../guides/conversation/deciding-stopped-work.md): how the development manager decides on a run that stopped.
- [The triage docket](../guides/conversation/the-triage-docket.md): the list of stopped work waiting for a decision.
- [Causes outside the work, and refused decisions](../guides/run-stops/causes-and-refusals.md): stops whose cause was outside the work, and decisions the harness refused to carry out.

## Where its code is

The recovery tool is in the run recovery folder, `internal/runrecover`. Waiting out dropped connections is in the recovery folder, `internal/recovery`, and the forge's own wait is one file of the orchestrator folder. The follow-up record is in the follow-up folder, `internal/followup`, and the runner that checks open follow-ups is one file of the orchestrator folder.

What a docket entry is, its seven kinds and how the development manager is shown a part of the list at a time, is in the triage folder, `internal/triage`. The two logs, the item's record of what triage spent and decided, the raises of its limits, the rerun record, the delivery record and the record of an integration taken up again are files of the run state folder, `internal/runstate`, named in the code list. Entries are built from run records beside the one listing function, in that folder's `docketentry.go`, `docketstops.go`, `docketpublications.go` and `docketdocuments.go`. Delivering them, carrying decisions out, reruns, continuing a repair, and the three entries the harness settles itself are files of the orchestrator folder, `internal/orchestrator`.

This description covers, but does not yet describe:

- what caused a stop, as `stopcause.go` and `stopcauses.go` decide it, and how the three causes and the hold on new work read it;
- runs parked to be run again later;
- noticing a run that has stalled, continuing after one, and waiting for a continuation;
- run inspection;
- the closed list of follow-up checks;
- how recovery requests are kept on the run's record, and how many.

A developer changing any of those reads the code first, and adds what it does here in the same change.

`DocketStore.List` lists the docket: a stop, an unfinished publication or a stopped document run that its run's record keeps is listed from it, one entry per stop and kind, and other entries from their lines, as [the stopped runs design](../designs/stopped-runs-design.md) says under step 2. A stop listed from its run's record is closed by the decision that run's own record keeps about it where there is one, ahead of anything the decision log says about it; otherwise by the decision log, as before.

Which decision stands about a stopped run is read in one place, `internal/runstate/stopdecisionrecord.go`: the run's own record first, then the item's record of what triage decided, then the decision log. The holds on items, the read model's escalations, the docket's figures and carry-out findings, a direct start of an item, and the rest of the harness ask it there. Those that hold the item's record and no run store, such as the holds, read it without the decision log, which they never read.

## How to test it

Run the project's Go tests for the run recovery, recovery, follow-up and triage folders, and the run state and orchestrator tests whose files this part names. A change to the recovery tool needs a test where another process holds the run, and one where the write cannot be read back. A change to the transport phrases needs a test that a refused credential, followed by a closed connection, is still not waited out. A change to recording a decision needs a test that the decision and the spend it makes are written together and refused together. A change to delivery needs a test that two processes delivering the same entry at once make one delivery.

## Known traps

- **Applied is not recovered.** An applied answer says the record changed. Whether the run then recovered is checked with the expected state the answer names.
- **Never add a bare timeout, a bare status number or a bare denial to the transport phrases.** A check that timed out and a provider that answered with an error are answers about the work, and a protected branch refusing a push is the forge applying a rule. A bare number also turns up in commit identifiers and byte counts.
- **Read the credential refusal first.** SSH follows a refused key with a closed connection, and reading the second line alone would wait two hours on a key nobody is going to load.
- **Unreachable is narrower than recoverable.** Only a connection that was never opened means nothing was asked of the remote. A connection that reset part way may have delivered the request before the reply was lost.
- **Do not make release say applied.** It is refused on purpose. Giving back an item's claim is giving the item back, which is not built yet.
- **A wait clears an outstanding continuation.** Otherwise the work session would take up a run that is meant to be waiting.
- **Spending is not carrying out.** A decision spends the item's limits when it is recorded. A rerun replaced before it ran is given back by the replacing decision, not by editing the item's record by hand.
- **A key is not a stop.** One run's key can carry a second stop after a repair. Compare when the stop was recorded with when the last decision was made.
