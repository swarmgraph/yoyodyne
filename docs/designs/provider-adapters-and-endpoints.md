---
id: provider-adapters-and-endpoints
kind: design
title: Provider adapters and execution endpoints
supports:
    - v1-goals
covers:
    - internal/backend/endpoint.go
    - internal/backend/claudecode
    - internal/backend/codex
    - internal/config/endpoints.go
    - internal/spend
    - internal/cost
checked_at: bda0f4efca67c5143bcdb9687aab94b0040299e8
built: partly built
parent: provider-adapters
status: active
revision: 12
changed:
    action: amended
    by: architect
    at: 2026-12-25T08:04:28.885127Z
    reason: The development manager reported (report-7c6aa4e8) that the Codex run home location this design named, accounts/<account>/codex-home/, sits inside every non-default account's own provider home, because internal/config/accounts.go (AccountConfigDirectory, read at main 20d6ba39) puts that home at <state folder>/accounts/<alias>. This revision names a location outside every account's home, codex-homes/<alias>/, and updates the build piece, the table row and the reviewer checks to match. Nothing else changes.
approved:
    policy: approvals.designs
    revision: 12
    by: harness
    at: 2026-12-25T08:04:28.885127Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6978, for document-6978.1 under the automatic approval policy
---
# Provider adapters and execution endpoints

Part of: overview > provider-adapters

**What this is for.** The goals require multiple providers behind one adapter contract. This design owns four things:

- what an adapter must supply;
- which roles a provider may serve;
- how pooling and failover work across providers rather than within one;
- what durable records carry, so evidence stays independent of any provider.

Claude configuration and capacity rules stay in [claude-execution-and-account-routing](claude-execution-and-account-routing.md). This design generalizes that one rather than replacing it. What is built today and what is not is listed under *Where this stands*.

## The adapter contract

An adapter supplies:

- availability;
- a declaration of its capabilities;
- start and resume;
- normalized events;
- usage and cost reporting;
- a mapping of sandbox and permissions;
- a classification of every refusal into the governed taxonomy: usage limit with reset, server overload, the recoverable classes, and the terminal refusals for signing in and for permission.

What usage and cost reporting means, the same way for every provider and every path that calls one, is [provider usage and cost](provider-usage-and-cost.md).

An adapter hands its provider's events to `internal/cost`. That package alone decodes cost events into the counters and the reported cost that design names, and alone decides whether a total is complete, as guarantee 5 of [one owner for each guarantee](one-owner-for-each-guarantee.md) rules. No adapter decodes a cost event itself.

Every call into an adapter returns the best result it has together with any error, never the error alone. That way a priced ending the provider already sent is kept when later output is malformed or the stream breaks.

Where a provider lets a developer run hand coding to sub-agents, the adapter declares that ability and the run uses it as [developer sub-agents](developer-sub-agents.md) describes. An adapter refuses a request for sub-agents it cannot honour, before it starts the provider, and never drops the request and runs without them. That covers a provider that offers no sub-agents, a role or a read-only run that may not have them, and a request that names no model for them. The run decides above the adapter whether to ask, so this refusal is the backstop and not the usual path. Both adapters refuse this way today: the Codex adapter refuses any request carrying sub-agents, and the Claude Code adapter refuses the cases above.

An adapter that cannot classify refusals cannot be admitted. The waiting machinery, the capacity-blocked state and the retry taxonomy all depend on that classification.

A provider speaking a protocol a compiled adapter already reads enters as configuration under the plugin contract. A different protocol is a harness change.

## Role eligibility

Eligibility comes from declared capabilities, never from a provider name, and an ineligible pairing is refused when the configuration loads.

- **The developer** needs write access confined to its worktree, under a sandbox.
- **The reviewer and the management roles** may only read. They may reason over the evidence they are given and inspect repository context. They cannot edit it or take any action outside the harness.

Both providers serve all six roles.

**On Claude Code:**

- The reviewer is given reading tools over the run's worktree: tools that read and search files, and a shell limited to git commands that only read.
- The architect is given the same reading tools, over the product's one clean checkout of main rather than a worktree, as [the architect reads a clean checkout](../decisions/architect-reads-a-clean-checkout.md) decides. That decision also says how the commit is recorded, how reads are recorded, and how tool results count toward when a conversation is summarized; this design states none of those rules itself.
- Every other management role is given no tools.

**On Codex:**

- Codex runs in its native sandbox that only reads, with network access for tools and escalation both turned off.
- Settings the adapter controls turn off external integrations.
- The reviewer's reads are not confined to an evidence directory or to the repository. The operator accepted native inspection that only reads in place of the earlier requirement to confine reads to the evidence.
- The architect is given no tools on Codex. The reviewer's sandbox profile there lets a session read the whole machine apart from the harness's services folder, and the decision above gives the architect tools only where reads stay inside the checkout. A Codex profile that confines reads is later design work.

