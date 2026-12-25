# Operations and recovery

Running the product, and recovering it when something goes wrong, is described
in the guides below, one for each thing you might be doing. This page lists
them. Part of [yoyo's documentation](../README.md#further-reading).

## The guides

Starting, stopping, and setting up:

- [Setting up, and checking the installation](guides/setting-up.md): for
  someone installing the product or finding out why it cannot run work —
  `yoyo setup`, `yoyo doctor`, the harness's own dolt, provider login, and
  where the harness keeps its state.
- [Starting the product, and stopping it](guides/starting-and-stopping.md): for
  someone starting, stopping, or deploying the product — `yoyo start`,
  `yoyo stop`, the supervisor, and the launch agent that starts it with the
  machine.
- [A session draining to restart into a deployed build](guides/restarting-into-a-deployed-build.md):
  for someone deploying a new build while the product runs — what a watching
  session does until it restarts into it.
- [The supervisor's maintenance pass, and its checks](guides/supervisor-passes.md):
  for someone reading what the supervisor did — its maintenance pass, cutting a
  decided release, the checks on main, the forge check, and the tracker between
  machines.

Choosing what the factory works on, and the steps that are yours:

- [Choosing what the factory works on](guides/choosing-what-the-factory-works-on.md):
  for someone pausing everything, naming the epics the factory may work on, or
  holding landing on one branch.
- [Which epics the factory works on, and where a named epic stands](guides/epic-mode/which-epics-the-factory-works-on.md):
  for an operator who has named epics — what the factory does while they are
  named, and how far each has got.
- [Steps only you can take](guides/steps-only-you-can-take.md): for the
  operator — which steps only a person can take, how you are told of each,
  activating a role definition, and counting your own hand steps.

Waiting out a provider, a network, or a limit:

- [Waiting out a provider or a network](guides/waiting-out-a-provider-or-network.md):
  for the operator — a provider's usage limit, an overloaded provider, releasing
  a wait early, a provider that dies mid-run, and one nobody can reach.
- [Waiting out a network or a tracker](guides/waiting-out-a-network-or-tracker.md):
  for the operator — how runs, the merge queue, and a watching session wait out
  a dropped network or a tracker that does not answer.
- [When a provider stalls or runs out of budget](guides/when-a-provider-stalls.md):
  for the operator — a provider invocation that goes silent or runs past its
  time budget, and a Git command that runs out of time.
- [Checks and review limits](guides/checks-and-review-limits.md): for the
  operator — a run that says more than the harness keeps, a change too large
  for the reviewer, the whole of what the reviewer is shown measured before
  any check runs and the 64 KiB kept for check results, the 32 KiB limit on the
  lists that describe a change, and what a check stage may cost.

Recovering after something was interrupted:

- [Recovering interrupted runs](guides/recovering-interrupted-runs.md): for
  someone recovering after a process was killed mid-run — what `yoyo reconcile`
  settles and from where.
- [Clearing up after interrupted runs](guides/clearing-up-after-interrupted-runs.md):
  for someone reading what `yoyo reconcile` did next — publications asked about
  again, runs whose process vanished, and a run record that will not read.
- [Git maintenance, and a target branch that diverged from the forge](guides/git-maintenance-and-a-diverged-target.md):
  for someone looking after the Git repository the harness works in — the prune
  that is still yours, a half-written worktree registration, and bringing a
  diverged target branch back.

Reading where things stand:

- [Reading where things stand](guides/reading-where-things-stand.md): for an
  operator opening `yoyo status` or the dashboard — the five-answer summary, the
  Running, Working and Not startable lines, and the recurring passes over
  conversation work.
- [What waits on you, and who owns it](guides/what-waits-on-you.md): for an
  operator reading the Needs a human line — what is yours to decide, and on whom
  everything else waits.
- [The Blocked list and the problems list](guides/blocked-list-and-problems.md):
  for an operator or a script reading what `yoyo status --json` carries about
  what waits and what is wrong.
- [Why work is not starting](guides/why-work-is-not-starting.md): for an
  operator who sees ready work and nothing starting it.
- [Following a run](guides/following-a-run.md): for an operator looking back at
  the runs the harness made — what became of each, what it was sent, and what
  shipped lately.
- [Reading what the recurring tasks found](guides/reading-what-the-recurring-tasks-found.md):
  for an operator reading back, with `yoyo sweeps`, the passes the roles'
  recurring tasks made while nobody was watching.

Watching from a browser:

- [Running the dashboard](guides/running-the-dashboard.md): for an operator who
  wants to watch from a browser or read its answers from a script — starting
  `yoyo dashboard`, its token, its JSON answers, and its backlog, delivery and
  Design Documents pages.
- [Reading the dashboard page](guides/reading-the-dashboard-page.md): for an
  operator reading the dashboard's main page — what each section shows, the
  pop-ups it opens, and deciding from the page.

## Sections other documents still link to

Each heading below was a section of this page that another document still links
to. Its text links to the section that now holds it.

### [Checking the installation](guides/setting-up.md#checking-the-installation)

### [Pausing everything, and resuming it](guides/choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it)

### [Waiting out a network that dropped](guides/waiting-out-a-network-or-tracker.md#waiting-out-a-network-that-dropped)

### [Tracker export snapshots and abandoned temporary files](guides/waiting-out-a-network-or-tracker.md#tracker-export-snapshots-and-abandoned-temporary-files)

### [A tracker that does not answer a listing](guides/waiting-out-a-network-or-tracker.md#a-tracker-that-does-not-answer-a-listing)

### [Recovering interrupted runs](guides/recovering-interrupted-runs.md)

### [Unwedging a target branch that diverged from the forge](guides/git-maintenance-and-a-diverged-target.md#unwedging-a-target-branch-that-diverged-from-the-forge)

### [Reading why the scheduler has not started an item](guides/why-work-is-not-starting.md#reading-why-the-scheduler-has-not-started-an-item)

### [What became of the runs, and what remains of them](guides/following-a-run.md#what-became-of-the-runs-and-what-remains-of-them)

### [The dashboard under the product](guides/running-the-dashboard.md#the-dashboard-under-the-product)

### [Following a run, a conversation, or a branch review](guides/following-a-run.md#following-a-run-a-conversation-or-a-branch-review)
