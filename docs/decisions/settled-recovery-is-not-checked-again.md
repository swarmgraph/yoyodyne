---
id: settled-recovery-is-not-checked-again
kind: decision
title: A recovery already found not to apply is not checked against the tracker again
supports:
    - v1-goals
    - operations-goals
built: proposed
parent: stopped-runs-design
passages:
    - id: p0.1
      at: decision/1
      words: No new record is kept. Two records that
      changed: 0
    - id: p0.2
      at: decision/2
      words: A finding already on the triage record is
      changed: 0
    - id: p0.3
      at: decision/3
      words: A run that has a run record is
      changed: 0
    - id: p0.4
      at: decision/4
      words: Who writes it. Only the carrying out of
      changed: 0
    - id: p0.5
      at: decision/5
      words: How it is cleared. A finding on the
      changed: 0
    - id: p0.6
      at: decision/6
      words: Where a record cannot be read, nothing changes.
      changed: 0
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-28T01:47:17.445746Z
    reason: 'Rules on keeping a record of stopped-run recovery already found not to apply (yoyodyne-ifd.428.248): no new record is kept; the finding already on the triage record is read before the tracker, a run with a run record is settled there by the harness''s existing closure, and one build piece is named. Sent again with no covered files, because the first writing was refused for covering a file its parent design does not cover. The code was read again at main 958923689 and is unchanged.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-28T01:47:17.445746Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7429, for document-7429.1 under the automatic approval policy
---
# A recovery already found not to apply is not checked against the tracker again

Part of: overview > stopped-runs > stopped-runs-design

Ruled December 25, 2026, for the architect's ruling on keeping a record of stopped-run recovery already found not to apply (yoyodyne-ifd.428.248), from developer report 522e0518. Read at main 4008b0fb and again at main 958923689 in `internal/orchestrator/recoveryapplicability.go` (`recoverySettled`, `recordNoLongerApplies`, `itemReader`) and against [the stopped-run decisions design](../designs/stopped-runs-decisions.md).

It serves the goal that spend follows the work: about 115 tracker reads an hour, spent on two items closed in September (yoyodyne-ifd.436.4 and yoyodyne-ifd.141.5), buy nothing, and they slow every other tracker listing.

## What happens today

Each sweep, the harness's carrying out of decisions goes over every recovery still listed: a repair or re-run decided about an older run, or a continuation the harness would start itself. For each one it reads the work item from the tracker before it asks whether the recovery still applies. Where it finds that the recovery no longer applies, it writes that finding (`triage.CarryOutNoLongerApplies`) onto the item's triage record. But the next sweep reads the item from the tracker again before it looks at that finding. A continuation the harness would start itself writes no finding at all. Instead it reads the item every sweep to see whether its note is already there.

## Decision

No new record is kept. Two records that already exist hold the finding, each written by its existing writer, so [the rule on new waiting records](invariants/new-waiting-records-need-a-ruling.md) is met without needing an exception.

1. **A finding already on the triage record is read first.** Before the harness reads the work item from the tracker, it looks on the item's triage record (the triage counters already in hand) for a finding that the recovery no longer applies with the same run, the same decision and the same decided time, and no decision recorded after it. Where one stands, the harness skips the recovery for that sweep. It reads nothing from the tracker and writes nothing. A decision recorded after the finding clears it, as `recordNoLongerApplies` already says, and then the recovery is checked again as today.
2. **A run that has a run record is settled on that record.** Where the run has a run record, finding that its recovery no longer applies because the item is closed is also recorded as the harness's closure for an item found closed. This holds for any decided recovery and for a continuation the harness would start itself. It goes through the one recording function of [section 3, point 7](../designs/stopped-runs-decisions.md#3-where-a-decision-is-written). That closure settles the run for good under section 6, point 2, the run index stops naming it, and no later sweep finds it. This replaces checking the item's notes on every sweep for a continuation the harness would start itself.
3. **Who writes it.** Only the carrying out of decisions in `internal/orchestrator`, through `Decisions.RecordCarryOutRefusal` for the triage record and the `internal/runstate` recording function for the run record. These are the writers each record has today, so neither record gets a second writer.
4. **How it is cleared.** A finding on the triage record stops standing when a decision is recorded after it. A harness closure on a run record is never removed, as no recorded decision is. An item that is reopened is worked through a new run or a new decision, which each bring their own entry. An old run's recovery whose work already landed does not come back, and section 7 of the stopped-run decisions design already accepts that a recovery against settled work would be refused anyway.
5. **Where a record cannot be read, nothing changes.** Where the triage record or the run record cannot be read, the harness checks as it does today. A failed read never settles anything.

## Build piece

One piece, about 350 to 450 changed lines, code and tests together, admitted by the development manager under the stopped-run recovery work (yoyodyne-ifd.428.99):

- the check of point 1 in `recoverySettled`, before `itemReader` is called;
- the harness closure of point 2 written in `recordNoLongerApplies` for every run with a run record, the harness's own continuations included;
- tests. For each of a decided repair, a decided re-run and a continuation the harness would start itself, all on a closed item: the first sweep writes the finding once, and a second sweep reads the tracker zero times for it. A decision recorded after the finding is carried out or refused as today. A run settled under point 2 leaves the run index. A triage record that cannot be read leaves today's behaviour unchanged.

Done when those tests pass, and a sweep over this product's records makes no tracker read for either September item.

## Rejected

- **A new file of settled recoveries.** It would be a second account of what the triage record and the run record already say, and the two would disagree. It would also need its own exception under the rule on new waiting records, which nothing here needs.
- **Keeping the item reads but caching them across sweeps.** A tracker read kept across sweeps is a copy of the tracker that goes stale without anyone noticing, and it would still not stop the harness from asking.
- **Clearing the old decisions off the triage record.** A recorded decision is never changed or removed.