**Where configuration comes from.** The adapter keeps configuration discovery away from the repository and from the account's own provider home. Neither a file in the repository nor a setting the person keeps for their own use of the provider may change what a run may do. The adapter reapplies its restrictions on native resume.

For Codex this means the following.

- The home the harness prepares for each account's runs is `codex-homes/<alias>/` in the harness's state folder, beside the `accounts/` folder and never inside it. `<alias>` is the account's alias, and the default account uses its alias, `default`, which no other account can carry. This home is never inside `~/.codex` and never inside any account's own provider home.
- That home holds a settings file the adapter writes itself, from the harness's own configuration of the endpoint: the model, the sandbox and its settings, and how to reach the provider.
- From the account it links only what Codex needs to sign in and its own record of past sessions. Codex keeps that record where it always does.
- Nothing in the account's own settings file reaches the run.

Why `codex-homes/<alias>/`. Every account but the default one already has a provider home of its own at `accounts/<alias>/` in the state folder: that is where it signs in, and `internal/config/accounts.go` (`AccountConfigDirectory`) fixes it there for the harness, `yoyo doctor` and the account script alike. A run's home must sit outside every account's own home, so that what the harness writes and what the provider or a person writes there for the account never mix.

Two alternatives were rejected. The location this design named before, `accounts/<account>/codex-home/`, is inside the account's own home for every account but the default one, which is exactly what this rule forbids. Keeping the run's home inside the account's home under a hidden name, as the code does today with `.yoyodyne-codex-home`, has the same fault. The constraint that decided it: an account's own home belongs to the provider and the person, so the harness's run home is a sibling of it, never a child.

The settings file is written rather than copied. The alternative rejected is what the code does today: copying the account's settings file into the run with a list of keys taken out. That list has to grow with every Codex release, and one missed key changes what a run may do. A declared MCP server, an approval or sandbox setting, or a profile would each do that, and the goals require safety to hold whatever the configuration says. The constraint that decided it: a list of what to allow fails closed, and a list of what to remove fails open.

The cost of that choice: a person who reaches Codex through a provider declared in their own settings file has to declare that endpoint in the harness's configuration instead.

**What else holds for every provider.**

- Prompting that asks for analysis only adds to the sandbox; it is not a claim that exec supports native Plan mode.
- Signing in to the provider and storing its sessions stay with the provider.
- Local probes of the command line and the sandbox verify the supported launch behaviour, and recorded streams verify how events are read. Neither certifies every later version of a provider.
- The management roles' structured output remains a harness property: on every provider, the harness parses the blocks it reads and refuses the ones it cannot accept.
- Conversation turns keep native resume, normalized events, accounting for each turn, and refusal classification under the shared adapter contract.

## Endpoints and pools

The unit is the execution endpoint: provider, adapter version, account alias and model.

Pools are pools of endpoints. Among the active endpoints in a pool, work is shared out in turn. A pool also has a reserved fallback, affinity, health, and attribution to each alias, as already contracted.

Failover only moves an invocation to an endpoint that gives the role the same tool access. That follows the fallback clause, which never weakens checks, authority or the independence of review. An architect turn therefore never moves from Claude Code to Codex while Codex gives the architect no tools.

The invocations that can move today are the developer's, the run reviewer's and the merge queue reviewer's. The details for each slot are in [claude-execution-and-account-routing](claude-execution-and-account-routing.md).

Moving between providers rebuilds the work from the durable record rather than resuming a session. The cost of rebuilding the context is paid only when moving between providers.

## Records

Every invocation records:

- the endpoint's identity in full;
- the configuration revision;
- the version of the normalized event schema;
- the refusal classification, where a refusal occurred;
- one usage record per invocation, as [provider usage and cost](provider-usage-and-cost.md) defines it, with any cost the provider reported naming its provider.

Evidence that a review was independent is expressed as endpoint and invocation identity, never as a provider's session semantics. A review on a different provider therefore stays verifiable.

## Where this stands

As the review of designs against code found it on main at 848d86190, on November 21, 2026. The two rows on the architect's tools come from the architect read access grant piece (yoyodyne-eslc): on December 3, 2026 its approved change was waiting in the merge queue for main, and this revision was sent only once that piece closed. The row on the Codex run's home was rechecked against `internal/config/accounts.go` on main at 20d6ba39, on December 24, 2026.

