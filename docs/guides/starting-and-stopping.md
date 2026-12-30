---
id: starting-and-stopping
kind: guide
title: Starting the product, and stopping it
covers:
    - internal/cli/product.go
    - internal/cli/forgereach.go
    - internal/supervise
    - internal/launchd
    - internal/maintenancejob
checked_at: 4623f8889600829d92dfd079cac049f459b66805
built: built
parent: supervisor
status: active
revision: 1
changed:
    action: amended
    by: architect
    at: 2026-12-08T20:09:42.018309Z
    reason: 'Places this guide under the supervisor part description, which already links down to it, as part of placing every document that has no parent (yoyodyne-fq4h). Two sentences change: one that named a fix only by its number now says what the fix did, and ''cadence'' becomes ''how often it runs''.'
approved:
    policy: approvals.designs
    revision: 1
    by: harness
    at: 2026-12-08T20:09:42.018309Z
    reason: confirmed by the harness in conversation chat-a06587022b9caf04cbbb20d8f6fe8c13, turn 5716, for document-5716.1 under the automatic approval policy
---
# Starting the product, and stopping it

Part of: overview > supervisor

This guide is for someone starting, stopping or deploying the product. It answers how `yoyo start` and `yoyo stop` bring the product's parts up and down; how the supervisor keeps each part running and when it leaves one down; how a program manager asks for a part to be restarted; how the launch agent starts the product with the machine, and how to check it or turn it off; why `yoyo start` will not leave the product inside a sandbox that cannot reach GitHub; how the old maintenance job is retired; how a landing is rebuilt into the binary and reaches every part with nobody restarting anything; and what it means when more than one copy of a part is running.

A person starts the product once, with one verb, and stops it with one:

```sh
yoyo start    # the supervisor, and through it every part the configuration enables
yoyo stop     # the supervisor, then every part, in order
```

