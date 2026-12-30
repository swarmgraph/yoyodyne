---
id: v1-harness-roles-and-stores
kind: design
title: 'V1 harness: roles, the operator''s interaction, stores, provider backends and configuration'
supports:
    - v1-goals
parent: v1-harness-design
status: active
revision: 0
changed:
    action: created
    by: architect
    at: 2026-12-07T19:18:24.793072Z
    reason: 'The split of the v1 harness design (yoyodyne-9a7l): that design is over the 60 KiB a document below the first level may hold. Its sections on the agent model, the operator''s interaction and approvals, persistence, the backend boundary and configuration move here unchanged, with links to sections that stay in the v1 harness design pointed at that file; the v1 harness design is cut to match in a following revision.'
approved:
    policy: approvals.designs
    revision: 0
    by: harness
    at: 2026-12-07T19:18:24.793072Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5455, for document-5455.1 under the automatic approval policy
---
# V1 harness: roles, the operator's interaction, stores, provider backends and configuration

Part of: overview > v1-harness-design

## Status

This design holds the part of [the v1 harness design](v1-harness-design.md) that says how the harness's roles are defined, how the operator talks to them and approves their work, where durable state is kept, how a provider's command line is driven, and how a project configures all of that. It was moved out of the v1 harness design on December 7, 2026, by the split of the v1 harness design (yoyodyne-9a7l), because that design had grown past the 60 KiB a document below the first level may hold. The text below is moved unchanged, except that links to sections that stay in the v1 harness design now name that file. The v1 harness design keeps its summary, its design invariants, the artifact model and artifact ownership, how work is executed and integrated, the Git model, recovery, the command line, the milestones, and what is deferred beyond v1, because other files link to several of those sections by heading.

Like the design it came from, this design names no code in its header. It describes roles, stores and boundaries for the whole harness, and every part it describes has its own design, decision or part description that names the code it covers and is checked when that code changes. Naming the code here too would mark this design as behind the code on nearly every change landed. When a statement here and a design that names the code disagree, the design that names the code describes what is built, and this design is revised to match.

## Agent Model

An agent definition separates four concerns:

- **Role:** responsibilities, authority, inputs, expected outputs, and escalation behavior.
- **Identity:** a stable logical instance with assignments and durable history.
- **Backend:** Claude Code or Codex execution mechanics.
- **Policy:** model selection, permissions, timeouts, retries, and resource limits.

The local Claude Code or Codex process is not the agent's durable identity. Each execution receives a context bundle reconstructed from canonical artifacts, active directives, the assigned Beads item, relevant decisions, and any resumable provider session. The management roles may also have the harness read a named repository path for them, at a recorded commit and as evidence, under the capability [configurable-workflows](configurable-workflows.md#the-authority-model) grants; the reviewer may not. This bounds stale conversational memory and prepares the domain model for remote workers later.

### Default roles

#### Product manager

- Owns the product brief and goals.
- Conducts most interaction with the user through an interactive CLI chat.
- Ensures every goal supports the brief and is specific enough to design against.
- Records directives received by any agent and coordinates reconciliation.
- Requests clarification when intent is ambiguous; affected work remains paused.

#### Architect

- Translates goals into designs and specifications.
- Maintains traceability from each design to its supporting goals.
- Defines boundaries and compatibility expectations so parallel specifications can be implemented safely.
- Records the decisions behind those designs, and creates, amends, and retires the invariants extracted from them.
- Evaluates downstream discoveries and owns resulting design amendments.

#### Development manager

- Converts approved designs into Beads work with dependencies and acceptance criteria.
- Considers side effects and integration order.
- Assigns work to developers and manages retries, replanning, and reassignment.
- May fetch additional product or design detail rather than receiving the entire product history in every prompt.

#### Developer

- Receives a bounded work item, relevant design, directives, and manager guidance.
- Works only in the assigned worktree.
- Runs local checks and returns structured results, questions, and discovered risks.
- Proposes upstream changes instead of making them directly.

#### Reviewer

