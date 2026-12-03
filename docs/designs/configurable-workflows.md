---
id: configurable-workflows
kind: design
title: 'Configurable workflows: a declarative runtime over trusted actions'
supports:
    - v1-goals
covers:
    - internal/workflow
    - internal/action
    - internal/capability
    - internal/rolecapability
    - internal/authority
    - internal/separation
    - internal/agentcontext
checked_at: d0d048791f0d1315572c90f33cde8f683b27c2da
status: active
revisions:
    - action: created
      by: architect
      at: 2026-08-31T15:56:14Z
      reason: promoted from the operator's configurable-workflows brief (yoyodyne-ifd.210) with the twenty open questions settled; the authority model's reconciliation with the fixed-roles ruling is recorded in the authority-by-capability decision record
    - action: amended
      by: architect
      at: 2026-09-01T19:15:00Z
      reason: approved amendment 8f75545e from yoyodyne-ifd.209.10 - the question the developer had to decide alone is answered in the design; a capability is harness-exercised on the role's behalf, and call-site conversion proceeds on that reading
    - action: amended
      by: architect
      at: 2026-09-01T19:15:00Z
      reason: approved amendment 2268eabc from yoyodyne-ifd.209.15 - settled question 19 now distinguishes agent-judged gate evidence, which needs an assessor contract, from deterministic action outputs, which do not; the release-readiness gate is complete under this reading
    - action: amended
      by: architect
      at: 2026-09-05T17:40:00Z
      reason: yoyodyne-ifd.209.21 - recurring tasks recorded in the reserved trigger seat, yaml selects what and when and never authority, shim behavior (skip-in-flight, dated reports, carry-outs through existing typed actions) adopted as the contract; also carries approved amendment 0b6465dc, the human gate recorded as runtime envelope
    - action: amended
      by: architect
      at: 2026-09-05T17:40:00Z
      reason: yoyodyne-ifd.282 - agent memory recorded as the existing agent-context mechanism with the deltas decided, no fourth store, db-backed with bolt as an option at implementation, agent-authored writes budgeted, redacted, and audited through owned typed actions
    - action: amended
      by: architect
      at: 2026-09-07T20:00:00Z
      reason: yoyodyne-ifd.348 - the operator's direction that the management roles act rather than only record, stated as capability additions to the shipped default bundles enforced in Go per the authority-by-capability parity guard; scopes, durable counters incremented before the act, and the excluded capabilities named
    - action: amended
      by: architect
      at: 2026-09-18T21:40:00Z
      reason: 'operator design question of 2026-09-18 ruled: a harness-mediated read-only repository read for the management bundles, at a recorded commit, bounded, redacted, recorded, evidence-framed, product-manager content labeled as description, reviewer excluded; a distinct action from research; freshness discipline retained and recommended mechanical for yoyodyne-ifd.382'
    - action: amended
      by: architect
      at: 2026-09-25T04:00:00Z
      reason: yoyodyne-ifd.430.6 companion - the authority model names the program manager as the sixth shipped bundle and the first specialist, with its lane as a scope on existing tracker-action capabilities; the Sentinel becomes the second specialist
    - action: amended
      by: architect
      at: 2026-09-26T19:54:03Z
      reason: tool-interface companion - a conversation-invoked action is a tool, per the tool-interface design; one registry, two invokers
    - action: amended
      by: architect
      at: 2026-09-25T09:00:00Z
      reason: yoyodyne-ifd.209.19 - the interrupted-review path is a transition the built-in definitions carry, review to check on the outcome interrupted with a trace behind it, rather than an expected divergence; the killed-integration class stays recorded until reconciliation converts
    - action: amended
      by: architect
      at: 2026-09-25T04:56:31Z
      reason: yoyodyne-ifd.339 companion - the architect's pass named as the third recurring-task consumer, pointing at its design
    - action: amended
      by: architect
      at: 2026-09-26T16:00:00Z
      reason: yoyodyne-ifd.432.7 companion - the operators mapping's fourth namespace and the decide-amendments grant recorded beside the bundles they never reach
    - action: amended
      by: architect
      at: 2026-10-14T09:39:02.047187Z
      reason: 'Part 3 of renaming the product manager role to Lead Product Manager where a person reads it (yoyodyne-ifd.437.10): four places in the authority model and the recurring tasks now say Lead Product Manager. The revision log is history and is unchanged, and nothing else in the design changes.'
    - action: amended
      by: architect
      at: 2026-10-21T05:07:16.02005Z
      reason: 'Configurable-workflows half of scheduled-pass concurrency (yoyodyne-ifd.428.75.1), agreeing with the architect-loop revision of October 19: a recurring pass runs in its own conversation beside the scheduler''s pull; turns in one conversation run one at a time and passes of different conversations run at once up to a bound the harness sets; the lease, skipping a busy conversation, durable duplicate prevention, the intake hold, the spending pause, budgets committed before spend and durable pass records are unchanged; this is concurrency between conversations, not parallel steps inside a workflow. The program-manager design''s one task per scheduler pull is superseded here and is revised once that design is split. The architect''s pass is no longer called daily.'
    - action: amended
      by: architect
      at: 2026-10-25T17:10:01.920525Z
      reason: 'yoyodyne-ifd.428.123: the declarative workflow graph will run the delivery pipeline and is not retired. Until the switch, the run record alone decides a run''s next step, and a lifecycle change keeps the graph in step only through one comparison in make test. The graph becomes the default for new runs after four tests recorded in the design are met. Nine build pieces are named for the development manager. Only this section changes; written from main at bd060907. Resent after the word check refused three joined words.'
    - action: amended
      by: architect
      at: 2026-11-19T16:42:24.315135Z
      reason: Replaces every use of the retired word for a required check in this design's prose with the check or the step it means, as the register of terms asks of the documents on its retired-word row; part of the item replacing coined vocabulary in the architect's documents (yoyodyne-ifd.437.21). Written whole from main 0bf2289a. No decision in the design changes.
    - action: amended
      by: architect
      at: 2026-11-23T11:11:55.95629Z
      reason: 'yoyodyne-y06u: the workflow visualizer design (workflow-diagrams) is on main; this design now points to it and states that a fixed description of Go code is not a workflow, is refused by the runnable loader and drives nothing, and that drawing a definition is not the visual authoring left for later. No decision changes. Written from main e22b582a.'
    - action: amended
      by: architect
      at: 2026-11-24T01:24:05.281487Z
      reason: 'yoyodyne-ifd.428.204: rules what the workflow record says when a run''s checks reach a time limit. The record stays at its checks step, a continued run carries on from there, only the run record says whether a run is going, and one build piece is named with its tests. Nothing else in the section changes. Written from main b7991bace3a0.'
    - action: amended
      by: architect
      at: 2026-12-03T21:41:28.618678Z
      reason: 'yoyodyne-ihd7.8: names the code this design covers: workflow definitions and their loader, registered actions, the permissions each role holds and how they are checked, the rules keeping a role from approving or vouching for its own work, and agent memory. The folders were chosen from the code folder listing at main d0d048791f0d and what the design describes; the code inside them was not read. Recurring tasks are left out because no folder clearly holds them. The section text is unchanged; only the header and revision log change.'
