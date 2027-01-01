---
id: merge-queue
kind: part
title: The merge queue
supports:
    - design-document-upkeep
covers:
    - internal/orchestrator/mergequeue*.go
    - internal/runstate
    - internal/gitworktree
checked_at: a1689268b2dcb69be2709686a95de185418e7cf0
parent: overview
status: active
revision: 7
changed:
    action: amended
    by: architect
    at: 2026-12-27T05:14:17.851925Z
    reason: 'Carries the approved change amendment-149f4cf62bda24a40371aaad6bec2da2: rule 5 now says a failure belonging to the change first gets the run''s one attempt to be brought up to date, charged neither as a repair attempt nor a fresh run, before it is handed back for repair, as the work on check failures on the merged copy (yoyodyne-ifd.429.179) built. Checked against mergequeuecheckcatchup.go at main 7945cd9f. Every other rule is copied word for word.'
approved:
    policy: approvals.designs
    revision: 7
    by: harness
    at: 2026-12-27T05:14:17.851925Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7296, for document-7296.1 under the automatic approval policy
---
# The merge queue

Part of: overview

## What the part does

Where a project switches the merge queue on, a run whose change is approved does not land it. The change is admitted to the harness's merge queue for its target branch, and the run ends, succeeded and waiting. The queue then builds a candidate: the target branch as it stands with the approved change merged on top, and, where the order allows, further waiting changes merged after it. It runs the project's checks and an independent review of exactly that candidate, and lands it. Documents and code wait in the one queue.

The queue has three working pieces. Admission takes an approved change in at the end of its run. The worker builds and verifies candidates. The third piece, which the code calls the promoter, lands a verified candidate, withdraws a merge GitHub holds, and hands a failed change back to its run. A driver works each queue in passes: recovery first, then entries that landed outside the queue, then candidates on GitHub that the target moved off, then the look for conflicts, then landing, then verifying, until nothing more can move.

The design it carries out is [the merge queue design](../designs/merge-queue-design.md), which also covers several changes sharing one candidate and getting an approved change that no longer merges back onto the target.

## Rules that must hold

Each rule says what it rests on: the worker code read at main c7fcdb85e044, or only the orchestrator's code map at the same commit. Rule 12 was checked again against the code at main 11b407ad, and rule 5 against the code at main 7945cd9f.

