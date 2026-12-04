---
id: machine-home
kind: design
title: 'The machine home: where the harness keeps everything that is not the repository'
supports:
    - v1-goals
covers:
    - internal/home
    - internal/runstate/stateroot.go
    - internal/runstate/homemigrate.go
    - internal/runstate/machineidentity.go
checked_at: 0b587b60d249dd0988e5b05aae624a49668bf77f
status: active
revisions:
    - action: created
      by: architect
      at: 2026-09-29T02:00:00Z
      reason: 'yoyodyne-ifd.434 - Mason''s direction of 2026-09-28: one home under ~/.yoyodyne, project directories named by product id and bound to a repository, a companion intent repository allowed and not required, and a migration from the platform default with a harness running'
    - action: amended
      by: architect
      at: 2026-10-14T03:32:17.478925Z
      reason: 'yoyodyne-ifd.434.23 and yoyodyne-ifd.434.24: the move section now states what the landed move command does (the old-home warning appears once on each command''s error output and in yoyo doctor, and each moved worktree is repaired from inside it), and a new Validation section states seven checks derived from this design''s requirements, each with its requirement, setup, observed result and kept evidence, plus the first-use measurements; the earlier reference to seven checks named a list this design never held. No requirement or safety boundary is changed.'
    - action: amended
      by: architect
      at: 2026-10-17T10:12:04.075342Z
      reason: 'yoyodyne-ifd.434.28: the product moves its own state to the new home. The supervisor stops new work across the machine, lets what is running finish (and, once yoyodyne-ifd.428.99.6 lands, waits runs at a step boundary with their work kept), gives up after a bound rather than starve the factory, moves by the same steps yoyo home migrate runs, finishes an interrupted move from a record of it, and undoes a move whose step keeps failing. yoyo home migrate stays for override. Validation check 6 and the enforced list follow; the build work is listed for the development manager.'
    - action: amended
      by: architect
      at: 2026-10-17T12:26:26.10179Z
      reason: 'Answers the Lead Product Manager''s report-4a260a2e: the move section now says what a supervisor does when it starts and finds moving.json with no step of the move begun. It takes over a file left by a supervisor that is no longer running, keeps the recorded creation time and drain limit, and gives up as step 4 says once that limit has passed; an unreadable file is removed. The build list, the enforced list and validation check 6 follow. No other requirement changes.'
    - action: amended
      by: architect
      at: 2026-10-22T16:23:35.35373Z
      reason: 'Replacing a retired phrase, as the terms register''s row for it says: the list under One home now calls the file at the top of the home the operator''s pause, set by yoyo pause, and says one pause stops every project. Read at 145efe18; no other sentence and no requirement changes.'
    - action: amended
      by: architect
      at: 2026-11-05T04:05:48.441083Z
      reason: Answers a developer's proposal to split the heavy-check permit record into one part for each project (amendment-5f451235, declined). The permits count heavy checks across the whole machine, so no project owns them. This revision names their place at the top of the home as `heavy-checks/` and says why the record is not split. Read at main c7798eda; no other sentence changes.
    - action: amended
      by: architect
      at: 2026-11-06T06:32:39.13003Z
      reason: 'Answers a developer''s proposal (amendment-30c45e98, approved): the list of what sits at the top of the home now names machine-identity.json, this machine''s identity for the factory identity in the contributors design, made once and never made again while the file is there; step 6 of the move takes it to the new home with the operator''s pause, and the enforced list says it is never made again. Read at main a59d4581; no other sentence changes.'
    - action: amended
      by: architect
      at: 2026-11-06T07:14:36.868982Z
      reason: Step 6 of the move did not name `heavy-checks/`, which the One home list puts at the top of the home, so the old home would not have been left holding only `moving.json` and the marker as this section says. Step 6 now moves the permits for heavy checks with the rest and says why that is safe. Read at main c3762c0a; no other sentence changes.
    - action: amended
      by: architect
      at: 2026-11-09T10:44:45.26264Z
      reason: Resends the revision answering a developer's proposal (amendment-23f23731, approved), raised while fixing what rebinding a project with a configuration kept outside its repository leaves behind. The binding governs where the two disagree. Bind rewrites the kept copy and removes the unbound clone's state-root marker, and yoyo doctor reports any disagreement. The first run was withdrawn only because GitHub held its merge queued over two hours, not for any fault in the text. Read whole at main 156b3df1; no other section changes.
    - action: amended
      by: architect
      at: 2026-11-10T02:28:56.344478Z
      reason: 'Writes the change approved as amendment-705ab9d9: the sentence on how a role''s read is resolved now says a role names the intent repository on the read, the harness resolves it at the intent repository''s target-branch commit and says which repository and commit it read, and the staleness and link checks still resolve governed paths there themselves. The same section''s two uses of the word ''gate'' are reworded under the operator''s November 8 rule. Read whole at main 6f2e4b56; no requirement changes and no other section changes.'
    - action: amended
      by: architect
      at: 2026-11-19T08:09:53.089499Z
      reason: 'Writes two approved changes. From amendment-7289128c (developer on the companion intent repository landing route): validation check 7 now says the validation project runs it, and any part whose build has not landed is still recorded as not taken. From amendment-ed80fe5a: binding with --replace refuses while the project''s worktrees hold a worktree of the clone it would unbind that is kept from a stopped run, naming each, and goes ahead once each is settled or removed; validation check 5 and the enforced list follow. The enforced list''s ''protected-path gate'' is reworded under the operator''s November 8 rule. Read whole at main fbc388af; no other sentence changes.'
    - action: amended
      by: architect
      at: 2026-11-19T13:32:12.655674Z
      reason: 'Writes point 4 of bringing four designs into line with what was built (yoyodyne-n2t1), answering report-56713f40: machine-identity.json is the machine''s one identity, the older machine.identity field on run state is read only for older records, and the build piece stops and reports if the old field told apart more than the file does. Read whole at main f1b90a7f; no other section changes. Point 5 of that item, the check 7 wording, is still to be written.'
    - action: amended
      by: architect
      at: 2026-11-19T15:50:06.910392Z
      reason: 'yoyodyne-n2t1 point 5, with yoyodyne-ifd.437.69: validation check 7 now describes what scripts/validate-machine-home.sh runs (init with an intent repository, the intent checks, a landing through the harness''s document route, and a record naming both commits) and names the four parts it prints as not taken or not proved for want of a provider or the tracker. Answers report-a85fffa8 and report-48784e0f. Sent again after the earlier run was withdrawn when an unrelated GitHub test failed on its pull request. Read whole at main cc341fff; no other section changes.'
    - action: amended
      by: architect
      at: 2026-11-20T13:55:58.765375Z
      reason: 'yoyodyne-n2t1, with yoyodyne-ifd.437.69: the Validation section now says which of its seven checks each of the seven checks in scripts/validate-machine-home.sh covers, read whole at main eec873b23fff. It names what the script does not run yet: parts of check 5, which are script work under the validation project (yoyodyne-ifd.434.14), and the supervisor''s own move in check 6, which waits on yoyodyne-ifd.434.29. It also says the script''s list for the top of the home has to name machine-identity.json. The section''s existing text is unchanged, and no requirement changes.'
    - action: amended
      by: architect
      at: 2026-11-21T00:00:32.750528Z
      reason: 'yoyodyne-ob8d: the project groups design landed at 8d03f3a2c and asks this design to list groups/<group id>/intent/ at the top of the home. This adds that entry and one ruling: yoyo group init and a member configuration naming a group are refused while the state is still in the old platform home, so the move needs no step for groups. Read whole at main 8d03f3a2c; no other section changes.'
    - action: amended
      by: architect
      at: 2026-11-22T16:03:28.031713Z
      reason: 'Design review against the code: the accounts line under One home now names where each Codex account keeps its own Codex home, accounts/<account>/codex-home/, which the line did not say. Read at main 828db957; no other sentence in the section changes and no requirement changes.'
    - action: amended
      by: architect
      at: 2026-12-04T01:48:23.189922Z
      reason: 'yoyodyne-ihd7.8: adds the list of code this design describes, the home folder and the state files that resolve the state root, carry the move by hand, and keep the machine''s identity, found by listing those folders at main a19af32e15e6. The supervisor''s own move is not built, so its folder is not listed. The section''s text is unchanged.'