approvals:
    - policy: approvals.designs
      revision: 12
      by: harness
      at: 2026-10-14T09:39:02.047187Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 922, for document-922.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 13
      by: harness
      at: 2026-10-21T05:07:16.02005Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1387, for document-1387.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 14
      by: harness
      at: 2026-10-25T17:10:01.920525Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1725, for document-1725.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 15
      by: harness
      at: 2026-11-19T16:42:24.315135Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3104, for document-3104.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 16
      by: harness
      at: 2026-11-23T11:11:55.95629Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3663, for document-3663.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 17
      by: harness
      at: 2026-11-24T01:24:05.281487Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3788, for document-3788.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 18
      by: harness
      at: 2026-12-03T21:41:28.618678Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4927, for document-4927.1 under the automatic approval policy
---
# Configurable workflows: a declarative runtime over trusted actions

## What this is for

The delivery loop's topology is Go control flow: a project can configure checks, agents, models, and budgets, but cannot read or change the sequence as an artifact. This design makes the workflows Yoyodyne already executes declarative, versioned, validated, resumable, and visible — serving the goals that roles and policies stay configurable without safety invariants becoming optional, that the operator can see what runs on their behalf, and that it works on other people's projects, whose sequences will eventually differ. Behavior parity comes first: the existing delivery loop is represented before anything new is expressible.

