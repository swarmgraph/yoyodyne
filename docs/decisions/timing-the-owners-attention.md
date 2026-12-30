---
id: timing-the-owners-attention
kind: decision
title: 'Timing the owner''s attention: asks, messages and steps on his word are estimated from what the harness records'
supports:
    - milestone-goals
covers:
    - internal/intervention
    - internal/readmodel/ownerinterventions.go
checked_at: c64a30b0a11551e04d93da1570ae3ec1a6e09736
built: built
parent: cost
passages:
    - id: p1.1
      at: decision/1
      words: Each of the three is given an estimated
      changed: 1
    - id: p1.2
      at: decision/2
      words: An ask put to the owner is timed
      changed: 1
    - id: p1.3
      at: decision/3
      words: A message the owner sends a role is
      changed: 1
    - id: p1.4
      at: decision/4
      words: A step the harness carries out on his
      changed: 1
    - id: p1.5
      at: decision/5
      words: Every estimate is at least one minute.
      changed: 1
    - id: p1.6
      at: decision/6
      words: Events close together are one sitting, so nothing
      changed: 1
    - id: p1.7
      at: decision/7
      words: Estimated time is shown apart from recorded time.
      changed: 1
    - id: p1.8
      at: decision/8
      words: The rates, the one-minute floor and the 10-minute
      changed: 1
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T21:43:44.121644Z
    reason: 'yoyodyne-hczrn: the header said proposed, but every rule has been on main since the intervention timing change (yoyodyne-g9fr) landed. Checked against main c64a30b0a and marked built. The eight rules are unchanged word for word; the opening now speaks of the gap as past, and the build section says where each rule is held and what the code settled that the rules left open.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T21:43:44.121644Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 168, for document-168.1 under the automatic approval policy
---
# Timing the owner's attention

Part of: overview > cost

The milestone goals measure useful software per hour of the owner's attention, and the internal week is judged partly on it. An intervention the owner records afterwards can carry the time it took (the intervention timing change, yoyodyne-g9fr). Three kinds cannot, because the harness sees only the moment each one arrives: an ask put to the owner, a message the owner sends a role, and a step the harness carries out on his word, such as an approval he gives by command. Left untimed, they would put the weekly time total far below the true figure. This record decides how those three are timed.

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

## Where it is built

It was built with the intervention timing change (yoyodyne-g9fr). This section was checked by reading the code on main at c64a30b0a on December 30, 2026; no test was run for it.

The estimates and the sittings are worked out in `internal/readmodel/ownerinterventions.go`, where the rates, the floor and the gap are constants. `yoyo status` and the dashboard show the same line for the last 24 hours and for each of the last four weeks: recorded time, estimated time and total time. `ownerinterventions_test.go`, in the same folder, holds each rule with fixed events.

The code settles these cases that the rules leave open:

- An ask counts as answered once a later record of the same report says he did what was asked. One found never to have been his, and one the harness cleared because the trouble had passed, are counted with no time.
- The reply a message answers is what the role said to his message before it in that conversation. What a recurring pass said in between, and the blocks a role writes for the harness, were not said to him and are not counted.
- In a message the dashboard sent for him, only his own words are counted, not the ones the dashboard wrote around them.
- A message that cannot be found in a conversation's log is timed from the words its own record holds. Where a log could not be read, the figures say so.
- A step somebody wrote down afterwards without saying how long it took is given no time of its own, and the figures say how many carry none.
- A sitting that crosses the edge of a week is counted for the part inside it.
