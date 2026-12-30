---
id: waiting-out-failures
kind: design
title: 'Stopped runs: what is waited out, what is an answer, and the rerun of a failure in tests a change does not touch'
supports:
    - v1-goals
covers:
    - internal/recovery
    - internal/orchestrator/forgewait.go
checked_at: db32fff3b8328e46fbe748d20ae578d350b370c5
built: partly built
parent: stopped-runs-design
status: active
revision: 6
changed:
    action: amended
    by: architect
    at: 2026-12-30T23:02:06.091839Z
    reason: 'The work on out-of-date built marks (yoyodyne-hczrn): this design said in three places that a check the harness stopped, because its run held too many processes, was not yet treated as the change''s failure. The first piece of that work (yoyodyne-2hhyz) is on main and does so, read at db32fff3b. The three places now say it is built, name where, and say that only a run''s checks are watched. No rule changes.'
approved:
    policy: approvals.designs
    revision: 6
    by: harness
    at: 2026-12-30T23:02:06.091839Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 197, for document-197.1 under the automatic approval policy
---
# What is waited out, and the rerun of untouched tests

Part of: overview > stopped-runs > stopped-runs-design

This design holds the rules on waiting and trying again that were split out of [the stopped runs design](stopped-runs-design.md), which had passed its size limit: which failures the harness waits out instead of stopping a run, the single rerun of a check failure confined to tests the change does not touch, and the reruns of a check that failed because the machine could not start a program. The first two were moved unchanged from that design as it stood at main 20d6ba39, apart from the section numbers. Later revisions corrected what is built, added the ruling of December 25, 2026 on forge and remote commands that ended without an answer, and added the ruling of December 28, 2026 on a machine that cannot start a program. Everything else about a stopped run, from the stop itself to carrying out the development manager's decision, stays in the parent.

It serves the autonomy goal, and the operator's standing rules that the harness never fails outright on anything that can recover, and that a run is never killed for a flaky network or a sleeping laptop.

## What is built and what is not

Read at main 958923689 on December 27, 2026, except two entries: the one on a machine that could not start a program, read on December 28, 2026 in the change that builds it, at commit 17495eb7c, and the one on a check the harness stopped, read at main db32fff3b on December 30, 2026.

Built:

