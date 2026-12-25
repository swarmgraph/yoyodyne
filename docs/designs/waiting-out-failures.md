---
id: waiting-out-failures
kind: design
title: 'Stopped runs: what is waited out, what is an answer, and the rerun of a failure in tests a change does not touch'
supports:
    - v1-goals
covers:
    - internal/recovery
    - internal/orchestrator/forgewait.go
    - internal/orchestrator/leasewait.go
checked_at: 56ea04fe92d03c8aeaf56db7c4efe7eb0f7e18de
built: partly built
parent: stopped-runs-design
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-25T10:30:46.217934Z
    reason: 'The Lead Product Manager reported (report-f2d1eb70) that build piece 1 is built. Confirmed at main 56ea04fe: the provider window of thirty minutes is ProviderWindow in internal/recovery/recovery.go, and the fifteen-minute limit on waits while holding the promotion lease is leaseHeldWaitBound in internal/orchestrator/leasewait.go. Both move to Built, piece 1 is dropped, and leasewait.go joins what the design covers.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-25T10:30:46.217934Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7017, for document-7017.1 under the automatic approval policy
---
# What is waited out, and the rerun of untouched tests

Part of: overview > stopped-runs > stopped-runs-design

This design holds two sections split out of [the stopped runs design](stopped-runs-design.md), which had passed its size limit: which failures the harness waits out instead of stopping a run, and the single rerun of a check failure confined to tests the change does not touch. The text was moved unchanged from that design as it stood at main 20d6ba39, apart from the section numbers. Everything else about a stopped run, from the stop itself to carrying out the development manager's decision, stays in the parent.

It serves the autonomy goal, and the operator's standing rules that the harness never fails outright on anything that can recover, and that a run is never killed for a flaky network or a sleeping laptop.

## What is built and what is not

Built:

- The waits out of dropped connections, with their closed list of phrases and the recovery series, in `internal/recovery`. A forge outage gives the promotion lease back before it waits, in `internal/orchestrator/forgewait.go`.
- The provider boundary's window of thirty minutes, `ProviderWindow` in `internal/recovery/recovery.go`.
- The limit of fifteen minutes on waits taken while holding the promotion lease, in `internal/orchestrator/leasewait.go`. A wait that would pass it is taken with the lease given back, and the run record says so.
- The two reruns of a check stopped by its time limit, and the single rerun of a failure confined to untouched tests on the same candidate commit.

Not built:

- Running failing tests on the base commit after a second failure. The stop cause for tests that also fail on the base exists, but nothing sets it.
- The count across runs of tests that failed and then passed, and its dashboard entry.

## 1. What is waited out, and what is an answer

Every failure where the harness meets somebody else's system is one of three things, decided by one question: would the identical request, made again later, get a different answer for no reason of ours?

- **Recoverable:** yes. A connection reset, a transport drop, a store too busy to answer, an error on the server's side that is not an answer about the request. It is waited out on the recovery series and asked again inside the boundary's window, with every wait recorded before it is taken.
- **An answer:** no. A verdict, a failing check, a refused protected path, a conflict, an authentication refusal, a protection rule unmet, any 4xx, a merge method forbidden. It goes at once to the party whose answer it is and is never retried.
- **Ambiguous:** the request may have taken effect and nothing said so, such as a push or a merge that timed out after it was sent. It is never retried blind: the harness reads the state it would have changed and adopts what it finds, or retries a request that is safe to repeat by construction. Every request that changes a remote is a compare and swap or is pinned to a commit.

A failure whose class the harness does not recognise is an answer and is reported, never retried. The recoverable set is small and listed for each boundary; widening it is a change to this design.

The pauses run 1, 1, 2, 3, 5, 8 seconds and so on, never more than thirty minutes. None of this is configurable: it measures how long a connection takes to come back, which is the same for every project. A refused credential is never waited out, whatever the connection said after it.

### The boundaries

