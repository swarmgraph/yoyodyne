---
id: v1-goals
kind: goals
title: V1 goals
supports:
    - brief
parent: brief
status: active
revision: 11
changed:
    action: amended
    by: product-manager
    at: 2026-12-27T03:20:34.251998Z
    reason: 'Operator''s decision of Dec 26, 2026, relayed by his assistant, adopting the Lead Product Manager''s evaluation-c375f466281a6eb009795f60940fe586 of using the document tree as the product specification, in his words: "Yes, I agree. Make it a product goal." Adds one goal, [specification-tree], served by the epic Owners work from the document tree as the product specification (yoyodyne-k6p43), and one sentence in the opening saying why it was added. No other goal is reworded. This adds a goal, so it waits for the operator''s approval of this exact revision.'
    intent: fundamental
approved:
    revision: 11
    by: operator
    at: 2026-12-27T03:20:34.251998Z
    reason: approved by the operator in conversation chat-3f86b1322e755e44234aa314dc09199b, turn 3079, for the document the product-manager wrote there (document-3079.1)
---
# V1 goals

Part of: overview > brief

These are the outcomes Yoyodyne's first version is built to reach: what has to
become true for a harness to carry a product brief through goals, designs, work,
reviewed changes, and an integrated codebase. Each one names the goal in
[the product brief](../brief.md) that it supports, which is what
[design invariant 1](../../designs/v1-harness-design.md#design-invariants) requires. That
link is checked: artifact governance, delivered in milestone 2, resolves
each goal's *Supports* trailer against the brief mechanically, and a test
enforces it. A reader can still trace the link by hand; the harness no longer
depends on them to.

What v1 deliberately does not do is stated separately in
[the v1 non-goals](v1-non-goals.md).

Eight of these goals were agreed as part of the v1 design and stated in
[the v1 harness design](../../designs/v1-harness-design.md) until they were moved here;
their wording is unchanged from that document, and what has changed is that each
now names its link upstream. Five are new. The goal on independent review was
added when the brief was written and the backlog was checked against it, because
the brief requires that nothing lands unreviewed by someone other than its
author, and no v1 goal reached that. The goal on cost was added at the same
time, because tracked work on reporting what the harness spends traced to no
goal at all. The goal on legibility was added when the operator asked that clear
reading be a stated outcome rather than a habit. The goal on adoption was added
because tracked work on the install path traced to no goal that named a
newcomer. The goal on teams was added when the operator decided to invite
collaborators to a shared repository, in the same decision that amended the
non-goals to stop contradicting it. The goal on the document tree as the
product's specification was added on December 26, 2026, when the operator
adopted that direction: an owner reads, discusses, changes and follows what the
product is committed to doing in the documents themselves.

Four entries that were not outcomes have left this list. Beads as the durable
workflow store, repository Markdown as the human-readable source of truth, and
Claude Code and Codex as the supported backends were architectural decisions
recorded here because there was nowhere else to record them; they are decisions,
and they live in the architect's decision records. Reaching a useful self-hosting
threshold before implementing the whole management hierarchy was a delivery
milestone rather than an outcome, it was reached, and it is recorded as such.

Each goal below opens with an identifier in square brackets, chosen once and
left unchanged by any later rewording, so work that names a goal by its
identifier still names it when the wording moves. What a statement filed here
has to be to count as a goal - traceable to a goal the brief states, specific
enough to design against, and an outcome rather than an implementation - is set
out in [Writing a goal](writing-goals.md), filed beside these goals.

## Goals

- [traceable-chain] Maintain a traceable chain from the product brief through goals, designs, work, code changes, and verification.
  *Supports: every change traces to intent somebody approved.*
- [specification-tree] The approved document tree is the product's specification, and an owner can work from it on the document page: they read what has been agreed and see, passage by passage, where the product agrees, disagrees or has not been checked; they discuss a passage with the product manager beside it, and propose edits there through the usual approval; they see each passage's dependencies, and the epics and work implementing a change to it, and follow them back; a requested change shows the commitments it affects and its consequences before it is built, and the documents change alongside the authorized work; every substantive edit is tracked to a stated outcome, linked both ways through its work and independent verification; and a difference between the documents and the product is reported to the owner as missed work, a stale description, an unapproved side effect or a conflict between documents, with its evidence and what is still unknown.
  *Supports: every change traces to intent somebody approved.*
- [no-silent-redefinition] Let configurable agent roles collaborate without allowing downstream agents to silently redefine upstream intent.
  *Supports: intent is only redefined by whoever owns it.*
- [durable-directives] Make user directives durable, discoverable, and enforceable regardless of which agent received them.
  *Supports: intent is only redefined by whoever owns it.*
- [isolated-worktrees] Isolate implementation tasks in harness-managed Git worktrees and integrate successful work automatically.
  *Supports: intent goes in and merged software comes out.*
- [independent-review] Every change is reviewed against the intent it claims to serve, by a role that did not write it, before it is integrated.
  *Supports: nothing lands unreviewed by someone other than its author.*
- [harness-publishes] Publish that work as pull requests the harness opens, and has the forge merge, on the roles' behalf, for projects that enable it, without letting any agent push or merge.
  *Supports: safety invariants hold whatever the configuration says.*
- [configurable-safely] Keep roles, policies, and provider selection configurable without making safety invariants optional, and support multiple providers behind one adapter contract.
  *Supports: safety invariants hold whatever the configuration says.*
- [nearly-autonomous] Run development nearly autonomously. The human's routine interface is the product manager: they state intent, approve the brief and goals, and answer questions the product manager escalates. Directing the architect, development manager, developer, or reviewer individually is available for inspection, recovery, and override, but is not part of the normal loop.
  *Supports: the human's attention goes only where it is needed.*
- [plain-language] The harness's surfaces read clearly: boundaries between topics and speakers are visible, important findings stand out, every distinction survives a terminal that cannot render emphasis, and user-facing language chooses the ordinary, literal word over metaphor, coinage, or term of art.
  *Supports: the human's attention goes only where it is needed.*
- [visible-spend] The operator can see what the harness spends on their behalf: provider-reported cost, per work item, per run, and in total.
  *Supports: the operator can see what the system does on their behalf.*
- [any-language] Support development in any language. Yoyodyne is written in Go, but the projects it manages are not assumed to be: verification is whatever commands the project declares, and no language, build system, or test framework is built into the harness.
  *Supports: it works on other people's projects.*
- [readme-first-run] A newcomer can go from the documented install to a working first run on their own repository using the readme alone.
  *Supports: it works on other people's projects.*
- [shared-repository] A team can run Yoyodyne against one shared repository: collaborators each run their own harness without losing work, splitting the tracker, or weakening any safety invariant.
  *Supports: it works on other people's projects.*

## Standing goals

yoyodyne-ifd.433.11. Two of the goals above apply to every work item and to
every role's own output and decisions, whichever goal the item serves:

- the plain-language goal, which begins 'The harness's surfaces read clearly';
- the autonomy goal, which begins 'Run development nearly autonomously'.

Every role applies them to what it writes and to what it decides. The reviewer
judges every change against them beside the item's own goal, and refuses a
change that breaks one, naming the goal and where. The Lead Product Manager's
sweep checks work closed since its last pass against them and admits a
correction for a violation. A change that breaks a standing goal is a defect
whatever its item's goal says.

This section adds no goal and changes the wording of none. It names two of the
goals already stated above as the ones that govern everything.
