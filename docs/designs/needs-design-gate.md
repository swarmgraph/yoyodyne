---
id: needs-design-gate
kind: design
title: 'Holding an item until its design is readable: the needs-design label'
supports:
    - v1-goals
covers:
    - internal/backlog/backlog.go
    - internal/domain/label.go
    - internal/orchestrator/pipeline.go
    - internal/orchestrator/needsdesignlift.go
    - internal/orchestrator/needsdesignorder.go
    - internal/orchestrator/needsdesignwait.go
    - internal/orchestrator/needsdesignwake.go
    - internal/orchestrator/landing.go
    - internal/landing/landing.go
    - internal/runstate/needsdesignlabelled.go
    - internal/runstate/needsdesignwake.go
    - internal/readmodel/designwait.go
    - internal/readmodel/passedover.go
    - internal/chat/designhold.go
checked_at: e2cd76fd692e750ca012eef874abe2354e30e0d2
status: active
revisions:
    - action: created
      by: architect
      at: 2026-10-12T18:47:06.923991Z
      reason: 'yoyodyne-pdu - records the October 11 ruling on holding an item until its design is readable: Mason''s eight points of September 30, the three practices from the case of the listing that timed out, the wake while the architect''s conversation is busy, the age report for P0 items, and how a known prerequisite is held before developer selection; resent with the joined words the word check refuses written as ordinary words'
    - action: amended
      by: architect
      at: 2026-11-19T16:07:41.070431Z
      reason: Replaces the retired word 'gate' in its one place in the prose, 'The gate protects only work that is marked', with 'The hold', the design's own name for it, under the operator's November 8 rule against the word (part of the coined-vocabulary replacement, yoyodyne-ifd.437.21). The file name and id keep the word because stored names are exempt. Nothing else changes.
    - action: amended
      by: architect
      at: 2026-11-22T03:11:22.563739Z
      reason: The design said the architect removes the needs-design label and writes an item's design field; the architect's tools can change no work item, and neither action was built. The label now comes off when a document naming the item among those it answers lands, recorded by the harness, with the development manager removing it by hand until that is built. The design field route is dropped. Written whole from a read at main 2e9db6e7d; part of the design review against the code.
    - action: amended
      by: architect
      at: 2026-11-22T20:33:54.438698Z
      reason: 'States which of the hold''s builds exist, from a read of the backlog ordering, the architect''s wake and the P0 wait report at main 136bd9734: the selection rule, the wake and the report are built; removal on landing and the instruction clause are not; a developer''s raise and the display are not yet checked. Adds build 7: three harness texts still tell the architect to remove the label or write the item''s design field, which the November 22 revision dropped. Part of the design review against the code.'
    - action: amended
      by: architect
      at: 2026-11-22T22:06:37.945387Z
      reason: 'Marks the display half of build 5 built, from a read of the read model at main f50f9e66: the factory problems section lists each item waiting on design as the architect''s, with the time first seen in local time and its age, or says no time is recorded, P0 items first then the longest waiting. The daily digest and build 2 stay unchecked. Every other build is unchanged. Part of the design review against the code.'
    - action: amended
      by: architect
      at: 2026-12-02T20:28:03.898041Z
      reason: Designs before a developer starts (yoyodyne-ihd7.6) landed on main at 7e3a225f8d94. This section now says, from the landed wake code, that held items are listed in backlog order, the architect is asked to take those nearest the front first, and an item is woken for again once each time it comes within twice the developer seats of the front. It replaces my earlier revision, which the merge queue's reviewer handed back for calling that work unfinished. Build 4 stays as written.
    - action: amended
      by: architect
      at: 2026-12-03T23:07:34.815673Z
      reason: 'yoyodyne-ihd7.8: adds the list of code this design describes, read at main 11140936a4: the backlog''s hold on labelled items, the label''s name, the pipeline''s refusal to start one, taking the label off when a design lands, the wake''s order, the wait and its P0 report, the architect''s wake, the developer''s raise in landing, the run state records, the factory problems display, and the instructions each role is given about the label. The section is copied word for word, so nothing else changes.'
    - action: amended
      by: architect
      at: 2026-12-04T18:31:51.589332Z
      reason: 'yoyodyne-jaxl point 4: the harness already takes the needs-design label off when an architect''s document answering the item lands (internal/orchestrator/needsdesignlift.go, from yoyodyne-2kr.10), read at main 115519bdb5. The lifting section and build 3 now say so, including that a landed revision whose reason opens with the item''s identifier also counts; the development manager removes the label only where the harness''s write failed. Build 7 now says which harness texts are corrected and which still name the old route. The Builds heading becomes Build pieces. Covers adds the orchestrator''s landing messages and the read model''s text for work left behind at a pull.'