1. The worker leaves evidence and nothing else. It never moves a branch, and it never holds the target's promotion turn while checks or reviews run. The promoter reads that evidence again under its own turn before it changes the target. (worker code)
2. Every candidate is written down before anything judges it, naming the commit it was built on, every entry it carries with the head merged for that entry, and the checks it is to pass. (worker code)
3. If the target moves while a candidate is checked or reviewed, that candidate can never land. It is built again on the target as it now stands and verified from nothing, and nobody is charged. After three rebuilds in one call the worker stops and says so, and the next call starts from wherever the target then is. (worker code)
4. The check on protected paths runs over the paths the candidate changes before any other check. A candidate it refuses earns nothing, whatever its checks and review would say. (worker code)
5. A check that fails on the candidate is run again on the target at the candidate's base. The failure belongs to the change only where the base passes. A failure that belongs to the change first gets the run's one attempt to bring its change up to date: the change is moved onto the target, the developer session that wrote it is given the failing check and the end of its output, and the change is checked and reviewed again and admitted to the queue again. That attempt is charged neither as a repair attempt nor as a fresh run. Only a run that has already used its attempt, or cannot be given one, is handed back for repair. An entry whose failing check fails at its base too waits for the target to move, and steps aside meanwhile for the entries behind it. (worker code; the attempt is checkCatchUpRefusal and checkCatchUpState in mergequeuecheckcatchup.go, at main 7945cd9f)
6. No reviewer of a candidate may be a session that wrote any change it carries. A run that records no developer session cannot be reviewed in the queue, and the worker refuses it with that reason. (worker code)
7. A stage another process started and never finished is waited for, never run beside it. Only once that process has stopped is the stage marked interrupted and run again, on the candidate restored from its commit. Checks that passed before a cut are kept. A cut is never a failure. Before cut checks are taken up again, the target is fetched, and a candidate whose base has gone is built again instead. (worker code)
8. The operator's pause holds every stage. The review also waits while the provider is unreachable, while a usage limit is known for the reviewer's account and model, and while the provider is not installed or not logged in. A wait is not a failure and charges nothing. (worker code)
9. A candidate checkout that fails outside the change, stopped at its time limit or refused by Git, is removed and asked for again, up to three times within one call. Each retry is said on the call's account. (worker code)
10. A head that will not merge onto the target is a conflict, handed back for its own entry only; the rest of the candidate is built again without it. A further document that will not merge leaves the candidate and waits for a candidate of its own. (worker code)
11. The order is the same for the worker and the promoter, so the entry verified is the entry landed. It runs: an entry already in progress; a code change brought up to date after a conflict; priority 0 code; documents, only where no code admitted before them is waiting; other code by priority; then code whose priority could not be read. After a document lands, waiting ordinary code goes next. Within a priority, an item the Lead Product Manager placed first goes ahead. (code map)
12. Whether an entry is a document is read from the paths its approved head changes, never from the kind it was recorded as. A change wholly inside the document homes, the parts folder, the guides folder or the history folder, or to the overview's one file, is checked with the declared document checks; every other candidate gets the configured checks whole. (documentRouteRefusal and documentRouteDirectories in documentpublication.go, at main 11b407ad)
13. Only a defect of the change ends its turn and goes back to its run. The target's own known failure, a moved target, a failure of the machinery, or evidence that cannot be read do not. A merge GitHub holds for the queue is withdrawn, and the withdrawal confirmed, before the change is handed anywhere. (code map)
14. GitHub being unreachable is waited out and recorded, never counted as a failure. (code map)
15. An entry that has waited 24 hours since admission is reported once to the Lead Product Manager. (code map)

## What it connects to

- Developer runs: admission happens where a run would otherwise land its change. Once the queue holds an entry, a run whose own record will not take the admission or its ending is left in flight rather than failed, and the sweep of interrupted runs ends it waiting on the entry (`leftInFlightForQueue`, `adoptUnrecordedAdmission`). A change handed back is stopped on its run for the development manager to decide about, unless it is one of the following. A change that stopped merging only because the target moved gets the run's next attempt at catching up, ahead of fresh work, and a change whose check failed on its candidate while the target alone passed it gets the run's one attempt of that kind, with the failing check handed to its developer, before it is handed back for repair. A document that was refused goes to its owner, and the harness takes up or makes again by itself a change nothing judged and one whose run has no developer, except that a weekly run bringing document headers up to date goes to the development manager where it still merges. What became of each change is saved on the entry's landing record with when it was given (`Became`, `handBack`).
- Checks: the project's configured checks, its declared document checks, and an added race check narrowed to the packages a change touches where the approved head has no passing result of it.
- Independent review: the reviewer judges the exact candidate. A candidate of several entries names each entry, and the reviewer may refuse some by name.
- The tracker: each waiting entry's item is read when the order is chosen; a note is written on admission; the item is closed when its change lands.
- GitHub: candidates are pushed and pull requests opened, as drafts that the harness marks ready only in the step that merges them, and returns to draft before a new candidate is pushed, when an entry is withdrawn, and when the target moves off a candidate on GitHub, by any merge, which also turns off any merging when ready and builds the entry again at no charge. A person's merge of a candidate is recorded as theirs, and one of a candidate the harness had not marked ready also files a critical report. Where checks run on CI, only quick local checks run here and GitHub's required checks stand in for the rest.
- The development manager: entries the queue stopped on, changes set aside, and changes withdrawn twice come to her list. She can release the entry at the head, retry, hand back, or admit a set aside change again, which is refused, with the change kept, where the one decision on what may start says its item may not go on.
- Status and the dashboard: they show each queue's entries in the order chosen, with the rule that placed each one, what holds it, and what it waits on. An entry whose merge was asked of GitHub reads as merging, and as landed only once GitHub reports the pull request merged and the target holds it. A change sent back names who was given it, from the entry's landing record, or says that nobody has been given it yet.
- Restarts: a session moving onto a new build gives queue passes a short time to finish their step, and a pass cut short records a wait, not a stop. A candidate's check running when the move falls due runs to its own end or its own time limit and is never cut off for the move, and no queue starts a new candidate check while the move is due. A run whose approved change is being admitted is recorded at its integrating step, so a session moving onto a new build waits for the admission as it waits for a promotion, and a run a restart stops there anyway is taken up at its promotion and admitted again, with no check or review run again.
- The other documents filed under this part: the designs [the merge queue](../designs/merge-queue-design.md), [merge queue: landing through GitHub](../designs/merge-queue-landing-through-github.md), [landing one approved change when the merge queue cannot accept it](../designs/landing-when-the-queue-cannot-accept.md), [integrating to a local branch](../designs/integrating-to-a-local-branch.md) and [working alongside other contributors](../designs/working-alongside-other-contributors.md); the decision record [documents and code stay in one merge queue](../decisions/documents-and-code-in-one-merge-queue.md); and the guides [landing an approved change](../guides/work/landing-a-change.md) and [team mode scope](../guides/team-mode/team-mode-scope.md).

