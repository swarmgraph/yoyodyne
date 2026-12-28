---
id: waiting-out-failures
kind: design
title: 'Stopped runs: what is waited out, what is an answer, and the rerun of a failure in tests a change does not touch'
supports:
    - v1-goals
covers:
    - internal/recovery
    - internal/orchestrator/forgewait.go
checked_at: bd36f0f472f0952089738ba4bec39991b6d22db3
built: partly built
parent: stopped-runs-design
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-28T02:00:44.467575Z
    reason: 'Document tree piece 8 (yoyodyne-g8qbj) and reviewer report e3383f57. Read at main 958923689: the run on the base commit (yoyodyne-ifd.429.87.3) and the count of tests that failed and then passed (yoyodyne-ifd.429.87.4) are built, so both leave the not-built list and the build pieces. Rules that the words the shared description added to the recoverable list are a stopgap that stands only until the typed reading (yoyodyne-of9si) lands, which removes them, and that piece now stands alone because yoyodyne-4ia landed without it. Says which half of the rerun through the forge is built.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-28T02:00:44.467575Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7430, for document-7430.1 under the automatic approval policy
---
# What is waited out, and the rerun of untouched tests

Part of: overview > stopped-runs > stopped-runs-design

This design holds two sections split out of [the stopped runs design](stopped-runs-design.md), which had passed its size limit: which failures the harness waits out instead of stopping a run, and the single rerun of a check failure confined to tests the change does not touch. The text was moved unchanged from that design as it stood at main 20d6ba39, apart from the section numbers. Later revisions corrected what is built and added the ruling of December 25, 2026 on forge and remote commands that ended without an answer. Everything else about a stopped run, from the stop itself to carrying out the development manager's decision, stays in the parent.

It serves the autonomy goal, and the operator's standing rules that the harness never fails outright on anything that can recover, and that a run is never killed for a flaky network or a sleeping laptop.

## What is built and what is not

Read at main 958923689 on December 27, 2026.

Built:

- The waits out of dropped connections, with their closed list of phrases and the recovery series, in `internal/recovery`. A forge outage gives the promotion lease back before it waits, in `internal/orchestrator/forgewait.go`.
- The provider boundary's window of thirty minutes, `ProviderWindow` in `internal/recovery/recovery.go`.
- The limit of fifteen minutes on waits taken while holding the promotion lease, with the lease given back and the boundary's state recorded on the run, in `internal/orchestrator/leasewait.go`.
- The two reruns of a check stopped by its time limit, and the single rerun of a failure confined to untouched tests on the same candidate commit.
- The run on the base commit after those tests fail again, in a checkout made for it and removed afterwards, with its stop and its warning reports, in `internal/orchestrator/untouchedbase.go` (yoyodyne-ifd.429.87.3).
- The count across runs of tests that failed and then passed, and its dashboard entry, in `internal/readmodel/rerunpassedtests.go` (yoyodyne-ifd.429.87.4).
- At the merge step, asking the forge once to run failing jobs again when they failed only in tests the change does not touch, in `internal/orchestrator/forgererun.go` (yoyodyne-ifd.429.87.7).
- The shared description of how a command ended, in `internal/execution/ending.go` (yoyodyne-4ia).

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
- **The checks and the review.** A failing check and a repair verdict are answers to the developer and are never retried, except for the rule in section 2. A check stopped by its own time limit or the stage's limit did not finish, so it is neither a pass nor a failure and earns no credit. It is run again from the start on the same candidate commit at most twice, and the first run and both reruns together take at most three times its limit. Each rerun is recorded before it starts, a restart never resets the count, scaling the limit for machine load adds no reruns, and a new candidate commit starts again. When either bound is spent, the change is kept, nothing is charged, and the run stops outside the work. A reviewer invocation the provider killed is the provider boundary.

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
4. If the rerun or the base run is stopped by its time limit or cannot start, the first failure stands as an ordinary failed check.

Each check stage gets at most one such rerun for each candidate commit, at every stage that runs checks on this machine. The two reruns of a check stopped by its time limit are a separate allowance. Exactly one rerun, never more: a test that passes one time in three would land a real fault if run until it passed.

Nothing is hidden. The reviewer's evidence lists every test that failed and then passed, with the first output. The merge candidate is still checked in full before it lands, and CI still runs whole. The read model counts, for each test, how often it failed and then passed; a test seen three times in seven days is shown on the dashboard as needing attention, owned by the development manager, until seven days pass without it happening again. Where the full checks run on CI, a failure confined to untouched tests may be run again once through the forge adapter where it can ask for failed jobs to run again. That is built at the merge step, and is not built for a check that fails on CI before review.

## Build pieces not yet built

Each piece carries a test that walks its step from the failure to the checked outcome in a test home. Turning them into work items is the development manager's.

1. **How a forge or remote command ended, read by type** (yoyodyne-of9si, which earlier revisions called piece 2). The shared description of how a command ended returns a value `internal/recovery` reads with `errors.As`; the forge and remote callers in `internal/publish` and `internal/gitworktree` carry it on the errors they return; `recovery.Recoverable` answers from it as the table in section 1 says; and the shared description's words leave the list of recoverable phrases. Tests: a `gh` command and a remote Git command, each killed and each stopped by its time limit, are waited out and land once the next try succeeds; a cancelled one stops waiting when the run's context ends; one that could not start is held for the development manager with nothing charged; a check stopped by its time limit is unaffected. Expected 150 to 300 changed lines. It stands alone, because the change it was to be combined with (yoyodyne-4ia) has landed.
2. **The rerun for a check that fails on CI before review,** through the forge adapter, once for each candidate commit and recorded before it is asked for. Expected about 300 changed lines.

## Rejected

- Running every failed check whole again, rerunning touched tests, more than one rerun, or a list of tests to skip.
- Making the pauses or windows configurable: they measure how long a connection takes to come back, which is the same for every project.
- Waiting out a forge or remote command that could not start. Its causes do not pass with time, and two hours of waiting would only delay the development manager's decision.
- Recognising how a command ended by the shared description's words for good. It works until somebody rewords a message, and then the only thing that says retries stopped is one test beside the list. It is allowed only as the stopgap section 1 limits.
- Removing that stopgap before the typed value is built. Runs would again be ended by a sleeping machine or a hung connection.
- Treating a killed or timed-out forge command as one that never reached the forge. The request may have arrived, so it is asked again only through steps that read first or are pinned to a commit.

## How a reviewer checks it

- No merge is asked twice, and no lease is held through an outage past fifteen minutes.
- A failure the harness does not recognise is reported and never retried.
- Once the typed value is built, a killed, timed-out, unreadable or cancelled forge or remote command is waited out by its typed ending, not by its words, and the shared description's words are gone from the list; one that could not start is held for the development manager; a check's or a provider's ending is not read this way.
- A failure confined to untouched tests is rerun once, on the same commit, recorded before it starts; a restart never grants a second.
- The merge candidate is still checked in full before it lands.
