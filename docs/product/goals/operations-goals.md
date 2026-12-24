---
id: operations-goals
kind: goals
title: Operations goals
supports:
    - brief
parent: brief
status: active
revision: 5
changed:
    action: amended
    by: product-manager
    at: 2026-12-24T20:08:50.637106Z
    reason: 'yoyodyne-ifd.344: intent: consistent. Carries the approved change amendment-ba2732aa9757da847ec25c2e688fa067, giving the two operations goals that had none a stable identifier at the start of their entries, [operations-role] and [deploy-approval], on the same terms as v1-goals. No goal is added, removed or reworded, so the goals admit and refuse exactly the work they did before; attributions recorded by a goal''s words still resolve by those words.'
    intent: consistent
approved:
    revision: 5
    by: product-manager
    at: 2026-12-24T20:08:50.637106Z
    reason: yoyodyne-ifd.344 - approved by the Lead Product Manager, who recorded this amendment as consistent with intent; a change consistent with the goals is hers to approve under the operator's ruling of 2026-09-26, so he was not asked
---
# Operations goals

Part of: overview > brief

These are post-v1 outcomes: Yoyodyne operating the software it builds. They support the brief's goal that the system can operate what it ships, and none of them holds up v1 or its releases, with one exception: [spend-follows-the-work] applies now, and work is attributed to it and held to it as to any v1 goal. Recorded now so work that arrives ahead of them is designed knowing where it leads.

## Goals

- [operations-role] An operations role runs monitoring, uptime watching, and reboot-class recovery as routine work within capability ceilings: observation freely, runbook actions within recorded bounds, world-mutating actions only once they are approved.
  *Supports: the system can operate what it ships.*
- [deploy-approval] A deploy happens only with the operator's explicit approval, recorded like any approval.
  *Supports: the system can operate what it ships.*
- [spend-follows-the-work] Spend follows the work: the model, the context, and the number of provider calls a task costs are chosen for that task rather than for the role that does it, and running cost is visible and classified so the operator can see what each kind of work costs and decide what it should.
  *Supports: the operator can see what the system does on their behalf.*