## The trust model

Five layers, in descending configurability. A **workflow definition** (project-owned) selects step names, registered actions, schema-permitted parameters, outcome transitions, budgets, and terminals. An **agent profile** (project-owned) binds a logical agent to a role contract, backend, model, persona, context policy, triggers, and workflow participation — narrowing its role, never widening it. A **role definition** (protected, operator-controlled) composes named capability primitives with scopes and separation constraints. **Capabilities and actions** (Go, not configurable) define what reading, mutating, evidencing, publishing, and integrating *mean* and enforce it. The **runtime envelope** (Go, not configurable) wraps every action in leases, holds, directives, cancellation, persistence, redaction, idempotency, and revision binding — guarantees around actions, never optional steps. Configuration selects sequence; it cannot grant capability. That sentence is enforced by the invariant `configuration-never-grants-authority`.

A capability is authority the harness exercises on the role's behalf, never authority the agent wields. A capability in a bundle means: when this role, through a registered action, requests that class of operation, the harness performs it subject to the capability's scope and the runtime separation policy. Roles decide, the harness performs — the same boundary the Git model states — and the authority workstream's call-site conversion proceeds on this reading.

## Definitions and validation

The schema is a state machine, not a DAG: sequential steps, conditional transitions on typed action outcomes, bounded loops, durable waits (`$wait`, a runtime destination no definition can replace), and named terminals. No expressions, no parallel joins, no arbitrary code; action parameters are typed literals and configuration references only. Loading produces a compiled, normalized, digest-pinned definition or a complete failure before any work is claimed. Validation covers the structural set (known schema and actions, every outcome handled, every destination real, no unreachable steps, every cycle crossing a declared budget or trusted wait) and the safety set (capability compatibility, automatic integration requiring checks and an independent reviewer, no project shell outside the configured-check action, bounded size). `yoyo workflow validate` and `show --effective` are the inspection surface; a binding names a project file or a built-in template explicitly, and nothing is silently merged.

