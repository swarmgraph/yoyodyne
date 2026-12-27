---
id: stopped-runs
kind: part
title: 'Stopped runs: why a run stopped, waiting out dropped connections, and the parts that decide on and recover stopped work'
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
    - internal/orchestrator/rerun*.go
    - internal/orchestrator/repaircontinue.go
    - internal/orchestrator/resumable.go
    - internal/orchestrator/stopcauses.go
    - internal/orchestrator/escalate.go
    - internal/orchestrator/docketnothingkept.go
    - internal/orchestrator/docketredispatch.go
    - internal/orchestrator/docketsupersededruns.go
    - internal/orchestrator/followups.go
    - internal/orchestrator/forgewait.go
checked_at: a3d18522a7f50f9e3e8e1c5697e854411802f47e
parent: overview
status: active
revision: 13
changed:
    action: amended
    by: architect
    at: 2026-12-27T22:05:50.627547Z
    reason: 'yoyodyne-kdknb: two documents name this part as their parent but were missing from its list, the starting-an-item-directly design and the fresh-start-from-a-kept-change decision. This adds one line for each. No other line changes, and the covers list is unchanged.'
approved:
    policy: approvals.designs
    revision: 13
    by: harness
    at: 2026-12-27T22:05:50.627547Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7383, for document-7383.1 under the automatic approval policy
---
# Stopped runs: why a run stopped, waiting out dropped connections, and the parts that decide on and recover stopped work

Part of: overview

## What the part does

A developer run can stop before its change lands. This part holds what the harness records about why, and what it waits out instead of recording as a stop. What becomes of a stop afterwards is in the parts under it.

It does six things:

- Records, at the moment a run stops, the one reason that stopped it, from a closed list, so nobody has to work the reason out afterwards from what the record happens to hold.
- Tells a dropped connection, a missing network or a refusing gateway apart from a real answer about the work, and waits the first kind out with growing pauses instead of failing the run.
- Puts each stop on the development manager's list of stopped work, called the triage docket, records her decision about it, and carries the decision out, which has [a part of its own](stopped-work-decisions.md).
- Carries out the development manager's recovery requests on one run through the recovery tool, which has [a part of its own](recovery-tool.md).
- Keeps the record of each wait one role leaves for another, called a follow-up, which has [a part of its own](follow-up-records.md).
- Decides, in one function over the run's saved record, whether a stopped run can be taken up again and from which step: its developer attempt, its checks, or its promotion. `resumeFrom` in `internal/orchestrator/resumable.go` makes that decision for `yoyo run`, for the watch session coming back after a restart onto a new build, for a decided repair or continuation, and for the recovery tool's continue. A run stopped at its review, or before its review started, goes on from its checks, and every check that already passed on the same change keeps its result (`keptchecks.go`), so it runs only the checks that had not passed. A check that had not finished runs again from the start, and the reruns of a check its time limit stopped stay counted on the record across a restart. An approved change whose merge candidate passed its check over the whole module is recorded at its checks, so one the merge queue then held, or a restart then stopped, is read as standing at its promotion when its approval and that check are both bound to the commit it holds (`runstate.State.CheckedWholeSinceApproval`), and is taken up there. An approved change being admitted to the merge queue is recorded at its integrating step before admission reads anything (`runstate.State.AdmittingToMergeQueue`), so a restart that stops it there is taken up at its promotion and admitted again, and finishing its merge is accepted while it is still in flight (`RecoveryFinishable` in `recoveryrequest.go`). A run that ended without its change landing, with its branch kept, is not taken up again; the next fresh start of its item goes on from that branch (`keptChangeToStartFrom`).

## Rules that must hold

1. The reason a run stopped is written where the run is stopped, and by nothing that reads the record afterwards. A record written before the reason existed reads as unknown. Its reason is never guessed from the failing checks, refused paths or review findings it carries, because a run that is still repairing carries all of those.
2. The reasons are a closed list, and a reason not on it is refused when the record is saved. A reason written by a newer build is shown as unknown, with the value the record holds.
3. A change handed to the merge queue that has neither landed nor come back has not stopped, and records no reason. The reviewer's session running out of time has a reason of its own, apart from the developer's, because the reviewer's time is outside the work.
4. Only a closed list of transport failures is waited out instead of failing the run: a connection reset or closed, a network or name lookup that is not there, a connection refused or timed out before anything read the request, and a gateway refusing in words. Anything else keeps the behaviour it already had.
5. A refused credential is never waited out, whatever the connection said after it. Asking again earns the same refusal until somebody loads the key or logs in.
6. The pauses between attempts run 1, 1, 2, 3, 5, 8 seconds and so on, and never exceed thirty minutes. One step's whole wait ends after two hours, except at the AI provider: every ask there is a whole paid invocation, so a dropped connection to it is asked again for at most thirty minutes, counted on the clock from the first wait, and the last wait is cut short to end at that limit (`recovery.ProviderWindow`). None of this is configurable: how long a connection takes to come back is the same for every project.
7. Rules 7 to 17 moved to [the recovery tool part](recovery-tool.md) on December 21, 2026, as its rules 1 to 11, with their wording unchanged. Their numbers stay here so later rules keep theirs.
18. Rules 18 to 20 moved to [the follow-ups part](follow-up-records.md) on December 22, 2026, as its rules 1 to 3, with their wording unchanged. Their numbers stay here so later rules keep theirs.
21. Rules 21 to 30 moved to [the part on stopped work and decisions](stopped-work-decisions.md) on December 23, 2026, as its rules 1 to 10, with their wording unchanged.

