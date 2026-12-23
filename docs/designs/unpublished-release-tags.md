---
id: unpublished-release-tags
kind: design
title: A pushed release tag with no published release is found on every maintenance pass, run again once by the harness, and shown until it is published or withdrawn
supports:
    - v1-goals
covers:
    - internal/releasecut
    - internal/runstate/sweep.go
checked_at: 1a9d27e191ff313837bf7585a41792fa29901183
built: built
parent: releases
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-23T23:32:17.755532Z
    reason: 'Approved amendment-3efa730c from the developer of yoyodyne-52ytt. The two-hour limit''s reasoning was wrong: 30 minutes is only the publishing job''s limit, and it waits on test, race and vet jobs of 55, 60 and 20 minutes (release.yml at d6e82456), so a working run takes at most 90 minutes. Two hours stands, with 30 minutes for waiting on a machine. Marks the design built and says the ownership row is there; held until yoyodyne-52ytt closes so main does not say so early.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-23T23:32:17.755532Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6833, for document-6833.1 under the automatic approval policy
---
# A pushed release tag with no published release is found and shown

Part of: overview > releases

On December 18, 2026 the v0.8.0 tag was pushed and its release workflow was cancelled the same day. Nothing said so for five days, and the install script and the download page went on giving v0.7.0. This design says how the harness finds a release tag on GitHub that has no published release, what it does about one by itself, who is shown it otherwise, and how the notice clears. It answers the work item for this (yoyodyne-52ytt), which serves the goal of running development nearly autonomously: a release that silently failed is a fault the operator should not have to find.

It rests on the code at main f0b01e2f: the release step of the maintenance pass in `internal/releasecut`, which cuts and pushes a decided release's tag and reads it back from the remote; the release workflow, `.github/workflows/release.yml`, which runs on any pushed tag starting with `v` and creates the page with `gh release create`; the harness's existing requests to GitHub to run a workflow run again, in `internal/publish/askagain.go`; and the maintenance pass record's steps in `internal/runstate/sweep.go`. The workflow's test, race and vet jobs have time limits of 55, 60 and 20 minutes, and the publishing job, which waits for all three, has 30 minutes. This design is built: the release step's check for unpublished tags, in `internal/releasecut`, built under yoyodyne-52ytt.

## 1. Which tags are looked at

- On every maintenance pass, the release step lists the tags on the remote that have a release tag's shape, as the releases part's rule on the tag format spells it, alpha tags included once the alpha releases design's first piece has changed that rule.
- It finds the newest of them, by version, that has a published release: one GitHub holds for the tag that is neither a draft nor missing. Every release-shaped tag newer than that one is looked at, newest first, at most five on one pass. Older tags are never looked at, so a history of tags from before releases were published does not fill the notice.
- This covers a tag the harness pushed and a tag a person pushed with `make release` alike, because both are read from the remote.

## 2. When a tag counts as unpublished

For each tag looked at, the step reads two things from GitHub: whether a published release exists for the tag, and the newest run of the release workflow for the tagged commit, with its state, how it ended, its attempt number and when it was created.

A tag with a published release is fine and nothing more is done. A tag with none counts as unpublished when any of these holds:

- its newest release workflow run has ended, whatever way it ended, and no release was published;
- two hours have passed since that run was created and it has still not ended;
- GitHub holds no release workflow run for it, and two hours have passed since the tag was made: the tag's own date for an annotated tag, which every tag the harness or `make release` writes is, or the tagged commit's date otherwise.

A run still going inside two hours is not reported: it may yet publish. GitHub ends every job at its own time limit, so the longest a run can spend working is the longest of the three checking jobs, 60 minutes, followed by the publishing job's 30: 90 minutes in all. Two hours leaves a further 30 minutes for the jobs to wait for a machine to run on, so a run still going after it is stuck rather than slow. It is fixed in the code, as [the decision on limits held in code](../decisions/limits-held-in-code.md) says limits of this kind are, with a test that holds it. A change to the workflow's job limits that brings its longest path within 30 minutes of two hours changes this limit in the same change.

Where GitHub cannot be asked, the step says so on its record and decides nothing about that tag on that pass. A tag is never reported as unpublished because a question went unanswered.

## 3. What the harness does by itself

- Where the newest run was cancelled, timed out, or is stuck past two hours, and it is the run's first attempt, the harness asks GitHub to run it again, using the same request it already uses to run a check again: a run that has not ended is cancelled first and then run again. This is done once for each tag. A run whose attempt number is above one has already been run again, so GitHub's own count is what keeps it to once, and the harness remembers nothing of its own for it.
- Running the workflow again publishes the same tag on the same commit, which the workflow checks before it builds. It is not a new release decision: the decision was made when the tag was pushed, under the setting for approving releases, by the harness or by the operator.
- The harness never deletes, moves or pushes a tag again because of this, and never creates a release page itself.

