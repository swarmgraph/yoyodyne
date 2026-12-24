---
id: entanglement-and-merge-affinity
kind: decision
title: Central code stays shared, its oversized files are split, and work touching the same files is ordered
covers:
    - internal/orchestrator/pipeline.go
    - internal/orchestrator/actions.go
    - internal/action
    - internal/readmodel
checked_at: 5e36bdbf203c6b38cb00a86e68321e57d84f13ab
built: partly built
parent: developer-runs
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-03T19:43:06.709111Z
    reason: 'Names the code this decision governs, for the work naming the code each design covers (yoyodyne-ihd7.8): the central pipeline file, both candidate homes of the action registry, and the read model folder that holds the rendering split one file per section. All seen on main 0fd4a681cc05. The text is unchanged.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-07T09:24:28.052167Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5326, for document-5326.1 under the automatic approval policy
---
# Central code stays shared, its oversized files are split, and work touching the same files is ordered

Part of: overview > developer-runs

**Decision.** The places where the harness concentrates on purpose (one read model, one pipeline, one governed vocabulary) are needed and stay. That each of them grew into a few very large files was an accident, and those files are split along boundaries that are already governed. The orchestrator's central pipeline file is broken up only through the action registry that the conversion to configurable workflows introduces, and in no other way. The rendering code is split into one file per section, behind the read model's boundary. Where work still collides after the split, it is ordered rather than restructured: the development manager records the files each item is expected to change, links items that overlap with a dependency so they run one after another, lets items that do not overlap run at the same time, and schedules work that touches the whole pipeline file for quiet hours. The scheduler reads that ordering for itself only once the readiness check that advises on it has been shown to work.

**Rejected.** Splitting the read model or the pipeline into a copy for each large piece of work: that builds surfaces that disagree with each other from the start. Breaking up the central pipeline file some other way ahead of the action registry: that leaves two competing ways of splitting one file. Treating two merges racing for the same target branch as code that is too tangled: the race is changes landing one at a time as designed, and the answer is ordering the work and making collisions less frequent, not new package boundaries.

**Consequences.** Large pieces of work that change the central pipeline file come after the milestone that wraps the pipeline's steps in actions, where the queue allows. Splitting the renderer is small, cheap work the development manager can break down now. The development manager's practice of recording expected files and dependencies starts now, and it becomes automatic only at the same point where the readiness check does.
