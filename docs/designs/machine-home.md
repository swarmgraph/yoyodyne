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
checked_at: fdf10349aaf2701612827449f6c9d22a6950b211
built: partly built
parent: configuration
status: active
revision: 24
changed:
    action: amended
    by: architect
    at: 2026-12-28T07:22:15.319075Z
    reason: 'Report df550efc from the reviewer of the change that stops new work while the state is being moved (yoyodyne-ifd.434.29.2): commands that only read still settle a run whose process has died, which writes its record and the tracker, while yoyo reconcile is refused. Ruled: no command settles such a run until the move is done or has given up. Read in internal/cli/statusprocessgone.go at 2c000c30b609 and internal/runstate/homemigrate.go at main eac1a331.'
approved:
    policy: approvals.designs
    revision: 24
    by: harness
    at: 2026-12-28T07:22:15.319075Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 7496, for document-7496.1 under the automatic approval policy
---
# The machine home

Part of: overview > configuration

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
- `accounts/` — provider accounts, which serve every project. Each account
  other than the default keeps its own provider home at `accounts/<alias>/`.
  That folder is the account's own, and the harness writes nothing of its own
  into it.
- `codex-homes/<alias>/` — the Codex home the harness makes for each
  account's Codex runs, with the settings file the harness writes, one folder
  for each account under its alias; the default account's folder is
  `codex-homes/default/`, which no other account can share, because no other
  account can take that alias. It sits beside `accounts/` rather than inside
  it, because `accounts/<alias>/` is the account's own home, as
  [provider adapters and execution endpoints](provider-adapters-and-endpoints.md)
  rules. It sits at the top rather than under a project, because one account
  serves every project on the machine.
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
  [the checks design's section on heavy checks](checks-design.md#3-heavy-checks-how-many-run-at-once). The record is one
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
   the old home in the phase `draining`, creating it only if no file is there
   or the one there is in the phase `ended`, as the record below says. Every
   harness process that resolves the old home reads it before starting
   anything. While it is in any phase but `ended`: the scheduler starts no run,
   re-run, pass, or delivery; the dispatchers start no wakeup; a Slack message
   to a conversation waits in the Slack sink's queue and is answered after the
   move; a message typed into `yoyo chat` at a terminal is refused with one
   line saying the state is being moved and to send it again after; an act from
   the dashboard or the command line that would write state is refused with a
   message saying the state is being moved and to try again after; and the
   dashboard and Slack go on showing what the state holds and say a move is
   waiting. Where more than one product's supervisor runs on the machine, each
   one, seeing `moving.json`, starts nothing new for its own product, and the
   supervisor that created the file is the only one that moves anything.
3. **Let what is running finish.** A run in flight goes on and ends as it
   would have; a conversation turn in flight finishes. Once the single
   function that decides whether and from which step a run resumes
   (yoyodyne-ifd.428.99.6) is on main, a run that reaches the boundary between
   two of its steps while the move is waiting also stops there with its branch,
   worktree, and record kept, and is resumed from that step after the move by
   that same function. That wait is not a stop: it spends no repair and no
   re-run, it is not put on the development manager's list of stopped runs,
   and the run's own record says, in a field on that record, that it waited
   for the move and for how long. A run is never ended to make room for the
   move.
4. **Give up rather than hold the factory.** If anything is still in flight
   when the drain limit has passed since `moving.json` was created, the
   supervisor marks the file `ended`, every product starts work again on the
   old home, and the attempt is recorded in the file with what was still
   running. The drain limit is two hours by default and is one of the numeric
   limits the development manager decides under
   [portable agent configuration](portable-agent-configuration.md). The next
   attempt waits six hours from the time the file was marked ended. After
   three attempts in a row that gave up, one warning report goes to the
   development manager naming what was still running each time, so that she
   can change the limit or the work.
5. **Move.** When nothing is in flight for any product whose state is in the
   old home, the supervisor that created the file sets the phase to
   `stopping`. The supervisor of each product then stops its children as it
   does when moving onto a new build, and records in `moving.json` that it
   has. When every product with a running supervisor has, the supervisor that
   created the file sets the phase to `moving`, takes the watch lease, writes
   `home-move.json` in the new home listing every step of the move below, and
   carries the steps out in order, marking each one done in that record as
   soon as it is done.
6. **Start again.** It removes `home-move.json`, so the marker the last step
   left in the old home is what an older build finds there. Each supervisor
   then starts its children on the new home. The messages waiting in the Slack
   sink's queue are answered, the passes that fell due run, and the runs that
   waited at a step boundary resume. The move is recorded in each project's
   state as an act by the supervisor, naming when it started and finished and
   what it moved, and `yoyo doctor` names when it happened.

Where another part of this design says `moving.json` is removed when an
attempt gives up, read it as marked `ended`: the file is kept from the first
attempt onward, and only the phase changes. That wording is corrected in those
sections in a revision of their own.

#### The record that holds every product's work during the move

`moving.json` is a record that outlives the process that wrote it, holds back
all new work, and has more than one writer, so under
[the test for any future fix](fewer-lifecycle-states.md#the-test-for-any-future-fix)
it needs a ruling naming why none of the four lists fits. This is that ruling.

- **Not a recoverable failure of a boundary, and not a stop cause.** Nothing
  fails and no run stops for it. A run that waits at a step boundary keeps its
  wait on its own record, as step 3 says, which is where a wait inside a run
  belongs.
- **Not a follow-up.** A follow-up belongs to one product and lives in that
  product's state. This record pauses every product whose state is in the old
  home, so no one product can hold it, and the follow-up store is itself one
  of the things the move renames: a follow-up holding the move would be moved
  by the move it holds.
- **One part joins forward progress's list.** The pull's closed list of
  reasons for ready work it did not start, in
  [forward progress](forward-progress.md), gains the reason "the state is
  being moved to the new home". A pull that starts nothing because
  `moving.json` is in any phase but `ended` records that reason, so status and
  the factory health check say why slots are idle without reading this file.
  That line is added to the forward progress design in its own revision.

So it is built as an exception of the same kind as the operator's pause file
and the landing hold: one machine-wide file, read before anything starts, with
its writers named below.

**What it holds.** The phase, one of `draining`, `stopping`, `moving` and
`ended`; the supervisor that created it, by product and process; the time it
was created; the drain limit it was created with; the products whose
supervisors have recorded that their children are stopped; and, kept across
attempts, each attempt that gave up with its time and what was still running,
the count of attempts in a row that gave up, and the time the next attempt may
start.

**Its three writers, and why each writes.**

- The supervisor that starts an attempt. It creates the file, or turns an
  `ended` one back to `draining`, because it is the one that decided to move;
  it alone sets the later phases, `stopping` and `moving`, and marks the
  attempt `ended`, whether it gives up or the move is done.
- A supervisor that finds the file naming a supervisor that is no longer
  running, and takes the attempt on in its place, as the section on an
  interrupted move says. Taking it on rewrites only the name of the
  supervisor, and only if the file still names the one that is gone, so that a
  wait already under way is neither lost nor restarted. From then on it is the
  supervisor the file names, and it sets the later phases and marks the
  attempt `ended` as the first writer does.
- Each product's supervisor, recording that it has stopped its children in
  step 5, because only it knows that its own children are stopped.

All three write through one function in the code that owns the file, which
holds a lock on it, reads it, checks the condition its caller names, and writes
only if that condition holds, reporting whether it did. There are four
conditions, and each write names exactly one:

1. No file, or one in the phase `ended`: creating an attempt, or starting a
   new one.
2. The file still names this supervisor as the one carrying the attempt:
   setting `stopping` from `draining`, setting `moving` from `stopping`, and
   marking the attempt `ended` when it gives up or once the move is done. The
   write is refused if another supervisor has taken the attempt on in the
   meantime.
3. The file still names a supervisor that is no longer running: taking the
   attempt on, which rewrites the name and nothing else.
4. The phase is `stopping`: a product's supervisor recording that its
   children are stopped.

Nothing else writes the file: the scheduler, the dispatchers, the
conversations, the dashboard, the command line and the Slack sink only read
it. A reviewer refuses a change that writes it any other way, or that writes it
under a condition other than the one listed for that write.

**Kept rather than removed.** An attempt that gives up marks the file `ended`
instead of deleting it, so the count of attempts in a row that gave up, and
the time of the next attempt, stay in the one record that every product
already reads, rather than in a second record beside it. Every reader treats
`ended` exactly as no file. The old home holds only this file and the marker
once the move is done.

**Messages during the move are not a new record.** A Slack message waits in
the Slack sink's existing queue of messages, which already keeps a message
until its conversation can take it. A message typed at a terminal is refused
with one line asking the person to send it again after the move, rather than
kept: keeping it would need a new store for something that happens once on a
machine, and the person is at the terminal to read the line.

**Size.** Piece 1 of What is built (yoyodyne-ifd.434.29.2) is expected at about
480 changed lines: the one writing function with its four conditions and their
tests, about 180; the reads in the scheduler, the dispatchers and the forward
progress reason, about 150; the refusals at the terminal, the dashboard and the
command line, and the line the dashboard and Slack show, about 150.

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

`home-move.json` outlives the process that writes it, so under
[the test for any future fix](fewer-lifecycle-states.md#the-test-for-any-future-fix)
it needs a ruling naming why none of the four lists fits. It records the
progress of one act, which steps of this one move are done, in the way a run
record holds the steps of its own run. It waits on no other role and on no
person: whichever harness process finds it finishes or undoes the move itself,
from the record alone, so it is not a follow-up. Nothing has failed while it
stands and no run has stopped for it, so it is neither a recoverable failure
nor a stop cause. And it starts no work and holds back no ready work of its
own: what holds work back during the move is `moving.json`, whose own ruling is
in the section on the record that holds every product's work. Only the code
that runs the steps writes it, through the same one piece of code that
`yoyo home migrate` uses, and it is removed when the last step is done or the
last step is undone.

A supervisor can also stop while it waits in step 3, before any step of the
move has begun: `moving.json` is there and `home-move.json` is not. A
supervisor that starts and finds the old home so never leaves the file holding
work back with nothing waiting on it. Where the supervisor the file names is no
longer running, whether it is this product's own supervisor from before it
stopped or another product's, the starting supervisor takes the file over: it
rewrites the file to name itself, only if the file still names the supervisor
that is gone, so two supervisors starting at once cannot both take it, and it
keeps the creation time and the drain limit the file recorded. It then goes on
waiting only until that limit has passed since the recorded creation time, and
gives up exactly as step 4 says, recording the attempt with what was still
running and counting it toward the three in a row. Where the supervisor the
file names is still running, the file stays with it, as step 2 says. A
`moving.json` that cannot be read is replaced by a new one marked `ended`,
recording this attempt as one that gave up and naming why; the count of
attempts in a row that gave up starts again from this one, because the earlier
count cannot be read. In every case work starts again on the old home without
anyone touching the file by hand. Restarting the clock on each start was
rejected, because repeated restarts could then hold the factory indefinitely;
ending the wait on every start was rejected, because it throws away a wait
that may be nearly done.

A step that fails is tried again after one, five, and fifteen minutes. If it
fails a fourth time, the supervisor undoes the steps already done, in reverse
order, each of them also a rename: moved worktrees are repaired again at their
old paths, and each rewritten run record gains a second migration note
restoring its old path. It then removes `home-move.json`, marks `moving.json`
`ended` with the attempt recorded, every product starts work again on the old
home, and one warning report goes to the development manager naming the step,
the error it gave, and both homes. The product does not try again until the
build changes.

If undoing fails too, the factory stays stopped, and one critical report goes
to the development manager naming the step that failed, both homes, and what
each one now holds. A factory running across two half-moved homes would lose
work, so a stopped one is the safe state. Once the cause is mended, starting
the harness again finishes the move from its record, and so does
`yoyo home migrate`.

**A run whose process has died waits for the move.** Outside a move, a command
that reads runs first settles any run whose process is gone, as
`yoyo reconcile` does, and that writes the run's record and its work item.
While `moving.json` is in any phase but `ended`, or cannot be read, no command
does this. The command shows the run as it stands and says, once, that the run
has no process behind it, that the state is being moved, and that the run is
settled after the move. `yoyo status` says it at the top of its answer; every
other command says it on standard error, where it reports a settlement today.

- **Why.** An act that writes state is refused during a move, and
  `yoyo reconcile` is refused with the rest. A command that only reads must not
  do what that one may not, and a write between the last check that nothing is
  running and the first rename could reach a file that is being moved.
- **Nothing waits longer for it.** Only a live process holding a lock counts as
  in flight, so a run whose process died does not delay the move. Its record,
  branch and worktree move with everything else.
- **Who settles it.** Once the move is done, or has given up, the scheduler's
  own sweep or the next command that reads runs settles it, exactly as it would
  have before. No repair or re-run is spent on the wait, and no new record is
  kept for it.
- **Rejected.** Allowing the settlement until the phase is `moving`, because the
  phase can change between the command's check and its write. Settling under a
  lock shared with the move, because the wait costs nothing that a second lock
  would save.

Not built: the settlement (`internal/cli/statusprocessgone.go`) does not read
`moving.json`. The check belongs in the one function every such command goes
through to settle, not in each command. It is part of piece 2 of What is built,
the supervisor's move (yoyodyne-ifd.434.29.3), at about 60 changed lines, and it
lands no later than the first build whose supervisor moves anything. Its tests:
with the file in the phase `draining` and a run whose process is gone,
`yoyo status` and one other command each write nothing and say the run is
settled after the move; with the file `ended`, the same run is settled.

### Moving it by hand

`yoyo home migrate` stays, for inspection, recovery, and override, as directing
a role individually does. It runs the same steps, refuses before touching
anything while any run is in flight, any session holds the watch lease, any
conversation has a turn in flight, or the supervisor's move is under way,
naming each, and finishes a move that `home-move.json` shows was interrupted.

**When both files are there, `home-move.json` decides.** A move whose undoing
failed leaves `home-move.json` with a step not done and `moving.json` in the
phase `moving`. The command must be able to finish that move, so there the
refusal gives way:

- Where `home-move.json` shows a step not done and no process holds the lease
  on the move, the move was interrupted. `moving.json` in any phase does not
  stop the command, and neither does one that cannot be read.
- Where a process holds that lease, the move is being carried out, and the
  command is refused, naming it.
- Where there is no `home-move.json`, no step has begun, and `moving.json` in
  any phase but `ended` refuses the command, as does one that cannot be read.

Every other refusal stands. A supervisor still running is in flight, so the
command names it, and `yoyo stop` comes first.

The command never writes `moving.json`, which keeps to its three writers. Where
the command finishes the move, the file stays in the old home, which nothing
works in any longer. Where the command's own steps fail and are taken back, the
file still says `moving` and still holds work back, and the next supervisor to
start mends it: it finds the phase `moving`, no `home-move.json`, and a
supervisor named that is no longer running, so it takes the attempt on and
marks it `ended` at once, recording it as one that gave up, because no step of
that move stands. Work then starts again on the old home.

Rejected: having the command mark the file `ended`, which adds a fourth writer
for a case the next supervisor start already settles; and leaving the refusal
as it is, which stops the one command kept for this case.

Not built. It belongs to piece 2 of What is built, the supervisor's move
(yoyodyne-ifd.434.29.3), because until a supervisor starts moves itself nothing
leaves the two files together. Its tests: an interrupted move with
`moving.json` in the phase `moving` is finished by the command; the same with
the lease held is refused; `moving.json` alone is refused; and after a move
taken back by the command, a supervisor's start marks the file `ended` and
starts work.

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
