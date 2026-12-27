---
id: merge-queue-landing-through-github
kind: design
title: 'Merge queue: landing through GitHub'
supports:
    - v1-goals
    - milestone-goals
covers:
    - internal/orchestrator/mergequeueforgechecks.go
    - internal/orchestrator/mergequeueforgefailure.go
    - internal/orchestrator/mergequeueforgewait.go
    - internal/orchestrator/mergequeuegithubwait.go
    - internal/orchestrator/forgererun.go
    - internal/readmodel/mergequeueforgechecks.go
    - internal/publish/queuecapability.go
    - internal/queuemode
checked_at: 7945cd9feeaa5ce2d9293c12413a572551c7c55d
built: partly built
parent: merge-queue
status: active
revision: 5
changed:
    action: amended
    by: architect
    at: 2026-12-27T05:06:12.920941Z
    reason: Document tree piece 4, landing, ordering and releases (yoyodyne-3wiii). The section said the draft pull request rules were not built; they landed on December 18 with the moved-main watch and the doctor check for the up to date requirement. Since the last check, the push for GitHub's checks also waits out GitHub, the hold keeps a failed protection read, and a forge failure keeps the failing tests' lines. Build piece 6 and the trial's piece are still not built. Checked against main 7945cd9f.
approved:
    policy: approvals.designs
    revision: 5
    by: harness
    at: 2026-12-27T05:06:12.920941Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7291, for document-7291.1 under the automatic approval policy
---
# Purpose

Part of: overview > merge-queue

This design holds the rules for a merge queue candidate that lands through a GitHub pull request: how its pull request is kept from being merged early, what happens when `main` moves after it was sent, when GitHub's required checks stand as the queue's full check, and why GitHub's own merge queue is not used. It serves the same goals as [the merge queue design](merge-queue-design.md): integrating successful work automatically, and the milestone goal that measures useful software per hour of the owner's attention ([milestone goals](../product/milestone-goals.md)).

The text below was moved from the queue's earlier design, integration through a merge queue, on December 7, 2026, when that design was split because it was over the size a document may be (yoyodyne-0w8p). Every rule is as it was there. On December 15, 2026 that design and three others were merged into [the merge queue design](merge-queue-design.md), under merging the merge queue designs into one (yoyodyne-lssw.3), and the references here now name the merged design.

Everything else about the queue, including the order it takes entries in, how a candidate is built and checked, a candidate whose files are identical to the approved head, a candidate of several entries, and merging with the switch off, is in [the merge queue design](merge-queue-design.md). The build pieces for reading GitHub's required checks described below are listed in that section, and are on main, as the last section of this design says.

# A candidate's pull request cannot be merged before the harness is done

On November 18, 2026 the reviewer reported that a candidate's pull request was opened ready to merge while its review was still running, so anyone with merge rights could land it before the harness's review and checks finished (yoyodyne-ifd.429.224). Where landing goes through a pull request, these rules close that path:

- **It opens as a draft.** The harness opens every candidate's pull request as a draft. GitHub refuses to merge a draft, so nobody can merge it early. GitHub's required checks still run on a draft, so the wait for them is unchanged.
- **The harness marks it ready, and only then.** The harness marks the pull request ready for review only when the reviewer has approved this exact candidate, or that approval was reused because its files are identical as section 7.4 of [the merge queue design](merge-queue-design.md) says, and every required check has passed on its exact commit, as that design and the section on GitHub's required checks below require. It marks it ready and asks GitHub to merge it in one step, naming the candidate commit. No person is ever asked to mark it ready.
- **An outage is waited out.** Marking ready and merging are retried through a GitHub outage exactly as the queue's merge step is, and the entry is never handed back for an outage. If GitHub refuses the merge because a required check on the same commit is running again, the harness waits for it as for any check on that commit, and spends no repair.
- **It goes back to draft before anything changes.** Before the harness pushes a new generation to a candidate's pull request, and when it withdraws an entry, it first returns the pull request to draft and confirms GitHub shows it as a draft. Withdrawal also disables merging when ready and removes the entry from the queue, as before. An approval therefore never covers a commit whose files it did not judge.
- **A person's merge.** A person with merge rights may merge a candidate the harness has marked ready. The harness follows that landing exactly as it follows its own: it confirms the merge commit's first parent and files as the section on GitHub's required checks below says, follows the result locally, and records the landing as merged by a person. If a candidate is merged when the harness had not marked it ready, it files a critical report naming the merge and whoever GitHub says merged it, because the landed revision may not be the one that was approved.