A definition can also be drawn. [Drawing a project's workflows](workflow-diagrams.md) sets `yoyo workflow draw` and a dashboard page that draw the effective definitions, and adds fixed descriptions of intake, the merge queue and what happens after a change lands, which are still Go code rather than definitions. A fixed description is not a workflow: it carries `describes: code`, the loader for runnable definitions refuses it, only the description loader accepts its extra fields, and no code chooses a step from it. Drawing adds nothing a definition may configure, and it is not the visual authoring the conversion order below leaves for demonstrated need: it shows a definition and never edits one.

## Actions and evidence

Actions are registered in Go with a descriptor — subject types, outcomes, parameter schema, required capabilities, mutation class, evidence inputs and outputs, revision behavior, idempotency — and are deliberately coarse: `candidate.integrate` is one operation that takes the promotion lease, verifies authorization evidence, integrates under existing policy, records, and releases. Security-sensitive internals are never assembled from individually optional pieces. An action returns an outcome; only the definition maps outcomes to destinations. An action marked invocable from a conversation is a tool, described, bounded, and granted as [tool-interface](tool-interface.md) specifies; one registry serves both invokers.

Evidence is a typed fact bound to a revision — protected paths accepted for candidate X; checks passed for X under check-set digest Y; reviewer R approved X against item revision Z; the target stood at commit W when authorization was evaluated — minted only by the trusted action that performed the operation, verified by later actions for producer, type, subject, revision, configuration digest, and invalidation. Any new candidate revision invalidates all candidate-bound evidence; target movement invalidates the target-position evidence alone and drives replay; a changed check set invalidates check evidence. Static validation catches bad paths first; the runtime proof is the final boundary, per `integration-requires-revision-bound-evidence`.

## The runtime

One durable transition at a time: load the instance and its pinned definition; take the instance lease; re-read holds, directives, cancellation, and subject revision at the boundary; create or recover the step-attempt record and idempotency key; invoke; persist outcome, evidence, cost, and side-effect identifiers; resolve the transition from the *pinned* definition; atomically record the next step before releasing the lease; emit the canonical event the read model consumes. Reconciliation after a death reads the attempt and side-effect evidence and adopts, safely re-executes under the same key, or records an operator-visible ambiguity — it never assumes an unrecorded action did nothing. Instances are pinned to workflow ID, revision, schema version, and content digest before the first action; edits apply to new instances through an explicit reload boundary; deleting a file strands nothing because the pinned definition is durable; V1 performs no automatic migration.

A resumed run earns its checks and verdict again, and the definitions say so. A run interrupted after its change was last written and before a verdict resumes at the checks whatever step it was interrupted in, because check and verdict evidence bound to the candidate is not carried across an interruption nobody witnessed. That is a path the pipeline takes, so the built-in definitions carry it rather than recording it as a divergence: `candidate.review` produces the outcome `interrupted`, whose destination is `candidate.check`, and the parity trace behind it is the recorded interrupted-review path. The separation rule is unchanged by it, since every route to the promotion still crosses the checks and a verdict after the last write. A process killed inside `candidate.integrate` and settled by reconciliation remains a recorded divergence until the reconciliation slice converts, because reconciliation is not yet an action a definition can name.

## The authority model

Sequenced as the brief's authority workstream, with its guard binding: the authority inventory and the capability registry land before anything is configurable; the five roles are expressed as shipped default bundles that reproduce current behavior exactly, checked against the inventory; authorization call sites convert from role names to capability-and-scope checks, with separation policy (reviewer independence, no self-approval, no evidence self-minting) as runtime rules a static bundle cannot prove; only then do protected operator-defined bundles load; and the closed role-name type is removed last, with compatibility decoding for durable records. Every invocation pins the role-contract revision and digest that authorized it; **authority changes never apply to an in-flight step attempt** — new invocations only, no exceptions, no migration of authority ever.

The shipped default bundles for the management roles carry acting authority, not merely recording authority. The development manager holds `run.cause`, `run.repair-continue`, `publication.merge-repeat`, and a bounded `budget.cross-cap`, each scoped to work it may act on, each refused while the intake hold or the spending pause applies, each bounded by durable per-item counters incremented before the act, and each recording what was done and why. The Lead Product Manager holds `work-item.repair-state` over her own backlog — terminal-run blockers, dead dependency links, attributions — which is state hygiene and never a substitute for closing or retiring. Neither bundle carries the minting of evidence a check or a review produces, approval of work it caused, integration, or writes to protected role definitions; the separation policy and the integration evidence rule refuse those whatever a bundle says. Broad authority is visible authority: every act is recorded and reported under the communication rule.

Role definitions may live in the repository under `.yoyodyne/roles/` with two hard properties: the protected-path comparison refuses any grant naming that directory — an absolute exception to the grant mechanism, with no decided-change override — and no definition is effective until operator-authorized activation records its digest, so the *activated digest* is the authority and a file changed by anyone is inert until a person activates it. Audit history is a CLI surface, never an agent one.

The management bundles — Lead Product Manager, development manager, architect — hold `repository.read` and `repository.list`: the harness resolves a named path, or one directory's names, against the tree of a recorded commit, never the working tree, bounded per turn by count and bytes, redacted, recorded on the conversation as commit, path, and time, and returned as evidence framed as untrusted. Confinement holds by construction, because a committed tree contains no traversable link. Content returned to the Lead Product Manager is labeled as description of the implementation, never intent. The reviewer holds neither; its evidence is the change. This is a distinct action from research, which is evidence from outside the repository.

The operators mapping gains a fourth identifier namespace, `dashboard_token`, and a grant, `decide-amendments`, for a person acting from the dashboard as [observability-and-dashboard](observability-and-dashboard.md) specifies; both are properties of the person, and no token or configuration key grants either to a role.

A sixth shipped bundle, the program manager, holds the management reads plus a lane-scoped admission and ordering set, its own memory and lane report, reports, amendment proposals, the ask channel, and one bounded request to the supervisor; it is specified in [program-manager](program-manager.md) and recorded as a shipped Go bundle rather than an operator-defined one in [program-manager-is-a-shipped-bundle](../decisions/program-manager-is-a-shipped-bundle.md). Its lane is a scope on existing tracker-action capabilities, enforced at the authority table, and it is the first specialist to ship; the Sentinel below is the second.

## Profiles, context, triggers, and the Sentinel

Every agent eventually shares one chassis — identity, role contract, backend, model, persona, context policy, triggers, typed outputs, budgets — without authorities becoming interchangeable. Context continuity is `invocation`, `subject`, or `agent`; agent continuity is durable-state reconstruction, never a provider session (`durable-state-is-provider-independent` already binds this), each invocation recording the context revision it read and produced, with compaction keeping provenance. Triggers — workflow, request, event, schedule — decide *when* an agent gets an opportunity to judge, never what it must conclude; a trigger class must be permitted by the validated role contract.

### Recurring tasks

A recurring task is a schedule-triggered instance of a named agent's bounded task workflow. Configuration selects **what and when, never authority**: the task definition — which workflow, which prompt or guidance reference — is project configuration; how often it runs and per-task enablement are operator-local policy, per settled question 16; and everything the task can do is bounded by the agent's validated role contract, per `configuration-never-grants-authority` — a task is a reason to invoke an agent, never a wider agent.

Runtime behavior, from the proven interim shim: an instance **skips when a turn is in flight** on the agent's conversation — the conversation lease is the test — rather than queueing behind it; each run produces a **durable dated report**; and anything the task decides to do is a **carry-out listed for execution through the agent's existing typed action paths** — the tracker actions, proposals, and requests that role already has — never a new mutation path. One instance per task per window, deduplicated durably; every instance is held to the standing limits — intake hold where it applies, the spending pause always, budgets committed before spend.

**Passes run side by side across conversations, one at a time within each.** A recurring pass runs in its own conversation beside the scheduler's pull, never inside it, so a long pass holds up no developer run and no other agent's pass. Within one conversation turns run one at a time: the conversation lease admits one turn, and a pass that finds it held skips as stated above. Passes of different conversations run at the same time, up to a bound the harness sets on how many run at once. A pass that falls due while every place under that bound is taken is not started; it starts at the next pull that finds a place, and it is still the one instance for its window. Running side by side changes none of these: the conversation lease and skipping a busy conversation; one instance per task per window, recorded durably before the provider is called so no pass runs twice; the intake hold where it applies; the spending pause, read before every pass; budgets committed before any spend; and a durable record of every pass. The conversation ownership rules in [management-and-supervision](management-and-supervision.md) are unchanged: each conversation still belongs to one agent, and only its own turns run in it.

This is concurrency between separate conversations, not inside a workflow. A workflow definition still has no parallel steps or joins, as the definitions section states; two passes running at once are two instances of two tasks, each taking one durable transition at a time. The statement in [program-manager](program-manager.md) that at most one task fires per scheduler pull is replaced by this paragraph, and that design is revised to say so; until then this paragraph and [architect-loop](architect-loop.md) are the rule. The operations guide's description of how often recurring tasks fire and whether passes wait for one another is brought into line with this paragraph by the change that builds it.

First consumers: the development manager's hourly sweep (find, fix, file, report, under its item's constraints), the Lead Product Manager's twice-daily coherence scan, and the architect's pass on the schedule the project configures, specified in [architect-loop](architect-loop.md).

