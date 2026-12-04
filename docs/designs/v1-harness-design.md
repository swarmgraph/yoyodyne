---
id: v1-harness-design
kind: design
title: Yoyodyne V1 Harness Design
supports:
    - v1-goals
status: active
revisions:
    - action: amended
      by: architect
      at: 2026-10-02T03:00:00Z
      reason: Operator-approved Codex read-only inspection replaces the universal no-tools description for reviewers; integration authority remains with the harness.
    - action: created
      by: architect
      at: 2026-08-18T00:00:00Z
      reason: identity added with the artifact metadata schema and the document moved into the configured designs home, where nothing could refer to it before. The schema records revisions by role; the architect role does not run until yoyodyne-ifd.4 delivers it, its authority is held by the operator in the interim, and the operator's exercise of it is what the approvals entry below records machine-readably. The design's own prose is unchanged except where a later revision says otherwise.
    - action: amended
      by: architect
      at: 2026-08-19T03:42:06Z
      reason: the layout section claimed docs/product is the only part of the layout the harness reads; this branch itself reads the design from the designs home through the shared store assembly, and the sentence now names the three homes actually read.
    - action: amended
      by: architect
      at: 2026-08-19T11:20:17Z
      reason: the architect's first working session (conversation chat-11558d32) ratified this document's identity and both prior revisions as its own, and applied its four approved amendments - amendment-5c856a72 (staleness is derived rather than marked, with the directive-versus-edit boundary stated), amendment-e89cbe51 (the count is of artifact homes, and the layout reads more than the store), amendment-a3eb5ba4 (the operator's three controls over harness-chosen work, cooperative stops, durable selection reasons), and amendment-e43b8198 (the set of roles is fixed in the harness; authority is not configurable).
    - action: amended
      by: architect
      at: 2026-08-19T19:08:06Z
      reason: approved amendments c29b4954 (the enforcement section records the deterministic diff gate on artifact homes and the configuration directory), 10ba891d narrowed to a cross-reference (the ownership section points at the enforcement section rather than describing the gate twice), and 1185271f (the grant shape ratified - marker line, four fields with the notes exclusion stated as a trust boundary, directory grants covering contents, and the named-decided-change discipline with the reviewer finding), all from the developer on yoyodyne-ifd.98
    - action: amended
      by: architect
      at: 2026-08-19T22:05:06Z
      reason: approved amendment-632a607e from the developer on yoyodyne-ifd.103 - the operator decided post-merge sync belongs to machinery, and the local target is now caught up onto the forge's confirmed merge commit; the design said the opposite. The authoritative-branch rule is unchanged - the local branch moves first, is only ever fast-forwarded, and is never rewritten or reset - and the revision adds two constraints - the catch-up takes the target branch's promotion lease, and it happens only after the post-merge content check has passed
    - action: amended
      by: architect
      at: 2026-08-19T22:05:06Z
      reason: decided in the yoyodyne-ifd.102.1 triage review and transcribed as yoyodyne-ifd.107 - the reconciliation section's flat not-by-asking-again narrowed - administrator override never, a requirement only a person can satisfy never re-asked, and one re-arm per publication of the identical verified-unchanged already-authorized request permitted for a transient drop under the development manager's triage with its durable counter; a second drop escalates. Unblocks yoyodyne-ifd.102.7
    - action: amended
      by: architect
      at: 2026-08-23T16:29:31Z
      reason: the security section's path-validation bullet implied lexical checking suffices; the repository-confined-writes design supersedes that, and the bullet now points at it. Recorded during the 2026-08-22 scope-reconciliation promotions
    - action: amended
      by: architect
      at: 2026-08-23T16:29:31Z
      reason: the deferred list's unqualified "rich graphical interfaces" is contradicted by the operator's amended non-goals and the reduced-dashboard promotion; the bullet now bounds what stays deferred and points at the observability-and-dashboard design. Recorded during the 2026-08-22 scope-reconciliation promotions
    - action: amended
      by: architect
      at: 2026-08-23T16:34:32Z
      reason: approved amendments aab3b51c and 9fafa81a from yoyodyne-ifd.138 and yoyodyne-ifd.130.1, transcribed once the management-and-supervision brief reached the architect - the Agent Model absorbs the ratified contract's binding rules and the residency summary, and cross-references the management-and-supervision design as the owner of the machinery and the V1 boundary; the boundary is deliberately not duplicated here
    - action: amended
      by: architect
      at: 2026-08-23T18:42:25Z
      reason: the Codex backend subsection now records the operator's 2026-08-22 parking decision via the claude-only-v1-execution record, and the artifact model points at the artifact-contract specification as the normative home of the identity and shape rules, per approved amendment c84e23a5
    - action: amended
      by: architect
      at: 2026-08-31T15:58:12Z
      reason: the fixed-roles statement points at the authority-by-capability decision record and the configurable-workflows design, which refine it - authority semantics stay in Go while composition becomes protected operator-activated configuration only after behavioral parity - per the 2026-08-31 promotion of the configurable-workflows brief (yoyodyne-ifd.210)
    - action: amended
      by: architect
      at: 2026-09-01T19:15:00Z
      reason: approved amendments 309bd0a6 (yoyodyne-ifd.222) and b0934200 (yoyodyne-ifd.234) - the pull-request-body enumeration matches what ships with the rule's basis stated, and the closed-vocabulary policy moves from code comments into the design
    - action: amended
      by: architect
      at: 2026-09-01T19:15:00Z
      reason: 'yoyodyne-ifd.162 - the CLI table''s status entry matches shipped behavior: the four-line what-happened-what-remains report from yoyodyne-ifd.194 and yoyodyne-ifd.226, and the stream capabilities from yoyodyne-ifd.63; the line labels are taken from the shipped help text, which is authoritative for its own output'
    - action: amended
      by: architect
      at: 2026-09-01T19:35:00Z
      reason: approved amendment e0bff82e from yoyodyne-ifd.36, transcribed at ratification of the portable-agent-configuration design - the Configuration section defers to it on ownership, conversion, and bundle improvements
    - action: amended
      by: architect
      at: 2026-09-05T17:40:00Z
      reason: backfill of approved amendment edbbd603 (yoyodyne-ifd.100.1, decided 2026-08-23) which never reached this document - the publishing section now states the typed artifact write's publish shape a reviewer can verify from the repository; published under yoyodyne-ifd.280 after three reviewer reports and three spent runs measured the cost of its absence
    - action: amended
      by: architect
      at: 2026-09-07T20:00:00Z
      reason: yoyodyne-ifd.348 - the Agent Model points at the configurable-workflows authority-model section as the owner of the management bundles' contents
    - action: amended
      by: architect
      at: 2026-09-18T21:40:00Z
      reason: the Agent Model's context-bundle sentence points at the repository-read capability configurable-workflows now grants the management bundles, per the architect's 2026-09-18 ruling on the operator's design question
    - action: amended
      by: architect
      at: 2026-09-19T00:30:00Z
      reason: approved amendment 49e40071 from yoyodyne-ifd.357 (97f5e780 declined as superseded) - the after-merge check becomes containment of the unrewritten promoted commit under the recorded merge commit, which batched merges satisfy; the swept-in-content guarantee is retained at merge-commit granularity, with the per-merge change comparison recorded as the half still to implement
    - action: amended
      by: architect
      at: 2026-09-19T14:10:00Z
      reason: approved amendment f26b54b5 from yoyodyne-ifd.63 - the status entry prices four kinds, inter-role exchanges included, and the retired bin/yoyo-status goes unreferenced
    - action: amended
      by: architect
      at: 2026-09-25T04:00:00Z
      reason: yoyodyne-ifd.430.6 companion - the default roles gain the program manager as a pointer to its design, and the fixed set is stated as six
    - action: amended
      by: architect
      at: 2026-09-25T04:00:00Z
      reason: approved amendment 449888ae from yoyodyne-ifd.429.2 - committing is every invocation's and precedes the decision about it; publishing is the push and the request on top of the commit
    - action: amended
      by: architect
      at: 2026-09-25T04:00:00Z
      reason: approved amendment 16e163f9 from yoyodyne-ifd.429.5 - a protected target lands through its pull request and the local branch follows; the stranded-main stalls of 2026-09-20 and 09-24 are why
    - action: amended
      by: architect
      at: 2026-09-25T09:00:00Z
      reason: yoyodyne-ifd.265 companion - the recovery section points at the recoverable-and-terminal-failures design as the owner of the per-boundary taxonomy and the retry bounds
    - action: amended
      by: architect
      at: 2026-09-25T04:56:31Z
      reason: yoyodyne-ifd.434.2 - the state root becomes a machine-local key with an explicit precedence under the environment variable, a checkout-local marker refusing two processes on two roots, and the two surfaces that report it
    - action: amended
      by: architect
      at: 2026-09-26T07:00:00Z
      reason: yoyodyne-ifd.429.23 - a replay is re-reviewed whatever its diff, because review evidence is bound to the candidate revision and a byte-identical patch on a moved base is a new one; the ruling the configuration guide left to the architect is recorded
    - action: amended
      by: architect
      at: 2026-09-26T16:00:00Z
      reason: yoyodyne-ifd.375 - the harness may cut a release the product manager decided under the delegated cadence, as the opt-in approvals.releases defaulting to human, performed by the supervisor's pass and never an agent; the notes and readiness stamp land through the release item's reviewed run, so the cut writes nothing to main and pushes the tag alone
    - action: amended
      by: architect
      at: 2026-09-29T02:00:00Z
      reason: yoyodyne-ifd.434 - the state root's default is the machine home ~/.yoyodyne; the layout under it, the repository binding, and the migration are the machine-home design's
    - action: amended
      by: architect
      at: 2026-09-27T07:15:49Z
      reason: yoyodyne-ifd.437.12 - 'cadence' reworded to 'release schedule' in the release-tag subsection; the excuse on the term's row comes off
    - action: amended
      by: architect
      at: 2026-10-30T18:52:21.287031Z
      reason: 'Human merge approval keeps review (amendment-073b79b8, for yoyodyne-xps.1), first of two section revisions: the integration setting decides only who merges; under either value every change is checked, independently reviewed and repaired with the same budgets, and nothing reaches a merge, by the harness or by a person, that the reviewer has not approved. The table in ''How the two approvals compose'' follows in a second revision.'
    - action: amended
      by: architect
      at: 2026-11-20T18:28:39.178807Z
      reason: 'Git Model section only, resent from main 5aaceb26 after the first send was refused for an overlong reason. It brings the section into line with the merge queue design under execution.merge_queue: with the switch on, no pull request is opened for the run branch, the candidate opens as a draft and is merged directly under the promotion lease after reading the target, a moved target sends it back to be rebuilt, and the landing is confirmed on the target; with it off nothing changes. It replaces the eight uses of the retired word for a required check and names the Lead Product Manager. Part of the v1 promotion item yoyodyne-ifd.437.33 and the vocabulary item yoyodyne-ifd.437.21; two more v1 sections follow before the promotion item closes.'
    - action: amended
      by: architect
      at: 2026-11-20T19:12:25.753752Z
      reason: 'Work Execution and Integration section only, from main bdf3409f7. Steps 5 and 10 and the drift paragraph now agree with the Git Model section and the merge queue design: with execution.merge_queue on, no run branch is pushed or given a pull request, and the queue''s candidate is rebuilt, checked, reviewed again and merged under the promotion lease. With it off nothing changes. Second of three v1 sections for the promotion item yoyodyne-ifd.437.33; the Recovery and Idempotency section follows.'
    - action: amended
      by: architect
      at: 2026-11-20T19:58:47.73352Z
      reason: 'yoyodyne-ifd.437.33: the reconciliation part, the last v1 section that item needs. Reconciliation now says what a finished run owes with the merge queue on (nothing queued at the forge; waiting entries and unconfirmed candidates are left to the queue) apart from the queue-off case, which is unchanged in substance. Also replaces ''the original gate ran'' with plain words for yoyodyne-ifd.437.21. Written from main 8bb0de3a.'
    - action: amended
      by: architect
      at: 2026-11-20T21:05:39.599235Z
      reason: Runtime state subsection only, from main fc616859e. Replaces the retired phrase for the operator's pause with plain words naming yoyo pause, and rewords four joined-up compounds the word check refuses. No meaning changes. Part of the vocabulary item yoyodyne-ifd.437.21; the User Interaction section follows in a later revision, which will close that item for this design.
    - action: amended
      by: architect
      at: 2026-11-20T22:09:22.684512Z
      reason: 'User Interaction section only, from main 9ceb3e5d5590. Replaces the four uses of the retired word for a required step with plain words, rewords ''blast radius'' and joined-up compounds the word check refuses, and corrects the paragraph on how a conversation''s document reaches the repository: it lands through a reviewed run of its own, not the operator''s commit. Part of the vocabulary item yoyodyne-ifd.437.21; that item''s program-manager share waits for that design''s split.'
    - action: amended
      by: architect
      at: 2026-11-21T00:12:28.377678Z
      reason: 'yoyodyne-ifd.437.82: The release tag section only, from main 8d03f3a2c. Carries approved amendment-675d9b72: the automatic cut tags the commit the release notes name, which origin/main must contain, not the tip of main; notes and stamp are read from main; stamp, walkthrough and make check are judged at that commit; the cut refuses when no commit is named or it is not on main; the forge release text is the notes.'
    - action: amended
      by: architect
      at: 2026-11-21T14:09:19.640503Z
      reason: 'yoyodyne-hs28: point 5 of the five design corrections, and the last part left. The pull request body bullet said every request names its merge method; one left open for a person to merge names none, so the method is named only where the harness merges. Also rewords ''blast radius'' in plain words. Point 1''s program manager half needs no revision: that design points to tool-interface, which names both holders. Subsection read whole at main 8fcb9d337; nothing else changes.'
    - action: amended
      by: architect
      at: 2026-11-21T15:42:32.198464Z
      reason: 'yoyodyne-ifd.437.67: The release tag section only, copied from main cdcd0559a79a. ''the adoption walkthrough'' becomes ''the getting started walkthrough'', the last place in the three designs that item names; nothing else in the section changes.'
    - action: amended
      by: architect
      at: 2026-11-21T17:21:45.303705Z
      reason: Program manager subsection only, copied from main 6c195eec0. Replaces 'never gates an admission' with plain words, names the Lead Product Manager, and rewords 'collapsed events', 'triage', 'mints' and two joined-up compounds the word check refuses. Nothing the role may do changes.
    - action: amended
      by: architect
      at: 2026-11-21T18:49:29.869694Z
      reason: 'The deferred section still called the dashboard read-only, which has been out of date since the operator amended the v1 non-goals on October 11, 2026: the dashboard may take his own decisions, recorded as the command line records them, and stays local with no work state of its own. Three other bullets are reworded in plain words with the same meaning. No design decision changes.'
    - action: amended
      by: architect
      at: 2026-11-22T16:10:48.880828Z
      reason: One subsection only, copied from main 828db957. The reviewer paragraph said a Claude Code reviewer is refused every tool; since the change the operator approved on October 18, and as the provider adapters design records as built, it has read and search tools over the run's worktree and a shell limited to git commands that only read, while management roles hold none. Also rewords one joined-up compound. Nothing else changes.
    - action: amended
      by: architect
      at: 2026-12-04T01:18:20.696932Z
      reason: 'Giving every design a list of the code it describes (yoyodyne-ihd7.8): records that this overview design lists no code, and why. Naming the whole harness would mark it as behind after nearly every change and pay for checks that tell nobody anything. Naming only cmd/yoyo was rejected because other designs describe that code more exactly. Only the Status section changes.'
approvals:
    - revision: 0
      by: operator
      at: 2026-08-19T03:48:10Z
      reason: 'Approved by the operator in conversation on 2026-08-18: bringing this design under governance with identity frontmatter, recorded while the operator holds the architect''s authority pending yoyodyne-ifd.4.'
    - revision: 1
      by: operator
      at: 2026-08-19T03:48:10Z
      reason: 'Approved by the operator in conversation on 2026-08-18: the layout section now names the three homes the harness reads instead of claiming docs/product is the only one.'
    - policy: approvals.designs
      revision: 29
      by: harness
      at: 2026-10-30T18:52:21.287031Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2001, for document-2001.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 30
      by: harness
      at: 2026-11-20T18:28:39.178807Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3200, for document-3200.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 31
      by: harness
      at: 2026-11-20T19:12:25.753752Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3208, for document-3208.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 32
      by: harness
      at: 2026-11-20T19:58:47.73352Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3221, for document-3221.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 33
      by: harness
      at: 2026-11-20T21:05:39.599235Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3231, for document-3231.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 34
      by: harness
      at: 2026-11-20T22:09:22.684512Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3242, for document-3242.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 35
      by: harness
      at: 2026-11-21T00:12:28.377678Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3274, for document-3274.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 36
      by: harness
      at: 2026-11-21T14:09:19.640503Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3324, for document-3324.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 37
      by: harness
      at: 2026-11-21T15:42:32.198464Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3328, for document-3328.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 38
      by: harness
      at: 2026-11-21T17:21:45.303705Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3333, for document-3333.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 39
      by: harness
      at: 2026-11-21T18:49:29.869694Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3337, for document-3337.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 40
      by: harness
      at: 2026-11-22T16:10:48.880828Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3472, for document-3472.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 41
      by: harness
      at: 2026-12-04T01:18:20.696932Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5011, for document-5011.1 under the automatic approval policy
---

# Yoyodyne V1 Harness Design

## Status

This document records the agreed v1 design and the implementation sequence for reaching self-hosting early. Beads issue `yoyodyne-fmk` tracks completion of this design. Epic `yoyodyne-ifd` and its dependent milestone issues track implementation, which belongs in Beads rather than a Markdown task list.

The most recent implementation of this system is described here: https://github.com/mason-bryant/yoyodyne

This design deliberately names no code in its header. It describes the whole harness at the level of roles, stores and boundaries, and every part it describes has its own design, decision or part description that names the code it covers and is checked when that code changes. If this design named the code too, nearly every change landed would mark it as behind the code and pay for a check whose answer would almost always be that the overview still holds. The alternative of naming only the command entry point, `cmd/yoyo`, was rejected because this design says nothing about how that code works that the designs for the command line and for configuration do not say more exactly. When a statement here and a design that names the code disagree, the design that names the code describes what is built, and this document is revised to match.

## Summary

Yoyodyne is a local, single-operator harness that coordinates configurable AI agent roles to turn a product brief into goals, designs, implementation work, reviewed changes, and an integrated codebase. It aims to run development nearly autonomously: the human's routine interface is the product manager agent, and directing any other agent is an override rather than part of the loop. Claude Code is the default execution backend. Codex is an optional backend for all six roles under the adapter-owned tool-access policy. The managed project may be written in any language; Yoyodyne's own implementation language is not imposed on it.

V1 supports one product and one Git repository at a time. Its identifiers, configuration, and storage boundaries must allow later support for multiple products, repositories, and remote workers without changing the core domain model.

The implementation is deliberately sequenced around a narrow walking skeleton. Once Yoyodyne can take one Beads task, run one developer in an isolated worktree, execute deterministic checks, and preserve the result, that partial harness will be used to build later milestones. Automatic review and integration complete the self-hosting loop before the product-management hierarchy and concurrency are filled out.

## Goals and Non-goals

The goals this design serves, and the non-goals that bound it, are product intent rather than design, so they live with the product manager's artifacts rather than here: [the v1 goals](../product/goals/v1-goals.md) and [the v1 non-goals](../product/goals/v1-non-goals.md). They were moved out of this document unchanged, because [artifact ownership](#artifact-ownership) assigns the goals to the product manager, and intent stated in an architect-owned document is intent the owning role does not hold.

Invariant 1 below is what binds this design back to them: every design and implementation item must trace to at least one active goal.

## Design Invariants

1. Every design and implementation item must trace to at least one active goal; every active goal must support the product brief.
2. Upstream artifact ownership is enforced. Non-owners may propose changes, but cannot directly revise upstream intent.
3. A user directive applies regardless of which agent received it and remains discoverable until superseded or retired.
4. Ambiguous user intent pauses affected work until the product manager obtains clarification.
5. Artifact-changing directives pause affected work until the canonical artifacts and derived work are reconciled.
6. Developers only work in harness-created, validated worktrees; they never share a writable checkout.
7. Integration requires configured deterministic checks and an independent reviewer verdict. Routine human merge approval is not required.
8. Agent processes are ephemeral. Logical identities, decisions, assignments, sessions, and outcomes are durable.
9. The harness owns orchestration state transitions. Model output may recommend a transition but cannot bypass its preconditions.
10. All provider-specific behavior stays behind a capability-aware backend boundary.
11. The harness assumes no language, build system, or test framework in the managed project. Verification is the commands the project declares, run in the worktree; the harness decides only whether they passed.

## Product and Artifact Model

The canonical intent graph is:

```mermaid
flowchart LR
    B["Product brief"] --> G["Goals"]
    G --> D["Designs and specifications"]
    D --> W["Beads work items"]
    W --> C["Code changes"]
    C --> V["Checks and reviewer verdict"]
    V --> I["Integrated product"]
    D --> R["Decision records"]
    R --> N["Invariants"]
    N -. constrain .-> D
    N -. constrain .-> W
    N -. constrain .-> C
    U["User directives"] -. constrain .-> B
    U -. constrain .-> G
    U -. constrain .-> D
    U -. constrain .-> W
    U -. constrain .-> C
```

Each canonical Markdown artifact has a stable ID and machine-readable metadata; [the artifact contract](artifact-contract.md) is the normative statement of the schema and shape. The exact schema may evolve, but it must identify:

- artifact ID and type;
- owning role;
- lifecycle status;
- upstream artifacts it supports;
- revision or content hash used to derive downstream work;
- approval state when approval is configured.

The harness validates references and reports orphaned goals, designs, and work. It does not infer that an unlinked artifact is acceptable merely because its prose appears related.

### Artifact ownership

| Artifact or state | Owner | Other roles may |
|---|---|---|
| Product brief and goals | Product manager | Ask questions and propose amendments |
| Designs and specifications | Architect | Identify risks, ask questions, and propose amendments |
| Decision records and the invariants extracted from them | Architect | Propose a decision, ask for an invariant, and report one a change would violate |
| Development plans and task decomposition | Development manager | Report dependencies, blockers, and side effects |
| Assigned code change | Developer | Modify code within the assigned worktree and task scope |
| Review verdict | Reviewer | Request repairs or approve against the design and checks |
| Workflow state, worktrees, checks, integration, and publishing | Harness | Agents may request actions but cannot bypass policy |

Ownership is an authorization boundary, not merely a prompt convention. A developer discovering a design problem creates a proposal or question for the architect; it does not edit the design and continue as if the change were approved. For a developer's worktree that boundary is enforced deterministically rather than asked for: its diff is refused on the artifact homes before review, as [what is enforced, and what is not](#what-is-enforced-and-what-is-not) records.

Two rows are worth reading deliberately. The architect's decision home is *additional* to designs rather than a move: designs and specifications stay with the architect, and the decision record is where the reasoning that produced one is kept after the design itself has moved on. The development manager, by contrast, owns no repository document at all. Its decomposition is the Beads work — items, dependencies, and acceptance criteria — so "development plans" names state in the tracker rather than Markdown in the repository, and the harness enforces that ownership over work items instead of over files.

### Decision records and invariants

A decision record and an invariant are complementary rather than two names for the same artifact, and the architect owns both.

A **decision record** — an ADR, in the usual naming — is the durable history of one decision: what was chosen, what was rejected, and what forced the choice. It is written once and afterwards only gains a status — accepted, superseded by a later record, retired. It is not edited to stay current, because a record revised to match today's system stops recording the decision anybody actually made.

An **invariant** is the live constraint extracted from such a decision: what must still hold, stated tightly enough that a developer can be held to it and a reviewer can find a violation. It is amended and retired as the system changes, and the set of active invariants is the answer to what currently holds.

Using either as the other fails predictably. Edit decision records to keep them current and the decision history rots away; leave the live constraints buried in historical prose and nothing can say which of them still apply. Recording a decision is also not sufficient on its own: an invariant nobody puts in front of a developer constrains nothing, so delivering the relevant ones into the developer's context and the reviewer's evidence is what turns a written constraint into an enforced one.

The [Design Invariants](#design-invariants) above are this document's own instance of the second kind — constraints extracted from the decisions that produced this design and stated so they can be enforced rather than rediscovered.

## Agent Model

An agent definition separates four concerns:

- **Role:** responsibilities, authority, inputs, expected outputs, and escalation behavior.
- **Identity:** a stable logical instance with assignments and durable history.
- **Backend:** Claude Code or Codex execution mechanics.
- **Policy:** model selection, permissions, timeouts, retries, and resource limits.

The local Claude Code or Codex process is not the agent's durable identity. Each execution receives a context bundle reconstructed from canonical artifacts, active directives, the assigned Beads item, relevant decisions, and any resumable provider session. The management roles may also have the harness read a named repository path for them, at a recorded commit and as evidence, under the capability [configurable-workflows](configurable-workflows.md#the-authority-model) grants; the reviewer may not. This bounds stale conversational memory and prepares the domain model for remote workers later.

### Default roles

#### Product manager

- Owns the product brief and goals.
- Conducts most interaction with the user through an interactive CLI chat.
- Ensures every goal supports the brief and is specific enough to design against.
- Records directives received by any agent and coordinates reconciliation.
- Requests clarification when intent is ambiguous; affected work remains paused.

#### Architect

- Translates goals into designs and specifications.
- Maintains traceability from each design to its supporting goals.
- Defines boundaries and compatibility expectations so parallel specifications can be implemented safely.
- Records the decisions behind those designs, and creates, amends, and retires the invariants extracted from them.
- Evaluates downstream discoveries and owns resulting design amendments.

#### Development manager

- Converts approved designs into Beads work with dependencies and acceptance criteria.
- Considers side effects and integration order.
- Assigns work to developers and manages retries, replanning, and reassignment.
- May fetch additional product or design detail rather than receiving the entire product history in every prompt.

#### Developer

- Receives a bounded work item, relevant design, directives, and manager guidance.
- Works only in the assigned worktree.
- Runs local checks and returns structured results, questions, and discovered risks.
- Proposes upstream changes instead of making them directly.

#### Reviewer

- Is independent of the developer execution that produced the change.
- Reviews the diff against the work item, design, directives, and configured checks.
- Returns a structured approve-or-repair verdict with actionable findings.
- Does not integrate the change directly.

#### Program manager

- A sixth role, specified in [program-manager](program-manager.md): configured instances each own one lane, a tracker label, and admit and order work only inside it.
- Watches one outcome across the other roles' work on a schedule and when the events it watches arrive, and keeps a lane report it rewrites each pass.
- Asks the Lead Product Manager for everything outside its lane in one digest per pass, and never holds up an admission.
- Writes no code, decides no recovery of a stopped run, and creates no evidence of checks or review.

The management bundles' contents — what the development manager and the Lead Product Manager may do rather than only record — are owned by [configurable-workflows](configurable-workflows.md)' authority model section. The set of roles is fixed in the harness, and is six since the program manager was added by a change to it. What a project configures is which agents fill those roles, how many, and each one's backend, model selector, and persona. Role authority and which tools each role may use — including the reviewer running with read-only access — are derived from the role in code and are not configurable: authority a project could declare is authority a project could widen, and the ownership model rests on it. Adding or redefining a role is a change to the harness, not to a configuration file. How that fixed set comes to rest on capabilities, with authority semantics staying in Go while composition becomes protected configuration the operator activates after behavioral parity, is governed by [authority-by-capability](../decisions/authority-by-capability.md) and the [configurable-workflows](configurable-workflows.md) design. Role and backend combinations are validated against the effective configuration before work is claimed, and an unknown role name must be refused at load. The `Capabilities` negotiation in the backend boundary is untouched by this: what a backend can do is a genuinely varying fact.

### Management and supervision

The management roles coordinate through the contract [management-and-supervision](management-and-supervision.md) records: persisted, typed requests the harness delivers by invoking the target role itself, under lease, bounded by cycle, cost, deadline, and deduplication. Its binding rules, stated here because they govern the agent model whole: the harness is the only component that invokes a role or execution agent; requests and responses are persisted and attributable, and a request is complete only when durable state records its outcome; product, architecture, and delivery authority remain distinct even when roles share a conversation; no user interface, Slack process, or model-provider session owns private workflow truth; and every mutation validates against current durable state, committing atomically or rejecting as stale.

Process residency belongs to the same contract. What runs today: run processes, conversation-holding chat processes, the Slack sink under the product manager's supervision, and the dashboard command. The conversation lease — per agent, single holder — is the reattachment primitive, and its single-holder rule is load-bearing wherever two clients could reach one agent. The full residency rules, the interim chat-spawned shape, and the headless service it is on the way to are the management-and-supervision design's to state.

## User Interaction, Directives, and Approval

V1 provides an interactive CLI conversation with the product manager plus one-shot administrative commands for status, inspection, directives, and agent interaction. The conversation with the product manager is the intended routine interface: stating intent, approving the brief and goals, and answering escalated questions should be the whole of normal operation. The user may also address any other agent directly, but that is an inspection, recovery, and override path rather than part of the loop. A directive received by an agent further down the hierarchy is still enforceable everywhere within its scope.

A directive record contains at least:

- stable ID, text, author, timestamp, and scope;
- receiving agent and acknowledgement state;
- affected products, goals, designs, tasks, agents, or files when known;
- whether it changes canonical artifacts;
- reconciliation status and links to superseding directives.

Operational directives take effect immediately. A directive that changes the brief, a goal, or a design pauses affected downstream work, routes reconciliation to the owning role, and resumes only after the canonical chain is consistent. If the directive is ambiguous, the product manager asks the user and work remains paused.

**How a document written from a conversation reaches the repository.** A typed artifact write, a document created or revised from a conversation, is confirmed under its kind's approval setting: automatically where that setting says so, or by the operator where it asks him. A confirmed document reaches the target branch through a reviewed run of its own that changes only that file, with the project's configured checks and an independent reviewer approving it before it lands, as [the document landing design](document-landing-route.md) describes. The harness never commits to the primary checkout, never branches it, and never opens a pull request from a conversation outside such a run: there is no path into the target branch except a reviewed run or the operator's own hand.

Staleness is derived rather than marked. What a change upstream leaves unanswered downstream is computed from the artifacts' own revision logs and the tracker's admission times and reported by `yoyo stale`; it stops, closes, blocks and reorders nothing, and it reads a hand edit exactly as it reads an amendment made through the harness. There is no stored flag: an artifact stops being reported when its owner records a later revision, and a work item stops when it closes. Anything that would clear staleness by other means is building a second account of it that can disagree with the documents.

The boundary is deliberate: a directive pauses work, and an artifact edited directly pauses nothing. A harness that paused the queue on every edit to a goal's wording would teach an operator not to edit, and the derived staleness report is what covers the gap.

The operator's control over work the harness chose for itself is three separate actions, deliberately not one: stop a single run; hold intake, so nothing more is selected while work already running finishes; and stop everything, which holds intake first and then stops each run in flight. The order matters, because holding first is what stops it becoming a race against the next selection. An item the operator named is not subject to the hold; naming it is the operator deciding it is the exception. A stop that crosses a process boundary is a cooperative request, written beside the run and honored at the stopping process's next provider call boundary, not a kill: a generation already streaming is paid for, killing it costs the work again, and a run that has not given up within the grace is reported as still in flight rather than described as stopped. The harness stops a provider invocation itself only for a stall or an exhausted budget, the one asymmetry with operator stops. Every run records why its item was selected, in durable run state, and the absence of a reason is reported as such rather than rendered as a missing line: a run nothing accounts for is indistinguishable from work happening behind the operator's back.

By default, the human explicitly approves the initial brief and goals after discussing them with the product manager. Further approvals below those can be configured but are off by default. This approval policy does not add a routine step in which a person approves each merge: once a project enables automatic integration, verified and independently approved code is integrated without further human action, which is what makes running nearly autonomously possible.

The shipped bundle nevertheless defaults `approvals.integration` to `human`. That is deliberate and is not a retreat from the autonomy goal: a project opts in to automatic integration explicitly. What the setting decides is who merges, and nothing else. Under either value every change goes through the same configured checks, the same independent reviewer, and the same repair rounds with the same budgets, and no change reaches a merge, by the harness or by a person, that the reviewer has not approved. A setting that skipped review would let a change reach a person's merge button unreviewed, which the review goal forbids whoever presses it. Under `human` the harness stops once the reviewer approves and leaves the merge to a person, and never merges the change itself; under `automatic` it merges, and the harness refuses that setting unless deterministic checks and an independent reviewer actually exist. Autonomy is something a project turns on once it has the checks and the review to justify it, rather than something inherited silently by any repository that adds a configuration file.

`approvals.publishing` defaults to `human` for the same reason and a stronger one: pushing a branch and opening a pull request is visible outside the machine the harness runs on, so it is opted in to rather than inherited. It is a separate approval from integration because it reaches further, not because it adds a step a person must take: a project that enables both publishes, merges, and cleans up without further human action. A project that enables publishing and leaves the merge to a person has its pull request opened only after the reviewer approves, so an open pull request carries only an approved change. The two approvals compose rather than imply one another, and [the Git model](#git-model) sets out what each combination produces and what stays authoritative.

## Persistence Boundaries

### Repository Markdown

Human-readable product intent lives with the product repository. A recommended initial layout is:

```text
docs/
  product/
    brief.md
    goals/
  designs/
  specifications/
  decisions/
    invariants/
.yoyodyne/
  config.yaml
  personas/
```

These files are reviewable with the code and are the source of truth for their content. Beads records their workflow state and relationships but does not replace them with issue descriptions.

`decisions/` is the architect's decision home: one file per decision record, with the invariants extracted from them in `invariants/` beneath it, kept in their own directory because [the two have different lifecycles](#decision-records-and-invariants). It sits next to `designs/` rather than replacing it, and the development manager has no counterpart directory because its output is Beads work rather than Markdown.

One word does double duty across this layout, and the two senses are worth separating. The `specifications/` directory above holds the architect's specifications — the detailed form of a design, which [artifact ownership](#artifact-ownership) assigns to the architect in the same row as designs. The `product.specifications` *setting* is a different thing that happens to share the word: it names the single directory the product manager reads product intent from, which is `docs/product` by default. The shared store assembly reads three artifact homes — `docs/product` (this `product.specifications` setting), `docs/designs`, and `docs/decisions`, with the invariants directory excluded and read by `yoyo invariant` instead — one assembly shared by the commands and the repository tests. The architect's `specifications/` directory in the layout above is not among them. The layout block shows more than the store reads: `.yoyodyne/config.yaml` and `.yoyodyne/personas/` are read by configuration discovery and persona loading, which is why the count here is of artifact homes rather than of directories. [Configuration](../configuration.md#product-specifications) is the reference for it.

Everything under `.yoyodyne/` is machine-independent and belongs in version control. A single `.yoyodyne.yaml` file at the repository root is still accepted so an existing project keeps working without being migrated; when both exist in one directory, the directory form wins.

### Beads

Beads is a required v1 dependency and the durable source of truth for:

- work items, status, dependencies, blockers, and assignments;
- directive records and reconciliation work;
- approval records and durable questions;
- links from work to canonical artifact IDs and revisions;
- retry, handoff, and discovered follow-up work.

The harness uses the `bd` CLI through a narrow adapter in v1. Domain code must not depend on raw command output outside that adapter, leaving room for a different Beads integration mechanism later.

### Runtime state

Provider event streams, process metadata, locks, caches, and temporary run state live outside the product repository under a state directory suited to the operating system. Durable outcomes are summarized into Beads. Worktrees also live outside the primary checkout by default. Where that state directory is may be set for the machine: `state_root` in the machine's own `machine.yaml` under the configurations home, and never in the project file, which is committed and describes no machine — a `state_root` in a project configuration is refused at load by name. Resolution is `YOYODYNE_STATE_HOME`, then the machine key, then `XDG_STATE_HOME/yoyodyne`, then the platform default, in that order, the variable winning as the explicit instruction it already is. Every process that opens the root records the root it resolved in `.git/yoyodyne/state-root` of the primary checkout, and a process resolving a different root refuses to start naming both, so one product's state is never split across two roots by two layers; moving it is stopping the product, moving the directory, changing the setting, and removing the marker. `yoyo config show --origins` names the layer the root came from, and `yoyo doctor` reports the root, its origin, and whether the marker agrees. Secrets and provider credentials remain managed by the provider CLIs — including the forge CLI publishing uses — and are never copied into Beads, into project Markdown, or into an agent's prompt or context bundle. That is a statement about what the harness puts in front of an agent; it is not a claim that the credentials are unreachable from a process the harness started. See [what the Git model enforces](#what-is-enforced-and-what-is-not).

The root's default is the machine home `~/.yoyodyne`, and what lies under it —
one directory per project named by `product.id` and bound to its repository, the
operator's pause, which `yoyo pause` sets for the whole machine, and the accounts
at the top, and the migration from the platform's earlier default — is
[the machine home design](machine-home.md).
The key, this precedence, the one resolver, and the guard are unchanged by it;
the guard's marker records the home the repository is bound into.

All durable records include `ProductID` and, where applicable, `RepositoryID`, even though v1 configures exactly one of each.

The closed vocabularies of the durable run state's schema stay closed: a reader may rely on the recorded set. An addition to a producing vocabulary is a deliberate act held by a conformance test that forces every consumer to be updated together, rather than by a refusal at save time — which would make older binaries reject records newer binaries legitimately wrote.

## Backend Boundary

The harness uses coding-agent CLIs as subprocess backends. A conceptual Go interface is:

```go
type AgentBackend interface {
	CheckAvailability(ctx context.Context, cfg BackendConfig) error
	Capabilities(ctx context.Context, cfg BackendConfig) (Capabilities, error)
	Start(ctx context.Context, req RunRequest) (Run, error)
	Resume(ctx context.Context, req ResumeRequest) (Run, error)
}
```

`RunRequest` contains the role instructions, context bundle, repository and worktree identity, permission policy, desired structured result, and correlation IDs. A run emits normalized events such as:

- run and turn started;
- agent message;
- tool or command started/completed;
- file change observed;
- usage reported;
- run completed, failed, cancelled, or timed out.

The harness persists the provider session ID when available, but does not assume all backends support identical resumption, event, tool-control, or usage features. `Capabilities` makes those differences explicit.

### Claude Code

Claude Code is the default backend for every v1 role. The adapter uses its non-interactive, structured-output mode and existing local authentication. The first walking skeleton only needs the developer path; manager and product-role prompting is added later.

### Codex

The original [Claude-only V1 decision](../decisions/claude-only-v1-execution.md) deferred Codex. The current [provider adapter contract](provider-adapters-and-endpoints.md) admits it for all six roles. Its adapter uses `codex exec`, JSONL events, native resumable sessions, and explicit sandbox settings: worktree-write for developers and read-only inspection for other roles. Codex is not required to match every Claude Code feature. Unsupported role/backend or policy combinations fail validation before work is assigned.

Codex authentication is delegated to the locally installed CLI. It may use ChatGPT subscription authentication or an API key; the harness reports the active/missing state but never manages account credentials.

## Configuration

Agent definitions and behavior are configurable, while invariants — and role authority, which no configuration can grant or widen — remain enforced in code. The executable ships a versioned, read-only bundle of agent definitions and personas, so a project records only what is genuinely its own and never needs access to the Yoyodyne source checkout. What a project owns versus inherits, moving between the explicit and inheriting shapes, and how a bundle improvement reaches a materialized project are governed by [portable-agent-configuration](portable-agent-configuration.md). A project inherits the bundle by name and overlays what it changes:

```yaml
version: 1
extends: builtin:v1

product:
  id: yoyodyne
  repository: .

approvals:
  integration: automatic

checks:
  - go test ./...
  - go vet ./...

agents:
  developer:
    model: claude-opus-5-20260514
  reviewer:
    persona:
      version: house-1
      path: personas/reviewer.md
```

That is a complete configuration. The five default agents — product manager, architect, development manager, developer, and reviewer — come from `builtin:v1` with a role, a backend, a model selector, an instance count, and a versioned persona each. Three layers produce the effective configuration, later ones winning: harness defaults, the named bundle, then the project file. A field a layer does not mention is inherited; a field it does mention replaces the inherited value, except that `checks` is replaced as a whole list rather than concatenated, and a `persona` override replaces the inherited persona completely rather than merging into it. Removing an inherited agent is explicit, so an agent is never lost by being accidentally omitted.

The `checks` above are this project's own, and they are the harness's only view of the managed project's toolchain. Each entry is a shell command run in the worktree; the harness decides whether it passed and nothing else. A TypeScript, Python, or Java project declares its own commands in exactly the same place, which is what keeps the harness language-agnostic without needing per-language support.

`version` is the one field a project never inherits: it must be declared even when `extends` names a bundle that declares its own, so a file written against a different schema fails rather than loading as whatever the bundle happened to say. A configuration with no `extends` key is a complete standalone file that inherits only the harness defaults; that is the pre-directory shape, and it still loads unchanged.

Personas specialize how an agent works and can never grant it authority: the immutable role contracts are enforced in Go and prefix the configured guidance in the prompt. A persona `path` is relative to the project `.yoyodyne` directory and must name a Markdown file inside it. Configuration loading rejects unknown keys, unknown bundles, unsafe or non-Markdown persona paths, unknown role capabilities, invalid ownership, unsupported provider combinations, and automatic integration without both checks and review. Validation runs against the effective configuration, so a combination no single layer expressed still fails before any work is claimed.

[Configuration](../configuration.md) is the operator-facing reference for the layout, precedence, merge semantics, and inspection commands.

## Work Execution and Integration

For each ready development item, the harness:

1. Validates that its design and goal references are current and that no applicable directive is unresolved.
2. Reserves the item and creates a uniquely named branch and worktree outside the primary checkout.
3. Builds the developer's bounded context and starts the selected backend.
4. Streams normalized events and persists enough state to diagnose or recover an interrupted run.
5. Commits whatever each developer invocation left in the worktree, under the harness identity. When the project enabled publishing and the merge queue is off, it also pushes the run branch and opens or updates its pull request. With the merge queue on, it pushes nothing and opens no pull request for the run branch, as [remotes and pull requests](#remotes-and-pull-requests) says.
6. Runs configured deterministic checks in the worktree.
7. Runs an independent reviewer with the work item, design, directives, diff, and check results.
8. On repair, returns findings to the same developer for up to two attempts by default.
9. After the retry limit, returns control to the development manager to replan or reassign.
10. On success, with the merge queue off, revalidates the target branch, integrates automatically, publishes the promotion, records the outcome, and cleans up the worktree. With the merge queue on, the approved change waits in the queue instead: the queue builds a candidate on the target as it stands, checks it and has it reviewed again, and merges it under the target branch's promotion lease, and the outcome is recorded once the landing is confirmed on the target.

The harness performs Git lifecycle operations directly; agents do not create, assign, merge, or remove their own worktrees. Before any cleanup, the harness resolves and validates the exact recorded path and refuses broad or unresolved targets.

If integration encounters drift or conflicts, the change is not force-merged. With the merge queue off, the development manager receives a new reconciliation decision with the current target state. With it on, a target that moved sends the candidate back to be rebuilt on the new target, with no repair attempt spent, and what becomes of a candidate that cannot be rebuilt cleanly is [the merge queue design](integration-through-a-merge-queue.md)'s to say. Failed or interrupted worktrees remain discoverable until safely resumed or explicitly retired.

## Git Model

Every Git write the harness makes is its own. An agent is asked to edit files and nothing else: no role is given a credential, a tool, or a request that would have it commit, push, or merge, and the harness routes none of those through one. Roles decide, the harness performs.

### What is enforced, and what is not

The distinction matters, because "the harness never asks an agent to do this" and "an agent cannot do this" are different claims and only some of them hold.

**Enforced in code.** A run's worktree may only be at the HEAD durable state recorded: the base commit it was created at, or the exact commit the harness itself made. Anything else fails the ownership check that review, integration, and publishing all go through, and the run stops there. That check is a comparison against a recorded hash rather than a judgement about what a commit looks like — a developer has a shell in its worktree and the harness's commit identity is a constant in this repository, so an imitated commit is easy to produce and worth nothing, because it is not the hash run state already named. The rest of what integration requires is enforced the same way: promotion requires passing checks, an approving verdict, two demonstrably independent provider invocations, and a fast forward from the recorded base.

**Enforced for the reviewer specifically.** The reviewer runs with read only access that its adapter enforces. On Claude Code it is given tools that read and search files in the run's worktree, and a shell limited to git commands that only read; it holds no tool that writes, and the management roles on Claude Code are given no tools at all. Codex permits repository inspection under its native read only sandbox with tool network access, escalation, and external integrations disabled. Codex reads are not confined to the repository. The reviewer supplies its verdict and the harness performs integration; how each provider enforces this is described in [provider-adapters-and-endpoints](provider-adapters-and-endpoints.md).

**Enforced for the developer's diff.** A developer's diff that touches a configured artifact home — `docs/product`, `docs/designs`, or `docs/decisions`, as configured — or the project's `.yoyodyne` directory is refused deterministically, before any check runs and before any reviewer sees it, unless the work item's own text grants the path. This is the ownership boundary holding against an editor in a worktree, not only against writes through the artifact store: a developer that edits a document it does not own no longer depends on its contract or the reviewer to be caught, because the harness's check of the diff refuses it outright. The paragraph below is unchanged by this — it is about pushing and merging, and that check grants no credential and removes none.

A grant is a marker line in the work item's own text, read from the title, the description, the design guidance, and the acceptance criteria — and never from the notes. That exclusion is a trust boundary rather than a formatting choice: the harness appends run records written by agents to an item's notes, so a grant readable there would let a developer's own run summary grant its next attempt access to protected paths. A grant naming a directory covers its contents. A grant is written by whoever authors those fields — the operator, the Lead Product Manager at admission, the development manager in decomposition — and it should name the decided change it exists to record: the approved amendment or operator decision whose recording is being delegated. The legitimate use of the exception is delegating the recording of an already decided change, never delegating the deciding, so the reviewer is instructed that a grant with no decided change named behind it is a finding.

**Not enforced for the developer.** There is no equivalent for pushing or merging from the developer's side. A developer has a shell in its worktree, its process runs under the operator's account, and the forge CLI keeps its credentials there, so an agent that went looking could reach them; what stands in the way is the sandbox its backend applies and the harness contract in its prompt, not a boundary this design guarantees. Treat "no agent pushes" as a statement about what the harness does, not as an invariant it enforces.

What limits the damage is that the authoritative branch is the local one. Work an agent pushed by itself is not integrated by having been pushed, and a pull request an agent merged behind the harness's back moves the remote target away from the local one — which the harness's own remote target check then refuses rather than resolving by force, reporting an outstanding publication for a person to look at. Closing the gap properly needs the backend boundary to scrub or withhold forge credentials for the developer role, which is deferred rather than done.

### Local branches

One run means one worktree outside the primary checkout and one branch created for it, from exactly the branch the work will be promoted into. That target is fixed before any work starts and recorded, so a resumed run promotes into the branch it was written against rather than whatever happens to be checked out later. Promotion is a fast forward and nothing else: the target must still be at the recorded base commit, and the update is a compare and swap onto exactly the commit the harness made. Nothing is forced, rebased, or reset.

A change replayed onto a target that moved is a new candidate revision, and it is reviewed again whatever its diff looks like. A patch identical byte for byte on a new base is not the change the reviewer approved: the reviewer judged a diff in the code around it, and that code is what moved, so the review evidence is invalid by the same rule that invalidates the check evidence. An exception for a diff that compares equal would be a second notion of sameness the evidence model does not have, decided by a comparison that cannot see a renamed function or a changed caller. The fresh verdict costs one invocation and charges the item no review round; what removes the cost is a queue that removes the race, never a cheaper review. [The merge queue](integration-through-a-merge-queue.md) is that queue.

### Remotes and pull requests

Publishing is off by default, and a project turns it on under `approvals.publishing` the way it turns on automatic integration. It is a separate opt in because it reaches further than integration does: integration moves a branch on the operator's machine, while publishing puts the work somewhere other people see. `execution.remote` names the remote, defaulting to `origin`.

A repository with no such remote publishes nothing and behaves exactly as a purely local project does. That is a property of the repository rather than a misconfiguration, so it is reported on the run and never fails it. A project that asked to publish but has no forge CLI, or an unauthenticated one, is a configuration failure instead, refused before any item is claimed — a harness that quietly stopped publishing would be indistinguishable from one that had nothing to publish.

A project that publishes may also turn on the harness's merge queue, `execution.merge_queue`. The switch decides the path a reviewed change takes to the target branch, and the two paths are not mixed for one change. [The merge queue design](integration-through-a-merge-queue.md) governs the path with the switch on; this section summarises it and does not restate it. With the switch on:

- **No pull request is opened for the run branch.** Every developer invocation is still committed, as below, but the developer phase opens no pull request and the reviewer's approval asks the forge to merge nothing. The candidate the queue builds is the only pull request the change has. A second pull request ready to merge would let a person merge the change before the queue's checks and review had finished on the commit that will land.
- **The queue builds a candidate on the target as it stands.** It replays the approved change onto the current target, runs the checks on that commit, and has it reviewed again, because a change on a moved base is a new candidate revision, as [local branches](#local-branches) says.
- **The candidate's pull request opens as a draft.** The harness marks it ready only as it merges it, so nobody can merge it before its checks and review finish.
- **The harness merges the candidate directly.** Under the target branch's promotion lease it reads the target, confirms the target still stands at the candidate's base, and asks the forge to merge now. It never asks the forge to merge later, once requirements are met.
- **A target that moved sends the candidate back to be rebuilt.** When the target moves by any merge, every candidate sent to the forge and not yet landed returns to draft and is rebuilt on the new target, and no repair attempt is spent on it. A forge refusal because the candidate is not up to date with its base counts as the target having moved.
- **A landing is confirmed on the target.** A candidate has landed when the forge reports it merged and the target holds the merge commit; the local target then catches up onto that merge commit under the promotion lease, as [which branch is authoritative](#which-branch-is-authoritative) describes.

The first of those needs one build piece: confirming that the harness opens no pull request for a run branch while the switch is on, and refusing to open one if anything asks it to. The development manager decomposes it once this revision lands.

When publishing is enabled and the merge queue is off:

- **Every developer invocation is committed.** When a developer invocation ends, the harness commits whatever it left in the worktree under the harness identity, before it decides what became of that invocation and whatever `approvals.publishing` or the merge queue switch says: the branch tip is the evidence a repair round, a reviewer, and a reconciliation read, and a tip that lags the worktree hands a developer the same findings twice.
- **The developer phase publishes what was committed.** The harness pushes the run branch and opens a pull request against the recorded target branch; every repair attempt pushes onto the same branch and updates the same request; a second request for one branch would give one change two places to be reviewed. Publishing happens before the checks run, because a pull request is where work is reviewed and work that does not pass yet is exactly what a reviewer should be able to see.
- **The reviewer's verdict merges it.** The approving verdict authorizes the merge, and the harness asks the forge to perform it — it does not push the target branch. Nothing about what integration requires changes: the same passing checks, the same independence evidence for the two provider invocations, the same fast forward rule that govern integration today, and the remote target checked again immediately before the call, because a forge asked to merge into a branch that moved would reconcile a conflict nothing in the run ever saw. A reviewer that could merge is a reviewer that can be talked into merging; a reviewer whose verdict the harness acts on cannot get past any of them.
- **The merge is queued, not demanded.** A protected branch will not accept a merge until its required checks have passed, and those take longer than the moment between an approving verdict and the merge request, so asking to merge *now* is asking for a refusal on every run. The harness asks the forge to merge the request when its requirements are met, and the forge performs the merge itself once they are. Administrator override is never used to get past them: merging with it would bypass the very checks the protection expresses, which removes the protection rather than satisfying it. A forge that will not queue the merge is then asked whether it would make one now, because a request with nothing holding it back has nothing for a queue to wait for. That is the case for a repository without branch protection, and for one whose settings forbid queued merges — GitHub's setting that allows them is off by default — so both are merged into immediately rather than reported as unpublishable; the harness confirms with the forge that the request reports as merged, waiting briefly and boundedly for it, because a forge's own record can lag the merge it just performed. Only the combination of the two — a request the base branch is holding back and a repository that will not queue a merge behind it — cannot be published to, and it is reported as that, with the setting that needs changing, rather than as a merge that mysteriously fails.
- **A queued merge ends the run rather than being waited for.** It completes minutes later, long after any wait a run could reasonably hold, so the run records the request as queued and finishes: the change is already integrated into the authoritative local branch, and what is outstanding is the forge's half. The run branch stays on the remote, because that branch is what the forge still has to merge. [Reconciliation](#recovery-and-idempotency) is what settles it afterwards.
- **The merge method is a merge commit, deliberately.** The three methods produce different remote histories, and only one of them puts the reviewed commit itself on the base. A squash replaces it with a commit that was never reviewed, and GitHub's rebase always updates committer information and makes new commit hashes — even for a request that sits directly on its base — so both leave the remote carrying a *copy* of the work, which the authoritative local branch does not have and can never fast forward onto. A merge commit keeps the promoted commit intact as its second parent. The method is recorded on the run and on the work item, along with the commit the merge produced, because it is what decides the shape of the remote history.
- **A refusal is reported as a refusal.** A protected branch declining even to queue the merge — because the request conflicts with its base, or the repository forbids the merge method — is the repository's rules being applied, not the harness failing, so the run reports which requirement was unmet: the forge's merge state and its own message, rather than a generic failure. A required check that has not finished is no longer one of these; it is what the queue waits for.
- **The pull request body is governed or computed, never model output.** It names the run, the branch, and the base, and, where the harness will merge the request, the method it will be merged by; a request left open for a person to merge names no method, because the person merging chooses it. It carries the work item's own description and acceptance criteria and the computed diffstat and changed file list. Nothing unreviewed reaches it — not because the body holds only evidence, but because every source is governed or computed: item text is written only through the harness's checked actions for the roles that own it, and the diffstat is the harness's own arithmetic. Model output is still not republished through it.

### The release tag

A release the Lead Product Manager has decided under the release schedule the operator delegated is cut by the harness, and its tag is the one ref besides run branches and merge queue candidates the harness pushes. The decision is the Lead Product Manager's recorded act: the release item admitted under that delegated schedule, which the operator recorded as a directive. The cut is the supervisor's periodic pass and nothing else — never an agent, never a conversation, never a developer run. Agents push no tags, and that is unchanged.

It is an opt in, `approvals.releases`, defaulting to `human`, for the reason publishing is one: a tag is visible outside the machine. Under `human` the cut stays a person's, and a release item's done condition says so. Under `automatic` the pass cuts when every condition below holds and the operator's pause is not placed; the intake hold does not apply, because a cut selects no work.

**The tag goes on the commit the notes name, not on the tip of `main`.** `main` keeps moving while a release is prepared: the release item's own run lands the notes, and other runs land after it. A tag placed on the tip would name a commit nobody judged. So the release's notes name the one commit they describe, and that commit is what is tagged. The conditions are judged at it:

- the notes and their readiness stamp are read from `main` as it stands when the cut runs;
- the notes name exactly one commit, and `origin/main` contains it;
- the stamp's verdict and pinned definition match a fresh reading of that commit, and the getting started walkthrough and `make check` pass at that commit.

Where a release had alphas, [the alpha releases design](alpha-releases.md) says which commit its notes name; the conditions above apply to it unchanged.

The cut refuses, and says which condition failed, when the notes are absent, the stamp does not match, the notes name no commit, or the commit they name is not on `origin/main`. A refused cut hands the release item back to the Lead Product Manager rather than opening a pull request of its own.

The cut writes nothing to `main`: the notes and their stamp land through the release item's own reviewed run, which drafts the notes, names the commit they describe, and stamps them with `yoyo conformance --notes` in its worktree, so the one path into the target branch stays a run's reviewed promotion. Where the forge shows a release for the tag, its text is the release's notes as they stand on `main`, and nothing else. The tag is pushed under the harness's own identity, recorded on the release item and on the pass record, and said in the channel at warning severity, because a release is visible outside the machine. A release is not a deploy: the operations goal that a deploy happens only with the operator's explicit approval is untouched by any of this.

### How the two approvals compose

Publishing and integration are independent opt ins, and the merge belongs to integration. What a project gets is therefore the pair, not `approvals.publishing` alone:

| `publishing` | `integration` | What a run does |
|---|---|---|
| `human` | `human` | The change is checked and independently reviewed, with the same repair rounds. Once the reviewer approves, the run stops. Nothing is pushed, and the reviewed change's branch and worktree are kept for the operator. |
| `human` | `automatic` | Purely local. The approved change is fast forwarded into the target branch and the artifacts are removed. Nothing is pushed. |
| `automatic` | `automatic` | The developer phase pushes and opens the pull request; the approving verdict merges it, or queues the merge with the forge when the base branch still has requirements to meet; the run branch is removed locally, and on the remote once the merge has happened. |
| `automatic` | `human` | The change is checked and independently reviewed, and failed checks and review findings go back to the developer within the same repair budgets as automatic integration. Once the reviewer approves, the harness pushes the branch and opens the pull request, and leaves it open for a person to merge. The harness never merges it. |

The last row is the one worth stating plainly, because it is the combination whose name suggests otherwise. A project that publishes but integrates by hand gets an open pull request, a run branch that survives on the remote, and a preserved worktree — the operator merges, and the harness never touches any of the three afterwards. That is not a gap in publishing: merging is a promotion, promotion is what `approvals.integration` governs, and a harness that merged under a `human` integration policy would be taking exactly the decision that setting reserves for a person. Under either integration setting, every change passes the same checks, the same independent reviewer and the same repair rounds before anything is pushed. An open pull request carries only an approved change, so a person who merges it is merging a change the reviewer has already approved.

The table describes the merge queue switched off. With `execution.merge_queue` on, a run that publishes and integrates automatically opens no pull request of its own: its approved change waits in the queue, and the queue's draft candidate is merged directly under the promotion lease, as [remotes and pull requests](#remotes-and-pull-requests) summarises. Which other settings the queue requires, and what it does under them, is the merge queue design's to say.

### Which branch is authoritative

The local target branch is authoritative, with two exceptions. The first is decided by the forge: a target the forge protects, or one the forge cannot be asked about, is never moved locally first. On such a target the reviewed commit reaches the remote only by the forge's merge, and the local target follows by the same fast forward, under the promotion lease, once the merge is confirmed; a merge the forge refuses or drops leaves the change on its pull request and on no target, so the run stops with the item blocked rather than closing it as an outstanding publication. The second is decided by the project: with the merge queue on, every target is handled the same way, the candidate's merge being the only way the change reaches it. On an unprotected target with the queue off, a project's work is where the local branch says it is, and everything below describes that case, where the local branch moves first.

Merging is not a second, differently shaped promotion on the remote. The harness fast forwards the local target as it always has, and the forge then merges the pull request that carries exactly that commit. There is one promotion and one reviewed commit, and it is the same commit on both sides.

The merge commit belongs to the forge, so the two branches converge only after the harness has checked the merge rather than assumed it. What it checks is this:

- **Before the merge**, the remote target must contain the commit the promotion was made from and carry exactly its content. A target that has published before is at a forge merge commit this repository does not have, which is why the question is about content rather than about ancestry; a target carrying anything else is drift, and the merge is refused rather than letting the forge reconcile work no one in the run saw.
- **After the merge**, the remote target must contain the promoted commit, unrewritten. The merge commit recorded is the forge's where it is the merge of that promotion, and otherwise the one found in the remote history with the promoted commit as a parent — a batch merging several held requests at once confirms each of them this way, where equality against the target head confirmed only the last. What "swept in something else" means is checked at the merge commit rather than the target head: the merge's change over its first parent must be exactly the promoted commit's change over its base, and a merge that carries more — a conflict resolution, content from nowhere — is reported, not reconciled, with the run branch left on the remote as evidence.
- **A pull request whose head is not the commit the run integrated** is never merged at all, because what the forge merges is that head.

Once the check after the merge has passed, the harness catches the local target up onto the forge's merge commit: an ordinary fast forward, onto a commit verified to carry exactly the promoted content, taken under the target branch's promotion lease because it moves the target and could otherwise race the next run's promotion. So the two branches end each published run at the same commit, and the local branch has still only ever moved by fast forward — first onto the promotion, then onto the verified merge of it — and is still never rewritten or reset, and never moves onto anything the check has not verified. A merge the check refused is reported, not imported: the local target stays where the promotion put it, which is what keeps the report readable against a branch that still shows what the harness did.

Two consequences follow. A promotion whose publication fails on an unprotected target — an unreachable forge, a remote target that moved, a merge the forge refused — is an *outstanding publication* rather than a failed run: the authoritative branch already moved, the item is closed, and what is left is a fact for an operator, in the same way an outstanding worktree cleanup is. And a remote branch that drifted from what the harness published is never forced back; it is reported, because a published branch nobody can explain needs a person. The merged run branch is deleted from the remote on the same compare and swap evidence the local branch is.

A branch protected against direct pushes — the ordinary reason to open pull requests at all — is therefore merged into normally: the merge is the forge's, made on the harness's request, and only the run branch, or with the queue on the candidate's branch, is ever pushed. A repository that forbids merge commits refuses the merge instead, and the run reports that refusal rather than falling back to a method that would rewrite the promotion.

## Recovery and Idempotency

Every orchestration transition has a durable correlation ID and is safe to reconcile after restart. At startup the harness compares:

- Beads assignment and workflow state;
- recorded run/process state;
- existing worktrees and branches;
- provider session state where queryable;
- check, review, and integration outcomes.

It then resumes an eligible run, marks an external process outcome, or raises a durable blocker. It never starts a second developer for an item merely because the original process handle was lost.

Which failures at a boundary are waited out, which are answers handed on at once, and which are ambiguous and re-read before anything is asked again — and what a retry may never do to a lease, a budget, or a promotion — is governed by [recoverable-and-terminal-failures](recoverable-and-terminal-failures.md).

What a finished run can still owe the forge depends on the merge queue switch, `execution.merge_queue`, and the two cases are settled differently.

**With the merge queue on**, a finished run never owes the forge a queued merge, because the harness never asks the forge to merge later: it merges a candidate directly, under the target branch's promotion lease, after reading that the target still stands at the candidate's base. What can still be outstanding after a restart is an approved change waiting in the queue, or a candidate sent to the forge whose landing is not yet confirmed. Reconciliation settles neither itself. It leaves both to the queue, which reads where the target stands before it acts: a candidate the forge reports merged has landed once the target holds its merge commit, and the local target is then caught up onto that commit under the promotion lease; a candidate whose target moved returns to draft and is rebuilt on the new target, with no repair attempt spent. What the queue does with each entry after a restart, and with an entry that cannot be rebuilt cleanly, is [the merge queue design](integration-through-a-merge-queue.md)'s to say.

**With the merge queue off**, a merge the forge queued is the one thing a finished run can still owe, and it is settled the same way as the rest. Reconciliation asks the forge what became of it, and there are three answers. If the forge merged, the publication finishes exactly as it would have inside the run: the remote target is confirmed to carry the promotion, the merge commit is recorded, the local target is caught up onto it under the target branch's promotion lease, and the branch the merge consumed is deleted on both sides. If the forge is still holding the merge, nothing is decided and a later sweep asks again. If the forge dropped it, the harness never merges past what stopped it: administrator override is never used, and a requirement only a person can satisfy is never asked again — that becomes an *outstanding publication* named on the work item, for a person.

A drop whose cause was temporary — a required check that never finished, a race lost while the forge was merging when ready — is the one case where the merge request may be repeated. It is repeated once for each publication, under the development manager's triage, as the identical request already authorized: the same pull request by the same method, checked unchanged first. Checked unchanged means the request's head is still the integrated commit, and the remote target still passes the same check of its content, before the merge, that the original merge request passed. The durable count of repeats for that publication is raised before the request is made. Repeating an identical request over a temporary drop is not merging past a requirement, because the forge checks every requirement again in full; a second drop is never repeated and is recorded as an escalation on the item. Reconciliation itself still only asks the forge about a pull request and has no way to merge one — repeating the request is the development manager's triage action, not reconciliation's.

In both cases reconciliation also brings local state into line as it settles: each target branch owed a catch-up is caught up under its lease, and settled runs' merged branches are removed.

## CLI Surface

The exact command names may change, but v1 needs these operator capabilities:

```text
yoyo init                 validate repository, Beads, Git, and providers
yoyo chat                 talk with the product manager
yoyo run <beads-id>       execute or resume a specific ready item
yoyo work                 schedule ready development work
yoyo status               what became of recent runs and what remains to be done, in the shipped four-line report; follow, list, and price the live event streams of runs, conversations, branch reviews, and inter-role exchanges
yoyo pause / resume       hold intake and stop or release the harness's spending
yoyo work /stop           stop one run, or everything, cooperatively
yoyo directive ...        record and inspect durable user directives
yoyo agent ...            inspect or address a specific logical agent
yoyo doctor               diagnose configuration and recovery state
```

These are not peers. `yoyo chat` is the primary interface; `work` schedules what the harness selects on its own. `run <beads-id>` executes one explicitly named item and is an administrative and recovery entry point, not the normal way to drive development — the Milestone 0 harness exposes it as the only verb because the management hierarchy does not exist yet, which is a bootstrap condition rather than the intended user experience.

Commands support machine-readable output so later orchestration, tests, and remote execution do not depend on terminal rendering.

## Self-hosting Sequence

Self-hosting is a sequencing constraint, not a claim that an incomplete harness can safely govern itself without observation. Bootstrap work should establish one end-to-end path and then immediately use it in progressively more authoritative modes.

### Milestone 0: Bootstrap the walking skeleton manually

Implement only what is required for one bounded developer run:

- Go module, CLI entry point, configuration loading, and structured logging;
- Beads adapter for reading, claiming, updating, and blocking one item;
- Git/worktree manager with strict path validation;
- process runner and normalized event envelope;
- Claude Code developer backend;
- context assembly from a Beads item plus referenced repository Markdown;
- configured deterministic checks;
- run summary and recoverable local state.

**First self-use threshold:** Yoyodyne can take one of its own Beads implementation items, create an isolated worktree, ask Claude Code to implement it, run checks, and preserve the branch, diff, event log, and outcome. During this short bootstrap stage, integration happens outside the incomplete harness because independent review and automatic integration do not exist yet. This is temporary bootstrap operation, not a v1 human approval policy.

### Milestone 1: Close the self-hosting loop

Use the walking skeleton to add:

- independent reviewer execution and structured verdicts;
- two-attempt developer repair loop;
- automatic conflict-aware integration and safe worktree cleanup;
- restart reconciliation and duplicate-run prevention;
- end-to-end tests with fake backends and temporary Git repositories.

**Closed-loop self-hosting threshold:** Yoyodyne can implement, verify, review, repair, and integrate its own bounded Beads work without routine human approval. From this point, all suitable later milestones should be developed through the harness, with the operator observing status and intervening only for ambiguity or genuine blockers.

### Milestone 2: Add artifact governance

Use the closed loop to add stable artifact IDs, relationship validation, role ownership, change proposals, staleness propagation, directive reconciliation, and configurable approvals. Seed Yoyodyne's own brief, goals, and designs as the first governed product artifacts.

### Milestone 3: Add the management hierarchy and primary UX

Add the product-manager chat, architect, development manager, configurable role definitions, durable logical identities, targeted agent interaction, and one-shot administrative commands. The development manager begins producing and assigning the Beads work that the already-running execution loop consumes.

### Milestone 4: Add scheduling and concurrency

Add the ready-work scheduler, configurable concurrency, multiple isolated developer worktrees, integration ordering, and cross-task conflict handling. Concurrency defaults to one even after support is present.

### Milestone 5: Add thin Codex support

Add the Codex developer/reviewer adapter, capability validation, event normalization, authentication diagnostics, session resumption, and backend conformance tests. Agent configuration may then select Codex for developer or reviewer instances.

This sequence keeps the first bootstrap small, exercises real subprocess and Git boundaries early, and ensures the harness—not a parallel ad hoc workflow—builds most of v1.

## Testing Strategy

- Unit-test policy, graph validation, state transitions, retry decisions, and path safety without invoking a model.
- Use fake backends that replay success, failure, timeout, malformed events, repair verdicts, and interrupted sessions.
- Use temporary Git repositories to test branch/worktree creation, drift, conflicts, integration, cleanup, and restart reconciliation.
- Keep a small opt-in conformance suite for installed Claude Code and Codex CLIs.
- Add a self-hosting smoke test that executes a harmless change in a disposable copy or fixture repository.
- Cover a fixture project that is not Go, so the language-agnostic claim is verified rather than assumed. Since the harness's only contact with a toolchain is running declared commands and reading exit codes, this needs a fixture whose checks are not Go commands, not a second language integration.
- Treat model quality as nondeterministic; assert protocol and state invariants rather than exact prose.

## Security and Safety

- Default each backend to the least filesystem and command permissions compatible with its role.
- Keep credentials in provider-managed stores and redact environment values and event payloads before persistence.
- Confine every mutating filesystem action physically, not lexically: harness-owned
  writes pass through the shared safe-write primitive and its declared root, per
  [repository-confined writes](repository-confined-writes.md), and path-string
  validation is not accepted as proof of containment.
- Never allow an agent response to select an arbitrary cleanup path or bypass checks, review, or directive reconciliation.
- Never route a push or a merge through an agent. The developer and reviewer phases cause publishing and merging; the harness performs the pushes and makes the merge request to the forge itself, and no role is given a credential or a tool for either. Withholding forge credentials from the developer process is the enforcement this still lacks, and is deferred.
- Record the commands and result summaries used for deterministic verification.
- Require explicit configuration for commands or paths outside the product repository and managed worktree roots.

## Implementation Choices to Settle

These choices do not block the v1 architecture and should be decided in the milestone that first needs them:

- the exact Markdown metadata schema and lifecycle vocabulary for brief, goal, design, and specification artifacts, and for decision records and invariants, whose statuses differ from the rest: a record is superseded rather than revised, and an invariant is amended or retired;
- the Beads issue types, labels, and link fields used to encode directives, approvals, artifact revisions, and provider sessions;
- whether conflict-free integration uses fast-forward, rebase, or merge commits by default;
- the local runtime-state format and operating-system-specific root directories;
- context-size limits and selection rules for each role;
- the normalized event schema version and which provider events are retained versus summarized.

Each decision should be captured in the owning design artifact and linked from the Beads implementation item. None may weaken the design invariants.

## Deferred Beyond V1

- Remote workers and transport protocols.
- Multiple simultaneously active products and repositories.
- Worktrees and leases managed across more than one machine.
- Model integrations through provider APIs rather than a local command line.
- Rich graphical interfaces beyond the reduced, local dashboard that
  [observability-and-dashboard](observability-and-dashboard.md) brings into
  v1. That dashboard projects the shared read model and keeps no work state of
  its own. Since the operator's decision of October 11, 2026, recorded in
  [the v1 non-goals](../product/goals/v1-non-goals.md), it may take the
  operator's own decisions: first approving or declining what waits on him,
  and later other acts the command line offers, added one at a time. Each act
  is recorded exactly as the same act from the command line is recorded. The
  dashboard is never hosted, never a separate store of work state, and no role
  acts through it.
- Policy, audit, and access controls for an organization or for several users.

## References

- [Gas Town](https://yegge.ai/gastown)
- [Beads synchronization concepts](https://github.com/gastownhall/beads/blob/main/docs/SYNC_CONCEPTS.md)
- [Claude Code headless mode](https://code.claude.com/docs/en/headless)
- [Codex non-interactive mode](https://learn.chatgpt.com/docs/non-interactive-mode)
- [Codex authentication](https://learn.chatgpt.com/docs/auth)