approvals:
    - policy: approvals.designs
      revision: 0
      by: harness
      at: 2026-10-12T18:47:06.923991Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 761, for document-761.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-11-19T16:07:41.070431Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3091, for document-3091.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-11-22T03:11:22.563739Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3376, for document-3376.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-11-22T20:33:54.438698Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3546, for document-3546.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 4
      by: harness
      at: 2026-11-22T22:06:37.945387Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3590, for document-3590.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 5
      by: harness
      at: 2026-12-02T20:28:03.898041Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4460, for document-4460.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 6
      by: harness
      at: 2026-12-03T23:07:34.815673Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4989, for document-4989.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 7
      by: harness
      at: 2026-12-04T18:31:51.589332Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5105, for document-5105.1 under the automatic approval policy
---
# Holding an item until its design is readable

## What this is for

Some admitted work cannot be built well until a design question is answered, and a developer who starts it anyway either guesses the answer or spends a run discovering the question. The case of the tracker listing that timed out spent two hours on a wrong premise that way, and Atomic JSON replacement (yoyodyne-ifd.431.5) stayed selectable while it waited on a ruling described only in prose. This design gives such work an enforced hold through the `needs-design` label, says who may place it and how it is lifted, and says when to use it rather than a separate design item. It serves the goal that roles collaborate without a downstream role silently redefining upstream intent: a developer never decides a design question by building around it. It follows Mason's direction of September 30 and the ruling recorded on the item on October 11.

## The hold

An item carrying the `needs-design` label is held from developer selection exactly as a parked item is. The scheduler refuses to start it and records why: waiting on the architect's design since a named time. This is a selection rule enforced in code, not a convention.

Labelling an item never touches a run already going on it: the label blocks new starts only, and the running run finishes, stops or is repaired as it would have. A run the operator names explicitly is also not held, because naming one is an override and is recorded as one.

## Who sets the label

- The Lead Product Manager, when admitting or reordering work.
- The development manager, when breaking a design into work items.
- A program manager, on items in its own lane.
- A developer, during a run, through the outcome the run reports: the developer raises that the item needs a design decision, the run ends with the change kept, and the item comes back labelled with the developer's question attached. No repair attempt is spent.

Each setting records who set it, when, and the question the design must answer.

## How the label is lifted

The harness removes the label when an architect's document that answers the item lands on the target branch: a new design, or a revision of an existing document. A document answers an item when its write names the item among the items it answers, or when the reason of the revision that landed opens with the item's identifier. The label comes off when that document lands, not when it is written, and the harness notes on the item which document, which revision of it, and which commit it landed at, and that the item can be started at the next pull unless something else holds it. Only an architect's document lifts the label, because the label holds an item for the architect's design. An item that is closed, or no longer carries the label, is left without a note.

A ruling that exists only in an item's notes does not lift the label, and neither does a document that was written but has not landed, or one handed back without landing. The architect writes the design as a document naming the item and lets it land.

Taking the label off is one bounded tracker write made while the landing is recorded, and it never stops that landing. Where the tracker refuses the write, the item keeps its label, and the development manager's pass and the architect's daily pass still list it. Only then does the development manager take the label off, with a reason naming the landed document and its commit. No other role removes it.

