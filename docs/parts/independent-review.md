---
id: independent-review
kind: part
title: 'Independent review: how a change is judged by a role that did not write it'
supports:
    - design-document-upkeep
covers:
    - internal/review
    - internal/separation
checked_at: 55ca4b12c4b3dd11842b0d627c2541a4633e0534
parent: overview
status: active
revision: 6
changed:
    action: amended
    by: architect
    at: 2026-12-27T21:53:56.884098Z
    reason: 'yoyodyne-kdknb: the decision on what a reviewer is handed names this part as its parent, but the part did not link down to it. This adds that one line, and nothing else changes.'
approved:
    policy: approvals.designs
    revision: 6
    by: harness
    at: 2026-12-27T21:53:56.884098Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7374, for document-7374.1 under the automatic approval policy
---
# Independent review

Part of: overview

## What the part does

Every change is judged before it lands by a reviewer that did not write it. The reviewer is its own call to the provider: it never resumes the developer's session, and it can read but never write. On Claude Code it is given reading tools and nothing else: Read, Glob, Grep, and a shell held to Git commands that only read, so it can look at files beyond those it was handed. On Codex it runs under the reviewer's sandbox, which only reads. It returns one verdict, which the run then acts on.

A review has one of two scopes. At work item scope it judges one developer's change in one worktree against the commit the worktree began at. At branch scope it judges the commits a branch gathered over its base, because a defect can be invisible in each commit and plain in their sum. A merge queue candidate is reviewed too; where a candidate carries several approved changes, the reviewer judges each against its own work item and may refuse named changes, so only those go back to their developers.

The reviewer is handed, apart from its fixed instructions and any persona the project configures after them:

- the work item context and the architectural invariants the harness selected, shown apart from the untrusted evidence because the change could not have edited them. The work item context carries the part description closest to each file the change touches and each one above it that covers the file, and a new or changed thing that breaks one of their rules that must hold is a major finding;
- how to read a condition that asks for a whole test suite to pass, worked out from the project's check settings and also shown apart from the untrusted evidence: the forge's or the harness's result meets it, a suite they run that the developer did not is never a finding, and a result not in yet is said to be so;
- the patch, a listing of the repository and copies of files it names, with every file the size limit kept out named, and test data kept out listed with its size and digest;
- the result of each configured check, with how long it took and where its whole output is kept, quoting the last 4 KiB of each output stream and every line matching what the item's acceptance criteria quote. Where the review is made by a later process than the one that ran the checks, such as after the run waited for the forge's checks, the reviewer is given the run's record of the checks that passed over the change instead, each with its result, how long it took, where its output is, and the last 2 KiB of each output stream the record kept, cut at a line; a record written before checks kept their output says that none of it is on the record. Only where neither shows a check ran is the reviewer told that none did;
- what the developer claimed the change does, what it recorded having run, and the accounts its attempts ended on, all marked as the developer's own word;
- where they apply: forge check results the harness read, tests that failed only outside the change and passed when run again, environment results, the calls the developer made to outside tools (marked as outside data nobody checked), and, for a queue candidate, the review that first approved it.

The whole input is held to a fixed limit, 768 KiB, kept beside the project's own patch limits. Before any check runs, the size check builds the copy with the reviewer's own code and compares it with that limit less 64 KiB kept for the check results, which are then held to those 64 KiB, cutting quoted output oldest check first; the status listing, the diff stat and the list of new files are held to 32 KiB together. A review that would still exceed the limit stops the run rather than being cut silently.

The verdict is one of three decisions. Approve lands the change and says whether it approves the implementation, which closes the item, or evidence worth keeping, which lands and closes nothing. Repair sends the change back with at least one finding. Escalate says no change could meet the item as it stands, and sends the item to the development manager. Each finding has a severity (blocker, major or minor), a message, optionally a place in the change, and optionally the mark that it lies outside what this change owes.

## Rules that must hold

1. The reviewer is never the author. Its call is separate from the developer's, is started with tools that only read the repository and none that write, and resumes only its own session, for one of two reasons: to ask again for a reply that could not be read, or to hand back, once, a call it made to a tool named after one of the harness's blocks, asking for its whole answer again with the block written as text.
2. These separation rules hold over any workflow a project writes, not only the built one: no step both writes the change and returns the verdict on it; no step that returns a verdict also moves the branch; no role holds the branch move or the lease that admits one move at a time; the branch move is taken with that lease; and every path to the branch move crosses both a check step and a review step after the last step that wrote the change.
3. Nothing the verdict rules do not accept is an approval, including a provider failure.
4. An approval that carries a blocker or major finding the change still owes is refused as contradicting itself. An approval of a work item's change that names any finding the change still owes becomes a repair.
5. An approval of a work item's change must say whether it approves the implementation or evidence, and an approval over test data the patch left out must name each such file it accounted for.
6. A reviewer whose every attempt to read the repository came back empty judged from what it was handed alone; its verdict is kept as evidence and refused as a verdict.
7. A finding that claims a file is missing is checked against the repository evidence, never inferred from the patch.
8. Escalate is refused at branch scope, which has no work item to send it about.
9. A reviewer must be given a model; there is no default.
10. What each review is sent is recorded before the provider starts, and a review whose record cannot be written is not started.
11. Each call a review makes to the provider writes one line to the cost log, marked as review by the reviewer itself and never by its caller, whatever its verdict and including calls that gave none. A review that asks again, or hands a block back, makes a second call and so writes a second line.

