---
id: v1-non-goals
kind: non-goals
title: V1 non-goals
supports:
    - v1-goals
parent: brief
status: active
revision: 5
changed:
    action: amended
    by: product-manager
    at: 2026-11-09T11:46:07.866144Z
    reason: 'yoyodyne-v3cy: replaces ''routine per-change gates'' with ''routine approval of each change'' in the last non-goal, under the operator''s November 8 rule against the word ''gate''. Same meaning in plain words; no non-goal is added, removed or re-scoped, so the goals and non-goals admit and refuse exactly the work they did before.'
    intent: consistent
approved:
    revision: 5
    by: product-manager
    at: 2026-12-07T09:16:26.66727Z
    reason: yoyodyne-q75i - approved by the Lead Product Manager, who recorded this placement as consistent with intent; a change consistent with the goals is hers to approve under the operator's ruling of 2026-09-26, so he was not asked
---
# V1 non-goals

Part of: overview > brief

These are the things Yoyodyne's first version deliberately does not do. They
bound [the v1 goals](v1-goals.md): a non-goal is a decision about where v1 stops
rather than a gap waiting to be closed, and
[what is deferred beyond v1](../../designs/v1-harness-design.md#deferred-beyond-v1) says
which of them are expected to arrive later. They were agreed as part of the v1
design and stated in [the v1 harness design](../../designs/v1-harness-design.md) until
they were moved here alongside the goals they bound; the wording below is
unchanged from that document.

Amended 2026-08-18 by the operator. The first non-goal originally read "Multiple
human users, permissions between users, or a hosted control plane." Multiple
humans running Yoyodyne against one shared repository is now bounded scope under
the team-mode epic rather than a non-goal; permissions between users stay out of
v1 unless the team-mode design requires them; a hosted control plane remains
out. This is the one exception to the statement above that the wording below is
unchanged from the design document.

Amended 2026-08-22 by the operator, from the V1 scope reconciliation. Two
interface decisions are recorded here because a reader checking boundaries
looks here first. A reduced, local dashboard is in v1 scope; it is not the
hosted control plane the first non-goal excludes, because it is not hosted - it
is a projection of the one durable interaction and state service, and no user
interface becomes a separate workflow state store or control plane.
Conversational access to the product manager through Slack is in v1 scope; it
is not the general-purpose chat application excluded below, because it is the
same software-delivery-bound product-manager conversation through another
client of the same service. No prior non-goal is narrowed by this amendment; it
exists so nobody assumes a collision these bullets never contained.

Amended 2026-10-11 by the operator. The local dashboard was read-only and could
direct nothing. It may now let the operator take the decisions that are already
his - first, approving or declining with one click the documents, proposed
changes, and other decisions the harness lists as waiting on him - and later
the other acts the command line offers, added feature by feature. Each act is
the operator's own, recorded exactly as the same act from the command line is
recorded, and for now only the operator may take them. The dashboard stays
local, is not hosted, and never becomes a separate store of work state.

## Non-goals

- A hosted control plane. The local dashboard in v1 scope is not hosted and
  keeps no work state of its own: it projects the harness's own durable state,
  and the only acts it takes are the operator's own decisions, recorded as the
  command line records them.
- Remote agent execution in v1.
- Multiple active products or repositories in one v1 harness instance.
- Complete behavioral parity between Claude Code and Codex.
- Direct model API integration when the local coding-agent CLIs provide the required execution interface.
- A general-purpose chat application independent of software delivery.
- Replacing Git, Beads, or the coding agents' native tool execution.
- Native integration with any language's build system, test runner, or package manager. Language support means running the commands a project declares, not understanding its toolchain.
- Fully unattended operation. The human still approves the brief and goals and answers what the product manager escalates; autonomy is the absence of routine approval of each change, not the absence of a human.