approvals:
    - policy: approvals.designs
      revision: 1
      by: harness
      at: 2026-10-14T03:32:17.478925Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 873, for document-873.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 2
      by: harness
      at: 2026-10-17T10:12:04.075342Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1143, for document-1143.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 3
      by: harness
      at: 2026-10-17T12:26:26.10179Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1150, for document-1150.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 4
      by: harness
      at: 2026-10-22T16:23:35.35373Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 1498, for document-1498.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 5
      by: harness
      at: 2026-11-05T04:05:48.441083Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2269, for document-2269.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 6
      by: harness
      at: 2026-11-06T06:32:39.13003Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2331, for document-2331.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 7
      by: harness
      at: 2026-11-06T07:14:36.868982Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2335, for document-2335.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 8
      by: harness
      at: 2026-11-09T10:44:45.26264Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2523, for document-2523.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 9
      by: harness
      at: 2026-11-10T02:28:56.344478Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2564, for document-2564.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 10
      by: harness
      at: 2026-11-19T08:09:53.089499Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 2809, for document-2809.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 11
      by: harness
      at: 2026-11-19T13:32:12.655674Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3079, for document-3079.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 12
      by: harness
      at: 2026-11-19T15:50:06.910392Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3084, for document-3084.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 13
      by: harness
      at: 2026-11-20T13:55:58.765375Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3180, for document-3180.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 14
      by: harness
      at: 2026-11-21T00:00:32.750528Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3271, for document-3271.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 15
      by: harness
      at: 2026-11-22T16:03:28.031713Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 3464, for document-3464.1 under the automatic approval policy
    - policy: approvals.designs
      revision: 16
      by: harness
      at: 2026-12-04T01:48:23.189922Z
      reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 4983, for document-4983.1 under the automatic approval policy
---
# The machine home

Serves the configurability goal (roles, policies, and provider selection
configurable without making safety invariants optional) and the autonomy goal.
It extends the state root that
[the v1 harness design](v1-harness-design.md) rules: the key, its precedence,
the one resolver, and the two-roots guard stand, and this design says what the
root's default is and what lies under it.

## One home

