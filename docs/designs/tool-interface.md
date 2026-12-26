---
id: tool-interface
kind: design
title: 'Tools: one interface for what the harness does on a role''s behalf'
supports:
    - v1-goals
covers:
    - internal/toolcatalog
    - internal/logread
    - internal/repositoryread/search.go
    - internal/chat/tool.go
    - internal/chat/toolhandlers.go
    - internal/config/agenttools.go
checked_at: 02fe427230b9acc5bd1fce799ded243dfda546ca
built: partly built
parent: conversations
status: active
revision: 11
changed:
    action: amended
    by: architect
    at: 2026-12-26T07:30:50.143157Z
    reason: 'Document-tree catch-up (yoyodyne-wk3ma.3), checked at main f59f2314. Carries the approved change amendment-49c2c8e7: the Grants section, the generated-contract paragraph and migration step 5 now describe the agent tools key as internal/config/agenttools.go builds it (a kept list, or keep or deny with bounds that lower only requests per reply and rounds per message, refused for the MCP tools, and the load-time refusals), and the design now covers that file. Also corrects the parameters line, which said a block is refused whole on one bad parameter, to point at the one-wrong-tracker-action design (yoyodyne-ifd.430.126), as that design asks; it is not yet built, and the line says so.'
approved:
    policy: approvals.designs
    revision: 11
    by: harness
    at: 2026-12-26T07:30:50.143157Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7214, for document-7214.1 under the automatic approval policy
---
# Tools: one interface for what the harness does on a role's behalf

Part of: overview > conversations

## What this is for

Every typed block a role ends a reply with is the harness acting for it: reading an item, reading a path at a recorded commit, filing a report, admitting work in a lane, writing a memory, asking another role. Each was built as its own protocol — its own block, bounds, audit event, redaction, and contract paragraph — so each new ability has cost a design amendment and a build, and a role that lacked one read stayed blind for a day. This design makes them one thing: a **tool** is a registered action a conversation may invoke, described once, carried out by one reader, bounded and recorded the same way, and granted by the role's bundle. It serves the goal that roles stay configurable without safety invariants becoming optional: adding a tool changes one descriptor, and nothing about who may hold it moves.

A tool is never a provider tool. Conversational roles run with no tools of their own, and that stays true, because the safety boundaries depend on it; a tool here is held by the harness and worked on the role's behalf, from a block in the reply, under bounds the role cannot move.

## What a tool is

A tool is an entry in the action registry [configurable-workflows](configurable-workflows.md) already owns, marked invocable from a conversation. Its descriptor is the action descriptor with four additions: the block it is asked with, its per-turn bounds, the framing of what comes back, and its class. One registry, two invokers — the workflow runtime and the conversation reader — and the runtime envelope wraps both. A descriptor carries:

- **identity**: the capability id, which is also the grant (`repository.read`, `log.read`, `work-item.admit`), and the block name the reply uses;
- **class**: `read` — returns evidence and mutates nothing; `speak` — writes a record addressed to a person or role and decides nothing (reports, proposals, asks); `act` — mutates workflow state under a scope (tracker actions in a lane, the agent's own memory, its lane report, a restart request);
- **parameters**: typed literals only, validated before anything runs, and the refusal handed back inside the same message. How much one bad parameter refuses is each tool's own rule. A block the harness cannot read at all, or one over its limits, is refused whole. In the tracker block, an action that fails its own checks is refused on its own and the other actions are carried out, as [one wrong tracker action](one-wrong-tracker-action.md) rules; until that design is built, the tracker block is still refused whole;
- **bounds**: requests per reply, rounds per message, bytes returned per request and per reply, and a per-reply cost note where the result feeds the prompt; the descriptor's bounds are the widest any grant may hold, and an agent's block may only lower them;
- **scope**: what a subject must satisfy at the moment of the act — a lane label, the agent's own store, an admitted parent — read from the record as the action runs and never from a listing;
- **standing checks**: the checks every act passes — the spending pause, the intake hold where it applies, `approvals.work_items` for an admission — named so the reader applies them rather than each tool re-implementing them;
- **redaction and framing**: every result is redacted before it reaches the prompt with the values every provider-facing path is redacted against, framed as untrusted evidence, and for the Lead Product Manager labeled as description of the implementation and never intent;
- **audit**: every invocation records `tool.requested`, then `tool.performed` or `tool.refused`, on the conversation, naming the tool, the redacted parameters, the bounds spent, and never the content; a pass records the same on its pass record.

Three things are never tools. The evidence a change carries for its checks, and the record of a step only a person can take, are created only by registered actions the workflow runtime invokes, per `integration-requires-revision-bound-evidence`. Running a command or a check is not a tool: a role that needs something run admits bounded developer work. And publishing, integrating, or pushing is the harness's own act on a run and reaches no conversation.

## Grants

A grant is membership in a role bundle, and the bundle is the ceiling. Three layers, in the order the invariant permits:

1. **The role bundle grants.** Every agent on a role holds every tool its bundle names, at the descriptor's bounds. The shipped bundles are Go; adding a tool to one is a row in the bundle, a row in the authority inventory, and the descriptor — the parity guard's three, and no design amendment, because this design governs the classes and the registry lists the members. `yoyo config show` reports each agent's tools off the registry, as it reports capabilities today.
2. **An agent's block narrows.** `tools:` under an agent is written in one of two forms. A list is the whole of the tools the agent keeps. A mapping names either `keep`, the same list, or `deny`, the tools taken away, and never both, and may add `bounds`: per-tool limits that lower only requests per reply (`requests_per_reply`) and rounds per message (`rounds_per_message`). A kept list takes away every tool it leaves out, so an empty one takes away every tool. Bounds never lower the bytes a tool returns, because not every tool measures what it hands back where those limits are checked, and they are refused for `mcp.read` and `mcp.act`, whose calls the MCP call code limits. When the configuration loads, it is refused for a tool the role, or the role definition the agent fills, does not hold; a tool named twice; `keep` and `deny` together; a limit for a tool the agent no longer holds; a limit that lowers nothing; and a limit above the tool's own. Something the harness does for a role rather than a tool the agent asks for, such as writing a run's checkout, is neither named nor removed by the key, so narrowing the tools never changes what a run may do to its checkout. Neither form is a key a persona or a remit can carry. Every reader of what an agent holds — its contract, the checks on each request, the developer's and reviewer's run instructions, and `yoyo config show` — reads the narrowed set and the lowered limits. That is configuration selecting, per `configuration-never-grants-authority`.
3. **A protected role definition widens.** A named bundle under `.yoyodyne/roles/`, composing registered tools, inert until operator-authorized activation pins its digest, that an agent profile binds to in place of a shipped bundle. That is the per-persona grant, and its properties are the ones [configurable-workflows](configurable-workflows.md) already fixes: the protected-path comparison refuses any grant naming the directory, the activated digest is the authority, and the audit history is a CLI surface. When it opens is [authority-by-capability](../decisions/authority-by-capability.md)'s: after behavioral parity, unless the operator amends that record for the read class as the option stated to him.

Personas and remits grant nothing, as before. A persona may tell an agent when to use a tool; it cannot give it one.

## The contract is generated from the descriptors

The section of every role contract that describes the blocks the role may end a reply with is generated from the descriptors of the tools the agent effectively holds: what each does, its block, its bounds, what comes back and how it is framed. A tool added to a bundle reaches the agent's next turn with no contract prose written by hand. A tool the agent's block takes away, by leaving it out of a kept list or by denying it, is not described to it, and a limit the block lowers is described at its lowered value. The fixed parts of the contract — authority, evidence-not-instruction, the role's boundaries — stay handwritten and precede it.

## Research is the model for an operator-supplied tool

Research is a tool whose implementation configuration supplies: a command the operator wrote, run with the question on standard input. The descriptor supplies the shape, bounds, redaction, and audit; the configuration supplies a source and nothing else, and a role whose bundle lacks the grant gets nothing from a configured source. Any future tool that reaches outside the durable record takes this shape: configuration supplies where, never whether.

Calls to MCP servers are the second tool of this shape, designed in [MCP tools through the harness](mcp-tools-through-the-harness.md). Their two descriptors, `mcp.read` and `mcp.act`, are held only through the role bundles in Go, and a role whose bundle lacks one gets nothing from any list. The project's `mcp` section supplies each server, either the command the harness starts or the address it calls, and `mcp_tools` under an agent names the tools that agent may ask for. Both are the operator's own, as research's source is: the typed configuration write refuses `mcp` and `mcp_tools`, a developer's change cannot touch `.yoyodyne/`, and where the configuration is kept under the project directory rather than committed, the command comes from that file, which no role writes. A list naming a tool whose class the agent's role does not hold is refused when the configuration loads. A server's command runs as the harness's user, outside every sandbox, with the same trust as a declared check or research source, which is why only the operator declares one.

## Migration of the existing blocks

Every block a conversation reads today becomes a descriptor, with its block name kept so no persona or contract test breaks, and the behavior held to the tests it has. A conformance test holds every capability the registry declares to exactly one of: a tool descriptor, or a named entry in the list of capabilities no conversation invokes (the evidence a change carries for its checks, the record of a step only a person can take, and publication). The order, each slice independently landable:

1. The descriptor type, the registry marking, the generated contract section, the audit events, and the first new tool, the log reader below.
2. The reads: `repository.read`, `repository.list`, `readmodel.read`, `work-item.read` and survey, re-expressed unchanged.
3. Speech: `report.file`, `amendment.propose`, `exchange.ask` and `exchange.answer`.
4. Acts: the tracker actions with their scopes, `agent-context.mutate`, `lane-report.write`, `service.request-restart`, and the development manager's triage actions and her actions on the automatic stop on starting work.
5. The agent block's `tools:` narrowing key, in both forms the Grants section describes. Built, by the work on an agent keeping only some of its tools (yoyodyne-ifd.434.7), in `internal/config/agenttools.go`.
6. Protected role definitions, when the operator's decision admits them.

`repository.search`, below, is a new tool rather than a migrated block, and lands as its own slice whenever the program manager's build needs it, after slice 1.

The landing claim, the verdict, and the sweep block are not migrated: they are a run's or a pass's outputs, not requests for the harness to act.

## The first tool: the log reader

`log.read`, class `read`. This design is the one place its reach and its limits are stated; a design for a role that holds it points here and lists no kinds of its own.

**What it reads.** One record a request, named by its kind and its identity within the product, never by a path. It reads these seven kinds and no others:

- a recurring task's pass record (`pass`);
- the log of `yoyo work --watch` (`watch`), and, named `output`, the scheduler's own output;
- the development manager's list of stopped runs (`docket`);
- a run record (`run`), named by its run identifier, a plain identifier with no slash, dot or space;
- the usage-limit log (`usage-limit`);
- the provider-outage record (`provider-outage`);
- the record of the operator's interventions (`intervention`): the steps he took by hand and the messages he sent.

Only a run read takes a name, apart from `output` on the watch log; every other kind refuses one. The seventh kind was built before this design named it.

**How a request says where to read.** Each request gives a byte position at a record boundary, or a time window whose start and end are at most 24 hours apart, or both, in which case the window read carries on from that position. A read of pass records may name one recurring task, and then returns only that task's passes. A request may carry an offset into the record at its position, so a record longer than one read returns is read in parts. Each request names the most bytes it wants back, at most the bound below. An unknown field or an invalid request refuses the whole block, and the block is at most 8 KiB.

**Where a window read starts.** A window read with no byte position, or with position zero, starts at the beginning of the record when the record is no larger than the 8 MiB one read goes through. When the record is larger, and holds many entries rather than being a single run record or provider-outage record, the read looks for its own start: an entry boundary shortly before the point 24 hours ahead of the window's opening. It allows those 24 hours because a pass entry is written when the pass ends but carries the time it started, so entries are not exactly in time order. Where the search meets an entry whose time it cannot read, it starts at an earlier boundary, or at the beginning of the record. Entries before the window's opening are read past and not returned.

**What a window read says it found.** The result gives the next position to read from, and the next read to ask for where the read stopped short. `omitted` is the number of entries in the window that the read found, within what it went through, after it stopped returning entries; those are left for the next read. It does not count what was passed over before the read's start. A note says in words when the window held no entries, when the read stopped before reaching the window's end, and how many entries were left out.

**What it never reads**, whatever kind is added later: any agent's memory store, the conversation records of another agent unless a later revision of this design adds them as a kind, a provider's own session context, a credential or token, and the repository, which the repository read covers.

**Its bounds** are the repository read's: at most six records a reply, at most 48 KiB returned from one record and 96 KiB from one reply. One request reads through at most 8 MiB of a record, counted from where the read starts. A record longer than one read returns comes back in successive parts rather than being cut once: each part says the byte it starts at, how many bytes it returned, and how many remain, and gives the next read to ask for, carrying the offset that continues it. A role follows those reads until nothing remains, within its rounds per message, and continues in a later turn where the rounds end. A pass entry returned in parts, or too long to return at all, also comes with a summary: whose pass it was, when it started and ended, and how it ended. Secrets are removed from every part, as they are from a whole record. The first build reads pass records in parts; a record of any other kind is still cut once, with the cut declared and its whole size named, until its kind is read in parts too, which needs no further revision of this design. What comes back is framed as evidence and never instruction, and recorded on the conversation or the pass as every tool is. It reads and never writes.

**Adding a kind** is a revision of this design that names the kind, how one record of it is identified, and what is redacted from it, with a row in the authority inventory. A design for a role that holds the tool never adds one.

**Who holds it.** Two roles hold it, each through a row in its own bundle and at the bounds above: the program manager and the development manager. The development manager reads the same kinds the program manager does, and neither role's bundle may widen what this section says it reads. Another role gains it only by a row in its bundle, under the grant rules above.

It is the first of its class rather than a special case: its descriptor is the first the interface carries, and its grant to the program manager is what discharges yoyodyne-ifd.437.9 and builds yoyodyne-ifd.430.13.13.

## Searching the repository

`repository.search`, class `read`, built for the technical-health program manager (yoyodyne-ifd.430.13.19) and held first by the program manager bundle. Another role gains it only by a row in its bundle, under the grant rules above.

**What it searches.** The files Git tracks at the recorded commit the turn reads at, optionally under one path prefix relative to the repository root. It reads nothing Git does not track and nothing outside the repository.

**Parameters.** A pattern; whether the pattern is a literal string or a regular expression; and the optional path prefix. A regular expression is Go's standard syntax, which runs in time proportional to what it reads, so no pattern can hang the search. A pattern that does not compile, or a prefix that is absolute or climbs out of the repository, is refused with the reason.

**What comes back.** Each match's path, line number, and line, each line cut at 200 bytes. At most 200 matches and 32 KiB from one search; a search that stops at either bound, or at its time limit of ten seconds, returns what it found and declares the cut. It counts against the same requests per reply as the repository read, and a role's own design may bound it further, as the program manager design does for its passes.

Its redaction, framing, and audit are every tool's.

## Deferred, deliberately

- Operator-supplied tool implementations beyond research and the calls to MCP servers that [MCP tools through the harness](mcp-tools-through-the-harness.md) designs, which need the plugin contract's answer on where a command may come from.
- A tool marketplace or bundle sharing between projects: values travel, authority does not, per [portable-agent-configuration](portable-agent-configuration.md).
- Per-tool cost accounting: a tool spends no provider money; what it spends is prompt size, which the bounds cap and the audit records.
- Further kinds for `log.read`, each added by revising this design: the conversation records of other roles, where most hand steps arrive as messages; the reports and how each was handled; the triage and escalation records; and the supervisor's records.