Slack, the scheduler, the dashboard, and the maintenance pass are parts of one
product rather than tools each started by hand, and the configuration's
[`services`](configuration/configuration-services.md#services) section is where a product says which
of them it runs. `yoyo start` starts the product's supervisor — one process per
product, detached into a session of its own so it outlives the terminal — and
the supervisor reads that section and starts every enabled part the way that
part is started alone: the Slack sink exactly as
[`yoyo slack ensure`](setting-up.md#checking-the-installation) starts it, from this product's
own stored tokens into that one process and nowhere else; the dashboard as
[`yoyo dashboard`](running-the-dashboard.md#the-dashboard-under-the-product) on
`services.dashboard.port`; the scheduler as
[`yoyo work --watch`](work/decisions-and-watching.md#watching-instead-of-draining) under its own
watch lease. Each start is lease-checked, so a part that is already running is
taken as it is rather than started twice, and a part started here holds exactly
what it holds started by hand. The verb waits for the supervisor to record what
came up and says so, one line per part:

```text
started the supervisor for yoyodyne as pid 48211, logging to …/projects/yoyodyne/state/supervisor/supervisor.log
  slack: running as pid 48214, logging to …/projects/yoyodyne/state/slack/sink.log
  dashboard: running as pid 48216, serving at http://127.0.0.1:8765/ (ready since 2026-09-29 10:00 PDT), its token in …/services/dashboard-yoyodyne/token, which `yoyo dashboard token` prints, logging to …/projects/yoyodyne/state/dashboard.log
  scheduler: running as pid 48215, logging to …/projects/yoyodyne/state/scheduler.log
  maintenance: the supervisor's own pass, every 10m0s; next at 2026-09-29 10:10 PDT
stop it with `yoyo stop`; `yoyo status` says how each part stands
```

The dashboard is counted as started only once it has accepted a request
carrying its token, and its line says where it serves, whether it is ready,
and where a person reads its token — never the token itself; [the dashboard
under the product](running-the-dashboard.md#the-dashboard-under-the-product) says how. The maintenance pass is no process at all: it is
[the supervisor's own periodic pass](supervisor-passes.md#the-supervisors-maintenance-pass), and its
line says how often it runs and what its last pass came to.

**A second start while the product is running says so and does nothing.**
Whether a supervisor is running is its lease's answer, an advisory lock the
operating system drops when its holder dies, so a supervisor that was killed
leaves nothing to clean up and the next `yoyo start` simply starts one.

**The supervisor keeps each part running, within bounds.** It looks at every
part every few seconds. A part that dies is started again after a backoff that
doubles from a second and is capped at thirty; a part that dies within two
minutes of a start five times in a row is, on the sixth, left down and shown as
**degraded** — on `yoyo status`'s "Needs a human" line, under the harness's
head, since a part left down is the harness's to bring back rather than the
operator's, with the reason the supervisor recorded, and in the channel's hourly
lines, which read the same model:

```text
Needs a human: nothing
Waiting on the harness (1):
  the scheduler service is degraded: died 6 times within 2m0s of being started, most recently at 2026-09-19 05:03 PDT, so it is left down — the harness's — the supervisor has stopped restarting it; fix the cause, then `yoyo stop` and `yoyo start` bring it back, or start the part by hand and the supervisor takes it back
```

A part that cannot be started at all — the Slack service with this product's
tokens not stored — is degraded at once with that reason rather than the bound
being spent finding out five times; `yoyo doctor` names what to store. A part
that ran longer than two minutes and then died is not a part that cannot
start, so its count begins again. `yoyo status --json` carries the whole record
under `standing.services`: whether a supervisor is running, and each part's
state, process, log, and reason.

**The supervisor's own death leaves the parts running.** They are processes of
their own with recorded presence — the sink's presence record, the watch
session's holder stamp — and the next `yoyo start` finds each through its lease
and takes it back rather than starting it again; the line says `running,
reattached`. A part somebody starts by hand while the product is up is taken
back the same way, which is also what brings a degraded part back once its
cause is fixed.

**A program manager may ask for a part to be restarted, and the supervisor's
maintenance pass is what acts on it.** A
[program manager](../designs/program-manager.md) that thinks one of the four parts
should be restarted ends its reply with one `yoyodyne-restart` block naming the
part and why. The harness writes that down as a durable request under the state
root — at `projects/<product>/state/program-managers/restart-requests.jsonl`,
recording the instance, the part, when, and the conversation turn that asked —
and does nothing else: no instance restarts, stops, or signals a process. A part
the section does not declare is refused naming the four, and each instance has
at most one open request per part: a second while the first is unanswered is
refused naming the first. While it is open the request is carried in
`yoyo status --json` under `standing.program_managers` as the instance's open
`restart_requests`.

The [maintenance pass](supervisor-passes.md#the-supervisors-maintenance-pass) answers every open
request at its next pass, and appends what it did to the request as its
`answer`. It treats a requested restart as a death: the part is stopped,
counted against the same five-in-two-minutes bound, and started again after the
backoff its failures earned, so a stream of requests leaves a part degraded
rather than bouncing it without end. Four things are answered with nothing
done, saying why: a part that is down or degraded is left as it stands; the
scheduler is never stopped, because stopping it puts down every run it hosts
until it is started again — each is kept and continued then, but none moves
meanwhile; a
part that is not a process the supervisor starts — the maintenance pass
itself, or a part that is off — is named as such;
and nothing is restarted while the provider cannot be reached or is not logged
in. The program manager is told at the time it asks that a request is recorded
and not yet acted on, so it never reports a part as restarted. A request waits
on the pass rather than on you, so it is not on the "Needs a human" line; to
restart a part yourself, `yoyo stop` and `yoyo start` are still the verbs.

**`yoyo stop` stops the supervisor first**, so nothing restarts a part on its
way down, and then the parts in the reverse of the order they were started in,
waiting for each to let go of its lease. A part that is not running is reported
so, and the parts are stopped whether or not a supervisor was running — a
supervisor that died left them running, and this is what stops them. Stopping
the scheduler does not cancel the runs it is hosting: each is stopped for a
restart, as a move onto a new build stops it. A step the harness had started,
such as committing what the developer wrote, is let finish first; the run stays
in flight with its item claimed and its branch, worktree and developer session
kept; and its item's notes say it was stopped for a restart. The next
`yoyo start` takes each such run up at its first pull, ahead of new work, and
continues it from its kept branch, so its item is never given back to a fresh
start from main. The same holds for a `yoyo run` process, or any other process
carrying a run, that is asked to stop with Ctrl-C or a signal from outside.
Until the product is started again, `yoyo status` lists each such run with no
process behind it and says it waits for the next start, and lists under
"Claimed, with no run working on it" any claimed item whose run has ended. An
item marked in progress that never had a run is listed apart, under "Marked in
progress, with no run on record", because nothing of it stopped;
[`yoyo reconcile`](recovering-interrupted-runs.md) says which of those claims
it left as they are. A scheduler that has not let go of its lease when the wait
runs out is forced to stop, and the runs it was carrying are kept for the next
start to continue, as a forced restart keeps them. When what you want is for
the runs to keep what they have and carry on without the product going down,
[`yoyo pause`](choosing-what-the-factory-works-on.md#pausing-everything-and-resuming-it) is
the verb and the product stays up.

**The product starts with the machine through a launch agent.** On macOS,
[`yoyo setup`](setting-up.md#setting-up-with-yoyo-setup) ends by offering to install one: a
per-user launchd job, `com.yoyodyne.supervisor.<product>`, under
`~/Library/LaunchAgents`, whose program is the supervisor verb itself —
`yoyo start --foreground --config <this checkout's configuration>`, from the
binary that installed it — rather than a script. It is loaded at once and at
every login, so a machine restart brings the product up with every part the
services section enables, and nothing is typed by hand. Its settings are chosen
for the history of the job it replaces:

- **`AbandonProcessGroup` is true.** The parts the supervisor starts are sessions
  of their own and survive it by design, to be reattached by the next one; a
  launchd job without this setting tears down its whole process group when it
  exits, which once killed every watch session and Slack sink the old
  maintenance job had started, 77 times.
- **`KeepAlive` restarts it only after an unsuccessful exit.** `yoyo stop` stops
  the supervisor cleanly and it stays stopped; a crash is restarted by launchd.
  A supervisor refused because another already holds the product's lease exits
  cleanly too, so an agent loaded beside a supervisor started by hand does not
  restart every few seconds for as long as that one runs.
- **Its environment is the installing shell's `PATH`**, any override of where the state is kept
  (`YOYODYNE_STATE_HOME`, `XDG_STATE_HOME`), and `XDG_CONFIG_HOME`, which the
  tools it runs read their own settings by, so the parts find `git`, `bd`,
  `make`, and the provider, and read the same state your own commands do.
  Nothing else is carried, a Slack token least of all. Its output goes to the
  supervisor log `yoyo start` names.

Where the agent is loaded for this checkout, `yoyo start` asks launchd to start
it (`launchctl kickstart`) rather than detaching a supervisor beside it, so the
machine has one way the product is launched. Running `yoyo setup` again reports
the agent already installed; an agent that reads differently — a moved binary or
checkout — is replaced and reloaded after asking, which restarts the supervisor
and leaves its parts running to be reattached. A difference in the `PATH` alone
is not a replacement, so a walk from another shell cannot swap a working agent's
tools out; to change the `PATH` it carries, remove the agent and run
`yoyo setup` from the shell whose `PATH` it should have. A walk answering itself
with `--yes` installs the agent only where `--launch-agent` asks for it, and
where a service is turned on its step says the supervisor installs the agent
when it starts. The step names the command that removes it, which also turns it
off in launchd so the supervisor does not put it back:

```sh
launchctl bootout gui/$(id -u)/com.yoyodyne.supervisor.<product>
launchctl disable gui/$(id -u)/com.yoyodyne.supervisor.<product>
rm ~/Library/LaunchAgents/com.yoyodyne.supervisor.<product>.plist
```

**Saying no is kept.** Above its question `yoyo setup` says: "If you say no,
the supervisor will not install it either. `yoyo setup --launch-agent` changes
that later." A person's no is recorded as a decline in `launch-agent.json` in
the product's supervision folder, and the supervisor writes no agent while it
stands. A walk answering itself records none. `yoyo setup --launch-agent`
clears the decline, turns the agent back on in launchd where it was turned off
(`launchctl enable`), installs and loads it, and says each of these it did.

**The supervisor puts a missing or stale agent back.** On every maintenance
pass, its `launch-agent` step writes the agent itself, as `yoyo setup` would
write it, where a service is turned on, launchd does not list the agent as
turned off, no person declined it, neither the configuration file nor the
binary is under a temporary folder, and fewer than three writes were made in
the last 24 hours ([the design](../designs/launch-agent-kept-by-the-supervisor.md)).
A missing file is written; one naming an older binary, a program that does not
exist, or another configuration file that no longer exists is written over; one
differing only in its `PATH`, or naming another checkout's configuration file
that exists, is left alone. It never loads, unloads or restarts the job, and
runs launchctl only to read which jobs are turned off, so what it writes takes
effect at the next login. Each skip, write and failure is said on the step with
its reason and kept in `launch-agent.json` in the product's supervision folder.
So removing the file alone does not keep the agent away for long; turning it
off in launchd, under *Turning it off* below, does, because the supervisor
leaves an agent turned off that way alone.

**Checking it is in place.** After `yoyo setup`, either of these shows it:

- `yoyo status` has an `at login:` line under the services section saying the
  launch agent starts the supervisor when you log in. For 24 hours after the
  supervisor wrote the agent, the line says that instead, once: that the
  supervisor wrote it, where, at what local time and why, such as "because it
  was missing" or "because it named a binary that no longer exists", and that
  the factory now starts when you log in. Then it goes back to the ordinary
  line. If it says nothing starts it, it says why: the supervisor writes it at
  its next maintenance pass, its write failed and with what error, the file
  keeps going missing, the configuration or binary is under a temporary
  folder, another checkout's agent is there, a person declined it, or this
  system has no launchd. To install it at once, run `yoyo setup --launch-agent`
  from an ordinary terminal: an AI session's sandbox cannot write
  `~/Library/LaunchAgents` or load the agent. Running it again where the agent
  is already installed changes nothing and says it is already installed.
- The management roles are told the same thing. The factory health reading they
  are handed carries the same answer, and where nothing starts the supervisor
  while any service is enabled it lists that as one problem, saying why in the
  same words, until the agent is installed. The harness owns it while the
  supervisor's next pass will write the agent; the development manager owns it
  when a write failed, the file keeps going missing, the configuration or
  binary is under a temporary folder, another checkout's agent is there, the
  system has no launchd, or no supervisor is running to write it. It is not
  listed where you turned the agent off or a person declined it.
- `launchctl print gui/$(id -u)/com.yoyodyne.supervisor.<product>` prints the
  job; it fails with "Could not find service" when the agent is not loaded.

After the machine restarts and you log in, the `supervisor:` line in
`yoyo status` says the launch agent started it when you logged in, and when the
machine started, so you can see the product came back by itself.

**Turning it off.** Unload the agent and turn it off in launchd, which keeps
that across restarts:

```sh
launchctl bootout gui/$(id -u)/com.yoyodyne.supervisor.<product>
launchctl disable gui/$(id -u)/com.yoyodyne.supervisor.<product>
```

The product then stays down after each restart until `yoyo start` is typed,
`yoyo status` says the agent is turned off, and the health check does not ask
anybody to install it. The removal command further up turns it off the same
way. Removing the agent's file alone does not keep it off: while any service is
turned on, the supervisor's next maintenance pass writes the file back, and it
starts again at the next login.
To turn it back on, run `yoyo setup --launch-agent`, which runs
`launchctl enable gui/$(id -u)/com.yoyodyne.supervisor.<product>` itself before
loading the agent, and says it did. `yoyo stop` on its own stops the product
until the next login or `yoyo start`, and leaves the agent installed.

On a platform without launchd, the step says so and `yoyo start` is typed after
each restart.

**`yoyo start` never leaves the product inside a sandbox that cannot reach
GitHub.** A supervisor `yoyo start` detaches keeps the macOS sandbox of the
shell it was typed in, if that shell has one, and so does every part it starts.
An AI session's shell is such a sandbox, and inside it no Go program, `gh`
included, can verify GitHub's certificate: every check of GitHub fails with
`x509: OSStatus -26276`, among them the check for pull requests merged outside
the merge queue, so those changes are never closed out. So on macOS `yoyo start`
first checks that this shell can verify a certificate, which reaches no network,
and, when the product publishes automatically or sets
`execution.upstream_branch`, also makes one connection to GitHub. Where either
fails that way, it starts the supervisor through the installed launch agent,
which launchd runs outside the calling shell, and says so; with no launch agent
installed for this checkout it refuses, says why, and names the command to run
from an ordinary terminal: `yoyo setup --launch-agent`. Any other failure of the
connection, such as no network, changes nothing and the supervisor starts as
usual. A start through a loaded launch agent is never refused, because launchd
starts that supervisor outside the sandbox.

A supervisor already running that way says so in its log and files one warning
for the development manager. Once its forge checks all fail on the certificate
store, `yoyo status` and the dashboard show it once, as a stop of the whole
factory, naming the cause and the fix: `yoyo stop`, then `yoyo start` from an
ordinary terminal. While the merge queue cannot verify GitHub's certificate,
its pass stops and says so rather than building an entry whose pull request may
already be merged.

**Starting the supervisor retires the operator's old maintenance job.** Before
the supervisor, a launchd job of the operator's own, `com.yoyodyne.maintenance`,
ran a script every ten minutes that started and restarted the scheduler,
restarted the Slack sink, started the dashboard, ran `yoyo reconcile`, and
rebuilt `./bin/yoyo` after a landing. Beside a supervisor it is a second manager of
the same processes, and the two start, kill, and restart them against each
other: on one day its bounce-when-idle step killed the watch 32 times,
cancelling the pulls and recurring passes in it. So `yoyo start` — and the
foreground supervisor, whichever starts first — boots that job out of launchd
and removes its property list from `~/Library/LaunchAgents`, and says so:

```text
retired the operator's maintenance job com.yoyodyne.maintenance, a second manager of the product's parts: booted it out of launchd and removed …/Library/LaunchAgents/com.yoyodyne.maintenance.plist; it starts, kills, and restarts the scheduler …; the job's script …/yoyodyne-maintenance.sh is the operator's file and is left where it is; nothing runs it any more; recorded in …/projects/yoyodyne/state/supervisor/retired-jobs.jsonl
```

Nothing about it is typed by hand. The record keeps the job's property list
whole, what it ran, and what of the product it duplicated, so what was removed
is written down rather than only gone; the script it ran is left where it is.
Only the job this user's `LaunchAgents` installed is retired: one of the same
label that launchd loaded from anywhere else is left loaded and named, and
[`yoyo doctor`](setting-up.md#checking-the-installation) gives the command for it. A job
that could not be retired does not stop the product starting; the line says
why, and the doctor goes on naming the job until it is gone.

**The one duty of that job the product still needed is the supervisor's own:
rebuilding the binary when the target branch lands.** Where the binary the
supervisor was started from lives inside the checkout that builds it — the
harness developing itself, with `./bin/yoyo` in its own checkout — the supervisor
looks every thirty seconds at where the checkout's branch stands and at the
revision the binary was built from, and where the branch has landed something
under `cmd`, `internal`, `go.mod`, or `go.sum` since, it runs `make build` into
that binary and says so in its log. Every build moves every part onto it, and a
move that stops a developer run holds new work back for about a quarter of an
hour, so the build waits for a look at which the day has room for its move. It
is built at once where no developer run is counted against a slot (a run
waiting for GitHub's checks or in the merge queue is not) and the day's moves
have held new work back no more than 25 of their 30 minutes. While runs are
counted it is built only where the day's moves have held no more than 10
minutes, which in practice allows one such move a day. Otherwise the landing
is kept until the first look that allows it, and newer landings join it, so
the build is always of the branch as it stands then; a new day starts at
midnight in your local time. Those limits are in the harness, not settings
([how often the factory moves onto a new build](../decisions/how-often-the-factory-moves-onto-a-new-build.md)).
A day that cannot be read keeps the landing too, until a check that can read
it. While a landing is kept, for any of those three reasons, `yoyo status`
says so on a `rebuild:` line under the services, and the factory health check
carries the same line as `landing_kept_unbuilt`: the newest landing kept,
since when in your local time and how long ago, and why, such as
`rebuild: the newest landing on main, 9f8e7d6c5b4a, is kept unbuilt since
2026-12-25 10:02 PST, 12 minutes ago: it waits for a moment when no developer
run is going, because 1 developer run is going and a move that stops one is
allowed 20 minutes; today's moves onto a new build have held work back for 22
of 30 minutes`. The time is when the supervisor first kept a landing without
building since; a newer landing joins the wait rather than starting it again,
and a supervisor that restarts starts the time again at its first look. The
supervisor's rebuild step on the maintenance pass record says the same,
without how long ago. A build you make yourself, with `make build`, is taken up as
before. A landing of only documentation builds
nothing, a checkout with uncommitted changes to those paths is not built over
until they are gone, and a build that fails is tried again when the branch next
moves. What takes the build up is the paragraph below: a deploy reaches every
part the supervisor hosts. The job's other steps are not carried: its
bounce-when-idle compared a process's start time with the binary's, which is
wrong for a watch that re-executes itself in place. What the job did for
reconcile is [the supervisor's maintenance pass](supervisor-passes.md#the-supervisors-maintenance-pass),
and what it did for the dashboard is the supervisor's dashboard child.

**A deploy reaches every part, with nobody restarting anything.** Every thirty
seconds the supervisor reads which build the binary it starts the parts from is
— the revision Go stamped into the file — and asks each part which build it is
running: the sink from its presence record, the scheduler from the watch
session's holder stamp, the dashboard from the record it writes as it starts. Where the binary has moved past a part, the supervisor
moves the part onto it, one part at a time, and never in the middle of what
the part is doing:

- **The scheduler restarts itself**, as it always has: the watch session sees
  the binary replaced and, at once, stops pulling, waits out the runs it hosts
  under `execution.redeploy_drain_limit`, pausing the rest with their work kept,
  and re-executes in place
  ([a session draining to restart into a deployed build](restarting-into-a-deployed-build.md)).
  The supervisor waits for it rather than stopping it, since stopping it would
  cancel those runs. The moment the session lets its lease go to re-execute is
  read as that restart rather than as a death, and a session that has not taken
  its lease back thirty seconds later is started from the binary. The one
  exception is a session that has been past its limit for winding down for
  five minutes without restarting — past the drain bound, or past the latest
  running check it said it was waiting for, or past the latest moment it said
  it waits on a merge queue candidate's checks. A session still saying it is
  waiting out a promotion or a document landing is given thirty minutes past
  that limit instead of five, because either ordinarily ends within minutes and
  the session goes on filling its free developer slots meanwhile; past that it
  is restarted all the same, whatever it is still waiting on, and the
  supervisor's log says what it was waiting out. The supervisor then stops it the way
  `yoyo stop` does and starts it from the deployed binary, recorded as a
  restart rather than a death; the runs it had already stopped for the move
  keep what they had and are picked up by the session that comes back, a run
  the stop ends keeps its record, branch, worktree and change as any stopped
  run does, a promotion cut off before its change landed is made again by the
  session that comes back on the approval that stands, a run stopped after its
  change landed is finished by the maintenance sweep from the repository, and
  nothing is restarted this way while a restart is held.
  A scheduler still holding its lease when that stop's wait runs out (two
  and a half minutes) is not left to stop in its own time: the supervisor
  forces it to stop, together with the AI sessions and checks it had started,
  and records on each run it was carrying the stop it could not record
  itself, so the session started in its place continues each of those runs
  where it was, in the same worktree and developer session and with what it
  had written, rather than the maintenance sweep abandoning it. A run at its
  promotion is continued there the same way; one whose change had already
  landed is marked as stopped after its landing and left to the maintenance
  sweep, which finishes it. The scheduler
  is then started from the deployed binary at once. `yoyo status` says the
  forced stop on the scheduler's line, with when and why, and the health
  check's service entry carries it as `forced_stop`, `forced_stop_at` and
  `forced_stops`.

  The supervisor also times the scheduler's move, with its own build. It
  records when it first saw the scheduler behind the binary on disk, and the
  scheduler must be running on the newest installed build within 15 minutes of
  that, or, where it waits out a merge queue check while winding down, within that
  check's own time limit and 15 minutes past it. The limit is counted from that
  first record and never from when the binary was written, so builds landing
  every few minutes while the scheduler is behind leave its deadline where it
  was; counting from the binary's write time is what let the scheduler stay
  behind for a whole day. The timing is kept in the supervisor's record,
  so a supervisor that restarts, as it does onto every build installed, carries
  on the same deadline. Until the deadline, the scheduler's line says since when
  it has been behind and by when it is to move. A scheduler that has not begun
  winding down by then is restarted the same way as one stuck winding down,
  which pauses its runs with their work kept for the session that comes back.
  One still winding down past it is left to finish — nothing ends a run to meet
  the limit — and the line says what holds it: the queue check by name, a run
  not yet at a point where it can be paused, by its run and item, or a restart
  that failed, with its reason. The next maintenance pass's `redeploy` step and
  `yoyo status` both carry that line, and the development manager's health
  reading names the scheduler as left behind past its limit; within the limit,
  that reading does not count the scheduler's old build as a problem. The
  supervisor looks at the parts' builds every 30 seconds; where more than 30
  seconds pass between the end of one of its looks and the start of the next
  after the scheduler fell behind — a machine that slept, a process that was
  suspended — the 15 minutes start over from the first look after that gap, so
  a laptop that slept never has the scheduler's runs paused at the first look on
  waking. This reads no sleep record, so it holds on every platform, and it
  holds whatever build the scheduler runs, since it is the supervisor's build
  that decides it. A supervisor started afresh counts only the gaps it sees
  itself, and carries on the deadline the one before it recorded. The
  supervisor times its own move the same way: it must be on the newest
  installed build within 15 minutes of first recording itself behind, or of the
  first look after a gap in its looks, and past that `yoyo status` and the
  health reading say it is on the older build, since when, and what holds it.
- **The Slack sink is restarted by the supervisor**, between two passes over
  the records and never while it is answering a product manager turn in a
  thread. The sink makes each pass under a lease of its own; the supervisor
  waits while a pass holds it, then takes it itself for the length of the stop,
  so the sink starts no new pass while it is being stopped, and lets it go
  before the sink is started again from the binary. A stop landing inside a
  pass could post a message whose cursor was never written, and the sink in its
  place would post it again; waiting the pass out is what rules that out.
- **The dashboard is replaced rather than restarted.** The supervisor starts a
  new dashboard from the binary on the configured port, waits until that one has
  accepted a request carrying its token, and only then stops the old one —
  and every earlier dashboard it started, whatever port it serves on — so
  there is no moment at which no dashboard is ready
  ([the dashboard under the product](running-the-dashboard.md#the-dashboard-under-the-product)). A
  replacement that cannot be made ready is stopped, the old dashboard goes on
  serving, and the next look at builds tries again; the record's `redeploy`
  line says why. A part can only become a child by saying which build it runs
  and what it is in the middle of — a test over the parts the supervisor
  starts fails for one that does not — which is what keeps a dashboard from
  serving a stale build for days again.

A part somebody started by hand, and the supervisor took back, is moved exactly
as one the supervisor started. The same look applies a changed setting a part
holds from its start, with no new build: change `services.dashboard.port` and
the supervisor replaces the dashboard with one on the new port within thirty
seconds, under these same rules
([the dashboard under the product](running-the-dashboard.md#the-dashboard-under-the-product) says how). Every move is recorded as a restart and not as
a death — the part's `restarts` and `restarted_at` in the record, apart from
the `failures` the backoff and the five-in-two-minutes bound count — so a day
of deploys never leaves a part degraded, and a part that dies on its own with
no deploy behind it is still a death.

**`yoyo update` asks the product to take up its newest build, and says how far
it has got.** Since the product already moves onto a build installed over it
by itself, the command records nothing, stops nothing, and builds or installs
nothing: it reads the supervisor's record, and the binary the launch agent
names, and says one of four things. *On the newest build* is every part that
says which build it runs on it. *Moving* names what each part still waits on,
such as the scheduler winding down. *Not moving while a release is being cut*
is the supervisor holding its move until the cut has finished, as above. *Cannot
move* is a product that is not running, with `yoyo start` as what starts it on
the newest build, or one whose builds cannot be told. The last two exit with
status 1, and `--json` gives the same as JSON. A part left down after failing
repeatedly, or one that does not say which build it runs, is noted and holds
nothing back. `yoyo director update` runs it in every factory on the machine at
once and follows each
([reading every factory](reading-every-factory.md#moving-every-factory-onto-its-newest-build-yoyo-director-update)).

**The copy a deploy replaces is gone before its replacement starts.** A
restart, whether into a deployed build or at a program manager's request, asks
the part's current process to stop, waits for it to let go of its lease, and
then waits for the process itself to leave: the supervisor started it, so the
supervisor is its parent, and it collects the exited process rather than
leaving it in the process table. Only then is the part started again from the
binary, so exactly one copy runs and it is on the build just deployed; a stop
whose process is still there at the end of the stop's bound says so in the
part's `redeploy` line, except the scheduler's, which is forced at that point
as [moving onto a deployed build](#starting-the-product-and-stopping-it) says. `yoyo stop` waits the same way for each process it
stops. Before the supervisor collected the parts it stops,
nothing collected a stopped sink: the launcher
lets each part go without waiting on it, and the supervisor re-executes into a
deployed build keeping its process, so every sink a deploy replaced stayed in
the process table as an exited process, and every reading of which parts run
counted it as a copy still running on its old build.

**AI sessions and commands a part had going when it moved are cleared the same
way.** A part that re-executes in place keeps every process it had started, and
a move does not wait for all of them: the supervisor's check of the documents
after a landing, for one, runs Claude Code sessions a move can overtake. So
each `yoyo` process lists, as it starts, the processes it already has under it,
and clears each from the process table within a few seconds of its ending. It
stops none of them, and touches nothing the new build starts itself. The
supervisor, the scheduler, the director's watch and its dashboard all have
this, and a part also clears what earlier builds left under it.

Every long-running part records itself as it starts, one record per process
(the [records of which configuration keys each part reads](setting-up.md#checking-the-installation)), and those
records are where every copy of a part shows, whoever started it. Every thirty
seconds the supervisor reads them for each part it starts and for itself:

- an exited copy it is the parent of is collected, which is how a supervisor
  from before this change clears the copies it left, once it has taken up a
  build carrying it;
- the record of a copy that is gone is removed, so the records are the parts
  running rather than every start the product has made;
- a running copy that is not the one the supervisor runs is one it did not
  start and cannot account for. It is not stopped, and no signal is sent: the
  supervisor says it once in its log, with the process, its build, and when it
  started, and `yoyo status` reports it (below) until somebody finds what
  started it.

A record names a process by number, and a number outlives its process: an
exited process keeps it until collected, and a later process can be given it.
So a copy is counted as running only while the process with its number is
running and started no later than the copy's record was written; that rules
out both, wherever the operating system says when a process started (macOS
and Linux).

`yoyo status` prints the parts under the four lines, one line each in the words
`yoyo start` uses, saying which build each is on and since when, and where a
deploy is moving one:

```text
Services (supervisor running as pid 48211; the binary on disk is build 3d3d367a1b2c):
  supervisor: started at 2026-09-28 09:40 PDT; its launch agent com.yoyodyne.supervisor.yoyodyne started it when you logged in, after the machine started at 2026-09-28 09:39 PDT
  at login: the launch agent com.yoyodyne.supervisor.yoyodyne starts the supervisor when you log in, so a restart of the machine brings the product back by itself
  slack: running as pid 48214, logging to …/projects/yoyodyne/state/slack/sink.log, on build 3d3d367a1b2c since 2026-09-28 09:40 PDT (restarted into a deployed build once)
  dashboard: running as pid 48216, serving at http://127.0.0.1:8765/ (ready since 2026-09-28 09:40 PDT), its token in …/services/dashboard-yoyodyne/token, which `yoyo dashboard token` prints, logging to …/projects/yoyodyne/state/dashboard.log, on build 3d3d367a1b2c since 2026-09-28 09:40 PDT (restarted into a deployed build once)
  scheduler: running as pid 48215, logging to …/projects/yoyodyne/state/scheduler.log, on build 1a2b3c4d5e6f since 2026-09-27 20:56 PDT; on build 1a2b3c4d5e6f, behind the deployed 3d3d367a1b2c; the watch restarts itself into it as soon as it is installed, winding down the runs it hosts under execution.redeploy_drain_limit and pausing the rest with their work kept, and is restarted into it by the supervisor if it has not begun its move within 15 minutes of falling behind, or has not restarted five minutes past its limit for winding down (thirty while it waits out a promotion or a document landing)
  maintenance: the supervisor's own pass, every 10m0s; last pass at 2026-09-28 09:30 PDT (4 step(s) ran, 2 skipped, 0 failed); next at 2026-09-28 09:40 PDT
```

The `supervisor:` line says when the supervisor started and why: its launch
agent at login after the machine started, its launch agent at another time (the
supervisor before it had exited, or `yoyo start` or `yoyo setup` asked launchd
to start it), `yoyo start`, the supervisor re-executing itself to take up a
deployed build, or `yoyo start --foreground` run directly. With no supervisor
running it says when the last one started. The `at login:` line, on macOS,
says whether the launch agent is installed for this checkout, and for 24 hours
after the supervisor wrote it, what it wrote, where, when and why; where it is
not installed, it says the product stays down after a restart until
`yoyo start`, and why nothing starts it. Where you turned the agent off with
`launchctl disable`, or a person declined it in `yoyo setup`, it says so and
that `yoyo setup --launch-agent` changes that. On another system it says the
system has no launchd.

The services section also shows the last machine sleep and wake, in local time
with the zone named, and the last recorded interval without the harness
watching. On macOS the supervisor reads `pmset -g log` about once a minute and keeps
the OS transitions in `projects/<product>/state/supervisor/machine.jsonl`, including
sleep and wake while it was down. Dark wakes count as wakes because processes
can run during them. The same log records whether the scheduler held its lease
when the supervisor looked. Sampled downtime is counted only between consecutive
looks no more than two minutes apart. Collection waits at least a minute between
looks; the shared two-minute observation window allows the supervisor's
five-second poll after each tick, processing time and timer delays. A down sample
without a following look, or a gap beyond that window, leaves the unsampled
interval unknown; absence of a look is not proof that the harness was down. The
services section names the last such gap separately from recorded downtime.
An unavailable OS history or a product with no observations says so. On other
platforms OS sleep history is currently unavailable. A sleep without a matching
wake is shown with its duration unknown, rather than counted through the present.

The JSON reading carries these values under `standing.services.availability`:
`last_sleep`, `last_wake`, `last_gap` (a duration in nanoseconds), and `problem`
where the history could not be read whole. `observation_problem` describes the
last gap in scheduler observations or an unrecorded restart. Watch-session stop
and start records give precise downtime boundaries when they agree with the
supervisor's looks. A stop without a recorded opening establishes that the
scheduler was down at the stop, rather than continuously down through the
present. Later looks that find it watching also override a stop whose opening
was recorded late. Bounded consecutive observations still count as downtime;
unsampled portions remain unknown, and an unrecorded restart's time is reported
as uncertain. A missed pass after the scheduler was observed watching is not
attributed to that earlier stop.

A product no supervisor has run for prints no such line. `--json` carries the
same under `standing.services`: the binary's build as the record's `deployed`,
and each part's `build`, `build_since`, `restarts`, `restarted_at`, and, while a
move is under way, `restarting_into` and `redeploy`. A part the supervisor found
already running is named on its build with no date, because it moved there
before the supervisor looked; the date appears once the supervisor has seen it
move. A part whose build cannot
be read — one that recorded none, such as a binary built without Go's stamp —
is compared with nothing and moved by nothing, and its line names no build.

**How much of a processor core each part uses.** The scheduler
(`yoyo work --watch`), the dashboard and the Slack connection each read their
own processor time once a minute while they run, whether the supervisor started
them or you did, and keep the last fifteen minutes of readings in
`projects/<product>/state/cpu-use/<part>-<pid>.json`. The time counted is the
part's own, user and system together, and not that of anything it starts, such
as a check or a provider. `yoyo status` prints, under the services, each
running part's share of one core over the last ten minutes:

```text
Processor use (each running part's share of one core, from its own readings):
  dashboard (pid 48216): 0.4% of one core over the last ten minutes (2.4 seconds of processor time)
  scheduler (pid 48215): under 0.1% of one core over the last ten minutes (0.2 seconds of processor time)
```

A part that has been recording for less than ten minutes is measured over the
time since it began, and says so; one with a single reading says a share needs
a second. A part whose newest reading is more than three minutes old has
stopped, and is left out. `--json` carries the same under
`standing.parts_cpu`: each part's `service`, `pid`, the `from` and `to` of the
readings it was worked out over, `cpu_ns`, and `share_of_one_core`, where 1 is
one core kept busy the whole time. Taking a reading costs a few milliseconds
once a minute. On a platform that does not say how much processor time a
process has used, nothing is recorded and nothing is printed.

**More than one copy of a part is a problem with an owner.** `--json` carries
under `standing.services.copies` every part the supervisor starts, and the
supervisor itself, with each running copy: its `pid`, `build`, `started_at`,
whether it is the copy the supervisor runs (`supervised`), whether it is a
dashboard the supervisor started before the one it runs (`earlier`), and
whether it is on a build other than the one on disk (`behind`), and where its
build stands against the one on disk (`build_is`: `current`, `newer`, `older`,
or `other` where the repository's history could not say which of the two is
newer). A copy started from a newer checkout is said as newer and never as old.
A part with more than one copy running gets a line of its own under its part:

```text
  the slack service has 2 copies running, where one should run: pid 48214 on build 3d3d367a1b2c since 2026-10-04 17:35 PDT (the supervisor's); pid 51116 on build c2a73cb68732, older than the build on disk 3d3d367a1b2c, since 2026-10-03 06:09 PDT (started outside the supervisor, so it is left running; `kill 51116` stops it)
```

The supervisor knows a dashboard for its own by the start record it keeps of
every dashboard it starts, and never by the port it serves on. When it moves
the dashboard onto a new build it stops every earlier copy it started once the
new one is ready, even one left on a port the configuration has since moved
away from, and says each in its log; one that would not stop is shown as an
earlier copy the supervisor started and is stopped at its next look at builds,
every thirty seconds. A copy is said to be started outside the supervisor only
when no start record it kept names it.

The same sentence is on the fourth line under **Waiting on the development
manager**, as a `service-copies` entry: the supervisor collects every copy it
stopped and will not stop one it cannot account for, so what is left is
finding what started it and having that fixed, which is the reliability work
she resolves. It is among the dashboard's **Problems** too. The entry
clears once only the supervisor's own copy runs. Parts the supervisor does not
start are not counted. A dashboard started by hand beside the product's is
counted as a copy, and is left running; for the moment a deploy replaces the
product's dashboard, the old and the new one are both counted until the old
one stops.