The revision of October 12 gave the architect two actions on items the architect does not own: writing an item's design field, and removing this label. Neither was built, and the architect's tools cannot change a work item at all, as the second reading of the design review against the code found (yoyodyne-ifd.437.84). Lifting the label when the document lands was chosen instead for three reasons: it ties the lift to the same reviewed landing that makes the design readable, it needs no new authority for any role, and a document that never landed cannot lift it. Two alternatives were rejected:

- Giving the architect a tracker write for this one label, because it would be the only tracker write the architect holds, and a label removed by a separate write can come off before the design it waits on has landed.
- Keeping a route through the item's design field for designs up to 8 KiB, because the architect cannot write that field and a short document lands the same way a long one does.

## Waking the architect

Setting the label wakes the architect's conversation, as admissions and stoppages wake a program manager. The wake travels the background path: when the conversation is busy with another turn, the wake is queued and delivered at the next turn, never refused. The architect's scheduled pass is the backstop for a wake that was lost, not the main route.

The architect takes held items in the order a developer would reach them, so the design needed soonest is written first. Designs before a developer starts (yoyodyne-ihd7.6) added this, and it is built, as read in the code on main at 7e3a225f8d94 on December 2, 2026:

- The wake lists the held items in the backlog's order, not in the order they were labelled.
- The wake asks the architect to take the items nearest the front of the backlog first.
- An item already woken for is woken for again when it comes close to the front, meaning fewer ready items stand ahead of it than twice the number of developer seats. It is woken for once each time it comes close, not at every scheduler pull while it stays there.

How wakes are spaced, and what becomes of a wake that falls while another of the architect's passes is running, is build 4 below.

## Showing the wait

An item waiting on design appears in the factory problems section as a problem the architect owns: "waiting on the architect's design since" a time in local time with the zone, and its age. A P0 item still waiting more than a day is reported to the Lead Product Manager once, and the daily digest carries it after that until the label comes off.

## The label, or a separate design item

There are not two competing ways to wait on a design. The rule is:

- **Use the label** when the question belongs to one item: how this one change should behave.
- **Use a separate architect item, with the builds depending on it,** when the answer spans several items, changes a governed document, or several builds wait on the same answer.

Never both for the same question. When a separate design item closes because its design landed, the tracker releases the builds that depend on it. If the ruling was recorded on the design item but has not landed, the architect lands a document naming each waiting build among the items it answers before the dependency is released.

## A prerequisite must be held by the tracker, not only described

A known unresolved design prerequisite must be held by the tracker before developer selection can reach the item: either this label or a dependency on the design item. A sentence in the description saying the work waits is not a hold. Whoever admits the work (the Lead Product Manager) or breaks it down (the development manager) checks this when they do it.

The hold protects only work that is marked. It does not find a prerequisite nobody marked, and this design does not claim it does. A prerequisite discovered during a run is the developer's raise above, which marks it.

## The three practices from the case of the listing that timed out

- **An item whose conditions for done are choices about behaviour goes to the architect first.** The label carries this one: the admitting or decomposing role sets `needs-design` on it.
- **Diagnose before admitting a fix whose cause is unknown.** This stays practice, in the program manager's lane for reviewing what went wrong; the label does not carry it, because a diagnosis is not a design.
- **Split diagnosis from fix.** This stays practice, the admitting role's, for the same reason.

## Build pieces

For the development manager to break into bounded work items. Each piece says whether it is built, as checked against the code on main at 136bd9734 on November 22, 2026, as part of the design review against the code; the display half of build 5 was checked later the same day, against main at f50f9e66, and builds 3 and 7 were checked again against main at 115519bdb5 on December 4, 2026.

