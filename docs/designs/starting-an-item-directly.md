---
id: starting-an-item-directly
kind: design
title: 'Starting an item directly: the development manager''s decision to start one ready item when the pull of ready work fails'
supports:
    - v1-goals
covers:
    - internal/runstate/triagedecision.go
    - internal/runstate/startdecision.go
    - internal/orchestrator/startitem.go
    - internal/chat/triagestart.go
checked_at: c64a30b0a11551e04d93da1570ae3ec1a6e09736
built: partly built
parent: stopped-runs
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-30T21:38:54.568804Z
    reason: 'yoyodyne-hczrn: the header said proposed, but the decision has been on main since December 18. Checked against main 6dc2e0665 and marked partly built, naming the three things missing. The text now follows the code on where the decision is kept, its order beside other work, and what leaves it standing. It rules how a claim left by a restart is mended, and corrects the covered files: carryoutstart.go is about how a pull waits for starts, not about this decision.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-30T21:38:54.568804Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 165, for document-165.1 under the automatic approval policy
---
Part of: overview > stopped-runs

## Why this exists

On November 18, from 14:29 PST, no fresh work started in either developer slot while three ready priority 0 items waited. The scheduler's pull of ready work was failing. The only runs that started were reruns the development manager had decided on stopped runs, because each of those names a run that already exists and is carried out without the scheduler's listing of ready work. She had no way to start an item that had never had a run, so nothing could start the fix for the failure itself.

This design gives her that one ability, and nothing wider. It serves the autonomy goal in [the v1 goals](../product/goals/v1-goals.md): a failing pull should be something a role can work around, not something only the operator can.

## How much of this is built

The decision, its refusals, its limit and its carrying out are built. They landed on December 18, 2026 with the item that lets the development manager start one ready item directly (yoyodyne-ifd.428.165). This section was checked by reading the code on main at 6dc2e0665 on December 30, 2026. No test was run for it.

Three things this design asks for were not built at that commit:

1. **The run does not record the decision it was started from.** The step that copies the choice of an item onto the run's record (`Selection.Stamped` in `internal/runstate/selection.go`) leaves that field out. So the harness never finds the run it started, the decision never names it, and the item never gets the note that names it. The test did not show this, because it writes the run's record itself instead of going through that step. The fix is admitted (yoyodyne-sy8pt).
2. **The development manager is not shown her standing start decisions, and is not told when one is refused for good.** She sees only the item's notes. This is admitted (yoyodyne-ifd.428.242).
3. **A restart at one moment can lose a decision.** The section on restarts below says when, and what mends it.

The build pieces at the end say which work closes each.

## The decision

1. **It is one of the development manager's closed list of decisions**, called start. The list is rule 3 of [the part on stopped work and decisions](../parts/stopped-work-decisions.md). It names one work item, her reason (at most 4 KiB), who recorded it and in which conversation, exactly as the other decisions do.
2. **It is keyed by the item, not by a stop.** It answers no stopped run, so it is kept on the item's own record of what was decided about it, apart from the decisions about its runs, under a key of its own form: the word start, a colon and the item's identifier. It never shares a key with a stop. One start decision stands per item; a later one for the same item replaces it.
3. **It spends nothing.** It is not a rerun and is not counted against the item's limits on repairs, reruns, review rounds or merge re-arms.
4. **At most as many start decisions may stand at once as the project has developer slots.** One more is refused, saying how many stand and naming them. This keeps the decision a way round a failing pull, not a second backlog. Two decisions recorded on two items at the same moment can both pass the count when it leaves room for one. That is accepted: it costs one more decision standing, never one more run, because each still starts only into a free slot.

### Alternatives rejected

- **An action in the recovery tool.** Rejected because every request to that tool names a run, and checks the run's record while holding it (rules 2 to 4 of [the recovery tool part](../parts/recovery-tool.md)). An item with no run has nothing for those checks to read.
- **A new file of requested starts.** Rejected because it would be one more place work waits, with a writer of its own, which [the invariant on new waiting records](../decisions/invariants/new-waiting-records-need-a-ruling.md) exists to prevent. The item's record already keeps a decision standing until it is carried out.
- **Starting at once, whether or not a slot is free.** Rejected because developer capacity is one of the checks every start passes, and a start that skipped it would run more developers than the machine is set for.

## When it is refused

The item is read on its own, with the tracker's single-item read, never through the listing of ready work. That is what lets this work while the listing fails.

The decision is refused when recorded, with the reason in plain words, where the item:

- does not exist, or is closed;
- is parked;
- is held after a stopped run, which includes a repair or rerun already decided and still to be carried out;
- waits on unfinished work it is linked to;
- is carried in a role's conversation;
- carries the needs-design label, which holds it from every start until its design lands ([holding an item until its design is readable](needs-design-gate.md));
- has a run in flight, or a stop on the development manager's list still waiting for her decision (she decides that stop instead, with a rerun);
- would exceed the limit in point 4 of the decision.