The state root's default is `~/.yoyodyne`, on every platform. The state-root
key and `YOYODYNE_STATE_HOME` keep their precedence exactly as ruled, so a
person who set either has asked for another home and gets it; `XDG_STATE_HOME`
keeps its place in that order too, because whoever set it asked for it. The
external configuration home at `~/.config/yoyodyne/projects/<hash>/` ends: a
project's configuration that is not in its repository lives under its project
directory below. Nothing of the harness's is anywhere else on the machine.

The home holds one directory per project and, at the top, only what no single
project owns:

- `projects/<product.id>/` — one per project, below.
- `groups/<group id>/intent/` — the clone of a project group's shared intent
  repository, one per group this machine runs a member of, as
  [project groups](project-groups.md) rules. It sits at the top because no
  single member project owns it: every member's harness on the machine reads
  the one clone. A project that is in no group has nothing here, and a project
  that keeps its own companion intent repository outside any group keeps it
  under its project directory, as The project directory says.
- `accounts/` — provider accounts, which serve every project. Each Codex
  account keeps its own Codex home at `accounts/<account>/codex-home/`, with
  the account rather than under any project, because one account serves every
  project on the machine.
- `operator-hold.json` — the operator's pause, set by `yoyo pause`, which is
  machine-wide by decision: one pause stops every project on the machine, as it
  does today.
- `machine-identity.json` — this machine's own identity, which the factory's
  identity in
  [working alongside other contributors](working-alongside-other-contributors.md)
  is built from, beside the product id and the forge account. It is made once,
  the first time the harness needs it, and never made again while the file is
  there, so the machine keeps one identity across every project, rename, build,
  and move. It sits at the top because the machine is the same whichever
  project it runs; the product id is what tells projects apart. It is the
  machine's only identity, as the paragraph after this list says.
- `heavy-checks/` — the permits for heavy checks and the lock beside them.
  They count the heavy checks running across every project on the machine, so
  no project owns them; see
  [capacity for heavy checks](heavy-check-capacity.md). The record is one
  record with one lock, never split into a part for each project, because a
  count split across projects would need every project's lock for each request
  and would move with a project when it is renamed.
- `logs/` — the harness's own logs.

**Groups are made only in this home.** `yoyo group init`, and a member
configuration naming a group, are refused while the machine's state is still
in the old platform home that The migration describes, and the refusal says
the state has to move first and when the product will next try to move it. So
no group's clone ever exists in the old home, and the steps of the move need
no step for `groups/`. Carrying `groups/` in the move was rejected because it
would add a step, and its undoing, for a case that the refusal removes at no
cost: a machine still on the old home is already due to move its state.

**One identity for the machine.** Run state written by earlier builds carries
a machine identity of its own, recorded as `machine.identity`. The two are not
kept apart on purpose: that field was made before `machine-identity.json`
existed, and nothing needs a second. From this revision on,
`machine-identity.json` is the one identity of the machine. Every record that
says which machine or which factory did something takes it from that file,
and a claim on a work item names the factory identity built from it. The
harness writes no new value of `machine.identity` from anywhere else, and
reads the old field only to interpret records written before this change.
Keeping both was rejected because two records of one fact can disagree
without anything noticing, which is the fault the binding paragraph under The
commands rules out. The build piece that moves run state onto this file first
checks whether the old field ever told apart two things the file does not,
such as two homes on one machine; if it did, the piece stops and reports that
to the architect rather than folding them together.

Anything that today sits beside `products/` under the state root and belongs to
one product moves under that product's project directory; the build classifies
each record by whether one product or the machine owns it, and reports the
classification in its change.

## The project directory

`projects/<product.id>/` holds:

- `config.yaml` — the project's configuration, when it is not committed in its
  repository. A committed `.yoyodyne/config.yaml` is still read where it is.
- `repository.json` — the binding, below.
- `state/` — everything that today sits under `products/<id>/`: runs,
  conversations, spend, the docket, memory, reports, the read model's inputs.
- `worktrees/` — the developer worktrees, which are worktrees of the bound
  repository.
- `intent/` — the companion intent repository, only where the project uses one.

`product.id` names the directory, so it has to be one safe path segment:
lowercase letters, digits, and hyphens, as every id in use already is.
Configuration with any other id is refused at load, naming the id.

## Identity: an id is bound to one repository

A project directory is bound to a repository by the repository's git common
directory (`git rev-parse --git-common-dir`, resolved absolute), recorded in
`repository.json` with the remote's URL where there is one, when it was bound,
and by what. Every worktree of one clone shares that common directory, so a
`yoyo` run from a developer worktree, or from a worktree a person made, is the
same project and never a duplicate.

The binding is written once, by the harness, at the first start against an id
that has no project directory: the directory is created, the binding written,
and the start says so. After that, at every start:

- **The bound repository is this one:** proceed.
- **The bound repository is elsewhere and still exists:** refuse to start,
  naming both paths. Where the two remotes match it is a second clone of one
  project, and the message says this machine runs one clone and names it. Where
  they differ it is two products sharing an id, and the message says which id
  and names renaming. Either way the remedy named is one command.
- **The bound repository is no longer at its path:** refuse to start, naming
  the recorded path and `yoyo project bind`. The harness never re-binds on
  that alone, because a moved clone and an unmounted volume look the same.

The two-roots guard of the state-root design keeps its marker where that design
puts it, and the marker records the home the repository is bound into, so two
processes resolving two homes for one repository refuse as they do today.

