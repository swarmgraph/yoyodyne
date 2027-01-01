---
id: configuration
kind: part
title: 'Configuration: how a project''s settings are loaded, checked, and defaulted'
supports:
    - design-document-upkeep
covers:
    - internal/config
checked_at: 771add42a64f51c21867d0230378cb854551511f
built: built
parent: overview
passages:
    - id: p10.1
      at: rules-that-must-hold/1
      words: Configuration never grants a role authority. There is
      changed: 10
    - id: p10.2
      at: rules-that-must-hold/2
      words: Every product path stays inside the repository. The
      changed: 10
    - id: p10.3
      at: rules-that-must-hold/3
      words: Anything that lets work leave without a person
      changed: 10
    - id: p10.4
      at: rules-that-must-hold/4
      words: A new setting, left at its default, does
      changed: 10
    - id: p10.5
      at: rules-that-must-hold/5
      words: Zero means one of three things, and each
      changed: 10
    - id: p10.6
      at: rules-that-must-hold/6
      words: Some limits are held in code and a
      changed: 10
    - id: p10.7
      at: rules-that-must-hold/7
      words: Each merge queue check must be one of
      changed: 10
    - id: p10.8
      at: rules-that-must-hold/8
      words: 'The Slack section holds no credential: the tokens'
      changed: 10
    - id: p10.9
      at: rules-that-must-hold/9
      words: A persona is at most 32 KiB and
      changed: 10
    - id: p10.10
      at: rules-that-must-hold/10
      words: Only a program manager may name a lane,
      changed: 10
    - id: p10.11
      at: rules-that-must-hold/11
      words: A list of intent checks means nothing without
      changed: 10
status: active
revision: 10
changed:
    action: amended
    by: architect
    at: 2026-12-31T02:01:53.349145Z
    reason: The line on workflow diagrams said only that a project's workflows are drawn on request. The design it links to now describes a picture of the roles, their models and who hands work to whom, with the steps of a run below, on a dashboard page and by the command yoyo workflow draw. At main bcf0ac61c no code has a workflow command or page, so the line now says neither is built. Nothing else in the section changes, and no rule changes. Part of correcting documents whose built marks or text are wrong.
approved:
    policy: approvals.designs
    revision: 10
    by: harness
    at: 2026-12-31T02:01:53.349145Z
    reason: confirmed by the harness in conversation chat-50e9bea9a588e8e4014d76bf64480cbd, turn 286, for document-286.1 under the automatic approval policy
---
# Configuration

Part of: overview

This describes how the configuration part works now. It was written from the first 96 KiB of the main configuration file in `internal/config`, read at main d0d048791f0d on December 3, 2026. The last 32 KiB of that file, which holds the rest of the checks a configuration must pass when it loads and the code that combines the shipped bundle with a project's own file, has not been read for this description, and neither have the other source files in the folder. Where this description says nothing about them, that is why.

## What the part does

It loads a project's effective configuration from the project's `.yoyodyne` directory and checks it before anything runs. A project owns its configuration outright: `yoyo init` writes a complete file from the bundle shipped inside the executable and copies that bundle's personas into the project, so what runs is what the project can read. A project may instead name the shipped bundle with `extends` and write only what it changes; it then gets better defaults when the executable improves, at the cost of a file that no longer says everything.

One configuration holds these sections:

- **product**: the product and repository identifiers, the repository, and the folders the governed documents live in (specifications, invariants, designs, decisions), the documentation the project ships, and which folders count as code.
- **execution**: how runs are carried out: developer slots and what each prefers, check time limits, waiting on provider usage limits and overloaded servers, how often the queue and the forge are read, the main branch check schedule, the merge queue, the failure brake, models for developers and reviewers, and the build cache size.
- **triage**: when stuck work is put on the docket and how many review rounds and repair attempts it may have.
- **exchange** and **conversation**: the most rounds one question between roles may take, and how many landings a management conversation's picture of the repository may fall behind before it is read again.
- **research** and **outside_files**: what the product manager may look up outside the repository, and which hosts a pinned outside file may come from. Both are empty, and so off, unless the project fills them.
- **approvals**: who approves the brief, the goals, designs, work items, integration, publishing, and releases.
- **checks** and the other check lists: the checks every change runs, the checks added only for changes touching named paths, the checks run once per landing, the checks run on the head of the target branch on a schedule, the checks a document landing runs, and the checks the merge queue runs on a candidate.
- **agents**, **accounts**, **operators**, **providers**: each agent's role, provider, model, effort, account, persona, and limits; the provider accounts; the people the project recognizes; and any provider the project declares itself.
- **slack**, **services**, **recurring_tasks**, **mcp**, **intake**, **documents**, **release**, **review_threads**, **intent**, **team**, **install**, **environments**, **failing_tests**, **review_limits**, **work_items**: each described by the file in the folder that handles it.

When a configuration fails its checks, every problem is reported at once, not only the first.

