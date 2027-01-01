---
id: setup
kind: guide
title: Writing a project configuration
covers:
    - internal/config
    - internal/cli
    - internal/home
    - internal/supervise
    - internal/dashboard
checked_at: 2e16ff8ffcbccc392fbbcde6031bc04d520c6360
built: built
parent: configuration
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-07T12:00:00Z
    reason: Moved from docs/configuration/setup.md into the guides folder (configuration move, the setup guide, yoyodyne-fxc0.10). The text is moved, with an opening paragraph added, links corrected for the new folder, and each use of a retired word reworded in plain words; the sections it duplicated in docs/configuration.md are deleted there.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T02:57:02.862503Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5549, for document-5549.1 under the automatic approval policy
---
# Writing a project configuration

Part of: overview > configuration

This guide is for an operator giving a project its own configuration, or
changing the one it already has, in `.yoyodyne/config.yaml`. It says what
`yoyo init` writes, how the file is laid out, how the layers of a
configuration combine and what a project may inherit, and how to read back
what a project actually runs under.

Three guides split from this one hold the rest of what it used to say:

- [Role definitions and program manager instances in a project
  configuration](configuration-roles.md): adding a role of your own, and
  configuring an instance of the program manager role.
- [Where the configuration and the harness's state are
  kept](finding-the-configuration.md): where the harness looks for a
  configuration, keeping it outside the repository, and the state directory.
- [Configuring the services the product starts](configuration-services.md):
  the `services` section, when the factory is said to have stalled, and the
  dashboard's entry.

[The configuration index](../../configuration.md) lists the other configuration
guides.

**A Yoyodyne project owns its configuration outright.** `yoyo init` writes a
complete `.yoyodyne/config.yaml` — every agent, backend, model selector,
provider account, instance count, and persona reference stated in the file — and copies the
personas themselves into `.yoyodyne/personas/`. Nothing is inherited at load
time, so what the file says is what runs, and an edit to it is an edit to the
harness's behavior with nothing in between.

The executable still contains a versioned, read-only bundle of agent definitions
and personas. It is the **template `init` generates from**, not a layer
underneath your project. A project therefore never needs access to the Yoyodyne
source checkout, and nobody reading its configuration has to be told where a
value came from.

