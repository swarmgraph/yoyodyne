---
id: stopped-runs
kind: part
title: 'Stopped runs: why a run stopped, waiting out dropped connections, the recovery tool, and the waits one role leaves for another'
supports:
    - design-document-upkeep
covers:
    - internal/runrecover
    - internal/recovery
    - internal/followup
    - internal/runstate/stopclass.go
checked_at: 4547bf7010ecf9b953f2e12560c9a1873910615b
parent: overview
status: active
revision: 2
changed:
    action: amended
    by: architect
    at: 2026-12-09T01:21:25.144527Z
    reason: 'Placing documents in the document tree (yoyodyne-fq4h): the stopped runs part description linked to none of the seven documents that name it as their parent, read at main 3fb8c4ccacb7. This adds a list of them after the six existing entries, which are unchanged; nothing else in the part changes, and its list of code is restated unchanged.'
approved:
    policy: approvals.designs
    revision: 2
    by: harness
    at: 2026-12-12T08:01:29.832259Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5849, for document-5849.1 under the automatic approval policy
---
# Stopped runs: why a run stopped, waiting out dropped connections, the recovery tool, and the waits one role leaves for another

Part of: overview

## What the part does

A developer run can stop before its change lands. This part holds what the harness records about why, what it waits out instead of recording as a stop, and how the development manager acts on a run that stopped or stalled.

It does four things:

- Records, at the moment a run stops, the one reason that stopped it, from a closed list, so nobody has to work the reason out afterwards from what the record happens to hold.
- Tells a dropped connection, a missing network or a refusing gateway apart from a real answer about the work, and waits the first kind out with growing pauses instead of failing the run.
- Carries out the development manager's recovery requests on one run: continue it, finish the merge of its approved change, make it wait for the work its item depends on, or record a hold naming who acts next.
- Keeps the record of each wait one role leaves for another, called a follow-up: who waits, who has to act, the one check whose passing ends it, and its two deadlines.

## Rules that must hold

1. The reason a run stopped is written where the run is stopped, and by nothing that reads the record afterwards. A record written before the reason existed reads as unknown. Its reason is never guessed from the failing checks, refused paths or review findings it carries, because a run that is still repairing carries all of those.
2. The reasons are a closed list, and a reason not on it is refused when the record is saved. A reason written by a newer build is shown as unknown, with the value the record holds.
3. A change handed to the merge queue that has neither landed nor come back has not stopped, and records no reason. The reviewer's session running out of time has a reason of its own, apart from the developer's, because the reviewer's time is outside the work.
4. Only a closed list of transport failures is waited out instead of failing the run: a connection reset or closed, a network or name lookup that is not there, a connection refused or timed out before anything read the request, and a gateway refusing in words. Anything else keeps the behaviour it already had.
5. A refused credential is never waited out, whatever the connection said after it. Asking again earns the same refusal until somebody loads the key or logs in.
6. The pauses between attempts run 1, 1, 2, 3, 5, 8 seconds and so on, and never exceed thirty minutes. One step's whole wait ends after two hours. None of this is configurable: it measures how long a connection takes to come back, which is the same for every project.
7. Only the development manager may use the recovery tool. Every other role is refused for having no grant.
8. A request names the run, the health observation the decision rests on, the status and phase the caller expects, optionally the stop it answers, one action and a reason. Each text it carries is at most 600 bytes. A wait carries what it waits on, and only a wait does. A hold carries its owner, next action and when it is looked at again, and only a hold does.
9. Every check that matters is made at the moment the harness acts, against the run's record read while the harness alone holds the run. The checks are what the caller expected, the observation's age, whether the item still waits on unfinished work, and whether another process holds the run. The observation's age is asked twice: before the harness takes the run, and again just before it acts.
10. A run another process holds is never acted on. That is how a live worker, or one whose state is uncertain, refuses every action.
11. A request is recorded on the run in the same write as its effect, then read back. Applied means written and read back, not that the run recovered. Unknown means the write could not be read back, and the next request on that run settles it before doing anything else.
12. A request whose identifier has been used before is answered from the record without acting again. A used identifier with other content is refused.
13. Repair, running again, giving the item back, and asking the Lead Product Manager through this tool are refused as not yet built. Each refusal names the stopped run recovery work that builds it.
14. Continuing is for a run still in flight that the pipeline can take up from its record. It is refused while the item still waits on unfinished work, because a continued run would only stop again. The work session's next pull takes it up.
15. A wait is only on the run's item's dependencies closing. A wait on anything else has nothing that would look at it again, so it is refused and recorded as a hold instead. A wait is refused on a run that lands a document, a run that brings an outside file in, and a run whose integration has begun or finished. A wait keeps the run's phase, branch, worktree and session, and gives back its developer slot until that work closes.
16. A hold's owner is one of the managing roles.
17. Releasing what a run holds is refused for a run in flight. It is also refused for a run that has ended, with the reason: an ended run holds no developer slot and no files, because both are counted only from runs in flight. Saying it applied would claim a change nobody made.
18. A follow-up names who waits and who owns it. The operator owns one only for a reason on his closed list, and never one that he or his assistant recorded. It is about at least one record, has one check from a closed list, and has two deadlines: back to its owner, then later to the owner's manager.
19. A follow-up ends only when its check passes, or when its owner, whoever waits, or the operator closes it with a reason. Being read or acknowledged ends nothing.
20. A check that could not be run has not passed. A follow-up's latest result is written only when it changes, so it says when the current answer began.