- Is independent of the developer execution that produced the change.
- Reviews the diff against the work item, design, directives, and configured checks.
- Returns a structured approve-or-repair verdict with actionable findings.
- Does not integrate the change directly.

#### Program manager

- A sixth role, specified in [program-manager](program-manager.md): configured instances each own one lane, a tracker label, and admit and order work only inside it.
- Watches one outcome across the other roles' work on a schedule and when the events it watches arrive, and keeps a lane report it rewrites each pass.
- Asks the Lead Product Manager for everything outside its lane in one digest per pass, and never holds up an admission.
- Writes no code, decides no recovery of a stopped run, and creates no evidence of checks or review.

The management bundles' contents — what the development manager and the Lead Product Manager may do rather than only record — are owned by [configurable-workflows](configurable-workflows.md)' authority model section. The set of roles is fixed in the harness, and is six since the program manager was added by a change to it. What a project configures is which agents fill those roles, how many, and each one's backend, model selector, and persona. Role authority and which tools each role may use — including the reviewer running with read-only access — are derived from the role in code and are not configurable: authority a project could declare is authority a project could widen, and the ownership model rests on it. Adding or redefining a role is a change to the harness, not to a configuration file. How that fixed set comes to rest on capabilities, with authority semantics staying in Go while composition becomes protected configuration the operator activates after behavioral parity, is governed by [authority-by-capability](../decisions/authority-by-capability.md) and the [configurable-workflows](configurable-workflows.md) design. Role and backend combinations are validated against the effective configuration before work is claimed, and an unknown role name must be refused at load. The `Capabilities` negotiation in the backend boundary is untouched by this: what a backend can do is a genuinely varying fact.

### Management and supervision

The management roles coordinate through the contract [management-and-supervision](management-and-supervision.md) records: persisted, typed requests the harness delivers by invoking the target role itself, under lease, bounded by cycle, cost, deadline, and deduplication. Its binding rules, stated here because they govern the agent model whole: the harness is the only component that invokes a role or execution agent; requests and responses are persisted and attributable, and a request is complete only when durable state records its outcome; product, architecture, and delivery authority remain distinct even when roles share a conversation; no user interface, Slack process, or model-provider session owns private workflow truth; and every mutation validates against current durable state, committing atomically or rejecting as stale.

Process residency belongs to the same contract. What runs today: run processes, conversation-holding chat processes, the Slack sink under the product manager's supervision, and the dashboard command. The conversation lease — per agent, single holder — is the reattachment primitive, and its single-holder rule is load-bearing wherever two clients could reach one agent. The full residency rules, the interim chat-spawned shape, and the headless service it is on the way to are the management-and-supervision design's to state.

## User Interaction, Directives, and Approval

V1 provides an interactive CLI conversation with the product manager plus one-shot administrative commands for status, inspection, directives, and agent interaction. The conversation with the product manager is the intended routine interface: stating intent, approving the brief and goals, and answering escalated questions should be the whole of normal operation. The user may also address any other agent directly, but that is an inspection, recovery, and override path rather than part of the loop. A directive received by an agent further down the hierarchy is still enforceable everywhere within its scope.

A directive record contains at least:

- stable ID, text, author, timestamp, and scope;
- receiving agent and acknowledgement state;
- affected products, goals, designs, tasks, agents, or files when known;
- whether it changes canonical artifacts;
- reconciliation status and links to superseding directives.

Operational directives take effect immediately. A directive that changes the brief, a goal, or a design pauses affected downstream work, routes reconciliation to the owning role, and resumes only after the canonical chain is consistent. If the directive is ambiguous, the product manager asks the user and work remains paused.

**How a document written from a conversation reaches the repository.** A typed artifact write, a document created or revised from a conversation, is confirmed under its kind's approval setting: automatically where that setting says so, or by the operator where it asks him. A confirmed document reaches the target branch through a reviewed run of its own that changes only that file, with the project's configured checks and an independent reviewer approving it before it lands, as [the document landing design](document-landing-route.md) describes. The harness never commits to the primary checkout, never branches it, and never opens a pull request from a conversation outside such a run: there is no path into the target branch except a reviewed run or the operator's own hand.