Every one of these but the limit is checked again when the harness carries the decision out, because the item can change in between.

## When no slot is free

The decision is not refused for want of a slot. It stands, and is tried again on each pass that carries out decisions, exactly as a decided rerun is when every slot is taken. Nothing new records it: the standing decision is the record.

It is carried out on the same pass and the same way as a decided rerun, in this order:

1. Work a run already wrote and kept goes first, as the operating rules say.
2. The other decisions follow, start decisions among them, oldest first.
3. The ordinary pull of ready work comes last.

There is one exception. A start decision begins fresh work, so where the listing of ready work can be read and holds a ready item of higher priority, that item goes first and the decision takes its turn at its own item's priority. A rerun that starts over from the target branch is treated the same way. Where the listing cannot be read, nothing outranks the decision and it goes ahead. So it works as a way round a failing pull, and is not a way round the Lead Product Manager's order while the pull works.

## What clears a start decision

- **It is carried out.** Before the fresh run starts, the start is claimed on the decision itself, so one decision never starts two runs. The claim settles the decision. Where the run is refused or paused before it reserves a slot, the claim is given back and the decision stands again.
- **A refusal that will not pass by itself.** The item no longer exists, or is closed, parked, carried in a role's conversation, or labelled needs-design. The harness settles the decision with that reason, writes it on the item, and tells the development manager in her conversation once.
- **Another route started the item first**, such as the ordinary pull once it works again. The harness settles the decision with that reason, naming the run.
- **She replaces it** with a later decision on the same item.

A refusal that can pass by itself leaves the decision standing: the item waits on linked work, is held after a stopped run, has a run in flight that began before the decision, or is outside the epics the operator named while epic mode is on, or the intake hold is on. The operator's pause on spending stops it, as it stops every start.

## What anyone can see

- **On the item:** a note when the decision is recorded, naming the development manager as the one who decided, her reason and the conversation. A second note when the run starts, naming the run and saying it was started on her decision. A note where the decision is settled without a run, with the reason.
- **On the run record:** the key of the decision it was started from, written as a field through the record's existing way of saving.
- **In her conversation:** each standing start decision is shown on her list, one line each, with what it is waiting for: a free slot, linked work, or a hold.

The section on how much is built says which of these is missing today.

## Who owns it, and what happens on a restart

Recording the decision is the development manager's. Carrying it out is the harness's, through the code that already carries out reruns.

A decision not yet claimed loses nothing at a restart: it stands on the item's record until it is settled. The claim made before the run starts stops a second start after a restart.

A restart between the claim and the moment the run is on record is the one gap. The decision then reads as carried out, though no run began, and nothing looks at it again. The harness mends it, on the pass that carries out decisions, for a claim that is more than ten minutes old and names no run:

1. Where a run of the item started at or after the claim, the decision is given the name of the first such run. This also mends the claims left without a name by the first gap listed above.
2. Where no run of the item has started since the claim, the claim is given back through the existing step that does so (`ReleaseStart`). The decision stands again and meets every refusal afresh.

Ten minutes is well past the two minutes a pull allows a decision to say that its run has begun. A start slower than that cannot put two runs on one item at once, because reserving a run is refused while another run of the same item is in flight. A claim this session is still carrying out is left alone.

Rejected: recording which process made the claim and asking whether it still lives. It would close the last sliver of doubt about a very slow start, at the cost of a new field on a record that several builds share, for a case the reservation already makes harmless.

## How to test it

- With the listing of ready work failing, a recorded start decision starts its item into a free slot.
- Each refusal under "When it is refused" is refused, with its reason.
- With every slot taken, the decision stands, and starts once a slot frees.
- One decision carried out on two passes at once starts one run.
- An item started by the ordinary pull settles its standing decision.
- A run started on a decision through the same step that records every run's choice of item carries the decision's key, and the decision and the item name that run.
- A claim older than ten minutes with no run since stands again. One with a run since is given that run's name. A newer claim is left alone.
- make test and make race pass.

## Build pieces

1. **The decision, its refusals and its carrying out.** Built (yoyodyne-ifd.428.165).
2. **The run records its decision, and an unfinished claim is mended.** The admitted fix for the lost record (yoyodyne-sy8pt), with the two mending steps from the section on restarts added to it. Both change `internal/orchestrator/startitem.go`, and the mending needs the same test of a real run record. About 300 changed lines together.
3. **What the development manager sees.** Her list shows each standing start decision, and she is told once of a refusal that will not pass (yoyodyne-ifd.428.242). About 350 changed lines.

The two unbuilt pieces do not wait on each other. When both have landed, this document is marked built and the section on how much is built is removed.
