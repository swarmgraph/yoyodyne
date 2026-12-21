---
id: director-goals
kind: goals
title: Director goals
supports:
    - brief
parent: brief
status: active
revision: 0
changed:
    action: created
    by: product-manager
    at: 2026-12-21T23:51:15.120953Z
    reason: 'yoyodyne-47vxq.1: records the director goal the operator agreed in direction on December 21, 2026, in the wording his assistant is showing him. A new goals document that adds a goal, so it waits for his approval of the wording; nothing said so far is treated as that approval.'
    intent: fundamental
approved:
    revision: 0
    by: operator
    at: 2026-12-21T23:51:15.120953Z
    reason: approved by the operator in conversation chat-3f86b1322e755e44234aa314dc09199b, turn 2339, for the document the product-manager wrote there (document-2339.1)
---
# Director goals

Part of: overview > brief

This goal reaches beyond Yoyodyne's first version. It is for a person who runs several separate factories, each a Yoyodyne harness working on its own product, and wants to run them as a set. It records where the product is going, so that work toward it is designed knowing the destination. The operator agreed to this direction on December 21, 2026.

It is not [the project groups goal](project-groups-goals.md). That goal is for projects that share one statement of intent and one set of management roles. The factories here share neither: each keeps its own intent, roles, tracker and approvals, and the director sits over them rather than inside any one of them.

It does not change [the v1 non-goals](goals/v1-non-goals.md). The director is not a harness instance and does no product's work itself, so each harness still holds one active product in one repository. It runs on the operator's own machine and is not hosted, so it is not the hosted control plane the non-goals exclude. It approves nothing, so operation is no more unattended than before.

## Goals

- [director] One person can run several separate factories on one machine through one director. It shows the state of all of them in one place, tells the operator when one stops, brings the operator one list of the decisions waiting on them, and coordinates a change that spans several products so that its parts land in an order that keeps those products working together. Each factory keeps its own intent, roles, tracker and approvals.
  *Supports: the human's attention goes only where it is needed.*
