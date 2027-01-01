---
id: developer-runs
kind: part
title: Developer runs
supports:
    - design-document-upkeep
covers:
    - internal/orchestrator
    - internal/execution
checked_at: a3d18522a7f50f9e3e8e1c5697e854411802f47e
parent: overview
status: active
revision: 6
changed:
    action: amended
    by: architect
    at: 2026-12-27T22:08:05.049296Z
    reason: 'yoyodyne-kdknb: the decision on keeping secrets out of the keychain names this part as its parent, and the part''s list of documents filed under it did not link to it. Adds that one line; every other line and the covers list are unchanged.'
approved:
    policy: approvals.designs
    revision: 6
    by: harness
    at: 2026-12-27T22:08:05.049296Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7385, for document-7385.1 under the automatic approval policy
---
# Developer runs

Part of: overview

This part was written from the code at main c7fcdb85e044. Each rule says what it rests on: "code" where the code itself was read, and "code map" where it rests on the orchestrator folder's own map of its code, which names the functions but was not checked line by line. Not read for this description: how a developer slot is assigned, how the provider process is started and bounded, how a run's scratch folder and the services folder are handled, how the development manager's decisions are carried out, and the second half of the code map.

## What the part does

A developer run takes one work item from claim to closure. It claims the item, creates a checkout on its own branch, starts the developer's AI session, puts the change through path checks, the developer's own verification and the project's configured checks, gets an independent review, hands failures back to the developer within a budget, lands the approved change on the target branch, records the outcome on the item, and cleans up. Every way a run can pause or end is decided here too. A run of an item started from an intake message is given the message's text from the intake record, marked as untrusted text from outside with secrets removed, in its developer's and its reviewer's context, and its developer holds no MCP tool (`intakemessage.go`, `mcpask.go`). The run's durable record is kept by the run state code, and the run reads and writes it only through that record.

## Rules that must hold

1. A run starts in one fixed order: it validates the start, reads holds the operator placed, reads the work item and its dependencies, adopts a run already in flight or refuses to start a second one, reads the intake hold, asks whether the epics the operator named allow it to start, refuses an item held for a design unless the operator chose it, checks the checkout, provider and launch settings are ready, reserves the run, claims the item, fetches the target branch while holding the right to land on it, creates the checkout, records the target it started from, prepares the scratch folder, runs the project's declared install steps, and only then starts the developer. (code map)
2. The model, the effort and the account are chosen once, when the run is reserved, and read back off the run's record afterwards. A run recorded on a provider other than the configured developer's runs on the recorded one or is refused before any provider is called. (code map)
3. Every developer run records a slot. A run started without one takes the first free slot in the order slot assignment gives. A run taken up again while another run holds its slot is moved to a free slot, ahead of fresh work, and the move is recorded on the run with the reason. A run tied to its slot's pair of accounts is pinned again to the free slot's own pair, or to the developer's own endpoint where that slot configures none, as [the execution routing design](../designs/claude-execution-and-account-routing.md) says. Such a run is refused with the reason, and waits, only where whatever takes it up gives the run state code no way to read the slots' pairs. (code: `internal/runstate/store.go` and `internal/orchestrator/developerrouting.go` read at 0df52be1)
4. Taking up a waiting run is limited to ten minutes by default; past that, taking it up ends with the run's work kept. A refusal before the run is under way puts its wait back and gives its slot back at once. (code map)
5. A record of checks passing is bound to the fingerprint of the change's content. Landing compares the fingerprint again and refuses evidence from checks that were told less than the whole project. (code map)
6. A path refusal, missing verification by the developer, or a failing check goes back to the developer with a matching prompt while the repair budget lasts. Before any check runs, the size check builds the reviewer's whole copy with the code that builds it for the review and measures it, keeping 64 KiB for check results and holding the lists that describe the change to 32 KiB together. A change too large for review goes back once; a second time, or with the budget spent, ends the run. A copy too large because of what does not come from the change ends the run at once and goes to the development manager with the sizes, spending no repair attempt. A run publishing a document is measured the same way, and the merge queue measures a candidate before its checks and hands one too large back. (code map; `internal/review/copysize.go` read at 8015b14b)
7. A change is never landed when the developer's session and the reviewer's session are not distinct. (code map)
8. Before a missing checkout is restored from its branch, the run's record is saved with its passed checks, its landing and any approving review cleared, so that a process dying part way can never reuse old checks. A restored checkout counts as restored only once it is registered, on the recorded branch, and holds no uncommitted changes. (code)
9. A claim spent on running an item again goes back only where the development manager decided so, or where the harness can prove the fresh run bought nothing. It is never given back while the fresh run may still be going, or once the item has been run again since by another run. Giving a claim back starts nothing; the next pull fires the run again under every condition such a run already meets. (code)
10. Every kind of run that may be taken up again is in one list. A pause added to the run's record that the list does not account for fails a test. (code map)
11. A stop is either a pause or an ending. Anything else fails the run, which records any cause outside the work, classifies the stop, writes the failure on the item and puts the run on the development manager's list. (code map)
12. A provider session that dies for a passing reason is started again within a budget. The first stop for silence or for spending its time limit is continued once by the harness. (code map)

