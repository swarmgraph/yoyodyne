---
id: recovery-tool
kind: part
title: 'The recovery tool: the development manager''s requests on one run'
supports:
    - design-document-upkeep
covers:
    - internal/runrecover/recover.go
    - internal/runrecover/runrecover.go
checked_at: 7297f3ecec5722a3b9e5a17ea6561903af256c86
built: built
parent: stopped-runs
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-26T06:40:01.584118Z
    reason: 'yoyodyne-wk3ma.3: the part was behind its code. Commit 7fcd17d8 (yoyodyne-qe0yq) made the request''s step comparison in recover.go go through runstate.BoundStep, so a run that stopped before its first step can be acted on; this adds that as a known trap. The other change since 00f7f476, a finish of the merge on a run a restart stopped at its promotion (yoyodyne-nfhnr), is already described in the part''s opening. No rule changes; rules 1 to 11 still match recover.go and runrecover.go at main 7297f3ec.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-26T06:40:01.584118Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7201, for document-7201.1 under the automatic approval policy
---
# The recovery tool: the development manager's requests on one run

Part of: overview > stopped-runs

## What the part does

The recovery tool is how the development manager acts on one run directly, rather than through a decision on her list of stopped work. It continues a run still in flight, finishes the merge of a run's approved change, makes a run wait for the work its item depends on, or records a hold naming who acts next. Each request is checked as the harness acts, recorded on the run in the same write as its effect, and read back.

It is also the one way a repair or a rerun decided on her list is carried out. Her request to repair or rerun a stopped run names the stop it answers, and is recorded as her repair or rerun on that stop, spent against the item's limits, before the request's own entry is written, so one the limits refuse writes nothing. Whichever way she decided it, the work session carries the decision out through the tool's carrying of a decision (`CarryOut` in `carry.go`): it records the carry-out on the stopped run, under the run's lease, before the act and what it came to after; answers the same decision carried again from that record without acting a second time, while a refused act changed nothing and is carried again later; leaves alone a run another process holds or one still recorded in flight, whose worker may be live; and checks an act that was taken with run inspection's "repair started" or "rerun holds the item". Those entries are written through the run store's narrow update for them (`runstate.RecordCarriedRecovery`), so nothing else on the run is overwritten. A carry-out whose entry could not be read back before the act is unknown and acts on nothing: it leaves on the run the wait step 4 of the stopped runs design names, a follow-up owned by the development manager that keeps the stop listed and whose check is the run read again (`followup.CheckRunReloaded`), and no carry-out acts on that run while the follow-up is open. The check runner ends it once the run's record reads (`RunReloaded`). A request a conversation sends is not held back this way, because the next request on the run is what settles its unknown result (rule 5).

A request that names a stop the run's record keeps, which for a run that has ended is a stop on her list, is also her decision on that stop. It passes the one check on decisions about a stop before anything is written, and once the request's own entry is written and read back it is recorded on the run's record by the triage action's own recording, so it writes the same record as the same decision made that way. A hold is recorded as a wait, which keeps the stop listed and puts it to her again once the wait lapses. Continuing and finishing the merge are recorded under their own names, `continue` and `finish-merge`, which the triage action does not offer or accept; the run's continuation still carries what the harness needs to carry them out. A finish is accepted only for a change that is approved and stopped short of its promotion, or whose merge the forge accepted and then dropped, and a continue only for a run still in flight. The one finish accepted on a run still in flight is of a run a restart stopped at its promotion, such as one being admitted to the merge queue; the session that comes back takes it up there and marks the request taken up. Either takes the stop off her list as soon as it is recorded. When the harness then resumes the merge, its own closure is recorded after her decision, and a merge that fails again is a new stop of its own. Where her same `continue` or `finish-merge` already stands on the stop, it is left as it is; a hold recorded over a wait already standing renews that wait, so the time her list shows moves to the renewal (`runstate.StopDecisionRecorded`). A request the check refuses writes nothing and says why. Any other stop of a run still in flight, such as a redeploy putting it down, is compared with the request's own expectations as before.