- **Build 1, the selection rule.** An item carrying the label is not started, with the recorded reason; a running run and an operator-named run are unaffected. **Built.** The backlog's order marks a labelled item not ready, beside parked work, and lists it with the label, and every place that refuses a start uses one sentence for the refusal. That sentence says a run already going carries on and a run the operator names is not held; the pipeline's own start was not read in this check, so the exemption for a run the operator names rests on that sentence and is not yet checked in code.
- **Build 2, setting the label.** From the Lead Product Manager, the development manager and a program manager, and from a developer's run outcome that keeps the change and returns the item labelled with the question. **Not yet checked.** The wake reads the label as the tracker holds it, so any route that sets it wakes the architect alike; whether a developer's run outcome can return the item labelled with its question was not read.
- **Build 3, removing the label on landing.** The harness removes the label when an architect's document answering the item lands on the target branch, and notes the document, its revision and the commit on the item. No role's tools remove it directly. **Built** under removing the label when a design lands (yoyodyne-2kr.10), in `internal/orchestrator/needsdesignlift.go`: when the landing of an architect's document is recorded, every open item it answers that still carries the label loses it in one write with the note. The development manager removes it only where that write failed, as the section on how the label is lifted says.
- **Build 4, the wake.** On the background path, queued while the conversation is busy. **Built.** Every scheduler pull reads which open items carry the label and wakes the architect for any not yet woken for. A wake that falls while another of the architect's passes is running waits for the next pull, and a pass that did not complete leaves its items unwoken so they are taken again. Wakes are spaced at least the shortest recurring interval apart. A daily pass lists every item still carrying the label, and takes no pass when none does.
- **Build 5, showing the wait.** The wait shown in the factory problems section with its age, and the P0 report after a day. **The report and the display are built; the digest is not yet checked.** The harness records when it first saw each item carrying the label. A P0 item still labelled after 24 hours is reported to the Lead Product Manager once for that wait, and taking the label off and putting it back starts a new wait. The factory problems section lists each item waiting on design as a problem the architect owns, saying since when it has waited, in local time with the zone, and its age; where the harness has no time recorded for the item, the entry says so instead. P0 items are listed first, then the longest waiting. Whether the daily digest carries the item after the report was not read.
- **Build 6, the admission and decomposition check.** A clause in the Lead Product Manager's and development manager's instructions: a known prerequisite is a label or a dependency before the item is selectable. **Not built;** its work item is open (the instruction clause on holding a known design prerequisite, yoyodyne-2kr.5).
- **Build 7, the harness's own texts about the label.** Every text the harness writes about the label must say that it comes off when an architect's document answering the item lands on the target branch, that the development manager removes it only where the harness's write failed, and never that the architect changes the item or that an answer goes in the item's design field. **Partly built.** As read at main 115519bdb5: the message that wakes the architect no longer asks her to change the item; the P0 report says the harness takes the label off when the document lands; and the clause each labelling role is given in `internal/chat/designhold.go` says the harness takes it off, with the development manager only where that missed. Still out of date: the refusal and the developer's-raise message in `internal/orchestrator/landing.go`, and the read model's line in `internal/readmodel/passedover.go` for a labelled item left behind at a pull, each say the development manager "for now" removes the label; and the prerequisite rule in `internal/chat/designhold.go`, with the development manager's and Lead Product Manager's persona templates under `internal/config/builtin/v1/personas`, still say to use the label when the answer "fits in that item's design field", where they should say when the question belongs to this one item. A reviewer checks it by reading those texts.

Build 2 and the digest half of build 5 are left for a later check against the code.

## How a reviewer checks an implementation

- An item carrying the label is never started by selection, and the record says why.
- Labelling an item with a run in flight leaves that run alone.
- The label comes off only when an architect's document answering the item lands, by naming it among the items it answers or by a landed revision whose reason opens with its identifier, and the item records which document, revision and commit lifted it.
- A document that was written but has not landed, or a ruling only in the item's notes, leaves the label on.
- Setting the label while the architect's conversation is busy still reaches the architect at its next turn.
- A P0 item waiting more than a day produces one report to the Lead Product Manager.