## What it connects to

- The scheduler, which decides what starts and in which slot, and fires the recurring role passes.
- The run state code, which holds the durable run record, the claims to run an item again, and the record of places for heavy checks.
- The tracker, through the harness, for reading the item and writing notes and outcomes; a developer run never runs the tracker's command itself.
- The reviewer, in its own session, and the merge queue, which takes an approved change where the queue is on.
- The development manager, who decides about stopped runs; the code carrying out her decisions sits beside this part.
- The documents filed under this part, each of which names it as its parent:
  - Designs:
    - [How the orchestrator code is split](../designs/orchestrator-boundaries.md), one admitted change at a time.
    - [Execution routing](../designs/claude-execution-and-account-routing.md): pinned invocations, developer slots, and falling back safely to another provider.
    - [Repository-confined writes](../designs/repository-confined-writes.md): keeping every writer the harness owns inside the folders it may write.
    - [Checking a run's environment](../designs/checking-a-run-environment.md) before implementation starts.
    - [Installing a project's dependencies before a run](../designs/project-dependencies-in-runs.md) without widening what the run may reach.
    - [Pinned outside files](../designs/pinned-outside-files.md): how a file from outside the project reaches the repository.
    - [Stopping every process a run started](../designs/stopping-what-a-run-started.md) when the run ends.
    - [One run cannot use up the machine's processes](../designs/stopping-a-runaway-command.md): counting what each run holds and stopping a runaway command at once.
    - [What each developer and reviewer invocation was sent](../designs/what-each-invocation-was-sent.md), kept whole and read back exactly.
    - [The size limit on the shared build cache](../designs/shared-build-cache-size.md).
  - Decision records:
    - [Developer runs and local services](../decisions/developer-runs-and-local-services.md): no role reaches a service the harness runs for itself, while a run's own tests keep their local servers.
    - [Run scratch folders outside the repository's Git folder](../decisions/developer-run-scratch-outside-git.md).
    - [The shared build cache outside the repository's Git folder](../decisions/shared-build-cache-outside-git.md).
    - [Central code stays shared, and work touching the same files is ordered](../decisions/entanglement-and-merge-affinity.md).
    - [Secrets out of the keychain](../decisions/harness-secrets-out-of-the-keychain.md): the harness keeps no secret in the keychain a session can reach, and a live check shows a refusal against something that exists.
  - Guides:
    - [How a run carries an approved item](../guides/work/running-an-item.md).
    - [How a run ends](../guides/work/how-a-run-ends.md).
    - [Carrying out decisions and keeping a session watching](../guides/work/decisions-and-watching.md).
    - [What the delivery pipeline actually guarantees](../guides/work/delivery-pipeline-baseline.md).
    - [What a delivery run does outside itself and how it ends](../guides/work/delivery-pipeline-outcomes.md).
    - [What stops a run](../guides/run-stops/what-stops-a-run.md).
    - [Where the code ends a run](../guides/run-stops/run-ending-sites.md).
    - [Sites that do not end a run, and where every limit comes from](../guides/run-stops/sites-and-bound-values.md).
    - [Checks and review limits](../guides/checks-and-review-limits.md): output the harness keeps, a change too large for the reviewer, what a check stage may cost, and where the whole suite runs.
    - [Following a run: what became of it, and what it was sent](../guides/following-a-run.md): what `yoyo status` says each run came to and what remains of it, what a named item has spent of its review rounds and grants, the exact text `yoyo invocations` reads back for each invocation of a run, following a run, a conversation, or a branch review as it works, what `yoyo status --spend` prices, and what the items that shipped lately cost and took.

## Where its code is

- `internal/orchestrator`: one run from claim to closure, its continuations, the carrying out of decisions, and the code map that describes them.
- `internal/execution`: by the names its files carry, starting and bounding the provider process, a run's scratch folder, and the folder holding the harness's own service secrets; that code was not read for this description.
- `internal/runstate`: the run's durable record.

The order developer slots are filled in, `internal/developerslot`, belongs to [the backlog order and scheduler part](backlog-order-and-scheduler.md). This part relies on it for rule 3 and does not describe it.

## How to test it

The tests sit beside the code in each folder. The orchestrator's tests include two that fail when its code map names a file or a Go identifier that no longer exists, and one that fails when a pause on the run's record is missing from the list of runs that may be taken up again.

## Known traps

- The run's main file and the scheduler's file are very large; start from the code map and search for the function it names.
- Adding a pause to the run's record without adding it to the list of runs that may be taken up again fails a test, by design.
- Every process the process runner in `internal/execution` starts, and every environment `ExplicitEnvironment` builds, has the folder holding the bd script first on its `PATH` once the supervisor has written it (`toolsfirst.go`). The folder holds only that script. A test that checks a launched process's `PATH` sees it there when the test itself runs under the harness.
- An install step the change itself broke comes back to the developer as a failing check, not as a stop.
- A push GitHub refuses for something the change contains, such as a secret or a file over its size limit, comes back to the developer as a failing check with GitHub's words, not as a stop, and is recorded on the run as `push_refusal`. The repaired change is pushed as one new commit onto the last commit GitHub accepted from the run, because GitHub reads every commit a push brings and the refused one would carry the secret again (`internal/orchestrator/pushrefusal.go`).
- A run that holds more processes than one run may has its largest command stopped while its session is still going, and a check it was running stopped whole (`internal/execution/runwatch.go`). A check stopped so, and a developer session ended so, come back to the developer as a failing check, never as the machine's failure or a dropped connection, and each stop is recorded on the run as `process_stops` (`internal/orchestrator/processlimit.go`). A developer whose session went on is told at their next shell command, which `yoyo goals guard` refuses once with the words; the guard only reads the record, and the harness marks the stop told when it sees the refusal in the session's output. A session that ended first is told at the top of the run's next prompt. So a test that starts many processes counts toward the limit of the run it is in, unless it marks them with another run's identifier.
- Every session and check of a run leads a login session of its own as well as a process group (`configureOwnSession` in `internal/execution/process_group_unix.go`). Without that, a stop could end the session too: the kernel sends the hangup signal to a whole group it counts as having no parent left while one of its processes is paused, and on macOS it miscounts for a harness process in launchd's own login session, such as `yoyo forge-check`. So a session or check has no terminal to ask anything at.
- A claim to run an item again counts as spent whatever the fresh run came to; only a decision or proof that it bought nothing gives it back.
- The account a run is reserved on is not always the account an invocation is charged to: a slot's pair, a switch to its alternate, or a reviewer's fallback can move it. So every provider request carries a way to ask the budget (`internal/budget`), the provider adapter asks it as the process starts with the account the request then carries, and the process runner in `internal/execution` refuses a provider call whose permission is missing, refused, or for another account. A request built without the question fails a test over the whole module. An account budgeted at zero stops the run as `developer-account` or `review-account`. The same question reads the operator's pause, and a developer or reviewer refused for it was never started: the run goes back to wait for the pause to lift, and nothing is counted against it. Ask again after any change of account; a permission does not carry over.
