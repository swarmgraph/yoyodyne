---
id: milestone-goals
kind: goals
title: 'Milestone goals: useful delivery for little of the owner''s attention'
supports:
    - brief
parent: brief
status: active
revision: 2
changed:
    action: amended
    by: product-manager
    at: 2026-11-09T01:16:57.776114Z
    reason: 'yoyodyne-utbi: removes the blank line above each goal''s Supports line, so the goals list reads what each milestone goal supports. No goal''s wording changes, none is added or removed, and the goals admit and refuse exactly the work they did before.'
    intent: consistent
approved:
    revision: 2
    by: product-manager
    at: 2026-12-07T10:55:13.71743Z
    reason: yoyodyne-q75i - approved by the Lead Product Manager, who recorded this placement as consistent with intent; a change consistent with the goals is hers to approve under the operator's ruling of 2026-09-26, so he was not asked
---
# Milestone goals: useful delivery for little of the owner's attention

Part of: overview > brief

These goals set the next milestone for Yoyodyne and how it is measured. They add to the goals already recorded and narrow none of them. They come from the product leadership review the owner agreed with on October 24, 2026.

## Goals

- [owner-attention-measure] Yoyodyne is measured by useful software delivered per hour of the owner's attention. Useful software is a completed change whose observable behaviour does what its work item asked; the owner's attention is the time the owner spends answering, approving, or fixing things by hand.
  *Supports: the human's attention goes only where it is needed.*

- [internal-week-bar] Before any outside trial, Yoyodyne runs one week on its own repository in which no hour passes with ready work waiting and a developer slot idle, nothing is asked of the owner that the harness or a role could have done, and the management roles' spend is at most 40% of all known spend for the week.
  *Supports: the human's attention goes only where it is needed.*

- [outside-trial-week] After the internal week, Yoyodyne delivers a week of useful work on a few outside repositories written in different languages, doing ordinary product work, with little operational intervention from the owner. It is judged on the observable behaviour of what it delivered, not only on whether the work traced to a goal.
  *Supports: the human's attention goes only where it is needed.*

## What is tracked

For every week, from the first week counted, these figures are recorded and shown to the owner:

- the owner's intervention time and the number of interventions, split into requests made of the owner, messages from the owner, and fixes the owner made by hand;
- completed outcomes;
- defects found after a change landed;
- delivery latency, from admission to landing;
- the cost of retries;
- time any work spent blocked without an owner able to move it.

Code delivery and document publication are counted separately, so publishing documents never stands in for delivering software.