This repository's CI jobs must run on draft pull requests and must not start again on the same commit when it is marked ready. A job that skips drafts would leave a required check never started, which the section on GitHub's required checks below treats as a check to ask for once more and then replace with the full local checks. At main e4c9aa75, `.github/workflows/ci.yml` starts its jobs on GitHub's default pull request events, which include drafts and do not include being marked ready, so both already hold; the build piece below keeps them so.

Alternatives rejected: a label, because a label alone stops nobody merging; a branch protection rule, or a required status the harness posts, because each needs a repository setting that only a person can change, and the queue would stall on every candidate if that setting were missing or wrong; marking the pull request ready when review approves and then merging later, because a pull request ready while its checks still run could be merged before they pass.

Build work: one piece, built and checked on its own. Candidate pull requests open as drafts; the harness marks one ready and merges it in one step, retried through outages; it returns to draft before a push and on withdrawal; a merge the harness did not mark ready files a critical report; and this repository's workflows run on drafts and do not start again on being marked ready.

A reviewer can check:

- a candidate's pull request is a draft from the moment it opens until the harness marks it ready;
- the harness marks it ready only after the reviewer approved, or that approval was reused for identical files, and every required check passed on the candidate commit, and asks for the merge in the same step;
- a GitHub outage while marking ready or merging is waited out, and the entry is not handed back;
- a pull request ready for review is returned to draft before a new commit is pushed to it and when its entry is withdrawn;
- a person's merge of a ready candidate is confirmed and recorded like the harness's own merge;
- a merge of a candidate the harness had not marked ready files a critical report naming the merge;
- no repository setting is changed by the harness.

# When main moves after a candidate was sent to GitHub

On November 18 and 19, 2026 a candidate landed on `main` after another merge had already moved `main` past the candidate's recorded base, so it landed without being checked against that merge (yoyodyne-ifd.429.241). Each time the other merge was made by hand. The protection on `main` does not require a pull request to be up to date with `main`, so GitHub merged the candidate once its checks passed. Confirming the merge commit after landing finds this only once it has happened. These rules stop it before landing:

- **The merge is asked for once, at the moment it can be checked.** The harness never turns on merging when ready for a candidate. It asks GitHub to merge directly, holding the promotion lease, immediately after reading `main` and finding it still at the candidate's recorded base. If `main` has moved, it asks for no merge.
- **A moved main withdraws the candidate.** On every pass of the queue, and whenever the harness sees `main` move, each candidate pushed to GitHub and not yet landed whose recorded base is no longer the tip of `main` is withdrawn: its pull request returns to draft, as the section above says, any merging when ready is turned off, and a new candidate is built on `main` as it stands, with checks and review earned again. No repair attempt is charged, as for any movement of the target. The record names the commit `main` moved to.
- **GitHub's refusal counts as a moved main.** If GitHub refuses the merge because the branch is not up to date with `main`, the harness treats it exactly as a moved main above, and spends no repair.
- **The forge's own guard.** Between the harness reading `main` and GitHub merging there is still a moment in which another merge can land. Only GitHub can close it, by the protection on `main` requiring branches to be up to date before merging. That setting is a step only a person can take, and the harness never changes it. yoyo doctor reports it missing whatever execution.merge_queue says. The queue does not stop while the setting is missing, because the rules above leave only that moment, and confirming the merge commit after landing still files a critical report if a landing made in it differs from the candidate that was checked.

Alternatives rejected: relying only on the up to date setting, because a project that has not set it, or a setting changed later, would leave candidates landing unchecked with nothing in the harness noticing before the landing; relying only on confirming the merge commit after landing, because it finds the unchecked landing once it is already on `main`; stopping the queue until the setting is present, because every approved change would then wait on a setting only a person can change, while the rules above already close all but a moment.

Build work: two pieces, each built and checked on its own.

1. The merge step: no merging when ready for a candidate; the merge asked for directly under the promotion lease, only after reading `main` at the recorded base; GitHub's refusal for a branch not up to date treated as a moved main, with no repair spent.
2. Watching for a moved main: on every queue pass and on seeing `main` move, every pushed candidate not yet landed whose base is no longer the tip of `main` is returned to draft, has merging when ready turned off, and is rebuilt, with no repair charged and the new tip recorded; and yoyo doctor reports a missing up to date requirement whether the switch is on or off.