Staleness is derived rather than marked. What a change upstream leaves unanswered downstream is computed from the artifacts' own revision logs and the tracker's admission times and reported by `yoyo stale`; it stops, closes, blocks and reorders nothing, and it reads a hand edit exactly as it reads an amendment made through the harness. There is no stored flag: an artifact stops being reported when its owner records a later revision, and a work item stops when it closes. Anything that would clear staleness by other means is building a second account of it that can disagree with the documents.

The boundary is deliberate: a directive pauses work, and an artifact edited directly pauses nothing. A harness that paused the queue on every edit to a goal's wording would teach an operator not to edit, and the derived staleness report is what covers the gap.

The operator's control over work the harness chose for itself is three separate actions, deliberately not one: stop a single run; hold intake, so nothing more is selected while work already running finishes; and stop everything, which holds intake first and then stops each run in flight. The order matters, because holding first is what stops it becoming a race against the next selection. An item the operator named is not subject to the hold; naming it is the operator deciding it is the exception. A stop that crosses a process boundary is a cooperative request, written beside the run and honored at the stopping process's next provider call boundary, not a kill: a generation already streaming is paid for, killing it costs the work again, and a run that has not given up within the grace is reported as still in flight rather than described as stopped. The harness stops a provider invocation itself only for a stall or an exhausted budget, the one asymmetry with operator stops. Every run records why its item was selected, in durable run state, and the absence of a reason is reported as such rather than rendered as a missing line: a run nothing accounts for is indistinguishable from work happening behind the operator's back.

By default, the human explicitly approves the initial brief and goals after discussing them with the product manager. Further approvals below those can be configured but are off by default. This approval policy does not add a routine step in which a person approves each merge: once a project enables automatic integration, verified and independently approved code is integrated without further human action, which is what makes running nearly autonomously possible.

The shipped bundle nevertheless defaults `approvals.integration` to `human`. That is deliberate and is not a retreat from the autonomy goal: a project opts in to automatic integration explicitly. What the setting decides is who merges, and nothing else. Under either value every change goes through the same configured checks, the same independent reviewer, and the same repair rounds with the same budgets, and no change reaches a merge, by the harness or by a person, that the reviewer has not approved. A setting that skipped review would let a change reach a person's merge button unreviewed, which the review goal forbids whoever presses it. Under `human` the harness stops once the reviewer approves and leaves the merge to a person, and never merges the change itself; under `automatic` it merges, and the harness refuses that setting unless deterministic checks and an independent reviewer actually exist. Autonomy is something a project turns on once it has the checks and the review to justify it, rather than something inherited silently by any repository that adds a configuration file.

