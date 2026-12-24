---
id: markdown-source-of-truth
kind: decision
title: Repository Markdown is the human-readable source of truth
covers:
    - internal/artifact
    - internal/artifacthome
    - internal/governeddoc
checked_at: 4da41af5adcd30e6da706db3116f2c97e43c7b8e
built: built
parent: documents
status: active
revision: 4
changed:
    action: amended
    by: architect
    at: 2026-12-03T19:45:19.812036Z
    reason: 'Names the code this decision governs, for the work on naming the code each design covers (yoyodyne-ihd7.8): loading governed documents, which repository holds them, and reading one by path. Chosen from folder names on main 0fd4a681cc05; the text is unchanged.'
approved:
    policy: approvals.designs
    revision: 4
    by: harness
    at: 2026-12-07T09:01:37.065624Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5324, for document-5324.1 under the automatic approval policy
---
# Repository Markdown is the human-readable source of truth

Part of: overview > documents

**Status:** Accepted. This decision was made and acted on during the v1 design;
it was stated in [the v1 goals](../product/goals/v1-goals.md) until it was
moved here, because it is a decision about how Yoyodyne is built rather than
an outcome the product is trying to reach.

## Context

The traceable chain from brief to merged change is only useful if a person can
read it. It has to be reviewable by the same means as the code it governs,
diffable, versioned alongside the changes it justifies, and legible without
running Yoyodyne at all.

## Decision

The brief, goals, designs, specifications, decision records, and invariants are
Markdown files in a git repository the harness reads at a recorded commit. By
default that is the project's own repository, versioned beside the code they
govern. A project may instead keep them, with the tracker's export, in a
companion intent repository: a git repository of their own that the harness
holds under its machine home and that is pushed and cloned like any other, so
that a project built by Yoyodyne need carry nothing of Yoyodyne's in its own
repository. Which repository holds them is machine-local configuration, and it
changes nothing about what they are: the source of truth for artifact content,
read at a recorded commit, owned by role, revised through a log. Any
machine-readable metadata those documents carry travels with them in
the repository rather than in a separate store.

## Consequences

- Artifact content is versioned and reviewed through the same Git history and the
  same pull requests as code.
- Ownership of a document is an authorization boundary rather than a convention:
  a role that does not own a document proposes a change to it instead of writing
  one.
- A document's structure can be checked. That checking must distinguish documents
  that are expected to state goals from index and non-goals documents; see
  yoyodyne-ifd.43.
- Yoyodyne remains readable and auditable by someone who has never run it, which
  is what the product's traceability goal ultimately rests on.
- Where a companion intent repository is used, a change is evidenced by two
  commits, the code's and the intent's, and every check that resolves a
  governed document by path resolves it there;
  [the machine home](../designs/machine-home.md) says how. What the decision
  protects is unchanged: a person reads the companion repository exactly as
  they read this one.