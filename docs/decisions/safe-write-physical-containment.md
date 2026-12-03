---
id: safe-write-physical-containment
kind: decision
title: One safe-write primitive proving physical containment; lexical checks rejected
covers:
    - internal/repowrite
checked_at: 2f6b385f5d230eb2e90ba9e69cb571d1363cbbfa
status: active
revisions:
    - action: created
      by: architect
      at: 2026-08-23T04:09:30Z
      reason: recorded while promoting the repository-confined-writes brief under the 2026-08-22 mandate; established by yoyodyne-ifd.136
    - action: amended
      by: architect
      at: 2026-12-03T12:17:13.718549Z
      reason: 'Design headers item (yoyodyne-ihd7.8): records internal/repowrite, the one shared writing routine this decision establishes, as the code the record covers. The Context section is resent word for word so no wording changes; listed the folder at commit 2f6b385f5d23.'
approvals:
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-12-03T12:17:13.718549Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4530, for document-4530.1 under the automatic approval policy
---

# One safe-write primitive proving physical containment; lexical checks rejected

**Status:** Accepted.

## Context

The August 21 security analysis confirmed that the artifact, invariant, and initialization writers could be led outside the repository through symlinks in existing path components, dangling symlinks treated as absent files, and check-to-use races. Symlinks are legal content in any repository Yoyodyne manages, so the topology under a write can never be trusted from its path string.

## Decision

All harness-owned writes to a declared root pass through one shared primitive that proves physical containment by descriptor-relative traversal, where the walk that validates is the walk that writes. The primitive exposes no unconfined write, and no caller can opt out.

## Rejected

- **Lexical containment** — prefix checks over cleaned paths — proven insufficient by the confirmed escapes: a clean string says nothing about what its components resolve to.
- **Resolve-then-write** (`EvalSymlinks` followed by an ordinary write): closes the symlink gap and reopens it as a time-of-check/time-of-use window between the resolution and the write.
- **Per-writer bespoke fixes**: three writers fixed three ways is three containment models to audit, and every future writer choosing a fourth. The confirmed defects were one class; the fix is one boundary.

## Consequences

- The repository-confined-writes design specifies the contract; the invariant `repository-writes-are-physically-confined` binds all future writers to it.
- A writer with a legitimate target outside the repository declares its root — worktree, state directory — rather than bypassing the primitive.
- The primitive is platform-sensitive; an alternative mechanism on any platform requires a revision to the design explaining how it closes the same gaps.