## 4. Who is shown it, and what to do next

An unpublished tag is shown with one owner, the one who has to act next:

- **The harness**, while the one run again of section 3 is due or still going. Nobody else is asked anything.
- **The Lead Product Manager**, where the run failed, where the run again also ended without publishing, or where GitHub holds no run at all. What she can do is decide on a replacement version, as she decides any release, and where the workflow itself is broken, admit the fix as a reliability defect first. The fix has to reach the next version, because a tag's run uses the workflow as the tagged commit holds it. Once she has decided, she records it with a note on the old version's release item, and the notice says the version was replaced (section 5).
- **The operator**, only where GitHub refuses the run again because the harness's token may not run workflows. That is the stored reason `repository-setting`, and what he has to do is give the token permission to run Actions workflows on the repository.

The ownership rule for this is in the ownership registry in code, beside the rules for the other kinds of waiting thing, with a test that the operator is returned only for that refusal. [Who owns what](ownership-and-the-operator.md) carries the matching row.

## 5. Where it is shown, and how it clears

- The release step records what it found on its own step in the maintenance pass record: for each unpublished tag, the tag, the commit, when the tag was pushed, how its newest run ended and at which attempt, the owner, and what was asked of GitHub. This is a field added to the step, saved the way the pass record is already saved. Nothing else is stored.
- `yoyo status` and the dashboard read it from the newest maintenance pass and show one line for each tag, in ordinary words, such as: "The v0.8.0 tag was pushed at 15:02 PST on December 18, and its release workflow was cancelled at 15:20 PST, so no release was published and the install script still gives v0.7.0. The harness asked GitHub to run it again at 09:40 PST on December 23." A line owned by the Lead Product Manager says what she has to decide.
- When a tag first counts as unpublished, and again when its owner changes, the harness files one warning report about it, addressed to the owner where that is a role, so it reaches the channel and the operator's summary. A report naming the operator opens with `repository-setting:`. Each report is filed once for each tag and owner, which the step knows by asking the report pile, as the release step already does before asking the operator to cut a tag.
- The notice is worked out again on every pass, so it clears by itself: once the release is published, once the tag is no longer on the remote, or once a later tag of a replacement version has a published release, which makes it older than the newest published release (section 1). When a notice clears, the harness files one note saying so and why.

## 6. Why this is not a follow-up

[The rule on new records of waiting work](../decisions/invariants/new-waiting-records-need-a-ruling.md) asks for this ruling. The finding adds a line to a surface and gives the harness one new act, so it needs one. A follow-up would be the natural home, with a check that a release is published for a tag, but [the follow-ups design](follow-ups.md) has no surface that shows follow-ups on `yoyo status` yet, and its check runner can run only environment and command checks. Building this as a follow-up would wait on that work. The finding also holds back no item, run or intake, and it remembers nothing between passes: it is read again from GitHub every time. So it is recorded as a reading on the release step's own pass record. Once follow-ups are shown on the surfaces, it may move into one, with this reading as its check. That would be a later item, not this one.

Rejected: having the Lead Product Manager run the workflow again. No role can reach GitHub, and the harness already makes this request for checks, so routing it to a role would add a turn and nothing else. Rejected too: reporting every pushed tag at once until it is published. A run that is working publishes within 90 minutes, and a line for every release while it runs is a notice nobody needs.

## Build

This is one piece, sized within the usual range for one work item, and it is built.

1. The release step reads the tags of section 1 and the two facts of section 2, decides which are unpublished, runs each first cancelled, timed-out or stuck run again once, and records its findings on its step. The owner rule is in the ownership registry. `yoyo status` and the dashboard show the lines, and the reports of section 5 are filed and cleared.

Tests cover: a tag whose run was cancelled, which is run again once and is then owned by the harness; the same tag after the run again ended without publishing, now owned by the Lead Product Manager; a run still going inside two hours, which is not reported; a run stuck past two hours; a failed run, owned by her at once with no run again; a tag with no run; a published tag, which is not shown; a notice clearing once its release is published; GitHub not answering, which reports nothing for that tag; and GitHub refusing the run again for permission, which names the operator under `repository-setting`.

## What a reviewer can check

- No tag is reported while its run is going inside two hours, or because GitHub did not answer.
- The harness runs a release workflow again at most once for each tag, and never deletes, moves or pushes a tag because of this.
- The operator is named only where GitHub refused the run again for permission.
- The notice clears without anyone acting once the release is published or the tag is gone.