## Rules that must hold

1. Configuration never grants a role authority. There is no key for what an agent may do: a project naming one is refused like any unknown key. What an agent may do comes from its shipped role, or from a role definition a person activated by its exact content. A role definition may narrow an agent's tool access and never widen it.
2. Every product path stays inside the repository. The specifications, invariants, designs, and decisions folders, each shipped documentation path, and each code folder are refused if absolute or if they climb out of the repository, because text read from them is put in front of roles as intent or constraint.
3. Anything that lets work leave without a person is something a project turns on, never something it inherits. Work items, integration, publishing, and releases default to a person approving. Admitting work items automatically is refused unless the project records goal approvals. Classes of work admitted without asking are empty by default and only the classes the harness names are accepted. Research sources and outside file hosts default to none, which reaches nothing.
4. A new setting, left at its default, does not change the configuration's revision. New sections are left out of the serialized form while they hold only defaults, so a project that says nothing keeps the revision it had. The switch for declarative delivery is always written out, so a project that turned it off is told apart from one on the default.
5. Zero means one of three things, and each setting says which. For repair attempts, integration retries, relaunches after a provider error, and the longest wait on a usage limit, zero is a deliberate choice. For the time limit on one check, on a check stage, on a landing check, the pause after an overloaded server, the pause between usage limit probes, the queue reading interval, the wait before a restart onto a new build, and the merge queue batch (`execution.merge_queue_code_batch`), zero is refused; a file that writes a zero batch fails to load, and only a configuration built in code without the key reads it as the default of 4. For the forge check interval, the main branch check interval, the wait for GitHub's result on the head of main (`execution.main_forge_wait_limit`, which reads as 2 hours), the time developer slots may have nothing to start before the review of unmet goals starts (`execution.goal_review_idle_after`, which reads as 30 minutes), how long one merge queue step may run before its entry is shown as a problem (`execution.merge_queue_step_overdue_after`, which reads as 2 hours), and the build cache size, zero reads as the default.
6. Some limits are held in code and a project may not move them past their bounds: the forge check interval is at least one minute; the main branch check interval at least 30 minutes; the wait for GitHub's result on the head of main at least 30 minutes; the time developer slots may have nothing to start before the review of unmet goals starts at least 5 minutes, so a short gap between one run ending and the next starting never starts a review; the merge queue batch from 1 to 8; the build cache from 5 to 1000 GiB; the largest outside file 50 MiB; a conversation's landings threshold at most 200; an exchange's rounds at least one.
7. Each merge queue check must be one of the project's checks, so the queue never runs a command nobody configured.
8. The Slack section holds no credential: the tokens live only in the Slack service's environment. Who may steer the harness is stated once, under operators, and never in the Slack section.
9. A persona is at most 32 KiB and can never remove a rule the harness holds in code.
10. Only a program manager may name a lane, and no two may name the same one.
11. A list of intent checks means nothing without a companion intent repository, and is refused without one.

## What it connects to

Nearly every other part reads it. The scheduler reads the developer slots, their preferences, the queue reading interval, the failure brake, and the limit on pull requests waiting for a person. Developer runs read the check lists and time limits, the usage limit waits, and the models. The merge queue reads its switch, its checks, its batch size, and when a step is overdue. The main branch check reads its commands and schedule, and the checks it reads from the forge instead with their wait limit. The provider adapters read the providers, accounts, models, effort, and what a Claude Code or Codex invocation is given beside its prompt. Research and outside files read their own sections. The reviewer's copy of a change and the size check in front of the checks both read the review limits, so they always agree.

The part descriptions folder is one fixed folder, `docs/parts`, and not a setting, and it is not among the protected document folders, so a developer whose change makes a description untrue may correct it.

The designs and decision records that sit under this description:

- Designs: [the machine home](../designs/machine-home.md), where the harness keeps everything that is not the repository; [configurable workflows](../designs/configurable-workflows.md), the project's own delivery steps run over trusted actions; [portable agent configuration](../designs/portable-agent-configuration.md), how the shipped bundle is copied into a project and what it may change; [project groups](../designs/project-groups.md), several repositories sharing one intent and one set of management roles; and [a picture of the workflow](../designs/workflow-diagrams.md), the roles, their models and who hands work to whom, with the steps of a run below them, drawn from the project's configuration. The dashboard's Workflow page and the command `yoyo workflow draw` both draw the roles now; the steps of a run are not built yet.
- Decision records: [authority by capability](../decisions/authority-by-capability.md), why what a role may do is held in code rather than named in configuration; [which limits stay in code](../decisions/limits-held-in-code.md); [the program manager as a shipped bundle](../decisions/program-manager-is-a-shipped-bundle.md); and [role configuration changes stay in the repository](../decisions/role-configuration-changes-stay-in-the-repository.md), how a role changes a setting it owns.