- The waits out of dropped connections, with their closed list of phrases and the recovery series, in `internal/recovery`. A forge outage gives the promotion lease back before it waits, in `internal/orchestrator/forgewait.go`.
- The provider boundary's window of thirty minutes, `ProviderWindow` in `internal/recovery/recovery.go`.
- The limit of fifteen minutes on waits taken while holding the promotion lease, with the lease given back and the boundary's state recorded on the run, in `internal/orchestrator/leasewait.go`.
- The two reruns of a check stopped by its time limit, and the single rerun of a failure confined to untouched tests on the same candidate commit.
- The run on the base commit after those tests fail again, in a checkout made for it and removed afterwards, with its stop and its warning reports, in `internal/orchestrator/untouchedbase.go` (yoyodyne-ifd.429.87.3).
- The count across runs of tests that failed and then passed, and its dashboard entry, in `internal/readmodel/rerunpassedtests.go` (yoyodyne-ifd.429.87.4).
- At the merge step, asking the forge once to run failing jobs again when they failed only in tests the change does not touch, in `internal/orchestrator/forgererun.go` (yoyodyne-ifd.429.87.7).
- The shared description of how a command ended, in `internal/execution/ending.go` (yoyodyne-4ia).
- Running a check again when it failed because [the machine could not start a program](#a-check-that-failed-because-the-machine-could-not-start-a-program), for a run's checks and the merge queue's (yoyodyne-6878g). The machine is read in `internal/execution/machineroom.go`, the failure is recognised in `internal/checks/machineshort.go`, and the waits and reruns are in `internal/orchestrator/machineshort.go` and `internal/orchestrator/mergequeuemachine.go`.
- The exception to that rule for a check the harness itself stopped because its run held too many processes (yoyodyne-2hhyz). The check is stopped in `internal/execution/runwatch.go`, and judged the change's failure in `internal/checks/runner.go`.

Not built:

- Recognising how a forge or remote command ended by a typed value rather than by its words (yoyodyne-of9si). Until it is built, those endings are waited out because the shared description's exact words are on the list of recoverable phrases. Section 1 says how long that stands.
- The same rerun of untouched tests for a check that fails on CI before review.

## 1. What is waited out, and what is an answer

Every failure where the harness meets somebody else's system is one of three things, decided by one question: would the identical request, made again later, get a different answer for no reason of ours?

- **Recoverable:** yes. A connection reset, a transport drop, a store too busy to answer, an error on the server's side that is not an answer about the request. It is waited out on the recovery series and asked again inside the boundary's window, with every wait recorded before it is taken.
- **An answer:** no. A verdict, a failing check, a refused protected path, a conflict, an authentication refusal, a protection rule unmet, any 4xx, a merge method forbidden. It goes at once to the party whose answer it is and is never retried.
- **Ambiguous:** the request may have taken effect and nothing said so, such as a push or a merge that timed out after it was sent. It is never retried blind: the harness reads the state it would have changed and adopts what it finds, or retries a request that is safe to repeat by construction. Every request that changes a remote is a compare and swap or is pinned to a commit.

A failure whose class the harness does not recognise is an answer and is reported, never retried. The recoverable set is small and listed for each boundary; widening it is a change to this design.

The pauses run 1, 1, 2, 3, 5, 8 seconds and so on, never more than thirty minutes. None of this is configurable: it measures how long a connection takes to come back, which is the same for every project. A refused credential is never waited out, whatever the connection said after it.

### The boundaries

- **The AI provider.** Recoverable: a connection closed partway through a response, a transport error, an `api_error` with a 5xx status other than 529, and a stream that ended an invocation twice. Each is reissued in the same session under `execution.transient_relaunches_before_blocking`. Past that, only a plainly dropped connection goes on to the recovery series, inside a window of thirty minutes, because every reissue is a full paid invocation. A usage limit, an overload and an unauthenticated or unreachable provider keep their own waits. Answers: a 4xx other than the authentication refusal, a stream the harness cannot read, and a stop the harness made for a stall or a spent budget, which owes a continuation rather than a retry.
- **The forge and the remote:** the push, the pull request, the remote target read, the merge and its confirmation, the remote branch deleted, the catch up. Recoverable: transport failures, 5xx answers, a rate limit naming when to ask again, and a command that ended without an answer as the next subsection rules. Each keeps a window of two hours. When the harness finds the forge itself unreachable, it gives the promotion lease back before waiting, the run holds no developer slot while it waits, and the wait has no limit, because a network that is down is waited out and never ends a run. That is built in `internal/orchestrator/forgewait.go` and stands.
- **The tracker.** Recoverable: the tracker's command killed under load, a lock that timed out, a listing that did not return. Answers: a refusal by content. A run's read between two steps parks the run when its window is spent, rather than ending it; a dispatch's read before any run exists refuses the dispatch. A conversation's calls share one window for each operator message.
- **Local Git.** A command the harness's own budget ended was refused from outside the work and is not retried in place: a replay it killed is recorded as an integration stop the resume picks up, and a checkout it killed is refused with nothing charged. A conflict is an answer, with both sides kept.
- **The checks and the review.** A failing check and a repair verdict are answers to the developer and are never retried, except for the two rules in section 2. A check stopped by its own time limit or the stage's limit did not finish, so it is neither a pass nor a failure and earns no credit. It is run again from the start on the same candidate commit at most twice, and the first run and both reruns together take at most three times its limit. Each rerun is recorded before it starts, a restart never resets the count, scaling the limit for machine load adds no reruns, and a new candidate commit starts again. When either bound is spent, the change is kept, nothing is charged, and the run stops outside the work. A reviewer invocation the provider killed is the provider boundary.

### A forge or remote command that ended without an answer

Ruled December 25, 2026 (yoyodyne-2n6m9), for the endings that the shared description of how a command ended tells apart (yoyodyne-4ia). It applies to the forge and remote boundary only: every `gh` command, and every Git command that speaks to the remote, such as a push, a fetch or a read of a remote branch. The tracker, local Git, the checks and the AI provider keep their own rules above.

| How the command ended | Waited out? | What happens |
| --- | --- | --- |
| Killed by a signal | Yes | As a connection that dropped partway: the recovery series inside the boundary's window of two hours, and at the merge step the wait in place with the lease given back. |
| Stopped by its own time limit | Yes | The same as killed. |
| Ended with no exit code and no signal the harness could read | Yes | The same as killed. |
| Cancelled | Yes, while the run goes on | The same as killed, and the wait ends as every wait does when the run's own context ends, so a cancellation that came from the operator stopping the run, or from the process hosting it ending, is never asked again. |
| Could not start | No | The run stops outside the work with its change kept and nothing charged, and is held for the development manager, naming the command and the error (yoyodyne-4ia, point 2). |
| Exited with a code | As before | What it printed decides, by the closed lists of `internal/recovery`. |

Why. In the first four nothing judged the work: no exit code means the forge's answer, if there was one, never reached the harness. Their usual causes are the machine sleeping, a connection that hung until the command's own limit ended it, and the harness's own processes being ended for a restart, and the operator's rule is that none of those ends a run. These four endings were already waited out before yoyodyne-4ia, because their record read `failed with exit code -1:` and that phrase is on the recoverable list for the tracker's sake; this ruling makes it deliberate rather than a side effect of wording. A command that could not start is about the machine, such as a missing `gh` binary or a sandbox that refused to start it, and waiting two hours does not change either; the development manager's decision on a stopped run, a re-run, is what moves it.

These endings are recoverable but not unreachable. The request may have reached the forge before the command ended, so the rule above for a request that may have taken effect applies, and none of them takes the path for a forge that could not be reached at all, which asks a step again with nothing read first. Every step at this boundary already reads before it writes or is pinned to a commit: opening a pull request first finds the branch's existing one, closing one first reads its state, a push is a compare and swap, and a merge names the head commit. A new forge write added to these waits must be one of those two kinds.

How they are to be recognised: by a typed value, never by the words. The shared description returns, on the error a forge or remote caller records, a value saying how the command ended that `internal/recovery` reads with `errors.As`. `recovery.Recoverable` answers yes for killed, timed out, unreadable and cancelled, and no for could not start, before it reads any text. The words are for people and may change without changing what is retried. Only the forge and remote callers carry this value on what they return: a check's or a provider's ending is never wrapped this way, so a check stopped by its time limit stays under the checks' own rule. The phrases `failed with status cancelled` and `exit code -1:` stay on the list until the tracker's client records its failures through the shared description too, because the tracker's killed commands are waited out on them today.

**What stands until then.** Ruled December 27, 2026, on the reviewer's report that the code and this design disagreed. The shared description landed before the typed value, and kept these waits by adding its own exact words to the list of recoverable phrases in `internal/recovery/recovery.go`. That stopgap stands until the typed value is built (yoyodyne-of9si), and no longer. Taking the words off sooner would end runs for a killed or timed-out command, which the operator's rule forbids. While it stands:

- the test `TestTheSharedEndingsOfAKilledCommandAreStillWaitedOut` stays, because it fails when the description's words and the list drift apart;
- no other wording of an ending is added to the list;
- the change that builds the typed value removes those words from the list in the same change.

### What a retry may never do

- **Promote twice.** Promotion is a compare and swap onto the exact commit the harness made, and a merge is pinned to that commit and confirmed by finding it on the target branch. A retry that finds the target moved is a lost race: it is replayed onto the target branch as it stands then, never forced, and a merge the forge already made is never asked again.
- **Spend twice.** Every wait is recorded before it is taken, every budget committed before it is spent, and a process that dies partway through a wait comes back to the window it had spent.
- **Hold a shared lease through an outage.** The check before the merge and the merge request stay together under the target branch's promotion lease. A promotion waits at most fifteen minutes for its turn at the lease. Waits taken while holding the lease are limited to fifteen minutes in total across every boundary of one promotion; past that the holder gives the lease back with the boundary's state recorded (a merge asked and unconfirmed, a confirmation not made, a branch not deleted, a catch up owed), and reconciliation asks each again under the lease. A forge outage gives the lease back before waiting, so it needs no limit.

### What a spent window produces

Never a silent failure. A window that runs out produces what the boundary would have produced on an answer, with the attempts and the time in front of it: an unfinished publication on the item, a blocker naming the provider's last message, a parked run naming the read it could not make, or a refused dispatch naming the store. The escalation names the failure, the boundary, the attempts and the window, so a person knows the network was retried and for how long. A run stopped this way is a stop outside the work.

## 2. A check that fails only in tests the change does not touch

Ruled on October 19, 2026 for running such a failure once more before a repair attempt is spent (yoyodyne-ifd.429.86). A test that fails only when the machine is busy is a fault in that test, fixed by its own work; this rule stops it spending a change's repair attempts meanwhile, without ever letting a real failure through.

**Which tests a change touches.** Each failing test must be named with its file, by the reading of the check's output that the project declares. Where any failing test cannot be named with its file, the failure is an ordinary failed check. A failing test is touched when its own file changed, or when any changed path is in its directory; a deleted file counts, and a renamed file counts under both paths. Where the project declares the analyser described in [narrowing a run's checks to what its change touches](checks-design.md#4-narrowing-a-runs-checks-to-what-its-change-touches) and it returns complete evidence, a test in a directory it lists as affected is touched too; the analyser only adds. A failure is confined to untouched tests only when every failing test is untouched and there are at most five.

**What the harness does.**

1. It runs only the failing tests again, once, on the same candidate commit, under the check's own limit, recorded before it starts.
2. If all pass, the check counts as passed. Both results are kept, and nothing is charged.
3. If any fails again, it runs those tests once on the base commit the candidate was built on, in a checkout made for that run and removed afterwards, recorded before it starts. If they pass there, the failure is the change's: the developer is handed an ordinary failed check with the output of both failures, and one repair attempt is spent. If they fail there too, the change is not integrated, is kept, spends nothing, and the run stops outside the work, recorded as failing on the base (`runstate.StopBaseFailing`); the harness files one warning report for each test, for the development manager, naming the test and the base commit.
4. If the rerun or the base run is stopped by its time limit or cannot start, the first failure stands as an ordinary failed check. A rerun or a base run that fails because the machine was short of processes or memory follows the rule in the next subsection instead.

Each check stage gets at most one such rerun for each candidate commit, at every stage that runs checks on this machine. The two reruns of a check stopped by its time limit are a separate allowance. Exactly one rerun, never more: a test that passes one time in three would land a real fault if run until it passed.

Nothing is hidden. The reviewer's evidence lists every test that failed and then passed, with the first output. The merge candidate is still checked in full before it lands, and CI still runs whole. The read model counts, for each test, how often it failed and then passed; a test seen three times in seven days is shown on the dashboard as needing attention, owned by the development manager, until seven days pass without it happening again. Where the full checks run on CI, a failure confined to untouched tests may be run again once through the forge adapter where it can ask for failed jobs to run again. That is built at the merge step, and is not built for a check that fails on CI before review.

### A check that failed because the machine could not start a program

Ruled December 28, 2026, for running such a check again at no cost to the change, and built by yoyodyne-6878g. This is the second exception to the rule that a failing check is never retried.

**Which checks it covers.** A developer run's checks before review and before landing, with the reruns above of tests the change does not touch and their run on the base commit; and the merge queue's checks, with the check it runs on the target branch to find out whose a failure is. On the target branch such a failure says nothing about the branch, so no work item is filed saying the branch is broken.

It does not cover the checks and tests of the environments a work item names, the checks run after a change lands, the regular run on the main branch, or the checks on a merge that brings a team's branch into the target branch. Those are judged on how they ended and what they printed, and one the machine could not start at all counts as not having run. Whether main's checks and an item's environment checks follow this rule is its own work (yoyodyne-v7q8m). A forge or remote command that could not start keeps the rule in section 1.

**What happened.** On the afternoon of December 28 another run left about 9,700 processes going, against a limit of 10,666 for one user. A check of the page of every work item (yoyodyne-8a8zs.1) failed with "fork/exec ... git: resource temporarily unavailable", was tried again within a second, failed the same way, and cost the change a repair attempt. A check of the run on where a full test suite is run (yoyodyne-nmdv1) failed with "fork: Resource temporarily unavailable". Both checks passed once the processes were gone.

**How it is recognised.** Two signs are needed together:

1. **The words.** A line of the check's output holds, anywhere in it and ignoring case, "resource temporarily unavailable" or "cannot allocate memory", and the same line holds "fork". This list is closed. Where the machine could not start even the check's own shell, the check prints nothing, and the error that refused the shell is read as that line.
2. **The state of the machine.** The harness itself read the machine as short, once when the first such line reached it, or once when the check ended. Either reading is enough, because the shortage can pass before the check ends, and a test runner can hold a line back until its test is over. For a shell that could not be started, the first reading must show it. Short of processes means the user's processes number at least four fifths of the machine's limit for one user. On macOS that limit is the lower of the one for the user and the harness's own; on Linux threads are counted, because the limit there counts them. Short of memory means the operating system says so: on macOS its memory pressure level is critical, and on Linux less than one twentieth of the memory is available. The count of free pages is not used on macOS, because it is low on a healthy machine.

The harness reads both from the operating system's own records and starts no program to do it, since no program may be able to start. A reading that cannot be made is not a sign of shortage. With the words alone, the check is judged as any other. With both signs, the check is the machine's failure even where its output names failing tests, and this rule is applied before the rule for untouched tests.

**Unless the change filled the machine.** There are two exceptions, and in both the failure is the change's:

- **The check held most of the processes.** The machine was short of processes, and more than half of the user's processes at that reading belonged to the check. It goes to the developer as an ordinary failed check, with the number of processes the check held and the machine's limit. A check's processes are those in its process group and those they started. For a run's check, they also include every process carrying the run's identifier, as [stopping every process a run started](stopping-what-a-run-started.md) describes. A shortage of memory is never judged the change's by this rule: the harness does not measure what memory each process holds.
- **The harness stopped the check because its run held too many processes,** as [the design for one run using up the machine's processes](stopping-a-runaway-command.md) says. That holds whatever the output says, whatever the machine's reading was, and however small a share of the processes the check held, because the harness knows why the check failed. It is built (yoyodyne-2hhyz). Only a run's checks can be stopped this way: the merge queue's checks belong to no run, and nothing counts their processes against a limit.

**What the harness does.**

1. It records the failure, its output and both readings, and says on the run's record and card: the machine could not start programs, so this check will run again. No repair attempt or review round is spent, and the developer is asked for nothing.
2. It waits 5, 8, 13, 21, 34 and 55 seconds, then a minute each time. After each wait it reads the machine, and goes on once the machine is no longer short and a trial start of a small program succeeds. The run keeps its developer slot. The check holds no place among the heavy checks, and the wait counts against neither the check's time limit nor the stage's.
3. It runs the same check again from the start on the same candidate commit, recorded before it starts. A pass is a pass. Any other failure is judged by its own rules. The machine's failure again starts at step 1.
4. The waits for one check on one candidate commit come to at most fifteen minutes in all, and it is run again at most three times. A restart comes back to what was already spent.
5. When either bound is spent, the run stops outside the work with a cause of its own, `machine-could-not-start-programs`. The change is kept, nothing is charged, and the development manager is told. The stop does not count toward the hold on new work, as [section 4 of the stopped runs design](stopped-runs-design.md#4-step-1-the-run-stops) lists.

The run never goes on to review on such a check, even where other checks passed. In that it differs from a check that says it could not run, which lets a change go on beside a check that did.

**In the merge queue.** A candidate's check follows steps 1 to 4, and its entries keep their places meanwhile.

- **While a candidate waits, nothing is checked ahead of it.** A check already running on the next entry's candidate is stopped as the wait begins. One the machine fails on a candidate checked ahead is recorded and left until the queue reaches that entry: it spends no waiting time, holds nothing and tells nobody.
- **When the fifteen minutes are spent, the hold belongs to the whole queue for that target branch,** not to the entry that was waiting. The queue builds, checks and reviews no candidate, whichever entry is first by then and even where the target branch has moved, until the machine is no longer short and a trial start succeeds. The entries keep their places, and the development manager is told once for the hold.
- **When the three reruns are spent,** the entry is withdrawn with its change kept, a report naming the check and no repair spent, as [the merge queue design](merge-queue-design.md#73-checks-ended-by-the-machine-and-restarts) says of a check the machine ended twice.

The change is never handed back to its developer for the machine's failure.

**Rejected for this rule.** Judging by the words alone, because a test may print them about something it did itself, and a change could then avoid its own failure. Reading the machine only when the check ends, because the shortage may be over by then. Treating the check as one that could not run, because the change could then go to review without it. Running it again at once, because that is what failed on December 28. Reruns without a limit, because each one is a whole check. Keeping the queue's hold on one entry, because a moved target branch or a different first entry would then start checks on a machine with no room, and tell the development manager again.

## Build pieces not yet built

Each piece carries a test that walks its step from the failure to the checked outcome in a test home. Turning them into work items is the development manager's.

1. **How a forge or remote command ended, read by type** (yoyodyne-of9si, which earlier revisions called piece 2). The shared description of how a command ended returns a value `internal/recovery` reads with `errors.As`; the forge and remote callers in `internal/publish` and `internal/gitworktree` carry it on the errors they return; `recovery.Recoverable` answers from it as the table in section 1 says; and the shared description's words leave the list of recoverable phrases. Tests: a `gh` command and a remote Git command, each killed and each stopped by its time limit, are waited out and land once the next try succeeds; a cancelled one stops waiting when the run's context ends; one that could not start is held for the development manager with nothing charged; a check stopped by its time limit is unaffected. Expected 150 to 300 changed lines. It stands alone, because the change it was to be combined with (yoyodyne-4ia) has landed.
2. **The rerun for a check that fails on CI before review,** through the forge adapter, once for each candidate commit and recorded before it is asked for. Expected about 300 changed lines.

## Rejected

- Running every failed check whole again, rerunning touched tests, more than one rerun of a failure confined to untouched tests, or a list of tests to skip.
- Making the pauses or windows configurable: they measure how long a connection takes to come back, which is the same for every project.
- Waiting out a forge or remote command that could not start. Its usual causes do not pass with time, and two hours of waiting would only delay the development manager's decision.
- Recognising how a command ended by the shared description's words for good. It works until somebody rewords a message, and then the only thing that says retries stopped is one test beside the list. It is allowed only as the stopgap section 1 limits.
- Removing that stopgap before the typed value is built. Runs would again be ended by a sleeping machine or a hung connection.
- Treating a killed or timed-out forge command as one that never reached the forge. The request may have arrived, so it is asked again only through steps that read first or are pinned to a commit.

## How a reviewer checks it

- No merge is asked twice, and no lease is held through an outage past fifteen minutes.
- A failure the harness does not recognise is reported and never retried.
- Once the typed value is built, a killed, timed-out, unreadable or cancelled forge or remote command is waited out by its typed ending, not by its words, and the shared description's words are gone from the list; one that could not start is held for the development manager; a check's or a provider's ending is not read this way.
- A failure confined to untouched tests is rerun once, on the same commit, recorded before it starts; a restart never grants a second.
- A check of a run or of the merge queue is judged the machine's failure only on both signs, the words and the harness's own reading; it is run again at most three times with at most fifteen minutes of waiting, across restarts; no repair attempt is spent; the change never goes to review on it; and a check that held more than half of the user's processes is handed back as the change's failure.
- A check the harness stopped because its run held too many processes is handed back as the change's failure, with no wait and no rerun, even on a machine read as short.
- While a merge queue candidate waits for the machine, nothing is checked ahead. While the queue is held for the machine, no candidate is built, checked or reviewed, even after the target branch moves or another entry comes first, and one report is filed.
- The merge candidate is still checked in full before it lands.