### Agent memory

Memory **is** the agent-context mechanism — continuity modes, typed stores, append-only revisions, compaction with provenance — not a new concept beside it. **No fourth store:** durable conversations remain the interaction record, tracker notes remain the work record, and memory is the derived, revisioned store under the state root that may *reference* both and copies neither; a memory blob inside a conversation record is refused. The store is db-backed as an implementation choice — bolt is an acceptable option, decided at implementation like the other runtime-state formats. Agent-authored memory is written only through typed context actions the role contract owns, **budgeted** by per-store size caps, **redacted** before persistence like every durable record, and **audited** — each revision records the invocation that produced it, which the design already requires. Personality is persona plus memory: the persona is fixed guidance, memory tunes judgment across invocations, and neither ever overrides a canonical artifact or becomes private workflow truth, per the standing invariant.

The Sentinel is the second specialist, after the program manager: an observer bundle — read canonical evidence, read-write its own context, publish operator alerts — with no project-state mutation, no evidence a check or a review relies on, no verdicts. Its alerting is model-judged by design: no configured severity, keyword, or corroboration rule decides whether an alert is raised, and the compiler refuses a definition that routes the `alert` outcome anywhere but the trusted publisher. An alert is a distinct record projected into the report stream; operator feedback is append-only, linked to the alert, and derives a versioned, inspectable, reversible preference profile — a negative example, never a suppression rule. A continuous observer and an assessor whose judgment a step waits on are different agents even when they share a domain, because accumulation and independence are incompatible in one identity.

