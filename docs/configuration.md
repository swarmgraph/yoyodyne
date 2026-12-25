# Yoyodyne configuration

A project's settings live in `.yoyodyne/config.yaml`. Each group of settings is
described in its own guide under `docs/guides/configuration`, and this page lists
them. [The configuration part description](parts/configuration.md) says how the
code that loads and checks the file works.

## The guides

- [Writing a project configuration](guides/configuration/setup.md): what
  `yoyo init` writes, the file's layout, how layers combine, and inheriting
  from the built-in bundle.
- [Where the configuration and the harness's state are kept](guides/configuration/finding-the-configuration.md):
  where the harness looks for the file, keeping it outside the repository, and
  where the harness keeps its state.
- [Role definitions and program manager instances in a project configuration](guides/configuration/configuration-roles.md):
  role definitions a person activates, an agent block's `tools` key, which
  narrows the tools one agent holds below its role's or definition's, and
  lowers their limits, and never widens either, and running program manager
  instances.
- [Configuring the services the product starts](guides/configuration/configuration-services.md):
  which parts of the product the `services` section starts.
- [Configuring the agents, operators, personas, and reporting](guides/configuration/agents.md):
  provider accounts, the people the project recognizes, reporting to Slack,
  recurring tasks, and personas.
- [Configuring the agents' conversations, and what they may read and call](guides/configuration/conversations-and-reach.md):
  questions between roles, side threads, turn time limits, research sources,
  outside files, MCP servers, message intake, and reading the repository.
- [Running on several Claude accounts: quick start](guides/configuration/several-claude-accounts.md):
  setting up a second account for the pool.
- [Using MCP servers](guides/configuration/mcp-servers.md): declaring a server,
  choosing the tools each agent may ask for, and signing a server in.
- [Configuring the checks a change has to pass](guides/configuration/runs.md):
  which checks a run executes, how long they may take, and a check that could
  not run.
- [Scheduling ready work](guides/configuration/scheduling.md): how many runs
  start at once, developer slots that prefer a label, and when a setting takes
  effect.
- [The models a run is given](guides/configuration/run-models.md): developer
  slot endpoints, and the developer's, the reviewer's and the conflict model.
- [Watching and waiting](guides/configuration/watching-and-waiting.md):
  watching the queue, and pull requests waiting for a person or the team's
  branch.
- [The environment a check runs in, the dependencies it needs, and the environments a work item asks for](guides/configuration/check-environment.md):
  what a check may see and leave behind, installing dependencies, and the
  environments a work item's criteria need.
- [Where the whole suite runs](guides/configuration/where-checks-run.md):
  the merge candidate, heavy checks, the checks run on main, and checks on CI.
- [Configuring provider waits](guides/configuration/recovery.md): waiting on
  provider usage limits, overloaded servers, and outages.
- [Configuring each agent's model version, effort, sub-agents, and what its provider session is given](guides/configuration/agent-models.md):
  the model and effort each agent runs on, moving to another model, and
  developer sub-agents.
- [Configuring triage thresholds and what one work item may spend](guides/configuration/triage-thresholds.md):
  when stuck work is put to the development manager, and how much one item may
  spend.
- [Carrying out a triage decision: re-runs, repairs, and re-armed merges](guides/configuration/triage-decisions.md):
  what happens when the development manager decides on stopped work.
- [Configuring publishing, branches, and promotion](guides/configuration/publishing.md):
  pull requests, the target branch, several machines on one repository, and
  the delivery workflow definition a run follows.
- [Losing a race for the target branch](guides/configuration/target-branch-races.md):
  what happens when two promotions race for the same target.
- [Integrating through a merge queue](guides/configuration/merge-queue-integration.md):
  landing approved changes one at a time through the queue.
- [Configuring artifact homes, identity, and ownership](guides/configuration/artifacts.md):
  where the product's documents live, what identifies one, how an approval is
  recorded, and who may change them.
- [Protected paths in a developer's change, and proposing a change to a document you do not own](guides/configuration/protected-paths-and-proposals.md):
  the paths a run may not touch, granting one, and how a role proposes a change
  to a document it does not own.
- [Configuring admission, attribution, and staleness](guides/configuration/goals.md):
  what reaches the work queue, goals and the work attributed to them, and
  architectural invariants.

## Where the sections of this page went

This page once held every setting itself. Each heading below names a section
that moved, links to the guide that holds it now, and stays here because a
generated configuration, a design, the code, or the work tracker still links to
it.

### [Writing a project configuration](guides/configuration/setup.md)

### [Discovery](guides/configuration/finding-the-configuration.md#discovery)

### [When the repository ignores the configuration](guides/configuration/setup.md#when-the-repository-ignores-the-configuration)

### [Where the tracker syncs](guides/configuration/setup.md#where-the-tracker-syncs)

### [Keeping the configuration outside the repository](guides/configuration/finding-the-configuration.md#keeping-the-configuration-outside-the-repository)

### [Precedence](guides/configuration/setup.md#precedence)

### [Merge and removal semantics](guides/configuration/setup.md#merge-and-removal-semantics)

### [What fails closed](guides/configuration/setup.md#what-fails-closed)

### [Services](guides/configuration/configuration-services.md#services)

### [Extending a built-in bundle](guides/configuration/setup.md#extending-a-built-in-bundle)

### [Converting an inheriting configuration to an explicit one](guides/configuration/setup.md#converting-an-inheriting-configuration-to-an-explicit-one)

### [Provider accounts](guides/configuration/agents.md#provider-accounts)

### [Recurring tasks](guides/configuration/recurring-tasks.md)

### [A program manager instance's passes](guides/configuration/program-manager-passes.md)

### [Checks](guides/configuration/runs.md#checks)

### [What `init` proposes for `checks`](guides/configuration/runs.md#what-init-proposes-for-checks)

### [How long a check may take](guides/configuration/runs.md#how-long-a-check-may-take)

### [Scheduling ready work](guides/configuration/scheduling.md#scheduling-ready-work)

### [A developer slot that prefers a label](guides/configuration/scheduling.md#a-developer-slot-that-prefers-a-label)

### [Running a work item against the workflow definition](guides/configuration/publishing.md#running-a-work-item-against-the-workflow-definition)

### [The definition is the project's to own](guides/configuration/publishing.md#the-definition-is-the-projects-to-own)

### [Publishing through pull requests](guides/configuration/publishing.md#publishing-through-pull-requests)

### [Product specifications](guides/configuration/artifacts.md#product-specifications)

### [What the Lead Product Manager sees besides them, and what it does not](guides/configuration/artifacts.md#what-the-lead-product-manager-sees-besides-them-and-what-it-does-not)

### [What reaches the queue](guides/configuration/goals.md#what-reaches-the-queue)
