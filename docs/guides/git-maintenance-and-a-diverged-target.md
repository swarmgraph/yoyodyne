---
id: git-maintenance-and-a-diverged-target
kind: guide
title: Git maintenance, and a target branch that diverged from the forge
covers:
    - internal/execution/gitmaintenance.go
    - internal/gitworktree/manager.go
    - internal/gitworktree/registry.go
    - internal/gitworktree/unfinished.go
    - internal/orchestrator/divergedtarget.go
    - internal/runstate/divergedtarget.go
    - internal/orchestrator/integrationresume.go
    - internal/ownership/stallreason.go
checked_at: 6939e703ab7eb2f5874215dbefe0128fe480ff8e
built: built
parent: supervisor-passes
status: active
revision: 1
changed:
    action: created
    by: architect
    at: 2026-12-13T16:00:00Z
    reason: moved out of docs/operations.md into the guides folder, a piece of splitting the operations guide by reader; the sections 'Git maintenance, and the one prune that is still yours', 'A registration a run never finished writing' and 'Unwedging a target branch that diverged from the forge' are moved as they were, with only their relative links fixed for the new folder and this opening paragraph added.
---
# Git maintenance, and a target branch that diverged from the forge

Part of: overview > supervisor > supervisor-passes

This guide is for someone looking after the Git repository the harness works in. It answers which Git maintenance the harness switches off for the processes it starts and which is still yours to run; what happens to a worktree registration a `git worktree add` never finished writing, which the harness clears and which one you have to remove yourself; and how to bring a local target branch that has diverged from the forge's back under the harness without losing the commits on either side.

## Git maintenance, and the one prune that is still yours

Git prunes worktree registrations as part of its automatic maintenance, and it
judges one stale by whether its administrative files are there — which is
exactly what a `git worktree add` has not written yet while it is still filling
the entry in. A prune reaching that window deletes the registration out from
under the add, the add fails with

```text
fatal: could not open '.git/worktrees/yoyodyne-ifd-334-0db8dc56/locked' for writing
```

and the run is lost to nothing but timing. Every worktree the harness cuts
shares the repository's common Git directory, so the prune does not have to
start anywhere near the run it takes down.

The harness holds this off in the two places it can. It never asks for
maintenance in the Git commands it composes itself, and every process it
launches — the agent, each configured check, and anything those go on to
start — carries `gc.auto=0`, `maintenance.auto=false` and
`maintenance.worktree-prune.auto=0` in its environment. The third covers the
separate task that prunes worktree registrations, which newer Git versions run
under `git maintenance run --auto` without gc and which `gc.auto` does not
switch off. So a Git command an agent runs, or one a
project's own build tooling runs inside a worktree, cannot start a prune either,
without either of them having to know that.

Nothing is written into your repository's config for this. The repository is
yours, its maintenance is yours to configure, and object GC turned off for good
in a repository that keeps growing is a cost the harness would be imposing on
your machine rather than on a run. The fence lasts exactly as long as the
process it was given to.

What that leaves is a Git command nobody here launched: `git gc` or
`git maintenance run` typed in the checkout, or a tool you started yourself.
That one is yours. Run it when nothing is in flight — `yoyo status` says what is
running — and a run cannot be caught mid-creation by it.

If runs are still being lost this way, the full fence is available and is one
command in the managed repository:

```sh
git config maintenance.auto false
git config gc.auto 0
git config maintenance.worktree-prune.auto 0
```

That closes the residual for every command in the repository, at the price of
packing and pruning objects becoming something you run by hand.

## A registration a run never finished writing

`git worktree add` registers an entry under the common Git directory's
`worktrees/` and then fills it in, one file at a time: a `locked` file saying
`initializing` first, then `gitdir`, `commondir` and `HEAD`, then the checkout
that writes the `index`, and last of all it removes the lock. Anything that
walks the bookkeeping in between reads a file that has been created and not yet
written, and Git refuses the whole command rather than skipping the one entry:

```text
fatal: failed to read .git/worktrees/yoyodyne-ifd-334-0db8dc56/commondir: Result too large
```