The harness may also send a request itself, naming itself as the one acting and the time the development manager became unavailable (`Requester.Harness`, in `harness.go`), for the acts point 4 of [the forward progress design](../designs/forward-progress.md) allows it while she is unavailable. Only three actions are accepted that way: a continue, a finish of the merge, and a hold owned by her. Every other action, a hold owned by anybody else, and a request naming no time she became unavailable are refused for having no grant. A continue from the harness is the one continue accepted on a run that has ended, and only where its latest stop is outside the work, of a kind the harness continues once its cause clears, and the record still keeps the change and the step it stopped at (`runstate.HarnessContinuable`); her own continue of a run that has ended stays refused. A request from the harness is held to the stop, status and step it names and to the observation's age as hers is, records no decision on the stop, and is written on the run with the harness named (`runstate.HarnessActing`), so a hold leaves the stop on her list. `VerifyHarnessAct` checks such an act with run.verify and writes the answer onto its entry. Which act the harness takes on a stop, and the limits on it, are decided in the run state folder (`runstate.ChooseHarnessAct`, `harnessact.go`). The work session sends them on every pull (`HarnessActor` in `internal/orchestrator/harnessacts.go`): where her latest pass is overdue or did not complete, it takes a health observation, and only where that finds her unavailable does it choose an act for each open stop on her list and send it, bound to that observation, then checks it with `VerifyHarnessAct`. Whether a stop's cause has cleared is read from the harness's own records (`HarnessCauses`): a usage limit or provider outage no longer standing, a check of the provider or of the environment recorded on the run's follow-ups that passed after the stop, or no copy left on an old build. A stop whose cause has not cleared gets the hold owned by her at once, which keeps it listed and is not the stop's one act (`runstate.ChooseHarnessAct`), so the harness reads the cause again on each pull and continues the run if it clears while she is still unavailable; once she is available again it takes no further act. The carry-out of recorded decisions takes up the harness's continue of an ended run as it takes up a run whose AI session went silent (`runstate.State.HarnessContinueOutstanding`, `stallcontinue.go`), and her next pass opens with every act since her last completed pass (`health.HarnessActsSection`).

Why a run stops, the list of stopped work and the decisions recorded on it are in [the stopped runs part](stopped-runs.md). These rules were rules 7 to 17 of that part until December 21, 2026, when they moved here because that part had reached its size limit. Their wording is unchanged.

## Rules that must hold

1. Only the development manager may use the recovery tool, and the harness itself while she is unavailable, for three acts only: a continue, a finish of the merge, and a hold owned by her that keeps the stop on her list. Every other role is refused for having no grant, and so is a request from the harness that names any other act, a hold owned by anybody else, or no time she became unavailable (`harnessRefusal`, `harness.go`).
2. A request names the run, the health observation the decision rests on, the status and phase the caller expects, optionally the stop it answers, one action and a reason. Each text it carries is at most 600 bytes. A wait carries what it waits on, and only a wait does. A hold carries its owner, next action and when it is looked at again, and only a hold does.
3. Every check is made as the harness acts, against the run's record read while the harness alone holds the run: what the caller expected, the observation's age (asked before taking the run and again just before acting), whether the item still waits on unfinished work, and whether another process holds the run.
4. A run another process holds is never acted on, so a live worker, or one whose state is uncertain, refuses every action.
5. A request is recorded on the run in the same write as its effect, then read back. Applied means written and read back, not that the run recovered. Unknown means the write could not be read back, and the next request on that run settles it before doing anything else.
6. A request whose identifier has been used before is answered from the record without acting again. A used identifier with other content is refused.
7. A repair or a re-run is accepted only for a run that has ended, and only when the request names the run's stop exactly as the list of stopped work shows it; any other is refused. A repair may state how many attempts it grants, from 1 to 16, and only a repair states one. Each is recorded as her decision on that stop, and spent against the item's repair budget as the same decision through the triage action is, before the request's own entry is written, so one the budget refuses writes nothing. The work session then carries it out through the tool's carrying of a decision, recorded on the run before the act and after it, and checks it; that is the only way any repair or re-run is carried out. Giving the item back and asking the Lead Product Manager are still refused as not yet built, each refusal naming the work that builds it.
8. Continuing is for a run still in flight that the pipeline can take up from its record, with one exception: the harness's own continue of a run that has ended. That is accepted only on the stop her list shows, where the run's latest stop is outside the work, of a kind the harness continues once its cause clears, and the record still keeps the change and the step it stopped at (`runstate.HarnessContinuable`). Her own continue of a run that has ended is refused. Either continue is refused while the item still waits on unfinished work, because a continued run would only stop again. The work session's next pull takes up her continue; the harness takes up its own as it takes up a run whose AI session went silent, spending no repair attempt.
9. A wait is only on the run's item's dependencies closing. A wait on anything else has nothing that would look at it again, so it is refused and recorded as a hold instead. A wait is refused on a run that lands a document, a run that brings an outside file in, and a run whose integration has begun or finished. A wait keeps the run's phase, branch, worktree and session, and gives back its developer slot until that work closes.
10. A hold's owner is one of the managing roles.
11. Releasing what a run holds is refused, in flight or ended: an ended run holds no developer slot and no files, since both are counted only from runs in flight, so saying it applied would claim a change nobody made.