Rules 1, 2, 7 to 17, 18 and 19 are enforced in code with a refusal. Rules 4 to 6 are enforced by the closed lists of phrases in the recovery folder, and rule 3 by how the stop reason is read back.

## What it connects to

- The pipeline, which writes the stop reason, and which says whether a run can be continued, whether its integration can be finished, and whether it may wait.
- The work session, whose next pull continues a run, and which finishes an approved change's merge when it carries out recorded decisions.
- The tracker, read as the harness acts, for what the run's item still waits on.
- Health observations, which every recovery request names, and run inspection, whose expected states are named in each answer as the way to check the effect.
- The ownership registry, which says who acts next, and which resolves a follow-up's owner.
- Git, the forge, the tracker's command and the provider programs, whose printed failures the transport rules read.

These designs and guides sit under this description:

- [Stopped run recovery](../designs/stopped-run-recovery.md): every step from the stop to the run going on, and what each step may never do.
- [Follow-ups](../designs/follow-ups.md): every wait has an owner, a check the harness runs, and two deadlines.
- [Fewer lifecycle states](../designs/fewer-lifecycle-states.md): one record for every wait and hold, one meaning for each recovery decision, and one writer for each store.
- [Recoverable and terminal failures](../designs/recoverable-and-terminal-failures.md): where the line falls for each kind of failure, and what trying again may never do.
- [Deciding what becomes of stopped work](../guides/conversation/deciding-stopped-work.md): how the development manager decides on a run that stopped.
- [The triage docket](../guides/conversation/the-triage-docket.md): the list of stopped work waiting for a decision.
- [Causes outside the work, and refused decisions](../guides/run-stops/causes-and-refusals.md): stops whose cause was outside the work, and decisions the harness refused to carry out.

## Where its code is

The recovery tool is in the run recovery folder, `internal/runrecover`. Waiting out dropped connections is in the recovery folder, `internal/recovery`. The follow-up record is in the follow-up folder, `internal/followup`. The list of stop reasons is one file of the run state folder.

This description does not yet cover:

- what caused a stop, and stops caused by things outside the work;
- runs that could not start;
- noticing a run that has stalled, and continuing after one;
- waiting for a continuation;
- giving a developer slot back, and releasing one;
- runs run again, and runs parked to be run again later;
- run inspection;
- the closed list of follow-up checks, and the runner that checks open follow-ups;
- how recovery requests are kept on the run's record, and how many.

A developer changing any of those reads the code first, and adds what it does here in the same change.

## How to test it

Run the project's Go tests for the run recovery, recovery and follow-up folders. A change to the recovery tool needs a test where another process holds the run, and one where the write cannot be read back. A change to the transport phrases needs a test that a refused credential, followed by a closed connection, is still not waited out.

## Known traps

- **Applied is not recovered.** An applied answer says the record changed. Whether the run then recovered is checked with the expected state the answer names.
- **Never add a bare timeout, a bare status number or a bare denial to the transport phrases.** A check that timed out and a provider that answered with an error are answers about the work, and a protected branch refusing a push is the forge applying a rule. A bare number also turns up in commit identifiers and byte counts.
- **Read the credential refusal first.** SSH follows a refused key with a closed connection, and reading the second line alone would wait two hours on a key nobody is going to load.
- **Unreachable is narrower than recoverable.** Only a connection that was never opened means nothing was asked of the remote. A connection that reset part way may have delivered the request before the reply was lost.
- **Do not make release say applied.** It is refused on purpose. Giving back an item's claim is giving the item back, which is not built yet.
- **A wait clears an outstanding continuation.** Otherwise the work session would take up a run that is meant to be waiting.