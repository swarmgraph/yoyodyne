---
id: publishing
kind: guide
title: Configuring publishing, branches, and promotion
covers:
    - internal/config
    - internal/publish
    - internal/orchestrator
    - internal/runstate
    - internal/forgecheck
    - internal/teamclaim
    - internal/teamrecords
    - internal/workflow
checked_at: 50903404e3f296aea6d8fd7e66dca667fc3921e6
built: built
parent: configuration
status: active
revision: 4
changed:
    action: amended
    by: architect
    at: 2026-12-26T04:47:29.094009Z
    reason: The guide said a developer's separation from pushing and merging was not a boundary the harness enforces, which contradicts the overview's statement that no agent pushes or merges. The Claude Code developer run's shell is in an operating-system sandbox the harness requires, allows no unsandboxed commands, and grants no network host beyond local ports (internal/backend/claudecode/backend.go, developerSettings). The paragraph now says so and points to the guides that say what each provider's developer sandbox permits. Nothing else in the section changes.
approved:
    policy: approvals.designs
    revision: 4
    by: harness
    at: 2026-12-26T04:47:29.094009Z
    reason: confirmed by the harness in conversation chat-ee970aa4b11dce70216998b190391b4d, turn 68, for document-68.1 under the automatic approval policy
---
# Configuring publishing, branches, and promotion

Part of: overview > configuration

This guide is for an operator setting up or changing, in
`.yoyodyne/config.yaml`, how a finished change leaves this machine and lands.
It answers how a finished branch reaches the remote, what to do when you cannot
push to it, which branch is authoritative, what publishing needs from the
machine, how this factory tells that a landed change is live, and how one
repository is worked from more than one machine. What
happens when two promotions race for the same target is in
[losing a race for the target branch](target-branch-races.md), and how a merge
queue lands approved changes one at a time is in
[integrating through a merge queue](merge-queue-integration.md). The last
section here says which delivery workflow definition a run follows from claim
to landing, how a project writes its own copy, and how to turn it off.

[The configuration index](../../configuration.md) lists the other configuration guides.

## Publishing through pull requests

