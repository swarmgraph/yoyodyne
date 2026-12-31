---
id: configuration-services
kind: guide
title: Configuring the services the product starts
covers:
    - internal/config
    - internal/supervise
    - internal/dashboard
checked_at: c4201cd3573f74716c13f74ae8fac7b8e86329ed
built: built
parent: setup
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-16T13:38:37.499324Z
    reason: 'Merging the designs into one per subject (yoyodyne-lssw.3): the observability and dashboard design has been replaced by the single dashboard design, so this section''s one link now points at that design''s Web security section, which states the same rules. The word ''cadence'', which the wording check refuses, is replaced with plain words of the same meaning. Nothing else changes; the text is copied from main at c4201cd3.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-16T13:38:37.499324Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 6285, for document-6285.1 under the automatic approval policy
---
# Configuring the services the product starts

Part of: overview > configuration > setup

This guide is for an operator choosing which parts of the product the
supervisor starts and keeps running, through the `services` section of
`.yoyodyne/config.yaml`. It answers what each entry starts, when the factory
is said to have stalled, and how the dashboard's entry is set: its address,
who may reach it, and its tokens. [Writing a project
configuration](setup.md) holds the rest of the file.

## Services

Slack, the dashboard, the scheduler, and the maintenance pass are parts of one
product rather than independent small tools, and `services` is where a product
declares which of them it runs. It is the
[management-and-supervision design's](../../designs/management-and-supervision.md)
supervision tree written down: one supervisor per product, and these are its
children, started together by
[`yoyo start`](../starting-and-stopping.md) and stopped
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
| `dashboard` | the read model served to a browser, which also takes the operator's own approve, decline, answer to a role's question, ask, and judgment of a passage from a person's own token ([deciding from the page](../reading-the-dashboard-page.md#deciding-from-the-page)) | off |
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
check a `yoyo work --watch` you started yourself would pass.

**`services.slack` requires reporting to be on.** A sink started for a project
whose [`slack`](agents.md#reporting-to-slack) section is off reads a stream and then
discovers it has nowhere to post, so enabling the service over reporting that is
off is refused when the file loads, naming both ways out. Whether the two tokens
are actually stored cannot be read from the file; `yoyo doctor` asks, under
`service:slack`, and a service enabled with its tokens missing is a warning
carrying the command that stores them — the same command its `slack-secrets`
finding carries, because both are one question asked of the same two files.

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
of it. The operator's pause is never a stall, nor is the move of the state to
the new home, and neither is a product whose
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
[dashboard design's](../../designs/dashboard-design.md#web-security)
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
  can read it. `keychain` and `file` each name a file readable by you alone, in
  the harness's services folder, which no session the harness starts can read,
  under a name that carries the product: for `keychain` the file
  `<state root>/services/secrets/yoyo-dashboard.<product id>`, beside the Slack
  tokens and named as its login keychain entry was in earlier builds, which the
  product's start moves it out of; for `file` the file
  `<state root>/services/dashboard-<product id>/dashboard.token`.
  `yoyo dashboard`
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
- **`serve`** is whom the product's dashboard serves: `own`, its own page on
  `port`; `machine`, only the
  [one dashboard](../../designs/one-dashboard.md) every factory on this machine
  is shown through, with no page of its own; or `both`. Left out, as the file
  `yoyo init` writes leaves it, it is `machine` while `yoyo director start` has
  the one dashboard running for this machine home, and `own` otherwise, so a
  factory follows the director's one dashboard as it is started and stopped;
  `yoyo doctor` says which it uses, and why. State `own` to keep the factory's
  own page whatever the director runs. Under `machine` the dashboard neither
  reads nor needs the token `token` names, so an empty or missing store does
  not stop it starting. Serving the one
  dashboard adds a loopback port no browser is told, which answers only a
  secret the dashboard makes at each start and grants nothing the page does
  not already hold ([serving the one
  dashboard](../running-the-dashboard.md#serving-the-one-dashboard)). Only the
  dashboard the supervisor starts reads it, and a change to it is applied by
  the supervisor replacing the dashboard.

**A bind outside loopback with a generated token is refused when the file
loads**, with the reason, because a token printed to this terminal is exactly
what another device cannot read. With a stored token such a bind loads, and the
dashboard refuses to listen on it, since it listens only on this machine.
Every other rule holds at every address: the token is required on every
request, Host and Origin are checked against the bound address and the allowed
hosts, and the shared token reads and never acts. The shared token acts on nothing at
any address: the only acts the page takes are [the operator's own approve,
decline, and ask](../reading-the-dashboard-page.md#deciding-from-the-page), and each still needs
a person's own bound token and the grant the decision needs, wherever the page
is reached from. Transport is plain HTTP in V1, so the opt-in is for a network
you trust.

`yoyo doctor` reports the dashboard under `service:dashboard`: off, on with a
generated token, or on with a supplied token that it looks for in the store the
entry names, held to the checks the dashboard makes, a file others can read
refused — without ever opening the file or printing the token. A supplied token that is not there is a warning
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
[Working on yoyo itself](../developing-yoyo/running-the-checks.md#what-a-checkout-needs-besides-go)
names Node as the development dependency this is about.

**[`yoyo start`](../starting-and-stopping.md) is what
acts on this section.** It starts the product's supervisor, which reads the
section and starts every enabled part: the Slack sink as `yoyo slack ensure`
starts it, the dashboard as `yoyo dashboard` on this entry's `port`, and the
scheduler as `yoyo work --watch` under its own watch lease
([the dashboard under the product](../running-the-dashboard.md#the-dashboard-under-the-product)
says how the dashboard is confirmed, where its token is, and which of these
settings it applies while it runs). The product's dashboard listens on this
entry's `bind` and answers to its `allowed_hosts`; one started by hand binds
`127.0.0.1` and reads neither. `token` it reads whether or not the entry is
enabled, so that
[a stored token outlives a restart](../running-the-dashboard.md#watching-from-a-browser-the-dashboard).
Declaring the whole section now is what lets that command and the resident that
starts with the machine read one statement rather than two.

**The maintenance pass is the supervisor's own**, not a process it starts:
every `services.maintenance.every` — ten minutes by default, a minute at the
shortest, measured from the last pass as how often a recurring task runs is — it
runs `yoyo reconcile`, answers the restart requests program managers made, and
takes up a build deployed over the supervisor, restarting nothing while the
provider cannot be reached or is not logged in. Each pass is recorded in the
sweep log under the name `maintenance`, which is why a
[recurring task](recurring-tasks.md) may not take that name.
[The maintenance pass](../supervisor-passes.md#the-supervisors-maintenance-pass) says what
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
which is the limit [the design on keeping the store small](../../designs/tracker-store-size.md)
sets. The pass reads the size from the disk and the listing times from the log
of tracker calls every harness process keeps, over the hour before the pass,
so the check asks the store nothing. Within both, the pass's `limits` step says
the figures; past either, it says which and by how much, with the setting that
bounds it, and warns the development manager once, and again only when what is
past its bound changes. Each bound is read on its own.