Teammates on separate machines each have their own home and their own binding,
so nothing clashes; state is per machine, and what a team shares is the
repository, or the companion intent repository below.

## The commands

- `yoyo project bind` binds the current repository to the project directory for
  its id. It refuses while the recorded repository still exists at its path,
  unless `--replace` is given, which unbinds the earlier one and says so; it
  refuses while any run is in flight for the project. It is the remedy for a
  moved or re-cloned repository, and it is the whole remedy, as the paragraphs
  after this list say.
- `yoyo project rename <old> <new>` moves the project directory and everything
  under it, refusing while a run is in flight or the new name is taken. Where
  the configuration is under the project directory it rewrites `product.id`;
  where it is committed, it requires `product.id` to already read `<new>` and
  refuses otherwise, so the id in the repository and the directory never
  disagree.
- `yoyo project list` names every project directory, its binding, and whether
  the bound repository is present.

Each is recorded in the project's state as an act with who ran it, because a
re-binding is the one thing that can point a project's history at another tree.

**The binding decides which repository a project is.** Where the project's
configuration is kept under the project directory, `config.yaml` names the
repository too, as `product.repository`, and that copy follows the binding:
`yoyo project bind` rewrites it to the repository it binds, in the same act as
writing the binding, and its output says it did. A committed
`.yoyodyne/config.yaml` is never rewritten, because it lives in the repository
the binding names and a change to it is a change to that repository. Where a
kept configuration and the binding name different repositories anyway,
because the file was edited by hand or written by an older build, every
command uses the repository the binding names: worktrees, the target branch,
where checks run, the tracker, and the artifact homes all resolve there.
`yoyo doctor` reports the disagreement in plain words, naming both paths and
the command that puts them back in agreement, which is
`yoyo project bind --replace` run from the repository the binding should name.

With `--replace`, binding also removes the state-root marker from the
repository it unbinds, so no command started there later reads that marker as
current. A command started in the unbound clone then meets the refusal for a
second clone given under Identity above, naming the bound clone. Where the
unbound repository is no longer at its recorded path there is no marker to
remove, and binding says so rather than failing.

Binding with `--replace` refuses while the project's `worktrees/` holds a
worktree of the clone it would unbind that is kept from a stopped run, and the
refusal names each such worktree and the run it was kept for. Those worktrees
belong to the old clone, so binding past them would leave a stopped run's kept
work tied to a repository the project no longer uses. Binding goes ahead once
each of them is settled, by the decision on its run, or removed.

Treating a kept configuration's `product.repository` as the authority was
rejected. The binding is keyed on the git common directory, which every
worktree of a clone shares, and is written and checked at every start. Two
records of one fact that can disagree without anything noticing is how a
rebind once left every command working in the old clone.

## The companion intent repository

A project may keep its intent outside its own repository, so that nothing of
Yoyodyne's is committed there. It is chosen in the project's configuration under
the project directory, never in a committed file, because a committed file is
already something of Yoyodyne's in the repository:

```yaml
intent:
  repository: intent   # relative to the project directory; absent means the project's own repository
```

What moves is exactly the governed set and the tracker: `docs/product`,
`docs/designs`, `docs/decisions` with its invariants, `docs/terms.md`, and the
`.beads/` export. The artifact homes are already configuration, so each home
resolves to a path in the intent repository and every other path resolves in the
project's repository. The intent repository is an ordinary git repository with a
target branch of its own, pushed to and cloned from whatever remote the team
chooses, and `yoyo init --intent` creates it with the product home the
executable ships. Team sharing is git's: a teammate clones both repositories,
and the harness binds their project directory to the first and its `intent` to
the second.

What stays the same is everything the decision record protects. A revision
lands in the intent repository as it lands in the project's today: on a branch,
promoted into the intent repository's target under the one-promotion-per-target
lease, with the revision log's reason as the commit's. The check on protected
paths holds as it holds now: a run's write into a governed home is refused
unless the item grants it, and `.yoyodyne/roles/` stays beyond any grant. What
changes is evidence and reads. A change is evidenced by two recorded commits,
the code's and the intent's, and every record that today carries one repository
commit carries both, named. A role that reads a governed path in the intent
repository says so on the read, with `"repository": "intent"`; the harness
resolves that read at the commit the intent repository's target branch holds,
and says which repository and which commit it read. Anything else a role reads
resolves in the project's repository. The staleness check and the checks on
links in documents still resolve governed paths in the intent repository
themselves, so a design that cites code cites the project's commit and a check
that follows the citation reads it there.

Configuration, personas, and the developer-session instructions are then not in
the project's repository. The harness writes them into every worktree it cuts,
untracked, listed in the worktree's own `.git/info/exclude`, and the harness's
check of what a run changed treats them as not part of the change; a run that
changes one of them changes nothing that lands. A repository with no
`.yoyodyne/` at all is the whole point, so a missing directory there is not a
fault.

The build of this is the contributor-mode epic's (yoyodyne-ifd.78), decomposed
once the Lead Product Manager records the goal it serves and releases it.

## The migration, with a harness running