`approvals.publishing` defaults to `human` for the same reason and a stronger one: pushing a branch and opening a pull request is visible outside the machine the harness runs on, so it is opted in to rather than inherited. It is a separate approval from integration because it reaches further, not because it adds a step a person must take: a project that enables both publishes, merges, and cleans up without further human action. A project that enables publishing and leaves the merge to a person has its pull request opened only after the reviewer approves, so an open pull request carries only an approved change. The two approvals compose rather than imply one another, and [the Git model](v1-harness-design.md#git-model) sets out what each combination produces and what stays authoritative.

## Persistence Boundaries

### Repository Markdown

Human-readable product intent lives with the product repository. A recommended initial layout is:

```text
docs/
  product/
    brief.md
    goals/
  designs/
  specifications/
  decisions/
    invariants/
.yoyodyne/
  config.yaml
  personas/
```

These files are reviewable with the code and are the source of truth for their content. Beads records their workflow state and relationships but does not replace them with issue descriptions.

`decisions/` is the architect's decision home: one file per decision record, with the invariants extracted from them in `invariants/` beneath it, kept in their own directory because [the two have different lifecycles](v1-harness-design.md#decision-records-and-invariants). It sits next to `designs/` rather than replacing it, and the development manager has no counterpart directory because its output is Beads work rather than Markdown.

One word does double duty across this layout, and the two senses are worth separating. The `specifications/` directory above holds the architect's specifications — the detailed form of a design, which [artifact ownership](v1-harness-design.md#artifact-ownership) assigns to the architect in the same row as designs. The `product.specifications` *setting* is a different thing that happens to share the word: it names the single directory the product manager reads product intent from, which is `docs/product` by default. The shared store assembly reads three artifact homes — `docs/product` (this `product.specifications` setting), `docs/designs`, and `docs/decisions`, with the invariants directory excluded and read by `yoyo invariant` instead — one assembly shared by the commands and the repository tests. The architect's `specifications/` directory in the layout above is not among them. The layout block shows more than the store reads: `.yoyodyne/config.yaml` and `.yoyodyne/personas/` are read by configuration discovery and persona loading, which is why the count here is of artifact homes rather than of directories. [Configuration](../configuration.md#product-specifications) is the reference for it.

Everything under `.yoyodyne/` is machine-independent and belongs in version control. A single `.yoyodyne.yaml` file at the repository root is still accepted so an existing project keeps working without being migrated; when both exist in one directory, the directory form wins.

### Beads

Beads is a required v1 dependency and the durable source of truth for:

- work items, status, dependencies, blockers, and assignments;
- directive records and reconciliation work;
- approval records and durable questions;
- links from work to canonical artifact IDs and revisions;
- retry, handoff, and discovered follow-up work.

The harness uses the `bd` CLI through a narrow adapter in v1. Domain code must not depend on raw command output outside that adapter, leaving room for a different Beads integration mechanism later.

### Runtime state

Provider event streams, process metadata, locks, caches, and temporary run state live outside the product repository under a state directory suited to the operating system. Durable outcomes are summarized into Beads. Worktrees also live outside the primary checkout by default. Where that state directory is may be set for the machine: `state_root` in the machine's own `machine.yaml` under the configurations home, and never in the project file, which is committed and describes no machine — a `state_root` in a project configuration is refused at load by name. Resolution is `YOYODYNE_STATE_HOME`, then the machine key, then `XDG_STATE_HOME/yoyodyne`, then the platform default, in that order, the variable winning as the explicit instruction it already is. Every process that opens the root records the root it resolved in `.git/yoyodyne/state-root` of the primary checkout, and a process resolving a different root refuses to start naming both, so one product's state is never split across two roots by two layers; moving it is stopping the product, moving the directory, changing the setting, and removing the marker. `yoyo config show --origins` names the layer the root came from, and `yoyo doctor` reports the root, its origin, and whether the marker agrees. Secrets and provider credentials remain managed by the provider CLIs — including the forge CLI publishing uses — and are never copied into Beads, into project Markdown, or into an agent's prompt or context bundle. That is a statement about what the harness puts in front of an agent; it is not a claim that the credentials are unreachable from a process the harness started. See [what the Git model enforces](v1-harness-design.md#what-is-enforced-and-what-is-not).

The root's default is the machine home `~/.yoyodyne`, and what lies under it —
one directory per project named by `product.id` and bound to its repository, the
operator's pause, which `yoyo pause` sets for the whole machine, and the accounts
at the top, and the migration from the platform's earlier default — is
[the machine home design](machine-home.md).
The key, this precedence, the one resolver, and the guard are unchanged by it;
the guard's marker records the home the repository is bound into.

All durable records include `ProductID` and, where applicable, `RepositoryID`, even though v1 configures exactly one of each.

The closed vocabularies of the durable run state's schema stay closed: a reader may rely on the recorded set. An addition to a producing vocabulary is a deliberate act held by a conformance test that forces every consumer to be updated together, rather than by a refusal at save time — which would make older binaries reject records newer binaries legitimately wrote.

## Backend Boundary

The harness uses coding-agent CLIs as subprocess backends. A conceptual Go interface is:

```go
type AgentBackend interface {
	CheckAvailability(ctx context.Context, cfg BackendConfig) error
	Capabilities(ctx context.Context, cfg BackendConfig) (Capabilities, error)
	Start(ctx context.Context, req RunRequest) (Run, error)
	Resume(ctx context.Context, req ResumeRequest) (Run, error)
}
```

`RunRequest` contains the role instructions, context bundle, repository and worktree identity, permission policy, desired structured result, and correlation IDs. A run emits normalized events such as:

- run and turn started;
- agent message;
- tool or command started/completed;
- file change observed;
- usage reported;
- run completed, failed, cancelled, or timed out.

The harness persists the provider session ID when available, but does not assume all backends support identical resumption, event, tool-control, or usage features. `Capabilities` makes those differences explicit.

### Claude Code

Claude Code is the default backend for every v1 role. The adapter uses its non-interactive, structured-output mode and existing local authentication. The first walking skeleton only needs the developer path; manager and product-role prompting is added later.

### Codex

The original Claude-only V1 decision, recorded as claude-only-v1-execution and now kept only as history, deferred Codex. The current [provider adapter contract](provider-adapters-and-endpoints.md) admits it for all six roles. Its adapter uses `codex exec`, JSONL events, native resumable sessions, and explicit sandbox settings: worktree-write for developers and read-only inspection for other roles. Codex is not required to match every Claude Code feature. Unsupported role/backend or policy combinations fail validation before work is assigned.

Codex authentication is delegated to the locally installed CLI. It may use ChatGPT subscription authentication or an API key; the harness reports the active/missing state but never manages account credentials.

## Configuration

Agent definitions and behavior are configurable, while invariants — and role authority, which no configuration can grant or widen — remain enforced in code. The executable ships a versioned, read-only bundle of agent definitions and personas, so a project records only what is genuinely its own and never needs access to the Yoyodyne source checkout. What a project owns versus inherits, moving between the explicit and inheriting shapes, and how a bundle improvement reaches a materialized project are governed by [portable-agent-configuration](portable-agent-configuration.md). A project inherits the bundle by name and overlays what it changes:

```yaml
version: 1
extends: builtin:v1

product:
  id: yoyodyne
  repository: .

approvals:
  integration: automatic

checks:
  - go test ./...
  - go vet ./...

agents:
  developer:
    model: claude-opus-5-20260514
  reviewer:
    persona:
      version: house-1
      path: personas/reviewer.md
```

That is a complete configuration. The five default agents — product manager, architect, development manager, developer, and reviewer — come from `builtin:v1` with a role, a backend, a model selector, an instance count, and a versioned persona each. Three layers produce the effective configuration, later ones winning: harness defaults, the named bundle, then the project file. A field a layer does not mention is inherited; a field it does mention replaces the inherited value, except that `checks` is replaced as a whole list rather than concatenated, and a `persona` override replaces the inherited persona completely rather than merging into it. Removing an inherited agent is explicit, so an agent is never lost by being accidentally omitted.

The `checks` above are this project's own, and they are the harness's only view of the managed project's toolchain. Each entry is a shell command run in the worktree; the harness decides whether it passed and nothing else. A TypeScript, Python, or Java project declares its own commands in exactly the same place, which is what keeps the harness language-agnostic without needing per-language support.

`version` is the one field a project never inherits: it must be declared even when `extends` names a bundle that declares its own, so a file written against a different schema fails rather than loading as whatever the bundle happened to say. A configuration with no `extends` key is a complete standalone file that inherits only the harness defaults; that is the pre-directory shape, and it still loads unchanged.

Personas specialize how an agent works and can never grant it authority: the immutable role contracts are enforced in Go and prefix the configured guidance in the prompt. A persona `path` is relative to the project `.yoyodyne` directory and must name a Markdown file inside it. Configuration loading rejects unknown keys, unknown bundles, unsafe or non-Markdown persona paths, unknown role capabilities, invalid ownership, unsupported provider combinations, and automatic integration without both checks and review. Validation runs against the effective configuration, so a combination no single layer expressed still fails before any work is claimed.

[Configuration](../configuration.md) is the operator-facing reference for the layout, precedence, merge semantics, and inspection commands.
