---
id: integration-requires-revision-bound-evidence
title: Integration requires typed evidence bound to the exact candidate revision
status: active
established_by:
    - yoyodyne-ifd.210
    - yoyodyne-1m3
    - yoyodyne-ifd.429.327
revisions:
    - action: created
      by: architect
      at: 2026-08-31T15:58:12Z
      reason: extracted from the configurable-workflows promotion - the existing promotion gate restated so it survives configurable topology, where a definition can route anywhere but an action must still refuse without proof
    - action: amended
      by: architect
      at: 2026-11-05T14:20:33.923451Z
      reason: 'yoyodyne-1m3: the ruling of October 10 on checks that could not run. Such a check counts only beside at least one check that ran and passed, with its reason recorded against the exact revision; a change on which no check ran is not integrated and is held for the development manager without spending a repair attempt. Rejected: letting a check that could not run count alone, which merges unchecked work, and treating it as a failure, which fails work for a fault in the machine.'
    - action: amended
      by: architect
      at: 2026-11-19T16:29:40.033721Z
      reason: Replaces the retired word 'gate' in two places, with 'every step a change must pass' and 'the refusal', and rewords 'protected-path' and 'project-owned' into plain words, under the operator's November 8 rule and the inventory of coined words. The constraint, its scope, and what established it are unchanged.
    - action: amended
      by: architect
      at: 2026-11-28T23:59:54.403998Z
      reason: 'yoyodyne-ifd.429.327: says that the exact candidate revision is its content, the tree. A review of a head whose tree is identical to the candidate''s counts as the candidate''s review, named in the evidence, with the trees compared at landing; any difference and every conflict resolution still get their own review, and checks still run. Rejected: reading it as the exact commit, which repeats a review of unchanged content and protects nothing more. Read whole at main 64c0f23476f5.'
---

## Must hold

No action integrates or publishes a candidate without verifying trusted, typed evidence that every step a change must pass — acceptance of any change to a protected path, the configured checks, and independent review — approved the exact candidate revision being integrated. That evidence is minted only by the registered actions that performed those operations, and must not have been invalidated by any later change to the candidate, the check set, or the target branch. Graph topology, step naming, and reachability are never proof.

The exact candidate revision is its content: the tree the candidate commit carries, every file and its contents, and not the commit's parent, author or date. A review that approved a head whose tree is identical to the candidate's tree, as Git records the two trees, approved that candidate, and its evidence may be recorded as the candidate's review without a new review session. That evidence names the approved run, head, tree and reviewer session, and the action that lands the candidate compares the two trees itself at landing and refuses if they differ. Any difference in the tree, including one brought in by catching up with the target branch, and every resolution of a conflict, still needs its own independent review. The configured checks run on the candidate commit whatever the review evidence is.

A configured check that reports it could not run counts toward the configured checks only when its evidence names the check, why it could not run, and the exact candidate revision, and only beside at least one configured check that ran against that revision and passed. A candidate on which no configured check ran has not met the configured checks: it is not integrated, and it is held for the development manager to decide, without spending a repair attempt.

## Why

Once topology is data owned by the project, a definition can route directly to integration, and validation may miss the path a project writes next year. The refusal must therefore live in the action rather than in the graph: an integration reached by any route refuses for want of evidence, whatever the definition says. This binds every workflow nobody has written yet, which is the code that will never mention it.

A reviewer judges what a change does to the files, never which commit carries them, so a candidate whose tree is the approved head's tree is exactly what was approved. Binding review to the commit instead would buy a second review of unchanged content each time the queue builds a new commit for it, 44 times in the week to November 28, 2026, and the reviewer could find nothing new. The trees are compared at landing so that content changed after the earlier review is never landed on it, and the checks still run because they test the repository as it will land.

A check that could not run is a fact about the machine rather than the change, so recording it with its reason keeps the evidence honest without failing work for something outside it. Evidence that no check ran at all proves nothing about the revision, and accepting it would let a project whose every check cannot run merge unchecked work with only a status line to show for it. Holding that change for the development manager rather than repairing it is right because no change to the code makes a check able to run.