All eleven rules are enforced in code with a refusal.

## What it connects to

- The pipeline, which says whether a run can be continued, whether its integration can be finished, and whether it may wait.
- The work session, whose next pull continues a run and finishes an approved change's merge, and whose carry-out of recorded decisions repairs and reruns through this tool (`internal/orchestrator/carryoutrecovery.go`). A carry-out this tool leaves alone because the run's worker is live or may be is waited on for two tries in a row and recorded as refused on the third (`MaxWorkerPresentTries`).
- The tracker, read as the harness acts, for what the run's item still waits on.
- Health observations, which every request names, and run inspection, whose expected states are named in each answer as the way to check the effect.
- The ownership registry, which says who may own a hold.
- The run state folder's one check on decisions about a stop (`CheckStopDecision`) and the triage record's recording of one (`RecordTriageDecision`), through which a request answering a stop on her list is recorded as her decision, by the same hand the triage action uses.

## Where its code is

The recovery tool is in the run recovery folder, `internal/runrecover`, in `recover.go` and `runrecover.go`, and its carrying of a decided repair or rerun in `carry.go`, with the wait an unknown result leaves and the check that ends it in `unknownwait.go`, both of which the stopped runs part's folder entry covers, as it covers `harness.go`, where a request from the harness acting on its own is checked and its act verified. Its decisions on stops are made in `recover.go` (`answersListedStop`, `checkStop`, `recordStopDecision`), and the conversation wires them in `internal/cli/ground.go` (`conversationRunRecoverer`).

## How to test it

Run the project's Go tests for the run recovery folder. A change to the recovery tool needs a test where another process holds the run, and one where the write cannot be read back. A change to how a request answering a stop is recorded needs a test that it writes the same record as the same decision through the triage action, and that one the check refuses writes nothing (`recoverstop_test.go`). A change to carrying a decision out needs a test that the same decision carried twice acts once, that a repair and a rerun are each checked after they apply, and that a run another process holds is not acted on (`carry_test.go`). A change to an unknown result needs a test that it leaves the wait and that nothing acts on the run until the wait ends (`unknownwait_test.go`).

## Known traps

- **Applied is not recovered.** An applied answer says the record changed. Whether the run then recovered is checked with the expected state the answer names.
- **Do not make release say applied.** It is refused on purpose. Giving back an item's claim is giving the item back, which is not built yet.
- **The decision is recorded after the request's entry**, except a repair's and a rerun's. A decision that could not be recorded then leaves the stop on her list beside a request the harness still carries out, and the answer says so; recording it first would leave a stop settled with nothing to carry it out. A repair or rerun is recorded first because it spends the item's limits, and the decision itself is what the work session carries out.
- **A carry-out left part way is settled from the run's records.** One recorded before its act whose result was never written is found carried out where the run names a repair taken up since, or a rerun claim names a fresh run since, and is then not taken again; otherwise it is carried as if new, and the repair and rerun actions' own checks keep that from acting twice.
- **A stop on her list is checked exactly.** The request's own comparison allows a second's difference in the stop time; the one check on decisions about a stop does not, so a request answering a stop on her list copies the stop as the list shows it.
- **A run can stop before its first step.** Such a run saves no step, and her list names its step as `runstate.StepBeforeFirst`. The request's comparison of the step the caller expects with the run's saved step therefore compares both through `runstate.BoundStep` (`expectationDiffers` in `recover.go`), so a request copying the step the list shows is not refused for naming a step the run never saved. Compare a run's step through `runstate.BoundStep` anywhere a request or a stop names one.
- **A wait clears an outstanding continuation.** Otherwise the work session would take up a run that is meant to be waiting.
