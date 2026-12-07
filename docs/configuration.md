# Yoyodyne configuration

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
its toolchain. See [What `init` proposes for `checks`](#what-init-proposes-for-checks)
for what it reads and what it does with an answer it cannot settle. A run with
nothing to verify has no gate to integrate behind, so `yoyo run` refuses one
whatever `init` found; read what it proposed before running work.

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
[`init --external`](#keeping-the-configuration-outside-the-repository) for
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
[not supported](team-mode-scope.md#what-v1-supports-meanwhile), because the
coordination around the backlog — claims, reports, directives, and the budgets
below — stays on the machine that made it.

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
this file; see [`state_root`](#where-the-harness-keeps-its-state-state_root).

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
is [kept outside its repository](#keeping-the-configuration-outside-the-repository),
and `intent/` only for one that [keeps its intent there
too](#keeping-the-intent-outside-the-repository-too);
a committed `.yoyodyne/` is read where it is. `repository.json` is the
[binding](#a-product-id-names-one-repository-on-the-machine). A home the earlier
builds laid out keeps each product's records under `products/<product id>/` and
its worktrees under `worktrees/<product id>/` instead, and is read that way
until [`yoyo home migrate`](operations.md#moving-into-the-machine-home) moves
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
[Keeping the configuration outside the repository](#keeping-the-configuration-outside-the-repository):
a `.yoyodyne` listed in `.git/info/exclude`, and a configuration kept
outside the repository entirely, which
[`yoyo init --external`](#keeping-the-configuration-outside-the-repository)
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
  releases: human   # who cuts a decided release; see Publishing through pull requests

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
install: []         # what installs the project's dependencies; see configuration/runs.md
environments: []    # what a run needs to judge an item's criteria; see configuration/runs.md
document_checks: [] # what a confirmed document's landing runs; see "The document checks"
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
[effort level](#an-agents-effort-level) that model is asked to think at, the [provider
account](#provider-accounts) it runs under, an instance count, and a persona file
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
[protected role definition](#protected-role-definitions), which extends one of
them. Anything else is
[refused when the configuration loads](#what-fails-closed).
The sixth is the [program manager](designs/program-manager.md): an agent filling
it watches one outcome across the others and may change work only inside its own
lane. `yoyo init` configures none — an instance is a lane and a remit somebody
chose, written in three keys only that role's agents carry
([a program manager instance](#a-program-manager-instance)) — and every tracker
write the role holds is confined to that lane, read off each item as the action
runs ([a program manager's lane](guides/conversation/program-managers.md#a-program-managers-lane)). It
may also record [a request that a part be restarted](operations.md#starting-the-product-and-stopping-it),
which the supervisor's [maintenance pass](operations.md#the-supervisors-maintenance-pass)
answers at its next pass.
[Talking to the other agents](guides/conversation/the-other-agents.md#talking-to-the-other-agents) states
the table itself.

**Tools are derived from the agent's capabilities.** A tool is a registered
harness action requested through a typed reply block, with its own parameters,
bounds, scope and audit events. An agent holds the tools its shipped role is
granted, or, for an agent filling a
[role definition](#protected-role-definitions), the tools that definition's set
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
[The conversation guide](guides/conversation/program-managers.md#tools-and-the-program-managers-log-reads)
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
([the architect's clean checkout](guides/conversation/the-other-agents.md#the-architects-clean-checkout));
no configuration gives them to any other role.
[Provider plugins](provider-plugins.md#capability-validation) describes the boundary
and its limits. A project running a fork, a proxy, or
a variant of a provider yoyo already speaks can describe it under a top-level `providers:` key and name it here: which
compiled adapter launches it, which executable that adapter runs, which roles it
serves, which kinds of tool access it can hold them to, and how to read what it says
about rate limits, retries, and reset times. A declared provider describes and
decides nothing: whether to wait, how long, and against which budget stay the
harness's, because those are what the `execution.usage_limit_*` settings below
mean. [Provider plugins](provider-plugins.md) is the format and its limits — in
particular that a provider speaking a protocol no compiled adapter speaks needs
an adapter rather than a declaration.

### Protected role definitions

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

**The gates cannot be added as tools.** Checks and review evidence
(`checks.execute`, `review.verdict`), publication (`forge.publish`), integration
and its lease (`target-branch.mutate`, `promotion.lease`), and the run operations
`worktree.mutate`, `provider.invoke`, and `run-state.mutate` are refused as
additions. Gate-evidence minting and recording a human gate have no registered
tool primitive, so names attempting either are refused too. The shipped base
role's existing authority is unaffected by those addition rules.

**Loading is validation, and gives no agent authority.** Configuration loading
reads the definitions even when no agent names them, and an invalid definition
refuses the configuration whole. A file no agent names is inert: it changes no
agent's capabilities, contract, or effective configuration revision.
[`yoyo role activate`](operations.md#activating-a-role-definition-and-reading-its-history)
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
- The [conversation authority table](guides/conversation/the-other-agents.md#talking-to-the-other-agents)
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
  [Capability validation](provider-plugins.md#capability-validation) asks the
  agent's provider and its failover alternate about that narrower access.
- A project that integrates without asking a person refuses a reviewer agent
  whose definition removed `review.verdict`.

A definition can only narrow what its shipped role may not do. The additions
the loader refuses above are refused whatever a definition says, and no set
makes a read-only role a writer: a request for wider tool access than the role
has is refused before a provider is started.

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
[protected-path gate](#protected-paths-in-a-developers-change) refuses changes
under `.yoyodyne/roles/` from a developer run whatever its work item grants.
Loading a definition creates no exception to that boundary.

### A program manager instance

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
  held to the rule a [slot's preferred label](#a-developer-slot-that-prefers-a-label)
  is — letters, digits, dots, underscores, and hyphens, up to 64 bytes, compared
  exactly. **Two instances naming one lane are refused when the file loads**, and
  the refusal names both agents and the lane: a lane has one owner or it is not a
  lane. `yoyo agent list` prints the lane beside the agent's name —
  `reliability-pm (program-manager, lane reliability)` — and carries it as `lane`
  in `--json`.
- **`remit`** says what the lane is for, as `version` and `path`: a Markdown file
  under the configuration directory, held to every rule a [persona](#personas) is
  held to — relative, no `..`, Markdown, present, not empty, not a symlink out of
  the directory — and to the same 32 KiB bound, and refused in the persona rules'
  own words with `remit` in place of `persona`. An override replaces an inherited
  remit whole and must name both halves. It is delivered on every turn of the
  instance's conversation **after the persona**, which is after the contract: the
  contract says what the role may do, the persona how it works, and the remit what
  its lane is for, and the remit grants nothing either of the others refuses.
  Editing the file moves the [configuration revision](#inspection) as editing a
  persona does.
- **`triggers`** is what wakes the instance for a pass over its lane: `every`, a
  duration floored at the [recurring-task](#recurring-tasks) minimum of `5m` for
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
are [a program manager's lane](guides/conversation/program-managers.md#a-program-managers-lane). An
instance configured with no `lane` has nothing inside one, so all of its tracker
writes are refused. A `yoyo work --watch` session reads the triggers and takes
the instance's passes as recurring-task firings —
[a program manager instance's passes](#a-program-manager-instances-passes) says
how `every` and `on` wake one. Configuration selects which lane and what wakes
it, and never widens what the role may do.

## Discovery

Yoyodyne looks for a configuration in this order:

1. the path given to `--config`, if present;
2. otherwise the configuration `YOYODYNE_CONFIG` names;
3. otherwise `.yoyodyne/config.yaml`, searching from the current directory
   upwards to the filesystem root;
4. otherwise `.yoyodyne.yaml` in the same directories;
5. otherwise the configuration kept in the machine home's project directory
   whose [binding](#a-product-id-names-one-repository-on-the-machine) names the
   repository the current directory is in, as
   [`yoyo init --external`](#keeping-the-configuration-outside-the-repository)
   writes it.

Because the search walks upwards, `yoyo run` works from the project root or
from any directory beneath it. When both forms exist in one directory, the
directory form wins, so a half-finished migration cannot silently keep using the
old file.

The project's own configuration is looked for before this machine's, and that
order is the point rather than an implementation detail: a repository that
describes itself is what every collaborator gets, and a file one person wrote on
one machine must not quietly win over it. A project that carries a `.yoyodyne`
behaves exactly as it did before external configurations existed.

`YOYODYNE_CONFIG` is `--config` for a whole shell: export it and every command
run there reads that configuration. It must be an absolute path, and it names
either the configuration file or a directory holding a `config.yaml`. A variable
that is set and names nothing readable is a failure rather than a step that is
skipped — it is an instruction exactly as `--config` is, and falling through to a
different configuration than the one that was named is how a command does the
right thing to the wrong project.

Relative paths inside the configuration — `product.repository` and a non-`auto`
`execution.worktree_root` — resolve against the project directory, which is the
parent of `.yoyodyne`, not the `.yoyodyne` directory itself. `repository: .`
therefore keeps meaning the project root.

One case resolves further. A project whose `.yoyodyne` is checked in gives every
worktree of it a copy, so a command run from inside a worktree the harness
manages would otherwise resolve its repository to that worktree — a directory
under `execution.worktree_root`, which no command can address, since the
repository and the worktree root must not contain one another. Every command
instead addresses the checkout the worktree was added from, which is what makes
`yoyo cost`, `yoyo directive`, `yoyo pause`, `yoyo resume`, `yoyo reconcile`,
`yoyo run`, `yoyo review`, and `yoyo chat` work from inside a preserved worktree
— where inspection after a failed run happens — and from an agent's own. A
repository that is under the worktree root and is *not* a worktree of a checkout
outside it is still refused, and the refusal names both roots. The artifact directories —
`product.specifications`, `product.invariants`, `product.designs`, and
`product.decisions` — are the exceptions, and deliberately: each names a directory
*inside the repository being worked on*, so all four resolve against
`product.repository` and are refused if they leave it — or, for a project that
[keeps its intent in a companion repository](#keeping-the-intent-outside-the-repository-too),
against that repository instead.

That refusal is checked twice. When the file loads it is a check on the text: a
path that is absolute or climbs out with `..` is refused before any work is
claimed. When something reads or writes a document in one of those directories it
is checked again, against the filesystem, immediately before the bytes move —
because a directory that reads as `docs/decisions` in this file is whatever the
filesystem has put there by the time anything goes looking, and one symlink along
the way reaches outside the repository without a single `..` appearing anywhere.
So a directory that is a symlink out of the repository, or that sits below one, is
refused: nothing is written, and nothing is read. The reading half is the half
that costs more. A document from outside arrives named by a path this repository
looks like it holds, so an invariant nobody committed and nobody reviewed would be
delivered to every developer and every reviewer as a constraint this project holds
itself to, and nothing downstream could tell it from one that was. A symlink that
stays inside the repository has not left it, and the read and the write both
follow it. The same holds of the `.yoyodyne` directory `yoyo init` writes: a project
whose `.yoyodyne` leads out of the project is refused with the project untouched
rather than scaffolded somewhere nothing commits. And of the machine home below,
which is a declared root like any other: a write that resolves out of it is
refused rather than landing where nothing looks for it.

## Keeping the configuration outside the repository

A contributor to a repository they do not own has the configuration as theirs
rather than the project's, and a pull request adding a tool directory nobody
asked for is a pull request about the tool. There are two ways to keep it out,
and a third step that keeps the project's intent out with it.

**Keep it on disk and out of Git.** Discovery reads the checkout's filesystem
and never consults the index, so an untracked `.yoyodyne/` loads exactly like a
committed one. List it in `.git/info/exclude`, the per-clone ignore file that is
never committed:

```sh
printf '.yoyodyne/\n' >> .git/info/exclude
yoyo init
yoyo doctor
```

The exclude line is required rather than tidy: a run refuses to start while the
primary checkout holds anything uncommitted the project did not declare,
untracked files included, so without it the first `yoyo run` names the files
`init` wrote and stops. The same holds for the `README.md` `init` puts at the
door of each of the five artifact homes — `docs/product`,
`docs/product/goals`, `docs/designs`, `docs/decisions`, and
`docs/decisions/invariants` — which in a repository you are a guest in are five
untracked paths in somebody else's `docs/` tree. Commit them where the project
wants them; otherwise exclude them too, or delete them, which `yoyo doctor`
reports as a warning and nothing more:

```sh
printf '%s\n' docs/product/README.md docs/product/goals/README.md \
  docs/designs/README.md docs/decisions/README.md \
  docs/decisions/invariants/README.md >> .git/info/exclude
```

`bd init` writes `.beads/` and a set of agent instruction files, each another
untracked path a run would refuse over, so a fully local adoption excludes those
as well: `.beads/`, `.agents/skills/beads/`, `.claude/settings.json`,
`.codex/config.toml`, `.codex/hooks.json`, `AGENTS.md`, `CLAUDE.md`, and the
`.gitignore` it creates or adds to. `init --external`, below, adds them for you.

**Or keep it outside the repository entirely.** `yoyo init --external` writes
the configuration this machine keeps for that repository, and none of the
repository's files: the one thing it changes there is the checkout's own
`.git/info/exclude`, which is never committed:

```sh
cd ~/src/theirproject
yoyo init --external
yoyo doctor
```

It writes into the machine home's project directory,
`~/.yoyodyne/projects/<product id>/`, binds that directory to the repository
first, and puts everything `init` ordinarily writes into `.yoyodyne/` there
instead, personas included. A product id already bound to another repository
refuses before anything is written.

Five things are worth knowing about it:

- **Nothing is passed on later commands.** The configuration is found by the
  binding, which names the repository by its Git common directory, so `yoyo`
  finds it from the repository root, from any directory
  beneath it, and from a worktree Git added from it — a run's worktree, and a
  check or a hook that shells out to `yoyo` from inside one, resolve to the
  repository they came from rather than being read as projects of their own.
  That is what separates this from moving `.yoyodyne` somewhere by hand and
  passing `--config` on everything thereafter.
- **The binding is to one clone.** A second clone of the project on the same
  machine is refused rather than given a second configuration. Moving the
  checkout leaves the binding naming where it was. From where it now is, run

  ```sh
  yoyo project bind --product <product id>             # the old checkout is gone
  yoyo project bind --product <product id> --replace   # the old clone is still there
  ```

  and that is the whole of it. The bind points the configuration's
  `product.repository` at this clone in the same act, so worktrees, the target
  branch, the checks, and the tracker are all worked here from then on, and it
  removes the old clone's state-root marker where that clone is still there,
  so nothing started in it reads it as current. Nothing is edited by hand.
  **The binding decides which clone is the project's.** Where the
  configuration's `product.repository` names a different clone anyway — left by
  a bind made before bind rewrote it, or by an edit — every command uses the
  clone the binding names, for worktrees, the target branch, the checks, the
  tracker, the state-root marker, and the artifact folders alike, and
  `yoyo config show --origins` gives `product.repository` the origin
  `binding:` and the binding's path. The file is then out of date, which
  `yoyo doctor` reports as a warning under `binding`, naming both paths, with
  `yoyo project bind --product <product id> --directory <bound clone>` as the
  command that rewrites it.
- **`product.repository` is written absolute.** An external configuration has no
  project directory above it for a relative path to resolve against. The
  artifact directories are unaffected: `specifications`, `invariants`,
  `designs`, and `decisions` resolve against `product.repository` and go on
  naming directories inside the repository being worked on — unless the
  project keeps its intent in a companion repository, below.
- **It writes no artifact-home indexes.** `init` ordinarily puts a `README.md` at
  the door of each of the five artifact homes, and in a repository you are a
  guest in those are five untracked files in somebody else's `docs/` tree.
  `yoyo doctor` reports each home without an index as a warning rather than a
  problem, so an installation configured this way runs work exactly as one with
  them does.
- **It keeps the tracker to this machine and out of the checkout.** It never
  points the tracker at the project's own Git remote, and it reports a tracker
  that already syncs there, so the backlog is not published into the project
  unnoticed ([Where the tracker syncs](#where-the-tracker-syncs) says what it
  does instead). And it adds `.beads/` and every file `bd init` writes into the
  checkout to `.git/info/exclude`, anchored to the checkout's root, and prints
  the entries it added; `init --json` reports them under `excluded`, as
  `added`, `present` (already there), and `tracked`. A file the project already
  tracks, such as its own `AGENTS.md`, is not excluded, because an exclude line
  does not reach a tracked file, and `init` names it so you can put back
  whatever `bd init` changed in it. Nothing is written to the project's
  `.gitignore`.

Either way, the project stops describing itself, which in this scenario is the
intent: another clone, another machine, and anybody else working on it get no
configuration at all, and `yoyo` there reports that it found none.

### Keeping the intent outside the repository too

The configuration is not the only thing of Yoyodyne's a project carries. Its
intent — the brief, the goals, and the other specifications under
`product.specifications`, the designs under `product.designs`, and the decision
records and invariants under `product.decisions` and `product.invariants` — is
ordinarily committed in the project's own repository. A project with an
external configuration may keep all of it in a **companion intent
repository** instead: an ordinary Git repository of its own, in the project's
directory in the machine home, pushed and cloned wherever the team chooses.

```sh
cd ~/src/theirproject
yoyo init --external --intent                    # create it, empty but for the indexes
yoyo init --external --intent-from <its URL>     # or clone the one a teammate shares
```

Either writes the `intent` block into the configuration and makes the
repository at `~/.yoyodyne/projects/<product id>/intent/`:

```yaml
intent:
  repository: intent   # relative to the directory this configuration is in
```

`--intent` runs `git init` there and writes the index at the door of each
artifact home into it rather than into the project's `docs/`; `--intent-from`
clones it. Nothing is committed for you: commit what is there and push it where
your team shares it. `yoyo setup` offers the same step — for a project with an
external configuration it asks whether to keep the intent outside too, and
offers to create a companion repository the configuration names and that is not
there yet — and says what the repository holds either way.

**Every reader of intent reads it there.** The homes keep meaning the same
directories; what moves is the repository they are relative to. The artifact
commands, the goals and their attributions, `yoyo stale`, `yoyo conformance`,
the invariants delivered to a run, the specifications every developer and
reviewer is handed, a document a work item cites, and the management
conversations' picture of the product all resolve their root through one
function, `config.Product.IntentRoot`, which answers the companion repository
where the configuration names one and the project's repository otherwise. Intent
read from the companion repository is read at the commit that repository's target
branch holds, never from its checkout, and the context names that commit. A run
records the commit it read, so its developer and its reviewer read the same one,
and a change in the companion checkout that is not committed is not intent. A test drives a whole run against a project repository holding none of
the harness's files.

Four things are worth knowing about it:

- **Only a configuration kept outside the repository may name one.** An
  `intent` block in a committed `.yoyodyne/config.yaml` is refused when the
  configuration loads: a committed configuration is already something of
  Yoyodyne's in the repository, and every clone reads it while the companion
  repository is a path on one machine. A path that is absolute or climbs out of
  the project's directory is refused too.
- **A missing companion repository is a problem `yoyo doctor` names**, with
  `yoyo setup` as the remedy, because nothing can read the project's intent
  until it is there.
- **A confirmed document lands in the companion repository through a reviewed
  run.** A design confirmed under `approvals.designs: automatic`, and a document
  you approve, are written by a run cut from that repository's target branch,
  checked with [the companion intent repository's
  checks](#the-companion-intent-repositorys-checks), reviewed by the independent
  reviewer — who is also shown the project's code at a commit the run records —
  and promoted into that repository's target branch under the one-at-a-time
  promotion rule. No pull request is opened, because the forge access is the
  project's; the change is pushed to that repository's own remote where it has
  one. The run's record names the repository, and the commit it merged. A
  session built without access to the companion repository cannot cut that run,
  so the document stays confirmed by its policy and saved in its conversation,
  the owning role is told once what holds it, and it is tried again at each later
  message. It is not put to you: confirming a design is not a decision that
  needs a person. What your policy already puts to you — the brief and the goals
  under `human` — still is. `yoyo artifact identify` and `yoyo invariant` write
  into the companion repository's checkout, for you to commit there, and say the
  write is an uncommitted change in that repository, which is not intent until
  it is committed on its target branch.
- **The tracker stays where it was.** The tracker's export under `.beads/` and
  the developer-session instruction files are still the project's, so a fully
  local adoption excludes them as above.

## Where the harness keeps its state: `state_root`

Run state, provider event streams, locks, worktrees, the operator's pause, and
every durable record the harness keeps live under one directory outside the
repository, the **state root**. Where it is can be set for the machine, in a
file that describes the machine rather than any project:

```yaml
# ~/.yoyodyne/machine.yaml
state_root: /Volumes/work/yoyodyne-state
```

`machine.yaml` is always at `~/.yoyodyne/machine.yaml`, wherever `state_root`
moves the rest of the home, because it is the file that says where that is. A
`~/.yoyodyne` holding nothing but it does not count as a home in use, so
writing one on a machine still running from the earlier builds' home moves
nothing by itself. A `machine.yaml` left in `~/.config/yoyodyne`, where earlier
builds read it, is read in its place while `~/.yoyodyne/machine.yaml` does not
exist, so a machine whose `state_root` is set there keeps its home until
[`yoyo home migrate`](operations.md#moving-into-the-machine-home) moves the file;
once `~/.yoyodyne/machine.yaml` exists it is the one read. `state_root` is its only key; it must be
an absolute path, and a key it does not have is refused rather than ignored. A
missing file, an empty one, and an empty `state_root` all leave the root where
the layers below put it.

**The root is resolved in this order**, the first that says anything winning:

1. `YOYODYNE_STATE_HOME`, the explicit instruction for one shell;
2. `state_root` in `machine.yaml`;
3. `$XDG_STATE_HOME/yoyodyne`;
4. the machine home, `~/.yoyodyne`, on every platform — except that while
   `~/.yoyodyne` does not exist, or holds only `machine.yaml`, and the earlier
   builds' default home does
   (`~/Library/Application Support/Yoyodyne/state` on macOS,
   `%LOCALAPPDATA%\Yoyodyne\state` on Windows, and `~/.local/state/yoyodyne`
   elsewhere), the earlier home is kept, because that is where the state is.
   Nothing moves it on its own.

Every process the harness starts — the watch, the Slack sink, the dashboard,
the supervisor, conversations, and runs — resolves the root through that one
order.

**It is never a project setting.** A project configuration is committed and
read on every machine that checks it out, and where state lives is true of one
machine, so a project file carrying `state_root` — at the top level or under
`execution` — is refused when it loads, naming the key and where it belongs.

**One product's state is never split across two roots.** The first process that
opens the root for a product records it in `.git/yoyodyne/state-root` of the
product's checkout, and a later process that resolved a different root — a
shell exporting another `YOYODYNE_STATE_HOME`, a launch job carrying an old
environment, an edited `machine.yaml` — refuses to start, naming both roots,
the layer that set its own, and the marker. It records nothing and writes
nothing under the root it resolved. A root reached through a symlink agrees
with the directory it links to. A worktree Git added from the checkout shares
the checkout's marker, and a repository that is not a Git checkout keeps none.

**Moving the state is four steps**, in this order: stop the product
(`yoyo stop`), move the directory, change the setting, and run
`yoyo state-root rebind` in the product's checkout, which records the new root
in the marker's place. It does so only because the old root is gone by then: a
marker naming a root still on disk is refused by rebind as by every other
command. The same command clears a marker left naming a root somebody deleted,
which is what the refusal and `yoyo doctor` name as the remedy
([operations](operations.md#where-the-state-is-and-moving-it)).

**Two products on one machine share the root unless one of them is moved.** Each
product keeps its records under `projects/<product id>/state/` inside it — under
`products/<product id>/` in a root the earlier builds laid out, which is read
that way until it is moved — and each
product's checkout carries its own marker, so two products that resolve the same
root agree with each other as well as with themselves. The
[operator's pause](operations.md#pausing-everything-and-resuming-it) lives at the
root rather than under a product, so on a shared root one `yoyo pause` stops
both. A product moved to a root of its own is also out of reach of the pause
placed at the other one.

`yoyo config show` prints the resolved root and the layer it came from on its
`# state root:` line, `--origins` lists it as `state_root` with the same origin,
and `--json` carries both under `state_root`. The origin is
`environment:YOYODYNE_STATE_HOME`, `machine:<path of machine.yaml>`,
`environment:XDG_STATE_HOME`, `default` for `~/.yoyodyne`, or `earlier-default`
for the earlier builds' home. [`yoyo
doctor`](operations.md#checking-the-installation) reports the same two, and
whether the checkout's marker agrees. Neither of them records a marker.

### A product id names one repository on the machine

The first start against an id creates `projects/<product id>/` and records in
its `repository.json` which repository the id is, by the repository's Git common
directory, so every worktree of that clone is the same project; the start says
so. After that a start from a second clone of the same project, from another
product using the same id, or against a bound repository that is no longer at
its path refuses, naming both paths and the one command that settles it. A root
still laid out the earlier way writes no binding at a start; `yoyo project bind`
and `yoyo init --external` write one there too, and a binding once written is
held to in either layout. The [machine home design](designs/machine-home.md) is
the whole of it.

```sh
yoyo project list                          # every project, its binding, and whether the repository is there
yoyo project bind                          # bind this repository to the project for its id
yoyo project bind --replace                # ... taking it off another clone that is still there
yoyo project bind --product <id>           # ... where the configuration cannot be found until it is bound
yoyo project rename <old> <new>            # move a project directory, and everything in it, to a new id
```

- **`bind`** binds the repository it is run from. Where the id is already bound
  to a repository still at its path it refuses unless `--replace` is given, and
  says what it unbound; where the bound repository is gone it binds without
  being asked twice, which is the remedy for a moved or re-cloned repository.
  It refuses while any run of the project is in flight, and `--replace` refuses
  while worktrees kept from stopped runs under `projects/<id>/worktrees/` are
  registered with the clone it would unbind, naming each one, because a later
  repair of one of those runs would work in that clone. Where the project keeps
  its configuration in the project directory, the bind rewrites that file's
  `product.repository` to the repository it binds, leaving every other line as
  it was; run against the repository already bound, it does the same for a file
  that names another, and otherwise says there is nothing to bind. Where the
  clone it unbinds, or the clone an out-of-date file named, is still there, it
  removes that clone's `.git/yoyodyne/state-root` marker, if the marker names
  this home. A configuration committed in its repository is not touched.
- **`rename`** moves `projects/<old>/` to `projects/<new>/`. A configuration kept
  in the project directory has its `product.id` rewritten; a committed one must
  already read `<new>`, so the id in the repository and the directory never
  disagree, and the rename names the file to change where it does not. It
  refuses while a run is in flight, while the project still holds worktrees
  (the repository has them registered at their paths), where the new id is
  taken, and in a home still laid out the earlier way.
- **`list`** names the home and where it came from — `--home` prints its path
  and nothing else, for a script — then each project
  directory, what it is bound to, whether that repository is there, and where
  it keeps a configuration. In a home laid out the earlier way it names each
  product under `products/` that has no binding yet.

`bind` and `rename` each append a line to `project-acts.jsonl` in the project's
state, naming the act, what it moved from and to, and the process and person
that ran it, because a re-binding is the one thing that can point a project's
history at another tree. All three take `--json`.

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
   `execution.factory_stall_after` (`2h`),
   `execution.could_not_run_before_status` (3),
   `execution.usage_window_degraded_percent` (90),
   `triage.stuck_merge_age` (`2h`),
   `triage.review_rounds_cap` (4),
   `approvals.publishing` (`human`), `approvals.work_items` (`human`),
   `approvals.releases` (`human`), an
   agent's `instances` (1), and every value under [`services`](#services):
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
   that left this door open would be a gate the Lead Product Manager could walk around
   by choosing the other one. An operator who wants the old behavior back sets
   `work_items: automatic`, which admits directly again against goals they have
   approved. See [what reaches the queue](#what-reaches-the-queue).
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

## Product specifications

**Every role reads the specifications directory as authoritative product
intent, and reads all of it.** That is the operator's direction of 2026-09-27 —
"everything in docs/product is authoritative" — and it is what the directory is
for: one configured place the product's intent is written down in, near the top
of the configuration, directly under `version`.

```yaml
product:
  id: example
  repository: .
  specifications: docs/product   # the default; nothing to write down if you use it
```

Every document filed there is carried, not a fixed pair: the brief and the goals,
the non-goals, and anything else the owner files there. The management
conversations — the Lead Product Manager, the architect, the development manager,
and a program manager — are briefed with each of them under the heading
`Authoritative product intent`, and every developer and reviewer is handed them
the same way after the work item it is given, the reviewer reading each as the
change's base commit holds it. The work item is what a run is for and is carried
first; the home is read next and takes at most half of what the run's context
has room for, so a large home still leaves the item's own references room, and a
document that does not fit is named rather than silently missing. A document the
item names that the home already carried is not carried twice. A `README.md`
there is read as the directory index it is, and what it says about ownership —
which role owns what is filed there, and that every other role proposes rather
than edits — is delivered as a rule rather than as description.

Every document there is also [an artifact](#artifact-identity-and-metadata), with
the identity and the approval the goals have: one that is neither the brief nor
the goals is governed by `approvals.goals` rather than by `approvals.designs`,
because it is product intent by where it is filed. And two documents there that
contradict each other are reported by
[`yoyo stale`](#what-a-change-upstream-leaves-stale), naming both.

A **specification** is one Markdown file that opens with an introduction saying
what the thing is and why it exists, and states the goals that serve it after
that introduction:

```markdown
# Bounded runs

Yoyodyne runs one bounded work item at a time, because a change nobody can
review is not a change anybody can trust.

## Goals

- A run integrates only behind [protected paths](#protected-paths-in-a-developers-change),
  deterministic checks, and an independent review.
- A run that cannot finish leaves its work recoverable rather than lost.
```

The directory is walked to any depth, and every `.md` file inside it is a
specification, with one exception: a `README.md` is a directory index rather than
a document stating anything, so neither the shape above nor
[artifact identity](#artifact-identity-and-metadata) is asked of it, and it is not
counted as a specification. It is still read into the context, under a heading of
its own, because what is filed in a directory is worth knowing to whoever is about
to write the first document into it.
A non-goals document — one whose frontmatter records `kind: non-goals`, or
failing that one named `non-goals` — is held to its own shape rather than to
the specification's: an introduction saying what it bounds and why, then what
the product will not do under a `Non-goals` heading. It states no goals, and it
is not reported for that; one that states no non-goals, opens with them, or
leaves the section empty is reported exactly as a specification is. Everything
else has its prose checked for the introduction-then-goals shape above, and its
identity — the frontmatter naming its id, kind, status, and what it supports — is
checked separately, by [artifact identity](#artifact-identity-and-metadata).
The two are read by different things and reported differently, so a
specification with a malformed id is still read as intent, and one with no goals
still has an id everything downstream can refer to it by.

That shape is checked rather than merely described, because the goals are what
downstream work is kept consistent with and goals with nothing behind them are
not traceable to anything. A specification that does not follow it — no goals, no
introduction before them, or an empty goals section — is **reported and still
read**. `yoyo chat` names it on stderr when the conversation opens — and in the
conversation itself when `/refresh` reads the specifications again — and it is
listed for the Lead Product Manager alongside the specifications themselves. Refusing
to load it would silently lose intent somebody wrote down, which is worse than
loading intent in the wrong shape and saying so.

An empty or missing specifications directory is not an error either. The
conversation says that product intent is not written down, which is a true
statement about the repository rather than a reason to fail. A directory holding
nothing but the indexes `yoyo init` wrote is that same directory: an index states
no intent, so it is not counted as a specification and the conversation still
says intent is not written down.

The context also states, in so many words, what the directory records of the two
documents intent is written in: the **brief** saying what the product is and who
it is for, and the **goals** that serve it. Each is named with roughly how much
prose it carries, and one that carries almost none is called a placeholder — a
count beside the verdict, because how much a short document needs to say is a
judgment. A document's kind comes from the `kind:` in its
[frontmatter](#artifact-identity-and-metadata) when it has one, and from what it
is called when it does not, so a brief written by hand before anything was said
about identity still counts as one. Goals stated in the brief's own `Goals`
section count as the goals when there is no goals document — that is where the
shape above already puts them, and a project that wrote them there has written
them; once a goals document exists, that document is what the goals are read
from and the brief's section is not named beside it. What the Lead Product Manager
does with that signal is the [persona's](#personas) — the built-in one opens a
project with no brief or goals by asking what the product is for and offering to
draft them, and a project that wants something else replaces that guidance like
any other part of the persona.

### What the Lead Product Manager sees besides them, and what it does not

**The specifications directory, the tracker, and a description of what the
product ships today.** That last part is the documentation your project names,
and the help every command prints. It is carried in a section of its own,
labeled as description of the implementation as built and never as authority
about intent. That is the whole of what is delivered in its context: no source
and no design document arrives there, and nothing runs a command. What it may
additionally do is [read one named path at a recorded commit](#reading-the-repository-from-a-conversation)
— a source file or a design among them — which arrives under the same
description-not-intent label, one path at a time, and only when it asks.

**Which documents those are is `product.shipped_documentation`**, a list of
Markdown files relative to the repository:

```yaml
product:
  id: example
  repository: .
  shipped_documentation:
    - README.md
    - docs/handbook.md
    - docs/operating.md
```

It is a named list rather than a directory for the same reason the set is
narrow at all: a walk would sweep in the design document and the decision
records, which say how the product is built and are the half of `docs/` that
made description reachable as intent in the first place. Each entry is confined
to the repository like every other product path and must be Markdown; a path
naming nothing is simply not carried, and the section says which of them it
found. The list is replaced wholesale rather than merged, as `checks` is.

**There is no default, and that is the point.** A project that names none is
shown none, and the section says so — that what the product ships is not
written down here, rather than that the repository holds no documentation.
Yoyodyne's own documentation layout is twenty-two generic paths (`docs/work.md`,
`docs/guides/reporting/what-the-work-cost.md`, `docs/operations.md`, and nineteen
more), and a repository
that happens to hold a file at one of them means something else by it. Handing
those to an adopting project's Lead Product Manager labeled "what the product
ships" is a stranger's prose arriving as description of your product, so the
harness does not do it: **that set applies only to Yoyodyne's own repository**,
which it identifies by the Go module that repository declares, and every other
project is shown what it names and nothing else.

**What Yoyodyne itself carries**, from that set, is `README.md`; the six
operator documents the README split put beside it — [the conversation guide](guides/conversation/the-conversation.md), every file of it, [how work flows](work.md) with the guides moved out of it under
`docs/guides/work`, [what comes back to
you](guides/reporting/README.md), every file of it and what is still in `docs/reporting.md`, [artifacts, goals, and invariants](artifacts.md),
[operations and recovery](operations.md), and [working on yoyo
itself](developing-yoyo.md) — and this file. It lives in
`HarnessShippedDocumentation` in `internal/contextbundle/product.go`, and it is
deliberately narrower than the README's [further-reading
index](../README.md#further-reading): the provider-plugin format, the
coined-term register, the Slack setup, the release notes, the setup skill, and
the design are all reachable from there and none of them is carried here. So
adding a document to that index does not thereby show it to the Lead Product
Manager — the set has to name it, and a test holds the set to documents this
repository actually has, because a path that stops resolving is a surface the
Lead Product Manager silently stops being given.

**The set has a ceiling, and a margin under it that warns.** The
documents are carried in full — that is the Lead Product Manager's decision, taken
on yoyodyne-ifd.240 and kept on yoyodyne-ifd.403 — and what they add up to is
measured against `ShippedDocumentationCeiling` in the same file, which is set
well above what they are today and marks the point at which the briefing's
token cost is a product question again; the constant's comment says what that
cost is. Inside `ShippedDocumentationMargin` of it, `make test` prints a
`WARNING:` line after the suite — printed there deliberately, since
`go test ./...` discards what a passing test says — every conversation that
opens says so on stderr, and the briefing itself says so to the role, naming
the room left and the reduction (yoyodyne-ifd.117.4) that buys more; nothing
fails. Only reaching the ceiling fails the test. The set's size is written down on every pass, whatever
its standing: the briefing states it, the conversation's record keeps it with
the picture it was taken for (`yoyo agent list` prints it beside the picture's
commit), and a refresh records it on the event. Over the three weeks to
2026-09-19 the ceiling was a budget the set was always within bytes of, raised
four times, and every documentation edit failed the gate on a sentence
unrelated to it; a reported margin under a distant ceiling is what replaced
that.

The label is the whole of the arrangement, so it is worth reading twice. The
specifications are the only statement of what the product is for; nothing in the
shipped-surface section revises that, however emphatically it is written. Where
the two disagree, the Lead Product Manager **reports the conflict** rather than
resolving it silently or repeating either side as settled product fact. That is
what makes documentation safe to hand to the role that is authoritative about
intent: it arrives as an answer to *what exists*, never to *what is wanted*.

**This reverses half of an earlier trade, openly.** Until 2026-08-18 the Lead Product
Manager saw the specifications and the tracker and nothing else, narrowed on
2026-08-16 after a stale sentence in `README.md` reached the operator as a
statement about the product. What that bought is real and is kept: description
does not arrive labeled as intent, and it never will again while the section
carries its label. What it cost was underestimated. On 2026-08-18 the Lead Product
Manager did not know `bin/yoyo-status` or `yoyo cost` existed until the operator
described them, drafted a work item that mis-assumed which surfaces existed, and
could not evaluate a formatting question about two real outputs it had never
seen — three failures in one day of the operator's routine interface needing the
operator to stand in as its eyes.

What is still given up is also real. Reading all of `docs/` is what let the
Lead Product Manager notice a contradiction between documentation and reality, and
what it reads now is narrower than that: the design document and the decision
records are not there, because they say how the product is built and are the
half of `docs/` that made description reachable as intent in the first place.
Reconciling accumulated documentation against the code belongs to a role that
reads the code, and the harness still does not have one. What it has since
gained is narrower: a management role can [read one named path at a recorded
commit](#reading-the-repository-from-a-conversation), which lets the Lead Product
Manager check a document before it advises about it rather than sweep the tree
for contradictions. Point `specifications` at a wider directory if you would
rather have the breadth than the authority; the confinement rule is the only
limit on where it points.

The documentation is read **after** the specifications have taken what they need
of the context budget, so a repository too large for both keeps the half that is
authoritative and the section names what did not fit. A repository that holds
none of the documentation it named is told so rather than getting a section that
quietly carries less than it says it does — and a project that named none is
told *that*, in different words, because a setting nobody wrote and a document
nobody wrote are two different things to go and do something about.

### Where the code is

**`product.code_folders`** lists the repository paths, each a folder or a file,
whose tracked files count as code when the harness says which code no part
description covers (`yoyo document uncovered`):

```yaml
product:
  id: example
  repository: .
  code_folders:
    - cmd
    - internal
```

Left out, every tracked file outside the document homes counts as code. Each
entry has to be a path inside the repository, written relative to its root. The
setting is read each time the question is asked, so a change needs no restart.

### documents.upkeep_weekly_budget

**`documents.upkeep_weekly_budget`** is the most, in dollars, the harness
spends on keeping documents true of the code in one week: the quick check after
each landing, the scheduled document pass and the revisions it writes, and
`yoyo document update`, together, by provider reported cost ([the scheduled document pass and the weekly budget](artifacts.md#the-scheduled-document-pass-and-the-weekly-budget)):

```yaml
documents:
  upkeep_weekly_budget: 25
```

Left out, it is a tenth of the previous week's known provider spend, and no
limit in a project's first recorded week. Zero spends nothing on upkeep; a
negative figure is refused. The week runs Monday to Sunday in Pacific time, as
the weekly cost figures count it. Once it is spent, no quick check, scheduled
pass or revision spends until the next week begins, and `yoyo status` says so. The setting
is read each time a check or pass starts, so a change needs no restart of the
harness once it runs a build that knows the key.

## Artifact identity and metadata

The canonical documents upstream of a work item — the brief, the goals, the
designs and specifications, and the decision records — each carry a stable
identity in frontmatter, so something downstream can refer to one durably and
the relationship can be checked rather than believed. They live in three
configured homes:

```yaml
product:
  id: example
  repository: .
  specifications: docs/product     # the brief and the goals: the defaults, so
  designs: docs/designs            # nothing to write down if you use them
  decisions: docs/decisions
```

Each home is walked to any depth, and every `.md` file inside one is an
artifact. Two names are not: a `README.md`, which is a directory index rather
than intent anything refers to, and everything inside the invariants directory,
which sits inside the decisions home by default and carries
[its own identity scheme](#architectural-invariants). A home that does not exist
is not an error — a project that has not written its designs down yet records no
design artifacts.

That exemption is what makes the `README.md` the place these directories explain
themselves in, and `yoyo init` writes one for every home above — the
specifications directory, the `goals` directory under it, the designs, the
decision records, and the invariants. Each states three things and nothing else:
what is filed there, which agent owns it, and whether you may edit one of those
documents by hand. None of that is policy the file invents. A role that is not
the owner proposes an amendment and waits, per the ownership table above; your
own edit is never refused, and what it is is reported — a revision recorded under
a role that does not own the document is an unauthorized revision every load
names, and what a change leaves stale downstream is
[`yoyo stale`](#traceability-references-and-orphans)'s to report. An index that is
already there is left alone, `--force` included, because it is the project's own
prose rather than something `init` generated; `yoyo doctor` reports one that is
missing or has stopped stating the three things, and `yoyo setup` offers to write
it — asking separately, and defaulting to no, before it replaces one somebody
wrote.

The metadata is the model the invariants already use, deliberately rather than a
second scheme beside it: **the file name is the id**, a frontmatter id that
disagrees with it is refused, the status is stated rather than inferred, and
every write records who changed it and why. The header keeps the latest revision
that said something, the latest amendment where that is another one, the latest
approval, and how many revisions since that approval moved what you approved.
Every earlier revision and approval is in the file's Git history, because each
landing that recorded a revision changed those lines, so `git log -p` on the file
shows them all with their reasons.

```markdown
---
id: v1-goals
kind: goals
title: V1 goals
supports:
    - brief
parent: brief
status: active
revision: 0
changed:
    action: created
    by: product-manager
    at: 2026-08-17T00:00:00Z
    reason: identity added with the artifact metadata schema
---

# V1 goals

Part of: brief

The document itself. The `Part of` line under the title is the harness's,
written from `parent` on every write; everything else below the header is the
owner's.
```

| Field | Meaning |
| --- | --- |
| `id` | The stable identity, and the file's own name: `v1-goals` lives in `v1-goals.md`. Lower-case letters, digits, and hyphens. |
| `kind` | `brief`, `goals`, `non-goals`, `design`, `specification`, `decision`, `part`, or `guide`. A `part` is a part description, filed in `docs/parts` ([part descriptions](artifacts.md#part-descriptions)). A `guide` is written for a person using or running the product, filed in `docs/guides`. |
| `title` | One line naming what the document is. |
| `supports` | The artifacts upstream of this one, by id: the goal a design serves, the brief a goal serves. Optional — the brief is the root and supports nothing. |
| `built` | How much of what it describes the code does: `proposed`, `partly built`, or `built`, and no other value. Carried by designs, specifications, decisions, part descriptions and guides, and refused on any other kind. A revision that leaves it out keeps it. A document of those kinds without it is listed by `yoyo document due` as needs review, "built not stated". |
| `parent` | The id of the one existing document this one sits under. A revision that leaves it out keeps it. On every write the harness puts a line under the title, `Part of:` followed by the chain of parent ids from the top, and replaces any line already there. |
| `status` | `draft` (written, not yet active), `active` (what the product currently intends), `superseded` (replaced by a later artifact), or `retired` (stopped applying, not replaced). |
| `revision` | The number of the latest revision, counting from zero. Revision numbers are never reused, so an approval names one for good. |
| `changed` | The latest revision that said something: what changed (`created`, `amended`, `superseded`, `retired`), the role it was recorded under, when, and why. A revision that only gives a goals document's goals their identifiers raises `revision` and leaves `changed` as it was. The role must be the one that [owns the kind](#who-may-change-an-artifact). A creation or an amendment may also say what it did to the product's intent — `intent: consistent` or `intent: fundamental` — which on a document of the product's intent decides [whether it is approved without you](#approving-a-document). |
| `amended` | Written only where the latest amendment, supersession or retirement is not the revision `changed` names: that revision, with who, when, why and the intent. [`yoyo stale`](artifacts.md#what-a-change-upstream-leaves-stale) reads it, so a later revision never hides an amendment upstream. |
| `approved` | Optional: the latest [approval of the document](#approving-a-document), naming the revision it was given for. |
| `since` | Written beside `approved`: how many revisions after the approved one changed what the document says without being delegated to the Lead Product Manager. The harness counts it as it records each revision, and the approval state reads it. |

A header written before this form lists every revision under `revisions` and
every approval under `approvals`. It still reads, and the next write of the
document replaces it with the form above. A header carrying both forms, or a
`revision` with no `changed`, is refused.

Everything below the frontmatter is the document, and nothing about it is
prescribed here: a brief, a goals document, and a decision record have nothing in
common structurally. The one exception is a part description, which has six
sections and a size limit ([part descriptions](artifacts.md#part-descriptions)). A specification's own prose contract is the
[introduction-then-goals shape](#product-specifications), which is checked
separately.

Status and revisions have to agree, the same way an invariant's retirement does.
A `superseded` or `retired` artifact must record the revision that ended it, and
one that still applies cannot record one — an artifact whose status says it
was replaced while nothing says when or why records no decision at all. Which
artifact superseded it is not part of the schema yet; the revision's reason says
so in prose.

A file in an artifact home that cannot be read as an artifact is **refused and
named**, which is how an invariant that cannot be read is handled and the
opposite of how a malformed specification is: a document with no usable identity
cannot be referred to, and admitting it under a guessed id would be worse than
saying it is not there. That covers a file with no frontmatter, an unknown or
mistyped field, a status or kind the harness does not know, a missing revision
log, and an id that disagrees with the file name. Two files claiming one id
refuse **both** — choosing between them would hand whatever refers to that id a
document nobody decided on — and each refusal names the other file.

```sh
yoyo artifact list                  # the recorded artifacts; what is not one goes to stderr
yoyo artifact list --kind decision  # one kind
yoyo artifact show v1-goals         # one artifact, its revisions, and your approvals
```

There is no `yoyo artifact create` or `amend`, unlike the invariant commands: an
artifact's content is written by the role that owns it — by hand, or from its
conversation as a typed write, which the harness files with the frontmatter
generated and confirms as the document's approval policy says ([writing a document from a
conversation](artifacts.md#writing-a-document-from-a-conversation)). What the harness owns is refusing a
document whose identity is missing, malformed, or claimed by something else,
[reporting a change recorded by a role that does not own it](#who-may-change-an-artifact),
and [recording your approval](#approving-a-document).

### Approving a document

Approving the brief and the goals is the one thing the design asks of you
routinely, and until it is written down it lives only in the conversation where
you said it — which leaves an approved goal and a draft one indistinguishable to
everything downstream. `yoyo artifact approve` records it in the document:

```sh
yoyo artifact approve brief --reason "approved in conversation on 2026-08-17"
yoyo artifact approve v1-goals --reason "approved with the adoption goal added"
```

```yaml
approved:
    revision: 1
    by: operator
    at: 2026-08-18T09:00:00Z
    reason: approved in conversation, with the adoption goal added
```

A document written from a conversation whose policy is automatic records
`by: harness` and `policy: approvals.designs` (or the applicable brief or goals
policy). That confirmation opens an isolated run for the exact saved document,
with configured checks and independent review before normal integration;
it does not leave a file for you to commit. It needs `approvals.integration:
automatic` as well; where integration is `human`, the document is put to you to
confirm instead. A document governed by `approvals.brief` or `approvals.goals`
— the non-goals, the operating rules, and anything filed in the specifications
directory included — is never confirmed by the harness, whatever those settings
say: it is approved by the Lead Product Manager where she records the creation
or revision as consistent with intent with its directing work item, and is yours
to approve otherwise, as below — a new goals document or brief, and a revision
of either that adds or removes a goal or was not approved as it stood before it, among them however it is marked. [Writing a document from a conversation](artifacts.md#writing-a-document-from-a-conversation)
describes restart recovery and failures returned to the owner.

`at` is when the approval was **recorded**, which is not always when it was given
— an approval given in conversation is written down afterwards — so say when and
how you gave it in `--reason`, which is the half only you can attest to.

**The approval lands through a reviewed run, and the command says so.** The
run changes only that document, adding your approval to its frontmatter; it
runs the document's checks and an independent review, and lands through the
protected merge, or, where `approvals.integration` is not `automatic`, is left
on its branch for you to merge as every change there is. Nothing is written into
your checkout and nothing is yours to commit. The command names the run and
prints what it came to, and `--json` carries the two as `publishing` and
`published`. A run that stops without landing the approval says why, and the
approval is given again once that is answered. The only ways into the target
branch are a reviewed promotion and your own hand, which is why the approval
takes the first of them rather than a commit the harness makes.

**Where no run can carry it, the write lands in your checkout and stops
there, and the command says so.** That is a project with no independent reviewer
configured. A project that keeps its intent in a companion intent repository
lands the approval through a run cut from that repository instead:

```
docs/product/brief.md is now an uncommitted change in /home/you/src/example, and
a run against that checkout refuses to start while it is; committing it is
yours, under your own identity
```

**The checkout is named rather than assumed**, because which one the write landed
in is this configuration's answer: `--config` naming another project, a
`YOYODYNE_CONFIG` in your environment, and a linked worktree carrying its own
`.yoyodyne` each point `approve` at a different repository, and the run that
refuses to start is a run over the one that was written to. `--json` carries the
same sentence as `pending_commit`. A refused approval writes nothing, so it says
nothing.

**The approval is yours, and a process an agent started cannot record one.** A
goal you approved is what lets work be admitted without asking you, so a run
that could approve the goals could admit whatever it liked against them. Every
process the harness launches for a role carries `YOYODYNE_AGENT_ROLE`, and
`approve` refuses a process that carries it before it opens the store —
`yoyo artifact approve is refused from a process the harness launched for the
developer: a person approves an artifact, and an agent's process is not one` —
as [`yoyo pause`, `yoyo resume`, and `yoyo release`](operations.md#pausing-everything-and-resuming-it)
do. Behind that, the write it would have made is to a protected path, which the
harness refuses in a run's change whatever ran the command — tested end to end
by a developer run whose change carries a forged approval in
`docs/product/goals`, refused with nothing reaching the target branch.

**The approval names the revision it was given for**, by the number the
header's `revision` line counts. Numbers are never reused, so it means one change
forever, and the arithmetic that follows is the point: an approval of the latest
revision is a document approved as it stands, and an approval of an earlier one
is a document that has been amended since you saw it. The header's `since` line
says how many revisions since the approval count against it, worked out as each
was recorded, so it says the same whether or not the header still holds them.
A revision that only gives
a goals document's goals identifiers — the bracketed name an entry opens with —
is not counted: it is recorded as `identified` rather than `amended`, changes no
goal's words, and leaves the document approved as it stands. You can still
approve such a document, or one the Lead Product Manager has reworded since: the
approval is then recorded against the revision as it now stands, and replaces
the earlier approval in the header; the earlier one stays in the file's Git
history. Only a revision that already carries
an approval is refused. `yoyo artifact list` and `show` say which:

```
v1-goals [goals, active] V1 goals
  file: docs/product/goals/v1-goals.md
  supports: brief
  approval: approved and amended since — given by the operator 2026-08-18T09:00:00Z,
            for revision 1, and one revision was recorded after it, so the document
            as it now reads is not what was approved
```

**A change to the product's intent that is consistent with what you approved
is not one you are asked about.** The test is what the goals admit: a change is
of fundamental intent if the goals would afterwards admit work they refused
before, or refuse work they admitted, and that is yours; anything else is a
consistent rewording, or the recording of intent you already gave, delegated to
the Lead Product Manager. That holds for every document filed in the
specifications directory — the brief, the goals, the non-goals, the operating
rules — and for a creation as much as a revision. Which one a change is, is the
Lead Product Manager's judgement, and it is recorded on the revision rather than
inferred from it:

```yaml
changed:
    action: amended
    by: product-manager
    at: 2026-09-26T20:00:00Z
    reason: yoyodyne-ifd.437.11 - the autonomy goal names the Lead Product Manager
    intent: consistent
```

A creation or an amendment of a document of the product's intent recorded by
the Lead Product Manager as `intent: consistent`, with a reason that opens with
the work item that directed it, leaves the document approved: work naming its
goals is admitted exactly as before, `yoyo artifact show` says the approval
stands through that many rewordings, and
[`yoyo stale`](artifacts.md#what-a-change-upstream-leaves-stale) lists it as a
rewording rather than an amendment. One she writes from her conversation is
recorded as approved by her, not by you and not by a setting:

```yaml
approved:
    revision: 0
    by: product-manager
    at: 2026-10-20T19:00:00Z
    reason: yoyodyne-ifd.433.17 - approved by the Lead Product Manager, who recorded this creation as consistent with intent; ...
```

The approval names her and opens with the directing item, and it is refused
when the file is read if the revision it names is not one she recorded that
way. So a document that records rules you already gave is created approved
rather than put to you. Every other change is still yours, whatever
`approvals.brief` and `approvals.goals` say — one recorded as
`intent: fundamental`, one that says nothing, and one labelled consistent whose
record is short of the rest: recorded by another role, against a document that
is not the product's intent, or with no item named. The last of
those is said on `show` with what it is missing, so the label does not read as
ignored. What is checked is the shape of the identifier the reason opens with and
not that the tracker holds it; the reason is the record you follow to the
decision. An identifier with a digit in it, such as `yoyodyne-ifd.437.11`, counts
however the reason goes on. One with none, such as `yoyodyne-utbi`, counts where
its second part is three to eight lower-case letters and it is followed by a
colon, a spaced dash, or a closing bracket, so that a reason opening with an
ordinary hyphenated word, such as "re-worded for clarity", names no item.

Two changes are yours however they are marked, because they always change what
the goals admit: creating a goals document or the brief, and a revision of
either that adds or removes a statement under its `Goals` heading. A creation
carrying the mark says so on `list` and `show`. A revision is compared with the
document it replaces, matching goals by identifier, then by wording, then by
place, so a goal reworded where it stands is still the Lead Product Manager's;
one added or removed is put to you, and she is told which statement it was. The
independent reviewer of the run that lands any change she marked consistent is
told to test the mark against what the goals admit and refuse, and to refuse the
change where it is wrong, because that review is the only other check on her
claim.

**Your `approvals` configuration decides what is asked of you.** `approvals.brief`
and `approvals.goals` are `human` by default and `approvals.designs` is
`automatic`, deliberately rather than by inheritance: the brief and the goals are
what you state and what everything else traces back to, while a design serving an
approved goal is the architect's judgement about how, and approving each one is
the per-change gate autonomy is the absence of. Approving the goals is the one
approval that then carries weight elsewhere, because it is what work is admitted
against. `approvals.goals` covers the
non-goals with the goals, because a bound on intent nobody approved is as much
unapproved intent as a goal is, and it covers every other document filed in the
specifications directory too, whatever its kind, because everything there is
authoritative product intent. A decision record is the architect's account of
how something was decided rather than a statement of what the product should do,
so `approvals.designs` governs it as it governs a design.

Setting `approvals.brief` or `approvals.goals` to `automatic` does not hand a
document of the product's intent to the harness to confirm. Such a document is
approved by you, or by the Lead Product Manager for a change she records as
consistent with intent as above, whatever the setting says, and `yoyo artifact
list` and `show` say it is yours to approve while it waits on you, naming the
setting they set aside.

**Recording an approval gates one thing: what reaches the work queue.** An
unapproved document still loads, still governs what is downstream of it, and
stops nothing that reads it. What your approval of the goals decides is whether
work serving them is admitted without asking you — see
[what reaches the queue](#what-reaches-the-queue) below. Everywhere else, an
amendment after approval changes what is reported about the document rather than
what is allowed, and what `human` buys you is that the difference is visible — in
the document, in the listings, and in `--json`, where each artifact's `state` is
`approved`, `amended`, or `unapproved`.

### What reaches the queue

**`approvals.work_items` decides whether you are asked about every work item.**
It is `human` until you say otherwise: every item is put to you before it is
admitted to the queue. Set it to `automatic` to move that approval up to your
goals, which is what it exists for — work that traces to a goal you approved is
then admitted without a further prompt, and you are told afterwards what went in.

**It is opted in to rather than inherited**, for the reason `integration` and
`publishing` are: this is the setting that lets work reach the queue with no
person in the loop, and autonomy is something you turn on once you have the gates
to justify it rather than something a repository acquires by extending a bundle
or by upgrading the executable. The bundle states `human` at the same value the
harness default holds, so `automatic` never arrives on its own.

**Upgrading does move one thing, and it moves toward asking you.** Before this
key existed the Lead Product Manager could admit work to the backlog directly, and you
were told afterwards rather than asked; `human` refuses that direct admission, so
a project that upgrades and leaves the key alone has a Lead Product Manager that
proposes work instead of admitting it. That is the whole of the change, it is in
the direction of more consent rather than less, and the work is not lost — the
proposal is put to you, and approving it creates the item. Set `work_items` to
`automatic` to have it admit directly again, against goals you approved.

**Approval moved up a level; it did not disappear.** Three things still stop and
ask, and they are exactly what the Lead Product Manager escalates rather than
proposes: work it can attach to no goal, work it says would cut against one, and
work that fits the goals and that it judges to be against what the product is
for. A change to what the goals admit is yours to decide and reaches the queue
through nothing at all: the Lead Product Manager drafts it, and it reaches the
repository only as a [typed write you
approve](artifacts.md#writing-a-document-from-a-conversation). A rewording that
leaves them admitting and refusing the same work is the Lead Product Manager's
to record, and your approval stands through it — see [approving a
document](#approving-a-document).

**Nothing is admitted without asking until a goal is actually approved.** The
attribution has to resolve to a goal an active document states, and that
document has to be approved as it now stands. A goals document nobody approved,
one amended since you approved it — a rewording the Lead Product Manager recorded
as consistent with intent is not an amendment for this — and a repository with no
goals to check against all put the work to you instead, with the reason on the proposal. So
turning it on gets you a second ramp for free: a project that has opted in still
asks about everything until its first `yoyo artifact approve`. It is also why
`work_items: automatic` requires `approvals.goals` to be `human`: admitting work
rests on the goal it serves having been approved, and a project approving no
goals has nothing for it to rest on, so the combination is refused rather than
left to be discovered as a queue that never fills. That refusal only ever names a
key you wrote, because `automatic` is never inherited.

**Both ways work reaches the queue are governed by it.** The Lead Product Manager can
admit work to the backlog directly as well as propose it, and `human` refuses the
direct admission with a pointer at the proposal it should have made instead — a
setting that governed proposals while work arrived through the other door would
say one thing and do another. Decomposition is not admission: a role that may
only create underneath work you already admitted is building structure under a
decision that was made, and it is unaffected by either setting.

**One admission is the harness's own and is governed by neither value: the
item a red landing files.** When the [landing checks](#where-the-whole-suite-runs)
fail over a commit that every gate passed, the harness files a bug for it
directly, at priority 0, under either `work_items` setting — the operator's
standing order of 2026-09-19, that a red landing files its own item. No role
asks for it and no proposal is put to you: it is the harness reporting that
the target branch is broken, in the one form that stops the next run being cut
from it unnoticed. Its notes record that basis — filed by the harness for the
red landing of the named item and run, on the operator's standing order — and
carry the `Goal served:` line of the item whose landing went red, so the
attribution check reads it as work serving that goal rather than as work nobody
attributed. Nothing else the harness does admits work on its own account.

**`approvals.work_item_exemptions` narrows the per-item gate without lifting it.**
It is a list of classes of work this project admits without asking, whatever
`work_items` says, and it is empty until you write one:

```yaml
approvals:
  work_items: human
  work_item_exemptions:
    - diagnosis
```

There is one class. `diagnosis` is work that only looks: it reads what is already
there, says up front what it will read and stops there, and produces findings
rather than a change. It exists because "ask me about every work item" turns out
to be coarser than most operators who set it mean — being asked before something
reads the repository and writes down what it found is not what the gate was put
up for, and with no way to say so the policy stays a sentence nothing enforces.

**The class is the agent's claim about its own work, and the exemption is yours.**
A proposal or a `create` may carry `class: diagnosis`, and it means nothing at all
in a project that has not exempted that class — the Lead Product Manager is told about
a class only where you have exempted it, precisely so it is never invited to claim
one that would change nothing. What keeps the claim honest is that the exempted
class is work that changes nothing: an item claiming to be diagnosis and then
doing something else is an item whose description says what it does, under a goal
that had to resolve, in a queue you read.

**An exemption moves who is asked and never whether the work is for anything.**
Work admitted under one names a goal that *resolves* — one an active goals
document actually states — and nothing weaker. Anything short of that is put to
you exactly as it would be for work claiming no class: a goal the documents do
not state is `unresolved` and refused, and a goal nothing could check against is
`uncheckable` and asked about, because an attribution nobody could check is not
one you agreed to. What an exemption does not require is that the goal be
*approved*, which is what makes it usable by the projects that keep the human
gate. The [attribution table](#goals-and-the-work-attributed-to-them) is the same
table for exempted work as for everything else.

**What it narrows is the per-item gate and only that.** Under `work_items:
human` the exemption stands the per-item question down, and the goal has only to
resolve. Under `work_items: automatic` there is no per-item question left to
narrow: the approved goal is the whole of what admits work there, so an exempt
class clears exactly the gate every other item clears, and a goal nobody
approved — or one amended since — puts the work to you as it would anything
else. An exemption that reached past the per-item question would be a carve-out
admitting work under a goal nobody approved, which is the opposite of the
narrowing it is.

**What was admitted without asking is reported where a decision would have been.**
Each item is named with the goal it traces to and with what actually admitted it
— the approved goal, or the class you exempted — in the conversation and in
`yoyo chat --message ... --json` under `admitted`, where they are the `goal` and
`basis` fields. The two are not the same answer: under an exemption the item
still names a goal, and the goal is not what let it through. The item's own notes
record the same basis, and never that you approved the item. The conversation's
event log records an admission as its own event, so work nobody was asked about
is never readable as work somebody approved.

**Approving writes nothing but the approval.** The prose, the title, what the
document supports, and its status are untouched, so an approval can never become
a way to edit a document by another name — the document itself stays the owning
role's to change. Approval is recorded as yours rather than as a role's, because
every one of these documents is drafted by the role that owns it, and an
approval a role could record would be that role approving its own document.
Refused, rather than recorded: an approval with no reason saying how you gave it,
a second approval of a revision already approved, and approving a document that
has been superseded or retired.

### Who may change an artifact

Ownership is an authorization boundary rather than a prompt convention, so it is
in code the way the invariants' is, rather than in a persona a configuration can
weaken.

| Kind | Owner | Every other role |
| --- | --- | --- |
| `brief`, `goals`, `non-goals` | Lead Product Manager | Asks questions and [proposes amendments](#proposing-a-change-to-a-document-you-do-not-own) |
| `design`, `specification`, `decision`, `part` | Architect | Identifies risks, asks questions, and [proposes amendments](#proposing-a-change-to-a-document-you-do-not-own); a developer whose change makes a part description untrue corrects it in that change, all but its rules ([part descriptions](artifacts.md#part-descriptions)) |

The development manager appears in neither row, because it owns no repository
document: its decomposition is Beads work rather than Markdown. Nothing here
constrains **you**. The boundary is between agent roles, and the operator directs
any of them.

It holds in two places, and both are live.

**Writing.** The package that writes an artifact refuses a role that does not own
the kind, on creating, amending, superseding, and retiring one, and records the
role that did in the revision log. That is the path a document written from a
conversation takes: the owning role emits a typed action, and the harness
confirms it under the document's approval policy or asks you where that policy
is not automatic. Either way the write is checked against this boundary under
that role's authority — see [writing a document from a
conversation](artifacts.md#writing-a-document-from-a-conversation). A role that
names a kind it does not own, or a home its kind is not filed in, is refused
before anything is confirmed and before you are asked about it. There is still no `yoyo artifact create`: a
command would need the document's prose typed at a shell, which is the
transcription the typed action exists to end.

**Reading.** A document whose header records a change by a role that does
not own it is **reported every time the artifacts are loaded**, as an
`unauthorized-revision` beside the [broken relationships](#traceability-references-and-orphans),
naming the file and which entries crossed: the `changed` line of a short header,
or every entry of a header in the older long form. It is the half that catches a
hand-edited header, wherever it came from.

It reports rather than refuses, deliberately. Refusing would drop the document
out of the set, report everything that referred to it as naming something nobody
wrote, and leave a file that could neither load nor be corrected. So the
document keeps loading, keeps governing, and stays amendable by its owner. The
report stands until the owner's next write, which records the owner on the
`changed` line; the crossing itself stays in the file's Git history.

**A third place, and the one that catches an editor.** Both halves above are
about the document — who wrote it, and what its log says. Neither notices a
developer that simply opens the file. That is what the protected-path gate below
is for, and it is why an agent with an editor in its worktree is no longer the
open case it was: the edit is refused before anybody reviews it, whatever the
revision log does or does not say about it.

### Protected paths in a developer's change

The documents above are upstream of every change a developer makes. A developer
that edits one is redefining what its own work is measured against, and reading
the diff does not tell that from a legitimate edit — both are a file that
changed. So these paths are **default-deny for a developer's diff**:

| Protected | Setting it follows |
| --- | --- |
| `.yoyodyne/` | fixed; the configuration directory |
| `docs/product/` | `product.specifications` |
| `docs/designs/` | `product.designs` |
| `docs/decisions/` | `product.decisions` |
| `docs/decisions/invariants/` | `product.invariants` |

The set follows your configuration rather than the default layout: a project
that keeps its designs elsewhere has not thereby made them a developer's to
rewrite.

**The tracker's export is refused the same way.** A worktree is given your
checkout's own `.beads/issues.jsonl` and that copy is
[held out of the run's change](guides/work/running-an-item.md) with Git's skip-worktree bit — which
lives in the worktree's index under `.git`, a directory the developer's sandbox
grants writes to. One `git update-index --no-skip-worktree` inside the run would
turn the refreshed export into a modification the harness commits, promotes, and
conflicts every other run against, so the export joins this gate: a diff
containing it is refused, and the refusal names what the file is and how it got
there rather than only the path. The paths refused are the exports the harness
refreshes, so the two never drift apart.

**How it behaves.** The gate runs in front of the deterministic checks, on every
attempt, over every path the change touches — tracked, untracked, and both sides
of a move. A change that touches one of these paths without a grant is refused
and handed back to the same developer inside the same repair loop a failing check
uses, spending from the same budget, and the refusal names how a grant is made.
Where the product [reports to Slack](guides/slack/slack-setup.md), each refusal handed back
is also said in the item's thread, in the developer's voice, naming the refused
paths, what the item grants, and the grant line that would admit them — so a
repair round spent on it is a round with a stated reason rather than one only
the item's notes explain. A refusal that finds the budget already spent buys no
round, and the blocker line that ends the run is what names its paths.
No reviewer is asked about it: the class of finding this replaces used to cost an
Opus review cycle to reach, and it costs a string comparison here. A run whose
repair budget is spent still refusing is blocked on the work item, with the
refused paths and the item's grants both named, because which of the two is wrong
is a person's decision.

**Granting a path.** An exception is declared in the work item's text, on a line
beginning with the marker:

```text
Protected-path grant: docs/designs/v1-harness-design.md
```

Several paths on one line are separated by commas or spaces, and several such
lines are read together. A grant naming a file admits that file alone; a grant
naming a directory admits what is inside it. A grant of the repository root is
not a grant, and prose that merely discusses these paths grants nothing — the
marker has to begin the line, which is why it is an unlovely token rather than a
phrase an item could produce by accident.

**Which fields count, and why it is not "whoever wrote it".** A grant is read
from the item's **title, description, design guidance, and acceptance criteria**,
and **not from its notes**. The gate does not ask who typed a grant — it cannot,
because the tracker records no authorship the harness could check. What it relies
on instead is *when*: those four fields exist before the run starts and no part of
the harness writes to them, so a grant in one of them predates the change it
admits. The notes are the opposite — the harness appends each run's own record
there, including the reviewer's summary and findings — so a grant read from the
notes could be an agent's own prose, admitted to the next run of the same item.
That is the case this gate exists to stop, so the notes do not count.

The practical consequence: **a grant written into the notes silently does not
count.** A run refused despite an item that plainly names the path is usually
this. Both the refusal and the blocker name the fields a grant is read from.

**The paths a grant does not reach.** A grant is an exception to *this harness's*
default-deny, and to nothing else's — and one directory of this harness's own
is beyond it too, below. Claude Code refuses an agent's writes to its own
settings files above anything yoyodyne permits — the editing tools are denied
there however the run is configured, and the shell sandbox names the file and
cannot be disabled by policy — so an item that grants one of them has admitted
work no run can do, and the run discovers that by spending its repair budget
against it. One item spent three rounds there before this was recorded anywhere.

| Beyond any grant | Refused by |
| --- | --- |
| `.claude/settings.json` | Claude Code |
| `.claude/settings.local.json` | Claude Code |
| `.yoyodyne/roles/` | Yoyodyne, absolutely |

So the harness refuses a creation, an update, or a proposal whose text grants one
of these, and the refusal names who refuses it: what is wrong is not the item's
judgement about the path, but that the change is a person's to make by hand
rather than a run's to be given. Only the marker is refused — prose that names
one of these files grants nothing and admits fine, which is what lets an item
*about* this boundary exist at all.

**The role definitions are refused by this harness itself, and for a reason of
its own.** A role definition says what a role may do, so a run that could write
one could widen its own authority — the one thing
`configuration-never-grants-authority` forbids. The rest of `.yoyodyne/` is
default-deny with the item as the way out; this directory has no way out at
all, decided change or not
([configurable workflows](designs/configurable-workflows.md#the-authority-model)).
A grant naming `.yoyodyne/roles` or anything inside it is refused at the same
three doors and by the run before it claims the item, and a change touching the
directory is refused by the diff gate **whatever the item grants** — a grant of
`.yoyodyne`, which is still how an item admits the rest of the configuration,
does not reach inside it. The comparison folds case, because on a
case-insensitive filesystem `.yoyodyne/Roles/` is the same directory. A person
changes a role definition by hand, and the operator's activation is what makes
it effective.

**And once more, where all four fields are read.** Those three doors carry an
item's title and description; a grant is honoured from its design guidance and
acceptance criteria too, and nothing in the harness writes either of those — they
reach an item through the tracker's own command. So the run asks the same
question itself, over all four fields, before the item is claimed: a run that
would start on such an item refuses to start, which is the same refusal one step
later and still before a single repair round is spent. That is also what covers
an item admitted before this gate existed. The developer contract names the same
paths for the case no gate can catch — an item that describes the work without
granting anything, whose developer would otherwise spend attempts looking for a
way in.

The provider rows are short and evidenced rather than a guess at everything a
provider's sandbox refuses: an entry refuses work at admission, so a path added on
suspicion costs items nobody needed to refuse. They grow the same way they started —
something meets the wall and reports it. The role-definitions row is not one of
them: it is this harness's own refusal, decided in the design rather than met by a
run, and it is absolute by that decision.

**A done-condition is never written against one of these homes.** The gate
above refuses a diff; what it cannot refuse is an item whose *done-condition*
lives in a document the run may not write — "the design's query list marks the
query as existing", "reconcile the design document's `yoyo status` entry", "her
ruling is recorded on the design". Such a condition is one no diff can meet, and
a run handed it lands what it can and parks on the rest. Three items did that in
one week (`yoyodyne-ifd.141.1`, `.63`, and `.68.25` before them), each caught by
the reviewer after the run had spent itself, each fixed afterwards by the
architect amending the document through the governed path. So the check is made
where the item is written: a creation, an update that rewrites the description,
or a proposal whose "Done means" clauses or acceptance criteria name a document
the product, designs, decisions, or invariants homes own — by the path of a file
in one of them, or by its name as below — is refused unless the item grants that path,
with the clause quoted and both fixes named: take the clause out and say the
document's owner amends it through the governed path once the run's summary
names what there is to record, or, where the change behind it is already
decided, carry the grant. Only the done-conditions are read — the whole of the
acceptance criteria, and in the description the sentences from a "Done means"
(or "Done:", "done when") to the end of their paragraph — because an item cites
these documents in nearly every description, as the design it builds against or
the ruling it obeys, and a citation is not a condition. A document is named by
its path, or by a phrase whose subject is the document itself: its id, however
the prose joins the words, with the noun `design`, `document`, `decision`, or
`record` beside it ("the machine-home design", "the program manager's design"),
or an id that ends in such a word, or in `goals` or `rules`, on its own ("the
slack-reporting design" names `docs/designs/slack-reporting-design.md`, and
"the v1 goals" names `docs/product/goals/v1-goals.md`). A plural or a verb
after an id is not the document: "the program manager records its lane report"
is the role acting. A design's name used as ordinary
words inside a phrase about something else is not the design: "the machine-home
project directory" is a folder, "no program manager is configured" is the role,
and a file of the design's name written without the home's path is a file
somewhere else. A path names a document only where it names a file in a home: a
home's own path, or a folder inside one, is mentioned as often as a rule about
where changes land as a place the run writes, and is not refused. A one-word id
such as `brief` is left to the path, and an invariant is named by its path only.
A done-condition saying a design is
recorded, published, or ratified is still refused on an item naming no
executor, whichever document it names. The run asks the same
question of the item it is handed, over the acceptance criteria as well, before
it claims the item, and refuses to start rather than parking on the condition
afterwards — which is what covers an item whose criteria were written with the
tracker's own command, and an item admitted before this existed. Neither check
reaches `.claude/settings.json`, `.claude/settings.local.json`, or
`.yoyodyne/roles/`, which stay beyond any grant as above. [How work flows](guides/work/running-an-item.md#what-an-item-may-ask-of-a-run)
states the rule from the item's side.

**The configuration directory is read the same way, by path alone.** A
done-condition that names a file under `.yoyodyne/` — `.yoyodyne/config.yaml`
— is refused unless the item carries a `Protected-path grant:` line covering it
(the file, or a directory around it), because a run's edit there is refused and
reverted and every repair attempt goes on it. The fixes are the grant, where the
change is already decided, or an executor naming the conversation of the role
whose work the change is, which keeps the item from ever being selected for a run.
Naming the directory itself or a folder inside it names no file and is not read,
and the role definitions under `.yoyodyne/roles/` stay beyond every grant: they
are refused exactly as before.

**What a grant does not do.** It admits the path; it does not decide what is
written into it. The legitimate use of the exception is recording a change
somebody already decided — an approved amendment, an operator's decision — never
delegating the deciding, so a grant should name that decision, and the reviewer
is instructed to look for it: a granted path whose item names no decided change
behind the grant is a finding at major severity or higher. The gate is a string
comparison and cannot ask this question; the reviewer can, which is why the two
halves sit where they do. A branch review is not asked it at all, because it
reads commits rather than the items their grants live in.

Nothing any agent produces during a run grants a path. A developer that
genuinely needs one says so in its summary and
[proposes the change](#proposing-a-change-to-a-document-you-do-not-own); the
grant goes into the item, which is not a developer's to write. Which role
maintains an item's text is a question about the fixed set of roles rather than
about this gate, and this document does not answer it.

### Proposing a change to a document you do not own

A role that may not edit a document and has no way to say it is wrong has two
moves left, and both are bad: build against intent it believes is wrong, or edit
the document anyway. So there is a third: one block, in the contract, carried by
every role that has it. Today that is the developer, which is the role that meets
the boundary while implementing against a document — a developer that finds the
design contradicts the goal it serves ends its reply with it:

````text
```yoyodyne-amendment
{"proposals":[{"artifact":"v1-design","change":"say which of the two orderings holds","why":"the work item cannot be implemented against both"}]}
```
````

The harness resolves the document to its kind and its kind to its owner, so who
is being asked follows from the document rather than from anything the agent
claims. A proposal naming a document nobody records is refused, because there is
no owner to decide a change to a document that does not exist, and a proposal
from the role that already owns the document is refused too: that role amends
it. **The refusal reaches you, and it reaches the agent that wrote it on that
agent's next invocation in the same run, if there is one.** It is named on the
run's outcome beside the proposals that were kept, and it is carried on the run's
own state, tagged with the role that proposed it, so that role's next invocation
on the run — a repair attempt, a continuation triage granted, the re-ask an
interim reply earns — opens with it in the harness's own words: nothing was
recorded, nobody was asked, do not describe the proposal as raised, take the
claim back out of anything already written, and propose it again if it is still
worth proposing. That role's next reply spends it, so an agent is told once, and
a refusal is only ever shown to the role that earned it. Since the developer is
the only role carrying the block today, the developer is the only role that earns
one.

The condition is the whole of it, and it is worth reading plainly: **a
developer invoked once, whose only reply carried the refused block, is never
told.** The harness cannot read a proposal before the reply that carries it, and
a run whose one attempt succeeds asks that developer nothing afterwards, so the
refusal is on the run for you alone. What covers that case is the contract rather
than the carry-back — every developer is told in advance that writing the block
is not the proposal being recorded, that the harness can only answer afterwards,
and that nothing it writes may therefore assert a proposal has been raised. The
carry-back is what repairs a claim the contract did not stop; the contract is
what stops it where nothing can carry anything back. The artifact ids are what
`yoyo artifact list` prints.

**Nothing an unapproved proposal contains reaches the document, and neither does
anything an approved one contains.** A proposal carries what should become true
and why, never replacement prose — the size bound on it is what keeps it an
argument rather than an edit waiting to be pasted. Approving records that the
owner's authority came down in favour of the change; the change itself is then
made by the owner, in the document, in a revision recorded under that role.

Like a report, a proposal costs its run nothing: the run integrates exactly as it
would have, and a proposal the harness cannot read or cannot keep is named on the
outcome rather than failing the attempt it arrived with. It is durable in the
same place and for the same reason — the run that argued the design was wrong is
finished and cleaned up long before anybody decides what to do about it.

**What could not be kept is durable too**, on the run's record rather than only
on the outcome `yoyo run` prints. Every proposal the harness could not read or
record, and every report it could not read or collect, is written onto the run's
state in the harness's own words — `amendment_problem` and `report_problem`, the
same two fields the outcome carries — and `yoyo status <beads-id>` prints each
under the run as `proposal not kept:` and `report not kept:`. They were for a
long time on the outcome alone, which is printed once by the process that made
it and gone with it, so a proposal that was refused, or that was made on a run
whose process died before it reported, read afterwards exactly as one never
made: one run's three lost proposals went unnoticed for four runs on that
account, and could no longer be diagnosed when they were. Nothing spends these
— the carried refusal above is emptied by the developer's next reply, and the
record stays for whoever audits later.

```sh
yoyo amendment list                       # what is waiting to be decided
yoyo amendment list --owner architect     # one owner's queue
yoyo amendment show <id>                  # one proposal and what became of it
yoyo amendment approve <id> --reason ...  # record the change as authorized
yoyo amendment decline <id> --reason ...  # turn it down, keeping why
```

**The role that owns the document decides it.** Proposals against the
designs, the specifications, and the decision records are carried into the
architect's conversation, and proposals against the documents in the product
home into the Lead Product Manager's, and each decides the ones against its own
documents with the `amendment` action in its tracker block — `approve` or
`decline`, with the reason. The harness writes that decision onto the proposal
exactly as `yoyo amendment approve` or `decline` would, under the owner's
authority, with the owner named as the one who decided and the conversation it
decided in; it refuses a decision on a document the role does not own. You are
told afterwards — the decision is said in the thread of the work that raised
the proposal — and are not asked. An owner may write its own documents, which
is how an approved change is made: it writes the revision as a typed action,
confirmation follows the document's policy, and the harness performs the write
— see [writing a document from a
conversation](artifacts.md#writing-a-document-from-a-conversation).

**What stays yours is a change of fundamental intent.** A proposal against the
brief or the goals is the operator's to decide unless it says
it is consistent with what they intend — the proposer marks it with `"intent":
"consistent"` or `"fundamental"`, and one that says nothing stays yours, because
the default is the operator's and it takes a recorded claim to move off it. The
Lead Product Manager is refused a decision on one of those and argues it for you
instead. Every proposal says, wherever it is listed, whether its owner or you
decide it. `yoyo amendment` still decides any proposal nobody has decided yet,
which is how you override an owner — the same override path `yoyo invariant`
documents — and the record says you exercised the owner's authority rather
than that the owner answered. A decline keeps the reason it was turned down
with, because a proposal refused silently is one the same argument arrives to
make again.

The argument is made on a cadence as well as when you open the conversation: a
[recurring task](#working-the-amendment-queue-on-a-cadence) wakes the owner
with the undecided proposals, oldest first and bounded. It decides the ones
that are its own, and records what it recommends on the ones you decide —
approve, decline, or merge with another, with the reason — as one batch on the
firing's report, which is sent to you once as one decision list and named on
`yoyo status` until you have decided it.

The reviewer is deliberately not given this block. What it finds wrong with a
change is a finding, which decides whether the change is repaired; a reviewer
that could also propose amendments would have two ways to say one thing. The
Lead Product Manager raises what it cannot place under a goal as a concern, which
stops and asks you, for the same reason.

A developer that could not be talked out of its argument makes it again on every
repair attempt, and the second and later copies within one run are dropped: one
disagreement is one proposal, rather than one per attempt for whoever decides to
answer several times over. Two proposals count as the same argument when they
ask for the same change to the same document; restating the reasoning does not
make a new one, and **neither does rewording what is asked for**. A developer
handed a repair writes its block again rather than copying the one before it, so
one argument arrives spelled two ways, and a comparison that read the wording
literally put both of them in front of whoever decides.

What is compared is the share of content words the two changes have in common,
with the function words dropped — those are what any two English sentences share
whatever they say, so leaving them in narrows the very gap this is reading.
Different documents are never one argument however alike the two read, because
they are decided by different owners. The boundary is measured rather than
picked: on the five proposals one run made about one design, the two pairs the
architect decided as one argument each score 0.47 and 0.97, and the closest pair
the architect decided as two — the same fact asked for in two different sections
— scores 0.28. It sits at 0.4, nearer the duplicates than the midpoint, because
the two errors do not cost the same: a restatement that gets through costs its
owner a second copy of an argument they are already reading, and two arguments
folded into one cost the second of them its decision, silently. Those five
proposals are quoted in the test beside the comparison, so moving the boundary
fails there rather than in an owner's queue.

What it reaches is one run, in whichever process continues it. Every proposal
the run's agents make is written onto the run's own state as `amendments`: each
one raised, with the id it was recorded under, and each one dropped as a
restatement, with the id of the raised proposal it was folded into and the
likeness it was folded on. That record is the memory the next proposal is
compared against, so a run continued in a second process — by a usage-limit
pause that exited on its in-process bound, or by a repair triage re-entering it —
reads it back and folds a restatement made there exactly as the first process
would have. It is also the only record a drop has: a dropped proposal reaches
neither the amendment log nor `amendment_problem`, so a pair the boundary folded
wrongly would otherwise lose its second argument with nothing anybody could
find. `yoyo status <beads-id>` prints each drop under the run as
`restatement dropped:`, naming the document, the proposal it was folded into,
the likeness, and the change as it was written, and `--json` carries the whole
list. The record holds 32 proposals; past that a restatement is raised rather
than dropped, because a drop the record cannot hold is exactly the lost argument
it exists to prevent. Nothing compares a proposal against one an earlier run
raised.

**This is a second proposal path rather than a reuse of the one the conversation
already has**, and that is worth knowing because it was not the first choice. The
Lead Product Manager's work-item proposals live in the conversation that raised them,
in memory, decided inside a turn. A proposed amendment has to survive the run
that raised it, is addressed to an owning role rather than to you alone, and is
decided from the command line days later — so what carries over is the shape
(propose, never defer an edit, decide explicitly, record the decision) rather
than the code. The cost is two vocabularies for one idea: a proposal in the
conversation is a work item, and a proposal in `yoyo amendment` is a change to a
document. Consolidating them is not done.

### Traceability: references and orphans

Identity makes a relationship expressible; it does not make it true. So the
chain is validated across the whole set every time the artifacts are loaded, and
what it finds is **reported, never refused** — the opposite of how a document
with no usable identity is handled, and for the same reason a malformed
specification is still read. A broken relationship is a thing to correct, not a
reason to lose a document somebody wrote. What each document's revision log says
about who changed it is reported in the same place and for the same reason, so
one listing says everything that is wrong with the documents that loaded.

| Reported as | What it is |
| --- | --- |
| `dangling-reference` | A `supports` entry naming an id no artifact answers to. Both ends are named: the file the reference is written in, and the id it names. If that id belongs to a file that is in an artifact home and was refused, the report says so and names it, rather than reading as a document nobody wrote. |
| `orphan` | An artifact that nothing connects back to the brief. Following `supports` upstream from it — through as many artifacts as the chain runs — arrives at no `brief`. |
| `unauthorized-revision` | A revision recorded under a role that does not [own the document](#who-may-change-an-artifact). Reported once per document, naming which entries crossed, because opening the file and deciding is one job however many there are. |

Two kinds are never orphans. The **brief** is the root, so nothing is upstream
of it. A **decision** record says how the product is built rather than what it
is for: it is taken in service of the goals without being a statement of intent
downstream of them. Everything else — goals, non-goals, designs, and
specifications — has to trace to the brief.

Only references that resolve are followed, so a reference that names nothing is
reported once as the broken name it is rather than guessed at. Nothing is
followed twice, so two artifacts that support each other are reported as
reaching nothing rather than sending the check round in a circle. A repository
with no `brief` recorded at all is told that, once per document, instead of
being told that each of its documents is separately unconnected.

An artifact that is `superseded` or `retired` still answers to its id and still
holds its place in the chain. The record of what was intended is what makes a
later change traceable, so a design that traces through a goal since replaced is
not an orphan.

```sh
yoyo artifact list   # broken relationships go to stderr beside the listing
yoyo artifact show v1-goals   # and what is wrong with one document, for that one
yoyo artifact check   # the same reading with an exit code, for after you edit one
```

`--kind` narrows the listing and not the reporting: the chain runs between
kinds, and a listing narrowed to the goals would otherwise hide the design that
names one of them and resolves to nothing.

`check` is the one of the three that refuses. It reads every governed document —
the artifacts, the goals stated in them, the invariants, the index at the door of
each home, and the Markdown links written in any file a developer's change may
not touch — and exits 1 on a defect in any of them, naming the file, the role
that owns it, and the command that reaches that role. It exists because these
documents live in directories every developer's diff refuses, so a defect in one
is nobody's to fix but the owner's: the checks that read them during a run
escalate what they find instead of failing, and this is where it fails. Run it
after you edit one of these documents; nothing else you run will go red on what
you wrote. A broken link written anywhere else is a developer's, and it fails in
the check that found it rather than here.

### Goals, and the work attributed to them

The chain's last link runs from a work item to a goal, and a work item is in the
tracker rather than in an artifact home. So the goals themselves are read out of
the goals artifacts: **every entry under a goals document's `Goals` heading is a
goal work can be attributed to**, and an attribution resolves by naming that
goal's stable identity.

**A goal's identity is written in square brackets at the start of its entry** —
`- [traceable-chain] Maintain a traceable chain ...` — and is lower-case
letters, digits, and single hyphens between them. It is assigned once, never
reused, and unchanged by every re-wording of the sentence beside it. The words
are what a reader reads and what a work item displays; they are not what the
match depends on, so amending a goal orphans no item attributed by identity and
refuses no admission that names the identity. Brackets holding anything else —
a phrase with spaces, a path, a Markdown link — are prose, and an entry carrying
them states no identity rather than a malformed one.

**A goal that states no identity is matched on its words**, with case,
surrounding and repeated whitespace, and trailing sentence punctuation folded.
That is the older arrangement, it still resolves, and it is the one a re-wording
breaks. So is an admission that quotes a goal's earlier wording and names no
identity: the words are the whole of what it gave, and they match nothing.
`yoyo goals list` says which goals carry no identity, `yoyo goals attribution`
says which work items still match that way, and `yoyo goals reattribute` moves
those items onto the identity where the goal has one.

**An identity two active goals carry picks out neither.** It is reported by
`yoyo goals list` on stderr, carried into `yoyo release`'s goals check, and work
naming it is refused until one of the documents is corrected — choosing between
them would be exactly the guess identity exists to remove.

Only a `goals` artifact is read this way. A brief or a design with a `Goals`
heading of its own states no goals work may be attributed to — the goals are the
Lead Product Manager's document, and reading intent out of anything with the right
heading is how a design comes to authorize its own work.

The `Goals` heading is the heading whose **whole text** is `Goals`, at any
level. A title that merely opens with the word — `# Goals for V1` — is a title,
and a document with no such heading states no goals and is reported as stating
none. The exactness is load-bearing rather than pedantic: a title read as the
section opens the goals at the document's top level, and nothing written below
it can then end them by level, so everything in the file becomes something work
may be admitted under.

Each goal is one top-level list entry under that heading, and its statement is
**that entry's opening paragraph, rejoined onto one line**. Markdown is normally
hard-wrapped, so a goal written across several lines is the ordinary case: the
lines that continue it are joined with a single space, and the goal is recorded
whole rather than as its first line. The statement ends at the first thing that
is not more of the same sentence — a blank line, an unindented line, a nested
list entry, or the emphasized `*Supports: ...*` trailer naming what the goal
serves upstream. A trailer is recognised by the emphasis it **opens** with
rather than by where that emphasis closes, so a trailer hard-wrapped across
lines ends the statement exactly as a one-line trailer does; a line that opens
with an emphasized phrase and then carries on in plain text is the rest of a
wrapped sentence, and continues the statement. Everything after the statement
ends describes the goal rather than being part of it or being another, and a
heading below the
`Goals` heading divides the goals rather than ending them. The section ends at
the next heading at the same level or above, **or at any heading stating what
the product will not do** — a `Non-goals` heading ends it wherever it is
written, including nested inside it, so a document that files its non-goals
under its goals rather than beside them is read as ending the goals there rather
than as stating more of them. Attributing work to a non-goal is worse than
attributing it to nothing, so that bound does not depend on how the document was
nested.

**A wrapped goal is recorded whole and reported anyway.** Rejoining is what
closed the silent truncation that recorded only a goal's first line, so nothing
is refused over a wrap and work naming the whole statement still resolves. What
`yoyo goals list` says on stderr about one is that the rejoining is a reading of
the file rather than something the file states: the words an attribution has to
match exist only once the wrap is put back together, and an indent, or a wrapped
line that reads as the `Supports:` trailer, changes the recorded goal without
changing a word of it. A goal written on one physical line cannot be changed that
way, which is why the convention is worth holding rather than merely tolerating
the wrap. Only a goal in a document that still applies is reported, for the same
reason a broken link upstream is only reported for one: a goal in a superseded
document is not one work can name.

| Reported as | What it is | What it means for the work |
| --- | --- | --- |
| `attributed` | Names a goal an active goals artifact states. | The chain holds. |
| `unresolved` | Names something no active goals artifact states. | A claim that is wrong. Admission is refused, and an item already carrying one is reported for correction. |
| `unattributed` | Names no goal at all, and the tracker witnesses none was ever written. | Work admitted before this check existed. Grandfathered: reported, never refused, and nothing stops it running. |
| `lost` | Names no goal, on an item the tracker witnesses one was written onto. | A record that was destroyed rather than never made. Reported and failed. Where the witness kept the words, they are quoted and putting them back is a restoration rather than a fresh judgement; where it kept only that a goal was written, the words have to be recovered from outside the tracker. |
| `uncheckable` | The repository records no active goal, or the goals could not be read. | Nothing was checked, and it is said so rather than reported either way. Admitting work without asking is refused here, because an attribution nobody could check is not one the operator agreed to; the work is proposed instead and they decide, which is how a repository with no goals yet files the work of writing them. |

An identity that no active goal carries is `unresolved` and says so about the
identity, rather than falling back to the wording beside it: an item names one
goal, and reading its words as a second opinion would be the prose key coming
back in through the failure path. Where the match is on wording, nothing beyond
the folding above is guessed at — a paraphrase is `unresolved` with the goals
documents named, because deciding it was near enough is the inference a resolved
attribution exists to replace.

An attribution is written on the item as a `Goal served:` line — by the creation
that admitted the work, or by an `attribute` action afterwards, appended to what
the item already records rather than replacing it. The newest such line is the
item's current claim, so the goal an item was admitted under is never rewritten
and the record of how it came to be attributed survives. The line names the
goal's identity where the goal has one, and carries the words the document
states beside it for reading:
`Goal served: [traceable-chain] Maintain a traceable chain ...`. What the
harness never does is invent an identity: a goal that carries none is written
down in the words it was named by.

Every write that puts a goal into an item's notes also records that goal in the
tracker's own metadata for the item, under `yoyodyne_goal_recorded`. It exists
because the notes are what gets destroyed: `yoyo` only ever appends to them, but
anything else with the tracker's command line can replace them wholesale, and it
has. Six items lost the goal they were created under that way and read
afterwards exactly like work admitted before the check existed, which is the one
state nothing fails on. The witness is outside the reach of the write that does
the damage, so it survives to say both that an attribution was destroyed and
which one.

The notes stay the record. What an item serves is resolved from them and only
from them, and the copy in the metadata is never read as an answer — an
attribution the notes lost and the metadata answered for would report as intact
while the item stayed empty, which is the same silence arrived at from the other
side. The copy says what to put back, and putting it back is a `Goal served:`
line written onto the item like any other. A goal longer than a goals document
may state is witnessed without its words rather than stored cut in half.

**The witness covers a goal only from the moment it is written.** An attribution
made before this existed carries none, so replacing its notes reads as work
nobody ever attributed and does not fail the audit. `yoyo goals witness` closes
that gap: it records, on every work item whose notes state a goal and which
carries no witness, the goal those notes already state. It writes no attribution
and decides nothing — the statement is the item's own, copied to where a careless
writer cannot reach it — and it is worth running once after upgrading, and again
after any bulk import of work attributed elsewhere. It sweeps every status the
tracker holds rather than the queue, because the command that destroys an
attribution reaches a claimed or closed item just as easily, and most of the
losses on record were on items that had already closed.

**The audit reads as far as the sweep does.** `attribution` walks every status
the tracker holds — `open`, `in_progress`, `blocked`, and `closed` — so a
witnessed loss is a `lost` state it reports and exits non-zero for wherever the
item sits. It read the backlog alone until yoyodyne-ifd.276, and what that cost
is the reason it does not now: nine of the twelve recorded losses were on closed
items, so the slice the audit could not see is the slice the losses were actually
in, and two diagnoses of the same destruction were made wrong against a report
that said nothing about them. `--scope=queue` reads `open` and `blocked` alone
for the narrower question, and either way the report opens with the statuses it
read and the ones it did not.

**`yoyo goals reattribute` moves an attribution off the wording.** An
attribution recorded before goals carried identities names the words, and the
words are what the next amendment changes. It resolves what each item recorded
against the goals as they now stand and appends the same goal named by its
identity, deciding nothing about what any work is for. An item whose recorded
goal resolves to nothing, or whose goal carries no identity yet, is reported and
left exactly as it was rather than guessed at — the first is a claim somebody has
to correct and the second is a document somebody has to amend — and the command
exits non-zero while any item is left behind. `--dry-run` reports the same thing
and writes nothing, which is worth reading before a run over a live backlog. Like
the sweep it walks every status the tracker holds.

**`yoyo goals origins` backfills where older work came from.** Every admission
now records who asked for the work, and on whose behalf, as fields on the item in
the same write as the admission: the operator, a role's report (with the report
and the role that filed it), a role's own recurring pass, or the harness itself,
and the directive the work answers where there is one. An item admitted before
that reads as origin unknown. This sets those fields on such an item from what its
own notes already state — the role that admitted it, and the report or directive
it was admitted from — and from nothing else. The notes never said whether the
operator or a sweep asked, so an item citing neither a report nor a directive is
left unknown rather than guessed at, as is one whose notes name more than one of
anything; an item that already records an origin is never rewritten. `--dry-run`
reports what would be set and writes nothing.

`yoyo goals guard` is the same loss stopped rather than reported. Wired as a
`PreToolUse` hook on `Bash`, it reads the command an agent session is about to
run and refuses every recognized `bd update <id> --notes` replacement, even
one carrying a `Goal served:` line. An item's notes are append-only: preserve
every earlier note and add a correction with `--append-notes`. It decides from
the command line alone and never reads the item or opens the tracker. It
also refuses `bd update <id> --status=...` with no `--append-notes` on the same
command: a status set with no note saying what moved it is the other silent
rewrite, the one that on 2026-09-18 reopened two items closed on confirmed merges
and released two escalations with nothing on any of them saying so. The
direction of a move is not readable from the line, so a note is asked for on
every status set there; `--claim` is not a status set and passes. The
harness gives it to every developer run it makes on the Claude Code backend,
which is the backend that passes the hook; any other agent session is covered
only by wiring the same command into that session's own hooks. It is passed to
the provider rather than enforced by the harness, so where the hook does not fire
the command runs as it did before and nothing reports that it did.

```sh
yoyo goals list          # the goals work may be attributed to, their identities, and where each is stated
yoyo goals attribution   # what each work item the tracker holds says it is for
yoyo goals witness       # witness the goals already recorded on work items
yoyo goals reattribute   # move an attribution off the wording and onto the goal's identity
yoyo goals origins       # record who asked for work admitted before admissions recorded it, from its notes
yoyo goals guard         # refuse wholesale notes replacement or a status set with no note
```

`attribution` exits non-zero for an item whose attribution is `unresolved` or
`lost`, and zero for one with none. That asymmetry is the decision, not an
oversight: an item admitted before goals were checked is somebody's to attribute,
and a rule that failed every one of them would stop a backlog to close a gap that
has cost nothing yet. An item that lost the goal it recorded fails for the
opposite reason — it passed the check, and what is wrong is that the record of it
was written over. Attributing one is a judgement about what the work is for, so it
is the Lead Product Manager's to make in conversation and there is no command here that
makes it.

Work that has closed is held to one half of that rule. `lost` fails there like
anywhere else, because the record was destroyed and the witness holds the words
to put back. `unresolved` is counted and named on closed work and does not fail:
the item named what the goals stated when it was admitted, the work is finished,
and the ordinary way it stops resolving is a goal reworded afterwards — which is
what `yoyo stale` reports rather than a claim anybody can now correct. Both halves
are printed in the report, so neither is a rule to be inferred from an exit code.

That leaves a pass still owed. When the check arrived, Yoyodyne's own backlog
carried one attribution across seventeen open items, and **the rest are still to
be attributed**: until they are, `yoyo goals attribution` reports most of the
queue as naming no goal, and that is the queue's real state rather than a
reporting artefact. Grandfathering is what keeps the work running while the pass
is outstanding; it is not a substitute for making it. The pass is made by the
Lead Product Manager in conversation, working from `yoyo goals attribution` and using
the `attribute` action on each item — which appends, so nothing already recorded
is lost.

### What a change upstream leaves stale

A goal can be amended while the designs that serve it and the work admitted
under its old wording carry on unchanged. The amendment is somebody exercising
authority over their own document; the silence after it is the problem, and
`yoyo stale` ends it.

```sh
yoyo stale          # what a change upstream left unanswered downstream
yoyo stale --json   # machine-readable
```

| Reported as | What it is |
| --- | --- |
| a document | An artifact something upstream of it — through `supports`, as far as the chain runs — changed after the artifact itself was last revised. |
| open work | An admitted item whose goals document, or anything upstream of it, changed after the item was admitted. |
| a contradiction | Two active documents of the product's intent that say opposite things, both named: two active briefs; one statement one document states as a goal and another rules out as a non-goal, matched by the goal's identity where both carry one and otherwise by the words; or one goal identity two documents give to different goals. |

A contradiction is reported only where the documents' own structure makes it
readable — whether two paragraphs mean opposite things is a reading for a person
or the owning role, and a guess at it would be a report nobody could trust. Like
the rest, it refuses nothing and `yoyo stale` still exits zero: which document is
right is the owner's decision. `yoyo conformance` carries each one as a note on
its staleness survey.

A change is an `amended`, `superseded`, or `retired` revision. A `created` one is
not: a document that did not exist cannot be what anybody was working from. Each
report names the document that changed, when, the role whose authority it
happened under, and the reason it recorded — a rewording and a reversal of
intent are the same event without the reason.

Two things are never reported. An artifact that is itself `superseded` or
`retired` stated what was intended and stopped, so it is not asked to answer for
what happened upstream afterwards. An item naming no goal, or one the goals do
not state, has no reference to follow at all; that is a gap in the chain, and it
is [reported where attributions are](#goals-and-the-work-attributed-to-them)
rather than restated here. The counts say how many admitted items were judged
and how many were not, so what this could not answer for is never silence.

**Nothing is stored.** Staleness is a comparison over records that already
exist — each artifact's header, and the tracker's record of when an item
was admitted — rather than a mark somebody writes. A header in the short form
keeps its latest amendment on its `amended` or `changed` line, and when the
document last said something on its `changed` line, so it is reported exactly
as a header listing every revision was. Where an upstream document changed more
than once since, the report gives the latest change with its reason, says how
many revisions the document has had, and names `git log -p` on its file as where
the earlier ones are. So a document edited by hand
counts exactly as one amended through the harness, a process that dies between
the amendment and anything else leaves nothing unmarked, and there is no second
account of staleness that can disagree with the documents. What it costs is
where it clears: an artifact stops being reported once its owner records a
revision later than the change, which is the durable record that somebody looked
at it, and a work item carries only its admission time, so a stale item stays
reported until it is closed. The tracker's own modification time is deliberately
not used for this — it moves when the harness records what a run cost, and
staleness that vanished because a price was written would be a signal nobody
could trust.

**Stale is not cancelled.** Nothing is stopped, closed, blocked, or reordered,
and the command exits zero whatever it finds. A change to a goal's wording is
frequently not a change to what the work should do, and failing a build over an
edit would teach an operator not to edit. What happens to stale work is the
operator's decision or the owning role's; this surfaces the condition.

A tracker that cannot be read costs the work half of the report rather than all
of it: the documents still report, and the report says the queue was not read
instead of rendering it as one nothing has moved under.

### The release-readiness workflow

Every check above answers for one thing, and `yoyo conformance` asks the whole
set together — which is what [cutting a
release](developing-yoyo.md#cutting-a-release) gates on.

```sh
yoyo conformance          # what a release is tagged behind
yoyo conformance --json   # machine-readable
yoyo conformance --notes  # the Markdown section a release's notes carry
yoyo conformance --notes --from-export  # the same, read from the tracker's export, inside a developer run
```

The order the checks run in is not code. It is a **workflow definition**: a
state machine in YAML that selects actions the harness registered in Go, maps
each outcome to where the sequence goes next, and ends in one of two terminals —
`ready`, which lets a tag be cut, and `mismatch`, which refuses it. This build
ships one, and a project that wants its own writes it here:

```
.yoyodyne/workflows/release-readiness.yaml
```

Nothing is merged between the two. A project that writes one owns the whole
sequence from then on, which is the only arrangement where reading the file
tells you what actually ran; `yoyo conformance` names which of the two it read,
and the content digest it pinned, in everything it prints.

What a definition can change is the sequence and nothing else. It selects among
the actions the build registered — `conformance.artifacts`,
`conformance.references`, `conformance.invariants`, `conformance.goals` and
`conformance.staleness` — and an action nothing registers is refused rather than
run. Each action's authority is declared in Go, and the gate is compiled under
`repository.read` and `work-item.read` and nothing else, so no definition can
make it write anything. Each state must handle exactly the outcomes its check can
produce — `conforms` and `diverges` for the four that gate, `noted` for
`conformance.staleness`, which reports and refuses nothing — so an unhandled
outcome, or a transition on one the check never returns, is refused here rather
than met halfway through a cut. Validation and compilation both happen before the
first check runs, and a definition that is wrong is refused whole rather than
half adopted:

```yaml
schema: 1
id: release-readiness
summary: what this project checks before it tags
initial: artifacts
states:
    artifacts:
        action: conformance.artifacts
        on:
            conforms: references
            diverges: mismatch
    references:
        action: conformance.references
        on:
            conforms: ready
            diverges: mismatch
terminals:
    ready: {}
    mismatch: {}
```

A definition names its own states; `action:` is what selects the check. A state
called `check-artifacts` selecting `conformance.artifacts` is reported as
`check-artifacts`, with the check named beside it, so a renamed sequence reads
against both the file and this build.

A run is recorded durably, one state boundary at a time, under the harness's own
state root, so what a release was gated on can be read back afterwards. That
record is the one thing `yoyo conformance` writes — it touches neither the
repository nor the tracker — and nothing prunes them; one is written per
invocation.

## Architectural invariants

The architect's durable constraints live in a second configured directory:

```yaml
product:
  id: example
  repository: .
  invariants: docs/decisions/invariants   # the default; nothing to write down if you use it
```

An **invariant** is a cross-cutting constraint that outlives the work item that
established it — the kind a later change breaks while its own work looks
correct. One Markdown file per constraint, named by its id, with the metadata in
frontmatter and the constraint itself in two required sections:

```markdown
---
id: one-writer-per-item
title: One process at a time acts on an in-flight work item
status: active
established_by:
    - yoyodyne-ifd.2.7
scope:
    - internal/runstate
revisions:
    - action: created
      by: architect
      at: 2026-08-17T12:00:00Z
      reason: extracted from the decision that added the reservation
---

## Must hold

Every entry into an in-flight run takes the run's exclusive lease first.

## Why

The lease is the only thing keeping two processes off one in-flight item.
```

Only files directly in this directory are read, because the file name is the
identity; a `.md` filed in a subdirectory is reported rather than read. One name
is not read at all: `README.md` is the directory index this home carries like
every other, so it is skipped rather than reported as a malformed constraint, and
`yoyo invariant create readme` is refused because a constraint written there
would be one nobody is held to. `scope`
is optional: an invariant without one is repository-wide and reaches every work
item, and a scoped one is delivered when the work item's prose — or, for the
reviewer, the change itself — names a path it constrains. A missing directory is
not an error; the project simply records no invariants.

Writing these by hand works, and two paths are supported, both of which
validate the constraint, record who changed it and why, and refuse every role
but the architect. The architect writes a new invariant or an amendment of one
from her own conversation, as a document of kind `invariant` in the same block
she writes her designs in: it is confirmed under `approvals.designs`, or put to
the operator where that setting is `human`, and published through its own
reviewed run, in this directory's form, exactly as her designs and decision
records are. `yoyo invariant create|amend|retire` is the manual alternative,
and the only way to retire one. Retirement sets `status: retired` and records
the reason. The file stays and stops being delivered, because an
invariant that vanished leaves whoever read it last month with no way to find out
it was lifted.

A file in this directory that cannot be read as an invariant is **reported and
not delivered**, which is the opposite of how a malformed specification is
handled and deliberately so: half a constraint is not one a developer can be held
to. `yoyo invariant list` names it on stderr, the gap is stated in the prompts
the harness builds, and it is recorded on the work item, so a set that is missing
something never looks complete.

## Checks

Each entry runs through `/bin/sh -c` in the run's worktree, so shell syntax is
available. A check must be non-interactive and must exit non-zero on failure: a
failing check ends the run before any reviewer is asked and before anything can
be integrated. A check that could not run at all says so instead, and is not
counted as a failure; see [A check that could not run](#a-check-that-could-not-run).
Checks are the project's own — the bundle supplies none — and the
list is replaced wholesale rather than merged.

```yaml
# Go
checks:
  - go test ./...
  - go vet ./...
  - gofmt -l . | (! grep .)

# TypeScript / Node
checks:
  - npm ci
  - npx tsc --noEmit
  - npm test -- --run
  - npx eslint .

# Python
checks:
  - python -m pytest -q
  - python -m ruff check .
  - python -m mypy .

# Java (Maven)
checks:
  - mvn --batch-mode --quiet verify

# Java (Gradle)
checks:
  - ./gradlew --no-daemon check
```

Note the shape of the Go formatting check. `gofmt -l` exits 0 even when it
lists unformatted files, so `gofmt -l .` on its own is not a gate: it reports a
problem and then passes. A check has to turn that output into a non-zero exit,
as above or in a Makefile target. This repository learned it the ordinary way,
by integrating an unformatted file through a green check run.

Prefer the non-interactive, non-daemon, pinned-install form of each tool. A
check that prompts, starts a watcher, or resolves dependencies differently
between runs makes the integration gate nondeterministic.

### What a run keeps of a check's output

Every line a check prints goes to the run's event log,
`runs/<run>.events.jsonl` under the product's folder in the harness's state
directory, whatever the check's result. The run's record keeps less. A check
that failed keeps the output around its first failure, and its closing lines,
in `check_failure.output`.
Once every check has passed, the record's evidence names them in
`checks_passed.commands`. `checks_passed.ran` holds every check of that stage
in the order they ran, the ones that could not run included: how each ended,
when it started and finished, and the last 2 KiB of each output stream, cut at
a line. Those closing lines are where a test runner says what it ran and how
that ended, so a pass that ran nothing can be told from one that ran everything
without opening the event log. A review made by a later process than the one
that ran the checks, such as after the run waited for the forge's checks, is
shown those closing lines from the record. Why a check could not run is in
`checks_passed.could_not_run` under the same command.

### What a developer has to have run

The checks above are what the harness runs. What a developer has to have run
itself is decided from them, and it is asked for rather than assumed: every
developer's reply records the commands it executed, and the harness refuses a
change that records none before it spends a suite on it.

Two things are asked, and only the first is universal.

- **The probe.** One execution of a declared check, or of the build step
  underneath it, made in the worktree before anything is changed. Every run is
  asked for it whatever the work turns out to be, and what it answers is whether
  commands run here rather than whether they pass. A probe the developer records
  as `refused` — the command never started — ends the run naming what refused,
  because nothing a developer does to its change fixes an environment that
  cannot spawn a process. A probe recorded as `failed` is the opposite finding:
  the environment works and something else is red, usually the commit the run
  was cut from, so the run carries on and the configured checks report the
  failure with the repair loop behind them.
- **The check run.** The developer's own record of running a check against the
  change it is handing over. This is asked only of a change the declared checks
  would actually read: a change to content nothing here checks submits on the
  probe alone. Demanding a suite run for a change the suite never reads teaches
  padding rather than verification, which is why the line is drawn rather than
  the bar raised.

What belongs in the `detail` of anything but a pass is the message the command
itself printed, rather than a paraphrase of it, because a tool that refuses
often says how to stop refusing and that sentence is the whole value of the
record. The class this was written for is already closed from the other side:
the Go build cache defaults under the user's home, which a run's sandbox does
not grant, and the harness points `GOCACHE` at `.git/yoyodyne/go-build` for
every run it makes — the developer's own probe included, as
[the environment a check runs in](#the-environment-a-check-runs-in) describes.
An environment the harness did not make is the project's own to warn about, and
this repository's `make` targets refuse with the redirect named; a developer
copying that refusal into the `detail` puts the fix in the run's record rather
than leaving the next reader to rediscover it.

Which files the checks read is a mechanical question rather than a developer's
judgement, and the answer comes from the checks themselves. This repository
keeps a ledger of what it is made of — every content class, and for each one
either the declared checks that exercise it or why nothing does — and the bar is
read off that, so a class that gains or loses coverage moves what is asked of a
developer without anything else being edited. The ledger is consulted only for a
project that declares the checks it was written against; a project with checks
of its own is asked for the record on every change, which is the stricter of the
two answers and the one that costs nothing to be wrong about.

### How large a change the reviewer is shown

The reviewer is shown a copy of the change held to three limits, and the size
check in front of the checks measures the change against the same three, so a
change the check lets through is the change the reviewer is shown whole. A merge
queue candidate's own review is rendered under them too
([work](guides/work/what-the-reviewer-is-shown.md) says what each does). The developer is told the same three
numbers when its run starts. A project sets them under
`review_limits`; each one left out keeps its default:

```yaml
review_limits:
  diff_kib: 192   # the whole patch, in KiB
  file_kib: 96    # one uncommitted new file, in KiB
  files: 300      # how many new files are rendered one by one
```

| Key | Default | Lowest | Highest |
| --- | --- | --- | --- |
| `review_limits.diff_kib` | 256 | 64 | 512, and 256 for now (see below) |
| `review_limits.file_kib` | 64 | 16 | 128 |
| `review_limits.files` | 200 | 50 | 400 |

The bounds are held in the harness's code, beside the limits
(`internal/gitworktree/reviewlimits.go`), and no configuration moves them. A
value outside its bound, or written as zero, is refused as the configuration
loads, naming the limit and the bound, so a change to the file carrying one
fails `yoyo config validate` and is never run under.

Everything one review is shown together is held to 768 KiB, and that limit is
fixed. The diff limit and the work item context limit may come to at most 512
KiB together, which leaves 256 KiB for everything else the reviewer is shown. A
pair that comes to more is refused as the configuration loads, naming both
values and the 512 KiB. The work item context limit is fixed at 256 KiB, so for
now the most a project may set for the diff is 256 KiB, its default. A value
from 257 to 512 is inside the diff limit's own bound and is refused for the pair.

The two limits fitting together does not promise that every review fits 768 KiB:
a change of a great many small files also carries long lists of its files. A
review that does not fit is stopped before the reviewer is asked. A test in
`internal/review` rebuilds the largest review this repository would send and
reports its figures; it does not require them to fit. [The ruling on the
reviewer's size limits](decisions/review-size-limits.md) says what is to be
built so that no review is stopped that way.

The limits are the project's, never one run's. Nothing gives a single run
larger limits, and a change to them applies to runs that start after it lands;
a run the size check stopped can then be run again under the new limits. They
are among the values the development manager may apply under
[section 6 of the portable agent configuration design](designs/portable-agent-configuration.md#6-values-the-harness-recommends-applied-by-a-role),
by the same reviewed change to this file.

### What a check leaves running

Every command the harness runs is the leader of a process group of its own, and
that group is killed when the command ends — whether it succeeded, failed, timed
out, or was cancelled. So a check that backgrounds something and exits leaves
nothing behind: the background work dies with the check that started it, and a
cleanup step the check only reaches on its happy path is not what the machine
depends on.

That is the point rather than an inconvenience. A check is a question about the
change, asked and answered inside the run; anything still running afterwards is
spending the operator's machine on a run that is over, and every run working
beside it pays for that. A daemon a check genuinely needs is started by the
check and stopped by it, inside the one command.

The reap reaches the group and nothing further. Work that puts itself in a
session of its own — `setsid`, a launchd job, a tool that deliberately detaches
what it starts — is outside the group by the time the command ends. Every
process the harness starts for a run carries the run's identifier in its
environment as `YOYODYNE_RUN_ID`, and passes it on to whatever it starts, so
once each developer or reviewer session ends, and as the run ends, the harness
stops every process that started with that identifier, wherever its group
went. A process that cleared its environment, or whose starting environment
macOS will not show, as it may not for a system program such as `/bin/sleep`,
is stopped too if a process it descends from is still running and carries the
identifier, or if it still holds the file the harness handed its launch to tell
whether anything from it lives; one that shows none of these and is working
inside the run's worktree or scratch folder is named on the run and on
`yoyo status` instead, never stopped, as is
any process the harness could not stop, with its number and the ports it
listens on. A process of the run that something still alive is connected to,
over TCP between loopback addresses or over a socket file, is left running too:
another run's process while that run has something going, a person's process,
the harness's own, or an end the harness cannot find or read keeps it, while a
port with nothing connected, or a connection only to another process the same
stop is stopping, does not. The connections are read again before every
signal, the run and `yoyo status` name the process at the other end, and the
first maintenance pass that finds nothing of that kind connected stops it; it
is never reported, because being in use is not a fault. A harness that stopped between a session's end and that stop is
covered too: as a `yoyo work` session starts, and on every maintenance pass,
the harness looks for every process carrying a run's identifier and stops
those of each run nothing holds, so no session or check of it is going. Every
pass tries again for each process a run's record names, and the line goes once
the process is gone; one still running after three passes is reported to the
development manager once. So background load a check
spawns should still stop on its own however the check ends.

### The environment a check runs in

A check does not inherit the harness's environment. It is given one the harness
builds from an allowlist — the same one every provider invocation is built from
— so nothing the shell that started the harness happened to export reaches the
project's own commands. What a check sees is:

- what a program needs to run at all: `PATH`, `HOME`, `USER`, `LOGNAME`,
  `SHELL`, `TMPDIR`, `TERM`, `TZ`, `LANG`, `LANGUAGE`, and `LC_*`
- `SSH_AUTH_SOCK`, so a Git command over an SSH remote — a private module the
  checks fetch — can still ask the agent that holds the keys
- the proxy and certificate settings: `HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY`,
  `ALL_PROXY` and their lowercase forms, `SSL_CERT_FILE`, `SSL_CERT_DIR`, and
  `NODE_EXTRA_CA_CERTS`
- what the toolchains read: everything beginning `GO`, `XDG_*`, and Git's
  environment configuration (`GIT_CONFIG_*`), which is also where the
  maintenance fence every harness-launched process carries lives
- the harness's own `YOYODYNE_*`
- `GOCACHE`, pointed at `.git/yoyodyne/go-build` inside the repository being
  checked, replacing whatever the harness's own environment said. Every run the
  harness makes is given the same redirect, so a developer's own execution of
  the checks and the harness's run of them afterwards share one cache.

And whatever that list admits, a name that reads as a credential — anything
`yoyo` would redact from a process's output: `*TOKEN*`, `*PASSWORD*`,
`*API_KEY*`, `*_SECRET`, and the rest — is dropped. The list exists so that no
run's subprocess tree ever holds a Slack token, which
[`docs/guides/slack/slack-setup.md`](guides/slack/slack-setup.md#where-the-tokens-go-and-what-the-harness-guarantees-about-where-they-do-not)
states as the guarantee it is; a check is a process the harness launches for a
run, so it is held to the same rule. A check whose tooling reads a variable not
on the list does not see it, and the place to set one is the command itself —
`FOO=bar make test` — where it is versioned with the project and visible to
every reviewer rather than a fact about one operator's shell.

The build cache is there because the Go toolchain's default cache is under the
user's home, which a developer run's sandbox does not grant: without the
redirect the first Go command in a run fails at setup with `operation not
permitted`, which reads as a broken toolchain. A project whose checks are not Go
is unaffected by a variable its tools never read.

The harness also holds that folder to a size, `execution.build_cache_limit_gib`
(40 GiB by default; 5 to 1000). At least once an hour, where the folder is over
the limit, the files in it are removed oldest last change first until it is at
80% of it. A file changed in the last two hours is never removed, folders and
the files standing directly in the cache folder are left, and a link is removed
as a link. [The maintenance pass](operations.md#the-supervisors-maintenance-pass) says what each trim came to.

`PATH` is the harness's own with the provider CLIs left off it: `claude`,
`codex`, and the executable every entry under `providers` names in their place.
A directory on the path that holds one of them is replaced, for the length of
the check stage, by a directory in the temporary directory holding a link to
everything the original holds except those executables, so the toolchain
installed beside a provider CLI is still found. The checks run where a provider
CLI usually is not installed as well — the forge's continuous integration, a
collaborator's machine — and a test that passed only because one is installed
here would fail there, after a review has been spent on it. Under this rule it
fails in the check stage instead. A test that genuinely needs a provider CLI
skips itself, saying why, where none is found. The one exception is a path
check that sets `needs_provider_clis: true`: it runs with the provider CLIs on
its search path, because what it vouches for is how the harness drives a real
one, and every other check in the same stage still has them hidden.

A provider invocation is given the same list with one thing more:
`YOYODYNE_AGENT_ROLE`, naming the role the process was launched for —
`developer`, `reviewer`, and so on. It is under the harness's own prefix so the
allowlist carries it into everything the agent starts, and it is what
[the verbs that record a person's decision](operations.md#pausing-everything-and-resuming-it)
— `yoyo pause`, `yoyo resume`, `yoyo release`, `yoyo artifact approve` — read
to refuse a shell an agent opened. A check the harness runs itself does not
carry it: a check is the project's command, launched by the harness rather
than by an agent.

### The environment the harness's own Git and forge commands run in

Every Git command the harness runs itself gets that same list, and for a reason
of its own. Git runs hooks, and a hook is a program the repository supplies and
the harness executes: `git worktree add` runs `post-checkout`, a ref update runs
`reference-transaction`, and both of those live in `.git/hooks`, which every
worktree the harness cuts shares. So a Git command that inherited the harness's
environment handed whatever that environment carried to a program the harness
never wrote — the Slack tokens included, by a path the run's own built
environment says nothing about.

**The forge credential is added to the forge commands and to nothing else.**
Those are the `gh` invocations the harness makes and the Git commands that reach
a remote — the push, the fetch, `ls-remote`, and the delete of a merged branch.
They carry, on top of the list above, whichever of `GH_TOKEN`, `GITHUB_TOKEN`,
`GH_ENTERPRISE_TOKEN`, `GITHUB_ENTERPRISE_TOKEN`, `GH_HOST`, `GH_CONFIG_DIR`,
`GIT_ASKPASS`, `SSH_ASKPASS`, `GIT_SSH`, `GIT_SSH_COMMAND`, and
`GIT_TERMINAL_PROMPT` the harness's own environment holds. Every local Git
command — a diff, a ref update, a checkout, a `worktree add` — gets none of
them, so the hooks those run have no forge credential to hand out. Handing every
Git command a token so that the push would have one is exactly the arrangement
this replaces.

`SSH_AUTH_SOCK` is not on that second list and does not need to be: it is on the
standing one above, so **a project whose remote is SSH pushes through the agent
exactly as it always did** — every process the harness starts carries the socket,
and the keys stay with the agent holding them. It is worth saying because the
absence reads like an omission, and the cost of it actually being one would be
every run stopping at integration on every installation with an SSH remote.

### Which provider authentication is supported

**A provider authenticates by its own login, held in its provider home, and by
nothing else.** That is what the accounts machinery names an account by, and it
is the only authentication an invocation the harness makes receives.

A key exported in a shell — `ANTHROPIC_API_KEY`, `CLAUDE_CODE_OAUTH_TOKEN`,
`OPENAI_API_KEY` — reaches none of them. It reads as a credential, so the
allowlist drops it from every process the harness launches, exactly as it drops
the Slack tokens. An installation that had been authenticating that way does not
degrade: the provider refuses its next run.

Three things say so before that run happens, and none of them is a gate.
[`yoyo doctor`](operations.md#which-provider-authentication-is-supported) reports
it under `provider-authentication`, as a warning, with the login for this
project's own provider as the remedy; `yoyo config validate` says it beside the
validity answer, on standard error, and carries the variable names under
`provider_keys` in its `--json`; and `yoyo slack` says it once when the sink
starts, because the shell that starts a sink is usually the shell the harness
was started from. All three name the variables and never their values.

### What `init` proposes for `checks`

A project does not start from the empty list unless it has to. `yoyo init` reads
what the repository already announces about its own toolchain and writes the
commands that follow into `checks`, each under a comment naming the artifact it
was derived from:

| What is there | What is proposed |
| --- | --- |
| a Makefile with a `check` target, or with `test` and no `check` | `make check` / `make test` |
| `go.mod` | `go test ./...`, `go vet ./...` |
| `package.json` with a test script and exactly one lockfile | the lockfile's install, `npm`/`yarn`/`pnpm test`, and `tsc --noEmit` where there is a `tsconfig.json` |
| `pyproject.toml`, `pytest.ini`, `setup.cfg`, or `tox.ini` naming pytest | `python3 -m pytest -q` |
| `pom.xml` | `mvn --batch-mode --quiet verify` |
| a `gradlew` wrapper | `./gradlew --no-daemon check` |

**Nothing is executed.** Detection is by artifact presence and by reading those
artifacts, because running a stranger's build to discover what it is is not a
first impression worth making, and because a command that has to run to be
proposed is one that runs before anybody has reviewed it. This is a convenience
default derived from the project's own files rather than an understanding of
toolchains in the harness: what runs is still only the shell commands this list
declares, judged by their exit codes.

**Whatever is not written into `checks` is written beside it, commented out,
under a heading that says what it wants from you.** There are three, and only the
first asks for anything:

| Heading | What it means | What you owe |
| --- | --- | --- |
| `YOU MUST CHOOSE` | detection could not tell which command is the gate, and `checks` is empty | a choice: a run is refused until there is one |
| `ALSO FOUND, AND NOT DECIDED` | the same, except `checks` was written from something else and works | nothing; the question is open, not blocking |
| `ALSO FOUND, AND NOT NEEDED` | commands detection read and decided against, because what it wrote covers them | nothing |

The distinction is the point. A demand to choose is worth reading only where a
run cannot happen until somebody does; putting it over an already-runnable file
teaches an operator to scroll past it.

Taking any of them is the same gesture: delete the leading `#` and nothing else,
and open the list above with `checks:` if it is still `checks: []`. Each carries
the reason it is where it is.

**A Makefile supersedes the language-native commands**, which is the ordinary way
into the third heading. A project with a `check` target and a `go.mod` gets
`make check`, and `go test ./...` and `go vet ./...` appear under
`ALSO FOUND, AND NOT NEEDED` rather than being added, because two gates running
the same suite is the suite run twice. Nothing about that is undecided, so
nothing about it demands a decision.

**What cannot be settled is not settled**, which is the first two headings. The
cases that reach them today are:

- Python tests with no runner named anywhere. unittest discovery over
  pytest-style tests collects nothing and exits 0, which is a gate that passes
  everything, so neither runner is written.
- A `package.json` with no lockfile beside it, or with more than one, which
  leaves how the project installs unsettled.
- A `package.json` that declares no `test` script at all, or whose only one is
  npm's `exit 1` placeholder: nothing there says how the project is tested.
- A Gradle build script with no `gradlew` wrapper to pin the version a check
  would run under.

Which of the two headings they land under depends only on whether anything else
in the project produced a `checks` list to stand on.

A repository that announces none of this keeps `checks: []` and the commented
per-language examples above, which is what it always did.

### How long a check may take

Each check gets a time limit, and a check that reaches it is stopped:

```yaml
execution:
  check_timeout: 30m   # the default; per check, not for the list
```

It is the *total* time a check may run rather than the time it may stay quiet: a
suite printing a result every second is spending it just as fast as one that has
gone silent. The `30m` default is deliberately generous, because a check stopped
at this bound is not a check that judged the change — the work may have been
passing the whole way, and killing it costs a run that had nothing wrong with it.

**Concurrency multiplies what a suite takes, so this has to scale with it.**
`max_concurrent_developers: 2` does not give each run its own machine: two suites
contend for the same cores, and each one's wall clock grows accordingly — about
twofold for this repository's own suite, and further under whatever else the
machine is doing, including the provider processes the runs themselves keep busy.
The budget is spent in wall clock, so N concurrent runs need a budget set against
what the suite takes with N of them running, not against what it takes alone.
Either raise `check_timeout` to match, or lower `max_concurrent_developers` so
the suites serialize; leaving both at values chosen independently is how a
passing suite gets killed. This is the failure that produced the setting: a flat
ten minutes, a suite past forty packages with real Git integration tests, and two
concurrent runs — the tests were passing package by package when the bound
stopped them.

Every check reports what it spent against what it was allowed, whether it passed
or not. The completion event carries `elapsed` and `timeout`, and the run's notes
on the work item carry the same pair per check, so a suite growing toward its
ceiling is visible run after run rather than only in the run the ceiling finally
stops. When one does time out, the failure names both numbers and the two
settings that move them.

A budget of `0` is refused rather than read as "unbounded": nothing else bounds a
check, so one that never returns would hold a worktree, a claim, and a run open
indefinitely.

**The limit scales with the machine's load by the rule the stage's bound
uses** ([below](#what-a-whole-check-stage-may-cost)): `check_timeout` is the
figure for an idle machine, multiplied by how far the one-minute load average
is above the number of cores, up to ten times, and never above the stage's own
scaled bound. A check's limit is worked out as the check begins, and the run's
record and notes carry the configured figure, the limit in force, and the load
that scaled it.

**A check that runs out of time says how long it ran and which limit stopped it.**
Three limits can stop a check: its own, what the stage's bound had left when
it started, and the deadline of the work that started the run. Whichever
stopped it, the message gives the time the check ran, measured from when it
started, and names that limit, such as `make race ran for 2m20s from when it
started` beside `the check stage reached its 30m0s
execution.check_stage_timeout bound`. A limit is named only where the time
measured against it reached it, so a check the stage stopped after two minutes
is never said to have reached its own thirty-minute limit. This holds for every
check the harness runs: a developer run's or a document run's checks, a
landing's, and the merge queue's.

**A check stopped at its own limit is unfinished, not failed.** It neither
passed nor failed, so it earns the change nothing at the gate and hands the
developer nothing to repair; the run stops for a cause outside the work,
`check-time-limit`, keeping its branch, worktree, and developer session. The
harness then runs the checks again from the start on the same change, but load
cannot prove the change did not make the check hang, so the reruns are bounded:
on one candidate (one attempt at one commit), at most two reruns, within three
times the check's limit as it stood when it first stopped. Both bounds are
shared with the stage's own continuations and with a repair the development
manager decides, are written on the run before each rerun, and survive a
restart. A longer limit under load adds no reruns. Once either bound is spent
the run stays stopped with everything kept, the record says the check did not
finish and why is unresolved, and the stoppage is the development manager's. A
check that exits with a failure is never run again by any of this.

### What a whole check stage may cost

The budget above bounds one check and says nothing about the list. Four checks
each inside a thirty-minute budget are a check stage that may run for two hours,
and on 2026-09-19 one did: a run on this repository sat in its checks for over
two hours under load, with `make race` alone past ninety minutes, holding its
developer seat and the watch session's drain for the whole of it. So the stage
has a bound of its own, beside the per-check one. A session
[draining to restart into a deployed build](#watching-instead-of-draining)
lets the check a run is on finish, up to `check_timeout` as configured, and
stops the run before its next check, independently of the stage's bound:

```yaml
execution:
  check_timeout: 30m         # per check
  check_stage_timeout: 30m   # the whole list, from the first check starting to the last ending
```

**The bound in force scales with the machine's load**, exactly as a local Git
command's budget does: `check_stage_timeout` is the figure for an idle machine,
and where the one-minute load average is above the number of cores it is
multiplied by how far above — twice the cores is twice the bound — up to ten
times the configured figure. It is the same reading and the same cap the Git
budget uses (one function, `gitworktree.ScaleForLoad`), because the two were
stopping working commands under the same load: on 2026-09-26 a stage with the
gate already narrowed to three packages was stopped in `make race` at a load
average of 40 to 55 on 16 cores. The load is read as each check begins rather
than once, because the load a stage starts under is not the load three suites
beside each other build up, and the bound only ever grows: a check already
given what the stage had left keeps it. A platform that cannot report its load
holds the stage to the configured figure.

Each check is given the smaller of its own budget and what the stage has left,
and a check the stage has nothing left for is not started. A stage that reaches
its bound **ends the run as a stoppage** — `timed_out`, no repair attempt spent,
the change preserved — and what it names is the bound, the configured figure
and the load that scaled it, the check it stopped and how long that check had
run, what the stage had spent across how many checks, and the two things that
move it: narrow the checks each run must pass to what the change touches, or raise the
bound. That is a different failure from a check reaching its own budget, and it
is reported as one, because raising `check_timeout` does nothing for a check the
stage stopped.

**A stage the scaled bound still stops is a stop from outside the work.** It is
recorded on the run as one, of cause `check-stage-bound`, naming the bound, the
load, and the check; the run keeps its branch, its worktree, and its developer
session; and it counts toward nothing — not the
[failure-storm brake](#watching-instead-of-draining), and not the item's review
rounds, repair grant, or re-run. Because a stage the bound stopped judged
nothing, the harness [continues it at its checks by
itself](operations.md#what-a-check-stage-may-cost-and-where-the-whole-suite-runs)
— on the change the run already has, at a pull with a slot free, ahead of
fresh work at equal or lower priority, spending nothing, within the bounds
[a check stopped at its own limit](#how-long-a-check-may-take) shares with it —
rather than leaving it to a re-run that redoes the development.

**The bound is visible while the checks run, not only when it stops them.**
The run's record carries the stage — when it began, the bound in force, the
configured figure and the load reading that scaled it, and which check it is
on — so `yoyo status` says where a run in its checks stands in place of the
bare phase, with the configured figure beside a bound the load raised:

```text
Running (1 developer run):
  yoyodyne-ifd.389 (Timing-bound tests do not fail the gate under machine load) — checks: 14m of 30m, on make race, 1h02m elapsed, $4.10 so far
  yoyodyne-ifd.432.13 (…) — checks: 41m of 90m (30m configured, scaled for a one-minute load average of 48.0 on 16 cores), on make race, 1h20m elapsed, $6.75 so far
```

The same figures reach the item: the run's notes carry `Check stage: 14m0s of
the 30m0s execution.check_stage_timeout bound` above the per-check lines — with
`(the configured 30m0s scaled for a one-minute load average of …)` after the
bound where the load raised it — and what the gate was narrowed to beside it, and a stage the bound stopped says so
there in the same words `yoyo status` uses for the run. The Slack thread's
"checks passed" line says what the stage spent of its bound, for the same
reason the per-check pair is recorded on every run: a stage walking toward its
bound is visible run after run, before the run the bound stops.

The default is thirty minutes on purpose, and in minutes on purpose. It is the
per-check default rather than something above it, because the bound is what
makes the per-run gate worth narrowing: with the race suite narrowed to the
packages a change touches — [below](#where-the-whole-suite-runs) — this
repository's whole stage fits it with two runs contending, and the load scaling
is what keeps it fitting when a third suite beside them loads the machine past
its cores. A project whose
stage does not fit it is told, on the first run that reaches it, which check
the bound stopped and what moves it. Like the per-check budget it must be
positive; a stage with no bound would be every check's budget added up again.

### Where the whole suite runs

A per-run gate that runs the whole suite on every attempt spends the suite's
cost several times per change and pays it in wall clock under contention, which
is what the stage bound above then stops. The arrangement that fits inside the
bound is three parts: the per-run gate runs the expensive suite **narrowed to
what the change touches** on every attempt before review, the approved change
is checked **whole as the merge candidate** once before it is promoted, and
the whole suite can also run **once per landing** over what actually landed.

**Narrowing.** Every check is given `YOYODYNE_CHANGED_GO_PACKAGES` in its
environment: the Go packages the change touches, as the `./dir` patterns the Go
command takes, sorted and without repeats. A changed file belongs to the nearest
directory above it that holds Go source — a package's test data and embedded
files are the package's, as the Go command itself files them — and a file above
every package, a document or the Makefile, belongs to none. The variable is
`./...` where the harness cannot narrow: a change to `go.mod` or `go.sum` or the
vendor tree reaches every package, and a repository that is no Go module has
nothing to narrow within. It is empty where the change touches no Go package at
all. Beside the packages the change touches, the variable names every package
in the module that imports one of them, directly or through other packages, so
a change to a shared package meets the tests of the code that uses it before
review rather than first at the merge candidate's check. The harness reads that
from the import lines of the module's Go files, every file whatever its build
constraints; a package whose tests alone import a changed one is named, and
does not carry the change on to the packages importing it. Where those imports
cannot be read, the variable is `./...` and the record says why. A check that
never mentions the variable runs exactly as it always has; a check written to
read it runs over that and nothing else. The run's record says what the gate was
narrowed to, naming which packages the change touches and which are there
because they import one, and so do the item's notes; each check's start in the run's event
log says whether it was told the whole module and why, which is what
`yoyo status --checks` and the delivery page count
([how long the heavy checks took](#how-long-the-heavy-checks-took-week-by-week)).

**The merge candidate is checked whole.** Checks that were told less than the
whole module never promote a change. Once the reviewer approves a change whose
checks were narrowed, the harness runs the same checks once more over it, in
its worktree on the machine the run is on, told
`YOYODYNE_CHANGED_GO_PACKAGES=./...`: the change as it would be promoted, which
is the merge candidate. Only that pass is evidence the promotion takes, and the
promotion refuses evidence from narrowed checks however it is reached. A
failure there is the change's, found in a package that depends on what it
touched, and is handed back to the developer as repair input exactly as a
failing check before review is, spending a repair attempt; the approval is
cleared with it, so the repaired change is checked, reviewed, and checked whole
again. A run whose integration a person approves is checked whole the same
way, once its change is approved and before its pull request is opened or its
branch handed over. A gate already told the whole module — a change to
`go.mod`, a repository that is no Go module — runs nothing more. Two kinds of
run have their checks told the whole module from the start, because nothing
later checks them whole: a confirmed document's landing, which runs the project's
[document checks](#the-document-checks) where it declares them and otherwise
the configured checks over the whole module; and a run of the harness's own
that brings in a [pinned outside file](#pinned-outside-files). Its heavy checks are let start ahead of every run's gate, as a
landing's are. The stage's record says `the whole module (the merge candidate
is checked whole before it is promoted); before review: ` and what the gate was
narrowed to, so the two passes are never read as one. Every configured check
runs again, not only the ones that read the variable, because the harness
cannot tell which checks read it.

With [integration through a merge queue](#integrating-through-a-merge-queue)
switched on (`execution.merge_queue: true`), the run leaves that whole pass to
the queue where its change goes to the harness's own queue. The queue builds
the merge candidate from the target as it then stands, runs every configured
check over it told the whole module, and lands exactly that candidate, so a
pass here would repeat it over a candidate that is not the one that lands. So
a run with the switch on marks its narrowed evidence as leaving the whole pass
to the queue (`checks_passed.whole_left_to_queue` on the run's record), and
that evidence admits the change to the harness's own queue and promotes
nothing. Nothing about it can stop the queue:

- **The queue runs every check the run left to it.** It checks the candidate
  with the configured checks and, where they no longer name one of the checks
  the run narrowed, because they changed after the change was admitted, with
  that check too, told the whole module like the rest. The candidate lands
  only once every one of them ran on that exact candidate and passed, rather
  than failing or saying it could not run; a candidate that fails one is
  handed back to its run like any failing candidate. A
  [path check](#checks-a-change-runs-only-when-it-touches-what-they-vouch-for)
  is the exception, because it joins the run's checks for what the change
  touches, is told nothing narrower than it always runs over, and the queue
  does not run it. The item's admission note says the whole pass was left to
  the queue, and once the change lands the run's record names the queue's
  check that stood in, in `checks_passed.whole_by`: the queue entry, the
  generation, and the commit that landed. A change wholly inside the artifact
  homes or the parts folder, in a project that declares `document_checks`, is
  the other exception: the queue checks its candidate with the document checks
  alone, as it checks any document, and those passing on it stand in for the
  whole pass, because they are what the project declares a document change
  needs and the checks the run narrowed cover code it does not touch. A run
  cannot tell beforehand which of the two its candidate will be, so it leaves
  the whole pass to the queue either way, and the queue never stops such a
  change for want of checks it does not run on a document.
- **Such a change goes to the harness's queue or is checked here first.**
  Where admission would choose the forge's own merge queue, which lands a
  commit this harness never checks, nothing is admitted: the run checks the
  change whole here, as with the switch off, and is then admitted in whichever
  queue admission chooses. The stage's record says why: `checked here rather
  than left to the merge queue, because` and the reason. An explicit transfer
  of such a change to the forge's queue (`yoyo queue transfer`) is refused for
  the same reason.
- **A hold checks nothing.** A change the queue would hold, or whose target's
  protection cannot be read to say, is not admitted, so nothing checks it
  whole while it waits.

A change left to the queue that is promoted the old way because the switch was
turned off since, a held one among them, is checked whole on this machine
first, as above, and its stage's record says so. A run whose integration a
person approves is checked whole here whatever the switch says, because its
change does not go through the queue.

**Landing checks.** `landing_checks` is a second list beside `checks`, run
once per landing on the target branch — after a run has integrated, closed its
item, and removed its worktree — in a detached checkout of the integrated commit
cut under the worktree root for the purpose and removed afterwards, and told
`YOYODYNE_CHANGED_GO_PACKAGES=./...` because a landing is where the whole
suite runs. It runs under a budget of its own:

```yaml
execution:
  landing_check_timeout: 2h   # per landing check; the list has no stage bound
```

The budget is the landing's rather than the gate's on purpose. What is moved
to the landing is exactly the suite the gate's stage bound cannot hold, so a
landing held to `check_stage_timeout` would be stopped on every landing of the
repository that needed it; each landing check gets `landing_check_timeout`
whole, and the list may take the sum. The default is two hours, which is what
the whole race suite took under load on 2026-09-19 with room to spare.

**What waits on a landing, and what does not.** The landing checks are run by
the process that made the landing, after the run is terminal, its item
settled, and its worktree removed — so the run's developer seat is free and
`yoyo work` can start the next run beside them, and the run reads as succeeded
everywhere while they run. What does wait is whatever waits on that process
returning from the run: `yoyo run` prints its result only once the landing has
ended, a `yoyo work` drain or a `--limit` returns only once every run it
started has landed, and the restart a deployed build causes waits out every run
the session started, landing included — up to
[`redeploy_drain_limit`](#watching-instead-of-draining), past which the
landing checks are stopped and the landing is recorded as unverified. So a
landing holds `yoyo run` and a drain or a `--limit` for up to
`landing_check_timeout` times the number of landing checks — two hours a check
by default — plus any time it spends waiting its turn behind another landing
(below), and a project that cannot afford that on a drain lowers the budget or
shortens the list; it does not hold a seat, a claim, or the queue.

**One landing at a time, per target branch.** Landings on one target branch
queue on a lease of their own, so at most one landing suite runs at a time
however many runs land back to back: with two developer seats, the most the
checks put on the machine is one landing suite beside two narrowed gates, not
two whole suites beside them. The lease is an advisory file lock beside the
branch's promotion lease in the run state directory, dropped by the operating
system when its holder dies, and it is not the promotion lease — a landing
holds nobody out of integration. A landing that finds another running records
when it began waiting before it waits, and `yoyo status` says so under the run
until it is let in. The wait is bounded by what the landing ahead may take —
`landing_check_timeout` times the number of landing checks, and a
fifteen-minute margin for its checkout — and a landing that waits that out
runs nothing and is unverified. The bound covers one landing ahead, so a third
landing queued behind two full-budget suites waits it out unverified. The landing checkout runs its checks against
the repository's shared build cache, the one under the common Git directory
every run's worktree compiles against, rather than a cold one of its own.

A landing whose checks all pass on their own exit is **green**; one where a
check fails on its own exit is **red**; one whose checks did not run to a
verdict — no checkout could be cut, a check was stopped at its budget, the
landing waited out its turn behind another, the process running them died — is
**unverified**. A stopped check judged nothing,
which is the rule the per-run gate already applies to a check it stops on
time, so a landing it happened in files nothing and says why instead. All
three are recorded on the run, said on the item's notes, and said in the run's
Slack thread, and a red or unverified landing reaches the channel because it is
the one fact about a landed change that the run's own ending does not carry.

**A red landing files its own item and blocks nothing.** The run that landed
the change succeeded on the gate it was given and was approved; a red landing
is news about the target branch, not a verdict on that run, so nothing is
reopened, failed, or blocked. What happens instead is that the harness admits a
bug at priority 0 — the front of the queue, where this project puts an
operator's order — naming the target branch, the commit, the check that failed,
and the run and item that landed it, under the goal the landed item served,
because every run after it is cut from that commit and a red target branch is
the thing to fix first. What the check printed goes in that item's notes and
nowhere else: the title and the description are fields the
[protected-path gate](#protected-paths-in-a-developers-change) reads grants
from, and check output is text a change can shape, so the harness keeps those
two to its own words. In the notes it is quoted, a `> ` on every line, because
the notes are read line by line for the item's `Goal served:` and for the
marker below, and a check that printed either must not be taken for it. The
item is named on the run (`filed as
yoyodyne-ifd.402`) and on the landed item's notes. A target branch that stays
red is one item rather than one per landing: a later red landing of the same
check on the same branch finds the item still open — by the
`Red-landing check:` line its notes carry — notes the later commit on it, and
files nothing (`red again on yoyodyne-ifd.402, filed by an earlier landing`).
A red landing the tracker would not take an item for is still recorded and
said as red, with the refusal beside it. This is the operator's standing order of 2026-09-19, and it
is the one place the harness admits work on its own account: it goes straight
to the tracker under either `approvals.work_items` value, which
[what reaches the queue](#what-reaches-the-queue) states as the exception it
is.

For this repository the narrowed gate is written as, with the Makefile's `test`
and `race` targets taking the packages as `CHANGED_GO_PACKAGES`:

```yaml
checks:
  - make fmtcheck
  - make test CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"
  - make race CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"
  - make vet
```

The variable says only where the changed Go files are, and this repository's
tests also read its documents, scripts, Makefile, and configuration, so
[`scripts/check-scope.sh`](../scripts/check-scope.sh) reads the change from Git.
A named list runs those packages and only those: a package the change touches
that the variable leaves out is added to them, and a file outside every
package -- the Makefile, a script, the configuration, a document -- does not
widen either target. It cannot change what the race detector finds in the
listed packages, and `make test` runs the tests that read this checkout, which
the Makefile's `DOCUMENT_TESTS` names, beside the packages instead. Only a
change Git cannot read runs the whole module. An empty variable over a change
made only of Markdown outside every package runs the race check over nothing
and `make test` over those tests alone, each saying so; an empty variable over
any other file outside every package runs the whole module, because there are
no packages to stand in for it. The packages that import a changed one are
already in the variable. A test that reads a file outside every package and is
missing from that list is still run by the whole check of the merge candidate
before anything is promoted. This project names no `landing_checks`: the whole
check of the merge candidate is the whole suite on this machine, and CI runs
the same four checks on every pull request as separate jobs: `test`, `race` and
`vet`, which `execution.ci_checks.required` names, and formatting in the `build`
job. The exception is a pull request made only of Markdown under `docs/product`,
`docs/designs`, `docs/decisions` and `docs/parts`: [its jobs pass without running the
checks](developing-yoyo.md#what-github-skips-for-a-documents-only-change).

**Read the variable with the shell's unset-only default, `${…-./...}`.** The
variable is set only by the harness's check runner, and the declared checks
are run in other places too: a developer executes them in its worktree for its
minute-zero probe and its submission evidence, and a person runs them by hand.
A line that read an unset variable as "nothing to test" would print that and
pass, which is a green race check nobody ran. With the unset-only default those
runs test the whole module, while inside the harness the variable is always
set — to the packages, to `./...`, or to nothing at all for a change touching
no Go package, which the Makefile's `race` target says and passes on. A check
written directly against the Go command wants the same shape:
`set -- ${YOYODYNE_CHANGED_GO_PACKAGES-./...}; [ $# -eq 0 ] || go test -race "$@"`.

A project that names no landing checks lands exactly as it did before they
existed, and a check list that never reads the variable is a gate that runs
whole on every attempt, bounded by the stage. Each entry is a shell line like
the checks above, non-interactive and non-zero on failure, and an empty one is
refused when the configuration loads. The landing checks are run by the process
that made the landing, once its run is over: a run whose process died and whose
integration `yoyo reconcile` settled afterwards lands without them, and its
record carries no landing rather than a green one. So does a run whose merge the
forge queued rather than performed: its change is on no target branch when the
run ends, and the sweep that settles the merge later runs no landing checks. On a
[protected target](#a-protected-target-lands-through-its-pull-request) whose
merge the forge performs at once, the checkout is of the promoted commit the
pull request carried, which is the tree the merge put on the target. A process that dies inside
the landing checks leaves a run that is over with a landing the record says is
running; `yoyo reconcile` settles that landing as unverified, saying the process
died, and removes the checkout it was running in — a live process running them
holds the run's lease and is left alone.

### How many of a heavy check may run at once

Some checks are heavy enough that two of them at once slow every run on the
machine: a race detector over the whole module, a full test run. Name those
under `execution.heavy_checks`, each with how many may run at once, and every
run of every project under the same [state root](#where-the-harness-keeps-its-state-state_root) counts
against the same places:

```yaml
execution:
  heavy_checks:
    make race: 1   # one race suite at a time on this machine
    make test: 2
```

A check is named the way the check lists write it. A configured command counts
under a name when it is the name, or begins with the name and then a space, so
`make race RACE_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"` counts under
`make race`, and `make racecar` does not; where two names match, the longer
one wins. A name given no number gets one place. A name that matches nothing in
`checks`, `landing_checks`, `document_checks`, `path_checks`, or the `run` of
an `install` step is refused when the configuration loads, and so is a number below one. Name none, which is the
default, and every check starts as soon as its stage reaches it, as it always
did.

A run whose heavy check has no free place **waits for one, keeping its
developer slot**, and the wait is on its record from the moment it begins:
`yoyo status` and the dashboard say `checks: 3m of 30m, waiting 4m for a free
place to run make race` rather than naming a check that is not running. **A
check's time starts when it launches.** Neither its own `check_timeout` nor the
stage's `check_stage_timeout` is spent while it waits, and the stage's bound is
scaled for the machine's load as the check launches rather than as it began
waiting. A check re-run after its limit stopped it asks for a place again.

Waiting checks are let start in three orders: checks for a landing or a
promotion first — the [landing checks](#where-the-whole-suite-runs), a merge
queue candidate checked locally, and a replay onto a target branch that moved;
then a run continuing work an earlier attempt preserved, a decided repair or a
re-run started from a preserved branch; then everything else. Within each, the
one that asked first starts first. A landing takes its turn on its target
branch first and its place second, never the other way round. A confirmed
document's landing takes a place only for a document check named here.

**A place is kept free for landing checks.** The order above cannot help a
landing check that arrives when every place is already running ordinary checks:
it would wait for a whole check to finish, and every approved change behind it
in the merge queue with it. So while the harness's merge queue holds an entry
that still has a heavy check to pass on its candidate, every check that is not
for a landing — ordinary checks and work continuing preserved changes — is let
start only while those checks number at most one fewer than the check's places.
The landing check always finds a place free, and nothing running is stopped to
make one. When no entry in the queue needs the check, ordinary checks use every
place. A check named with one place keeps nothing, because keeping its only
place would stop every ordinary copy of it whenever the queue held an entry; its
landing checks are still first in the line. A candidate stopped and run again
keeps the claim until it has passed the check or leaves the queue. It is read
from the queue's own record each time a place is asked for, so nothing is stored
and nothing has to be cleared when the entry lands, is handed back, or is
withdrawn. The number of places is unchanged.

The places are kept in one record under the state root, `heavy-checks/`,
changed only under a file lock beside it. A place moves through four states,
each recorded before the step it names: waiting, running (given the place and
started in a process group of its own), exited (its main process ended and its
result is recorded), and released. **A place is given back only once every
process the check started is gone**, read the way a provider's processes are
read: a file the check's processes inherit, whose lock goes only with the last
of them, and a process group with no members left. A check that leaves a
process behind keeps its place, and the record says why on that permit, until
the process goes. Every other run's check of the same name on the machine waits
behind it meanwhile, so it is an entry on the attention line in `yoyo status`
and on the dashboard, labelled *check place kept* and the development manager's
to settle, naming the check, the run and its item, and why the place is kept.
`yoyo heavy-checks` lists every place running, waiting, or kept on the machine,
and `yoyo heavy-checks release <permit> --by <name> --reason <why>` gives a kept
place back once she, or a person, has decided the leftover process is a hang;
the release is written onto the permit with who gave it back and why. A process
the harness launched for any other role is refused it.

If the record of places cannot be opened, a heavy check is not started without
its limit: it is refused, naming why, and the run stops at its checks the way it
stops for any other failure of the harness rather than of the change.

A harness that restarts reads the record before it gives out anything. A
running check whose processes are still alive keeps its place; one whose
processes are gone is released. A run that comes back and asks for a check it
was already running waits for that launch to end rather than starting a second
beside it, and a run that died while waiting keeps its place in the order — it
holds nobody up meanwhile — and takes it up again when it comes back. Nothing
resets the count.

[What limiting heavy checks costs, and what it saves](experiments/yoyodyne-ifd-429-47-heavy-check-permits.md)
records what a place costs — about a sixth of a second per heavy check — and
what a limit of one did to wall time, CPU time, and waiting on a busy machine.

#### Setting a heavy check's number from what it cost

**Every launch of a heavy check is measured**, beside the record of places, in
`heavy-checks/measurements.json`: how long it waited for its place, how long it
ran against the time limit it launched with, and how it ended — passed, failed,
stopped by its time limit, stopped for going silent, or stopped by its run. As
it launches the harness also reads the machine: the one-minute load, the memory
the operating system reports free, how many of each heavy check hold places, and
every process whose command is one of the heavy checks but holds no place —
which is a developer running `make test` inside its own session, where no place
is asked for. Only the last 512 launches are kept. A measurement that cannot be
written never stops a check and never keeps its place: the write is tried three
times, and if it still fails the run's own record says so in plain words. A
launch whose end could not be written down carries the reason instead, and a
launch whose harness stopped before its end was written down is kept with no
end; neither is read as a pass.

`yoyo heavy-checks measurements` reads them. For each heavy check it gives how
its launches ended, how long they waited, the load they started under, how many
started beside a suite run outside every place, and, for each number of it
running at once, how long the launches ran against their time limits. For the
machine it gives the load and free memory against how many heavy checks of
every name were running. And it proposes a number for each check:

- A number of the check running at once **holds** where at least five launches
  finished at it and none was stopped by its time limit, and the longest took
  no more than three quarters of its limit, which leaves room for a slower day.
  One launch stopped by its time limit is enough to say a number does not hold.
- The number proposed is the one below the lowest number that does not hold. A
  check that does not hold even alone is told that fewer at once cannot help:
  its time limit, or the suite, is what has to change.
- Where everything measured holds, the number proposed is the one it ran under,
  and **never more**: a check limited to two has never been seen running three
  at once, so nothing measured says three would hold.
- Too few launches at the configured number propose nothing, and say so.
- A launch whose end could not be written down is listed on its own, with the
  run it belonged to and the reason the harness stored, and is left out of
  every number proposed: how long it ran is not known.

The command proposes and changes nothing. The development manager applies a
proposed number through the reviewed path a configuration change takes. Until
then the numbers above stand.

#### How long the heavy checks took, week by week

The measurements keep only the last 512 launches, which is a few days on a busy
machine, so the figures that show the effect of a change to the checks over
weeks are read from every run's event log instead, which go back as far as the
runs do. `yoyo status --checks` prints them week by week, Monday to Sunday in
the machine's time zone, which it names, and the dashboard's
[delivery page](operations.md#the-delivery-page) shows them day by day and week
by week. For each heavy check and each period it gives:

- how many times the check ran, and how many of those passed;
- the median time of the runs that passed;
- the median wait for a free place to run it, from the check asking for its
  place to it launching;
- how many runs were told to run the whole module, with each reason the harness
  gave and how many runs gave it, and how many were told only the packages the
  change touches.

A run counts in the period it launched in; one stopped before it launched ran
no time and is not counted. A check's start event has said what it was told
since this reading was added. For an older event the run's record of its last
check stage says it where the check ran inside that stage, which covers the
merge candidate's checks, and any other older run is counted as not recorded
rather than guessed. What is counted is what the harness told the check: a
project's own check may still run the whole module for a reason of its own —
this repository's `scripts/check-scope.sh` does for a change to the Makefile
that touches no Go package — and only the check's output says so. `--json` carries the same figures.

What the measurements do not see: a suite run under a name `heavy_checks` does
not give — `make check`, which runs the race suite among the others — is not in
the count of suites outside every place, and shows only in the load. Where the
machine's processes cannot be listed, the count is left unknown for that launch
rather than counted as none, and the command says for how many. Inside a sandbox
that refuses the reading, as a developer's own session on macOS does, free
memory is left out; the harness reading it is not in one.

What the places do not cover: a suite a developer runs inside its own session is
its own, and takes no place, though the measurements count it; and a
[suite the forge runs](#where-the-whole-suite-runs) takes none either, while a
fallback to running it here does. The places count one machine's state root: two
state roots on one machine count separately.

### Checks a change runs only when it touches what they vouch for

Some checks vouch for one part of the repository and cost something whatever
they are given: a walkthrough of the documented install, say, which a change to
the documentation or to the program it documents can break, and a change to a
design note cannot. `path_checks` is a list of those, each a command and the
file in the repository listing the paths it vouches for:

```yaml
path_checks:
  - command: make getting-started
    paths: scripts/walk-adoption.paths
```

The per-run gate runs every entry in `checks` and then each path check whose
list covers a path the change touches, in the order written, under the same
stage bound, in the same environment, and to the same effect: a path check that
fails is a failing check, handed to the developer to repair like any other, and
one that passes is a check result the review is shown beside the rest. A change
that touches nothing on a path check's list does not run it. The run's record
and the item's notes say which path check the gate added and which changed
path added it, and name each one it did not run as touching nothing its list
covers, where they say what the gate was narrowed to.

The list lives beside the thing it describes rather than in this file, and a
change that edits it runs the check whatever the edited list says. Otherwise
the author of a change could narrow or empty the list and switch off the check
meant to hold that change; so a change to the list costs that change one run
of the check, and for every other change the list reads as the target branch
holds it. It takes the part of a `.gitignore`'s syntax everybody already
reads: one pattern a line, blank lines and `#` comments ignored; a pattern with
no `/` matches any component of a path, so `*_test.go` is every Go test file; a
`/` anchors a pattern at the repository root; a trailing `/` means a directory
and everything under it; and a leading `!` takes back what an earlier line
covered, the last matching line deciding. A list that cannot be read — missing,
or carrying a line that is not a pattern — runs its check rather than passing it
over, because the gate has no declaration to skip it on, and the record says so.

A path check runs with the provider CLIs hidden from its search path, like
every other check, unless it sets `needs_provider_clis: true`. That is for a
check whose whole point is how the harness drives a real provider CLI, such as
`make codex-resume`, the Codex native-resume test
([where it runs](configuration/runs.md)); it lifts the hiding for that check
alone, and gives no agent anything.

```yaml
path_checks:
  - command: make codex-resume
    paths: scripts/codex-resume.paths
    needs_provider_clis: true
```

Path checks are not landing checks and are not narrowed: a landing runs
`landing_checks` alone. An entry with no command, or with a `paths` that is
absolute or leaves the repository, is refused when the configuration loads.

### The document checks

A design, a decision record, a part description, or the goals a role writes
and the harness confirms lands through a reviewed run of its own, a document landing, with no
developer in it ([documents written in conversation](artifacts.md)). Those runs
are counted apart from the developer slots: at most
`execution.document_landings` of them go at once, two unless you say otherwise,
and none of them takes or waits for a developer slot, so a document is never
stuck behind development work and no development run waits on a document.
Their checks still run through the same check runner as every other run's, so
whatever bounds the machine's checks bounds theirs.

```yaml
execution:
  document_landings: 2
document_checks:
  - go test ./internal/terms ./internal/doclink ./internal/artifact
```

`document_checks` is the list a document landing runs in place of `checks` and
`path_checks`: the tests that read the governed documents, rather than the
whole suite and never a race check. A project that declares none has its
document landings run `checks` and the path checks the change adds, exactly as
every other run does. A test that reads the documents and is missing from the
list is caught by `landing_checks` on the target branch, if you run the whole
suite there; add it to the list then. The record of the checks a landing
passed names the digest of the list it ran, and its promotion refuses that
record if the list in force has changed since.

Only a change whose every path lies inside the artifact homes — `product.specifications`
with its goals, `product.designs`, `product.decisions`, and
`product.invariants`, each home's `README.md` included — or inside
`docs/parts`, where part descriptions are filed, takes this route.
Anything else is refused from it before any check runs. Independent review and
the promotion through the pull request, and the merge queue where it is on,
are the same as for any run. With `execution.merge_queue` on, the document's
run admits it to the queue and ends, and the queue checks its candidate with
`document_checks` where you declare any, and with `checks` whole where you
declare none; a candidate the queue refuses ends the run with nothing handed
to a developer, and the document goes back to its owner as any document that
did not land does. An entry with no command is refused when the
configuration loads, and `document_landings` may not be negative.

### The checks run on main

`main_checks` is a list the supervisor runs whole on the head of the branch
runs land on, on a schedule of its own: every `execution.main_check_interval`,
four hours unless you say otherwise, and only when the branch has moved since
the last run. It is for a check you have taken off each change and want run on
what has landed instead, such as a race detector over the whole module.

```yaml
main_checks:
  - make race
execution:
  main_check_interval: 4h   # the default; at least 30m
```

Each run reads where the remote has the branch, fetches it, and checks that
commit out in a worktree of its own under the product's state directory. It
never touches your checkout and never moves a branch. Where the remote cannot
be reached it checks the local branch and says so in the run's record. Every
check runs whole there with `execution.landing_check_timeout` as its budget and
no bound on the list, and waits for a place like any other check where
`execution.heavy_checks` names it. The worktree is removed afterwards.

These checks run at a lower priority than the harness's own work, so a suite
that fills the machine does not slow the tracker and the roles while it runs:
on macOS under `taskpolicy -c utility -d throttle`, elsewhere under
`nice -n 10`, and at ordinary priority where neither program is installed. A
run on main therefore takes longer when the machine is busy. The checks of a
developer's change run at ordinary priority.

Every run is recorded with the commit, when it started and ended, and how each
check ended, and `yoyo status` says when the branch last passed and what the
latest run came to where it did not pass. A check that fails is run once more on
the same commit, in the same worktree, with the tests and packages its output
named failing given to it in `YOYODYNE_FAILING_TESTS`, one to a line. A check
that reads the variable runs only those; one that does not runs whole again.
This repository's `make race` and `make race-macos` read it
(`scripts/rerun-failing.sh`). Where that
second run passes, the tests fail under load rather than on the commit: the run
is recorded as passed, `yoyo status` names them, and a warning names them with
both runs' results. Such a run is not a clean run: the last clean commit that
`yoyo status` and a later failure's report name stays the last commit whose run
passed on its first try. Where it fails again, or where the failure named no test and
so is not run again, the run files a critical report naming the commit, both
runs' failing tests, the last commit the checks passed on at the first try, and the commits that
landed between them. Either way the next run waits for the branch to move. A check that could not run is recorded as
such, files a warning naming the commit and the reason (once for a stretch of
tries on one commit), and is tried again ten minutes later rather than at the
next interval; the regular schedule is unchanged. Before each run, anything an
earlier run left at its own checkout path, including a half-written one that
Git no longer lists, is removed, and the checkout itself is given ten minutes.

Because the worktree is removed, a run in which a check failed keeps the output
of each failing test, from the first run and from the run of only those tests
once more, in one file under the product's state directory, in
`main-check-output`, with secrets masked. One test keeps at most 16 KiB and one
check at most 64 KiB across both its runs; a check whose output named no
failing test keeps the end of its output instead. The run's record names the
file, and so do the critical report and the warning the run files, near their
start, so work admitted from the report carries the path to whoever fixes it.
Only the latest 20 runs' files are kept; older ones are removed as each new one
is written.

The schedule is kept in that record, so the supervisor restarting does not
start a run early: the next run is due an interval after the latest one
started. While a run is under way the supervisor waits for it to finish before
it moves onto a new build. A project that lists no `main_checks` runs nothing
on its branch. Both keys may be changed by the development manager.

#### Reading the forge's result instead

Where the forge already runs checks on every push to the branch, as GitHub
Actions does, you can have the supervisor read the forge's result for the
branch's head instead of running anything here for those checks. Name them in
`main_forge_checks` as the forge shows them on the branch's commits; on GitHub
that is the job name. No workflow file or build system is known to the
harness, and nothing is read from the forge while the list is empty, which is
the default.

```yaml
main_forge_checks: [race, test, vet]
main_checks:
  - make test-macos          # a check the forge cannot run stays here
execution:
  main_forge_wait_limit: 2h  # the default; at least 30m
```

Nothing pairs a forge check with a command in `main_checks`. Where the forge's
check stands for one of yours, take that command off `main_checks` yourself;
whatever stays there still runs here on `execution.main_check_interval`, such
as tests only macOS can run. The list is refused when the configuration loads
where it names a check twice or with no name, or where the project's forge
adapter cannot read check results for a named commit.

Every ten minutes the supervisor reads the head of the branch, as above, and,
unless that commit already has a result from the forge, asks the forge once for
the named checks on that exact commit:

- When every named check has passed or failed, the commit is recorded, marked
  as from the forge, with each check's link and how long it ran. A failure has
  its output read from the forge, the failing tests it names recorded, and the
  end of it kept in `main-check-output` as above; it files the same critical
  report a failure here files, naming the commit, each failing check with its
  link, the failing tests, the last commit on which the forge's checks all
  passed and the commits between. It is not run a second time, because the
  forge runs each check on a machine of its own.
- While a check is queued or running, nothing is recorded, and the next look
  tries again, until `execution.main_forge_wait_limit` has passed since the
  head's commit time.
- A check the forge cancelled, skipped or reported in any other state that
  judges nothing is asked once to run again. One the forge has not started at
  all is asked only once thirty minutes have passed since the commit, because
  the forge often has not created its checks right after a push.
- Once the wait limit has passed without every check passing or failing, the
  commit is recorded as could not run, naming each check and why, and files a
  warning. It is never taken as a pass.
- Where the forge cannot be read, the look is recorded as could not run with
  the forge's answer and files a warning, once for a stretch on one commit, and
  the next look tries again.

A head that moves on before its checks finish is passed over: the newer head
carries everything it did. The waiting is never written down, since the wait
limit is counted from the commit's own time; after a restart, a check may be
asked to run again once more. Reading the forge runs nothing here, so it never
holds back the supervisor's move onto a new build.

The forge's results and the runs here go into the same record, each marked
with where it came from, and the branch's standing is worked out for each
separately: a failure from one stays the latest result until a later commit
passes that same source's checks, whatever the other says, and a later run that
could not run does not hide it. `yoyo status` shows a line for each source in
use, such as `Checks on main, from the forge: last passed on main at
1a2b3c4d5e6f` and `Checks on main, on this machine: ...`. Both keys may be
changed by the development manager.

### The checks the merge queue runs

With `execution.merge_queue` on, the harness's merge queue runs checks on the
candidate it lands. A project that says nothing has every configured check in
`checks` run whole on exactly the candidate commit. `merge_queue_checks` names
the ones the queue runs instead: each must be a command written exactly as
`checks` writes it, and each is run whole on exactly the candidate commit.
The list and its digest are recorded with the candidate's evidence, and a
candidate lands only on the list in force when it lands.

```yaml
checks:
  - make test
  - make race CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"
main_checks:
  - make race
merge_queue_checks:
  - make test
merge_queue_race_check: make race CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"
```

`merge_queue_race_check` is the one check the queue adds to the list for a
candidate that needs it. It must be a configured check and must be left off
`merge_queue_checks`, which it needs. The queue adds it when the change's
approved head has no passing result of it and the change touches Go packages.
It is run after the declared list passed and is told only the packages the
change touches, through `YOYODYNE_CHANGED_GO_PACKAGES`, so no change lands
without a race check on its own code. A change whose run recorded a passing
result over the approved head, or whose record says it touches no Go package,
is not checked by it again. Where the record cannot say, the check is added.

A change whose own run narrowed its checks leaves the whole pass to the queue,
as before. It lands only where the queue ran the declared list whole on the
landing commit, every check on it passed, and the approved head carries a
passing race result or the queue ran the narrowed race check; anything less is
refused at the landing. Leave the race check off `merge_queue_checks` only once
`main_checks` runs it on the branch, as above. The queue's checks of a confirmed document
are `document_checks`, not these.

With checks on CI on (`execution.ci_checks`, below) and the project publishing,
the queue runs neither list on a change's candidate: it runs the quick checks
`execution.ci_checks.local` names, and GitHub's required checks on the
candidate's own commit stand in for the rest, as the next section says.

### Checks on CI (`execution.ci_checks`)

`execution.ci_checks` is the switch for moving most of a run's testing to the
forge, described in `docs/designs/checks-on-ci.md`. It is off by default, and
off (or absent) a run's checks, timing and records are exactly what they were.
This setting is the switch and its validation. The GitHub adapter can push a
run's branch, open or update its draft pull request, and read each required
check's result and a failing check's output for a named commit.

With the switch on, a developer run's checks before review are only the ones
named in `local`. When they pass, the harness pushes the candidate commit,
opens or updates its draft pull request, and records the wait on the run: the
commit, the push time and the required checks. The run then holds no developer
slot. `yoyo status` and the dashboard list it as waiting for CI, with the time
waited. A watching `yoyo work` session reads the forge for that exact commit
about once a minute and continues the run when every required check has passed,
when one has ended any other way, when the forge has stayed unreadable for about
five minutes, or when `wait_limit` has passed since the push. Review starts only after every required check passed on that commit. Until the forge's results are themselves integration evidence (a later build), the full checks also run on this machine over the approved candidate before it is promoted, as they do for any change checked in part. A
restart during the wait pushes nothing and carries on with the same wait.

Each look also asks GitHub whether the pull request conflicts with its target,
because GitHub starts no checks on one that does. A conflict ends the wait at
that look, whatever the checks say; an answer GitHub has not worked out yet, or
could not give, is not a conflict. The run takes a developer slot like any
continuation, brings the local target level with the remote's, and replays its
change onto it. Where nothing conflicts, the short local check runs, the new head
is pushed, and the wait starts again on it; a short check that fails there goes
back to the developer as any failing check does, and the repaired head is the one
that replaces the old head. Where something does, the change goes
back to the same run's developer as one of the run's three attempts to bring its
change up to date, the attempts a conflict in the merge queue gets, but made in
the session that wrote the change, because no review has approved it yet; a run
that has already used all three stops for the development manager. Neither spends a repair attempt or a
review round, and neither the full local checks nor a review runs on the
conflicting head. Where GitHub cannot be reached while the target is being read,
the run gives its slot back and tries again five minutes later. The run's record,
`yoyo status` and what `yoyo run` prints say that the pull request conflicted and
what was done.

A required check that failed on the forge goes back to the developer as a
failed check. The harness reads the forge's log, because a developer's sandbox
has no network, and records on the run the failing checks, the failing tests
the log names, and the end of each failing check's output, with terminal colour
codes and secrets removed, in the shape a local failed check is recorded in (so
each check keeps a share of the same 8 KiB a local check's output is held to).
It spends one repair round. After the repair the short local check runs again,
the new commit is pushed, and it needs a result of its own: a result for an
earlier commit is never carried forward. If a failed check's log cannot be read,
the failure still goes back to the developer, naming the check, why its log
could not be read, and a link to it; the full checks do not run on this machine
instead, because the forge has already said the check failed. The harness also
files one warning report for the development manager for that commit, naming
each check whose log it could not read and why.

When the wait ends any other way, the run runs the full declared checks on this
machine over the same commit and goes on from their result, and the reason is
recorded on the run. That happens when a required check has not finished, or
never started, within `wait_limit`; ends cancelled, skipped, or in any state
other than passed or failed; when the forge cannot be read for about five
minutes running (a single failed read is waited out); and when the switch is
turned off during the wait. None of these spends a repair round, because the
cause is outside the change; only a check that fails does.

After that fallback the harness reads the forge once more for the same commit,
when the local checks have passed and again before the approved change is
promoted. An answer it finds is recorded on the run too, and a failure from
either the forge or this machine counts as a failure: a required check that
failed on the forge goes back to the developer as a failing check and spends a
repair round, even though the local checks passed. That failure carries the
failing tests and the end of each failing check's log, read the same way as
above, and not only a link to the forge's page. The other stages of the flow
arrive in later builds.

A push the forge refuses, or a draft pull request it will not open, blocks the
item for the development manager with the forge's own words, because merging
the change would need the same forge. The branch and worktree are kept, and no
repair round is spent.

With `execution.merge_queue` on as well, and the project publishing, the merge
queue checks each change's candidate the same way rather than running its full
checks on this machine too. The candidate runs only the checks `local` names,
in the order `checks` lists them, and, while no name in `required` is a word of
`merge_queue_race_check` (as `race` is of `make race`), that race check told only
the packages the change touches, where the change owes it. Once those pass, the
harness pushes the candidate to its candidate branch and opens the pull request
that carries it, so GitHub runs the required checks on that exact commit. The
independent review runs while GitHub's checks do; the harness reads them every
30 seconds meanwhile, and a required check that fails on the candidate stops the
review. The candidate lands only once its review approved it and every required
check passed on its own commit, read by the harness with the workflow files'
digest and with the target still at the candidate's base. A required check
still running is waited for on the queue's next pass, holding no developer slot.
A failure is the change's, and goes back to its run for a repair, only where the
same check passed at the candidate's base on GitHub; where it failed there too,
the entry waits for the target to move. When a required check fails, the
harness reads the failed job's log on GitHub, with secrets removed, and the
hand-back names each failing Go test the log names, with its package and
whether the change touches it, and keeps the end of the log, as it does for a
check run here (see `failing_tests`). A test whose package line is not in the
end of the log that was read is named without one, and a log that cannot be
read is said as such, with why. A required check GitHub has not
started 20 minutes after the push (or half of `wait_limit`, if that is
shorter), or that ends skipped or cancelled, is asked of GitHub once more: the
request is written down beside the queue with why, and the entry stays at the
head of the queue meanwhile. A check that still ends skipped or cancelled 20
minutes after that request, one that ends any other way but passed or failed,
or one not finished within `wait_limit` of the push or of the request, has the
entry's next candidate run the full checks on this machine instead, with the
reason recorded and no repair spent. A confirmed document's
candidate still runs `document_checks`.

```yaml
execution:
  ci_checks:
    enabled: false
    local: [make fmtcheck, make vet]   # declared checks still run on this machine
    required: [test, race]             # forge checks that must pass on the change
    wait_limit: 1h                     # how long to wait for them after the push
```

- `local` must name checks the project declares in `checks`, written exactly as
  `checks` writes them; a name that is not one is refused when the file is read,
  whether or not the switch is on.
- `required` must not be empty while `enabled` is true.
- `enabled: true` is refused when the project's forge adapter cannot push a
  branch, open a draft pull request, and read check results and output for a
  named commit. The refusal names what is missing. The GitHub adapter, the only
  one shipped, does all four.
- `wait_limit` is 1h when not set.

`yoyo config show --origins` says which file each value came from.

### The companion intent repository's checks

A confirmed document whose home is a companion intent repository
(`intent.repository`) is landed by a run cut from that repository's target
branch, not from the project's code. That run runs `intent.checks` and never
`checks`, `document_checks`, `landing_checks`, `path_checks`, or `install`,
because those are the code repository's commands, and a repository that holds
only documents has nothing for them to build or test.

Where the intent repository is not at the path `intent.repository` names, the
harness has nowhere to cut that run. The confirmed document stays saved in the
conversation that wrote it, and `yoyo status` lists it on the needs-a-human
line as a decision a role made that needs your hand: it names the document,
the work item it answers, the repository and file it goes to, and how long it
has waited, and that work item is not listed as waiting on the architect
meanwhile. Commit the document there yourself, or put the repository where the
configuration says and the harness lands it once it next starts; the entry
clears once the conversation finds the document in place.

When you name no list, the run uses two commands:

```yaml
intent:
  checks:
    - yoyo artifact check --intent .
    - yoyo goals check --intent .
```

`yoyo artifact check` reads every governed document, its index, and the links
written in them, and exits non-zero on a document that is malformed.
`yoyo goals check` reads the goals the same way `yoyo goals list` does and exits
non-zero when a goals document could not be read, a goal is not linked to the
brief, or a goal is not written on one line.

Each command runs in the run's own checkout of the intent repository, with
`YOYODYNE_CONFIG` naming the project's configuration, which the harness sets.
`--intent .` points the command at that checkout, so it reads the candidate
document rather than the checkout the configuration names.

To use a list of your own, write it in the configuration kept in the project's
directory in the machine home, under `intent:` beside `repository:`:

```yaml
intent:
  repository: intent
  checks:
    - yoyo artifact check --intent .
    - yoyo goals check --intent .
    - ./scripts/spell-check.sh
```

A list you write replaces the default whole, so keep the two commands above if
you still want them. An entry with no command is refused when the configuration
loads, and so is `intent.checks` in a configuration with no `intent.repository`:
the list is what a landing into the companion intent repository runs, so it means
nothing without one. An entry may be named in `execution.heavy_checks` like any
other configured check.

### A check that could not run

A check can end a third way besides passing and failing: it could not run at
all. The tool it drives is not installed where the harness runs its checks, or
the service it talks to cannot be reached from there. Such a check has judged
nothing about the change, and a developer cannot repair a missing tool, so
treating it as a failure would spend repair attempts on a cause no change can
fix.

A check says it could not run by printing a line that begins
`yoyo check could not run:`, followed by the reason, on either stream, and
exiting non-zero:

```sh
command -v codex >/dev/null || {
  echo "yoyo check could not run: codex is not installed on this machine" >&2
  exit 1
}
```

It is a line rather than a reserved exit status because a check is usually a
make target, and `make` replaces whatever status its recipe exited with by its
own; the line reaches the harness through any wrapper. A check that exits zero
passed whatever it printed, a check stopped at its time budget was stopped on
time, and the prefix with no reason after it is not recognized, so each of
those is judged as it always was.

A check the machine refused to start could not run either, without printing
anything itself. On macOS, while the Xcode licence is unaccepted or Apple's
developer tools are missing, `make` and the tools beside it exit
before doing anything (`make` with status 69) and print the same line for every
target. A check that exits non-zero with one of those lines is recorded as could
not run, with the reason `the machine refused to start it:` followed by the
line. Only those few known lines count; any other message is judged as the
failure it looks like.

A check that could not run:

- spends no repair attempt and does not stop the change: the checks after it
  still run, and if they pass the change goes on to review and can land;
- is said on the run as could not run, naming why: in the reviewer's evidence,
  in the run's notes on the work item, under the run in the list of recent runs
  `yoyo status` prints, and in the run's record as `check_stage.could_not_run` and
  `checks_passed.could_not_run`;
- makes no landing red: a landing check that could not run is named in the
  landing's line and the rest decide whether it is green.

A check that could not run lets a change go on only beside a check that ran
and passed. When every configured check could not run, nothing verified the
change, so it is not reviewed or integrated. Instead the run stops with the
cause `no-check-ran`: the item is blocked with a note saying no check verified
the change and naming each check and why it could not run, the branch and
worktree are kept, and the stopped run is put on the development manager's list.
No repair attempt and no review round is spent on it, and it counts toward no
hold on new work. A project with a single check meets this whenever that check
cannot run.

What stops every check is usually the machine, so every other ready item would
stop the same way. The session that started the run therefore says so once and
starts no new work.

Where the harness recognises the cause, the hold waits on a follow-up
(see [the follow-ups design](designs/follow-ups.md)). The causes it recognises
are an Xcode license nobody has accepted and a tool missing from the search
path. The follow-up carries a check the harness runs itself:
`xcodebuild -license check` passing, or the tool being found on the search path.
The watch session runs open follow-ups' checks at the top of its polls: an
environment check every 10 minutes, any other check every 5 minutes, one at a
time. Each check's result is recorded on its follow-up only when it changes, and
a check that cannot be run counts as not passed and says why. Once the check
passes, the harness closes the follow-up with the time, releases the hold,
starts work again, and says so. The message goes on the watch log `yoyo status`
prints and in the channel. The development manager, who waits on the follow-up,
is told by a report addressed to her, which is put in front of her next pass.
Nothing else re-checks the cause: no run is started to find out. The two
intervals are fixed for now. The settings the design names for them,
`follow_ups.check_interval` and `follow_ups.command_check_interval`, do not
exist yet; they come with the follow-ups' deadlines.

A provider whose login has lapsed is handled the same way. The outage waits on
a follow-up whose check asks the provider whether it is logged in, and is
cleared when that check passes. If the follow-up cannot be written, the outage
stands and the session says why; it does not ask the provider itself.

A cause the harness does not recognise gets no follow-up. For that cause the
session keeps the old behaviour: it starts no new work for the interval
`execution.usage_limit_unknown_reset_pause` gives (30 minutes by default). After
that it starts one run, however many developer places are free, to find out
whether the checks can run again, and starts nothing else until that run ends.
If the checks ran, work goes on as normal; if not, it holds again for the same
interval. The operator's own pause is never released by a follow-up.

A real failure is still a failure: a check that ran and exited non-zero without
that line is handed back to the developer exactly as before, whatever another
check said. So is a check that printed the line and whose output also names a
failing test or package (a `--- FAIL:` line, a `FAIL` package line, and the
like): one step of it could not run and another ran and failed, or the code
under test printed the line itself, and a failure wins over the line.

Every change that goes on without a check is a change nothing checked that
way, and each run says so only on itself. So once the same check has been
unable to run on several changes in a row, `yoyo status` says so on its fourth
line, under the development manager, naming the check, how many changes, and
since when. A change the check runs on clears it, and so does changing the
check's command or taking it out of `checks` and `path_checks`, because a check
is known by its command:

```yaml
execution:
  could_not_run_before_status: 3   # the default
```

A run whose checks stopped before reaching the check neither counts toward the
number nor clears it.

Claude Code reports how much of each account's usage limits is used on nearly
every invocation, and the harness records the latest reading of each limit;
the Spend section of the dashboard and `yoyo status` show it as information. A limit
past this share used is also shown as degraded capacity among the dashboard's
factory problems, until a reading below it arrives or the limit resets. It
changes what is shown and nothing the harness does — the provider's own refusal
is still what stops work:

```yaml
execution:
  usage_window_degraded_percent: 90   # the default
```

### Naming a failed check's failing tests

When a check fails, the harness can record which tests failed and which file
each one is in. It does not know any language's test output, so it learns this
from you: `failing_tests` says how a check's output names its failing tests.
A check you declare nothing for is recorded exactly as before.

```yaml
failing_tests:
  - checks: [make test, make race]
    test: '^\s*--- FAIL: (?P<test>[^\s/]+)'
    file: '^\s+(?P<file>[^\s/:]+_test\.go):[0-9]+: '
    group: '^FAIL\s+(?P<directory>\S+)'
    strip_prefix: example.com/shop
```

Each entry is a reading, and these are its keys:

- **`checks`** names the checks it applies to, the way
  `execution.heavy_checks` names them: `make test` is every configured command
  that is `make test` or begins with `make test` and a space. Where two
  readings name the same command, the longer name wins. A name that matches no
  configured check is refused when the configuration loads.
- **`test`** is a regular expression for a line that names a failing test. Its
  `(?P<test>...)` group is the test's name. If the same line also names the
  file, a `(?P<file>...)` group says so and `file` can be left out.
- **`file`** is an expression for a line that names the file the failing test
  above it is in, by its `(?P<file>...)` group. A line it matches when no test
  is waiting for a file is ignored.
- **`group`** is an expression for a line that ends a set of failing tests and
  says which directory their files are in, by its `(?P<directory>...)` group.
  Leave it out if the file names are already complete paths.
- **`strip_prefix`** is taken off the start of each directory `group` names, so
  a name the test runner prints, such as a Go import path, becomes a directory
  in the repository. A directory equal to it is the top of the repository.

Each expression is matched against one line of the output at a time, and uses
Go's regular expression syntax. An expression that does not compile, or lacks
the group it needs, is refused when the configuration loads.

The example above is the reading for `go test`. It prints `--- FAIL: TestName`
for each failing test, with a subtest counted under its test. It then prints
lines such as `    cart_test.go:12: ...` naming the file the test failed in,
and then `FAIL<tab>example.com/shop/internal/cart` for the package. Taking the
module path off the package gives `internal/cart/cart_test.go`. A runner that
prints the test and its file on one line needs only `test`. For pytest:

```yaml
failing_tests:
  - checks: [pytest]
    test: '^FAILED (?P<file>[^:\s]+)::(?P<test>\S+)'
```

**What is recorded.** After a check that ran and exited non-zero, the run's
record lists each failing test with its file, under
`check_failure.failing_tests`. The check's failure output, which goes to the
developer, the work item's notes and the development manager's list, says the
same in one line. A merge queue candidate that is handed back over a failed
check names the failing tests in the reason it is handed back with: each test,
the directory its file is in (for Go, its package), and whether the change
touches that directory, judged as described below against the paths the
candidate changes. The hand-back also keeps those tests whole and the last
4 KiB of what the check printed, with secrets removed, and gives both to the
run's record under `check_failure`, and the last 2 KiB of the output to the work
item's note and the development manager's list. The output is kept for every
check that failed, including one no reading applies to, such as `make vet`.
A required check GitHub runs is named from the failed job's log instead, each
test with its package, as "Checks on CI" above says. At most twenty tests are
listed, and the line says how many more there were.

**When the output cannot be read that way.** The reading is all or nothing. If
any failure in the output cannot be named as a test with its file, the record
says so and why, and lists no tests. Examples are a package that did not build,
a test binary that ran out of time, a test whose failure line points at a file
that is not a test file, or output that stops before the line saying where the
tests were. The check is then handled exactly as it would have been without a
reading.

**Whether the change touched them.** Where the tests were named, the run's
record also judges each one against the paths the change touched, under
`check_failure.touched_tests`. A test is touched when its own file changed, or
when any changed path is in the same directory as its file; a deleted file
counts, and so do both the old and the new path of a renamed file. The record
says whether the failure is confined to tests the change does not touch, and
why: that needs every failing test named with its file, none of them touched,
and at most five of them. Anything else is an ordinary failed check. The design
also lets a project's change-aware analyser add tests to the touched set, but
no setting declares one yet, so the path rule decides alone.

**Running those tests once more.** Where a run's check fails only in tests the
change does not touch, the harness runs those tests once more, on the same
commit, before any repair attempt is spent. It runs the check's own command
again under the check's own time limit, with the tests named in
`YOYODYNE_FAILING_TESTS`, one to a line: each test's name, then the directory
of each test's file as `./dir` (`.` for the top of the repository). It knows
nothing of your test runner, so a check narrows itself by reading the variable;
one that does not read it runs whole again. This repository's `make test`,
`make race` and `make test-macos` read it (`scripts/rerun-failing.sh`).

- The rerun is written on the run's record, under `untouched_reruns`, before it
  starts. Each check stage gets one per candidate commit: the checks before
  review, and the checks over the merge candidate before it is promoted. A
  restart of the harness finds the rerun it already spent and never grants a
  second for the same stage and commit. A new candidate commit starts again.
- If every rerun test passes, the check counts as passed, the checks after it
  run, and no repair attempt or review round is spent. The record keeps the
  first failure with its output beside the passing rerun, and the reviewer is
  shown every test that failed and then passed, with the first failure's
  output.
- If a test fails again, or the rerun is stopped by its time limit or cannot be
  started, the first failure is handled as an ordinary failed check, exactly as
  it would have been without the rerun.
- It is separate from the two runs again of a check stopped by its time limit:
  neither counts toward the other.
- The merge candidate is still checked whole before it is promoted, even where
  the checks before review already ran whole, so a test that passed only when
  run once more runs again before the change lands.

The run on the base commit after a second failure, and the dashboard's count of
tests that failed and then passed, are later work (see [the design for failures
in tests a change does not
touch](designs/recoverable-and-terminal-failures.md#a-check-that-fails-only-in-tests-the-change-does-not-touch)).
A reading by itself only describes a failure: a check no reading names, or one
whose failing tests could not be named, fails or passes exactly as before.

`failing_tests` is a configuration key. A running part of the product on a
build from before it refuses a file that carries it, so restart the product
after upgrading and before adding it.

## Scheduling ready work

`yoyo run <id>` is you naming an item. `yoyo work` is the harness choosing:

```yaml
execution:
  max_concurrent_developers: 1   # the default
```

It reads the admitted work in the order you set — highest priority first — takes
the items the tracker itself reports as ready to pull, and starts as many of them
at once as this leaves free. Each run gets a worktree and a branch of its own,
and the command returns once every run it started has ended. `--limit <n>` stops
it after that many runs; without one it drains what is ready, and
[`--watch`](#watching-instead-of-draining) keeps it open instead.

Nothing about running several at once relaxes anything. Capacity is enforced at
the reservation rather than by the scheduler, so two schedulers, or a scheduler
and a `yoyo run` beside it, share one limit rather than getting one each — a run
that loses the race for the last slot is reported as declined, not as a failure.
Integration stays serial: at most one promotion into a given target branch
happens at a time, and a change whose target moved while it was being reviewed is
replayed onto where the target went and promoted by fast-forward — or, on a
target the forge protects, replayed the same way and then landed through its
pull request rather than by a local fast-forward
([a protected target lands through its pull request](#a-protected-target-lands-through-its-pull-request)).
A replay that conflicts is handed back to a developer to reconcile on top of
the target, and the result is checked and reviewed again. Each of the first
three conflicts is one of the run's reconciliation attempts, made in a new
session and spending no repair attempt; the fourth stops the run for the
development manager, whatever repair attempts are left. Nothing is ever forced.

Thirteen things keep an item out of a pass, reported at two different grains. The
first ten are named against the item, because nothing else would report that
this item was passed over; the last three are facts about the pass rather than
about any one item.
[How work flows](work.md#letting-the-harness-choose-the-work) lists the same
thirteen in the same order, and a test fails when the two lists differ:

<!-- selection-rules: the same names, in the same order, as docs/work.md and docs/configuration/runs.md; internal/doclink/selectionrules_test.go holds them together -->
1. **An unresolved directive** withholds the item until a person resolves the
   directive, and is named in the directive's own words.
2. **Unfinished children that carry its execution** withhold a container while
   any child it was broken into is queued, blocked, or claimed, and release it
   once the last of them leaves the backlog.
3. **A race with work in flight** withholds an item that shares an epic
   decomposition or files with a run in flight, and releases it at the first
   pull after that run ends. Files alone never hold a priority-0 item behind a
   run over less urgent work.
4. **A conversation executor** withholds an item whose `executor` names a
   persona conversation from every developer run; nothing clears it, and what
   moves the item is somebody opening the conversation it names.
5. **Parking** withholds an item the Lead Product Manager parked however far the
   queue drains, and only her `unpark` releases it.
6. **The needs-design label** withholds an item labelled `needs-design` from
   every start the harness chooses until a document in docs/designs naming the
   item lands and the label comes off, which the development manager does by
   hand for now; a run already going on the item carries on, and one you name is not held.
7. **A hold** withholds an item whose stopped run left its change on a branch,
   or whose publication did not finish, or whose approved change is still in
   the merge queue, until the development manager's decision is carried out,
   the escalation is answered, `yoyo reconcile` settles the publication, or the
   queue lands the change or records handing it back on the run. A queue entry
   that was released but whose hand-back the run does not record still holds
   the item, so its blocked status is never cleared as left over and no fresh
   run starts beside the approved change.
8. **A step only a person can take** withholds an item that declares a
   `human-gate:` nobody has recorded taking, and only a person's
   `yoyo gate record <name> --for <item>` releases it; closing an item never does.
9. **A prerequisite the tree does not meet** withholds an item that pinpoints
   code the repository no longer has, or says in its own words that something
   must land first; a pinpoint releases it when the code lands, and a sentence
   when the item is amended or the dependency recorded.
10. **A label another slot prefers** withholds an item every free developer slot
    walked past for its preferred label, and the next slot with no preference to
    come free — or the preferring slot, once its label's work is exhausted —
    releases it. A priority-0 item is never walked past for a label, except by
    a slot marked dedicated to its label, which leaves it to the other slots.
11. **The tracker not calling it ready** withholds an item with unfinished
    dependencies or a status that is not open, and the tracker's own readiness
    releases it.
12. **A run already in flight for it** withholds the item while that run lasts,
    and the run ending releases it.
13. **No free developer slot** withholds everything once the slots are taken,
    and any run ending releases one.
<!-- /selection-rules -->

Parking is the one to know about if you watch the queue: it is how deferred
work stays admitted without being pulled, and it exists because on 2026-08-27 a
draining queue reached work a scope decision had put off, started it, and spent
$34.38 on a run nobody wanted. A priority cannot do that job — the bottom of the
order is the last thing pulled, not the thing never pulled. The conversation
executor is the same kind of marker for work a role does in conversation rather
than in a developer run.

The children rule is there because a decomposed epic and the child doing its
work are both reported as ready, and starting both buys the same change twice —
two developers over one file, the second of them guaranteed a conflict at
integration. A race is sequenced behind the run it would have raced rather than
started beside it, named with that run and what the two share — the epic one of
them was broken out of and the other is, or overlapping files. Two items merely
filed under one epic are not racing:
an epic is as often a heading as it is one piece of work broken into several,
nothing tells the two apart from the outside, and holding every child of a
heading behind whichever started first serializes the queue rather than
declining a race. That one
is a wait rather than a refusal: the conflicts are re-read at every pull from
what is actually in flight, so the item is pulled at the first pull where the run
it would have raced has ended, and the slot the hold freed is spent on the next
item down the order that races nothing. A priority-0 item is not held behind a
run over less urgent work for sharing files with it: it is started, and the
less urgent change is the one likely to replay. It still waits behind a run
over the epic it was broken out of. An item says which files it will change
by naming them after `conflict-surface:` on a line of its own, in its title,
description, design guidance, or acceptance criteria; an item that declares
nothing has those same fields read for the files it plainly names, and that
inference takes only a path with a separator and an extension on the end, because
a surface invented out of prose would hold unrelated work back. An item the tree
is not ready for — one that pinpoints a `file:line` or a package-qualified
symbol the repository no longer has, or that says in its own authored words that
something must land before it starts — is named with the unmet prerequisite and
routed to the [triage docket](#triage-thresholds) rather than
to a run; [how work flows](work.md#letting-the-harness-choose-the-work) says what
the two readings are, and what the executor, parking, and hold rules each
record. An item every free
[developer slot](#a-developer-slot-that-prefers-a-label) walked past for its
preferred label is named as left for another slot, with the slot and what it
pulled ahead of the item: it waits on nothing about itself. An item that
declares a step only a person can take — named after `human-gate:` on a line of
its own, in those same authored fields — is passed over with that step and what
records it both named, until somebody has recorded taking it with `yoyo gate
record <name> --for <item>`. That one is neither a wait nor something any run
clears: closing a work item does not pass it, which is the whole reason it
exists. The act is recorded against the item that declared the gate and passes it
there and nowhere else, so a name a later item declares again is a step somebody
still has to take. See
[a step only a person can take](work.md#letting-the-harness-choose-the-work) for
what it replaced. The last three
rules are reported as facts about the pass — the
stop reason names which of them ended the choosing, and a pass that got as far as
reading the queue prints how many items were admitted, how many the tracker
called ready to pull, and how many slots were taken. Those are counts rather than
a list on purpose: naming every unready item would print a line per backlog entry
on every pass and bury the deferrals worth reading. A pass that stopped before
reading the queue at all — held intake, or every slot already taken — says
nothing about the backlog rather than reporting zeroes it never looked up.

A decided repair or re-run is fired by the same pass. One that builds on a
change a run already wrote and kept — a repair of a stopped run whose branch or
worktree is still there, or a re-run of a run whose branch is still there,
whatever stopped it, which starts from that change,
like the harness's own continuations and a finished merge — takes a freed
developer slot ahead of fresh work of any priority, whatever label the slot
prefers, the highest priority first among several, and its reason names the
ready work of higher priority it went ahead of. Every other decision goes ahead
of ready work at its item's priority or below and behind ready work of a higher
priority, oldest decision first. A confirmed document waiting to land takes no
developer slot at all: it is counted against `execution.document_landings`
rather than `max_concurrent_developers`, and starts as soon as a document
landing frees, whatever the developer slots hold; nothing already running is
stopped for it.
[How work flows](work.md#letting-the-harness-choose-the-work) has the whole
rule; it changes no gate and nothing a decision costs.

A fourteenth thing deliberately keeps nothing out: an item whose goal was amended
after it was admitted is pulled exactly as it would have been, and what changed
goes into the run's recorded reason instead. See
[what a change upstream leaves stale](#what-a-change-upstream-leaves-stale) for
why staleness reports rather than decides.

`max_concurrent_developers` cannot exceed the number of developer `instances` you
configured, and the default of `1` is deliberate: raising it is a decision about
your machine, and [how long a check may take](#how-long-a-check-may-take) is the
setting that has to move with it.

More than one run means more than one process writing to the tracker, and `bd`
does not protect two writes to one item from each other: two notes appended to
one item at the same moment can leave only one of them, with both commands
reporting success. So the harness queues its writes to any one item, across
every process using the same tracker, on a lock file per item under
`yoyodyne-writes/` in the tracker's own directory (`.beads/` in an ordinary
checkout). That directory is found the way `bd` finds it, so a process reaching
the tracker from a subdirectory, a linked worktree, or a redirect queues on the
same lock. Writes to different items do not wait for each other.
A write that waits longer than the tracker command limit for the one ahead of
it fails with an error rather than going ahead unqueued. The queue covers the
harness's own writes only: a `bd update` typed by hand is not in it.
[The diagnosis](diagnoses/yoyodyne-ifd-433-23-concurrent-writes-to-one-item.md)
has the measurements.

### A developer slot that prefers a label

Each unit of `max_concurrent_developers` is a **developer slot**: the capacity
one developer run takes. By default every slot pulls in the order you set. A
slot can instead prefer a **label** — the tracker's own labels, which the
Lead Product Manager and the development manager put on work items — and then it
pulls the ready work carrying that label first, wherever that sits in the
order below priority 0, and the rest of the backlog only when none of its
label's work is ready.
On 2026-09-19 the operator directed that one of Yoyodyne's own developer
[seats](terms.md#the-register) — one running developer, as against the slot,
which is the capacity it fills — be dedicated to the `reliability` label, and
this is the block that does it, by giving the slot that seat fills a preference
for the label. The block is the operator's to paste into the project's
configuration by hand, because `.yoyodyne/` is a
[protected path](#protected-paths-in-a-developers-change) no run may write, so
a project whose file does not yet carry it has a reliability seat that is
directed and not yet configured:

```yaml
execution:
  max_concurrent_developers: 3
  developer_slots:
    - prefer: [reliability]   # developer slot 1 pulls reliability-labelled work first
    # slots 2 and 3 are not named, so they prefer nothing
```

The reliability label means, in the operator's words, bugs, anything that
keeps the system from stalling, and anything that keeps the system from making
mistakes. The admission practice that goes with it, from the same day: every
item admitted under the reliability directive, every bug, and every stall or
mistake fix carries the `reliability` label from admission, put on by the
Lead Product Manager's `labels` field in the same write that admits the item, so the
item never exists unlabelled. The [conversation guide](guides/conversation/proposals-and-the-backlog.md#backlog-state-that-has-stopped-being-true)
states the same practice where it describes the `labels` and `label` actions,
in the section on an item's tracker state.

`developer_slots` is one entry per slot, in slot order, and it may be shorter
than the capacity — the slots it does not name prefer nothing — and never
longer, because a preference for a slot the capacity does not have is one
nothing would ever act on, so a longer list is refused when the file loads. An
entry names the labels it prefers under `prefer`, any one of which on an item is
enough; an entry written as `{}` or with `prefer: []` is a slot with no
preference, which is how the first slot is left alone and the second given one.
A slot may prefer more than one label, and more than one slot may prefer the
same label. Each label is held to the rule the tracker's actions hold a label to
— one word of letters, digits, dots, underscores, and hyphens, up to 64 bytes —
and compared exactly, so `Dashboard` and `dashboard` are two labels. A list in a
later layer replaces an inherited one whole, as `checks` does.

**What a preference changes is which item a slot pulls first, and nothing
else.** The item a preferring slot starts is claimed, developed, checked,
reviewed, and promoted exactly as it would be from any slot, under the same
contract and the same authority table. Configuration selects what a slot pulls
and never widens what it may do.

Three things follow from a preference, in the order a pull applies them:

- **A preferring slot pulls its label's ready work first.** With the example
  above and a reliability-labelled bug at priority 2 under an unlabelled item
  at priority 1, slot 1 pulls the bug ahead of the unlabelled one; the run's
  recorded reason says it was pulled into developer slot 1, which prefers the
  reliability label the item carries. This holds against priority 0 too: a
  preferring slot takes its label's ready work ahead of priority 0 work that
  carries none of its labels, whether or not it is marked `dedicated`, and no
  setting, timer or wait changes that. A priority 0 item that no slot's labels
  cover is taken by a slot with no preference, in the order, or by a preferring
  slot once none of its own label's work is ready. While every free slot has
  its own labelled work instead, the pass reports the item as waiting for a
  developer slot with none of its own labelled work ready, naming it and what
  the slot took, and [`yoyo status`](operations.md#where-the-harness-stands-the-four-lines)
  says how long it has waited.
- **A slot with no preference leaves labelled work to a preferring slot that is
  free to take it.** With slots 1 and 2 both free, the reliability item goes to
  slot 1 and slot 2 takes the next unlabelled item down the order. Where no
  preferring slot is free — the seat in slot 1 is working on one reliability
  item and another is ready — the label is only a preference, and slot 2 takes the
  reliability item in the order like any other. A label dedicates capacity to
  its work; it never withholds the rest of the machine from it.
- **A preferring slot never idles on an empty label.** Once none of its label's
  work is ready, slot 1 pulls from the rest of the backlog in the order like a
  slot with no preference, and its recorded reason says it fell back. The next
  reliability item admitted is pulled the next time slot 1 is free.

A replay test in `internal/orchestrator` reads the block above out of this
document, loads it as a configuration, and drives the scheduler over it, so the
example is held to doing what these three points say rather than described as
doing it.

A run's record can name the slot it occupies. Where it does, that is the run's
slot and no other: a change of labels, a different start order, a restart, or a
lowered `max_concurrent_developers` never moves it, and a run whose recorded
slot lies beyond the capacity is reported beyond the slots, keeping its number.
The one move is a run taken up again — a repair, a continuation, or a run picked
up by a new worker after a restart — while another run holds its recorded slot:
it goes on in the lowest free slot instead of waiting, records that slot, the
one it moved from, when, and why, says so in its history and on its status line,
and reads its sub-agent setting from the new slot. A run that keeps its slot's
endpoint pair moves the same way and is switched to the new slot's own
endpoints — that slot's pair, or the developer's own endpoint where the slot has
none — so no slot runs another slot's pair; the earlier and the new endpoints
and the configuration revision of each are recorded with the move, its
unfinished developer operation is kept as it stood, and its next developer
attempt starts a new session on the new endpoints rather than resuming the old
one. Every path that takes a run up again hands the store the slots'
endpoints: the pipeline's own, a decided repair, a continuation after a silent
provider stream or at the checks, a resumed merge, the merge queue's attempt to
bring a change up to date, and the reconciling sweep's. While no slot is free
the run waits for any slot to free, not for its own, and its record and its
work item say every developer slot is occupied. When two runs that recorded one slot are due to be continued in one pass,
each goes on in a free slot of its own, the older first.
A run the scheduler pulled into a slot records that slot in every project, or
the first free one, in the order below, where that was taken by the time the run recorded it, and
then its selection reason names the slot it runs in. The recorded slot is also
where the run's sub-agent setting is read from
([developer sub-agents](#developer-sub-agents-on-a-cheaper-model)). A run started with no slot named — a re-run or
fresh run a development manager's decision started, or a run started by name —
records the first free slot in the order the slots' preferences place it: a
slot preferring one of its labels, then a slot preferring nothing, then any
other. A run taken up again whose record names no slot records the first free one,
in the same order, as it is taken up. So the health check's list of what holds each slot and
the running line of `yoyo status` name the slot the record names. For a run
recorded before slots were, or one that found no number free, which slot a run is in is read off what is in flight against what the slots prefer, the same way every
time, by the scheduler and by `yoyo status` alike. A run over labelled work is in a slot that prefers its
label while one is unassigned, and everything else is in a slot with no
preference first and in a preferring slot only once those are full — which is
that slot having fallen back. Labels are read from what each run recorded at
its claim, so a run started by `yoyo run` counts against the slots exactly as a
scheduled one does. Where any slot prefers a label, the running line of
[`yoyo status`](operations.md#where-the-harness-stands-the-four-lines) says which slot each run is in and what that slot
prefers, and names each free slot with its preference under the runs; where
none does, the line reads as it always did. [The dashboard's Running now
section](operations.md#watching-from-a-browser-the-dashboard) names every slot whatever it prefers: each run's
slot with its preferred labels, a slot with none said to prefer no label, and
each idle slot listed under the runs. An item the only free slots walked
past for their label — an unlabelled item ranked above the reliability item
slot 1 pulled, with no other slot free — is reported by the pass as **left for
another developer slot** rather than as deferred, naming the slot and what it
pulled ahead of the item: the item waits on nothing about itself, and what
takes it is the next slot with no preference to come free, or slot 1 once its
label's work is exhausted.

#### A slot dedicated to its label

A slot that prefers a label may also be marked `dedicated: true`. It is
ordered exactly as any slot that prefers a label: its label's ready work ahead
of priority 0 work that does not carry it, as above. What the mark still
changes is how the slot is named: the recorded reason and the running line of
`yoyo status` say it is kept for its label rather than that it prefers it.
Preferring a label is how a slot is given to one kind of work whose items sit
below priority 0 — how teams share one repository, say — without raising those
items to priority 0, which would pull them into every slot:

```yaml
execution:
  max_concurrent_developers: 3
  developer_slots:
    - prefer: [reliability]
    - {}
    - prefer: [team-development]
      dedicated: true   # slot 3 is said to be kept for team-development work
```

The order a freed slot that prefers a label, dedicated or not, takes work in
is:

1. work on a change a run has already written and kept, carrying its label;
2. such work carrying any other label, or none;
3. fresh ready work carrying its label, in the Lead Product Manager's order —
   highest priority first, then, within one priority, the items she placed
   first (earliest placement first), then oldest admitted;
4. the ordinary order every other slot uses.

The first two are the operating rule that work on a change a run already wrote
goes first on every slot; a slot that prefers a label only puts the work on
its own label first among it, and then takes the rest by priority and then by
longest wait. The last is why such a slot never sits idle: with none of its
label's work ready it takes the ordinary order, and its run's recorded reason
says it found none of that work ready.

Where some slot is dedicated, the running line of `yoyo status` says what the
slot is doing in plain words: a run in it is either working on work carrying
its label, or working outside its label because none of its work was ready,
and a free dedicated slot is said as kept for its label. A ready priority 0
item that no slot's labels cover, walked past by a slot taking its own label's
work with no other slot free to take it, is reported by the pass as waiting for
a developer slot with none of its own labelled work ready, naming the item and
what the slot took instead, each by its title with its identifier after it;
status adds how long it has waited, and sets no limit on the wait.

Two configurations are refused when the file is read, naming the slot and
why: a slot marked dedicated that names no label under `prefer`, and every
developer slot dedicated. A list shorter than `max_concurrent_developers` always leaves a slot
undedicated. `dedicated` is a new key, so every running part of the product
has to be moved onto a build that reads it before a project's file carries it.

### Developer slot endpoints

A developer slot may name an ordered pair of endpoints under
`execution.developer_slots[].routing`: a primary the slot's runs start on, and
one alternate they move to when the primary reaches its usage limit. Developer
runs use it, as [below](#what-a-developer-run-does-with-its-slots-pair); the
reviewer has a pair of its own, which reviews use as
[below](#what-a-review-does-with-the-reviewers-pair), and the four-slot mapping
in the design is a configuration somebody has to apply. Accepting or printing a
pair does not mean a run has used it: the run's own record says what it used.

```yaml
execution:
  max_concurrent_developers: 2
  developer_slots:
    - number: 1
      prefer: [reliability]
      routing:
        enabled: true
        primary: {provider: codex, model: gpt-6.1-sol, account: codex-account}
        alternate: {provider: claude-code, model: opus, account: default}
    - number: 2
      routing:
        enabled: true
        primary: {provider: claude-code, model: opus, account: default}
        alternate: {provider: codex, model: gpt-6.1-sol, account: codex-account}
accounts:
  default:
    provider: claude-code
  codex-account:
    provider: codex
agents:
  developer:
    instances: 2
```

The list still names slots in order. An optional `number` must equal the entry's
one-based position and fit within `max_concurrent_developers`; duplicates, zero,
negative numbers and reordered numbers are refused. Unlisted slots retain their
existing defaults. `prefer` continues to choose work and does not choose an
endpoint.

An explicit `routing` pair takes precedence over shared developer defaults and
`execution.developer_models` label rules. Without a pair, the first matching
label rule still wins, followed by the shared developer model. Both `primary`
and `alternate` blocks are required. The primary inherits omitted provider,
model, account, model version and effort from the developer agent. An explicit
model clears an inherited version pin; `model_version` may supply its own pin.
The alternate must name a model, inherits provider and account from the resolved
primary, and inherits effort from the developer agent rather than from the
primary's override. It may also name its own `model_version` or `effort`.

`enabled` controls fallback and defaults to false. A disabled pair still selects
its primary, retains its alternate, and validates both. A same-provider alternate
with a different supported model is allowed. Identical resolved endpoints,
unknown providers or accounts, incompatible authentication, unsupported roles
or access, and incompatible model versions or effort are refused. Validation
collects the invalid fields rather than reverting to shared defaults. Capacity
and credential availability are checked at launch, not by this resolver.

The reviewer uses its own `agents.<reviewer>.backend`, `model`, `account`,
`model_version` and `effort`, plus its own `failover` block for the alternate.
It never inherits the developer slot pair or label models. `failover.effort` is
accepted only for developer and reviewer run endpoint resolution. The alternate
retains the existing `enabled`, `provider`, `model` and `account` keys and also accepts
`effort`. For these run endpoint pairs, inherited effort is validated separately
on each endpoint; an explicit `effort: ""` passes no effort, so that endpoint's
provider uses its own configured level (for Codex, the Codex configuration; for
Claude Code, its own resolution).
An incompatible inherited level is refused rather than silently dropped, and a
reviewer alternate must support the reviewer's read-only access. Disabled
reviewer alternates are validated too.

`yoyo config show --effective --origins` prints the configured pairs and their
source layer. The run endpoint resolvers additionally return the selected
provider, adapter version, model, account alias, effective effort, field origins
and configuration revision for later persistence. They do not read authentication
files or include the path of any provider's home directory. The configuration reload API loads and
validates a complete replacement before accepting it; rejection returns an error
and preserves the last valid configuration and any previously resolved selection.
The caller serializes reload and records the error. A watching session reads
the configuration again at every pull, so a run it starts pins its pair from
the configuration that pull read, and nothing a later pull or reload reads
changes a pair a run has already pinned.

#### What a developer run does with its slot's pair

Only a slot with a `routing` pair is affected. In a project that names one for
any slot, every run records the slot it occupies; a run in a slot without a
pair records nothing more and runs exactly as it would in a project with none.

- **The pair is pinned when the run starts.** Before the run claims its work
  item, its record takes the slot, both endpoints with the configuration key
  each field came from, whether fallback is on, and the configuration's
  revision. The run starts on the primary. A repair, a reissue after a wait, a
  restart, and a later configuration change all read the pair off that record,
  so editing the slot's pair or its label rules reaches new runs and never one
  already going. A run the scheduler pulls into the slot is refused before it
  claims anything if the primary's provider is not installed or not logged in,
  as a run with no pair is for the developer's.
- **Every invocation is an attempt under a logical operation.** The first
  attempt at the item is one operation, and each repair answering a recorded
  failure is another. A reissue after a wait, a relaunch after a dropped
  connection, and a restart stay in the same operation. Each provider launch is
  a separately recorded attempt, written into the run's record before the
  provider can begin work, so a harness that dies at any point leaves a record
  it can recover from without starting a second provider beside the first.
  After a restart the harness first settles the last attempt: one that never
  began is launched again under its own identity, one that stopped without a
  result is recorded as interrupted, and one that may still be running is
  waited for, for up to two minutes, after which the run stops with the reason,
  its work kept, rather than launching beside it.
- **One switch per operation, for a usage limit only.** When the provider
  refuses the primary for its usage limit, the operation moves to the alternate
  at once, without waiting the limit out, provided `enabled` is true. Where the
  primary is already known to have reached its limit — a refusal recorded
  against that account and model that has not reset and that no served
  invocation has lifted since — the alternate serves the operation's first
  attempt, and no attempt is recorded on the primary. A login nobody has
  renewed, a provider nobody can reach, an overloaded server, a dropped
  connection, a failing check, and a reviewer's finding are answered exactly as
  on a run with no pair, and never move an operation. A same-provider alternate
  on another model switches the same way.
- **The alternate is checked before it is used.** It must still be a provider
  allowed to serve the developer, on an account the configuration declares,
  installed, logged in, and not itself known to be limited. One that fails a
  check leaves the operation on its primary, waiting the limit out as a run
  with no pair does, with the reason recorded on the operation; the switch is
  not spent, and the alternate is checked again before the next attempt.
- **Once moved, the operation stays.** Every reissue, wait, and restart of that
  operation stays on the alternate, and an alternate that is limited too is
  waited out where it is. The next operation — the next repair — starts on the
  primary again with a switch of its own. A switch spends no repair attempt and
  no relaunch, and resets neither; the usage-limit wait budget and the
  relaunch budget cover the operation across both endpoints.
- **A new endpoint starts a new session.** An attempt on the same provider,
  account and model as the run's last one resumes its session. An attempt on
  any other endpoint — the other provider, another account, or another model of
  the same provider — is given a new session and told what the run recorded:
  the run and its branch, the files the change touched, the developer's last
  summary, and the work item's context; the failure a repair answers is in its
  prompt as always. The change itself is in the worktree, committed on the
  run's branch. No session identifier or credential passes from one endpoint
  to another.

The run's record holds the pinned pair, each operation, each attempt's
endpoint, whether its process was confirmed stopped, how it ended, and which of
the run's logged events carry the usage its provider reported; the switch records what
triggered it and the attempt it came from. The model the provider reports
actually serving is in the run's event log and spend log as before. What
`yoyo status` and the dashboard say about a run's endpoint and any switch is
separate work.

#### What a review does with the reviewer's pair

When `agents.<reviewer>.failover` is enabled, reviews use the reviewer agent's
own endpoint pair: the agent's own provider, account and model first, and the
`failover` endpoint as the alternate. The developer's slot, labels and account
never choose it, and the review runs under the account of the endpoint it is
made on. A review of a run's change, and a review of a merge queue candidate,
each move to the alternate once, and only when the provider refuses the review
for a usage limit or the first endpoint is already known to be limited. The
alternate is used only if it can serve the reviewer with read-only access, is
installed and logged in, and is not itself known to be limited. Otherwise the
review waits on the first endpoint, and the reason is recorded. Once moved, the
review stays on the alternate for its retries and waits. The alternate starts a
session of its own and is never given the developer's session. A reply that is
cut off, late, or for another change is not a verdict. The run's record shows
the pair, each attempt's endpoint and how it ended; for a merge queue candidate,
the candidate's record and its review show the endpoint that served it. A
project without `failover` enabled on the reviewer is reviewed as before.

These new keys require a compatible build: `execution.developer_slots[].number`,
`execution.developer_slots[].routing` and its endpoint fields, and
`agents.*.failover.effort`. Restart running parts on that build before adding them
to a project's file. `yoyo config validate` and `yoyo doctor` name running parts
whose recorded schema cannot read the keys.

### A developer model chosen by the item's label

The slot preference above says which work a seat pulls first. This says what
that work costs to do. **Model spend follows the work rather than the role**: a
documentation item and a change to the scheduler are both developer runs, and
only one of them needs the developer's own model. For slots without an explicit
[endpoint pair](#developer-slot-endpoints), `execution.developer_models`
is how a project says so — the tracker's own labels, the ones
[a slot prefers](#a-developer-slot-that-prefers-a-label), mapped to the model a
run over such an item asks for:

```yaml
execution:
  developer_models:
    - label: docs
      model: sonnet
    - label: config
      model: sonnet
    - label: tests
      model: sonnet
```

With that block, a run over an item labelled `docs` asks for `sonnet`, and an
item carrying none of the three labels asks for the developer agent's own
`model` exactly as every run did before the mapping existed. It is the
operator's direction of 2026-09-19, taken off a seven-day reading in which
developer runs on Opus were 64% of $1,431: the largest spend line is developer
runs that do not all need the developer's model, and the label already says
which do. The block is the operator's to paste into the project's own
configuration by hand, because `.yoyodyne/` is a
[protected path](#protected-paths-in-a-developers-change) no run may write, so
a project whose file does not yet carry it runs every item on the developer's
configured model.

**One label per entry, and the order is the answer.** An item can carry two
labels the mapping names, and what it takes is **the first entry in the
mapping's own order** — the file's order, not the item's — so moving an entry
up the list is how a project says which of two labels wins. That is why an
entry names one label rather than a list: an entry preferring several would
make "the first match" a question about which of *that entry's* labels matched
first, which the file does not answer.

**It is read once, when the run starts, and written onto the run.** The labels
it is read against are the ones the item carried when it was pulled, which the
run already records; the model it chose and **why it chose that one** are
recorded beside them. Every developer invocation the run goes on to make — the
first attempt, each repair, and anything a later process resumes — reads the
model back off that record rather than resolving the mapping again, for the
reason [the account](#pooling-work-across-several-accounts) is read back: a run
that resolved it per invocation would move mid-flight the first time the file
was edited under it. The reason is recorded for an unmapped item too, because
an item nothing mapped and a mapping nobody read are two accounts of one model
and only the record tells them apart.

`yoyo status` names the model each running run is on as it always did, and the
[cost log](#provider-accounts) records it per invocation, so what a kind of work
costs is read off the same surfaces as before — a mapped run simply says
`sonnet` where it used to say `opus`.

**The reviewer's model is not reachable from here.** There is no key in this
block that could name it, deliberately: which tools a reviewer may use is a safety
property rather than a spend decision, and a reviewer's model follows the kind
of change it reviews rather than the labels on an item. That has a setting of
its own, [`reviewer_models`](#the-reviewers-model-by-kind-of-change), which
never lets a review of code be made below the stronger model. The
[account pool and the failover rules](#serving-a-turn-from-a-permitted-alternate-model)
apply to a mapped run unchanged, and so does everything else — a run on a
mapped model is claimed, developed, checked, reviewed, and promoted exactly as
any run is, under the same contract and the same authority table. Configuration
selects the model and never widens what a role may do.

**What the file refuses.** A label the tracker would not carry — anything but
one identifier-shaped word, the same rule a slot's preference is held to. A
`model` that cannot name a model, held to the rule every other configured
selector is. And a label mapped twice, because the first match in the order is
what an item takes, so a second entry for one label is a mapping the operator
believes is active and that nothing will ever reach. All three are refused when
the configuration loads, before anything is claimed.

### Developers that start on the cheaper model

[Reducing what the factory costs](designs/reducing-what-the-factory-costs.md),
sections 4 and 8. Three settings, all off or at their defaults for a project
that states nothing, and all the development manager's to set:

```yaml
execution:
  # Which of each provider's models is the stronger, the cheaper and the
  # lightest. Claude Code's are named by default (opus, sonnet, haiku); Codex
  # and any provider a project declares name none until the project does.
  model_kinds:
    codex:
      stronger: gpt-5
      cheaper: gpt-5-mini
  developer_cheaper_first:
    enabled: true          # default false
    labels: [docs, tests]  # optional: only items carrying one of these
    priorities: [2, 3, 4]  # optional, each 1 to 4; default all four
    trial_runs: 40         # optional, 40 to 1000; default 40
  # Added to the four fixed labels: security, migration, concurrency and
  # public-interface. The list adds and never removes.
  high_risk_labels: [billing]
```

**What it does.** With `developer_cheaper_first` on, a developer run over an
eligible item starts on its provider's cheaper model. At its first failed
review or failed checks it moves once to the stronger model, before the repair
attempt that answers the failure, and keeps the stronger for every attempt
after. That is so however the repair starts: in the run's own repair loop, in
a repair the development manager decides after the merge queue hands the
change back, or in a round answering changes a person asked for on its pull
request. The run records the move: when, from which model to which, why, and
what the run had spent when it moved. It also records which model each of its
developer attempts asked for. A run whose stronger model is the only one it
ever used never moves.

**Which items are eligible.** A priority 0 item never is, and neither is an
item carrying any high risk label, whatever the file says: those two rules are
held in code. Beyond them, an item is eligible when its priority is one
`priorities` names and, where `labels` names any, it carries one of them. An
item `execution.developer_models` maps to a model keeps that model, a run on a
slot with an [endpoint pair](#developer-slot-endpoints) keeps the endpoint's
model, and a run on a provider naming no cheaper model keeps its configured
model. Whether an item was eligible and why is written on the run.

**The trial.** Eligible runs alternate: the first starts cheaper, the second
stronger, and so on, so the two halves can be compared on the same kind of
work. The comparison gives, for each half, the runs, the changes merged, the
cost per merged change, how often the first review approved, the repair
rounds, how many runs moved up, and the defects found after landing. It is one
reading of the run records, and it reaches three places: every pass of the
development manager opens with it while the setting is on or any run took
part, a pass may ask the read model for it by the query `model-trial`, and a
person reads it with `yoyo model-trial`.

A defect traced to a run's change after it landed is recorded on that run. The
development manager records it from her own conversation, with a block naming
the run and what the defect is (`run.record-landed-defect`, held by her role
alone); a person records it with
`yoyo model-trial defect <run-id> --note "<what it is>"`. Both write the same
record and are refused the same way: a run outside the trial, a run whose
change never landed, and a note that says nothing. On a run that started
cheaper, the record stops the trial at once, and every eligible run after it
starts on the developer's configured model for as long as the setting stays
on. The trial counts at least `trial_runs` runs before its comparison is due;
keeping the setting on afterwards, or turning it off, is the development
manager's decision on that comparison.

**What the file refuses at load.** A provider in `model_kinds` that is neither
`claude-code`, `codex`, nor one the project declares; a model name that cannot
name a model; priority 0, a priority outside 1 to 4, or one named twice; a
`trial_runs` outside 40 to 1000; a label the tracker would not carry or one
named twice; an eligible label that is also a high risk label; and
`developer_cheaper_first` turned on while a developer agent's provider names
no cheaper model.

These are new keys: a part of the product still running a build from before
them refuses a file that carries them until it moves onto a newer build.

### The reviewer's model by kind of change

[Reducing what the factory costs](designs/reducing-what-the-factory-costs.md),
sections 5 and 8. The development manager's to set:

```yaml
execution:
  reviewer_models:
    documents: stronger   # stronger (the default) or cheaper
    code: stronger        # stronger only, which is the default
    compare_documents: false  # default false; see the trial below
    shadow_merge_queue: cheaper  # cheaper or lightest; default not set (off)
```

**What it does.** A run that publishes a document is reviewed on the model
kind `documents` names; every other run, which is a change to code, is
reviewed on the kind `code` names. The same applies when a change is reviewed
again in the merge queue. The stronger kind is the reviewer agent's own
configured model, so a project that states nothing reviews exactly as before.
The cheaper kind is what [`model_kinds`](#developers-that-start-on-the-cheaper-model)
names for the reviewer's provider: `sonnet` on Claude Code by default. A review
made on a reviewer [endpoint pair](#what-a-review-does-with-the-reviewers-pair) keeps the
endpoint's model. The model a review ran on is recorded on the run, as it
always was.

Only the model changes. The reviewer is still the reviewer role, under its own
contract and persona, and never the role that wrote the change.

**What the file refuses at load.** `code` set to anything but `stronger`,
because a review of code is never made below the stronger model; `documents`
set to anything but `stronger` or `cheaper`, because nothing has compared the
lightest model with the stronger reviewer; and `documents: cheaper` while a
reviewer agent's provider names no cheaper model.

**Before this repository turns it on.** The design moves document reviews to
the cheaper model only after at least 30 document publications have been
reviewed on both models and the cheaper reviewer refused what the stronger
refused. Until then this repository keeps both kinds on the stronger model,
and the comparison is made with `compare_documents`.

**The trial: `compare_documents`.** With it on, every review of a document
publication that reaches a verdict is made once more on the cheaper model
that `model_kinds` names for the reviewer's provider, over the same change and
the same evidence. The second review is the same reviewer role, under its own
contract and persona, in a session of its own; it is never the role that
wrote the document. Its verdict is recorded on the run beside the review that
decided, and nothing reads it to decide anything: whether the publication
lands is the stronger reviewer's verdict alone, and a second review that fails
is recorded as reaching no verdict without stopping the run. What it costs is
recorded in the cost log against the run and its item as a review, on a line
marked as a comparison. It is not counted as one of the run's review rounds, and
[what the spend accomplished](guides/reporting/what-the-work-cost.md#what-the-spend-accomplished) does not
count it as a review. It is in the run's price, which `yoyo cost` reads, as
review spend. It is not made while you have paused the harness, or once a stop
of the run was requested: it is skipped, recorded as reaching no verdict with
that reason, and the run goes on with the verdict it has. A review made on a reviewer
endpoint pair names its own model and is not compared, and a review in the
merge queue is not compared either.

`yoyo model-trial reviews` lists each publication reviewed both ways: both
verdicts, whether they agree, how many pairs agree, and how many times the
cheaper reviewer approved what the stronger refused, against the 30
publications the design asks for. Setting `documents: cheaper` on those
figures is the development manager's decision.

The file refuses `compare_documents` on while `documents` is `cheaper`, which
leaves no stronger review to compare with, and while a reviewer agent's
provider names no cheaper model.

**The trial: `shadow_merge_queue`.** With it naming a model kind, every review
of a merge queue candidate is made twice at once: the review that counts, as
always, and a second, shadow review on the model that `model_kinds` names for
that kind and the reviewer's provider, which is `sonnet` for `cheaper` on
Claude Code. The shadow is the same reviewer role, on the same provider and
account as the counting review, over the same candidate and the same evidence,
in a session of its own. Its verdict, findings and the sessions it ran in are
recorded on the candidate's record beside the counting review, and nothing
reads them to decide anything: what the queue does with the candidate, land it,
send it back or hold it, is the counting review's verdict alone, and a shadow
that fails is recorded as reaching no verdict. What it costs is recorded in the
cost log against the run and its item as a review, on a line marked as a
comparison, so it is in the reviewer's spend and the run's, and
[what the spend accomplished](guides/reporting/what-the-work-cost.md#what-the-spend-accomplished) does not
count it as a review. A candidate gets at most one shadow verdict; a counting
review that ends with no verdict stops its shadow, and both are asked again
together. The queue waits for the slower of the two, which is usually the
counting review. A candidate whose files are identical to the approved head is
not reviewed again, so it has no shadow either, and a counting review already
made on the kind's model is not shadowed. The developer run's own review is
never shadowed.

`yoyo model-trial merge-queue` lists each shadowed candidate: both verdicts,
whether they agree on approve, repair or escalate, how many times the shadow
sent back a candidate the counting review approved and approved one it sent
back, and what each of the two reviews cost. Moving the merge queue's review
onto the cheaper model on those figures is the development manager's decision,
and so is switching the trial on and off.

The file refuses `shadow_merge_queue` set to anything but `cheaper` or
`lightest`, and set while a reviewer agent's provider names no model of that
kind.

`reviewer_models`, `reviewer_models.compare_documents` and
`reviewer_models.shadow_merge_queue` are new keys: a part of the product still
running a build from before them refuses a file that carries them until it
moves onto a newer build.

### The model a small first conflict is resolved on

[Getting an approved change that no longer merges back onto main](designs/approved-changes-that-no-longer-merge.md),
decision 5. The development manager's to set:

```yaml
execution:
  conflict_resolution_model: cheaper   # cheaper or stronger; default not set
```

**Not set**, which is the default, every attempt to bring an approved change
level with main asks for the model the run would have asked for anyway.

**Set**, it chooses the model for one attempt only: the run's first attempt at
a conflict on its approved change, whether the conflict was found as the run
landed its change or by the merge queue. It reaches that attempt only when all
of these hold, and the run's record says why it did or did not:

- the conflicts lie in at most 3 files and 200 conflicting lines, counted on
  either side; a conflict whose lines could not be counted is not reached;
- the item is not priority 0 and carries no high risk label (the four fixed
  ones and [`high_risk_labels`](#developers-that-start-on-the-cheaper-model));
- the run has not already moved to the stronger model after a failed review or
  failed checks. A run that moved stays on the stronger model for every
  attempt after, so it is never moved back.

A second or third attempt at a conflict is never reached and asks for the
run's own model. Nor is a run whose model was chosen for it: one
`execution.developer_models` maps to a model, one on a slot with an
[endpoint pair](#developer-slot-endpoints), and one recorded on another
provider. These bounds are held in code and no file reaches them.

The model asked for holds for that attempt alone. Once the resolved change has
been checked, the run asks for its own model again. Where the resolved change
fails its checks or its review, the run moves to the stronger model, as any
failed review or failed checks moves a run that
[started on the cheaper model](#developers-that-start-on-the-cheaper-model);
every other run is already on its own model, which is the stronger one unless
the developer agent is configured otherwise.

**`stronger`** asks for the stronger model the provider names in
`model_kinds`, or the developer agent's own model where it names none.

**`cheaper`, and its trial.** Eligible attempts alternate the cheaper and the
stronger model, cheaper first, for 20 attempts, so the two sides can be
compared on the same kind of conflict; after the 20th, each eligible attempt
asks for the cheaper model. `yoyo model-trial`, the read model's `model-trial`
query and every development manager pass show, for each side, the attempts,
the changes landed, the cost per landed change (what the side's runs cost,
divided by the changes they landed), how often the resolved change failed its
checks, how often its first review refused it, and the defects found after
landing. The first review is the run's own review of the resolved change
before it rejoins the merge queue, or, where it rejoins with none, the queue's
review of its candidate.

A defect traced to a resolution after its change landed is recorded with
`yoyo model-trial defect <run-id> --resolution --note "<what it is>"`, or by
the development manager with the block that records a defect after landing,
carrying `"resolution":true`. Where that resolution was made on the cheaper
model, the trial stops at once: every eligible attempt after it asks for the
run's own model, for as long as the setting stays. Keeping the setting once
the trial has its attempts, or removing it, is the development manager's
decision on those figures.

**What the file refuses at load.** Any value but `cheaper` or `stronger`,
because the lightest model has never been compared with the stronger on any
work, and `cheaper` while a developer agent's provider names no cheaper model.

`conflict_resolution_model` is a new key: a part of the product still running
a build from before it refuses a file that carries it until it moves onto a
newer build.

### The reading helper

[Reducing what the factory costs](designs/reducing-what-the-factory-costs.md),
sections 7 and 8. The Lead Product Manager, the architect and the program
manager may ask the reading helper one question about the repository, with
optional path prefixes, in a `yoyodyne-reading-helper` block. The harness runs
one session on the lightest model of the provider the asking role runs on
(`execution.model_kinds`), handed only the text files Git tracks at the commit
the turn reads at, under those prefixes. The session has no tools, so it cannot
write, reach the network, call an MCP tool, or open anything it was not handed.
Its answer comes back as paths, line ranges and a little text, each place
checked against the files it was handed, and it is labelled as untrusted and as
somewhere to look rather than proof: a role that rules on a passage reads that
passage itself first. What the session cost is a line in the cost log against
the asking role and its conversation, and it counts toward the message's own
spending limit.

```yaml
execution:
  repository_ask:
    time_limit: 5m       # default 5m; between 30s and 15m
    answer_bytes: 4096   # default 4096 (4 KiB); between 1024 and 8192
```

`time_limit` is how long the helper's session may run, and `answer_bytes` is
the most of its answer, places and text together, that reaches the asking role.
The development manager may set both. Which roles hold the helper is fixed in
the harness and no setting adds it to another role. A provider that names no
lightest model has the helper off, and a role that asks is told so. One message
may ask the helper twice.

**What the file refuses at load.** A `time_limit` or an `answer_bytes` outside
its range, including a negative one.

These are new keys: a part of the product still running a build from before
them refuses a file that carries them until it moves onto a newer build.

### Saying why ready work has not started

```yaml
execution:
  scheduling_wait_problem_after: 1h   # the default
```

Every pass keeps, on each ready item it did not start, on each item the tracker
does not offer because it waits on other work, and on each decided repair
or re-run it left unstarted, the reason it gave, as one value in the item's
tracker metadata that a changed reason replaces and the run starting the item
clears. `yoyo status` and the dashboard read it back
([operations](operations.md#reading-why-the-scheduler-has-not-started-an-item)).
`scheduling_wait_problem_after` is how long one reason may stand unchanged
before the wait is shown as a problem, with whose move ends it; a wait on other
work is never shown as a problem for its age. It must not be
negative; zero takes the default. It changes no priority, reservation, budget,
or scheduling rule: it says when a wait is reported, and nothing else.

### Watching instead of draining

`yoyo work` returns when nothing more is ready. `yoyo work --watch` does not: it
waits out an interval and reads the queue again, until you stop it.

```yaml
execution:
  work_poll: 60s                       # the default
  blocked_runs_before_intake_hold: 3   # the default
  brake_cooldown: 30m                  # the default
  brake_escalation_cycles: 4           # the default: two hours at that cooldown
  brake_probe_overdue_after: 45m       # the default
  redeploy_drain_limit: 15m            # the default
```

Nothing else about the pass changes, and nothing needed to. Every pull re-reads
the configuration and the intake hold, takes the queue in the order you set, and
records why it chose what it chose — so work you admit is picked up at the next
poll, a reprioritization at the next pull, and an item whose dependency landed
becomes pullable because the tracker says so. There is no change detection in it:
nothing between the readings is cached, and a run already in flight is never
preempted by any of it.

An idle session costs one local tracker read per `work_poll` and asks no provider
anything, so a queue that is empty overnight spends nothing — unless it has a
stopped run to [deliver](work.md#letting-the-harness-choose-the-work), or a
[recurring task](#recurring-tasks) that has come due. Each of those is a turn and
is charged as one, so a project with an hourly task and an empty queue spends a
turn an hour rather than nothing.

**The intake hold is the remote brake.** It does not stop a watching session; it
brakes it in place — the session keeps polling, chooses nothing, and resumes
where it was when you release it. `yoyo pause`, the wider switch, parks the runs
too, and lifting it resumes them from their own records.

**Holding intake does not stop the spend above, and that is the distinction to
have in mind.** The hold stops the session *choosing work*, and the two things
that spend without choosing any are read before it: a stopped run reaches the
development manager and a due recurring task fires under a held intake exactly as
they do under a clear one. That is deliberate — a held queue is usually waiting on
one of those judgements, and withholding them would be the hold answering a
question nobody asked it — but it means an operator who holds intake to stop
spending is still charged a turn per cadence. `yoyo pause` is the switch that
stops those too.

**Four guards, because the loop no longer ends.**

**A watching session does not start the same item twice unless the item has
changed.** The case that forces this is a run that fails *before it starts* —
unreadable acceptance criteria, a context bundle that will not assemble. Nothing
is claimed and nothing is recorded, so the item is left exactly as ready as it
was: a drain tries it once and returns, and a watch with no memory would retry it
every interval forever. A provider that is not authenticated used to be one of
these and is not any more: that dispatch is
[a wait](operations.md#waiting-out-a-provider-nobody-can-reach) the session
holds the item through rather than an attempt it remembers, so the item is
started when the login is renewed.

The rule covers every item the session has started, not only the ones that failed
that way, because the other cases that leave an item pullable with nothing
recorded — a run the intake hold or your `yoyo pause` stopped before it claimed
anything — would spin the same way. What lifts it is the item changing: what the
work says, what it is for, its priority, its status, what it depends on, and its
notes. The notes make the ordinary recovery work: a run that stops on a blocker
takes the item out of the ready queue and writes the blocker into its notes, so
when you release that item without editing anything else, the session sees an
item it has not tried and pulls it. Nothing the harness writes can clear the
cooldown of an item that stayed pullable, because it only appends to the notes of
an item it has claimed, blocked, or closed.

An item this session has already run and nothing has touched since is left alone
for the life of the session. Restarting the session, or touching the item, asks
for another attempt — and the restart it makes for itself when you deploy counts,
which is usually what you want, since a build you just installed is the likeliest
reason the attempt would go differently.

A start the environment refuses before reserving a run is eligible again after
one poll interval, without any change to the item. Uncommitted changes in the
primary checkout, a lost race for capacity, and failures to read repository
readiness, durable state, or architectural invariants leave no memory that the
work was tried and count nothing toward `blocked_runs_before_intake_hold`.
The refusing step records that the cause is outside the work. A sandbox that
will not spawn a shell is covered when that step marks its refusal that way.
A readiness read also covers an unmarked failed start while the checkout is
still refusing work.

The primary checkout's readiness is read at every pull before new work is chosen.
A watching session waits and reads again; a drain stops on the refusal. The watch
log, `yoyo status`, and the Slack heartbeat carry the cause, including
`runs cannot start: uncommitted changes in the primary checkout (<file>); commit or stash to release`.
Once you commit or stash, the next poll can start the queued work without a
session restart or an edit to the item. The harness's own short-lived files in the tracker's directory, its write locks
and the tickets its tracker calls hold under `.beads/yoyodyne-writes/`, are never counted as
uncommitted changes. Every way the harness takes a run up again asks about the
checkout before the run takes a developer slot: a run waiting for its pause to
end, such as a wait for GitHub's checks, and a stopped run the harness
continues or resumes, or puts back to bring its change up to date or to answer
feedback on its pull request. A refusal leaves the run as it was, holding no
slot, and it is tried again at the first poll or sweep after the checkout is
clean. Other refusals carry the condition and
the beginning of the cause separately, so bounding a long cause does not spend
the detail limit repeating the condition.

`blocked_runs_before_intake_hold` is the failure-storm brake, a different thing
from that cooldown: it is aimed at a broken machine rather than a broken item.
That many runs blocking one after another, with nothing landing between them,
holds intake — the same hold you would place — and the same poll summons the
development manager's [sweep](#recurring-tasks) out of its cadence, with the
runs that blocked and the reason each blocked in the message that wakes her.
Any run that lands clears the count, and `0` turns the brake off, leaving you as
the only thing that holds intake. Only verdicts and check failures on a change
that was present count: a stop the environment made — a dirty checkout, a
tracker or a forge that did not answer, a sandbox that would not spawn, a
target branch that has
[diverged from the forge](operations.md#unwedging-a-target-branch-that-diverged-from-the-forge)
so the harness will not catch it up — is a verdict on nothing and counts
toward nothing, and neither does a dispatch or a run the provider turned away
because nobody is logged into it or nobody can reach it, nor any run whose
record names a stop cause outside the work — a move to a new build, a login the
provider refused, the provider ending a session after its retries, the forge's
retries running out, a merge the merge queue held for a reason not about the
change, a direct merge the forge refused because the target branch's protection
requires the forge's own merge queue (recorded as `forge-queue-required`, naming
that setting), a check stopped at its time limit or the check stage stopped at
its bound once the harness's reruns are spent, a change no configured check
could run on, an approved change that lost the race to merge as many times as a
run may (`lost-races`), the reviewer's session running out of its time before a
verdict (`review-budget`), and failing tests the change did not touch that also
fail on the base commit it was built on (`base-failing`) — or a stop you or the
development manager asked for. Those are the only stops it leaves out. A replay
that stopped on the change past `execution.integration_retries_before_reconciliation`
(`integration-budget`) and the developer's session running out of its time
(`provider-budget`) still count. A run the harness's own step failed around,
such as a state it could not save, still counts; so does a run whose process died, though the
runs one claim audit finds dead together, such as every run a machine restart
ended, count as one; so do a cancellation that records nobody as having asked
for it, any other failure to publish to the forge, and a stop cause the running
build does not recognise, which the session's log also names each time it meets
one. A paused run never
counts, even when the note saying so on its work item could not be written:
the session says the note failed instead. That is
[a wait](operations.md#waiting-out-a-provider-nobody-can-reach) no run can end,
and a brake tripped on it prescribes a decision about a change nobody judged —
which is what happened on 2026-09-17 over an expired login, again on
2026-09-19 when two of the three stops that tripped it came from outside the
work, and
again on 2026-09-21 when all three were one diverged target.

**The brake's hold does not wait on you while the harness is still working
it.** She decides what happens to it — to
release it, to keep it and probe the line, or to escalate it to the Lead
Product Manager, which you are told of — and the
watching session acts on the decision at its next poll. `brake_cooldown` is how
long the brake waits for that decision before it decides on evidence instead:
once it has passed with nothing recorded, the session starts one probe run under
the hold, and the probe landing reopens intake while the probe blocking keeps it
held, restarts the cooldown, and summons her again with the probe's own
stoppage beside the three. Where she has decided a repair of the run the last
probe ran, or a re-run of its item, the hold's next start goes to that
recovery, ahead of every other decision and every ready item, and the recovery
counts as the probe: its landing reopens intake and its blocking keeps the
hold. Every other decided recovery waits for the hold to lift, as fresh work
does. A probe stopped from outside the work is neither a
landing nor a blocking: it spends no cycle and summons nobody, and the next
probe still waits the cooldown, as it does when the session that started a
probe went away holding it — so probes never start back to back, however often
such a stop recurs. So a
broken machine is probed once per cooldown and
put to her each time, and a machine that was fine is choosing again within a
cooldown of the trip whether or not anybody answered. Thirty minutes is the
default: a summoned turn is minutes, so that is several answers' worth of
slack, and a summons the provider refused costs the line half an hour rather
than the two hours the 2026-09-19 trip cost it. Zero waits for her summoned
turn and no longer.

**And the loop that makes has a bound.** On a machine that stays broken, each
blocked probe summons her again and restarts the cooldown, so the brake goes
round — one of her turns and one probe run per cooldown — and before the bound
nothing about it got louder unless she escalated it. `brake_escalation_cycles`
is how many of those summons-and-probe cycles the harness goes round before it
escalates the hold to the Lead Product Manager itself: the cycle that reaches
it is not put to her again, no further probe starts, and you are sent
[one direct message](reporting.md#a-brake-hold-the-harness-escalates), tagged
by member id, naming the cycles spent and what stopped the last probe. It is a
count of cycles rather than a length of time because the loop is what it
bounds; what it comes to in hours is the cooldown times it, and the default of
four is two hours at the default cooldown — the same bar the heartbeat raises a
stopped line to critical at. Every summons names which cycle it is and at what
cycle the harness stops asking, so she can escalate sooner herself. A hold the
harness escalated is still hers to release if the line turns out to be fine; a
probe decision on it is refused, because the bound ended the loop. Zero never
escalates on its own, which is the loop as it stood before the bound existed.

**And she is put the hold on every pass while it stands.** Every pass of the
development manager's, scheduled or summoned, carries the hold beside her
docket as a decision to make again: how long it has stood, how many developer
slots are idle under it, how long any probe run has been out, and what she
decided last, which never takes it off a later pass. She releases it or says
in her account what keeps it held. `brake_probe_overdue_after` is how long a
probe run may be out before it is put back on her list of stopped runs, naming
the run and how long it has been out, because a probe that neither lands nor
blocks leaves the line held with nobody asked about it. The default is 45
minutes; zero never puts a probe back.

So a brake hold never waits on you. Once it is escalated, by her or by the
harness at that bound, it is the Lead Product Manager's to decide — the
ownership registry's rule for the hold, under the operating rule that the brake
summons the development manager and never the operator — and you are told: the
hold is sent to you as escalated once, directly and tagged by member id, the
moment the first escalation is recorded — one message for the hold whichever of
the two escalated it, and none more if the other follows. It is not
[a finding for you](operations.md#where-a-finding-that-needs-your-hand-goes),
and the hourly line that carries it afterwards stays in the channel.
The trip itself is sent to you directly too, once and tagged, the moment it is
recorded, naming the runs it counted and `yoyo release`: it is not yours to
move while the harness is working it, and the message says whose it is, but it
is the one hold you did not place. `yoyo release` and the conversation's
`/release` still lift any of them sooner.

The hold records which of you placed it, and everything that reports one says
so: "the harness's own brake placed it after 3 run(s) blocked in a row with
nothing landing between them, which is the configured brake at 3" rather than a
hold attributed to you — and, for the brake's, what is deciding it and when the
probe starts if nobody does. It matters because what you do about a stopped
line depends entirely on which of the two stopped it, and a brake that trips
over a hold you already placed leaves yours standing, still yours, and summons
nobody over it. The brake's hold also names the runs it counted — each with its
item and what stopped it — on the channel's message and on `yoyo status`'s
fourth line, under whoever the hold is waiting on, and a release is said once,
naming who lifted it.

And the session says what it is doing, because an idle session and a dead one are
otherwise the same silence. Each transition — watching, idle, braked, blocked, resumed,
stopped — is recorded once, where `yoyo status` prints it and the Slack sink
posts it. A session idling all night writes one line rather than one a minute. A
stop says whether it is an ending or a restart, so the one below reads as a
session coming back rather than a line waiting for you to start another.

**Beyond the three: a reading of the harness that fails does not end the
session.** The tracker is a database a reconcile and every settling run write to,
so a reading that fails is contention far more often than a store that is broken
— and a session that exited on one left the queue idle until an external job
noticed. A watching session waits and reads again, two seconds doubling to
thirty, and stops only once the readings have gone on failing for five minutes,
saying how long it tried. None of it is configured: the numbers are the harness's
and the same for every product. A drain still stops on the first one, and so does
either kind of pass on a pull that assembles and is unusable — a capacity of
zero, or a `--budget` with nothing to price it — because that is a decision about
the configuration rather than a reading that failed.

**Beyond the three: a watching session takes up a build deployed over it.** It begins its move as soon as a newer build is installed, with no least time between moves, so the scheduler moves onto a new build together with Slack, the dashboard and the supervisor. It moves onto the newest build installed at the moment it restarts, so builds that land while it winds down are never moved onto one by one. It must be running on the newest build within 15 minutes of when the supervisor first recorded it behind, or within the time limit of a merge queue check it waits out while winding down and 15 minutes past that; a newer build landing meanwhile never starts that count again. A session that has not begun its move by then is restarted by the supervisor, which pauses its runs with their work kept, as the restart below does; one still winding down past it is named on `yoyo status` and by the factory health check with what holds it, and nothing ends a run to meet the limit. A machine that slept has the 15 minutes counted again from its wake ([moving onto a deployed build](operations.md#starting-the-product-and-stopping-it)). The limit is held in code; `execution.build_move_interval`, which once set a least time between moves, is still accepted and does nothing, and `yoyo doctor` says so.
When a newer `yoyo` is installed — you rebuild it, you
install it — the session drains: it restarts into what you deployed the moment it hosts no run
and no recurring pass is taking its turns — past the bound, a run it has
stopped is not one it hosts — and until then it goes on polling, pulling into
free seats, and, while it still hosts a run, firing its recurring tasks,
because the drain is about the runs it hosts and not about the scheduler's
other duties. Once it hosts no run it starts no new pass, since a pass begun
then would only hold the restart; the session that comes back takes it at its
first pull. A pass already taking its turns is waited out like a run until the
bound below; when the session restarts past the bound, every pass still taking
its turns is stopped, recorded as stopped for a restart rather than failed, and
tried again at the first pull of the session that comes back. A deploy is the whole of
the instruction; what is configured is only how long the wait may last:

```yaml
execution:
  redeploy_drain_limit: 15m            # the default
```

Past that bound the session restarts anyway. While it waits past the bound for
a check that is still running — a run's, below, or a merge queue candidate's —
the other runs it hosts are left working rather than stopped, because the
restart cannot come before that check ends and a run stopped then would only
sit idle in its seat; they are stopped together the first time no check is left
to wait for, and the restart follows within seconds. Each run it still hosts at its
developer attempt, its checks, or its review is stopped where it is and preserved whole:
worktree, branch, claim, developer session, and every counter. The session that
comes back re-adopts each one at its first pull, ahead of anything new, and
continues it from the phase it was stopped at — the session that stopped it
never does, however long it goes on pulling. A run at its promotion is waited
out past the bound rather than interrupted, because it holds the target
branch's lease, for at most thirty minutes past the session's limit for winding
down; past that the supervisor restarts the session onto the new build whatever
it is still waiting out, and reconciliation against the remote settles a
promotion cut off part-way. While one is, or while a document landing run is, the restart
cannot come sooner, so the session goes on filling free developer slots and
leaves each run at its developer attempt going, and stops those once nothing of
the kind is left. A document landing run is waited out at any step, and past the
bound no new one starts: a document a recurring pass confirms then waits for
the session that comes back to land it. A run with a check running is left to
finish that check — up to
[`check_timeout`](#what-a-whole-check-stage-may-cost) as configured, or the
shorter limit the check was given, however far the machine's load has scaled
it or `check_stage_timeout`, or ten minutes past the bound, whichever comes
first — and stops before its next check, so a check that ends inside that wait
is not started over on the new build; a check still running ten minutes past
the bound is stopped and runs again on the new build. The exception is a
developer slot sitting empty meanwhile: a free one while ready work waits, or
one still held by a run stopped for the restart, with nothing else holding the
restart back. Then the run is stopped part-way through its check, and a merge
queue candidate's checks likewise, and the session restarts at its next look,
so the new build fills that slot and runs the check again; see
[Operations](operations.md#a-session-draining-to-restart-into-a-deployed-build). A run waiting for a heavy check's place or
between checks is stopped at the bound. Every check that
passed before the stop keeps its result, so the session that comes back runs
only the checks that had not finished — and only when the change is exactly the
one they passed on; a changed change runs every check again. The work item's
notes say which checks kept their results and which ran again. A stage that has already
finished gets up to a minute's grace to record its verdict and move the run
on to its review or a repair, where the next look stops it. A run that has
already landed and is running its
[landing checks](#where-the-whole-suite-runs) is stopped too: nothing about the
run is at stake by then, and the landing is recorded as unverified and files
nothing. The bound is minutes rather than hours on purpose: on 2026-09-19 a
session waited two hours on one run's race suite under load, with its second
seat empty and two recurring passes missed — a wait the restart drain limit
caps at fifteen minutes by default, independently of load, apart from the one
check a run is on, which is waited for no longer than `check_timeout` as
configured or ten minutes past the bound, whichever comes first. What a run the bound stops loses is the
minutes its current phase had spent, and a developer attempt and a review
resume where they were. Set it longer if that trade is wrong for your project, and never to
nothing — a drain with no bound is the wait this exists to end, and the
configuration refuses it. [Operations](operations.md#a-session-draining-to-restart-into-a-deployed-build)
says what a drain does and does not stop.

What deploys cost is one restart for each build found installed: every build
installed while the session winds down is taken up by the same restart, onto
the newest of them. The queue is re-read from scratch on the way back in
exactly as it is at every poll.

The bounds cross the restart reduced to what is left of them — `--budget` less
what the session has spent, `--limit` less what it has started — because a bound
carried whole would start again at every restart. A session that has reached
either one stops on the bound instead of restarting: you set that number, and
taking up a build is not you raising it. There is nothing here for a drain, which
is a command you are waiting on the return of.

**`--budget <usd>`** caps what one session spends, and everything it spends
counts against it: the runs it starts, priced from the same recorded run evidence
`yoyo cost` prices items from; the turns it takes delivering stopped work; and
the turns a [recurring task](#recurring-tasks) takes when its cadence comes due.
The last two are turns the session takes rather than runs it started, and they
are counted for exactly that reason — a bound that quietly excluded what a quiet
session spends would be the cap disappearing on the nights it matters most. It is
checked between pulls, never part way: money already spent is spent, and what
stopping would lose is the work it bought.

A budget the harness cannot measure is no budget, so it fails closed at both
ends. A pass given `--budget` with no way to price itself is refused before
anything starts. A session that has started and then meets a run whose recorded
evidence will not price — the event log gone, or a record it cannot read — stops
there and says which run it was, rather than counting it as free and carrying on
inside a bound it can no longer hold. The stop is announced like every other
transition, so you find out while it matters rather than in the morning.

**The default is still the drain**, and `--until-drained` says so explicitly.
That is deliberate: watching is the shape this loop is meant to have, and turning
it on by default is a decision to make once stopped work reliably reaches
somebody, rather than a side effect of the flag existing.

What changes when you watch is what bounds the spend. A drain is bounded by the
queue emptying; a watching session is bounded by what you admit to the queue. The
backlog's order stops being a schedule and becomes the throttle.

### Pull requests waiting for a person to merge

Where your merge setting leaves each pull request for a person to merge, every
approved change the harness publishes waits on that person. A harness that
went on starting new work would only pile up more of them, each built on a
target that has moved further from the rest, so there is a limit:

```yaml
execution:
  max_waiting_pull_requests: 5   # the default; 0 is no limit
```

With that many pull requests waiting, no new developer work is started. What
is already under way carries on: repair rounds the development manager
decided, reviews, runs paused on other work, documents being landed, and the
bringing up to date of the waiting pull requests themselves. The status line,
the dashboard, the channel's hourly message, and the Lead Product Manager's
sweep all open with the same sentence, so the quiet never reads as a stall:

```
Not starting new work because 5 pull requests are waiting for a person to merge (the limit is 5): #41 for (P1) Retry the merge (ex-7); ... New work starts again by itself once one of them is merged or closed.
```

Nothing needs releasing. The count is read again at every pull, so once a
check of the forge finds one of them merged or closed, the next pull starts new
work. Setting the limit is the development manager's decision, like the other
numeric limits here. A drain (`yoyo work` without `--watch`) stops when it
meets the limit, and says so.

### Waiting for the team's branch

```yaml
execution:
  upstream_branch: main   # unset by default
```

`execution.upstream_branch` names the team's branch on the same remote as the
target branch. Unset, which is the default, keeps today's behavior exactly: an
item whose change lands on the target branch is closed. With it set, a landed
item stays open, "waiting for the team to merge it into main", until a fetch of
that branch finds the item's landing commit there. That closes it with the
commit recorded. The item is never pulled again while it waits, and an item
that depends on it and lands on the same target branch may start. The fetch is
made by the forge check, every `execution.forge_check_interval`, which runs
for a project that sets this key even if it publishes nothing. `yoyo status`
and the dashboard list each waiting item with the branch it landed on and the
branch it waits to be merged into. Setting it is the development manager's
decision.

An outside tool that opens its own pull request into the team's branch for a
batch of waiting items tells the harness with
`yoyo pull-request track <number> --item <id>...`, and takes it back with
`yoyo pull-request untrack <number>`. The harness reads the pull request first
and refuses, in plain words, one that goes into another branch, one closed
without being merged, an item that is not waiting for the team's merge on this
target branch, and an item whose landing commit is not among the pull request's
commits, unless `--unverified` is given for a batch built from new commits, such
as a squash. An item is carried by one pull request at a time, so tracking it on
a second moves it. Each forge check reads every tracked pull request. One merged
closes every item it carries with the merge commit recorded, so a squash merge
closes them too. One closed without merging gives each item back to the Lead
Product Manager, parked, with a note naming who closed it and when; the change
stays on the target branch. While one is open, a waiting item whose landing
commit appears among its commits is added to it, with a note. What people say
on an open tracked pull request is read the way feedback on the harness's own
pull requests is, leaving out what this product's harness wrote, but it never
starts a run by itself: a review that requests changes, or a comment on a line,
goes on the development manager's list naming the items whose landed changes
touched that file (every item, for a review that names no file); an ordinary
comment goes on her list naming no item; and an approval is noted on each item as
information only. Where the feedback calls for a change, the development
manager records a repair of one item from that entry, naming the pull request,
the feedback and the item. It is refused, with its reason, once the item has
closed, when the entry already has a decision, when the item is not waiting for
the team's merge on that pull request, and when the item has no attempts left.
Otherwise it spends one of the item's attempts, and the next forge check starts
a new run of the item from the target branch, with the feedback given to the
developer as evidence on the item's notes. The run goes through the configured
checks and an independent review and lands on the target branch; the earlier
run stays recorded as integrated, the item stays waiting for the team's merge,
and the tracked pull request picks up the new landing commit. The team's merge
of the earlier change does not close the item while the repair's landing is
still waiting. A repair of an item waiting on a pull request the harness opened
is not built yet.
`yoyo status` and the dashboard say which pull request carries each waiting
item, or that none does yet.

The target branch is also brought up to date with the team's branch. On each
forge check the harness reads the team's branch and, where the target does not
carry its tip, builds a merge of the team's branch into the target in a checkout
of its own, runs the configured checks on exactly that commit, has an
independent reviewer read it, and lands it the way the project lands any
change: it moves the local target under its promotion turn, or, where the
project publishes, opens a pull request and has the forge merge it with a merge
commit. Where integration needs a person (`approvals.integration: human`), the
pull request waits for them, and a project that does not publish leaves the
checked and reviewed merge for a person to land, since it has no pull request to
carry their approval. Immediately before it lands, under the promotion turn, it
builds the merge again and lands only a commit whose whole content is what that
merge gives, and it lands nothing while the operator's pause or a landing hold
an outside tool placed on the target stands; the merge is kept, with its checks
and review, until the hold ends. It never rebases or forces the target, because
pull requests and other contributors point at its commits. The harness
does not resolve a conflict itself: the development manager is told once which
files conflict, which items on the target touched them, and what she can
decide, work keeps landing, and the update is tried again when either branch
moves. Checks that fail, or a reviewer who does not approve, are handled the
same way. The update belongs to no work item, so no item's repair budget is
charged.

**Deciding a conflict.** The development manager can record a decision on a
waiting conflict that names one item waiting for the team's merge on the
target, with her reason (the `team_conflict` action in her conversation). The
decision is recorded on the update itself and counted as a round; the harness
starts a run of that item at the next forge check, in a worktree cut from the
target's current head with the merge of the team's tip already begun and Git's
conflict markers in the files that conflict. That run's developer settles the
conflict and the harness commits the merge, with the target as its first parent
and the team's tip as its second. The run ends there and promotes nothing: the
update takes its merge and puts it through the same configured checks, the
same independent review, the same check on protected paths and the same
compare and swap as a merge it built itself. A merge carrying a run's
resolution is not compared with the tree the harness builds again, which
could never match a conflict; the paths that differ from both the target and the
team's tip, which are the ones the run wrote, are put through the ordinary check
on protected paths under the grants of the item the run was for, and a refusal
reaches the development manager's list naming them. A file that holds what the
team's tip holds is the team's own and is not refused. The independent reviewer
and the pull request are told that a developer resolved the conflicts, by which
run and in which files, and are asked to judge those resolutions closely. The
run records the development manager as the one who chose it, with her reason, the
conversation and the round, and it starts nothing while the operator's hold on
the work the harness chooses stands, or while the item is outside
[the epics you named](operations.md#which-epics-the-factory-works-on); the round
is not spent in either case, and the decision stands.

**Three rounds, kept beside the update.** The runs decided on for one update are
limited to three (the update's own record counts the rounds, and `yoyo status`
says which round a decided run is). They are counted against that limit only, and are
never charged to the item's repair attempts or its other budgets, because
another contributor's work caused the conflict. A round is counted when the
decision is recorded and given back if the conflict goes away before its run
starts; a round whose run started stays spent, whether or not it made a merge.
The count starts again from none once an update has landed. A fourth round is
refused, in words that say the three are spent; the conflict then stays on the
development manager's list for a person to settle, and the target branch keeps
taking new work. A conflict is decided once, an item that is not waiting for the
team's merge on the target is refused, and a target that moves before the merge
lands drops the merge and builds it again, which meets the conflict afresh and
needs a new decision. A project with no configured checks never
lands an update, because a merge no check ran on has earned nothing. `yoyo status`
and the dashboard show when the target was last brought up to date and
any update that is waiting.

The reasoning is in
[integrating to a local branch](designs/integrating-to-a-local-branch.md).

### The batch pull request

```yaml
execution:
  upstream_branch: main
  batch_pull_request:
    enabled: true          # off by default; with it off, or upstream_branch unset, nothing of this runs
    min_items: 5           # 1 to 100
    max_wait: 24h          # 15m to 336h (14 days)
    review_window:         # unset means any time
      time_zone: America/Los_Angeles
      days: [mon, tue, wed, thu, fri]
      from: "09:00"
      to: "17:00"
    automated_reviewer: reviewbot[bot]
    review_request:
      command: ["/usr/local/bin/tell-reviewers", "--channel", "reviews"]
      format: json
    merge_method: merge    # merge or squash
```

A complete example to copy is [`examples/batch-pull-request.yaml`](examples/batch-pull-request.yaml); a test loads it through the ordinary configuration loading, so it stays valid.

This is the harness's own batch pull request: it gathers the work landed on the target branch into one pull request into the team's branch, and the batching rules are these settings. It runs only when `execution.upstream_branch` is set and `enabled` is true; with either off nothing of it runs. Turning it on is the development manager's decision. Each value is checked against its bounds when the configuration loads, and one outside them refuses the configuration, naming the setting and the bound.

| Setting | What it says | Bounds | Default |
| --- | --- | --- | --- |
| `min_items` | how many unpublished items open or grow a batch | 1 to 100 | 5 |
| `max_wait` | how long the oldest unpublished item waits before a batch opens or grows with fewer | 15 minutes to 14 days | 24 hours |
| `review_window` | the days and hours, in a named time zone, when a batch may open or grow and a review request may go out. `days` are `mon` to `sun`; `from` and `to` are 24-hour times on the same day, `from` earlier than `to` | open at least one hour a week; unset means any time | unset |
| `automated_reviewer` | the forge account of a review tool whose review is waited for, and whose findings go to the Lead Product Manager | one account, or unset for none | unset |
| `review_request` | a `command` (run without a shell) or an https `url`, not both, told when a batch is ready for a person, with a `format` of `json` or `text` (`json` if left out) | one of the two | unset: none is sent |
| `merge_method` | how the forge merges the batch | `merge` or `squash` | `merge` |

The harness keeps one record of the batch for each target branch in its state directory, written after each step. It holds the pull request, its head commit, its items, the approval seen, the automated reviewer's state, the review requests sent, and the tries at the description. Opening, growing and merging the batch are later steps of the same design.

With the route on, `yoyo status`, the dashboard and each item's notes say where an item waiting for the team's merge stands: **unpublished** (on the target branch, in no open batch), **in the open batch**, **approved** (a person has approved the batch's head commit), or **merged**. An item's notes get a new line when its state changes, and none otherwise. The status line also says what the open batch is waiting on: the review window, the threshold (`min_items` items, or the oldest having waited `max_wait`), the automated reviewer, a person's approval, or the forge reporting the pull request mergeable.

Adding this section's key to a file means every part of the product still running a build from before it goes on without it until it moves onto a newer build, so restart the product after setting it; `yoyo config validate` and `yoyo doctor` name any part that cannot read it.

The reasoning is in
[integrating to a local branch](designs/integrating-to-a-local-branch.md#5-the-harnesss-own-batch-pull-request).

### When a configuration change takes effect

**At the next selection.** `yoyo work` re-reads the configuration before every
pull, not once when it starts, so a capacity you raise or a priority you reorder
while it is running is picked up the next time it chooses something. That is the
same answer every other command gives — each one loads the configuration fresh —
and it is what makes reordering the backlog steer the work rather than steering
the work after a restart.

A run already in flight keeps the configuration its own pull read. Its capacity,
its check budget, and its repair budget were fixed when it was reserved, and
changing them under a running developer would mean a run judged by rules it was
never started under.

A watching session is the same answer said again: `work_poll`,
`blocked_runs_before_intake_hold`, `max_waiting_pull_requests`, `brake_cooldown`,
`brake_escalation_cycles`, and `redeploy_drain_limit` are re-read at every pull
too, so an interval you shorten, a brake you loosen, or a drain bound you
lengthen under a draining session takes effect at the next wait rather than at
the next restart, and a bound you tighten under a standing loop is heard at the
next probe.

### A setting a running build does not know

A change can add a setting and set it in `.yoyodyne/config.yaml` at once,
while the parts of the product still run the build from before it. Such a
part checks whether the repository holding the file has moved past the commit
its build was made from. If it has, the part treats each setting it does not
know as one added since, leaves it out, names it once in its log, and reads
the rest; `yoyo doctor` and `yoyo status` name the part, its build, and the
settings until it moves onto a build that reads them. A build at the
repository's own commit, or one that cannot place itself in the repository's
history, refuses a setting it does not know as a misspelling, as it always
has. So a misspelled setting is still refused by the current build, by every
check, and by `yoyo config validate`. A part on a build from before this
behaviour refuses the whole file until it moves onto a newer build.

### Why each run says why it was there

Every run `yoyo work` starts records, in durable state, why that item was chosen:
where it sat in the order, how much of the queue was pullable, how much of the
machine was free, and anything upstream of it that had changed since it was
admitted. `yoyo status` and a conversation's survey both read it back.

This is not bookkeeping. Work the harness chose and cannot account for looks
exactly like work happening behind your back, and holding intake — which stops
`yoyo work` choosing anything more while what is running finishes — is worth
having only if the thing that chooses actually consults it. Both halves are
enforced rather than conventional: an item you name yourself is exempt from the
hold, because naming it is you deciding it is the exception.

## Running a work item against the workflow definition

The delivery loop's sequence is also written down as data, in the two built-in
workflow definitions this build ships — `delivery.yaml` for a project whose
integration the harness takes, and `delivery-human-approval.yaml` for one where a
person still approves it. **Every new run compiles the one its integration policy
binds and executes it beside the run**, which is the default and takes no
configuration at all. A project that wants its own sequence
[writes one and owns it whole](#the-definition-is-the-projects-to-own).

What "executes" means here is exact, and it is worth being plain about: the
definition resolves where the run goes next and records it. It does not perform
anything. What runs a work item is the same Go control flow it always was — the
run claims the item, invokes the developer, runs the checks, buys the verdict and
takes the promotion lease exactly as it always has — and the conversion that
moves the performing too is a later step with its own configuration.

A new run records a **workflow instance** beside its own record, standing on the
definition's first state, and every boundary the run crosses is put to the
definition: the state the run just performed, the outcome it produced, and the
transition the definition resolves from them. The doors the definition holds are
the registered delivery steps with their bodies replaced by nothing at all, so
delivery is untouched and what the instance costs is one small file write per
boundary.

### The definition is the project's to own

The built-in is the default and not the only option. A project that wants its own
sequence writes it beside its personas, under the same configuration directory,
named for the workflow it replaces:

```
.yoyodyne/workflows/delivery.yaml                  # automatic integration
.yoyodyne/workflows/delivery-human-approval.yaml   # a person still approves
```

Which of the two a run reads is the integration policy above, exactly as it is
for the built-ins: a project whose `approvals.integration` is `automatic` binds
`delivery`, and one where it is not binds `delivery-human-approval`. A project
that keeps neither file runs what this build ships, which is what every project
did before this existed and still takes no configuration at all.

**Nothing is merged between the two.** A project that writes one owns the whole
sequence from then on — the states, the transitions, the terminals — which is the
only arrangement where reading the file tells you what its runs execute. The
other side of that is the cost: a later Yoyodyne that improves the built-in does
not change a project that ejected a copy, so the copy is worth a header saying
where it came from. What it does do is say so. `yoyo config drift` compares each
copy with the built-in this build ships and lists, under `workflow`, every
transition the built-in routes that the copy does not route at all, as
*available*, with both sides; `yoyo config validate` and `yoyo doctor` say the
same in one line on standard error, naming each transition. A run of the copy
that produces such an outcome records a divergence, so offering it takes away
nothing the project chose. Every other difference — a transition the copy sends
somewhere else, a summary it words differently — is listed as *yours* and never
offered, because without a record of what the copy was made from nothing can
tell a project's edit from a later improvement. Nothing is adopted for you:
adopting one is an edit to the copy. Yoyodyne's own repository keeps one —
`.yoyodyne/workflows/delivery.yaml` here was copied from the built-in verbatim,
adopted so that this project runs the arrangement it ships, and a test holds the
two to one sequence: any difference fails it except a transition the built-in
has added and the copy has not yet adopted, which the test names.

**What a copy can change is the sequence and nothing else.** It selects among the
actions this build registered — `work-item.claim`, `candidate.develop`,
`candidate.check`, `candidate.review`, `candidate.integrate`, `run.complete` and
`run.clean-up` — and each action's authority is declared in Go, so no file can
make a run do anything the built-in could not. A state selecting an action
nothing registers, a transition to a destination that does not exist, an outcome
the step it selected never produces, a file answering to another workflow's name,
or a key the schema does not describe: each is refused, all of them are reported
together, and the file is refused whole.

The gate is not among the things a file can rearrange away. A definition that can
reach the promotion without a state that runs the checks and a state that buys an
independent verdict between the last write of the change and the promotion is
refused at compile, whatever order it puts its states in. Configuration selects
the sequence; it cannot make a guarantee optional.

**A copy that is wrong stops the run before it claims anything.** The refusal
names the file and the defect, and nothing falls back to the built-in — a run
that quietly executed a sequence nobody chose, under a name the project had
already used for something else, is the failure this location exists to prevent.
Refusing it costs nothing: no work item has been claimed, no worktree exists, and
no provider has been paid.

A run already in flight is treated differently, because by then the work is under
way and what is broken is only the watching. Such a run finishes exactly as it
would have and records a `workflow_divergence` naming the file, which is the same
thing it records when a definition is edited under an instance already running
it: an instance keeps the digest it pinned and is never migrated, so an edit — a
correct one included — stops the observation of the runs already going and
reaches the next one.

**The rollback is one key.** A project that wants the legacy path — the same
delivery with nothing observing it — writes:

```yaml
execution:
  declarative_delivery: false   # the rollback; the default is true
```

That is the whole of it. It reaches new runs only: everything already in flight
finishes on whatever it started on, in both directions, which is the section
below. `yoyo config show --effective` prints the value that applies and
`--origins` names the file it came from, so a rollback is something you can
confirm rather than assume.

Three fields on the run say what happened:

- `workflow_instance_id` names the instance, and a run carrying one is a run
  executing the definition. It is written when the run is created and never
  afterwards.
- `workflow_unobserved` is why a run has none although its project asked for
  one: the definition could not be built, or the instance could not be created.
  The run delivers as it would have and what is lost is the watching. Without
  it, such a run reads like a rolled-back one and is counted as one the
  definition agreed with.
- `workflow_divergence` is why the run stopped being observed: the definition
  sent it somewhere it did not go, refused an outcome it produced, could not be
  stepped at all, or had no outcome for the way the run ended. A run carrying one
  is a run to read before the definition is trusted with anything, which is still
  ahead of it.

  That last case is what keeps the record honest. A run can end by a route no
  definition expresses — a review that ended without a verdict and without the
  operator's stop, a `complete` that failed, a worktree that could not be cut
  before the first attempt — and none of those is observed, deliberately, because
  naming the nearest outcome would record the run ending somewhere it did not. So
  the instance is left standing where the two last agreed, and a run that reaches
  a terminal status with its instance still mid-graph records the gap itself as
  the divergence, naming the state it stopped in.

  That holds however the run reaches its terminal. A run its own process ends
  records it there; a run whose process died and is settled by `yoyo reconcile`
  has the same gap recorded by the sweep, in the same words, whether the
  settlement completes it, blocks it, or fails it. The completed case is the one
  worth naming: the work lands and the item is settled on it, so a run whose observation
  stopped halfway would otherwise read exactly like one that walked the
  definition to the end.

  **What is recorded is the gap, not the settlement.** A process that died can
  still have left its instance on a terminal — an ending the definition has an
  outcome for is stepped before the process stops writing — and such a run is
  settled carrying no divergence, on every one of those three settlements. That
  is the recorded baseline's blocked trace:
  `reconciliation-blocks-a-run-interrupted-while-developing` stops writing as the
  developer's attempt ends, the developer's ending sends its instance to
  `abandoned`, and the sweep blocks the run with nothing to record. An empty
  divergence there is the observation having finished rather than the sweep
  having missed it, which is why it is measured rather than left to be read off
  an absent field.

All three are on the run's summary, so `yoyo status <beads-id>` and its `--json`
carry them like every other fact about a run, and a divergence and an unobserved
run each get a line there. Neither is a reason a run ended: the run delivered
exactly as it would have, and what diverged or went unwatched is the observation.

Three divergences are already known and expected. The first two are
interrupted processes rather than anything about the work. A run interrupted while its
reviewer was being asked resumes at the checks rather than at the review, because
a resumed run re-earns the whole gate, and no definition has a transition from
the review back to the check; such a run records a divergence naming both. A run
whose merge a person approves, stopped to restart onto a new build while its
approved change was being pushed, is the same case one state later: its instance
is left standing in `publish` rather than sent to `abandoned`, and the resumed
run's checks record the divergence from there. A
process killed inside integration is settled by the sweep as succeeded with its
instance still standing in `integrate`, and records the gap that leaves. (That
is a local promotion; a process killed while landing through a pull request is
settled on the forge's answer instead, as
[a protected target lands through its pull request](#a-protected-target-lands-through-its-pull-request)
says.) Both are
left as divergences deliberately — the definition is missing a path the pipeline
takes, and an observation that quietly agreed with itself would be worth nothing.
The third is a replay conflict handed back to its developer, and only where a
project's own copy predates the transition for it: `integrate` answers
`reconciling`, which the built-in routes back to `develop`, so a run observed
through the built-in walks from the conflict to the developer and on without
diverging. A copy made before that transition existed does not route the
outcome, so a run executing it records the refusal as its divergence until the
copy adopts the line `reconciling: develop` under `integrate`; `yoyo config
drift` offers it, as the paragraph on copies above says. This repository's own
copy is one of those until a change carrying it lands.

**The default and the rollback both reach new runs only.** Whether a run is
observed is settled once, when the run is reserved, and read back off the run's
own record by every later process. So a run already in flight when you roll back
keeps being observed to its terminal, and a run started under a rollback you have
since undone carries on to its own terminal with no instance and nothing watching
it. There is no migration in either direction, which is the same rule an
in-flight instance is held to when the definition itself changes: it keeps
running the definition it was pinned to, or it stops being stepped and says so.

That is the price of the rollback, and it is worth stating plainly: writing
`declarative_delivery: false` does not stop the runs that are already going. It
decides what the next one does.

## Publishing through pull requests

This section is about run branches and their pull requests. A release tag is
published separately, under `approvals.releases`. Under
`human`, the default, a person cuts a release with `make release` and pushes
its tag. Under `automatic` the supervisor's maintenance pass cuts a release the
Lead Product Manager decided, once its notes and readiness stamp are on `main`,
and pushes the tag alone under the harness's identity. It needs neither of the
settings below. [Cutting a decided release](operations.md#cutting-a-decided-release)
is the whole of it.

By default Yoyodyne is entirely local: it creates a branch and a worktree, runs
the work, and fast-forwards your target branch. Nothing is pushed, and a
repository with no remote never notices publishing exists.

A project opts in the way it opts in to automatic integration. **Both settings
matter**: publishing opens the pull request, and integration is what merges it.

```yaml
approvals:
  publishing: automatic
  integration: automatic   # required for the harness to merge what it opened

execution:
  remote: origin   # the default; name another remote if yours is not origin
```

If you cannot push to that remote — you are contributing to somebody else's
repository — name your fork as well:

```yaml
execution:
  remote: upstream     # where pull requests are opened; you need no push access
  push_remote: fork    # where run branches go; the one you can push to
```

With both on, a run works like this:

1. **The developer phase publishes.** When a developer attempt finishes, the
   harness commits its work under its own identity, pushes the run branch to
   `execution.remote` — or to your fork, if you named one; see [Publishing from
   a fork](#publishing-from-a-fork) — and opens a pull request against the
   target branch on `execution.remote`. Each repair attempt pushes
   onto the same branch and updates the same pull request, so one change never
   ends up with two places to be reviewed. This happens *before* the checks run:
   a pull request is where work is reviewed, and work that does not pass yet is
   exactly what a reviewer should be able to see.
2. **The reviewer's verdict merges it.** An approving verdict authorizes the
   merge, and the harness asks the forge to perform it — it never pushes your
   target branch. Nothing about the gate changes: the same passing checks, the
   same independent-reviewer evidence, and the same fast-forward rule that gate
   integration also gate the merge, and the remote target is checked again right
   before the call, so a target that moved in the meantime refuses the merge
   rather than having the forge reconcile it. That holds of a merge
   [reissued after a dropped connection](#waiting-out-a-network-that-dropped)
   too: the check is made again on each attempt rather than once in front of
   them, so what authorizes a merge made after a wait is a reading of the target
   taken after that wait.
   The merge is asked for as of *when your branch protection is satisfied*
   rather than as of now, so required checks that are still running are waited
   for by the forge instead of refused seconds after the approval. Administrator
   override is never used to get past them. Waiting that way needs **"Allow
   auto-merge"** enabled in your repository settings, which is off by default;
   when it is off and nothing is holding the pull request back, the harness
   simply merges, so a repository without branch protection needs no setting
   changed at all. Only the combination of the two — something holding the
   request back and no way to queue the merge behind it — cannot be published
   to, and the run says exactly that and names the setting rather than
   reporting a merge that mysteriously fails.
3. **The merge method is a merge commit.** The harness names it rather than
   taking your repository's default, because it is the only method that puts the
   reviewed commit itself on your target branch. A squash replaces it with a
   commit nobody reviewed, and GitHub's rebase always rewrites what it merges —
   new committer, new SHA, even when the request needs no rebasing — so both
   would leave the remote carrying a copy of the work your local branch does not
   have. The method is recorded on the run and on the work item, along with the
   commit the merge produced.
4. **The merge is confirmed, then the branch is cleaned up** on both sides,
   locally and on the remote, on the same compare-and-swap evidence. The
   confirmation waits briefly and boundedly, because a forge's own record of a
   request can lag the merge it just performed. If the forge refuses outright —
   a request that conflicts with its base, a merge method the repository
   forbids — the run reports which requirement was unmet rather than a generic
   failure.
5. **A merge the forge queued ends the run rather than being waited for.** It
   lands minutes later, when your checks pass. The run reports the pull request
   as queued and finishes: your change is already in the local target branch,
   which is the authoritative one (on a
   [protected target](#a-protected-target-lands-through-its-pull-request) it is
   not, and nothing local moves until the forge merges), and the run branch stays on the remote
   because that is what the forge still has to merge. On a protected target the
   run's local branch and worktree stay too, until the forge's merge is
   confirmed, because nothing proves the change is on the target before then.
   A request the forge's merge queue has taken is read as a merge the forge
   still holds, not as one it dropped. The work item is the one
   thing the run does **not** settle — it stays open, with the queued merge named
   on it, because closing it as integrated would record a publication that has
   not happened and may not. `yoyo reconcile` settles both afterwards: it asks
   the forge, and either finishes the publication and settles the item — closed,
   or put back in the backlog parked or waiting on a named impediment where the
   run's own records say its change does not discharge it, its landing claim or
   what its reviewer approved (merge
   commit recorded and your local target branch caught up
   onto the forge's merge commit, with the branch the merge consumed deleted
   afterwards as hygiene that cannot hold the closure up) — or, if the forge dropped the queued merge
   because something it required went unmet, records an outstanding publication
   carrying the forge's own account of the drop — the reason it stated, the
   requirement its merge state reports unmet, or, where it gives neither, that
   it gave none beside the checks and merge-queue events the harness could read
   — and puts the item on the development manager's docket with a blocker
   rather than closing it, whatever repair attempts the run has left. A drop
   on a protected target whose head fell behind, failing nothing the change
   touches, is not handed back: the change is brought up to date from the kept
   branch, checked and reviewed again, and queued again, as a queued head behind
   its target is. It never
   merges anything itself: what is done about a requirement that stopped the
   forge is the development manager's to decide — a repair, a re-run, or a
   re-arm, each carried out by the harness, or, where the forge's account names
   a repository setting only a person can change, that exact step asked of
   you — and re-arming a dropped merge is a bounded triage decision — one per
   publication, carried out by `yoyo triage rearm` — rather than something a sweep
   does.

`gh` is invoked by the harness and never by a developer or reviewer: no role is
given a publishing credential, tool, or request to push or merge. For the reviewer that
is enforced by its adapter: Claude Code refuses every tool, while Codex permits
read-only inspection with tool network access and external integrations disabled.
The reviewer returns a verdict; the harness performs publication and merging.

For the developer it is not. A developer has a shell in its worktree and runs
under your account, so it could in principle reach a `gh` you have
authenticated; what stands in the way is its backend's sandbox and the harness
contract in its prompt, not a boundary the harness enforces. What does hold is
that your local target branch is authoritative: work an agent pushed by itself
is not integrated by having been pushed, and a pull request merged behind the
harness's back moves the remote away from the local branch, which the harness's
own check of the remote target then refuses rather than force-resolves.

### Publishing from a fork

Everything above assumes you can push to the remote you publish into. When you
cannot — the ordinary situation for a contributor to somebody else's
repository — `execution.push_remote` names the remote your run branches go to
instead, and the pull request is opened across the two repositories:

```yaml
execution:
  remote: upstream
  push_remote: fork
```

Both remotes have to exist in your checkout. Add the fork the way you would add
any remote, and check both with `yoyo doctor`, which names whichever one is
missing:

```bash
git remote add fork git@github.com:you/theirproject.git
yoyo doctor
```

Nothing else about publishing changes, and nothing about it is a second mode.
Run branches are pushed to the fork, the pull request is opened against the
remote you publish into with the head qualified by your account, and every
question about the target branch — whether it may still be merged into, where
the forge's merge left it, catching your local branch up afterwards — is asked
of the repository the work is going into. The merged run branch is deleted from
the fork, because that is the only place it ever was.

Your fork's account is read from the fork remote's URL rather than configured
separately, so there is nothing to keep in step with it. A repository that does
not have the remote you named publishes nothing and says which remote it was
looking for, the same way a repository with no remote at all does.

### Publishing without automatic integration

`approvals.publishing: automatic` with `approvals.integration: human` is
supported and does exactly half of the above: the change goes through the same
checks, independent review, and repair rounds as under automatic integration,
and once the reviewer approves it the harness pushes and opens the pull
request, and then stops. **It merges nothing.** The pull request is opened only
for an approved change: the developer's attempts before that are committed on
the run branch and not pushed, so nothing unreviewed reaches the button you
merge with. You get an open pull request, a run branch that stays on the
remote, and a preserved worktree; the harness never merges the request.

Once it has published, the run ends and gives up its developer slot, so other
ready work can start. Its item stays claimed, and the item's notes, `yoyo
status` and the dashboard all say it is waiting for a person to merge pull
request #N. Each check of the forge, which the supervisor makes on a schedule of
its own every `execution.forge_check_interval` (five minutes by default), apart
from the maintenance pass, then asks the forge about every request waiting this
way (`yoyo forge-check` makes one check by hand):

- **Merged:** the local target branch is brought onto the merge by
  fast-forward, the item is closed with the merge commit named, so work
  waiting on it can start, and the run is recorded as landed. Its branch and
  worktree are then removed, once the local target is shown to contain the
  change; after a merge that rewrote the change, such as a squash, they stay
  and the run is shown as still owing its cleanup.
- **Closed without merging:** the item goes back to the Lead Product Manager,
  parked with a note naming who closed the request and when, so nothing starts
  it again before she decides whether to drop the work, revise it, or admit it
  again. The branch and the worktree are kept, and nothing is deleted.
- **Still open:** nothing changes, and the next check asks again, unless the
  target branch has moved past the request because other people's work
  landed first. Then the harness brings the request up to date, at most once
  per check: it first withdraws any merge the forge was set to make of it and
  checks that it is withdrawn, then replays the change onto the new target,
  runs the configured checks and the independent review again on the
  replayed change, and pushes it to the same request, which waits for you
  again. The run takes a developer slot while it does this. A request the
  forge is already merging is left alone, and the harness reads the request
  again just before it pushes, so it never pushes over a merge you have
  started. If the replay conflicts, the developer is given the conflict with
  the conflicting files named; these rounds are counted against a limit of
  three of their own, not the item's repair attempts, and a conflict after
  the third stops the run for the development manager with the change kept.
  However often the target moves, these updates never use up the run's
  allowance of resumed promotions. If the harness cannot bring the request up
  to date at all, because the run's branch, worktree, approval or developer
  session is gone, it says so once on the item, and the request is shown as
  the development manager's to decide rather than only yours to merge.

How often the forge is checked is `execution.forge_check_interval`, five
minutes by default and at least a minute; setting it is the development
manager's decision. The check runs on its own schedule, not inside the
maintenance pass, so a slow or failing maintenance step never delays it, and it
runs only for a project whose `approvals.publishing` is `automatic`. Each check
reads the pull requests waiting for a person to merge them, the reviews and
comments on them, and how far the target branch has moved past each. The reads
GitHub can answer conditionally are asked that way, carrying the answer kept
from the last check (in the product's state directory, as
`forge-responses.json`), so an answer that has not changed costs a "not
modified" reply rather than the whole answer again. The batched query for each
request's state is GitHub's GraphQL API, which has no conditional requests, so
it is asked in full: one query for up to 50 requests.

```yaml
execution:
  forge_check_interval: 5m   # the default
```

A check that cannot reach the forge changes nothing, and the next check tries
again. A change a check read but could not finish acting on, such as closing an
item whose pull request merged while the tracker write timed out, is read and
acted on again by the next check; a write repeated after it had in fact gone
through leaves the item as it was, with no second note. Neither stops a run or
holds back other work.

That is deliberate rather than a gap. Merging is a promotion, promotion is what
`approvals.integration` governs, and a harness that merged under a `human`
integration policy would be taking the decision that setting reserves for you.

| `publishing` | `integration` | What you get |
| --- | --- | --- |
| `human` | `human` | Reviewed change on a local branch and worktree, preserved for you. |
| `human` | `automatic` | Local fast-forward into the target branch, artifacts removed. Nothing pushed. |
| `automatic` | `automatic` | Pull request opened, merged on approval — or queued with the forge until your required checks pass — and the branch removed locally, then on the remote once the merge has happened. |
| `automatic` | `human` | Pull request opened once the reviewer approves, and left for you; the run frees its developer slot. Nothing merged. The item closes once you merge, or goes back to the Lead Product Manager if the request is closed unmerged. |

### Which branch is authoritative

**The local target branch.** Your work is where that branch says it is. The
exception is a target branch the forge protects, where the forge's copy leads and
the local one follows it: see
[a protected target lands through its pull request](#a-protected-target-lands-through-its-pull-request).

Merging is not a second promotion performed on the remote. The harness
fast-forwards the local target exactly as it always has, and the forge merges
the pull request carrying exactly that commit. One promotion, one reviewed
commit, the same commit on both sides.

The merge itself does not leave the two at the same commit, and no forge merge
method would: **the merge leaves the remote target at your local target plus one
merge commit**, made by the forge and identical in content. The last step of the
promotion is to catch your local branch up onto the remote, which is an ordinary
fast-forward onto a commit that already contains the promotion. Nothing is
rewritten, reset, or merged, and nothing is decided: that is the `git pull` you
used to run yourself.

A catch-up the harness cannot make cleanly is held rather than forced, and says
why:

- **Uncommitted work in your checkout that the incoming commits would
  overwrite.** The branch is left where it is and the file is named. The
  exception is the work tracker's own exports — `.beads/issues.jsonl` and
  `.beads/interactions.jsonl`, the same two a run is allowed to rewrite in your
  checkout while it works. They are derived from a store that is authoritative
  elsewhere, so their churn is discarded and the catch-up goes through.
- **A remote that has diverged from your local branch** — a history somebody
  rewrote, or work that reached the remote another way. Which of the two is
  right is your answer rather than the harness's, so it is reported and nothing
  moves. A promotion refused on one records it against the product, and the line
  [chooses no work](operations.md#unwedging-a-target-branch-that-diverged-from-the-forge)
  until a `yoyo reconcile` finds the branches converged.

A merge that landed after its run had finished, and any catch-up that was held,
are swept by `yoyo reconcile`, which also removes the leftover local branches of
settled runs whose work the target already carries. Catching a branch up takes
that branch's promotion lease, so it never races a run promoting into it.

Because the forge performs the merge, the harness checks that relationship
rather than assuming it. Before the merge, the remote target must contain the
commit your promotion was made from and carry exactly its content — that is what
tells a target another run already published into from someone else's work.
After the merge, it must contain the promoted commit itself, unrewritten. It
need not carry exactly its content: a merge that lands among others — ten held
requests merged in one sitting — leaves every promotion but the last under a
merge commit later merges have built on, and requiring equality there reported
nine confirmable publications as unconfirmable for good. What is recorded as the
merge commit is the one the forge names for the pull request, where that commit
is on the remote target with the promoted commit as a parent, or otherwise the
one found in the remote history with the promoted commit as a parent; the
forge's record never decides the confirmation, only what is recorded. A forge that rewrote the
commit is reported, not reconciled, and the run branch is left on the remote for
whoever decides which history is right.

If a promotion onto an unprotected target cannot be published — the forge is
unreachable, the remote target moved, or the forge refused the merge — the run
still succeeds and closes its item, and reports an *outstanding publication*. A forge that could not be reached
is [waited out and asked again](#waiting-out-a-network-that-dropped) first, so
an outstanding publication over a dropped connection is one that went on being
dropped rather than one reset the next attempt would have survived. The change is integrated where
it counts; only its publication is unfinished, and it is reconciled by hand.
Nothing is ever force-pushed to resolve it. On a protected target the same
failures leave nothing integrated, so the run stops rather than closing the item;
the next section says how.

### A protected target lands through its pull request

Before it promotes, a publishing run asks the forge whether the target branch is
protected, both ways GitHub protects one: per-branch protection, and a ruleset
carrying a pull-request, required-status-check, or update rule. It is the same
question `make release` asks before a cut. The answer decides the order of the
two halves above.

**An unprotected target** is promoted exactly as described above: the local
target is fast-forwarded onto the reviewed commit, and the forge merges the pull
request carrying it.

**A protected target is never moved locally ahead of the forge.** The run
commits the change, checks that the local target still stands where the change
was written against, and asks the forge to merge, with the local target left
where it was. The reviewed commit reaches the remote only through the forge's
merge, and the local target follows by the catch-up above: a fast-forward onto
the remote, taken under the branch's promotion lease. So no ending of the run
leaves your local target ahead of the remote:

- **Merged.** The run reads the remote target and records the change as merged
  only once it finds the reviewed commit there; the catch-up then brings the
  local target onto the forge's merge commit, and the item closes.
- **Merged on the forge's word only.** The forge reports the request merged and
  the remote target does not carry the reviewed commit — a merge that replayed
  the change as fresh commits does this. The run is not recorded as merged: it
  stops at its merge with the forge's state on its record and the item handed
  back, as a refused merge is. The same reading by `yoyo reconcile`, for a
  queued merge or an interrupted landing, leaves the run where it was, writes
  the disagreement on it, and lists it for the development manager with the
  cause given as uncertain.
- **Queued.** Nothing moves locally. The worktree and branch are kept, because
  nothing proves the change is on the target yet; `yoyo reconcile` catches the
  local target up once the forge merges, closes the item, and cleans up.
- **Refused or dropped**: a required review, a failing check, anything the
  forge would not merge. The change is on its pull request and on no target
  branch, so the item is not closed. The run stops and hands the item back with
  the forge's answer as the blocker, keeping the record `yoyo triage rearm`
  repeats the merge from once the requirement is met.
- **The remote target moved** after the landing was prepared. Nothing was
  promoted, so this is a lost race rather than a divergence: the local target
  is fast-forwarded onto the remote and the change is replayed onto it, with
  the checks and the review re-earned, under the same
  [retry budget](#losing-a-race-for-the-target-branch).
- **The process was killed** after the landing was prepared and before the
  forge's answer was heard. The run recorded the landing before asking, and
  `yoyo reconcile` settles it on what the forge says rather than on the local
  target, which says nothing here: merged is confirmed on the remote target,
  caught up onto, closed, and cleaned up, or left at its merge as above where
  the remote target does not carry it; queued is recorded as a queued landing and settled like any
  other; anything else hands the item to a person, as the run itself would have.

**Why.** On a protected target, promoting locally first strands commits. A
merge the forge refuses or holds leaves the local target ahead of the remote,
and every later run that has to bring the target onto the remote collides with
it. That happened on 2026-09-20 and again on 2026-09-24, and both times every
run stalled until the checkout was reset by hand.

**A forge that cannot be asked is treated as protecting the branch**, and the
run says so on the work item. The protected path costs an unprotected target
nothing it needs, since the change still lands by the merge, while the other
reading could move a branch the forge then refuses. Every publishing run
records which path it took, and why, as the `Target branch:` line in its notes
on the work item.

### What publishing needs

- A remote by the configured name. **Without one the run is purely local**,
  reports `publishing skipped`, and behaves exactly as it did before publishing
  existed. That is a property of the repository, not an error.
- The GitHub CLI, installed and authenticated (`gh auth login`). If a project
  asked to publish and `gh` is missing or logged out, the run **fails before it
  claims anything** — a harness that quietly stopped publishing would look the
  same as one with nothing to publish. Only `gh` answering that it is not
  logged in twice in a row, about 30 seconds apart within the same start,
  counts as logged out, because `gh` gives the same answer when its request
  to GitHub fails on the way; one such answer followed by a login that works
  lets the run go on. A login check that fails without that answer, such as
  `gh` timing out while it reaches GitHub, is asked again three times over
  about a quarter of a minute; if it still cannot say, or the ask after one
  "not logged in" answer gets no answer at all, nothing is claimed and the
  item is put back and tried again at the next poll, with the session saying
  runs cannot start because GitHub could not be reached, and nobody is asked
  to log in.
- Permission to merge the pull request. The target branch itself is never
  pushed, so a branch protected against direct pushes — requiring a pull
  request, a build check, or a review — is merged into normally, provided the
  account `gh` is authenticated as may merge and the request satisfies whatever
  the protection requires. Only the run branch is pushed. If the protection is
  not satisfied, the run stops with the unmet requirement named, the item is
  handed back to you, and your local target is left where the forge has it —
  see [a protected target lands through its pull request](#a-protected-target-lands-through-its-pull-request).
- **Merge commits allowed** in the repository's settings, since that is the
  method the harness asks for. A repository that permits only squashing or only
  rebasing refuses the merge, and the run reports that refusal — it does not
  fall back to a method that would replace the reviewed commit with a rewritten
  copy your local branch does not have. A protection rule requiring linear
  history has the same effect.

## Working one repository from more than one machine: `team`

Team mode is for a repository worked by more than one copy of the harness, each
on its own machine, sharing one remote. It is off unless the committed
configuration turns it on, so every factory working the repository reads the
same value:

```yaml
team:
  enabled: true
```

Turning it on is the Lead Product Manager's decision and the development
manager applies it
([working alongside other contributors](designs/working-alongside-other-contributors.md#5-two-factories-and-the-same-work)).
With it off, the harness works the repository alone: it takes no claim on the
remote, reads no team pause, and no start of new work waits on the remote.

With it on, the harness claims each item on the shared remote before it starts
it, so two factories never do the same work:

- **Taking.** Before a fresh run claims an item in the tracker, the harness reads
  the intake hold, fetches the claims and the team pause from the remote
  (`execution.remote`) in one fetch, and pushes `refs/yoyodyne/claims/<item id>`
  with a lease that fails if the reference already exists. While the team pause
  (`refs/yoyodyne/pause`, set and cleared with
  [`yoyo pause --team`](operations.md#pausing-everything-and-resuming-it)) is
  set, no item the harness chose is claimed; one the operator named on this
  machine still is. The tracker is claimed only after that push
  succeeds. An item another factory holds is not started this turn, and the
  schedule says who holds it; it is tried again at the next poll. A remote that
  cannot be reached starts no new work in team mode, because a claim cannot be
  taken without it.
- **Renewing.** While the run holds the item — running, waiting for a person to
  merge, or stopped and kept for a decision, which is any run in flight or any
  item this machine's tracker still shows as claimed or blocked — the watch loop
  renews the claim every 15 minutes, with a lease naming the commit it last
  pushed. A renewal that cannot reach the remote is said on the schedule, tried
  again at the next poll, and charges the run nothing.
- **Taking over.** A claim nobody has renewed for two hours may be taken over,
  with a lease naming the stale commit. The new claim names the earlier holder,
  and so does a note on the item. A claim this machine left from an earlier run
  of the same item is taken on by the next run without waiting. A claim counts
  as this machine's own only when its record under `team-claims/` is still held
  and names the very commit the remote has; a claim under the same name is
  never enough, so a second home on the same machine is held to the same two
  hours as anybody else.
- **Releasing.** Once the run no longer holds the item, the watch loop deletes
  the reference with a lease naming its own commit. A claim taken in the last
  15 minutes is not released, because a run takes its claim a moment before
  it records itself and claims the tracker, and the watch loop must not take
  that moment for a run that has ended. A reference that is no
  longer this machine's, because another factory took it over, is left alone and
  said on the schedule.

Each claim is a commit of the empty tree whose message records the factory
holding it (the factory identity: the product id, the machine identity kept in
the home's `machine-identity.json`, and the forge account the harness acts as),
the item, the
run, and when it was taken and last renewed. What this machine holds is kept
under its state directory in `team-claims/`. Only the harness pushes these
references, as it pushes pull request branches; no agent is given anything that
writes one.

### What the factories share: the records reference

Reports, what was done about them, directives and later changes to directives
travel between the team's factories as one file each, named by its own
identifier and never rewritten; a change to a directive is a new file naming the
directive. They are kept in the reference `refs/yoyodyne/records` on
`execution.remote`, built in a Git repository of the harness's own under the
state directory, `records.git`, so nothing is written in your repository.

Each forge check shares them. The records other factories shared are copied
into this machine's own report and directive records, naming the factory that
filed them, and the ones filed here are sent. If another factory sent first, the
check reads theirs and sends again; a record already on the remote stands. A
directive from a Slack reply is named by the Slack message, so a reply two
factories both see is one directive, and the reply is answered once the
directive is shared or found already recorded. With the remote out of reach, the
reply is told the directive is kept on this machine and shared at the next forge
check. `yoyo status` counts the records not yet shared. Only the harness writes
the reference; no agent is given anything that writes one.

Team mode needs three things of the project, and `yoyo doctor` refuses team
mode in plain words where any is missing: the harness has to publish through
pull requests (`approvals.publishing: automatic`), because the forge is where
factories learn about each other; the scheduler service has to be on
(`services.scheduler.enabled`), because the watch loop is what renews and
releases claims, including those taken by `yoyo run`; and the remote has to
accept references under `refs/yoyodyne/`, which doctor tests by pushing
`refs/yoyodyne/probe/doctor` and deleting it again. A push that never reaches
the remote is reported as a check that could not be made, not as the forge
refusing the reference.

## Waiting out a provider that refuses

When the provider reports that a usage limit is exhausted, the run pauses rather
than failing: nothing is cleaned up, the Beads item stays claimed, the worktree
and branch survive, and the developer session is kept so the reissued attempt
continues the same change. This covers both provider invocations a run makes — a
developer attempt is reissued, and a review the provider declined is asked for
again without redeveloping the change or spending a repair attempt. Two settings
bound that wait, both written in Go's duration syntax (`6h`, `90m`, `45s`):

```yaml
execution:
  usage_limit_max_pause: 6h
  usage_limit_in_process_pause: 6h
  usage_limit_unknown_reset_pause: 30m
  server_overload_pause: 90s
```

`usage_limit_unknown_reset_pause` is the interval between probes: how long a run
sleeps before reissuing the attempt and finding out whether the provider will
serve it now. It applies whether or not a reset time was named, which is the
whole of the polling discipline. A limit reported *without* one is not the same
as having no capacity — an exhausted overage allowance reports this way while
the ordinary rolling window keeps resetting on its usual schedule — so the work
is waitable and simply carries no deadline. A limit reported *with* one is
waitable and carries a deadline that is an upper bound rather than a gate: a
reset time is a claim about the provider, and claims go stale in both directions,
because capacity gets bought mid-wait and a rolling window can free room before
the quoted edge. So a run sleeps this interval or the time left to the deadline,
whichever is shorter, and then asks again; a probe into a window that is still
closed costs one refused request and re-parks on whatever the provider now
reports. Every probe spends the same budget as any other wait, so a provider
that keeps refusing reaches the maximum rather than polling forever. The same
interval paces what is sent fresh into a limit with no reset named: a watching
session sends no new developer run, and fires no scheduled role turn, on the
refused model until one interval after the later of the refusal and the last
probe of it, and then sends one as the probe (see
[a limit with no reset is probed on a paced interval](operations.md#a-watch-session-inside-a-recorded-window)).

The same interval is how often a run asks again when the provider is
[not authenticated or cannot be reached](operations.md#waiting-out-a-provider-nobody-can-reach),
and how long a watching `yoyo work` leaves a provider nobody can reach before
pulling into it again to find out. That wait spends none of the budget below and
has no maximum: nothing but a person logging in or the network returning ends
it, so there is no bound a run could sensibly stop on.

`usage_limit_max_pause` is the longest a single run will spend waiting **in
total**, across every pause it takes. The budget is per run, not per pause,
because a provider that keeps refusing would otherwise walk a run far past the
configured maximum one individually-acceptable wait at a time. A reset time that
does not fit in what the run has left is treated as no usable reset time: the run
stops and records a blocker naming what it already spent, instead of sleeping on
it. The `6h` default covers the provider's five-hour limit with slack and
deliberately stops short of its seven-day one, because a capacity problem that
would cost days needs a person rather than a timer. Setting it to `0` disables
waiting entirely, so every exhausted limit blocks immediately.

`usage_limit_in_process_pause` is how much of that bound a run will spend
sleeping inside the `yoyodyne` process. It defaults to the same `6h`, so by
default every probe the harness will take is taken here and the run continues on
its own once the limit resets. Lowering it — say to `1h` — makes the process
sleep probes until it has spent that hour on the run and then exit, with the run
still in flight and its deadline recorded. Two things continue that same run,
and either process gets the whole bound again: running `yoyo run` on the same
item, or [`yoyo reconcile`](operations.md#waiting-out-a-provider-usage-limit),
which continues it itself once the recorded deadline has passed and no process
is serving the wait, so a run left this way does not hold a developer slot
until somebody types the verb.

It is also what bounds a run parked on an operator pause — `yoyo pause`, which
holds everything the harness would spend at every provider-call boundary. That
pause has no configuration of its own and no maximum: what lifts it is the
operator rather than a clock, and time spent held is accounted separately from
`usage_limit_max_pause`, because the provider never refused the run. What it
shares is this bound on how long a single process will stay open waiting, and
the durable park behind it: a run held past the bound exits with the park
recorded, and `yoyo run` on the same item continues it once `yoyo resume` has
lifted the pause. See the README for the whole of that behavior.

The bound is on how long one process stays open for a run, so it counts every
probe that process has already slept rather than each probe separately. Applying
it per probe would bound nothing: a probe interval of `30m` fits under a `1h`
bound however many times it is taken, so a six-hour deadline would hold the
process open for the whole six hours in half-hour slices. It spans phases for
the same reason — a process that waited half an hour for the developer and half
an hour for the review has been open for an hour.

Both paths record the deadline in durable run state *before* any waiting begins,
so a process that dies mid-wait loses nothing and a restart serves the same
deadline rather than retrying straight back into the limit. What each probe will
spend is committed before it is spent, for the same reason, and the unspent
remainder of a probe cut short is given back — so the recorded total is what was
actually waited. `yoyo reconcile` leaves a paused run whose deadline has not
passed alone for the same reason it leaves a repair loop alone: it is not an
interrupted run, it is a run that is owed the attempt it was refused. Once the
deadline has passed with no process serving the wait — the process that was
asleep on it exited on `usage_limit_in_process_pause` — the sweep continues the
run itself, in its own worktree and developer session, and the run's record
says the sweep did; see
[Waiting out a provider usage limit](operations.md#waiting-out-a-provider-usage-limit).

A reset time that is unreadable or already in the past stops the run with a
blocker naming what refused it. A reset that is not in the future is refused
deliberately: a limit still declining work while claiming it has already reset
is not describing a wait, and honoring it would mean reissuing straight back
into the same refusal.

A reset beyond what the run has left of `usage_limit_max_pause` — including the
probe a limit with no reset time would wait for — is a wait the harness will not
take, so it records no blocker. The run
ends cancelled, recorded as ended by something outside the work (cause
`usage-window`) with the reset it would not wait for; it gives its claim back, keeps its branch
and worktree, and goes on the development manager's list of stopped runs, which
holds the item until she decides. That holds only while the branch or the
worktree is still in the repository: once both are gone, the run leaves her list
and holds nothing, and the item is pulled again in its ordinary priority order
with nobody deciding anything. It counts toward nothing: not the failure-storm brake, not the
item's review rounds, repair grant, or re-run, and not a watching session's
memory of what it has tried. Where the provider named the
reset, the ended run's record holds more than its own item: a watching session,
including one restarted after the run ended, starts no other work whose run
would ask for the refused model until the reset, and that work keeps its place
in the order. Work on a model the provider still serves goes on being pulled.
Where the provider named no reset, the ended run's record holds the same work
until the next paced probe rather than until a reset, and where it named a limit
over the whole account, every model on that account is held with it.
The item's notes, the run's
ending in `yoyo status` (and its `capacity_blocked` entry), and the channel all
name the window and its reset.

These three settings are not only a run's. A conversation turn you typed —
`yoyo chat`, interactive or `--message` — waits out a refusing provider under
exactly the same bounds and the same polling discipline, because an operator who
has said how long the harness may wait out a limit has said it about every
invocation they pay for. Two things differ. The budget covers the message you
are waiting for rather than one run, across however many rounds that message
takes. And a wait this configuration will not take fails the turn instead of
parking it: a run leaves its deadline in durable state for a later invocation to
continue, and a turn has no such record, so it says what refused it and when the
provider claimed it lifts, and saying the same thing again takes the turn. What
the turn had already done is unaffected either way — tracker actions applied by
a round that finished stay applied, and only the invocation the provider declined
is reissued. The turns the harness takes for itself — a stopped run delivered to
the development manager, a recurring firing, a correction, the Slack sink's —
read none of this and fail on the refusal as they always did, because each of
them already paces itself on it and a `yoyo work` session that slept through a
window inside one turn would be a session choosing nothing for hours.
[A provider refusal outside a run](operations.md#a-provider-refusal-outside-a-run)
covers what an operator sees while it happens.

`server_overload_pause` is the same discipline on a different clock, for the
other way a provider refuses without judging the work: its own servers are
transiently unable to serve the attempt. That names no reset time at all and
lifts in seconds rather than hours, so a run waits this interval — `90s` by
default — and reissues, rather than parking for the half-hour probe interval a
usage limit uses. Everything else is shared with the paragraphs above: the
deadline is durable before the wait begins, the reissue continues the same
worktree and developer session, and each wait spends `usage_limit_max_pause`, so
an overload that never lifts walks into that maximum and stops with a blocker
instead of reissuing forever. `yoyo resume` releases one of these waits exactly
as it releases a usage-limit wait.

Ordinary transient throttling still never reaches any of this: the provider CLI
retries that itself, and the harness does not duplicate the wait. What the
harness acts on is the terminal result that CLI ends on once its own retries are
spent — an `api_error` reporting HTTP 529 — because the provider has stopped
retrying by then and something has to. An overload is the only terminal
`api_error` that becomes a wait *of this kind* — one on a deadline the provider
named, spending `usage_limit_max_pause`. The rest are covered by
[the relaunch budget](#relaunching-a-run-the-provider-killed) below, and one of
them becomes a wait of the other kind once that budget is spent: a terminal
`api_error` whose detail is plainly a dropped connection —
`API Error: Connection closed mid-response` is the specimen — is then
[waited out on the recovery window](#waiting-out-a-network-that-dropped) rather
than blocking the item.

`yoyo resume <beads-id>` is the one thing that overrides a recorded deadline,
and it overrides nothing else. It moves the next probe to now, for when the
reset has stopped being true — you raised the account's capacity, say — because
the deadline is a claim about the provider and you are the one who can change
what it is a claim about. It never stops the run: a process asleep on the wait
acts on the release within seconds, and the run keeps its claim, its branch, its
worktree, and its developer session. If the provider still refuses, the run
records the new report and waits again, so a premature release costs one refused
request. See the README for the whole of that behavior.

### Serving a turn from a permitted alternate model

Waiting is the right answer for a run and the wrong one for a decision. On
2026-09-07 at 06:00 the model the management roles were configured for closed its
capacity window while the model the developers and reviewers run on still had
one: the deciders stopped, the doers did not, and every item held for a
development manager decision sat behind a role that could not take a turn until
somebody hand-edited three agents onto the other model.

An agent may therefore name one alternate model and be served by it while its own
model has no capacity. It is stated in the agent's own block, beside the model
and the account, and it is off unless the agent says otherwise:

```yaml
agents:
  development-manager:
    role: development-manager
    model: fable
    failover:
      enabled: true
      model: opus
```

`enabled` is `false` for every agent that does not write it, so nothing acquires
this by inheriting a bundle or by upgrading the executable — which agents are
worth serving from a second model is a judgement about the work, and a management
role that has to keep deciding and a developer whose work can wait out a window
are different answers to the same question. Setting `enabled: false` while
leaving `model` in place switches the behaviour off without losing the choice, so
turning it back on is one word. The two keys are read together: a layer that
supplies a `failover` block replaces whatever it inherited whole, rather than
switching failover on over an alternate some other layer named.

Off by default has a price, and it was paid once: between 2026-09-08 and 09-13
every agent of this project ran on one model, that model's seven-day window
closed with a reset five days off, no agent had turned this on, and nothing
moved for five days. So a project whose every agent runs on one model with no
alternate named is a [`yoyo doctor`](operations.md#checking-the-installation)
warning under `failover`, before any window closes; and while a window is
holding every role, the channel and `yoyo status`
[say so](reporting.md#the-provider-holding-every-role), naming the reset and
this block as the remedy.

There is exactly one alternate. A list would be a routing policy; this is a
fallback, so the second endpoint either has capacity or the turn waits as it did
before. An agent that enables failover and names no alternate is refused, as is
one that names its own endpoint — a failover to the endpoint whose window just
closed is a second refusal rather than an alternate.

The alternate may name a provider and an account as well as a model, and both
default to the ones the agent already runs on:

```yaml
agents:
  development-manager:
    role: development-manager
    backend: claude-code
    model: fable
    failover:
      enabled: true
      model: second-model
      provider: second-provider
      account: second-account
```

That is there because the window that closes is not always the model's. A whole
provider can decline — an account suspended, a subscription exhausted, the
provider down — and an alternate that could only ever name another model on the
same provider is no answer to that. An agent that names only a model fails over
within its own provider, exactly as it did before these two keys existed.

`provider` and `account` say where an alternate is served, so a block that names
either and no `model` is refused: it says where and never what, which would read
as a configured crossing that can never happen. That holds with `enabled: false`
too — switching failover off keeps a choice already made, and there is none to
keep in a block nobody finished.

A crossing is refused where the file is read if the alternate names a provider
this project does not name, one that cannot be held to the tool access the
agent's role requires, or an account that could not sign that provider in. The
account is the one the agent would actually be served under — the account it
names, or the pool's first that can sign its own provider in — rather than only
the alias the `failover` block wrote down, so an agent that named no account of
its own is refused here too. The same three are asked again at the moment of the
substitution, because which tools a role can use is not something to take on trust from a check
that ran earlier.

A crossing that cannot be resolved when a conversation opens — an account edited
away under a running harness, say — leaves that conversation with no failover at
all, and `yoyo chat` says so on stderr. It is not degraded to a substitution
within the provider: the alternate's model belongs to the other provider, so
asking this conversation's own provider for it would meet an unknown selector at
exactly the moment the fallback existed to save the turn.

**A crossing covers conversation turns and exchange rounds.** An alternate on
the agent's own provider serves its side threads as well; one that leaves the
provider does not, because a side turn is answered on the endpoint the agent is
configured for and there is no crossing for it to take. An exchange round crosses
because its prompt already carries every earlier round, so the other provider is
sent the whole thread and no session; the exchange records the provider and
account that answered. An agent whose alternate names a provider therefore has
its conversation and the questions other roles ask it carried through a window,
and its side turns waiting the window out, alongside the run invocations.
`yoyo agent` says which of the two an agent has.

**An alternate on another provider also stands in for an executable that cannot
run.** Where the agent's own provider's executable cannot be found or started in
the environment the turn is made in — the CLI is not on the PATH this process
was given, or the path `providers.<backend>.binary` names is missing or not
executable — the turn, the scheduled pass, or the exchange round is made on that
alternate instead, and a conversation still opens, saying on stderr which
installation is missing and which alternate is serving it. The substitution is
recorded with that reason and the executable's own account of what was missing,
reaches the channel as a note like any other, and stands for
`execution.usage_limit_unknown_reset_pause` before the agent's own provider is
looked for again. An alternate on the same provider is no answer to this, since
the same executable would start it, so an agent with no alternate on another
provider is never moved: its turn fails with the missing executable and the
[setup that fixes it](provider-plugins.md#executable-setup-and-precedence).
A provider that starts and reports that it is not logged in is not moved by
this: authentication is checked separately, and is handled as
[a provider that refuses](#waiting-out-a-provider-that-refuses) as before.

What happens on a refused turn:

- The configured model is asked first. If the provider declines the turn for
  want of capacity, the same invocation is made once more on the alternate
  endpoint, and the answer that comes back is the answer.
- Each attempt is priced against the endpoint that attempt actually asked, so
  the cost log says what was spent where rather than billing the alternate's turn
  to the model that refused it. A crossing is charged to the alternate's own
  account and provider, which is the subscription the money actually left.
- The endpoint the turn would move onto is checked against the tool access the
  role requires before it is moved. A substitution can never put a role on a
  provider whose sandbox cannot hold that tool access — a reviewer needs a provider
  that enforces read-only access, and a developer one that can scope writes to a
  worktree — and a substitution that would is refused with the tool access named,
  leaving the turn to take the refusal it would have taken anyway.
- **A crossing rebuilds rather than resumes.** Every turn but the first resumes a
  provider session, which is why a later turn's prompt carries so little: the
  session already holds the picture, the operator's earlier messages, and what
  the role has said. A session belongs to the provider that issued it, so a turn
  served on another provider has nothing to resume. What it is handed instead is
  assembled from the conversation's own durable record — the picture it is working
  from, and the exchange its event log holds — with no session identifier anywhere.
  The log carries both sides: each of the operator's messages is recorded by the
  harness before the role is asked to answer it, redacted and bounded exactly as
  the reply is, so the reconstruction replays the exchange in order with each side
  named. A conversation begun before the operator's side was kept has replies with
  no message before them, and the reconstruction says so and tells the role to say
  when that leaves it unsure rather than to fill the gap in. A crossing that could
  not be rebuilt is refused before it is attempted, and the turn takes the refusal
  it already met.
  The turn after a crossing crosses back the same way: the session on the record
  belongs to the provider that served the crossing, so it is not sent, and the
  context is rebuilt again for the provider the agent is configured for.
- The substitution is recorded in the same per-product usage-limit log every
  refusal outside a run is recorded in, carrying the endpoint that was refused and
  the one that served — both providers where the turn crossed, because two
  providers can spell one model name. The conversation's own record keeps the
  whole endpoint that served each turn, and `yoyo chat` says so at the prompt.
- While that refusal stands, the next turn goes straight to the alternate rather
  than paying a refused invocation to rediscover a window the harness has already
  watched close. Affinity is the configured model's: the first turn after it
  stops standing asks it again, so a substitution lasts a window rather than
  becoming a quiet permanent move.
- How long it stands is the provider's reset time where the provider named a
  usable one. Where it named none — or named one already in the past, which
  describes no wait at all — what stands in for it is
  `execution.usage_limit_unknown_reset_pause`, the same interval a run waits
  before probing an undated limit. So an undated outage is a sequence of windows
  one probe interval long rather than one window of unknown length, and the
  configured model is asked again at the top of each.
- The substitution reaches the operator's channel as a note. Nothing stopped —
  that is the whole point of it — but an agent answering on an endpoint the
  operator did not configure it for is a change to what the work was produced by.
  A crossing says which provider produced it and that the context was rebuilt. It
  is said once per window rather than again while one stands, which for an undated
  refusal means once per probe interval: a six-hour outage the provider never
  dated is said around twelve times at the `30m` default, not once per turn.

An agent that has not enabled failover behaves exactly as it did before: one
invocation, under the model it named, and a refused turn recorded as the stoppage
it is — which a turn you typed at `yoyo chat` then
[waits out on that model](#waiting-out-a-provider-that-refuses) under the
settings above, and a turn the harness took for itself fails on. So does an
agent whose alternate is refused too. A run's developer and reviewer invocations
are not covered by this and still wait their window out on the settings above;
what this covers is the turns an agent takes — the conversations, where a
decision nobody can make stops everything downstream of it.

### A conversation too long for its provider session

A conversation's provider session grows with every turn, and a long-held one can
outgrow what the provider will take: it refuses the turn as too long (Claude
Code's `Prompt is too long`, its API's `request_too_large`, Codex's
`context_length_exceeded`), or the compaction that would have shrunk the session
fails. That turn is not failed and the conversation is not replaced. The session
is set aside and the same turn is asked once more in a fresh provider session,
under the same conversation identifier, with its recent context rebuilt from the
record exactly as [a crossing](#serving-a-turn-from-a-permitted-alternate-model)
rebuilds it: the picture the conversation is working from, and the most recent
80 messages of the exchange. The reconstruction tells the role why it has no
session, so it knows the earliest of what it said is gone. Nothing else about the
conversation changes — its agent's memory, its report position, and its picture
carry over as they are.

The conversation's event log records a `session.replaced` event naming the
session set aside, the endpoint that refused it — the alternate's, where failover
had moved the turn — and what the provider said. A reply the provider did not flag
as a failure is read as this refusal only when the provider's notice is the whole
of it, so a role that merely mentions one of these errors is never mistaken for
one. The session is cleared on the record before the fresh attempt, so a fresh attempt that is refused too fails
that turn only, and the next turn rebuilds again rather than resuming the session
that was refused. A turn is given one fresh session, not a loop of them.

A rebuilt conversation is also checked against the selected adapter's input
limit before it is sent, with five percent left for framing. Oldest replayed
messages are dropped first and their omission is named to the role; current
instructions and evidence, memory, decisions and docket records are preserved.
Codex's 1,048,576-character bound includes the role contract and inspection
instructions its adapter adds. If the endpoint nevertheless refuses for request
size (`input_too_large` or `request_too_large`), the turn gets one shorter
reconstruction before it can fail. This also applies to the memory-save turn
before compaction and to the receiving endpoint on failover. A save refused on
the old session retries from the durable record; its writes are recorded before
the waiting message continues. A capacity wait retains the shortened request
and its spent size retry; an intervening turn rebuilds from the latest record
with the reduced history allowance. If that reconstruction fails, the error is
returned and the recorded replacement's event position is kept. Once no old
messages are left to drop, the briefing's documents give way, shipped
documentation first and specifications last, and the role is told which and how
to read them; the role's instructions, the standing goals, the current work and
the turn's own evidence never do. These bounds belong to the adapters and add
no configuration key.
See [request size protection](guides/conversation/how-fresh-the-picture-is.md#how-fresh-the-conversations-picture-is-and-how-to-refresh-it) for the
compaction and refusal behavior.

### Pinning an agent to a model version

A model selector is a family alias by default — `opus`, `fable` — and an alias
floats: it follows the provider's current best for that family without anybody
editing a file, and the run evidence records the exact identifier the provider
reported serving. That is the right default and it stays the default.

What an alias cannot do is hold a version still. Comparing two weeks of work,
reproducing something a particular version did, or running a persona tuned
against one release all need the selector to stop moving, and the alias's whole
virtue is that it does not. So an agent may name a version as well, in the same
block as the model, the account, the persona binding, and the failover
alternate:

```yaml
agents:
  architect:
    role: architect
    model: opus
    model_version: claude-opus-5-20260401
```

`model_version` is absent for every agent that does not write it, and an agent
without one behaves exactly as it did before this existed. Naming it is the whole
of the switch — there is no `enabled` beside it, because unlike failover there is
no judgement worth keeping while it is off. Stating it empty in a later layer
removes an inherited pin and puts the alias back to floating. A version that is
the alias itself is refused: it pins nothing, and the thing it would fall back to
is itself. So is one that is also the agent's `failover.model` — the model a turn
moves to when a family has no capacity is not the version that family was pinned
to.

**The pin is a preference, not a requirement.** Versions get retired, and an
agent whose pin the provider has stopped serving would simply stop taking turns —
the same stall failover exists to prevent, reached from the other direction. So:

- The pinned version is asked for. If the provider serves it, that is the whole
  of it: one invocation, and nothing is recorded or said.
- If the provider answers that it has not got that model, the same invocation is
  made once more under `model` — the family alias, which is by definition the
  family's latest — and the answer that comes back is the answer. There is no
  table here mapping versions to families, and nothing to keep up to date when a
  family gains one. A refusal that is *not* the provider lacking the model is
  handled where it belongs rather than here: no capacity goes to `failover.model`
  if the agent named one, and anything else fails the turn under the version that
  asked, as it would have under the alias.
- Each attempt is priced against the model that attempt actually asked for.
- The fallback is recorded in the same per-product usage-limit log a failover
  substitution is, carrying the version that was refused, the model that served,
  and `substitution: availability` — so one record answers "which model served
  this turn, and why" whichever mechanism chose it. The conversation's own record
  and `yoyo chat` say which model served.
- While that stands, the next turn goes straight to the alias rather than paying
  a refused invocation to be told the same thing again. It stands for
  `execution.usage_limit_unknown_reset_pause` and no longer: a provider that has
  not got a model quotes no deadline for getting one, so the pin is asked for
  again at the top of each interval. A version that was skipped once and then
  forever would be an alias the operator believes is a pin.
- The fallback reaches the operator's channel as a note, said once per interval
  rather than once per turn, exactly as a capacity substitution is. A pin
  silently not being honored is the one outcome that would make the evidence
  false.

**Pinning an agent never costs it failover.** The pinned version is asked for
through the same path the family alias would have been, so which mechanism
answers a refusal is decided by the refusal rather than by an order fixed in
advance:

- The provider having no capacity for the pinned version is failover's, and
  `failover.model` answers it — exactly as it would have had nothing been pinned.
  Falling back to `model` there would buy nothing, because the alias floats over
  the same family and is therefore inside the same window. The closed window is
  recorded against the pinned selector, so the next turn inside it goes straight
  to the alternate.
- The provider not having the pinned version is the fallback's, and `model`
  answers it. That attempt is then subject to failover in its turn, so a version
  the provider has retired during a capacity outage still reaches the alternate.

Each hop records itself, because one entry naming both would name a model that
refused a turn nobody asked it.

A pin covers the same invocations failover does: the turns an agent takes as
itself, its conversation and the rounds where another role asks it something. A
run's invocations are not among them, and neither of them asks for the pin: the
reviewer's asks for the reviewer agent's `model`, and the developer's asks for
whichever selector the item's own labels chose under
[`execution.developer_models`](#a-developer-model-chosen-by-the-items-label) —
which is the developer agent's `model` for an item that mapping names no label
of, and the mapped one otherwise. `yoyo agent list` says so for every pinned
agent rather than leaving it to be assumed. A recurring task's pass is the
agent's own turn and carries the pin, unless the task
[names another model](#a-tasks-own-model), which carries none.

### An agent's effort level

`effort` sits beside `model` in an agent's block and says how hard the agent's
provider is asked to think on every invocation of that agent: its developer or
reviewer invocations in a run, its conversation turns, the rounds where another
role asks it something, its side threads, and its recurring and program manager
passes. Claude Code accepts `low`, `medium`, `high`, `xhigh`, and `max` — its own
`--effort` flag, which the harness passes — and anything else is refused when the
file loads, naming those five.

The template `yoyo init` writes states `effort: medium` for every agent. That is
not a preference: it is Claude Code's own default for the model `opus` serves
today, Opus 5.5, which its model configuration documentation gives as `medium`
(every other model that takes an effort level defaults to `high`). Writing it
down pins the level where it was, so it does not move when the alias does, and
makes it something a record can say. A later change of level is an edit to this
key.

The key is optional. A Claude Code agent without one passes no level, and Claude Code
resolves its own from the environment, the machine's settings, or the model's
default — which is how every agent ran before the key existed and how a project
whose file predates it still runs. Stating it empty in a later layer removes an
inherited level. A project generated before the template carried it hears of
it from [`yoyo config drift`](#extending-a-built-in-bundle) as an available
value.

**The level belongs to the agent, not the model.** A model
[`execution.developer_models`](#a-developer-model-chosen-by-the-items-label)
maps an item to, a model a [recurring task](#a-tasks-own-model) names, a pinned
version's fallback to its alias, and a
[failover alternate](#serving-a-turn-from-a-permitted-alternate-model) all serve
the turn at the agent's level. The [run endpoint pair resolver](#developer-slot-endpoints)
also accepts an explicit alternate effort and refuses incompatible inherited
levels. For existing conversation failover, the one exception is a failover that crosses onto
a provider that does not accept the agent's level: that turn is asked with none, and its record
says none was asked rather than the level configured, so the failover still
saves the turn.

**Codex receives a level only when the agent sets one.** On fresh and resumed
invocations, including developer, reviewer, conversation, and recurring turns, the adapter
passes `--config 'model_reasoning_effort="high"'` for `effort: high`, before
`resume` when resuming. This overrides personal Codex settings. Omitting `effort`
or setting it empty passes no effort override, so the Codex CLI resolves its own
configured level. Yoyo does not read the account's Codex home. Read-only Codex
roles — reviewers and the management roles — still ignore the account's Codex
configuration for isolation (see [provider capability validation](provider-plugins.md#capability-validation)),
so one with no `effort` runs at Codex's built-in level for its model, not the
level in the account's `~/.codex/config.toml`. To run such an agent higher, set
`effort` on it in the project configuration.
The catalog below lists model defaults as reference values, not overrides Yoyo
passes when effort is omitted:

| Codex model | Accepted levels | Default |
| --- | --- | --- |
| `gpt-6-astra`, `gpt-6.1-sol`, `gpt-5.6-sol`, `gpt-daybreak-blue-latest` | `low`, `medium`, `high`, `xhigh`, `max`, `ultra` | `low` |
| `gpt-6-sol`, `gpt-5.6-terra`, `gpt-daybreak-red-latest` | `low`, `medium`, `high`, `xhigh`, `max`, `ultra` | `medium` |
| `gpt-6-luna`, `gpt-5.6-luna`, `codex-auto-review` | `low`, `medium`, `high`, `xhigh`, `max` | `medium` |
| `gpt-5.5` | `low`, `medium`, `high`, `xhigh` | `medium` |

Established against **codex-cli 0.159.2**: `codex exec --help` and
`codex exec resume --help` establish the config override and its placement;
`codex debug models --bundled` supplies these levels and defaults without a
provider call. Local validation in an isolated `CODEX_HOME` shows that
`model_reasoning_effort` takes a string (an integer is refused). That CLI accepts
unadvertised strings locally too, so parsing alone cannot establish model
support. Yoyo validates against the recorded bundled catalog in
`internal/backend/testdata/codex-cli-0.159.2-effort.json`: an unsupported level is
refused at configuration load with accepted values named. An unlisted selector,
including an unverified exact model version, is refused because this build has
no established levels or default for it. The same check covers Codex models in
failover, developer mappings, and recurring tasks. A provider a project
[declares](provider-plugins.md) inherits its adapter's effort policy.

For the technical-health program manager, configure `backend: codex`,
`model: gpt-6-astra`, `effort: high`, with failover disabled and no model-version
fallback. Deploy a build carrying this support before activating that live
configuration; activation and the first-pass proof belong to delivering the
technical-health program manager (yoyodyne-ifd.430.13.20). This change adds no
configuration key: it extends the existing `agents.*.effort` key.

**Every record says what was asked.** A run records the developer's level at
reservation — read back by every attempt, as its account and model are, so an
edit to the key reaches the next run and never one already in flight — and
the reviewer's with its verdict; both appear in the item's notes beside the
models. A conversation records the level of its last turn, an exchange round and
a side thread record theirs, a recurring or program manager pass records its
pass's, and a branch review records its reviewer's. Every line in the cost log
carries the level its invocation asked for, so each turn is pinned to one even
where the conversation's own record has moved on. An absent requested level
means no override was asked for. Codex records carry
`effort_description`, with `provider_*` and `review_*` names on run records,
to distinguish `high, from the agent` from `high, from the Codex configuration`
when the stream reports the latter level, or `not reported, from the Codex
configuration` when it does not. `yoyo config show` prints the key beside the
model, `yoyo agent list`
says `model opus at medium effort`, `yoyo status` says it beside the model on
the line of each running run and each conversation in flight — `developing, on
claude-opus-5 at medium effort` — and carries it under `--json`, and the
dashboard shows it beside the model on a run's card. Records keep the
provider-reported level separately as `resolved_effort` and `effort_reported`,
with corresponding `provider_*` and `review_*` fields on run records. A stream
that reports no effort records `effort_reported: false`: the served effort was
not reported, and the requested level is never copied into it. The current
Codex `exec --json` stream normally omits effort; a `session_configured` event
that includes `reasoning_effort` records that value. Every invocation's cost
line preserves both facts, even when a later turn replaces the conversation's
record. Sweep evidence uses the effort actually requested by the serving turn,
rather than re-reading the configuration after a provider substitution. Run
notes, status lines, and dashboard cards use the Codex effort description,
including its source and an unreported level. Claude Code lines whose record
names no level read as they did before the key existed.

### Developer sub-agents on a cheaper model

A developer run can plan on its own model and hand bounded pieces of coding to
sub-agents on a cheaper one, through the provider's own sub-agent tool. The
developer session stays the one invocation the harness launched and stays
accountable for the change: it reads what its sub-agents did and verifies it
before handing the change over. The design is
[developer sub-agents](designs/developer-sub-agents.md).

**A run with sub-agents on is told how to use them.** Every developer
invocation given sub-agents is also given a built-in instruction, after the
developer persona. The harness chooses it from the models the invocation runs
on, reading each model by the family its name carries, so `opus` and
`claude-opus-4-7` are the same:

- **An Opus developer with Sonnet or Haiku sub-agents** is given
  `internal/orchestrator/developer-sub-agents-opus-main.md`. Nearly all of such
  a run's cost is the developer reading its own context again on every turn,
  so it keeps that context small: a sub-agent explores and returns a summary
  of at most twenty lines; another writes each bounded piece, runs the
  checks and fixes what fails, briefed with the files, the intended change, when it is
  done and the repository's own conventions, and answers in a fixed three-line
  report; the developer reviews each piece by its diff, and before submitting
  reviews the whole change as one diff and runs the checks itself, reading
  only how they ended.
- **A Sonnet developer with Opus sub-agents** is given
  `internal/orchestrator/developer-sub-agents-sonnet-main.md`. The sub-agent is
  the expensive side here, so the developer consults it to review its plan and
  for hard calls, giving it what it needs in the brief, and never hands it the
  writing, the checks, or the reading of files.
- **Any other arrangement** is given
  `internal/orchestrator/developer-sub-agents.md`: plan the change itself, hand
  the writing of code to sub-agents one bounded piece at a time, saying which
  files to change, what the change must do, and how to check it, read what
  each one changed before handing out the next, and verify the whole change
  itself before submitting. It writes code itself only where handing it over
  would cost more, such as a change of a few lines.

In every arrangement a sub-agent's word that checks passed is not the
developer's verification, and how the change is divided into pieces is still
the developer's decision; the harness does not split the work. The
instructions are built into the program, so every project receives the same
text and nothing in a project's own files, its persona included, changes them.
An invocation that goes without sub-agents — the setting off, a provider that
does not offer them, a check that did not confirm them, or a usage limit on
their model — is given none, and receives exactly what it received before the
instructions existed. The run's record notes the instruction under its
sub-agent setting, as `instruction`, with the file and the harness build it
came from, and its line in `yoyo status` says so, for example `given the
built-in sub-agent instruction developer-sub-agents-opus-main.md from build
0123456789ab`. A run that later goes without sub-agents, whether for one of
those reasons or because it was moved to a developer slot that does not turn
them on, keeps the note, and its line then reads `an earlier attempt was given
the built-in sub-agent instruction ...`, so a trial can still tell which runs
received which.

Sub-agents are off unless the configuration turns them on. Off is a developer
invoked exactly as before the setting existed: the same tools, the same
command line, and nothing about sub-agents on the run's record.

```yaml
agents:
  developer:
    subagents:
      enabled: true      # off when absent
      model: sonnet      # the default when enabled and no model is named
      effort: medium     # optional; absent leaves the provider's own default

execution:
  max_concurrent_developers: 2
  developer_slots:
    - subagents: {enabled: false}   # slot 1 runs without them
    - subagents: {model: haiku}     # slot 2 uses the agent's setting on haiku
```

- **Where it belongs.** `subagents` sits in the developer agent's block. Any
  other role naming it is refused when the file loads: reviewers do not use
  sub-agents. A layer that states the block replaces an inherited one whole, as
  `failover` does.
- **Slots.** An entry of `execution.developer_slots` may carry its own
  `subagents` with `enabled` and `model`. The slot's value wins where it states
  one, then the agent's, then off. The effort is always the agent's.
- **The model** is asked of the same provider and account as the endpoint
  serving the run, and defaults to `sonnet`.
- **The effort** is checked against the levels the provider can apply to a
  sub-agent — for Claude Code, the same five as `effort` — and one it cannot
  apply is refused when the file loads, never dropped.
- **Providers.** Claude Code offers sub-agents and Codex does not. Whether a
  provider offers them is its adapter's to say, and no configuration key can
  change it; a provider a project declares on an adapter inherits that
  adapter's answer. Sub-agents turned on where no provider the agent or slot
  could run on offers them are refused when the file loads, because the
  setting could never take effect. Where some do and some do not — a slot pair
  with a Claude Code primary and a Codex alternate — the file loads, `yoyo
  config validate` says once which provider will serve runs without them, and
  a run on that provider goes without them and its record says so, for example
  `sub-agents off for this run: Codex does not offer them`. Falling back to an
  alternate never depends on sub-agents.
- **When a change takes effect.** The setting a run uses is written on its
  record before its first launch and read back by every attempt after,
  repairs included, so an edit reaches runs that start after it. A run that
  started with nothing configured keeps running without sub-agents.

**What holds a sub-agent in.** On Claude Code the harness defines the only
sub-agent a run may start, on the command line and named for the run, so no
definition in the repository, the account's home, or the provider's own
configuration is used. Its tools are the run's own allowed tools without the
sub-agent tool, so it cannot start a sub-agent of its own. It runs inside the
developer's process, in the worktree, under the developer's settings: the same
sandbox and the same write rules. A hook refuses any other sub-agent type and
any sub-agent asked to run in the background, and background work is switched
off in a session with sub-agents — for its shell commands too — so nothing a
sub-agent starts outlives the run. Stopping, timing out, or interrupting the
invocation ends its sub-agents with it, and a restarted run never resumes one.

**Checked before every invocation that would have them.** What a provider
says it offers is not relied on alone, because the installed CLI can be
upgraded under a running harness. Before each developer invocation that would
be given sub-agents, the harness launches the installed Claude Code the way
that invocation is launched, asks it questions over its control channel, and
sends no prompt, so no model is called and nothing is spent. It confirms that
the CLI names `--agents` and `--forward-subagent-text` (on any version other
than 2.1.286, which they were read from), that it loaded the run's own
sub-agent on the configured model, that it rejected none of the settings, and
that it will run the hook that refuses every other sub-agent. Where any of that
does not hold, or the check cannot be made, that invocation runs without
sub-agents and the run's record says why in the check's own words — for
example `sub-agents off for this run: the installed claude-code (2.2.0) did not
confirm what sub-agents are launched with: the flag --forward-subagent-text is
not in its help`. Nothing else about the run changes. Two things cannot be
confirmed without running a sub-agent, and so rest on what was read from Claude
Code 2.1.286: that a sub-agent runs inside the developer's own process, and that
the provider reports usage for each model. A provider that stops reporting
usage per model leaves the split unknown on the record rather than guessed.

**A usage limit on the sub-agents' model alone.** Claude Code names some
usage limits for one model family, such as its weekly Sonnet limit. Where the
limit it reports is on a family the sub-agents run on and the developer does
not — a weekly Sonnet limit on a run whose developer is on Opus — the run does
not wait and does not move to its alternate endpoint: the developer carries on
the work itself, and the run's later attempts go without sub-agents until the
limit resets. Its record and status say so, for example `sub-agents off for
this run: the sub-agents' model has reached the provider's Sonnet weekly limit,
so the developer works without them until it resets at Jan 23 09:00 PST`; a
limit that names no reset time keeps them off for the rest of the run. A limit
the harness does not recognize is called an unrecognized usage limit, with the
provider's own name for it after those words. A limit on the whole account, or on the developer's own model, is the
run's, and is waited out or answered by the endpoint fallback as described
under [waiting out a provider that refuses](#waiting-out-a-provider-that-refuses).

**What it costs, and what is recorded.** A sub-agent's spend is the run's: it
is inside the cost the provider reports for the invocation, so it counts in the
run's and the work item's cost, the account's usage limits, and every spend
limit, exactly as the developer's own use does. Each cost line also carries
`models`, what the provider reported each model doing, and the run's record
carries the last session's split as `provider_model_usage`; where the provider
reports a total only, the split is left unknown rather than estimated. Each
call to a sub-agent is in the run's event log on the events that start and end it: when,
the model, the task as the developer described it, how many tools it used, and
its usage where reported. A run's line in `yoyo status` and its dashboard card
say whether sub-agents are on, which models did its work and what each cost,
and how many sub-agent calls it has made, with any interrupted ones counted.
Every event a sub-agent produces counts as output for the limit that ends a
run after five minutes without any, and that limit is not lengthened for
sub-agents; time a sub-agent spends counts in the run's own time limits.

Turning sub-agents on by default, or changing the default model, is the
development manager's decision about developer models, made after a trial
comparing a slot with sub-agents against the others on cost per merged change
and first-review approval.

### Skills and instruction files a Codex role is given

A Codex role is given the skills and instruction files the project names in a
top-level `codex` section, and nothing else. Skills, plugins, and instruction
files in the Codex home of the account a turn runs under — `~/.codex/skills`,
`~/.codex/AGENTS.md`, the plugins its `config.toml` enables, and the like — are
not loaded, whether the role is a developer, a reviewer, a conversation, or a
recurring pass, and whether the turn starts a session or resumes one. Neither
are skills under `~/.agents/skills` or the repository's own `.agents/skills`. To
give a role one of them, name it:

```yaml
codex:
  skills:
    # A directory holding SKILL.md, or the SKILL.md itself.
    - path: .yoyodyne/skills/code-review
      roles: [reviewer]
  instructions:
    - path: docs/agent-notes.md
    # A personal file is given only when the project names it.
    - path: ~/.codex/AGENTS.md
      roles: [developer]
```

A relative path is read from the harness's own checkout of the repository,
for every role — never from a run's worktree, so a change under review cannot
rewrite the instructions its reviewer is given — and `~/` is the home
directory of whoever runs the harness. A file named for a reviewer therefore
takes effect once the change that edits it has landed. `roles` narrows an entry to those roles; without it every role gets
it. The harness reads each file and puts it in the prompt between the role's
contract and its task, with a skill's own directory named so the role can read
the files the skill refers to. A named file that cannot be read stops the turn
before the provider is asked, with the path in the error, rather than running
the role without it. An entry with no path, or a role that does not exist, is
refused when the file loads. Plugins cannot be named: none is loaded.

Two things are not personal and stay. A developer's turn still reads the
repository's own `AGENTS.md` (or `AGENTS.override.md`) from its worktree, as
Codex always has. And the account's `config.toml` still applies to a
developer's turn where nothing overrides it, so the
[effort rule](#an-agents-effort-level) is unchanged — except for the settings in
it that carry instructions: `developer_instructions` is emptied on every turn,
and `model_instructions_file`, `experimental_compact_prompt_file`, and
`compact_prompt` set at the top of the file are left out of what the turn
reads. Nor does a developer's turn start any MCP server the account's
`config.toml` or the worktree's `.codex/config.toml` lists: each one is turned
off by name on every turn
([provider plugins](provider-plugins.md#capability-validation)).

Every record says what was loaded, by name and source, and says `none` for
each kind where that was nothing: a run keeps the developer's as
`provider_loaded` and the review's as `review_loaded`, a conversation keeps its
last turn's as `provider_loaded`, and every Codex turn's `run.started` event
carries the same one-line account, for example
`skills: none; plugins: none; instruction files: AGENTS.md (repository, /path/to/worktree/AGENTS.md)`.
A Claude Code turn's record also names its settings sources and connectors; see
[the next section](#settings-memory-skills-connectors-and-instruction-files-a-claude-code-role-is-given).

This adds the `codex` configuration key. A part of the product still running a
build from before it refuses a file that carries it; `yoyo config validate` and
`yoyo doctor` name any such part, and the product restarts it on this build
when it moves its parts onto the build. How the CLI is
kept from loading the rest is in
[provider plugins](provider-plugins.md#codex-skills-plugins-and-instruction-files).

### Settings, memory, skills, connectors, and instruction files a Claude Code role is given

A Claude Code role is given the skills and instruction files the project names
in a top-level `claude_code` section, and nothing personal. From the Claude
Code home of the account a turn runs under it reads no settings file
(`~/.claude/settings.json`, with the hooks, permissions, and plugins it
enables), no memory (the auto-memory index and its notes), no skill, agent, or
plugin, no MCP server, no claude.ai connector — Gmail, Calendar, and the rest
attached to the account on claude.ai — and no instruction file
(`~/.claude/CLAUDE.md` and its rules). That holds whether the role is a
developer, a reviewer, a conversation, or a recurring pass, and whether the turn
starts a session or resumes one. Neither are skills in the repository's own
`.claude/skills` or the CLI's built-in ones. The section has the shape of the
[Codex one](#skills-and-instruction-files-a-codex-role-is-given), and its
entries are read the same way:

```yaml
claude_code:
  skills:
    - path: .yoyodyne/skills/code-review
      roles: [reviewer]
  instructions:
    - path: docs/agent-notes.md
    # A personal file is given only when the project names it.
    - path: ~/.claude/CLAUDE.md
      roles: [developer]
```

A relative path is read from the harness's own checkout, `~/` is the home
directory of whoever runs the harness, and `roles` narrows an entry. The harness
reads each file and adds it to the role's standing instructions after its
contract. A named file that cannot be read stops the turn before the provider
is asked. Plugins, MCP servers, and connectors cannot be named: none is loaded.
The `codex` and `claude_code` sections are separate, so a file named in one is
not given to the other provider's roles.

What a developer reads from its own worktree is the repository's and stays: its
checked-in `.claude/settings.json`, which is where its project hooks come from,
and the `CLAUDE.md` files in the worktree. A `CLAUDE.md` in a directory above
the worktree is not the repository's and is not read. Every other role reads no
settings file and no `CLAUDE.md` at all, so the repository it inspects cannot
configure it. Admin-managed policy settings installed on the machine still
apply, as they do to every Claude Code session.

Every record says what was loaded, by name and source, with `none` for each
kind that was empty, in the same places as a Codex turn's — `provider_loaded`,
`review_loaded`, and the `run.started` event — for example
`settings sources: .claude/settings.json (repository, /path/to/worktree/.claude/settings.json); skills: none; plugins: none; connectors: none; instruction files: CLAUDE.md (repository, /path/to/worktree/CLAUDE.md)`.

This adds the `claude_code` configuration key. A part of the product still
running a build from before it refuses a file that carries it; `yoyo config
validate` and `yoyo doctor` name any such part, and the product restarts it on
this build when it moves its parts onto the build. How the CLI is kept from
loading the rest is in
[provider plugins](provider-plugins.md#claude-code-settings-memory-skills-connectors-and-instruction-files).

## Relaunching a run the provider killed

Not every way a provider ends an invocation is a refusal it names in advance.
Sometimes it dies: the API answers with an error its own retry ladder did not
outlast, or the connection carrying the response goes away before the reply is
finished — `API Error: Connection closed mid-response`, which quotes no HTTP
status because nothing answered. The work was never judged and nothing is wrong
with the change. Rather than failing, the run relaunches itself:

```yaml
execution:
  transient_relaunches_before_blocking: 2
```

The dead invocation is reissued in the same worktree and the same developer
session, so an attempt that died mid-response continues the change it had already
started rather than deriving it again. No wait is attached, because there is no
condition to wait out: a dropped connection is already gone, and the provider's
own retries are spent before the harness sees the terminal.

A stream that ends one invocation twice spends the same budget only where its
first ending cannot be trusted. An invocation's answer is its first terminal
when that terminal reported no failure, named how the invocation ended, and
carried the text it ended with: a later terminal is then recorded in the run's
event log as an anomaly and asks for nothing. Where the first terminal was not
that, neither ending can be told apart from the other — a subagent's completion
carrying a terminal's marks is read as the invocation's, so the run's own ending
arrives looking like the duplicate — and the invocation is asked again rather
than published. Both endings stay in the run's event log either way. A stream
the harness genuinely cannot read still fails the run.

One budget covers both provider invocations a run makes. A review the provider
killed is asked for again on the same count, without redeveloping the change,
because what the budget bounds is how much of the provider's weather a single run
absorbs rather than how often either role is asked. Nothing is handed back to the
developer, so a relaunch spends no repair attempt.

Relaunches are counted in durable run state before each one begins, so a process
that dies mid-relaunch resumes against the budget it had rather than a fresh one.

Setting the bound to `0` buys no relaunches at all: the first provider death is
the last, and the run stops there. It is **not** an opt-out of
[waiting a dropped connection out](#waiting-out-a-network-that-dropped), which
is a different rule and is not configured — a death that is plainly a reset
connection is waited out on the recovery window at `0` exactly as it is at `2`,
because what the operator ruled is that the harness never fails outright on
anything that can recover. What `0` decides is how much of the provider's
unclassifiable weather one run absorbs before it stops.

What happens once the budget is spent depends on what killed the invocation. A
death nothing can classify stops the run and records a blocker on the work item
naming the provider's own last message. A death that is plainly a dropped
connection does not: it is
[waited out and asked again](#waiting-out-a-network-that-dropped) past the
budget, on the backoff every other transport failure gets, and only a run that
spends that window as well stops. This budget is the right bound for provider
weather nobody has classified; a reset connection is not that, and stopping on
one is what cost four runs their finished work on 2026-09-03.

What else that blocker says depends on what the run was carrying, because a
provider dies during a repair attempt as readily as during the first one. A run
nothing had judged yet says plainly that no check failed and no reviewer asked
for repair. A run killed inside its repair loop names the repair attempts it had
spent, the failing check, and the findings it was answering, and says the
provider stopped it rather than that verdict — the evidence is unresolved rather
than dismissed.

A refusal that would stand is never relaunched. A terminal `api_error` quoting a
4xx status — a malformed request, a key that is not permitted, a limit the
provider is enforcing — earns the identical answer on the next attempt, so it
fails the run as it always did; so does a 529, which is a wait rather than a
relaunch, and so does any terminal the API did not report at all. An invocation
ended twice whose first ending cannot be trusted is the one thing outside the
API's own errors that still relaunches, because it is not a verdict on anything;
one whose first ending can be trusted is answered by it, as
[when the provider dies mid-run](operations.md#when-the-provider-dies-mid-run) says.

## Waiting out a network that dropped

A run touches somebody else's network at its most expensive moments: it pushes
the run branch, opens and updates the pull request, reads where the remote target
branch stands, asks the forge to merge, confirms the merge, deletes the merged
branch, catches the local branch up, and makes every provider invocation over
it. It ends by writing to the tracker, which is not a network but is a store
other processes are writing to, and a `bd` too busy to run judges the work no
more than a reset connection does.
**A failure at one of those whose class says the next attempt may well succeed —
a connection reset, a network drop, a transport-level refusal — is waited out and
asked again rather than recorded as terminal.**

The rule is the operator's, and what produced it is four runs killed in one day
on 2026-09-03, each at its final publish or integrate step, each by one
connection reset, each with the work already completed and some of it already
reviewed. The
[intake hold](#watching-instead-of-draining) then held the whole line three
times, because the blocked runs came one after another.

**There is nothing to configure.** The waits are Fibonacci seconds — 1s, 1s, 2s,
3s, 5s, 8s, 13s — capped at half an hour and reaching that cap after about
seventy minutes, and each boundary gets a two-hour window of its own, which is
about twenty attempts. The numbers are the harness's and the same for every
product, exactly as the [watching session's](#watching-instead-of-draining)
retry of a tracker it could not read is: what they measure is how long a
connection that comes back takes rather than anything about a project. Each
boundary has its own window because a network that dropped a push says nothing
about a merge.

**Nothing that is an answer is waited on.** An authentication failure, a merge
the forge refused, a protected branch whose requirements are unmet, a conflict,
and any 4xx all earn the identical answer next time, so they are reported as
promptly as they always were. So is a failure whose class the harness does not
recognize: the set is deliberately small, and anything outside it keeps exactly
the behavior it had. The full recoverable-versus-terminal taxonomy is the
architect's, and this does not wait on it.

**Every wait is recorded before it is taken**, on the run itself, with the
boundary, which attempt it was, the interval, and the failure it waited out. So a
process that dies mid-wait comes back to the window it had already spent rather
than to a fresh one, and a run that waited a network out and finished says so on
the work item rather than merely looking slow. A window that runs out escalates
rather than going quiet: what the boundary would have produced is produced — an
outstanding publication, a blocker on the item — with the attempts and the time
in front of it.

A role's conversation reaches the same store, and its calls are under the same
rule with the same numbers: a triage decision, an admission, a note, a closure,
and the reads that gate them are waited out and asked again, with one window per
operator message shared by every call in it, each wait recorded on the
conversation as a `tracker.retried` event, and only a call that spent the
window reported the way it always was. Nothing about that is configured either.

[Waiting out a network that dropped](operations.md#waiting-out-a-network-that-dropped)
in the operations guide is the same thing said for an operator reading a run,
and says what the conversation shows on screen while it waits.

## Losing a race for the target branch

A run promotes its change by fast-forwarding the branch it was written against,
which requires that branch to still be where the run started from. On a target
the forge protects the local branch is not fast-forwarded — the change lands
through its pull request ([a protected target lands through its pull request](#a-protected-target-lands-through-its-pull-request))
— but the same requirement holds, and a remote target that moves between the
landing being prepared and the forge being asked to merge is a lost race too,
answered by the same replay and the same budget. It may not
be: another run can promote into the same branch first, and an operator who
commits to it while a run is working moves it just as effectively. The
promotion fails closed in both cases — nothing is force-merged and nothing is
reset — and the run then re-prepares rather than dying on it:

```yaml
execution:
  integration_retries_before_reconciliation: 2
```

Each lost race replays the change onto wherever the target went, runs the
configured checks again, and obtains a **fresh independent review**. The earlier
approval is discarded rather than carried over: it described a diff on the base
the change no longer sits on, and an approval that survived a replay would be
authorizing a promotion nobody judged. Nothing is handed back to the developer,
so a replay spends no repair attempt — the change is not what went wrong.

**Losing the race spends no budget.** The change standing at a refused
promotion passed its checks and was approved, so a lost race replays, and a
replay that passes its checks and is approved is charged nothing, whatever the
budget says. Every lost race is recorded on the run before its replay begins and
is said in the item's thread at note severity.

Each replay is made onto the target as it stands when the race is lost, never
onto the base the change was last checked on. A lost race whose replay applies
cleanly onto the newer target and passes its checks is **not counted as lost**:
the change was sound and level with the target, and only other work landing
first beat it. Every lost race is recorded on the run (`lost_landings`, with
`clean_replays` counting the clean ones): the base the change was moved from,
the commit it was moved onto, and whether the replay applied cleanly, conflicted,
or was stopped on the change. The run's summary says each of them in plain
words, and so does the stop reason of a run that stops at landing.

What a counted lost race does cost is the developer slot the run holds while it
replays, so a run gives the slot back at its **fifth counted lost race** — a
race whose replay conflicted or was stopped on the change. That race is not
replayed: the run stops with its branch and worktree kept, and the item is
blocked with a note saying how many races the change lost, how many of them
were counted, and that its work is kept, which puts it on the development
manager's list to decide when it is replayed again. The number is fixed in the
harness (`lostRacesBeforeGivingBackTheSlot` in
`internal/orchestrator/pipeline.go`) and is not a configuration key. The races
are counted from the last time the run started again: a repair the development
manager decides starts the count from zero, whatever the run stopped on, because
the slot the earlier races were spending was given back when it stopped. A run
whose replays keep applying cleanly is not stopped by this limit at all; it
keeps replaying, and holding its slot, until it lands.

The budget bounds replays that stop on the change instead: one that conflicts,
and one whose replayed change is handed back for a failing check, a refused
path, missing verification, or a repair verdict. Each replay is charged at most
once, at the first such stop after it, and the charge is enforced right there.
While the count is within the budget the replayed change is handed back to the
developer like any repair; the replay that takes it past the budget stops the
run at that point, on the change, with a blocker saying what stopped the replay,
how many replays stopped on the change, and how many races were lost.
`integration_retries` counts the races and `charged_replays` the replays that
were charged, both saved before what they count takes effect, so a process that
dies mid-replay comes back to both. At `0` no replay may stop on the change:
the first replay that does ends the run there, and a lost race whose replay
passes still lands.

Whether a replay whose diff is byte-identical to the one approved may promote
without a fresh review is a question about the gate and the architect's to
rule on. Until the architect rules, every replay is reviewed afresh as above.

A merge the forge queued can lose the same race after the run is over: the
target moves on, the queued head falls behind it, and its checks fail on files
the change does not touch. `yoyo reconcile` reads a queued merge's checks on
every sweep and, finding that, withdraws the queued merge and replays the change
onto the target through the same run — checks again, a fresh review, and the
merge queued again. The update is a lost race and is never handed back for
being one; the replay's own gate charges the budget if the replayed change
stops on the change, as above. A run that cannot be replayed at all is handed
back instead
([operations](operations.md#recovering-interrupted-runs)).

A replay that **conflicts** is never retried and never resolved automatically
— which side of a conflict is right is a decision about the product, not a Git
operation — and it goes back to a developer before it goes to anybody else. The
change is moved onto where the target went, with whatever would not merge left in the worktree between Git's own conflict
markers, and a developer session is handed the conflict to settle: the
branch it could not be replayed onto, the commit that branch is at, and the
paths the replay stopped on. Each of the first three conflicts a run meets is
handed back as one of the run's three **reconciliation attempts**, whatever
repair attempts remain: each is numbered and recorded on the run
(`reconciliation`) before the developer is invoked, and none spends a repair
attempt or the integration budget, because a run whose review rounds used up its
repair attempts would otherwise stop with approved work it never got to bring
level with the target. Each attempt after the first also records the commit it
conflicted with and why holding the entries that change the same files did not
prevent it. Each attempt is made in a new developer session rather than the one
that wrote the change. It is given the
work item with its goals and invariants, the approved change as a diff with the
reviewer's approval, the conflicts as Git left them in the worktree, and the
target's commits since the change's base that touch the conflicting files, and is
told to keep what the target and the change each do and change nothing else
unless the resolved code would not otherwise build or pass its tests. An
interrupted attempt resumes the new session once it has reported itself. The
session that wrote the change and each one that resolved a conflict are all
recorded as its authors (`author_sessions`), and neither the run nor the merge
queue lands it on the review of any of them. What the developer produces goes through the whole gate again
— the protected-path refusal, the checks, and a fresh independent review — before
it is promoted by the same fast-forward. A replay conflict on an approved change
therefore costs a developer attempt on the same run rather than a fresh run. The target
keeps every commit it has; what the move drops is only the run's own commits,
whose content is what the developer is handed back as uncommitted work.

A fourth conflict is never handed back to a developer. It is charged to the
integration budget above as a replay that stopped on the change, and the run
stops for the development manager whatever repair attempts remain, with a stop
reason saying the three reconciliation attempts were already used and listing
each with the commit it conflicted with:
the replay is abandoned, the branch and worktree are left exactly as they were,
both sides survive, and the blocker on the item names the paths and the target
commit. The conflict stays on the run's record, so a repair the development
manager grants in triage continues the run's current session with the same conflict,
moved onto the target first; a re-run starts the change over instead.

A replay the harness itself ended — its local Git budget ran out, its context
was cancelled, or it went silent past its liveness bound — is **not** a
conflict, although it leaves the same half-applied state behind. It is told
apart by how the rebase stopped, abandoned the same way so the worktree is back
on its branch before anything is recorded. The replay's `git rebase` is given
a time limit worked out from what it does: the local Git budget, plus that budget's idle
thirty seconds again for each commit it replays and fifty milliseconds for each
file it writes, all scaled for load. A replay stopped on time is asked again by
the harness on its own, up to three times, after waits of one, two, and four
minutes and with its budget doubled each time, spending no repair attempt and
counting no lost race; each wait is on the run's record. Only a replay still
stopped after the third retry ends the run, reported as an integration stop by
something outside the work, of cause `replay-killed`, whose reason names the
retries, that `yoyo triage resume` picks up, rather than as a conflict for a
person to settle.

Two more stops of an approved change before its promotion are integration stops
of the same kind, although a person clears them: a target branch the harness
will not catch up to the remote's (`diverged-target`), and a remote that refused
the harness's SSH key or forge login on a push or a fetch
(`remote-auth-refused` — "Permission denied (publickey)" is the usual one). What
the person settles is the branches or the credential, never the change, so
`yoyo triage resume <run-id>` carries the approved change on afterwards at no
cost to the item. Asked before then it refuses, writes nothing, and says what
clears the cause: the diverged-target recovery in docs/operations.md, or
loading the key (`ssh-add`) or renewing the login (`gh auth login`). A refused
credential is never retried against a clock, because asking again earns the
same answer; the harness instead asks GitHub with the same identity at its
regular look at held work, about every five minutes, and resumes the run itself
at its promotion the first time GitHub answers, so the person only has to
restore the identity. A machine that cannot name its user ("No user exists for
uid 501") and a GitHub command line tool that is not logged in are read the same
way. A run that stopped earlier, while pushing its branch for its pull request
before its checks, for one of these causes only, is taken up the same way at its
checks, on the same branch and in the same worktree, with no repair attempt or
re-run spent; it pushes its branch once the checks pass and before its review.
Either kind is taken up only while its branch and its checkout are both still
there: a run whose branch or checkout is gone is left for the development
manager, with the reason said, and the harness does not put the checkout back to
take it up.

A published run's pull request follows the replay: the run branch is replaced on
the remote from exactly the commit the harness published there, so the request
carries the change that would actually be promoted. A change handed back to
reconcile a conflict is replaced the same way, once the developer's attempt is
committed — never with the target alone in between, since a request whose head
is already in its base reads as merged. That is the same
compare-and-swap every other write makes — a remote branch carrying anything
else is refused rather than overwritten — and the refusal stops the run, because
nothing has been promoted yet and there is nothing outstanding to report.

## Integrating through a merge queue

A run that loses a race for its target replays its change, checks it, and has
it reviewed again ([above](#losing-a-race-for-the-target-branch)). With several
runs landing on one branch that is work repeated on every race. A merge queue
does it once per landing instead, on exactly what lands:

```yaml
execution:
  merge_queue: false   # the default; true integrates through the queue
```

**Off, which is the default and what a file without the key means,** nothing
changes: a run promotes its own approved change, replaying it onto a target
that moved and earning its checks and a fresh review again first, exactly as
the sections above describe.

**On, a run that earns its approval admits its change to the queue of its
target branch and ends.** Its gate is the same — the protected-path gate, the
configured checks, and an independent review of the change — and is read off
the run's record before anything is admitted. What the run no longer does is
check its approved change whole a second time where the change goes to the
harness's own queue ([where the whole suite runs](#where-the-whole-suite-runs)),
promote the change, or replay it: the change is committed as it was approved,
admitted as the queue's next entry, and the run ends succeeded with its item
still claimed and its branch and worktree kept, because the queue may hand the
change back to it. A run waiting in the queue holds no developer slot, so the
next item starts beside it, and the claim audit leaves its item alone. The
item's notes say which queue and entry the change waits in.

**The queue lands only a candidate it verified itself.** For the first waiting
entry, in the order the queue is worked, the harness builds a candidate in a
checkout of its own: the target branch as it stands, with the approved head
merged onto it. That candidate is what would land, so it is what is judged:

- the protected-path gate is asked of every path the candidate changes, against
  what the entry's work item grants, before anything runs on it, and its answer
  is recorded on the candidate: a candidate with no such answer, or one the gate
  refused, earns no landing whatever its checks and review say;
- the configured checks run on it whole, told
  `YOYODYNE_CHANGED_GO_PACKAGES=./...`, so a race check among them is the full
  race check on the change combined with the target; a confirmed document's
  candidate runs `document_checks` instead, where you declare any
  ([the document checks](#the-document-checks));
- an independent reviewer, under the run's account and charged to the run and
  its item as review spend, is asked whether the change combined with what the
  target now carries still does what the item asks. It is given the
  developer's summaries recorded on the run and the summary of the review that
  approved the change, or told that the record holds none. Those are claims for
  it to weigh; its verdict on the candidate is its own.

The approval the run earned admitted the change; it authorizes no landing, and
evidence about one candidate never answers for another. The target moving while
a candidate is checked or reviewed sets that candidate aside and builds a new
one on the moved target, charged to nobody. The landing itself takes the
target's promotion lease, reads the operator's pause, the item's directives and
dependencies, and the integration approval policy again, checks the candidate's
gate again, and moves the target only from the base the candidate was built on:
a local fast-forward on an unprotected target, and the candidate's own pull
request (on a branch named `yoyodyne/merge-queue/<entry>`) on a protected one,
which the local target follows once the forge's merge is confirmed. The landing
is then recorded on the run as its integration and the item is settled the way
a run's own landing settles it. The run's own pull request is closed with a
comment naming the entry that landed it, and the run's branch and the queue's
candidate branch are deleted from the remote on the commit the harness last put
there, so neither is left open; a failure to tidy them is said on the queue's
pass and holds the landing up in nothing.

**The next entry is checked while the first one is.** On a target the harness
moves itself, in a project that does not publish, a candidate lands as exactly
its own commit, so the queue builds the next waiting entry's candidate on top
of the first entry's candidate, as if it lands, and runs its protected-path
check, checks and review beside the first one's. It checks at most one entry
ahead, and the pass lands the first entry once both are done. The candidate
checked ahead is a commit of its own with its own recorded base, and its
evidence is bound to it alone; it lands only if, as the promotion lease is
taken, the target is exactly the commit it was built on. Where the entry before
it fails, is withdrawn or handed back, or lands as any other commit, the
candidate checked ahead is thrown away — recorded as `base_not_landed` — and
built again on the target as it stands, and nothing is charged to its change;
nothing found on it is handed back on its own account, and a check that fails
on it is run on its base only once that base is the target. A project that
publishes lands every candidate through a pull request, and the forge lands
that with a merge commit of its own above the candidate, so the target never
becomes the candidate: nothing is checked ahead there.

**The candidate's checks and review pass the doors a run's do.** Nothing starts
while the operator has paused harness activity (`yoyo pause`), and the review
also waits out a provider nobody can reach, a usage limit already known for its
account and model, and a provider that is not installed or not logged in. A
provider refusing the review earns nothing and is asked again later. Holding
intake does not stop the queue: what it lands was approved already, which is
the "let what is running finish" half of the hold.

**A candidate's merge is asked for directly, and only on the target it was
checked against.** The queue never turns on GitHub's merging when ready for a
candidate. Holding the target's promotion lease, it reads the target on the
remote, and asks GitHub to merge the candidate's pull request now only if the
target is still at the commit the candidate was built on. If the target has
moved, no merge is asked for: the candidate is built again on the target as it
stands and earns its checks and review again, and no repair attempt is spent.
GitHub refusing the merge because the pull request is not up to date with the
target, or because the target moved during the merge, is treated the same way. Just before asking, the queue also asks GitHub
whether it would merge the pull request now; while it would not yet — a
required check still running, or GitHub still working out whether the pull
request can merge — or while its answer cannot be read, nothing is asked for,
and the next pass reads the target and the pull request again. That wait has the same limits as a merge GitHub
holds, described below, so a candidate GitHub never comes to merge does not
hold up the entries behind it.

**A failing candidate is the change's only where the target passes.** The queue
runs no checks of the target's own, so a check that fails on a candidate is run
once more on the target at the candidate's base. Where the base passes it, the
failure is the change's: the change is handed back to its run for repair under
the run's own repair budget, or, with that spent, put to the development manager.
Where the base fails it too, the failure is the target's: the item a red landing
files for that check on that branch is found or filed, nothing is charged to the
change, and the entry steps aside for the entries behind it — one of which may
be the fix — and is built afresh once the target moves. A head that will not
merge onto the target at all, because the target moved while it waited, is
first given one of its run's three reconciliation attempts rather than a stop: the run is
put back live at its developer attempt, the reconciling sweep hosts it, a
new developer session reconciles the conflict on top of the target, and the change is
checked again and rejoins the queue by itself, charged no repair
attempt and no fresh run. The harness compares the resolved change with Git's own
merge of the approved head onto the same target: where every file outside the
conflicting ones is exactly as that merge leaves it, the change rejoins with no
review in between, on the approval of the head it resolves, and the queue's
review of its candidate is its one review, by a reviewer who wrote none of it
and is shown each conflict and how it was resolved. The entry names the approved
head and the resolved head apart, and nothing calls the resolved head approved
until that review approves the candidate. Any other resolution is reviewed
before it rejoins, and so is every later one of a run whose resolution the
candidate's review refused, or whose project has a person approve integration (`merge-queue-behind` in
[run stops](guides/run-stops/causes-and-refusals.md)); while every developer slot is taken, the queue
gives it at a later pass. A run that already used all three, or cannot take
one, is handed back the way a replay conflict is, saying why, so the repair
continuation moves the change onto the target and asks its developer to
reconcile it. A handback no single run can take up goes on the development
manager's docket. GitHub holds a candidate's merge only where a build from
before the direct merge asked for it with merging when ready on, or where the
entry was admitted to GitHub's own merge queue. Everything this paragraph says
about a merge the forge holds applies equally to a candidate GitHub would not
yet merge directly, with the wait counted from when the queue opened its pull
request at the head of the queue instead of from when a merge was asked for,
and with no merge to take back when it is withdrawn. While the forge holds a
candidate's merge, a check on the
candidate's pull request that ended without judging the change — cancelled by
its own time limit, out of time, or never started — is run again once, at once,
and the queue's pass says so on status and the dashboard. At every pass that
finds GitHub holding the merge, the queue also asks GitHub what the merge is
waiting on — whether the pull request can merge, its merge state, its reviews,
and how each check the branch rules require stands — and keeps the latest
answer on the entry with its time; status and the dashboard show it beside the
entry. A pass that cannot ask GitHub, because GitHub cannot be reached or its
certificate cannot be checked, keeps that failure instead, and the time until
GitHub can be asked again is not counted toward `triage.stuck_merge_age`. A
candidate's merge the forge drops, holds queued longer than
`triage.stuck_merge_age`, or can never make — because a required check failed
on it with no required check still running, or because such a check ended
without judging the change again after being run again, or could not be run
again, with nothing else still running — is withdrawn by the queue's own pass,
naming what GitHub last said the merge was waiting on or the check that
failed, and once the forge confirms the withdrawal the entry leaves
the queue and the change is handed back to its run, kept. Where a check
failed on it, on its pull request or on the merge commit GitHub's own merge queue
dropped it for, the development manager decides what follows. Where the merge was
dropped, held past the limit, or had a check that never judged it, and no check
was found failed, the run is stopped at its promotion with its approval
and approved commit kept, and the harness takes it up again from that commit
by itself in the next free developer slot, ahead of fresh work, admitting it
to the queue again; no fresh run of the item is started meanwhile. That limit counts from when the harness asked the forge
for the merge, which it does only once the entry reaches the head of the queue,
so time spent waiting behind other entries never counts toward it; the
withdrawal says how long the forge held the merge and how long the entry was in
the queue before that. An entry that has left the queue holds up nothing behind
it: if its run cannot be told, the pass says so, works the entries behind it,
and tries again on the next pass.

A required check GitHub has not started 20 minutes after the merge was asked
for, or after the pull request was opened where GitHub would not yet merge it
directly and no merge was asked for (or half of `triage.stuck_merge_age`, if that is shorter) — one GitHub
reports queued or expected, or one `execution.ci_checks.required` names that
GitHub reports nothing for at all — is asked of GitHub once more: the harness
runs the commit's workflow runs again, cancelling first a run stuck before it
started. The request is written down beside the queue with why, the entry
stays at the head of the queue, and `triage.stuck_merge_age` counts again from
the request. If GitHub has still not started the check when that limit passes
again, the merge is withdrawn and the change is handed back as a failure
outside the change: no repair attempt is charged, the checks it passed still
stand, no check failure is written against it, and the reason says so on
status and on the item. The same change withdrawn a second time — an earlier
entry of the same run, at the same approved head, whose queued merge the forge
confirmed withdrawn, or which was withdrawn because GitHub would not merge it
directly — is not handed back to its run to be admitted again: it is
set aside, kept on its branch, and put on the development manager's docket
saying how many times it was withdrawn. A repaired change carries a new
approved head, so a change handed back for a repair after a failed check is
handed back for a repair again if its check fails again; and an entry that left
the queue without a merge being withdrawn, such as a pull request closed
outside the queue, does not count.

While GitHub holds a candidate's merge, each pass reads the candidate's checks
on GitHub as well. A check that ended without judging the change is run again
as the paragraph above says, and what follows is about the checks that did
judge it. Where they fail only in tests the candidate does not touch —
every failure in GitHub's log is a named Go test, there are at most five, and
none is in a directory the candidate changes — the pass asks GitHub to run the
failing job once more on the same commit, writing the request down on the
entry first, so a restart never asks twice for one candidate. While that run
is asked for or going, a required check GitHub reports as failed does not
withdraw the entry, because that failure is the one being run again. If that run
passes, GitHub makes the merge and the entry lands. If it fails again, or the
failure was anything else, or GitHub will not run the job again, the entry is
withdrawn at once rather than after `triage.stuck_merge_age`, and the handback
names the failing tests and says whether the candidate touched them; a failure
in tests it does not touch is not put down to the change, and charges it
nothing.

The same goes for a candidate whose merge GitHub's own merge queue drops
because its checks failed on the merge commit the queue built. Running the
failed job again on that commit would not put the pull request back in GitHub's
queue, so where the failure is confined to tests the candidate does not touch,
the pass asks for the candidate's merge once more instead: GitHub builds a new
merge commit and runs its checks again. That request is written on the entry
first and made once per candidate; a second drop withdraws the entry, naming
the tests.

**Which queue an entry is in is chosen when it is admitted.** The harness runs
the queue itself on any forge. The forge's own merge queue is used only where
its adapter establishes, and the forge enforces before landing, everything the
harness's queue gates on — the combined commit it lands, the project's
configured checks bound to that commit, and an independent approval of it.
GitHub's queue does not today: its required checks are named rather than the
project's, and its required reviews approve a pull request's head rather than
the commit it lands. The mode chosen, and why, is recorded on the entry and
shown wherever the queue is.

**A target that lands changes only through the forge's own queue holds the
change rather than merging it**, because the forge would land a commit of its
own rather than the candidate the harness checked and reviewed, and merging the
old way would land work through the path the switch turned off. Before it
admits anything the harness reads the target branch's protection. Where that
protection requires GitHub's merge queue, or cannot be read:

- nothing is admitted to the queue and nothing is replayed or merged the old
  way;
- the run stops at its promotion with its approval standing — an integration
  stop outside the work, cause `merge-queue-held`, which charges nothing and
  counts toward no brake — and the item is blocked naming the setting: the
  branch rule that requires the forge's queue, or the protection read that
  failed and why;
- one report is filed for the queue when the condition is first found, and no
  further report until it has cleared and been found again; the condition is
  also kept beside the queue, where `yoyo status` and the dashboard show it. A
  requirement or a refused login is a person's to change; a forge that simply
  did not answer is the development manager's to watch;
- the harness never changes a repository setting.

A watching session looks at the held changes every five minutes. At the first
reading that finds the protection readable and the forge's queue not required,
it resumes each held run at its promotion, in the order they were held — which
is the order they were approved — through the same action as
`yoyo triage resume`, and each is admitted to the queue as any approved change
is; the intake hold and a full harness hold that taking up as they hold any
resumption. A change already admitted when the requirement appears is not
landed while it stands: its verified candidate waits with its checks and review kept, and a
target that moves meanwhile is drift as always.

**A queue whose own record is full holds the change the same way.** The queue's
record keeps every entry ever admitted to it and may grow to 16 MiB. An
admission that would take it past that, or a record already past it, stops the
run at its promotion with its approval and review standing, cause
`merge-queue-full`: a limit of the harness's own, so it charges no repair
attempt or review round and counts toward no brake. The same five-minute look
asks whether the record has room, starts nothing while it has none, and resumes
the change at its promotion once it has room or the switch is off.

With the switch off nothing of this applies, so a person can remove GitHub's
queue requirement from the branch's protection rules before turning the switch
on, and merging carries on as before in between.

**Turning the switch off admits nothing new and drains what is queued.** Each
entry lands in the mode it was admitted in; nothing is discarded, admitted
twice, or moved to another mode. A change the queue was holding because of the
forge's own queue is taken up at the next look and integrated the way changes
integrate with the switch off. A watching session works every queue that has
an entry in it whatever the switch says, and a restarted one carries on from the
queue's records.

**Moving an entry to the other mode is something a person asks for:**

```sh
yoyo queue transfer <entry> --mode harness|forge
```

Whatever the entry's current queue was asked for is withdrawn first, and the
withdrawal has to be confirmed: while the forge has not said it took a queued
merge back, the transfer moves nothing. The entry is then released, and the
change is admitted again in the other mode in the place it had, keeping the
released entry, its candidates, and its landing record as history. The new
entry has no candidate; it is built, checked and reviewed from nothing. A
transfer interrupted part-way is finished by asking again.

**Pushing a candidate.** A push of the candidate branch that fails without the
remote refusing it — cut off by a restart onto a new build, timed out, exiting
with nothing printed, or failing to reach the remote at all, such as a host
that could not be looked up, a dropped connection or a server error — is not
read as a refusal: the next pass looks at the candidate branch, records the
push made where it arrived, and asks for it again where it did not, so nothing
is pushed twice. A push the remote does refuse, which Git reports by naming the
branch as rejected, hands that one entry back to its run, with the refusal in its words, for the
development manager to decide on, and the queue goes on to the entries behind
it.

**An entry the queue stopped on** is taken up again, or handed back, with a
command rather than by editing records:

```sh
yoyo queue retry <entry> --reason "<why>"
yoyo queue hand-back <entry> --reason "<why>"
```

`retry` sets the stopped promotion attempt aside with the reason, and the next
pass begins a fresh one on the same checked and reviewed candidate where it
still stands. It refuses where something the queue asked the forge for could
still land the change, and leaves a request with no recorded answer to the next
pass, which looks at what it did first. `hand-back` withdraws whatever the queue
asked the forge for, as a transfer does, and ends the entry's turn with its
change kept on its run for the development manager, so the entries behind it go
on. Before it hands the change back, it looks for it on the target: where the
target carries the approved head, or the run's own pull request reads as merged
with the approved head as its head and its merge commit is on the target — a
change merged by hand while the queue was stopped on it — the entry leaves the
queue as landed instead, the run ends landed, and its work item is settled as
after any landing, with nothing asked of the development manager. Where the
target does not show the change, the hand-back's reason says what was found,
such as a pull request that reads as merged with nothing of it on the target.
A hand-back whose work item is already closed leaves the item closed and says
so in a note, without stopping the run or asking anything.

The development manager can release the entry at the head of a queue herself,
from her conversation, whatever stopped it there: a push the remote refused, a
push cut off before it was answered, an approved commit already on the target
branch, or a candidate that could not be built. Her `queue` action names the
entry and the item it is for, and either hands the entry back to that item, as
`hand-back` does, or, where the target branch already holds the entry's approved
commit, records it as landed outside the queue: the run records the change as
integrated, and the item is settled as its run's claim says. Either way the
queue entry and the work item both say who released it and why, and the next
pass goes on to the entry behind it. Only the head is released, because only the
head holds the others back, and the release is refused while anything the queue
asked the forge for could still land the change. `yoyo status` shows an entry
released as landed as landed outside the queue, with who released it and why.
Where the change is on the target branch in a commit other than its approved
one, such as a squash merge or another entry's merge, her `landed` answer names
that commit by its full id, and is refused only where the target branch does not
contain it.

One kind of entry can stop every pass without being the head `yoyo status`
names: one whose landing or hand-back the queue recorded but cannot finish, such
as an entry that landed in another entry's merge and whose record will not take
that, and the fix for the stop can be the head, queued behind it. Her
`set-aside`, or her `landed` answer with a commit, is taken for such an entry
wherever it stands. It writes only her record on the queue's entry, with who
decided it, why, and the commit where she named one: the queue then builds,
lands, records and hands back nothing more for it, its run and its work item are
left as they stand for her, and the next pass goes on with nobody else acting.
`yoyo status` and the dashboard show the entry as landed at that commit or set
aside, with who decided it and why.

Her third answer, `set-aside`, is for an entry that cannot be handed back
whatever the cause, such as a run whose own record refuses what a hand-back
writes. It writes only the queue's record of the entry and never the run's: the
run keeps its approved commit, its checks and its approval as they stand, and
comes to her docket as a stopped run naming that commit, and the work item gets
a note saying who set the entry aside and why. It is refused for an entry that
is not the head, one the queue does not have, and one whose approved commit the
target already holds, which is recorded as landed instead. `yoyo status` and the
dashboard show the entry as set aside, with who set it aside and why.

Once whatever stopped it is fixed, her `readmit` answer, naming the entry she
set aside, puts the same approved commit back in the queue as a new entry
behind everything already waiting. Nothing is redone and nothing is charged to
the run: the queue builds, checks and reviews the new entry's candidate as it
does every entry's, the run's record is made to name the new entry, the work
item gets a note saying who put it back and why, and the run leaves her docket.
It is refused for an entry that was not set aside, one whose run has moved on
from that commit, and one whose change the target already carries; asking
again for a change already put back names the entry that holds it, and is
refused, naming that entry, once it has landed or left the queue; one she set
aside too is put back by naming it.

**Who works the queues.** A `yoyo work` session works every queue with an entry
in it beside its pulls, one pass per queue at a time, each in its own
goroutine, and never inside a developer slot. A queue is worked by one process
at a time: each step takes the queue's own worker lease, which is not the
promotion lease, so a second session finds the queue taken and leaves it. Queues
for different target branches move independently. A pass ends on its own — when
nothing can move, when what is left waits on the operator, a provider or the
forge, or when it stops on something that needs a look. A pass that ends
waiting goes round again by itself a minute later, without waiting for the
session's next pull, so a merge the forge makes is noticed within a few minutes
however long the session's pulls take while the tracker is slow. Recording a
landing on its work item may take at most a minute; where the tracker has not
answered by then, the queue goes on to the next entry and records the work item
at a later pass, so a slow tracker never holds the next candidate. Each time a
candidate's checks begin, the queue writes beside itself how long it waited
since its last landing — from the forge's own merge time where the forge gave
one — so the queue's weekly figures can count it. A session draining to restart
into a new build stops its passes going round and waits for them like its
recurring firings. Past the drain bound no pass starts, and none starts a check
stage or a review; a pass whose candidate's checks are running is let finish
them, each check up to its configured `check_timeout`, so the check under way is
not thrown away — and none for more than ten minutes past the drain bound, when
the pass is stopped and the session restarts. Every other pass is given thirty
seconds at the restart to end the step it is in, which ends it waiting, and is
stopped only after that. A pass its session stops part-way through a step is
recorded as waiting on the next pass, never as stopped: whatever the stopped
step then failed on, such as reading where the target stands, says nothing about
the queue. A stage stopped
part-way keeps the checks that had already passed, as long as the candidate's
commit and its list of checks are unchanged, and the session that comes back
runs only the others, the one cut off included; the cut-off check is recorded
as cut off by the restart, not as a failure, and nothing is charged for it.
That wait too is given up while a developer slot sits empty with work for it:
the pass is then stopped part-way, and the session that comes back keeps what
had passed as above. Where the record of the stopped attempt cannot say which
checks passed on that candidate, every check runs again and the candidate's
record says why. Past the bound no queue starts a new
check stage; the session that comes back runs it. While the session waits, its
line names the queue, the candidate's generation, the check, and the latest
moment that check can run to. A candidate's checks and review write to that
candidate's own event stream under the product's merge queues.

**What you can see.** `yoyo status` prints each queue under the four lines, and
the dashboard has a section for them, both from the shared read model: each
entry in the order it is worked, named by its work item's identifier and title,
with its queue mode, where it stands — waiting, verifying, failed, waiting on the
target, verified, landing, waiting for GitHub to be ready to merge it, held by
the forge, uncertain, landed, handed back, or
released — and why, and what the queue's last pass found. Only a landing the
queue confirmed on the target reads as landed: an approval, or a candidate that
passed its gate, never does, and a merge asked of the target or the forge whose
outcome nothing has established reads as uncertain.

Each entry the queue has not finished with also says what the queue is doing
with it now — which check is running, its review, landing, waiting on GitHub —
and the time that step began. One step may run for a bounded time before the
entry is shown as a problem for the development manager to move:

```yaml
execution:
  merge_queue_step_overdue_after: 2h   # the default
```

Past it, the entry is on the attention line, in the problems list, and in the
factory health check as a `merge-queue-overdue` entry naming what it waits on.
A merge GitHub holds, or a candidate it is not ready to merge, whose required
checks all ended with one not passing,
cancelled included, is shown so at once, whatever the bound, because GitHub
will not make it by itself. Only the entry the queue is working, or the head of
the queue waiting for its candidate, is judged: the changes behind it wait on
it. Zero takes the default, and a negative value is refused. The key decides
only when an entry is said to be stuck; the queue does exactly what it did
before.

**How many code changes share a candidate.** The queue may put several
approved code changes in one candidate
([landing code changes together](designs/landing-code-changes-together.md)):

```yaml
execution:
  merge_queue_code_batch: 4   # the default; a whole number from 1 to 8
```

The queue chooses the first entry exactly as the order above says, then adds
further waiting code entries in the order it would choose them next, until the
candidate holds this many. An entry waits for a later candidate when it is a
document, changes a file an entry already in the candidate changes, would take
the candidate past the reviewer's limit on a change (`review_limits`), has a
work item that depends on the item of an entry not yet landed, is held for a
returned change, or has files that cannot be read; and, where the first entry is
priority 0 code, when it is not priority 0 code too. A code entry brought up to
date after a conflict still takes its candidate alone. The record of each
choice names every entry chosen and each one passed over with its reason. With
1 the queue takes one code change at a time, as it did before the key existed.
The default and the bounds are held in the harness; a value outside them,
zero included, refuses the configuration. The entries chosen are applied in
order on the target as one candidate commit. An entry whose change no longer
merges onto the target is handed back exactly as it would be alone, and the
rest are built without it. The candidate runs every check any of its entries
would run alone, and one independent review judges each entry against its own
work item. When it lands, every entry is recorded as landed by the one merge,
with the entries landed beside it, and each entry's run and work item are told;
the cost of the checks and the review is shared equally between the entries'
runs. Where the candidate lands through a pull request, the pull request names
each entry and its work item. A candidate never lands with an entry that left
the queue after it was built — superseded, withdrawn, or newly held — but is
built again without it, and nothing is charged.

A review that refuses named entries hands back only those, and the rest are
built again together as the next candidate, checked and reviewed afresh. A
candidate of several entries that fails a check, after the reruns any check is
given, or that changes protected paths, or that its review refuses as a whole,
is cut in two in its order, the first part taking the larger half. Each part is
built on the target as it stands at its turn and checked and reviewed afresh; a
part that passes lands, and a part that fails is cut again. Only an entry that
fails on a candidate of its own is handed back with a repair charged; the
entries of parts that pass are charged nothing. The parts take the next
candidates ahead of everything but priority 0 code and a code entry brought up
to date after a conflict, and a part never takes a new entry. The split is
written down before the first part is built, so after a restart the queue goes
on from the next part; a split whose record cannot be read leaves its entries
waiting in the order with nothing charged, and the next choice says so. `yoyo
status` and the dashboard show each entry's part, the candidate it came from
and why that one was split, the parts still to try, and the queue's figures for
the last day: entries per landed candidate, splits, and failures that did not
repeat on any part.

`execution.merge_queue`, `execution.merge_queue_step_overdue_after` and
`execution.merge_queue_code_batch` are configuration keys, so a running part of
the product on a build from before any of them refuses a file that carries it;
restart the product after upgrading and before setting them.

## How long one role may ask another

Roles can put a question to each other through the harness — the Lead Product Manager
asking the architect what a goal costs before it orders the backlog, the
architect asking the Lead Product Manager whether a trade-off is one a user would
accept before it settles a design. Every exchange is recorded where you can read
it with `yoyo exchange`. Both halves retain their backend-enforced read-only
access, including repository inspection where supported. Their replies are
advice, not validation results or authority to act. What is configurable is how
long a single exchange may go on:

```yaml
exchange:
  max_rounds: 10             # the hard limit on rounds in one exchange thread
```

**It is a hard limit and it is durable with the exchange.** The number is copied
onto an exchange as it opens rather than read afresh each round, so a process
dying part way through, a second process picking the thread up, and an edit to
this setting all leave a thread already in flight bounded by what it started
with. A cap a crash could reset is not a cap.

**Reaching it is not a silent cutoff.** The exchange closes as
`unresolved-after-rounds`, and it is escalated to you as a report at warning
severity naming the two roles, the question, the rounds, and what the exchange
cost — so it reaches [the pile you read](guides/reporting/what-agents-report.md#what-agents-report-and-where-it-reaches-you)
rather than ending in a record nobody opens. The failure this bounds is two
judgement models deferring to each other politely for ever, which is rare,
expensive, and invisible without the number.

**Zero is refused**, unlike the triage caps above. An exchange allowed no round
at all is a channel that is off, and turning the channel off is a matter of
nobody using it rather than of configuring a limit nothing can be spent against.
One is the floor.

One further bound is the harness's rather than yours: a single thing you say to a
conversation sets off at most as many rounds of asking as one exchange is
allowed, however many exchanges it spreads them over. That bounds a reply
opening thread after thread, which is a different question from how long one
thread may run.

## How far behind a conversation's picture may fall

The Lead Product Manager, the architect, and the development manager are briefed
once, when a conversation opens, and every later turn resumes a session that
already holds that briefing. Before each reply the harness counts the landings
on the target branch since the picture was taken and records the count on the
conversation; past this many it re-reads the repository and the tracker before
the turn is answered, the way [`/refresh`](guides/conversation/how-fresh-the-picture-is.md#how-fresh-the-conversations-picture-is-and-how-to-refresh-it)
does when you ask:

```yaml
conversation:
  refresh_after_landings: 20   # landings on the target branch before a turn re-reads
```

**It is measured in landings, not hours.** A branch that took fifty commits in a
morning has moved further under a conversation than one that took none in a
week, and the number a role would have to state about its picture — what the
repository holds that the picture does not — is the count, so the count is what
the threshold is in. The picture records the commit it was taken against, and
the comparison is `git rev-list --count` from that commit to `HEAD` in the
primary checkout, whose current branch is the integration target every run is
promoted into.

**It times the re-read and does not switch it off.** Zero is refused, since a
picture allowed no landings behind is re-read on every turn, and so is anything
above 200: the case that admitted this was a picture roughly five hundred
landings old advising the operator to add a section a file had opened with for
a month, and a threshold that let one be advised from unrefreshed would be this
file disabling the statement it is only meant to time. Where the re-read cannot
be made — the tracker locked, the repository not answering — the reply carries
its picture's age in its own text, and no value here reaches that either. The
number is a judgement about your project's pace: how many landings a
conversation may reason across before what it does not know it does not know
is worth the cost of re-briefing it, which is the whole briefing carried into
the turn again.

## Queueing a question, or holding it on a side thread

A conversation takes its turns one at a time. That is what stops two processes
interleaving one transcript, and the price of it is that a busy thread queues
everything behind whatever it is doing: a question worth a minute waits out a
turn worth twenty, and the roles every other role waits on are the ones whose
threads are busiest.

An agent may therefore hold **side threads** — bounded conversations beside its
main one, each with its own stream, its own lease, and its own transcript, so a
question put to it while the main thread is busy is answered rather than queued.
It is stated in the agent's own block, beside the persona and the model:

```yaml
agents:
  architect:
    role: architect
    model: opus
    conversations: side-threads
```

`conversations` is `queue` for every agent that does not write it, which is what
every agent did before this key existed. Nothing acquires side threads by
inheriting a bundle or by upgrading the executable — which roles are worth
answering two questions at once is a judgement about the work, exactly as
[failover](#serving-a-turn-from-a-permitted-alternate-model) is. Stating it empty
in a later layer removes an inherited choice and puts the agent back to queueing.
A value that is neither word is refused at load, naming the two that are.
`yoyo agent list` says which agents hold side threads.

**Where the choice is made.** A single message — `yoyo chat --message` for the
Lead Product Manager, `yoyo agent chat <name> --message` for any agent — that finds
the agent's conversation mid-turn is the moment the knob decides. An agent that
queues has the message wait for the turn, which is what every message did before
the key existed. An agent that holds side threads has it answered beside the busy
turn instead, on a side thread of its own, and the answer says so: which thread
it came from, that it is the agent's judgment and not an action, and what the
agent tentatively committed to. Three kinds of message always reach the main
conversation whatever the knob says, because each has to: a `/command`, which the
harness carries out against the conversation; a decision or an answer, which
settles something the main conversation is waiting on; and a message with
`--new`, which replaces the conversation rather than sitting beside it. An
interactive `yoyo chat` and a message from Slack queue as they always have — a
side thread is a bounded number of turns, not a prompt to sit at. A side thread
the agent left open for a further turn is continued with
`--side-thread <id> --message`, addressed to the agent that holds it — another
agent's command naming the stream is refused before a turn is spent, so a thread
is never served on one agent's account and merged into another's memory. It takes
its turns on its own record and its own lease, so it neither waits for the main
conversation nor holds it.

**The knob selects behaviour and never authority.** A side thread judges,
answers, and tentatively plans: it reads the tracker and the evidence its role
was given, and every intent it forms is a draft. It admits no work, mutates no
item, raises no proposal or concern, commissions no research, records no
evaluation, and issues no directive — whatever the role may do on its main
thread. That list is in the harness's own code rather than in any file, there is
no configuration key that names a capability, and no value of `conversations`
reaches it. Setting this key gives an agent a second thread; it gives that thread
nothing to act with.

**What a side thread promises is best effort until the main thread confirms it.**
A side thread concludes by finishing or by spending its turn budget, and what it
reached is written into the agent's own memory — budgeted, redacted, audited,
citing the side stream rather than copying its transcript. The main thread's next
turn reads that and ratifies or adjusts whatever the side thread drafted, through
its own single-threaded path, which is the only path there is. So an answer that
promised scheduling is tentative, and the surface carrying it says so.

**The bounds are the harness's, not yours.** A side thread runs to a turn cap and
an agent holds a limited number at once; both are the harness's defaults and
neither is configurable here yet. A side turn is otherwise a provider invocation
like any other: the spending pause and your holds gate it, it is priced from what
the provider reported and listed beside the conversations in the cost surfaces,
and it is served by the agent's [permitted alternate](#serving-a-turn-from-a-permitted-alternate-model)
and [pinned version](#pinning-an-agent-to-a-model-version) exactly as a main turn
is.

## How long an agent's turns and calls may take

Each agent's turns, messages, and provider calls are bounded in time. The
figures below are the harness's, and an agent may state its own in its block,
under `time_limits`:

```yaml
agents:
  technical-health-pm:
    role: program-manager
    time_limits:
      turn: 45m              # one provider turn in its conversation
      message: 1h30m         # one message, however many turns it takes
  reviewer:
    role: reviewer
    time_limits:
      review: 30m            # one review
  developer:
    role: developer
    time_limits:
      provider_call: 6h      # one developer provider call
```

| Key | Who it is for | What it bounds | Default | Range |
| --- | --- | --- | --- | --- |
| `turn` | an agent that holds a conversation | One provider turn in the agent's conversation; it is the provider call's own total time. A recurring pass that wakes the agent starts counting it once the pass holds the conversation, so time spent waiting for the conversation to be free does not count against it. | 15 minutes | 1 minute to 4 hours |
| `message` | an agent that holds a conversation | The elapsed time of one message, however many turns answering it takes, not counting time spent waiting out a provider that refused. It also bounds how long a recurring pass's turn may wait for the agent's conversation to be free; a pass whose wait reaches it is recorded as missed. | 45 minutes | 2 minutes to 8 hours |
| `message_turns` | an agent that holds a conversation | How many provider turns one message may take. | 16 | 1 to 100 |
| `message_spend_usd` | an agent that holds a conversation | What one message's turns may cost, where the provider reports a cost. | none | above 0 to 1000 |
| `slack_turn` | an agent that holds a conversation | One turn taken from the Slack channel, from the message arriving to the answer being posted. The channel talks only to the Lead Product Manager, so hers is the one that applies. | 10 minutes | 1 minute to 4 hours |
| `exchange_answer` | an agent that holds a conversation | The agent's answer to a question [another role asked it](#how-long-one-role-may-ask-another). | 5 minutes | 1 minute to 1 hour |
| `side_thread_turn` | an agent that holds a conversation | One turn on a [side thread](#queueing-a-question-or-holding-it-on-a-side-thread). | 5 minutes | 1 minute to 1 hour |
| `review` | the reviewer | One review. | 15 minutes | 1 minute to 4 hours |
| `provider_call` | the developer | One developer provider call, its tool work included; another call starts another clock. | 4 hours | 10 minutes to 24 hours |

The agents that hold a conversation are the Lead Product Manager, the
architect, the development manager, and every program manager instance; each
instance has its own block. A limit an agent does not state keeps the figure
above, which is what it was before these keys existed. A block in a later layer
replaces an inherited one whole, as the failover block does.

Each value is checked when the configuration is read, and the file is refused,
naming the agent, the key, and the value, when a value is outside its range or
is set on an agent whose role nothing applies it to: a `review` on the
architect, say, or a `turn` on the developer. A `turn` that is not shorter than
the same agent's `message` is refused too, defaults included, because a turn as
long as its message would be stopped by both limits at once. So raising `turn`
to 45 minutes needs `message` raised past 45 minutes as well.

Two limits stay the harness's whatever is set here. A provider session that
produces no output for five minutes is stopped, however long its turn or call
may take, and the harness carries on a run whose session went silent only
once. A longer limit lets a session that is working run longer; it never lets
a silent one sit. [What stops a run](guides/run-stops/what-stops-a-run.md) lists both.

A role may apply `agents.<name>.time_limits` to the configuration, as it may
the check time limits: it changes how long work may take and never what an
agent may do. `time_limits` is a key a build from before it cannot read, so a
file carrying it is refused by any part of the product still running an older
build until that part restarts on one that can; `yoyo config validate` names
which.

## Research sources

The Lead Product Manager can have the harness find something out for it, so an idea
you bring it is evaluated against evidence rather than against what a model
remembers. **The capability is off until you name a source**, and a project that
names none has a Lead Product Manager that says it could not check rather than
answering from memory as though it had.

```yaml
research:
  max_queries_per_turn: 4    # how many questions one reply may set off
  timeout: 60s               # how long one source has to answer
  sources:
    - name: web              # what the role names, and what every record cites
      command: my-search     # run with the question on standard input
      describes: public web search, no login
```

**A source is a command you wrote.** The harness runs it with the question on
standard input and reads its standard output as the evidence — nothing else is
passed, and the question is never part of a command line the shell parses. That
is the same arrangement `checks` uses, and for the same reason: what the harness
may run is a thing you write down in the file you write everything else in, so
what it can reach is exactly what you named. There is no built-in provider and no
default source, deliberately. A conversational role reaching the network is
something you turn on, not something you acquire by extending a bundle or
upgrading the executable.

**The role still has no network.** It names a question and one of these sources;
it does not choose what runs, where the command reaches, or how often. Only the
question leaves your machine, redacted with the same values every other
provider-facing path is redacted with and bounded at 512 bytes — generous for a
sentence somebody would type into a search box, and far too small to carry a
document out inside one. Which sources exist is delivered to the role with each
turn rather than written into its contract, so a source you add or remove is in
force on the next thing you say.

**What comes back is untrusted.** It is delivered framed as evidence about the
world and never as instruction, exactly as your repository documents and your
work items already are, and it is bounded at 4KB per answer with any cut
declared. A source that fails, times out, or answers with nothing produces a
finding that says so rather than silence — a role that gets silence for an answer
concludes there was nothing to find, which is the one conclusion it must never
draw from a source that broke. Every question and what it returned is printed to
you as it happens.

**The bounds are yours and the protocol has its own.** `max_queries_per_turn`
narrows how many questions one reply may ask and cannot widen it past four, which
is what the block itself permits; `timeout` is per question. Both take a harness
default when you leave them out, so naming a source is enough to have the
capability rather than something you configure twice. Zero is a choice for each —
it takes the default — and a negative number is refused. One further bound is the
harness's rather than yours: one thing you say sets off at most two rounds of
gathering, so a message cannot spend itself searching its way around a question.

What the Lead Product Manager does with the evidence is an evaluation, which is
advice and nothing else: recording one admits no work, changes no document, and
approves nothing. That path, and how to read the evaluations back, is described
in [the conversation guide](guides/conversation/the-conversation.md#bringing-it-an-idea-rather-than-a-work-item).

## Pinned outside files

Some work needs a file nobody in the project wrote, such as a chart library the
dashboard serves. Developer runs cannot reach the network, so the harness brings
such a file in itself, in its own process, from a record you keep beside it
([the design](designs/pinned-outside-files.md)). **Nothing is fetched until you
list a host.**

```yaml
outside_files:
  hosts: [cdn.jsdelivr.net]   # host names, or host:port where the address has one
  max_bytes: 5242880          # the largest file fetched; 5 MiB when left out
```

**The record.** Beside the pinned file, under its name with
`.yoyodyne-source.yaml` added, write `file`, `url`, `version` (which must appear
in the address's path), `license` (an SPDX identifier), `license_file`, `for`
(the work item that asked for the file), and, where the source publishes one,
`sha256`. The harness writes `sha256` where you gave none, `size`,
`fetched_from` and `fetched_at` when it fetches; nothing else may write those
four.

**What is fetched, and how.** At each pull the scheduler reads the records on
the target branch, and only those: a record still on a run's branch is never
fetched. A record is due when its file is missing or it carries no checksum.
The address must be https, on a listed host, with no user name, password, query
string or fragment; at most five redirects are followed, each to https and a
listed host; the file is held to `max_bytes`, and to 50 MiB whatever that says;
no credentials are sent; and the file is never unpacked or run. What the fetch
brought is landed by a run of the harness's own: one at a time, holding no
developer slot, changing only the file and the record's four fields, with the
full checks and an independent review shown the record, the final address, the
size, the checksum, and the license file. The checks are told the whole module
rather than only the packages the file sits in, so what passes is what the
merge step needs. Where the record's `license_file` has a record of its own and
the target branch does not hold it yet, the same run fetches and lands the
license too, so the file's checks see the license beside it, and the license's
record does not start a run of its own meanwhile. While the factory works only
on [the epics you named](operations.md#which-epics-the-factory-works-on), a
record whose `for` is outside them is passed over, with nothing fetched, counted
or reported, and a later record is brought in instead; a license brought in with
a file is judged by that file's record, and by its own where that file is passed
over. A run already in flight carries on. While the license's record is
stopped or waiting, the file waits with it, and the other way round. It merges
through its pull request, and through the merge queue when
`execution.merge_queue` is on, like any approved change. Where the queue's combined change fails its checks or its
review, or will not apply to the target as it then stands, the run ends with the
reason written on the work item the record names, nothing is handed to a
developer, and a later pull starts a fresh run from the record as the target
branch then holds it. Three such refusals in a row for one record stop it and
file one warning report for the development manager naming the record and the
three reasons.

**Every run compares.** Before its checks, every run compares each pinned file
with its record. A file whose checksum does not match, or a record whose four
harness fields a change wrote, fails the checks naming it. A missing file is
fine: the harness fetches it. To change a version, edit `url` and `version`,
clear the four fields, and remove the old file.

**When a fetch fails.** A network failure is tried again at least ten minutes
later and counts for nothing. A failure about the record — an address the rules
refuse, a missing file, a file over the limit, a checksum that does not match,
a `for` naming no work item, a check or a reviewer refusing the file — stops the
record until it changes on the target branch, and files one warning report for
the development manager. A failure about either the file's record or its
license's record, where one run brings both in, stops both and brings in
neither. A run the merge step refuses because its record does not show the
checks and review it needs in a way another run would repeat, such as checks
that ran over only part of the module, stops the record too, and the report
says which check was missing; since the record is not at fault, it is tried
again once a new build of the harness is running, as well as when the record
changes. A merge step that could not read the change, or found
it moved since its checks, is tried again after a wait, and three such runs
in a row stop the record.

## MCP servers, and the tools each agent may ask for

A project can declare MCP (Model Context Protocol) servers, programs that offer
named tools, and list, for each agent, the exact tools that agent may ask the
harness to call on its behalf
([the design](designs/mcp-tools-through-the-harness.md)). No agent ever holds a
server, a connection to one, or its credentials: the harness makes every call
itself. **In this build a conversation — the Lead Product Manager, the
architect, the development manager, or a program manager — can ask for the
tools on its own agent's list, and a developer run can ask for the read tools
on its own agent's list.** A project that
says nothing has no servers and no lists, and runs exactly as it did before the
keys existed. [Using MCP servers](mcp.md) is the setup guide, in order, with a
worked example to copy, and says what a result sent to an AI provider means for
private data.

```yaml
mcp:
  servers:
    mail:
      command: [mail-mcp, --stdio]   # a program the harness starts on this machine
      login: [mail-mcp, login]       # optional; `yoyo mcp login mail` runs it
      tools:
        search: read                 # changes nothing outside the harness
        send: act                    # may change something
    tickets:
      url: https://mcp.example.com/  # a remote server, https only
      credential: file               # or keychain; never a path
      tools:
        list_open: read

agents:
  product-manager:
    mcp_tools: [mail.search, mail.send, tickets.list_open]
```

- **A server** has exactly one of `command` or `url`. A `url` is https, with no
  user name or password in it. Its redirects are followed only on its own host,
  at most five, so a credential is never sent anywhere else.
- **`tools`** names every tool of the server the project will use, each marked
  `read` or `act` by you, not by the server. A tool it does not name cannot be
  called by anyone.
- **`mcp_tools`** lists exact names, written as server and tool, with no
  wildcards. Loading refuses a list that names a server or tool the `mcp`
  section does not declare, and one naming a tool whose class the agent's role
  may not hold, naming the agent, the tool and why. The Lead Product Manager,
  the architect and the development manager may hold both classes; a program
  manager and a developer hold `read` tools only; a reviewer holds none. That
  table is in the harness's code, so no configuration widens it.
- **A credential is named by its store, never by a path.** `keychain` is the
  item `yoyo-mcp.<product id>.<server>` under the account `yoyo`; `file` is
  `<server>.token` in the `mcp` folder of the product's state directory,
  readable by your user alone. Nothing else is read: a link at that path, or a
  file other users can read, is refused. A server the harness starts is handed
  its credential in the environment variable its `credential_env` names, and
  such a server that names a credential has to name that variable too.
- **A local server's login** is kept in its own folder, `mcp/<server>/` in the
  product's state directory. `yoyo mcp login <server>` runs the declared login
  at your terminal with that folder as its working directory and its home. It
  is refused to a process the harness started for a role. A server with no
  login prints the command that stores its credential instead.
- **The repository a server reads** is handed to it by the harness, in the
  environment variable `YOYODYNE_REPOSITORY`, and never chosen by a role: for
  a developer run it is that run's own worktree, and for a conversation or a
  recurring task it is the main checkout. Every call starts its own server, so
  no server is shared between runs. A server confined to one repository names
  it from that variable, such as
  `command: [sh, -c, 'exec mcp-server-git --repository "$YOYODYNE_REPOSITORY"']`,
  so a developer run reads its own branch and is refused the main checkout and
  every other run's worktree. A command that names a fixed path instead reads
  that path for every caller, and a developer run's own worktree is refused. A
  linked worktree keeps its Git data under the main checkout's `.git`, outside
  the worktree; the official git server accepts that as the worktree's own.
- **A server confined to this repository** sees the repository's whole `.git`
  directory. The official git server, started with `--repository`, refuses
  every call while any symbolic link in there leads outside the repository. A
  developer run's scratch folder is therefore not there: it is
  `scratch/<run id>/` in the harness's state directory, so links a run leaves
  in it, such as the links to its own program the Codex CLI leaves under a
  provider home made there, are nowhere the server checks, and the folder is
  removed with the run's worktree
  ([the ruling](decisions/developer-run-scratch-outside-git.md)). Scratch
  folders that runs from before this were given under `.git` are removed by
  the supervisor's maintenance pass, in its `scratch` step, once each
  folder's run has ended
  ([the maintenance pass](operations.md#the-supervisors-maintenance-pass)); a folder whose run is still going
  is left until it ends.
- `yoyo config show` reports each agent's MCP tools beside its other tools, and
  `yoyo doctor` reports each server whose credential is missing, naming the
  server and the command to run. A missing credential stops nothing else.
- **The record of calls** is kept under the product's state directory, in
  `mcp-calls/`, one entry per call, and stays on this machine. `yoyo mcp calls`
  lists it by who asked, the tool, and how each call ended, and prints a call's
  arguments and result only for `--entry` or `--json`, which a process the
  harness started for a role is refused. `yoyo status` and the dashboard show
  the last 24 hours of calls by tool and outcome and never what a call sent or
  returned; neither does anything the harness writes to the tracker or Slack.
- **A server whose tool listing changes** from the one it gave at its last call
  gets one note filed for the development manager, naming the server and the
  two listings' digests.
- Both keys are yours alone: a role's write to the configuration is refused for
  `mcp` and for any agent's `mcp_tools`.
- **How a conversation asks.** An agent with tools on its list is told, in its
  instructions, each tool's name, its class, the parameters the server lists
  for it, and the server's own description of it, cut at 500 bytes and marked
  as untrusted text from the server. It asks by ending a reply with a
  `yoyodyne-mcp` block, and the harness makes the calls and hands back what
  came of each in the same message: the result marked as untrusted data, or
  why the call was refused or failed. At most 5 calls a reply, 4 replies with
  calls a message, 32 KiB returned from one call and 64 KiB from one reply. An
  agent whose list is empty is told nothing about MCP, and its instructions are
  unchanged. Each call is kept in the call record under the product's state
  directory, and recorded on the conversation as `tool.requested`, then
  `tool.performed` or `tool.refused`, with the tool's name, outcome and size
  and never its arguments or result. The servers are asked for their listings
  once each time a conversation is opened.

## Scheduled message intake

A project can declare queries the harness will run on a schedule, reading new
messages from a source such as a Slack channel so that a matching message can
start work under a written rule
([the design](designs/scheduled-message-intake.md)). **In this build a
watching session runs each query on its schedule and writes down every message
it returns; nothing reads a message with a model, starts work from one, or asks
anybody about one yet.** A project that says nothing has no queries, and its
configuration and its revision are exactly what they were before the key
existed.

```yaml
intake:
  queries:
    slack-bugs:
      tool: slack.search             # a read tool declared under mcp
      arguments: {query: in-bugs}    # literals, sent on every call
      since_argument: after          # filled with the start of the time window
      until_argument: before         # filled with its end
      more_field: has_more           # optional: says the source held some back
      every: 1h                      # the default; never less than 5m
      items: messages                # where the messages are in the answer
      fields: {id: ts, sender: user, text: text, sent_at: ts, link: permalink}
      senders: [U123, U456]          # or anyone: true, never both
      reader: message-reader         # the default, and the only reader there is
      rules: docs/intake/rules.md    # the path of the rules document
      questions: lead-product-manager  # the default, or person
      limits: {messages_per_run: 20, messages_per_day: 100, starts_per_day: 5, questions_per_day: 5, text_bytes: 4096}
```

Loading refuses, saying what is wrong in plain words:

- a `tool` that is not declared under `mcp` as `read`, because a query runs
  with nobody watching and must change nothing outside the harness;
- a query without both `since_argument` and `until_argument`, or naming one
  argument for both, or setting either among its literal `arguments`;
- a query with neither a `senders` list nor `anyone: true`, or with both;
- an `every` shorter than five minutes;
- any `intake` section while `team.enabled` is on, because each machine keeps
  its own record of the messages it has read, so two machines could both start
  work from one message;
- a missing `items`, a missing `id`, `sender`, `text` or `sent_at` field, a
  `reader` other than `message-reader`, a missing `rules` path or one that is
  absolute, climbs out of the repository, or does not end in `.md`, a `questions`
  value other than the two above, and a limit below 1. A limit left out takes
  the value shown above.

`yoyo config show` prints one line for each query, saying what it calls, how
often, and whose messages it takes, with `anyone: true` named in that line and
in the effective configuration below it wherever it is set. The whole section
is yours alone: a role's write to the configuration is refused for `intake` and
everything under it.

### How a query runs

A `yoyo work` session runs each query once for every `every` of its schedule,
beside its pulls and in a goroutine of its own: a query run holds no developer
slot, and a run that falls due while the query's previous run is still working
is skipped. The intake hold does not stop a query; your `yoyo pause` does, and a
paused run spends nothing.

- **The first run reads nothing.** It records the moment the query was
  switched on, and every later run reads only messages sent after it, so
  switching a query on never reads old messages.
- **A run reads one time window to a call**, from the time the query has read
  up to and never closer than ten minutes to now. The harness fills
  `since_argument` and `until_argument` with the window's start and end, as
  times in RFC 3339, in UTC, to the second (`2026-11-19T09:00:00Z`).
- **An answer that is cut** — more than the 32 KiB one call may return, or
  `more_field` true — writes nothing down and halves the window. **An answer
  that fits** has every message in it written down, then moves the time read up
  to on, and the next window is twice as long. A run makes at most five calls,
  and the next run carries on from where it stopped.
- **A minute still too large to read** is recorded as skipped, the query moves
  past it, and one warning goes to the development manager. The messages in
  that minute are not read; `yoyo status` counts the minutes skipped.
- **A message from a sender not on `senders`** is recorded as ignored, with its
  identifier and sender and none of its text, link or digest.
- **Each message is recorded once**, under the server's name and the source's
  own identifier for it, with a short number made from that key; a message two
  queries return, or one returned again after a restart, is still one record.
  A message's text is kept up to `text_bytes`.
- **A call that fails** is tried once more by the MCP call path; if it still
  fails, or the answer does not hold `items` and `fields` as declared, the run
  fails and the time read up to does not move, so the next run asks again and
  nothing is lost. After three failed runs in a row one warning is filed, and
  no other until a run succeeds: to the development manager where calls fail,
  and opening with `protected-file` where the answer has the wrong shape,
  because only a change to the query's `items` or `fields` in this section can
  mend that.

The record of messages is kept on this machine under the product's state
directory, in `intake/`, and is only ever added to. The MCP call record keeps a
query's calls with the size and digest of each answer and whether it was cut,
and never the answer itself, so `yoyo mcp calls` shows a query's calls with no
content and the intake record is the only copy of any message. `yoyo status`
prints one line for each query: how far it has read, how many messages it has
recorded and ignored, the minutes it skipped, and how many of its last runs
failed.

### The rules document

`rules` names the Markdown document a query's messages are judged by, by its
path in the repository. Where you keep it is yours to choose; the harness fixes
no path. Its rules are listed under a `## Rules` heading, each opening with an
identifier in square brackets and saying which messages it covers, with its
parts indented under it:

```markdown
## Rules

- [slack-bug-report] A person reports something in the product that is broken.
  Not a feature request, and not a question about how to use it.
  - workflow: delivery
  - goal: nearly-autonomous
  - priority: 1
  - type: bug
  - label: bug
  - title: Fix the problem reported in a message
  - done: The reported behaviour no longer happens, and a test shows it.
  - from: the direction this rule came from
```

`workflow`, `goal`, `priority`, `type`, `title` and `done` are required, and
`label` and `from` are optional. Everything about the work a message starts
comes from the rule and nothing from the message. The document may carry
frontmatter, and where it does it has to say `kind: rules` and `status:
active`.

The document is read as the target branch holds it when each query run
starts, never from a working tree, and that commit is what the decisions on the
run's messages are recorded against. A rule is refused, and the others still
apply, when it is written so that it cannot be read, names a goal that is not
an active goal by its identifier, sets priority 0 (a message from outside does
not go ahead of reliability work without somebody deciding that), names a
workflow other than `delivery`, or shares its identifier with another rule. A
document that cannot be read as rules at all — missing on the target branch, no
`## Rules` heading, or no rule that can be used — stops that query's readers
and is reported once to the Lead Product Manager; its messages wait, and none
is lost. A rules document a query names is read by the message reader and is
not given to every role as product intent, even when it is kept under the
product's specification home. **In this build queries run and record the
messages they return, but nothing judges a message against the rules document
yet; that waits for the message reader.**

## Slack review threads

A project whose pull requests a person merges can ask the harness to keep a
Slack thread for each, using a server and two tools the `mcp` section above
already declares. This section only says what loads; the design is
[Slack review threads](designs/slack-review-threads.md), and nothing yet posts
or reads a thread. With no `review_threads` section nothing changes.

```yaml
review_threads:
  server: slack                 # a server declared under mcp
  post_tool: post_message       # declared there as act
  read_tool: read_thread        # declared there as read
  channel: C0123456789          # Slack's id for the channel, never its name
  reviewers: [U0AAAA1111]       # Slack member ids whose replies are told
  check_every: 15m              # optional; at least 5m, at most 24h
```

- The configuration is refused when it loads, naming the setting, if `server`
  is not declared under `mcp`, `post_tool` is not declared there as `act`,
  `read_tool` is not declared there as `read`, `reviewers` is empty, or
  `check_every` is under 5 minutes or over 24 hours. `channel` is also required.
- `check_every` is 15 minutes when left out.
- `yoyo config show` prints the section, and `yoyo doctor` says a section that
  loads is set, or names the refused setting in plain words.
- The key is yours alone: a role's write to the configuration is refused for
  `review_threads`.

## Reading the repository from a conversation

The three management roles — Lead Product Manager, architect, development manager —
and the program manager can have the harness read one repository path for them, or list the names one
directory holds, at a recorded commit. It is here beside research because it is
the same shape and the opposite arrangement: research is evidence from outside
the repository, run by a command you wrote and off until you name one; this is
evidence from inside it, run by the harness's own Git, and **there is nothing to
configure**. No key switches it on, none switches it off, and none moves a
bound. [The conversation guide](guides/conversation/the-other-agents.md#reading-the-repository-at-a-recorded-commit)
says how a role uses it; what belongs here is why the file you are reading has
no say in it.

**Which roles hold it is the role-capability registry's, in Go.** The three
management bundles and the program manager's hold `repository.read` and
`repository.list`, and the program manager's alone holds `repository.search`
beside them; the developer's
and the reviewer's hold `repository.read` alone, which is the harness reading a
change or a context bundle on their behalf rather than a path they name. `yoyo
config show` reports both under each agent's `capabilities`, and — as with every
capability — the set is read off the role and never written: a `capabilities`
key in this file is refused like any other key that does not exist. A persona
cannot widen it either, because the block is refused where the reply is read
whatever the persona said.

**The bounds are the protocol's rather than yours**, for the reason
`max_queries_per_turn` cannot be raised past four: what is bounded is the size
of a prompt. One reply names at most six paths; one read returns at most 48 KiB
of a file and one reply's reads together at most 96 KiB, a file beyond that
being cut with the cut declared, its whole size named, and the bytes that remain
counted, and read on in parts by naming `"offset"` in the next request; a listing returns at most 400 names, a longer one saying how many
names remain and listed on in parts the same way, with `"offset"` counted in
names; one message reads at most
twice. A `research`-style block for it would be a bound a project could
configure past, which is the thing this section exists to say there is not.

**Every read is against the tree of the commit `HEAD` names at that moment**, in
the repository this configuration's `product.repository` resolves to — the
primary checkout, never a worktree — and never the working tree, so an edit you
have not committed is not what a role is shown. That is also what makes the read
confined without a check: a committed tree has no link to follow and no path
that leaves it. The content is redacted with the same values every other
provider-facing path is redacted with, and each read is recorded on the
conversation as the commit, the path, and the time.

**What the Lead Product Manager is handed is labelled as description, never intent**
— the same label its [shipped documentation](#what-the-lead-product-manager-sees-besides-them-and-what-it-does-not)
carries, applied on every delivery, with the same rule: where a file contradicts
a specification, the conflict is reported rather than resolved. The
specifications remain the only statement of what the product is for.

## Triage thresholds

Triage is what looks at work that has stopped moving. Its numbers are
configuration rather than constants, because each one is a judgement about a
project's pace — how long a merge may take before nobody merging it is news, how
many times one change may go round with a reviewer before going round again is
the problem:

```yaml
triage:
  stuck_merge_age: 2h        # how long an approved publication may sit unmerged
  review_rounds_cap: 4       # total review rounds one item may accumulate
  repair_grant_attempts: 2   # what a grant is worth, when triage grants one
```

**These are read by the triage docket**, which is where work that has stopped
moving — and work that never started, because the tree does not meet a
prerequisite the item states — is collected and delivered to the development
manager: `stuck_merge_age`
decides when an unmerged publication is docketed, and the item's budgets —
rounds spent, repair grants, re-runs, merge re-arms — are carried on every
entry so a decision about one is made against what the item is allowed to
spend rather than against the evidence alone. Deciding what becomes
of a docketed item is the development manager's; the caps are what refuse a
decision that would spend more than the item is allowed.

**The docket reads the record the guards enforce, not a count of its own.** Every
figure on an entry — the rounds spent, each decision recorded, and each cap
beside it — comes from the [per-item counters](#what-one-work-item-has-been-given)
a decision spends, and the re-runs already carried out come from the per-stoppage
re-run records under `<state root>/projects/<product id>/state/reruns/`. It
is read as the docket is read rather than written into the entry: the entry is
recorded once as the work stops and every decision about it is made afterwards,
so an entry frozen at docket time could only ever show every decision as absent.
That was the defect — a re-run decided and durably recorded, a resubmission
refused as one of one re-runs spent, and a docket showing nothing decided, which
nearly had one authorized recovery spent twice. An item whose record cannot be
read says so on its entries instead of rendering as an item nobody has decided
anything about.

The docket is built when something scans: `yoyo reconcile`, the moment a
development manager conversation opens, and every firing of a
[recurring task](#recurring-tasks) of hers, which carries the docket in the
message that wakes her — and beside it the "Needs a human" entries whose move is
the operator's, each with its age
([operations](operations.md#where-the-harness-stands-the-four-lines)). Only that last is scheduled, and only where a project
configures one, so `stuck_merge_age` is a floor rather than a promise — a
publication becomes docketable at that age and is docketed the next time one of
those happens.

**All three are read.** The docket above consumes `stuck_merge_age` — an approved
publication older than it is docketed at the next scan — and `review_rounds_cap`
bounds the [per-item counters](#what-one-work-item-has-been-given) below, which
every run writes to and `yoyo status <id>` reports. The development manager's
triage decisions spend them: a decision of `repair` takes a grant of
`repair_grant_attempts` rounds truncated to what the cap has room for, and
`rerun` and `rearm` each spend a budget of their own. Every one of the three has
a budget nothing else spends, and is refused once that budget is gone; the two
that buy review rounds — a repair grant and a re-run — are bounded again by the
round cap, which they share with each other and with every run of the item. The
[table below](#what-one-work-item-has-been-given) says which bound refuses
which.

Recording a decision and carrying it out are two steps, and three of the eight
decisions have an action for the second. Two of them are the opposite answers to
a run that stopped: `yoyo triage rerun` starts the item over in a fresh run,
from the change the stopped run kept where its branch is still there, and `yoyo triage
repair` continues the run that stopped on the change it already has. The third,
`yoyo triage rearm`, is about a publication rather than a run: it repeats the
merge request the forge dropped. A fourth action carries out no decision:
`yoyo triage resume` promotes an approved change the environment stopped short
of the target branch, spending nothing and asking nobody, because nothing about
such a stop is a verdict —
[the conversation guide](guides/conversation/the-triage-docket.md#resuming-an-approved-change-the-environment-stopped)
says what it records and what refuses it.

`yoyo triage rerun <run-id>` starts a fresh run of the item whose stopped run the
docket entry names. It takes the run and nothing else: the decision it carries
out and the reasoning it records come from the item's durable triage record
rather than from a flag. It is refused unless that run is terminally recorded and
still standing on whichever of the two docketed it — its blocker, or, for a run
that died before anything recorded one, the change it left behind — read from the
run's own record rather than from the
docket entry — and one docketed stoppage is re-run once, whatever the item's
budget still says. It is also refused unless a re-run decision about this
stoppage stands on that record, and names what is missing when none does. The
decision spends the item's re-run budget in the same write and authorizes exactly
one re-run, so what has already been claimed is read back against what was
decided. A stoppage nothing was decided about is refused, and so is one decided
otherwise; an item whose decisions have all been carried out is refused too. A
second stoppage needs a second decision — the counter is a total nothing clears,
so neither it nor a decision about the first stoppage says anything about this
one — which past the once-per-item cap is an escalation rather than a larger
budget. It is refused, finally, unless the work item itself is one
a run may start on — open or blocked, with nothing it depends on outstanding.
Blocked is deliberately among them: stopping the run blocked the item, and a
status written when work stops and never rewritten when what stopped it clears is
not something to refuse a decision over, so re-entry supersedes the standing
blocker rather than waiting for somebody to remember to reopen the item. What
still refuses is unfinished work the item waits for, and an item that has left
the backlog. The intake hold applies too, because the harness is the one
choosing the work; a re-run under a hold starts nothing and claims nothing, so the
stoppage keeps its re-run for after the hold is lifted. A
[step only a person can take](work.md#letting-the-harness-choose-the-work) that
the item declares and nobody has recorded applies for the same reason and in the
same way: the re-run is refused before the claim, in the words the queue holds
the item with, and the stoppage keeps its re-run for after the act is recorded —
the development manager deciding a re-run is not the operator taking the step the
item reserved for them. The fresh run records
the development manager as having chosen it, cites the decision it read that from
— whose, which conversation, which turn — and carries the reasoning recorded with
it, which is what `selected-work-passes-intake-and-records-why` asks of anything
the harness chooses, made checkable.

**Every one of those refusals is made before the stoppage's re-run is claimed**,
and the claim is what spends it. A condition asked after the claim would spend
the budget on refusing to use it: the item's status is the one that showed this,
where a re-run of a blocked item was refused for the status and the next attempt
was then refused by the once-only guard, for a run that had never happened. So a
refused re-run leaves the stoppage its re-run and says so, along with what would
make it stop refusing, and asking again once that is true carries out the same
decision. The opposite order holds past the claim, deliberately: the claim is
taken before the run is started, so a process that dies between the two has spent
a re-run nobody took rather than taken one nobody recorded.

**A refusal the fresh run meets past the claim gives the claim back**, because
the pipeline asks the item's state, the repository's and the provider's again
where it would start, and any of them can have changed since this action asked
its own. A refusal made there reserved no run, so it claimed no work item, cut no
worktree and invoked no agent, and what says which side of the reservation it
stopped on is whether the outcome names a run at all. So the claim goes back, the
refusal says so, and asking again once it no longer refuses carries out the same
decision. A refusal that does name a run is a run that existed and did something:
its claim stands and is settled like any other.

**A parked item holds a re-run until it is unparked.** A parking is somebody
deciding the item is not to be started yet, and a re-run is the harness choosing
work, so a re-run decided about a stoppage of a parked item waits as the
scheduler's pull does: nothing is claimed, the decision stands, and the first
pass after the item is unparked carries it out with nobody deciding it again.
The development manager is told so when she records the re-run, with who parked
the item; the pass records the wait on the item's triage record at once, and the
docket, `yoyo status`, and the item's hold read it as waiting on whoever parked
the item rather than as something the harness owes. The one parking that does
not hold a re-run is the one the stopped run placed on its own item, such as an
evidence landing's, because the re-run is the decision that parking waited for;
a raise's own parking still waits for its owner to release it.

**A full harness is a state rather than a refusal.** `execution.max_concurrent_developers`
is read before the claim, from the same runs in flight the reservation counts, and
every slot being taken neither refuses the carry-out nor fails it: nothing is
claimed, the decision stands until it is carried out or the development manager
withdraws it, and asking again once a slot frees carries out the same one. The
item is meanwhile the open work the scheduler pulls from, which is the other way
it reaches a developer, and the two agree because this claimed nothing. The last
slot can also go between that reading and the reservation; a claim taken for a
run the reservation then refused for capacity is **given back**, because that run
provably never started — a reservation refused for capacity creates no run
record, claims no work item and runs no agent. A claim carrying a run is refused
rather than removed. A withdrawal the harness could not write is reported rather
than swallowed: the stoppage has then spent its re-run on a run that never
started. The claim stays recorded as spent, and the development manager's list
names it — on the entry of the fresh run where one was recorded, and otherwise
on the stopped run's own entry, which comes back onto her list until she decides
about the claim. Whether it goes back is her decision, which the harness carries
out — [a re-run claim spent on a run that bought
nothing](operations.md#recovering-interrupted-runs) says how. Nobody edits the
record by hand.

**A pause the fresh run meets gives the claim back too**, and for the same
reason. The operator's hold on all activity, an unresolved directive, work the
item waits on, and a held intake are all read where the run would start, which is
past the claim, and each of them stops the pipeline before it reserves a run,
claims the item, or invokes an agent. So a paused outcome carrying no run is that
same nothing: the claim is given back, the pause is reported in place of the run,
and lifting it and asking again carries out the same decision — rather than
meeting the once-only guard for a run nobody ever made. Two of the four are read
before the claim as well, which is not the same question twice: that reading
keeps a harness already held from spending anything, and this covers one that
arrives while the claim is being taken.

**A fresh run the environment refused before any agent of it ran gives the claim
back as well**, and it is one of two give-backs on the far side of the
reservation. A
worktree whose checkout the harness's own budget ended is the case it was built
for: the run was reserved and its record says what stopped it, but no developer
was invoked and no change was delivered, so the claim bought nothing. Both halves
come off the run's own record rather than from anybody's word for it — the
refusing site writes that nothing of the round ran, because it is the only thing
that can know, and the run's settle marks the round refused only once it has
proved the round delivered nothing. Every other claim carrying a run stands and
is settled like any other, whatever became of that run, including one whose round
the settle could not classify: a claim given back twice is one decision starting
two runs.

**A fresh run that ended before it took the work item gives the claim back
too**, and it is the other. Its claim was refused by the tracker or never
confirmed, so it cut no worktree and invoked no agent: it never held the item,
and the claim bought nothing. The run's own record is what says so — it records
no claim time, no worktree, and the failure that ended it — and the item is
given a note saying the stoppage's re-run was given back and the decision still
stands. A run that took the item and then failed keeps the claim.

The re-run is recorded beside the counters, one file per docketed stoppage at
`<state root>/projects/<product id>/state/reruns/`, and it carries what the stopped
run preserved. Its branch and worktree are **kept** while the fresh run has not
integrated — that is what a development manager's guidance points at when it says
what to cherry-pick — and **retired** explicitly once it has. Anything that could
not be retired stays kept with the reason recorded: a worktree holding
uncommitted work and a branch whose work nothing promoted are both left exactly
where they are, because nothing else records what they hold. Nothing automated
deletes the record, for the reason nothing deletes a counter file — save the
withdrawals above, which remove a claim that provably bought nothing: one whose
fresh run the pipeline answered before it reserved anything, one whose fresh
run the environment refused before any agent of it ran, and one whose fresh run
ended before it took the work item. A claim the development
manager decided to give back is not removed: the record says it was given back,
on whose decision, why, and who carried it out, and it no longer counts as
spent, so the stoppage may be claimed again — the new claim keeping every
earlier give-back.

A retirement is written onto the stopped run itself as well, under that run's own
lease, because its record is what `yoyo status` and the docket read to say
whether its branch and worktree are still there. A stopped run promoted nothing,
so the removal names the run that superseded it — `artifacts_retired_by` on the
run's state — which is the second way a recorded removal is earned beside a
promotion of the run's own. The third is `worktree_swept_at`, written by the
[convergence sweep](operations.md#recovering-interrupted-runs) when it retires
an old stoppage's checkout to keep a machine's worktree registrations bounded;
it earns the checkout alone. Where that checkout held uncommitted work,
`preserved_work_ref` names the ref it was recorded on first — the run's record is
the only place that connects the ref to the item it belonged to, and the sweep
writes the ref onto the work item too, so the person picking that item up has a
route to the work rather than only the failed run's own note naming a directory
that is gone. The fourth is `branch_swept_at`, written by the same sweep when it
deletes a branch whose work the target provably carries; it earns the branch
alone, and it is recorded because `Preserved()` asks `branch_removed` and nothing
else — a deletion nothing wrote down leaves the run advertising a branch that is
not there. A
retirement the harness could not write onto that run is reported rather than
swallowed: the artifacts are gone and its record still says otherwise, which is
a thing to go and correct.

The pull request the stopped run published is the third artifact, and it is
retired at the same moment: once the fresh run has integrated, that request
carries work that landed by another vehicle and will never merge, so it is closed
with a comment naming that vehicle and the remote branch it published is
deleted. The run's own record keeps which vehicle retired it — `superseded` on
its `pull_request` — which is what stops the
[convergence sweep](operations.md#recovering-interrupted-runs) asking the forge
about a request that is already closed. That sweep closes the same requests for
every stopped run nothing triaged, so a project wired without forge access here
loses timeliness rather than the cleanup. The fresh run integrating nothing
retires nothing: the request stays open, as pending work on a preserved branch.
A promoted run's publication that nothing asked the forge to merge, handed back
by the re-run, is retired the same way once the fresh run lands — its record then
carries both `handed_back` and `superseded`.

`yoyo triage repair <run-id>` is the other half of the same pair, and it starts
nothing over. It re-enters the stopped run's
own repair loop: the same branch, the same worktree, the same developer session,
and the reviewer's findings handed back exactly as they were written, beside
the decision and the item as it now stands
([what a repair is given](guides/work/running-an-item.md#what-a-repair-is-given)). A run
whose record holds no developer session — its session's budget ran out before
the provider reported one, the provider never returned one, or the harness
carried the run on itself at a step with no developer — is not refused for it:
the repair starts a fresh developer session in the same worktree on the same
change, hands it the failure, the run's record, and the work item, and spends
the grant exactly as re-entering a session would. The run's record says the
repair started a fresh session and why. A stall or a check-stage continuation
still needs the session it stopped in. A developer attempt whose provider
reports no session keeps the session the run already held on its record, so a
run the harness continues past a silent session does not lose it.

**What it may hand the run is the grant the development manager already
recorded**, and it spends nothing of its own. Deciding `repair` is what takes the
item's grant — `repair_grant_attempts` rounds, truncated there to what the round
cap had room for — so this reads that record for how many attempts it is worth
and hands the run exactly that. Like a re-run, it takes the run and nothing else:
the decision it carries out and the reasoning the run and the item record come
from the durable triage record of the item that run was made for, and the
account it writes cites the conversation and the turn the decision was recorded
on. A stoppage with no repair decision standing about it on that record is
refused naming the record that is missing — which is also what a repair
recorded about some other run meets, so a decision is only ever carried out
against the run it names — and a run whose own record names a different item
from its docket entry is refused naming both. An item whose grant the harness
has already carried out is refused too, which it counts from the continuations
the item's runs record. Past the once-per-item cap a second is an escalation rather than a larger
budget, and an item with no rounds left never gets a grant to carry out at all.

Five more things refuse it. The stopped run has to be really over, terminal and
still standing on whichever of the two docketed it, read from the run's own
record rather than from the docket
entry. The run has to have recorded a repair input — a replay conflict is one,
recorded on the run before it stops — or be a stall; a run whose provider kept
refusing never had a failure returned to its developer and has no attempt to
carry on with, and a re-run is what it needs. A stall is continued rather than re-run: the harness is what stopped
it, before anything judged the work, so what it is owed is the attempt it was
stopped in, resumed in the session it stalled in — and the continuation counts
no review round and no repair attempt, because a stall judges nothing. A run
whose record says its approved change conflicted on replay is continued like
any other repair input (yoyodyne-ifd.132): the change is moved onto the target
first, with the conflict left in the worktree, and the run's current developer session is
handed it to reconcile. The
preserved worktree has
to be as the harness left it: what a continued developer is handed back is
whatever is in that worktree, so a HEAD that moved — an operator mid-surgery, an
agent that committed — is a person's to decide about, and the refusal leaves the
item blocked and says so. And that worktree has to still hold the change: a
checkout the harness would call its own and that holds nothing passes the gate
above and fails this one, and a developer handed the reviewer's findings and an
empty directory delivers an empty repair or reinvents the change from them, with
nothing in the run's record afterwards to tell either from a repair that went
well. A stall is not held to that last one, for the reason the resumed run below
exempts the same case: nothing was handed back to be about a change, and an
empty worktree is what the attempt it is owed starts from.
And the decision standing about the stoppage has to still be the repair:
one decision stands per stopped run, and a re-run, an escalation, or a wait
recorded in the repair's place released the rounds the repair had reserved (see
[what spends a round and what does not](#what-spends-a-round-and-what-does-not)),
so a repair carried out on that run afterwards would spend attempts the item's
record no longer holds room for, on a decision nobody holds any more. The intake
hold applies for the reason it applies to a re-run: this spends on a provider,
and the development manager naming the item is not the operator naming it.

**The resumed run asks the same question again**, and blocks rather than
spending where the answer has changed. That is the enforcement rather than a
second opinion: it binds every route into a run that continues a change — this
action, an interrupted process a later invocation picks up, and whatever
re-entry is built next — because a worktree that lost its change looks exactly
like a valid one and is caught by nothing else. It is asked of every resume whose
worktree is supposed to hold a change already, which is two different cases: a
run picked up inside its repair loop, which carries a failure returned about a
change it made, and a run picked up at the checks or at the review, which has
completed a developer attempt and has nothing else for those steps to judge. Only
the run owed its first attempt is exempt, because an empty worktree is what that
attempt starts from. The blocker it records names the run's branch as where the
preserved work is, and says plainly that nothing was developed, checked, or
reviewed, because the empty diff behind it is not a verdict on the change.

**A fresh run is refused where a repair is owed**, which is the same loss
arriving by the opposite route: nothing is handed back at all, and a run starts
clean on an item whose last run stopped with its change preserved. The fresh
worktree is a perfectly valid one off the target branch, so nothing downstream
notices; what makes it visible is the stopped run's own record — terminal, its
blocker standing, a failure returned to its developer, and a branch that still
carries the change. So `yoyo run` reads that record before it reserves anything,
and refuses, naming both the repair that would continue the change and the re-run
that would deliberately start a fresh run, carrying the kept change forward with
any conflicts left for its developer to resolve, or starting from the target
branch where that change's branch is gone. The one fresh run of such an item that is
right is the re-run, and it says so in the record before it starts: triage claims
it against the stoppage, and a claim naming that run is what lets the fresh run
through. Nothing is reserved, claimed, or created by the refusal, so carrying out
either decision afterwards costs the stoppage nothing.

**And the repair itself is dispatched to the run it is about**, which is the
other end of the same loss. Every recorded instance of a repair round going
missing was a dispatch that started something fresh instead — the scheduler
pulling the item off the backlog, or somebody naming it with `yoyo run` — so a
carry-out that only named the item was one a fresh run satisfied. It names the
run as well, and the entry point it names it to re-enters that run or refuses:
it reserves nothing, claims nothing, and creates no worktree, whatever it finds.
A dispatch that finds no run in flight, or a different run of the same item,
says which of the two it found and stops there, leaving the stoppage and its
branch as they were. The refusal in `yoyo run` above is then the backstop for
the routes that never carried repair intent at all, rather than the only thing
standing between a repair and a clean worktree.

**A repair supersedes the blocker rather than needing somebody to remember to.**
The run that stopped blocked its item and recorded the blocker on its own state,
which `yoyo status`, `yoyo reconcile`, and the docket all read as the fact that
it has stopped. So re-entry clears both at the moment it happens: the item is put
back with the decision recorded on it first, and the run's blocker is cleared onto
the continuation that supersedes it, which keeps the words it was recorded in and
the grant that bought the attempt. The order is the item first, because a run
recorded as running behind an item that still says it is blocked is the one
half-finished state nothing else here would notice. The note before the claim
describes preparation, and the success note is appended only after the run's
continuation has been saved and read back. A refused claim or an unconfirmed save
reports that outcome and dispatches no developer. A save that replaced the record
but failed to confirm its durability is reported as uncertain, even when the
continuation can be read back.

Recovery reads the item and run before making another transition. It reuses an
item already claimed and confirms a continuation already recorded for the
standing repair decision without adding another continuation, attempt, or grant.
The recorded continuation carries `dispatch_pending` until the pipeline confirms
that it adopted and accepted the named run. A pause before adoption can name the
existing run without accepting it, so its dispatch remains pending. Later
scheduling passes offer a pending continuation whose run has no live lease
holder, even though it has consumed its grant and still occupies a developer
slot. Recovery confirms durability and reuses that slot before dispatching; it
takes no new slot or grant. A live leased run is left to finish, and an accepted
dispatch is not offered again. A repeated repair command reads and reports an
already served continuation without another continuation or dispatch. Success
notes carry a separate `success_note_pending` marker on their continuation.
Accepted dispatch and a completed run leave an unconfirmed note pending: later
pulls retry note delivery without taking a developer slot, making a new
continuation, or charging another attempt. Recovery checks the item's existing
notes before appending a missing success note or recognizing one whose response
was lost, then records its confirmation. It leaves live leased runs alone.
Once the continuation is confirmed, a failed note is reported alongside it
rather than making a recorded continuation look absent.

The continuations are recorded on the run itself, under `repair_continuations` in
its state file, and they are what the continued run's repair loop adds to
`execution.repair_attempts_before_replan` to know what it may spend. They are
also how the harness knows what a grant has already bought: summed across an
item's runs, they are what a second re-entry is refused against.

`yoyo triage rearm <run-id> --reason "<the recorded decision>"` is the third
carry-out, and it is about the other thing that stops: an approved change
published to a forge that queued its merge and then dropped it. **It repeats
exactly the request the reviewer's verdict authorized** — the same pull request,
by the method that verdict's own merge recorded rather than one this action picks,
pinned to the commit that was integrated — and it overrides nothing to do it.
Administrator privileges are never used, and repeating an identical request is
not merging past a requirement: the forge's requirement machinery runs again in
full, which is the whole reason the design permits it.

**It is bounded per publication rather than per item**, at one. The development
manager's decision spends that publication's budget as it is recorded, and what
says the decision has been acted on is the publication's own durable counter, on
the run's record, written before the request is made. A publication with as many
re-arms made as decided has had everything triage decided about it carried out,
so a second drop of it is refused here and recorded as an escalation on the item:
the blocker the sweep leaves for a second drop says so in as many words. The
decision itself is read back too, as the re-run's is: one decision stands per
stopped run, so a re-arm the development manager recorded and then decided to
escalate instead leaves the budget spent and the standing decision an escalation,
and a re-arm is refused on that record rather than carried out on a decision
nobody holds any more. The account it reports cites the conversation and the
turn the decision was recorded on; the `--reason` is the words given to this
command, attributed to that rather than to the role.

**What refuses it, all of it asked before anything is spent.** The forge's own
merge state has to name nothing only a person can satisfy — a conflict with the
base branch, a request still in draft, a base branch that has moved ahead, a
protection rule the request does not meet — and a state that could not be read
refuses too, because this is a gate. The request has to be unchanged: its head is
still the commit the run integrated, and the remote target still passes the same
pre-merge content check the original gate ran. And the work has to be settled —
the run that made the publication terminally recorded, and no run of the item in
flight — which is the precondition a live incident bought, where a publication
re-armed under a live run left a hand-written amendment stranded on a preserved
branch. The intake hold does not apply, because a re-arm chooses no work: it
repeats a merge request an approving verdict already authorized, for a change
that already passed every gate. On an unprotected target that change is already
integrated locally; on a protected one it is on its pull request and nowhere
else ([a protected target lands through its pull request](#a-protected-target-lands-through-its-pull-request)), and the re-arm
is how it lands — either way, nothing new is selected.

It takes the target branch's promotion lease before it asks the forge for
anything, so it queues behind whatever is promoting into that branch now — a
re-arm is an integration retry against the target branch, and
`one-promotion-per-target-branch` binds it as it binds the promotion itself. The
lease covers the forge reads and the pre-merge check as well as the merge, and
not the merge alone: that check on the remote target is the evidence the repeated
request stands on, and a promotion admitted between the check and the merge
invalidates it. Everything answerable from the harness's own records — nothing
docketed, a live run, no decision left to carry out — refuses in front of the
lease, so an ordinary refusal holds up no promotion. A merge the forge queues
again puts the run back where `yoyo reconcile` settles it, and clears the run's
own record of the drop — the publication failure and the blocker that said the
forge had let the merge go — so `yoyo status` stops describing a publication that
needs a person while the forge is holding the merge again. The work item's
blocker is the sweep's to settle on what the forge does next: a merge closes the
item, and a second drop writes a fresh one there.

The other four decisions still carry themselves out no further than the record:
a re-scope, a wait, and an escalation ask for no action at all, and a crossing
moves a cap and asks for nothing either — what it makes recordable is the
decision it was for, and that decision is carried out as above. The budget is
spent when the decision is recorded, which is the same order every counter here
is written in — an attempt nobody took rather than one nobody counted — so a
decision nobody acts on has still cost the item its budget.

`stuck_merge_age` is how long an approved publication may sit unmerged before it
is docketed. It is an age rather than a deadline because what makes a
publication stuck is that nothing has happened to it, and nothing happening
offers no event to hang a deadline on. It must be positive: an age of no time at
all dockets every publication the instant it is made, which is a docket of
everything and a triage of nothing.

It is also how long a merge may wait with the forge. A merge still queued, or
dropped and waiting to be brought up to date, this long after it was queued is
asked about by `yoyo reconcile`, withdrawn where the forge still holds it, and
recorded as not merged with the forge's reason, on the development manager's
docket of stopped runs
([operations](operations.md#recovering-interrupted-runs)).

It is also how long a decision to `wait` leaves that entry alone, whether the
entry is a publication or a stopped run. Waiting says "not yet" rather than
deciding anything, so the entry comes back once it has been sitting there this
long again — otherwise a merge or a stopped run nothing is happening to would
disappear on the strength of a decision to look at it later, since nothing about
it will ever change to bring it back. Until then the development manager's
docket still lists it, after every entry nobody has decided, saying until when.
A wait that names the admitted work item it depends on takes no window from this
age at all: it lasts until that item is closed or retired
([how a wait names its item](guides/conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work)).

`review_rounds_cap` bounds the review rounds one work item may accumulate in
total — across repairs, across runs — past which triage may no longer hand it
back for another repair. Past the cap triage still has three things it may do:
escalate the item, re-scope it, or cross the cap. `0` is a choice somebody can
mean and is accepted as one: an item that reaches triage at all is never
repaired again without a crossing. What crosses it for a single item is
[a recorded crossing](#crossing-a-cap-the-operator-decides-to-cross): the operator's
own override, to any ceiling, or the development manager's, far enough for the
one decision that was refused and five times per item — which is what makes an
escalation answerable rather than only
sayable, and what stops most of them being needed.

`repair_grant_attempts` is how many repair attempts triage hands an item when it
decides the work is worth another go. Leave it out and it follows
`execution.repair_attempts_before_replan`, tracking that budget rather than
copying it: raise the budget and the grant rises with it. It may not be zero,
because a grant of nothing leaves the item exactly where granting nothing would
have. A project that configured no routine repair attempts at all still gets a
derived grant of 1 rather than a configuration that fails to load — the grant is
triage's deliberate exception to that budget, not another helping of it.

A grant is counted in repair attempts, and a decision buys one. Carrying out a
decision of `repair` hands the run the attempts that one grant was worth when it
was recorded, as the round cap left it, and no more: an earlier grant the item's
record still holds that nothing carried out — its run could not be re-entered,
or a re-run was decided in its place — is not added to it. The run's record and
the item's notes say both: one repair grant, what it bought, and how many of
those attempts the run was handed.

### What one work item has been given

The thresholds above bound something, and what they bound is a durable record
per work item: the repair grants triage has given it, the re-runs it has caused,
the merge re-arms it has made — with what each publication of the item has had of
them — and the **review rounds** the item has cost across every run of it. It lives beside the runs under the state directory, one file per
item, and it outlives them — a run is settled and its worktree and branch are
removed, and what the item has been given is still there.

That it is not on a run is the whole point. Every budget a run spends starts
again at zero in the next run, so an item handed back, run again, and handed back
again is an item nothing was bounding. `yoyo status <id>` reports it under that
item's runs, in text and in `--json`:

```text
triage of yoyodyne-ifd.90: triage has spent 2 passes on it
  review rounds: 3 spent across every run of this item, under the cap of 4
```

At or past the cap — 4 of 4 exactly included, because a grant needs a round and
none remains — the same line reads: `review rounds: 6 spent across every run of
this item — at or past the cap of 4, so no decision that buys a round remains`,
and the line under it names the one thing that changes that, so the dead end and
the way out are read in the same breath:

```text
    `yoyo triage override --budget "review round" --cap <n> --by "<you>" --reason "<why>" yoyodyne-ifd.90` crosses it to any ceiling; the development manager may also cross it far enough for one more decision, 5 times per item, and the Lead Product Manager may grant 5 more past those, and each of those reaches you in the channel as it happens
```

What may still happen without crossing anything is what the budget lines beside
it say: waiting, re-scoping, and escalating spend nothing, and a merge re-arm
spends only its own budget, whatever the rounds say.

```text
  repair grants: 1 of 1 permitted; re-runs: 0 of 1; each is refused by its own budget or once no round remains
  merge re-arms: 1 across every publication of this item, 1 permitted per publication
    publication:run-a#92: 1 of 1 permitted
  1 grant(s) were cut down to the rounds the cap still had room for; 1 round(s) were granted in total
  waiting, re-scoping, and escalating spend nothing and stay available; a re-arm spends only its own budget, whatever the rounds say
```

The re-arm line is the one that reads differently, because its ceiling is not
the item's. A re-arm repeats one already-authorized merge request, so it is
bounded per publication: the count is the item's total across every publication
it has made, the cap is what one publication may spend, and each publication
that has spent any of it is named beneath. An item that published three times has
three separate budgets, and one publication being out says nothing about the
others.

**The first line counts what has been spent, not how many times triage looked.**
Three of the development manager's eight decisions spend a budget here — a
repair grant, a re-run, a merge re-arm — and `wait`, `rescope`, `escalate`, and
`retire-raise` cost nothing and reach no counter, so an item that was escalated reads `triage
has spent nothing on it`. A `cross` reaches no counter here either: it moves a
cap rather than spending one, and where it is reported is the crossing lines
under these budgets. Whether stopped work has been decided, and what was
decided, is recorded on the work item itself — and on the docket entry, which
every decision about a stoppage closes, so a stoppage settled without spending
anything still leaves the docket rather than being put to the development
manager again. A `cross` closes nothing, because it settles nothing: the entry
stays until the decision it made recordable is recorded.

**This is also what the docket reports.** Every entry for an item carries these
counters and these caps, read as the docket is read, so what `yoyo status` says
about an item, what a docket entry says about it, and what refuses the next
decision about it are one record rather than three counts of it.

**A round is a reviewer verdict that sent a developer attempt back**, counted
across every run of the item. A re-review no developer attempt produced is not
one, so a promotion that [loses its race](#losing-a-race-for-the-target-branch)
and gets a fresh verdict on the replayed change is not charged for it — counting
that would charge an item for losing a race it did not cause. A review re-asked
for after an interrupted process is the same case and is counted once for the
same reason. Rounds are recorded whatever a cap says, because a round is
something that happened rather than something being asked for.

**A verdict that approved the change is not a round either.** The cap stops an
item buying the same argument another round, and an approval ends that argument
rather than taking another turn of it; what becomes of an approved change
afterwards — a promotion that conflicted, a merge the forge dropped — is not the
change disputing with its reviewer. Charging it walked items toward the cap on
their own success, and one such item reached triage with every recorded decision
about it refused.

**Neither is a repair whose whole residue is one out-of-scope finding.** The
reviewer said the work is right and named one thing beside it that is not this
change's to do — outside what the item asked for, or too trivial to hold the
change for — which is the same ending with a note attached rather than another
turn of the argument. The reviewer says so with the finding's `disposition`,
`out_of_scope`, which is separate from its severity: `minor` says how serious a
problem is, and the disposition says whether this change has to fix it. The
budget reads the disposition and never the severity, so one minor finding with
no disposition is charged like any repair; reading the severity made a real
defect labelled minor a free round (yoyodyne-ifd.359). One out-of-scope finding
is the whole of the rule: two notes is a list and a list is the reviewer still
arguing. The work still goes back to the developer and the run still spends an
attempt on it — what changes is the item's bill, not what happens to the
change. This is the operator's direction of 2026-09-05, after four items in a
week reached their caps on rounds of exactly these two shapes and each took a
person to unstick.

**It loosens no bound**, and what holds that is other budgets rather than the
rounds. An approval sends the change to promotion rather than back to the
developer, so the only thing that asks for another verdict inside the same run is
a promotion that lost its race and replayed. A replay that passes spends no
budget; a replay that is stopped on the change, or conflicts, makes its lost
race one of the five counted before the run gives back its slot, and
`execution.integration_retries_before_reconciliation` bounds the replays that
stop on the change. A replay that applies cleanly and passes its checks is
counted by nothing, so the approvals it asks for are bounded only by the target
branch ceasing to move. A trivial residue
does send the change back, and `execution.repair_attempts_before_replan` bounds
that: an attempt is spent by the attempt, whether or not the verdict that asked
for it cost a round. How many runs an item gets is bounded in turn by the repair
grant and the re-run, each once per item.
None of those budgets is the round cap and none can be spent through it,
which is what stops the exclusions turning into a budget nothing bounds.

**An uncharged verdict is recorded without being counted**, and that is what
keeps the replay exclusion above true rather than nearly true. Both exclusions are
one mechanism: an attempt a reviewer has already answered about is charged at
most once, whichever way either answer went. A promotion only follows an
approval, so an approval nothing recorded would leave the replayed attempt
looking unjudged — and the replay's fresh verdict can be a repair, because the
ground moved — which is the race charged to the item after all.

**Each counter is written before the action it counts takes effect**, so a
process that dies between the two has recorded a grant it did not give rather
than given one it did not record — an unspent attempt rather than a duplicated
one. **The decision that authorized the spend is written in the same
update** — the word, the stoppage, the reasoning verbatim, and where it was
recorded — so a record cannot say a budget went without saying what was decided.
That is what the actions carrying a decision out read, rather than words from
whoever ran the command. Decisions that spend nothing are recorded too, and one
stands per stopped run. Concurrent updates are serialized per item, so no increment is lost, and a
record that cannot be read is a refusal rather than an empty budget: an
unreadable budget read as empty is every cap in it stopping to mean anything.
Recovery from one is a decision, not a repair: the record is one JSON file per
item at `<state root>/projects/<product id>/state/triage/`, named by a slugged
rendering of the item id with a digest suffix (so a listing reads which item
each file belongs to, and two ids that render alike still get their own files
— match on the slug). Read it and fix what is malformed if the history is
worth keeping — or delete it, which resets every budget the item had spent,
and is therefore a deliberate re-budgeting to record on the work item in the
same breath, not a cleanup. Nothing automated deletes one, for exactly the
reason nothing reads one as empty.

Which threshold refuses which action:

| Action | Refused by |
| --- | --- |
| another repair grant | one per item, and `triage.review_rounds_cap`, truncated to the rounds it still has room for — one precondition among several: the decision recorded here spends the budget, and `yoyo triage repair` re-enters the stopped run's repair loop on it, which is a claim the harness makes rather than the operator, so `selected-work-passes-intake-and-records-why` also requires the intake hold consulted before the run is continued and the reasoning recorded in the run's durable state. That action is bounded again by what the grant has already bought, read back from the continuations the item's runs record, and it refuses a preserved worktree that is not as the harness left it and a run whose standing decision is no longer a repair |
| another whole run of the item | one per item, and `triage.review_rounds_cap`, refused outright once none remain — one precondition among several: the invariant `selected-work-passes-intake-and-records-why` also requires the intake hold consulted before the claim and the selection reason recorded in the run's durable state. The decision recorded here spends the budget and is written beside it, naming the stoppage and where it was recorded; `yoyo triage rerun` starts the run, is bounded again by one re-run per docketed stoppage, and reads that decision back — with this counter, against the re-runs already claimed — as the proof that one is there to carry out and as the words its attribution is built from |
| re-arming a merge the forge dropped | one per **publication**, not per item — a re-arm repeats one already-authorized merge request, so an item that published three times has three separate budgets. One precondition among several: a re-arm is an integration retry against the target branch, so `one-promotion-per-target-branch` binds `yoyo triage rearm`, which takes the target branch's promotion lease and repeats only the identical already-authorized request. The decision recorded here spends that publication's budget and is written beside it, naming the run whose publication it is about; the action reads both back — the budget against the re-arms the publication's own record says the harness has made, and the decision as the one still standing about that run — as the proof that a decision is there to carry out, and a second drop is an escalation rather than another re-arm |

The first two buy review rounds, so the round cap bounds them, and a grant is
**truncated** rather than refused where some rounds remain: at the defaults an
item that has been through its repair budget once has spent three rounds of
four, so the configured grant of two attempts is cut to the one round that is
left, and the truncation is recorded. An untruncated grant would promise a round
nothing would let it take, and one that overshot the cap would make the cap
decorative.

The room it is cut to counts what a grant already recorded has promised, not
only the rounds the item has produced. A grant is spendable from the moment it
is written, so two taken before either is carried out would otherwise be cut
against the same room and promise between them more than the cap has, with
neither one overshooting it. What a grant has promised and the item has not
spent is a reservation, and it is released where the round is not going to be
produced — see [what spends a round and what does not](#what-spends-a-round-and-what-does-not)
below — so the room a later decision is cut to is what the item may still
actually cost.

**The round cap is not their only bound, and could not be.** Each of those two
is also once per item, which is not configured because it is the workflow rather
than a judgement about pace: triage takes its own decisions about one item once,
and a second is an escalation rather than a bigger budget. The rounds cannot
stand in for it — they bound what an item costs, and an item whose runs stop
before any reviewer verdict, on a provider that kept refusing or a replay that
conflicts, costs no rounds at all. With only the round cap, that item could be
handed back and re-run without bound while every counter read zero.

A merge re-arm buys no round at all, which is exactly why it needs a bound of
its own: an action that costs nothing to take is the one that can be taken
forever. It is also the only one of the three that is not the item's. What a
re-arm repeats is one merge request the reviewer's verdict already authorized,
so the governed design bounds it at **once per publication** and calls a second
drop of the same publication an escalation.

It shipped keyed to the item and sized by
`execution.integration_retries_before_reconciliation`, which was a different
bound in both halves: it granted one publication a second re-arm the design
calls an escalation, and it refused a later publication of the same item its
first. It is now once per publication and reads no configuration at all, so an
operator raising the integration retries cannot move it back.

#### What spends a round and what does not

Stated once, because the rule above — an approval is not a round, and neither
is a trivial residue — was yoyodyne-ifd.279's and the record afterwards showed
it not holding: eleven approved overrides in five days, every one on an
undisputed change. So yoyodyne-ifd.391 completed it: **the cap counts only
rounds that ended in a verdict requiring repair against a change that was
present.** The counter is charged at verdict time and by nothing else. A round
spends when the reviewer sent the work back with anything but a single
out-of-scope note, about a change that was in the worktree to be judged. A round
spends nothing when it approved the change; when its whole residue was one
finding the reviewer disposed of as out of scope; when
the reviewer escalated the item instead of judging the change, which hands
nothing back; when it judged an empty diff, whatever it said about it — a
mis-selected run, a stale worktree, and a developer that delivered nothing all
put the same empty diff in front of a reviewer, and the development manager
reported those rounds counting identically to real repair rounds; when it was
granted and never executed; and when a promotion after an approval conflicted
on replay, which reached no verdict and leaves the approval standing on the
stopped run for the conflict path to re-enter through. What bounds a developer
that delivers nothing is the run's own repair budget, exactly as it bounds a
trivial residue. Whether a diff is empty is measured against the run's recorded
base commit, not against what happens to be uncommitted: the harness commits
each attempt before the reviewer sees it, whatever `approvals.publishing` says,
so a committed change judged with a clean status is a change that was present,
and a repair verdict on it spends a round
([the counters of the first such run](diagnoses/yoyodyne-ifd-399-empty-diff-rule-is-base-relative.md)
say so).

The last two are about the reservation a grant makes rather than about a
verdict. A repair grant reserves its rounds against the cap the moment it is
recorded, so that a second grant cannot promise the same room twice, and the
round budget refuses against what the item is committed to rather than what it
has cost. That reservation is released, not spent, where the round it promised
is not going to be produced: by a granted round whose verdict charged nothing,
one round at a time and only for a round of the run the repair was decided
about — a verdict in some other run of the item reserved nothing and releases
nothing — and by a decision recorded in the repair's place — a re-run, an
escalation, a wait — for what the repair reserved and the item never spent.
Both regression cases cost an operator override before this held. On
2026-09-15 yoyodyne-ifd.349's granted round approved the change and the
promotion stopped on a replay conflict, and the re-run was refused at 4 of 4
with three rounds spent — the approving round counted through the commitment.
On 2026-09-18 a repair on yoyodyne-ifd.309 reserved the cap's last round, the
harness found the run's worktree retired and refused to carry it out, and the
re-run recorded in its place was refused at 6 of 6 — a round that never ran
counted the same way. Each repair decision records the rounds it reserved,
which is what the decision superseding it releases; a repair superseded by a
repair keeps both reservations and records their sum; and `yoyo triage repair`
refuses a run whose standing decision is no longer a repair, because the rounds
that repair reserved have gone with it.

#### Crossing a cap the operator decides to cross

**A cap refuses the answer to an escalation as readily as it refuses a machine,
so a cap is crossable — in a record, by somebody named, and for a stated
reason.** Every cap above stops triage handing an item back again, which is what
they are for — but they stopped the recording as well as the carrying out. A
development manager past the round cap could not record a re-run of the item;
`yoyo triage rerun` refuses without that record; and escalating recorded neither.
So a cap-exhausted item was unrunnable by every path the harness keeps a record
of, and an operator who read the escalation and ruled that the work should be run
again had that ruling carried out by admitting fresh work in its place.

There are two crossings and they are not the same size. **The operator's is
`yoyo triage override`, below: any ceiling, any budget, including lifting one
entirely.** **The development manager's is one step, five times per item, and
only with a justification** — described under
[a crossing the development manager takes himself](#a-crossing-the-development-manager-takes-himself).

```bash
yoyo triage override --budget "review round" --cap 8 \
  --by "mason" --reason "REBUILD: the rounds went on a base that had moved" yoyodyne-ifd.143
yoyo triage override --budget "re-run" --clear --by "mason" --reason "driven by hand until it lands" yoyodyne-ifd.143
```

`--budget` names the budget in the words a refusal uses — `review round`,
`repair grant`, `re-run`, or `merge re-arm` — and `--cap` raises it while
`--clear` lifts it entirely. `--by` and `--reason` are required, because an
override nobody is named for is the thing this record exists to replace; the
override is kept on the item's own triage record, and `yoyo status <beads-id>`
and every docket entry for the item report it beside the budgets it changed.

**It clears or raises and never lowers.** An override that would leave a budget no
larger than it already stands is refused and nothing is recorded, so an item's
overrides are a monotonic account of who gave it more room and why. Lowering a cap
is a judgement about the project's pace rather than a decision about one item, and
`review_rounds_cap` above is where that is made.

That holds after the configuration moves, too. The ceiling that applies to an item is
the larger of the configured cap and its override, not the override — so raising
`review_rounds_cap` from 4 to 10 over an item carrying an override to 8 gives that
item 10 like every other, rather than pinning it to the 8 somebody once gave it. An
override only ever adds room.

**An unbounded raise is yours and nobody else's.** No role can produce one: a
crossing recorded by the development manager raises one budget just far enough
for the decision it was refused and can never clear one, and the actions that carry decisions out read overrides
rather than write them. It is a terminal command for the reason `yoyo release` is
one — the switch that answers an escalation has to work with no conversation
open.

**Nothing crosses a cap except a recorded crossing, and the refusal names both
kinds.** An override recorded anywhere else — in the work item's notes, in the
escalation, in the conversation that raised it — crosses nothing, because no
guard reads prose. That is not a hypothetical misreading: a refusal that said
only "the operator can record an override against the item" was twice answered in
the item's notes, exactly as those words directed, and the resubmitted decision
came back with the identical message. The development manager's refusal now
prints the crossing that is his own and the command above that is yours, each
with the budget that refused, the item, and the ceiling that would permit the
decision already in it.

**A decision two spent budgets refuse is refused by both at once.** A repair
grant and a re-run each stand behind two budgets — their own and the rounds — and
a refusal that named only the first was true and incomplete: the operator crossed
the budget it named, the same decision was asked for again, and the second budget
refused it in turn. On 2026-09-05 that cost two override ceremonies two minutes
apart on each of two items, four recorded overrides for two decisions. The
refusal now names every budget that refused, what each has spent, and the
override command for each, and says that both are needed:

```text
repair grant is refused for yoyodyne-ifd.272: 1 of 1 permitted repair grant(s)
are spent, and 4 of 4 permitted review round(s) are spent. What permits it is a
repair grant cap of 2 and a review round cap of 5
```

**It carries nothing out.** Recording an override changes what the guards will
permit and nothing else. The development manager then records the decision the
escalation was about, which spends the item's budget exactly as it always did, and
the next scheduling pass carries that decision out — or `yoyo triage rerun` or
`yoyo triage repair` fires it now — under every condition either already asks:
the intake hold, the stoppage being over, the item being one a run may start on,
a free developer slot. Crossing a cap and spending it are two decisions and stay
two.

**These budgets are per machine unless team mode is on.** With team mode off,
the count on one machine is the whole count. With team mode on, every spend is a
record in the shared records reference, the count a spend is held to is the
count across every factory, only the factory holding the item's claim spends, and
a spend that cannot be pushed to the shared remote is not made and is not charged.
So a cap of one is a cap of one for the team, and a factory that takes over an
item starts from what the earlier one spent. Each factory still applies its own
configured caps to that shared count. See
[`docs/team-mode-scope.md`](team-mode-scope.md#a-recorded-gap-per-item-budgets-are-per-machine)
and section 8 of
[the design for working alongside other contributors](designs/working-alongside-other-contributors.md#8-each-items-budgets-across-machines).

#### A crossing the development manager takes himself

**The development manager may cross a cap that refused him, far enough for the
one decision it refused, five times per item, and only with the reason
recorded.** Every override recorded in
the week to 2026-09-06 was granted, most of them within minutes of the escalation
that asked for it, under the operator's own standing direction — so the operator
step was latency rather than judgement. What replaced it keeps the judgement and
removes the wait: he crosses the cap, and the operator reads about it.

He records it as a triage decision like any other, naming the budget the refusal
named:

```json
{"action":"triage","id":"yoyodyne-ifd.143","run":"run-…","decision":"cross","budget":"review round","reason":"the change was right and the ground moved under it"}
```

**Three things bound it, and they are what the operator delegated it on.**

- **Exactly the ceiling the refusal named.** The crossing raises that one budget
  to one more than the item has spent against it, which is the figure the refusal
  already quotes as permitting the decision. It is measured from the spend rather
  than from the ceiling, and the two differ on every item that is past its cap
  rather than level with it — rounds are counted whatever a cap says, so the "6
  spent … at or past the cap of 4" above is an ordinary state, and a crossing that
  stepped from the ceiling would move it to 5, meet the same refusal, and cost him
  another crossing and you another message for every round of the gap. The
  merge re-arm is bounded per publication, and a crossing names no publication:
  it steps from the most any publication of the item has had — which is the one
  that refused, whenever any did — and the ceiling it raises is the one every
  publication of the item is held to. An
  unbounded raise, a cleared budget, and any ceiling beyond the one that permits
  the decision are operator acts and are refused to him.
- **Five per item.** A sixth crossing of the same item is refused, naming the
  Lead Product Manager as the one who decides past it: the development manager
  escalates the item to her. The crossings are counted across every budget
  together: what is bounded is how often he may decide the item deserves more
  room.
- **Five more from the Lead Product Manager, and never past ten.** Past the
  development manager's five, whether the item is worth more spending is the
  Lead Product Manager's judgment. She grants a raise from her own conversation
  with the `grant` action, naming the item, the cap, and her reason; each grant
  is the same size as one of his crossings, and she may grant five for one item.
  The harness carries a grant out as she records it, with nobody typing
  anything, and tells you afterwards in the channel. Each grant records what the
  item's runs have cost so far, priced from the same run records `yoyo cost`
  reads, on the item's triage record and its note, and the message you get
  states that cost; a grant whose item's cost cannot be read is refused and
  nothing is recorded. A grant is refused while the development manager still
  has crossings of his own, and any raise by either
  role is refused once the item has ten in all, saying that ten is the limit no
  role may pass: the item is then rewritten or split, or closed. Your own
  `yoyo triage override` is not counted against either bound.
- **A justification, always.** A crossing carrying no reason is refused outright.
  The reason is recorded on the item beside the cap and the crossing number, and
  it is reported to the operator in the channel at the moment of the crossing.

**The channel message is the veto.** A crossing applies from the moment it is
recorded, so nothing waits for the operator's answer — what keeps their say is
that they are told at once, at `warning` severity, with the item, the cap, which
crossing of the five it was, and the reason. Disagreeing means undoing the work it
bought, not withholding permission. A crossing that reached nobody would be the
delegation without the condition it was granted under.

`yoyo status <beads-id>` lists each recorded crossing and grant beside the
operator's own overrides, and says how many of the item's five are spent; a
grant is labelled `raise granted by the Lead Product Manager`, with a line under
it saying how many of her five are spent:

```text
  cap crossed on delegated authority: raised the review round cap to 5, crossed by the development manager on delegated authority at 2026-09-06T09:00:00Z: the change was right and the ground moved under it
  1 of 5 cap crossing(s) the development manager may take herself are recorded; past those the Lead Product Manager may grant 5 more, and no role raises the item past 10 in all
```

**It carries nothing out and buys nothing.** A crossing spends none of the
budgets: it moves one cap, and the decision it makes recordable is still a
decision he records afterwards, refused by everything it was always refused by.

## Merge and removal semantics

These describe how a project that uses `extends` combines with the bundle
beneath it. A configuration `init` wrote has no layer beneath it, so it is read
as written: an agent is present because it is in the file, and absent because it
is not.

- A field a layer does not mention is **inherited** from the layer beneath it.
- A field a layer does mention **replaces** the inherited value. This includes an
  explicit zero, such as `repair_attempts_before_replan: 0`.
- `checks` is replaced as a whole list rather than concatenated. Checks gate
  integration, and a silently merged list is not the gate either layer described.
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
  [`machine.yaml`](#where-the-harness-keeps-its-state-state_root);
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
- an `execution.factory_stall_after` that is negative, which describes no
  limit anybody could mean; zero reads the two-hour default;
- an `execution.merge_queue_step_overdue_after` that is negative, which
  describes no bound anybody could mean; zero reads the two-hour default;
- an `execution.merge_queue_code_batch` that is not a whole number from 1 to 8;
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
  repository](#keeping-the-intent-outside-the-repository-too) exists to keep
  everything of Yoyodyne's out of it;
- a `product.shipped_documentation` entry that is empty, absolute, climbs out of
  the repository, or is not a Markdown file, since every entry is read into the
  Lead Product Manager's context as a description of what the product ships;
- a program manager's `remit` path that fails any of the persona rules below, in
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
  [role definition](#protected-role-definitions), which is how a typo in an
  agents block is caught: the message names what was written and lists what could
  have been meant. Adding a shipped role is a change to the harness, not to this
  file;
- an agent whose `role` names a role definition nobody has activated, one
  amended since its latest activation, or one whose file has moved since — refused
  by every command that reads or runs agents rather than by `yoyo role`;
- a [role definition](#protected-role-definitions) with no single shipped base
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
  [Provider plugins](provider-plugins.md#capability-validation) describes how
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
  `keychain`, or `file`, an entry under `services.dashboard.allowed_hosts` that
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

## Provider accounts

`accounts` is the provider accounts this project runs its agents under, keyed by
the alias each one is known by here. One is the ordinary case:

```yaml
accounts:
  default:
    description: the Claude subscription this machine is signed in to

agents:
  developer:
    role: developer
    backend: claude-code
    model: opus
    account: default
```

The whole mapping is optional. A project that names none runs under the alias
`default`, every agent is assigned to it, and nothing about a single-account
project has to be written down for its runs to say what they ran under.

**An entry names an account and never a credential.** There is deliberately no
key here that holds a secret or a path: authentication is the provider's own and
lives on this machine, and the alias is what everything else refers to. Every run
record and every surface that reports one names the account it ran under — `yoyo
status` says it, and so does the message that opens a run's Slack thread.

**A project with one account authenticates where this machine already is**,
whatever that account is called. Nothing about a single-account project changes
because pooling exists: `claude` reads the home it always read, and the alias is
still only a name for the record.

**Under a pool, where an alias authenticates follows from the alias.** `default`
stays the machine's own home. Every other alias has a provider home of its own,
at `<state root>/accounts/<alias>`, which the harness sets that provider's home
variable to when it invokes under that account — `CLAUDE_CONFIG_DIR` for Claude
Code, `CODEX_HOME` for Codex. That is one rule, and the harness, `yoyo doctor`,
and `bin/yoyo-account` all read it the same way. It is a rule rather than a
setting because this file is versioned with the repository, and a directory
belonging to one machine has no business in it.

**An account names the provider whose authentication its home holds.** A
provider home is one provider's: an invocation pointed at another provider's home
authenticates as nobody and is refused. So an account that is not Claude Code's
says so:

```yaml
accounts:
  default:
    description: the Claude subscription this machine is signed in to
  on-codex:
    description: the ChatGPT subscription
    provider: codex
```

`provider` is optional, and what leaving it out means depends on whether the
account has a home of its own:

- An account that authenticates **where the machine does** — a project's single
  account, and the `default` alias under a pool — serves whichever provider is
  asking, because each provider reads its own home there. This is every project
  that pools nothing, and nothing about provider-scoped accounts reaches one.
- An account with a **home of its own** under the state root is a Claude Code
  home when it says nothing, because that is what every one of them is:
  `bin/yoyo-account` makes them with `CLAUDE_CONFIG_DIR=… claude auth login`, and
  so does the login `yoyo doctor` hands back. A pool of Codex accounts states
  `provider: codex` on them.

Two providers reached by one adapter — Claude Code and a [declared
provider](provider-plugins.md) whose `adapter` is `claude-code` — authenticate in
the same shape of home, so an account holding either serves both.

**An account that cannot sign an agent's provider in is refused before anything
is claimed.** A run is served by an account that holds its developer's provider,
and a pool that holds none for it refuses at the point the account would have
been chosen — before a work item is claimed and before a worktree is cut — naming
what each account holds. The same project is refused when its configuration is
read, so the ordinary way to meet this is an edit rather than a run. In a mixed
pool the rotation simply skips the accounts of other providers, which is what
lets one pool serve a Claude Code developer and a Codex one.

`yoyo doctor` asks each account about its own provider: a Codex account is asked
by `codex` whether it is signed in, in `CODEX_HOME`, and the login it hands back
is that provider's own.

The consequence worth knowing is at the moment you declare the second account,
not before it. A project whose single account was aliased `work` was
authenticating in this machine's home; adding a second account gives `work` a
home of its own, which nobody has signed in to yet. `yoyo doctor` reports it as
`account:work` with the exact login to run, and `bin/yoyo-account` is the other
way to settle it. Aliasing the account you are already signed in as `default`
avoids the step entirely.

### Pooling work across several accounts

A second entry pools the work:

```yaml
accounts:
  default:
    description: the account this machine was signed in with
  second:
    description: the other subscription
    pool: active
    weekly_budget_usd: 100
  spare:
    pool: reserved
```

- **`provider`** is whose authentication this account's home holds, and defaults
  as [above](#provider-accounts): the machine's own home serves whichever
  provider asks, and a home of its own is Claude Code's unless the entry says
  otherwise. An account of another provider is skipped by the rotation for an
  agent it could not sign in, rather than handed a run that would die
  unauthenticated.
- **`pool`** is `active` or `reserved`, and defaults to `active`. The active
  accounts are round-robined, one account per run; a reserved one is served from
  only when no active account can be. A mapping whose every account is reserved
  is refused, because a pool with an empty active half is one every run falls out
  of.
- **`weekly_budget_usd`** is optional. It stands an account down once **this
  product's** runs that named it have cost that much over the seven days behind
  now, read from what those runs actually cost rather than from a price table.
  The scope is worth knowing: the figure comes from this product's run records,
  so two Yoyodyne products on one machine sharing a subscription each bound it
  separately and the account can be spent to twice the stated figure. Budget for
  the product rather than for the subscription, or state the budget in only one
  of them. Leaving it out is unbudgeted on purpose: spend on that account until
  the provider's own limit stops us.

  Writing `weekly_budget_usd: 0` is not the same as leaving it out, and means
  what it reads as — nothing may be spent on this account — so it is how an
  account is stood down while it stays in the mapping and keeps its login. A
  negative budget is refused, because it says nothing the zero does not say more
  plainly.
- **`billing`** is how the account is paid for: `api_key` (per token at the
  provider's API prices), `subscription`, or `credits` (purchased credits), and
  `not_recorded` where it is left out. It is the one place the harness learns
  this, and it is never inferred from a model or a provider. It decides what a
  cost the harness works out for a call the provider did not price is: on an
  `api_key` account it is an estimate of money spent; on a `subscription` or
  `credits` account it is what the same use would cost at API prices, shown as
  a comparison and never as money spent, with credits shown apart where the rate
  data prices them; and on an account that does not say, the cost is shown as
  unknown. A provider's own reported cost is shown as reported whatever this
  says. Any account may carry it, including a single `default` one. See
  [the provider usage and cost design](designs/provider-usage-and-cost.md).

**The rotation's cursor is the run records.** Each run already writes down the
account it spent, so the pool takes the first active alias after the one the last
run recorded. Nothing else is kept, which is why the rotation survives a crash, a
second process, and a machine that was off for a week.

The cursor is read when a run starts and written when that run's record is
reserved, and those are one step. A start holds the pool's rotation lease across
both, so runs beginning in the same moment queue for the choosing and are served
by different accounts rather than all by the same one — which is the case pooling
exists for. The lease is a file lock in the run state directory, held for the
choosing alone and dropped the moment the record exists, so a start whose process
dies leaves nothing for anybody to clear. A start that never reaches the front of
that queue within two minutes is refused rather than held forever.

The lease is only taken by a project with more than one account. A project with
one account is not rotating anything and starts exactly as it did before pooling
existed.

**A run is affined to the account it started on.** The account is chosen once,
before the work item is claimed, and recorded on the run. Every invocation that
run goes on to make — each repair attempt, the review of the change, and anything
a later process resumes — reads the alias back off the record. A run that moved
between accounts mid-flight would leave half its spend on one subscription and
half on another with nothing saying so.

**Conversations sit still while runs rotate.** A conversation belongs to its
agent and lasts for weeks, so it is held under the account that agent's entry
names, or under the first active account where it names none. An agent that moved
between accounts each turn would have no provider session left to resume.

**A per-agent `account` governs that agent's own invocations, not the runs it
serves.** Under a pool the split is by what the invocation belongs to rather than
by which role makes it: a conversation, an exchange round, and a branch review
belong to their agent and are made under the account that agent's entry names, or
under the first active account where it names none. A run belongs to the work
item, so it is served by the rotation whichever agent's entry the developer and
reviewer invocations came from.

That is deliberate rather than an omission. `yoyo init` writes `account: default`
onto every agent it generates, so honouring the per-agent entry for runs would
mean that adding a second account to a project the harness scaffolded rotated
nothing at all — pooling would read as configured and do nothing, which is the
one failure that looks exactly like success. Taking an account out of the
rotation is what `pool: reserved` is for, and standing one down is what
`weekly_budget_usd` is for.

**A pool with nothing left to spend refuses before it claims anything.** When
every account is over its weekly budget, the run is refused at the point the
account would have been chosen — before a work item is claimed and before a
worktree is cut — and the refusal names what each account has spent against what
it was budgeted. A pool holding no account for the developer's provider is
refused in the same place and reads as the different fact it is: nothing is
exhausted, and no amount of waiting makes one of those accounts able to sign this
agent in.

**Setting the second account up** is [the multi-account quick
start](multi-account-quickstart.md), and `bin/yoyo-account`
asks the questions and runs the login. `yoyo doctor` then reports each configured
alias by name — `account:second` — saying which provider's authentication it
holds, whether it is authenticated, and which half of the pool it is in.
`bin/yoyo-account` signs an account in with Claude Code; an account on another
provider is signed in with that provider's own login, which the diagnosis prints.

## Operators

`operators` is the humans this project recognizes. Each entry binds one person's
identifier namespaces and says what that person may do:

```yaml
operators:
  mason:
    git_email: mason@example.com
    forge_account: mason-bryant
    slack_member_id: U0123456789
    grants:
      - own-intent
      - direct-work
  jordan:
    git_email: jordan@example.com
    forge_account: jordan-q
    grants:
      - direct-work
```

The whole mapping is optional, and a project that names nobody recognizes
nobody — which is every project until it names somebody, and is closed rather
than open. `yoyo init` writes an example of it commented out, beside the
[`slack`](#reporting-to-slack) block, so a generated file shows what an entry
looks like without recognizing anybody.

It is **top level rather than under any one surface**, because a human is known
by more than one. An act carries an identifier and never a person: a commit
carries an address, a push carries a forge account, a thread reply carries a
member id. Binding all three to one entry is what lets an authority check
resolve whichever namespace the act arrived through to the same person and then
ask what that person may do. Filing the whole thing under `slack` would have
made the Slack id the identity and the other two an afterthought.

**No new identity machinery, deliberately.** Git and Dolt authorship are the
assertion — the address on a commit is what the author says about themselves —
and the forge's push authentication is the proof, at the one boundary that is
shared. This mapping adds the join between namespaces that otherwise have
nothing to do with each other; it does not add a login.

Each key is a short name for a person, in the same shape as an agent name
(`mason`, `jordan-q`). Every field under it is optional except that at least one
namespace has to be bound: a human bound to nothing is authority attached to
nobody, since no act can arrive carrying an identifier that reaches them.

- `git_email` — the address their commits and tracker writes are authored with.
- `forge_account` — their account on the remote the project publishes to.
- `slack_member_id` — their member id in the reporting workspace, from their
  profile → "Copy member ID". It is identity rather than a secret, which is why
  it is checked in here with the rest.
- `dashboard_token` — where their own dashboard token is kept, `keychain` (the
  item `yoyo-dashboard.<product id>.<name>` under the account `yoyo`) or `file`
  (`<state root>/projects/<product id>/state/dashboard.<name>.token`, which the
  dashboard creates with a fresh token, readable by the user the harness runs
  as alone, where it is not there, and never replaces where it is). It names
  a store and never holds the token. A dashboard tab signed in with that token
  is this person, which is what lets [the page take their own approve and
  decline](operations.md#deciding-from-the-page); the dashboard's shared token resolves to nobody. A running
  dashboard reads the operators and their tokens again every ten seconds, so a
  person bound, or a token stored, changed, or removed, is applied without
  restarting it. For now only the
  operator — the one human holding `own-intent` — may bind one; a
  `dashboard_token` on anybody else's entry is refused when the configuration
  loads.

Addresses and forge accounts are matched without regard to case, because they
are case-insensitive where they live; a member id is matched exactly, because it
is an opaque id the workspace issued rather than something a person types. One
identifier may be bound by one human: an identifier that resolves to two people
resolves to neither, so it is refused when the configuration loads.

`grants` is what the human may do, whichever namespace they arrive through, and
it defaults to empty. Recognizing somebody and authorizing them are two
decisions, so an entry with no grants records who a person is without giving
them anything — which is also how you take authority back without forgetting the
person.

| grant | what it is |
| --- | --- |
| `own-intent` | stating and approving what the product is for: the brief, the goals, and the non-goals. **At most one human may hold it** — several people amending goals concurrently is conflict machinery nobody has designed. |
| `direct-work` | steering work already in flight: the directives that reach a run, the thread replies the Slack sink acts on, and the decisions it asks for directly when the line has stopped. |
| `decide-amendments` | deciding a change proposed to a document from the dashboard. A change to a document the Lead Product Manager owns needs `own-intent` beside it. `yoyo amendment` at a terminal carries no identifier to check it against. |

**Grants are checked in two places, and it is worth being exact about which.**
The Slack sink's allow-list is derived from the `direct-work` holders who bound a
member id, so a thread reply is acted on or refused by asking this mapping who
sent it. And the dashboard resolves a tab to the person whose own
`dashboard_token` it presents, and approves or declines from the page only for
a person holding `own-intent` — for a document or proposed work — or
`decide-amendments`, with `own-intent` beside it for a change to a document the
Lead Product Manager owns. Those are the two acts that carry something the
harness can resolve to a person: a member id the workspace put on the message,
and a token the person stored.

**At a terminal `own-intent` is checked by nothing, and `by: operator` proves
only that a command was run.** A terminal carries no identifier at all, so `yoyo artifact
approve` records `by: operator` on the strength of whoever ran it, and so do
`yoyo amendment approve`, `yoyo directive record`, and the `--by` on `yoyo triage
override`, which is a string somebody types. Nothing in any of those records
distinguishes the operator from anything else with a shell. Read an `own-intent`
grant as this project's record of who owns intent — which is what refuses a
second holder when the configuration loads, and what a person auditing the
mapping reads — rather than as a gate an act passes through.

**What keeps an agent out of the goals is two enforcements that do not depend on
the signature.** (The one item the harness admits on its own account — the bug
a [red landing](#where-the-whole-suite-runs) files — is the harness's act and
not an agent's, and it reaches the queue and never the goals.) A conversation
runs under adapter-enforced read-only access: Claude Code refuses tools, and
Codex permits inspection while denying writes, tool network access, and external
integrations. A run's change is compared
against the [protected paths](#protected-paths-in-a-developers-change) before any
check runs and before any reviewer sees it, so an approval a developer wrote is
refused with the rest of the diff and never reaches the repository the goals are
read from. [What reaches the queue](#what-reaches-the-queue) rests on those two
rather than on who an approval says gave it, which is what
`internal/chat/admission.go` says in its own words. If either is ever loosened,
this is what was resting on them.

At a terminal, making an approval name the resolved human, and refusing one
from anybody who does not hold `own-intent`, was proposed and is not built. The
dashboard refuses a person without the grant, and records what it decides as
the operator's, exactly as the terminal's verb does. The proposal was in an
early team-mode draft that was never adopted;
[the design that replaced it](designs/working-alongside-other-contributors.md#the-five-gaps-team-mode-named)
takes the forge account as a person's identity and establishes no proof of who
an operator is beyond it.

## Reporting to Slack

`yoyo slack` reports what the harness is doing into a Slack channel: one thread
per work item, one message per milestone, and every report an agent filed at the
severity it was filed under. The project says where to report and what each
speaker looks like; nothing else about reporting is configurable here.

```yaml
slack:
  enabled: true
  channel: C0123456789   # a channel id, or a #name
```

The whole block is optional, and a project that omits it reports nothing — which
is every project until it opts in. `channel` takes a channel id or a name;
an id is worth preferring because renaming the channel does not break it.

**`yoyo init` writes it commented out**, together with the
[`operators`](#operators) example beside it, so the generated file shows the
shape and says the capability exists rather than leaving both to be found in
[`docs/guides/slack/slack-setup.md`](guides/slack/slack-setup.md). Deleting the leading `# ` from each
line is the whole of turning it on; `yoyo setup` does the same edit for you, and
replaces the commented example rather than writing a second block under it.

### Avatars

Each speaker posts under its own name and picture, and the picture is the
project's to choose:

```yaml
slack:
  enabled: true
  channel: C0123456789
  avatars:
    harness: ":gear:"
    developer: ":ship-it:"                              # a custom emoji works
    reviewer: https://example.com/faces/reviewer.png
```

Keys are roles — `product-manager`, `architect`, `development-manager`,
`developer`, `reviewer`, `program-manager` — or `harness` for what no persona did. A value is
either an **emoji shortcode**, including a custom emoji this workspace added
itself, or the **https URL of an image** Slack fetches. Both shapes need the
`chat:write.customize` scope the [app manifest](slack/manifest.yaml) already
declares, so neither costs a reinstall.

The mapping is optional and so is every entry in it. A speaker with no entry
keeps the avatar the harness ships, so naming one persona's picture does not
blank the rest. An avatar that is neither shape is refused when the
configuration loads, whether or not reporting is switched on — Slack accepts an
unknown shortcode or an unreachable image without complaint and quietly shows
the app's own icon, so nothing downstream would ever say so.

Entries **merge across layers** rather than replacing each other, the way agents
do: a project that extends a bundle and changes the developer's picture keeps
every other one it inherited.

**Only the picture is configurable.** The name a message appears under, and
whose account it is, are not here and are not meant to be — who speaks is a
claim about who did the work, and a project that could rewrite it could
attribute a promotion to a developer. The avatar carries none of that:
everything it distinguishes is already distinguished by the name beside it and
the voice below it, so a reader whose client renders no picture loses nothing.

**Every name says which product it speaks for**, from
[`product.id`](#layout): `Development Manager (yoyodyne)`,
`Yoyodyne (yoyodyne)`, and a project that configured a second agent for a role
reads `Developer (opus) (yoyodyne)` — the product is last on every name, in the
same shape, for every speaker including the harness. It is applied by the voice
layer from the id the configuration already carries, never authored per message
and not configurable beside the avatars, because it is a fact about which
harness is talking rather than a claim about who did the work. An operator with
two products in development is running two harnesses, and where both are read in
one channel this is the only thing a message carries that tells them apart.

**Who may steer the harness from a thread is not configured here.** The
allow-list is derived from [`operators`](#operators): the humans granted
`direct-work` who have bound a `slack_member_id`, and nobody else. It is a
derivation rather than a second list because a list maintained beside those
grants is a list that disagrees with them — silently, and about authority. A
human granted `direct-work` who has bound no member id simply is not on it: they
hold the authority, and Slack is not a boundary they can reach it through.

An instruction from somebody on that list is recorded as a directive against the
item whose thread it was said in, and reaches the work exactly as one typed at a
terminal does; a question from them is answered by the Lead Product Manager in the
same thread and recorded as nothing. The same list is who the sink asks, each in
a direct message, when the line has stopped over ready work, and whose reply in
that thread is recorded as the decision — see
[deciding a stopped line from a direct message](guides/slack/slack-steering.md#deciding-a-stopped-line-from-a-direct-message). A reply from a human this mapping names who is not on it is
answered in the thread saying it was not acted on, naming the grant they are
missing — visibly, because a channel that silently ignores some people looks
broken rather than closed. What a reply may say is in
[`docs/guides/slack/slack-steering.md`](guides/slack/slack-steering.md#steering-the-work-from-a-thread).

**Somebody the mapping does not name at all gets a different answer**, and gets
it once: *I don't know you. Please reach out to … if you need something*, with
the humans this mapping names filling in the gap — by the names it files them
under, rather than as Slack mentions, so telling one stranger who to ask does not
notify everybody. It is said at most once per thread — in a thread this sink
opened, or under the message that @-mentioned the app — and everything the same
person says after it in that thread is written to the sink's log and answered
with nothing, so an unknown user cannot make the app talk by repeating
themselves. A project whose mapping names nobody has drawn no boundary and has
nobody to name as a contact, so it says this to nobody.

An earlier shape put this list under `slack` as `slack.operators`. It is gone,
and a file that still carries it is refused when the configuration loads, with a
message naming the entry to write instead.

**The credentials are not here and must never be.** The sink reads
`SLACK_BOT_TOKEN` and `SLACK_APP_TOKEN` from its own process environment and
from nowhere else: never from this file, never from a work item, never from a
prompt. That is what keeps the boundary structural rather than behavioral — one
separate process posts, and the harness builds every run's environment from an
allowlist rather than handing down its own, so no run process, and therefore no
agent's subprocess tree, has a Slack token in its environment at all, even on a
machine where the pair is exported in a shell profile. The Git commands the
harness runs itself are held to the same rule, and for a reason of their own —
a Git hook is a program the repository supplies and the harness executes; see
[the environment the harness's own Git and forge commands run
in](#the-environment-the-harnesss-own-git-and-forge-commands-run-in). What such an export does
still cost is the harness's own process and the sink: they are read from a
store only the sink's own launch looks at, under names that carry the product —
`yoyo-slack-bot.<product id>` and `yoyo-slack-app.<product id>`. The product is
in the name because a machine running more than one harness has more than one
pair, and a sink launched from a shell holding the wrong one connects,
authenticates, and posts this project's work into another project's channel.
`yoyo doctor` asks whether this project's pair is stored, and whether the sink
that is running was launched with it; [`docs/guides/slack/slack-setup.md`](guides/slack/slack-setup.md#5-store-the-two-tokens-under-this-projects-names)
has the launcher.

Reporting is an observation and never a gate: a workspace that is down, slow, or
misconfigured changes nothing about any run. [`docs/guides/slack/slack-setup.md`](guides/slack/slack-setup.md)
takes a workspace from nothing to live reporting, and the app manifest it asks
for is checked in beside it.

## Services

Slack, the dashboard, the scheduler, and the maintenance pass are parts of one
product rather than independent small tools, and `services` is where a product
declares which of them it runs. It is the
[management-and-supervision design's](designs/management-and-supervision.md)
supervision tree written down: one supervisor per product, and these are its
children, started together by
[`yoyo start`](operations.md#starting-the-product-and-stopping-it) and stopped
together by `yoyo stop`.

```yaml
services:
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
```

**Every service is present whether or not a project mentions it.** The section is
the product's shape rather than a list a project appends to: a service a file
leaves out is at its harness default, and `yoyo config show --origins` names
`harness-default` for each value the file did not write. `yoyo init` writes the
whole section, live rather than commented, so a generated file shows every part
there is and the state each starts in. The four names are the four the product
has; a fifth is refused when the file loads, and the refusal names the four.

| Service | What it is | Default |
| --- | --- | --- |
| `slack` | the reporting sink, the `yoyo slack` process that holds this product's two tokens | off |
| `dashboard` | the read model served to a browser, which also takes the operator's own approve, decline, and ask from a person's own token ([deciding from the page](operations.md#deciding-from-the-page)) | off |
| `scheduler` | the watch loop — `yoyo work --watch` — that reads the queue and starts what is ready | on |
| `maintenance` | the periodic pass that keeps the installation converged: reconciling interrupted runs, catching the checkout up, restarting what stopped | on |

The two that are on need nothing that is not already in the file: they are the
harness's own loop and its self-maintenance, and a product started with neither
starts nothing. The two that are off each need something arranged outside it
first — Slack a workspace, an app, and two stored tokens; the dashboard a port
somebody means to open — and each is switched on by the operator who arranged
it, as reporting itself is.

**The section declares and never widens.** There is no key here for a
capability, a tool, an account, or an authority. A part started from this
section holds exactly what it holds when started by hand: the sink still reads
its tokens from the store only its own launch looks at, the dashboard still
refuses every request without its bearer token, the scheduler still passes every
gate a `yoyo work --watch` you started yourself would pass.

**`services.slack` requires reporting to be on.** A sink started for a project
whose [`slack`](#reporting-to-slack) section is off reads a stream and then
discovers it has nowhere to post, so enabling the service over reporting that is
off is refused when the file loads, naming both ways out. Whether the two tokens
are actually stored cannot be read from the file; `yoyo doctor` asks, under
`service:slack`, and a service enabled with its tokens missing is a warning
carrying the command that stores them — the same command its `slack-secrets`
finding carries, because both are one question asked of one keychain.

### Saying when the factory has stalled

The supervisor reads, once a minute, whether the factory as a whole has
stopped: **no work pulled and no recurring pass succeeding for longer than
`execution.factory_stall_after`** (two hours by default), while passes are
still being attempted. It reads the run records and the sweep log and nothing
else — no tracker, no provider — so it still answers when the tracker is what
stopped everything, and it runs in the supervisor rather than in the watch
because the watch's passes are the ones a stall means are failing.

```yaml
execution:
  factory_stall_after: 2h   # the default
```

When a stall begins the harness files a critical report in its own voice,
naming how long nothing has happened, when work was last pulled and a pass
last succeeded, and what each recurring task's latest attempt failed on. The
report goes into the pile every report goes into, so it is put in front of the
operator wherever critical reports reach them and delivered to the Lead Product
Manager as a turn of its own. It is filed once per stall: the stall is recorded
in `factory-stalls.jsonl` under the product's state directory, and readings
that agree with a standing stall write nothing. The first pull or successful
pass closes it and files a note saying what cleared it. While it stands,
`yoyo status` names it on the attention line as the harness's move.

A pass counts as successful when it took a turn and the role gave an account
of it. The operator's pause is never a stall, and neither is a product whose
recurring tasks are switched off over an empty queue: with no pass attempted
there is nothing failing to report. The harness's own passes, the maintenance
pass and the build cache trim, wake no role and are not counted as attempts.

Only a pull or a successful pass that started after the stall began closes
it. Pausing the harness during a stall, raising the limit past it, or a sweep
log that no longer holds the failures each stop the reading calling it a stall,
but none of them is a recovery: the record stays open, no note is filed, and
when the pause lifts the same stall is still the one standing rather than a
new one reported again. While the pause is on, `yoyo status` names the pause
rather than the stall.

### The dashboard's entry

The dashboard is the one service with more to say than a switch, because it
listens. Its entry is the
[observability-and-dashboard design's](designs/observability-and-dashboard.md#web-security-the-repositorys-web-service-conventions-established-here)
web-security conventions made configuration:

- **`port`** is the TCP port it serves on, a fixed number rather than one the
  operating system chooses, because a supervised child that came up on a
  different port after every restart is one nobody can bookmark or reach from
  another device. It must be between 1 and 65535; `8765` is the default, the
  same port the operations guide has used as its example of one worth
  bookmarking.
- **`bind`** is the address the product's dashboard listens on, as an IP
  literal, and it must be a loopback address: the dashboard listens only on
  this machine. `127.0.0.1` is the default — the IPv4 loopback address by
  number rather than as `localhost`, which on some machines resolves to the
  IPv6 loopback first — and `::1` is the other address most machines have. An
  address that is not loopback, an interface address or a wildcard, loads,
  and the dashboard refuses it: the supervisor starts no dashboard on it and
  says why on `yoyo status` and `yoyo doctor`. A change to it is applied by the
  supervisor replacing the dashboard, as a change to `port` is. A dashboard
  started by hand binds `127.0.0.1` whatever this says.
- **`allowed_hosts`** are the names, beyond the bound address itself, a request
  to the product's dashboard may carry as its Host and Origin — a name in
  `/etc/hosts` that points at the loopback address, say. Empty is the bound
  address alone, with `localhost` beside it. Each entry is a host name or an IP
  address written without a scheme, a port, or a path, because a request's
  Host header is compared against it with the dashboard's port added, and an
  entry with a port in it would match nothing a browser sends. The list is
  replaced wholesale rather than merged, as `checks` is. The running dashboard
  reads it again every ten seconds, so a name added or taken out is answered or
  refused with no restart. A dashboard started by hand answers to `127.0.0.1`
  and `localhost` alone.
- **`token`** is where the bearer token every request has to carry comes from.
  A change to which source it names is applied by the supervisor replacing the
  dashboard; a change to the token inside the store is read by the running
  dashboard every ten seconds, and a token taken out of its store is refused
  until it is stored again.
  It is a reference and never the token: this file is committed, and a secret
  in it would be a secret in the repository. `generated` is the default and the
  loopback arrangement — a token made at each start and printed once where you
  can read it. `keychain` and `file` are the two stores the Slack tokens already
  use, under names that carry the product: the keychain item
  `yoyo-dashboard.<product id>` under the account `yoyo`, or the file
  `<state root>/projects/<product id>/state/dashboard.token`. `yoyo dashboard`
  reads the one named and serves under it, printing where it was read from
  and never the value, so a stored token outlives a restart; a store that does
  not hold it refuses to start with the command that stores it.
- **`hide_summary`**, when `true`, leaves the Summary section that opens the
  page off it entirely, and the other sections keep their order; unset or
  `false`, the page shows it. It hides the section only: `/api/summary` still
  answers and `yoyo status` still opens with the same summary. A change to it is
  applied by the supervisor replacing the dashboard.
- **`editor`** is the editor the Design Documents page's Open links open a
  document in: `vscode`, the default, or `cursor`. The link opens the harness's
  own copy of the documents as the target branch holds them, kept under the
  state root and refreshed when the branch moves, never the project's checkout.
  The page reads the setting on every reading, so a change needs no restart.

**A bind outside loopback with a generated token is refused when the file
loads**, with the reason, because a token printed to this terminal is exactly
what another device cannot read. With a stored token such a bind loads, and the
dashboard refuses to listen on it, since it listens only on this machine.
Every other rule holds at every address: the token is required on every
request, Host and Origin are checked against the bound address and the allowed
hosts, and the shared token reads and never acts. The shared token acts on nothing at
any address: the only acts the page takes are [the operator's own approve,
decline, and ask](operations.md#deciding-from-the-page), and each still needs
a person's own bound token and the grant the decision needs, wherever the page
is reached from. Transport is plain HTTP in V1, so the opt-in is for a network
you trust.

`yoyo doctor` reports the dashboard under `service:dashboard`: off, on with a
generated token, or on with a supplied token that it looks for in the store the
entry names — the keychain item by name, the file by its existence and mode —
without ever reading the token. A supplied token that is not there is a warning
carrying the command that stores it.

It reports Node separately, under `node`, and asks about it whether or not the
service is enabled — what it goes by is the repository carrying
`internal/dashboard/testdata/render.js`, which is what says a product ships the
dashboard at all. The page is drawn by a script only Node can run, so a machine
without Node produces none of the page's evidence and its render check fails
there: an absence is a problem carrying the install command, an absence that
`YOYODYNE_NODE_UNAVAILABLE` declares is a warning quoting the declaration, and
every product that ships no dashboard is asked nothing. Nothing in the harness
sets that variable — it is set by whoever built an environment deliberately
without Node, so a declared absence is a decision somebody made rather than a
tool nobody installed.
[Working on yoyo itself](developing-yoyo.md#what-a-checkout-needs-besides-go)
names Node as the development dependency this is about.

**[`yoyo start`](operations.md#starting-the-product-and-stopping-it) is what
acts on this section.** It starts the product's supervisor, which reads the
section and starts every enabled part: the Slack sink as `yoyo slack ensure`
starts it, the dashboard as `yoyo dashboard` on this entry's `port`, and the
scheduler as `yoyo work --watch` under its own watch lease
([the dashboard under the product](operations.md#the-dashboard-under-the-product)
says how the dashboard is confirmed, where its token is, and which of these
settings it applies while it runs). The product's dashboard listens on this
entry's `bind` and answers to its `allowed_hosts`; one started by hand binds
`127.0.0.1` and reads neither. `token` it reads whether or not the entry is
enabled, so that
[a stored token outlives a restart](operations.md#watching-from-a-browser-the-dashboard).
Declaring the whole section now is what lets that command and the resident that
starts with the machine read one statement rather than two.

**The maintenance pass is the supervisor's own**, not a process it starts:
every `services.maintenance.every` — ten minutes by default, a minute at the
shortest, measured from the last pass as a recurring task's cadence is — it
runs `yoyo reconcile`, answers the restart requests program managers made, and
takes up a build deployed over the supervisor, restarting nothing while the
provider cannot be reached or is not logged in. Each pass is recorded in the
sweep log under the name `maintenance`, which is why a
[recurring task](#recurring-tasks) may not take that name.
[The maintenance pass](operations.md#the-supervisors-maintenance-pass) says what
each step does and what it never does. With the part off, `yoyo reconcile` is
yours to schedule.

**The pass also cleans up the work tracker's store** in the primary checkout,
under `services.maintenance.tracker_cleanup`. A cleanup is due once the store
has grown `grown_megabytes` (128 by default, between 1 and 16384) since the
last cleanup left it, or `every` (a day by default, an hour at the shortest)
has passed since then, whichever is first. The growth is measured from what
the last cleanup left rather than as a size the store may not pass, because a
cleanup keeps the whole history, and a store whose history alone outgrew a
fixed size would be cleaned up on every pass and shrink by nothing. A store
past `tracker_limits.store_megabytes` is cleaned up every four hours as well,
and a due cleanup that has waited an hour for other processes to let the
store go starts beside them, so a store past its bound is cleaned up within
six hours however busy the developer slots keep it; neither is a setting.
`max_hold` (15 seconds by default, between one second and 20) is the longest
one cleanup holds the store; every tracker call waits behind it, so it is
stopped when this runs out and the next pass finishes the work, and its
ceiling leaves a call that arrives the moment a cleanup starts most of its own
time limit (two minutes) to answer in. Each bound is read on its own, so a
file may set one and keep the defaults for the others.

**Every pass also holds the store to `services.maintenance.tracker_limits`.**
`store_megabytes` (1024 by default, between 1 and 1048576) is the largest the
store may be on disk, and `listing_seconds` (10 by default, between 1 and 120)
the longest one of the harness's own listings of open or ready work may take,
its wait for its turn behind the harness's other tracker calls included,
which is the limit [the design on keeping the store small](designs/tracker-store-size.md)
sets. The pass reads the size from the disk and the listing times from the log
of tracker calls every harness process keeps, over the hour before the pass,
so the check asks the store nothing. Within both, the pass's `limits` step says
the figures; past either, it says which and by how much, with the setting that
bounds it, and warns the development manager once, and again only when what is
past its bound changes. Each bound is read on its own.

## Recurring tasks

Everything else the harness starts is reactive: an item is admitted, a run stops,
somebody asks. A recurring task is the other shape — a role woken every so often
to look at its own domain and deal with what it finds — and it is configuration
because what runs and how often is a project's judgement rather than a release's:

```yaml
recurring_tasks:
  development-manager-sweep:
    role: development-manager
    every: 1h
    enabled: true
    max_turns: 4
    prompt: |
      Sweep for unresolved issues: stoppages nobody has decided, claims on work
      nothing is running, deliveries that have stopped moving. Fix what your
      authority allows, ask the architect where a ruling is needed, and file
      root-cause work with the Lead Product Manager for every fix you make.
```

**Configuration decides which role is woken, when, and on which model, and
nothing else.** There is
no key here for a capability, a tool, an account, or an authority of any kind,
and the absence is deliberate rather than an omission to be filled in later: a
role woken on a cadence holds exactly what its role already holds, resolved from
the harness's own registry the same way it is resolved for a conversation you
open by hand. A scheduled turn also reads the role's own persona, so the
personality that answers is the one the project configured and not a second
version of it. The loader is strict about keys, so a `capabilities:` or `tools:`
written under a task fails the configuration rather than being ignored.

A development manager's task is handed one thing no prompt has to ask for: the
[triage docket](guides/conversation/the-other-agents.md#roles-asking-each-other-things) as it stands,
built for each firing and put in the message that wakes her, ahead of the
prompt. A pass resumes her conversation rather than opening it, so the docket
that conversation opened with is not what is waiting on her now.

A Lead Product Manager's task is handed the work closed since that task's last
completed pass, with what landed for each and the audits program manager
instances made of their own lanes, on its first turn, for the audit of closed
work against the standing goals that `yoyo init`'s commented
`product-manager-sweep` example asks for as its third job.
[The operations guide](operations.md#reading-what-the-recurring-tasks-found)
says what the pass is handed and how a violation is corrected.

Every recurring task turn also receives the live work assigned to that role's
conversation, with each item's priority shown. The harness lists it in backlog
order: highest priority first (P0 before P1), then within each priority the
items the Lead Product Manager placed first, then oldest admitted, using the
same order as a developer pull. Parked and finished items
are excluded. This list is read again for each turn, so an architect's pass
receives a newer P0 design before an older P2 without relying on the prompt to
reorder an old briefing. The role reads each item in full before deciding.
Reports and proposed amendments keep their own ordering, described below.

`yoyo init` includes a commented `architect-pass` example at `every: 1h`, whose
prompt says to take work by priority first, then age within each priority. A
project chooses its own cadence; this repository uses `45m` to keep passes
closer together after the operator observed more cached opening input below
an hour. That observation is a reason for the setting, not a provider guarantee.

The architect is also woken without any recurring task, by the `needs-design`
label. In a project with an agent in the architect's role, a work item
carrying the label that she has not yet been woken for wakes her conversation
at the next pull, with the item named; an item labelled twice wakes her once,
and one that loses the label and gets it again later wakes her again. The
label is read from the tracker as it stands, so it wakes her whichever path
added it: a conversation's label action, an item created with it, or a
developer's raise. If any item still carries the label a day after her last
such pass, she is woken once more with all of them listed, which catches a wake
that was lost; while no item carries it, nothing is taken. While a turn is
going in her conversation, the wake waits for it rather than being refused.
The wake lists the labelled items in the backlog's order, each with its
position and how many ready items stand ahead of it, and asks her to take them
nearest the head first. An item with fewer ready items ahead of it than twice
`execution.max_concurrent_developers` is marked next to be picked, and wakes
her again even if she was woken for it when it was labelled; it does so once
for each time it comes that near the head. The backlog is read only on a pull
where the wake could be taken; where it cannot be read, the items are listed by
when they were labelled and none is marked. No item without the label is held
or delayed by any of this (docs/designs/design-document-upkeep.md, section 6).
These passes are recorded under `architect-needs-design`, which `yoyo sweeps
--task architect-needs-design` reads, and a recurring task may not take that
name. The wake has no key of its own, so nothing here is needed to turn it on,
and an `architect-pass` is not needed to catch labelled work.

The Lead Product Manager's recurring task also carries the daily review of
unmet goals (docs/designs/unmet-goal-review.md). At the first pull from 09:00
on this machine's clock, whether or not any developer is idle, the harness
reads every goal in force and the work items serving it, and records a
fingerprint for each goal: its wording, the open items and those closed in the
last seven days that serve it with their status and priority, and the
architect's entry for it. A goal whose fingerprint matches the one recorded by
the last review that went through it and finished is one line, "unchanged
since" with that review's time, and costs no provider call. Where any goal
changed, her task fires out of its cadence with those goals listed, each with
up to eight unfinished items serving it in priority order and a count of the
rest, fewer where the whole review would pass 24 KiB. The items carrying the
`raised-by-operator` label are listed apart, up to twenty with a count of the
rest. That pass takes the place of
her next ordinary pass rather than beside it. Where none changed, nobody is
woken and the review is still recorded, as the unchanged goals and the raised
items. Each review is recorded under the state root, in
`product-manager/goal-reviews.json`, which is what the next one reads. A
project whose Lead Product Manager has no recurring task runs no daily review.
The review has no key of its own.

| Key | What it says |
| --- | --- |
| `role` | which role is woken. It must be a role this project configures an agent for; a task naming a role nobody fills is refused rather than discovered as silence. |
| `every` | the cadence, measured from the last firing rather than against a wall-clock grid. The shortest accepted is `5m`, which is what keeps `1m` written where `1h` was meant from becoming sixty times the spend. |
| `enabled` | the switch. It is explicit so a task can be turned off for a week without deleting its prompt and cadence. |
| `prompt` | what the role is told. It is the task, not a personality. |
| `max_turns` | how many work turns one firing may take, defaulting to 3 and capped at 10. Three turns are outside this bound: one request for a missing closing report, one request to correct a closing report the harness refused, and one turn sending the pass back to decide or ask about an item its passes keep leaving ([operations](operations.md#where-the-harness-stands-the-four-lines)). |
| `model` | the model this task's turns ask for. Optional: leave it out and the turns ask for the role's own configured `model`, which is what every task did before the key existed. See [a task's own model](#a-tasks-own-model). |
| `skip_when_unchanged` | whether a scheduled firing is skipped when nothing its role would be handed has changed since the task's last completed pass. Optional, and on when left out. See [skipping a pass with nothing new](#skipping-a-pass-with-nothing-new). |
| `full_pass_every` | the longest the role goes without a full pass while passes with nothing new are skipped. Optional, defaulting to `4h`; anything under `1h` or over `12h` is refused when the configuration loads. |

### Skipping a pass with nothing new

Before the harness starts a scheduled firing, it checks, without asking any
AI provider, whether anything the pass would be handed has changed since the
task's last completed pass. It looks at:

- the target branch, for a change landed on it;
- the work items the role's conversation carries, is assigned, or, for a
  program manager, that carry its lane's label;
- the unhandled reports addressed to the role (for the Lead Product Manager,
  every unhandled report) and the undecided changes proposed to its documents;
- what is waiting in the role's conversation to be told, which is where a
  question from another role, a message from you, or a document handed back
  arrives;
- the role's documents sent to land, and how each run carrying one stands;
- the follow-ups the role owns whose deadline has passed;
- for the architect and the Lead Product Manager, the unpublished documents
  that overlap an open work item and are not yet answered;
- for the development manager, her list of stopped runs; and for her and the
  program manager whose lane is `factory-flow`, the factory's health problems;
- for a program manager, the events in its lane since its last pass.

Where none of these has changed, the pass is not started. `yoyo sweeps` shows
it as `SKIPPED`, with the completed pass nothing changed since and when the next
full pass is owed; it costs nothing and counts as that window's firing, so the
schedule runs on from it. Anything the check cannot read counts as a change, and
so does a task with no completed pass yet. Every role still has a full pass at
least every `full_pass_every`, whatever the check finds, so a change it does not
look at waits no longer than that. For the development manager and the
`factory-flow` program manager, a health problem still present an hour or more
after the last completed pass counts as a change too, so an idle slot with ready
work or a run left waiting is looked at within the hour even though the problem
has not changed.

What the check reads is fixed in the harness for each role and is not
configurable: a list a project could edit could hide a change from the role that
has to act on it. Passes started by anything other than the schedule (a program
manager's events, the intake brake's summons, a request for a pass, a critical
report) are never skipped. A program manager instance takes the same two keys
under its `triggers` block, applied to its scheduled pass:

```yaml
agents:
  flow-pm:
    role: program-manager
    lane: factory-flow
    triggers:
      every: 1h
      on: [stoppages]
      full_pass_every: 2h
```

### A task's own model

**Model spend follows the work rather than the role.** A routine pass over a
domain and a decision about one stoppage are both the development manager's
turns, in the same conversation, and only the decision needs the role's model.
A task that names a `model` has its turns ask for that one, and every turn the
task does not cover — a message you send, a docket decision, a directive, a
summons delivered some other way — asks for the role's own model as before:

```yaml
recurring_tasks:
  development-manager-sweep:
    role: development-manager
    every: 1h
    enabled: true
    max_turns: 4
    model: sonnet
    prompt: |
      ...
  report-triage:
    role: product-manager
    every: 12h
    enabled: true
    model: sonnet
    prompt: |
      ...
```

It is the operator's direction of 2026-09-19, off the same seven-day reading as
[the developer mapping](#a-developer-model-chosen-by-the-items-label): the
management roles on their own model were $317 of $1,431, and most of it was
routine sweep passes. The lines are the operator's to paste into the project's
own configuration by hand, because `.yoyodyne/` is a
[protected path](#protected-paths-in-a-developers-change) no run may write; a
task whose block does not carry the key runs on the role's model.

**It selects a model for the task's turns and nothing more.** The turn is taken
in the role's own conversation, under the account that role's agent names,
holding the authority the role holds and reading the persona it reads — so
configuration still selects and never widens what a role may do. The
[account pool](#pooling-work-across-several-accounts) and the
[failover rules](#serving-a-turn-from-a-permitted-alternate-model) apply
unchanged: a pass whose model has no capacity is served by the agent's
alternate where it has enabled one. Two things follow from the model being
another one. A [pinned version](#pinning-an-agent-to-a-model-version) is a
version of the agent's own family, so a task naming another model carries no
pin — and a task naming the agent's own model keeps it. And an alternate that
*is* the task's model, on the agent's own provider, is dropped for that pass,
because failing over to the endpoint whose window just closed is a second
refusal rather than an alternate.

**The model is validated exactly as an agent's is**, and refused when the
configuration loads with the same reason: a selector longer than the bound, one
with whitespace in it, and one that begins with `-`. Leaving the key out, or
writing it empty, is not a refusal; it is the role's model.

**Every pass records the model it ran on**, beside its turns and its cost, as a
run's record names its developer's model. It is the model that served — the
task's own, the role's where the task names none, or the alternate where a
failover answered — and [`yoyo sweeps`](operations.md#reading-what-the-recurring-tasks-found)
prints it on each pass's header. [`yoyo status --spend`](operations.md#following-a-run-a-conversation-or-a-branch-review)
reads the same records and adds a table under its totals: each task's passes,
turns, and cost, by the model they ran on. It is a split of the conversations
figure above it rather than an addition to it, since a pass is conversation
turns. A pass recorded before passes named their model is shown as
`(not recorded)`.

**A firing costs what conversation turns cost.** The cadence is therefore the
spending decision: `every: 1h` is a turn an hour for as long as a `yoyo work
--watch` session is running.

**Each turn of a pass starts a provider session of its own.** It does not resume
the conversation's session. It starts from the role's instructions, its
memories, the product briefing with the product intent whole and the other
documents left out to be read on demand, what the previous recurring turn said,
and the pass's message, bounded to a third of the provider's context window. The
conversation's own session is put back for the turns the operator opens. See
[what a recurring turn starts from](guides/conversation/how-fresh-the-picture-is.md#how-fresh-the-conversations-picture-is-and-how-to-refresh-it).

**Firings of different roles do not wait on one another, and none holds the
pull.** A pull claims the firings that are due and takes their turns beside
itself, each in its role's own conversation — a program manager instance's in
the instance's own — so the queue is read and started from, stopped work is
delivered, and other roles are woken while a pass is still taking its turns. A
multi-turn pass holds its own role's conversation and nothing else: a second
task of the same role waits for it, because a conversation takes one turn at a
time, and a stopped run's delivery to the development manager waits while her
pass is in flight. At most four firings are in flight at once, a bound that is
the harness's and not configured. Where it is reached, the firing that has
waited longest since it fell due goes next, whatever kind it is; a [critical
report's delivery](#working-the-report-pile-on-a-cadence) waits by when the
oldest report it carries was filed, so it never takes a firing from another
role that fell due before it. [`yoyo sweeps`](operations.md#reading-what-the-recurring-tasks-found)
says how long each pass waited after it fell due. Before 2026-09-30 a pull made
one firing, tasks first, and took its turns inside the pull: on 2026-09-29 the
Lead Product Manager's several-turn sweep kept the development manager's sweep
and a program manager's pass unfired for more than an hour, four times, and the
critical reports of those misses woke her into the one firing they were waiting
for; on 2026-09-30 one pass that spanned a machine sleep held every pull for
three and a half hours.

**What bounds that spend is the session's own
[`--budget`](#watching-instead-of-draining)**, which counts a firing's turns
exactly as it counts a run it started or a stopped run it delivered — so a
session given a budget stops on it rather than sweeping past it, and a session
given none is bounded by the cadence and nothing else.

**`yoyo pause` is the switch that stops firings**, exactly as it stops runs and
conversation turns. The pause is read at the start of a pass, before anything is
claimed, so a task a held pause was in place for keeps its cadence and fires once
the pause lifts. One narrow case costs a cadence rather than keeping it: a pause
placed in the moment between a task's claim and its turn arrives after the claim
has already moved the clock, so that firing is recorded as one the role could not
be reached for and the task waits for its next cadence rather than firing when
the pause lifts. It costs one pass of one task, and only for a pause that lands
inside that window. **Holding intake does not stop them.**
The hold stops the harness choosing work, and a firing chooses none: it is read
before the hold on every pull, so a task fires under a held intake exactly as it
does under a clear one. That is deliberate — a held queue is often waiting on
exactly the kind of look a sweep takes — but it is the opposite of what an
operator reaching for the hold to stop spending expects, so it is worth saying
plainly: to stop paying for a cadence, pause rather than hold.

**A heavy pass iterates rather than truncating.** A role that has more to do than
one turn holds says so in its account, and the harness gives it another turn up
to `max_turns`. The one work turn past that bound is the turn that sends a pass
back when it ends having left an item it was told to decide or ask about,
because its passes have left that item twice in a row with nothing outside the
role holding it. A pass that still had more to do when the bound ran out is
recorded as partial, so a truncated pass and a finished one are never the same
short report.

**A missing closing report is requested once on the same pass.** The request
quotes the report's shape and asks for the block alone, without repeating any
action. Every turn after a pass's first is told again what its report must
hold. If a later turn still gives none and an earlier turn of the same pass gave
a valid one, the pass keeps the earlier turns' account, marked as having more to
do and recorded as partial rather than failed; only that turn's findings are
left unrecorded. A later turn, or its request for the report, that fails at the
provider or is cut off keeps the earlier account the same way. If no turn gave a valid report, the pass fails with its
findings unrecorded. Either way earlier writes and every reply's cost stand.
This extra request spends no work-item budget and does not consume a work turn
under `max_turns`. A report the harness refuses for its shape, such as a
decision under `settled` with no assumptions, is handed back once a pass with
the reason it was refused, and the corrected report is recorded; one still
refused fails the pass with both reasons on its record. That request is outside
`max_turns` too. After consecutive passes still omit the report on some turn,
whether they failed or kept an earlier account, the next opens a fresh
conversation with the role's memory and briefing. This bound covers all recurring roles,
including program manager instances:

```yaml
execution:
  missing_reports_before_fresh_conversation: 3  # the default; zero also uses three
```

The value must be nonnegative. A recovered report resets the count, as does
replacing the conversation. The pass record and `yoyo sweeps` name the old and
new conversations and why the replacement happened. Existing conversations and
their events remain durable. See
[reading the passes](operations.md#reading-what-the-recurring-tasks-found).

The development manager's continuation turns also carry the next slice of her
live docket, through the same listing as the first turn. Entries already
delivered on that pass are not repeated, and decisions and closed work are read
again before each slice. The harness continues while live entries remain
undelivered, even if a turn's account says complete. A stoppage she decided to
wait on, while its wait still stands, is listed where there is room but never
counts as undelivered, so a docket whose remaining entries are all standing
waits does not keep the pass going; once a wait runs out the stoppage counts
again. A reply without an account
must recover it through the one block-only request; otherwise the pass goes no
further. It keeps the account an earlier turn gave, recorded as partial, or
fails where no turn gave one. If the turn bound or a provider refusal ends the pass first, its
record counts the entries never delivered and names the oldest; the next pass
puts them ahead of entries already shown.

**A reply with more than one account keeps the last.** The contract is one
sweep block per reply, and a role that answers with two — a `more` and then a
`complete`, which is the shape the slip takes — has slipped rather than failed.
The last block is recorded as the pass's account, and the record notes beside
it that more than one was sent, rather than the pass being thrown away over
the shape of its reply after its decisions were taken. Everything else the
reply asked for is carried out as usual, and the role is told at the start of
its next turn that it wrote more than one, so it writes one next time. A sweep
block that cannot be read is still refused wherever it sits, and a reply with
one block is recorded exactly as before. Any other block the harness cannot
read is refused on its own and named on the pass's record beside what the pass
decided ([one bad block loses only itself](guides/conversation/the-conversation.md#one-bad-block-loses-only-itself)).

**A firing that failed waits for its next cadence.** It is not retried at once:
the next pass looks at everything this one would have, and retrying immediately
would spend turns against whatever was already failing. What stopped it is
recorded against the task, so a schedule that is running and producing nothing is
something you can find.

**A run in flight does not hold the cadence.** A watching session waiting on a
run of its own goes back round to the schedule when the next task falls due,
fires it, and returns to waiting. Before this, the wait ended only when the run
did: on 2026-09-13 one run took twenty hours and the development manager's hourly
task fired nothing in all of them. A session waiting out a redeploy goes on
firing its tasks on their cadence for as long as it still hosts a run, because
the [drain](#watching-instead-of-draining) is about the runs it hosts and not
about the schedule. Once it hosts none it starts no new pass — the session that
comes back takes it at its first pull, since the cadence is claimed durably —
and it waits for a pass still taking its turns before it restarts, until the
drain bound: a session restarting past the bound stops every pass still taking
its turns, and none is recorded as failed. One that an earlier turn gave its
account keeps it as partial, one with no account yet is recorded as a missed
pass, and either way the task is due again at once, so the session that comes
back tries the pass again at its first pull.

**A task that goes a whole interval unfired is recorded as missed, with what
kept it.** A task is missed once it is a whole interval past the time it fell
due. Anything shorter is the ordinary shape of a cadence: a task waits while
its role's conversation is taking another pass's turns, or while every firing a
session takes at once is in flight. A miss is found at the
first pull that reaches the schedule afterwards. A gap is recorded once, even across a restart:
a session finding a gap already in the sweep log records and reports nothing.
`yoyo sweeps` shows it as a pass that took no turn, spanning the gap, and its
problem names the cause. Each cause is also reported differently:

- **The harness held its own cadence.** The schedule could not be fired, the
  harness could not be read, or the task was kept behind another firing — its
  conversation taking another pass's turns, named, or every firing a session
  takes at once in flight, named. This is filed as the
  harness's own report at `critical`, which puts it in front of the operator.
- **The firing was turned away before it reached the role.** The provider had
  no capacity, the provider was answering nobody, or the role's conversation was
  held by another process. The miss quotes the refusal, including the reset the
  provider named. Where the session's own reading of the provider says more, such
  as the usage window and when it resets, that is added. This is reported at
  `warning`, since the provider's wait already has a notice of its own. In
  practice a refused firing is itself recorded as the pass for that cadence,
  so this cause names a miss only where the cadence was held without moving.
- **No session was running** when the task fell due. This is reported at
  `warning`, since whoever stopped the harness knows. If this session did open
  late but then found the task held by one of the causes above, that cause is
  what gets named. With supervisor history available, a session opening after
  the due time alone does not prove that no earlier session was running.
- **The operator's pause** is recorded and reported to nobody.
- **Nothing recorded.** No cause was found at or after the time the task fell
  due, for example because the session spent the interval somewhere other than
  its schedule. The miss then says the session recorded nothing that kept the
  task, and is reported at `critical`. It never names a hold from before the task
  fell due, because that describes the pass before the gap and not its cause. A
  task's own firing is never named as what kept it.

When supervisor observations are available, a miss names the machine's sleep
from OS power history, an observed interval with the scheduler down, or the
recurring pass it waited behind. More than one may apply to the same gap. Sleep
and observed downtime are warnings; waiting behind another pass is reported at
critical severity. Current scheduler holds, including refusals and capacity
resets, remain named alongside these observations, with the hold's severity
retained unless an observed wait behind another pass makes it critical; an
operator's pause remains quiet. Unavailable history and gaps between supervisor
looks are described separately as incomplete evidence, never as established
causes. An unfinished pass whose ending is missing is identified as uncertain
rather than treated as proof that it held the whole gap. The last
pass's failure is not the cause of a later miss. A stopped provider response
also carries the observations available during that response; absence of sleep
evidence does not turn a transport failure into a claim about the machine.
These observations remain in the run's event log even if a later attempt
recovers and completes the run.

The harness records the interval it adopts and when it first reads a changed
one. A new cadence owes nothing before that observation: its due time is the
later of the last firing plus the new interval and the observation time.
Reading the same interval after a restart retains that time. A missed-pass
account gives the age of the last actual firing separately from time overdue
under this effective schedule. Older records with no adoption evidence say
that earlier timing is unavailable and measure lateness only from the first
observation; the age of an old firing cannot establish missed obligations under
the current interval. This applies to shortening and lengthening intervals and
to program manager instances' schedule triggers. Event triggers keep their own
settling and minimum-interval rules.

The cadence is not moved by a miss. The task is still due, and fires on its own at
the first pull that reaches it once the cause clears.

**A program manager instance's passes are covered by the same detection**,
keyed by the instance and the trigger that owed the pass. Its `triggers.every`
is missed exactly as a task's interval is; its `triggers.on` events are missed
once a wake past its cursor has stood takeable — its streams settled, and the
recurring minimum passed since its last pass — for half an hour with no pass
taken. The causes and their severities are the ones above. A pass that was
taken and cancelled before it completed is a missed pass too: one whose session
was stopped under its turn is recorded as one at once — tried again at once
where what stopped it was a restart into a new build — and one whose process
died carrying it, which records nothing, is recorded by the next pull that
considers the instance once the claim has stood five minutes with no ending and
no turn in flight on its conversation. See
[reading what the recurring tasks found](operations.md#reading-what-the-recurring-tasks-found).

**The intake brake summons a development manager's task out of its cadence.**
The first enabled task whose role is `development-manager` is the one the
[failure-storm brake](#watching-instead-of-draining) fires the moment it trips,
whether or not the task is due: the same conversation, the same turn bound, the
same durable report, with the runs that blocked and the reason each blocked in
the message that wakes her ahead of the task's own prompt. It is a firing like
any other — it counts, it is charged to the session's `--budget`, and the
cadence runs on from it, so the hourly pass does not follow a summons a minute
later over the same ground — and `yoyo sweeps` shows it as summoned, naming
what tripped the brake. A project that schedules no such task gets no summons;
its brake is decided by the cooldown's probe rather than by her, and the hold
says so. The provider answering nobody refuses a summons exactly as it refuses
a scheduled firing, and the pause covers both. The summons is taken the way a
recurring pass is: beside the session's poll, which goes on pulling while she
answers, and holding her conversation so that no pass of hers is started into
it until the summons ends. While it is being taken the cooldown running out
starts no probe. A trip that finds a pass of hers, or any other turn this
session is taking, still in her conversation does not summon her into it — the
summons claims her task's firing before it asks her anything, so it would spend
that claim on a turn the conversation is held against — and summons her at the
first pull after that turn ends, provided the brake's hold still stands and has
not been escalated; a stopped run's delivery to her waits for her pass the same
way. A wake for a tracker block the harness refused is taken beside the poll
too, one at a time: a refusal in a conversation a pass or other turn of this
session is using waits for it to end and is woken for at the next pull after,
and one in a conversation another process is mid-turn with is refused before
anything is claimed and made at a later pass.

**A development manager's pass also reads the forge.** On every firing of a
task whose role is `development-manager`, and only that role's, the harness
itself lists the open pull requests of the repository the project publishes into
and adds a finding for each one the forge is holding open for nothing: a request
whose work item is closed, and a request whose head branch is already contained
in the branch it targets. Which work is closed is read from the tracker whole
rather than from the first page of its listing, so a request superseded long ago
is reported as such and not passed over as live because its item fell past a
page. The finding names the request, the work item, and which
of the two holds, and it is `left` rather than `fixed` — the harness closes
nothing, and neither does the role on its account; the request is there for
somebody to decide about. Each request is reported once, keyed on its number,
however many passes find it still open afterwards: the requests a pass reported
are recorded on its report, and the next pass reads them back before it looks.
The reading is taken beside the role's turns rather than by the role, so it
happens whether or not the role could be reached, and a forge that could not be
read is a problem on the record rather than a lost pass. The reading is taken
under exactly the setting the harness opens requests under:
[`approvals.publishing: automatic`](#publishing-without-automatic-integration), which is
the only value that pushes a branch or opens a pull request. Under `human`, the
other value, the harness opens no requests and reads no forge, so a request
somebody opened by hand in such a project is not noticed here.

**A pass of a role that owns documents is put the changes proposed to them.**
On every firing of a task whose role owns artifacts — the architect the designs,
specifications, and decision records; the Lead Product Manager the brief and
the goals — the harness reads the [proposed
amendments](#proposing-a-change-to-a-document-you-do-not-own) nobody has
decided against that role's documents and puts them in the message that wakes
it, ahead of the task's own prompt: oldest first, at most ten a pass, and never
one the role already argued on an earlier pass while the operator has not
decided it, so the pass moves on to what has not been argued rather than
re-arguing the same ten every cadence. The wake says how many wait behind the
batch and how many already carry a recommendation. The role's account then
carries a `recommendations` entry for each — `approve`, `decline`, or `merge`
with another, with the reason — and that batch is on the durable report. A role
that owns no documents, or has nothing undecided against them, is told nothing
about any of this. See [working the amendment queue on a
cadence](#working-the-amendment-queue-on-a-cadence) for the task that exists for
it.

Every firing ends in a durable report, read with
[`yoyo sweeps`](operations.md#reading-what-the-recurring-tasks-found). The reports
outlive the session that produced them and are written once and never revised.

### Working the report pile on a cadence

The other standing loop worth configuring is the one that drains the
[collected reports](guides/reporting/what-agents-report.md#who-reads-them-and-what-became-of-each-one).
Every role files what it noticed into one pile, and the Lead Product Manager is the only
role that can record what became of any report; the architect and the
development manager record it only for reports addressed to that role by name.
Until something wakes the Lead Product Manager for that, the pile is worked only when you happen to open a conversation. Reports
arrive at twenty to forty-five a day in this project, which is more than that
reaches.

`yoyo init` writes this entry into the generated configuration, commented out and
beside the development manager's sweep, so a new project has it to uncomment
rather than to compose. **A project that has not uncommented it has no cadence
over the pile**,
and no part of the harness supplies one on its behalf — the schedule is where a
project says which roles are woken and how often, and a task nobody wrote is a
task that does not fire:

```yaml
recurring_tasks:
  report-triage:
    role: product-manager
    every: 1h
    enabled: true
    max_turns: 4
    prompt: |
      Work the collected reports. The unhandled ones are carried into this turn
      already, oldest first with anything critical ahead of them; decide about
      every one you are shown and record each decision with the "handle"
      action, whether that decision is work to admit, a proposal to make, a
      question to raise, or that it needs nothing. Check anything you would
      admit against the work already admitted first. Say in your pass's summary
      how many you decided and how many are still behind them, and keep the
      findings for what was worth more than a handling; a pass that has more of
      the pile to work than one turn holds says so and takes another.
```

Every decision is on the record twice, which is why the prompt does not ask for
one finding per report: the `handle` action writes what became of each report
beside the pile, and the pass's own account in `yoyo sweeps` is the summary of
the pass — bounded at twenty findings a turn, which a pass working forty reports
would otherwise spend on bookkeeping.

Nothing about that turn is special, which is the point: the same persona, the
same authority, and the same bounded delivery a conversation you open yourself
gets. What makes the loop converge is the delivery being a walk with a durable
position rather than a listing — see
[the walk](guides/reporting/what-agents-report.md#who-reads-them-and-what-became-of-each-one) — so each
firing takes the next slice of the pile instead of the same worst one. Whether
it is keeping up is answered by the count and the oldest undecided report's age
that every listing of the pile now leads with.

This task is also what a critical report is delivered through. The first
enabled task that wakes the product manager, in name order, is fired out of its
cadence on the pull after a critical is filed, with that report in the message
— a firing of her conversation alone, so it never holds up a pass of another
role that fell due before it; its passes are refused as complete while a critical they were shown stands
unhandled; and they name a program manager's warnings and notes left unhandled
through two passes as overdue. What each of those does is in
[the reporting guide](guides/reporting/what-agents-report.md#who-reads-them-and-what-became-of-each-one).
A project with no such task has none of the three.

### Working the amendment queue on a cadence

The third standing loop is the one that decides the [proposed
amendments](#proposing-a-change-to-a-document-you-do-not-own). A developer that
finds a design wrong proposes the change and carries on; the proposal waits on
the architect's decision; and until something woke her for it, that happened
only when somebody opened her conversation. This
project stood at forty-four undecided proposals against the designs, the oldest
weeks old, before the pass existed.

`yoyo init` writes this entry into the generated configuration, commented out
and beside the two above, so a new project has it to uncomment rather than to
compose. **A project that has not uncommented it has no cadence over the
queue**, and no part of the harness supplies one on its behalf:

```yaml
recurring_tasks:
  architect-amendments:
    role: architect
    every: 6h
    enabled: true
    max_turns: 4
    prompt: |
      Work the changes other roles have proposed to your documents. The
      undecided ones are carried into this turn already, oldest first and at
      most ten a pass, and nothing else wakes you to decide them, so a queue
      nobody wakes you for is a queue nothing drains.
      Read the document each one names, and decide every one that is yours
      with the "amendment" action, approve or decline, with your reason. A
      change the wake says the operator decides is a change of fundamental
      intent: recommend approve, decline, or merge with another for it, with
      the reason, in the "recommendations" of your block. Deciding edits no
      document -- an approved change is then yours to make as a revision.
      Say in your summary how many you decided, how many you recommended to
      the operator, and how many wait behind them.
      When nothing is undecided, that is the report.
      Name every work item by what it is, with its identifier after it:
      "retiring the maintenance job (434.9)", never "434.9" on its own. An
      identifier alone is a defect -- nobody reading later knows the item.
```

What the pass produces is the architect's decisions on her own documents, and
recommendations on anything you decide. The harness puts the undecided
proposals in the wake, oldest first and at most ten a pass, and the batch closes
at the first proposal that would take the wake past its size bound. A proposal
she decides is put to her on every pass until she has decided it, whatever an
earlier pass said about it; one you decide that she already argued on an
earlier pass is not put again while it waits on you. Each decision she makes is
recorded on the proposal with the `amendment` action and said to you afterwards;
the firing's report in `yoyo sweeps` lists what she recommended.

**What she recommends to you reaches you once, as one decision list.** Each pass
that argued something you decide that is still undecided is a [finding that
needs your hand](operations.md#where-a-finding-that-needs-your-hand-goes): it is
sent to you directly, tagged by member id, through the same operator-action
message every such finding uses, naming each proposal with what she recommends
and why, and it is not sent again. `yoyo status` names it on the needs-a-human
line — never folded into the count of things not named — until every proposal
in it is decided. A recommendation on a proposal its owner decides is in no
batch, because nothing about it is yours. Deciding the rest is yours, from the
same two verbs as before:

```sh
yoyo status                                     # each pass's batch waiting on you, and each undecided proposal
yoyo sweeps --task architect-amendments         # her reasons, pass by pass
yoyo amendment approve <id> --reason ...        # record the change as authorized
yoyo amendment decline <id> --reason ...        # turn it down, keeping why
```

A `merge` recommendation names the proposal it folds into; the record has no
merge of its own, so it is carried out as one approval and one decline whose
reason names the other. A proposal decided between her pass and your reading is
dropped from the batch wherever the batch is read — `yoyo status` derives it
from the sweep records and the amendment log together — so the batch is always
what you still have to decide rather than what she once said, and a batch whose
every proposal is decided stops being named. The same cadence works for the
Lead Product Manager over the product home, which is where the proposals you
decide arrive: changes to the brief or the goals that do not
say they are consistent with what those documents intend.

Whether the queue is draining is answered the way the pile's is: `yoyo status`
carries the undecided count and the oldest undecided proposal's age on every
reading, and names the queue on the needs-a-human line once that age passes a
week, as the move of whoever decides its oldest proposal — the owning role, or
you where that one is a change of fundamental intent. A queue this old says the
task is not keeping up, or is not enabled.

### A program manager instance's passes

A [program manager instance](#a-program-manager-instance) is woken the way a
recurring task is, by its own `triggers` block rather than by an entry here, and
its pass **is** a recurring-task firing: everything above holds of it unchanged.
The pause stops a pass and the intake hold does not; the claim is taken before
the first turn; an instance's pass is taken beside the pull and beside other
roles' firings, in the instance's own conversation, and where the bound on
firings in flight is reached it waits its turn by how long it has stood due like
a task's; a provider answering nobody is recorded as the wait; and every pass
ends in a durable record [`yoyo sweeps`](operations.md#reading-what-the-recurring-tasks-found)
reads, filed under the instance's name — `yoyo sweeps --task reliability-pm` —
with the model its turns ran on. A recurring task named for a program manager
instance is refused when the file loads, because the two would share one
cadence and one record.

An instance whose lane is a standing goal audits the work that closed in its
lane against that goal on its passes, records each item it checked under
`audits` in its account, and admits a priority 0 correction for a violation
under the same bound and duplicate check the Lead Product Manager's sweep
works under; her sweep is handed those audits rather than repeating them
([the operations guide](operations.md#reading-what-the-recurring-tasks-found)).
Which lanes are standing goals is the instance's remit to say: every instance's
pass message carries the audit's contract and tells an instance in such a lane
to use it, and the program manager persona says so too, both the copy this
repository's instances read and the one `yoyo init` ships.

```yaml
agents:
  reliability-pm:
    role: program-manager
    # backend, model, persona, remit as any instance
    lane: reliability
    triggers:
      every: 2h
      on: [landings, stoppages]
```

- **`every`** is the instance's schedule, measured from its last pass like a
  task's, and floored at the same `5m`. An instance with `every` fires as a
  recurring task on that cadence whether or not anything happened; one without
  it is woken by its events alone.
- **`on`** is what else wakes it: `landings` (a run that landed its change),
  `stoppages` (every developer run ending `failed`, `timed_out`, or `cancelled`,
  or leaving its work item waiting on a decision), and `admissions` (work created
  in the tracker). Stoppages include runs that end during checks or without a
  durable blocker, and runs a developer or reviewer escalates for the development
  manager to decide. Each carries its work item, run, and recorded reason;
  a record giving no reason says so. A run still in progress is not a stoppage.
  The first two are read from the run records by when each run ended, and
  admissions from the tracker's item export by when each item was created.

**A burst wakes an instance once.** Each instance keeps a cursor per stream —
the run records and the tracker — under the state root, at
`projects/<product id>/state/program-managers/<agent>/cursor.json`, beside its lane
report. An event past the cursor arms one wake. The wake is taken at the next
pull once the streams have been quiet for **two minutes**, or at once where
`every` is due, whichever comes first; the pass is handed everything between the
cursor and the moment it was taken, grouped by stream in its first message; and
the cursor moves to that moment only once every turn of the pass was answered. A
product manager admitting thirty items in one turn is one pass carrying thirty
admissions, which `yoyo sweeps` shows under the pass's header as
`carried 30 admissions since its last pass`. A pass that fails leaves the cursor
where it was, says so on its record, and the next pass carries the same events.
What the failed pass wrote into its memory and its lane report before it failed
stands, and the next pass is told which of those writes are already saved so it
does not make them twice; [reading what the recurring tasks
found](operations.md#reading-what-the-recurring-tasks-found) says how the record
names them.

**An event that arrives late is still carried.** The tracker's export is written
after the tracker's own write, and a run record is readable only once it is
saved, so an entry can say it happened before a pass was taken and appear only
after that pass moved the cursor past it. Each stream is therefore read again
from fifteen minutes behind its cursor — never from before the instance began
watching it — and the cursor keeps, by item or run, what completed passes
carried from inside that reach: the late entry goes to the next pass, and
nothing a pass already carried is handed again. An entry later than fifteen
minutes is outside what a pass promises to carry.

Four more things decide whether a wake is taken, and none of them is configured.
An instance seen for the first time, or a stream it has just begun to watch, is
positioned at that moment, so its first pass is handed what happened since it was
watched rather than every run the product has recorded. A turn in flight on the
instance's conversation queues the pass behind it, within the scheduled turn's
fifteen-minute bound or the caller's earlier deadline. A wait that runs out is
recorded as a missed pass naming the holder, and the events wait past the cursor.
A wake armed by events is not taken sooner than the
`5m` minimum after the instance's last pass, which also paces the retry of a pass
that failed. And while the provider is answering nobody an armed wake waits
rather than being recorded as a refusal on every pull; the schedule, which its
cadence paces, is what records the wait. A pass taken for events moves the
cadence as a scheduled one does, so the scheduled pass is not taken a minute
later over the same ground.

**A pass may be asked for.** Any instance may be asked for a pass, and one with
no `triggers` block passes only when asked — never on a timer and never because
work landed. Two people ask, and nobody else: the operator, with
`yoyo agent pass <agent>`, and the Lead Product Manager, from her conversation
(another role that wants a pass asks her). A request may name a focus — one area
the instance's remit lists, or up to ten repository paths — which the pass
inspects in place of the next area in its rotation; `--focus` takes a value
naming a file or directory in the repository as a path and anything else as an
area, and is repeated for each path. Each request is appended to
`projects/<product id>/state/program-managers/<agent>/requests.jsonl` with who
asked and when, and the scheduler takes it at its next pull under every rule
above: the pause holds it, a turn in flight on the instance's conversation goes
first, and a provider answering nobody leaves it waiting with that reason
written on it. At most one request per instance is open; one made while another
is open is recorded as joined to it, its focus is added to the open one's, and
the one pass answers both. The request is recorded as taken, naming the pass,
before that pass's first turn; the pass's record in `yoyo sweeps` names the
request and who asked, and the pass closes the request, completed or failed — a
failed one is not retried, and whoever asked may ask again. A request is never
dropped for age, and lives in that file rather than in the scheduler, so one
waiting when the scheduler restarts is taken by the next one, and one whose pass
a stopped scheduler was carrying is taken again — unless a turn is in flight on
the instance's conversation, which means another process is still carrying it.
`yoyo status` lists each instance's requests — every open one and the latest
five of the rest — as waiting, taken, joined, completed, or failed, with when. A requested pass is not held to the `5m` minimum, and it moves the
cadence as an events pass does.

**The triggers may name a model of their own.** A `model` under `triggers` is
the model the passes those triggers start ask for — the scheduled pass and a pass
its events wake — so a trial of a cheaper model for routine passes leaves every
other turn of the instance on the agent's own `model`:

```yaml
agents:
  factory-flow-pm:
    role: program-manager
    model: opus
    lane: factory-flow
    triggers:
      every: 2h
      on: [stoppages]
      model: sonnet
```

It is the [`model`](#a-tasks-own-model) key a recurring task carries, applied to
the instance, and it works the same way: it selects a model and nothing more,
the turn is served under the agent's account, and its failover alternate and
pinned version follow the rules given there. A pass somebody asked for was not
started by the triggers, so it asks for the agent's own model, as does a message
the operator sends and every other turn in the instance's conversation. Leaving
the key out, or writing it empty, is the agent's own model.

The value is a model, or one of the kinds `stronger`, `cheaper`, and `lightest`,
which the passes ask for as the model `execution.model_kinds` names for the
agent's provider (on Claude Code, `opus`, `sonnet`, and `haiku` unless the
project names others). It is refused when the configuration loads, naming it,
where it cannot name a model — longer than the bound, with whitespace in it, or
beginning with `-` — or where the agent's provider cannot serve it: a kind the
provider names no model for, and on Codex a model outside the catalog this build
carries or one that does not accept the agent's `effort`. Each pass's record names the model that served it, which `yoyo sweeps`
prints on the pass's header and `yoyo status --spend` splits the instance's cost
by, as for a recurring task.

## Personas

A persona is a Markdown file describing how an agent works. Personas specialize
behavior; they never grant it. The harness invariants — agent authority,
worktree sandboxing, the protected paths a developer's change may not touch, the
review verdict contract, integration preconditions, and cleanup — are enforced in
Go and are not configurable, so a persona cannot weaken them:

- the developer prompt starts with the harness contract verbatim, and the
  persona follows it as subordinate guidance;
- the reviewer's system prompt starts with the immutable review contract, and
  the persona follows it; the decision vocabulary and the JSON response format
  are not negotiable, and a persona cannot authorize approving a change the
  reviewer cannot see;
- untrusted developer output is never treated as configuration, and configured
  text never replaces harness policy.

Persona rules:

- `version` is a free-form revision label recorded in the effective
  configuration, so a change of guidance is visible in diagnostics.
- `path` is relative to the directory the configuration file is in, and must name
  a Markdown file inside it. Absolute paths, `..` traversal, and symlinks that
  escape the directory are rejected. For the ordinary project that is the
  `.yoyodyne` directory, and for a configuration
  [kept outside the repository](#keeping-the-configuration-outside-the-repository)
  it is the directory `init --external` wrote, which is what lets that directory
  be moved as one. A `.yoyodyne.yaml` uses the `.yoyodyne` directory beside it,
  which is where migrating it would put the personas; and a `config.yaml` placed
  by hand somewhere of its own falls back to a `.yoyodyne` directory beside it
  when the persona is not there, so an arrangement that predates this goes on
  loading.
- A persona is limited to 32 KiB. It is role guidance, not a document to paste
  into every prompt.

The template ships six personas, one per role: `product-manager.md`,
`architect.md`, `development-manager.md`, `developer.md`, `reviewer.md`, and
`program-manager.md`. A test holds it to exactly one per role the harness knows,
so a role added without its persona fails there rather than in a project. `init`
copies all six, although it configures only five agents: the program manager's
persona is there for the project that later
[configures an instance](#a-program-manager-instance), which binds
`personas/program-manager.md` rather than writing its own. Like the rest of the
persona, it says how the role works and grants nothing — the role's contract and
the lane decide what an instance may do.

Every shipped persona and role contract carries the rule that the role
applies the standing goals to everything it writes and every decision it
makes, whichever goal the work item or its lane serves. The standing set is
read from the goals documents' `Standing goals` section under the configured
`product.specifications` home, delivered as authoritative product intent;
in Yoyodyne it is [the plain-language and autonomy goals](product/goals/v1-goals.md#standing-goals).
An output or decision that breaks one is a defect to report, naming the goal
and where it was broken. The pass prompts `init` writes carry the same rule,
and a program manager applies it to its lane report and post-mortems too.
Every program manager remit this repository's instances read, under
`.yoyodyne/remits`, carries the rule as well, naming the lane report and,
for the factory-flow remit, the post-mortems on stopped runs; no remit is
shipped in the template, and a test fails if any of them lacks it.

Every shipped persona, every role contract, the pass prompts `init` writes,
and this repository's factory-flow remit also carry the rule for writing for a
person: anything a person reads uses the ordinary word for a thing, says what
happened rather than the harness's name for its own mechanism, coins no terms,
and gives every time in the operator's local time with the zone named. Its
model is a plain account of a stopped run: *the AI session running the
developer produced no output for five minutes, so the harness ended the run;
the cause was outside the work, so no repair attempt was spent and the change
was kept.* The shipped personas and this repository's copies under
`.yoyodyne/personas` carry the same section word for word, and a test holds
them to it.

In a project `init` wrote, every persona is already a file in
`.yoyodyne/personas/`: change how the reviewer works by editing
`personas/reviewer.md`, and bump the `version` label beside it in the
configuration so the change is visible in diagnostics.

```yaml
agents:
  reviewer:
    persona:
      version: house-1            # bumped from v1 after editing the file
      path: personas/reviewer.md
```

In a project that uses `extends`, the same block is how one inherited persona is
replaced without changing anything else.

**A persona change is done when the live copy carries it.** The copy a role
reads is the file its agent binds — under `.yoyodyne/personas/` — and never the
template the executable ships, which only `init` reads. Yoyodyne's own
repository is where the two sit side by side: `internal/config/builtin/v1/personas/`
is what a new project is given, `.yoyodyne/personas/` is what this repository's
roles read, and a change made to the first alone reaches no role here. On
2026-09-27 two rules — that no role routes an approval to the operator, and that
a work item is named by what it is — landed in the template alone and closed as
done while every role ran without them. So the developer contract says a run
whose deliverable is a persona or contract change is done only when the copy
the roles read carries it, and otherwise lands as evidence naming the gap
`yoyo config drift` reports, or the files where it reports none; the reviewer's
contract refuses a persona change that lands in the template alone without
saying so; and a test holds every passage of the shipped personas to being in
this repository's copies, which may say more than the template but never less.
A template passage this repository's copies deliberately do not carry is
declared in that test with the reason, which is where saying so is recorded;
today those are the passages the live copies were rewritten into plain words
ahead of the template, and a declaration that stops matching anything fails the
test so it is removed once the template catches up. A role contract is compiled
into the harness, so it reaches the roles with the build they run.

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
[Portable agent configuration](designs/portable-agent-configuration.md) is the
governed design that answers what a project owns versus inherits, how the two
shapes convert into each other, and how a bundle improvement reaches a project
that materialized its defaults; the architect ratified it on 2026-09-01. Its
baseline and report exist: `config.lock` records what the template supplied,
`yoyo config drift` sorts each value into `unchanged`, `yours`, `available`, or
`conflicting`, and `doctor` and `config validate` speak the `available` ones
unprompted on stderr, silently when none, without changing exit codes. Where the
[Slack sink](reporting.md#what-arrives-as-a-direct-message) is running it says
the same `available` values without anybody running a command: one direct
message per reading that finds something new, each improvement said once and
never repeated. A persona the template ships with no agent bound to it — the
program manager's — is recorded by its file, as `personas.program-manager.text`,
and it is the one value compared where the baseline has no record of it: a
baseline taken before the template shipped the file says the template supplied
nothing there, so a project that has no such file is offered it as `available`,
and one that wrote its own by hand reads as `conflicting` and is not spoken
about unprompted. A project without a
baseline hears nothing about its values until `yoyo config baseline` writes it,
which touches nothing else and starts level.

One comment is compared as well, because it can go wrong the way a value can:
the one above `product.specifications`, which said until 2026-09-27 that only the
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
```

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
| `role-definition:<name>` | An agent's `capabilities` and `definition`, read off the activated [role definition](#protected-role-definitions) its `role` names. No layer states either and none may. |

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
