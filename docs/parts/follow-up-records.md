---
id: follow-up-records
kind: part
title: 'Follow-ups: one role waiting on another, with an owner, a check and two deadlines'
supports:
    - design-document-upkeep
covers:
    - internal/followup/check.go
    - internal/followup/followup.go
    - internal/followup/checkrun/commands.go
    - internal/followup/checkrun/environment.go
    - internal/followup/checkrun/runner.go
    - internal/followup/checkrun/tell.go
    - internal/orchestrator/followup*.go
checked_at: a9e0851c13356426a2f71b6f38de4bc9b12b7ff3
built: built
parent: stopped-runs
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-23T02:53:29.08169Z
    reason: 'The stopped runs part is about 40 bytes under its 16,384-byte limit (report 97ff9f4c, filed for the stopped-run read speed-up, yoyodyne-0cax2), so its next change would be refused. This splits out follow-ups: rules 18 to 20 move here unchanged as rules 1 to 3. Follow-ups were chosen rather than the list of stopped work because the recovery tool part cites rule 27 of the parent by number. It covers the follow-up folder''s files by name, more specific than the parent''s folder entry, and the orchestrator''s follow-up file by a pattern, which the parent''s file entry still outranks until the parent''s next revision drops it, so no file is covered equally by both. The parent''s next revision replaces rules 18 to 20 with one line linking here, keeps its other numbers, and drops that code from its list.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-23T02:53:29.08169Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6648, for document-6648.1 under the automatic approval policy
---
# Follow-ups: one role waiting on another, with an owner, a check and two deadlines

Part of: overview > stopped-runs

## What the part does

A follow-up is the record of a wait one role leaves for another: who waits, who has to act, the one check whose passing ends it, and its two deadlines. This part holds the rules for that record and says where its code is. What creates a follow-up, the closed list of checks, and what happens at each deadline are in [the follow-ups design](../designs/follow-ups.md).

These rules were rules 18 to 20 of [the stopped runs part](stopped-runs.md) until December 22, 2026, when they moved here because that part had reached its size limit. Their wording is unchanged.

## Rules that must hold

1. A follow-up names who waits and who owns it. The operator owns one only for a reason on his closed list, and never one that he or his assistant recorded. It is about at least one record, has one check from a closed list, and has two deadlines: back to its owner, then later to the owner's manager.
2. A follow-up ends only when its check passes, or when its owner, whoever waits, or the operator closes it with a reason. Being read or acknowledged ends nothing.
3. A check that could not be run has not passed. A follow-up's latest result is written only when it changes, so it says when the current answer began.

Rules 1 and 2 are enforced in code with a refusal.

## What it connects to

- The ownership registry, which resolves a follow-up's owner and the role it goes to past its second deadline.
- The development manager's decision to wait on a stopped run, which names what ends the wait as a check from the follow-up list ([the stopped runs part](stopped-runs.md)).

The design under this description is [Follow-ups](../designs/follow-ups.md): every wait has an owner, a check the harness runs, and two deadlines.

## Where its code is

The follow-up record is in the follow-up folder, `internal/followup`, and the runner that checks open follow-ups is one file of the orchestrator folder, `internal/orchestrator/followups.go`.

This description covers, but does not yet describe:

- the closed list of follow-up checks, and the code in `internal/followup/checkrun` that runs them;
- what happens at each deadline.

A developer changing any of those reads the code first, and adds what it does here in the same change.

## How to test it

Run the project's Go tests for the follow-up folder and its `checkrun` folder, and the orchestrator tests for the follow-up runner.

## Known traps

- **Being read is not ending.** A follow-up stays open until its check passes or somebody closes it with a reason. Marking it read or answering it ends nothing (rule 2).
- **A check that could not run has not passed.** Treat an error running a check as no answer, never as a pass (rule 3).