The new build never moves state while anything is running. Where the
platform's old default home exists, `~/.yoyodyne` does not, and the old home was
reached as the platform default rather than because the state-root key,
`YOYODYNE_STATE_HOME`, or `XDG_STATE_HOME` named it, the harness keeps using
the old home until the move below has finished. So a build deployed over a
watching session restarts into a harness that finds its state where it left
it, and nothing breaks on the deploy.

Until the move finishes, every command says once, on standard error, and
`yoyo doctor` says, that the state is still in the old home, and either when
the product will next try to move it or why it last could not. The warning is
not repeated in `yoyo status` or in any pass's report: which home the machine
uses is a fact about the machine, every command can say it, and `yoyo doctor`
is where a person looks for a fault in setup.

A home that any setting names is never moved by the product. Setting
`YOYODYNE_STATE_HOME` to the old home is how a person keeps it there for as
long as they like; precedence is unchanged.

### The product moves its own state

The supervisor of
[management and supervision](management-and-supervision.md) moves it, in its
periodic pass, starting with the first pass after it has moved onto a build
that carries this design. No person runs a command for it, and nothing moves it
because a surface noticed the old home. It goes in this order.

1. **Check that it can be a move.** Before stopping anything, the supervisor
   checks that the old home and the directory `~/.yoyodyne` would be made in
   are on the same file system, so that every step below is a rename that is
   either done or not. Where they are not, nothing is moved, the harness stays
   on the old home, every command's warning says why, and one note report goes
   to the development manager naming both paths. The product does not try
   again until the build changes.
2. **Start no new work.** The supervisor creates `moving.json` at the top of
   the old home, creating it only if it does not already exist, naming itself,
   the time, and the drain limit. Every harness process that resolves the old
   home reads it before starting anything. While it is there: the scheduler
   starts no run, re-run, pass, or delivery; the dispatchers start no wakeup; a
   message sent to a conversation is kept and answered after the move, and the
   person who sent it is told so in one line; an act from the dashboard or the
   command line that would write state is refused with a message saying the
   state is being moved and to try again after; and the dashboard and Slack go
   on showing what the state holds and say a move is waiting. Where more than
   one product's supervisor runs on the machine, each one, seeing
   `moving.json`, starts nothing new for its own product, and the supervisor
   that created the file is the only one that moves anything.
3. **Let what is running finish.** A run in flight goes on and ends as it
   would have; a conversation turn in flight finishes. Once the single
   function that decides whether and from which step a run resumes
   (yoyodyne-ifd.428.99.6) is on main, a run that reaches the boundary between
   two of its steps while the move is waiting also stops there with its branch,
   worktree, and record kept, and is resumed from that step after the move by
   that same function. That wait is not a stop: it spends no repair and no
   re-run, it is not put on the development manager's list of stopped runs,
   and the run's record says it waited for the move and for how long. A run is
   never ended to make room for the move.
4. **Give up rather than hold the factory.** If anything is still in flight
   when the drain limit has passed since `moving.json` was created, the
   supervisor removes the file, every product starts work again on the old
   home, and the attempt is recorded with what was still running. The drain
   limit is two hours by default and is one of the numeric limits the
   development manager decides under
   [portable agent configuration](portable-agent-configuration.md). The next
   attempt waits six hours. After three attempts in a row that gave up, one
   warning report goes to the development manager naming what was still
   running each time, so that she can change the limit or the work.
5. **Move.** When nothing is in flight for any product whose state is in the
   old home, the supervisor of each product stops its children as it does when
   moving onto a new build, and records in `moving.json` that it has. When every
   product with a running supervisor has, the supervisor that created the file
   takes the watch lease, writes `home-move.json` in the new home listing every
   step of the move below, and carries the steps out in order, marking each one
   done in that record as soon as it is done.
6. **Start again.** It removes `home-move.json`, so the marker the last step
   left in the old home is what an older build finds there. Each supervisor
   then starts its children on the new home. The kept messages are answered,
   the passes that fell due run, and the runs that waited at a step boundary
   resume. The move is recorded in each project's state as an act by the
   supervisor, naming when it started and finished and what it moved, and
   `yoyo doctor` names when it happened.

### The steps of the move

The supervisor and `yoyo home migrate` run these same steps, through one piece
of code. Each step first checks whether it is already done, so running it
again after any interruption changes nothing that is done.

1. Create the home.
2. Move each `products/<id>/` to `projects/<id>/state/`, and write the
   project's binding from the checkout the state names.
3. Move each hashed external configuration to `projects/<id>/config.yaml`,
   reading the id from the file.
4. Move the worktrees under their project, and run `git worktree repair`
   inside each moved worktree, so both the worktree's own link to the
   repository and the repository's list of worktrees name its new path.
5. Rewrite the recorded worktree path on every run record that names one, as
   a migration note on the record with the old path kept beside it. This is
   the one write to a run record the harness makes outside a run.
6. Move `operator-hold.json`, `machine-identity.json`, `heavy-checks/`,
   `accounts/`, and the logs to the top. The machine's identity moves with the
   rest, so the machine keeps the identity it had and is never made a new one
   by the move. The permits for heavy checks move too, so nothing of the
   harness's is left in the old home; because the move happens only when
   nothing is in flight, no permit is held while they move.
7. Leave a marker in the old home naming the new one, so an older `yoyo`
   started there says where the state went rather than making an empty root,
   and the two-roots guard refuses it as it refuses any second home.