## Where its code is

- internal/orchestrator, the files whose names begin with mergequeue: admission, the worker, the promoter, the driver, the order, sharing a candidate, document candidates, recovery and handing back, conflicts, holds, the waits on GitHub, and keeping a candidate's pull request a draft until the harness merges it. The folder's code map lists each file and what it holds. The rest of the folder, including where a run would otherwise land its change, belongs to the developer runs part.
- internal/runstate: the queue's own records, each candidate's record, the landing records, the stage holds, and the holds on files for returned changes.
- internal/gitworktree: building a candidate, restoring one from its commit, and the Git half of a landing.

## How to test it

The tests are one test file per subject. Those that reach something unexported in the orchestrator folder sit beside the code there. Those that reach nothing unexported are moving to `internal/orchestrator/mergequeuetests`, with their shared helpers in `internal/orchestrator/testharness`, so they run as a test binary of their own: so far the worker's, the promoter's, the driver's, recovery and handing back, keeping pull requests drafts, releasing an entry, and the subjects whose file names run from admission to waiting on GitHub's checks, `mergequeueadmission_test.go` to `mergequeueforgewait_test.go`. A subject can have a file in each place. Search test names for the subject rather than reading the files from the top. A change to this part should be shown to keep rules 2, 3, 5, 7 and 10: a candidate written down before it is judged, a moved target rebuilding at no charge, a base check deciding whose failure it is, a cut stage keeping its passed checks, and a conflict handed back for one entry alone. The tests themselves were not read for this description.

## Known traps

1. A candidate is checked ahead of the current one only where a candidate lands as its own commit, that is in a project that does not publish. A candidate whose GitHub checks stand in for the local ones lands through a pull request, and nothing is checked ahead of it. (worker code)
2. A candidate built again after the target moved under an entry already in progress keeps the entries it carried that still wait; it does not take the sharing the order would choose fresh. (worker code)
3. Recording a landed change on its work item has a time bound. An item not recorded in time is passed over for the rest of the call so the entry behind it can land, and is tried first at the next call. (code map)
4. Before landing through GitHub, the queue checks that the GitHub command line tool is logged in to the host the project's remote names, and to no other host, so a broken login elsewhere does not count. A check that fails without the tool saying it is not logged in, such as a timeout reaching GitHub, is waited out like any step that cannot reach GitHub, and nobody is asked to log in. The tool's own answer that it is not logged in stops the queue only when two passes in a row get it, because the tool gives the same answer when a request about its login fails on the way. The memory of the first answer is kept in the running process only, so after a restart the queue asks once more before it stops. (driver code)
5. The worker's code is about 96 KiB; only its first half was read for this description, so rules about the review stage and the checks stage beyond what its opening account says rest on the code map.
