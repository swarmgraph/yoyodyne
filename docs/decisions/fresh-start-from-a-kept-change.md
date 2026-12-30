---
id: fresh-start-from-a-kept-change
kind: decision
title: A fresh start from a kept change tells the developer the change was written for the item's earlier wording
built: built
parent: stopped-runs
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T21:47:22.254201Z
    reason: 'yoyodyne-hczrn: the header said proposed, but the developer''s instructions have carried the sentence since December 25 (commit 44d90e4ee). Checked against main c64a30b0a and marked built. The decision and its test are unchanged word for word; the first section now speaks of the gap as past, and a new last section says where it is built.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T21:47:22.254201Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 169, for document-169.1 under the automatic approval policy
---
# A fresh start from a kept change tells the developer the change was written for the item's earlier wording

Part of: overview > stopped-runs

Decided on December 23, 2026, on a note the reviewer filed about the stopped-run recovery piece that decides whether and from which step a run resumes (yoyodyne-ifd.428.99.6), read on that piece's branch at commit 4130bf2bf.

## What was missing

That piece makes the next ordinary start of an item, from the scheduler or `yoyo run`, begin from the change its last run kept, where that run ended without its change landing and its branch is still recorded as kept (`keptChangeToStartFrom` in `internal/orchestrator/resumable.go`). A rerun the development manager decides already did this (`liftOf` in `internal/orchestrator/rerun.go`). The Lead Product Manager asked for it on October 18, 2026, after a run of the clean-up's read of closed items (yoyodyne-ifd.428.99.11) was rebuilt from nothing while its kept branch held the change.

The developer of such a run is told to carry the kept change forward rather than write it again (`liftSection` in `internal/orchestrator/pipeline.go`). When this was decided, nothing told it that the change was written for the item as it read when the earlier run started. Where the item had been rewritten since, a developer that did not notice could carry work aimed at the old wording into the new run. A split does not have this problem: the new items have their own identifiers, so none of them has an earlier run to start from.

## The decision

The behaviour stays. Only the developer's instructions change, and only for a start the development manager did not decide (the run's selection names no rerun):

1. The section that names the kept change also says that the change was written for the item as it read when run X started, on the date that run started.
2. It tells the developer to read the item as it reads now, keep what the item still asks for, and change or remove what it no longer asks for. Removing part of the kept change is allowed, because the change is uncommitted in the worktree.
3. A rerun the development manager decided keeps today's wording, because she has already judged that change worth carrying forward.

The test: a fresh start from a kept change, with no rerun named, gives the developer instructions that name the earlier run and its start date and say to check the change against the item as it reads now; a decided rerun's instructions do not carry that sentence.

## Rejected

- Recording a fingerprint of the item's wording when each run starts, and starting from the target branch where it differs. A note added to the item, or a change to a field nobody would call a rewrite, would throw away the kept change, which is the failure the Lead Product Manager asked to end. A developer reading the item as it reads now is the better judge of whether the change still fits.
- Starting from the target branch whenever the item changed. It loses the same work, for the same reason.
- Holding back the recovery piece for this. It was already approved and waiting in the merge queue, and the gap mattered only when an item was rewritten while its change was kept.

## Where it is built

It was built on December 25, 2026, in a later piece of the same recovery work (yoyodyne-ifd.428.99.43). This section was checked by reading the code on main at c64a30b0a on December 30, 2026; no test was run for it.

The sentence is written by `keptChangeWordingNote` in `internal/orchestrator/pipeline.go`. A fresh start keeps when the earlier run began beside the kept change it names, and the sentence is written only where that is recorded and no rerun is named. A run that was asked to start from a kept change, and into which nothing of it could be brought, is not given the sentence, because there is nothing to check. The test named above is `TestAFreshStartFromAKeptChangeNamesTheWordingItWasWrittenFor` in `internal/orchestrator/liftconflict_test.go`.