The guides for someone changing a project's configuration sit under this description, one per group of settings. A guide may name code outside this part's folder, because its list of code only decides which guides are checked again when that code changes:

- [Writing a project configuration](../guides/configuration/setup.md)
- [Configuring the agents, operators, personas, and reporting](../guides/configuration/agents.md)
- [Configuring the agents' conversations, and what they may read and call](../guides/configuration/conversations-and-reach.md)
- [Running on several Claude accounts: quick start](../guides/configuration/several-claude-accounts.md)
- [Using MCP servers](../guides/configuration/mcp-servers.md)
- [Configuring the checks a change has to pass](../guides/configuration/runs.md)
- [Configuring provider waits](../guides/configuration/recovery.md), and the guides split from it:
  - [Configuring each agent's model version, effort, sub-agents, and what its provider session is given](../guides/configuration/agent-models.md)
  - [Configuring triage thresholds and what one work item may spend](../guides/configuration/triage-thresholds.md)
  - [Carrying out a triage decision: re-runs, repairs, and re-armed merges](../guides/configuration/triage-decisions.md)
- [Configuring publishing, branches, and promotion](../guides/configuration/publishing.md)
- [Losing a race for the target branch](../guides/configuration/target-branch-races.md)
- [Integrating through a merge queue](../guides/configuration/merge-queue-integration.md)
- [Configuring artifact homes, identity, and ownership](../guides/configuration/artifacts.md), and the guide split from it:
  - [Protected paths in a developer's change, and proposing a change to a document you do not own](../guides/configuration/protected-paths-and-proposals.md)
- [Configuring admission, attribution, and staleness](../guides/configuration/goals.md)

The main defaults, held in code:

| Setting | Default |
| --- | --- |
| Longest wait on a provider usage limit | 6 hours |
| Time between usage limit probes | 30 minutes |
| Pause after an overloaded server | 90 seconds |
| One check, and the whole check stage | 30 minutes each |
| One landing check | 2 hours |
| Queue reading interval | 1 minute |
| Forge check interval | 5 minutes |
| Main branch check interval | 4 hours |
| Wait for the forge's checks on the main branch's head, from its commit time | 2 hours |
| Wait before restarting onto a new build | 15 minutes |
| Build cache size | 40 GiB |
| Free disk space below which low disk space is warned of | 40 GiB |
| Free disk space below which new work is held | 20 GiB |
| Merge queue batch | 4 code changes |
| Merge queue step overdue after | 2 hours |
| Factory stalled after | 2 hours |
| Developers with nothing to start before the review of unmet goals starts | 30 minutes |
| Runs blocking in a row before intake is held | 3 |
| Brake waits for the development manager | 30 minutes, then probes; raised to the Lead Product Manager after 4 rounds |
| Pull requests waiting for a person before new work stops | 5 |
| Share of a provider's usage limit spent before the dashboard shows low capacity | 90 percent |
| Documents landing at once | 2 |
| Stuck publication | 2 hours |
| Review rounds before triage may not repair again | 4 |
| Landings before a conversation's picture is read again | 20 |

## Where its code is

All of it is in `internal/config`. The main configuration file holds the configuration type and its sections for the product, execution, triage, exchange, conversation, research, outside files, approvals, agents, and personas, the defaults above, and the checks run on load.

The other source files in the folder each handle one section or one setting: accounts, operators, MCP servers and tools, scheduled queries, documents, the Slack review threads, services, recurring tasks, failover to another model, handing coding to smaller sessions, time limits, program manager lanes, checks that may only run a few at once, developer models, starting on the cheaper model, reviewer models, the conflict model, the disk space levels, merge queue checks, checks on the forge, the batch pull request, slot routing, effort, model versions, install steps, environments, how a landed change is told to be live (`release.go`), failing test names, path checks, team mode, finding and creating a configuration, its schema, and refusing role writes to settings that belong to the operator. `rolewrite.go` sets one key the development manager owns in the file's content in memory, refusing a value that moved since she saw it and content that no longer loads; it writes nothing to disk, and only tests call it. The shipped bundle is in the folder beside them. None of these was read for this description.

## How to test it

Every source file in the folder has its tests beside it, and `go test ./internal/config/...` runs them all. A change to a default, a bound, or a refusal should come with a test that loads a configuration showing it.

## Known traps

- A new setting that is written out while it holds its default changes every project's configuration revision. Leave it out of the serialized form while it is at its default, as the newer sections do.
- Before adding a setting, decide which of the three meanings zero has for it, and check for it in the same way as the settings beside it. Reading zero as the default is right only for a configuration built in code without the loader's defaults.
- The wait on a usage limit inside one process is counted across every probe that process has slept, not probe by probe.
- Research sources and outside file hosts replace an inherited list whole; they never add to it.
- Releases set to automatic have the maintenance pass cut the release and push the tag under the harness's own identity.
- Some comments in the main file use words the project has retired from anything a person reads. Describe what the code does in plain words rather than copying comment text into a document.