- **The AI provider.** Recoverable: a connection closed partway through a response, a transport error, an `api_error` with a 5xx status other than 529, and a stream that ended an invocation twice. Each is reissued in the same session under `execution.transient_relaunches_before_blocking`. Past that, only a plainly dropped connection goes on to the recovery series, inside a window of thirty minutes, because every reissue is a full paid invocation. A usage limit, an overload and an unauthenticated or unreachable provider keep their own waits. Answers: a 4xx other than the authentication refusal, a stream the harness cannot read, and a stop the harness made for a stall or a spent budget, which owes a continuation rather than a retry.
- **The forge and the remote:** the push, the pull request, the remote target read, the merge and its confirmation, the remote branch deleted, the catch up. Recoverable: transport failures, 5xx answers, and a rate limit naming when to ask again. Each keeps a window of two hours. When the harness finds the forge itself unreachable, it gives the promotion lease back before waiting, the run holds no developer slot while it waits, and the wait has no limit, because a network that is down is waited out and never ends a run. That is built in `internal/orchestrator/forgewait.go` and stands.
- **The tracker.** Recoverable: the tracker's command killed under load, a lock that timed out, a listing that did not return. Answers: a refusal by content. A run's read between two steps parks the run when its window is spent, rather than ending it; a dispatch's read before any run exists refuses the dispatch. A conversation's calls share one window for each operator message.
- **Local Git.** A command the harness's own budget ended was refused from outside the work and is not retried in place: a replay it killed is recorded as an integration stop the resume picks up, and a checkout it killed is refused with nothing charged. A conflict is an answer, with both sides kept.
- **The checks and the review.** A failing check and a repair verdict are answers to the developer and are never retried, except for the rule in section 2. A check stopped by its own time limit or the stage's limit did not finish, so it is neither a pass nor a failure and earns no credit. It is run again from the start on the same candidate commit at most twice, and the first run and both reruns together take at most three times its limit. Each rerun is recorded before it starts, a restart never resets the count, scaling the limit for machine load adds no reruns, and a new candidate commit starts again. When either bound is spent, the change is kept, nothing is charged, and the run stops outside the work. A reviewer invocation the provider killed is the provider boundary.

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
3. If any fails again, it runs those tests once on the base commit the candidate was built on. If they pass there, the failure is the change's and spends one repair attempt as an ordinary failed check. If they fail there too, the change is not integrated, is kept, spends nothing, and the run stops outside the work; the harness files a warning report naming each test and the base commit.
4. If the rerun or the base run is stopped by its time limit or cannot start, the first failure stands as an ordinary failed check.

Each check stage gets at most one such rerun for each candidate commit, at every stage that runs checks on this machine. The two reruns of a check stopped by its time limit are a separate allowance. Exactly one rerun, never more: a test that passes one time in three would land a real fault if run until it passed.

Nothing is hidden. The reviewer's evidence lists every test that failed and then passed, with the first output. The merge candidate is still checked in full before it lands, and CI still runs whole. The read model counts, for each test, how often it failed and then passed; a test seen three times in seven days is shown on the dashboard as broken, owned by the development manager. Where the full checks run on CI, a failure confined to untouched tests may be run again once through the forge adapter where it can ask for failed jobs to run again.

## Build pieces not yet built

The piece carries a test that walks its step from the failure to the checked outcome in a test home. Turning it into work items is the development manager's. It is expected inside the project's work item range, about 300 to 600 changed lines.

1. **The base commit run** after a second failure confined to untouched tests, with its warning report; then the count across runs and its dashboard entry; later, the same rule for checks on CI.

## Rejected

- Running every failed check whole again, rerunning touched tests, more than one rerun, or a list of tests to skip.
- Making the pauses or windows configurable: they measure how long a connection takes to come back, which is the same for every project.

## How a reviewer checks it

- No merge is asked twice, and no lease is held through an outage past fifteen minutes.
- A failure the harness does not recognise is reported and never retried.
- A failure confined to untouched tests is rerun once, on the same commit, recorded before it starts; a restart never grants a second.
- The merge candidate is still checked in full before it lands.