Nothing is deleted by any step: the move renames, and the old home is left
holding only `moving.json` and the marker.

### If the move is interrupted or fails

A machine that sleeps, a process that crashes, or a power loss can stop the
move between steps. Any harness process that starts and finds `home-move.json`
with a step not marked done does no work in either home. The supervisor, on its
next start, finishes the remaining steps before it starts any child, and then
starts again as above.

A supervisor can also stop while it waits in step 3, before any step of the
move has begun: `moving.json` is there and `home-move.json` is not. A
supervisor that starts and finds the old home so never leaves the file in place
with nothing waiting on it. Where the supervisor the file names is no longer
running, whether it is this product's own supervisor from before it stopped or
another product's, the starting supervisor takes the file over: it rewrites the
file to name itself, only if the file still names the supervisor that is gone,
so two supervisors starting at once cannot both take it, and it keeps the
creation time and the drain limit the file recorded. It then goes on waiting
only until that limit has passed since the recorded creation time, and gives
up exactly as step 4 says, recording the attempt with what was still running
and counting it toward the three in a row. Where the supervisor the file names
is still running, the file stays with it, as step 2 says. A `moving.json` that
cannot be read is removed, and the attempt is recorded as one that gave up,
naming why. In every case work starts again on the old home without anyone
deleting the file by hand. Restarting the clock on each start was rejected,
because repeated restarts could then hold the factory indefinitely; removing
the file on every start was rejected, because it throws away a wait that may
be nearly done.

A step that fails is tried again after one, five, and fifteen minutes. If it
fails a fourth time, the supervisor undoes the steps already done, in reverse
order, each of them also a rename: moved worktrees are repaired again at their
old paths, and each rewritten run record gains a second migration note
restoring its old path. It then removes `home-move.json` and `moving.json`,
every product starts work again on the old home, and one warning report goes to
the development manager naming the step, the error it gave, and both homes. The
product does not try again until the build changes.

If undoing fails too, the factory stays stopped, and one critical report goes
to the development manager naming the step that failed, both homes, and what
each one now holds. A factory running across two half-moved homes would lose
work, so a stopped one is the safe state. Once the cause is mended, starting
the harness again finishes the move from its record, and so does
`yoyo home migrate`.

### Moving it by hand

`yoyo home migrate` stays, for inspection, recovery, and override, as directing
a role individually does. It runs the same steps, refuses before touching
anything while any run is in flight, any session holds the watch lease, any
conversation has a turn in flight, or the supervisor's move is under way,
naming each, and finishes a move that `home-move.json` shows was interrupted.

### What is built

This section asks for code, for the development manager to admit as build work
against this item:

1. `moving.json`: created only if absent, read by the scheduler, the
   dispatchers, the conversations, and every act that writes state before each
   starts anything, with the one-line answer to a kept message and the refusal
   for an act.
2. The supervisor's move: the check that both homes are on one file system,
   starting the drain, waiting for every product, the drain limit, the
   six-hour wait, the warning after three attempts in a row that gave up,
   a start that finds `moving.json` with no step of the move begun and keeps
   to the limit it recorded or removes it, stopping and starting children, and
   the act recorded in each project's state.
3. One piece of code for the steps of the move, each step checking whether it
   is already done, shared by the supervisor and `yoyo home migrate`, with
   `home-move.json`, the refusal to do work while it shows a step not done,
   finishing from it on start, the retries, the undoing, and the two reports.
4. A run waiting at a step boundary while a move is waiting, resumed by the
   single function that decides where a run resumes, spending no repair and no
   re-run and not docketed; this waits on yoyodyne-ifd.428.99.6.
5. The warning on each command and in `yoyo doctor` naming the next attempt
   or why the last one could not go ahead.
6. Validation check 6 below, as the validation project's test.

## Validation

The validation project (yoyodyne-ifd.434.14) proves this design on a machine
that has never run Yoyodyne. An earlier reference to seven checks in this
design named a list it never held; the seven below are derived from the
requirements above and are the list from this revision on.

Every check starts from the same setup: a temporary directory as the home
directory, with `YOYODYNE_STATE_HOME` and `XDG_STATE_HOME` unset, and a fresh
git repository holding none of the harness's files. A check whose part of this
design has not been built is recorded as not taken, naming the build it waits
on, and never as passed. Evidence is kept with the validation project's record.

1. **One home.** Requirement: One home. Setup: `yoyo init` and a first start in
   the fresh repository; then a second start with `YOYODYNE_STATE_HOME` set to
   another temporary directory. Observed: after the first start, everything the
   harness wrote outside the repository is under `~/.yoyodyne`, and nothing is
   under `~/.config` or the platform's application folder; after the second,
   state is under the directory the variable named. Evidence: a listing of the
   temporary home before and after each start.
2. **A safe product id.** Requirement: The project directory. Setup: a
   configuration whose `product.id` contains a capital letter or a slash.
   Observed: the load is refused, naming the id, and no project directory is
   made. Evidence: the command's output and exit status, and a listing of
   `~/.yoyodyne/projects/`.
3. **The first start binds.** Requirement: Identity. Setup: a first start, then
   a start from a second worktree of the same clone. Observed: the first start
   says it bound the project, and `repository.json` holds the absolute git
   common directory, the remote's URL where there is one, the time, and what
   bound it; the second start uses the same project directory and makes no
   other. Evidence: both outputs, `repository.json`, and `yoyo project list`.
