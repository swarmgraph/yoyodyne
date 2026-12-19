---
id: starting-an-item-directly
kind: design
title: 'Starting an item directly: the development manager''s decision to start one ready item when the pull of ready work fails'
supports:
    - v1-goals
covers:
    - internal/runstate/triagedecision.go
    - internal/orchestrator/carryoutstart.go
checked_at: 4898111aa384dd009e167cb2517ffa27a980f7ef
built: proposed
parent: stopped-runs
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-19T03:17:59.881322Z
    reason: 'yoyodyne-ifd.428.165: the developer asked whether starting a never-run item is a new decision and what happens with no free slot. This rules both: an eleventh decision keyed by item, kept standing for a slot as a decided rerun is, so no new waiting record is added.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-19T03:17:59.881322Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6367, for document-6367.1 under the automatic approval policy
---
Part of: overview > stopped-runs

## Why this exists

On November 18, from 14:29 PST, no fresh work started in either developer slot while three ready priority 0 items waited. The scheduler's pull of ready work was failing. The only runs that started were reruns the development manager had decided on stopped runs, because each of those names a run that already exists and is carried out without the scheduler's listing of ready work. She had no way to start an item that had never had a run, so nothing could start the fix for the failure itself.

This design gives her that one ability, and nothing wider. It serves the autonomy goal in [the v1 goals](../product/goals/v1-goals.md): a failing pull should be something a role can work around, not something only the operator can.

## The decision

1. **It is an eleventh decision on the development manager's closed list**, called start, beside the ten in rule 23 of [the stopped runs part](../parts/stopped-runs.md). It names one work item, her reason (at most 4 KiB), who recorded it and in which conversation, exactly as the other decisions do.
2. **It is keyed by the item, not by a stop.** It answers no stopped run, so it is written to the same decision log under a key of its own form, the word start, a colon and the item's identifier. It never shares a key with a stop. One start decision stands per item; a later one for the same item replaces it.
3. **It spends nothing.** It is not a rerun and is not counted against the item's limits on repairs, reruns, review rounds or merge re-arms.
4. **At most as many start decisions may stand at once as the project has developer slots.** One more is refused, saying how many stand and naming them. This keeps the decision a way round a failing pull, not a second backlog.

### Alternatives rejected

- **An action in the recovery tool.** Rejected because every request to that tool names a run, and checks the run's record while holding it (rules 8 to 10). An item with no run has nothing for those checks to read.
- **A new file of requested starts.** Rejected because it would be one more place work waits, with a writer of its own, which [the invariant on new waiting records](../decisions/invariants/new-waiting-records-need-a-ruling.md) exists to prevent. The decision log already keeps a decision standing until it is carried out.
- **Starting at once, whether or not a slot is free.** Rejected because developer capacity is one of the checks every start passes (rule 27), and a start that skipped it would run more developers than the machine is set for.

## When it is refused

The item is read on its own, with the tracker's single-item read, never through the listing of ready work. That is what lets this work while the listing fails.

The decision is refused when recorded, with the reason in plain words, where the item:

- does not exist, or is closed;
- is parked;
- is held after a stopped run;
- waits on unfinished work it is linked to;
- is carried in a role's conversation;
- carries the needs-design label, which holds it from every start until its design lands ([holding an item until its design is readable](needs-design-gate.md));
- has a run in flight, or a stop on the development manager's list still waiting for her decision (she decides that stop instead, with a rerun);
- would exceed the limit in point 4 of the decision.

Every one of these is checked again when the harness carries the decision out, because the item can change in between.

## When no slot is free

The decision is not refused for want of a slot. It stands, and is tried again on each pass that carries out decisions, exactly as a decided rerun is when every slot is taken. Nothing new records it: the standing decision is the record.

It is carried out on the same pass and the same way as a decided rerun. Work a run already wrote and kept goes first, as the operating rules say. Then come start decisions, oldest first. Then comes the ordinary pull of ready work. A start decision is carried out whether or not the listing of ready work can be read.

## What clears a start decision

- **It is carried out.** Before the fresh run starts, the start is claimed against the decision's key, as a rerun is claimed against its stop, so one decision never starts two runs. The decision is then settled.
- **A refusal that will not pass by itself.** The item is closed, parked, carried in a role's conversation, or labelled needs-design. The harness writes the settlement on the decision log with that reason and tells her in her conversation once.
- **Another route started the item first**, such as the ordinary pull once it works again. The harness settles the decision with that reason, as it settles an older stopped run once a later run has started (rule 29).
- **She replaces it** with a later decision on the same item.

A refusal that can pass by itself leaves the decision standing: the item waits on linked work, is held after a stopped run, or the intake hold is on. The operator's pause on spending stops it, as it stops every start.

## What anyone can see

- **On the item:** a note when the decision is recorded, naming the development manager as the one who decided, her reason and the conversation. A second note when the run starts, naming the run and saying it was started on her decision.
- **On the run record:** the key of the decision it was started from, written as a field through the record's existing way of saving.
- **In her conversation:** each standing start decision is shown on her list, one line each, with what it is waiting for: a free slot, linked work, or a hold.

## Who owns it, and what happens on a restart

Recording the decision is the development manager's. Carrying it out is the harness's, through the code that already carries out reruns. A restart loses nothing: the decision is on the log until it is settled, and the claim made before the run starts stops a second start after a restart.

## How to test it

- With the listing of ready work failing, a recorded start decision starts its item into a free slot.
- Each refusal under "When it is refused" is refused, with its reason.
- With every slot taken, the decision stands, and starts once a slot frees.
- One decision carried out on two passes at once starts one run.
- An item started by the ordinary pull settles its standing decision.
- make test and make race pass.

## What changes elsewhere once it is built

Rule 23 of the stopped runs part becomes a closed list of eleven, with start added and described as keyed by item. That revision is the architect's, made once the work for this design lands.