The listing is the obvious walker — every inspection, cleanup and sweep the
harness makes is one — but it is not the only one. A rebase, a checkout, a
branch deletion and `git worktree add` itself each walk the registrations to
check that a branch is not checked out somewhere else, and each dies over the
same entry with the same words.

**Within one harness, such a command does not cross that instant at all.** Every
Git command the harness runs that walks the registrations takes the same lease
its own creations take, in a shared mode every other reader may hold at once and
no creation may hold beside — so a rebase, a checkout or a listing waits for a
creation in flight instead of meeting the entry it has not filled in yet, and
readers never queue behind each other. A creation reads what it is writing under
the lease it already holds, so it never waits for itself. Commands that open no
registrations — the great majority, every `diff`, `status`, `log` and `rev-parse`
— take nothing and are not held back by a creation.

What the lease cannot cover, the harness runs *any* Git command again over: a
second harness on an older binary, a Git command somebody ran by hand, and a
platform with no advisory lock to take at all. The instant passes in the time
Git takes to write a handful of small files, so running the command again is
usually enough. The same instant has a second face at the other end, when the
add finishes: Git sees the entry's `locked` file, the add removes it, and Git
dies reading it — `failed to read '.git/worktrees/<entry>/locked': No such file
or directory` — so that is run again too. A removal crosses a walk the same
way, from the other side, and Git has two words for that. The entry itself can
go between Git reading it and resolving the repository through it — `Invalid
path '.git/worktrees/<entry>': No such file or directory` — and when the
removal takes the last entry, Git deletes `worktrees/` with it, so an add that
had just made the directory finds nowhere to make its own entry: `could not
create directory of '.git/worktrees/<entry>': No such file or directory`. Both
pass once the removal beside them returns, and the add has made nothing when it
dies of either, so both are run again. Those four refusals are the only ones
run again, within the same three attempts: every other answer Git gives is
believed the first time.

A command run again that way leaves nothing behind once it succeeds, so where a
watch session started the run, each re-run is written on the watch log as it is
taken: the item the run is for, the Git command (`git worktree add`, `git
rebase`, …), which attempt Git refused out of how many, and Git's own words.
It is a note on the log rather than a change in what the session is doing, so
`yoyo status` and the channel read past it; it is what tells a repository whose
runs cross each other more and more from one where they never do.

What neither can cover is the entry that stays that way. An add whose
process was killed leaves the entry exactly as it stood, and nothing Git has
clears it: `git worktree prune` skips an entry that is locked and judges an
unlocked one by its `gitdir` file, which such an entry usually has, and
`git worktree remove` finds its entry through the listing the entry breaks.
Where the file it was killed writing was `commondir`, every walk on the
repository then fails, creation included — which is how one killed add used to
stop every later run on the repository until a person removed a directory by
hand.

**The harness clears such an entry itself now, and says so.** Two things do it:
every worktree creation, just before its own `git worktree add`, and the
convergence sweep [`yoyo reconcile`](clearing-up-after-interrupted-runs.md) runs. Both
hold the registry lease the harness's own creations take, so under it an
unfinished entry cannot be a creation of the harness's own still writing; and
both leave alone an entry younger than a minute, because an add somebody else
started — a person's, or one an agent ran inside a checkout — takes no lease and
is told from a dead one only by having stopped writing. A creation waits such an
entry out rather than failing over it, and the minute is the bound on that wait
rather than its length: what it is really waiting for is the other add getting
past the one file a walk dies on, which takes milliseconds, so a creation that
meets a live neighbour is held up for about as long as that neighbour takes to
register. Only an add that has genuinely stopped costs the whole
minute, once, and is then cleared. What is cleared is the
registration alone: the branch the add made first is a branch like any other,
and a directory it left on disk is left where it is, named in the line so you
know it is not a worktree any more.

```text
cleared the worktree registration yoyodyne-ifd-334-0db8dc56, left by a git worktree add that never finished: its lock still says initializing, which the add removes only once it has checked the worktree out; the directory it named at /…/worktrees/yoyodyne-ifd-334-0db8dc56 is not a worktree any more, and is left where it is
```