## What it connects to

It takes the change and its size limits from the worktree code, check results from the checks part, and the work item from the tracker part through the run that asks for the review. It calls the provider through the provider adapters and records its cost through the spend log. Reports the reviewer writes beside its verdict are taken out of its reply before the verdict is read and handed to the report store; a report that cannot be read costs the verdict nothing. A reviewer that calls a tool named after one of the harness's blocks, such as its report block, has the call's content handed back to it once, in its own session, and is asked for its whole answer again with the block written as text; nothing from the call itself is acted on. The harness files its report on that call once it knows whether the block was resent. The separation rules are read by the workflow loader, the registry of actions and the registry of what each role may do.

The documents filed under this part:

- [The limits on how large a change the reviewer is shown](../decisions/review-size-limits.md): the decision that a project sets those limits inside fixed bounds, and that a change over them goes back to its developer once.
- [Human merge approval keeps checks, independent review and repair rounds](../decisions/human-merge-keeps-review.md): the decision that a person approving a merge replaces none of the checks, the review or the repair rounds.
- [What a reviewer is handed](../decisions/review-evidence-what-reviewers-use.md): the decision to stop sending each review the list of every file in the repository, and to measure each part of a review's first message before cutting more.
- [What the reviewer is shown, and how its verdict is read](../guides/work/what-the-reviewer-is-shown.md): the guide for a reader who wants to know what a review is handed and how its verdict is acted on.

## Where its code is

The review folder holds the reviewer (what it is handed, how it is started, and how its reply is settled), the verdict rules and their validation, the count of the reviewer's reads, the repository evidence and the check of absence claims, the evidence of outside tool calls, the hand-back of a block sent as a tool call, and the record of what each review is sent. The separation folder holds the separation rules, written over the list of capabilities rather than over any one workflow. Goal review has its own folder and is not described here.

## How to test it

Run the Go tests for both folders. The review folder's tests cover the verdict rules, the reviewer's contract, input and time limits, cost lines, a refused resume, a block sent as a tool call and handed back with and without a resend, candidates of several changes, deleted files, branch scope, and the reads each provider reports. A test holds the verdict words and the stored run schema together. The separation folder's test holds each rule against workflows built to break it.

## Known traps

- A word added to the decisions, severities, approvals or finding marks must also be added to the stored run schema, which keeps its own copy. If it is not, the verdict is accepted and then refused when the run stores it; the test above catches this.
- The review budget reads whether a finding is owed, never its severity. A repair whose only finding is one marked as outside the change costs the item no round; two such findings do.
- A reply that cannot be read as a verdict, an approval that does not say what it approves, and an approval missing its test data list are asked for once more rather than ending the run.
- A second asking made on another provider or account, or refused by the provider, goes to a fresh session with the evidence given whole. A resume answered from a different session is refused.
- A block sent as a tool call is handed back once. Where the reviewer's session failed or named none, or the review is one whose reviewer may be started only once, such as a reviewer fallback or a merge queue comparison review, it is not handed back. Where the resumed turn fails or answers from another session, it did not reach the reviewer. In each of these cases the first answer is the one judged, and the call is recorded and reported as not handed back, with why. A block-named call in the resumed turn is reported at once, not handed back again.
- A reviewer the harness stopped for falling silent or running out of time is not described as having reported a failure.
- A usage limit, a provider overload, a brief provider error or nobody being signed in means the review was never made; the caller waits or asks again rather than ending the run.
- So does a reviewer the adapter would not start because the installed CLI would not run the guard in front of its tools. The first such refusal holds reviews on that provider once for the product and files one critical report; each review waits and asks again without spending a repair attempt, and the first reviewer that starts on that provider lifts the hold. The merge queue treats its own reviews the same way. The record is kept apart from the developer's launch settings hold, so developers carry on. While either hold stands, the status command, the dashboard, and the factory health check show it as the harness's, naming the provider, what is waiting, and what lifts it, and they stop showing it once it lifts.
- Extra fields in a verdict are recorded as drift and dropped, not refused. A verdict inside one code fence, or the single verdict object in a reply with words around it, is read; a reply with two verdict objects is not.