A reviewer can check:

- no candidate ever has merging when ready turned on;
- the merge is asked for only after a read of `main` that found it at the recorded base, under the promotion lease;
- a candidate pushed and not landed is returned to draft and rebuilt when `main` moves by any merge, a person's included, and no repair is charged;
- GitHub's refusal for a branch not up to date leads to a rebuild with no repair spent;
- yoyo doctor reports a missing up to date requirement with the switch on and with it off, and the harness changes no setting.

# GitHub's required checks as the queue's full check

Where the project has switched on checks on CI, as [section 1 of the checks design](checks-design.md#1-where-checks-run-the-switch-for-checks-on-ci) describes, GitHub's required checks run on every commit the harness pushes, including a queue candidate. Running the full local checks on that candidate as well would check the same commit twice. Under that switch, the required GitHub checks on the candidate commit stand as the queue's full check, but only when all of these hold:

- the harness itself read the check results for the exact candidate commit, not for the pull request's head or any other commit;
- every check the target branch requires passed; one missing, pending, failed or neutral counts as not passed;
- the digest of each workflow file the required checks ran from is recorded with the result, so a later reader can tell what ran;
- the target stayed at the candidate's recorded base from the push until the merge.

The local run then keeps only the quick checks GitHub does not run: formatting, vet, build, the tests that need macOS, and, while the target requires no race check of its own, the race check narrowed to what the candidate touches as [the race check on a merge candidate](checks-design.md#the-race-check-on-a-merge-candidate), in the checks design, describes.

The review runs beside the wait for GitHub's checks, and a failing required check stops the review. A required check that never started, was cancelled or was skipped is asked to run again once. If it still has not passed, the harness runs the full local checks on the candidate instead, records why, and spends no repair attempt.

After the merge, the harness confirms that the merge commit's first parent is the recorded base and that its files are exactly the candidate's. If either is not so, it files a critical report naming the merge, because the landed revision is then not the one that was checked.

This repository's CI jobs treat a pull request that changes only governed documents, Markdown under `docs/product`, `docs/designs`, `docs/decisions` or `docs/parts`, in one way: each job's first step checks the changed paths, the `race`, `vet`, `build` and `getting-started` jobs then end as passed, and the `test` job checks out the whole history, sets up Go and runs `make doccheck`, the tests the Makefile names as the ones that read the governed documents. A path filter on the workflow is not used, because GitHub then leaves a required check missing and the pull request can never merge.

On December 15, 2026 the operator's assistant asked whether a pull request of only documents could merge without the document tests ever passing (report 7c9b42ea). Until this rule it could. The harness runs `make doccheck` on a document's own run before pushing it, but that binds only changes the harness makes: a contributor's pull request, a person's merge of one, and a queue candidate whose document entries were each checked alone all passed every required job without the document tests running. Running `make doccheck` in the required `test` job closes every path at once, because every merge to `main` needs that job to pass on the commit being merged. It costs a clone and a Go setup on a change of only documents, far less than the full jobs.

The evidence stays bound to one exact commit, so [integration requires revision-bound evidence](../decisions/invariants/integration-requires-revision-bound-evidence.md) holds unchanged.

Alternatives rejected: accepting the checks on the pull request's head, because that head is not the candidate; keeping the full local run as well, because it checks the same commit twice and holds the queue for it; trusting a check GitHub skipped, because a skipped check proves nothing about the candidate. For changes of only documents: a separate required job for the document tests, because adding a required check is a repository setting only a person can change, and every candidate would wait while it was missing; relying on `make doccheck` on this machine alone, because it binds no change the harness did not make; running the whole of `make test` on documents, because the Makefile's doccheck target already names the tests that read them.

Build work: six pieces, each built and checked on its own. The first five are on main, as the last section of this design says; the sixth is not yet built.

1. Reading GitHub's required checks for the exact candidate commit, with the workflow file digests and the base recorded, and counting them as the full check only when every condition above holds.
2. Under checks on CI, the local run dropping to the quick checks, the review running beside the wait, and a failing required check stopping the review.
3. A required check never started, cancelled or skipped: one request to run it again, then the full local checks, with the reason recorded and no repair spent.
4. After a merge, confirming the first parent and the files, and the critical report when either differs.
5. This repository's CI workflow: each job's first step recognising a pull request that changes only documents, with no path filter.
6. This repository's `test` job, where its first step found a change of only documents, checking out the whole history, setting up Go and running `make doccheck` instead of passing at once; the other jobs still pass at once.

A reviewer can check:

- with checks on CI on, a candidate whose every required check passed on its exact commit, with workflow digests recorded and the target unmoved, lands with only the quick local checks run;
- a check read for the pull request's head, a missing, pending, failed or neutral required check, or a target that moved, does not count;
- a required check never started, cancelled or skipped is asked to run once more, then the full local checks run, the reason is recorded and no repair is spent;
- a merge whose first parent is not the recorded base, or whose files differ from the candidate's, files a critical report;
- a pull request changing only documents runs `make doccheck` in the `test` job and fails that job when a document test fails, passes the other jobs at once, and is never left with a required check missing.

## Why this way out of the slow queue

On November 16, 2026 the operator asked for three ways out of the slow merge queue to be weighed, one picked, and the pick tried for a few days (yoyodyne-ifd.429.199). The facts he was given: about 11 changes landed a day on GitHub's merge queue with the harness's replay (October 26 to November 7), and about 12 a day on the harness's own queue (November 9 to 15). About 50 approved entries had waited two days or more, and about 10 a day were handed back. GitHub's CI already runs the full make check on every pull request, in a median of 19 minutes. The harness's queue runs it again on this machine, one candidate at a time, in about 81 minutes, more than half of it the race check, beside developer runs.

The pick is this section: keep the harness's queue, and stop repeating GitHub's checks on this machine. It removes the 81 minute local step, which is the cost the facts point to, and keeps every rule the queue holds now: one candidate built by the harness, checks and an independent review bound to that exact commit, and one promotion at a time.

Rejected:

- **Going back to the setup before November 8,** with `execution.merge_queue` off and GitHub's merge queue required again. The replay path still runs the full checks on this machine before handing a change to GitHub, so the 81 minute step stays, and the record before November 8 shows no faster landing.
- **Handing approved changes straight to GitHub's merge queue with no check here.** GitHub builds its own combined commit and lands it, and the harness cannot bind its checks and review to that commit, as the section on GitHub's own merge queue below says. It would land a revision nobody's review judged, against [integration requires revision-bound evidence](../decisions/invariants/integration-requires-revision-bound-evidence.md).

## The trial on this repository

**What must have landed first.** The setting, off by default (yoyodyne-ifd.429.76.1); reading GitHub's required checks for the exact candidate commit, with workflow digests and the base recorded (yoyodyne-ifd.429.185); the quick local checks, with the review beside the wait (yoyodyne-ifd.429.186); CI results counting only for the exact candidate commit and shown to the reviewer (yoyodyne-ifd.429.76.7); and confirming the merge commit after landing (yoyodyne-ifd.429.187). Each lands with the setting off, so nothing about the queue changes until the switch.

**When the trial starts.** The trial starts with the landing of the change that turns the setting on for this repository (yoyodyne-ifd.429.76.8), and that change may land only once every piece above is on main and the check below has been made. The earlier change that turned checks on CI on in this repository's configuration, as [section 1 of the checks design](checks-design.md#1-where-checks-run-the-switch-for-checks-on-ci) shows it, does not start it. The reason: until confirming the merge commit is on main, a landing through GitHub whose revision differs from the one that was checked goes unnoticed, so a trial started earlier would count as successes landings that nobody confirmed.

**Checked once before the switch.** Changes have already landed through GitHub pull requests since checks on CI were turned on in this repository's configuration, without the merge commit being confirmed. Once confirming the merge commit is on main, it is run once over each of those landings. A landing whose merge commit's first parent is not its recorded base, or whose files differ from its candidate's, is filed as a critical report, and the switch waits until each such report is settled.

**The order of the switch.**

1. The builds above land, with the setting off.
2. The architect compares what this repository's CI jobs run with what the full local check runs, and records any test the local check runs that GitHub does not. Each one either joins the quick local checks or is named as a known gap before the trial starts. The list is below.
3. The operator's assistant confirms, on his direction, that the protection on `main` requires exactly the CI job names the harness reads, and that GitHub's own merge queue stays off for `main`, as the section on it below requires. Repository settings are changed only by a person, never by an agent.
4. The check of earlier landings above is made.
5. The change that turns the setting on for this repository (yoyodyne-ifd.429.76.8) lands. That landing starts the trial.
6. At the end, the architect records the result in this design.

**Step 2: what the full local check runs that GitHub does not.** Compared on November 18, 2026 from the Makefile and `.github/workflows/ci.yml` at main e4c9aa75, with the job and target names read again at main cdcd0559a79a on November 21. The full local check, `make check`, runs `fmtcheck`, `test`, `race` and `vet`. GitHub's required jobs `test`, `race` and `vet` run `make test`, `make race` and `make vet` on Ubuntu, and the `build` job runs `make fmtcheck` and `make build`, so every target of the full local check runs on GitHub too. What differs is the tests those targets run on each machine:

- **Tests only macOS runs.** The packages `make test-macos` names, and the test in `internal/beads` that runs the developer sandbox under `sandbox-exec`, run nothing on Ubuntu. They are already in the quick local checks and stay there.
- **Tests that need the tracker program.** Tests that skip where `bd` is not installed skip in GitHub's `test` and `race` jobs, which install no `bd`. The `getting-started` job installs it, but runs only the tracker conformance tests and the README's getting started walk, and is not a required check. This is a known gap for the trial; it is not moved into the quick local checks, because that would run the whole of `internal/beads` locally on every candidate. A build piece closes it: GitHub's `test` job installs the same pinned `bd` the `getting-started` job installs.
- **The dashboard render test.** It skips where Node is not installed, and `make test` prints whether it passed or skipped. Whether GitHub's Ubuntu machine has Node was not confirmed for this revision. The same build piece reads that line in one `test` job's output; if it says SKIP, the piece adds a step that installs Node to the `test` job, and until then the test is a known gap.

The `race` check is the same on both: each runs `make race` with no package list, so both skip only a change that is all documents, and GitHub's job fetches the whole history that comparison needs. The `getting-started` target, with `adoption` kept only as its old name until the project configuration names the new one, and the `codex-resume` target are not part of the full local check, so they are not gaps.

**What it measures,** each against the three days before the trial, read from the queue's own records of each choice and each landing:

- changes landed per day;
- the median time from approval to landing;
- the number of entries waiting two days or more;
- entries handed back, by cause: a real failure, a check that fails and then passes on the same commit, or a conflict;
- minutes per candidate, from being chosen to landing;
- any break on `main` from a change that passed GitHub's checks.

**How long.** Three working days or 40 landings, whichever comes later.

**When it switches back.** At once on a break on `main` that the full local check would have caught, including one in a test named above as a known gap; or when fewer than 11 changes land a day for two days running. Switching back is one configuration change, the setting off again, made by the operator's assistant on his direction. Nothing else changes back, because every other rule of the queue stays as it was.

**The entries already waiting.** They stay in the queue in the order section 3 of [the merge queue design](merge-queue-design.md) gives, and from the switch onward go through the new path. An entry whose candidate is being checked when the switch happens finishes in the way it started.

Build work: one piece, built and checked on its own. GitHub's `test` job installs the pinned `bd` the `getting-started` job installs, and the piece records from one `test` job's output whether the dashboard render test passed or skipped, adding a step that installs Node where it skipped.

A reviewer can check:

- with the setting off, the queue runs exactly as before, whatever has landed;
- the change that turns the setting on lands only after every piece above is on main, the earlier landings have been checked once, and the protection on `main` was confirmed;
- each earlier landing whose first parent or files differ is filed as a critical report;
- the step 2 list names every test the full local check runs that GitHub does not, each either in the quick local checks or named as a known gap;
- each figure above is read from the queue's records, not estimated;
- switching back needs only the setting turned off.

# Forge-native queue

The adapter must expose queue entry and group identity, exact target base, contributing heads, combined candidate commit, required checks and their configuration, independent approval evidence, queue timeout and confirmed landing identity. GitHub merge_group checks belong to the combined group commit, not the pull-request head. All-green grouping does not prove that configured harness checks and independent review occurred.

Use native mode only when those requirements are enforced before landing. Otherwise select the harness-run queue before admission and report why native mode is unsupported. If neither mode can satisfy repository protection, retain an actionable hold rather than bypassing it. A native queue timeout is recorded from the forge's actual policy; the reported sixty-minute setting is evidence about this repository, not a universal constant.

# GitHub's own merge queue

No adapter today meets the requirements in Forge-native queue for GitHub's own merge queue: GitHub builds its own combined commit and lands it, and the harness cannot bind its configured checks and an independent review to that commit. So with execution.merge_queue true, the target branch must not require GitHub's merge queue.

With the switch on, the harness reads the target branch's protection before it admits anything. If that protection requires GitHub's merge queue, or the protection cannot be read, the harness:

- does not run in queue mode for that repository and target, and admits nothing to its queue;
- holds every change waiting to be admitted, and the hold names the setting that caused it: the branch rule that requires GitHub's merge queue, or the protection read that failed and why;
- never falls back to replay for those changes while the switch is on, because the operator chose the queue by that switch, and replay would land work through the path they turned off;
- files one report for the repository and target when the condition is first found, and no further report until it has cleared and been found again;
- never changes repository settings itself. Removing the requirement, or granting the access the read needs, is for a person.

The hold lifts by itself at the first later read that finds the protection readable and GitHub's merge queue not required; the waiting changes are then admitted in the order they were approved. Changes already admitted before the condition appeared are not landed while it stands: their candidates wait with their checks and reviews kept, and checks the target has since moved past are run again as usual.

Alternatives rejected: running the harness queue and then handing its candidate to GitHub's queue, because GitHub regroups and lands a commit no harness check or review judged; falling back to replay without saying so, because it overrides the one switch the operator set; changing branch protection, because no agent may change repository settings.

A reviewer can check:

- switch on and the target requires GitHub's merge queue: nothing is admitted, each waiting change is held with the setting named, exactly one report is filed, no change is replayed, and no repository setting is changed;
- switch on and the protection cannot be read: the same, with the failed read named;
- the requirement removed: the next read lifts the hold and the waiting changes are admitted in approval order;
- an admitted change whose candidate waits while the condition stands: it is not landed, and its checks run again if the target moved.

# What is built

Checked against main 7945cd9f on December 26, 2026.

Built:

- The direct merge after reading `main` at the candidate's recorded base, under the promotion lease, and GitHub's refusal for a branch not up to date handled as a moved main.
- Watching for a moved main (yoyodyne-ifd.429.243): every candidate pushed to GitHub and not yet landed whose base is no longer the tip of `main` goes back to draft and is rebuilt, with no repair charged. yoyo doctor reports a missing requirement that branches be up to date before merging, in `internal/doctor/uptodate.go`, whether the switch is on or off.
- The draft pull request rules (yoyodyne-ifd.429.233), in `internal/orchestrator/mergequeuedrafts.go`. Both places that open a candidate's pull request, `internal/orchestrator/mergequeuepromotion.go` and `internal/orchestrator/mergequeuequick.go`, open it as a draft. The harness marks it ready only in the step that merges it, returns it to draft before pushing a new commit to it, and files a critical report when somebody merges a candidate the harness had not marked ready.
- Reading GitHub's required checks for the exact candidate commit, with the one request to run again a check that never started, and confirming the merge commit after landing.
- The refusal of queue mode where the target requires GitHub's own merge queue or its protection cannot be read. Since December 23 the hold also keeps the failed read itself, so a hold that stands on a read that did not come back is told apart from one that stands on what GitHub answered (yoyodyne-2c4zr, in `internal/queuemode/queuemode.go`).
- Waiting out GitHub while pushing a candidate for GitHub's checks before review (yoyodyne-716p, December 24). Reading the candidate branch, returning its pull request to draft, the push and opening the pull request are waited out on the same intervals as marking ready and merging. The entry is neither handed back nor charged a repair, the wait is kept on the candidate's own record, and a long wait files the same one warning for the development manager. This carries the rule in the first section, that a GitHub outage is waited out, to the push before review.
- When GitHub's checks fail a candidate, the hand-back keeps the failing tests' own lines from the job's log followed by the end of the log, with secrets removed, in `internal/orchestrator/mergequeueforgefailure.go`.
- Each CI job's first step recognising a pull request that changes only documents, with no path filter (build piece 5 of the section on GitHub's required checks). The `test` and `race` jobs' time limits sit above the longest one package's tests may run, and a test fails if either falls below it (yoyodyne-ifd.429.281).

Not built:

- Build piece 6 of the section on GitHub's required checks. At main 7945cd9f the `test` job in `.github/workflows/ci.yml` still ends as passed on a change of only documents; it does not run `make doccheck`.
- The trial's build piece. At main 7945cd9f `.github/workflows/ci.yml` still installs `bd` only in the `getting-started` job, not in the `test` job.

The rest of this design's text was copied from the queue's earlier design, integration through a merge queue, at main 54173112, read whole; that design's evidence notes were not carried here or into [the merge queue design](merge-queue-design.md).
