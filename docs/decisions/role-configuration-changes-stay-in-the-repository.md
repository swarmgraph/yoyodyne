---
id: role-configuration-changes-stay-in-the-repository
kind: decision
title: A role changes a setting it owns through the typed configuration write, and the factory's configuration stays committed in the repository
supports:
    - v1-goals
covers:
    - internal/config/roleapply.go
    - internal/config/rolewrite.go
    - internal/chat/configwrite.go
checked_at: 41424b1de5396ad14cfec1a19ef4f17ae858f2a0
built: partly built
parent: configuration
status: active
revision: 3
changed:
    action: amended
    by: architect
    at: 2026-12-26T06:13:14.641703Z
    reason: 'Document tree piece 5 (yoyodyne-wk3ma.3''s list): at main 960ac65b the decision said only the key list exists and only tests call it. The first two pieces of the typed configuration write (yoyodyne-ifd.434.54.1 and yoyodyne-ifd.434.54.2) have since built the checked write of one key and the development manager''s request for it, though nothing yet lands the change. Carries the approved change c85b5f48 and goes past it to describe the second piece, adds the two files to what the decision covers, and moves what was checked into its own section. No rule of the decision changes.'
approved:
    policy: approvals.designs
    revision: 3
    by: harness
    at: 2026-12-26T06:13:14.641703Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7193, for document-7193.1 under the automatic approval policy
---
# A role changes a setting it owns through the typed configuration write

Part of: overview > configuration

Ruled by the architect on November 22, 2026, at the operator's request through his assistant at 7:37 PM PST. The case that raised it: the trial of a cheaper model for the program manager watching the flow of work (yoyodyne-ifd.435.87) needed one line of `.yoyodyne/config.yaml` changed, and no role action can change it, so the development manager planned a developer run for one line. It serves the goal that roles, policies and provider selection stay configurable without making safety rules optional, and the goal of running development nearly autonomously.

## Decision

The lasting route is the typed configuration write that [portable agent configuration](../designs/portable-agent-configuration.md) designs in its section on values the harness recommends, applied by a role. It is built, not designed again:

1. The role names one key, one value, its reason, the work item the change serves, and a digest of the value it saw when it decided.
2. The harness refuses a key that is not on the list held in Go, a value outside its bounds, a role that does not decide the key, a value that has changed since the role saw it, and a file that would no longer load as this project's configuration, naming the key and the reason. Every key on the list is the development manager's to decide; another role proposes a value to her and she applies it.
3. The harness writes exactly that key into `.yoyodyne/config.yaml` and opens a run that changes only that file, as it does for a document a role writes. The run passes the configured checks, which load the configuration with every bound held in Go, and an independent reviewer, and lands through the merge queue. A run that does not land goes back to the role that asked, with the findings.
4. No developer run and no grant of the file is needed.
5. The change is recorded with the role, the key, the value before and after, the reason and the item; the commit keeps it in the history every role reads, and the drift report and `yoyo doctor` show the value as applied by a role.

A role may apply only the keys that list holds: checks, developer models and slots, a recurring task's schedule and model, numeric limits, an agent's time limits, and the cost settings, with the program manager trigger keys added by the build piece that adds them. Everything else stays with a person, including installation, MCP servers and tools, message intake, review threads, each agent's own model, and what any role may do. Configuration still selects and never widens what a role may do.

Until step 3 is built, the rule in the portable configuration design stands: the development manager applies a value through a developer run admitted for that one change, whose work item grants that file. The operator's own route for his configuration decisions covers only his decisions.

## The case that raised it

A program manager's scheduled trigger has no model key in the code today; adding one is piece 8 of [reducing what the factory costs](../designs/reducing-what-the-factory-costs.md). Until it lands, a program manager's scheduled passes change model only through the agent's own model, which covers every turn it takes and is the operator's to set. The trial as that design describes it, on scheduled passes alone, needs piece 8.

## Alternatives rejected

- **Keeping this factory's configuration outside the repository**, as [the machine home](../designs/machine-home.md) allows a project to. It would not remove the need for a typed write, because a role still needs a write the harness checks; and it would take changes to the factory's own settings out of review and out of the history every role reads at a recorded commit. That option exists for a project that cannot commit its configuration, not for this one.
- **A role writing the file directly, with no reviewed run.** Configuration chooses checks and models, so a change to it is reviewed like any other change that decides how work is verified.
- **A developer run for every such change.** It spends a developer slot and a whole run to change one line a role already owns.

## What a reviewer can check

- A role's write naming a key not on the list, a value outside its bound, a key the role does not decide, or a value that changed since the role saw it, is refused before anything is written, naming the key and the reason.
- An accepted write changes only `.yoyodyne/config.yaml`, only at the named key, and lands only after the configured checks and an independent review.
- The record of each write names the role, the key, both values, the reason and the item.

## What is built

Checked against main at commit 960ac65b on December 25, 2026:

- Step 2 is built. `RoleMayApply` in `internal/config/roleapply.go` holds the list of keys and refuses every other key. `RoleOwnsKey` and `WriteRoleKey` in `internal/config/rolewrite.go` refuse a role other than the development manager, compare the value the file holds with the digest the role sent and refuse one that has changed, set the one key in the file's content in memory while keeping every other line as it was, and refuse content that no longer loads. This landed with the first piece of the typed configuration write (yoyodyne-ifd.434.54.1).
- Step 1 is built for the development manager's conversation. A `yoyodyne-config-write` block in her reply, read in `internal/chat/configwrite.go`, names the key, value, reason, item and digest; the harness runs the checked write and tells her in the same message whether it was accepted or why it was refused, records the request and its outcome in her conversation's own record, and shows the operator what she asked for. This landed with the second piece (yoyodyne-ifd.434.54.2).
- Steps 3, 4 and 5 are not built. An accepted write is checked and recorded but nothing writes it to the repository: no run is opened for it, nothing lands, and the drift report and `yoyo doctor` do not yet show a value as applied by a role. So the development manager's developer run admitted for one change is still the route by which a value actually reaches the file.

The revision of December 7, checked at commit 3331b9fa, said only the list of keys existed and only tests called it. That stopped being true when the two pieces above landed.