A creation says it on standard error; the sweep prints it and carries it in
`--json` under `convergence.registrations.unfinished`, with an entry it kept and
why beside any it cleared. An entry is judged a killed add by two things
together: it has no `index`, because the checkout is what writes one, and it
either still carries Git's own `initializing` lock or is missing one of the
files the add writes before the checkout. A worktree added with `--no-checkout`
has no index either and is neither of those, so it is never touched.

A listing that meets an unfinished entry before it has been cleared — inside
the minute, or one Git refused over that was never a killed add — still
describes the repository without it rather than failing, saying so on standard
error:

```text
the worktree listing left out yoyodyne-ifd-334-0db8dc56, registered and not yet filled in, which Git refused the whole listing over: list worktrees failed with exit code 128: fatal: failed to read .git/worktrees/yoyodyne-ifd-334-0db8dc56/commondir: Result too large
```

That line means runs are not being lost to the entry, not that it has gone. If
it keeps appearing across sweeps, the entry is the one shape nothing clears: a
registration that *does* have an index — a finished worktree whose `commondir`
was emptied by something other than a killed add, a crash that zeroed the file,
say — and that one is yours to look at, because the checkout it names may hold
somebody's work. `yoyo status` says what is running; when nothing is:

```sh
rm -r .git/worktrees/yoyodyne-ifd-334-0db8dc56
git worktree list --porcelain   # describes the repository again
```

## Unwedging a target branch that diverged from the forge

Every catch-up and every promotion here is fast-forward-or-nothing, so a local
target branch and the remote's having both moved is the one repository state the
harness will not decide. You see it as the same line on every sweep:

```
main not caught up: main on origin is at 9f1c2ab, which does not contain the local main at 4d7e805; only a person can say which history is right
```

and the run that reached integration for that target stops with both branch
positions named rather than promoting into it. That refusal is deliberate — the
alternative is a promotion nobody can publish and an item settled as integrated
against it — but it does mean the branch does no more work until you say which
history is right. Nothing sweeps it away in the meantime, and no later
`yoyo reconcile` resolves it.

**The line holds itself while the wedge stands.** The refused promotion records
the divergence against the product — the branch, both positions, the catch-up's
own words, and the run it stopped — and a watching `yoyo work` session reads that
record at every pull and chooses nothing while it stands; a drain stops on it.
Before `yoyodyne-ifd.428.26` the line went on pulling, and every item it pulled
spent a whole development and review before stopping on the same divergence. It
is neither [the brake](choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it) nor an intake hold
somebody placed: it counts nothing, nobody placed it, and `yoyo release` does not
lift it. `yoyo status` names it on its "Needs a human" line as yours, with this
section as what settles it:

```text
Needs a human (1):
  Yours to decide (1):
    the target branch main will not catch up to the remote's, so the harness chooses no work for it: main on origin is at 9f1c2ab, which does not contain the local main at 4d7e805; only a person can say which history is right; 1 promotion refused since 2026-09-21T08:00:00Z — the operator's — follow "Unwedging a target branch that diverged from the forge" in docs/guides/git-maintenance-and-a-diverged-target.md, and the next `yoyo reconcile` that finds the branches converged lifts it; nothing needs releasing (the operator's because it is saying which history is right on a target branch that diverged from the forge, which needs rights on the protected branch no role holds)
```

Every ready item on the "Not startable" line is refused for it in the same words,
the channel repeats it every `--heartbeat` at `warning`, tagged to the operators,
and `yoyo status --json` carries the record under `standing.diverged_targets`.
**What lifts it is the branches converging**, and nothing else: the next
`yoyo reconcile` whose catch-up finds the local target level with the remote's,
or brought onto it, removes the record and says so, and the watching session
chooses again at its next poll with nothing to release. The record lives at
`projects/<product>/state/diverged-targets.json` under the state root. The target is
the branch the primary checkout is on, which is what every run promotes into, so
while one stands the session chooses nothing at all.