| Rule | Built | Where |
|---|---|---|
| Eligibility decided from declared capabilities, refused when the configuration loads | Yes | `internal/backend/endpoint.go` (`Serves`, `ServesAt`); `internal/config/endpoints.go` |
| Claude Code reviewer has reading tools over the worktree | Yes | `internal/backend/claudecode/backend.go` |
| Claude Code architect has the reviewer's reading tools over the clean checkout of main; other management roles have none | Yes, by the architect read access grant piece (yoyodyne-eslc); its code was not read for this revision | `internal/backend/claudecode`, `internal/chat` |
| Codex gives the architect no tools | Yes, by the same piece; its code was not read for this revision | `internal/backend/codex` |
| One usage record per invocation | Yes | `internal/spend/spend.go` |
| Only `internal/cost` decodes cost events | No. The Claude Code adapter reads the total cost and each model's cost from the stream, applies its own rule for a final event that arrives twice, and reads the cost of sub-agents. | `internal/backend/claudecode/parser.go`, `internal/backend/claudecode/subagents.go` |
| Nothing from the account's own settings reaches a Codex run | No. The account's home is used as it is when it holds no instruction file or key; otherwise `config.toml` is copied with only the instruction keys removed. | `internal/backend/codex/context.go` |
| The Codex run's home is `codex-homes/<alias>/` in the state folder, outside every account's own home | No. The home the harness makes is `.yoyodyne-codex-home`, inside the account's own home. | `internal/backend/codex/context.go` |

## Build pieces

1. **The Codex run's home and settings.** The adapter makes each account's run home at `codex-homes/<alias>/` in the harness's state folder, with `default` as the alias of the default account, and writes the settings file there itself, from the harness's endpoint configuration. From the account it links only what Codex needs to sign in and its own record of past sessions.

   The piece first checks whether an MCP server declared in the account's settings file reaches a run today. If it does, that breaks the invariant that no agent session holds an MCP server, and it is fixed first.

   Tests show that each of the following, set in the account's file, does not reach the run: an MCP server, a sandbox or approval setting, and a profile. They also show that nothing is written under `~/.codex` or inside any account's own home, the default account's and one configured at `accounts/<alias>/` alike. Where the harness's endpoint configuration cannot yet say how to reach a provider a person's file declares, this piece adds that setting rather than reading the person's file.
2. **Cost reading leaves the Claude Code adapter.** This is the same piece as the first build piece in [provider usage and cost](provider-usage-and-cost.md), and is admitted once, not twice.

## What a reviewer can check

- The adapter contract links the usage and cost design and states no counting or pricing rule of its own.
- Once build piece 2 lands, no adapter decodes a cost event; only `internal/cost` does.
- Each adapter, fed a priced ending followed by malformed output, returns the result with the cost kept beside the error.
- No adapter reads configuration from the repository or from the account's own provider home. Once build piece 1 lands, this holds for Codex, as its tests show.
- The Claude Code reviewer's tools only read and are limited to the run's worktree, and its shell runs only git commands that read.
- The Claude Code architect holds the same reading tools, limited to the clean checkout of main; the Codex architect holds none; every other management role holds none on either provider.
- No file the harness writes for a Codex run is under `~/.codex` or inside any account's own home; each sits under `codex-homes/<alias>/` in the state folder.

## Evidence

- **Read on main at 20d6ba39, on December 24, 2026:** `internal/config/accounts.go` (`DefaultAccountAlias`, `AccountConfigDirectory`), which puts every account but the default one at `accounts/<alias>/` in the state folder and the default one at the machine's own provider home. The Codex run home location rests on it.
- **Read on main at 597d03516883, on December 3, 2026:** this design, and the decision that the architect reads a clean checkout of main, including its point 6 on Codex. The architect's rows in the table rest on that decision and on the architect read access grant piece (yoyodyne-eslc), whose approved change was waiting in the merge queue for main when this revision was written; it was sent only once that piece closed. The code of that piece was not read.
- **Read on main at 55b3261d24d2, on November 22, 2026:** this design, and the review's second reading for execution, providers and cost (`docs/history/diagnoses/yoyodyne-ifd-437-84-6b.md`). That reading was taken against main at 848d86190 on November 21 and outranks the first reading where the two differ. The other rows of the table and the build pieces rest on it.
- **Not read for this revision:** the adapter code and `internal/cost`. Each build piece reads them first.
- **Earlier sources:**
  - The rules on cost and on returning the best result with any error come from guarantee 5 and migration item 9 of [one owner for each guarantee](one-owner-for-each-guarantee.md), read whole at dba8cf1f on October 26.
  - The two changes the operator approved on October 18 are written here as decided. The Codex home location ruled on October 17 is replaced by this revision, for the reason under Role eligibility.
- **Still to do elsewhere:** [machine-home](machine-home.md) still names `accounts/<account>/codex-home/`, and its next revision names `codex-homes/<alias>/` beside `accounts/` instead.