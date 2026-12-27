---
id: brief
kind: brief
title: Product brief
parent: overview
status: active
revision: 8
changed:
    action: amended
    by: product-manager
    at: 2026-12-27T21:18:53.423992Z
    reason: 'yoyodyne-k6p43: intent: consistent. Mason saw the owner document page report that the brief does not link to its child Writing a goal. This adds that one line to the brief''s list of documents under it, so the parent-link rule holds. No goal is added, removed or reworded; the goals admit and refuse exactly the work they did before.'
    intent: consistent
approved:
    revision: 8
    by: product-manager
    at: 2026-12-27T21:18:53.423992Z
    reason: yoyodyne-k6p43 - approved by the Lead Product Manager, who recorded this amendment as consistent with intent; a change consistent with the goals is hers to approve under the operator's ruling of 2026-09-26, so he was not asked
---
# Product brief

Part of: overview

Yoyo — the yoyodyne project — turns product intent into shipped software. Someone with a repository
and an idea says what they want, in conversation. Yoyo carries that intent
through goals, design, decomposition, implementation, independent review, and
integration, and gives back merged code. Intent in, software out.

It exists because coding agents are good at the part that was never the hard
part. Writing code was rarely the bottleneck; deciding what should be built,
keeping the reason for it traceable to the change that resulted, and making sure
somebody other than the author looked before it landed — that is the work an
agent handed a prompt does not do, and the work a person still ends up doing by
hand around it. Yoyo is that surrounding structure, built so the loop can run
without a person driving each turn of it.

The nearest picture is a dark factory: a production line that runs unattended.
The picture is right about the floor and wrong about the building. The floor is
dark — work is designed, built, reviewed, and integrated without a person
watching each step, and no agent can push or merge to reach the outside world.
The office is not. A person sets what the line is for. They state intent, approve
the brief and the goals it becomes, and answer what gets escalated to them.
Autonomy here is the absence of routine approval of each change, not the absence of a
human, and a system that never needed to ask its owner anything would be a
system that had stopped taking direction.

Yoyo is for anyone with a repository and an idea: someone building a weekend
project, someone shipping professionally, and teams. It is not a tool for the
people who wrote it. It is finished when someone who has never seen its internals
can point it at their own repository, in their own language, and get software
back.

The bar for that is the whole management hierarchy working — product management,
architecture, development management, implementation, and review as real roles
with real authority between them, not one agent playing every part. A person's
routine surface is intent, goals, and escalations. Everything between those and
merged code belongs to the harness.

What Yoyo's first version deliberately does not do is bounded separately in
[the v1 non-goals](goals/v1-non-goals.md); those are decisions about where v1
stops, not limits on what the product is for.

## Goals

- **Intent goes in and merged software comes out.** A person states what they
  want in conversation and receives designed, implemented, independently
  reviewed, integrated code, without directing how the work is done.
- **Every change traces to intent somebody approved.** A reader can follow any
  merged change back through the work, the design, and the goal to the brief, and
  find nothing in the codebase that arrived from nowhere.
- **Intent is only redefined by whoever owns it.** A role that does not own an
  artifact proposes a change to it rather than making one, and that boundary is
  structural rather than a matter of an agent's good behavior.
- **Nothing lands unreviewed by someone other than its author.**
- **The human's attention goes only where it is needed.** Intent, goals, and
  escalations reach the person; routine per-change approval does not.
- **The operator can see what the system does on their behalf.** Work that runs
  without being individually approved is visible while it runs and after it
  lands, and what it costs is reported rather than discovered.
- **It works on other people's projects.** Any language, any build system, any
  test framework — Yoyo runs what a project declares rather than
  understanding its toolchain, and general adoption is the aim rather than
  self-hosting.
- **Safety invariants hold whatever the configuration says.** Roles, policies,
  and providers are the operator's to change; the boundaries that keep agents
  from reaching outside the harness are not optional.
- **The system can operate what it ships.** For products that enable it, an
  operations role watches the running software, performs bounded recovery within
  recorded runbooks, and deploys only with the operator's explicit approval.

## Documents under this brief

- [The v1 goals](goals/v1-goals.md): what the first version commits to, including the standing goals every role applies to its own work.
- [The v1 non-goals](goals/v1-non-goals.md): where the first version deliberately stops.
- [The operations goals](goals/operations-goals.md): what the product promises about running the software it ships.
- [Writing a goal](goals/writing-goals.md): how a goal is worded so it can be checked, and how the goals documents are kept.
- [The milestone goals](milestone-goals.md): the goals that mark each milestone on the way to general use.
- [The project groups goals](project-groups-goals.md): what running several projects together must deliver.
- [The director goals](director-goals.md): what one person running several separate Yoyodyne harnesses on one machine, each on its own product, needs to run them as a set.
- [The operating rules](operating-rules.md): the standing rules every role follows while it works.
- [The intake rules](intake-rules.md): which messages from outside the project may start work, and as what.