Runs that predate the fix in `yoyodyne-ifd.177` could produce this by losing a
cross-machine race after promoting, and a repository still standing in that state
is what this section is for. A run today cannot produce it that way: it settles
where the remote target stands before promoting, and stops without closing
anything if the remote moves afterwards. Runs before `yoyodyne-ifd.429.5` could
also produce it on a target the forge protects, by promoting onto the local
branch and then having the forge refuse or hold the merge: the local branch was
left ahead of the remote with the run's commits, which is how the product stalled
on 2026-09-20 and again on 2026-09-24. A run today lands a protected target
through its pull request and moves the local branch only by a fast-forward onto
the remote ([configuration](configuration/publishing.md#a-protected-target-lands-through-its-pull-request)).
Reaching this state now takes somebody pushing to the target directly. The
recovery is the same either way, and it is yours to run. (A queued merge landing among others used to reach this page too — as a
publication reported unconfirmable for good rather than as a wedge — until
confirmation asked whether the remote contains the promotion rather than whether
its tip carries exactly the promotion's content.)

**Which side is which.** The remote is the shared truth: the forge has it, and so
does every other checkout of the project. The commits your local branch has that
the remote does not are promotions this repository made and never published —
reviewed and integrated here, and nowhere else. Keeping the remote's history and
preserving those commits on a branch of their own is the only resolution that
discards nothing, and it is the one below. Do not resolve it the other way by
force-pushing your local branch over the remote: that throws away whatever the
remote gained, which is by definition work this repository has never seen.

1. **Stop the harness spending, and check nothing is mid-promotion.**

   ```sh
   ./bin/yoyo pause
   ./bin/yoyo status
   ```

   `pause` keeps new attempts from starting. `status` is what tells you no run is
   in the `integrating` phase: a promotion already under way holds that target's
   promotion lease, and moving the branch underneath it is exactly the race the
   lease exists to prevent. Wait for anything integrating to finish.

2. **See what each side has that the other does not**, so you are deciding about
   named commits rather than two hashes:

   ```sh
   git -C <repository> fetch origin main
   git -C <repository> log --oneline origin/main..main   # promotions the remote never received
   git -C <repository> log --oneline main..origin/main   # what the remote gained meanwhile
   ```

3. **Preserve the local-only commits on their own branch**, so nothing you are
   about to move away from becomes unreachable. Naming it after the commit makes
   the step safe to repeat:

   ```sh
   git -C <repository> branch diverged/main-$(git -C <repository> rev-parse --short main) main
   ```

4. **Put the target back onto the shared truth.** When the primary checkout is not
   on the branch, move the ref as a compare-and-swap on the commit you read in
   step 2, so a branch that moved since loses the race rather than being
   overwritten:

   ```sh
   git -C <repository> update-ref refs/heads/main <remote-commit> <local-commit>
   ```

   When the checkout is on the branch, confirm there is nothing uncommitted first,
   because the move discards changes to tracked files:

   ```sh
   git -C <repository> status --porcelain    # empty, or only your declared exports
   git -C <repository> reset --hard origin/main
   ```

5. **Let the harness go again, and confirm the wedge is gone.**

   ```sh
   ./bin/yoyo resume
   ./bin/yoyo reconcile
   ```

   The held catch-up should be absent from the sweep, and in its place the sweep
   says the divergence recorded on the branch is lifted — `main has converged
   with the remote's, and the divergence recorded on it since … is lifted` — so a
   watching session chooses work again at its next poll and runs for that target
   promote again. That is the state this recovery is for: resolvable, and back
   under the harness.

6. **Resume the approved changes the divergence stopped.** Each one is recorded
   as an integration stop of cause `diverged-target`, and its docket entry and
   blocker name the command:

   ```sh
   ./bin/yoyo triage resume <run-id>
   ```

   It carries the change on to its promotion with its approval standing and
   spends no review round, repair grant, or re-run. Asked before the branches
   are settled, it refuses, writes nothing, and names what is still diverged.

7. **Decide what happens to the preserved branch.** Its commits carry work a
   reviewer approved and this repository integrated, which the shared remote never
   received; the work items behind them carry a `Publication outstanding` line
   naming the pull request that was never merged. Open a pull request from the
   branch yourself, or file work to redo it, and delete the branch once you have.
   Nothing sweeps it for you: it is preserved work, and the convergence sweep only
   ever removes a branch whose work the target provably carries.