## Conversion order and the recorded trade

Delivery first — it is bounded, tested, safety-critical, and durable — behind the brief's parity discipline: freeze the behavioral baseline, wrap existing code as actions unchanged, run the compiled definition against the baseline, keep an opt-in trial alongside the old path, then default for new runs with legacy resume preserved; existing incomplete runs stay resumable throughout. Triage second, preserving the docket's caps and authority. Management requests third: **ifd.142 proceeds bespoke, per the operator's recorded trade, and converts here — its durable records must therefore map onto instances and interrupts without loss, which constrains 142's persistence now.** The specialist substrate and Sentinel fourth. Parallel branches, fan-out, visual authoring, and new kinds of check that produce evidence wait for demonstrated need. A step only a person can take — one satisfied only by a person's durable recorded act — is part of the runtime envelope and available to definitions now, not a deferred kind of check.

### Whether the graph runs the pipeline

Decided on 25 October 2026 for the item asking whether the declarative workflow graph will run the delivery pipeline or be retired (yoyodyne-ifd.428.123).

**The decision.** The graph will run the delivery pipeline. It is not retired. The operating rules say the sequence of steps a change goes through is project-owned data, with the capability behind each step kept in trusted code; retiring the graph would leave that rule with nothing behind it, and every project's sequence would stay fixed in Go. What this decision ends is the graph costing every lifecycle change a second edit while it decides nothing.

**Until the switch.** These hold for every run until the conditions below are met:

- The run record is the only record any code decides a run's next step from. No code reads a workflow instance's position to choose what a run does.
- A change to the run lifecycle keeps the graph in step through one check in `make test`: the comparison of the built-in delivery definition with the paths the pipeline records. The change either updates the built-in definition so the comparison passes, or adds the difference, with its reason, to the list of known differences the comparison reads. Nothing else about the graph is asked of a lifecycle change.
- The path for an interrupted review, and the difference recorded for an integration whose process was killed, stay as the runtime section above describes them.

**When checks reach a time limit.** Decided on November 23, 2026 for the item asking what the workflow record says when a run's checks hit their time limit and the harness then continues the run (yoyodyne-ifd.428.204). It is not built: at main b7991bace3a0 such a stop is recorded as the outcome `unrunnable`, which moves the workflow instance to `abandoned`, and a finished instance refuses every later step, so a run the harness continued keeps a record saying it was abandoned.