Rules 1 and 2 are enforced in code with a refusal. Rules 4 to 6 are enforced by the closed lists of phrases in the recovery folder, and rule 3 by how the stop reason is read back.

## What it connects to

- The pipeline, which writes the stop reason.
- Git, the forge, the tracker's command and the provider programs, whose printed failures the transport rules read.

These parts, designs and guides sit under this description:

- [Stopped work and decisions](stopped-work-decisions.md): the development manager's list of stopped work, what she may decide, what it spends, and how the harness carries it out.
- [The recovery tool](recovery-tool.md): the development manager's requests on one run.
- [Follow-ups](follow-up-records.md): one role waiting on another, with an owner, a check and two deadlines.
- [Stopped runs](../designs/stopped-runs-design.md): why a run stops, what is waited out and what counts as an answer, every step from the stop to the run going on, and what each step may never do.
- [The follow-ups design](../designs/follow-ups.md): every wait has an owner, a check the harness runs, and two deadlines.
- [Fewer lifecycle states](../designs/fewer-lifecycle-states.md): one record for every wait and hold, one meaning for each recovery decision, and one writer for each store.
- [Starting an item directly](../designs/starting-an-item-directly.md): the development manager's decision to start one ready item when the pull of ready work fails.
- [A fresh start from a kept change](../decisions/fresh-start-from-a-kept-change.md): the developer is told the kept change was written for the item's earlier wording.
- [Deciding what becomes of stopped work](../guides/conversation/deciding-stopped-work.md): how the development manager decides on a run that stopped.
- [The triage docket](../guides/conversation/the-triage-docket.md): the list of stopped work waiting for a decision.
- [Causes outside the work, and refused decisions](../guides/run-stops/causes-and-refusals.md): stops whose cause was outside the work, and decisions the harness refused to carry out.

## Where its code is

The recovery tool's two files in the run recovery folder, `internal/runrecover`, are described in the recovery tool part, and the follow-up record and its checks in `internal/followup` in the follow-ups part; this part still covers those folders' test files. Waiting out dropped connections is in the recovery folder, `internal/recovery`, and the forge's own wait is one file of the orchestrator folder. The runner that checks open follow-ups on a schedule is one file of the orchestrator folder, still covered here.

The files of the triage folder, `internal/triage`, are described by the part on stopped work and decisions. Its entry for them is more specific than this part's entry for the folder, so those files are that part's. This part keeps the folder in its code list because a part under another may cover only what its parent covers. The run state and orchestrator files that part describes, the docket's logs, the item's record of what triage spent, recording a decision on the run's record, delivery, carrying decisions out and reruns, are named in this part's code list and still covered here, as the follow-ups split left its runner. Every orchestrator file whose name starts with `rerun` is covered, so a new one is covered when it lands.

This description covers, but does not yet describe:

- what caused a stop, as `stopcause.go` and `stopcauses.go` decide it, and how the three causes and the hold on new work read it;
- runs parked to be run again later;
- noticing a run that has stalled, continuing after one, and waiting for a continuation;
- run inspection;
- trying again to retire a rerun's stopped run, in `rerunretirementretry.go`.

A developer changing any of those reads the code first, and adds what it does here in the same change.

## How to test it

Run the project's Go tests for the recovery folder, and the run state and orchestrator tests whose files this part names. A change to which runs are taken up again, or from which step, runs `go test -trimpath ./internal/orchestrator -run 'TestEveryResumingPath|TestNoResumingPath|TestResumable|TestARunStoppedAtItsReview|TestARunPickedUpAfterARestart|TestAFreshStartGoesOn|TestTheNextStartOfAnItem|TestAReadingOfTheProtectionCutOff|TestFinishingTheMerge'`, and `go test -trimpath ./internal/runstate -run 'TestAnApprovedChangeCheckedWhole|TestAdmittingToTheMergeQueue'`. A change to the transport phrases needs a test that a refused credential, followed by a closed connection, is still not waited out. A change to the docket, decisions or carrying them out follows the test advice in [the part on stopped work and decisions](stopped-work-decisions.md#how-to-test-it).

## Known traps

- **Never add a bare timeout, a bare status number or a bare denial to the transport phrases.** A check that timed out and a provider that answered with an error are answers about the work, and a protected branch refusing a push is the forge applying a rule. A bare number also turns up in commit identifiers and byte counts.
- **Read the credential refusal first.** SSH follows a refused key with a closed connection, and reading the second line alone would wait two hours on a key nobody is going to load.
- **Unreachable is narrower than recoverable.** Only a connection that was never opened means nothing was asked of the remote. A connection that reset part way may have delivered the request before the reply was lost.
- **Keep the triage folder in the code list.** Dropping it fails the document tree check, because the part on stopped work and decisions covers its files and a part under another may cover only what its parent covers.
- **The item's triage record is shared by builds.** It is read and saved through `internal/recordjson` (`triageKind` in `triage.go`): a read that only decides, such as `Counters`, steps over a field a newer build added, and a save writes it back where it was, matched inside a list by the element's `RecordKey` (a decision and a carry-out by their run, a decision spend by its identifier, an override and a set-aside note by what they say and when). A list element type added without a `RecordKey` is matched by position only while its list keeps its length, so a save that appends to it refuses where a newer build's field would be lost.
