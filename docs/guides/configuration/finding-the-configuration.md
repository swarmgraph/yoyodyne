---
id: finding-the-configuration
kind: guide
title: Where the configuration and the harness's state are kept
covers:
    - internal/config
    - internal/cli
    - internal/home
checked_at: cb643b7468cdcbaae60a499aa27726559b9fbd41
built: built
parent: setup
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-19T00:46:38.83858Z
    reason: The configuration code refuses an absolute path, or one that climbs out of the repository, for the shipped documentation paths and the code folders as well as the four artifact directories, because text read from them is put in front of roles as intent or constraint. The guide named only the four; this says all of them.
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-19T00:46:38.83858Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 24, for document-24.1 under the automatic approval policy
---
# Where the configuration and the harness's state are kept

Part of: overview > configuration > setup

This guide is for an operator deciding where a project's configuration lives
and where the harness keeps what it records. It answers where the harness looks
for a configuration, how to keep the configuration, and the product intent with
it, outside the repository, and where the state directory is and what a product
id on the machine names. [Writing a project configuration](setup.md) says what
the file itself holds.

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
— where inspection after a failed run happens — and from an agent's own.
`yoyo artifact check` is the one command that reads the worktree it is run in
instead, because it is the check a document landing runs on its own change
([where a defect in one of these documents fails](../documents/document-identity.md#where-a-defect-in-one-of-these-documents-fails)). A
repository that is under the worktree root and is *not* a worktree of a checkout
outside it is still refused, and the refusal names both roots. The product paths
are the exceptions, and deliberately: the artifact directories —
`product.specifications`, `product.invariants`, `product.designs`, and
`product.decisions` — each shipped documentation path in
`product.shipped_documentation`, and each folder in `product.code_folders` name
things *inside the repository being worked on*, so they resolve against the
repository rather than the project directory, and each is refused if it is
absolute or climbs out of the repository, because text read from them is put in
front of roles as intent or constraint. The four artifact directories resolve
against `product.repository` — or, for a project that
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
  unnoticed ([Where the tracker syncs](setup.md#where-the-tracker-syncs) says what it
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
  checks](runs.md#the-companion-intent-repositorys-checks), reviewed by the independent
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
[`yoyo home migrate`](../setting-up.md#moving-into-the-machine-home) moves the file;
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
([setting up](../setting-up.md#where-the-state-is-and-moving-it)).

**Two products on one machine share the root unless one of them is moved.** Each
product keeps its records under `projects/<product id>/state/` inside it — under
`products/<product id>/` in a root the earlier builds laid out, which is read
that way until it is moved — and each
product's checkout carries its own marker, so two products that resolve the same
root agree with each other as well as with themselves. The
[operator's pause](../choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it) lives at the
root rather than under a product, so on a shared root one `yoyo pause` stops
both. A product moved to a root of its own is also out of reach of the pause
placed at the other one.

`yoyo config show` prints the resolved root and the layer it came from on its
`# state root:` line, `--origins` lists it as `state_root` with the same origin,
and `--json` carries both under `state_root`. The origin is
`environment:YOYODYNE_STATE_HOME`, `machine:<path of machine.yaml>`,
`environment:XDG_STATE_HOME`, `default` for `~/.yoyodyne`, or `earlier-default`
for the earlier builds' home. [`yoyo
doctor`](../setting-up.md#checking-the-installation) reports the same two, and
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
held to in either layout. The [machine home design](../../designs/machine-home.md) is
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