- A check that reached its own limit, or a check stage that reached its limit, is unfinished: it neither passed nor failed. It produces no outcome in the workflow. The instance stays in the state `check`, with nothing added to it, whether or not the run is later continued.
- A run continued after such a stop, by the harness or by a decision, carries on from `check` in the same instance. A finished instance is never reopened, and after this change none has to be for this stop.
- Whether a run is going or has ended is read only from the run record. An instance standing in a state says where in the sequence the run last stood and claims neither. Only an instance in a terminal claims the run is over, so the two records disagree only where the instance is in a terminal and the run goes on, and this stop no longer produces that.
- A run the harness will continue by itself at its checks records no difference between itself and its instance when it stops, because nothing has gone wrong between them. Where the harness will not continue it, the run record takes the same note any run takes when it ends partway through the sequence, naming the state `check`. That note is written at the stop where the answer is already known, and otherwise with the record that the harness refused the continuation. A settlement that ends such a run after its process died follows the same rule. If the run is later continued all the same, the note stays as history and the instance carries on from `check`.
- Every other check that could not run, one cancelled or one whose infrastructure failed, still produces `unrunnable`. A run stopped to move onto a new build is covered by its own item (yoyodyne-ifd.428.147).
- Workflow records already written are left as they are. The run record's note is what tells a reader of one of them that the two parted.

Two other answers were rejected. Moving the instance to `abandoned` only once the run can no longer be continued needs the code that retires a stopped run to compile and step a definition, which that code deliberately does not do. Reopening a finished instance would make a terminal mean nothing.

**When the graph takes over.** All four of these must be true, and each can be checked from records:

1. The runtime above exists as built: every action has a step-attempt record, each attempt has a key that makes repeating the step after a death safe, and a step whose process died is settled by adopting its result, running it again under the same key, or recording it for the development manager.
2. Every delivery action declares its outcomes in its descriptor, and every outcome the pipeline produces is a declared one.
3. The comparison with the frozen baseline passes with no known differences left on its list.
4. An opt-in trial has run at least 50 delivery runs over at least seven days beside the old path. Among them is at least one interrupted review that was resumed, and at least one integration whose process was killed and was then settled. Each of those ended as the old path would have ended it.

Then the graph becomes the default for new runs. A run started on the old path finishes on the old path.

**After the switch.** The workflow instance holds where a run stands, and the state in the run record is worked out from it through the translation table of settled question 8. Both are written by the one function that changes a run's state, so the two cannot disagree. This follows the rule in [one owner for each guarantee](one-owner-for-each-guarantee.md) that a guarantee has one owning component and one way in.

**What to build.** Nine pieces, for the development manager to split into work items in this order:

1. The step-attempt record and the key that makes repeating a step safe.
2. Settling a step whose process died: adopt, run again under the same key, or record it for the development manager.
3. Outcome declarations in every delivery action's descriptor, checked against the outcomes the pipeline produces.
4. The comparison with the frozen baseline and its list of known differences, each with a reason, run in `make test`.
5. A check in `make test` that no code reads a workflow instance's position before the switch.
6. The opt-in trial for one project, with a record that counts its runs and days and shows whether the interrupted review and the killed integration have each occurred and how they ended.
7. Making the graph the default for new runs, with old runs finishing on the old path.
8. The function that changes a run's state writing the instance position and the run record's state, worked out from that position, together.
9. Removing the old path once no run started on it remains open.

One more piece stands apart from that order, waits on none of them, and is built on the code as it stands once the item about a run stopped to move onto a new build (yoyodyne-ifd.428.147) has landed. It makes a check stopped by a time limit leave the instance in `check`, as ruled above. It corrects the sentence in the comment beside `unrunnable` that counts a check that timed out, in the built-in delivery definition and, where they carry it, the human approval definition and this repository's own copy; a comment is not part of the digest, so running instances stay pinned as they are. Where the comparison with the frozen baseline holds such a path, the piece either updates it or lists the difference with its reason. Its tests show:

- a check that reached its own limit, and a stage that reached its limit, each leave the instance in `check`, with no note where the harness will continue the run;
- a run continued after either stop goes on to review in the same instance with no note;
- a run whose reruns are spent, and a run whose continuation was refused, each carry the note naming `check`;
- a cancelled check still moves the instance to `abandoned`.

