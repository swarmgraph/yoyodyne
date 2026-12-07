# Operations and recovery

*For an operator recovering from a stall, a crash, or a provider refusal. Part
of [yoyo's documentation](../README.md#further-reading).*

## Starting the product, and stopping it

A person starts the product once, with one verb, and stops it with one:

```sh
yoyo start    # the supervisor, and through it every part the configuration enables
yoyo stop     # the supervisor, then every part, in order
```

Slack, the scheduler, the dashboard, and the maintenance pass are parts of one
product rather than tools each started by hand, and the configuration's
[`services`](configuration.md#services) section is where a product says which
of them it runs. `yoyo start` starts the product's supervisor — one process per
product, detached into a session of its own so it outlives the terminal — and
the supervisor reads that section and starts every enabled part the way that
part is started alone: the Slack sink exactly as
[`yoyo slack ensure`](#checking-the-installation) starts it, from this product's
own stored tokens into that one process and nowhere else; the dashboard as
[`yoyo dashboard`](#the-dashboard-under-the-product) on
`services.dashboard.port`; the scheduler as
[`yoyo work --watch`](work.md#letting-the-harness-choose-the-work) under its own
watch lease. Each start is lease-checked, so a part that is already running is
taken as it is rather than started twice, and a part started here holds exactly
what it holds started by hand. The verb waits for the supervisor to record what
came up and says so, one line per part:

```text
started the supervisor for yoyodyne as pid 48211, logging to …/projects/yoyodyne/state/supervisor/supervisor.log
  slack: running as pid 48214, logging to …/projects/yoyodyne/state/slack/sink.log
  dashboard: running as pid 48216, serving at http://127.0.0.1:8765/ (ready since 2026-09-29 10:00 PDT), its token in …/projects/yoyodyne/state/dashboard/token, which `yoyo dashboard token` prints, logging to …/projects/yoyodyne/state/dashboard.log
  scheduler: running as pid 48215, logging to …/projects/yoyodyne/state/scheduler.log
  maintenance: the supervisor's own pass, every 10m0s; next at 2026-09-29T17:10:00Z
stop it with `yoyo stop`; `yoyo status` says how each part stands
```

The dashboard is counted as started only once it has accepted a request
carrying its token, and its line says where it serves, whether it is ready,
and where a person reads its token — never the token itself; [the dashboard
under the product](#the-dashboard-under-the-product) says how. The maintenance pass is no process at all: it is
[the supervisor's own periodic pass](#the-supervisors-maintenance-pass), and its
line says its cadence and what its last pass came to.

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
  the scheduler service is degraded: died 6 times within 2m0s of being started, most recently at 2026-09-19T12:03:00Z, so it is left down — the harness's — the supervisor has stopped restarting it; fix the cause, then `yoyo stop` and `yoyo start` bring it back, or start the part by hand and the supervisor takes it back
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
[program manager](designs/program-manager.md) that thinks one of the four parts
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

The [maintenance pass](#the-supervisors-maintenance-pass) answers every open
request at its next pass, and appends what it did to the request as its
`answer`. It treats a requested restart as a death: the part is stopped,
counted against the same five-in-two-minutes bound, and started again after the
backoff its failures earned, so a stream of requests leaves a part degraded
rather than bouncing it without end. Four things are answered with nothing
done, saying why: a part that is down or degraded is left as it stands; the
scheduler is never stopped, because stopping it cancels the runs it hosts; a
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
supervisor that died left them running, and this is what stops them. One thing
to know before typing it: stopping the scheduler cancels the runs it is hosting,
as stopping a watch session always has, and [`yoyo reconcile`](#recovering-interrupted-runs)
settles what that leaves. A scheduler that has not let go of its lease when
the wait runs out is forced to stop, and the runs it was carrying are kept for
the next start to continue, as a forced restart keeps them. When what you want is for the runs to keep what they
have and carry on later, [`yoyo pause`](#pausing-everything-and-resuming-it) is
the verb and the product stays up.

**The product starts with the machine through a launch agent.** On macOS,
[`yoyo setup`](#setting-up-with-yoyo-setup) ends by offering to install one: a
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
  exits, which on 2026-09-03 killed every watch session and Slack sink the old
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
with `--yes` installs the agent only where `--launch-agent` asks for it. The
step names the command that removes it:

```sh
launchctl bootout gui/$(id -u)/com.yoyodyne.supervisor.<product>
rm ~/Library/LaunchAgents/com.yoyodyne.supervisor.<product>.plist
```

**Checking it is in place.** After `yoyo setup`, either of these shows it:

- `yoyo status` has an `at login:` line under the services section saying the
  launch agent starts the supervisor when you log in. If it says nothing starts
  it, run `yoyo setup --launch-agent` from an ordinary terminal.
- `launchctl print gui/$(id -u)/com.yoyodyne.supervisor.<product>` prints the
  job; it fails with "Could not find service" when the agent is not loaded.

After the machine restarts and you log in, the `supervisor:` line in
`yoyo status` says the launch agent started it when you logged in, and when the
machine started, so you can see the product came back by itself.

**Turning it off.** Remove the agent with the two commands above. The product
then stays down after each restart until `yoyo start` is typed, and `yoyo
status` says so. `yoyo stop` on its own stops the product until the next login
or `yoyo start`, and leaves the agent installed.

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
rebuilt `bin/yoyo` after a landing. Beside a supervisor it is a second manager of
the same processes, and the two start, kill, and restart them against each
other: on 2026-09-26 its bounce-when-idle step killed the watch 32 times,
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
[`yoyo doctor`](#checking-the-installation) gives the command for it. A job
that could not be retired does not stop the product starting; the line says
why, and the doctor goes on naming the job until it is gone.

**The one duty of that job the product still needed is the supervisor's own:
rebuilding the binary when the target branch lands.** Where the binary the
supervisor was started from lives inside the checkout that builds it — the
harness developing itself, with `bin/yoyo` in its own checkout — the supervisor
looks every thirty seconds at where the checkout's branch stands and at the
revision the binary was built from, and where the branch has landed something
under `cmd`, `internal`, `go.mod`, or `go.sum` since, it runs `make build` into
that binary and says so in its log. A landing of only documentation builds
nothing, a checkout with uncommitted changes to those paths is not built over
until they are gone, and a build that fails is tried again when the branch next
moves. What takes the build up is the paragraph below: a deploy reaches every
part the supervisor hosts. The job's other steps are not carried: its
bounce-when-idle compared a process's start time with the binary's, which is
wrong for a watch that re-executes itself in place. What the job did for
reconcile is [the supervisor's maintenance pass](#the-supervisors-maintenance-pass),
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
  ([a session draining to restart into a deployed build](#a-session-draining-to-restart-into-a-deployed-build)).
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
  run does, a promotion cut off part-way is settled by reconciliation against
  the remote, and nothing is restarted this way while a restart is held.
  A scheduler still holding its lease when that stop's wait runs out (two
  and a half minutes) is not left to stop in its own time: the supervisor
  forces it to stop, together with the AI sessions and checks it had started,
  and records on each run it was carrying the stop it could not record
  itself, so the session started in its place continues each of those runs
  where it was, in the same worktree and developer session and with what it
  had written, rather than the maintenance sweep abandoning it. The scheduler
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
  behind all of November 27, 2026. The timing is kept in the supervisor's record,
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
  ([the dashboard under the product](#the-dashboard-under-the-product)). A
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
([the dashboard under the product](#the-dashboard-under-the-product) says how). Every move is recorded as a restart and not as
a death — the part's `restarts` and `restarted_at` in the record, apart from
the `failures` the backoff and the five-in-two-minutes bound count — so a day
of deploys never leaves a part degraded, and a part that dies on its own with
no deploy behind it is still a death.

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
stops. Until yoyodyne-ifd.434.19 nothing collected a stopped sink: the launcher
lets each part go without waiting on it, and the supervisor re-executes into a
deployed build keeping its process, so every sink a deploy replaced stayed in
the process table as an exited process, and every reading of which parts run
counted it as a copy still running on its old build.

Every long-running part records itself as it starts, one record per process
(the [records of which configuration keys each part reads](#checking-the-installation)), and those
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
  dashboard: running as pid 48216, serving at http://127.0.0.1:8765/ (ready since 2026-09-28 09:40 PDT), its token in …/projects/yoyodyne/state/dashboard/token, which `yoyo dashboard token` prints, logging to …/projects/yoyodyne/state/dashboard.log, on build 3d3d367a1b2c since 2026-09-28 09:40 PDT (restarted into a deployed build once)
  scheduler: running as pid 48215, logging to …/projects/yoyodyne/state/scheduler.log, on build 1a2b3c4d5e6f since 2026-09-27 20:56 PDT; on build 1a2b3c4d5e6f, behind the deployed 3d3d367a1b2c; the watch restarts itself into it as soon as it is installed, winding down the runs it hosts under execution.redeploy_drain_limit and pausing the rest with their work kept, and is restarted into it by the supervisor if it has not begun its move within 15 minutes of falling behind, or has not restarted five minutes past its limit for winding down (thirty while it waits out a promotion or a document landing)
  maintenance: the supervisor's own pass, every 10m0s; last pass at 2026-09-28T16:30:00Z (4 step(s) ran, 2 skipped, 0 failed); next at 2026-09-28T16:40:00Z
```

The `supervisor:` line says when the supervisor started and why: its launch
agent at login after the machine started, its launch agent at another time (the
supervisor before it had exited, or `yoyo start` or `yoyo setup` asked launchd
to start it), `yoyo start`, the supervisor re-executing itself to take up a
deployed build, or `yoyo start --foreground` run directly. With no supervisor
running it says when the last one started. The `at login:` line, on macOS,
says whether the launch agent is installed for this checkout; where it is not,
it says the product stays down after a restart until `yoyo start`, and names
`yoyo setup --launch-agent`.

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

**More than one copy of a part is a problem with an owner.** `--json` carries
under `standing.services.copies` every part the supervisor starts, and the
supervisor itself, with each running copy: its `pid`, `build`, `started_at`,
whether it is the copy the supervisor runs (`supervised`), whether it is a
dashboard the supervisor started before the one it runs (`earlier`), and
whether it is on a build other than the one on disk (`behind`). A part with more than one copy
running gets a line of its own under its part:

```text
  the slack service has 2 copies running, where one should run: pid 48214 on build 3d3d367a1b2c since 2026-10-04 17:35 PDT (the supervisor's); pid 51116 on build c2a73cb68732, an old build, since 2026-10-03 06:09 PDT (not started by the supervisor, so it is left running; `kill 51116` stops it)
```

The supervisor knows a dashboard for its own by the start record it keeps of
every dashboard it starts, and never by the port it serves on. When it moves
the dashboard onto a new build it stops every earlier copy it started once the
new one is ready, even one left on a port the configuration has since moved
away from, and says each in its log; one that would not stop is shown as an
earlier copy the supervisor started and is stopped at its next look at builds,
every thirty seconds. A copy is said to be not started by the supervisor only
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

### The supervisor's maintenance pass

The maintenance part of the services section is the supervisor's own periodic
pass rather than a process it starts. It is what the operator's hand-rolled
maintenance job did every ten minutes, taken by the resident instead, on the
cadence the configuration sets:

```yaml
services:
  maintenance:
    enabled: true
    every: 10m     # the default; a minute is the shortest
    tracker_cleanup:
      every: 24h           # the longest the tracker's store goes uncleaned; an hour is the shortest
      grown_megabytes: 128 # or sooner, once it has grown this much since the last cleanup
      max_hold: 15s        # the longest one cleanup holds the store; 20s at most
```

Each pass takes sixteen steps, in this order, and each is recorded:

- **provider** — whether the provider is answering, read from the product's
  [outage record](#waiting-out-a-provider-nobody-can-reach). While it stands,
  the supervisor restarts nothing it would choose to restart: no part is moved
  onto a deployed build, no requested restart is carried out, and the
  supervisor does not take a build up itself. A restart cannot renew a login or
  bring a network back, and it can kill a process that is waiting one of them
  out; on 2026-09-17 the old job restarted the watch 158 times over an expired
  login. A part that dies is still started again, because a part left dead
  through an outage is one nothing is left to notice the outage ending.
- **index** — the index of run records (`.run-index.json` beside the
  records under the product's state) rebuilt from every record. The harness
  keeps the index in step with every record it writes, so what leaves it out of
  date is a record changed by something else, such as an older build still
  running through a redeploy; a run that build made live again would be missing
  from the runs in flight until a rebuild. The index is also rebuilt as a
  watch session starts, before it counts any run in flight, and whenever a
  listing finds a record the index chose that will not read, so nobody ever has
  to remove the index file by hand. The step names each record that could not
  be read, which is not a failure of the step: see
  [one run record that will not read](#one-run-record-that-will-not-read).
- **reconcile** — [`yoyo reconcile`](#recovering-interrupted-runs), run from the
  supervisor's own binary: it settles what interrupted runs left behind,
  converges the checkout and the worktrees, and takes the
  [stall reading](#when-nothing-happened-at-all). The pull requests waiting
  for a person to merge them are not read here but by
  [the forge check](#the-supervisors-forge-check). It runs beside the
  supervisor's looks at the parts rather than holding them up, and is marked
  as the pass's so it is not [counted as a hand step](#counting-your-hand-steps).
  A clean-up of one finished run — settling what it left, removing its
  checkout folder or branch, or telling its item that its escalation ended —
  that fails the same way on three passes in a row (the same refusal, whatever
  process number or identifier it names) is handed to the development manager
  in one warning report, and from then on is tried once a day, or at once when
  its run or item changes or the harness moves to a new build, rather than on
  every pass. A success clears it and says so on the item, and so does finding,
  before trying it, that its run no longer holds the finding. The development
  manager decides about one handed to her with a `triage` action naming its
  run and her reason: `retry-cleanup` has the next pass try it, and
  `stop-cleanup` has the harness never try it again and takes the run off the
  leftovers of finished work. The count, and her decisions, are kept
  in `maintenance-tasks.json` in the product's state directory
  ([the design](designs/clearing-leftovers-of-finished-work.md), section 2),
  and each pass's `yoyo reconcile` output names what it handed on, put off, or
  cleared. Until such a clean-up succeeds or she stops it, its run's entry is
  the development manager's, naming her two decisions. On the dashboard such a
  run, and a finished run's entry on a closed
  item, is listed under *Cleanup after finished work*, which opens closed and is
  never counted as stalled.
- **scratch** — the scratch folders runs were given under the repository's
  `.git` directory before each run's scratch moved to
  `scratch/<run id>/` in the state directory
  ([the ruling](decisions/developer-run-scratch-outside-git.md)), removed for
  every run that has ended. A link inside one is removed as a link, and what it
  points at is left alone. A folder whose run is still going, which includes
  every run holding a developer slot, is left, and so is one whose run has no
  record or a record that will not read, because nothing shows that run ended.
  The step names every folder it removed and every one it left with why, and
  the supervisor's log keeps the whole list. Nothing makes a folder under
  `.git` any more, so after the first pass on a build that carries the move
  the step finds nothing and says so, unless it left a folder for a run still
  going, which the first pass after that run ends removes.
- **leftovers** — every process that started with a run's identifier
  (`YOYODYNE_RUN_ID`), for any run of this product, stopped where nothing holds
  that run, so none of its sessions or checks is going; the processes of a run
  still at work are left alone, and an identifier no run of this product has,
  such as another product's run, is never touched
  ([the design](designs/stopping-what-a-run-started.md)). The step also says
  whether this machine lets the harness read the starting environment of a
  system program such as `/bin/sleep`, which macOS may withhold; where it does
  not, a leftover running one is found only through a running parent carrying
  its run's identifier. A `yoyo work`
  session takes the same stop once as it starts, and says what it did in its
  log. Each process a run's record names as still running is tried again, and
  its line goes from the run and from `yoyo status` once it is gone. One still
  running after three passes is reported to the development manager once,
  with the run, its number, its command and its ports; one named only because
  it works inside the run's worktree or scratch folder is shown and never
  reported, because only a person can say whether it is theirs. One left
  running because something the stop leaves alone is connected to it — another
  run's process while that run has something going, a person's process, the
  harness's own, or an end the harness cannot read — is shown as in use,
  naming the process at the other end, counts no passes and is never
  reported; the first pass that finds nothing of that kind connected stops it
  and clears the line.
- **`build-cache`** — the build cache folder the harness names for every run, held
  under `execution.build_cache_limit_gib`, 40 GiB by default
  ([the design](designs/shared-build-cache-size.md)). Over the limit, files are
  removed oldest last change first until the folder is at 80% of it, and the
  step says the size before and after, how many files were removed, and when. A
  file changed in the last two hours is never removed, so a folder can still be
  over its limit after a trim; the development manager is then warned, at most
  once a day. Where an hour passes without this step, because the pass is off,
  runs less often, or ran long, the supervisor takes a trim of its own and
  records it in `yoyo sweeps` under the name `build-cache`.
- **cleanup** — the work tracker's store in the primary checkout
  cleaned up with `bd gc --skip-decay`, which bd never does on its own. Every
  tracker call opens the whole store, so one nobody cleans up makes every call
  slower and every wait behind bd's lock longer: the primary checkout's had
  grown to 885 MB, and a cleaned copy answered reads one and a half to five
  times faster ([the diagnosis](diagnoses/yoyodyne-6u7-tracker-timeouts.md)).
  The cleanup deletes no work item, note, or history: listings, items, and
  `bd history` read the same after it as before. It is due once the store has
  grown `grown_megabytes` since the last cleanup left it, or `every` has passed
  since that cleanup, whichever is first; a store past
  `tracker_limits.store_megabytes` is also cleaned up every four hours however
  little it has grown; and a store the harness has never cleaned up is cleaned
  up at the first pass. It runs after reconcile, so the pass's own tracker
  calls are over. While another process has the store open, a due cleanup is
  put off and the pass says which process; once it has waited an hour from
  when it fell due or was first put off, it starts beside them, because with
  every developer slot busy the store may never be free. bd's lock orders it
  among their calls: one already under way finishes first, and one that
  arrives during the cleanup waits for it and is then made as it would have
  been, so no run's write is lost or fails for it. Together these start a
  cleanup of a store past its bound within six hours of the last, however busy
  the slots are. It is stopped once it has held the store for `max_hold`, so a
  call waiting behind it still answers inside its own two minutes. A cleanup
  put off, or stopped at its hold, is a skip rather than a failure, and the
  next pass tries again. Nothing before the
  cleanup, or while it holds the store, lists or counts work items: on a large
  store a listing of every item runs past its limit, and a cleanup that waited
  on one would never run on exactly the store that needs it. Whether one is
  due is read from the store's size on disk. Once it has ended, the cleanup
  counts the store's work items, closed ones included; a count that cannot be
  taken is recorded as unknown, with why, and does not fail the cleanup.
  Each cleanup that ran is recorded under the product's state in
  `tracker-store-cleanups/`, with how long it held the store and which
  processes it started beside, if any; each pass that put a due cleanup off is
  recorded in `tracker-store-cleanup-postponements/`, with when, the store's size,
  why it was due, and why it was put off. The maintenance line in `yoyo status`
  says the latest cleanup, the store's size at the last pass, and since when a
  cleanup has been put off, if one has: `the tracker's store was last cleaned
  up at 2026-11-02 05:41 PST, from 885 MB to 526 MB, holding the store for 9.0
  seconds, 1483 work items after it; the tracker's store measured 530 MB at
  2026-11-02 05:50 PST`. A cleanup
  that fails is a failure of the pass, in bd's own words, recorded, and not tried
  again until the next cleanup is due. Cleanups recorded before November 2026
  counted the items before the cleanup as well; where one of those found an item
  missing after it, every pass fails saying so and starts no cleanup, looks for
  the missing items again one by one each time a cleanup is due, at most once a
  cleanup interval, and cleanups resume on their own once every one of them is
  back in the store.
- **measure** — the work tracker's store copied and measured on the
  copy, for whoever decides how to keep it small. While no other process has
  the store open, the pass copies the store directory under the product's state
  in `tracker-store-measurement-copy/`, and keeps the copy only if no file in
  the store changed while it was copied. On the copy it runs, one after
  another, the cleanup above (`bd gc --skip-decay --force`), a squash of the
  history older than thirty days (`bd compact --days 30 --force`), and a squash
  of all history (`bd flatten --force`). Before the first and after each, it
  measures the copy's size, times a listing of open items, a listing of ready
  items, and a read of one item, and takes a full export, compared record by
  record with the export before it. The sizes between the stages divide the
  store into leftover data a cleanup takes back, history older than thirty
  days, history of the last thirty days, and current data. Every bd command is
  run in the copy's directory with `BEADS_DIR` naming the copy, so none of them
  reaches the live store, which is only read to be copied; the copy is removed
  when the measurement ends.
  Once the copy as it is has been measured, and before the cleanup and the
  squashes run on it, the pass copies it again into `server-copy/` beside it
  and starts the tracker's server mode there (`bd dolt start`), with server
  mode turned on and every `BEADS_DOLT_` variable it inherited taken out, so the
  server serves that second copy and nothing else; one bd says serves anything
  outside it is stopped at once. It records the process and port bd names, every
  address `lsof` says the server listens on, and whether a connection to it made
  with `nc` under `sandbox-exec`, with the network rules a developer run's
  Claude Code sandbox is given (binding, accepting, and connecting on localhost
  only), connects, beside the same connection made with no sandbox, which says
  whether the server was answering at all. That reproduces the developer
  sandbox's network rules rather than running Claude Code's own, and only on
  macOS; elsewhere the step says it was not tried. Through the server it then
  reads the store's history for the last week (`bd sql`, which bd runs only in
  server mode): each kind of write, by bd's own name for the command that wrote
  it, with the commits it made, the rows it changed, and the tables it changed
  them in, and each kind's share of how much the store grew since the
  measurement before. The server is stopped with `bd dolt stop`, then `--force`,
  then by killing its process, however the measurement ends, and one a killed
  measurement left running is stopped by the next before its copy is removed.
  The measurement also counts the harness's own tracker calls over the hour
  before it by caller, from the log described under
  [a tracker that does not answer a listing](#a-tracker-that-does-not-answer-a-listing). The first measurement is taken at the first pass
  after this step lands, and the next a week after the last one that finished,
  or a day after the last that failed. While it runs, which can take a while
  on a large store and is bounded at two hours, the pass waits for it.
  Each measurement is recorded under the product's state in
  `tracker-store-measurements/`, and its figures are said in full on the step
  in `yoyo sweeps`. Each also records whether the listings of open and ready
  items as the store was finished within ten seconds, and for how many
  measurements in a row they have; a measurement that could not time them is
  passed over. Once they have for two in a row, the step says the
  120-second wait on every tracker read may be revisited. A store in use, or one written to while it was copied, is a
  skip, and the next pass tries again. A measurement whose export changed after
  a stage — an item or a note that is different, missing, or added — or one of
  whose commands failed, is a failure of the pass, naming what changed or what
  bd said.
- **shrink** — the live tracker store rebuilt from its own export, as
  [the design on keeping the store small](designs/tracker-store-size.md)
  decides. Items, notes, dependencies, labels and comments are carried across
  and compared; what is dropped is the store's record of past versions, which
  no bd command gives back the disk space of (the cleanup above and `bd
  compact` and `bd flatten` were measured to give back none). The step runs
  where the live store's size on disk is past
  `services.maintenance.tracker_limits.store_megabytes`, or the latest
  measurement of the store on a copy, taken since the store was last rebuilt,
  found listing open or ready items took longer than ten seconds. The size is
  read from the disk and the listings from the measurement's record, so
  deciding lists no work items and answers however large the store is. The
  harness's own slow listings on the live store, which the **limits** step
  reports, do not make a rebuild due: they come mostly from callers waiting
  their turn at the store, which a rebuild does not cure, and each rebuild
  holds every caller for up to a minute, so rebuilding for them rebuilt the
  store again at every pass.

  Each time a rebuild is due, it is made first on a copy of the live store. The
  pass holds the store lock exclusive only while it copies the store, so no
  tracker call of the harness's writes to it halfway through; another process
  having the live store open never stops this rehearsal, since it works on a
  copy. The copy is exported, a new store is built from that export (`bd init`, `bd
  import`, `bd gc`), the new store is exported, and the two exports are
  compared record by record. The new store carries the old one's project
  identity and prefix. Where the exports differ, or any step fails, or the
  build took longer than a minute, the live store is not touched, the decision
  is recorded in `tracker-store-rebuilds/` under the product's state, and the
  pass files one warning for the development manager naming the step and the
  first record that differs, or the time. A rehearsal that did not go ahead is
  not tried again for a day.

  Where the copy passes, the live store is rebuilt. The pass takes the store
  lock exclusive before anything else, so every other tracker call the harness
  makes waits behind it for the build, and a tracker call already running when
  the rebuild starts is waited for rather than stopping it. Once the rebuild is
  waiting for the lock, new calls queue behind it, so calls that overlap one
  another cannot keep it out. The build is
  a minute or less on the copy; the pass exports the live store, builds and
  compares the new store away from the live one, and only where they match
  moves the old database aside into `tracker-store-rebuild-kept/` (its place
  recorded in `tracker-store-rebuilds/` first) and moves the new one into its
  place. A move that fails puts the old database back. The lock is released
  however the step ends. Nothing waits for developer runs in flight and nothing
  holds new runs: a run that reads the tracker meanwhile waits behind the
  rebuild like behind any other write, and gives up only after the 120-second
  read wait. The old store is kept for fourteen days and removed by the first
  pass after that. With the lock held, none of the harness's own calls can be
  running, so only a process outside the harness that still has the store open
  then, such as a person's `bd` at a terminal, stops the rebuild, and the step
  names it; a store whose holders cannot be told is not rebuilt either. Every
  rebuild that is due and does not go ahead — stopped by such a process, by
  the lock not being had within 120 seconds, by the store being written to
  while it was copied, or by a directory it needed not being made — is recorded
  in `tracker-store-rebuilds/` with its reason, and the next pass tries again.
  After three such passes in a row the pass files one warning for the
  development manager naming what stopped the latest, and files no other until
  that reason changes. A rebuilt store still past its size limit files one warning for the
  development manager with the figures, not filed again until they change.
  The step and the record say how long every other call waited, the store's
  size either side, and where the old store is kept. Processes still running a
  build from before this step took the store lock do not wait for it, so the
  product is moved onto the new build before the first rebuild.
- **limits** — the live tracker store held to
  `services.maintenance.tracker_limits`: its size on disk against
  `store_megabytes`, and how long the harness's own listings of open and ready
  work took over the hour before against `listing_seconds`. A listing's time is
  what its caller waited for the answer: its wait for its turn behind the
  harness's other tracker calls and bd's own time together, and a listing whose
  turn never came counts as past the bound. It asks the store
  nothing: the size is read from the disk and the listing times from the log of
  calls every harness process keeps. Within both, the step says the figures;
  past either, it begins `THE TRACKER IS PAST ITS LIMITS`, says which and by how
  much, names the setting, and files one warning for the development manager.
  It warns again only when what is past its bound changes, and once more after
  the supervisor restarts.
- **secrets** — the tracker's export in the primary checkout,
  `.beads/issues.jsonl`, read for whole keys and tokens. The export is
  committed to Git, and before secrets were removed from failure output by
  their shape, a provider's error lines could carry a key onto an item's notes.
  Only a whole secret counts: an Anthropic or OpenAI key of full length, a JSON
  web token of three parts, a GitHub token, or a bearer token or authorization
  header followed by a full token. A prefix such as `sk-ant-`, `eyJ` or
  `Bearer` quoted in a note is not one. The step names each item and the kind
  of secret it holds, never the value, beginning `THE TRACKER'S EXPORT HOLDS`,
  and files one critical report for each, saying the credential has to be
  replaced. Nothing is edited, because notes are append-only. A match is
  reported once, however many passes find it and across restarts of the
  supervisor. It is not a check a change must pass, since the export changes
  with every note.
- **rebuild** — what the supervisor's rebuilder last came to. It builds the
  binary on its own thirty-second look when the branch lands something the
  binary is made of (above), so a deploy has a build to take up.
- **restart-requests** — the restarts program managers asked for, each answered
  on the request with what was done (above).
- **redeploy** — the deployed build taken up. The parts are moved onto it by the
  supervisor's own looks, one at a time; what this step adds is the supervisor
  itself, which re-executes into the new build, leaving every part running to
  be reattached. Between passes it does so at the first look nothing holds it
  back — a part it is itself moving or starting again, a release cut under
  way, or the provider guard — rather than waiting for the next pass; a pass
  that falls due first takes it up once the pass is recorded. A scheduler
  draining its runs to restart itself does not hold the supervisor back, since
  the supervisor that follows reattaches it; only the moment it lets its lease
  go to re-execute does. While the supervisor is behind, `yoyo status` prints a
  `supervisor:` line under Services naming its build, since when it has been
  behind (the time the deployed binary was written, in local time), and what
  it waits for.
- **slack** — where the sink stands: `yoyo slack ensure`, which the supervisor's
  own look at the sink already takes every few seconds.
- **release** — a release the Lead Product Manager decided, cut and its tag
  pushed by the harness where `approvals.releases` is `automatic`, and said
  to be a person's where it is `human`, the default.
  [Cutting a decided release](#cutting-a-decided-release) is the whole of it.
  Its gates take the better part of an hour, so the cut runs beside the passes
  rather than inside one: a pass starts it, the passes taken meanwhile say it
  is under way, and the pass that finds it finished records what it came to.
  While one is under way the supervisor takes up no deployed build.

The pass writes no tracker status of its own. `yoyo reconcile` writes
settlements, each one recorded with a note on its item. The release step reads
the tracker to find a decided release and writes only notes, appended to that
release's own item. Nothing here runs `bd update --status`, so there is none
for anybody to miss, which is what an operator's script
beside the old job did to four items on 2026-09-18. And the scheduler is never
stopped by it: a watch session takes a deployed build up itself, between the
runs it hosts, under [`execution.redeploy_drain_limit`](#a-session-draining-to-restart-into-a-deployed-build),
exactly as it does with no supervisor at all. The old job's bounce-when-idle
step, which cancelled a live run, is not carried.

Every pass is a record in the sweep log beside the recurring tasks', under the
name `maintenance`, and [`yoyo sweeps`](#reading-what-the-recurring-tasks-found)
shows it as the supervisor's own, one line per step, with a step that was
skipped or failed in capitals and saying why:

```text
2026-09-29T17:00:00Z  maintenance (the supervisor's own pass, no role woken)
  4 step(s) ran, 4 skipped, 0 failed
  - provider: ran, answering
  - index: ran, the index of run records was rebuilt from every record, and every record reads
  - reconcile: ran, yoyo reconcile exited 0: settled 0 runs
  - rebuild: ran, /Users/you/github/yoyodyne/bin/yoyo is built from main's tip 3d3d367a1b2c
  - restart-requests: SKIPPED, no program manager has an open restart request
  - redeploy: SKIPPED, every part is on the deployed build 3d3d367a1b2c; nothing to take up
  - slack: SKIPPED, the sink is not enabled in the services section
  - release: SKIPPED, approvals.releases is human, so a release the Lead Product Manager decided is cut by a person with make release
```

`yoyo sweeps --task maintenance` reads them alone. A pass with a failed step
carries the failures as its problem and on its cadence's claim, so a pass that
runs and achieves nothing is findable rather than quiet. The cadence is kept
under the same claim a recurring task's is, so two supervisors cannot take one
pass twice, and a recurring task may not be named `maintenance`, `build-cache`,
or `build-cache-warning`. A product whose maintenance part is off gets none of
this but the build cache trim, which the supervisor then takes by itself every
hour: `yoyo reconcile` is yours to schedule, and the supervisor stays on the build it was started from until it
is restarted.

#### Cutting a decided release

A release is decided by the Lead Product Manager. Her sweep admits a release
item titled for its version, such as `Cut v0.6.0: …`, and that item is the
decision. Its own reviewed run does the preparation: it drafts and curates
`docs/releases/<version>.md`, stamps the readiness result into it with
`yoyo conformance --notes --from-export`, and lands both on `main` through
review like any other change. `--from-export` is there because a developer run
can open neither the tracker nor the harness's state: the run reads the work
items from the tracker's export in its worktree, and the result says so. The
cut always takes its own reading through the tracker and refuses a stamp whose
verdict or definition that reading does not match. What remains is the cut and the tag push, and who does them is
`approvals.releases`:

```yaml
approvals:
  releases: automatic   # the harness cuts; "human", the default, leaves it to you
```

**The release item stays open until its tag is on origin.** The run that lands
the notes does not close the item, whatever its developer claims: the tag is
cut after the notes land, so the item is left open and parked with a reason
beginning "The notes for `<version>` landed through run …", which keeps any
other run from being started on it. Under either setting, the maintenance
pass's release step closes the item once origin holds the tag, and the close
records the tag and the commit it names. A release the Lead Product Manager
parks for any other reason carries her reason instead and is left alone.

**Under `human`** the cut is yours, exactly as
[cutting a release](guides/developing-yoyo/cutting-a-release.md#cutting-a-release) describes:
`make release VERSION=<version>` in the primary checkout, then the
`git push origin <version>` it prints. The maintenance pass's release step
runs and tags nothing. For each release whose notes have landed and whose tag
origin does not hold, it says once, in a note on the item, that cutting it is a
step only you can take, naming those two commands. It also files one warning
opening `human-gate:`, which the Lead Product Manager records as yours, so it
is listed with the other things waiting on you.

**Under `automatic`** the maintenance pass cuts it. On a pass with nothing
else in the way, the step:

1. finds the lowest-numbered release item that the Lead Product Manager
   admitted, that is not closed, and whose tag origin does not hold;
2. reads the commit origin's default branch holds, and the release's notes,
   `docs/releases/<version>.md`, as that commit carries them;
3. checks that the notes are there and last changed after the release was
   decided, and reads the commit they name, in the words "up to and including
   commit `<the commit's whole name>`". A release covers everything up to that
   commit and is tagged there, and its notes land on `main` after it, so notes
   waiting in review never claim work that landed while they waited;
4. runs every check a person's cut runs, in a worktree of its own detached at
   the named commit under the product's state directory, handed the notes as
   `main` holds them, since the named commit's own tree does not carry them:
   `HEAD` at the named commit, which `origin/main` holds, with a clean tree, the
   notes, release readiness matching the notes' stamp, the
   getting-started walkthrough, `make check`, and the release build. These are
   `scripts/cut-release.sh` itself, run with `YOYODYNE_RELEASE_CUT=automatic`
   and the notes in `YOYODYNE_RELEASE_NOTES`, which drafts nothing, opens no
   pull request, and tags nothing. Only the readiness check reads the live
   tracker: the harness names it in `YOYODYNE_RELEASE_BEADS_DIR`, which the
   script turns into `BEADS_DIR` for that check alone, and the walkthrough,
   `make check`, and the release build run with no `BEADS_DIR` and no other
   `BEADS_` or `BD_` setting. The script takes every `YOYODYNE_RELEASE_`
   setting out of its environment once it has read them, so no step it starts
   runs in the harness's mode or reads its notes, and those three steps also
   run without `YOYODYNE_CHANGED_GO_PACKAGES` and `YOYODYNE_FAILING_TESTS`, so
   `make check` runs whole. A named commit whose script is from before
   `YOYODYNE_RELEASE_BEADS_DIR` is given no `BEADS_DIR` either, and its readiness
   check finds the tracker through the checkout being a Git worktree of the
   primary one. The worktree and the notes beside it are
   removed afterwards. Before the worktree is made, and again however the cut
   ends, whatever is at its path in the product's `release-cut` folder is
   removed, so the next pass cuts without anyone clearing it: a worktree Git
   knows through Git, the lock a stopped Git command left included, and a
   folder Git does not know directly. A cut that fails says what was removed,
   or why the path could not be cleared. A link at that path, or a name that is
   not one entry of the `release-cut` folder, is named in the failure and never
   deleted;
5. records its intent to cut in `release-cuts.json` under the product's state
   directory, before any tag exists: the version, the named commit and the
   commit `main` held, the verdict and definition the readiness stamp records,
   the notes' digest, the gates that passed, and which process cut;
6. writes an annotated tag on the named commit under the harness's own
   identity (`Yoyodyne Harness`), pushes the tag alone to `execution.remote`,
   and reads
   origin back to confirm it holds the tag on that commit;
7. records the push on the release item, in a note naming the commit, the
   gates, and the readiness verdict, and on the pass, and files a `warning` so
   the channel says it. Where the run that landed the notes left the item open
   for its tag, the next pass closes it, recording the tag and its commit;
   otherwise the Lead Product Manager closes it on that note.

The tag push is what [the release workflow](../.github/workflows/release.yml)
publishes from, so the archives that ship are built by the workflow from the
tagged commit. The archives the gate builds in the cut's worktree only prove
the build works, and they are removed with the worktree. The release page's
text is the notes: the tagged commit's tree has none, or an earlier draft that
names another commit or none, so the workflow reads them from `main` with
[`scripts/release-body.sh`](../scripts/release-body.sh),
and takes them only where they name the tagged commit.

What it will not do:

- **Prepare anything.** Notes that are missing, older than the release
  decision, naming no commit or two, naming a commit `origin/main` does not
  hold, or carrying a readiness result that no longer matches a fresh reading
  refuse the cut, saying which. Nothing is drafted, committed, or opened, and the
  release goes back to the Lead Product Manager: a note on its item and a
  `warning` report saying its reviewed run has the notes or the stamp still to
  land. That happens once for each version of the notes, however often `main`
  moves.
- **Tag a commit that cannot publish the notes.** The release page is composed
  by the release workflow and `scripts/release-body.sh` as the tagged commit
  carries them, and the notes always land after the commit they name. So
  unless that commit's own tree holds the notes, its release workflow and
  `scripts/release-body.sh` must both read them from `main` (they mention
  `RELEASE_NOTES_FROM`). A commit from before they did, such as one older than
  the fix to the release step that landed on November 21, 2026, would publish
  a release with no notes: the cut is refused before the walkthrough,
  `make check` or the release build runs, and handed back the same way, saying
  so, and the notes have to name a later commit. A cut already recorded
  for such a commit and not yet tagged is dropped, and the next pass starts
  afresh.
- **Act on a parked release item.** While the Lead Product Manager has the
  release item parked, the step runs none of the release checks, writes no tag, finishes no cut
  recorded for it, and writes no note or report on it; the pass's own record
  says it is parked and why. Once she releases it, the next pass takes it up.
- **Cut after a failed check.** A failed walkthrough, `make check`, or release
  build writes no tag. The refusal names the check and the failures it printed:
  the walkthrough's `FAIL:` lines, or the tests and packages that failed. Where
  the check named none, or did not finish, it quotes the last lines it printed.
  All of what the checks printed is kept, up to its last 8 MiB, with secrets
  masked, in `<version>.failed-output.txt` in the product's `release-cut`
  folder, and the refusal says so. Each failed cut of a version replaces the
  output of the one before. The harness reads this from what the script prints,
  so it works for a named commit older than the harness running the cut.
  The refusal is noted on the release item once for each distinct failure: the
  same failure at another time, or with other temporary paths and durations, is
  not noted again. The next cut is tried once origin's default branch has moved
  past the commit it held. Every try, the repeated ones included, is the release
  step of the maintenance pass that finds it finished, saying when it was tried
  and what failed, and each pass that waits for the branch to move repeats the
  latest; `yoyo sweeps` shows them.
- **Cut while you have paused the harness.** `yoyo pause` stops the release
  step until you resume. The intake hold does not, because a cut chooses no
  work.
- **Cut more than one release a day**, or a version whose tag is already on
  origin. One a day is the release schedule you delegated to the Lead Product
  Manager, which her sweep is told and her release items state, and the cut
  holds to it as well. A tag in this repository that is not on origin and that the harness
  did not make is left for whoever made it.
- **Deploy.** A release is not a deploy, and nothing here starts one.

**An interrupted cut is finished from its record.** If the pass is killed, or
the push is lost, after the intent is recorded, the next pass reads where the
tag stands and acts on it:

| What the next pass finds | What it does |
|---|---|
| no tag here or on origin, and origin's default branch still holds the recorded commit with the notes there still naming it | writes the tag, pushes it, and confirms it, without running the gates again |
| no tag here or on origin, and the notes on origin's default branch now name another commit, or none, or the branch no longer holds the recorded one | marks the intent stale; the pass after starts a fresh cut and runs every gate again |
| the tag here on the recorded commit, not on origin | pushes it and confirms it |
| origin holding the tag on the recorded commit | adopts it as pushed: the earlier push landed |
| the tag, here or on origin, on any other commit | holds the release for the Lead Product Manager to choose a new version, with a note and a `warning`; nothing is moved or deleted |
| origin not answering | tries again on the next pass, counted; the third pass that cannot confirm the tag holds the release for the Lead Product Manager the same way |

A release held this way is not cut again under that version.

**The manual alternative stays.** Set `approvals.releases` back to `human`, or
leave it there, and `make release` is the cut. A tag you push by hand is
seen by the next pass, which then leaves that version alone.

**Retiring the hand-rolled scripts.** With the launch agent installed and the
maintenance part on, nothing the operator's two scripts did is left to them.
`~/.local/yoyodyne/yoyodyne-maintenance.sh` was what the retired
`com.yoyodyne.maintenance` job ran: its reconcile, its rebuild, and its
`yoyo slack ensure` are the steps above, and its restarts are the supervisor's.
`~/.local/yoyodyne/carry-out-queue.sh` opened items with a bare
`bd update --status=open` and then ran `yoyo triage rerun` on decisions already
recorded; a watching session carries out the development manager's recorded
decisions itself, and a re-run claims its item and clears a stale blocked status
with a note as it does, so nothing has to open an item ahead of it. Both can be
deleted, along with whatever schedules the second — a launchd job or a crontab
line of your own:

```sh
launchctl list | grep -i yoyodyne    # the supervisor's agent is com.yoyodyne.supervisor.<product>; anything else is yours
crontab -l | grep -i yoyodyne
rm ~/.local/yoyodyne/yoyodyne-maintenance.sh ~/.local/yoyodyne/carry-out-queue.sh
```

**Three failures in a row tell the roles without anyone reading this log.**
After a third failed maintenance pass, the harness files one warning in the
existing report pile. The finding names the pass, how many failures have
followed one another, when they began in the operator's local time with the
zone named, and the latest error on one line. The factory-flow program manager
receives it in her next pass and must answer it in her account and existing
digest and lane report; the development manager receives it too and owns
resolving the cause. Where no factory-flow program manager is configured, the
development manager watches it as well, and the finding says why.

A role is never named to answer for its own failing pass. When the failing
pass is the development manager's own, the factory-flow program manager answers
the finding and resolves the cause; where no factory-flow program manager is
configured, the Lead Product Manager does. When it is the factory-flow program
manager's own, the Lead Product Manager answers and resolves it. A pass of any
other role, another program manager's included, is routed as above, and the
operator is named only for a recorded person-only step, whichever role's pass
it is.

A session that ends in an error keeps the end of what it printed — its messages,
its process's output and standard error, and its final reply — on the pass
record, redacted as the rest of the record is and bounded to its last 2560
bytes, opening with `[earlier output omitted; retaining the last 2560 bytes]`
where its start was cut. The finding carries the latest failed pass's ending
after its sentence, cut further at its start where the whole would pass a
report's 4 KiB bound, and the pass of the role that answers it is handed the
same ending, so the cause can be read without the session. The one-line entry
in `yoyo status` does not carry it; `--json` has it as `failure_output`. A pass
recorded before this, or a session that printed nothing, carries none.

The dashboard's **Problems** section and `yoyo status` carry the same
finding from the shared read model. Further failures raise its count without
filing another report, and the status line names it even after reaching its
ordinary listing limit. Completing the watching role's pass or handling the
report does not clear it: only a later maintenance pass that carries out its work does. The
harness records the clearing in the report's handling log with the total
number of consecutive failures. A later run of failures is a new finding.
If filing or recording the clearing fails, a later pass retries both from the
sweep log, even if the affected pass succeeded before the finding was filed.
This applies to the recurring role passes recorded in the same sweep log too,
including failures before their first turn and failures during a turn. A role's
pass counts as failed only when a turn's actions were not carried out, it never
started, it was stopped under it, or it gave no account at all. A pass that
carried out its actions and says more work is waiting is partial, not failed:
it ends a run of failures and clears an existing finding as a finished pass
does, because a role whose queue is never empty would otherwise hold a finding
that can never clear. A reply that wrote its report block more than once is
read by its last block and is not a failure either. A held conversation or a
cadence that never fired neither counts nor clears; missed cadences and
provider waits do not count as failed executions.

Each line about a failing pass, on the dashboard and in `yoyo status`, starts
with what went wrong in ordinary words — for example "the architect asked the
developer a question, which it may not do, so the actions of turn 4 were not
carried out" — and then gives the count, the start time, and the record's own
text.

An error does not by itself make the finding the operator's. If a role
records its handling of the report as needing a step only a person can
take, that handling must supply `person_only` with a permitted reason, its
target, and the exact step. The reasons are `credential`, `repository-setting`,
and `protected-file`; the last accepts only provider-refused settings files
and files under `.yoyodyne/roles/`. An operator flag or ordinary repair prose
alone cannot transfer ownership to the operator. The factory-flow program
manager still watches unless her own pass is failing; the role named in the
finding still resolves the cause.

### The supervisor's checks on main

For a project that lists `main_checks`, the supervisor also runs them whole on
the head of the branch runs land on, every `execution.main_check_interval`,
four hours by default, and only when the branch has moved since the last run.
It works in a worktree of its own under the product's state directory and never
touches your checkout. Its checks run at a lower priority than the harness's
own work, so the tracker and the roles are served first while they fill the
machine ([the checks run on main](guides/configuration/runs.md#the-checks-run-on-main)).
`yoyo status` says when the branch last passed them on a
run's first try. A
check that fails has its failing tests run once more on the same commit. A test
that passes then fails only when the machine is busy: the run counts as passed
but not as clean, so the last clean commit later reports name stays the last one
that passed on its first try, and a warning names the test as failing under load with both results. A test
that fails again, or a failure whose output names no test, files a critical
report naming the commit, both runs' failing tests, the last commit that passed
on its first try and the commits between. Either way the next run waits for the branch to move. A run that could not run files a
warning and is tried again ten minutes later. While a run is under way, the supervisor
waits for it to finish before it moves onto a new build.
For a project that lists `main_forge_checks`, the supervisor also reads the
forge's result for those checks on the branch's head every ten minutes instead
of running them here, and `yoyo status` shows a line for each source in use
([reading the forge's result instead](guides/configuration/runs.md#reading-the-forges-result-instead)).
[The checks run on main](guides/configuration/runs.md#the-checks-run-on-main) has the rest.

### The supervisor's forge check

Beside the maintenance pass, and apart from it, the supervisor checks the forge
on a schedule of its own: every `execution.forge_check_interval`, five minutes
by default, for a project whose `approvals.publishing` is `automatic`. Each
check is one [`yoyo forge-check`](guides/configuration/publishing.md#publishing-through-pull-requests)
run from the supervisor's own binary. It reads every pull request waiting for a
person to merge it, and settles one that merged or closed, brings one the
target branch has moved past up to date, and reads the reviews and comments
left on the rest. For a project that sets `execution.upstream_branch`, it also
reads every pull request into the team's branch recorded with
`yoyo pull-request track`, and closes, gives back, or adds items as that pull
request merged, closed, or still carries them, and puts what people asked for on
one still open on the development manager's list without starting anything
([waiting for the team's branch](configuration.md#waiting-for-the-teams-branch)).
`yoyo reconcile` no longer reads these, so a maintenance pass that is slow, or
keeps failing at one of its steps, never delays the check: a
check falls due every interval whether a pass is under way or not.

Only one check reads at a time. A check that starts a repair round or an update
hosts that run itself, after saying it has finished reading, and the next check
starts on time while it does. A check that cannot reach the forge, or whose
tracker write does not go through, changes nothing it could not finish, says so
in the supervisor's log, and leaves it for the next check, which reads the same
change and acts on it again without writing a second note. Neither stops a run
or holds back other work. Run `yoyo forge-check` yourself to check the forge
now; it is safe to run beside the supervisor's own checks.

### Confirming what a pull request landed

The target branch does not require a pull request to be up to date with it, so
GitHub can merge a change onto a base nobody checked. After every landing through
a pull request the harness reads the merge commit and checks two things: that its
first parent is the base the change was checked and reviewed on, and that the
merge changed exactly the files the change changed, with the same content. For a
merge queue candidate the base is the one the queue recorded; for a run's own
pull request it is the base and head the run's review recorded. If either
differs, the harness files one critical report naming the merge and what
differed, because the revision that landed is not the one that was reviewed and
checked. A check that could not be made files a warning instead, and never holds
the landing up: the merge has already happened.

`yoyo merge-check --since <time>` makes the same check over the landings already
on the target branch since a time written as RFC 3339 with its zone, prints each
one and how it came out, and files each difference the same way. A landing the
harness recorded no review for, such as a pull request a person opened, is listed
as not checked, with the reason. It reads Git in this repository, so run
`git fetch` first to include landings the local copy of the remote does not yet
have.

### The tracker between machines

With `team.enabled` on, each forge check also reads the tracker's export,
`.beads/issues.jsonl`, as the shared target branch has it, and merges it into
this machine's tracker. Beads has no merge of its own for this file: `bd` 1.1.2
sets up no merge driver, so Git merges it line by line and conflicts whenever
two machines touch neighbouring items, and `bd import` keeps whichever row was
written last. So the harness merges item by item against what it last read:

- An item only one machine changed takes that machine's version. A shared row
  exactly as this machine exported it, down to the moment it last moved, counts
  as its own earlier version, not as another machine's edit, so an item that
  moved on after the commit is not held. An item another machine brought back to
  a state this machine once exported carries that machine's later moment, so it
  is taken as that machine's edit.
- Changes to different fields of one item are combined. So are notes both
  machines appended, each note kept once, and labels, comments, dependencies, and
  metadata keys. `bd import` cannot take a label or dependency away, so the harness
  removes one the merged version no longer has as a separate write.
- Two different values for one field, notes one machine rewrote, or one machine
  editing an item the other removed, cannot be merged. The harness edits neither
  version. It holds the item so nothing it chooses starts it, and tells the
  development manager in a report naming both versions. She records which stands
  with `keep_version`, and the next check carries that out and ends the hold. A
  hold also ends by itself once the two versions come to agree. Where the shared
  export removed the item, only this machine's version can be kept, because the
  harness cannot remove an item from the tracker; a decision to keep the removal is
  refused and the hold stands.

The import takes each item's write lock, as every other tracker write does. A row
whose item changed on this machine after the merge read it is passed over, and the
next check reads it again.

The holds and what was last read are kept in this machine's state, under
`tracker-share` in the product's directory, not on the item. The versions this
machine has exported are kept beside its tracker store, in
`.beads/yoyodyne-exported-versions.lock`, up to 32 for each item. The check only
reads the shared export: it commits and pushes nothing, so another machine sees
this machine's changes only once a commit that carries the export lands on the
target branch. A check that cannot reach the remote or the tracker changes nothing
and says so, and the next check tries again.

With team mode off none of this runs. A hold left from when team mode was on ends
at the next forge check or `yoyo reconcile`, and `keep_version` is refused.

## Setting up with `yoyo setup`

`yoyo setup` walks a project to an installation that can run work, as
questions: the tracker, the configuration, the checks read from what the
repository already declares, the tracker's sync remote, the index at the door of
each artifact home, the optional offer of
[reporting into Slack](reporting.md#reporting-into-slack), and, on macOS, the
[launch agent](#starting-the-product-and-stopping-it) that starts the product
with the machine, ending with `yoyo doctor`. Everything it does is something you could have typed, and it
asks before each step.

It changes nothing that is already there — a configuration that does not load is
handed back rather than regenerated, a sync remote the tracker already holds
keeps pointing where it points, and a Slack token already stored is left alone —
and it keeps no record of its own, which is what makes running it again safe:
every step looks at the installation first, says what was already true, and
resumes an interrupted setup where it actually got to rather than where a record
claims. `--yes` answers every question with the answer it proposes; the one
prompt it cannot answer for you is the keychain's own, which waits for each
Slack token to be typed. `--json` on its own asks nothing and changes nothing: it
reports the same steps machine-readably, saying what is already true and what
would still have to be done. `yoyo setup --yes --json` carries a walk out with
nobody at the terminal, and leaves the keychain step, and only that step, to a
walk somebody is watching.

## Checking the installation

`yoyo doctor` answers one question — can work actually run here — and answers it
before anything is spent rather than at the point a run discovers it cannot:

```sh
yoyo doctor            # everything it looked at, healthy or not
yoyo doctor --quiet    # only what is wrong
yoyo doctor --json     # the same findings, for something automating the repair
```

It looks at the `yoyo` on your `PATH` and whether it is the build you think it
is, Git and whether this project is a repository with something to branch from,
the tracker and whether it answers *here*, the configuration — and whether the
repository's own `.gitignore` keeps it from every clone and worktree (see
[when the repository ignores the configuration](configuration.md#when-the-repository-ignores-the-configuration)) — the deterministic
checks and whether this machine can run the programs they name, Node where the
product ships the dashboard — whose page only Node can draw, so a machine
without it fails the page's render check rather than passing quietly — each provider
your agents name — installed always, and authenticated where the harness has an
adapter that can ask, which today is Claude Code — whether a provider key is
exported in this shell, which is an authentication the harness no longer
carries, whether every agent runs on
one model with nothing to fail over to, forge access when the project publishes,
when reporting is on, this project's own Slack secrets and the sink that is
supposed to be using them, and each part the [`services`](configuration.md#services)
section declares — off, on with what it needs stored, or on with it missing.

**Every finding that is not healthy carries a remedy, and a remedy is a
command.** That is the whole difference between this and a status listing: what
it prints under a problem is what to run. `--json` carries the same findings with
the same remedies, which is what [the setup and repair
prompt](../skills/yoyo-setup/SKILL.md) has your own agent session act on rather
than parsing any of this.

```text
yoyodyne cannot run work: 2 problems, and 1 warning worth knowing about

problem  tracker                bd is installed but could not read this project's issues
                                fix: bd init
ok       checks                 4 checks configured, and every command resolves here
problem  provider:claude-code   claude is installed but not authenticated, so every agent invocation would be refused
                                fix: claude auth login
warning  slack-sink             no sink is running for this product, so nothing is being reported
                                fix: SLACK_BOT_TOKEN="$(security find-generic-password …
```

Findings come in the order you would fix them in — the tools, then the project,
then what the project turns on — rather than worst first, because the first
problem in the list is usually why the ones under it are problems too. `--quiet`
drops the healthy ones and changes nothing else.

The configuration finding is one of two the same way. A project with no
configuration is told to run `yoyo init`. A configuration that is there and does
not load is somebody's edit, which `yoyo init` refuses to write over and
`yoyo init --force` would delete, so its remedy opens that file in your editor
instead, and the detail says why it does not load. Where `YOYODYNE_CONFIG` names
a file that is not there, the remedy is to unset it.

The tracker finding above is the initialized-here half of two. A machine with no
`bd` on it at all gets the other, and its remedy is the tracker's own installer,
fetched from [the one home Beads has](https://github.com/gastownhall/beads):

```text
problem  tracker                bd is not installed, and every role reads and writes the tracker
                                fix: curl -fsSL https://raw.githubusercontent.com/gastownhall/beads/main/scripts/install.sh | bash
```

That is the same repository the README, the install script, and the getting-started
walkthrough send you to, and it is deliberately not a `go install` line: the
tracker moved to that home from `steveyegge/beads` and its released modules
still declare the old path, so `go install` of a path under the new home fails
on the mismatch, and a bare `go install` of the old one takes a build its own
documentation calls unsupported — which is what turned every pull request here
red on 2026-09-05. [The diagnosis](diagnoses/yoyodyne-ifd-125-6-beads-home.md)
has the evidence. `yoyo setup` hands you the same command, since setup does not
install `bd`.

### The harness's own dolt

The tracker's server mode needs a `dolt` program, and the harness uses only a
copy its own setup installed: `yoyo setup` offers to download dolt 2.7.6 and put
it at `tools/dolt` in the state directory, beside a record of what it installed.
It refuses, and writes nothing, where the download does not have the checksum
this build holds for the platform. Builds hold checksums for darwin and linux, on
amd64 and arm64. On any other platform nothing is downloaded, and `yoyo setup`
and `yoyo doctor` say dolt cannot be installed and print the command that lists
the published checksums.

`yoyo doctor` reports under `dolt`, as a warning, a copy that is missing, at
another version, or not the file setup installed, naming the version wanted. It
does not start `dolt` and does not look at one on your `PATH`. Until the copy is
installed the tracker's store is opened directly, as it always was, and no run
stops.

### The tracker's server

bd opens the tracker's store afresh for every command. The supervisor can
instead run one server that keeps the store open (`dolt sql-server`, from the
harness's own dolt), and every tracker command the harness makes is then answered
through it. dolt always opens a network port on this machine, so the server is
reached with a password, kept in a folder every session the harness starts is
refused ([runs](guides/configuration/runs.md)). That a real dolt 2.7.6 refuses a
connection without the password and leaves no secret under the store is
recorded in [the check against a real dolt](diagnoses/yoyodyne-real-dolt-check.md).
No configuration key turns the server off; until the harness's own dolt is
installed, the supervisor starts none and records why.

- The supervisor starts the server, starts it again if it dies, and moves it onto
  each new build. `yoyo stop` stops it after every other part. It is started and
  stopped only once the harness's own tracker commands in progress have finished.
- It listens on 127.0.0.1 only, on a port picked each time it starts, and refuses
  a connection without its password. Everything that lets a program in is in
  `services/tracker-server-<product>` under the state directory, made again at
  each start; the server's log is there too.
- Its process number, port, and start time are in
  `.beads/yoyodyne-writes/tracker-server.json`, beside the harness's locks, where
  every harness process that reaches the store reads them. A server is recorded
  as stopped only once its process has ended, and the record keeps that process's
  number so each command checks it. One that will not end is left recorded, and
  no other is started beside it.
- The harness opens the store directly only when that record says the server is
  stopped and its process is gone. Where it cannot tell, a command waits for the
  server up to its own limit and then counts as unanswered. `yoyo stop` settles a
  record left by a supervisor that is not coming back.
- Any other `bd` on this machine is sent through the server by lines the
  supervisor keeps in `.beads/.env`, which bd reads and Git ignores. The server is
  not started where Git does not ignore that file, or where it already says how to
  reach a server. The lines are taken out when the server stops.
- The maintenance rebuild of the store stops the server once it has checked for
  outside processes, and starts it again before letting other commands in.

`yoyo status` (the `Tracker:` line) and the dashboard's header say how the store is
reached: through its server and since when, opened directly and why, or waiting
for the server. `yoyo doctor` reports under `tracker-store`, as a warning, any
process outside the harness that has the store's files open directly.

A healthy installation says so in as many words, because an empty list of
complaints and a check that never ran read the same. It exits 1 when something
would stop work running and 0 otherwise.

**A warning is not a small problem — it is something about an installation that
works.** The `yoyo` on your `PATH` having drifted from the one you are running is
one. **Every agent on one model, and none naming an alternate** is another, under
`failover`:

```text
warning  failover               every agent runs on one model, opus on claude-code, and none names an alternate
                                a capacity window closing on that model stops every role at once until it lifts, and nothing fails over; set failover.enabled: true and failover.model on each agent …
                                fix: ${EDITOR:-vi} .yoyodyne/config.yaml
```

Nothing about it stops a run today. What it costs is paid the day that model's
window closes: on 2026-09-08 the seven-day limit on the one model all five
agents ran on closed with a reset five days off, no agent named an alternate,
and the harness waited the whole window out. [Failover](guides/configuration/recovery.md#serving-a-turn-from-a-permitted-alternate-model)
had shipped, off by default so that each agent's alternate is a choice somebody
made, and this project had never turned it on — a condition that was in the
configuration the whole time and is one line to state. The finding is healthy
once any agent names an alternate, or the agents run on more than one model,
and the healthy line says how far the cover goes.

**Every reporting finding is a warning too**, and deliberately so: reporting is an
observation and never a gate, so a sink you never started, a workspace that is
down, and a token nobody stored all leave an installation that runs work exactly
as it would have. They are still named, in full, with the command that ends each
one — what the exit status refuses to do is fail a machine that works.

**So is every service finding.** Each part the configuration's
[`services`](configuration.md#services) section declares gets a line of its
own — `service:slack`, `service:dashboard`, `service:scheduler`,
`service:maintenance` — saying it is off, or on with what it needs in place, or
on with what it needs missing: the Slack service without this project's two
tokens stored, the dashboard with a `keychain` or `file` token that is not in
the store its entry names. The remedy is the command that stores it, and a
part that cannot start reports nothing or serves nothing rather than stopping a
run, which is why none of these is a problem.

**A launchd job outside the product that manages its parts is a warning too**,
under `maintenance-job`, on macOS: the operator's old
`com.yoyodyne.maintenance` job, loaded or installed to load at the next login,
named with its property list and each part it duplicates, read from the script
it runs:

```text
warning  maintenance-job        the launchd job com.yoyodyne.maintenance is loaded, a second manager of the product's parts beside the supervisor
                                it starts, kills, and restarts the scheduler (`yoyo work --watch`), which the supervisor's scheduler child does; …
                                fix: yoyo start
```

The remedy is the verb because the verb is what retires it
([starting the product](#starting-the-product-and-stopping-it)); the doctor
itself only asks `launchctl` and reads the files.

**A running part whose build cannot read the configuration is named, under
`config-readers`.** The configuration finding says the build making the
diagnosis reads the file; a part of the product started days ago runs the build
it was started from, and a key a landing has added since is one that build
refuses — the whole file, on every read. On 2026-09-28 the effort lines reached
the main checkout at about 11:10 AM Pacific while the dashboard ran a build
from 4:36 PM two days earlier, and the dashboard showed nothing but `field
effort not found in type config.agentDocument` until it was restarted at 1:28
PM; the watch and the installed binary had been checked, and the dashboard had
not. So each long-running part — the supervisor, the Slack sink, the scheduler
(`yoyo work --watch`), and the dashboard — records as it starts which build it
is, which file it reads, every configuration key its build reads, and the
search path it was started with, under
`projects/<product>/state/config-readers/` in the state root, with one record per
process and start time. For the same service and process id, only the latest
startup record is compared: the watch and supervisor keep their process ids
when they restart into a deployed build, and the new account supersedes the
previous build's record. Starting another dashboard keeps the first dashboard
in the comparison while both processes remain running. An instance is live
only while its process is: one that has exited and not been collected, or a
later process given the same number, is not the part
([the copy a deploy replaces](#starting-the-product-and-stopping-it) says
why), and the supervisor removes the records of instances that are gone. The
doctor reads the
records of every live instance, reads the file each one reads as it stands
now, and names every key in it that part's build would
refuse, with the part, its build, and its process:

```text
warning  config-readers:dashboard  the dashboard service, running build 0364141b2c3d as pid 4242 since 2026-09-26 16:36 PDT, cannot read agents.developer.effort in …/.yoyodyne/config.yaml, so every read it makes of the configuration fails
                                the supervisor replaces the dashboard it runs with one started from the deployed build, ready before the old one stops, once the binary on disk is one that reads every key; a dashboard started by hand is stopped and started again with `yoyo dashboard`, and `yoyo stop` and `yoyo start` restart the product's now
                                fix: kill 4242 && yoyo dashboard
```

The comparison needs nothing of the older build but the list it recorded, so a
newer doctor answers it for a part whose types it no longer has. A key it
cannot read is named once, as the key the decoder stops on, and nothing under
it is looked at. A part whose build leaves out settings it does not know
([a setting a running build does not know](configuration.md#a-setting-a-running-build-does-not-know))
is said to go on without them rather than to fail every read. A mismatch on
the scheduler whose build refuses the whole file is a problem, because a watch
that cannot read the configuration chooses nothing; on a scheduler that goes on
without the settings, and on any other part, it is a warning, for the reason
every service finding is. The remedy restarts the part
now; the watch restarts itself into a deployed build between runs, the
supervisor restarts the sink between its passes, replaces the dashboard it
runs, and takes up the deployed build itself after its maintenance pass is
recorded, so on those parts the command is for not waiting. The `kill … &&
yoyo dashboard` remedy above is for a dashboard started by hand; for the one
the supervisor started, the remedy is `yoyo stop && yoyo start`. With nothing mismatched the finding is healthy and names
each running part and its build. A part started from a build older than the
record writes none, and the comparison says nothing about it rather than
calling it current. `yoyo config validate` says the same on its standard error
and under `unreadable_by_running` in `--json`, without moving its exit code,
and `yoyo status` carries each one on its fourth line (below), as the
harness's move. A landing makes the same comparison against the configuration
as the integrated commit holds it, read from Git rather than from the primary
checkout, which can still be behind the forge's merge. Each running part that
cannot read it is named on the landed item, in a note that opens
`Running parts that cannot read the configuration this landing left:`, and
under `config_mismatches` in the run's
outcome or the sweep's result, so a landing that adds a key names the parts it
leaves behind when the harness records the landing, rather than when somebody
next opens the dashboard. A part that reads a file outside the repository is
compared against that file as it stands, since no landing changed it. The
landing also compares
the shipped templates at the previous and integrated commits. Keys newly
introduced there are compared against every running part's recorded schema,
even when its active configuration has not adopted them. Incompatible parts
are named separately, with their builds and the new keys, in a note opening
`Running parts that cannot read new keys in shipped templates:` and in the
outcome or sweep's result under `template_config_mismatches`. This warns that
adopting the keys would make those builds fail to read the configuration; it
does not say the file they read now is broken. Changing a value or repeating an
existing key on another agent introduces no key. Both comparisons include keys supplied
by YAML merges, with explicit values and earlier merge sources taking precedence.
When the forge queues a merge, both comparisons wait for confirmation that it
landed. Reconciliation then makes them before settling the item, using the
run's recorded previous revision and the confirmed merge commit, even if
another change has since advanced the target branch. Every comparison is
saved on the run before attempting to record its finding on the item, including
any failure reading the configuration or template. If that write fails, the
saved comparison remains an outstanding delivery for the next sweep, even if
an immediate landing has already settled its item and removed its worktree.
`yoyo status` names that delivery under **Waiting on the harness**, with the
recording failure; `yoyo reconcile` retries the saved account without replacing
it with a comparison of services or files that changed afterwards. A queued
merge keeps its item settlement outstanding until delivery succeeds. A merge
whose confirmation failed is compared when a later sweep confirms its
publication.

It changes nothing. Nothing here installs, authenticates, restarts, or edits a
configuration, and no credential is ever read: whether a secret is stored is
asked in the form that answers without producing the value.

The two checks worth calling out are the ones that catch an installation that
was working and stopped. **A long-running sink is started from a binary that
keeps moving underneath it**, so the build that is reporting and the build that
is installed drift apart with no event between them — nothing fails, nothing is
logged, and the milestones added since it started are simply never posted, which
in a channel reads as a quiet week. The version is asked first, because that is
what you installed by; the revision behind it is asked second, because on a
harness developing itself the version cannot answer at all. Every unreleased
binary reports the same version, so a sink started last week and the binary
diagnosing it compare as identical — a clean report over exactly the drift being
looked for. Two revisions are two places in one history, so where the versions
agree and the revisions do not, the revisions settle it; and where there is no
pair of revisions to compare, the finding says the comparison was not made rather
than reporting the versions agreeing as if it had been. And **on a machine running more than one
harness, "a Slack token exists" is true for all of them and right for at most
one**, so what is checked is this project's own pair under names that carry the
product, and whether the sink that is running was launched with them. See
[Reporting into Slack](reporting.md#reporting-into-slack).

A stopped sink is the one finding here you need not act on by hand. On macOS,
`yoyo slack ensure` starts one if nothing is reporting for this product, from
this product's own keychain items, and does nothing when a sink is already
running. With the Slack service enabled in the
[`services`](configuration.md#services) section, that is what
[`yoyo start`](#starting-the-product-and-stopping-it)'s supervisor does for the
sink — the same lease-checked start, made again whenever the sink dies, within
the supervisor's bounds — so on a product that has been started the finding
clears itself. The drift above clears itself the same way there: the supervisor
[moves the sink onto each build deployed over it](#starting-the-product-and-stopping-it). The verb is still there for a product nobody has started, and
for a pass of your own. `yoyo doctor` only diagnoses — it changes nothing, and
starting the sink is the other command's job.

### Which provider authentication is supported

**A provider authenticates by its own login, held in its provider home.** That
is the one authentication an invocation the harness makes receives: `claude auth
login`, `codex login`, or — for a pooled account, which has a home of its own —
the same login with that home named, which is the command the `account:` finding
hands you.

**A key exported in a shell is not it.** `ANTHROPIC_API_KEY`,
`CLAUDE_CODE_OAUTH_TOKEN`, and `OPENAI_API_KEY` each read as a credential, and
every process the harness launches is given an environment built from an
allowlist with credentials dropped from it — so none of the three reaches a
provider invocation, a check, or a Git command. It used to: before
`yoyodyne-ifd.408` an invocation inherited the harness's whole environment, so a
key in a shell profile authenticated every one of them. An installation relying
on that does not degrade when it stops working; the provider refuses its next
run.

So the state is named before that run happens, under `provider-authentication`:

```text
warning  provider-authentication  ANTHROPIC_API_KEY is exported here and reaches no invocation the harness makes
                                  every invocation is built from an allowlist and a name that reads as a credential is dropped from it, so an installation authenticating a provider this way is refused by that provider rather than degrading; provider authentication is the provider's own login, held in its provider home
                                  fix: claude auth login
```

It is a **warning** rather than a problem, by the question this command separates
the two with. A key exported beside a provider that is signed in stops nothing —
the login is what authenticates and the key is dead weight. A key exported
*instead* of one stops everything, and that is already the `provider:` finding's
problem; naming it twice would count one broken installation twice. Read the pair
together: `provider:claude-code` saying the provider is not authenticated, with
this beside it, is the whole story — you can run `claude` in your own shell, and
the harness cannot.

Two other surfaces say the same thing, so it is not only found by somebody who
thought to run a diagnosis. `yoyo config validate` says it beside the validity
answer, on standard error, without changing the exit code, and carries the
variable names under `provider_keys` in its `--json`. And `yoyo slack` says it
once when the sink starts — the shell that starts a sink is usually the shell the
harness was started from, and that process is the one an operator leaves running.
All three name the variables and never their values.
[The environment a check runs in](guides/configuration/runs.md#the-environment-a-check-runs-in)
is where the allowlist itself is stated.

### Where the state is, and moving it

Everything the harness records — runs, conversations, worktrees, reports, the
pause below — lives under one directory outside the repository, the state root.
It is `YOYODYNE_STATE_HOME` where a shell exports it, otherwise the
`state_root` in this machine's `~/.yoyodyne/machine.yaml`, otherwise
`$XDG_STATE_HOME/yoyodyne`, otherwise the machine home, `~/.yoyodyne`. Where
`~/.yoyodyne` does not exist, or holds only `machine.yaml`, and the earlier
builds' default does (`~/Library/Application Support/Yoyodyne/state` on macOS),
the earlier one is kept, because that is where the state is; nothing moves it on
its own, and [`yoyo home migrate`](#moving-into-the-machine-home) is what does.
A `machine.yaml` left in `~/.config/yoyodyne`, where earlier builds read it, is
read while `~/.yoyodyne/machine.yaml` does not exist, so the home it names is
not lost before the migration moves the file.

Inside it, each project has a directory of its own, `projects/<product id>/`,
holding `repository.json` — which repository the id is bound to — and the
project's `state/` and `worktrees/`, with the configuration and its personas
beside them where the repository does not carry its own. The operator's pause
and the provider accounts are at the top, because they serve every project.
`yoyo project list` names every project directory, what it is bound to, and
whether that repository is still there; a start from a second clone, from
another product using the same id, or against a bound repository that has gone
refuses and names `yoyo project bind` or `yoyo project rename`, which
[the configuration guide](configuration.md#a-product-id-names-one-repository-on-the-machine)
describes. Every part of the
product resolves it the same way, and it is never set in the project's own
configuration; [`state_root`](configuration.md#where-the-harness-keeps-its-state-state_root)
is the whole of the setting. `yoyo doctor` says which directory it is and which
of those four put it there, under `state`:

```text
ok       state                  the durable records live in /Users/you/.yoyodyne, from default; the marker in /Users/you/src/example/.git/yoyodyne/state-root agrees
```

The first process that opens the root for a product records it in
`.git/yoyodyne/state-root` of the product's checkout, and from then on a
process that resolved a different root refuses to start rather than keeping a
second, divergent copy of the product's state. The refusal names both roots,
the layer the new one came from, and the marker. The usual cause is a shell
or a launch job carrying a `YOYODYNE_STATE_HOME` the rest of the product does
not have. Unset it, or correct the setting, and the refused command runs.
`yoyo doctor` reports the same disagreement as a problem before anything
refuses. The refusal and the finding both say which process recorded the
marker and when — its process id, its command line, and the moment, kept
beside the marker in `.git/yoyodyne/state-root.writer` — so a marker you did
not expect can be traced to what wrote it. A marker recorded before that was
kept says it names no writer, and gives the marker file's own time.

**A marker naming a root that no longer exists is stale, and one command
clears it.** It happens when whatever recorded the marker was working on a
temporary state root that has since been deleted, or when the state was moved
and the marker left behind. There is no state at the root it names, so nothing
is split, but every command from the checkout still refuses to start until the
marker is replaced. The refusal says the root is gone and names the command,
and `yoyo doctor` gives it as the remedy under `state`:

```text
problem  state                  this checkout's state-root marker names /private/var/folders/…/deleted-root, which no longer exists, so every command from here refuses to start
                                fix: yoyo state-root rebind
```

`yoyo state-root rebind`, run from the product's checkout, records the root
this shell resolves in the marker's place, and says what it replaced and who
had recorded it. It replaces only a marker whose root is gone: a marker naming
a root that is still on disk is the product's state, and rebind refuses it with
the same refusal as every other command, because moving off state that is there
is the deliberate move below. A marker that already agrees is left as it is.

No test writes a marker into a real checkout. Inside a test binary the harness
refuses to record one anywhere outside the temporary directory, so a test that
ran a command against this repository's own configuration fails instead of
leaving the primary checkout's `.git`, which every worktree of it shares,
holding a marker that names a deleted temporary directory.

Moving the state on purpose is four steps, in this order:

```sh
yoyo stop                                   # nothing may be writing while it moves
mv "$HOME/.yoyodyne" /Volumes/work/yoyodyne-state
mkdir -p ~/.yoyodyne && printf 'state_root: /Volumes/work/yoyodyne-state\n' > ~/.yoyodyne/machine.yaml
yoyo state-root rebind                      # in the product's checkout: the old root is gone now
yoyo start
```

Another product on this machine shares the root unless it is moved too. Each
product keeps its records under `projects/<product id>/state/` (under
`products/<product id>/` in a root the earlier builds laid out, which is read
that way until it is moved), each product's checkout has its own marker, and the pause is kept at the root, so on a shared
root one pause stops every product on it. Moving one product's state gives it
a pause of its own. Moving every product's state together keeps one pause, and
that means following the steps above in each product's checkout.

### Moving into the machine home

A build that finds the state in the earlier builds' home
(`~/Library/Application Support/Yoyodyne/state` on macOS) and none in
`~/.yoyodyne` moves nothing on its own: it keeps using the earlier home, says so
once on every command that opens it and on `yoyo doctor`, and names the command
that moves it. A run a deployed build's restart preserved is still where it was,
so the session that comes back re-adopts it. `yoyo home migrate` moves it:

```sh
yoyo home migrate        # from the product's checkout, so its binding is written from it
```

It moves nothing while any run, conversation turn, or recurring pass is in
flight, and says in one sentence which ones and in which product — a run a live
process holds, a turn a live process is taking, the watch session and the passes
it has claimed, the supervisor, the Slack sink. A run a redeploy preserved, with
no process behind it, is not in flight and moves with everything else. So let
the runs finish, or stop the product with `yoyo stop`, knowing that stopping the
watch session cancels the runs it is hosting with their branches and worktrees
kept, and run it again. Once nothing is in flight it moves, in order, each
product's records — runs, the triage docket, collected reports, conversations
and memory, sweep and pass records — from `products/<id>/` into
`projects/<id>/state/`; each external configuration from
`~/.config/yoyodyne/projects/<hash>/`, with whatever was kept beside it, into
`projects/<id>/` for the id the file names; each worktree into
`projects/<id>/worktrees/`, telling Git where it now is with
`git worktree repair` and rewriting the worktree path on the run record that
names it, with the old path kept beside it on the record; the operator's hold,
the provider accounts, the logs, and the record of heavy check places, which is
one record for the whole machine, to the top; and
`~/.config/yoyodyne/machine.yaml` to `~/.yoyodyne/machine.yaml` where it exists.
It writes each project's binding from the checkout it was run from, from a moved
worktree, or from the repository an external configuration names, and any it
cannot is written by that project's next start. It then prints what it moved and
what it left behind, naming each, and leaves a file in the emptied home naming
`~/.yoyodyne`. It points the [state-root marker](#where-the-state-is-and-moving-it)
of every repository bound into `~/.yoyodyne` at the new home before it ends, so
a build from before the machine home, which still resolves the emptied home, is
refused naming `~/.yoyodyne` rather than started there; a checkout whose marker
it could not reach follows the state to its new place on its next command.
Every step is one move that is made or not, so a migration that stops part way
names what it did not move, marked `NOT MOVED`, and running it again finishes
it. A home `state_root` or `XDG_STATE_HOME` names is laid out the new way where
it stands, and `YOYODYNE_STATE_HOME` set in the shell keeps the migration
deferred: the command refuses rather than move a home that shell chose.

**Stop a dashboard you started by hand before migrating.** `yoyo home migrate`
cannot see a dashboard started with `yoyo dashboard`, because it holds nothing
the in-flight check reads, and one left running goes on reading the earlier home
after its records have moved. The command says so before it moves anything.
The product's own dashboard is a part of the product: the supervisor is in
flight while it runs, so `yoyo stop` stops both before the migration moves
anything. A dashboard you started by hand is yours to stop; start it again
afterwards and it reads the machine home.

**Do not create `~/.yoyodyne` by hand before migrating.** The harness uses the
earlier home only while `~/.yoyodyne` does not exist, or holds nothing but
`machine.yaml`, so creating it for any other reason points the next start at an
empty home, and every product starts as if it had no history. If that has
happened, move whatever was put there aside, so that it holds at most
`machine.yaml`, and the next start is back on the earlier home; then run the
migration.

## Pausing everything, and resuming it

`yoyo pause` stops everything the harness would spend on a provider, and
`yoyo resume` starts it again:

```sh
./bin/yoyo pause      # to conserve tokens, or for any other reason of your own
./bin/yoyo resume     # everything parked on it carries on
```

It is one durable switch over the whole machine rather than one item. Every
provider-call boundary reads it before it spends — a developer attempt, each
reissue of one after a refusal, a reviewer invocation, a conversation turn — so
a pause placed while a developer is working reaches that run at its next
attempt rather than only reaching the runs that had not started. The flag lives
at the state root rather than under a product, because what makes you pause is
an account or an afternoon rather than any one project — so it stops every
product whose state is kept at that root, which is every product on the machine
unless one of them was [moved](#where-the-state-is-and-moving-it).

A run that meets the pause parks exactly as one waiting out a
[usage limit](#waiting-out-a-provider-usage-limit) does, on the same machinery
with you as its reset instead of a clock: the park is durable before any waiting
starts, and the item stays claimed with its branch, worktree, and developer
session all preserved. A process already parked acts on `yoyo resume` within
seconds and carries on unaided; one that exited while the pause stood is
continued by `yoyo run <beads-id>`. While the pause stands nothing settles such
a run, however long it stands. Once it is lifted, one that nothing continues
within half an hour is settled by the next
[`yoyo reconcile`](#recovering-interrupted-runs) as a run with no process behind
it — its change kept and its stoppage docketed for the development manager —
rather than holding a developer slot until somebody types the command. Nothing is cancelled, so nothing has to be
reconciled afterwards — which is the whole difference between this and killing
processes, where the run lands cancelled and the work has to be developed again
from scratch once
[the claim it left behind](#claims-with-nothing-working-on-them) is given back. A
conversation turn is refused
rather than parked, because there is a person in front of it: saying the same
thing again once the pause is lifted takes the turn that was refused. `yoyo
review` is refused for the same reason, having no run to park.

The honest boundary is that a provider call already in flight is not
interrupted. The flag is read before a call, so a generation that is already
streaming finishes and is charged for, and the pause takes effect at the next
boundary — which for a developer attempt can be minutes away. Stopping a
generation mid-flight would throw away what it had already cost and leave the
run needing the same work again, which is the cost that makes a kill the wrong
verb in the first place.

Time a run spends held is accounted under its own kind, separately from what a
provider's refusals are allowed to spend: a hold never eats a run's
`execution.usage_limit_max_pause` budget, and nothing bounds it, because the
thing that lifts it is you. `yoyo status` — on its "Needs a human" line, and as
a banner over every one of [its live modes](#following-a-run-a-conversation-or-a-branch-review)
— and the conversation's `/status` all say when the pause was placed, because a
system somebody paused and forgot looks exactly like a system that died.

This pause is this machine's alone. It is never shared with another machine
working the same repository, so one collaborator cannot stop another's machine.
A project that turns [team mode](guides/configuration/publishing.md#working-one-repository-from-more-than-one-machine-team)
on has a shared switch as well, the team pause:

```sh
./bin/yoyo pause --team           # no factory working this repository starts new work
./bin/yoyo pause --team --clear   # every factory starts new work again
```

It is the reference `refs/yoyodyne/pause` on the shared remote, and it is the
shared form of the narrow hold below rather than of this pause: while it is set,
no factory in team mode starts new work the harness chose, runs in progress
finish, and repair rounds and waiting pull requests carry on. An item you name
with `yoyo run` on your own machine is still started. Each factory reads it in
the fetch it makes before claiming an item, so a factory that cannot reach the
remote starts no new work either. `yoyo status` says, above its four lines,
that the team pause is set and who set it, as this machine last read it from the
remote. On a project with team mode off there is no team pause: `yoyo pause
--team` is refused, and a pause reference left on the remote is never read.

This is the broad switch, and there is a narrow one beside it. `yoyo pause` stops
everything including the runs already under way, which park keeping everything
they have; the conversation's [`/hold`](guides/conversation/steering-the-work.md#steering-the-work-from-the-conversation)
stops only the harness choosing new work and lets what is running finish. Reach
for the first when the reason is your account or your afternoon, and the second
when the reason is the queue.

`yoyo release` lifts that narrow hold from a terminal:

```bash
./bin/yoyo release   # the harness may choose work from this backlog again
```

It is the same record `/release` lifts — one file under the product — so it does
not matter which surface placed the hold or which lifts it. It is here because a
hold you did not place is the one you are most likely to meet with no
conversation open: the failure-storm brake holds intake itself when runs keep
blocking, and every report of a held intake at a terminal names this command
beside `/release`. Releasing what is not held is not an error, an item you name
with `yoyo run` was never subject to the hold, and a watching `yoyo work` session
starts choosing again at its next poll. Placing a hold stays in the conversation,
where the reason for it can be recorded with it. Who lifted a hold is recorded
beside the absence — `intake-release.json` under the product, naming the hold it
lifted, when, and by whom: this command, the conversation and its turn, or the
harness and what moved it — because the channel owes you who ended a hold it
announced: [the release is said once, by whom](reporting.md#a-finding-that-needs-your-hand).

## Working only on the epics you name

Epic mode is for when you want the factory to work on one or more epics and
nothing else. [Working on one epic](guides/epic-mode/working-on-one-epic.md) is the short guide from naming
one to its delivery; this section and the ones after it are the full rules.
Naming an epic is your act alone:

```bash
./bin/yoyo epic start yoyodyne-ab1 --words "finish this first"   # names it and turns epic mode on
./bin/yoyo epic add yoyodyne-ab1 yoyodyne-ab1.9                  # adds an item to it
./bin/yoyo epic remove yoyodyne-ab1 yoyodyne-ab1.9 --words "not needed now"   # takes it out
./bin/yoyo epic budget yoyodyne-ab1 40                           # sets or raises its limit, in dollars
./bin/yoyo epic list                                             # shows the record, and where each epic stands as status shows it
./bin/yoyo epic end yoyodyne-ab1                                 # ends it; its record is kept
./bin/yoyo epic land design-x                                    # lets one document kept waiting for the epics land now
./bin/yoyo epic keep design-x                                    # keeps it until epic mode ends, and asks nothing more
./bin/yoyo epic send-back yoyodyne-ab1.4 --reason "she publishes one a pass"   # gives work that moved up back to the role that carried it
./bin/yoyo epic off                                              # back to goal mode
```

`start` is accepted: every way the harness starts work asks whether it may start
under the epics you named. It would be refused, naming each, if one did not. One
command of yours is listed as always starting and does not ask: a review of a
branch that you ask for with `yoyo review`. `make test` reads the whole program
for calls that start a provider's session or take a run's lease, and fails on one
that is on neither the list of ways work starts nor a list of calls that start
none, with why. It also fails on any other code that uses the review behind
`yoyo review`, or that runs that command as a process.

`start` refuses an epic whose description is empty, because the check of the whole
epic compares the finished work with what the description asks. It refuses no other
description. An epic still open keeps the description it was named with, so `start`
turning epic mode back on for it is not refused.

`start` records every open item below the epic as its members, and prints that
list. The members are that list and what you add. An item moved below the epic
afterwards, or created directly under it, may not start until you add it, and the
epic itself is not a member. A piece made from a member may start without you once it
is judged to ask only for what you named: see [what joins a named epic](#what-joins-a-named-epic).
A member waits on a prerequisite outside the members, which is not started.
`start` and `add` refuse an item that another open epic has, or that joined one,
and name that epic.

`start` is also refused while open work outside the epic could block a member,
because nothing outside the epics you name starts and the member would wait for
it. From every member and the epic itself, it follows each dependency an item
waits on and each child it holds, at any depth, stopping at closed work and at
work in the epic. The refusal names every open item it reached, its title, the
member it could block and how, and ends with one command that names the epic
with all of them added, such as
`yoyo epic start yoyodyne-ab1 yoyodyne-x yoyodyne-y`: `start` takes items to add
beside the epic, and so does `add`, as one act. `add` is refused the same way
while the items it adds reach open work outside the epic, and its refusal gives
the one `add` that brings them all in. Both read the links from the tracker each
time, and are refused where it cannot be read.

While epic mode is on, a role is refused a link that would make a member, a piece
that joined, or the epic itself wait on open work outside its epic, or hold such
work as a child: adding the dependency, moving the work under it, creating an
item under it, or proposing new work under it. A proposal is checked when it is
made, so it is neither admitted nor put to you, and again when it is carried out,
whoever decided it, you included: one refused then creates nothing, is no longer
waiting on anybody, and its refusal is recorded on it. The refusal goes to the role, names the member, the item and the
`yoyo epic add` that would bring it in, and nothing is changed. The one creation
allowed is the development manager's split of a member or a correction the epic
owes, which is judged for joining as it is made. A developer's landing that names
such work as what its item waits on is held to the same rule: the item is parked
instead, and the parking reason names the epic and the add. Your own commands, and
changes a person makes to the tracker directly, are never refused, and no link is
ever removed.

Such work can still come to block a member: a link made before this rule, one a
person wrote to the tracker directly, or closed work opened again. On each
scheduler pass while epic mode is on, the harness follows the same links from
every open epic, and for each open item outside it finds, it files one question
to the Lead Product Manager, naming the epic, the member, the item, the link and
the `yoyo epic add` that would add it. Its identifier is written into the epic's
progress first, in `epic-progress.json`, so one item is asked about once for one
naming, a restart files nothing twice, and a pass that cannot read the tracker
files nothing and tries again on the next. `yoyo status` names it as the Lead
Product Manager's step while the item is open and outside, and Slack sends it to
you directly once, for your information. The item never joins on its own and
starts nothing; her answer is to have the work rewritten so the member no longer
needs it, or to ask you whether to add it. A build older than this one refuses a
progress file holding such a question, and so starts nothing.

`remove` takes one item out of an open epic, a member or a piece that joined it.
It is also your answer no to a question the harness put to you about whether an item
that never joined belongs in the epic, a finding or a piece: it keeps that item out,
the record marks it as kept out rather than taken out, and the question leaves
`yoyo status`, the dashboard and the Blocked list. Your words are required and kept,
with when it was taken out and, for a member, when and how it had been put in. The item no longer starts, a run under way for it
waits with its work kept, and another epic may have it. A piece that joined and was
taken out cannot join again. `add` puts an item back, and the record keeps the
removal. `remove` prints each piece that came from the item, which stays, with the
command that takes it out. It refuses an epic that was never named or has ended, and
an item that is not in it and that you were not asked about, or that is already out;
where the epic's progress cannot be read it takes out only an item in its recorded list.
Keeping out an item that never joined leaves an earlier check of the whole epic standing,
because that check never read the item. A build older than `remove` refuses a record that has a
removal, and so starts nothing; likewise a build older than keeping an item out refuses a
record holding one kept out, until it is moved onto the newer build.

`budget` sets the limit on what an open epic may spend, in the cost the provider
reports, in US dollars. There is none unless you set one, and running it again
replaces it, to raise or to lower it. It is kept in the record of named epics with
when you set it, and `list` shows it. Once what the epic has spent reaches the limit,
nothing new starts in it: the scheduler does not pull its members, and neither a run
you name nor a fresh run the development manager decides after a stop begins. Work
already started finishes its repairs, its review and its landing, so the epic may end
above its limit, and `yoyo status` says by how much. A build older than `budget`
refuses a record that has one, and so starts nothing.

What an epic has spent is the provider reported cost of every run whose start was
written down for that naming of it, each run's developer, reviewer and repairs
included. A run written down for two epics, such as a document answering both, is
shared equally between them, so nothing is counted twice, and what an item cost
before you took it out stays counted. Each judgment of what joins the epic, of a
piece that may join or of a review comment, and each check of the whole epic is added
at the provider reported cost recorded under its own identifier, and so is each role
pass an event of the epic woke. A run that cannot be priced from all of its record,
and a judgment, check or pass whose cost is not all recorded, is counted beside the
figure as unknown, never as costing nothing, and is never counted toward the limit.
Each time the project's checks were run for the check of the whole epic is counted
too; those runs call no provider.
`yoyo status` shows the figure for each epic that has spent anything or has a limit,
with how many runs, judgments of what joins it, other paid calls and role passes it
is over, says when it reaches four fifths of the limit, and gives the command that
changes it.

`end` leaves epic mode on, the last epic included, and `off` ends no epic. While
epic mode is off you can still add to an epic or end it. `start` on an epic you
ended names it again, with the items below it now. `start` on an epic still open
while epic mode is off turns epic mode back on and changes no members; it prints
each open item below the epic that is not a member, with the command that adds
it. Whenever `start` turns epic mode on, it prints every other open epic that is
worked on again, with the command that ends each.

The record is `epic-scope.json` in the product's state directory. All but `list`
are [refused from a process the harness launched](#where-a-finding-that-needs-your-hand-goes),
for a role or on its own schedule.

The harness keeps what it remembers about each epic in `epic-progress.json` beside
that record, which your commands never write: the pieces that joined it, review
comments acted on, checks of the whole epic, its delivery, and each start and paid
call, written down before it is made. For now the starts of runs are written there,
each pointing to the run's own record, and [the pieces that may join](#what-joins-a-named-epic)
with their judgments. There is one entry for each time you
named an epic, so an epic you ended and named again starts with an empty one and
the old entry is kept. `epic-progress-begun.json` lists the namings whose entry was
begun, which shows that an entry once existed. Neither file is made until the first
run starts in an epic you named or the first piece is put to be judged, and neither is read to decide a start while epic
mode is off. While it is on:

- Either file being there and not readable whole refuses every start that asks
  about the epics, as a record of the named epics that cannot be read does. Your
  own conversation goes on. `start` of a new naming and `add` are refused too.
- An epic listed as begun with no entry, or with an entry that is not empty and is
  not listed, starts nothing. Other open epics carry on. `yoyo epic end` and then
  `yoyo epic start` begins it again.
- Both files missing reads as nothing kept yet, and what they held is lost.
  `yoyo status` says so where a run of the epic is older than anything kept of it.
- An item found in two open epics, which only a file changed by hand can cause,
  starts in neither until you end one of them, or take the item out of one.

A run of a member is written down before it is reserved. One that is then refused
is taken back out, and one that cannot be written down is not started.

### What joins a named epic

An item the development manager creates under a member, splitting or replacing it,
may join the epic without you. A session in the reviewer's role that wrote nothing it
judges is given the epic's description as it read when you named it, the items you took
out with your words, the text of what the piece came from, and the piece's title,
description, design and acceptance criteria. What it came from is the member's title,
description and acceptance criteria as they read when you put it in: `yoyo epic start`
and `yoyo epic add` copy them beside each member, so a later edit of the member does not
widen what its pieces may ask. A member you put in before this copy was kept is copied
the first time a piece of it is judged, marked as copied late, and that copy is used
from then on. For a piece split from a piece that joined, it is that piece's text where
it reads as a judgment found inside; for a correction, what the check of the whole epic
found missing. A member you took out gives nothing, and a piece of it does not join.

Where it answers that the piece asks only for what the description or what it came from
already asks, the piece joins and may start, so a piece that carries out part of a member
you added joins, whatever the description says. Where it answers that the piece asks for
more than both, or cannot tell, the piece does not join and starts nothing, and it is a
question about scope for the Lead Product Manager, which `yoyo status` names.

A piece judged outside, or cannot tell, before the text of what it came from was given,
whose question has no handling yet, is judged once more with that text. Judged inside,
it joins where fewer than twelve have, and its progress entry records that the judgment
answered its question. The report stays in front of the Lead Product Manager, marked
beside it as already answered, with the piece that joined, so she records that nothing
more is needed rather than asking you to add what you already put in. Judged outside again, the same question stands and
no second one is filed.

A question about scope is a report the harness files to the Lead Product Manager,
naming the epic, the piece and the text judged. Her handling of that report is her
answer, and nothing else counts: not a note, and not what the item says. Until her
handling is recorded, an edit to the piece is judged by nobody; after it, the first edit
seen is judged again. Where the epic cannot be delivered without the piece, or a person
asked for it in review, she handles the report as needing you, for the reason of lifting
a hold you placed. Her handling decides only that you are asked: the harness then writes
you one question for that piece, sent to you directly once, with the commands built from
the epic and the piece and her words beside them as her reason. Every such question offers
two answers. A piece that never joined is offered `yoyo epic add <epic> <piece>`, which
puts it in, or `yoyo epic remove <epic> <piece> --words "<why>"`, which keeps it out with
your words. A piece that joined and whose edited text was judged outside is offered
`yoyo epic add <epic> <piece>`, which keeps it as it now reads, because an item you added
is never compared again, or `yoyo epic remove <epic> <piece> --words "<why>"`, which lets
the epic be delivered without it. Until you answer, the piece starts nothing, nothing more is judged, `yoyo status`
shows the step as yours with the same commands, and the other members carry on. While a
piece waits on its text it does not count as work ready to start.

A piece that joined starts a developer only on a title, description and acceptance
criteria that a judgment found inside the epic. A change to its notes, priority or
labels changes nothing. When that text changes, no developer session starts on it, and a
run already under way waits before its next one with its work kept; the new text is
judged in the same way, and goes on once it is judged inside. A text judged inside once
is never judged again, so a piece put back to it goes on at once. A piece that joined
before this rule is judged once before its next developer session. An item you named or
added is never compared.

At most twelve pieces join one naming of an epic, by any of these acts together, and
nothing raises that. A piece you took out still counts and cannot join again; an item you
add yourself is not counted. No other item joins: not one created under the epic itself,
moved below it, made a prerequisite of a member, or created by another role, apart from
the finding below.

While epic mode is on, the Lead Product Manager may admit work from a report and name,
with `epic_finding` on the creation, the one open epic the finding may belong to. The
item is not put under the epic. A reviewer session that neither found it nor wrote it is
given the epic's description as you named it, each member's text as copied, the items you
took out with your words, the finding's text and the report it came from. Judged inside,
and while fewer than twelve have joined, it joins and may start. Judged outside, or cannot
tell, or with twelve already joined, or where it waits on open work outside the epic, it
does not join and starts nothing; the harness asks you once, sent to you directly and
shown under "Needs your decision", naming the finding, the report and why it did not
join, with both answers built from the identifiers: `yoyo epic add <epic> <finding>`,
listing any open work it waits on, puts it in, and
`yoyo epic remove <epic> <finding> --words "<why>"` keeps it out, records your words, and
takes the question off `yoyo status`, the dashboard and the Blocked list. Nothing waits on
your answer and the epic carries on, and the finding
is never judged again. An item that already existed never joins this way, and the field
is refused while epic mode is off or where the epic it names is not open. A finding that
joined is like any other piece that joined.

`yoyo status` shows under each open epic every item that joined without you, by which
act and from what, with the reviewer's reason and how many of the twelve are used, and
each finding it asked you about.

A watching scheduler makes the judgments beside its other work. The pause is read
before each, so none is sent while `yoyo pause` stands. Each is written down before it is sent. After a restart its record
is looked up first: one that was never sent is sent, one that answered is used, and one
whose result nothing shows is not sent again, and the development manager decides. One
the provider refused, or whose session failed, stalled or ran out of time, is tried
again after half an hour; after six sessions that ended without an answer the
development manager decides. Its cost is in the cost log
under its own `review-` identifier. Once a piece is recorded, a build older than this
refuses the file and starts nothing while epic mode is on.

### A change request on a member's pull request

Where a member's change waits on a pull request for a person to merge, a review that
requests changes, or a comment on a line of the change, is judged against the epic
before any repair answers it. The harness first writes the comment's forge identifier
into the epic's entry in `epic-progress.json`, and then reserves the judgment. A session
in the reviewer's role that wrote neither the change nor the comment is given the
epic's description as it read when you named it, the items you took out with your
words, the member, and the comment. Where it answers that the comment asks only for
what the description already asks, the existing repair answers it on the same pull
request, once. Where it answers that the comment asks for more, or cannot tell, no
repair starts, and it is one question about scope for the Lead Product Manager, a
report naming the comment, the member and the judgment. Its identifier is written into
the comment's entry before the report is filed. Because a person asked for it in
review, she may ask you whether to add it as a new item, with `yoyo epic add`.

The same comment read twice, or read again after a restart, is judged once: the
judgment written down with it is looked up rather than sent again, and one whose result
nothing shows is not sent again, and status names it as the development manager's to
decide. A judgment that cannot be made now, because the pause stands or the naming has
ended, leaves everything that was said on the pull request for the next check. An
ordinary comment still goes on the development manager's list unjudged, and a pull
request the harness merges itself, such as a merge queue candidate's, is not read for
feedback at all, as without epic mode.

This holds while the epic shows Delivered, handed over, too. While the repair runs the
epic is Working, and status names the repair. Once the repaired change is approved, the
check of the whole epic is made again on the new approved heads before the epic is
shown as delivered again, and that check is not a round of correction.

### A comment on a member's merged pull request

Every other reader of pull request feedback stops once a pull request is no longer
open. While you have an epic named and not ended, the forge check also reads each
member's merged pull request: the one whose merge, with its merge commit, the harness
recorded for that member. It reads them on the same schedule as the pull requests
waiting for a person's merge, with the same rule for whose words count, so the
factory's own comments are left out, and approvals are not feedback. Only what was
said after the merge is read, by the merge time the forge reports on the pull request
itself, so a comment made after the forge merged it and before the harness recorded
the merge is read too. A pull request closed unmerged is not read,
because the item already went back to the Lead Product Manager, and a member done with
no pull request has nothing to read. With no epic named, or once you end the naming, no
merged pull request is read.

While the epic is not delivered, each such comment is written into the epic's entry in
`epic-progress.json` by its forge identifier, together with the one correcting piece it
owes, in the same write and before anything else is done with it. The same comment
read twice, or again after a restart, owes that one piece. Status names it as the
development manager's step: she writes the piece with a `create` whose `parent` is the
epic and whose `epic_comment` names the comment as status shows it. The harness refuses
that creation, saying why, where no correction is owed for the comment or a piece was
already written for it. It writes the piece's identifier into the comment's entry
first and then a note of fixed form on the piece, and the piece joins the epic only
once a reviewer session that did not write it, given the epic's description, the member
and the comment, judges it inside. Judged outside, or where the session cannot tell, it
is a question about scope for the Lead Product Manager.

A comment read once the epic is delivered, integrated or handed over, becomes one
parked work item that starts nothing, for the Lead Product Manager. The comment is
written into the epic's entry first, and the item's identifier after the harness files
it; the item's notes carry a line naming the epic and the comment, by which the harness
finds it again if it stopped in between. So the same comment read twice, or again after
a restart, makes one item. Status shows it beside the epic, with the command that adds
it, and every turn of the Lead Product Manager's conversation, including one your own
message starts, opens with it, until it is added or closed. Filing it starts no role's
pass. She decides what it needs: where it should be done she asks you whether to add it,
and `yoyo epic add <epic> <item>` puts it in and opens the epic again, after which she
unparks it; where it needs nothing she closes it.

An epic whose standing status cannot work out is skipped for that reading: what was said
on its members' merged pull requests is neither acted on nor recorded, and is read again
by the next check.

## Holding landing on one branch

Your own script may need the harness to land nothing on a branch for a while: a
release being cut from it, or a migration that must not see new commits.
`yoyo landing hold` says so for one target branch:

```bash
./bin/yoyo landing hold staging --for 2h --reason "cutting release 1.2"
./bin/yoyo landing release staging   # ends it sooner
```

`--for` and `--reason` are both required, and the duration may not be more than
four hours. The hold ends on its own at the time it names, so a script that
stops before it releases cannot leave landing stopped for good. While it stands,
checks and reviews carry on, and a change that is ready to land on that branch
waits with its evidence kept, then lands once the hold ends. Releasing a branch
that is not held is not an error.

`yoyo status` names each hold under its four lines: the branch, the reason, when
it was set, and when it ends. This is not [`yoyo pause`](#pausing-everything-and-resuming-it),
which stops everything the harness spends on a provider, and it is not the
intake hold, which stops the harness choosing new work. It holds landing on one
branch, and only on the machine it was placed on. Like `yoyo pause`, it is
refused from a process the harness launched for a role.

## Which epics the factory works on

The operator can name epics, and the factory then works only on the items
recorded for each and the pieces that [joined it](#what-joins-a-named-epic): that is
epic mode. A product that has never named an epic is
shown nothing about them.

While epic mode is on, these starts ask about the named epics, beside every
other check, and are refused for an item outside them: the scheduler's pull, the
test run that checks whether a hold on new work can lift, a fresh run or a
repair the development manager decided, a repair from feedback on a pull
request, a run you name, the run that resolves a conflict in the team's branch
(asked about the item the development manager named), the run that brings in
a pinned outside file (asked about the item its record is for), the attempt to
repair a change the merge queue handed back because its target moved, the three
ways an ended run is put back to work, below, finishing an interrupted merge,
continuing a silent run or one whose checks ran out of time, and a new run that
publishes a document. A run already begun is asked too, below. A refused item is
free to start, subject to every other check, once it is added to
an open epic, [joins one](#what-joins-a-named-epic), or epic mode is turned off.

A refusal of one of the three ways an ended run is put back to work, or a
decision that could not be made, leaves everything as it stands, and the next
check asks again:

- **Bringing a change queued to merge on GitHub up to date.** The merge is not
  withdrawn, nothing is written on the item, and the run's record gains only the
  reading of GitHub's checks every check makes. It is not handed to the
  development manager as a stopped run, however long the merge has waited. A
  merge still queued lands by itself if its checks come to pass. A change whose
  merge GitHub dropped, or whose wait on its target's red check has ended, waits
  the same way. `yoyo reconcile` says which and why.
- **Bringing a change that waits for a person's merge up to date.** The run goes
  on waiting, nothing is withdrawn and nothing is noted on the item. A merge or a
  closing by the person is still settled.
- **Taking up the checks of a run that stopped because GitHub refused the
  harness's login.** The run stays stopped with its branch and checkout, its
  entry on the development manager's list stays open, the item is neither noted
  nor claimed, and no attempt is spent. The next stopped run is still looked at.

While an update of either of the first two is due and the named epics refuse
it, the list of unpublished pull requests the development manager is shown leaves
that change out, however old it is, and one listed earlier drops off; `yoyo status`
still shows the refused start. A merge GitHub dropped whose head is behind its
target is left out the same way. What shows the update is due is the refused start
itself: the check that was refused records it naming the run, and the list leaves
a change out only where that record can be read, names this run under the update
that fits the change, was refused within the last hour, and the named epics still
refuse the update. A later check that finds no update due takes the record away —
a head level with its target, checks passing, still running, run again or failing
on the change itself, a wait on the target's red check, a merge in progress on
GitHub, a pull request no longer open, or a run that cannot be brought up to date
— and so does one that cannot tell, because GitHub's checks, or how far behind the
head is, could not be read. Such a change is stuck for another reason and is
listed as usual. A check that hosts no runs still records a refused update of a
queued merge, and takes a record away where it finds no update due; one of a
person's merge stops there before it asks and leaves the record as it is. The hour
bounds how long a record a check could not take away hides a change, so after the
harness has been stopped for longer than that a change may be listed until its
next check.

A change is also listed as usual where the record of the named epics could not be
read, its pull request is closed, its merge failed for another cause, or the
harness could not bring it up to date whatever the epics named. So is one
returned to her because a decision of hers could not be carried out. Once its
item is added or joins, or epic mode is turned off, a change still unpublished
past `triage.stuck_merge_age` is listed again.

A document may be published where the work items it answers include a member of
an open epic, or the open epic itself. It answers each item its owner listed and
the one its latest revision names. A refused document stays confirmed and waiting
with nothing counted against it, and the harness starts it once it is allowed; a
document run already recorded carries on to its end.

A fresh run or repair the development manager decided for an item outside them
is written onto the item's triage record as waiting, with the command that adds
the item, rather than as refused or as a decision nothing attempted. It is not
critical on her list, is not counted under "decisions not carried out", and is
said on the not-startable line as waiting on the epics you named. Nothing is
spent and nobody decides it again: the first pass after the item is added or joins, or
after epic mode is turned off, carries it out. A decision that waits because the
record of the named epics could not be read is recorded the same way, saying so.

Bringing the target branch up to date with the team's branch
(`execution.upstream_branch`) asks at the forge check that finds an update due,
before anything is set aside, recorded, built, checked or reviewed. With epic mode
on it starts while any epic you named is open, and is refused when none is, or when
the record of them could not be read. A refusal leaves the update due, and a merge
or a waiting conflict run an earlier check left as they were; it records no attempt
and tells nobody. Each later check works out from the branches whether an update is
due and asks again. Following a pull request already opened, landing a merge already
checked and approved whose commit is still kept, and saying why a conflict or a
refused merge waits go on without asking. A review a restart ended asks before it
begins again, and so do the checks of a merge a conflict run made and the rebuilding
of an approved merge whose commit is gone.

The [judgment of whether a piece joins](#what-joins-a-named-epic) asks before it is
sent, and starts only for a naming of an epic that has not ended and whose progress
can be read. Nothing is kept of a refusal, because the piece itself is listed as not
judged. The [judgment of a change request](#a-change-request-on-a-members-pull-request)
asks the same way, and a refusal of it keeps nothing either: the change request starts
no repair, and is read again by the next check of its pull request.

A review you ask for with `yoyo review` is your own command. It always starts,
does not ask, and nothing is kept as refused for it.

A role's pass asks too, when it has come due and before anything is claimed for
it: its recurring pass, and one started by an event, a label, a request, a
critical report, an automatic hold or a refused tracker block. With epic mode on,
no pass starts by the clock and no program manager's pass starts at all. A pass of
the Lead Product Manager, the development manager or the architect starts only
while a named epic is open, and then only because something waits on that role:
a step `yoyo status` names as owed by it in an open epic, a report waiting on it
that names an item of an open epic (one waiting on a program manager that does
goes to the Lead Product Manager), a critical report waiting on it, an
architect's design or ruling that landed naming build pieces, for the Lead Product
Manager, or feedback left after an epic was delivered, for the Lead Product
Manager, while another epic is still being worked. What waits on you or on something outside starts nobody,
so a day in which every epic waits on you costs no pass. Such things are gathered
for ten minutes, so several at once cost one pass, and the pass is told what they
are. One that a pass leaves as it was comes back an hour later; after two such
passes it goes to the Lead Product Manager, and after two of hers it is shown on
`yoyo status` as a problem and nothing more starts for it. A pass that published
or recorded at least one document moved its work forward instead, whether it used
all its turns or finished with some left: the next pass for that work starts
about ten minutes after it ends, and it is not one of the two, so work done a
document at a time, such as a header on every design or a part description each
pass, keeps going until it is finished. Work that moved up can
be sent back to the role it moved up from: by the Lead Product Manager from her
pass, with the `send-back` action naming the item, or by you with
`yoyo epic send-back <item> --reason <why>`, which status names beside each such
problem. The role is woken for it about ten minutes after the harness next looks
at the epics, is told who sent it back and why, and its count of passes starts
again, so it moves up only after two more passes of its own leave it as it was.
Sending back is refused, with nothing changed, where the work never moved up,
where nothing of an open epic about the item waits on anyone, or where no enabled
recurring task wakes that role, because work sent there would wait on nobody.
Parking or releasing the item changes none of this: the count is kept on the
epic's work in `epic-wakes.json`, not on the item. Some of the steps
status names come from records of their own rather than from the members' runs:
a member with neither a description nor acceptance criteria wakes the Lead
Product Manager; a follow-up about a member that has fallen due wakes the role
that owns it; an undecided change proposed to a document of the architect's that
a member needs, because it is labelled needs-design or names the document's file,
and a document the architect wrote answering a member that a run handed back,
wake the architect. A member whose change was too large to review is a stopped
member, decided as any other. The architect's pass over the items labelled
needs-design, the one a new label starts and the daily one, does not start while
epic mode is on: a member of an open epic held for design wakes her as a step of
that epic, and the label on an item outside every epic waits until epic mode is
turned off. A paid call made for an epic whose result cannot be
known is reported to the development manager; once she handles the report the
harness makes the call once more, and if that result cannot be known either it is
reported to the Lead Product Manager and nothing more is sent until she handles
it. A pass started this way runs in a provider session of its own, as every
recurring pass does, and is given less than one: the role's instructions and
memory, the account of its previous pass, the product intent whole, and a
message naming the events, the description of each epic they are for as it was
copied when you named it, the members they concern, and the reports that are the
events in full. It is not given the rest of the queue, the triage docket, the
list of shipped documentation, the pile of reports, the proposals waiting on the
role or its recurring task's own instructions; it reads any of them by name when
it needs one. No turn is sent only to keep the provider's cache. What each such
pass cost is part of the cost of the epics it was for, shared equally where it
was for more than one, and the record of those passes (`epic-wakes.json` in the
product's state directory) keeps for each the events it was sent, how many turns
it took and how large what its sessions started from was, so the saving can be
measured. Turning epic mode off brings the passes by the clock and the
architect's needs-design passes back. A pass
already begun takes all its turns. The review of unmet goals and the reading of outside
messages do not start at all. The quick check of the documents a landing
touched, and the scheduled document pass, start only for a document inside an
open epic, one that answers an open epic or a member of one or covers code such
a member touches; every other document stays listed as behind the code
([the quick check after each landing](artifacts.md#the-quick-check-after-each-landing)).
`yoyo document check` is your own command and always runs. A refused pass changes nothing else: its schedule,
events, requests, labels and reports wait as they were, it is not recorded as
missed, and the pass after it in the order starts. An automatic hold is placed
whatever the answer; the development manager's refused pass over it is tried again
at each poll while the hold stands, and is lost if the session restarts first. Your
own conversation with a role always starts.

Putting a stopped run to the development manager is a pass of hers started by an
event, and asks before anything is claimed or sent. While it may not start, the
run, its attempts and its kept change stay as they are, and nothing is recorded as
failed. `yoyo work` says the delivery is still due and why. Each stopped run is
counted once, after a restart too, and the delivery is made at the first pull that
may make it. A change in the merge queue and everything else that needs no
judgment of hers goes on meanwhile. A turn already started finishes and its reply
is recorded; one a restart ended asks again first.

A run already begun when epic mode is turned on finishes the step it is in. If its
item is outside every open epic, it then waits before its next call to a provider,
and its record says it waits for its epic. It gives back its developer slot and
keeps its claim, branch and checkout. Picking up a run that was already waiting,
or that a restart interrupted, asks first, so such a run waits the same way, and
so does one put back to be brought up to date with its target branch. A watching
`yoyo work` session, or whatever was carrying the run, goes on with the same run
once its item is added or joins, or epic mode is turned off, when a developer slot is free.

- A run that resolves a conflict with the team's branch waits the same way. The
  update asks about it at each check, and no further round is spent. If either
  branch moves meanwhile, its merge could not land: the run is ended, and the
  development manager's decision starts a fresh one once the item may start.
- A run that brings in a pinned outside file and has started carries on to its
  end. It holds no developer slot.
- A change in the merge queue carries on to landing, its review included, and so
  does an approved change a run is already landing.
- The attempt to bring a change the merge queue handed back up to date with its
  target asks before its run is put back. A run put back before epic mode was
  turned on is one already begun: it waits, with its slot given back and its
  attempt kept, before its developer is called.

Each start that asks and is refused is recorded, and so is one refused because
the named epics could not be read. There is one entry for each item and way of
starting it, in `not-started.json` in the product's state directory: the reason,
when it was first refused, and when it was last refused, which is brought up to
date at most every ten minutes while the reason stays the same. Recording one
spends nothing, and it is not a report. An entry is taken away when the item
starts, when it may start because you added it or it joined, when epic mode is turned off,
and, after the item closes, by the next [`yoyo reconcile`](#recovering-interrupted-runs).
A refused document has one entry of its own, whatever it answers, which a newer
revision updates. It is taken away when a run of the document starts or may
start, when the document is withdrawn, handed back or otherwise settled, and when
epic mode is turned off, and not because an item it answers closes.
A refused update of a target branch has one entry for that branch, however often it
is tried. It is taken away when the update is allowed and begins, or when none is
due.
A refused pass has one entry for each role, program manager and way of starting
it, with how many times it came due and was refused. Every entry of a role is
taken away when a pass of that role may start. Nothing is kept of the review of
unmet goals, of the reading of outside messages, or of the quick check after a
landing.
A refusal that could not be recorded is still a refusal: it says so in its
reason, and the failure is printed on standard error.

A document kept waiting this way is told about once. The first time the
harness finds one, it wakes the role that wrote it, or the Lead Product Manager
for a program manager's document, with the open epics and up to twenty of their
members, and records that pass on the document's entry in `not-started.json`,
so a restart never wakes it again. If that pass ends with the document still
waiting, you are asked one question, said to you directly once and handled by
the Lead Product Manager: its title, who wrote it and when, that it serves none
of the open epics, and whether to let it land now or keep it until epic mode
ends, with the two commands that answer it. The question is kept on the same
entry, so it is never asked twice, and no answer keeps the document waiting. A
newer revision of the document starts afresh.

You, or your assistant for you, answer with one command naming the document:

- `yoyo epic land <document>` lets it land now. Epic mode's hold is lifted for
  that one confirmed revision alone: the next time the harness looks at the
  documents waiting, its publishing run starts with the confirmed text exactly
  as written, with no new revision and no new confirmation. Epic mode stays on
  for everything else, the other documents kept waiting included, and a newer
  revision of the same document is held again.
- `yoyo epic keep <document>` keeps it until epic mode ends. Status and the
  Design Documents page then say it is kept by your answer, and name nobody to
  act; you are asked nothing more about it, and its writer is not woken about
  it. Its writer may still tie it to a member or withdraw it.

Each takes `--words` and is a person's act, refused to a process the harness
launched for a role. The answer is kept in a record of its own beside the record
of named epics, `epic-scope-document-answers.jsonl` in the product's state
directory, one line for each entry: the answer, with who gave it, from where and
when; for a document let land, a later line naming its publishing run and when
it started, written when the run's start is reserved and before the run is
handed the document; and a line saying when the conversation that wrote the
document was told your answer. The record is only ever added to: every earlier
line stays exactly as it was. A restart reads it, so it neither asks again nor
acts twice, and a start already recorded stays the one recorded. `yoyo epic
list` shows every answer, its run's start and when its writer was told. The
record of named epics itself, `epic-scope.json`, is left exactly as it was, so a
part of the product still on an older build reads it as before. Each confirmed
revision takes one answer, and a second is refused, naming the first.

The conversation that wrote the document is told which answer you gave the next
time the harness looks at the named epics, once; one mid-turn then is told at
the next look.

For a product that has named one, `yoyo status` says the mode under its four
lines, and `yoyo status --json` carries the same under `standing.epics`. With
epic mode on it also says:

- how many ways of starting work do not ask yet, where there are any;
- each open epic, with how many of its recorded items are done, running, ready
  and waiting, and [where it stands](#where-a-named-epic-stands);
- each epic you ended and have not named again, with whether it was delivered first;
- how many unfinished items outside the open epics were admitted from a report filed
  during one of them. Each such report names the epic, and the items start nothing;
- how many ready items are outside every open epic, with when the first of them
  was refused a start where one was, and how many role passes were not started,
  since when;
- the documents kept waiting for the epics: each confirmed document whose
  publishing was refused because it serves none of the open epics, at most ten
  by name, each with its title, the role that wrote it, the day it was
  confirmed, and who has to act next, with how many more past ten. Who has to
  act next is the role that wrote it until that role's pass after the wake
  below has ended, and you after that, with the two commands that answer;
  once you have answered to keep it, it reads kept until epic mode ends, by
  your answer, and names nobody. The JSON carries them all under
  `held_documents`;
- whether the review of unmet goals and the reading of outside messages may
  start, and why not;
- each problem: an epic whose progress cannot be read, with the files; one whose
  runs are older than anything kept of its progress, which says the progress is
  missing (runs made while epic mode was off are not kept, so they count too); a call whose result cannot be known, which the development manager
  decides; an item in two open epics, naming both; a run stopped before its next
  step because its item is outside, an item that waits for one outside, and each
  item refused a start, with each way it was refused, why, and when first and
  last. The last two give the `yoyo epic add` command that adds the item, where an
  epic is open to add it to. Where several are and the item is below none of them,
  the command for each is given.
  Each refused document is there once too, with the items it answers and the
  commands that would add one of them, and each target branch whose update from
  the team's branch was refused, while no epic is open.
  The first ten problems are printed, with how many more there are, and the JSON
  carries all of them.

### Where a named epic stands

The state is worked out from the records each time, and the first of these that fits
is the one shown:

- **Cancelled:** you ended it before it was delivered.
- **Delivered, integrated:** every member's change is on the target branch and the
  check of the whole epic passed.
- **Delivered, handed over:** the same, with each change approved and at least one
  pull request still open for a person to merge.
- **Working:** a member is running or ready, the check of the whole epic is owed, or
  a role owes a step. Each step is named with the role that owes it. A piece that has
  not been judged, or is a question about scope, is one, until it joins, you add it or
  it is closed.
- **Out of budget:** nothing is under way and the epic's budget refuses the next
  start. A member that is ready only because the budget refuses it does not count as
  ready for Working.
- **Waiting on the operator:** everything left waits on you.
- **Blocked outside the factory:** what is left waits on something else, such as the
  provider, the forge, another person or an item outside the epic. Anything that also
  waits on you is named with it.

When every member of an epic is done, status shows it Working with the check of the
whole epic owed, and the harness's scheduler then makes that check, even past the
epic's budget; while it is being made, status says it is under way. The check is made
by a new session of the reviewer agent that may change nothing, and an answer from any
session that wrote or reviewed a member, or judged a piece that joined, is refused. It
is given the epic's description as it read when you named it, the items you took out
with your words, each member's landed change and review, the target branch at one
commit, or each approved head where changes wait for a person to merge them, and the
results of the project's checks there. Those results come from a merge queue candidate
that landed as that commit, where it was checked with the same checks and every one
passed, or from the scheduled check of the target branch on it, where that ran the
same checks to an end. Otherwise the
harness runs the checks itself, in a checkout of their own under the product's state
directory, with the same limits as any other check; a check the machine ended is run
once more, and a failing check is given to the session as it is and starts no repair.
That run is written down in `epic-progress.json` before it starts, and a harness
stopped partway runs it once more. When a check
is made, its entry in `epic-progress.json` keeps the commit it read and, for each
thing the epic's description asks, one answer: met, with where it looked; taken out
by you, naming the item you took out; not met, with what is missing; or cannot be
told, with why. An answer of taken out may give the item's identifier alone or begin
with it, such as `yoyodyne-x1, its title`, and the identifier alone is kept; one that
names no item you took out is refused. A refused answer, including one from a session
that did some of the epic's work, keeps nothing of the answer but why it was refused:
status names it as the development manager's step with that reason, the harness files
her a report about it, and the check is not made again until she handles the report,
when it is made once more under the same identifier. A second refusal goes to the Lead
Product Manager the same way. Only where every answer is met or taken out is the epic's delivery written, with when
and on what evidence, and status then names each item you took out beside the
delivered epic, with your words. The call is written down before it is made, so a
harness stopped partway looks it up before making it again.

An answer of not met writes, beside that check, that one correction is owed for it and
what is missing, and status says the development manager owes the piece. She writes
it with a `create` whose parent is the epic and whose `epic_check` names the check;
the harness refuses that where no correction is owed for the check or one has already
been written, writes the new item into the owed correction, and then adds a note to
the item naming the epic, the check and the commit it read. Only that link in
`epic-progress.json` makes a piece a correction: a note in the same words that no
owed correction names makes nothing join. The piece then joins only once a reviewer
session that did not write it judges it inside the epic's description, and the check
is owed again once it lands. Two rounds of correction start this way. A third answer
of not met owes no correction: it waits on the Lead Product Manager, who decides on
one more round or asks you about scope. An answer of cannot be told waits on you
where the description reserves the step for a person, and status and `yoyo epic list`
name each such step and what the check said of it. For anything else it could not
tell, the harness files the
Lead Product Manager one report for that check, naming the epic, the check, its commit
and what could not be told, leaving out the steps reserved for a person. A check that
owes both shows both: your step stays named beside her question and the correction
that follows it, and neither hides the other. The harness writes the report's identifier beside the check before
filing it. Her recorded handling of that report is her answer, and nothing else counts.
Until it is recorded, or while the handlings cannot be read, nothing is owed and status
names the step as hers. A handling that records that only you can act, for a reason on
your closed list, makes the epic wait on you for that step, and no correction is owed.
Any other handling owes one correction, naming the evidence as her handling's reason
states it and when the handling was recorded, and the development manager's piece
giving it joins the same way. A member that was closed with nothing landed, or whose pull
request a person closed unmerged, waits on the Lead Product Manager until it is
admitted again, replaced by a piece that is done, or taken out with `yoyo epic remove`.
A member whose run ended complete with no change, and whose summary the reviewer
approved, counts as done. A closed member counts as landed when a commit the harness
recorded for any of its runs, the head the reviewer approved or the merge commit of its
pull request, is on its target branch in this repository, however it got there: through
the merge queue, merged on the forge outside it, or fast-forwarded by hand. That holds
for an earlier run of the item as much as its last, and for a run whose landing was
claimed as evidence, and status names the commit and the run, as `<member> is done:
commit <commit>, recorded for its run <run>, is on main`. Work that reached the target
only by a squash, rebase or cherry-pick the harness recorded no commit for cannot be
seen this way, and the member stays with the Lead Product Manager; the words an item
was closed with never count. For a pull request
somebody merged on the forge outside the harness, the commit the forge names as its merge
counts too, which is what a squash or rebase merge leaves on the target: the sweep that
asks the forge about pull requests records it, and asks once more about a merge it
recorded before it kept that commit. One whose pull request the forge reports merged,
where the target branch does not hold the commit it names, waits on the harness to
confirm that merge. A closed member whose work is a design or a ruling has a document
as its change, and counts as landed when a document that answers it has landed: one its
owner named in "answers" when writing it, tied to it since, or whose revision reason
names it by its first word. The run that published the document counts where a commit
it recorded is on its target branch, by the same test as a member's own run, or, in a
companion intent repository, where it recorded its landing. A document that landed
with no run of its own, because the harness found it already on the target branch or
you recorded it with `/landed`, counts through its conversation's record of that
landing. Status names the document and the commit, as `<member> is done: its document
<document> landed on main as commit <commit>, published by run <run>`. A document that
only covers the member's code, or answers only the epic, does not count, and nothing is
read from its text. A closed member whose only document is written and not landed yet
stays with the Lead Product Manager, and status names that document beside it. A
closed member that holds child items in the tracker
counts as done when every child is done in the same ways, at any depth, and status names
each child that is not. The children do not become members, start nothing, and do not
count toward the twelve; the check of the whole epic is given each child's change with
its member's. For an epic you ended, a commit on the target counts only for a member the
tracker had closed by then, because the commit does not say when it got there. An item with an unanswered question that names it keeps its
epic from being shown as delivered. A member added after delivery, a piece that joined,
or a pull request closed unmerged opens the epic again, and status says when it had
been delivered. A state that cannot be worked out is said with why.

A piece that joined before a pull request was closed does not stand for that request's
member. An epic you ended counts as delivered where its recorded delivery and passed
check still counted then, every member was done, no directive or question to you
that names one was open, and no question between roles that names one was waiting
for its answer; one already answered held nothing, closed or not. When you were asked and answered is
read from the conversations' event logs, and a question whose time cannot be found is
left out. An ended epic keeps the state it had when you ended it: a merge, a question or
a run recorded later does not change it.

A record of the named epics that cannot be read is said there with the reason and
the starts refused. It is never taken for no record.

## Where a finding that needs your hand goes

Some of what the roles find can be acted on only by a person: a hook that has to
go into `.claude/settings.json`, a credential to renew, a setting in a workspace,
a change to a file the harness may not write. Until 2026-09-19 such a finding
went where every other report went — into [the collected pile](guides/reporting/what-agents-report.md#what-agents-report-and-where-it-reaches-you),
worked through on the Lead Product Manager's cadence, and from there onto a checklist
in her conversation that you saw when you asked. Six developer reports of that
class sat in the pile from 2026-08-17 until the sweep of 2026-09-14 reached
them, and the finding it produced reached you a month after the first of them
was filed, because you asked why.

**A finding that needs your hand is a class the harness reads, and it goes to
three places the moment it is recorded.** Three things make one. Who owns each
is the ownership registry's answer (`internal/ownership`), which names you only
for a reason on your closed list — `fundamental-intent`, `credential`,
`repository-setting`, `protected-file`, `human-gate`, `own-hold`, or
`diverged-history` — and `yoyo status` prints that reason beside each entry that
is yours. A finding recorded with no such reason is not yours: the registry
gives it back to the role that raised it, the role that handled the report for
a handling and the development manager for an escalation.

**A reason is not enough on its own: the step it asks of you is checked too.**
When the Lead Product Manager records a handling naming you, or the architect or
the development manager records one of a report addressed to it, or the
development manager records an escalation to you, the harness refuses it with the reason, and
records nothing, where:

- it is given as `protected-file` and names no file, names a file or folder the
  repository does not have, or names one a developer run may change (only
  Claude Code's two settings files and the role definitions under
  `.yoyodyne/roles` count as beyond every grant);
- it is given as `own-hold` and no hold or pause you placed yourself stands — your
  pause, your hold on new work, and epic mode while it is on, which is what a
  request to add work to an epic you named is recorded under; a hold the
  harness's own brake placed is not yours, and a hold, or epic mode, that cannot
  be read counts as standing, with the request saying it could not be read;
- it asks you, under any reason, to restart part of the product, which the
  product does itself under the rule that Slack, the dashboard, the scheduler,
  and maintenance are started, stopped, restarted, and moved onto a new build by
  the product and not by a person.

One already on your list is checked again while it waits: the hold and the
restart on every reading, and the files once it has waited three days. One that
fails leaves your list and goes back to the role that recorded it, with the
reason — a handling to the role that handled the report, listed under it on
`yoyo status` as `report to handle again` and in its own turns as its own to
finish, and an escalation to the development manager, as described for
escalations below. `yoyo status`, the dashboard, and the reconcile sweep apply
every check; the channel reads no repository, so it applies only the hold and
the restart checks, and a request whose files fail is dropped from it when the
next `yoyo reconcile` or status reading records that.

- **A role handling a report as yours.** The Lead Product Manager may handle any
  report; the architect and the development manager may handle only a report
  addressed to that role by name. The `handle` action takes
  `"needs": "operator"` for a report whose answer is yours for a reason on your
  closed list, named in `"operator_reason"` or by a `person_only` remedy, with
  the reason saying what you have to do. A handling that names you without one
  is refused and records nothing. Under `credential` it also says which secret
  or account only you hold, in `"credential"`; a check that needs only read
  access to an outside system is recorded as a missing capability for a role
  instead, a defect for the Lead Product Manager to admit, and never reaches
  you. Only she records one: the architect or the development manager files a
  report addressed to her about it instead, so that it reaches her. One recorded before that was refused may
  still name you with no reason: it was never yours, so it is not said to you
  in the channel, and `yoyo status` and the dashboard list it under the role
  that handled it, labelled `report to handle again`, as open for that role to
  finish; that role's turns list it as its own until a later handling records
  what became of the report. That handling does not close the
  report; it records the finding, and a later handling of the same report
  without `needs` is what records the change made. No role is handed the report again as
  unhandled, so the Lead Product Manager's turns list every finding handed to
  you, with its identifier, until it is recorded done, and the architect's and
  the development manager's turns list the ones that role recorded itself. Tell
  her, or the role that recorded it, when you have made the change.
- **A run stopping on a condition only a person can clear.** The harness does
  not judge a stoppage itself; the development manager does, on
  [her docket](guides/conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work), and her
  `escalate` decision to you is the one typed record that says a stopped run
  needs a person rather than a repair, a re-run, a wait, or a role above her. It
  names you only for a reason on your closed list, and is refused otherwise; an
  escalation to the Lead Product Manager or the architect is theirs and never
  reaches this line. A publication nothing
  asked the forge to merge is not one of these: it is hers to decide, by a
  re-arm the harness carries out or a re-run
  ([below](#recovering-interrupted-runs)). That decision is the finding, standing while it is
  the decision on the item's latest stopped run and nothing has settled what it
  handed you. A later decision on the run or a later run ends it. So does the
  item being **parked**, **retired**, or **closed** by a role, or the escalated
  run's **branch and worktree both being gone**, since then there is nothing
  left for a person to decide. So does an escalation that gives no reason from
  your closed list, which every one recorded before the list was enforced does:
  it was never yours, and it goes back to the development manager, whose
  decision about the stopped run it is. So does an escalation whose step fails
  its check while it waits ([above](#where-a-finding-that-needs-your-hand-goes)):
  it goes back to her the same way, and what ended it says which check failed.
  `yoyo status` and the dashboard drop it as
  soon as they read that. The branch and worktree are looked for in the
  repository, never read off the run's removal flags. The next
  [`yoyo reconcile`](#recovering-interrupted-runs) writes what ended it
  on the item once — `The development manager's escalation of run … to the
  operator has ended: <item> was parked, so nothing about it waits on the
  operator: <the parking reason>` — and on the run's record as
  `escalation_ended`. The channel reads that record, and the sweep says
  what it ended under `escalations_ended` in `--json`. The development
  manager's docket already counts her escalation as settled and lists no
  escalated stoppage, so nothing about the ending returns one to her — except
  the one that went back to her for giving no closed-list reason, or for a step
  that failed its check: the sweep
  puts that stoppage back on her docket as one nobody has decided about, and
  the note on the item says it is her decision now. Her held work on `yoyo
  status` counts it under her. Until
  yoyodyne-ifd.428.54, parking the item and losing the change ended nothing:
  on 2026-09-28 the escalation of run-95b34031 still named you over
  yoyodyne-ifd.78 two days after the Lead Product Manager parked it, with
  that run's branch and worktree long gone. (Her escalation already carries
  a warning-or-above report into the pile; that report is what she may
  handle as yours, and the finding is the decision rather than the report,
  so it is named once.)
- **An owning role's batch of recommendations on the changes you decide.** A
  [recurring pass](configuration.md#working-the-amendment-queue-on-a-cadence)
  of the architect, or of the Lead Product Manager, decides the undecided
  proposals against its own documents with its `amendment` action, and you are
  told each decision afterwards. A change to the brief or the goals that does not say it is consistent with their intent is yours, and
  on one of those the pass recommends instead — approve, decline, or merge with
  another, with the reason — for you to decide with `yoyo amendment`. A
  recommendation on a proposal its owner decides is in no batch. Each pass that
  argued something of yours still undecided is one finding, keyed by the pass, whose
  message is the pass's decision list — each proposal with what its owner
  recommends, then the reasons. A proposal you decide drops out of it, and the
  finding ends when the last one in it is decided.

A finding of the first two shapes can also be a role's own decision that only
your keyboard can carry out, which is not yours to decide: a report handling
recorded with `"hand"` in place of `"needs"` — a configuration value the role
that handled the report decided, and only a person can write into
`.yoyodyne/config.yaml`. (The development manager's escalation recorded with
`"hand": "cap-crossing"`, for a raise past her own five, is no longer one: the
Lead Product Manager grants that raise herself with the `grant` action, and an
escalation recorded that way before is listed under her as the one deciding,
with nothing for you to type.) It is
sent to you the same way and stands until the same records end it, but it
stays the deciding role's: `yoyo status` lists it under **A role's decision
that needs your hand**, with what to type and the work item that ends the
need, counted as the harness's missing capability rather than in your count
([the four lines](#where-the-harness-stands-the-four-lines)). An escalation
recorded with a hand is not sent back to the development manager for giving
no reason, since it names a capability the harness lacks rather than one of
yours.

The failure-storm brake's hold is not one of them, escalated or not. The hold
names the runs it counted — each with its item and what stopped it. The trip is
sent to you directly once, tagged, the moment it is recorded, naming those runs
and `yoyo release`. While the development manager and the harness are working
it, it is theirs to move and the message says so; once she escalates it, or the
harness does at the bound on its loop, it is the Lead Product Manager's to
decide, never yours, and you are told so directly once more — once for the hold,
whichever of the two escalated it and however many times — and may release it.
Its one line on `yoyo status` names her as the one to move.
[The configuration guide](configuration.md#watching-instead-of-draining) says
what the brake counts, what it does not, and how it is worked.

A report is not one of these, whatever its severity. A critical report nobody
has handled is the role's it was addressed to, or the Lead Product Manager's
where it names none: it is listed under that role, reaches the channel saying
whose it is, and becomes yours only if a handling — the Lead Product
Manager's, or the architect's or the development manager's of a report addressed
to it — records that a person must act, for a reason on your closed list. See [whom a report is for](guides/reporting/what-agents-report.md#whom-a-report-is-for).

Two stops a run makes on its own are named to you elsewhere and are not
findings of this class: a run the provider refused and the harness would not
wait for is listed among the runs blocked on provider capacity
(`standing.capacity_blocked`) with its remedy, and on the attention line as a
stopped item waiting on the development manager — the line's capacity entry
is the provider holding every role at once, which one stopped run is not — and a
promotion the forge has not published is on the line as awaiting the forge, each
with whose move it is.

Where each goes:

1. **One Slack direct message, tagged to you by member id, the moment it is
   recorded** — saying what is needed, who found it, and where it is recorded,
   so you can go and read the whole of it. It is said once and never again
   while it stands: a second pass sends nothing more, and a message repeated
   about something you have been told is the nagging that gets a channel muted.
   The brake's message names the runs it counted; the release of any intake
   hold is said once, naming who lifted it. See
   [reporting](reporting.md#a-finding-that-needs-your-hand).
2. **A named line under `Needs a human` on `yoyo status`**, printed wherever it
   falls among the operator's entries and never folded into `and N things not
   named here`:
   `report-… needs your hand: <what> (found by …; recorded in …)`,
   `yoyodyne-ifd.272 (<its title>) needs your hand: <the development manager's reason> (found
   by the development manager, escalating the stopped run to the operator;
   recorded in …)`, `the architect's batch of 3 proposed changes needs your
   hand: decide amendment-… approve; …`, and for the brake `intake is held, since <trip time>: …;
   tripped by run … of …: …`. It stays until the finding ends — the change
   recorded made, the report handled, the run decided again or its escalation
   ended, the batch's
   last proposal decided, the hold lifted.
   `--json` carries each finding as an entry of kind `operator-action`, with the
   finding whole under `operator_action`.
3. **The durable records that made it** — the report and its handling in the
   pile, read with `yoyo reports`; the triage decision on the item's record and
   the blocker on the item; the pass's account in `yoyo sweeps` and the
   amendment log `yoyo amendment` decides into; the hold in `intake-hold.json`
   under the product,
   which the status line is read from. A finding is derived from those and
   stored nowhere else, so there is nothing to clear by hand: what ends it is
   the record that says it is done.

What is deliberately not here is a list of your own. The Lead Product Manager keeps
none, and the harness keeps none apart from the records above: a checklist is
what reaches you when you ask, and this is what reaches you when it happens.

**These three verbs, `yoyo artifact approve`, `yoyo role activate`, and
`yoyo gate record` are a person's, and a process an agent started is refused
them.** Every process the harness launches for a role carries the role it was
launched for in its environment, as
`YOYODYNE_AGENT_ROLE`, on top of [the explicit environment](guides/configuration/runs.md#the-environment-a-check-runs-in)
every invocation is built from; the variable is under the harness's own
prefix, so a shell the agent opens and every `yoyo` that shell runs carry it
too. `yoyo pause`, `yoyo resume` in both its forms, `yoyo release`,
`yoyo artifact approve`, `yoyo role activate`, `yoyo gate record`, and
[`yoyo epic start`, `add`, `remove`, `end` and `off`](#working-only-on-the-epics-you-name)
read it before they read anything else, and a process that carries it is told, in a
sentence rather than a permission error, whose act this is:

```text
yoyo release is refused from a process the harness launched for the developer: a person releases intake, and an agent's process is not one
```

Nothing is written by a refused verb, and `--json` carries the same sentence
under `error`. What that stops is a mistake the system could make on its own —
a developer told to unblock the queue and reaching for `yoyo release`, or
approving the goals it was about to admit work against — which until it
existed was stopped by nothing but this page saying nobody does that. The
honest boundary is that an environment variable identifies an agent that is
being one: a shell can strip its own environment, and the refusal is then
gone. What stands behind it is different for the two kinds of record. An
approval is written into the goals document, and that document is a protected
path: a run's change carrying it is refused before any check runs or any
reviewer sees it, whatever wrote it, and that is tested end to end
(`TestAChangeRewritingTheProductsGoalsIsRefusedWithTheGoalsDocumentNamed` in
`internal/orchestrator`, with the join to the path `approve` writes pinned
beside the refusal tests in `internal/cli`). The holds and gate acts live under
the state root, outside any worktree, and nothing the harness tests stands between a
stripped environment and a write there: a developer run enables Claude Code's
OS-level sandbox over its shell (`sandbox.enabled`, failing if it is
unavailable), and that sandbox's write policy is the provider's own rather
than anything the harness declares or verifies, so it is not counted on here.
A person at a shell an agent opened clears the variable and the verbs are
theirs again.

**A hold the brake placed never asks you for anything.** The development
manager decides it, and once it is escalated — by her, or by the harness at the
bound on its own loop — the Lead Product Manager does; you are told, and may
release it.
That was not always so: the brake tripped on
2026-09-02, 09-05, 09-13, 09-17, and 09-19, and each time the line sat held
until somebody noticed — on the last of them for about two hours, with a free
developer slot idle. The operator's decision that day, recorded as a directive,
was that the brake may trip so long as the development manager is always
invoked at once to sort it out and nothing waits. So the poll that trips the
brake also summons her [sweep](configuration.md#recurring-tasks) out of its
cadence, with the runs that blocked and the reason each blocked in the message
that wakes her, and she decides what happens to the hold: release it, keep it
and probe the line, or keep it and escalate it to the Lead Product Manager,
which you are told of. The watching session
acts on her decision at its next poll. Where she records none by
`execution.brake_cooldown` — thirty minutes by default — the session decides on
evidence instead: it starts one probe run under the hold, and the probe landing
reopens intake while the probe blocking keeps it held, restarts the cooldown,
and puts the question to her again with the probe's own stoppage. Where she
has decided a repair of the run the last probe ran, or a re-run of its item,
the hold's next start goes to that recovery ahead of every other decision and
every ready item, and the recovery counts as the probe: its landing reopens
intake and its blocking keeps the hold; while it waits, `yoyo status` and the
dashboard say it is the run that lifts the hold and what it waits for. Every
other decided recovery waits for the hold to lift, as fresh work does. Her summoned
turn is taken beside the poll, so the session goes on pulling while she answers,
and no probe starts on the cooldown alone until that turn has ended. A broken
machine is therefore probed once per cooldown and put to her each time, and a
machine that was fine is choosing again within a cooldown of the trip whether or
not anybody answered. That loop is bounded: after
`execution.brake_escalation_cycles` of those summons-and-probe cycles — four by
default, which is two hours at the default cooldown — with her not escalating
the hold, the harness escalates it to the Lead Product Manager itself, sends you
one direct message naming the cycles spent and what stopped the last probe, and
starts no further probe. So an escalated brake hold — one she escalated, by
recording the decision and reporting it at `warning` severity, or one the
harness escalated at that bound — is the Lead Product Manager's to decide, and
you are told of it and may release it; it never waits on you. Only verdicts and
check failures against a change that was present count toward the trip — a run
ended by something outside the work, a dirty checkout or a transport that did
not answer, is a verdict on nothing and counts toward nothing, and neither does a provider
answering nobody, nor any run whose record names a stop cause outside the work,
such as a move to a new build, a login the provider refused, or the forge's
retries running out, nor a stop you or the development manager asked for. A run
the harness's own step failed around does count, and so do a run whose process
died (the runs one claim audit finds dead together count as one), a
cancellation that records nobody as having asked for it, any other failure to
publish to the forge, and a stop cause the running build does not recognise;
the session's log names such a cause each time it meets one. A
paused run never counts, even when the note saying so
on its work item could not be written. A probe stopped from outside the work
spends no cycle and summons nobody, and the next probe still waits the
cooldown, so probes never start back to back. A
promotion refused because the target branch
[diverged from the forge](#unwedging-a-target-branch-that-diverged-from-the-forge)
is in the same class: a catch-up the harness will not make is a stop the
harness made, every run that reaches integration meets the same one until a
person settles the branches, and the brake does not trip on any number of them.
What tells you is the run's own blocker — the item is stopped with both branch
positions and the recovery steps, said in its thread at `critical` and put on
the development manager's docket — and, since `yoyodyne-ifd.428.26`, a record of
the divergence against the product that
[holds the line by itself](#unwedging-a-target-branch-that-diverged-from-the-forge)
until the branches converge, so the one refusal is the only run it costs. On
2026-09-21 three identical diverged-target refusals tripped the brake, which
held the line a second time over the one cause the first blocker had already
put in front of a person.

The hold's own record says where it stands, and every surface reads it from
there: `yoyo status` names the hold on its fourth line with who it is
waiting on, under the head of whoever that is — `Waiting on the development
manager` while she decides, with when the probe
starts if she has not; the harness's while a probe runs, naming the probe;
either of those with which summons-and-probe cycle it is and at what cycle the
harness stops asking; and yours only once it is escalated, saying whether she
did or the harness did, and only then under `Needs a human` — the watch log and the channel say the same,
`yoyo sweeps` shows the summoned pass as summoned, and the run the probe made
records the brake as what chose it. `yoyo release` still lifts a brake
hold sooner, and says what the harness was in the middle of when it did.

## Waiting out a provider usage limit

None of what follows is specific to one provider. What a provider said is read by
that provider's dialect and reduced to one of nine answers — served, retrying,
limit-reached, unavailable, interrupted, model-unavailable, unauthenticated,
unreachable, refused — and every wait below is driven
by those and by nothing provider-specific. A project that declares a provider of
its own gets exactly this behaviour, including the two reset-time rules, without
restating any of it: see [provider plugins](provider-plugins.md).

When the provider reports that a usage limit is exhausted, the run pauses
instead of failing — for either provider invocation a run makes, the developer
attempt or the review. The reset time the provider named is recorded in durable
run state before any waiting starts, and nothing is cleaned up: the worktree,
the branch, the claimed Beads item, and the developer session are all kept, so
the reissued attempt continues the same change rather than starting it over. A
review that was declined is simply asked for again once the limit resets,
without redeveloping the change or spending a repair attempt.

The recorded reset is an upper bound on the wait rather than a gate on it. A run
sleeps `execution.usage_limit_unknown_reset_pause` — thirty minutes by default —
or the time left to the deadline, whichever is shorter, and then reissues the
attempt: the reissue *is* the probe. A reset time is a claim about the provider,
and claims go stale in both directions — capacity gets bought mid-wait, and a
rolling window can free room before the quoted edge — so a probe into a window
that is still closed costs one refused request and re-parks on whatever the
provider now reports. A run sleeps probes inside this process until it has spent
`execution.usage_limit_in_process_pause` on this run, and then exits with the
run still in flight instead of sleeping the next one. Two things continue it,
each with the whole bound available to its process again: running `yoyo run`
on the same item, and [`yoyo reconcile`](#recovering-interrupted-runs), which
continues such a run itself once its recorded deadline has passed and no
process holds its lease — in the same worktree and developer session, through
the same continuation `yoyo run` makes, with the run's record saying the sweep
did it. Until yoyodyne-ifd.428.5 the verb was the only continuation, and a run
nobody typed it for had exactly the shape of
[a stopped provider nothing continued](#when-a-provider-stalls-or-runs-out-of-budget):
no live process, no ending, a developer slot held and the in-flight guard
refusing every item beside it — indefinitely, because neither that settlement
nor the claim audit touches a run that is only waiting. A run whose deadline
has not passed is left as the wait it is, whether a process is asleep on it or
not, and one a live process holds is left to that process whatever the clock
says. The sweep hosts the continued run to its end exactly as `yoyo run` would,
so `yoyo reconcile` typed by hand with such a run waiting stays open for the
length of a developer attempt, saying which run it is continuing and why on
standard error before it does; `--json` writes its one document once the
continued runs have finished, with what each came to under `continuations`.
That bound counts every probe this process has already slept rather than each
one on its own, because a bound applied per probe would stop bounding how long
the process stays open at all.
`execution.usage_limit_max_pause` bounds what one run may spend waiting in total
rather than each wait separately, so a provider that keeps refusing cannot walk
a run past it, and what it records is what was actually waited rather than the
span to a deadline the run never reached. A limit reported without a reset time
polls under exactly the same rule, because it is unknown rather than
unwaitable: the monthly overage allowance reports this way while the ordinary
rolling window keeps resetting on its usual schedule, so it waits the same
interval and asks again. Unifying the two was the point — one polling
discipline, whether or not a deadline was quoted. A reset that is not in the
future is one the harness genuinely cannot wait for, so it stops the run and
records a blocker rather than guessing a wait. A reset that no longer fits the
run's remaining budget is different: the wait is well defined, only longer than
the harness will take, so no blocker is recorded. The run ends cancelled,
recorded as ended by something outside the work (cause `usage-window`) and
naming the reset; it gives its
claim back, keeps its branch and worktree, and goes on the development manager's
list of stopped runs, which holds the item until she decides. It spends nothing — no brake
count, no review round, repair grant, or re-run. An exhausted limit is not the only thing a run waits out:
[an overloaded provider](#waiting-out-an-overloaded-provider) below takes the
same machinery on a much shorter clock.

### A provider refusal outside a run

An exhausted limit is not only a run's problem, either. The harness asks a
provider for work in three places: inside a run, which parks as above; a
conversation turn; and an independent `yoyo review`, which uses the same reviewer
with no run around it. All three record the refusal — what was stopped, the limit
the provider named, when it lifts, and the model the turn was refused on, which
is the alternate where failover had already moved the turn there — and the last
two have no run to park in. What the record buys is that
[reporting into Slack](reporting.md#reporting-into-slack) says it as a `warning`
without you there, and a run that parks on the same limit is said at that weight
too. Hours in which nothing will happen is the one message a channel nobody is
watching most needs to carry, and it must not weigh the same as checks passing.

**A turn you typed waits anyway**, under the bounds above and on the same polling
discipline: it sleeps the probe interval or the time left to the quoted reset,
whichever is shorter, and asks the refused invocation again. It releases the
conversation while it waits, then takes it back and reloads its record before
asking again, using the latest session if another turn has been taken. Nothing
the turn had already done is done twice — tracker actions
applied by a round that finished stay applied, because what is reissued is the
single invocation the provider declined, with its results carried into the
conversation as it now stands.
In an interactive conversation the wait is on the activity line, saying what is
being waited out and when the turn will ask again — the end of this probe, which
is the quoted reset only where that comes sooner; `yoyo chat --message` waits the
same way, because an unattended caller is exactly the one who cannot retry by
hand. The budget covers the message you are waiting for rather than each wait
inside it, so a provider that keeps refusing reaches the configured maximum
instead of walking one message past it a wait at a time. The refusal is written
down once for as long as one message is waiting it out, so a wait is one warning
in the channel rather than one per probe — a limit whose quoted reset moves is
written down again, because that is the provider saying something new about it.
A `yoyo pause` placed while the turn is waiting is read before it asks again, so
the wait ends on your hold rather than spending through it.

What a conversation cannot do is what a run does when the wait is one the harness
will not take — a reset already behind us, or a wait past
`execution.usage_limit_max_pause` or `execution.usage_limit_in_process_pause`. A
run leaves its deadline in durable state and a later invocation continues it; a
turn has no such record to be continued from, so it fails at your terminal with
the limit and its reset time stated, the conversation stays open, and saying the
same thing again takes the turn that was refused. Setting
`execution.usage_limit_max_pause` to `0` turns the waiting off for conversations
exactly as it does for runs.

The turns the harness takes for itself do not wait: a stopped run delivered to
the development manager, a recurring task's firing, a correction, and the Slack
sink's turn each fail on the refusal exactly as before, because every one of
those already paces itself on it — the next pull, the next cadence, the thread
told what happened — and a turn that slept through the window would hold the
`yoyo work` session that took it for hours. An independent `yoyo review` still
fails on a refusal exactly as it did before too.

What those refusals add up to is read as well as each one on its own, and the
runs parked on a limit are read with them — a run's park is in its own record
rather than in the log above, and a product whose only refusals are runs
parking is held all the same. When the refusals standing cover the model every
agent's turn ends on, and at least one of them stopped a turn or parked a run
rather than being served through by an alternate, **the provider is holding
every role**, and that is said as a state rather than as one more refusal: it
heads [the four lines](#where-the-harness-stands-the-four-lines)
with the reset the provider named, it is on the attention line as your move,
and the channel [says it again while it stands](reporting.md#the-provider-holding-every-role).
It is the message that was missing between 2026-09-08 and 09-13, when 134
refusals were each said once and nothing said that all five agents were on the
one model being refused, with nothing to fail over to, for five days. A
refusal a later served turn on the same account and model has disproved is not
standing, and neither is one of a conversation its role has replaced; the next
section says what clears a refusal early.

### A watch session inside a recorded window

The same two records hold intake by themselves, with a third beside them: the
runs the window ended rather than parked, because the reset lay past what a run
may wait (see
[waiting out a provider that refuses](guides/configuration/recovery.md#waiting-out-a-provider-that-refuses)).
Such a run is finished and its claim given back, so its own record is the only
durable account of the window. At every pull a watching
`yoyo work` session reads the usage-limit log, the runs parked on a limit, and
the runs a limit ended, and while a refusal the provider named a future reset for covers the model
every developer's turn ends on — the developer's alternate where failover names
one, and each model `execution.developer_models` maps a label to as well — it
chooses nothing: no item is pulled and no recorded triage decision is carried
out. It reads the record rather than remembering it, so a session started inside
a window honours it from its first poll. That is what was missing on
2026-09-23, when the maintenance pass restarted the watch repeatedly inside a
`seven_day` window and each fresh session pulled new items into the same
refusal: one limit, twelve failed runs.

The session records the poll as one made inside the provider's window, so
`yoyo status` opens with `Paused on the provider's usage limit until …`, the
channel says the same, and the watch log's idle line carries the window and its
reset — which is what a maintenance script reads to stand its idle check down.
It is never reported as a hold: nothing needs releasing, and the first poll past
the reset pulls again. A limit with no reset named does not stop the whole
pull this way; it holds item by item, as below, until its next probe. A
developer model the record does not refuse — a label mapped to a model the
provider still serves — holds nothing for the whole pull, because work can run
on it. What the window does hold then is each item whose run would ask for a
closed model — the developer's own model for an item no
`execution.developer_models` label names, and the mapped model otherwise —
unless the developer's alternate is still served. Such an item is passed over
by itself, keeps its priority and its place in the order, and is named as
waiting for provider capacity with the time it is next tried — the provider's
reset, or the next probe where it named none, said in the operator's local time
with the zone named, such as 2026-10-11 03:30 PDT — while work on a served model
is pulled past it; the first poll past that time pulls it again. A
developer slot that routes to an endpoint pair of its own is read per slot: an
item the slot reaches is held where the pair's primary and alternate are both
closed on the accounts the pair names, and a refusal of the same model on
another account holds nothing there. A pass that is not watching stops on the
window instead of waiting it out.

**A limit with no reset is probed on a paced interval.** Where the provider
refused without saying when it lifts, the refused model is closed until one
`execution.usage_limit_unknown_reset_pause` (thirty minutes by default) after
the later of the refusal and the last probe of it. When that time comes, the
first item that would ask for the model is sent as the probe, and nothing else
is sent into the same window until the interval has passed again: one
invocation per interval, never one per poll. The probe is written to
`projects/<product>/state/capacity-probes.json` under the state root, so a
session restarted a minute after it waits out the rest of the interval rather
than probing at once. A probe the provider serves lifts the refusal (below) and
the waiting work is pulled at once; one it refuses records a fresh refusal,
from which the next probe is paced. While a run is parked on such a refusal it
asks the provider again itself on the same interval, so nothing else is sent to
probe beside it. The pass's `capacity_probes` names each run it sent as a
probe.

**A limit over the whole account closes every model on it.** Where the provider
names the limit as one over the account rather than one model family —
`five_hour`, `seven_day`, and the two limits on paid usage beyond the plan — a
refusal met on one model closes every developer model of that provider: the
developer's own, its alternate, each model a label maps to, and each slot's
pair. A limit named for one family, such as `seven_day_opus`, closes that model
alone. A turn served on any model under an account-wide limit after the refusal
lifts it for all of them.

**Scheduled role turns wait the same way.** A recurring pass of the architect,
the development manager, the Lead Product Manager, or a program manager is not
attempted while the model its role asks for — and its alternate, where it names
one — is closed: not before the reset the provider named, and where it named
none, not before the next paced probe, when one turn is sent as that probe.
Nothing is claimed while it waits, so the firing stays due and is made at the
first pull past that time; the watch shows it waiting for provider capacity
with when it is next tried.

**A served turn clears the window before its reset.** A quoted reset is a claim
about the provider, and capacity bought mid-window makes it stale: on 2026-09-24
the operator added capacity a day into a `seven_day` window, every turn after
that was served, and the record went on quoting 09-27. So every invocation the
provider serves — a developer attempt, a review with a verdict, a conversation
turn — writes the account and model it was served on to
`projects/<product>/state/capacity-served.json` under the state root, and every
reading of the refusals treats each one recorded before that moment, on that
account and model, as lifted. Only an invocation that genuinely served counts:
it ended without error, its process succeeded, and nothing on it reported a
refusal. One that ended in error — a provider death, a malformed stream, an
`api_error` the dialect could not classify, which may be a limit being
enforced — writes nothing, and neither does an answer with a limit, an
overload, or an outage reported beside it. The model recorded is the one the
invocation asked for, and for a conversation turn failover moved, the
alternate that answered. The first poll after such a turn pulls again, with
nothing released. A refusal written before refusals carried the account is
lifted by its model being served on any account, and one written before they
carried the model by anything served at all, because neither can be told apart
any more finely. A refusal of a conversation its role has since replaced holds
nothing either: nothing will be asked in that conversation again. Where either
record cannot be read — the served record or the conversation records —
nothing is cleared early by either of them, the one that could be read
included: every refusal stands until its quoted reset, which costs time and
never a refused run, since clearing on half the evidence would be guessing
about the other half.

Selection is not a fourth place. A watching `yoyo work` session reads the tracker
and starts runs, so a limit it meets is met by a run it started, bar the turn it
takes delivering a stopped run to the development manager. That the three above
are all of them is checked rather than asserted —
`TestEveryProviderInvocationAccountsForAnExhaustedLimit` sweeps the tree and
fails on a provider invocation with no account of what an exhausted limit does to
it.

## Waiting out an overloaded provider

A provider whose own servers are transiently overloaded refuses the same way an
exhausted limit does — the work is never judged, only declined — so it takes the
same machinery rather than a second one of its own. The difference is the clock.
An overload quotes no reset time and lifts in seconds rather than hours, so a run
waits `execution.server_overload_pause` — ninety seconds by default — and
reissues, instead of parking for the half-hour probe interval a usage limit uses.
Everything else is shared: the deadline is durable before the wait starts, the
wait spends the same `execution.usage_limit_max_pause` budget, and an overload
that never lifts therefore walks into that maximum and stops with a blocker
rather than reissuing forever. [Releasing a wait early](#releasing-a-wait-early)
below covers one of these exactly as it covers a usage-limit wait.

Ordinary transient throttling still never reaches any of this: the provider CLI
retries that on its own, and the harness does not duplicate the wait. What it
does act on is the terminal result the CLI ends on once its own retries are
spent — an `api_error` reporting HTTP 529 — because at that point the provider
has stopped retrying and somebody has to. An overload is the only terminal
`api_error` that becomes a wait;
[the rest of them](#when-the-provider-dies-mid-run) become a relaunch.

## Releasing a wait early

Everything above honors the recorded deadline as an upper bound, and a restart
mid-wait serves the rest of it rather than asking again, which is what keeps a
crash from retrying straight back into a window that is still closed.
`yoyo resume` with a work item named is the one thing that overrides that
deadline, and it overrides nothing else:

```sh
./bin/yoyo resume yoyodyne-ifd.53
```

(With no work item named it is the other half of
[`yoyo pause`](#pausing-everything-and-resuming-it) and lifts the operator's
hold over everything instead. Both are the same act — stop waiting and carry on
— and what the argument says is whose decision is being withdrawn: the
provider's refusal of one run, or your own hold over all of them.)

It exists because the deadline is a claim about the provider and you are the one
who can change what it is a claim about. Raise the account's capacity while runs
are asleep against an 18:50 reset and that reset has stopped being true; a run
waiting out a limit its owner has already lifted is autonomy working against
them. The command moves the next probe to now and does nothing else. In
particular it does not stop anything: killing a waiting run leaves a cancelled
run whose item stays claimed, and recovering from that means reconciling,
reopening the item, and developing it again from scratch. Released, the run
keeps its claim, its branch, its worktree, and its developer session, and a
process already asleep on the wait acts on the release within seconds. If the
provider still refuses, the run records the new report and waits again, so the
worst a premature release costs is one refused request. It is refused when the
named item has no run in flight, or has one that is not waiting on the provider
at all, because a release recorded against a run that is not waiting would be
acted on by whatever pause that run took next.

## Activating a role definition, and reading its history

A role definition is a file a person writes beside the configuration, under
`roles/`; [the configuration guide](configuration.md#protected-role-definitions)
states its format and the tools it may compose. Loading validates the file.
Activation records a person's decision about its exact content:

```sh
yoyo role activate specialist           # records USER as the person
yoyo role activate specialist --by Ada  # names the person explicitly
yoyo role list                          # each definition and its activation
yoyo role history                       # every activation, newest first
```

All three verbs accept `--config <path>` and `--json`. Activation refuses a
missing or invalid definition and records nothing. It records the name, source
path, SHA-256 content digest, person, and time in a separate immutable record
under `<state root>/projects/<product>/state/role-activations/`. Repeating activation
adds a record and retains every earlier one; the latest activation for a name
is what listing compares with its file.

`list` says **not activated**, **activated**, **amended since activation**, or
**moved since activation**. An amended file's current digest differs from the
latest activated digest, even when the edit only changed a comment; a moved
file has the activated content at a path other than the one activated. Its listing names both digests, who last
activated it, and when. Read the edited definition and activate it again to
record a decision about that content. An older matching activation does not
stand in for the latest one. `history` keeps the records when a definition is
removed or malformed. Neither inspection changes activation records. Both
agree the state root with the configured repository's Git marker before opening
the records; if that marker is absent, they create `.git/yoyodyne/state-root`
and its `.git/yoyodyne/state-root.writer` record. A root that disagrees with an
existing marker is refused.

**Activation is what lets an agent fill a definition.** An agent names a
definition as its `role:`, and until the definition is activated as it stands
every other command that reads or runs agents refuses the configuration, naming
the agent, the definition, and the `yoyo role activate` that would make it
effective; [the configuration guide](configuration.md#protected-role-definitions)
says what the agent then holds. Activating again after an edit or a move is how a
person makes the file as it now stands effective. The `yoyo role` commands
themselves still load, so they are always there to do it.

**Activation is a person's verb.** A process the harness launched for a role
is refused before the configuration or state is read, with the same sentence
as `yoyo release`:

```text
yoyo role activate is refused from a process the harness launched for the developer: a person activates a role definition, and an agent's process is not one
```

`--json` carries that sentence under `error`. The refusal uses
`YOYODYNE_AGENT_ROLE`, with the same environment boundary described
[above](#where-a-finding-that-needs-your-hand-goes): stripping that variable
removes this check. The activation records live outside the worktree, under the
state root, like the holds. A definition remains a protected path whatever
its activation says.

Activation records the decision. The verbs themselves change no agent's
capabilities or contract: an agent takes a definition's tool set by naming it
as its `role:`, and only while the definition is activated as it stands.

## Recording a step only you can take

Some work must not start until you have actually done something — read a soak,
signed a release off, checked a migration against production. Work that reserves
such a step declares it as a gate, by naming it after `human-gate:` on a line of
its own, and a workflow definition declares one on a state as `gate:`. Until the
act is on the record, the item is never pulled and the executor performs nothing
at that state.

What the gate holds is every route by which the harness chooses the work: the
pull `yoyo work` makes, and a re-run the development manager decides, which
`yoyo triage rerun` refuses before it claims anything, saying the stoppage keeps
its re-run for after the act is recorded. What it does not hold is you naming the
item: `yoyo run <id>` starts it as it starts a parked item, because the step the
gate reserves is yours and naming the item is you deciding to take it or to waive
it. Naming it waives the gate for that run, and the waiver leaves no trace: the
gate is listed only while its item is admitted, so it leaves `yoyo gate list` and
the needs-a-human line the moment the run claims the item, and a run that lands
closes the item with no act ever recorded and nothing afterwards saying the step
was passed without one. If the step matters enough to be on the record, record
the act first and then name the item — a gate you run past by hand is one only
you remember.

The two are not equally visible yet, and it is worth knowing which you are
looking at. A gated work item says it is waiting on a person wherever the queue
is shown and on the needs-a-human line of `yoyo status`, with the step named. A
workflow instance standing at a gated state says so only in the refusal raised
when something tries to step it — no status surface lists it — so a gated
definition is something to watch for rather than something the four lines will
tell you about. Nor does it hold a run today: under the delivery trial the
definition observes the pipeline rather than performing it, so a `gate:` on a
delivery state stops the observation at that state and records a
`workflow_divergence`, while the run itself delivers. A gate on a state holds
what the executor performs, and until the executor is what delivers, that is not
the run. Nothing shipped declares one today.

```sh
./bin/yoyo gate list
./bin/yoyo gate record soak-reviewed --for yoyodyne-ifd.209.7 --by mason --did "read a week of soak runs; they diverge nowhere"
```

`yoyo gate record` is the only thing that passes a gate. No run passes one, no
check passes one, and closing a work item does not pass one — which is the whole
reason gates exist. Before them, the only way to write down "a person has to sign
this off first" was an item somebody closes, and on 2026-09-04 machinery closed
exactly such an item and the work behind it became pullable with the reserved
step untaken.

A process the harness launched for a role is refused `yoyo gate record` before
the configuration or state is opened. Naming a person with `--by`, or accepting
the default from `$USER`, does not lift that refusal:

```text
yoyo gate record is refused from a process the harness launched for the developer: a person records gates, and an agent's process is not one
```

`--json` carries the same sentence under `error`, and no act is recorded. This
uses `YOYODYNE_AGENT_ROLE` and has the same environment boundary described
[above](#where-a-finding-that-needs-your-hand-goes): stripping the variable
removes the check.

The record names who took the step and what they say they did, because a gate
passed by nobody in particular and described by nothing is the flag that failed.
A gate already passed on that subject is refused rather than overwritten, so the
record keeps saying whose act it was. A gate whose record cannot be read is never
treated as open.

`--for` is required, and names the work item or workflow instance that declared
the gate. The act passes it there and nowhere else, which is what makes a name
reusable: `release-signed` is a step taken once per release, not once ever, so
declaring it on the next release holds that release until you sign that one off,
whatever you signed before. Were the name alone the identity, your first
signature would pass every later declaration of the word, and you could not
record the new act at all, because the gate would already read as passed. For a
workflow the reason is sharper still — every instance of one definition reaches
the same gated state, so an act against the name would approve one run's step and
every run made after it.

## Counting your hand steps

Every step you take by hand to keep the work moving is recorded as one event,
so how many each merged change cost you can be counted. The harness records the
ones it carries out for you as it does them:

- running a work item by name — `yoyo run <id>`, or `/work <id>` in a
  conversation;
- starting a re-run, a repair, a resume, or a re-arm by hand with `yoyo triage`,
  giving a spent re-run claim back with `yoyo triage give-back`, and crossing a
  cap with `yoyo triage override`;
- stopping a run — `/stop`, `/stop-everything`, or `/redirect` on a running item;
- settling or reconciling by hand — `yoyo reconcile` typed at a terminal;
- approving or declining a proposal or a document in a conversation, and a
  proposed change with `yoyo amendment approve` or `decline`;
- recording a directive — `yoyo directive record`, or `/directive` in a
  conversation;
- sending a role a message — typed at a conversation's console, sent with
  `yoyo chat --message` or `yoyo agent chat --message` at a terminal, or
  written in Slack. Each is recorded as a step of kind `message`, saying where
  it came in and the start of what it said. A message the harness sends a role
  itself — a recurring pass, a wakeup, an escalation — is not.

Each event says when, which kind of step it was, the work items and run it
touched, anything else it touched (a directive, a proposal, a document), and
where it came in: the command line, or the conversation it was typed into.
Nothing is recorded for what the system does on its own account. A `yoyo` an
agent's process runs carries `YOYODYNE_AGENT_ROLE` and records nothing, and the
`yoyo reconcile` the [maintenance pass](#the-supervisors-maintenance-pass) runs
every few minutes is marked with `YOYODYNE_STARTED_BY` so it is not counted as
you settling runs. A `yoyo` that launchd started for one of the product's own
jobs is not counted either: launchd names the job in `XPC_SERVICE_NAME`, and a
label beginning `com.yoyodyne.` — the launch agent that starts the supervisor,
or the old `com.yoyodyne.maintenance` job until the supervisor
[retires it](#starting-the-product-and-stopping-it) — is read as the same mark. A terminal's
own launchd name is not one of those, so what you type is still counted.

**A step you take outside the harness is counted only if somebody writes it
down.** Restarting the scheduler, resetting the target branch, editing a
tracker status by hand: none of those passes through anything that could
record it.

**When to record one.** Record a step whenever you, or somebody acting for
you, did by hand something that kept the work moving and that no `yoyo` verb
recorded: a part of the product restarted or stopped by hand, a branch reset or
pushed by hand, a tracker item edited, a file or setting changed on the
machine (a licence accepted, a credential renewed, a configuration value
written), a run killed by ending its process, or a fix merged by hand rather
than by a run. Record it as soon as it is done, or afterwards with `--at` for
when it happened. Do not record what a `yoyo` verb already recorded, a message
you sent a role, or anything the harness or an agent did on its own: those are
counted already, or are not yours.

Record one with `yoyo intervention record`, saying who took it, what it
unblocked, and whether only a person could have taken it. Name the item or run
it was for wherever there was one, because that is what counts it against that
change:

```sh
./bin/yoyo intervention record --kind restart --by mason --subject "the scheduler" \
  --unblocked part:scheduler --person-only no \
  --at 2026-10-05T09:30:00-07:00 "restarted the scheduler after it stopped pulling work"
./bin/yoyo intervention record --kind reset --by mason --item yoyodyne-ifd.432 \
  --unblocked item:yoyodyne-ifd.432 --person-only no \
  "reset main by hand to drop a commit that broke the build"
./bin/yoyo intervention record --kind other --by mason --subject "the Xcode licence" \
  --unblocked none --person-only yes \
  "accepted the Xcode licence with sudo, which only somebody with the password can do"
```

`--by`, `--unblocked`, and `--person-only` are all required. `--unblocked` is
`item:<id>`, `run:<id>`, `part:<name>`, `conversation:<id>`, or `none`.
`--person-only yes` is a step only a person could take: a password, a
credential, a setting the harness's token cannot change. `--person-only no` is
a step the harness should have taken itself, such as restarting a part it
supervises; those are the ones that say what the harness is missing.

The kinds that only happen outside the harness are `restart`, `reset`,
`tracker`, and `other`; any kind the harness records can be written down
too, such as a run stopped by killing its process. The event is marked as
observed, with who took the step and who recorded it (`--recorded-by`, by
default whoever took it). A process an agent's run started is refused, as the
other verbs that record a person's act are. A program manager that notices a
step can record it from its own conversation with a `yoyodyne-intervention`
block, under its own name, saying what it unblocked and whether only a person
could have taken it where it knows; no other role can. A program manager reads
the record back with its `log.read` tool, as the `intervention` record.

**Each step is said once in the channel**, in the thread of what it unblocked:
the item's thread for an item, the run's item's thread for a run, and the
product line for a part, a conversation, or nothing in particular. A step that
does not say what it unblocked is said in the thread of the first item it
touched. A message you sent a role is not said again: it is in that role's
conversation already.

The events are kept in `interventions.jsonl` in the product's state directory
(`projects/<product>/state/` under the state root). The file is only ever
appended to, so a step once recorded is never rewritten, and it is read afresh
by every process, so a restart loses nothing. `yoyo intervention list` shows
every step in the order they were taken, in your local time, with the count
beside them:

```text
2026-10-05 09:30 PDT  mason restarted a part of the product by hand (observed, recorded by mason)
  touched: the scheduler
  restarted the scheduler after it stopped pulling work
6 hand step(s) named 4 merged change(s): 1.50 per change, and 2 named no merged change; the count is a floor: a hand step taken outside the harness is counted only if somebody recorded it afterwards, so the true number can be higher and never lower
```

A merged change is a work item the harness promoted. A step counts toward it
when it names the item or any run made for it, and once however many of them
it names; a step that names no merged change — a reconcile, a restart, a
decision on a document — is counted apart rather than spread across changes.
A message is not a step on any change, so it is left out of this count.
`--json` carries the events and the count, and the count is the read model's
(`readmodel.CountInterventions`), so a surface that shows it per day or per
week reads the same number. Steps taken before this record existed are not in
it.

**Your interventions over the last day and week.** Beside the count per
change, the read model counts how often you were asked or stepped in, in three
kinds: an *ask* is a report handling that names you (a reason from your closed
list, or a role's decision that needs your hand); a *message* is one you, or
somebody typing for you, sent a role; a *hand step* is every other recorded
step. Each is split by whether only a person could have taken it: an ask is
when it names a reason from your closed list, a hand step is when its record
says so, and a message says neither. The weeks are seven days back from the
moment of the reading, so the latest is always the last seven days. `yoyo
status` prints the count under the four lines once anything in the last four
weeks is recorded, the dashboard shows the same lines under the provider usage
at the top of the page, and `yoyo intervention list` ends with them:

```text
The operator's interventions (asks put to him, his messages to the roles, and hand steps; a floor):
  last 24 hours: 3 — 0 asks, 2 messages, 1 hand step; 0 only a person could take, 1 the harness should have taken, 2 not said
  last 7 days: 14 — 1 ask, 11 messages, 2 hand steps; 2 only a person could take, 1 the harness should have taken, 11 not said
  week from 2026-10-10 13:05 PDT: none
  ...
```

`yoyo status --json` carries it as `standing.owner_interventions`, with each
stretch's counts, label, and words, and the last seven days' entries — when,
which kind, what it was about, the record it came from, and whether only a
person could have taken it. It is information and waits on nobody.

**Messages sent before they were recorded** are in the conversations' logs
and nowhere else, so the harness reads them back itself, once. The first `yoyo
reconcile` that finds no record of having done it — the
[maintenance pass's](#the-supervisors-maintenance-pass), or one typed at a
terminal — reads every conversation's log from 2026-10-17 00:00 PDT, the start
of the week the count was asked to cover, and records each message a person
sent as a `message` step at the moment it was sent. It then writes
`interventions-messages-caught-up.json` beside the record of hand steps, saying
where it read from, when it finished, how many it recorded, and any log it
could not read, so no later sweep reads the logs again. The sweep says one
line about it, and `--json` carries it as `messages`; a failure is said and
fails nothing else. Nobody has to run anything.

A log does not say who sent a message, so it is decided from what the log does
say: a message typed at a console says so, a recurring pass's first message
follows the pass's start, every other message the harness sends opens with
words of its own, and an escalation of a stopped run opens `Run <run> of
<item> stopped:`. What is left is counted as a person's. A message already
recorded is never recorded twice.

`yoyo intervention backfill --since <time>` is the same reading by hand, for
inspecting or recovering the record — after a log the harness could not read
has been repaired, say:

```sh
./bin/yoyo intervention backfill --since 2026-10-17T00:00:00-07:00
```

A process an agent's run started is refused it, as `record` is.

## When the provider dies mid-run

Not every way a provider ends an invocation is a refusal it names in advance.
Sometimes it simply dies: the API answers with an error its own retry ladder did
not outlast, or the connection carrying the response goes away before the reply
is finished — `API Error: Connection closed mid-response`, which quotes no HTTP
status because nothing answered. Nothing was judged and nothing is wrong with the
change; the run just stops existing. That used to fail the run outright and leave
a person to reconcile it, reopen the item, and launch it again — twice in the
week before this was built.

The run relaunches itself now. The dead invocation is reissued in the same
worktree and the same developer session, up to
`execution.transient_relaunches_before_blocking` times — two by default — and
then the run carries on as if nothing had happened. Continuing the session is
what makes this cheap rather than merely automatic: an attempt that died
mid-response had already made part of the change, and the relaunch picks that up
instead of asking a developer to derive it a second time. There is no wait
attached, because there is no condition to wait out: a dropped connection is
already gone, and the provider's own retries are spent before the harness sees
the terminal.

The provider contradicting itself — a stream that ends one invocation twice, two
terminal results where there was only ever one ending — judges nothing either,
and whether it is asked again is decided by reading the first ending:

- **The first ending is the answer when it can be trusted.** It can be when the
  provider reported no failure, named how the invocation ended, and carried the
  text it ended with — the shape every genuine terminal has. A later terminal is
  then the provider saying something after it had already said what it came to
  say, as when work the session left running in the background wakes it after
  its terminal and it answers a second time. The invocation is taken as answered
  by its first terminal, nothing is relaunched, and the later terminal is
  recorded in the run's event log as a `duplicate_terminal_result` anomaly. What
  the provider charged for the later turn is still added to what the
  invocation cost.
- **Otherwise neither ending can be trusted, and the invocation is asked
  again.** Where the first ending reported a failure, named no ending, or
  carried no text, it cannot be told apart from the second, and the second is
  quite often the real one: a subagent's completion carrying a terminal's marks
  is read as the invocation's, so the run's own ending arrives looking like the
  duplicate. The invocation is not trusted to have produced an answer at all,
  and it is asked again in the same session rather than published, against the
  relaunch budget below.

Both endings stay in the run's event log either way, and the anomaly says which
of the two readings it got (`answered_by_first_terminal`), so what the
provider's dialect drifted into is diagnosable afterwards. Ending one invocation
twice used to fail the run outright as a malformed stream, and then for a time
relaunched every such invocation, including developers that had finished and
could only repeat the account they had already given. A stream the harness
genuinely cannot read still fails the run.

One budget covers both provider invocations a run makes. A review the provider
killed is asked for again on the same count, without redeveloping the change,
because what the budget bounds is how much of the provider's weather one run
absorbs rather than how often either role is asked. Nothing is handed back to the
developer either way, so a relaunch spends no repair attempt — the change is not
what went wrong.

Relaunches are counted in durable run state before each one begins, so a process
that dies mid-relaunch resumes against the budget it had rather than a fresh one.
Setting the bound to `0` buys no relaunches at all: the first provider death is
the last. It does not turn off
[waiting a dropped connection out](#waiting-out-a-network-that-dropped) — that
is a different rule, it is not configured, and it applies at `0` exactly as it
applies at `2`.

**What happens once the budget is spent depends on what killed the invocation.**
A death nothing can classify stops the run there and records a blocker on the
work item naming the provider's own last message. A death that is plainly a
dropped connection does not: it is
[waited out and asked again](#waiting-out-a-network-that-dropped) past the
budget, on the same backoff every other transport failure gets, and only a run
that spends that whole window stops. The budget is the right bound for weather
nobody has classified; a reset connection is not that, and stopping on one is
what cost four runs their finished work.

What else that blocker says depends on what the run was carrying, because a
provider dies during a repair attempt as readily as during the first one. A run
nothing had judged yet says so plainly — no check failed, no reviewer asked for
repair, nothing here says the change is wrong — which is what tells you to pick
the work up rather than replan it. A run killed inside its repair loop names the
repair attempts it had spent, the check that was failing, and the findings it was
answering, and says the provider is what stopped it rather than that verdict:
the evidence is unresolved rather than dismissed.

A refusal that *would* stand is not relaunched. A terminal `api_error` quoting a
4xx status — a malformed request, a key that is not permitted, a limit the
provider is enforcing — would earn the identical answer on the next attempt, so
it fails the run exactly as it always did. So does a 529, which is
[a wait](#waiting-out-an-overloaded-provider) rather than a relaunch, and so does
any terminal the API did not report at all. Two of the API's own errors are
neither: a login the provider will not accept (`Not logged in`, a 401) and an
API nothing reaches (`Can't reach the API server`, a name that does not resolve)
are [a wait that spends nothing](#waiting-out-a-provider-nobody-can-reach)
rather than a relaunch or a refusal. An invocation ended twice whose first
ending cannot be trusted is the one thing outside the API's own errors that
still relaunches, because it is not a verdict on anything — it is the provider
failing to say what its verdict was. One whose first ending can be trusted is
answered by it and relaunches nothing.

## Waiting out a provider nobody can reach

The operator's directive of 2026-09-18, verbatim: *"I don't want a run killed
just because the network is flaky, the laptop is asleep, or I need to re-auth a
session."* Until then a run whose provider invocation failed on an expired login
or an unreachable API was read as a transient death: it spent its two relaunches
on an answer no relaunch could change, was recorded as blocked with its work
preserved, and went on the development manager's docket. A dispatch refused at
the availability check failed outright and counted toward the intake brake.
From 2026-09-17 18:17 local the Claude Code login on the operator's machine had
expired; three runs blocked in a row, the brake tripped, every recurring pass
recorded 0 turns, and the maintenance job restarted the watch 158 times. Nothing
told them. They learned by asking, three days later.

**A provider that is not authenticated, cannot be reached, or whose program
cannot be found is a named wait that spends nothing.** Three conditions earn
it, and they are told apart only by what you do about them:

- **Not authenticated** — the provider will not accept the account the harness
  asks under. `claude auth status` says so before a dispatch; inside a run the
  terminal says `Not logged in`, `Login expired`, `OAuth token revoked`,
  `Failed to authenticate`, `OAuth session expired`, or `Please run /login`, or
  quotes a 401. The remedy is you logging in.
- **Unreachable** — nothing answers at the provider's API: the machine is
  offline or asleep, or a name does not resolve. The terminal says `Can't reach
  the API server` or carries the transport's own error. The remedy is the
  network coming back, which the harness finds by asking again.
- **Program missing** — the provider's program is found nowhere: not where
  `providers.<name>.binary` names it, not on the harness's search path, and not
  in the usual install folders (`~/.local/bin`, `/opt/homebrew/bin`,
  `/usr/local/bin`; see [executable setup](provider-plugins.md#executable-setup-and-precedence)).
  Nothing was started, so it is never recorded as a sandbox that could not be
  entered. The remedy is installing the program again, or setting
  `providers.<name>.binary` to its full path. The harness looks for it again at
  every pull of the watch (where it is the developer's provider; another
  provider's is looked for again on the probe interval, and by the next attempt
  that needs it) and before each reissued attempt, and carries on by itself once
  it is found; the watch records "runs are being started again" with where it
  found it. Whatever first meets it — a dispatch, a run, or a conversation
  turn — files one critical report for the outage, not one per attempt, and an
  attempt another provider served does not end it. Only work that would start
  on that provider is held back: a developer slot whose run starts on another
  provider is still filled, as with [the hold on a provider whose developer settings did not take effect](provider-plugins.md#checking-that-a-developers-settings-took-effect).

The first two are read off the terminal the provider ends its stream with, and off the
process's prose when there is no terminal — its stderr, or plain text on stdout
where the stream should have been: a CLI that refuses an expired login before
writing any envelope says so there, and an attempt that died so used to end as
a process failure nobody classified — relaunched, spending the budget, and
blocked, the 2026-09-17 stall replayed. Prose is read by both adapters, only
for those two refusals, and only when the stream ended without a terminal,
stderr first; a terminal the provider did write is never second-guessed by its
diagnostics, and a process that died any other way stays the failure it was.
The channel the refusal came on is recorded on the run
(`provider_outage_channel`: `envelope`, `stderr`, or `stdout`, kept as evidence
after the wait, like the limit's kind) and on the product's outage record
(`channel`), so a run that waited says whether its provider wrote an ending or
died first.

What the wait costs is nothing, and that is the whole of the rule:

- **A run keeps everything and waits.** Its claim, its branch, its worktree, and
  its developer session are all kept. No relaunch is counted, no repair attempt
  is charged, the usage-limit pause budget is untouched, and nothing is docketed
  or blocked. The run asks again every `execution.usage_limit_unknown_reset_pause`
  — the one interval the configuration already states for "ask again rather
  than being told when" — and carries on from exactly where it stopped when the
  provider answers, with its relaunch and repair counters exactly as they were.
  There is no in-process bound and no maximum: a login you renew in an hour is a
  run that waited an hour. The next probe is durable on the run, so a process
  that dies mid-wait leaves a run `yoyo run <beads-id>` resumes rather than one
  that failed, and `yoyo resume <beads-id>` asks again now rather than at the
  next probe, exactly as it does for a limit.

  All of that is the wait a live process is serving, and it costs nothing
  however long it lasts. A wait whose process died is different, because
  nothing but `yoyo run` ever continues it: once half an hour has passed since
  its recorded probe with no process holding it, the next
  [`yoyo reconcile`](#recovering-interrupted-runs) settles it as a run with no
  process behind it. The item is blocked with that account, the branch,
  worktree, and developer session are kept, and the stoppage is docketed for
  the development manager, whose repair-continue picks it up in its own
  worktree and session. Until then `yoyo run <beads-id>` resumes it as above.
  Before the sweep settled every park nothing continues (yoyodyne-ifd.428.49), such a run held its developer slot until somebody
  typed the command.
- **The scheduler dispatches nothing into it.** A dispatch the provider turned
  away counts toward nothing — not the brake, not the docket, not the session's
  exclusion of the item — and `yoyo work --watch` chooses nothing while the wait
  stands, saying why. It asks the provider at every poll whether the login has
  been renewed, and the poll that finds it renewed resumes the line by itself:
  **nothing is released and nothing is restarted.** A provider nobody can reach
  is asked about by pulling into it again once the probe interval has passed,
  because nothing cheaper says whether the network is back. A draining pass
  (`yoyo work` without `--watch` — the pass that returns when the queue empties,
  not the [redeploy drain](#a-session-draining-to-restart-into-a-deployed-build)
  below) stops on the wait instead, since it is a command you are waiting on
  the return of.
- **A recurring task records the wait rather than a failed turn.** A firing due
  while it stands moves its cadence, asks the role nothing, and its sweep record
  says the provider is not authenticated (or cannot be reached) — so `yoyo
  sweeps` over the outage reads as the outage rather than as a column of zero
  turns. Once the probe interval has passed since the provider was last met
  refusing, a due firing is made into it anyway: the firing is the one probe
  this path has, so a machine with nothing in its backlog and no watch running
  still finds the network back on its own. A served turn ends the wait; a
  refused one re-records it, and the next firing waits the interval again.
- **A conversation you start waits within its message's budget.** It probes on
  `execution.usage_limit_unknown_reset_pause`, sharing the same total waiting
  budget as a usage window. It releases its conversation for each wait, records
  the cause for `yoyo status`, and takes the hold back and reloads the record
  before asking again. A cancelled wait writes no stale conversation state.
- **The brake does not trip.** The failure-storm brake counts runs that blocked
  with nothing landing between them, and a dispatch or a run the provider turned
  away is neither. A brake tripped on this would summon the development manager
  over a change nobody judged, and prescribe a probe into a provider that is
  still away, which is why tripping it on this turned one hand step into two.

Where it stands is one record under the product, `provider-outage.json`,
written by whatever meets the provider refusing everybody — a dispatch, a run,
a conversation turn — and cleared by the first thing the provider serves again:
a developer attempt, a review, a conversation turn, or the watch's own login
check finding the machine signed in.
It is what `yoyo status` and the dashboard name the wait from: the banner above
the four lines, and the first entry on the attention line, which says who it is
waiting on and, for a lapsed login, the exact command that logs the refused
account in again — the one `yoyo doctor` prints for that account.

```text
The provider is not authenticated; the operator must log in: every role is waiting on it, and the harness asks again on its own until it answers; 3 turns refused since 2026-09-17 08:17 PDT (claude-code, account default)
Running: nothing
...
Needs a human (1):
  Yours to decide (1):
    The provider is not authenticated; the operator must log in: … — the operator's — log in to the provider by running `claude auth login` on the machine the harness runs on; the harness resumes on its own once it answers, and nothing is released or restarted (the operator's because it is a credential or account only a person holds)
```

A provider that cannot be reached at all is nobody's to act on rather than the
operator's: it is listed under "Waiting on nobody's move", and the network
coming back ends it.

Slack says a lapsed login on its first pass after the record is written — it reads the records every fifteen seconds by default —
in the channel, tagged to the operators by member id, and to each operator as a
direct message, naming the provider, the account, and the same command. While
it stands it is sent to them directly again at most once an hour, and when the
provider answers again a short message says so, directly as well. A provider
that cannot be reached is said once in the channel, untagged and sent to nobody
directly, and its end is said there too: see
[reporting](reporting.md#a-provider-nobody-can-reach). The stall alarm does not
fire over it — a line of runs each waiting on the same login is not a machine
that died.

## Waiting out a network that dropped

A run touches somebody else's network at its most expensive moments: it pushes
the run branch, opens and updates the pull request, reads where the remote target
branch stands, asks the forge to merge, confirms the merge, deletes the merged
branch, catches the local branch up, and makes every provider invocation over
it. It ends by writing to the tracker, which is not a network but is a store
other processes are writing to, and a `bd` too busy to run judges the work no
more than a reset connection does. **A run in flight reads that same store at
each of its gate boundaries**, to find out what its work item waits on: at the
start of every repair round, and once more before the promotion. A `bd show`
killed under load there is the same non-answer as the write, and it reaches the
run at the moments it has most to lose — yoyodyne-ifd.436.4's change was already
approved and yoyodyne-ifd.117.1's files already lifted when the read that ended
each of them timed out. One read sits before all of those and is
[a different thing](#the-read-a-dispatch-makes-before-there-is-a-run): the one a
dispatch makes to load the item at all, before it claims anything or adopts a
run in flight.
On 2026-09-03 four runs died at those boundaries in one day, each on a single
connection reset the next attempt would have survived — completed and sometimes
already reviewed work recorded as failed — and the intake brake then held the
whole line three times because the blocked runs came one after another.

**The harness no longer fails outright on anything that can recover.** A failure
whose class says the next attempt may well succeed — a connection reset, a
network drop, a transport-level refusal — is waited out and asked again, at every
one of the boundaries above.

- **The waits are Fibonacci seconds, capped at half an hour**: 1s, 1s, 2s, 3s,
  5s, 8s, 13s and so on, reaching the cap after about seventy minutes. Cheap
  while a reset connection is still the likeliest explanation, and a probe every
  half hour after that.
- **Each boundary gets its own two-hour window**, because a network that dropped
  a push says nothing about a merge. Roughly twenty attempts fit in one.
- **None of it is configured.** The intervals are the harness's and the same for
  every product, exactly as the watching session's retry of an unreadable tracker
  is: what they measure is how long a connection that comes back takes, rather
  than anything about a project.
- **Nothing that is an answer is waited on.** An authentication failure, a merge
  the forge refused, a protected branch, a conflict, and any 4xx earn the
  identical answer on the next attempt, so they are reported as promptly as they
  always were. So is a failure whose class the harness does not recognize: the
  set is deliberately small, and anything outside it keeps the behavior it had.
  The full recoverable-versus-terminal taxonomy is the architect's, and this does
  not wait on it.
- **A tracker write is never made twice.** A `bd` killed at its two-minute bound
  may have written before it was killed, so a write that was killed is asked for
  again only after the item has been read back and found not to carry it — the
  note at the end of its notes, the claim, the close, the price. One that did
  land is taken as the answer. The tracker client does this itself, twice, after
  waits of two and eight seconds, for every write it makes; a `bd show` killed at
  its bound is asked again after the same waits. A run's claim and the writes it
  finishes with — the outcome note, the close, or the reopening of an item its
  change did not discharge — then go on waiting in the two-hour window, reading
  the item back before every attempt, so a stalled tracker holds the run rather
  than ending it. A write still unanswered once the window is spent parks the
  run on the tracker — the park, the write it waits on, and the tracker's last
  words are on the run's record, and a survey of the runs in flight shows it
  parked waiting on the tracker — and the run goes on asking every thirty minutes, from the same
  process, until the tracker answers and the run carries on from that step, or
  a person stops it. A process that dies while parked leaves an interrupted run
  that reconciliation settles, as a run that died at its claim or its finishing
  writes always has. The sweep that settles an item once the forge has merged
  its change waits out a stalled closure or reopening the same way, reading the
  item first on every attempt.
- **A tracker export that stalls while a worktree is prepared is asked again.**
  A new run's worktree is given a fresh copy of the tracker's export before its
  developer starts. An export killed at its bound, or one queued behind another
  export past that bound, is waited out in its own two-hour window, recorded on
  the run as "exporting the tracker for the run's worktree" before each wait, and
  asked again over the worktree already made. Asking again is safe because
  `bd export` changes nothing in the tracker and its copy is published only once
  it answered whole. No developer starts until an export has answered, and
  repeating it spends no repair or re-run. An export still unanswered once the
  window is spent stops the run, saying it stopped while preparing its worktree,
  that the worktree holds nothing of the work and any preserved change was not
  lifted, and what gives the item back; nothing is charged for that round. This
  covers the worktree a run is given and nothing else: the checkout a document
  is published from and the checkout the landing checks run in still fail at
  once on an export that does not answer, and are asked again the way they
  always were.

**Every wait a run takes is recorded before it is taken**, on the run itself,
with the boundary, which attempt it was, the interval, and the failure it waited
out. Two things follow. A process that dies mid-wait comes back to the window it had
already spent rather than to a fresh one. And a run that waited a network out and
finished says so on the work item — `Waited out a recoverable failure while
merging the pull request: 3 retr(ies) over 4s, waiting 1s, 1s, 2s` — which is the
only sign that anything happened at all, and the thing to read when a machine's
network is degrading before it starts costing runs.

**A window that runs out escalates rather than going quiet.** What the boundary
would have produced is produced — an outstanding publication, a blocker on the
item — with the attempts and the time in front of it, so a run handed to a person
says the network was retried and for how long instead of reporting the last reset
as though it were the first.

**The gate-boundary dependency read is the one that parks instead.** What the
other boundaries would have produced is a blocker, because a push that never
landed or a merge the forge never made is a step somebody has to decide about; a
store that was busy for two hours is not, and the run has nothing wrong with it.
So a read that spends its whole window leaves the run in flight, parked, keeping
its claim, its branch, its worktree, and its developer session — exactly as a
run waiting on an unresolved directive or on work its item depends on does. It
says so on the item, naming the read, the attempts, the time, and the last thing
the store said; `yoyo status` reads it as a parked run, `yoyo reconcile` leaves
it resumable for half an hour and then, with nothing having continued it,
[settles it](#recovering-interrupted-runs) as a run with no process behind it,
the claim audit leaves its claim alone, and
the channel says it as a `warning`, since nobody chose it. The store answering is
what lifts it: `yoyo run <beads-id>` continues the same run from the boundary it
stopped at, and the window goes with the park, so the re-entered gate asks again
rather than finding its window already spent. Before yoyodyne-ifd.428.6 this
boundary ran under a flat deadline and ended the run on the first timeout, which
in two days killed three runs — two of them holding an approved change and a
lifted worktree.

### The merge queue's own passes

With `execution.merge_queue` on, a run does not land its own change; the
queue's passes do, and they meet GitHub at the same steps: pushing the
candidate and reading its branch, opening its pull request, checking where the
remote target stands before the merge, asking for the merge and asking
afterwards whether it was made, confirming the target carries it, bringing the
local target onto it, and withdrawing a merge. **A step that cannot reach GitHub
is waited out, not charged.** The entry is neither handed back nor recorded as
refused, and the queue is not stopped: the pass ends waiting, and the next tries
the same step again on the same Fibonacci intervals a run's merge step uses,
then carries on from it once GitHub answers. A push or merge that went
unanswered is looked at first and asked for again only where GitHub shows it
was not made, so nothing is pushed or merged twice.

`yoyo status` and the dashboard label such a pass `waiting for GitHub to be
reachable again` and say what the queue was doing, how many tries have failed
since when, and when it next tries, in local time with the zone named. The
wait is kept beside the queue, so a watch session that restarts mid-wait takes
it up at the try it had reached rather than starting again. A refusal about
the change — a failing check, a conflict, a push refused for its content, a
merge GitHub will not make — is an answer and is handled as it always was.

A Git remote refusing the harness's key or login in words the harness
recognizes, such as `Permission denied (publickey)`, is an answer too: it stops
the pass rather than being waited out, and
[three such stops in a row are yours](guides/work/landing-a-change.md#merge-queues-on-yoyo-status-and-the-dashboard).
GitHub refusing the login can also look like no answer at all, so a wait that has failed fifteen tries in a row, about half an hour, files one warning
for the development manager and says on status that something other than the
network may be wrong. It goes on waiting all the same.

### The read a dispatch makes before there is a run

Both of the reads above are a run's own, and everything this section says about
recording and parking follows from there being a run to record on. **The read a
dispatch makes before either — `yoyo run` and `yoyo triage`'s continuation
loading the work item, before anything is claimed and before a run in flight is
adopted — has neither.** It is waited out on the same series and the same
two-hour window, because it is the same store contended by the same processes
and a `bd` killed there turned away a dispatch that had nothing wrong with it.
What it does not do is the other two halves:

- **Nothing is recorded on a run**, because there is no run to record it on. No
  run has been reserved, and the run a resume is about belongs to whichever
  process holds its lease rather than to the one asking. So a dispatch that dies
  mid-window comes back to a whole window rather than to the one it had spent —
  the opposite of the rule a run's own boundaries follow, and it costs nothing,
  because a dispatch that died claimed nothing and left nothing behind.
- **The wait is recorded on the watch log instead**, where a watch session
  started the dispatch — an item it pulled, or a triage decision it carried out.
  Each wait is written as it is taken, naming the item, the boundary (`reading
  what this item waits on`), which retry it is, when it asks again, and the
  failure it is waiting out. Such a dispatch holds a developer slot with no run
  record for up to the whole window, and until yoyodyne-ifd.428.14 every surface
  read that as a hung process. Now `yoyo status`'s running line says it —
  `Running: no run yet, and 1 dispatch waiting out a tracker failure before
  claiming anything:`, with the wait under it — and so does the brief form the
  channel carries. The line the channel repeats while nothing is chosen names the
  wait rather than an idle session, as nobody's move, and the stall alarm reads it
  as an account of the quiet rather than paging. A wait accounts for the quiet
  until a minute past its own end, time enough for the retry it precedes, so a
  dispatch that died mid-wait stops accounting for it within minutes and the
  alarm is free to fire. These entries are notes about a dispatch rather than
  changes of the session's state, so `yoyo status`'s session line still names
  what the session itself last did. A dispatch started by `yoyo run` or `yoyo
  triage` at a terminal records nothing; whoever typed the command is watching it.
- **Nothing is parked**, for the same reason. A window that runs out there
  refuses the dispatch with `load work item: the tracker kept failing on
  something a later attempt could have survived`, naming the attempts and the
  time, and writes nothing on the work item. Where the dispatch was a resume, the
  run in flight is left exactly as it was — still claimed, still preserved, still
  resumable — rather than given a park of its own.

The practical difference is what you go and look at. A run parked on this says so
on its item and on every surface; a dispatch refused by it says so to whoever
typed the command, and to the
[docket entry](#recovering-interrupted-runs) for an attempt that never became a
run where the scheduler made it.

**A conversation's tracker calls are under the same rule.** Every decision a
role makes in conversation — a triage decision, an admission, a note, a closure
— is a write to the same store, and the reads that gate those writes go to it
too; until yoyodyne-ifd.366 not one of them was retried, which is how a triage
re-run of yoyodyne-ifd.142 came to be reported as unrecorded on a single `bd
update` that timed out. Now a call that fails the way a killed or contended
`bd` does is waited out on the same series and asked again, and only a call
that has spent the window is reported the way it always was, with the attempts
and the time in front of it and then the account of what a timed-out write left
behind. The window is per operator message rather than per boundary, and every
call in the message shares it — forty calls each waiting a whole window is a
message nobody gets an answer from. Each wait is recorded on the conversation
before it is taken, as a `tracker.retried` event, and an interactive turn shows
it on screen — `waiting out a tracker failure a later attempt may survive; asking
again at 3:04PM (attempt 3, after 2s)` — so a turn waiting out a contended store
is distinguishable from one that has hung. Stopping the turn ends the waiting,
all of it: the call is left as it failed, the window is closed for every later
call in the message — including the read that settles what a timed-out write
left behind, which runs under a context nothing can cancel — and what is
reported says the turn was stopped rather than that the window ran out. An
action that landed after waiting says so on its own line. One guard changed
with it: the duplicate check an admission makes used to let the admission
through when its listing failed, on the argument that the tracker was briefly
unavailable. Now that the listing is retried, a listing that still fails refuses
the creation with the reason, and puts a proposal the goals would have admitted
unasked to the operator instead, rather than admitting work on the strength of a
guard that never ran. A write that is not safe to repeat is not asked again
blindly, because repeating it is a second thing rather than the same write
twice: on 2026-09-24 a `bd create` killed at its timeout had already made
yoyodyne-ifd.428.21, and the retry made 428.22, and an append killed the same
way was appended twice. Reads, and linking or unlinking a dependency, are asked
again as they stand, as is an update that appends no note, since it only sets
values. Everything else is checked for having landed first. Before a creation is
asked for again, the tracker is listed for an item carrying the creation's
title, parent, and notes — which name the conversation and the turn. Before an
update, a block, or the clearing of a blocked status is asked for again, the
item is read for the note it was appending at the end of its notes. Before a
close, the item is read for being closed. What the check finds is the write's
answer, reported as applied. A check that cannot be read leaves the write
failed rather than asked again.

**One consequence is worth knowing before you raise
`execution.max_concurrent_developers`, and it is not free.** Five of these
boundaries run under the target branch's promotion lease, which is what keeps
promotions serial: re-reading the remote target, the merge, confirming it,
deleting the merged remote branch, and catching the local branch up. A run
waiting a forge out holds that lease while it waits, and each of those boundaries
has a two-hour window of its own — so the worst case is not two hours but the sum
of them, and a forge that is down for a day holds the lease for as long as the
windows last rather than for an hour.

**Other runs promoting into that branch do not wait it out.** The promotion queue
is bounded at fifteen minutes, so a run that reaches integration while the lease
is held waits that long and then stops, saying that another promotion held the
lease for the whole wait. Before these waits existed the holder failed fast and
the queue drained behind it; now a forge outage longer than fifteen minutes can
stop the runs queued behind the one that is waiting. The trade is deliberate at
one developer, where there is no queue at all — waiting is what stops reviewed
work being recorded as failed — but above one it converts a long outage into
stopped runs on the branch rather than one slow one, and the fix while it lasts
is `yoyo pause` rather than waiting for the windows to run out.

### Tracker export snapshots and abandoned temporary files

No tracker write rewrites the full `.beads/issues.jsonl` under its store lock.
The harness sets `BD_EXPORT_AUTO=false` on its bd calls, even where the project
file enables automatic exports, and this repository's `.beads/config.yaml` sets
`export.auto: false`, so bd run by hand does not export on each write either.
The export is taken by the harness's tracker client instead, at three points:

- **Before a worktree is prepared**, always.
- **When it is due**: admission-trigger readers and `yoyo reconcile` refresh the
  primary snapshot at most once every five minutes, and then only when a file
  of the tracker's database has changed since the published snapshot's export
  began. A store nobody wrote to is not exported again. Where nothing records
  which export the snapshot came from, or no database is found to compare, the
  export is taken.
- **Before a commit that carries it**, always. The repository's pre-commit hook,
  `.beads/hooks/pre-commit`, runs `yoyo tracker export` whenever
  `.beads/issues.jsonl` is staged and stages the fresh copy, so what is
  committed is never older than the tracker. A commit carrying the export is
  refused, with the reason, where there is no `yoyo` on `PATH` or the export
  fails; `git restore --staged .beads/issues.jsonl` leaves the export out of it.
  The harness's own commits never carry the export.

The tracker still has to read the whole store for an export; it does so at these
points rather than on every write. A failed or incomplete export leaves the
previous snapshot intact and is reported by the reader.

`yoyo reconcile`, including the supervisor's maintenance pass, removes bd export
temporaries named `.beads/.~issues.jsonl.<digits>` or
`.beads/.~interactions.jsonl.<digits>` only after their modification time is more
than 24 hours old. The confined snapshot writer's `.beads/.yoyo-write-*.tmp`
temporaries are cleaned by the same rules. It checks open files with `lsof`,
matching device and inode
so a holder using another path or a hard link is still recognized. Open files,
symlinks, unrelated names, and files changed during inspection are kept. If
`lsof` is unavailable, times out, or cannot give a complete answer, nothing is
removed and the pass reports why. bd creates a new temporary exclusively for
each export; it never reopens an abandoned one.

Each pass that removes files records their paths, sizes, and modification times
under `projects/<product-id>/state/tracker-export-cleanups/` in the product's state
directory. The command also names each removal, and `--json` carries it under
`tracker_exports`. The same pass refreshes the export, and an export that runs
out of time fails the pass with its cause first:
`refresh the tracker export: exporting every work item ran 2m0s without
finishing, on a store of 885 MB on disk, while no other process had the store
open, so the tracker itself was too slow: …`, or `… while 2 other processes
had the store open, so it was most likely waiting behind them: …`, followed by
the whole account of the call ([below](#a-tracker-that-does-not-answer-a-listing)).
Nothing about it is retried or counted as done. The developer's sandbox cannot clean the primary checkout;
the harness performs this on its next maintenance pass after moving to the new
build. Calls to bd outside the harness follow the project's tracker file, which here
turns automatic exports off.

### A tracker that does not answer a listing

A listing — `bd list`, which the development manager's docket, the forge
reading on her pass, the claim audit, the admission guard, and `yoyo status`
all make — is bounded at two minutes like every tracker call. bd takes an
exclusive lock on its store for every command, reads included. Writes do not
rewrite the export: the harness sets `BD_EXPORT_AUTO=false`, and this
repository's tracker file sets `export.auto: false`. The harness's own exports
still read the whole store under that lock; it publishes the snapshot beside the
store after bd exits. Calls outside the harness in a project whose tracker file
enables automatic exports can still rewrite the whole export while holding the
lock. A listing
queued behind these commands can be killed at its bound seconds before it would
have answered.
[The diagnosis](diagnoses/yoyodyne-ifd-433-20-tracker-listing-timeouts.md)
records the earlier behavior, when every harness write also exported; the
[snapshot section](#tracker-export-snapshots-and-abandoned-temporary-files)
describes the current behavior.

**A listing its bound killed is asked again, twice**, two seconds and then
eight seconds later. Only a timeout is asked again: bd refusing, or answering
something that does not decode, would say the same thing the next time. A
listing that still fails is refused with how many attempts it made and over how
long — `bd list did not answer within its 2m0s bound on any of 3 attempts over
6m10s: …` — so what reads it says the tracker did not answer rather than that
one listing timed out.

**A tracker call that runs out of time says what it was doing, for whom, and
which limit stopped it.** A call stopped at its own limit reads
`bd show failed with status timed_out and exit code -1: reading work item
yoyodyne-7my for the development manager's recurring pass
development-manager-sweep#804 was stopped after 2m0s, at the 2m0s limit each
tracker call is given; when it was stopped, the tracker's store was held open
by process 4242 (bd export -o .beads/issues.jsonl), running since 2026-10-16
05:41:25 PDT; the tracker's store was 885 MB on disk`; that is the store being
slow, and the process named is what it was waiting on. The holder is read from
`lsof` and its start from `ps` at the moment the call is stopped; where neither
can say, the account says so and why (`which process held the tracker's store
could not be told: lsof could not be run: …`, or `since when could not be read:
ps did not answer: …`), and where nothing had the store open it says that. The
store's size is the size of its database directory on disk at the same moment,
or why it could not be measured.

**Every call that runs out of time is also kept.** The harness's own tracker
client — the one maintenance, the role passes, a conversation's briefing, and
`yoyo status` use — writes
each such call as a file of its own under
`projects/<product-id>/state/tracker-slow-calls/` in the product's state
directory: what it was asked and for whom, when it started, how long it ran,
the limit and any shorter deadline of its caller's, the store's path and size,
and the processes that had the store open, or why either could not be read.
The newest thousand are kept. Read together, they say whether calls run out
of time behind one another or with nothing else holding the store, which is
the tracker itself being slow, and how big the store was each time.
`yoyo tracker slow-calls` reads them together for you: how many there are and
over what time, how many waited behind another process and how many found
none, which callers appear most often and how long their calls ran, and which
kinds of process (`bd list`, `bd export`, `yoyo watch`) held the store while
they waited. It asks the tracker nothing.

**Every tracker call is also logged, for two days.** Each `yoyo` process,
from the moment it loads the product's configuration, appends every tracker
call it makes to a file of its own for each hour under
`projects/<product-id>/state/tracker-calls/`: when it started, whom it was
for, what it asked, how long it waited for its turn and then took, and whether
it was stopped at its limit, with the command the process was started as.

**The harness's tracker calls take turns, in the order they asked.** bd lets
one process into the store at a time, and a bd that finds it taken sleeps and
tries again rather than waiting in line, so with a few calls waiting the one
that has waited longest can lose to newcomers until its limit stops it
([the diagnosis](diagnoses/yoyodyne-ifd-428-126-4-24-slow-listings.md)). So
every harness process takes a ticket under the store's `yoyodyne-writes/turns/`
before it starts bd, and starts it only when no earlier ticket is still held;
at most one of the harness's bd processes is then waiting on bd at a time. A
ticket left by a process that died is removed by the next caller. A call whose
turn does not come within its two minutes is not made, says that the harness's
calls ahead of it did not finish and what held the turn ahead, and is logged
as stopped at its limit. A `bd` someone runs at a terminal, or another program
reading the store, takes no ticket and still meets bd's own lock. The maintenance pass reads it to
count the harness's own calls over an hour by caller, on each measurement of
the store, and to check how long the listings took, on every pass. Calls on a
measurement's copy of the store are not logged, and nor is the export the
pre-commit hook takes, which loads no configuration. A record
that cannot be written is said at the end of the call's own failure, which is
otherwise unchanged. A write that waited out another
write to the same item names what held that item's write lock the same way. A
call its caller gave
less time says `… was stopped after 5s, when its caller's own deadline of 5s ran
out before the 2m0s limit each tracker call is given`; that is the caller not
waiting for the store, and is a defect in the caller rather than a sign of a
slow tracker. Calls are named for a role's recurring pass, a developer run, a
role's conversation, or `yoyo reconcile`. The notes, blockers, and findings the
harness writes on items itself are given the tracker's own limits rather than
five or ten seconds; [the diagnosis](diagnoses/yoyodyne-6u7-tracker-timeouts.md)
found those shorter deadlines behind most of the timeouts reported in October.

**A pass carries on with what it could read and names what it could not.** The
development manager's docket still lists every stoppage; it says that whether
each entry's item is still open could not be read, that this is the harness's
to retry rather than hers to wait on, and that an entry on closed work is closed
by the next `yoyo reconcile`. The forge reading on her pass still compares every
open pull request with its target and reports the ones whose branches are
carried, and its problem on the pass says that none was judged on its item being
closed and that the tracker is read again on the next pass. Nothing about a
listing that did not answer fails a pass. The watching session's own reads of
the queue keep the retry they already had — read again for up to five minutes,
[with the session line saying so](#where-the-harness-stands-the-four-lines) —
and a conversation's calls keep
[theirs](#the-read-a-dispatch-makes-before-there-is-a-run).

**The clean-up is the exception, and says so the first time.** `yoyo reconcile`,
which every maintenance pass runs, needs to know which work items are closed
for two of its steps: checking runs recorded as merged against their target
branch, and closing the docket entries of closed items. It reads the tracker's
closed work once for the sweep and both steps use that reading; a reading that
failed is not kept, so the second step asks again, unless the tracker did not
answer it at all. That listing has already been tried three times, up to two
minutes each, so the second step is told the same failure rather than spending
as long again waiting on the same busy store. A step that still cannot
read it does nothing of what it needed it for, and the sweep ends failed, so
the maintenance pass's record says `read which work items are closed to …`
with the tracker's own words. The pass is raised as a finding only after three
such failures in a row, so the sweep also files a report for the development
manager on the first one, naming what the tracker said, including which
commands held the store. While that report is unhandled, later failures file
nothing more; once she has handled it, the next failure files a new one.
[The diagnosis](diagnoses/yoyodyne-ifd-428-99-11-clean-up-closed-items-read.md)
records the two failures this was written for.

**`yoyo status` says since when.** Every listing the harness's own tracker
client makes writes how it ended to `tracker-listings.json` under the product's
state: the moment the first listing failed after the last one that answered,
how many have failed since, and what the latest said. While listings are
failing, the fourth line carries it under `Waiting on the harness`:

```text
Waiting on the harness (1):
  the tracker has not answered a listing since 2026-09-30 11:13 PDT: 2 listing(s) failed after their retries, the latest at 2026-09-30 11:23 PDT: bd list did not answer within its 2m0s bound on any of 3 attempts over 6m10s: … — the harness's — each listing its time limit killed is asked again, twice, before it is given up on, a pass carries on with what it could read and names what it could not, and the first listing that answers clears this
```

`--json` carries it as an entry of kind `tracker-unanswered`, with the record
under `tracker_listings`. The first listing that answers clears it and records
when, as `answered_at`. It is not the operator's: nothing about a contended
store is a person's to settle while it lasts. A store that goes on refusing for
hours is a different thing, and the item-level remedies above are still where it
shows first.

A supervisor whose forge checks (its GitHub checks) all fail on the system
certificate store, because it was started from a shell that cannot read it, is
said once, as an entry of kind `forge-certificate` (record under
`forge_certificate`) on the attention line and among the dashboard's factory
problems, with the cause and the fix: run `yoyo stop` and `yoyo start` from an
ordinary terminal. It is shown only while the supervisor that failed is the one
running, and the first forge check that finishes cleanly clears it.

**What this does not cover** is a machine that sleeps. The twelve-hour stall
from 21:53 PDT on 2026-09-29 was the laptop's lid being closed on battery, not
the tracker: a recurring pass that was in flight when the machine went to sleep
held the watching session's poll until it ended three and a half hours later,
and the passes behind it ran only in the minute-long maintenance wakes the
machine took overnight. A machine that runs the product unattended has to be
kept awake — on power, with system sleep disabled; on a Mac laptop whose lid is
closed that takes `sudo pmset -a disablesleep 1`, which `caffeinate` does not
do — and nothing the harness does replaces that.

**The watch log says which pass the session is in.** A watching session used
to fire its recurring passes inside its poll, one at a time, so while a pass ran
the session pulled nothing. Until yoyodyne-ifd.433.20 it also wrote nothing: the
log went from its last line before that pass to 09:48 PDT the next morning with
not a word. Now each pass the session begins is a line in `watch.jsonl` as it
starts. Since the fix for one role's pass holding another's (yoyodyne-ifd.428.56)
a session takes its passes beside its poll, so the line says the poll goes on
pulling:

```text
taking the recurring pass of development-manager-sweep since 2026-09-30T04:52:08Z, fired by its schedule; it is taken beside the session's poll, which goes on pulling while it runs
```

A schedule that can only fire inside the poll still does, and its line still
ends "the session fires its passes inside its poll, so it pulls nothing more
until this pass ends".

carried as `recurring_pass` — the task or instance, its role, what fired it,
and when it began. It is a note about what the session is doing inside its
poll rather than a change of the session's state, like a dispatch's wait: the
session line on `yoyo status` and the stall reading still name the session's
own last word, so a session idle over an empty queue that begins a pass is not
read as one choosing work. The session's next line after the pass is the
account of the poll that pass was part of. A pass that runs for hours is
therefore said as the pass, with its start, rather than left as silence; and
since it runs beside the poll it holds only its own role's conversation, so the
session goes on pulling and firing other roles' passes meanwhile.

## When a provider stalls or runs out of budget

A provider invocation is bounded by two separate questions, because one deadline
cannot answer both. Whether it is stuck is answered by activity: the harness
already stamps every event it parses, so a gap of five minutes with no event at
all means nothing is happening, and the invocation is stopped as stalled.
Whether it is worth continuing is answered by a total budget of four hours,
because an agent can stay live and unproductive — retrying, looping, thrashing —
and no liveness signal will ever catch that. An agent that emitted a tool result
seconds ago is demonstrably working, so elapsed time alone never stops it. Both
stops leave the run in flight rather than failing it, exactly as a usage-limit
pause does: the worktree, the branch, the claimed Beads item, and the developer
session are all preserved, and running `yoyo run` on the same item continues
that run — the developer resumes its session, and a stopped review is simply
asked for again without redeveloping the change or spending a repair attempt.
The reason is reported as what it was, a stall or an exhausted budget, and
neither is ever described as the agent having reported a failure, because it
reported nothing. Only a stop with nothing to continue from — no session, no
worktree — ends the run, and it still says the harness stopped the provider.

**The total budget and the wait after a reply hold until the process exits.**
A process that closes both its output streams is still waited for under those
bounds, and reaching either ends its process tree just as it would while the
streams were open. The limit on waiting without output stops applying once both
streams close, because there is no output left to wait for. The process result
records when the streams closed as `OutputClosedAt`, separately from when the process
finished, so a process that closed its output and kept running says so.
These clocks use Go's runtime timers: on systems whose monotonic clock pauses
during machine sleep, their budgets pause too. The recorded start and finish
times are wall time and can include that sleep; a sleeping laptop is waited out.

**A session that has written its final reply has ended its turn, and is never
stopped as stalled.** Both adapters read the provider's own result — Claude
Code's `result`, Codex's terminal — as the end of the turn, and from that line
on the five-minute silence bound no longer applies. A process still running
after it is being kept alive by work the agent started in the background, a
`make test` or `make race` left running, and not by a provider gone quiet. The
harness waits that work out for up to five minutes, with anything it prints
still going into the run's event log, and then ends it. The run's record
(`after_reply`) and the log say which of the two happened: the work finished on
its own, or it was still running at the bound and was ended. While the wait
lasts, `yoyo status` and the dashboard show the run as `reply written, waiting
for background processes: 2m of 5m` instead of `developing`. A developer turn
that ended this way is then sent back once rather than taken as a finished
attempt, without spending a repair attempt; [a turn left running background
work](work.md#a-turn-left-running-background-work) says why and what follows.
Nothing is recorded as a stall, so
the harness does not spend its one resumption of a stalled run on it, and no
decision is asked of the development manager. Until yoyodyne-ifd.435.6 that state was read as silence: on
2026-09-28 run-008b0e25 wrote its final reply at 11:58:33 PDT and was stopped as
a stall five minutes later, over the `make test` and `make race` it had
backgrounded.

Short Git commands keep a deadline of their own rather than a liveness signal,
which is the right bound for a command whose duration is known — known on an
idle machine, that is. A local Git command is given thirty seconds, scaled by
how far the machine's one-minute load average exceeds its cores, read for each
command and capped at ten times: at a load average near forty, a flat thirty
seconds was killing `git worktree list` under two race suites and the provider
processes beside them, and the run that asked failed on the machine rather than
on its work.

One local Git command is budgeted to the work rather than to the command, and it
is the one that does work: `git worktree add` writes the whole tree out, so its
budget is the figure above plus fifty milliseconds for every file in the commit
being checked out, load-scaled like the rest. A checkout bounded by the
command's own figure is what killed three runs of yoyodyne-ifd.441 in three
hours on 2026-09-22, each of them with no Git error at all — the runner's exit
code, and a stderr holding nothing but the checkout's progress meter, one
stopped at 87% of 1099 files — each leaving a half-written registration, holding
a developer slot until the claim audit gave the item back half an hour later,
and one of them spending a recorded re-run on a run no developer ever saw. A
creation that is ended anyway is [a round refused from outside the work](guides/work/running-an-item.md#when-the-reviewer-asks-for-repair): the run's
record says so in one sentence naming the tree and the budget rather than
reprinting the progress, the item is charged neither a round nor the re-run that
started it, and the stoppage is docketed like any other.

Sizing that budget costs one `git ls-tree` the creation did not used to run, and
it cannot become a new way for a creation to die. A count that fails for its own
reasons never stops the creation: the add is budgeted for a stand-in tree of two
thousand files instead, and the run says on standard error that its checkout was
bounded as an uncounted tree — so an operator reading a creation that dies later
knows the bound was a stand-in rather than the tree's own size. A count the
harness itself ended is the one that does stop it, and it stops it in exactly the
class above: a count killed by the load is the same machine-too-busy death as an
add killed by it, refused as a cause outside the work and charged nothing.

**The run is left in flight for half an hour, and then it is settled.** Before
automatic continuation, the scheduler chose only what the tracker called ready,
and a claimed item was not. A stop nobody typed `yoyo run` for therefore left a
run that read as running for good, with no live process behind it and no ending
ever recorded. Each one held a developer slot,
the in-flight guard refused every item beside it as a race, the claim audit left
it alone as a wait, `yoyo reconcile` reported it resumable on every pass, and the
development manager's repair-continue about it was refused for want of a
docketed stoppage, because the run never recorded one. Two runs stood that way
from 2026-09-20 07:20 until somebody asked, a day and a half later. So a sweep
that finds a stopped run nothing has continued for thirty minutes — measured
from the stop, which is the last thing the record wrote — settles it as
[a run whose process vanished](#recovering-interrupted-runs): the item is
blocked with what the sweep observed, the stoppage is docketed, and the slot is
free. Inside the half hour the sweep still reports the run resumable and says
when the grace ends.

**What the settled stoppage is owed is the attempt it was stopped in, and the
docket entry says so.** A silent session itself judges nothing. When a first
developer attempt goes silent before any check or review, nothing has been
returned to the developer, so the entry the development manager reads carries
the fact that decides between her two verbs.
It names the developer session the run stalled in, says the session is preserved
with whatever that attempt had written still in the worktree, and prints
`yoyo triage repair <run-id>` as what continues it. `yoyo triage repair` then
does exactly that: the same run goes on, in the same worktree, branch, and
session, resuming at the point the provider was stopped. It counts no review
round and no repair attempt, because a stall returned no failure for an attempt
to answer — what the item's budget records is the grant the decision spent, and
what the run records is a continuation with no attempt against it, marked as the
stall it carried on. The one condition a repair of a change is held to and this
is not is that the worktree hold a change already: a first attempt stopped early
may never have written anything, and an empty worktree is exactly what the
attempt it is owed starts from.

**A stall at the review is owed the review, not another attempt.** A run whose
developer attempt finished and whose reviewer the harness then stopped — or
whose process went at its checks — with nothing yet handed back to its
developer is settled and docketed the same way, and its entry says the repair
continues it at that step rather than in the developer session. `yoyo triage repair` then puts the run back at the step it
stalled in: the review is asked again (or the checks re-run) on the change the
attempt left, on the same branch and in the same worktree, with no developer
invoked. That continuation counts no repair attempt either, and it is held to
the checks a repair is — the worktree has to be as the harness left it and has
to still hold the change, because that change is what the step judges. Before
2026-09-24 only a stall in the developing phase was continuable, so a stalled
review left a re-run as the only decision, and a re-run discards the branch the
finished attempt produced.
A run already in its repair loop that stalls at its review or checks is not
this: a failure was returned to it, so it is re-entered as a repair.

Until 2026-09-23 the repair was refused for a stoppage like that, for want of a
repair input, which left a re-run as the only decision that could be carried
out — and a re-run then started the item over from the target branch, discarding the
session and whatever the stalled attempt had left uncommitted in the preserved
worktree. `yoyo triage rerun` is still the right verb where the ground has moved
and the work is to be done again; it is no longer the only one available.

**The harness continues a first silent-stream stall itself, once.** A run whose
provider stream went silent during development or review does not wait on her
decision after its first silent session, including when it was already repairing
a failing check or reviewer findings. The interrupted repair keeps its original
input and the attempt already counted; continuing it adds no attempt or grant.
Once the sweep has settled it, its docket entry says the harness stopped the provider and nothing was judged, names the
harness as the next mover, and a watching `yoyo work` session's next pull with
a developer slot free continues it itself — in the same worktree and developer
session, at the phase it stalled in, with no decision recorded and no review round, repair attempt, repair grant, or
re-run spent. The continuation is recorded on the run (a repair continuation
marked `by_harness`, granting nothing) and noted on the item, the entry is
closed in the harness's name, and while it stands `yoyo status` holds the item
as the harness's move rather than as a decision waiting on anybody. The
operator's pause and the intake hold stop it exactly as they stop a recorded
decision's carry-out; a decision she records about the current stoppage first is
carried out instead. A decision already carried out for an earlier stoppage of
the same run does not prevent this continuation. If the watching session restarts
between the silence and the continuation, its replacement reads the run and
docket records and carries on the same run under the same bounds. Maintenance
keeps its checkout and branch while the automatic continuation is outstanding, including when intake or capacity delays
it beyond the retained tail. An interrupted developer's uncommitted work stays
in that checkout; recreating committed files from a branch cannot recover it.
It is held to what her repair of a stall is held to: the
worktree has to be as the harness left it, and a stall at the checks, review,
or a repair already underway must still hold the change. One that fails either is written onto the run
(`stall_continuation_refused`), the item is told, and the stoppage is docketed
again for her. **The harness does this at most once for one run.** A run that
stalls again after the harness carried it on is settled and docketed as before,
and its entry says the harness's continuation is spent and what happens next is
her decision. A provider the harness stopped because it was still working when
its total budget ran out is continued exactly the same way, under the same
bound of one, and the entry and the item's note say it was the budget rather
than a silent session; both are the harness's own stop and judge nothing. A
stop whose cause is inside the work — reviewer findings, a failing check — is
never continued this way. Where the run had been stopped
for a [redeploy](#a-session-draining-to-restart-into-a-deployed-build) and
re-adopted before it stalled, the entry and the item's note say so. Where it
stalled at the phase it was re-adopted at, they say the stall began in the
session that re-adoption resumed; where it stalled later, they say only that
the re-adoption came first. That was the case for the second of the two stalls
this was built on:
[the account of run-008b0e25](diagnoses/yoyodyne-a0s-stall-after-readoption.md)
shows it stalled in the session its re-adoption resumed, after that session had
already written its final reply and was kept alive by background checks it had
started. Until the harness continued first stalls itself (yoyodyne-a0s),
every such stall waited on her decision after the half hour — two runs in two
days, on the unmeetable-item-returns item (yoyodyne-ifd.428.44) and the program
manager pass-and-query item (yoyodyne-ifd.430.13.8), each for a continuation
its own docket entry said cost nothing.

## When a run says more than the harness keeps

There is a third bound beside those two, and it is not a deadline: how much of a
process's output the harness holds in memory. It is 8 MiB, and what it bounds is
the copy — never the process, and never the run. A run that bursts its output
diagnosing something is a run doing its work, and a parity harness that diffs
execution traces is exactly that workload.

Output past the bound is truncated with a marker, and the process carries on to
its own end:

```text
[output truncated at 8388608 bytes; the whole of it is in the event log of run-32e3f059…]
```

The marker follows the rule a cut Slack message already follows: it names the
durable record holding the whole, so nobody reads a cut copy as everything the
process said. For a check and for a provider invocation that record is the run's
own event log, because every line goes into it on the way past — the retained
copy is the diagnostic beside it rather than the original. A command that keeps
no such record says the rest was not retained instead, in those words, rather
than sending you after a file nobody wrote.

The truncation is said out loud in the same event stream `yoyo status --follow`
follows, and it is on the result the record keeps, so it is visible both to
somebody watching and to somebody reading back months later.

This used to end the run. The output bound was a read error, so a verbose run
failed with its provider's own result event never parsed — no cost recorded, no
verdict, and a claimed work item left sitting behind a process that was not
coming back. `run-32e3f059` died that way on 2026-09-03, with zero dollars
recorded and six hours of silence after it. Keeping traces in files was the
workaround; nothing needs it now.

### One line that is too long

There is a second bound underneath that one: how much of a single line the
harness holds, which is 1 MiB. It exists because output is read a line at a time
and a line has to be complete before anything can be done with it, and it is hit
by different output than the 8 MiB total — a provider stream puts one tool result
on one line, so a single large file read can reach it while the invocation as a
whole is nowhere near verbose.

It follows the same rule. The line is cut and the rest is drained so the
process is never blocked writing it. Of standard error, the last 2560 bytes
are also kept, redacted, in the process result, so a failed session's finding
can say how its error ended. The cut line ends with a marker:

```text
…[line truncated at 1048576 bytes; 3407872 further bytes omitted from this line]
```

The marker names no record holding the whole line. Unlike the 8 MiB bound,
which cuts a copy while every line still reaches the event log, this one drops
what it cuts, apart from that kept ending of standard error. What follows the long line
is read normally.

For a provider stream a cut line is no longer an envelope, so nothing is read off
it: it is recorded as a `truncated_stream_line` anomaly in the run's event log
and the stream carries on to its own result. A stream the harness genuinely
cannot read still fails the run with a decode error, which is why the runner
marks the line rather than leaving that to be guessed from the failure. If the
line that was cut happened to be the invocation's terminal, the invocation ends
without one and is answered the way any other lost terminal is — the anomaly in
the log is what says why it is missing.

This used to end the run too, in the harder way: the process was killed on the
spot with `token too long`, so the work in the worktree and the invocation's cost
went with it.

## A change too large for the reviewer to be shown

The reviewer is shown a copy of the change with three limits, which the project
sets under `review_limits`: by default 256 KiB of diff for the whole change, 64
KiB for one new file, and 200 new files
([configuration](guides/configuration/runs.md#how-large-a-change-the-reviewer-is-shown)
says how, and within what bounds). Every source and test file has to fit in that
copy whole, because a review cannot approve a file it was not shown; test data
and generated files are not held to the limits. The developer is told the
project's limits when its run starts, beside the execution record it must hand
over, and they are the same numbers the size check and the reviewer's copy use.
A run never has limits of its own: a change to them applies to runs that start
after it lands, and a run the size check stopped can then be run again under
the new limits.

Before any check runs, the harness measures the change the way the reviewer's
copy is rendered (`internal/orchestrator/reviewbound.go`). The first time a
run's change would keep a source or test file out, the change goes back to its
developer with each file kept out, its size, and the limit it was compared
against. That spends one repair attempt, as a failed check does, and nothing is
checked or reviewed first. A change can often be made to fit — a generated or
vendored file left out, a large fixture recorded as test data, a smaller edit —
and the developer may also say that it cannot be made smaller.

A second refusal on the same run stops it for the development manager: nothing
is checked, no review round is spent, the branch and worktree are kept, and the
item is blocked with each file, its size, and the limit, which her list of
stopped runs carries too. Most often she splits the item. A first refusal that
finds the run's repair attempts already spent stops the run the same way.
`yoyo status` reads a run that was handed the refusal as one whose developer is
making the change fit, and the run's record keeps the refusal under
`review_bound_refusal` while it is outstanding, and `review_bound_returned`
once it has been handed back. [The ruling on the reviewer's size
limits](decisions/review-size-limits.md) says why.

## What a check stage may cost, and where the whole suite runs

A run's checks are bounded twice, and the two bounds answer different
questions. `execution.check_timeout` is what one check may spend, thirty
minutes by default. `execution.check_stage_timeout` is what the whole list may
spend, from the first check starting to the last one ending — thirty minutes
by default, and in minutes on purpose. That figure is for an idle machine: the
bound in force is it scaled for the machine's one-minute load average exactly
as a local Git command's budget is, multiplied by how far the load is above the
number of cores and capped at ten times, read again as each check begins and
never lowered. [What a whole check stage may
cost](guides/configuration/runs.md#what-a-whole-check-stage-may-cost) says why. The second exists because the first says
nothing about the list: on 2026-09-19 a run on this repository sat in its
checks for over two hours under load, every check inside its own budget and
`make race` alone past ninety minutes, holding a developer seat and the watch
session's drain for the whole of it. Twenty-one timing-flake reports in the
same fortnight were the same suite failing under the load it was creating.

**A stage that reaches its bound ends the run as a stoppage**, `timed_out`,
with the change preserved and no repair attempt spent — a stage the bound
stopped never judged the change, so there is nothing to hand a developer. It is
recorded on the run as a stop from outside the work, of cause
`check-stage-bound`, and counts toward nothing: not the intake brake, and not
the item's review rounds, repair grant, or re-run. The reason names the bound,
the configured figure and the load that scaled it, the check the bound stopped
and how long it had run, what the stage had spent across how many checks, and
what moves it — here on a machine at three times its cores:

```text
the check stage reached its 1h30m0s execution.check_stage_timeout bound (the configured 30m0s scaled for a one-minute load average of 48.0 on 16 cores) during make race, which had run for 1h12m0s from when it started; the stage had spent 1h30m0s across 3 check(s) (checks narrowed to: the whole module (the repository root is not a Go module)); narrow the checks each run must pass to what the change touches with $YOYODYNE_CHANGED_GO_PACKAGES, move the whole suite to landing_checks, or raise the bound
```

It is a different stoppage from a check reaching its own limit, and it is
worded as one, because raising `check_timeout` does nothing for a check the
stage stopped. Both leave the branch and the worktree where they were.

**A check's own limit scales by the same rule.** `check_timeout` is scaled for
the same load reading, with the same ten-times ceiling, and is never above the
stage's scaled bound. A check that reaches it is unfinished — neither passed
nor failed — and the run stops as one stopped from outside the work, of cause
`check-time-limit`, with the change preserved, nothing handed to the developer,
and nothing at the gate: a pass recorded earlier is cleared, so an unfinished
check can never let the change through. The reason names the check, its
configured and scaled limits and the load, the attempt and commit it was
judging, and what it has spent of its allowance.

**The harness continues a stage the bound stopped, at its checks, by itself.**
What stops a stage at its bound is nearly always the machine — three runs' race
suites beside each other — rather than the change, and until
yoyodyne-ifd.429.25 the only thing that fired for one was a re-run from the
target branch: repair was refused because nothing was handed back, resumption
covers only approved changes, and the claim audit gave the item back half an
hour later to a fresh run that redid the development while the finished change
sat on its branch. Now the stopped run is docketed as it ends, and the watching
session's pull continues it itself — no development manager decision — on the
first pull where a developer slot is free, ahead of fresh work at equal or
lower priority. Machine load does not gate a continuation, just as it does
not gate fresh work. The run is made live again at its checks, on the same
branch and in the same worktree, and the checks are re-run
on the change it already has; no developer is invoked, and no review round,
repair grant, or re-run is spent. It is held to the conditions a repair is: the
worktree has to be as the harness left it and still hold the change, and the
item has to be one a run may continue on. The operator's pause and the intake
hold stop it exactly as they stop a recorded decision's carry-out. The claim
audit leaves such an item's claim alone. After 30 minutes from the durable
record of the run ending, any remaining gate and what clears it are noted on
the item. Restarting the watcher does not reset that wait or repeat the same
note. Intake holds, the spending pause, capacity, item eligibility, and the
worktree checks still apply; elapsed waiting never counts a check as passed.

The checkout and branch are kept for that outstanding continuation, even after
the run falls outside the maintenance sweep's retained tail. If the checkout
is already missing, continuation can restore it from the surviving recorded
branch at the completed commit the harness recorded. Ownership and the recovered
revision are verified; verification credit is cleared durably before writing.
The same run, developer session, and consumed budgets continue at the checks.
A restart verifies an unfinished restoration before continuing it. Conflicting
paths, missing or changed branches, unverifiable state, and separately captured
uncommitted work refuse restoration and return the stoppage to the development
manager without spending a continuation. Missing uncommitted work is never
claimed recovered.

The docket entry and the run's line in the channel say it in one sentence:

```text
the check stage was stopped by load at its execution.check_stage_timeout bound, not by the change: nothing was judged and nothing was handed back to the developer; the harness continues it itself, re-running the checks on the change the run already has, on the same branch and worktree, at the next pull with a developer slot free, ahead of fresh work at equal or lower priority, without waiting on machine load; after 30 minutes waiting, the item names any remaining gate and what clears it — no developer is invoked and no review round, repair grant, or re-run is spent (rerun 1 of 2 on this candidate)
```

and the entry's next mover is the harness. The continuation is recorded on the
run (`check_stage_continuations`) and noted on the item, and the entry is closed
in the harness's name. A check stopped at its own limit is run again the same
way. **The reruns are bounded, because load cannot prove the change did not make
the check hang.** On one candidate — one attempt at one commit — the checks are
run again at most twice, and a check may spend at most three times its limit, as
it stood when it first stopped, across its first run and its reruns; a rerun is
given no more of its limit than that allowance has left. Both bounds are shared
by every path: the stage's bound and the check's own limit, the harness's own
continuation and a repair the development manager decides. Each rerun is written
on the run (`check_stage_continuations`, with its candidate, limit, time spent,
and allowance) before it starts, so neither a restart nor a redeploy nor a
change of path resets them, and a longer limit under load adds no reruns. Once
either bound is spent the entry says the check did not finish and what kept it
from finishing is unresolved, the change, branch, worktree, and developer
session are kept, and the stoppage is the development manager's; a decided
repair that would run the check again on that candidate is refused as
`check-reruns-spent`, leaving a re-run of the item, which starts a new
candidate, or parking it. A new candidate starts the bounds again. A check that
exits with a failure is never run again by any of this. So is one whose
worktree somebody has been in, or whose change is gone: the refusal is written
onto the run (`check_stage_continuation_refused`), the item is told, and the
stoppage is docketed again for her, and the harness does not ask again.

**While the checks run, the bound is what `yoyo status` shows.** A run in its
checks says where the stage stands in place of the bare phase — how much of the
bound it has spent, with the configured figure and the load beside a bound the
load raised, and which check it is on:

```text
Running (2 developer runs):
  yoyodyne-ifd.389 (Timing-bound tests do not fail the gate under machine load) — checks: 14m of 30m, on make race, 1h02m elapsed, $4.10 so far
  yoyodyne-ifd.432.13 (…) — checks: 41m of 90m (30m configured, scaled for a one-minute load average of 48.0 on 16 cores), on make race, 1h20m elapsed, $6.75 so far
```

`yoyo status <beads-id>` prints the same line under a run that is in its checks
or that the bound stopped, and the item's notes carry `Check stage: 14m0s of
the 30m0s execution.check_stage_timeout bound` above the per-check lines, with
what the gate was narrowed to. The run's Slack thread says what the stage spent
of its bound when the checks pass, so the thread reads "checks passed in 14m0s
of the 30m0s bound" rather than only "passed".

**Where the whole suite runs is once per merge candidate, and can be once per
landing.** The stage fits its bound by running the expensive suite narrowed
per attempt and whole once the change is approved. Every check is handed
`YOYODYNE_CHANGED_GO_PACKAGES`, the Go packages the change touches, and a check
written to read it — `make race
CHANGED_GO_PACKAGES="${YOYODYNE_CHANGED_GO_PACKAGES-./...}"` here, with the
shell's unset-only default so the same line tests the whole module wherever the
harness did not set the variable — runs over those alone before review. Once
the reviewer approves, the same checks run again over the merge candidate told
`./...`, and a change is promoted only on that whole pass; the item's notes say
`the whole module (the merge candidate is checked whole before it is promoted);
before review:` and what the gate was narrowed to.
`landing_checks`, where a project names them, run whole once per landing on
the target branch: after a run has integrated, closed its item, and removed its worktree,
the harness cuts a detached checkout of the integrated commit under the
worktree root, runs the list there, and removes the checkout. The landing has
a budget of its own, `execution.landing_check_timeout` (two hours by default,
per check, with no stage bound over the list), because what is moved there is
the suite the gate's stage bound cannot hold. The run is over before they
start, so they hold no seat, no claim, and no place in the run queue, and the
next developer run starts beside them; what they do hold is the process that
ran the landing — `yoyo run` reports only once they end, a `yoyo work` drain or
`--limit` returns only once every run it started has landed, and a deploy's
restart waits them out with the runs — for up to the budget times the number
of landing checks, plus any wait for its turn. The landing checkout compiles
against the repository's shared build cache, the one under the common Git
directory every run's worktree uses, rather than a cold cache of its own.

**Landings on one target branch run one at a time.** A second landing does not
start beside the first: landings queue on a lease per target branch — an
advisory file lock beside the branch's promotion lease, dropped by the
operating system when its holder dies, and separate from it, so a landing
holds nobody out of integration. Without it, two runs landing back to back
would run two whole race suites at once beside the next runs' gates, which is
the load the suite was moved to the landing to escape. A landing that
finds another running records when it began waiting before it waits, and its
checkout is not cut until the first landing's is removed. While it waits,
`yoyo status` says so under the run, where it would otherwise say the checks
are running:

```text
  landing checks waiting over 3d3d367a1b2c behind another landing on main, since 2026-09-19T14:02:10Z
```

The wait is bounded by what the landing ahead may take — the budget times the
number of landing checks, and a fifteen-minute margin for its checkout —
and a landing that waits it out runs nothing and is unverified, saying which
queue it waited on. The bound covers one landing ahead: a third landing queued
behind two that each run their whole budget waits it out and is unverified,
which is the case to look for when several land back to back. A landing that did wait says how long beside its result.
What the landing made of the commit is recorded on the run and said on the
item and in the thread:

```text
green landing: 1 landing check passed over 3d3d367a1b2c in 18m
green landing: 1 landing check passed over 3d3d367a1b2c in 18m, after waiting 12m behind another landing on main
red landing: make race exited 1 over 3d3d367a1b2c; filed as yoyodyne-ifd.402
unverified landing: the landing checks did not run to the end over 3d3d367a1b2c (make race ran for 2h0m0s from when it started and was stopped at its own 2h0m0s execution.landing_check_timeout limit, and judged nothing)
unverified landing: the landing checks did not run to the end over 3d3d367a1b2c (the landing checks never started: wait to land on main: another landing held the lease for the whole 2h15m0s wait)
```

A landing check stopped at its budget judged nothing, exactly as a gate check
the harness stops on time judged nothing, so the landing is unverified rather
than red and files nothing: the record and the channel say which check was
stopped and at what budget, and raising `landing_check_timeout` is the remedy.

**A red landing files its own item and blocks nothing.** The run that landed
the change passed its gate and was approved, so the run stays succeeded and its
item stays closed. What the harness does is admit a bug at priority 0 — the
front of the queue — naming the target branch, the commit, the failing check,
and the run and the item that landed it, with the check's bounded output in
the item's notes, under the goal the landed item served, because every run
after it is cut from that commit. A branch that stays red is one such item:
a later red landing of the same check finds it open, notes the later commit on
it, and files nothing. The red landing reaches the channel as a warning naming
the item it filed; a green one stays in the thread; an unverified one reaches
the channel too, because a landing nobody verified reads as green to anybody
who was not told.

**A process that dies inside the landing checks is settled by the sweep.** It
leaves a run that is over with a landing the record says is still running, and
the checkout the checks ran in — `landing-<run>` under the worktree root —
still registered. Such a run owes a step, so `yoyo reconcile` takes it up:
where the process is really gone (a live one still holds the run's lease and is
left alone) the landing is settled as unverified, saying the process died —
and, for one that was still waiting its turn behind another landing, that it
died waiting before its checks started — and the checkout is removed. A checkout the sweep could not remove is named on the
run for somebody to remove by hand. A run killed inside its per-run checks is
settled the same way: the sweep closes the stage as interrupted, naming the
check it was on, so `yoyo status` stops saying the checks are running under a
run that has ended.

[What a whole check stage may cost](guides/configuration/runs.md#what-a-whole-check-stage-may-cost)
and [where the whole suite runs](guides/configuration/runs.md#where-the-whole-suite-runs)
in the configuration guide are the settings and the arithmetic.

## A session draining to restart into a deployed build

A watching `yoyo work` session runs the binary it was started from, so when you
install or rebuild `yoyo` over it, the session restarts itself into the new
build — [how work flows](work.md#letting-the-harness-choose-the-work) says why
nothing outside the process can. It begins its move as soon as a newer build is
installed, with no least time between moves, and moves onto the newest build
installed when it restarts. The session looks for a newer build at the top of every pull and
also on a timer of its own, about once a minute, so a pull held up for minutes
by a slow tracker does not hold the move back: the drain is dated from the
moment the timer found the move due, and the pull it found it in starts
nothing more. Between the move falling due and restarting, the
session is **draining**, and it is worth being exact about what that does and
does not stop, because on 2026-09-19 it stopped everything: at 07:35Z the
session logged that it was restarting, then did nothing for over two hours
while the one run it hosted sat in `make race` under load — no pull into the
second seat, no recurring task, two hourly passes missed, and the operator
learned by looking.

**A drain stops nothing but the wait on the runs it hosts.** A draining session
still polls, still pulls ready work into any free seat, still puts stopped work
in front of the development manager, and still fires every recurring task as
its cadence comes due for as long as it hosts a run. Once it hosts none it
starts no new pass, since a pass begun then would only hold the restart; the
session that comes back takes it. The one thing it declines is a pull made with the bound less
than one poll away, which would start a run only to stop it — a development
manager's decision it would otherwise carry out included, which the session
that comes back carries out instead; that pull is skipped, and the skip is said in the watch log and in `yoyo status` — which
names it as the session restarting, not as an idle session over a queue with
work in it — rather than looking like a poll that found nothing.

**A drain does not wait on a start nobody is working.** A start of the
session's that has had no run in progress on record for two minutes or more —
a dispatch the tracker has kept waiting before it could reserve its run, or one
whose run has already ended while its process has not come back — holds no
run's lease and has no worker in a developer slot. Whenever the session is
draining, before the bound or after it, it stops such a start and no longer
counts it as a run it hosts, so the restart comes as soon as the rest of what
it hosts allows. The watch log says which items it stopped waiting on, and the
schedule names them as `unworked`. A start that never reserved a run has
nothing to keep, and its item is chosen again by the session that comes back;
a run already on record keeps its record, branch, worktree and change. A run
waiting on GitHub's checks or on other work is still a run in progress on
record and is handled as below.

**The drain is bounded.** It restarts the moment it hosts no run and no recurring
pass is taking its turns, and otherwise
waits at most `execution.redeploy_drain_limit` — fifteen minutes by default,
minutes rather than hours on purpose. Past that it restarts anyway, and at
once: in the same step that stops the runs it hosts, before any further pull
or recurring pass. A run it has stopped is not a run it hosts, because its
process is gone; the session waits only the seconds each stopped run takes to
record its stop, up to two minutes for one that never reports back, which is
then named in the restart's line and left to its own record. A recurring pass
still taking its turns is stopped in the same step and waited for only while it
records how it was stopped — unless one of its document landing runs is
still going, which is waited for first. Only a run at its promotion, a run with
a check running, a document landing run, or a check stage a moment from
recording its verdict is still hosted past the bound — and, while a promotion
or a document landing is still being waited out, a run at its developer
attempt, as the point on promotions below says:

- Each run it still hosts at its developer attempt, its checks, or its review is
  stopped where it is and **preserved whole** — worktree, branch, claim,
  developer session where the provider had reported one, repair attempts,
  relaunches, review rounds, every counter. The item's note says in plain words
  that the run is waiting to resume on the new build and from which step, and
  that no repair attempt or re-run is spent on it.
  The run's record carries a `redeploy_stop` naming the phase, the bound, and
  the session that stopped it; the work item gets a note saying the run was
  paused for a redeploy, not failed.
- The session that comes back **re-adopts** each of them at its first pull,
  ahead of anything new and into the seat the run already holds, and continues
  it from the recorded phase: a developer attempt resumes in the same session,
  or, where the provider had not yet reported one when the run was stopped, in a
  new developer session in the same worktree with what the attempt had written
  kept, and a run stopped at its checks or its review re-earns the gate from the
  checks — where it was stopped at its checks, keeping the checks that had
  already passed on the same change, as the next point but one says. Its selection reason says it was handed over rather than chosen. A
  re-adoption the pipeline could not take at that moment — a lease another
  process held, a tracker that did not answer — is made again at the next
  pull for as long as the run's record carries its stop, reported on one line
  of the pass with the count of tries, and counts toward nothing. A run whose
  item was made to wait on unfinished work while it was down is not tried at
  every pull: the first dispatch that finds the item waiting takes the run under
  its lease and records a dependency wait on it at the phase it was stopped at,
  so it gives back its seat and is continued, like any other dependency wait,
  at the first pull after that work closes. A run another process holds is left
  to that process, and so is a run interrupted inside its integration or with
  its promotion recorded, which reconciliation settles instead.
  `yoyo run <beads-id>` continues one the same way if no session does, and
  `yoyo reconcile` leaves it alone as a run its own pipeline can continue.
  The session that stopped a run never re-adopts it, and a draining session
  re-adopts nothing: while it waits out a promotion past the bound, a run it
  stopped at its checks or its review stays stopped, holding its seat, rather
  than being resumed only for the next look to stop it again.
- A run at its promotion is waited out: it holds the target branch's
  lease, and a promotion cancelled part-way is the one boundary durable state
  cannot describe, so the session waits it out past the bound and restarts
  after it. The wait is the session's ordinary loop and not a silence — the
  pull is still opened every poll and every recurring task still fires on its
  cadence. Because the restart is not coming sooner whatever else is stopped,
  the session goes on filling its free developer slots meanwhile, decided
  repairs and continuations first as ever, and leaves each run at its developer
  attempt going, the ones it starts then included; a run at its checks or its
  review is still stopped, so nothing left going reaches a promotion of its
  own. The same holds while a document landing run is waited out. Once nothing
  of the kind is left, every run at its developer attempt is stopped and
  preserved for the session that comes back, which continues it in the same
  developer session; one started moments before, with no developer session
  recorded yet, is given up to two minutes to record one rather than being
  cancelled. A forge outage can hold a promotion for hours, and those hours
  cost the scheduler the seat the promotion holds and no other — until thirty
  minutes past the session's limit for winding down, when the supervisor
  restarts it onto the new build whatever it is still waiting out (below).
- A run with a check running is left to finish that check, and only that
  check, so a check that ends within the wait is not started over on the new
  build, unless another developer slot is sitting empty meanwhile (below). The session asks the run
  to stop before its next check, and the run stops there by itself — between
  two checks, or once its last check has passed — at its checks, preserved like
  any stopped run. The wait is bounded by the running check's own configured
  limit, `execution.check_timeout`, or the shorter limit the check was given,
  plus five minutes for a check stopped at that limit to be recorded; a run
  still at that check past then is stopped. And no wait on a running check, in
  a run or in a merge queue, lasts more than ten minutes past the drain bound:
  a check still going then is stopped and runs again on the new build, because
  nothing is pulled into a free seat while the session waits, and a check limit
  of an hour would leave every seat the drain emptied empty for that hour.
  While the session waits on a running check, its other runs are not stopped
  yet: the restart cannot come before the check ends, so a run stopped then
  would only sit idle in its seat. They go on working, the session's line
  says how many, and they are stopped and preserved together the first time no
  check is left to wait for, with the restart a few seconds after. So
  the scheduler is on a deployed build within `execution.redeploy_drain_limit`
  and ten minutes of its move falling due, except while a promotion or a document landing
  run is waited out, which the session's line names with since when, for at most thirty minutes past its limit before the supervisor restarts it. Load can scale a check's limit, and
  the check stage's `execution.check_stage_timeout`, to hours, and neither is
  waited for in full: a check the load has let run past its configured limit
  is stopped there and runs again in the session that comes back. A run
  waiting for a heavy check's place, or between two checks, has nothing
  running and is stopped at the bound. However many builds are deployed while
  the check runs, it runs once, unless it is still running ten minutes past
  the bound. Each check that passed before the
  stop keeps its result: the session that comes back runs only the checks that
  had not finished, and only when the change is exactly the one they passed on
  — same content, same commit, same repair attempt. A changed change runs every
  check again. The work item gets a note when the run stops and another when
  it is picked back up, naming the check the restart waited for, the checks
  that kept their results, any check cut short and started over, and the
  checks that had not started before the stop; the run's outcome notes mark
  each kept check. A check that said it could not run is not kept, and runs again.
  A check that failed is not a stop: the run goes on to the repair it is owed,
  and the next look stops it there. A stage that has already finished
  gets up to a minute's grace to record its verdict and move the run on to its
  review or a repair; the next look stops it there. This brief wait uses the
  ordinary loop too, so pulls and recurring tasks continue.

  The wait for a running check, in a run or in a merge queue candidate (next
  point), is given up as soon as another developer slot is sitting empty with
  work for it: a free slot while work waits for it and neither the intake hold
  nor the operator's pause stops it starting, or a slot still held by a run
  already stopped for this restart. The work a free slot counts for is ready
  work in the queue, or work on a change a run already wrote: a re-run or
  repair the development manager decided, or a run waiting on GitHub's checks
  or on other work that is now due to be continued. Past the bound, with nothing but checks
  to wait for, the old build starts nothing new, so while it waits on a check
  no other slot can be filled, and a check's limit can be most of an hour. So
  the session stops the run part-way through its check instead, preserved at
  its checks like any stopped run, stops the queue pass part-way through its
  candidate's checks, and restarts at the next look; the session that comes
  back fills the empty slot, runs a stopped run's check again from its start,
  keeping the results of the checks the run had already passed, and runs a
  queue candidate's checks again whole. The session's line says which runs'
  and queues' checks were stopped and why. A free slot with nothing waiting
  for it does not count. While the restart waits past the bound, the
  session's line names what it is waiting for: each run finishing a check, by
  run and check, and how many runs are landing on the target branch, landing a
  document, not yet at a step they can be continued from, or stopped and still
  recording how far they got. Nor is a check stopped while a promotion or a document
  landing is still going, or a hosted run is not yet at a phase it can be
  stopped at: the restart could not follow, so stopping the check would gain
  nothing, and the free slot is filled by the old build instead, as the point
  on promotions says.
- A merge queue pass whose candidate's checks are running is let finish
  them, each check up to its configured `execution.check_timeout`, and then
  stopped. Each of a candidate's checks is recorded as it passes, so a stage
  stopped part-way keeps the checks that had already passed: the session that
  comes back runs only the others, the one cut off included, as long as the
  candidate's commit and its list of checks are unchanged. The check cut off is
  recorded on the candidate as cut off by the restart, not as a failure, and
  nothing is charged to the change for it. Where the record of the stopped
  attempt cannot say which checks passed on that same candidate, every check
  runs again and the candidate's record says why. Before the session that
  comes back runs the checks again, it fetches the target branch: where the
  target has moved since the candidate was built, as when a merge landed on
  GitHub while the checks were stopped, it builds a new candidate on the
  target as it stands and checks that instead, rather than finishing the old
  candidate's checks only to rebuild it afterwards. The queue's pass record
  says which of the two it did, where it read the target, and why. Past the
  bound no queue pass
  starts, and none starts a check stage or a review. The exception to the wait
  is a developer slot sitting empty with work for it, as the point above says:
  then the pass is stopped part-way at once, keeping what had passed as
  described. Every other pass is left to end the step it is in — reading where
  the target stands, building a candidate, asking the forge about a merge — and
  is stopped only if it is still going thirty seconds into the restart. A pass
  its session stops part-way is recorded as waiting on the next pass, never as
  a stop of the queue: what the cut-off step failed on, such as reading where
  `main` stands, says nothing about the queue, and the next pass carries on
  from the records. The session's line names the queue, the candidate's
  generation, the check, and until when.
- A document landing run — a confirmed document a role wrote, landed through
  its reviewed run — is never stopped by the session for a restart, at any
  step: its checks, its review, or its promotion, until thirty minutes past the
  session's limit for winding down, when the supervisor restarts the session
  whatever it is still waiting out. It is short and bounded by its own checks' and
  review's limits, so the session waits for it, whether it hosts the run itself
  or one of its recurring passes started it, and restarts once it has ended.
  Past the bound no new one starts: the session's own pull starts none, and a
  recurring pass whose role confirms a document then leaves it waiting, with no
  run started, for the session that comes back, whose first pull lands it. The
  role is told once, and the document does not need writing again.
- A run that has already landed and is running its
  [landing checks](guides/configuration/runs.md#where-the-whole-suite-runs) is stopped at
  the bound too. The run is over and its item settled, so nothing is preserved
  for re-adoption: the stopped check judged nothing, the landing is recorded as
  unverified with its reason naming the redeploy, and nothing is filed. The
  landing budget allows hours a check, which is exactly the wait the bound
  refuses.
- A recurring pass falling due during the drain is not skipped. One due while
  the session still hosts a run — a promotion or a check stage waited out
  included — is made then, and one due once it hosts none is made by the
  session that comes back at its first pull, because the cadence is claimed
  durably and the restart takes a minute. A pass already taking its turns is
  waited out like a run until the bound, and past it for as long as a
  document landing run it started is going. A pass still
  taking its turns when the session restarts past the bound is stopped rather
  than holding the restart, and is not recorded as failed: a restart is not a
  limit on the pass's work. Where an earlier turn of it gave its closing
  account, the pass keeps that account, recorded as partial; where none had,
  it is recorded as a missed pass. Either way `yoyo sweeps` says it was stopped
  part-way for a restart into a new build, the pass does not count toward the
  repeated-failure finding, a program manager's event cursor stays where it
  was, and the task is due again at once, so the session that comes back tries
  the pass again at its first pull rather than a whole interval later, telling
  it of any writes the stopped pass already saved.
- A run the bound stops **before it recorded anything a continuation could pick
  up** — at its checks or its review with no developer session, or at a step
  nothing can re-enter (a developer attempt with no session is not one of
  these: it is kept and resumes in a new session) — is not held with a marker nothing can act
  on. It is recorded as cancelled, with its branch and worktree preserved and
  its reason naming the redeploy, exactly as a run a killed process leaves:
  `yoyo status --failed` lists it, the item's note says why, and the item stays
  claimed until `yoyo triage rerun` starts it over or somebody releases it.
  Nothing is ever silently held.

What a stopped run loses is the minutes its current phase had spent: a
developer attempt resumes in the session it was making, and a review is asked
for again. No check is started over unless it is still running ten minutes past
the bound: the running one finishes first, and only the checks that had not
run are run when the run is re-adopted. The exception is a developer slot
sitting empty with work for it, when the running check is stopped part-way and
runs again from its start on the new build, so that slot is filled within a
poll of the bound rather than after the check's own limit. The bound stops a
developer attempt and a review, except a developer attempt while a promotion or
a document landing is still going; a promotion and a document landing run are
waited out past it, and a running check is waited out unless a slot sits empty
with work for it. An already-finished check
stage gets up to a minute's grace to record its verdict and move to the next
phase, where the next look stops the run. Set the bound longer if that trade
is wrong for your project, and never to nothing — the configuration refuses
a drain with no bound.

**`yoyo status` names the drain throughout.** The session's line says it is
draining, since when, under what bound, and until when, on every transition it
writes while the drain lasts; once the bound has run out, or a pull has been
declined for being within a poll of it, the not-startable line names the
restart as its own state — whose move is nobody's, because the session comes
back on its own — rather than reporting an idle session or no session, either
of which would send you to start one that is already on its way back. While
the session is waiting past the bound for a check running in a run it hosts,
its line names each such run, the check, and the latest moment that check can
run to under its own limit or the ten minutes past the bound, whichever comes
first, every moment in the machine's local time with the zone named, and the not-startable line reads the session as
restarting until two minutes past that moment; it is said again whenever the
runs it waits on change, and every ten minutes while they do not. While it is
waiting for a document landing run, its line says how many, and is said again
the same way. The session itself never stops a run at its promotion: it holds
the target branch's lease, and the session waits it out and restarts the moment
it ends. That wait lasts at most thirty minutes past the session's limit for
winding down: past that the supervisor restarts the session onto the new build
whatever it is still waiting out, the run keeps its record, branch, worktree
and change, and reconciliation against the remote settles a promotion cut off
part-way. While the session waits, its line says how many runs it
is waiting out at their promotion and since when, and the not-startable line
names the restart that way, dated from when that wait began. The session says
it again every ten minutes while the wait lasts, so a promotion still being
waited out is not reported as a problem before the supervisor restarts the
session thirty minutes past its limit; a line saying so that has gone thirty
minutes without being said again is a session that died waiting. A session
giving an already-finished check stage its brief grace to record its verdict
writes nothing while that wait is unchanged. The session's limit for winding
down is the end of its bound, or, where it said it was waiting past the bound
for checks already running, the latest moment those checks can run to. A merge
queue candidate goes on from one check to the next while the session waits on
it, so where the session said it was waiting on one, its limit is the latest
moment it waits on that candidate — ten minutes past the bound — rather than the
end of the check the candidate was running when the session said so. Being
past that limit reads as the session on its way back for three minutes. A
session still winding down after that, and not saying it is waiting out a
promotion or a document landing run, has stopped restarting — stuck, or killed
while it waited — and is reported as a factory problem rather than as a session
on its way back: `yoyo status`, the dashboard's **Problems** section,
and the channel's heartbeat name the session, say since when and for how long
it has been past its limit, and say that the supervisor restarts it once it is
five minutes past that limit, whose move is the harness's. A session still
saying it is waiting out a promotion or a document landing run is not reported
this way, and the supervisor restarts it all the same once it is thirty minutes
past its limit, saying in its log what the session was still waiting out. The supervisor's
restart takes up the deployed build with the runs it stopped picked up by the
session that comes back
([moving onto a deployed build](#starting-the-product-and-stopping-it)). It is
said even when every developer slot reads as taken, because the runs it
stopped keep their seats. The stop
recorded as a restart reads that way for two minutes, which is the minute the
re-execution is given plus slack: a new build that dies in its own startup
after the exec writes nothing, and past that it reads as the ending it was —
no session running, and yours to start. The pass's own report, when the
session returns, says the same: when the deploy was found, the bound, which
runs it stopped and preserved, and any landing checks it interrupted.

A watch record waiting past the bound for running checks carries `checking`,
the number of runs, `checks_until`, the latest deadline, and `check_waits`,
each run with its check and deadline; one waiting for document landing runs
carries `publishing`. The restart's report lists the runs whose check was let
finish under `checks_waited`. Older records name whole check stages waited out
the same way, with no `check_waits`, and are read the same way.

## Recovering interrupted runs

A process that is killed mid-run leaves durable state describing where it got
to. `yoyo reconcile` settles what it left behind, and then converges your local
state onto what the forge has:

```sh
./bin/yoyo reconcile --json
```

**Run it from wherever you are standing, the preserved worktree included.**
Recovery and inspection happen inside the worktree a failed run left behind,
and a project whose `.yoyodyne` is checked in gives that worktree a copy of the
configuration — so every verb here, run from inside it, used to resolve the
repository to the worktree itself, a directory under `execution.worktree_root`,
and refuse with `repository and worktree roots must not contain one another`
(reported twice on 2026-08-19 and fixed in `yoyodyne-ifd.335`). Now `yoyo
reconcile`, `yoyo cost`, `yoyo directive`, `yoyo pause`, `yoyo resume`, `yoyo
run`, `yoyo review`, and `yoyo chat` run from inside a worktree the harness
manages address the checkout that worktree was added from — the primary
checkout, which is what every one of them means by "the repository" — exactly
as they do run from that checkout; `yoyo status` and `yoyo reports` never
built the manager that refused and were never caught by it. The one thing
still refused is a repository that sits under the worktree root and is not a
worktree of a checkout outside it, and that refusal says what to do: run
`yoyo` from the checkout the worktrees were added from, or point
`execution.worktree_root` outside the repository.
`TestVerbsRunFromInsideAManagedWorktree` in `internal/cli` drives the verbs
from a worktree it creates, and [the configuration
guide](configuration.md#discovery) says how the resolution is made.

It compares the recorded run against the repository and Beads, and then finishes
the run's own remaining step or records what still needs doing on that item.
A run in flight that the development manager has answered through
[`run.recover`](guides/conversation/program-managers.md#carrying-out-a-recovery-decision-on-one-run) —
one carrying her unresolved hold, or her request to continue it that no session
has taken up yet — is left alone as resumable however long it has sat still,
and the claim audit leaves its claim alone too: the hold names who moves next,
and the request is taken up by a watching session's next pull. A run parked
because the tracker did not answer a read is left alone in the same way: a
watching session takes it up again at its next pull, reading the tracker first,
so it is continued once the tracker answers rather than ended for having sat
still.
A settlement refused for one item, including a remote branch deletion or an
unreadable forge answer, leaves a finding on that item's run record and notes.
The finding names the refusal, the remedy, and who moves it: the harness retries
the settlement, and the development manager decides what to preserve when a
moved remote branch carries work outside its target. Reconcile finishes the rest
of the pass and reports each item's settlement or remaining finding; these
findings alone do not make the command or the supervisor's maintenance pass
fail. A failure to discover the pass's state still fails the command. Repeating
the same refusal retries the settlement without adding another finding note;
an undelivered note is retried too. Every pass revisits saved findings under
their run's lease, including publications and checkouts whose settlement has
finished and that no operation sweep selects any more. A completed settlement
whose finding note or clearing save is refused remains recorded for retry;
attention names that delivery or clearing obligation rather than a settlement
still refused. The item is checked for a note already delivered before another
is appended. If a branch was removed elsewhere, the next sweep confirms its
absence and clears the saved refusal under the run's lease.

**A run whose item already merged is retired before it is continued.** When
the item is closed and another run has a later, settled publication with its
merge confirmed into the same target, reconcile records that merge and the run
it supersedes on the old run and on the item. Publication order comes from the
forge's pull request numbers, and the confirming request must have a higher
number than the old run's own request. Progress recorded afterwards on an older
run does not make its request newer or hide the confirmed merge. For a run
without a request, the confirming run must have completed after it began;
completion before or at its start does not authorize retirement. The old run ends cancelled,
releasing its developer slot, integration reservation, and the files it held
for scheduling. Its branch,
worktree, developer session, publication record, and execution history are kept;
retirement does not reopen the item or replay its change. This check also runs
before withdrawing a queued merge to update its head, before selecting an
already waiting update, and again when the pipeline takes up the selected run,
so a merge confirmed between selection and execution ends the old work too.
Later passes announce nothing more. A retirement note that could not be
delivered, or whose delivery marker could not be saved, is retried from the run
record without appending the same note twice.

Closed status alone proves no merge. A closed item with no confirmed later
publication keeps its run and leaves a finding for the development manager; a
later publication still being settled keeps the run for the harness to retry.
An explicitly reopened item follows the existing continuation rules. Update
and expired provider-wait refusals, like other settlement findings, name their
next mover and do not fail the reconcile command or the maintenance pass or
stop other items being settled. Retirement ends any recorded wait, keeping its
account in the retirement history rather than promising another continuation.

A run it settled into an ending that is not success is reported twice over: what the sweep did with it,
and — in the same words `yoyo status` uses — what became of the run and what
remains of its change. Those are different facts, and only the second answers
whether your work is still there. A run whose work landed says only what the
sweep did, because a successful run removes its branch and worktree on purpose
and there is nothing preserved to report. It also builds the triage
docket on the way past, so a run it stopped and a publication the forge quietly
never merged reach the development manager rather than waiting for somebody to
go looking. A run that died holding its change — a push the remote refused, a
backend that broke mid-attempt — is docketed too, but by the run itself as it
ends rather than by this sweep: the sweep re-derives blockers from the whole
recorded history, and every terminal failed run with a surviving branch has the
shape of a death, so re-deriving those would put months of settled work on the
docket at once. A death from before this existed is therefore not on the docket
and will not appear on one. **A run that died before it claimed its item** — a
dispatch the tracker refused, anything that failed before the first thing a run
changes outside itself — is docketed the same way and for the same reason, as a
*run that died before it started*. It is the one failure that leaves nothing at
all: no blocker on the item, because the item was never taken, and no branch,
because no worktree was cut. Every other rule here reads that as nothing having
happened, which is exactly how one item was dispatched twenty-nine times in
twenty hours with no surface saying a word. Its entry names the run and the item
it tried to claim, says the item is untouched, and carries the failure. Like the
death above it is recorded where it happens and never re-derived by the sweep,
so a pre-claim death from before this existed is not on the docket either.
**A dispatch that failed before any run was reserved** is one layer earlier
still, and is docketed as an *attempt that never became a run* by the
[watching session](work.md#letting-the-harness-choose-the-work) that made it. There is no run
to name — nothing wrote a record, which is why nothing else could ever find it —
so the entry carries what the record would have: the item, why the scheduler
selected it, what stopped the dispatch, and that the session will not try it
again until the item changes. It is keyed to the item and the failure rather
than to a run, so the same dead dispatch is one entry however many sessions meet
it. Once its item is dispatched again and a run is recorded for it, the next
build of the docket — the sweep's or a conversation's — closes the attempt with a
note naming that run, so it is not put to the development manager again; an
attempt whose item has not been dispatched since stays. **A stopped run whose
record carries no reason for stopping** — no blocker on its item, no failure the
harness classified, no check time limit, and, for a document publication, no
account of why its document stopped — is still put on the development
manager's list, with its entry saying in plain words that no reason was
recorded and what the run's record does say about how it ended; the sweep names
each one (`unrecorded` in `--json`). A run whose entry cannot be written at
all is named with why (`not_docketed` in `--json`) and the sweep carries on:
like a run it could not settle, it is about that one run, so it does not fail
the command or the maintenance pass. **The sweep also closes the entries of closed items**: every entry still
standing for an item the tracker holds as closed or retired is closed with it,
with the reason, and the sweep says how many (`closed_with_item` in `--json`).
It also puts back on the development manager's list every stopped run whose
standing wait names its own item's parent or an item above it, which cannot
close while that item is open, so the wait could never end, and every one whose
wait names any other item that still has open child items, which closes only
once that whole area of work is done; the entry carries her earlier reasoning
and why the wait does not end on the work it meant, and the sweep says how many
(`never_ending_waits` in `--json`). A new wait of either shape is refused when
she records it. Where bd will not lift its default limit on the listing of closed work, the
items the listing does show closed are closed as usual, the standing entries'
items it left out are read one at a time, and the sweep says the listing was
cut (`listing_cut` in `--json`) rather than failing; the development manager's
list reads which entries are on closed work the same way, and an item that
could not be read either is listed with that said rather than taken for open
or closed.
It also tells the item of each escalation to you that has ended — the item
parked, retired, or closed, the escalated run's branch and worktree both
gone, or the escalation giving no reason from your closed list, which puts the
stoppage back on the development manager's docket — once, and records the
ending on the run (`escalations_ended` in
`--json`; see [where a finding that needs your hand
goes](#where-a-finding-that-needs-your-hand-goes)).
An unfinished publication's entry is the exception and stays, because an item
closes on integration while its merge can still be dropped or stuck at the
forge.
The places that close an item close its entries as they do; this is what
catches the rest ([an entry closes with its
item](guides/conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work)). A run
whose work reached
the target branch is completed — its item closed where the run's landing
discharged it, put back in the backlog parked or waiting where it did not — and
its worktree and branch removed, including when
the run died before it could record the promotion. A run stopped anywhere
earlier becomes a durable blocker naming the branch and worktree that were
preserved. A run that finished with its merge queued at the forge is settled
here too: reconcile asks the forge and, once the merge has landed, finishes the
publication — merge commit recorded and your local target branch caught up onto
the remote target, which carries the forge's merge and whatever landed after it
— and settles the work item, which the run
deliberately left open because a queued merge is a
publication nothing has confirmed. On a target the forge protects, the run
moved nothing locally, so it also left its branch and worktree exactly where
they were: nothing proves the change is on the target until the forge's merge
is confirmed, and the kept branch is what a head that falls behind is brought
up to date from, below. They are removed by the settlement that confirms the
merge and by nothing earlier, and a blocker written while they stand names them
as preserved. The run's notes on such a target say the change is to land on the
target by the forge's merge and that the local target is not moved until then —
never that it is integrated into the local branch. Where it goes is what the run's own landing
says: closed where the landing discharged the item, back in the backlog parked
or waiting where it did not. Settling a merge
is complete on its own that way rather than leaning on the sweep below, so a
checkout is never left behind by which command somebody happened to run.
The branch the merge consumed is deleted **after** the item is settled, and its
removal cannot hold the settlement up: it is hygiene on the forge rather than
part of the publication, so a connection that drops at that last step leaves a
dead branch and a settled item rather than an item that reads as unfinished
work. It
is asked again on the recoverable-failure backoff before it gives up, and what
it leaves if it does is recorded below.

**A merge the forge still holds is read with its checks.** "Queued" says the
forge will merge the request once the base branch's requirements are met, and
nothing about whether they ever will be: pull request 609 sat queued for 33
hours against a red build, and 713 sat 31 commits behind main failing two tests
its change never touched while the development manager waited on it because the
record said the merge was queued. So every sweep that finds a merge still queued
also asks the forge for the head's checks — which failed, the files each failing
check's annotations name, and how many commits the target has that the head
does not — writes that onto the run's publication record, and decides on it.
A request the forge's merge queue has taken counts as a merge the forge still
holds: the queue consumes the request's auto-merge as it takes it, and the
request stays open until the queue lands it, so the harness asks the forge
whether the request is in the queue before it reads an open request with no
auto-merge as dropped, and a forge that does not answer that leaves the merge
queued for the next sweep. On 2026-09-27, the morning after main gained a merge
queue, pull requests 832 and 834 were each handed to a person as dropped while
the queue was landing them.

- **Checks passing, or still running.** The merge stays queued, and the reading
  goes with it everywhere the merge is named: the sweep's line, the
  publication's entry on `yoyo status`'s fourth line — under `Waiting on the
  forge`, since a queued merge is the forge's to land — and the docket entry once the request has
  sat past `triage.stuck_merge_age`.
- **A head behind its target whose failing checks name no file the change
  touches.** The failure is one the change met on a target that has moved on,
  not one it brought, so the harness does what a promotion that lost its race
  does. The sweep withdraws the queued merge first — a merge left armed would
  land the rewritten head the moment its checks passed, before any reviewer
  saw it — tells the item, and puts the run back at its promotion (an
  integration resumption of cause `queued-head-behind`). The sweep's last step
  hosts it, beside the usage-limit continuations: the promotion finds the target
  moved, replays the change onto it, runs the checks again, gets a fresh
  independent review, and queues the merge again. That is a lost race, and like
  every lost race it is never handed back for being one: the replay's own gate
  charges `execution.integration_retries_before_reconciliation` if the replayed
  change stops on the change. Only a run that cannot be replayed at all is
  handed back. `yoyo reconcile
  --json` carries what each came to under `updates`. Where the moment is wrong
  rather than the run — intake held, every developer slot taken, or a pass that
  hosts no runs, such as the settle a conversation makes — the merge is left
  queued with the checks beside it and the reason, for the next `yoyo reconcile`,
  until it has waited past `triage.stuck_merge_age` (below).
- **A job the forge ended itself.** A check the forge reports as cancelled,
  timed out, or never started (`startup_failure`), whose only annotation is the
  forge's own on `.github` or that has none, was ended before any step decided
  anything, so before anything is decided on it the sweep asks the forge to run
  that job again on the same head
  (`POST /repos/{owner}/{repo}/actions/jobs/{id}/rerun`) and leaves the merge
  queued. A re-run that passes is the forge landing the merge. Each head gets at
  most two re-runs, counted on the publication's check reading with the check
  runs sent back; the forge gives a re-run a check run of its own, so a sweep
  that reads the old one again before the re-run has started spends nothing. A
  job ended again after both re-runs, or one the forge will not run again (a
  check no Actions job ran, or a `gh` token without the right to re-run jobs),
  is handed back as below, saying the forge ended it. A job waiting on a
  person's approval is not re-run. Neither is a step that failed: GitHub files
  "Process completed with exit code 2" on `.github` too, and that is what a
  genuine red test looks like, so a failed step annotated only there is not
  re-run. It names no file the change touches, so on a head level with its
  target it is confirmed as the target's failure or found to be the change's,
  and filed and waited on or handed back, as the next bullet says, with the forge's account of the job carried on the filed item; on a
  head behind its target it is brought up to date as the bullet above says.
- **A head level with its target whose failing checks name no file the change
  touches.** Nothing but the change differs from the target, so bringing the
  head up to date would change nothing, and the failure is the target's own — a
  required check red on main itself, or flaky there, which every merge queued
  behind this one meets too. **It is filed as the target's only once the harness
  has confirmed it is.** A check that names no file can still be the change's:
  a test runner that reports failures per package annotates nothing, and on
  2026-09-29 pull request 907 failed the build on a test in a package its own
  change added, was filed as main's failure, and had its approved merge
  withdrawn while `make test` passed on main (yoyodyne-c02). So before filing,
  the harness asks the forge how the same check ended on the commit the target
  branch points at. Red there too, it is the target's. Passing there, it is the
  change's. Where the forge cannot say — the read fails, or the check has not
  run or not finished on the target's head — the harness reads the check's
  annotations and the last 400 lines of its job's log, and counts any file the
  change adds or modifies, or the directory one sits in, named there as the
  change's; a directory at the top of the repository counts only where it is
  named as part of a path. A failure that is the change's is handed back to be
  repaired exactly as the **Anything else red** bullet below says, with the
  reason naming what made it the change's, and nothing is filed against the
  target. The filed item says in its notes how the check was confirmed: red on
  the target's own head, or not confirmed there with nothing of the change in
  its log. Once confirmed, it is filed as the target's, exactly as a
  [red landing](#what-a-check-stage-may-cost-and-where-the-whole-suite-runs) is:
  one bug at priority 0 per target branch and failing check, naming the branch,
  the head, the check, and the run and item that met it, under the goal the item
  served, with the forge's account of the check (below) in the item's notes.
  A later request meeting the same check while that item is open finds it by
  the `Red forge check: <check> on <branch>` line in its notes and is noted on
  it rather than filing again. The queued merge is withdrawn, the
  work item is told and made to wait on the filed item in the tracker, and the
  publication is recorded as waiting on it (`target_red` on the pull request)
  with **the harness as the one to move**. Nothing is handed to a person: no
  blocker, no dropped merge, and no decision on the development manager's
  docket. The docket entry says `Waiting on the target` with the check and the
  item and names the harness as next mover; `yoyo status` carries it under
  `Waiting on the harness`, saying the request waits on the target's red check
  and naming the item; and the channel is told once, as a warning, naming both.
  A filing the tracker refuses leaves the merge queued, writes nothing, and the
  next sweep tries again. **What ends the wait is the harness's too.** Once
  every item it waits on is closed, `yoyo reconcile` reads the head's checks
  again: a head the fix left behind the target is brought up to date from the
  kept branch, checked, reviewed, and queued again, exactly as a queued head
  behind its target is; a head still level and failing the same way is filed
  again, since the items closed with the check still red; and a head still level
  whose checks now pass is armed again by a watching `yoyo work` session's
  re-arm carry-out at its next pull, with nobody deciding anything and no re-arm
  spent. `yoyo reconcile` says what each waiting publication came to on every
  pass, and `--json` carries it under `red_targets`. Until that arming, `yoyo triage rearm` refuses the publication while an
  item it waits on is open, naming the item. A head still level whose only
  failures are jobs the forge ended itself is neither of those: the jobs are
  run again on the same head, at most twice, with the wait standing meanwhile,
  and a job ended again past that, or one the forge will not run again, is
  handed back as below, saying the forge ended it. Until filing a red forge
  check as the target's own failure (yoyodyne-m5p) this case was handed back
  like the one below, and on 2026-09-28 a red adoption check on main made pull
  request 863 a hand step.
- **Anything else red** — a failing check whose annotations name a file the
  change touches, or a check on a level head found to be the change's as the
  bullet above says — is handed back for repair. The harness withdraws the
  queued merge and records a failing check on the run, naming the forge check,
  the checked commit, its conclusion, annotations, and the captured job log
  where available. It keeps the branch, worktree and developer session, but
  clears the promotion and review credit. The docket says a repair is the way
  on and offers no re-arm of the unchanged red revision. A repair the
  development manager grants is carried out by `yoyo triage repair` on that
  same change and session, under the existing repair budget; fresh configured
  checks and independent review must pass before it is published again.
  This failure is recorded even if the forge already dropped the merge and
  the run cannot replay its head. On a level head, a check passing on the target
  or a job log naming changed files or their directories attributes the failure
  before replay eligibility is considered, even without annotations naming
  those files: replay limits or missing artifacts never
  authorize re-arming the red revision. If the developer session or preserved
  change cannot be recovered, the repair refusal and docket name a re-run
  decided by the development manager, through `yoyo triage rerun`, as the
  supported alternative. A change already promoted locally keeps that
  promotion as cleanup history with the failing check, without current
  promotion or review credit. When a repair continues its preserved change,
  the old promotion and failing check stay in the continuation's history;
  the repaired change must earn its own checks, review and cleanup evidence.
  An older stopped run that kept its failing forge checks only on the
  publication cannot supply this repair input: the repair refusal names a
  development-manager-decided re-run, carried out by `yoyo triage rerun`, as
  the supported alternative.
  Other red merges keep the dropped-merge recovery below: a head level with
  its target where nothing is wired to file the target's failure, or a head
  that fell behind and cannot be replayed because it was promoted onto the
  local target first or its worktree or branch is gone.

**The forge's account of a red check is carried onto the item.** Whenever the
sweep withdraws a queued merge over a failing check, or hands one back — to
bring its head up to date, to wait on the target's red check, or to a person —
the note it writes on the work item carries, for each failing check, what the
forge says of it, read under the harness's own forge access: the check's name
and how the forge ended it, the commit it ran on, the forge's own annotations
(file, line, level, and message), the name of the job and of the step in it
that failed, the end of that step's output — the lines the forge stamped
between the step's start and end, with the stamps taken off, ending at the last
error the log marks rather than at the clean-up steps after it, and at most six
kilobytes, saying so where earlier lines were left out — and a link to the
job's log. The bound is on bytes rather than lines because a test runner can
print its failure well above the line the step failed on, with a line per
passing package below it. Where the forge cannot say which step failed, the
item says why and carries the end of the whole job's log instead. The item filed for a
check red on the target carries the same account, and a change the forge's
checks fail is handed to the development manager with it, as the failing
check's output on the stopped run. A developer run does not
reach the forge at all — its sandbox refuses `github.com` and `api.github.com` —
so this record is what a run given the item works from, and nothing on the item
asks it to fetch anything; until yoyodyne-ifd.429.35 the hand-back said the
forge's log would say why, and on 2026-09-28 the two logs behind pull requests
863 and 866 had to be read by a person. Where the forge will not let the
harness's token read a job's log, or run a job again, the item says so in the
forge's words and names granting that access as the operator's: reading a log
needs the token to read the repository's Actions, and a re-run needs it to
write them. A log the forge no longer holds, or a check no Actions job ran, is
said as that instead. The link and the annotations are kept on the run's record
beside the reading, as `url` and `annotations` on each failing check.

**Withdrawing a queued merge takes the request out of the merge queue too.**
Turning the request's auto-merge off is not enough on a target with a merge
queue: the queue consumes the auto-merge as it takes the request, so a request
already in the queue stays there with nothing armed, and the queue could land
the head the harness withdrew it to rewrite — the queue usually drops a request
whose checks go red itself, and "usually" is the hole. So the withdrawal turns
the auto-merge off first, so that nothing can put the request back, and then
asks the forge whether the queue holds it and, where it does, takes it out
(`dequeuePullRequest`). A forge with no merge queue answers that nothing is
queued, and there is nothing more to do. A withdrawal whose dequeue the forge
refuses, or that cannot learn whether the queue holds the request, is refused
rather than reported done: nothing is written, the merge stays recorded as
queued, and the next sweep asks again, so the harness never rewrites or hands
back a head the queue may still land.

A merge the forge has stopped holding is read the same way before it is handed
to anybody. Where the change landed through its pull request, the request is
still open, and its head is behind the target with no failing check naming a
file the change touches, the drop is the race a replay answers: the sweep puts
the run back at its promotion exactly as above — with nothing to withdraw — and
the change is brought up to date from the kept branch, checked, reviewed, and
queued again. Where its head is level with the target and failing only checks
that name no file the change touches, the drop is the target's red check once
the harness has confirmed it as above, and is filed and waited on exactly as
above, with nothing to withdraw; one found to be the change's is handed back. A drop is
handed back, to the development manager's docket, only when the change cannot
be replayed: a local promotion, a run whose branch, worktree, approval, or
sessions are gone, a request the forge closed, a head level with its target
failing some other way, or checks failing on the change itself. A reading of
the checks the forge could not give records the unread state and its error on
the publication and leaves the merge's disposition as it stands for the next
sweep.

A check that annotates no file says nothing by its annotations about whose
failure it is: a head behind its target failing only such checks is brought up
to date, and if it still fails once level with its target it is confirmed as
above — against the target's own head, or its log — and filed as the target's
failure and waited on, or handed back as the change's. A reading the forge could not give leaves the merge queued and records its
check state as unread, with the error and when the reading was attempted, on
the publication (`read_error` under `checks` in the run record). A check state
nobody read is not a red one, and an earlier reading is not reported as the
current state. The publication appears under `Waiting on the harness` on
`yoyo status`, saying `checks unread` with the error and naming the next
`yoyo reconcile` sweep as what reads the checks again. Nothing about a failed
read asks the operator to decide anything. A later successful reading replaces
the unread state; a merge nobody has attempted to read the checks of yet is
docketed saying exactly that rather than as approved and queued with nothing
beside it.

**A merge that waits past `triage.stuck_merge_age` is handed on.** However it
is waiting — held by the forge with checks that are not red, or dropped behind
its target with the update waiting for a free slot, held intake, or a sweep that
hosts runs — a merge that has not landed `triage.stuck_merge_age` (`2h` unless
configured) after it was queued is not left saying "queued". The wait is
measured from when the merge was last queued (`queued_at` under `pull_request`
in the run record): the run queuing it, a re-arm, or a sweep finding it queued;
a record from before that field existed is measured from the run's end. The
exception is a change kept from being brought up to date because its item is
outside [the epics you named](#which-epics-the-factory-works-on), which stays as
it is however long it waits. The
sweep asks the forge for the request's merge state and the queue events on its
timeline, withdraws a merge the forge still holds so nothing lands meanwhile,
and settles the run as a dropped merge: recorded as not merged, its branch and
worktree kept, and the item blocked with a line that says how long it waited,
what the forge's merge state means in words — a conflict with the target, a
target that moved ahead, a check that has not passed, an unmet protection rule,
a draft, or nothing reported — what would let it land, and the forge's own
account. The run goes on the development manager's docket of stopped runs.
A repair she decides there brings the kept change up to date: the run is put
back at its merge, the change is brought up to date with the target from its
kept branch, checked and reviewed again, and its merge queued again, with a
conflict handed to the developer under the repair's grant and no attempt
counted otherwise. A re-arm repeats the same merge, which helps only where the
forge's reason has passed, and a re-run builds the change again from the
target. Where what holds it is something
only somebody with access to the repository on GitHub can clear — an approving
review a protection rule requires, or a draft to mark ready — the line names
that step exactly, so she can pass it on as it stands. Where the change cannot
be brought up to date from the run — a local promotion, a closed pull request,
or a branch, worktree, approval or developer session gone — the line says so
and names the re-run, and a repair decided on it is refused once, on the item,
with cause `merge-dropped` ([run stops](guides/run-stops/causes-and-refusals.md)). A sweep that cannot read the forge's state for the request at all
decides nothing: the merge stays queued and the failed read is reported for the
run. A merge that lands before the limit is settled exactly as before.

Three settle-path outcomes leave a publication outstanding, each
with its own line on the work item. A merge the forge **dropped**, where the
change cannot be replayed onto its target, is the
first: something the base branch required went unmet, the harness does not
merge past a requirement, and nothing about that publication is confirmed — so
the item is handed back to you with a blocker rather than closed as integrated,
which is also what puts it where a bounded re-arm of the dropped merge can be
decided, unless the harness withdrew it over the change's own failing check:
that is the repair handback above. A re-arm is once per publication, carried
out by `yoyo triage rearm`, after which a
further drop of the same publication is recorded as an escalation rather than
re-armed again. A run whose merge was dropped is not recorded as merged: the
pull request, the method it is merged by and its target branch stay on the run
as an unfinished merge, which the development manager's docket lists, a re-arm
she decides repeats, and finishing the merge through `run.recover` names as
unfinished rather than refusing as already promoted. A re-arm decided and then
set aside before the harness made it — by a wait, say — can be decided again
without counting as a second re-arm, because no second request is made. The
drop is written onto the run before the tracker is asked anything, so a sweep
whose tracker reads time out leaves the unfinished merge on file and on the
docket, and the next sweep tells the item from the run's record without asking
the forge again. The moment the drop is found out is recorded on the run as well,
so it is announced in the item's thread as a `warning` rather than waiting for
the next person who runs a status command — and until the publication is
settled, it is counted in the [heartbeat](guides/reporting/README.md) as a promotion awaiting
the forge. Where the forge removed the request from its merge queue, the drop
also names the checks GitHub's merge queue ran. The queue does not check the
pull request's own head: it merges the head onto the target, as a commit of
its own on a `gh-readonly-queue/` branch, and runs the checks there, so a head
whose own checks all pass can still be removed for failed checks. The sweep
finds that commit from the newest of the queue's last 100 workflow runs made
for the request, and reads every check on it. Each check that failed is
named, with how the forge ended it, on the blocker and so on the development
manager's docket. The forge's account of each failing check — the job and step
that failed, and the end of that step's output with secrets removed — goes in
the item's notes and on the run's record (`queued_checks` under `merge_drop`).
In that case the drop does not repeat the head's own passing checks. Where the
queue's checks cannot be read, or no merge the queue built is found, the drop
says so and says that the checks it does show are the pull request's own. A
merge that **landed but could not be confirmed** is the second: the forge
performed it, and the steps that confirm it — verifying the remote carries the
promotion and recording the merge commit — failed,
so the record honestly says the publication is not settled even though the
merge is real. That is a local promotion, whose change is already on your
local target. A landing through the pull request on a protected target is not
settled that way: until the remote target is read and found to carry the
reviewed commit the run is not recorded as merged, so it stays at its merge
with the forge's state on its record, and the next sweep asks and reads again.
In those two, your local branch is deliberately left where it is
rather than moved on a publication nothing verified. A **merged branch that
could not be deleted** is the third, and is the mildest: the item is already
settled — closed, or back in the backlog, as its landing said — and your local
branch already caught up, and what is left is a branch on the forge. It says so
in a second line on the item naming the branch, followed by a settlement finding
with the remedy and who moves it. A remote branch at the recorded
published commit is removed as before. If the branch has moved, reconcile reads
the remote target and checks whether it contains the moved tip. A tip already
in that target is left alone and the publication settles with nothing
outstanding. A tip outside the target keeps the deletion refusal as a finding
on that item: preserve the extra work before removing the leftover branch, then
reconcile clears the outstanding publication. Neither case fails the rest of
the maintenance pass.

All three are on that docket, and all three hold their item out of the pull for
as long as they stand — which is the point: the change is already reviewed and
either on your local target branch (a target the forge does not protect, where
the local branch is the authoritative one) or on its kept branch and pull
request (a protected target, whose local branch was never moved), so an item
whose only outstanding state is a publication is not implementable work and a
run started against one can only rediscover that. What holds it says which of
the three it is, because they are not the same thing to act on: a confirmed
merge means nothing at all is left to do about the work, and a merge the forge
never made means the merge itself is still to be decided. Neither ever claims
the other, and where a run also left a branch behind, an unconfirmed merge reads
as that branch — the thing somebody can still act on — rather than as its
publication. A catch-up the
settle could not make is none of these: it is ordinary, the run settles, and the
convergence sweep below finishes it on the next pass. Other reports on this page
still reach you when the evidence demands it — a preserved blocker, a diverged
remote, a catch-up that could not finish — but none of them asks reconcile to
exercise judgement: it reports and leaves the decision where it belongs.
Settling never invokes a provider either: a lost process handle is not a
reason to start a second developer for an item. The provider invocations the
sweep makes are the last thing it does, and none of them starts a second
developer: a run
[paused on a usage limit](#waiting-out-a-provider-usage-limit) whose process
exited on the in-process bound is continued by the sweep itself once its
deadline has passed, in the run's own worktree and developer session, which is
the same run's own attempt reissued rather than a new one; and a queued merge
the settlement put back at its promotion to bring its head up to date is
carried through its replay, its checks, and its review by the same run.

**A publication nothing asked the forge to merge is decided, not merged by
hand.** A promoted, approved run whose record holds its pull request with no
merge queued, none dropped, and no account of anything going wrong is a merge
nobody made — every merge a run asks for leaves one of those marks, whichever
way the forge answers. Until yoyodyne-ifd.429.31 that state was named as the
operator's, and its only exit was a person merging the request on the forge.
Now it is put on the development manager's docket the moment it is recorded,
rather than after `triage.stuck_merge_age`, since nothing is waiting on the
forge and no amount of time changes it, and she decides it one of two ways:

- **A re-arm**, which the harness carries out as the merge request the run's
  own merge would have made — the same method, pinned to the promoted commit,
  after the same pre-merge check on the remote target, under the target
  branch's promotion lease — and records as a queued merge, which the next
  sweep settles like any other. It spends the publication's one re-arm, so a
  later drop of the same request is an escalation. It is refused, naming the
  gate and spending nothing, where the request's head is behind its target, a
  check on its head is failing, the forge's merge state names something only a
  person can supply, or the checks could not be read.
- **A re-run**, which hands the change back for a fresh run, started from the
  change on its branch where that branch is still there. Once it is carried out, the prior run's record marks its publication
  handed back (`handed_back` on the pull request), and from then on nothing
  names it: it is not docketed again, on its age or otherwise, `yoyo status`'s
  fourth line drops it from under `Waiting on the development manager`, and the heartbeat stops counting it as awaiting the
  forge. The old request stays open on the forge until the fresh run lands,
  and nothing reads it as work meanwhile; once the fresh run has integrated,
  the re-run closes it with a comment naming the vehicle, as the convergence
  sweep below does for every superseded publication.

A request the forge has closed unmerged is docketed the same way, with nothing
left to arm: a re-run is the one decision offered for it, and the watch never
arms it.

Neither waits on anybody typing a verb. A watching `yoyo work` session carries
the re-arm out itself on its next pull — outside the developer slots, since it
is one merge request rather than a run, and not while the operator's pause or
the intake hold stands — and fires the re-run as it fires any other. A refused
arming is written onto the item's triage record naming the gate, and the
publication's docket entry comes back onto the development manager's docket
carrying it, ahead of the rest, even though her re-arm decision had settled that
entry. A temporary refusal is attempted again only once it has cooled, and a
later arming that goes through takes it back off. A permanent refusal is delivered
once as a new stoppage and is not retried until she changes the decision. `yoyo triage rearm <run-id>` makes
the request now rather than at the next pull, for a merge the forge dropped as
for one nothing ever asked for.

**A re-arm the harness cannot make is refused, not skipped.** A re-arm
decided about a run whose record cannot describe the merge — most often a run
that stopped before it promoted, such as one refused at a
[diverged target](#unwedging-a-target-branch-that-diverged-from-the-forge) —
is attempted at the next pull like any other. It is refused with the reason,
which names the re-run or an escalation as the decision that applies. This is
a permanent gate: no later pull retries it until she records a new decision.
A re-arm never brings a
head up to date: it makes the merge request the reviewer's verdict authorized,
on the head that verdict saw. A head behind its target, or in conflict with it,
is refused, and the fallback is a re-run. Until yoyodyne-edi the watch passed
this case over without a word, and it hid every re-arm refusal from the
docket. On 2026-09-28 that is how two re-arm decisions sat unexplained for a
day. [The account](diagnoses/yoyodyne-edi-rearms-never-carried-out.md) covers
both.

**None of the three stands forever.** Every sweep asks the remote again about
each publication the record says is merged and unfinished, and finishes the ones
the remote now confirms — the promoted commit on the remote target, unrewritten.
The merge commit recorded is the one the forge names for the request where it is
the merge of that promotion, or otherwise the one the sweep finds in the remote
history with the promoted commit as a parent; the forge's record never decides
the confirmation. Finishing is
the settle path's own work in the settle path's order: the merge commit recorded,
your local branch caught up, the item settled by its own landing where the drop
had handed it back, the consumed branch deleted, and the docket entry closed as
`settled` by the harness — so the hold, the heartbeat's count, and the
`Publication outstanding` line on the item all clear together, and the item gets
one note saying what was settled and which line it replaces. That is the lever
behind the sentence in [how work flows](work.md#letting-the-harness-choose-the-work)
that a hold lifts by the publication being settled, which until yoyodyne-ifd.357
had nothing behind it. A publication the remote still refuses stays exactly
where it was — the publication record keeps the account the run wrote, which
is the line on the item. Its settlement finding records what the remote refuses
now and the next move; the same finding is delivered to the item once, rather
than announced as new on every pass. The sweep still reports what remains on
each pass, and continues settling the other items. Once publication settlement
succeeds, its saved finding is revisited independently of publication selection:
failed finding delivery or a failed clearing save is retried under the run's
lease, without keeping the publication outstanding or delivering the note twice.
The eight held requests PR
497 merged on 2026-09-13 are
the case this was built on: confirmation then required the remote tip to carry
exactly the promotion's content, which only the last merge of a batch does, so
all eight settled as unconfirmed and stayed that way until this could re-ask.

Every other publication is re-asked about on the same sweep, before that. A run
that ended without its publication settled — one that failed before it
integrated anything, or one whose request the forge merged after the harness had
stopped watching — used to keep whatever the forge last said at the moment the
run ended, for good: a pull request somebody merged days later stayed recorded
open and unmerged, and the triage docket and the status surfaces read that rather
than the truth. Reconcile asks the forge about each of those and records the
answer — merged, closed, or still open. The refresh updates the publication
record and records a refused answer as a finding on that run and its work item.
What the sweep does close, one step later, is decided on the
harness's own promotion record and described below; the refresh is what makes
that record true first. A request that turns out to have merged outside the harness — a
dropped merge you made by hand on the forge — is recorded as merged here, and the
finishing above then confirms it on the remote and settles the item, so a hand
merge is settled by the sweep that finds it rather than staying handed back for
good. A record the forge agrees with is left exactly as it is, and a merged one
is never asked about again by this half — merged is the one answer a forge does
not take back. A record left alone for a reason, such as a branch the forge
answers about with some other request, is reported and is not a failure. An
unreachable forge or an unreadable answer leaves a finding on the affected item,
naming the refusal, the remedy, and who moves it. Reconcile continues settling
the other items, and that finding alone does not fail the maintenance pass. The
next sweep retries the unanswered request without adding another note for the
same refusal; undelivered finding notes are retried too. Once the answer is
recorded, the saved finding is delivered and cleared under the run's lease even
if the publication no longer needs refreshing.

**Which publications a pass asks about.** Only the unsettled ones. A request
the record already holds as merged, as closed, as superseded by the
convergence sweep below, or as handed back for a fresh run by the development
manager's re-run is never asked about again: none of those answers can change
what the harness does with it. That leaves the requests still recorded open
with nothing settled about them, the merged publications still unfinished, the
promotions whose record names no request, and the queued merges and
interrupted landings the run settlement owes an answer. The first three are
asked in batches — one forge query covers up to 50 branches, each read exactly
as asking about that branch alone would read it, merge queue included — and a
batch the forge does not answer leaves every record in it as it stands for the
next sweep. The runs whose settlement asks the forge nothing — a run whose
process died, one a redeploy drain preserved, one stopped on time — are settled
before any queued merge or interrupted landing is asked about, so a slow forge
never holds the developer slots those runs keep. The pass's last line says how
many publications it asked about, in how many requests, and how long the forge
took — `asked the forge about 12 unsettled publication(s) in 3 request(s),
which took 4.2s` — and `--json` carries the same under `forge`, with the time
in nanoseconds as `took_ns`; the
[maintenance pass](#the-supervisors-maintenance-pass) records the end of what
the sweep prints, so its record carries the line too. Just before it, the pass
says how many times it asked the tracker, how long that took in all, and the
three longest calls — `asked the tracker 61 time(s), which took 3m12s in all;
the longest: reading work item yoyodyne-ifd.429.96 (1m47s), …` — and `--json`
carries the same line under `tracker`. Any tracker call that took 30 seconds or
more, or was stopped at its limit, is also said on standard error the moment it
ends: `the tracker took 47s to answer reading work item …`, or `the tracker did
not answer listing the work items with status closed: it was stopped after
2m0s, at its limit of 2m0s`. The maintenance pass bounds the sweep at fifteen
minutes and records the end of what a sweep stopped at that bound wrote to
standard error, so a timed-out reconcile's record names each read that took 30
seconds or more rather than only that it timed out.
bd lets one command into its store at a time, so every tracker call waits its
turn behind every other process using the store, and the sweep takes as few
turns as it can: before it settles any run it reads the work items of every
outstanding run in one call — `reading 11 work items in one call, … first` where a
read that slow is said — and each run's first read of its own item is answered
from that. A later read of the same item, a read a write makes, and a read after
anything in the pass wrote to the item still ask the tracker; nothing read
ahead is given out more than five minutes after it was read; and a batch the
tracker does not answer is not asked again, so each item is then read on its
own as before.
[The diagnosis](diagnoses/yoyodyne-ifd-428-126-4-14-1-reconcile-tracker-waits.md)
says why those reads are slow. Until yoyodyne-ifd.429.38
every recorded request that was not merged was asked about on every pass, one
listing and one merge-queue question at a time: on 2026-09-29, over 798
recorded publications, one pass ran past an hour while the two runs a redeploy
drain had preserved held both developer slots with 49 items ready.

**Runs recorded as merged that are not on their target branch.** After those,
and before the docket is built, the sweep reads the remote target branch for
every run recorded as merged — ended succeeded, its promotion recorded, nothing
retiring it, no merge still queued, and no merge the forge dropped on a landing
through the pull request — whose work item is still open, where the
change could only be on the remote: a landing through the pull request, or a
request the record says the forge merged. Which items are still open is read
with one listing of the tracker's closed work per sweep, not one read per run,
and the step that closes the docket entries of closed items reads the same
listing rather than asking again.
A run whose commit, or its pull
request's merge commit, is there is left alone. One whose change is not there
has the disagreement written on its record and is put once on the development
manager's docket as an unfinished publication, naming the item, the run, the
pull request and what the forge says of it now, with the cause given as
uncertain: the change may have merged and nothing confirmed it. A later sweep
finds the same run again and adds nothing: the entry keeps the time the
disagreement was found, so a wait or other decision the development manager
records on it stands on every later sweep until it lapses or the run's record
changes. Once a listed run's change does reach the target branch, the next
sweep takes its entry off the list. The sweep only records and lists —
it merges nothing, re-runs nothing, closes no pull request and spends no budget
— and `--json` carries what it found under `merge_disagreements`. A watch
session (`yoyo work --watch`) makes the same read once as it starts, and says on
standard error what it found.

Before either of those, the sweep looks for the one publication neither can see:
**a promoted run whose record names no pull request at all.** Everything above
starts from the request on the record — the docket keys a publication entry to
it, the heartbeat counts what awaits the forge from it, the re-arm repeats it —
so a publishing run that promoted a change and recorded no request would be a
change the forge holds that no surface reports. Three things close that. The run
itself refuses to be that record: a publishing run that reaches its promotion
with no request on its record writes a `Publication outstanding` line naming the
branch and saying nothing was asked of the forge, rather than finishing quietly,
and a run whose summary names a request its durable record does not hold — or
holds in a different arming state — is refused completion outright and recorded
as failed. That line is what the docket and the status line then read, before
any sweep has asked the forge: the promotion is docketed as a publication keyed
to the run alone, since there is no number, naming the branch and carrying the
account, and it is counted as awaiting the forge with the harness named as the
mover — so a forge that turns out to hold no request for the branch leaves a
promotion every surface still names, not one only a sweep's stderr does. And the
sweep asks the forge by the run's branch, which is the one durable handle it has
left, writes the request the forge holds onto the record — number, state, and
whether a merge is queued for it — and then makes the merge request the run
itself never made. That is the run's own merge made late, on the run's own
evidence and through the run's own gate: the record has to carry the promotion
and the approving verdict, and the verdict is read off the record by the sweep
before it asks rather than inferred from the promotion beside it; the request's
head has to be the promoted commit; the remote target has to pass the same
pre-merge check the run's merge makes; and the request is pinned to that commit,
made by the same method, under the target branch's promotion lease.
The forge's answer is recorded as a queued merge on either answer, exactly as a
re-arm records one — and the record is written only with that answer, so a
sweep interrupted between finding the request and arming it leaves the record
as the run wrote it for the next sweep to ask again, rather than a request
beside a line saying none is held — and the next sweep settles the run on what
the forge does with it — confirms the merge, records the merge commit, catches your local
branch up, deletes the consumed branch, and closes the docket entry the
promotion had open. A request the forge has already merged, or already holds a
merge for, needs no arming: something has asked the forge, so the account of
the loss is replaced in the same write that records the request — with nothing,
for a merge the forge holds, since settling it writes what became of it; and for
a merge the forge has performed, with the line every unconfirmed merge carries,
so the finishing above confirms it on the remote and records the merge commit
exactly as it finishes a merge the run itself could not confirm; a request
whose head has moved, a remote target that no longer passes the check, or a
merge the forge refuses is recorded as the dropped merge it is, which puts it on
the docket for triage and holds the item exactly as a drop the run itself met.
The sweep never repeats a merge the forge dropped: that is still `yoyo triage
rearm`, a decision, once. A forge that holds no request for the branch leaves the
record as the run wrote it, and the sweep says so on every pass it stands. What
the sweep, the docket, and the status line select on is that account and only
that account — a promoted run that recorded it, with the approving verdict
beside it — and not the bare shape of a promotion with no request on its
record: the record carries nothing else that tells a local promotion from a
publishing one, and every promotion of that bare shape the store held when this
was built was a local one from before publishing existed. A record that lost its
request by some path that wrote neither the account nor went through the run's
own completion is therefore not recovered by this, and is not claimed to be.
docs/diagnoses/yoyodyne-ifd-402-publication-record-not-lost.md is the account
of the two runs this was built on, neither of which turned out to have lost
anything.

The same sweep recovers the [exchanges the roles have put to each
other](guides/conversation/the-other-agents.md#roles-asking-each-other-things), for the reason it settles
the runs: a process died holding something, and this is what finds out. Each
exchange is taken under its own lease, so one a live process is carrying is left
to that process — the lease is also what says the carrier is gone, since the
operating system drops it when a process exits. A round a dead process asked and
never got an answer to is closed saying which process was carrying it, with the
round still spent and the thread still open; a thread that spent every round it
was given and was never asked again is closed as unresolved and reported to you
at warning severity, which is the ending the round cap would otherwise never
reach on a thread nobody came back to; and a thread every work item of which
the tracker now holds as closed is closed as settled, recording that the harness
closed it because those items are closed, since what it was asked about is
finished and nobody is left who has to close it. The work items a thread names
are the tracker ids in any of its questions and any work item a round rested
on, read in one call to the tracker; a thread naming none is left alone, as is
every thread when that call fails, which the sweep says. Nothing is put in front of a role by this:
recovering from a lost process is never a reason to start a round nobody asked
for, so a sweep that finds a thread simply waiting its turn leaves it waiting.

Those three endings are the whole of what it prints, because they are the whole of
what it changed. Everything else it comes back with is a description of what it
found rather than something it did — a thread another process is carrying, one
waiting its turn, one the [in-flight bound](guides/conversation/the-other-agents.md#roles-asking-each-other-things)
would hold back, one whose references have moved — and those are in `--json`
under `supervision`, as the branches and publications it leaves unprinted are.
That division is worth knowing before you go looking: a product with several open
threads has a line about each of them on every sweep, and printing those would
bury the one or two that say a record was changed.

Once the runs are settled it converges local state, which is the rest of the
post-merge hygiene you would otherwise do by hand. Every target branch the
harness knows about is caught up onto its remote counterpart — the same
fast-forward the settle paths make, for a target left behind by something no run
is going to finish, or a catch-up that was held at the time — and every settled
run's leftover branch whose work the target already carries is deleted. Both
refuse on evidence rather than on a record: a remote that has diverged from
your local branch is reported for you to decide rather than reconciled — the
steps for deciding it are
[here](#unwedging-a-target-branch-that-diverged-from-the-forge) — a
branch carrying work nothing promoted is
kept, and a branch a checkout still holds is left alone. Catching a branch up
takes that branch's promotion lease, so it never races a run promoting into it.
A deletion is written onto the run it belonged to, under that run's own lease, as
a retired checkout is: `yoyo status` and the triage docket read the run's record
for whether its change survived, so a branch deleted with nothing written down
leaves the run advertising one that is not there.

Between the catch-up and the checkouts it closes the pull requests whose work
landed by another vehicle. A run branch carries the run that published it, so an
item attempted again — after a killed process, as the loser of a duplicate
selection, or as a re-run triage decided — publishes a new branch and opens a new
request, and nothing revisited the first one: it sat open with a green build and
no queued merge, indistinguishable from pending work until somebody asked why.
Thirty of them had accumulated on this project's forge by 2026-09-07. The sweep
pairs each run that ended without integrating, or whose merge was dropped,
with the latest run of the same
item that did integrate, and where that landing came after the dead run began,
closes the dead run's pull request with a comment naming the vehicle — the
superseding pull request where the forge merged one, otherwise the commit that
reached the target branch — deletes the remote branch it published, and records
the supersession on the run's own `pull_request` so no later sweep asks the forge
about it again:

```
pull request #109 of yoyodyne-ifd.113 closed: pull request #111, which the forge merged for run run-813384f1… superseded it
```

It refuses on evidence here too. A run that integrated something of its own is
left alone, because its publication is outstanding rather than superseded and
the [triage docket](configuration.md#triage-thresholds) is where that goes —
except one whose publication the development manager handed back for a fresh
run, which is superseded once that fresh run lands and is closed in its name,
while its own promotion is never counted as a landing of the item; and except
one whose merge the forge dropped, or that waited too long and was withdrawn,
which stays on the docket until a later run of the same item lands and is then
closed in that run's name, its own pull request promotion likewise never
counted as a landing; a request the forge
reports merged is never touched; a request opened after the landing is pending
work rather than an orphan; and a request somebody already closed collects no
second comment — and settles all the same, its remote branch read as already
deleted where a hand-closer took it too. What it never does is guess: a request
whose item no run of this harness ever landed is not closed on the strength of a
merge it cannot see. Those are what is left open, and they are named rather than
left in silence, on one line:

```
3 open pull request(s) belong to runs that ended without landing, and no later run of their item has landed to supersede them; each is a person's to merge or close: #125 (yoyodyne-ifd.121), #244 (yoyodyne-ifd.158), #342 (yoyodyne-ifd.241)
```

Each of those is one of two things, and the two call for opposite actions:
work still pending on the preserved branch, waiting on a repair or a re-run, or
work that landed by a vehicle the harness did not record — a hand merge, or
another item's change that made this one moot. `yoyo reconcile --json` carries
the reason for each under `convergence.unsuperseded`. Once you have decided one,
closing or merging it at the forge is all it takes: the next sweep's refresh
records the answer and the request leaves the list. A request a run left open
because your integration policy has a person approve the merge is not on it —
that is the run's deliverable, open because you said so, and a project under
`integration: human` would otherwise be shown every pull request it has.

What the dead run kept locally is not this step's. Its checkout is retired by the
checkout sweep below on the same terms as every other settled run's, and its
local branch is judged by the branch sweep above — **a branch carrying work
nothing promoted is still kept**, and once the published copy has gone it is the
only copy of that work left, so deleting one is your decision rather than the
sweep's. A re-run closes the same request itself at the moment its fresh run
integrates, so the forge's open list stays honest between sweeps.

Right after that step, the same sweep takes the requests it cannot reach: the
request of a run retired after its item merged, the request of a run whose item
was closed or retired in the tracker with no landing the harness recorded, and
a request whose change is already on the target branch through another pull
request (a different commit with the same content, found by merging the run's
head into the target in memory and seeing nothing change). Each open request of
an ended run is decided on three facts — whether its change is on the target and
through which pull request, whether its item is open, closed or retired, and
whether a replacement is on record — and the rules are these:

- A request whose change landed through another pull request is closed naming
  that pull request, whatever the state of its item.
- Otherwise a request whose item is open is never touched, whether it is waiting
  in a merge queue, held for the development manager, or about to be repaired.
- A closed item's request is closed where its change is on the target or a
  replacement is on record (the merge a retirement names, or a later run of the
  item that landed). Where neither holds it is **kept**, with its branch and
  checkout: an item can be closed while its work never reached the target, and
  that request is then the only copy. The reason is written on the item and the
  run is put on the development manager's list to decide.
- A retired item's request with neither is kept the same way on the first pass,
  and closed on a later pass once the development manager has been shown it, with
  a comment saying the item was retired; its branches are kept.
- A kept request on a closed item is not kept for ever. It is closed, with its
  branch and checkout still kept, at the first pass where the item's closing
  names a commit on the target branch or another item that has landed (not one
  retired without being done), where the development manager has recorded
  `retire-kept-change` on the run, or where the item has been closed more than
  a week with no run going on it. The same holds for a promoted run whose merge
  the forge dropped, or was never asked to make, once its item is closed; a
  merge the forge still holds is left to the sweeps that read its checks. The
  close comment says the branch is kept, the run records what ended the request
  and which branch keeps the change, and the item's note says so and that
  reopening the item does not reopen the pull request. A request the forge
  already closed is recorded without a second comment, and one it already
  merged is left for the sweep that records merges. The entry on the
  development manager's list clears once the request is closed. This follows
  [clearing leftovers of finished work](designs/clearing-leftovers-of-finished-work.md).

Every close comment names the work item by its title and identifier and says
why, the close is recorded on the run's `pull_request` and as a note on the item,
and where the work landed or was replaced the run's remote branch, checkout and
local branch are let go — the checkout's uncommitted work kept on a run-scoped ref
first, each branch deleted only at the exact commit the request carried, which the
forge keeps on the closed request. A close the forge refuses is recorded on the
run and the item and put on the development manager's list; one refused because
the harness's forge account lacks the right is put to you, as a repository
setting, saying which request to close. A document run that stopped is left to
the document clean-up. A document run whose change was promoted and whose merge
the forge dropped, or was never asked to make, is cleared like any other kept
change, with two differences. Its record holds its own run identifier where a
work item belongs, so it is read as the item the run records for its
publication — the item the harness filed for it, or the one its revision names —
and as having no item where there is neither; the close comment and the note go
to that item, and a publication with no item is noted on the run alone. And a
later run of the same document, onto the same target branch, that landed a
revision written no earlier is a replacement whatever the item says, or where
there is no item: the copy on the target is the newer one, so the request is
closed naming that landing, with its branch kept. `yoyo reconcile --json`
carries each one under `convergence.closed_items`.

The same sweep retires the leftover checkouts, which is what makes the worktree
registrations a machine carries live runs, outstanding recovery, and a bounded tail rather than
something that grows with the harness's history. That growth is not cosmetic: an
agent's sandbox profile denies every registered worktree path on every command it
spawns, so a machine that keeps them all eventually cannot spawn a command in its
next worktree at all — no `make check`, no `go test`, nothing. Settled runs past
the most recent few have their checkout unregistered unless a recovery decision
still needs it. A standing repair or re-run keeps the checkout and branch,
including when a gate refused to carry the decision out; a stopped integration
keeps them too. An outstanding automatic continuation at checks or after a silent
provider stall also keeps them, including while intake or capacity delays it.
A run retired because another run confirmed its item's merge keeps its branch
and checkout too, regardless of the cleanup tail, until the step above closes
its pull request naming that merge and lets them go. A recovery record that cannot
be read keeps the artifacts rather than granting
retirement. Registrations whose
checkout is no longer on disk are pruned, whichever run or person left them
behind. A registration a killed `git worktree add` never finished filling in is
cleared on the same pass, and named — see
[a registration a run never finished writing](#a-registration-a-run-never-finished-writing)
for what that shape is and why nothing else clears it. A run still in flight is
never a candidate — that is a live developer's checkout. Neither is a run whose
publication records a merge the forge still holds, for its checkout or for its
branch, however far past the tail it is: until the forge's merge is confirmed
or dropped, the kept branch and worktree are what a head that falls behind is
replayed from, and retiring them would turn that replay into a drop handed to
a person. They are removed by the settlement that confirms the merge, as
[above](#recovering-interrupted-runs), and by nothing earlier —
`TestConvergeNeverRetiresTheCheckoutOrBranchOfAnUnsettledQueuedMerge` in
`internal/orchestrator` holds the sweep to that. Each retirement is taken under the run's own lease and written onto its
record, and so is a checkout the sweep finds already gone — removed by you, or by
an external `git worktree prune` — so `yoyo status` and the triage docket stop
advertising a directory that is not there rather than sending you after it.
If delivery of a preservation or finding note fails after retirement, later
passes retry the note under the run's lease even though the checkout is gone.
The item is checked for a note already delivered before appending it again,
and the finding clears once those delivery obligations are settled.
Because the sweep is part of `yoyo reconcile`, this is owned and recurring rather
than something anybody has to remember.

Nothing is lost by it, including the case that made this worth doing carefully.
Most preserved checkouts belong to runs that stopped without promoting anything,
which is the population most likely to have a half-finished change sitting in the
working tree — and that change is the one thing no branch, commit, or record
holds a copy of. So the sweep moves it rather than declining to act: the tree is
recorded on `refs/yoyodyne/preserved-work/<run-id>` and proven to be there, and
only then does the directory go.

```
/…/worktrees/yoyodyne-ifd-140-a1b2c3d4 retired: run run-4f2a…9c1b is settled
  uncommitted work preserved at refs/yoyodyne/preserved-work/run-4f2a…9c1b
```

That ref is on the run's own record too, and the sweep writes it onto the work
item as well, naming the checkout it retired and the command that opens the ref.
The item is where somebody picking the work up actually reads, and what it
already carries is that run's own failure note — written while the checkout was
still there and naming it. Without the correction, that note goes on pointing at
a directory that is gone: run-48216ea9's 23 files were reported destroyed on
exactly that gap, while the ref holding them was two commands away. A note the
tracker refuses is reported on the sweep rather than failing it, because the
work is on the ref either way.

Open it as a checkout again with `git worktree add --detach <path> <ref>`, or
read it with `git show` and `git diff`. It is deliberately not a branch: a branch
would be swept by the branch sweep above, listed by `git branch`, and answer the
containment proofs the harness makes about run branches. A capture that cannot be
written leaves the checkout exactly where it was, reported as kept with the
reason — as are the other things the sweep will not touch, a directory Git is not
managing and a registration on a branch its run never recorded. Those are
anomalies rather than a category: a `yoyo reconcile` printing one is telling you
about something that should not be there.

A recorded repair can restore a missing checkout from a surviving branch at the
exact commit the harness recorded. It continues the same run and developer
session, with consumed budgets retained and check approval cleared before the
checkout is restored. A conflicting path, a missing or changed branch, or an
unfinished developer attempt refuses restoration and leaves the decision
standing. Captured uncommitted work remains on its recorded ref; checking out
the branch does not recover it. The development manager decides what follows
such a refusal.

The restoration writer holds the directories open while creating files and
registration data; replacing a root with a symlink cannot redirect its writes.
Existing index and export files are replaced with new files, preserving the
contents of files hard-linked elsewhere.
Restoration refuses checkout filters selected by the recorded tree's attributes
because committed objects alone cannot prove those filters' output was recovered;
unused filter definitions do not refuse restoration.

The last reading the sweep takes — after every settlement above and before the
runs it continues, below — is whether anything is happening at all. When
no developer run has started or ended for `--stall-after` — ten minutes by
default — the tracker reports work ready, the scheduler's own records show it
waiting that long too, and no hold, no still-moving run, no provider usage window
and no move onto a new build within its limit accounts for it, that is recorded against the product as a stall and said here.
The stall is counted from the later of the last run start or end and when the
scheduler's records date the wait, so work that has just become ready after an
idle spell, or that a just-restarted scheduler has not yet pulled, is not a
stall
([when nothing happened at all](#when-nothing-happened-at-all) says more):

```
nothing has started on this product for 2h14m0s, with 3 item(s) ready
  the session choosing work last recorded watching at 2026-08-31 23:05 PDT, and has said nothing since
```

The second line is the one to act on: a session whose last word was `stopped`
wants starting, and one still claiming to be `watching` wants killing first. A
machine that is behaving says nothing here at all. Where the record goes and why
this is the sweep that writes it is
[when nothing happened at all](#when-nothing-happened-at-all); what it costs is
one tracker read per sweep, and only on a sweep where nothing else already
accounts for the quiet.

Repeating the whole thing is safe — a settled run is no longer outstanding, a
branch already level with the remote has nothing to catch up to, cleanup over
artifacts that are already gone does nothing, and a stall already standing is not
recorded twice. A run another process still holds
is left to that process, and a run `yoyo run` can continue on its own — one
inside its repair loop, one paused for a provider usage limit whose deadline
has not passed, one parked on an
[operator pause](#pausing-everything-and-resuming-it) that still stands, and,
one paused for work its item depends on, for as long as that work is open,
one a watch session
[stopped for its own redeploy](#a-session-draining-to-restart-into-a-deployed-build),
and, for the half hour below, one whose provider the harness stopped on time,
one paused for an [unresolved
directive](guides/conversation/steering-the-work.md#directives-and-the-work-they-pause), one parked on a
tracker that would not answer, one waiting out a provider nobody could reach,
and one parked on an operator pause since lifted — is left exactly as it is for
that command to pick up. A run paused for a usage limit whose deadline has
passed with no process serving the wait is the one the sweep
[continues itself](#waiting-out-a-provider-usage-limit), as the last thing it
does, and a run paused for work its item depends on is continued by a watching
`yoyo work` session at the first pull after that work closes
([how work flows](guides/work/running-an-item.md)).

**A run whose process vanished is settled here, and nobody edits its record by
hand.** A run whose provider [the harness stopped on time](#when-a-provider-stalls-or-runs-out-of-budget)
is left in flight to be continued, and so is a run parked on anything else its
process returns from and exits over — an unresolved directive, a tracker that
would not answer, a provider nobody could reach, an operator pause since
lifted. Nothing continues any of those on its own; a run
nobody typed `yoyo run` for therefore goes on reading as running with no live
process behind it and no ending ever recorded. The sweep settles one of those,
whatever it was parked on, once thirty minutes have passed since its record last
moved with nothing continuing it — measured, for a provider nobody could reach,
from the probe it recorded — and the lease it takes to settle a run is what says
no process holds it, since a continuation somebody did start would be holding
that lease. It ends the run and records the cause as outside the work, rather than
as a verdict on anything. The run's record
and the work item both carry what the sweep observed and nothing more: that no
live process held the run, that no ending was recorded, when the record last
moved, and what the run was parked on. Three parks are left out, because each
has something else that ends it: a usage limit or an overloaded provider, which
the sweep's own last step continues once its deadline passes; work its item
depends on, which a watching `yoyo work` session continues at the first pull
after that work closes, however long it stays open; and the operator's pause
while it still stands. Until the sweep settled every park nothing continues (yoyodyne-ifd.428.49), only a provider stop was
settled here, and on 2026-09-26 a run parked on a dependency held developer
slot 1 for twenty hours while every sweep reported it resumable
([the diagnosis](diagnoses/yoyodyne-ifd-428-49-dead-run-held-its-slot.md)).
A dependency park was settled here too from then until the watch came to
continue it (yoyodyne-ifd.428.51); a stop recorded on such a run is still
honoured here at once. The branch and worktree are left
exactly as a stopped run's are, the item is blocked with that account, and the
stoppage goes on the triage docket, so a repair-continue the development
manager decides about it carries out as it does for any stopped run — on the
change the run already has, in its own worktree and developer session. Both
shapes of stoppage are carried out: a run stopped inside its repair loop, with a
failing check or the reviewer's findings handed back to it, is continued on that
failure; one stopped in its first attempt, with nothing handed back, is
continued at the attempt it was stopped in, and counts no review round and no
repair attempt because a stall judges nothing; one stopped at its review or its
checks after the attempt finished is continued at that step, with no developer
invoked — the entry says which, and
[what a stall is owed](#when-a-provider-stalls-or-runs-out-of-budget) is the
whole of it. A first stall of a provider stream that went silent, including
during a repair already underway, is the exception to waiting on her: the
harness continues it
itself at a watching session's next pull, once per run, and only a second
stall is hers — [the same section](#when-a-provider-stalls-or-runs-out-of-budget)
says how. The
slot the run was holding and the in-flight guard's hold over the items beside it
release with the record going terminal. `yoyo status <item>` reads the run as
`stopped` with that reason under it. Whether the round it ends spent anything
is decided as every round ended from outside the work is: one that left a change behind spent
what it spent, and one that left nothing gives back the repair grant that bought
it. What you never do is open a run's JSON and change `status` yourself: a
record edited by hand carries no account of who ended the run or why, the
docket and every status surface are derived from the record rather than from
the edit, and the sweep already writes the whole of it on the next
`yoyo reconcile`.

**A command that reads runs settles a run whose process is gone first, so a
project with no watch is not left reading it as running.** The sweep above runs
in every maintenance pass of a watching session, but a project run by hand has
no watch, and nothing ran it until somebody typed `yoyo reconcile`. So `yoyo
status`, and every other command that reads runs — `triage`, `cost`,
`invocations`, `doctor`, `dashboard`, `chat`, `agent`, `slack`, `queue`,
`gate`, `landing`, `epic`, `exchange`, `intervention`, `tracker`, `project`,
`conformance`, `merge-check`, `forge-check`, `pull-request` and `model-trial` —
looks first at every run in flight. Each one whose worker's process is shown to
be gone — it exited, its process number now belongs to another process, or the
program it ran was replaced — is settled through the sweep's own settlement of
that run, under the run's lease, exactly as `yoyo reconcile` would settle it: a
run parked on something is left or ended on the same terms as above, and a run
that was working when its process died is ended with its branch and worktree
kept, its item blocked for the development manager, and no repair attempt
charged. `yoyo status` then opens with a line naming the run, what showed its
process gone, and the time it was found in local time with its zone, and its
listing reads the run as what it now is; `--json` carries the same under
`process_gone`. Every other command says the same lines on standard error, so
its own answer is unchanged. The commands that act on a run themselves — `yoyo
run`, `resume`, `stop`, `work` and `start` — do not settle first, because
settling would change what they were asked to do: `yoyo run` on an item whose
run died continues that run. Nor does `yoyo tracker export`, which the
repository's pre-commit hook runs inside a commit: settling a run writes the
tracker, and a process that held the tracker's write lock while it committed
would have its own hook wait on it until the commit was refused, so the export
only reads and the next command outside a commit settles what it would have.
The harness's own commits run with Git's hooks turned off, so they never run
the export at all. A run whose worker can be shown neither alive nor
gone, or whose program is still running with nothing holding the run, is left
to the sweep.

**A stop asked for on a run with no process behind it is honoured by the sweep,
at once.** A stop — yours, or one the development manager decided — is read by
the run's own process at the run's next step, and a run whose process is gone
reaches no step. So the sweep reads it too, before anything else it decides
about an in-flight run: a run whose lease it can take and that somebody asked
to stop is ended there and then, without waiting out the half
hour, exactly as the run would have ended itself — `cancelled`, its branch and
worktree left where they are, the stop and who asked for it on the item, and, for
a stop she decided, the stoppage docketed as settled by her decision. The slot
is free as the record goes terminal. `yoyo reconcile` says `cancelled` against
the run, with the stop's own words and that the sweep ended it in the dead
process's place. The one exception is a run whose checks have already passed on
the change it holds: cancelling it would throw away a change that has earned
its checks (a run still waiting for GitHub's has not), so the sweep records the stop as having arrived late, keeps the
change, and settles the run as it would any run in flight, leaving it for its
own pipeline to carry on to its review.

**A re-run claim spent on a run that bought nothing goes back by the
development manager's decision, and nobody edits the claims by hand.** A re-run
the development manager decided is carried out once per stoppage: the harness
records a claim against the stoppage under
`<state root>/projects/<product id>/state/reruns/` before the fresh run starts,
and the claim counts as spent whatever the fresh run came to. The harness gives
a claim back by itself only where it can prove the fresh run bought nothing —
the run was refused before it was reserved, the environment refused it before
any agent of it ran, or it ended before it took the work item, its tracker claim
refused or never confirmed ([triage thresholds](configuration.md#triage-thresholds)
says which). A fresh run that died after taking the item, while its worktree
was being prepared, with nothing classifying why, is not provable that way, and
neither is a give-back the harness tried and could not write. Such a claim stays
spent, and her re-run decision reads as carried out by a run that did nothing.
What happens next is hers to decide and the harness's to carry out:

1. **It is put in front of her.** The docket entry of the fresh run the claim
   was spent on says which claim started it — the stopped run the re-run was
   decided about, when the claim was taken, and the decision it carried out —
   and what spending it cost: how many of the item's decided re-runs now read as
   carried out, so the stopped work is not run again on the decision that stands.
   A claim the harness could not give back is recorded as spent on its fresh run
   so the entry can name it. Where no fresh run was ever recorded — the run was
   refused before it was reserved and giving the claim back could not be saved —
   the claim is named on the stopped run's own entry instead, which comes back
   onto her list, though her re-run decision had closed it, until she decides
   about the claim.
2. **She decides, in her conversation.** `give-back-claim` gives it back;
   `leave-claim-spent` leaves it spent, and the fresh run's stoppage is still
   hers to decide. Each names the item and the fresh run (or, where no fresh run
   was recorded, the stopped run the claim was taken for), carries her reason,
   and spends nothing. The decision is written onto the claim itself with who
   decided it, in which conversation, on which turn, and why, and noted on the
   item. A give-back also closes the fresh run's docket entry, since running the
   stopped work again is the answer to it.
3. **The harness carries it out.** A watching `yoyo work` session gives back
   every claim she decided to give back at its next pull, outside the developer
   slots, before it reads what decisions are outstanding. `yoyo triage give-back
   <run-id>` does the same now:

   ```sh
   ./bin/yoyo triage give-back run-d234e83c6c426420648e95a01f9e5211
   ```

   Either way the claim's record keeps the give-back — her decision and its
   reason, the run it had been spent on, who carried it out (`the harness's
   watching session`, or `<you> with yoyo triage give-back`), and when — and the
   item is told. Her re-run decision is then outstanding again, and the next
   pull carries it out under every gate a re-run already asks; the stoppage's
   record keeps every earlier give-back when it is claimed again.

A give-back is refused, with nothing written, where no give-back decision
stands on the claim, while the run the claim was spent on is still going, and
where the item has been run again since by some other run — giving the claim
back then would start the item a second time; the decision is then hers to
change. `yoyo triage give-back` is also refused from any process the harness
launched for a role, including a shell an agent opened. Editing or deleting a
file under `reruns/` by hand is never the recovery: a claim changed that way
carries no account of who changed it or why, and the docket, the carry-out, and
every status surface read the record rather than the edit.

### One run record that will not read

A run record can stop reading: a newer build wrote a value the build reading
it does not know, or the file was damaged. One such record does not empty
everything that lists runs.

- **What you see.** The dashboard's standing and `yoyo status` read past it.
  The running panel lists every run in flight that reads, and every other
  section that lists runs does the same. The record is named among the
  **Problems** and on the needs-a-human line as an **unreadable run**:
  the run, its file under the product's state, and what refused it. It is the
  development manager's to look into.
- **What acts on runs.** The scheduler, reservations, reconcile, and the
  development manager's list of stopped runs never act on the record and never
  take it for a run that finished. A record whose readable part still says the
  run ended is left out of what they count. One that may be a run still going
  makes the listing they read refuse rather than count it as absent, because a
  run counted as absent is one a second start could duplicate.
- **What clears it.** The harness reads the record again as soon as its file
  changes, so the record put right, or the product moved onto a build that
  reads it, clears the entry. The harness also rebuilds the index of run
  records by itself when an entry in it will not read, as a watch session
  starts, and on every maintenance pass. Nobody has to remove
  `.run-index.json` by hand.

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
convergence sweep [`yoyo reconcile`](#recovering-interrupted-runs) runs. Both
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
is neither [the brake](#pausing-everything-and-resuming-it) nor an intake hold
somebody placed: it counts nothing, nobody placed it, and `yoyo release` does not
lift it. `yoyo status` names it on its "Needs a human" line as yours, with this
section as what settles it:

```text
Needs a human (1):
  Yours to decide (1):
    the target branch main will not catch up to the remote's, so the harness chooses no work for it: main on origin is at 9f1c2ab, which does not contain the local main at 4d7e805; only a person can say which history is right; 1 promotion refused since 2026-09-21T08:00:00Z — the operator's — follow "Unwedging a target branch that diverged from the forge" in docs/operations.md, and the next `yoyo reconcile` that finds the branches converged lifts it; nothing needs releasing (the operator's because it is saying which history is right on a target branch that diverged from the forge, which needs rights on the protected branch no role holds)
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
the remote ([configuration](guides/configuration/publishing.md#a-protected-target-lands-through-its-pull-request)).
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

## Where things stand, in five answers: the summary

`yoyo status` opens with a summary, and the dashboard opens with the same one
at the top of its page. While the harness is paused on the provider's usage
limit, the sentence saying so comes first, above the summary, so the cause is
still the first thing you read. It answers five questions in ordinary words, so you can
see where things stand without reading run records.

While something refuses every new run start, the summary's first line says so,
ahead of its heading on `yoyo status` and at the top of the summary on the
dashboard: what is refusing, since when, what happens next, and who can clear
it. Four things refuse every start, including a run you name: your hold on all
harness activity, the provider answering nobody, the provider holding every
role on its usage limit, and the machine refusing runs, such as a primary
checkout with uncommitted changes in it:

```text
No new run can start: uncommitted changes in the primary checkout (.yoyodyne/config.yaml); commit or stash to release (since 12:13 PST) — next: runs are retried at the next poll once the refusing condition clears; waiting on the harness
```

Who it waits on is [the ownership registry's](#who-owns-each-kind-of-entry)
answer. Where that is you, the same line is also listed under **Needs your
decision**, unless that answer already carries it as your hold or the provider
login. The line is gone at the first reading after the condition clears. An
intake hold, a full machine, or a watch session that is idle or not running
stops only the choosing of the next item, and is said where the four lines
below say why nothing is being chosen.

With nothing refusing, the summary reads:

```text
Summary, today, since 00:00 PDT on Sunday October 25 (read at 20:00 PDT):
  Landed: 2 code changes
    - (P1) Fix the tile (ex-7) (19:00 PDT)
    - (P2) Name the slot (ex-8) (17:00 PDT)
  Documents published: 1 document
    - V1 goals (18:00 PDT)
  In progress: 2 runs
    - (P1) Retry the merge (ex-1) — in review; latest: the checks passed (19:00 PDT)
    - (P2) Name the stop (ex-2) — being developed; latest: the review returned 2 findings, and the developer is answering them
  Blocked: 2 things waiting on somebody other than you
    - Run not finished, 3 times, on (P1) Keep the branch (ex-4) (latest 18:00 PDT) — next: settle the run; waiting on the harness
    - 2 wait on the development manager's decision about a stopped run — next: she decides what becomes of each stopped run; waiting on the development manager
  Ended without landing: 4 runs
    - 3 runs: the checks kept failing or could not run (latest 19:00 PDT)
    - 1 run: a check ran past its time limit (15:00 PDT)
  Needs your decision: 1 thing only you can do
    - Provider unavailable (18:00 PDT) — next: log in to the provider again; waiting on you, because it is a credential or account only a person holds
  Cost: $12.30 across 40 provider calls
```

- **Landed** and **Documents published** are what reached the target branch
  in the period, code changes apart from the confirmed documents a role wrote,
  each with the time it landed.
- **In progress** is each run with the newest result about its change: the
  checks passing or failing, a protected file refused, or the review's
  verdict, and "no check or review result yet" before any of them. After the
  runs come the approved changes waiting to land in a merge queue, each with
  its place, such as "waiting to land: number 2 of 13 in the merge queue for
  main", and where the queue is in the middle of verifying or landing it, that
  too. A change the queue handed back is not listed: the run or role it went
  back to has it.
- **Blocked** is everything waiting on somebody other than you, each with who
  it waits on and what happens next, as [the ownership
  registry](#who-owns-each-kind-of-entry) answers for it. While epic mode is
  on, an entry for work outside every open epic is left out: that work waits
  by design until it is added to an epic, and
  [the Blocked list](#the-blocked-list-in-groups) shows it in a group of its
  own. **Ended without
  landing** is the runs that stopped in the period, one line per cause, each
  cause in the same words the rest of the harness uses for it. A run whose
  approved change is waiting in the merge queue has not stopped and is never
  counted here; if the queue loses the change, the run fails and is counted
  then.
- **Needs your decision** is only what is yours: an entry the registry gives
  you for a reason on its closed list, and a decision a role made that needs
  your hand to carry out. Nothing else is put to you here. A document waiting
  for your approval, a proposed change to a document, and a question a role
  stopped to ask you are each a line of their own, never a count, with
  [what you decide from](#what-each-decision-says) printed under it. A step
  only you can take is a line of its own too, naming the item it is about (or
  the report that records it, where it names no item), what its record asks
  you to do, command included, as its next step, and the reason recorded for
  that step: an epic add you owe under your own hold and a credential step on
  another item are two lines, each in its own reason. Two such steps are one
  line, with a count, only where they ask the same thing about the same item.
- **Cost** is what the period cost, as `yoyo status --spend` and the
  dashboard's spend box price it, with "at least" where some records could not
  be read.

The same thing seen several times — the same kind of thing, waiting on the
same role or part, ended by the same step, and for a step only you can take
also about the same item for the same reason — is one line with its count and its
latest time, and so is every run that stopped for the same cause. Every time is
in this machine's local zone, with the zone named.

The summary names no run, no stop cause by its code, and no configuration key.
Those are kept behind each line: `yoyo status --detail` prints them under it,
and on the dashboard each line's **Detail** button opens them. An answer whose
records could not be read says "could not be read just now", and the detail
says why.

The period is today, from local midnight, by default. `yoyo status --since
week` counts what landed and what it cost over the last 7 local days instead,
and the dashboard's **Last 7 days** button does the same. What is in progress,
blocked, and waiting on you is always as it stands now. `yoyo status --json`
carries the summary under `summary`, and the dashboard reads it from
`/api/summary?since=today` or `?since=week`.

## Where the harness stands: the four lines

Under the summary, `yoyo status` prints four lines, all four every time:

```text
Running (2 developer runs):
  (P1) The four-line status: running, working, not-startable-with-reasons, needs-a-human (yoyodyne-ifd.194) — developing, on claude-opus-5 at medium effort, 12m elapsed, $3.41 so far
  (P2, reliability) The invariant loader skips the directory README, as everything else already documents (yoyodyne-ifd.201) — reviewing, 3m elapsed, cost unknown (its event log is gone)
Working (1 conversation):
  product-manager — product-manager, on claude-opus-5 at medium effort, a turn in flight for 40s after 270 recorded turns
Not startable (4 of 7 admitted items; 1 awaits the development manager's decision, 1 awaits the harness carrying out a decision already recorded):
  - 1 ready, waiting for a developer slot; 2 slots, all taken — not counted as not startable: the harness starts the next one as a run in flight finishes, and nothing is asked of anybody
  - 1 waits on the development manager's decision about a stopped run — next: she decides what becomes of each stopped run: a repair, a re-run, a wait, a re-scope, or an escalation; whose: the development manager's
  - 1 waits on the harness carrying out a decision already recorded — next: the harness acts on the recorded decision — a repair, a re-run, or a re-armed merge — at its next pull; whose: the harness's
  - 1 waits on other items — next: the harness pulls each once the work it waits on lands; whose: the harness's
  - 1 is parked by the Lead Product Manager — next: she releases each once what it was parked for is settled; whose: the Lead Product Manager's
  - nothing here is the operator's: under their rule of 2026-09-26 only a change to the fundamental goals is, and nothing here waits on one
  (P1) The status probe observes leases without acquiring them (yoyodyne-ifd.200) — waiting on yoyodyne-ifd.199 (P1: Harness-invoked sessions carry no plan-mode workflow: session mode is set per role)
  (P2) The architect rules whether bin/yoyo-status is bound by the one-read-model invariant (yoyodyne-ifd.212) — parked, so no pull selects it however far the queue drains: the design is being reworked
  (P1, reliability) Interactive sessions get the notes-writer guard: the uncovered loss population (yoyodyne-ifd.153) — held since 2026-09-12 09:40 PDT, 3 days ago; run run-5035c832 stopped on it and its change is preserved (branch and worktree checked and there), so a fresh run would start over on top of work that is still there; the development manager decides what happens to it, and nothing pulls it until she has
  (P1) The release gate commits the tracker's derived exports instead of refusing on them (yoyodyne-ifd.150) — held since 2026-09-15 07:05 PDT, 5 hours ago; run run-a17c9b40 stopped on it and its change is preserved (branch checked and there), so a fresh run would start over on top of work that is still there; the development manager has already decided what happens to it, so what is outstanding is the harness carrying that decision out rather than a decision
Needs a human: nothing
Waiting on the Lead Product Manager (1):
  directive directive-4f2c… is unresolved: which branch does this land on? — the Lead Product Manager's — the work it affects waits until `yoyo directive resolve` settles it
Waiting on the development manager (1):
  1 admitted item awaits the development manager's decision — the development manager's — nothing pulls a stopped item until she decides what happens to it
Waiting on the harness (1):
  1 admitted item awaits carry-out of a decision already recorded — the harness's — the decision is made, and what is outstanding is the harness acting on it
```

Every work item the lines name is shown with its priority, labels, and title
as the tracker holds them when the lines are read: an item a line lists is named
`(P1, reliability) Title (id)`, and an id inside a reason or a directive is
followed by the item's state. One the tracker does not hold says so, and when
the tracker cannot be read each is marked as unreadable.
[Reporting](guides/reporting/names-and-wording.md#every-work-item-with-its-priority-labels-and-title)
has the rule.

- **Running** is the developer runs in flight, each with its item, the phase it
  reached, how long it has been going, and what it has spent so far. A run whose
  evidence cannot be priced says so; it is never reported as free. Where any
  [developer slot prefers a label](configuration.md#a-developer-slot-that-prefers-a-label),
  each run also says which slot it is in and what that slot prefers — `, in
  developer slot 1 (prefers the dashboard label)` — and each free slot is named
  under the runs with its preference, `developer slot 3 is free and prefers no
  label`, so the next pull's first choice is readable before it is made. Which
  slot a run is in is the slot its record names where it names one, and is
  otherwise read off the labels the run recorded at its claim, by the same
  derivation the scheduler fills the free slots from, so the slot this line
  calls free is the slot the scheduler will fill. Where no slot prefers a
  label the line reads exactly as above.

  **A developer slot the scheduler left empty while ready work waits is said
  as a problem.** Each time a watching scheduler leaves a slot empty while
  open, ready work no run carries is waiting, it records why on the watch log —
  a pull that fills some free slots says why about the ones it left, not
  counting the item it has just started as ready work still waiting —
  and records it again only when the reason changes. The reason is one of five:
  a hold on new work, naming who placed it; a rule keeping work out, naming the
  item it kept out — work overlapping a run in flight, an item already tried,
  the provider's limit, a restart onto a new build, or the limit on pull
  requests waiting for a person; a slot still counted as taken, naming what it
  is counted for; no eligible item, with why the first ready items were passed
  over; or not known, which is never left blank. The line names it in its head
  and under the runs, opening on `problem:`, with since when and whose move it
  is, and lists each ready item passed over with why. It is said only once
  ready work has waited beside an empty slot for the stall alarm's bound, ten
  minutes, counted from the first account of the stretch after the scheduler
  last found no slot empty, so a slot the next polls fill is not a problem.
  An account written before a restart is not said while the restarted
  session has not made its first pull, and no account is said while the
  scheduler is moving onto a new build within that move's limit, which the
  stall reading below takes from the same watch log lines. It is dropped once the
  scheduler finds every slot filled or no ready work left, once its session
  stops, or once this reading finds every slot taken. The health check the
  development manager's passes carry lists it as a condition, with the same
  reason.

  When the scheduler finds no slot empty it says which of three things it
  found, on the same log line: every developer slot counted taken, naming the
  first five runs it counted and calling a start of its own with no run on
  record yet just that; every free slot filled; or no ready work a slot could
  take. A line that only said no slot stood empty could not tell a full
  machine from an empty queue. It says it again whenever what it found
  changes, including the runs it counted.

  A run waiting on GitHub's checks holds no developer slot, and neither does a
  decided recovery the scheduler fires with no slot free. It fires one so the
  recovery's own capacity check records that the slots are full, and that start
  is never counted against a slot until its run is on record. Until
  yoyodyne-ifd.428.164 it was counted at the next pull while the tracker kept it
  waiting, so that pull read full too and fired the next decision the same way,
  and ready work did not start for hours while both slots stood empty on record.

  The scheduler counts a slot taken only for a run working in it. A start of
  its own is not counted once its run is recorded waiting on GitHub's checks or
  on other work, or once that run has ended — its approved change admitted to
  the merge queue, or stopped with its change kept on its branch — even while
  the run's process is still finishing, such as writing to a slow tracker. A
  run recorded waiting is not counted either once its process has finished and
  is waiting for the scheduler to take its ending back: the scheduler takes
  back one ending each time it waits, and none after a pull that started work,
  so on a slow tracker that could take several pulls, while the health check
  already counted the slot free. A run whose change the merge queue has taken
  is recorded as ended before its note goes to the tracker rather than after,
  so it holds no slot while the tracker keeps it waiting. Each such item still has its run standing over it,
  so it is never started a second time.

  When the scheduler's last word is that no slot stands empty, yet this reading
  finds a slot free, ready work startable, and runs waiting on GitHub's checks,
  and that has stood for five minutes, the reading says it itself: no run is
  working in the free slots, what the scheduler last counted the slots taken
  by, and that the runs waiting on GitHub hold none, naming each of them. The
  development manager moves it, because the scheduler and the reading disagree
  about the slots.

  ```text
  Running (2 developer runs, and developer slot 3 empty while ready work waits):
    …
    problem: developer slot 3 left empty with 2 ready items waiting, because of a rule keeping work out: a rule keeps yoyodyne-h0ou out: sequenced behind work in flight: … This has stood since 2026-11-09 18:17 PST (1 hour ago), and it is the harness's to move: nothing: the slot is filled at the first poll after what keeps the work out ends
      passed over (P0, reliability) Provider search path (yoyodyne-h0ou): sequenced behind work in flight: …
  ```

  While epic mode is on, ready work outside the epics the operator named is not
  work a slot could take, so a slot left empty over only that work is not said
  as a problem and the health check does not report it. That holds for both
  accounts: the scheduler's, and the one this reading makes itself while runs
  wait on GitHub's checks. Where no member of an open epic is ready, neither is
  said, and the line under the running line says the slots are free because
  nothing in the epics is ready to start, and lists what each epic's members
  wait on, as the epic's own lines in `yoyo status` say it; a member whose run
  waits on GitHub's checks is named as that. The dashboard says the same under
  its free slots. A member that is ready while a slot stands empty is still
  said as the problem above, counting only the ready members of the open
  epics, never the ready work outside them.

  A member waiting on a step of a role that was woken for it until its passes
  ran out, so that no pass starts for it again, waits on nobody who will move
  it. Then the line says the free slots are a problem, not that they are
  expected, and the step's own line under it names the member, the role, the
  step owed, since when it has waited on that role, how many of its passes
  ended without taking it, and since when no pass has started for it. The same
  step is listed under its role on the needs line of `yoyo status` and among
  the stalled problems on the dashboard, as an `epic-step-not-taken` entry,
  with `yoyo epic send-back` named where the work moved up from another role.

  ```text
  Running (1 developer run):
    …
    2 developer slots are free because nothing in the epics you named is ready to start, and while epic mode is on nothing outside them starts. This is not a problem; the members wait on:
      in (P1) Batched landings (yoyodyne-ifd.429.267), waiting on the forge: (P1) Piece 2 (yoyodyne-ifd.429.267.2): its pull request waits for GitHub's checks
  ```

  ```text
  Running (nothing):
    2 developer slots are free because nothing in the epics you named is ready to start, and while epic mode is on nothing outside them starts. This is a problem: 1 step a member waits on was not taken by the role woken for it, and no pass starts for it again; the members wait on:
      in (P0) Factory health (yoyodyne-fh), waiting on the Lead Product Manager: (P0) Count the stops (yoyodyne-fh.3): closed without its change having landed. It has waited on the Lead Product Manager since 2026-12-04 10:15 PST, 2 passes of the Lead Product Manager ended without taking it, and no pass has started for it since 2026-12-04 12:20 PST, so this is a problem
  ```

  **A run with no process behind it is named as one rather than as running.**
  Its record says `running` until something writes its ending, and a process
  that dies writes nothing, so it stays on this line, but in place of the
  phase the line says so, with what ends it, and the head counts it.

  Whether it still holds its developer slot depends on what became of its
  worker. Where the worker's process is shown to be gone — it exited, its
  process number now belongs to another program, or the program it ran was
  replaced by a restart — the run holds no slot: the scheduler and the
  reservation count that slot free and fill it, and the line says so, in its
  head and against the run. Two such runs still hold their slot: one its
  session stopped for a restart, whose slot is kept for the session that comes
  back and picks it up; and one whose worker cannot be shown gone or present, so
  the configured number of developers is never exceeded, until nothing has
  held or written the run for thirty minutes. A run whose program is still
  running with nothing holding the run's lease keeps its slot only for the gap
  between one step of a run and the next: once nothing has written the run for
  ten minutes, the slot is given back even though the program is alive, and
  the same is done at once when the last thing written on the run is a
  refusal, such as the main checkout carrying files the harness does not own.
  A run that holds its lease keeps its slot however long it works.

  At every pull, and so as a scheduler starts, the harness frees the slot of a
  run whose worker is shown gone, cannot be shown either way and has gone
  that quiet, holds no lease while its program lives and has gone ten minutes
  without a write, or was refused as its last write. Under the run's lease it ends each provider attempt whose process
  has stopped as interrupted, leaves open and names one it cannot show
  stopped, and writes on the run what it freed and why, and adds a note to the work item with the run, the time in local time with its zone, and the reason; a refusal is said as a refusal, not as a vanished process. The run then holds no
  slot, by number or in the count, until a repair or a continuation takes it up
  with a new worker. If another run has claimed its slot number by then, it goes
  on in the lowest free slot and records that slot, the one it moved from, and
  why, which its history and its status line say too;
  a run that keeps its slot's endpoint pair moves too and is switched to the
  new slot's own endpoints, with both recorded, so no slot runs another slot's
  pair. The pass's summary names each release, and the health
  check the development manager's passes carry lists the run as a condition of
  hers, beside the list of what holds each developer slot, since when, and why.

  ```text
  Running (2 developer runs, 1 with no process behind it, 1 holding no developer slot):
    yoyodyne-ifd.428.34 (…) — no process can be found behind it: no process holds it, and nothing has been written to it since 2026-09-26 18:05 PDT; recorded as checking; it holds no developer slot; `yoyo reconcile` settles it — a parked run once its record has not moved for 30m0s — and `yoyo run yoyodyne-ifd.428.34` continues it before then, 20h02m elapsed, $41.20 so far
  ```

  What ends it depends on what it was parked on, because the
  [sweep](#recovering-interrupted-runs) does not settle every park. A run
  parked on your pause says the sweep leaves it alone while the pause stands,
  that `yoyo run` continues it, and that the sweep settles it once the pause is
  lifted. A run waiting out a usage limit or an overloaded provider says the
  sweep continues it once its deadline passes, and names the deadline. A run
  paused on work its item depends on names that work and says a watching
  `yoyo work` session continues it at the first pull after it closes. A run
  waiting on GitHub's checks says the watching session continues it once
  GitHub has answered; one that GitHub had already answered and that was taken
  up again and let go of says the sweep settles it once its record has not
  moved for the grace, as it does every other park. Every other run says the
  sweep settles it. Where the last sweep tried to settle the run and could not,
  the line adds why, in the sweep's own words.

  Whether a process is behind a run is observed rather than taken, the way the
  Working line below observes a conversation: a process that takes a run's
  lease writes down which process it is beside it — its number and the start
  time the operating system reports for it — and a reading checks that process
  is still there and is still the one that started then, so a number the
  operating system has handed to another process does not read as the holder.
  A holder killed outright leaves that stamp behind,
  and the run reads as having no process at once. A run with no stamp at all —
  a park whose process let go of it and exited — reads so once neither its
  record nor its event log has been written to for half an hour, which is also
  what keeps a run from a build older than the stamp, still working, from being
  called dead. `--json` carries the first sentence as the run's `no_process` and what ends it
  as `no_process_remedy`, which the dashboard's card prints.
- **Working** is the persona conversations with a turn in flight, which nothing
  counted before this: a conversation is not a run, so a machine spending money
  on six persona turns used to report nothing running at all. The advisory hold
  is what decides, because it is the only thing that actually knows. It is
  observed rather than taken: the process holding a conversation writes down
  which process it is, and a reading checks that the process is still there. A
  status that took the hold to find out — which is how this was first built —
  would refuse a chat that asked for its own conversation in the same instant.
  A turn waiting out a provider usage window or an unreachable provider releases
  that hold. Working lists it as waiting, naming the conversation, process, and
  cause, separately from turns the provider is answering. The turn takes the
  hold back and reloads the conversation before asking again.
- **Not startable** is each admitted item that cannot be started now, with the
  refusal that stops it — the queue's own account where the queue has one, the children
  where an item's unfinished children already carry its execution, the directive
  where a directive pauses the work, and otherwise what has stopped the harness
  choosing at all. The coverage is the scheduling pass's own derivation rather
  than a second reading of it, so a decomposed epic is refused here in the same
  words the pass passes it over in, with the covering children named: the
  tracker reports an epic and the child doing its work as equally pullable, and
  a status that only asked the tracker showed the epic as work about to be
  started and merely stalled, which sent whoever read it after a stall that was
  not one. That last one comes from a closed set of named reasons, each
  of which says who it is waiting on: the operator's hold, a held intake, a
  target branch the harness will not catch up to the remote's, a provider
  nobody can reach, a session waiting out the provider's usage window, a live
  watch session retrying a read of the harness's store that failed, a live watch
  session that has found nothing it can start, a session
  [restarting into a build deployed over it](#a-session-draining-to-restart-into-a-deployed-build),
  no watch session running any more, and a product no session has ever watched.
  A retried read is the harness's move and is never said as idle: the queue was
  not read, so nothing is known about it, and the session line above the runs
  says `retrying a failed read of the harness's store` rather than `idle` for as
  long as the read goes on failing. An idle session, a restarting one, and no
  session are named apart on purpose — telling you to start a session you are
  already running, or one that is on its way back, sends you to the wrong place.
  A provider window is named apart from all of them for the same reason and says
  `Paused on the provider's usage limit until 2026-09-05 06:43 PDT`: nobody has a move, the
  window lifts on the provider's clock, and
  reporting it as a session finding nothing to start sends you to look at a queue
  that is fine.
  It never comes from a watch session's memory of what it has already tried,
  which is a fact about one process rather than about the product. Work that is
  admitted and would be started next is not listed here at all; the count of
  admitted items beside the heading is where it shows.

  **Every developer slot being taken refuses nothing.** It is the harness
  working, and an item ready behind it is the next one started as a run
  finishes — so it is never counted in the heading's figure. It has a line of
  its own under the heading, the first of the lines opened by `-`:
  `45 ready, waiting for a developer slot; 3 slots, all taken`, saying nothing
  is asked of anybody. On 2026-09-27 forty-five such items were counted among
  "140 admitted items nothing will pull", filed under the same kind as a
  session choosing nothing, and the operator asked what they were meant to do
  about a line that said nothing will pull work that was next in line.

  **Under it, the refused work is counted by what it waits on**, one `-` line
  per group, each saying how many, what they wait on, the next step, and whose
  move that is: the development manager's decision about a stopped run (hers);
  the harness carrying out a decision already recorded (the harness's);
  admitted work the development manager decided to wait for, where her `wait`
  [named the item it waits on](guides/conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work)
  and that item is unfinished (the harness's: once the work is closed the
  stoppage is counted as awaiting her decision again, and her docket and the
  item's hold say which item closed and when, without waiting for a sweep to
  record it) — counted in the heading as well, apart
  from the stoppages awaiting her decision; an
  unresolved directive (the Lead Product Manager's: she ends it, or carries it
  into a document or an item and
  [resolves it into that](guides/conversation/steering-the-work.md#directives-and-the-work-they-pause)
  from her conversation, which ends it and lifts the pause, and `yoyo directive
  resolve` settles it too); a step
  only a person can take (the operator's, by `yoyo gate record`); ready work
  a switch or a missing session stops (whoever the ownership registry names for
  the reason — the operator for his own hold or a target branch that diverged,
  the harness for a session that is not running, the development manager or the
  harness for a hold the brake placed and the Lead Product Manager once it is
  escalated, nobody for a usage window); other items
  (the harness's, as they land); an item above them in the tracker's tree that
  waits on other work, one group per waiting item, naming it and what it waits
  on (the harness's, as that work lands); a role's conversation, one group per
  role (that role's); parked by the Lead Product Manager (hers); covered by
  other work, its own unfinished children (the harness's); and not offered by
  the tracker for a reason nothing here can read. **The last `-` line says in one sentence whether
  anything on the line is the operator's** — only a change to the fundamental
  goals or an act only a person can perform is, each a reason on his closed list
  — naming what is where something is, and
  saying `nothing here is the operator's` where nothing is. The items themselves
  follow, as before. The brief rendering the channel's hourly message carries
  keeps every `-` line with the heading, because who moves the work is what an
  unasked-for message has to say. `--json` carries the groups under
  `standing.not_startable_groups` — each with its `kind` (the queue's pile),
  `awaiting` for the two held waits, `count`, `waits_on`, `next`, `mover`, the
  ownership registry's whole answer as `ownership`, and its `items` — the sentence as `standing.not_startable_for_operator`, and the
  slot wait as `standing.waiting_for_slot`, with `ready`, `slots`, `in_flight`,
  its `items`, and the line it `says`.

  One of the queue's own accounts is an item **held**, which is the third and
  fourth not-startable lines in the example above: a run stopped on it and its
  change is still on a branch or in a checkout, its stoppage is in front of the
  development manager and nobody has decided about it, a decision about its
  stoppage is recorded and not yet carried out, an approved change the
  environment stopped short of its promotion is waiting on `yoyo triage resume`
  (or, where the tracker, GitHub, or the network did not answer, on the harness
  resuming it by itself once they answer; or, where the merge queue let the
  change go for something that says nothing about it, on the harness resuming it
  from its kept commit in the next free developer slot),
  or a run promoted its change and could not finish publishing it. A run that
  ended `failed` holding its change is the first of those exactly as a run that
  ended `stopped` is: a run that fails inside its own process hands nobody a
  blocker, so its record ends `failed` while its branch sits there — which is
  what left yoyodyne-ifd.436.4 reading as an item with nothing holding it while
  its approved change waited on a branch. The first is stated from the repository rather
  than from the run's record — the parenthesis says what was found, `branch and
  worktree checked and there` or only one of them — because the record's removal
  flags are what a sweep remembered to write, and on 2026-09-19 a hold read off
  them released yoyodyne-ifd.372 as no longer preserved. A look that could not
  be made holds the item as preserved and says why. The last of those five
  accounts is not a stoppage at all and is held for the opposite reason: the
  change is on the target branch already, so there is nothing left to implement
  and a run started against it can only find that out again — which is what
  yoyodyne-ifd.295 cost, three developer runs and three reviews deep. It says
  whether the forge merged the publication or not, and never guesses: the two
  are different things to settle. Every one of the five names the run and what
  has to be decided rather than leaving the item to its `blocked` status, because
  a status says the same word about a stoppage nobody has answered and about work
  whose every blocker closed months ago — and reading that word as a refusal is
  what hid two-thirds of the backlog on 2026-09-04.

  **Each held item says since when it has been held, and the held items are
  listed oldest hold first.** The entry opens with the moment, in this
  machine's local zone with the zone named, and how long before the reading
  that was in words — `held since 2026-09-12 09:40 PDT, 3 days ago;` — read
  from the record that holds it: the run's stop, the moment its stoppage was
  put on the development manager's docket, or her decision that stopped it.
  The held items take the places in the list they already had, reordered among
  themselves so the one that has waited longest comes first; every other entry
  keeps its place in the Lead Product Manager's order. Until 2026-09-27 the
  list said nothing of when, and a stoppage from yesterday read exactly like
  one from three weeks ago. `--json` carries the moment on each held entry as
  `held_since`, and an entry whose record names no moment carries none and says
  none.

  A held item says which of two waits it is in, because they are two different
  people to go to. **Awaiting a decision** is a stoppage the development manager
  has still to settle. **Awaiting carry-out** is one she has settled into
  something the harness then has to do — a repair handed back, a re-run, a merge
  re-armed — and has not yet acted on. While epic mode is on, one whose item is
  [outside the epics you named](#which-epics-the-factory-works-on) is counted
  apart from both, as waiting on those epics. The other three decisions she can make
  settle the stoppage and leave the harness nothing: an item told to wait, to be
  re-scoped, or escalated is held by what she decided rather than by anything
  outstanding, so it is not in the carry-out wait and nobody is watching for a
  run that is not coming. An approved change the environment stopped is in the
  carry-out wait with her having decided nothing, because the wait is named for
  whose move it is rather than for what was decided: the reviewer decided, and
  what is outstanding is the harness resuming the promotion. One rule answers that for every surface — the status
  head, the attention line, the alarm, and the next mover on the development
  manager's own docket — so one piece of work cannot be given two next movers.
  The counts are in
  the head of the line as well as against each item, so the hourly channel
  message, which prints the heads and drops the entries, still says which of the
  two the queue is full of. Reporting both as one thing is what cost 2026-09-07:
  thirty-three items read as a decision backlog for days while the development
  manager had decided every one of them and the gap was the carry-out.
- **Needs a human** is always present, and says either `nothing` or the list of
  what waits on the operator, the one human the line is named for, under two
  heads:

  ```text
  Needs a human (1, and 1 decision a role made that needs your hand, counted as the harness's missing capability):
    Yours to decide (1):
      intake is held, since …: the operator placed it — … — the operator's
    A role's decision that needs your hand (1), each the harness's missing capability rather than yours to decide:
      document document-412.1, a revision of ownership-and-the-operator written by the architect in conversation chat-a065…, waits for the operator's approval, … — the architect's decision, which needs your hand because the harness has no way yet of confirming a document written from a conversation as its kind's approval setting says, without a person: type `yoyo agent chat architect --message "approve document-412.1"`; the need ends once yoyodyne-ifd.433.21 (P1: …) lands
  ```

  **Yours to decide** is what you own: an entry the
  [ownership registry](#who-owns-each-kind-of-entry) names you for, which it
  does only for a reason on your closed list, and each entry ends on that
  reason. The line's count is this head's count and no other. **A role's
  decision that needs your hand** is what a role decided and owns, where the
  harness has no way yet of carrying the decision out for it, so your keyboard
  has to: each names the role that decided, what to type, and the work item
  whose landing ends the need — named, like every other item on the line, with its priority, labels, and title — or says no item is admitted yet. Those are the
  harness's missing capability rather than your queue: they are counted apart
  from your count, in the line's head, never under *Yours to decide*, and not
  again under the deciding role's own head below. The head is printed only
  where there is one, and *Yours to decide* says `nothing` when the only
  entries are the second kind. Four gaps make one today, each a closed value
  carried as `hand` in the registry's answer: a change proposed to a document
  whose owning role cannot decide it (`amendment-decision`; with the roles the
  harness ships, every owner decides its own, so none carries it, and no item is
  admitted to close it for a role the harness has not given the decision), a
  configuration value a role decided that only a person can write into
  `.yoyodyne/config.yaml` (`operational-configuration`, until
  yoyodyne-ifd.434.8's build lands), a document a role wrote from a
  conversation whose kind's approval setting asks for a person
  (`document-confirmation`, until yoyodyne-ifd.433.21), and a document a role
  finished and the harness confirmed that waits only for a person to put it in
  a repository the harness cannot reach, such as a companion intent repository
  missing from its configured path (`document-placement`; no item is admitted
  to close it). That last entry names the document, the item it answers, the
  repository and file it goes to, and how long it has waited; the item it
  answers is not listed as waiting on the architect's design meanwhile, and the
  entry clears by itself once the document's conversation finds it there. A raise of an item's
  cap once the development manager has used her own five is not among them:
  the Lead Product Manager grants it, and it waits under her name. An entry whose
  hand names no item is also told to the Lead Product
  Manager, as the harness's own warning in her report pile before her
  next scheduled pass, naming the role that decided, the capability the harness
  lacks, and the entry, so she admits a defect for it. It is told once for each
  entry, however many passes read it; once a build names an item that closes
  the gap, nothing more is told, and a warning about it she has not yet handled
  is recorded by the harness as needing nothing, naming that item. Everything
  else that is waiting is printed under it, one line per mover — `Waiting on the
  development manager (2):`, `Waiting on the harness (1):`, `Waiting on the
  forge (1):` — in the order the Lead Product Manager, the architect, the
  development manager, the developer, the reviewer, the harness, the forge, the
  provider, nobody's move, then a role the harness cannot name, each head
  counting its own entries and printed only where it has any. Those are not a
  fifth line: they are the fourth line split by whose move it is, so that
  nothing a role or the harness moves is said to need a human. Until
  2026-09-27 every entry was listed under `Needs a human`, and on the dashboard
  a pile of thirty-four items the development manager and the harness were
  moving read as "held for a person". The brief rendering the channel's hourly
  message carries keeps every one of those heads and drops the entries. Taken
  together, the line and the heads under it list who each thing is waiting on:
  the operator's two switches — a held intake with who
  it waits on, which for [a hold the brake placed](#pausing-everything-and-resuming-it)
  is the development manager's or the harness's rather than yours until she
  escalates it, and names the probe run while one is in flight — an unresolved
  directive, each [finding that needs your hand](#where-a-finding-that-needs-your-hand-goes)
  by name — among them each batch of recommendations an owning role argued on a
  [recurring pass](configuration.md#working-the-amendment-queue-on-a-cadence),
  one per pass, as one decision list that is yours — a
  proposed change nobody has decided, a run that ended still owing a step, a
  promotion the forge has not published, work
  marked for a conversation rather than for a run, work held by a step only a
  person can take — named with the step and the `yoyo gate record` that takes
  it — a target branch the harness
  will not catch up to the remote's, with
  [the recovery](#unwedging-a-target-branch-that-diverged-from-the-forge), a
  queue nothing is pulling from — a session sitting idle over it, or no session at all — while admitted
  work waits behind that, the provider holding every role at once (below), a
  part of the product [its supervisor has left down](#starting-the-product-and-stopping-it)
  as degraded, with the reason, a running part whose build
  [cannot read the configuration](#checking-the-installation) — the part, its
  build, and the keys, as the harness's move whichever part it is, with what
  brings the part onto a build that reads the file — a
  [recurring task whose firings keep failing before their first turn](#reading-what-the-recurring-tasks-found),
  with the failure and how many in a row, and a
  [pile of collected reports](guides/reporting/what-agents-report.md#whether-the-pile-is-draining) whose
  oldest undecided entry has been waiting more than a week, and its sibling: a
  queue of proposed changes whose oldest undecided one has been waiting more
  than a week, said as a count and an age — `44 of 51 proposed change(s) are
  undecided, the oldest raised 23d ago, against the architect's documents` —
  because the proposals are each named on the line already and a list is not
  an age. A stall over an empty
  queue is not listed: it is a state of the machine rather than something waiting
  on you, and neither is a report pile or an amendment queue that is being worked through — what is
  listed is one that is not. It carries, too, each thing a [program
  manager's lane report](guides/conversation/program-managers.md#a-program-managers-lane-report) lists
  as blocked on a human, once per item, until the operator's act is recorded
  on the record the entry cites. Each head names ten entries and counts the rest,
  except a finding that needs your hand, a Blocked on a human entry, a
  repeatedly failing product pass, and a hold the brake placed: those are
  named wherever they fall and never counted into `and N things not named
  here`, because a finding folded into a count is one that did not reach you. The unpublished promotions are the same set the
  channel's hourly line counts as awaiting the forge, read by the same
  derivation, and each says who it is waiting on: the forge's while it holds the
  merge queued with passing or running checks; the harness's when the last
  reading has failed checks to settle — with the checks the last sweep read
  beside it, since a merge
  held for checks that will not pass is [not left queued](#recovering-interrupted-runs)
  — the harness's while a queued merge's check state is unread, with the error
  and the next sweep named; a finished run that still owes a reconcile step is
  also the harness's — the development manager's once it has dropped one, the development
  manager's too for a request nothing ever asked it to merge, which is on her
  docket to arm or re-run rather than yours to merge by hand, and the harness's
  for a promotion whose record holds no request at all — the next
  [`yoyo reconcile`](#recovering-interrupted-runs) looks the request up by the
  run's branch and arms its merge. A merge withdrawn because its checks failed on
  the target itself is the harness's as well, saying it waits on the target's red
  check and naming the item filed for it, which the harness takes up once that
  closes ([above](#recovering-interrupted-runs)). An unmerged request whose record carries some
  other account and no drop is still named as the operator's. All of them leave
  the line the moment the forge records the merge and `yoyo reconcile` settles
  it.

A `document-approval` entry is a document a role wrote in a conversation that
either has not been confirmed yet or is confirmed and waits only for a person to
put it in place: which document, whether it is new or a revision,
which role wrote it in which conversation, and since when. One the harness
confirms by itself — under its kind's approval setting, or as the Lead Product
Manager's change consistent with intent — is listed under **Waiting on the
harness** as `document waiting to be published`. It needs nobody's approval,
names no command, and leaves the line once it is sent to be published. One
already confirmed that a person has to put in a repository the harness cannot
reach is labelled `document waiting to be put in place` and listed under **A
role's decision that needs your hand**. There is nothing to approve or decline:
the entry says the repository and file it goes to and how long it has waited,
and it leaves the line once its conversation finds it there. Every
other entry waits for your approval. One of those stating
the product's intent — the brief, the goals and non-goals, the operating
rules — is under **Waiting on the operator**, for a change of fundamental
intent. Any other document waits on you only because the project's approval
setting for its kind asks for a person, which is no reason on the operator's
closed list, so it stays its owning role's and is listed under **A role's
decision that needs your hand** — the architect's, for a design — naming
`yoyodyne-ifd.433.21` as the item whose landing ends the need. For either of
those that wait for you, the entry names the command that decides
it, `yoyo agent chat <agent> --message "approve document-<turn>.<n>"` or
`"decline document-<turn>.<n> <reason>"` (`yoyo chat` for the Lead Product
Manager), and it leaves the line once you have: an approved document is
handed to the reviewed run that lands it, and a declined one is settled. A
document its owner holds for sending, and one a reviewed run is already
landing, is not on the line.

An `owed-step` entry is only for a finished run with no live process holding
it. A live run in its checks, including landing checks after integration, never
appears as an ended run here. The entry carries the recorded ending and phase,
the cleanup failure, unfinished landing checks, or undelivered configuration
comparison, and the pull request with the forge's last check reading when a merge still needs settlement. Its words say
which step remains and what moves it: finishing cleanup, recording completion,
delivering a saved configuration comparison, confirming a queued merge, rerunning jobs the forge ended, waiting for a rerun
already requested, or withdrawing a merge over failed checks. A job cancelled,
timed out, or never started is rerun within the head's two-rerun limit, with the
merge left queued; a reading still awaiting that rerun spends nothing more,
even at the limit. Withdrawal follows a refusal, an exhausted limit, or a step
that failed, as [merge recovery](#recovering-interrupted-runs) describes. These are
the harness's steps, under **Waiting on the harness**, and `yoyo reconcile`
settles them. A merge withdrawn over the change's own failing check is a
stopped-run entry under **Waiting on the development manager**, with the
forge failure carried for repair; its unchanged revision cannot be re-armed.
Other dropped merges already handed back are separate publication entries
under **Waiting on the development manager**, for her to decide a re-run or
re-arm. If the same run still owes cleanup of a local promotion, its
`owed-step` entry names only that cleanup, with **the harness** as its mover;
the dropped-merge decision stays on the publication entry. A superseded
publication or one handed back for a fresh run asks for nothing and is absent,
but its run's unfinished landing checks or local cleanup still appear as the
harness's steps. Something only a person can do is named separately, with what
that person has to do; a run having ended
never makes its remaining step the operator's.

The dashboard list's grey tag and the card's heading and kind field all read
the same `label` from the model. Code identifiers remain in JSON as `kind`;
they are not the labels a person reads:

| JSON kind | Dashboard label |
| --- | --- |
| `amendment` | proposed document change |
| `conversation-carried-item` | work in conversation |
| `report` | reports waiting |
| `amendment-queue` | document changes waiting |
| `owed-step` | run not finished or merge waiting or merge stuck |
| `publication` | merge waiting or merge stuck |
| `degraded-service` | service down |
| `failing-task` | scheduled task failing |
| `config-mismatch` | service cannot read configuration |
| `service-copies` | more than one copy running |
| `hold` | work paused |
| `directive` | direction unresolved |
| `outage` | provider unavailable |
| `stall` | work not starting |
| `held-work` | work waiting |
| `operator-action` | person needed, or report to handle again |
| `product-decision` | work decision waiting |
| `human-gate` | person's step waiting |
| `untraced-pass` | findings not recorded |
| `factory-stall` | nothing completing |
| `tracker-unanswered` | tracker not answering |
| `forge-certificate` | GitHub unreachable from the supervisor's shell |
| `check-could-not-run` | check not running |
| `heavy-check-kept` | check place kept |
| `blocked-on-a-human` | blocked on a human |
| `document-approval` | document waiting for approval, document waiting to be published where the harness confirms it by itself, or document waiting to be put in place where it is confirmed and a person has to put it in a repository the harness cannot reach |
| `unreadable-run` | unreadable run |
| `merge-queue-overdue` | merge queue not moving |
| `concern` | question waiting for your answer |
| `epic-step-not-taken` | epic step not taken |

### What each decision says

Every decision put to you — a `document-approval`, an `amendment` that is
yours or needs your hand, and a `concern` — is printed with what you need to
decide it from the line alone, under the entry, one part to a line, on
`yoyo status` (the summary and the four lines), in the channel's answer, and on
the dashboard. A document waiting to be put in place is not a decision, so none
of these lines is printed for it; the summary's line for it names the document,
the repository and file it goes to, and how long it has waited:

```text
document document-4803.1, a revision of milestone-goals ("Milestone goals") written by the Lead Product Manager in conversation chat-…, waits for the operator's approval, since … — the operator's — …
  What changes: replaces the text of milestone-goals ("Milestone goals")
  Before: - [owner-attention-measure] Yoyodyne is measured by …
  After: - [owner-attention-measure] Yoyodyne is measured by … / *Supports: the human's attention goes only where it is needed.*
  Why: removes the blank line above each goal's Supports line (serves yoyodyne-utbi)
  If you approve: it is published through a reviewed run, as a code change lands, and the Lead Product Manager is told
  If you decline: nothing reaches the repository, and the Lead Product Manager is told your reason
  Why it is yours: it states the product's intent and does not say whether it changes what the goals admit or refuse, which makes it a change to the goals that the Lead Product Manager could not approve as consistent with intent, so it waits for the operator to decide
```

- **What changes** says what approving does to the repository or the work.
  For a document, **Before** and **After** are a short excerpt of the part
  that changes, read against the document as it stands in the checkout:
  the lines the revision replaces and the lines it puts there, with the
  lines the two share set aside. A new document's before is nothing. A
  proposed change says what should become true rather than the text, so it
  has no before and after: its owner writes the text if you approve.
- **Why** is the writer's own reason, with the work items it names as what it
  serves; for a concern, the kind of concern and the role's reason for asking.
- **If you approve** and **If you decline** say what each leads to. A concern
  is answered rather than approved: the two lines say what answering that the
  work should go ahead, and that it should not, lead to, and give the command
  `yoyo chat --message "answer c<turn>.<n> <your answer>"` with any answers
  the role offered, by number.
- **Why it is yours** ends on the reason from your closed list.
- **Not in its record** names any of these the record does not hold — a
  document written with no reason, a revision whose current text could not be
  read and why — rather than leaving it out.

A `concern` entry is a question a role stopped to ask in its conversation
instead of proposing work: work it cannot place under any goal, work that
would cut against one, or work that fits the goals and that it judges to be
against what the product is for. Each answer decides what the goals admit, so
it is under **Yours to decide**, for a change of fundamental intent, whichever
role asked, and it leaves the line once you answer it.

### Who owns each kind of entry

Who owns an entry is the ownership registry's answer (`internal/ownership`),
one rule per kind, resolved once as the standing is read and carried on the
entry as `ownership`; no surface works it out for itself. You are the owner
only for a reason on your closed list, and an entry no rule can classify is
the Lead Product Manager's to classify, never yours. Where a role owns the
decision and the harness has no way yet of carrying it out, the role stays the
owner and the answer carries `hand` — under **A role's decision that needs
your hand**, never under **Yours to decide**.

| Kind | Who owns it |
| --- | --- |
| `amendment`, `amendment-queue` | the role that owns the document; yours only for a change to the brief or the goals that does not say it is consistent with their intent (`fundamental-intent`); with your hand where the owning role cannot decide it |
| `conversation-carried-item` | the role the item's executor marker names |
| `report` | the Lead Product Manager, who works the pile |
| `addressed-report` | the role the report is addressed to |
| `owed-step` | the harness; the development manager where reconcile cannot settle it without her deciding what becomes of the run's work |
| `publication` | the harness while it can look up, re-read, re-run, or wait on a red target; the forge while it holds the merge; the development manager for a merge dropped or never asked for |
| `degraded-service`, `config-mismatch`, `tracker-unanswered`, `forge-certificate`, `factory-stall` | the harness |
| `failing-task` | the harness for a firing refused before its first turn; for a repeatedly failing pass, the role that resolves its failures, and yours only for a recorded person-only step |
| `service-copies`, `check-could-not-run`, `heavy-check-kept`, `product-decision`, `unreadable-run` | the development manager |
| `epic-step-not-taken` | the role the step is with, which is the Lead Product Manager once work has moved up to her |
| `merge-queue-overdue` | the development manager; yours only for a change the queue's worker stopped on the same way pass after pass because the forge refused the harness's token, or the Git remote refused its key or login (`credential`) |
| `hold` | yours for your own pause or intake hold (`own-hold`); for the brake's hold, the development manager, the harness while it carries her decision out, and the Lead Product Manager once it is escalated; the harness for the provider holding every role |
| `directive` | the Lead Product Manager |
| `outage` | yours for a lapsed login (`credential`); nobody's for a provider nobody can reach |
| `stall` | by its reason: yours for a target branch that diverged (`diverged-history`) or your own hold; the harness for a session to start or a read to retry; nobody's for waits that clear by themselves |
| `held-work` | the development manager for a decision, the harness for a carry-out or named work, the Lead Product Manager for parked work |
| `operator-action` | yours for the closed-list reason it was recorded with; the role that decided it, with your hand, where it was recorded with a hand; otherwise back to the role that handled the report, or, for an escalation, to the development manager |
| `human-gate` | yours (`human-gate`); the Lead Product Manager for a declaration nothing could read |
| `untraced-pass` | the role whose pass it was |
| `capacity-degraded` | nobody's |
| `blocked-on-a-human` | yours for the closed-list reason the program manager gave; otherwise the Lead Product Manager's to correct |
| `document-approval` | the harness for a document it confirms by itself under its kind's approval setting, or as the Lead Product Manager's change consistent with intent, until it sends it to be published, labelled `document waiting to be published`; the owning role's, with your hand, for one already confirmed that a person has to put in place, whatever its kind; yours for any other document stating the product's intent (`fundamental-intent`); otherwise the owning role's, with your hand |
| `concern` | yours (`fundamental-intent`), whichever role raised it |

A role records a decision that needs your hand with `hand` in place of a
reason of yours: a report handling, by whichever role may handle the report,
with `"hand": "operational-configuration"`. It is said to you directly once, like
any finding, and stands until a later handling ends it. A raise past the
development manager's five is the Lead Product Manager's to grant and needs no
hand: a new escalation naming `"hand": "cap-crossing"` is refused, and one
recorded before is listed under her as the one deciding.

A line with nothing in it says `nothing` in words, and a line whose records could
not be read says that instead — never `nothing`, which would be a confident
emptiness assembled from a file nobody could open. There is no fifth line and no
residual bucket: a state that will not render into these four is a bug in the
state.

**One thing is printed above them, and only one.** While the harness is waiting
out the provider's usage window, the reading opens with that and nothing else:

```text
Paused on the provider's usage limit until 2026-09-05 06:43 PDT
Running: nothing
Working: nothing
Not startable (3 of 7 admitted items):
  ...
```

It is a banner rather than a fifth line — the four are unchanged and are all
still printed — and it is there because a reading is one of the messages that
reaches you when you want to know why nothing is happening, and the reason for it
should be the first thing you read rather than the third line down beside one
item. It is the same sentence the channel says and the same one the refusals
carry, from the one derivation, and it is off the moment the window lifts.

The same place carries the other capacity state, which the session choosing
work never records because it is not the thing being refused: **the provider
holding every role at once**.

```text
Every role is paused on the provider's usage limit until 2026-09-12 20:00 PDT: all 5 agents run on opus and none names an alternate, so nothing fails over; 134 turns refused since 2026-09-08 00:38 PDT
Running: nothing
...
Needs a human: nothing
Waiting on the harness (1):
  every role is held by the provider's usage limit, since 2026-09-08 00:38 PDT, until 2026-09-12 20:00 PDT — the harness's — the window lifts on the provider's clock, and enabling failover on the agents is what would move the work onto another model before it does
```

It is read from the [refusals the harness records outside a run](#a-provider-refusal-outside-a-run)
and from the runs parked on a limit — each run's own record, since a park is
written there and not in the log — against what each agent is configured to
ask for and to fail over to: a hold stands while a refusal the provider has
not said lifts yet covers the model every agent's turn ends on — its alternate
where it names one, its own model otherwise — and at least one of those
refusals was a turn that actually stopped, or a run that actually parked,
rather than one an alternate served through. A refusal is not standing once
the provider has served the same account and model since it was recorded, or
once its conversation is no longer its role's, so a window lifted early by
added capacity ends the hold at the first served turn rather than at the
quoted reset — see [a watch session inside a recorded
window](#a-watch-session-inside-a-recorded-window). The sentence counts the two as
what they are, `2 runs parked and 20 turns refused since …`, and a run is one
refusal however many probes it makes while it waits. A refusal that names no model,
which is every one recorded before 2026-09-13, counts only where every agent
asks for the same thing, because on a project whose agents differ it cannot be
attributed — and it counts as a refusal of the model they ask for first, never
of an alternate, so enabling failover after such refusals were written ends
the hold they made rather than turning it into one over an alternate that is
being served. Unlike the session's window it is on the attention line as well,
because it is the one capacity state with a move in it: the window is the
provider's, and the configuration that let one window hold every role is yours.
Between 2026-09-08 and 09-13 the harness recorded 134 of these refusals and
said nothing about what they added up to; this is what says it. Where the
session's own window and this are both true, the session's is the banner —
it is the same fact with less inference — and the hold is still on the
attention line.

Where nothing pauses the harness on the provider, the same place says why **no
new work is starting because pull requests are waiting for a person to merge**,
once as many are waiting as
[`execution.max_waiting_pull_requests`](guides/configuration/runs.md#pull-requests-waiting-for-a-person-to-merge)
allows, naming each one by number and by its work item:

```text
Not starting new work because 5 pull requests are waiting for a person to merge (the limit is 5): #41 for (P1) Retry the merge (ex-7); ... New work starts again by itself once one of them is merged or closed.
Running: ...
```

It goes once the count falls below the limit, with nothing to release. Nothing
else is ever put above the four lines: every other reason the harness is
choosing nothing is inside them.

**Under the four lines, each account's provider usage**, as Claude Code last
reported it:

```text
Provider usage (as the provider last reported it):
  default: 41% of the week used (fable 62%), resets 2026-10-16 20:00 PDT; five hours 7%, resets 2026-10-11 04:00 PDT; read 4 minutes ago
  second: no reading yet
```

Claude Code reports its usage limits on nearly every invocation, and each
reading is recorded as it arrives under `usage-windows.json` in the product's
state directory: the five-hour and seven-day share used, when each resets, the
limit's status and overage, and the model, session, and moment that heard it,
one entry per account and limit, a newer reading replacing an older one. Each
account says the share of the week used first, with the share of any model's
own week beside it — Fable's, where the readings carry one — then the five
hours, each reset in this machine's local time with the zone named, and how
long ago the reading arrived. An account no invocation has reported a limit
for says `no reading yet` rather than a zero, and a limit whose reset has
passed since it was read says so rather than standing as the share used now.
It is information and waits on nobody; a limit past
`execution.usage_window_degraded_percent` (90 by default) is said among the
dashboard's factory problems instead. `yoyo status --json` carries it under
`standing.usage_windows`. Codex reports no usage limit reading in the stream
the harness reads, so a Codex account has none.

**Under those, the operator's interventions** — the asks put to him, his
messages to the roles, and the hand steps recorded — over the last 24 hours and
each of the last four weeks, printed only once anything in those weeks is
recorded or a record behind them could not be read. It waits on nobody;
[counting your hand steps](#counting-your-hand-steps) says what each kind is and
when to record one, and `--json` carries it as `standing.owner_interventions`.

**Under those, one line per [program manager](designs/program-manager.md)
instance**, where any is configured or any has a restart request open:

```text
Program managers (2):
  factory-pgm — lane reliability — stale: no pass has completed since 2026-09-25 00:00 PDT, and its schedule is every 1h0m0s; blocked on a human for 1 thing
    Completed (last 24 hours):
      - "Retire the operator's maintenance job" (yoyodyne-ifd.434.9) — closed, 2026-09-25 06:40 PDT
    Handed off (last 24 hours):
      - "Move the checkout timeout out of the hot path" (yoyodyne-ifd.434.12) — admitted, to a developer, 2026-09-25 05:58 PDT
    Blocked on a human:
      - "Read the forge job logs behind pull request 866" (yoyodyne-ifd.434.15): grant the harness's token read access to the repository's Actions — a repository setting the harness's token cannot change; since 2026-09-24 09:40 PDT; cleared when the act is recorded on report-…
  writing-pgm — lane writing — blocked: blocked on 1 open ask (exchange-0123456789abcdef); 1 blocker its report names that the record does not bear out
    Completed (last 24 hours): none
    Handed off (last 24 hours): none
    Blocked on a human: none
```

Under each instance's line come the three lists its [lane
report](guides/conversation/program-managers.md#a-program-managers-lane-report) opens with, one line
per entry and `none` where a list is empty: what it completed and what it
handed off in the last 24 hours, which the read model derives from its
recorded acts, and what its report lists as blocked on a human, carried from
pass to pass until the operator's act is recorded on the record each entry
cites.

It is not a fifth line, and nothing on it waits on you: you read an instance
when you choose. Each instance says its name, its lane, and one word — **blocked**,
**stale**, or **working** — and, where the word is not `working` or a pass was
missed, why. The word
is derived by the read model, and nothing an instance writes sets it:

- **Blocked** is a blocker in the instance's latest
  [lane report](guides/conversation/program-managers.md#a-program-managers-lane-report) whose `cites`
  names a record of the instance's own that is still open: a report the Lead Product
  Manager has not handled, an amendment nobody has decided, an exchange still
  open, or a restart request nothing has answered — or a Blocked on a human
  entry whose record does not yet carry the operator's clearing act. A citation that names
  nothing, names another instance's record, or names one already decided blocks
  nothing; it is carried as a claim, with the reason, and the line counts them.
- **Stale** is no completed pass within twice the instance's `triggers.every`,
  measured from the last pass that ended in an account. A pass the provider
  refused, a turn the size backstop rejected, and a scheduler that died all look
  the same here, which is the point: it is the sign that the watcher is not
  watching, and it is plain Go over the pass records with no provider call on
  the path, held there by the sweep in `internal/watchdog` that holds the stall
  reading to the same. An instance that has never completed a pass is measured
  from when the harness first saw it in the loaded configuration: the first load
  that carries an instance — `yoyo status`, the dashboard or the Slack sink as
  it starts, or any verb that builds the harness — records that moment under the
  state root at `projects/<product>/state/program-managers/first-seen.json`, and no
  later load moves it. The dashboard and Slack sink also record their own
  build and the configuration keys it reads as they start, under
  `projects/<product>/state/config-readers/`. These records direct no work; the
  surfaces otherwise only read. The first-seen record is on them on purpose:
  the dead scheduler this word is for is
  exactly the case in which nothing else loads the configuration. So an
  instance the scheduler has never woken reads stale twice its schedule after
  it was first seen; the line says `first seen in the configuration at …`.
  Where its first conversation is earlier — an instance configured before the
  record existed — that is the moment instead, said as `first woken at …`. The
  moment is kept when an instance is taken out of the configuration, so one put
  back under the same name long afterwards, with no pass completed in between,
  reads stale at once until its first pass completes. One with no `every` is
  never stale.
- **Working** is neither. Stale outranks blocked in the word, and both are
  carried.

**A pass the instance missed is said on its line under any of the three
words**, since its last completed pass: the
[missed pass](#reading-what-the-recurring-tasks-found) its sweep record holds —
which trigger owed it, whether no pass followed or the pass was cancelled
before it completed, when, and the record's own account of the cause — as the
harness's move, which the next completed pass ends:

```text
  factory-pgm — lane reliability — working: its scheduled pass was cancelled before it completed at 2026-09-26T19:04:00Z — the harness's — the scheduled pass of the program manager instance factory-pgm, taken at 2026-09-26T19:04:00Z, was cancelled before it completed: nothing recorded how it ended, …
```

It does not change the word: a missed pass is the stall before the instance
reads stale, named while it stands rather than two schedules later.

`--json` carries each instance under `standing.program_managers`: its `agent`,
`lane`, `status`, `stale` and `blocked` separately, `stale_says`,
`last_completed_pass_at`, the three opening lists as `completed` and
`handed_off` (each entry with its `item`, `title`, `record`, `what`, `at`, and
for a handoff `to`) and `blocked_on_a_human` (each with its `item`, `title`,
`what`, `reason`, `reason_says`, `cites`, `record`, `since`, `carried`, and
`mover`), the `missed_pass` where one stands — its `trigger`,
`how`, the `what` the line opens the miss with, `at`, `recorded_at`, what it `says`, and its mover under `waiting_on`,
always `harness` — the `blockers` each with its mover (`waiting_on`),
its citation, and the kind of record it resolved to, the `claims` each with its
`reason`, the report's `report_path` and `report_written_at`, its open
`restart_requests`, and its `pass_requests` — every request for its pass still
open and the latest five of the rest, each carried whole with its `state`
(`waiting`, `taken`, `joined`, `completed`, or `failed`) and `since`, when it
reached that state. The text lists the same requests under the instance's
opening lists, one line each, as `Pass requests:`, and lists nothing for an
instance nobody has asked. A record behind them that could not be read is said under
the line and in `program_managers_problem`, and never read as none: a pass log
nobody could open calls nobody stale. The channel's hourly line counts the
stale instances — `Program managers stale: 1 of 2 (factory-pgm)` — inside the
message it already posts for a stopped line, and posts nothing for a stale
instance alone. The dashboard's
[program managers section](#what-the-page-presents) lists the same instances
from the same field, and opens each one's report.

**Under the program managers, one line per recurring task whose passes are
handed the work waiting in a role's conversation**, where any pass has recorded
what it was handed:

```text
Recurring passes over conversation work (1):
  architect-pass (architect) — its last answered pass, at 2026-10-06 09:25 PDT, was handed 4 items; first in its order: yoyodyne-ifd.414.1 (P0), NOT TAKEN — no reason given; it took 1 of the 4; its latest firing, at 2026-10-06 10:10 PDT, was missed
```

A pass is handed that work in the Lead Product Manager's order, highest
priority first, then the items she placed first among their priority, and then
oldest admitted, so the first item is the one the role
was asked to reach first. The line names it, says whether the last pass that
answered with its account took it, and gives the role's reason where it did
not, or `no reason given`. Where a later firing of the task gave no account —
missed, failed before its first turn, or failed after it — the line says so, so
a role whose passes stopped running reads differently from one whose passes ran
and took something else. A pass took an item where one of its tracker actions
changed the item, or where its account names the item in a finding it did
something about; reading an item takes nothing. An item whose design or ruling
the role finished, in a document its conversation keeps held for sending
([a hold on sending](artifacts.md#writing-a-document-from-a-conversation)), was
taken too, and is said apart from items ruled: `taken, finished and HELD FOR
SENDING as document-7.1, not yet ruled`, and `it took 2 of the 4, 1 of them
HELD FOR SENDING rather than ruled`. An item the account lists as held with no
such document behind it was not taken, and its reason says so. `--json` carries the lines
under `standing.conversation_passes`, each with its `task`, `role`, `at`,
`handed`, the `first` item with its `id`, `priority`, `taken`, `reason` and
`held_for_sending`, `took`, `held`, `since`, and `left_again` where the
first item's note was repeated (its `noted_at`, `times` and `latest`); a pass log that could not be read to the end is said
under the line and in `conversation_passes_problem`.

The architect's pass is not handed an item whose ruling stands: its newest note
is the note her document left on it, and nothing about it has changed since the
pass that dealt with it — no new note, edit, priority, label or status change, no
change to a document it cites by file (under `docs` or the directories the
project files its documents in, in its companion intent repository too where it
has one), every one of those documents can be read, and no report naming it. Her own notes
from earlier passes do not count as new. A changed item is handed to every pass
until one deals with it: a pass that only leaves it, and a change that arrives
while a pass runs, never make the ruling stand again. The pass's message tells her which
items were left out and what puts one back, and `yoyo sweeps` says it under the
pass: `left out 1 item waiting in the architect's conversation because the
architect's ruling on each stands and nothing about it had changed since it
was dealt with: yoyodyne-ab2`.

**The item first in a pass's order that the pass did not take says so on
itself.** The harness appends a note to the item naming the pass, its time, the
item's place in what the pass was handed, and the role's reason or `no reason
given`. Only a pass that answered with its account writes one: a pass handed
nothing, one that took no turn, and one that failed before giving its account
leave no note on any item, and their own records in
[`yoyo sweeps`](#reading-what-the-recurring-tasks-found) say what happened.
`yoyo status <item>` ends with the last pass that was handed the item — which
task, when, its place in the order, and whether that pass took it — and the
dashboard's item card says the same under **Last pass**.

The note is written once per reason. Where the task's latest pass that answered
also left the same item first in its order, for the same reason, the item
already carries the note this pass would write, so the pass writes none, because
every note is kept forever in the tracker's store
([keeping the tracker store small](designs/tracker-store-size.md)). The pass's
record marks it as a repeat instead, and the status line, `yoyo status <item>`
and the item card add how many passes have left the item again since the note,
with the latest in local time: `(the note written on the item at 2026-10-31
09:00 PDT gives this reason; left again 3 times since, most recently at
2026-10-31 12:00 PDT)`. Before writing, the pass also reads the item: where the
last note that task wrote there gives the same reason, at the same stage, it
writes none either, even if a pass in between took the item or put another
first, or the records of earlier passes were kept on another machine. A changed
reason writes a new note. A pass that reaches a new stage of leaving it in a row — the second
in a row, after which the next pass is told to decide it or ask, and the first
to leave it after being told — writes its note too, since that note says
something the earlier one did not. A note the tracker refused is not counted as
written, so the next pass writes it. Notes already on an item are never removed
or merged.

**An item a role's passes keep leaving is decided or asked about.** Every pass
that leaves the item first in its order records how many of the task's passes
in a row have left it, this one included, and the reason each gave is on its
record and, once per reason, in a note on the item. Only an item nothing outside the role holds is counted: one
the tracker says depends on an unfinished item, or records as blocked, carries
what holds it on the pass's record instead, may be left for as long as it is
held, and its passes are never told to decide it or ask about it; a parked item is never handed to a pass at all. The
count is of passes, not of identical reasons, so a role that rewords its reason
has still left the same item. Once two passes in a row have left it, the next
pass is told so at its start, with their reasons, and asked to do one of two
things: decide the item, writing down at least one assumption its decision makes, or
put one question about it to whoever can answer — another role, or the operator
only where the decision is his. Its account says which under `settled`, and the
harness writes on the item what was decided with its assumptions, or the
question and who it was put to. A pass that ends having left the item anyway is
sent back once, in one more turn of the same pass even where that is past the
task's turn bound, with everything else it did kept. A pass that still leaves
it is not failed: its record says it left the item again, the note on the item
says so, and the development manager's passes are told of the item until a
later pass takes it. A decision or a question ends the count as taking the
item does; passes that go on leaving it afterwards are counted again from one,
so two more leaves after a question bring the same demand again. The status line says `DECIDED` or
`ASKED` beside an item taken that way, and the count beside an item left more
than once in a row, in capitals from the third.

Naming an item leaves the four lines out. They are about the product, and a
question about one piece of work is a different question. `--json` carries the
same derivation under `standing`, so a second surface reads the answer rather
than parsing the rendering. Two things it carries are not printed, because the
lines say them by omission: `standing.startable` is how many admitted items
nothing refuses — the work the harness pulls next, counted over the same
entries as the refusals, and zero whenever the pass-level stall stands, except
a full machine, whose ready items are counted here because they are next — and
each running run's `stage` is its phase folded onto `developing`, `reviewing`,
or `integrating`. Both are there for the dashboard's pipeline, so it reads the
model's count and the model's fold rather than making its own. Beside the
counts, `standing.admitted_items` and `standing.startable_items` name the
items each count counts, by id and title, in the Lead Product Manager's order — so
the page's pop-up on a grouping lists what the figure counted rather than a
list assembled from the other lines — and both are absent, like the refusals,
where the queue could not be read.

Each entry under `standing.needs_human` is the thing waiting rather than a
sentence about it: its `kind`, from a closed set — `amendment`,
`conversation-carried-item`, `report`, `amendment-queue`, `owed-step`,
`publication`, `degraded-service`, `failing-task`, `config-mismatch`, `service-copies`, `hold`, `directive`,
`outage`, `stall`, `held-work`, `operator-action`, `product-decision`,
`human-gate`, `untraced-pass`, `factory-stall`, `tracker-unanswered`, `forge-certificate`,
`check-could-not-run`, `heavy-check-kept`, `blocked-on-a-human`,
`document-approval`, `unreadable-run`, `merge-queue-overdue`, `concern`,
`epic-step-not-taken` — the `id`
of the record it is about (an amendment's, a
directive's, a run's, a work item's, a service's name, a recurring task's
name, a human gate's name, which switch a hold is: `operator`, `intake`, or
`capacity`, and for a `factory-stall` the moment the factory last did anything
and for a `tracker-unanswered` the moment listings began failing, and for a
`forge-certificate` the supervisor's pid and the moment its checks began failing, and for a
`check-could-not-run` the check's command, and for a `heavy-check-kept` the
permit holding the place, and for a `blocked-on-a-human` the work item, or the
record the entry cites where it names none, and for a `document-approval` the
conversation and the document's identifier there, as
`<conversation>/document-<turn>.<n>`, and for an `unreadable-run` the run, and
for a `merge-queue-overdue` the queue entry, as `yoyo status` names it, and
for a `concern` the conversation and the concern's identifier there, as
`<conversation>/c<turn>.<n>`, and for an `epic-step-not-taken` the key of the
step's event in the record of epic events, with the member as the work item), the
`mover` whose move it is, in the same closed vocabulary the
page counts by (`operator`, a role such as `architect`,
`development-manager`, or `program-manager`, `harness`, `forge`, `provider`, `nobody`, or
`unnamed-role`) — the owner the ownership registry (`internal/ownership`)
resolved for the record, never decided by the surface printing it — and
`ownership`, the registry's whole answer: the `owner`, the `reason` from the
operator's closed list where the owner is the operator and absent otherwise,
the `remedy` that ends the entry, and the `capability` that remedy needs, with
`owner_reason` beside it saying that reason in words. An entry the registry
cannot classify is the Lead Product Manager's with the remedy `classify this
entry`, never the operator's. Then comes the record itself, whole, under a
field named for the kind — `amendment`,
`directive`, `outage`, `stall`, `reports`, `service`, `failing_task`, `config_mismatch`, `service_copies`,
`owed_step`, `publication`, `held_work`, `amendment_queue` (with
`oldest_proposal`, whose decider is whose move the queue is), `operator_action`,
`product_decision`, `human_gate`, `untraced_pass`, `factory_stall`,
`tracker_listings`, `unrun_check`, `kept_heavy_check`, `blocked_on_a_human`
(the program manager's entry and the instance that wrote it),
`document_approval` (the document, the role and agent that wrote it, the
conversation and turn, what the write does and why, whether it states the
product's intent, and `written_at`, since when it has waited), and for a hold `operator_hold`, `intake_hold`, or
`capacity_hold`, whichever switch the `id` names. An `amendment` carries the
target document, the proposer's role, agent, run, and work item, the proposed
change, and why, none of it cut to a line. An entry about one admitted work
item — the carried item, the item a run was carrying, the item an amendment's
proposer was working on — names it under `work_item_id` as well; a carried
item carries its `executor` marker rather than a record of its own. A
`human-gate` entry names the item that declared the gate under `work_item_id`,
and its `human_gate` carries the gate's name and what the person has to do — or,
for a declaration nothing could read, what is wrong with it and no name. Two kinds
carry no `id`, because each is about a set rather than a record: `report` is
the pile, and `held-work` is how many items are in one of the two waits. The
`label` and the `what` and `whose` sentences are there beside them, derived
from those fields at the moment the answer is written rather than
stored, so a record and the line about it cannot disagree; a document whose
`what` says something its fields do not, whose `kind` or `mover` is outside
its vocabulary, or whose `mover` or `ownership` is not the registry's answer for
its record, is refused when the model reads it back. `said_what` and
`said_whose` are the same two sentences as the terminal prints them, with
[every work item with its priority, labels, and title](guides/reporting/names-and-wording.md#every-work-item-with-its-priority-labels-and-title),
and are present only where that changes something; the dashboard shows those.

One thing is carried there that the four lines do not print: what is parked or
held on provider capacity, one run and one conversation at a time, under
`standing.capacity_blocked`. The hold above is every role refused at once; this
is each thing the provider has stopped on its own. `runs` lists each work item's
latest run that is either `waiting` — in flight and asleep on a recorded
deadline, still counted on the running line — or `capacity-blocked`, which is a
run the provider refused and the harness would not wait for. One stopped by a
usage window resetting past the maximum pause is on the development manager's
list of stopped runs and names the reset it refused to wait for. A usage-limit stop is listed too:
a run the provider refused on a usage limit naming a reset that is not in the
future, or on an overload that outlasted the pause budget, stopped with a
blocker on its item and its stop cause `usage-pause`, and its record keeps
which of the two refused it so this list can name it. It names no reset,
because the run took no wait. On the attention line it is the stopped item
waiting on the development manager; it does not count toward the hold over
every role, which reads only runs still asleep on a deadline. Each says what refused it, since when, the reset it is
waiting out or none, how much of `execution.usage_limit_max_pause` it has spent
(`waited_seconds`), whether its change is preserved, and what a person can do about it — for a
waiting run, that nothing needs doing. `conversations` lists each conversation
the provider is still refusing, read from
[the refusals recorded outside a run](#a-provider-refusal-outside-a-run): one
entry per conversation however many turns were stopped, since the earliest
standing refusal, until the latest reset any of them named, with the turns an
alternate served through not counted. **A block clears before its reset on
evidence the window lifted.** A turn or a run the provider served on the same
account and model after a refusal was recorded clears that refusal, so a
conversation whose every refusal came before such a turn is not listed, and a
run the provider stopped is not listed once its account and model have been
served since it stopped; a run still asleep on its deadline stays listed as
`waiting`, because it is, and `yoyo resume <item>` asks now. A conversation that
is no longer its role's current one — replaced, as the development manager's
`chat-419cedb4…` was on 2026-09-24 — is never listed, and its refusals count
toward no hold. [A watch session inside a recorded
window](#a-watch-session-inside-a-recorded-window) says how the served turn is
recorded; the dashboard's problems section, `yoyo status`, the channel's
provider-hold message, and the watch session's hold on intake all read this one
derivation. Where either the record of what was served or the conversation
records could not be read, nothing is cleared early by either of them, and the
failure is named in `runs_problem` and `conversations_problem` alike — the
evidence clears stopped runs as well as conversations, so both lists may be
longer than they would have been — and on the "Needs a human" line's
`needs_human_problem`, since the hold over every role reads the same evidence.

`standing.problems` is everything broken, stalled, blocked, or degraded as one
list, with the leftovers of finished work listed apart, which the dashboard's
problems section shows: every `needs_human` entry, every `factory_problems`
entry, and each run and conversation above, each said once. Each carries its
`kind` (`broken`, `stalled`, `blocked`, `degraded`, or `leftover`), which the
dashboard says as `not working`, `stalled`, `waiting on a decision`, `slowed`,
or `cleanup after finished work`. A
`leftover` is a finished run's unfinished step or unmerged pull request whose
work item is closed, or whose run has a clean-up the maintenance pass handed
to the development manager and she has not stopped; it is never counted as
`stalled`, and it carries `leftover`, saying why, and `next_try`, when the
harness next tries a clean-up handed to her where it waits for its daily try.
A run whose every clean-up handed to her she stopped is left off the list. The
cleanups handed to her are `standing.handed_on_tasks`, and while one stands
its run's entry is the development manager's. Each entry also carries
the `identity` repeats fold onto, the attention `entry` it came from — whose
`mover` and `ownership` are the ownership registry's answer — `since` and
`latest` where the record keeps them, its `count`, its `cost` (`runs`,
`waiting`, `stood_seconds` where the start is known, and `money`, which reads
`not recorded`), `fixed_by` with `fixed_by_says` where an open item cites its
record, and the identifiers of its `sources`. The entries whose `mover` is
`operator` are exactly the `needs_human` entries whose mover is the operator.
`problems_problem` names every list it could not read whole.
A run waiting on a login or a network is
not capacity and is not here; the outage banner says it. Both lists are always
present, and each says under `runs_problem` or `conversations_problem` when
its records could not be read rather than reporting an empty list. It is not
printed as a fifth line: it is the read model's capacity query, carried for the
dashboard's problems section, which lists each entry as slowed, and for scripts.

### The Blocked list in groups

Under the four lines, `yoyo status` prints the Blocked list: the problems of
kind `blocked` other than reports not yet handled, in groups by who or what
each waits on, as
[the design for the Blocked list in groups](designs/blocked-list-groups.md)
rules. It holds only work waiting on a decision or on other work: a report not
yet handled is never in it or its count, in epic mode or out of it, and is in
[the list of reports not yet handled](#reports-not-yet-handled) printed after
it, unless it is yours with a step to take. The groups come in this order, and
each entry is in exactly one:

1. **Waiting on you**: what you can move now. Each entry says what you can
   do: the command to type, whole, and what it does; or, for a question, every
   answer it takes, each with its command and what it causes. An entry leaves
   this group at the first reading after your answer is recorded. This group is
   always printed, and reads `Nothing waits on you` when it is empty. Its count
   is the count of what waits on you on the "Needs a human" line, the
   dashboard's first section and the link to it in its header, and the
   summary's "Needs your decision", for the
   entries the Blocked list holds: none of them counts an entry that offers you
   no step.
2. **Waiting on the Lead Product Manager**, **the architect**, and **the
   development manager**, then one group for each program manager instance,
   then one for any other part a record names, such as GitHub. While epic mode
   is on, an entry is under one of these roles only where the list of epic
   events starts that role's pass for it; a program manager is woken for
   nothing then, so its entry is under the Lead Product Manager where she is
   woken for it. Once two passes of a role end without settling an event, no
   more passes of that role start for it: the event moves to the Lead Product
   Manager, and after two of hers it is shown on status and wakes nobody. From
   then on an entry about it is no longer under the role whose passes ran out.
   An entry no role's pass will start for is under **Outside the
   open epics** when it names no member of an open epic, and under **Waiting on
   a fault in the harness** when it does.
3. **Waiting on other work**: one entry for each item whose stopped run the
   development manager decided to wait on another item for, naming that item,
   such as `ex-5 waits on ex-9, which is not finished`. Once it is closed, the
   stopped item goes back to her for a decision.
4. **Waiting on a fault in the harness**: what the harness has to fix; while
   epic mode is on, any entry inside an open epic whose role nothing will wake
   for it, which says `This waits on the <role>, but nothing will start the
   <role>'s pass for it; the harness has to be fixed`; and any
   entry that names you but offers no step you can take, or asks a question and
   offers fewer answers than it takes. Such an entry says `This names you, but
   offers no step you can take; the harness has to be fixed`. It is placed here
   before anything is placed outside the open epics, so a fault is always
   counted. It is also listed among the **broken** problems, carrying that
   sentence as `no_step`, and it is never counted as waiting on you: the "Needs
   a human" line prints it under `Waiting on a fault in the harness`, and the
   summary lists it under "Blocked" as waiting on a fault in the harness. An
   entry here that nothing will wake its role for is likewise listed among the
   **broken** problems on the dashboard and in `yoyo status --json`, carrying
   its sentence as `not_woken`; it leaves that list on the first reading after
   it leaves this group, and with epic mode off it is never listed there.
5. **Outside the open epics**, only while epic mode is on: every entry for
   work in no open epic, and every entry naming no work item that no role's
   pass will start for, except one in your group, with the sentence `Nothing
   here starts until it is added to an open epic, or epic mode is turned off.`
   These are not counted as blocked, here, on the dashboard, or in the
   summary, and their count is said once, beside this group's name. The "Needs
   a human" line leaves them out of every head by owner and prints one line,
   `Outside the open epics (N), not counted as waiting on anybody`, with the
   group's sentence; the dashboard's list of everything waiting leaves them
   out the same way, and each such entry in `needs_human` carries
   `outside_epics: true`. Every place that says how many are outside says this
   group's count, on the dashboard and in `yoyo status` alike, although the
   group can hold entries `needs_human` does not carry. Whether an item is outside is the same rule that decides whether it
   may start, and whether a role will be woken is the list of epic events that
   starts passes. An open epic is never an entry of its own.

Within a group the entry that has waited longest comes first. A terminal cannot
fold a list, so each group is one line with its name and count, and only your
group's entries are printed under it:

```text
Blocked (12, not counting 74 outside the open epics):
  >> Waiting on you: 1 <<
    - all harness activity is held, since 2026-12-02 10:00 PST — the operator's — nothing runs until `yoyo resume` lifts it
      Type `yoyo resume`: lifts your hold, so the harness starts work again
  Waiting on the architect: 10
  Waiting on the development manager: 1
  Outside the open epics: 74 — Nothing here starts until it is added to an open epic, or epic mode is turned off.
Reports not yet handled: 2, not counting 20 outside the open epics
  For the development manager: 2
  Outside the open epics: 20 — These start no pass while epic mode is on: each names no work in an open epic and is not critical. They are read when epic mode is turned off, or when what they name joins an open epic.
```

#### Reports not yet handled

After the Blocked list, `yoyo status` prints `Reports not yet handled: N`, then
one line for each of its groups with its name and count: **For the Lead
Product Manager**, which also holds the reports addressed to no role and the
pile's own entry, **For the architect**, **For the development manager**, **For
a program manager**, and, only while epic mode is on, **Outside the open
epics**. With epic mode off every report is under the role it is for and
counted. While epic mode is on, a report is under its role only where the list
of epic events starts that role's pass for it, in practice a report naming
work in an open epic; a critical report starts a pass of its role whatever it
names, so it is always under its role and counted. Every other report is in
the group outside the open epics, under its sentence, and is not counted in N.
Within a group critical reports come first, marked `critical:`, then the rest,
the longest waiting first. A report is never worded or counted as blocked: the
summary's "Blocked" leaves reports out, and the "Needs a human" line prints the
reports outside the open epics as one line of their own, `Reports outside the
open epics (N), not counted as waiting on anybody`.

`yoyo status --blocked` prints every entry of every group of both lists.
`yoyo status --json` carries the reports' groups as `standing.report_groups`,
shaped as the Blocked list's groups are, with `critical: true` on a critical
report, and the Blocked list's groups as `standing.blocked_groups`: each with its `key`,
`name`, `says` where it has a sentence, `count`, `counted` (whether its count
is in the Blocked count), and its `entries`, each naming the problem in
`standing.problems` by its `identity`, with the `step` on an entry of your
group, `decision` where the dashboard's decisions window decides it,
`waits_on` on an entry waiting on other work, `not_woken` on an entry inside
an open epic whose role nothing will wake, and `no_step` on an entry that
names you and offers none. An entry in `needs_human` that names you and offers
no step carries `no_step: true`. The dashboard draws the same groups from the
same answer, and on an entry of your group that the decisions window decides
it puts that window's controls: **Approve**, **Decline**, and **Ask about it
first**, each opening the window on that decision at that step, or only **Ask
about it first** for a question a role asked you.

## Reading why the scheduler has not started an item

When a scheduling pass leaves a ready item unstarted — it would race a run in
flight, every free developer slot went to its preferred label's work, it is
covered by its children, a directive pauses it, it asks for something the tree
does not have — or leaves a decided repair or
re-run unstarted, it keeps that item's current reason. Read it in `yoyo status`,
under the not-startable line, or in the dashboard's admitted, startable, and
held-back lists. Each reason names what is in its way by what it is, with its
identifier after it, and says when the item was first passed over and since when
the current reason has stood.

Two more reasons are kept for an item the pass took lower work ahead of. An
item this session already tried — its run ended without finishing it, or a
check before the run refused the start — keeps what became of that attempt,
and says it is not started again until the item changes or the session
restarts; one whose start a check outside the work refused says instead that it
is tried again once a poll interval has passed. An item outside the epics the operator named keeps the refusal, with
the command that lets it start, wherever the pass then started work lower in
the order; one the pass passed over without starting anything lower keeps
nothing, so a queue mostly outside an epic is not written over at every pass.
Both are cleared by the first pass that finds the cause gone, whether or not a
slot reaches the item: a new session holds none of the last one's attempts, and
an item added to a named epic, or with epic mode turned off, is refused no
longer. An item the Lead Product Manager placed first says its kept reason on
the same line as its placement, so the reason is shown whether or not a
developer slot stands empty.

An item the tracker does not offer as ready at all keeps a reason too, where
all that holds it is other work: an unfinished item it depends on, its
parent's change that has not landed, or a parent it was broken out of that
waits on unfinished work, in which case the reason names that parent and what
it waits on, each by title with its identifier after it. The parent is named
even while somebody is working it and it has left the backlog, and so is an
item it depends on itself that somebody is working: the reason names that item
with its state, such as in progress, where the tracker's link to it carries
none. An open epic's standing in `yoyo status` says the same of a member,
naming each unfinished item it waits on and its state, and asks somebody to find
out why the tracker does not offer it only where it waits on nothing
unfinished. Every pass that
reads the queue writes this reason for the whole queue, not only for the items
a free developer slot reached, and the first such pass that finds the item no
longer held that way clears it; until then `yoyo status` stops saying it as soon as the item reads
as ready. Work a conversation carries, work somebody parked or is holding, and
a step only a person can take keep no such reason, because the item already
says what holds it.

The reason is one value per item in the tracker's metadata,
`yoyodyne_scheduling_wait`, beside the item's notes and never in them: a pass
whose reason is unchanged writes nothing, a changed reason replaces the value
and keeps the time the item was first passed over, and the run that starts the
item clears it before its developer is invoked. A dispatch refused before the
run starts leaves it as it was. A failed clearing write does not stop the run:
the run records that it is owed, `yoyo status` names it on the run and under
"Needs a human" as a step the harness still owes, and `yoyo reconcile` retries
it once the run's lease is free, leaving alone any reason a later pass recorded
in the meantime. While the clearing is owed, the run in flight hides the old
reason from every list.

The value is what the last pass that passed the item over said. Every pass still
asks every question afresh, and nothing the scheduler decides reads this value,
so it changes no scheduling rule, reservation, priority, or budget.

A reason that has stood unchanged for longer than
`execution.scheduling_wait_problem_after` (default `1h`) is shown as a problem,
first in the list, with whose move ends it. That owner is the one the idle line
and the stall alarm already give for the same kind of wait — "nobody's" for a
wait behind a run in flight or a slot's preference, the harness's for a decision
recorded and not yet carried out, the development manager's for a prerequisite
the tree does not have, the operator's for a directive only he can resolve —
and not an owner decided here. A wait on other work is never shown as a
problem for how long it has stood: it lasts as long as the work it names, and
that work is where a problem shows. The JSON reading carries the same items as
`scheduling_waits` and the problems among them as `scheduling_wait_problems`.

## When nothing happened at all

Under the four lines, `yoyo status` reads back every stretch in which this
product went quiet: nothing started at all, while the tracker reported work
ready, and no hold, no full machine, no still-moving run, no provider usage
window and no move onto a new build within its limit accounted for it.

Work the tracker reports ready counts only where a developer run could be
started for it: not work a conversation carries, not parked work, and, while
epic mode is on, not work outside the epics the operator named. So a quiet line
whose only ready work is outside the named epics opens no stall; one with a
member of a named epic ready still does.

```text
nothing started on this product for 7h30m0s from 2026-08-31 23:05 PDT, with 3 items ready; it cleared at 2026-09-01 06:35 PDT
  the session choosing work last recorded watching at 2026-08-31 23:05 PDT, and has said nothing since
  cleared by: 1 developer run(s) are in flight and still moving
```

The second line is the one to act on. A stall cannot say why it happened —
it is precisely the absence of anything having been written down — so what is
recorded beside it is the last thing the watch log holds, and that is what tells a
scheduler that died from one that is wedged: a session whose last word was
`stopped` wants starting, and one still claiming to be `watching` wants killing
first.

**The silence is measured from the last moment anything held a developer
slot**: the later of the last run start and the last run end. That is the
`from` in the first line. A slot is held for the whole of a run, so a run
ending moves this moment on just as a run starting does. Until
yoyodyne-ifd.428.19 it was measured from the last start alone, and that was
wrong in one repeating way. The watch fills every free slot in one pull, and
runs take more than an hour. So when a batch ended there was an instant with
nothing in flight and a last start over an hour old. The watch read a stall at
exactly that instant, a second before the pull that refilled the slots. On
2026-09-24 the last twenty alarms were all that shape. A slot free for seconds
before a pull is not a stall now. Slots free for the whole threshold still are.
One kind of end does not count. A run whose process was already gone is ended
by the harness: `yoyo reconcile` settles it, or the claim audit cancels its
claim. That end is when the harness noticed, not when the run let its slot go.
So such a run counts as holding its slot only until its record last moved,
which the settlement keeps on the run as `settled_quiet_since`. A sweep
therefore still opens the stall right after it settles a dead line, dated from
when the line went quiet rather than from the settlement.

**Ready work has to have waited as long.** The tracker keeps no time for an
item becoming ready: one waiting on another becomes ready the moment that one
closes, and nothing on it changes. So the wait is dated from the scheduler's
own records on the watch log, and nothing new is written for it. Where the
newest running session has an account of empty slots standing, the wait began
when that stretch of leaving a slot empty beside ready work began. Where it has
none standing, the wait began no earlier than that session started. Where no
session runs, the wait is dated from the last held slot alone. The `from` is
the later of that moment and the last held slot. A watching session takes
its own reading at the top of each poll, before that poll's pull, so it also
dates the wait no earlier than its previous pull where no stretch stands: that
pull left nothing waiting, and work that became ready while the session slept
has not been pulled yet. Work that became ready a minute after an idle night
has waited a minute, not the night, and a scheduler that restarts onto a new
build just after work became ready is not a stall at its first reading. The
sweep is told of no pull, so where its reading falls between work becoming
ready and the session's next pull, after a session has stood idle with no
stretch of empty slots for longer than the threshold, it can still date the
wait from the session's start; that window is at most one poll.

**A move onto a new build accounts for the quiet, up to the move's limit.**
While the scheduler [winds down to restart onto a newly installed
build](#a-session-draining-to-restart-into-a-deployed-build) it starts nothing
new on purpose, and every line it writes meanwhile says it is winding down and
the bound on that. So a reading taken while those lines stand, or after the
scheduler's last line said it was stopping to restart and before the session
on the new build has written its first, records no stall and clears one that
stood; from that first line the wait is dated from the new session's start, as
above, which covers its first pulls. The move's limit is the bound on winding down,
or the latest check it says it waits out past the bound, and then five minutes
for the session on the new build to come up; for a scheduler already stopped
to restart, it is five minutes after the stop. Past that limit the move
accounts for nothing, and the stall it opens says so beside the scheduler's
last word: when it began winding down or stopped, when it was to be on the new
build, and that it is still winding down or that nothing on the new build has
written since. A watching session looks for a newly installed build before it
takes its own reading, so the reading made at the moment a move falls due
already sees it winding down.

What the message that wakes somebody says beside that is the last poll's own
account of the queue — "33 of the 47 admitted items are awaiting carry-out of
decisions already recorded", and the next mover with it — which it reads from the
watch log rather than from the stall, and only where that poll was made after the
silence began.

What that bound refuses is an account a start overtook: something ran after the
poll and the line then went quiet, so the queue has not been read since it moved.
A session that died carrying a run is the usual way that happens, and there the
message names no cause and points at the chooser. It does not refuse the account
of a session that died while idle, which polled after the last start — that
message names the cause, because the items really are held, and a named cause is
therefore no evidence that the session is alive. The chooser's last word is what
says that, in the message exactly as in this listing: a session that last recorded
something and has said nothing since wants looking at whatever the queue is
holding. This listing keeps that last word and no cause, because the stall record
is the absence and the account of what was in the way of the queue belongs to the
session that read it.

This is the one history in the harness that nothing else keeps, and the reason it
exists is that the process which would have recorded a stall is the process a
stall means has died. A session that crashes writes no stop, so every other
surface reads a dead machine as a quiet one — which is exactly what happened on
2026-09-01, for seven and a half hours, until a person noticed.

**Two things notice, and between them they cover the two ways it happens.**
[`yoyo work --watch`](work.md#letting-the-harness-choose-the-work) takes the
reading as it polls, at most once per `--stall-after`: that is the harness's own
loop, and it catches the session that is alive and has stopped starting anything —
a queue whose ready items are all claimed by runs that died, say. A session that
died itself writes nothing at all, so [`yoyo reconcile`](#recovering-interrupted-runs)
takes the same reading as the last reading of the sweep that settles what a dead
process left behind — after every settlement, and before the two steps that
follow it and host runs: [continuing a usage-limit wait](#waiting-out-a-provider-usage-limit)
whose deadline has passed, and carrying a queued merge the settlement
[put back at its promotion](#recovering-interrupted-runs) through its update.
That ordering is why it is that sweep and not another: a
killed run goes on saying it is in flight until the settling, and a phantom run
counted as activity would silence this for exactly the crash it exists to catch.
The two readings can land at the same moment. Each one reads the stall log and
appends to it under one lock shared across processes, so a stall is opened by
exactly one of them. The log then holds one line when a stall opens and one
more when it closes, with the same event id. `yoyo status` and the channel read
that pair as one stall.

Reporting has nothing to do with either. A product that never turned Slack on
records its stalls and reads them back here, and a product that did gets the same
record [taken to the operators](reporting.md#reporting-into-slack) — again every
heartbeat and louder as it stands — by a sink that reads it rather than produces
it. That was the other way round until
`yoyodyne-ifd.295`, and it meant the products least able to notice a stopped
harness were the ones with no stall history at all.

How promptly a stall is noticed is `--stall-after` — ten minutes by default, and
the same flag on both commands — and, for the sweep, the cadence of whatever runs
it. The product's supervisor runs it on its
[maintenance pass](#the-supervisors-maintenance-pass), every
`services.maintenance.every`; a product with that part off, or with no
supervisor running, schedules `yoyo reconcile` itself. A machine
running neither a watch session nor a sweep records no stalls, so this listing is
empty on one; the sink says so when it starts, because that is the state nobody
would think to check for.

A product that has never gone quiet says nothing here at all. The five most
recent stalls are printed, newest first, and `--json` carries every one of them
under `stalls`; naming an item leaves them out, because a stall is about the
product rather than about any piece of work.

## Claims with nothing working on them

The reading above catches a line that has stopped over a queue with work in it,
and it is blind by construction to the case beside it. The harness claims a work
item at the start of every run, and nothing gives the claim back when the process
holding it dies — so what a killed run leaves is an item the tracker calls in
progress, a run record nobody is writing to, and a scheduler that will never
choose the item again, because it chooses from what the tracker calls ready and a
claimed item is not ready. An item under a dead claim has left the ready queue,
so a machine whose only startable work is sitting under one reads from every
surface here as a drained queue: nothing held, nothing running, nothing ready,
nothing wrong.

That cost four nights of throughput in the week of 2026-09-01, twice inside an
hour on the last of them, and each time the line was idle until somebody looked
in the morning.

A watching session now audits the claims against the runs on every pull, before
it consults the intake hold or its own capacity, and before it sits out
[a provider nobody can reach](#waiting-out-a-provider-nobody-can-reach) — which
is the placement that matters, because a held queue is often the session's own
brake, placed exactly when runs are failing one after another, a machine whose
every slot is held by a run that died never gets as far as reading the queue at
all, and a run killed before a login expired is exactly as dead through the wait.
A claim with no run alive behind it for half an hour is given back:

```text
yoyodyne-ifd.264 was claimed with nothing working on it and was given back to the queue: its run run-264 ended failed at 2026-09-03T22:14:00Z and the claim outlived it
```

Giving the claim back is only half of it, and the other half is what makes the
item actually startable. A killed process leaves a run record that still says it
is in flight, so it goes on filling a developer slot and the scheduler goes on
passing the item over as already running however open the tracker says it is. So
the audit ends that record too, under the run's own lease — which is also the
only test of liveness that is not a guess, because a lease belongs to a live
process and the operating system drops it when that process dies, so a lease the
audit can take is a process that is gone. The ending is recorded as **cancelled**:
nothing here judged the change, and the branch and worktree the killed run left
are untouched, exactly where they were. Where neither is there, the item is pulled
again on the same pass, with nobody having typed anything. Where either is, the
run is on the development manager's list of stopped runs, and the item is held
until she decides what happens to what it left. Every run that ends cancelled
while it holds its item is on that list, with how it ended and who or what
cancelled it, unless she stopped it herself, until she decides or a later run of
the item starts; the health check names the same runs.

This settles a much narrower set than [`yoyo reconcile`](#recovering-interrupted-runs)
does and never overlaps it: it moves no refs, removes nothing, closes nothing,
and touches only runs that have gone quiet past the threshold with no wait
recorded on them.

A tracker that will not answer costs the audit and nothing else. It is the one
reading in the pass that is reported rather than retried by the session — the
listing itself is asked again, twice, when its bound kills it, as
[every listing is](#a-tracker-that-does-not-answer-a-listing) — because the pass has
answers that need no tracker at all — a held intake is read from a switch — and
an operator running `yoyo work` on a machine whose tracker is down should still
be told what is holding it.

Alive means the run's own record still moving, not the status field saying it is
in flight: a killed process leaves a record that goes on claiming to be running,
so the test is whether anything has been written to it within the hour — and then
whether its lease can be taken, which is the answer the timestamps were standing
in for.

Four kinds of claim are never given back. A run that stopped short and is owed a
continuation keeps its claim however quiet it has gone — one waiting out a
[usage limit](#waiting-out-a-provider-usage-limit) or an
[overloaded provider](#waiting-out-an-overloaded-provider), which the
reconciling sweep continues itself once the deadline has passed and no process
is serving the wait, one waiting out
[a provider nobody can reach](#waiting-out-a-provider-nobody-can-reach), one parked by
[`yoyo pause`](#pausing-everything-and-resuming-it), one held up by an
unresolved directive or by work its item depends on, one parked because
[the tracker would not answer](#waiting-out-a-network-that-dropped) the read a
gate boundary makes, one [put back at its promotion](#recovering-interrupted-runs)
to bring a queued head up to date, which the reconciling sweep hosts as its last
step, and one whose provider
[the harness stopped on time](#when-a-provider-stalls-or-runs-out-of-budget).
The audit leaves each of those as a wait, and the reconciling sweep, not the
audit, [settles](#recovering-interrupted-runs) every one of them but the usage
limit, the overload, work its item depends on, and a pause that still stands
once nothing has continued it for half an hour. Each of those returns and
lets its process exit, so its record goes as still as a killed one's, and its
item is claimed on purpose with the worktree and developer session that
continuation needs. Every one of those is a wait that is still pending, which is
the whole rule: how many repair rounds a run has already been through is history
rather than a wait, so it says nothing about whether the run is coming back and a
run killed after one is a dead claim like any other. The question is asked again
under the run's lease before anything is written, so a run that parks between the
two keeps its claim.

And a claim with no recorded run behind it at all is left alone: the harness
reserves a run before it claims anything, so such a claim is somebody's own and
not the harness's to take back.

An item whose latest run already promoted its change is left alone too, and that
one is left for `yoyo reconcile` rather than for a person: the change is on the
target branch and the item wants closing rather than developing a second time,
which is what the sweep does from the promotion the record holds.

**And an item whose latest run ended holding its change is left alone, whatever
the claim says.** A claim there is not a claim nothing is working on: it is the
one thing saying an item whose change is sitting on a branch is spoken for, and
giving it back buys a fresh run started over the top of that change. Five
endings are in the class, and they are the same five the pull's own
[hold](work.md#letting-the-harness-choose-the-work) reads, so the two cannot
disagree about one run:

- **An approved change the environment stopped** short of its promotion, which
  `yoyo triage resume` finishes. The audit leaves it for that verb, as it leaves
  a wait for the sweep.
- **A run that left somebody a blocker** with its change still on its branch — a
  replay that conflicted against a target that moved, first among them.
- **A run that died inside its own process** with its change still on its
  branch. This one is the ending nothing announced: such a run deliberately
  hands nobody a blocker, so its record ends `failed` rather than `stopped` and
  every rule that looked for a blocker read it as an item with nothing holding
  it.
- **A run whose check stage its bound stopped**, which ends `timed out` with
  its finished change on the branch. The harness
  [continues it at its checks](#what-a-check-stage-may-cost-and-where-the-whole-suite-runs)
  once the load allows, and the audit leaves it for that.
- **A run that ended cancelled while it held its item**, with its branch or
  worktree still there, which is on the development manager's list of stopped
  runs. One that kept neither, whatever stopped it — the operator, a move to a
  new build, the AI provider's usage limit, or a process that went away — holds
  nothing: it is not on her list, its claim is given back, and the item is pulled
  again in its ordinary priority order, neither ahead of fresh work nor behind
  it. A run already on her list leaves it at the next build of the list once its
  branch and worktree are both gone, closed by the harness as `nothing kept`.

The death inside a run's own process is what this rule was written for. On 2026-09-22 run-b0b6d18d's
change on yoyodyne-ifd.436.4 was approved and then stopped at the promotion by a
tracker read that timed out; the run ended `failed` at 04:04Z with its branch
preserved and its pull request open, and the docket named the harness and `yoyo
triage resume`. At 05:00Z the audit read the item as a claim with nothing
working on it and gave it back, the next pull started a run from scratch, and
that run spent a developer and a reviewer re-deriving the change that was
already on the branch and integrated it a second time.

A run whose process was killed has no ending on its record, so the audit ends it
and gives its claim back however much of its half-finished change is on disk.
What is on disk decides what comes next: where the branch or worktree is there,
the run is on the development manager's list and the item is held until she
decides; where neither is, the item is pulled again.

Whether the change is still there is asked of the repository as the audit reads
the claim — the run's branch and its checkout, looked for — and never of the
run's removal flags, which are what a cleanup remembered to write. A look that
could not be made keeps the claim. And every release says on the item what the
look found, because "nothing was working on it" is a sentence about processes
and was read as one about the change: on 2026-09-23 the development manager
crossed yoyodyne-ifd.432.10's re-run cap reasoning that run-838ffc48 had left no
preserved change, from a release that said nothing either way, while the run's
branch held the approved change. A release whose item is held for the
development manager reads:

```text
The harness released the claim on this item at 2026-09-23T01:43:04Z: its run run-838ffc48… was recorded as still in flight and last wrote to its own record at 2026-09-23T01:01:32Z, so the process holding it is gone. Nothing was working on it. Its run ended cancelled while it held the item, so what happens to it is the development manager's to decide, and nothing pulls the item until she has.
What the run left: branch yoyodyne/yoyodyne-ifd-432-10/838ffc48 (checked and there at 2026-09-23T01:43:04Z); worktree …/yoyodyne-ifd-432-10-838ffc48 (checked and NOT there at 2026-09-23T01:43:04Z). That change is still there; a run started for this item should pick it up rather than derive it again.
```

Any other release says instead that nothing was working on the item, "so it was
released to be pulled again".

A release written before the audit looked says none of that, so
[the convergence sweep](#recovering-interrupted-runs) corrects it: where a
released claim's run still has its branch standing and the release did not say
so, the sweep appends a correction to the item naming the branch, the commit it
is at, and why it is kept, and records on the run that it did, so the item is
told once. `yoyo reconcile` prints the branch as kept with its item corrected.

Each release is
[sent to the operators once](reporting.md#reporting-into-slack), in the item's
own thread, as the degraded harness it is. It is said once and never repeated:
what follows is the item being pulled again, or the development manager deciding
about a run the release says is hers, and each says so itself.

The two deaths are worded apart because they are two different histories and a
reader acts on the difference: a run that ended left the claim behind by
finishing without giving it back, which is a hole in the pipeline, and a run
still recorded as in flight is a process something killed. What is done about
them is the same either way, so neither line hands you a chore.

### Who holds an item, and the assignee a claim sets

A claim also sets the item's assignee, to this machine's Git name, because that
is what `bd update --claim` does. The claim records in the item's metadata
(`yoyodyne_claim_assignee`) that it set that name, and every write that gives
the item back afterwards — closing it, blocking it, releasing it, reopening it
after an evidence landing, returning it labelled for the architect's design,
clearing a stale block — clears an assignee so
marked. An assignee a person set by hand is never marked, so nothing the harness
does clears it. If the clear after a give-back fails, the give-back still
stands, and the name stays marked as the claim's, so every surface below says
it was left by an ended run's claim rather than set by a person. The next run
on the item keeps the mark, and its own give-back clears the name.

Nobody reads the assignee to decide anything; it is there for people reading
the tracker. The dashboard's card on an item and `yoyo status <item>` say who
holds the item in so many words: a running run; a person, where the name is not
marked as a claim's and no run has ever claimed the item; or nobody, saying
when the name was left by an ended run's claim, or most likely was, where a run
has claimed the item before and nothing marks the name. The tracker view the
roles read does not read the run records, so a name nothing marks is said there
only to be the assignee and not recorded as set by a run's claim.

Claims made before they recorded their name left it on every item they
touched. The scheduler clears those names by itself, on its first pass after
this change: it clears the assignee on every unfinished item a recorded run
claimed and no run is working on now, appending a note to each, and leaves the
name where no run ever claimed the item, because a person set it. It does not
clear a name from under a run that holds the item; where a recorded run's
claim set that name, it marks it as the claim's instead, so the give-back that
ends the hold clears it like any other. That pass prints one line saying how
many it cleared and left, and the whole list is kept in `assignee-cleanup.json`
in the product's state directory, beside the run records; that file is also
what stops the clean-up running again. A pass that cannot read the tracker,
that the tracker refuses a clear or a mark in, or that cannot write the file
writes no record and says so, and the next pass runs the clean-up again, so
nothing here waits on a person. `yoyo tracker unassign` runs the same clean-up
by hand whenever you want it again, and `--dry-run` lists what it would do and
changes nothing.

## Conversation-carried work that has landed

The other thing a pull closes for you is work no run ever carried. An item
admitted for a role's conversation — `executor: conversation:architect` — lands
as a revision in a document that role owns, and until 2026-09-20 nothing read
that revision back to the tracker: the Lead Product Manager closed such items on
evidence some turns later, and one of them had a developer run spent on it
first. Now every pull reads the documents each marked role owns, along with
each item's title, description, design and acceptance criteria. A revision by
that role whose reason opens with the item's identifier counts toward closing
it. An item whose text names documents the role owns, by path
(`docs/designs/artifact-contract.md`) or by identifier (`artifact-contract`),
is closed at the pull that finds every one of those documents carrying such a
revision. An item that names none is closed at the pull that finds the first
one, in any document the role owns:

```text
yoyodyne-ifd.330 was closed: its architect landed as the 2026-09-07 05:30:00Z revision of docs/designs/management-and-supervision.md
```

The close reason on the item names the document, the revision, the convention
it was read by, and the revision's own words, so a close you disagree with is
one you can read and reopen with a note — and the reopen holds, because the
revision is recorded on the item ahead of the close and a pull that finds the
item open and still carrying it leaves it alone until a later revision lands.
The close reason also says which kind of close it was: for an item that names
documents it lists the revision of each, and for one that names none it says
no named document was checked. A revision opening with the item's identifier in
a document the item's text does not name closes nothing: it is written onto the
item's notes once, as related, with the named documents that still have no such
revision, and the item stays open. A revision that mentions an item further
into its reason closes nothing either. A parked item is never closed this way,
whatever has landed: the pull names it, saying what it is parked for, and it
stays open until the Lead Product Manager closes or retires it, or releases it,
when the next pull closes it. A landing the tracker will not close is
reported on the pass and left for you, and so is the one case a person has to clear by hand — a close the tracker
refused after the revision was recorded and the record could not be taken back
off, which the pass names with the metadata key to clear. [How work
flows](work.md#letting-the-harness-choose-the-work) says what is read and why,
and [the artifacts manual](artifacts.md#artifact-identity) says how to write
the revision so it is read.

## What became of the runs, and what remains of them

Under the stalls, `yoyo status` reads back what the runs themselves recorded
— newest first, the work item, the outcome and the phase the run reached, what
remains of it, what it cost, why the item was chosen, and the reasons its record
kept:

```sh
./bin/yoyo status                    # the four lines, then the twenty most recent runs
./bin/yoyo status --failed           # only the ones that did not succeed
./bin/yoyo status yoyodyne-ifd.90    # one item's runs, without the four lines
./bin/yoyo status --limit 0 --json   # every recorded run, for a script
```

A run's cost is read from its whole event log, so the listing prices only the
runs it shows: the default twenty cost twenty log reads however many runs the
product holds. `--limit 0` is the exception you ask for — it shows every run,
so it reads every event log the product has written, and its cost grows with
the product's history.

The listing below is `./bin/yoyo status --failed --limit 2`:

```text
runs that ended without succeeding, 2 of 9 shown (137 run(s) recorded):
run-19dc9dff153e1eb89a2470f78f02f240 yoyodyne-ifd.1.7 started 2026-09-26T18:02:11Z [stopped, developing, work preserved, checked] $4.62
  selected by the operator: the operator ran this item by name from the command line
  ran under default, configuration cfg-9f2c41ab7e05, harness 9870df6a1b2c
  reason: provider: the provider ended this run without judging the work after 3 of 3 permitted relaunch(es)
  branch (checked and there at 2026-09-26T19:40:02Z): yoyodyne/yoyodyne-ifd.1.7/19dc9dff
  worktree (checked and there at 2026-09-26T19:40:02Z): /Users/you/.yoyodyne/projects/yoyodyne/worktrees/yoyodyne-ifd-1-7-19dc9dff
  preserved developer session: 0f2c41ab-7e05-4c3d-9a1b-6e8f0d2a4c71
run-c81f0a4d7c2b41e6a0f9d3b5e7104c22 yoyodyne-ifd.63 started 2026-08-15T11:47:03Z [failed, no artifacts recorded] $12.80
  selected: no reason recorded
  ran under an account the record does not name, configuration a configuration the record does not name, harness a build the record does not name
  reason: create isolated worktree: primary checkout is not ready for integration
7 further run(s) are not listed here; --limit reports more, and 0 reports all of them
each reason is shown as one line; --json carries what the record holds in full
```

The word in the brackets is what became of the *work*, not of the attempt, and it
comes from a small fixed set:

| word | what it means |
| --- | --- |
| `succeeded` | the work landed |
| `stopped` | it ended on a durable blocker: the item carries it and nothing was discarded; the development manager decides what happens next, except for a first stall of a silent provider stream or of a session whose total budget ran out, including during a repair, which the harness [continues once itself](#when-a-provider-stalls-or-runs-out-of-budget) and which becomes hers only if it stalls again |
| `cancelled` | something stopped it rather than judged it — the operator, a killed process, or retirement after another run confirmed the item's merge |
| `timed out` | the harness stopped it on time; nothing judged the change, and only checks a time limit left unfinished are acted on afterwards — [run again by the harness](#what-a-check-stage-may-cost-and-where-the-whole-suite-runs), then the development manager's once those reruns are spent |
| `failed` | it ended without succeeding and without leaving anybody a blocker |
| `pending`, `running` | it has not finished |

Beside the status and blocker, `stop_class` names the one cause that ended a run
without landing. It uses the existing closed list, extended with the bounds in
[the run-stop inventory](guides/run-stops/causes-and-refusals.md): `check-timeout`, `check-stage-bound`, `check-time-limit`,
`provider-idle`, `provider-budget`, `repair-budget`, `integration-budget`,
`relaunch-budget`, `promotion-wait`, `usage-pause`, `operator-stop`, `manager-stop`,
`redeploy-drain`, `dead-claim`, `developer-account`, `review-account`,
`work-item-escalated`, `work-item-needs-design`, `integration-policy`, `recovery-window`, `context-bound`,
`state-bound`, `event-bound`, `review-bound`, `lost-races`, `review-budget`,
`base-failing`, `forge-queue-required`, and the
inventory's causes outside the work. Other refusals retain their gate names.
The refusal record still controls refunds; a stop class changes no budget
or recovery rule. An older record with no class reads as `unknown`, without
inferring a cause from its prose or its leftover check findings. A run that
succeeded by handing its approved change to the merge queue, which has not yet
landed it or handed it back, has no stop cause at all, because it has not
stopped: Slack says it once, in the item's thread, as waiting to land, naming
the queue and the entry it waits as, and posts no line saying the run ended.
Status prints
`stop cause`, the docket names it, and the run's Slack reason carries its name.
`yoyo status --json` carries the shared read model's `throughput.windows`, whose
`stops_by_cause` counts endings today and in the last seven local days, including
successful escalations that landed nothing. These counts cover the whole run
history even when the displayed history is narrowed or limited. The dashboard's
Throughput section prints the same counts. In-flight waits, successful
landings, and approved changes waiting in the merge queue count as no stop; the
windows count the last under `queued`.

`stopped` covers every ending the harness hands to somebody: an unrepaired
review, a check that kept failing, refused protected paths, a replay the target
branch outran, a provider that would not carry the run, and a promotion the
target branch turns out not to carry. The phase beside the word says where it
stopped and the `reason` under it says what stopped it, so the one word never has
to carry all six. This used to be one word — `failed` — for all of them and for
the two below it, which is how three preserved runs came to read as three
discarded ones.

**A run that stops again after a repair has a new stop, decided afresh.** Once
the harness has carried out a repair the development manager decided, that
decision is done: the run's `repair_continuations` show it was carried out, and
it stays carried out even where the later stop was caused by something outside
the work and the round was given back to the item's budget. The later stop is
judged by the same rules as a first stop, and it looks like one of two things:

- **The harness continues it itself** where the rules say so — a check stage
  stopped at its bound or a check stopped at its own limit, with reruns left
  on this candidate, or a first silent provider session. The development
  manager's list shows the stop with its own cause, says the earlier repair was
  carried out, and names the harness as the next mover. The item's hold says the
  harness continues it, and nobody is asked to decide anything.
- **The development manager decides it** everywhere else — the reviewer still
  asking for repair, a failing check, or the check reruns on this candidate
  already spent. Her list shows it as undecided, with its own cause, and says the
  earlier repair was carried out and decides nothing about this stop. The item's
  hold names her as the one to move it.

In neither case is the earlier repair shown as still waiting for the harness to
carry it out, and it is never carried out a second time: `yoyo triage repair`
refuses to repeat it, and another repair is a new decision that spends a further
grant. A decision she records about the later stop itself still comes first,
ahead of the harness's own continuation. No counter or budget is reset by any of
this — the run's repair attempts and check reruns, the item's review rounds and
grants, and the harness's own continuation allowances all stand as they were.
Until yoyodyne-ifd.428.74, a round given back made the earlier repair read as
never carried out, so the harness carried the same decision out again each time
the checks timed out, and every surface showed it as owed.

A blocker outranks the run's own status, `succeeded` included. The last of those
endings is the one where that shows: a run promotes its work, records it, and
`yoyo reconcile` then finds the target does not carry the promotion, so the item
goes back to the development manager's docket while the run's record keeps the status it wrote
for itself before anything contradicted it. `--json` shows both — a `status` of
`succeeded` beside an `outcome` of `stopped` — and the outcome is what became of
the work.

Beside it, every run that did not succeed says what remains, and it says it
from the repository rather than from the run's removal flags: the listing looks
for the run's branch and its checkout as it is printed. `work preserved, checked`
is either of them found there, `work gone, checked` is neither, and `no
artifacts recorded` is a record that names neither. Where the repository could
not be asked, the listing says so — `work possibly preserved, not checked`, with
the reason on the artifact lines — rather than reading the flags out as though
they were a look; a flag is what a cleanup remembered to write, and on
2026-09-23 run-838ffc48's flags said removed while its branch held the approved
change. The branch, the worktree, and the developer session are then named under
the run, each with what the look found and when, so looking at the change is not
a trip through the run's JSON for a path. `--json` carries the same answer as
each run's `found`. A successful run removes what it made by design, so it says
nothing about preservation at all; a run still in flight holds everything it
has.

The third phrase states an absence rather than claiming the run made nothing —
the same discipline as the `selected: no reason recorded` and `an account the
record does not name` lines below, and for the same reason: a listing that turns
an empty field into a reassurance is the failure this one exists to remove. In
practice it is a run that broke before it got a worktree, which is also why the
second run above has no phase between the two words: the phase is only recorded
once the worktree exists, so any run carrying one has a branch and a worktree and
reports what the look found of them with the paths underneath.

The `selected` line is on every run, including — in those words — a run that
recorded no reason at all. That is deliberate: work the harness chose and cannot
account for is exactly what you most need to see, and a line left out would read
as a reason you had already looked at rather than as one nobody wrote.

The `ran under` line beneath it is the same shape of fact and is printed for the
same reason: which provider account the run spent, the revision of the
configuration that set it up, and the revision of the harness that dispatched it.
A project with one account reads `ran under
default`; a pooled one reads whichever account the pool served that run, which
is what makes a rotation something you can see rather than infer. The revision is
a digest of the effective configuration, so two
runs carrying the same one were configured identically and a run whose
configuration was edited under it is distinguishable from one that was not;
`yoyo config show` prints the active revision. A run recorded before any of the
three was carried says so, in those words, rather than showing a blank.

The `harness` on the end is a Git object name, shortened here and carried whole
by `--json`. It is there because a process runs whatever binary it was started
with while the harness moves on underneath it, so a run that behaved like a build
from before the fix is otherwise indistinguishable from a fix that does not work —
which is how a week of deployment defects came to be read as code defects. A
binary installed without the stamping records none, and the line says so rather
than inventing one: a comparison nobody can make is an answer, and a comparison
made against the wrong commit is not.

The first word of the `reason` names the recorded gate or bound from the
run-stop inventory. It is read off the record rather than worked out from the
evidence printed under it: a `failing check` is what the last repair was handed,
and can still be there when the provider later stops the run. A run recorded
before the class existed prints its reason as recorded and names its stop cause
`unknown`, as the second run above does.

The words after the class are the run's own failure where it recorded one, and
otherwise the blocker its item was handed back in: a stoppage `yoyo reconcile`
settles onto a run some killed process had already ended can carry the blocker
and no failure, and the line says the blocker rather than nothing. A run that
ended without succeeding and whose record gives neither says `the record names
no reason`, in the same words the channel's line uses for it. The reason is one
derivation in the run's record, so this line and the channel's give one reason
for one run.

Each of the other reasons is printed under the run it belongs to and named for
what it is, because the records keep them apart deliberately. Only `reason` is the
run's own account of why it ended. An `outstanding publication`, an `outstanding
cleanup`, a `failing check`, and a `completion recorded late` are recorded around the work,
and a run can carry one of them with its change already promoted. The last of
those is the class whose work-item note is itself unreliable — recording that
note is part of what was failing — so the run record this verb reads is its
authoritative home. A succeeded run that stopped short of one of the first,
second, or last of these carries it as its `reason` too, under `publish`,
`cleanup`, or `recording`, and the line it came from is not printed a second
time.

`outstanding` in the brackets marks a finished run that still owes somebody a
step, and the `outstanding:` line under it says which — cleanup that is not
recorded as finished, or a merge the forge queued and nothing has settled — so
the marker is never left for you to go and interpret out of the run's JSON.
[`yoyo reconcile`](#recovering-interrupted-runs) is what settles either. The
marker is said only of finished runs: one still in flight owes its own remaining
steps by definition.

Naming an item reports one more thing under its runs, because it is the one
question no run can answer: what that item has cost and what it has been given.
Every budget a run spends starts again at zero in the next run, so an item handed
back, run again, and handed back again is an item nothing bounds. The per-item
counters are what bound it:

```text
triage of yoyodyne-ifd.90: triage has spent 2 passes on it
  review rounds: 3 spent across every run of this item, under the cap of 4
  repair grants: 1 of 1 permitted; re-runs: 0 of 1; each is refused by its own budget or once no round remains
  merge re-arms: 1 across every publication of this item, 1 permitted per publication
    publication:run-a#92: 1 of 1 permitted
  waiting, re-scoping, and escalating spend nothing and stay available; a re-arm spends only its own budget, whatever the rounds say
```

Every figure here is a budget, and the first line counts what has been spent
rather than how many times somebody looked. Only three of the development
manager's eight decisions spend anything — a repair grant, a re-run, a merge
re-arm — so an item it escalated or told to wait shows `triage has spent nothing
on it` and zeroes across the rest; a cap it crossed moves a ceiling rather than
a count, and is reported on the crossing lines beside these. **That is not evidence nobody looked.** The
decision itself is recorded on the work item, which is where to read whether
stopped work has been decided and what was decided; an escalated item is blocked
there as well.

A **round** is a reviewer verdict that sent a developer attempt back, counted
across every run of the item. A re-review no developer attempt produced is not
one, so a promotion that [loses its race](guides/configuration/publishing.md#losing-a-race-for-the-target-branch)
and gets a fresh verdict on the replayed change is not charged for it, whichever
way that verdict goes. Neither is a verdict that approved the change: the cap
stops an item buying the same argument another round, and an approval ends the
argument. Neither is a repair whose whole residue is one finding the reviewer
disposed of as `out_of_scope` — the reviewer said the work is right and named one
thing beside it that is not this change's to do, which is the same ending with a
note attached; the work still goes back to the developer and still spends one of
the run's own repair attempts. The disposition decides this, not the severity: a
single `minor` finding with no disposition is a round like any other. An uncharged verdict is still
recorded rather than passed over, because the exclusions are one mechanism — an
attempt already answered about is charged at most once — and a promotion only
ever follows an approval. Rounds are what runs actually spend, and every run
records them.

The lines under it are the budget for what triage can decide about work that did
not land — another go at the change, a re-run, a re-armed merge — and they move
when [the development manager decides one](guides/conversation/deciding-stopped-work.md#deciding-what-becomes-of-stopped-work).
Each is recorded before the action it counts takes effect, so a crash cannot
double-grant, and each is refused once its budget is spent. A grant and a re-run
are each once per item and are also refused by the rounds — the grant truncated
to what the cap still has room for, the re-run refused outright once none
remain — and a merge re-arm is bounded on its own because it buys no round at
all. It is the one budget here that is not the item's: what a re-arm repeats is
one merge request the reviewer's verdict already authorized, so it is bounded
once per publication, and the line above names each publication that has spent
any of it. An item that published three times has three separate budgets, and a
second drop of one publication is an escalation rather than another re-arm. The
rounds alone would bound neither of the first two on an item whose runs
keep stopping before a reviewer ever sees them. The
numbers are the `triage` keys in [the configuration
guide](configuration.md#what-one-work-item-has-been-given). An item triage
has spent more than one pass on says so in the first line, which is the fact
worth looking for: work that keeps coming back is usually work where something
other than the change is wrong.

The listing folds each reason onto one line and bounds it at 160 bytes with
an ellipsis, never cutting mid-character, so a reviewer's whole verdict does not become the listing;
`--json` carries what the record holds in full, along with the same figures.

Cost comes from the same recorded evidence [`yoyo cost`](guides/reporting/what-the-work-cost.md#what-the-work-cost)
prices from, so a run still going reports what it has spent so far, and one
whose event log no longer survives reads as `cost unknown` rather than as free.

Reading a run decides nothing about it, so this holds nothing and settles
nothing: a run another process is executing is listed exactly as a finished one
is. Reporting a failure is not itself a failure either — the exit status says
whether the records could be read, so a script can read this without guarding
against the answer.

## What each invocation of a run was sent

A developer's instructions are made of parts: the harness's contract, the
persona, the architectural invariants, the work item and its notes, and for a
repair the findings it was handed back. Most of them are in the repository, but
the work item, its notes and the findings are not, and they have usually changed
by the time anyone looks. So the harness keeps the whole text of every developer
and reviewer invocation, written before the provider is started, and reads it
back exactly:

```sh
./bin/yoyo invocations run-19dc9dff153e1eb89a2470f78f02f240      # each invocation, its settings, its parts and their sizes
./bin/yoyo invocations run-19dc9dff153e1eb89a2470f78f02f240 2    # the exact text of the second one
```

An invocation is one start of the provider. A repair, a continuation that starts
a new provider session, the review of a change, and a second asking of a reviewer
whose verdict could not be read are each their own, numbered in the order they
started. The text is printed message by message, each between lines that say its
size in bytes, so it can be taken out whatever it contains.

A developer's text is kept as named parts: the harness's contract, the persona,
the architectural invariants, the work item and its notes, and what that
invocation adds, such as findings a repair is handed. A reviewer's is kept as its
contract, its persona, the tools note, any skills and instruction files the
project names, and the message it was sent. Each part says where it came from:
the harness build, a repository file (with the commit where the harness knows it,
and the persona's version, which pins its content), or a tracker item and the
time it was read. The parts the invocations of a run share are stored once. When
the run inspector shows a run (`run.inspect` in a conversation), it lists each
invocation with its parts, sizes and origins, and never the text.

What it holds, and does not:

- It holds every message the harness gave the provider, in order, and the
  settings it was started with: the provider and the version of its program, the
  model, the effort, the tools allowed, the working directory and the commit it
  was at.
- It does not hold what the provider's own program adds by itself, such as its
  built-in instructions and files it loads from the checkout, like `CLAUDE.md`.
  The harness cannot see those. The version and commit it records say where to
  find them, and the command says so each time.
- It is shown exactly as sent. A secret in it is a fault in what the harness
  sent, and this makes the fault findable; nothing is removed from the copy.
- A part that is missing or no longer matches the digest recorded for it is said
  plainly, and the command exits non-zero without showing text in its place.
- The merge queue's review of a candidate is kept with the run whose change the
  candidate carries, as a reviewer invocation at the candidate's commit, so
  `yoyo invocations <run>` lists it after that run's own reviews.
- Management conversation turns are not kept this way. A branch review belongs
  to no run and is not either.

It is kept under `invocations/` in the product's state directory, on this machine
only, with the same file permissions as the run records. Each distinct part is
stored once, compressed, under the digest of its content, so the contract and
persona that many invocations share cost one copy; each invocation has one small
entry beside them. Nothing is copied into the tracker, Slack or the dashboard,
and nothing is removed: how much room it takes has not been measured yet, and no
limit is set before that.

If the record of an invocation cannot be written, the provider is not started.
The run stops, and says that what it was about to send could not be written down;
the cause is the machine's, not the work's, so no repair attempt is spent.

## Watching from a browser: the dashboard

`yoyo dashboard` serves what `yoyo status` reads — [the
summary](#where-things-stand-in-five-answers-the-summary), the four lines, the
capacity state carried under them, what the harness is spending, and what
landed — to a browser on this machine, as one page of nine sections opening
with what waits on you and then the summary, with the reports not yet handled,
the merge queues, your interventions, and the MCP calls shown in their places
only where there are any, and keeps serving it until you stop it. With
[`services.dashboard.hide_summary`](configuration.md#services) set, the page
leaves the summary out:

```sh
./bin/yoyo dashboard              # a port the operating system chooses
./bin/yoyo dashboard --port 8765  # one you can bookmark
```

The configuration's [`services.dashboard`](configuration.md#services) entry
declares the dashboard as a part of the product — its port, the address it
binds, the hosts a request may name, and where a supplied token comes from.
With the entry enabled, [`yoyo start`](#starting-the-product-and-stopping-it)
starts the dashboard with the rest of the product, on the entry's port, and
`yoyo stop` stops it; [the dashboard under the
product](#the-dashboard-under-the-product) is how. Started by hand, as below, it
still binds 127.0.0.1 and serves on `--port`, and answers to that address and
`localhost` alone; the one thing it reads from the entry is `token`, and it
reads that whether or not the entry is enabled. Whichever way it was started,
who it accepts — each person's own token, and a stored shared token — is read
again every ten seconds while it runs ([who the dashboard accepts is applied
while it runs](#the-dashboard-under-the-product)).

With `services.dashboard.token` at its `generated` default, started by hand, it
prints the token to your terminal when it starts:

```text
dashboard for yoyodyne serving at http://127.0.0.1:52341/
token: 9f2c41ab7e05…
the page asks for the token and keeps it in this browser's local storage for the dashboard's address, shared by its tabs and windows; a tool sends it as `Authorization: Bearer <token>` to /api/standing, /api/summary?since=today or ?since=week, /api/throughput, /api/spend, /api/backlog, /api/delivery, /api/accomplishment, /api/documents, /api/items/<work-item-id>, /api/program-managers/<agent>, and /api/session, and a person's own token posts the operator's approve, decline, and ask to /api/acts/decide and /api/acts/ask
a restarted dashboard prints a new one; stop with ctrl-c
it is also in …/projects/yoyodyne/state/dashboard/token while this dashboard runs, and `yoyo dashboard token` prints it
mason approves, declines, and asks from the page with their own token, read from the keychain item yoyo-dashboard.yoyodyne.mason under the account yoyo and not printed
who it accepts is read again every 10s, so a person bound or a token stored, changed, or removed is applied without a restart
```

It also writes the token to the token file described below, except while the
product's own dashboard is running, whose token the file then keeps; it says
so in place of the last line.

The line before the last is one per person who [binds a token of their
own](#deciding-from-the-page); with nobody bound it says the page reads only
and refuses every approve, decline, and ask.

**A configured token outlives a restart.** Set `services.dashboard.token` to
`keychain` or `file` and the command reads the token from the store the
setting names — the keychain item `yoyo-dashboard.<product id>` under the
account `yoyo`, or the file `<state root>/projects/<product id>/state/dashboard.token`
— and serves under it, so a restart serves under the same token and nobody is
handed a fresh one to paste. It prints where the token was read from and never
the value:

```text
dashboard for yoyodyne serving at http://127.0.0.1:8765/
the token was read from the keychain item yoyo-dashboard.yoyodyne under the account yoyo, as services.dashboard.token names, and is not printed
the page asks for the token and keeps it in this browser's local storage for the dashboard's address, shared by its tabs and windows; a tool sends it as `Authorization: Bearer <token>` to /api/standing, /api/summary?since=today or ?since=week, /api/throughput, /api/spend, /api/backlog, /api/delivery, /api/accomplishment, /api/documents, /api/items/<work-item-id>, /api/program-managers/<agent>, and /api/session, and a person's own token posts the operator's approve, decline, and ask to /api/acts/decide and /api/acts/ask
it outlives a restart: a restarted dashboard reads the same one; stop with ctrl-c
```

A store that does not hold the token refuses to start, before anything is
bound, with the command that stores it — the same one
[`yoyo doctor`](#checking-the-installation) prints under `service:dashboard`:
`security add-generic-password -s yoyo-dashboard.<product id> -a yoyo -w` for
the keychain, which prompts for the token so it never reaches a shell history,
and `mkdir -p … && (umask 077 && openssl rand -hex 32 > …/dashboard.token)` for
the file. A stored token is accepted from the bearer header alone, exactly as a
generated one is. The keychain is macOS's; on another platform the `keychain`
source refuses by name and says the file is the store that platform has.

Open the URL, paste the token into the page, and the page shows where the
harness stands and asks again every ten seconds. The same answers are served as
JSON to anything that sends the token as a bearer header: at `/api/standing`,
the `standing` object `yoyo status --json` carries, from the same derivation,
so the page and the terminal cannot disagree about a number; at
`/api/summary?since=today` or `?since=week`, the `summary` object `yoyo status
--json` carries, made from the three readings here rather than read again; at
`/api/throughput`, what landed over today and the last seven days, counted from
the run records `yoyo status` derives each run's outcome from; and at
`/api/spend`, what the harness spent over the last twenty-four hours and the
last seven local days, with a line for each of the last thirty local days,
priced by the same reading `yoyo status --spend 30` prints. That third reading
reads the event log of every stream still going, and of every stream that has
finished since the last reading; what a finished stream spent is read from its
log once and kept beside the logs, under `spend-index` in the product's state
directory, so a later reading opens only the kept spend of the streams that
spent inside the thirty days or the rolling day, and the rolling day and the
days around it come off the same pass. The first reading after an upgrade still
reads every log once, which is seconds of work, and the page asks for it once a
minute rather than every ten seconds. The kept spend can be deleted at any
time: the next reading reads the logs again and keeps it afresh.

At `/api/accomplishment` it serves what the spend of the current week and the
three before it accomplished — each role's passes by what they led to, each
review by whether it prevented a defect, and each completed item's full cost —
read exactly as `yoyo status --spend --from` reads it for any days
([what the spend accomplished](guides/reporting/what-the-work-cost.md#what-the-spend-accomplished)). It
reads the whole spend log and the tracker actions in every conversation's log,
so it is rebuilt every fifteen minutes rather than every minute, and the page
asks for it only when **What the spend accomplished, by role and by week** is
opened under the spend box.

**Those answers, and the delivery measures below, are snapshots, built in the
background and never per request.** The dashboard reads the standing every ten
seconds and the throughput, the spend, and the delivery measures every minute — each interval counted from the end of
the last build, so a build slower than its interval never runs back to back —
and answers every request with the latest reading it has, however many tabs
are asking: two tabs cost one build. Each answer carries, under `snapshot`,
when the reading was taken (`taken_at`), how old it was when served
(`age_seconds`), its interval (`interval_seconds`), how long the latest build
took (`build_seconds`), and `stale` where it is older than two intervals and
two of those builds — a build that is stuck rather than merely slow, since a
reading that takes a minute to build is never younger than a minute; the
reading's own fields are beside it exactly as before. A build that fails
leaves the last reading served, with what the failure said and when under
`snapshot.failure` and `snapshot.failed_at`, rather than a refusal; only a
reading no build has ever produced is refused, with the failure. The standing's
first build starts when the dashboard does. A request that arrives before any
build has finished waits four seconds at most, and is then refused saying how
long the first build has been under way, and the page asks again. A reading
nobody has asked for in five minutes stops being built until somebody asks
again, when it is served with its age while the next one is taken. Until yoyodyne-ifd.432.16 every poll of every tab rebuilt the
standing from the whole tracker listing and every run record: at a load average
of 117 one build took 6.4 seconds, and under more load it passed the tracker's
thirty-second timeout and the page hung or showed errors exactly when the
harness was busiest.

The open and ready work a standing shows comes from one listing of the
tracker shared by every dashboard tab, `yoyo status`, Slack, and the passes on
the machine, and the tracker is asked for it at most once a minute however many
of them ask. So five standings in six are read from a listing up to a minute
older than the standing itself, and the standing says when that listing was
taken under `tracker_listing.taken_at`; the page prints it beside the
standing's own age. A listing that fails does not take the work off the page:
the last good listing is used in its place, `tracker_listing.failure` and
`tracker_listing.failed_at` say what the failed listing said and when, and the
page says the work shown is the tracker's last good listing and when it was
taken. `yoyo status` and Slack say the same under the not-startable line,
in the short hourly message too: `not fully read: the open and ready work is
the tracker's last good listing, taken …, because the latest listing failed
at …: …`. The health observation counts the held work as not read whole, with
the same words, for as long as the listings keep failing. The delivery
measures at `/api/delivery` cannot say how old their figures are, so they do
not use a kept listing: they report the tracker as not read, saying what the
failed listing said and when the last good one was taken. Only where no
listing has ever succeeded is the work said to be unreadable everywhere.

At `/api/delivery` it serves the factory's delivery measures — modelled on the
measures software teams commonly use for how often and how safely they ship:
how many changes merge, how long a change takes from being asked for to being
merged, how often a merged change turns out broken, and how long a breakage
takes to put right — for each of the last thirty days and the last thirteen
weeks, oldest first. Every day, and every week from Monday to Sunday, is
counted in your local time zone, which is the zone of the machine the dashboard
runs on, and named under `zone`, such as `America/New_York`. The dashboard
takes the zone's name from `TZ` where it is set, and otherwise from where
`/etc/localtime` points; on a machine whose zone it cannot name, it counts in
Pacific time and names that instead. A merge is a change whose run recorded a
promotion, counted where `/api/throughput` counts it landed. For each period:

- `merges`: how many changes merged, and which.
- `lead_time`: from the item's filing in the tracker to its merge, as the
  median, the 90th percentile, and the spread, and split into stages:
  `queued` (filing to first run), then `developing`, `checks`, `review`,
  `repairing`, and `merging`, read from each run's event log, with the review
  and repair rounds counted per change. No stage is read from the tracker's
  dependency records.
- `change_failure`: the share of merged changes that were reverted on their
  target branch (a revert git wrote, naming the merged commit), whose landing
  checks failed on the merge commit, or that a bug filed within 48 hours cites
  by item or pull request. `settling` counts changes merged less than 48 hours
  ago, for which a bug may still be filed.
- `recovery`: how long the factory itself stayed broken — a run of failed
  recurring passes, a scheduler stall, or a factory stall — from when it began
  to when it cleared, counted in the period it cleared; the current period also
  lists what is still broken.
- `rework`: the share of merges whose item is a bug. A merge whose item records
  no kind is counted as not a bug and shown beside the rate, with the share of
  such merges, so the rate is labelled a minimum under `minimum`.
- `hand_steps`: the operator's recorded hand steps per merged change, counted as
  [`yoyo intervention`](#counting-your-hand-steps) counts them, and labelled a
  floor, because a step outside the harness is counted only if somebody
  recorded it.
- `first_pass`: the share of merged changes whose first check run and first
  review both passed, taken over the changes whose event logs record both.
- `tokens`: the tokens each merged change cost by model, across every run made
  for it, from the usage the provider reported; changes with no usage recorded
  are counted apart.

Every measure names the records it was read from under `read_from`. A measure
whose records could not be read says why under `not_recorded` and carries no
number, never zero; one read from only some of its records names the rest under
`not_read`. `sources` says, record by record, whether it could be read.

A fourth answer is
served one item at a time, at `/api/items/<work-item-id>`: the work item whole
— the tracker's own fields, and the run the harness last made for it as
`yoyo status <item>` lists it — which is what the page's
[card on an item](#opening-a-work-item) reads. It costs a tracker command, so
the page asks for it when a card is opened and not before, and never reads the
tracker itself. An id the tracker holds nothing under is refused as not found,
in fixed words that do not name the id back; an id that is not the tracker's
shape is refused before anything is asked. A fifth is served the same way, one
[program manager](designs/program-manager.md) instance at a time, at
`/api/program-managers/<agent>`: the instance exactly as the standing carries it
under `standing.program_managers`, and its current lane report whole beside it,
which is what the page's [card on a report](#opening-a-program-managers-report)
reads. A name the read model knows no instance under is refused as not found,
in fixed words that do not name it back, and a name that is not an agent's
shape is refused before anything is read.

A sixth is served when it is asked for, at `/api/backlog`: every work item
the tracker holds, open and closed, oldest filed first, which is what the
backlog page charts. Each item carries `filed_at` and `closed_at` from its own
record (`null` where the tracker gave none, and on work that is not closed),
`priority`, `labels`, `kind`, `parent` where it was split from another item,
`done_by` — `developer run`, the role whose conversation carries it, or
`conversation, role not named` — and `state`: `ready`, `waiting`,
`in progress`, `closed`, or `not read`. A waiting item says what holds it in
`waiting_kind` and `waiting_on`, in the words `yoyo status` uses for the same
item, because both come from the one queue reading. `origin.filed_by` is who
asked for the item as its admission recorded it, and `not recorded` for an item
admitted before origins were recorded; it is never guessed. A tracker that
could not be listed is said under `tracker_problem` with no items, never as an
empty backlog, and readiness that could not be read is said under
`readiness_problem`, with each admitted item's state `not read`.

### The backlog page

The link "The backlog over time" in the main page's header opens the backlog
page, at `/backlog`, which charts `/api/backlog` so you can see whether work
arrives faster than it lands. It uses the main page's token, so a tab already
signed in opens it signed in. It reads the backlog when it opens and every five
minutes after, and changes nothing.

Three controls choose what is drawn. **Show** is items filed in each window,
items closed in each window, or items open at the end of each window. **Split
by** is nothing (one total), priority, who does the work, label, ready or
waiting, or who filed it. **Time scale** is hourly (the last seven days), daily,
or weekly, with weeks starting Monday. Every window is in your local time
zone, the one your browser reports, and the page names it, for example
`America/Los_Angeles (PDT)`. A part split from an existing item is counted under the
item it came from, as one series of its own called "split from an item"; the
check box beside the controls counts parts as new filings instead.

Each item is split by what it is now, not by what it was in the window: its
priority, labels, who does it, and whether it is ready are the read model's
current values. An item with several labels is counted under each, so the
label series add up to more than the items. An item whose admission recorded no
origin is drawn under "unknown: no origin recorded". An item whose filing or
closing time the tracker did not record is left out of what that time decides,
and the page says how many there are.

Under that chart, a second one answers whether more work is closing than a
week earlier. It draws the work items closed in each day or week as a line,
with a bar over each point for the change: a day against the same weekday a
week earlier (Monday against last Monday, not against Sunday), a week against
the week before. A bar is green and above the zero line for more, red and
below it for fewer, and its height is the difference. The day or week still
under way is drawn dashed and faded, and is compared with only as much of its
comparison as had passed by the same weekday and time of day: today until now
against the same weekday last week until the same time, and this week from
Monday until now against last week from Monday until the same weekday and
time, never against the whole of last week. Its **Time scale** is daily or
weekly, in the same local time zone with weeks starting Monday, and its
**Label** keeps only the items carrying one label, from every label a closed
item carries. Hovering on a point shows the count, the count it was compared
with, and the difference, and the same figures are in its own table. Every
closed item is counted, parts split from an item included.

The page draws its charts with Chart.js 4.4.1, which the build carries in
`internal/dashboard/assets/chart.umd.js` and the dashboard serves itself, so the
page loads nothing from anywhere else. Nobody checks the library in by hand: it
is a [pinned outside file](guides/configuration/agents.md#pinned-outside-files), declared by the record
`internal/dashboard/assets/chart.umd.js.yoyodyne-source.yaml`, and the harness
fetched `chart.umd.js` and its license, `chart.js-LICENSE.md`, from
`cdn.jsdelivr.net`, the host this project lists under `outside_files`; changing
the version is changing that record in a reviewed change. The page loads the
library only where it matches that record: the checksum the harness wrote
there, the version it names, and the MIT license beside it. A build whose
library is missing or does not match shows the figures as a table and says the
chart library is not in this build. The table, under "The figures as a table",
is under each chart either way. Each series is told apart by its point shape and
line pattern as well as its colour, and the chart's text and rules take the
page's light or dark colours.

### The delivery page

The link "How the work ships" in the main page's header, beside the link to the
backlog page, opens the delivery page, at `/delivery`, which charts
`/api/delivery` so you can see how often changes merge and how safely. The
backlog page links to it, and it links back to both. It uses the main page's
token, so a tab already signed in opens it signed in. It reads the measures when
it opens and every minute after, and changes nothing.

One control chooses the time scale: daily, the last thirty days, or weekly, the
last thirteen weeks from Monday. The page names the zone the periods are counted
in, for example `America/Los_Angeles (PDT)`, and says so when your browser is in
a different one, since the dashboard counts in its machine's zone rather than
the browser's.

Each measure has a panel of its own, a chart with a table of the same figures
under it, newest first: changes merged; lead time, from filing to merge, as the
median and the 90th percentile; lead time by stage, as each stage's median;
the change failure rate; recovery time; the rework rate, with the share of
merges whose item records no kind beside it; hand steps per merged change, which
is at least the recorded count; the first-pass rate; tokens per merged
change, one series per model; and check times: for each heavy check, how many
times it ran and passed, the median time of the runs that passed, the median
wait for a free place to run it, and how many runs were told to run the whole
module and why, read from every run's event log whether its change merged or
not ([how long the heavy checks took](guides/configuration/runs.md#how-long-the-heavy-checks-took-week-by-week)).
Durations are in hours on the charts and in words in the tables, except the
check times, which are in minutes and to the second, and shares are
percentages. Each panel names the records its measure was read from.

A figure the reading does not carry is never drawn as zero. Where a measure's
records could not be read for a day or week, its table says `not recorded`,
its chart leaves a gap in the line there, and a note under the chart gives the
reason and the days or weeks it held for; a source the dashboard could not read
at all is also named at the top of the page. A day or week in which nothing
merged says `nothing merged` in the tables of the measures taken over merges,
and is a gap too, because a rate over no changes is not zero. A figure that
really is zero, such as no failed changes among two merged, is drawn as zero.

The page draws with the same chart library as the backlog page, the one copy
the build carries in `internal/dashboard/assets/chart.umd.js`, loaded only where
it matches its record, so the page loads nothing from anywhere else. A build
whose library is missing or does not match shows every measure as its table,
open, and says the chart library is not in this build. Each series is told
apart by its point shape and line pattern as well as its colour, and the charts
take the page's light or dark colours.

### The Design Documents page

The link "Design Documents" in the main page's header, with the number of
documents due beside it, opens the Design Documents page, at `/documents`,
which lists `/api/documents`: every design, specification, decision, and
scoped invariant whose header names the code it covers, and every design the
review of every design against the code or a check put on the list. It uses
the main page's token, reads the documents once a minute, and changes nothing.
It reads only the documents' headers, the record of document checks, and the
target branch's history, so it makes no provider call and spends nothing.

Documents are grouped by state, each state written as words beside its
colour: **needs update**, where the last check found the document untrue;
**needs review**, where the last check could not tell, code it covers has
changed since it was last checked, or it was never checked; and **current**, hidden until you tick "show the
documents that are current". Each document shows how many days it has been
behind the code, what the last check found, how many commits to its code
landed since, a link to the forge's comparison of those commits where the
remote is on GitHub, and an Open link. The Open link opens the document in the
editor `services.dashboard.editor` names, VS Code by default, in the harness's
own copy of the documents as the target branch holds them, kept under the
state root and replaced when the branch moves, never your checkout. The
summary at the top also says how many code files no part description covers,
which are due a part description and which `yoyo document uncovered` lists.

While epic mode is on, a group above needs update lists the documents kept
waiting for the epics, each with **kept waiting** written beside it, or **kept
by your answer** once you have answered to keep it, and who has to act next, as
`yoyo status` lists them (see
[which epics the factory works on](#which-epics-the-factory-works-on)). It is read from the harness's own
record of what epic mode did not start, beside the headers and history, and
still changes nothing.

`yoyo document behind` and `yoyo document due` list the same states in a
terminal, `due` with what each last check found and the week's budget,
`yoyo document check <id>` checks one document by hand, `yoyo status`
counts them and the code with no part description in one line, and
[the artifacts guide](artifacts.md#what-a-document-covers) says how a
document records the code it covers and how the quick check after each landing
decides its state.

### The dashboard under the product

With `services.dashboard.enabled` set, the dashboard is one of the parts the
[supervisor](#starting-the-product-and-stopping-it) starts, keeps running,
moves onto each new build, and stops with the product. Nobody starts or
restarts it by hand. This follows the design's rules for the dashboard under
the supervisor and for the generated token
([observability and dashboard](designs/observability-and-dashboard.md#under-the-supervisor)).

**It is started, and counted as started, only once it is confirmed.** The
supervisor runs `yoyo dashboard --port <services.dashboard.port> --start-id
<id>` detached, logging to `projects/<product>/state/dashboard.log`, and writes
down the start identity it handed it, with the process and the build, in
`projects/<product>/state/dashboard/supervised.json`. The dashboard records
itself under that identity in `dashboard/instances/`, holding a lease for as
long as it runs, publishes its token, and then serves nothing but its health
answer, at `/api/health`, until the supervisor has made one request carrying
the token, at `/api/ready`, and had it accepted. That request is made on a
second loopback port the dashboard opens for it alone, so it reaches the
dashboard just started and no other. A dashboard that does not become ready
within a minute is stopped and the start counted as failed, against the same
backoff and bound as a death. A dashboard is taken up as the product's only
where its record carries the start identity the supervisor wrote down and its
process is the one that start launched.

**Where the token is.** A generated token is written to
`projects/<product>/state/dashboard/token`, in a directory of mode 0700 and a
file of mode 0600 owned by you, by writing a new file and renaming it over the
old one, so a reader sees one whole token. A link, another owner, or wider
permissions at either path is refused and left as it is: the dashboard then
never becomes ready, serves nothing, and the supervisor leaves it down as
degraded with the path and the reason on the "Needs a human" line. It never
falls back to writing the token anywhere else. `yoyo dashboard token` prints
it, for you; it is refused from a process the harness started for a role.
`yoyo status` names the file and that command and never the value, and so do
the dashboard's log, its records, and the supervisor's. A token from
`services.dashboard.token: keychain` or `file` is never written there; the
supervisor reads it from its store to make the readiness request, and the
dashboard serves under it as before.

**When the token changes.** Only a new dashboard process makes a new one. A
supervisor that is restarted, or that takes up a new build itself, reattaches
to the dashboard still running and keeps its token. A dashboard that is
replaced — moved onto a new build, or started again after it died — makes a
new one, and the page asks for it again; `yoyo dashboard token` prints the new
one. A dashboard that stops cleanly removes the file it wrote, and never one a
later dashboard wrote over it.

**Moving onto a new build has no gap.** The new dashboard is started on the
same port while the old one still serves it — a supervised dashboard binds its
port so that the dashboard replacing it can bind it too — and the old one is
stopped only once the new one has been confirmed ready. The supervisor knows
the old one, and every earlier dashboard it started, by the start record it
keeps of each start rather than by the port it serves on, so one left on a
port the configuration has since moved away from is stopped too, and each stop
is said in the supervisor's log. A dashboard somebody started by hand on the
new one's port is stopped at the same moment; one started by hand on another
port is left alone and reported as not started by the supervisor. A dashboard from a build before this, which cannot share
its port, is stopped first where the new one's log says the port is held, and
the new one is started again once; that is the one move with a moment of no
dashboard, and it happens once, as the product takes the dashboard over.

**It listens only on this machine.** The dashboard the supervisor starts
listens on `services.dashboard.bind` where that is a loopback address —
`127.0.0.1` unless the entry names another — and answers to that address,
`localhost` beside it, and the names `services.dashboard.allowed_hosts` adds.
An address that is not loopback is refused: the supervisor starts no dashboard
on it, and leaves the part down as degraded at once with the reason, `services.dashboard.bind "…" is not a loopback
address, and the dashboard listens only on this machine`, on `yoyo status`'s
fourth line rather than starting it into the same refusal five times.

**Who the dashboard accepts is applied while it runs, every ten seconds, with
no restart.** Every ten seconds a running dashboard — the product's or one
started by hand — reads the configuration and the token stores again and
replaces whole who it accepts:

- **the people bound under `operators`** — an entry with a `dashboard_token`
  added, taken out, or given other grants;
- **each one's own token** — the file `dashboard.<name>.token` under the
  product's state directory, or the keychain item
  `yoyo-dashboard.<product id>.<name>`, appearing, changing, or removed;
- **its own shared token**, where `services.dashboard.token` is `keychain` or
  `file`, changing or removed in that store;
- **`services.dashboard.allowed_hosts`**, for the product's dashboard.

So an operator bound in the configuration, and whose token is stored, is
accepted within ten seconds of the later of the two, and an old token — one
changed, removed, or no longer bound — is refused within ten seconds of the
change. A person whose entry names
`file` and whose token file is not there is given one: the dashboard creates it
with a fresh token, readable and writable by the user the harness runs as alone,
and says in its log where it is, so a token file taken out comes back holding a
new token and the old one is refused. A file that is there is never replaced or
rotated. A token that cannot be read is not accepted until it can be: a person
whose keychain item is missing is left unbound, and a shared token taken out of its
store is refused until it is stored again, with a person's own token still
reading and acting. None of this restarts the dashboard, so a generated shared
token a tab holds goes on working throughout. A configuration that does not
load leaves who it accepts as it was. Each change is said in the dashboard's
log, and what it could not apply — the person, and why, with the command that
stores a missing token — is recorded on its own record (`access_problems`),
said on its line under **Services** on `yoyo status` beside its health, and
given by `yoyo doctor` as a `dashboard-access` warning, until a later re-read
applies it. Until yoyodyne-ifd.434.33 all of this was read once, as the
dashboard started, and an operator bound after that was refused until somebody
restarted it by hand.

**A changed port, address, token source, or summary setting is applied by the
supervisor, with no new build.** These are what a dashboard holds from its
start, because a new one is a new listener, a new shared token, or a new page.
The dashboard reads `services.dashboard.port`, `services.dashboard.bind`,
`services.dashboard.token`, and `services.dashboard.hide_summary` once, as it
starts, and records the values it
started on beside the configuration keys it reads (under
`projects/<product>/state/config-readers/`). Every thirty seconds, on the same
look at builds, the supervisor reads the configuration again and compares it
with what the dashboard it runs started on. Where one has changed, it
replaces the dashboard exactly as a deploy does — a new one started on the
configuration as it stands now and confirmed ready, and only then the old one
stopped — so a port change moves the dashboard to the new port within thirty
seconds of the file being saved, and nobody stops anything by hand. It is held
to the rules a deploy is held to: one part at a time, not while the provider
cannot be reached or is not logged in, and never the scheduler, since stopping
it cancels the runs it hosts. A replacement that cannot be made ready on the
new value — a port another process holds — leaves the old dashboard serving
and is tried again at the next look. A change to an address that is not
loopback cannot be applied at all, so no replacement is started for it: the
dashboard goes on serving where it is, the supervisor's record marks the
change as one it cannot apply (`settings_refused`), and `yoyo status` and
`yoyo doctor` say which setting and why until the configuration names a
loopback address again. Each such restart is recorded on the
dashboard's record apart from its deaths and its deploys, as
`settings_restarts`, `settings_restarted_at`, and `settings_applied`, the
last naming the setting, its new value, and the one it started with, and the
supervisor's log says each one. A configuration that does not load leaves the
dashboard as it is.

While a changed setting has not been applied, `yoyo status` says so under
**Services** and `yoyo doctor` gives a `changed-settings:dashboard` finding,
both in the same words: which part, which setting, what it is now and what
the part started on, and what becomes of it — that the supervisor restarts it
at its next look, what it is waiting on (`settings` in `--json`), that no
supervisor is running and `yoyo start` is what applies it, or that it is a
dashboard somebody started by hand, which the supervisor leaves running, with
the process to stop — or that the change cannot be applied and why, which
`yoyo doctor` gives as a warning naming the configuration to edit. A dashboard
started by hand serves on the port it was given and binds loopback, so only
its token source is compared. The Slack sink and the scheduler
record no such settings yet, so a change to a setting either of them holds
from its start is not compared with anything.

**What `yoyo status` says.** The dashboard's line under **Services** says the
process, the address it serves at, whether it is ready and since when, where
its token is, its log, and its build:

```text
  dashboard: running as pid 48216, serving at http://127.0.0.1:8765/ (ready since 2026-10-14 09:40 PDT), its token in …/projects/yoyodyne/state/dashboard/token, which `yoyo dashboard token` prints, logging to …/projects/yoyodyne/state/dashboard.log, on build 3d3d367a1b2c since 2026-10-14 09:40 PDT
```

`--json` carries the same under `standing.services.record.children` as the
dashboard's `url`, `health`, and `token_file`.

**A record its build does not know.** A dashboard reads the same run records
every other part reads, and a newer build can write a value an older build has
never heard of, such as a new stop cause or landing outcome, or a field it has
never heard of. A reading that only shows or lists runs keeps such a record:
the dashboard, `yoyo status`, and the development manager's list of stopped
runs show the run, with the value said as unknown beside what was recorded —
`stop cause: unknown to this build (recorded as "process-vanished")` — and the
process says once in its log which values and fields it did not know. The same
holds for the file beside a run naming the process that holds it. A run status
the build does not know is the exception and is still refused, because the
listings choose which runs are in flight by their status.

Anything that acts on the run reads it strictly: resuming, continuing,
re-arming, retrying, or settling a run, and every write. A value or field the
build does not know refuses the record there, so the run is left for the
development manager rather than continued by a build that cannot read it, and
no build writes a value it does not know. The refusal says which record, which
field, and which value, and which builds bear on it — the build reading it, the
build on disk, and the build that made the record:

```text
the record …/runs/run-4f2a….json was refused: invalid run state: stop_class is invalid: "process-vanished" is not a value this build knows. This process runs build 0364141b2c3d, the binary on disk is build 3d3d367a1b2c, the record was made by build 3d3d367a1b2c. This process is older than the build deployed over it, so stop_class "process-vanished" is most likely a value the deployed build writes and this one predates: an incompatibility between builds, not damaged data. Restarting this process onto the deployed build reads it.
```

A reader that is itself the build on disk and still refuses a value says the
record holds invalid data instead. Under the supervisor, a dashboard behind the
build on disk is replaced within thirty seconds of the build landing, so the
first kind does not last.

### What the page presents

Nine sections, top to bottom, and four more in their places only where the
product has something for them to list, in the order
[the dashboard page design pass](designs/dashboard-page-design-pass.md) sets,
each drawn from the read model and from nothing else, and each figure shown in
one section only. Above them, one banner and only one, while it stands: the same sentence
the terminal prints above the four lines when the harness is paused on the
provider's usage window, when every role is held by one, or when the provider
is answering nobody, and, where none of those stands, when no new work is
starting because as many pull requests as the limit allows are waiting for a
person to merge, each named by number and by its work item. Beside the product's name the page says when the reading
was taken and how old the dashboard's snapshot of it was when it was served —
`last read 14:05 PST, 4 seconds ago` — then when the tracker listed the open
and ready work it shows, and when it asks again: `open and ready work as the
tracker listed it at 14:04 PST; asks again every 10 seconds`. Where a reading
takes the dashboard longer than its interval, the age says how long the
reading took: `last read 14:05 PST, 1 minute ago, by a reading that took 58
seconds`. A standing that says nothing of when the tracker listed its work
leaves that part out. Every moment on the page is said this one way, in the
reader's own zone with the zone named and never to the second: `14:05 PST`
for a moment on the reading's day and `Dec 2, 14:05 PST` for one before; and
every duration in words: `45 seconds`, `12 minutes`, `2 hours 5 minutes`,
`3 days 4 hours`. The header says `this reading is out of date` when a reading
is older than two of its intervals and two of the time its last build took,
and says why. For the standing, routine lag gives only that sentence in the
header, with why there; its age warning under the header appears once the
reading is five minutes old or more. The throughput and spend age warnings
appear as soon as they are out of date. An age warning says plainly what is
old — `The reading of the standing is 5 minutes old, older than two of its 10
seconds intervals and two of the 12 seconds its last reading took: the
dashboard is falling behind reading it, so what is shown may not be what the
harness is doing now.` Failed builds and failed polls still get an explanation
immediately. A reading whose latest build failed shows the failure beside its
age — `The dashboard's last reading of the standing failed — bd list timed out
after 2m0s — so what is shown is the reading taken 34 seconds ago.` A poll that fails
after one that succeeded, of any of the three readings, says which reading
failed and which it is still showing. The throughput and spend
sections say the same under their own figures, rather than going blank on one
dropped request.

**The page asks less often while the dashboard is slow or failing.** An answer
that fails, or takes longer than five seconds, doubles the wait before that
reading is asked for again — up to a minute for the standing and three minutes
for the throughput and the spend — and the first quick answer puts it back on
its ordinary clock. While it is backed off the page says so where it says when
it asks again: `asks again in 20 seconds, less often while the dashboard answers
slowly or not at all`.

1. **Waiting on you** — every entry waiting on the operator with a step he can
   take now: the first group of [the Blocked list](#the-blocked-list-in-groups),
   whole and open when the page loads, its count in the section's heading.
   Each entry shows the command or the answers it takes, and an entry that is
   a decision the page can take carries **Approve**, **Decline**, and **Ask
   about it first**, each opening [the decisions window](#deciding-from-the-page)
   at that decision. Where any decision waits, or the record of them could not
   be read, one button — *Read each decision whole and decide, one at a time* —
   opens the window on the first. With nothing waiting on the operator the
   section is its heading and one line, `Nothing waits on you.`; with what
   waits on him unreadable it says so rather than nothing. The page's header
   carries the one link to it, `Waiting on you: N`, with the same count, or
   `Waiting on you: could not be read` where the section says so, beside
   the links to the backlog, delivery, and Design Documents pages.
2. **Summary** — the owner summary for today or the last seven days, in the
   read model's words, without its decisions answer, because the first section
   is that answer; `yoyo status` still prints all of its answers.
3. **Running now** — a card for each developer run and each conversation with a
   turn in flight: the work item's title and id, the phase (or `approved,
   resuming integration` where that is what the run is doing), how long it has
   been going, what it has spent so far or `cost unknown` and why, and the
   provider, model, and account alias it is spending. A run with
   [no process behind it](#where-the-harness-stands-the-four-lines) says `no
   process behind it` in place of the phase, with why under it, and its card
   carries a dashed rule a running card does not. The title and the id
   each open [the item's card](#opening-a-work-item). A run's card also names
   the developer slot it is in and what that slot prefers, from
   `execution.developer_slots` in the configuration the dashboard read —
   `In developer slot 1, which prefers the reliability label.`, or
   `In developer slot 3, which prefers no label.` for a slot with no
   preference — whether or not any slot prefers a label. Under the cards, each
   developer slot with no run in it is listed with what it prefers,
   `Developer slot 2 is free and prefers the usability label.`, so a slot
   standing idle stays in view; with every slot idle the section lists them
   rather than saying it is empty. The list of runs by work item, opened under
   the cards, and an item's card name the slot beside a run in flight the same way. A
   conversation card says the agent, its role, how long the turn has been in
   flight, and how many turns are recorded before it.
4. **Where the work stands** — admitted items; how many are held back — not
   startable now — split into the read model's groups by what each waits on,
   exactly as the terminal's `-` lines under
   [the not-startable line](#where-the-harness-stands-the-four-lines) count
   them: the development manager's decision, the harness carrying a decision
   out, a directive, a
   [step only a person can take](#recording-a-step-only-you-can-take), which is
   the operator's through `yoyo gate record`, ready work a switch or a missing session stops, other
   items, a role's conversation, parked by the Lead Product Manager, covered by
   other work, and not offered for a reason nothing here can read — each with
   its next step and whose move that is, the largest listed first, with
   how many await a decision or the carrying out of one and the documents
   waiting for a slot beside them; and how many are startable and next to be
   pulled — while every developer slot is taken, said as `45 ready, waiting
   for a developer slot; 3 slots, all taken` and never counted as held back,
   or, while a stall holds every pullable item, that the harness is choosing
   nothing and why. Under it, in words, whether anything held back is the
   operator's — the model's one sentence. What is running is in Running now
   and what landed in What finished, so neither is counted here. Every stage
   and every pile offers *List the N items*, which opens
   [the list of the items in it](#opening-a-work-item). With the tracker
   unreadable the section says so in its error state.
5. **Waiting on a decision** — every other group of
   [the Blocked list](#the-blocked-list-in-groups): each role's, other work,
   faults in the harness, and, while epic mode is on, the work outside every
   open epic last, with its sentence. Each group opens and closes and is
   closed when the page loads, showing its name and count while closed; a
   group you open stays open until the page is reloaded. Under the groups,
   *List the N items* opens
   [the list of everything waiting, and on whom](#opening-what-is-waiting-and-on-whom),
   the one place that whole is counted.
6. **Problems** — everything the harness is not doing that it should, where
   nothing in the ordinary flow fixes it by itself, from `standing.problems`
   less the blocked entries, which are the two sections above. It is drawn
   from three lists: every entry on the needs-a-human line, every factory
   problem, and every run and conversation held on provider capacity, each
   entry said once however many of those lists carry it. The page groups it
   under one heading per kind, what is not working first, each heading saying how many are
   under it: **Not working**, a part of the harness is down, a task keeps
   failing, or a record cannot be read (a
   product pass failing over and over, a part the supervisor left down, a run
   record that will not read, the tracker or GitHub not answering);
   **Stalled**, work that should be moving and is not, on an open item or in a
   run still going (a queue nothing pulls, a run that ended owing a step on
   an item still open, a merge whose checks cannot be read); and
   **Slowed**, work running slower or limited, including work held until the
   AI provider has capacity.
   Last comes **Cleanup after
   finished work**, which opens closed with its count in the heading and is
   never counted as stalled: a finished run's entry on a closed item, and a run
   whose clean-up the maintenance pass handed to the development manager, each
   saying why it is left over and, for a clean-up handed to her, the report that
   handed it on and when it is next tried. Every entry says what is
   wrong; since when, in the reader's zone, with the latest occurrence where
   the record keeps one, or `not recorded`; how many it covers; what it has
   cost so far — the runs spent on it, what waits behind it, how long it has
   stood, and money, which reads `not recorded` because no record yet ties
   spend to a problem; whose move it is, from the
   [ownership registry](designs/ownership-and-the-operator.md), with the act
   that ends it; and the work item that fixes it, as a button that opens the
   item, or `none admitted yet`. The fixing item is the open item whose own
   text cites the problem's record — a run's, a report's, or a proposed
   change's identifier — the most urgent first, or the item the registry names
   as closing a gap in the harness. A merge GitHub
   has queued with its checks passing is not listed.

   Provider capacity has no section of its own. The provider holding every
   role, each run parked or stopped on provider capacity (`standing.capacity_blocked`
   carries the same runs whole), each conversation the provider is still
   refusing, and a provider usage limit past
   `execution.usage_window_degraded_percent` are each a degraded entry. A run
   asleep on a reset is the harness's; a run the usage window or the refusal
   stopped is the development manager's to decide; a refused conversation and a limit past
   its threshold are nobody's, because they lift on the provider's clock.
   None of them is the operator's. A failing product pass is one broken entry
   with how many times in a row it has failed, since when, its latest error,
   who watches it, and who resolves its cause; it ends when its own pass next
   carries out its work, as described
   [under maintenance](#the-supervisors-maintenance-pass). A watch session
   past its limit for winding down for three minutes without restarting, a
   part the supervisor starts with
   [more than one copy running](#starting-the-product-and-stopping-it), each
   [run record that will not read](#one-run-record-that-will-not-read), and a
   role's pass that found something and left no trace of it are listed here
   as they are on the attention line. A list it could not read whole says so
   above the entries.
7. **Reports not yet handled** — shown only where a report stands unhandled
   or the reports could not be read: the reports line `yoyo status` prints,
   each addressee's line under it, and then
   [the list of reports not yet handled](#reports-not-yet-handled), headed
   `Reports not yet handled: N` with its own count, closed when the page
   loads, its groups closed too; each of its entries reads as a report not yet
   handled, a critical one as a critical report not yet handled, and none is
   called blocked.
8. **Merge queues** — shown only where the product has a merge queue record;
   a product with none shows no panel at all. For each target branch: how many changes wait to land and
   how many left the queue, a change handed back among those that left, what
   the queue's worker last found, why the queue last refused a change where it
   did, and one line per change, the ones waiting first and then at most the
   three that most recently left, naming the work
   item by identifier and title, the queue it is in, where it stands, and why,
   all in the read model's words, then what the queue is doing with it now and
   since when, in the reader's zone, and the problem marked on a change whose
   step ran past `execution.merge_queue_step_overdue_after`, whose merge
   GitHub will not make, or that the queue's worker stopped on the same way on
   three passes in a row. The problem names whose it is to move, and why where
   it is yours, and for a stop that repeats how many passes, since when, and
   the reason. A change reads as landed only once the queue
   confirmed it on the target.
   [Merge queues on `yoyo status` and the dashboard](guides/work/landing-a-change.md#merge-queues-on-yoyo-status-and-the-dashboard)
   says the same for the terminal. While shown it is ready, or says what could
   not be read; it is never shown loading or empty.
9. **Spend** — opening with each account's provider usage as plain
   information, never as a warning: the share of the week used with Fable's
   own week beside it, each window's reset in local time with the zone named,
   and how old the reading is, in the same sentence
   [`yoyo status` prints](#where-the-harness-stands-the-four-lines) for it,
   shown whatever else the section says. Then the answer to what the machine
   is costing right now: two columns, the last twenty-four
   hours and the last seven local days, each with what every priced invocation
   in it cost, how many there were, and the split by kind — runs, conversations,
   branch reviews, side threads, and exchanges — with the count of records that could not be
   priced named beside the figure whenever there is one, because a cost with a
   hole in it is a floor rather than a total. The first window is **rolling**:
   it is reckoned from the moment the reading was taken rather than from
   midnight, so a figure read at ten past midnight is a figure about the day
   behind you and not about ten minutes; the column says which moment. The
   second is whole local days, today counting as the first, so it is exactly the
   sum of the seven newest lines of the listing behind it. Under the two, a
   label — *Every day for the past 30 days* — opens
   [that listing](#opening-the-month-of-spend), and another what the spend
   accomplished.
10. **What finished** — two columns, today and the last seven days, each labeled
   with the local days it covers: how many runs landed their work on the target
   branch, with *List the N items* opening those runs; the other endings, in the run history's own words (stopped on a
   blocker, cancelled, timed out, failed, and succeeded without promoting
   anything) — what each run ended as, never a wait it is still in, since a run
   that stopped days ago may have been decided, re-run, or landed since; and how many runs started. What those days cost is in Spend
   above rather than here: a page carrying "today" in one section and "the
   last 24 hours" in another is a page with two cost figures a reader has to
   reconcile, and with the money moved out this section needs no pricing at all,
   which is what keeps the page at one read of the event logs rather than two.
11. **Program managers** — each [program manager](designs/program-manager.md)
   instance `standing.program_managers` carries, which is the list `yoyo
   status` prints [under the four lines](#where-the-harness-stands-the-four-lines),
   by name, opening with the three lists its lane report opens with —
   **Completed** and **Handed off** in the last 24 hours, and **Blocked on a
   human** — one line per entry, or `none`; then its lane; its status in words in a badge — **blocked**, **behind on its passes**,
   or **working**, for the read model's `blocked`, `stale` and `working`,
   derived by the read model and never by the page — and,
   where the status is not `working`, why, in the terminal's words, both halves
   where an instance is stale and blocked at once; under any word, the pass it
   missed since its last completed one, in the words its `yoyo status` line
   uses, with the time in the reader's zone; when its last pass
   completed; when its report was written, or that it has written none; how
   many restart requests it has open; and a button that
   [opens its current report](#opening-a-program-managers-report).
12. **The operator's interventions** — shown only where any is recorded or
    the record could not be read: the last day and each of the last four
    weeks, in the lines `yoyo status` prints under the four lines
    ([counting your hand steps](#counting-your-hand-steps)).
13. **MCP calls** — shown only where the product has made some: the calls the
    harness made to MCP servers in the last 24 hours, by tool and how each
    ended.

Every section has four states and shows exactly one. **Loading** says it is
reading, and for the spend box that it is pricing the last thirty days, with one
slow pulse that stops for a reader who asked for reduced motion. **Empty** says
in a sentence that there is nothing — nothing waits on you, nothing is running,
the backlog is empty, nothing ran in the last seven days, nothing was spent in
the last thirty days (and, where anything has ever been priced, how far back the
oldest priced record goes),
no run or conversation is waiting on capacity, no instance of the program
manager role is configured and none has a restart request open — because a panel with nothing in
it and a panel nobody filled look the same. **Error** says what could not be
read, in the read model's own words, and what to do: which command says the
same thing with more room, and that the page keeps asking. **Ready** is the
content above. A section whose sources could only partly be read stays ready
and lists each unreadable source under its content; nothing on the page ever
shows a zero for a line the model did not answer.

Every distinction survives without colour. A state is a word in a badge as
well as a tint, a problem is `Could not be read` as well as a red rule, a
waiting run and a blocked one differ in the word and in a solid against a
dashed rule, a program manager that is working, blocked, or behind on its passes differs in
the words and in a solid, a dashed, or a dotted rule, the largest pile is listed first as well as being bold, and the
stages are joined by an arrow character rather than by a coloured bar. The page
follows the reader's light or dark setting and their reduced-motion setting,
and holds its badges' edges under forced colours.

The words are the read model's wherever it has them — `no developer runs`,
`$3.41 so far`, `cost unknown (its event log is gone)`, the refusal each item
carries, the remedy each parked run carries — because the page and `yoyo
status` are two projections of one model. Where the page writes words of its
own, for a moment, a duration, or a value the read model stores as a code, it
takes them from one table in the page's words script: a run's stage reads
`running the checks` or `in review` rather than `checking` or `reviewing`, a
problem's kind reads `not working`, `stalled`, `slowed`, or `cleanup after
finished work`, a program manager that has missed its passes reads `behind on
its passes`, and a work item's status reads `being worked on` rather than
`in_progress`. A test holds that table to the read model's lists, so a new
value with no words fails it.

### Opening the month of spend

The spend box's label — *Every day for the past 30 days* — opens one listing, in the same pop-up the groupings below
open in and with the same four states: one line per local day, newest first,
with what that day cost, how many invocations it was, and the split by kind.
Its empty state is a month in which nothing was spent, said in the box's own
sentence rather than as thirty lines of `nothing spent`; its error state is the
reason the spend could not be read; and it is loading while the month is still
being priced.

Three things it says rather than leaving to be read off a zero. **A day no
priced record goes back to says so** — `no priced record reaches this far back`
— because a day nobody measured and a day nothing was spent on are different
answers and only one of them is zero; a day inside the reach with nothing on it
reads `nothing spent`. **Spend whose moment could not be read** is on a line of
its own at the foot, saying it is counted in every window of the box above and
on no day here, which is the only reason the days and the windows can differ.
And **records that could not be priced at all** are counted on a last line
saying every figure here and above is at least what it says.

Nothing in the listing opens anything: a day is not a record this page can show
more of. It is drawn again on every poll while it is open, from the reading the
page already holds, so it stays as live as the box it was opened from.

### Opening a work item

The sections show counts and names; the items behind them open in two pop-ups,
each a dialog over the page that closes on its **Close** button, on a click
outside it, or on Escape, and puts focus back on what opened it — on the
button now carrying that item or grouping where a poll has redrawn the page
in between.

**A grouping's items.** In *Where the work stands*, the label of each stage —
Admitted, Held back, Startable, Running, Landed — and of each pile under one
(`held after a stopped run`, `developing`, and the rest; the week's landed line is a
grouping of its own beside today's) ends in a chevron and opens a list of the
work items in it, by title, with the id under each and the pipeline's own word
for it beside: the refusal for a held-back item — for one held after a stopped
run, opened by since when it has been held and how long ago that was, in the
reader's zone, as `yoyo status` says it, and listed oldest hold first — the
phase and elapsed time for
a running one, when it landed for a landed one. The list is read from the
readings the page already holds — the standing names the admitted, startable,
and refused items and the throughput names the landed runs, so it is what the
figure counted rather than a list assembled on the page — and is drawn again
on every poll while it is open. It has the four states a section has:
**loading** while the landed figure is still being read, **empty** saying in
a sentence that no item is in the grouping, **error** with the reason the
grouping's source could not be read — a stage showing a dash still opens, so
the reason is readable in full — and **ready**. Each title in it opens the
item's card, over the list.

**One item's card.** Opened from a running item's title or id, or from any
entry of a grouping, the card shows the item whole under plain labels: **Id**,
**Title**, **Status**, **Priority** (bd's `P0` to `P4`, 0 the most urgent),
**Labels**, **Parent**, **Description**, **Design**, **Acceptance criteria**,
**Notes**, and **Run**. A field the item has nothing in says `none`, so a blank
is never mistaken for a field the page did not read, and prose keeps its line
breaks. **Run** is the run the harness last made for the item, in the words
`yoyo status <item>` lists it in, with the stage and the time in the page's
own words: `in flight — developing, 12 minutes elapsed, $3.41 so far` for one
still going; `preserved: stopped, in review — work preserved, checked` for one
that ended with its change still on a branch or in a checkout;
and otherwise that nothing is in flight or preserved and what the latest run
came to, `work gone, checked` or `no artifacts recorded`. What survives is
looked for in the repository as the card is read, exactly as `yoyo status` looks
for it, rather than read off the run's removal flags; a look that could not be
made says `not checked` and why. Under the line are the run's id
and when it started and ended, its cost or `cost unknown` and why, the reason it
gave for ending, and the branch, worktree, and developer session it preserved.
An item never run says `none is recorded`; run records that could not be
opened say why in the run's place rather than the card showing an item nothing
ever touched. The card is read once, when it is opened, from
`/api/items/<id>`; it has the same four states, and its **empty** state is the
tracker holding nothing under the id — an item closed or removed since the
page last read the standing — which is a different answer from the item not
being readable, and is said as one. Every value on it reaches the page as JSON
and is written as text, under the same policy as the rest of the page.

### Opening what is waiting, and on whom

*List the N items* under the groups of Waiting on a decision opens the list
of everything the fourth line carries, the operator's and every other mover's, headed *What is
waiting, and on whom* — not *Needs a human*, because most of what it lists is
a role's or the harness's to move, and each entry of the list opens a card, in the same two pop-ups as
above. Both are drawn from [the structured entries the standing
carries](#where-the-harness-stands-the-four-lines) under
`standing.needs_human` and from nothing else — the page never reads the
tracker or the amendment store for them — and both are drawn again on every
poll while they are open, so they stay as live as the page.

**The list.** Each entry is the thing waiting, in the sentence the terminal
prints for it, with its `kind` under it and the terminal's second sentence
beside — who it is waiting on and what settles it, `the architect's — nothing
reaches the document until they or the operator decide it` — in the movers'
order, the operator's first, so the list opens on what Waiting on you
counts; within one mover the entries are in the terminal's order. The list
carries the terminal's heads: **Yours to decide** over the operator's
entries, **A role's decision that needs your hand** over each role's decision
the harness cannot yet carry out — each with the role that decided, what to
type, and the item that ends the need beside it, and on its card the same
under *Needs your hand*, *What the harness cannot yet do*, *What to type*, and
*Ends once this lands* — and **Waiting on others** over the rest. An entry
carrying a hand is never under the first head, and Waiting on you never
counts it. It has the
four states the grouping list has: **empty**
saying `Nothing waits on the operator or anybody else.`, **error** with the reason the line could
not be read, when a reading since the list was opened could not read it,
**loading** while the standing has not arrived, and
**ready**. Each sentence is a button that opens the entry's card.

**An entry's card.** Headed by what sort of thing it is, in plain words — *A
change proposed to a document*, *A run that still owes a step*, *A work item
carried by a conversation* — with the entry's key and when the standing was
read under the heading. Every card opens with the terminal's two sentences,
**What** and **Waiting on**, then the entry's **Kind** and **Mover**, then
the ownership registry's answer the read model carries — **Why the operator's**,
the reason from his closed list, on an entry that is his and on no other;
**What ends it**; and **What that needs** — and then the record the kind names,
whole, under plain labels:

- an amendment's card shows the **Document**, its **Document kind** and
  **Owner**, who it was **Proposed by** (the role, and the agent), **In run**
  which run, **Working on** which item, the **Proposed change** and **Why** in
  full with their line breaks kept, when it was **Raised**, and its **Id**;
- an owed step's card shows the **Run**, its **Work item**, and where it
  stopped — **Ended** with the run's recorded status, and its **Phase** — and
  the command that settles it is in the *Waiting on* sentence above them,
  `yoyo reconcile`;
- a conversation-carried item's card shows the **Work item**, its **Executor**
  marker, and the **Role** the marker names;
- a waiting document's card shows the **Document** and its title, who it was
  **Written by** (the role, and the agent), the **Conversation** it waits in,
  whether it **Would** create or revise the document, **The document** itself
  and **Why** in full, and its **Id**;
- the other kinds — a publication, a degraded service, a hold, a directive, an
  outage, a stall, the report pile, held work, a step reserved for a person — show their own record's fields
  the same way.

A work item the entry names is a button on the card that opens the item's own
card in its place, over the list; closing that puts focus back on the list
entry that opened the entry card. The card has the four states: **ready**;
**empty** when a poll finds the entry gone from the line — settled since the
card was opened — which it says in a sentence with the key it was opened on;
**error** when a poll finds the line unreadable; and **loading** while the
standing has not arrived. Every value on it reaches the page as JSON and is
written as text, and no button on it does anything but open or close a pop-up.
What waits on your own decision — an approve, a decline, or an answer — is
decided from a pop-up of its own, below; every other entry here is still acted on at the command line.

### Deciding from the page

What the attention line names as yours, and a verb approves, declines, or
answers, is put to you on the page one thing at a time. Who owns each entry is the line's
answer and never the page's: the page lists only the line's own entries whose
mover is you, opened into the records they carry. Today there are three kinds:

- **A document waiting for your approval.** A document an owning role wrote in
  its conversation, under an approval policy that is not automatic, waits there
  until somebody approves or declines it, and the line carries it as a
  `document-approval` entry: `document document-41.1, a revision of
  v1-non-goals ("V1 non-goals") written by the Lead Product Manager in
  conversation chat-…, waits for the operator's approval, since …`, under
  `Needs a human` on `yoyo status` as well as on the page. Where the ownership
  registry names you as its mover — a document that states the product's
  intent: the brief, the goals, the non-goals, the operating rules — it is on
  the page's list. It is decided by `yoyo chat --message "approve
  document-41.1"` (`yoyo agent chat <agent> --message` for another agent's),
  which the page's buttons carry out. A document waiting only because its
  kind's approval setting asks for a person stays on the line as its owning
  role's, and is not on the page's list; a document confirmed for publication
  or held for sending is not waiting on anybody's approval, so it is on
  neither, except that one confirmed and waiting for a person to put it in place
  is on the line. Nor is a revision the harness holds back while another copy of the
  same document is still being published: it is confirmed, or put to you,
  once that copy lands or is handed back, and a revision the Lead Product
  Manager marked consistent with intent is then approved as hers. Where one of
  the product's documents does wait for you, the entry's reason names the
  document — "a change to the operating rules that the Lead Product Manager
  could not approve as consistent with intent, so it waits for the operator to
  decide" — rather than calling every one a change to the fundamental goals.
- **A change proposed to a document**, where the line names you: a change to
  the brief or the goals that changes their intent or does not say. It is
  decided by `yoyo amendment approve` and `decline`, and where its owner
  argued it on a recurring pass the page shows what the owner recommended. An
  ordinary proposed change is the owning role's to move, as its entry on the
  line says, and is not on the page's list.

- **A question a role stopped to ask you**, a `concern` on the line. It is
  answered in the role's conversation rather than approved or declined, so the
  pop-up offers no **Approve** or **Decline** for it: it shows the concern
  whole, with **How to answer** giving the command, and **Ask first** still
  sends the role a question.

Work an agent proposed in a conversation is not on the line naming you, so it
is not on the page's list either. The standing carries the list under
`standing.operator_decisions`, read from the same derivation the line is built
from, and while anything is on it Waiting on you offers a button that opens
the window on it. Anything on the line that no verb approves, declines, or answers
— a hold, a directive, a step only a person can take — stays where it was.

That button opens a pop-up headed by what sort of decision it is, with
`1 of 3` and when the standing was read under the heading, and the decision
whole under it: what it is, then [what changes, its before and after, what
approving and declining lead to, and why it is
yours](#what-each-decision-says), then the document or the work, the change,
the whole document, or the whole concern, why, why it waits on you where the proposal says,
what the owning role recommended where it argued about a proposed change, who
raised it, the authority it is decided under, and its id. **Previous** and
**Next** move between them. Each of these decisions on the summary's **Needs
your decision** also carries **Read it whole and decide**, which opens the
pop-up at it, so the whole text is a press away without `yoyo chat`. Under them:

- **Approve** decides it at once, with one press.
- **Decline** asks for a reason and declines it with **Decline it**. The
  pop-up asks for the reason as optional where the record takes a decline
  without one; a proposed change's record keeps why it was turned down and
  refuses a decline without one, so for those the pop-up says the reason is
  needed beside the box, and the refusal says so if it is left empty.
- **Ask first** asks for your question and sends it with **Send the
  question** to the conversation of the role that raised the decision, as
  `yoyo agent chat <agent> --message` would — or to the Lead Product Manager's
  where that role has no conversation here — naming what it is about, and
  decides nothing. The answer takes a turn, so it is sent in the background:
  what comes back at once says whose conversation it went to and the command
  that reads the answer there, and the decision stays where it was.

What came of each press is said under the buttons, in the verb's own words,
and a decision carried out leaves the list at once. A decision is recorded
exactly as the verb typed at the command line records it, as the operator's: the amendment
log's decision by the operator under the owner's authority, or, for a
document, the conversation's own record of the approval, which records your
approval in the document. An approved document then goes where the same
approval at the command line sends it: where a reviewed run can carry it, the
page starts that run straight away, as `yoyo chat --message "approve …"` does,
and says so — nothing is written into your checkout, `yoyo status` shows the
run until it merges, and the owning role's conversation says how it went;
where no run can carry it, the approval writes it into the checkout. The run
takes as long as its checks and review do, so the page does not wait for it,
and the conversation stays held until it has finished. Nothing the page does
is something the command line cannot. A document whose conversation is taking a turn right
now is refused with the reason, saying to decide again once the turn has ended,
rather than holding the page for minutes.

**Only a person acts, never a token.** The token the dashboard prints or reads
from `services.dashboard.token` reads everything and resolves to nobody, so a
tab holding it is told, when the pop-up opens, that it reads only, and every
act from it is refused with that reason, in words that say what to do rather
than naming a configuration key. Beside that reason, and beside any refusal
the token caused — a person without the grant included — the pop-up offers
**Use a different token**, which clears the stored token and asks for
another; the main page, `/backlog`, and `/delivery` carry the same button in
their header whenever they hold a token, so switching never waits for a
refusal. The token entered is stored in place of the old one, and every
request from then on carries it. To act, bind a token of your own in the
configuration's [operators mapping](guides/configuration/agents.md#operators):

```yaml
operators:
  mason:
    git_email: you@example.com
    dashboard_token: keychain   # or: file
    grants:
      - own-intent
      - direct-work
      - decide-amendments
```

and, for the keychain, store the token where it names: `security
add-generic-password -s yoyo-dashboard.<product id>.<name> -a yoyo -w`. For the
file there is nothing to do: where
<state root>/projects/<product id>/state/dashboard.<name>.token is not there,
the dashboard creates it with a fresh token, readable and writable by the user
the harness runs as alone, and says in its log where it is; paste the token in
that file into the page. A token file that is there is never replaced or
rotated, so one you wrote yourself is the one read. `yoyo dashboard` reads each
person's token as it starts and says, in a line per person, which were bound
and which could not be read, with the command that stores a missing keychain
item, and reads them all again every ten
seconds while it runs, so a token stored after it started is accepted and one
changed or removed is refused without a restart ([who the dashboard accepts is
applied while it runs](#the-dashboard-under-the-product)); a token shorter than sixty-four
characters, the shared token itself, or a token two people bound binds nobody.
For now only the operator binds a token: a `dashboard_token` on the entry of
anybody who does not hold `own-intent`, which one human at most may hold, is
refused when the configuration loads.
Sign in on the page with your own token and the pop-up says the session is
yours. Your token reads everything the shared one does, travels only as a
bearer header, and pays the same plain-HTTP cost. A configuration carrying
`dashboard_token` or `decide-amendments` is refused whole by a build from
before them, so every running part of the product needs restarting onto a
build that has them; `yoyo config validate` and `yoyo doctor` name any that
cannot read it.

A person acts only where they hold the grant the decision needs:
`decide-amendments` for a proposed change, with `own-intent` beside it for a
change to a document the Lead Product Manager owns, and `own-intent` for a
document or proposed work. Asking first is held to the same grant as deciding,
because it is the first half of deciding. A person without it is refused
naming the grant.

**Everything else is refused with the reason.** An act from a session with no
token, or one nobody bound; from the shared token; by a person without the
grant; on a decision no longer waiting, decided since the page last read; of a
kind, a verdict, or a field the page does not take; sent as anything but JSON;
sent to any other path, or with any method but `POST` to `/api/acts/decide` and
`/api/acts/ask`; and from a foreign `Host` or `Origin` — each is refused with a
one-line reason, carries the content-security policy, reflects nothing of the
request, and does nothing. So is an act on a proposed change the line gives
to its owning role, as not waiting on you.

The rest of what a person does at the command line — releasing intake,
resuming, resolving a directive, recording a step only a person takes,
activating a role — is still to come to the page, each as an item of its own.

### Opening a program manager's report

Each row of the program managers section ends in a button that opens the
instance's current [lane report](guides/conversation/program-managers.md#a-program-managers-lane-report)
on a card of its own, in a pop-up that closes like the others and puts focus
back on the button that opened it. The card is read once, when it is opened,
from `/api/program-managers/<agent>`, and shows, as text under plain labels,
first the three lists every lane report opens with, each as a list with one
line per entry, or `none`: **Completed**, what the instance finished in the
last 24 hours, and **Handed off**, what it passed to another agent in that
time, each entry naming its item by title and identifier, what happened, when,
and for a handoff the agent it went to — both derived from the instance's
recorded acts; and **Blocked on a human**, each entry naming its item, what the
operator must do, the reason from the closed list in words, since when, and the
record whose clearing act ends it — the instance's own list, carried from pass
to pass until that act is recorded
([a program manager's lane report](guides/conversation/program-managers.md#a-program-managers-lane-report)).
A report written as one paragraph still shows the three as lists, because they
are fields rather than prose. Then **Status**, the badge with why beside it; **Lane**; the **Missed pass**, where
the instance has one since its last completed pass — which trigger owed it and
whether no pass followed or it was cancelled before it completed, when it fell
due or was taken and when the harness recorded it missed, the record's account
of the cause, and that it is the harness's move, which the next completed pass
ends — or that there is none; the report's **Summary**
with its line breaks kept, and what it says is **Remaining**; the
**Blockers** the record bears out, each with what is blocked, whose move it is,
what it cites, and which open record of the instance's own that citation
resolved to; the blockers it names that the record does not bear out, under
**Not blockers**, each with the reason it blocks nothing; when the report was
**Written**, which version it is, and the pass — or the operator's own turn —
and the conversation turn that wrote it; the **Last pass** that completed; and
the open **Restart requests**, each with the part, the reason, and when it was
asked, and that the supervisor's
[maintenance pass](#the-supervisors-maintenance-pass) answers each at its next
pass. That is everything the report holds, so the card ends there and names
no file: where the report is kept is in the answer's `instance.report_path`,
for a program that reads it. An instance that has written no report says so in
the summary's place. The instance is the one the
standing carries, from the same derivation, and the summary shown is the
version its blockers were read from, so the card, the row, and `yoyo status`
cannot disagree about it. The card has the four states: **loading** while it is
read; **empty** when the read model knows no instance by the name — one taken
out of the configuration since the page last read the standing; **error** with
the reason the state could not be read; and **ready**. What the model could not
read behind a ready card is said on it under **Could not be read**.

**Seeing every state without a harness behind it.** `internal/dashboard/testdata/renders`
holds the page as its own script renders it from the fixtures under
`internal/dashboard/testdata/fixtures` — the document as the script left it,
keeping the one page state and the one state per section a browser would show
and dropping the hidden ones — one file per scenario — `quiet`, `busy`,
`held`, `roles` (nothing waiting on the operator, everything on a role or the harness), `degraded`, `unreadable`, `loading`, `throughput-pending`,
`throughput-refused`, `throughput-stale`, `spend-pending`, `spend-stale`,
`refused`, `unreachable`,
`wrong-token`, `stale`, `snapshot`, `snapshot-old`, `snapshot-failed`, and
`signin` for the page, `spend-days`,
`spend-days-empty` and `spend-days-error` for the month
behind the spend box, `decisions` and `decisions-unreadable` for the decisions
in Waiting on you, `interventions` and `interventions-unreadable` for the
operator's interventions, and `card`, `card-loading`,
`card-missing`, `card-refused`, `grouping`, `grouping-landed`,
`grouping-empty`, `grouping-error`, `grouping-card`,
`closed`, and `closed-after-poll` for the pop-ups on work items, and
`attention`, `attention-empty`, `attention-error`, `attention-amendment`,
`attention-owed-step`, `attention-carried-item`,
`attention-carried-item-card`, `attention-settled`, `attention-unreadable`,
and `attention-closed` for the list of what is waiting, and on whom, and the cards
opened from it, and `report`, `report-blocked`, `report-unwritten`,
`report-loading`, `report-missing`, `report-refused`, and `report-closed` for
a program manager's report card, and `decide`, `decide-next`,
`decide-approve`, `decide-decline`, `decide-ask`, `decide-unbound`,
`decide-loading`, `decide-empty`, `decide-error`, `decide-closed`,
`decide-document`, `decide-document-approve`, `decide-document-decline`,
`decide-document-ask`, and `attention-document` for
deciding from the page — the driver holding each act the page posts to the
path, the body, and the bearer header the scenario expects — each opened by clicking what a reader would click on
one of the pages and holding the pop-ups alone, over the page render it names
— which together show every section and each pop-up in each of its four
states. The `busy` page lists a program manager in each of the three
statuses, `quiet` shows that section empty, `unreadable` in its error, and
`degraded` ready with what could not be read listed under it. They are golden files:
`TestThePageRendersEverySectionInEveryState` runs the page's script under Node
against the fixtures, checks that each section and each pop-up reaches each
state and that the fixtures' words land on the page as text, and fails when a
render differs from what is recorded; `go test ./internal/dashboard -run TestThePageRendersEverySectionInEveryState -update-renders`
rewrites them after a deliberate change. Each render opens in a browser beside
the real stylesheet. To look at the live page in each state, with the real
server and the real policy in front of it, `go run ./internal/dashboard/fixtureserver`
serves one dashboard per scenario on a loopback port of its own and prints each
URL with its token; `-scenario name`, given once or more, serves only those,
and `-json` prints each as a line of JSON for a program to read, which is how
[the dashboard's browser tests](guides/developing-yoyo/running-the-checks.md#running-the-dashboards-browser-tests)
start it.

**It is a projection and nothing else.** It reads the same durable records the
terminal reads and no request writes any of them. It writes two records as it
starts: when each program manager instance was
[first seen in the configuration](#where-the-harness-stands-the-four-lines),
which `yoyo status` and the Slack sink write too, so an instance the scheduler
never woke can read stale; and its own build and the configuration keys that
build reads, under `projects/<product>/state/config-readers/`, so a later key it
cannot read is named against the dashboard. Both records direct no work. The
one thing a request does besides read is [the operator's own approve, decline,
and ask](#deciding-from-the-page), from a person's own token, carried out by
the code the verbs typed at the command line run; every other button on the page opens or
closes one of its own pop-ups and nothing else, and nothing but `GET` and
`HEAD`, and `POST` to the two act paths, is answered at all. Restarting it
changes nothing about the harness and loses nothing, because the history it
shows lives in the records rather than in the page. It is not a second control
plane, and work is still directed from the conversation and the commands above.

**What it will not do** is the part worth reading before leaving it running:

- **It answers only on this machine.** It binds `127.0.0.1` and nothing else,
  so nothing off the machine can reach it, and being on the machine is not
  enough on its own: every request for the read model has to carry the token.
  What is served without one is the page shell, the backlog page's shell at
  `/backlog`, and their own scripts and stylesheet, the chart library
  included — static text compiled into the binary, with nothing of the read
  model in it, which a browser needs before it can present a token at all.
  Everything that reads state is behind the token.
- **The token is never in a URL, and never in a cookie.** A token in a URL
  reaches the browser's history, the referrer of every link on the page, and
  every log a proxy keeps, which is why the URL it prints carries none and the
  page asks for it instead. A cookie would be worse than it looks: browsers key
  cookies on the host and not the port, so a cookie on `127.0.0.1` is sent to
  every other service on every other port of `127.0.0.1` the browser visits,
  and two dashboards for two products would overwrite each other's. So the page
  keeps the token in the browser's local storage, which is scoped to the origin
  with its port, and sends it as `Authorization: Bearer` on each fetch; the
  server accepts it from that header and from nowhere else. Local storage is
  shared by every tab and window on that origin, so a token entered once is
  used by a new tab, a new window, and the backlog and delivery pages without
  asking, while a dashboard on another port asks for its own. A token the
  dashboard refuses is removed from storage and the page asks for it again. A restarted dashboard under the
  `generated` source generates a new token, so a bookmark outlives the token
  and the page simply asks again; under `keychain` or `file` it reads the same
  one, and what the page asks for after a restart is the token it already had.
- **It refuses anything that did not come from its own address.** A request
  whose `Host` is not the address it bound — a name somebody pointed at
  loopback — and a request whose `Origin` is some other page scripting calls
  at the port are both refused before anything is served, the shell included.
- **It loads nothing from anywhere else.** Every response carries a
  content-security policy that allows script and style from this origin only:
  no CDN, no inline script, and no framing by another page. A value that reached
  the page unescaped would have nowhere to run, and none does: the product's own
  name is the one value the server writes into the page, escaped, and everything
  the read model says — work-item titles, an item's description and notes,
  refusals, the reason a source could not be read — reaches the page as JSON
  and is written by the page as text.
- **Every failure is a refusal or said beside the last good answer, never a
  partial one.** No token, the wrong token, a foreign `Host` or `Origin`, a
  standing, throughput, or spend no build has ever produced, and a work item or
  program manager report that cannot be read each get a status and a one-line
  reason, and nothing of the read model beside it; the page shows that reason
  in its error state and keeps asking. A build of the standing, the throughput,
  or the spend that fails after one succeeded is not a refusal: the answer is
  the last good reading, whole, with the failure and when it happened under
  `snapshot.failure` and `snapshot.failed_at` beside that reading's age, and
  the page says the reading is out of date and names the failure. What the
  read model could read with one source missing is a different thing, and is
  said inside the answer line by line — the page says that line could not be
  read in place of its count, as the terminal does, and lists the reason under
  the counts, rather than counting an unreadable line as empty.

`internal/dashboard`'s tests drive each of those refusals from the outside and
are the evidence a reviewer is handed for the conventions; the
[observability-and-dashboard design](designs/observability-and-dashboard.md)
is where they are established, as the repository's first web-service
conventions. The same tests hold the page to them: the shell, the script, and
the stylesheet carry no inline script, no inline style, and nothing loaded from
anywhere but this origin, and the renders above are made by a driver that
refuses a render in which the script set a style or sent the token anywhere but
as a bearer to this origin.

## Following a run, a conversation, or a branch review

`yoyo status --follow` follows the normalized event stream a run, a
conversation, or a [branch review](guides/work/what-the-reviewer-is-shown.md#reviewing-what-a-branch-adds-up-to)
records, which is the closest thing there is to watching an agent work. It is
the other half of the verb above: the recorded mode reads back what the records
hold now — a run still in flight as readily as one that finished — and these
modes follow a run's events as they arrive, list what has been recorded lately,
and price it. They ship with the binary, so `go install` and a release download
carry them; there is nothing to clone. Until yoyodyne-ifd.63 this was
`bin/yoyo-status`, a shell script that lived only in a checkout of this
repository, which for anybody who had never seen the internals meant the surface
did not exist. The script is retired rather than kept as a wrapper: a wrapper
would have to be installed to be useful, which is the gap the fold closes, and
kept in the checkout it would be a second copy of every sentence the verb says,
drifting from it — its banner had already drifted from the harness's own wording
once. Nothing it did is missing from the verb, and two things it could not do are
here: it needs no `jq`, and it prices a failed invocation, which cost money like
any other. There is nothing at the old path either, on purpose: the script's
flags were its own — `-L` for following the newest, `-l` to list, `-c` for
spend, `-n` for the replay — and a one-line `exec yoyo status "$@"` under the
old name would have turned every one of them into an unknown-flag refusal and a
bare `bin/yoyo-status` into the recorded report instead of the follow it always
was, which is the old name answering a different question rather than muscle
memory kept. So `bin/yoyo-status -L` is `yoyo status --follow --latest` now,
`-l` is `--list`, `-c` is `--spend`, `-n` is `--lines`, and `--runs`, `--chats`,
and `--reviews` are `--kind runs`, `--kind chats`, and `--kind reviews`.
[The retirement's own record](diagnoses/yoyodyne-ifd-239-yoyo-status-already-retired.md)
says where each of those is pinned in the binary.

```sh
yoyo status --follow             # follow the newest of any kind
yoyo status --follow --latest    # follow the newest, and move on when a later one starts
yoyo status --follow 40b68275    # follow one by id or unique id prefix
yoyo status --events             # print the newest stream's recent events and exit
yoyo status --list               # list recent runs, conversations, and reviews and exit
yoyo status --spend              # report the last 7 days of spend, by day and in total
yoyo status --spend 30           # report that many days instead of 7
yoyo status --spend 40b68275     # report spend for one run, conversation, review, or exchange, any day
yoyo status --spend --from 2026-10-17 --to 2026-10-24   # what that spend accomplished, by role, week, review, and item
yoyo status --shipped            # the 10 most recently shipped items: cost, elapsed, paused, runs
yoyo status --shipped 25         # that many instead of 10; 0 lists every item that shipped
yoyo status --checks             # how long each heavy check took and waited, week by week
```

A conversation and a branch review each record the same kind of event stream a
run does, and "is this alive" is the same question asked of all three, so every
mode covers all of them and the default never asks which kind you meant.
Selecting one by id or by a unique id prefix works the same for each. `--kind
runs`, `--kind chats`, `--kind reviews`, and `--kind sides` narrow it to one kind
when that is what you want. `--lines` says how many recorded events to replay before
following, fifty by default and `0` for the whole log; `--raw` emits each event
exactly as it was recorded, and `--all` keeps the thinking-token pings the
default leaves out. An option that belongs to the other half of the verb —
`--failed`, `--limit` outside a listing, `--lines` outside a follow — is refused
rather than ignored, because a narrowing silently dropped reads as an answer to
the question that was asked.

A side thread — a bounded conversation an agent holds beside its main one —
records an event stream of its own under `sidestreams/`, so it is listed,
followed, and priced like the other three. Its terminals are priced by the same
reader as a run's and a conversation's, and every spend row it contributes names
the conversation it was opened beside (`open, beside chat-…`), which is whose the
money was; `yoyo cost` carries the side threads into its total on a `SIDE
THREADS` row, with each one's cost listed under the table against that
conversation.

A [recurring task](configuration.md#recurring-tasks)'s passes are turns of the
role's own conversation, so their cost is already in the conversations figure.
What the spend report adds under its totals, whenever it covers conversations
and names nothing in particular, is that figure's recurring part: each task's
passes, turns, and cost by the model the passes ran on, read from the passes'
own records over the same window. It is a split rather than an addition, and it
is how a sweep moved onto a cheaper model with
[`model`](configuration.md#a-tasks-own-model) is told from the decisions beside
it on the role's own. The JSON carries it as `sweeps`.

An [exchange](guides/conversation/the-other-agents.md#roles-asking-each-other-things) is priced beside the
streams and is the only thing that is never followed: its record is the thread itself,
revised as it goes, rather than a stream of events, so it appears in the spend
report and in no other mode. Naming one by id prices it like anything else,
`--kind exchanges` prices them alone, and narrowing to any of the followed
kinds narrows the exchanges out along with the kinds it excludes — somebody who
asked what the runs cost is asking about the runs.

A run's listed status is the status it recorded. A conversation has no such
record of its own, so its status is derived and says what an operator is
actually asking: `answering` while an agent is working on a turn, `waiting`
between turns, and `ended` once the role has moved on to a later conversation.
Whether a turn is in flight is read from the same observed hold the four lines'
Working line reads — the process holding the conversation writes down which
process it is, and the listing checks that it is still there — rather than from
the event log, which cannot tell a turn in flight from one whose process died
before it wrote a terminal; so `yoyo status` and `yoyo status --list` cannot
disagree about the same conversation. A
branch review has no state file either — its verdicts share one log rather than
having a record each — so its status comes from its own events: `reviewing`
while the verdict is being made, and `reviewed` once it has been. A side
thread's status is read from its own record: `open` while its agent holds it,
and the outcome it ended with — `concluded` or `spent-its-budget` — once it has
ended.

Every live mode leads with a PAUSED banner while
[activity is paused](#pausing-everything-and-resuming-it), naming when the pause
was placed, and an INTAKE HELD banner while intake is held, naming who held it
and why: a quiet machine somebody paused and a quiet machine that died look
identical, and this is the one place an operator is already looking. The banners
go to standard error, so `--json` on standard output stays machine-readable and
carries both holds as fields instead. The recorded mode carries the same two
switches on its "Needs a human" line.

A listing chooses from the directory and opens only the logs it prints — the
newest twenty by default, one for `--follow --latest`'s look every few seconds —
so a state directory holding hundreds of streams is not read through to print
a screenful. It resolves the state directory the same way every other verb
does, so it keeps working under `YOYODYNE_STATE_HOME`, a machine's
`state_root`, or `XDG_STATE_HOME`, and
an empty answer
names the directory it read and the kinds it was asked about — a machine with
fifty runs and no branch reviews is told no branch reviews are recorded, never
that nothing is. `yoyo status --help` lists the rest of the options. What
`--spend` prices is every run, every conversation, every branch review, and
every exchange, and a mixed total says how much of it was each — a conversation
turn, a branch review, and a round of one role asking another something are each
a provider invocation like any other, and leaving any of them out understated
every total it belonged in. An exchange counts each round on the day it was
answered, so a thread that ran over two days lands in both of their totals; its
record keeps what the provider charged and not what it used, so its rows say
nothing in the token columns rather than saying none. An exchange record that
cannot be read is counted and named under the report rather than dropped: every
exchange beside it is still priced, and the total it is missing from is marked
`≥`. [`yoyo cost`](guides/reporting/what-the-work-cost.md#what-the-work-cost) answers the same way for the
same record — it counts it in the ask row's `unpriced` column, prices the rest,
and marks its own total — because two surfaces disagreeing about what an unknown
figure is would be a disagreement only you could settle.

The rows are grouped by the local-timezone day the money was spent on, each
day's group closing with that day's spend and today's group coming last: what an
operator budgets against is what today cost, and the day they mean is the one
their own clock is keeping. What counts on a day is each invocation rather than
the log it was recorded in, so a conversation that has been open for a fortnight
appears under today for the turn it was asked this morning and under each
earlier day it spent on — one row per day it spent, each with the shape a row
has always had. A report covers the last seven such days, today counting as the
first of them. A number asks for a different count — `--spend 30` — and naming a
run, a conversation, a review, or an exchange prices that one whatever day it
ran on, because an id has already chosen what to show; an id prefix that is all
digits has to carry its `run-`, `chat-`, `review-`, or `exchange-` prefix to be
read as an id rather than as a count of days. A window with nothing in it says so
and says since when, rather than reading like a machine that spent nothing.
`--json` carries the same rows and the same window, so a script reads the figures
rather than the columns.

Under the total, a table per role says what each role's invocations paid to
write the provider's cache and what they paid to read it, beside the tokens
each way and the role's cache-read share. The one share on the `tokens:` line
above it is decided by whichever role reads the most — a developer session
re-reading its own conversation — and hides a role that writes its whole prompt
into the cache at the write premium and reads none of it back, which is what
every review did before yoyodyne-ifd.205 and what the table exists to show. The
dollars are the report's own apportioning of each invocation's reported cost
across what it was billed for, at the provider's rate multiples (fresh 1×,
cache read 0.1×, five-minute write 1.25×, one-hour write 2×, output 5×), so a
role's parts add up to the provider's figure and no price of the harness's
enters it; a model priced off those multiples shifts a role's split and never
its total. `--json` carries the same split on every row, under `roles`.
[`docs/diagnoses/yoyodyne-ifd-424-one-shot-cache-reads.md`](diagnoses/yoyodyne-ifd-424-one-shot-cache-reads.md)
is the measurement the table was built for.

[`yoyo cost`](guides/reporting/what-the-work-cost.md#what-the-work-cost) is the same run spending grouped by the work
item the runs were for, which is what answers "what did that piece of work
cost"; it leaves conversations and branch reviews out of the *items*, deliberately
and for the same reason — a conversation that discussed five items, and a review
of a branch that carried a dozen, cannot be attributed to any one of them. What it
does not leave out of its total is what the roles spent asking each other, which
sits on a row of its own above it.

### What shipped lately, and what it took

`yoyo status --shipped` is the same per-item join read for the items whose work
the harness promoted, most recent promotion first, with the wall clock beside
the money:

```text
item                     shipped                  cost   elapsed    paused  runs  title
yoyodyne-ifd.239         09 20 2026 14:26       $26.00    19d01h      none     2  bin/yoyo-status retires: deleted or a one-line wrapper for muscle memory
yoyodyne-ifd.366         09 20 2026 11:33       $42.05    51m08s      none     1  Conversation-side tracker writes retry like the pipeline's
yoyodyne-ifd.12          08 17 2026 23:58     ≥ $4.50     4h02m     3h01m     3  Pause on a provider usage limit
----------------------------------------------------------------------------------
TOTAL (3 of 402)                             ≥ $72.55    19d05h     3h01m     6
```

Ten items unless a number says otherwise, and `0` lists every one; `--limit`
bounds it too, because it is a listing. An item is shipped when a run of it
recorded promoting its work — the durable evidence a
[promotion](guides/work/landing-a-change.md#publishing-and-the-merge-that-follows-it) leaves on the
run — so an item closed as evidence, or closed by
hand, is not in it, and the tracker is not consulted at all: the ledger answers
from the run records wherever they are. `--json` carries the same rows, each
with the whole of its price join under `price`.

**The cost is the item's, not the run's.** It is what `yoyo cost` reports for
the same item: every run made for it at the provider's own figure, the
rejected attempt and the repair attempts included, and a run with no surviving
record to price makes it a floor marked `≥` rather than a lower number. There is
one join, in `internal/runstate`, and both verbs read it; the product manager
settled that on yoyodyne-ifd.51 so one load-bearing number could not exist in
two implementations that drift.

**The wall clock is two numbers, on purpose.** `elapsed` is first claim to
promotion — the earliest run's recorded claim, or its start where the run
predates claims being recorded, to when the promoting run recorded completing —
and it includes every hour of rework and every hour parked, because that is how
long the item took. `paused` is the parked part on its own: what the item's
runs spent waiting out a provider usage limit or the operator's hold, summed
across every run including the ones nothing survives to price, since a wait is
read from a run's own record rather than from its log. They are beside each
other rather than netted because a four-hour item that spent three of them
parked on the night's usage window is slow in a different way from one that
worked for four, and with concurrent runs pausing on shared windows an
undifferentiated figure would report waiting as slowness. An item first
attempted one week and shipped the next reads as a fortnight, which is the
honest answer to how long it took.

**An unknown is said to be unknown.** A promoting run that has not recorded
completing — still cleaning up, or dead in it — says `unknown` under elapsed and
makes the total elapsed a floor; a run recorded before titles were carried
leaves the title as "(no run recorded the title)"; neither is ever reported as
nothing. Every moment here is one the records already keep — the runs' started,
claimed, and completed times, and the wait seconds each run commits as it
waits — so nothing is bookkept for this ledger alone.

The table closes the way `--spend`'s does — a rule, a TOTAL row, and what the
figures mean under it — and `yoyo cost`'s ledger closes the same way, because
the operator reads all three and asked for one shape across them. The
conversation's `/status` is untouched: it covers work in flight, and this covers
work that is done.

The Go tests in `internal/cli` and `internal/runstate` check these claims against
a fabricated state directory holding runs, conversations, branch reviews, and
exchanges, without a provider or a repository and without reading your real
state, so the verb is held to them by `make test` like everything else in the
repository.

## Reading what the recurring tasks found

A [recurring task](configuration.md#recurring-tasks) wakes a role on a cadence to
look at its own domain. Nobody is watching those turns, so each firing ends in a
durable report, and `yoyo sweeps` is where they are read:

```sh
yoyo sweeps                                  # the 20 most recent passes, newest first
yoyo sweeps --limit 200                      # read further back
yoyo sweeps --limit 0                        # every pass recorded
yoyo sweeps --task development-manager-sweep # one task's passes
yoyo sweeps --json                           # the whole log, machine-readable
```

**The default is twenty passes, which for an hourly task is under a day.** That
is a bound on what fits a terminal rather than on what the log holds, and it is
worth knowing which you are looking at: the question these reports exist to
answer — whether a week of fixes filed root-cause work, or quietly repaired the
same thing seven times — needs the week. `--limit` widens it, `--limit 0` reads
all of it, and a listing showing part of the pile says so and says how to see the
rest. `--json` is never bounded and always carries the whole log.

It is read-only. A sweep is written once and never revised, and nothing here
fires one, retires one, or decides anything about what a pass found.

**A reply without its closing report is asked once for the block alone.** The
harness quotes the block's shape in the same conversation and on the same pass,
without asking the role to repeat its work. A valid second reply records one
ordinary pass with its findings. Both replies' costs and every action and write
already recorded remain part of that pass; the request spends no work-item
budget and is outside the pass's work-turn bound. A reply that already carries
the block is never asked again, and a pass gets at most one such request, even
when it takes several work turns.

**A closing report the harness refuses is handed back once to be corrected.**
Where the block is there but the harness cannot accept it — a required field is
missing, such as the assumptions a decision under `settled` must write down —
the harness tells the role, in the same conversation and on the same pass, the
reason it refused the block, and asks for the corrected block alone, without
repeating any work. A corrected block it accepts is the pass's account, and the
record says the first one was refused and why. A corrected block that is still
refused fails the pass, and the record gives both reasons. A pass gets at most
one such request however many turns it takes, separate from the one request for
a missing report, and it is outside the pass's work-turn bound.

Every turn after a pass's first is told again what its closing report must
hold, whatever sends the pass on. If a later turn still gives no report, and an
earlier turn of the same pass gave a valid one, the pass keeps the account its
earlier turns gave: it is marked as having more to do and recorded as partial
rather than failed, what the later turn found is only in the conversation, and
every write, report and admission stands. The listing says the pass kept the
account its earlier turns gave. The same holds where a later turn, or its
request for the missing report, fails at the provider or is cut off rather
than answering: the pass keeps the earlier account as partial, and the record
names the turn that failed and why. A turn whose reply the harness refused to
carry out still fails the pass, because what failed there is the role's own
answer. It does not count toward the repeated-failure
finding, and a program manager's event cursor moves past it as after any
partial pass; it does count toward the bound below on opening a fresh conversation.

If no turn of the pass gave a valid report, the listing marks the pass **FAILED PASS**:
its findings remain unrecorded, its writes stand, and it counts toward the
repeated-failure finding watched by the factory-flow program manager and
resolved by the development manager, or by another role where the failing pass
is her own (see [the maintenance pass](#the-supervisors-maintenance-pass)). A program manager's failed pass also keeps
its event cursor where it was. After
`execution.missing_reports_before_fresh_conversation` consecutive passes still
omit the block on some turn, failed or kept — three by default — the next pass opens a fresh conversation
for that role or program manager instance, with its normal memory and briefing.
The pass records the previous and new conversation and the reason for replacing
it, and the listing says so. The earlier conversation's durable records remain
available. A recovered report ends the count; a conversation already replaced
by another task or by the operator is reused.

Each pass's header names the model its turns ran on — the task's own
[`model`](configuration.md#a-tasks-own-model) where it names one, the role's
configured model where it does not, and the alternate where a failover answered
— and `--json` carries it as `model`. A pass recorded before passes named their
model, or one that took no turn, has none.

Under the header a pass says how long it stood due before it was taken —
`fell due at 2026-09-29T16:43:47Z and waited 1h1m0s before it was taken` — and
`--json` carries the due time as `due_at`. A pass waits while its role's
conversation is taking another pass's turns, or while every firing a session
takes at once is in flight; firings of different roles are taken side by side,
so a wait of more than a poll or two on a busy cadence is the thing to look at.
A task's first pass, a summoned pass, and one recorded before passes carried it
say nothing about waiting.

Once taken, a pass may still wait for its role's conversation to be free — the
operator mid-turn in it, or another process taking a turn there. The pass says
that wait and its running time as two figures —
`waited 16m0s for its conversation to be free, then ran 9m12s` — and `--json`
carries them as `conversation_wait` and `ran`, in nanoseconds. A turn's time
limit starts once the turn holds the conversation, so only the running counts
against it; the wait is bounded by the agent's message limit instead, and a
pass whose wait reaches that is recorded as missed rather than failed. A pass recorded
before passes carried these says neither.

A pass handed the work waiting in its role's conversation says under its header
what it was handed, in the order it was handed it, with each item's priority and
whether it was taken — `handed 4 items of the work waiting in the architect's
conversation, in order: yoyodyne-ifd.414.1 (P0) NOT TAKEN — no reason given;
yoyodyne-ab2 (P0) taken; …` — and `--json` carries it as `delivered`. The role's
account says which items it left and why in its `left` entries; an item it
neither acted on in the tracker nor named in a finding it acted on is not taken.
A pass recorded before passes carried this, and a program manager instance's
pass, which is handed no such list, say nothing about it.
`--json` carries, on each delivered item, `held_outside` where the tracker said
something outside the role holds it, `left_in_a_row` on a first item the pass
left, `settled` (`decided` or `asked`) on an item the pass decided or asked
about, `sent_back` on the pass that was sent back to do that,
`note_repeated` on a first item the pass left for the reason the note on it
already gives and so wrote no note, and `note_unwritten` where the tracker
refused the note; the account's
`settled` entries carry the decision and its assumptions, or the question and
who it was put to.

Each entry leads with **the questions the pass could not settle itself**, because
that is the one part of a report that asks for anything: a report with no
questions needs no attention, which is what makes reading these at leisure
possible. Below them come the pass's summary and what it found, each finding with
what the role did about it — `fixed`, `filed`, `consulted`, or `left` — and the
work filed for its root cause.

**A fix that filed nothing is named as one.** That is the whole of what a week of
these reports is read for: a repair that leaves its cause in place is a repair
the next pass makes again, and a listing that could not tell the two apart could
not show it either way.

**A program manager instance's passes are here too**, under the instance's
name — `yoyo sweeps --task reliability-pm` — because each is a recurring-task
firing. A pass its events woke says what it was handed under its header,
`carried 1 landing, 30 admissions since its last pass`, and `--json` carries the
counts by class as `events`. A pass that failed says its cursor was not moved,
and the next pass of the instance carries the same events.

**A pass that failed keeps every memory and lane-report write it made before
it failed.** Each one is saved in its store the moment it is made, and a turn
failing afterwards undoes none of them. The pass's record says which writes
stood and what failed after them — `turn 2 of the recurring task factory-watch
failed, …; before that failure the pass of factory-watch saved 2 write(s),
which stand and were not undone: memory "line-stalls-at-review" (remember,
revision 1), lane report version 1` — and `--json` carries the record as
`failed`, with the writes under `saved`, each as its `kind`, `action`, `memory`,
and `revision`. The pass run after it, which is handed the same events, is told
in its message which memories and which lane report versions the failed pass
already saved, so it does not write them twice. That holds for every role that
keeps a memory, on a recurring task's pass as on a program manager instance's.
It is told of every pass since the last one that completed, so two failures in a
row are both named, and once a pass completes the one after it is told nothing
of them.
[A program manager instance's passes](configuration.md#a-program-manager-instances-passes)
says what wakes one.

**A pass whose findings left no trace is marked `UNTRACED`.** A finding has to
leave a memory written, a lane report changed, a report filed, or work admitted
on the same pass, because the account here is not something the role reads back
and its conversation is compacted. A pass that reported findings of the role's
own and left none of the four says so under its findings, and `--json` carries
`untraced` with the traces the harness counted: `saved`, `reports_filed`, and
`admitted`. The task's next pass that takes a turn is told the findings in its
message and asked to leave the trace then; until that pass the untraced pass is
an `untraced-pass` entry on [the "Needs a human"
line](#where-the-harness-stands-the-four-lines), under the head for the role
whose pass it was, and never among the operator's.
[What comes back to you](guides/reporting/what-agents-report.md#whether-the-pile-is-draining) says why.

**Some findings on a development manager's pass are the harness's own.** Beside
what the role reported, the harness lists the forge's open pull requests on every
firing of that role's task and states each one held open for nothing: a request
whose work item is closed, or whose head branch its target branch already
contains. Those findings are always `left`, because noticing is all the harness
does — it closes nothing — and each request is stated once, on the first pass
that finds it, rather than once an hour. The `--json` form carries them a second
time as `pull_requests` on the record, by number, which is what the next pass
reads to know what was already said. [Recurring
tasks](configuration.md#recurring-tasks) says when the reading is taken.

**Every development manager pass, and every factory-flow program manager
pass, opens with a fresh health observation.** Before the pass's first turn the
harness takes the observation `health.observe` takes ([observing the factory's
health](guides/conversation/program-managers.md#observing-the-factorys-health)) and puts it at the top
of the message: the runs in flight with no process behind them, the work held
after a stopped run, the factory problems, each service's running copies with
their builds, search paths, provider commands and configuration files, the
maintenance failures no finding has carried yet, every merge queue entry with
its place, its step and the time that step began, the legitimate waits, and the
finished runs whose checkout was kept (which ask nothing of anybody), with
every source named and whether it was read whole. It is taken whatever the
events since the pass's last one, so a quiet hour still shows a run that lost
its worker. A source that could not be read is said, and such an observation is
never presented as a healthy one. The pass's record keeps the observation's
identifier and the identity of each condition it carried, in the `health` field
`yoyo sweeps --json` shows.

**Every factory-flow program manager pass also shows the open pull requests
and the documents waiting to land.** The harness reads the forge itself, since
no role can, and lists every pull request it opened that is still open: what it
carries, how long it has been open, whether it can merge, and its checks. Beside
them are the document landings and who holds each, the documents waiting for one
to free, and the approved documents waiting in the merge queue. A document with
more than one open publication pull request, and every document landing held for
longer than three hours, are added to the pass's account as findings of their
own. A forge that could not be read is said as not known rather than shown as an
empty list. The same section says what moving onto new builds has cost since
midnight, in this machine's zone: each move, from the moment its session first
held work back for it — a pull into a free seat it declined, a recurring pass or
merge queue pass it did not start, or a run it stopped — until the session on
the new build wrote its first line and every merge queue whose work the restart
set aside was working again, and the day's total against the thirty minutes a
day may spend on them. The watch log records that first moment on the drain, as
`paused_since`. A queue is working again once a pass on the new build starts a
candidate's checks or review, lands or hands back an entry, or finds nothing to
move; each queue keeps its last 720 passes beside it, in `pass-history.json`,
each saying when it got the queue moving (`moved`) and whether it ended because
of a restart (`for_restart`), which is what the account reads and what says,
afterwards, what a queue was waiting on.

**A development manager's pass carries what waits on you, beside her docket.**
Every firing of her task, scheduled or summoned by the brake, has two sections
in the message that wakes her: the triage docket, and `Waiting on the operator`
— every entry on [the "Needs a human" line](#where-the-harness-stands-the-four-lines)
whose move is yours, read from the same standing `yoyo status` reads. Each entry
gives its kind and the record it is about, what it says, since when in this
machine's zone, and how long ago — `[owed-step run-…, item …] … — since
2026-09-28 09:40 PDT, 3 hours ago`. Each is dated from its own record: a hold
from when it was placed, a finding from when it was recorded, an owed step from
when its run ended, a publication from the drop where the forge dropped its
merge and otherwise from when its run ended, and so on. Two kinds carry no
moment on this line, and say `since when is not recorded on it`: work marked
for a conversation and work waiting on a step only a person can take, because
what the line carries of each is the work item and its marker, which hold no
time. The
section lists at most twenty and counts the rest, and says so when the line
could not be read whole. Until yoyodyne-ifd.430.31 her sweep was told to check
what appears to wait on you without needing you, and was shown only her own
docket: owed steps, other roles' escalations, unresolved directives, and
publications named as yours were out of her sight. The section asks what her
prompt asks: only a change to the fundamental goals is truly yours; each other
entry she settles if it is hers or sends to the role that owns it, files a
defect with the Lead Product Manager saying why it reached you, and records
what she did on the record the entry is about — a note on the work item, her
decision on the run's stoppage, or, where she can write to neither, a finding
on her pass naming the entry.

**The Lead Product Manager's sweep has three jobs, and the third is an audit of
the work closed since its last pass.** The first two are its own reading: where
the goals, designs, decisions, and admitted work disagree, and whether a
release should be cut. The third is the standing goals' check after the fact.
The reviewer judges every change against them before it lands, and a goal
enforced only where the reviewer happened to look is not enforced, so every
pass of a recurring task of hers is handed, ahead of its prompt, the work items
closed since that task's last completed pass, oldest first, each with what
landed — the independent reviewer's summary of the approved change, or the
reason the tracker closed it with where there is none — at most fifteen a pass,
with how many more closed after them; the next pass starts where the listing
stopped, so nothing closed is skipped for a listing being full. She checks each
one against every standing goal and records it in the pass's account under
`audits`: the goals checked, `met` or `broken`, and for a violation where it
breaks the goal and either the correction or `deferred`. For each violation she
admits a correction: a work item at priority 0 whose `corrects` names the closed
items it corrects. Three things keep that from filling the front of the queue
every cadence. The duplicate check matches a correction against every
correction that already names one of the same closed items, so one violation
across several closed items or several passes is one item, widened by an
update naming the further items rather than filed again. One pass admits at
most three corrections, taking first the violation shared by the most closed
items, and a fourth is refused and named in the account as deferred for a later
pass. And the audit is shared by lane: a
[program manager](designs/program-manager.md) instance whose lane is a standing
goal audits the closed work in its lane on its own passes and records those
audits the same way, and her sweep is handed them under **Audits the program
managers already made** rather than auditing those items against that goal
again. `yoyo init` writes the sweep as the commented `product-manager-sweep`
example; [recurring tasks](configuration.md#recurring-tasks) says how to turn it
on. A listing the tracker would not give is said in the pass's message and on
its record, and the next pass is handed the same range.

**Her sweep is handed every release and every priority 0 item waiting more than
seven days, and acts on each or explains it.** The first turn of every pass of a
recurring task of hers opens with the latest release tag, when it was made and
how many days ago; each open release item she decided, with every open item it
waits on and how long each has gone without a developer run; and every open
priority 0 item, parked or not, that has had no developer run and no closing in
the past seven days, with how long ago it was admitted, its parking reason where
it is parked, and what it waits on. An item past seven days is marked
`PAST SEVEN DAYS`: a release item open more than seven days while the latest
tag is more than seven days old, and each of those priority 0 items. For each
one the pass's account carries an entry under `overdue` with an act from a
closed list — `ordered`, `started`, `unblocked`, `parking-corrected`,
`parking-lifted`, `dropped-from-release`, `retired`, or `explained` — and the
reason. Every act but `explained` must be borne out by a tracker action of the
same pass on the item or on something it waits on; `explained` says by name why
the item still waits, in the entry's reason, which is kept with the account on
the pass's record and shown under `overdue` by `yoyo sweeps --json`.
There is no act for deferring. An item with no entry, an act off the list, or an
act no tracker action bears out is read as deferred again, and the pass is sent
back once, in a further turn, naming each such item, with everything else it did
kept. If it still only defers one, the pass's record says so by name. At most
ten items hold a pass at once, the release items first and then the priority 0
items longest waiting first; the rest are handed to the next pass. A reading the tracker or Git would not give is said in the pass's
message and on its record, and holds the pass to nothing. This is the operator's
direction of November 7, 2026, that a priority 0 item waiting more than seven
days is acted on or explained rather than deferred again.

**A pass of a role that owns documents decides the changes proposed to them,
and carries what it recommended on the ones you decide.** The harness puts the
undecided proposals against the role's documents in front of it on every
firing — oldest first, at most ten a pass. One the role decides is put again on
every pass until it is decided; one you decide that the role already argued on
an earlier pass is not put again while it waits on you. The role decides its
own with its `amendment` action, which records the decision on the proposal
under its own authority, and you are told afterwards. On a change to the brief
or the goals that does not say it is consistent with their
intent, the account carries a recommendation instead: `approve`, `decline`, or
`merge` with another, with the reason. The listing shows them after the
findings, as `> recommends approve for <id>` with the reason under it. A
recommendation settles nothing: `yoyo amendment approve` and `yoyo amendment
decline` record your decision under the owner's authority, and each pass's
batch of what you decide is [a finding that needs your
hand](#where-a-finding-that-needs-your-hand-goes): sent to you once and named by
[`yoyo status`](#where-the-harness-stands-the-four-lines) while it waits on you —
derived from these records, and dropping any proposal decided since. [Working the amendment queue on a
cadence](configuration.md#working-the-amendment-queue-on-a-cadence) says how
the pass is configured.

These outcomes look similar in a listing and are not the same thing:

- **A pass that found nothing** shows its own summary and no findings. On a
  healthy harness that is most of them, and a run of passes that keeps finding
  things is itself a signal about the harness rather than about the sweep.
- **A pass that produced no account** says so and names what stopped it — a
  turn the provider failed, or a role that still omitted the closing block after
  the harness's one request for it. It is recorded as failed and never shown as
  a quiet or completed pass.
- **A missed cadence** is shown the same way: a pass that took no turn, starting
  when the task fell due and ending when the miss was noticed, and naming what
  kept the task from firing, under a `MISSED PASS` line naming the trigger that
  owed it. It is recorded once a task has gone a whole interval
  unfired; see [recurring tasks](configuration.md#recurring-tasks) for which
  causes are also reported to the operator. **A program manager instance's
  passes are covered by the same detection**, keyed by the instance and the
  trigger: its schedule is missed once it has gone a whole `every` unfired, as a
  task's is, and its events once a wake past its cursor has stood takeable for
  half an hour with no pass taken — both recorded under the instance's name,
  with the same causes, reported the same way. So is a pass that was **taken and
  cancelled before it completed**: one whose session was stopped under its turn
  is recorded as a missed pass at once — where what stopped it was a restart
  into a new build, it is not counted as failed and is tried again at once —
  and one whose process died carrying it —
  a watch session killed mid-pass, which writes nothing at all, as the
  factory-flow instance's first pass was on 2026-09-26 — is found by the next
  pull that considers the instance, once the claim has stood five minutes with
  no ending and no turn in flight, and recorded then, starting when the pass was
  taken. `--json` marks each with `missed`, carrying the `trigger` (`schedule`,
  `events`, or `summons`) and `how` (`unfired`, `cancelled`, or
  `conversation-held`). The last is a pass whose bounded wait behind a turn in
  flight ended before its first turn, naming the holder rather than recording
  a failed firing. The latest
  missed pass since an instance's last completed one is also on its line in
  `yoyo status`, as the harness's move — see [the program managers'
  lines](#where-the-harness-stands-the-four-lines).
- **A pass stopped by its turn bound** is recorded as partial, naming the bound,
  so a truncated pass is never mistaken for a finished one.
- **A pass the provider compacted** says so on a line for each compaction:
  when it happened, the sizes before and after where the provider reported
  them, and the provider's reason where it gave one. `--json` carries them as
  `compactions`. Each turn of a pass starts from a third of the provider's
  window, so a compaction means the turn outgrew that while it worked. A turn
  compacted twice ends its pass as partial, and the rest waits for the next
  firing. See [what a recurring turn starts
  from](guides/conversation/how-fresh-the-picture-is.md#how-fresh-the-conversations-picture-is-and-how-to-refresh-it).
- **A development manager's pass that leaves docket entries unread** records
  how many live entries were never delivered and names the oldest, including
  when a provider refusal ended the pass. Its continuation turns carry each
  next slice, without repeating entries already delivered on that pass. The
  next pass starts with the unread entries. A stoppage she decided to wait on,
  while its wait stands, is never counted as unread. `--json` carries this evidence in
  `docket`: the delivered count, the ordered `undelivered` entries, and `oldest`.
- **A firing that failed before its first turn** is recorded as a failed firing,
  not a partial pass, and its header says `FAILED FIRING` with the cause:
  the harness refused the message it composed for the pass, the role's
  conversation could not be opened, or what the turn would carry could not be
  assembled. Nothing was asked of the role and nothing was spent, and the record
  keeps the refusal's own words — `scheduled pass's message is 47768 bytes,
  limit is 32768`, say. `--json` carries the cause as `not_started`
  (`message-refused`, `conversation-unopened`, or `context-unassembled`). A
  firing the provider refused, or one the
  [outage wait](#waiting-out-a-provider-nobody-can-reach) recorded, is not one
  of these: waiting ends those, and nothing waiting does ends this.
- **A scheduled firing skipped with nothing new** says `SKIPPED` with the
  reason: nothing the role would be handed had changed since its last completed
  pass, which it names with its start time, and when the next full pass is owed
  whatever changes. Nothing was asked and nothing was spent, it is not a failure,
  and it counts as that window's firing. `--json` carries it as `skipped`, and
  every pass that was started carries the `fingerprints` the next scheduled
  firing is compared with. See [skipping a pass with nothing
  new](configuration.md#skipping-a-pass-with-nothing-new).
- **A pass whose reply carried more than one block** shows the last block as its
  account and says beside it that more than one was sent. It is an account, not
  a lost pass: the role slipped on the one-block contract, and the decisions it
  took are on the record rather than thrown away over the shape of the reply.

**A task that fails before its first turn twice in a row is raised rather than
left in this log.** From 06:39Z on 2026-09-26 every development manager sweep
was refused before its first turn, six times in a row, and every triage
decision those sweeps would have made waited a day; the only account was one
line per firing here, and it was found by somebody reading the log. So from the
second such firing in a row — counted back to the last firing that took a turn,
with firings the provider refused neither counting nor resetting the count —
the task is an entry on `yoyo status`'s fourth line naming the task,
the cause, the latest refusal, and how many in a row — under `Needs a human`
where the operator's move ends it, and under `Waiting on the harness` where the
harness's does:

```text
Needs a human: nothing
Waiting on the harness (1):
  the recurring task development-manager-sweep has failed before its first turn 2 times in a row since 2026-09-25 23:39 PDT: the harness refused the message it composed for the pass; latest: scheduled pass's message is 47768 bytes, limit is 32768; … — the harness's — the harness refuses what it composed for the pass, which is a defect in the harness rather than anything waiting it out will end; every firing meets the same refusal until the harness is fixed, and the first firing that takes a turn clears this
```

Whose move it is follows the cause. A message the harness refused, or a turn it
could not assemble, is **the harness's**: it composed what it then refused. A
conversation that would not open is **the operator's**: what stops it is a role
no agent fills, a conversation record that will not load, or a session somebody
else is holding. `--json` carries the entry with kind `failing-task`, the task
as its `id`, and the record under `failing_task`: the task, role, cause, latest
problem, the count as `failures`, and `first_at`, `raised_at` (the second
failure), and `latest_at`. The dashboard's list of what is waiting, and on whom, opens
the same record.

[The channel](reporting.md#a-recurring-task-failing-before-its-first-turn) says
it once as a `warning` when it becomes an entry, and once more as `critical`,
sent to the operators directly as well, once it has stood two hours. It is not
said again beyond that. The first firing that takes a turn ends these pre-turn
messages. Once three executions have failed, the broader
[product pass finding](#the-supervisors-maintenance-pass) also stands, with the
factory-flow program manager watching and the development manager resolving the
cause, unless the failing pass is one of theirs; only a successful pass clears
that finding.

One turn may report at most twenty findings and five questions, and a whole
firing holds what its turns come to. A pass that ran past even that says so in
its own summary, naming how many entries are not listed — a shortened list that
said nothing would read as a pass that found less than it did.

The reports live beside the run state, under
`<state root>/projects/<product id>/state/sweeps/`, with each task's cadence recorded
in its own file there. Nothing in the repository holds them: like the collected
reports, a sweep outlives the session that produced it.

The log is appended to once per firing and never rewritten, and a write of a
whole pass is not atomic, so a process killed partway through one can leave a
torn line behind. A listing names that line and carries on rather than failing:
one interrupted write must not cost every report around it, on the only surface
those reports are read from. What it will not do is drop the line quietly — a
listing short by a record it never mentioned is a worse answer than the failure
it replaced.

A log that cannot be read **to the end** is the same rule one step further. A
line too long for the reader stops the reading dead rather than being set aside,
so nothing past it is seen at all — and what was read before it is still shown,
with a line after the listing saying it stops where the reading stopped rather
than where the log does. The command still exits non-zero, and `--json` carries
the same sentence in its `error` field beside the passes it did read. The reports
before such a line are ordinary records and worth having; what a reader must not
be left with is a listing that looks complete and is not.
