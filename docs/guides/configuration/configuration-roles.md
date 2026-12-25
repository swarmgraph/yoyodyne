---
id: configuration-roles
kind: guide
title: Role definitions and program manager instances in a project configuration
covers:
    - internal/config
checked_at: cb643b7468cdcbaae60a499aa27726559b9fbd41
built: built
parent: setup
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-19T00:58:58.976512Z
    reason: The sentence 'A definition can only narrow what its shipped role may not do' contradicted the guide's own example of adding a tool and the loader, which accepts additions of any registered tool except the refused ones. Replaced with a statement of what a definition may add, what it may remove, and what it can never widen (run operations and provider tool access), which also agrees with the configuration part's rule that tool access is only ever narrowed. Read against internal/config/roles.go at commit cb643b7468cd.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-19T00:58:58.976512Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 29, for document-29.1 under the automatic approval policy
---
# Role definitions and program manager instances in a project configuration

Part of: overview > configuration > setup

This guide is for an operator who adds a role of their own to a project, or
configures a program manager instance, in `.yoyodyne/config.yaml`. It answers
how a protected role definition is written, activated, and changed, and what an
instance of the program manager role needs: its lane, its remit, and what wakes
it. The rest of the file's layout is in
[writing a project configuration](setup.md#layout).

## Protected role definitions

A person may define a named bundle in `.yoyodyne/roles/<name>.yaml`. The name
is the file's name without `.yaml`, using lowercase letters and digits in
hyphen-separated words and beginning with a letter. Each definition extends
exactly one of the six shipped roles and lists the registered capability
primitives it adds and removes:

```yaml
# .yoyodyne/roles/specialist.yaml
extends: architect
tools:
  add:
    - backlog.order
  remove:
    - repository.list
```

`tools`, `add`, and `remove` may be omitted when they change nothing. A removal
must name a primitive the shipped base role holds. An unknown primitive in
either list, a duplicate, a primitive in both lists, an unknown key, or an
`extends` that names no shipped role or more than one refuses the file. The
refusal names the file and the primitive or field that is wrong. A definition
cannot extend another definition, and one file holds one YAML document, at most
32 KiB.

**The checks a change must pass cannot be added as tools.** Checks and review evidence
(`checks.execute`, `review.verdict`), publication (`forge.publish`), integration
and its lease (`target-branch.mutate`, `promotion.lease`), and the run operations
`worktree.mutate`, `provider.invoke`, and `run-state.mutate` are refused as
additions. Minting the evidence those checks record, and recording that a person
took a step only a person can take, have no registered
tool primitive, so names attempting either are refused too. The shipped base
role's existing authority is unaffected by those addition rules.

**Loading is validation, and gives no agent authority.** Configuration loading
reads the definitions even when no agent names them, and an invalid definition
refuses the configuration whole. A file no agent names is inert: it changes no
agent's capabilities, contract, or effective configuration revision.
[`yoyo role activate`](../steps-only-you-can-take.md#activating-a-role-definition-and-reading-its-history)
records a person's activation of the file's exact content digest and where the
file stood. `yoyo role list` compares the current file with that decision — an
amended file, or one that has moved to another path, is not activated as it
stands — and `yoyo role history` retains every activation. A persona grants
nothing through this file or any other.

**An agent fills a definition by naming it as its role.**

```yaml
agents:
  architect:
    role: specialist      # .yoyodyne/roles/specialist.yaml, extending architect
    backend: claude-code
    model: opus
```

The agent is then an agent of the shipped role the definition extends — that
role's contract, its conversation, its place in a run, every key only that
role's agents carry — and everything that reads what the agent may do reads the
definition's tool set instead of the role's: the shipped role's capabilities,
plus the definition's additions, minus its removals.

- `yoyo config show` reports that set as the agent's `capabilities` and the
  tools it holds as its `tools`, names the definition under `definition` with
  its digest and file, and records the capabilities' origin as
  `role-definition:<name>`. `yoyo agent list` names the
  definition beside the role it extends.
- The [conversation authority table](../conversation/the-other-agents.md#talking-to-the-other-agents)
  derives the agent's row from the set, so a definition that removes
  `exchange.ask` takes the agent off the ask channel and one that removes
  `backlog.admit` from a Lead Product Manager takes away closing and admitting
  while leaving decomposition underneath admitted work. The instructions each
  turn is sent describe only the actions and tools the set holds, `yoyo chat`
  says under its header which definition the agent fills, and the tools the
  conversation carries out are the set's too, and so are the report
  and amendment tools a developer or reviewer run carries out. The answering
  end of an exchange reads the answering agent's set the same way.
- The tool access the provider holds the agent to is the role's own, except
  that a definition removing `worktree.mutate` from a developer holds it
  read-only: no tools on Claude Code, the read-only sandbox on Codex.
  [Capability validation](../providers/what-a-provider-session-is-held-to.md#capability-validation) asks the
  agent's provider and its failover alternate about that narrower access.
- A project that integrates without asking a person refuses a reviewer agent
  whose definition removed `review.verdict`.

**What a definition can widen, and what it cannot.** A definition may add the
conversation tools the loader accepts, such as `backlog.order` in the example
above, and may remove any tool its shipped role holds. It never widens what a
provider session may do to the checkout: the additions the loader refuses above
are refused whatever a definition says, so no set makes a read-only role a
writer, and tool access at the provider is only ever narrowed. A request for
wider tool access than the role has is refused before a provider is started.

**A definition supplies authority only once activated as it stands.** Every
command that reads or runs agents — `yoyo config show`, `yoyo chat`, `yoyo run`,
`yoyo work`, and the rest — reads the activation record and refuses the whole
configuration while any agent names a definition nobody has activated, one
amended since its latest activation, or one whose file is no longer the file
that was activated. The refusal names the agent, the definition, and the
`yoyo role activate` command that would make it effective, which is a person's
act. The check is part of loading itself, so nothing that reads the
configuration can give an agent a definition's tool set without asking — the
configuration a watching `yoyo work` session re-reads at each pull included,
which reads a definition amended after activation as refused rather than as
the amended set. The three `yoyo role` commands read the definitions without binding any
agent, because they are how a person activates one. A definition that no longer loads refuses the
configuration like any invalid definition, and an agent naming a name that is
neither a shipped role nor a definition is refused as an unknown role.

Definitions live beside the configuration in `roles/`, following the same
directory order as personas for an external or legacy configuration. Where
there are two possible directories, the first file for a name wins, and a bad
first file never falls back to the second. A missing directory is allowed;
dangling links, files that are not regular files, and links escaping the roles
directory are refused.

**Only a person writes these files.** The
[protected-path check](protected-paths-and-proposals.md#protected-paths-in-a-developers-change) refuses changes
under .yoyodyne/roles/ from a developer run whatever its work item grants.
Loading a definition creates no exception to that boundary.

## Narrowing one agent's tools

An agent block may carry `tools:`, which narrows the tools that agent holds
below what its role, or the role definition it fills, already grants, and may
lower the limits of the tools it keeps. It narrows and never widens: one agent
of a role can be held to fewer tools than another without writing a second
definition, and nothing it says can give an agent a tool its role or
definition does not hold, or raise a limit above the tool's own.

It is written in one of two forms. A list is the tools the agent keeps:

```yaml
agents:
  quiet-reviewer:
    role: reviewer
    tools: [repository.read, repository.list]   # no report.file
```

A mapping says the same with `keep`, or names the tools taken away with
`deny`, and lowers limits with `bounds`:

```yaml
agents:
  developer:
    role: developer
    tools:
      deny: [amendment.propose]
      bounds:
        report.file: {requests_per_reply: 2}
```

- **Each name has to be a tool the agent already holds.** A name its role or
  definition does not hold, a name the harness has no tool for, and a name
  given twice each refuse the file when it loads, naming the agent and the
  tool. So does a name for something the harness does for the role rather
  than a tool the agent asks for, such as `worktree.mutate` or
  `review.verdict`: the tools key neither names nor removes those, so
  narrowing a developer's tools never makes it read-only. `keep` and `deny`
  together are refused; name one or the other.
- **A kept list is the whole of the agent's tools.** Every tool it leaves out
  is taken away, and `tools: []` keeps none. An agent with no `tools:` key
  holds its role's or definition's tools whole, at their own limits. A layer
  that states the key replaces an inherited one whole, as `mcp_tools` does.
- **A lowered limit is never above the tool's own.** `bounds` takes
  `requests_per_reply`, how many requests one reply may make, and
  `rounds_per_message`, how many rounds of requests and results one message
  may take, for a tool the agent still holds. A value above the tool's own
  limit, below zero, or a tool with nothing lowered refuses the file. The byte
  limits a tool returns what it found within cannot be lowered here, and
  neither can the limits of MCP calls, which the MCP call code keeps.
- **Everything that reads what the agent holds reads the narrowed set and the
  lowered limits**, as it reads a definition's: `yoyo config show` lists the
  narrowed tools and capabilities, with the capabilities' origin as
  `agent-tools:narrowed`; the conversation authority table, the tools section
  of the agent's instructions with the limits it gives, and the check of each
  request the agent makes read them; `yoyo chat` says under its header that
  the key narrows the agent; and an `mcp_tools` list is refused where the
  tools key takes away `mcp.read` or `mcp.act` for its class.
- **A developer's and a reviewer's run instructions describe only the blocks
  the agent holds, at its limits**, whether a role definition or the tools key
  took a tool away: one without `report.file` is not told how to file a
  report, a reviewer without it is told to reply with its verdict alone, and a
  developer without `amendment.propose` is told to name the change an
  upstream document needs in its summary rather than in a proposal block. A
  block it writes anyway is refused when the harness reads the reply, and so
  are more requests than its lowered limit allows.
- **A tool that needs another tool's grant needs both kept.** A search of the
  repository, `repository.search`, is held only where `repository.read` and
  `repository.list` are kept with it.

## A program manager instance

An agent on the `program-manager` role carries three keys beside the backend,
model, account, and persona every agent carries. They are what tells one
instance of the role from another, and they are refused on an agent of any other
role, naming the key and the role:

```yaml
agents:
  reliability-pm:
    role: program-manager
    backend: claude-code
    model: opus
    persona:
      version: v1
      path: personas/program-manager.md
    lane: reliability
    remit:
      version: r1
      path: remits/reliability.md
    triggers:
      every: 2h
      on: [landings, stoppages]
```

- **`lane`** is the tracker label the instance owns: one identifier-shaped word,
  held to the rule a [slot's preferred label](scheduling.md#a-developer-slot-that-prefers-a-label)
  is — letters, digits, dots, underscores, and hyphens, up to 64 bytes, compared
  exactly. **Two instances naming one lane are refused when the file loads**, and
  the refusal names both agents and the lane: a lane has one owner or it is not a
  lane. `yoyo agent list` prints the lane beside the agent's name —
  `reliability-pm (program-manager, lane reliability)` — and carries it as `lane`
  in `--json`.
- **`remit`** says what the lane is for, as `version` and `path`: a Markdown file
  under the configuration directory, held to every rule a [persona](agents.md#personas) is
  held to — relative, no `..`, Markdown, present, not empty, not a symlink out of
  the directory — and to the same 32 KiB bound, and refused in the persona rules'
  own words with `remit` in place of `persona`. An override replaces an inherited
  remit whole and must name both halves. It is delivered on every turn of the
  instance's conversation **after the persona**, which is after the contract: the
  contract says what the role may do, the persona how it works, and the remit what
  its lane is for, and the remit grants nothing either of the others refuses.
  Editing the file moves the [configuration revision](setup.md#inspection) as editing a
  persona does.
- **`triggers`** is what wakes the instance for a pass over its lane: `every`, a
  duration floored at the [recurring-task](recurring-tasks.md) minimum of `5m` for
  the same reason — every pass is a conversation turn — and `on`, a list drawn
  from the closed set `landings`, `admissions`, and `stoppages`. An `every` under
  the floor, an `on` entry outside the set, and an entry named twice are refused
  when the file loads; leaving `every` out is no scheduled pass. Leaving the block
  out altogether is an instance that passes only when the operator or the Lead
  Product Manager asks for a pass — on no timer and on no event. A later layer's
  block replaces an inherited one whole, as the failover block does.

**The lane is enforced, and the triggers take passes.** The keys load, are
validated, are reported by `yoyo agent list` and `yoyo config show`, and the
remit is delivered. The lane is what confines the instance's tracker writes: a
creation carries the lane label in the write that admits it, and every other
write is refused on an item not carrying it at the moment of the act — the rules
are [a program manager's lane](../conversation/program-managers.md#a-program-managers-lane). An
instance configured with no `lane` has nothing inside one, so all of its tracker
writes are refused. A `yoyo work --watch` session reads the triggers and takes
the instance's passes as recurring-task firings —
[a program manager instance's passes](program-manager-passes.md) says
how `every` and `on` wake one. Configuration selects which lane and what wakes
it, and never widens what the role may do.
