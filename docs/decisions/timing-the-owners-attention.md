---
id: timing-the-owners-attention
kind: decision
title: 'Timing the owner''s attention: asks, messages and steps on his word are estimated from what the harness records'
supports:
    - milestone-goals
covers:
    - internal/intervention
    - internal/readmodel/ownerinterventions.go
checked_at: 7738c511cf1b9758b2eb856d9c9d530a10217e45
built: proposed
parent: cost
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-25T04:54:01.129405Z
    reason: 'Rules on report-9f6e7e51 (filed for the architect by the developer on the intervention timing change, yoyodyne-g9fr): asks, messages and steps on the owner''s word record no time, so the weekly attention figure cannot be judged.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-25T04:54:01.129405Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6935, for document-6935.1 under the automatic approval policy
---
# Timing the owner's attention

Part of: overview > cost

The milestone goals measure useful software per hour of the owner's attention, and the internal week is judged partly on it. An intervention the owner records afterwards can carry the time it took (the intervention timing change, yoyodyne-g9fr). Three kinds cannot, because the harness sees only the moment each one arrives: an ask put to the owner, a message the owner sends a role, and a step the harness carries out on his word, such as an approval he gives by command. Left untimed, the weekly time total is far below the true figure. This record decides how those three are timed.

## Decision

1. **Each of the three is given an estimated time from what the harness already records.** Nothing new is asked of the owner and no new store is added; the estimate is worked out when the weekly figures are made, from the intervention log and the conversations' logs.
2. **An ask put to the owner** is timed as the time to read it: its words at 200 words a minute. An ask not yet answered is counted but given no time, since nothing says he has read it.
3. **A message the owner sends a role** is timed as the time to read the role's reply he was answering, at 200 words a minute, plus the time to write his message, at 40 words a minute.
4. **A step the harness carries out on his word** is timed at one minute.
5. **Every estimate is at least one minute.**
6. **Events close together are one sitting, so nothing is counted twice.** Events of the three kinds, and interventions the owner recorded himself, less than 10 minutes apart belong to one sitting. A sitting's time is the larger of two figures: the time from its first event to its last plus the estimate of its last event, or the sum of its events' estimates. An intervention the owner recorded himself keeps the time he gave it, and that time replaces its share of the sitting's estimate.
7. **Estimated time is shown apart from recorded time.** The weekly figures give the time the owner recorded, the estimated time and their total, each named in those words, so nobody reads an estimate as a measurement.
8. **The rates, the one-minute floor and the 10-minute gap are held in code**, not configuration. Changing one is a revision of this record.

## Alternatives rejected

- **The time from an ask to its answer.** That is how long the ask waited, which includes hours the owner was away; it would overstate his attention by far more than leaving it untimed understates it.
- **Asking the owner how long each took.** It spends the attention being measured, and asks him for something the harness can work out, which the autonomy goal refuses.
- **Leaving the three untimed.** The measure of useful software per hour of the owner's attention, and the internal week bar, could not be judged on time at all.
- **Watching his terminal or the dashboard for activity.** It reaches outside what the harness records, and time spent looking at a page is not time spent answering, approving or fixing.

## What decided it

The goal needs a time figure that is roughly right and honest about being an estimate, and the only thing the harness knows for certain is when each event arrived and what words it carried. Reading and writing speed over those words is the cheapest estimate that grows with the real effort, and the sitting rule keeps a burst of quick replies from being counted as many separate minutes.

## Build

One piece, after the intervention timing change (yoyodyne-g9fr) lands: the weekly figures in the read model work out each event's estimate and each sitting, and the status and dashboard figures show recorded, estimated and total time. A test holds each rule above with fixed events.