4. **The binding refusals.** Requirement: Identity. Setup: three cases against
   a bound project: a second clone with the same remote, a different
   repository whose configuration carries the same id, and the bound
   repository moved away from its recorded path. Observed: each start is
   refused with the message this design gives for its case, naming the paths
   and the one command that remedies it, and `repository.json` is unchanged in
   all three. Evidence: the three outputs and `repository.json` before and
   after.
5. **The project commands.** Requirement: The commands. Setup: `yoyo project
   bind` while the recorded repository still exists, with and without
   `--replace`, and while a run is in flight; `yoyo project bind --replace`
   while the project's `worktrees/` holds a worktree of the clone it would
   unbind that is kept from a stopped run, and again once that worktree is
   removed; `yoyo project rename` with the configuration under the project
   directory and again with a committed id that does not read the new name.
   Observed: each refusal this design names happens and changes nothing, and
   the refusal for a kept worktree names each such worktree and its run; each
   command that succeeds says what it did; and each is recorded in the
   project's state as an act naming who ran it. Evidence: the outputs, the
   project directory before and after, and the recorded acts.
6. **The move.** Requirement: The migration, with a harness running. Setup: an
   old platform home holding one product's state, an external configuration,
   one preserved worktree, a run record naming that worktree, and one run in
   flight, with the supervisor running a build that carries this design.
   Observed: on the deploy nothing moves and each command warns once on
   standard error and in `yoyo doctor`; `moving.json` is written, no new run
   or pass starts, and a message sent to a conversation is answered after the
   move; once the run in flight has ended the supervisor moves everything to
   the places this design names with no command run by a person; a git command
   inside the moved worktree succeeds and `git worktree list` from the bound
   repository shows its new path; the run record carries a migration note with
   the old path beside the new; the old home holds a marker naming the new one;
   an older build started on the old home says where the state went; and
   running `yoyo home migrate` afterwards changes nothing. Four further cases:
   with the drain limit set to one minute and a run that outlasts it, the
   attempt gives up and work starts again on the old home; with the supervisor
   killed while it waits for the run in flight, before any step of the move,
   its next start either goes on waiting under the limit `moving.json`
   recorded or removes the file once that limit has passed, and work starts
   again on the old home with no person deleting the file; with the supervisor
   killed after two steps of the move, its next start finishes the move before
   starting any child; and with one step made to fail four times, the steps
   already done are undone and work starts again on the old home with a
   warning report filed. Evidence: listings of both homes before and after
   each case, the outputs, `moving.json` and `home-move.json` as each case
   left them, the run record, the reports, and the output of
   `git worktree list`.
7. **The companion intent repository.** Requirement: The companion intent
   repository. Setup: in a fresh repository, `yoyo init --external --intent`,
   which keeps the configuration under the project directory, naming the
   intent repository; the check then commits the intent repository as a
   contributor would. Observed: the configuration under the project directory
   names the intent repository; the governed homes are in the intent
   repository; the project's repository holds no `.yoyodyne/`, no `docs/`, no
   `.beads/` and no agent instruction files, tracks nothing, and keeps the
   history it started with; `yoyo artifact check --intent` and
   `yoyo goals check --intent` pass on what init wrote, and the goals check
   refuses a goals document broken on purpose in a scratch copy and says why;
   a document sent through the harness's own document route lands in the
   intent repository's target branch as written, with its confirmation in its
   revision log, and leaves the project's repository unchanged; and the run's
   record names the intent commit it read, the project commit, and the commit
   the landing left, with a review session that is not the author's.
   Evidence: `git status` of both repositories, the outputs of both checks,
   the landed commit in the intent repository, and the run's record.

   The validation project's script, `scripts/validate-machine-home.sh`, runs
   this check from the build of the checked and reviewed landing route into
   the companion intent repository (yoyodyne-ifd.78.2) on. The script has no
   provider and no forge, so four things this requirement covers are printed
   as not taken or not proved, each with its reason, and never as passed:

   - the reviewer of the landed document is scripted, so the check shows that
     a verdict from a session other than the author's was required and
     recorded, not that a provider reviewed the document;
   - the promotion lease is taken by the promotion step before the target
     branch moves, and the check sees the branch move but does not watch the
     lease itself;
   - the refusal of a run's write into a governed home without a grant, and
     the configuration the harness puts in a worktree being untracked and
     listed in that worktree's exclude file, both belong to a developer run's
     worktree, and starting a developer run needs a provider;
   - the tracker export in the intent repository is written by the tracker,
     not by `yoyo init`, and the check does not start the tracker.

   Any other part whose build has not landed is recorded as not taken, naming
   that build, as for every check.

**What the script runs today.** `scripts/validate-machine-home.sh` numbers
its own seven checks, and they do not match the seven above one for one. The
list above is what the validation must prove; the script is today's proof of
part of it. Its checks cover the list above as follows:

- the script's check 1, home layout, covers checks 1 and 2: the home, the
  settings that name another home in their order, and the refusal of an
  unsafe `product.id`;
- its check 2, first start, covers check 3;
- its check 3, second clone, covers the first two cases of check 4, and from
  check 5 `yoyo project rename` where the id is committed and already reads
  the new name;