**Alternatives rejected.** Retiring the graph, which drops the operating rule and leaves every project's sequence in Go. Keeping the graph and the pipeline in full step forever without a switch, which keeps the second edit on every lifecycle change for nothing. Switching now, before step attempts and settling exist, which lets a process that dies partway through a step repeat what it already did, such as opening a second pull request.

**What a reviewer can check.** Before the switch, no code chooses a run's next step from an instance's position, and `make test` fails on a lifecycle change that neither updates the built-in definition nor records the difference with a reason. Once the piece above is built, no check stopped by a time limit moves an instance to a terminal. The switch is made only where the four conditions are met in the records. After it, the instance position and the state in the run record are written by one function, and a run started on the old path never moves to the new one.

## The twenty questions, settled

1. The run record remains authoritative for delivery-specific facts (worktree, branch, publication); instances own topology position; step attempts own attempt-level provider evidence. One home per fact, instance referencing run ID.
2. Pinned definitions are stored once, content-addressed by digest; instances carry the digest and source identity.
3. An operation is a configurable action when reordering it or making a step wait on it is meaningful and evidence checks keep it safe; waits, leases, redaction, prompt assembly, and evidence assembly stay runtime-internal. The brief's example decomposition is the initial registry.
4. Typed literals and configuration references. No expression language.
5. Human integration is a terminal preserved outcome, as the example shows — the operator's integration happens outside the harness, so an interrupt would promise a resumption that never comes, and two policy-selected workflows double maintenance for one branch.
6. New projects get materialized workflow files from `init`; existing projects keep built-in selection until they explicitly eject a copy. Either way the effective definition and digest are inspectable and nothing merges silently.
7. An explicit reload verb through the canonical service (restart also suffices). No file watching in V1.
8. `runstate.Phase` values become compatibility projections through one translation table owned by the read model.
9. The four evidence types above, plus review-independence evidence and publication state; invalidation rules as stated in the evidence section. Integration does not migrate until all are minted and verified by the wrapped actions.
10. Subworkflows, when they arrive, get nested instance identity with a parent reference — auditability over namespace convenience.
11. The rule, not an enumeration: changes not touching an instance's current step, completed path, budget semantics, or evidence requirements are migration-eligible; everything else starts a new instance. V1 migrates nothing automatically.
12. Workflow selection becomes a development-manager recommendation only after delivery, triage, and management conversions are proven and under the management-loop protocol's pattern of acting only on recorded evidence; static binding until then.
13. The capability vocabulary is derived from the authority inventory (workstream step 1), not invented ahead of it; the scope model is settled now — a capability is a primitive ID plus a typed scope (evidence class, artifact kind, tool permission set, alert channel).
14. Repository residence under `.yoyodyne/roles/` with the grant-refusal and activation-digest properties above; operator-only activation; CLI audit surface.
15. Agent context is an append-only revision log per store under the state root; compaction produces a new revision recording its sources; retention details settle with the implementing milestone.
16. Event subscriptions and workflow bindings are project configuration; schedules are operator-local policy, like account pools; both activate at the same explicit reload boundary, new invocations only.
17. An alert is a distinct record projected into the report stream — reports are write-once and decide nothing, and grafting delivery state and feedback onto the simplest channel we have would complicate it for everything else.
18. Preferences promote product-to-global by an explicit operator command that copies the derived preference and never the evidence; the global profile records provenance by ID reference only.
19. The registered-assessor pairing binds evidence that an agent's judgment produces and a step waits on: such evidence requires an assessor contract granting that evidence authority, and the compiler enforces the pairing. Evidence minted by a deterministic registered action needs no assessor contract — the action registry is its authority and its output is typed evidence like any other — so a required step built entirely from deterministic actions is complete as built. An agent output no workflow step waits on is advisory.
20. Never. An in-flight step attempt keeps the authority that authorized it; role-definition changes reach new invocations only.