This section is about run branches and their pull requests. A release tag is
published separately, under `approvals.releases`. Under
`human`, the default, a person cuts a release with `make release` and pushes
its tag. Under `automatic` the supervisor's maintenance pass cuts a release the
Lead Product Manager decided, once its notes and readiness stamp are on `main`,
and pushes the tag alone under the harness's identity. It needs neither of the
settings below. [Cutting a decided release](../supervisor-passes.md#cutting-a-decided-release)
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
   target branch. Nothing about what a change must pass changes: the same passing
   checks, the same independent-reviewer evidence, and the same fast-forward rule
   that integration requires are required before the merge too, and the remote target is checked again right
   before the call, so a target that moved in the meantime refuses the merge
   rather than having the forge reconcile it. That holds of a merge
   [reissued after a dropped connection](recovery.md#waiting-out-a-network-that-dropped)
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
given a credential, a tool, or a request to push or merge. For the reviewer that
is a hard boundary — it can only read: on Claude Code its shell runs nothing but
read-only Git commands, in a sandbox with the worktree refused for writing and
no network, and on Codex it runs under Codex's read-only sandbox. So the role
whose verdict authorizes a merge has no way to perform one, and cannot be talked
into merging something the checks would have refused.

For the developer it holds too, by a different means. A developer has a shell in
its worktree, but the harness runs that shell in an operating-system sandbox. On
Claude Code the run does not start if the sandbox is unavailable, no command may
run outside it, and its one network grant is local ports: it names no remote
host, so the developer cannot reach the forge to push a branch or to open or
merge a pull request, whatever `gh` you have authenticated. The contract in the
developer's prompt says the same, but nothing rests on the prompt alone. [What a
provider session is held
to](../providers/what-a-provider-session-is-held-to.md) and [the check
environment](check-environment.md) say what each provider's developer sandbox
permits. What also holds is that your local target branch is authoritative: work
an agent pushed by itself is not integrated by having been pushed, and a pull
request merged behind the harness's back moves the remote away from the local
branch, which the harness's own check of the remote target then refuses rather
than force-resolves.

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
runs only for a project whose `approvals.publishing` is `automatic`. None is
started while the state is being moved to the new home. Each check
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
  [chooses no work](../git-maintenance-and-a-diverged-target.md#unwedging-a-target-branch-that-diverged-from-the-forge)
  until a `yoyo reconcile` finds the branches converged.

A remote branch that moves while the catch-up is reading it — another merge
landing on top a moment after the one being looked for — is not a reason to
hold: the harness reads it again, a few times at most, and catches up to where
it now stands, which carries everything the earlier tip did.

A merge that landed after its run had finished, and any catch-up that was held,
are swept by `yoyo reconcile`, which also removes the leftover local branches of
settled runs whose work the target already carries. Catching a branch up takes
that branch's promotion lease, so it never races a run promoting into it.

The same catch-up is made immediately before every developer run, so a run
starts from the target the remote has now, other people's merges included,
rather than from wherever the local branch last stood. If the remote cannot be
reached, the run starts anyway, from the target the last fetch left. Either
way the run's record names the commit it started from and whether it was
fetched for the run, and a note on the work item says the same; where the fetch
failed, both say why and how long before the run the target was last fetched,
and `yoyo status` shows it on the run. A catch-up held for one of the reasons
above starts the run from the local branch as it stands, with the reason named.
The time of the last successful fetch of each target is kept in the repository
under `refs/yoyodyne/fetched-target/<branch>`.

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
is [waited out and asked again](recovery.md#waiting-out-a-network-that-dropped) first, so
an outstanding publication over a dropped connection is one that went on being
dropped rather than one reset the next attempt would have survived. The change is integrated where
it counts; only its publication is unfinished, and it is reconciled by hand.
Nothing is ever force-pushed to resolve it. On a protected target the same
failures leave nothing integrated, so the run stops rather than closing the item;
the next section says how.

### Reviews and comments on a pull request waiting for you

While a pull request waits for a person to merge it, under
`approvals.integration: human`, each check of the forge reads every review and
comment a person left on it that no check has acted on yet, whatever the
harness pushed in between, and nothing is acted on twice. A change request you
leave while a repair round is working, or while the harness brings the pull
request up to date, is dated before that round's push, and it still starts the
next round; the developer is told when the head it answers against was pushed,
so it can see whether that head already answers you. The run's record keeps how
far the checks have read the request, as the forge's own time of the newest
piece acted on and the forge's number for every piece at exactly that time, and
the forge's number for each review and comment the harness acted on, and that
is all it goes by. The harness's clock is never compared with the forge's, so a
difference between them neither hides anything nor shows it twice. GitHub lists
reviews, comments on lines and other comments separately, so a review can reach
the harness after a comment written later than it, and it is still acted on.
A record written by a build from before this was kept, which shows feedback
acted on but not how far it was read, is read from the time its head was last
pushed. What a person wrote is read, whichever forge account they wrote
it under, so your own review is read even where the harness publishes under
your account.

Only the harness's own words are left out, and it tells them apart without
looking at the account. Every pull request description and comment it writes
ends with a hidden line, `<!-- yoyodyne: product <id>, machine <id>, forge
account <name> -->`, which the forge does not show; and the run's record keeps
the forge's number for each comment it wrote. A review or comment is left out
when its number is on that record, or when it carries a hidden line naming your
product. The record catches a harness comment you edited the line out of; the
line catches a comment the forge took after the harness stopped waiting for its
answer, and anything another copy of the harness working the same product
wrote. If you copy the line into a comment of your own, that comment is left
out too.

- **A review that requests changes, or a comment on a line of the change,**
  starts a repair round on the same run, in its kept worktree, counted against
  its repair budget (`execution.repair_attempts_before_replan`). The developer
  is given the feedback with who left it and when, as evidence about the
  change; it does not widen what the run may change and grants no protected
  path. The repaired change goes through the configured checks and the
  independent reviewer again, and only an approved change is pushed to the
  same pull request. One round answers at most 20 requested changes, the
  oldest first; any more are recorded on the run as carried, and the check
  after the repaired change is pushed starts a round for them. A round needs a
  free developer slot; without one the feedback waits for the next check. Where the repair budget is already spent,
  the run stops in the ordinary way with the feedback kept, and the development
  manager decides what happens next.
  While the item is in an epic you named, the change request is first judged
  against the epic, and only one judged inside it is repaired; see
  [a change request on a member's pull request](../choosing-what-the-factory-works-on.md#a-change-request-on-a-members-pull-request).
- **An ordinary comment on the pull request** goes on the development
  manager's list as a report addressed to her, because a comment is as often a
  question as a request. No repair round starts for it.
- **An approval** is recorded on the run and the item as information. It never
  stands in for the independent review and never changes what the item is for.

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
  [retry budget](target-branch-races.md#losing-a-race-for-the-target-branch).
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
it. That happened twice in one week, and both times every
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

## Telling that a landed change is live: `release`

Landing on the target branch is not always the end of a change. A service is
done when the change is running where people use it. `release` says how this
factory tells, and `yoyo item live <item>` answers it. The director, which runs
several factories as a set, reads that answer with `--json` to know when one
factory's part of a change that spans products is done
([the director design](../../designs/director.md#8-done-for-a-part-and-holding-an-item-behind-a-part-in-another-factory)).

```yaml
release:
  by: live_check
  live_check: [scripts/is-live, --service, api]
```

`by` takes one of three:

- **`live_check`**: the harness runs the command in `live_check`, a program and
  its arguments, without a shell. It runs from a temporary folder of its own,
  removed afterwards, with the landed commit in the variable `YOYO_COMMIT` and
  the environment every check starts with. A program named by a relative path,
  such as scripts/is-live, is found in the repository; a bare name is looked
  up on the search path. Exit 0 says that commit, or a later one, is live; exit 1
  says it is not live yet; any other exit code, a program that cannot start, or
  a check still running after 60 seconds is a failed check, and the answer says
  what it printed.
- **`person`**: a person records that the change is live, naming the item, with
  the command for a step only a person can take:
  `yoyo gate record live --for <item> --did "what you saw"`.
- **`merged`**: the change is live once it has landed on the target branch.

A factory with no `release` section counts as `person`, because landing alone
is enough only for a factory marked `merged`. `live_check` with no command, a
command with any other `by`, and any other word are refused when the
configuration loads. A layer that names the section replaces an inherited one
whole.

`yoyo item live <item>` gives one of four answers: not landed, landed and not
live, live, or the live check failed. It names the landed commit, when the
answer was judged, and why, in your local time. `--json` carries the answer as
`not_landed`, `landed_not_live`, `live` or `check_failed`, with `commit`,
`judged_at` and `detail`. An item is landed when a commit recorded for one of
its own runs is on its target branch, read as epic status reads it.

The last answer for each item is kept for five minutes under the product's
state folder, in `item-live`, so several readers asking at once run the check
once: a reader that asks while another is judging waits for that answer. So a
new deployment, or a person's record, is seen once the kept answer is five
minutes old. A change to `release` is judged afresh at once. The kept answer is
only a cache; deleting it costs one more run of the check.

Another factory on this machine reads the same answer to hold its own work: an
item whose description has a line `waits-on-factory: <factory>:<item>` is not
started until the factory named answers live for that item
([work held behind an item in another factory](../work/choosing-the-work.md#work-held-behind-an-item-in-another-factory)).

This adds the `release` configuration key. A part of the product still running
a build from before it refuses a file that carries it; `yoyo config validate`
and `yoyo doctor` name any such part.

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
([working alongside other contributors](../../designs/working-alongside-other-contributors.md#5-two-factories-and-the-same-work)).
With it off, the harness works the repository alone: it takes no claim on the
remote, reads no team pause, and no start of new work waits on the remote.

With it on, the harness claims each item on the shared remote before it starts
it, so two factories never do the same work:

- **Taking.** Before a fresh run claims an item in the tracker, the harness reads
  the intake hold, fetches the claims and the team pause from the remote
  (`execution.remote`) in one fetch, and pushes `refs/yoyodyne/claims/<item id>`
  with a lease that fails if the reference already exists. While the team pause
  (`refs/yoyodyne/pause`, set and cleared with
  [`yoyo pause --team`](../choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it)) is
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

Which of the two a run reads is the
[integration policy above](#publishing-without-automatic-integration), exactly as it is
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

The checks and the independent review are not among the things a file can
rearrange away. A definition that can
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
a resumed run earns its checks and its review again, and no definition has a transition from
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