- its check 4, moved clone, covers the third case of check 4, and from check 5
  `yoyo project bind` rebinding a moved clone, recording the act, and refusing
  while a run is in flight;
- its check 5, old home only, covers the first part of check 6: nothing moves,
  and each command warns once on standard error and in `yoyo doctor`. Its
  warning names `yoyo home migrate`, which is what the build says until the
  product moves its own state; once that lands, the warning names the next
  attempt or why the last one could not go ahead, as The migration says, and
  the script's check follows it;
- its check 6, migration, covers check 6 as `yoyo home migrate` carries it
  out: the refusal while a run is in flight, a move interrupted and finished by
  running it again, the moved worktree repaired, the run record's migration
  note, the marker in the old home, and an older build refused;
- its check 7 is check 7.

What the script does not run yet is recorded as not taken, never as passed:

- From check 5: binding without `--replace` while the recorded repository
  still exists; `--replace` unbinding the earlier repository and removing its
  state-root marker; the refusal while `worktrees/` holds a kept worktree of
  the clone it would unbind, and binding once that worktree is removed; and
  `yoyo project rename` where the configuration is under the project
  directory, and where a committed id does not read the new name. Adding
  these to the script is build work under the validation project
  (yoyodyne-ifd.434.14) and needs no further design.
- From check 6: everything the supervisor does when it moves the state
  itself: `moving.json`, starting no new work, a message kept and answered
  after the move, the drain limit and giving up, a supervisor killed before
  and during the move, and undoing a step that keeps failing. These wait on
  the product moving its own state to the new home (yoyodyne-ifd.434.29), and
  are added to the script as that build lands.

The script's list of what may sit at the top of the home leaves out
`machine-identity.json`, which One home puts there. Where a start makes that
file, the script's check 1 would fail for a file this design allows, so the
script's list names it too, as part of the same validation project work.

The validation also records three measurements of first use, with no target set
for any of them:

- the time from the empty repository to its first change that an independent
  reviewer accepted and the harness integrated;
- how many decisions were asked of the person on the way, each named;
- every setup failure, with the step it happened at and the message shown.

A measurement that was not taken is recorded as not taken, never as zero.

## What is enforced in code

- One resolver for the home, which every process uses, and the guard against
  two homes for one repository, from the state-root design.
- A `product.id` that is not one safe path segment is refused at load.
- The binding refusals above: second clone, shared id, and missing repository,
  each with its remedy named; a first start binds and says so.
- Binding with `--replace` refuses while the project's `worktrees/` holds a
  worktree of the clone it would unbind that is kept from a stopped run,
  naming each.
- The machine's identity is made only when `machine-identity.json` is absent,
  and never made again while the file is there.
- State is never moved while anything is in flight: the supervisor moves it
  only once every product has stopped its children with nothing in flight, and
  `yoyo home migrate` refuses while anything is in flight.
- No run is ended to make room for the move, and a run that waited at a step
  boundary for it spends no repair and no re-run.
- A home named by any setting is never moved by the product.
- A `moving.json` with no step of the move begun is never kept past the drain
  limit it records, whoever created it and whether or not that supervisor is
  still running.
- While `home-move.json` shows a step not done, no process does work in either
  home except finishing or undoing the move.
- The intent repository's target is a promotion target under the lease, and the
  check on protected paths applies to its homes as to the project's.
- A record that evidences a change carries both commits where there are two.

## Alternatives rejected

- **The platform's application-support folder**, today's default. Its path is
  opaque and hard to type, and it put configuration and state in two homes,
  which is what made the layout hard to find.
- **Splitting across `~/.config`, `~/.local/state`, and a cache.** Correct by
  the XDG convention and three places to look; the operator's constraint is one.
- **Naming the project directory by a path hash**, today's external
  configuration. A hash survives nothing: a moved clone is a new project. The
  id is what a person knows the project by, and the binding is what makes the
  id safe.
- **Re-binding automatically when the recorded repository is gone.** A moved
  clone and an unmounted volume are indistinguishable at that moment, and
  pointing a project's history at the wrong tree is not recoverable by a
  command.
- **Moving state on the first start of the new build.** A deploy restarts a
  watching session into the new build with runs preserved at recorded paths;
  moving under it would break every re-adoption.
- **A person running `yoyo home migrate`**, as this design first said. In a
  factory that is never idle the command always finds something in flight, so
  the move needed a person to stop the factory by hand, and the operating rules
  say the product, not a person, moves its own parts.
- **Waiting for a moment when nothing happens to be running.** This factory
  has work in flight at almost every moment, so the move would wait for ever;
  it has to stop new work itself.
- **Ending runs in flight to make room.** The operating rules say a run is
  ended only by a person or a bound on the work itself, and a move is neither.
- **Copying across file systems.** A copy cut off part way leaves a step
  neither done nor not, which is what makes an interrupted move safe to finish
  or undo.
- **Copying intent into the project repository at run time** instead of a
  companion repository. It would make the harness the source of truth, which
  the decision record forbids.
- **Warning about the old home in `yoyo status` and in every pass's report**,
  as this design first said. The build warns on each command and in
  `yoyo doctor` instead, which reaches the person at every use without putting
  a fact about the machine into reports read for other things.