**What owning your defaults costs.** A later Yoyodyne that improves a persona or
corrects a model selector does not change a project that already has its own
copy — nothing is inherited, so nothing arrives. It does say so, and moving a
value stays yours. That report, and inheritance for projects wanting the other
half of the trade, are both under
[Extending a built-in bundle](#extending-a-built-in-bundle).

## Creating a project configuration

```sh
yoyo init                              # configure the current directory
yoyo init --directory path/to/project  # configure another one
yoyo init --product example            # name the product explicitly
yoyo init --tracker-remote <url>       # sync the tracker somewhere else
yoyo init --tracker-local              # keep the tracker on this machine
yoyo init --force                      # overwrite what is already there
```

`yoyo setup` is the same thing asked rather than typed: it runs `init` for you as
one step of a walk from a binary on PATH to an installation `yoyo doctor` calls
healthy, and it will not touch a configuration that is already there — one that
does not load is handed back with the command to edit it rather than
regenerated. Everything below is what it writes on your behalf.

`init` writes what [Layout](#layout) lists, then loads what it wrote and fails if
the result is not usable. Without `--product`, the product is named after the
directory being configured; a directory name that is not a valid identifier is
refused rather than mangled, and `--product` names one instead. Nothing is overwritten without
`--force`, and a refusal happens before any file is written, so a project is
never left half-configured.

The one thing `init` derives from the project rather than from the template is
`checks`, which it proposes by reading what the repository already declares about
its toolchain. See [What `init` proposes for `checks`](runs.md#what-init-proposes-for-checks)
for what it reads and what it does with an answer it cannot settle. A run with
nothing to verify has no check a change must pass before it lands, so `yoyo run` refuses one
whatever `init` found; read what it proposed before running work.

The other is `document_checks`, which `init` writes as `yoyo artifact check`
where the project names none, so a landing of one governed document is held to
the documents' rules and the document tree's whatever language the project is
in ([the document checks](runs.md#the-document-checks)). It is never added to
`checks`: a developer's change may not touch a governed document, so a check
failing over one would stop runs that cannot mend it.

Beside the index at the door of each document folder, `init` writes a starting
overview at `docs/overview.md`, the top of the document tree every document is
placed under. It is a short page titled with the product's id, saying the brief
and goals are not written yet and linking to the product folder's index. Its
header records it as created at setup and approved by you, since running setup
is your own act; it names no parent and covers no code. The architect replaces
it with the first real overview once the brief and goals are approved, and that
first version waits for your approval. An overview already there is left as it
is, `--force` included. A configuration kept outside the repository with no
companion intent repository writes nothing into the repository, so no overview
either; `yoyo doctor` reports it missing, and the architect's first document
creates it. A companion intent repository `init` creates gets the starting
overview there.

`init --json` reports it. `checks` is the list that was written; `detected`
carries every proposal with the artifact it came from, in the three lists the
generated file keeps apart — `checks` written, `candidates` found and not
settled, `alternatives` read and deliberately left out.

### When the repository ignores the configuration

`init`, `yoyo setup`, and `yoyo config validate` each ask Git whether the
configuration they just wrote or just read is matched by an ignore rule, and say
so when it is. Nothing fails: the files are there and valid, the exit code is
what it would have been, and the warning goes to standard error — or, in
`setup`, into the account of the step that wrote the configuration.

`yoyo doctor` asks the same question every time it runs, as the
`configuration-ignored` finding. A rule in the repository's own `.gitignore` is
a warning, and its remedy adds the configuration directory with
`git add --force` and commits it; once committed, the rule no longer applies to
it. A rule local to the checkout is reported without a warning, for the reason
below.

It is worth saying because nothing else announces it. A project whose
`.yoyodyne` is ignored is configured on the machine that ran `init` and nowhere
else — this checkout keeps reading the configuration off disk while every clone,
every collaborator, and every dev worktree, which check out tracked files only,
get a project with no configuration at all. The warning names the rule in Git's
own `<file>:<line>:<pattern>` form, so the line is findable rather than
searchable for.

A configuration that is already tracked is not ignored however loudly a
`.gitignore` names it — Git applies ignore rules to untracked paths only — so a
project that committed its configuration and later added the rule is left alone.
A rule that is local to the checkout, in `.git/info/exclude` or a
`core.excludesFile`, is reported differently: that is the supported way to keep
tool config out of a repository that is not yours to commit it to, so it is
acknowledged rather than argued with, and what the warning names is
[`init --external`](finding-the-configuration.md#keeping-the-configuration-outside-the-repository) for
keeping the configuration outside the repository. Nothing is said where Git
could not be asked — a project that is not a repository, a configuration kept
outside the one it describes, a Git that would not run. An external
configuration is not asked about at all: it is outside the repository by
construction, and there is nothing there for an ignore rule to reach.

`init --json` and `config validate --json` both report it under `ignored`, with
the `path` that was asked about, the `rule` Git answered with, and the `source`
file that rule lives in.

### Where the tracker syncs

`init` also points the tracker at a remote, because a tracker that syncs
nowhere is one backlog per machine, drifting apart with nothing to say so. The
default is the project's own Git remote: Beads moves its data over an ordinary
Git remote under refs of Dolt's own, so the tracker rides beside the code it
tracks — one repository, one permission model, and nothing to stand up.

- It reads the Git remote `origin` and configures the tracker remote of the
  same name to sync there, printing what it configured.
- A tracker that already has an `origin` remote is left exactly as it is, even
  when it points somewhere other than this project's Git remote: that is a
  decision `init` must not undo. A tracker whose remotes are all named
  something else is untouched too, and gets an `origin` beside them.
- `--tracker-remote <url>` names the remote instead, and replaces whatever
  `origin` currently holds — which is what a tracker kept in a repository of its
  own needs. Beads accepts any Git URL.
- `--tracker-local` keeps the tracker on this machine, with or without
  `--external`: `init` configures no sync remote and says so. A remote the
  tracker already holds is reported rather than removed, because somebody chose
  it; `bd dolt remote remove <name>` removes it. `--tracker-local` and
  `--tracker-remote` ask for opposite things, so `init` refuses the two together
  before writing anything.
- `init --external` never points the tracker at the project's own Git remote,
  because a configuration kept outside the repository is for a repository you
  cannot or should not publish into. With no `--tracker-remote` it configures
  nothing and names `--tracker-remote` as the way to share the tracker; a
  `--tracker-remote` URL that is one of the project's own Git remotes is
  declined; any other URL is applied. A tracker that already syncs through the
  project's own remote — `bd init` can set that up by itself when the project
  has an `origin` — is reported on standard error with the
  `bd dolt remote remove` command that keeps it on this machine, and
  `yoyo doctor` keeps reporting it as its `tracker-remote` warning until it is
  removed.
- A project with no Git remote, or one whose `bd` is not initialized yet, is
  told what to run rather than failing: the configuration is written and valid
  either way, so `init` still exits 0 and `init --json` reports the outcome
  under `tracker` — `configured`, `unchanged`, `skipped`, `local`, or
  `failed`. `tracker.local` is true wherever a tracker kept on this machine was
  asked for, by `--tracker-local` or by `--external`, and
  `tracker.project_remote` is true where the remote reported is one of the
  project's own Git remotes.

A synced tracker is one operator's backlog surviving their machine, and not yet a
team sharing one: two people each running their own harness against one
repository is
[not supported](../team-mode/team-mode-scope.md#what-v1-supports-meanwhile), because the
coordination around the backlog — claims, reports, directives, and the
[triage budgets](triage-thresholds.md#triage-thresholds) — stays on the machine that made it.

Two consequences of the tracker riding your repository are worth knowing before
you adopt the default. Its history counts against the repository's size like any
other history, and grows with the backlog rather than with the code. And a push
writes `refs/dolt/data` and a `__dolt_remote_info__` branch: GitHub carries both
without complaint, but a forge that restricts which refs it accepts, or a team
that reads the branch list closely, is worth checking before you rely on it —
that is the case `--tracker-remote` and a tracker repository of its own exist
for.

## Layout

A project keeps its configuration in a `.yoyodyne` directory at its root:

```text
.yoyodyne/
  config.yaml          # the project configuration
  config.lock          # the template's values; absent in older projects
  personas/            # one Markdown file per role's persona
    product-manager.md
    architect.md
    development-manager.md
    developer.md
    reviewer.md
    program-manager.md # copied for a program manager you configure later
  roles/               # optional, protected role definitions; inert until an agent names one
    specialist.yaml
```

Everything under `.yoyodyne/` is machine-independent and belongs in version
control. Run state, provider event streams, locks, worktrees, and the reports
agents file while their work carries on live outside the repository in the
machine home, `~/.yoyodyne` by default, so nothing there depends on where the
project is checked out. Where that directory is can be set for the machine and never in
this file; see [`state_root`](finding-the-configuration.md#where-the-harness-keeps-its-state-state_root).

The machine home holds one directory per project, named by its `product.id`,
and at the top only what no single project owns:

```text
~/.yoyodyne/
  machine.yaml           # this machine's settings: state_root, and nothing else
  accounts/              # provider accounts, which serve every project
  operator-hold.json     # the operator's pause, one for the whole machine
  machine-identity.json  # this machine's identity, made once and never made again while it is there
  projects/<product id>/
    repository.json      # the binding: which repository this id is
    config.yaml          # the configuration, where the repository does not carry it
    personas/            # its personas, beside it
    state/               # runs, conversations, spend, the docket, memory, reports
    worktrees/           # the developer worktrees of the bound repository
    intent/              # the companion intent repository, where the project keeps one
```

`config.yaml` and `personas/` are there only for a project whose configuration
is [kept outside its repository](finding-the-configuration.md#keeping-the-configuration-outside-the-repository),
and `intent/` only for one that [keeps its intent there
too](finding-the-configuration.md#keeping-the-intent-outside-the-repository-too);
a committed `.yoyodyne/` is read where it is. `repository.json` is the
[binding](finding-the-configuration.md#a-product-id-names-one-repository-on-the-machine). A home the earlier
builds laid out keeps each product's records under `products/<product id>/` and
its worktrees under `worktrees/<product id>/` instead, and is read that way
until [`yoyo home migrate`](../setting-up.md#moving-into-the-machine-home) moves
it; the harness never moves it on its own. Nothing of the harness's is kept
anywhere else on the machine once that has run: the configurations home earlier
builds kept at `~/.config/yoyodyne` is read only for a `machine.yaml` still left
there, and the migration moves that and every external configuration out of it.

`machine-identity.json` names this machine in the factory identity the harness
puts in every pull request description it opens and, with team mode on, in every
claim it takes: the product id, this machine's identity, and the forge account
it acts as. A claim taken while the forge will not say which account that is
names the product and this machine's identity and says the account was not
read, rather than leaving the item unclaimed. The identity is made the first time it is
needed and moves with the home, so a home is one factory for as long as it
exists; a second home on the same machine, such as one `YOYODYNE_STATE_HOME`
names, is a second factory. Deleting the file makes this machine read as a new
factory to everyone working the same repository.

Committing it is the default rather than a requirement, and a contributor to a
repository they do not own has two supported ways not to, both under
[Keeping the configuration outside the repository](finding-the-configuration.md#keeping-the-configuration-outside-the-repository):
a `.yoyodyne` listed in `.git/info/exclude`, and a configuration kept
outside the repository entirely, which
[`yoyo init --external`](finding-the-configuration.md#keeping-the-configuration-outside-the-repository)
writes and discovery finds without anything being passed to it.

What `init` writes looks like this, with the explanatory comments trimmed:

```yaml
version: 1

product:
  id: example
  repository: .
  specifications: docs/product
  invariants: docs/decisions/invariants
  designs: docs/designs
  decisions: docs/decisions

execution:
  max_concurrent_developers: 1
  repair_attempts_before_replan: 2
  document_landings: 2
  integration_retries_before_reconciliation: 2
  transient_relaunches_before_blocking: 2
  worktree_root: auto
  remote: origin
  usage_limit_max_pause: 6h
  usage_limit_in_process_pause: 6h
  usage_limit_unknown_reset_pause: 30m
  server_overload_pause: 90s
  check_timeout: 30m
  check_stage_timeout: 30m
  landing_check_timeout: 2h

triage:
  stuck_merge_age: 2h
  review_rounds_cap: 4

approvals:
  brief: human
  goals: human
  designs: automatic
  work_items: human
  integration: human
  publishing: human
  releases: human   # who cuts a decided release; see docs/guides/configuration/publishing.md

services:           # the parts of the product, each on or off; see Services
  slack:
    enabled: false
  dashboard:
    enabled: false
    port: 8765
    bind: 127.0.0.1
    allowed_hosts: []
    token: generated
    hide_summary: false
    editor: vscode
    # serve: own
  scheduler:
    enabled: true
  maintenance:
    enabled: true
    every: 10m
    tracker_cleanup:
      every: 24h
      grown_megabytes: 128
      max_hold: 15s
    tracker_limits:
      store_megabytes: 1024
      listing_seconds: 10

checks: []          # yours to write; a run with none is refused
landing_checks: []  # what runs whole, once per landing; see "Where the whole suite runs"
path_checks: []     # checks a change runs only when it touches what they vouch for
install: []         # what installs the project's dependencies; see guides/configuration/check-environment.md
environments: []    # what a run needs to judge an item's criteria; see guides/configuration/check-environment.md
document_checks: [yoyo artifact check] # what a confirmed document's landing runs; see "The document checks"
main_checks: []     # what runs whole on the branch's head every four hours; see "The checks run on main"
main_forge_checks: [] # the forge's checks whose result for the branch's head is read instead; same section
merge_queue_checks: [] # which of the checks above the merge queue runs; see "The checks the merge queue runs"
merge_queue_race_check: "" # the check the queue adds, narrowed, for a change with no passing result of it
intent:
  repository: ""    # a companion intent repository, if the documents live outside the project's own
  checks: []        # what a landing into that repository runs; see "The companion intent repository's checks"

accounts:
  default: {}       # the provider account the agents below run under

agents:
  product-manager:
    role: product-manager
    backend: claude-code
    model: opus
    effort: medium
    account: default
    instances: 1
    persona:
      version: v1
      path: personas/product-manager.md
  # ... architect, development-manager, developer, and reviewer, the same shape
```

Five agents — Lead Product Manager, architect, development manager, developer, and
reviewer — each with a role, a backend, a model selector, the
[effort level](agent-models.md#an-agents-effort-level) that model is asked to think at, the [provider
account](agents.md#provider-accounts) it runs under, an instance count, and a persona file
that is in the repository beside the configuration. Change one by
editing it. Remove one by deleting its block. Nothing has to be expressed as a
deviation from something invisible.

`yoyo agent list` reports them as they actually stand, with the durable
conversation each one has, and `yoyo agent chat <name>` addresses one. The
conversation belongs to the agent rather than to the role, so configuring two
agents for one role gives you two conversations with two provider sessions —
naming one of them reaches that one. What a role may do in that conversation is
**not** configurable and is not what the persona says: the harness holds one contract and one authority table per role,
sends the contract ahead of the persona on every turn, and refuses anything
outside the table. A persona specializes how a role works; it cannot widen what
the role is allowed to do. `yoyo config show` reports each agent's
`capabilities` — everything the harness may do on that agent's behalf, named in
the vocabulary the authority is stated in rather than left to be inferred from
the role's name. It is reported and never written: the set is read off the role
in the harness's own registry — or, for an agent filling a role definition, it
is that definition's tool set: the shipped role's, plus the definition's
additions, minus its removals — there is no `capabilities` key to put in a
configuration, and a file that writes one is refused like any other key that
does not exist. The set of shipped role names is fixed for the same reason —
the capabilities and harness tools each role holds are derived
from the name — so `role` is one of the six: `product-manager`,
`architect`, `development-manager`, `developer`, `reviewer`, or
`program-manager`, or the name of an activated
[protected role definition](configuration-roles.md#protected-role-definitions), which extends one of
them. Anything else is
[refused when the configuration loads](#what-fails-closed).
The sixth is the [program manager](../../designs/program-manager.md): an agent filling
it watches one outcome across the others and may change work only inside its own
lane. `yoyo init` configures none — an instance is a lane and a remit somebody
chose, written in three keys only that role's agents carry
([a program manager instance](configuration-roles.md#a-program-manager-instance)) — and every tracker
write the role holds is confined to that lane, read off each item as the action
runs ([a program manager's lane](../conversation/program-managers.md#a-program-managers-lane)). It
may also record [a request that a part be restarted](../starting-and-stopping.md),
which the supervisor's [maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass)
answers at its next pass.
[Talking to the other agents](../conversation/the-other-agents.md#talking-to-the-other-agents) states
the table itself.

**Tools are derived from the agent's capabilities.** A tool is a registered
harness action requested through a typed reply block, with its own parameters,
bounds, scope and audit events. An agent holds the tools its shipped role is
granted, or, for an agent filling a
[role definition](configuration-roles.md#protected-role-definitions), the tools that definition's set
holds. The generated tools section follows the role's fixed authority prose and
precedes its persona and remit. `yoyo config show` reports each agent's tool
identifiers alongside its effective configuration (`tools` in the JSON report,
comments in the YAML display). This is a report, not a new configuration key:
there is no agent `tools:` narrowing key, a definition narrows only through its
own file and a person's activation of it, and a persona or remit cannot grant
anything.

The development manager's and the program manager's `log.read` grant reads this product's pass records, watch
transitions and scheduler output, docket, named run records, usage-limit log,
provider-outage record, and record of the operator's hand steps and messages
under the state root. Reads require a cursor or a time
window and a byte cap, return redacted untrusted evidence, and are audited on the
conversation before evidence is delivered. Tokens, memory, other agents'
conversation records and arbitrary filesystem paths are refused.
[The conversation guide](../conversation/program-managers.md#tools-and-the-program-managers-log-reads)
states the request format and bounds. The supervisor's scheduler output is
`<state root>/projects/<product id>/state/scheduler.log`, alongside the watch's
durable transitions; it is read by naming the watch's output rather than a path.

`backend` is `claude-code` or `codex` unless your project declares one of its
own. Both built-ins serve all six roles. Codex uses worktree-write access for
developers and native read-only inspection for reviewers and management roles,
with tool network access, escalation, and external integrations disabled. Claude
Code gives a reviewer reads of the worktree under review — its file read, file
search, and text search tools, and a shell that runs only read-only Git commands
inside Claude Code's sandbox, with the worktree refused for writing and no
network — and gives the management roles no tools at all, with attachments off
so a file their prompt names with an `@` is not read either. The one exception
is the architect's conversation, which on Claude Code is given the reviewer's
reads of its own clean checkout of the target branch
([the architect's clean checkout](../conversation/the-other-agents.md#the-architects-clean-checkout));
no configuration gives them to any other role.
[What a provider session is held to](../providers/what-a-provider-session-is-held-to.md#capability-validation) describes the boundary
and its limits. For a CLI outside PATH, including a desktop-bundled Codex, set
`providers.codex.binary` or `providers.claude-code.binary` to its absolute path;
[executable setup and precedence](../providers/provider-plugins.md#executable-setup-and-precedence)
applies to terminal chats, scheduled execution and fallback alike.
A project running a fork, a proxy, or
a variant of a provider yoyo already speaks can describe it under a top-level `providers:` key and name it here: which
compiled adapter launches it, which executable that adapter runs, which roles it
serves, which kinds of tool access it can hold them to, and how to read what it says
about rate limits, retries, and reset times. A declared provider describes and
decides nothing: whether to wait, how long, and against which budget stay the
harness's, because those are what the
[`execution.usage_limit_*` settings](recovery.md#waiting-out-a-provider-that-refuses)
mean. [Provider plugins](../providers/provider-plugins.md) is the format and its limits — in
particular that a provider speaking a protocol no compiled adapter speaks needs
an adapter rather than a declaration.

## Precedence

A configuration `init` wrote has one layer: itself. Every configured value comes
from the project file, and nothing is inherited from a bundle. Two values are
still reported as computed rather than written. `product.repository_id` has the
origin `derived:product.id`, because the generated file states the product id
and lets the repository id follow from it, and
`triage.repair_grant_attempts` has the origin
`derived:execution.repair_attempts_before_replan` for the same reason: the
generated file states the repair budget and lets the grant follow it, so raising
one raises the other. Both are values derived from something in the same file,
not something arriving from outside it.

The rest of this section describes what happens when a project uses `extends`,
and what the harness still fills in when a file leaves something out.

Up to three layers produce the effective configuration, later ones winning:

1. **Harness defaults.** Values the harness fills in when nothing else supplies
   them: `product.specifications` (`docs/product`), `product.invariants`
   (`docs/decisions/invariants`), `product.designs` (`docs/designs`),
   `product.decisions` (`docs/decisions`), `execution.max_concurrent_developers` (1),
   `execution.repair_attempts_before_replan` (2),
   `execution.integration_retries_before_reconciliation` (2),
   `execution.transient_relaunches_before_blocking` (2),
   `execution.worktree_root`
   (`auto`), `execution.remote` (`origin`),
   `execution.usage_limit_max_pause` and
   `execution.usage_limit_in_process_pause` (`6h` each),
   `execution.usage_limit_unknown_reset_pause` (`30m`),
   `execution.server_overload_pause` (`90s`),
   `execution.check_timeout` (`30m`),
   `execution.check_stage_timeout` (`30m`),
   `execution.landing_check_timeout` (`2h`),
   `execution.redeploy_drain_limit` (`15m`),
   `execution.build_cache_limit_gib` (40),
   `execution.temp_leftover_age_hours` (24),
   `execution.factory_stall_after` (`2h`),
   `execution.could_not_run_before_status` (3),
   `execution.usage_window_degraded_percent` (90),
   `triage.stuck_merge_age` (`2h`),
   `triage.review_rounds_cap` (4),
   `approvals.publishing` (`human`), `approvals.work_items` (`human`),
   `approvals.releases` (`human`), an
   agent's `instances` (1), and every value under [`services`](configuration-services.md#services):
   `services.slack.enabled` (`false`), `services.dashboard.enabled` (`false`),
   `services.dashboard.port` (8765), `services.dashboard.bind` (`127.0.0.1`),
   `services.dashboard.allowed_hosts` (empty), `services.dashboard.token`
   (`generated`), `services.scheduler.enabled` (`true`),
   `services.maintenance.enabled` (`true`), `services.maintenance.every`
   (`10m`), `services.maintenance.tracker_cleanup.every` (`24h`),
   `services.maintenance.tracker_cleanup.grown_megabytes` (128),
   `services.maintenance.tracker_cleanup.max_hold` (`15s`),
   `services.maintenance.tracker_limits.store_megabytes` (1024), and
   `services.maintenance.tracker_limits.listing_seconds` (10).
   `services.dashboard.serve` is the one value under `services` it leaves out,
   on purpose: unstated, it follows whether the director runs the one dashboard
   on this machine ([`serve`](configuration-services.md#services)).
   `triage.repair_grant_attempts` is filled in too, but as a derivation rather
   than a fixed default: it takes the size of the effective
   `execution.repair_attempts_before_replan`, read after every layer has been
   applied, and is floored at 1 for a project that repairs nothing routinely.
   `approvals.publishing`, `approvals.work_items`, and `approvals.releases` are
   the only approvals with a harness default, because they are the ones added
   after configurations existed, and a file that mentions none of them loads
   rather than failing over a key that did not exist when it was written. The
   bundle states all three at the same value the default holds, so extending it
   inherits none of them and upgrading the executable moves none of them. All
   three are opt-ins, and an opt-in that arrived by inheritance would not be one.
   `releases: human` is exactly what a file written before it got: a person cuts
   every release.

   **`work_items` is the one of the three that changes an existing project's
   behavior**, and it is worth being plain about rather than leaving to be
   discovered. `publishing: human` is exactly what a file written before it got:
   the harness publishes nothing. `work_items: human` is not, because before this
   key existed the Lead Product Manager could admit work to the backlog **directly**,
   through its `create` action, and you were told afterwards rather than asked.
   That direct admission is now refused at `human`, so a project that upgrades
   and leaves the key alone has a Lead Product Manager that proposes work instead of
   admitting it. Nothing is lost when it does — the proposal is put to you and
   approving it creates the item — and the trade is deliberate: a `human` setting
   that left this door open would be an approval the Lead Product Manager could walk around
   by choosing the other one. An operator who wants the old behavior back sets
   `work_items: automatic`, which admits directly again against goals they have
   approved. See [what reaches the queue](goals.md#what-reaches-the-queue).
2. **The built-in bundle**, named by `extends`, and present only if a project
   asks for it. Today the only bundle is `builtin:v1`. It supplies `execution`,
   `approvals`, and the five default agents. It deliberately supplies no
   `product`, no `checks`, and no `landing_checks`, because those describe the
   project rather than the harness.
3. **The project configuration**, which overlays whatever it names.

A configuration with no `extends` key — which is what `yoyo init` writes — is a
complete standalone file: it inherits nothing but the harness defaults, and must
declare everything it needs.

`version` is the one field a project never inherits. It must be declared even
when `extends` names a bundle that declares its own, because a version taken
from the bundle would let a file written against a different schema load as
whatever the bundle happened to say — which is what the version exists to
prevent.

## Merge and removal semantics

These describe how a project that uses `extends` combines with the bundle
beneath it. A configuration `init` wrote has no layer beneath it, so it is read
as written: an agent is present because it is in the file, and absent because it
is not.

- A field a layer does not mention is **inherited** from the layer beneath it.
- A field a layer does mention **replaces** the inherited value. This includes an
  explicit zero, such as `repair_attempts_before_replan: 0`.
- `checks` is replaced as a whole list rather than concatenated. A change has to
  pass the checks before it lands, and a silently merged list is not the set of
  checks either layer described.
- `agents` is merged by agent name. An override names only the fields it changes:

  ```yaml
  agents:
    developer:
      model: claude-opus-5-20260514
  ```

  The developer keeps its inherited role, backend, instance count, and persona.
- A `persona` override **replaces the inherited persona completely** and must
  supply both `version` and `path`. Half of one persona and half of another is
  guidance nobody wrote.
- An agent name the bundle does not define creates a new agent, which must then
  supply everything an agent requires: role, backend, and model selector.
- `disabled: true` removes an inherited agent:

  ```yaml
  agents:
    architect:
      disabled: true
  ```

  Removal is explicit, so an agent is never lost by being accidentally omitted.
  Validation still enforces the roles the invoked workflow executes: at least one
  developer agent always, and a reviewer agent whenever `approvals.integration`
  is `automatic`. Disabling either is a validation failure, not a way to skip
  review.

### What fails closed

These are all errors, reported before any work is claimed:

- a missing `version`, or a `version` this executable does not implement;
- an unknown key anywhere in the file, including a misspelled agent field;
- a `state_root`, at the top level or under `execution`, which is refused by
  name because it belongs in the machine's own
  [`machine.yaml`](finding-the-configuration.md#where-the-harness-keeps-its-state-state_root);
- an unknown bundle in `extends`;
- a `disabled: true` entry that also configures fields, or that names an agent no
  layer defined;
- a persona override missing `version` or `path`;
- a usage-limit pause bound that is not a duration, or that is negative — `0`
  is accepted, because "never wait" is a choice somebody can mean;
- an `execution.check_timeout`, `execution.check_stage_timeout`, or
  `execution.landing_check_timeout` that is zero or negative, since a check or
  a stage with no bound holds a worktree, a claim, and a developer seat open —
  or a landing checkout — for as long as it runs; and an empty entry in
  `checks` or `landing_checks`, which is a line the shell would run as nothing
  and report as passed;
- an `execution.redeploy_drain_limit` that is zero or negative, since a drain
  with no bound is the two-hour wait on a deploy that the bound exists to end;
- an `execution.build_cache_limit_gib` under 5 or over 1000;
- an `execution.disk_hold_free_gib` under 2 or over 500, or an
  `execution.disk_low_free_gib` over 2000 or less than 5 more than the hold
  level (40 and 20 where left out);
- an `execution.temp_leftover_age_hours` under 6, or under twice the longest
  of `execution.check_timeout`, `execution.check_stage_timeout`,
  `execution.landing_check_timeout` and every environment's `time_limit`,
  because a test binary changes nothing in the Go build folder it runs from
  for as long as the test runs; zero reads the default, raised to that bound
  where the bound is longer;
- an `execution.factory_stall_after` that is negative, which describes no
  limit anybody could mean; zero reads the two-hour default;
- an `execution.merge_queue_step_overdue_after` that is negative, which
  describes no bound anybody could mean; zero reads the two-hour default;
- an `execution.merge_queue_code_batch` that is not a whole number from 1 to 8;
- a `work_items.size` point outside its bounds, written as zero, or out of
  order ([how large a work item should be](runs.md#how-large-a-work-item-should-be));
- an `execution.could_not_run_before_status` that is negative, which describes
  no number of changes; zero reads the default of three;
- an `execution.usage_window_degraded_percent` that is negative or over 100,
  which describes no share of a window; zero reads the default of 90;
- a `triage.stuck_merge_age` that is not a duration, or that is zero or
  negative — unlike the usage-limit pauses, "no time at all" is not a choice
  anybody can mean here;
- a negative `triage.review_rounds_cap`, or a `triage.repair_grant_attempts`
  below 1 — a cap of `0` is a choice and is accepted, a grant of `0` is not;
- an `execution.remote` that is empty or is not a plain remote name, since it
  reaches a `git push` command line; and an `execution.push_remote` that is set
  and is not one, for the same reason — leaving it out is what says your run
  branches go to `execution.remote`;
- a `product.specifications` that is empty, absolute, or climbs out of the
  repository, since it decides what every role reads as the product's intent; and the same of
  `product.invariants`, `product.designs`, and `product.decisions`, since they
  decide which documents the harness treats as canonical artifacts and which
  paths a developer's change may not touch. This is the check on the text; the
  same four are checked again against the filesystem when something writes into
  them, which is where a symlink out of the repository is caught, and which is a
  refusal at the point of the write rather than at load;
- an `intent.repository` that is absolute or climbs out of the directory the
  configuration is in, or that is written in a configuration committed with the
  repository, since a [companion intent
  repository](finding-the-configuration.md#keeping-the-intent-outside-the-repository-too) exists to keep
  everything of Yoyodyne's out of it;
- a `product.shipped_documentation` entry that is empty, absolute, climbs out of
  the repository, or is not a Markdown file, since every entry is read into the
  Lead Product Manager's context as a description of what the product ships;
- a program manager's `remit` path that fails any of the [persona rules](agents.md#personas), in
  the same words; a `lane`, `remit`, or `triggers` on an agent of any other role;
  a `lane` the tracker would not carry, or one two agents name; a
  `triggers.every` under `5m`; a `triggers.full_pass_every` under `1h` or over
  `12h`; a `triggers.model` that is not a model name, or that names a kind or
  model the agent's provider cannot serve; and a `triggers.on` entry outside `landings`,
  `admissions`, and `stoppages`, or named twice; and a `recurring_tasks` entry
  named for a program manager instance, since an instance's passes are recorded
  and paced under its own name;
- a `recurring_tasks` entry whose `full_pass_every` is under `1h` or over
  `12h`, since it is the longest a role goes without a full pass while passes
  with nothing new are skipped;
- a `recurring_tasks` entry named `maintenance`, which is the name the
  supervisor's maintenance pass records its passes and paces its cadence under, or named `build-cache` or
  `build-cache-warning`, which it keeps its trims of the build cache under;
- a persona path that is absolute, traverses upward, is not Markdown, is missing,
  is empty, or resolves through a symlink to somewhere outside `.yoyodyne`;
- a `role` that is neither one of the harness's six nor the name of a
  [role definition](configuration-roles.md#protected-role-definitions), which is how a typo in an
  agents block is caught: the message names what was written and lists what could
  have been meant. Adding a shipped role is a change to the harness, not to this
  file;
- an agent whose `role` names a role definition nobody has activated, one
  amended since its latest activation, or one whose file has moved since — refused
  by every command that reads or runs agents rather than by `yoyo role`;
- a [role definition](configuration-roles.md#protected-role-definitions) with no single shipped base
  role, an unknown primitive or key, duplicate or conflicting tool lists, a
  removal the base role does not hold, or an addition of checks, review evidence,
  publication, integration, its lease, or a run operation; and a definition
  larger than 32 KiB, with more than one YAML document, or reached through a
  broken or escaping link;
- a role and backend combination the provider does not support, including a
  project-declared provider asked to serve a role it did not declare;
- a provider asked to hold tool access it did not declare, such as a developer on
  a provider that declared only `read-only`, or a reviewer on one that declared
  only `worktree-write`. Both built-ins declare both kinds of access.
  [What a provider session is held to](../providers/what-a-provider-session-is-held-to.md#capability-validation) describes how
  their adapters enforce read-only roles;
- a `providers:` entry that names no adapter or one this build ships none for,
  serves no role, holds no tool access, names a role or kind of tool access the harness does
  not have, reads nothing its provider says, or tries to replace a backend this
  build ships;
- an `execution.developer_slots` list longer than `max_concurrent_developers`,
  since a preference for a slot the capacity does not have is one nothing would
  act on; and a slot preferring a label the tracker would not carry — anything
  but one identifier-shaped word — or naming one label twice;
- an `execution.developer_models` entry naming a label the tracker would not
  carry, naming no usable model selector, or naming a label an earlier entry
  already mapped — since the first match in the mapping's order is what an item
  takes, so a second entry for one label is one nothing would ever reach;
- a `recurring_tasks` entry whose `model` is written and is not a usable model
  selector, by the rule and with the reason an agent's `model` is refused;
- an agent's `effort` that its provider does not accept — anything but `low`,
  `medium`, `high`, `xhigh`, or `max` on Claude Code, or a level absent from
  the configured Codex model's catalog — with the refusal naming accepted levels;
- any effective configuration that fails validation, even when every individual
  layer looked reasonable — for example `max_concurrent_developers` above the
  configured developer instances, or automatic integration with no checks;
- `slack.enabled` with no `slack.channel`, a channel that is not a channel id
  or name, or an entry under `slack.avatars` keyed by something that is not a
  role or `harness` or valued as something that is neither an emoji shortcode
  nor an https image URL — all checked whether or not reporting is switched on,
  so a typo is found now rather than on the day somebody turns it on;
- a `services` entry that is not one of the four the product has, a
  `services.maintenance.every` under a minute, a
  `services.dashboard.port` outside 1–65535, a `services.dashboard.bind` that
  is not an IP address, a `services.dashboard.token` that is not `generated`,
  `keychain`, or `file`, a `services.dashboard.serve` that is not `own`,
  `machine`, or `both`, an entry under `services.dashboard.allowed_hosts` that
  is empty, carries a scheme, a port, or a path, or is named twice; and two
  combinations: `services.slack` enabled while `slack.enabled` is off, since a
  sink for a project that reports nothing has nowhere to post, and a
  `services.dashboard.bind` outside loopback with a `generated` token, since a
  token printed to one terminal is unusable from the other device the bind
  exists for — all checked whether or not the service is enabled, so a typo is
  found now rather than on the day the product is started;
- an `operators` entry that binds no namespace at all, binds one that is not an
  address, a forge account, or a Slack member id, names a grant the harness does
  not have, or binds an identifier a second human already bound — and two humans
  holding `own-intent`, since intent has one owner;
- an `accounts` alias that is not an identifier, a description longer than 200
  bytes, an agent whose `account` names an alias the mapping does not declare, a
  `pool` that is neither `active` nor `reserved`, a negative
  `weekly_budget_usd`, or a mapping whose every account is reserved — a pool
  with an empty active half is one every run falls out of;
- an `accounts` entry whose `provider` is not a provider this project names, and
  an agent no configured account could authenticate — a project whose accounts
  hold one provider's logins and whose developer runs on another is a project no
  run can ever be served for.

## Extending a built-in bundle

Inheritance is a supported capability, and a project that wants it writes
`extends` instead of the agents:

```yaml
version: 1
extends: builtin:v1

product:
  id: example
  repository: .

checks:
  - go test ./...

agents:
  developer:
    model: claude-opus-5-20260514
```

That file inherits the five agents and their personas from the bundle, overlays
the one field it names, and is subject to the precedence and merge rules above.

**What it buys, and what it costs.** Upgrading the executable upgrades the
defaults and the personas the project did not override — which is exactly what
an explicit configuration gives up. What the project pins, it keeps, because a
project value always wins over the bundle. New bundle versions are added under
new names rather than by changing an existing one, so `builtin:v1` keeps meaning
what it meant when a project adopted it. Neither shape depends on where Yoyodyne
lives: both travel with the repository, and neither needs the Yoyodyne source.

Yoyodyne ships the explicit shape because its operator edits agent properties
often and wants the effect of an edit obvious. A fleet of projects that should
improve together is the case `extends` is for.
[Portable agent configuration](../../designs/portable-agent-configuration.md) is the
governed design that answers what a project owns versus inherits, how the two
shapes convert into each other, and how a bundle improvement reaches a project
that materialized its defaults; the architect ratified it. Its
baseline and report exist: `config.lock` records what the template supplied,
`yoyo config drift` sorts each value into `unchanged`, `yours`, `available`, or
`conflicting`, and `doctor` and `config validate` speak the `available` ones
unprompted on stderr, silently when none, without changing exit codes. Where the
[Slack sink](../slack/slack-channel.md#what-it-posts) is running it says
the same `available` values without anybody running a command: one message
in the channel per reading that finds something new, each improvement said once
and never repeated. It is not sent to anybody directly, because nothing in it
waits on anybody. A persona the template ships with no agent bound to it — the
program manager's — is recorded by its file, as `personas.program-manager.text`,
and it is the one value compared where the baseline has no record of it: a
baseline taken before the template shipped the file says the template supplied
nothing there, so a project that has no such file is offered it as `available`,
and one that wrote its own by hand reads as `conflicting` and is not spoken
about unprompted. A project without a
baseline hears nothing about its values until `yoyo config baseline` writes it,
which touches nothing else and starts level.

One comment is compared as well, because it can go wrong the way a value can:
the one above `product.specifications`, which once said that only the
product manager reads that directory. It is compared against the template's own
record of every wording it has written there rather than against a baseline, so
`yoyo config drift` names it — as `product.specifications.comment`, with both
wordings — in a project with no baseline too. A copy still carrying an earlier
wording is `available`; one somebody rewrote, or deleted, is `yours` and is never
offered anything. It is not in the unprompted notice. Nothing is adopted for you; `materialize`,
`extract`, and `adopt` do not exist yet.

### Converting an inheriting configuration to an explicit one

1. Record what you have now:
   `yoyo config show --effective --origins > before.txt`.
2. Run `yoyo init --force`. It overwrites everything `init` writes, so commit or
   stash first.
3. Re-apply what was yours: `checks`, your approval policy, and any agent field
   you had overridden. The generated file states each of them in place, so this
   is editing values rather than re-expressing deviations.
4. Run `yoyo config show --effective --origins` again and diff it against
   `before.txt`. Every origin should now be the project file, apart from the few
   a generated file leaves derived — the repository id, the triage repair grant,
   and each agent's capability set, which is the harness's registry, or the
   role definition the agent fills where it names one —
   and no effective value should have moved except the persona sources, which are
   now paths inside your repository.

## Migrating from `.yoyodyne.yaml`

A `.yoyodyne.yaml` file still loads, so migration is optional. The simplest
route is to run `yoyo init` and re-apply what the old file said:

1. Run `yoyo init`, which writes `.yoyodyne/config.yaml` and the personas.
2. Copy your `product`, `checks`, `approvals`, and any agent deviations from
   `.yoyodyne.yaml` into the generated file, editing values in place.
3. Run `yoyo config show --effective --origins` and confirm the effective values
   match what the old file produced.
4. `git rm .yoyodyne.yaml`. While both exist in one directory the directory form
   wins, so a half-finished migration cannot silently keep using the old file.

Personas move to `.yoyodyne/personas/` and are referenced relative to the
`.yoyodyne` directory.

## Inspection

```sh
yoyo config validate                      # validate the discovered configuration
yoyo config show --effective              # the values that actually apply
yoyo config show --origins                # where each value came from
yoyo config show --effective --origins    # both
yoyo config show --effective --json       # machine-readable
yoyo config drift                         # what the template improved
yoyo config baseline                      # record one where there is none
yoyo workflow draw                        # who hands work to whom, as an outline
yoyo workflow draw --format svg           # the same as a picture, on standard output
yoyo workflow draw --path Delivery        # only the arrows of one path
yoyo workflow draw run                    # the steps of a run, and who does each
```

`workflow draw` shows each agent with its model, every handoff of work this
configuration makes possible, and how an approved change lands. It reads the
configuration file as it is now, which is not always what a running service has
loaded, and the output says so. It starts no AI session and writes nothing, so
redirect the SVG to a file to open it in a browser. `--narrow` draws the SVG in
one column. `workflow draw run` draws the steps of a run instead. The dashboard's
Workflow page shows both, and [its
guide](../reading-the-workflow-page.md) describes them. A box that says "and others,
not shown yet" is an agent with another model set for some of its work;
`config show --effective` lists them. Accounts, tokens, channels and people are
left out.

`config show` prints the layers it applied, the revision of the configuration in
force, the effective configuration as YAML, and, with `--origins`, one line per
value. Persona bodies are reported as a source and a byte count rather than
inlined, so the output stays readable.

The revision — `cfg-` and a digest, printed by `config validate` as well — is
what a run record names when it says which configuration set it up. It is derived
from the effective values rather than declared, so nobody has to remember to bump
it: two configurations whose effective values agree share a revision however
differently their files are written, a bundle upgrade that moves a default moves
the revision with it, and a changed persona moves it too, because a persona is
what every prompt is written against.

Origins use these values:

| Origin | Meaning |
| --- | --- |
| `harness-default` | No layer supplied the value; the harness filled it in. |
| `builtin:v1` | Inherited from the built-in bundle, by a project that uses `extends`. |
| a file path | Supplied by that project configuration file. |
| `derived:product.id` | Computed from another configured value. |
| `derived:execution.repair_attempts_before_replan` | A triage repair grant no layer stated, which follows the effective repair budget. |
| `derived:accounts` | An agent's `account` no layer stated, which follows the single account the mapping declares. |
| `registry:role-capabilities` | An agent's `capabilities`, read off its role in the harness's registry. No layer states it and none may. |
| `role-definition:<name>` | An agent's `capabilities` and `definition`, read off the activated [role definition](configuration-roles.md#protected-role-definitions) its `role` names. No layer states either and none may. |

An unexpected effective value is therefore a two-command diagnosis: `--effective`
says what the value is, and `--origins` says which layer is responsible for it.

In a project `init` wrote, the answer is the project file for every configured
value. The exceptions are the values the generated file leaves to follow
something else: `derived:product.id` for `product.repository_id`,
`derived:execution.repair_attempts_before_replan` for
`triage.repair_grant_attempts`, and `registry:role-capabilities` for every
agent's capability set — or `role-definition:<name>` for an agent filling a role
definition — which is the harness's rather than any file's. Nothing
reports `builtin:v1`, and nothing reports `harness-default`, because the
generated file writes down every value the harness would otherwise have filled
in. So an origin that is none of those means the configuration is inheriting
something, which is worth looking at.
